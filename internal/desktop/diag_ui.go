package desktop

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// diagUI is the diagnosis panel's state. Core's diagnosticState embeds it, so
// the open panel can be reached from any page without changing the page, the
// player or the practice session behind it.
type diagUI struct {
	uiOpen      bool
	uiCard      bool
	uiKinds     map[string]bool
	uiScope     int
	uiRange     int
	uiSelected  string
	uiUnsure    bool
	uiTask      string
	uiTaskDone  bool
	uiFacts     []string
	uiChecks    []string
	uiChecking  bool
	uiCheckDone bool
	uiCheckSeq  int
	uiCheckStop context.CancelFunc
	uiCardData  diagCardData
}

// Phenomenon scopes.
const (
	diagScopeOnly = iota
	diagScopeAll
	diagScopeUnsure
)

// Time ranges offered for the related operations.
const (
	diagRangeRecent15 = iota
	diagRangeLastUse
	diagRangeToday
	diagRangeUnsure
	diagRangeReplay
)

type diagPhenomenon struct {
	key, label string
	kinds      []string // empty matches every kind
	speech     bool     // match speech operations by their recorded source
}

// diagPhenomena are the symptoms a learner can pick, in the order of the
// panel. They are the only descriptions that can reach a feedback card.
var diagPhenomena = []diagPhenomenon{
	{"play", "播放不了", []string{"play"}, false},
	{"sound", "没有声音", []string{"play"}, false},
	{"sub", "字幕有问题", []string{"sub"}, false},
	{"download", "下载不了", []string{"download"}, false},
	{"import", "导入失败", []string{"download", "other"}, false},
	{"speech", "听单词/朗读", []string{"play"}, true},
	{"crash", "卡住或闪退", nil, false},
	{"other", "其他", nil, false},
}

// diagSpeechSources are the fixed source categories of local speech playback
// and document narration. Their operations are recorded as play operations,
// but they are not ordinary media playback and must not inherit the player
// snapshot.
var diagSpeechSources = map[string]bool{
	"单词朗读": true, "例句朗读": true, "短语朗读": true, "文档朗读": true,
	"听单词": true, "单词": true, "朗读": true,
}

func diagSpeechOp(op diagOp) bool {
	if !diagSpeechSources[op.Source] {
		return false
	}
	return op.Kind == "play" || op.Kind == "other"
}

func diagPhenomenonMatches(p diagPhenomenon, op diagOp) bool {
	if p.speech {
		return diagSpeechOp(op)
	}
	if p.key == "sound" && diagSpeechOp(op) {
		return true
	}
	if len(p.kinds) == 0 {
		return true
	}
	for _, kind := range p.kinds {
		if kind == op.Kind {
			return true
		}
	}
	return false
}

type diagRangeOption struct {
	value int
	label string
}

var diagRanges = []diagRangeOption{
	{diagRangeRecent15, "过去 15 分钟"},
	{diagRangeLastUse, "上次使用"},
	{diagRangeToday, "今天"},
	{diagRangeUnsure, "不确定"},
}

// diagRangeChoices adds 本次记录 only while a capture window exists.
func (a *app) diagRangeChoices() []diagRangeOption {
	_, replay := a.diagReplay()
	out := make([]diagRangeOption, 0, len(diagRanges)+1)
	for _, r := range diagRanges {
		if r.value == diagRangeUnsure && replay {
			out = append(out, diagRangeOption{diagRangeReplay, "本次记录"})
		}
		out = append(out, r)
	}
	return out
}

var diagScopes = []struct {
	value int
	label string
}{
	{diagScopeOnly, "仅这一集"},
	{diagScopeAll, "其他素材也一样"},
	{diagScopeUnsure, "不确定"},
}

// diagCardData is what the feedback card shows, frozen when it is generated.
// The visible card stays short enough for one photograph; the copied summary
// carries the detailed evidence.
type diagCardData struct {
	title       string
	phenomena   string
	scope       string
	at          time.Time
	timeDisplay string
	timeLine    string
	rangeLabel  string
	selected    bool
	selectedOp  diagOp
	trail       string
	normal      string
	abnormal    string
	unsure      bool
	candidates  int
	summary     []string
	facts       []string
	checks      []string
	checkDone   bool
	hint        string
	code        string
	evidence    diagEvidence
	hasEvidence bool
	unknownTech bool
	recovered   bool
	cancelled   bool
}

// diagQuickCheckFn is replaced by tests so no test ever reaches the network.
var diagQuickCheckFn = diagCheckSelected

// diagUIBackground runs the quick check. Tests replace it to control when a
// result is delivered and to exercise cancellation without sleeping.
var diagUIBackground = func(a *app, work, done func()) {
	a.background(work, done)
}

// diagKindLabel names an operation kind.
func diagKindLabel(kind string) string {
	switch kind {
	case "play":
		return "播放"
	case "sub":
		return "字幕"
	case "download":
		return "下载"
	case "other":
		return "其他"
	}
	return "未知"
}

// diagStatusLabel names an operation status.
func diagStatusLabel(status string) string {
	switch status {
	case "running":
		return "进行中"
	case "waiting":
		return "等待中"
	case "ok":
		return "完成"
	case "failed":
		return "失败"
	case "cancelled":
		return "已取消"
	}
	return "未知"
}

func diagRangeLabel(value int) string {
	if value == diagRangeReplay {
		return "本次记录"
	}
	for _, r := range diagRanges {
		if r.value == value {
			return r.label
		}
	}
	return diagRanges[0].label
}

