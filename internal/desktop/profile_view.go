package desktop

import (
	"fmt"
	"math"
	"strings"
	"time"

	outcomepkg "earloop/internal/outcome"
	"earloop/internal/progress"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

// profileState is what the page of learning outcomes keeps between frames.
type profileState struct {
	// month is the first day of the month the calendar shows; the zero time
	// means the current month.
	month time.Time
	// day is the selected local date (YYYY-MM-DD); empty means today when
	// the shown month is the current one, otherwise the first of the month.
	day string
	// shared is the file the last share picture was written to.
	shared      string
	historyOpen bool
}

const (
	cellSize     float32 = 56
	cellGap      float32 = 6
	weekdayCount         = 7

	outcomeCellGap float32 = 4
)

var weekdayNames = []string{"一", "二", "三", "四", "五", "六", "日"}

// Fills of a calendar day in the star share picture, by the stars earned.
var (
	dayFew  = ui.Hex("#FFF1C2")
	daySome = ui.Hex("#FFDD7A")
	dayMany = starGold
)

// dayFill is the star fill of a calendar day that earned n stars.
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

// selectedOutcomeDay picks the day whose detail sits beside the calendar.
func (a *app) selectedOutcomeDay(month time.Time) string {
	today := time.Now()
	if a.profile.day != "" {
		if t, err := time.ParseInLocation(dayFormat, a.profile.day, time.Local); err == nil && t.Year() == month.Year() && t.Month() == month.Month() {
			return a.profile.day
		}
	}
	if month.Year() == today.Year() && month.Month() == today.Month() {
		return today.Format(dayFormat)
	}
	return month.Format(dayFormat)
}

// Keep the calendar and the charts in the available window above the player.
func (a *app) profilePage(c *ui.Context) {
	a.loadStars()
	summary := a.outcomeSummary()
	_, height := c.Size()
	gap := float32(12)
	if height >= 850 {
		gap = 16
	}
	ui.Row(c).FillWidth().Grow(1).MinHeight(0).Justify(ui.Center).Children(func() {
		ui.Column(c.Key("profile-page")).FillWidth().MaxWidth(1280).FillHeight().Gap(gap).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(space3).Shrink(0).Children(func() {
				ui.Text(c, "学习成果").FontSize(fontHeading).Bold().Shrink(0)
				if a.prefs.StarMode {
					total := a.totalStars()
					ui.Text(c, fmt.Sprintf("等级 %d", progress.Level(total))).Bold().TextColor(accentText()).Shrink(0)
					ui.Row(c.Key("rank-symbols")).Gap(3).AlignItems(ui.Center).MaxWidth(160).Clip().Children(func() { rankRow(c, total, 18) })
					text := a.rankSummary(total)
					caption(c, text).Grow(1).MinWidth(0).SingleLine().Tooltip(text)
					if progress.RankOf(total).Loops > 0 {
						a.loopBadge(c)
					}
					if a.profile.shared != "" {
						caption(c, "已保存："+a.profile.shared).MaxWidth(180).SingleLine().Tooltip(a.profile.shared)
					}
					if button(c, "share-progress", "生成分享图", "share", primaryButton).Height(32).Shrink(0).Clicked() {
						a.shareProgress()
					}
				}
			})
			ui.Row(c.Key("profile-overview")).FillWidth().Grow(1).Basis(0).MinHeight(0).Gap(gap).Children(func() {
				a.outcomeCalendarCard(c, summary)
				ui.Column(c).Grow(6).Basis(0).MinWidth(0).FillHeight().Gap(gap).Children(func() {
					a.outcomeSummaryCard(c, summary)
					selected := a.selectedOutcomeDay(a.shownMonth())
					outcomeDayDetail(c, summary.DayOf(selected), selected, time.Now().Format(dayFormat))
				})
			})
			a.outcomeTrendCard(c, summary)
		})
	})
}

