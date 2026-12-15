package desktop

import (
	"fmt"
	"strings"
	"time"

	outcomepkg "earloop/internal/outcome"
	"earloop/internal/playback"
	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

// outcomeState caches the durable learning events read from the store and the
// summary computed from them. It is invalidated when an event is recorded,
// an episode is deleted or the data is reset.
type outcomeState struct {
	loaded   bool
	events   []outcomepkg.Event
	summary  outcomepkg.Summary
	day      string
	mastered int
	valid    bool
}

// listenTrace follows continuous playback of one sentence so that listening
// is recorded only after the sentence was actually heard through, not after a
// seek or a mere open.
type listenTrace struct {
	episode, version, unit string
	lastPos, covered       float64
	valid                  bool
}

// loadOutcomeEvents reads the event ledger once.
func (a *app) loadOutcomeEvents() {
	if a.outcomes.loaded {
		return
	}
	a.outcomes.loaded = true
	a.outcomes.events = nil
	if a.store == nil {
		return
	}
	events, err := a.store.LearningEvents()
	if err != nil {
		a.reportError("学习成果记录无法读取：" + err.Error())
		return
	}
	a.outcomes.events = events
}

// masteredWordCount is the number of saved words currently marked mastered.
func (a *app) masteredWordCount() int {
	if a.lookup.book == nil && a.store == nil {
		return 0
	}
	n := 0
	for _, w := range a.words().Words {
		if w.Mastered {
			n++
		}
	}
	return n
}

// outcomeSummary computes the statistics for today. It caches the computation
// until the events, the local day or the mastered word count change.
func (a *app) outcomeSummary() outcomepkg.Summary {
	a.loadOutcomeEvents()
	now := time.Now()
	day := outcomepkg.DayOf(now)
	mastered := a.masteredWordCount()
	if a.outcomes.valid && a.outcomes.day == day && a.outcomes.mastered == mastered {
		return a.outcomes.summary
	}
	s := outcomepkg.Summarize(a.outcomes.events, now, mastered)
	a.outcomes.summary, a.outcomes.day, a.outcomes.mastered, a.outcomes.valid = s, day, mastered, true
	return s
}

// recordOutcome stores one effective learning event and invalidates the cached
// summary only when the ledger accepted a new row.
func (a *app) recordOutcome(e outcomepkg.Event) {
	if a.store == nil || e.Kind == "" || e.UnitID == "" {
		return
	}
	if e.Day == "" {
		e.Day = outcomepkg.DayOf(time.Now())
	}
	if e.CreatedAt == 0 {
		e.CreatedAt = time.Now().Unix()
	}
	fresh, err := a.store.RecordOutcome(e)
	if err != nil {
		a.reportError("学习成果未保存：" + err.Error())
		return
	}
	if fresh {
		a.outcomes.loaded, a.outcomes.valid = false, false
	}
}

// episodeTitleFor names an episode for the related materials of a day.
func (a *app) episodeTitleFor(id string) string {
	for _, item := range a.items {
		if item.Episode.ID == id {
			return item.Episode.Title
		}
	}
	return ""
}

// recordOutcomeUnit records work on the open episode's practice unit.
func (a *app) recordOutcomeUnit(kind, unitID, independence string, correct bool) {
	item := a.item()
	if item == nil {
		return
	}
	a.recordOutcome(outcomepkg.Event{
		Kind: kind, EpisodeID: item.Episode.ID, Version: item.Episode.TranscriptVersion,
		UnitID: unitID, EpisodeTitle: item.Episode.Title, Independence: independence, Correct: correct,
	})
}

// recordOutcomeShadow records a scored shadowing attempt, whether or not it
// reached the pass score: the work happened either way.
func (a *app) recordOutcomeShadow(unitID string, passed bool) {
	a.recordOutcomeUnit(outcomepkg.KindShadow, unitID, "", passed)
}

// recordOutcomeWord records a saved word becoming mastered.
func (a *app) recordOutcomeWord(w wordbook.Word) {
	title := w.EpisodeTitle
	if title == "" {
		title = a.episodeTitleFor(w.EpisodeID)
	}
	a.recordOutcome(outcomepkg.Event{
		Kind: outcomepkg.KindWord, EpisodeID: w.EpisodeID, UnitID: w.ID, EpisodeTitle: title,
	})
}

// recordOutcomeWordReview records a reviewed word, right or wrong. It is
// separate from mastery and never counts as a sentence answer.
func (a *app) recordOutcomeWordReview(w wordbook.Word, correct bool) {
	title := w.EpisodeTitle
	if title == "" {
		title = a.episodeTitleFor(w.EpisodeID)
	}
	a.recordOutcome(outcomepkg.Event{
		Kind: outcomepkg.KindWordReview, EpisodeID: w.EpisodeID, UnitID: w.ID,
		EpisodeTitle: title, Correct: correct,
	})
}

// traceListening records continuous listening in the watch mode of the study
// page when enough of a sentence has been played through. Pausing keeps the
// coverage of the same sentence; a seek resets it.
func (a *app) traceListening(p *playback.Player) {
	item := a.item()
	if item == nil || a.page != pageStudy || item.Session.Mode != study.Watch || p == nil || !p.Ready() {
		a.listenTrace = listenTrace{}
		return
	}
	if time.Now().Before(a.seekSettles) {
		a.listenTrace = listenTrace{}
		return
	}
	seg := a.segment()
	if units := a.sentenceUnits(); len(units) > 0 {
		if i := unitIndexAt(units, a.index()); i >= 0 {
			seg = units[i].Segment
		}
	}
	if seg.ID == "" || seg.End <= seg.Start {
		a.listenTrace = listenTrace{}
		return
	}
	t := &a.listenTrace
	if !t.valid || t.episode != item.Episode.ID || t.version != item.Episode.TranscriptVersion || t.unit != seg.ID {
		*t = listenTrace{episode: item.Episode.ID, version: item.Episode.TranscriptVersion, unit: seg.ID, lastPos: p.Position().Seconds(), valid: true}
	}
	pos := p.Position().Seconds()
	if !p.Playing() {
		t.lastPos = pos
		return
	}
	if step := pos - t.lastPos; step > 0 && step <= maxPlayStep {
		from, to := max(t.lastPos, seg.Start), min(pos, seg.End)
		if to > from {
			t.covered += to - from
		}
	} else if step < 0 || step > maxPlayStep {
		t.covered = 0
	}
	t.lastPos = pos
	if t.covered >= 0.8*(seg.End-seg.Start) {
		a.recordOutcomeUnit(outcomepkg.KindListen, seg.ID, "", false)
		t.covered = 0
	}
}

// outcomeSummaryLine is the compact one-line summary of the home row.
func outcomeSummaryLine(s outcomepkg.Summary) string {
	if s.LearningDays == 0 && s.PracticeUnits == 0 && s.MasteredWords == 0 && !s.Accuracy.Has() {
		return "暂无学习记录"
	}
	parts := []string{
		fmt.Sprintf("学习 %d 天", s.LearningDays),
		fmt.Sprintf("练习 %d 句", s.PracticeUnits),
		fmt.Sprintf("掌握 %d 个生词", s.MasteredWords),
	}
	if s.Accuracy.Has() {
		parts = append(parts, fmt.Sprintf("独立正确率 %d%%（%d / %d）", s.Accuracy.Percent(), s.Accuracy.Correct, s.Accuracy.Total))
	} else {
		parts = append(parts, "独立正确率暂无数据")
	}
	return strings.Join(parts, " · ")
}

// homeOutcomeRow is the compact home row that opens the full outcomes page.
// It is one quiet row, never a card of its own, and leaves an empty library's
// first-lesson card untouched.
func (a *app) homeOutcomeRow(c *ui.Context) {
	s := a.outcomeSummary()
	summaryText := outcomeSummaryLine(s)
	b := ui.ButtonBase(c.Key("home-outcomes")).Label("打开学习成果").Tooltip("学习成果："+summaryText).
		FillWidth().Padding(space2, space4).Radius(radiusControl).Border(1, line).Background(surface).TextColor(ink)
	if b.Hovered() {
		b.Background(well)
	}
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons["outcome"]).Size(16, 16).TextColor(muted)
			ui.Text(c, "学习成果").FontSize(fontBody).Bold().Shrink(0)
			ui.Text(c, summaryText).FontSize(fontSmall).TextColor(muted).Grow(1).MaxLines(1)
			ui.Icon(c, icons["chevron"]).Size(13, 13).TextColor(muted)
		})
	})
	if b.Clicked() {
		a.page = pageProfile
	}
}
