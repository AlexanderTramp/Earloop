package desktop

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Local diagnostic operation summaries. They are kept apart from the error and
// performance logs: only preset kinds, stages, source categories, dependency
// categories and classification codes are ever stored here, so a shareable
// card can be rebuilt without reading raw error text, titles, paths, URLs or
// subtitles. Every input is mapped by exact whitelist lookup; unrecognised
// text becomes a fixed default and is never written.
//
// The journal keeps the last 24 hours and at most 100 operations, survives a
// restart (marking loaded operations as Previous) and can be cleared by the
// learner. Disk writes happen in one background worker, one at a time, so a
// pending snapshot cannot overwrite a clear. Nothing is uploaded.
const (
	diagRetention   = 24 * time.Hour
	diagMaxOps      = 100
	diagRecordTime  = 60 * time.Second
	diagStoreFolder = "diagnostics"
	diagStoreFile   = "history.jsonl"
)

// diagTrailStep is one confirmed step in an operation's bounded history.
type diagTrailStep struct {
	Stage  string    `json:"stage"`
	Status string    `json:"status"`
	Code   string    `json:"code,omitempty"`
	At     time.Time `json:"at"`
}

// diagMaxTrail is the number of confirmed steps kept per operation.
const diagMaxTrail = 8

// diagOp is one local operation summary.
type diagOp struct {
	ID         string          `json:"id"`
	Parent     string          `json:"parent,omitempty"`
	Kind       string          `json:"kind"`
	Source     string          `json:"source"`
	Dependency string          `json:"dependency,omitempty"`
	Stage      string          `json:"stage"`
	Status     string          `json:"status"`
	Code       string          `json:"code,omitempty"`
	Trail      []diagTrailStep `json:"trail,omitempty"`
	Start      time.Time       `json:"start"`
	At         time.Time       `json:"at"`
	// Previous is true for an operation restored from an earlier app run.
	Previous bool `json:"previous,omitempty"`
}

// diagnosticState holds the operation journal and the 60-second reproduction
// window. diagUI, defined by the UI side, adds the diagnosis panel's state.
type diagnosticState struct {
	diagUI

	mu         sync.Mutex
	ops        []diagOp
	loaded     bool
	dataDir    string
	now        func() time.Time
	recordEnd  time.Time
	recordOpen bool
	recordLive bool
	replay     []diagOp

	// Saving is coalesced into one background writer; dirty marks a newer
	// in-memory journal waiting to be written and saving marks the worker
	// active. One writer keeps writes in order.
	dirty  bool
	saving bool
}

var diagKinds = map[string]bool{
	"play": true, "sub": true, "download": true, "other": true,
}

var diagStatuses = map[string]bool{
	"running": true, "waiting": true, "ok": true, "failed": true, "cancelled": true,
}

var diagSources = map[string]bool{
	"本地播放": true, "播放页": true, "播放器": true, "链接": true,
	"本地素材": true, "本地文件": true, "本地导入": true, "本地音频": true,
	"播客音频": true, "课程音频": true, "网络音频": true, "视频": true, "音频": true,
	"字幕": true, "外部字幕": true, "本地字幕": true,
	"单词": true, "听单词": true, "单词朗读": true,
	"例句朗读": true, "短语朗读": true,
	"文档": true, "文档朗读": true,
	"朗读": true, "跟读": true, "跟读录音": true, "翻译": true, "单句翻译": true,
	"AI 总结": true, "语法分析": true, "词义解释": true, "简介概括": true, "口语点评": true, "模型列表": true,
	"共享组件": true, "组件": true, "模型": true,
	"识别模型": true, "朗读模型": true, "翻译模型": true,
	"下载工具": true, "媒体工具": true,
	"推荐订阅": true, "新概念英语": true, "订阅": true, "订阅更新": true,
	"后台任务": true, "设置": true, "诊断": true, "问题诊断": true,
	"启动": true, "更新": true, "学习记录": true, "复习": true, "收藏": true,
	"内置样本": true, "图片": true, "封面": true, "其他": true, "未知": true,
}

