package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	outcomepkg "earloop/internal/outcome"
	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

func todayOutcome() string { return outcomepkg.DayOf(time.Now()) }

func TestDictationOutcomesCountOnceAndNeverTreatLookedAnswersAsIndependent(t *testing.T) {
	a := studyApp(t)
	a.setMode(study.Dictation)
	a.seek(0, false)
	first := a.segment()
	a.answer = first.Text
	a.gradeAnswer()
	if a.err != "" || a.grade == nil {
		t.Fatalf("grade failed: %v", a.err)
	}
	events, err := a.store.LearningEvents()
	if err != nil || len(events) != 1 {
		t.Fatalf("events = %+v, %v", events, err)
	}
	want := outcomepkg.Event{
		Day: todayOutcome(), Kind: outcomepkg.KindDictation, EpisodeID: a.item().Episode.ID,
		Version: a.item().Episode.TranscriptVersion, UnitID: first.ID, EpisodeTitle: a.item().Episode.Title,
		Independence: outcomepkg.IndependenceIndependent, Correct: true,
	}
	got := events[0]
	if got.Day != want.Day || got.Kind != want.Kind || got.UnitID != want.UnitID || got.Independence != want.Independence || !got.Correct {
		t.Fatalf("event = %+v, want %+v", got, want)
	}
	// Checking the same sentence again that day (redo) does not add another unit.
	a.retryDictation()
	a.answer = first.Text
	a.gradeAnswer()
	if events, _ = a.store.LearningEvents(); len(events) != 1 {
		t.Fatalf("a repeat save counted again: %+v", events)
	}

	// The next sentence is looked at before answering: it counts as practice,
	// never as an independent correct answer.
	a.seek(1, false)
	second := a.segment()
	a.revealStudyAnswer()
	a.answer = second.Text
	a.gradeAnswer()
	events, _ = a.store.LearningEvents()
	if len(events) != 2 {
		t.Fatalf("events after looked answer = %+v", events)
	}
	var looked outcomepkg.Event
	for _, e := range events {
		if e.UnitID == second.ID {
			looked = e
		}
	}
	if looked.Independence != outcomepkg.IndependenceAssisted || !looked.Correct {
		t.Fatalf("looked answer = %+v", looked)
	}
	s := a.outcomeSummary()
	if s.LearningDays != 1 || s.PracticeUnits != 2 || s.Accuracy != (outcomepkg.Accuracy{Correct: 1, Total: 1}) {
		t.Fatalf("summary = %+v", s)
	}
}

func TestFillAndWordMasteryOutcomesArePersisted(t *testing.T) {
	a := studyApp(t)
	a.setMode(study.Dictation)
	a.seek(1, false)
	seg := a.segment()
	a.listening.AnswerMode = fillByTyping
	blanks := study.FillBlanks(seg.Text)
	attempt := a.fillAttempt(seg)
	for i, blank := range blanks {
		attempt.Answers[i] = seg.Text[blank[0]:blank[1]]
	}
	a.submitFill(attempt, len(blanks))
	if events, _ := a.store.LearningEvents(); len(events) != 1 || events[0].Kind != outcomepkg.KindDictation || !events[0].Correct || events[0].Independence != outcomepkg.IndependenceIndependent {
		t.Fatalf("fill outcome = %+v", events)
	}

	now := time.Now()
	book := a.words()
	book.Save(wordbook.Word{ID: "tide", Word: "tide", Meaning: "n. 潮水", Sentence: "The tide came in.", EpisodeID: a.item().Episode.ID}, now.AddDate(0, 0, -3))
	w := book.Words["tide"]
	w.Step, w.Due = len(wordbook.ReviewIntervals)-1, study.ReviewDay(now)-1
	book.Words["tide"] = w
	a.saveWords()
	a.startWordReview([]string{"tide"})
	r := a.review.words
	r.answer = "tide"
	a.finishWordAnswer(r, false)
	if !a.words().Words["tide"].Mastered {
		t.Fatal("the word was not mastered")
	}
	a.finishWordAnswer(r, false) // a second check does nothing
	events, _ := a.store.LearningEvents()
	wordEvents := 0
	for _, e := range events {
		if e.Kind == outcomepkg.KindWord && e.UnitID == "tide" {
			wordEvents++
		}
	}
	if wordEvents != 1 {
		t.Fatalf("word mastery events = %d, all = %+v", wordEvents, events)
	}
	s := a.outcomeSummary()
	if s.MasteredWords != 1 || s.DayOf(todayOutcome()).Words != 1 {
		t.Fatalf("summary = %+v", s)
	}
	// Reloading from the store after an in-memory reset keeps the records.
	a.outcomes = outcomeState{}
	if got := a.outcomeSummary(); got.PracticeUnits != s.PracticeUnits || got.MasteredWords != 1 {
		t.Fatalf("reloaded summary = %+v", got)
	}
}

