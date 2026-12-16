package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"earloop/internal/playback"
	"earloop/internal/wordbook"
	"github.com/egoist/mygo/audio"
)

func diagSpeechTestOp(t *testing.T, a *app, id string) diagOp {
	t.Helper()
	for _, op := range a.diagHistory() {
		if op.ID == id {
			return op
		}
	}
	t.Fatalf("operation %q not found", id)
	return diagOp{}
}

func diagSpeechTrailStages(op diagOp) []string {
	out := make([]string, 0, len(op.Trail))
	for _, step := range op.Trail {
		out = append(out, step.Stage)
	}
	return out
}

func diagSpeechHasStage(stages []string, want string) bool {
	for _, stage := range stages {
		if stage == want {
			return true
		}
	}
	return false
}

func TestDiagSpeechEvidenceTable(t *testing.T) {
	if diagSpeechNoStartDelay != 8*time.Second {
		t.Fatalf("no-progress wait = %v, want 8s", diagSpeechNoStartDelay)
	}
	required := []string{
		diagSpeechCodeCacheOK, diagSpeechCodeSynthOK, diagSpeechCodeClipOK,
		diagSpeechCodeLocalReturn, diagSpeechCodeLocalBad, diagSpeechCodeNoProgress,
		diagSpeechCodeSynthBad, diagSpeechCodePlayBad, diagSpeechCodeClipBad,
		diagSpeechCodeDeferred, diagSpeechCodeStopped,
	}
	for _, code := range required {
		ev, ok := diagSpeechEvidence[code]
		if !ok {
			t.Fatalf("missing speech evidence for %q", code)
		}
		if len(code) > 24 || !diagEvidenceCodeValid(code) {
			t.Fatalf("code %q violates the compact preset rule", code)
		}
		if strings.TrimSpace(ev.Stage) == "" || strings.TrimSpace(ev.Technical) == "" || strings.TrimSpace(ev.Hint) == "" {
			t.Fatalf("incomplete speech evidence %q: %+v", code, ev)
		}
		got, ok := diagEvidenceFor(code)
		if !ok || got != ev {
			t.Fatalf("diagEvidenceFor(%q) = %+v, %v; want %+v", code, got, ok, ev)
		}
		if !diagCodes[code] || !diagStages[ev.Stage] {
			t.Fatalf("evidence %q/%q was not merged into the store whitelist", code, ev.Stage)
		}
	}
	for code, ev := range diagSpeechEvidence {
		for _, overclaim := range []string{"已听到", "有声", "收到播放开始"} {
			if strings.Contains(ev.Stage, overclaim) {
				t.Fatalf("evidence %q overclaims %q: %q", code, overclaim, ev.Stage)
			}
		}
	}
}

