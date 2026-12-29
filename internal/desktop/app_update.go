package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"earloop/internal/appupdate"
	"earloop/internal/netx"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// r2UpdateSource fetches signed update manifests and archives from Cloudflare
// R2 first (via latest.json's downloadBase), falling back to GitHub Releases
// and its mirrors. Ed25519 signature verification stays inside mygo.Updater.
type r2UpdateSource struct {
	http       *http.Client
	latestURL  string
	githubBase string
	goos       string
	goarch     string

	mu           sync.Mutex
	downloadBase string
}

func newR2UpdateSource(client *http.Client) *r2UpdateSource {
	return &r2UpdateSource{
		http:       client,
		latestURL:  appupdate.LatestJSONURL,
		githubBase: appupdate.ReleasesURL + "/latest/download",
		goos:       runtime.GOOS,
		goarch:     runtime.GOARCH,
	}
}

func (s *r2UpdateSource) client() *http.Client {
	if s.http != nil {
		return s.http
	}
	return netx.NewClient()
}

func (s *r2UpdateSource) getBase() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.downloadBase
}

func (s *r2UpdateSource) setBase(base string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downloadBase = strings.TrimRight(strings.TrimSpace(base), "/")
}

func (s *r2UpdateSource) fetch(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Earloop/"+appVersion())
	resp, err := s.client().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return resp.Body, nil
}

func (s *r2UpdateSource) fetchLatestBase(ctx context.Context) (string, error) {
	latestURL := s.latestURL
	if latestURL == "" {
		latestURL = appupdate.LatestJSONURL
	}
	reqCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	body, err := s.fetch(reqCtx, latestURL)
	if err != nil {
		return "", err
	}
	defer body.Close()
	var meta struct {
		DownloadBase string `json:"downloadBase"`
	}
	if err := json.NewDecoder(io.LimitReader(body, 64<<10)).Decode(&meta); err != nil {
		return "", err
	}
	base := strings.TrimRight(strings.TrimSpace(meta.DownloadBase), "/")
	if !strings.HasPrefix(base, "https://") {
		return "", fmt.Errorf("invalid downloadBase %q", meta.DownloadBase)
	}
	return base, nil
}

func updateMirrorURLs(rawURL string) []string {
	if !strings.HasPrefix(rawURL, "https://github.com/") {
		return []string{rawURL}
	}
	return []string{rawURL, "https://gh-proxy.com/" + rawURL, "https://ghproxy.net/" + rawURL}
}

