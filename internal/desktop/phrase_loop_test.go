package desktop

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func longTestWAV(secs int) []byte {
	const sampleRate = 44100
	const byteRate = sampleRate * 2
	dataLen := uint32(secs * byteRate)
	var pcm bytes.Buffer
	pcm.WriteString("RIFF")
	binary.Write(&pcm, binary.LittleEndian, uint32(36)+dataLen)
	pcm.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(sampleRate), uint32(byteRate), uint16(2), uint16(16)} {
		binary.Write(&pcm, binary.LittleEndian, v)
	}
	pcm.WriteString("data")
	binary.Write(&pcm, binary.LittleEndian, dataLen)
	pcm.Write(make([]byte, dataLen))
	return pcm.Bytes()
}

func phraseTestApp(t *testing.T) *app {
	t.Helper()
	a := newImportTestApp(t, podcastServer(t))
	media := filepath.Join(t.TempDir(), "phrase.wav")
	if err := os.WriteFile(media, longTestWAV(22), 0600); err != nil {
		t.Fatal(err)
	}
	seg1 := study.Segment{
		ID:    "s1",
		Start: 10.0,
		End:   16.0,
		Text:  "So, the reviews are what other people are saying about it.",
		Words: []study.TimedWord{
			{Text: "So,", Start: 10.0, End: 10.3},
			{Text: "the", Start: 10.3, End: 10.5},
			{Text: "reviews", Start: 10.5, End: 11.1},
			{Text: "are", Start: 11.1, End: 11.3},
			{Text: "what", Start: 11.3, End: 11.6},
			{Text: "other", Start: 11.6, End: 12.0},
			{Text: "people", Start: 12.0, End: 12.5},
			{Text: "are", Start: 12.5, End: 12.8},
			{Text: "saying", Start: 12.8, End: 13.5},
			{Text: "about", Start: 13.5, End: 14.2},
			{Text: "it.", Start: 14.2, End: 15.0},
		},
	}
	seg2 := study.Segment{ID: "s2", Start: 16.0, End: 20.0, Text: "Next sentence here."}
	if err := a.store.SaveEpisode(study.Episode{
		ID:                "phrase",
		Title:             "Connected speech",
		MediaPath:         media,
		TranscriptVersion: "v1",
		Segments:          []study.Segment{seg1, seg2},
	}); err != nil {
		t.Fatal(err)
	}
	var err error
	if a.items, err = a.store.List(); err != nil {
		t.Fatal(err)
	}
	a.selectEpisode(0)
	a.page = pageStudy
	// Prevent the 2-second wall-clock auto-save in tick() from overwriting
	// Session.Position with real-time playback drift mid-Key() on slow CI runners.
	a.lastSave = time.Now().Add(time.Minute)
	return a
}

