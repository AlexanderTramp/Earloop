// Command r2mirror exports the pinned Cloudflare R2 mirror manifest derived
// directly from internal/tools so sync scripts and CI never drift from the app.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"earloop/internal/tools"
)

func filterEntries(entries []tools.MirrorEntry, scope, rawKeys string) ([]tools.MirrorEntry, error) {
	switch scope {
	case "all", "models", "tools":
	default:
		return nil, fmt.Errorf("invalid -scope %q (want all, models, or tools)", scope)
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

func main() {
	scope := flag.String("scope", "all", "mirror scope: all, models, or tools")
	key := flag.String("key", "", "optional R2 object key or comma-separated keys to include")
	flag.Parse()

	entries, err := filterEntries(tools.MirrorEntries(), *scope, *key)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(entries); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
