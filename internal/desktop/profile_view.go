package desktop

import (
	"fmt"
	"time"

	"earloop/internal/progress"
	"github.com/egoist/mygo/ui"
)

// profileState is what the page of stars keeps between frames.
type profileState struct {
	// month is the first day of the month the calendar shows; the zero time
	// means the current month.
	month time.Time
	// shared is the file the last share picture was written to.
	shared string
}

const (
	cellSize     float32 = 56
	cellGap      float32 = 6
	weekdayCount         = 7
)

var weekdayNames = []string{"一", "二", "三", "四", "五", "六", "日"}

// Fills of a calendar day, by how many stars it earned.
var (
	dayFew  = ui.Hex("#FFF1C2")
	daySome = ui.Hex("#FFDD7A")
	dayMany = starGold
)

// dayFill is the fill of a calendar day that earned n stars.
func dayFill(n int) ui.Color {
	if rainbowOn && n > 0 {
		return rainbowPastels[min(n, len(rainbowPastels))-1]
	}
	switch {
	case n <= 0:
		return well
	case n <= 2:
		return dayFew
	case n <= 5:
		return daySome
	}
	return dayMany
}

// firstOfMonth is the first day of the month t is in.
func firstOfMonth(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
}

// shownMonth is the month the calendar shows.
func (a *app) shownMonth() time.Time {
	if a.profile.month.IsZero() {
		return firstOfMonth(time.Now())
	}
	return a.profile.month
}

// monthWeeks lays a month out in weeks that start on Monday; a day outside the
// month is the zero time.
func monthWeeks(month time.Time) [][]time.Time {
	first := firstOfMonth(month)
	offset := (int(first.Weekday()) + 6) % weekdayCount
	days := first.AddDate(0, 1, -1).Day()
	var weeks [][]time.Time
	week := make([]time.Time, 0, weekdayCount)
	for i := 0; i < offset; i++ {
		week = append(week, time.Time{})
	}
	for d := 1; d <= days; d++ {
		week = append(week, first.AddDate(0, 0, d-1))
		if len(week) == weekdayCount {
			weeks, week = append(weeks, week), make([]time.Time, 0, weekdayCount)
		}
	}
	if len(week) > 0 {
		for len(week) < weekdayCount {
			week = append(week, time.Time{})
		}
		weeks = append(weeks, week)
	}
	return weeks
}

// monthStars is how many stars were earned in a month.
func (a *app) monthStars(month time.Time) int {
	n := 0
	for _, week := range monthWeeks(month) {
		for _, day := range week {
			if !day.IsZero() {
				n += a.stars.byDay[day.Format(dayFormat)]
			}
		}
	}
	return n
}

// profilePage shows the learner's stars: the level written as stars, moons
// and suns, and a calendar of the stars earned each day.
func (a *app) profilePage(c *ui.Context) {
	a.loadStars()
	ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
		pageHeader(c, "学习星星", "看完、跟读、听写，每完成一项点亮一颗星")
		ui.Box(c).Grow(1)
		if a.profile.shared != "" {
			caption(c, "已保存："+a.profile.shared).SingleLine()
		}
		if button(c, "share-progress", "生成分享图", "share", secondaryButton).Clicked() {
			a.shareProgress()
		}
	})
	ui.Scroll(c.Key("profile-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(space4).Padding(0, space3, space5, 0).Children(func() {
			a.rankCard(c)
			a.calendarCard(c)
		})
	})
}

// rankCard is the learner's level and the symbols it is written with.
func (a *app) rankCard(c *ui.Context) {
	total := a.totalStars()
	rank := progress.RankOf(total)
	panel(c).FillWidth().Padding(space5).Gap(space5).Children(func() {
		ui.Row(c).FillWidth().Gap(space5).AlignItems(ui.Center).Children(func() {
			levelBadge(c, total, rank.Loops > 0)
			ui.Column(c).Grow(1).Gap(space2).Children(func() {
				ui.Text(c, fmt.Sprintf("等级 %d", progress.Level(total))).FontSize(fontHeading).Bold()
				ui.Row(c.Key("rank-symbols")).Gap(space1).AlignItems(ui.Center).Children(func() { rankRow(c, total, 28) })
				note(c, a.rankSummary(total))
				if rank.Loops > 0 {
					a.loopBadge(c)
				}
			})
		})
	})
}

