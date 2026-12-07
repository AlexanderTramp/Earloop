package worksheet

import (
	"regexp"
	"strings"
)

// maxSkipped is how many words may stand between two words of a phrase for a
// sentence to still contain it: "put something down to" is found in "put
// the blame down to".
const maxSkipped = 3

var (
	parenthetical = regexp.MustCompile(`\([^)]*\)`)
	wordPattern   = regexp.MustCompile(`[\pL\pN']+`)
	// placeholders stand for whatever the speaker puts there, and are not
	// looked for.
	placeholders = map[string]bool{
		"something": true, "someone": true, "somebody": true, "someone's": true,
		"yourself": true, "oneself": true, "you": true, "your": true,
	}
)

// tokens are the words of a phrase that a sentence has to contain: the
// placeholders and anything in parentheses are left out.
func tokens(phrase string) []string {
	var out []string
	for _, w := range wordPattern.FindAllString(strings.ToLower(parenthetical.ReplaceAllString(phrase, " ")), -1) {
		if !placeholders[w] {
			out = append(out, strings.Trim(w, "'"))
		}
	}
	return out
}

// sameStems reports whether two word lists are the same words, whatever
// their endings.
func sameStems(a, b []string) bool {
	if len(a) != len(b) || len(a) == 0 {
		return false
	}
	for i := range a {
		if stem(a[i]) != stem(b[i]) {
			return false
		}
	}
	return true
}

// stem cuts the common endings off a word, so that "lashing", "lashed" and
// "lashes" meet "lash". It is no linguist; a phrase that it misses is simply
// not found.
func stem(w string) string {
	w = strings.TrimSuffix(w, "'s")
	for _, suffix := range []string{"ing", "ed", "es", "s"} {
		if rest := strings.TrimSuffix(w, suffix); len(rest) >= 3 && rest != w {
			w = rest
			break
		}
	}
	// "ghosting" → "ghost", "putting" → "putt" → "put".
	if n := len(w); n >= 4 && w[n-1] == w[n-2] && !strings.ContainsRune("aeiouls", rune(w[n-1])) {
		w = w[:n-1]
	}
	return strings.TrimSuffix(w, "e")
}

// Locate finds the first sentence that contains the phrase, with its words in
// order, or -1. A sentence that has them close together beats one that has
// them far apart.
func Locate(phrase string, sentences []string) int {
	want := tokens(phrase)
	if len(want) == 0 {
		return -1
	}
	best, bestSkipped := -1, maxSkipped*len(want)+1
	for i, s := range sentences {
		if skipped, ok := span(want, tokens(s)); ok && skipped < bestSkipped {
			best, bestSkipped = i, skipped
		}
	}
	return best
}

// span reports whether the words of want occur in order in have, and how many
// words of have lie between them at the least.
func span(want, have []string) (int, bool) {
	best, found := 0, false
	for start := range have {
		skipped, at, ok := 0, start, true
		if stem(have[start]) != stem(want[0]) {
			continue
		}
		for _, w := range want[1:] {
			next := -1
			for j := at + 1; j < len(have) && j-at-1 <= maxSkipped; j++ {
				if stem(have[j]) == stem(w) {
					next = j
					break
				}
			}
			if next < 0 {
				ok = false
				break
			}
			skipped += next - at - 1
			at = next
		}
		if ok && (!found || skipped < best) {
			best, found = skipped, true
		}
	}
	return best, found
}
