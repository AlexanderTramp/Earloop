package desktop

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func diagCheckTestTime(hour, min int) time.Time {
	return time.Date(2026, 12, 16, hour, min, 0, 0, time.Local)
}

func diagCheckTestLines(lines []string) string {
	return strings.Join(lines, "\n")
}

func diagCheckTestDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "media"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

type diagCheckFakeTransport func(*http.Request) (*http.Response, error)

func (f diagCheckFakeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func diagCheckUseFake(t *testing.T, rt http.RoundTripper) {
	t.Helper()
	old := diagCheckHTTPClient
	diagCheckHTTPClient = func() *http.Client {
		return &http.Client{Transport: rt, CheckRedirect: diagCheckRedirect}
	}
	t.Cleanup(func() { diagCheckHTTPClient = old })
}

func diagCheckFakeResponse(req *http.Request, status int, contentType string, body []byte) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {contentType}},
		Body:       io.NopCloser(bytes.NewReader(body)),
		Request:    req,
	}
}

func diagCheckEndpointMatched(req *http.Request) bool {
	for _, ep := range diagCheckEndpoints {
		if req.URL.String() == ep.url {
			return true
		}
	}
	return false
}

func TestDiagSummaryEmpty(t *testing.T) {
	got := diagSummary(nil)
	if len(got) != 1 || got[0] != "未记录到相关操作" {
		t.Fatalf("empty summary = %q", got)
	}
}

func TestDiagSummaryDownloadWriteFailure(t *testing.T) {
	mk := func(id, source string, start, at time.Time) []diagOp {
		root := diagOp{
			ID: id, Kind: "download", Source: source,
			Stage: "收到数据", Status: "running",
			Start: start, At: at,
		}
		child := diagOp{
			ID: id + "-w", Parent: id, Kind: "download", Source: source,
			Stage: "写入失败", Status: "failed", Dependency: "磁盘", Code: "DL-WRITE",
			Start: at, At: at.Add(90 * time.Second),
		}
		return []diagOp{root, child}
	}
	var ops []diagOp
	ops = append(ops, mk("d1", "播客音频", diagCheckTestTime(9, 33), diagCheckTestTime(9, 34))...)
	ops = append(ops, mk("d2", "播客音频", diagCheckTestTime(9, 38), diagCheckTestTime(9, 39))...)
	ops = append(ops, mk("d3", "课程音频", diagCheckTestTime(9, 46), diagCheckTestTime(9, 47))...)
	for i, j := 0, len(ops)-1; i < j; i, j = i+1, j-1 {
		ops[i], ops[j] = ops[j], ops[i]
	}

	got := diagSummary(ops)
	text := diagCheckTestLines(got)
	for _, want := range []string{
		"09:33–09:48　3 次尝试 · 2 个来源类别 · 0 次完成",
		"3 次都停在写入失败",
		"播客音频　收到数据 → 写入失败 ×2",
		"课程音频　收到数据 → 写入失败",
		"下一步　检查素材保存目录的写入权限",
		"分类码　DL-WRITE",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("summary missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "组件失败") {
		t.Fatalf("disk write failure must not be called a component failure:\n%s", text)
	}
}

func TestDiagSummaryDownloadSharedComponent(t *testing.T) {
	ops := []diagOp{
		{ID: "a3", Kind: "download", Source: "课程音频", Stage: "等待组件", Status: "waiting", Dependency: "识别模型",
			Start: diagCheckTestTime(9, 40), At: diagCheckTestTime(9, 48)},
		{ID: "a2", Kind: "download", Source: "课程音频", Stage: "等待组件", Status: "waiting", Dependency: "识别模型",
			Start: diagCheckTestTime(9, 42), At: diagCheckTestTime(9, 47)},
		{ID: "a1", Kind: "download", Source: "课程音频", Stage: "等待组件", Status: "waiting", Dependency: "识别模型",
			Start: diagCheckTestTime(9, 44), At: diagCheckTestTime(9, 46)},
	}
	text := diagCheckTestLines(diagSummary(ops))
	for _, want := range []string{
		"3 次尝试 · 1 个来源类别 · 0 次完成",
		"3 项在等待「识别模型」",
		"课程音频　等待组件 ×3",
		"下一步　在后台任务中查看「识别模型」的确认、下载或安装状态",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("summary missing %q:\n%s", want, text)
		}
	}
	if strings.Count(text, "3 项在等待「识别模型」") != 1 {
		t.Fatalf("waiting dependency repeated:\n%s", text)
	}
}

