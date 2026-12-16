package desktop

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"sync/atomic"
	"unicode"

	"earloop/internal/assistant"
	"earloop/internal/study"
	"earloop/internal/translate"
)

// translateContextEnv explicitly enables the experimental online translation
// candidate that sends immediate neighboring subtitle lines and explicit
// episode terms. It is off unless set to "1"; offline translation never uses
// it.
const translateContextEnv = "EARLOOP_TRANSLATE_CONTEXT"

// translationContextEnabled reports whether the online context candidate is
// enabled for this process.
func translationContextEnabled() bool {
	return strings.TrimSpace(os.Getenv(translateContextEnv)) == "1"
}

// translationInput is one target line with its model input, the episode terms
// that actually occur in this target, and the identity of that exact input for
// caching and batch deduplication.
type translationInput struct {
	position int
	line     translationLine
	item     translate.Item
	terms    []string
	key      string
}

// translationSnapshot is an immutable copy of what a background translation
// reads from an episode. The UI may change segments or pending coverage while
// the worker runs; it only ever sees this copy.
type translationSnapshot struct {
	id, version string
	segments    []study.Segment
	gaps        []study.Span
}

func snapshotEpisode(ep study.Episode) translationSnapshot {
	snap := translationSnapshot{id: ep.ID, version: ep.TranscriptVersion, segments: make([]study.Segment, len(ep.Segments))}
	for i, s := range ep.Segments {
		snap.segments[i] = study.Segment{ID: s.ID, Start: s.Start, End: s.End, Text: s.Text, Translation: s.Translation}
	}
	if ep.Pending != nil {
		snap.gaps = append([]study.Span(nil), ep.Pending.Missing()...)
	}
	return snap
}

func (s translationSnapshot) neighbors(index int) (before, after []string) {
	if index < 0 || index >= len(s.segments) {
		return nil, nil
	}
	seg := s.segments[index]
	if index > 0 {
		prev := s.segments[index-1]
		if strings.TrimSpace(prev.Text) != "" && !translationGapBetween(s.gaps, prev.End, seg.Start) {
			before = []string{prev.Text}
		}
	}
	if index+1 < len(s.segments) {
		next := s.segments[index+1]
		if strings.TrimSpace(next.Text) != "" && !translationGapBetween(s.gaps, seg.End, next.Start) {
			after = []string{next.Text}
		}
	}
	return before, after
}

// translationUsage totals the tokens reported during one background request,
// including failed attempts, without keeping any request text.
type translationUsage struct {
	prompt, completion atomic.Int64
}

func (u *translationUsage) add(prompt, completion int) {
	if prompt > 0 {
		u.prompt.Add(int64(prompt))
	}
	if completion > 0 {
		u.completion.Add(int64(completion))
	}
}

func (u *translationUsage) take() (prompt, completion int) {
	return int(u.prompt.Swap(0)), int(u.completion.Swap(0))
}

// translationInputFor builds the translation input for one line from the
// current episode. Background workers use translationInputForSnapshot.
func translationInputFor(ep study.Episode, line translationLine, model string, contextEnabled bool, terms []string) translationInput {
	return translationInputForSnapshot(snapshotEpisode(ep), line, model, contextEnabled, terms)
}

func translationInputForSnapshot(ep translationSnapshot, line translationLine, model string, contextEnabled bool, terms []string) translationInput {
	in := translationInput{line: line, item: translate.Item{Text: line.text}}
	if contextEnabled {
		in.item.Before, in.item.After = ep.neighbors(line.index)
		in.terms = termsForTarget(terms, line.text)
	}
	in.key = translationCacheKey(ep.id, ep.version, line.text, model, in.item.Before, in.item.After, in.terms, contextEnabled)
	return in
}

// termsForTarget keeps the episode terms that actually occur in the target.
// Terms without an explicit English=Chinese pair are opaque tags and stay as
// supplied.
func termsForTarget(terms []string, text string) []string {
	if len(terms) == 0 {
		return nil
	}
	for _, term := range terms {
		if !strings.Contains(term, "=") {
			return append([]string(nil), terms...)
		}
	}
	return relevantTerms(terms, text)
}

// uniqueInputTerms is the union of the relevant terms of a batch's unique
// target items, in a stable order.
func uniqueInputTerms(inputs []translationInput) []string {
	seen := map[string]bool{}
	var out []string
	for _, in := range inputs {
		for _, term := range in.terms {
			if !seen[term] {
				seen[term] = true
				out = append(out, term)
			}
		}
	}
	return out
}

// translationCacheKey names exactly one translation input: episode,
// transcript version, target text, actual neighboring lines, relevant episode
// terms, language, model identity and prompt version. The same English line in
// two episodes, or with another context, is not the same cache entry.
func translationCacheKey(episodeID, version, text, model string, before, after, terms []string, withContext bool) string {
	prompt := assistant.PromptVersion
	if withContext {
		prompt = assistant.TranslationContextPromptVersion
	}
	key := struct {
		Episode  string   `json:"episode"`
		Version  string   `json:"version"`
		Text     string   `json:"text"`
		Before   []string `json:"before,omitempty"`
		After    []string `json:"after,omitempty"`
		Terms    []string `json:"terms,omitempty"`
		Language string   `json:"language"`
		Model    string   `json:"model"`
		Prompt   string   `json:"prompt"`
	}{episodeID, version, text, before, after, terms, "zh-CN", model, prompt}
	b, _ := json.Marshal(key)
	return study.Digest(b)
}

