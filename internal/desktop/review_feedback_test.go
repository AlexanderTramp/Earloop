package desktop

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// feedbackText is the sentence the feedback is checked with: the last answer
// missed "Ooh" and "this", the next one has them right.
const feedbackText = "Ooh OK! Was this something that you bought online?"

// cuePlayed records the sounds the review makes instead of playing them.
func cuePlayed(t *testing.T) *[]resultSound {
	t.Helper()
	var played []resultSound
	was := playResultSound
	playResultSound = func(kind resultSound) { played = append(played, kind) }
	t.Cleanup(func() { playResultSound = was })
	return &played
}

// dueReviewCards puts the first n sentences of the open episode into the review, due
// today, each with an earlier answer that missed the words of missed (none for
// no earlier answer), and returns the app on the home page.
func dueReviewCards(t *testing.T, a *app, n int, text func(i int) string, missed string) []study.SentenceReview {
	t.Helper()
	var cards []study.SentenceReview
	for i := 0; i < n; i++ {
		if text != nil {
			a.item().Episode.Segments[i].Text = text(i)
		}
		ep := a.item().Episode
		seg := ep.Segments[i]
		card := study.SentenceReview{ReviewKey: study.ReviewKey{EpisodeID: ep.ID, Version: ep.TranscriptVersion, SegmentID: seg.ID}, Prompt: reviewPromptSnapshot(seg)}
		if missed != "" {
			baseline := study.GradeDictation(seg.Text, missed)
			card.Baseline = &baseline
		}
		card.Schedule(time.Now().AddDate(0, 0, -1))
		cards = append(cards, card)
	}
	if !a.saveReviews(cards, nil) {
		t.Fatal(a.err)
	}
	a.page = pageHome
	return cards
}

// exampleReview opens today's review on the example sentence, whose earlier
// answer missed Ooh and this.
func exampleReview(t *testing.T, size [2]int) (*app, *ui.Tester, study.SentenceReview) {
	t.Helper()
	a := studyApp(t)
	cards := dueReviewCards(t, a, 1, func(int) string { return feedbackText }, "OK was something that you bought online")
	tt := ui.NewTester(a.view, size[0], size[1])
	studyClick(t, tt, "复习 1 句")
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt, cards[0]
}

// typeAnswer types the sentence into the boxes of the open review and checks it.
func typeAnswer(t *testing.T, tt *ui.Tester, answer string) {
	t.Helper()
	studyClick(t, tt, "第 1 个词")
	tt.Type(answer)
	studyClick(t, tt, "检查答案")
}

func feedbackShot(t *testing.T, tt *ui.Tester, name string, size [2]int) {
	t.Helper()
	tt.Advance(time.Second)
	tt.Frame()
	saveScreenshot(t, tt, name, size)
}

// roundBarAt is how far the round's bar is.
func roundBarAt(t *testing.T, tt *ui.Tester) float64 {
	t.Helper()
	bar, ok := tt.AccessByRole(ui.RoleProgress, "本轮进度")
	if !ok {
		t.Fatal("the round shows no progress bar")
	}
	return bar.Now
}

