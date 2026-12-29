package tools

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// AssetsBaseURL is the Cloudflare R2 custom domain serving Earloop's pinned
// models, tools, dictionary pack, and release installers.
const AssetsBaseURL = "https://assets.alexgilfoyle.uk"

// MirrorEntry describes one pinned object mirrored on Cloudflare R2.
type MirrorEntry struct {
	Key         string   `json:"key"`
	Category    string   `json:"category"`
	SHA256      string   `json:"sha256"`
	Size        int64    `json:"size"`
	ContentType string   `json:"contentType"`
	Sources     []string `json:"sources"`
	Assets      []string `json:"assets,omitempty"`
}

// r2MirrorURLs returns the R2 custom-domain URL for key followed by all
// upstream/fallback URLs in order.
func r2MirrorURLs(key string, fallbacks ...string) []string {
	urls := make([]string, 0, 1+len(fallbacks))
	urls = append(urls, AssetsBaseURL+"/"+strings.TrimPrefix(key, "/"))
	urls = append(urls, fallbacks...)
	return urls
}

var mirrorPlatforms = []struct {
	goos, goarch string
	avx2, fma    bool
}{
	{"darwin", "arm64", false, false},
	{"darwin", "amd64", false, false},
	{"windows", "amd64", true, true},
	{"windows", "amd64", false, false},
}

func isR2AssetURL(raw string) bool {
	base, err := url.Parse(AssetsBaseURL)
	if err != nil {
		return strings.HasPrefix(raw, AssetsBaseURL)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, base.Host)
}

func mirrorContentType(key string) string {
	lower := strings.ToLower(key)
	switch {
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"), strings.HasSuffix(lower, ".gz"):
		return "application/gzip"
	case strings.HasSuffix(lower, ".tar.bz2"), strings.HasSuffix(lower, ".tbz2"):
		return "application/x-bzip2"
	case strings.HasSuffix(lower, ".zip"):
		return "application/zip"
	case strings.HasSuffix(lower, ".7z"):
		return "application/x-7z-compressed"
	case strings.HasSuffix(lower, ".txt"):
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

// MirrorEntries returns the deduplicated list of pinned model and tool assets
// mirrored on Cloudflare R2 across all supported platforms (macOS arm64/amd64
// and Windows amd64 standard & legacy). It excludes dynamic assets without a
// pinned SHA-256 (yt-dlp) and repo-managed static assets (dict/).
func MirrorEntries() []MirrorEntry {
	byKey := make(map[string]*MirrorEntry)
	assetSet := make(map[string]map[string]bool)
	sourceSet := make(map[string]map[string]bool)

	for _, p := range mirrorPlatforms {
		assets := defaultAssetsFor(p.goos, p.goarch, p.avx2, p.fma)
		names := make([]string, 0, len(assets))
		for name := range assets {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			a := assets[name]
			if a.SHA256 == "" {
				continue
			}
			var key string
			for _, u := range a.URLs {
				if isR2AssetURL(u) && strings.HasPrefix(u, AssetsBaseURL+"/") {
					key = strings.TrimPrefix(u, AssetsBaseURL+"/")
					break
				}
			}
			if key == "" {
				continue
			}
			category, _, ok := strings.Cut(key, "/")
			if !ok || (category != "models" && category != "tools") {
				continue
			}
			entry, exists := byKey[key]
			if !exists {
				entry = &MirrorEntry{
					Key:         key,
					Category:    category,
					SHA256:      a.SHA256,
					Size:        a.Size,
					ContentType: mirrorContentType(key),
				}
				byKey[key] = entry
				assetSet[key] = make(map[string]bool)
				sourceSet[key] = make(map[string]bool)
			} else if entry.SHA256 != a.SHA256 || entry.Size != a.Size {
				panic(fmt.Sprintf("mirror key %q conflict: got sha=%s size=%d, want sha=%s size=%d",
					key, a.SHA256, a.Size, entry.SHA256, entry.Size))
			}
			assetSet[key][name] = true
			for _, u := range a.URLs {
				if isR2AssetURL(u) || sourceSet[key][u] {
					continue
				}
				sourceSet[key][u] = true
				entry.Sources = append(entry.Sources, u)
			}
		}
	}

	out := make([]MirrorEntry, 0, len(byKey))
	for key, entry := range byKey {
		for name := range assetSet[key] {
			entry.Assets = append(entry.Assets, name)
		}
		sort.Strings(entry.Assets)
		out = append(out, *entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Key < out[j].Key
	})
	return out
}
