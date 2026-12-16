package desktop

import (
	"context"
	"errors"
	"sync"
	"time"

	"earloop/internal/playback"
)

// Speech diagnosis: word pronunciation, phrases and saved example sentences
// each start one "play" operation. The journal only keeps preset stages and
// classification codes; word text, sentence text, paths and raw errors never
// leave the trace. The player's start callback only proves a playback request
// was made; real progress comes from playback.WithAudioProgress (position > 0)
// or the natural end of playback, never from the request itself or from the
// user hearing sound.

const (
	diagSpeechSourceWord     = "单词朗读"
	diagSpeechSourceSentence = "例句朗读"
	diagSpeechSourcePhrase   = "短语朗读"

	// No progress after a playback request is recorded as unconfirmed, never
	// as a timeout: the app did not impose a timeout of its own.
	diagSpeechNoStartDelay = 8 * time.Second
)

const (
	diagSpeechCodeCacheOK     = "SPK-CACHE-OK"
	diagSpeechCodeSynthOK     = "SPK-SYNTH-OK"
	diagSpeechCodeClipOK      = "SPK-CLIP-OK"
	diagSpeechCodeLocalReturn = "SPK-LOCAL-RETURN"
	diagSpeechCodeLocalBad    = "SPK-LOCAL-FAIL"
	diagSpeechCodeNoProgress  = "SPK-NO-PROGRESS"
	diagSpeechCodeSynthBad    = "SPK-SYNTH-FAIL"
	diagSpeechCodePlayBad     = "SPK-PLAY-FAIL"
	diagSpeechCodeClipBad     = "SPK-CLIP-FAIL"
	diagSpeechCodeDeferred    = "SPK-DEFERRED"
	diagSpeechCodeStopped     = "SPK-STOPPED"
)

// diagSpeechEvidence is the fixed explanation attached to each speech
// classification code, merged into the store's whitelist at start-up.
var diagSpeechEvidence = map[string]diagEvidence{
	diagSpeechCodeCacheOK: {
		Stage:     "缓存音频已播完",
		Technical: "speech.cache · play · ended",
		Hint:      "播放流程正常结束；若没有声音，请检查系统声音输出设备。",
	},
	diagSpeechCodeSynthOK: {
		Stage:     "合成音频已播完",
		Technical: "speech.synth · play · ended",
		Hint:      "播放流程正常结束；若没有声音，请检查系统声音输出设备。",
	},
	diagSpeechCodeClipOK: {
		Stage:     "原声例句已播完",
		Technical: "speech.clip · original · ended",
		Hint:      "原声播放流程正常结束；若没有声音，请检查系统声音输出设备。",
	},
	diagSpeechCodeLocalReturn: {
		Stage:     "本地朗读调用返回",
		Technical: "speech.local · call · returned",
		Hint:      "本地朗读没有播放进度信号；若没有声音，请检查系统声音输出设备。",
	},
	diagSpeechCodeLocalBad: {
		Stage:     "本地朗读调用失败",
		Technical: "speech.local · call · failed",
		Hint:      "请检查本地朗读组件后重试。",
	},
	diagSpeechCodeNoProgress: {
		Stage:     "未确认播放推进",
		Technical: "speech.play · progress · unconfirmed",
		Hint:      "播放请求已发出，但 8 秒内未确认播放进度；请检查系统声音输出设备或朗读组件后重试。",
	},
	diagSpeechCodeSynthBad: {
		Stage:     "音频合成失败",
		Technical: "speech.synth · local · failed",
		Hint:      "请检查本地朗读组件后重试。",
	},
	diagSpeechCodePlayBad: {
		Stage:     "音频播放失败",
		Technical: "speech.play · output · failed",
		Hint:      "请检查媒体工具和系统声音输出设备后重试。",
	},
	diagSpeechCodeClipBad: {
		Stage:     "原句音频提取失败",
		Technical: "speech.clip · extract · failed",
		Hint:      "请检查原素材和媒体工具后重试。",
	},
	diagSpeechCodeDeferred: {
		Stage:     "等待朗读组件",
		Technical: "speech.synth · component · deferred",
		Hint:      "请在组件下载中确认并安装朗读模型后重试。",
	},
	diagSpeechCodeStopped: {
		Stage:     "播放已停止",
		Technical: "speech.play · cancel · stopped",
		Hint:      "播放已停止或切换；需要时重新点击播放。",
	},
}