func (s *r2UpdateSource) Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error) {
	goos, goarch := s.goos, s.goarch
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	name := fmt.Sprintf("update-%s-%s.json", goos, goarch)
	var lastErr error
	if !prereleases {
		if base, err := s.fetchLatestBase(ctx); err == nil {
			s.setBase(base)
			if body, err := s.fetch(ctx, base+"/"+name); err == nil {
				return body, nil
			} else {
				lastErr = err
			}
		} else {
			lastErr = err
		}
	}
	githubBase := strings.TrimRight(s.githubBase, "/")
	if githubBase == "" {
		githubBase = appupdate.ReleasesURL + "/latest/download"
	}
	for _, candidate := range updateMirrorURLs(githubBase + "/" + name) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		body, err := s.fetch(ctx, candidate)
		if err == nil {
			return body, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (s *r2UpdateSource) Open(ctx context.Context, rawURL string) (io.ReadCloser, error) {
	var candidates []string
	seen := map[string]bool{}
	add := func(u string) {
		if u != "" && !seen[u] {
			seen[u] = true
			candidates = append(candidates, u)
		}
	}
	if base := s.getBase(); base != "" {
		if u, err := url.Parse(rawURL); err == nil {
			name := path.Base(u.Path)
			if name != "" && name != "." && name != "/" {
				add(base + "/" + name)
			}
		}
	}
	for _, u := range updateMirrorURLs(rawURL) {
		add(u)
	}
	var lastErr error
	for _, candidate := range candidates {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		body, err := s.fetch(ctx, candidate)
		if err == nil {
			return body, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

var r2UpdaterOnce sync.Once

func ensureR2UpdateSource() {
	r2UpdaterOnce.Do(func() {
		mygo.Updater.SetSource(newR2UpdateSource(netx.NewClient()))
	})
}

// appInstaller 是应用自带的签名更新：能在应用里下载、校验并替换新版本。
type appInstaller interface {
	// Enabled 报告这个构建能否原地更新：开发版和装在不可写位置的应用不能。
	Enabled() bool
	// Install 下载最新的已签名版本并替换应用；没有更新的版本可装时 installed 为 false。
	Install(ctx context.Context, progress func(done, total int64)) (installed bool, err error)
	// Relaunch 退出并启动已安装的新版本。
	Relaunch()
}

// mygoInstaller 用 MyGo 的 Updater 实现 appInstaller。
type mygoInstaller struct{}

func (mygoInstaller) Enabled() bool { return mygo.Updater.Enabled() }

func (mygoInstaller) Install(ctx context.Context, progress func(done, total int64)) (bool, error) {
	ensureR2UpdateSource()
	update, err := mygo.Updater.Check(ctx)
	if err != nil || update == nil {
		return false, err
	}
	return true, update.Install(ctx, progress)
}

func (mygoInstaller) Relaunch() { mygo.App.Relaunch() }

type appUpdateState struct {
	checking   bool
	checked    bool
	installing bool
	// installed 表示新版本已写入磁盘，重启后生效。
	installed bool
	// unavailable 表示发布里还没有可原地安装的版本，只能去下载页。
	unavailable bool
	percent     atomic.Int64
	release     appupdate.Release
	err         string
	// Tests replace the network request, browser launch, platform and installer.
	check     func(context.Context) (appupdate.Release, error)
	open      func(string) error
	installer appInstaller
	goos      string
	goarch    string
}

func (s *appUpdateState) installerURL(release appupdate.Release) string {
	goos, goarch := s.goos, s.goarch
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	return release.DownloadURL(goos, goarch)
}

func (s *appUpdateState) installerOrDefault() appInstaller {
	if s.installer == nil {
		return mygoInstaller{}
	}
	return s.installer
}

func (a *app) appUpdateSettings(c *ui.Context) {
	state := &a.appUpdate
	inPlace := state.installerOrDefault().Enabled() && !state.unavailable
	settingsSection(c, "应用更新", func() {
		label := "检查更新"
		if state.checking {
			label = "正在检查…"
		}
		settingRow(c, "检查新版本", "", func() {
			ui.Row(c).Gap(space3).Children(func() {
				if button(c, "check-app-update", label, "refresh", primaryButton).Height(heightControl).Disabled(state.checking || state.installing).Clicked() {
					a.checkAppUpdate()
				}
				if button(c, "open-app-releases", "打开下载页", "download", secondaryButton).Clicked() {
					a.openAppRelease(appupdate.ReleasesURL + "/latest")
				}
			})
		})
		if state.checking {
			settingsNote(c, "正在检查更新…")
			return
		}
		if state.err != "" {
			settingsNote(c, state.err)
		}
		release := state.release
		switch {
		case state.checked && release.Newer:
			a.appUpdateOffer(c, release, inPlace)
		case state.checked && state.err == "":
			settingsNote(c, "当前已是最新版本（v"+appVersion()+"）。")
		}
	})
}

// appUpdateOffer 渲染找到新版本之后的一项：状态在左，操作按钮在右，和上面的检查更新对齐。
func (a *app) appUpdateOffer(c *ui.Context, release appupdate.Release, inPlace bool) {
	state := &a.appUpdate
	version := "v" + release.Version
	switch {
	case state.installed:
		settingRow(c, "新版本 "+version+" 已就绪", "", func() {
			if button(c, "restart-app-update", "重启并更新", "", primaryButton).Height(heightControl).Clicked() {
				state.installerOrDefault().Relaunch()
			}
		})
	case state.installing:
		settingRow(c, "正在下载新版本 "+version, fmt.Sprintf("已完成 %d%%", state.percent.Load()), func() {
			button(c, "install-app-update", "正在更新…", "", primaryButton).Height(heightControl).Disabled(true)
		})
	default:
		settingRow(c, "发现新版本 "+version, "当前版本 v"+appVersion(), func() {
			ui.Row(c).Gap(space2).Children(func() {
				if button(c, "app-update-notes", "更新说明", "", secondaryButton).Clicked() {
					a.openAppRelease(release.URL)
				}
				dlURL := state.installerURL(release)
				if inPlace {
					if state.err != "" && dlURL != "" {
						if button(c, "download-app-update", "下载安装包", "download", secondaryButton).Clicked() {
							a.openAppRelease(dlURL)
						}
					}
					if button(c, "install-app-update", "立即更新", "download", primaryButton).Height(heightControl).Clicked() {
						a.installAppUpdate()
					}
				} else if dlURL != "" {
					if button(c, "download-app-update", "下载安装包", "download", primaryButton).Height(heightControl).Clicked() {
						a.openAppRelease(dlURL)
					}
				}
			})
		})
	}
}

// installAppUpdate 在后台下载并替换新版本，进度写入 percent；失败时保留下载页作为退路。
func (a *app) installAppUpdate() {
	state := &a.appUpdate
	if state.installing || state.installed {
		return
	}
	state.installing, state.err = true, ""
	state.percent.Store(0)
	installer := state.installerOrDefault()
	progress := func(done, total int64) {
		if total <= 0 {
			return
		}
		if percent := done * 100 / total; percent != state.percent.Swap(percent) {
			a.post(func() {})
		}
	}
	var installed bool
	var err error
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()
		installed, err = installer.Install(ctx, progress)
	}, func() {
		state.installing = false
		switch {
		case err != nil:
			state.err = "更新失败：" + err.Error() + "。可以稍后重试，或打开下载页手动安装。"
			recordError(a.dataDir, "应用内更新失败："+err.Error())
		case !installed:
			state.unavailable = true
			state.err = "这个版本还不能在应用里更新，请下载新版本。"
		default:
			state.installed = true
		}
	})
}

// appUpdateAvailable says a newer release is known, so the settings entries
// carry a red dot until the app is updated.
func (a *app) appUpdateAvailable() bool {
	return a.appUpdate.release.Newer
}

// checkAppUpdate is the update check the learner asks for in settings: its
// progress and failure are shown there and written to the error log.
func (a *app) checkAppUpdate() {
	a.startAppUpdateCheck(true)
}

// autoCheckAppUpdate checks for a newer release quietly when the window
// opens, so the settings entries can carry a dot without the learner pressing
// check. A failure stays quiet; the settings page still offers the check.
func (a *app) autoCheckAppUpdate() {
	if a.appUpdate.checked {
		return
	}
	a.startAppUpdateCheck(false)
}

func (a *app) startAppUpdateCheck(manual bool) {
	state := &a.appUpdate
	if state.checking {
		return
	}
	state.checking = true
	if manual {
		state.checked, state.err = false, ""
		state.unavailable = false
	}
	check := state.check
	if check == nil {
		client := appupdate.Client{HTTP: netx.NewClient()}
		check = func(ctx context.Context) (appupdate.Release, error) { return client.Check(ctx, appVersion()) }
	}
	var release appupdate.Release
	var err error
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		release, err = check(ctx)
	}, func() {
		state.checking = false
		if err != nil {
			if manual {
				state.checked = false
				state.err = err.Error()
				recordError(a.dataDir, "检查应用更新失败："+err.Error())
			}
			return
		}
		state.checked, state.release = true, release
		if manual {
			state.err = ""
		}
	})
}

func (a *app) openAppRelease(url string) {
	open := a.appUpdate.open
	if open == nil {
		open = mygo.Shell.OpenExternal
	}
	a.appUpdate.err = ""
	if err := open(url); err != nil {
		a.appUpdate.err = "无法打开浏览器，请手动访问：" + url
		recordError(a.dataDir, "打开应用下载页失败："+err.Error())
	}
}