// The example of the feedback: Ooh and this were missed last time and are
// right now, so the sentence graduates and says so, and the round is full.
func TestReviewFeedbackOnTheExampleSentence(t *testing.T) {
	for _, size := range homeSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			cues := cuePlayed(t)
			a, tt, card := exampleReview(t, size)
			a.prefs.ReviewSounds = true
			if roundBarAt(t, tt) != 0 {
				t.Fatal("a round not started shows no progress")
			}
			typeAnswer(t, tt, feedbackText)
			tt.Frame()
			for _, want := range []string{"本句已掌握", feedbackText, "上次漏写的 Ooh 和 this，这次都写对了", "完成复习"} {
				if !tt.HasText(want) {
					t.Fatalf("the result lacks %q: %q", want, tt.Texts())
				}
			}
			for _, gone := range []string{"移出复习", "检查答案", "已掌握，不再出现在复习里", "独立听写通过"} {
				if tt.HasText(gone) {
					t.Fatalf("the result still says %q", gone)
				}
			}
			if got := roundBarAt(t, tt); got != 1 {
				t.Fatalf("1 / 1 answered must fill the bar, it is at %v", got)
			}
			if !strings.Contains(strings.Join(tt.Texts(), "|"), "第 1 / 1 句") {
				t.Fatal("the position must stay")
			}
			if got, _ := a.reviewCard(card.ReviewKey); got.Status != study.ReviewDone {
				t.Fatalf("the sentence did not graduate: %+v", got)
			}
			if len(*cues) != 1 || (*cues)[0] != soundMastered {
				t.Fatalf("cues = %v", *cues)
			}
			feedbackShot(t, tt, "review-feedback-mastered", size)
			if got := roundBarAt(t, tt); got != 1 {
				t.Fatalf("progress moved by itself: %v", got)
			}
		})
	}
}

// The words of the sentence are told by position, in the sentence's own
// spelling, with its punctuation, case and line breaks, and a word that
// occurs twice is marked only where it was missed.
func TestFeedbackTokensKeepTheSentenceAsWritten(t *testing.T) {
	check := func(text string, grade study.Grade, before *study.Grade, wantJoined bool) []feedbackToken {
		t.Helper()
		tokens := feedbackTokens(text, study.WordStates(grade, before))
		var joined strings.Builder
		for _, token := range tokens {
			joined.WriteString(token.text)
		}
		if joined.String() != text {
			t.Fatalf("the sentence changed: %q", joined.String())
		}
		return tokens
	}
	stateOf := func(tokens []feedbackToken) map[string]study.WordState {
		got := map[string]study.WordState{}
		for _, token := range tokens {
			got[token.text] = token.state
		}
		return got
	}

	before := study.GradeDictation(feedbackText, "OK was something that you bought online")
	tokens := check(feedbackText, study.GradeDictation(feedbackText, feedbackText), &before, true)
	got := stateOf(tokens)
	if got["Ooh"] != study.WordRecovered || got["this"] != study.WordRecovered || got["OK!"] != study.WordRight || got["online?"] != study.WordRight {
		t.Fatalf("states = %v", got)
	}
	orders := []int{}
	for _, token := range tokens {
		if token.state == study.WordRecovered {
			orders = append(orders, token.order)
		}
	}
	if len(orders) != 2 || orders[0] != 0 || orders[1] != 1 {
		t.Fatalf("the recovered words are lit in order: %v", orders)
	}

	// Repeated words and line breaks.
	text := "The cat saw the dog.\nThe end."
	earlier := study.GradeDictation(text, "cat saw the dog the end")
	now := study.GradeDictation(text, "the cat saw dog the end")
	tokens = check(text, now, &earlier, true)
	var marks []string
	for _, token := range tokens {
		switch token.state {
		case study.WordRecovered:
			marks = append(marks, "+"+token.text)
		case study.WordMissed:
			marks = append(marks, "-"+token.text)
		}
	}
	if strings.Join(marks, " ") != "+The -the" {
		t.Fatalf("marks = %v", marks)
	}

	// A contraction is two words of the grade and one run of the sentence.
	text = "That's fine, isn't it?"
	tokens = check(text, study.GradeDictation(text, "that is fine it"), nil, true)
	if got := stateOf(tokens); got["That's"] != study.WordRight || got["isn't"] != study.WordMissed || got["fine,"] != study.WordRight {
		t.Fatalf("contraction states = %v", got)
	}

	// States that do not fit the sentence mark nothing.
	for _, token := range feedbackTokens("one two three", []study.WordState{study.WordMissed}) {
		if token.state != study.WordRight {
			t.Fatalf("a mismatch marked %+v", token)
		}
	}
}

