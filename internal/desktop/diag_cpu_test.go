package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/transcribe"
)

func TestDiagUnsupportedCPUWrappedErrorIsSubCPUAndCardIsRedacted(t *testing.T) {
	ev, ok := diagEvidenceFor(diagHookCodeSubCPU)
	if !ok {
		t.Fatalf("%s has no preset evidence", diagHookCodeSubCPU)
	}
	if !diagCodes[diagHookCodeSubCPU] || !diagStages[ev.Stage] {
		t.Fatalf("%s/%s is not in the store whitelist", diagHookCodeSubCPU, ev.Stage)
	}
	if !strings.Contains(ev.Stage, "CPU") || !strings.Contains(ev.Hint, "CPU 不兼容") ||
		!strings.Contains(ev.Hint, "同名 SRT 或 VTT 字幕") {
		t.Fatalf("CPU evidence does not explain the real cause and next step: %+v", ev)
	}
	for _, wrong := range []string{"下载", "网络", "连接", "DL-", "AVX", "FMA", "http", "/"} {
		if strings.Contains(ev.Stage+ev.Technical+ev.Hint, wrong) {
			t.Fatalf("CPU evidence misreports %q: %+v", wrong, ev)
		}
	}

	const (
		privatePath = "/Users/alice/private/model.bin"
		token       = "SECRET_TOKEN"
		privateURL  = "https://private.example/x?token=" + token
	)
	wrapped := fmt.Errorf("自动转写失败（%w）：%s %s", fmt.Errorf("外层：%w", transcribe.ErrUnsupportedCPU), privatePath, privateURL)
	code, dep := diagHookErrorCode(wrapped)
	if code != diagHookCodeSubCPU || dep != diagHookDepRecognize {
		t.Fatalf("wrapped CPU error = %q %q, want %q %q", code, dep, diagHookCodeSubCPU, diagHookDepRecognize)
	}

	a, now := diagUIApp(t)
	id := a.diagStart("download", diagHookSourcePodcast)
	a.diagStep(id, diagHookStagePrepare, "running", "", "", "")
	*now = now.Add(time.Second)
	a.diagHookFinishRun(id, wrapped)

	op, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool { return op.ID == id })
	if !ok {
		t.Fatal("CPU failure operation missing")
	}
	if op.Status != "failed" || op.Code != diagHookCodeSubCPU || op.Stage != ev.Stage || op.Dependency != diagHookDepRecognize {
		t.Fatalf("CPU failure operation = %+v", op)
	}
	if strings.Contains(fmt.Sprintf("%+v", op), privatePath) || strings.Contains(fmt.Sprintf("%+v", op), token) {
		t.Fatalf("CPU operation kept raw error text: %+v", op)
	}

	summary := strings.Join(diagSummary([]diagOp{op}), "\n")
	for _, wrong := range []string{"组件失败", "下载失败", "连接失败", "网络", "下载安装"} {
		if strings.Contains(summary, wrong) {
			t.Fatalf("CPU summary misreports %q:\n%s", wrong, summary)
		}
	}
	for _, want := range []string{ev.Stage, ev.Hint, diagHookCodeSubCPU} {
		if !strings.Contains(summary, want) {
			t.Fatalf("CPU summary lacks %q:\n%s", want, summary)
		}
	}

	a.openDiagnosis("download", id)
	a.diagGenerateCard()
	card := a.diag.uiCardData
	if !card.selected || card.code != diagHookCodeSubCPU || !card.hasEvidence || card.evidence != ev || card.hint != ev.Hint {
		t.Fatalf("CPU card = %+v, want code %s evidence %+v", card, diagHookCodeSubCPU, ev)
	}
	if card.hasEvidence && (card.unknownTech || diagCardOperationLine(card) != ev.Stage || diagCardTechnicalLine(card) != ev.Technical) {
		t.Fatalf("CPU card wording: op=%q tech=%q unknown=%v", diagCardOperationLine(card), diagCardTechnicalLine(card), card.unknownTech)
	}
	copied := diagCardText(card)
	for _, wrong := range []string{"下载失败", "连接失败", "网络", privatePath, token, "private.example", "AVX", "FMA"} {
		if strings.Contains(copied, wrong) {
			t.Fatalf("CPU card leaked or misreported %q:\n%s", wrong, copied)
		}
	}
	for _, want := range []string{ev.Stage, ev.Technical, ev.Hint, diagHookCodeSubCPU} {
		if !strings.Contains(copied, want) {
			t.Fatalf("CPU card lacks %q:\n%s", want, copied)
		}
	}
}