func diagScopeLabel(value int) string {
	for _, s := range diagScopes {
		if s.value == value {
			return s.label
		}
	}
	return "不确定"
}

func diagOpTime(op diagOp) time.Time {
	if !op.At.IsZero() {
		return op.At
	}
	return op.Start
}

func diagOpStart(op diagOp) time.Time {
	if !op.Start.IsZero() {
		return op.Start
	}
	return op.At
}

// diagTimezoneLabel names the local UTC offset of t, as UTC+8 or UTC+5:30.
func diagTimezoneLabel(t time.Time) string {
	_, offset := t.Zone()
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	hours, minutes := offset/3600, (offset%3600)/60
	if minutes == 0 {
		return fmt.Sprintf("UTC%s%d", sign, hours)
	}
	return fmt.Sprintf("UTC%s%d:%02d", sign, hours, minutes)
}

// phenomenonForKind picks the symptom a programmatic entry means: a task
// failure names its kind, the player's more menu names play, and settings
// opens with no symptom chosen.
func phenomenonForKind(kind string) string {
	if kind == "" {
		return ""
	}
	for _, p := range diagPhenomena {
		if p.key == kind {
			return p.key
		}
	}
	for _, p := range diagPhenomena {
		for _, k := range p.kinds {
			if k == kind {
				return p.key
			}
		}
	}
	return "other"
}

// openDiagnosis opens the shared diagnosis panel. An empty kind is the
// settings entry, with no symptom chosen; id is a preselected task operation.
// Opening only reads the current snapshot: it never starts a check, writes a
// file or uses the network.
func (a *app) openDiagnosis(kind, id string) {
	s := &a.diag
	a.diagCancelCheck()
	s.uiOpen, s.uiCard = true, false
	s.uiKinds = map[string]bool{}
	if key := phenomenonForKind(kind); key != "" {
		s.uiKinds[key] = true
	}
	s.uiScope = diagScopeUnsure
	s.uiRange = diagRangeRecent15
	s.uiSelected, s.uiUnsure = "", false
	s.uiTask, s.uiTaskDone = id, id == ""
	s.uiCardData = diagCardData{}
	if id != "" {
		a.diagSelectTask(id)
	}
	s.uiFacts = append([]string(nil), a.diagSnapshot()...)
	s.uiChecks = nil
	s.uiCheckDone, s.uiChecking, s.uiCheckStop = false, false, nil
}

// diagSelectTask preselects the newest operation of the task when it is
// already in the local journal.
func (a *app) diagSelectTask(id string) {
	if id == "" {
		return
	}
	for _, op := range a.diagHistory() {
		if op.ID == id || op.Parent == id {
			a.diag.uiSelected = op.ID
			a.diag.uiUnsure = false
			a.diag.uiTaskDone = true
			if at := diagOpTime(op); !at.IsZero() && at.Before(time.Now().Add(-15*time.Minute)) {
				a.diag.uiRange = diagRangeUnsure
			}
			return
		}
	}
}

// diagCancelCheck cancels an in-flight quick check and makes any later answer
// from it stale.
func (a *app) diagCancelCheck() {
	s := &a.diag
	s.uiCheckSeq++
	if s.uiCheckStop != nil {
		s.uiCheckStop()
		s.uiCheckStop = nil
	}
	s.uiChecking = false
}

// diagClearCheck cancels the quick check and forgets its result.
func (a *app) diagClearCheck() {
	a.diagCancelCheck()
	a.diag.uiChecks = nil
	a.diag.uiCheckDone = false
}

// diagFilterChanged drops a check whose captured operation set no longer
// matches the filters, and forgets a selection outside the new candidate set.
func (a *app) diagFilterChanged() {
	a.diagClearCheck()
	s := &a.diag
	if s.uiSelected == "" {
		return
	}
	for _, op := range a.diagFilteredOps() {
		if op.ID == s.uiSelected {
			return
		}
	}
	s.uiSelected = ""
}

// diagStartQuickCheck runs the explicit quick check. It captures the filtered
// operations and the data directory before leaving the UI thread, and its
// result is accepted only while this check is still the current one.
func (a *app) diagStartQuickCheck() {
	s := &a.diag
	a.diagCancelCheck()
	ops := a.diagFilteredOps()
	dataDir := a.dataDir
	ctx, cancel := context.WithCancel(context.Background())
	s.uiCheckStop = cancel
	s.uiChecking, s.uiCheckDone = true, false
	s.uiChecks = nil
	seq := s.uiCheckSeq
	run := diagQuickCheckFn
	var lines []string
	diagUIBackground(a, func() {
		lines = run(ctx, dataDir, ops)
	}, func() {
		if seq != s.uiCheckSeq {
			return
		}
		s.uiChecking = false
		s.uiCheckStop = nil
		if ctx.Err() != nil {
			return
		}
		s.uiChecks = append([]string(nil), lines...)
		s.uiCheckDone = true
	})
}

// diagKindSelected reports whether a symptom is picked.
func (a *app) diagKindSelected(key string) bool { return a.diag.uiKinds[key] }

// diagAnyKind reports whether a symptom is picked at all.
func (a *app) diagAnyKind() bool { return len(a.diag.uiKinds) > 0 }