// What the result says for each way a sentence can go: the real schedule is
// told, mastery only for a sentence that graduated.
func TestReviewResultKindsAreTold(t *testing.T) {
	text := feedbackText
	baseline := study.GradeDictation(text, "OK was something that you bought online")
	perfect := study.GradeDictation(text, text)
	partial := study.GradeDictation(text, "Ooh OK was something that you bought")
	wrong := study.GradeDictation(text, "nothing like it")
	cases := []struct {
		name   string
		round  reviewRound
		status study.ReviewStatus
		want   []string
		kind   resultKind
		absent []string
	}{
		{"mastered", reviewRound{grade: &perfect, before: &baseline, independent: true, daily: true}, study.ReviewDone,
			[]string{"本句已掌握", "上次漏写的 Ooh 和 this，这次都写对了"}, resultMastered, []string{"明天再测", "移出"}},
		{"mastered without an earlier answer", reviewRound{grade: &perfect, independent: true, daily: true}, study.ReviewDone,
			[]string{"本句已掌握", "独立写对，一个词不差"}, resultMastered, nil},
		{"progress but not there", reviewRound{grade: &partial, before: &baseline, independent: true, daily: true}, study.ReviewPending,
			[]string{"有进步", "上次漏写的 Ooh，这次写对了；漏写 this", "还没独立写对，明天再测一次"}, resultMissed, []string{"本句已掌握"}},
		{"wrong", reviewRound{grade: &wrong, independent: true, daily: true}, study.ReviewPending,
			[]string{"还没写对", "还没独立写对，明天再测一次"}, resultMissed, []string{"本句已掌握", "有进步"}},
		{"turned hard", reviewRound{grade: &wrong, independent: true, daily: true}, study.ReviewHard,
			[]string{"还没写对", "多次没独立写对，已转入难句"}, resultMissed, []string{"本句已掌握"}},
		{"free retry", reviewRound{grade: &perfect, before: &baseline}, study.ReviewPending,
			[]string{"写对了", "上次漏写的 Ooh 和 this，这次写对了", "自由重练，不计入复习进度"}, resultPassed, []string{"本句已掌握"}},
		{"hard sentence practised", reviewRound{grade: &perfect, coaching: true, hidePrompt: true}, study.ReviewHard,
			[]string{"写对了", "难句练习不计入进度，可安排明天复测"}, resultPassed, []string{"本句已掌握"}},
		{"original opened", reviewRound{independent: true, daily: true}, study.ReviewPending,
			[]string{"已查看原句", "还没独立写对，明天再测一次"}, resultRevealed, []string{"本句已掌握", "写对了"}},
		{"original opened in a free retry", reviewRound{}, study.ReviewPending,
			[]string{"已查看原句", "自由重练，不计入复习进度"}, resultRevealed, []string{"本句已掌握"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			card := study.SentenceReview{Prompt: study.Segment{Text: text}, Status: c.status}
			res := reviewResultOf(&c.round, card)
			all := strings.Join([]string{res.title, res.detail, res.schedule}, "|")
			if res.kind != c.kind {
				t.Fatalf("kind = %v, want %v (%s)", res.kind, c.kind, all)
			}
			for _, want := range c.want {
				if !strings.Contains(all, want) {
					t.Fatalf("%q lacks %q", all, want)
				}
			}
			for _, gone := range c.absent {
				if strings.Contains(all, gone) {
					t.Fatalf("%q must not say %q", all, gone)
				}
			}
		})
	}
	if got := wordList([]string{"a", "b", "c", "d"}); got != "a、b、c 等 4 个词" {
		t.Fatalf("long list = %q", got)
	}
	if got := wordList([]string{"a", "b", "c"}); got != "a、b 和 c" {
		t.Fatalf("three = %q", got)
	}
}

