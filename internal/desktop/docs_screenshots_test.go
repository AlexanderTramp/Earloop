package desktop

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"earloop/internal/grammar"
	"earloop/internal/library"
	"earloop/internal/playback"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/wordbook"
	"earloop/internal/worksheet"
	"github.com/egoist/mygo/ui"
)

// docsApp is an app with a sample episode, for the screenshots of the README.
func docsApp(t *testing.T) *app {
	t.Helper()
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ep := study.Episode{ID: "example", Title: "6 Minute English: Embarrassing moments", Source: "BBC Learning English", TranscriptVersion: "demo", Segments: []study.Segment{
		{ID: "1", Start: 0, End: 4, Text: "Could you fill me in on what happened?", Translation: "能给我讲讲发生了什么吗？"},
		{ID: "2", Start: 4, End: 9, Text: "I didn't quite get the joke that everyone was laughing at.", Translation: "我没太听懂大家都在笑的那个笑话。"},
		{ID: "3", Start: 9, End: 14, Text: "That's a really good question.", Translation: "这真是个好问题。"},
		{ID: "4", Start: 14, End: 20, Text: "Let's take it one sentence at a time.", Translation: "我们一句一句来。"},
		{ID: "5", Start: 20, End: 27, Text: "It makes more sense in context.", Translation: "结合上下文，就更容易理解了。"},
	}}
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: 0, items: []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, Rate: 1, SegmentID: "2"}}}, bookmarks: map[string]bool{"4": true}, prefs: defaultPreferences, dataDir: t.TempDir()}
	a.prefs.WordAI = false
	a.speak = func(context.Context, string) error { return nil }
	a.secrets = fakeSecrets{}
	a.thumbs.fetch = func(url string) ([]byte, error) { return solidPNG(t, uint8(len(url)*9)), nil }
	a.prov.settings = providers.Settings{Providers: []providers.Provider{
		{ID: "deepseek", Name: "DeepSeek", PresetID: "deepseek", BaseURL: "https://api.deepseek.com/v1", HasKey: true, Models: []string{"deepseek-chat", "deepseek-reasoner"}},
		{ID: "openrouter", Name: "OpenRouter", PresetID: "openrouter", BaseURL: "https://openrouter.ai/api/v1", HasKey: true, Models: []string{"google/gemini-flash", "anthropic/claude-haiku"}},
	}, Default: "deepseek/deepseek-chat", Tasks: map[string]string{providers.TaskTranslate: "openrouter/google/gemini-flash"}}

	var wav bytes.Buffer
	wav.WriteString("RIFF")
	binary.Write(&wav, binary.LittleEndian, uint32(36+432000))
	wav.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(16000), uint16(2), uint16(16)} {
		binary.Write(&wav, binary.LittleEndian, v)
	}
	wav.WriteString("data")
	binary.Write(&wav, binary.LittleEndian, uint32(432000))
	wav.Write(make([]byte, 432000))
	media := filepath.Join(t.TempDir(), "fixture.wav")
	if err = os.WriteFile(media, wav.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if a.player, err = playback.Open(media); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.player.Close)
	return a
}

// sampleStars fills the ledger with three weeks of practice, as a learner who
// studies most days would have it.
func sampleStars(t *testing.T, a *app) {
	t.Helper()
	abilities := []study.Mode{study.Watch, study.Shadow, study.Dictation}
	for d := 0; d < 21; d++ {
		day := time.Now().AddDate(0, 0, -d).Format(dayFormat)
		for k := 0; k < (d*7)%5; k++ {
			if _, err := a.store.AwardStar(fmt.Sprintf("sample-%d-%d", d, k/3), abilities[k%3], day); err != nil {
				t.Fatal(err)
			}
		}
	}
	a.stars = starBook{}
}

// subscribeDefaults fills the library with the recommended shows and a few
// episodes of each, as a library looks after the first days.
func subscribeDefaults(t *testing.T, a *app) {
	t.Helper()
	titles := map[string][]string{
		"6 Minute English":               {"Why do we sleep?", "Is it good to be a perfectionist?", "The future of food"},
		"Real Easy English":              {"Embarrassing moments", "Making small talk", "Talking about the weather"},
		"The English We Speak":           {"Take the plunge", "A piece of cake", "Back to square one"},
		"Learning English from the News": {"Climate talks end in agreement", "A new law for online safety"},
		"All Ears English":               {"How to make friends as an adult", "Three ways to say you're tired"},
		"English with Evie":              {"Learn English with a day in my life", "Words you keep mispronouncing"},
		"English by Jay":                 {"Speak English like you mean it", "Mistakes even fluent speakers make"},
		"Volka English":                  {"English listening practice for beginners"},
	}
	for n, d := range defaultShowsOf(regionGlobal) {
		if len(titles[d.Name]) == 0 {
			continue
		}
		link := "https://example.com/" + d.Name
		if strings.Contains(d.Link, "youtube.com") {
			link = "https://www.youtube.com/channel/" + d.Name
		}
		show := library.Show{ID: d.Name, FeedURL: link, Title: d.Name, Cover: "https://example.com/" + d.Name + ".jpg"}
		var items []library.ShowItem
		for i, title := range titles[d.Name] {
			items = append(items, library.ShowItem{GUID: fmt.Sprint(d.Name, i), Title: title, AudioURL: "https://example.com/e.mp3", Published: time.Now().AddDate(0, 0, -i).Add(-time.Duration(n) * time.Hour).Unix()})
		}
		if _, err := a.store.SaveShow(show, items); err != nil {
			t.Fatal(err)
		}
	}
	a.reloadShows()
}