// diagAllowedKinds is the set of operation kinds the picked symptoms relate
// to; ok is false when every kind is relevant. The speech symptom narrows to
// its recorded sources in diagFilteredOps instead of widening to every play
// operation.
func (a *app) diagAllowedKinds() (map[string]bool, bool) {
	if len(a.diag.uiKinds) == 0 {
		return nil, false
	}
	allowed := map[string]bool{}
	for _, p := range diagPhenomena {
		if !a.diag.uiKinds[p.key] {
			continue
		}
		if len(p.kinds) == 0 {
			return nil, false
		}
		for _, kind := range p.kinds {
			allowed[kind] = true
		}
	}
	if len(allowed) == 0 {
		return nil, false
	}
	return allowed, true
}

func (a *app) diagMatchesSymptoms(op diagOp) bool {
	if len(a.diag.uiKinds) == 0 {
		return true
	}
	for _, p := range diagPhenomena {
		if a.diag.uiKinds[p.key] && diagPhenomenonMatches(p, op) {
			return true
		}
	}
	return false
}

// diagFilteredOps is the journal narrowed to the chosen symptoms and time
// range, newest first. The summary of downloads is built from exactly this.
func (a *app) diagFilteredOps() []diagOp {
	ops := a.diagRangeOps()
	now := time.Now()
	out := make([]diagOp, 0, len(ops))
	for _, op := range ops {
		if !a.diagMatchesSymptoms(op) {
			continue
		}
		at := diagOpTime(op)
		switch a.diag.uiRange {
		case diagRangeRecent15:
			if at.Before(now.Add(-15 * time.Minute)) {
				continue
			}
		case diagRangeLastUse:
			if !op.Previous {
				continue
			}
		case diagRangeToday:
			y1, m1, d1 := at.Local().Date()
			y2, m2, d2 := now.Local().Date()
			if y1 != y2 || m1 != m2 || d1 != d2 {
				continue
			}
		case diagRangeUnsure:
			// Keep every retained operation as the candidate range.
		case diagRangeReplay:
			// The capture window already bounds the candidate range.
		}
		out = append(out, op)
	}
	return out
}

// diagRangeOps returns the operations of the chosen time range. 本次记录 reads
// only the capture window; every other range reads the ordinary journal.
func (a *app) diagRangeOps() []diagOp {
	if a.diag.uiRange == diagRangeReplay {
		ops, ok := a.diagReplay()
		if !ok {
			return nil
		}
		return ops
	}
	return a.diagHistory()
}

// diagDownloadSummary returns the download summary for the filtered
// operations when a download symptom is chosen. Only download operations
// enter it, even when another kind shared the filter or the task family.
func (a *app) diagDownloadSummary(filtered []diagOp) []string {
	if !a.diag.uiKinds["download"] && !a.diag.uiKinds["import"] {
		return nil
	}
	downloads := make([]diagOp, 0, len(filtered))
	for _, op := range filtered {
		if op.Kind == "download" {
			downloads = append(downloads, op)
		}
	}
	if len(downloads) == 0 {
		return nil
	}
	return diagSummary(downloads)
}

// diagOpLabel is the one-line label of a candidate operation in the list.
func diagOpLabel(op diagOp) string {
	parts := []string{}
	if at := diagOpTime(op); !at.IsZero() {
		parts = append(parts, at.Local().Format("15:04:05"))
	}
	parts = append(parts, diagKindLabel(op.Kind))
	if op.Source != "" {
		parts = append(parts, op.Source)
	}
	if op.Stage != "" {
		parts = append(parts, op.Stage)
	}
	parts = append(parts, diagStatusLabel(op.Status))
	if op.Code != "" {
		parts = append(parts, op.Code)
	}
	if op.Previous {
		parts = append(parts, "上次会话")
	}
	return strings.Join(parts, " · ")
}

// diagPhenomenaText names the picked symptoms, in the panel's order.
func (a *app) diagPhenomenaText() string {
	var labels []string
	for _, p := range diagPhenomena {
		if a.diag.uiKinds[p.key] {
			labels = append(labels, p.label)
		}
	}
	if len(labels) == 0 {
		return "未选择具体现象"
	}
	return strings.Join(labels, "、")
}

// diagCardTitle names the kind of diagnosis card from the picked symptoms.
func (a *app) diagCardTitle() string {
	download := a.diag.uiKinds["download"] || a.diag.uiKinds["import"]
	sub := a.diag.uiKinds["sub"]
	speech := a.diag.uiKinds["speech"]
	play := a.diag.uiKinds["play"] || a.diag.uiKinds["sound"]
	switch {
	case speech && !download && !sub && !a.diag.uiKinds["play"]:
		return "朗读诊断"
	case download && !sub && !play:
		return "下载诊断"
	case sub && !download && !play:
		return "字幕诊断"
	case play && !download && !sub:
		return "播放诊断"
	}
	return "问题反馈"
}

// diagSnapshotWanted says whether the current playback/subtitle snapshot
// belongs on the card: a pure download report must not mix in the player.
func (a *app) diagSnapshotWanted() bool {
	if len(a.diag.uiKinds) == 0 {
		return false
	}
	for _, p := range diagPhenomena {
		if !a.diag.uiKinds[p.key] {
			continue
		}
		if p.key != "download" && p.key != "import" && p.key != "speech" {
			return true
		}
	}
	return false
}

