package desktop

import (
	"fmt"

	outcomepkg "earloop/internal/outcome"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// A round is a short run of sentences with a stop at the end (study.Round).
// The sentences are those of the episode's practice units, in every mode, so
// that a round keeps its length when the learner changes the way of practising.

// roundSpan is where a round lies in the episode's sentences, as unit indices.
type roundSpan struct {
	first, last, cur int
}

// inside reports whether the learner is on one of the round's sentences.
func (s roundSpan) inside() bool { return s.cur >= s.first && s.cur <= s.last }

// sentenceUnits are the sentences of the open episode that rounds count,
// derived once for a transcript like practiceUnits is.
func (a *app) sentenceUnits() []study.PracticeUnit {
	item := a.item()
	if item == nil {
		return nil
	}
	ep := item.Episode
	cache := &a.practice.sentences
	pending := ep.Pending != nil
	if !cache.valid || cache.episode != ep.ID || cache.version != ep.TranscriptVersion || cache.count != len(ep.Segments) || cache.pending != pending || cache.gaps != gapsOf(ep) {
		*cache = unitCache{valid: true, episode: ep.ID, version: ep.TranscriptVersion, count: len(ep.Segments), pending: pending, gaps: gapsOf(ep), units: practiceUnitsOf(ep)}
	}
	return cache.units
}

// blockIndex is the index of the subtitle block with this ID, or -1.
func (a *app) blockIndex(id string) int {
	return blockIndexIn(a.item().Episode.Segments, id)
}

// blockIndexIn is the index of the subtitle block with this ID, or -1.
func blockIndexIn(segments []study.Segment, id string) int {
	for i, s := range segments {
		if s.ID == id {
			return i
		}
	}
	return -1
}

// roundSpanIn places a round among the sentences of an episode, for a learner
// whose cursor is on the subtitle block cursor. It is false when the start of
// the round is gone from the transcript.
func roundSpanIn(segments []study.Segment, units []study.PracticeUnit, r *study.Round, cursor int) (roundSpan, bool) {
	start := unitIndexAt(units, blockIndexIn(segments, r.Start))
	first, last, ok := study.RoundSpan(units, start, r.Size)
	if !ok {
		return roundSpan{}, false
	}
	return roundSpan{first: first, last: last, cur: unitIndexAt(units, cursor)}, true
}

// nextRound is where a round of size sentences would begin for a learner whose
// cursor is on the subtitle block cursor, and how many sentences it holds: at
// the sentence the learner is on, or right after a round that was just
// finished there, and from the top when the episode has been practised to its
// end.
func nextRound(segments []study.Segment, units []study.PracticeUnit, last *study.Round, cursor, size int) (first, count int) {
	if len(units) == 0 {
		return 0, 0
	}
	start := roundStart(segments, units, last, cursor)
	if start >= len(units) {
		start = 0
	}
	first, end, _ := study.RoundSpan(units, start, study.RoundSizeOf(size))
	return first, end - first + 1
}

// roundStart is the sentence a round would begin on before the episode wraps:
// the one the learner is on, or the one after a round just finished there. It
// is len(units) when every sentence has been practised.
func roundStart(segments []study.Segment, units []study.PracticeUnit, last *study.Round, cursor int) int {
	start := max(0, unitIndexAt(units, cursor))
	if last != nil && last.Done {
		if span, ok := roundSpanIn(segments, units, last, cursor); ok && start == span.last {
			start = span.last + 1
		}
	}
	return start
}

// awaitsSubtitles says that no round can begin because the sentences that
// exist have been practised and the transcript is still being made, so the
// episode must not be taken for finished or wrapped to its top.
func awaitsSubtitles(ep study.Episode, units []study.PracticeUnit, last *study.Round, cursor int) bool {
	return ep.Pending != nil && (len(units) == 0 || roundStart(ep.Segments, units, last, cursor) >= len(units))
}

// activeRound is the round being practised and where it lies; it is false for
// free practice, a finished round, and a round whose start is gone from the
// transcript.
func (a *app) activeRound() (*study.Round, roundSpan, bool) {
	item := a.item()
	if item == nil || item.Session.Round == nil || item.Session.Round.Done {
		return nil, roundSpan{}, false
	}
	return a.roundSpanOf(item.Session.Round)
}

// roundSpanOf places a round, finished or not, among the sentences.
func (a *app) roundSpanOf(r *study.Round) (*study.Round, roundSpan, bool) {
	span, ok := roundSpanIn(a.item().Episode.Segments, a.sentenceUnits(), r, a.index())
	if !ok {
		return nil, roundSpan{}, false
	}
	return r, span, true
}

// atRoundEnd says that the learner is on the last sentence of the round, where
// going on ends it.
func (a *app) atRoundEnd() bool {
	_, span, ok := a.activeRound()
	return ok && span.cur == span.last
}

// roundSize is the length of the round the learner last chose.
func (a *app) roundSize() int { return study.RoundSizeOf(a.prefs.RoundSize) }

// startRound begins a round of size sentences (nextRound says where) and
// remembers the size as the one the learner chose. It plays the first
// sentence when play is set.
func (a *app) startRound(size int, play bool) {
	size = study.RoundSizeOf(size)
	if a.prefs.RoundSize != size {
		a.prefs.RoundSize = size
		a.savePreferences()
	}
	a.beginRound(size, play)
}

// beginRound begins a round of size sentences without remembering the size.
func (a *app) beginRound(size int, play bool) {
	item := a.item()
	units := a.sentenceUnits()
	if item == nil || len(units) == 0 {
		return
	}
	first, count := nextRound(item.Episode.Segments, units, item.Session.Round, a.index(), size)
	item.Session.Round = &study.Round{Start: item.Episode.Segments[units[first].First].ID, Size: count}
	a.practice.RoundEnd = false
	if first != max(0, unitIndexAt(units, a.index())) || play {
		a.seek(units[first].First, play)
	}
	a.persistPractice()
}

// endRound goes back to free practice. A round left half way is dropped and
// the learner stays on the sentence they are on. A finished round stays on
// record, so that the next one goes on after it: the cursor moves to the
// sentence after it, or stays on the last one of an episode that is done,
// from which the next round starts at the top.
func (a *app) endRound() {
	item := a.item()
	if item == nil {
		return
	}
	a.practice.RoundEnd = false
	r := item.Session.Round
	if r == nil || !r.Done {
		item.Session.Round = nil
		a.persistPractice()
		return
	}
	units := a.sentenceUnits()
	if _, span, ok := a.roundSpanOf(r); ok && span.cur == span.last && span.last+1 < len(units) {
		a.seek(units[span.last+1].First, false)
	}
	a.persistPractice()
}

// returnToRound goes back to the first sentence of the round being practised.
func (a *app) returnToRound() {
	if _, span, ok := a.activeRound(); ok {
		a.seek(a.sentenceUnits()[span.first].First, false)
		a.persistPractice()
	}
}

// completeRound stops at the end of the round and shows what it came to. The
// round is counted apart from the whole episode, which is counted too when the
// round reached its last sentence.
func (a *app) completeRound() {
	item := a.item()
	r, span, ok := a.activeRound()
	if !ok {
		return
	}
	units := a.sentenceUnits()
	r.Done = true
	item.Session.Rounds++
	if span.last == len(units)-1 && item.Episode.Pending == nil {
		item.Session.Finishes++
	}
	if a.player != nil {
		a.player.Pause()
	}
	a.playWhenReady = false
	a.practice.RoundEnd = true
	a.practice.Finished = false
	a.persistPractice()
}

// stopRoundPlayback follows the playback through the sentences of the round:
// it marks those played through, and ends a round of the watching mode when
// the playback has gone through its last sentence, or the media has come to
// its end. The practice modes stop at each sentence anyway, and the learner
// goes on from there.
func (a *app) stopRoundPlayback(position float64, ended bool) {
	item := a.item()
	if item.Session.Loop {
		return
	}
	_, span, ok := a.activeRound()
	if !ok || !span.inside() {
		return
	}
	units := a.sentenceUnits()
	segments := item.Episode.Segments
	played := func(u study.PracticeUnit) bool { return ended || position >= segments[u.Last].End }
	for i := span.cur; i <= span.last && played(units[i]); i++ {
		a.noteRoundHeard(units[i].Segment.ID)
	}
	if item.Session.Mode == study.Watch && played(units[span.last]) {
		a.completeRound()
	}
}

// roundUnit is the index of the sentence a sentence ID belongs to, whichever
// of its subtitle blocks or its whole it names, or -1.
func (a *app) roundUnit(id string) int {
	units := a.sentenceUnits()
	if i := unitIndexAt(units, a.blockIndex(id)); i >= 0 {
		return i
	}
	for i, u := range units {
		if u.Segment.ID == id {
			return i
		}
	}
	return -1
}

// inRound says that the sentence belongs to the round being practised, wherever
// the learner is now.
func (a *app) inRound(id string) (*study.Round, bool) {
	r, span, ok := a.activeRound()
	if !ok {
		return nil, false
	}
	i := a.roundUnit(id)
	return r, i >= span.first && i <= span.last
}

// noteRoundAnswer records how the first answer to a sentence went. Only the
// sentences of the round count.
func (a *app) noteRoundAnswer(segmentID string, independent bool) {
	if r, ok := a.inRound(segmentID); ok {
		r.Note(segmentID, independent)
	}
}

// noteRoundLooked records that the original of a sentence was shown, so that
// no answer to it counts as independent for the round.
func (a *app) noteRoundLooked(segmentID string) {
	if r, ok := a.inRound(segmentID); ok {
		r.NoteLooked(segmentID)
	}
}

// noteRoundHeard records that a sentence was played through.
func (a *app) noteRoundHeard(segmentID string) {
	if r, ok := a.inRound(segmentID); ok {
		r.NoteHeard(segmentID)
	}
	if item := a.item(); item != nil && item.Session.Mode == study.Watch {
		a.recordOutcomeUnit(outcomepkg.KindListen, segmentID, "", false)
	}
}

// noteRoundReview records that a sentence went into review, or out of it. A
// sentence that was in review already is not counted as added.
func (a *app) noteRoundReview(segmentID string, added bool) {
	if r, ok := a.inRound(segmentID); ok {
		r.NoteAdded(segmentID, added)
	}
}

// roundStatus is what the study page says of the round: where the learner is
// in it and in the episode.
func (a *app) roundStatus() string {
	_, span, ok := a.activeRound()
	if !ok {
		return ""
	}
	r := a.item().Session.Round
	if !span.inside() {
		return fmt.Sprintf("本轮 %d 句 · 已离开本轮", r.Size)
	}
	return fmt.Sprintf("本轮 %d / %d 句 · 全篇第 %d 句", span.cur-span.first+1, span.last-span.first+1, span.cur+1)
}

// roundChip is what the round menu shows at all times: the sentence of the
// round the learner is on, short enough to leave the title its room.
func (a *app) roundChip() string {
	if a.practice.RoundEnd {
		return "本轮已完成"
	}
	_, span, ok := a.activeRound()
	switch {
	case !ok:
		return "本轮练习"
	case !span.inside():
		return "已离开本轮"
	}
	return fmt.Sprintf("本轮 %d / %d", span.cur-span.first+1, span.last-span.first+1)
}

// roundRange says where the round lies in the episode: the sentence the
// learner is on and the sentences the round covers.
func (a *app) roundRange() string {
	_, span, ok := a.activeRound()
	if !ok {
		return ""
	}
	return fmt.Sprintf("全篇第 %d 句 · 本轮第 %d–%d 句", span.cur+1, span.first+1, span.last+1)
}

// roundMenu is the compact gray pill shown only while a round is active (or
// just finished), keeping the learner's place in view without crowding the top
// bar with a "本轮练习" picker before a round begins. Starting a round lives
// in the 更多 menu (or automatically from Home / First Lesson).
func (a *app) roundMenu(c *ui.Context) {
	units := a.sentenceUnits()
	if len(units) == 0 {
		return
	}
	status := a.roundStatus()
	if status == "" && !a.practice.RoundEnd {
		return
	}
	chip := a.roundChip()
	b := ui.ButtonBase(c.Key("round-menu")).Label(chip).Height(28).Padding(0, space2+2).Gap(space1 + 2).Radius(vibrantPillRadius()).TextColor(ink).Shrink(0).Transition(practiceSwap)
	if vibrantOn {
		applyVibrantSecondary(b, b.Hovered(), b.Pressed())
		pressFeedback(b, b.Pressed())
	} else {
		b.Background(well)
		if b.Hovered() {
			b.Background(pressed)
		}
		if b.Pressed() {
			b.Background(mix(pressed, ink, .08))
		}
	}
	b.Children(func() {
		ui.Text(c, chip).FontSize(fontSmall).SingleLine()
		chev := ui.Icon(c, icons["chevron-down"]).Size(13, 13)
		if !vibrantOn {
			chev.TextColor(muted)
		}
	})
	a.attachRoundMenu(b, status)
}

func (a *app) attachRoundMenu(b ui.Element, status string) {
	if status != "" {
		b.Label(status).Tooltip(status)
	}
	if a.practice.RoundEnd {
		b.Disabled(true)
		return
	}
	b.PopoverMenuButton(func(m *ui.Menu) {
		if status == "" {
			for _, size := range study.RoundSizes {
				if m.Item(fmt.Sprintf("练 %d 句", size)).Radio(a.roundSize() == size).Chosen() {
					a.startRound(size, true)
				}
			}
			return
		}
		m.Item(a.roundRange()).Disabled(true)
		m.Separator()
		if _, span, ok := a.activeRound(); ok && !span.inside() && m.Item("回到本轮").Chosen() {
			a.returnToRound()
		}
		if m.Item("结束本轮").Chosen() {
			a.endRound()
		}
	})
}

// roundNext says where the next round begins and what the one button of the
// finished round is called, from the sentences that are left.
type roundNext struct {
	// line is where the next round starts, and action what the button does.
	line, action string
	// begin is set when the button begins a round, and not when it only goes
	// back to playing.
	begin bool
	count int
}

// roundNextOf plans what follows a round that ended at the sentence span.last:
// the sentences left, the end of the episode, or subtitles still to come.
func (a *app) roundNextOf(r *study.Round, span roundSpan) roundNext {
	item := a.item()
	units := a.sentenceUnits()
	first, count := nextRound(item.Episode.Segments, units, r, a.index(), a.roundSize())
	left := len(units) - (span.last + 1)
	switch {
	case left <= 0 && item.Episode.Pending != nil, span.last < len(units) && units[span.last].GapAfter:
		return roundNext{line: "后续字幕准备中", action: "返回播放"}
	case left <= 0:
		return roundNext{line: "已到本集末尾 · 下次从第 1 句开始", action: fmt.Sprintf("从头练 %d 句", count), begin: true, count: count}
	case left < a.roundSize():
		return roundNext{line: fmt.Sprintf("下一轮是本集最后 %d 句", count), action: fmt.Sprintf("练完剩余 %d 句", count), begin: true, count: count}
	}
	return roundNext{line: fmt.Sprintf("下次从第 %d 句开始", first+1), action: fmt.Sprintf("接着练 %d 句", count), begin: true, count: count}
}

// completionCard keeps the same finish state in practice and review.
func completionCard(c *ui.Context, body func()) {
	card := ui.Column(c.Key("round-complete")).FillWidth().MaxWidth(520).AlignSelf(ui.Center).Padding(space4, space5).Gap(space2).AlignItems(ui.Center).Radius(radiusCard)
	switch {
	case branded && appDark:
		card.Background(accentSoft).Border(1, withAlpha(accent, .28))
	case branded:
		card.Background(accentSoft).Shadow(0, 1, 2, 0, shadowOf(.05)).Shadow(0, 8, 24, 0, shadowOf(.05))
	default:
		softCard(card)
	}
	card.Children(func() {
		ui.Row(c.Key("round-complete-head")).Gap(space2).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Box(c.Key("round-badge")).Size(28, 28).Radius(14).Background(accent).Center().Children(func() {
				ui.Icon(c, icons["check"]).Size(16, 16).TextColor(onAccent)
			})
			ui.Text(c, "本轮完成").FontSize(fontHeading).Bold().SingleLine()
		})
		body()
	})
}