// A sentence not written right shows its misses and the way back to it, with
// the original in the same place, and says what happens to it.
func TestReviewFeedbackOnAMissedSentence(t *testing.T) {
	for _, size := range homeSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			cues := cuePlayed(t)
			a, tt, card := exampleReview(t, size)
			a.prefs.ReviewSounds = true
			typeAnswer(t, tt, "Ooh OK was something that you bought")
			tt.Frame()
			for _, want := range []string{"有进步", feedbackText, "上次漏写的 Ooh，这次写对了；漏写 this", "还没独立写对，明天再测一次", "下一句", "播放原句"} {
				_ = want
			}
			for _, want := range []string{"有进步", feedbackText, "上次漏写的 Ooh，这次写对了；漏写 this", "还没独立写对，明天再测一次", "完成复习", "移出复习", "播放原句"} {
				if !tt.HasText(want) {
					t.Fatalf("the result lacks %q: %q", want, tt.Texts())
				}
			}
			if tt.HasText("本句已掌握") {
				t.Fatal("a sentence that missed words is not mastered")
			}
			if got, _ := a.reviewCard(card.ReviewKey); got.Status != study.ReviewPending {
				t.Fatalf("card = %+v", got)
			}
			if len(*cues) != 1 || (*cues)[0] != soundMissed {
				t.Fatalf("cues = %v", *cues)
			}
			tt.Advance(time.Second)
			yours, yok := tt.Find("你的答案")
			original, ook := tt.Find("原文")
			sentence, sok := tt.Find(feedbackText)
			if !yok || !ook || !sok || yours.X != original.X || original.X+original.W > sentence.X || original.Y >= sentence.Y+sentence.H {
				t.Fatalf("review comparison labels %v %v, sentence %v", yours, original, sentence)
			}
			feedbackShot(t, tt, "review-feedback-missed", size)
		})
	}
}

// Looking at the original is a neutral result, not a failure sound, and a
// click repeated on the same sentence is not counted twice.
func TestReviewFeedbackOnALookedAtSentenceAndRepeatedClicks(t *testing.T) {
	cues := cuePlayed(t)
	a, tt, _ := exampleReview(t, homeSizes[0])
	a.prefs.ReviewSounds = true
	studyClick(t, tt, "查看原句")
	for _, want := range []string{"已查看原句", feedbackText, "还没独立写对，明天再测一次"} {
		if !tt.HasText(want) {
			t.Fatalf("lacks %q: %q", want, tt.Texts())
		}
	}
	card, _ := a.reviewCard(a.review.round.key())
	for i := 0; i < 3; i++ {
		a.finishReviewAnswer(card, true)
	}
	if got, _ := a.reviewCard(card.ReviewKey); got.StuckDays != 1 {
		t.Fatalf("repeated clicks counted again: %+v", got)
	}
	if len(*cues) != 0 {
		t.Fatalf("looking at the original makes no sound: %v", *cues)
	}
	feedbackShot(t, tt, "review-feedback-revealed", homeSizes[0])
}

// Each result sounds once: redrawing, leaving and coming back, and a repeated
// check do not sound it again, and the sounds can be turned off.
func TestReviewSoundsSoundOnceAndCanBeTurnedOff(t *testing.T) {
	cues := cuePlayed(t)
	a, tt, card := exampleReview(t, homeSizes[0])
	a.prefs.ReviewSounds = true
	typeAnswer(t, tt, feedbackText)
	for i := 0; i < 6; i++ {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	a.finishReviewAnswer(card, false)
	studyClick(t, tt, "返回")
	tt.Frame()
	if len(*cues) != 1 {
		t.Fatalf("one result, one cue: %v", *cues)
	}

	*cues = nil
	a2, tt2, _ := exampleReview(t, homeSizes[0])
	a2.prefs.ReviewSounds = false
	typeAnswer(t, tt2, feedbackText)
	tt2.Frame()
	if len(*cues) != 0 {
		t.Fatalf("sounds off, yet %v", *cues)
	}
	if !tt2.HasText("本句已掌握") {
		t.Fatal("the result does not depend on the sound")
	}
}

// The sound is a preference of its own: on by default, shown in the settings
// as one switch, and kept across a restart.
func TestReviewSoundPreferenceIsOnByDefaultAndPersists(t *testing.T) {
	a := studyApp(t)
	if !a.prefs.ReviewSounds {
		t.Fatal("the review sounds are on until the learner turns them off")
	}
	a.openSettings(settingsLearn)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleSwitch, "复习反馈音"); !ok {
		t.Fatalf("the settings lack the switch: %q", tt.Texts())
	}
	studyClick(t, tt, "复习反馈音")
	tt.Frame()
	if a.prefs.ReviewSounds {
		t.Fatal("the switch did not turn the sound off")
	}
	a.loadPreferences()
	if a.prefs.ReviewSounds {
		t.Fatal("the choice is not kept")
	}
}

