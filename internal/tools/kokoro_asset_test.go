package tools

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestKokoroAssetIsPinned(t *testing.T) {
	for _, platform := range []struct{ goos, goarch string }{{"darwin", "arm64"}, {"darwin", "amd64"}, {"windows", "amd64"}, {"linux", "amd64"}} {
		asset, ok := DefaultAssets(platform.goos, platform.goarch)[KokoroModel]
		if !ok {
			t.Fatalf("%s/%s: missing %s", platform.goos, platform.goarch, KokoroModel)
		}
		direct := "https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/kokoro-int8-multi-lang-v1_0.tar.bz2"
		wantURLs := []string{AssetsBaseURL + "/models/kokoro/kokoro-int8-multi-lang-v1_0.tar.bz2", direct, "https://gh-proxy.com/" + direct, "https://ghproxy.net/" + direct}
		if len(asset.URLs) != len(wantURLs) {
			t.Fatalf("%s/%s: URLs = %v, want %v", platform.goos, platform.goarch, asset.URLs, wantURLs)
		}
		for i, want := range wantURLs {
			if asset.URLs[i] != want {
				t.Fatalf("%s/%s: URL %d = %q, want %q", platform.goos, platform.goarch, i, asset.URLs[i], want)
			}
		}
		if asset.SHA256 != "986f8279096a8feeba7debbb229c9d878cb52caed46ad53279b2a0557bf121d7" || asset.Size != 132371493 {
			t.Fatalf("%s/%s: pin changed: %+v", platform.goos, platform.goarch, asset)
		}
		if asset.Archive != TarBz2 || filepath.Base(asset.Entry) != "model.int8.onnx" {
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
		p := filepath.Join(dir, "kokoro-int8-multi-lang-v1_0", filepath.FromSlash(name))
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

func TestSherpaRuntimeAssetsArePinned(t *testing.T) {
	const base = "https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.13.8/"
	cases := []struct {
		goos, goarch string
		r2, url, sha string
		size         int64
		root         string
		entry        string
		requireds    []string
	}{
		{"darwin", "arm64", AssetsBaseURL + "/tools/sherpa-onnx/v1.13.8/sherpa-onnx-v1.13.8-osx-arm64-shared-lib.tar.bz2", base + "sherpa-onnx-v1.13.8-osx-arm64-shared-lib.tar.bz2", "ae77050cdae565496059d96f5ab33d77b397a0864282a4e4a26e3b3b3effb948", 8773198, "sherpa-onnx-v1.13.8-osx-arm64-shared-lib", "lib/libsherpa-onnx-c-api.dylib", []string{"lib/libonnxruntime.dylib"}},
		{"darwin", "amd64", AssetsBaseURL + "/tools/sherpa-onnx/v1.13.8/sherpa-onnx-v1.13.8-osx-x64-shared-lib.tar.bz2", base + "sherpa-onnx-v1.13.8-osx-x64-shared-lib.tar.bz2", "0f88371565a06372889c76266e253abd1b415fcc6f98232cabd968933efb0711", 10014197, "sherpa-onnx-v1.13.8-osx-x64-shared-lib", "lib/libsherpa-onnx-c-api.dylib", []string{"lib/libonnxruntime.dylib"}},
		{"windows", "amd64", AssetsBaseURL + "/tools/sherpa-onnx/v1.13.8/sherpa-onnx-v1.13.8-win-x64-shared-MT-Release-lib.tar.bz2", base + "sherpa-onnx-v1.13.8-win-x64-shared-MT-Release-lib.tar.bz2", "b8eedf41bd6d3779218887b48367bb7a3ece5aaa7667f01f69ee823a12b0a9e7", 8032957, "sherpa-onnx-v1.13.8-win-x64-shared-MT-Release-lib", "lib/sherpa-onnx-c-api.dll", []string{"lib/onnxruntime.dll", "lib/onnxruntime_providers_shared.dll"}},
	}
	for _, tc := range cases {
		asset, ok := DefaultAssets(tc.goos, tc.goarch)[SherpaRuntime]
		if !ok {
			t.Fatalf("%s/%s: missing %s", tc.goos, tc.goarch, SherpaRuntime)
		}
		wantURLs := []string{tc.r2, tc.url, "https://gh-proxy.com/" + tc.url, "https://ghproxy.net/" + tc.url}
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
