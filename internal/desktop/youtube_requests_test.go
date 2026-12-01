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
	args, err := os.ReadFile(argsFile)
	if err != nil || !strings.Contains(string(args), "--sleep-requests\n0.75\n") {
		t.Fatalf("request pacing not passed to yt-dlp: %q, %v", args, err)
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
