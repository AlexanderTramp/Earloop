package desktop

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
)

type diagBrokenResponseBody struct {
	sent bool
	err  error
}

func (b *diagBrokenResponseBody) Read(p []byte) (int, error) {
	if !b.sent {
		b.sent = true
		return copy(p, "partial-bytes"), nil
	}
	return 0, b.err
}

func (b *diagBrokenResponseBody) Close() error { return nil }

var _ io.ReadCloser = (*diagBrokenResponseBody)(nil)

func TestDiagDownloadEvidencePresetAndComplete(t *testing.T) {
	ops := []source.DownloadOp{
		source.DownloadOpMkdir, source.DownloadOpCreate, source.DownloadOpRead, source.DownloadOpReceive,
		source.DownloadOpWrite, source.DownloadOpClose, source.DownloadOpRename, source.DownloadOpStat,
	}
	kinds := []source.DownloadErrKind{
		source.DownloadErrPermission, source.DownloadErrSpace,
		source.DownloadErrReadOnly, source.DownloadErrOther,
	}
	for _, op := range ops {
		for _, kind := range kinds {
			code := "DL-" + strings.ToUpper(string(op)) + "-" + string(kind)
			if _, ok := diagDownloadEvidence[code]; !ok {
				t.Fatalf("typed download failure %q has no evidence entry", code)
			}
		}
	}
	for code, ev := range diagDownloadEvidence {
		if !diagEvidenceCodeValid(code) || len(code) > 24 {
			t.Fatalf("evidence code %q violates the preset rule", code)
		}
		if strings.TrimSpace(ev.Stage) == "" || strings.TrimSpace(ev.Technical) == "" || strings.TrimSpace(ev.Hint) == "" {
			t.Fatalf("evidence %q is incomplete: %+v", code, ev)
		}
		if !strings.HasPrefix(ev.Technical, "source.download · ") {
			t.Fatalf("evidence %q technical does not name the download branch: %q", code, ev.Technical)
		}
		for _, private := range []string{"/", "\\", "http://", "https://", "?", "token="} {
			if strings.Contains(ev.Technical, private) || strings.Contains(ev.Hint, private) || strings.Contains(ev.Stage, private) {
				t.Fatalf("evidence %q looks like it carries private text: %+v", code, ev)
			}
		}
		got, ok := diagEvidenceFor(code)
		if !ok || got != ev {
			t.Fatalf("diagEvidenceFor(%q) = %+v, %v; want %+v", code, got, ok, ev)
		}
	}
}