// levelBadge is the level in a circle. The Golden Loop rings it in gold.
func levelBadge(c *ui.Context, total int, ringed bool) {
	const size float32 = 96
	ring := line
	width := float32(1)
	if ringed {
		ring, width = loopGold, 4
	}
	ui.Box(c.Key("level-badge")).Size(size, size).Radius(size/2).Background(surface).Border(width, ring).Center().Children(func() {
		ui.Column(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprint(progress.Level(total))).FontSize(fontDisplay).Bold()
			caption(c, "级")
		})
	})
}

// loopBadge is the prize for the greatest level, shown for as long as it is held.
func (a *app) loopBadge(c *ui.Context) {
	ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
		symbolIcon(c, symbolLoop, styleColor, 22)
		ui.Text(c, "黄金声环 · Loop Master").FontSize(fontBody).Bold().TextColor(loopGold)
		if button(c, "replay-egg", "再看一次", "", secondaryButton).Clicked() {
			a.egg.start = time.Now()
		}
		label := "隐藏彩虹主题"
		if !a.prefs.RainbowTheme {
			label = "显示彩虹主题"
		}
		if button(c, "toggle-rainbow", label, "", secondaryButton).Clicked() {
			a.setRainbowTheme(!a.prefs.RainbowTheme)
		}
	})
}

// rankSummary says how many stars there are, and how far the next moon is.
func (a *app) rankSummary(total int) string {
	text := fmt.Sprintf("累计 %d 颗星星，本月 %d 颗。", total, a.monthStars(firstOfMonth(time.Now())))
	toMoon := 4 - total%4
	return text + fmt.Sprintf("再获得 %d 颗星星，点亮下一个月亮。", toMoon)
}

// calendarCard is a month of days, each with the stars earned that day.
func (a *app) calendarCard(c *ui.Context) {
	month := a.shownMonth()
	panel(c).FillWidth().Padding(space5).Gap(space4).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%d 年 %d 月", month.Year(), int(month.Month()))).FontSize(fontTitle).Bold()
			caption(c, fmt.Sprintf("本月 %d 颗星星", a.monthStars(month)))
			ui.Box(c).Grow(1)
			if iconAction(c, "month-previous", "上个月", "back").Clicked() {
				a.profile.month = month.AddDate(0, -1, 0)
			}
			if iconAction(c, "month-next", "下个月", "chevron").Clicked() {
				a.profile.month = month.AddDate(0, 1, 0)
			}
		})
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() { calendarGrid(c, month, a.stars.byDay) })
	})
}

// calendarGrid draws the weeks of a month; day is what each day shows.
func calendarGrid(c *ui.Context, month time.Time, byDay map[string]int) {
	today := time.Now().Format(dayFormat)
	ui.Column(c.Key("calendar")).Gap(cellGap).Children(func() {
		ui.Row(c).Gap(cellGap).Children(func() {
			for _, name := range weekdayNames {
				ui.Box(c).Size(cellSize, space5).Center().Children(func() {
					caption(c, name)
				})
			}
		})
		for w, week := range monthWeeks(month) {
			ui.Row(c.Key(fmt.Sprintf("week-%d", w))).Gap(cellGap).Children(func() {
				for _, day := range week {
					calendarDay(c, day, byDay[day.Format(dayFormat)], day.Format(dayFormat) == today)
				}
			})
		}
	})
}

// calendarDay is one day: its number, and its stars when it earned any.
func calendarDay(c *ui.Context, day time.Time, stars int, today bool) {
	if day.IsZero() {
		ui.Box(c).Size(cellSize, cellSize)
		return
	}
	fill := dayFill(stars)
	cell := ui.Box(c.Key("day-"+day.Format(dayFormat))).Size(cellSize, cellSize).Radius(radiusControl).Background(fill)
	if today {
		cell.Border(2, ink)
	}
	cell.Children(func() {
		ui.Column(c).Fill().Padding(space1, space2).Children(func() {
			number := ui.Text(c, fmt.Sprint(day.Day())).FontSize(fontCaption).TextColor(muted)
			if stars > 0 {
				number.TextColor(ink)
			}
			ui.Row(c).FillWidth().Grow(1).Gap(2).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				if stars > 0 {
					symbolIcon(c, symbolStar, styleInk, 12)
					ui.Text(c, fmt.Sprint(stars)).FontSize(fontBody).Bold().TextColor(ink)
				}
			})
		})
	})
	if stars > 0 {
		cell.Tooltip(fmt.Sprintf("%s：%d 颗星星", day.Format(dayFormat), stars))
	}
}
