package desktop

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	"earloop/internal/library"
	"earloop/internal/playback"
	"earloop/internal/source"
	"earloop/internal/study"
	"earloop/internal/tools"
	"earloop/internal/transcribe"
)

// The hook side of the local diagnosis: it records what the business actions
// actually did, maps task keys to the operation that started them, and builds
// the safe snapshot of the current playback and subtitle state. It never puts
// titles, paths, URLs, subtitle text, answers or raw error text into the
// operation journal.

// Preset names shared with the core store. Only these exact values leave the
// hook side, so the journal stays a fixed vocabulary.
const (
	diagHookSourcePlay      = "本地播放"
	diagHookSourcePodcast   = "播客音频"
	diagHookSourceVideo     = "视频"
	diagHookSourceLink      = "链接"
	diagHookSourceLocal     = "本地文件"
	diagHookSourceDocument  = "文档"
	diagHookSourceSubscribe = "订阅"
	diagHookSourceSubtitle  = "字幕"
	diagHookSourceTranslate = "翻译"
	diagHookSourceNarration = "朗读"
	diagHookSourceShared    = "共享组件"

	diagHookStageClicked    = "已点击"
	diagHookStageQueued     = "排队中"
	diagHookStagePrepare    = "准备中"
	diagHookStageDownload   = "正在下载"
	diagHookStageReceive    = "正在接收"
	diagHookStageReceived   = "收到数据"
	diagHookStageSave       = "保存文件"
	diagHookStageDirReady   = "素材目录就绪"
	diagHookStageFileCreate = "已创建临时文件"
	diagHookStageFileClose  = "已关闭临时文件"
	diagHookStageCacheHit   = "命中本地缓存"
	diagHookStageProcess    = "处理中"
	diagHookStageWaiting    = "等待中"
	diagHookStageWaitTool   = "等待组件"
	diagHookStageWaitAsk    = "等待确认"
	diagHookStageRecognize  = "正在识别"
	diagHookStageTranslate  = "正在翻译"
	diagHookStagePause      = "已暂停"
	diagHookStagePlaying    = "已开始播放"
	diagHookStageRequested  = "已请求播放"
	diagHookStageSaveDone   = "已保存"
	diagHookStageDone       = "已完成"
	diagHookStageFailed     = "失败"
	diagHookStageCancelled  = "已取消"
	diagHookStageNoPlayback = "无法播放"

	diagHookDepMedia      = "媒体工具"
	diagHookDepDownload   = "下载工具"
	diagHookDepRecognize  = "识别模型"
	diagHookDepNarration  = "朗读模型"
	diagHookDepTranslate  = "翻译模型"
	diagHookDepShared     = "共享组件"
	diagHookDepDisk       = "磁盘"
	diagHookDepNetwork    = "网络"
	diagHookCodePlayOpen  = "PLAY-OPEN"
	diagHookCodePlayStart = "PLAY-AUDIO"
	diagHookCodePlayFail  = "PLAY-FAIL"
	diagHookCodeSubFail   = "SUB-FAIL"
	diagHookCodeSubCPU    = "SUB-CPU"
	diagHookCodeSubPaused = "SUB-PAUSED"
	diagHookCodeTrFail    = "TR-FAIL"
	diagHookCodeDlComp    = "DL-COMP"
	diagHookCodeDlDisk    = "DL-DISK"
	diagHookCodeDlNetwork = "DL-NET"
	diagHookCodeDlAuth    = "DL-AUTH"
	diagHookCodeDlParse   = "DL-PARSE"
	diagHookCodeDlFail    = "DL-FAIL"
)

// diagHookKeyCap bounds the task-key map so long sessions cannot grow it
// without limit. Older keys are evicted first.
const diagHookKeyCap = 256

// diagPlaySample confirms real playback progress from the same positions the
// playback tick already samples. A request alone, a pause, an ended signal or
// a position jump never confirms playback.
type diagPlaySample struct {
	armed  bool
	seen   bool
	base   float64
	last   float64
	lastAt time.Time
}

func (s *diagPlaySample) reset() { *s = diagPlaySample{} }