func completionActions(c *ui.Context, actions func()) {
	ui.Row(c.Key("round-completion-actions")).FillWidth().Margin(space2, 0, space1, 0).Wrap().Gap(space3).Justify(ui.Center).AlignItems(ui.Center).Children(actions)
}

// roundCompletion is the task area when a round is done: what it came to,
// where the next one begins, and the one button that goes on, named for what
// it does. The other button goes back to free practice from the sentence the
// next round would begin on.
func (a *app) roundCompletion(c *ui.Context) {
	item := a.item()
	r := item.Session.Round
	if r == nil {
		return
	}
	_, span, ok := a.roundSpanOf(r)
	render := completionCard
	if vibrantOn && a.practice.RoundEnd {
		render = roundResultCard
	}
	render(c, func() {
		ui.Text(c, r.Summary().Text(r.Size)).FillWidth().FontSize(fontBody).TextAlign(ui.Center)
		if !ok {
			return
		}
		if vibrantOn && a.practice.RoundEnd {
			summary := r.Summary()
			ui.Box(c).FillWidth().MaxWidth(460).Height(20).Radius(999).LinearGradient(vibrantTealBlueGrad(180))
			ui.Row(c).Gap(12).Children(func() {
				for _, stat := range []struct {
					label string
					value int
					color ui.Color
				}{
					{"本轮句子", r.Size, ui.Hex("#047857")}, {"独立写对", summary.Independent, ui.Hex("#AD460A")}, {"加入复习", summary.Added, accentFg},
				} {
					fg := stat.color
					if appDark {
						fg = ink
					}
					ui.Column(c).Width(108).Height(72).Gap(4).Radius(16).Center().Background(withAlpha(stat.color, .13)).Children(func() {
						ui.Text(c, fmt.Sprint(stat.value)).FontSize(22).Bold().TextColor(fg)
						ui.Text(c, stat.label).FontSize(12).Bold()
					})
				}
			})
		} else {
			roundMarks(c, r.Size+1, r.Size)
		}
		next := a.roundNextOf(r, span)
		caption(c, fmt.Sprintf("本轮第 %d–%d 句 · %s", span.first+1, span.last+1, next.line)).FillWidth().TextAlign(ui.Center)
		completionActions(c, func() {
			if next.begin {
				if button(c, "round-again", next.action, "play", primaryButton).MinWidth(120).Height(heightLarge).FontSize(fontBody).Disabled(!a.mediaReady()).Clicked() {
					a.beginRound(a.roundSize(), true)
				}
				if button(c, "round-finish", "自由练习", "", secondaryButton).MinWidth(104).Height(heightLarge).FontSize(fontBody).Clicked() {
					a.endRound()
				}
				return
			}
			if button(c, "round-finish", next.action, "play", primaryButton).MinWidth(120).Height(heightLarge).FontSize(fontBody).Clicked() {
				a.endRound()
			}
		})
	})
}

