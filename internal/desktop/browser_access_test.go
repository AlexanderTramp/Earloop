package desktop

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"earloop/internal/source"
)

const filesAndFoldersURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_FilesAndFolders"

// chromeAccessGuide is what the source package says when macOS keeps Earloop
// out of Chrome's data.
const chromeAccessGuide = "无法读取 Chrome 登录状态。请在「系统设置 → 隐私与安全性 → 文件与文件夹 → Earloop」允许访问 Google Chrome 数据，然后重试。"

// assertShownWhole fails when the text element showing text is cut: a line
// clamp leaves fewer lines than the text needs at the element's width. The
// estimate counts a CJK character as a full em and any other as half, a floor
// of the real width, so only a real clamp fails.
func assertShownWhole(t *testing.T, tt *ui.Tester, text string, fontSize, lineHeight float32) ui.Rect {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("%q is not shown whole: %v", text, tt.Texts())
	}
	var em float64
	for _, ch := range text {
		if ch > 0x2E80 {
			em++
		} else {
			em += .5
		}
	}
	need := math.Ceil(em * float64(fontSize) / float64(r.W))
	shown := math.Round(float64(r.H / (fontSize * lineHeight)))
	if shown < need {
		t.Fatalf("%q is cut: %.0f of at least %.0f lines in %.0f×%.0f", text, shown, need, r.W, r.H)
	}
	return r
}

// assertOpensFilesAndFolders clicks the button named label and expects the
// one link to the Files and Folders pane, with nothing else changed.
func assertOpensFilesAndFolders(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v: %v", label, err, tt.Texts())
	}
	tt.Frame()
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != filesAndFoldersURL {
		t.Fatalf("%q opened %v, want %s", label, urls, filesAndFoldersURL)
	}
}

func TestSettingsLinkIgnoresTheSystemSettingsPath(t *testing.T) {
	for _, text := range []string{
		chromeAccessGuide,
		"请在「系统设置 → 转写与工具」查看",
	} {
		if tab, name, ok := settingsLink(text); ok {
			t.Errorf("settingsLink(%q) = %v %q: a macOS path is not a page of this app", text, tab, name)
		}
	}
	if _, name, ok := settingsLink("先看「系统设置 → 隐私与安全性」，再到「设置 → 转写与工具」"); !ok || name != "转写与工具" {
		t.Errorf("the app's own pointer after a system path still counts: %q %v", name, ok)
	}
	if !source.IsBrowserAccessGuide(chromeAccessGuide) || source.IsBrowserAccessGuide("网络连接已断开") {
		t.Error("only the recovery guide is shown whole")
	}
}

func TestToastShowsTheBrowserAccessGuideWhole(t *testing.T) {
	title := "2730 - Should You Still Learn English When Machines Translate Everything For You Now? 一档很长的中文节目标题，讲述机器翻译时代还要不要继续学英语"
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, isError := range []bool{true, false} {
			a := newImportTestApp(t, podcastServer(t))
			msg := fmt.Sprintf("准备《%s》失败：%s", title, chromeAccessGuide)
			if isError {
				a.err = msg
			} else {
				a.notice = msg
			}
			tt := newTester(a, size[0], size[1])
			tt.Frame()
			r := assertShownWhole(t, tt, msg, fontSmall, lineHeight)
			if r.X < 0 || r.Y < 0 || r.X+r.W > float32(size[0]) || r.Y+r.H > float32(size[1]) {
				t.Fatalf("%v error=%v: the toast leaves the window: %+v", size, isError, r)
			}
			if tt.HasText("前往") || tt.HasText("登录 YouTube") {
				t.Fatalf("%v error=%v: a system path is not an app page or a sign-in: %v", size, isError, tt.Texts())
			}
			saveScreenshot(t, tt, fmt.Sprintf("toast-browser-access-%v", isError), size)
			assertOpensFilesAndFolders(t, tt, "打开系统设置")
			if a.page == pageSettings || !tt.HasText("文件与文件夹 → Earloop") {
				t.Fatalf("%v error=%v: the steps stay on the card and the app stays on its page", size, isError)
			}
		}
	}
	a := newImportTestApp(t, podcastServer(t))
	a.err = "准备《" + title + "》失败：" + strings.Repeat("网络连接已断开，", 12)
	tt := newTester(a, 1120, 760)
	tt.Frame()
	if r, ok := tt.Find(a.err); !ok || r.H > 3*fontSmall*lineHeight+1 {
		t.Fatalf("another long error keeps its three lines: %+v %v", r, ok)
	}
}

