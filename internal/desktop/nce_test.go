package desktop

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
)

const nceLesson = "第一册 第1、2课 · Excuse Me"

// courseApp is an app with the course stored, as after a start.
func courseApp(t *testing.T, region string) *app {
	t.Helper()
	a, _ := newProviderApp(t)
	a.prefs.Region = region
	a.page = pageLibrary
	// The covers of the lessons are fetched in the background; a test must
	// never reach the network, which is slow or absent on a build machine.
	a.thumbs.fetch = func(url string) ([]byte, error) { return solidPNG(t, uint8(len(url)*9)), nil }
	a.seedNCE()
	a.reloadShows()
	return a
}

// The course is for every learner: the same entry in the sidebar before the
// region is chosen and in both regions, apart from the subscriptions.
func TestCourseIsInTheSidebarForEveryRegion(t *testing.T) {
	for _, region := range []string{"", regionChina, regionGlobal} {
		a := courseApp(t, region)
		tt := newTester(a, 1340, 900)
		tt.Frame()
		if !tt.HasText("新概念英语") || !tt.HasText("订阅  0") {
			t.Fatalf("region %q: the course is listed, and is not a subscription", region)
		}
		if err := tt.Click("新概念英语"); err != nil || !a.nceOpen() {
			t.Fatalf("region %q: opening the course: %v, page %d, show %q", region, err, a.page, a.showID)
		}
		tt.Frame()
		if !tt.HasText(nceLesson) || !tt.HasText("276 篇课文 / 已下载 0") {
			t.Fatalf("region %q: the lessons of all four books are listed", region)
		}
		if tt.HasText("检查更新") || tt.HasText("更多") || tt.HasText("取消订阅") {
			t.Fatalf("region %q: the course has nothing to refresh or unsubscribe from", region)
		}
		if err := tt.Click("订阅总览"); err != nil || a.nceOpen() {
			t.Fatalf("region %q: leaving the course: %v", region, err)
		}
	}
}

// The course shows one book at a time, the first when it opens, and the
// choice survives searching but not leaving the course.
func TestCourseShowsOneBookAtATime(t *testing.T) {
	a := courseApp(t, regionGlobal)
	tt := newTester(a, 1340, 900)
	if err := tt.Click("新概念英语"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText(nceLesson) || tt.HasText("第二册 第1课 · A Private Conversation") {
		t.Fatal("the first book opens alone")
	}
	for i, want := range []struct{ book, lesson string }{
		{"第二册", "第二册 第1课 · A Private Conversation"},
		{"第三册", "第三册 第1课 · A Puma at Large"},
		{"第四册", "第四册 第1课 · Finding Fossil Man"},
		{"第一册", nceLesson},
	} {
		if err := tt.Click(want.book); err != nil {
			t.Fatalf("%s: %v", want.book, err)
		}
		tt.Frame()
		if !tt.HasText(want.lesson) {
			t.Fatalf("%s: its first lesson is listed", want.book)
		}
		for _, other := range []string{nceLesson, "第二册 第1课 · A Private Conversation", "第三册 第1课 · A Puma at Large", "第四册 第1课 · Finding Fossil Man"} {
			if other != want.lesson && tt.HasText(other) {
				t.Fatalf("%s must not list %q (step %d)", want.book, other, i)
			}
		}
	}
	// The other filters work inside the book.
	if err := tt.Click("第三册"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("有字幕"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("第三册 第1课 · A Puma at Large") || tt.HasText(nceLesson) {
		t.Fatal("filters apply within the chosen book")
	}
	// Leaving and coming back starts from the first book again.
	if err := tt.Click("订阅总览"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("新概念英语"); err != nil || a.showFilter.book != 0 {
		t.Fatalf("book after returning: %d, %v", a.showFilter.book, err)
	}
}

// The course page holds at the two supported sizes; set
// EARLOOP_SIDEBAR_SCREENSHOT_DIR to look at it.
func TestCoursePageAtBothSizes(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := courseApp(t, regionChina)
		tt := newTester(a, size[0], size[1])
		if err := tt.Click("新概念英语"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second) // past the page transition
		tt.Frame()
		sidebarLayoutScreenshot(t, tt, "course", size)
		if rect, ok := tt.Find(nceLesson); !ok || rect.X+rect.W > float32(size[0]) || rect.Y+rect.H > float32(size[1]) {
			t.Fatalf("%v: the first lesson is on screen: %v %v", size, rect, ok)
		}
	}
}

func TestCourseIsInTheFoldedSidebarToo(t *testing.T) {
	a := courseApp(t, regionChina)
	a.prefs.CompactSidebar = true
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if err := tt.Click("新概念英语"); err != nil || !a.nceOpen() {
		t.Fatalf("the rail keeps the course reachable: %v, page %d", err, a.page)
	}
}

// The lessons are always there to study, so they are never "new" on the home
// page, and starting again keeps what was imported.
func TestCourseLessonsAreNotUpdatesAndKeepTheirImports(t *testing.T) {
	a := courseApp(t, regionGlobal)
	if len(a.updates) != 0 {
		t.Fatalf("lessons are not updates: %d", len(a.updates))
	}
	items, err := a.store.ShowItems(nceShowID)
	if err != nil || len(items) != 276 {
		t.Fatalf("%d lessons, %v", len(items), err)
	}
	if err := a.store.MarkImported(nceShowID, items[0].GUID, "episode-1"); err != nil {
		t.Fatal(err)
	}
	a.seedNCE()
	a.reloadShows()
	if a.course.Imported != 1 || len(a.shows) != 0 {
		t.Fatalf("seeding again must not forget imports: imported %d, subscriptions %d", a.course.Imported, len(a.shows))
	}
}

// A lesson is imported with the course's own LRC subtitles, English and
// Chinese on one line, so nothing has to be recognised.
func TestImportingALessonUsesItsLRCSubtitles(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".lrc") {
			w.Write([]byte("[ti:Excuse Me]\n[00:00.61]Lesson 1 | 第1课\n[00:02.71]Excuse me! | 打扰一下！\n[00:05.61]Is this your handbag? | 这是你的手提包吗？\n"))
			return
		}
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(testWAV())
	}))
	defer srv.Close()
	a := newImportTestApp(t, srv)
	installFakeTools(t, a)
	a.seedNCE()
	a.reloadShows()
	a.jobPrefs.Transcribe = false
	item := library.ShowItem{GUID: "nce:NCE1:001&002.Excuse Me", Title: nceLesson, AudioURL: srv.URL + "/lesson.mp3", TranscriptURL: srv.URL + "/lesson.lrc"}

	out, err := a.workShowItem(context.Background(), func(string) {}, a.course, item)
	if err != nil || len(out.episodes) != 1 {
		t.Fatalf("import = %+v, %v", out, err)
	}
	ep := out.episodes[0].episode
	if ep.SubtitleSource != subtitleOfficial || ep.Title != nceLesson || len(ep.Segments) == 0 {
		t.Fatalf("episode = %+v", ep)
	}
	if first := ep.Segments[0]; first.Translation == "" {
		t.Fatalf("the Chinese line is kept as the translation: %+v", first)
	}
}

