package desktop

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"earloop/internal/dict"
	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

// wordBatchSize is how many words a round of word review asks: a word takes
// seconds, so a round holds more of them than of sentences.
const wordBatchSize = 10

// wordRound is a round of word review: each saved word that is due is shown
// as its meaning and the sentence it came from with the word left out, and
// the learner writes the word.
type wordRound struct {
	pronunciation *wordPronunciation
	ids           []string
	index         int
	answer        string
	slots         dictationSlots // the boxes of the answer, as in the dictation
	revealed      bool
	correct       bool
	gaveUp        bool      // the learner chose 不记得, or left the answer empty
	serial        int       // names the result on show, so each plays its entrance once
	resultAt      time.Time // when the result on show was first drawn
	right         int
	forgotten     int
}

func (r *wordRound) finished() bool { return r.index >= len(r.ids) }

func (r *wordRound) id() string { return r.ids[r.index] }

func (r *wordRound) position() string {
	if r.finished() {
		return ""
	}
	return fmt.Sprintf("第 %d / %d 个", r.index+1, len(r.ids))
}

func (r *wordRound) progress() float64 { return float64(r.index) / float64(max(len(r.ids), 1)) }

func (r *wordRound) advance() {
	r.index++
	r.answer, r.revealed, r.correct, r.gaveUp = "", false, false, false
}

// wordProgress counts the saved words on day and lists the ids a round asks.
func (a *app) wordProgress(day int) (progress wordbook.Progress, due []string) {
	if a.store == nil {
		return progress, nil
	}
	book := a.words()
	for _, w := range book.Due(day) {
		if len(due) == wordBatchSize {
			break
		}
		due = append(due, w.ID)
	}
	return book.Progress(day), due
}

func (a *app) startWordReview(ids []string) {
	if len(ids) == 0 {
		return
	}
	a.noteWordBatch(study.ReviewDay(time.Now()), ids)
	a.showReview()
	a.review.round = nil
	a.review.words = &wordRound{ids: ids}
	a.preparePronunciation(a.review.words)
}

// wordCloze is the sentence the word came from with the word left out, so the
// sentence still says what to write. A sentence that does not hold the word
// is shown whole.
func wordCloze(w wordbook.Word) string {
	if re := wordInSentence(w); re != nil {
		return re.ReplaceAllString(w.Sentence, "＿＿＿＿")
	}
	return w.Sentence
}

// The answer marks exactly the occurrences hidden in the question. Prefer
// the spelling from the source over the dictionary headword.
func wordInSentence(w wordbook.Word) *regexp.Regexp {
	for _, form := range []string{w.Word, w.ID} {
		if form == "" {
			continue
		}
		re, err := regexp.Compile(`(?i)\b` + regexp.QuoteMeta(form) + `\b`)
		if err == nil && re.MatchString(w.Sentence) {
			return re
		}
	}
	return nil
}

func wordExampleSpans(w wordbook.Word, correct bool) []ui.Span {
	tone, wash := accentText(), accentSoft
	if correct {
		tone, wash = good, goodSoft
	}
	re := wordInSentence(w)
	if re == nil {
		return []ui.Span{{Text: w.Sentence}}
	}
	var spans []ui.Span
	end := 0
	for _, match := range re.FindAllStringIndex(w.Sentence, -1) {
		if match[0] > end {
			spans = append(spans, ui.Span{Text: w.Sentence[end:match[0]]})
		}
		spans = append(spans, ui.Span{Text: w.Sentence[match[0]:match[1]], Weight: 600, Color: tone, Background: wash, Radius: 4, Underline: true, DecorationColor: tone})
		end = match[1]
	}
	if end < len(w.Sentence) {
		spans = append(spans, ui.Span{Text: w.Sentence[end:]})
	}
	return spans
}

// wordMeaning is the hint a word is asked by: what it means in its sentence
// when that is known, otherwise the meanings of the dictionary, on one line.
func wordMeaning(w wordbook.Word) string {
	if w.Context != "" {
		return w.Context
	}
	var senses []string
	for _, s := range dict.Senses(w.Meaning) {
		senses = append(senses, s.String())
	}
	return strings.Join(senses, "；")
}

