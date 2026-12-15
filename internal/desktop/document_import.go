package desktop

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"earloop/internal/document"
)

// documentImportState is the document preview shown before anything is
// committed to the library.
type documentImportState struct {
	open            bool
	items           []documentImportItem
	batchGroup      string
	choices         map[string]documentCandidateChoice
	expanded        map[string]bool
	pending         *outcome
	pendingProblems []string
	generation      int
	groupEditor     documentImportGroupEditor
	groupFocus      string
}

type documentImportGroupEditor struct {
	active bool
	path   string
	name   string
	serial int
	err    string
}

type documentImportItem struct {
	Path        string
	Doc         document.Document
	Source      document.Document
	Err         string
	Parsing     bool
	Group       string
	UseBatch    bool
	PDFFirst    string
	PDFLast     string
	TrimHeaders bool
	PDFErr      string
}

type documentCandidateChoice struct {
	Primary  string
	Separate bool
}

type documentImportPayload struct {
	items         []documentImportItem
	media         *outcome
	mediaProblems []string
}

func isDocumentPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt", ".docx", ".pdf":
		return true
	}
	return false
}

func splitDocumentImportPaths(paths []string) (docs, rest []string) {
	seen := map[string]bool{}
	for _, path := range paths {
		path = filepath.Clean(path)
		if seen[path] {
			continue
		}
		seen[path] = true
		if isDocumentPath(path) {
			docs = append(docs, path)
		} else {
			rest = append(rest, path)
		}
	}
	return docs, rest
}

var documentDownloadPrefix = regexp.MustCompile(`^chat_file_[[:alnum:]]+_[0-9]+_`)

// documentImportShortName strips the long download prefix and keeps the name
// short enough for menus and row headers.
func documentImportShortName(item documentImportItem) string {
	base := strings.TrimSuffix(filepath.Base(item.Path), filepath.Ext(item.Path))
	if short := documentDownloadPrefix.ReplaceAllString(base, ""); short != "" {
		base = short
	}
	if utf8.RuneCountInString(base) > 14 {
		base = string([]rune(base)[:14]) + "…"
	}
	return base
}

func documentImportFormat(item documentImportItem) string {
	format := item.Doc.Format
	if format == "" {
		format = strings.TrimPrefix(filepath.Ext(item.Path), ".")
	}
	return strings.ToUpper(format)
}

func documentImportCandidateLabel(item documentImportItem) string {
	return documentImportFormat(item) + " · " + documentImportShortName(item)
}

func (a *app) documentImportDisambiguation(item documentImportItem) string {
	base := documentImportCandidateLabel(item)
	var siblings []documentImportItem
	for _, other := range a.docImport.items {
		if documentImportCandidateLabel(other) == base {
			siblings = append(siblings, other)
		}
	}
	if len(siblings) <= 1 {
		return ""
	}
	dir := filepath.Base(filepath.Dir(item.Path))
	if dir != "" && dir != "." && dir != string(filepath.Separator) {
		unique := true
		for _, other := range siblings {
			if other.Path != item.Path && filepath.Base(filepath.Dir(other.Path)) == dir {
				unique = false
				break
			}
		}
		if unique {
			return " (" + dir + ")"
		}
	}
	for i, other := range siblings {
		if other.Path == item.Path {
			return fmt.Sprintf(" · %d", i+1)
		}
	}
	return ""
}

func (a *app) documentImportItemName(item documentImportItem) string {
	return documentImportShortName(item) + a.documentImportDisambiguation(item)
}

func (a *app) documentImportItemLabel(item documentImportItem) string {
	return documentImportCandidateLabel(item) + a.documentImportDisambiguation(item)
}

func (a *app) documentImportErrorActionName(item documentImportItem) string {
	base := filepath.Base(item.Path)
	for _, other := range a.docImport.items {
		if other.Path != item.Path && filepath.Base(other.Path) == base {
			return a.documentImportItemLabel(item)
		}
	}
	return base
}

func (s *documentImportState) hasMedia() bool {
	return s.pending != nil && len(s.pending.episodes)+len(s.pending.shows) > 0
}

func (a *app) startDocumentGroupEditor(path string) {
	s := &a.docImport
	serial := s.groupEditor.serial + 1
	s.groupEditor = documentImportGroupEditor{active: true, path: path, serial: serial}
	s.groupFocus = "document-group-input"
}

func (a *app) documentGroupMenuFocus(path string) string {
	if path == "" {
		return "document-group-batch"
	}
	return "document-group-item-" + path
}

func (a *app) cancelDocumentGroupEditor() {
	s := &a.docImport
	if !s.groupEditor.active {
		return
	}
	s.groupFocus = a.documentGroupMenuFocus(s.groupEditor.path)
	s.closeGroupEditor()
}