var diagDependencies = map[string]bool{
	"": true, "其他": true,
	"媒体工具": true, "下载工具": true,
	"识别模型": true, "朗读模型": true, "翻译模型": true,
	"共享组件": true, "组件": true, "本地模型": true,
	"ffmpeg": true, "yt-dlp": true, "bun": true,
	"磁盘": true, "网络": true, "AI 服务": true, "播放器": true, "本地引擎": true,
	"音频输出": true, "麦克风": true, "文件": true, "数据库": true,
	"系统": true, "缓存": true, "代理": true, "服务端": true,
	"磁盘空间": true, "权限": true, "浏览器": true, "录音设备": true,
}

var diagStages = map[string]bool{
	"已点击": true, "已打开": true, "已选择": true, "已提交": true, "已发送": true, "已返回": true,
	"正在下载": true, "正在接收": true, "等待组件": true, "正在识别": true, "正在翻译": true, "无法播放": true,
	"收到数据": true, "写入失败": true,
	"已入队": true, "排队中": true, "已开始": true, "已启动": true, "启动中": true,
	"准备中": true, "已准备": true, "已就绪": true, "准备素材": true, "准备模型": true, "准备组件": true,
	"等待中": true, "等待确认": true, "等待依赖": true, "等待下载": true, "等待安装": true,
	"等待文件": true, "等待模型": true, "等待网络": true, "等待用户": true,
	"检查中": true, "已检查": true, "检查依赖": true,
	"连接中": true, "已连接": true, "连接失败": true, "连接超时": true, "连接等待": true,
	"请求中": true, "已请求": true, "已请求播放": true, "已收到响应": true, "返回结果": true,
	"接收中": true, "接收失败": true, "已收到数据": true, "已接收": true, "传输中": true, "传输中断": true,
	"下载中": true, "下载失败": true, "下载完成": true,
	"保存文件": true, "写入中": true, "已保存": true,
	"素材目录就绪": true, "已创建临时文件": true, "已关闭临时文件": true, "命中本地缓存": true,
	"无法写入": true, "权限不足": true, "空间不足": true,
	"校验中": true, "校验失败": true, "校验完成": true,
	"解压中": true, "解压失败": true, "合并中": true, "合并失败": true,
	"处理中": true, "处理失败": true, "已处理": true,
	"解析中": true, "已解析": true, "解析失败": true,
	"识别中": true, "已识别": true, "识别失败": true,
	"合成中": true, "已合成": true, "合成失败": true,
	"朗读中": true, "已朗读": true, "播放请求": true,
	"已开始播放": true, "已暂停": true, "已恢复": true,
	"已生成": true, "待生成": true, "生成中": true, "生成失败": true,
	"翻译中": true, "翻译完成": true, "已翻译": true, "翻译失败": true,
	"加载中": true, "已加载": true, "加载失败": true, "已读取": true, "读取失败": true,
	"已跳过": true, "已取消": true, "已停止": true, "已结束": true,
	"已完成": true, "已失败": true, "已超时": true, "超时": true, "失败": true, "完成": true,
	"已导入": true, "导入失败": true, "已分析": true, "分析中": true, "分析失败": true,
	"未开始": true, "未完成": true, "未检测": true, "未确认": true, "未收到": true, "已记录": true,
	"流式中断": true, "内容为空": true,
	"未知": true,
}

// diagCleanID keeps only a compact identifier-like token.
func diagCleanID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" || len(id) > 64 {
		return ""
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.':
		default:
			return ""
		}
	}
	return id
}

func diagCleanKind(kind string) string {
	kind = strings.TrimSpace(kind)
	if diagKinds[kind] {
		return kind
	}
	return "other"
}

func diagCleanSource(source string) string {
	source = strings.TrimSpace(source)
	if diagSources[source] {
		return source
	}
	return "其他"
}