// observe records one tick of playing state and position. It reports true only
// once the position advanced continuously from the first observed position.
func (s *diagPlaySample) observe(playing bool, pos float64, now time.Time, ended bool) bool {
	if ended || !playing {
		s.reset()
		return false
	}
	if !s.armed {
		s.armed, s.seen, s.base, s.last, s.lastAt = true, true, pos, pos, now
		return false
	}
	dt := now.Sub(s.lastAt).Seconds()
	if dt < 0 {
		dt = 0
	}
	delta := pos - s.last
	if delta < -0.05 || delta > dt+0.75 {
		// A jump that does not match elapsed time is a seek or a loop wrap,
		// not proof that playback started.
		s.base, s.last, s.lastAt = pos, pos, now
		return false
	}
	s.last, s.lastAt = pos, now
	if pos-s.base >= 0.2 {
		s.armed = false
		return true
	}
	return false
}

// diagHookState keeps the keys the views use to find the operation behind a
// task. It is guarded because workers also record steps.
type diagHookState struct {
	mu          sync.Mutex
	ids         map[string]string
	order       []string
	finished    map[string]bool
	stepMu      sync.Mutex
	stopped     bool
	play        string
	playItem    string
	playWaiting bool

	pendingID     string
	pendingItem   string
	pendingPlayer *playback.Player
	pending       bool
	sampler       diagPlaySample
}

func (h *diagHookState) bind(id string, keys ...string) {
	if id == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ids == nil {
		h.ids = map[string]string{}
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		if _, exists := h.ids[key]; !exists {
			h.order = append(h.order, key)
		}
		h.ids[key] = id
		for len(h.order) > diagHookKeyCap {
			old := h.order[0]
			h.order = h.order[1:]
			delete(h.ids, old)
		}
	}
}

func (h *diagHookState) lookup(key string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ids == nil {
		return ""
	}
	return h.ids[key]
}

func (h *diagHookState) forget(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.ids[key]; !ok {
		return
	}
	delete(h.ids, key)
	for i, k := range h.order {
		if k == key {
			h.order = append(h.order[:i], h.order[i+1:]...)
			break
		}
	}
}

func (h *diagHookState) markFinished(id string) {
	if id == "" {
		return
	}
	h.mu.Lock()
	if h.finished == nil {
		h.finished = map[string]bool{}
	}
	if len(h.finished) >= diagHookKeyCap*2 {
		h.finished = map[string]bool{}
	}
	h.finished[id] = true
	h.mu.Unlock()
}

func (h *diagHookState) isFinished(id string) bool {
	if id == "" {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.finished[id]
}

func (h *diagHookState) stop() {
	h.mu.Lock()
	h.stopped = true
	h.clearPlayLocked()
	h.mu.Unlock()
}

func (h *diagHookState) isStopped() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stopped
}

func (h *diagHookState) hasPending() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.pending
}

func (h *diagHookState) clearPlayLocked() {
	h.play, h.playItem, h.playWaiting = "", "", false
	h.pending, h.pendingID, h.pendingItem, h.pendingPlayer = false, "", "", nil
	h.sampler.reset()
}

func (h *diagHookState) forgetPlay() {
	h.mu.Lock()
	h.clearPlayLocked()
	h.mu.Unlock()
}

func (h *diagHookState) forgetPlayFor(item string) {
	h.mu.Lock()
	if h.play != "" && h.playItem != item {
		h.clearPlayLocked()
	}
	h.mu.Unlock()
}

func (h *diagHookState) setPlayFor(id, item string) {
	h.mu.Lock()
	h.play, h.playItem = id, item
	h.playWaiting = false
	h.pending = false
	h.sampler.reset()
	h.mu.Unlock()
}

func (h *diagHookState) currentPlayFor(item string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.play == "" || h.playItem != item {
		return ""
	}
	return h.play
}

func (h *diagHookState) currentPlay() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.play
}

func (h *diagHookState) takeWaitingPlay(item string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.playWaiting || h.play == "" || h.playItem != item {
		return ""
	}
	h.playWaiting = false
	return h.play
}