// nextLabel is the label of a button that goes on to the next sentence: on the
// last sentence of a round it finishes the round instead.
func (a *app) nextLabel(label string) string {
	switch {
	case a.atRoundEnd():
		return "完成本轮"
	case a.atEpisodeEnd():
		return "完成本集"
	}
	return label
}

// nextIcon pairs with nextLabel: a check mark when finishing a round or
// episode, and the next transport glyph when advancing to another sentence.
func (a *app) nextIcon() string {
	if a.atRoundEnd() || a.atEpisodeEnd() {
		return "check"
	}
	return "next"
}

// atEpisodeEnd says that the learner is on the last sentence of the episode,
// where going on ends it.
func (a *app) atEpisodeEnd() bool {
	_, last := a.sentenceBounds()
	units := a.practiceUnits()
	return len(units) > 0 && units[len(units)-1].Last <= last
}

// vibrantRoundResult keeps the completion actions available even on short windows.
func (a *app) vibrantRoundResult(c *ui.Context) {
	_, height := c.Size()
	ui.Column(c.Key("round-result")).FillWidth().Grow(1).MaxWidth(680).AlignSelf(ui.Center).DragWindow().Children(func() {
		WindowChrome(c.Key("round-result-toolbar"), studyChrome, func() {
			subpageHeaderRow(c, "round-result-row", func() {
				a.studyBackButton(c)
				ui.Text(c, "本轮练习结算").FontSize(fontTitle).Bold().SingleLine()
			}, nil, func() {
				button(c, "result-subtitles", "查看字幕", "captions", secondaryButton).OnClick(func() {
					a.practice.RoundEnd = false
					a.sidebarTab = tabSentences
				})
				button(c, "result-done", "本轮已完成", "check", secondaryButton).Disabled(true)
			})
		})
		ui.Scroll(c.Key("round-result-scroll")).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Padding(max(24, (height-696)/2), 0, space5, 0).AlignItems(ui.Center).Children(func() { a.roundCompletion(c) })
		})
	})
}

func roundResultCard(c *ui.Context, body func()) {
	ui.Column(c.Key("round-complete")).FillWidth().MaxWidth(680).MinHeight(520).Padding(48, 60).Gap(20).AlignItems(ui.Center).Justify(ui.Center).Background(surface).Radius(28).Border(2, accent).Shadow(0, 18, 38, 0, withAlpha(vibrantRose, .15)).Children(func() {
		ui.Box(c).Size(76, 76).Radius(38).LinearGradient(vibrantMintGrad(135)).Center().Children(func() { ui.Icon(c, icons["check"]).Size(34, 34).TextColor(ui.Hex("#FFFFFF")) })
		ui.Text(c, "本轮完成").FontSize(32).Bold()
		body()
	})
}