// outcomeSummaryCard is the top of the page: learning days, practised
// sentences, mastered words, independent accuracy with its denominator, and
// the grounded comparison with the same span of last month.
func (a *app) outcomeSummaryCard(c *ui.Context, s outcomepkg.Summary) {
	panel(c.Key("outcome-summary")).FillWidth().Padding(space3).Gap(space2).Shrink(0).Children(func() {
		ui.Grid(c.Key("outcome-metrics")).FillWidth().Columns(4).Gap(space2).Children(func() {
			outcomeMetric(c, "learning-days", "学习天数", fmt.Sprintf("%d 天", s.LearningDays), "", "")
			outcomeMetric(c, "practice-sentences", "练习句数", fmt.Sprintf("%d 句", s.PracticeUnits), "", "")
			outcomeMetric(c, "mastered-words", "掌握生词", fmt.Sprintf("%d 个", s.MasteredWords), "", "")
			value, detail, tip := "—", "暂无独立作答", ""
			if s.Accuracy.Has() {
				value = fmt.Sprintf("%d%%", s.Accuracy.Percent())
				detail = fmt.Sprintf("%d / %d 句", s.Accuracy.Correct, s.Accuracy.Total)
				tip = fmt.Sprintf("独立作答 %d 句，答对 %d 句", s.Accuracy.Total, s.Accuracy.Correct)
			}
			outcomeMetric(c, "independent-accuracy", "独立正确率", value, detail, tip)
		})
		ui.Row(c.Key("outcome-compare")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons["calendar"]).Size(13, 13).TextColor(muted)
			note(c, outcomeComparisonText(s)).Grow(1).MinWidth(0).SingleLine().Tooltip(outcomeComparisonText(s) + "\n" + outcomeComparisonTooltip(s))
			if a.prefs.StarMode && len(a.stars.list) > 0 {
				history := button(c, "open-star-history", "星星历史", "star", secondaryButton).Height(26).Shrink(0)
				if history.Clicked() {
					a.profile.historyOpen = !a.profile.historyOpen
				}
				ui.PopoverBase(c.Key("star-list"), history, &a.profile.historyOpen, func(p ui.Element) {
					p.Width(400)
					a.starHistoryCard(c)
				})
			}
		})
	})
}

func outcomeMetric(c *ui.Context, key, label, value, detail, tip string) {
	if vibrantOn {
		var grad ui.LinearGradient
		var shadowCol ui.Color
		switch key {
		case "learning-days":
			grad = vibrantPrimaryGrad(135)
			shadowCol = vibrantRose
		case "practice-sentences":
			grad = ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: vibrantSky, At: 0}, {Color: ui.Hex("#2563EB"), At: 1}}}
			shadowCol = vibrantBlue
		case "mastered-words":
			grad = vibrantTealBlueGrad(135)
			shadowCol = vibrantMintDeep
		default:
			grad = ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: ui.Hex("#A855F7"), At: 0}, {Color: ui.Hex("#5B21B6"), At: 1}}}
			shadowCol = vibrantViolet
		}
		_, height := c.Size()
		extra := min(float32(6), max(0, (height-760)/24))
		col := ui.Column(c.Key(key)).Padding(10+extra, 12).Gap(2).MinWidth(0).Radius(16).
			LinearGradient(grad).TextColor(ui.Hex("#FFFFFF")).
			Shadow(0, 10, 22, 0, withAlpha(shadowCol, .22))
		if tip != "" {
			col.Tooltip(tip)
		}
		col.Children(func() {
			ui.Text(c, value).FontSize(23 + extra).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
			ui.Text(c, label).FontSize(12).Bold().TextColor(withAlpha(ui.Hex("#FFFFFF"), .88)).SingleLine()
			if detail != "" {
				ui.Text(c, detail).FontSize(11).TextColor(withAlpha(ui.Hex("#FFFFFF"), .78)).SingleLine()
			}
		})
		return
	}
	col := ui.Column(c.Key(key)).Gap(1).MinWidth(0)
	if tip != "" {
		col.Tooltip(tip)
	}
	col.Children(func() {
		caption(c, label)
		ui.Text(c, value).FontSize(fontHeading).Bold().SingleLine()
		if detail != "" {
			caption(c, detail).SingleLine()
		}
	})
}

// outcomeComparisonText compares this month to the same date span of last
// month, one compact line; the full last-month counts and denominators live in
// outcomeComparisonTooltip.
func outcomeComparisonText(s outcomepkg.Summary) string {
	if !s.HasLastMonth {
		return "较上月同期无可比数据"
	}
	delta := func(this, last int) string {
		d := this - last
		if d > 0 {
			return fmt.Sprintf("+%d", d)
		}
		return fmt.Sprintf("%d", d)
	}
	parts := []string{
		fmt.Sprintf("学习 %s 天", delta(s.ThisMonth.ActiveDays, s.LastMonth.ActiveDays)),
		fmt.Sprintf("练习 %s 句", delta(s.ThisMonth.Units, s.LastMonth.Units)),
	}
	switch {
	case !s.LastMonth.Accuracy.Has():
		parts = append(parts, "正确率上月无独立作答")
	case !s.ThisMonth.Accuracy.Has():
		parts = append(parts, "正确率本月暂无独立作答")
	default:
		parts = append(parts, fmt.Sprintf("正确率 %d%% → %d%%", s.LastMonth.Accuracy.Percent(), s.ThisMonth.Accuracy.Percent()))
	}
	return "较上月同期：" + strings.Join(parts, " · ")
}