// wordAnswerRight reports whether the answer spells the word, as saved or as
// it appeared in the sentence.
func wordAnswerRight(w wordbook.Word, answer string) bool {
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer != "" && (answer == strings.ToLower(w.ID) || answer == strings.ToLower(w.Word))
}

// wordOutcome tells what the answer did to the word's schedule.
func wordOutcome(w wordbook.Word, correct bool, day int) string {
	switch {
	case !correct:
		return "明天再问一次"
	case w.Mastered:
		return "已掌握，不再复习"
	}
	return fmt.Sprintf("%d 天后再问", w.Due-day)
}

func (a *app) finishWordAnswer(r *wordRound, reveal bool) {
	if r.revealed {
		// The answer is checked: a second click, or Enter, does not check it
		// again or sound again.
		return
	}
	book := a.words()
	w, ok := book.Words[r.id()]
	if !ok {
		return
	}
	correct := !reveal && wordAnswerRight(w, r.answer)
	wasMastered := w.Mastered
	book.Answer(w.ID, time.Now(), correct)
	a.saveWords()
	if !reveal && strings.TrimSpace(r.answer) != "" {
		a.recordOutcomeWordReview(w, correct)
	}
	if !wasMastered {
		if after, ok := book.Words[w.ID]; ok && after.Mastered {
			a.recordOutcomeWord(after)
		}
	}
	a.stopWordAudio()
	r.revealed, r.correct = true, correct
	r.gaveUp = reveal || strings.TrimSpace(r.answer) == ""
	r.serial++
	r.resultAt = time.Time{}
	if correct {
		r.right++
		a.resultCue(soundCorrect)
	} else {
		r.forgotten++
		a.resultCue(soundMissed)
	}
}

func (a *app) nextWord(r *wordRound) {
	a.stopWordAudio()
	r.releasePronunciation()
	r.advance()
	a.preparePronunciation(r)
}

// wordPanel is a word round in the review page's two columns: the word's
// episode card on the left and the meaning, cloze and answer on the right. A
// finished round becomes its result and the way on.
func (a *app) wordPanel(c *ui.Context, r *wordRound) {
	if r.finished() {
		stats := []completionStat{{"写对", r.right, "个"}, {"明天再问", r.forgotten, "个"}}
		note := ""
		if r.right+r.forgotten == 0 {
			note = "这一轮没有记录答案。"
		}
		more := a.dailyReviewKeys(study.ReviewDay(time.Now()))
		a.reviewCompletionScreen(c, "生词复习", len(r.ids), stats, "", note, more, a.reviewRemainingWords())
		return
	}
	w, ok := a.words().Words[r.id()]
	done := r.index
	if r.revealed {
		done++
	}
	if vibrantOn {
		a.vibrantWordReviewPage(c, r, w, ok, done)
		return
	}
	a.reviewShell(c, reviewHeaderSpec{
		heading: "生词复习", position: r.position(), done: done, total: len(r.ids),
		backLabel: "返回", onBack: a.closeReview,
	}, func(width, height float32) {
		a.wordMedia(c, r, w, ok, width, height)
	}, func(width, height float32, compact bool) {
		a.wordTask(c, r, w, ok)
	})
}

