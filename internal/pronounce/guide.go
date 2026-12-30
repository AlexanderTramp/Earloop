package pronounce

import "strings"

// SpokenToken annotates one written word for shadowing delivery: whether it
// normally carries sentence stress, reduces as a weak function word, links
// smoothly into the next word, or ends a breath phrase.
type SpokenToken struct {
	Text       string
	Stressed   bool
	Weak       bool
	LinkNext   string // "", "cv", or "same"
	PauseAfter bool
}

// Standard English weak/function words that typically reduce in connected
// speech unless contrasted. Negatives (not, don't, isn't, can't, never) are
// intentionally excluded so they remain stressed.
var weakFunctionWords = map[string]bool{
	// Articles & determiners
	"a": true, "an": true, "the": true, "some": true, "any": true,
	"my": true, "your": true, "his": true, "her": true, "its": true, "our": true, "their": true,
	// Pronouns
	"i": true, "you": true, "he": true, "she": true, "it": true, "we": true, "they": true,
	"me": true, "him": true, "us": true, "them": true,
	// Prepositions
	"in": true, "on": true, "at": true, "to": true, "for": true, "of": true,
	"with": true, "from": true, "by": true, "as": true, "than": true, "into": true,
	// Conjunctions & relativizers
	"and": true, "but": true, "or": true, "so": true, "if": true, "that": true,
	"which": true, "who": true, "when": true, "while": true,
	// Affirmative auxiliaries & copulas
	"am": true, "is": true, "are": true, "was": true, "were": true,
	"be": true, "been": true, "being": true,
	"have": true, "has": true, "had": true,
	"do": true, "does": true, "did": true,
	"will": true, "would": true, "can": true, "could": true,
	"shall": true, "should": true, "may": true, "might": true, "must": true,
	"there": true,
}

// BuildSpokenGuide turns an English sentence into shadowing-ready tokens with
// sentence stress, weak forms, connected-speech linking (CMUdict C+V / geminate
// rules) and clause-boundary breath pauses.
func BuildSpokenGuide(text string) []SpokenToken {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return nil
	}
	out := make([]SpokenToken, len(fields))
	for i, raw := range fields {
		w := cleanToken(raw)
		tok := SpokenToken{Text: raw}
		switch {
		case w == "":
			// Pure punctuation token.
		case weakFunctionWords[w]:
			tok.Weak = true
		default:
			tok.Stressed = true
		}
		if i+1 < len(fields) {
			if endsClause(raw) {
				tok.PauseAfter = true
			} else {
				tok.LinkNext = linkingRule(raw, fields[i+1])
			}
		}
		out[i] = tok
	}
	return out
}

func endsClause(word string) bool {
	t := strings.TrimSpace(word)
	if t == "" {
		return false
	}
	last := t[len(t)-1]
	return last == ',' || last == ';' || last == ':' || last == '.' || last == '?' || last == '!'
}
