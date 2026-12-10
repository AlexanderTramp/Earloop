package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "earloop-cookie-home-")
	if err != nil {
		panic(err)
	}
	// Diagnosis must not list the machine's real browser profiles.
	userHome = func() (string, error) { return dir, nil }
	// A test must never change the machine's real permissions.
	resetService = func(context.Context, string) error { return errors.New("tccutil is not run by tests") }
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func withHome(t *testing.T, home string) {
	t.Helper()
	prev := userHome
	userHome = func() (string, error) { return home, nil }
	t.Cleanup(func() { userHome = prev })
}

// lockDir removes listing permission and skips when the OS still allows it.
func lockDir(t *testing.T, dir string) {
	t.Helper()
	t.Cleanup(func() { _ = os.Chmod(dir, 0700) })
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadDir(dir); !os.IsPermission(err) {
		t.Skip("this system still lists a mode 000 directory")
	}
}

func TestMacOSDenialErrnoCountsAsPermission(t *testing.T) {
	err := &os.PathError{Op: "readdir", Path: "cookie-dir", Err: syscall.EPERM}
	if !os.IsPermission(err) {
		t.Fatal("EPERM must stay a permission error")
	}
}

func TestCookieDirDeniedSeparatesAMissingStoreFromABlockedProfile(t *testing.T) {
	if cookieDirDenied(filepath.Join(t.TempDir(), "absent"), true) {
		t.Fatal("a directory that is not there is not a denial")
	}
	root := t.TempDir()
	def := filepath.Join(root, "Default")
	if err := os.Mkdir(def, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(def, "Cookies"), []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(root, "GPUCache")
	if err := os.Mkdir(other, 0700); err != nil {
		t.Fatal(err)
	}
	lockDir(t, other)
	if cookieDirDenied(root, true) {
		t.Fatal("an unreadable directory that is not a profile is not a denial")
	}
	nested := filepath.Join(def, "Storage")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	lockDir(t, nested)
	if cookieDirDenied(root, true) {
		t.Fatal("a profile that can be listed must not be scanned further")
	}

	blocked := filepath.Join(root, "Profile 2")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	lockDir(t, blocked)
	if !cookieDirDenied(root, true) {
		t.Fatal("a listable Chrome directory with an unreadable profile is a denial")
	}
	if cookieDirDenied(root, false) {
		t.Fatal("a browser without profile directories must not inspect children")
	}
}

func TestCookieDirDeniedDoesNotFollowAProfileSymlink(t *testing.T) {
	target := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	lockDir(t, target)
	root := t.TempDir()
	if err := os.Symlink(target, filepath.Join(root, "Default")); err != nil {
		t.Skip("symlinks are not available")
	}
	if cookieDirDenied(root, true) {
		t.Fatal("a profile symlink must not be followed")
	}
}

func TestSafariCookieLookupStopsAtMetadata(t *testing.T) {
	home := t.TempDir()
	cookies := filepath.Join(home, "Library", "Cookies")
	if err := os.MkdirAll(cookies, 0700); err != nil {
		t.Fatal(err)
	}
	lockDir(t, cookies)
	withHome(t, home)
	if !safariCookieDenied() {
		t.Fatal("a Cookies directory this process cannot look up is a denial")
	}
}

func TestNonDarwinDoesNotReportTheMacOSRecovery(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("the macOS recovery is asserted by the download test")
	}
	home := t.TempDir()
	def := filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "Default")
	if err := os.MkdirAll(def, 0700); err != nil {
		t.Fatal(err)
	}
	lockDir(t, def)
	withHome(t, home)
	if cookieAccessDenied("chrome") {
		t.Fatal("this system must not ask for the macOS files permission")
	}
}