func (h *diagHookState) setPlayWaiting(waiting bool) {
	h.mu.Lock()
	h.playWaiting = waiting
	h.mu.Unlock()
}

func (h *diagHookState) armPlay(id, item string, p *playback.Player, pos float64, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pending, h.pendingID, h.pendingItem, h.pendingPlayer = true, id, item, p
	h.sampler = diagPlaySample{}
	h.sampler.observe(p != nil && p.Playing(), pos, now, false)
}

func (h *diagHookState) resetPlaySample() {
	h.mu.Lock()
	h.pending = false
	h.sampler.reset()
	h.mu.Unlock()
}

func (h *diagHookState) samplePlay(p *playback.Player, item string, pos float64, playing bool, now time.Time, ended bool) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.pending {
		return "", false
	}
	if p == nil || h.pendingPlayer != p || h.pendingItem != item || ended {
		h.pending = false
		h.sampler.reset()
		return "", false
	}
	if !playing {
		if h.sampler.seen {
			h.pending = false
			h.sampler.reset()
		}
		return "", false
	}
	if h.sampler.observe(playing, pos, now, ended) {
		id := h.pendingID
		h.pending = false
		return id, true
	}
	return "", false
}

// diagHookRemember associates a key the task centre or check uses with the
// operation that started it.
func (a *app) diagHookRemember(id string, keys ...string) {
	a.diagHooks.bind(id, keys...)
}

// diagHookStart and diagHookStep are the production entry points. Once the app
// closes, late background work cannot start new operations or write more steps.
func (a *app) diagHookStart(kind, source string) string {
	if a.diagHooks.isStopped() {
		return ""
	}
	return a.diagStart(kind, source)
}

func (a *app) diagHookStep(id, stage, status, code, dependency, parent string) {
	a.recordHookStep(id, stage, status, code, dependency, parent, true)
}

// diagHookProgressStep records a stage inferred from changing progress text.
// Progress wording alone never marks an operation terminal, so a line that
// happens to say "已完成" or "失败" cannot hide the real business outcome.
func (a *app) diagHookProgressStep(id, stage, status, code, dependency, parent string) {
	a.recordHookStep(id, stage, status, code, dependency, parent, false)
}

// recordHookStep serializes the finished check, the write and the terminal
// mark together, so a concurrent late progress callback cannot pass the check
// and overwrite a real terminal failure or success.
func (a *app) recordHookStep(id, stage, status, code, dependency, parent string, business bool) {
	if id == "" || a.diagHooks.isStopped() {
		return
	}
	terminal := business && (status == "failed" || status == "cancelled" ||
		(status == "ok" && stage == diagHookStageDone))
	a.diagHooks.stepMu.Lock()
	defer a.diagHooks.stepMu.Unlock()
	if a.diagHooks.isFinished(id) && !terminal {
		return
	}
	a.diagStep(id, stage, status, code, dependency, parent)
	if terminal {
		a.diagHooks.markFinished(id)
	}
}

// diagHookLive reports whether an operation is still in the journal. After a
// clear, stale hook keys must not resolve or be reused for a new operation.
func (a *app) diagHookLive(id string) bool {
	if id == "" {
		return false
	}
	for _, op := range a.diagHistory() {
		if op.ID == id {
			return true
		}
	}
	return false
}

func (a *app) diagHookLookupLive(key string) string {
	id := a.diagHooks.lookup(key)
	if id == "" {
		return ""
	}
	if !a.diagHookLive(id) {
		a.diagHooks.forget(key)
		return ""
	}
	return id
}

// diagTaskID returns the operation that belongs to a task key: a task centre
// group key, a failure key, an episode ID or a component name. It returns ""
// when that task has no recorded operation.
func (a *app) diagTaskID(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	if id := a.diagHookLookupLive(key); id != "" {
		return id
	}
	if trimmed, ok := strings.CutPrefix(key, "job:"); ok {
		if id := a.diagHookLookupLive(trimmed); id != "" {
			return id
		}
	}
	return a.diagHookLookupLive("component:" + key)
}