func diagCleanDependency(dep string) string {
	dep = strings.TrimSpace(dep)
	if diagDependencies[dep] {
		return dep
	}
	return ""
}

func diagCleanStage(stage string) string {
	stage = strings.TrimSpace(stage)
	if diagStages[stage] {
		return stage
	}
	return "未知"
}

func diagCleanStatus(status string) string {
	status = strings.TrimSpace(status)
	if diagStatuses[status] {
		return status
	}
	return ""
}

// diagEvidence is the fixed explanation attached to a stable classification
// code: what the operation really did, which technical branch it belongs to and
// one concrete next step. Only the preset tables below supply it; it is derived
// from the code when a card is built and is never stored in the journal.
type diagEvidence struct {
	Stage     string
	Technical string
	Hint      string
}

// diagEvidenceFor looks up one preset classification code. Unknown codes and
// anything outside the fixed preset tables yield no evidence.
func diagEvidenceFor(code string) (diagEvidence, bool) {
	code = strings.TrimSpace(code)
	if !diagEvidenceCodeValid(code) {
		return diagEvidence{}, false
	}
	if ev, ok := diagDownloadEvidence[code]; ok && strings.TrimSpace(ev.Stage) != "" {
		return ev, true
	}
	if ev, ok := diagSpeechEvidence[code]; ok && strings.TrimSpace(ev.Stage) != "" {
		return ev, true
	}
	if ev, ok := diagSubtitleEvidence[code]; ok && strings.TrimSpace(ev.Stage) != "" {
		return ev, true
	}
	if ev, ok := diagAIEvidence[code]; ok && strings.TrimSpace(ev.Stage) != "" {
		return ev, true
	}
	return diagEvidence{}, false
}

