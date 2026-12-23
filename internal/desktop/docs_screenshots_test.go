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
	"earloop/internal/source"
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
	a.prefs.Workbench = workbenchOpen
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
	media := filepath.Join(a.dataDir, "fixture.wav")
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
			a.openCollection(collectGrammar)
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
			if err := tt().Click("口语跟读"); err != nil {
				t.Fatal(err)
			}
		}},
		{"stars", func(a *app, tt func() *ui.Tester) {
			a.prefs.StarMode = true
			sampleStars(t, a)
			a.page = pageProfile
		}},
		{"egg", func(a *app, tt func() *ui.Tester) {
			sampleStars(t, a)
			a.egg.start = time.Now().Add(-3 * time.Second)
		}},
		{"settings-learn", func(a *app, tt func() *ui.Tester) { a.openSettings(settingsLearn) }},
		{"home", func(a *app, _ func() *ui.Tester) { docsHome(t, a) }},
		{"study-workbench", func(a *app, _ func() *ui.Tester) { docsLesson(t, a, study.Dictation) }},
		{"study-cinema", func(a *app, _ func() *ui.Tester) { docsLesson(t, a, study.Watch) }},
		{"douyin-import", func(a *app, _ func() *ui.Tester) {
			a.page = pageImport
			a.items = nil
			a.current = -1
			a.importURL = "https://www.douyin.com/video/7703083027433510137"
			docsTravelCovers(a)
			a.douyinDraft = &douyinImportDraft{thumb: "Hotel check-in", rawURL: a.importURL, videoURL: a.importURL, videoID: "7703083027433510137", title: "沉浸式在新加坡樟宜机场入住酒店", duration: 93, resolution: "1080P", author: "Ben叔学习笔记", authorURL: "https://www.douyin.com/user/MS4wLjABAAAALSfR2uRhKs3_4BbUmrr_K4PL7n6eOJvlQ_s7oxBrT1U", authorWorks: 5, subscribeAlso: true}
		}},
		{"douyin-profile", func(a *app, _ func() *ui.Tester) { setupDouyinProfile(t, a); a.current = -1; docsTravelCovers(a) }},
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
			switch scene.name {
			case "study-workbench", "study-cinema", "home", "douyin-import", "douyin-profile":
				tester.Advance(time.Second)
				tester.Frame()
				switch scene.name {
				case "study-workbench":
					wantTexts(t, tester, "检查答案", "听写练习")
				case "study-cinema":
					wantTexts(t, tester, "Saturn is famous for its beautiful rings.", "土星以美丽的光环闻名。")
				case "home":
					wantTexts(t, tester, "最近学习", "今日复习", "Making plans with friends")
				case "douyin-import":
					wantTexts(t, tester, "订阅并开始学习")
				case "douyin-profile":
					wantTexts(t, tester, "3/5 句", "已完成")
				}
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

// Render the sample lesson cover locally so the stage has artwork even offline.
func docsLesson(t *testing.T, a *app, mode study.Mode) {
	t.Helper()
	cover := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Clip().LinearGradient(ui.LinearGradient{Angle: 145, Stops: []ui.GradientStop{{Color: ui.Hex("#120E40")}, {At: 1, Color: ui.Hex("#153D79")}}}).Children(func() {
			for i := 1; i <= 96; i++ {
				size := float32(1 + i%4)
				ui.Box(c).Absolute().Left(float32((i*389)%1280)).Top(float32((i*i*31+i*5)%720)).Size(size, size).Radius(4).Background(ui.RGBA(255, 255, 255, .62))
			}
			ui.Image(c, heroPlanet).Absolute().Left(690).Top(116).Size(492, 492)
			ui.Image(c, heroOrbit).Absolute().Left(607).Top(290).Size(665, 162).Rotate(16)
			ui.Column(c).Absolute().Left(94).Top(205).Gap(12).Children(func() {
				ui.Text(c, "EARLOOP    /    SCIENCE    01").FontSize(24).Bold().TextColor(ui.Hex("#7DFFE1"))
				ui.Text(c, "Beyond").FontSize(105).Bold().TextColor(ui.Hex("#FFFFFF"))
				ui.Text(c, "our skies").FontSize(105).Bold().TextColor(ui.Hex("#FFBE82"))
			})
		})
	}, 1280, 720)
	cover.Frame()
	// Reuse the illustrated lesson path with our own offline sample artwork.
	guid := source.NCEFeed().Items[0].GUID
	a.imported = map[string]library.RecentItem{a.item().Episode.ID: {Item: library.ShowItem{GUID: guid}}}
	bmp := ui.NewBitmap(cover.Image())
	a.thumbs.images = map[string]*ui.Bitmap{}
	for _, scene := range source.NCEScenes(guid) {
		a.thumbs.images[scene.URL] = bmp
	}
	a.thumbs.requested = map[string]bool{}
	a.thumbs.slots = make(chan struct{}, thumbWorkers)
	ep := &a.item().Episode
	ep.Title = "Beyond our skies · 探索太阳系"
	ep.Source = "Earloop · 科普英语"

	ep.Segments[1].Text = "Saturn is famous for its beautiful rings."
	ep.Segments[1].Translation = "土星以美丽的光环闻名。"
	a.media = mediaUsable
	unlockAll(t, a)
	a.setMode(mode)
	a.showStudy()
	a.seek(1, false)
	if mode == study.Watch {
		a.prefs.Workbench = workbenchFolded
	} else {
		a.prefs.Workbench = workbenchOpen
	}
	if mode == study.Dictation {
		a.sidebarTab = tabPractice
		a.answer = "Saturn is famous for"
	}
}

