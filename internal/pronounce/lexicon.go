// Package pronounce scores English pronunciation at the phoneme level using
// an embedded CMUdict lexicon and an optional local ONNX Wav2Vec2 acoustic model.
package pronounce

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strings"
	"sync"
	"unicode"
)

//go:embed cmudict.txt.gz
var cmuDictGZ []byte

// Charsiu en_w2v2_fc_10ms 42-class vocabulary (charsiu/tokenizer_en_cmu).
const (
	SilID = 0
	UnkID = 40
	PadID = 41
)

var IDToPhone = [...]string{
	0:  "[SIL]",
	1:  "NG",
	2:  "F",
	3:  "M",
	4:  "AE",
	5:  "R",
	6:  "UW",
	7:  "N",
	8:  "IY",
	9:  "AW",
	10: "V",
	11: "UH",
	12: "OW",
	13: "AA",
	14: "ER",
	15: "HH",
	16: "Z",
	17: "K",
	18: "CH",
	19: "W",
	20: "EY",
	21: "ZH",
	22: "T",
	23: "EH",
	24: "Y",
	25: "AH",
	26: "B",
	27: "P",
	28: "TH",
	29: "DH",
	30: "AO",
	31: "G",
	32: "L",
	33: "JH",
	34: "OY",
	35: "SH",
	36: "D",
	37: "AY",
	38: "S",
	39: "IH",
	40: "[UNK]",
	41: "[PAD]",
}

var PhoneToID = func() map[string]int {
	m := make(map[string]int, len(IDToPhone))
	for i, p := range IDToPhone {
		m[p] = i
	}
	return m
}()

var arpaToIPA = map[string]string{
	"AA": "ɑː", "AE": "æ", "AH": "ʌ", "AO": "ɔː", "AW": "aʊ", "AY": "aɪ",
	"B": "b", "CH": "tʃ", "D": "d", "DH": "ð", "EH": "ɛ", "ER": "ɜːr",
	"EY": "eɪ", "F": "f", "G": "ɡ", "HH": "h", "IH": "ɪ", "IY": "iː",
	"JH": "dʒ", "K": "k", "L": "l", "M": "m", "N": "n", "NG": "ŋ",
	"OW": "oʊ", "OY": "ɔɪ", "P": "p", "R": "r", "S": "s", "SH": "ʃ",
	"T": "t", "TH": "θ", "UH": "ʊ", "UW": "uː", "V": "v", "W": "w",
	"Y": "j", "Z": "z", "ZH": "ʒ",
}

var (
	lexOnce sync.Once
	lexMap  map[string][]string
)

func loadLexicon() map[string][]string {
	lexOnce.Do(func() {
		zr, err := gzip.NewReader(bytes.NewReader(cmuDictGZ))
		if err != nil {
			lexMap = map[string][]string{}
			return
		}
		defer zr.Close()
		m := make(map[string][]string, 130000)
		sc := bufio.NewScanner(zr)
		sc.Buffer(make([]byte, 64<<10), 256<<10)
		for sc.Scan() {
			line := sc.Text()
			sp := strings.IndexByte(line, ' ')
			if sp <= 0 {
				continue
			}
			word := line[:sp]
			phones := strings.Fields(line[sp+1:])
			if len(phones) > 0 {
				m[word] = phones
			}
		}
		lexMap = m
	})
	return lexMap
}

func cleanToken(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.NewReplacer("’", "'", "‘", "'", "–", "-", "—", "-").Replace(s)
	return strings.TrimFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '\'' && r != '-'
	})
}

func stripStress(phone string) string {
	if len(phone) > 0 {
		last := phone[len(phone)-1]
		if last == '0' || last == '1' || last == '2' {
			return phone[:len(phone)-1]
		}
	}
	return phone
}

// lookupRaw returns stressed ARPAbet phonemes for one word, trying exact match,
// hyphenated parts, and common inflection suffixes.
func lookupRaw(word string) ([]string, bool) {
	m := loadLexicon()
	w := cleanToken(word)
	if w == "" {
		return nil, false
	}
	if phones, ok := m[w]; ok {
		return phones, true
	}
	if w == "ok" || w == "okay" {
		if phones, ok := m["okay"]; ok {
			return phones, true
		}
	}
	// Try splitting hyphenated words.
	if strings.Contains(w, "-") {
		var combined []string
		allFound := true
		for _, part := range strings.Split(w, "-") {
			if part == "" {
				continue
			}
			p, ok := lookupRaw(part)
			if !ok {
				allFound = false
				break
			}
			combined = append(combined, p...)
		}
		if allFound && len(combined) > 0 {
			return combined, true
		}
	}
	// Simple possessive / plural fallback (e.g. expert's -> expert + Z/S).
	if base, ok := strings.CutSuffix(w, "'s"); ok && base != "" {
		if p, ok := m[base]; ok {
			return appendSuffixS(p), true
		}
	}
	if base, ok := strings.CutSuffix(w, "s"); ok && len(base) >= 2 {
		if p, ok := m[base]; ok {
			return appendSuffixS(p), true
		}
	}
	if base, ok := strings.CutSuffix(w, "ed"); ok && len(base) >= 2 {
		if p, ok := m[base]; ok {
			return appendSuffixED(p), true
		}
	}
	if base, ok := strings.CutSuffix(w, "ing"); ok && len(base) >= 2 {
		if p, ok := m[base]; ok {
			out := append([]string(nil), p...)
			return append(out, "IH0", "NG"), true
		}
	}
	return nil, false
}