func TestDeleteEpisodeAndResetRemoveOutcomeEvents(t *testing.T) {
	a := learningApp(t)
	a.seek(0, false)
	a.answer = a.segment().Text
	a.gradeAnswer()
	if events, _ := a.store.LearningEvents(); len(events) != 1 {
		t.Fatalf("events = %+v", events)
	}
	id := a.item().Episode.ID
	a.deleteMaterial(id)
	if events, _ := a.store.LearningEvents(); len(events) != 0 {
		t.Fatalf("deleted episode events remain: %+v", events)
	}
	if s := a.outcomeSummary(); s.PracticeUnits != 0 || s.LearningDays != 0 {
		t.Fatalf("summary after delete = %+v", s)
	}
	// Reset also empties the ledger and the cached summary.
	if err := a.store.SaveEpisode(study.Episode{ID: "again", Title: "Again", TranscriptVersion: "v", Segments: []study.Segment{{ID: "u", Start: 0, End: 1, Text: "Hello there."}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.RecordOutcome(outcomepkg.Event{Day: todayOutcome(), Kind: outcomepkg.KindListen, EpisodeID: "again", Version: "v", UnitID: "u"}); err != nil {
		t.Fatal(err)
	}
	if err := a.store.Reset(); err != nil {
		t.Fatal(err)
	}
	a.outcomes = outcomeState{}
	if events, _ := a.store.LearningEvents(); len(events) != 0 {
		t.Fatalf("reset kept events: %+v", events)
	}
}

func TestOutcomePageShowsMetricsCalendarDetailTrendAndStarModeGate(t *testing.T) {
	for _, size := range homeSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := learningApp(t)
			a.prefs.StarMode = false
			now := time.Now()
			today := todayOutcome()
			yesterday := outcomepkg.DayOf(now.AddDate(0, 0, -1))
			lastMonth := outcomepkg.DayOf(firstOfMonth(now).AddDate(0, -1, 0))
			ep := a.item().Episode
			add := func(e outcomepkg.Event) {
				if e.EpisodeID == "" {
					e.EpisodeID, e.Version, e.EpisodeTitle = ep.ID, ep.TranscriptVersion, ep.Title
				}
				if _, err := a.store.RecordOutcome(e); err != nil {
					t.Fatal(err)
				}
			}
			add(outcomepkg.Event{Day: today, Kind: outcomepkg.KindDictation, UnitID: "a", Independence: outcomepkg.IndependenceIndependent, Correct: true})
			add(outcomepkg.Event{Day: today, Kind: outcomepkg.KindListen, UnitID: "a"})
			add(outcomepkg.Event{Day: today, Kind: outcomepkg.KindShadow, UnitID: "b"})
			add(outcomepkg.Event{Day: today, Kind: outcomepkg.KindReview, UnitID: "c", Independence: outcomepkg.IndependenceIndependent, Correct: false})
			add(outcomepkg.Event{Day: yesterday, Kind: outcomepkg.KindDictation, UnitID: "d", Independence: outcomepkg.IndependenceIndependent, Correct: true})
			add(outcomepkg.Event{Day: lastMonth, Kind: outcomepkg.KindDictation, UnitID: "e", Independence: outcomepkg.IndependenceIndependent, Correct: true})
			a.words().Save(wordbook.Word{ID: "tide", Word: "tide", Mastered: true, EpisodeID: ep.ID}, now.AddDate(0, 0, -1))
			a.saveWords()
			a.outcomes = outcomeState{}
			a.page = pageProfile
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.Frame()
			range30 := now.AddDate(0, 0, -29).Format("2006/01/02") + "–" + now.Format("2006/01/02")
			for _, text := range []string{"学习成果", "学习天数", "练习句数", "掌握生词", "独立正确率", "学习趋势", "平均", range30, "学习量（句）", "独立正确率（%）"} {
				if !tt.HasText(text) {
					t.Fatalf("%v: lacks %q: %v", size, text, tt.Texts())
				}
			}
			if tt.HasText("生成分享图") || tt.HasText("等级 ") || tt.HasText("星星历史") {
				t.Fatalf("%v: star features must be hidden without star mode", size)
			}
			// Every metric block stays inside the window.
			saveScreenshot(t, tt, "outcomes", size)
			for _, label := range []string{"学习天数", "练习句数", "掌握生词", "独立正确率"} {
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0]) || r.Y+r.H > float32(size[1]) {
					t.Fatalf("%v: metric %q outside window: %+v", size, label, r)
				}
			}
			// The selected day (today by default) lists its practised material,
			// without the old breakdown or comparison lines.
			for _, text := range []string{"相关素材", "Practice"} {
				if !tt.HasText(text) {
					t.Fatalf("%v: detail lacks %q", size, text)
				}
			}
			for _, gone := range []string{"较上月同期", "听写", "听力", "跟读", "错句复习", "生词掌握", "无记录"} {
				if tt.HasText(gone) {
					t.Fatalf("%v: simplified detail still shows %q: %v", size, gone, tt.Texts())
				}
			}
			if info, ok := tt.Access("独立正确率"); ok && info.Name == "" {
				t.Fatalf("%v: accuracy metric has no accessible name: %+v", size, info)
			}
			// Clicking another date changes the detail beside the calendar.
			hint := yesterday + "：学习 1 句"
			if ym := now.AddDate(0, 0, -1); ym.Year() != a.shownMonth().Year() || ym.Month() != a.shownMonth().Month() {
				if err := tt.Click("上个月"); err != nil {
					t.Fatalf("%v: click previous month: %v", size, err)
				}
				tt.Frame()
			}
			if _, selected := tt.AccessByRole(ui.RoleButton, hint+"，已选中"); selected {
				other := firstOfMonth(now).AddDate(0, -1, 1).Format(dayFormat) + "：没有学习记录"
				if err := tt.Click(other); err != nil {
					t.Fatalf("%v: click other day %q: %v", size, other, err)
				}
				tt.Frame()
			}
			if err := tt.Click(hint); err != nil {
				t.Fatalf("%v: click day %q: %v", size, hint, err)
			}
			tt.Frame()
			yesterdayHeading := now.AddDate(0, 0, -1).Format("2006年1月2日")
			if !tt.HasText(yesterdayHeading) {
				t.Fatalf("%v: clicked day detail did not move to %q: %v", size, yesterdayHeading, tt.Texts())
			}
			// Month navigation keeps working and the selected day follows the month.
			month := a.shownMonth()
			if err := tt.Click("上个月"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.shownMonth().Month() == month.Month() {
				t.Fatal("month did not move back")
			}
			saveScreenshot(t, tt, "outcomes-previous-month", size)
		})
	}
}

