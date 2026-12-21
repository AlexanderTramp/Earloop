package desktop

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"earloop/internal/library"
	outcomepkg "earloop/internal/outcome"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

const reviewBatchSize = 5

type reviewState struct {
	cards        []study.SentenceReview // most recent activity first
	open         bool
	from         page // the page the round was opened in
	round, daily *reviewRound
	words        *wordRound // a round of word review, instead of round
	wordBatch    *wordBatch // the round of word review started today
	list         ui.ListState
	filter       int  // index into reviewFilters
	rulesOpen    bool // the schedule rules on the list are unfolded
}

type reviewRound struct {
	keys                                  []study.ReviewKey
	index, day                            int
	daily, coaching, hidePrompt, assisted bool
	answer                                string
	before, grade                         *study.Grade
	revealed, independent                 bool
	audio                                 reviewAudio
	outcome                               reviewTally
	slots                                 dictationSlots // the boxes of the answer
	// answered is set once the sentence's answer, or its original, is saved,
	// and counts the sentence in the progress; serial numbers the results
	// shown, so each plays its feedback once; resultAt is when the view first
	// showed the latest one.
	answered bool
	serial   int
	resultAt time.Time
	// celebrate is set once, when the round ends with something to show, and
	// celebrateAt is when the view first showed it.
	celebrate   bool
	celebrateAt time.Time
	celebrated  bool
}

// reviewTally counts what the independent answers of a round led to.
type reviewTally struct {
	mastered, retest, hard int
	// corrected counts the words missed last time that were written right.
	corrected int
}

func (t *reviewTally) add(status study.ReviewStatus) {
	switch status {
	case study.ReviewDone:
		t.mastered++
	case study.ReviewHard:
		t.hard++
	default:
		t.retest++
	}
}

func (r *reviewRound) key() study.ReviewKey {
	return r.keys[r.index]
}

func (r *reviewRound) finished() bool { return r.index == len(r.keys) }

func (a *app) loadReviews() {
	cards, err := a.store.SentenceReviews()
	if err != nil {
		a.reportError("读取错句失败：" + err.Error())
		return
	}
	a.review.cards = cards
	a.maybeInjectMockReviews()
	a.sortReviews()
}

func (a *app) sortReviews() {
	slices.SortFunc(a.review.cards, func(left, right study.SentenceReview) int {
		return cmp.Or(cmp.Compare(right.Activity, left.Activity), cmp.Compare(left.EpisodeID, right.EpisodeID), cmp.Compare(left.Version, right.Version), cmp.Compare(left.SegmentID, right.SegmentID))
	})
}

func (a *app) reviewCard(key study.ReviewKey) (study.SentenceReview, bool) {
	for _, card := range a.review.cards {
		if card.ReviewKey == key {
			return card, true
		}
	}
	return study.SentenceReview{}, false
}

func (a *app) saveReviews(cards []study.SentenceReview, attempt *library.Attempt) bool {
	if err := a.store.SaveReviews(cards, attempt); err != nil {
		a.reportError("保存复习记录失败：" + err.Error())
		return false
	}
	for _, card := range cards {
		index := slices.IndexFunc(a.review.cards, func(old study.SentenceReview) bool { return old.ReviewKey == card.ReviewKey })
		if item := a.item(); item != nil && card.EpisodeID == item.Episode.ID {
			wasIn := index >= 0 && inReview(a.review.cards[index].Status)
			switch {
			case !inReview(card.Status):
				a.noteRoundReview(card.SegmentID, false)
			case !wasIn:
				a.noteRoundReview(card.SegmentID, true)
			}
		}
		if index >= 0 {
			a.review.cards[index] = card
		} else {
			a.review.cards = append(a.review.cards, card)
		}
	}
	if len(cards) > 0 {
		a.sortReviews()
	}
	return true
}

// inReview says that a card with this status is waiting to be reviewed.
func inReview(status study.ReviewStatus) bool {
	return status == study.ReviewPending || status == study.ReviewHard
}

func (a *app) currentReviewCard() study.SentenceReview {
	ep, prompt := a.item().Episode, a.segment()
	key := study.ReviewKey{EpisodeID: ep.ID, Version: ep.TranscriptVersion, SegmentID: prompt.ID}
	if card, ok := a.reviewCard(key); ok {
		return card
	}
	var ids []string
	if unit, ok := a.practiceUnitAt(a.index()); ok && unit.First != unit.Last {
		ids = a.exerciseSourceIDs(prompt.ID)
	}
	return study.SentenceReview{ReviewKey: key, Prompt: reviewPromptSnapshot(prompt), SourceIDs: ids}
}

func reviewPromptSnapshot(prompt study.Segment) study.Segment {
	return study.Segment{ID: prompt.ID, Text: prompt.Text, Start: prompt.Start, End: prompt.End}
}

