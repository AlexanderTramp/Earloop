// Command r2mirror exports the pinned Cloudflare R2 mirror manifest derived
// directly from internal/tools and internal/source so sync scripts and CI never
// drift from the app.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"earloop/internal/source"
	"earloop/internal/tools"
)

type nceManifest struct {
	VisualCommit string                 `json:"visualCommit"`
	ArchiveURLs  []string               `json:"archiveURLs"`
	Audio        []source.NCEMirrorFile `json:"audio"`
	Images       []source.NCEMirrorFile `json:"images"`
}

func buildNCEManifest(rawKeys string) nceManifest {
	var keySet map[string]bool
	if strings.TrimSpace(rawKeys) != "" {
		keySet = make(map[string]bool)
		for _, part := range strings.Split(rawKeys, ",") {
			if k := strings.TrimSpace(part); k != "" {
				keySet[k] = true
			}
		}
	}
	filter := func(in []source.NCEMirrorFile) []source.NCEMirrorFile {
		if keySet == nil {
			return in
		}
		out := make([]source.NCEMirrorFile, 0)
		for _, f := range in {
			if keySet[f.Key] {
				out = append(out, f)
			}
		}
		return out
	}
	commit := source.NCEVisualCommit()
	direct := "https://github.com/xiao2shiqi/visual-nce/archive/" + commit + ".tar.gz"
	return nceManifest{
		VisualCommit: commit,
		ArchiveURLs: []string{
			direct,
			"https://gh-proxy.com/" + direct,
			"https://ghproxy.net/" + direct,
		},
		Audio:  filter(source.NCEAudioFiles()),
		Images: filter(source.NCEImageFiles()),
	}
}

func filterEntries(entries []tools.MirrorEntry, scope, rawKeys string) ([]tools.MirrorEntry, error) {
	switch scope {
	case "all", "models", "tools":
	default:
		return nil, fmt.Errorf("invalid -scope %q (want all, models, tools, or nce)", scope)
	}
	var keySet map[string]bool
	if strings.TrimSpace(rawKeys) != "" {
		keySet = make(map[string]bool)
		for _, part := range strings.Split(rawKeys, ",") {
			if k := strings.TrimSpace(part); k != "" {
				keySet[k] = true
			}
		}
	}
	out := make([]tools.MirrorEntry, 0, len(entries))
	for _, entry := range entries {
		if scope != "all" && entry.Category != scope {
			continue
		}
		if keySet != nil && !keySet[entry.Key] {
			continue
		}
		out = append(out, entry)
	}
	return out, nil
}

func buildVOALLEManifest(rawKeys string) []source.VOALLEMirrorLesson {
	lessons := source.VOALLEMirrorLessons()
	if strings.TrimSpace(rawKeys) == "" {
		return lessons
	}
	keySet := make(map[string]bool)
	for _, part := range strings.Split(rawKeys, ",") {
		if k := strings.TrimSpace(part); k != "" {
			keySet[k] = true
		}
	}
	out := make([]source.VOALLEMirrorLesson, 0)
	for _, l := range lessons {
		if keySet[l.Key] || keySet[l.GUID] || keySet[l.VideoKey] || keySet[l.SubtitleKey] || keySet[l.ThumbKey] {
			out = append(out, l)
		}
	}
	return out
}

func main() {
	scope := flag.String("scope", "all", "mirror scope: all, models, tools, nce, or voa-lle")
	key := flag.String("key", "", "optional R2 object key or comma-separated keys to include")
	flag.Parse()

	var payload any
	switch *scope {
	case "nce":
		payload = buildNCEManifest(*key)
	case "voa-lle":
		payload = buildVOALLEManifest(*key)
	default:
		entries, err := filterEntries(tools.MirrorEntries(), *scope, *key)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		payload = entries
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(payload); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
