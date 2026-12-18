package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"earloop/internal/subprocess"
)

const (
	Douyin          = "抖音"
	douyinUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

var (
	douyinVideoPath = regexp.MustCompile(`^/(?:share/)?video/([0-9]+)/?$`)
	douyinUserPath  = regexp.MustCompile(`^/(?:share/)?user/([A-Za-z0-9_-]+)/?$`)
	douyinShort     = regexp.MustCompile(`https?://v[.]douyin[.]com/[A-Za-z0-9_-]+/?`)

	errDouyinLink  = errors.New("请粘贴抖音视频或博主主页链接")
	ErrDouyinLogin = errors.New("请先登录抖音。请在「设置 → 转写与工具 → 抖音登录状态」点「在应用内登录抖音」后重试")
)

// DouyinPreview holds the metadata shown before importing a single Douyin video,
// including its creator profile so the learner can subscribe in the same step.
type DouyinPreview struct {
	VideoID      string
	VideoURL     string
	Title        string
	Thumb        string
	Duration     int
	Resolution   string
	Author       string
	AuthorURL    string
	AuthorHandle string
	AuthorWorks  int
}

func (v Video) IsDouyin() bool { return v.Origin == Douyin }

// DouyinVideo recognizes a single Douyin video URL, including a creator page
// URL carrying a vid or modal_id query parameter.
func DouyinVideo(raw string) (Video, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return Video{}, false
	}
	if !isDouyinHost(u.Hostname()) {
		return Video{}, false
	}
	id := douyinVideoIDFromURL(u)
	if id == "" {
		return Video{}, false
	}
	return Video{
		Origin:  Douyin,
		ID:      "douyin-" + id,
		PageURL: "https://www.douyin.com/video/" + id,
	}, true
}

// DouyinFeedURL returns the canonical creator profile URL for a Douyin user
// link, or "" for anything else.
func DouyinFeedURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	if !isDouyinHost(u.Hostname()) {
		return ""
	}
	m := douyinUserPath.FindStringSubmatch(u.Path)
	if m == nil {
		return ""
	}
	return "https://www.douyin.com/user/" + m[1]
}

// IsDouyinSpace reports whether raw is a canonical or raw Douyin creator page.
func IsDouyinSpace(raw string) bool {
	return DouyinFeedURL(raw) != ""
}

func isDouyinHost(host string) bool {
	switch strings.TrimPrefix(strings.ToLower(host), "www.") {
	case "douyin.com", "m.douyin.com", "iesdouyin.com", "v.douyin.com":
		return true
	}
	return false
}

func douyinVideoIDFromURL(u *url.URL) string {
	if m := douyinVideoPath.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	q := u.Query()
	for _, key := range []string{"vid", "modal_id"} {
		if id := strings.TrimSpace(q.Get(key)); digits.MatchString(id) {
			return id
		}
	}
	return ""
}

func douyinSecUID(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if m := douyinUserPath.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	return ""
}

func (r Resolver) douyinBase() string {
	if r.DouyinSite != "" {
		return strings.TrimRight(r.DouyinSite, "/")
	}
	return "https://www.douyin.com"
}