// diagPanelFactsWanted keeps the panel's current-state block from mixing an
// unrelated media player snapshot into a speech-only report. The captured
// snapshot is still kept, so switching back to a media symptom shows it again.
func (a *app) diagPanelFactsWanted() bool {
	if !a.diag.uiUnsure && a.diag.uiSelected != "" {
		for _, op := range a.diagFilteredOps() {
			if op.ID == a.diag.uiSelected && diagSpeechOp(op) {
				return false
			}
		}
	}
	if a.diag.uiKinds["speech"] {
		for _, p := range diagPhenomena {
			if p.key == "speech" || p.key == "download" || p.key == "import" {
				continue
			}
			if a.diag.uiKinds[p.key] {
				return true
			}
		}
		return false
	}
	return true
}

// diagCardHint is the one suggested next step on the card.
func diagWriteFailure(op diagOp) bool {
	if op.Dependency == "磁盘" || op.Code == "DL-WRITE" {
		return true
	}
	for _, text := range []string{op.Stage, op.Code} {
		for _, word := range []string{"写入", "保存", "权限", "空间"} {
			if strings.Contains(text, word) {
				return true
			}
		}
	}
	return false
}

func diagCardHint(op *diagOp, unsure, recording bool, candidates int) string {
	if op != nil {
		switch op.Status {
		case "failed", "cancelled":
			if diagWriteFailure(*op) {
				return "检查素材保存目录的写入权限后按原方式重试"
			}
			if op.Dependency != "" {
				return "检查「" + op.Dependency + "」的状态后按原方式重试"
			}
			return "按原方式重试一次，并保留新的分类码"
		case "waiting", "running":
			return "等待这一步完成；若 1 分钟没有进展，再按原方式重试"
		}
		return "把这张卡片发给开发者，并说明你看到的现象"
	}
	if unsure {
		return "把候选项和这张卡片发给开发者，并说明你看到的现象"
	}
	if recording {
		return "继续操作，停止记录后再生成反馈卡"
	}
	if candidates == 0 {
		return "点「开始记录 60 秒」，再操作一次后生成反馈卡"
	}
	return "把这张卡片发给开发者，并说明你看到的现象"
}

// diagCardNextHint prefers the concrete next step attached to the selected
// operation's technical evidence, while keeping recovered, cancelled and
// unselected cases from claiming a failure that is no longer current.
func diagCardNextHint(op *diagOp, ev diagEvidence, hasEvidence bool, recovered, cancelled, unsure, recording bool, candidates int) string {
	if op != nil {
		if cancelled {
			return "操作已取消；如需定位，请按原方式重试一次"
		}
		if recovered {
			return "当时失败已恢复；若仍异常，请按原方式重试一次并保留新的分类码"
		}
		if hasEvidence && strings.TrimSpace(ev.Hint) != "" {
			return strings.TrimSpace(ev.Hint)
		}
	}
	return diagCardHint(op, unsure, recording, candidates)
}

// diagOpRecovered reports a failure followed by a later confirmed success on
// the same operation. It never treats an unrelated later operation as a cause.
func diagOpRecovered(op diagOp) bool {
	if op.Status == "failed" || op.Status == "cancelled" {
		return false
	}
	failed, recovered := false, false
	for _, entry := range diagCleanTrail(op.Trail, op.At) {
		switch entry.Status {
		case "failed":
			failed, recovered = true, false
		case "ok":
			if failed {
				recovered = true
			}
		}
	}
	return failed && recovered
}

// diagCardOperationLine is the plain Chinese operation conclusion derived
// from the selected operation's preset evidence.
func diagCardOperationLine(card diagCardData) string {
	if !card.selected {
		return ""
	}
	if card.cancelled {
		return "已取消"
	}
	if card.hasEvidence {
		return card.evidence.Stage
	}
	if card.unknownTech || card.selectedOp.Status == "failed" {
		return "未确认"
	}
	return ""
}

// diagCardTechnicalLine is the exact technical branch summary, never raw text.
func diagCardTechnicalLine(card diagCardData) string {
	if !card.selected {
		return ""
	}
	if card.hasEvidence {
		return card.evidence.Technical
	}
	if card.unknownTech || card.selectedOp.Status == "failed" {
		return "未分类"
	}
	return ""
}

// diagOpMetadata fills the card's detail from one selected operation's trail.
func diagOpMetadata(op diagOp) (trail, normal, abnormal, code string) {
	trail = diagTrail(op)
	if trail == "" {
		trail = strings.TrimSpace(op.Stage + " · " + diagStatusLabel(op.Status))
	}
	for _, entry := range op.Trail {
		switch entry.Status {
		case "ok":
			normal = strings.TrimSpace(entry.Stage + " · " + diagStatusLabel(entry.Status))
			abnormal = ""
		case "failed", "waiting", "running", "cancelled":
			abnormal = strings.TrimSpace(entry.Stage + " · " + diagStatusLabel(entry.Status))
		}
	}
	if op.Code != "" {
		code = op.Code
	} else {
		code = diagRecoveredFailureCode(op)
	}
	if normal == "" {
		normal = "未确认"
	}
	if abnormal == "" {
		if op.Status != "ok" {
			abnormal = strings.TrimSpace(op.Stage + " · " + diagStatusLabel(op.Status))
		} else {
			abnormal = "没有未恢复的异常步骤"
		}
	}
	return trail, normal, abnormal, code
}

// diagRecoveredFailureCode returns the code of a real failure only when a
// later confirmed success recovered it. Waiting and cancelled steps that were
// superseded by later progress stay in the trail but are not current errors.
func diagRecoveredFailureCode(op diagOp) string {
	if op.Status == "failed" || op.Status == "cancelled" {
		return ""
	}
	failed, recovered := false, false
	code := ""
	for _, entry := range op.Trail {
		switch entry.Status {
		case "failed":
			failed, recovered = true, false
			if entry.Code != "" {
				code = entry.Code
			}
		case "ok":
			if failed {
				recovered = true
			}
		}
	}
	if failed && recovered {
		return code
	}
	return ""
}

