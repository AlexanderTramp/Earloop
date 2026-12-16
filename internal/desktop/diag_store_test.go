package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func diagTestApp(t *testing.T, at *time.Time) *app {
	t.Helper()
	a := &app{dataDir: t.TempDir(), bookmarks: map[string]bool{}}
	a.diag.now = func() time.Time { return *at }
	t.Cleanup(a.diagFlush)
	return a
}

func TestDiagStartStepAndHistory(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	a := diagTestApp(t, &now)

	id := a.diagStart("play", "本地播放")
	if id == "" {
		t.Fatal("diagStart returned an empty ID")
	}
	history := a.diagHistory()
	if len(history) != 1 {
		t.Fatalf("history has %d entries, want 1", len(history))
	}
	op := history[0]
	if op.ID != id || op.Kind != "play" || op.Source != "本地播放" || op.Stage != "已点击" || op.Status != "running" {
		t.Fatalf("unexpected initial operation: %+v", op)
	}
	if op.Previous {
		t.Fatal("an operation of this run must not be marked Previous")
	}
	if !op.Start.Equal(now) || !op.At.Equal(now) {
		t.Fatalf("start or at not taken from the clock: %v %v", op.Start, op.At)
	}

	now = now.Add(2 * time.Second)
	a.diagStep(id, "已开始播放", "ok", "PLAY-AUDIO", "媒体工具", "")
	history = a.diagHistory()
	if len(history) != 1 {
		t.Fatalf("diagStep added an extra entry: %d", len(history))
	}
	op = history[0]
	if op.ID != id || op.Stage != "已开始播放" || op.Status != "ok" || op.Code != "PLAY-AUDIO" || op.Dependency != "媒体工具" {
		t.Fatalf("step changed the operation: %+v", op)
	}
	if !op.Start.Equal(now.Add(-2*time.Second)) || !op.At.Equal(now) {
		t.Fatalf("step moved Start or missed At: start %v at %v now %v", op.Start, op.At, now)
	}

	a.diagStep(id, "已完成", "ok", "", "", "")
	if got := a.diagHistory()[0].Code; got != "" {
		t.Fatalf("code after recovery = %q, want empty", got)
	}

	now = now.Add(time.Second)
	second := a.diagStart("download", "播客音频")
	if second == id {
		t.Fatal("diagStart reused an ID")
	}
	history = a.diagHistory()
	if len(history) != 2 || history[0].ID != second || history[1].ID != id {
		t.Fatalf("history is not newest first: %+v", history)
	}

	// Unknown IDs and invalid statuses do not invent or corrupt operations.
	before := a.diagHistory()
	a.diagStep("op-missing", "已完成", "ok", "", "", "")
	a.diagStep(second, "已完成", "bogus", "", "", "")
	if got := a.diagHistory(); len(got) != len(before) || got[0].Status != "running" {
		t.Fatalf("invalid step changed history: %+v", got)
	}
}

func TestDiagWhitelistDropsPrivateText(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	a := diagTestApp(t, &now)

	id := a.diagStart("play", "/Users/momo/private/title.mp4?token=secret")
	a.diagStep(id, "读取 /Users/momo/private/a.srt", "failed", "bad code with spaces", "/etc/passwd", "../parent")
	op := a.diagHistory()[0]
	if op.Kind != "play" || op.Source != "其他" || op.Stage != "未知" || op.Dependency != "" || op.Code != "" || op.Parent != "" {
		t.Fatalf("private text survived whitelist: %+v", op)
	}
	if got := a.diagStart("unknown-kind", "unknown-source"); got == "" {
		t.Fatal("defaulted start must still return an ID")
	}
	op = a.diagHistory()[0]
	if op.Kind != "other" || op.Source != "其他" {
		t.Fatalf("defaults = %+v", op)
	}

	// Stage/source/dependency/code positives stay intact.
	a.diagStep(id, "保存文件", "failed", "DL-WRITE", "磁盘", id)
	op = a.diagHistory()[1]
	if op.Stage != "保存文件" || op.Status != "failed" || op.Code != "DL-WRITE" || op.Dependency != "磁盘" {
		t.Fatalf("valid preset changed: %+v", op)
	}
	if op.Parent == id {
		t.Fatal("an operation must not be its own parent")
	}

	a.diagFlush()
	data, err := os.ReadFile(diagStorePath(a.dataDir))
	if err != nil {
		t.Fatalf("read journal: %v", err)
	}
	text := string(data)
	for _, secret := range []string{"momo", "private", "token", "secret", "etc/passwd", "reading"} {
		if strings.Contains(strings.ToLower(text), secret) {
			t.Fatalf("journal leaked %q:\n%s", secret, text)
		}
	}
}

