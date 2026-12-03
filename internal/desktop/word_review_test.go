package desktop

import (
	"fmt"
	"testing"
	"time"

	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

func TestWordClozeHidesTheWordAndMeaningPrefersTheSentenceSense(t *testing.T) {
	w := wordbook.Word{ID: "practise", Word: "Practised", Sentence: "We practised one short passage.", Meaning: "v. 练习\nn. 实践"}
	if got := wordCloze(w); got != "We ＿＿＿＿ one short passage." {
		t.Fatalf("cloze = %q", got)
	}
	if got := wordMeaning(w); got != "v. 练习；n. 实践" {
		t.Fatalf("meaning = %q", got)
	}
	w.Context = "在这句里指反复练习"
	if got := wordMeaning(w); got != w.Context {
		t.Fatalf("meaning = %q", got)
	}
	if got := wordCloze(wordbook.Word{ID: "tide", Sentence: "Nothing here."}); got != "Nothing here." {
		t.Fatalf("a sentence without the word stays whole: %q", got)
	}
	if !wordAnswerRight(w, " PRACTISED ") || !wordAnswerRight(w, "practise") || wordAnswerRight(w, "") || wordAnswerRight(w, "practice") {
		t.Fatal("an answer is the word as saved or as it appeared, whatever its case")
	}
}

func TestWordReviewAsksDueWordsAndSchedulesThem(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := focusTransportApp(t)
			now := time.Now()
			a.words().Save(wordbook.Word{ID: "practise", Word: "practise", IPA: "ˈpræktɪs", Meaning: "v. 练习", Sentence: "We can practise one short passage.", EpisodeID: "synthetic-focus"}, now.AddDate(0, 0, -3))
			a.words().Save(wordbook.Word{ID: "passage", Word: "passage", Meaning: "n. 段落", Sentence: "We can practise one short passage.", EpisodeID: "synthetic-focus"}, now.AddDate(0, 0, -3))
			a.words().Save(wordbook.Word{ID: "fresh", Word: "fresh", Meaning: "adj. 新鲜的", Sentence: "Fresh today."}, now)
			a.saveWords()
			a.exitFocus()
			a.page = pageHome
			tt := ui.NewTester(a.view, size[0], size[1])
			reviewText(t, tt, "复习生词 · 2 个", true)

			focusTransportClick(t, tt, "复习生词 · 2 个")
			reviewText(t, tt, "生词复习", true)
			reviewText(t, tt, "第 1 / 2 个", true)
			reviewText(t, tt, "第 1 个词", true)
			reviewText(t, tt, "第 2 个词", false)
			reviewScreenshot(t, tt, fmt.Sprintf("word-question-%dx%d", size[0], size[1]))

			first := a.review.words.id()
			focusTransportClick(t, tt, "第 1 个词")
			tt.Type("wrong")
			tt.Key(0, ui.KeyEnter)
			if w := a.words().Words[first]; w.Step != 0 || w.Due != study.ReviewDay(now)+1 {
				t.Fatalf("a wrong answer brings the word back tomorrow: %+v", w)
			}
			if !tt.HasText("没写对 · 明天再问一次") {
				t.Fatalf("texts = %q", tt.Texts())
			}
			reviewScreenshot(t, tt, fmt.Sprintf("word-wrong-%dx%d", size[0], size[1]))
			focusTransportClick(t, tt, "继续")

			second := a.review.words.id()
			focusTransportClick(t, tt, "第 1 个词")
			tt.Type(second)
			tt.Key(0, ui.KeyEnter)
			if w := a.words().Words[second]; w.Step != 1 || w.Due != study.ReviewDay(now)+3 {
				t.Fatalf("a right answer moves the word to the next interval: %+v", w)
			}
			if !tt.HasText("写对了 · 3 天后再问") {
				t.Fatalf("texts = %q", tt.Texts())
			}
			focusTransportClick(t, tt, "继续")
			reviewText(t, tt, "本轮已结束", true)
			reviewText(t, tt, "1 个写对了，1 个明天再问。", true)
			focusTransportClick(t, tt, "返回原页面")
			reviewText(t, tt, "复习生词 · 2 个", false)
			if _, due := a.wordProgress(study.ReviewDay(now)); len(due) != 0 {
				t.Fatalf("answered words are not due again today: %v", due)
			}
		})
	}
}