// outcomeComparisonTooltip gives the grounded last-month numbers behind the
// compact comparison line.
func outcomeComparisonTooltip(s outcomepkg.Summary) string {
	if !s.HasLastMonth {
		return "上月同期无可比数据"
	}
	accuracy := "无独立作答"
	if s.LastMonth.Accuracy.Has() {
		accuracy = fmt.Sprintf("%d%%（%d / %d）", s.LastMonth.Accuracy.Percent(), s.LastMonth.Accuracy.Correct, s.LastMonth.Accuracy.Total)
	}
	return fmt.Sprintf("上月同期：学习 %d 天，练习 %d 句，独立正确率 %s", s.LastMonth.ActiveDays, s.LastMonth.Units, accuracy)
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

// starHistoryCard keeps the star ledger visible while star mode is on.
func (a *app) starHistoryCard(c *ui.Context) {
	stars := a.stars.list
	if len(stars) == 0 {
		return
	}
	panel(c.Key("star-history")).FillWidth().Padding(space5).Gap(space3).Children(func() {
		title(c, "星星历史")
		start := max(0, len(stars)-8)
		for _, s := range stars[start:] {
			name := a.episodeTitleFor(s.EpisodeID)
			if name == "" {
				name = "已删除素材"
			}
			ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
				caption(c, s.Day).Shrink(0)
				ui.Text(c, name).FontSize(fontBody).Grow(1).SingleLine().Tooltip(name)
				caption(c, modeName(s.Ability)).Shrink(0)
			})
		}
	})
}

// calendarFrame draws the shared month layout: weekday headings and weeks.
func calendarFrame(c *ui.Context, month time.Time, key string, cell func(time.Time) ui.Element) {
	ui.Column(c.Key(key)).Gap(cellGap).Children(func() {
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
					cell(day)
				}
			})
		}
	})
}

// calendarGrid draws the weeks of a month for the star share picture; byDay
// is the stars earned each day.
func calendarGrid(c *ui.Context, month time.Time, byDay map[string]int) {
	today := time.Now().Format(dayFormat)
	calendarFrame(c, month, "calendar", func(day time.Time) ui.Element {
		if day.IsZero() {
			return ui.Box(c).Size(cellSize, cellSize)
		}
		stars := byDay[day.Format(dayFormat)]
		cell := ui.Box(c.Key("day-"+day.Format(dayFormat))).Size(cellSize, cellSize).Radius(radiusControl).Background(dayFill(stars))
		if day.Format(dayFormat) == today {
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
		return cell
	})
}

// outcomeCalendarCard is the month calendar of active days beside the
// selected date's learning detail.
func (a *app) outcomeCalendarCard(c *ui.Context, s outcomepkg.Summary) {
	month := a.shownMonth()
	selected := a.selectedOutcomeDay(month)
	today := time.Now()
	monthDays, monthUnits, monthWords := outcomeMonthTotals(s, month)
	panel(c.Key("outcome-calendar-card")).Grow(5).Basis(0).MinWidth(0).FillHeight().Padding(space3).Gap(space2).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%d 年 %d 月", month.Year(), int(month.Month()))).FontSize(fontTitle).Bold().Shrink(0)
			monthStat := fmt.Sprintf("%d 天 · %d 句", monthDays, monthUnits)
			if monthWords > 0 {
				monthStat += fmt.Sprintf(" · %d 词", monthWords)
			}
			caption(c, monthStat).Grow(1).MinWidth(0).SingleLine().Tooltip(monthStat)
			outcomeCalendarLegend(c)
			if iconAction(c, "month-previous", "上个月", "back").Clicked() {
				a.profile.month = month.AddDate(0, -1, 0)
				a.profile.day = ""
			}
			if iconAction(c, "month-next", "下个月", "chevron").Clicked() {
				a.profile.month = month.AddDate(0, 1, 0)
				a.profile.day = ""
			}
		})
		outcomeCalendarFrame(c, month, func(day time.Time) ui.Element {
			if day.IsZero() {
				return ui.Box(c)
			}
			return a.outcomeCalendarDay(c, day, s.DayOf(day.Format(dayFormat)), today, selected)
		})
	})
}