func (r Resolver) resolveDouyin(ctx context.Context, u *url.URL) (Resolved, error) {
	if strings.EqualFold(u.Hostname(), "v.douyin.com") {
		expanded, err := r.expandDouyinShort(ctx, u)
		if err != nil {
			return Resolved{}, err
		}
		u = expanded
	}

	creatorURL := DouyinFeedURL(u.String())
	videoID := douyinVideoIDFromURL(u)

	// Pure creator profile page (no vid/modal_id): subscribe directly as a feed.
	if creatorURL != "" && videoID == "" {
		feed, err := r.ListDouyin(ctx, creatorURL)
		if err != nil {
			return Resolved{}, err
		}
		return Resolved{Kind: KindFeed, URL: creatorURL, Feed: feed}, nil
	}

	if videoID == "" {
		return Resolved{}, errDouyinLink
	}

	videoURL := "https://www.douyin.com/video/" + videoID
	preview, err := r.FetchDouyinPreview(ctx, videoURL, creatorURL)
	if err != nil {
		if errors.Is(err, ErrDouyinLogin) {
			return Resolved{}, err
		}
		// Fall back to a minimal preview so the user can still proceed.
		preview = DouyinPreview{
			VideoID:   videoID,
			VideoURL:  videoURL,
			AuthorURL: creatorURL,
		}
	}
	if preview.VideoID == "" {
		preview.VideoID = videoID
	}
	if preview.VideoURL == "" {
		preview.VideoURL = videoURL
	}
	if preview.AuthorURL == "" {
		preview.AuthorURL = creatorURL
	}

	item := FeedItem{
		GUID:     "douyin-" + videoID,
		Title:    preview.Title,
		AudioURL: preview.VideoURL,
		Thumb:    preview.Thumb,
		Duration: float64(preview.Duration),
	}
	return Resolved{
		Kind:    KindDouyin,
		URL:     preview.VideoURL,
		VideoID: videoID,
		Title:   preview.Title,
		Origin:  Douyin,
		Show:    preview.AuthorURL,
		Item:    item,
		Douyin:  &preview,
	}, nil
}

func (r Resolver) expandDouyinShort(ctx context.Context, u *url.URL) (*url.URL, error) {
	client := *r.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	target := "https://v.douyin.com" + u.EscapedPath()
	req, err := http.NewRequestWithContext(ctx, "GET", target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", douyinUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	loc, err := resp.Location()
	if err != nil {
		return nil, errDouyinLink
	}
	return loc, nil
}

// FetchDouyinPreview fetches metadata for a single Douyin video so the add-material
// screen can show title, cover, duration and creator before downloading.
func (r Resolver) FetchDouyinPreview(ctx context.Context, videoURL, knownCreatorURL string) (DouyinPreview, error) {
	v, ok := DouyinVideo(videoURL)
	if !ok {
		return DouyinPreview{}, errDouyinLink
	}
	id := strings.TrimPrefix(v.ID, "douyin-")

	// 0. Prefer the signed-in WebView channel (carries Douyin's own JS signatures).
	if r.DouyinFetchPreview != nil {
		return r.DouyinFetchPreview(ctx, v.PageURL, knownCreatorURL)
	}

	// 1. Try Douyin web detail API with signed-in cookie first.
	if preview, ok, err := r.douyinDetailAPI(ctx, id, knownCreatorURL); ok {
		return preview, nil
	} else if errors.Is(err, ErrDouyinLogin) {
		return DouyinPreview{}, err
	}

	// 2. Fallback to yt-dlp metadata extraction (no download).
	if preview, err := r.douyinPreviewViaYtDlp(ctx, v.PageURL, id, knownCreatorURL); err == nil {
		return preview, nil
	} else if errors.Is(err, ErrDouyinLogin) {
		return DouyinPreview{}, err
	}

	// 3. If we already know the creator URL, try reading creator profile for name/count.
	preview := DouyinPreview{
		VideoID:   id,
		VideoURL:  v.PageURL,
		AuthorURL: knownCreatorURL,
	}
	if knownCreatorURL != "" {
		if sec := douyinSecUID(knownCreatorURL); sec != "" {
			if prof, ok := r.douyinProfileAPI(ctx, sec); ok {
				preview.Author = prof.Nickname
				preview.AuthorHandle = prof.Handle
				preview.AuthorWorks = prof.AwemeCount
			}
		}
	}
	return preview, nil
}

// ListDouyin fetches a Douyin creator's profile and post list without downloading videos.
func (r Resolver) ListDouyin(ctx context.Context, feedURL string) (Feed, error) {
	canonical := DouyinFeedURL(feedURL)
	if canonical == "" {
		return Feed{}, errDouyinLink
	}
	secUID := douyinSecUID(canonical)
	if secUID == "" {
		return Feed{}, errDouyinLink
	}

	// 0. Prefer the signed-in WebView channel (carries Douyin's own JS signatures).
	if r.DouyinFetchFeed != nil {
		return r.DouyinFetchFeed(ctx, canonical)
	}

	var feed Feed
	// 1. Fetch creator profile via Web API when available.
	if prof, ok := r.douyinProfileAPI(ctx, secUID); ok {
		feed.Title = prof.Nickname
		feed.Author = prof.Nickname
		feed.Cover = prof.Avatar
		if prof.Handle != "" {
			feed.Profile.Handle = "抖音号：" + prof.Handle
		}
		feed.Profile.About = strings.TrimSpace(prof.Signature)
		if prof.AwemeCount > 0 {
			feed.Profile.Stats = fmt.Sprintf("%d 个作品", prof.AwemeCount)
		}
	}

	// 2. Fetch posts via Web API.
	items, apiErr := r.douyinPostsAPI(ctx, secUID)
	if apiErr == nil && len(items) > 0 {
		feed.Items = items
		if feed.Title == "" && items[0].Title != "" {
			feed.Title = "抖音博主"
		}
		if feed.Cover == "" {
			feed.Cover = items[0].Thumb
		}
		if feed.Profile.Stats == "" {
			feed.Profile.Stats = fmt.Sprintf("%d 个作品", len(items))
		}
		return feed, nil
	}
	if errors.Is(apiErr, ErrDouyinLogin) {
		return Feed{}, apiErr
	}

	// 3. Fallback to yt-dlp --flat-playlist --dump-json.
	ytFeed, err := r.douyinListViaYtDlp(ctx, canonical)
	if err != nil {
		if apiErr != nil {
			return Feed{}, apiErr
		}
		return Feed{}, err
	}
	if feed.Title != "" {
		ytFeed.Title = feed.Title
	}
	if feed.Author != "" {
		ytFeed.Author = feed.Author
	}
	if feed.Cover != "" {
		ytFeed.Cover = feed.Cover
	}
	if feed.Profile.Handle != "" {
		ytFeed.Profile.Handle = feed.Profile.Handle
	}
	if feed.Profile.About != "" {
		ytFeed.Profile.About = feed.Profile.About
	}
	if feed.Profile.Stats != "" {
		ytFeed.Profile.Stats = feed.Profile.Stats
	} else if len(ytFeed.Items) > 0 {
		ytFeed.Profile.Stats = fmt.Sprintf("%d 个作品", len(ytFeed.Items))
	}
	return ytFeed, nil
}

type douyinProfileInfo struct {
	Nickname   string
	Avatar     string
	Handle     string
	Signature  string
	AwemeCount int
}

func (r Resolver) douyinGetJSON(ctx context.Context, rawURL string, dst any) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://www.douyin.com/")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	if r.DouyinCookie != nil {
		if cookie := strings.TrimSpace(r.DouyinCookie()); cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
	}
	resp, err := r.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return resp.StatusCode, ErrDouyinLogin
	}
	if resp.StatusCode != http.StatusOK {
		return resp.StatusCode, fmt.Errorf("抖音返回状态 %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return resp.StatusCode, errors.New("抖音返回空响应")
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return resp.StatusCode, err
	}
	return resp.StatusCode, nil
}