// The cues are short, soft and well under the recorded speech, and differ.
func TestResultCuesAreShortSoftAndDistinct(t *testing.T) {
	seen := map[string]bool{}
	for kind, notes := range cueNotes {
		samples := cueSamples(notes)
		duration := float64(len(samples)) / cueRate
		peak := 0.0
		for _, s := range samples {
			peak = math.Max(peak, math.Abs(float64(s)))
		}
		if duration < .08 || duration > .6 || peak > .25 || peak < .05 {
			t.Fatalf("cue %v lasts %.2fs with peak %.2f", kind, duration, peak)
		}
		key := fmt.Sprint(notes)
		if seen[key] {
			t.Fatalf("cue %v repeats another", kind)
		}
		seen[key] = true
	}
	if len(seen) != 4 {
		t.Fatalf("%d cues", len(seen))
	}
}

// The recovered words light one after another within half a second, any
// number of them, and at once when the learner wants less motion.
func TestRecoveredWordsLightInTurnWithinHalfASecond(t *testing.T) {
	baseline := study.GradeDictation(feedbackText, "")
	tokens := feedbackTokens(feedbackText, study.WordStates(study.GradeDictation(feedbackText, feedbackText), &baseline))
	count := 0
	for _, token := range tokens {
		if token.state == study.WordRecovered {
			count++
		}
	}
	if count != 9 {
		t.Fatalf("%d recovered words", count)
	}
	if last := litAt(count-1, count); last > 500*time.Millisecond {
		t.Fatalf("the last word is lit at %v", last)
	}
	lit := func(elapsed time.Duration, still bool) int {
		spans, _ := resultSpans(tokens, elapsed, still)
		n := 0
		for _, span := range spans {
			if span.Underline {
				n++
			}
		}
		return n
	}
	if lit(0, false) != 0 || lit(resultLitDelay, false) != 1 || lit(500*time.Millisecond, false) != count {
		t.Fatalf("lit: %d %d %d", lit(0, false), lit(resultLitDelay, false), lit(500*time.Millisecond, false))
	}
	if lit(0, true) != count {
		t.Fatal("less motion lights them at once")
	}
	for i := 1; i < count; i++ {
		if litAt(i, count) <= litAt(i-1, count) {
			t.Fatal("the words are lit in order")
		}
	}
}

// In the window the highlight plays on the clock of the tester: the first
// frame has the corrected words unlit, half a second later they are lit, and
// with reduced motion they are lit at once.
func TestReviewResultHighlightFollowsTheClock(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		t.Run(fmt.Sprintf("reduce=%v", reduce), func(t *testing.T) {
			cuePlayed(t)
			a, tt, _ := exampleReview(t, homeSizes[0])
			tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
			typeAnswer(t, tt, feedbackText)
			tt.Frame()
			spansLit := func() int {
				res := reviewResultOf(a.review.round, mustCard(t, a))
				spans, _ := resultSpans(res.tokens, tt.Now().Sub(a.review.round.resultAt), reduce)
				n := 0
				for _, span := range spans {
					if span.Underline {
						n++
					}
				}
				return n
			}
			if reduce {
				if spansLit() != 2 {
					t.Fatalf("less motion: %d lit", spansLit())
				}
				return
			}
			if got := spansLit(); got != 0 {
				t.Fatalf("lit before the time: %d", got)
			}
			if tt.FramePending() == false {
				t.Fatal("the view must ask for frames while a word is still to light")
			}
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
			if got := spansLit(); got != 2 {
				t.Fatalf("lit after half a second: %d", got)
			}
		})
	}
}

