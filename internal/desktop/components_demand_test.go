package desktop

import (
	"context"
	"strings"
	"testing"

	"earloop/internal/tools"
)

func componentApp(t *testing.T, size int64) *app {
	t.Helper()
	a := studyApp(t)
	a.tools = &tools.Manager{Dir: t.TempDir(), Assets: map[string]tools.Asset{tools.TranslationModel: {Size: size}, tools.CrispASR: {Size: 5 << 20}}}
	return a
}

func TestSmallOrPresentComponentsAskNothing(t *testing.T) {
	a := componentApp(t, 300<<20)
	if err := a.consent(context.Background(), func(string) {}, tools.CrispASR); err != nil || a.componentAsk != nil {
		t.Fatalf("a small component is fetched without asking: %v", err)
	}
	if labels, _ := a.missingLarge([]string{tools.CrispASR}); len(labels) != 0 {
		t.Fatalf("labels = %v", labels)
	}
}

func TestPreparingEverythingAheadAsksNothing(t *testing.T) {
	a := componentApp(t, 300<<20)
	a.jobPrefs.PrepareAll = true
	if err := a.consent(context.Background(), func(string) {}, tools.TranslationModel); err != nil || a.componentAsk != nil {
		t.Fatalf("the learner chose to prepare everything: %v", err)
	}
}

func TestALargeComponentAsksWithItsRealSizeAndCanBeDeferred(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := componentApp(t, 300<<20)
		answers := make(chan bool, 2)
		a.askComponent("离线翻译模型", 300<<20, func(ok bool) { answers <- ok })
		a.askComponent("离线翻译模型", 300<<20, func(ok bool) { answers <- ok })
		if len(a.componentAsk.answers) != 2 {
			t.Fatal("two tasks that need the same component hear one answer")
		}
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		if !tt.HasText("下载离线翻译模型") || !tt.HasText("约 300 MB") {
			t.Fatalf("the question names the component and its size: %v", tt.Texts())
		}
		saveScreenshot(t, tt, "component-ask", size)
		studyClick(t, tt, "稍后")
		if a.componentAsk != nil || <-answers || <-answers {
			t.Fatal("deferring answers no to everyone waiting")
		}
		tt.Frame()
		if tt.HasText("下载离线翻译模型") {
			t.Fatal("the question is gone once answered")
		}
	}
}

func TestDownloadingALargeComponentAnswersYes(t *testing.T) {
	a := componentApp(t, 300<<20)
	answers := make(chan bool, 1)
	a.askComponent("离线翻译模型", 300<<20, func(ok bool) { answers <- ok })
	tt := newTester(a, 1340, 900)
	tt.Frame()
	studyClick(t, tt, "下载")
	if !<-answers {
		t.Fatal("download must answer yes")
	}
}

func TestQuestionsAreAskedOneAtATime(t *testing.T) {
	a := componentApp(t, 300<<20)
	var order []string
	a.askComponent("语音识别模型 large", 800<<20, func(ok bool) { order = append(order, "first") })
	a.askComponent("离线翻译模型", 300<<20, func(ok bool) { order = append(order, "second") })
	if a.componentAsk.label != "语音识别模型 large" {
		t.Fatalf("the first question stays: %q", a.componentAsk.label)
	}
	a.answerComponent(true)
	if a.componentAsk == nil || a.componentAsk.label != "离线翻译模型" || strings.Join(order, ",") != "first" {
		t.Fatalf("the next question follows: %+v %v", a.componentAsk, order)
	}
}

func TestMegabyteTextReadsSizes(t *testing.T) {
	for size, want := range map[int64]string{300 << 20: "300 MB", 1536 << 20: "1.5 GB"} {
		if got := megabyteText(size); got != want {
			t.Fatalf("%d: %q", size, got)
		}
	}
}

func TestPrepareAllIsOneSettingThatIsKept(t *testing.T) {
	a := componentApp(t, 300<<20)
	a.page, a.settingsTab = pageSettings, settingsTools
	a.components.steps = []learningComponent{{name: tools.CrispASR, label: "语音识别引擎"}}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if !tt.HasText("提前准备全部组件") {
		t.Fatalf("the switch is in the tool settings: %v", tt.Texts())
	}
	if a.prefs.PrepareAll {
		t.Fatal("components are fetched when needed unless the learner chooses otherwise")
	}
}