// March 2025 occupies six calendar rows. Even the final day and both
// chart axes must be visible without a wheel gesture, above the player.
// The trend card shows the last 30 days by default, and its range switch
// moves the average, the date range and both charts to the week, half year
// or year.
func TestOutcomeTrendPeriodsSwitchRangeAverageAndCharts(t *testing.T) {
	a := learningApp(t)
	now := time.Now()
	ep := a.item().Episode
	add := func(day, unit string, correct bool) {
		if _, err := a.store.RecordOutcome(outcomepkg.Event{Day: day, Kind: outcomepkg.KindDictation, EpisodeID: ep.ID, Version: ep.TranscriptVersion, UnitID: unit, EpisodeTitle: ep.Title, Independence: outcomepkg.IndependenceIndependent, Correct: correct}); err != nil {
			t.Fatal(err)
		}
	}
	today := todayOutcome()
	add(today, "a", true)
	add(today, "b", false)
	add(today, "c", true)
	add(outcomepkg.DayOf(now.AddDate(0, 0, -1)), "d", true)
	a.outcomes = outcomeState{}
	a.page = pageProfile
	tt := newTester(a, 1340, 900)
	tt.Frame()

	monthRange := now.AddDate(0, 0, -29).Format("2006/01/02") + "–" + now.Format("2006/01/02")
	if !tt.HasText(monthRange) || !tt.HasText("平均") {
		t.Fatalf("default month trend lacks its range or average: %v", tt.Texts())
	}
	if _, ok := tt.Find("近 30 天学习量"); !ok {
		t.Fatalf("default month trend lacks its volume chart: %v", tt.Texts())
	}

	if err := tt.Click("周"); err != nil {
		t.Fatalf("switch to week: %v", err)
	}
	tt.Frame()
	weekRange := now.AddDate(0, 0, -6).Format("2006/01/02") + "–" + now.Format("2006/01/02")
	if !tt.HasText(weekRange) {
		t.Fatalf("week trend lacks its range %q: %v", weekRange, tt.Texts())
	}
	if _, ok := tt.Find("近 7 天学习量"); !ok {
		t.Fatalf("week trend lacks its volume chart: %v", tt.Texts())
	}
	if _, ok := tt.Find("周四"); !ok && now.AddDate(0, 0, -6).Weekday() == time.Thursday {
		t.Fatalf("week chart lacks its weekday ticks: %v", tt.Texts())
	}
	// Four sentences on two study days: the average is of a study day.
	if !tt.HasText("2") {
		t.Fatalf("week average missing: %v", tt.Texts())
	}

	if err := tt.Click("6个月"); err != nil {
		t.Fatalf("switch to half year: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("近 6 个月学习量"); !ok {
		t.Fatalf("half year trend lacks its volume chart: %v", tt.Texts())
	}
	firstOfHalfYear := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -5, 0).Format("2006/01/02")
	if !tt.HasText(firstOfHalfYear + "–" + now.Format("2006/01/02")) {
		t.Fatalf("half year trend lacks its range: %v", tt.Texts())
	}

	if err := tt.Click("年"); err != nil {
		t.Fatalf("switch to year: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("近 12 个月学习量"); !ok {
		t.Fatalf("year trend lacks its volume chart: %v", tt.Texts())
	}
	firstOfYear := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -11, 0).Format("2006/01/02")
	if !tt.HasText(firstOfYear + "–" + now.Format("2006/01/02")) {
		t.Fatalf("year trend lacks its range: %v", tt.Texts())
	}
}

