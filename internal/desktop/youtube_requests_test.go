package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"earloop/internal/source"
	"earloop/internal/tools"
)

func TestYouTubeRateLimitPausesDownloadsAcrossRestarts(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	installFakeTools(t, a)
	ytdlp, ok := a.toolbox().Find(tools.YtDlp)
	if !ok {
		t.Fatal("fake yt-dlp was not found")
	}
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("EARLOOP_YTDLP_ARGS", argsFile)
	script := `#!/bin/sh
printf '%s\n' "$@" >> "$EARLOOP_YTDLP_ARGS"
echo "ERROR: [youtube] ZUk7GSNqLmQ: Video unavailable. This content isn't available, try again later. The current session has been rate-limited by YouTube for up to an hour." >&2
exit 1
`
	if err := os.WriteFile(ytdlp, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	video := source.YouTubeVideo("ZUk7GSNqLmQ")
	report := func(string) {}
	_, err := a.downloadVideo(t.Context(), report, video)
	if !errors.Is(err, source.ErrYouTubeRateLimited) || !strings.Contains(err.Error(), "后再试") || !strings.Contains(err.Error(), "ZUk7GSNqLmQ") {
		t.Fatalf("expected pause time and original error: %v", err)
	}
	logged := false
	for _, entry := range performanceEntries(t, a.dataDir) {
		if entry.Event == "download" && entry.Source == "youtube" && entry.Status == "failed" && strings.Contains(entry.Error, "rate-limited") {
			logged = true
		}
	}
	if !logged {
		t.Fatal("the failed video download was not recorded in the performance log")
	}
	args, err := os.ReadFile(argsFile)
	if err != nil || strings.Contains(string(args), "--sleep-requests") {
		t.Fatalf("yt-dlp must not pause between its own requests: %q, %v", args, err)
	}
	restarted := &app{store: a.store, dataDir: a.dataDir, tools: a.tools}
	for _, instance := range []*app{a, restarted} {
		_, err := instance.downloadVideo(t.Context(), report, video)
		if err == nil || !strings.Contains(err.Error(), "后再试") || errors.Is(err, source.ErrYouTubeRateLimited) {
			t.Fatalf("retry should stop locally: %v", err)
		}
	}
	got, err := os.ReadFile(argsFile)
	if err != nil || string(got) != string(args) {
		t.Fatalf("a retry during the pause started another yt-dlp command: %v", err)
	}
}

func TestManualYouTubeRetryClearsOnlyTheLocalPause(t *testing.T) {
	a := newImportTestApp(t, podcastServer(t))
	until := time.Now().Add(time.Hour).Format(time.RFC3339Nano)
	if err := a.store.Set(youtubePauseKey, until); err != nil {
		t.Fatal(err)
	}
	a.page, a.settingsTab = pageSettings, settingsSources
	tt := newTester(a, 1340, 900)
	if !tt.HasText("提前解除暂停") {
		t.Fatal("manual retry control is missing from settings")
	}
	tt.SetSize(1120, 760)
	if !tt.HasText("提前解除暂停") {
		t.Fatal("manual retry control is missing at the minimum window size")
	}
	requests := a.youtubeRequestState()
	next := time.Now().Add(time.Minute)
	requests.next = next
	tt.Scroll(700, 400, 0, 10000)
	if err := tt.Click("提前解除暂停"); err != nil {
		t.Fatal(err)
	}
	if requests.pausedUntil != (time.Time{}) || !requests.next.Equal(next) {
		t.Fatalf("manual retry cleared the request gap or kept the pause: %+v", requests)
	}
	if saved, err := a.store.Get(youtubePauseKey); err != nil || saved != "" {
		t.Fatalf("stored pause = %q, %v", saved, err)
	}
	if a.notice != "已允许重新请求 YouTube，请再点击要下载的视频。" {
		t.Fatalf("retry notice = %q", a.notice)
	}
	requests.next = time.Time{}
	for _, instance := range []*app{a, {store: a.store}} {
		finish, err := instance.beginYouTubeRequest(t.Context(), func(string) {})
		if err != nil {
			t.Fatalf("request stayed paused after manual retry: %v", err)
		}
		_ = finish(nil)
	}
}

func TestYouTubeRequestWaitsAreCancelable(t *testing.T) {
	a := &app{}
	report := func(string) {}
	finish, err := a.beginYouTubeRequest(t.Context(), report)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"等待上一项 YouTube 请求…", "等待 YouTube 请求间隔…"} {
		ctx, cancel := context.WithCancel(t.Context())
		resume, err := a.beginYouTubeRequest(ctx, func(status string) {
			if status != want {
				t.Errorf("wait status = %q, want %q", status, want)
			}
			cancel()
		})
		cancel()
		if resume != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellable wait: %v", err)
		}
		if want == "等待上一项 YouTube 请求…" {
			_ = finish(nil)
		}
	}
	a.youtubeRequests.next = time.Now().Add(-time.Second)
	next, err := a.beginYouTubeRequest(t.Context(), report)
	if err != nil {
		t.Fatal(err)
	}
	_ = next(nil)
}
