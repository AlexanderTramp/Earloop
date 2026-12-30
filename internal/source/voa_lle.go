package source

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// VOALLEFeedURL names the built-in VOA Let's Learn English course. Like
// NCEFeedURL, it is a fixed catalogue listed without network access; every
// lesson is a public-domain U.S. government work by VOA Learning English.
const VOALLEFeedURL = "https://learningenglish.voanews.com/p/5644.html"

// VOA Let's Learn English media, subtitles and thumbnails are mirrored on
// Earloop's Cloudflare R2 bucket so learners in mainland China can download
// lessons directly without a proxy or yt-dlp.
const (
	voaLLER2Base     = "https://assets.alexgilfoyle.uk/voa-lle/"
	voaLLEYTThumbPre = "https://i.ytimg.com/vi/"
	voaLLEYTThumbSuf = "/hqdefault.jpg"
)

//go:embed voa_lle.json
var voaLLEJSON []byte

type voaLLELesson struct {
	Number  int    `json:"number"`
	Title   string `json:"title"`
	VideoID string `json:"videoId"`
	PageURL string `json:"pageUrl"`
}

type voaLLELevel struct {
	Key      string         `json:"key"`
	Name     string         `json:"name"`
	Subtitle string         `json:"subtitle"`
	Lessons  []voaLLELesson `json:"lessons"`
}

var (
	voaLLELevels      = mustLoadVOALLE(voaLLEJSON)
	voaLLEByGUID      = indexVOALLEByGUID(voaLLELevels)
	voaLLER2ThumbByID = indexVOALLEThumbs(voaLLELevels)
)

func mustLoadVOALLE(data []byte) []voaLLELevel {
	var levels []voaLLELevel
	if err := json.Unmarshal(data, &levels); err != nil {
		panic("voa_lle.json: " + err.Error())
	}
	return levels
}

func voaLLEKeyBase(levelKey string, number int, videoID string) string {
	return fmt.Sprintf("%s/%02d-%s", strings.ToLower(levelKey), number, videoID)
}

func voaLLEGUID(levelKey string, number int) string {
	return fmt.Sprintf("voa-lle:%s:%02d", levelKey, number)
}

func indexVOALLEByGUID(levels []voaLLELevel) map[string]voaLLELesson {
	out := make(map[string]voaLLELesson, 82)
	for _, lv := range levels {
		for _, ls := range lv.Lessons {
			out[voaLLEGUID(lv.Key, ls.Number)] = ls
		}
	}
	return out
}

func indexVOALLEThumbs(levels []voaLLELevel) map[string]string {
	out := make(map[string]string, 82)
	for _, lv := range levels {
		for _, ls := range lv.Lessons {
			out[ls.VideoID] = voaLLER2Base + voaLLEKeyBase(lv.Key, ls.Number, ls.VideoID) + ".jpg"
		}
	}
	return out
}

// VOALLEFeed lists both levels of VOA Let's Learn English (82 everyday
// dialogue video lessons) as one built-in course, in study order. Media,
// subtitles and thumbnails point at Cloudflare R2 first for direct access in
// mainland China without a proxy.
func VOALLEFeed() Feed {
	feed := Feed{
		Title:  "VOA 日常英语",
		Author: "VOA Learning English",
	}
	for _, lv := range voaLLELevels {
		for _, ls := range lv.Lessons {
			base := voaLLER2Base + voaLLEKeyBase(lv.Key, ls.Number, ls.VideoID)
			thumb := base + ".jpg"
			if feed.Cover == "" {
				feed.Cover = thumb
			}
			feed.Items = append(feed.Items, FeedItem{
				GUID:          voaLLEGUID(lv.Key, ls.Number),
				Title:         fmt.Sprintf("%s 第%d课 · %s", lv.Name, ls.Number, ls.Title),
				Description:   lv.Subtitle,
				AudioURL:      base + ".mp4",
				TranscriptURL: base + ".vtt",
				Thumb:         thumb,
			})
		}
	}
	return feed
}

// VOALLELevelNames names the two course levels, in order.
func VOALLELevelNames() []string {
	names := make([]string, len(voaLLELevels))
	for i, lv := range voaLLELevels {
		names[i] = lv.Name
	}
	return names
}