func TestDiagSummaryDependencyNotDoubleCounted(t *testing.T) {
	// Each task has both a waiting parent and a waiting child on the same
	// dependency: it must count once per task.
	mkWaiting := func(id string, h, m int) []diagOp {
		return []diagOp{
			{ID: id + "-c", Parent: id, Kind: "download", Source: "课程音频", Stage: "等待组件",
				Status: "waiting", Dependency: "识别模型",
				Start: diagCheckTestTime(h, m+1), At: diagCheckTestTime(h, m+2)},
			{ID: id, Kind: "download", Source: "课程音频", Stage: "等待组件",
				Status: "waiting", Dependency: "识别模型",
				Start: diagCheckTestTime(h, m), At: diagCheckTestTime(h, m+1)},
		}
	}
	ops := append(mkWaiting("w1", 9, 30), mkWaiting("w2", 9, 40)...)
	text := diagCheckTestLines(diagSummary(ops))
	if !strings.Contains(text, "2 项在等待「识别模型」") {
		t.Fatalf("waiting task count duplicated:\n%s", text)
	}
	if strings.Contains(text, "3 项在等待") || strings.Contains(text, "4 项在等待") {
		t.Fatalf("waiting dependency counted twice:\n%s", text)
	}

	mkFailed := func(id, dep string, h, m int) []diagOp {
		return []diagOp{
			{ID: id + "-c", Parent: id, Kind: "download", Source: "播客音频", Stage: "写入失败",
				Status: "failed", Dependency: dep, Code: "DL-COMP",
				Start: diagCheckTestTime(h, m+1), At: diagCheckTestTime(h, m+2)},
			{ID: id, Kind: "download", Source: "播客音频", Stage: "收到数据",
				Status: "running", Dependency: dep,
				Start: diagCheckTestTime(h, m), At: diagCheckTestTime(h, m+1)},
		}
	}
	ops = append(mkFailed("f1", "识别模型", 10, 0), mkFailed("f2", "识别模型", 10, 10)...)
	text = diagCheckTestLines(diagSummary(ops))
	if !strings.Contains(text, "1 个组件失败，影响 2 项") {
		t.Fatalf("failed component affected count wrong:\n%s", text)
	}
	if strings.Contains(text, "影响 4 项") {
		t.Fatalf("failed component counted twice:\n%s", text)
	}
	disk := append(mkFailed("d1", "磁盘", 11, 0), mkFailed("d2", "磁盘", 11, 10)...)
	text = diagCheckTestLines(diagSummary(disk))
	if strings.Contains(text, "组件失败") {
		t.Fatalf("disk dependency must not be called a component:\n%s", text)
	}
}