// diagScopedOps narrows filtered operations to the chosen operation's family
// (its ancestors and subtasks), so a selected card never sums unrelated tasks.
func diagScopedOps(all, filtered []diagOp, selected diagOp) []diagOp {
	ids := map[string]bool{selected.ID: true}
	for id := selected.Parent; id != ""; {
		if ids[id] {
			break
		}
		ids[id] = true
		found := false
		for _, op := range all {
			if op.ID == id {
				id, found = op.Parent, true
				break
			}
		}
		if !found {
			break
		}
	}
	for changed := true; changed; {
		changed = false
		for _, op := range filtered {
			if op.Parent != "" && ids[op.Parent] && !ids[op.ID] {
				ids[op.ID] = true
				changed = true
			}
		}
	}
	out := make([]diagOp, 0, len(ids))
	for _, op := range filtered {
		if ids[op.ID] {
			out = append(out, op)
		}
	}
	return out
}

// diagGenerateCard freezes the current evidence into the feedback card.
func (a *app) diagGenerateCard() {
	s := &a.diag
	filtered := a.diagFilteredOps()
	now := time.Now()
	card := diagCardData{
		title:      a.diagCardTitle(),
		phenomena:  a.diagPhenomenaText(),
		scope:      diagScopeLabel(s.uiScope),
		at:         now,
		rangeLabel: diagRangeLabel(s.uiRange),
		unsure:     s.uiUnsure,
		candidates: len(filtered),
		checks:     append([]string(nil), s.uiChecks...),
		checkDone:  s.uiCheckDone,
	}
	var selected *diagOp
	if !s.uiUnsure && s.uiSelected != "" {
		for i := range filtered {
			if filtered[i].ID == s.uiSelected {
				copied := filtered[i]
				selected = &copied
				break
			}
		}
	}
	if a.diagSnapshotWanted() && !(selected != nil && diagSpeechOp(*selected)) {
		card.facts = append([]string(nil), s.uiFacts...)
	}
	summaryOps := filtered
	if selected != nil {
		summaryOps = diagScopedOps(a.diagRangeOps(), filtered, *selected)
	} else if s.uiUnsure {
		summaryOps = filtered
	}
	card.summary = a.diagDownloadSummary(summaryOps)
	if selected != nil {
		card.selected = true
		card.selectedOp = *selected
		card.trail, card.normal, card.abnormal, card.code = diagOpMetadata(*selected)
		card.recovered = diagOpRecovered(*selected)
		card.cancelled = selected.Status == "cancelled"
		card.evidence, card.hasEvidence = diagEvidenceFor(card.code)
		if card.code != "" && !card.hasEvidence {
			card.unknownTech = true
		}
	}
	timeAt := now
	if selected != nil && !diagOpStart(*selected).IsZero() {
		timeAt = diagOpStart(*selected)
	}
	local := timeAt.Local()
	tz := diagTimezoneLabel(local)
	card.timeDisplay = local.Format("01 月 02 日 15:04") + " " + tz
	card.timeLine = local.Format("01 月 02 日 15:04:05") + " " + tz + " · " + card.rangeLabel
	if selected != nil {
		card.timeLine = "操作 " + local.Format("01 月 02 日 15:04:05") + " " + tz + " · " + card.rangeLabel
	}
	// A cancelled or closed check no longer belongs to the card.
	recording := a.diagRecording()
	a.diagCancelCheck()
	card.hint = diagCardNextHint(selected, card.evidence, card.hasEvidence, card.recovered, card.cancelled, card.unsure, recording, card.candidates)
	s.uiCardData = card
	s.uiOpen, s.uiCard = false, true
}

// diagToggleKind toggles one symptom of the panel.
func (a *app) diagToggleKind(key string) {
	if a.diag.uiKinds == nil {
		a.diag.uiKinds = map[string]bool{}
	}
	if a.diag.uiKinds[key] {
		delete(a.diag.uiKinds, key)
	} else {
		a.diag.uiKinds[key] = true
	}
}

// diagPill is a quiet selectable pill for a symptom or scope.
func diagPill(c *ui.Context, key, label string, on bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(heightControl).Padding(0, space3).Radius(radiusControl).Border(1, line).FontSize(fontSmall).TextColor(muted)
	switch {
	case on:
		b.Background(accentSoft).BorderColor(accent).TextColor(accentFg).Bold()
	case b.Hovered():
		b.Background(well).TextColor(ink)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(fontSmall).SingleLine()
	})
	return b
}

// diagSection heads a block of the panel.
func diagSection(c *ui.Context, heading string, body func()) {
	ui.Column(c).FillWidth().Gap(space2).Children(func() {
		ui.Text(c, heading).FontSize(fontTitle).Bold()
		body()
	})
}

