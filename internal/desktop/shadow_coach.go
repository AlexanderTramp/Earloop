package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"earloop/internal/assistant"
	"earloop/internal/pronounce"
	"earloop/internal/providers"
	"earloop/internal/study"
	"earloop/internal/subprocess"
	"earloop/internal/tools"
	"github.com/egoist/mygo/ui"
)

// maxCoachAudioBytes caps the raw WAV size sent inline via input_audio (about
// 2 minutes of 16 kHz mono PCM16). Longer continuous passages fall back to the
// text + local phoneme GOP summary.
const maxCoachAudioBytes = 4 << 20

// pronounceRunner keeps one reusable ONNX phoneme engine so scoring each
// sentence does not reload the 123 MB model from disk.
type pronounceRunner struct {
	mu     sync.Mutex
	ort    string
	model  string
	engine *pronounce.Engine
	closed bool
}

func (r *pronounceRunner) score(ctx context.Context, ortPath, modelPath, wavPath, text string) (pronounce.Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return pronounce.Result{}, context.Canceled
	}
	if r.engine == nil || r.ort != ortPath || r.model != modelPath {
		if r.engine != nil {
			r.engine.Close()
			r.engine = nil
		}
		eng, err := pronounce.NewEngine(ortPath, modelPath)
		if err != nil {
			return pronounce.Result{}, err
		}
		r.engine, r.ort, r.model = eng, ortPath, modelPath
	}
	return r.engine.ScoreWAV(ctx, wavPath, text)
}

func (r *pronounceRunner) close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.engine != nil {
		r.engine.Close()
		r.engine = nil
	}
}

// audioCapCache remembers provider/model pairs that returned a 4xx rejecting
// OpenAI-compatible input_audio content blocks so subsequent recordings go
// straight to text-only coaching without a wasted round trip.
type audioCapCache struct {
	mu          sync.Mutex
	unsupported map[string]bool
}

func (c *audioCapCache) isUnsupported(ref string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.unsupported[ref]
}

func (c *audioCapCache) markUnsupported(ref string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.unsupported == nil {
		c.unsupported = map[string]bool{}
	}
	c.unsupported[ref] = true
}

func (a *app) ensurePronounceRunner() *pronounceRunner {
	if a.pronounceEngine == nil {
		a.pronounceEngine = &pronounceRunner{}
	}
	return a.pronounceEngine
}

func (a *app) ensureAudioCapCache() *audioCapCache {
	if a.shadowAudioNo == nil {
		a.shadowAudioNo = &audioCapCache{}
	}
	return a.shadowAudioNo
}

// localPronouncePaths returns the installed ONNX Runtime and phoneme model
// paths when both are already present on disk. It never triggers a download.
func (a *app) localPronouncePaths() (ortPath, modelPath string, ok bool) {
	modelPath, ok = a.toolbox().Find(tools.PronunciationModel)
	if !ok {
		return "", "", false
	}
	sherpaPath, hasSherpa := bundledSherpaPath()
	if !hasSherpa {
		sherpaPath, hasSherpa = a.toolbox().Find(tools.SherpaRuntime)
	}
	if !hasSherpa {
		return "", "", false
	}
	ortPath, ok = pronounce.ORTLibraryPath(sherpaPath)
	return ortPath, modelPath, ok
}

// scorePronunciationLocal runs offline ONNX phoneme GOP scoring when the local
// model is installed (or a test hook is supplied). Failures stay silent so
// recording never fails because of optional phoneme scoring.
func (a *app) scorePronunciationLocal(ctx context.Context, wavPath, text string) (pronounce.Result, bool) {
	if a.shadowPronounceHook != nil {
		res, err := a.shadowPronounceHook(ctx, wavPath, text)
		return res, err == nil && len(res.Words) > 0
	}
	ortPath, modelPath, ok := a.localPronouncePaths()
	if !ok {
		return pronounce.Result{}, false
	}
	res, err := a.ensurePronounceRunner().score(ctx, ortPath, modelPath, wavPath, text)
	if err != nil {
		if !errors.Is(err, context.Canceled) {
			recordError(a.dataDir, "本机音素评分失败："+err.Error())
		}
		return pronounce.Result{}, false
	}
	return res, len(res.Words) > 0
}