// vibrantWordReviewPage implements Figma 01C · 03 1:1:
// Top bar (aligned with detailPage below macOS traffic lights) with chunky
// glossy teal-blue progress bar, centered 760px Hero Flashcard with 2px rose
// border, context audio box, and colorful 3D tactile action buttons below.
func (a *app) vibrantWordReviewPage(c *ui.Context, r *wordRound, w wordbook.Word, ok bool, done int) {
	topPad := a.detailMetrics(c).topPad
	total := max(len(r.ids), 1)
	frac := float32(done) / float32(total)
	idx := -1
	if ok {
		idx = a.itemIndex(w.EpisodeID)
	}
	day := study.ReviewDay(time.Now())
	var res reviewResult
	var isWrong bool
	if ok && r.revealed {
		res = wordResultOf(w, r.answer, r.correct, r.gaveUp, wordOutcome(w, r.correct, day))
		isWrong = !r.correct && !r.gaveUp && len(res.yours) > 0
		if r.resultAt.IsZero() {
			r.resultAt = c.Now()
		}
	}
	ui.Column(c.Key("vibrant-word-review")).Grow(1).FillWidth().Padding(topPad, space5, space5, space5).Gap(28).AlignItems(ui.Center).Children(func() {
		// Top Bar: ← 结束复习 | Chunky 14px Teal-Blue Progress Bar + N/M | Coral-Rose Status Pill
		ui.Row(c.Key("review-header")).FillWidth().MaxWidth(1140).Height(topBarHeight).AlignItems(ui.Center).Gap(space4).Children(func() {
			reviewBackButton(c, "review-leave", "结束复习").OnClick(a.closeReview)
			ui.Box(c).Grow(1)
			ui.Row(c.Key("review-progress")).Width(420).Gap(12).AlignItems(ui.Center).Children(func() {
				trackBg := vibrantLightWell
				if appDark {
					trackBg = withAlpha(ui.Hex("#FFFFFF"), .10)
				}
				ui.Row(c).Grow(1).Height(14).Radius(999).Background(trackBg).Clip().Children(func() {
					if frac > 0 {
						ui.Box(c).Grow(frac).FillHeight().Radius(999).LinearGradient(vibrantTealBlueGrad(90))
					}
					ui.Box(c).Grow(max(1-frac, .001))
				})
				ui.Text(c, fmt.Sprintf("%d / %d", min(r.index+1, total), total)).FontSize(14).Bold().SingleLine()
			})
			ui.Box(c).Grow(1)
			ui.Row(c).Padding(6, 16).Gap(6).Radius(999).AlignItems(ui.Center).LinearGradient(vibrantPrimaryGrad(90)).
				Shadow(0, 4, 12, 0, withAlpha(vibrantRose, .26)).Shrink(0).Children(func() {
				ui.Text(c, "生词复习").FontSize(12).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
				ui.Text(c, fmt.Sprintf("· 已对 %d", r.right)).FontSize(12).Bold().TextColor(withAlpha(ui.Hex("#FFFFFF"), .88)).SingleLine()
			})
		})

		// Center Hero Flashcard (matching Figma 01C · 03)
		cardBg := surface
		cardShadow := withAlpha(ui.Hex("#4C1D95"), .10)
		if appDark {
			cardShadow = withAlpha(vibrantRose, .24)
		}
		card := ui.Column(c.Key("word-review-hero-card")).FillWidth().MaxWidth(760).Padding(28, 32).Gap(20).
			AlignItems(ui.Center).Radius(26).Background(cardBg).Border(2, accent).Shadow(0, 18, 42, 0, cardShadow)
		card.Children(func() {
			if !ok {
				ui.Text(c, "这个词已从生词本移除。").FontSize(16).TextColor(muted)
				return
			}
			// Top Context Clip Box (#F8F6FF, Radius 18)
			// Shown for the question and for right/gaveUp answers; a wrong answer
			// keeps its single comparison + context block below so the sentence is not duplicated.
			if !isWrong {
				ctxBg := ui.Hex("#F8F6FF")
				if appDark {
					ctxBg = withAlpha(ui.Hex("#FFFFFF"), .06)
				}
				ui.Row(c.Key("word-context-box")).FillWidth().Padding(14, 18).Gap(16).AlignItems(ui.Center).
					Radius(18).Background(ctxBg).Border(1, vibrantBorder()).Children(func() {
					// Word audio button (sky-blue 3D pill) always available when speech is enabled.
					if a.canSpeak() {
						a.vibrantWordAudioButton(c, "word-review-listen", "听单词", "volume", w.ID, false, 104, 42,
							ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: vibrantSky, At: 0}, {Color: vibrantBlue, At: 1}}},
							ui.Hex("#0369A1"), vibrantBlue, func() { a.playReviewWord(r) })
					}
					// Sentence audio button (indigo-blue 3D pill) after reveal when sentence exists.
					if r.revealed && w.Sentence != "" && (idx >= 0 || a.canSpeak()) {
						a.vibrantWordAudioButton(c, "word-review-sentence", "听例句", "play", w.ID, true, 104, 42,
							ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: ui.Hex("#6366F1"), At: 0}, {Color: ui.Hex("#3B82F6"), At: 1}}},
							ui.Hex("#3730A3"), ui.Hex("#4F46E5"), func() { a.playSavedSentenceOver(w, idx) })
					}
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						src := w.EpisodeTitle
						if src == "" {
							src = "生词本"
						}
						if w.Start > 0 {
							src += " · " + clock(w.Start)
						}
						ui.Text(c, src).FontSize(12).Bold().TextColor(vibrantViolet).SingleLine()
						if w.Sentence != "" {
							if r.revealed {
								ui.RichText(c, wordExampleSpans(w, r.correct)...).FillWidth().FontSize(15).Bold().LineHeight(1.4)
							} else {
								ui.Text(c, "“"+wordCloze(w)+"”").FillWidth().FontSize(15).Bold().LineHeight(1.4)
							}
						}
						if r.revealed && w.SentenceZh != "" {
							caption(c, w.SentenceZh).FillWidth()
						}
					})
				})
			}

			// Step Badge (before reveal) or Verdict + Schedule Row (after reveal)
			if !r.revealed {
				stepBg, stepFg := ui.Hex("#EFF6FF"), ui.Hex("#0284C7")
				if appDark {
					stepBg, stepFg = withAlpha(vibrantSky, .18), vibrantSky
				}
				ui.Row(c).Padding(4, 14).Radius(999).Background(stepBg).Children(func() {
					ui.Text(c, fmt.Sprintf("生词 · 第 %d 次复习", w.Step+1)).FontSize(12).Bold().TextColor(stepFg).SingleLine()
				})
			} else {
				tone, wash := res.toneColors()
				verdictRow := ui.Row(c.Key("result-head")).Gap(10).AlignItems(ui.Center).Justify(ui.Center)
				if isWrong {
					verdictRow.FillWidth().Justify(ui.Start)
				}
				verdictRow.Children(func() {
					ui.Box(c.Key("result-badge")).Size(34, 34).Shrink(0).Radius(17).Background(wash).Border(1.5, withAlpha(tone, .40)).Center().Transition(resultBadge).Children(func() {
						ui.Icon(c, icons[res.badgeIcon()]).Size(18, 18).TextColor(tone)
					})
					title := ui.Text(c, res.title).FontSize(20).Bold().SingleLine().Shrink(0)
					if res.kind != resultRevealed {
						title.TextColor(tone)
					}
					if res.schedule != "" {
						pillBg := vibrantLightWell
						if appDark {
							pillBg = withAlpha(ui.Hex("#FFFFFF"), .09)
						}
						ui.Row(c).Padding(4, 12).Radius(999).Background(pillBg).Border(1, vibrantBorder()).Shrink(0).Children(func() {
							ui.Text(c, res.schedule).FontSize(12).Bold().TextColor(muted).SingleLine()
						})
					}
				})
			}

			// Word Display or Dictation Slots
			if r.revealed {
				if isWrong {
					still := c.Preferences().ReduceMotion
					spans, lit := resultSpans(res.tokens, c.Now().Sub(r.resultAt), still)
					if !lit {
						c.After(16 * time.Millisecond)
					}
					compBg := ui.Hex("#FFF7F9")
					if appDark {
						compBg = withAlpha(vibrantRose, .08)
					}
					ui.Column(c.Key("word-comparison-box")).FillWidth().Padding(18, 22).Gap(12).Radius(18).
						Background(compBg).Border(1, vibrantBorder()).Children(func() {
						if a.canSpeak() || (w.Sentence != "" && idx >= 0) {
							ui.Row(c.Key("word-wrong-audio")).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
								if a.canSpeak() {
									a.vibrantWordAudioButton(c, "word-review-listen", "听单词", "volume", w.ID, false, 104, 40,
										ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: vibrantSky, At: 0}, {Color: vibrantBlue, At: 1}}},
										ui.Hex("#0369A1"), vibrantBlue, func() { a.playReviewWord(r) })
								}
								if w.Sentence != "" && (idx >= 0 || a.canSpeak()) {
									a.vibrantWordAudioButton(c, "word-review-sentence", "听例句", "play", w.ID, true, 104, 40,
										ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: ui.Hex("#6366F1"), At: 0}, {Color: ui.Hex("#3B82F6"), At: 1}}},
										ui.Hex("#3730A3"), ui.Hex("#4F46E5"), func() { a.playSavedSentenceOver(w, idx) })
								}
							})
						}
						wordComparison(c, res, spans)
					})
				} else {
					wordCol := ui.Text(c, w.ID).FontSize(42).Bold().SingleLine()
					if r.correct {
						wordCol.TextColor(good)
					}
					if w.IPA != "" {
						ui.Text(c, "/"+w.IPA+"/").FontSize(15).TextColor(muted).SingleLine()
					}
					if meaning := wordMeaning(w); meaning != "" {
						ui.Text(c, meaning).FontSize(16).Bold().TextColor(accentFg).TextAlign(ui.Center).FillWidth()
					}
				}
			} else {
				slotBoxes{
					key: w.ID, text: w.ID, answer: r.answer, state: &r.slots, autoFocus: true,
					change: func(i int) {
						answer, sound, space := r.slots.edit(i)
						if sound {
							a.typingClick(space)
						}
						r.answer = answer
					},
					submit: func() {
						if strings.TrimSpace(r.answer) != "" {
							a.finishWordAnswer(r, false)
						}
					},
				}.draw(c)
				// Meaning in Vibrant Rose
				if meaning := wordMeaning(w); meaning != "" {
					ui.Text(c, meaning).FontSize(16).Bold().TextColor(accentFg).TextAlign(ui.Center).FillWidth()
				}
			}
		})

		// Bottom Colorful 3D Tactile Actions (below card, matching Figma 01C · 03)
		ui.Row(c.Key("review-actions")).FillWidth().MaxWidth(760).Gap(14).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			if !ok {
				button(c, "word-review-skip", "下一个", "next", primaryButton).Height(44).OnClick(func() { a.nextWord(r) })
				return
			}
			if !r.revealed {
				// 3D Coral-Rose Check Answer
				btn := button(c, "word-review-submit", "检查答案", "check", primaryButton).Height(44).Padding(0, 28).Disabled(strings.TrimSpace(r.answer) == "")
				btn.OnClick(func() { a.finishWordAnswer(r, false) })

				// 3D Warm Orange "不记得 · 看答案"
				fBtn := ui.ButtonBase(c.Key("word-review-giveup")).Label("不记得").Height(44).Padding(0, 24).Radius(999).
					LinearGradient(ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: ui.Hex("#FF9F43"), At: 0}, {Color: ui.Hex("#EA580C"), At: 1}}}).
					TextColor(ui.Hex("#FFFFFF")).Shadow(0, 4, 0, 0, ui.Hex("#9A3412"))
				pressFeedback(fBtn, fBtn.Pressed())
				if fBtn.Children(func() {
					ui.Text(c, "不记得 · 看答案").FontSize(14).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
				}).Clicked() {
					a.finishWordAnswer(r, true)
				}

				// Vibrant lavender pill "跳过"
				sBtn := ui.ButtonBase(c.Key("word-review-skip")).Label("跳过").Height(44).Padding(0, 22).FontSize(14).FontWeight(600).Shrink(0)
				applyVibrantSecondary(sBtn, sBtn.Hovered(), sBtn.Pressed())
				pressFeedback(sBtn, sBtn.Pressed())
				if sBtn.Children(func() { ui.Text(c, "跳过").SingleLine() }).Clicked() {
					a.nextWord(r)
				}
			} else {
				// 3D Emerald "下一个"
				nextLabel := "下一个 →"
				if r.index >= len(r.ids)-1 {
					nextLabel = "完成本轮 ✓"
				}
				nBtn := ui.ButtonBase(c.Key(fmt.Sprintf("word-review-next-%d", r.serial))).Label(nextLabel).Height(46).Padding(0, 32).Radius(999).
					LinearGradient(ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{{Color: ui.Hex("#10B981"), At: 0}, {Color: ui.Hex("#059669"), At: 1}}}).
					TextColor(ui.Hex("#FFFFFF")).Shadow(0, 4, 0, 0, ui.Hex("#047857")).AutoFocus()
				pressFeedback(nBtn, nBtn.Pressed())
				if nBtn.Children(func() { ui.Text(c, nextLabel).FontSize(15).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine() }).Clicked() {
					a.nextWord(r)
				}
			}
		})
	})
}