// translationNeighbors returns the immediate previous and next English lines
// in original time order, unless a missing stretch of the transcript lies
// between them and the target. It never jumps across a recognition gap.
func translationNeighbors(ep study.Episode, index int) (before, after []string) {
	return snapshotEpisode(ep).neighbors(index)
}

func translationGapBetween(gaps []study.Span, end, start float64) bool {
	for _, g := range gaps {
		if g.From < start && g.To > end {
			return true
		}
	}
	return false
}

var (
	// A bilingual annotation is accepted only when the whole field is the
	// term, such as "爱丽丝（Alice）" or "Alice (爱丽丝)".
	zhEnTermAnnotation = regexp.MustCompile(`^\s*([\p{Han}·]{1,20})\s*[（(]\s*([A-Za-z][A-Za-z0-9 .&'’-]{1,47})\s*[）)]\s*[。.!！]?\s*$`)
	enZhTermAnnotation = regexp.MustCompile(`^\s*([A-Za-z][A-Za-z0-9 .&'’-]{1,47})\s*[（(]\s*([\p{Han}·]{1,20})\s*[）)]\s*[。.!！]?\s*$`)
	englishTermShape   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9'’&-]*(?: [A-Za-z0-9'’&-]+)*$`)
	chineseTermShape   = regexp.MustCompile(`^[\p{Han}·]{1,20}$`)
)

// episodeTerms returns a short list of explicit English=Chinese term pairs
// from evidence already inside this episode: standalone bilingual proper-name
// subtitles, whole-field bilingual annotations, and the fixed table of
// unambiguous terms that occur in its lines. It never guesses from capitalized
// words in a sentence, never calls a model and never reads another episode.
func episodeTerms(ep study.Episode) []string {
	seen := map[string]bool{}
	var terms []string
	add := func(english, chinese string) {
		english, ok := cleanEnglishTerm(english)
		if !ok {
			return
		}
		chinese, ok = cleanChineseTerm(chinese)
		if !ok {
			return
		}
		key := strings.ToLower(english)
		if seen[key] || len(terms) >= 24 {
			return
		}
		seen[key] = true
		terms = append(terms, english+"="+chinese)
	}
	addAnnotations := func(text string) {
		for _, m := range zhEnTermAnnotation.FindAllStringSubmatch(text, -1) {
			add(m[2], m[1])
		}
		for _, m := range enZhTermAnnotation.FindAllStringSubmatch(text, -1) {
			add(m[1], m[2])
		}
	}
	for _, seg := range ep.Segments {
		addAnnotations(seg.Text)
		addAnnotations(seg.Translation)
		addStandaloneName(add, seg.Text, seg.Translation)
	}
	for _, term := range fixedTerms {
		if !seen[strings.ToLower(term.english)] && episodeMentions(ep, term.english) {
			add(term.english, term.chinese)
		}
	}
	return terms
}

// addStandaloneName accepts a subtitle whose English line is just a proper
// name and whose translation is just its short Chinese name.
func addStandaloneName(add func(string, string), text, translation string) {
	text = strings.TrimRight(strings.TrimSpace(text), ".!?")
	translation = strings.TrimRight(strings.TrimSpace(translation), ".!?。！？")
	if text == "" || translation == "" || strings.ContainsAny(text, ".,;:!?\n\r") || strings.ContainsAny(translation, "。，；：！？\n\r") {
		return
	}
	add(text, translation)
}

// cleanEnglishTerm keeps short name-shaped English terms: at most five words
// and 48 bytes, with title-case, acronym or internal-capital words and only
// lowercase connectors inside a multiword name.
func cleanEnglishTerm(term string) (string, bool) {
	term = strings.Join(strings.Fields(term), " ")
	fields := strings.Fields(term)
	if len(term) < 2 || len(term) > 48 || len(fields) == 0 || len(fields) > 5 || !englishTermShape.MatchString(term) {
		return "", false
	}
	letters := 0
	allUpper := len(fields) > 1
	for i, word := range fields {
		if i > 0 && i < len(fields)-1 && isConnectorWord(word) {
			continue
		}
		if !isProperTermWord(word) {
			return "", false
		}
		letters += asciiLetters(word)
		if !isAllUpperLetters(word) {
			allUpper = false
		}
	}
	if letters < 2 || allUpper || isAmbiguousSingleWord(term) {
		return "", false
	}
	return term, true
}

func isConnectorWord(word string) bool {
	switch word {
	case "of", "the", "and", "for", "de", "la", "van", "von", "der", "y", "&":
		return word == strings.ToLower(word)
	}
	return false
}

func isProperTermWord(word string) bool {
	if len(word) < 2 || !isASCIILetter(word[0]) || !isASCIILetter(word[len(word)-1]) && !(word[len(word)-1] >= '0' && word[len(word)-1] <= '9') {
		return false
	}
	letters, upper, lower, innerUpper := 0, 0, 0, 0
	for i := 0; i < len(word); i++ {
		c := word[i]
		switch {
		case isASCIILetter(c):
			letters++
			if c >= 'A' && c <= 'Z' {
				upper++
				if i > 0 {
					innerUpper++
				}
			} else {
				lower++
			}
		case c >= '0' && c <= '9', c == '-', c == '\'', c == '&':
		default:
			return false
		}
	}
	if letters < 2 {
		return false
	}
	if lower == 0 && upper >= 2 {
		return true
	}
	if upper > 0 && innerUpper > 0 {
		return true
	}
	return word[0] >= 'A' && word[0] <= 'Z' && lower > 0
}

func isAllUpperLetters(word string) bool {
	letters := 0
	for i := 0; i < len(word); i++ {
		if isASCIILetter(word[i]) {
			letters++
			if word[i] < 'A' || word[i] > 'Z' {
				return false
			}
		}
	}
	return letters >= 2
}

func asciiLetters(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if isASCIILetter(s[i]) {
			n++
		}
	}
	return n
}

func isASCIILetter(b byte) bool {
	return b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z'
}

// cleanChineseTerm keeps a short Chinese name: Han characters and middle dots
// only, with no sentence punctuation or explanatory text.
func cleanChineseTerm(term string) (string, bool) {
	term = strings.TrimSpace(term)
	if !chineseTermShape.MatchString(term) || !strings.ContainsFunc(term, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		return "", false
	}
	return term, true
}

// ambiguousSingleWords are common words and discourse words that can appear as
// a subtitle alone or as a capitalized name but do not establish one fixed
// translation for the whole episode.
var ambiguousSingleWords = map[string]bool{
	"bank": true, "apple": true, "amazon": true, "china": true, "turkey": true,
	"jordan": true, "java": true, "python": true, "orange": true, "rose": true,
	"grace": true, "hope": true, "may": true, "march": true, "april": true,
	"august": true, "june": true, "bill": true, "mark": true, "will": true,
	"can": true, "sue": true, "frank": true, "bob": true, "hello": true,
	"hi": true, "yes": true, "no": true, "okay": true, "ok": true,
	"sorry": true, "thanks": true, "thank": true, "please": true, "welcome": true,
	"goodbye": true, "bye": true, "well": true, "now": true, "today": true,
	"tomorrow": true, "yesterday": true, "here": true, "there": true,
}

func isAmbiguousSingleWord(term string) bool {
	if strings.ContainsAny(term, " \t\n\r") {
		return false
	}
	return ambiguousSingleWords[strings.ToLower(term)]
}

type fixedTerm struct{ english, chinese string }

// fixedTerms are unambiguous names and terms already known in both languages.
var fixedTerms = []fixedTerm{
	{"New Concept English", "新概念英语"},
	{"CEFR", "欧洲语言共同参考框架"},
	{"IELTS", "雅思"},
	{"TOEFL", "托福"},
	{"TOEIC", "托业"},
	{"International Phonetic Alphabet", "国际音标"},
	{"GDP", "国内生产总值"},
	{"BBC", "英国广播公司"},
	{"VOA", "美国之音"},
	{"NASA", "美国国家航空航天局"},
	{"MIT", "麻省理工学院"},
	{"FBI", "联邦调查局"},
	{"CIA", "中央情报局"},
	{"UN", "联合国"},
	{"EU", "欧盟"},
	{"UK", "英国"},
	{"US", "美国"},
	{"AI", "人工智能"},
}

func episodeMentions(ep study.Episode, english string) bool {
	for _, seg := range ep.Segments {
		if containsBoundedTerm(seg.Text, english) {
			return true
		}
	}
	return false
}

// relevantTerms keeps only term pairs whose English side occurs with word
// boundaries in the target texts, in input order and without duplicates.
// Matching is case-sensitive so US does not match us.
func relevantTerms(terms []string, texts ...string) []string {
	if len(terms) == 0 || len(texts) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, term := range terms {
		term = strings.TrimSpace(term)
		if term == "" || seen[term] {
			continue
		}
		english := term
		if i := strings.Index(term, "="); i >= 0 {
			english = strings.TrimSpace(term[:i])
		}
		if english == "" {
			continue
		}
		for _, text := range texts {
			if containsBoundedTerm(text, english) {
				seen[term] = true
				out = append(out, term)
				break
			}
		}
	}
	return out
}

func containsBoundedTerm(text, term string) bool {
	if text == "" || term == "" || len(term) > len(text) {
		return false
	}
	for from := 0; from+len(term) <= len(text); {
		i := strings.Index(text[from:], term)
		if i < 0 {
			return false
		}
		start := from + i
		end := start + len(term)
		if (start == 0 || !isTermWordByte(text[start-1])) && (end == len(text) || !isTermWordByte(text[end])) {
			return true
		}
		from = start + 1
	}
	return false
}

func isTermWordByte(b byte) bool {
	return b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_'
}