func TestDiagSummaryConnectionEvidence(t *testing.T) {
	single := []diagOp{
		{ID: "c1", Kind: "download", Source: "播客音频", Stage: "连接失败", Status: "failed",
			Dependency: "网络", Code: "DL-NET",
			Start: diagCheckTestTime(9, 30), At: diagCheckTestTime(9, 31)},
		{ID: "c2", Kind: "download", Source: "播客音频", Stage: "连接超时", Status: "failed",
			Dependency: "网络", Code: "DL-NET",
			Start: diagCheckTestTime(9, 32), At: diagCheckTestTime(9, 33)},
	}
	text := diagCheckTestLines(diagSummary(single))
	if !strings.Contains(text, "1 个来源类别") {
		t.Fatalf("source categories not shown:\n%s", text)
	}
	if strings.Contains(text, "来源连接均未完成") || strings.Contains(text, "本机网络") || strings.Contains(text, "断网") {
		t.Fatalf("single source category inferred a network cause:\n%s", text)
	}
	if !strings.Contains(text, "下一步　换一来源类别或按原方式重试一次下载，暂不能判断原因") {
		t.Fatalf("connection hint over-claimed:\n%s", text)
	}

	multi := append([]diagOp{
		{ID: "c3", Kind: "download", Source: "视频", Stage: "连接失败", Status: "failed",
			Dependency: "网络", Code: "DL-NET",
			Start: diagCheckTestTime(9, 34), At: diagCheckTestTime(9, 35)},
	}, single...)
	text = diagCheckTestLines(diagSummary(multi))
	if !strings.Contains(text, "2 个来源类别") {
		t.Fatalf("source categories not shown for mixed kinds:\n%s", text)
	}
	if strings.Contains(text, "来源连接均未完成") || strings.Contains(text, "本机网络") || strings.Contains(text, "断网") {
		t.Fatalf("source categories must not be treated as independent sources:\n%s", text)
	}
}

func TestDiagSummaryRecoveredMirror(t *testing.T) {
	ops := []diagOp{
		{ID: "m1-a", Parent: "m1", Kind: "download", Source: "订阅", Stage: "连接超时", Status: "failed",
			Dependency: "网络", Code: "DL-NET", Start: diagCheckTestTime(10, 0), At: diagCheckTestTime(10, 2)},
		{ID: "m1", Kind: "download", Source: "订阅", Stage: "已完成", Status: "ok",
			Start: diagCheckTestTime(10, 0), At: diagCheckTestTime(10, 5)},
	}
	text := diagCheckTestLines(diagSummary(ops))
	if !strings.Contains(text, "失败的步骤已恢复") {
		t.Fatalf("recovered task not marked recovered:\n%s", text)
	}
	if strings.Contains(text, "组件失败") || strings.Contains(text, "分类码") {
		t.Fatalf("recovered task still reported as failed:\n%s", text)
	}
	if !strings.Contains(text, "1 次尝试 · 1 个来源类别 · 1 次完成") {
		t.Fatalf("completed count wrong:\n%s", text)
	}
}

func TestDiagSummaryTrailRecovered(t *testing.T) {
	t0 := diagCheckTestTime(10, 0)
	op := diagOp{
		ID: "t1", Kind: "download", Source: "播客音频",
		Stage: "已完成", Status: "ok", Start: t0, At: t0.Add(5 * time.Minute),
		Trail: []diagTrailStep{
			{Stage: "已点击", Status: "running", At: t0},
			{Stage: "连接超时", Status: "failed", Code: "DL-NET", At: t0.Add(2 * time.Minute)},
			{Stage: "已完成", Status: "ok", At: t0.Add(5 * time.Minute)},
		},
	}
	text := diagCheckTestLines(diagSummary([]diagOp{op}))
	if !strings.Contains(text, "失败的步骤已恢复") {
		t.Fatalf("trail recovery not detected:\n%s", text)
	}
	if strings.Contains(text, "分类码") || strings.Contains(text, "组件失败") {
		t.Fatalf("recovered trail still reported as failed:\n%s", text)
	}
}

func TestDiagSummaryPlayAndPrivacy(t *testing.T) {
	secretPath := "/Users/alice/私人/课程标题.mp3"
	secretURL := "https://example.com/private?token=abc"
	secretTitle := "第一章秘密标题"
	ops := []diagOp{
		{ID: "p1", Kind: "download", Source: secretPath, Stage: secretURL, Status: "failed",
			Code: "bad code " + secretTitle, Dependency: secretTitle,
			Start: diagCheckTestTime(11, 0), At: diagCheckTestTime(11, 1)},
		{ID: "p2", Kind: "download", Source: "本地播放", Stage: "已点击", Status: "ok",
			Start: diagCheckTestTime(11, 2), At: diagCheckTestTime(11, 3)},
	}
	got := diagSummary(ops)
	text := diagCheckTestLines(got)
	for _, secret := range []string{secretPath, secretURL, secretTitle, "private", "token", "alice"} {
		if strings.Contains(text, secret) {
			t.Fatalf("summary leaked %q:\n%s", secret, text)
		}
	}
	if !strings.Contains(text, "其他　未知") {
		t.Fatalf("unsafe fields not mapped to diagCleanOp defaults:\n%s", text)
	}
}

