package desktop

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"earloop/internal/dict"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// boundaryFix is the per-sentence repair dialog: split one subtitle at a word,
// or merge it with the previous one. It rewrites the transcript through the
// same versioned migration as the AI correction.
type boundaryFixState struct {
	open  bool
	index int
}

func (a *app) openBoundaryFix(i int) {
	a.boundaryFix = boundaryFixState{open: true, index: i}
}

// boundarySplitPoints lists the words a sentence can be cut after, in order.
func boundarySplitPoints(text string) []string {
	var words []string
	for _, part := range dict.Tokenize(nil, text, dict.CET4) {
		if part.Word {
			words = append(words, part.Text)
		}
	}
	return words
}

// boundaryCut returns the byte offset after the split-th word and its
// punctuation, so "Beijing." moves as one piece.
func boundaryCut(text string, split int) int {
	if split < 1 {
		return 0
	}
	at, words := 0, 0
	for _, part := range dict.Tokenize(nil, text, dict.CET4) {
		at += len(part.Text)
		if !part.Word {
			continue
		}
		words++
		if words != split {
			continue
		}
		for at < len(text) && strings.ContainsRune(".,!?;:，。！？；：", rune(text[at])) {
			at++
		}
		for at < len(text) && text[at] == ' ' {
			at++
		}
		return at
	}
	return 0
}

func (a *app) boundaryFixModal(c *ui.Context) {
	if !a.boundaryFix.open {
		return
	}
	fix := &a.boundaryFix
	item := a.item()
	if item == nil || fix.index < 0 || fix.index >= len(item.Episode.Segments) {
		fix.open = false
		return
	}
	seg := item.Episode.Segments[fix.index]
	words := boundarySplitPoints(seg.Text)
	appDialog(c.Key("boundary-fix"), &fix.open, func() {
		ui.Column(c).Width(700).Gap(space3).Children(func() {
			ui.Text(c, "修正断句").FontSize(fontHeading).Bold()
			ui.Text(c, seg.Text).FillWidth().FontSize(fontTitle).LineHeight(lineHeight)
			ui.Row(c).Gap(space2).Wrap().Children(func() {
				if fix.index > 0 {
					button(c, "boundary-merge", "与上一句合并", "", secondaryButton).Height(heightLarge).OnClick(func() {
						a.applyBoundaryFix(-1)
					})
				}
				for i := 1; i < len(words); i++ {
					word := words[i-1]
					button(c, fmt.Sprintf("boundary-split-%d", i), "在「"+word+"」后拆开", "", secondaryButton).Height(heightLarge).OnClick(func() {
						a.applyBoundaryFix(i)
					})
				}
			})
		})
	}).Label("修正断句")
}

// applyBoundaryFix merges with the previous sentence when split is -1, or
// splits after the split-th word. It leaves a new transcript version behind so
// the change can be undone.
func (a *app) applyBoundaryFix(split int) {
	item := a.item()
	if item == nil || !a.segmentationStopped() {
		a.notice = "请先停止播放、跟读和录音，再修正断句。"
		return
	}
	segs := item.Episode.Segments
	i := a.boundaryFix.index
	if i < 0 || i >= len(segs) {
		a.boundaryFix.open = false
		return
	}
	a.boundaryFix.open = false
	mapping := make(map[string]string)
	var merged []study.Segment
	if split < 0 {
		if i == 0 {
			return
		}
		joined := study.MergeSegmentRange(segs, i-1, i)
		merged = append(merged, segs[:i-1]...)
		merged = append(merged, joined)
		merged = append(merged, segs[i+1:]...)
		mapping[segs[i-1].ID] = joined.ID
		mapping[segs[i].ID] = joined.ID
	} else {
		seg := segs[i]
		cut := boundaryCut(seg.Text, split)
		firstText := strings.TrimSpace(seg.Text[:cut])
		secondText := strings.TrimSpace(seg.Text[cut:])
		if cut <= 0 || firstText == "" || secondText == "" {
			return
		}
		ratio := float64(utf8.RuneCountInString(firstText)) / float64(max(utf8.RuneCountInString(seg.Text), 1))
		at := seg.Start + (seg.End-seg.Start)*ratio
		first := seg
		first.ID = seg.ID + "-split-a"
		first.Text = firstText
		first.End = at
		first.Translation = ""
		first.SourceCues = nil
		second := seg
		second.ID = seg.ID + "-split-b"
		second.Text = secondText
		second.Start = at
		second.Translation = ""
		second.SourceCues = nil
		merged = append(merged, segs[:i]...)
		merged = append(merged, first, second)
		merged = append(merged, segs[i+1:]...)
		mapping[seg.ID] = first.ID
	}
	if a.commitTranscriptRewrite(merged, mapping, "已修正断句；原始字幕保留为上一版本，可撤销。") {
		a.notice = "已修正断句，可在字幕面板撤销。"
	}
}

// subtitleFixEntry is the menu of subtitle corrections in the panel's head:
// one labelled button, so the rarer repairs are found in one place, with the
// whole-episode correction first. It renders inline in the row of the panel's
// view menu, so the caller owns the row.
func (a *app) subtitleFixEntry(c *ui.Context) {
	menu := ui.ButtonBase(c.Key("subtitle-fix")).Label("更多字幕操作").Tooltip("更多").Size(heightControl, heightControl).Radius(radiusControl).TextColor(muted)
	if menu.Hovered() {
		menu.Background(pressed).TextColor(ink)
	}
	menu.Children(func() { icon(c, "more", 16) })
	menu.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("重新转写字幕").Chosen() {
			a.retr.open = true
		}
		if m.Item("纠正整集断句").Chosen() {
			a.resetSegmentation()
			a.subtitleFixOpen = true
		}
		if a.canRegroup() && m.Item("按整句重新分句").Chosen() {
			a.regroupSentences()
		}
		if a.segmentation.undo != nil && m.Item("撤销上次纠正").Chosen() {
			a.undoSegmentation()
		}
	})
}
