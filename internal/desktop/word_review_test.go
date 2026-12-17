package desktop

import (
	"context"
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
			a := studyApp(t)
			now := time.Now()
			a.words().Save(wordbook.Word{ID: "practise", Word: "practise", IPA: "ˈpræktɪs", Meaning: "v. 练习", Sentence: "We can practise one short passage.", EpisodeID: "synthetic-study"}, now.AddDate(0, 0, -3))
			a.words().Save(wordbook.Word{ID: "passage", Word: "passage", Meaning: "n. 段落", Sentence: "We can practise one short passage.", EpisodeID: "synthetic-study"}, now.AddDate(0, 0, -3))
			a.words().Save(wordbook.Word{ID: "fresh", Word: "fresh", Meaning: "adj. 新鲜的", Sentence: "Fresh today."}, now)
			a.saveWords()
			a.page = pageHome
			tt := ui.NewTester(a.view, size[0], size[1])
			reviewText(t, tt, "复习 2 个生词", true)

			studyClick(t, tt, "复习 2 个生词")
			reviewText(t, tt, "生词复习", true)
			reviewText(t, tt, "第 1 / 2 个", true)
			reviewText(t, tt, "第 1 个词", true)
			reviewText(t, tt, "第 2 个词", false)
			reviewScreenshot(t, tt, fmt.Sprintf("word-question-%dx%d", size[0], size[1]))

			first := a.review.words.id()
			studyClick(t, tt, "第 1 个词")
			tt.Type("wrong")
			tt.Key(0, ui.KeyEnter)
			if w := a.words().Words[first]; w.Step != 0 || w.Due != study.ReviewDay(now)+1 {
				t.Fatalf("a wrong answer brings the word back tomorrow: %+v", w)
			}
			if !tt.HasText("没写对") || !tt.HasText("明天再问一次") || !tt.HasText("你的答案") || !tt.HasText("wrong") {
				t.Fatalf("texts = %q", tt.Texts())
			}
			reviewScreenshot(t, tt, fmt.Sprintf("word-wrong-%dx%d", size[0], size[1]))
			studyClick(t, tt, "继续")

			second := a.review.words.id()
			studyClick(t, tt, "第 1 个词")
			tt.Type(second)
			tt.Key(0, ui.KeyEnter)
			if w := a.words().Words[second]; w.Step != 1 || w.Due != study.ReviewDay(now)+3 {
				t.Fatalf("a right answer moves the word to the next interval: %+v", w)
			}
			if !tt.HasText("写对了") || !tt.HasText("3 天后再问") {
				t.Fatalf("texts = %q", tt.Texts())
			}
			studyClick(t, tt, "继续")
			reviewText(t, tt, "本轮完成", true)
			wantTexts(t, tt, "1 个", "写对", "明天再问")
			feedbackShot(t, tt, "word-completion", size)
			studyClick(t, tt, "返回原页面")
			reviewText(t, tt, "复习 2 个生词", false)
			if _, due := a.wordProgress(study.ReviewDay(now)); len(due) != 0 {
				t.Fatalf("answered words are not due again today: %v", due)
			}
		})
	}
}

func TestWordReviewCanGiveUpAndSkip(t *testing.T) {
	a := studyApp(t)
	now := time.Now()
	a.words().Save(wordbook.Word{ID: "tide", Word: "tide", Meaning: "n. 潮水", Sentence: "The tide came in."}, now.AddDate(0, 0, -2))
	a.words().Save(wordbook.Word{ID: "dock", Word: "dock", Meaning: "n. 码头", Sentence: "The dock was empty."}, now.AddDate(0, 0, -1))
	a.saveWords()
	a.page = pageHome
	tt := ui.NewTester(a.view, 1120, 760)
	studyClick(t, tt, "复习 2 个生词")
	studyClick(t, tt, "不记得")
	reviewText(t, tt, "没记起来", true)
	reviewText(t, tt, "明天再问一次", true)
	studyClick(t, tt, "继续")
	studyClick(t, tt, "跳过")
	reviewText(t, tt, "本轮完成", true)
	if due := a.words().Due(study.ReviewDay(now)); len(due) != 1 || due[0].ID != "dock" {
		t.Fatalf("a skipped word stays due: %+v", due)
	}
	studyClick(t, tt, "接着复习 1 个生词")
	settle(tt)
	if a.review.words == nil || a.review.words.id() != "dock" || tt.HasText("本轮完成") {
		t.Fatal("next round must reopen the skipped word")
	}
	wantTexts(t, tt, "第 1 / 1 个", "返回")
}

