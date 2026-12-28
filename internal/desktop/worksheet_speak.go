package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"earloop/internal/assistant"
	"earloop/internal/providers"
	"earloop/internal/wordbook"
)

// voiceLimit is how long one spoken reply may be before it is ended for the
// learner.
const voiceLimit = 60 * time.Second

// voiceStage says where the spoken reply to a question is.
type voiceStage int

const (
	voiceIdle        voiceStage = iota
	voiceStarting               // the microphone is being opened
	voiceRecording              // the learner speaks
	voiceRecognizing            // the recording is being turned into text
)

// voiceAnswer is a reply to a question of the practice tab being spoken: it is
// recorded, recognised and the words are put in the answer field, where they
// can be corrected like typed ones. Only one question is answered at a time.
type voiceAnswer struct {
	stage    voiceStage
	question int
	episode  string
	rec      recorder
	file     string
	started  time.Time
	// cancel stops opening the microphone or recognising the recording.
	cancel context.CancelFunc
}

// speakingVoice reports whether the question is the one being spoken to, and
// in which stage.
func (a *app) speakingVoice(question int) voiceStage {
	if v := a.worksheet.voice; v.stage != voiceIdle && v.question == question {
		return v.stage
	}
	return voiceIdle
}

// voiceBusy reports whether some question is being spoken to.
func (a *app) voiceBusy() bool { return a.worksheet.voice.stage != voiceIdle }

// cancelVoiceAnswer drops a recording that is under way, such as when another
// episode is opened.
func (a *app) cancelVoiceAnswer() {
	v := &a.worksheet.voice
	if v.rec != nil {
		v.rec.Abort()
	}
	if v.cancel != nil {
		v.cancel()
	}
	if v.file != "" {
		os.Remove(v.file)
	}
	*v = voiceAnswer{}
}

// startVoiceAnswer opens the microphone for a question. What plays is paused
// first: the microphone would hear it.
func (a *app) startVoiceAnswer(question int) {
	w := &a.worksheet
	if a.voiceBusy() || w.sheet == nil {
		return
	}
	if a.player != nil {
		a.player.Pause()
	}
	a.stopAfterCaption = false
	a.stopWordAudio()
	ctx, cancel := context.WithCancel(context.Background())
	w.voice = voiceAnswer{stage: voiceStarting, question: question, episode: w.episode, cancel: cancel}
	open := a.openRecorder
	if open == nil {
		open = startRecording
	}
	var rec recorder
	var path string
	var err error
	var release func() bool
	a.background(func() {
		file, openErr := os.CreateTemp("", "earloop-answer-*.wav")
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
		v := &a.worksheet.voice
		if err != nil {
			*v = voiceAnswer{}
			a.voiceFailed(fmt.Errorf("无法录音：%w", err))
			return
		}
		v.cancel = nil
		v.rec, v.file, v.started, v.stage = rec, path, time.Now(), voiceRecording
	})
}

// voiceFailed tells the learner why speaking did not work.
func (a *app) voiceFailed(err error) {
	if errors.Is(err, errMicrophone) {
		recordError(a.dataDir, err.Error())
	}
	a.reportError(err.Error())
}

// finishVoiceAnswer ends the recording and has it turned into words, which
// are added to the reply of the question.
func (a *app) finishVoiceAnswer() {
	v := &a.worksheet.voice
	if v.stage != voiceRecording {
		return
	}
	rec, path, question, episode := v.rec, v.file, v.question, v.episode
	v.rec, v.stage = nil, voiceRecognizing
	ctx, cancel := context.WithCancel(withPrefs(context.Background(), a.prefs))
	v.cancel = cancel
	recognize := a.recordingRecognition
	if recognize == nil {
		recognize = a.recognizeRecording
	}
	var heard string
	var err error
	a.background(func() {
		defer cancel()
		defer os.Remove(path)
		if err = rec.Stop(); err != nil {
			return
		}
		words, e := recognize(ctx, path)
		heard, err = heardText(words), e
	}, func() {
		w := &a.worksheet
		if w.episode != episode || w.voice.file != path || w.voice.stage != voiceRecognizing {
			return
		}
		w.voice = voiceAnswer{}
		switch {
		case errors.Is(err, context.Canceled):
		case err != nil:
			a.voiceFailed(err)
		case strings.TrimSpace(heard) == "":
			a.reportError("没有识别到语音，请靠近麦克风再说一次。")
		default:
			a.appendAnswer(question, heard)
		}
	})
}