func TestDiagDownloadRealRenameFailureUsesEvidenceAndHidesPrivateText(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write([]byte("rename-me"))
	}))
	defer srv.Close()
	a := diagHookTestApp(t)
	a.resolver = source.Resolver{HTTP: srv.Client()}
	id := a.diagHookStart("download", diagHookSourcePodcast)
	a.diagHookRemember(id, "job:show|guid")
	a.diagHookStep(id, diagHookStagePrepare, "running", "", "", "")
	ctx := a.diagDownloadContext(context.Background(), id)
	mediaDir := filepath.Join(a.dataDir, "media")
	const (
		title = "Private Episode Title"
		slug  = "Private-Audio-Name.mp3"
		token = "TOPSECRET"
	)
	rawURL := srv.URL + "/" + slug + "?token=" + token
	var mu sync.Mutex
	obstructed := false
	report := func(string) {
		mu.Lock()
		defer mu.Unlock()
		if obstructed {
			return
		}
		matches, _ := filepath.Glob(filepath.Join(mediaDir, "*.part"))
		if len(matches) == 0 {
			return
		}
		obstructed = true
		if err := os.Mkdir(strings.TrimSuffix(matches[0], ".part"), 0o700); err != nil {
			t.Fatalf("make rename destination a directory: %v", err)
		}
	}
	_, err := a.downloadDirectMedia(ctx, report, rawURL, title, "podcast", "正在下载音频")
	if err == nil {
		t.Fatal("download succeeded although the rename destination was a directory")
	}
	if !obstructed {
		t.Fatal("download progress never reached the rename obstacle")
	}
	a.diagHookFinishJob(&importJob{diagID: id}, err)

	history := a.diagHistory()
	op, ok := diagHookFindOp(history, func(op diagOp) bool { return op.ID == id })
	if !ok {
		t.Fatalf("download operation missing: %+v", history)
	}
	if op.Status != "failed" || !strings.HasPrefix(op.Code, "DL-RENAME-") {
		t.Fatalf("rename failure operation = %+v, want typed rename failure", op)
	}
	ev, ok := diagEvidenceFor(op.Code)
	if !ok {
		t.Fatalf("rename failure code %q has no evidence", op.Code)
	}
	if op.Stage != ev.Stage {
		t.Fatalf("terminal stage = %q, want evidence stage %q", op.Stage, ev.Stage)
	}
	if !strings.Contains(op.Code, "-RENAME-") || !strings.Contains(ev.Technical, "· rename ·") {
		t.Fatalf("rename evidence does not point at the rename branch: %+v", ev)
	}
	trail := diagTrail(op)
	ordered := []string{
		diagHookStageDirReady,
		diagHookStageFileCreate,
		diagHookStageReceived,
		diagHookStageFileClose,
		ev.Stage + "（" + op.Code + "）",
	}
	last := -1
	for _, want := range ordered {
		at := strings.Index(trail, want)
		if at < 0 {
			t.Fatalf("rename failure trail lacks %q: %s", want, trail)
		}
		if at <= last {
			t.Fatalf("rename failure trail out of order at %q: %s", want, trail)
		}
		last = at
	}
	for _, unwanted := range []string{diagHookStageSaveDone, diagHookStageCacheHit} {
		if strings.Contains(trail, unwanted) {
			t.Fatalf("failed rename trail claims %q: %s", unwanted, trail)
		}
	}

	private := []string{a.dataDir, mediaDir, srv.URL, slug, token, title, ev.Technical, ev.Hint}
	check := func(where, text string) {
		t.Helper()
		for _, secret := range private {
			if secret != "" && strings.Contains(text, secret) {
				t.Fatalf("%s leaked %q:\n%s", where, secret, text)
			}
		}
	}
	check("operation", fmt.Sprintf("%+v", op))
	check("trail", trail)
	a.diagFlush()
	raw, readErr := os.ReadFile(diagStorePath(a.dataDir))
	if readErr == nil {
		check("journal file", string(raw))
	} else if !os.IsNotExist(readErr) {
		t.Fatalf("read journal: %v", readErr)
	}
}

func TestDiagDownloadEventStagesAreDistinct(t *testing.T) {
	a := diagHookTestApp(t)
	id := a.diagHookStart("download", diagHookSourcePodcast)
	for _, phase := range []source.DownloadPhase{
		source.DownloadPhaseDirectory, source.DownloadPhaseFile, source.DownloadPhaseReceive,
		source.DownloadPhaseClose, source.DownloadPhaseSaved,
	} {
		a.diagDownloadEvent(id, source.DownloadEvent{Phase: phase})
	}
	op, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool { return op.ID == id })
	if !ok {
		t.Fatal("download operation missing")
	}
	trail := diagTrail(op)
	order := []string{
		diagHookStageDirReady, diagHookStageFileCreate, diagHookStageReceived,
		diagHookStageFileClose, diagHookStageSaveDone,
	}
	last := -1
	for _, stage := range order {
		at := strings.Index(trail, stage)
		if at < 0 || at <= last {
			t.Fatalf("phase %q missing or out of order in trail: %s", stage, trail)
		}
		last = at
	}

	cache := a.diagHookStart("download", diagHookSourcePodcast)
	a.diagDownloadEvent(cache, source.DownloadEvent{Phase: source.DownloadPhaseCache})
	cached, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool { return op.ID == cache })
	if !ok || !strings.Contains(diagTrail(cached), diagHookStageCacheHit) {
		t.Fatalf("cache hit stage missing: %+v", cached)
	}
}