func TestDiagSummaryNonChartStatuses(t *testing.T) {
	ops := []diagOp{
		{ID: "s1", Kind: "sub", Source: "字幕", Stage: "已点击", Status: "cancelled",
			Start: diagCheckTestTime(12, 0), At: diagCheckTestTime(12, 1)},
		{ID: "s2", Kind: "sub", Source: "字幕", Stage: "已生成", Status: "ok",
			Start: diagCheckTestTime(12, 0), At: diagCheckTestTime(12, 2)},
	}
	text := diagCheckTestLines(diagSummary(ops))
	for _, want := range []string{"2 次操作", "完成 1", "取消 1", "下一步"} {
		if !strings.Contains(text, want) {
			t.Fatalf("summary missing %q:\n%s", want, text)
		}
	}
}

func TestDiagCheckNoticeListsBounds(t *testing.T) {
	for _, want := range []string{"assets.alexgilfoyle.uk", "github.com", "huggingface.co", "10 秒", "32 KiB", "凭据", "取消"} {
		if !strings.Contains(diagCheckNotice, want) {
			t.Fatalf("notice missing %q: %q", want, diagCheckNotice)
		}
	}
}

func TestDiagCheckLocalWritableAndClean(t *testing.T) {
	dir := diagCheckTestDataDir(t)
	sentinel := filepath.Join(dir, "media", "keep.txt")
	if err := os.WriteFile(sentinel, []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	lines := diagCheckPaths(context.Background(), dir, nil)
	text := diagCheckTestLines(lines)
	for _, want := range []string{
		"本机检查　数据目录可写入",
		"本机检查　素材目录可写入",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("check missing %q:\n%s", want, text)
		}
	}
	if got, err := os.ReadFile(sentinel); err != nil || string(got) != "keep me" {
		t.Fatalf("existing file changed: %q %v", got, err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "media"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "keep.txt" {
		t.Fatalf("check left files behind: %v", entries)
	}
}

func TestDiagCheckMaterialDirNotDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "media"), []byte("not a dir"), 0o644); err != nil {
		t.Fatal(err)
	}
	text := diagCheckTestLines(diagCheckPaths(context.Background(), dir, nil))
	if !strings.Contains(text, "素材目录不是目录") {
		t.Fatalf("blocked material dir not reported:\n%s", text)
	}
	if !strings.Contains(text, "数据目录可写入") {
		t.Fatalf("data dir should still be writable:\n%s", text)
	}
}

func TestDiagCheckMissingDirAndPermission(t *testing.T) {
	dir := t.TempDir()
	text := diagCheckTestLines(diagCheckPaths(context.Background(), dir, nil))
	if !strings.Contains(text, "素材目录不存在") {
		t.Fatalf("missing media dir not reported:\n%s", text)
	}

	locked := filepath.Join(t.TempDir(), "locked")
	if err := os.MkdirAll(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	if fi, err := os.Stat(locked); err == nil && fi.Mode().Perm()&0o200 == 0 {
		if got := diagCheckDir(context.Background(), locked); got != "无法写入（权限不足）" && got != "可写入" {
			t.Fatalf("locked dir = %q, want 权限不足 or skipped when privileged", got)
		}
	}
}

func TestDiagCheckCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lines := diagCheckPaths(ctx, t.TempDir(), nil)
	if len(lines) != 1 || !strings.Contains(lines[0], "已取消") {
		t.Fatalf("cancelled check = %q", lines)
	}
}