// vibrantWordAudioButton renders a fixed-size 3D vibrant pill button for word
// or sentence audio with loading ("准备中", disabled) and playing ("停止") states.
func (a *app) vibrantWordAudioButton(c *ui.Context, key, label, iconName, id string, sentence bool, width, height float32, grad ui.LinearGradient, lipCol, glowCol ui.Color, play func()) ui.Element {
	loading, playing := a.wordAudioState(id, sentence)
	b := ui.ButtonBase(c.Key(key)).Height(height).Width(width).Radius(999).Shrink(0).Center().Transition(colorTransition)
	if loading {
		b.Label("准备中").Disabled(true).
			Background(withAlpha(glowCol, .18)).Border(1, withAlpha(glowCol, .35)).TextColor(glowCol)
		b.Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).TextColor(glowCol)
				ui.Text(c, "准备中").FontSize(13).Bold().TextColor(glowCol).SingleLine()
			})
		})
		return b
	}
	lipY := float32(3)
	if b.Pressed() {
		lipY = 1
	}
	if playing {
		label, iconName = "停止", "stop"
	}
	b.Label(label).LinearGradient(grad).TextColor(ui.Hex("#FFFFFF")).
		Shadow(0, lipY, 0, 0, lipCol).Shadow(0, 6, 14, 0, withAlpha(glowCol, .26))
	pressFeedback(b, b.Pressed())
	b.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons[iconName]).Size(14, 14).TextColor(ui.Hex("#FFFFFF"))
			ui.Text(c, label).FontSize(13).Bold().TextColor(ui.Hex("#FFFFFF")).SingleLine()
		})
	})
	if play != nil {
		b.OnClick(play)
	}
	return b
}