func (a *app) saveStudyAttempt(card study.SentenceReview, grade study.Grade) bool {
	now := time.Now()
	attempt := reviewAttempt(card, a.answer, grade, "")
	switch {
	case !grade.Passed() && grade.Expected > 0 && card.Prompt.End > card.Prompt.Start && (card.Status == "" || card.Status == study.ReviewDone):
		card.Baseline = &grade
		card.Schedule(now)
	case card.Status == study.ReviewPending && card.Baseline == nil && !grade.Passed():
		card.Baseline = &grade
	case card.Ready(study.ReviewDay(now)):
	default:
		return a.saveReviews(nil, &attempt)
	}
	card.Seen = study.ReviewDay(now)
	return a.saveReviews([]study.SentenceReview{card}, &attempt)
}

func reviewAttempt(card study.SentenceReview, answer string, grade study.Grade, result string) library.Attempt {
	return library.Attempt{EpisodeID: card.EpisodeID, Version: card.Version, SegmentID: card.SegmentID, SourceIDs: card.SourceIDs, Answer: answer, Grade: grade, ReviewResult: result}
}

func (a *app) revealStudyAnswer() {
	card := a.currentReviewCard()
	day := study.ReviewDay(time.Now())
	if card.Ready(day) {
		card.Seen = day
		if !a.saveReviews([]study.SentenceReview{card}, nil) {
			return
		}
	}
	// Looking before answering means the answer is not independent.
	a.noteRoundLooked(a.segment().ID)
	if a.grade == nil {
		a.noteRoundAnswer(a.segment().ID, false)
	}
	if !a.revealed {
		a.newResult()
	}
	a.revealed = true
}

func (a *app) reviewEpisode(key study.ReviewKey) (int, bool) {
	for i := range a.items {
		ep := &a.items[i].Episode
		if ep.ID == key.EpisodeID {
			return i, ep.TranscriptVersion == key.Version
		}
	}
	return -1, false
}

func (a *app) dailyReviewKeys(day int) []study.ReviewKey {
	if daily := a.review.daily; daily != nil && daily.day == day && !daily.finished() {
		return daily.keys[daily.index:]
	}
	var keys []study.ReviewKey
	for _, card := range a.review.cards {
		if !card.Ready(day) {
			continue
		}
		if _, valid := a.reviewEpisode(card.ReviewKey); valid {
			keys = append(keys, card.ReviewKey)
			if len(keys) == reviewBatchSize {
				break
			}
		}
	}
	return keys
}

// episodeReviewKeys lists the pending mistakes of the open episode, in the
// order they were heard.
func (a *app) episodeReviewKeys() []study.ReviewKey {
	ep := a.item().Episode
	var cards []study.SentenceReview
	for _, card := range a.review.cards {
		if card.EpisodeID == ep.ID && card.Version == ep.TranscriptVersion && card.Status == study.ReviewPending {
			cards = append(cards, card)
		}
	}
	slices.SortStableFunc(cards, func(left, right study.SentenceReview) int { return cmp.Compare(left.Prompt.Start, right.Prompt.Start) })
	var keys []study.ReviewKey
	for _, card := range cards {
		keys = append(keys, card.ReviewKey)
	}
	return keys
}

func (a *app) importReviewMistakes() {
	attempts, err := a.store.UnqueuedMistakes()
	if err != nil {
		a.reportError("读取旧听写失败：" + err.Error())
		return
	}
	now := time.Now()
	var cards []study.SentenceReview
	for _, attempt := range attempts {
		key := study.ReviewKey{EpisodeID: attempt.EpisodeID, Version: attempt.Version, SegmentID: attempt.SegmentID}
		if i, valid := a.reviewEpisode(key); valid {
			if prompt, ok := study.ReviewPrompt(a.items[i].Episode, key, attempt.SourceIDs); ok {
				card := study.SentenceReview{ReviewKey: key, Prompt: reviewPromptSnapshot(prompt), SourceIDs: attempt.SourceIDs, Baseline: &attempt.Grade}
				card.Schedule(now)
				cards = append(cards, card)
			}
		}
	}
	if len(cards) == 0 {
		a.notice = "没有可以加入复习的旧错句。"
	} else if a.saveReviews(cards, nil) {
		a.notice = fmt.Sprintf("已加入 %d 句旧错句，明天可复测。", len(cards))
	}
}

// reviewing reports whether the sentence is in the review queue, waiting or hard.
func (a *app) reviewing(key study.ReviewKey) bool {
	card, found := a.reviewCard(key)
	return found && (card.Status == study.ReviewPending || card.Status == study.ReviewHard)
}

// addSentenceReview puts a sentence of the episode in the review queue, to be
// heard tomorrow, as when the learner adds it from the study page.
func (a *app) addSentenceReview(ep study.Episode, seg study.Segment) {
	key := study.ReviewKey{EpisodeID: ep.ID, Version: ep.TranscriptVersion, SegmentID: seg.ID}
	prompt, ok := study.ReviewPrompt(ep, key, nil)
	if !ok {
		a.notice = "这一句现在不能加入复习。"
		return
	}
	card, _ := a.reviewCard(key)
	card.ReviewKey, card.Prompt = key, reviewPromptSnapshot(prompt)
	card.Manual, card.HardRetest, card.StuckDays = true, false, 0
	card.Schedule(time.Now())
	if a.saveReviews([]study.SentenceReview{card}, nil) {
		a.notice = "已加入复习，明天听写这句。"
	}
}