func TestTaskCentreShowsTheBrowserAccessGuideWholeInTheNarrowPanel(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, show, item := episodeApp(t)
		job := &importJob{show: show, item: item, running: true, cancel: func() {}}
		a.jobs = []*importJob{job}
		a.finishJob(job, outcome{}, errors.New(chromeAccessGuide))
		a.err = ""
		tt := newTester(a, size[0], size[1])
		studyClick(t, tt, "后台任务，1 项")
		for _, want := range []string{"允许访问 Google Chrome 数据", "文件与文件夹 → Earloop", "然后重试"} {
			if !tt.HasText(want) {
				t.Fatalf("%v: the panel lacks %q: %v", size, want, tt.Texts())
			}
		}
		r := assertShownWhole(t, tt, chromeAccessGuide, fontCaption, 1.2)
		if r.W > taskPanelWidth || r.H < 2*fontCaption {
			t.Fatalf("%v: the guide wraps inside the %v px panel: %+v", size, taskPanelWidth, r)
		}
		if tt.HasText("登录 YouTube") {
			t.Fatalf("%v: a browser permission is not a YouTube sign-in: %v", size, tt.Texts())
		}
		if _, ok := tt.Find("重试下载 " + item.Title); !ok {
			if _, ok := tt.AccessByRole(ui.RoleButton, "重试下载 "+item.Title); !ok {
				t.Fatalf("%v: the guide ends in a retry", size)
			}
		}
		saveScreenshot(t, tt, "tasks-browser-access", size)
		assertOpensFilesAndFolders(t, tt, "打开系统设置")
	}
}

func TestOtherTaskDetailsStayOnOneLine(t *testing.T) {
	a, show, item := episodeApp(t)
	job := &importJob{show: show, item: item, running: true, cancel: func() {}}
	a.jobs = []*importJob{job}
	long := strings.Repeat("网络连接已断开，", 12)
	a.finishJob(job, outcome{}, errors.New(long))
	a.err = ""
	tt := newTester(a, 1120, 760)
	studyClick(t, tt, "后台任务，1 项")
	if r, ok := tt.Find(long); !ok || r.H > 2*fontCaption*1.6 {
		t.Fatalf("an ordinary failure keeps its single line: %+v %v", r, ok)
	}
}

func TestOpeningPageShowsTheBrowserAccessGuideWhole(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a, show, item := episodeApp(t)
		job := &importJob{show: show, item: item, running: true, cancel: func() {}, open: true}
		a.jobs = []*importJob{job}
		a.opening = &opening{show: show, item: item, page: pageStudy}
		a.page = pageStudy
		a.finishJob(job, outcome{}, errors.New(chromeAccessGuide))
		a.err = ""
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		assertShownWhole(t, tt, "下载失败："+chromeAccessGuide, fontTitle, 1.2)
		if _, ok := tt.AccessByRole(ui.RoleButton, "重试"); !ok {
			t.Fatalf("%v: the failure page keeps its retry: %v", size, tt.Texts())
		}
		if tt.HasText("登录 YouTube") {
			t.Fatalf("%v: no YouTube sign-in is offered: %v", size, tt.Texts())
		}
		saveScreenshot(t, tt, "opening-browser-access", size)
		assertOpensFilesAndFolders(t, tt, "打开系统设置")
		if _, ok := tt.AccessByRole(ui.RoleButton, "重试"); !ok {
			t.Fatalf("%v: opening the settings keeps the retry", size)
		}
	}
}

func TestPictureFailureWithBrowserAccessGuideIsShownWholeInTheTaskCentre(t *testing.T) {
	a := studyApp(t)
	id := a.item().Episode.ID
	a.noteFailure(failureKey{taskMedia, id}, "视频画面（仍可听音频）："+chromeAccessGuide, func() {})
	a.tasksOpen = true
	tt := newTester(a, 1120, 760)
	tt.Frame()
	assertShownWhole(t, tt, "视频画面（仍可听音频）："+chromeAccessGuide, fontCaption, 1.2)
	if tt.HasText("登录 YouTube") {
		t.Fatalf("a browser permission is not a YouTube sign-in: %v", tt.Texts())
	}
}