func (r Resolver) douyinProfileAPI(ctx context.Context, secUID string) (douyinProfileInfo, bool) {
	endpoint := fmt.Sprintf("%s/aweme/v1/web/user/profile/other/?device_platform=webapp&aid=6383&sec_user_id=%s",
		r.douyinBase(), url.QueryEscape(secUID))
	var resp struct {
		StatusCode int `json:"status_code"`
		User       struct {
			Nickname     string `json:"nickname"`
			UniqueID     string `json:"unique_id"`
			ShortID      string `json:"short_id"`
			Signature    string `json:"signature"`
			AwemeCount   int    `json:"aweme_count"`
			AvatarLarger struct {
				URLList []string `json:"url_list"`
			} `json:"avatar_larger"`
			AvatarMedium struct {
				URLList []string `json:"url_list"`
			} `json:"avatar_medium"`
		} `json:"user"`
	}
	if _, err := r.douyinGetJSON(ctx, endpoint, &resp); err != nil || resp.StatusCode != 0 || resp.User.Nickname == "" {
		return douyinProfileInfo{}, false
	}
	handle := resp.User.UniqueID
	if handle == "" {
		handle = resp.User.ShortID
	}
	avatar := firstNonEmptyURL(resp.User.AvatarLarger.URLList)
	if avatar == "" {
		avatar = firstNonEmptyURL(resp.User.AvatarMedium.URLList)
	}
	return douyinProfileInfo{
		Nickname:   strings.TrimSpace(resp.User.Nickname),
		Avatar:     avatar,
		Handle:     handle,
		Signature:  strings.TrimSpace(resp.User.Signature),
		AwemeCount: resp.User.AwemeCount,
	}, true
}