// diagStageID finds the operation of one task stage for the task centre. The
// same episode can have separate media, subtitle, translation and narration
// records, and the task's kind chooses the right one before falling back to
// the episode's latest record.
func (a *app) diagStageID(kind taskKind, key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	var keys []string
	switch kind {
	case taskDownload:
		base := strings.TrimPrefix(key, "job:")
		keys = []string{"job:" + base, base}
	case taskMedia:
		keys = []string{"media:" + key}
	case taskSubtitle:
		keys = []string{"subtitle:" + key}
	case taskTranslate:
		keys = []string{"translate:" + key}
	case taskComponent:
		if key != "components" {
			keys = append(keys, "component:"+key)
		}
		keys = append(keys, "components")
	case taskNarration:
		keys = []string{"narration:" + key}
	default:
		keys = []string{key}
	}
	keys = append(keys, key)
	for _, k := range keys {
		if id := a.diagTaskID(k); id != "" {
			return id
		}
	}
	return ""
}

// diagHookPlayClick starts a playback operation, reusing the one that waited
// for the player to become ready on the same episode only.
func (a *app) diagHookPlayClick() string {
	item := a.item()
	itemID := ""
	if item != nil {
		itemID = item.Episode.ID
	}
	a.diagHooks.forgetPlayFor(itemID)
	if id := a.diagHooks.takeWaitingPlay(itemID); id != "" && a.diagHookLive(id) {
		return id
	}
	if id := a.diagHooks.currentPlayFor(itemID); id != "" {
		// A new click after a pause or an ended signal is a new operation.
		a.diagHooks.forgetPlay()
	}
	id := a.diagHookStart("play", diagHookSourcePlay)
	a.diagHooks.setPlayFor(id, itemID)
	a.diagHookRemember(id, "play")
	if itemID != "" {
		a.diagHookRemember(id, "play", itemID)
	}
	return id
}

// diagHookPlayWait records that playback was requested before the player was
// ready, so the automatic retry belongs to the same operation.
func (a *app) diagHookPlayWait(id string) {
	a.diagHookStep(id, diagHookStageRequested, "waiting", "", diagHookDepMedia, "")
	a.diagHooks.setPlayWaiting(true)
}

// diagHookPlayRequested records the play request without calling it success.
// The playback tick confirms it later from sampled Playing and position.
func (a *app) diagHookPlayRequested() {
	item := a.item()
	if item == nil || a.player == nil {
		return
	}
	itemID := item.Episode.ID
	id := a.diagHooks.currentPlayFor(itemID)
	if id == "" || !a.diagHookLive(id) {
		id = a.diagHookPlayClick()
		if !a.diagHookLive(id) {
			return
		}
	}
	a.diagHookRemember(id, "play", itemID)
	a.diagHookStep(id, diagHookStageRequested, "waiting", "", diagHookDepMedia, "")
	a.diagHooks.setPlayWaiting(false)
	if p := a.player; p != nil && p.Ready() {
		a.diagHooks.armPlay(id, itemID, p, p.Position().Seconds(), time.Now())
	}
}

// diagHookSamplePlayback feeds one playback tick's Playing and position into
// the request and confirms playback once when the position really advanced.
// ended is the tick's existing Ended result; the hook never reads Ended again.
func (a *app) diagHookSamplePlayback(p *playback.Player, item *library.Item, ended bool) {
	if p == nil || item == nil {
		a.diagHooks.resetPlaySample()
		return
	}
	if !a.diagHooks.hasPending() {
		return
	}
	id, confirmed := a.diagHooks.samplePlay(p, item.Episode.ID, p.Position().Seconds(), p.Playing(), time.Now(), ended)
	if id == "" || !confirmed {
		return
	}
	if !a.diagHookLive(id) {
		a.diagHooks.forgetPlay()
		return
	}
	a.diagHookRemember(id, "play", item.Episode.ID)
	a.diagHookStep(id, diagHookStagePlaying, "ok", diagHookCodePlayStart, diagHookDepMedia, "")
}

// diagHookResetPlaySample forgets an unconfirmed request after a manual seek,
// drag or loop change, so that action is not mistaken for a start signal.
func (a *app) diagHookResetPlaySample() {
	a.diagHooks.resetPlaySample()
}

