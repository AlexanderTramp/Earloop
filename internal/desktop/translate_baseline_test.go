package desktop

import (
	"testing"

	"earloop/internal/study"
)

// A stale transcript version never accepts an old translation result.
func TestBaselineStaleTranscriptVersionIsNotWritten(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 2, tr)
	a.current, a.page = 0, pageStudy
	a.items[0].Episode.TranscriptVersion = "v2"
	a.applyTranslations("ep", "v1", []string{"s0"}, []string{"旧版本译文"})
	if a.items[0].Episode.Segments[0].Translation != "" {
		t.Fatal("a result for an old transcript version must be dropped")
	}
	a.applyTranslations("deleted", "v1", []string{"s0"}, []string{"已删除"})
	if a.items[0].Episode.Segments[0].Translation != "" {
		t.Fatal("a result for a deleted episode must be dropped")
	}
}

// A hidden answer is neither requested nor shown.
func TestBaselineHiddenAnswerBlocksSentenceTranslation(t *testing.T) {
	tr := &echoTranslator{}
	a := translationApp(t, 2, tr)
	a.current, a.page = 0, pageStudy
	a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: "s0"}
	a.listening.Blind = blindHints
	a.translateSentence("s0")
	if tr.calls != 0 {
		t.Fatal("blind listening must not request a translation")
	}
}
