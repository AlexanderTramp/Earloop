package desktop

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func shadowTestApp(t *testing.T) *app {
	t.Helper()
	a := newImportTestApp(t, podcastServer(t))
	a.listening.ShadowMethod = shadowRepeat
	useShadowFixtures(t, a)
	ep := study.Episode{ID: "e", Title: "Practice", TranscriptVersion: "1", Segments: []study.Segment{{ID: "a", Text: "Spoken line.", Start: 0, End: 2}, {ID: "b", Text: "Another one.", Start: 2, End: 4}}}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a.current = 0
	a.items = []library.Item{{Episode: ep, Session: study.Session{Mode: study.Shadow, SegmentID: "a", Rate: 1}}}
	a.sidebarTab = tabPractice
	unlockAll(t, a)
	t.Cleanup(a.resetShadow)
	return a
}

func useShadowFixtures(t *testing.T, a *app) {
	t.Helper()
	a.openRecorder = openFixtureRecording
	a.recordingPlayback = func(string) *exec.Cmd {
		if runtime.GOOS == "windows" {
			return exec.Command("cmd.exe", "/d", "/c", "exit", "0")
		}
		return exec.Command("true")
	}
	if runtime.GOOS == "windows" {
		// The CLI fixtures used on Unix are POSIX shell scripts.
		a.recordingRecognition = func(_ context.Context, path string) ([]study.TimedWord, error) {
			if err := checkRecording(path); err != nil {
				return nil, err
			}
			return []study.TimedWord{{Text: "Spoken", End: 1}, {Text: "line.", Start: 1, End: 2}}, nil
		}
		return
	}
	installFakeTools(t, a)
	a.prefs.Model = a.jobPrefs.Model
}

func TestShadowingScoresTheRecordingAgainstTheSentence(t *testing.T) {
	a := shadowTestApp(t)
	a.beginRecording()
	if a.shadow.stage != shadowRecording || a.shadow.rec == nil {
		t.Fatalf("stage %v, err %q", a.shadow.stage, a.err)
	}
	a.finishRecording()
	sh := a.shadow
	if sh.stage != shadowDone || sh.heard != "Spoken line." || sh.speech == nil || !gradePassed(&sh.speech.Grade) || a.err != "" {
		t.Fatalf("stage %v, heard %q, speech %+v, err %q", sh.stage, sh.heard, sh.speech, a.err)
	}
	if _, err := os.Stat(sh.file); err != nil {
		t.Fatalf("the recording must be kept for playback: %v", err)
	}
	a.playRecording()
	if a.shadow.stage != shadowDone || a.shadow.play != nil {
		t.Fatalf("playback must leave the result in place: %+v", a.shadow)
	}

	// Another sentence starts over and the recording is deleted.
	file := sh.file
	a.shadowOf(study.Segment{ID: "b"})
	if a.shadow.stage != shadowIdle || a.shadow.speech != nil {
		t.Fatalf("shadow = %+v", a.shadow)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("the old recording must be deleted: %v", err)
	}
}

func TestShadowRecordingEndsByItself(t *testing.T) {
	a := shadowTestApp(t)
	a.beginRecording()
	a.shadow.started = time.Now().Add(-time.Minute)
	a.shadowTick(func(time.Duration) {})
	if a.shadow.stage != shadowDone {
		t.Fatalf("a recording past its limit must be scored: stage %v, err %q", a.shadow.stage, a.err)
	}
}

// A recogniser's bracketed silence marker is not a word the learner said. It
// must not be graded as the answer or shown as their speech.
func TestRecognizedWordsDropsNonSpeechCues(t *testing.T) {
	heard := recognizedWords([]study.Segment{
		{Text: "[BLANK_AUDIO]", Start: 0, End: 1},
		{Text: "Spoken", Start: 1, End: 1.5},
		{Text: "（静音）", Start: 1.5, End: 2},
		{Text: "line.", Start: 2, End: 2.5},
	})
	if got := heardText(heard); got != "Spoken line." {
		t.Fatalf("cues leaked into speech: %q", got)
	}
	if len(heard) != 2 || heard[0].Start != 1 || heard[1].End != 2.5 {
		t.Fatalf("kept speech timing changed: %+v", heard)
	}
	if isRecognitionCue("Learning (English) is fun.") {
		t.Fatal("a sentence containing brackets was taken for a cue")
	}
}

func TestShadowingStopsWhenTheModeChanges(t *testing.T) {
	a := shadowTestApp(t)
	a.beginRecording()
	a.setMode(study.Watch)
	if a.shadow.stage != shadowIdle || a.shadow.rec != nil {
		t.Fatalf("shadow = %+v", a.shadow)
	}
}

type fixtureRecording string

