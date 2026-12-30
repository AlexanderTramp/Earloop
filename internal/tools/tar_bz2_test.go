package tools

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	kokoroValidBz2  = "QlpoOTFBWSZTWSsrjckAAzXfgMmEQAf/8L7v31D/799QCOhAAe5TMYCSgVPGoanqBoNNA0GjaTENNqNpMJoBopmhIAAAAAAGgAAAc0xMmTRhMExNMAmAQwRgRgEUmkQKflTNJ6j1P1TJvVNBhPUaAxAPUGan9sxY9SdO1FbGlAlxJiAlSMFNLb2JnjgbIIJL8nc90ogOPFd5cYxsjfm3GpNuUP0gVFyOAgcJaVK0nNME0rFUDImgWIYVEgECATsS5quaUBWgO9AaEPkQFGcdEm0L6mgOH9t7dBrBIiCCnKLRA0wiJ9UDQgUERNWs2Hrvy7NnsOOff023AgQQgXcc5Jib5RiA/iBjPSTW21vKU4Oa+DREaxakBE4luDARNmEpxMAY+GALM0J54xLc0BiyRFAiR5pqQPnCNFlNBAGCwR4NsGVbm2rGNZkjF9WKp76/ki8e3LJne+eDWOortZh5Chk04/fZBhBltAYOFAW0sKMKAagNKVOPXf9Uo4UV5XZHDbGxFmQh75tbkQoVpREiXaiIWEBa1KZWZZUBm0pk/f5190R3RurMVmStqB486BwO4QiiBrsbGKRKd5AoVqIUsv2oGH01YIGDtdUSgbUzhegX3IG9S+E3MoGjBzMFC0QyjFUCnEgZ7k3kC3g3IEIFl1Yd9KhXzKr/xdyRThQkCsrjckA="
	kokoroMissing   = "QlpoOTFBWSZTWanms3QAApV/gMmAAQBAA//Pvm/fUP/v31AI6EABq5MVgkoTVP1GT1NEaD1DQGg09I0ZMmhjQmjQSQhGqeoAGgbUAAAAAAGhzTEyZNGEwTE0wCYBDBGBGARSRBBgjQDJphBkNAAyaZAxu2YfXUk7O2cQt5IpwYG3sLL9LYAlDxg4nQkkdHLYvfDJr75Xy90JkLSEK2xoHegzw2ohXBchMgUgEYF9w0ZUc6OYOSgjVyk1LM/U0ibaLsAREEFzAjJHghADIjXRkIAYsXacOPHbwwc0YyABtXWUMY4FWHZYfpCYfjKRdVrZFa0tnmSQqq0mwUQmUBJ4sq0wkUYqhNZWkWzQXseXFkW3NgGs861aTN8ZpM/0SuINxQ+5JIvax0+ePuSD7TK9kktsewey4hX7iF3ipClCahVC8tejGivoDTkdhc2XYE0H5dOtwPnIqVAbUShMhR1FYmhbB+j+P5sTx+RBKaFgz0LNMQkzoWCZMZ2gLkJyTTsVIVGXgoQqCpUMchVBKEUKMUK02ywNychTcRsMEqaUp0ZWkdmoFdGjuakYRoVJ4LAThPcUA1i7kinChIVPNZug"
	kokoroTraversal = "QlpoOTFBWSZTWfRjUVoAAFt/gMmAAADAAf8ANAAIAGoAXkAICCAAVDSjTINDBGCep6CSUZABoNMgH3dxQhBs5CEY9QsIX21oEMDGGXLZvE9hE8yEVCUevFsmlFC9DO5iX6M9TdpEQGBdyRThQkPRjUVo"
	kokoroAbsolute  = "QlpoOTFBWSZTWRVe2SIAAFz9gMmAAADAA/8ANCBqBt5ACAggAFQ0poA00aaB6IHpqCSkNA0BoAGgfduIkIMZEIRfB8491EyBDAYQ4ZZa0TWCDYQZtvB3D6rTWNI750SHUjs9QIhYTXFs1a8iID8XckU4UJAVXtki"
	kokoroSymlink   = "QlpoOTFBWSZTWdCEGdkAArr/gMmABABAA//Pvu/fUP/v39AI6EABvBtgEJJ+qepkaABhMIAZADIeoyZDTQIQaKbU0GQGQBoAaAMgAABzAmJoMJkyZMjCYJppkYmAIYBFIgk9MpP1TagbIyho0DaCDJ6DIyjTam3+c/R4Ad0Ufq9RrEz8vLL49EZ4qEavpVx0N6qpmyW8GbLTGairNRLvFkjVvguAmYJVOSU6ImLhDCLAikALCugMfhk7Re8XSE6hb+0nXpdUyRO098BvQmmcoIOLjRkL64FA7hcQsgUDk5DmMPNly85zzlYKBLhyk4LQzQ2QE4Z7BYOiEXVk2xh1sUCUKaJ1IgLBkEYAIyhATCkSOCFtGIAIQUEBMelRUJNI4iGflB1g5j82gYyE6CNiKheIgiICSPplb0yinVb1EyjzRguKL4pjFFUeoX7UI/Ic4ZxZC7OweTo2d9XSP9t8A16J/mcq7gurKdHX1TSnzu62CGDxSwMIt2t3C3BiCnV5HlG2c48ZzOCoXHeLidqsSF36WliUTC0WRRFN2sXJ1+jGLjdbjiYu5rCAuFuuFvluwFG1oFrw42TBKlK6Ba58ItlyXi1721H5yFqssqh3kpCniEA/4u5IpwoSGhCDOyA="
)

