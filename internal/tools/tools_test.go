package tools

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/sys/cpu"
)

const script = "#!/bin/sh\necho ok\n"

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range files {
		f, _ := w.Create(name)
		f.Write([]byte(body))
	}
	w.Close()
	return buf.Bytes()
}

func tarOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func server(t *testing.T, files map[string][]byte) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if body, ok := files[r.URL.Path]; ok {
			w.Write(body)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func manager(t *testing.T, assets map[string]Asset) *Manager {
	t.Helper()
	return &Manager{Dir: t.TempDir(), HTTP: &http.Client{}, Assets: assets}
}

func TestEnsureInstallsPlainProgramWithPublishedChecksum(t *testing.T) {
	s := server(t, map[string][]byte{"/prog": []byte(script), "/SUMS": []byte(fmt.Sprintf("%s  prog\n%s  other\n", sum([]byte(script)), "00"))})
	m := manager(t, map[string]Asset{"prog": {URLs: []string{s.URL + "/prog"}, ChecksumURL: s.URL + "/SUMS", ChecksumFile: "prog", Dir: "prog", Entry: "prog", Check: []string{}, Executable: true}})
	var reported bool
	path, err := m.Ensure(context.Background(), "prog", func(label string, done, total int64) { reported = reported || (label == "prog" && done > 0) })
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(path).Output(); err != nil || strings.TrimSpace(string(out)) != "ok" {
		t.Fatalf("run = %q, %v", out, err)
	}
	if !reported || !m.Managed("prog") {
		t.Fatalf("reported = %v, managed = %v", reported, m.Managed("prog"))
	}
	if again, _ := m.Ensure(context.Background(), "prog", nil); again != path {
		t.Fatalf("second Ensure = %q", again)
	}
}

func TestEnsureExtractsArchives(t *testing.T) {
	zipped := zipOf(t, map[string]string{"ffmpeg": script, "README": "x"})
	tarred := tarOf(t, map[string]string{"asr/crisp": script, "asr/lib.dylib": "lib"})
	s := server(t, map[string][]byte{"/ff.zip": zipped, "/asr.tgz": tarred})
	m := manager(t, map[string]Asset{
		"ff":  {URLs: []string{s.URL + "/ff.zip"}, SHA256: sum(zipped), Archive: Zip, Dir: "ff", Entry: "ffmpeg", Check: []string{}, Executable: true},
		"asr": {URLs: []string{s.URL + "/asr.tgz"}, SHA256: sum(tarred), Archive: TarGz, Dir: "asr", Entry: "asr/crisp", Check: []string{}, Executable: true},
	})
	for _, name := range []string{"ff", "asr"} {
		if _, err := m.Ensure(context.Background(), name, nil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "asr", "asr", "lib.dylib")); err != nil {
		t.Fatal("tar neighbours were not extracted:", err)
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "ff", "README")); err == nil {
		t.Fatal("zip extracted more than the entry")
	}
}

func TestEnsureRejectsBadChecksumAndFallsBackToMirror(t *testing.T) {
	good := []byte("model-data")
	s := server(t, map[string][]byte{"/bad": []byte("tampered"), "/good": good})
	asset := Asset{URLs: []string{s.URL + "/bad", s.URL + "/missing", s.URL + "/good"}, SHA256: sum(good), Dir: "models", Entry: "m.bin"}
	m := manager(t, map[string]Asset{"model:x": asset})
	path, err := m.Ensure(context.Background(), "model:x", nil)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, good) {
		t.Fatalf("model = %q", data)
	}

	asset.URLs = []string{s.URL + "/bad"}
	m = manager(t, map[string]Asset{"model:x": asset})
	if _, err = m.Ensure(context.Background(), "model:x", nil); err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatalf("err = %v", err)
	}
	if _, ok := m.Find("model:x"); ok {
		t.Fatal("a rejected download was installed")
	}
}