// diagHookPlayPause closes the active playback operation's running state.
func (a *app) diagHookPlayPause() {
	id := a.diagHooks.currentPlay()
	if id == "" {
		return
	}
	a.diagHooks.setPlayWaiting(false)
	a.diagHooks.resetPlaySample()
	if a.diagHookLive(id) {
		a.diagHookStep(id, diagHookStagePause, "ok", "", "", "")
	}
	a.diagHooks.forgetPlay()
}

// diagStageTracker serializes progress stage changes for one operation, so
// concurrent progress callbacks cannot race on the last stage or write steps
// out of order.
type diagStageTracker struct {
	mu   sync.Mutex
	last string
}

func (t *diagStageTracker) step(a *app, id, text string) {
	if id == "" {
		return
	}
	stage, status, ok := diagHookProgressStage(text)
	if !ok {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if stage == t.last {
		return
	}
	t.last = stage
	a.diagHookProgressStep(id, stage, status, "", "", "")
}

func (t *diagStageTracker) set(a *app, id, stage, status string) {
	if id == "" || stage == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if stage == t.last {
		return
	}
	t.last = stage
	a.diagHookProgressStep(id, stage, status, "", "", "")
}

// diagHookRunKind and diagHookRunSource classify a single import run for the
// journal using only its fixed progress label, never the title in it.
func diagHookRunKind(status string) string {
	if strings.Contains(status, "下载") || strings.Contains(status, "链接") {
		return "download"
	}
	return "other"
}

func diagHookRunSource(status string) string {
	switch {
	case strings.Contains(status, "文档"):
		return diagHookSourceDocument
	case strings.Contains(status, "链接"):
		return diagHookSourceLink
	case strings.Contains(status, "更新") || strings.Contains(status, "加载"):
		return diagHookSourceSubscribe
	case strings.Contains(status, "下载"):
		return diagHookSourcePodcast
	}
	return diagHookSourceLocal
}

// diagHookFinishRun records the terminal state of a single import run.
func (a *app) diagHookFinishRun(id string, err error) {
	if id == "" {
		return
	}
	switch {
	case errors.Is(err, errNoSelection) || errors.Is(err, context.Canceled):
		a.diagHookStep(id, diagHookStageCancelled, "cancelled", "", "", "")
	case err != nil:
		code, dep := diagHookErrorCode(err)
		a.diagHookStep(id, diagHookFailureStage(code, dep), "failed", code, dep, "")
	default:
		a.diagHookStep(id, diagHookStageDone, "ok", "", "", "")
	}
}

// diagHookFinishJob records the terminal state of one subscription download
// attempt without storing the raw error.
func (a *app) diagHookFinishJob(j *importJob, err error) {
	if j == nil || j.diagID == "" {
		return
	}
	switch {
	case j.cancelling || errors.Is(err, context.Canceled):
		a.diagHookStep(j.diagID, diagHookStageCancelled, "cancelled", "", "", "")
	case err != nil:
		code, dep := diagHookErrorCode(err)
		a.diagHookStep(j.diagID, diagHookFailureStage(code, dep), "failed", code, dep, "")
	default:
		a.diagHookStep(j.diagID, diagHookStageDone, "ok", "", "", "")
	}
}

// diagHookPlayFail records why playback could not start or open.
func (a *app) diagHookPlayFail(code, dep string) {
	itemID := ""
	if item := a.item(); item != nil {
		itemID = item.Episode.ID
	}
	id := a.diagHooks.currentPlayFor(itemID)
	if id == "" || !a.diagHookLive(id) {
		id = a.diagHookStart("play", diagHookSourcePlay)
		a.diagHooks.setPlayFor(id, itemID)
		a.diagHookRemember(id, "play")
		if itemID != "" {
			a.diagHookRemember(id, "play", itemID)
		}
	}
	a.diagHooks.setPlayWaiting(false)
	a.diagHooks.resetPlaySample()
	a.diagHookStep(id, diagHookStageNoPlayback, "failed", code, dep, "")
}

// diagHookOpKey carries the operation ID into a worker without touching app
// state there.
type diagHookOpKey struct{}

func diagHookWithOp(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, diagHookOpKey{}, id)
}

