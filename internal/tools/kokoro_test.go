package tools

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	kokoroValidBz2  = "QlpoOTFBWSZTWY+NSwUAAxrfgMmEQAP/377v31D/799QCOhAAe4ZqYCSgjSn6TUGgAAAD0m1Bpp6h6nqbSaZBik8kyoPRBo0aaDEAMmmTQAMIMcwJiaDCZMmTIwmCaaZGJgCGARSEkGnqMgD1GmgAA0AADQGmjLV5ZFQxD7GuNQS2ExATJFODA3pqZ30tgIId0Ot7mogN/WrvX536ou1Uv0J2vhAmLabBA1iqcUJSnjsp0iiBbC2gQipAIECHimrh1fRA+ED2SdpAzPQnjez7zJE9vaywlAkRBBLeFkgacIieaBdQJCInJxnOamDBe15mCfZ19NYCAGRAC4uOstZPRAIEUIwR5M5ACEO4xqZTnCU3iGd2lHbYkzNIdF1Eko2CpGIFNAkYvqKdISjWMZCIk1sZXTSCXbp4seK+pc1eEayqMX1+Nb32fJPquHh4S92ap4Kiv8VeIYPsKdYNsp0HVggDrrkAdBNKKUA1AfiXhhut9Uo2os9nebhs+VF6BJj97nIk1VQoiRNmREJ0BRkWkr019El1u5nYzOzQ9zHucPlQGpcQM5xCESQNOpqYlE0ykCRSKq8KBZ4Z9iBY4WyJoGFMkK0CutAuSy4TEzQLdjkMEjHHGogSvIGTWlxAtZuJAhAqrpDdSgU2VV/xdyRThQkI+NSwUA="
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