// The four heat levels of the outcome calendar, low to high: 1–4, 5–9,
// 10–19 and 20+.
var outcomeLevelLabels = [...]string{"1–4", "5–9", "10–19", "20+"}

// outcomeMonthTotals counts a month's active days, practised sentences and
// word amount: what the outcome calendar and the overline summary both show.
func outcomeMonthTotals(s outcomepkg.Summary, month time.Time) (days, units, words int) {
	prefix := month.Format("2006-01")
	for day, d := range s.ByDay {
		if strings.HasPrefix(day, prefix) {
			if d.Active {
				days++
			}
			units += d.Units
			words += outcomeWordCount(d)
		}
	}
	return days, units, words
}

// outcomeWordCount is the day's word practice: reviewing or mastering words
// both count, and the larger of the two is the day's word amount.
func outcomeWordCount(d outcomepkg.Day) int { return max(d.ReviewedWords, d.Words) }

// outcomeDayVolume is the number and unit a calendar cell shows: sentence
// practice first, and the word amount only when no sentence was practised.
func outcomeDayVolume(d outcomepkg.Day) (int, string) {
	if d.Units > 0 {
		return d.Units, "句"
	}
	if words := outcomeWordCount(d); words > 0 {
		return words, "词"
	}
	return 0, ""
}

// outcomeLevel buckets a day's practice amount into the four heat levels.
func outcomeLevel(amount int) int {
	switch {
	case amount <= 0:
		return 0
	case amount <= 4:
		return 1
	case amount <= 9:
		return 2
	case amount <= 19:
		return 3
	default:
		return 4
	}
}

// heatDepths are how much of one colour each heat level mixes into the
// surface: four clearly increasing depths, light enough in a colour theme
// to keep the ink text above 4.5:1 in both appearances.
var (
	grayHeatDepths   = [...]float64{0, .07, .15, .24, .34} // of the ink, in the grayscale
	accentHeatDepths = [...]float64{0, .10, .18, .27, .36} // of the accent, in a colour theme
)

// outcomeHeatColors is the fill and matching text of a heat level. Heat is
// one quantity, so it wears one colour at four depths — the accent, or the
// ink in the grayscale, whose accent is the ink — never four hues. The text
// is whichever of the ink and the accent's own text reads better on the
// fill. Level 0 is the quiet, almost unfilled no-record cell.
func outcomeHeatColors(level int) (fill, fg ui.Color) {
	if vibrantOn {
		switch level {
		case 0:
			return surface, muted
		case 1:
			return ui.Hex("#7DD3FC"), ui.Hex("#0C4A6E")
		case 2:
			return ui.Hex("#00D69F"), ui.Hex("#052E20")
		case 3:
			return ui.Hex("#FF8E42"), ui.Hex("#461B09")
		default:
			return ui.Hex("#CF2058"), ui.Hex("#FFFFFF")
		}
	}
	if level <= 0 {
		return surface, muted
	}
	level = min(max(level, 1), 4)
	if !branded {
		return mix(surface, ink, grayHeatDepths[level]), ink
	}
	fill = mix(surface, accent, accentHeatDepths[level])
	if contrastRatio(onAccent, fill) > contrastRatio(ink, fill) {
		return fill, onAccent
	}
	return fill, ink
}

// outcomeCalendarLegend is the compact range key of the four heat levels.
func outcomeCalendarLegend(c *ui.Context) {
	ui.Row(c.Key("outcome-calendar-legend")).Gap(space2).AlignItems(ui.Center).Children(func() {
		for i, label := range outcomeLevelLabels {
			level := i + 1
			fill, fg := outcomeHeatColors(level)
			item := ui.Row(c.Key(fmt.Sprintf("outcome-legend-%d", level))).Gap(3).AlignItems(ui.Center).
				Tooltip(label + " 句/词")
			item.Children(func() {
				ui.Box(c).Size(11, 11).Radius(3).Background(fill).Border(1, withAlpha(fg, .30))
				caption(c, label)
			})
		}
	})
}