func (r Resolver) douyinPostsAPI(ctx context.Context, secUID string) ([]FeedItem, error) {
	endpoint := fmt.Sprintf("%s/aweme/v1/web/aweme/post/?device_platform=webapp&aid=6383&sec_user_id=%s&count=20&max_cursor=0",
		r.douyinBase(), url.QueryEscape(secUID))
	var resp struct {
		StatusCode int `json:"status_code"`
		AwemeList  []struct {
			AwemeID    string `json:"aweme_id"`
			Desc       string `json:"desc"`
			CreateTime int64  `json:"create_time"`
			Duration   int    `json:"duration"`
			Video      struct {
				Duration int `json:"duration"`
				Cover    struct {
					URLList []string `json:"url_list"`
				} `json:"cover"`
				OriginCover struct {
					URLList []string `json:"url_list"`
				} `json:"origin_cover"`
			} `json:"video"`
			Statistics struct {
				DiggCount int64 `json:"digg_count"`
				PlayCount int64 `json:"play_count"`
			} `json:"statistics"`
		} `json:"aweme_list"`
	}
	if _, err := r.douyinGetJSON(ctx, endpoint, &resp); err != nil {
		return nil, err
	}
	if resp.StatusCode != 0 || len(resp.AwemeList) == 0 {
		return nil, errors.New("未读取到抖音作品列表")
	}
	items := make([]FeedItem, 0, len(resp.AwemeList))
	seen := map[string]bool{}
	for _, a := range resp.AwemeList {
		if a.AwemeID == "" || seen[a.AwemeID] {
			continue
		}
		seen[a.AwemeID] = true
		durMS := a.Video.Duration
		if durMS == 0 {
			durMS = a.Duration
		}
		sec := durMS / 1000
		if durMS > 0 && sec == 0 {
			sec = 1
		}
		thumb := firstNonEmptyURL(a.Video.Cover.URLList)
		if thumb == "" {
			thumb = firstNonEmptyURL(a.Video.OriginCover.URLList)
		}
		title := strings.TrimSpace(a.Desc)
		if title == "" {
			title = "抖音视频 " + a.AwemeID
		}
		var published time.Time
		if a.CreateTime > 0 {
			published = time.Unix(a.CreateTime, 0).UTC()
		}
		views := a.Statistics.PlayCount
		if views == 0 {
			views = a.Statistics.DiggCount
		}
		items = append(items, FeedItem{
			GUID:      "douyin-" + a.AwemeID,
			Title:     title,
			AudioURL:  "https://www.douyin.com/video/" + a.AwemeID,
			Thumb:     thumb,
			Published: published,
			Duration:  float64(sec),
			Views:     views,
		})
	}
	return items, nil
}

