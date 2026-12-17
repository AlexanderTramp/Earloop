package desktop

import (
	"fmt"
	"math"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// laneSizes are the windows the playback page is checked at: the two sizes of
// the acceptance (the second the smallest the window may be) and a short one,
// where the screen of a laptop leaves the window less than its minimum.
var laneSizes = [][2]int{{1340, 900}, {1120, 760}, {940, 656}}

// laneRows are the rows of the practice lane as the tester draws them. A row is
// the union of the controls that stand on one line.
type laneRows struct {
	back, modes ui.Rect
	// stage is the record (or the picture, when the page has one); it is empty
	// where the page draws the picture without an accessible node.
	stage          ui.Rect
	seek, toolbar  ui.Rect
	task           ui.Rect
	loop, rightEnd ui.Rect
}

func union(rects ...ui.Rect) ui.Rect {
	var u ui.Rect
	for _, r := range rects {
		if r.W == 0 && r.H == 0 {
			continue
		}
		if u.W == 0 && u.H == 0 {
			u = r
			continue
		}
		x0, y0 := min(u.X, r.X), min(u.Y, r.Y)
		x1, y1 := max(u.X+u.W, r.X+r.W), max(u.Y+u.H, r.Y+r.H)
		u = ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	}
	return u
}

func bottom(r ui.Rect) float32 { return r.Y + r.H }
func right(r ui.Rect) float32  { return r.X + r.W }

// readLane finds the rows of the practice lane on the page the tester draws.
func readLane(t *testing.T, tt *ui.Tester, size [2]int) laneRows {
	t.Helper()
	find := func(names ...string) ui.Rect {
		var rects []ui.Rect
		for _, name := range names {
			if r, ok := tt.Find(name); ok {
				rects = append(rects, r)
			}
		}
		return union(rects...)
	}
	rows := laneRows{
		back:  find("返回"),
		modes: find("观看聆听", "口语跟读", "听写练习"),
		stage: find("点击音频播放", "点击音频暂停"),
	}
	rows.seek = find("上一句", "播放", "暂停", "播放位置", "单句循环")
	rows.loop = find("单句循环")
	rows.toolbar = find("AB 循环", "重听本句", "1×", "双语")
	rows.rightEnd = find("双语")
	for _, node := range tt.AccessAll() {
		if node.Role == ui.RoleScroll && node.Bounds.W > 300 && node.Bounds.Y > bottom(rows.toolbar) {
			rows.task = node.Bounds
		}
	}
	if rows.back.W == 0 || rows.modes.W == 0 || rows.seek.W == 0 || rows.toolbar.W == 0 || rows.task.W == 0 {
		t.Fatalf("%v: the page lacks a row: %+v", size, rows)
	}
	return rows
}

// checkLane holds the layout of the playback page to what the design says: the
// rows follow one another, none touches the next, all stay inside the window,
// and they share the lane's edges.
func checkLane(t *testing.T, name string, size [2]int, rows laneRows) {
	t.Helper()
	window := float32(size[1])
	order := []struct {
		name string
		r    ui.Rect
	}{{"title band", union(rows.back, rows.modes)}, {"stage", rows.stage}, {"seek row", rows.seek}, {"toolbar", rows.toolbar}, {"task", rows.task}}
	beside := rows.stage.W > 0 && rows.seek.X >= right(rows.stage)+space2
	if beside {
		if rows.seek.Y >= bottom(rows.stage) || math.Abs(float64(rows.stage.X-rows.toolbar.X)) > 6 {
			t.Fatalf("%s: misaligned player %+v", name, rows)
		}
		order[1].r = union(rows.stage, rows.seek)
		order[2].r = ui.Rect{}
	}
	prev := "window top"
	edge := float32(0)
	for _, row := range order {
		if row.r.W == 0 {
			continue
		}
		if row.r.Y < edge-0.5 {
			t.Fatalf("%s %v: the %s (top %.0f) overlaps the %s above it (bottom %.0f)", name, size, row.name, row.r.Y, prev, edge)
		}
		prev, edge = row.name, bottom(row.r)
	}
	if bottom(rows.task) > window+0.5 || bottom(rows.toolbar) > window || bottom(rows.seek) > window {
		t.Fatalf("%s %v: a row leaves the window: toolbar %.0f, task %.0f of %v", name, size, bottom(rows.toolbar), bottom(rows.task), window)
	}
	// A row never touches the one under it: the seek row and the toolbar are
	// parted by the bar's own gap.
	if gap := rows.toolbar.Y - bottom(rows.seek); gap < space1 {
		t.Fatalf("%s %v: the toolbar sits %.1f under the seek row", name, size, gap)
	}
	if rows.stage.W > 0 {
		if gap := rows.seek.Y - bottom(rows.stage); !beside && gap < space2 {
			t.Fatalf("%s %v: the record sits %.1f above the seek row (stage %+v, seek %+v)", name, size, gap, rows.stage, rows.seek)
		}
		if gap := rows.stage.Y - bottom(rows.modes); gap < 0 {
			t.Fatalf("%s %v: the record starts %.1f inside the title band", name, size, -gap)
		}
	}
	// The mode switch, the loop button and the last menu end on one edge.
	for _, other := range []struct {
		name string
		x    float32
	}{{"loop button", right(rows.loop)}, {"toolbar", right(rows.rightEnd)}} {
		if math.Abs(float64(right(rows.modes)-other.x)) > 14 {
			t.Fatalf("%s %v: the mode switch ends at %.0f, the %s at %.0f", name, size, right(rows.modes), other.name, other.x)
		}
	}
	// The seek row and the toolbar start on one edge: the lane's.
	if !beside && math.Abs(float64(rows.seek.X-rows.toolbar.X)) > 6 {
		t.Fatalf("%s %v: the seek row starts at %.0f, the toolbar at %.0f", name, size, rows.seek.X, rows.toolbar.X)
	}
	// The task has the room its shortest form needs.
	if rows.task.H < 120 {
		t.Fatalf("%s %v: the task area is %.0f high", name, size, rows.task.H)
	}
}

// audioLaneVariants are the states of an audio episode on the page that make
// its controls taller or wider: a status line under the record, and the
// verdict and the unfinished transcript, which put two more buttons on the
// toolbar.
var audioLaneVariants = map[string]func(a *app){
	"plain": func(a *app) {},
	"status": func(a *app) {
		a.pictures.status = map[string]string{a.item().Episode.ID: "正在下载视频 12.0%"}
	},
	"transcribing": func(a *app) {
		a.setVerdict(a.item().Episode, study.Fitting)
		a.rec.running, a.rec.episode = true, a.item().Episode.ID
	},
	"error": func(a *app) {
		a.player.Close()
		a.player = nil
		a.converting = a.item().Episode.ID
	},
}

func laneApp(t *testing.T, mode study.Mode, variant func(a *app)) *app {
	t.Helper()
	a := partialApp(t)
	variant(a)
	a.setMode(mode)
	a.showStudy()
	return a
}

func settle(tt *ui.Tester) {
	for range 4 {
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
	}
	tt.Frame()
}

// The rows of the playback page of an audio episode (the record, the seek row,
// the toolbar and the task) follow one another without touching, stay inside
// the window and share the lane's edges, whatever the window height and
// whatever the states that make the controls taller.
func TestAudioPlaybackRowsStayApartAtEverySize(t *testing.T) {
	for variant, set := range audioLaneVariants {
		for _, mode := range []study.Mode{study.Watch, study.Shadow, study.Dictation} {
			for _, size := range laneSizes {
				for _, dark := range []bool{false, true} {
					name := fmt.Sprintf("%s/%s/dark=%t", variant, mode, dark)
					a := laneApp(t, mode, set)
					tt := newTester(a, size[0], size[1])
					tt.SetTitleBar(macBar)
					tt.SetDark(dark)
					settle(tt)
					rows := readLane(t, tt, size)
					checkLane(t, name, size, rows)
					if variant == "plain" {
						saveScreenshot(t, tt, fmt.Sprintf("lane-audio-%s-dark%t", mode, dark), size)
					}
				}
			}
		}
	}
}

// A picture's page keeps the same order: the picture, the seek row, the
// toolbar and the task, inside the window at every size.
func TestPicturePlaybackRowsStayApartAtEverySize(t *testing.T) {
	for _, mode := range []study.Mode{study.Watch, study.Shadow, study.Dictation} {
		for _, size := range laneSizes {
			for _, dark := range []bool{false, true} {
				a := designApp(t, mode)
				tt := newTester(a, size[0], size[1])
				tt.SetTitleBar(macBar)
				tt.SetDark(dark)
				settle(tt)
				rows := readLane(t, tt, size)
				checkLane(t, fmt.Sprintf("picture/%s/dark=%t", mode, dark), size, rows)
				// The picture lies between the title band and the seek row.
				if rows.seek.Y-bottom(rows.modes) < 60 {
					t.Fatalf("%s %v: no room is left for the picture: band bottom %.0f, seek row %.0f", mode, size, bottom(rows.modes), rows.seek.Y)
				}
				saveScreenshot(t, tt, fmt.Sprintf("lane-picture-%s-dark%t", mode, dark), size)
			}
		}
	}
}

// A short window shrinks the record before it takes room from anything else:
// the diameter follows the height the stage may take, never goes under its
// floor, and the full size stays for a window that has the room.
func TestRecordShrinksBeforeTheControlsDo(t *testing.T) {
	if got := vinylDiameter(900); got != vinylSize {
		t.Fatalf("a tall window keeps the full record: %v", got)
	}
	if got := vinylDiameter(760); got != vinylSize {
		t.Fatalf("the smallest window keeps the full record: %v", got)
	}
	previous := vinylDiameter(900)
	for height := float32(900); height >= 300; height -= 20 {
		got := vinylDiameter(height)
		if got > previous || got < vinylMinSize || got > vinylSize {
			t.Fatalf("at %v the record is %v after %v", height, got, previous)
		}
		previous = got
	}
	if vinylDiameter(560) >= vinylSize {
		t.Fatal("a window under the smallest one shrinks the record")
	}
	// The shrunk record is still a whole record: a window of 940×560 keeps the
	// rows apart and the task whole, with the record smaller than at 656.
	a := laneApp(t, study.Watch, audioLaneVariants["status"])
	tt := newTester(a, 940, 560)
	settle(tt)
	rows := readLane(t, tt, [2]int{940, 560})
	checkLane(t, "short", [2]int{940, 560}, rows)
	if rows.stage.H >= vinylHeight {
		t.Fatalf("the record did not shrink in a short window: %+v", rows.stage)
	}
	// The record is still drawn whole inside its box.
	w, h := vinylBox(vinylDiameter(560))
	if math.Abs(float64(rows.stage.W-w)) > 1 || math.Abs(float64(rows.stage.H-h)) > 1 {
		t.Fatalf("the record's box is %+v, want %.0f×%.0f", rows.stage, w, h)
	}
}

// The English sentence of the watching and speaking pages follows the controls:
// whatever the window, it sits in the middle of at most studyTaskStageMax of the
// room under them, so the blank above it never grows with the window.
func TestCaptionFollowsTheControlsAtEverySize(t *testing.T) {
	for _, mode := range []study.Mode{study.Watch, study.Shadow} {
		for _, size := range laneSizes {
			a := laneApp(t, mode, audioLaneVariants["plain"])
			tt := newTester(a, size[0], size[1])
			tt.SetTitleBar(macBar)
			settle(tt)
			rows := readLane(t, tt, size)
			caption, ok := tt.Find("We can practise one short passage.")
			if !ok {
				t.Fatalf("%s %v: the sentence is missing: %v", mode, size, tt.Texts())
			}
			above := caption.Y - bottom(rows.toolbar)
			if above < 0 || above > studyTaskStageMax/2 {
				t.Fatalf("%s %v: the sentence is %.0f under the controls, more than half of %.0f", mode, size, above, studyTaskStageMax)
			}
		}
	}
}

// The preparing page stands in the lane of the page it becomes: its title band
// is at the same height and its cover, title and status share the band's left
// and right edges, in one column from the top, inside the window.
func TestOpeningPageSharesTheLaneOfThePlaybackPage(t *testing.T) {
	for _, size := range laneSizes {
		for _, dark := range []bool{false, true} {
			a, show, item := episodeApp(t)
			a.jobs = []*importJob{{show: show, item: item, running: true, status: "正在下载音频 3.0 / 9.0 MB", fraction: .33, known: true, cancel: func() {}, open: true}}
			a.opening = &opening{show: show, item: item, page: pageStudy}
			a.page = pageStudy
			tt := newTester(a, size[0], size[1])
			tt.SetTitleBar(macBar)
			tt.SetDark(dark)
			settle(tt)
			saveScreenshot(t, tt, fmt.Sprintf("lane-opening-dark%t", dark), size)

			back, _ := tt.Find("返回")
			cover, coverOK := tt.Find("素材封面")
			status, statusOK := tt.Find("正在下载音频 3.0 / 9.0 MB")
			cancel, cancelOK := tt.Find("取消")
			if !coverOK || !statusOK || !cancelOK || back.W == 0 {
				t.Fatalf("%v: the opening page lacks a part: %v", size, tt.Texts())
			}
			// The same band height as the playback page, from the same top.
			study := laneApp(t, study.Watch, audioLaneVariants["plain"])
			st := newTester(study, size[0], size[1])
			st.SetTitleBar(macBar)
			settle(st)
			studyBack, _ := st.Find("返回")
			if math.Abs(float64(back.Y-studyBack.Y)) > 0.5 || back.H != studyBack.H {
				t.Fatalf("%v: the band is at %.0f, the playback page's at %.0f", size, back.Y, studyBack.Y)
			}
			// The back button is the lane's left edge, which the cover shares.
			if math.Abs(float64(cover.X-back.X)) > 6 {
				t.Fatalf("%v: the band starts at %.0f, the cover at %.0f", size, back.X, cover.X)
			}
			// One column below the band, close to it, in the top part of the page.
			if gap := cover.Y - (back.Y + back.H); gap < 0 || gap > 3*space4 {
				t.Fatalf("%v: the cover is %.0f under the band", size, gap)
			}
			// The status and the cancel button are one row under the cover, on
			// the lane's two edges.
			if !(cover.Y < status.Y && math.Abs(float64(centreY(status)-centreY(cancel))) < 8) {
				t.Fatalf("%v: the status and the cancel button are not one row under the cover: %+v %+v %+v", size, cover, status, cancel)
			}
			if gap := status.Y - bottom(cover); gap < 0 || gap > 2*space5 {
				t.Fatalf("%v: the status is %.0f under the cover", size, gap)
			}
			if math.Abs(float64(status.X-cover.X)) > 2 || math.Abs(float64(right(cancel)-right(cover))) > 2 {
				t.Fatalf("%v: the row does not share the cover's edges: status %+v, cancel %+v, cover %+v", size, status, cancel, cover)
			}
			if bottom(cancel) > float32(size[1]) {
				t.Fatalf("%v: the cancel button leaves the window", size)
			}
		}
	}
}

func centreY(r ui.Rect) float32 { return r.Y + r.H/2 }

// A notice floats at the window's margin and clears the sentence the learner is
// on, the seek row and the toolbar, at every size.
func TestNoticeClearsTheSentenceListAndTheToolbar(t *testing.T) {
	const notice = "素材已添加：《Synthetic》。"
	for _, size := range laneSizes {
		a := laneApp(t, study.Watch, audioLaneVariants["plain"])
		a.notice = notice
		tt := newTester(a, size[0], size[1])
		tt.SetTitleBar(macBar)
		tt.Frame()
		text, ok := tt.Find(notice)
		dismiss, dismissOK := tt.Find("知道了")
		if !ok || !dismissOK {
			t.Fatalf("%v: the notice is not shown: %v", size, tt.Texts())
		}
		card := union(text, dismiss)
		saveScreenshot(t, tt, "lane-notice", size)
		rows := readLane(t, tt, size)
		current, ok := tt.Find("定位句子 " + a.item().Session.SegmentID)
		if !ok {
			t.Fatalf("%v: the current sentence is missing", size)
		}
		for name, r := range map[string]ui.Rect{"the current sentence": current, "the toolbar": rows.toolbar, "the seek row": rows.seek} {
			if card.X < right(r) && right(card) > r.X && card.Y < bottom(r) && bottom(card) > r.Y {
				t.Fatalf("%v: the notice %+v covers %s %+v", size, card, name, r)
			}
		}
		// The margin of the window: the card's close button sits space4 and its
		// own padding from the right edge, and the card keeps off the bottom
		// by at least the same margin.
		if want := float32(size[0]) - space4 - space2; math.Abs(float64(right(dismiss)-want)) > 4 {
			t.Fatalf("%v: the notice ends at %.0f, want about %.0f", size, right(dismiss), want)
		}
		if bottom(card) > float32(size[1])-space4 {
			t.Fatalf("%v: the notice reaches %.0f of %d", size, bottom(card), size[1])
		}
	}
}

// The round menu stays in the top band. The study and opening pages
// align their titles on the next row.
func TestStudyTitleBandHasRoomAboveIt(t *testing.T) {
	for _, size := range laneSizes {
		a := laneApp(t, study.Watch, audioLaneVariants["plain"])
		tt := newTester(a, size[0], size[1])
		tt.SetTitleBar(macBar)
		settle(tt)
		back, ok := tt.Find("返回")
		modes, modesOK := tt.Find("学习方式")
		round, roundOK := tt.Find("本轮练习")
		if !ok || !modesOK || !roundOK {
			t.Fatalf("%v: the band is incomplete: %v", size, tt.Texts())
		}
		centre := func(r ui.Rect) float32 { return r.Y + r.H/2 }
		want := topBarHeight + space2 + topBarHeight/2
		assertNear(t, "round menu", centre(round), topBarHeight/2)
		for name, r := range map[string]ui.Rect{"back button": back, "mode switch": modes} {
			if math.Abs(float64(centre(r)-want)) > 2 {
				t.Fatalf("%v: the %s is centred at %.1f, want %.1f", size, name, centre(r), want)
			}
		}
		if modes.Y < studyTopInset {
			t.Fatalf("%v: the mode switch starts at %.1f, inside the top room", size, modes.Y)
		}

		a, show, item := episodeApp(t)
		a.opening = &opening{show: show, item: item, page: pageStudy}
		a.page = pageStudy
		ot := newTester(a, size[0], size[1])
		ot.SetTitleBar(macBar)
		settle(ot)
		openBack, openOK := ot.Find("返回")
		if !openOK || back.W != backButtonWidth || back.H != heightLarge || openBack.W != back.W || openBack.H != back.H {
			t.Fatalf("%v: playback and opening must share the same back button size: %+v / %+v", size, back, openBack)
		}
		if math.Abs(float64(centre(openBack)-want)) > 2 {
			t.Fatalf("%v: the opening page's band is centred at %.1f, want %.1f", size, centre(openBack), want)
		}
	}
}

// The count of the background tasks sits on the corner of its own icon at the
// foot of the rail, not at the top of the window beside the window controls.
func TestTaskCountSitsOnItsRailIcon(t *testing.T) {
	for _, size := range laneSizes {
		a, show, item := episodeApp(t)
		a.jobs = []*importJob{{show: show, item: item, running: true, status: "正在下载音频", cancel: func() {}, open: true}}
		a.opening = &opening{show: show, item: item, page: pageStudy}
		a.page = pageStudy
		tt := newTester(a, size[0], size[1])
		tt.SetTitleBar(macBar)
		settle(tt)
		entry, ok := tt.Find("后台任务，1 项")
		if !ok {
			t.Fatalf("%v: the task entry is missing: %v", size, tt.Texts())
		}
		// The count is a pill in the accent that the button draws over its own
		// corner, so it is found by its colour.
		img := tt.Image()
		accentPixels := func(r ui.Rect) int {
			n := 0
			for y := int(r.Y); y < int(bottom(r)); y++ {
				for x := int(r.X); x < int(right(r)); x++ {
					if near(img.At(x, y), accent, 12) {
						n++
					}
				}
			}
			return n
		}
		aroundIcon := ui.Rect{X: entry.X - space2, Y: entry.Y - space2, W: entry.W + 2*space2, H: entry.H + 2*space2}
		if n := accentPixels(aroundIcon); n < 30 {
			t.Fatalf("%v: no count on the task icon (%d accent pixels)", size, n)
		}
		if n := accentPixels(ui.Rect{X: 0, Y: 0, W: 90, H: topBarHeight}); n != 0 {
			t.Fatalf("%v: %d accent pixels beside the window controls", size, n)
		}
		saveScreenshot(t, tt, "lane-task-count", size)
	}
}
