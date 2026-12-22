package desktop

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// longRoundApp is the study fixture with twelve sentences of two seconds, so
// that a round of five has sentences before and after it.
func longRoundApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := studyApp(t)
	segments := make([]study.Segment, 12)
	for i := range segments {
		segments[i] = study.Segment{ID: fmt.Sprint(i + 1), Start: float64(2 * i), End: float64(2 * (i + 1)), Text: fmt.Sprintf("Sentence number %d keeps its own ending.", i+1)}
	}
	item := a.item()
	item.Episode.Segments, item.Episode.TranscriptVersion = segments, "long-v1"
	if err := a.store.SaveEpisode(item.Episode); err != nil {
		t.Fatal(err)
	}
	a.invalidatePracticeUnits()
	if n := len(a.sentenceUnits()); n != 12 {
		t.Fatalf("the fixture has %d sentences, want 12", n)
	}
	a.seek(0, false)
	a.persistPractice()
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt
}

// reopen saves the session and reads the library again, as a restart does.
func reopen(t *testing.T, a *app) {
	t.Helper()
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	items, err := a.store.List()
	if err != nil {
		t.Fatal(err)
	}
	a.items = items
}

// playUntil lets the player run in steps of the virtual clock until done.
func playUntil(tt *ui.Tester, limit time.Duration, done func() bool) {
	playSteps(tt, 100*time.Millisecond, limit, done)
}

// playSteps is playUntil with steps of the given length.
func playSteps(tt *ui.Tester, step, limit time.Duration, done func() bool) {
	for waited := time.Duration(0); waited < limit && !done(); waited += step {
		tt.Advance(step)
		tt.Frame()
	}
}

// Playing to the natural end of the media ends the round once, whether the
// last subtitle ends with the media or a little after it, and a pause does not.
func TestRoundEndsOnceWhenTheMediaPlaysToItsEnd(t *testing.T) {
	for _, tail := range []float64{27, 27.5} {
		a, tt := roundApp(t)
		a.item().Episode.Segments[4].End = tail
		a.invalidatePracticeUnits()
		a.startRound(5, true)
		// Play the last sentence through, from a little before it.
		a.player.Seek(23 * time.Second)
		playSteps(tt, 500*time.Millisecond, 12*time.Second, func() bool { return a.practice.RoundEnd })
		session := a.item().Session
		if !a.practice.RoundEnd || session.Rounds != 1 || session.Finishes != 1 || a.player.Playing() {
			t.Fatalf("tail %v: the round did not end with the media: %+v playing=%v", tail, session, a.player.Playing())
		}
		tt.Advance(5 * time.Second)
		tt.Frame()
		if a.item().Session.Rounds != 1 || a.item().Session.Finishes != 1 {
			t.Fatalf("tail %v: the end was counted again: %+v", tail, a.item().Session)
		}
		if !tt.HasText("本轮完成") || !tt.HasText("听完 4 句") {
			t.Fatalf("tail %v: the summary is missing: %v", tail, tt.Texts())
		}
	}
}

// The player runs in real time while the tester's clock is virtual, and a
// frame of a playing page costs seconds under the race detector. The pause
// therefore comes right after the play, with no frame between, and the test
// never lets the wall clock carry the media near its end by itself.
func TestRoundDoesNotEndWhenThePlaybackIsPaused(t *testing.T) {
	a, tt := roundApp(t)
	a.startRound(5, true)
	a.player.Pause()
	playSteps(tt, 500*time.Millisecond, 3*time.Second, func() bool { return false })
	if a.practice.RoundEnd || a.item().Session.Rounds != 0 {
		t.Fatal("a pause in the middle of the round must not end it")
	}

	// Paused in the last sentence, short of the end of the media.
	a.player.Seek(26500 * time.Millisecond)
	a.player.Play()
	a.player.Pause()
	playSteps(tt, 500*time.Millisecond, 2*time.Second, func() bool { return false })
	if a.practice.RoundEnd || a.item().Session.Rounds != 0 {
		t.Fatalf("a pause just before the end must not end the round: position %v", a.player.Position())
	}

	a.player.Play()
	playSteps(tt, 500*time.Millisecond, 5*time.Second, func() bool { return a.practice.RoundEnd })
	if !a.practice.RoundEnd || a.item().Session.Rounds != 1 {
		t.Fatalf("playing on to the end must end it once: %+v", a.item().Session)
	}
}

