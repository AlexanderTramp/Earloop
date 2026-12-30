package desktop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
)

const (
	voaLevel1First = "第一级 第1课 · Welcome!"
	voaLevel2First = "第二级 第1课 · Budget Cuts"
)

func multiCourseApp(t *testing.T, region string) *app {
	t.Helper()
	a, _ := newProviderApp(t)
	a.prefs.Region = region
	a.page = pageLibrary
	a.thumbs.fetch = func(url string) ([]byte, error) { return solidPNG(t, uint8(len(url)*9)), nil }
	a.seedCourses()
	a.reloadShows()
	return a
}

// Both built-in courses appear for every region without being mixed into
// subscriptions or subscription updates.
func TestBuiltinCoursesAreAvailableForEveryRegion(t *testing.T) {
	for _, region := range []string{"", regionChina, regionGlobal} {
		a := multiCourseApp(t, region)
		if len(a.shows) != 0 {
			t.Fatalf("region %q: built-in courses must not be subscriptions: %d", region, len(a.shows))
		}
		if len(a.updates) != 0 {
			t.Fatalf("region %q: built-in courses must not appear as updates: %d", region, len(a.updates))
		}
		tt := newTester(a, 1340, 900)
		tt.Frame()
		if !tt.HasText("新概念英语全四册") || !tt.HasText("VOA 日常英语") {
			t.Fatalf("region %q: both built-in courses should be listed in the rail", region)
		}
		if err := tt.Click("VOA 日常英语"); err != nil || !a.courseOpen(voaLLEShowID) {
			t.Fatalf("region %q: opening VOA course: %v, page=%d, show=%q", region, err, a.page, a.showID)
		}
		tt.Frame()
		if !tt.HasText(voaLevel1First) || !tt.HasText("82 节情景课 / 已下载 0") {
			t.Fatalf("region %q: VOA course header and first lesson should be shown", region)
		}
		if tt.HasText("检查更新") || tt.HasText("取消订阅") {
			t.Fatalf("region %q: built-in courses have nothing to refresh or unsubscribe from", region)
		}
	}
}