// outcomeCalendarFrame lays out the month in weeks from Monday with the
// calendar's tighter cell geometry.
func outcomeCalendarFrame(c *ui.Context, month time.Time, cell func(time.Time) ui.Element) {
	ui.Column(c.Key("outcome-calendar")).FillWidth().Grow(1).MinHeight(0).Gap(outcomeCellGap).Children(func() {
		ui.Row(c).FillWidth().Gap(outcomeCellGap).Children(func() {
			for _, name := range weekdayNames {
				ui.Box(c).Grow(1).Basis(0).Height(18).Center().Children(func() {
					caption(c, name)
				})
			}
		})
		for w, week := range monthWeeks(month) {
			ui.Row(c.Key(fmt.Sprintf("outcome-week-%d", w))).FillWidth().Grow(1).Basis(0).MinHeight(0).Gap(outcomeCellGap).Children(func() {
				for _, day := range week {
					cell(day).Grow(1).Basis(0).MinWidth(0).FillHeight()
				}
			})
		}
	})
}

// outcomeCalendarDay is one day of the outcome calendar: a four-level heat
// block with matching text and its count with its unit centred on its own line;
// today has 「今」 and the selected day has a double accent edge and corner dot.
// Every day stays a keyboard button that shows its detail beside the calendar.
func (a *app) outcomeCalendarDay(c *ui.Context, day time.Time, d outcomepkg.Day, today time.Time, selected string) ui.Element {
	key := day.Format(dayFormat)
	todayKey := today.Format(dayFormat)
	isToday := key == todayKey
	isSelected := key == selected
	isFuture := key > todayKey
	words := outcomeWordCount(d)
	amount, unit := outcomeDayVolume(d)
	level := 0
	if d.Active {
		level = outcomeLevel(amount)
	}
	fill, fg := outcomeHeatColors(level)
	hint := day.Format("2006-01-02") + "：没有学习记录"
	if d.Active {
		details := make([]string, 0, 3)
		if d.Units > 0 {
			details = append(details, fmt.Sprintf("学习 %d 句", d.Units))
		}
		if d.ReviewedWords > 0 {
			details = append(details, fmt.Sprintf("复习 %d 个生词", d.ReviewedWords))
		}
		if d.Words > 0 {
			details = append(details, fmt.Sprintf("掌握 %d 个生词", d.Words))
		}
		if len(details) == 0 {
			details = append(details, fmt.Sprintf("生词 %d 个", words))
		}
		hint = fmt.Sprintf("%s：%s", day.Format("2006-01-02"), strings.Join(details, "，"))
	}
	if isToday {
		hint += "，今天"
	}
	if isSelected {
		hint += "，已选中"
	}
	b := ui.ButtonBase(c.Key("day-" + key)).Label(hint).Tooltip(hint).
		Radius(radiusControl).Background(fill).TextColor(fg)
	switch {
	case isSelected:
		b.Border(2, accent)
	case isToday:
		b.Border(1, ink)
	case level > 0:
		b.Border(1, withAlpha(fg, .22))
	case isFuture:
		b.Border(1, withAlpha(line, .35))
	default:
		b.Border(1, withAlpha(line, .75))
	}
	if b.Hovered() && !isSelected {
		b.Border(1, accent)
	}
	dateColor := fg
	switch {
	case isFuture && level == 0:
		dateColor = withAlpha(muted, .38)
	case level == 0 && !isToday:
		dateColor = muted
	}
	b.Children(func() {
		ui.Column(c).Fill().Padding(2, 4).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, fmt.Sprint(day.Day())).FontSize(fontCaption).TextColor(dateColor).SingleLine()
				switch {
				case isToday:
					ui.Text(c, "今").FontSize(fontCaption).Bold().TextColor(accentText()).SingleLine()
				case isSelected:
					ui.Box(c).Size(5, 5).Radius(3).Background(accent)
				}
			})
			ui.Row(c).FillWidth().Grow(1).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				if d.Active {
					countText := "·"
					fontSize := fontBody
					if amount > 0 {
						switch {
						case amount >= 10000:
							countText = strings.TrimSuffix(fmt.Sprintf("%.1f", float64(amount)/10000), ".0") + "万" + unit
						case amount >= 1000:
							countText = strings.TrimSuffix(fmt.Sprintf("%.1f", float64(amount)/1000), ".0") + "千" + unit
						default:
							countText = fmt.Sprintf("%d%s", amount, unit)
						}
						if amount >= 100 {
							fontSize = fontCaption
						}
					}
					ui.Text(c, countText).FontSize(fontSize).Bold().TextColor(fg).SingleLine()
				}
			})
		})
	})
	if b.Clicked() {
		a.profile.day = key
	}
	return b
}