func openFixtureRecording(_ context.Context, path string) (recorder, error) {
	return fixtureRecording(path), nil
}

func (r fixtureRecording) failure() error { return nil }
func (r fixtureRecording) Abort()         {}
func (r fixtureRecording) Stop() error {
	return os.WriteFile(string(r), testWAV(), 0600)
}

func TestShadowMicrophoneDialogOpensSettingsAndDismisses(t *testing.T) {
	if !shadowSupported {
		t.Skip("native shadowing is not supported on this platform")
	}
	for _, size := range [][2]int{{1120, 760}, {1340, 900}} {
		a := studyApp(t)
		a.listening.ShadowMethod = shadowRepeat
		a.setMode(study.Shadow)
		if !a.modeUnlocked(study.Shadow) {
			t.Fatal("shadowing unavailable")
		}
		a.shadowOf(a.segment())
		tt := ui.NewTester(a.view, size[0], size[1])
		a.openRecorder = func(context.Context, string) (recorder, error) { return nil, errMicrophoneDenied }
		a.beginRecording()
		tt.Frame()
		if !tt.HasText("需要麦克风权限") || tt.HasText(errMicrophoneDenied.Error()) {
			t.Fatal("expected only the microphone permission dialog")
		}
		saveScreenshot(t, tt, "microphone-dialog", size)
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if tt.HasText("需要麦克风权限") {
			t.Fatal("dialog persisted after Escape")
		}
		a.beginRecording()
		tt.Frame()
		studyClick(t, tt, "打开麦克风设置")
		if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != microphoneSettingsURL {
			t.Fatalf("privacy settings URLs = %v", urls)
		}
		if tt.HasText("需要麦克风权限") {
			t.Fatal("dialog persisted after opening settings")
		}
		studyClick(t, tt, "跟读本句")
		a.openRecorder = func(context.Context, string) (recorder, error) { return nil, errNoMicrophone }
		a.beginRecording()
		tt.Frame()
		studyClick(t, tt, "打开声音输入设置")
		if urls := tt.OpenedURLs(); len(urls) != 2 || urls[1] != soundInputURL {
			t.Fatalf("input settings URLs = %v", urls)
		}
	}
}

func TestShadowPanelShowsTheStepsAndTheResult(t *testing.T) {
	a := shadowTestApp(t)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	for _, text := range []string{"听原句", "开口复述", "看结果", "跟读本句"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q", text)
		}
	}
	a.beginRecording()
	tt.Frame()
	if !tt.HasText("停止录音") {
		t.Fatal("recording must offer to stop")
	}
	a.finishRecording()
	tt.Frame()
	for _, text := range []string{"Spoken", "准确度", "流利度", "完整度", "你说的：“Spoken line.”", "读对了，跟读下一句", "再读一遍"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q", text)
		}
	}
}