func appendSuffixS(base []string) []string {
	out := append([]string(nil), base...)
	if len(out) == 0 {
		return out
	}
	last := stripStress(out[len(out)-1])
	switch last {
	case "S", "Z", "SH", "ZH", "CH", "JH":
		return append(out, "IH0", "Z")
	case "P", "T", "K", "F", "TH":
		return append(out, "S")
	default:
		return append(out, "Z")
	}
}

func appendSuffixED(base []string) []string {
	out := append([]string(nil), base...)
	if len(out) == 0 {
		return out
	}
	last := stripStress(out[len(out)-1])
	switch last {
	case "T", "D":
		return append(out, "IH0", "D")
	case "P", "K", "F", "S", "SH", "CH", "TH":
		return append(out, "T")
	default:
		return append(out, "D")
	}
}

// WordPhones returns the stress-less ARPAbet phones for a written word. For
// out-of-vocabulary words it falls back to lightweight English letter rules so
// alignment never drops a spoken word.
func WordPhones(word string) []string {
	if raw, ok := lookupRaw(word); ok {
		out := make([]string, 0, len(raw))
		for _, p := range raw {
			base := stripStress(p)
			if _, valid := PhoneToID[base]; valid {
				out = append(out, base)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return fallbackG2P(cleanToken(word))
}

// WordIPA returns the exact-form IPA (without surrounding slashes) from CMUdict
// for a written English word, or "" when the word is unknown.
func WordIPA(word string) string {
	raw, ok := lookupRaw(word)
	if !ok || len(raw) == 0 {
		return ""
	}
	return phonesToIPA(raw)
}

func phonesToIPA(raw []string) string {
	vowels := 0
	for _, p := range raw {
		if isVowelPhone(p) {
			vowels++
		}
	}
	parts := make([]string, 0, len(raw))
	for i, p := range raw {
		stress := byte(0)
		base := p
		if len(p) > 0 {
			last := p[len(p)-1]
			if last == '0' || last == '1' || last == '2' {
				stress = last
				base = p[:len(p)-1]
			}
		}
		var sym string
		switch {
		case base == "AH" && stress == '0':
			sym = "ə"
		case base == "ER" && stress == '0':
			sym = "ər"
		default:
			sym = arpaToIPA[base]
		}
		if vowels > 1 && (stress == '1' || stress == '2') {
			mark := "ˈ"
			if stress == '2' {
				mark = "ˌ"
			}
			// Place the stress mark before a single preceding onset consonant
			// (e.g. OW2 K EY1 -> ˌoʊˈkeɪ instead of ˌoʊkˈeɪ).
			if i > 0 && !isVowelPhone(raw[i-1]) && len(parts) > 0 {
				parts[len(parts)-1] = mark + parts[len(parts)-1]
			} else {
				sym = mark + sym
			}
		}
		parts = append(parts, sym)
	}
	return strings.Join(parts, "")
}

func isVowelPhone(p string) bool {
	if len(p) == 0 {
		return false
	}
	last := p[len(p)-1]
	return last == '0' || last == '1' || last == '2'
}

// PhoneIPA converts one stress-less ARPAbet symbol (e.g. "TH", "IY") into a
// readable IPA token for coaching prompts and UI display.
func PhoneIPA(phone string) string {
	if ipa, ok := arpaToIPA[stripStress(phone)]; ok {
		return ipa
	}
	return phone
}

// fallbackG2P handles uncommon names/OOV words with basic English digraph rules.
func fallbackG2P(w string) []string {
	var out []string
	for i := 0; i < len(w); {
		if i+1 < len(w) {
			switch w[i : i+2] {
			case "sh":
				out = append(out, "SH")
				i += 2
				continue
			case "ch":
				out = append(out, "CH")
				i += 2
				continue
			case "th":
				out = append(out, "TH")
				i += 2
				continue
			case "ng":
				out = append(out, "NG")
				i += 2
				continue
			case "ph":
				out = append(out, "F")
				i += 2
				continue
			case "ee", "ea":
				out = append(out, "IY")
				i += 2
				continue
			case "oo":
				out = append(out, "UW")
				i += 2
				continue
			}
		}
		switch w[i] {
		case 'a':
			out = append(out, "AE")
		case 'b':
			out = append(out, "B")
		case 'c', 'k':
			out = append(out, "K")
		case 'd':
			out = append(out, "D")
		case 'e':
			if i != len(w)-1 || len(w) <= 2 {
				out = append(out, "EH")
			}
		case 'f':
			out = append(out, "F")
		case 'g':
			out = append(out, "G")
		case 'h':
			out = append(out, "HH")
		case 'i':
			out = append(out, "IH")
		case 'j':
			out = append(out, "JH")
		case 'l':
			out = append(out, "L")
		case 'm':
			out = append(out, "M")
		case 'n':
			out = append(out, "N")
		case 'o':
			out = append(out, "AA")
		case 'p':
			out = append(out, "P")
		case 'q':
			out = append(out, "K", "W")
		case 'r':
			out = append(out, "R")
		case 's':
			out = append(out, "S")
		case 't':
			out = append(out, "T")
		case 'u':
			out = append(out, "AH")
		case 'v':
			out = append(out, "V")
		case 'w':
			out = append(out, "W")
		case 'x':
			out = append(out, "K", "S")
		case 'y':
			out = append(out, "Y")
		case 'z':
			out = append(out, "Z")
		}
		i++
	}
	return out
}
