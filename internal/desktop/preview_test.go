package desktop

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/playback"
	"earloop/internal/providers"
	"earloop/internal/source"
	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

// The same native view supplies layout checks and optional review images.
func TestWorkspaceLayouts(t *testing.T) {
	for _, size := range []struct {
		name          string
		width, height int
	}{{"desktop", 1340, 900}, {"compact", 1120, 760}} {
		for _, screen := range []string{"home", "home-importing", "home-playlist", "watch", "range-pick", "range-on", "shadow", "dictation", "settings", "ai-provider", "ai-add", "ai-models", "ai-usage", "setup-components", "setup-components-failed", "settings-tools", "settings-update", "settings-data", "settings-about", "settings-learn", "words", "word-card", "word-card-loading", "library", "import", "import-search", "shows", "show-detail", "empty"} {
			t.Run(size.name+"-"+screen, func(t *testing.T) {
				s, err := library.Open(filepath.Join(t.TempDir(), "preview.sqlite"))
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				ep := study.Episode{ID: "example", Title: "Everyday English · Fill Me In", TranscriptVersion: "demo", Segments: []study.Segment{
					{ID: "1", Start: 0, End: 4, Text: "Could you fill me in?", Translation: "能给我讲讲发生了什么吗？"},
					{ID: "2", Start: 4, End: 9, Text: "I didn't quite get the joke.", Translation: "我没太听懂这个笑话。"},
					{ID: "3", Start: 9, End: 14, Text: "That's a really good question.", Translation: "这真是个好问题。"},
					{ID: "4", Start: 14, End: 20, Text: "Let's take it one sentence at a time.", Translation: "我们一句一句来。"},
					{ID: "5", Start: 20, End: 27, Text: "It makes more sense in context.", Translation: "结合上下文，就更容易理解了。"},
				}}
				if err = s.SaveEpisode(ep); err != nil {
					t.Fatal(err)
				}
				a := &app{store: s, current: 0, items: []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, Rate: 1, SegmentID: "1"}}}, bookmarks: map[string]bool{"3": true}, prefs: defaultPreferences, dataDir: t.TempDir()}
				a.prefs.WordAI = false // no model to ask while the picture is made
				a.speak = func(context.Context, string) error { return nil }
				unlockAll(t, a)
				var pcm bytes.Buffer
				pcm.WriteString("RIFF")
				binary.Write(&pcm, binary.LittleEndian, uint32(36+432000))
				pcm.WriteString("WAVEfmt ")
				for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(8000), uint32(16000), uint16(2), uint16(16)} {
					binary.Write(&pcm, binary.LittleEndian, v)
				}
				pcm.WriteString("data")
				binary.Write(&pcm, binary.LittleEndian, uint32(432000))
				pcm.Write(make([]byte, 432000))
				media := filepath.Join(t.TempDir(), "fixture.wav")
				if err = os.WriteFile(media, pcm.Bytes(), 0600); err != nil {
					t.Fatal(err)
				}
				a.player, err = playback.Open(media)
				if err != nil {
					t.Fatal(err)
				}
				defer a.player.Close()
				if screen == "range-pick" || screen == "range-on" {
					a.beginRange()
					a.pickSentence(1)
					if screen == "range-on" {
						a.pickSentence(3)
					}
				}
				if screen == "dictation" {
					a.items[0].Session.Mode = study.Dictation
					a.sidebarTab = tabPractice
				}
				if screen == "shadow" {
					a.items[0].Session.Mode = study.Shadow
					a.sidebarTab = tabPractice
				}
				a.secrets = fakeSecrets{}
				a.thumbs.fetch = func(url string) ([]byte, error) { return solidPNG(t, uint8(len(url)*9)), nil }
				a.prov.settings = providers.Settings{Providers: []providers.Provider{
					{ID: "deepseek", Name: "DeepSeek", PresetID: "deepseek", BaseURL: "https://api.deepseek.com/v1", HasKey: true, Models: []string{"deepseek-chat", "deepseek-reasoner"}},
					{ID: "openrouter", Name: "OpenRouter", PresetID: "openrouter", BaseURL: "https://openrouter.ai/api/v1", Models: []string{"google/gemini-flash", "anthropic/claude-haiku"}},
				}, Default: "deepseek/deepseek-chat", Tasks: map[string]string{providers.TaskTranslate: "openrouter/google/gemini-flash"}}
				_ = s.AddUsage(time.Now().Format("2006-01-02"), "deepseek", "deepseek-chat", providers.TaskExplain, 12400, 3100)
				_ = s.AddUsage(time.Now().Format("2006-01-02"), "openrouter", "google/gemini-flash", providers.TaskTranslate, 0, 0)
				switch screen {
				case "setup-components", "setup-components-failed":
					a.components = componentSetup{visible: true, busy: screen == "setup-components", steps: learningComponents("small.en", "")}
					a.components.steps[0].ready = true
					a.components.steps[1].ready = true
					a.components.steps[2].status = "80.0 / 190.1 MB · 3.2 MB/s · 剩余 00:34"
					a.components.steps[2].source = "下载源：huggingface.co"
					a.components.steps[2].fraction = .42
					if screen == "setup-components-failed" {
						a.components.steps[2].err = errors.New("安装识别模型失败：连接下载服务超时，请检查网络后重试")
						a.components.steps[3].ready = true
					}
				case "settings":
					a.openSettings(settingsAI)
				case "ai-provider":
					a.openSettings(settingsAI)
					a.openEditor(a.prov.settings.Providers[0], false)
					a.prov.status = map[string]string{"deepseek": "连接正常 · deepseek-chat · 412 ms"}
				case "ai-add":
					a.openSettings(settingsAI)
					a.prov.adding = true
				case "ai-models":
					a.openSettings(settingsAI)
					a.prov.tab = aiTabModels
					a.prov.pickTask = providers.TaskExplain
				case "ai-usage":
					a.openSettings(settingsAI)
					a.prov.tab = aiTabUsage
					a.reloadUsage()
				case "settings-tools":
					a.openLocalModels()
				case "settings-update":
					a.openSettings(settingsSources)
				case "settings-data":
					a.openSettings(settingsData)
				case "settings-about":
					a.openSettings(settingsAbout)
				case "settings-learn":
					a.openSettings(settingsLearn)
				case "words":
					a.openCollection(collectWords)
					for n, w := range []wordbook.Word{
						{ID: "emerge", Word: "emerging", IPA: "i'mə:dʒ", Meaning: "vi. 浮现, 形成, 出现, (事实)显露", Context: "这里指想法逐渐显现出来。", Tag: "四级", Sentence: "A new idea is emerging.", SentenceZh: "一个新想法正在浮现。", EpisodeID: "example", EpisodeTitle: "Everyday English · Fill Me In", Start: 4},
						{ID: "context", Word: "context", IPA: "'kɔntekst", Meaning: "n. 上下文, 语境, 背景", Tag: "四级", Sentence: "It makes more sense in context.", SentenceZh: "结合上下文，就更容易理解了。", EpisodeID: "example", EpisodeTitle: "Everyday English · Fill Me In", Start: 20},
					} {
						a.words().Save(w, time.Unix(1793000000+int64(n), 0))
					}
				case "library":
					a.page = pageLibrary
				case "import":
					a.page = pageImport
				case "import-search":
					a.page = pageImport
					a.searchQuery = "all ears english"
					a.finishSearch([]source.SearchResult{
						{Title: "All Ears English Podcast", Author: "Lindsay McMahon and Michelle Kaplan", Cover: "https://example.com/aee.jpg", Kind: "播客", Link: "https://feeds/a"},
						{Title: "All Ears English", Author: "@AllEarsEnglishPodcast", Kind: "YouTube", Link: "https://www.youtube.com/channel/UCajKaiBJSwYcDFbfMICpSpA"},
					}, nil)
				case "shows", "show-detail", "home", "home-importing", "home-playlist":
					show := library.Show{ID: "show", FeedURL: "https://example.com/feed", Title: "Everyday English Podcast", Author: "Example Author", Cover: "https://example.com/cover.jpg", Banner: "https://example.com/banner.jpg", Handle: "@EverydayEnglish", Stats: "41.9万位订阅者 · 44 个视频", About: "Join our English club: https://example.com/club"}
					items := []library.ShowItem{
						{GUID: "a", Title: "How to say \"fill me in\" naturally", Description: "Learn three polite ways to ask for an update.", AudioURL: "https://example.com/a.mp3", TranscriptURL: "https://example.com/a.srt", Published: 1793000000},
						{GUID: "b", Title: "Understanding fast speech", AudioURL: "https://example.com/b.mp3", Published: 1792000000},
						{GUID: "c", Title: "Vacation vlog: learn English with me", Description: "learn English on vacation with me", AudioURL: "https://www.youtube.com/watch?v=aaaaaaaaaaa", Views: 50138, Published: time.Now().AddDate(0, 0, -3).Unix()},
						{GUID: "d", Title: "45 minutes of British English practice", Description: "45 minutes of British English practice", AudioURL: "https://www.youtube.com/watch?v=bbbbbbbbbbb", Views: 728000, Published: time.Now().AddDate(0, 0, -12).Unix()},
						{GUID: "e", Title: "Sleep and learn English", AudioURL: "https://www.youtube.com/watch?v=ccccccccccc", Published: time.Now().AddDate(0, -2, 0).Unix()},
					}
					if _, err = s.SaveShow(show, items); err != nil {
						t.Fatal(err)
					}
					if err = s.MarkImported("show", "b", "example"); err != nil {
						t.Fatal(err)
					}
					for _, name := range []string{"All Ears English", "BBC Learning English", "English with Evie", "Lex Fridman Podcast", "No Priors"} {
						feedURL := "https://example.com/" + name
						if name == "English with Evie" || name == "BBC Learning English" {
							feedURL = "https://www.youtube.com/feeds/videos.xml?channel_id=" + name
						}
						extra := library.Show{ID: name, FeedURL: feedURL, Title: name, Cover: "https://example.com/" + name + ".jpg"}
						var many []library.ShowItem
						for n := range 15 {
							many = append(many, library.ShowItem{GUID: name + string(rune('a'+n)), Title: name + " episode " + fmt.Sprint(n+1), AudioURL: "https://example.com/e.mp3", Published: time.Now().AddDate(0, 0, -n).Add(-time.Duration(n) * time.Hour).Unix()})
						}
						if _, err = s.SaveShow(extra, many); err != nil {
							t.Fatal(err)
						}
					}
					a.reloadShows()
					a.page = pageShows
					if screen == "home" || screen == "home-importing" || screen == "home-playlist" {
						if err = s.MarkImported("show", "a", a.items[0].Episode.ID); err != nil {
							t.Fatal(err)
						}
						a.items[0].Updated = 1793200000
						for n, name := range []string{"All Ears English", "BBC Learning English", "English with Evie", "Lex Fridman Podcast"} {
							ep := a.items[0].Episode
							ep.ID, ep.Title, ep.Source = "earlier-"+name, "Earlier episode "+fmt.Sprint(n+1)+": talking about embarrassing moments", name
							a.items = append(a.items, library.Item{Episode: ep, Session: study.Session{Mode: study.Watch, Rate: 1, SegmentID: ep.Segments[n].ID}, Updated: 1793100000 - int64(n)*1000})
							if err = s.MarkImported(name, name+"a", ep.ID); err != nil {
								t.Fatal(err)
							}
						}
						a.reloadShows()
						a.page = pageHome
						a.playlistOpen = screen == "home-playlist"
					}
					if screen == "home-importing" {
						a.reloadShows()
						first := a.updates[0]
						a.jobs = []*importJob{
							{show: *a.showByID(first.ShowID), item: first.Item, running: true, status: "正在下载音频 6.2 / 9.0 MB", fraction: .5},
							{show: *a.showByID(a.updates[1].ShowID), item: a.updates[1].Item, running: true, status: "正在生成字幕 40%", fraction: .83},
							{show: *a.showByID(a.updates[2].ShowID), item: a.updates[2].Item, status: "排队中"},
						}
					}
					if screen == "show-detail" {
						a.openShow("show")
					}
				}
				if screen == "empty" {
					a.current = -1
					a.items = nil
				}
				tt := ui.NewTester(a.view, size.width, size.height)
				if screen == "ai-provider" {
					for _, name := range []string{"测试连接", "更多服务商操作"} {
						r, ok := tt.Find(name)
						if !ok || r.Y < 0 || r.Y+r.H > float32(size.height) {
							t.Fatalf("%s is outside the provider editor: %+v", name, r)
						}
					}
				}
				if screen == "word-card" || screen == "word-card-loading" {
					if err = tt.Click("fill"); err != nil {
						t.Fatal(err)
					}
					a.prefs.WordAI = true
					note := &wordNote{state: noteReady, text: "fill in 是固定搭配，意思是「向某人通报最新情况」。"}
					if screen == "word-card-loading" {
						note = &wordNote{state: noteLoading}
					}
					a.lookup.notes = map[string]*wordNote{noteKey("fill", a.segment()): note}
					tt.Frame()
				}
				if screen == "dictation" {
					a.listening.AnswerMode = fullDictation
					tt.Frame()
					if err = tt.Click("第 1 个词"); err != nil {
						t.Fatal(err)
					}
					tt.Type("Could you fill in?")
					if err = tt.Click("检查答案"); err != nil {
						t.Fatal(err)
					}
					var r ui.Rect
					for _, node := range tt.AccessAll() {
						if strings.HasPrefix(node.Name, "文本匹配率") {
							r = node.Bounds
						}
					}
					if r.W == 0 || r.Y < 0 || r.Y+r.H > float32(size.height) {
						t.Fatalf("dictation feedback not visible: %+v", r)
					}
				}
				if dir := os.Getenv("EARLOOP_PREVIEW_DIR"); dir != "" {
					if err = os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					f, err := os.Create(filepath.Join(dir, size.name+"-studio-"+screen+".png"))
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(f, tt.Image())
					f.Close()
					if err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

// fakeSecrets keeps keys in memory so tests never touch the real keychain.
type fakeSecrets map[string][]byte

func (f fakeSecrets) Get(name string) ([]byte, error) {
	if v, ok := f[name]; ok {
		return v, nil
	}
	return nil, errors.New("not found")
}
func (f fakeSecrets) Set(name string, value []byte) error { f[name] = value; return nil }
func (f fakeSecrets) Delete(name string) error            { delete(f, name); return nil }
