package desktop

import (
	"fmt"
	"image/color"
	"path/filepath"
	"testing"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestSharedSentenceAndDictationPrivacy(t *testing.T) {
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep := study.Episode{ID: "example", Title: "Practice", TranscriptVersion: "one", Segments: []study.Segment{{ID: "a", Text: "fill me in", Start: 0, End: 3}, {ID: "b", Text: "a future secret", Start: 3, End: 6}}}
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: 0, items: []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, SegmentID: "a", Rate: 1}}}, bookmarks: map[string]bool{}}
	unlockAll(t, a)
	tt := ui.NewTester(a.view, 1340, 900)
	chooseStudyMode(t, tt, "听写练习")
	if tt.HasText("fill me in") || tt.HasText("a future secret") {
		t.Fatal("dictation leaked an answer")
	}
	if err = tt.Click("第 1 个词"); err != nil {
		t.Fatal(err)
	}
	tt.SetSize(1120, 760)
	tt.Type("fill")
	tt.TypeKey(0, ui.KeySpace, " ")
	tt.Type("in")
	first, firstOK := tt.Access("第 1 个词")
	second, secondOK := tt.Access("第 2 个词")
	if !firstOK || !secondOK || !tt.Focused("第 2 个词") || first.Value != "fill" || second.Value != "in" || a.answer != "fill in" {
		t.Fatalf("a space must end the word and move to the next box: %+v %+v, answer=%q", first, second, a.answer)
	}
	if err = tt.Click("检查答案"); err != nil {
		t.Fatal(err)
	}
	if a.grade == nil || a.grade.Accuracy != 66 {
		t.Fatalf("bad result: %+v", a.grade)
	}
	if !tt.HasText("fill me in") || tt.HasText("a future secret") {
		t.Fatal("reveal must apply only to the current sentence")
	}
	chooseStudyMode(t, tt, "口语跟读")
	if a.segment().ID != "a" || a.answer != "fill in" {
		t.Fatal("mode switch lost sentence or draft")
	}
	chooseStudyMode(t, tt, "听写练习")
	if a.answer != "fill in" {
		t.Fatal("dictation draft was cleared")
	}
	clickPanelTab(t, tt, "字幕")
	if err = tt.Click("标记句子 a"); err != nil {
		t.Fatal(err)
	}
	marks, err := s.Bookmarks(ep)
	if err != nil || !marks["a"] {
		t.Fatal("bookmark not persisted")
	}
	// Accessibility can read the last frame between a library switch and
	// its redraw. Replacing a list must leave that frame's state alive.
	a.selectEpisode(0)
	_ = tt.AccessAll()
}

func TestSidebarNavigationAndSettingsSubpages(t *testing.T) {
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep := study.Episode{ID: "example", Title: "Practice", TranscriptVersion: "one", Segments: []study.Segment{{ID: "a", Text: "fill me in", Start: 0, End: 3}}}
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: 0, items: []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, SegmentID: "a", Rate: 1}}}, bookmarks: map[string]bool{}}
	a.page = pageHome
	tt := ui.NewTester(a.view, 1340, 900)
	for _, step := range []struct {
		click string
		page  page
	}{{"添加素材", pageImport}, {"首页", pageHome}, {"素材与订阅", pageLibrary}, {"播放记录", pageHistory}, {"设置", pageSettings}} {
		if err = tt.Click(step.click); err != nil {
			t.Fatalf("%s: %v", step.click, err)
		}
		if a.page != step.page {
			t.Fatalf("%s opened page %d, want %d", step.click, a.page, step.page)
		}
	}
	// Unavailable media is not a ready homepage task; browsing the saved
	// transcript remains available through the library.
	if err = tt.Click("首页"); err != nil {
		t.Fatal(err)
	}
	if err = tt.Click("查看已下载"); err != nil || a.page != pageLibrary {
		t.Fatalf("unavailable media opens the library: %v, page %d", err, a.page)
	}
	if err = tt.Click("Practice"); err != nil || a.page != pageStudy {
		t.Fatalf("library browsing opens the study page: %v, page %d", err, a.page)
	}
	unlockAll(t, a)
	tt = ui.NewTester(a.view, 1340, 900)
	chooseStudyMode(t, tt, "口语跟读")
	if a.item().Session.Mode != study.Shadow {
		t.Fatal("mode switch did not change the study mode")
	}
	studyClick(t, tt, "返回")
	if err = tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, step := range []struct {
		click string
		tab   settingsTab
	}{{"数据与缓存", settingsData}, {"关于", settingsAbout}, {"AI 服务", settingsAI}} {
		if err = tt.Click(step.click); err != nil {
			t.Fatalf("%s: %v", step.click, err)
		}
		if a.page != pageSettings || a.settingsTab != step.tab {
			t.Fatalf("%s opened %d/%d", step.click, a.page, a.settingsTab)
		}
	}
	if !tt.HasText("添加服务商") {
		t.Fatal("AI settings page is not shown")
	}
}