func kokoroFixture(t *testing.T, encoded string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func kokoroManager(t *testing.T, body []byte) *Manager {
	t.Helper()
	root := t.TempDir()
	m := &Manager{Dir: filepath.Join(root, "tools"), HTTP: &http.Client{}, Assets: DefaultAssets("darwin", "arm64")}
	asset := m.Assets[KokoroModel]
	asset.SHA256 = sum(body)
	asset.Size = int64(len(body))
	m.Assets[KokoroModel] = asset
	return m
}

func withKokoroServer(t *testing.T, m *Manager, body []byte) {
	t.Helper()
	s := server(t, map[string][]byte{"/kokoro.tar.bz2": body})
	asset := m.Assets[KokoroModel]
	asset.URLs = []string{s.URL + "/kokoro.tar.bz2"}
	m.Assets[KokoroModel] = asset
}

func TestKokoroTarBz2InstallsAtomicallyWithCompleteResources(t *testing.T) {
	body := kokoroFixture(t, kokoroValidBz2)
	m := kokoroManager(t, body)
	withKokoroServer(t, m, body)
	asset := m.Assets[KokoroModel]
	var sawDownload, sawExtract bool
	path, err := m.Ensure(t.Context(), KokoroModel, func(label string, done, total int64) {
		if strings.HasPrefix(label, "下载源：") && done > 0 {
			sawDownload = true
		}
		if label == "正在解压模型…" {
			sawExtract = true
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(m.Dir, asset.Dir, filepath.FromSlash(asset.Entry))
	if path != wantPath || filepath.Base(path) != "model.int8.onnx" {
		t.Fatalf("Ensure path = %q, want %q", path, wantPath)
	}
	if !sawDownload || !sawExtract {
		t.Fatalf("progress missing: download=%v extract=%v", sawDownload, sawExtract)
	}
	if found, ok := m.Find(KokoroModel); !ok || found != path || !m.Managed(KokoroModel) {
		t.Fatalf("Find = %q, %v, managed=%v", found, ok, m.Managed(KokoroModel))
	}
	base := filepath.Dir(path)
	for _, name := range []string{"model.int8.onnx", "voices.bin", "tokens.txt", "lexicon-us-en.txt", "lexicon-gb-en.txt", "lexicon-zh.txt", "date-zh.fst", "number-zh.fst", "phone-zh.fst", "dict/zh.txt", "espeak-ng-data/phondata", "espeak-ng-data/phontab", "espeak-ng-data/phonindex", "espeak-ng-data/en_dict"} {
		info, err := os.Stat(filepath.Join(base, filepath.FromSlash(name)))
		if err != nil || info.Size() == 0 {
			t.Fatalf("resource %s is missing: %v", name, err)
		}
	}
	for _, pattern := range []string{"extract-*", "download-*", asset.Dir + ".old"} {
		matches, _ := filepath.Glob(filepath.Join(m.Dir, pattern))
		if len(matches) != 0 {
			t.Fatalf("temporary paths left behind: %v", matches)
		}
	}

	// Removing one required resource makes the installed copy incomplete, so
	// Ensure stages and swaps in a complete copy atomically instead of trusting
	// the leftover entry file.
	if err := os.Remove(filepath.Join(base, "lexicon-gb-en.txt")); err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Find(KokoroModel); ok {
		t.Fatal("an incomplete installation was reported as found")
	}
	reinstalled, err := m.Ensure(t.Context(), KokoroModel, nil)
	if err != nil {
		t.Fatal(err)
	}
	if reinstalled != path {
		t.Fatalf("reinstalled path = %q, want %q", reinstalled, path)
	}
	if _, err := os.Stat(filepath.Join(base, "lexicon-gb-en.txt")); err != nil {
		t.Fatal("reinstall did not restore the required resource")
	}
}

func TestKokoroTarBz2RejectsUnsafeAndIncompleteArchives(t *testing.T) {
	valid := kokoroFixture(t, kokoroValidBz2)
	cases := []struct {
		name string
		body []byte
	}{
		{"traversal", kokoroFixture(t, kokoroTraversal)},
		{"absolute", kokoroFixture(t, kokoroAbsolute)},
		{"symlink", kokoroFixture(t, kokoroSymlink)},
		{"missing", kokoroFixture(t, kokoroMissing)},
		{"truncated", valid[:len(valid)/2]},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := kokoroManager(t, tc.body)
			withKokoroServer(t, m, tc.body)
			root := filepath.Dir(m.Dir)
			if _, err := m.Ensure(t.Context(), KokoroModel, nil); err == nil {
				t.Fatal("bad archive was installed")
			}
			if _, ok := m.Find(KokoroModel); ok {
				t.Fatal("bad archive became findable")
			}
			asset := m.Assets[KokoroModel]
			if _, err := os.Stat(filepath.Join(m.Dir, asset.Dir)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("failed install left its final directory: %v", err)
			}
			if _, err := os.Stat(filepath.Join(root, "escape.txt")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("archive escaped the install root: %v", err)
			}
			if _, err := os.Stat("/tmp/earloop-escape.txt"); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("absolute archive path escaped")
			}
			matches, _ := filepath.Glob(filepath.Join(m.Dir, "extract-*"))
			if len(matches) != 0 {
				t.Fatalf("failed install left staging dirs: %v", matches)
			}
		})
	}
}

func TestKokoroTarBz2CancellationDuringExtraction(t *testing.T) {
	body := kokoroFixture(t, kokoroValidBz2)
	m := kokoroManager(t, body)
	withKokoroServer(t, m, body)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	cancelled := false
	_, err := m.Ensure(ctx, KokoroModel, func(label string, done, total int64) {
		if label == "正在解压模型…" && !cancelled {
			cancelled = true
			cancel()
		}
	})
	if err == nil {
		t.Fatal("cancelled extraction succeeded")
	}
	if !cancelled || !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, cancelled=%v", err, cancelled)
	}
	if _, ok := m.Find(KokoroModel); ok {
		t.Fatal("cancelled extraction was installed")
	}
	asset := m.Assets[KokoroModel]
	if _, err := os.Stat(filepath.Join(m.Dir, asset.Dir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled extraction left final directory: %v", err)
	}
	matches, _ := filepath.Glob(filepath.Join(m.Dir, "extract-*"))
	if len(matches) != 0 {
		t.Fatalf("cancelled extraction left staging dirs: %v", matches)
	}
}

func TestSafeTarBz2JoinRejectsAbsoluteBackslashAndTraversal(t *testing.T) {
	for _, name := range []string{"../evil", "/etc/passwd", "a/../../evil", `..\evil`, "C:/evil"} {
		if _, err := safeTarBz2Join("/safe/dir", name); err == nil {
			t.Fatalf("safeTarBz2Join accepted %q", name)
		}
	}
}