func TestDiagRetentionCapAndClear(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	a := diagTestApp(t, &now)
	var ids []string
	for i := 0; i < diagMaxOps+5; i++ {
		ids = append(ids, a.diagStart("sub", "字幕"))
	}
	history := a.diagHistory()
	if len(history) != diagMaxOps {
		t.Fatalf("history has %d entries, want cap %d", len(history), diagMaxOps)
	}
	if history[0].ID != ids[len(ids)-1] {
		t.Fatal("cap did not keep the newest operations first")
	}

	now = now.Add(diagRetention + time.Minute)
	if got := a.diagHistory(); len(got) != 0 {
		t.Fatalf("expired operations remain: %d", len(got))
	}
	a.diagFlush()
	if _, err := os.Stat(diagStorePath(a.dataDir)); !os.IsNotExist(err) {
		t.Fatalf("expired journal file still exists: %v", err)
	}

	a2 := diagTestApp(t, &now)
	a2.diagStart("play", "本地播放")
	a2.diagStart("download", "播客音频")
	a2.diagFlush()
	path := diagStorePath(a2.dataDir)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("journal not saved: %v", err)
	}
	a2.diagClear()
	if got := a2.diagHistory(); len(got) != 0 {
		t.Fatalf("clear left %d entries", len(got))
	}
	a2.diagFlush()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("clear left journal file: %v", err)
	}
	if got := a2.diagHistory(); len(got) != 0 {
		t.Fatalf("cleared journal reappeared: %+v", got)
	}
}

func TestDiagRestartAndCorruptLines(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	dir := t.TempDir()
	a := &app{dataDir: dir, bookmarks: map[string]bool{}}
	a.diag.now = func() time.Time { return now }
	t.Cleanup(a.diagFlush)
	id := a.diagStart("download", "播客音频")
	now = now.Add(3 * time.Second)
	a.diagStep(id, "下载中", "waiting", "DL-NET", "网络", "")
	a.diagStart("play", "本地播放")
	a.diagFlush()

	path := diagStorePath(dir)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatalf("open journal: %v", err)
	}
	old := diagOp{ID: "op-old", Kind: "play", Source: "本地播放", Stage: "已点击", Status: "ok", Start: now.Add(-diagRetention - time.Hour), At: now.Add(-diagRetention - time.Hour), Previous: true}
	oldLine, _ := json.Marshal(old)
	_, _ = f.WriteString("{broken line\n" + string(oldLine) + "\n")
	_ = f.Close()

	now = now.Add(time.Minute)
	restart := &app{dataDir: dir, bookmarks: map[string]bool{}}
	restart.diag.now = func() time.Time { return now }
	t.Cleanup(restart.diagFlush)
	if replay, ok := restart.diagReplay(); ok || len(replay) != 0 {
		t.Fatalf("restart exposed a window replay: %+v %v", replay, ok)
	}
	history := restart.diagHistory()
	if len(history) != 2 {
		t.Fatalf("restart loaded %d entries, want 2: %+v", len(history), history)
	}
	for _, op := range history {
		if !op.Previous {
			t.Fatalf("restored operation not marked Previous: %+v", op)
		}
	}
	if history[1].ID != id || history[1].Stage != "下载中" || history[1].Status != "waiting" || history[1].Code != "DL-NET" || history[1].Dependency != "网络" {
		t.Fatalf("restored fields differ: %+v", history[1])
	}
	if history[1].Start.Equal(history[1].At) {
		t.Fatal("restored Start and At collapsed")
	}
	if len(history[1].Trail) != 2 || history[1].Trail[0].Stage != "已点击" || history[1].Trail[1].Stage != "下载中" {
		t.Fatalf("restored trail differs: %+v", history[1].Trail)
	}

	// A new step in the new run clears the Previous mark.
	restart.diagStep(id, "已完成", "ok", "", "", "")
	got := restart.diagHistory()[1]
	if got.Previous || got.Status != "ok" {
		t.Fatalf("new step did not clear Previous: %+v", got)
	}
	if len(got.Trail) != 3 || got.Trail[2].Stage != "已完成" || got.Trail[2].Status != "ok" {
		t.Fatalf("new step did not extend trail: %+v", got.Trail)
	}
	restart.diagFlush()
}

