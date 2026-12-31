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
	// trendPeriod is the chosen trend range plus one, so that zero means the
	// default, the last 30 days (see outcomeTrendPeriod).
	trendPeriod int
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
		col := ui.Column(c.Key("profile-page")).FillWidth().FillHeight().Gap(gap)
		if !vibrantOn {
			col.MaxWidth(1280)
		}
		col.Children(func() {
			if !vibrantOn || a.prefs.StarMode {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(space3).Shrink(0).Children(func() {
					if !vibrantOn {
						ui.Text(c, "学习成果").FontSize(fontHeading).Bold().Shrink(0)
					}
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
						if len(a.stars.list) > 0 {
							history := button(c, "open-star-history", "星星历史", "star", secondaryButton).Height(32).Shrink(0)
							if history.Clicked() {
								a.profile.historyOpen = !a.profile.historyOpen
							}
							ui.PopoverBase(c.Key("star-list"), history, &a.profile.historyOpen, func(p ui.Element) {
								p.Width(400)
								a.starHistoryCard(c)
							})
						}
						if button(c, "share-progress", "生成分享图", "share", primaryButton).Height(32).Shrink(0).Clicked() {
							a.shareProgress()
						}
					}
				})
			}
			ui.Row(c.Key("profile-overview")).FillWidth().Grow(1).Basis(0).MinHeight(0).Gap(gap).Children(func() {
				a.outcomeCalendarCard(c, summary)
				ui.Column(c).Grow(6).Basis(0).MinWidth(0).FillHeight().Gap(gap).Children(func() {
					a.outcomeSummaryCard(c, summary)
					selected := a.selectedOutcomeDay(a.shownMonth())
					a.outcomeDayDetail(c, summary.DayOf(selected), selected, time.Now().Format(dayFormat))
				})
			})
			a.outcomeTrendCard(c, summary)
		})
	})
}

// outcomeSummaryCard is the top of the page: four quiet tiles of the totals
// — learning days, practised sentences, mastered words and independent
// accuracy.
func (a *app) outcomeSummaryCard(c *ui.Context, s outcomepkg.Summary) {
	ui.Grid(c.Key("outcome-metrics")).FillWidth().Shrink(0).Columns(4).Gap(space2).Children(func() {
		outcomeMetric(c, "learning-days", "学习天数", fmt.Sprint(s.LearningDays), "天", "", "calendar")
		outcomeMetric(c, "practice-sentences", "练习句数", fmt.Sprint(s.PracticeUnits), "句", "", "text")
		outcomeMetric(c, "mastered-words", "掌握生词", fmt.Sprint(s.MasteredWords), "个", "", "book")
		value, unit, tip := "—", "", "暂无独立作答"
		if s.Accuracy.Has() {
			value, unit = fmt.Sprint(s.Accuracy.Percent()), "%"
			tip = fmt.Sprintf("独立作答 %d 句，答对 %d 句", s.Accuracy.Total, s.Accuracy.Correct)
		}
		outcomeMetric(c, "independent-accuracy", "独立正确率", value, unit, tip, "gauge")
	})
}

// outcomeMetric is one tile of the totals: a quiet card with the metric's
// icon in a small badge beside the value, and its label underneath.
func outcomeMetric(c *ui.Context, key, label, value, unit, tip, iconName string) {
	tile := softCard(ui.Column(c.Key(key)).Padding(space3).Gap(space1).MinWidth(0).Radius(radiusCard))
	if tip != "" {
		tile.Tooltip(tip)
	}
	tile.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			badge := ui.Row(c.Key("badge")).Size(30, 30).Radius(9).Center().Shrink(0)
			fg := accentFg
			if vibrantOn && branded {
				fg = ui.Hex("#FFFFFF")
				switch key {
				case "learning-days":
					badge.LinearGradient(vibrantPrimaryGrad(135))
				case "practice-sentences":
					badge.LinearGradient(ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: vibrantSky, At: 0}, {Color: ui.Hex("#2563EB"), At: 1}}})
				case "mastered-words":
					badge.LinearGradient(vibrantTealBlueGrad(135))
				default:
					badge.LinearGradient(ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: ui.Hex("#A855F7"), At: 0}, {Color: ui.Hex("#5B21B6"), At: 1}}})
				}
			} else {
				badge.Background(accentSoft)
			}
			badge.Children(func() { ui.Icon(c, icons[iconName]).Size(15, 15).TextColor(fg) })
			ui.Box(c).Grow(1)
			ui.Row(c).AlignItems(ui.Baseline).Gap(2).Children(func() {
				ui.Text(c, value).FontSize(22).Bold().TextColor(ink).SingleLine()
				if unit != "" {
					ui.Text(c, unit).FontSize(fontSmall).TextColor(muted).SingleLine()
				}
			})
		})
		ui.Text(c, label).FontSize(fontSmall).TextColor(muted).SingleLine()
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