type diagSpeechPhase int

const (
	diagSpeechPhaseNone diagSpeechPhase = iota
	diagSpeechPhaseSynth
	diagSpeechPhasePlay
	diagSpeechPhaseClip
	diagSpeechPhaseLocal
)

type diagSpeechTraceKey struct{}

func diagSpeechWithTrace(ctx context.Context, t *diagSpeechTrace) context.Context {
	if t == nil || t.id == "" {
		return ctx
	}
	return context.WithValue(ctx, diagSpeechTraceKey{}, t)
}

func diagSpeechTraceFrom(ctx context.Context) *diagSpeechTrace {
	if ctx == nil {
		return nil
	}
	t, _ := ctx.Value(diagSpeechTraceKey{}).(*diagSpeechTrace)
	return t
}

// diagSpeechTrace guards one click's operation. Every callback and timer holds
// the trace it was started for, so a late start, progress or completion after
// a stop, switch or retry cannot write into another operation.
type diagSpeechTrace struct {
	a  *app
	id string

	mu           sync.Mutex
	closed       bool
	requested    bool
	confirmed    bool
	fromCache    bool
	synthesized  bool
	originalClip bool
	phase        diagSpeechPhase
	timer        *time.Timer
	delay        time.Duration
	lastStage    string
	lastStatus   string
}

func newDiagSpeechTrace(a *app, id string) *diagSpeechTrace {
	if a == nil || id == "" {
		return nil
	}
	return &diagSpeechTrace{a: a, id: id}
}

func (t *diagSpeechTrace) noteStageLocked(stage, status string) {
	if t.closed || t.id == "" {
		return
	}
	if t.lastStage == stage && t.lastStatus == status {
		return
	}
	t.lastStage, t.lastStatus = stage, status
	t.a.diagHookStep(t.id, stage, status, "", "", "")
}

func (t *diagSpeechTrace) terminalLocked(code, status, dep string) {
	t.closed = true
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	stage := "未知"
	if ev, ok := diagEvidenceFor(code); ok {
		stage = ev.Stage
	}
	t.lastStage, t.lastStatus = stage, status
	t.a.diagHookStep(t.id, stage, status, code, dep, "")
}

// noteCache records a sound read from the local pronunciation cache.
func (t *diagSpeechTrace) noteCache() {
	if t == nil || t.id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.fromCache {
		return
	}
	t.fromCache = true
	t.noteStageLocked("已读取", "ok")
}

// noteSynthStart records that real synthesis has begun.
func (t *diagSpeechTrace) noteSynthStart() {
	if t == nil || t.id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.phase = diagSpeechPhaseSynth
	t.noteStageLocked("合成中", "running")
}

// noteSynthDone records that the local engine finished producing samples.
func (t *diagSpeechTrace) noteSynthDone() {
	if t == nil || t.id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.synthesized = true
	t.phase = diagSpeechPhaseSynth
	t.noteStageLocked("已合成", "ok")
}

// notePrepared records a sound that was prepared before the click; the
// preparation itself belongs to the question, not this operation.
func (t *diagSpeechTrace) notePrepared(cached bool) {
	if t == nil || t.id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	if cached {
		if t.fromCache {
			return
		}
		t.fromCache = true
		t.noteStageLocked("已读取", "ok")
		return
	}
	if t.synthesized {
		return
	}
	t.synthesized = true
	t.noteStageLocked("已合成", "ok")
}

// noteClipPhase marks an example-sentence clip as still being extracted.
func (t *diagSpeechTrace) noteClipPhase() {
	if t == nil || t.id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.requested {
		return
	}
	t.phase = diagSpeechPhaseClip
}

// noteOriginalClip marks that the real original-audio clip is about to play,
// as opposed to the local voice fallback.
func (t *diagSpeechTrace) noteOriginalClip() {
	if t == nil || t.id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.originalClip = true
	if !t.requested {
		t.phase = diagSpeechPhaseClip
	}
}