func writeRunner(t *testing.T, script string) (path, calls string) {
	t.Helper()
	calls = filepath.Join(t.TempDir(), "calls")
	path = filepath.Join(t.TempDir(), "yt-dlp")
	body := fmt.Sprintf("#!/bin/sh\nprintf '%%s\\n' \"$*\" >> %q\n%s", calls, script)
	if err := os.WriteFile(path, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	return path, calls
}

func callLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	text := strings.TrimSpace(string(b))
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

func TestDeniedProfileIsNotRetriedAnonymously(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("denying the download is the macOS files permission")
	}
	home := t.TempDir()
	def := filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "Default")
	if err := os.MkdirAll(def, 0700); err != nil {
		t.Fatal(err)
	}
	lockDir(t, def)
	withHome(t, home)
	decoy := t.TempDir()
	if err := os.WriteFile(filepath.Join(decoy, "Cookies"), []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	script, calls := writeRunner(t, fmt.Sprintf(
		"echo 'ERROR: could not find chrome cookies database in \"%s\"' >&2\necho \"ERROR: Sign in to confirm you're not a bot\" >&2\nexit 1\n",
		decoy))
	_, err := FetchAudioFirst(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), t.TempDir(), YouTubeOptions{Login: YouTubeLogin{Browser: "chrome"}})
	if err == nil {
		t.Fatal("a denied profile must fail the download")
	}
	msg := err.Error()
	const want = "无法读取 Chrome 登录状态。请在「系统设置 → 隐私与安全性 → 文件与文件夹 → Earloop」允许访问 Google Chrome 数据，然后重试。"
	if msg != want {
		t.Fatalf("message = %q, want %q", msg, want)
	}
	for _, unwanted := range []string{"在应用内登录", "验证身份", "YouTube", "未找到 Chrome 登录数据", "tccutil"} {
		if strings.Contains(msg, unwanted) {
			t.Fatalf("the message must not offer %q: %q", unwanted, msg)
		}
	}
	if !IsBrowserAccessGuide(msg) {
		t.Fatalf("the desktop shows this message whole only if it is recognised: %q", msg)
	}
	lines := callLines(t, calls)
	if len(lines) != 1 || !strings.Contains(lines[0], "--cookies-from-browser") || !strings.Contains(lines[0], "chrome") {
		t.Fatalf("yt-dlp must be started once, with chrome:\n%v", lines)
	}
}

func TestMissingBrowserDataKeepsBothFailures(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(blocked, 0700) })
	if err := os.Chmod(blocked, 0); err != nil {
		t.Fatal(err)
	}
	withHome(t, t.TempDir())
	script, calls := writeRunner(t, fmt.Sprintf(
		"case \"$*\" in *cookies-from-browser*) echo 'ERROR: could not find chrome cookies database in \"%s\"' >&2; exit 1;; esac\necho 'ERROR: [youtube] x: Requested format is not available. Use --list-formats for a list of available formats' >&2\nexit 1\n",
		blocked))
	_, err := FetchAudioFirst(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), t.TempDir(), YouTubeOptions{Login: YouTubeLogin{Browser: "chrome"}})
	if err == nil {
		t.Fatal("the anonymous download failed and must be reported")
	}
	if !strings.HasPrefix(err.Error(), "未找到 Chrome 登录数据，已尝试未登录下载") {
		t.Fatalf("the browser reason must lead: %q", err.Error())
	}
	if !strings.Contains(err.Error(), "Requested format is not available") {
		t.Fatalf("the second failure must stay: %q", err.Error())
	}
	if !errors.Is(err, ErrYouTubeRateLimited) {
		t.Fatalf("the rate limit must stay visible to errors.Is: %v", err)
	}
	if IsBrowserAccessGuide(err.Error()) {
		t.Fatalf("a missing store must not ask for access: %v", err)
	}
	lines := callLines(t, calls)
	if len(lines) != 2 || !strings.Contains(lines[0], "--cookies-from-browser") || strings.Contains(lines[1], "--cookies-from-browser") {
		t.Fatalf("the browser is one call, then one call without it:\n%v", lines)
	}
}

func TestMissingBrowserDataStillAllowsAPublicDownload(t *testing.T) {
	media := t.TempDir()
	withHome(t, t.TempDir())
	script, calls := writeRunner(t, fmt.Sprintf(
		"case \"$*\" in *cookies-from-browser*) echo 'ERROR: could not find chrome cookies database in \"/no/such/chrome\"' >&2; exit 1;; esac\nprintf audio > %q\n",
		filepath.Join(media, "dQw4w9WgXcQ.m4a")))
	res, err := FetchAudioFirst(context.Background(), script, YouTubeVideo("dQw4w9WgXcQ"), media, YouTubeOptions{Login: YouTubeLogin{Browser: "chrome"}})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(res.MediaPath) != "dQw4w9WgXcQ.m4a" {
		t.Fatalf("the anonymous download must be kept: %+v", res)
	}
	lines := callLines(t, calls)
	if len(lines) != 2 || !strings.Contains(lines[0], "--cookies-from-browser") || strings.Contains(lines[1], "--cookies-from-browser") {
		t.Fatalf("the browser is one call, then one call without it:\n%v", lines)
	}
}