// A round says how many of its sentences were played through, not how many it
// holds, when some were skipped.
func TestRoundSummaryCountsOnlySentencesPlayedThrough(t *testing.T) {
	a, tt := roundApp(t)
	a.startRound(5, true)
	// The first sentence of the round (4 s to 9 s) plays; the rest are skipped.
	playUntil(tt, 10*time.Second, func() bool { return a.player.Position() > 10*time.Second })
	a.player.Pause()
	a.seek(4, false)
	a.advanceSentence(false)
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("听了 1 / 4 句") || tt.HasText("听完 4 句") {
		t.Fatalf("the summary overstates what was heard: %v", tt.Texts())
	}
}

// Ending a finished round goes on after it, and a round left half way does not
// move the cursor; both survive a restart and the end of the episode.
func TestEndingAFinishedRoundContinuesAfterIt(t *testing.T) {
	a, tt := longRoundApp(t)
	a.startRound(5, false)
	a.seek(4, false)
	a.advanceSentence(false)
	tt.Advance(time.Second)
	tt.Frame()
	studyClick(t, tt, "自由练习")
	tt.Frame()
	if r := a.item().Session.Round; r == nil || !r.Done || a.practice.RoundEnd || a.index() != 5 {
		t.Fatalf("a finished round stays on record and the cursor moves on: %+v at %d", a.item().Session.Round, a.index())
	}

	reopen(t, a)
	if r := a.item().Session.Round; r == nil || !r.Done || a.item().Session.SegmentID != "6" {
		t.Fatalf("the finished round was not saved: %+v", a.item().Session)
	}
	a.page = pageHome
	tt.Frame()
	homeAction(t, tt, "从这里练 5 句")
	studyClick(t, tt, "从这里练 5 句")
	if r := a.item().Session.Round; a.page != pageStudy || r == nil || r.Done || r.Start != "6" || r.Size != 5 || a.index() != 5 {
		t.Fatalf("the next round must begin at the sentence after: %+v at %d", a.item().Session.Round, a.index())
	}

	// A round ended half way leaves the cursor and the next round where they are.
	a.seek(7, false)
	a.endRound()
	if a.item().Session.Round != nil || a.index() != 7 {
		t.Fatalf("a round dropped half way: %+v at %d", a.item().Session.Round, a.index())
	}
	a.startRound(5, false)
	if r := a.item().Session.Round; r.Start != "8" || r.Size != 5 {
		t.Fatalf("a new round begins on the sentence the learner is on: %+v", r)
	}

	// At the end of the episode the next round begins at the top.
	a.endRound()
	a.seek(10, false)
	a.startRound(5, false)
	if r := a.item().Session.Round; r.Start != "11" || r.Size != 2 {
		t.Fatalf("a round near the end is cut short: %+v", r)
	}
	a.seek(11, false)
	a.advanceSentence(false)
	if s := a.item().Session; s.Finishes != 1 || s.Rounds != 2 {
		t.Fatalf("counted %+v", s)
	}
	a.endRound()
	if a.index() != 11 || a.item().Session.Round == nil || !a.item().Session.Round.Done {
		t.Fatal("the end of the episode keeps the cursor and the record")
	}
	reopen(t, a)
	a.page = pageHome
	tt.Frame()
	homeAction(t, tt, "从头练 5 句")
	studyClick(t, tt, "从头练 5 句")
	if r := a.item().Session.Round; r == nil || r.Done || r.Start != "1" || r.Size != 5 || a.index() != 0 {
		t.Fatalf("after the last sentence a round begins at the top: %+v at %d", a.item().Session.Round, a.index())
	}
}

