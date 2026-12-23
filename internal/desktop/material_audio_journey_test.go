package desktop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"earloop/internal/document"
	"earloop/internal/library"
	"earloop/internal/speech"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func audioJourneyFrames(tt *ui.Tester) {
	for range 3 {
		tt.Frame()
	}
}

func audioJourneyApp(t *testing.T, title string, texts []string) (*app, string, document.Document) {
	t.Helper()
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	a := &app{store: s, current: -1, bookmarks: map[string]bool{}, dataDir: t.TempDir(), prefs: defaultPreferences, page: pageLibrary}
	a.prefs.Workbench = workbenchOpen
	t.Cleanup(a.close)
	d := document.Document{Title: title, Format: "txt", FileHash: "audio-journey-file", BodyHash: "audio-journey-body"}
	for i, text := range texts {
		d.Sentences = append(d.Sentences, document.Sentence{ID: fmt.Sprintf("s%d", i+1), Text: text, First: i, Last: i})
	}
	id, err := s.ImportDocument(d, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	return a, id, d
}

func audioJourneyReopen(t *testing.T, s *library.Store, dataDir string) *app {
	t.Helper()
	items, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, dataDir: dataDir, current: -1, items: items, bookmarks: map[string]bool{}, prefs: defaultPreferences, page: pageLibrary}
	a.prefs.Workbench = workbenchOpen
	if err := a.reloadMaterials(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.close)
	return a
}

// audioJourneySound is the fake Kokoro output of one sentence: a tenth of a
// second of PCM at the offline sample rate, so every sentence gets the same
// known duration without a recorded fixture.
func audioJourneySound(t *testing.T) []int16 {
	t.Helper()
	samples := make([]int16, 2400)
	for i := range samples {
		samples[i] = int16(1000 - i%500)
	}
	return samples
}

func audioJourneyButton(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("button %q is missing: %v", name, tt.Texts())
	}
	return info.Bounds
}