func (r Resolver) douyinDetailAPI(ctx context.Context, awemeID, knownCreatorURL string) (DouyinPreview, bool, error) {
	endpoint := fmt.Sprintf("%s/aweme/v1/web/aweme/detail/?device_platform=webapp&aid=6383&aweme_id=%s",
		r.douyinBase(), url.QueryEscape(awemeID))
	var resp struct {
		StatusCode  int `json:"status_code"`
		AwemeDetail struct {
			AwemeID  string `json:"aweme_id"`
			Desc     string `json:"desc"`
			Duration int    `json:"duration"`
			Author   struct {
				Nickname   string `json:"nickname"`
				SecUID     string `json:"sec_uid"`
				UniqueID   string `json:"unique_id"`
				ShortID    string `json:"short_id"`
				AwemeCount int    `json:"aweme_count"`
			} `json:"author"`
			Video struct {
				Duration int `json:"duration"`
				Width    int `json:"width"`
				Height   int `json:"height"`
				Cover    struct {
					URLList []string `json:"url_list"`
				} `json:"cover"`
				OriginCover struct {
					URLList []string `json:"url_list"`
				} `json:"origin_cover"`
			} `json:"video"`
		} `json:"aweme_detail"`
	}
	if _, err := r.douyinGetJSON(ctx, endpoint, &resp); err != nil {
		return DouyinPreview{}, false, err
	}
	d := resp.AwemeDetail
	if resp.StatusCode != 0 || (d.AwemeID == "" && d.Desc == "") {
		return DouyinPreview{}, false, nil
	}
	durMS := d.Video.Duration
	if durMS == 0 {
		durMS = d.Duration
	}
	sec := durMS / 1000
	if durMS > 0 && sec == 0 {
		sec = 1
	}
	thumb := firstNonEmptyURL(d.Video.Cover.URLList)
	if thumb == "" {
		thumb = firstNonEmptyURL(d.Video.OriginCover.URLList)
	}
	authorURL := knownCreatorURL
	if d.Author.SecUID != "" {
		authorURL = "https://www.douyin.com/user/" + d.Author.SecUID
	}
	handle := d.Author.UniqueID
	if handle == "" {
		handle = d.Author.ShortID
	}
	res := formatResolution(d.Video.Width, d.Video.Height)
	return DouyinPreview{
		VideoID:      awemeID,
		VideoURL:     "https://www.douyin.com/video/" + awemeID,
		Title:        strings.TrimSpace(d.Desc),
		Thumb:        thumb,
		Duration:     sec,
		Resolution:   res,
		Author:       strings.TrimSpace(d.Author.Nickname),
		AuthorURL:    authorURL,
		AuthorHandle: handle,
		AuthorWorks:  d.Author.AwemeCount,
	}, true, nil
}

func (r Resolver) douyinPreviewViaYtDlp(ctx context.Context, videoURL, videoID, knownCreatorURL string) (DouyinPreview, error) {
	if r.DouyinTool == nil {
		return DouyinPreview{}, errors.New("缺少视频下载组件")
	}
	binary, err := r.DouyinTool(ctx)
	if err != nil {
		return DouyinPreview{}, err
	}
	args := []string{"--skip-download", "--dump-single-json", "--no-warnings", "--no-playlist"}
	var cleanup func()
	if r.DouyinCookieFile != nil {
		if path, fn, err := r.DouyinCookieFile(ctx); err == nil && path != "" {
			args = append(args, "--cookies", path)
			cleanup = fn
		} else if errors.Is(err, ErrDouyinLogin) {
			return DouyinPreview{}, err
		}
	}
	if cleanup != nil {
		defer cleanup()
	}
	args = append(args, videoURL)
	out, stderr, err := runToolJSON(ctx, binary, args)
	if err != nil {
		if looksLikeDouyinLoginErr(stderr) {
			return DouyinPreview{}, ErrDouyinLogin
		}
		return DouyinPreview{}, err
	}
	var entry struct {
		ID          string  `json:"id"`
		Title       string  `json:"title"`
		Description string  `json:"description"`
		Thumbnail   string  `json:"thumbnail"`
		Duration    float64 `json:"duration"`
		Width       int     `json:"width"`
		Height      int     `json:"height"`
		Uploader    string  `json:"uploader"`
		Channel     string  `json:"channel"`
		ChannelURL  string  `json:"channel_url"`
		UploaderURL string  `json:"uploader_url"`
	}
	if err := json.Unmarshal(out, &entry); err != nil {
		return DouyinPreview{}, err
	}
	title := strings.TrimSpace(entry.Title)
	if title == "" {
		title = strings.TrimSpace(entry.Description)
	}
	author := strings.TrimSpace(entry.Uploader)
	if author == "" {
		author = strings.TrimSpace(entry.Channel)
	}
	authorURL := knownCreatorURL
	for _, cand := range []string{entry.ChannelURL, entry.UploaderURL} {
		if u := DouyinFeedURL(cand); u != "" {
			authorURL = u
			break
		}
	}
	return DouyinPreview{
		VideoID:    videoID,
		VideoURL:   videoURL,
		Title:      title,
		Thumb:      entry.Thumbnail,
		Duration:   int(entry.Duration + 0.5),
		Resolution: formatResolution(entry.Width, entry.Height),
		Author:     author,
		AuthorURL:  authorURL,
	}, nil
}

