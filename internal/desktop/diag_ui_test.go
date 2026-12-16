package desktop

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// diagUIApp is a settings app with a deterministic operation clock.
func diagUIApp(t *testing.T) (*app, *time.Time) {
	t.Helper()
	a := docsApp(t)
	t.Cleanup(a.diagFlush)
	now := time.Now()
	a.diag.now = func() time.Time { return now }
	a.page, a.settingsTab = pageSettings, settingsData
	return a, &now
}

// diagUIFakeCheck replaces the quick check with a fake for one test.
func diagUIFakeCheck(t *testing.T, fn func(context.Context, string, []diagOp) []string) {
	t.Helper()
	old := diagQuickCheckFn
	diagQuickCheckFn = fn
	t.Cleanup(func() { diagQuickCheckFn = old })
}

// diagClickButton clicks the button of a role by its center, avoiding a
// matching word inside a notice paragraph.
func diagClickButton(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	el, ok := tt.AccessByRole(ui.RoleButton, label)
	if !ok {
		t.Fatalf("button %q is missing: %v", label, tt.Texts())
	}
	tt.ClickAt(el.Bounds.X+el.Bounds.W/2, el.Bounds.Y+el.Bounds.H/2)
}

func TestDiagSettingsPanelSelectionAndCard(t *testing.T) {
	a, now := diagUIApp(t)
	calls := 0
	diagUIFakeCheck(t, func(context.Context, string, []diagOp) []string {
		calls++
		return []string{"假检测结果"}
	})
	download := a.diagStart("download", "播客音频")
	*now = now.Add(time.Second)
	a.diagStep(download, "连接超时", "failed", "DL-NET", "网络", "")
	a.diagStart("play", "本地播放")

	tt := newTester(a, 1120, 760)
	tt.Frame()
	if err := tt.Click("打开问题诊断"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.diag.uiOpen || a.diag.uiCard {
		t.Fatalf("settings entry did not open the panel: open=%v card=%v", a.diag.uiOpen, a.diag.uiCard)
	}
	if calls != 0 {
		t.Fatalf("opening the panel ran a quick check %d times", calls)
	}
	for _, want := range []string{"问题诊断", "遇到了什么情况？", "播放不了", "下载不了", "开始记录 60 秒", "当前状态"} {
		if !tt.HasText(want) {
			t.Fatalf("panel is missing %q: %v", want, tt.Texts())
		}
	}
	if tt.HasText(diagCheckNotice) || tt.HasText("快速检测") {
		t.Fatalf("quick check is offered before a download symptom is chosen: %v", tt.Texts())
	}

	// Choosing the download symptom narrows the candidates to downloads and
	// offers the explicit quick check with its notice.
	if err := tt.Click("下载不了"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.diagKindSelected("download") {
		t.Fatal("下载不了 was not selected")
	}
	if calls != 0 {
		t.Fatalf("choosing a symptom ran a quick check %d times", calls)
	}
	if !tt.HasText(diagCheckNotice) || !tt.HasText("快速检测") {
		t.Fatalf("download symptom misses the quick check notice or button: %v", tt.Texts())
	}
	if !tt.HasText("连接超时") {
		t.Fatalf("the download operation is missing: %v", tt.Texts())
	}
	if tt.HasText("本地播放") {
		t.Fatalf("a play operation passed the download filter: %v", tt.Texts())
	}

	// The failure is selected as the operation the card describes.
	var row string
	for _, op := range a.diagHistory() {
		if op.ID == download {
			row = diagOpLabel(op)
		}
	}
	if row == "" {
		t.Fatal("the download operation is missing from history")
	}
	if err := tt.Click(row); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.diag.uiSelected != download || a.diag.uiUnsure {
		t.Fatalf("operation selection = %q unsure=%v, want %q", a.diag.uiSelected, a.diag.uiUnsure, download)
	}

	// Recording 60 seconds starts and stops without touching the journal.
	if err := tt.Click("开始记录 60 秒"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.diagRecording() {
		t.Fatal("recording did not start")
	}
	if err := tt.Click("停止记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.diagRecording() {
		t.Fatal("recording did not stop")
	}
	if err := tt.Click("过去 15 分钟"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(row); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// The generated card carries the chosen operation and classification.
	if err := tt.Click("生成反馈卡"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.diag.uiCard || a.diag.uiOpen {
		t.Fatalf("card did not open: open=%v card=%v", a.diag.uiOpen, a.diag.uiCard)
	}
	for _, want := range []string{"下载诊断", "用户反馈", "连接超时", "DL-NET", "下一步", "Earloop", "UTC"} {
		if !tt.HasText(want) {
			t.Fatalf("card is missing %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("复制摘要"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	copied := tt.Clipboard()
	for _, want := range []string{"Earloop · 下载诊断", "连接超时", "DL-NET", "网络", "当前状态"} {
		if want == "当前状态" {
			if strings.Contains(copied, want) {
				t.Fatalf("pure download summary mixes in the playback snapshot:\n%s", copied)
			}
			continue
		}
		if !strings.Contains(copied, want) {
			t.Fatalf("copied summary misses %q:\n%s", want, copied)
		}
	}
	if strings.Contains(copied, "播放器：") {
		t.Fatalf("pure download summary leaked playback facts:\n%s", copied)
	}

	// Back returns to the panel, cancel closes it.
	if err := tt.Click("返回修改"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.diag.uiOpen || a.diag.uiCard {
		t.Fatalf("返回修改 did not return to the panel: open=%v card=%v", a.diag.uiOpen, a.diag.uiCard)
	}
	if err := tt.Click("不确定具体操作"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.diag.uiUnsure || a.diag.uiSelected != "" {
		t.Fatalf("unsure selection = %v %q", a.diag.uiUnsure, a.diag.uiSelected)
	}
	if err := tt.Click("生成反馈卡"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("未选定具体操作 · 候选 1 条") {
		t.Fatalf("unsure card misses the candidate range: %v", tt.Texts())
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.diag.uiCard || a.diag.uiOpen {
		t.Fatalf("closing the card left state open=%v card=%v", a.diag.uiOpen, a.diag.uiCard)
	}
}

type diagUITask struct{ work, done func() }

func TestDiagQuickCheckIsExplicitCancellableAndStaleSafe(t *testing.T) {
	a, _ := diagUIApp(t)
	download := a.diagStart("download", "播客音频")
	a.diagStart("play", "本地播放")

	origBg := diagUIBackground
	var tasks []diagUITask
	diagUIBackground = func(_ *app, work, done func()) {
		tasks = append(tasks, diagUITask{work, done})
	}
	t.Cleanup(func() { diagUIBackground = origBg })

	var calls int
	var gotDir string
	var gotOps []diagOp
	result := "检测一"
	var block <-chan struct{}
	var started chan struct{}
	var sawCancel chan bool
	diagUIFakeCheck(t, func(ctx context.Context, dataDir string, ops []diagOp) []string {
		calls++
		gotDir, gotOps = dataDir, append([]diagOp(nil), ops...)
		if block != nil {
			close(started)
			<-ctx.Done()
			select {
			case sawCancel <- true:
			default:
			}
			return []string{"旧检测结果"}
		}
		return []string{result}
	})

	tt := newTester(a, 1120, 760)
	tt.Frame()
	if err := tt.Click("打开问题诊断"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("下载不了"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if calls != 0 || len(tasks) != 0 {
		t.Fatalf("panel auto-started the check: calls=%d tasks=%d", calls, len(tasks))
	}
	diagClickButton(t, tt, "快速检测")
	tt.Frame()
	if len(tasks) != 1 || calls != 0 {
		t.Fatalf("quick check was not queued for its explicit click: tasks=%d calls=%d", len(tasks), calls)
	}
	// The worker sees a captured safe dataDir and only the filtered download op.
	tasks[0].work()
	if calls != 1 || gotDir != a.dataDir || len(gotOps) != 1 || gotOps[0].ID != download {
		t.Fatalf("captured check inputs: calls=%d dir=%q ops=%+v", calls, gotDir, gotOps)
	}
	tasks[0].done()
	tt.Frame()
	if !a.diag.uiCheckDone || len(a.diag.uiChecks) != 1 || a.diag.uiChecks[0] != "检测一" {
		t.Fatalf("check result not shown: %+v", a.diag.uiChecks)
	}

	// Changing the time filter cancels and discards the old check: a result
	// delivered afterwards must not cross into the new scope.
	result = "检测二"
	diagClickButton(t, tt, "重新快速检测")
	tt.Frame()
	if len(tasks) != 2 {
		t.Fatalf("second check not queued: %d", len(tasks))
	}
	tasks[1].work()
	if err := tt.Click("今天"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.diag.uiChecks != nil || a.diag.uiCheckDone {
		t.Fatalf("filter change kept the old check result: %v", a.diag.uiChecks)
	}
	tasks[1].done()
	tt.Frame()
	if a.diag.uiChecks != nil || a.diag.uiCheckDone {
		t.Fatalf("a stale check result crossed into the new filter: %v", a.diag.uiChecks)
	}

	// A check left behind by a closed panel cannot cross into the reopened panel.
	result = "检测三"
	tasks = tasks[:0]
	diagClickButton(t, tt, "快速检测")
	tt.Frame()
	if len(tasks) != 1 {
		t.Fatalf("third check not queued: %d", len(tasks))
	}
	oldTask := tasks[0]
	oldTask.work()
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("打开问题诊断"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("下载不了"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tasks = tasks[:0]
	result = "检测四"
	diagClickButton(t, tt, "快速检测")
	tt.Frame()
	if len(tasks) != 1 {
		t.Fatalf("fourth check not queued: %d", len(tasks))
	}
	tasks[0].work()
	tasks[0].done()
	tt.Frame()
	if len(a.diag.uiChecks) != 1 || a.diag.uiChecks[0] != "检测四" {
		t.Fatalf("new check result missing: %v", a.diag.uiChecks)
	}
	// Delivering the old check after the new one must not replace the new result.
	oldTask.done()
	tt.Frame()
	if len(a.diag.uiChecks) != 1 || a.diag.uiChecks[0] != "检测四" {
		t.Fatalf("a stale check result replaced the current one: %v", a.diag.uiChecks)
	}

	// Cancelling an in-flight check cancels its context and discards its answer.
	started, sawCancel = make(chan struct{}), make(chan bool, 1)
	block = make(chan struct{})
	tasks = tasks[:0]
	diagClickButton(t, tt, "重新快速检测")
	tt.Frame()
	if len(tasks) != 1 {
		t.Fatalf("cancellable check not queued: %d", len(tasks))
	}
	finished := make(chan struct{})
	go func() {
		tasks[0].work()
		close(finished)
	}()
	<-started
	tt.Frame()
	diagClickButton(t, tt, "取消检测")
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("cancel did not cancel the check context")
	}
	if !<-sawCancel {
		t.Fatal("the check context was not cancelled")
	}
	tasks[0].done()
	tt.Frame()
	if a.diag.uiChecking || len(a.diag.uiChecks) != 0 {
		t.Fatalf("cancelled check kept state: checking=%v checks=%v", a.diag.uiChecking, a.diag.uiChecks)
	}

	// Closing the panel cancels a check in flight too.
	started, sawCancel = make(chan struct{}), make(chan bool, 1)
	block = make(chan struct{})
	tasks = tasks[:0]
	diagClickButton(t, tt, "快速检测")
	tt.Frame()
	if len(tasks) != 1 {
		t.Fatalf("check before close not queued: %d", len(tasks))
	}
	finished = make(chan struct{})
	go func() {
		tasks[0].work()
		close(finished)
	}()
	<-started
	tt.Frame()
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("closing the panel did not cancel the check context")
	}
	if !<-sawCancel {
		t.Fatal("the check context was not cancelled on close")
	}
	tasks[0].done()
	tt.Frame()
	if a.diag.uiOpen || a.diag.uiChecking || len(a.diag.uiChecks) != 0 {
		t.Fatalf("closed panel kept check state: open=%v checking=%v checks=%v", a.diag.uiOpen, a.diag.uiChecking, a.diag.uiChecks)
	}
}

func TestDiagRecordingSurvivesCloseAndStopKeepsHistory(t *testing.T) {
	a, now := diagUIApp(t)
	first := a.diagStart("download", "播客音频")
	a.diagStep(first, "收到数据", "ok", "", "", "")

	tt := newTester(a, 1120, 760)
	tt.Frame()
	if err := tt.Click("打开问题诊断"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("开始记录 60 秒"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.diagRecording() {
		t.Fatal("recording did not start")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.diag.uiOpen || !a.diagRecording() {
		t.Fatalf("closing the panel stopped recording: open=%v recording=%v", a.diag.uiOpen, a.diagRecording())
	}

	// The learner operates the app while the window runs, then comes back.
	*now = now.Add(5 * time.Second)
	second := a.diagStart("download", "播客音频")
	a.diagStep(second, "写入失败", "failed", "DL-WRITE", "磁盘", "")

	if err := tt.Click("打开问题诊断"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("正在记录 60 秒") || !tt.HasText("写入失败") {
		t.Fatalf("reopened panel misses the live recording or new operation: %v", tt.Texts())
	}
	if err := tt.Click("停止记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.diagRecording() {
		t.Fatal("recording did not stop")
	}
	history := a.diagHistory()
	if len(history) < 2 || history[0].ID != second {
		t.Fatalf("stopping recording cleared the operations: %+v", history)
	}
}

func TestDiagCardSingleScreenConciseAndFocusTrapped(t *testing.T) {
	sizes := [][2]int{{1120, 760}, {1340, 900}}
	for _, size := range sizes {
		a, now := diagUIApp(t)
		id := a.diagStart("download", "播客音频")
		*now = now.Add(time.Second)
		a.diagStep(id, "收到数据", "ok", "", "", "")
		*now = now.Add(time.Second)
		a.diagStep(id, "写入失败", "failed", "DL-WRITE", "磁盘", "")
		a.diagStart("play", "本地播放")
		other := a.diagStart("download", "课程音频")
		a.diagStep(other, "连接失败", "failed", "DL-NET", "网络", "")
		a.diagStart("download", "播客音频")

		// Long check results still fit one screen on the card.
		diagUIFakeCheck(t, func(context.Context, string, []diagOp) []string {
			lines := make([]string, 12)
			for i := range lines {
				lines[i] = fmt.Sprintf("第 %d 条很长的本机检查结果，用于验证单屏卡片不会溢出或滚动", i+1)
			}
			return lines
		})
		a.openDiagnosis("download", id)
		if a.diag.uiSelected != id {
			t.Fatalf("task operation %q was not preselected: %q", id, a.diag.uiSelected)
		}
		if len(a.diag.uiFacts) == 0 {
			t.Fatal("opening the panel did not capture the current snapshot")
		}
		if a.diag.uiChecks != nil || a.diag.uiChecking {
			t.Fatal("opening the panel started a check")
		}
		a.diagStartQuickCheck()
		if len(a.diag.uiChecks) != 12 {
			t.Fatalf("explicit check did not run: %d", len(a.diag.uiChecks))
		}
		a.diagGenerateCard()
		if len(a.diag.uiCardData.facts) != 0 {
			t.Fatalf("pure download card mixed in playback facts: %v", a.diag.uiCardData.facts)
		}
		if !strings.Contains(a.diag.uiCardData.trail, "写入失败") || !strings.HasPrefix(a.diag.uiCardData.trail, "已点击") {
			t.Fatalf("card steps are not from diagTrail: %q", a.diag.uiCardData.trail)
		}
		if !strings.Contains(a.diag.uiCardData.timeDisplay, "UTC") {
			t.Fatalf("card time misses the timezone: %q", a.diag.uiCardData.timeDisplay)
		}
		if len(a.diag.uiCardData.summary) == 0 || !strings.Contains(a.diag.uiCardData.summary[0], "1 次尝试") {
			t.Fatalf("selected card mixes unrelated downloads into the summary: %v", a.diag.uiCardData.summary)
		}

		tt := newTester(a, size[0], size[1])
		tt.Frame()
		rect, ok := tt.Find("复制摘要")
		if !ok {
			t.Fatalf("%v: card copy button missing: %v", size, tt.Texts())
		}
		if rect.Y < 0 || rect.Y+rect.H > float32(size[1]) || rect.X < 0 || rect.X+rect.W > float32(size[0]) {
			t.Fatalf("%v: card does not fit one screen: copy button at %+v", size, rect)
		}
		for _, want := range []string{"下载诊断", "DL-WRITE", "写入失败", "下一步", "Earloop", diagPlatformName()} {
			if !tt.HasText(want) {
				t.Fatalf("%v: card misses %q: %v", size, want, tt.Texts())
			}
		}
		if tt.HasText("播放器：") || tt.HasText("当前状态") {
			t.Fatalf("%v: pure download card mixes in the playback snapshot: %v", size, tt.Texts())
		}
		joined := strings.Join(tt.Texts(), "\n")
		if got := strings.Count(joined, "写入失败"); got != 1 {
			t.Fatalf("%v: 写入失败 shown %d times on the card:\n%s", size, got, joined)
		}
		if !tt.Focused("复制摘要") {
			t.Fatalf("%v: card keyboard focus did not enter the card", size)
		}
		for range 12 {
			tt.Key(0, ui.KeyTab)
			tt.Frame()
			if tt.Focused("打开问题诊断") || tt.Focused("生成反馈卡") {
				t.Fatalf("%v: Tab moved focus behind the card", size)
			}
		}
		if !tt.Focused("复制摘要") && !tt.Focused("关闭") && !tt.Focused("返回修改") {
			t.Fatalf("%v: focus left the card", size)
		}
	}
}

func TestDiagPlayerMoreAndFailedTaskEntries(t *testing.T) {
	// The player page's more menu opens the panel with the playback symptom.
	a, _ := diagUIApp(t)
	a.showStudy()
	tt := newTester(a, 1340, 900)
	tt.Frame()
	more, ok := tt.AccessByRole(ui.RoleMenuButton, "更多")
	if !ok {
		t.Fatalf("the study more menu is missing: %v", tt.Texts())
	}
	tt.ClickAt(more.Bounds.X+more.Bounds.W/2, more.Bounds.Y+more.Bounds.H/2)
	tt.Frame()
	if err := tt.Click("问题诊断"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.diag.uiOpen || !a.diagKindSelected("play") {
		t.Fatalf("player more entry: open=%v kinds=%v", a.diag.uiOpen, a.diag.uiKinds)
	}

	// A failed task opens the same panel with its download symptom and task.
	b, _ := diagUIApp(t)
	b.failures = []taskFailure{{key: failureKey{taskDownload, "show|guid"}, title: "示例节目", source: "示例来源", message: "下载失败", at: time.Now()}}
	b.tasksOpen = true
	b.page = pageHome
	tb := newTester(b, 1340, 900)
	tb.Frame()
	if err := tb.Click("问题诊断"); err != nil {
		t.Fatal(err)
	}
	tb.Frame()
	if !b.diag.uiOpen || !b.diagKindSelected("download") {
		t.Fatalf("failed task entry: open=%v kinds=%v", b.diag.uiOpen, b.diag.uiKinds)
	}
	if b.tasksOpen {
		t.Fatal("opening diagnosis from a task left the task popover open")
	}
}

func TestDiagPanelAndCardScreenshots(t *testing.T) {
	for _, size := range homeSizes {
		for _, dark := range []bool{false, true} {
			theme := "light"
			if dark {
				theme = "dark"
			}
			a, now := diagUIApp(t)
			id := a.diagStart("download", "播客音频")
			*now = now.Add(2 * time.Second)
			a.diagStep(id, "收到数据", "ok", "", "", "")
			*now = now.Add(3 * time.Second)
			a.diagStep(id, "写入失败", "failed", "DL-WRITE", "磁盘", "")
			a.openDiagnosis("download", id)
			tt := newTester(a, size[0], size[1])
			tt.SetDark(dark)
			for range 3 {
				tt.Frame()
				tt.Advance(100 * time.Millisecond)
			}
			tt.Frame()
			saveScreenshot(t, tt, "diag-panel-"+theme, size)
			if err := tt.Click("生成反馈卡"); err != nil {
				t.Fatal(err)
			}
			for range 3 {
				tt.Frame()
				tt.Advance(100 * time.Millisecond)
			}
			tt.Frame()
			saveScreenshot(t, tt, "diag-card-"+theme, size)
		}
	}
}

func TestDiagReplayRangeSelectionAndIsolation(t *testing.T) {
	a, now := diagUIApp(t)
	*now = now.Add(-25 * time.Minute)
	old := a.diagStart("download", "播客音频")
	a.diagStep(old, "连接失败", "failed", "DL-NET", "网络", "")
	*now = now.Add(25 * time.Minute)
	a.diagKindSelected("download")

	tt := newTester(a, 1120, 760)
	tt.Frame()
	if err := tt.Click("打开问题诊断"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("下载不了"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("本次记录") {
		t.Fatalf("本次记录 shown before any recording: %v", tt.Texts())
	}
	if err := tt.Click("开始记录 60 秒"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.diag.uiRange != diagRangeReplay {
		t.Fatalf("starting recording did not select 本次记录: range=%d", a.diag.uiRange)
	}
	if !tt.HasText("本次记录") {
		t.Fatalf("本次记录 missing while recording: %v", tt.Texts())
	}
	if ops := a.diagFilteredOps(); len(ops) != 0 {
		t.Fatalf("new capture window mixed in the ordinary journal: %+v", ops)
	}

	*now = now.Add(time.Second)
	fresh := a.diagStart("download", "课程音频")
	a.diagStep(fresh, "写入失败", "failed", "DL-WRITE", "磁盘", "")
	ops := a.diagFilteredOps()
	if len(ops) != 1 || ops[0].ID != fresh {
		t.Fatalf("replay range ops = %+v, want only %q", ops, fresh)
	}

	// Switching away and back, then stopping, keeps 本次记录 selectable.
	if err := tt.Click("今天"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("本次记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("停止记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("今天"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("本次记录"); err != nil {
		t.Fatalf("本次记录 not reselectable after stop: %v", err)
	}
	tt.Frame()
	if a.diag.uiRange != diagRangeReplay {
		t.Fatalf("range after reselect = %d", a.diag.uiRange)
	}

	a.diagGenerateCard()
	card := a.diag.uiCardData
	joinedSummary := strings.Join(card.summary, "\n")
	if card.candidates != 1 || !strings.Contains(joinedSummary, "课程音频") {
		t.Fatalf("card did not use only the capture window: candidates=%d summary=%v", card.candidates, card.summary)
	}
	if strings.Contains(joinedSummary, "播客音频") {
		t.Fatalf("card summary mixed in the ordinary journal: %v", card.summary)
	}

	a.diag.uiCard = false
	a.diag.uiOpen = true
	tt.Frame()
	if err := tt.Click("清除记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.diag.uiRange != diagRangeRecent15 {
		t.Fatalf("clearing did not restore the default range: %d", a.diag.uiRange)
	}
	if tt.HasText("本次记录") {
		t.Fatalf("本次记录 remained after clearing: %v", tt.Texts())
	}
}

func TestDiagOldExplicitTaskAndStageSelection(t *testing.T) {
	a, now := diagUIApp(t)
	*now = now.Add(-20 * time.Minute)
	const ep = "ep-1"
	sub := a.diagStart("sub", diagHookSourceSubtitle)
	a.diagHookRemember(sub, "subtitle:"+ep, ep)
	tr := a.diagStart("sub", diagHookSourceTranslate)
	a.diagHookRemember(tr, "translate:"+ep, ep)
	*now = now.Add(20 * time.Minute)

	a.diagTaskDiagnosis(taskTranslate, ep)
	if a.diag.uiSelected != tr {
		t.Fatalf("task entry selected %q, want translate op %q", a.diag.uiSelected, tr)
	}
	if a.diag.uiRange != diagRangeUnsure {
		t.Fatalf("old explicit task kept range %d, want 不确定", a.diag.uiRange)
	}
	if ops := a.diagFilteredOps(); len(ops) == 0 || ops[0].ID != tr {
		t.Fatalf("old explicit task was filtered out: %+v", ops)
	}
}

func TestDiagSummaryAndMetadataEdgeCases(t *testing.T) {
	a, _ := diagUIApp(t)
	a.diag.uiKinds = map[string]bool{"import": true}
	ops := []diagOp{
		{ID: "d", Kind: "download", Source: "播客音频", Stage: "写入失败", Status: "failed", Dependency: "磁盘", Code: "DL-WRITE"},
		{ID: "o", Kind: "other", Source: "本地播放", Stage: "失败", Status: "failed"},
	}
	summary := a.diagDownloadSummary(ops)
	if len(summary) == 0 || strings.Contains(strings.Join(summary, "\n"), "本地播放") {
		t.Fatalf("download summary included a non-download operation: %v", summary)
	}
	if got := a.diagDownloadSummary([]diagOp{ops[1]}); len(got) != 0 {
		t.Fatalf("non-download summary = %v, want empty", got)
	}

	recovered := diagOp{
		ID: "r", Kind: "download", Stage: "收到数据", Status: "ok", At: time.Now(),
		Trail: []diagTrailStep{
			{Stage: "写入失败", Status: "failed", Code: "DL-WRITE", At: time.Now().Add(-2 * time.Second)},
			{Stage: "收到数据", Status: "ok", At: time.Now()},
		},
	}
	_, normal, abnormal, code := diagOpMetadata(recovered)
	if abnormal != "没有未恢复的异常步骤" {
		t.Fatalf("recovered op still reports an abnormal step: %q", abnormal)
	}
	if normal == "" || normal == "未确认" {
		t.Fatalf("recovered op lost its last normal step: %q", normal)
	}
	if code != "DL-WRITE" {
		t.Fatalf("recovered op lost the earlier code: %q", code)
	}

	failed := recovered
	failed.Status = "failed"
	failed.Trail = recovered.Trail[:1]
	_, _, abnormal, _ = diagOpMetadata(failed)
	if !strings.Contains(abnormal, "写入失败") {
		t.Fatalf("unresolved failure was hidden: %q", abnormal)
	}

	write := ops[0]
	hint := diagCardHint(&write, false, false, 1)
	if !strings.Contains(hint, "素材保存目录") || !strings.Contains(hint, "权限") {
		t.Fatalf("write failure hint does not check directory permission: %q", hint)
	}
}