func TestReviewListOffersWordsAndSentencesTogether(t *testing.T) {
	a := studyApp(t)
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
	a.page = pageHome
	tt := ui.NewTester(a.view, 1120, 760)
	studyClick(t, tt, "复习清单")
	reviewText(t, tt, "今天有 1 句、1 个生词要复习", true)
	reviewText(t, tt, "生词本 · 今日到期 1 · 等待 0 · 已掌握 0", true)
	reviewScreenshot(t, tt, "hub-words-1120x760")
	studyClick(t, tt, "开始今日复习 · 1 句")
	studyClick(t, tt, "查看原句")
	studyClick(t, tt, "完成本轮")
	reviewText(t, tt, "接着复习 1 个生词", true)
	reviewScreenshot(t, tt, "round-then-words-1120x760")
	studyClick(t, tt, "接着复习 1 个生词")
	reviewText(t, tt, "生词复习", true)
	studyClick(t, tt, "返回")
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

func TestWordReviewAudio(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := studyApp(t)
			w := wordbook.Word{
				ID: "rustic", IPA: "ˈrʌstɪk",
				Context:  "此处形容建筑古朴、有乡村风味，整体指质朴老旧的乡土风格建筑。",
				Sentence: "And walking down these really quaint, old school alleys, kind of rustic buildings.",
			}
			a.words().Save(w, time.Now())
			a.startWordReview([]string{w.ID})
			var spoken []string
			a.speak = func(_ context.Context, text string) error {
				spoken = append(spoken, text)
				return nil
			}
			tt := ui.NewTester(a.view, size[0], size[1])
			settle(tt)
			checkAudio := func(label, text string, sentence bool) {
				t.Helper()
				before, ok := tt.Find(label)
				if !ok {
					t.Fatal(label)
				}
				studyClick(t, tt, label)
				if len(spoken) != 1 || spoken[0] != text {
					t.Fatalf("%s: local fallback spoke %q", label, spoken)
				}
				spoken = nil
				// Headless jobs finish inline. Hold a second request at each phase.
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				audio := &wordAudio{id: w.ID, page: a.page, sentence: sentence, loading: true, cancel: cancel}
				a.lookup.audio = audio
				tt.Frame()
				if b, ok := tt.AccessByRole(ui.RoleButton, "准备中"); !ok || !b.Disabled {
					t.Fatalf("%s: missing disabled loading state", label)
				}
				if box, ok := tt.Find("准备中"); !ok || box != before {
					t.Fatalf("loading moved %v to %v", before, box)
				}
				reviewScreenshot(t, tt, fmt.Sprintf("word-loading-%d-%t", size[0], sentence))
				tt.ClickAt(before.X+before.W/2, before.Y+before.H/2)
				if ctx.Err() != nil || a.lookup.audio != audio {
					t.Fatal("second click cancelled loading")
				}
				audio.loading = false
				tt.Frame()
				if box, ok := tt.Find("停止"); !ok || box != before {
					t.Fatalf("playing moved %v to %v", before, box)
				}
				studyClick(t, tt, "停止")
				if ctx.Err() == nil || a.lookup.audio != nil {
					t.Fatal("stop did not cancel playback")
				}
				reviewText(t, tt, label, true)
			}
			checkAudio("听单词", w.ID, false)
			studyClick(t, tt, "第 1 个词")
			tt.Type("passicate")
			studyClick(t, tt, "检查答案")
			settle(tt)
			wantTexts(t, tt, "没写对", "正确答案", "你的答案", w.Context, w.Sentence, "/"+w.IPA+"/")
			yours, _ := tt.Find("你的答案")
			correct, _ := tt.Find("正确答案")
			ipa, _ := tt.Find("/" + w.IPA + "/")
			meaning, _ := tt.Find(w.Context)
			example, _ := tt.Find(w.Sentence)
			if yours.Y != correct.Y || correct.Y != ipa.Y || yours.X+yours.W >= correct.X || correct.X+correct.W >= ipa.X {
				t.Fatalf("answer comparison: %v %v %v", yours, correct, ipa)
			}
			if meaning.X != yours.X || example.X != meaning.X || example.Y < meaning.Y+meaning.H {
				t.Fatalf("word context: %v %v %v", yours, meaning, example)
			}
			reviewScreenshot(t, tt, fmt.Sprintf("word-compare-%d", size[0]))
			checkAudio("听单词", w.ID, false)
			checkAudio("听例句", w.Sentence, true)

		})
	}
}

