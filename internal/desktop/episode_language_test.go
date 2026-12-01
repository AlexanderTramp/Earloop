package desktop

import (
	"testing"

	"earloop/internal/study"
)

func TestOnlyEnglishEpisodesGetPracticeAndGrammar(t *testing.T) {
	a, asked, _ := grammarTestApp(t)
	a.prefs.GrammarAI = true
	tt := newTester(a, 1340, 900)
	tt.Frame()
	for _, text := range []string{"听写练习", "口语跟读", "语法分析"} {
		if !tt.HasText(text) {
			t.Fatalf("an English episode offers %q", text)
		}
	}

	// The same episode in Chinese, left in dictation by an earlier visit.
	item := a.item()
	item.Session.Mode = study.Dictation
	for i := range item.Episode.Segments {
		item.Episode.Segments[i].Text = "这是一段中文内容，没有英文。"
	}
	asked.Store(0)
	tt.Frame()
	tt.Frame()
	if a.item().Session.Mode != study.Watch {
		t.Fatalf("mode = %v: a Chinese episode can only be watched", a.item().Session.Mode)
	}
	for _, text := range []string{"听写练习", "口语跟读", "语法分析"} {
		if tt.HasText(text) {
			t.Fatalf("a Chinese episode must not offer %q", text)
		}
	}
	if asked.Load() != 0 {
		t.Fatal("nothing is sent to the model for a Chinese episode")
	}
}

func TestIsEnglish(t *testing.T) {
	seg := func(texts ...string) study.Episode {
		var ep study.Episode
		for _, text := range texts {
			ep.Segments = append(ep.Segments, study.Segment{Text: text})
		}
		return ep
	}
	if !isEnglish(seg()) || !isEnglish(seg("Hello there.", "How are you?")) {
		t.Fatal("English, and an episode without sentences yet, count as English")
	}
	if isEnglish(seg("大家好，欢迎收听本期节目。", "今天我们聊一聊学习。")) {
		t.Fatal("Chinese is not English")
	}
}
