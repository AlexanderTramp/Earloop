package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"earloop/internal/netx"
)

// BBC Learning English embeds some videos that have no programme page of their
// own. yt-dlp reads that page, so it fails with "HTTP Error 404" even though
// the BBC serves the video: its player asks the playlist of the clip for the
// version, and the media selector for the stream and the captions. The same
// calls are made here, and yt-dlp is then given the stream itself.
var (
	bbcSite          = "https://www.bbc.co.uk"
	bbcMediaSelector = "https://open.live.bbc.co.uk/mediaselector/6/select/version/2.0/mediaset/iptv-all/vpid/"
	bbcVideoOnPage   = regexp.MustCompile(`<img[^>]*\bdata-type="video"[^>]*\bdata-pid="([a-z0-9]+)"`)
)

// bbcStreams are the files the BBC serves for the video of an episode page.
type bbcStreams struct {
	// Title is the title the BBC gives the video.
	Title string
	// HLS is the address of the video's HLS playlist, which yt-dlp can read.
	HLS string
	// Captions is the address of the TTML captions, or "".
	Captions string
}

// isBBCMissingPage reports whether yt-dlp stopped at a BBC page that is gone.
func isBBCMissingPage(video Video, output string) bool {
	return video.Origin == bbcOrigin && strings.Contains(output, "HTTP Error 404")
}

// resolveBBCStreams finds the video of an episode page and its streams.
func resolveBBCStreams(ctx context.Context, client *http.Client, pageURL string) (bbcStreams, error) {
	page, err := DownloadText(ctx, client, pageURL)
	if err != nil {
		return bbcStreams{}, err
	}
	found := bbcVideoOnPage.FindSubmatch(page)
	if found == nil {
		return bbcStreams{}, errors.New("页面上没有视频")
	}
	body, err := DownloadText(ctx, client, bbcSite+"/programmes/"+string(found[1])+"/playlist.json")
	if err != nil {
		return bbcStreams{}, err
	}
	var playlist struct {
		Default struct {
			PID    string `json:"pid"`
			Config struct {
				Title string `json:"title"`
			} `json:"smpConfig"`
		} `json:"defaultAvailableVersion"`
	}
	if err := json.Unmarshal(body, &playlist); err != nil || playlist.Default.PID == "" {
		return bbcStreams{}, errors.New("没有找到视频版本")
	}
	body, err = DownloadText(ctx, client, bbcMediaSelector+playlist.Default.PID+"/format/json")
	if err != nil {
		return bbcStreams{}, err
	}
	var selection struct {
		Media []struct {
			Kind       string `json:"kind"`
			Connection []struct {
				Href   string `json:"href"`
				Format string `json:"transferFormat"`
			} `json:"connection"`
		} `json:"media"`
	}
	if err := json.Unmarshal(body, &selection); err != nil {
		return bbcStreams{}, err
	}
	streams := bbcStreams{Title: strings.TrimSpace(playlist.Default.Config.Title)}
	for _, media := range selection.Media {
		for _, c := range media.Connection {
			switch {
			case media.Kind == "video" && c.Format == "hls":
				streams.HLS = preferSecure(streams.HLS, c.Href)
			case media.Kind == "captions":
				streams.Captions = preferSecure(streams.Captions, c.Href)
			}
		}
	}
	if streams.HLS == "" {
		return bbcStreams{}, errors.New("BBC 没有提供视频流")
	}
	return streams, nil
}

// fetchBBCStreams downloads a BBC video that yt-dlp could not find by its
// page: the captions are saved as <id>.en.ttml, the video by its stream.
func fetchBBCStreams(ctx context.Context, binary string, video Video, dir string, args []string, opts YouTubeOptions) (YouTubeResult, error) {
	client := netx.NewClient()
	streams, err := resolveBBCStreams(ctx, client, video.PageURL)
	if err != nil {
		return YouTubeResult{}, fmt.Errorf("下载失败：BBC 没有公开这个视频（%w）", err)
	}
	if streams.Captions != "" {
		// Without captions the video is still worth having.
		if captions, err := DownloadText(ctx, client, streams.Captions); err == nil {
			_ = os.WriteFile(filepath.Join(dir, video.ID+".en.ttml"), captions, 0o600)
		}
	}
	out, err := runYtDlp(ctx, binary, args, []string{"--", streams.HLS}, opts.Login, opts)
	if err != nil {
		if ctx.Err() != nil {
			return YouTubeResult{}, ctx.Err()
		}
		return YouTubeResult{}, ytDlpError(out, false)
	}
	result, err := readResult(dir, video.ID, []string{".mp4", ".m4a"})
	if err == nil && streams.Title != "" {
		result.Title = streams.Title
	}
	return result, err
}

// preferSecure keeps the first address, unless it is plain http and the new one
// is https.
func preferSecure(current, href string) string {
	if !strings.HasPrefix(href, "http") {
		return current
	}
	if current == "" || !strings.HasPrefix(current, "https://") && strings.HasPrefix(href, "https://") {
		return href
	}
	return current
}
