"""Earloop's subprocess entry point for the pinned WhisperX environment."""

import importlib.metadata
import json
import os
import sys
import wave


def read_audio(path):
    # The Go app uses its managed FFmpeg to produce this format. Reading the
    # WAV here avoids requiring another ffmpeg on the desktop application's PATH.
    import numpy as np

    with wave.open(path, "rb") as audio:
        return np.frombuffer(audio.readframes(audio.getnframes()), dtype="<i2").astype(
            np.float32
        ) / 32768.0


def progress(value):
    print(f"progress = {int(value)}%", file=sys.stderr, flush=True)


def transcribe(audio, model_name, language, prompt, words):
    from whisperx.alignment import (
        DEFAULT_ALIGN_MODELS_HF,
        DEFAULT_ALIGN_MODELS_TORCH,
        align,
        load_align_model,
    )
    from whisperx.asr import load_model

    model = load_model(
        model_name,
        "cpu",
        compute_type="int8",
        language=None if language == "auto" else language or "en",
        asr_options={"initial_prompt": prompt or None},
        threads=min(os.cpu_count() or 1, 4),
    )
    result = model.transcribe(audio, batch_size=4, progress_callback=lambda pct: progress(0.75 * pct))
    del model
    language = result["language"]
    if not result["segments"] or language not in DEFAULT_ALIGN_MODELS_TORCH and language not in DEFAULT_ALIGN_MODELS_HF:
        return result
    if words == "true":
        model, metadata = load_align_model(language, "cpu")
        return align(
            result["segments"],
            model,
            metadata,
            audio,
            "cpu",
            progress_callback=lambda pct: progress(75 + 0.25 * pct),
        )
    return result


def main():
    action, wav, output, version, *options = sys.argv[1:]
    if action != "transcribe":
        raise RuntimeError(f"Earloop does not support WhisperX action {action}")
    if importlib.metadata.version("whisperx") != version:
        raise RuntimeError(f"Earloop requires WhisperX {version}")

    import torch

    torch.set_num_threads(min(os.cpu_count() or 1, 4))
    audio = read_audio(wav)
    result = transcribe(audio, *options)
    with open(output, "w", encoding="utf-8") as file:
        json.dump(result, file, ensure_ascii=False, allow_nan=False)
    progress(100)


if __name__ == "__main__":
    main()