func diagHookOpOf(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(diagHookOpKey{}).(string)
	return id
}

// diagHookDependency maps a tool or model name to its preset category.
func diagHookDependency(name string) string {
	switch {
	case name == tools.FFmpeg:
		return diagHookDepMedia
	case name == tools.YtDlp || name == tools.Bun:
		return diagHookDepDownload
	case name == tools.KokoroModel || name == tools.SherpaRuntime:
		return diagHookDepNarration
	case name == tools.TranslationModel:
		return diagHookDepTranslate
	case name == tools.CrispASR || strings.HasPrefix(name, "model:"):
		return diagHookDepRecognize
	}
	return diagHookDepShared
}

// diagHookDependencyText maps a component label to its dependency category.
func diagHookDependencyText(label string) string {
	switch {
	case strings.Contains(label, "翻译"):
		return diagHookDepTranslate
	case strings.Contains(label, "朗读") || strings.Contains(label, "语音合成"):
		return diagHookDepNarration
	case strings.Contains(label, "识别"):
		return diagHookDepRecognize
	case strings.Contains(label, "媒体") || strings.Contains(label, "ffmpeg"):
		return diagHookDepMedia
	case strings.Contains(label, "视频") || strings.Contains(label, "下载"):
		return diagHookDepDownload
	}
	return diagHookDepShared
}

// diagHookProgressStage turns a business progress line into a preset stage and
// status. It only looks at fixed phrases, never storing the line itself.
func diagHookProgressStage(text string) (stage, status string, ok bool) {
	switch {
	case strings.Contains(text, "等待确认"):
		return diagHookStageWaitAsk, "waiting", true
	case strings.Contains(text, "等待"):
		return diagHookStageWaitTool, "waiting", true
	case strings.Contains(text, "失败") || strings.Contains(text, "错误"):
		return diagHookStageFailed, "failed", true
	case strings.Contains(text, "正在下载") || strings.Contains(text, "下载源") || strings.Contains(text, "正在测速"):
		return diagHookStageDownload, "running", true
	case strings.Contains(text, "正在解压") || strings.Contains(text, "正在校验") || strings.Contains(text, "正在解析"):
		return diagHookStageProcess, "running", true
	case strings.Contains(text, "正在识别") || strings.Contains(text, "正在转写") || strings.Contains(text, "语音转写"):
		return diagHookStageRecognize, "running", true
	case strings.Contains(text, "正在翻译"):
		return diagHookStageTranslate, "running", true
	case strings.Contains(text, "正在保存") || strings.Contains(text, "正在写入") || strings.Contains(text, "写入"):
		return diagHookStageSave, "running", true
	case strings.Contains(text, "已完成") || strings.Contains(text, "已保存"):
		return diagHookStageDone, "ok", true
	case strings.Contains(text, "正在读取") || strings.Contains(text, "正在获取") || strings.Contains(text, "正在核对"):
		return diagHookStagePrepare, "running", true
	}
	return "", "", false
}

// diagHookFailureStage chooses the preset stage a failure stopped at from its
// safe category, so the local check can point at the right next step.
func diagHookFailureStage(code, dep string) string {
	switch code {
	case diagHookCodeDlDisk:
		return "写入失败"
	case diagHookCodeDlNetwork, diagHookCodeDlAuth:
		return "连接失败"
	case diagHookCodeDlComp:
		if dep == diagHookDepShared {
			return "下载失败"
		}
		return "等待组件"
	case diagHookCodeDlParse:
		return "解析失败"
	case diagHookCodeSubFail:
		return "识别失败"
	case diagHookCodeSubCPU:
		return diagSubtitleCPUStage
	case diagHookCodeTrFail:
		return "翻译失败"
	case diagHookCodePlayOpen, diagHookCodePlayStart, diagHookCodePlayFail:
		return diagHookStageNoPlayback
	}
	if ev, ok := diagDownloadEvidence[code]; ok {
		return ev.Stage
	}
	return diagHookStageFailed
}