// wordMedia is the dark card of a word round: the word's episode cover, the
// real source and time range, and the real word and sentence audio controls.
func (a *app) wordMedia(c *ui.Context, r *wordRound, w wordbook.Word, ok bool, width, height float32) {
	idx := -1
	if ok {
		idx = a.itemIndex(w.EpisodeID)
	}
	var ep *study.Episode
	if idx >= 0 && idx < len(a.items) {
		ep = &a.items[idx].Episode
	}
	spec := reviewMediaSpec{width: width, height: height, icon: "book", ep: ep}
	spec.source = "生词本"
	if ep != nil {
		spec.source = reviewSource(*ep)
		spec.title = ep.Title
	} else if w.EpisodeTitle != "" {
		spec.title = w.EpisodeTitle
	}
	if w.End > w.Start {
		spec.span = clock(w.Start) + " – " + clock(w.End)
	} else if w.Start > 0 {
		spec.span = clock(w.Start)
	}
	if !r.revealed && reviewWordLeaks(spec.title, w.ID) {
		spec.title, spec.source, spec.hidePicture = spec.source, "", true
	}
	if !ok {
		return
	}
	spec.controls = func() {
		if a.canSpeak() {
			a.wordReviewAudioButton(c, "word-review-listen", "听单词", w.ID, false, "volume", func() { a.playReviewWord(r) })
		}
		if r.revealed && w.Sentence != "" && (idx >= 0 || a.canSpeak()) {
			a.wordReviewAudioButton(c, "word-review-sentence", "听例句", w.ID, true, "volume", func() { a.playSavedSentenceOver(w, idx) })
		}
	}
	a.reviewMediaCard(c, spec)
}

