package worksheet

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"earloop/internal/pdftext"
)

var (
	numbered    = regexp.MustCompile(`^(\d+)\.\s*(\S.*)$`)
	numberOnly  = regexp.MustCompile(`^\d+\.$`)
	choiceLead  = regexp.MustCompile(`^([a-d])\)\s*(\S.*)$`)
	termLine    = regexp.MustCompile(`^([A-Fa-f])\.\s*(\S.*?)\s*[–—]\s*(\S.*)$`)
	choiceKey   = regexp.MustCompile(`^(?:\d+\.\s*)?((?:\d+\s*[a-d]\s*,?\s*)+)$`)
	choicePair  = regexp.MustCompile(`(\d+)\s*([a-d])`)
	matchKey    = regexp.MustCompile(`^(?:\d+\.\s*)?([a-z]\d(?:\s*,\s*[a-z]\d)*)$`)
	matchPair   = regexp.MustCompile(`([a-z])(\d)`)
	gapKey      = regexp.MustCompile(`^[a-z]\.\s*[^,]+(?:,\s*[a-z]\.\s*[^,]+)*$`)
	gapKeyPair  = regexp.MustCompile(`([a-z])\.\s*([^,]+)`)
	gapMarker   = regexp.MustCompile(`^([a-z])\.\s*(\S.*)$`)
	blank       = `(?:\b[A-Za-z]\s*)?(?:_\s*)+`
	gapBlank    = regexp.MustCompile(blank + `(?:-\s*` + blank + `)?`)
	matchLead   = regexp.MustCompile(`^([a-z])\)\s*(\S.*)$`)
	replyLead   = regexp.MustCompile(`^(\d)\)\s*(\S.*)$`)
	spaces      = regexp.MustCompile(`\s+`)
	errNoAnswer = errors.New("worksheet: no answer key")
)

const (
	// headerFraction and footerFraction are the parts of a page, from its
	// top and its bottom edge, taken by the running head and foot.
	headerFraction = 0.17
	footerFraction = 0.095
	// defaultHeight is an A4 page, for a PDF that names no size.
	defaultHeight = 841.92
	// indent is how far a continuation line stands in from the line it
	// continues, in points, before it counts as one.
	indent = 4
)

// row is a line of a worksheet's body: where it starts and what it says.
type row struct {
	x     float64
	text  string
	cells []pdftext.Cell
}

// bodyRows are the lines of all pages without the running head and foot, in
// reading order.
func bodyRows(pages []pdftext.Page) []row {
	var rows []row
	for _, p := range pages {
		height := p.Height
		if height <= 0 {
			height = defaultHeight
		}
		for _, l := range p.Lines {
			if len(l.Cells) == 0 || l.Y > height*(1-headerFraction) || l.Y < height*footerFraction {
				continue
			}
			rows = append(rows, row{x: l.Cells[0].X, text: strings.TrimSpace(l.Text()), cells: l.Cells})
		}
	}
	return rows
}

// splitAnswers divides the rows at the "Answers" heading: the tasks before
// it, the key after it.
func splitAnswers(rows []row) (tasks, answers []row, err error) {
	for i, r := range rows {
		if strings.EqualFold(r.text, "Answers") {
			return rows[:i], rows[i+1:], nil
		}
	}
	return nil, nil, errNoAnswer
}

// clean is text with runs of white space made one space.
func clean(s string) string { return strings.TrimSpace(spaces.ReplaceAllString(s, " ")) }

// parseChoiceSheet reads the worksheets of 6 Minute English and Learning
// English from the News: the vocabulary and the quiz.
func parseChoiceSheet(pages []pdftext.Page) (terms []Term, quiz []Choice, err error) {
	rows := bodyRows(pages)
	tasks, answers, err := splitAnswers(rows)
	if err != nil {
		return nil, nil, err
	}
	key, err := parseChoiceKey(answers)
	if err != nil {
		return nil, nil, err
	}
	quiz, err = parseQuiz(tasks, key)
	if err != nil {
		return nil, nil, err
	}
	return parseTerms(answers), quiz, nil
}

// parseChoiceKey reads "1a, 2b, 3c": the right option of each question. The
// length of the key says how many questions there are.
func parseChoiceKey(answers []row) ([]int, error) {
	for _, r := range answers {
		m := choiceKey.FindStringSubmatch(r.text)
		if m == nil {
			continue
		}
		var key []int
		for i, pair := range choicePair.FindAllStringSubmatch(m[1], -1) {
			if n, _ := strconv.Atoi(pair[1]); n != i+1 {
				return nil, fmt.Errorf("worksheet: answer key skips question %d", i+1)
			}
			key = append(key, int(pair[2][0]-'a'))
		}
		return key, nil
	}
	return nil, errors.New("worksheet: no quiz answer key")
}

// block is a numbered paragraph of a worksheet with the options under it.
type block struct {
	number  int
	x       float64
	prompt  string
	options []string
}