// diagHookErrorCode folds a failure into a stable category and dependency.
// The raw error never leaves this function.
func diagHookErrorCode(err error) (code, dep string) {
	if err == nil {
		return "", ""
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "", ""
	}
	if errors.Is(err, transcribe.ErrUnsupportedCPU) {
		return diagHookCodeSubCPU, diagHookDepRecognize
	}
	var downloadErr *source.DownloadError
	if errors.As(err, &downloadErr) {
		if c := downloadErr.Code(); c != "" {
			if _, ok := diagDownloadEvidence[c]; ok {
				if downloadErr.Op == source.DownloadOpReceive {
					return c, ""
				}
				return c, diagHookDepDisk
			}
		}
	}
	msg := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, errComponentDeferred):
		return diagHookCodeDlComp, diagHookDepShared
	case strings.Contains(msg, "permission") || strings.Contains(msg, "no space") || strings.Contains(msg, "disk full") ||
		strings.Contains(msg, "read-only") || strings.Contains(msg, "保存") || strings.Contains(msg, "写入") ||
		strings.Contains(msg, "权限") || strings.Contains(msg, "空间"):
		return diagHookCodeDlDisk, diagHookDepDisk
	case strings.Contains(msg, "组件") || strings.Contains(msg, "model") || strings.Contains(msg, "ffmpeg") ||
		strings.Contains(msg, "yt-dlp") || strings.Contains(msg, "bun") || strings.Contains(msg, "引擎"):
		return diagHookCodeDlComp, diagHookDepShared
	case strings.Contains(msg, "login") || strings.Contains(msg, "auth") || strings.Contains(msg, "cookie") ||
		strings.Contains(msg, "登录") || strings.Contains(msg, "401") || strings.Contains(msg, "403"):
		return diagHookCodeDlAuth, diagHookDepNetwork
	case strings.Contains(msg, "timeout") || strings.Contains(msg, "connection") || strings.Contains(msg, "resolve") ||
		strings.Contains(msg, "tls") || strings.Contains(msg, "dial") || strings.Contains(msg, "http") ||
		strings.Contains(msg, "网络") || strings.Contains(msg, "连接") || strings.Contains(msg, "超时"):
		return diagHookCodeDlNetwork, diagHookDepNetwork
	case strings.Contains(msg, "parse") || strings.Contains(msg, "解析") || strings.Contains(msg, "格式") ||
		strings.Contains(msg, "字幕"):
		return diagHookCodeDlParse, ""
	}
	return diagHookCodeDlFail, ""
}

// diagHookDownloadSource chooses the preset source of a subscription episode.
func diagHookDownloadSource(item library.ShowItem) string {
	if _, ok := source.VideoOf(item.AudioURL); ok {
		return diagHookSourceVideo
	}
	return diagHookSourcePodcast
}

// diagEngineFact names the transcription engine with fixed text only: the
// Windows compatibility decision is useful in a snapshot, while CPU model and
// instruction-set details are device identifiers that must stay out of it.
func diagEngineFact(goos string, legacy bool) string {
	if goos != "windows" {
		return ""
	}
	if legacy {
		return "转写引擎：兼容引擎"
	}
	return "转写引擎：标准引擎"
}

func (a *app) diagSnapshotEngineFact() string {
	return a.diagSnapshotEngineFactFor(runtime.GOOS)
}

// diagSnapshotEngineFactFor reads the engine the toolbox actually resolves to.
// Non-Windows never touches the toolbox; Windows only reads manager state.
func (a *app) diagSnapshotEngineFactFor(goos string) string {
	if goos != "windows" {
		return ""
	}
	return diagEngineFact(goos, a.toolbox().CrispASRIsLegacy())
}