func TestDiagRecord60Window(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	a := diagTestApp(t, &now)
	if a.diagRecording() {
		t.Fatal("recording before diagRecord60")
	}
	a.diagRecord60()
	if !a.diagRecording() {
		t.Fatal("not recording right after diagRecord60")
	}
	now = now.Add(59 * time.Second)
	if !a.diagRecording() {
		t.Fatal("recording stopped before 60 seconds")
	}
	now = now.Add(2 * time.Second)
	if a.diagRecording() {
		t.Fatal("recording outlived 60 seconds")
	}

	now = now.Add(time.Minute)
	a.diagRecord60()
	a.diagStop()
	if a.diagRecording() {
		t.Fatal("diagStop did not end recording")
	}
}

func TestDiagAsyncOrderedSaves(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	a := diagTestApp(t, &now)

	var wg sync.WaitGroup
	ids := make([]string, 12)
	for i := range ids {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ids[i] = a.diagStart("play", "本地播放")
		}(i)
	}
	wg.Wait()
	for _, id := range ids {
		a.diagStep(id, "已完成", "ok", "PLAY-AUDIO", "媒体工具", "")
	}
	a.diagFlush()
	history := a.diagHistory()
	if len(history) != len(ids) {
		t.Fatalf("history has %d entries, want %d", len(history), len(ids))
	}
	data, err := os.ReadFile(diagStorePath(a.dataDir))
	if err != nil {
		t.Fatalf("read journal: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != len(ids) {
		t.Fatalf("journal has %d lines, want %d", len(lines), len(ids))
	}
	seen := map[string]bool{}
	for _, line := range lines {
		var op diagOp
		if err := json.Unmarshal([]byte(line), &op); err != nil {
			t.Fatalf("invalid journal line %q: %v", line, err)
		}
		if op.Stage != "已完成" || op.Status != "ok" || op.Code != "PLAY-AUDIO" {
			t.Fatalf("stale snapshot written: %+v", op)
		}
		seen[op.ID] = true
	}
	if len(seen) != len(ids) {
		t.Fatalf("journal has %d distinct IDs, want %d", len(seen), len(ids))
	}

	// Clear racing with pending saves ends empty on disk and in memory.
	for i := 0; i < 20; i++ {
		a.diagStart("download", "播客音频")
	}
	a.diagClear()
	a.diagFlush()
	if _, err := os.Stat(diagStorePath(a.dataDir)); !os.IsNotExist(err) {
		t.Fatalf("pending save overwrote clear: %v", err)
	}
	if got := a.diagHistory(); len(got) != 0 {
		t.Fatalf("history after clear: %+v", got)
	}
}

func TestDiagCodeExactWhitelist(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	a := diagTestApp(t, &now)
	valid := []string{
		"PLAY-OPEN", "PLAY-AUDIO", "PLAY-FAIL",
		"SUB-FAIL", "SUB-CPU", "SUB-PAUSED", "TR-FAIL",
		"DL-COMP", "DL-DISK", "DL-NET", "DL-AUTH", "DL-PARSE", "DL-FAIL", "DL-WRITE",
	}
	id := a.diagStart("download", "播客音频")
	for _, code := range valid {
		a.diagStep(id, "失败", "failed", code, "", "")
		if got := a.diagHistory()[0].Code; got != code {
			t.Fatalf("whitelisted code %q washed to %q", code, got)
		}
	}
	for _, bad := range []string{"SECRET", "MYGOAIKEY", "play-audio", "PLAY AUDIO", "PLAY-OK", "DL-WAIT", "1234567890"} {
		a.diagStep(id, "失败", "failed", bad, "", "")
		if got := a.diagHistory()[0].Code; got != "" {
			t.Fatalf("non-whitelisted code %q survived as %q", bad, got)
		}
	}
}