// compareWithOriginalLocal extracts the original sentence audio slice with
// ffmpeg (when installed) and compares intonation contour, word stress and
// connected-speech linking against the learner's recording using ToneMirror's
// MPM + DTW pipeline.
func (a *app) compareWithOriginalLocal(ctx context.Context, mediaPath string, start, end float64, userWAV, text string, userTimed []study.TimedWord) *study.SpeechCompare {
	if a.shadowCompareHook != nil {
		return a.shadowCompareHook(ctx, mediaPath, start, end, userWAV, text, userTimed)
	}
	if mediaPath == "" || end <= start || end-start > 45 || userWAV == "" {
		return nil
	}
	if _, err := os.Stat(mediaPath); err != nil {
		return nil
	}
	ffmpeg, ok := a.toolbox().Find(tools.FFmpeg)
	if !ok {
		return nil
	}
	tmp, err := os.CreateTemp("", "earloop-orig-*.wav")
	if err != nil {
		return nil
	}
	origWAV := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(origWAV)

	args := []string{
		"-y", "-loglevel", "error",
		"-ss", fmt.Sprintf("%.3f", start),
		"-t", fmt.Sprintf("%.3f", end-start),
		"-i", mediaPath,
		"-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le",
		origWAV,
	}
	if err := subprocess.CommandContext(ctx, ffmpeg, args...).Run(); err != nil {
		return nil
	}
	origSamples, err := pronounce.ReadWAV16k(origWAV)
	if err != nil || len(origSamples) < 1600 {
		return nil
	}
	userSamples, err := pronounce.ReadWAV16k(userWAV)
	if err != nil || len(userSamples) < 1600 {
		return nil
	}
	var origTimed []study.TimedWord
	if res, ok := a.scorePronunciationLocal(ctx, origWAV, text); ok {
		origTimed = res.Timed
	}
	return pronounce.CompareProsody(origSamples, userSamples, text, origTimed, userTimed)
}

// resolveShadowCoachProvider picks the configured online model for shadow
// coaching: explicit TaskShadow first, else explicit TaskFeedback, else Default.
func (a *app) resolveShadowCoachProvider() (providers.Provider, string, error) {
	if a.prov.settings.Tasks[providers.TaskShadow] != "" {
		return a.prov.settings.Resolve(providers.TaskShadow)
	}
	if a.prov.settings.Tasks[providers.TaskFeedback] != "" {
		return a.prov.settings.Resolve(providers.TaskFeedback)
	}
	return a.prov.settings.Resolve(providers.TaskShadow)
}

func buildShadowInput(expected, heard string, sp study.Speech) assistant.ShadowInput {
	in := assistant.ShadowInput{
		Expected:     expected,
		Heard:        heard,
		Accuracy:     sp.Accuracy,
		Fluency:      sp.Fluency,
		Completeness: sp.Completeness,
		ExtraWords:   sp.Extra,
		Timing:       sp.Timing,
		GOPUsed:      sp.GOPUsed,
		Compare:      sp.Compare,
	}
	for _, m := range sp.Marks {
		switch m.State {
		case study.WordWrong:
			in.WrongWords = append(in.WrongWords, m.Text)
		case study.WordMissing:
			in.MissingWords = append(in.MissingWords, m.Text)
		}
	}
	// Convert raw ARPAbet codes into readable IPA before sending to the AI so
	// internal symbols like AY / AH / ZH never leak into learner-facing advice,
	// and focus on the weakest few words instead of overwhelming the learner.
	var weak []study.WordPronounce
	for _, wp := range sp.Phonemes {
		if wp.Score >= 72 {
			continue
		}
		clean := study.WordPronounce{Word: wp.Word, Score: wp.Score}
		for _, ph := range wp.Phones {
			if ph.Score >= 65 {
				continue
			}
			cph := study.PhoneScore{
				Phone: "/" + pronounce.PhoneIPA(ph.Phone) + "/",
				Score: ph.Score,
			}
			if ph.HeardAs != "" {
				cph.HeardAs = "/" + pronounce.PhoneIPA(ph.HeardAs) + "/"
			}
			clean.Phones = append(clean.Phones, cph)
		}
		if len(clean.Phones) > 0 {
			weak = append(weak, clean)
		}
	}
	// Sort weakest words first and cap to at most 3 (or 2 when all words matched).
	for i := 0; i < len(weak); i++ {
		for j := i + 1; j < len(weak); j++ {
			if weak[j].Score < weak[i].Score {
				weak[i], weak[j] = weak[j], weak[i]
			}
		}
	}
	limit := 3
	if len(in.WrongWords) == 0 && len(in.MissingWords) == 0 {
		limit = 2
	}
	if len(weak) > limit {
		weak = weak[:limit]
	}
	in.Phonemes = weak
	return in
}