func TestWordExampleMarksOnlyTheCloze(t *testing.T) {
	for _, w := range []wordbook.Word{
		{ID: "practise", Word: "Practised", Sentence: "Practised, then PRACTISED again."},
		{ID: "tide", Word: "tides", Sentence: "The tide, not the riptide."},
		{ID: "tide", Sentence: "No matching word."},
	} {
		var full, hidden string
		for _, span := range wordExampleSpans(w, false) {
			full += span.Text
			if span.Underline {
				hidden += "＿＿＿＿"
			} else {
				hidden += span.Text
			}
		}
		if full != w.Sentence || hidden != wordCloze(w) {
			t.Fatalf("sentence %q, cloze %q", full, hidden)
		}
	}
}

func TestWordReviewSuccessAtSubmission(t *testing.T) {
	for _, size := range homeSizes {
		for _, reduced := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d/reduced=%t", size[0], size[1], reduced), func(t *testing.T) {
				a := studyApp(t)
				a.prefs.ReviewSounds = false
				a.speak = func(context.Context, string) error { return nil }
				w := wordbook.Word{ID: "upbeat", IPA: "ˈʌpbiːt", Context: "指音乐节奏欢快、情绪积极向上，此处构成欢快音乐的固定搭配。", Sentence: "(upbeat music)"}
				a.words().Save(w, time.Now())
				a.startWordReview([]string{w.ID})
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.SetPreferences(ui.Preferences{ReduceMotion: reduced})
				tt.SetDark(reduced)
				settle(tt)
				studyClick(t, tt, "第 1 个词")
				tt.Type(w.ID)
				if reduced {
					tt.Key(0, ui.KeyEnter)
				} else {
					studyClick(t, tt, "检查答案")
				}
				tt.Frame()
				wantTexts(t, tt, "写对了", w.ID, w.Sentence, "3 天后再问")
				word, ok := tt.Find(w.ID)
				status, found := tt.Find("写对了")
				schedule, scheduled := tt.Find("3 天后再问")
				if !ok || !found || !scheduled || status.Y+status.H >= word.Y || word.H < 40 {
					t.Fatalf("first screen: verdict %v, word %v, schedule %v", status, word, schedule)
				}
				if schedule.Y >= status.Y+status.H || status.Y >= schedule.Y+schedule.H {
					t.Fatalf("schedule must share the verdict row: status %v schedule %v", status, schedule)
				}
				saveScreenshot(t, tt, fmt.Sprintf("word-first-%t", reduced), size)
				tt.Advance(time.Second)
				if settled, _ := tt.Find("写对了"); settled != status {
					t.Fatalf("verdict moved: %v -> %v", status, settled)
				}
				saveScreenshot(t, tt, fmt.Sprintf("word-success-%t", reduced), size)
			})
		}
	}
}