// outcomeDayDetail is the selected date's learning detail: each category
// with its count or explicit no record, independent accuracy with its
// denominator, and the related materials.
func outcomeDayDetail(c *ui.Context, d outcomepkg.Day, selected, today string) {
	date, err := time.ParseInLocation(dayFormat, selected, time.Local)
	heading := selected
	if err == nil {
		heading = fmt.Sprintf("%d年%d月%d日", date.Year(), int(date.Month()), date.Day())
	}
	panel(c.Key("outcome-day-detail")).FillWidth().Grow(1).MinHeight(0).Padding(space3).Gap(space2).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, heading).FontSize(fontTitle).Bold()
			if selected == today {
				caption(c, "今天")
			}
		})
		if !d.Active {
			ui.Column(c).Grow(1).FillWidth().Center().Gap(space2).Children(func() {
				ui.Icon(c, icons["calendar"]).Size(24, 24).TextColor(muted)
				note(c, "当日没有学习记录。")
			})
			return
		}
		ui.Grid(c).FillWidth().Columns(3).Gap(6).Children(func() {
			outcomeDetailRow(c, "听写", countLine(d.Dictation, "句"))
			outcomeDetailRow(c, "听力", countLine(d.Listening, "句"))
			outcomeDetailRow(c, "跟读", countLine(d.Shadowing, "句"))
			outcomeDetailRow(c, "错句复习", countLine(d.Review, "句"))
			outcomeDetailRow(c, "生词复习", countLine(d.ReviewedWords, "个"))
			outcomeDetailRow(c, "生词掌握", countLine(d.Words, "个"))
		})
		if d.Accuracy.Has() {
			note(c, fmt.Sprintf("独立正确率 %d%%（答对 %d / 独立作答 %d 句）", d.Accuracy.Percent(), d.Accuracy.Correct, d.Accuracy.Total))
		} else {
			note(c, "独立正确率：无独立作答数据")
		}
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			caption(c, "相关素材").Shrink(0)
			var materials []string
			for _, m := range d.Materials {
				text := m.Title
				if m.Units > 0 {
					text = fmt.Sprintf("%s · %d 句", m.Title, m.Units)
				}
				materials = append(materials, text)
			}
			if len(materials) == 0 {
				materials = []string{"无相关素材"}
			}
			note(c, strings.Join(materials, "　/　")).Grow(1).MinWidth(0).MaxLines(2).Tooltip(strings.Join(materials, "\n"))
		})
	})
}

func countLine(n int, unit string) string {
	if n <= 0 {
		return "无记录"
	}
	return fmt.Sprintf("%d %s", n, unit)
}

func outcomeDetailRow(c *ui.Context, label, value string) {
	_, height := c.Size()
	pad := min(float32(12), max(5, (height-660)/20))
	ui.Row(c).FillWidth().Padding(pad, 9).Radius(8).Background(well).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(fontSmall).TextColor(muted)
		if value == "无记录" {
			caption(c, value)
		} else {
			ui.Text(c, value).FontSize(fontBody).Bold()
		}
	})
}

// outcomeTrendCard shows the last 30 days: study volume as bars and
// independent accuracy as a line with gaps on days without independent
// answers.
func (a *app) outcomeTrendCard(c *ui.Context, s outcomepkg.Summary) {
	panel(c.Key("outcome-trend-card")).FillWidth().Shrink(0).Padding(space3).Gap(space1).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "近 30 天趋势").FontSize(fontTitle).Bold()
			caption(c, "按本地日期")
		})
		ui.Grid(c.Key("outcome-trends")).FillWidth().Columns(2).Gap(space5).Children(func() {
			ui.Column(c.Key("trend-volume-col")).FillWidth().Gap(space1).Children(func() {
				caption(c, "学习量（句）")
				outcomeVolumeChart(c, s.Trend)
			})
			ui.Column(c.Key("trend-accuracy-col")).FillWidth().Gap(space1).Children(func() {
				caption(c, "独立正确率（%）")
				outcomeAccuracyChart(c, s.Trend)
			})
		})
	})
}