// TestEnsureSelectsReachableRuntimeSource checks that a multi-source program
// or runtime asset probes its sources and downloads from a reachable mirror.
func TestEnsureSelectsReachableRuntimeSource(t *testing.T) {
	body := []byte("runtime-bytes")
	var blockedDownloads atomic.Int32
	blocked := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != probeRange {
			blockedDownloads.Add(1)
		}
		http.Error(w, "blocked", http.StatusForbidden)
	}))
	defer blocked.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == probeRange {
			serveRange(w, r, body)
		}
		w.Write(body)
	}))
	defer good.Close()
	asset := Asset{URLs: []string{blocked.URL + "/runtime", good.URL + "/runtime"}, SHA256: sum(body), Dir: "runtime", Entry: "lib"}
	m := manager(t, map[string]Asset{"runtime:test": asset})
	path, err := m.Ensure(t.Context(), "runtime:test", nil)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, body) {
		t.Fatalf("runtime = %q", data)
	}
	if blockedDownloads.Load() != 0 {
		t.Fatalf("blocked source was downloaded %d times", blockedDownloads.Load())
	}
}

// TestUpdateYtDlpReinstallsTheFolderBuild covers the macOS folder build, which
// yt-dlp cannot update with -U ("unpackaged executable").
func TestUpdateYtDlpReinstallsTheFolderBuild(t *testing.T) {
	release := func(version string) []byte {
		return zipOf(t, map[string]string{"yt-dlp_macos": "#!/bin/sh\necho " + version + "\n", "_internal/lib-" + version: version})
	}
	files := map[string][]byte{"/yt-dlp_macos.zip": release("v1")}
	downloads := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/SUMS" {
			fmt.Fprintf(w, "%s  yt-dlp_macos.zip\n", sum(files["/yt-dlp_macos.zip"]))
			return
		}
		if body, ok := files[r.URL.Path]; ok {
			downloads++
			w.Write(body)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(s.Close)
	m := manager(t, map[string]Asset{YtDlp: {
		URLs: []string{s.URL + "/yt-dlp_macos.zip"}, ChecksumURL: s.URL + "/SUMS", ChecksumFile: "yt-dlp_macos.zip",
		Archive: Zip, Whole: true, Dir: "yt-dlp", Entry: "yt-dlp_macos", Check: []string{}, Executable: true,
	}})
	ctx := context.Background()
	if _, err := m.Ensure(ctx, YtDlp, nil); err != nil {
		t.Fatal(err)
	}
	version := func() string {
		out, err := exec.Command(m.path(m.Assets[YtDlp])).Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}

	// A first update records the installed release; the next finds nothing new.
	if err := m.UpdateYtDlp(ctx); err != nil {
		t.Fatal(err)
	}
	before := downloads
	if err := m.UpdateYtDlp(ctx); err != nil || downloads != before {
		t.Fatalf("unchanged release: err = %v, downloads %d -> %d", err, before, downloads)
	}

	files["/yt-dlp_macos.zip"] = release("v2")
	if err := m.UpdateYtDlp(ctx); err != nil {
		t.Fatal(err)
	}
	if got := version(); got != "v2" {
		t.Fatalf("version after update = %q", got)
	}
	dir := filepath.Join(m.Dir, "yt-dlp")
	if _, err := os.Stat(filepath.Join(dir, "_internal", "lib-v1")); err == nil {
		t.Fatal("a file of the old release was kept")
	}
	if _, err := os.Stat(filepath.Join(dir, "_internal", "lib-v2")); err != nil {
		t.Fatal("the new release was not unpacked:", err)
	}
	if m.YtDlpUpdateDue() {
		t.Fatal("a fresh update is not due again")
	}
	for _, leftover := range []string{"yt-dlp.new", "yt-dlp.old"} {
		if _, err := os.Stat(filepath.Join(m.Dir, leftover)); err == nil {
			t.Fatalf("%s was left behind", leftover)
		}
	}

	// A release that does not start must not replace the working one.
	files["/yt-dlp_macos.zip"] = zipOf(t, map[string]string{"yt-dlp_macos": "not a program"})
	if err := m.UpdateYtDlp(ctx); err == nil || !strings.Contains(err.Error(), "更新 yt-dlp 失败") {
		t.Fatalf("err = %v", err)
	}
	if got := version(); got != "v2" {
		t.Fatalf("version after failed update = %q", got)
	}
}