func TestDiagSpeechTraceSuccessKeepsCodesAtTerminal(t *testing.T) {
	tests := []struct {
		name       string
		run        func(tr *diagSpeechTrace)
		wantCode   string
		wantStages []string
		absent     []string
	}{
		{
			name: "cached with progress",
			run: func(tr *diagSpeechTrace) {
				tr.noteCache()
				tr.requestPlay()
				tr.progress()
				tr.finish(nil)
			},
			wantCode:   diagSpeechCodeCacheOK,
			wantStages: []string{"已点击", "已读取", "已请求播放", "已开始播放"},
		},
		{
			name: "synthesized with progress",
			run: func(tr *diagSpeechTrace) {
				tr.noteSynthStart()
				tr.noteSynthDone()
				tr.requestPlay()
				tr.progress()
				tr.finish(nil)
			},
			wantCode:   diagSpeechCodeSynthOK,
			wantStages: []string{"已点击", "合成中", "已合成", "已请求播放", "已开始播放"},
		},
		{
			name: "synthesized natural end without progress tick",
			run: func(tr *diagSpeechTrace) {
				tr.noteSynthStart()
				tr.noteSynthDone()
				tr.requestPlay()
				tr.finish(nil)
			},
			wantCode:   diagSpeechCodeSynthOK,
			wantStages: []string{"已点击", "合成中", "已合成", "已请求播放"},
			absent:     []string{"已开始播放"},
		},
		{
			name: "original clip with progress",
			run: func(tr *diagSpeechTrace) {
				tr.noteClipPhase()
				tr.noteOriginalClip()
				tr.requestPlay()
				tr.progress()
				tr.finish(nil)
			},
			wantCode:   diagSpeechCodeClipOK,
			wantStages: []string{"已点击", "已请求播放", "已开始播放"},
		},
		{
			name: "original clip natural end",
			run: func(tr *diagSpeechTrace) {
				tr.noteClipPhase()
				tr.noteOriginalClip()
				tr.requestPlay()
				tr.finish(nil)
			},
			wantCode:   diagSpeechCodeClipOK,
			wantStages: []string{"已点击", "已请求播放"},
			absent:     []string{"已开始播放"},
		},
		{
			name: "local fallback call return",
			run: func(tr *diagSpeechTrace) {
				tr.noteLocalCall()
				tr.finish(nil)
			},
			wantCode:   diagSpeechCodeLocalReturn,
			wantStages: []string{"已点击"},
			absent:     []string{"已开始播放", "已请求播放"},
		},
		{
			name: "prepared cache",
			run: func(tr *diagSpeechTrace) {
				tr.notePrepared(true)
				tr.requestPlay()
				tr.finish(nil)
			},
			wantCode:   diagSpeechCodeCacheOK,
			wantStages: []string{"已点击", "已读取", "已请求播放"},
		},
		{
			name: "prepared synthesis",
			run: func(tr *diagSpeechTrace) {
				tr.notePrepared(false)
				tr.requestPlay()
				tr.finish(nil)
			},
			wantCode:   diagSpeechCodeSynthOK,
			wantStages: []string{"已点击", "已合成", "已请求播放"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := diagHookTestApp(t)
			id := a.diagStart("play", diagSpeechSourceWord)
			tr := newDiagSpeechTrace(a, id)
			tc.run(tr)
			op := diagSpeechTestOp(t, a, id)
			ev, ok := diagEvidenceFor(tc.wantCode)
			if !ok {
				t.Fatalf("no evidence for %q", tc.wantCode)
			}
			if op.Kind != "play" || op.Source != diagSpeechSourceWord || op.Status != "ok" || op.Code != tc.wantCode || op.Stage != ev.Stage {
				t.Fatalf("operation = %+v", op)
			}
			stages := diagSpeechTrailStages(op)
			for _, want := range tc.wantStages {
				if !diagSpeechHasStage(stages, want) {
					t.Fatalf("trail %v lacks %q", stages, want)
				}
			}
			for _, no := range tc.absent {
				if diagSpeechHasStage(stages, no) {
					t.Fatalf("trail %v should not contain %q", stages, no)
				}
			}
			if tc.wantCode == diagSpeechCodeLocalReturn {
				if strings.Contains(ev.Stage, "播完") || strings.Contains(ev.Stage, "结束") {
					t.Fatalf("local fallback overclaims completion: %q", ev.Stage)
				}
			}
			if len(op.Trail) == 0 || op.Trail[len(op.Trail)-1].Code != tc.wantCode {
				t.Fatalf("terminal trail lacks code %q: %+v", tc.wantCode, op.Trail)
			}
			for _, step := range op.Trail[:len(op.Trail)-1] {
				if step.Code != "" {
					t.Fatalf("successful process step carries a code: %+v", step)
				}
			}
		})
	}
}

