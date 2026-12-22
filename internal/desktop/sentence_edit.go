package desktop

import (
	"strings"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

type sentenceEditState struct {
	open        bool
	episodeID   string
	segmentID   string
	text        string
	translation string
}

func (a *app) openSentenceEdit(i int) {
	item := a.item()
	if item == nil || i < 0 || i >= len(item.Episode.Segments) {
		return
	}
	seg := item.Episode.Segments[i]
	a.segEdit = sentenceEditState{
		open:        true,
		episodeID:   item.Episode.ID,
		segmentID:   seg.ID,
		text:        seg.Text,
		translation: seg.Translation,
	}
}

func (a *app) saveSentenceEdit() {
	item := a.item()
	if item == nil || item.Episode.ID != a.segEdit.episodeID {
		a.segEdit = sentenceEditState{}
		return
	}
	text := strings.TrimSpace(a.segEdit.text)
	if text == "" {
		return
	}
	translation := strings.TrimSpace(a.segEdit.translation)
	segs := item.Episode.Segments
	idx := -1
	for i := range segs {
		if segs[i].ID == a.segEdit.segmentID {
			idx = i
			break
		}
	}
	if idx < 0 {
		a.segEdit = sentenceEditState{}
		return
	}
	segs[idx].Text = text
	segs[idx].Translation = translation
	if err := a.store.SaveEpisode(item.Episode); err != nil {
		a.reportError("字幕未保存：" + err.Error())
		return
	}
	if a.segment().ID == segs[idx].ID {
		a.grade = nil
	}
	a.segEdit = sentenceEditState{}
	a.notice = "已更新本句字幕"
}

func (a *app) deleteSentence(i int) {
	item := a.item()
	if item == nil || i < 0 || i >= len(item.Episode.Segments) {
		return
	}
	segs := item.Episode.Segments
	if len(segs) <= 1 {
		return
	}
	deletedID := segs[i].ID
	wasCurrent := a.segment().ID == deletedID
	next := make([]study.Segment, 0, len(segs)-1)
	next = append(next, segs[:i]...)
	next = append(next, segs[i+1:]...)
	item.Episode.Segments = next

	if a.segEdit.open && a.segEdit.segmentID == deletedID {
		a.segEdit = sentenceEditState{}
	}
	if wasCurrent {
		nextIdx := min(i, len(next)-1)
		item.Session.SegmentID = next[nextIdx].ID
		a.grade = nil
	}
	if err := a.store.SaveEpisode(item.Episode); err != nil {
		a.reportError("字幕未保存：" + err.Error())
		return
	}
	_ = a.save()
	a.notice = "已删除该句"
}

// sentenceEditModal lets the learner manually correct the English text and
// Chinese translation of a single subtitle sentence.
func (a *app) sentenceEditModal(c *ui.Context) {
	if !a.segEdit.open {
		return
	}
	appDialog(c.Key("sentence-edit"), &a.segEdit.open, func() {
		ui.Column(c).Width(520).Gap(space3).Children(func() {
			ui.Text(c, "编辑本句").FontSize(fontHeading).Bold()
			ui.Column(c).FillWidth().Gap(space1).Children(func() {
				caption(c, "原句")
				ui.TextInput(c.Key("sentence-edit-text"), &a.segEdit.text).
					Placeholder("输入英文原句").Label("原句").FillWidth().Height(heightLarge).
					OnSubmit(a.saveSentenceEdit)
			})
			ui.Column(c).FillWidth().Gap(space1).Children(func() {
				caption(c, "译文")
				ui.TextInput(c.Key("sentence-edit-translation"), &a.segEdit.translation).
					Placeholder("可选，输入中文译文").Label("译文").FillWidth().Height(heightLarge).
					OnSubmit(a.saveSentenceEdit)
			})
			ui.Row(c.Key("sentence-edit-actions")).FillWidth().Gap(space2).Justify(ui.End).Children(func() {
				if button(c, "sentence-edit-cancel", "取消", "", secondaryButton).Height(heightLarge).Clicked() {
					a.segEdit = sentenceEditState{}
				}
				canSave := strings.TrimSpace(a.segEdit.text) != ""
				if button(c, "sentence-edit-save", "保存", "", primaryButton).Height(heightLarge).Disabled(!canSave).Clicked() {
					a.saveSentenceEdit()
				}
			})
		})
	})
}
