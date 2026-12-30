package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNoticeFadesButErrorStays(t *testing.T) {
	a := &app{}
	start := time.Unix(1000, 0)
	a.notice, a.err = "已导入", "导入失败"
	a.expireNotice(start)
	if a.notice == "" {
		t.Fatal("a notice just shown must still be there")
	}
	a.expireNotice(start.Add(noticeLife - time.Second))
	if a.notice == "" {
		t.Fatal("a notice must stay for its whole life")
	}
	a.expireNotice(start.Add(noticeLife))
	if a.notice != "" {
		t.Fatal("a notice must go after its life")
	}
	if a.err == "" {
		t.Fatal("an error stays until it is closed")
	}
}

func TestNewNoticeGetsItsOwnClock(t *testing.T) {
	a := &app{}
	start := time.Unix(1000, 0)
	a.notice = "first"
	a.expireNotice(start)
	a.notice = "second"
	a.expireNotice(start.Add(noticeLife - time.Second))
	a.expireNotice(start.Add(noticeLife))
	if a.notice != "second" {
		t.Fatalf("the second notice began a second ago, got %q", a.notice)
	}
}

func TestLongURLErrorKeepsCloseButtonReachable(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := studyApp(t)
			a.err = "准备《Prophet and loss》失败：Get \"https://sphinx.acast.com/p/open/s/abc/media.mp3?tk=" + strings.Repeat("eyJ0", 200) + "\": EOF"
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.Frame()
			btn, ok := tt.Find("关闭")
			if !ok || btn.X < 0 || btn.X+btn.W > float32(size[0]) {
				t.Fatalf("the close button must stay inside the window: %+v ok=%v", btn, ok)
			}
			if err := tt.Click("关闭"); err != nil {
				t.Fatal(err)
			}
			if a.err != "" {
				t.Fatal("closing must clear the error")
			}
		})
	}
}

func TestToastTextDropsURLQuery(t *testing.T) {
	got := toastText("失败：Get \"https://a.com/m.mp3?tk=secret\": EOF")
	if strings.Contains(got, "secret") || !strings.Contains(got, "https://a.com/m.mp3") {
		t.Fatalf("the query must go, the path stay: %q", got)
	}
}

func TestSettingsLinkNamesTheFirstRealPage(t *testing.T) {
	for _, tc := range []struct {
		text string
		tab  settingsTab
		name string
		ok   bool
	}{
		{"请在「设置 → 订阅与平台 → YouTube 登录状态」点「在应用内登录 YouTube」后重试", settingsSources, "订阅与平台", true},
		{"离线翻译的模型还没有下载好。可以在「设置 → AI 与模型」下载（约 1.3 GB），或选择已配置的翻译模型。", settingsAI, "AI 与模型", true},
		{"请在「设置 → AI 与模型」配置字幕翻译模型：不可用", settingsAI, "AI 与模型", true},
		{"请在「设置 → 不存在的页面」查看", 0, "", false},
		{"导入失败", 0, "", false},
		{"无法读取 Chrome 登录状态。请在「系统设置 → 隐私与安全性 → 文件与文件夹 → Earloop」允许访问 Google Chrome 数据，然后重试。", 0, "", false},
	} {
		tab, name, ok := settingsLink(tc.text)
		if tab != tc.tab || name != tc.name || ok != tc.ok {
			t.Errorf("settingsLink(%q) = %v %q %v", tc.text, tab, name, ok)
		}
	}
}

// TestToastOffersToOpenTheSettingsItNames guards the jump in a message that
// points to a settings page: the button opens that page, the toast goes, and
// a message without a pointer has no such button.
func TestToastOffersToOpenTheSettingsItNames(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, isError := range []bool{true, false} {
			a := newImportTestApp(t, podcastServer(t))
			msg := "准备《2730 - Should You Still Learn English?》失败：YouTube 要求验证身份。请在「设置 → 订阅与平台 → YouTube 登录状态」点「在应用内登录 YouTube」后重试"
			if isError {
				a.err = msg
			} else {
				a.notice = msg
			}
			tt := newTester(a, size[0], size[1])
			tt.Frame()
			link, ok := tt.Find("前往订阅与平台")
			closeButton, ok2 := tt.Find(map[bool]string{true: "关闭", false: "知道了"}[isError])
			if !ok || !ok2 || link.X+link.W > closeButton.X || link.H > 40 {
				t.Fatalf("%v error=%v: the link sits left of the close button: %+v %+v", size, isError, link, closeButton)
			}
			saveScreenshot(t, tt, fmt.Sprintf("toast-link-%v", isError), size)
			if err := tt.Click("前往订阅与平台"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.page != pageSettings || a.settingsTab != settingsSources || a.err != "" || a.notice != "" {
				t.Fatalf("%v error=%v: page=%v tab=%v err=%q notice=%q", size, isError, a.page, a.settingsTab, a.err, a.notice)
			}
			if tt.HasText("前往订阅与平台") {
				t.Fatalf("%v error=%v: the toast stays after the jump", size, isError)
			}
		}
	}
	a := newImportTestApp(t, podcastServer(t))
	a.err = "导入失败"
	tt := newTester(a, 1120, 760)
	tt.Frame()
	if tt.HasText("前往") {
		t.Fatal("a message without a settings pointer has no jump button")
	}
}