// diagSnapshot returns the safe Chinese facts about the open episode's
// playback and subtitles as they are now. It is called on the UI thread, keeps
// titles, paths, URLs and subtitle text out, and never starts a check or
// changes playback or study state.
func (a *app) diagSnapshot() []string {
	var lines []string
	item := a.item()
	if item == nil {
		lines = append(lines, "播放：未打开素材")
		if engine := a.diagSnapshotEngineFact(); engine != "" {
			lines = append(lines, engine)
		}
		return lines
	}
	switch a.media {
	case mediaMissing:
		lines = append(lines, "媒体：文件缺失")
	case mediaReplaced:
		lines = append(lines, "媒体：文件已被替换")
	}
	p := a.player
	switch {
	case p == nil:
		lines = append(lines, "播放器：未打开")
	case !p.Ready():
		if p.Err() != nil {
			lines = append(lines, "播放器：打开失败")
		} else {
			lines = append(lines, "播放器：加载中")
		}
	default:
		state := "已暂停"
		if p.Playing() {
			state = "播放中"
		}
		pos, dur := p.Position().Seconds(), p.Duration().Seconds()
		if dur > 0 {
			lines = append(lines, fmt.Sprintf("播放器：已就绪 · %s · %s / %s", state, clock(pos), clock(dur)))
		} else {
			lines = append(lines, fmt.Sprintf("播放器：已就绪 · %s · %s", state, clock(pos)))
		}
	}
	ep := item.Episode
	mode := "观看聆听"
	switch item.Session.Mode {
	case study.Shadow:
		mode = "口语跟读"
	case study.Dictation:
		mode = "听写练习"
	}
	lines = append(lines, "练习模式："+mode)
	pos := item.Session.Position
	if p != nil && p.Ready() {
		pos = p.Position().Seconds()
	}
	if len(ep.Segments) > 0 {
		idx := a.index()
		if idx < 0 || idx >= len(ep.Segments) {
			idx = 0
		}
		lines = append(lines, fmt.Sprintf("当前句：第 %d / %d 句", idx+1, len(ep.Segments)))
		seg := ep.Segments[idx]
		if unit, ok := a.practiceUnitAt(idx); ok && unit.Segment.ID != "" {
			seg = unit.Segment
		}
		if a.concealsPracticeAnswer() {
			lines = append(lines, "当前句字幕：已隐藏（练习答案保护）")
		} else {
			hasEn := strings.TrimSpace(seg.Text) != ""
			hasZh := strings.TrimSpace(seg.Translation) != ""
			switch {
			case hasEn && hasZh:
				lines = append(lines, "当前句字幕：英文和中文")
			case hasEn:
				lines = append(lines, "当前句字幕：只有英文")
			case hasZh:
				lines = append(lines, "当前句字幕：只有中文")
			default:
				lines = append(lines, "当前句字幕：空白")
			}
		}
	} else {
		lines = append(lines, "当前句：无")
	}
	if ep.Pending != nil {
		progress := "字幕：已生成至 " + clock(ep.Pending.Done)
		if ep.Pending.Total > 0 {
			progress += " / " + clock(ep.Pending.Total)
		}
		lines = append(lines, progress)
		switch {
		case ep.Pending.Covered(pos):
			lines = append(lines, "当前区间：已生成")
		case !ep.Pending.Reached && pos >= ep.Pending.Done:
			lines = append(lines, "当前区间：待生成")
		default:
			lines = append(lines, "当前区间：缺口待补")
		}
	} else if len(ep.Segments) > 0 {
		lines = append(lines, "字幕：已完整")
	} else {
		lines = append(lines, "字幕：无")
	}
	switch {
	case a.rec.paused[ep.ID]:
		lines = append(lines, "识别任务：已暂停")
	case a.rec.running && a.rec.episode == ep.ID:
		lines = append(lines, "识别任务：进行中")
	case a.recognizing(ep.ID):
		lines = append(lines, "识别任务：排队中")
	}
	switch {
	case a.tr.paused[ep.ID]:
		lines = append(lines, "翻译任务：已暂停")
	case a.tr.running && a.tr.episode == ep.ID:
		lines = append(lines, "翻译任务：进行中")
	case a.translating(ep.ID):
		lines = append(lines, "翻译任务：排队中")
	}
	if engine := a.diagSnapshotEngineFact(); engine != "" {
		lines = append(lines, engine)
	}
	return lines
}