func TestBrowserAccessGuideNamesTheBrowserAndThePath(t *testing.T) {
	for browser, want := range map[string]string{
		"chrome":  "无法读取 Chrome 登录状态。请在「系统设置 → 隐私与安全性 → 文件与文件夹 → Earloop」允许访问 Google Chrome 数据，然后重试。",
		"edge":    "无法读取 Edge 登录状态。请在「系统设置 → 隐私与安全性 → 文件与文件夹 → Earloop」允许访问 Microsoft Edge 数据，然后重试。",
		"firefox": "无法读取 Firefox 登录状态。请在「系统设置 → 隐私与安全性 → 文件与文件夹 → Earloop」允许访问 Firefox 数据，然后重试。",
		"safari":  "无法读取 Safari 登录状态。请在「系统设置 → 隐私与安全性 → 完全磁盘访问权限」允许 Earloop，然后重试。",
	} {
		err := deniedBrowserCookies(browser)
		if err.Error() != want || !IsBrowserAccessGuide(err.Error()) {
			t.Errorf("%s: %q, want %q", browser, err.Error(), want)
		}
		wantURL := filesAndFoldersURL
		if browser == "safari" {
			wantURL = fullDiskURL
		}
		if url, ok := BrowserAccessSettingsURL(err.Error()); !ok || url != wantURL {
			t.Errorf("%s opens %q, want %q", browser, url, wantURL)
		}
	}
	if IsBrowserAccessGuide("YouTube 要求验证身份。请在「设置 → 转写与工具 → YouTube 登录状态」点「在应用内登录 YouTube」后重试") {
		t.Error("the plain sign-in error is not a browser access guide")
	}
	if url, ok := BrowserAccessSettingsURL("请在「系统设置 → 隐私与安全性」查看"); ok {
		t.Errorf("a message that names no pane opens nothing: %q", url)
	}
}

func TestResetBrowserAccessClearsThisAppsGrantsOnly(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("grants are a macOS permission")
	}
	withHome(t, t.TempDir())
	for browser, want := range map[string][]string{
		"chrome": {"SystemPolicyAppDataDetailed", "SystemPolicyAppData"},
		"safari": {"SystemPolicyAllFiles"},
	} {
		var got []string
		prev := resetService
		resetService = func(_ context.Context, service string) error { got = append(got, service); return nil }
		err := ResetBrowserAccess(context.Background(), browser)
		resetService = prev
		if err != nil || strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: cleared %v (%v), want %v", browser, got, err, want)
		}
	}
}

func TestResetBrowserAccessNeedsOneServiceToSucceed(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("grants are a macOS permission")
	}
	withHome(t, t.TempDir())
	prev := resetService
	t.Cleanup(func() { resetService = prev })
	resetService = func(_ context.Context, service string) error {
		if service == "SystemPolicyAppDataDetailed" {
			return errors.New("unknown service")
		}
		return nil
	}
	if err := ResetBrowserAccess(context.Background(), "chrome"); err != nil {
		t.Fatalf("an older macOS knows only one of the two services: %v", err)
	}
	resetService = func(context.Context, string) error { return errors.New("denied") }
	if err := ResetBrowserAccess(context.Background(), "chrome"); err == nil {
		t.Fatal("nothing was cleared and that must be reported")
	}
}

// TestBundleIDMatchesTheApp keeps the identifier macOS grants are keyed by in
// step with the one the app is built with.
func TestBundleIDMatchesTheApp(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "mygo.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Identifier string `json:"identifier"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil || cfg.Identifier != bundleID {
		t.Fatalf("mygo.json identifier %q (%v), want %q", cfg.Identifier, err, bundleID)
	}
}