func TestDiagProgressiveRecognitionCPUFailureIsSubCPU(t *testing.T) {
	a := diagHookTestApp(t)
	wrapped := fmt.Errorf("语音转写中断：%w", transcribe.ErrUnsupportedCPU)
	a.failRecognition("ep-cpu", wrapped)
	op, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool { return op.Kind == "sub" })
	if !ok {
		t.Fatal("progressive CPU failure has no subtitle operation")
	}
	ev, _ := diagEvidenceFor(diagHookCodeSubCPU)
	if op.Status != "failed" || op.Code != diagHookCodeSubCPU || op.Stage != ev.Stage || op.Dependency != diagHookDepRecognize {
		t.Fatalf("progressive CPU operation = %+v", op)
	}
	if failure := a.failureOf(failureKey{taskSubtitle, "ep-cpu"}); failure == nil || !strings.Contains(failure.message, "CPU") || strings.Contains(failure.message, "下载") || strings.Contains(failure.message, "网络") {
		t.Fatalf("progressive CPU failure message = %+v", failure)
	}
}

func TestDiagProgressiveRecognitionCPUIntegration(t *testing.T) {
	a, ep := importLongRecording(t)
	t.Setenv("ASR_FAIL", "error: this build was compiled for AVX2/FMA, but this CPU lacks: AVX2 (AVX2).")
	a.applyOutcome(outcome{episodes: []importedEpisode{{episode: ep}}})
	op, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool {
		return op.Kind == "sub" && op.Code == diagHookCodeSubCPU
	})
	if !ok {
		t.Fatalf("background CPU failure was not recorded as %s: %+v", diagHookCodeSubCPU, a.diagHistory())
	}
	ev, _ := diagEvidenceFor(diagHookCodeSubCPU)
	if op.Stage != ev.Stage || op.Dependency != diagHookDepRecognize {
		t.Fatalf("background CPU operation = %+v", op)
	}
	if strings.Contains(a.err, "下载") || strings.Contains(a.err, "网络") || !strings.Contains(a.err, "CPU") {
		t.Fatalf("background CPU user message = %q", a.err)
	}
}

func TestDiagManualRetranscriptionCPUFailureIsSubCPU(t *testing.T) {
	a := retranscribeApp(t)
	old := a.item().Episode
	t.Setenv("ASR_FAIL", "error: this build was compiled for AVX2/FMA, but this CPU lacks: AVX2 (AVX2).")
	a.startRetranscription()
	if a.retr.job == nil || !strings.Contains(a.retr.job.status, "转写失败") {
		t.Fatalf("manual retranscription job = %+v", a.retr.job)
	}
	op, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool {
		return op.Kind == "sub" && op.Source == diagHookSourceSubtitle
	})
	if !ok {
		t.Fatalf("manual retranscription CPU failure was not recorded: %+v", a.diagHistory())
	}
	ev, _ := diagEvidenceFor(diagHookCodeSubCPU)
	if op.Status != "failed" || op.Code != diagHookCodeSubCPU || op.Stage != ev.Stage || op.Dependency != diagHookDepRecognize {
		t.Fatalf("manual retranscription CPU operation = %+v", op)
	}
	if got := a.item().Episode; got.TranscriptVersion != old.TranscriptVersion || got.Segments[0].Text != old.Segments[0].Text {
		t.Fatalf("CPU failure changed the transcript: %+v", got)
	}
}