// The buttons that begin a round say how many sentences it can hold.
func TestRoundButtonsCountThePracticableSentences(t *testing.T) {
	a, tt := longRoundApp(t)
	a.seek(5, false)
	a.page = pageHome
	tt.Frame()
	homeAction(t, tt, "从这里练 7 句")
	a.page = pageStudy
	a.startRound(10, false)
	if r := a.item().Session.Round; r.Size != 7 {
		t.Fatalf("round %+v", r)
	}
	a.seek(11, false)
	a.advanceSentence(false)
	tt.Advance(time.Second)
	tt.Frame()
	// Done at the end of the episode: the next round has all twelve to choose from.
	if !tt.HasText("从头练 10 句") {
		t.Fatalf("the next round button is wrong: %v", tt.Texts())
	}
}

// A finished round is left by going to another sentence, which brings the
// practice back and keeps what the round came to.
func TestSeekingAfterARoundRestoresPractice(t *testing.T) {
	for _, mode := range []study.Mode{study.Watch, study.Dictation} {
		for _, how := range []string{"字幕", "进度条"} {
			a, tt := roundApp(t)
			a.setMode(mode)
			a.startRound(5, false)
			a.completeRound()
			tt.Advance(time.Second)
			tt.Frame()
			if !tt.HasText("本轮完成") {
				t.Fatalf("%s %s: no summary", mode, how)
			}
			if how == "字幕" {
				if tt.HasText("查看字幕") {
					studyClick(t, tt, "查看字幕")
					settle(tt)
				}
				if _, ok := tt.AccessByRole(ui.RoleTab, "字幕"); ok {
					clickPanelTab(t, tt, "字幕")
				}
				studyClick(t, tt, "定位句子 3")
			} else {
				a.seekToPosition(10)
			}
			tt.Advance(time.Second)
			tt.Frame()
			session := a.item().Session
			if a.practice.RoundEnd || tt.HasText("本轮完成") || session.Round == nil || !session.Round.Done || session.Rounds != 1 {
				t.Fatalf("%s %s: the summary stays on show or the record is lost: %+v", mode, how, session)
			}
		}
	}
}

// An original that was shown and hidden again before the answer still makes
// the answer assisted, also after going to another sentence and back, or after
// a restart.
func TestFillAnswerAfterShowingTheOriginalIsNotIndependent(t *testing.T) {
	for _, method := range []int{fillByTyping, fillByChoice} {
		a, tt := roundApp(t)
		a.setMode(study.Dictation)
		a.listening.AnswerMode = method
		a.startRound(5, false)
		tt.Frame()
		answer := func() {
			seg := a.segment()
			attempt := a.fillAttempt(seg)
			blanks := study.FillBlanks(seg.Text)
			for i, blank := range blanks {
				attempt.Answers[i] = seg.Text[blank[0]:blank[1]]
			}
			a.submitFill(attempt, len(blanks))
		}

		first := a.segment().ID
		studyClick(t, tt, "查看原句")
		tt.Frame()
		studyClick(t, tt, "隐藏原句")
		tt.Frame()
		answer()
		if r := a.item().Session.Round; r.Independent[first] || !r.Assisted[first] {
			t.Fatalf("method %d: an answer after looking is not independent: %+v", method, r)
		}

		// Without looking the answer is independent.
		a.advanceSentence(false)
		second := a.segment().ID
		answer()
		if r := a.item().Session.Round; !r.Independent[second] {
			t.Fatalf("method %d: an answer without looking is independent: %+v", method, r)
		}

		// Looked at, left for the next sentence, and came back to, also after a restart.
		a.advanceSentence(false)
		third := a.segment().ID
		tt.Frame()
		studyClick(t, tt, "查看原句")
		tt.Frame()
		a.advanceSentence(false)
		a.seek(a.index()-1, false)
		reopen(t, a)
		a.listening.hideRevealedAnswers()
		tt.Frame()
		if a.segment().ID != third {
			t.Fatalf("method %d: back on %s, want %s", method, a.segment().ID, third)
		}
		answer()
		if r := a.item().Session.Round; r.Independent[third] || !r.Assisted[third] {
			t.Fatalf("method %d: the look must be remembered: %+v", method, r)
		}
	}
}