func TestDiagDownloadTerminalStateNotOverwrittenByLateSteps(t *testing.T) {
	a := diagHookTestApp(t)
	id := a.diagHookStart("download", diagHookSourcePodcast)
	a.diagHookStep(id, diagHookStagePrepare, "running", "", "", "")
	tracker := &diagStageTracker{}
	// Progress text that happens to look terminal is only progress; it must
	// not close the operation before the real business stages arrive.
	tracker.step(a, id, "正在保存文件")
	tracker.step(a, id, "已完成")
	tracker.step(a, id, "下载失败")
	a.diagDownloadEvent(id, source.DownloadEvent{Phase: source.DownloadPhaseReceive})
	ev := diagDownloadEvidence["DL-RENAME-EACCES"]
	a.diagHookStep(id, ev.Stage, "failed", "DL-RENAME-EACCES", diagHookDepDisk, "")
	// A late progress or observer event from the same operation must not turn
	// a finished failure back into a running save step.
	tracker.step(a, id, "正在解压模型")
	a.diagHookStep(id, diagHookStageReceive, "running", "", "", "")
	a.diagDownloadEvent(id, source.DownloadEvent{Phase: source.DownloadPhaseSaved})
	op, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool { return op.ID == id })
	if !ok {
		t.Fatal("operation missing")
	}
	if op.Status != "failed" || op.Stage != ev.Stage || op.Code != "DL-RENAME-EACCES" {
		t.Fatalf("late step overwrote terminal state: %+v", op)
	}
	if !strings.Contains(diagTrail(op), diagHookStageReceived) {
		t.Fatalf("progress wording hid the real received stage: %+v", op.Trail)
	}

	done := a.diagHookStart("download", diagHookSourcePodcast)
	a.diagHookStep(done, diagHookStageDone, "ok", "", "", "")
	tracker.step(a, done, "正在下载音频")
	a.diagHookStep(done, diagHookStageDownload, "running", "", "", "")
	finished, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool { return op.ID == done })
	if !ok {
		t.Fatal("finished operation missing")
	}
	if finished.Status != "ok" || finished.Stage != diagHookStageDone || finished.Code != "" {
		t.Fatalf("late step overwrote a finished download: %+v", finished)
	}
}

func TestDiagAuthEvidenceIsConservativeAndPrivate(t *testing.T) {
	ev, ok := diagDownloadEvidence["DL-AUTH"]
	if !ok {
		t.Fatal("DL-AUTH evidence missing")
	}
	raw := errors.New("cookie login required for /Users/alice/private?token=SECRET at https://private.example/x")
	code, dep := diagHookErrorCode(raw)
	if code != "DL-AUTH" || dep != diagHookDepNetwork {
		t.Fatalf("auth classification = %q %q", code, dep)
	}
	if strings.Contains(ev.Technical, "401") || strings.Contains(ev.Technical, "403") {
		t.Fatalf("auth evidence asserts a specific HTTP status from vague cookie text: %q", ev.Technical)
	}
	text := ev.Stage + " " + ev.Technical + " " + ev.Hint
	for _, secret := range []string{"/Users", "private", "SECRET", "https://", "cookie login required"} {
		if strings.Contains(text, secret) {
			t.Fatalf("auth evidence leaked %q: %s", secret, text)
		}
	}
}