func (r Resolver) douyinListViaYtDlp(ctx context.Context, feedURL string) (Feed, error) {
	if r.DouyinTool == nil {
		return Feed{}, errors.New("缺少视频下载组件")
	}
	binary, err := r.DouyinTool(ctx)
	if err != nil {
		return Feed{}, err
	}
	args := []string{"--flat-playlist", "--dump-json", "--no-warnings", "--playlist-items", "1:30"}
	var cleanup func()
	if r.DouyinCookieFile != nil {
		if path, fn, err := r.DouyinCookieFile(ctx); err == nil && path != "" {
			args = append(args, "--cookies", path)
			cleanup = fn
		} else if errors.Is(err, ErrDouyinLogin) {
			return Feed{}, err
		}
	}
	if cleanup != nil {
		defer cleanup()
	}
	args = append(args, feedURL)
	out, stderr, err := runToolJSON(ctx, binary, args)
	if err != nil {
		if looksLikeDouyinLoginErr(stderr) {
			return Feed{}, ErrDouyinLogin
		}
		return Feed{}, fmt.Errorf("无法读取抖音博主作品：%s", strings.TrimSpace(stderr))
	}
	var feed Feed
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e struct {
			ID         string  `json:"id"`
			Title      string  `json:"title"`
			URL        string  `json:"url"`
			WebpageURL string  `json:"webpage_url"`
			Thumbnail  string  `json:"thumbnail"`
			Duration   float64 `json:"duration"`
			Uploader   string  `json:"uploader"`
			Channel    string  `json:"channel"`
			Timestamp  int64   `json:"timestamp"`
			ViewCount  int64   `json:"view_count"`
			LikeCount  int64   `json:"like_count"`
		}
		if json.Unmarshal([]byte(line), &e) != nil || e.ID == "" || seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		if feed.Title == "" {
			feed.Title = strings.TrimSpace(e.Uploader)
			if feed.Title == "" {
				feed.Title = strings.TrimSpace(e.Channel)
			}
			feed.Author = feed.Title
		}
		if feed.Cover == "" && e.Thumbnail != "" {
			feed.Cover = e.Thumbnail
		}
		pageURL := "https://www.douyin.com/video/" + e.ID
		var published time.Time
		if e.Timestamp > 0 {
			published = time.Unix(e.Timestamp, 0).UTC()
		}
		views := e.ViewCount
		if views == 0 {
			views = e.LikeCount
		}
		feed.Items = append(feed.Items, FeedItem{
			GUID:      "douyin-" + e.ID,
			Title:     strings.TrimSpace(e.Title),
			AudioURL:  pageURL,
			Thumb:     e.Thumbnail,
			Published: published,
			Duration:  e.Duration,
			Views:     views,
		})
	}
	if len(feed.Items) == 0 {
		return Feed{}, ErrDouyinLogin
	}
	if feed.Title == "" {
		feed.Title = "抖音博主"
	}
	return feed, nil
}

func runToolJSON(ctx context.Context, binary string, args []string) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	cmd := subprocess.CommandContext(ctx, binary, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.String(), err
}

func looksLikeDouyinLoginErr(stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "cookies") ||
		strings.Contains(lower, "fresh cookies") ||
		strings.Contains(lower, "403") ||
		strings.Contains(lower, "login") ||
		strings.Contains(lower, "sign in")
}

func firstNonEmptyURL(list []string) string {
	for _, s := range list {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func formatResolution(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	short := min(w, h)
	switch {
	case short >= 2160:
		return "4K"
	case short >= 1080:
		return "1080P"
	case short >= 720:
		return "720P"
	default:
		return fmt.Sprintf("%d×%d", w, h)
	}
}
