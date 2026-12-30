package desktop

import (
	"fmt"
	"strings"
	"time"

	"earloop/internal/dict"
	"earloop/internal/study"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/ui"
)

func (a *app) wordBookHeading(c *ui.Context) {
	book := a.words()
	_, due := a.wordProgress(study.ReviewDay(time.Now()))
	ui.Row(c.Key("words-heading")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
		caption(c, fmt.Sprintf("%d 个生词 · %d 个已认识", len(book.Words), len(book.Known))).Grow(1)
		if len(due) > 0 {
			button(c, "words-review-start", fmt.Sprintf("复习生词 · %d 个", len(due)), "headphones", secondaryButton).Height(heightLarge).OnClick(func() { a.startWordReview(due) })
		}
	})
}

func (a *app) wordRow(c *ui.Context, el ui.Element, w wordbook.Word) {
	sourceIndex := a.itemIndex(w.EpisodeID)
	el.Gap(space2).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			titleSize := float32(fontTitle)
			if vibrantOn {
				titleSize = 19
			}
			ui.Text(c, w.ID).FontSize(titleSize).Bold().SingleLine()
			if !vibrantOn && w.IPA != "" {
				caption(c, "/"+w.IPA+"/")
			}
			if a.canSpeak() {
				loading, playing := a.wordAudioState(w.ID, false)
				label := "播放单词 " + w.ID
				if playing {
					label = "停止播放单词 " + w.ID
				}
				audioIconButton(c, "word-audio-"+w.ID, label, heightControl, loading, playing, func() {
					a.speakWordOver(w.ID, w.ID)
				})
			}
			ui.Box(c).Grow(1)
			if vibrantOn {
				wordStatusPill(c, w)
			}
			if iconAction(c, "word-remove-"+w.ID, "从生词本移除 "+w.ID, "trash").Clicked() {
				if audio := a.lookup.audio; audio != nil && audio.id == w.ID {
					a.stopWordAudio()
				}
				a.words().Remove(w.ID)
				a.saveWords()
			}
		})
		if vibrantOn && w.IPA != "" {
			ui.Text(c, "/"+w.IPA+"/").FontSize(13).TextColor(muted).SingleLine()
		}
		if w.Context != "" {
			if vibrantOn {
				ctxCol := ui.Hex("#4B4666")
				if appDark {
					ctxCol = ui.Hex("#D6D1F0")
				}
				ui.Text(c, w.Context).FillWidth().FontSize(13).LineHeight(1.45).TextColor(ctxCol)
			} else {
				ui.Text(c, w.Context).FillWidth().FontSize(fontBody).LineHeight(lineHeight)
			}
		}
		if senses := dict.Senses(w.Meaning); len(senses) > 0 {
			senseList(c, w.Meaning)
		}
		if vibrantOn {
			quoteBg := ui.Hex("#F8F6FF")
			if appDark {
				quoteBg = withAlpha(ui.Hex("#FFFFFF"), .05)
			}
			ui.Column(c).FillWidth().Padding(10, 12).Radius(14).Background(quoteBg).Gap(4).Children(func() {
				ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
					ui.RichText(c, wordExampleSpans(w, false)...).Grow(1).FontSize(fontSmall).LineHeight(lineHeight)
					if strings.TrimSpace(w.Sentence) != "" && (sourceIndex >= 0 || a.canSpeak()) {
						loading, playing := a.wordAudioState(w.ID, true)
						label := "播放原句 " + w.ID
						if playing {
							label = "停止播放原句 " + w.ID
						}
						audioIconButton(c, "sentence-audio-"+w.ID, label, heightControl, loading, playing, func() {
							a.playSavedSentenceOver(w, sourceIndex)
						})
					}
				})
				if w.SentenceZh != "" {
					note(c, w.SentenceZh).FillWidth()
				}
				if w.EpisodeTitle != "" {
					caption(c, w.EpisodeTitle+" · "+clock(w.Start)).SingleLine()
				}
			})
			return
		}
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.RichText(c, wordExampleSpans(w, false)...).Grow(1).FontSize(fontSmall).LineHeight(lineHeight)
				if strings.TrimSpace(w.Sentence) != "" && (sourceIndex >= 0 || a.canSpeak()) {
					loading, playing := a.wordAudioState(w.ID, true)
					label := "播放原句 " + w.ID
					if playing {
						label = "停止播放原句 " + w.ID
					}
					audioIconButton(c, "sentence-audio-"+w.ID, label, heightControl, loading, playing, func() {
						a.playSavedSentenceOver(w, sourceIndex)
					})
				}
			})
			if w.SentenceZh != "" {
				note(c, w.SentenceZh).FillWidth()
			}
			if w.EpisodeTitle != "" {
				caption(c, w.EpisodeTitle+" · "+clock(w.Start)).SingleLine()
			}
		})
	})
}