// parseQuiz finds the questions 1…len(key) that have options among the
// numbered paragraphs. The tasks of a worksheet are numbered too, and the
// questions restart at 1 inside one of them, so the first paragraph that is
// numbered 1 and has options starts the quiz.
func parseQuiz(tasks []row, key []int) ([]Choice, error) {
	var blocks []block
	var cur *block
	flush := func() {
		if cur != nil {
			blocks = append(blocks, *cur)
			cur = nil
		}
	}
	for _, r := range tasks {
		if m := numbered.FindStringSubmatch(r.text); m != nil {
			flush()
			n, _ := strconv.Atoi(m[1])
			cur = &block{number: n, x: r.x, prompt: m[2]}
			continue
		}
		if cur == nil || r.x <= cur.x+indent {
			flush()
			continue
		}
		if m := choiceLead.FindStringSubmatch(r.text); m != nil {
			cur.options = append(cur.options, m[2])
		} else if len(cur.options) == 0 {
			cur.prompt += " " + r.text
		} else {
			cur.options[len(cur.options)-1] += " " + r.text
		}
	}
	flush()

	var quiz []Choice
	for _, b := range blocks {
		if len(quiz) == 0 && !(b.number == 1 && len(b.options) >= 2) {
			continue
		}
		if b.number != len(quiz)+1 || len(b.options) < 2 {
			continue
		}
		q := Choice{Prompt: clean(b.prompt), Answer: key[len(quiz)]}
		for _, o := range b.options {
			q.Options = append(q.Options, clean(o))
		}
		if q.Answer >= len(q.Options) {
			return nil, fmt.Errorf("worksheet: question %d has no option %c", b.number, 'a'+q.Answer)
		}
		quiz = append(quiz, q)
		if len(quiz) == len(key) {
			return quiz, nil
		}
	}
	return nil, fmt.Errorf("worksheet: found %d of the %d quiz questions", len(quiz), len(key))
}

// parseTerms reads "a. term – meaning" from the answer page. A meaning that
// runs on to the next line goes on until the next term or key.
func parseTerms(answers []row) []Term {
	var terms []Term
	open := false
	for _, r := range answers {
		if m := termLine.FindStringSubmatch(r.text); m != nil && int(strings.ToLower(m[1])[0]-'a') == len(terms) {
			terms = append(terms, Term{Phrase: clean(m[2]), Meaning: clean(m[3])})
			open = true
			continue
		}
		if numberOnly.MatchString(r.text) || choiceKey.MatchString(r.text) || !open {
			open = false
			continue
		}
		terms[len(terms)-1].Meaning = clean(terms[len(terms)-1].Meaning + " " + r.text)
	}
	return terms
}

// parseMatch reads the matching task of Real Easy English.
func parseMatch(tasks, answers []row) (*Match, error) {
	var m Match
	inTask := false
	var last *string
	for _, r := range tasks {
		switch {
		case strings.Contains(strings.ToLower(r.text), "match the questions"):
			inTask = true
			continue
		case numbered.MatchString(r.text) && inTask:
			inTask = false
		}
		if !inTask {
			continue
		}
		if q := matchLead.FindStringSubmatch(r.text); q != nil {
			m.Questions = append(m.Questions, clean(q[2]))
			last = &m.Questions[len(m.Questions)-1]
		} else if a := replyLead.FindStringSubmatch(r.text); a != nil {
			m.Replies = append(m.Replies, clean(a[2]))
			last = &m.Replies[len(m.Replies)-1]
		} else if last != nil && r.x > 90+indent {
			*last = clean(*last + " " + r.text)
		}
	}
	if len(m.Questions) < 2 || len(m.Questions) != len(m.Replies) {
		return nil, fmt.Errorf("worksheet: matching task has %d questions and %d replies", len(m.Questions), len(m.Replies))
	}
	for _, r := range answers {
		k := matchKey.FindStringSubmatch(r.text)
		if k == nil {
			continue
		}
		m.Answers = make([]int, len(m.Questions))
		seen := map[int]bool{}
		pairs := matchPair.FindAllStringSubmatch(k[1], -1)
		if len(pairs) != len(m.Questions) {
			break
		}
		for _, p := range pairs {
			q, reply := int(p[1][0]-'a'), int(p[2][0]-'1')
			if q >= len(m.Questions) || reply < 0 || reply >= len(m.Replies) || seen[reply] {
				return nil, errors.New("worksheet: matching answer key does not fit the task")
			}
			seen[reply] = true
			m.Answers[q] = reply
		}
		return &m, nil
	}
	return nil, errors.New("worksheet: no matching answer key")
}

// gapDraft is a gap while the page is being read.
type gapDraft struct {
	letter string
	x      float64
	text   string
}