// VOA Let's Learn English switches cleanly between Level 1 and Level 2 and
// resets to Level 1 after leaving and returning.
func TestVOACourseSwitchesBetweenLevels(t *testing.T) {
	a := multiCourseApp(t, regionGlobal)
	tt := newTester(a, 1340, 900)
	if err := tt.Click("VOA 日常英语"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText(voaLevel1First) || tt.HasText(voaLevel2First) {
		t.Fatal("level 1 opens alone")
	}
	if err := tt.Click("第二级"); err != nil {
		t.Fatalf("switch to level 2: %v", err)
	}
	tt.Frame()
	if !tt.HasText(voaLevel2First) || tt.HasText(voaLevel1First) {
		t.Fatal("level 2 should show only its lessons")
	}
	if err := tt.Click("第一级"); err != nil {
		t.Fatalf("switch back to level 1: %v", err)
	}
	tt.Frame()
	if !tt.HasText(voaLevel1First) || tt.HasText(voaLevel2First) {
		t.Fatal("level 1 should show only its lessons again")
	}
	// Leaving and returning starts at Level 1.
	if err := tt.Click("全部本地素材"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("VOA 日常英语"); err != nil || a.showFilter.book != 0 {
		t.Fatalf("level after returning: %d, %v", a.showFilter.book, err)
	}
}

// Re-seeding built-in courses preserves imported lessons for every course.
func TestReseedingAllCoursesPreservesImports(t *testing.T) {
	a := multiCourseApp(t, regionChina)
	voaItems, err := a.store.ShowItems(voaLLEShowID)
	if err != nil || len(voaItems) != 82 {
		t.Fatalf("voa items = %d, err = %v", len(voaItems), err)
	}
	if err := a.store.MarkImported(voaLLEShowID, voaItems[0].GUID, "voa-ep-1"); err != nil {
		t.Fatal(err)
	}
	a.seedCourses()
	a.reloadShows()
	if got := a.courseShow(voaLLEShowID).Imported; got != 1 {
		t.Fatalf("voa imported = %d, want 1", got)
	}
	if len(a.shows) != 0 {
		t.Fatalf("subscriptions = %d, want 0", len(a.shows))
	}
}

// Discover showcase cards jump straight to the matching level or book.
func TestDiscoverShowcaseOpensVOALevel2(t *testing.T) {
	a := multiCourseApp(t, regionGlobal)
	a.page = pageDiscover
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if err := tt.Click("VOA 日常英语 · 第二级"); err != nil {
		t.Fatalf("click VOA level 2 showcase card: %v", err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !a.courseOpen(voaLLEShowID) || a.showFilter.book != 1 {
		t.Fatalf("expected VOA level 2 open, got show=%q book=%d", a.showID, a.showFilter.book)
	}
	if !tt.HasText(voaLevel2First) {
		t.Fatal("expected level 2 first lesson visible")
	}
}

// VOA course page fits cleanly at both default and minimum window sizes.
func TestVOACoursePageAtBothSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := multiCourseApp(t, regionChina)
		tt := newTester(a, size[0], size[1])
		if err := tt.Click("VOA 日常英语"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		tt.Frame()
		if rect, ok := tt.Find(voaLevel1First); !ok || rect.X+rect.W > float32(size[0]) || rect.Y+rect.H > float32(size[1]) {
			t.Fatalf("%v: first VOA lesson out of bounds: %v %v", size, rect, ok)
		}
	}
}

// Classic sidebar lists every seeded built-in course under 发现.
func TestClassicSidebarListsSeededBuiltinCourses(t *testing.T) {
	a := multiCourseApp(t, regionGlobal)
	tt := sidebarTester(a, 1280, 800)
	tt.Frame()
	if !tt.HasText("新概念英语") || !tt.HasText("VOA 日常英语") {
		t.Fatalf("expected both built-in courses in sidebar, got %v", tt.Texts())
	}
	if err := tt.Click("VOA 日常英语"); err != nil || !a.courseOpen(voaLLEShowID) {
		t.Fatalf("clicking VOA in sidebar: %v, show=%q", err, a.showID)
	}
}

// Importing a VOA lesson downloads directly over HTTP using its mirrored video
// and WebVTT subtitles without invoking yt-dlp or local speech recognition.
func TestImportingVOALessonUsesMirroredMediaAndVTT(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".vtt") {
			w.Header().Set("Content-Type", "text/vtt; charset=utf-8")
			w.Write([]byte("WEBVTT\n\n00:00:01.000 --> 00:00:03.500\nHello! My name is Anna.\n\n00:00:04.000 --> 00:00:06.500\nWelcome to Washington, D.C.!\n"))
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		w.Write(testWAV())
	}))
	defer srv.Close()
	a := newImportTestApp(t, srv)
	installFakeTools(t, a)
	a.seedCourses()
	a.reloadShows()
	a.jobPrefs.Transcribe = false
	voa := a.courseShow(voaLLEShowID)
	item := library.ShowItem{
		GUID:          "voa-lle:L1:01",
		Title:         voaLevel1First,
		AudioURL:      srv.URL + "/voa-lle/l1/01-WR9_nsLyaEY.mp4",
		TranscriptURL: srv.URL + "/voa-lle/l1/01-WR9_nsLyaEY.vtt",
	}

	out, err := a.workShowItem(context.Background(), func(string) {}, voa, item)
	if err != nil || len(out.episodes) != 1 {
		t.Fatalf("import = %+v, %v", out, err)
	}
	ep := out.episodes[0].episode
	if ep.SubtitleSource != subtitleOfficial || ep.Title != voaLevel1First || len(ep.Segments) != 2 {
		t.Fatalf("episode = %+v", ep)
	}
	if !strings.HasSuffix(ep.MediaPath, ".mp4") {
		t.Fatalf("media path = %q, want .mp4", ep.MediaPath)
	}
}