func TestRealMicrophone(t *testing.T) {
	if os.Getenv("EARLOOP_REAL_MICROPHONE") == "" {
		t.Skip("EARLOOP_REAL_MICROPHONE is not set")
	}
	path := filepath.Join(t.TempDir(), "take.wav")
	rec, err := startRecording(t.Context(), path)
	if errors.Is(err, errNoMicrophone) {
		t.Skipf("system reports no input device: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer rec.Abort()
	time.Sleep(1500 * time.Millisecond)
	if err = rec.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestShadowResultActionsShowPlaybackState(t *testing.T) {
	a := shadowTestApp(t)
	a.beginRecording()
	a.finishRecording()
	if a.shadow.speech == nil || a.shadow.stage != shadowDone {
		t.Fatalf("recording result missing: %+v", a.shadow)
	}
	a.shadow.play = &exec.Cmd{}
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	if !tt.HasText("停止回放") || !tt.HasText("▶ 正在回放你的录音") {
		t.Fatalf("replay shows no state: %v", tt.Texts())
	}
	studyClick(t, tt, "停止回放")
	if a.shadow.play != nil {
		t.Fatal("replay did not stop")
	}
	a.shadow.stage = shadowComparing
	tt.Frame()
	if !tt.HasText("停止对比") || !tt.HasText("正在对比：先听原句，随后播放你的录音") {
		t.Fatalf("comparison shows no state: %v", tt.Texts())
	}
	studyClick(t, tt, "停止对比")
	if a.shadow.stage != shadowDone {
		t.Fatalf("comparison did not stop: %v", a.shadow.stage)
	}
}

// R starts and stops the recording on the study page without touching the
// buttons.
func TestShadowRecordingShortcut(t *testing.T) {
	a := studyApp(t)
	a.listening.ShadowMethod = shadowRepeat
	a.setMode(study.Shadow)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	tt.Key(0, ui.KeyR)
	tt.Frame()
	if a.shadowOf(a.segment()).stage != shadowListening {
		t.Fatalf("R must start shadowing the sentence: stage %v", a.shadowOf(a.segment()).stage)
	}
	a.resetShadow()

	a = shadowTestApp(t)
	a.beginRecording()
	tt = ui.NewTester(a.view, 1340, 900)
	tt.Frame()
	tt.Key(0, ui.KeyR)
	tt.Frame()
	if a.shadow.stage != shadowDone {
		t.Fatalf("R must stop and score the recording: stage %v, err %q", a.shadow.stage, a.err)
	}
}

func TestContinuousShadowFollowsAndScoresOnlyVisitedSentences(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := studyApp(t)
		a.setMode(study.Shadow)
		a.openRecorder = openFixtureRecording
		a.recordingRecognition = func(context.Context, string) ([]study.TimedWord, error) {
			return []study.TimedWord{{Text: "We can practise one short passage. Each sentence keeps its full ending.", End: 10}}, nil
		}
		tt := newTester(a, size[0], size[1])
		settle(tt)
		chooseMethod(t, a, tt, "连续跟读")
		settle(tt)
		studyClick(t, tt, "开始跟读")
		tt.Frame()
		if a.shadow.stage != shadowRecording || !a.player.Playing() {
			t.Fatalf("start: %v %s", a.shadow.stage, a.err)
		}
		file := a.shadow.file
		// Drive the passage clock independently of the host audio device.
		a.seekSettles = time.Now().Add(time.Minute)
		a.player.Seek(seconds(9.3))
		a.followPassage(seconds(9.3), false, true)
		settle(tt)
		if a.index() != 2 || a.shadow.stage != shadowRecording || a.shadow.file != file {
			t.Fatalf("sentence transition: %d, stage %v", a.index(), a.shadow.stage)
		}
		saveScreenshot(t, tt, "continuous", size)
		tt.Key(0, ui.KeyR)
		settle(tt)
		if a.shadow.stage != shadowDone || a.player.Playing() || a.shadow.speech.Accuracy != 100 || len(a.shadow.passage.units) != 2 {
			t.Fatalf("stop: %+v %s", a.shadow, a.err)
		}
		saveScreenshot(t, tt, "continuous-result", size)
		a.compareShadow()
		if a.index() != 1 || !a.player.Playing() {
			t.Fatal("comparison did not restart the passage")
		}
		played := false
		a.recordingPlayback = func(string) *exec.Cmd {
			played = true
			if runtime.GOOS == "windows" {
				return exec.Command("cmd.exe", "/d", "/c", "exit", "0")
			}
			return exec.Command("true")
		}
		a.followPassage(seconds(14.1), false, true)
		tt.Frame()
		if !played || a.index() != 2 || a.shadow.stage != shadowDone || a.player.Playing() {
			t.Fatal("comparison crossed the end")
		}
		chooseMethod(t, a, tt, "逐句跟读")
		settle(tt)
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatal("recording retained after switching")
		}
		studyClick(t, tt, "跟读本句")
		if a.shadow.stage != shadowListening {
			t.Fatal("expected listen-first mode")
		}
		chooseMethod(t, a, tt, "连续跟读")
		settle(tt)
		studyClick(t, tt, "开始跟读")
		a.page = pageHome
		tt.Frame()
		if a.shadow.stage != shadowIdle || a.player.Playing() {
			t.Fatal("recording continued off page")
		}
	}
}

func TestContinuousShadowStopsAtBoundary(t *testing.T) {
	for _, gap := range []bool{false, true} {
		a := studyApp(t)
		a.setMode(study.Shadow)
		a.listening.ShadowMethod = shadowContinuous
		if gap {
			a.practiceUnits()[2].GapAfter = true
		} else {
			a.item().Session.Round = &study.Round{Start: "1", Size: 3}
		}
		a.openRecorder = func(ctx context.Context, path string) (recorder, error) {
			if a.player.Playing() {
				t.Fatal("original started before microphone")
			}
			return openFixtureRecording(ctx, path)
		}
		a.recordingRecognition = func(context.Context, string) ([]study.TimedWord, error) { return nil, nil }
		a.startContinuousShadow()
		p := a.shadow.passage
		if p == nil || len(p.units) != 2 {
			t.Fatalf("unexpected span: %+v", p)
		}
		a.followPassage(seconds(14.01), false, true)
		if a.player.Playing() || p.tail.IsZero() || a.shadow.stage != shadowRecording {
			t.Fatal("missing final recording allowance")
		}
		p.tail = time.Now().Add(-2 * time.Second)
		a.shadowTick(func(time.Duration) {})
		if a.shadow.stage != shadowDone || a.index() != 2 {
			t.Fatal("crossed passage boundary")
		}
	}
}