func TestOrdinaryFailuresHaveNoSystemSettingsButton(t *testing.T) {
	a, show, item := episodeApp(t)
	job := &importJob{show: show, item: item, running: true, cancel: func() {}, open: true}
	a.jobs = []*importJob{job}
	a.opening = &opening{show: show, item: item, page: pageStudy}
	a.page = pageStudy
	a.finishJob(job, outcome{}, errors.New("网络连接已断开"))
	tt := newTester(a, 1120, 760)
	tt.Frame()
	if tt.HasText("打开系统设置") {
		t.Fatalf("the failure page offers the system settings for an ordinary error: %v", tt.Texts())
	}
	a.page = pageHome
	a.opening = nil
	tt = newTester(a, 1120, 760)
	studyClick(t, tt, "后台任务，1 项")
	if tt.HasText("打开系统设置") {
		t.Fatalf("the task centre offers the system settings for an ordinary error: %v", tt.Texts())
	}
}

// fakeReset replaces the reset of the system grants and records the browsers
// it was asked for. The real one changes the machine's permissions.
func fakeReset(t *testing.T, fail error) *[]string {
	t.Helper()
	var browsers []string
	prev := resetBrowserAccess
	resetBrowserAccess = func(_ context.Context, browser string) error {
		browsers = append(browsers, browser)
		return fail
	}
	t.Cleanup(func() { resetBrowserAccess = prev })
	return &browsers
}

func TestOpeningTheSystemPaneClearsThisAppsStaleGrantsFirst(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		browsers := fakeReset(t, nil)
		a := newImportTestApp(t, podcastServer(t))
		a.prefs.Browser = "chrome"
		msg := "准备《Talk About Your Memories in English | Comprehensible Input》失败：" + chromeAccessGuide
		a.err = msg
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		if tt.HasText("重置授权") {
			t.Fatalf("%v: the reset has no button of its own: %v", size, tt.Texts())
		}
		studyClick(t, tt, "打开系统设置")
		tt.Frame()
		if len(*browsers) != 1 || (*browsers)[0] != "chrome" {
			t.Fatalf("%v: the grants of the chosen browser are cleared once: %v", size, *browsers)
		}
		if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != filesAndFoldersURL {
			t.Fatalf("%v: the pane opens after the reset: %v", size, urls)
		}
		if a.err != msg || a.accessResetting {
			t.Fatalf("%v: the steps stay on screen: err=%q resetting=%v", size, a.err, a.accessResetting)
		}
	}
}

func TestAFailedResetStillOpensTheSystemPane(t *testing.T) {
	fakeReset(t, errors.New("tccutil 失败"))
	a := newImportTestApp(t, podcastServer(t))
	a.err = chromeAccessGuide
	tt := newTester(a, 1120, 760)
	tt.Frame()
	studyClick(t, tt, "打开系统设置")
	tt.Frame()
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != filesAndFoldersURL || a.err != chromeAccessGuide || a.accessResetting {
		t.Fatalf("the learner can still turn the switch on by hand: %v err=%q", urls, a.err)
	}
}

func TestOpeningFromTheTaskCentreAndTheFailurePageResetsToo(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		browsers := fakeReset(t, nil)
		a, show, item := episodeApp(t)
		a.prefs.Browser = "edge"
		job := &importJob{show: show, item: item, running: true, cancel: func() {}, open: true}
		a.jobs = []*importJob{job}
		a.opening = &opening{show: show, item: item, page: pageStudy}
		a.page = pageStudy
		a.finishJob(job, outcome{}, errors.New(chromeAccessGuide))
		a.err = ""
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		studyClick(t, tt, "打开系统设置")
		tt.Frame()
		if len(*browsers) != 1 || (*browsers)[0] != "edge" || len(tt.OpenedURLs()) != 1 {
			t.Fatalf("%v: failure page: %v %v", size, *browsers, tt.OpenedURLs())
		}
		if a.failureOf(downloadKey(show.ID, item.GUID)) == nil {
			t.Fatalf("%v: the failure stays until the learner retries", size)
		}
		a.page, a.opening = pageHome, nil
		tt = newTester(a, size[0], size[1])
		studyClick(t, tt, "后台任务，1 项")
		studyClick(t, tt, "打开系统设置")
		tt.Frame()
		if len(*browsers) != 2 || len(tt.OpenedURLs()) != 1 {
			t.Fatalf("%v: task centre: %v %v", size, *browsers, tt.OpenedURLs())
		}
	}
}

func TestOrdinaryErrorsNeverResetGrants(t *testing.T) {
	browsers := fakeReset(t, nil)
	a := newImportTestApp(t, podcastServer(t))
	a.err = "网络连接已断开"
	tt := newTester(a, 1120, 760)
	tt.Frame()
	if tt.HasText("重置授权") || tt.HasText("打开系统设置") || len(*browsers) != 0 {
		t.Fatalf("an ordinary error has neither: %v", tt.Texts())
	}
}
