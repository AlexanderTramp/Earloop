package desktop

import (
	"context"
	"errors"
	"strings"
	"time"

	"earloop/internal/document"
	"earloop/internal/kokoro"
	"earloop/internal/speech"
	"earloop/internal/study"
	"earloop/internal/tools"
)

// narrationEngine is the local Kokoro engine the offline worker talks to. The
// adapter keeps a test double possible without exposing the native binding.
type narrationEngine struct {
	synthesize func(context.Context, string, int) ([]int16, error)
	close      func()
}

// narrationOfflineHooks replace the real components in tests. A nil field uses
// the app's normal installation, bundled runtime and Kokoro engine.
type narrationOfflineHooks struct {
	ensureTool     func(context.Context, string, tools.Progress) (string, error)
	bundledSherpa  func() (string, bool)
	openEngine     func(string, string, int) (*narrationEngine, error)
	narrateOffline func(context.Context, string, string, document.Document, string, func(context.Context, string) ([]int16, error), func(int, int)) (study.Episode, error)
}

func openKokoroEngine(libraryPath, modelPath string, sid int) (*narrationEngine, error) {
	engine, err := kokoro.NewForSpeaker(libraryPath, modelPath, sid)
	if err != nil {
		return nil, err
	}
	return &narrationEngine{
		synthesize: engine.Synthesize,
		close:      func() { engine.Close() },
	}, nil
}

// narrationStatusForProgress is the short task state for a tool-install
// progress label.
func narrationStatusForProgress(stage string) string {
	if strings.Contains(stage, "下载") {
		return "下载中"
	}
	return "准备中"
}

// openNarrationEngine resolves the same model, runtime and lexicon for
// interactive speech and document generation.
func (a *app) openNarrationEngine(ctx context.Context, hooks narrationOfflineHooks, sid int, status func(string)) (*narrationEngine, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	status("准备中")
	ensure := hooks.ensureTool
	if ensure == nil {
		ensure = a.ensureToolProgress
	}
	var lastProgress time.Time
	var lastStage string
	installProgress := func(stage string, done, total int64) {
		if stage == lastStage && (done < 0 || time.Since(lastProgress) < 120*time.Millisecond) && done != total {
			return
		}
		lastStage, lastProgress = stage, time.Now()
		status(narrationStatusForProgress(stage))
	}
	modelPath, err := ensure(ctx, tools.KokoroModel, installProgress)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	a.post(a.markNarrationModelReady)
	bundled := hooks.bundledSherpa
	if bundled == nil {
		bundled = bundledSherpaPath
	}
	libraryPath, ok := bundled()
	if !ok || strings.TrimSpace(libraryPath) == "" {
		status("准备中")
		libraryPath, err = ensure(ctx, tools.SherpaRuntime, installProgress)
		if err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	open := hooks.openEngine
	if open == nil {
		open = openKokoroEngine
	}
	status("准备中")
	return open(libraryPath, modelPath, sid)
}

// workOfflineNarration prepares the local model and runtime, opens Kokoro and
// renders the document without sending any text online.
func (a *app) workOfflineNarration(ctx context.Context, hooks narrationOfflineHooks, id, dir string, doc document.Document, voice string, status func(string), progress func(int, int)) (study.Episode, error) {
	sid := narrationVoiceID(voice)
	engine, err := a.openNarrationEngine(ctx, hooks, sid, status)
	if err != nil {
		return study.Episode{}, err
	}
	if engine != nil && engine.close != nil {
		defer engine.close()
	}
	if err := ctx.Err(); err != nil {
		return study.Episode{}, err
	}
	status("合成中")
	synth := func(callCtx context.Context, text string) ([]int16, error) {
		if err := callCtx.Err(); err != nil {
			return nil, err
		}
		if engine == nil || engine.synthesize == nil {
			return nil, errors.New("离线朗读引擎不可用")
		}
		return engine.synthesize(callCtx, text, sid)
	}
	narrate := hooks.narrateOffline
	if narrate == nil {
		narrate = speech.NarrateOffline
	}
	return narrate(ctx, dir, id, doc, voice, synth, progress)
}

// markNarrationModelReady refreshes the settings list after a manual narration
// finds or installs the Kokoro model, including when startup was downloading
// it at the same time.
func (a *app) markNarrationModelReady() {
	found := false
	for i := range a.components.steps {
		if a.components.steps[i].name != tools.KokoroModel {
			continue
		}
		a.components.steps[i].ready = true
		a.components.steps[i].err = nil
		a.components.steps[i].status = ""
		a.components.steps[i].fraction = 0
		found = true
	}
	if !found && !a.components.busy {
		a.refreshComponents()
	}
}
