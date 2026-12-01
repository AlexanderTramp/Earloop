// Package dict is the offline English–Chinese dictionary behind click-to-look-up:
// ECDICT (MIT, by Linwei) trimmed to the words learners meet, with the exam
// lists each word is on and how common it is.
//
// The data is built from ECDICT by scripts/build_dict.py (ECDICT's licence is
// in LICENSE.ecdict): entries keyed by headword, plus a table that folds
// inflections ("emerging") into their headword ("emerge").
package dict

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
)

//go:embed en.json.gz
var compressed []byte

// Exam lists, one bit each in an entry's Tags, easiest first.
const (
	tagZhongkao = 1 << iota
	tagGaokao
	tagCET4
	tagCET6
	tagKaoyan
	tagTOEFL
	tagIELTS
	tagGRE
)

// Level is how much English the learner is assumed to know: words on its
// lists and every list below it are not marked as new.
type Level string

// The supported learner vocabulary levels.
const (
	CET4   Level = "cet4"
	CET6   Level = "cet6"
	Kaoyan Level = "ky"
	IELTS  Level = "ielts"
)

// Levels lists the supported vocabulary levels and their names.
var Levels = []struct {
	ID   Level
	Name string
}{{CET4, "四级"}, {CET6, "六级"}, {Kaoyan, "考研"}, {IELTS, "雅思"}}

var known = map[Level]int{
	CET4:   tagZhongkao | tagGaokao | tagCET4,
	CET6:   tagZhongkao | tagGaokao | tagCET4 | tagCET6,
	Kaoyan: tagZhongkao | tagGaokao | tagCET4 | tagCET6 | tagKaoyan,
	IELTS:  tagZhongkao | tagGaokao | tagCET4 | tagCET6 | tagKaoyan | tagTOEFL | tagIELTS,
}

// commonRank: words at least this frequent are taken as known at each level,
// whatever lists they are on.
var commonRank = map[Level]int{CET4: 2500, CET6: 4500, Kaoyan: 5500, IELTS: 7000}

// untaggedFrom: a word on no list counts as new from this frequency rank on,
// up to untaggedTo (beyond it the ranks are noise: names, typos, jargon).
var untaggedFrom = map[Level]int{CET4: 5000, CET6: 8000, Kaoyan: 9000, IELTS: 12000}

const untaggedTo = 25000

var labels = []struct {
	bit  int
	name string
}{
	{tagZhongkao, "中考"}, {tagGaokao, "高考"}, {tagCET4, "四级"}, {tagCET6, "六级"},
	{tagKaoyan, "考研"}, {tagTOEFL, "托福"}, {tagIELTS, "雅思"}, {tagGRE, "GRE"},
}

// Entry is what the dictionary knows about one headword.
type Entry struct {
	Lemma   string
	IPA     string
	Meaning string // senses, one per line, each starting with its part of speech
	Tags    int
	Rank    int // frequency rank; 0 when unknown
}

// Label is the easiest exam list the word is on, or "" when it is on none.
func (e Entry) Label() string {
	for _, l := range labels {
		if e.Tags&l.bit != 0 {
			return l.name
		}
	}
	return ""
}

// IsNew reports whether the word is above the level, so worth marking.
func (e Entry) IsNew(level Level) bool {
	if _, ok := known[level]; !ok {
		level = CET4
	}
	if e.Rank > 0 && e.Rank <= commonRank[level] {
		return false
	}
	if e.Tags != 0 {
		return e.Tags&known[level] == 0
	}
	return e.Rank > untaggedFrom[level] && e.Rank <= untaggedTo
}

// Dict is the loaded dictionary. It is read-only, so safe to share.
type Dict struct {
	words map[string]rawWord
	forms map[string]string
}

// rawWord is [phonetic, meaning, exam-list bits, frequency rank] in the data.
type rawWord struct {
	IPA     string
	Meaning string
	Tags    int
	Rank    int
}

func (w *rawWord) UnmarshalJSON(b []byte) error {
	var parts [4]json.RawMessage
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	copy(parts[:], raw)
	_ = json.Unmarshal(parts[0], &w.IPA)
	_ = json.Unmarshal(parts[1], &w.Meaning)
	_ = json.Unmarshal(parts[2], &w.Tags)
	_ = json.Unmarshal(parts[3], &w.Rank)
	return nil
}

var (
	once   sync.Once
	shared atomic.Pointer[Dict]
)

// Load decodes the embedded dictionary once; later calls share the result.
// It takes a fraction of a second, so the app calls it in the background.
func Load() (*Dict, error) {
	var err error
	once.Do(func() {
		var d *Dict
		if d, err = decode(compressed); err != nil {
			return
		}
		shared.Store(d)
	})
	if d := shared.Load(); d != nil {
		return d, nil
	}
	return nil, err
}

// Ready is the dictionary once Load has finished, or nil before that.
func Ready() *Dict { return shared.Load() }

func decode(data []byte) (*Dict, error) {
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	body, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Words map[string]rawWord `json:"entries"`
		Forms map[string]string  `json:"inflections"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	return &Dict{words: parsed.Words, forms: parsed.Forms}, nil
}

// Lemma is the headword for a token as written: lowercase, curly quotes and
// possessives dropped, inflections folded. ok is false for an unknown word.
func (d *Dict) Lemma(token string) (lemma string, ok bool) {
	w := strings.ToLower(token)
	w = strings.NewReplacer("’", "'", "‘", "'").Replace(w)
	w = strings.Trim(w, "'")
	w = strings.TrimSuffix(w, "'s")
	if _, ok := d.words[w]; ok {
		return w, true
	}
	if f, ok := d.forms[w]; ok {
		if _, ok := d.words[f]; ok {
			return f, true
		}
	}
	return "", false
}

// Lookup finds the entry of a token as written.
func (d *Dict) Lookup(token string) (Entry, bool) {
	lemma, ok := d.Lemma(token)
	if !ok {
		return Entry{}, false
	}
	w := d.words[lemma]
	return Entry{Lemma: lemma, IPA: w.IPA, Meaning: strings.ReplaceAll(w.Meaning, `\r`, ""), Tags: w.Tags, Rank: w.Rank}, true
}

// Sense is one line of a meaning: the part of speech set apart from the text.
type Sense struct{ Pos, Text string }

var senseRE = regexp.MustCompile(`^([a-z]+\.(?:\s*&\s*[a-z]+\.)?|\[[^\]]+\])\s*(.*)$`)

// Senses splits a meaning into its lines.
func Senses(meaning string) []Sense {
	var out []Sense
	for _, line := range strings.Split(meaning, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if m := senseRE.FindStringSubmatch(line); m != nil {
			out = append(out, Sense{Pos: m[1], Text: m[2]})
		} else {
			out = append(out, Sense{Text: line})
		}
	}
	return out
}
