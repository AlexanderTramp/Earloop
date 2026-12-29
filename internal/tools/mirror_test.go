package tools

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestPinnedAssetsPreferR2AndKeepUpstreamFallbacks(t *testing.T) {
	for _, p := range mirrorPlatforms {
		assets := defaultAssetsFor(p.goos, p.goarch, p.avx2, p.fma)
		for name, a := range assets {
			if name == YtDlp {
				if a.SHA256 != "" || a.ChecksumURL == "" {
					t.Errorf("%s/%s yt-dlp should stay dynamic with ChecksumURL: %+v", p.goos, p.goarch, a)
				}
				if len(a.URLs) < 2 || !strings.HasPrefix(a.URLs[0], AssetsBaseURL+"/tools/yt-dlp/latest/") {
					t.Errorf("%s/%s yt-dlp URLs must prefer R2 and keep fallback: %v", p.goos, p.goarch, a.URLs)
				}
				if len(a.ChecksumURLs) < 2 || a.ChecksumURLs[0] != AssetsBaseURL+"/tools/yt-dlp/latest/SHA2-256SUMS" {
					t.Errorf("%s/%s yt-dlp ChecksumURLs must prefer R2 and keep fallback: %v", p.goos, p.goarch, a.ChecksumURLs)
				}
				continue
			}
			if a.SHA256 == "" {
				continue
			}
			if len(a.URLs) < 2 {
				t.Errorf("%s/%s %s must have R2 plus at least one fallback URL, got %v", p.goos, p.goarch, name, a.URLs)
				continue
			}
			if !strings.HasPrefix(a.URLs[0], AssetsBaseURL+"/") {
				t.Errorf("%s/%s %s first URL must be R2 mirror, got %q", p.goos, p.goarch, name, a.URLs[0])
			}
			if name == ExtDict {
				want := AssetsBaseURL + "/dict/ecdict-ext-v1.json.gz"
				if a.URLs[0] != want {
					t.Errorf("%s/%s ExtDict URL[0] = %q, want %q", p.goos, p.goarch, a.URLs[0], want)
				}
			}
			hasUpstream := false
			for _, u := range a.URLs[1:] {
				if !isR2AssetURL(u) && strings.HasPrefix(u, "https://") {
					hasUpstream = true
					break
				}
			}
			if !hasUpstream {
				t.Errorf("%s/%s %s lacks non-R2 upstream fallback URLs: %v", p.goos, p.goarch, name, a.URLs)
			}
		}
	}
}

func TestMirrorEntriesAreDeduplicatedAndCollisionFree(t *testing.T) {
	entries := MirrorEntries()
	if len(entries) != 26 {
		t.Fatalf("got %d mirror entries, want 26 (11 models + 15 tools)", len(entries))
	}

	seenKeys := make(map[string]string, len(entries))
	shaToKey := make(map[string]string, len(entries))
	var models, toolsCount int
	for _, e := range entries {
		switch e.Category {
		case "models":
			models++
		case "tools":
			toolsCount++
		default:
			t.Errorf("unexpected category %q for %s", e.Category, e.Key)
		}
		if !strings.HasPrefix(e.Key, e.Category+"/") {
			t.Errorf("key %q does not start with category prefix %q/", e.Key, e.Category)
		}
		if prev, dup := seenKeys[e.Key]; dup {
			t.Errorf("duplicate key %q (sha %s vs %s)", e.Key, prev, e.SHA256)
		}
		seenKeys[e.Key] = e.SHA256
		if prevKey, dup := shaToKey[e.SHA256]; dup {
			t.Errorf("duplicate sha256 %s mapped to both %q and %q", e.SHA256, prevKey, e.Key)
		}
		shaToKey[e.SHA256] = e.Key

		raw, err := hex.DecodeString(e.SHA256)
		if err != nil || len(raw) != 32 || strings.ToLower(e.SHA256) != e.SHA256 {
			t.Errorf("%s has invalid lowercase sha256 %q", e.Key, e.SHA256)
		}
		if e.Size <= 0 {
			t.Errorf("%s has invalid size %d", e.Key, e.Size)
		}
		if e.ContentType == "" {
			t.Errorf("%s has empty contentType", e.Key)
		}
		if len(e.Sources) == 0 {
			t.Errorf("%s has no upstream sources", e.Key)
		}
		for _, src := range e.Sources {
			if isR2AssetURL(src) {
				t.Errorf("%s source list must exclude R2 URL: %s", e.Key, src)
			}
			if !strings.HasPrefix(src, "https://") {
				t.Errorf("%s source must be HTTPS: %s", e.Key, src)
			}
		}
	}
	if models != 11 || toolsCount != 15 {
		t.Errorf("counts = %d models, %d tools; want 11 models, 15 tools", models, toolsCount)
	}
	for _, excluded := range []string{"dict/ecdict-ext-v1.json.gz"} {
		if _, ok := seenKeys[excluded]; ok {
			t.Errorf("%s should not be in MirrorEntries()", excluded)
		}
	}
}
