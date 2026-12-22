package desktop

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.Local) }

func TestAgoText(t *testing.T) {
	now := day(2026, time.November, 25)
	for _, tc := range []struct {
		at   time.Time
		want string
	}{
		{now, "今天"},
		{day(2026, time.November, 24), "昨天"},
		{day(2026, time.November, 22), "3 天前"},
		{day(2026, time.November, 13), "11月13日"},
		{day(2025, time.November, 13), "2025年11月13日"},
	} {
		if got := agoText(tc.at, now); got != tc.want {
			t.Errorf("agoText(%v) = %q, want %q", tc.at.Format("2006-01-02"), got, tc.want)
		}
	}
}

func TestShowRowsFilterByMonthQueryAndKind(t *testing.T) {
	a := &app{}
	at := func(y int, m time.Month, d int) int64 { return day(y, m, d).Unix() }
	items := []library.ShowItem{
		{GUID: "1", Title: "Fill me in", Published: at(2026, time.November, 20)},
		{GUID: "2", Title: "Fast speech", TranscriptURL: "x.srt", Published: at(2026, time.October, 5)},
		{GUID: "3", Title: "Older talk", Published: at(2025, time.October, 5)},
	}
	now := day(2026, time.November, 25)
	count := func(f showFilter) (episodes int) {
		for _, r := range a.showRows(items, f, 3, false) {
			if r.kind == rowEpisodes {
				episodes += len(r.items)
			}
		}
		return episodes
	}
	for _, tc := range []struct {
		name string
		f    showFilter
		want int
	}{
		{"all", showFilter{year: 2026}, 3},
		{"october of 2026", showFilter{year: 2026, month: 10}, 1},
		{"query", showFilter{year: 2026, query: "FAST"}, 1},
		{"subtitled", showFilter{year: 2026, kind: filterSubtitled}, 1},
		{"nothing watched", showFilter{year: 2026, kind: filterWatched}, 0},
		{"everything unfinished", showFilter{year: 2026, kind: filterUnfinished}, 3},
	} {
		if got := count(tc.f); got != tc.want {
			t.Errorf("%s: %d episodes, want %d", tc.name, got, tc.want)
		}
	}
	rows := a.showRows(items, showFilter{year: 2026, query: "zzz"}, 3, false)
	if rows[len(rows)-1].kind != rowNothing {
		t.Fatalf("a search without a hit must say so: %+v", rows)
	}
	if first, last := yearSpan(items, now); first != 2025 || last != 2026 {
		t.Fatalf("year span = %d..%d", first, last)
	}
	if got := monthCounts(items, 2026); got[9] != 1 || got[10] != 1 || got[0] != 0 {
		t.Fatalf("month counts = %v", got)
	}
}

func TestSubscriptionDetailReturnsToListFromSidebar(t *testing.T) {
	a, show, _ := episodeApp(t)
	a.openShow(show.ID)
	tester := newTester(a, 1120, 760)
	if vibrantOn {
		if err := tester.Click("素材与订阅"); err != nil {
			t.Fatal(err)
		}
		if a.page != pageLibrary {
			t.Fatalf("the top island must return to the library/subscriptions page, got %d", a.page)
		}
		return
	}
	if err := tester.Click("订阅总览"); err != nil {
		t.Fatal(err)
	}
	if a.showID != "" || !tester.HasText("检查全部更新") {
		t.Fatal("the sidebar must return to the subscriptions list")
	}
}