func TestDiagStepTrailBoundedDedupAndCopy(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	a := diagTestApp(t, &now)
	id := a.diagStart("play", "本地播放")
	if got := a.diagHistory()[0].Trail; len(got) != 1 || got[0].Stage != "已点击" {
		t.Fatalf("initial trail = %+v", got)
	}

	// Consecutive identical steps collapse into one entry.
	for i := 0; i < 3; i++ {
		a.diagStep(id, "已点击", "running", "", "", "")
	}
	if got := a.diagHistory()[0].Trail; len(got) != 1 {
		t.Fatalf("consecutive duplicates were stored: %+v", got)
	}

	steps := []struct{ stage, status, code string }{
		{"已请求播放", "waiting", ""},
		{"已开始播放", "ok", "PLAY-AUDIO"},
		{"已暂停", "ok", ""},
		{"已请求播放", "waiting", ""},
		{"已开始播放", "ok", "PLAY-AUDIO"},
		{"已暂停", "ok", ""},
		{"已开始播放", "ok", "PLAY-AUDIO"},
		{"已暂停", "ok", ""},
	}
	for _, step := range steps {
		now = now.Add(time.Second)
		a.diagStep(id, step.stage, step.status, step.code, "", "")
	}
	op := a.diagHistory()[0]
	if len(op.Trail) != diagMaxTrail {
		t.Fatalf("trail has %d entries, want cap %d: %+v", len(op.Trail), diagMaxTrail, op.Trail)
	}
	if op.Trail[len(op.Trail)-1].Stage != "已暂停" || op.Trail[len(op.Trail)-1].Status != "ok" {
		t.Fatalf("trail cap dropped the newest step: %+v", op.Trail)
	}
	for _, entry := range op.Trail {
		if entry.Stage == "" || entry.Status == "" || entry.At.IsZero() {
			t.Fatalf("trail entry incomplete: %+v", entry)
		}
	}

	// History hands out independent copies of the trail.
	wantFirst := a.diagHistory()[0].Trail[0].Stage
	op.Trail[0].Stage = "失败"
	if got := a.diagHistory()[0].Trail[0].Stage; got != wantFirst {
		t.Fatalf("mutating history altered the stored trail: %q != %q", got, wantFirst)
	}
}

func TestDiagTrailFormatting(t *testing.T) {
	if got := diagTrail(diagOp{}); got != "" {
		t.Fatalf("empty trail = %q, want empty", got)
	}
	start := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	op := diagOp{
		ID: "op-1", Kind: "download", Source: "播客音频",
		Stage: "已完成", Status: "ok",
		Start: start, At: start.Add(8 * time.Second),
		Trail: []diagTrailStep{
			{Stage: "已点击", Status: "running", At: start},
			{Stage: "已请求播放", Status: "waiting", At: start.Add(2 * time.Second)},
			{Stage: "失败", Status: "failed", Code: "DL-DISK", At: start.Add(5 * time.Second)},
			{Stage: "已完成", Status: "ok", At: start.Add(8 * time.Second)},
		},
	}
	text := diagTrail(op)
	for _, want := range []string{"已点击", "已请求播放", "2 秒", "失败（DL-DISK）", "已完成", "共 8 秒", "已恢复"} {
		if !strings.Contains(text, want) {
			t.Fatalf("trail %q missing %q", text, want)
		}
	}
	if strings.Contains(text, " → 已点击 → 已点击") {
		t.Fatalf("trail repeats steps: %q", text)
	}

	op.Stage = "失败"
	op.Status = "failed"
	op.At = start.Add(5 * time.Second)
	op.Trail = op.Trail[:3]
	text = diagTrail(op)
	if !strings.Contains(text, "未恢复") {
		t.Fatalf("unrecovered failure not stated: %q", text)
	}

	// Private text in a caller-built trail is never echoed.
	op.Trail = []diagTrailStep{{Stage: "/Users/alice/secret", Status: "failed", Code: "SECRETTOKEN", At: start}}
	if got := diagTrail(op); got != "" {
		t.Fatalf("unsanitized trail leaked: %q", got)
	}
}