// wordReviewAudioButton is the dark media card's word or sentence audio
// button; its box stays fixed across ready, loading and playing.
func (a *app) wordReviewAudioButton(c *ui.Context, key, label, id string, sentence bool, iconName string, play func()) {
	loading, playing := a.wordAudioState(id, sentence)
	if playing {
		label, iconName = "停止", "stop"
	}
	a.reviewMediaAnswerButton(c, key, label, iconName, "准备中", loading, play)
}

// wordTask is the right column of an open word round.
func (a *app) wordTask(c *ui.Context, r *wordRound, w wordbook.Word, ok bool) {
	sizes := reviewSizes(c)
	if !ok {
		reviewTaskBody(c, "word-review-missing", func() {
			ui.Text(c, "这个词已从生词本移除。").FontSize(sizes.body).TextColor(muted)
		})
		reviewActions(c, func() {
			button(c, "word-review-skip-missing", "跳过", "", secondaryButton).OnClick(func() { a.nextWord(r) })
		})
		return
	}
	day := study.ReviewDay(time.Now())
	scrollKey := "word-review-" + w.ID + fmt.Sprint(r.revealed)
	reviewTaskBody(c, scrollKey, func() {
		if !r.revealed {
			ui.Row(c.Key("word-review-instruction")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				icon(c, "book", 15)
				ui.Text(c, "看释义和例句，写出缺的单词。").FontSize(sizes.instruction).LineHeight(lineHeight).TextColor(muted)
			})
			if meaning := wordMeaning(w); meaning != "" {
				ui.Text(c, meaning).FillWidth().FontSize(sizes.title).Bold().LineHeight(reviewDisplayLineHeight).Margin(space3, 0, 0, 0)
			}
			if w.Sentence != "" {
				if wordMeaning(w) != "" {
					divider(c)
				}
				ui.Text(c, wordCloze(w)).FillWidth().FontSize(sizes.example).Bold().LineHeight(reviewDisplayLineHeight).LetterSpacing(reviewTracking(sizes.example, w.Sentence)).Margin(space3, 0, 0, 0)
			}
			ui.Row(c.Key("word-spelling")).FillWidth().Gap(space3).AlignItems(ui.Center).Margin(space4, 0, 0, 0).Children(func() {
				ui.Text(c, "拼写").FontSize(sizes.body).TextColor(muted).Shrink(0)
				ui.Column(c).Width(110).MinWidth(0).Children(func() {
					slotBoxes{
						key: "word-" + w.ID, text: w.ID, answer: r.answer, state: &r.slots, autoFocus: true,
						change: func(i int) {
							answer, sound, space := r.slots.edit(i)
							if sound {
								a.typingClick(space)
							}
							r.answer = answer
						},
						submit: func() {
							if strings.TrimSpace(r.answer) != "" {
								a.finishWordAnswer(r, false)
							}
						},
					}.draw(c)
				})
			})
			return
		}
		a.wordAnswerView(c, r, w, day)
	})
	reviewActions(c, func() {
		if r.revealed {
			button(c, "word-review-next", "继续", "next", primaryButton).Height(heightLarge).AutoFocus().OnClick(func() { a.nextWord(r) })
			return
		}
		button(c, "word-review-submit", "检查答案", "check", primaryButton).Height(heightLarge).Disabled(strings.TrimSpace(r.answer) == "").OnClick(func() { a.finishWordAnswer(r, false) })
		button(c, "word-review-reveal", "不记得", "", secondaryButton).Height(heightLarge).OnClick(func() { a.finishWordAnswer(r, true) })
		button(c, "word-review-skip", "跳过", "", secondaryButton).Height(heightLarge).OnClick(func() { a.nextWord(r) })
	})
}

