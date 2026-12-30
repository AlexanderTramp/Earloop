package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"earloop/internal/assistant"
	"earloop/internal/progress"
	"earloop/internal/pronounce"
	"earloop/internal/study"
)

// shadowStage says where the learner is in shadowing one sentence.
type shadowStage int

const (
	shadowIdle      shadowStage = iota
	shadowListening             // the original plays
	shadowStarting              // the microphone is being opened
	shadowRecording             // the learner speaks
	shadowScoring               // the recording is being recognised
	shadowDone                  // the result is shown
	shadowComparing             // the original plays, then the recording
)

// shadow owns one listen-and-repeat or continuous recording and its result.
type shadow struct {
	passage   *shadowPassage
	stage     shadowStage
	segmentID string
	rec       recorder
	file      string
	started   time.Time
	limit     time.Duration
	micError  error
	// speech is how the recording matched the sentence, and heard what the
	// recogniser understood of it.
	expected string
	speech   *study.Speech
	heard    string
	play     *exec.Cmd
	// cancel stops opening the microphone or recognising the recording.
	cancel context.CancelFunc
	// AI pronunciation coaching state for the completed recording.
	coachLoading bool
	coach        *assistant.ShadowCoach
	coachErr     string
	coachNoAI    bool
	coachGen     int
	coachCancel  context.CancelFunc
}

// recordingLimit is how long the learner may speak: the sentence once and a
// half, and a few seconds to start.
func recordingLimit(s study.Segment) time.Duration {
	d := time.Duration((s.End-s.Start)*1.5*float64(time.Second)) + 3*time.Second
	return max(d, 5*time.Second)
}

// resetShadow stops whatever shadowing is under way and forgets it.
func (a *app) resetShadow() {
	sh := &a.shadow
	if sh.runningPassage() && a.player == sh.passage.player {
		a.player.Pause()
	}
	if sh.rec != nil {
		sh.rec.Abort()
	}
	if sh.cancel != nil {
		sh.cancel()
	}
	if sh.coachCancel != nil {
		sh.coachCancel()
	}
	a.stopPlayback()
	if sh.file != "" {
		os.Remove(sh.file)
	}
	a.shadow = shadow{}
}

// stopPlayback ends the playing of the recording.
func (a *app) stopPlayback() {
	if cmd := a.shadow.play; cmd != nil && cmd.Process != nil {
		cmd.Process.Kill()
	}
	a.shadow.play = nil
}

// shadowOf is the shadowing state for the open sentence; moving to another
// sentence starts over.
func (a *app) shadowOf(s study.Segment) *shadow {
	if a.shadow.segmentID != s.ID {
		a.resetShadow()
		a.shadow.segmentID = s.ID
	}
	return &a.shadow
}

// startShadow plays the original sentence; when it ends, recording starts.
func (a *app) startShadow() {
	s := a.segment()
	sh := a.shadowOf(s)
	if sh.stage == shadowStarting || sh.stage == shadowRecording || sh.stage == shadowScoring {
		return
	}
	a.stopPlayback()
	if sh.coachCancel != nil {
		sh.coachCancel()
		sh.coachCancel = nil
	}
	sh.micError = nil
	a.celebration = time.Time{}
	sh.stage, sh.speech, sh.heard, sh.expected = shadowListening, nil, "", ""
	sh.coachLoading, sh.coach, sh.coachErr, sh.coachNoAI = false, nil, "", false
	a.seek(a.index(), true)
}

// compareShadow plays the original sentence, then the learner's recording.
func (a *app) compareShadow() {
	sh := a.shadowOf(a.segment())
	if sh.file == "" || sh.stage != shadowDone {
		return
	}
	a.stopPlayback()
	if p := sh.passage; p != nil {
		p.cursor = 0
		p.tail = time.Time{}
		a.seek(p.units[0].First, true)
		sh.segmentID = a.segment().ID
	} else {
		a.seek(a.index(), true)
	}
	sh.stage = shadowComparing
}

// stopComparing ends a comparison and keeps the result on screen.
func (a *app) stopComparing() {
	if a.shadow.stage != shadowComparing {
		return
	}
	a.stopPlayback()
	if a.player != nil {
		a.player.Pause()
	}
	a.shadow.stage = shadowDone
	if p := a.shadow.passage; p != nil && p.cursor != len(p.units)-1 {
		p.cursor = len(p.units) - 1
		a.seek(p.units[p.cursor].First, false)
		a.shadow.segmentID = a.segment().ID
	}
}