func TestDiagTrailStrictDiskCleaning(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	dir := t.TempDir()
	path := diagStorePath(dir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	start := now.Add(-time.Minute)
	raw := diagOp{
		ID: "op-raw", Kind: "download", Source: "播客音频",
		Stage: "已完成", Status: "ok", Start: start, At: now,
		Trail: []diagTrailStep{
			{Stage: "已点击", Status: "running", Code: "SECRETALPHA", At: start},
			{Stage: "已点击", Status: "running", At: start.Add(time.Second)},
			{Stage: "/Users/alice/private", Status: "failed", At: start.Add(2 * time.Second)},
			{Stage: "失败", Status: "bogus", At: start.Add(3 * time.Second)},
			{Stage: "准备中", Status: "running", At: start.Add(4 * time.Second)},
			{Stage: "正在下载", Status: "running", At: start.Add(5 * time.Second)},
			{Stage: "正在接收", Status: "running", At: start.Add(6 * time.Second)},
			{Stage: "保存文件", Status: "running", At: start.Add(7 * time.Second)},
			{Stage: "处理中", Status: "running", At: start.Add(8 * time.Second)},
			{Stage: "等待中", Status: "waiting", At: start.Add(9 * time.Second)},
			{Stage: "失败", Status: "failed", Code: "DL-NET", At: start.Add(10 * time.Second)},
			{Stage: "等待确认", Status: "waiting", At: start.Add(11 * time.Second)},
			{Stage: "已完成", Status: "ok", At: start.Add(12 * time.Second)},
			{Stage: "已暂停", Status: "ok", At: start.Add(13 * time.Second)},
		},
	}
	line, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(line, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	a := &app{dataDir: dir, bookmarks: map[string]bool{}}
	a.diag.now = func() time.Time { return now }
	t.Cleanup(a.diagFlush)
	history := a.diagHistory()
	if len(history) != 1 {
		t.Fatalf("loaded %d operations, want 1", len(history))
	}
	trail := history[0].Trail
	if len(trail) != diagMaxTrail {
		t.Fatalf("cleaned trail has %d entries, want %d: %+v", len(trail), diagMaxTrail, trail)
	}
	if trail[0].Stage == "已点击" {
		t.Fatalf("oldest entries were not trimmed: %+v", trail)
	}
	for i, entry := range trail {
		if entry.Stage == "" || !diagStages[entry.Stage] {
			t.Fatalf("trail entry %d has unsafe stage: %+v", i, entry)
		}
		if !diagStatuses[entry.Status] {
			t.Fatalf("trail entry %d has unsafe status: %+v", i, entry)
		}
		if entry.Code != "" && !diagCodes[entry.Code] {
			t.Fatalf("trail entry %d has unsafe code: %+v", i, entry)
		}
		if entry.At.IsZero() {
			t.Fatalf("trail entry %d lost time: %+v", i, entry)
		}
		if i > 0 {
			prev := trail[i-1]
			if prev.Stage == entry.Stage && prev.Status == entry.Status && prev.Code == entry.Code {
				t.Fatalf("trail kept consecutive duplicates: %+v", trail)
			}
		}
	}
	if text := diagTrail(history[0]); strings.Contains(text, "alice") || strings.Contains(text, "SECRET") || strings.Contains(text, "private") {
		t.Fatalf("trail text leaked private data: %q", text)
	}

	// The next save rewrites the sanitized line.
	a.diagClear()
	a.diagStart("play", "本地播放")
	a.diagFlush()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"alice", "SECRET", "private", "bogus"} {
		if strings.Contains(string(data), secret) {
			t.Fatalf("journal kept %q after save:\n%s", secret, data)
		}
	}
}

func TestDiagReplayWindowCapturesAndFreezesOnStop(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	a := diagTestApp(t, &now)

	now = now.Add(-10 * time.Second)
	existing := a.diagStart("download", "播客音频")
	now = now.Add(-1 * time.Second)
	idle := a.diagStart("sub", "字幕")
	now = now.Add(11 * time.Second)
	a.diagRecord60()
	if got, opened := a.diagReplay(); !opened || len(got) != 0 {
		t.Fatalf("new window started with old history: %+v opened=%v", got, opened)
	}

	now = now.Add(5 * time.Second)
	inside := a.diagStart("play", "本地播放")
	a.diagStep(existing, "正在下载", "waiting", "DL-NET", "网络", "")
	a.diagStep(inside, "已开始播放", "ok", "PLAY-AUDIO", "媒体工具", "")

	now = now.Add(5 * time.Second)
	a.diagStop()
	if a.diagRecording() {
		t.Fatal("recording still open after diagStop")
	}
	captured, opened := a.diagReplay()
	if !opened || len(captured) != 2 {
		t.Fatalf("captured = %+v, opened = %v", captured, opened)
	}
	if captured[0].ID != inside || captured[0].Stage != "已开始播放" || captured[1].ID != existing || captured[1].Stage != "正在下载" {
		t.Fatalf("captured operations differ: %+v", captured)
	}
	for _, op := range captured {
		if op.ID == idle {
			t.Fatalf("idle old task entered the window without progress: %+v", op)
		}
	}
	if len(captured[1].Trail) != 2 || captured[1].Trail[1].Stage != "正在下载" {
		t.Fatalf("captured trail incomplete: %+v", captured[1].Trail)
	}

	// Ordinary background work continues in the journal after the stop, but
	// the frozen capture must not change.
	now = now.Add(10 * time.Second)
	a.diagStep(existing, "已完成", "ok", "", "", "")
	a.diagStep(inside, "已暂停", "ok", "", "", "")
	late := a.diagStart("sub", "字幕")
	journal := a.diagHistory()
	if len(journal) != 4 || journal[0].ID != late {
		t.Fatalf("journal did not keep updating: %+v", journal)
	}
	foundDone := false
	for _, op := range journal {
		if op.ID == existing && op.Stage == "已完成" {
			foundDone = true
		}
	}
	if !foundDone {
		t.Fatalf("existing operation did not update in journal: %+v", journal)
	}
	after, opened := a.diagReplay()
	if !opened || len(after) != 2 {
		t.Fatalf("replay changed after stop: %+v opened=%v", after, opened)
	}
	for i := range after {
		if after[i].ID == late {
			t.Fatalf("post-stop operation entered frozen replay: %+v", after)
		}
		if after[i].ID == captured[i].ID && after[i].Stage != captured[i].Stage {
			t.Fatalf("frozen replay step changed: %+v -> %+v", captured[i], after[i])
		}
	}
	if after[0].Stage != "已开始播放" || after[1].Stage != "正在下载" {
		t.Fatalf("frozen stages changed: %+v", after)
	}

	// Callers get an independent copy.
	after[1].Stage = "失败"
	again, _ := a.diagReplay()
	if again[1].Stage != "正在下载" {
		t.Fatalf("mutating replay copy changed the capture: %+v", again)
	}
}

func TestDiagReplayWindowExpiresAtDeadline(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	a := diagTestApp(t, &now)
	existing := a.diagStart("download", "播客音频")

	now = now.Add(2 * time.Second)
	a.diagRecord60()
	now = now.Add(8 * time.Second)
	a.diagStep(existing, "正在下载", "waiting", "DL-NET", "网络", "")
	now = now.Add(30 * time.Second)
	a.diagStep(existing, "等待组件", "waiting", "", "共享组件", "")

	// Past the deadline: a background step and a new operation update the
	// journal but must not leak into the expired window.
	now = now.Add(22 * time.Second)
	a.diagStep(existing, "已完成", "ok", "", "", "")
	late := a.diagStart("play", "本地播放")
	if a.diagRecording() {
		t.Fatal("recording outlived its deadline")
	}
	journal := a.diagHistory()
	if len(journal) != 2 || journal[0].ID != late || journal[1].Stage != "已完成" {
		t.Fatalf("journal did not update after deadline: %+v", journal)
	}
	captured, opened := a.diagReplay()
	if !opened || len(captured) != 1 {
		t.Fatalf("expired replay = %+v, opened = %v", captured, opened)
	}
	if captured[0].ID != existing || captured[0].Stage != "等待组件" {
		t.Fatalf("expired capture changed after deadline: %+v", captured)
	}
	if len(captured[0].Trail) != 3 || captured[0].Trail[2].Stage != "等待组件" {
		t.Fatalf("expired trail changed after deadline: %+v", captured[0].Trail)
	}

	a.diagClear()
	if got, ok := a.diagReplay(); ok || len(got) != 0 {
		t.Fatalf("clear left replay %+v opened=%v", got, ok)
	}
	if a.diagRecording() {
		t.Fatal("clear left recording open")
	}
}

func TestDiagReplayWindowHonorsCap(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	a := diagTestApp(t, &now)
	a.diagRecord60()
	var ids []string
	for i := 0; i < diagMaxOps+5; i++ {
		now = now.Add(time.Millisecond)
		ids = append(ids, a.diagStart("play", "本地播放"))
	}
	captured, opened := a.diagReplay()
	if !opened || len(captured) != diagMaxOps {
		t.Fatalf("captured %d entries, want cap %d", len(captured), diagMaxOps)
	}
	if captured[0].ID != ids[len(ids)-1] || captured[len(captured)-1].ID != ids[len(ids)-diagMaxOps] {
		t.Fatalf("cap did not keep newest operations: first %q last %q", captured[0].ID, captured[len(captured)-1].ID)
	}
	a.diagStop()
	now = now.Add(time.Second)
	a.diagStart("play", "本地播放")
	frozen, _ := a.diagReplay()
	if len(frozen) != diagMaxOps || frozen[0].ID != ids[len(ids)-1] {
		t.Fatalf("stopped window changed or lost cap: %d entries", len(frozen))
	}
}

func diagTestEvidence(t *testing.T, code string) diagEvidence {
	t.Helper()
	ev, ok := diagEvidenceFor(code)
	if !ok {
		t.Fatalf("diagEvidenceFor(%q) did not resolve preset evidence", code)
	}
	return ev
}

func diagTestAnyEvidence(t *testing.T) (string, diagEvidence) {
	t.Helper()
	for code, ev := range diagDownloadEvidence {
		if diagEvidenceCodeValid(code) && strings.TrimSpace(ev.Stage) != "" {
			resolved, ok := diagEvidenceFor(code)
			if !ok {
				t.Fatalf("download evidence %q is not reachable", code)
			}
			return code, resolved
		}
	}
	for code, ev := range diagSpeechEvidence {
		if diagEvidenceCodeValid(code) && strings.TrimSpace(ev.Stage) != "" {
			resolved, ok := diagEvidenceFor(code)
			if !ok {
				t.Fatalf("speech evidence %q is not reachable", code)
			}
			return code, resolved
		}
	}
	t.Skip("no preset evidence tables populated yet")
	return "", diagEvidence{}
}

func TestDiagEvidenceTablesWhitelisted(t *testing.T) {
	for _, table := range []map[string]diagEvidence{diagDownloadEvidence, diagSpeechEvidence, diagSubtitleEvidence} {
		for code, ev := range table {
			if code == "" || len(code) > 24 || strings.TrimSpace(code) != code {
				t.Fatalf("evidence code %q violates the compact preset rule", code)
			}
			if !diagEvidenceCodeValid(code) {
				t.Fatalf("evidence code %q is not a valid preset token", code)
			}
			if strings.TrimSpace(ev.Stage) == "" || strings.TrimSpace(ev.Technical) == "" || strings.TrimSpace(ev.Hint) == "" {
				t.Fatalf("evidence %q is incomplete: %+v", code, ev)
			}
			got, ok := diagEvidenceFor(code)
			if !ok || got != ev {
				t.Fatalf("diagEvidenceFor(%q) = %+v, %v; want %+v", code, got, ok, ev)
			}
			if !diagCodes[code] {
				t.Fatalf("evidence code %q was not added to diagCodes", code)
			}
			if !diagStages[strings.TrimSpace(ev.Stage)] {
				t.Fatalf("evidence stage %q for %q was not added to diagStages", ev.Stage, code)
			}
		}
	}
	for _, unknown := range []string{"", "ZZZ-UNKNOWN", "secret-token", "DL-NET/../x", "THIS-CODE-IS-LONGER-THAN-24"} {
		if _, ok := diagEvidenceFor(unknown); ok {
			t.Fatalf("unknown code %q resolved evidence", unknown)
		}
	}
}

func TestDiagEvidenceSourcesRecognized(t *testing.T) {
	for _, source := range []string{"单词朗读", "例句朗读", "短语朗读"} {
		if got := diagCleanSource(source); got != source {
			t.Fatalf("source %q washed to %q", source, got)
		}
	}
	if got := diagCleanSource("/Users/alice/单词朗读?token=x"); got != "其他" {
		t.Fatalf("private source text survived as %q", got)
	}
}

func TestDiagEvidenceTrailPersistenceAndRestartCleaning(t *testing.T) {
	code, ev := diagTestAnyEvidence(t)
	now := time.Date(2026, 12, 16, 9, 42, 17, 0, time.Local)
	dir := t.TempDir()
	a := &app{dataDir: dir, bookmarks: map[string]bool{}}
	a.diag.now = func() time.Time { return now }
	t.Cleanup(a.diagFlush)
	id := a.diagStart("download", "单词朗读")
	now = now.Add(2 * time.Second)
	a.diagStep(id, ev.Stage, "failed", code, "网络", "")
	now = now.Add(time.Second)
	a.diagStep(id, ev.Stage, "failed", "ZZZ-UNKNOWN", "网络", "")
	op := a.diagHistory()[0]
	if op.Code != "" {
		t.Fatalf("unknown code survived in operation: %+v", op)
	}
	if len(op.Trail) != 3 || op.Trail[2].Code != "" || op.Trail[1].Code != code {
		t.Fatalf("unknown trail code was not dropped: %+v", op.Trail)
	}

	// A fresh run with a genuine evidence terminal state persists in the trail
	// and stays readable after restart without storing technical/hint text.
	now = now.Add(time.Second)
	a.diagStep(id, ev.Stage, "failed", code, "网络", "")
	a.diagFlush()
	raw, err := os.ReadFile(diagStorePath(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{ev.Technical, ev.Hint, `"Technical"`, `"technical"`, `"Hint"`, `"hint"`} {
		if private != "" && strings.Contains(string(raw), private) {
			t.Fatalf("journal stored derived evidence field %q:\n%s", private, raw)
		}
	}

	now = now.Add(time.Minute)
	restart := &app{dataDir: dir, bookmarks: map[string]bool{}}
	restart.diag.now = func() time.Time { return now }
	t.Cleanup(restart.diagFlush)
	history := restart.diagHistory()
	if len(history) != 1 {
		t.Fatalf("restart loaded %d operations, want 1", len(history))
	}
	restored := history[0]
	if restored.Source != "单词朗读" || restored.Stage != ev.Stage || restored.Code != code {
		t.Fatalf("restored terminal evidence differs: %+v", restored)
	}
	if len(restored.Trail) == 0 || restored.Trail[len(restored.Trail)-1].Code != code || restored.Trail[len(restored.Trail)-1].Stage != ev.Stage {
		t.Fatalf("evidence trail lost across restart: %+v", restored.Trail)
	}
	if got, ok := diagEvidenceFor(restored.Code); !ok || got != ev {
		t.Fatalf("restored code does not resolve evidence: %+v %v", got, ok)
	}

	// Tampered disk content: arbitrary technical fields and an unknown code are
	// dropped, while a valid preset code and its stage survive the reload.
	path := diagStorePath(dir)
	tampered := map[string]any{
		"id":        "op-tampered",
		"kind":      "download",
		"source":    "例句朗读",
		"stage":     ev.Stage,
		"status":    "failed",
		"code":      "ZZZ-UNKNOWN",
		"technical": "/Users/alice/private/technical?token=secret",
		"hint":      "rm -rf /private/tmp",
		"path":      "/Users/alice/private/file",
		"start":     startISO(now),
		"at":        now.Add(time.Second).Format(time.RFC3339Nano),
		"trail": []map[string]any{{
			"stage":     ev.Stage,
			"status":    "failed",
			"code":      code,
			"technical": "/Users/alice/private/technical",
			"at":        now.Add(time.Second).Format(time.RFC3339Nano),
		}},
	}
	line, err := json.Marshal(tampered)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(line, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Second)
	restart2 := &app{dataDir: dir, bookmarks: map[string]bool{}}
	restart2.diag.now = func() time.Time { return now }
	t.Cleanup(restart2.diagFlush)
	loaded := restart2.diagHistory()
	if len(loaded) != 1 {
		t.Fatalf("tampered journal loaded %d operations, want 1", len(loaded))
	}
	got := loaded[0]
	if got.Code != "" {
		t.Fatalf("unknown top-level code survived: %+v", got)
	}
	if len(got.Trail) != 1 || got.Trail[0].Code != code || got.Trail[0].Stage != ev.Stage {
		t.Fatalf("valid trail evidence was lost: %+v", got.Trail)
	}
	if text := diagTrail(got); strings.Contains(text, "ZZZ-UNKNOWN") || strings.Contains(text, "alice") || strings.Contains(text, "secret") || strings.Contains(text, "rm -rf") {
		t.Fatalf("card trail leaked private or unknown text: %q", text)
	}
	// Any later save rewrites only the sanitized summary.
	restart2.diagStart("play", "本地播放")
	restart2.diagFlush()
	rewritten, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"alice", "secret", "rm -rf", "ZZZ-UNKNOWN", "technical", "hint"} {
		if strings.Contains(strings.ToLower(string(rewritten)), strings.ToLower(secret)) {
			t.Fatalf("rewritten journal leaked %q:\n%s", secret, rewritten)
		}
	}
}

func startISO(t time.Time) string {
	return t.Format(time.RFC3339Nano)
}