func TestSubscriptionPageFiltersByMonthAndSearch(t *testing.T) {
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	show := library.Show{ID: "show", FeedURL: "https://example.com/feed", Title: "Daily Show"}
	items := []library.ShowItem{
		{GUID: "new", Title: "Fresh news", AudioURL: "https://example.com/1.mp3", Published: day(now.Year(), time.June, 15).Unix()},
		{GUID: "old", Title: "Winter talk", AudioURL: "https://example.com/2.mp3", Published: day(now.Year(), time.January, 15).Unix()},
	}
	if _, err = s.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: -1, page: pageShows, prefs: defaultPreferences, bookmarks: map[string]bool{}}
	a.reloadShows()
	a.openShow("show")
	a.showFilter.calendar = true
	tt := newTester(a, 1340, 900)
	if !tt.HasText("Fresh news") || !tt.HasText("Winter talk") || !tt.HasText("2 期") {
		t.Fatal("the page must list every episode and count them in the calendar")
	}
	if err = tt.Click("1月 1 期"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("Fresh news") || !tt.HasText("Winter talk") {
		t.Fatal("picking a month must list only its episodes")
	}
	if err = tt.Click("1月 1 期"); err != nil || !tt.HasText("Fresh news") {
		t.Fatalf("picking the month again must clear it: %v", err)
	}
	if err = tt.Click("已看"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("Fresh news") || !tt.HasText("没有符合条件的单集") {
		t.Fatal("nothing was studied to the end, so nothing is watched")
	}
}

// A podcast's episodes are cards of their own, with room between them and
// rounded corners, not lines of one flat list on the canvas.
func TestEpisodeListRowsAreCardsWithRoomBetweenThem(t *testing.T) {
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now()
	show := library.Show{ID: "show", FeedURL: "https://example.com/feed", Title: "Daily Show"}
	items := []library.ShowItem{
		{GUID: "new", Title: "Fresh news", AudioURL: "https://example.com/1.mp3", Published: day(now.Year(), time.June, 15).Unix()},
		{GUID: "old", Title: "Winter talk", AudioURL: "https://example.com/2.mp3", Published: day(now.Year(), time.January, 15).Unix()},
	}
	if _, err = s.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: -1, page: pageShows, prefs: defaultPreferences, bookmarks: map[string]bool{}}
	a.reloadShows()
	a.openShow("show")
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		tt.Frame()
		first, okFirst := tt.AccessByRole(ui.RoleButton, "Fresh news")
		second, okSecond := tt.AccessByRole(ui.RoleButton, "Winter talk")
		if !okFirst || !okSecond {
			t.Fatalf("%v: episode cards are missing: %v", size, tt.Texts())
		}
		one, two := first.Bounds, second.Bounds
		if vibrantOn && (one.W < float32(size[0])*.88 || !tt.HasText("返回订阅")) {
			t.Fatalf("podcast list should span the page below its back action: %+v", one)
		}
		if gap := two.Y - (one.Y + one.H); gap < space3-2 {
			t.Fatalf("%v: episode cards touch: gap %.0f between %.0f and %.0f", size, gap, one.Y+one.H, two.Y)
		}
		if one.H < episodeArtwork+2*space4-4 {
			t.Fatalf("%v: episode card is %.0f tall, too flat for its artwork and padding", size, one.H)
		}
		img := tt.Image()
		cx := int(one.X + one.W/2)
		if near(img.At(int(one.X)+2, int(one.Y)+2), surface, 3) {
			t.Fatalf("%v: the card's top-left corner is square", size)
		}
		if !near(img.At(cx, int(one.Y)+3), surface, 3) {
			t.Fatalf("%v: the card has no surface at its top edge", size)
		}
		if near(img.At(cx, int(one.Y+one.H+space3/2)), surface, 3) {
			t.Fatalf("%v: the room between the cards is filled with the card's surface", size)
		}
		saveScreenshot(t, tt, "episode-cards", size)
	}
}