// shadowTick moves shadowing on: it notices the original ending and the
// recording running out. It schedules itself again while there is something to
// watch.
func (a *app) shadowTick(schedule func(time.Duration)) {
	sh := &a.shadow
	if sh.stage == shadowIdle {
		return
	}
	if item := a.item(); item == nil || a.segment().ID != sh.segmentID || item.Session.Mode != study.Shadow {
		a.resetShadow()
		return
	}
	if sh.passage != nil && !a.validPassage() {
		a.resetShadow()
		return
	}
	if sh.runningPassage() {
		a.tickPassage(schedule)
		return
	}
	switch sh.stage {
	case shadowListening, shadowComparing:
		if a.originalEnded() {
			if sh.stage == shadowListening {
				a.beginRecording()
			} else {
				a.playRecording()
			}
		}
		schedule(100 * time.Millisecond)
	case shadowRecording:
		if err := sh.rec.failure(); err != nil {
			sh.rec.Abort()
			a.recordingFailed(err)
			return
		}
		if time.Since(sh.started) > sh.limit {
			a.finishRecording()
			return
		}
		schedule(200 * time.Millisecond)
	}
}

func (a *app) recordingFailed(err error) {
	if a.shadow.passage != nil {
		if a.player == a.shadow.passage.player {
			a.player.Pause()
		}
		a.shadow.passage = nil
	}
	if a.shadow.file != "" {
		os.Remove(a.shadow.file)
		a.shadow.file = ""
	}
	a.shadow.rec, a.shadow.stage = nil, shadowIdle
	if shadowSupported && errors.Is(err, errMicrophone) {
		a.shadow.micError = err
		recordError(a.dataDir, err.Error())
	} else {
		a.reportError(err.Error())
	}
}

// originalEnded reports whether the sentence has played to its end, where
// practice modes pause.
func (a *app) originalEnded() bool {
	p, item := a.player, a.item()
	if p == nil || item == nil || !p.Ready() || p.Playing() || time.Now().Before(a.seekSettles) {
		return false
	}
	return p.Position().Seconds() >= a.segment().End-0.05
}

// beginRecording opens the microphone off the UI thread.
func (a *app) beginRecording() {
	sh := a.shadowOf(a.segment())
	sh.stage = shadowStarting
	sh.micError = nil
	if sh.file != "" {
		os.Remove(sh.file)
		sh.file = ""
	}
	limit := recordingLimit(a.segment())
	ctx, cancel := context.WithCancel(context.Background())
	sh.cancel = cancel
	open := a.openRecorder
	if open == nil {
		open = startRecording
	}
	var rec recorder
	var path string
	var err error
	var release func() bool
	a.background(func() {
		file, openErr := os.CreateTemp("", "earloop-shadow-*.wav")
		if openErr != nil {
			err = openErr
			return
		}
		path = file.Name()
		if err = file.Close(); err == nil {
			rec, err = open(ctx, path)
		}
		if err != nil {
			os.Remove(path)
			return
		}
		release = context.AfterFunc(ctx, func() {
			rec.Abort()
			os.Remove(path)
		})
	}, func() {
		if ctx.Err() != nil {
			return
		}
		if release != nil {
			release()
		}
		cancel()
		sh.cancel = nil
		if err != nil {
			a.recordingFailed(fmt.Errorf("无法录音：%w", err))
			return
		}
		sh.rec, sh.file, sh.started, sh.limit, sh.stage = rec, path, time.Now(), limit, shadowRecording
		if p := sh.passage; p != nil {
			if !a.validPassage() {
				a.resetShadow()
				return
			}
			sh.limit = 118 * time.Second
			a.playMedia()
		}
	})
}