// diagEvidenceCodeValid accepts only compact preset-code tokens no longer than
// 24 characters.
func diagEvidenceCodeValid(code string) bool {
	if code == "" || len(code) > 24 || strings.TrimSpace(code) != code {
		return false
	}
	for _, r := range code {
		switch {
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// registerDiagEvidence folds preset codes and their stage wording into the
// store's exact whitelists so hooks and check cards share one vocabulary.
func registerDiagEvidence(m map[string]diagEvidence) {
	for code, ev := range m {
		if !diagEvidenceCodeValid(code) {
			continue
		}
		stage := strings.TrimSpace(ev.Stage)
		if stage == "" {
			continue
		}
		diagCodes[code] = true
		diagStages[stage] = true
	}
}

func init() {
	registerDiagEvidence(diagDownloadEvidence)
	registerDiagEvidence(diagSpeechEvidence)
	registerDiagEvidence(diagSubtitleEvidence)
	registerDiagEvidence(diagAIEvidence)
}

// diagCodes is the exact classification-code whitelist used by the hooks and
// the local check cards. Free-form text is never accepted, even if it looks
// like an uppercase token. Codes from the preset evidence tables join it at
// start-up.
var diagCodes = map[string]bool{
	"PLAY-OPEN": true, "PLAY-AUDIO": true, "PLAY-FAIL": true,
	"SUB-FAIL": true, "SUB-CPU": true, "SUB-PAUSED": true, "TR-FAIL": true,
	"DL-COMP": true, "DL-DISK": true, "DL-NET": true, "DL-AUTH": true,
	"DL-PARSE": true, "DL-FAIL": true, "DL-WRITE": true,
}

// diagCleanCode accepts only a preset classification code.
func diagCleanCode(code string) string {
	code = strings.TrimSpace(code)
	if diagCodes[code] {
		return code
	}
	return ""
}

// diagCleanTrail strictly re-validates stored step history: only preset
// stages, stored statuses and whitelisted codes survive, consecutive
// duplicates collapse, and at most diagMaxTrail newest steps are kept.
func diagCleanTrail(entries []diagTrailStep, fallback time.Time) []diagTrailStep {
	if len(entries) == 0 {
		return nil
	}
	clean := make([]diagTrailStep, 0, min(len(entries), diagMaxTrail))
	for _, entry := range entries {
		stage := strings.TrimSpace(entry.Stage)
		if !diagStages[stage] {
			continue
		}
		status := diagCleanStatus(entry.Status)
		if status == "" {
			continue
		}
		step := diagTrailStep{
			Stage:  stage,
			Status: status,
			Code:   diagCleanCode(entry.Code),
			At:     entry.At,
		}
		if step.At.IsZero() {
			step.At = fallback
		}
		if len(clean) > 0 {
			last := clean[len(clean)-1]
			if last.Stage == step.Stage && last.Status == step.Status && last.Code == step.Code {
				continue
			}
		}
		clean = append(clean, step)
	}
	if len(clean) > diagMaxTrail {
		clean = clean[len(clean)-diagMaxTrail:]
	}
	if len(clean) == 0 {
		return nil
	}
	return clean
}

func diagCloneOp(op diagOp) diagOp {
	if len(op.Trail) > 0 {
		op.Trail = append([]diagTrailStep(nil), op.Trail...)
	}
	return op
}

func diagCleanOp(op diagOp) diagOp {
	op.ID = diagCleanID(op.ID)
	op.Parent = diagCleanID(op.Parent)
	op.Kind = diagCleanKind(op.Kind)
	op.Source = diagCleanSource(op.Source)
	op.Dependency = diagCleanDependency(op.Dependency)
	op.Stage = diagCleanStage(op.Stage)
	op.Status = diagCleanStatus(op.Status)
	op.Code = diagCleanCode(op.Code)
	if op.Start.IsZero() {
		op.Start = op.At
	}
	if op.At.IsZero() {
		op.At = op.Start
	}
	op.Trail = diagCleanTrail(op.Trail, op.At)
	return op
}

// diagStorePath is where the operation journal lives, under its own folder and
// not among the error logs.
func diagStorePath(dataDir string) string {
	if dataDir == "" {
		return ""
	}
	return filepath.Join(dataDir, diagStoreFolder, diagStoreFile)
}

// diagPrepareLocked loads the saved journal once and fills the defaults.
func (a *app) diagPrepareLocked() {
	s := &a.diag
	if s.now == nil {
		s.now = time.Now
	}
	if s.loaded {
		return
	}
	s.loaded = true
	s.dataDir = a.dataDir
	s.ops = loadDiagOps(s.dataDir, s.now())
}

// diagWindowSyncLocked freezes the capture window once its deadline has passed.
func (a *app) diagWindowSyncLocked(now time.Time) {
	s := &a.diag
	if s.recordLive && !now.Before(s.recordEnd) {
		s.recordLive = false
	}
}

// diagReplayPutLocked inserts or refreshes one operation in the active capture,
// keeping newest Start first and at most diagMaxOps entries. Only operations
// started or actually updated during the window enter the capture.
func (a *app) diagReplayPutLocked(op diagOp) {
	s := &a.diag
	op = diagCloneOp(op)
	for i := range s.replay {
		if s.replay[i].ID == op.ID {
			s.replay[i] = op
			return
		}
	}
	pos := len(s.replay)
	for i := range s.replay {
		if op.Start.After(s.replay[i].Start) {
			pos = i
			break
		}
	}
	s.replay = append(s.replay, diagOp{})
	copy(s.replay[pos+1:], s.replay[pos:])
	s.replay[pos] = op
	if len(s.replay) > diagMaxOps {
		s.replay = s.replay[:diagMaxOps]
	}
}

// diagTouchLocked marks the journal changed and ensures the single writer runs.
func (a *app) diagTouchLocked() {
	s := &a.diag
	s.dirty = true
	if !s.saving {
		s.saving = true
		go a.diagWriteLoop()
	}
}

// diagWriteLoop publishes snapshots one at a time. Snapshots are taken under
// the lock and written outside it, so changes made while a write is in flight
// are coalesced into the next write and never reorder.
func (a *app) diagWriteLoop() {
	s := &a.diag
	for {
		s.mu.Lock()
		if !s.dirty {
			s.saving = false
			s.mu.Unlock()
			return
		}
		ops := make([]diagOp, len(s.ops))
		for i, op := range s.ops {
			ops[i] = diagCloneOp(op)
		}
		path := diagStorePath(s.dataDir)
		s.dirty = false
		s.mu.Unlock()

		if path != "" {
			writeDiagOps(path, ops)
		}
	}
}

// diagFlush waits until the background writer has published the latest state.
func (a *app) diagFlush() {
	s := &a.diag
	deadline := time.Now().Add(2 * time.Second)
	for {
		s.mu.Lock()
		busy := s.dirty || s.saving
		s.mu.Unlock()
		if !busy {
			return
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func writeDiagOps(path string, ops []diagOp) {
	if len(ops) == 0 {
		_ = os.Remove(path)
		return
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, "history-*.tmp")
	if err != nil {
		return
	}
	name := tmp.Name()
	ok := true
	w := bufio.NewWriter(tmp)
	for _, op := range ops {
		line, err := json.Marshal(diagCleanOp(op))
		if err != nil {
			continue
		}
		if _, err := w.Write(line); err != nil {
			ok = false
			break
		}
		if err := w.WriteByte('\n'); err != nil {
			ok = false
			break
		}
	}
	if ok {
		if err := w.Flush(); err != nil {
			ok = false
		}
	}
	if err := tmp.Close(); err != nil {
		ok = false
	}
	if !ok {
		_ = os.Remove(name)
		return
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
	}
}

func loadDiagOps(dataDir string, now time.Time) []diagOp {
	path := diagStorePath(dataDir)
	if path == "" {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	cutoff := now.Add(-diagRetention)
	var ops []diagOp
	seen := map[string]bool{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 4096), 64*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var op diagOp
		if err := json.Unmarshal([]byte(line), &op); err != nil {
			continue
		}
		op = diagCleanOp(op)
		if op.ID == "" || seen[op.ID] || op.At.IsZero() {
			continue
		}
		if op.At.Before(cutoff) {
			continue
		}
		op.Previous = true
		seen[op.ID] = true
		ops = append(ops, op)
	}
	sort.SliceStable(ops, func(i, j int) bool {
		ti, tj := ops[i].Start, ops[j].Start
		if ti.Equal(tj) {
			return ops[i].At.After(ops[j].At)
		}
		return ti.After(tj)
	})
	if len(ops) > diagMaxOps {
		ops = ops[:diagMaxOps]
	}
	return ops
}

// diagPruneLocked drops expired operations and enforces the cap, newest first.
func (a *app) diagPruneLocked(now time.Time) bool {
	s := &a.diag
	cutoff := now.Add(-diagRetention)
	kept := make([]diagOp, 0, len(s.ops))
	for _, op := range s.ops {
		at := op.At
		if at.IsZero() {
			at = op.Start
		}
		if at.IsZero() || at.Before(cutoff) {
			continue
		}
		kept = append(kept, op)
		if len(kept) >= diagMaxOps {
			break
		}
	}
	if len(kept) == len(s.ops) {
		return false
	}
	s.ops = kept
	return true
}

func newDiagID(existing map[string]bool) string {
	var buf [8]byte
	for attempt := 0; attempt < 4; attempt++ {
		if _, err := rand.Read(buf[:]); err == nil {
			id := "op-" + hex.EncodeToString(buf[:])
			if !existing[id] {
				return id
			}
		}
	}
	for i := 0; ; i++ {
		id := fmt.Sprintf("op-%d-%d", time.Now().UnixNano(), i)
		if !existing[id] {
			return id
		}
	}
}

// diagStart records the click that begins one user-visible operation.
func (a *app) diagStart(kind, source string) string {
	s := &a.diag
	s.mu.Lock()
	a.diagPrepareLocked()
	now := s.now()
	a.diagWindowSyncLocked(now)
	a.diagPruneLocked(now)
	existing := make(map[string]bool, len(s.ops))
	for _, op := range s.ops {
		existing[op.ID] = true
	}
	id := newDiagID(existing)
	op := diagOp{
		ID:     id,
		Kind:   diagCleanKind(kind),
		Source: diagCleanSource(source),
		Stage:  "已点击",
		Status: "running",
		Start:  now,
		At:     now,
		Trail: []diagTrailStep{{
			Stage: "已点击", Status: "running", At: now,
		}},
	}
	s.ops = append([]diagOp{op}, s.ops...)
	if len(s.ops) > diagMaxOps {
		s.ops = s.ops[:diagMaxOps]
	}
	if s.recordLive {
		a.diagReplayPutLocked(op)
	}
	a.diagTouchLocked()
	s.mu.Unlock()
	return id
}

// diagStep records the latest confirmed stage of one operation.
func (a *app) diagStep(id, stage, status, code, dependency, parent string) {
	s := &a.diag
	s.mu.Lock()
	defer s.mu.Unlock()
	a.diagPrepareLocked()
	id = diagCleanID(id)
	if id == "" {
		return
	}
	for i := range s.ops {
		if s.ops[i].ID != id {
			continue
		}
		now := s.now()
		a.diagWindowSyncLocked(now)
		s.ops[i].Stage = diagCleanStage(stage)
		if clean := diagCleanStatus(status); clean != "" {
			s.ops[i].Status = clean
		}
		s.ops[i].Code = diagCleanCode(code)
		s.ops[i].Dependency = diagCleanDependency(dependency)
		if p := diagCleanID(parent); p != "" && p != id {
			s.ops[i].Parent = p
		}
		s.ops[i].At = now
		s.ops[i].Previous = false
		trail := s.ops[i].Trail
		entry := diagTrailStep{
			Stage:  s.ops[i].Stage,
			Status: s.ops[i].Status,
			Code:   s.ops[i].Code,
			At:     now,
		}
		if len(trail) == 0 || trail[len(trail)-1].Stage != entry.Stage ||
			trail[len(trail)-1].Status != entry.Status || trail[len(trail)-1].Code != entry.Code {
			trail = append(append([]diagTrailStep(nil), trail...), entry)
			if len(trail) > diagMaxTrail {
				trail = trail[len(trail)-diagMaxTrail:]
			}
			s.ops[i].Trail = trail
		}
		if s.recordLive {
			a.diagReplayPutLocked(s.ops[i])
		}
		a.diagPruneLocked(now)
		a.diagTouchLocked()
		return
	}
}

// diagHistory returns a copy of the journal, newest operation first.
func (a *app) diagHistory() []diagOp {
	s := &a.diag
	s.mu.Lock()
	defer s.mu.Unlock()
	a.diagPrepareLocked()
	if a.diagPruneLocked(s.now()) {
		a.diagTouchLocked()
	}
	out := make([]diagOp, len(s.ops))
	for i, op := range s.ops {
		out[i] = diagCloneOp(op)
	}
	return out
}

// diagClear removes every local operation summary and its saved file.
func (a *app) diagClear() {
	s := &a.diag
	s.mu.Lock()
	a.diagPrepareLocked()
	s.ops = nil
	s.replay = nil
	s.recordOpen = false
	s.recordLive = false
	s.recordEnd = time.Time{}
	a.diagTouchLocked()
	s.mu.Unlock()
}

// diagRecord60 starts an independent 60-second capture window. It starts
// empty: operations started during the window enter it, and an older task
// enters only when it actually makes progress inside the window. The window
// freezes at its deadline or when stopped and never changes the ordinary
// journal.
func (a *app) diagRecord60() {
	s := &a.diag
	s.mu.Lock()
	defer s.mu.Unlock()
	a.diagPrepareLocked()
	now := s.now()
	s.recordEnd = now.Add(diagRecordTime)
	s.recordOpen = true
	s.recordLive = true
	s.replay = nil
}

// diagStop freezes the reproduction window at the current time without
// cancelling any background work. The captured result stays available.
func (a *app) diagStop() {
	s := &a.diag
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.now != nil {
		a.diagWindowSyncLocked(s.now())
	}
	s.recordLive = false
}

// diagRecording reports whether the reproduction window is still open.
func (a *app) diagRecording() bool {
	s := &a.diag
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.recordLive {
		return false
	}
	if s.now == nil {
		s.now = time.Now
	}
	a.diagWindowSyncLocked(s.now())
	return s.recordLive
}

// diagReplay returns a copy of the last window's captured operations and
// whether a window was ever opened since the last clear. It reads only memory,
// never the disk, and never changes the captured result after it is frozen.
func (a *app) diagReplay() ([]diagOp, bool) {
	s := &a.diag
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.recordOpen {
		return nil, false
	}
	if s.recordLive && s.now != nil {
		a.diagWindowSyncLocked(s.now())
	}
	out := make([]diagOp, len(s.replay))
	for i, op := range s.replay {
		out[i] = diagCloneOp(op)
	}
	return out, true
}

// diagTrailDuration renders a short Chinese span for the diagnosis panel.
func diagTrailDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int64(d / time.Second)
	if total < 1 {
		return "不到 1 秒"
	}
	if total < 60 {
		return fmt.Sprintf("%d 秒", total)
	}
	minutes, seconds := total/60, total%60
	if seconds == 0 {
		return fmt.Sprintf("%d 分", minutes)
	}
	return fmt.Sprintf("%d 分 %d 秒", minutes, seconds)
}

// diagTrail returns the confirmed step trail with short durations and whether
// a failure was recovered. It returns an empty string when there is no trail.
func diagTrail(op diagOp) string {
	return diagTrailText(op, "")
}

// diagTrailText formats one operation's confirmed trail. omit drops a stage
// that another card row already states, while keeping durations and recovery
// state derived from the complete trail.
func diagTrailText(op diagOp, omit string) string {
	entries := diagCleanTrail(op.Trail, op.At)
	if len(entries) == 0 {
		return ""
	}
	parts := make([]string, 0, len(entries))
	prev := op.Start
	if prev.IsZero() {
		prev = op.At
	}
	for _, entry := range entries {
		if omit != "" && entry.Stage == omit {
			if !entry.At.IsZero() {
				prev = entry.At
			}
			continue
		}
		label := entry.Stage
		if entry.Code != "" {
			label += "（" + entry.Code + "）"
		}
		if !entry.At.IsZero() && !prev.IsZero() && entry.At.After(prev) {
			if span := entry.At.Sub(prev); span >= time.Second {
				label += " " + diagTrailDuration(span)
			}
		}
		parts = append(parts, label)
		if !entry.At.IsZero() {
			prev = entry.At
		}
	}
	if len(parts) == 0 {
		return ""
	}
	text := strings.Join(parts, " → ")

	end := op.At
	if end.IsZero() {
		end = entries[len(entries)-1].At
	}
	if !op.Start.IsZero() && !end.IsZero() && end.After(op.Start) {
		text += " · 共 " + diagTrailDuration(end.Sub(op.Start))
	}

	failedSeen, recovered, unresolved := false, false, false
	for _, entry := range entries {
		switch entry.Status {
		case "failed":
			failedSeen = true
			recovered = false
			unresolved = true
		case "ok":
			if failedSeen {
				recovered = true
				unresolved = false
			}
		}
	}
	if failedSeen {
		if recovered {
			text += " · 已恢复"
		} else if unresolved {
			text += " · 未恢复"
		}
	}
	return text
}
