package desktop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"earloop/internal/tools"
)

type diagHookRoundTripFunc func(*http.Request) (*http.Response, error)

func (f diagHookRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func diagHookComponentManager(dataDir, name string, asset tools.Asset, transport http.RoundTripper) *tools.Manager {
	return &tools.Manager{
		Dir:    filepath.Join(dataDir, "tools"),
		HTTP:   &http.Client{Transport: transport},
		Assets: map[string]tools.Asset{name: asset},
	}
}

func diagHookFindOp(history []diagOp, predicate func(diagOp) bool) (diagOp, bool) {
	for _, op := range history {
		if predicate(op) {
			return op, true
		}
	}
	return diagOp{}, false
}

func diagHookTestApp(t *testing.T) *app {
	t.Helper()
	a := &app{dataDir: t.TempDir(), bookmarks: map[string]bool{}}
	t.Cleanup(func() {
		a.diagFlush()
		a.diagStop()
	})
	return a
}

func TestDiagTaskIDAliases(t *testing.T) {
	a := diagHookTestApp(t)
	id := a.diagStart("download", diagHookSourcePodcast)
	a.diagHookRemember(id, "job:show|guid", "show|guid", "episode", "component:"+tools.FFmpeg)
	for _, key := range []string{"job:show|guid", "show|guid", "episode", "component:" + tools.FFmpeg, tools.FFmpeg} {
		if got := a.diagTaskID(key); got != id {
			t.Fatalf("diagTaskID(%q) = %q, want %q", key, got, id)
		}
	}
	if got := a.diagTaskID("unknown"); got != "" {
		t.Fatalf("diagTaskID(unknown) = %q, want empty", got)
	}
}

func TestDiagSnapshotPlaybackAndSubtitles(t *testing.T) {
	a := diagHookTestApp(t)
	const (
		title = "PrivateTitleShouldNotAppear"
		path  = "/Users/private/secret/lesson.mp3"
		text  = "Secret English line for the answer"
		zh    = "秘密中文译文"
	)
	a.items = []library.Item{{Episode: study.Episode{
		ID:                "ep-1",
		Title:             title,
		MediaPath:         path,
		Segments:          []study.Segment{{ID: "seg-1", Start: 0, End: 5, Text: text, Translation: zh}},
		Pending:           &study.Pending{Done: 60, Total: 120},
		SourceURL:         "https://private.example.com/watch?v=secret",
		TranscriptVersion: "v1",
	}}}
	a.current = 0
	a.media = mediaMissing
	a.items[0].Session.Mode = study.Dictation
	a.items[0].Session.SegmentID = "seg-1"

	lines := strings.Join(a.diagSnapshot(), "\n")
	for _, want := range []string{"媒体：文件缺失", "练习模式：听写练习", "字幕：已生成至 01:00 / 02:00", "当前区间：已生成"} {
		if !strings.Contains(lines, want) {
			t.Fatalf("snapshot lacks %q:\n%s", want, lines)
		}
	}
	for _, secret := range []string{title, path, text, zh, "private.example.com"} {
		if strings.Contains(lines, secret) {
			t.Fatalf("snapshot leaked %q:\n%s", secret, lines)
		}
	}
}

func TestDiagSnapshotConcealsAnswerAndSeparatesGaps(t *testing.T) {
	a := diagHookTestApp(t)
	a.page = pageStudy
	a.items = []library.Item{{Episode: study.Episode{
		ID:                "ep-1",
		Segments:          []study.Segment{{ID: "seg-1", Start: 0, End: 5, Text: "This is a secret English sentence."}},
		Pending:           &study.Pending{Done: 100, Total: 200, Skipped: []study.Span{{From: 20, To: 40}}},
		TranscriptVersion: "v1",
	}}}
	a.current = 0
	a.items[0].Session.Mode = study.Watch
	a.items[0].Session.SegmentID = "seg-1"
	a.items[0].Session.Position = 30
	a.listening.Blind = blindHidden
	lines := strings.Join(a.diagSnapshot(), "\n")
	if !strings.Contains(lines, "当前句字幕：已隐藏（练习答案保护）") {
		t.Fatalf("hidden answer not marked:\n%s", lines)
	}
	if strings.Contains(lines, "secret English") {
		t.Fatalf("snapshot leaked subtitle text:\n%s", lines)
	}
	if !strings.Contains(lines, "当前区间：缺口待补") {
		t.Fatalf("skipped stretch not marked as a gap:\n%s", lines)
	}
	a.items[0].Session.Position = 150
	lines = strings.Join(a.diagSnapshot(), "\n")
	if !strings.Contains(lines, "当前区间：待生成") {
		t.Fatalf("unrecognised tail not marked:\n%s", lines)
	}
}

func TestDiagSnapshotWithoutItem(t *testing.T) {
	a := diagHookTestApp(t)
	lines := a.diagSnapshot()
	if len(lines) == 0 || !strings.Contains(lines[0], "未打开素材") {
		t.Fatalf("empty snapshot = %v", lines)
	}
}

func TestDiagPlayFailureIsRecorded(t *testing.T) {
	a := diagHookTestApp(t)
	a.togglePlay()
	history := a.diagHistory()
	if len(history) == 0 {
		t.Fatal("togglePlay recorded no operation")
	}
	op := history[0]
	if op.Kind != "play" || op.Source != diagHookSourcePlay || op.Status != "failed" || op.Stage != diagHookStageNoPlayback {
		t.Fatalf("unexpected play operation: %+v", op)
	}
	if op.Code != diagHookCodePlayFail {
		t.Fatalf("play failure code = %q", op.Code)
	}
	if !strings.Contains(op.Dependency, diagHookDepDisk) {
		t.Fatalf("play failure dependency = %q", op.Dependency)
	}
}

func TestDiagCancelQueuedDownloadIsRecorded(t *testing.T) {
	a := diagHookTestApp(t)
	show := library.Show{ID: "show-1", Title: "Private show"}
	item := library.ShowItem{GUID: "guid-1", Title: "Private episode", AudioURL: "https://example.com/a.mp3"}
	id := a.diagStart("download", diagHookSourcePodcast)
	a.diagHookRemember(id, "job:"+show.ID+"|"+item.GUID, show.ID+"|"+item.GUID)
	j := &importJob{show: show, item: item, status: "排队中", diagID: id}
	a.jobs = []*importJob{j}
	a.cancelJob(j)
	for _, key := range []string{"job:" + show.ID + "|" + item.GUID, "media:" + item.GUID, show.ID + "|" + item.GUID} {
		if key == "media:"+item.GUID {
			continue
		}
		if got := a.diagTaskID(key); got != id {
			t.Fatalf("diagTaskID(%q) = %q, want %q", key, got, id)
		}
	}
	history := a.diagHistory()
	if len(history) == 0 || history[0].ID != id {
		t.Fatalf("cancelled download missing from history: %+v", history)
	}
	if history[0].Status != "cancelled" || history[0].Stage != diagHookStageCancelled {
		t.Fatalf("cancelled download state = %+v", history[0])
	}
	if strings.Contains(history[0].Source, "Private") || strings.Contains(history[0].Stage, "Private") {
		t.Fatalf("journal stored the private title: %+v", history[0])
	}
}

func TestDiagSharedComponentDependencyMapping(t *testing.T) {
	cases := map[string]string{
		tools.FFmpeg:           diagHookDepMedia,
		tools.YtDlp:            diagHookDepDownload,
		tools.Bun:              diagHookDepDownload,
		tools.CrispASR:         diagHookDepRecognize,
		"model:small":          diagHookDepRecognize,
		tools.KokoroModel:      diagHookDepNarration,
		tools.SherpaRuntime:    diagHookDepNarration,
		tools.TranslationModel: diagHookDepTranslate,
	}
	for name, want := range cases {
		if got := diagHookDependency(name); got != want {
			t.Fatalf("diagHookDependency(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestDiagErrorCodeDoesNotKeepRawError(t *testing.T) {
	raw := errors.New("open /Users/alice/private/file.mp3: permission denied")
	code, dep := diagHookErrorCode(raw)
	if code != diagHookCodeDlDisk || dep != diagHookDepDisk {
		t.Fatalf("code = %q dep = %q", code, dep)
	}
	if strings.Contains(code, "/Users") || strings.Contains(dep, "/Users") {
		t.Fatalf("raw path leaked into %q %q", code, dep)
	}
	if code, dep := diagHookErrorCode(context.Canceled); code != "" || dep != "" {
		t.Fatalf("cancel produced code %q dep %q", code, dep)
	}
}

func TestDiagProgressStageUsesPresetOnly(t *testing.T) {
	stage, status, ok := diagHookProgressStage("正在下载音频 12.0 / 30.0 MB")
	if !ok || stage != diagHookStageDownload || status != "running" {
		t.Fatalf("download progress = %q %q %v", stage, status, ok)
	}
	if _, _, ok := diagHookProgressStage("PrivateTitle should not be stored"); ok {
		t.Fatal("unknown progress line became a stage")
	}
}

func TestDiagNarrationFailureDoesNotStoreTitle(t *testing.T) {
	a := diagHookTestApp(t)
	id := a.diagStart("other", diagHookSourceNarration)
	a.diagHookRemember(id, "narration:doc-1", "narration:doc-1:3")
	entry := &narrationEntry{title: "Private document title", request: 3, diagID: id}
	a.narration.entries = map[string]*narrationEntry{"doc-1": entry}
	a.finishNarration("doc-1", 3, study.Episode{}, errors.New("合成失败：/Users/private/model.onnx"))
	history := a.diagHistory()
	if len(history) == 0 || history[0].ID != id {
		t.Fatalf("narration missing from history: %+v", history)
	}
	op := history[0]
	if op.Status != "failed" || op.Code != diagHookCodeDlFail {
		t.Fatalf("narration failure = %+v", op)
	}
	if strings.Contains(op.Source, "Private") || strings.Contains(op.Stage, "/Users") {
		t.Fatalf("narration leaked private text: %+v", op)
	}
}

func TestDiagPlaySampleRequiresRealProgress(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 9, 0, 0, 0, time.Local)
	var s diagPlaySample
	if s.observe(true, 10, t0, false) {
		t.Fatal("first playing sample confirmed playback")
	}
	if s.observe(true, 10, t0.Add(33*time.Millisecond), false) {
		t.Fatal("a still position confirmed playback")
	}
	if s.observe(true, 10.05, t0.Add(66*time.Millisecond), false) {
		t.Fatal("a tiny position change confirmed playback")
	}
	if !s.observe(true, 10.25, t0.Add(300*time.Millisecond), false) {
		t.Fatal("continuous position progress did not confirm playback")
	}
	if s.observe(true, 10.5, t0.Add(400*time.Millisecond), false) {
		t.Fatal("playback confirmed twice for one request")
	}
}

func TestDiagPlaySampleRejectsPauseEndSeekAndLoopJump(t *testing.T) {
	t0 := time.Date(2026, 12, 16, 9, 0, 0, 0, time.Local)
	var paused diagPlaySample
	paused.observe(true, 0, t0, false)
	if paused.observe(false, 0.5, t0.Add(200*time.Millisecond), false) {
		t.Fatal("pause confirmed playback")
	}
	if paused.observe(true, 0.9, t0.Add(300*time.Millisecond), false) {
		t.Fatal("resume after pause confirmed the old request")
	}

	var ended diagPlaySample
	ended.observe(true, 0, t0, false)
	if ended.observe(true, 0.5, t0.Add(300*time.Millisecond), true) {
		t.Fatal("ended signal confirmed playback")
	}
	if ended.observe(true, 0.8, t0.Add(400*time.Millisecond), false) {
		t.Fatal("sample after ended confirmed playback")
	}

	var jumped diagPlaySample
	jumped.observe(true, 0, t0, false)
	if jumped.observe(true, 1.2, t0.Add(33*time.Millisecond), false) {
		t.Fatal("a forward jump confirmed playback")
	}
	if jumped.observe(true, 1.25, t0.Add(66*time.Millisecond), false) {
		t.Fatal("progress measured from before the jump confirmed playback")
	}
}

func TestDiagPlayIDIsNotReusedAcrossMedia(t *testing.T) {
	a := diagHookTestApp(t)
	a.items = []library.Item{
		{Episode: study.Episode{ID: "ep-1"}},
		{Episode: study.Episode{ID: "ep-2"}},
	}
	a.current = 0
	first := a.diagHookPlayClick()
	a.current = 1
	second := a.diagHookPlayClick()
	if second == first {
		t.Fatalf("play id reused across media: %q", first)
	}
}

func TestDiagStageIDPrefersTaskStage(t *testing.T) {
	a := diagHookTestApp(t)
	const ep = "ep-1"
	sub := a.diagStart("sub", diagHookSourceSubtitle)
	a.diagHookRemember(sub, "subtitle:"+ep, ep)
	tr := a.diagStart("sub", diagHookSourceTranslate)
	a.diagHookRemember(tr, "translate:"+ep, ep)
	media := a.diagStart("download", diagHookSourcePodcast)
	a.diagHookRemember(media, "media:"+ep, ep)
	nar := a.diagStart("other", diagHookSourceNarration)
	a.diagHookRemember(nar, "narration:"+ep, ep)
	job := a.diagStart("download", diagHookSourcePodcast)
	a.diagHookRemember(job, "job:show|guid", "show|guid")
	comp := a.diagStart("download", diagHookSourceShared)
	a.diagHookRemember(comp, "component:"+tools.FFmpeg, "components")

	cases := []struct {
		kind taskKind
		key  string
		want string
	}{
		{taskSubtitle, ep, sub},
		{taskTranslate, ep, tr},
		{taskMedia, ep, media},
		{taskNarration, ep, nar},
		{taskDownload, "job:show|guid", job},
		{taskDownload, "show|guid", job},
		{taskComponent, "components", comp},
		{taskComponent, tools.FFmpeg, comp},
	}
	for _, tc := range cases {
		if got := a.diagStageID(tc.kind, tc.key); got != tc.want {
			t.Fatalf("diagStageID(%v, %q) = %q, want %q", tc.kind, tc.key, got, tc.want)
		}
	}
	if got := a.diagStageID(taskSubtitle, "missing"); got != "" {
		t.Fatalf("missing stage id = %q, want empty", got)
	}
}

func TestDiagHookKeysCappedAndClearInvalidates(t *testing.T) {
	a := diagHookTestApp(t)
	id := a.diagStart("download", diagHookSourcePodcast)
	for i := 0; i < diagHookKeyCap+20; i++ {
		a.diagHookRemember(id, fmt.Sprintf("key-%d", i))
	}
	if got := a.diagTaskID("key-0"); got != "" {
		t.Fatalf("oldest key survived the cap: %q", got)
	}
	lastKey := fmt.Sprintf("key-%d", diagHookKeyCap+19)
	if got := a.diagTaskID(lastKey); got != id {
		t.Fatalf("newest key = %q, want %q", got, id)
	}

	firstPlay := a.diagHookPlayClick()
	a.diagClear()
	if got := a.diagTaskID(lastKey); got != "" {
		t.Fatalf("cleared operation still resolved through task id: %q", got)
	}
	if got := a.diagStageID(taskDownload, lastKey); got != "" {
		t.Fatalf("cleared operation still resolved through stage id: %q", got)
	}
	secondPlay := a.diagHookPlayClick()
	if secondPlay == firstPlay {
		t.Fatalf("cleared play id was reused: %q", firstPlay)
	}
	if got := a.diagTaskID("play"); got != secondPlay {
		t.Fatalf("play binding after clear = %q, want %q", got, secondPlay)
	}
}

func TestDiagCloseStopsAndFlushes(t *testing.T) {
	a := diagHookTestApp(t)
	id := a.diagStart("download", diagHookSourcePodcast)
	a.diagStep(id, diagHookStagePrepare, "running", "", "", "")
	a.diagRecord60()
	a.close()
	if a.diagRecording() {
		t.Fatal("close left the recording window open")
	}
	data, err := os.ReadFile(diagStorePath(a.dataDir))
	if err != nil {
		t.Fatalf("close did not flush the journal: %v", err)
	}
	if !strings.Contains(string(data), id) {
		t.Fatalf("flushed journal lacks %q: %s", id, data)
	}
}

func TestDiagStageTrackerConcurrent(t *testing.T) {
	a := diagHookTestApp(t)
	id := a.diagStart("download", diagHookSourcePodcast)
	tracker := &diagStageTracker{}
	texts := []string{"正在下载音频", "正在解压模型", "正在校验模型文件", "正在保存文件", "下载源：example", "准备中"}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				tracker.step(a, id, texts[(g+i)%len(texts)])
			}
		}(g)
	}
	wg.Wait()
	a.diagStep(id, "已完成", "ok", "", "", "")
	history := a.diagHistory()
	if len(history) != 1 || history[0].ID != id || history[0].Status != "ok" {
		t.Fatalf("concurrent tracker history = %+v", history)
	}
	for _, step := range history[0].Trail {
		if step.Stage == "" || step.Stage == "未知" {
			t.Fatalf("tracker produced an unsafe stage: %+v", history[0].Trail)
		}
	}
}

