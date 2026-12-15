// Package appupdate checks published GitHub releases without the GitHub API or
// a token, so shared addresses do not hit the anonymous API rate limit.
package appupdate

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const ReleasesURL = "https://github.com/AlexanderTramp/Earloop/releases"
const latestPage = ReleasesURL + "/latest"

type Release struct {
	Version string
	Newer   bool
	URL     string
	tag     string
}

type Client struct {
	HTTP     *http.Client
	Endpoint string // empty uses the releases page of the repository
}

// Check reads the tag of the latest published stable release. GitHub's
// releases/latest page redirects to the release tag and is not part of the
// REST API, so it is not subject to the anonymous API rate limit. The caller
// bounds the request with a context and chooses whether to open a browser
// afterward.
func (c Client) Check(ctx context.Context, current string) (Release, error) {
	endpoint := c.Endpoint
	if endpoint == "" {
		endpoint = latestPage
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("User-Agent", "Earloop/"+current)
	client := http.Client{}
	if c.HTTP != nil {
		client = *c.HTTP
	}
	// Keep the caller's transport and jar, but read the redirect instead of
	// downloading the release page it points to.
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	resp, err := client.Do(req)
	if err != nil {
		return Release{}, errors.New("无法连接 GitHub，请检查网络或稍后重试；也可以直接打开下载页")
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther,
		http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
	case http.StatusNotFound:
		return Release{}, errors.New("暂时无法读取版本信息：仓库可能为私有或尚未发布正式版本。请打开下载页，登录有访问权限的 GitHub 账号后查看")
	case http.StatusForbidden, http.StatusTooManyRequests:
		return Release{}, errors.New("GitHub 暂时限制了更新检查，请稍后重试，或直接打开下载页")
	case http.StatusOK:
		return Release{}, errors.New("未读取到有效的正式版本，请打开下载页查看")
	default:
		return Release{}, fmt.Errorf("GitHub 返回 HTTP %d，请稍后重试，或直接打开下载页", resp.StatusCode)
	}
	tag, err := releaseTag(resp.Header.Get("Location"))
	if err != nil {
		return Release{}, err
	}
	remote, err := version(tag)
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
	return Release{Version: strings.TrimPrefix(tag, "v"), Newer: newer,
		URL: ReleasesURL + "/tag/" + tag, tag: tag}, nil
}

// releaseTag reads the tag from the redirect target of releases/latest, such
// as /AlexanderTramp/Earloop/releases/tag/v1.2.3.
func releaseTag(location string) (string, error) {
	if location == "" {
		return "", errors.New("未读取到有效的正式版本，请打开下载页查看")
	}
	u, err := url.Parse(location)
	if err != nil {
		return "", errors.New("未读取到有效的正式版本，请打开下载页查看")
	}
	const marker = "/releases/tag/"
	_, rest, ok := strings.Cut(u.Path, marker)
	if !ok || rest == "" || strings.Contains(rest, "/") {
		return "", errors.New("未读取到有效的正式版本，请打开下载页查看")
	}
	tag, err := url.PathUnescape(rest)
	if err != nil || tag == "" {
		return "", errors.New("未读取到有效的正式版本，请打开下载页查看")
	}
	return tag, nil
}

// DownloadURL returns the installer address for a supported platform. The
// release page redirect names the tag, and installers use the release's
// stable file names, so the address is built without listing the assets.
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
	tag := r.tag
	if tag == "" {
		if _, rest, ok := strings.Cut(r.URL, "/tag/"); ok {
			tag = rest
		}
	}
	if tag == "" {
		tag = "v" + r.Version
	}
	return ReleasesURL + "/download/" + tag + "/Earloop-" + r.Version + "-" + platform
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