// noteLocalCall marks the fallback local(ctx, text) call, which has no
// progress API and can only report that the call returned.
func (t *diagSpeechTrace) noteLocalCall() {
	if t == nil || t.id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.phase = diagSpeechPhaseLocal
}

// requestPlay records the playback request and arms the 8-second progress
// check. The player's start callback is right after Play and proves only that
// playback was requested; it never clears the check.
func (t *diagSpeechTrace) requestPlay() {
	if t == nil || t.id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.requested || t.confirmed {
		return
	}
	t.requested = true
	t.phase = diagSpeechPhasePlay
	t.noteStageLocked(diagHookStageRequested, "waiting")
	delay := t.delay
	if delay <= 0 {
		delay = diagSpeechNoStartDelay
	}
	t.timer = time.AfterFunc(delay, t.noProgress)
}

// progress records real playback progress from Position() > 0. It is not
// proof that the learner heard sound, only that the player advanced.
func (t *diagSpeechTrace) progress() {
	if t == nil || t.id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.confirmed {
		return
	}
	t.confirmed = true
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
	t.noteStageLocked(diagHookStagePlaying, "ok")
}

// noProgress records the unconfirmed state at 8 seconds without closing the
// operation, so later progress or a natural end can still replace it. The
// play request did happen; this never claims it was not requested or timed out.
func (t *diagSpeechTrace) noProgress() {
	if t == nil || t.id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.confirmed || !t.requested {
		return
	}
	t.timer = nil
	stage := "未知"
	if ev, ok := diagEvidenceFor(diagSpeechCodeNoProgress); ok {
		stage = ev.Stage
	}
	t.lastStage, t.lastStatus = stage, "waiting"
	t.a.diagHookStep(t.id, stage, "waiting", diagSpeechCodeNoProgress, "", "")
}

// stop closes the operation as stopped; late callbacks for it are ignored.
func (t *diagSpeechTrace) stop() {
	if t == nil || t.id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.terminalLocked(diagSpeechCodeStopped, "cancelled", "")
}

// finish records the terminal state of the play call. A nil error is still
// summarized with a preset code so a silent output has a technical record.
func (t *diagSpeechTrace) finish(err error) {
	if t == nil || t.id == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	switch {
	case err == nil:
		code := diagSpeechCodeLocalReturn
		switch {
		case t.phase == diagSpeechPhaseLocal:
			code = diagSpeechCodeLocalReturn
		case t.originalClip:
			code = diagSpeechCodeClipOK
		case t.fromCache:
			code = diagSpeechCodeCacheOK
		case t.synthesized:
			code = diagSpeechCodeSynthOK
		}
		t.terminalLocked(code, "ok", "")
	case errors.Is(err, context.Canceled):
		t.terminalLocked(diagSpeechCodeStopped, "cancelled", "")
	case errors.Is(err, errComponentDeferred):
		t.terminalLocked(diagSpeechCodeDeferred, "waiting", diagHookDepNarration)
	case t.phase == diagSpeechPhaseLocal:
		t.terminalLocked(diagSpeechCodeLocalBad, "failed", "")
	case t.phase == diagSpeechPhaseSynth:
		t.terminalLocked(diagSpeechCodeSynthBad, "failed", diagHookDepNarration)
	case t.phase == diagSpeechPhaseClip:
		t.terminalLocked(diagSpeechCodeClipBad, "failed", diagHookDepMedia)
	default:
		t.terminalLocked(diagSpeechCodePlayBad, "failed", "音频输出")
	}
}

// diagSpeechWithProgress binds playback progress reporting to ctx.
func diagSpeechWithProgress(ctx context.Context) context.Context {
	return playback.WithAudioProgress(ctx, func() {
		diagSpeechTraceFrom(ctx).progress()
	})
}

// diagSpeechPlayStarted wraps the player's start callback: it records only the
// playback request and leaves UI state alone on the start path.
func diagSpeechPlayStarted(ctx context.Context, started func()) func() {
	return func() {
		diagSpeechTraceFrom(ctx).requestPlay()
		if started != nil {
			started()
		}
	}
}