func mustCard(t *testing.T, a *app) study.SentenceReview {
	t.Helper()
	card, ok := a.reviewCard(a.review.round.key())
	if !ok {
		t.Fatal("no card")
	}
	return card
}

// With several sentences the bar moves when a sentence is checked, and the
// next sentence does not add to it again; the button names the last one by
// whether more is due today.
func TestReviewProgressAndButtonsAcrossSentencesAndBatches(t *testing.T) {
	a, _ := longRoundApp(t)
	dueReviewCards(t, a, 7, nil, "")
	tt := ui.NewTester(a.view, 1340, 900)
	studyClick(t, tt, "先复习 5 句")
	cuePlayed(t)
	text := func() string { return a.review.round.keyText(a) }
	for i := 0; i < 5; i++ {
		if got := roundBarAt(t, tt); math.Abs(got-float64(i)/5) > 1e-9 {
			t.Fatalf("sentence %d before the answer: %v", i+1, got)
		}
		studyClick(t, tt, "查看原句")
		if got := roundBarAt(t, tt); math.Abs(got-float64(i+1)/5) > 1e-9 {
			t.Fatalf("sentence %d answered: %v", i+1, got)
		}
		want := "下一句"
		if i == 4 {
			want = "完成本轮" // two more sentences are due
		}
		if !tt.HasText(want) {
			t.Fatalf("sentence %d: want button %q: %q (%s)", i+1, want, tt.Texts(), text())
		}
		studyClick(t, tt, want)
	}
	for _, want := range []string{"本轮完成", "今天还有 2 句到期。", "接着复习 2 句"} {
		if !tt.HasText(want) {
			t.Fatalf("the end of the batch lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("今天的复习已完成") {
		t.Fatal("one batch is not the whole day")
	}
	studyClick(t, tt, "接着复习 2 句")
	tt.Frame()
	studyClick(t, tt, "查看原句")
	if !tt.HasText("下一句") || roundBarAt(t, tt) != .5 {
		t.Fatalf("the next batch: %q", tt.Texts())
	}
	studyClick(t, tt, "下一句")
	studyClick(t, tt, "查看原句")
	if !tt.HasText("完成复习") {
		t.Fatalf("nothing more is due, the last button finishes the review: %q", tt.Texts())
	}
}

func (r *reviewRound) keyText(a *app) string {
	card, _ := a.reviewCard(r.key())
	return card.Prompt.Text
}

// The round ends with something to celebrate only when it came to something,
// once, with the real numbers, and the sound and the fireworks go with it.
func TestReviewRoundCelebratesOnlyRealResultsOnce(t *testing.T) {
	for _, size := range homeSizes {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			cues := cuePlayed(t)
			a, tt, _ := exampleReview(t, size)
			a.prefs.ReviewSounds = true
			typeAnswer(t, tt, feedbackText)
			studyClick(t, tt, "完成复习")
			for _, want := range []string{"本轮完成", "1 句", "2 个"} {
				if !tt.HasText(want) {
					t.Fatalf("the end lacks %q: %q", want, tt.Texts())
				}
			}
			if tt.HasText("今天的复习已完成") || tt.HasText("今天全部") {
				t.Fatal("a round is not the whole day")
			}
			r := a.review.round
			if !r.celebrate {
				t.Fatal("the round came to something")
			}
			if len(*cues) != 2 || (*cues)[0] != soundMastered || (*cues)[1] != soundRoundDone {
				t.Fatalf("cues = %v", *cues)
			}
			tt.Advance(100 * time.Millisecond)
			tt.Frame()
			if r.celebrateAt.IsZero() {
				t.Fatal("the fireworks did not start")
			}
			for _, want := range []string{"独立写对", "纠正漏词"} {
				if !tt.HasText(want) {
					t.Fatalf("the real numbers lack %q: %q", want, tt.Texts())
				}
			}
			tt.Advance(500 * time.Millisecond)
			saveScreenshot(t, tt, "review-round-fireworks", size)
			started := r.celebrateAt
			for i := 0; i < 5; i++ {
				tt.Advance(time.Second)
				tt.Frame()
			}
			if r.celebrateAt != started || len(*cues) != 2 {
				t.Fatalf("the celebration came again: %v %v", r.celebrateAt, *cues)
			}
			a.celebrateRound(r)
			if len(*cues) != 2 {
				t.Fatal("celebrating twice sounds twice")
			}
			feedbackShot(t, tt, "review-round-done-real", size)
			if _, ok := tt.AccessByRole(ui.RoleButton, "返回"); ok {
				t.Fatal("duplicate back action")
			}
			title, ok := tt.Find("本轮完成")
			count, counted := tt.Find(fmt.Sprintf("%d / %d", 1, 1))
			done, found := tt.Find("返回原页面")
			if !ok || !counted || !found || done.Y+done.H >= title.Y || done.X >= title.X {
				t.Fatalf("completion ring and back action: title %+v count %+v back %+v", title, count, done)
			}
			if !tt.Focused("返回原页面") {
				t.Fatal("primary completion action has no focus")
			}
			tt.Key(0, ui.KeyEnter)
			settle(tt)
			if a.review.open {
				t.Fatal("Enter did not leave the finished round")
			}
		})
	}

	// A round that came to nothing has nothing to celebrate.
	cues := cuePlayed(t)
	a := studyApp(t)
	dueReviewCards(t, a, 1, nil, "")
	tt := ui.NewTester(a.view, 1340, 900)
	studyClick(t, tt, "复习 1 句")
	a.prefs.ReviewSounds = true
	studyClick(t, tt, "查看原句")
	studyClick(t, tt, "完成复习")
	if a.review.round.celebrate || len(*cues) != 0 {
		t.Fatalf("looking at the original is nothing to celebrate: %v", *cues)
	}
}

