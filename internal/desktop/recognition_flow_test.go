package desktop

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"earloop/internal/study"
)

func texts(ep study.Episode) string {
	var parts []string
	for _, s := range ep.Segments {
		parts = append(parts, s.Text)
	}
	return strings.Join(parts, "|")
}

func importLongRecording(t *testing.T) (*app, study.Episode) {
	t.Helper()
	t.Setenv("PIECES", "1")
	t.Setenv("LISTING", "  Duration: 00:01:30.00, start: 0.000000, bitrate: 64 kb/s")
	a := newImportTestApp(t, podcastServer(t))
	installFakeTools(t, a)
	a.prefs = a.jobPrefs
	out, err := a.workPaths(context.Background(), func(string) {}, []string{writeMedia(t, "long.wav", testWAV())})
	if err != nil || len(out.episodes) != 1 {
		t.Fatalf("%+v, %v", out, err)
	}
	return a, out.episodes[0].episode
}

func TestLongRecordingOpensWithItsFirstSentences(t *testing.T) {
	_, ep := importLongRecording(t)
	if texts(ep) != "First.|Second." {
		t.Fatalf("a sentence cut off by the end of the piece must wait for the next one: %s", texts(ep))
	}
	want := study.Pending{Done: 55, Total: 90, Language: "auto"}
	if ep.Pending == nil || !reflect.DeepEqual(*ep.Pending, want) || ep.TranscriptVersion != study.RecognizedVersion(ep.ID) {
		t.Fatalf("pending = %+v, version %q", ep.Pending, ep.TranscriptVersion)
	}
}

func TestRestOfARecordingIsAppendedInTheBackground(t *testing.T) {
	a, ep := importLongRecording(t)
	first := ep.Segments[0].ID
	a.applyOutcome(outcome{episodes: []importedEpisode{{episode: ep}}})

	stored, err := a.store.List()
	if err != nil || len(stored) != 1 {
		t.Fatalf("%v, %v", stored, err)
	}
	got := stored[0].Episode
	if texts(got) != "First.|Second.|Third." || got.Pending != nil {
		t.Fatalf("stored %s, pending %+v, err %q", texts(got), got.Pending, a.err)
	}
	if got.Segments[0].ID != first {
		t.Fatalf("sentences must keep their IDs while the transcript grows")
	}
	if got.Segments[2].Start != 55.5 {
		t.Fatalf("the third sentence is timed from the start of the recording: %+v", got.Segments[2])
	}
	if a.recognizing(got.ID) || a.err != "" {
		t.Fatalf("recognising = %v, err = %q", a.recognizing(got.ID), a.err)
	}
	resumed, finished, piece := false, false, false
	for _, entry := range performanceEntries(t, a.dataDir) {
		if entry.Event == "transcription" && entry.Status == "resumed" {
			resumed = true
		}
		if entry.Event == "transcription" && entry.Status == "completed" {
			finished = true
		}
		if entry.Event == "transcription_piece" && entry.FromSeconds == 55 && entry.Final {
			piece = true
		}
	}
	if !resumed || !finished || !piece {
		t.Fatalf("background transcription was not fully logged: resumed=%t finished=%t piece=%t", resumed, finished, piece)
	}
}

func TestUnfinishedTranscriptResumesWhenTheAppStarts(t *testing.T) {
	a, ep := importLongRecording(t)
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	items, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	a.items = items
	a.resumeRecognition()
	if got, _ := a.itemByID(ep.ID); got.Episode.Pending != nil || texts(got.Episode) != "First.|Second.|Third." {
		t.Fatalf("%s, %+v", texts(got.Episode), got.Episode.Pending)
	}
}

func TestDeletingAnEpisodeStopsItsRecognition(t *testing.T) {
	a, ep := importLongRecording(t)
	a.rec.queue = []string{ep.ID, "other"}
	a.stopRecognition(ep.ID)
	if a.recognizing(ep.ID) || !a.recognizing("other") {
		t.Fatalf("queue = %v", a.rec.queue)
	}
}

func TestRecognitionLabel(t *testing.T) {
	ep := study.Episode{Pending: &study.Pending{Done: 65, Total: 3600}}
	if got := recognitionLabel(ep, true); got != "转写中 01:05 / 1:00:00" {
		t.Fatalf("label = %q", got)
	}
	if got := recognitionLabel(ep, false); got != "继续转写 01:05 / 1:00:00" {
		t.Fatalf("label = %q", got)
	}
	if recognitionLabel(study.Episode{}, false) != "" {
		t.Fatal("a complete transcript has no label")
	}
}