// The trend series buckets days for the week and month, months for the half
// year and year, and averages over study days only.
func TestOutcomeTrendSeriesBucketsAndStudyDayAverage(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	s := outcomepkg.Summary{ByDay: map[string]outcomepkg.Day{
		"2025-12-31": {Day: "2025-12-31", Active: true, Units: 100}, // outside the year
		"2026-01-05": {Day: "2026-01-05", Active: true, Units: 1},
		"2026-11-02": {Day: "2026-11-02", Active: true, Units: 5},
		"2026-12-16": {Day: "2026-12-16", Active: true, Units: 4},
		"2026-12-22": {Day: "2026-12-22", Active: true, Units: 2, Accuracy: outcomepkg.Accuracy{Correct: 2, Total: 2}},
		"2026-12-23": {Day: "2026-12-23", Active: true, Units: 6, Accuracy: outcomepkg.Accuracy{Correct: 1, Total: 2}},
	}}
	week := outcomeTrendSeries(s, 0, now)
	if len(week.Points) != 7 || week.From != "2026/12/17" || week.To != "2026/12/23" {
		t.Fatalf("week series = %+v", week)
	}
	if week.Points[5].Units != 2 || week.Points[6].Units != 6 || week.ActiveDays != 2 || week.Average != 4 {
		t.Fatalf("week points = %+v", week)
	}
	month := outcomeTrendSeries(s, 1, now)
	if len(month.Points) != 30 || month.From != "2026/11/24" || month.Points[29].Units != 6 || month.ActiveDays != 3 || month.Average != 4 {
		t.Fatalf("month series = %+v", month)
	}
	half := outcomeTrendSeries(s, 2, now)
	if len(half.Points) != 6 || half.From != "2026/07/01" || half.Points[4].Title != "2026-11" || half.Points[5].Units != 12 {
		t.Fatalf("half year series = %+v", half)
	}
	if acc := half.Points[5].Accuracy; acc.Correct != 3 || acc.Total != 4 || half.Average != 17.0/4 || half.ActiveDays != 4 {
		t.Fatalf("half year accuracy/average = %+v / %v", half, acc)
	}
	year := outcomeTrendSeries(s, 3, now)
	if len(year.Points) != 12 || year.From != "2026/01/01" || year.Points[0].Units != 1 || year.Points[11].Units != 12 || year.ActiveDays != 5 || year.Average != 18.0/5 {
		t.Fatalf("year series = %+v", year)
	}
}

func TestOutcomeDashboardFitsOneScreen(t *testing.T) {
	for _, size := range homeSizes {
		for _, stars := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d/stars=%t", size[0], size[1], stars), func(t *testing.T) {
				a := learningApp(t)
				a.prefs.StarMode = stars
				a.page = pageProfile
				a.profile.month = time.Date(2025, 3, 1, 0, 0, 0, 0, time.Local)
				a.profile.day = "2025-03-31"
				if stars {
					if _, err := a.store.AwardStar("learn", study.Watch, todayOutcome()); err != nil {
						t.Fatal(err)
					}
				}
				for _, day := range []string{"2025-03-31", todayOutcome()} {
					if _, err := a.store.RecordOutcome(outcomepkg.Event{Day: day, Kind: outcomepkg.KindDictation, EpisodeID: "learn", Version: "1", UnitID: "a", EpisodeTitle: "Practice", Independence: outcomepkg.IndependenceIndependent, Correct: true}); err != nil {
						t.Fatal(err)
					}
				}
				tt := newTester(a, size[0], size[1])
				tt.Advance(time.Second)
				play, ok := tt.AccessByRole(ui.RoleButton, "播放这一集")
				if !ok {
					t.Fatal("expected player below results")
				}
				bounds := map[string]ui.Rect{}
				for _, label := range []string{"2025 年 3 月", "2025-03-31：学习 1 句，已选中", "学习天数", "掌握生词", "独立正确率", "练习句数", "相关素材", "近 30 天学习量", "近 30 天独立正确率"} {
					r, ok := tt.Find(label)
					if !ok || r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0])+1 || bottom(r) >= play.Bounds.Y {
						t.Fatalf("missing or clipped %q: %v above player %v", label, r, play.Bounds)
					}
					bounds[label] = r
				}
				if bounds["2025-03-31：学习 1 句，已选中"].H < 36 || bounds["近 30 天学习量"].H < 80 || bounds["近 30 天独立正确率"].H < 80 {
					t.Fatalf("calendar or chart clipped: %v", bounds)
				}
				tt.Scroll(float32(size[0])/2, float32(size[1])/2, 0, 10000)
				tt.Advance(time.Second)
				for label, before := range bounds {
					if after, ok := tt.Find(label); !ok || before != after {
						t.Fatalf("wheel moved %s from %v to %v", label, before, after)
					}
				}
				saveScreenshot(t, tt, fmt.Sprintf("results-six-weeks-stars-%t", stars), size)
				if stars {
					studyClick(t, tt, "星星历史")
					tt.Advance(time.Second)
					if !a.profile.historyOpen || !tt.HasText(todayOutcome()) {
						t.Fatal("star history should open without scrolling")
					}
					saveScreenshot(t, tt, "results-history", size)
				}
			})
		}
	}
}

