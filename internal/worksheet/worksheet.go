// Package worksheet turns the worksheet PDF that BBC Learning English
// publishes with an episode into exercises that are answered in the app: the
// vocabulary of 6 Minute English and Learning English from the News with its
// multiple-choice quiz, and the matching and picture gaps of Real Easy
// English. The PDF is read once; what it holds is kept as a Sheet.
package worksheet

import (
	"net/url"
	"strings"
)

// Version tells the layout of a stored Sheet. A Sheet kept under an older
// version is read again from the PDF, so that a better reader reaches
// episodes that were opened before it existed.
const Version = 2

// Show is a BBC Learning English programme that has a worksheet.
type Show string

// The programmes whose worksheets are understood, named as their address
// names them.
const (
	SixMinute Show = "6-minute-english"
	News      Show = "learning-english-from-the-news"
	RealEasy  Show = "real-easy-english"
)

// ShowOf names the programme an episode page belongs to, such as
// https://www.bbc.co.uk/learningenglish/english/features/real-easy-english/261204.
// It reports false for any other address, and for programmes without a
// worksheet that can be practised.
func ShowOf(pageURL string) (Show, bool) {
	u, err := url.Parse(pageURL)
	if err != nil || strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") != "bbc.co.uk" {
		return "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 5 || parts[0] != "learningenglish" {
		return "", false
	}
	// The address of a show carries the year of its listing, such as
	// "6-minute-english_2026".
	slug, _, _ := strings.Cut(parts[len(parts)-2], "_")
	switch show := Show(slug); show {
	case SixMinute, News, RealEasy:
		return show, true
	}
	return "", false
}

// Sheet is the exercises of one episode's worksheet.
type Sheet struct {
	Version int    `json:"version"`
	Show    Show   `json:"show"`
	PageURL string `json:"pageUrl"`
	// PDFURL is where the original worksheet is downloaded; empty while the
	// episode page has not been read.
	PDFURL string `json:"pdfUrl,omitempty"`

	// Gist is the question the episode opens with (6 Minute English).
	Gist *Gist `json:"gist,omitempty"`
	// Terms are the vocabulary of the episode.
	Terms []Term `json:"terms,omitempty"`
	// Quiz is the multiple-choice questions.
	Quiz []Choice `json:"quiz,omitempty"`
	// Match pairs questions with replies (Real Easy English).
	Match *Match `json:"match,omitempty"`
	// Gaps are the sentences to complete from a picture (Real Easy English).
	Gaps []Gap `json:"gaps,omitempty"`
	// Speak is the questions to answer aloud (Real Easy English).
	Speak *Speak `json:"speak,omitempty"`
}

// Gist is the question an episode starts with. The programme gives its
// answer in the audio, so there is none to check against.
type Gist struct {
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
}

// Term is a word or phrase with what it means.
type Term struct {
	Phrase  string `json:"phrase"`
	Meaning string `json:"meaning"`
}

// ID is the phrase as a word book headword: lowercase, without what stands
// in parentheses, which the speaker fills in.
func (t Term) ID() string {
	return strings.Join(strings.Fields(strings.ToLower(parenthetical.ReplaceAllString(t.Phrase, " "))), " ")
}

// Choice is a question with options of which one is right.
type Choice struct {
	Prompt  string   `json:"prompt"`
	Options []string `json:"options"`
	// Answer is the index of the right option.
	Answer int `json:"answer"`
	// Term is the vocabulary entry the right option is, as an index into
	// Sheet.Terms plus one; 0 when it is none.
	Term int `json:"term,omitempty"`
}

// LinkedTerm is the vocabulary entry the right option is.
func (c Choice) LinkedTerm() (int, bool) { return c.Term - 1, c.Term > 0 }

// Match is questions and the replies that answer them.
type Match struct {
	Questions []string `json:"questions"`
	Replies   []string `json:"replies"`
	// Answers[i] is the index of the reply to question i.
	Answers []int `json:"answers"`
}

// Gap is a sentence with a word left out, shown with a picture of it.
type Gap struct {
	// Before and After surround the blank. Hint is the blank as the
	// worksheet draws it: the first letters and one dash per missing one.
	Before string `json:"before"`
	Hint   string `json:"hint"`
	After  string `json:"after,omitempty"`
	Answer string `json:"answer"`
	// Picture is an image file, JPEG or PNG.
	Picture []byte `json:"picture"`
}

// Speak is questions to answer in the learner's own words. The worksheet has
// no key for them: they are answered by typing or speaking, and judged by
// the model when one is set up.
type Speak struct {
	Questions []string `json:"questions"`
	// ExampleQuestion and ExampleAnswer show how to answer.
	ExampleQuestion string `json:"exampleQuestion,omitempty"`
	ExampleAnswer   string `json:"exampleAnswer,omitempty"`
	// Vocabulary are the words the worksheet suggests using.
	Vocabulary []string `json:"vocabulary,omitempty"`
}

// Accepts reports whether typed completes the gap. Case, spaces and hyphens
// do not matter, and a plural of the answer is taken too: the worksheet
// draws "reviews" as the blank and keys "review".
func (g Gap) Accepts(typed string) bool {
	got, want := letters(typed), letters(g.Answer)
	return got != "" && (got == want || got == want+"s")
}

// letters is s lowercased without anything but letters and digits.
func letters(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