// A lesson of the course shows its illustrations where an audio episode shows
// the record, on the playback page and the focus page, and the picture follows
// the sentence being studied.
func TestLessonStageShowsTheIllustrationOfTheSentence(t *testing.T) {
	for _, page := range []page{pageStudy, pageFocus} {
		a := docsApp(t)
		a.media = mediaUsable
		if a.vinylStage() == false {
			t.Fatal("an ordinary audio episode shows the record")
		}
		ep := a.item().Episode
		a.imported = map[string]library.RecentItem{ep.ID: {ShowID: nceShowID, Item: library.ShowItem{GUID: "nce:NCE1:001&002.Excuse Me"}}}
		if page == pageStudy {
			a.showStudy()
		} else {
			a.enterFocus()
		}
		if a.vinylStage() || (page == pageFocus && !a.focus.Video) {
			t.Fatalf("page %d: a lesson shows its picture, not the record", page)
		}
		tt := newTester(a, 1340, 900)
		scene := func() string {
			for range 200 {
				tt.Frame()
				if bmp, url := a.illustrationOf(a.item().Episode); bmp != nil {
					return url
				}
				time.Sleep(10 * time.Millisecond)
			}
			t.Fatalf("page %d: the picture never arrived", page)
			return ""
		}
		// The saved sentence starts at 4 s, in the first scene.
		if got := scene(); !strings.HasSuffix(got, "/nce1/l1/0.webp") {
			t.Fatalf("page %d: scene at the start: %s", page, got)
		}
		a.item().Session.SegmentID = "5" // 20 s: the third scene is on from 16.7 s
		if got := scene(); !strings.HasSuffix(got, "/nce1/l1/2.webp") {
			t.Fatalf("page %d: the scene follows the sentence: %s", page, got)
		}
		tt.Advance(time.Second)
		tt.Frame()
		sidebarLayoutScreenshot(t, tt, fmt.Sprintf("lesson-stage-%d", page), [2]int{1340, 900})
	}
}

// The lessons are cards in several columns, which enter in turn and enter
// again when another book is chosen.
func TestCourseLessonsAreCardsThatEnterInTurn(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := courseApp(t, regionGlobal)
		tt := newTester(a, size[0], size[1])
		if err := tt.Click("新概念英语"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		tt.Frame()
		first, ok1 := tt.Find(nceLesson)
		second, ok2 := tt.Find("第一册 第3、4课 · Sorry, Sir")
		third, ok3 := tt.Find("第一册 第5、6课 · Nice to Meet You")
		if !ok1 || !ok2 || !ok3 || second.X <= first.X || third.X <= second.X || second.Y != first.Y {
			t.Fatalf("%v: lessons side by side: %v %v %v", size, first, second, third)
		}
		if tt.FramePending() {
			t.Fatalf("%v: the settled page still requests frames", size)
		}
		if err := tt.Click("第二册"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.FramePending() {
			t.Fatalf("%v: choosing a book did not start the cards entering", size)
		}
		tt.Advance(time.Second)
		tt.Frame()
		if tt.FramePending() || !tt.HasText("第二册 第1课 · A Private Conversation") {
			t.Fatalf("%v: the entrance did not settle on the second book", size)
		}
	}
}

// The lessons' pictures are asked for one at a time in the order the cards
// are laid out, and each fades in once it has arrived.
func TestCourseCoversArriveInOrderAndFadeIn(t *testing.T) {
	a := courseApp(t, regionGlobal)
	var asked []string
	a.thumbs.fetch = func(url string) ([]byte, error) {
		asked = append(asked, url)
		return solidPNG(t, 90), nil
	}
	tt := newTester(a, 1340, 900)
	if err := tt.Click("新概念英语"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	items := source.NCEFeed().Items
	var covers []string
	for _, url := range asked {
		if source.IsNCEImage(url) && url != a.course.Cover {
			covers = append(covers, url)
		}
	}
	if len(covers) < 4 {
		t.Fatalf("the first line of cards asks for its pictures: %v", asked)
	}
	for i, url := range covers {
		if url != items[i].Thumb {
			t.Fatalf("picture %d asked for out of order: %s, want %s", i, url, items[i].Thumb)
		}
	}
	if !tt.FramePending() {
		t.Fatal("arriving pictures do not fade in")
	}
	tt.Advance(time.Second)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("the fade of the pictures never settles")
	}
}