func TestOutcomePageShowsStarRewardsHistoryAndShareInStarMode(t *testing.T) {
	a := learningApp(t)
	today := todayOutcome()
	for _, mode := range []study.Mode{study.Watch, study.Shadow} {
		if _, err := a.store.AwardStar("learn", mode, today); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.store.RecordOutcome(outcomepkg.Event{Day: today, Kind: outcomepkg.KindDictation, EpisodeID: "learn", Version: "1", UnitID: "a", EpisodeTitle: "Practice", Independence: outcomepkg.IndependenceIndependent, Correct: true}); err != nil {
		t.Fatal(err)
	}
	a.stars = starBook{}
	a.outcomes = outcomeState{}
	a.page = pageProfile
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	for _, text := range []string{"等级 2", "累计 2 颗星星", "星星历史", "生成分享图", "学习成果"} {
		if !tt.HasText(text) {
			t.Fatalf("star mode page lacks %q: %v", text, tt.Texts())
		}
	}
}

func TestEmptyHomeKeepsFirstLessonWithoutOutcomeRow(t *testing.T) {
	a := homeActionApp(t)
	a.items, a.closed = nil, true
	a.store.Reset()
	a.outcomes = outcomeState{}
	a.page = pageHome
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	if tt.HasText("暂无学习记录") {
		t.Fatalf("empty home must leave outcomes to the navigation: %v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "打开学习成果"); ok {
		t.Fatal("empty home must not carry an outcome row")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "下载并练习"); !ok {
		t.Fatal("empty library must still offer the first lesson")
	}
	if err := tt.Click("学习成果"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageProfile {
		t.Fatalf("the navigation still opens outcomes: page %d", a.page)
	}
}

// 学习成果 is its own destination in the navigation: the collection page no
// longer embeds the outcomes summary or a path into them.
func TestOutcomesAreTheirOwnDestinationNotInsideCollection(t *testing.T) {
	a := learningApp(t)
	a.page = pageHome
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "学习成果"); !ok {
		t.Fatalf("the top navigation has no outcomes tab: %v", tt.Texts())
	}
	studyClick(t, tt, "生词宝库")
	tt.Frame()
	if a.page != pageCollection {
		t.Fatalf("生词宝库 opens the collection: page %d", a.page)
	}
	for _, banned := range []string{"学习成果总览", "详细报表", "精听日历", "查看学习成果"} {
		if tt.HasText(banned) {
			t.Fatalf("the collection page still embeds the outcomes (%q)", banned)
		}
	}
	if err := tt.Click("学习成果"); err != nil || a.page != pageProfile {
		t.Fatalf("the outcomes tab opens its page: %v, page %d", err, a.page)
	}
	tt.Frame()
	for _, text := range []string{"学习成果", "学习天数", "练习句数", "掌握生词", "独立正确率", "学习趋势"} {
		if !tt.HasText(text) {
			t.Fatalf("the outcomes page lacks %q", text)
		}
	}
	for _, stray := range []string{"生词", "语法", "表达", "难点"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, stray); ok {
			t.Fatalf("the collection tabs still show on the outcomes page (%q)", stray)
		}
	}
	if err := tt.Click("生词宝库"); err != nil || a.page != pageCollection {
		t.Fatalf("生词宝库 opens the collection again: %v, page %d", err, a.page)
	}
}

// A day's related materials are podcast rows: cover, the show and the
// sentences practised beside the study time, the title under them, and a
// click that opens the episode; one no longer in the library stays listed.
func TestOutcomeMaterialsShowPodcastRowsWithStudyTime(t *testing.T) {
	a := learningApp(t)
	a.thumbs.fetch = func(string) ([]byte, error) { return solidPNG(t, 64), nil }
	ep := a.item().Episode
	today := todayOutcome()
	for _, unit := range []string{"a", "b", "c"} {
		if _, err := a.store.RecordOutcome(outcomepkg.Event{Day: today, Kind: outcomepkg.KindDictation, EpisodeID: ep.ID, Version: ep.TranscriptVersion, UnitID: unit, EpisodeTitle: ep.Title, Independence: outcomepkg.IndependenceIndependent, Correct: true}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.store.RecordOutcome(outcomepkg.Event{Day: today, Kind: outcomepkg.KindListen, EpisodeID: "gone", Version: "1", UnitID: "x", EpisodeTitle: "已删除的节目"}); err != nil {
		t.Fatal(err)
	}
	a.outcomes = outcomeState{}
	a.page = pageProfile
	tt := newTester(a, 1340, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	row, ok := tt.AccessByRole(ui.RoleButton, "打开素材 Practice")
	if !ok {
		t.Fatalf("the material row is missing: %v", tt.Texts())
	}
	for _, text := range []string{"相关素材", "3 句", "学习 1 分钟", "Practice", "已删除的节目"} {
		if !tt.HasText(text) {
			t.Fatalf("the materials lack %q: %v", text, tt.Texts())
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "打开素材 已删除的节目"); ok {
		t.Fatal("an episode no longer in the library must not be openable")
	}
	tt.ClickAt(row.Bounds.X+row.Bounds.W/2, row.Bounds.Y+row.Bounds.H/2)
	tt.Frame()
	if a.page != pageStudy || a.item() == nil || a.item().Episode.ID != ep.ID {
		t.Fatalf("the material row did not open its episode: page %d", a.page)
	}
}

// Where a material came from is said in as few words as the feed allows.
func TestMaterialSourceDropsTheRepeatedPrefix(t *testing.T) {
	for source, want := range map[string]string{
		"BBC Learning English · BBC Learning English - Feature: Real Easy English": "Real Easy English",
		"YouTube · English with Evie": "English with Evie",
		"本地文件":                        "本地文件",
	} {
		if got := materialSource(source); got != want {
			t.Fatalf("materialSource(%q) = %q, want %q", source, got, want)
		}
	}
}

// Study time is the playing time of the practised sentences, rounded to
// minutes, and absent when no sentence of the material is known.
func TestMaterialStudyMinutesRoundsPlayingTime(t *testing.T) {
	a := learningApp(t)
	a.items[0].Episode.Segments = append(a.items[0].Episode.Segments, study.Segment{ID: "long", Start: 100, End: 280})
	if got, ok := a.materialStudyMinutes(outcomepkg.Material{EpisodeID: "learn", Segments: []string{"a", "long"}}); !ok || got != 3 {
		t.Fatalf("minutes = %d, ok %v, want 3", got, ok)
	}
	if _, ok := a.materialStudyMinutes(outcomepkg.Material{EpisodeID: "learn", Segments: []string{"missing"}}); ok {
		t.Fatal("unknown sentences have no study time")
	}
	if _, ok := a.materialStudyMinutes(outcomepkg.Material{EpisodeID: "gone", Segments: []string{"a"}}); ok {
		t.Fatal("an episode no longer in the library has no study time")
	}
}

func TestOutcomePageShowsNoDataInsteadOfFabricatedNumbers(t *testing.T) {
	a := homeActionApp(t)
	a.page = pageProfile
	a.outcomes = outcomeState{}
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	for _, text := range []string{"当日没有学习记录", "近 30 天暂无学习记录", "近 30 天暂无独立作答数据"} {
		if !tt.HasText(text) {
			t.Fatalf("empty outcomes page lacks %q: %v", text, tt.Texts())
		}
	}
	if !tt.HasText("—") {
		t.Fatalf("empty accuracy must show a dash instead of a number: %v", tt.Texts())
	}
	if tt.HasText("独立正确率 0%") || tt.HasText("独立正确率 0%（") {
		t.Fatalf("no data must not be shown as zero accuracy: %v", tt.Texts())
	}
}

func TestOutcomeHeatLevelsMatchRangesAndReadOnEveryTheme(t *testing.T) {
	for amount, want := range map[int]int{0: 0, 1: 1, 4: 1, 5: 2, 9: 2, 10: 3, 15: 3, 19: 3, 20: 4, 80: 4} {
		if got := outcomeLevel(amount); got != want {
			t.Fatalf("outcomeLevel(%d) = %d, want %d", amount, got, want)
		}
	}
	restore := captureSkin()
	defer restore()
	for _, theme := range colorThemes {
		for _, dark := range []bool{false, true} {
			s := theme.light
			if dark {
				s = theme.dark
			}
			setSkin(s, dark)
			seen := map[ui.Color]bool{}
			var firstStep, lastLum float64
			for level := 1; level <= 4; level++ {
				fill, fg := outcomeHeatColors(level)
				if got := contrastRatio(fg, fill); got < 4.5 {
					t.Errorf("%s dark=%v level %d: text contrast %.2f", theme.id, dark, level, got)
				}
				if seen[fill] {
					t.Errorf("%s dark=%v level %d repeats fill %v", theme.id, dark, level, fill)
				}
				seen[fill] = true
				// One colour at four depths: the fill's luminance steps the
				// same way at every level.
				lum := relativeLuminance(fill)
				if level == 2 {
					firstStep = lum - lastLum
				}
				if level > 1 && (lum-lastLum)*firstStep <= 0 {
					t.Errorf("%s dark=%v heat depth %d does not step: %.3f after %.3f", theme.id, dark, level, lum, lastLum)
				}
				lastLum = lum
			}
			fill, _ := outcomeHeatColors(0)
			if fill != surface {
				t.Errorf("%s dark=%v: no-record fill is %v, want surface", theme.id, dark, fill)
			}
		}
	}
}

func TestOutcomeCalendarShowsFourLevelsWordDaysHintsAndKeyboardSelection(t *testing.T) {
	a := learningApp(t)
	a.prefs.StarMode = false
	now := time.Now()
	month := firstOfMonth(now).AddDate(0, -1, 0)
	day := func(n int) string {
		return time.Date(month.Year(), month.Month(), n, 12, 0, 0, 0, time.Local).Format(dayFormat)
	}
	ep := a.item().Episode
	add := func(e outcomepkg.Event) {
		if e.EpisodeID == "" {
			e.EpisodeID, e.Version, e.EpisodeTitle = ep.ID, ep.TranscriptVersion, ep.Title
		}
		if _, err := a.store.RecordOutcome(e); err != nil {
			t.Fatal(err)
		}
	}
	units := func(day string, n int) {
		for i := 0; i < n; i++ {
			add(outcomepkg.Event{Day: day, Kind: outcomepkg.KindListen, UnitID: fmt.Sprintf("%s-%d", day, i)})
		}
	}
	units(day(1), 3)
	units(day(2), 6)
	units(day(3), 12)
	units(day(4), 22)
	// A word-only day shows its word amount; reviews and masteries are both in the hint.
	add(outcomepkg.Event{Day: day(5), Kind: outcomepkg.KindWordReview, UnitID: "w1", Correct: false})
	add(outcomepkg.Event{Day: day(5), Kind: outcomepkg.KindWordReview, UnitID: "w2", Correct: true})
	add(outcomepkg.Event{Day: day(5), Kind: outcomepkg.KindWord, UnitID: "w3"})
	// A mixed day shows the sentence count, not the word count.
	units(day(6), 2)
	for i := 0; i < 5; i++ {
		add(outcomepkg.Event{Day: day(6), Kind: outcomepkg.KindWordReview, UnitID: fmt.Sprintf("m%d", i), Correct: true})
	}
	for i := 0; i < 3; i++ {
		add(outcomepkg.Event{Day: day(6), Kind: outcomepkg.KindWord, UnitID: fmt.Sprintf("mw%d", i)})
	}
	a.profile.month = month
	a.profile.day = ""
	a.outcomes = outcomeState{}
	a.page = pageProfile
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()

	for _, label := range []string{"1–4", "5–9", "10–19", "20+"} {
		if !tt.HasText(label) {
			t.Fatalf("legend lacks %q: %v", label, tt.Texts())
		}
	}
	for _, text := range []string{"3句", "6句", "12句", "22句", "2词", "2句"} {
		if !tt.HasText(text) {
			t.Fatalf("calendar lacks %q: %v", text, tt.Texts())
		}
	}
	if tt.HasText("5词") {
		t.Fatalf("a mixed day must show its sentence count, not its word count: %v", tt.Texts())
	}

	wordHint := fmt.Sprintf("%s：复习 2 个生词，掌握 1 个生词", day(5))
	wordInfo, ok := tt.AccessByRole(ui.RoleButton, wordHint)
	if !ok || wordInfo.Bounds.W <= 0 || wordInfo.Bounds.H <= 0 {
		t.Fatalf("word-only day hint %q missing: %+v", wordHint, wordInfo)
	}
	mixedHint := fmt.Sprintf("%s：学习 2 句，复习 5 个生词，掌握 3 个生词", day(6))
	if _, ok := tt.AccessByRole(ui.RoleButton, mixedHint); !ok {
		t.Fatalf("mixed day hint %q missing: %v", mixedHint, tt.Texts())
	}

	// The day is reachable by keyboard and Enter selects it.
	dayHint := fmt.Sprintf("%s：学习 22 句", day(4))
	focused := false
	for range 200 {
		if tt.Focused(dayHint) {
			focused = true
			break
		}
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	if !focused {
		t.Fatalf("calendar day %q never took keyboard focus", dayHint)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.profile.day != day(4) {
		t.Fatalf("Enter on focused day selected %q, want %q", a.profile.day, day(4))
	}

	if err := tt.Click(wordHint); err != nil {
		t.Fatalf("click word-only day: %v", err)
	}
	tt.Frame()
	for _, text := range []string{"生词复习", "生词掌握", "2 个", "1 个"} {
		if !tt.HasText(text) {
			t.Fatalf("word-only detail lacks %q: %v", text, tt.Texts())
		}
	}
	if strings.Contains(strings.Join(tt.Texts(), " "), "较上月同期") {
		t.Fatalf("the comparison line is gone from the simplified page: %v", tt.Texts())
	}
}

func TestOutcomeCalendarLeadsPageAndFitsAbovePlayerAtMinimumWindow(t *testing.T) {
	a := learningApp(t)
	ep := a.item().Episode
	if _, err := a.store.RecordOutcome(outcomepkg.Event{
		Day: todayOutcome(), Kind: outcomepkg.KindDictation, EpisodeID: ep.ID, Version: ep.TranscriptVersion,
		UnitID: "a", EpisodeTitle: ep.Title, Independence: outcomepkg.IndependenceIndependent, Correct: true,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.AwardStar(ep.ID, study.Watch, todayOutcome()); err != nil {
		t.Fatal(err)
	}
	a.stars = starBook{}
	a.outcomes = outcomeState{}
	a.page = pageProfile
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()

	for _, banned := range []string{"按本地日期、素材与练习单元去重统计", "有有效学习记录的日期", "按日期、素材和练习单元去重", "生词本当前已掌握"} {
		if tt.HasText(banned) {
			t.Fatalf("removed explanatory text %q is still shown", banned)
		}
	}
	month := a.shownMonth()
	monthTitle := fmt.Sprintf("%d 年 %d 月", month.Year(), int(month.Month()))
	calendarAt, ok := tt.Find(monthTitle)
	if !ok {
		t.Fatalf("month title %q missing", monthTitle)
	}
	historyAt, ok := tt.Find("星星历史")
	if !ok {
		t.Fatalf("star history missing: %v", tt.Texts())
	}
	if !(historyAt.Y < calendarAt.Y) {
		t.Fatalf("star history belongs to the header above the calendar: history %.1f calendar %.1f", historyAt.Y, calendarAt.Y)
	}
	play, ok := tt.AccessByRole(ui.RoleButton, "播放这一集")
	if !ok {
		play, ok = tt.AccessByRole(ui.RoleButton, "暂停")
	}
	if !ok {
		t.Fatalf("player bar button missing: %v", tt.Texts())
	}
	prefix := month.Format("2006-01") + "-"
	maxBottom := float32(0)
	days := 0
	for _, info := range tt.AccessAll() {
		if info.Role != ui.RoleButton || !strings.HasPrefix(info.Name, prefix) {
			continue
		}
		days++
		if info.Bounds.H <= 0 || info.Bounds.W <= 0 {
			t.Fatalf("calendar day %q is clipped: %+v", info.Name, info.Bounds)
		}
		maxBottom = max(maxBottom, info.Bounds.Y+info.Bounds.H)
	}
	if days < 28 {
		t.Fatalf("calendar exposed %d day buttons", days)
	}
	if maxBottom > play.Bounds.Y {
		t.Fatalf("calendar bottom %.1f reaches the player bar at %.1f", maxBottom, play.Bounds.Y)
	}
	saveScreenshot(t, tt, "outcomes-calendar-min", [2]int{1120, 760})

	// The dark grayscale theme keeps every level and the legend legible.
	a.prefs.Appearance = appearanceDark
	a.prefs.ColorTheme = themeClassic
	tt.Frame()
	if !tt.HasText(monthTitle) {
		t.Fatalf("dark grayscale calendar lost its month: %v", tt.Texts())
	}
	for _, label := range []string{"1–4", "5–9", "10–19", "20+"} {
		if !tt.HasText(label) {
			t.Fatalf("dark grayscale legend lacks %q", label)
		}
	}
	saveScreenshot(t, tt, "outcomes-calendar-min-dark-gray", [2]int{1120, 760})
}
