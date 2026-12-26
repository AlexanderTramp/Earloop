package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"earloop/internal/netx"
	"earloop/internal/source"
	"github.com/egoist/mygo"
)

// douyinFetchFeedViaWebView loads the creator's Douyin profile inside a hidden,
// muted WebView sharing the signed-in Douyin session so Douyin's own page
// scripts sign the API requests (a_bogus / msToken), falling back to DOM
// extraction if the API returns empty.
func (a *app) douyinFetchFeedViaWebView(ctx context.Context, feedURL string) (source.Feed, error) {
	if a.douyin == nil || a.douyin.session == nil || !mygo.WebViewAvailable() {
		return source.Feed{}, source.ErrDouyinLogin
	}
	if _, err := a.douyin.verify(); err != nil {
		return source.Feed{}, err
	}
	u, err := url.Parse(feedURL)
	if err != nil {
		return source.Feed{}, err
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 {
		return source.Feed{}, errors.New("无效的抖音博主主页链接")
	}
	secUID := parts[len(parts)-1]

	raw, err := a.runDouyinWebViewScript(ctx, feedURL, fmt.Sprintf(`(function(){
		window.__earloopRes = null;
		(async function(){
			const sec = %q;
			const out = { profile: null, posts: null, dom: null, err: "" };
			const getJSON = async (u) => {
				try {
					const r = await fetch(u, { credentials: "include" });
					if (!r.ok) return null;
					const txt = await r.text();
					if (!txt) return null;
					return JSON.parse(txt);
				} catch (e) { return null; }
			};
			try {
				out.profile = await getJSON("/aweme/v1/web/user/profile/other/?device_platform=webapp&aid=6383&sec_user_id=" + encodeURIComponent(sec));
				out.posts = await getJSON("/aweme/v1/web/aweme/post/?device_platform=webapp&aid=6383&sec_user_id=" + encodeURIComponent(sec) + "&count=20&max_cursor=0");
			} catch (e) { out.err = String(e); }

			// Always collect rendered DOM as fallback when API is empty or throttled.
			const collectDOM = () => {
				const h1 = document.querySelector("h1");
				const title = (h1 && h1.textContent || document.title.replace(/\s*-\s*抖音.*$/, "")).trim();
				const bodyText = document.body ? document.body.innerText : "";
				const handleMatch = bodyText.match(/抖音号[：:]\s*([^\s\n]+)/);
				let avatar = "";
				for (const img of document.querySelectorAll("img")) {
					const r = img.getBoundingClientRect();
					if (r.width >= 64 && r.width <= 160 && Math.abs(r.width - r.height) < 12 && img.src && img.src.startsWith("http")) {
						avatar = img.src;
						break;
					}
				}
				const seen = new Set();
				const items = [];
				for (const a of document.querySelectorAll('a[href*="/video/"]')) {
					const m = (a.getAttribute("href") || "").match(/\/video\/(\d+)/);
					if (!m || seen.has(m[1])) continue;
					seen.add(m[1]);
					const img = a.querySelector("img");
					const t = ((img && img.alt) || a.innerText || "").replace(/\s+/g, " ").trim();
					items.push({
						id: m[1],
						title: t,
						thumb: (img && img.src) || ""
					});
				}
				return { title, handle: handleMatch ? handleMatch[1] : "", avatar, items };
			};
			if (!out.posts || !out.posts.aweme_list || out.posts.aweme_list.length === 0) {
				await new Promise(r => setTimeout(r, 1800));
			}
			out.dom = collectDOM();
			window.__earloopRes = JSON.stringify(out);
		})();
		return "started";
	})()`, secUID))
	if err != nil {
		return source.Feed{}, err
	}

	var payload struct {
		Profile *struct {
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
		} `json:"profile"`
		Posts *struct {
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
		} `json:"posts"`
		DOM *struct {
			Title  string `json:"title"`
			Handle string `json:"handle"`
			Avatar string `json:"avatar"`
			Items  []struct {
				ID    string `json:"id"`
				Title string `json:"title"`
				Thumb string `json:"thumb"`
			} `json:"items"`
		} `json:"dom"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return source.Feed{}, fmt.Errorf("解析抖音博主主页数据失败：%w", err)
	}

	var feed source.Feed
	if payload.Profile != nil && payload.Profile.StatusCode == 0 && payload.Profile.User.Nickname != "" {
		u := payload.Profile.User
		feed.Title = strings.TrimSpace(u.Nickname)
		feed.Author = feed.Title
		feed.Cover = firstNonEmptyStr(u.AvatarLarger.URLList, u.AvatarMedium.URLList)
		handle := u.UniqueID
		if handle == "" {
			handle = u.ShortID
		}
		if handle != "" {
			feed.Profile.Handle = "抖音号：" + handle
		}
		feed.Profile.About = strings.TrimSpace(u.Signature)
		if u.AwemeCount > 0 {
			feed.Profile.Stats = fmt.Sprintf("%d 个作品", u.AwemeCount)
		}
	}

	if payload.Posts != nil && len(payload.Posts.AwemeList) > 0 {
		seen := map[string]bool{}
		for _, item := range payload.Posts.AwemeList {
			if item.AwemeID == "" || seen[item.AwemeID] {
				continue
			}
			seen[item.AwemeID] = true
			durMS := item.Video.Duration
			if durMS == 0 {
				durMS = item.Duration
			}
			sec := float64(durMS) / 1000.0
			thumb := firstNonEmptyStr(item.Video.Cover.URLList, item.Video.OriginCover.URLList)
			title := strings.TrimSpace(item.Desc)
			if title == "" {
				title = "抖音视频 " + item.AwemeID
			}
			var pub time.Time
			if item.CreateTime > 0 {
				pub = time.Unix(item.CreateTime, 0).UTC()
			}
			views := item.Statistics.PlayCount
			if views == 0 {
				views = item.Statistics.DiggCount
			}
			feed.Items = append(feed.Items, source.FeedItem{
				GUID:      "douyin-" + item.AwemeID,
				Title:     title,
				AudioURL:  "https://www.douyin.com/video/" + item.AwemeID,
				Thumb:     thumb,
				Published: pub,
				Duration:  sec,
				Views:     views,
			})
		}
	}

	// Fallback to rendered DOM if API list was empty.
	if payload.DOM != nil {
		if feed.Title == "" && payload.DOM.Title != "" {
			feed.Title = payload.DOM.Title
			feed.Author = payload.DOM.Title
		}
		if feed.Cover == "" && payload.DOM.Avatar != "" {
			feed.Cover = payload.DOM.Avatar
		}
		if feed.Profile.Handle == "" && payload.DOM.Handle != "" {
			feed.Profile.Handle = "抖音号：" + payload.DOM.Handle
		}
		if len(feed.Items) == 0 && len(payload.DOM.Items) > 0 {
			for _, it := range payload.DOM.Items {
				title := strings.TrimSpace(it.Title)
				if title == "" {
					title = "抖音视频 " + it.ID
				}
				feed.Items = append(feed.Items, source.FeedItem{
					GUID:     "douyin-" + it.ID,
					Title:    title,
					AudioURL: "https://www.douyin.com/video/" + it.ID,
					Thumb:    it.Thumb,
				})
			}
		}
	}

	if len(feed.Items) == 0 {
		return source.Feed{}, errors.New("未读取到抖音博主作品，请稍后重试或在「设置 → 转写与工具 → 抖音登录状态」重新登录")
	}
	if feed.Title == "" {
		feed.Title = "抖音博主"
		feed.Author = feed.Title
	}
	if feed.Cover == "" {
		feed.Cover = feed.Items[0].Thumb
	}
	if feed.Profile.Stats == "" {
		feed.Profile.Stats = fmt.Sprintf("%d 个作品", len(feed.Items))
	}
	return feed, nil
}

// douyinFetchPreviewViaWebView loads a single Douyin video page inside a
// hidden muted WebView sharing the signed-in session to read title, cover,
// duration, resolution and creator profile.
func (a *app) douyinFetchPreviewViaWebView(ctx context.Context, videoURL, knownCreatorURL string) (source.DouyinPreview, error) {
	v, ok := source.DouyinVideo(videoURL)
	if !ok {
		return source.DouyinPreview{}, errors.New("无效的抖音视频链接")
	}
	videoID := strings.TrimPrefix(v.ID, "douyin-")
	if a.douyin == nil || a.douyin.session == nil || !mygo.WebViewAvailable() {
		return source.DouyinPreview{}, source.ErrDouyinLogin
	}
	if _, err := a.douyin.verify(); err != nil {
		return source.DouyinPreview{}, err
	}

	loadURL := v.PageURL
	if knownCreatorURL != "" {
		loadURL = knownCreatorURL + "?vid=" + videoID
	}

	raw, err := a.runDouyinWebViewScript(ctx, loadURL, fmt.Sprintf(`(function(){
		window.__earloopRes = null;
		(async function(){
			const id = %q;
			const out = { detail: null, dom: null };
			try {
				const r = await fetch("/aweme/v1/web/aweme/detail/?device_platform=webapp&aid=6383&aweme_id=" + encodeURIComponent(id), { credentials: "include" });
				if (r.ok) {
					const txt = await r.text();
					if (txt) out.detail = JSON.parse(txt);
				}
			} catch (e) {}
			if (!out.detail || !out.detail.aweme_detail) {
				await new Promise(r => setTimeout(r, 1500));
			}
			const h1 = document.querySelector("h1");
			const authorLink = document.querySelector('a[href*="/user/"]');
			const vidEl = document.querySelector("video");
			out.dom = {
				title: ((h1 && h1.textContent) || document.title.replace(/\s*-\s*抖音.*$/, "")).trim(),
				author: (authorLink && authorLink.textContent || "").trim(),
				authorHref: (authorLink && authorLink.getAttribute("href")) || "",
				duration: (vidEl && isFinite(vidEl.duration)) ? Math.round(vidEl.duration) : 0,
				width: (vidEl && vidEl.videoWidth) || 0,
				height: (vidEl && vidEl.videoHeight) || 0,
				poster: (vidEl && vidEl.poster) || ""
			};
			window.__earloopRes = JSON.stringify(out);
		})();
		return "started";
	})()`, videoID))
	if err != nil {
		return source.DouyinPreview{
			VideoID:   videoID,
			VideoURL:  v.PageURL,
			AuthorURL: knownCreatorURL,
		}, nil
	}

	var payload struct {
		Detail *struct {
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
		} `json:"detail"`
		DOM *struct {
			Title      string `json:"title"`
			Author     string `json:"author"`
			AuthorHref string `json:"authorHref"`
			Duration   int    `json:"duration"`
			Width      int    `json:"width"`
			Height     int    `json:"height"`
			Poster     string `json:"poster"`
		} `json:"dom"`
	}
	_ = json.Unmarshal([]byte(raw), &payload)

	preview := source.DouyinPreview{
		VideoID:   videoID,
		VideoURL:  v.PageURL,
		AuthorURL: knownCreatorURL,
	}
	if payload.Detail != nil && payload.Detail.StatusCode == 0 && (payload.Detail.AwemeDetail.AwemeID != "" || payload.Detail.AwemeDetail.Desc != "") {
		d := payload.Detail.AwemeDetail
		durMS := d.Video.Duration
		if durMS == 0 {
			durMS = d.Duration
		}
		preview.Title = strings.TrimSpace(d.Desc)
		preview.Thumb = firstNonEmptyStr(d.Video.Cover.URLList, d.Video.OriginCover.URLList)
		preview.Duration = durMS / 1000
		if durMS > 0 && preview.Duration == 0 {
			preview.Duration = 1
		}
		preview.Resolution = resolutionLabel(d.Video.Width, d.Video.Height)
		preview.Author = strings.TrimSpace(d.Author.Nickname)
		if d.Author.SecUID != "" {
			preview.AuthorURL = "https://www.douyin.com/user/" + d.Author.SecUID
		}
		preview.AuthorHandle = d.Author.UniqueID
		if preview.AuthorHandle == "" {
			preview.AuthorHandle = d.Author.ShortID
		}
		preview.AuthorWorks = d.Author.AwemeCount
	}
	if payload.DOM != nil {
		if preview.Title == "" {
			preview.Title = payload.DOM.Title
		}
		if preview.Author == "" {
			preview.Author = payload.DOM.Author
		}
		if preview.AuthorURL == "" && payload.DOM.AuthorHref != "" {
			href := payload.DOM.AuthorHref
			if strings.HasPrefix(href, "/") {
				href = "https://www.douyin.com" + href
			}
			if u := source.DouyinFeedURL(href); u != "" {
				preview.AuthorURL = u
			}
		}
		if preview.Duration == 0 {
			preview.Duration = payload.DOM.Duration
		}
		if preview.Resolution == "" {
			preview.Resolution = resolutionLabel(payload.DOM.Width, payload.DOM.Height)
		}
		if preview.Thumb == "" {
			preview.Thumb = payload.DOM.Poster
		}
	}
	return preview, nil
}

func (a *app) runDouyinWebViewScript(ctx context.Context, pageURL, script string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()

	w := mygo.NewWindow(mygo.WindowOptions{
		Title:  "Douyin",
		Width:  1280,
		Height: 800,
		Hidden: true,
		URL:    pageURL,
		Page:   mygo.PageOptions{Session: a.douyin.session},
	})
	defer w.Close()

	page := w.Page()
	if page == nil {
		return "", errors.New("无法初始化抖音页面")
	}
	page.SetAudioMuted(true)

	loaded := make(chan struct{}, 1)
	off := page.OnDidFinishLoad(func() {
		select {
		case loaded <- struct{}{}:
		default:
		}
	})
	defer off()

	// Wait for initial load (cap at 10s in case subresources keep spinning).
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-loaded:
	case <-time.After(10 * time.Second):
	}

	// Give Douyin's page scripts (bdms.js) a moment to initialize fetch hooks.
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(800 * time.Millisecond):
	}

	if _, err := page.EvalContext(ctx, script); err != nil {
		return "", fmt.Errorf("无法读取抖音页面：%w", err)
	}

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-ticker.C:
			val, err := page.EvalContext(ctx, "window.__earloopRes")
			if err != nil {
				continue
			}
			if s, ok := val.(string); ok && s != "" {
				return s, nil
			}
		}
	}
}

func firstNonEmptyStr(lists ...[]string) string {
	for _, list := range lists {
		for _, s := range list {
			if strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func resolutionLabel(w, h int) string {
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

// douyinDownloadViaWebView resolves direct MP4 stream URLs through the signed-in
// hidden WebView (bypassing yt-dlp's Douyin cookie/signature blocks) and streams
// the video directly into the media directory.
func (a *app) douyinDownloadViaWebView(ctx context.Context, report func(string), video source.Video) (source.YouTubeResult, error) {
	if a.douyin == nil || a.douyin.session == nil || !mygo.WebViewAvailable() {
		return source.YouTubeResult{}, source.ErrDouyinLogin
	}
	if _, err := a.douyin.verify(); err != nil {
		return source.YouTubeResult{}, err
	}
	videoID := strings.TrimPrefix(video.ID, "douyin-")
	if report != nil {
		report("正在获取抖音视频地址…")
	}

	raw, err := a.runDouyinWebViewScript(ctx, video.PageURL, fmt.Sprintf(`(function(){
		window.__earloopRes = null;
		(async function(){
			const id = %q;
			const out = { title: "", urls: [], captions: [] };
			const normalizeURL = (u) => {
				if (typeof u !== "string") return "";
				u = u.trim();
				if (u.startsWith("//")) u = "https:" + u;
				return /^https?:\/\//.test(u) ? u : "";
			};
			const pushURL = (u) => {
				const nu = normalizeURL(u);
				if (nu && !out.urls.includes(nu)) out.urls.push(nu);
			};
			const pushURLs = (list) => {
				if (!Array.isArray(list)) return;
				for (const u of list) pushURL(u);
			};
			const extractVideoObj = (d) => {
				if (!d) return;
				if (!out.title && d.desc) out.title = String(d.desc).trim();
				const v = d.video || {};
				if (v.cla_info && Array.isArray(v.cla_info.caption_infos)) {
					for (const cap of v.cla_info.caption_infos) {
						const cu = normalizeURL(cap && cap.url);
						if (cu && !out.captions.some(c => c.url === cu)) {
							out.captions.push({
								lang: String(cap.language_code || cap.lang || "").toLowerCase(),
								format: String(cap.caption_format || "webvtt").toLowerCase(),
								url: cu
							});
						}
					}
				}
				if (Array.isArray(v.bit_rate)) {
					const sorted = v.bit_rate.slice().sort((a, b) => {
						const aH264 = (a.is_h265 === 0) ? 1 : 0;
						const bH264 = (b.is_h265 === 0) ? 1 : 0;
						if (aH264 !== bH264) return bH264 - aH264;
						return (b.bit_rate || 0) - (a.bit_rate || 0);
					});
					for (const br of sorted) {
						pushURLs(br && br.play_addr && br.play_addr.url_list);
					}
				}
				pushURLs(v.play_addr_h264 && v.play_addr_h264.url_list);
				pushURLs(v.play_addr && v.play_addr.url_list);
				if (v.playApi) pushURL(v.playApi);
			};

			// 1. Try signed aweme/detail API up to 3 times (wait for bdms.js hook to settle).
			for (let attempt = 0; attempt < 3 && out.urls.length === 0; attempt++) {
				if (attempt > 0) await new Promise(r => setTimeout(r, 1200));
				try {
					const r = await fetch("/aweme/v1/web/aweme/detail/?device_platform=webapp&aid=6383&aweme_id=" + encodeURIComponent(id), { credentials: "include" });
					if (r.ok) {
						const txt = await r.text();
						if (txt) {
							const j = JSON.parse(txt);
							extractVideoObj(j && j.aweme_detail);
						}
					}
				} catch (e) {}
			}

			// 2. Fallback: scan SSR RENDER_DATA script if present.
			if (out.urls.length === 0) {
				try {
					const el = document.getElementById("RENDER_DATA");
					if (el && el.textContent) {
						const data = JSON.parse(decodeURIComponent(el.textContent));
						const walk = (obj, depth) => {
							if (!obj || typeof obj !== "object" || depth > 8) return;
							if (obj.awemeId === id || obj.aweme_id === id) extractVideoObj(obj);
							if (obj.play_addr && obj.play_addr.url_list) pushURLs(obj.play_addr.url_list);
							if (obj.playApi) pushURL(obj.playApi);
							for (const k of Object.keys(obj)) walk(obj[k], depth + 1);
						};
						walk(data, 0);
					}
				} catch (e) {}
			}

			// 3. Fallback: poll DOM <video>/<source> and PerformanceResourceTiming for real vod URLs.
			for (let wait = 0; wait < 8 && out.urls.length === 0; wait++) {
				for (const vid of document.querySelectorAll("video")) {
					pushURL(vid.currentSrc);
					pushURL(vid.src);
					for (const s of vid.querySelectorAll("source[src]")) {
						pushURL(s.getAttribute("src"));
					}
				}
				if (out.urls.length === 0 && window.performance && performance.getEntriesByType) {
					for (const entry of performance.getEntriesByType("resource")) {
						const name = entry && entry.name || "";
						if (/douyinvod\.com|bytevcloudcdn\.com|\/aweme\/v1\/play/i.test(name) && !/\.m3u8/i.test(name)) {
							pushURL(name);
						}
					}
				}
				if (out.urls.length > 0) break;
				await new Promise(r => setTimeout(r, 600));
			}

			if (!out.title) {
				const h1 = document.querySelector("h1");
				out.title = ((h1 && h1.textContent) || document.title.replace(/\s*-\s*抖音.*$/, "")).trim();
			}
			window.__earloopRes = JSON.stringify(out);
		})();
		return "started";
	})()`, videoID))
	if err != nil {
		return source.YouTubeResult{}, err
	}

	var payload struct {
		Title    string   `json:"title"`
		URLs     []string `json:"urls"`
		Captions []struct {
			Lang   string `json:"lang"`
			Format string `json:"format"`
			URL    string `json:"url"`
		} `json:"captions"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return source.YouTubeResult{}, fmt.Errorf("解析抖音视频地址失败：%w", err)
	}
	if len(payload.URLs) == 0 {
		return source.YouTubeResult{}, errors.New("未获取到抖音视频播放地址，请稍后重试")
	}

	mediaDir := filepath.Join(a.dataDir, "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		return source.YouTubeResult{}, err
	}
	dest := filepath.Join(mediaDir, video.ID+".mp4")
	cookie := a.douyin.cookieHeader()

	// Layer 1: download Douyin official caption track (cla_info) when available.
	var subtitlePath string
	if len(payload.Captions) > 0 {
		chosen := payload.Captions[0]
		for _, cap := range payload.Captions {
			if strings.HasPrefix(cap.Lang, "en") {
				chosen = cap
				break
			}
		}
		ext := ".vtt"
		if strings.Contains(chosen.Format, "srt") {
			ext = ".srt"
		}
		subDest := filepath.Join(mediaDir, video.ID+ext)
		if err := downloadDouyinSubtitle(ctx, a.resolver.HTTP, chosen.URL, cookie, subDest); err == nil {
			subtitlePath = subDest
		}
	}

	var lastErr error
	for _, streamURL := range payload.URLs {
		if err := downloadDouyinStream(ctx, a.resolver.HTTP, streamURL, cookie, dest, report); err == nil {
			return source.YouTubeResult{
				Title:        payload.Title,
				MediaPath:    dest,
				SubtitlePath: subtitlePath,
			}, nil
		} else {
			lastErr = err
			if ctx.Err() != nil {
				return source.YouTubeResult{}, ctx.Err()
			}
		}
	}
	return source.YouTubeResult{}, fmt.Errorf("抖音视频下载失败：%w", lastErr)
}

func isDouyinTrustedHost(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	trusted := []string{
		"douyin.com",
		"douyinvod.com",
		"douyinpic.com",
		"bytedance.com",
		"bytevcloudapi.com",
		"bytecdn.cn",
		"snssdk.com",
		"amemv.com",
		"zjcdn.com",
		"iesdouyin.com",
	}
	for _, suffix := range trusted {
		if host == suffix || strings.HasSuffix(host, "."+suffix) {
			return true
		}
	}
	return false
}

func douyinSafeClient(base *http.Client) *http.Client {
	if base == nil {
		base = netx.NewClient()
	}
	clone := *base
	clone.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("重定向次数过多")
		}
		if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
			return fmt.Errorf("不支持的跳转协议：%s", req.URL.Scheme)
		}
		if !isDouyinTrustedHost(req.URL.String()) {
			req.Header.Del("Cookie")
		}
		return nil
	}
	return &clone
}