// outcomeDayDetail is the selected date's learning detail: what happened
// with words that day, so a word-only day still says something, and the
// podcast rows of the materials practised.
func (a *app) outcomeDayDetail(c *ui.Context, d outcomepkg.Day, selected, today string) {
	date, err := time.ParseInLocation(dayFormat, selected, time.Local)
	heading := selected
	if err == nil {
		heading = fmt.Sprintf("%d年%d月%d日", date.Year(), int(date.Month()), date.Day())
	}
	panel(c.Key("outcome-day-detail")).FillWidth().Grow(1).MinHeight(0).Padding(space3).Gap(space2).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, heading).FontSize(fontTitle).Bold().Shrink(0)
			if selected == today {
				caption(c, "今天").Shrink(0)
			}
		})
		if !d.Active {
			ui.Column(c).Grow(1).FillWidth().Center().Gap(space2).Children(func() {
				ui.Icon(c, icons["calendar"]).Size(24, 24).TextColor(muted)
				note(c, "当日没有学习记录。")
			})
			return
		}
		var words []string
		if d.ReviewedWords > 0 {
			words = append(words, fmt.Sprintf("生词复习 %d 个", d.ReviewedWords))
		}
		if d.Words > 0 {
			words = append(words, fmt.Sprintf("生词掌握 %d 个", d.Words))
		}
		if len(words) > 0 {
			note(c, strings.Join(words, " · "))
		}
		a.outcomeMaterials(c, d.Materials)
	})
}

// outcomeMaterials lists the day's practised materials as podcast rows that
// take the room the day detail has left and scroll within it when there are
// more. Word-only materials carry no practised sentences and are left out.
func (a *app) outcomeMaterials(c *ui.Context, materials []outcomepkg.Material) {
	var shown []outcomepkg.Material
	for _, m := range materials {
		if m.Units > 0 {
			shown = append(shown, m)
		}
	}
	if len(shown) == 0 {
		return
	}
	ui.Column(c.Key("outcome-materials")).FillWidth().Grow(1).MinHeight(0).Gap(space1).Children(func() {
		caption(c, "相关素材")
		ui.Scroll(c.Key("outcome-materials-scroll")).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c.Key("outcome-materials-list")).FillWidth().Children(func() {
				for i, m := range shown {
					if i > 0 {
						insetDivider(c)
					}
					a.outcomeMaterialRow(c, m)
				}
			})
		})
	})
}

// outcomeMaterialRow is one related material: its cover, where it came from,
// the sentences practised that day, how long they run, and its title.
// materialSource names where an episode came from in as few words as the
// feed allows: the channel or show after the origin, without the repeated
// prefix, else the episode's own source.
func materialSource(source string) string {
	label := source
	if _, rest, ok := strings.Cut(label, " · "); ok && rest != "" {
		label = rest
	}
	if rest, ok := strings.CutPrefix(label, "BBC Learning English - Feature: "); ok && rest != "" {
		label = rest
	} else if _, show, ok := strings.Cut(label, "Feature: "); ok && show != "" {
		label = show
	}
	return label
}