// A grid card's picture runs parallel to the card: with space2 of padding
// inside a radiusCard card, its corner is radiusControl, so a pixel just
// inside the picture's top edge near its corner is already the picture,
// where a radiusCard corner would still be showing the card.
func TestEpisodeGridThumbsUseConcentricCorners(t *testing.T) {
	s, err := library.Open(filepath.Join(t.TempDir(), "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	show := library.Show{ID: "yt", FeedURL: "https://www.youtube.com/feeds/videos.xml?channel_id=x", Title: "Clips"}
	items := []library.ShowItem{
		{GUID: "1", Title: "First clip", AudioURL: "https://example.com/1.mp4"},
		{GUID: "2", Title: "Second clip", AudioURL: "https://example.com/2.mp4"},
		{GUID: "3", Title: "Third clip", AudioURL: "https://example.com/3.mp4"},
	}
	if _, err = s.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	a := &app{store: s, current: -1, page: pageShows, prefs: defaultPreferences, bookmarks: map[string]bool{}}
	a.reloadShows()
	a.openShow("yt")
	tt := newTester(a, 1340, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	card, ok := tt.AccessByRole(ui.RoleButton, "First clip")
	if !ok {
		t.Fatalf("grid card is missing: %v", tt.Texts())
	}
	img := tt.Image()
	cardPad, innerRad := space2, radiusControl
	if vibrantOn {
		// softCard adds a 1px border in vibrant light mode.
		cardPad, innerRad = 12+1, 8
	}
	thumbX, thumbY := int(card.Bounds.X+cardPad), int(card.Bounds.Y+cardPad)
	if near(img.At(thumbX+1, thumbY+1), well, 3) {
		t.Fatal("the picture's corner fills its frame's corner: not rounded")
	}
	if !near(img.At(thumbX+int(innerRad), thumbY+1), well, 3) {
		t.Fatal("the picture's corner does not run concentric with the card corner")
	}
	saveScreenshot(t, tt, "episode-grid-cards", [2]int{1340, 900})
}

func TestEpisodesFillRowsOfThree(t *testing.T) {
	a := &app{}
	var items []library.ShowItem
	for i := range 7 {
		items = append(items, library.ShowItem{GUID: fmt.Sprint(i), Title: "ep"})
	}
	var sizes []int
	for _, r := range a.showRows(items, showFilter{}, 3, false) {
		if r.kind == rowEpisodes {
			sizes = append(sizes, len(r.items))
		}
	}
	if fmt.Sprint(sizes) != "[3 3 1]" {
		t.Fatalf("row sizes = %v", sizes)
	}
}

func TestViewsText(t *testing.T) {
	for n, want := range map[int64]string{0: "", 532: "532次观看", 12000: "1.2万次观看", 50138: "5万次观看", 250000000: "2.5亿次观看"} {
		if got := viewsText(n); got != want {
			t.Errorf("viewsText(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestOlderVideosAreOfferedOnlyWhereTheSourceHasThem(t *testing.T) {
	a := &app{resolver: source.Resolver{YouTubeSite: "https://www.youtube.com"}}
	channel := library.Show{FeedURL: "https://www.youtube.com/feeds/videos.xml?playlist_id=UULF0y5KsJPqgkH-yeuJBJQOKg"}
	if !a.canLoadMore(channel) {
		t.Fatal("a YouTube channel lists only its latest videos; older ones can be loaded")
	}
	channel.Complete = true
	if a.canLoadMore(channel) {
		t.Fatal("nothing is offered once the playlist is read to its end")
	}
	if a.canLoadMore(library.Show{FeedURL: "https://example.com/feed.xml"}) {
		t.Fatal("a podcast feed already lists every episode")
	}
	rows := a.showRows(nil, showFilter{}, 3, true)
	if rows[len(rows)-1].kind != rowMore {
		t.Fatalf("the list must end with the load button: %+v", rows)
	}
}

func TestEachSourceGetsItsOwnLayout(t *testing.T) {
	youtube := library.Show{FeedURL: "https://www.youtube.com/feeds/videos.xml?channel_id=x"}
	podcast := library.Show{FeedURL: "https://example.com/feed.xml"}
	if columnsOf(youtube) != 3 || columnsOf(podcast) != 1 {
		t.Fatalf("columns: youtube %d, podcast %d", columnsOf(youtube), columnsOf(podcast))
	}
	a := &app{}
	items := []library.ShowItem{{GUID: "1", Title: "a"}, {GUID: "2", Title: "b"}}
	var lines int
	for _, r := range a.showRows(items, showFilter{}, columnsOf(podcast), false) {
		if r.kind == rowEpisodes {
			lines++
		}
	}
	if lines != 2 {
		t.Fatalf("a podcast lists one episode per line, got %d lines", lines)
	}
}
