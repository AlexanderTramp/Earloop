package desktop

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"earloop/internal/assistant"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/tools"
	"earloop/internal/wordbook"
)

// lookupApp opens an episode whose first sentence has a word the dictionary
// knows by another form (emerging → emerge).
func lookupApp(t *testing.T) *app {
	t.Helper()
	a := newImportTestApp(t, podcastServer(t))
	media := filepath.Join(t.TempDir(), "talk.wav")
	if err := os.WriteFile(media, testWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	ep := study.Episode{ID: "talk", Title: "A talk", MediaPath: media, TranscriptVersion: "v", Segments: []study.Segment{
		{ID: "a", Start: 0, End: 1, Text: "A new idea is emerging.", Translation: "一个新想法正在浮现。"},
		{ID: "b", Start: 1, End: 2, Text: "The stars were shining."},
	}}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	items, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	a.items = items
	a.prefs = defaultPreferences
	a.prefs.WordAI = false
	a.selectEpisode(0)
	a.page = pageStudy
	return a
}

func TestClickingAWordOpensItsCardAndSavesIt(t *testing.T) {
	a := lookupApp(t)
	var spoken []string
	a.speak = func(_ context.Context, word string) error {
		spoken = append(spoken, word)
		return nil
	}

	tt := newTester(a, 1340, 900)
	if tt.HasText("加入生词本") {
		t.Fatal("the card is open before any click")
	}
	if err := tt.Click("emerging"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"emerge", "/ɪˈmɝdʒ/", "B2", "出现, 浮现, 露出", "太阳从云层后面露了出来。", "认识", "加入生词本"} {
		if !tt.HasText(want) {
			t.Fatalf("the card lacks %q; texts: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("读单词"); err != nil || len(spoken) != 1 || spoken[0] != "emerge" {
		t.Fatalf("speaker: %v %v", err, spoken)
	}
	if err := tt.Click("加入生词本"); err != nil {
		t.Fatal(err)
	}
	w, ok := a.words().Words["emerge"]
	if !ok || w.Sentence != "A new idea is emerging." || w.SentenceZh == "" || w.EpisodeID != "talk" || w.IPA == "" {
		t.Fatalf("saved word = %+v, %v", w, ok)
	}
	if !tt.HasText("已在生词本") {
		t.Fatal("the card does not show the word is saved")
	}
	if w.Tag == "" || tt.HasText(w.Tag) {
		t.Fatalf("the word's stored exam tag %q should be hidden on the card", w.Tag)
	}
	// The word book is in the database, so a new run finds it.
	a.lookup.book = nil
	if !a.words().HasWord("emerge") {
		t.Fatal("the word book was not persisted")
	}
}

func TestKnownWordsStopBeingMarkedAndCanBeTakenBack(t *testing.T) {
	a := lookupApp(t)
	tt := newTester(a, 1340, 900)
	if err := tt.Click("emerging"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("认识"); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.words().Known["emerge"]; !ok || a.lookup.target != nil {
		t.Fatalf("known: %v, card still open: %v", a.words().Known, a.lookup.target != nil)
	}
}

func TestACardClosesWhenClickingElsewhere(t *testing.T) {
	a := lookupApp(t)
	tt := newTester(a, 1340, 900)
	if err := tt.Click("emerging"); err != nil {
		t.Fatal(err)
	}
	tt.ClickAt(5, 880)
	tt.Frame()
	if a.lookup.target != nil || tt.HasText("加入生词本") {
		t.Fatal("the card stays after a click outside it")
	}
}

func TestLookupOffLeavesSubtitlesPlain(t *testing.T) {
	a := lookupApp(t)
	a.prefs.Lookup = false
	tt := newTester(a, 1340, 900)
	if err := tt.Click("emerging"); err == nil && a.lookup.target != nil {
		t.Fatal("a word opened a card with lookup off")
	}
}

func TestTheCardExplainsTheWordInItsSentence(t *testing.T) {
	var calls atomic.Int32
	srv := aiServer(t, &calls)
	a := lookupApp(t)
	a.secrets = fakeSecrets{}
	a.prefs.WordAI = true
	a.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: srv.URL + "/v1", Models: []string{"m"}}}, Default: "p/m"}

	tt := newTester(a, 1340, 900)
	if err := tt.Click("emerging"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("在这句里") || !tt.HasText("睡前听的轻松故事") {
		t.Fatalf("no explanation on the card: %q", tt.Texts())
	}
	// Saving keeps what the model said with the word, and a second look at
	// the same word in the same sentence does not ask again.
	if err := tt.Click("加入生词本"); err != nil {
		t.Fatal(err)
	}
	if a.words().Words["emerge"].Context != "睡前听的轻松故事" {
		t.Fatalf("context = %q", a.words().Words["emerge"].Context)
	}
	a.requestNote("emerging", a.segment())
	if calls.Load() != 1 {
		t.Fatalf("the model was asked %d times", calls.Load())
	}
}

func TestNoteBoxIsHiddenWithoutAModel(t *testing.T) {
	a := lookupApp(t)
	a.prefs.WordAI = true
	tt := newTester(a, 1340, 900)
	if err := tt.Click("emerging"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("在这句里") {
		t.Fatal("the box shows although no model is chosen")
	}
}

func TestWordBookPageListsAndRemovesWords(t *testing.T) {
	a := lookupApp(t)
	a.words().Save(wordbook.Word{ID: "emerge", Word: "emerging", Meaning: "vi. 浮现", Tag: "考研", Sentence: "A new idea is emerging.", EpisodeID: "talk", EpisodeTitle: "A talk"}, time.Unix(1, 0))
	a.openCollection(collectWords)
	tt := newTester(a, 1340, 900)
	for _, want := range []string{"生词", "emerge", "A new idea is emerging."} {
		if !tt.HasText(want) {
			t.Fatalf("word book lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("考研") {
		t.Fatal("the word book should hide previously saved exam tags")
	}
	if err := tt.Click("从生词本移除 emerge"); err != nil {
		t.Fatal(err)
	}
	if a.words().HasWord("emerge") {
		t.Fatal("the word was not removed")
	}
}

func TestWordBookPlaysWordAndReadsSentenceWhenSourceIsGone(t *testing.T) {
	a := lookupApp(t)
	var spoken []string
	a.speak = func(_ context.Context, text string) error {
		spoken = append(spoken, text)
		return nil
	}
	word := wordbook.Word{ID: "emerge", Word: "emerging", Sentence: "A new idea is emerging.", EpisodeID: "deleted"}
	a.words().Save(word, time.Now())
	a.openCollection(collectWords)
	tester := newTester(a, 1340, 900)
	if err := tester.Click("播放单词 emerge"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("播放原句 emerge"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageCollection || strings.Join(spoken, "|") != "emerge|"+word.Sentence {
		t.Fatalf("expected offline word and sentence speech on the word book page, got %v (page %v)", spoken, a.page)
	}
}

// TestWordBookShowsALoadingSpeaker: while a voice is being prepared the word
// book's button says so and takes no clicks.
func TestWordBookShowsALoadingSpeaker(t *testing.T) {
	a := lookupApp(t)
	a.speak = func(context.Context, string) error { return nil }
	a.words().Save(wordbook.Word{ID: "emerge", Sentence: "A new idea is emerging.", EpisodeID: "talk"}, time.Now())
	a.openCollection(collectWords)
	a.lookup.audio = &wordAudio{id: "emerge", page: pageCollection, loading: true, cancel: func() {}}
	tt := newTester(a, 1340, 900)
	if !a.loadingWordAudio("emerge", false) || a.playingWordAudio("emerge", false) {
		t.Fatal("the word should be loading")
	}
	if !tt.HasText("正在准备") {
		t.Fatal("the loading speaker should say it is preparing")
	}
}

// TestWordBookOverAudioLeavesTheEpisodeAlone: the word book's word and
// sentence audio never reset the playback that is waiting to start.
func TestWordBookOverAudioLeavesTheEpisodeAlone(t *testing.T) {
	a := lookupApp(t)
	a.speak = func(context.Context, string) error { return nil }
	word := wordbook.Word{ID: "emerge", Sentence: "A new idea is emerging.", EpisodeID: "deleted"}
	a.playWhenReady = true
	a.speakWordOver("emerge", "emerge")
	if !a.playWhenReady {
		t.Fatal("word audio reset the pending playback")
	}
	a.playWhenReady = true
	a.playSavedSentenceOver(word, -1)
	if !a.playWhenReady {
		t.Fatal("sentence audio reset the pending playback")
	}
}

func TestWordBookPlaysOnlyTheSavedSentenceRange(t *testing.T) {
	a := lookupApp(t)
	a.speak = func(context.Context, string) error {
		t.Error("playing original audio must not synthesize the sentence")
		return nil
	}
	installFakeTools(t, a)
	ffmpeg, ok := a.toolbox().Find(tools.FFmpeg)
	if !ok {
		t.Fatal("fake ffmpeg was not found")
	}
	argsFile := filepath.Join(t.TempDir(), "clip-args")
	t.Setenv("EARLOOP_CLIP_ARGS", argsFile)
	t.Setenv("EARLOOP_CLIP_MEDIA", a.item().Episode.MediaPath)
	script := `#!/bin/sh
printf '%s\n' "$@" > "$EARLOOP_CLIP_ARGS"
for last; do :; done
cp "$EARLOOP_CLIP_MEDIA" "$last"
`
	if err := os.WriteFile(ffmpeg, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	a.words().Save(wordbook.Word{ID: "emerge", Sentence: "A new idea is emerging.", EpisodeID: "talk", Start: .125, End: .625}, time.Now())
	a.openCollection(collectWords)
	tester := newTester(a, 1340, 900)
	before := a.item().Session.Position
	if err := tester.Click("播放原句 emerge"); err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil || !strings.Contains(string(args), "-ss\n0.125\n") || !strings.Contains(string(args), "-t\n0.500\n") {
		t.Fatalf("original sentence range not extracted: %q, %v", args, err)
	}
	if a.page != pageCollection || a.item().Session.Position != before {
		t.Fatal("review playback changed the page or saved study position")
	}
}

func TestLearnSettingsHideVocabularyLevelAndKeepNewWordMarking(t *testing.T) {
	a := lookupApp(t)
	a.openSettings(settingsLearn)
	tt := newTester(a, 1340, 900)
	if tt.HasText("词汇水平") || tt.HasText("四级") || !tt.HasText("在字幕里标出生词") {
		t.Fatal("only the control for marking new words should be shown")
	}
}

func TestWordsInTheSentenceListOpenACardWithoutSeeking(t *testing.T) {
	a := lookupApp(t)
	tt := newTester(a, 1340, 900)
	if err := tt.Click("shining"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("加入生词本") || a.segment().ID != "a" {
		t.Fatalf("card open: %v, current sentence %q", tt.HasText("加入生词本"), a.segment().ID)
	}
}

func TestHoverPreviewShowsWordAndExpression(t *testing.T) {
	a := studyApp(t)
	a.prefs.Lookup = true
	a.setMode(study.Watch)
	cur := a.segment()
	cur.Text = "Some people even experience seasonal affective disorder,"
	cur.Highlights = nil
	cur.Words = nil
	a.items[a.current].Episode.Segments[a.index()] = cur
	a.overview.key = overviewKey(a.item().Episode)
	a.overview.data = &assistant.Overview{
		Collocations: []assistant.OverviewItem{{Text: "seasonal affective", Note: "季节性情感的"}},
	}
	a.player.Play()
	tt := newTester(a, 1340, 900)
	tt.Frame()
	r, ok := tt.Find("seasonal")
	if !ok {
		t.Fatalf("could not find seasonal word: %v", tt.Texts())
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("seasonal affective") || !tt.HasText("季节性情感的") {
		t.Fatalf("expected hover preview with expression and meaning, texts=%v", tt.Texts())
	}
	tipRect, ok := tt.Find("季节性情感的")
	if !ok || tipRect.Y >= r.Y || tipRect.X < r.X-200 || tipRect.X > r.X+200 {
		t.Fatalf("hover preview misplaced: word=%+v tip=%+v", r, tipRect)
	}
	if !a.player.Playing() {
		t.Fatal("hover preview must not pause playback")
	}
	saveScreenshot(t, tt, "hover-expression-tip", [2]int{1340, 900})
}

func TestSavedPhraseHighlightsAndPreviewsAsWholeExpression(t *testing.T) {
	a := studyApp(t)
	a.prefs.Lookup = true
	a.setMode(study.Watch)
	cur := a.segment()
	cur.Text = "Some people even experience seasonal affective disorder,"
	cur.Highlights = []string{"seasonal", "affective"}
	cur.Words = nil
	a.items[a.current].Episode.Segments[a.index()] = cur
	// Saving the phrase via the phrase card persists its meaning and upgrades
	// the subtitle mark to one whole multi-word expression.
	a.togglePhraseExpression(cur, "seasonal affective", "季节性情感的")
	tt := newTester(a, 1340, 900)
	tt.Frame()
	r, ok := tt.Find("seasonal")
	if !ok {
		t.Fatalf("could not find seasonal word: %v", tt.Texts())
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Advance(700 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("seasonal affective") || !tt.HasText("季节性情感的") {
		t.Fatalf("expected saved phrase hover preview, texts=%v", tt.Texts())
	}
}
