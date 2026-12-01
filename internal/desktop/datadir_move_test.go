package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"earloop/internal/library"
	"earloop/internal/study"
)

// movableData is a default data folder under base with a library holding one
// episode downloaded into its media folder.
func movableData(t *testing.T) (base, dir, media string) {
	t.Helper()
	base = t.TempDir()
	dir = DefaultDataDir(base)
	if err := os.MkdirAll(filepath.Join(dir, "media"), 0o700); err != nil {
		t.Fatal(err)
	}
	media = filepath.Join(dir, "media", "talk.mp3")
	if err := os.WriteFile(media, []byte("audio"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "tools"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tools", "yt-dlp"), []byte("tool"), 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := library.Open(filepath.Join(dir, "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	ep := study.Episode{ID: "e", Title: "Talk", MediaPath: media, TranscriptVersion: "v", Segments: []study.Segment{{ID: "a", Start: 0, End: 1, Text: "Hi."}}}
	if err := store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	return base, dir, media
}

func TestDataFolderMovesAtTheNextStart(t *testing.T) {
	base, dir, media := movableData(t)
	target := filepath.Join(t.TempDir(), "elsewhere")
	if err := ScheduleMove(base, dir, target); err != nil {
		t.Fatal(err)
	}
	if ResolveDataDir(base) != target || PendingMove(base) != target {
		t.Fatalf("resolved %s, pending %s", ResolveDataDir(base), PendingMove(base))
	}
	if !exists(media) {
		t.Fatal("nothing moves before the next start")
	}
	if err := ApplyPendingMove(base); err != nil {
		t.Fatal(err)
	}
	if PendingMove(base) != "" || ResolveDataDir(base) != target {
		t.Fatal("the move is done and the new folder is the data folder")
	}
	moved := filepath.Join(target, "media", "talk.mp3")
	if !exists(moved) || !exists(filepath.Join(target, "tools", "yt-dlp")) || exists(media) {
		t.Fatal("media and tools move with the library")
	}
	if !exists(locationPath(base)) {
		t.Fatal("the location file stays where it is always looked for")
	}
	store, err := library.Open(filepath.Join(target, "library.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	items, err := store.List()
	if err != nil || len(items) != 1 || items[0].Episode.MediaPath != moved {
		t.Fatalf("the library must point at the new place: %+v %v", items, err)
	}

	// And back to the default folder.
	if err := ScheduleMove(base, target, dir); err != nil {
		t.Fatalf("the default folder holds only the location file: %v", err)
	}
	store.Close()
	if err := ApplyPendingMove(base); err != nil || !exists(media) {
		t.Fatalf("back to the default: %v", err)
	}
}

func TestDataFolderChoiceIsChecked(t *testing.T) {
	_, dir, _ := movableData(t)
	taken := t.TempDir()
	os.WriteFile(filepath.Join(taken, "a.txt"), []byte("x"), 0o600)
	for name, target := range map[string]string{
		"relative":  "data",
		"same":      dir,
		"inside":    filepath.Join(dir, "sub"),
		"parent":    filepath.Dir(dir),
		"not empty": taken,
	} {
		if err := CheckNewDataDir(dir, target); err == nil {
			t.Errorf("%s: %s must be refused", name, target)
		}
	}
	fresh := filepath.Join(t.TempDir(), "new", "folder")
	if err := CheckNewDataDir(dir, fresh); err != nil {
		t.Fatalf("a folder that does not exist yet is fine: %v", err)
	}
}

func TestFailedMovePutsEverythingBack(t *testing.T) {
	base, dir, media := movableData(t)
	target := filepath.Join(t.TempDir(), "blocked")
	// A file where the media folder would go: the move of that entry fails
	// after the others went through.
	if err := os.MkdirAll(filepath.Join(target, "media", "talk.mp3"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "media", "talk.mp3", "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeLocation(base, dataLocation{Dir: target, MoveFrom: dir}); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPendingMove(base); err == nil {
		t.Fatal("the move must fail")
	}
	if ResolveDataDir(base) != dir || PendingMove(base) != "" {
		t.Fatalf("the old folder stays the data folder: %s", ResolveDataDir(base))
	}
	if !exists(media) || !exists(filepath.Join(dir, "library.sqlite")) || !exists(filepath.Join(dir, "tools", "yt-dlp")) {
		t.Fatal("what was moved must be back")
	}
	if failure := TakeMoveFailure(base); !strings.Contains(failure, "没有迁移") {
		t.Fatalf("failure = %q", failure)
	}
	if TakeMoveFailure(base) != "" {
		t.Fatal("the failure is told once")
	}
}

func TestSettingsMoveTheDataFolder(t *testing.T) {
	base, dir, _ := movableData(t)
	a, _ := newProviderApp(t)
	a.page, a.settingsTab = pageSettings, settingsData
	a.dataDir, a.configBase = dir, base
	tt := newTester(a, 1280, 800)
	tt.Frame()
	if !tt.HasText("更改位置…") || tt.HasText("恢复默认位置") {
		t.Fatal("the default folder can be changed, and is already the default")
	}
	target := filepath.Join(t.TempDir(), "elsewhere")
	a.scheduleDataDir(target)
	tt.Frame()
	if !tt.HasText(target) || !tt.HasText("退出应用") || tt.HasText("更改位置…") {
		t.Fatal("a scheduled move shows where the data goes")
	}
	if err := tt.Click("取消更改"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if PendingMove(base) != "" || ResolveDataDir(base) != dir || !tt.HasText("更改位置…") {
		t.Fatal("cancelling leaves the data where it is")
	}
	a.configBase = ""
	tt.Frame()
	if tt.HasText("更改位置…") {
		t.Fatal("a folder given on the command line cannot be changed")
	}
}