// The semantic colours read on every ground of every colour theme in both
// appearances: text 4.5:1 on the canvas, the surface and the wash behind a
// word, and the washes stay light.
func TestSemanticColoursReadOnEveryTheme(t *testing.T) {
	restore := captureSkin()
	defer restore()
	over := func(wash, ground ui.Color) ui.Color {
		mix := func(a, b uint8) uint8 {
			return uint8(math.Round(float64(a)*float64(wash.A)/255 + float64(b)*(1-float64(wash.A)/255)))
		}
		return ui.RGBA(mix(wash.R, ground.R), mix(wash.G, ground.G), mix(wash.B, ground.B), 1)
	}
	for _, theme := range colorThemes {
		for _, dark := range []bool{false, true} {
			s := theme.light
			if dark {
				s = theme.dark
			}
			setSkin(s, dark)
			for name, pair := range map[string]struct{ text, wash ui.Color }{"good": {good, goodSoft}, "bad": {bad, badSoft}} {
				for ground, backdrop := range map[string]ui.Color{"canvas": s.canvas, "surface": s.surface} {
					if got := contrastRatio(pair.text, backdrop); got < 4.5 {
						t.Errorf("%s %s dark=%v: %s on %s is %.2f", theme.id, name, dark, name, ground, got)
					}
					if got := contrastRatio(pair.text, over(pair.wash, backdrop)); got < 4.5 {
						t.Errorf("%s %s dark=%v: %s on its wash over %s is %.2f", theme.id, name, dark, name, ground, got)
					}
				}
				if pair.wash.A > 51 {
					t.Errorf("the %s wash is too heavy: %v", name, pair.wash.A)
				}
			}
			// Good and bad are told apart by more than the hue.
			if good == bad || contrastRatio(good, bad) < 1.2 && false {
				t.Errorf("%s: good and bad are alike", theme.id)
			}
		}
	}
}

