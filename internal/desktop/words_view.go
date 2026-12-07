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

// wordsPage is the word book: the words saved from subtitles, newest first,
// each with the sentence it came from.
func (a *app) wordsPage(c *ui.Context) {
	book := a.words()
	words := book.Newest()
	_, due := a.wordProgress(study.ReviewDay(time.Now()))
	ui.Row(c.Key("words-heading")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
		caption(c, fmt.Sprintf("%d 个生词 · %d 个已认识", len(words), len(book.Known))).Grow(1)
		if len(due) > 0 {
			button(c, "words-review-start", fmt.Sprintf("复习生词 · %d 个", len(due)), "headphones", secondaryButton).Height(heightLarge).OnClick(func() { a.startWordReview(due) })
		}
	})
	if len(words) == 0 {
		note(c, "在字幕里点一个单词，选「加入生词本」，它会出现在这里。")
		return
	}
	cols := a.cardColumns(c, wordCardMinWidth, 3)
	rows := cardRows(len(words), cols)
	a.lookup.list.Key = func(i int) any { return words[rows[i][0]].ID }
	staggeredList(c, "word-list", &a.lookup.list, len(rows), 0, func(row int, entry listEntry) {
		cardGrid(c, "word-cards-"+words[rows[row][0]].ID, cols).Children(func() {
			for column, w := range words[rows[row][0]:rows[row][1]] {
				el := entry.apply(listCard(c, "word-row-"+w.ID), row, column, cols)
				a.wordRow(c, el, w)
			}
		})
	}).Grow(1).FillWidth()
}

// wordCardMinWidth keeps a word card wide enough that its sentence and
// translation read on a line or two: narrower windows get fewer columns.
const wordCardMinWidth float32 = 460

func (a *app) wordRow(c *ui.Context, el ui.Element, w wordbook.Word) {
	sourceIndex := a.itemIndex(w.EpisodeID)
	el.Gap(space2).Children(func() {
		ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Text(c, w.ID).FontSize(fontTitle).Bold().SingleLine()
			if w.IPA != "" {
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
			if iconAction(c, "word-remove-"+w.ID, "从生词本移除 "+w.ID, "trash").Clicked() {
				if audio := a.lookup.audio; audio != nil && audio.id == w.ID {
					a.stopWordAudio()
				}
				a.words().Remove(w.ID)
				a.saveWords()
			}
		})
		if w.Context != "" {
			ui.Text(c, w.Context).FillWidth().FontSize(fontBody).LineHeight(lineHeight)
		}
		if senses := dict.Senses(w.Meaning); len(senses) > 0 {
			senseList(c, w.Meaning)
		}
		ui.Column(c).FillWidth().Gap(2).Padding(space2, space3).Background(well).Radius(radiusControl).Children(func() {
			ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Text(c, w.Sentence).Grow(1).FontSize(fontSmall).LineHeight(lineHeight)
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
		if stackedSettingCheck(c, "star-mode", "开启积分模式", "按「观看聆听 → 口语跟读 → 听写练习」的顺序逐项解锁，每完成一项得一颗星星，个人页「学习星星」记录等级和月历。关闭后三种练习随时可用，不计星星，也不显示星星和个人页；已得的星星和进度保留，再次打开即恢复。", &a.prefs.StarMode) {
			a.prefs.StarModeOptIn = true
			a.savePreferences()
		}
	})
	settingsSection(c, "听写", func() {
		a.keySwitchSetting(c)
	})
	settingsSection(c, "查词", func() {
		if stackedSettingCheck(c, "lookup", "点字幕里的单词查词", "点击字幕里的单词可查看音标和中文释义，并加入生词本。词典内置，离线可用。", &a.prefs.Lookup) {
			a.savePreferences()
		}
		if stackedSettingCheck(c, "word-ai", "说明这个词在句中的意思", "词卡里多一栏「在这句里」，用「设置 → AI 服务」里为解释选的模型，一句话说清这个词在当前句子里的意思。没有配置模型时不显示。", &a.prefs.WordAI) {
			a.savePreferences()
		}
		if stackedSettingCheck(c, "edge-speech", "Edge 在线朗读", "朗读时将要读的文字发送给微软；不可用时改用本机语音。", &a.prefs.EdgeSpeech) {
			a.savePreferences()
		}
	})
	settingsSection(c, "练习建议", func() {
		if stackedSettingCheck(c, "step-hints", "建议调整练习难度", "连续几句都很顺利，或都吃力时，在角落提示换一种听写或聆听方式，由你决定换不换。不会自动切换。", &a.prefs.StepHints) {
			a.savePreferences()
		}
	})
	settingsSection(c, "生词标注", func() {
		if stackedSettingCheck(c, "mark-new", "在字幕里标出生词", "生词下面画一条虚线；点「认识」的词不再标出。", &a.prefs.MarkNew) {
			a.savePreferences()
		}
	})
	settingsSection(c, "生词本", func() {
		book := a.words()
		stackedSettingRow(c, "已保存", fmt.Sprintf("%d 个生词，%d 个标为已认识。", len(book.Words), len(book.Known)), func() {
			if button(c, "settings-open-words", "打开生词本", "book", secondaryButton).Clicked() {
				a.page = pageWords
			}
		})
		stackedSettingRow(c, "已认识的词", "清空后，这些词会再次被标成生词。", func() {
			if button(c, "clear-known", "清空已认识", "", secondaryButton).Disabled(len(book.Known) == 0).Clicked() {
				clear(book.Known)
				a.saveWords()
			}
		})
	})
}