func TestWordReviewCanGiveUpAndSkip(t *testing.T) {
	a := focusTransportApp(t)
	now := time.Now()
	a.words().Save(wordbook.Word{ID: "tide", Word: "tide", Meaning: "n. 潮水", Sentence: "The tide came in."}, now.AddDate(0, 0, -2))
	a.words().Save(wordbook.Word{ID: "dock", Word: "dock", Meaning: "n. 码头", Sentence: "The dock was empty."}, now.AddDate(0, 0, -1))
	a.saveWords()
	a.exitFocus()
	a.page = pageHome
	tt := ui.NewTester(a.view, 1120, 760)
	focusTransportClick(t, tt, "复习生词 · 2 个")
	focusTransportClick(t, tt, "不记得")
	reviewText(t, tt, "没记起来 · 明天再问一次", true)
	focusTransportClick(t, tt, "继续")
	focusTransportClick(t, tt, "跳过")
	reviewText(t, tt, "本轮已结束", true)
	if due := a.words().Due(study.ReviewDay(now)); len(due) != 1 || due[0].ID != "dock" {
		t.Fatalf("a skipped word stays due: %+v", due)
	}
}

func TestReviewListOffersWordsAndSentencesTogether(t *testing.T) {
	a := focusTransportApp(t)
	now := time.Now()
	card := a.currentReviewCard()
	bad := study.GradeDictation(card.Prompt.Text, "wrong words")
	card.Baseline = &bad
	card.Schedule(now.AddDate(0, 0, -1))
	if !a.saveReviews([]study.SentenceReview{card}, nil) {
		t.Fatal(a.err)
	}
	a.words().Save(wordbook.Word{ID: "tide", Meaning: "n. 潮水", Sentence: "The tide came in."}, now.AddDate(0, 0, -2))
	a.saveWords()
	a.exitFocus()
	a.page = pageHome
	tt := ui.NewTester(a.view, 1120, 760)
	focusTransportClick(t, tt, "复习清单")
	reviewText(t, tt, "今天有 1 句、1 个生词要复习", true)
	reviewText(t, tt, "生词本 · 今日到期 1 · 等待 0 · 已掌握 0", true)
	reviewScreenshot(t, tt, "hub-words-1120x760")
	focusTransportClick(t, tt, "开始今日复习 · 1 句")
	focusTransportClick(t, tt, "查看原句")
	focusTransportClick(t, tt, "继续")
	reviewText(t, tt, "接着复习 1 个生词", true)
	reviewScreenshot(t, tt, "round-then-words-1120x760")
	focusTransportClick(t, tt, "接着复习 1 个生词")
	reviewText(t, tt, "生词复习", true)
	focusTransportClick(t, tt, "返回")
	if a.review.open || a.review.words != nil {
		t.Fatal("leaving the word round closes the review")
	}
}

func TestGrammarSentenceCanBeAddedToAndRemovedFromReview(t *testing.T) {
	a, _, _ := grammarTestApp(t)
	a.prefs.GrammarAI = true
	a.analyseSentence("b")
	tt := newTester(a, 1340, 900)
	for range 3 {
		tt.Frame()
	}
	key := study.ReviewKey{EpisodeID: "e", Version: "1", SegmentID: "b"}
	if err := tt.Click("加入复习"); err != nil {
		t.Fatal(err)
	}
	card, ok := a.reviewCard(key)
	if !ok || !a.reviewing(key) || !card.Manual || card.Prompt.Text != "Another one." || card.Due != study.ReviewDay(time.Now())+1 {
		t.Fatalf("card = %+v, found = %v", card, ok)
	}
	tt.Frame()
	if err := tt.Click("移出复习"); err != nil {
		t.Fatal(err)
	}
	if a.reviewing(key) {
		t.Fatal("the sentence should leave the review")
	}
}