func waitPlayerPos(t *testing.T, a *app, tt *ui.Tester, want float64) {
	t.Helper()
	a.player.Pause()
	a.player.Seek(seconds(want))
	a.seekSettles = time.Now().Add(180 * time.Millisecond)
	a.item().Session.Position = want
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if math.Abs(a.player.Position().Seconds()-want) < 0.05 {
			tt.Frame()
			return
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	t.Fatalf("player did not settle at %.2fs, got %.2fs", want, a.player.Position().Seconds())
}

func TestMicroRewindZClampsToSentenceStart(t *testing.T) {
	a := phraseTestApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	waitPlayerPos(t, a, tt, 13.0)

	// Z rewinds 1.5 s inside the current sentence.
	tt.Key(0, ui.KeyZ)
	if got := a.item().Session.Position; math.Abs(got-11.5) > 0.1 {
		t.Fatalf("after first Z: pos = %.2f, want ~11.50", got)
	}
	if !a.player.Playing() {
		t.Fatal("Z should start playback")
	}
	a.player.Pause()

	// Second Z steps back another 1.5 s to 10.0 (sentence start).
	waitPlayerPos(t, a, tt, 11.5)
	tt.Key(0, ui.KeyZ)
	if got := a.item().Session.Position; math.Abs(got-10.0) > 0.1 {
		t.Fatalf("after second Z: pos = %.2f, want ~10.00", got)
	}
	a.player.Pause()

	// Third Z stays clamped at 10.0 and never jumps to a previous sentence.
	waitPlayerPos(t, a, tt, 10.0)
	tt.Key(0, ui.KeyZ)
	if got := a.item().Session.Position; math.Abs(got-10.0) > 0.1 || a.segment().ID != "s1" {
		t.Fatalf("after third Z: pos = %.2f, seg = %q, want ~10.00 / s1", got, a.segment().ID)
	}
	a.player.Pause()
}

func TestSlowReplayXSlowsTemporarilyAndAutoRestoresRate(t *testing.T) {
	a := phraseTestApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	waitPlayerPos(t, a, tt, 13.5)

	// X rewinds 1.5 s and drops rate to 0.75x temporarily.
	tt.Key(0, ui.KeyX)
	if got := a.item().Session.Position; math.Abs(got-12.0) > 0.1 {
		t.Fatalf("after X: pos = %.2f, want ~12.00", got)
	}
	a.player.Pause()
	tt.Frame()
	if !a.slowReplay.active || a.effectiveRate() != 0.75 {
		t.Fatalf("slowReplay = %+v, effectiveRate = %v, want active @ 0.75", a.slowReplay, a.effectiveRate())
	}
	if a.item().Session.Rate != 1 {
		t.Fatalf("saved session rate mutated to %v, want 1", a.item().Session.Rate)
	}
	if !tt.HasText("0.75×") {
		t.Fatalf("speed button should reflect temporary 0.75×")
	}

	// Pressing X again extends the rewind window without losing the restore point (13.5).
	waitPlayerPos(t, a, tt, 12.0)
	tt.Key(0, ui.KeyX)
	if got := a.item().Session.Position; math.Abs(got-10.5) > 0.1 {
		t.Fatalf("after second X: pos = %.2f, want ~10.50", got)
	}
	a.player.Pause()
	if math.Abs(a.slowReplay.until-13.5) > 0.1 {
		t.Fatalf("slowReplay.until = %.2f, want ~13.50", a.slowReplay.until)
	}

	// Once playback passes 13.5 s, rate restores to 1x automatically.
	a.tickSlowReplay(13.6)
	tt.Frame()
	if a.slowReplay.active || a.effectiveRate() != 1 {
		t.Fatalf("after restore: slowReplay = %+v, rate = %v", a.slowReplay, a.effectiveRate())
	}
	if !tt.HasText("1×") {
		t.Fatalf("speed button should return to 1×")
	}
}

func TestCaptionDragSelectStartsPhraseLoopAndEscExits(t *testing.T) {
	a := phraseTestApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()
	tt.Frame() // second frame populates committed word handle bounds

	// Locate "saying" (index 8) and "about" (index 9) in the caption.
	sayingRect, ok := tt.Find("saying")
	if !ok {
		t.Fatal("caption word 'saying' not found")
	}
	aboutRect, ok := tt.Find("about")
	if !ok {
		t.Fatal("caption word 'about' not found")
	}

	// Drag across "saying" -> "about" and verify live drag highlight updates
	// BEFORE release.
	tt.Press(sayingRect.X+sayingRect.W/2, sayingRect.Y+sayingRect.H/2)
	tt.Move(aboutRect.X+aboutRect.W/2, aboutRect.Y+aboutRect.H/2)
	if !a.phrase.dragging || a.phrase.dragCurrent != 9 || !a.phraseWordSelected("s1", 8) || !a.phraseWordSelected("s1", 9) {
		t.Fatalf("live drag did not highlight swept words: dragging=%v anchor=%d cur=%d", a.phrase.dragging, a.phrase.dragAnchor, a.phrase.dragCurrent)
	}
	tt.Release(aboutRect.X+aboutRect.W/2, aboutRect.Y+aboutRect.H/2)
	tt.Frame()

	if !a.phraseLoopActive() {
		t.Fatalf("expected phrase loop active after drag, state = %+v", a.phrase)
	}
	if a.lookup.target != nil {
		t.Fatalf("drag should not open word lookup popover")
	}
	if a.phrase.fromWord != 8 || a.phrase.toWord != 9 {
		t.Fatalf("phrase words = [%d..%d], want [8..9]", a.phrase.fromWord, a.phrase.toWord)
	}
	// Exact word times for saying (12.8)..about (14.2) with tight padding (-0.04 / +0.06).
	if math.Abs(a.phrase.start-12.76) > 0.05 || math.Abs(a.phrase.end-14.26) > 0.05 {
		t.Fatalf("phrase range = [%.2f..%.2f], want ~[12.76..14.26]", a.phrase.start, a.phrase.end)
	}
	if !tt.HasText("局部循环") || !tt.HasText("0.75× 慢听") {
		t.Fatalf("phrase loop bar not shown")
	}

	// Toggle 0.75x slow on the phrase loop bar.
	if err := tt.Click("0.75× 慢听"); err != nil {
		t.Fatal(err)
	}
	if !a.phrase.slow || a.effectiveRate() != 0.75 {
		t.Fatalf("phrase slow = %v, rate = %v, want true / 0.75", a.phrase.slow, a.effectiveRate())
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	saveScreenshot(t, tt, "phrase-loop", [2]int{1340, 900})

	// Reaching phrase end wraps back to phrase start.
	if !a.wrapPhraseLoop(a.phrase.end + 0.05) {
		t.Fatal("wrapPhraseLoop did not wrap past phrase end")
	}
	if math.Abs(a.item().Session.Position-a.phrase.start) > 0.1 {
		t.Fatalf("wrapped pos = %.2f, want ~%.2f", a.item().Session.Position, a.phrase.start)
	}
	// Even during onset padding before the first selected word, karaoke stays
	// clamped inside [fromWord..toWord] and never flashes the preceding word.
	waitPlayerPos(t, a, tt, a.phrase.start)
	if got := a.karaokeWordIndex(a.segment()); got < a.phrase.fromWord || got > a.phrase.toWord {
		t.Fatalf("karaokeWordIndex at phrase start = %d, want in [%d..%d]", got, a.phrase.fromWord, a.phrase.toWord)
	}

	// Pressing Esc exits the phrase loop (and restores 1x) without leaving the study page.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.phraseLoopActive() || a.effectiveRate() != 1 {
		t.Fatalf("Esc should exit phrase loop and restore rate: active=%v rate=%v", a.phraseLoopActive(), a.effectiveRate())
	}
	if a.page != pageStudy {
		t.Fatalf("Esc left study page instead of just closing phrase loop")
	}
}

func TestOptionClickCaptionWordSeeksDirectly(t *testing.T) {
	a := phraseTestApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()

	if err := tt.ClickWith(ui.Alt, "people"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.lookup.target != nil {
		t.Fatal("Option+Click should seek, not open dictionary lookup")
	}
	// "people" starts at 12.0 s with exact padding (-0.04 s) -> 11.96 s.
	if got := a.item().Session.Position; math.Abs(got-11.96) > 0.1 {
		t.Fatalf("Option+Click pos = %.2f, want ~11.96", got)
	}
	if !a.player.Playing() {
		t.Fatal("Option+Click should start playing")
	}
}