func newTester(a *app, width, height int) *ui.Tester { return ui.NewTester(a.view, width, height) }

// luminance is the perceived brightness of a pixel, 0 (black) to 255 (white).
func luminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	return (0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)) / 257
}

// TestBannerCloseIconStaysLegibleOnHover guards the inverted error banner: its
// white icon must not land on a light hover fill.
func TestBannerCloseIconStaysLegibleOnHover(t *testing.T) {
	for _, isError := range []bool{true, false} {
		a := newImportTestApp(t, podcastServer(t))
		label := "知道了"
		if isError {
			a.err, label = "导入失败", "关闭"
		} else {
			a.notice = "已导入"
		}
		tt := newTester(a, 1120, 760)
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("banner close button not found (error=%v)", isError)
		}
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
		tt.Frame()
		img := tt.Image()
		fill := luminance(img.At(int(r.X)+16, int(r.Y+r.H/2))) // left edge: inside the fill, clear of the icon
		spread := 0.0
		for y := int(r.Y) + 8; y < int(r.Y+r.H)-8; y++ { // the middle, clear of rounded corners
			for x := int(r.X) + 8; x < int(r.X+r.W)-8; x++ {
				if d := luminance(img.At(x, y)) - fill; d > spread {
					spread = d
				} else if -d > spread {
					spread = -d
				}
			}
		}
		if spread < 100 {
			t.Fatalf("error=%v: icon contrast with the hovered fill is only %.0f", isError, spread)
		}
	}
}

func TestHomeListsRecentEpisodesAndOpensStudy(t *testing.T) {
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep := study.Episode{ID: "example", Title: "Practice", TranscriptVersion: "one", Segments: []study.Segment{{ID: "a", Text: "fill me in", Start: 0, End: 3}}}
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	show := library.Show{ID: "show", FeedURL: "https://example.com/feed", Title: "Daily Show"}
	items := []library.ShowItem{{GUID: "old", Title: "Older news", AudioURL: "https://example.com/1.mp3", Published: 100}, {GUID: "new", Title: "Fresh news", AudioURL: "https://example.com/2.mp3", Published: 200}, {GUID: "done", Title: "Seen news", AudioURL: "https://example.com/3.mp3", Published: 300}}
	if _, err = s.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	if err = s.MarkImported("show", "done", "example"); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: -1, page: pageHome, prefs: defaultPreferences, bookmarks: map[string]bool{}}
	if a.items, err = s.List(); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	if len(a.updates) != 2 || a.updates[0].Item.GUID != "new" {
		t.Fatalf("updates must be the newest episodes not yet imported: %+v", a.updates)
	}
	tt := newTester(a, 1340, 900)
	if !tt.HasText("Fresh news") || tt.HasText("Seen news") {
		t.Fatal("home must list pending subscription episodes only")
	}
	if err = tt.Click("继续学习 Practice"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageStudy || a.item() == nil || a.item().Episode.ID != "example" {
		t.Fatalf("recent card opened page %d", a.page)
	}
}