// audioJourneyRun is the offline acceptance journey for reading a document
// aloud: the reader's narration action goes through the task interface with
// the real speech.NarrateOffline engine and fixed PCM as the fake synth.
func audioJourneyRun(t *testing.T, a *app, id string, doc document.Document, size [2]int, sound []int16) {
	t.Helper()
	var calls atomic.Int32
	a.narration.narrate = func(ctx context.Context, dir, narrationID string, d document.Document, voice string, progress func(int, int)) (study.Episode, error) {
		return speech.NarrateOffline(ctx, dir, narrationID, d, voice, func(ctx context.Context, text string) ([]int16, error) {
			if strings.TrimSpace(text) == "" {
				return nil, fmt.Errorf("empty narration text")
			}
			calls.Add(1)
			return sound, nil
		}, progress)
	}

	tt := ui.NewTester(a.view, size[0], size[1])
	audioJourneyFrames(tt)
	if a.page != pageLibrary {
		t.Fatalf("%v: did not start on the library: page=%d", size, a.page)
	}
	title := doc.Title
	if err := tt.Click(title); err != nil {
		t.Fatal(err)
	}
	audioJourneyFrames(tt)
	if a.page != pageDocument || a.reader.id != id {
		t.Fatalf("%v: document card did not open the reader: page=%d id=%q", size, a.page, a.reader.id)
	}

	// Choose a sentence before narrating so the reading position can be checked
	// after the narration and after reopening.
	if err := tt.Click(doc.Sentences[2].Text); err != nil {
		t.Fatal(err)
	}
	audioJourneyFrames(tt)
	if a.reader.current != 2 || storedSentence(t, a, id) != doc.Sentences[2].ID {
		t.Fatalf("%v: sentence selection failed: current=%d saved=%q", size, a.reader.current, storedSentence(t, a, id))
	}

	// The reader action asks for confirmation and sends nothing before it.
	generate := audioJourneyButton(t, tt, "生成朗读")
	wantW, wantH := documentSpeechActionWidth, float32(heightLarge)
	if vibrantOn {
		wantW, wantH = min(400, float32(size[0])*.30)-50, 44
	}
	if generate.W != wantW || generate.H != wantH {
		t.Fatalf("%v: generate action is unstable: %+v", size, generate)
	}
	if err := tt.Click("生成朗读"); err != nil {
		t.Fatal(err)
	}
	audioJourneyFrames(tt)
	if calls.Load() != 0 {
		t.Fatalf("%v: synthesis started before confirmation: %d calls", size, calls.Load())
	}
	if !tt.HasText("Kokoro 离线") {
		t.Fatal("confirmation does not show the offline engine")
	}
	confirm := audioJourneyButton(t, tt, "确认生成朗读")
	audioJourneyButton(t, tt, "取消生成朗读")
	if confirm.H != heightLarge {
		t.Fatalf("%v: confirmation button height is unstable: %+v", size, confirm)
	}

	if err := tt.Click("确认生成朗读"); err != nil {
		t.Fatal(err)
	}
	audioJourneyFrames(tt)

	// The generated episode keeps the document's ID, sentences and media.
	if got := calls.Load(); got != int32(len(doc.Sentences)) {
		t.Fatalf("%v: synthesis calls = %d, want %d", size, got, len(doc.Sentences))
	}
	if len(a.items) != 1 || a.items[0].Episode.ID != id {
		t.Fatalf("%v: generated items = %+v, want one with original ID %q", size, a.items, id)
	}
	ep := a.items[0].Episode
	if ep.Title != title || len(ep.Segments) != len(doc.Sentences) {
		t.Fatalf("%v: generated episode = %+v", size, ep)
	}
	for i, segment := range ep.Segments {
		if segment.ID != doc.Sentences[i].ID || segment.Text != doc.Sentences[i].Text {
			t.Fatalf("%v: segment %d = %+v, want original %+v", size, i, segment, doc.Sentences[i])
		}
	}
	info, err := os.Stat(ep.MediaPath)
	if err != nil || info.Size() == 0 {
		t.Fatalf("%v: generated audio is missing: %v, %+v", size, err, info)
	}
	if a.page != pageDocument || a.reader.id != id || a.reader.current != 2 {
		t.Fatalf("%v: narration disturbed the reader: page=%d id=%q current=%d", size, a.page, a.reader.id, a.reader.current)
	}
	if _, ok := a.itemByID(id); !ok {
		t.Fatal("the generated episode is not stored")
	}

	// Returning to the library shows the same single card, now marked synthesized.
	if err := tt.Click("返回素材库"); err != nil {
		t.Fatal(err)
	}
	audioJourneyFrames(tt)
	if a.page != pageLibrary {
		t.Fatalf("%v: back did not reach the library: page=%d", size, a.page)
	}
	materials := a.materials()
	if len(materials) != 1 || materials[0].id != id || !materials[0].doc || !materials[0].synthesized {
		t.Fatalf("%v: materials = %+v, want the one synthesized document card", size, materials)
	}
	cardCount := 0
	for _, info := range tt.AccessAll() {
		if info.Role == ui.RoleButton && info.Name == title {
			cardCount++
		}
	}
	if cardCount != 1 || !tt.HasText("文档 · 已合成") {
		t.Fatalf("%v: library card count = %d, synthesized label=%v", size, cardCount, tt.HasText("文档 · 已合成"))
	}

	// The same card opens the reader with its reading position intact.
	if err := tt.Click(title); err != nil {
		t.Fatal(err)
	}
	audioJourneyFrames(tt)
	if a.page != pageDocument || a.reader.current != 2 || !tt.HasText("第 3 / 4 句") {
		t.Fatalf("%v: same card reopen lost the position: page=%d current=%d progress=%v",
			size, a.page, a.reader.current, tt.HasText("第 3 / 4 句"))
	}

	// Playing the narration opens the player with the original subtitles.
	play := audioJourneyButton(t, tt, "播放朗读")
	if play.W != generate.W || play.H != generate.H {
		t.Fatalf("%v: play action is unstable: %+v vs %+v", size, play, generate)
	}
	if err := tt.Click("播放朗读"); err != nil {
		t.Fatal(err)
	}
	audioJourneyFrames(tt)
	if a.page != pageStudy || a.item() == nil || a.item().Episode.ID != id {
		t.Fatalf("%v: play did not open the narration: page=%d item=%+v", size, a.page, a.item())
	}
	for _, sentence := range doc.Sentences {
		if !tt.HasText(sentence.Text) {
			t.Fatalf("%v: player is missing original subtitle %q", size, sentence.Text)
		}
	}

	// Reopening the app with the same store and data directory restores the
	// document, its position, the generated narration and the player subtitles.
	b := audioJourneyReopen(t, a.store, a.dataDir)
	ttb := ui.NewTester(b.view, size[0], size[1])
	audioJourneyFrames(ttb)
	if err := ttb.Click(title); err != nil {
		t.Fatal(err)
	}
	audioJourneyFrames(ttb)
	if b.page != pageDocument || b.reader.current != 2 || !ttb.HasText("第 3 / 4 句") {
		t.Fatalf("%v: reopen lost the document position: page=%d current=%d progress=%v",
			size, b.page, b.reader.current, ttb.HasText("第 3 / 4 句"))
	}
	audioJourneyButton(t, ttb, "播放朗读")
	if err := ttb.Click("播放朗读"); err != nil {
		t.Fatal(err)
	}
	audioJourneyFrames(ttb)
	if b.page != pageStudy || b.item() == nil || b.item().Episode.ID != id {
		t.Fatalf("%v: reopen could not play the narration: page=%d item=%+v", size, b.page, b.item())
	}
	for _, sentence := range doc.Sentences {
		if !ttb.HasText(sentence.Text) {
			t.Fatalf("%v: reopened player is missing original subtitle %q", size, sentence.Text)
		}
	}
}

func TestMaterialAudioJourneyOffline(t *testing.T) {
	sound := audioJourneySound(t)
	texts := []string{
		"The first sentence is read aloud.",
		"The second sentence keeps its place.",
		"The third sentence is selected.",
		"The fourth sentence closes the lesson.",
	}
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a, id, doc := audioJourneyApp(t, "Audio journey lesson", texts)
			a.prefs.NarrationVoice = "edge"
			audioJourneyRun(t, a, id, doc, size, sound)
		})
	}
}