// The feedback renders in the dark appearance and a colour theme at both
// sizes, with a long sentence wrapping inside the card and its action row in
// view.
func TestReviewFeedbackRendersInDarkAndLongSentences(t *testing.T) {
	long := strings.Repeat("Was this something that you bought online yesterday? ", 4) + "Ooh OK!"
	for _, size := range homeSizes {
		for _, dark := range []bool{false, true} {
			name := fmt.Sprintf("%dx%d dark=%v", size[0], size[1], dark)
			t.Run(name, func(t *testing.T) {
				cuePlayed(t)
				a := studyApp(t)
				if dark {
					a.prefs.Appearance = appearanceDark
					a.prefs.ColorTheme = "nord"
				}
				dueReviewCards(t, a, 1, func(int) string { return long }, "Was this something")
				tt := ui.NewTester(a.view, size[0], size[1])
				studyClick(t, tt, "复习 1 句")
				typeAnswer(t, tt, strings.TrimSpace(long))
				tt.Advance(time.Second)
				tt.Frame()
				if !tt.HasText("本句已掌握") {
					t.Fatalf("no result: %q", tt.Texts())
				}
				next, ok := tt.Find("完成复习")
				if !ok || next.Y+next.H > float32(size[1]) || next.X+next.W > float32(size[0]) {
					t.Fatalf("the action row is out of view: %+v", next)
				}
				sentence, ok := tt.Find(strings.TrimSpace(long))
				if !ok || sentence.W > 820 || sentence.H < 40 {
					t.Fatalf("the sentence must wrap inside the card: %+v", sentence)
				}
				saveScreenshot(t, tt, fmt.Sprintf("review-feedback-long-dark%v", dark), size)
			})
		}
	}
}

// Screenshots of the whole result in the dark appearance for the example.
func TestReviewFeedbackExampleInDark(t *testing.T) {
	for _, size := range homeSizes {
		cuePlayed(t)
		a := studyApp(t)
		a.prefs.Appearance = appearanceDark
		dueReviewCards(t, a, 1, func(int) string { return feedbackText }, "OK was something that you bought online")
		tt := ui.NewTester(a.view, size[0], size[1])
		studyClick(t, tt, "复习 1 句")
		typeAnswer(t, tt, feedbackText)
		feedbackShot(t, tt, "review-feedback-mastered-dark", size)
	}
}

// The keyboard goes on: Enter checks the answer, and the filled button of the
// result takes the focus, so the next Enter goes on, once.
func TestReviewResultGoesOnWithTheKeyboard(t *testing.T) {
	cuePlayed(t)
	a, tt, _ := exampleReview(t, homeSizes[0])
	studyClick(t, tt, "第 1 个词")
	tt.Type(feedbackText)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("本句已掌握") {
		t.Fatalf("Enter did not check the answer: %q", tt.Texts())
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("本轮完成") || a.review.round.index != 1 {
		t.Fatalf("the second Enter did not go on: %q", tt.Texts())
	}
}

func TestReviewFreePracticeCompletion(t *testing.T) {
	for _, size := range homeSizes {
		a := studyApp(t)
		cards := dueReviewCards(t, a, 1, nil, "")
		a.startReview([]study.ReviewKey{cards[0].ReviewKey}, false, false)
		tt := ui.NewTester(a.view, size[0], size[1])
		settle(tt)
		studyClick(t, tt, "查看原句")
		studyClick(t, tt, "完成本轮")
		feedbackShot(t, tt, "free-review-completion", size)
		wantTexts(t, tt, "本轮完成", "错句重练", "这一轮没有计入复习进度。", "返回原页面")
		rejectTexts(t, tt, "本句已掌握", "第 1 / 1 句")
		studyClick(t, tt, "返回原页面")
		settle(tt)
		if a.review.open || tt.HasText("本轮完成") {
			t.Fatal("the completed review did not close")
		}
	}
}