func TestDiagHookSharedComponentLinksParent(t *testing.T) {
	a := diagHookTestApp(t)
	const name = "diag-success-component"
	body := []byte("diag-component-data")
	sum := sha256.Sum256(body)
	asset := tools.Asset{
		URLs:   []string{"https://diag.test/component"},
		SHA256: hex.EncodeToString(sum[:]),
		Dir:    "diag-success",
		Entry:  "component.bin",
		Size:   int64(len(body)),
	}
	a.tools = diagHookComponentManager(a.dataDir, name, asset, diagHookRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Length": {fmt.Sprintf("%d", len(body))}},
			Body:       io.NopCloser(bytes.NewReader(body)),
			Request:    r,
		}, nil
	}))

	caller := a.diagHookStart("download", diagHookSourcePodcast)
	a.diagHookStep(caller, diagHookStagePrepare, "running", "", "", "")
	ctx := diagHookWithOp(context.Background(), caller)
	path, err := a.ensureToolProgress(ctx, name, nil)
	if err != nil {
		t.Fatalf("ensureToolProgress: %v", err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() != int64(len(body)) {
		t.Fatalf("installed component %q: info=%v err=%v", path, info, err)
	}
	a.diagHookStep(caller, diagHookStageDone, "ok", "", "", "")

	history := a.diagHistory()
	component, ok := diagHookFindOp(history, func(op diagOp) bool {
		return op.Source == diagHookSourceShared
	})
	if !ok {
		t.Fatalf("shared component operation missing: %+v", history)
	}
	if component.Parent != caller {
		t.Fatalf("component parent = %q, want caller %q; history=%+v", component.Parent, caller, history)
	}
	if component.Status != "ok" || component.Stage != diagHookStageDone {
		t.Fatalf("component final state = %+v", component)
	}
	if got := a.diagTaskID("component:" + name); got != component.ID {
		t.Fatalf("component task id = %q, want %q", got, component.ID)
	}
	if got := a.diagStageID(taskComponent, name); got != component.ID {
		t.Fatalf("component stage id = %q, want %q", got, component.ID)
	}
	if !a.diagHookLive(caller) {
		t.Fatalf("caller operation %q missing from journal", caller)
	}

	text := diagCheckTestLines(diagSummary(history))
	if !strings.Contains(text, "1 次尝试 · 1 个来源类别 · 1 次完成") {
		t.Fatalf("summary did not keep the component under its task:\n%s", text)
	}
	if strings.Contains(text, "2 次尝试") || strings.Contains(text, "2 次操作") {
		t.Fatalf("component counted as a second task:\n%s", text)
	}
	if strings.Contains(text, "共享组件　") {
		t.Fatalf("component source became a separate task row:\n%s", text)
	}
}

func TestDiagHookSharedComponentFailureCountsOncePerTask(t *testing.T) {
	a := diagHookTestApp(t)
	const name = "diag-fail-component"
	asset := tools.Asset{
		URLs:   []string{"https://diag.test/fail"},
		SHA256: strings.Repeat("0", 64),
		Dir:    "diag-fail",
		Entry:  "component.bin",
	}
	a.tools = diagHookComponentManager(a.dataDir, name, asset, diagHookRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusInternalServerError,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader("error")),
			Request:    r,
		}, nil
	}))

	callers := make([]string, 2)
	for i := range callers {
		callers[i] = a.diagHookStart("download", diagHookSourcePodcast)
		a.diagHookStep(callers[i], diagHookStagePrepare, "running", "", "", "")
		ctx := diagHookWithOp(context.Background(), callers[i])
		if _, err := a.ensureToolProgress(ctx, name, nil); err == nil {
			t.Fatalf("ensureToolProgress(%d) succeeded with a failing server", i)
		}
	}

	history := a.diagHistory()
	components := make([]diagOp, 0, len(callers))
	for _, op := range history {
		if op.Source == diagHookSourceShared {
			components = append(components, op)
		}
	}
	if len(components) != len(callers) {
		t.Fatalf("component operations = %d, want %d: %+v", len(components), len(callers), history)
	}
	parents := map[string]bool{}
	for _, op := range components {
		if op.Parent == "" {
			t.Fatalf("failed component lost its parent: %+v", op)
		}
		if op.Status != "failed" || op.Code != diagHookCodeDlComp {
			t.Fatalf("failed component state = %+v", op)
		}
		parents[op.Parent] = true
	}
	for _, caller := range callers {
		if !parents[caller] {
			t.Fatalf("caller %q missing from component parents %v", caller, parents)
		}
	}

	text := diagCheckTestLines(diagSummary(history))
	for _, want := range []string{
		"2 次尝试 · 1 个来源类别 · 0 次完成",
		"1 个组件失败，影响 2 项",
		"下一步　在后台任务中查看「共享组件」的确认、下载或安装状态",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("summary missing %q:\n%s", want, text)
		}
	}
	for _, duplicated := range []string{"4 次尝试", "2 个组件失败", "影响 4 项"} {
		if strings.Contains(text, duplicated) {
			t.Fatalf("summary duplicated the shared component (%q):\n%s", duplicated, text)
		}
	}
}
