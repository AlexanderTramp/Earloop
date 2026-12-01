package desktop

import (
	"testing"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

const speechWordsSRT = `1
00:00:00,000 --> 00:00:00,200
 We

2
00:00:00,200 --> 00:00:00,400
 went

3
00:00:00,400 --> 00:00:00,600
 to

4
00:00:00,600 --> 00:00:00,800
 the

5
00:00:01,000 --> 00:00:01,300
 park

6
00:00:01,300 --> 00:00:01,600
 today.

7
00:00:02,200 --> 00:00:02,400
 It

8
00:00:02,400 --> 00:00:02,800
 rained.
`

func speechResegmentApp(t *testing.T) *app {
	t.Helper()
	a := focusTransportApp(t)
	a.exitFocus()
	a.setMode(study.Watch)
	installFakeTools(t, a)
	a.prefs.Model = "base.en"
	t.Setenv("ASR_SUBTITLES", speechWordsSRT)
	item := a.item()
	item.Episode.Segments = []study.Segment{
		{ID: "x1", Start: 0, End: 1, Text: "We went to the"},
		{ID: "x2", Start: 1, End: 3, Text: "park today. It rained."},
	}
	item.Episode.TranscriptVersion = "speech-v1"
	item.Session.SegmentID, item.Session.Practice = "x1", nil
	if err := a.store.SaveEpisode(item.Episode); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSpeechResegmentMergesAndSplitsFromTheAudio(t *testing.T) {
	a := speechResegmentApp(t)
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a.resetSegmentation()
		a.subtitleFixOpen = true
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		if !tt.HasText("按语音重新断句") || !tt.HasText("开始语音断句") {
			t.Fatalf("%v: the speech correction is not offered", size)
		}
		if err := tt.Click("开始语音断句"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasText("应用语音断句") || !tt.HasText("当前 2 句 → 2 句") {
			t.Fatalf("%v: no preview: %+v", size, a.segmentation.speech)
		}
		focusVideoScreenshot(t, tt, "speech-resegment", size)
		if got := a.item().Episode.Segments; len(got) != 2 || got[0].Text != "We went to the" {
			t.Fatalf("a preview must not change the transcript: %+v", got)
		}
		if err := tt.Click("应用语音断句"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		got := a.item().Episode.Segments
		if len(got) != 2 || got[0].Text != "We went to the park today." || got[1].Text != "It rained." {
			t.Fatalf("%v: segments = %+v", size, got)
		}
		if got[0].ID != "x1" || a.item().Session.SegmentID != "x1" || a.segmentation.undo == nil {
			t.Fatalf("%v: identity or undo lost: %+v", size, got)
		}
		a.undoSegmentation()
		if got := a.item().Episode.Segments; got[0].Text != "We went to the" || got[1].Text != "park today. It rained." {
			t.Fatalf("%v: undo: %+v", size, got)
		}
	}
}

func TestSpeechResegmentCancelAndErrorsKeepTheTranscript(t *testing.T) {
	a := speechResegmentApp(t)
	a.resetSegmentation()
	a.item().Episode.Pending = &study.Pending{Done: 1, Total: 10}
	a.startSpeechResegment()
	if a.segmentation.speech == nil || a.segmentation.speech.running || a.segmentation.speech.segments != nil {
		t.Fatalf("a transcript still being recognised cannot be re-cut: %+v", a.segmentation.speech)
	}
	a.item().Episode.Pending = nil
	t.Setenv("ASR_SUBTITLES", "1\n00:00:00,000 --> 00:00:01,000\n unrelated chatter here\n")
	a.startSpeechResegment()
	job := a.segmentation.speech
	if job == nil || len(job.segments) != 0 || job.status == "" {
		t.Fatalf("speech that does not match must change nothing: %+v", job)
	}
	if got := a.item().Episode.Segments; got[0].Text != "We went to the" {
		t.Fatalf("transcript changed: %+v", got)
	}
}
