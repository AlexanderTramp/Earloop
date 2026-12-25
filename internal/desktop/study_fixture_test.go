package desktop

import (
	"encoding/binary"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/playback"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// appendRecognized feeds one recognised piece into an episode the way the
// recognition worker does: from where coverage had reached, in the current
// transcript version. Production calls applyRecognized with the values its
// job captured; the tests derive them from the episode instead.
func (a *app) appendRecognized(id string, srt []byte, next float64, done bool) {
	from := 0.0
	if item, ok := a.itemByID(id); ok && item.Episode.Pending != nil {
		from = item.Episode.Pending.Done
		a.applyRecognized(id, item.Episode.TranscriptVersion, srt, from, next, done)
	}
}

// studyApp is the study page on a synthetic episode: five invented sentences
// and 27 seconds of silence. It uses the real native audio transport, session
// store, and rendered controls.
func studyApp(t *testing.T) *app {
	t.Helper()
	return studyAppWithAudio(t, 27)
}

func studyAppWithAudio(t *testing.T, seconds int) *app {
	t.Helper()
	store, err := library.Open(filepath.Join(t.TempDir(), "study.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	wav := append(testWAV(), make([]byte, (seconds-1)*16000)...)
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(wav)-44))
	media := filepath.Join(t.TempDir(), "synthetic-study-silence.wav")
	if err := os.WriteFile(media, wav, 0600); err != nil {
		t.Fatal(err)
	}
	ep := study.Episode{
		ID: "synthetic-study", Title: "Synthetic study practice fixture", Source: "Synthetic silent audio", MediaPath: media, TranscriptVersion: "synthetic-v1",
		Segments: []study.Segment{
			{ID: "1", Start: 0, End: 4, Text: "This is the synthetic opening context."},
			{ID: "2", Start: 4, End: 9, Text: "We can practise one short passage."},
			{ID: "3", Start: 9, End: 14, Text: "Each sentence keeps its full ending."},
			{ID: "4", Start: 14, End: 20, Text: "Then we can choose what to do next."},
			{ID: "5", Start: 20, End: 27, Text: "This is the synthetic closing context."},
		},
	}
	if err := store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a := &app{
		store: store, current: 0, dataDir: t.TempDir(), bookmarks: map[string]bool{}, prefs: defaultPreferences,
		items: []library.Item{{Episode: ep, Session: study.Session{
			Mode: study.Watch, Rate: 1, SegmentID: "2", Position: 4,
		}}},
	}
	a.prefs.StarMode = false
	a.prefs.WordAI = false
	a.prefs.GrammarAI = false
	a.player, err = playback.Open(media)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.close)
	a.seek(1, false)
	a.persistPractice()
	a.showStudy()
	return a
}

func studyClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
}

// hoverSentence rests the pointer on a sentence of the list, which is what
// shows its tools (mark, analyse, more).
func hoverSentence(t *testing.T, tt *ui.Tester, id string) {
	t.Helper()
	row, ok := tt.AccessByRole(ui.RoleButton, "定位句子 "+id)
	if !ok {
		t.Fatalf("sentence %s is not in the list", id)
	}
	tt.Move(row.Bounds.X+row.Bounds.W/2, row.Bounds.Y+row.Bounds.H/2)
	tt.Frame()
}

func assertNear(t *testing.T, name string, got, want float32) {
	t.Helper()
	if delta := got - want; delta < -2 || delta > 2 {
		t.Fatalf("%s = %.1f, want %.1f", name, got, want)
	}
}

// waitUntil polls cond until it returns true or timeout elapses, avoiding
// fixed sleeps and duplicated deadline loops across tests.
func waitUntil(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %v waiting for %s", timeout, desc)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// seekPlayerNow moves the player directly to pos seconds and clears the seek
// debounce window so the next frame observes the target position.
func seekPlayerNow(a *app, pos float64) {
	a.player.Seek(seconds(pos))
	a.seekSettles = time.Time{}
}

// saveScreenshot writes the rendered page to $EARLOOP_SCREENSHOT_DIR, when set.
func saveScreenshot(t *testing.T, tt *ui.Tester, scene string, size [2]int) {
	t.Helper()
	dir := os.Getenv("EARLOOP_SCREENSHOT_DIR")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s-%dx%d.png", scene, size[0], size[1])))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, tt.Image())
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("save screenshot: %v, close: %v", err, closeErr)
	}
}