// diagPanelModal is the diagnosis panel: choose the symptoms and the time,
// confirm or leave the operation uncertain, see the current snapshot, request
// the explicit quick check when it applies, and make the feedback card.
func (a *app) diagPanelModal(c *ui.Context) {
	if !a.diag.uiOpen {
		return
	}
	s := &a.diag
	if !s.uiTaskDone {
		a.diagSelectTask(s.uiTask)
	}
	ui.Modal(c.Key("diagnosis"), &s.uiOpen, func() {
		ui.Column(c).Width(760).Gap(space4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "问题诊断").FontSize(fontHeading).Bold()
				ui.Box(c).Grow(1)
				if button(c, "diag-close", "关闭", "", secondaryButton).Height(heightControl).Clicked() {
					s.uiOpen = false
				}
			})
			ui.Scroll(c.Key("diag-panel-scroll")).FillWidth().MaxHeight(560).Children(func() {
				ui.Column(c).FillWidth().Gap(space4).Padding(0, space1, space1, 0).Children(func() {
					diagSection(c, "遇到了什么情况？", func() {
						ui.Row(c).FillWidth().Wrap().Gap(space2).Children(func() {
							for _, p := range diagPhenomena {
								if diagPill(c, "diag-kind-"+p.key, p.label, s.uiKinds[p.key]).Clicked() {
									a.diagToggleKind(p.key)
									a.diagFilterChanged()
								}
							}
						})
					})
					diagSection(c, "影响范围", func() {
						ui.Row(c).FillWidth().Wrap().Gap(space2).Children(func() {
							for _, sc := range diagScopes {
								if diagPill(c, fmt.Sprintf("diag-scope-%d", sc.value), sc.label, s.uiScope == sc.value).Clicked() {
									s.uiScope = sc.value
									a.diagClearCheck()
								}
							}
						})
					})
					diagSection(c, "操作时间", func() {
						ui.Row(c).FillWidth().Wrap().Gap(space2).Children(func() {
							for _, r := range a.diagRangeChoices() {
								if diagPill(c, fmt.Sprintf("diag-range-%d", r.value), r.label, s.uiRange == r.value).Clicked() {
									s.uiRange = r.value
									a.diagFilterChanged()
								}
							}
						})
					})

					if a.diagKindSelected("download") {
						diagSection(c, "快速检测", func() {
							note(c, diagCheckNotice)
							ui.Row(c).FillWidth().Wrap().Gap(space2).AlignItems(ui.Center).Children(func() {
								switch {
								case s.uiChecking:
									ui.Text(c, "正在检测…").FontSize(fontSmall).TextColor(accentFg).Bold()
									if button(c, "diag-check-cancel", "取消检测", "", secondaryButton).Height(28).Clicked() {
										a.diagCancelCheck()
									}
								case s.uiCheckDone:
									if button(c, "diag-quick-check", "重新快速检测", "", secondaryButton).Height(28).Clicked() {
										a.diagStartQuickCheck()
									}
								default:
									if button(c, "diag-quick-check", "快速检测", "", secondaryButton).Height(28).Clicked() {
										a.diagStartQuickCheck()
									}
								}
							})
							if s.uiChecking {
								caption(c, "可随时取消，取消后不采用本次结果。")
							}
							if len(s.uiChecks) > 0 {
								ui.Column(c.Key("diag-check-lines")).FillWidth().Gap(space1).Children(func() {
									for _, line := range s.uiChecks {
										ui.Text(c, "· "+line).FontSize(fontSmall).LineHeight(lineHeight)
									}
								})
							}
						})
					}

					filtered := a.diagFilteredOps()
					summary := a.diagDownloadSummary(filtered)
					diagSection(c, "相关操作", func() {
						ui.Row(c).FillWidth().Wrap().Gap(space2).AlignItems(ui.Center).Children(func() {
							if a.diagRecording() {
								ui.Text(c, "正在记录 60 秒").FontSize(fontSmall).TextColor(accentFg).Bold()
								if button(c, "diag-record-stop", "停止记录", "", secondaryButton).Height(28).Clicked() {
									a.diagStop()
								}
							} else if button(c, "diag-record-start", "开始记录 60 秒", "", secondaryButton).Height(28).Clicked() {
								a.diagRecord60()
								s.uiRange = diagRangeReplay
								a.diagFilterChanged()
							}
							ui.Box(c).Grow(1)
							if button(c, "diag-clear", "清除记录", "", secondaryButton).Height(28).Clicked() {
								a.diagClear()
								a.diagClearCheck()
								s.uiSelected, s.uiUnsure = "", false
								s.uiRange = diagRangeRecent15
							}
						})
						if len(filtered) == 0 {
							note(c, "未记录到相关操作。")
						} else {
							ui.Column(c.Key("diag-ops")).FillWidth().Gap(space1).Children(func() {
								for _, op := range filtered {
									on := !s.uiUnsure && s.uiSelected == op.ID
									b := ui.ButtonBase(c.Key("diag-op-"+op.ID)).Label(diagOpLabel(op)).FillWidth().Padding(space2, space3).Radius(radiusControl).TextColor(ink)
									switch {
									case on:
										b.Background(accentSoft)
									case b.Hovered():
										b.Background(well)
									}
									b.Children(func() {
										ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
											ui.Text(c, diagOpLabel(op)).Grow(1).FontSize(fontSmall).LineHeight(lineHeight).TextAlign(ui.Start)
										})
									})
									if b.Clicked() {
										s.uiSelected, s.uiUnsure = op.ID, false
									}
								}
							})
						}
						ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
							if diagPill(c, "diag-op-unsure", "不确定具体操作", s.uiUnsure).Clicked() {
								s.uiUnsure, s.uiSelected = true, ""
							}
							caption(c, fmt.Sprintf("当前候选 %d 条", len(filtered)))
						})
					})

					if len(summary) > 0 {
						diagSection(c, "下载汇总", func() {
							for _, line := range summary {
								ui.Text(c, line).FontSize(fontBody).LineHeight(lineHeight)
							}
						})
					}

					if a.diagPanelFactsWanted() {
						diagSection(c, "当前状态", func() {
							if len(s.uiFacts) == 0 {
								note(c, "未记录")
							}
							for _, fact := range s.uiFacts {
								ui.Text(c, "· "+fact).FontSize(fontSmall).LineHeight(lineHeight)
							}
						})
					}

				})
			})
			ui.Row(c).FillWidth().Justify(ui.End).Gap(space2).Children(func() {
				if button(c, "diag-cancel", "取消", "", secondaryButton).Height(heightLarge).Clicked() {
					s.uiOpen = false
				}
				if button(c, "diag-generate", "生成反馈卡", "", primaryButton).Height(heightLarge).AutoFocus().Clicked() {
					a.diagGenerateCard()
				}
			})
		})
	}).Label("问题诊断")
	if !s.uiOpen {
		a.diagCancelCheck()
	}
}

