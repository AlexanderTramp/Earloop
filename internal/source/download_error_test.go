package source

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
)

func TestDownloadErrorKeepsUnwrapAndClassifiesRealErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		op   DownloadOp
		code string
	}{
		{"permission", &os.PathError{Op: "rename", Path: "/private/a.part", Err: syscall.EACCES}, DownloadOpRename, "DL-RENAME-EACCES"},
		{"space", &os.PathError{Op: "write", Path: "/private/a.part", Err: syscall.ENOSPC}, DownloadOpWrite, "DL-WRITE-ENOSPC"},
		{"readonly", &os.PathError{Op: "mkdir", Path: "/private/dir", Err: syscall.EROFS}, DownloadOpMkdir, "DL-MKDIR-EROFS"},
		{"other", &os.PathError{Op: "close", Path: "/private/a.part", Err: syscall.EIO}, DownloadOpClose, "DL-CLOSE-OTHER"},
	}
	for _, tc := range cases {
		wrapped := downloadErr(tc.op, tc.err)
		var de *DownloadError
		if !errors.As(wrapped, &de) {
			t.Fatalf("%s: not a DownloadError: %v", tc.name, wrapped)
		}
		if de.Op != tc.op || de.Code() != tc.code {
			t.Fatalf("%s: got op=%q code=%q, want %q %q", tc.name, de.Op, de.Code(), tc.op, tc.code)
		}
		if wrapped.Error() != tc.err.Error() {
			t.Fatalf("%s: error text changed: %q vs %q", tc.name, wrapped.Error(), tc.err.Error())
		}
		if tc.name == "permission" && !errors.Is(wrapped, fs.ErrPermission) {
			t.Fatal("permission error lost fs.ErrPermission through unwrap")
		}
		if got := DownloadErrorCode(wrapped); got != tc.code {
			t.Fatalf("%s: DownloadErrorCode = %q, want %q", tc.name, got, tc.code)
		}
	}
}

func TestDownloadMkdirFailureIsTyped(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Download(context.Background(), http.DefaultClient, "https://example.com/a.mp3", blocker, nil)
	var de *DownloadError
	if !errors.As(err, &de) || de.Op != DownloadOpMkdir {
		t.Fatalf("mkdir failure = %v, want DownloadError mkdir", err)
	}
}

// The local rename really fails because the destination becomes a directory
// while the temporary file is being written.
func TestDownloadRealRenameFailureIsTyped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write([]byte("rename-me"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	obstructed := false
	var finalPath string
	var events []DownloadPhase
	var mu sync.Mutex
	ctx := WithDownloadEvents(context.Background(), func(ev DownloadEvent) {
		mu.Lock()
		events = append(events, ev.Phase)
		mu.Unlock()
		if obstructed || ev.Phase != DownloadPhaseReceive {
			return
		}
		matches, _ := filepath.Glob(filepath.Join(dir, "*.part"))
		if len(matches) == 0 {
			return
		}
		obstructed = true
		finalPath = strings.TrimSuffix(matches[0], ".part")
		if err := os.Mkdir(finalPath, 0o700); err != nil {
			t.Fatalf("make rename destination a directory: %v", err)
		}
	})
	gotPath, err := Download(ctx, srv.Client(), srv.URL+"/ep.mp3", dir, nil)
	if err == nil {
		t.Fatal("download succeeded although the rename destination was a directory")
	}
	if !obstructed {
		t.Fatal("progress callback never created the rename obstacle")
	}
	var de *DownloadError
	if !errors.As(err, &de) {
		t.Fatalf("real rename failure is not typed: %v", err)
	}
	if de.Op != DownloadOpRename || !strings.HasPrefix(de.Code(), "DL-RENAME-") {
		t.Fatalf("rename failure = op %q code %q", de.Op, de.Code())
	}
	if strings.TrimSpace(err.Error()) == "" {
		t.Fatal("rename failure lost its error text")
	}
	if gotPath == "" || gotPath != finalPath {
		t.Fatalf("rename failure returned path %q, want the original final path %q", gotPath, finalPath)
	}
	foundReceive := false
	for _, phase := range events {
		if phase == DownloadPhaseReceive {
			foundReceive = true
		}
		if phase == DownloadPhaseSaved {
			t.Fatal("a saved event was emitted after the rename failed")
		}
	}
	if !foundReceive {
		t.Fatalf("no receive event before the rename failure: %v", events)
	}
	if parts, _ := filepath.Glob(filepath.Join(dir, "*.part")); len(parts) != 0 {
		t.Fatalf("temporary file left behind: %v", parts)
	}
}

func TestDownloadObserverRecordsStagesAndCache(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Write([]byte("cached-audio"))
	}))
	defer srv.Close()
	dir := t.TempDir()
	var mu sync.Mutex
	var phases []DownloadPhase
	ctx := WithDownloadEvents(context.Background(), func(ev DownloadEvent) {
		if ev.Err != nil {
			return
		}
		mu.Lock()
		phases = append(phases, ev.Phase)
		mu.Unlock()
	})
	url := srv.URL + "/ep.mp3?token=private-token"
	if _, err := Download(ctx, srv.Client(), url, dir, nil); err != nil {
		t.Fatal(err)
	}
	has := func(list []DownloadPhase, want DownloadPhase) bool {
		for _, phase := range list {
			if phase == want {
				return true
			}
		}
		return false
	}
	for _, want := range []DownloadPhase{DownloadPhaseDirectory, DownloadPhaseFile, DownloadPhaseReceive, DownloadPhaseSaved} {
		if !has(phases, want) {
			t.Fatalf("first download lacks phase %q: %v", want, phases)
		}
	}
	mu.Lock()
	phases = nil
	mu.Unlock()
	if _, err := Download(ctx, srv.Client(), url, dir, nil); err != nil {
		t.Fatal(err)
	}
	if len(phases) == 0 || phases[len(phases)-1] != DownloadPhaseCache {
		t.Fatalf("second download did not report a cache hit: %v", phases)
	}
}

func TestDownloadHeadFinishReadFailureIsTyped(t *testing.T) {
	body := []byte(strings.Repeat("x", 4000))
	srv := rangedServer(t, body, true)
	dir := t.TempDir()
	p, err := DownloadHead(context.Background(), srv.Client(), srv.URL+"/ep.mp3", dir, 1000, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(p.Path); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var phases []DownloadPhase
	ctx := WithDownloadEvents(context.Background(), func(ev DownloadEvent) {
		mu.Lock()
		phases = append(phases, ev.Phase)
		mu.Unlock()
	})
	_, err = p.Finish(ctx, srv.Client(), nil)
	var de *DownloadError
	if !errors.As(err, &de) || de.Op != DownloadOpRead {
		t.Fatalf("missing start read failure = %v, want DownloadError read", err)
	}
	for _, phase := range phases {
		if phase == DownloadPhaseSaved {
			t.Fatal("saved event emitted after the read failure")
		}
	}
}
