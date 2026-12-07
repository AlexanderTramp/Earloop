package desktop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"earloop/internal/providers"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// fakeRecorder is a microphone that records nothing and never fails.
type fakeRecorder struct{ stopped, aborted bool }

func (f *fakeRecorder) failure() error { return nil }
func (f *fakeRecorder) Stop() error    { f.stopped = true; return nil }
func (f *fakeRecorder) Abort()         { f.aborted = true }

// speakApp is the worksheet app with a fake microphone and a recognition that
// hears "I bought a TV".
func speakApp(t *testing.T) (*app, *fakeRecorder) {
	t.Helper()
	a := worksheetApp(t)
	a.sidebarTab = tabWorksheet
	rec := &fakeRecorder{}
	a.openRecorder = func(context_ context.Context, path string) (recorder, error) { return rec, nil }
	a.recordingRecognition = func(context.Context, string) ([]study.TimedWord, error) {
		return []study.TimedWord{{Text: "I"}, {Text: "bought"}, {Text: "a"}, {Text: "TV."}}, nil
	}
	return a, rec
}

// modelApp points the app at a fake model that answers every request with
// reply and counts the requests.
func modelApp(t *testing.T, a *app, reply string) (asked *atomic.Int32, bodies *[]string) {
	t.Helper()
	asked, bodies = new(atomic.Int32), new([]string)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		body, _ := io.ReadAll(r.Body)
		*bodies = append(*bodies, string(body))
		chunk, _ := json.Marshal(map[string]any{"choices": []map[string]any{{"delta": map[string]string{"content": reply}, "finish_reason": "stop"}}})
		io.WriteString(w, "data: "+string(chunk)+"\n\ndata: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	a.secrets = memorySecrets{}
	a.prov.settings = providers.Settings{Providers: []providers.Provider{{ID: "p", Name: "P", BaseURL: srv.URL + "/v1", Models: []string{"m"}}}, Default: "p/m"}
	return asked, bodies
}

const goodFeedback = `{"score":4,"comment":"回答清楚，注意过去式。","fixes":[{"original":"buyed","better":"bought","reason":"buy 的过去式是 bought"}],"model":"I bought a new TV last week."}`

func TestWorksheetTypedAnswerIsKept(t *testing.T) {
	a := worksheetApp(t)
	a.sidebarTab = tabWorksheet
	tt := ui.NewTester(a.sentencePanel, 340, 3600)
	tt.Frame()
	for _, text := range []string{"口头回答", "例：", "加入生词本 shipping", "添加 AI 服务后"} {
		if !tt.HasText(text) {
			t.Fatalf("speaking task has no %q: %v", text, tt.Texts())
		}
	}
	if err := tt.Click("问题 a 的回答"); err != nil {
		t.Fatal(err)
	}
	tt.Type("I bought a TV.")
	tt.Frame()
	if got := a.worksheet.progress.Say[0]; got != "I bought a TV." {
		t.Fatalf("typed answer is kept as %q", got)
	}
	if !tt.HasText("练习  1/9") {
		t.Fatalf("an answer is not counted: %v", tt.Texts())
	}
	a.selectEpisode(0)
	if a.worksheet.say[0] != "I bought a TV." {
		t.Fatalf("answer is not back after reopening: %q", a.worksheet.say[0])
	}
	// Without a model the assessment cannot be asked for.
	tt.Frame()
	if info, ok := tt.Access("点评问题 a 的回答"); ok && !info.Disabled {
		t.Fatal("assess is offered without a model")
	}
}

func TestWorksheetSuggestedWordGoesToTheWordBook(t *testing.T) {
	a := worksheetApp(t)
	a.sidebarTab = tabWorksheet
	tt := ui.NewTester(a.sentencePanel, 340, 3600)
	tt.Frame()
	if err := tt.Click("加入生词本 shipping"); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.words().Words["shipping"]; !ok {
		t.Fatal("word was not saved")
	}
	tt.Frame()
	if !tt.HasText("生词本里已有 shipping") {
		t.Fatal("a saved word is offered again")
	}
}

func TestWorksheetSpeakingFillsTheAnswer(t *testing.T) {
	if !shadowSupported {
		t.Skip("this system cannot record")
	}
	a, rec := speakApp(t)
	tt := ui.NewTester(a.sentencePanel, 340, 3600)
	tt.Frame()
	if err := tt.Click("为问题 a 录音回答"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.speakingVoice(0) != voiceRecording || !tt.HasText("停止") {
		t.Fatalf("recording did not start: stage %v", a.worksheet.voice.stage)
	}
	// One microphone: the other question cannot start meanwhile.
	if info, ok := tt.Access("为问题 b 录音回答"); ok && !info.Disabled {
		t.Fatal("two questions can be spoken to at once")
	}
	if err := tt.Click("停止录音"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !rec.stopped || a.voiceBusy() {
		t.Fatalf("recording was not finished: stopped %v, busy %v", rec.stopped, a.voiceBusy())
	}
	if got := a.worksheet.progress.Say[0]; got != "I bought a TV." {
		t.Fatalf("spoken answer = %q", got)
	}
	// A second recording adds to the first.
	a.startVoiceAnswer(0)
	a.finishVoiceAnswer()
	if got := a.worksheet.say[0]; got != "I bought a TV. I bought a TV." {
		t.Fatalf("second recording gave %q", got)
	}
}

func TestWorksheetRecordingEndsWithTheEpisode(t *testing.T) {
	a, rec := speakApp(t)
	a.startVoiceAnswer(0)
	if a.speakingVoice(0) != voiceRecording {
		t.Fatal("recording did not start")
	}
	a.selectEpisode(0)
	if a.voiceBusy() || !rec.aborted {
		t.Fatalf("opening an episode left the microphone open: busy %v, aborted %v", a.voiceBusy(), rec.aborted)
	}
}

func TestWorksheetRecordingRunsOutAtTheLimit(t *testing.T) {
	a, rec := speakApp(t)
	a.startVoiceAnswer(1)
	a.worksheet.voice.started = a.worksheet.voice.started.Add(-2 * voiceLimit)
	a.voiceTick(func(time.Duration) {})
	if a.voiceBusy() || !rec.stopped || a.worksheet.say[1] != "I bought a TV." {
		t.Fatalf("a recording past its limit was not ended: busy %v, say %q", a.voiceBusy(), a.worksheet.say[1])
	}
}

func TestWorksheetAnswerIsAssessedByTheModel(t *testing.T) {
	a := worksheetApp(t)
	a.sidebarTab = tabWorksheet
	asked, bodies := modelApp(t, a, "```json\n"+goodFeedback+"\n```")
	a.worksheet.say[0] = "I buyed a TV."
	a.keepAnswer(0)
	tt := ui.NewTester(a.sentencePanel, 340, 3600)
	tt.Frame()
	if err := tt.Click("点评问题 a 的回答"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, text := range []string{"评分 4 / 5", "回答清楚，注意过去式。", "buyed  →  bought", "buy 的过去式是 bought", "I bought a new TV last week.", "重新点评"} {
		if !tt.HasText(text) {
			t.Errorf("assessment lacks %q: %v", text, tt.Texts())
		}
	}
	if asked.Load() != 1 || len(*bodies) != 1 || !strings.Contains((*bodies)[0], "Answer: I buyed a TV.") || !strings.Contains((*bodies)[0], "shipping, return") {
		t.Fatalf("model was asked %d times with %v", asked.Load(), *bodies)
	}
	// The assessment is kept with the answer, and goes when the answer changes.
	a.selectEpisode(0)
	if _, ok := a.feedbackOf(0); !ok {
		t.Fatal("assessment was lost on reopening")
	}
	a.worksheet.say[0] = "I bought a TV."
	a.keepAnswer(0)
	if _, ok := a.feedbackOf(0); ok {
		t.Fatal("the assessment of an old answer stays")
	}
}

func TestWorksheetAssessmentFailureAndRetry(t *testing.T) {
	a := worksheetApp(t)
	a.sidebarTab = tabWorksheet
	_, _ = modelApp(t, a, "this is not an assessment")
	a.worksheet.say[0] = "I bought a TV."
	a.keepAnswer(0)
	tt := ui.NewTester(a.sentencePanel, 340, 3600)
	tt.Frame()
	if err := tt.Click("点评问题 a 的回答"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("模型的回复格式不对，请再试一次。") || tt.HasText("评分") {
		t.Fatalf("a bad reply is not reported: %v", tt.Texts())
	}
	if _, ok := a.feedbackOf(0); ok {
		t.Fatal("a bad reply was kept as an assessment")
	}
	// A reply that is not an assessment must not be cached either, or a retry
	// would get the same bad reply.
	_, _ = modelApp(t, a, goodFeedback)
	if err := tt.Click("点评问题 a 的回答"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("评分 4 / 5") || tt.HasText("模型的回复格式不对") {
		t.Fatalf("retry did not give the assessment: %v", tt.Texts())
	}
}

func TestWorksheetRestartClearsAnswers(t *testing.T) {
	a := worksheetApp(t)
	a.sidebarTab = tabWorksheet
	a.worksheet.say[0] = "I bought a TV."
	a.keepAnswer(0)
	a.worksheet.progress.Assess(0, goodFeedback)
	a.resetWorksheet()
	if a.worksheet.say[0] != "" || len(a.worksheet.progress.Say) != 0 || len(a.worksheet.progress.Feedback) != 0 {
		t.Fatalf("restart kept answers: %q %+v", a.worksheet.say[0], a.worksheet.progress)
	}
}

func TestWorksheetSpeakLayout(t *testing.T) {
	for _, size := range [][2]int{{413, 3000}, {340, 3000}} {
		a := worksheetApp(t)
		a.sidebarTab = tabWorksheet
		a.worksheet.say[0] = "I buyed a TV."
		a.keepAnswer(0)
		a.worksheet.progress.Assess(0, goodFeedback)
		a.worksheet.say[1] = "Nothing."
		a.keepAnswer(1)
		tt := ui.NewTester(a.sentencePanel, size[0], size[1])
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
		for _, text := range []string{"口头回答", "加入生词本 shipping", "评分 4 / 5", "重新点评"} {
			rect, ok := tt.Find(text)
			if !ok {
				t.Fatalf("%dx%d: %q is not on screen: %v", size[0], size[1], text, tt.Texts())
			}
			if rect.X < 0 || rect.X+rect.W > float32(size[0]) {
				t.Errorf("%dx%d: %q at %+v leaves the panel", size[0], size[1], text, rect)
			}
		}
		focusVideoScreenshot(t, tt, "worksheet-speak", size)
	}
}