// finishRecording ends the recording and has it recognised and graded against
// the sentence.
func (a *app) finishRecording() {
	sh := &a.shadow
	if sh.stage != shadowRecording {
		return
	}
	s := a.segment()
	if p := sh.passage; p != nil {
		a.player.Pause()
		p.units = p.units[:p.cursor+1]
		s.Start = p.units[0].Segment.Start
		s.End = s.Start + (s.End-s.Start)/p.rate
		var lines []string
		for _, u := range p.units {
			lines = append(lines, u.Segment.Text)
		}
		s.Text = strings.Join(lines, " ")
	}
	var mediaPath string
	if item := a.item(); item != nil {
		mediaPath = item.Episode.MediaPath
	}
	rec, id, path := sh.rec, sh.segmentID, sh.file
	sh.rec, sh.stage = nil, shadowScoring
	ctx, cancel := context.WithCancel(withPrefs(context.Background(), a.prefs))
	sh.cancel = cancel
	var heard []study.TimedWord
	var speech study.Speech
	var err error
	recognize := a.recordingRecognition
	if recognize == nil {
		recognize = a.recognizeRecording
	}
	a.background(func() {
		defer cancel()
		defer func() {
			if ctx.Err() != nil {
				os.Remove(path)
			}
		}()
		if err = rec.Stop(); err != nil {
			return
		}
		heard, err = recognize(ctx, path)
		if err != nil {
			return
		}
		speech = study.GradeSpeech(s.Text, heard, s.End-s.Start)
		userTimed := heard
		if gopRes, ok := a.scorePronunciationLocal(ctx, path, s.Text); ok {
			speech = pronounce.MergeWithSpeech(speech, gopRes)
			if len(gopRes.Timed) > 0 {
				userTimed = gopRes.Timed
			}
		}
		speech.Compare = a.compareWithOriginalLocal(ctx, mediaPath, s.Start, s.End, path, s.Text, userTimed)
	}, func() {
		if a.shadow.file != path || a.shadow.stage != shadowScoring {
			return
		}
		a.shadow.cancel = nil
		if errors.Is(err, context.Canceled) {
			return
		}
		if err != nil {
			a.recordingFailed(err)
			return
		}
		a.shadow.expected = s.Text
		a.shadow.heard, a.shadow.speech, a.shadow.stage = heardText(heard), &speech, shadowDone
		a.shadow.coachLoading, a.shadow.coach, a.shadow.coachErr, a.shadow.coachNoAI = false, nil, "", false
		if celebrated(speech) {
			a.celebration = time.Now()
		}
		if p := a.shadow.passage; p == nil || len(p.units) <= 1 {
			a.recordOutcomeShadow(id, speech.Accuracy >= progress.PassScore)
		}
		if p := a.shadow.passage; p != nil && len(p.units) > 1 {
			a.notePassage(p, speech)
		} else {
			a.noteSentence(study.Shadow, id, speech.Accuracy)
		}
		if a.prefs.ShadowCoachAI && (a.shadow.heard != "" || speech.Completeness > 0) {
			a.requestShadowCoach(false)
		}
	})
}

// recognizeRecording says what was spoken in a recording, in English, word by
// word with the time each was said at.
func (a *app) recognizeRecording(ctx context.Context, path string) ([]study.TimedWord, error) {
	engine, _, err := a.speechEngine(ctx, func(string) {}, "en")
	if err != nil {
		return nil, err
	}
	engine.Words = true
	srt, _, _, err := engine.Step(ctx, path, 0, 120, func(string, int) {})
	if err != nil {
		return nil, err
	}
	segments, err := study.ParseChunk(srt, "recording", 0)
	if err != nil {
		return nil, err
	}
	return recognizedWords(segments), nil
}

// recognizedWords drops the bracketed non-speech markers (such as
// [BLANK_AUDIO]) that a recogniser writes for a silent or noisy clip. They are
// not words the learner said: grading them would fail the sentence and the
// result would show the raw marker as what they said.
func recognizedWords(segments []study.Segment) []study.TimedWord {
	heard := make([]study.TimedWord, 0, len(segments))
	for _, s := range segments {
		if isRecognitionCue(s.Text) {
			continue
		}
		heard = append(heard, study.TimedWord{Text: s.Text, Start: s.Start, End: s.End})
	}
	return heard
}

func isRecognitionCue(text string) bool {
	t := strings.TrimSpace(text)
	if len(t) < 3 {
		return false
	}
	first, last := t[0], t[len(t)-1]
	return first == '[' && last == ']' || first == '(' && last == ')' ||
		strings.HasPrefix(t, "（") && strings.HasSuffix(t, "）")
}

// heardText is what was said, as a line.
func heardText(heard []study.TimedWord) string {
	words := make([]string, len(heard))
	for i, h := range heard {
		words[i] = h.Text
	}
	return strings.Join(words, " ")
}

// playRecording plays the learner's recording with the system player.
func (a *app) playRecording() {
	sh := &a.shadow
	a.stopPlayback()
	if sh.file == "" {
		return
	}
	play := a.recordingPlayback
	if play == nil {
		play = recordingPlaybackCommand
	}
	cmd := play(sh.file)
	if err := cmd.Start(); err != nil {
		a.reportError("无法播放录音：" + err.Error())
		sh.stage = shadowDone
		return
	}
	sh.play, sh.stage = cmd, shadowDone
	id := sh.segmentID
	finished := func(err error) {
		if a.shadow.segmentID == id && a.shadow.play == cmd {
			a.shadow.play = nil
			if err != nil {
				a.reportError("无法播放录音：" + err.Error())
			}
		}
	}
	if a.win == nil {
		finished(cmd.Wait())
		return
	}
	go func() {
		err := cmd.Wait()
		a.post(func() { finished(err) })
	}()
}