// Only the sentences of the round count: an answer or a review outside it does
// not, and a sentence that was in review already is not counted as added.
func TestRoundIgnoresAnswersAndReviewsOutsideIt(t *testing.T) {
	a, tt := longRoundApp(t)
	a.setMode(study.Dictation)

	// A sentence in review before the round.
	a.seek(4, false)
	card := a.currentReviewCard()
	card.Status, card.Due = study.ReviewPending, study.ReviewDay(time.Now())
	if !a.saveReviews([]study.SentenceReview{card}, nil) {
		t.Fatal("review not saved")
	}
	a.seek(0, false)
	a.startRound(5, false)
	tt.Frame()
	round := func() *study.Round { return a.item().Session.Round }

	// Outside the round: right and wrong answers.
	a.seek(8, false)
	a.answer = a.segment().Text
	a.gradeAnswer()
	a.seek(9, false)
	a.answer = "nothing like it"
	a.gradeAnswer()
	if r := round(); len(r.Independent)+len(r.Assisted)+len(r.Added) != 0 {
		t.Fatalf("answers outside the round were counted: %+v", r)
	}

	// The sentence that was in review: looked at and saved again.
	a.seek(4, false)
	a.revealStudyAnswer()
	card = a.currentReviewCard()
	card.Seen++
	a.saveReviews([]study.SentenceReview{card}, nil)
	if len(round().Added) != 0 {
		t.Fatalf("an update of an old review was counted as added: %+v", round())
	}

	// A new one in the round does count.
	a.seek(1, false)
	a.answer = "nothing like it"
	a.gradeAnswer()
	if r := round(); !r.Added["2"] || len(r.Added) != 1 {
		t.Fatalf("the review of a sentence in the round is lost: %+v", r)
	}
}

// A round the learner has left is gone back to from the home card, which
// names it, and is never dropped for a new one.
func TestHomeCardGoesBackToARoundTheLearnerLeft(t *testing.T) {
	a, tt := longRoundApp(t)
	a.setMode(study.Dictation)
	a.startRound(5, false)
	a.answer = a.segment().Text
	a.gradeAnswer()
	a.seek(8, false)
	start := a.item().Session.Round.Start
	a.page = pageHome
	tt.Frame()
	homeAction(t, tt, "回到本轮")
	studyClick(t, tt, "回到本轮")
	tt.Frame()
	r := a.item().Session.Round
	if a.page != pageStudy || r == nil || r.Start != start || len(r.Independent) != 1 || a.index() != 0 {
		t.Fatalf("the round was not gone back to: page %d, %+v at %d", a.page, r, a.index())
	}
	if !tt.HasText("本轮 1 / 5 句 · 全篇第 1 句") {
		t.Fatalf("the round does not say where it stands: %v", tt.Texts())
	}
}

func lessonJob(guid string) *importJob {
	return &importJob{show: library.Show{ID: "nce"}, item: library.ShowItem{GUID: guid, Title: "Lesson 1"}}
}

// lessonEpisode is an imported lesson of n sentences that shares the fixture's
// media.
func lessonEpisode(a *app, n int) study.Episode {
	segments := make([]study.Segment, n)
	for i := range segments {
		segments[i] = study.Segment{ID: fmt.Sprint(i + 1), Start: float64(4 * i), End: float64(4 * (i + 1)), Text: fmt.Sprintf("Lesson sentence number %d is here.", i+1)}
	}
	return study.Episode{ID: "nce-lesson-1", Title: "Lesson 1", MediaPath: a.items[0].Episode.MediaPath, TranscriptVersion: "nce-v1", Segments: segments}
}

// The first lesson starts its round only when the episode that was imported is
// the one open; a lesson that arrives behind something playing leaves it alone.
func TestFirstLessonNeverOverwritesWhatIsPlaying(t *testing.T) {
	a := studyApp(t)
	a.startRound(5, false)
	a.item().Session.Round.NoteLooked("keep")
	a.item().Session.Round.Note("2", true)
	a.player.Play()
	if !a.player.Playing() {
		t.Fatal("the fixture is not playing")
	}
	const guid = "nce:NCE1:1"
	a.firstLesson = guid
	job := lessonJob(guid)
	a.jobs = []*importJob{job}
	a.finishJob(job, outcome{episodes: []importedEpisode{{episode: lessonEpisode(a, 6), showID: "nce", guid: guid}}}, nil)
	item := a.item()
	if item == nil || item.Episode.ID != "synthetic-study" || item.Session.Round == nil || !item.Session.Round.Independent["2"] || !item.Session.Round.Looked["keep"] {
		t.Fatalf("the round that was going on was overwritten: %+v", item)
	}
	if a.firstLesson != "" {
		t.Fatal("the first lesson is still waiting")
	}
	for _, other := range a.items {
		if other.Episode.ID == "nce-lesson-1" && other.Session.Round != nil {
			t.Fatal("the lesson must wait in the library without a round")
		}
	}
}

