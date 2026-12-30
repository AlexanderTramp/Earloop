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
	return a
}

func TestPlanRewindPureLogic(t *testing.T) {
	seg := study.Segment{ID: "s1", Start: 10.0, End: 16.0}

	// Z rewinds 1.5 s inside the sentence.
	p1 := planRewind(seg, 13.0, 1.0, false, slowReplayState{})
	if math.Abs(p1.target-11.5) > 1e-6 || p1.hint != "↺ -1.5s" || p1.slow.active {
		t.Fatalf("first Z plan = %+v, want target=11.5 hint=↺ -1.5s", p1)
	}

	// Second Z steps back to sentence start and shows "已到句首".
	p2 := planRewind(seg, p1.target, 1.0, false, slowReplayState{})
	if math.Abs(p2.target-10.0) > 1e-6 || p2.hint != "已到句首" {
		t.Fatalf("second Z plan = %+v, want target=10.0 hint=已到句首", p2)
	}

	// Third Z stays clamped at sentence start.
	p3 := planRewind(seg, 10.0, 1.0, false, slowReplayState{})
	if math.Abs(p3.target-10.0) > 1e-6 || p3.hint != "已到句首" {
		t.Fatalf("third Z plan = %+v, want clamped at 10.0", p3)
	}

	// X rewinds 1.5 s, activates temporary 0.75x slow replay until trigger point.
	x1 := planRewind(seg, 13.5, 1.0, true, slowReplayState{})
	if math.Abs(x1.target-12.0) > 1e-6 || !x1.slow.active || x1.slow.rate != 0.75 || math.Abs(x1.slow.until-13.5) > 1e-6 {
		t.Fatalf("first X plan = %+v, want target=12.0 rate=0.75 until=13.5", x1)
	}

	// Second X extends rewind window without losing the original restore point (13.5).
	x2 := planRewind(seg, 12.0, 1.0, true, x1.slow)
	if math.Abs(x2.target-10.5) > 1e-6 || !x2.slow.active || math.Abs(x2.slow.until-13.5) > 1e-6 {
		t.Fatalf("second X plan = %+v, want target=10.5 until=13.5", x2)
	}

	// X near sentence start still gives a 1.5 s slow window forward.
	xStart := planRewind(seg, 10.0, 1.0, true, slowReplayState{})
	if math.Abs(xStart.target-10.0) > 1e-6 || math.Abs(xStart.slow.until-11.5) > 1e-6 {
		t.Fatalf("start X plan = %+v, want target=10.0 until=11.5", xStart)
	}
}

func TestMicroRewindZClampsToSentenceStart(t *testing.T) {
	a := phraseTestApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()

	// A starts playback inside the current sentence and never leaves it.
	a.item().Session.Position = 13.0
	a.seekSettles = time.Now().Add(time.Minute)
	tt.Key(0, ui.KeyA)
	if !a.player.Playing() {
		t.Fatal("A should start playback")
	}
	if a.phrase.rewindHint != "↺ -1.5s" || a.segment().ID != "s1" {
		t.Fatalf("after A mid-sentence: hint=%q seg=%q", a.phrase.rewindHint, a.segment().ID)
	}
	a.player.Pause()

	// A at sentence start stays clamped on s1 and reports "已到句首".
	a.item().Session.Position = 10.0
	a.seekSettles = time.Now().Add(time.Minute)
	tt.Key(0, ui.KeyA)
	if a.phrase.rewindHint != "已到句首" || a.segment().ID != "s1" {
		t.Fatalf("after A at start: hint=%q seg=%q, want 已到句首 / s1", a.phrase.rewindHint, a.segment().ID)
	}
	a.player.Pause()
}

func TestSlowReplayXSlowsTemporarilyAndAutoRestoresRate(t *testing.T) {
	a := phraseTestApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()

	// S activates temporary 0.75x slow replay without mutating saved session rate.
	a.item().Session.Position = 13.5
	a.seekSettles = time.Now().Add(time.Minute)
	tt.Key(0, ui.KeyS)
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

	// Once playback passes the restore point, rate restores to 1x automatically.
	a.tickSlowReplay(a.slowReplay.until + 0.1)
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
	tt.Frame() // second frame populates committed popover bounds

	// Dragging selects the phrase and opens the lookup card without forcing a loop.
	if a.phraseLoopActive() {
		t.Fatalf("drag should not auto-start phrase loop, state = %+v", a.phrase)
	}
	if !a.phrase.card.open || a.phrase.card.from != 8 || a.phrase.card.to != 9 {
		t.Fatalf("drag should open phrase card for [8..9], got %+v", a.phrase.card)
	}
	if a.lookup.target != nil {
		t.Fatalf("drag should not open word lookup popover")
	}
	if err := tt.Click("循环听"); err != nil {
		t.Fatalf("loop button missing on phrase card: %v", err)
	}
	tt.Frame()
	if !a.phraseLoopActive() {
		t.Fatalf("expected phrase loop active after clicking 循环听, state = %+v", a.phrase)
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
	a.player.Pause()
	a.item().Session.Position = a.phrase.start
	a.seekSettles = time.Now().Add(time.Minute)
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

// seekTargetTester keeps the session at the requested seek target while
// drawing the follow-up frames. Native audio keeps playing in real time,
// which can otherwise advance past a short cue before a slow race build
// finishes dispatching the click.
func seekTargetTester(a *app) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		a.seekSettles = time.Now().Add(time.Minute)
		a.view(c)
	}, 1340, 900)
}

func TestOptionClickCaptionWordSeeksDirectly(t *testing.T) {
	a := phraseTestApp(t)
	tt := seekTargetTester(a)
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

func TestPhraseLoopSavesAndRemovesExpression(t *testing.T) {
	a := phraseTestApp(t)
	tt := newTester(a, 1340, 900)
	tt.Frame()

	seg := a.segment()
	if got := phraseLoopSpanText(seg, 8, 9); got != "saying about" {
		t.Fatalf("phraseLoopSpanText = %q, want %q", got, "saying about")
	}

	// Open phrase card for two words ("saying about") -> 收藏 saves it.
	a.openPhraseCard(seg, 8, 9)
	tt.Frame()
	tt.Frame()

	if err := tt.Click("收藏"); err != nil {
		t.Fatalf("save button missing or failed: %v", err)
	}
	tt.Frame()
	picks, err := a.store.Picks(a.item().Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(picks) != 1 || picks[0].Kind != "expressions" || picks[0].Text != "saying about" || picks[0].SegmentID != seg.ID {
		t.Fatalf("picks after save = %+v", picks)
	}

	// Clicking again removes it from the expression collection.
	if err := tt.Click("已收藏"); err != nil {
		t.Fatalf("unsave button missing or failed: %v", err)
	}
	tt.Frame()
	picks, err = a.store.Picks(a.item().Episode.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(picks) != 0 {
		t.Fatalf("picks after unsave = %+v, want empty", picks)
	}

	// phraseLoopBar no longer carries a duplicate bookmark button.
	a.phrase.card.open = false
	a.phrase.active = true
	a.phrase.segmentID = seg.ID
	a.phrase.fromWord, a.phrase.toWord = 8, 9
	a.phrase.start, a.phrase.end = 12.76, 14.26
	tt.Frame()
	if err := tt.Click("收藏为表达"); err == nil {
		t.Fatal("phrase loop bar should not duplicate the expression bookmark button")
	}
}
