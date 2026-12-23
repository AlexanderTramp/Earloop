package desktop

import (
	"context"
	"strings"

	"earloop/internal/transcribe"
)

func whisperXConsentKey(model, language string) string {
	if language == "" {
		language = "en"
	}
	return model + "|" + language
}

func whisperXNeedsAlignment(language string) bool {
	return language == "" || language == "en" || language == transcribe.Auto
}

func whisperXModelBytes(model string) int64 {
	switch {
	case strings.HasPrefix(model, "large"):
		return 1600 << 20
	case strings.HasPrefix(model, "medium"):
		return 900 << 20
	case strings.HasPrefix(model, "small"):
		return 480 << 20
	case strings.HasPrefix(model, "base"):
		return 145 << 20
	default:
		return 200 << 20
	}
}

func whisperXAlignBytes(language string) int64 {
	switch language {
	case "zh", "ja", "ko":
		return 1200 << 20
	case "en", "":
		return 380 << 20
	default:
		return 800 << 20
	}
}

// whisperXDownloadLabel and whisperXDownloadSize describe a model download the
// WhisperX package performs itself, so the same consent question can be asked
// before the child process starts.
func whisperXDownloadLabel(model, language string) string {
	label := "WhisperX 语音模型 " + model
	if whisperXNeedsAlignment(language) {
		label += " 与词对齐模型"
	}
	return label
}

func whisperXDownloadSize(model, language string) int64 {
	size := whisperXModelBytes(model)
	if whisperXNeedsAlignment(language) {
		size += whisperXAlignBytes(language)
	}
	return size
}

// whisperXApprovedFor reports whether the learner has already agreed to the
// WhisperX downloads for this model and language. The answer is kept in the
// library so an automatic task never asks again after a restart.
func (a *app) whisperXApprovedFor(model, language string) bool {
	key := whisperXConsentKey(model, language)
	if approved, checked := a.whisperXApproved.Load(key); checked {
		return approved.(bool)
	}
	approved := false
	if a.store != nil {
		if saved, err := a.store.Get("whisperx-consent:" + key); err == nil && saved == "ok" {
			approved = true
		}
	}
	actual, _ := a.whisperXApproved.LoadOrStore(key, approved)
	return actual.(bool)
}

func (a *app) rememberWhisperXApproval(model, language string) {
	key := whisperXConsentKey(model, language)
	a.whisperXApproved.Store(key, true)
	if a.store != nil {
		_ = a.store.Set("whisperx-consent:"+key, "ok")
	}
}

// consentWhisperX asks before WhisperX fetches its own model or alignment
// weights, which are larger than the on-demand download threshold.
func (a *app) consentWhisperX(ctx context.Context, report func(string), model, language string) error {
	if a.whisperXApprovedFor(model, language) {
		return nil
	}
	if a.prefsOf(ctx).PrepareAll {
		a.rememberWhisperXApproval(model, language)
		return nil
	}
	if err := a.consentDownload(ctx, report, whisperXDownloadLabel(model, language), whisperXDownloadSize(model, language)); err != nil {
		return err
	}
	a.rememberWhisperXApproval(model, language)
	return nil
}

func whisperXOrigin(origin string) bool {
	return strings.HasPrefix(origin, subtitleTranscript+"（WhisperX ")
}