// VOALLELevelOf says which level a lesson of VOALLEFeed belongs to, as an
// index into VOALLELevelNames. It reports false for anything else.
func VOALLELevelOf(guid string) (int, bool) {
	rest, ok := strings.CutPrefix(guid, "voa-lle:")
	if !ok {
		return 0, false
	}
	key, _, _ := strings.Cut(rest, ":")
	for i, lv := range voaLLELevels {
		if lv.Key == key {
			return i, true
		}
	}
	return 0, false
}

// VOALLEWatchURL returns the upstream YouTube watch URL for a VOA Let's Learn
// English lesson GUID, used as a fallback when an R2 mirror object is missing.
func VOALLEWatchURL(guid string) (string, bool) {
	ls, ok := voaLLEByGUID[guid]
	if !ok || ls.VideoID == "" {
		return "", false
	}
	return youtubeWatch + ls.VideoID, true
}

// IsVOALLEImage reports whether rawURL is a VOA Let's Learn English thumbnail
// hosted on R2.
func IsVOALLEImage(rawURL string) bool {
	return strings.HasPrefix(rawURL, voaLLER2Base) && strings.HasSuffix(rawURL, ".jpg")
}

// VOALLEThumbCandidateURLs returns R2-first thumbnail candidates for a VOA
// Let's Learn English cover, falling back to YouTube's hqdefault thumbnail.
// Non-VOA URLs are returned unchanged.
func VOALLEThumbCandidateURLs(rawURL string) []string {
	if rest, ok := strings.CutPrefix(rawURL, voaLLER2Base); ok && strings.HasSuffix(rest, ".jpg") {
		stem := strings.TrimSuffix(rest, ".jpg")
		if _, after, ok := strings.Cut(stem, "/"); ok {
			if _, vid, ok := strings.Cut(after, "-"); ok && vid != "" {
				return []string{rawURL, voaLLEYTThumbPre + vid + voaLLEYTThumbSuf}
			}
		}
	}
	if rest, ok := strings.CutPrefix(rawURL, voaLLEYTThumbPre); ok && strings.HasSuffix(rest, voaLLEYTThumbSuf) {
		vid := strings.TrimSuffix(rest, voaLLEYTThumbSuf)
		if r2URL, ok := voaLLER2ThumbByID[vid]; ok {
			return []string{r2URL, rawURL}
		}
	}
	return []string{rawURL}
}

// VOALLEMirrorLesson describes one lesson of VOA Let's Learn English for
// mirroring video, subtitle and thumbnail objects to Cloudflare R2.
type VOALLEMirrorLesson struct {
	GUID        string `json:"guid"`
	Key         string `json:"key"`
	VideoKey    string `json:"videoKey"`
	SubtitleKey string `json:"subtitleKey"`
	ThumbKey    string `json:"thumbKey"`
	Level       string `json:"level"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	VideoID     string `json:"videoId"`
	PageURL     string `json:"pageUrl"`
	WatchURL    string `json:"watchUrl"`
	ThumbURL    string `json:"thumbUrl"`
}

// VOALLEMirrorLessons returns every lesson in order for R2 mirror tooling.
func VOALLEMirrorLessons() []VOALLEMirrorLesson {
	var out []VOALLEMirrorLesson
	for _, lv := range voaLLELevels {
		for _, ls := range lv.Lessons {
			rel := voaLLEKeyBase(lv.Key, ls.Number, ls.VideoID)
			key := "voa-lle/" + rel
			out = append(out, VOALLEMirrorLesson{
				GUID:        voaLLEGUID(lv.Key, ls.Number),
				Key:         key,
				VideoKey:    key + ".mp4",
				SubtitleKey: key + ".vtt",
				ThumbKey:    key + ".jpg",
				Level:       lv.Key,
				Number:      ls.Number,
				Title:       ls.Title,
				VideoID:     ls.VideoID,
				PageURL:     ls.PageURL,
				WatchURL:    youtubeWatch + ls.VideoID,
				ThumbURL:    voaLLEYTThumbPre + ls.VideoID + voaLLEYTThumbSuf,
			})
		}
	}
	return out
}