func (a *app) outcomeMaterialRow(c *ui.Context, m outcomepkg.Material) {
	idx := a.itemIndex(m.EpisodeID)
	title := m.Title
	source, cover := "", ""
	if idx >= 0 {
		ep := a.items[idx].Episode
		if ep.Title != "" {
			title = ep.Title
		}
		source = materialSource(ep.Source)
		cover = a.episodeThumb(ep)
	}
	minutes, timed := a.materialStudyMinutes(m)
	meta := source
	if m.Units > 0 {
		units := fmt.Sprintf("%d 句", m.Units)
		if meta != "" {
			meta += " · " + units
		} else {
			meta = units
		}
	}
	body := func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(42, 42).Shrink(0).Children(func() {
				a.thumb(c, cover, "headphones", 42, 42)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
					if meta != "" {
						caption(c, meta).Grow(1).MinWidth(0).SingleLine().Tooltip(meta)
					} else {
						ui.Box(c).Grow(1)
					}
					if timed {
						ui.Text(c, fmt.Sprintf("学习 %d 分钟", minutes)).FontSize(fontCaption).TextColor(muted).SingleLine().Shrink(0)
					}
				})
				ui.Text(c, title).FontSize(fontBody).Bold().SingleLine().TextAlign(ui.Start).Tooltip(title)
			})
			if idx >= 0 {
				ui.Icon(c, icons["chevron"]).Size(13, 13).TextColor(muted)
			}
		})
	}
	if idx < 0 {
		ui.Column(c.Key("outcome-material-"+m.EpisodeID)).FillWidth().MinWidth(0).Padding(space1, space1).Children(body)
		return
	}
	row := ui.ButtonBase(c.Key("outcome-material-"+m.EpisodeID)).Label("打开素材 "+title).Tooltip(title).
		FillWidth().MinWidth(0).Padding(space1, space1).Radius(radiusControl).Justify(ui.Start).TextColor(ink)
	if row.Hovered() {
		row.Background(well)
	}
	row.Children(body)
	if row.Clicked() {
		a.openEpisode(m.EpisodeID)
	}
}

// materialStudyMinutes is the day's study time in one material: the playing
// time of the sentences practised in it that day, in whole minutes. ok is
// false when none of them is known, as for an episode no longer in the
// library.
func (a *app) materialStudyMinutes(m outcomepkg.Material) (minutes int, ok bool) {
	if len(m.Segments) == 0 {
		return 0, false
	}
	idx := a.itemIndex(m.EpisodeID)
	if idx < 0 {
		return 0, false
	}
	done := make(map[string]bool, len(m.Segments))
	for _, id := range m.Segments {
		done[id] = true
	}
	var seconds float64
	for _, s := range a.items[idx].Episode.Segments {
		if done[s.ID] && s.End > s.Start {
			seconds += s.End - s.Start
		}
	}
	if seconds <= 0 {
		return 0, false
	}
	return max(1, int(seconds/60+.5)), true
}

func countLine(n int, unit string) string {
	if n <= 0 {
		return "无记录"
	}
	return fmt.Sprintf("%d %s", n, unit)
}

// trendPeriods are the ranges of the study trend charts, and the names of
// their switch: the last week, the last 30 days, the last six months and the
// last twelve months.
var trendPeriods = []string{"周", "月", "6个月", "年"}

// trendSpanName names the span of a trend period.
func trendSpanName(period int) string {
	switch period {
	case 0:
		return "近 7 天"
	case 2:
		return "近 6 个月"
	case 3:
		return "近 12 个月"
	}
	return "近 30 天"
}

// outcomeTrendPeriod is the chosen trend range: 0 周, 1 月, 2 6个月, 3 年.
// The zero value of the stored field means the default, 月.
func (a *app) outcomeTrendPeriod() int {
	if a.profile.trendPeriod == 0 {
		return 1
	}
	return a.profile.trendPeriod - 1
}

// trendPoint is one bar of the trend charts: a day, or a month.
type trendPoint struct {
	Label    string // short label under the bar
	Title    string // the day or month a tooltip names
	Units    int
	Accuracy outcomepkg.Accuracy
}

// trendSeries is the range the trend card shows: its buckets, the date range
// in words, and the sentences of an average study day in it.
type trendSeries struct {
	Points []trendPoint
	From   string
	To     string
	// ActiveDays is how many days in the range have a learning record.
	ActiveDays int
	// Average is the sentences of one study day; 0 without a record.
	Average float64
}