func TestDiagSpeechFailuresNeverKeepRawText(t *testing.T) {
	const secret = "SecretWord /Users/alice/private.mp3 https://example.com/?token=abc"
	tests := []struct {
		name     string
		run      func(tr *diagSpeechTrace)
		wantCode string
		status   string
	}{
		{
			name: "synthesis",
			run: func(tr *diagSpeechTrace) {
				tr.noteSynthStart()
				tr.finish(errors.New(secret))
			},
			wantCode: diagSpeechCodeSynthBad,
			status:   "failed",
		},
		{
			name: "playback",
			run: func(tr *diagSpeechTrace) {
				tr.noteSynthDone()
				tr.requestPlay()
				tr.finish(errors.New(secret))
			},
			wantCode: diagSpeechCodePlayBad,
			status:   "failed",
		},
		{
			name: "clip extraction",
			run: func(tr *diagSpeechTrace) {
				tr.noteClipPhase()
				tr.finish(errors.New(secret))
			},
			wantCode: diagSpeechCodeClipBad,
			status:   "failed",
		},
		{
			name: "local call",
			run: func(tr *diagSpeechTrace) {
				tr.noteLocalCall()
				tr.finish(errors.New(secret))
			},
			wantCode: diagSpeechCodeLocalBad,
			status:   "failed",
		},
		{
			name: "deferred component",
			run: func(tr *diagSpeechTrace) {
				tr.noteSynthStart()
				tr.finish(errComponentDeferred)
			},
			wantCode: diagSpeechCodeDeferred,
			status:   "waiting",
		},
		{
			name: "cancelled",
			run: func(tr *diagSpeechTrace) {
				tr.requestPlay()
				tr.finish(context.Canceled)
			},
			wantCode: diagSpeechCodeStopped,
			status:   "cancelled",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := diagHookTestApp(t)
			id := a.diagStart("play", diagSpeechSourceWord)
			tr := newDiagSpeechTrace(a, id)
			tc.run(tr)
			op := diagSpeechTestOp(t, a, id)
			ev, ok := diagEvidenceFor(tc.wantCode)
			if !ok {
				t.Fatalf("no evidence for %q", tc.wantCode)
			}
			if op.Code != tc.wantCode || op.Status != tc.status || op.Stage != ev.Stage {
				t.Fatalf("operation = %+v", op)
			}
			raw, err := json.Marshal(a.diagHistory())
			if err != nil {
				t.Fatal(err)
			}
			for _, leak := range []string{"SecretWord", "/Users/alice", "private.mp3", "example.com", "token=abc"} {
				if strings.Contains(string(raw), leak) {
					t.Fatalf("journal leaked %q: %s", leak, raw)
				}
			}
		})
	}
}

func TestDiagSpeechNoProgressStaysUnconfirmedThenLateProgressWins(t *testing.T) {
	a := diagHookTestApp(t)
	id := a.diagStart("play", diagSpeechSourceWord)
	tr := newDiagSpeechTrace(a, id)
	tr.delay = 20 * time.Millisecond
	tr.noteCache()
	tr.requestPlay()

	deadline := time.Now().Add(2 * time.Second)
	var op diagOp
	for {
		op = diagSpeechTestOp(t, a, id)
		if op.Code == diagSpeechCodeNoProgress {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no-progress state never recorded: %+v", op)
		}
		time.Sleep(2 * time.Millisecond)
	}
	ev, _ := diagEvidenceFor(diagSpeechCodeNoProgress)
	if op.Status != "waiting" || op.Stage != ev.Stage {
		t.Fatalf("unconfirmed operation = %+v", op)
	}
	for _, wrong := range []string{"超时", "失败", "未收到播放请求", "没收到播放请求"} {
		if strings.Contains(op.Stage, wrong) {
			t.Fatalf("missing progress was misreported as %q: %q", wrong, op.Stage)
		}
	}

	// Real progress arriving after the reminder still updates the same op.
	tr.progress()
	op = diagSpeechTestOp(t, a, id)
	if op.Stage != diagHookStagePlaying || op.Status != "ok" || op.Code != "" {
		t.Fatalf("late progress did not replace unconfirmed state: %+v", op)
	}
	tr.finish(nil)
	op = diagSpeechTestOp(t, a, id)
	if op.Code != diagSpeechCodeCacheOK || op.Status != "ok" {
		t.Fatalf("terminal state after late progress = %+v", op)
	}
}

func TestDiagSpeechClipExtractionDoesNotCountAsWait(t *testing.T) {
	a := diagHookTestApp(t)
	id := a.diagStart("play", diagSpeechSourceSentence)
	tr := newDiagSpeechTrace(a, id)
	tr.delay = 20 * time.Millisecond
	tr.noteClipPhase()
	time.Sleep(60 * time.Millisecond)
	op := diagSpeechTestOp(t, a, id)
	if op.Code != "" || op.Stage != "已点击" {
		t.Fatalf("clip extraction armed the progress wait: %+v", op)
	}
	tr.noteOriginalClip()
	tr.requestPlay()
	deadline := time.Now().Add(2 * time.Second)
	for {
		op = diagSpeechTestOp(t, a, id)
		if op.Code == diagSpeechCodeNoProgress {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no-progress state never recorded after playback request: %+v", op)
		}
		time.Sleep(2 * time.Millisecond)
	}
	// A natural end still confirms progress even without a notify tick.
	tr.finish(nil)
	op = diagSpeechTestOp(t, a, id)
	if op.Code != diagSpeechCodeClipOK || op.Status != "ok" {
		t.Fatalf("natural clip end = %+v", op)
	}
}

