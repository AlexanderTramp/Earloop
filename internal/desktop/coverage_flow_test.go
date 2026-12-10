package desktop

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"earloop/internal/playback"
	"earloop/internal/study"
)

// partialApp is the study fixture with a silent recording of 200 s whose
// transcript is made as far as 20 s.
func partialApp(t *testing.T) *app {
	t.Helper()
	a := studyApp(t)
	wav := append(testWAV(), make([]byte, 200*32000)...)
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(wav)-44))
	media := filepath.Join(t.TempDir(), "long-silence.wav")
	if err := os.WriteFile(media, wav, 0600); err != nil {
		t.Fatal(err)
	}
	player, err := playback.Open(media)
	if err != nil {
		t.Fatal(err)
	}
	a.player.Close()
	a.player = player
	a.media = mediaUsable
	ep := &a.items[0].Episode
	ep.MediaPath = media
	ep.Segments = ep.Segments[:4]
	ep.Pending = &study.Pending{Done: 20, Total: 200, Language: "en"}
	if err := a.store.SaveEpisode(*ep); err != nil {
		t.Fatal(err)
	}
	return a
}

func srtAt(from float64, lines ...string) []byte {
	var b strings.Builder
	for i, line := range lines {
		start := from + float64(i)*3
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, srtClock(start), srtClock(start+2.5), line)
	}
	return []byte(b.String())
}

func srtClock(t float64) string {
	ms := int(t * 1000)
	return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

func TestSubtitlesAppendInPlaceAndKeepTheirIDs(t *testing.T) {
	a := partialApp(t)
	ep := a.items[0].Episode
	firstID := ep.Segments[0].ID
	a.applyRecognized(ep.ID, ep.TranscriptVersion, srtAt(20, "Next one.", "And another."), 20, 26, false)
	got := a.items[0].Episode
	if len(got.Segments) != 6 || got.Segments[0].ID != firstID || got.Pending.Done != 26 {
		t.Fatalf("the new sentences join the end: %d sentences, pending %+v", len(got.Segments), got.Pending)
	}
	if label := generatedLabel(got); !strings.HasPrefix(label, "已生成至 ") || strings.Contains(label, "待补") {
		t.Fatalf("label %q", label)
	}
	if units := a.sentenceUnits(); len(units) == 0 {
		t.Fatal("practice units are rebuilt")
	}
}

func TestAJumpAheadIsRecognisedFirstAndTheGapIsOwed(t *testing.T) {
	a := partialApp(t)
	id := a.items[0].Episode.ID
	a.player.Seek(150 * time.Second)
	cancelled := false
	a.rec.running, a.rec.episode, a.rec.cancel = true, id, func() { cancelled = true }
	a.watchCoverage()
	pending := a.items[0].Episode.Pending
	if !cancelled || !a.rec.restart || len(pending.Skipped) != 1 || pending.Done < 140 {
		t.Fatalf("the piece in progress restarts near the learner: cancelled %v, pending %+v", cancelled, pending)
	}
	if got := a.rec.around.Load(); got == 0 {
		t.Fatal("the worker must know where the learner is")
	}
	stored, _ := a.store.List()
	if len(stored[0].Episode.Pending.Skipped) != 1 {
		t.Fatal("the jump is saved, so that a restart goes on from it")
	}
	a.watchCoverage()
	if len(a.items[0].Episode.Pending.Skipped) != 1 {
		t.Fatal("a second frame at the same place does not skip again")
	}
}

func TestAJumpIsIgnoredWhilePausedOrWithoutTheWholeMedia(t *testing.T) {
	a := partialApp(t)
	id := a.items[0].Episode.ID
	a.player.Seek(150 * time.Second)
	a.rec.paused = map[string]bool{id: true}
	a.watchCoverage()
	if len(a.items[0].Episode.Pending.Skipped) != 0 {
		t.Fatal("a paused recognition stays where it is")
	}
}

func TestAPieceFromTheGapKeepsOrderAndAvoidsOverlap(t *testing.T) {
	a := partialApp(t)
	ep := a.items[0].Episode
	a.items[0].Episode.Pending = &study.Pending{Done: 150, Total: 200, Language: "en", Skipped: []study.Span{{From: 20, To: 150}}}
	version := ep.TranscriptVersion
	a.applyRecognized(ep.ID, version, srtAt(150, "Far line.", "Farther line."), 150, 156, false)
	a.applyRecognized(ep.ID, version, srtAt(20, "Gap line.", "Another gap line."), 20, 40, false)
	got := a.items[0].Episode
	for i := 1; i < len(got.Segments); i++ {
		if got.Segments[i].Start < got.Segments[i-1].Start {
			t.Fatalf("sentences are in time order: %+v", got.Segments)
		}
	}
	seen := map[string]bool{}
	for _, s := range got.Segments {
		if seen[s.ID] {
			t.Fatalf("a sentence ID repeats: %q", s.ID)
		}
		seen[s.ID] = true
	}
	if len(got.Pending.Skipped) != 1 || got.Pending.Skipped[0].From != 40 {
		t.Fatalf("the filled part of the gap is no longer owed: %+v", got.Pending.Skipped)
	}
}

func TestALatePieceOfAnotherTranscriptIsDropped(t *testing.T) {
	a := partialApp(t)
	ep := a.items[0].Episode
	a.applyRecognized(ep.ID, "an-older-version", srtAt(20, "Late."), 20, 24, false)
	if len(a.items[0].Episode.Segments) != 4 || a.items[0].Episode.Pending.Done != 20 {
		t.Fatalf("a result for a transcript that changed must not join: %+v", a.items[0].Episode.Pending)
	}
	a.applyRecognized("deleted", ep.TranscriptVersion, srtAt(20, "Late."), 20, 24, false)
	if len(a.items[0].Episode.Segments) != 4 {
		t.Fatal("a result for a deleted episode must not join")
	}
}

func TestAnUngeneratedStretchIsNeverTheEndOfARound(t *testing.T) {
	a := partialApp(t)
	a.startRound(5, false)
	r, span, ok := a.activeRound()
	if !ok {
		t.Fatal("no round")
	}
	a.completeRound()
	if a.item().Session.Finishes != 0 {
		t.Fatal("running out of generated sentences is not finishing the episode")
	}
	if next := a.roundNextOf(r, span); next.line != "后续字幕准备中" || next.begin {
		t.Fatalf("the round must wait for the subtitles to come: %+v", next)
	}
	a.items[0].Episode.Pending = nil
	a.invalidatePracticeUnits()
	if next := a.roundNextOf(r, span); next.line == "后续字幕准备中" {
		t.Fatalf("a whole transcript ends the episode: %+v", next)
	}
}

func TestCoverageLineAndFooterShowWhatIsMade(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := partialApp(t)
		a.items[0].Episode.Pending = &study.Pending{Done: 150, Total: 200, Language: "en", Skipped: []study.Span{{From: 20, To: 150}}}
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		if _, found := tt.Find("已生成至 " + clock(150) + "，另有 1 段待补"); !found {
			t.Fatalf("%v: the coverage line says how far subtitles are made: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "coverage-partial", size)
		a.items[0].Episode.Pending = nil
		tt.Frame()
		if tt.HasText("已生成至") {
			t.Fatal("a whole transcript says nothing of coverage")
		}
	}
}