// wordAnswerView is a word after its answer: the verdict, the word with its
// reading huge on success, the sentence it came from, and what the answer
// did to the word's schedule. A miss keeps the written answer against the
// correct one, and the sentence with the word marked.
func (a *app) wordAnswerView(c *ui.Context, r *wordRound, w wordbook.Word, day int) {
	res := wordResultOf(w, r.answer, r.correct, r.gaveUp, wordOutcome(w, r.correct, day))
	if r.resultAt.IsZero() {
		r.resultAt = c.Now()
	}
	sizes := reviewSizes(c)
	still := c.Preferences().ReduceMotion
	spans, lit := resultSpans(res.tokens, c.Now().Sub(r.resultAt), still)
	if !lit {
		c.After(16 * time.Millisecond)
	}
	tone, wash := res.toneColors()
	ui.Column(c.Key(fmt.Sprintf("word-result-%s-%d", w.ID, r.serial))).FillWidth().Gap(space3).Transition(practiceSwap).Children(func() {
		ui.Row(c.Key("result-head")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Box(c.Key("result-badge")).Size(40, 40).Shrink(0).Radius(20).Background(wash).Border(1, withAlpha(tone, .35)).Center().Transition(resultBadge).Children(func() {
				ui.Icon(c, icons[res.badgeIcon()]).Size(20, 20).TextColor(tone)
			})
			line := ui.Text(c, res.title).FontSize(sizes.title).Bold().SingleLine().Shrink(0)
			if res.kind != resultRevealed {
				line.TextColor(tone)
			}
			if res.schedule != "" {
				note(c, res.schedule).Grow(1)
			}
		})
		if res.word != nil && res.kind.good() {
			ui.Row(c.Key("word-answer")).FillWidth().Gap(space3).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, w.ID).FontSize(sizes.word).Bold().TextColor(good).LineHeight(reviewDisplayLineHeight).LetterSpacing(reviewTracking(sizes.word, w.ID)).Shrink(0)
				if w.IPA != "" {
					ui.Text(c, "/"+w.IPA+"/").FontSize(sizes.body).TextColor(muted)
				}
			})
			if meaning := wordMeaning(w); meaning != "" {
				ui.Text(c, meaning).FillWidth().FontSize(sizes.body).LineHeight(lineHeight).TextColor(muted)
			}
			if w.Sentence != "" {
				divider(c)
				ui.RichText(c, wordExampleSpans(w, true)...).FillWidth().FontSize(sizes.example).Bold().LineHeight(reviewDisplayLineHeight).LetterSpacing(reviewTracking(sizes.example, w.Sentence))
			}
			return
		}
		wordComparison(c, res, spans)
	})
}