// diagCardLine is one labeled row of the compact card: the label in a narrow
// left column, so long values use the horizontal space.
func diagCardLine(c *ui.Context, label string, body func()) {
	ui.Row(c).FillWidth().Gap(space4).AlignItems(ui.Start).Children(func() {
		ui.Box(c).Width(88).Shrink(0).Children(func() {
			ui.Text(c, label).FontSize(fontSmall).Bold().TextColor(muted)
		})
		ui.Column(c).Grow(1).MinWidth(0).Children(body)
	})
}

func diagCardValue(c *ui.Context, label, value string, size float32, maxLines int) {
	diagCardLine(c, label, func() {
		t := ui.Text(c, value).FontSize(size).Bold().LineHeight(1.35)
		if maxLines > 0 {
			t.MaxLines(maxLines)
		}
	})
}

// diagTrailWithoutStage renders one operation's confirmed steps while leaving
// out the terminal stage that the separate operation result line already
// states, so the card does not repeat the same conclusion twice.
func diagTrailWithoutStage(op diagOp, omit string) string {
	if omit == "" {
		return ""
	}
	return diagTrailText(op, omit)
}

// diagCardStepsLine is the step row shown on the card. When the preset
// evidence line states the terminal stage, that stage moves out of the steps
// row so each fact is printed once.
func diagCardStepsLine(card diagCardData) string {
	if card.selected && card.hasEvidence && card.evidence.Stage != "" {
		if steps := diagTrailWithoutStage(card.selectedOp, card.evidence.Stage); steps != "" {
			return steps
		}
	}
	return card.trail
}

// diagCardSelectionLine describes the chosen operation without claiming no
// operation ran when the learner simply has not chosen one.
func diagCardSelectionLine(card diagCardData) string {
	if card.selected {
		return diagCardStepsLine(card)
	}
	if card.unsure {
		return fmt.Sprintf("未选定具体操作 · 候选 %d 条", card.candidates)
	}
	if card.candidates == 0 {
		return "未选择具体操作 · 未记录到相关操作"
	}
	return fmt.Sprintf("未选择具体操作 · 候选 %d 条", card.candidates)
}

// diagCardSummaryLine is the one download-summary line shown on the card; the
// full summary goes to the copied text.
func diagCardSummaryLine(card diagCardData) string {
	if len(card.summary) == 0 || card.candidates == 0 {
		return ""
	}
	return card.summary[0]
}

// diagCardCheckLine is the compact quick-check result shown on the card.
func diagCardCheckLine(card diagCardData) string {
	if len(card.checks) == 0 {
		if card.checkDone {
			return "未检测到相关项"
		}
		return ""
	}
	lines := card.checks
	if len(lines) > 2 {
		lines = lines[:2]
	}
	return strings.Join(lines, "；")
}

// diagCardFactsLine is the compact current-state line shown on the card.
func diagCardFactsLine(card diagCardData) string {
	if len(card.facts) == 0 {
		return ""
	}
	lines := card.facts
	if len(lines) > 2 {
		lines = lines[:2]
	}
	return strings.Join(lines, "；")
}

