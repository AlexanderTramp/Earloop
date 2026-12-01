package desktop

import "testing"

func TestWorkerUpdatesStopWhenAppCloses(t *testing.T) {
	a := &app{}
	updates := 0
	a.post(func() { updates++ })
	a.closed = true
	a.post(func() { updates++ })
	report := a.progressReporter(func(string) { updates++ })
	report("finished")
	if updates != 1 {
		t.Fatalf("closed apps must ignore queued and progress updates: got %d", updates)
	}
}

func TestProgressReporterKeepsStageChanges(t *testing.T) {
	a := &app{}
	var updates []string
	report := a.progressReporter(func(text string) { updates = append(updates, text) })
	report("正在下载视频 99.0%")
	report("正在下载视频 100.0%")
	report("正在合并视频和音频…")
	if updates[len(updates)-1] != "正在合并视频和音频…" {
		t.Fatalf("throttling must not hide the next stage: %v", updates)
	}
}
