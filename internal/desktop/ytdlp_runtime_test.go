package desktop

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"earloop/internal/source"
	"earloop/internal/tools"
)

// TestYouTubeVideosGetTheAppsScriptEngine guards the download of a YouTube
// video: yt-dlp is given bun from the app's tools folder, other sites get
// none, and a platform without a build of it is left alone.
func TestYouTubeVideosGetTheAppsScriptEngine(t *testing.T) {
	dir := t.TempDir()
	asset := tools.Asset{Dir: "bun-test", Entry: "bun", URLs: []string{"http://127.0.0.1:1/unused"}, SHA256: "x"}
	installed := filepath.Join(dir, asset.Dir, asset.Entry)
	if err := os.MkdirAll(filepath.Dir(installed), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(installed, []byte("bun"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := &app{}
	a.tools = &tools.Manager{Dir: dir, Assets: map[string]tools.Asset{tools.Bun: asset}}
	report := func(string) {}

	got, err := a.youtubeRuntime(context.Background(), report, source.YouTubeVideo("dQw4w9WgXcQ"))
	if err != nil || got != installed {
		t.Fatalf("a YouTube video needs the installed bun: %q, %v", got, err)
	}
	if got, err = a.youtubeRuntime(context.Background(), report, source.Video{ID: "x", PageURL: "https://www.bbc.co.uk/iplayer/episode/x"}); err != nil || got != "" {
		t.Fatalf("other sites need no script engine: %q, %v", got, err)
	}
	a.tools = &tools.Manager{Dir: dir, Assets: map[string]tools.Asset{}}
	if got, err = a.youtubeRuntime(context.Background(), report, source.YouTubeVideo("dQw4w9WgXcQ")); err != nil || got != "" {
		t.Fatalf("a platform without a bun build is left alone: %q, %v", got, err)
	}
}