func isAudioInputRejected(err error) bool {
	var se *assistant.StreamError
	if !errors.As(err, &se) || se.Kind != "http" {
		return false
	}
	// 400 / 404 / 415 / 422 typically indicate unsupported content part or
	// modality; 401 / 403 / 429 are auth or quota errors, not capability gaps.
	return se.Status >= 400 && se.Status < 500 && se.Status != 401 && se.Status != 403 && se.Status != 429
}

// requestShadowCoach runs AI pronunciation coaching for the current completed
// shadowing recording. It cancels any previous in-flight coach request and
// drops late replies if the recording or sentence changed.
func (a *app) requestShadowCoach(manual bool) {
	sh := &a.shadow
	if sh.stage != shadowDone || sh.speech == nil || strings.TrimSpace(sh.expected) == "" {
		return
	}
	if sh.coachCancel != nil {
		sh.coachCancel()
		sh.coachCancel = nil
	}

	hook := a.shadowCoachHook
	provider, model, provErr := a.resolveShadowCoachProvider()
	var offlineBundled bool
	bundled, offlineModel, hasOffline := a.offlineAssistantEngine()
	if hook == nil && provErr != nil {
		if hasOffline {
			offlineBundled = true
		} else {
			sh.coachLoading = false
			sh.coach = nil
			sh.coachErr = ""
			sh.coachNoAI = true
			return
		}
	}

	sh.coachGen++
	gen := sh.coachGen
	file := sh.file
	segID := sh.segmentID
	sh.coachLoading = true
	sh.coachErr = ""
	sh.coachNoAI = false
	if manual {
		sh.coach = nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	sh.coachCancel = cancel

	input := buildShadowInput(sh.expected, sh.heard, *sh.speech)
	capCache := a.ensureAudioCapCache()
	ref := providers.Ref(provider.ID, model)

	var (
		coach      assistant.ShadowCoach
		audioHeard bool
		usage      assistant.Usage
		err        error
	)

	a.background(func() {
		defer cancel()

		var wavBytes []byte
		wantAudio := (hook != nil || (!offlineBundled && !capCache.isUnsupported(ref))) && file != ""
		if wantAudio {
			if info, statErr := os.Stat(file); statErr == nil && info.Size() > 44 && info.Size() <= maxCoachAudioBytes {
				if data, readErr := os.ReadFile(file); readErr == nil {
					wavBytes = data
				}
			}
		}

		req := assistant.Request{
			Kind:     "shadow_coach",
			Shadow:   &input,
			AudioWAV: wavBytes,
		}

		var res assistant.Result
		switch {
		case hook != nil:
			res, err = hook(ctx, req)
			if err != nil && len(req.AudioWAV) > 0 && isAudioInputRejected(err) {
				req.AudioWAV = nil
				res, err = hook(ctx, req)
			}
			audioHeard = err == nil && len(req.AudioWAV) > 0
		case offlineBundled:
			req.AudioWAV = nil
			res, err = a.offlineAI.generate(ctx, bundled, offlineModel, req)
		default:
			client := assistant.Client{
				Config: assistant.Config{BaseURL: provider.BaseURL, Model: model},
				Key:    a.providerKey(provider.ID),
			}
			opID := a.diagHookStart("other", diagAISourceFeedback)
			a.diagHookStep(opID, "请求中", "running", "", diagHookDepAI, "")
			res, err = client.Generate(ctx, req, nil)
			if err != nil && len(req.AudioWAV) > 0 && isAudioInputRejected(err) && ctx.Err() == nil {
				capCache.markUnsupported(ref)
				req.AudioWAV = nil
				res, err = client.Generate(ctx, req, nil)
			}
			a.diagAIFinish(opID, err)
			if err != nil && !errors.Is(err, context.Canceled) {
				recordError(a.dataDir, "跟读点评失败："+formatAIErrorForLog(err))
			}
			audioHeard = err == nil && len(req.AudioWAV) > 0
		}
		usage = res.Usage
		if err != nil {
			return
		}
		coach, err = assistant.ParseShadowCoach(res.Text)
		if err == nil {
			coach.AudioHeard = audioHeard
		}
	}, func() {
		if a.shadow.coachGen != gen || a.shadow.segmentID != segID || a.shadow.file != file || a.shadow.stage != shadowDone {
			return
		}
		a.shadow.coachLoading = false
		a.shadow.coachCancel = nil
		if !offlineBundled && hook == nil && usage.Prompt+usage.Completion > 0 {
			a.recordUsage(provider, model, providers.TaskShadow, usage.Prompt, usage.Completion)
		}
		if errors.Is(err, context.Canceled) {
			return
		}
		if err != nil {
			a.shadow.coachErr = "发音建议生成失败，请重试"
			return
		}
		c := coach
		a.shadow.coach = &c
		// Only apply AI score calibration when the model actually heard the audio.
		if c.AudioHeard && c.Scores != nil && a.shadow.speech != nil {
			if c.Scores.Accuracy != nil {
				a.shadow.speech.Accuracy = *c.Scores.Accuracy
			}
			if c.Scores.Fluency != nil {
				a.shadow.speech.Fluency = *c.Scores.Fluency
			}
			if c.Scores.Completeness != nil {
				a.shadow.speech.Completeness = *c.Scores.Completeness
			}
		}
	})
}

// pronunciationModelRow shows the offline ONNX phoneme model's status and
// download action in 设置 → AI 与模型 → 本机模型.
func (a *app) pronunciationModelRow(c *ui.Context) {
	var step learningComponent
	found := false
	for _, candidate := range a.components.steps {
		if candidate.name == tools.PronunciationModel {
			step, found = candidate, true
			break
		}
	}
	if !found {
		_, ready := a.toolbox().Find(tools.PronunciationModel)
		step = learningComponent{name: tools.PronunciationModel, label: "口语发音模型", ready: ready}
	}
	status := "已就绪"
	switch {
	case step.ready:
		status = "已就绪"
	case step.err != nil:
		status = "准备失败"
	case a.components.busy && step.queued && step.status != "":
		status = step.status
	case a.components.busy && step.queued:
		status = "等待下载"
	default:
		if asset, ok := a.toolbox().Assets[tools.PronunciationModel]; ok {
			status = "未安装，约 " + fmt.Sprintf("%d MB", (asset.Size+(1<<20)-1)>>20)
		} else {
			status = "当前系统暂不支持自动安装"
		}
	}
	settingRow(c, "口语发音模型", status, func() {
		switch {
		case step.ready:
			return
		case a.components.busy && step.queued:
			ui.Column(c).Width(160).Gap(space1).Children(func() {
				if step.status != "" && step.fraction > 0 {
					progressBar(c, step.fraction)
				} else if step.status != "" {
					ui.Spinner(c)
				}
			})
		case step.err != nil:
			if !a.components.busy {
				button(c, "retry-pronunciation-model", "重试", "refresh", secondaryButton).
					Height(heightLarge).Label("重试口语发音模型").OnClick(func() { a.retryComponent(tools.PronunciationModel) })
			}
		default:
			if !a.components.busy {
				if _, ok := a.toolbox().Assets[tools.PronunciationModel]; ok {
					button(c, "download-pronunciation-model", "立即下载", "download", secondaryButton).
						Height(heightLarge).Label("下载口语发音模型").OnClick(func() { a.preparePronunciationComponents() })
				}
			}
		}
	})
}
