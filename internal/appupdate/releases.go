// Package appupdate checks published GitHub releases without a GitHub token.
package appupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const ReleasesURL = "https://github.com/AlexanderTramp/Earloop/releases"
const latestAPI = "https://api.github.com/repos/AlexanderTramp/Earloop/releases/latest"

type Release struct {
	Version string
	Newer   bool
	URL     string
	assets  []asset
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

type Client struct {
	HTTP     *http.Client
	Endpoint string // empty uses the official GitHub API
}

// Check reads the latest published stable release. The caller bounds the
// request with a context and chooses whether to open a browser afterward.
func (c Client) Check(ctx context.Context, current string) (Release, error) {
	endpoint := c.Endpoint
	if endpoint == "" {
		endpoint = latestAPI
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "Earloop/"+current)
	client := c.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, errors.New("无法连接 GitHub，请检查网络或稍后重试；也可以直接打开下载页")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return Release{}, errors.New("暂时无法读取版本信息：仓库可能为私有或尚未发布正式版本。请打开下载页，登录有访问权限的 GitHub 账号后查看")
	case http.StatusForbidden, http.StatusTooManyRequests:
		return Release{}, errors.New("GitHub 暂时限制了更新检查，请稍后重试，或直接打开下载页")
	default:
		return Release{}, fmt.Errorf("GitHub 返回 HTTP %d，请稍后重试，或直接打开下载页", resp.StatusCode)
	}
	const maxResponse = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse {
		return Release{}, errors.New("无法读取版本信息，请打开下载页查看")
	}
	var latest struct {
		Tag        string  `json:"tag_name"`
		Draft      bool    `json:"draft"`
		Prerelease bool    `json:"prerelease"`
		Assets     []asset `json:"assets"`
	}
	if err := json.Unmarshal(data, &latest); err != nil || latest.Draft || latest.Prerelease {
		return Release{}, errors.New("未读取到有效的正式版本，请打开下载页查看")
	}
	remote, err := version(latest.Tag)
	if err != nil {
		return Release{}, err
	}
	local, err := version(current)
	if err != nil {
		return Release{}, err
	}
	newer := false
	for i := range remote {
		if remote[i] != local[i] {
			newer = remote[i] > local[i]
			break
		}
	}
	return Release{Version: strings.TrimPrefix(latest.Tag, "v"), Newer: newer,
		URL: ReleasesURL + "/tag/" + latest.Tag, assets: latest.Assets}, nil
}

// DownloadURL returns a matching installer only when GitHub lists it. A partial
// release or an unsupported platform keeps the release page as the fallback.
func (r Release) DownloadURL(goos, arch string) string {
	platform := ""
	switch {
	case goos == "darwin" && arch == "arm64":
		platform = "macos-arm64.dmg"
	case goos == "darwin" && arch == "amd64":
		platform = "macos-x86_64.dmg"
	case goos == "windows" && arch == "amd64":
		platform = "windows-x86_64-setup.exe"
	default:
		return ""
	}
	// The published installers carry their edition: "-offline" bundles the
	// offline translation model; an unsuffixed name is the lightweight one.
	for _, edition := range []string{"-offline", ""} {
		name := "Earloop-" + r.Version + edition + "-" + platform
		for _, a := range r.assets {
			if a.Name == name && strings.HasPrefix(a.URL, ReleasesURL+"/download/") {
				return a.URL
			}
		}
	}
	return ""
}

func version(s string) ([3]uint64, error) {
	var parts [3]uint64
	items := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(items) == 3 {
		for i, item := range items {
			n, err := strconv.ParseUint(item, 10, 64)
			if err != nil || (len(item) > 1 && item[0] == '0') {
				return parts, fmt.Errorf("无法识别版本号 %q，请打开下载页查看", s)
			}
			parts[i] = n
		}
		return parts, nil
	}
	return parts, fmt.Errorf("无法识别版本号 %q，请打开下载页查看", s)
}