// parseGaps reads the sentences of the picture task and the words the key
// gives for them, in the order of the letters. The sentences stand in columns
// on the page, so each cell belongs to the column it starts in.
func parseGaps(tasks, answers []row) ([]Gap, error) {
	var drafts []*gapDraft
	inTask := false
	for _, r := range tasks {
		if strings.Contains(strings.ToLower(r.text), "complete the gaps") {
			inTask = true
			continue
		}
		if !inTask {
			continue
		}
		if numbered.MatchString(r.text) {
			break
		}
		for _, c := range r.cells {
			if m := gapMarker.FindStringSubmatch(c.Text); m != nil {
				drafts = append(drafts, &gapDraft{letter: m[1], x: c.X, text: m[2]})
				continue
			}
			var column *gapDraft
			for _, d := range drafts {
				if d.x <= c.X+2 && (column == nil || d.x >= column.x) {
					column = d
				}
			}
			if column != nil {
				column.text += " " + c.Text
			}
		}
	}
	words := map[string]string{}
	for _, r := range answers {
		if gapKey.MatchString(r.text) {
			for _, p := range gapKeyPair.FindAllStringSubmatch(r.text, -1) {
				words[p[1]] = strings.TrimSpace(p[2])
			}
		}
	}
	sort.SliceStable(drafts, func(i, j int) bool { return drafts[i].letter < drafts[j].letter })
	var gaps []Gap
	for _, d := range drafts {
		word, loc := words[d.letter], gapBlank.FindStringIndex(d.text)
		if word == "" || loc == nil {
			return nil, fmt.Errorf("worksheet: gap %s has no blank or no answer", d.letter)
		}
		gaps = append(gaps, Gap{
			Before: clean(d.text[:loc[0]]),
			Hint:   clean(d.text[loc[0]:loc[1]]),
			After:  clean(d.text[loc[1]:]),
			Answer: word,
		})
	}
	return gaps, nil
}

// pictures are the images of the gap task in the order of the sentences they
// belong to: the rows from the top down, each from left to right. Logos and
// other small marks are left out.
func pictures(pages []pdftext.Page) [][]byte {
	var images []pdftext.Image
	for _, p := range pages {
		for _, im := range p.Images {
			if im.W >= 100 && im.H >= 60 {
				images = append(images, im)
			}
		}
	}
	sort.SliceStable(images, func(i, j int) bool { return images[i].Y+images[i].H > images[j].Y+images[j].H })
	var out [][]byte
	for start := 0; start < len(images); {
		end, top := start+1, images[start].Y+images[start].H
		for end < len(images) && top-(images[end].Y+images[end].H) < 60 {
			end++
		}
		row := images[start:end]
		sort.SliceStable(row, func(i, j int) bool { return row[i].X < row[j].X })
		for _, im := range row {
			out = append(out, im.Data)
		}
		start = end
	}
	return out
}

// parseSpeak reads the task of answering questions aloud: the example, the
// questions after it, and the words it suggests. A worksheet whose task is
// not found has none; that is not a failure.
func parseSpeak(tasks []row) *Speak {
	var speak Speak
	in := false
	for i, r := range tasks {
		switch lower := strings.ToLower(r.text); {
		case strings.Contains(lower, "answer the questions"):
			in = true
		case !in:
		case strings.HasPrefix(lower, "example") && i+2 < len(tasks):
			speak.ExampleQuestion, speak.ExampleAnswer = clean(tasks[i+1].text), clean(tasks[i+2].text)
		case matchLead.MatchString(r.text):
			speak.Questions = append(speak.Questions, clean(matchLead.FindStringSubmatch(r.text)[2]))
		case strings.Contains(lower, "useful vocabulary:"):
			_, list, _ := strings.Cut(r.text, ":")
			for _, word := range strings.Split(list, ",") {
				if word = clean(word); word != "" {
					speak.Vocabulary = append(speak.Vocabulary, word)
				}
			}
		}
	}
	if len(speak.Questions) == 0 {
		return nil
	}
	return &speak
}

// parseRealEasy reads the worksheet of Real Easy English: the matching task,
// the picture gaps and the questions to answer aloud. Gaps are dropped, all
// together, when the pictures cannot be told apart, since a gap without its
// picture cannot be solved.
func parseRealEasy(pages []pdftext.Page) (*Match, []Gap, *Speak, error) {
	tasks, answers, err := splitAnswers(bodyRows(pages))
	if err != nil {
		return nil, nil, nil, err
	}
	match, err := parseMatch(tasks, answers)
	if err != nil {
		return nil, nil, nil, err
	}
	speak := parseSpeak(tasks)
	gaps, err := parseGaps(tasks, answers)
	pics := pictures(pages)
	if err != nil || len(gaps) == 0 || len(pics) != len(gaps) {
		return match, nil, speak, nil
	}
	for i := range gaps {
		gaps[i].Picture = pics[i]
	}
	return match, gaps, speak, nil
}