func TestUpdateYtDlpReinstallsThePlainBuildUsingChecksumURLs(t *testing.T) {
	files := map[string][]byte{"/yt-dlp.exe": []byte("#!/bin/sh\necho v1\n")}
	downloads := 0
	var sumCalls []string
	r2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/SUMS" {
			sumCalls = append(sumCalls, "r2")
			fmt.Fprintf(w, "%s  yt-dlp.exe\n", sum(files["/yt-dlp.exe"]))
			return
		}
		if body, ok := files[r.URL.Path]; ok {
			downloads++
			w.Write(body)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(r2.Close)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sumCalls = append(sumCalls, "upstream")
		http.NotFound(w, r)
	}))
	t.Cleanup(upstream.Close)

	m := manager(t, map[string]Asset{YtDlp: {
		URLs:         []string{r2.URL + "/yt-dlp.exe"},
		ChecksumURL:  upstream.URL + "/SUMS",
		ChecksumURLs: []string{r2.URL + "/SUMS", upstream.URL + "/SUMS"},
		ChecksumFile: "yt-dlp.exe",
		Archive:      Plain, Dir: "yt-dlp", Entry: "yt-dlp.exe", Check: []string{}, Executable: true,
	}})
	ctx := context.Background()
	if _, err := m.Ensure(ctx, YtDlp, nil); err != nil {
		t.Fatal(err)
	}
	if len(sumCalls) == 0 || sumCalls[0] != "r2" {
		t.Fatalf("expected R2 checksum first, got %v", sumCalls)
	}
	before := downloads
	if err := m.UpdateYtDlp(ctx); err != nil || downloads != before {
		t.Fatalf("unchanged plain build should not redownload: err=%v downloads %d->%d", err, before, downloads)
	}
	files["/yt-dlp.exe"] = []byte("#!/bin/sh\necho v2\n")
	if err := m.UpdateYtDlp(ctx); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(m.path(m.Assets[YtDlp])).Output()
	if err != nil || strings.TrimSpace(string(out)) != "v2" {
		t.Fatalf("plain build after update = %q, %v", out, err)
	}
}

func TestEnsureDeletesProgramThatDoesNotRun(t *testing.T) {
	broken := []byte("not a program")
	s := server(t, map[string][]byte{"/p": broken})
	m := manager(t, map[string]Asset{"p": {URLs: []string{s.URL + "/p"}, SHA256: sum(broken), Dir: "p", Entry: "p", Executable: true}})
	if _, err := m.Ensure(context.Background(), "p", nil); err == nil {
		t.Fatal("expected failure")
	}
	if _, ok := m.Find("p"); ok {
		t.Fatal("a broken program was kept")
	}
}

func TestEnsureUnknownAndFindPrefersSystemCopy(t *testing.T) {
	m := manager(t, map[string]Asset{"sh": {System: []string{"sh"}, Dir: "sh", Entry: "sh"}})
	if _, err := m.Ensure(context.Background(), "nope", nil); err == nil {
		t.Fatal("expected unsupported error")
	}
	if p, ok := m.Find("sh"); !ok || m.Managed("sh") {
		t.Fatalf("Find = %q, %v", p, ok)
	}
}

func TestSafeJoinRejectsTraversal(t *testing.T) {
	if _, err := safeJoin("/a/b", "../evil"); err == nil {
		t.Fatal("expected error")
	}
	if p, err := safeJoin("/a/b", "x/y"); err != nil || p != "/a/b/x/y" {
		t.Fatalf("got %q, %v", p, err)
	}
}

func TestDefaultAssetsAreComplete(t *testing.T) {
	for _, arch := range []string{"arm64", "amd64"} {
		for name, a := range DefaultAssets("darwin", arch) {
			if len(a.URLs) == 0 || a.Dir == "" || a.Entry == "" || (a.SHA256 == "" && a.ChecksumURL == "") {
				t.Errorf("%s/%s incomplete: %+v", arch, name, a)
			}
		}
	}
	for _, platform := range []struct{ goos, goarch string }{{"darwin", "arm64"}, {"darwin", "amd64"}, {"windows", "amd64"}} {
		assets := DefaultAssets(platform.goos, platform.goarch)
		for _, name := range []string{YtDlp, FFmpeg, CrispASR, Bun} {
			a, ok := assets[name]
			if !ok {
				t.Errorf("%s/%s has no %s", platform.goos, platform.goarch, name)
				continue
			}
			if platform.goos == "windows" && !strings.HasSuffix(a.Entry, ".exe") {
				t.Errorf("%s on Windows must be an .exe: %s", name, a.Entry)
			}
			if a.Archive == Zip && !strings.Contains(a.Entry, strings.TrimSuffix(filepath.Base(a.Entry), ".exe")) {
				t.Errorf("%s: bad entry %s", name, a.Entry)
			}
		}
	}
	if len(DefaultAssets("windows", "arm64")) != len(DefaultAssets("linux", "amd64")) {
		t.Error("platforms without built-in programs only have the models")
	}
}

