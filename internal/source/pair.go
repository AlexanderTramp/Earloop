package source

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Pair is a media file together with its subtitle file.
type Pair struct{ Media, Subtitle string }

// Pairing groups selected or dropped local files by role.
type Pairing struct {
	Pairs    []Pair
	Unpaired []string // media without a subtitle
	Orphans  []string // subtitles that match no media
	OPML     []string
	Ignored  []string
}

var mediaFileExts = map[string]bool{".mp4": true, ".m4v": true, ".mov": true, ".mp3": true, ".m4a": true, ".wav": true, ".aac": true}
var englishSuffix = regexp.MustCompile(`(?i)\.(en|eng|english|en-[a-z]+)$`)
var subtitleLang = regexp.MustCompile(`(?i)\.(en|eng|english|en-[a-z]+|zh|chi|zh-[a-z]+|cn|bilingual)$`)

// PairFiles matches subtitles to media by file name: "a.mp3" pairs with
// "a.srt" or "a.en.vtt" in the same folder. When exactly one media and one
// subtitle are given they pair regardless of name.
func PairFiles(paths []string) Pairing {
	var media, subs []string
	var result Pairing
	for _, p := range paths {
		switch ext := strings.ToLower(filepath.Ext(p)); {
		case mediaFileExts[ext]:
			media = append(media, p)
		case ext == ".srt" || ext == ".vtt":
			subs = append(subs, p)
		case ext == ".opml":
			result.OPML = append(result.OPML, p)
		default:
			result.Ignored = append(result.Ignored, p)
		}
	}
	sort.Strings(media)
	sort.Strings(subs)
	if len(media) == 1 && len(subs) == 1 {
		result.Pairs = []Pair{{media[0], subs[0]}}
		return result
	}
	used := map[string]bool{}
	for _, m := range media {
		if s := bestSubtitle(m, subs, used); s != "" {
			used[s] = true
			result.Pairs = append(result.Pairs, Pair{m, s})
		} else {
			result.Unpaired = append(result.Unpaired, m)
		}
	}
	for _, s := range subs {
		if !used[s] {
			result.Orphans = append(result.Orphans, s)
		}
	}
	return result
}

func stem(p string) string { return strings.TrimSuffix(p, filepath.Ext(p)) }

// bestSubtitle prefers "<media>.en.*" over "<media>.*" over other languages.
func bestSubtitle(media string, subs []string, used map[string]bool) string {
	base := stem(media)
	best, rank := "", 99
	for _, s := range subs {
		if used[s] {
			continue
		}
		name := stem(s)
		r := 99
		switch {
		case name == base:
			r = 1
		case subtitleLang.ReplaceAllString(name, "") == base:
			r = 2
			if englishSuffix.MatchString(name) {
				r = 0
			}
		}
		if r < rank {
			best, rank = s, r
		}
	}
	return best
}