func TestDiagSpeechStopAndLateCallbacksDoNotCrossOperations(t *testing.T) {
	a := diagHookTestApp(t)
	first := a.diagStart("play", diagSpeechSourceWord)
	tr1 := newDiagSpeechTrace(a, first)
	tr1.delay = 30 * time.Millisecond
	tr1.requestPlay()
	tr1.stop()

	second := a.diagStart("play", diagSpeechSourcePhrase)
	tr2 := newDiagSpeechTrace(a, second)
	tr2.noteCache()
	tr2.requestPlay()
	tr2.progress()
	tr2.finish(nil)

	// Late callbacks for the stopped operation must not touch either record.
	tr1.progress()
	tr1.requestPlay()
	tr1.finish(errors.New("late secret error"))
	time.Sleep(60 * time.Millisecond)

	op1 := diagSpeechTestOp(t, a, first)
	if op1.Code != diagSpeechCodeStopped || op1.Status != "cancelled" {
		t.Fatalf("stopped operation changed: %+v", op1)
	}
	op2 := diagSpeechTestOp(t, a, second)
	if op2.Code != diagSpeechCodeCacheOK || op2.Status != "ok" || op2.Source != diagSpeechSourcePhrase {
		t.Fatalf("second operation = %+v", op2)
	}

	// stopWordAudio closes the attached trace before the worker returns.
	idle := a.diagStart("play", diagSpeechSourceSentence)
	tr3 := newDiagSpeechTrace(a, idle)
	canceled := false
	audioItem := &wordAudio{id: "secret-id", page: a.page, cancel: func() { canceled = true }, trace: tr3}
	a.lookup.audio = audioItem
	tr3.requestPlay()
	a.stopWordAudio()
	if !canceled || a.lookup.audio != nil {
		t.Fatalf("stopWordAudio did not cancel and clear audio: canceled=%v audio=%v", canceled, a.lookup.audio)
	}
	tr3.progress()
	tr3.finish(nil)
	op3 := diagSpeechTestOp(t, a, idle)
	if op3.Code != diagSpeechCodeStopped || op3.Status != "cancelled" {
		t.Fatalf("stopped word audio changed: %+v", op3)
	}
}

func TestDiagSpeechSourcesWiredFromClicks(t *testing.T) {
	const secret = "SecretWordPhraseSentence"
	a := diagHookTestApp(t)
	a.speak = func(context.Context, string) error { return nil }

	trigger := []struct {
		name   string
		source string
		call   func()
	}{
		{"word", diagSpeechSourceWord, func() { a.speakWord("w1", secret) }},
		{"word over", diagSpeechSourceWord, func() { a.speakWordOver("w2", secret) }},
		{"phrase", diagSpeechSourcePhrase, func() { a.speakPhrase("p1", secret) }},
		{"sentence local fallback", diagSpeechSourceSentence, func() {
			a.playSavedSentenceOver(wordbook.Word{ID: "s1", Sentence: secret}, -1)
		}},
	}
	for _, tc := range trigger {
		t.Run(tc.name, func(t *testing.T) {
			before := len(a.diagHistory())
			tc.call()
			history := a.diagHistory()
			if len(history) != before+1 {
				t.Fatalf("recorded %d operations, want 1 more", len(history)-before)
			}
			op := history[0]
			ev, _ := diagEvidenceFor(diagSpeechCodeLocalReturn)
			if op.Kind != "play" || op.Source != tc.source || op.Status != "ok" || op.Code != diagSpeechCodeLocalReturn || op.Stage != ev.Stage {
				t.Fatalf("operation = %+v", op)
			}
			stages := diagSpeechTrailStages(op)
			for _, no := range []string{"已请求播放", "已开始播放"} {
				if diagSpeechHasStage(stages, no) {
					t.Fatalf("local fallback trail %v claimed %q", stages, no)
				}
			}
			raw, err := json.Marshal(op)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), secret) {
				t.Fatalf("operation leaked spoken text: %s", raw)
			}
		})
	}
}

