package desktop

import (
	"context"
	"fmt"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// designSentences are the lines of the design fixture: short, long, and with a
// translation, like an episode of a talk.
var designSentences = []string{
	"It starts with a simple question.",
	"What do you want to achieve?",
	"Let's talk about your goals.",
	"How can you learn English in 2027 without wasting a single hour on lessons that were never meant for you?",
	"And most people I think would probably think of themselves as being a low B2 level in English.",
	"Now the first step is to listen every day.",
	"Then you repeat what you heard, out loud.",
	"After that, you write it down from memory.",
	"Check it against the original and fix every word.",
	"Do it again tomorrow with a new sentence.",
	"The habit matters more than the length of the session.",
	"That is the whole method.",
}

// designApp is the study page of a talk with a picture: twelve sentences, the
// video's poster on the stage, the dictation open on the fourth sentence of a
// round of ten, the first three of them done on their own.
func designApp(t *testing.T, mode study.Mode) *app {
	t.Helper()
	a := docsApp(t)
	segments := make([]study.Segment, len(designSentences))
	for i, text := range designSentences {
		segments[i] = study.Segment{ID: fmt.Sprint(i + 1), Start: float64(2 * i), End: float64(2 * (i + 1)), Text: text, Translation: "译文：" + text[:6]}
	}
	item := a.item()
	item.Episode.Segments, item.Episode.TranscriptVersion = segments, "design-v1"
	item.Episode.SourceURL = "https://www.youtube.com/watch?v=ZUk7GSNqLmQ"
	item.Episode.Title, item.Episode.Source = "How you can learn English in 2027", "YouTube · English with Evie"
	if err := a.store.SaveEpisode(item.Episode); err != nil {
		t.Fatal(err)
	}
	id := item.Episode.ID
	a.pictures = pictureState{cancels: map[string]context.CancelFunc{id: func() {}}, status: map[string]string{id: "正在下载视频 12.0%"}, ready: map[string]fingerprint{}}
	a.media = mediaUsable
	a.invalidatePracticeUnits()
	a.setMode(mode)
	a.seek(0, false)
	a.startRound(10, false)
	if mode == study.Dictation {
		for i := 0; i < 3; i++ {
			a.seek(i, false)
			a.answer = designSentences[i]
			a.gradeAnswer()
		}
		a.seek(3, false)
		a.answer, a.grade, a.revealed = "", nil, false
	}
	a.celebration = time.Time{}
	a.showStudy()
	return a
}

// designShot renders the design fixture at one size and saves it.
func designShot(t *testing.T, a *app, scene string, size [2]int) *ui.Tester {
	t.Helper()
	tt := newTester(a, size[0], size[1])
	for range 4 {
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
	}
	tt.Frame()
	saveScreenshot(t, tt, scene, size)
	return tt
}

// The playback page follows the confirmed design: the title and the mode
// switch lie within the practice column, whose right edge is the picture's;
// the round heads the sentence list, which is a gray column to the edge of the
// window; sentences done on their own are ticked, those not reached stay hidden.
func TestPlaybackPageFollowsTheDesign(t *testing.T) {
	for _, size := range homeSizes {
		a := designApp(t, study.Dictation)
		tt := designShot(t, a, "design-dictation", size)
		for _, want := range []string{"观看聆听", "口语跟读", "听写练习", "本轮 4 / 10"} {
			if !tt.HasText(want) {
				t.Fatalf("%v: %q is missing: %v", size, want, tt.Texts())
			}
		}

		// The mode switch ends where the seek row does: both are the
		// practice column's right edge.
		last, ok := tt.AccessByRole(ui.RoleRadio, "听写练习")
		if !ok {
			t.Fatalf("%v: the mode tabs are missing", size)
		}
		loop, ok := tt.AccessByRole(ui.RoleButton, "单句循环")
		if !ok {
			t.Fatalf("%v: the loop button is missing", size)
		}
		if edge, want := last.Bounds.X+last.Bounds.W, loop.Bounds.X+loop.Bounds.W; edge < want-14 || edge > want+14 {
			t.Fatalf("%v: the mode switch ends at %v, the seek row at %v", size, edge, want)
		}

		// The sentences done on their own are ticked from the round, and
		// no sentence that was not reached shows its text.
		for i := range 3 {
			if a.sentenceMark(i) != markDone {
				t.Fatalf("%v: sentence %d is not ticked", size, i+1)
			}
		}
		if a.sentenceMark(5) != markNone {
			t.Fatalf("%v: a sentence not reached is marked", size)
		}
		for _, text := range designSentences[4:] {
			if tt.HasText(text) {
				t.Fatalf("%v: the list leaks %q during dictation", size, text)
			}
		}
		if !tt.HasText("本轮练习") && !tt.HasText("本轮 4 / 10") {
			t.Fatalf("%v: the round does not head the list", size)
		}
		if _, ok := tt.AccessByRole(ui.RoleMenuButton, "更多字幕操作"); !ok {
			t.Fatalf("%v: the more menu is missing", size)
		}

		// With the list folded the round entry stays at the top.
		studyClick(t, tt, "收起句子列表")
		tt.Advance(time.Second)
		if !tt.HasText("本轮 4 / 10") {
			t.Fatalf("%v: folding the list lost the round entry", size)
		}
		saveScreenshot(t, tt, "design-folded", size)
	}
}