func TestDiagSubscriptionCPUFailureThenRetryReusesMediaCache(t *testing.T) {
	var mu sync.Mutex
	mediaHits := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/ep.wav", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		mediaHits++
		mu.Unlock()
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(testWAV())
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	a := newImportTestApp(t, srv)
	installFakeTools(t, a)
	a.prefs = a.jobPrefs
	a.prefs.Transcribe = true
	show := library.Show{ID: "s1", Title: "Everyday English", FeedURL: srv.URL + "/feed"}
	item := library.ShowItem{GUID: "g-cpu", Title: "No transcript", AudioURL: srv.URL + "/ep.wav", TranscriptURL: ""}
	t.Setenv("ASR_FAIL", "error: this build was compiled for AVX2/FMA, but this CPU lacks: AVX2 (AVX2).")

	a.importItem(show, item)
	if len(a.jobs) != 0 {
		t.Fatalf("failed import left jobs: %+v", a.jobs)
	}
	op, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool {
		return op.Kind == "download" && op.Status == "failed"
	})
	if !ok || op.Code != diagHookCodeSubCPU {
		t.Fatalf("subscription preparation CPU failure = %+v, history %+v", op, a.diagHistory())
	}
	ev, _ := diagEvidenceFor(diagHookCodeSubCPU)
	if op.Stage != ev.Stage || op.Dependency != diagHookDepRecognize {
		t.Fatalf("subscription CPU operation = %+v", op)
	}
	summary := strings.Join(diagSummary([]diagOp{op}), "\n")
	for _, wrong := range []string{"组件失败", "下载失败", "连接失败", "网络"} {
		if strings.Contains(summary, wrong) {
			t.Fatalf("subscription CPU summary misreports %q:\n%s", wrong, summary)
		}
	}
	if !strings.Contains(summary, ev.Hint) || !strings.Contains(summary, diagHookCodeSubCPU) {
		t.Fatalf("subscription CPU summary lacks real cause/next step:\n%s", summary)
	}
	failure := a.failureOf(downloadKey(show.ID, item.GUID))
	if failure == nil {
		t.Fatalf("failed subscription preparation has no retry: %+v", a.failures)
	}
	if strings.Contains(failure.message, "下载失败") || strings.Contains(failure.message, "网络") || !strings.Contains(failure.message, "CPU") {
		t.Fatalf("subscription CPU user message = %q", failure.message)
	}
	mu.Lock()
	firstHits := mediaHits
	mu.Unlock()
	if firstHits != 1 {
		t.Fatalf("first import downloaded media %d times, want 1", firstHits)
	}

	t.Setenv("ASR_FAIL", "")
	failure.retry()
	if len(a.items) != 1 || len(a.jobs) != 0 || a.failureOf(downloadKey(show.ID, item.GUID)) != nil {
		t.Fatalf("retry after CPU failure did not finish: items=%d jobs=%d failures=%+v err=%q", len(a.items), len(a.jobs), a.failures, a.err)
	}
	mu.Lock()
	secondHits := mediaHits
	mu.Unlock()
	if secondHits != firstHits {
		t.Fatalf("retry downloaded media again: hits %d -> %d", firstHits, secondHits)
	}
	done, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool {
		return op.Kind == "download" && op.Status == "ok" && op.Stage == diagHookStageDone
	})
	if !ok {
		t.Fatalf("retry success operation missing: %+v", a.diagHistory())
	}
	if !strings.Contains(diagTrail(done), diagHookStageCacheHit) {
		t.Fatalf("retry did not record the reused media cache: %s", diagTrail(done))
	}
}

func TestDiagWindowsEngineSnapshotUsesFixedTextOnly(t *testing.T) {
	cases := []struct {
		goos   string
		legacy bool
		want   string
	}{
		{"windows", true, "转写引擎：兼容引擎"},
		{"windows", false, "转写引擎：标准引擎"},
		{"darwin", true, ""},
		{"linux", false, ""},
	}
	for _, tc := range cases {
		got := diagEngineFact(tc.goos, tc.legacy)
		if got != tc.want {
			t.Fatalf("diagEngineFact(%q, %v) = %q, want %q", tc.goos, tc.legacy, got, tc.want)
		}
		for _, private := range []string{"AVX", "FMA", "Intel", "AMD", "Ryzen", "Core", "serial", "token", "http", "/"} {
			if strings.Contains(got, private) {
				t.Fatalf("engine snapshot line leaked %q: %q", private, got)
			}
		}
	}
}

func TestDiagManualRetranscriptionOrdinaryErrorIsSubFail(t *testing.T) {
	a := retranscribeApp(t)
	old := a.item().Episode
	t.Setenv("ASR_FAIL", "unclear audio")
	a.startRetranscription()
	op, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool {
		return op.Kind == "sub" && op.Source == diagHookSourceSubtitle
	})
	if !ok {
		t.Fatalf("manual retranscription failure was not recorded: %+v", a.diagHistory())
	}
	if op.Status != "failed" || op.Code != diagHookCodeSubFail || op.Stage != "识别失败" || op.Dependency != diagHookDepRecognize {
		t.Fatalf("ordinary retranscription failure = %+v, want %s", op, diagHookCodeSubFail)
	}
	if strings.HasPrefix(op.Code, "DL-") {
		t.Fatalf("ordinary recognition error was classified as download failure: %+v", op)
	}
	if got := a.item().Episode; got.TranscriptVersion != old.TranscriptVersion || got.Segments[0].Text != old.Segments[0].Text {
		t.Fatalf("failed retranscription changed the transcript: %+v", got)
	}
}

func TestDiagManualRetranscriptionKeepsComponentDownloadFailure(t *testing.T) {
	a := diagHookTestApp(t)
	id := a.diagStart("sub", diagHookSourceSubtitle)
	job := &retranscribeJob{diagID: id, running: true}
	a.retr.job = job
	a.finishRetranscription(job, nil, nil, "", fmt.Errorf("准备语音识别组件失败：%w", errComponentDeferred))
	op, ok := diagHookFindOp(a.diagHistory(), func(op diagOp) bool { return op.ID == id })
	if !ok {
		t.Fatal("retranscription component failure operation missing")
	}
	if op.Status != "failed" || op.Code != diagHookCodeDlComp || op.Dependency != diagHookDepShared || op.Stage != diagHookFailureStage(diagHookCodeDlComp, diagHookDepShared) {
		t.Fatalf("component download failure was not preserved: %+v", op)
	}
	if !strings.Contains(job.status, "尚未下载所需组件") {
		t.Fatalf("unexpected component failure status: %q", job.status)
	}
}
