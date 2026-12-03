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
			a := focusTransportApp(t)
			a.exitFocus()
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
