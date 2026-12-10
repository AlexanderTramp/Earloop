package source

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// userHome is where browser data is diagnosed. Tests point it at a temp directory
// so a run never lists the machine's real browser profiles.
var userHome = os.UserHomeDir

// preparedLoginError is a browser-data denial. Callers report it unchanged,
// so a later reading of yt-dlp cannot replace the recovery steps.
type preparedLoginError struct{ msg string }

func (e *preparedLoginError) Error() string { return e.msg }

// browserMissError is an anonymous retry after the browser had no cookie
// database. err is the second attempt. Unwrap keeps errors.Is, including a
// YouTube rate limit.
type browserMissError struct {
	browser string
	err     error
}

func (e *browserMissError) Error() string {
	msg := "未找到 " + loginDataName(e.browser) + " 登录数据，已尝试未登录下载"
	if e.err != nil {
		msg += "：" + e.err.Error()
	}
	return msg
}

func (e *browserMissError) Unwrap() error { return e.err }

// cookieAccessDenied reports whether this process cannot list the cookie
// directory of a supported browser. It never uses a path taken from yt-dlp's
// output. A directory that is not there is not a denial.
func cookieAccessDenied(browser string) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	browser = strings.ToLower(browser)
	if browser == "safari" {
		return safariCookieDenied()
	}
	root, ok := darwinBrowserDir(browser)
	if !ok {
		return false
	}
	return cookieDirDenied(root, chromiumProfiles(browser))
}

// cookieDirDenied lists root, and for a Chromium browser also its immediate
// Default and Profile N directories. Nothing under those is walked, and no
// file is opened. Symlinks are not followed.
func cookieDirDenied(root string, profiles bool) bool {
	info, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return false
	}
	if os.IsPermission(err) {
		return true
	}
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false
	}
	entries, err := os.ReadDir(root)
	if os.IsPermission(err) {
		return true
	}
	if err != nil || !profiles {
		return false
	}
	for _, ent := range entries {
		if chromiumProfileDir(ent.Name()) && profileDenied(filepath.Join(root, ent.Name())) {
			return true
		}
	}
	return false
}

func profileDenied(path string) bool {
	info, err := os.Lstat(path)
	if os.IsPermission(err) {
		return true
	}
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false
	}
	_, err = os.ReadDir(path)
	return os.IsPermission(err)
}

func chromiumProfileDir(name string) bool {
	if name == "Default" {
		return true
	}
	n, ok := strings.CutPrefix(name, "Profile ")
	if !ok || n == "" {
		return false
	}
	for _, r := range n {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func chromiumProfiles(browser string) bool {
	switch browser {
	case "chrome", "chromium", "edge", "brave":
		return true
	default:
		return false
	}
}

// darwinBrowserDir is the directory yt-dlp 2026.12.06 searches for browser.
func darwinBrowserDir(browser string) (string, bool) {
	home, err := userHome()
	if err != nil || home == "" {
		return "", false
	}
	app := filepath.Join(home, "Library", "Application Support")
	switch browser {
	case "chrome":
		return filepath.Join(app, "Google", "Chrome"), true
	case "chromium":
		return filepath.Join(app, "Chromium"), true
	case "edge":
		return filepath.Join(app, "Microsoft Edge"), true
	case "brave":
		return filepath.Join(app, "BraveSoftware", "Brave-Browser"), true
	case "firefox":
		return filepath.Join(app, "Firefox", "Profiles"), true
	default:
		return "", false
	}
}

// safariCookieDenied is true when either Safari cookie file yt-dlp tries
// cannot be looked up. The files themselves are not opened.
func safariCookieDenied() bool {
	home, err := userHome()
	if err != nil || home == "" {
		return false
	}
	for _, rel := range []string{
		filepath.Join("Library", "Cookies", "Cookies.binarycookies"),
		filepath.Join("Library", "Containers", "com.apple.Safari", "Data", "Library", "Cookies", "Cookies.binarycookies"),
	} {
		info, err := os.Lstat(filepath.Join(home, rel))
		if os.IsPermission(err) {
			return true
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			continue
		}
	}
	return false
}

// accessGuideRoot starts every browser-data recovery message. It is a macOS
// system path, not a page of this app's settings.
const accessGuideRoot = "系统设置 → 隐私与安全性"

// IsBrowserAccessGuide reports whether msg is the recovery for a browser whose
// data this process may not read. The steps are the point of such a message,
// so callers show it whole and never as a pointer into the app's settings.
func IsBrowserAccessGuide(msg string) bool {
	return strings.Contains(msg, "「"+accessGuideRoot+" → ")
}

// The system panes a recovery message names, with the links that open them.
const (
	paneFilesAndFolders = "文件与文件夹"
	paneFullDisk        = "完全磁盘访问权限"

	filesAndFoldersURL = "x-apple.systempreferences:com.apple.preference.security?Privacy_FilesAndFolders"
	fullDiskURL        = "x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles"
)

// BrowserAccessSettingsURL is the link to the system pane a recovery message
// names, and false for any other message. It is read from the message so that
// the button always opens the pane the text points to.
func BrowserAccessSettingsURL(msg string) (string, bool) {
	for pane, url := range map[string]string{paneFilesAndFolders: filesAndFoldersURL, paneFullDisk: fullDiskURL} {
		if strings.Contains(msg, "「"+accessGuideRoot+" → "+pane) {
			return url, true
		}
	}
	return "", false
}

// deniedBrowserCookies tells the learner where macOS grants access to the
// browser's data. Every step is in the message, so that nothing else is
// needed to retry. Turning the switch off and on does not replace a
// signature macOS has kept, so the message does not promise that.
func deniedBrowserCookies(browser string) error {
	grant := paneFilesAndFolders + " → Earloop」允许访问 " + browserDataOwner(browser) + " 数据"
	if strings.EqualFold(browser, "safari") {
		// Safari keeps its cookies in a sandbox container that only full disk
		// access opens.
		grant = paneFullDisk + "」允许 Earloop"
	}
	return &preparedLoginError{msg: fmt.Sprintf("无法读取 %s 登录状态。请在「%s → %s，然后重试。",
		loginDataName(browser), accessGuideRoot, grant)}
}

// browserDataOwner is the name macOS shows under 文件与文件夹 for browser.
func browserDataOwner(browser string) string {
	switch strings.ToLower(browser) {
	case "chrome", "chromium":
		return "Google Chrome"
	case "edge":
		return "Microsoft Edge"
	case "brave":
		return "Brave"
	case "safari":
		return "Safari"
	case "firefox":
		return "Firefox"
	default:
		return "浏览器"
	}
}

// loginDataName is the short browser name in "未找到 Chrome 登录数据".
func loginDataName(browser string) string {
	switch strings.ToLower(browser) {
	case "chrome", "chromium":
		return "Chrome"
	case "edge":
		return "Edge"
	case "brave":
		return "Brave"
	case "firefox":
		return "Firefox"
	case "safari":
		return "Safari"
	default:
		return "浏览器"
	}
}