func (s *documentImportState) closeGroupEditor() {
	serial := s.groupEditor.serial + 1
	s.groupEditor = documentImportGroupEditor{serial: serial}
}

func (a *app) createDocumentGroupFromImport() {
	s := &a.docImport
	ed := &s.groupEditor
	if !ed.active {
		return
	}
	name := strings.TrimSpace(ed.name)
	if name == "" {
		return
	}
	if a.groupNameExists(name, "") {
		ed.err = errGroupNameTaken.Error()
		return
	}
	id, err := a.store.CreateGroup(name)
	if err != nil {
		ed.err = groupStoreError(err).Error()
		return
	}
	if err := a.reloadMaterials(); err != nil {
		ed.err = err.Error()
		return
	}
	path := ed.path
	s.groupFocus = a.documentGroupMenuFocus(path)
	s.closeGroupEditor()
	if path == "" {
		s.batchGroup = id
		return
	}
	if index := s.indexOf(path); index >= 0 {
		s.items[index].UseBatch = false
		s.items[index].Group = id
	}
}

func newDocumentImportItem(path string) documentImportItem {
	return documentImportItem{Path: path, UseBatch: true}
}

var documentLessonNumberPrefix = regexp.MustCompile(`^([0-9]+)[.、 -]+`)

func stripLeadingLessonNumber(title, lesson string) string {
	title = strings.TrimSpace(title)
	lesson = strings.TrimSpace(lesson)
	if lesson == "" {
		return title
	}
	m := documentLessonNumberPrefix.FindStringSubmatch(title)
	if m == nil || m[1] != lesson {
		return title
	}
	rest := strings.TrimSpace(title[len(m[0]):])
	if rest == "" {
		return title
	}
	return rest
}

func prepareDocumentImportItem(item *documentImportItem, doc document.Document) {
	item.Source = doc
	item.Doc = doc
	item.Err = ""
	item.PDFErr = ""
	item.PDFFirst = ""
	item.PDFLast = ""
	item.TrimHeaders = false
	if doc.Format == "pdf" {
		item.PDFFirst = "1"
		item.PDFLast = strconv.Itoa(doc.PageCount)
	}
	if doc.LessonNumber != "" {
		item.Doc.Title = stripLeadingLessonNumber(item.Doc.Title, doc.LessonNumber)
	}
}

// applyPDFRange rebuilds the previewed snapshot from the original PDF for the
// chosen page range and header/footer option.
func (a *app) applyPDFRange(path string) {
	s := &a.docImport
	index := s.indexOf(path)
	if index < 0 {
		return
	}
	item := &s.items[index]
	if item.Source.Format != "pdf" || item.Source.PageCount <= 0 {
		return
	}
	first, firstErr := strconv.Atoi(strings.TrimSpace(item.PDFFirst))
	last, lastErr := strconv.Atoi(strings.TrimSpace(item.PDFLast))
	if firstErr != nil || lastErr != nil {
		item.PDFErr = "页码范围无效"
		return
	}
	doc, err := item.Source.PDFRange(first, last, item.TrimHeaders)
	if err != nil {
		item.PDFErr = err.Error()
		return
	}
	doc.Title = item.Doc.Title
	doc.LessonNumber = item.Doc.LessonNumber
	item.Doc = doc
	item.PDFErr = ""
}

func (a *app) normalizeDocumentLesson(path string) {
	s := &a.docImport
	index := s.indexOf(path)
	if index < 0 {
		return
	}
	item := &s.items[index]
	if stripped := stripLeadingLessonNumber(item.Doc.Title, item.Doc.LessonNumber); stripped != item.Doc.Title {
		item.Doc.Title = stripped
	}
}

// workDocumentImport parses documents in the background and prepares any media
// from the same selection, without committing either until the preview is
// confirmed.
func (a *app) workDocumentImport(ctx context.Context, report func(string), docs, rest []string) (outcome, error) {
	payload := &documentImportPayload{}
	for i, path := range docs {
		if err := ctx.Err(); err != nil {
			return outcome{}, err
		}
		report(fmt.Sprintf("正在解析文档 %d/%d：%s", i+1, len(docs), filepath.Base(path)))
		item := newDocumentImportItem(path)
		doc, err := document.Read(path)
		if err != nil {
			item.Err = err.Error()
		} else {
			prepareDocumentImportItem(&item, doc)
		}
		payload.items = append(payload.items, item)
	}
	if len(rest) > 0 {
		if err := ctx.Err(); err != nil {
			return outcome{}, err
		}
		out, err := a.workPaths(ctx, report, rest)
		if err != nil {
			if errors.Is(err, context.Canceled) || ctx.Err() != nil {
				return outcome{}, err
			}
			payload.mediaProblems = append(payload.mediaProblems, err.Error())
		} else {
			payload.media = &out
		}
	}
	return outcome{documentImport: payload}, nil
}