func TestKokoroAssetIsPinned(t *testing.T) {
	for _, platform := range []struct{ goos, goarch string }{{"darwin", "arm64"}, {"darwin", "amd64"}, {"windows", "amd64"}, {"linux", "amd64"}} {
		asset, ok := DefaultAssets(platform.goos, platform.goarch)[KokoroModel]
		if !ok {
			t.Fatalf("%s/%s: missing %s", platform.goos, platform.goarch, KokoroModel)
		}
		direct := "https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/kokoro-multi-lang-v1_0.tar.bz2"
		wantURLs := []string{direct, "https://gh-proxy.com/" + direct, "https://ghproxy.net/" + direct}
		if len(asset.URLs) != len(wantURLs) {
			t.Fatalf("%s/%s: URLs = %v, want %v", platform.goos, platform.goarch, asset.URLs, wantURLs)
		}
		for i, want := range wantURLs {
			if asset.URLs[i] != want {
				t.Fatalf("%s/%s: URL %d = %q, want %q", platform.goos, platform.goarch, i, asset.URLs[i], want)
			}
		}
		if asset.SHA256 != "60703707bc05ccd48d60e1eb723f38b07d6e474795a0b6a588d7220400e0f7a4" || asset.Size != 349886476 {
			t.Fatalf("%s/%s: pin changed: %+v", platform.goos, platform.goarch, asset)
		}
		if asset.Archive != TarBz2 || filepath.Base(asset.Entry) != "model.onnx" {
			t.Fatalf("%s/%s: archive/entry wrong: %+v", platform.goos, platform.goarch, asset)
		}
		for _, want := range []string{"voices.bin", "tokens.txt", "espeak-ng-data/phondata", "espeak-ng-data/phontab", "espeak-ng-data/phonindex", "espeak-ng-data/en_dict", "lexicon-us-en.txt", "lexicon-gb-en.txt", "lexicon-zh.txt", "date-zh.fst", "number-zh.fst", "phone-zh.fst", "dict"} {
			found := false
			for _, required := range asset.Required {
				if strings.Contains(required, want) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("%s/%s: Required lacks %s: %v", platform.goos, platform.goarch, want, asset.Required)
			}
		}
	}
	if SherpaRuntime == "" {
		t.Fatal("SherpaRuntime constant is empty")
	}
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
	if path != wantPath || filepath.Base(path) != "model.onnx" {
		t.Fatalf("Ensure path = %q, want %q", path, wantPath)
	}
	if !sawDownload || !sawExtract {
		t.Fatalf("progress missing: download=%v extract=%v", sawDownload, sawExtract)
	}
	if found, ok := m.Find(KokoroModel); !ok || found != path || !m.Managed(KokoroModel) {
		t.Fatalf("Find = %q, %v, managed=%v", found, ok, m.Managed(KokoroModel))
	}
	base := filepath.Dir(path)
	for _, name := range []string{"model.onnx", "voices.bin", "tokens.txt", "lexicon-us-en.txt", "lexicon-gb-en.txt", "lexicon-zh.txt", "date-zh.fst", "number-zh.fst", "phone-zh.fst", "dict/zh.txt", "espeak-ng-data/phondata", "espeak-ng-data/phontab", "espeak-ng-data/phonindex", "espeak-ng-data/en_dict"} {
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

func TestKokoroRequiredRejectsEmptyNativeData(t *testing.T) {
	dir := t.TempDir()
	asset := DefaultAssets("darwin", "arm64")[KokoroModel]
	for _, name := range append([]string{asset.Entry}, asset.Required...) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/dict") {
			if err := os.MkdirAll(filepath.Join(p, "placeholder"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(p, "placeholder", "data"), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !verifyAssetDir(dir, asset) {
		t.Fatal("complete fixture was rejected")
	}
	for _, name := range []string{"espeak-ng-data/phondata", "espeak-ng-data/phontab", "espeak-ng-data/phonindex", "espeak-ng-data/en_dict"} {
		p := filepath.Join(dir, "kokoro-multi-lang-v1_0", filepath.FromSlash(name))
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if verifyAssetDir(dir, asset) {
			t.Fatalf("empty %s was accepted", name)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSafeTarBz2JoinRejectsAbsoluteBackslashAndTraversal(t *testing.T) {
	for _, name := range []string{"../evil", "/etc/passwd", "a/../../evil", `..\evil`, "C:/evil"} {
		if _, err := safeTarBz2Join("/safe/dir", name); err == nil {
			t.Fatalf("safeTarBz2Join accepted %q", name)
		}
	}
}

func TestSherpaRuntimeAssetsArePinned(t *testing.T) {
	const base = "https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.13.8/"
	cases := []struct {
		goos, goarch string
		url, sha     string
		size         int64
		root         string
		entry        string
		requireds    []string
	}{
		{"darwin", "arm64", base + "sherpa-onnx-v1.13.8-osx-arm64-shared-lib.tar.bz2", "ae77050cdae565496059d96f5ab33d77b397a0864282a4e4a26e3b3b3effb948", 8773198, "sherpa-onnx-v1.13.8-osx-arm64-shared-lib", "lib/libsherpa-onnx-c-api.dylib", []string{"lib/libonnxruntime.dylib"}},
		{"darwin", "amd64", base + "sherpa-onnx-v1.13.8-osx-x64-shared-lib.tar.bz2", "0f88371565a06372889c76266e253abd1b415fcc6f98232cabd968933efb0711", 10014197, "sherpa-onnx-v1.13.8-osx-x64-shared-lib", "lib/libsherpa-onnx-c-api.dylib", []string{"lib/libonnxruntime.dylib"}},
		{"windows", "amd64", base + "sherpa-onnx-v1.13.8-win-x64-shared-MT-Release-lib.tar.bz2", "b8eedf41bd6d3779218887b48367bb7a3ece5aaa7667f01f69ee823a12b0a9e7", 8032957, "sherpa-onnx-v1.13.8-win-x64-shared-MT-Release-lib", "lib/sherpa-onnx-c-api.dll", []string{"lib/onnxruntime.dll", "lib/onnxruntime_providers_shared.dll"}},
	}
	for _, tc := range cases {
		asset, ok := DefaultAssets(tc.goos, tc.goarch)[SherpaRuntime]
		if !ok {
			t.Fatalf("%s/%s: missing %s", tc.goos, tc.goarch, SherpaRuntime)
		}
		wantURLs := []string{tc.url, "https://gh-proxy.com/" + tc.url, "https://ghproxy.net/" + tc.url}
		if len(asset.URLs) != len(wantURLs) || asset.SHA256 != tc.sha || asset.Size != tc.size || asset.Archive != TarBz2 {
			t.Fatalf("%s/%s: runtime asset wrong: %+v", tc.goos, tc.goarch, asset)
		}
		for i, want := range wantURLs {
			if asset.URLs[i] != want {
				t.Fatalf("%s/%s: runtime URL %d = %q, want %q", tc.goos, tc.goarch, i, asset.URLs[i], want)
			}
		}
		if asset.Dir != "sherpa-onnx-v1.13.8" {
			t.Fatalf("%s/%s: runtime dir = %q, want dedicated sherpa directory", tc.goos, tc.goarch, asset.Dir)
		}
		if asset.Entry != tc.root+"/"+tc.entry || len(asset.Required) != len(tc.requireds) {
			t.Fatalf("%s/%s: runtime paths wrong: %+v", tc.goos, tc.goarch, asset)
		}
		for i, required := range tc.requireds {
			if asset.Required[i] != tc.root+"/"+required {
				t.Fatalf("%s/%s: runtime required %d = %q, want %q", tc.goos, tc.goarch, i, asset.Required[i], tc.root+"/"+required)
			}
		}
	}
}

func kokoroFileSHA256(t *testing.T, path string) string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// TestInstallLocalArchives installs real tar.bz2 packages from local files
// without using an external network. It is opt-in through
// EARLOOP_LOCAL_ARCHIVES (newline-separated paths, or name=path lines), or
// through EARLOOP_KOKORO_ARCHIVE and EARLOOP_SHERPA_ARCHIVE.
func TestInstallLocalArchives(t *testing.T) {
	var packages []struct{ name, path string }
	add := func(name, path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		packages = append(packages, struct{ name, path string }{name, path})
	}
	if raw := os.Getenv("EARLOOP_LOCAL_ARCHIVES"); strings.TrimSpace(raw) != "" {
		for _, line := range strings.Split(raw, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if name, path, ok := strings.Cut(line, "="); ok {
				add(strings.TrimSpace(name), path)
			} else {
				add("", line)
			}
		}
	}
	add(KokoroModel, os.Getenv("EARLOOP_KOKORO_ARCHIVE"))
	add(SherpaRuntime, os.Getenv("EARLOOP_SHERPA_ARCHIVE"))
	if len(packages) == 0 {
		t.Skip("set EARLOOP_LOCAL_ARCHIVES, EARLOOP_KOKORO_ARCHIVE or EARLOOP_SHERPA_ARCHIVE to test local archives")
	}

	assets := DefaultAssets(runtime.GOOS, runtime.GOARCH)
	for index, pkg := range packages {
		if pkg.name != "" {
			if _, ok := assets[pkg.name]; !ok {
				t.Fatalf("package %d: asset %q is not available on %s/%s", index, pkg.name, runtime.GOOS, runtime.GOARCH)
			}
			continue
		}
		got := kokoroFileSHA256(t, pkg.path)
		matched := ""
		for name, asset := range assets {
			if asset.Archive == TarBz2 && strings.EqualFold(asset.SHA256, got) {
				matched = name
				break
			}
		}
		if matched == "" {
			t.Fatalf("package %d: local archive SHA-256 does not match any pinned asset on %s/%s", index, runtime.GOOS, runtime.GOARCH)
		}
		packages[index].name = matched
	}

	for _, pkg := range packages {
		t.Run(pkg.name, func(t *testing.T) {
			info, err := os.Stat(pkg.path)
			if err != nil || !info.Mode().IsRegular() {
				t.Fatalf("local archive is not a regular file: %v", err)
			}
			localAssets := make(map[string]Asset, len(assets))
			for name, asset := range assets {
				localAssets[name] = asset
			}
			m := &Manager{Dir: t.TempDir(), HTTP: &http.Client{}, Assets: localAssets}
			asset := m.Assets[pkg.name]
			expectedSHA := asset.SHA256
			if got := kokoroFileSHA256(t, pkg.path); !strings.EqualFold(got, expectedSHA) {
				t.Fatal("local archive SHA-256 does not match the pinned asset")
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.ServeFile(w, r, pkg.path)
			}))
			defer srv.Close()
			asset.URLs = []string{srv.URL + "/archive"}
			m.Assets[pkg.name] = asset

			path, err := m.Ensure(t.Context(), pkg.name, nil)
			if err != nil {
				t.Fatal(err)
			}
			if path != m.path(asset) || !m.Managed(pkg.name) {
				t.Fatalf("Ensure path = %q, want managed %q", path, m.path(asset))
			}
			if found, ok := m.Find(pkg.name); !ok || found != path {
				t.Fatalf("Find = %q, %v, want %q", found, ok, path)
			}
			if info, err := os.Stat(path); err != nil || info.Size() == 0 {
				t.Fatalf("installed entry is missing: %v", err)
			}
			if pkg.name == KokoroModel && filepath.Base(path) != "model.onnx" {
				t.Fatalf("Kokoro entry = %q, want model.onnx", path)
			}
			if pkg.name == SherpaRuntime && !strings.Contains(filepath.Base(path), "sherpa-onnx-c-api") {
				t.Fatalf("Sherpa runtime entry = %q, want the c-api dynamic library", path)
			}
			if !verifyRequired(filepath.Join(m.Dir, asset.Dir), asset) {
				t.Fatal("installed archive lacks required resources")
			}
		})
	}
}
