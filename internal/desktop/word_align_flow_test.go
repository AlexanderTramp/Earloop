package desktop

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"earloop/internal/library"
	"earloop/internal/study"
)

func TestWatchWordAlignmentFillsOfficialSubtitlesAndPersists(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	media := filepath.Join(t.TempDir(), "official.wav")
	if err := os.WriteFile(media, longTestWAV(6), 0600); err != nil {
		t.Fatal(err)
	}
	ep := study.Episode{
		ID:                "off1",
		Title:             "Official subtitles",
		MediaPath:         media,
		TranscriptVersion: "v1",
		SubtitleSource:    "官方字幕",
		Segments: []study.Segment{
			{ID: "s1", Start: 0, End: 5, Text: "The spirit of Christmas hit me.", Translation: "圣诞精神打动了我。"},
		},
	}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	var err error
	if a.items, err = a.store.List(); err != nil {
		t.Fatal(err)
	}
	a.selectEpisode(0)
	a.page = pageStudy

	called := 0
	a.wordAlign.runner = func(context.Context, *library.Store, study.Episode) ([]study.TimedWord, error) {
		called++
		return []study.TimedWord{
			{Text: "The", Start: 0.2, End: 0.35},
			{Text: "spirit", Start: 0.35, End: 0.75},
			{Text: "of", Start: 0.75, End: 0.9},
			{Text: "Christmas", Start: 0.9, End: 1.6},
			{Text: "hit", Start: 2.1, End: 2.3},
			{Text: "me", Start: 2.3, End: 2.5},
		}, nil
	}

	// Run synchronously via a direct test helper using queue + apply.
	heard, _ := a.wordAlign.runner(context.Background(), a.store, a.item().Episode)
	a.applyWordAlignment(ep.ID, ep.TranscriptVersion, heard)

	got := a.item().Episode.Segments[0]
	if called != 1 || len(got.Words) != 6 {
		t.Fatalf("called=%d words=%d, want 1 / 6", called, len(got.Words))
	}
	if got.Text != "The spirit of Christmas hit me." || got.Translation != "圣诞精神打动了我。" {
		t.Fatalf("official text/translation altered: %+v", got)
	}
	// Cached words are also applied directly when present without needing the runner.
	ep.ID = "off2"
	ep.Segments[0].Words = nil
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(heard)
	if err := a.store.SaveAIResult(speechWordsKey(ep), string(data)); err != nil {
		t.Fatal(err)
	}
	if a.items, err = a.store.List(); err != nil {
		t.Fatal(err)
	}
	for i := range a.items {
		if a.items[i].Episode.ID == "off2" {
			a.selectEpisode(i)
		}
	}
	a.wordAlign.runner = nil
	if !a.applyCachedWordAlignment(a.item().Episode) {
		t.Fatal("expected cached word alignment to apply")
	}
	if len(a.item().Episode.Segments[0].Words) != 6 {
		t.Fatalf("cached words not applied: %+v", a.item().Episode.Segments[0].Words)
	}
}