// removeSentenceReview takes a sentence out of the review queue.
func (a *app) removeSentenceReview(key study.ReviewKey) {
	if card, found := a.reviewCard(key); found {
		card.Status = study.ReviewRemoved
		a.saveReviews([]study.SentenceReview{card}, nil)
	}
}

func (a *app) showReview() {
	a.finishAudioSeek(false)
	a.stopWordAudio()
	if a.shadow.stage == shadowDone {
		a.stopPlayback()
	} else {
		a.resetShadow()
	}
	if a.player != nil {
		a.player.Pause()
	}
	a.playWhenReady = false
	a.review.open, a.review.from = true, a.page
}

func (a *app) closeReview() {
	if r := a.review.round; r != nil {
		r.audio.close()
		if r.daily && r.revealed {
			r.advance()
		}
	}
	if a.review.words != nil {
		a.stopWordAudio()
		a.review.words.releasePronunciation()
	}
	a.review.round, a.review.words = nil, nil
	a.review.open = false
}

func (a *app) startReview(keys []study.ReviewKey, daily, coaching bool) {
	if len(keys) == 0 {
		return
	}
	day := study.ReviewDay(time.Now())
	round := &reviewRound{keys: keys, day: day, daily: daily, coaching: coaching}
	if daily {
		if previous := a.review.daily; previous != nil && previous.day == day && !previous.finished() {
			round = previous
		} else {
			a.review.daily = round
		}
	}
	a.showReview()
	a.review.round = round
	a.openReviewAudio(round)
}

func (a *app) nextReview() {
	r := a.review.round
	r.advance()
	if !r.finished() {
		a.openReviewAudio(r)
		return
	}
	a.celebrateRound(r)
}

// celebrateRound marks the end of a round that came to something: a sentence
// mastered or a word put right. It cues the round's sound and sets the
// fireworks once, and says nothing of a round that came to nothing.
func (a *app) celebrateRound(r *reviewRound) {
	if r.celebrated || r.outcome.mastered == 0 && r.outcome.corrected == 0 {
		return
	}
	r.celebrated, r.celebrate = true, true
	a.resultCue(soundRoundDone)
}

func (r *reviewRound) advance() {
	r.audio.close()
	r.index++
	r.answer, r.before, r.grade = "", nil, nil
	r.revealed, r.independent, r.answered = false, false, false
	r.coaching, r.hidePrompt, r.assisted = false, false, false
}

func (a *app) finishReviewAnswer(card study.SentenceReview, reveal bool) {
	r := a.review.round
	if r.revealed {
		// The sentence is checked: a second click does not check it again.
		return
	}
	now := time.Now()
	day := study.ReviewDay(now)
	isDaily := r.daily && !r.coaching && !r.assisted && card.Ready(day)
	before := card.Baseline
	first := !r.coaching && !r.assisted
	var grade *study.Grade
	var attempt *library.Attempt
	if !reveal {
		result := study.GradeDictation(card.Prompt.Text, r.answer)
		if result.Limited || result.Expected == 0 {
			a.reportError("这句话或答案无法评分，请缩短答案或跳过。")
			return
		}
		grade = &result
		kind := "practice"
		if isDaily {
			kind = "independent"
		}
		saved := reviewAttempt(card, r.answer, result, kind)
		attempt = &saved
	} else if isDaily {
		saved := reviewAttempt(card, "", study.Grade{}, "revealed")
		attempt = &saved
	}
	if isDaily {
		card.FinishDaily(now, grade)
		r.outcome.add(card.Status)
	} else {
		card.Seen = day
	}
	if !a.saveReviews([]study.SentenceReview{card}, attempt) {
		return
	}
	if !reveal && grade != nil {
		title := a.episodeTitleFor(card.EpisodeID)
		independence := outcomepkg.IndependenceAssisted
		if isDaily {
			independence = outcomepkg.IndependenceIndependent
		}
		a.recordOutcome(outcomepkg.Event{
			Kind: outcomepkg.KindReview, EpisodeID: card.EpisodeID, Version: card.Version,
			UnitID: card.SegmentID, EpisodeTitle: title, Independence: independence, Correct: grade.Passed(),
		})
	}
	r.audio.pause()
	r.before, r.grade, r.revealed, r.answered = before, grade, true, true
	r.assisted, r.independent = true, isDaily
	r.serial++
	r.resultAt = time.Time{}
	res := reviewResultOf(r, card)
	if first {
		r.outcome.corrected += len(res.recovered)
	}
	switch res.kind {
	case resultMastered:
		a.resultCue(soundMastered)
	case resultPassed:
		a.resultCue(soundCorrect)
	case resultMissed:
		a.resultCue(soundMissed)
	}
}