// diagPlatformName is the operating system named on the card.
func diagPlatformName() string {
	switch runtime.GOOS {
	case "darwin":
		return "macOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	}
	return runtime.GOOS
}

// diagCardText is the detailed plain-text form copied to the clipboard.
func diagCardText(card diagCardData) string {
	var b strings.Builder
	b.WriteString("Earloop · " + card.title + "\n")
	b.WriteString("用户反馈  " + card.phenomena + " · " + card.scope + "\n")
	b.WriteString("时间  " + card.timeLine + "\n")
	if card.selected {
		b.WriteString("操作步骤  " + card.trail + "\n")
		if stage := diagCardOperationLine(card); stage != "" {
			b.WriteString("操作结果  " + stage + "\n")
		}
		if tech := diagCardTechnicalLine(card); tech != "" {
			b.WriteString("技术摘要  " + tech + "\n")
		}
		if card.selectedOp.Dependency != "" {
			b.WriteString("相关依赖  " + card.selectedOp.Dependency + "\n")
		}
		b.WriteString("最后正常步骤  " + card.normal + "\n")
		b.WriteString("异常或未知步骤  " + card.abnormal + "\n")
	} else {
		b.WriteString("操作步骤  " + diagCardSelectionLine(card) + "\n")
	}
	if len(card.summary) > 0 {
		b.WriteString("下载汇总\n")
		for _, line := range card.summary {
			b.WriteString("  " + line + "\n")
		}
	}
	if len(card.facts) > 0 {
		b.WriteString("当前状态\n")
		for _, line := range card.facts {
			b.WriteString("  " + line + "\n")
		}
	}
	if len(card.checks) > 0 {
		b.WriteString("快速检测\n")
		for _, line := range card.checks {
			b.WriteString("  " + line + "\n")
		}
	}
	b.WriteString("下一步  " + card.hint + "\n")
	if card.code != "" {
		b.WriteString("分类码  " + card.code + "\n")
	} else {
		b.WriteString("相关错误  未记录到相关错误\n")
	}
	b.WriteString(fmt.Sprintf("Earloop %s · %s · %s", appVersion(), diagPlatformName(), runtime.GOARCH))
	return b.String()
}

// diagCardOverlay is the full-window, opaque, large-type card meant to be
// photographed from a phone. Everything on it fits one screen without
// scrolling; the detailed evidence is in the copied summary.
func (a *app) diagCardOverlay(c *ui.Context) {
	if !a.diag.uiCard {
		return
	}
	card := a.diag.uiCardData
	ui.Overlay(c, func() {
		width, _ := c.Size()
		cardWidth := min(880, max(360, width-96))
		box := ui.Box(c.Key("diag-card-overlay")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Background(canvas).Modal().Center()
		if box.OverlayShortcut(0, ui.KeyEscape) {
			a.diag.uiCard = false
		}
		box.Children(func() {
			ui.Column(c.Key("diag-card")).Width(cardWidth).Background(surface).Border(1, line).Radius(radiusCard).Padding(space5).Gap(space3).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Earloop").FontSize(fontTitle).Bold()
					ui.Text(c, " · "+card.title).FontSize(fontTitle).Bold().TextColor(accentFg)
					ui.Box(c).Grow(1)
					ui.Text(c, card.timeDisplay).FontSize(fontTitle).Bold().TextColor(muted)
				})
				diagCardValue(c, "用户反馈", card.phenomena+" · "+card.scope, fontHeading, 2)
				diagCardValue(c, "操作步骤", diagCardSelectionLine(card), fontTitle, 2)
				if stage := diagCardOperationLine(card); stage != "" {
					diagCardValue(c, "操作结果", stage, fontTitle, 1)
				}
				if tech := diagCardTechnicalLine(card); tech != "" {
					diagCardValue(c, "技术摘要", tech, fontTitle, 2)
				}
				if line := diagCardSummaryLine(card); line != "" {
					diagCardValue(c, "下载汇总", line, fontTitle, 1)
				}
				if line := diagCardFactsLine(card); line != "" {
					diagCardValue(c, "当前状态", line, fontTitle, 2)
				}
				if line := diagCardCheckLine(card); line != "" {
					diagCardValue(c, "快速检测", line, fontTitle, 2)
				}
				diagCardValue(c, "下一步", card.hint, fontHeading, 2)
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(space3).Children(func() {
					if card.code != "" {
						ui.Text(c, "分类码").FontSize(fontSmall).Bold().TextColor(muted)
						ui.Text(c, card.code).Font("monospace").FontSize(fontHeading).Bold().TextColor(accentFg)
					} else {
						ui.Text(c, "相关错误  未记录到相关错误").FontSize(fontSmall).TextColor(muted)
					}
					ui.Box(c).Grow(1)
					ui.Text(c, fmt.Sprintf("Earloop %s · %s · %s", appVersion(), diagPlatformName(), runtime.GOARCH)).FontSize(fontSmall).TextColor(muted)
				})
				ui.Row(c).FillWidth().Gap(space2).Justify(ui.End).Children(func() {
					if button(c, "diag-card-close", "关闭", "", secondaryButton).Height(heightLarge).Clicked() {
						a.diag.uiCard = false
					}
					if button(c, "diag-card-back", "返回修改", "", secondaryButton).Height(heightLarge).Clicked() {
						a.diag.uiCard = false
						a.diag.uiOpen = true
					}
					if a.answerButton(c, "diag-copy", "复制摘要", "", primaryButton, "复制摘要", false).AutoFocus().Clicked() {
						c.WriteClipboard(diagCardText(card))
						a.flashAnswer("diag-copy", "已复制")
					}
				})
			})
		})
	})
}

// diagnosisView draws whichever part of the diagnosis is open. It is built
// last in the window so the card can cover the whole page.
func (a *app) diagnosisView(c *ui.Context) {
	if a.diag.uiCard {
		a.diagCardOverlay(c)
		return
	}
	if a.diag.uiOpen {
		a.diagPanelModal(c)
	}
}

// studyMoreMenu is the player page's more menu, with the way into diagnosis.
func (a *app) studyMoreMenu(c *ui.Context) {
	b := iconAction(c, "study-more", "更多", "more")
	b.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("问题诊断").Chosen() {
			a.openDiagnosis("play", "")
		}
	})
}

// taskDiagnosisKind maps a failed task stage to the diagnosis symptom.
func taskDiagnosisKind(kind taskKind) string {
	switch kind {
	case taskDownload:
		return "download"
	case taskSubtitle:
		return "sub"
	case taskNarration:
		return "speech"
	}
	return "other"
}

// diagTaskDiagnosis opens the panel on a failed task, preselecting its record.
func (a *app) diagTaskDiagnosis(kind taskKind, key string) {
	a.tasksOpen = false
	a.openDiagnosis(taskDiagnosisKind(kind), a.diagStageID(kind, key))
}