// Keep the two spellings on one line when they fit. Long answers wrap
// within their own group, leaving the example its full reading width.
func wordComparison(c *ui.Context, res reviewResult, spans []ui.Span) {
	w := res.word
	ui.Row(c.Key("word-comparison")).FillWidth().Wrap().Gap(space5).AlignItems(ui.Center).Children(func() {
		if len(res.yours) > 0 {
			ui.Row(c.Key("result-yours")).MaxWidthPercent(100).Gap(space2).AlignItems(ui.Center).Children(func() {
				note(c, "你的答案").Shrink(0)
				ui.RichText(c, spansOf(res.yours)...).FontSize(fontHeading).Bold().LineHeight(lineHeight)
			})
		}
		ui.Row(c.Key("result-original")).MaxWidthPercent(100).Gap(space2).AlignItems(ui.Center).Children(func() {
			if len(res.yours) > 0 {
				note(c, "正确答案").Shrink(0)
			}
			ui.RichText(c, spans...).FontSize(fontHeading).Bold().LineHeight(lineHeight)
			if w.IPA != "" {
				note(c, "/"+w.IPA+"/")
			}
		})
	})
	wordContext(c, *w, false)
}

func wordSuccess(c *ui.Context, key string, res reviewResult) {
	w := res.word
	ui.Column(c.Key(key)).FillWidth().Gap(space3).Children(func() {
		ui.Row(c.Key("result-head")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Row(c.Key("result-badge")).Shrink(0).AlignItems(ui.Center).Gap(space1).Padding(space2, space3).Radius(radiusControl).Background(goodSoft).Children(func() {
				ui.Icon(c, icons[res.badgeIcon()]).Size(24, 24).TextColor(good)
				ui.Text(c, res.title).Bold().FontSize(fontHeading).TextColor(good)
			})
			ui.Text(c, w.ID).FontSize(fontDisplay).Bold().TextColor(good)
			if w.IPA != "" {
				note(c, "/"+w.IPA+"/").FontSize(fontBody)
			}
			ui.Box(c).Grow(1)
			if res.schedule != "" {
				note(c, res.schedule).Shrink(0)
			}
		})
		ui.Column(c.Key("word-context")).FillWidth().Gap(space2).Transition(practiceSwap).Children(func() {
			wordContext(c, *w, true)
		})
	})
}

func wordContext(c *ui.Context, w wordbook.Word, correct bool) {
	if meaning := wordMeaning(w); meaning != "" {
		ui.Text(c, meaning).FillWidth().FontSize(fontBody).LineHeight(lineHeight)
	}
	if w.Sentence != "" {
		ui.RichText(c, wordExampleSpans(w, correct)...).FillWidth().FontSize(sizesExampleForContext(c)).Bold().LineHeight(reviewDisplayLineHeight)
	}
}

func sizesExampleForContext(c *ui.Context) float32 {
	return reviewSizes(c).example
}