func TestDiagCheckWaitingDependency(t *testing.T) {
	dir := diagCheckTestDataDir(t)
	ops := []diagOp{
		{ID: "w1", Kind: "download", Source: "课程音频", Stage: "等待组件", Status: "waiting", Dependency: "识别模型"},
		{ID: "w1-c", Parent: "w1", Kind: "download", Source: "课程音频", Stage: "等待组件", Status: "waiting", Dependency: "识别模型"},
		{ID: "w2", Kind: "download", Source: "课程音频", Stage: "等待组件", Status: "waiting", Dependency: "识别模型"},
	}
	text := diagCheckTestLines(diagCheckPaths(context.Background(), dir, ops))
	if !strings.Contains(text, "本机检查　2 项在等待「识别模型」") {
		t.Fatalf("waiting dependency not reported or double counted:\n%s", text)
	}
}

func TestDiagCheckEmptyDataDir(t *testing.T) {
	lines := diagCheckPaths(context.Background(), "", nil)
	if len(lines) != 1 || !strings.Contains(lines[0], "数据目录未知") {
		t.Fatalf("empty data dir check = %q", lines)
	}
}

func TestDiagCheckNetworkFakeSuccess(t *testing.T) {
	dir := diagCheckTestDataDir(t)
	var mu sync.Mutex
	var reqs []*http.Request
	diagCheckUseFake(t, diagCheckFakeTransport(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		reqs = append(reqs, r.Clone(context.Background()))
		mu.Unlock()
		if !diagCheckEndpointMatched(r) {
			t.Errorf("unexpected endpoint %q", r.URL.String())
		}
		return diagCheckFakeResponse(r, 200, "audio/mpeg", bytes.Repeat([]byte("a"), 4096)), nil
	}))

	text := diagCheckTestLines(diagCheckSelected(context.Background(), dir, nil))
	for _, want := range []string{
		"本机检查　数据目录可写入",
		"网络检查　加速镜像（R2）",
		"网络检查　GitHub 组件文件",
		"网络检查　Hugging Face 模型文件",
		"HTTP 200 · 音频",
		"首字节",
		"3 个固定公开样本均可读到数据，仅说明当前可读取",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("network check missing %q:\n%s", want, text)
		}
	}
	if len(reqs) != len(diagCheckEndpoints) {
		t.Fatalf("requested %d endpoints, want %d", len(reqs), len(diagCheckEndpoints))
	}
	for _, r := range reqs {
		if got := r.Header.Get("Range"); got != "bytes=0-32767" {
			t.Fatalf("Range = %q", got)
		}
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatalf("credentials sent: %v", r.Header)
		}
	}
}

func TestDiagCheckNetworkFakeHTMLRejected(t *testing.T) {
	dir := diagCheckTestDataDir(t)
	bodies := []string{
		"<!doctype html><html><form action=\"/login\">secret-token</form></html>",
		"plain body served as html",
	}
	var i int
	var mu sync.Mutex
	diagCheckUseFake(t, diagCheckFakeTransport(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		body := bodies[i%len(bodies)]
		i++
		mu.Unlock()
		return diagCheckFakeResponse(r, 200, "text/html; charset=utf-8", []byte(body)), nil
	}))

	text := diagCheckTestLines(diagCheckSelected(context.Background(), dir, nil))
	if !strings.Contains(text, "返回网页而非媒体") {
		t.Fatalf("HTML response not rejected:\n%s", text)
	}
	if !strings.Contains(text, "3 个固定公开样本均未通过，原因待确认") {
		t.Fatalf("HTML conclusion wrong:\n%s", text)
	}
	for _, secret := range []string{"secret-token", "<html", "login"} {
		if strings.Contains(text, secret) {
			t.Fatalf("network check leaked body %q:\n%s", secret, text)
		}
	}
}

