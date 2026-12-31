package desktop

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func podcastDetailFixture(t *testing.T) (*app, library.Show, []library.ShowItem) {
	t.Helper()
	a := docsApp(t)
	s, err := library.Open(filepath.Join(t.TempDir(), "detail.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	a.store = s
	ep := a.items[0].Episode
	ep.Source = "BBC Learning English - Feature: Real Easy English"
	if err := s.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a.items[0].Episode = ep
	a.items[0].Session = study.Session{Mode: study.Watch, Rate: 1, SegmentID: ep.Segments[0].ID}
	show := library.Show{
		ID:      "bbc-easy",
		FeedURL: "https://example.com/bbc.xml",
		Title:   "BBC Learning English - Feature: Real Easy English",
		About:   "CEFR A2 从慢速日常对话中辨认时间和地点",
	}
	now := time.Now()
	items := []library.ShowItem{
		{GUID: "ep1", Title: "Talking about family gatherings", Description: "Neil and Beth talk about meeting up with family.", AudioURL: "https://example.com/1.mp4", Published: now.AddDate(0, 0, -6).Unix()},
		{GUID: "ep2", Title: "Talking about Christmas", Description: "Neil and Georgie talk about Christmas traditions.", AudioURL: "https://example.com/2.mp4", Published: now.AddDate(0, 0, -13).Unix()},
		{GUID: "ep3", Title: "Talking about organising", Description: "Becca and Georgie talk about tidying up.", AudioURL: "https://example.com/3.mp4", Published: now.AddDate(0, 0, -20).Unix()},
	}
	if _, err := s.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkImported(show.ID, "ep1", ep.ID); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.openShow(show.ID)
	a.thumbs.fetch = nil
	return a, show, items
}

func TestVibrantShowDetailControls(t *testing.T) {
	a, show, items := podcastDetailFixture(t)
	tt := newTester(a, 1340, 900)
	settle(tt)
	// Advance past staggered list entrance animations so cards render fully.
	for range 10 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	saveScreenshot(t, tt, "vibrant-detail-light", [2]int{1340, 900})

	// Check all 5 circled controls are present and properly sized.
	back, ok := tt.AccessByRole(ui.RoleButton, "返回订阅")
	if !ok || back.Bounds.W != backButtonWidth || back.Bounds.H != heightLarge {
		t.Fatalf("unexpected back button: ok=%v bounds=%+v", ok, back.Bounds)
	}
	cal, ok := tt.AccessByRole(ui.RoleButton, "按月份查看")
	if !ok || cal.Bounds.W != heightLarge || cal.Bounds.H != heightLarge {
		t.Fatalf("unexpected calendar button: ok=%v bounds=%+v", ok, cal.Bounds)
	}
	dl, ok := tt.AccessByRole(ui.RoleButton, "下载《"+items[2].Title+"》")
	if !ok || dl.Bounds.W != heightControl || dl.Bounds.H != heightControl {
		t.Fatalf("unexpected download button: ok=%v bounds=%+v", ok, dl.Bounds)
	}
	playlist, ok := tt.AccessByRole(ui.RoleButton, "播放列表")
	if !ok || playlist.Bounds.H != heightLarge {
		t.Fatalf("unexpected playlist button: ok=%v bounds=%+v", ok, playlist.Bounds)
	}

	// Hover downloaded episode card to verify hover transition keeps bounds stable.
	card, ok := tt.AccessByRole(ui.RoleButton, items[0].Title)
	if !ok {
		t.Fatal("missing downloaded episode card")
	}
	beforeCard := card.Bounds
	tt.Move(card.Bounds.X+card.Bounds.W/2, card.Bounds.Y+card.Bounds.H/2)
	settle(tt)
	saveScreenshot(t, tt, "vibrant-detail-hover", [2]int{1340, 900})
	afterCard, ok := tt.AccessByRole(ui.RoleButton, items[0].Title)
	if !ok || afterCard.Bounds != beforeCard {
		t.Fatalf("hover changed episode card bounds: %+v -> %+v", beforeCard, afterCard.Bounds)
	}

	// Toggle calendar active and open playlist to inspect active primary pills.
	studyClick(t, tt, "按月份查看")
	if !a.showFilter.calendar {
		t.Fatal("calendar toggle did not open month calendar")
	}
	studyClick(t, tt, "播放列表")
	if !a.playlistOpen {
		t.Fatal("playlist toggle did not open playlist")
	}
	settle(tt)
	saveScreenshot(t, tt, "vibrant-detail-active", [2]int{1340, 900})

	// Check dark appearance.
	tt.SetDark(true)
	a.showFilter.calendar = false
	a.playlistOpen = false
	tt.Frame()
	settle(tt)
	saveScreenshot(t, tt, "vibrant-detail-dark", [2]int{1340, 900})

	// Check downloading ring and failed retry controls in both light and dark.
	tt.SetDark(false)
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	running := &importJob{show: show, item: items[1], running: true, known: true, fraction: .65, cancel: cancel, status: "正在下载"}
	a.jobs = []*importJob{running}
	a.keepFailure(taskFailure{key: downloadKey(show.ID, items[2].GUID), title: items[2].Title, source: show.Title, message: "网络超时"})
	tt.Frame()
	settle(tt)
	if _, ok := tt.AccessByRole(ui.RoleButton, "正在下载 65%，取消下载《"+items[1].Title+"》"); !ok {
		t.Fatal("missing running download button")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "重试下载《"+items[2].Title+"》"); !ok {
		t.Fatal("missing retry download button")
	}
	saveScreenshot(t, tt, "vibrant-detail-download-states", [2]int{1340, 900})
}

func TestVibrantVideoGridDownloadControl(t *testing.T) {
	a, show, _ := podcastDetailFixture(t)
	show.FeedURL = "https://www.youtube.com/feeds/videos.xml?channel_id=UCtest123"
	videoItems := []library.ShowItem{
		{GUID: "v1", Title: "Video lesson one", AudioURL: "https://www.youtube.com/watch?v=aaaaaaaaaaa", Views: 50000, Published: time.Now().AddDate(0, 0, -2).Unix()},
		{GUID: "v2", Title: "Video lesson two", AudioURL: "https://www.youtube.com/watch?v=bbbbbbbbbbb", Views: 120000, Published: time.Now().AddDate(0, 0, -5).Unix()},
	}
	if _, err := a.store.SaveShow(show, videoItems); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.openShow(show.ID)
	tt := newTester(a, 1340, 900)
	settle(tt)
	for range 10 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "下载《Video lesson one》"); !ok {
		t.Fatal("missing video card download button")
	}
	saveScreenshot(t, tt, "vibrant-video-grid", [2]int{1340, 900})
}

func TestVibrantMonthCalendarSpacingAndStates(t *testing.T) {
	a, show, _ := podcastDetailFixture(t)
	now := time.Now()
	year := now.Year()
	var items []library.ShowItem
	for m := 1; m <= 12; m++ {
		count := 2 + (m*3)%5
		for k := range count {
			day := min(k+1, 20)
			items = append(items, library.ShowItem{
				GUID:        "m-" + time.Date(year, time.Month(m), day, 12, 0, 0, 0, time.Local).Format("20060102"),
				Title:       "An FT podcast pick: Episode " + time.Month(m).String(),
				Description: "While the briefing takes a break this week, we present an episode covering markets, policy and global business.",
				AudioURL:    "https://example.com/ft.mp3",
				Published:   time.Date(year, time.Month(m), day, 12, 0, 0, 0, time.Local).Unix(),
			})
		}
	}
	if _, err := a.store.SaveShow(show, items); err != nil {
		t.Fatal(err)
	}
	a.reloadShows()
	a.openShow(show.ID)
	a.showFilter.calendar = true
	tt := newTester(a, 1340, 900)
	settle(tt)
	for range 10 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}

	// Verify clear breathing room between the calendar card and the first episode card.
	jan, ok := tt.AccessByRole(ui.RoleButton, "1月 5 期")
	if !ok {
		t.Fatal("missing populated January cell")
	}
	firstEp, ok := tt.AccessByRole(ui.RoleButton, a.showItems[0].Title)
	if !ok {
		t.Fatal("missing first episode card")
	}
	// Card bottom padding (space4) + outer bottom gap (space4) = 32 px.
	if gap := firstEp.Bounds.Y - bottom(jan.Bounds); gap < space4+space4-1 {
		t.Fatalf("calendar card is too close to the first episode: gap=%.1f (jan=%+v ep=%+v)", gap, jan.Bounds, firstEp.Bounds)
	}
	saveScreenshot(t, tt, "vibrant-calendar-light", [2]int{1340, 900})

	// Select October and capture hover/selected state + dark mode.
	studyClick(t, tt, "10月 2 期")
	if a.showFilter.month != 10 {
		t.Fatalf("expected month 10 selected, got %d", a.showFilter.month)
	}
	settle(tt)
	saveScreenshot(t, tt, "vibrant-calendar-selected", [2]int{1340, 900})

	tt.SetDark(true)
	tt.Frame()
	settle(tt)
	saveScreenshot(t, tt, "vibrant-calendar-dark", [2]int{1340, 900})
}