// outcomeTrendSeries gathers a period's days from the outcome summary. Week
// and month are day buckets ending today; the half year and year are month
// buckets ending with the current month.
func outcomeTrendSeries(s outcomepkg.Summary, period int, now time.Time) trendSeries {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	var series trendSeries
	total, active := 0, 0
	if period <= 1 {
		days := 30
		if period == 0 {
			days = 7
		}
		from := today.AddDate(0, 0, -(days - 1))
		series.From, series.To = from.Format("2006/01/02"), today.Format("2006/01/02")
		for i := 0; i < days; i++ {
			day := from.AddDate(0, 0, i)
			key := day.Format(dayFormat)
			d := s.ByDay[key]
			label := day.Format("01/02")
			if period == 0 {
				label = "周" + weekdayNames[(int(day.Weekday())+6)%weekdayCount]
			}
			series.Points = append(series.Points, trendPoint{Label: label, Title: key, Units: d.Units, Accuracy: d.Accuracy})
			total += d.Units
			if d.Active {
				active++
			}
		}
	} else {
		months := 12
		if period == 2 {
			months = 6
		}
		first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -(months - 1), 0)
		series.From, series.To = first.Format("2006/01/02"), today.Format("2006/01/02")
		points := make([]trendPoint, months)
		for i := 0; i < months; i++ {
			m := first.AddDate(0, i, 0)
			points[i] = trendPoint{Label: fmt.Sprintf("%d月", int(m.Month())), Title: m.Format("2006-01")}
		}
		fromKey, toKey := first.Format(dayFormat), today.Format(dayFormat)
		for key, d := range s.ByDay {
			if key < fromKey || key > toKey {
				continue
			}
			t, err := time.ParseInLocation(dayFormat, key, time.UTC)
			if err != nil {
				continue
			}
			i := (t.Year()-first.Year())*12 + int(t.Month()-first.Month())
			if i < 0 || i >= months {
				continue
			}
			points[i].Units += d.Units
			points[i].Accuracy.Correct += d.Accuracy.Correct
			points[i].Accuracy.Total += d.Accuracy.Total
			total += d.Units
			if d.Active {
				active++
			}
		}
		series.Points = points
	}
	series.ActiveDays = active
	if active > 0 {
		series.Average = float64(total) / float64(active)
	}
	return series
}

// averageSentences writes a day's average with one decimal at most.
func averageSentences(avg float64) string {
	return strings.TrimSuffix(fmt.Sprintf("%.1f", avg), ".0")
}

// trendPointsAreMonths says the buckets of a trend series are months.
func trendPointsAreMonths(points []trendPoint) bool {
	return len(points) > 0 && len(points[0].Title) == len("2006-01")
}

// outcomeTrendCard shows the study trend for the chosen range: the average
// sentences of a study day beside its date range and range switch, study
// volume as bars and independent accuracy as a line with gaps on days without
// independent answers.
func (a *app) outcomeTrendCard(c *ui.Context, s outcomepkg.Summary) {
	period := a.outcomeTrendPeriod()
	series := outcomeTrendSeries(s, period, time.Now())
	span := trendSpanName(period)
	panel(c.Key("outcome-trend-card")).FillWidth().Shrink(0).Padding(space3).Gap(space1).Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "学习趋势").FontSize(fontTitle).Bold().Shrink(0)
			ui.Row(c.Key("trend-average")).AlignItems(ui.Baseline).Gap(space1).Shrink(0).
				Tooltip(fmt.Sprintf("平均每个学习日 %s 句，共 %d 个学习日", averageSentences(series.Average), series.ActiveDays)).Children(func() {
				ui.Text(c, "平均").FontSize(fontCaption).TextColor(muted).SingleLine()
				ui.Text(c, averageSentences(series.Average)).FontSize(fontHeading).Bold().SingleLine()
				ui.Text(c, "句").FontSize(fontCaption).TextColor(muted).SingleLine()
			})
			caption(c, series.From+"–"+series.To).Shrink(0)
			ui.Box(c).Grow(1)
			if i := segmented(c, "trend-period", trendPeriods, period); i >= 0 && i != period {
				a.profile.trendPeriod = i + 1
			}
		})
		ui.Grid(c.Key("outcome-trends")).FillWidth().Columns(2).Gap(space5).Children(func() {
			ui.Column(c.Key("trend-volume-col")).FillWidth().Gap(space1).Children(func() {
				caption(c, "学习量（句）")
				outcomeVolumeChart(c, span, series.Points)
			})
			ui.Column(c.Key("trend-accuracy-col")).FillWidth().Gap(space1).Children(func() {
				caption(c, "独立正确率（%）")
				outcomeAccuracyChart(c, span, series.Points)
			})
		})
	})
}

func chartLabel(c *ui.Context) func(side chart.Side, t chart.Tick) {
	return func(_ chart.Side, t chart.Tick) {
		ui.Text(c, t.Label).NoWrap().FontSize(fontCaption).TextColor(muted)
	}
}