func TestDiagCheckNetworkFakeOneSourceFails(t *testing.T) {
	dir := diagCheckTestDataDir(t)
	diagCheckUseFake(t, diagCheckFakeTransport(func(r *http.Request) (*http.Response, error) {
		if !strings.Contains(r.URL.Host, "huggingface") {
			return diagCheckFakeResponse(r, 200, "application/octet-stream", bytes.Repeat([]byte("x"), 128)), nil
		}
		return nil, errors.New("dial tcp 10.0.0.1:443: connect: connection refused")
	}))

	text := diagCheckTestLines(diagCheckSelected(context.Background(), dir, nil))
	if !strings.Contains(text, "1 个公开样本未完成，不足以判断本机网络") {
		t.Fatalf("one failed source over-claimed:\n%s", text)
	}
	for _, secret := range []string{"10.0.0.1", "connection refused", "dial tcp"} {
		if strings.Contains(text, secret) {
			t.Fatalf("network check leaked error %q:\n%s", secret, text)
		}
	}
}

func TestDiagCheckNetworkFakeBothFail(t *testing.T) {
	dir := diagCheckTestDataDir(t)
	diagCheckUseFake(t, diagCheckFakeTransport(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("net/http: TLS handshake timeout at 192.168.1.9")
	}))

	text := diagCheckTestLines(diagCheckSelected(context.Background(), dir, nil))
	if !strings.Contains(text, "3 个固定公开样本均未完成，原因待确认") {
		t.Fatalf("both failed conclusion wrong:\n%s", text)
	}
	if strings.Contains(text, "192.168.1.9") || strings.Contains(text, "TLS handshake") {
		t.Fatalf("network check leaked raw error:\n%s", text)
	}
}

func TestDiagCheckNetworkFakeHTTP403(t *testing.T) {
	dir := diagCheckTestDataDir(t)
	diagCheckUseFake(t, diagCheckFakeTransport(func(r *http.Request) (*http.Response, error) {
		return diagCheckFakeResponse(r, 403, "text/plain", []byte("forbidden")), nil
	}))
	text := diagCheckTestLines(diagCheckSelected(context.Background(), dir, nil))
	if !strings.Contains(text, "需要登录或拒绝访问（HTTP 403）") {
		t.Fatalf("HTTP 403 not reported safely:\n%s", text)
	}
	if !strings.Contains(text, "3 个固定公开样本均未通过，原因待确认") {
		t.Fatalf("HTTP 403 conclusion wrong:\n%s", text)
	}
	if strings.Contains(text, "forbidden") {
		t.Fatalf("response body leaked:\n%s", text)
	}
}

func TestDiagCheckNetworkFakeTimeoutIncomplete(t *testing.T) {
	dir := diagCheckTestDataDir(t)
	var calls int
	var mu sync.Mutex
	diagCheckUseFake(t, diagCheckFakeTransport(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		<-r.Context().Done()
		return nil, r.Context().Err()
	}))
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	text := diagCheckTestLines(diagCheckSelected(ctx, dir, nil))
	if !strings.Contains(text, "未测完") || !strings.Contains(text, "超时（未测完）") {
		t.Fatalf("timeout not marked incomplete:\n%s", text)
	}
	if strings.Contains(text, "3 个固定公开样本均未完成") {
		t.Fatalf("incomplete check inferred a network cause:\n%s", text)
	}
	mu.Lock()
	got := calls
	mu.Unlock()
	if got > 1 {
		t.Fatalf("kept requesting after budget ended: %d calls", got)
	}
}

func TestDiagCheckSelectedCancelledBeforeNetwork(t *testing.T) {
	dir := diagCheckTestDataDir(t)
	var calls int
	diagCheckUseFake(t, diagCheckFakeTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		return diagCheckFakeResponse(r, 200, "audio/mpeg", []byte("a")), nil
	}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	text := diagCheckTestLines(diagCheckSelected(ctx, dir, nil))
	if !strings.Contains(text, "已取消") {
		t.Fatalf("cancel not reported:\n%s", text)
	}
	if calls != 0 {
		t.Fatalf("network accessed after cancellation: %d calls", calls)
	}
}