func chartLabel(c *ui.Context) func(side chart.Side, t chart.Tick) {
	return func(_ chart.Side, t chart.Tick) {
		ui.Text(c, t.Label).NoWrap().FontSize(fontCaption).TextColor(muted)
	}
}

func trendBottomTicks(x chart.Band, trend []outcomepkg.Day) []chart.Tick {
	var ticks []chart.Tick
	for i, d := range trend {
		if i == 0 || i == len(trend)-1 || i == 10 || i == 20 {
			ticks = append(ticks, chart.Tick{At: x.At(i), Value: float64(i), Label: d.Day[5:]})
		}
	}
	return ticks
}

func outcomePlotHeight(c *ui.Context) float32 {
	_, h := c.Size()
	return min(158, max(80, 86+(h-760)*.45))
}

func outcomeVolumeChart(c *ui.Context, trend []outcomepkg.Day) {
	maxUnits := 0
	labels := make([]string, len(trend))
	for i, d := range trend {
		labels[i] = d.Day
		maxUnits = max(maxUnits, d.Units)
	}
	if maxUnits == 0 {
		note(c, "近 30 天暂无学习记录。")
		return
	}
	x := chart.NewBand(labels...).Padding(.22, .08)
	y := chart.NewLinear(0, float64(maxUnits)).Nice(4)
	yticks := y.Ticks(4)
	ticks := trendBottomTicks(x, trend)
	ui.Box(c.Key("trend-volume-chart")).FillWidth().Children(func() {
		plot := chart.Plot(c, chart.Axes{Left: yticks, Bottom: ticks, Label: chartLabel(c)}, func(area ui.Element) {
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, tick := range yticks {
					p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, line)
				}
			})
			for i, d := range trend {
				if d.Units <= 0 {
					continue
				}
				bar := chart.Rect(c.Key(i), x.Band(i), y.Span(0, float64(d.Units))).Radius(2).Background(accent)
				bar.Label(fmt.Sprintf("%s：学习 %d 句", d.Day, d.Units)).Tooltip(fmt.Sprintf("%s：学习 %d 句", d.Day, d.Units))
			}
		})
		plot.FillWidth().Height(outcomePlotHeight(c)).Gap(6).Label("近 30 天学习量").Description("每天练习的句子数")
	})
}

func outcomeAccuracyChart(c *ui.Context, trend []outcomepkg.Day) {
	hasData := false
	labels := make([]string, len(trend))
	for i, d := range trend {
		labels[i] = d.Day
		hasData = hasData || d.Accuracy.Has()
	}
	if !hasData {
		note(c, "近 30 天暂无独立作答数据。")
		return
	}
	x := chart.NewBand(labels...).Padding(.22, .08)
	y := chart.NewLinear(0, 100)
	yticks := []chart.Tick{{At: 0, Value: 0, Label: "0"}, {At: .5, Value: 50, Label: "50"}, {At: 1, Value: 100, Label: "100"}}
	ticks := trendBottomTicks(x, trend)
	xs := make([]float32, len(trend))
	ys := make([]float32, len(trend))
	for i, d := range trend {
		xs[i] = x.At(i)
		if !d.Accuracy.Has() {
			ys[i] = float32(math.NaN())
			continue
		}
		ys[i] = y.At(float64(d.Accuracy.Percent()))
	}
	ui.Box(c.Key("trend-accuracy-chart")).FillWidth().Children(func() {
		plot := chart.Plot(c, chart.Axes{Left: yticks, Bottom: ticks, Label: chartLabel(c)}, func(area ui.Element) {
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, tick := range yticks {
					p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, line)
				}
				p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 2, accent)
			})
			for i, d := range trend {
				if !d.Accuracy.Has() {
					continue
				}
				pt := chart.Point(c.Key(i), xs[i], ys[i], 6, 6).Radius(3).Background(accent)
				pt.Label(fmt.Sprintf("%s：独立正确率 %d%%（%d/%d）", d.Day, d.Accuracy.Percent(), d.Accuracy.Correct, d.Accuracy.Total)).
					Tooltip(fmt.Sprintf("%s：独立正确率 %d%%（%d/%d）", d.Day, d.Accuracy.Percent(), d.Accuracy.Correct, d.Accuracy.Total))
			}
		})
		plot.FillWidth().Height(outcomePlotHeight(c)).Gap(6).Label("近 30 天独立正确率").Description("有独立作答的日期显示正确率，没有作答的日期断开")
	})
}
