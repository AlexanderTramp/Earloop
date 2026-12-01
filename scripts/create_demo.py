#!/usr/bin/env python3
"""Create an original, explicitly labeled demo using macOS speech and FFmpeg."""
import pathlib
import shutil
import subprocess
import tempfile

root = pathlib.Path(__file__).resolve().parents[1]
out = root / ".local-data" / "demo"
out.mkdir(parents=True, exist_ok=True)
ffmpeg = shutil.which("ffmpeg")
ffprobe = shutil.which("ffprobe")
if not ffmpeg or not ffprobe or not pathlib.Path("/usr/bin/say").exists():
    raise SystemExit("Demo generation requires macOS say, ffmpeg and ffprobe.")

sentences = [
    ("Could you fill me in?", "你能给我讲讲情况吗？"),
    ("I didn't get the joke.", "我没听懂这个笑话。"),
    ("Let's take it one sentence at a time.", "我们一句一句来。"),
]

def timestamp(value):
    millis = round(value * 1000)
    return f"{millis // 3600000:02}:{millis // 60000 % 60:02}:{millis // 1000 % 60:02},{millis % 1000:03}"

with tempfile.TemporaryDirectory() as directory:
    temp = pathlib.Path(directory)
    cues = []
    cursor = 0.0
    for i, (english, chinese) in enumerate(sentences):
        audio = temp / f"{i}.aiff"
        part = temp / f"{i}.wav"
        subprocess.run(["/usr/bin/say", "-v", "Samantha", "-r", "145", "-o", str(audio), english], check=True)
        subprocess.run([ffmpeg, "-v", "error", "-y", "-i", str(audio), "-af", "apad=pad_dur=0.5", "-ar", "44100", "-ac", "1", str(part)], check=True)
        duration = float(subprocess.check_output([ffprobe, "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", str(part)]))
        if duration < 0.8:
            raise SystemExit("macOS speech returned empty audio. Run this demo generator from a normal local terminal.")
        cues.append(f"{i + 1}\n{timestamp(cursor)} --> {timestamp(cursor + duration - 0.1)}\n{english}\n{chinese}\n")
        cursor += duration
    listing = temp / "concat.txt"
    listing.write_text("".join(f"file '{i}.wav'\n" for i in range(len(sentences))))
    subprocess.run([ffmpeg, "-v", "error", "-y", "-f", "concat", "-safe", "0", "-i", str(listing), "-f", "lavfi", "-i", "color=c=0x183c31:s=640x360:r=24", "-t", f"{cursor:.3f}", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-movflags", "+faststart", str(out / "Demo - Fill me in.mp4")], check=True)
    (out / "demo.srt").write_text("\n".join(cues))
print(out)