func TestDiagResumeDownloadRecordsObservedStages(t *testing.T) {
	body := []byte(strings.Repeat("x", 300000))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		http.ServeContent(w, r, "big.mp3", time.Time{}, strings.NewReader(string(body)))
	}))
	t.Cleanup(srv.Close)
	a := newImportTestApp(t, srv)
	installFakeTools(t, a)
	t.Setenv("LISTING", "  Duration: 00:10:00.00, start: 0.000000, bitrate: 128 kb/s")
	t.Setenv("PIECES", "1")
	old := startBytes
	startBytes = 100000
	t.Cleanup(func() { startBytes = old })

	item := library.ShowItem{Title: "Long talk", AudioURL: srv.URL + "/big.mp3", Duration: 1800}
	ep, rest, err := a.fetchPodcastEpisode(t.Context(), func(string) {}, library.Show{Title: "S"}, item)
	if err != nil || rest == nil {
		t.Fatalf("start: %+v, %v", rest, err)
	}
	if err = a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	if a.items, err = a.store.List(); err != nil {
		t.Fatal(err)
	}
	a.current = -1
	a.prefs = a.jobPrefs
	a.queueRest(ep.ID, ep.SourceURL, rest)

	var op diagOp
	found := false
	for _, candidate := range a.diagHistory() {
		if candidate.Kind == "download" && candidate.Status == "ok" && candidate.Stage == diagHookStageDone {
			op, found = candidate, true
			break
		}
	}
	if !found {
		t.Fatalf("resume download operation missing: %+v", a.diagHistory())
	}
	if op.Code != "" {
		t.Fatalf("successful download carries a failure code: %+v", op)
	}
	trail := diagTrail(op)
	for _, stage := range []string{diagHookStageReceived, diagHookStageSaveDone, diagHookStageDone} {
		if !strings.Contains(trail, stage) {
			t.Fatalf("resume trail lacks %q: %s", stage, trail)
		}
	}
}

func TestDiagResponseBodyInterruptionIsNotDiskOrPermission(t *testing.T) {
	a := diagHookTestApp(t)
	rawURL := "https://private.example/permission/permission.mp3?token=SECRET"
	bodyErr := errors.New("read interrupted permission denied connection reset for " + rawURL)
	a.resolver = source.Resolver{HTTP: &http.Client{Transport: diagHookRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Status:        "200 OK",
			Header:        http.Header{"Content-Type": {"audio/mpeg"}},
			ContentLength: 64,
			Body:          &diagBrokenResponseBody{err: bodyErr},
			Request:       r,
		}, nil
	})}}
	id := a.diagHookStart("download", diagHookSourcePodcast)
	a.diagHookStep(id, diagHookStagePrepare, "running", "", "", "")
	ctx := a.diagDownloadContext(context.Background(), id)
	const title = "Private Episode Title"
	if _, err := a.downloadDirectMedia(ctx, func(string) {}, rawURL, title, "podcast", "正在下载音频"); err == nil {
		t.Fatal("interrupted response body download succeeded")
	} else {
		var de *source.DownloadError
		if !errors.As(err, &de) || de.Op != source.DownloadOpReceive {
			t.Fatalf("response body interruption = %v, want DownloadError receive", err)
		}
		a.diagHookFinishJob(&importJob{diagID: id}, err)
	}
	op, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool { return op.ID == id })
	if !ok {
		t.Fatal("download operation missing")
	}
	if op.Status != "failed" || op.Code != "DL-RECEIVE-OTHER" {
		t.Fatalf("receive failure operation = %+v", op)
	}
	if op.Dependency != "" {
		t.Fatalf("response body interruption got dependency %q, want none", op.Dependency)
	}
	ev, ok := diagEvidenceFor(op.Code)
	if !ok || op.Stage != ev.Stage || !strings.Contains(ev.Technical, "· receive ·") {
		t.Fatalf("receive evidence = %+v stage=%q", ev, op.Stage)
	}
	summary := strings.Join(diagSummary([]diagOp{op}), "\n")
	for _, wrong := range []string{"磁盘", "权限", "写入失败", "无磁盘", "无法写入"} {
		if strings.Contains(summary+op.Dependency+op.Stage+ev.Hint, wrong) {
			t.Fatalf("receive interruption was reported as %q:\n%s", wrong, summary)
		}
	}
	for _, secret := range []string{rawURL, "SECRET", "permission.mp3", title, "private.example"} {
		if strings.Contains(summary+fmt.Sprintf("%+v", op), secret) {
			t.Fatalf("receive report leaked %q", secret)
		}
	}
	// A real local file read failure still remains a disk dependency.
	diskCode, diskDep := diagHookErrorCode(&source.DownloadError{
		Op:   source.DownloadOpRead,
		Kind: source.DownloadErrPermission,
		Err:  errors.New("open /private/start.part: permission denied"),
	})
	if diskCode != "DL-READ-EACCES" || diskDep != diagHookDepDisk {
		t.Fatalf("local read failure = %q %q, want disk dependency", diskCode, diskDep)
	}
}