func TestUsesLegacyCrispASR(t *testing.T) {
	cases := []struct {
		avx2, fma bool
		want      bool
	}{
		{true, true, false},
		{true, false, true},
		{false, true, true},
		{false, false, true},
	}
	for _, tc := range cases {
		if got := usesLegacyCrispASR("windows", "amd64", tc.avx2, tc.fma); got != tc.want {
			t.Errorf("windows/amd64 avx2=%v fma=%v: got %v, want %v", tc.avx2, tc.fma, got, tc.want)
		}
		standard := defaultAssetsFor("windows", "amd64", true, true)[CrispASR]
		selected := defaultAssetsFor("windows", "amd64", tc.avx2, tc.fma)[CrispASR]
		if tc.want && selected.Dir == standard.Dir {
			t.Errorf("avx2=%v fma=%v selected the standard build", tc.avx2, tc.fma)
		}
		if !tc.want && selected.Dir != standard.Dir {
			t.Errorf("avx2=%v fma=%v did not keep the standard build", tc.avx2, tc.fma)
		}
	}
	for _, platform := range []struct{ goos, goarch string }{
		{"darwin", "amd64"},
		{"darwin", "arm64"},
		{"windows", "arm64"},
		{"linux", "amd64"},
	} {
		if usesLegacyCrispASR(platform.goos, platform.goarch, false, false) {
			t.Errorf("%s/%s must not select the Windows legacy build", platform.goos, platform.goarch)
		}
	}
	if (runtime.GOOS != "windows" || runtime.GOARCH != "amd64") && usesLegacyCrispASR(runtime.GOOS, runtime.GOARCH, cpu.X86.HasAVX2, cpu.X86.HasFMA) {
		t.Fatal("legacy CrispASR must not be selected outside Windows amd64")
	}
}

func TestLegacyCrispASRAsset(t *testing.T) {
	legacy := crispASRWindowsAsset(true)
	standard := crispASRWindowsAsset(false)
	wantLegacy := r2MirrorURLs(
		"tools/crispasr/v0.8.54/crispasr-windows-x86_64-cpu-legacy.zip",
		githubReleaseURLs("CrispStrobe", "CrispASR", "v0.8.54", "crispasr-windows-x86_64-cpu-legacy.zip")...,
	)
	if len(legacy.URLs) != len(wantLegacy) {
		t.Fatalf("legacy URLs = %v, want %v", legacy.URLs, wantLegacy)
	}
	for i, want := range wantLegacy {
		if legacy.URLs[i] != want {
			t.Fatalf("legacy URL %d = %q, want %q", i, legacy.URLs[i], want)
		}
	}
	if legacy.SHA256 != "0c2c7968e0a35d5919707933dfed2e334d94f371dd451556f74ee3ee1e29234d" {
		t.Fatalf("legacy SHA256 = %q", legacy.SHA256)
	}
	if legacy.Size != 8899393 {
		t.Fatalf("legacy size = %d", legacy.Size)
	}
	if legacy.Archive != Zip || !legacy.Whole || !legacy.Executable {
		t.Fatalf("legacy archive = %+v", legacy)
	}
	if legacy.Entry != "crispasr-windows-x86_64-cpu-legacy/crispasr.exe" {
		t.Fatalf("legacy entry = %q", legacy.Entry)
	}
	if legacy.Dir == "" || legacy.Dir == standard.Dir || standard.Dir != "crispasr-v0.8.54" {
		t.Fatalf("legacy dir = %q, standard dir = %q", legacy.Dir, standard.Dir)
	}
	wantStandard := r2MirrorURLs(
		"tools/crispasr/v0.8.54/crispasr-windows-x86_64-cpu.zip",
		githubReleaseURLs("CrispStrobe", "CrispASR", "v0.8.54", "crispasr-windows-x86_64-cpu.zip")...,
	)
	if len(standard.URLs) != len(wantStandard) || standard.URLs[0] != wantStandard[0] || standard.URLs[1] != wantStandard[1] || standard.Entry != "crispasr-windows-x86_64-cpu/crispasr.exe" {
		t.Fatalf("standard asset changed: %+v", standard)
	}
}

