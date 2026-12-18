package source

import (
	"net/url"
	"regexp"
	"strings"
)

// Video is a video on a site that yt-dlp downloads from.
type Video struct {
	// Origin names the site, as the library shows it.
	Origin string
	// ID is the site's id of the video, and the name its files are saved under.
	ID string
	// PageURL is the address of the video's page.
	PageURL string
}

// YouTubeVideo is the YouTube video with the given id.
func YouTubeVideo(id string) Video {
	return Video{Origin: "YouTube", ID: id, PageURL: youtubeWatch + id}
}

// bbcOrigin names BBC Learning English as the library shows it.
const bbcOrigin = "BBC Learning English"

// IsBBC reports whether origin is the library's name for BBC Learning English,
// alone or followed by the show it was subscribed through ("BBC Learning
// English · Real Easy English").
func IsBBC(origin string) bool {
	return origin == bbcOrigin || strings.HasPrefix(origin, bbcOrigin+" · ")
}

var unsafeID = regexp.MustCompile(`[^a-z0-9]+`)

// IsYouTube reports whether the video is on YouTube.
func (v Video) IsYouTube() bool { return v.Origin == "YouTube" }

// BBCVideo is the video on an episode page of BBC Learning English, such as
// .../learningenglish/english/features/real-easy-english/261120. yt-dlp finds
// the video on the page. It reports false for any other address.
func BBCVideo(raw string) (Video, bool) {
	u, err := url.Parse(raw)
	if err != nil {
		return Video{}, false
	}
	if host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www."); host != "bbc.co.uk" {
		return Video{}, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 5 || parts[0] != "learningenglish" {
		return Video{}, false
	}
	id := "bbc-" + strings.Trim(unsafeID.ReplaceAllString(strings.ToLower(strings.Join(parts[len(parts)-2:], "-")), "-"), "-")
	return Video{Origin: bbcOrigin, ID: id, PageURL: "https://www.bbc.co.uk/" + strings.Join(parts, "/")}, true
}

// VideoOf recognises a stored video link. Subscribed shows keep their videos
// as page links, which says where each one is downloaded from.
func VideoOf(raw string) (Video, bool) {
	if id := YouTubeVideoID(raw); id != "" {
		return YouTubeVideo(id), true
	}
	if v, ok := BilibiliVideo(raw); ok {
		return v, true
	}
	if v, ok := DouyinVideo(raw); ok {
		return v, true
	}
	return BBCVideo(raw)
}