// appendAnswer adds spoken words to the reply of a question.
func (a *app) appendAnswer(question int, words string) {
	w := &a.worksheet
	if w.sheet == nil || w.sheet.Speak == nil || question >= len(w.say) {
		return
	}
	text := strings.TrimSpace(w.say[question])
	if text != "" {
		text += " "
	}
	w.say[question] = text + strings.TrimSpace(words)
	a.keepAnswer(question)
}

// keepAnswer stores the reply to a question as it stands now. A reply that
// changed has no assessment any more.
func (a *app) keepAnswer(question int) {
	w := &a.worksheet
	w.progress.Answer(question, w.say[question])
	delete(w.assessErr, question)
	a.saveWorksheetProgress()
}

// voiceTick watches a recording: it ends it when it runs out, and ends it
// when the microphone fails. It asks to be called again while there is
// something to watch.
func (a *app) voiceTick(schedule func(time.Duration)) {
	v := &a.worksheet.voice
	switch v.stage {
	case voiceStarting, voiceRecognizing:
		schedule(250 * time.Millisecond)
	case voiceRecording:
		if err := v.rec.failure(); err != nil {
			v.rec.Abort()
			os.Remove(v.file)
			*v = voiceAnswer{}
			a.voiceFailed(err)
			return
		}
		if time.Since(v.started) > voiceLimit {
			a.finishVoiceAnswer()
		}
		schedule(250 * time.Millisecond)
	}
}

// assessAvailable reports whether a model is set up to assess replies.
func (a *app) assessAvailable() bool {
	_, _, err := a.prov.settings.Resolve(providers.TaskFeedback)
	return err == nil
}

// assessAnswer has the model assess the reply to a question. The result is
// kept with the reply; a reply edited in the meantime drops it.
func (a *app) assessAnswer(question int) {
	w := &a.worksheet
	if w.sheet == nil || w.sheet.Speak == nil || w.assessing[question] {
		return
	}
	answer := strings.TrimSpace(w.say[question])
	provider, model, err := a.prov.settings.Resolve(providers.TaskFeedback)
	if answer == "" || err != nil {
		return
	}
	if w.assessing == nil {
		w.assessing = map[int]bool{}
	}
	if w.assessErr == nil {
		w.assessErr = map[int]string{}
	}
	w.assessing[question] = true
	delete(w.assessErr, question)
	episode := w.episode
	request := assistant.Request{Kind: "answer_feedback", Question: w.sheet.Speak.Questions[question], Answer: answer, Hints: w.sheet.Speak.Vocabulary}
	var result assistant.Result
	a.background(func() {
		result, err = a.generateTextWithDiag(diagAISourceFeedback, provider, model, request, assistant.TidyFeedback)
	}, func() {
		w := &a.worksheet
		if w.episode != episode {
			return
		}
		delete(w.assessing, question)
		if strings.TrimSpace(w.say[question]) != answer {
			return
		}
		switch {
		case err != nil:
			w.assessErr[question] = "点评失败：" + err.Error()
		case result.Text == "":
			w.assessErr[question] = "模型的回复格式不对，请再试一次。"
		default:
			w.progress.Assess(question, result.Text)
			a.saveWorksheetProgress()
		}
		if u := result.Usage; u.Prompt+u.Completion > 0 {
			a.recordUsage(provider, model, providers.TaskFeedback, u.Prompt, u.Completion)
		}
	})
}

// feedbackOf is the stored assessment of a question, when there is a valid one.
func (a *app) feedbackOf(question int) (assistant.Feedback, bool) {
	text := a.worksheet.progress.Feedback[question]
	if text == "" {
		return assistant.Feedback{}, false
	}
	f, err := assistant.ParseFeedback(text)
	return f, err == nil
}

// saveSuggestedWord puts a word the worksheet suggests in the word book, with
// what the dictionary says of it when it knows the word.
func (a *app) saveSuggestedWord(word string) {
	id := strings.ToLower(strings.TrimSpace(word))
	w := wordbook.Word{ID: id, Word: id}
	if d := a.dictionary(); d != nil {
		if entry, ok := d.Lookup(id); ok {
			w.IPA, w.Meaning, w.Tag = entry.IPA, entry.Meaning, entry.Label()
		}
	}
	if item := a.item(); item != nil {
		w.EpisodeID, w.EpisodeTitle = item.Episode.ID, item.Episode.Title
	}
	a.words().Save(w, time.Now())
	a.saveWords()
}