func TestSidebarListsSubscriptionsWithPicturesAndOpensThem(t *testing.T) {
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, name := range []string{"Alpha", "Busy Show"} {
		show := library.Show{ID: name, FeedURL: "https://example.com/" + name, Title: name, Cover: "https://example.com/cover-" + name + ".png"}
		var items []library.ShowItem
		for n := range []int{3, 120}[i] {
			items = append(items, library.ShowItem{GUID: fmt.Sprint(n), Title: "ep", AudioURL: "https://example.com/a.mp3"})
		}
		if _, err = s.SaveShow(show, items); err != nil {
			t.Fatal(err)
		}
	}
	a := &app{store: s, current: -1, page: pageHome, prefs: defaultPreferences, bookmarks: map[string]bool{}}
	asked := map[string]bool{}
	a.thumbs.fetch = func(url string) ([]byte, error) { asked[url] = true; return solidPNG(t, 80), nil }
	a.reloadShows()
	tt := newTester(a, 1340, 900)
	studyClick(t, tt, "素材与订阅")
	if !tt.HasText("99+") || !tt.HasText("3") {
		t.Fatal("each subscription shows how many episodes are not imported, capped at 99+")
	}
	if !asked["https://example.com/cover-Alpha.png"] || !asked["https://example.com/cover-Busy Show.png"] {
		t.Fatalf("sidebar must load each show's picture: %v", asked)
	}
	if err = tt.Click("打开订阅 Alpha"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageShows || a.showID != "Alpha" {
		t.Fatalf("clicking a subscription opened page %d show %q", a.page, a.showID)
	}
	if tt.HasText("添加订阅") {
		t.Fatal("adding material has one entry: the 添加素材 button")
	}
}

func TestLongTimesStayOnOneLine(t *testing.T) {
	for _, tc := range []struct {
		seconds float64
		want    string
	}{{59, "00:59"}, {3600, "1:00:00"}, {6250, "1:44:10"}, {-3, "00:00"}} {
		if got := clock(tc.seconds); got != tc.want {
			t.Fatalf("clock(%v) = %q, want %q", tc.seconds, got, tc.want)
		}
	}
	// The old label: a fixed width and no limit on lines.
	oldLabel := func(c *ui.Context, text string) ui.Element {
		return ui.Text(c, text).Font("monospace").FontSize(fontCaption).Width(36)
	}
	old := func(c *ui.Context) {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			oldLabel(c, clock(50))
			ui.Box(c).Grow(1)
			oldLabel(c, clock(6250))
		})
	}
	oneLine, _ := ui.NewTester(old, 600, 100).Find("00:50")
	wrapped, _ := ui.NewTester(old, 600, 100).Find("1:44:10")
	if wrapped.H <= oneLine.H*1.5 {
		t.Fatalf("the old fixed label should wrap here (%v vs %v), or this test guards nothing", wrapped.H, oneLine.H)
	}
	width := timecodeWidth(clock(6250))
	fixed := func(c *ui.Context) {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			timecode(c, clock(50)).Width(width)
			ui.Box(c).Grow(1)
			timecode(c, clock(6250)).Width(width)
		})
	}
	sized, ok := ui.NewTester(fixed, 600, 100).Find("1:44:10")
	if !ok || sized.H > oneLine.H*1.2 {
		t.Fatalf("a %q label wrapped: height %v against one line %v", "1:44:10", sized.H, oneLine.H)
	}
}