// TestReadmeScreenshots writes the pictures of the README into the folder named
// by EARLOOP_DOCS_DIR; without it the test does nothing.
func TestReadmeScreenshots(t *testing.T) {
	dir := os.Getenv("EARLOOP_DOCS_DIR")
	if dir == "" {
		t.Skip("EARLOOP_DOCS_DIR is not set")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	scenes := []struct {
		name  string
		setup func(a *app, tt func() *ui.Tester)
	}{
		{"study", func(a *app, tt func() *ui.Tester) {}},
		{"grammar", func(a *app, tt func() *ui.Tester) {
			a.prefs.GrammarAI = true
			seg := a.item().Episode.Segments[1]
			document := `{"translation":"我没太听懂大家都在笑的那个笑话。","annotations":[{"text":"I","type":"subject"},{"text":"didn't quite get","type":"predicate"},{"text":"the joke that everyone was laughing at","type":"object"},{"text":"that everyone was laughing at","type":"attributive","form":"clause","head":"joke","note":"定语从句，修饰 joke"},{"text":"everyone","type":"subject"},{"text":"was laughing at","type":"predicate"}],"expressions":[{"text":"didn't quite get","meaning":"没太听懂","usage":"口语里常用 not quite get 来委婉地说自己没完全理解。","example":"I didn't quite get your point.","example_zh":"我没太明白你的意思。"},{"text":"laughing at","meaning":"觉得好笑而笑","usage":"laugh at 指觉得某事好笑而笑它，也可表示嘲笑某人。","example":"Everyone was laughing at his accent.","example_zh":"大家都在笑他的口音。"}]}`
			analysis, err := grammar.ParseAnalysis(seg.Text, document)
			if err != nil {
				t.Fatal(err)
			}
			a.grammar.notes = map[string]*grammarNote{seg.Text: {state: noteReady, analysis: analysis, document: document}}
			a.analysed = map[string]string{seg.ID: document}
			a.grammar.episode = a.item().Episode.ID
			a.grammar.target, a.grammar.open = seg.ID, true
			a.sidebarTab = tabGrammar
		}},
		{"grammar-library", func(a *app, tt func() *ui.Tester) {
			documents := map[string]string{
				"1": `{"translation":"能给我讲讲发生了什么吗？","annotations":[],"expressions":[{"text":"fill me in","meaning":"跟我讲讲","usage":"fill someone in 表示把情况告诉某人。","example":"Fill me in on the details.","example_zh":"把细节告诉我吧。"}]}`,
				"2": `{"translation":"我没太听懂大家都在笑的那个笑话。","annotations":[{"text":"I","type":"subject"},{"text":"didn't quite get","type":"predicate"},{"text":"the joke that everyone was laughing at","type":"object"},{"text":"that everyone was laughing at","type":"attributive","form":"clause","head":"joke"}],"expressions":[{"text":"didn't quite get","meaning":"没太听懂"},{"text":"laughing at","meaning":"觉得好笑而笑"}]}`,
				"4": `{"translation":"我们一句一句来。","annotations":[],"expressions":[{"text":"one sentence at a time","meaning":"一次一句"}]}`,
			}
			for id, document := range documents {
				if err := a.store.SaveGrammarNote(a.item().Episode, id, document); err != nil {
					t.Fatal(err)
				}
			}
			a.prefs.GrammarAI = true
			a.openGrammarBook()
		}},
		{"word-card", func(a *app, tt func() *ui.Tester) {
			if err := tt().Click("joke"); err != nil {
				t.Fatal(err)
			}
			a.prefs.WordAI = true
			a.lookup.notes = map[string]*wordNote{noteKey("joke", a.segment()): {state: noteReady, text: "这里的 joke 指大家在笑的那个具体笑话，不是泛指“玩笑”。"}}
		}},
		{"worksheet", func(a *app, tt func() *ui.Tester) {
			a.items[0].Episode.SourceURL = bbcEpisodeURL
			sheet := &worksheet.Sheet{
				Version: worksheet.Version, Show: worksheet.SixMinute, PageURL: bbcEpisodeURL,
				PDFURL: "https://downloads.bbc.co.uk/learningenglish/features/6min/worksheet.pdf",
				Gist:   &worksheet.Gist{Question: "What kinds of moments do the presenters say are the hardest to laugh off?", Options: []string{"mistakes at work", "mistakes in public", "mistakes with friends"}},
				Terms: []worksheet.Term{
					{Phrase: "fill someone in", Meaning: "tell someone what they missed"},
					{Phrase: "get the joke", Meaning: "understand why something is funny"},
					{Phrase: "in context", Meaning: "together with the words and situation around it"},
				},
				Quiz: []worksheet.Choice{
					{Prompt: "Which phrase means 'tell someone what they missed'?", Options: []string{"fill me in", "take it one at a time", "get the joke"}, Answer: 0},
					{Prompt: "\"It makes more sense ________.\"", Options: []string{"in context", "in a hurry", "in my path"}, Answer: 0},
				},
			}
			a.worksheet = worksheetState{episode: a.items[0].Episode.ID}
			a.useWorksheet(sheet)
			a.worksheet.progress.See(0)
			a.worksheet.progress.See(1)
			a.worksheet.progress.PickQuiz(0, 0)
			a.page, a.sidebarTab = pageStudy, tabWorksheet
		}},
		{"dictation", func(a *app, tt func() *ui.Tester) {
			unlockAll(t, a)
			a.items[0].Session.Mode = study.Dictation
			a.page = pageStudy
			a.answer = "I didn't quite get the"
		}},
		{"lock-hint", func(a *app, tt func() *ui.Tester) {
			a.page = pageStudy
			l := a.openLearning()
			l.record.Length = 27
			l.record.AddWatched(0, 16)
			if err := tt().Click("学习方式"); err != nil {
				t.Fatal(err)
			}
			if err := tt().ChooseMenuItem("口语跟读"); err != nil {
				t.Fatal(err)
			}
		}},
		{"stars", func(a *app, tt func() *ui.Tester) {
			sampleStars(t, a)
			a.page = pageProfile
		}},
		{"egg", func(a *app, tt func() *ui.Tester) {
			sampleStars(t, a)
			a.egg.start = time.Now().Add(-3 * time.Second)
		}},
		{"settings-learn", func(a *app, tt func() *ui.Tester) { a.openSettings(settingsLearn) }},
		{"home", func(a *app, tt func() *ui.Tester) {
			subscribeDefaults(t, a)
			a.page = pageHome
		}},
		{"import", func(a *app, tt func() *ui.Tester) { subscribeDefaults(t, a); a.page = pageImport }},
		{"settings-ai", func(a *app, tt func() *ui.Tester) { a.openSettings(settingsAI) }},
		{"settings-ai-add", func(a *app, tt func() *ui.Tester) { a.openSettings(settingsAI); a.prov.adding = true }},
		{"settings-models", func(a *app, tt func() *ui.Tester) { a.openSettings(settingsAI); a.prov.tab = aiTabModels }},
		{"settings-tools", func(a *app, tt func() *ui.Tester) { a.openSettings(settingsTools) }},
		{"settings-data", func(a *app, tt func() *ui.Tester) {
			a.openSettings(settingsData)
			a.configBase = "/Users/you/Library/Application Support"
			a.dataDir = DefaultDataDir(a.configBase)
		}},
	}
	t.Run("share", func(t *testing.T) {
		a := docsApp(t)
		sampleStars(t, a)
		a.loadStars()
		month := a.shownMonth()
		data := shareData{total: a.stars.total, byDay: a.stars.byDay, month: month, monthStars: a.monthStars(month), today: time.Now()}
		f, err := os.Create(filepath.Join(dir, "share.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, renderShareImage(data)); err != nil {
			t.Fatal(err)
		}
	})
	for _, scene := range scenes {
		t.Run(scene.name, func(t *testing.T) {
			a := docsApp(t)
			a.words().Save(wordbook.Word{ID: "joke", Word: "joke", Meaning: "n. 笑话", Sentence: "x", EpisodeID: "example", EpisodeTitle: "x"}, time.Now())
			var tester *ui.Tester
			get := func() *ui.Tester { return tester }
			tester = ui.NewTester(a.view, 1340, 900)
			scene.setup(a, get)
			for range 3 {
				tester.Frame()
			}
			f, err := os.Create(filepath.Join(dir, scene.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err = png.Encode(f, tester.Image()); err != nil {
				t.Fatal(err)
			}
			f.Close()
		})
	}
}
