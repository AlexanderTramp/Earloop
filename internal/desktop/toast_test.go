package desktop

import (
	"testing"
	"time"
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