func (a *app) applyDocumentImportPayload(payload *documentImportPayload) {
	if err := a.reloadMaterials(); err != nil {
		a.reportError(err.Error())
	}
	s := &a.docImport
	s.generation++
	s.open = true
	s.items = payload.items
	s.batchGroup = ""
	s.choices = map[string]documentCandidateChoice{}
	s.expanded = map[string]bool{}
	s.pending = payload.media
	s.pendingProblems = payload.mediaProblems
	s.groupEditor = documentImportGroupEditor{}
	s.groupFocus = ""
	a.page = pageImport
}

func (s *documentImportState) indexOf(path string) int {
	for i := range s.items {
		if s.items[i].Path == path {
			return i
		}
	}
	return -1
}

// documentImportGroups groups parsed documents whose bodies match, keeping the
// DOCX candidate first as document.Candidates (and therefore the default main
// text) requires.
func documentImportGroups(items []documentImportItem) [][]int {
	var docs []document.Document
	var indexes []int
	for i := range items {
		if items[i].Parsing || items[i].Err != "" || items[i].Doc.BodyHash == "" {
			continue
		}
		docs = append(docs, items[i].Doc)
		indexes = append(indexes, i)
	}
	var groups [][]int
	for _, candidate := range document.Candidates(docs) {
		var group []int
		for _, j := range candidate {
			group = append(group, indexes[j])
		}
		groups = append(groups, group)
	}
	return groups
}

func (s *documentImportState) groupChoice(hash string, group []int) (primary string, separate bool) {
	if c, ok := s.choices[hash]; ok {
		separate = c.Separate
		for _, index := range group {
			if s.items[index].Path == c.Primary {
				primary = c.Primary
				break
			}
		}
	}
	if primary == "" && len(group) > 0 {
		primary = s.items[group[0]].Path
	}
	return primary, separate
}

func (s *documentImportState) setPrimary(hash, path string) {
	c := s.choices[hash]
	c.Primary = path
	s.choices[hash] = c
}

func (s *documentImportState) setSeparate(hash string, separate bool) {
	c := s.choices[hash]
	c.Separate = separate
	s.choices[hash] = c
}

func (a *app) documentImportIncluded() map[string]bool {
	included := map[string]bool{}
	s := &a.docImport
	for _, group := range documentImportGroups(s.items) {
		if len(group) == 0 {
			continue
		}
		hash := s.items[group[0]].Doc.BodyHash
		primary, separate := s.groupChoice(hash, group)
		if separate {
			for _, index := range group {
				included[s.items[index].Path] = true
			}
			continue
		}
		included[primary] = true
	}
	return included
}

func (a *app) resolveDocumentGroup(item documentImportItem) string {
	if item.UseBatch {
		return a.docImport.batchGroup
	}
	return item.Group
}

func (a *app) documentGroupName(id string) string {
	if id == "" {
		return "未分组"
	}
	for _, group := range a.groups {
		if group.ID == id {
			return group.Name
		}
	}
	return "未分组"
}

func (a *app) documentGroupValid(id string) bool {
	if id == "" {
		return true
	}
	for _, group := range a.groups {
		if group.ID == id {
			return true
		}
	}
	return false
}

func (a *app) documentImportDuplicate(item documentImportItem) string {
	if item.Doc.FileHash == "" && item.Doc.BodyHash == "" {
		return ""
	}
	for _, existing := range a.documents {
		if existing.FileHash == item.Doc.FileHash && existing.BodyHash == item.Doc.BodyHash {
			return "已有《" + existing.Title + "》"
		}
	}
	for _, existing := range a.documents {
		if existing.BodyHash == item.Doc.BodyHash {
			return "正文与《" + existing.Title + "》相同"
		}
	}
	for _, existing := range a.documents {
		if existing.FileHash == item.Doc.FileHash {
			return "同一文件已有《" + existing.Title + "》"
		}
	}
	return ""
}

func documentImportExcerpt(doc document.Document) string {
	for _, p := range doc.Paragraphs {
		if text := strings.Join(strings.Fields(p.Text), " "); text != "" {
			return text
		}
	}
	if len(doc.Sentences) > 0 {
		return doc.Sentences[0].Text
	}
	return ""
}

func (a *app) documentImportCanConfirm() bool {
	s := &a.docImport
	if !s.open || s.groupEditor.active {
		return false
	}
	for _, item := range s.items {
		if item.Parsing || item.Err != "" {
			return false
		}
	}
	included := a.documentImportIncluded()
	if len(included) == 0 && !s.hasMedia() {
		return false
	}
	for path := range included {
		index := s.indexOf(path)
		if index < 0 {
			return false
		}
		item := s.items[index]
		if item.PDFErr != "" || strings.TrimSpace(item.Doc.Title) == "" || len(item.Doc.Sentences) == 0 {
			return false
		}
		if !a.documentGroupValid(a.resolveDocumentGroup(item)) {
			return false
		}
	}
	return true
}