func TestLegacyCrispASRInstallKeepsStandardCache(t *testing.T) {
	legacyZip := zipOf(t, map[string]string{
		"crispasr-windows-x86_64-cpu-legacy/crispasr.exe": "legacy-exe",
		"crispasr-windows-x86_64-cpu-legacy/ggml.dll":     "dll",
	})
	standardZip := zipOf(t, map[string]string{
		"crispasr-windows-x86_64-cpu/crispasr.exe": "standard-exe",
		"crispasr-windows-x86_64-cpu/ggml.dll":     "dll",
	})
	s := server(t, map[string][]byte{"/legacy.zip": legacyZip, "/standard.zip": standardZip})

	assets := defaultAssetsFor("windows", "amd64", false, false)
	legacy := assets[CrispASR]
	legacy.URLs = []string{s.URL + "/legacy.zip"}
	legacy.SHA256 = sum(legacyZip)
	// Never run a downloaded executable in a test.
	legacy.Executable = false
	assets[CrispASR] = legacy
	m := manager(t, assets)

	standard := crispASRWindowsAsset(false)
	standardPath := filepath.Join(m.Dir, standard.Dir, filepath.FromSlash(standard.Entry))
	if err := os.MkdirAll(filepath.Dir(standardPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(standardPath, []byte("standard-exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p, ok := m.Find(CrispASR); ok {
		t.Fatalf("legacy machine reused the standard install at %q", p)
	}
	path, err := m.Ensure(context.Background(), CrispASR, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(m.Dir, legacy.Dir, filepath.FromSlash(legacy.Entry))
	if path != wantPath {
		t.Fatalf("installed path = %q, want %q", path, wantPath)
	}
	dll := filepath.Join(m.Dir, legacy.Dir, "crispasr-windows-x86_64-cpu-legacy", "ggml.dll")
	if data, err := os.ReadFile(dll); err != nil || string(data) != "dll" {
		t.Fatalf("legacy archive neighbour = %q, %v", data, err)
	}
	if data, err := os.ReadFile(standardPath); err != nil || string(data) != "standard-exe" {
		t.Fatalf("standard install was changed: %q, %v", data, err)
	}
	if again, err := m.Ensure(context.Background(), CrispASR, nil); err != nil || again != wantPath {
		t.Fatalf("second Ensure = %q, %v", again, err)
	}

	// A machine that needs the standard build likewise ignores a legacy cache.
	standardAssets := defaultAssetsFor("windows", "amd64", true, true)
	standardAsset := standardAssets[CrispASR]
	standardAsset.URLs = []string{s.URL + "/standard.zip"}
	standardAsset.SHA256 = sum(standardZip)
	standardAsset.Executable = false
	standardAssets[CrispASR] = standardAsset
	other := manager(t, standardAssets)
	legacyPath := filepath.Join(other.Dir, legacy.Dir, filepath.FromSlash(legacy.Entry))
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath, []byte("legacy-exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p, ok := other.Find(CrispASR); ok {
		t.Fatalf("standard machine reused the legacy install at %q", p)
	}
	path, err = other.Ensure(context.Background(), CrispASR, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantPath = filepath.Join(other.Dir, standardAsset.Dir, filepath.FromSlash(standardAsset.Entry))
	if path != wantPath {
		t.Fatalf("standard installed path = %q, want %q", path, wantPath)
	}
	if data, err := os.ReadFile(legacyPath); err != nil || string(data) != "legacy-exe" {
		t.Fatalf("legacy install was changed: %q, %v", data, err)
	}
}

func TestLegacyCrispASRRejectsBadChecksum(t *testing.T) {
	legacyZip := zipOf(t, map[string]string{
		"crispasr-windows-x86_64-cpu-legacy/crispasr.exe": "legacy-exe",
	})
	s := server(t, map[string][]byte{"/legacy.zip": legacyZip})
	assets := defaultAssetsFor("windows", "amd64", false, false)
	legacy := assets[CrispASR]
	legacy.URLs = []string{s.URL + "/legacy.zip"}
	legacy.SHA256 = strings.Repeat("0", 64)
	legacy.Executable = false
	assets[CrispASR] = legacy
	m := manager(t, assets)
	if _, err := m.Ensure(context.Background(), CrispASR, nil); err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatalf("err = %v", err)
	}
	if _, ok := m.Find(CrispASR); ok {
		t.Fatal("a rejected legacy download was installed")
	}
}

func TestExtractZipTakesTheEntryOrEverything(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "a.zip")
	data := zipOf(t, map[string]string{"top/bin/prog.exe": "exe", "top/bin/prog.dll": "dll", "top/doc.txt": "doc", "__MACOSX/._junk": "x"})
	if err := os.WriteFile(archive, data, 0o600); err != nil {
		t.Fatal(err)
	}
	one := t.TempDir()
	if err := extractZip(archive, one, "top/bin/prog.exe", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(one, "top/bin/prog.exe")); err != nil {
		t.Fatal("the entry must be unpacked below its folders")
	}
	if _, err := os.Stat(filepath.Join(one, "top/bin/prog.dll")); err == nil {
		t.Fatal("only the entry is unpacked")
	}
	all := t.TempDir()
	if err := extractZip(archive, all, "top/bin/prog.exe", true); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"top/bin/prog.exe", "top/bin/prog.dll", "top/doc.txt"} {
		if _, err := os.Stat(filepath.Join(all, name)); err != nil {
			t.Fatalf("whole unpacking lost %s", name)
		}
	}
	if _, err := os.Stat(filepath.Join(all, "__MACOSX")); err == nil {
		t.Fatal("macOS archive junk must stay out")
	}
	if err := extractZip(archive, t.TempDir(), "missing.exe", false); err == nil {
		t.Fatal("a missing entry is an error")
	}
}

// TestLiveDownloads installs every built-in asset from the real servers.
// It downloads over 150 MB, so it only runs with EARLOOP_LIVE_TOOLS=1.
func TestLiveDownloads(t *testing.T) {
	if os.Getenv("EARLOOP_LIVE_TOOLS") == "" {
		t.Skip("EARLOOP_LIVE_TOOLS is not set")
	}
	m := NewManager(t.TempDir())
	m.SearchDirs = nil
	for name, a := range m.Assets {
		a.System = nil
		m.Assets[name] = a
	}
	for _, name := range []string{YtDlp, FFmpeg, CrispASR, "model:base.en"} {
		path, err := m.Ensure(context.Background(), name, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		t.Logf("%s -> %s", name, path)
	}
	if !m.Managed(YtDlp) || m.YtDlpUpdateDue() {
		t.Fatal("a fresh yt-dlp is managed and not due for an update")
	}
}

func TestTranslationModelIsADownloadedAsset(t *testing.T) {
	for _, goos := range []string{"darwin", "windows"} {
		asset, ok := DefaultAssets(goos, "amd64")[TranslationModel]
		if !ok || len(asset.SHA256) != 64 || len(asset.URLs) < 2 || asset.Size < 1<<30 {
			t.Fatalf("%s: translation model asset is incomplete: %+v", goos, asset)
		}
	}
	m := &Manager{Dir: t.TempDir(), Assets: DefaultAssets("darwin", "arm64")}
	if _, ok := m.Find(TranslationModel); ok {
		t.Fatal("a missing model is found")
	}
	asset := m.Assets[TranslationModel]
	if err := os.MkdirAll(filepath.Dir(m.path(asset)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.path(asset), []byte("GGUF"), 0o644); err != nil {
		t.Fatal(err)
	}
	if path, ok := m.Find(TranslationModel); !ok || path != m.path(asset) {
		t.Fatalf("a downloaded model is not found: %q %v", path, ok)
	}
}

func TestExtDictAssetMatchesPublishedPack(t *testing.T) {
	asset, ok := DefaultAssets("darwin", "arm64")[ExtDict]
	if !ok {
		t.Fatal("extended dictionary asset is missing")
	}
	data, err := os.ReadFile("../../site/dict/ecdict-ext-v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	if int64(len(data)) != asset.Size || sum(data) != asset.SHA256 {
		t.Fatalf("extended dictionary changed: %d bytes, sha %s; asset says %d, %s", len(data), sum(data), asset.Size, asset.SHA256)
	}
	if len(asset.URLs) == 0 || !strings.HasPrefix(asset.URLs[0], "https://") {
		t.Fatalf("extended dictionary has no download URL: %+v", asset.URLs)
	}
}