func docsHome(t *testing.T, a *app) {
	t.Helper()
	a.page = pageHome
	a.media = mediaUsable
	a.item().Episode.MediaPath = filepath.Join(a.dataDir, "fixture.wav")
	dueCards(t, a, 3)
	for i, word := range []string{"orbit", "gravity", "planet"} {
		a.words().Save(wordbook.Word{ID: word, Word: word, Due: study.ReviewDay(time.Now()) - 1}, time.Now().Add(-time.Duration(i+1)*24*time.Hour))
	}
	a.item().Episode.Title = "Beyond our skies · 探索太阳系"
	a.item().Episode.Source = "Earloop · 科普英语"
	a.item().Updated = time.Now().Unix()
	recentFixture(t, a, 5)
	a.imported = map[string]library.RecentItem{}
	a.thumbs.images = map[string]*ui.Bitmap{}
	a.thumbs.requested = map[string]bool{}
	a.thumbs.slots = make(chan struct{}, thumbWorkers)
	for i, v := range []struct{ file, title string }{
		{"6-minute-english", "Embarrassing moments"},
		{"ted-talks-daily", "How curiosity changes the brain"},
		{"the-english-we-speak", "Take the plunge"},
		{"ft-news-briefing", "Global markets this week"},
		{"real-easy-english", "Making plans with friends"},
	} {
		item := &a.items[i+1]
		item.Episode.Title = v.title
		item.Session.SegmentID = fmt.Sprint(i%4 + 2)
		item.Session.Mode = []study.Mode{study.Watch, study.Dictation, study.Shadow}[i%3]
		b, err := os.ReadFile(filepath.Join("../../docs/show-covers", v.file+".jpg"))
		if err != nil {
			t.Fatal(err)
		}
		bmp, err := ui.DecodeBitmapScaled(b, 640)
		if err != nil {
			t.Fatal(err)
		}
		a.thumbs.images[v.file] = bmp
		a.imported[item.Episode.ID] = library.RecentItem{Item: library.ShowItem{Thumb: v.file}}
	}
}

func docsTravelCovers(a *app) {
	a.thumbs.images = map[string]*ui.Bitmap{}
	a.thumbs.requested = map[string]bool{}
	a.thumbs.slots = make(chan struct{}, thumbWorkers)
	for i, title := range []string{"Hotel check-in", "A SIM card", "At the airport", "Buying shoes", "In Kyoto"} {
		tone := []string{"#854091", "#2266AD", "#006F64", "#AD4D26", "#5039A6"}[i]
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Center().Gap(12).LinearGradient(ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: ui.Hex("#141431")}, {At: 1, Color: ui.Hex(tone)}}}).Children(func() {
				ui.Text(c, fmt.Sprintf("TRAVEL    /    0%d", i+1)).FontSize(20).Bold().TextColor(ui.Hex("#FFD289"))
				ui.Text(c, title).FontSize(42).Bold().TextColor(ui.Hex("#FFFFFF"))
			})
		}, 480, 480)
		tt.Frame()
		a.thumbs.images[title] = ui.NewBitmap(tt.Image())
		if i < len(a.showItems) {
			a.showItems[i].Thumb = title
		}
	}
}