// wordStatusPill renders the Figma 01C · 06 colored SRS mastery capsule
// (e.g., "5/5 · 已掌握" mint, "3/5 · 7天后" coral, "1/5 · 明天" rose, "2/5 · 3天后" sky).
func wordStatusPill(c *ui.Context, w wordbook.Word) {
	today := study.ReviewDay(time.Now())
	var label string
	var bg, fg ui.Color
	switch {
	case w.Mastered || w.Step >= 5:
		label = "5/5 · 已掌握"
		bg, fg = ui.Hex("#ECFDF5"), ui.Hex("#047857")
	case w.Due > 0 && w.Due <= today:
		label = fmt.Sprintf("%d/5 · 今日到期", w.Step)
		bg, fg = ui.Hex("#FFF1F2"), ui.Hex("#E11D48")
	case w.Due == today+1:
		label = fmt.Sprintf("%d/5 · 明天", w.Step)
		bg, fg = ui.Hex("#FFF1F2"), ui.Hex("#E11D48")
	case w.Due > today+1:
		days := w.Due - today
		label = fmt.Sprintf("%d/5 · %d天后", w.Step, days)
		if w.Step >= 3 {
			bg, fg = ui.Hex("#FFF7ED"), ui.Hex("#EA580C")
		} else {
			bg, fg = ui.Hex("#EFF6FF"), ui.Hex("#0284C7")
		}
	default:
		label = fmt.Sprintf("%d/5 · 学习中", w.Step)
		bg, fg = vibrantLavender, vibrantViolet
	}
	if appDark {
		bg = withAlpha(fg, .18)
		fg = mix(fg, ui.Hex("#FFFFFF"), .42)
	}
	ui.Row(c).Padding(3, 10).Radius(999).Background(bg).Shrink(0).Children(func() {
		ui.Text(c, label).FontSize(11).Bold().TextColor(fg).SingleLine()
	})
}

// itemIndex finds an episode in the library by id, or -1.
func (a *app) itemIndex(id string) int {
	for i, item := range a.items {
		if item.Episode.ID == id {
			return i
		}
	}
	return -1
}

// learnSettings is the learning settings page: star mode, look-up and the word book.
func (a *app) learnSettings(c *ui.Context) {
	settingsSection(c, "积分模式", func() {
		if settingCheck(c, "star-mode", "开启积分模式", &a.prefs.StarMode) {
			a.prefs.StarModeOptIn = true
			a.savePreferences()
		}
	})
	settingsSection(c, "听写", func() {
		a.keySwitchSetting(c)
		if settingCheck(c, "review-sounds", "复习反馈音", &a.prefs.ReviewSounds) {
			a.savePreferences()
		}
	})
	settingsSection(c, "口语跟读", func() {
		if settingCheck(c, "shadow-coach-ai", "跟读后自动 AI 点评", &a.prefs.ShadowCoachAI) {
			a.savePreferences()
		}
	})
	settingsSection(c, "查词", func() {
		if settingCheck(c, "lookup", "点字幕里的单词查词", &a.prefs.Lookup) {
			a.savePreferences()
		}
		if settingCheck(c, "word-ai", "说明这个词在句中的意思", &a.prefs.WordAI) {
			a.savePreferences()
		}
		a.extDictRow(c)
	})
	settingsSection(c, "练习建议", func() {
		if settingCheck(c, "step-hints", "建议调整练习难度", &a.prefs.StepHints) {
			a.savePreferences()
		}
	})
	settingsSection(c, "生词标注", func() {
		if settingCheck(c, "mark-new", "在字幕里标出生词", &a.prefs.MarkNew) {
			a.savePreferences()
		}
	})
	settingsSection(c, "生词本", func() {
		book := a.words()
		settingRow(c, "已保存", fmt.Sprintf("%d 个生词，%d 个已认识", len(book.Words), len(book.Known)), func() {
			if button(c, "settings-open-words", "打开生词本", "book", secondaryButton).Clicked() {
				a.openCollection(collectWords)
			}
		})
		settingRow(c, "已认识的词", "", func() {
			if button(c, "clear-known", "清空已认识", "", secondaryButton).Disabled(len(book.Known) == 0).Clicked() {
				clear(book.Known)
				a.saveWords()
			}
		})
	})
}