func TestFirstLessonStartsARoundOnItsOwnEpisode(t *testing.T) {
	a := studyApp(t)
	a.player.Pause()
	const guid = "nce:NCE1:1"
	a.firstLesson = guid
	job := lessonJob(guid)
	a.opening = &opening{show: job.show, item: job.item, page: a.page}
	a.jobs = []*importJob{job}
	a.finishJob(job, outcome{episodes: []importedEpisode{{episode: lessonEpisode(a, 6), showID: "nce", guid: guid}}}, nil)
	item := a.item()
	if item == nil || item.Episode.ID != "nce-lesson-1" || a.page != pageStudy || item.Session.Round == nil || item.Session.Round.Size != 5 || item.Session.Round.Start != "1" {
		t.Fatalf("the first lesson did not open with a round: page %d, %+v, err %q", a.page, item.Session.Round, a.err)
	}
}

// The episode brought must be the one that was asked for; a failure or a
// cancellation forgets the lesson, so that a later import of it is just an import.
func TestFirstLessonIsCheckedAgainstTheImportedEpisode(t *testing.T) {
	const guid = "nce:NCE1:1"
	for name, finish := range map[string]func(a *app, job *importJob){
		"another episode": func(a *app, job *importJob) {
			a.finishJob(job, outcome{episodes: []importedEpisode{{episode: lessonEpisode(a, 6), showID: "nce", guid: "nce:other"}}}, nil)
		},
		"nothing imported": func(a *app, job *importJob) { a.finishJob(job, outcome{}, nil) },
		"failed":           func(a *app, job *importJob) { a.finishJob(job, outcome{}, errors.New("下载失败")) },
		"cancelled": func(a *app, job *importJob) {
			a.cancelJob(job)
			a.finishJob(job, outcome{}, nil)
		},
	} {
		a := studyApp(t)
		a.player.Pause()
		a.firstLesson = guid
		job := lessonJob(guid)
		a.jobs = []*importJob{job}
		finish(a, job)
		if a.firstLesson != "" {
			t.Fatalf("%s: the lesson is still waiting", name)
		}
		// Importing the same lesson later by hand starts nothing.
		again := lessonJob(guid)
		a.jobs = []*importJob{again}
		a.finishJob(again, outcome{episodes: []importedEpisode{{episode: lessonEpisode(a, 6), showID: "nce", guid: guid}}}, nil)
		if item := a.item(); item != nil && item.Session.Round != nil {
			t.Fatalf("%s: a later import started a round: %+v", name, item.Session.Round)
		}
	}
}

