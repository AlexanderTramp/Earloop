package desktop

import (
	"fmt"
	"strings"

	"earloop/internal/document"
	"github.com/egoist/mygo/ui"
)

// documentReaderState is the open text document and the learner's place in
// it. The snapshot stays in memory; opening and saving are actions, never part
// of a build pass.
type documentReaderState struct {
	id      string
	doc     document.Document
	current int
	saved   string
	loading bool
	scroll  bool
	focus   bool
	request int
	list    ui.ListState
	speech  documentSpeechState
}

// openDocument opens one stored reading document at the sentence last read.
// The snapshot is read off the UI thread; a result is applied only while it is
// still the request for the page that is showing. Opening leaves the player,
// the current episode and its session untouched.
func (a *app) openDocument(id string) {
	if a.store == nil || id == "" {
		return
	}
	request := a.reader.request + 1
	a.reader = documentReaderState{id: id, loading: true, request: request}
	a.page = pageDocument
	var d document.Document
	var sentence string
	var err error
	a.background(func() {
		d, sentence, err = a.store.ReadDocument(id)
	}, func() {
		a.finishOpenDocument(id, request, d, sentence, err)
	})
}

// finishOpenDocument applies a snapshot if the learner is still waiting for
// this document on the reading page; leaving the page or choosing another
// document discards the old result.
func (a *app) finishOpenDocument(id string, request int, d document.Document, sentence string, err error) {
	if a.reader.request != request || a.reader.id != id || a.page != pageDocument {
		return
	}
	if err != nil {
		a.reader = documentReaderState{request: request}
		a.reportError("文档无法打开：" + err.Error())
		a.page = pageLibrary
		return
	}
	current := 0
	for i := range d.Sentences {
		if d.Sentences[i].ID == sentence {
			current = i
			break
		}
	}
	a.reader = documentReaderState{
		id:      id,
		doc:     d,
		current: current,
		saved:   sentence,
		scroll:  true,
		focus:   true,
		request: request,
	}
}

// leaveDocument returns to the material library and invalidates any open
// request still in flight.
func (a *app) leaveDocument() {
	a.reader.request++
	a.reader = documentReaderState{request: a.reader.request}
	a.page = pageLibrary
}

// documentTitle names the document while its snapshot is still loading.
func (a *app) documentTitle(id string) string {
	for _, d := range a.documents {
		if d.ID == id && strings.TrimSpace(d.Title) != "" {
			return d.Title
		}
	}
	return "阅读"
}

// saveDocumentPosition stores the sentence chosen by a click or the keyboard.
// It runs as the list's change action, after the choice was written and before
// the next rebuild.
func (a *app) saveDocumentPosition() {
	r := &a.reader
	if a.store == nil || r.id == "" || r.current < 0 || r.current >= len(r.doc.Sentences) {
		return
	}
	id := r.doc.Sentences[r.current].ID
	if id == r.saved {
		return
	}
	if err := a.store.SaveReadingPosition(r.id, id); err != nil {
		a.reportError("阅读位置未保存：" + err.Error())
		return
	}
	r.saved = id
}

// documentFrame keeps narration beside the text when a document is ready.
func (a *app) documentFrame(c *ui.Context, body func()) {
	if vibrantOn && !a.reader.loading && a.reader.id != "" && len(a.reader.doc.Sentences) > 0 {
		width, _ := c.Size()
		ui.Row(c.Key("reading-toolbar")).FillWidth().AlignItems(ui.Center).Gap(space3).Children(func() {
			backButton(c, "document-back", "返回素材库").OnClick(a.leaveDocument)
			ui.Text(c, a.reader.doc.Title).FontSize(17).Bold().SingleLine().Grow(1).MinWidth(0)
		})
		ui.Row(c.Key("document-reading")).Grow(1).FillWidth().Gap(20).Children(func() {
			ui.Column(c).Grow(1).FillHeight().MinWidth(0).Children(body)
			softCard(ui.Column(c.Key("reader-controls")).Width(min(400, width*.30)).FillHeight().Padding(24).Gap(18).Radius(26)).Children(func() {
				ui.Text(c, "离线合成朗读控制").FontSize(19).Bold()
				r := &a.reader
				progressBar(c, float32(r.current+1)/float32(len(r.doc.Sentences)))
				caption(c, fmt.Sprintf("第 %d / %d 句", r.current+1, len(r.doc.Sentences)))
				ui.Box(c).Grow(1)
				a.documentSpeechAction(c)
			})
		})
		return
	}
	ui.Row(c.Key("document-reading")).Grow(1).FillWidth().Justify(ui.Center).Children(func() {
		ui.Column(c.Key("document-column")).Width(formContentWidth).FillHeight().Gap(space4).Children(func() {
			backButton(c, "document-back", "返回素材库").AlignSelf(ui.Start).OnClick(a.leaveDocument)
			body()
		})
	})
}

// documentPage restores the selected sentence and saves mouse or keyboard changes.
func (a *app) documentPage(c *ui.Context) {
	if a.store == nil {
		return
	}
	r := &a.reader
	switch {
	case r.loading:
		a.documentFrame(c, func() {
			pageHeader(c, a.documentTitle(r.id), "")
			note(c, "正在打开…")
		})
		return
	case r.id == "" || len(r.doc.Sentences) == 0:
		a.documentFrame(c, func() {
			pageHeader(c, "阅读", "")
			emptyState(c, "text", "没有可阅读的文档。", nil)
		})
		return
	}
	a.documentFrame(c, func() {
		if !vibrantOn {
			ui.Row(c.Key("document-head")).FillWidth().Gap(space3).AlignItems(ui.Start).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Children(func() {
					pageHeader(c, r.doc.Title, fmt.Sprintf("第 %d / %d 句", r.current+1, len(r.doc.Sentences)))
				})
				a.documentSpeechAction(c)
			})
		}
		if !ghostBuild {
			r.list.Key = func(i int) any { return r.doc.Sentences[i].ID }
			r.list.Label = func(i int) string { return r.doc.Sentences[i].Text }
			r.list.Selected = &r.current
			r.list.KeepAccent = true
			r.list.SelectionColor = selectedFill()
			if r.scroll {
				r.list.ScrollTo(r.current, ui.Center)
				r.scroll = false
			}
		}
		el := ui.List(c.Key("document-sentences"), ghostListState(&r.list), len(r.doc.Sentences)).Grow(1).FillWidth().Gap(space1).
			Label("文档正文").OnChange(a.saveDocumentPosition)
		if vibrantOn {
			el.Padding(32, 40).Radius(26).Gap(16)
			softCard(el)
		}
		el.Rows(func(row ui.ListRow) {
			ctx := row.Context
			s := r.doc.Sentences[row.Index]
			line := ui.Row(ctx).FillWidth().Padding(space3, space4).AlignItems(ui.Start)
			if vibrantOn {
				line.Padding(18, 20).Radius(16).Background(well).Border(2, ui.Transparent)
				if row.Selected() {
					line.Background(accentSoft).Border(2, accent)
				}
			}
			line.Children(func() {
				if !vibrantOn && row.Selected() {
					selectionEdge(ctx, true)
				}
				ui.Text(ctx, s.Text).FillWidth().Grow(1).MinWidth(0).FontSize(fontTitle).LineHeight(1.7).TextAlign(ui.Start)
			})
		})
		if r.focus {
			r.list.Handle.Focus(c)
			r.focus = false
		}
	})
	a.documentSpeechModal(c)
}