// trendBottomTicks keeps the bottom axis uncluttered: every bucket when there
// are a few, the first, tenth, twentieth and last of the daily month.
func trendBottomTicks(x chart.Band, points []trendPoint) []chart.Tick {
	var ticks []chart.Tick
	n := len(points)
	for i, p := range points {
		if n > 12 && i != 0 && i != 10 && i != 20 && i != n-1 {
			continue
		}
		ticks = append(ticks, chart.Tick{At: x.At(i), Value: float64(i), Label: p.Label})
	}
	return ticks
}

func outcomePlotHeight(c *ui.Context) float32 {
	_, h := c.Size()
	return min(158, max(80, 86+(h-760)*.45))
}

func outcomeVolumeChart(c *ui.Context, span string, points []trendPoint) {
	maxUnits := 0
	labels := make([]string, len(points))
	for i, p := range points {
		labels[i] = p.Title
		maxUnits = max(maxUnits, p.Units)
	}
	if maxUnits == 0 {
		note(c, span+"暂无学习记录。")
		return
	}
	x := chart.NewBand(labels...).Padding(.22, .08)
	y := chart.NewLinear(0, float64(maxUnits)).Nice(4)
	yticks := y.Ticks(4)
	ticks := trendBottomTicks(x, points)
	ui.Box(c.Key("trend-volume-chart")).FillWidth().Children(func() {
		plot := chart.Plot(c, chart.Axes{Left: yticks, Bottom: ticks, Label: chartLabel(c)}, func(area ui.Element) {
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, tick := range yticks {
					p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, line)
				}
			})
			for i, p := range points {
				if p.Units <= 0 {
					continue
				}
				bar := chart.Rect(c.Key(i), x.Band(i), y.Span(0, float64(p.Units))).Radius(3).Background(accent)
				tip := fmt.Sprintf("%s：学习 %d 句", p.Title, p.Units)
				bar.Label(tip).Tooltip(tip)
			}
		})
		description := "每天练习的句子数"
		if trendPointsAreMonths(points) {
			description = "每月练习的句子数"
		}
		plot.FillWidth().Height(outcomePlotHeight(c)).Gap(6).Label(span + "学习量").Description(description)
	})
}

func outcomeAccuracyChart(c *ui.Context, span string, points []trendPoint) {
	hasData := false
	labels := make([]string, len(points))
	for i, p := range points {
		labels[i] = p.Title
		hasData = hasData || p.Accuracy.Has()
	}
	if !hasData {
		note(c, span+"暂无独立作答数据。")
		return
	}
	x := chart.NewBand(labels...).Padding(.22, .08)
	y := chart.NewLinear(0, 100)
	yticks := []chart.Tick{{At: 0, Value: 0, Label: "0"}, {At: .5, Value: 50, Label: "50"}, {At: 1, Value: 100, Label: "100"}}
	ticks := trendBottomTicks(x, points)
	xs := make([]float32, len(points))
	ys := make([]float32, len(points))
	for i, p := range points {
		xs[i] = x.At(i)
		if !p.Accuracy.Has() {
			ys[i] = float32(math.NaN())
			continue
		}
		ys[i] = y.At(float64(p.Accuracy.Percent()))
	}
	ui.Box(c.Key("trend-accuracy-chart")).FillWidth().Children(func() {
		plot := chart.Plot(c, chart.Axes{Left: yticks, Bottom: ticks, Label: chartLabel(c)}, func(area ui.Element) {
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				for _, tick := range yticks {
					p.Line(r.X, chart.Y(r, tick.At), r.X+r.W, chart.Y(r, tick.At), 1, line)
				}
				p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 2, accent)
			})
			for i, p := range points {
				if !p.Accuracy.Has() {
					continue
				}
				pt := chart.Point(c.Key(i), xs[i], ys[i], 6, 6).Radius(3).Background(accent)
				tip := fmt.Sprintf("%s：独立正确率 %d%%（%d/%d）", p.Title, p.Accuracy.Percent(), p.Accuracy.Correct, p.Accuracy.Total)
				pt.Label(tip).Tooltip(tip)
			}
		})
		plot.FillWidth().Height(outcomePlotHeight(c)).Gap(6).Label(span + "独立正确率").Description("有独立作答的时间段显示正确率，没有作答的时段断开")
	})
}