func TestDiagSpeechWordSynthTracksSynthesisAndCache(t *testing.T) {
	a := studyApp(t)
	a.shortSpeech = &shortSpeech{}
	t.Cleanup(func() { a.shortSpeech.close() })
	var ids []int
	a.narration.offline = simpleOfflineHooks(t, make([]int16, 1200), nil, &ids)
	a.prefs.NarrationVoice = narrationVoiceHeart
	const word = "secretwordtoken"

	first := a.diagStart("play", diagSpeechSourceWord)
	tr1 := newDiagSpeechTrace(a, first)
	ctx1 := diagSpeechWithTrace(t.Context(), tr1)
	sound, err := a.wordSynth(false)(ctx1, word)
	if err != nil || sound == nil {
		t.Fatalf("first synthesis: sound=%v err=%v", sound, err)
	}
	tr1.finish(nil)
	op1 := diagSpeechTestOp(t, a, first)
	ev1, _ := diagEvidenceFor(diagSpeechCodeSynthOK)
	if op1.Code != diagSpeechCodeSynthOK || op1.Stage != ev1.Stage {
		t.Fatalf("synthesis operation = %+v", op1)
	}
	stages1 := diagSpeechTrailStages(op1)
	if !diagSpeechHasStage(stages1, "合成中") || !diagSpeechHasStage(stages1, "已合成") || diagSpeechHasStage(stages1, "已读取") {
		t.Fatalf("synthesis trail = %v", stages1)
	}

	second := a.diagStart("play", diagSpeechSourceWord)
	tr2 := newDiagSpeechTrace(a, second)
	ctx2 := diagSpeechWithTrace(t.Context(), tr2)
	sound, err = a.wordSynth(false)(ctx2, word)
	if err != nil || sound == nil {
		t.Fatalf("cache read: sound=%v err=%v", sound, err)
	}
	tr2.finish(nil)
	op2 := diagSpeechTestOp(t, a, second)
	ev2, _ := diagEvidenceFor(diagSpeechCodeCacheOK)
	if op2.Code != diagSpeechCodeCacheOK || op2.Stage != ev2.Stage {
		t.Fatalf("cache operation = %+v", op2)
	}
	stages2 := diagSpeechTrailStages(op2)
	if !diagSpeechHasStage(stages2, "已读取") || diagSpeechHasStage(stages2, "合成中") {
		t.Fatalf("cache trail = %v", stages2)
	}
	if len(ids) != 1 {
		t.Fatalf("synthesis ran %d times, want once", len(ids))
	}
	for _, op := range []diagOp{op1, op2} {
		raw, err := json.Marshal(op)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), word) {
			t.Fatalf("operation leaked word text: %s", raw)
		}
	}
}

func TestDiagSpeechPlaybackProgressBinding(t *testing.T) {
	a := diagHookTestApp(t)
	id := a.diagStart("play", diagSpeechSourceWord)
	tr := newDiagSpeechTrace(a, id)
	tr.noteSynthDone()
	ctx, cancel := context.WithCancel(diagSpeechWithTrace(t.Context(), tr))
	defer cancel()
	sound := audio.NewSound(24000, 1, make([]float32, 24000))
	errs := make(chan error, 1)
	go func() {
		errs <- playback.PlaySound(diagSpeechWithProgress(ctx), sound, diagSpeechPlayStarted(ctx, nil))
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		op := diagSpeechTestOp(t, a, id)
		if op.Stage == diagHookStagePlaying {
			if op.Code != "" || op.Status != "ok" {
				t.Fatalf("progress operation = %+v", op)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("position progress never notified: %+v", op)
		}
		time.Sleep(5 * time.Millisecond)
	}
	tr.stop()
	cancel()
	select {
	case <-errs:
	case <-time.After(2 * time.Second):
		t.Fatal("PlaySound did not stop after cancel")
	}
	op := diagSpeechTestOp(t, a, id)
	if op.Code != diagSpeechCodeStopped || op.Status != "cancelled" {
		t.Fatalf("stopped operation = %+v", op)
	}
}