// The end of the media is told by the player, not guessed from the position:
// a playback that comes to its end between two ticks, with no tick having seen
// it play, still ends the round, exactly once.
func TestRoundEndsWhenTheMediaEndedBetweenTwoTicks(t *testing.T) {
	a, tt := roundApp(t)
	a.startRound(5, false)
	a.seek(4, false)
	a.player.Seek(26900 * time.Millisecond)
	a.playMedia()
	a.seekSettles = time.Time{}
	// No tick looks while the last 100 ms play; the audio device may take a
	// moment to start, so wait until the player has stopped on its own.
	for waited := 0; a.player.Playing() && waited < 3000; waited += 20 {
		time.Sleep(20 * time.Millisecond)
	}
	tt.Frame()
	if !a.practice.RoundEnd || a.item().Session.Rounds != 1 || a.item().Session.Finishes != 1 {
		t.Fatalf("an end between ticks is missed: %+v at %v playing=%v", a.item().Session, a.player.Position(), a.player.Playing())
	}
	for i := 0; i < 4; i++ {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if a.item().Session.Rounds != 1 || a.item().Session.Finishes != 1 {
		t.Fatalf("the end was counted again: %+v", a.item().Session)
	}
}

// Ticks every 32 ms through the last 400 ms of playback end the round once.
func TestRoundEndsOnceWithFrequentTicks(t *testing.T) {
	a, tt := roundApp(t)
	a.startRound(5, false)
	a.seek(4, false)
	a.player.Seek(26600 * time.Millisecond)
	a.playMedia()
	a.seekSettles = time.Time{}
	for i := 0; i < 18; i++ {
		tt.Advance(32 * time.Millisecond)
		tt.Frame()
		time.Sleep(32 * time.Millisecond)
	}
	if s := a.item().Session; !a.practice.RoundEnd || s.Rounds != 1 || s.Finishes != 1 {
		t.Fatalf("playing=%v pos=%v: %+v", a.player.Playing(), a.player.Position(), s)
	}
}

// A pause 30 ms before the end is a pause, however near the end it comes, and
// so are a drag and a switch of the player; none of them ends the round.
func TestRoundIgnoresPausesDragsAndSwitchesNearTheEnd(t *testing.T) {
	a, tt := roundApp(t)
	a.startRound(5, false)
	a.seek(4, true)
	a.seekSettles = time.Time{}
	tt.Frame()
	a.player.Seek(26970 * time.Millisecond)
	a.togglePlay()
	if a.player.Playing() {
		t.Fatal("the fixture did not pause")
	}
	for i := 0; i < 3; i++ {
		time.Sleep(100 * time.Millisecond)
		tt.Frame()
	}
	if a.practice.RoundEnd || a.item().Session.Rounds != 0 {
		t.Fatalf("a pause 30 ms before the end ended the round at %v", a.player.Position())
	}

	// Dragging to the end of the media and away again is no end either.
	a.player.Play()
	a.player.Seek(2 * time.Second)
	time.Sleep(100 * time.Millisecond)
	tt.Frame()
	if a.practice.RoundEnd || a.item().Session.Rounds != 0 {
		t.Fatal("a drag away from the end ended the round")
	}
	a.player.Pause()

	// A player of another episode that played to its end is not this round's.
	old := a.player
	a.player = nil
	old.Close()
	tt.Frame()
	if a.practice.RoundEnd || a.item().Session.Rounds != 0 {
		t.Fatal("closing the player ended the round")
	}
}

// While the subtitles are still being made, an episode practised to the end of
// what exists is not finished: the home card goes back to playing instead of
// offering a round from the top, or one of no sentences.
func TestHomeCardWaitsForSubtitlesStillBeingMade(t *testing.T) {
	a, _ := roundApp(t)
	a.item().Episode.Pending = &study.Pending{Done: 27, Total: 90}
	a.startRound(5, false)
	a.seek(4, false)
	a.advanceSentence(false)
	a.endRound()
	a.leaveStudy()
	a.page = pageHome
	s := a.suggestedPractice()
	card := a.homeCardOf(s)
	if card.action != "返回播放" || card.free || !strings.Contains(card.progress, "后续字幕准备中") {
		t.Fatalf("the card after the available sentences: %+v", card)
	}
	a.startHomeRound(s)
	if a.page != pageStudy || a.item().Session.Round == nil || !a.item().Session.Round.Done {
		t.Fatalf("returning to play began a round: %+v", a.item().Session.Round)
	}

	// Nothing to practise yet.
	b := homeActionApp(t)
	ep := &b.items[0].Episode
	ep.Pending = &study.Pending{Done: 4, Total: 90}
	ep.Segments = ep.Segments[:1]
	ep.Segments[0].Text = "This sentence is still"
	if len(b.homeUnitsOf(*ep)) == 0 {
		card := b.homeCardOf(b.suggestedPractice())
		if card.action != "返回播放" || strings.Contains(card.progress, "/ 0") {
			t.Fatalf("an episode with no sentence yet: %+v", card)
		}
	}
}
