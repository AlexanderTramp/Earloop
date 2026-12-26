package source

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"earloop/internal/netx"
	"earloop/internal/subprocess"
)

// AtomLimit is how many videos a YouTube Atom feed lists; later ones can only
// be had from the playlist itself.
const AtomLimit = 15

// PlaylistOf names the YouTube playlist behind a subscription's feed address,
// or "" for feeds that have no such list: podcasts already list every episode.
// A channel's feed stands for its uploads playlist.
func (r Resolver) PlaylistOf(feedURL string) string {
	if !strings.HasPrefix(feedURL, r.YouTubeSite+"/feeds/videos.xml?") {
		return ""
	}
	u, err := url.Parse(feedURL)
	if err != nil {
		return ""
	}
	if list := u.Query().Get("playlist_id"); list != "" {
		return list
	}
	if id := u.Query().Get("channel_id"); channelID.MatchString(id) {
		return "UULF" + id[2:]
	}
	return ""
}

// ListPlaylist asks yt-dlp for count videos of a playlist, newest first,
// starting at the 1-based position from. Only the listing is read, not the
// videos, so it takes seconds. Dates are approximate for old videos: YouTube
// says "2 months ago" there.
func ListPlaylist(ctx context.Context, ytdlp, playlistID string, from, count int) ([]FeedItem, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := subprocess.CommandContext(ctx, ytdlp, "--flat-playlist", "--dump-json", "--no-warnings", "--sleep-requests", "0.75",
		"--playlist-items", fmt.Sprintf("%d-%d", from, from+count-1),
		"--extractor-args", "youtubetab:approximate_date",
		"--", "https://www.youtube.com/playlist?list="+url.QueryEscape(playlistID))
	cmd.Env = netx.ProxyEnv(os.Environ())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ytDlpError(stderr.String(), true)
	}
	return parsePlaylist(out), nil
}

// parsePlaylist reads yt-dlp's one-JSON-object-per-line listing. Lines that
// are not videos are skipped.
func parsePlaylist(output []byte) []FeedItem {
	var items []FeedItem
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var entry struct {
			ID        string  `json:"id"`
			Title     string  `json:"title"`
			Views     int64   `json:"view_count"`
			Timestamp int64   `json:"timestamp"`
			Duration  float64 `json:"duration"`
		}
		if json.Unmarshal(scanner.Bytes(), &entry) != nil || !youtubeID.MatchString(entry.ID) {
			continue
		}
		item := FeedItem{GUID: "yt:video:" + entry.ID, Title: strings.TrimSpace(entry.Title), AudioURL: youtubeWatch + entry.ID, Views: entry.Views, Duration: entry.Duration}
		if entry.Timestamp > 0 {
			item.Published = time.Unix(entry.Timestamp, 0)
		}
		items = append(items, item)
	}
	return items
}