func downloadDouyinSubtitle(ctx context.Context, client *http.Client, rawURL, cookie, dest string) error {
	req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://www.douyin.com/")
	if cookie != "" && isDouyinTrustedHost(rawURL) {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := douyinSafeClient(client).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil || len(bytes.TrimSpace(data)) == 0 {
		return errors.New("官方字幕内容为空")
	}
	return os.WriteFile(dest, data, 0o600)
}

const maxDouyinVideoBytes int64 = 2 << 30 // 2 GiB safety cap

func downloadDouyinStream(ctx context.Context, client *http.Client, rawURL, cookie, dest string, report func(string)) error {
	req, err := http.NewRequestWithContext(ctx, "GET", rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://www.douyin.com/")
	if cookie != "" && isDouyinTrustedHost(rawURL) {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := douyinSafeClient(client).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/html") || strings.Contains(ct, "application/json") {
		return fmt.Errorf("返回了非视频内容 (%s)", ct)
	}

	part := dest + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		f.Close()
		_ = os.Remove(part)
	}()

	var progress func(int64, int64)
	if report != nil {
		progress = downloadReporter(report, "正在下载视频")
	}
	buf := make([]byte, 64*1024)
	var done int64
	total := resp.ContentLength
	limited := io.LimitReader(resp.Body, maxDouyinVideoBytes+1)
	for {
		n, rerr := limited.Read(buf)
		if n > 0 {
			done += int64(n)
			if done > maxDouyinVideoBytes {
				return errors.New("视频文件超过大小上限")
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			if progress != nil {
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if done < 1024 {
		return errors.New("下载的视频文件不完整")
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(part, dest)
}