// TestPlayerBarPreviewShowsExpandIconOnHover checks that pointing at the
// preview darkens it, which is what makes room for the expand icon.
func TestPlayerBarPreviewShowsExpandIconOnHover(t *testing.T) {
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep := study.Episode{ID: "example", Title: "Practice", TranscriptVersion: "one", Segments: []study.Segment{{ID: "a", Text: "fill me in", Start: 0, End: 3}}}
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: 0, page: pageHome, items: []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, SegmentID: "a", Rate: 1}}}, bookmarks: map[string]bool{}}
	tt := newTester(a, 1340, 900)
	r, ok := tt.Find("继续学习 Practice")
	if !ok {
		t.Fatal("player bar not found")
	}
	settle(tt)
	x, y := r.X+barPreviewWidth/2, r.Y+r.H/2
	tt.Move(r.X+r.W-20, y) // on the title, away from the preview
	tt.Frame()
	before := luminance(tt.Image().At(int(r.X)+16, int(y)))
	tt.Move(x, y)
	tt.Frame()
	tt.Frame()
	after := luminance(tt.Image().At(int(r.X)+16, int(y)))
	if after >= before-10 {
		t.Fatalf("the preview must darken under the pointer: %.0f -> %.0f", before, after)
	}
}

// TestStudyAudioShowsABareRecordAndLeavesToThePlayerBar checks that an audio
// episode's stage is the record alone, with no box or corner button around it,
// and that the back button leads to the page the study page was opened from,
// where the player bar shows the episode.
func TestStudyAudioShowsABareRecordAndLeavesToThePlayerBar(t *testing.T) {
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep := study.Episode{ID: "example", Title: "Practice", TranscriptVersion: "one", Segments: []study.Segment{{ID: "a", Text: "fill me in", Start: 0, End: 3}}}
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: 0, page: pageLibrary, media: mediaUsable, items: []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, SegmentID: "a", Rate: 1}}}, bookmarks: map[string]bool{}}
	a.showStudy()
	tt := newTester(a, 1280, 900)
	record, ok := tt.Find("点击音频播放")
	if !ok || record.W < vinylWidth-1 || record.W > vinylWidth+1 || record.H < vinylHeight-1 || record.H > vinylHeight+1 {
		t.Fatalf("an audio episode shows a bare record, with its tonearm, and no box: %+v", record)
	}
	tt.Move(record.X+record.W/2, record.Y+record.H/2)
	tt.Frame()
	if _, ok = tt.Find("收起到播放栏"); ok {
		t.Fatal("the record has no box to collapse; the back button leaves the page")
	}
	a.showStudy()
	tt = newTester(a, 1280, 900)
	if err = tt.Click("返回"); err != nil || a.page != pageLibrary {
		t.Fatalf("back: %v, page %d", err, a.page)
	}
}

func TestPassedDictationOffersTheNextSentence(t *testing.T) {
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep := study.Episode{ID: "example", Title: "Practice", TranscriptVersion: "one", Segments: []study.Segment{{ID: "a", Text: "fill me in", Start: 0, End: 3}, {ID: "b", Text: "second one", Start: 3, End: 6}}}
	if err = s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: 0, items: []library.Item{{Episode: ep, Session: study.Session{Mode: study.Dictation, SegmentID: "a", Rate: 1}}}, bookmarks: map[string]bool{}}
	unlockAll(t, a)
	a.sidebarTab = tabPractice
	tt := ui.NewTester(a.view, 1340, 900)
	check := func(answer string) {
		t.Helper()
		if err := tt.Click("第 1 个词"); err != nil {
			t.Fatal(err)
		}
		tt.Type(answer)
		if err := tt.Click("检查答案"); err != nil {
			t.Fatal(err)
		}
	}
	check("fill in")
	if tt.HasText("通过了，听下一句") {
		t.Fatal("a wrong answer must not offer the next sentence")
	}
	if err := tt.Click("重新听写"); err != nil {
		t.Fatal(err)
	}
	check("Fill me in!")
	if err := tt.Click("通过了，听下一句"); err != nil {
		t.Fatal(err)
	}
	if a.segment().ID != "b" || a.grade != nil || a.answer != "" {
		t.Fatalf("segment %s, grade %+v, answer %q", a.segment().ID, a.grade, a.answer)
	}
	check("second one")
	if err := tt.Click("完成本集"); err != nil {
		t.Fatal(err)
	}
	if !a.practice.Finished || !tt.HasText("整集已听完") {
		t.Fatal("going on from the last sentence must end the episode")
	}
}