func (a *app) cancelDocumentImport() {
	s := &a.docImport
	s.generation++
	s.open = false
	s.items = nil
	s.batchGroup = ""
	s.choices = nil
	s.expanded = nil
	s.pending = nil
	s.pendingProblems = nil
	s.groupEditor = documentImportGroupEditor{}
	s.groupFocus = ""
}

func (a *app) cancelDocumentImportItem(path string) {
	s := &a.docImport
	index := s.indexOf(path)
	if index < 0 {
		return
	}
	removed := s.items[index].Path
	s.items = append(s.items[:index], s.items[index+1:]...)
	if s.groupEditor.active && s.groupEditor.path == removed {
		s.groupFocus = ""
		s.closeGroupEditor()
	}
	if len(s.items) == 0 && !s.hasMedia() {
		a.cancelDocumentImport()
	}
}

func (a *app) retryDocumentImport(path string) {
	s := &a.docImport
	index := s.indexOf(path)
	if index < 0 || s.items[index].Parsing {
		return
	}
	generation := s.generation
	s.items[index].Parsing = true
	s.items[index].Err = ""
	a.background(func() {
		doc, err := document.Read(path)
		a.post(func() {
			if !a.docImport.open || a.docImport.generation != generation {
				return
			}
			index := a.docImport.indexOf(path)
			if index < 0 {
				return
			}
			item := &a.docImport.items[index]
			item.Parsing = false
			if err != nil {
				item.Doc = document.Document{}
				item.Source = document.Document{}
				item.PDFFirst, item.PDFLast, item.PDFErr = "", "", ""
				item.TrimHeaders = false
				item.Err = err.Error()
				return
			}
			prepareDocumentImportItem(item, doc)
		})
	}, func() {})
}

func (a *app) confirmDocumentImport() {
	if !a.documentImportCanConfirm() {
		return
	}
	s := &a.docImport
	included := a.documentImportIncluded()
	imported := map[string]bool{}
	cover := a.importCoverFile
	coverUsed := false
	failed := map[string]string{}
	var failures []string
	for _, item := range s.items {
		if !included[item.Path] {
			continue
		}
		doc := item.Doc
		doc.LessonNumber = strings.TrimSpace(doc.LessonNumber)
		doc.Title = stripLeadingLessonNumber(strings.TrimSpace(doc.Title), doc.LessonNumber)
		group := a.resolveDocumentGroup(item)
		if !a.documentGroupValid(group) {
			failed[item.Path] = "分组不存在"
			failures = append(failures, filepath.Base(item.Path)+"：分组不存在")
			continue
		}
		id, err := a.store.ImportDocument(doc, group)
		if err != nil {
			failed[item.Path] = err.Error()
			failures = append(failures, filepath.Base(item.Path)+"："+err.Error())
			continue
		}
		if cover != "" {
			if err := a.store.SetMaterialCover(id, cover); err != nil {
				a.reportError("封面未保存：" + err.Error())
			} else {
				coverUsed = true
			}
		}
		imported[item.Path] = true
	}
	importedCount := len(imported)
	if err := a.reloadMaterials(); err != nil {
		a.reportError(err.Error())
	}
	if len(failures) > 0 {
		var kept []documentImportItem
		for _, item := range s.items {
			if msg, ok := failed[item.Path]; ok {
				item.Err = msg
				item.Doc = document.Document{}
				kept = append(kept, item)
			}
		}
		s.items = kept
		if len(s.items) == 0 {
			a.cancelDocumentImport()
		}
		a.notice = "部分文档未导入：" + strings.Join(failures, "；")
		return
	}
	pending := s.pending
	if !s.hasMedia() {
		pending = nil
	}
	problems := s.pendingProblems
	a.cancelDocumentImport()
	if pending != nil {
		out := *pending
		out.stay = true
		out.documentImport = nil
		if cover != "" {
			for i := range out.episodes {
				out.episodes[i].coverFile = cover
				coverUsed = true
			}
		}
		a.applyOutcome(out)
	}
	if coverUsed {
		a.clearImportCover()
	}
	if err := a.reloadMaterials(); err != nil {
		a.reportError(err.Error())
	}
	a.page = pageLibrary
	if importedCount > 0 {
		part := fmt.Sprintf("已添加 %d 份文档", importedCount)
		if a.notice != "" {
			a.notice = part + "；" + a.notice
		} else {
			a.notice = part + "。"
		}
	}
	if len(problems) > 0 {
		if strings.HasSuffix(a.notice, "。") {
			a.notice = strings.TrimSuffix(a.notice, "。") + "；"
		}
		a.notice += "未处理：" + strings.Join(problems, "；")
	}
}