func TestDiagCheckRedirectPolicy(t *testing.T) {
	r2Initial, _ := http.NewRequest(http.MethodGet, diagCheckEndpoints[0].url, nil)
	r2Same, _ := http.NewRequest(http.MethodGet, "https://assets.alexgilfoyle.uk/other", nil)
	if err := diagCheckRedirect(r2Same, []*http.Request{r2Initial}); err != nil {
		t.Fatalf("R2 same-host HTTPS redirect rejected: %v", err)
	}
	r2Evil, _ := http.NewRequest(http.MethodGet, "https://evil.example/x", nil)
	if err := diagCheckRedirect(r2Evil, []*http.Request{r2Initial}); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("R2 cross-host redirect allowed: %v", err)
	}
	initial, _ := http.NewRequest(http.MethodGet, diagCheckEndpoints[1].url, nil)
	cross, _ := http.NewRequest(http.MethodGet, "https://evil.example/x", nil)
	if err := diagCheckRedirect(cross, []*http.Request{initial}); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("cross-host redirect allowed: %v", err)
	}
	plain, _ := http.NewRequest(http.MethodGet, "http://github.com/x", nil)
	if err := diagCheckRedirect(plain, []*http.Request{initial}); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("http redirect allowed: %v", err)
	}
	if err := diagCheckRedirect(initial, []*http.Request{initial, initial}); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("redirect limit not enforced: %v", err)
	}
	same, _ := http.NewRequest(http.MethodGet, "https://release-assets.githubusercontent.com/other", nil)
	same.Header.Set("Authorization", "Bearer secret")
	same.Header.Set("Cookie", "session=secret")
	if err := diagCheckRedirect(same, []*http.Request{initial}); err != nil {
		t.Fatalf("github release HTTPS redirect rejected: %v", err)
	}
	if same.Header.Get("Authorization") != "" || same.Header.Get("Cookie") != "" {
		t.Fatalf("redirect kept credentials: %v", same.Header)
	}
	hfInitial, _ := http.NewRequest(http.MethodGet, diagCheckEndpoints[2].url, nil)
	hfRedirect, _ := http.NewRequest(http.MethodGet, "https://cdn-lfs.huggingface.co/x", nil)
	if err := diagCheckRedirect(hfRedirect, []*http.Request{hfInitial}); err != nil {
		t.Fatalf("huggingface CDN redirect rejected: %v", err)
	}
	hfEvil, _ := http.NewRequest(http.MethodGet, "https://evil.example/x", nil)
	if err := diagCheckRedirect(hfEvil, []*http.Request{hfInitial}); !errors.Is(err, http.ErrUseLastResponse) {
		t.Fatalf("huggingface unrelated redirect allowed: %v", err)
	}
}

func TestDiagCheckNetworkFakeRedirectStops(t *testing.T) {
	dir := diagCheckTestDataDir(t)
	var calls int
	var mu sync.Mutex
	diagCheckUseFake(t, diagCheckFakeTransport(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		calls++
		mu.Unlock()
		resp := diagCheckFakeResponse(r, 302, "text/html", nil)
		resp.Header.Set("Location", "https://evil.example/redirect")
		return resp, nil
	}))
	text := diagCheckTestLines(diagCheckSelected(context.Background(), dir, nil))
	if !strings.Contains(text, "重定向受限（HTTP 302）") {
		t.Fatalf("redirect not reported as limited:\n%s", text)
	}
	mu.Lock()
	got := calls
	mu.Unlock()
	if got != len(diagCheckEndpoints) {
		t.Fatalf("redirect followed to another host: %d calls", got)
	}
}

func TestDiagCheckDeterministic(t *testing.T) {
	dir := diagCheckTestDataDir(t)
	ops := []diagOp{
		{ID: "w1", Kind: "download", Source: "课程音频", Stage: "等待组件", Status: "waiting", Dependency: "识别模型"},
		{ID: "w2", Kind: "download", Source: "课程音频", Stage: "等待组件", Status: "waiting", Dependency: "磁盘"},
	}
	a := diagCheckPaths(context.Background(), dir, ops)
	b := diagCheckPaths(context.Background(), dir, ops)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("check output changed between runs:\n%q\n%q", a, b)
	}
}
