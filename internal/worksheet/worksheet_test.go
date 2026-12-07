package worksheet

import (
	"reflect"
	"testing"

	"earloop/internal/pdftext"
)

// at is a line of text that starts x points from the left edge.
type at struct {
	x    float64
	text string
}

// pageOf lays lines out from the top of an A4 page down, 16 points apart;
// a line may hold several cells, as the columns of a worksheet do.
func pageOf(lines ...[]at) pdftext.Page {
	p := pdftext.Page{Height: 841.92}
	y := 672.0
	for _, cells := range lines {
		l := pdftext.Line{Y: y}
		for _, c := range cells {
			l.Cells = append(l.Cells, pdftext.Cell{X: c.x, Text: c.text})
		}
		p.Lines = append(p.Lines, l)
		y -= 16
	}
	return p
}

func one(x float64, text string) []at { return []at{{x, text}} }

func TestShowOf(t *testing.T) {
	for _, tc := range []struct {
		url  string
		show Show
		ok   bool
	}{
		{"https://www.bbc.co.uk/learningenglish/english/features/real-easy-english/261204", RealEasy, true},
		{"https://www.bbc.co.uk/learningenglish/english/features/6-minute-english_2026/ep-261203", SixMinute, true},
		{"https://www.bbc.co.uk//learningenglish/english/features/learning-english-from-the-news_2026/261202", News, true},
		{"https://www.bbc.co.uk/learningenglish/english/features/6-minute-english/ep-261203", SixMinute, true},
		{"https://www.bbc.co.uk/learningenglish/english/features/learning-english-from-the-news/261202", News, true},
		{"https://www.bbc.co.uk/learningenglish/english/features/the-english-we-speak/261130", "", false},
		{"https://www.youtube.com/watch?v=abc", "", false},
	} {
		if show, ok := ShowOf(tc.url); show != tc.show || ok != tc.ok {
			t.Errorf("ShowOf(%q) = %q, %v; want %q, %v", tc.url, show, ok, tc.show, tc.ok)
		}
	}
}

func TestParsePage(t *testing.T) {
	page := `<a class="download" href="https://downloads.bbc.co.uk/x/261203_6_minute_english_worksheet.pdf">PDF</a>
<h3>This week's question</h3> <p>When is a ghost &amp; its friend seen?</p>
<p>a) before<br />b) after<br />c) during</p><p>Listen to the programme.</p>`
	info := ParsePage([]byte(page))
	if info.PDFURL != "https://downloads.bbc.co.uk/x/261203_6_minute_english_worksheet.pdf" {
		t.Errorf("PDFURL = %q", info.PDFURL)
	}
	want := &Gist{Question: "When is a ghost & its friend seen?", Options: []string{"before", "after", "during"}}
	if !reflect.DeepEqual(info.Gist, want) {
		t.Errorf("Gist = %+v, want %+v", info.Gist, want)
	}
	if info := ParsePage([]byte("<p>nothing</p>")); info.PDFURL != "" || info.Gist != nil {
		t.Errorf("a page without a worksheet gave %+v", info)
	}
}

// choicePages is a 6 Minute English worksheet in miniature: task headings
// numbered like the questions, vocabulary blanks written a) b), and the key.
func choicePages() []pdftext.Page {
	return []pdftext.Page{
		pageOf(
			one(90, "3. Now listen to the whole episode."),
			one(90, "a) Word/phrase: ________"),
			one(90, "b) Word/phrase: ________"),
			one(72, "5. Answer the quiz questions."),
			one(90, "1. Has Phil ever ignored a message?"),
			one(109, "a) yes"),
			one(109, "b) no"),
			one(90, "2. Which phrase means 'think something is"),
			one(108, "caused by'?"),
			one(109, "a) put something down to"),
			one(109, "b) sticks with"),
			one(109, "c) in their path"),
		),
		pageOf(
			one(72, "6. Write your own sentences."),
			one(72, "Answers"),
			one(72, "3."),
			one(90, "a. ghosting – ignoring someone"),
			one(90, "b. put something down to – think something is"),
			one(108, "caused by"),
			one(72, "5. 1a, 2a"),
		),
	}
}

func TestParseChoiceSheet(t *testing.T) {
	terms, quiz, err := parseChoiceSheet(choicePages())
	if err != nil {
		t.Fatal(err)
	}
	wantTerms := []Term{
		{"ghosting", "ignoring someone"},
		{"put something down to", "think something is caused by"},
	}
	if !reflect.DeepEqual(terms, wantTerms) {
		t.Errorf("terms = %+v", terms)
	}
	if len(quiz) != 2 {
		t.Fatalf("quiz has %d questions: %+v", len(quiz), quiz)
	}
	if quiz[1].Prompt != "Which phrase means 'think something is caused by'?" || len(quiz[1].Options) != 3 || quiz[1].Answer != 0 {
		t.Errorf("question 2 = %+v", quiz[1])
	}
	if quiz[0].Prompt != "Has Phil ever ignored a message?" || !reflect.DeepEqual(quiz[0].Options, []string{"yes", "no"}) {
		t.Errorf("question 1 = %+v", quiz[0])
	}
}

func TestParseChoiceSheetRejectsWhatDoesNotFit(t *testing.T) {
	pages := choicePages()
	// A key that asks for a third question, and one that names a missing option.
	pages[1].Lines[len(pages[1].Lines)-1].Cells[0].Text = "5. 1a, 2a, 3b"
	if _, _, err := parseChoiceSheet(pages); err == nil {
		t.Error("a key longer than the quiz was accepted")
	}
	pages = choicePages()
	pages[1].Lines[len(pages[1].Lines)-1].Cells[0].Text = "5. 1c, 2a"
	if _, _, err := parseChoiceSheet(pages); err == nil {
		t.Error("a key naming an option that does not exist was accepted")
	}
	if _, _, err := parseChoiceSheet(pages[:1]); err == nil {
		t.Error("a worksheet without answers was accepted")
	}
}

func TestRunningHeadAndFootAreSkipped(t *testing.T) {
	pages := choicePages()
	head := pdftext.Line{Y: 769, Cells: []pdftext.Cell{{X: 72, Text: "1. BBC LEARNING ENGLISH"}}}
	foot := pdftext.Line{Y: 55, Cells: []pdftext.Cell{{X: 72, Text: "2. © British Broadcasting Corporation"}}}
	pages[0].Lines = append([]pdftext.Line{head}, append(pages[0].Lines, foot)...)
	if _, quiz, err := parseChoiceSheet(pages); err != nil || len(quiz) != 2 {
		t.Errorf("quiz = %d, err = %v", len(quiz), err)
	}
}

func TestLinkTerms(t *testing.T) {
	terms, quiz, err := parseChoiceSheet(choicePages())
	if err != nil {
		t.Fatal(err)
	}
	s := &Sheet{Terms: terms, Quiz: quiz}
	linkTerms(s)
	if got, ok := s.Quiz[1].LinkedTerm(); !ok || got != 1 {
		t.Errorf("question 2 links term %d, %v; want 1", got, ok)
	}
	if _, ok := s.Quiz[0].LinkedTerm(); ok {
		t.Error("a yes/no question linked a term")
	}
}

// easyPages is the Real Easy English layout: matching rows, then gap
// sentences in columns with a picture each.
func easyPages(pictures int) []pdftext.Page {
	p := pageOf(
		one(90, "1. Match the questions with the replies."),
		one(72, "Questions"),
		one(90, "a) What did you buy?"),
		one(90, "b) What would you never buy?"),
		one(72, "Replies"),
		one(90, "1) I would never buy shoes."),
		one(90, "2) I bought a TV."),
		one(90, "2. Complete the gaps using the pictures."),
		[]at{{87, "a. The price was OK because"}, {326, "b. It's good to read the r_ _ _ _ _ _ before"}},
		[]at{{105, "s_ _ _ _ _ _ _ was included."}, {326, "buying online."}},
		[]at{{246, "c. Sometimes you save by"}},
		[]at{{246, "b_ _ _ - b _ _ _ _ _."}},
	)
	for i := 0; i < pictures; i++ {
		p.Images = append(p.Images, pdftext.Image{X: float64(80 + 260*(i%2)), Y: float64(400 - 150*(i/2)), W: 130, H: 100, Data: []byte{byte(i)}})
	}
	p.Images = append(p.Images, pdftext.Image{X: 446, Y: 716, W: 78, H: 78, Data: []byte("logo")})
	speaking := pageOf(
		one(90, "3. Now answer the questions. You can use the replies in question 1 to"),
		one(108, "help you."),
		one(72, "Example:"),
		one(72, "What did you buy?"),
		one(72, "I bought some trousers."),
		one(90, "a) What was the last thing you bought online?"),
		one(90, "b) What do you like to buy online?"),
		one(72, "Make notes here. Then practise saying your answers out loud."),
		one(90, "Þ Useful vocabulary: shipping, return, bulk-buying"),
	)
	answers := pageOf(
		one(72, "Answers"),
		one(72, "1."),
		one(72, "a2, b1"),
		one(72, "2."),
		one(72, "a. shipping, b. review, c. bulk-buying"),
	)
	return []pdftext.Page{p, speaking, answers}
}

func TestParseRealEasy(t *testing.T) {
	match, gaps, speak, err := parseRealEasy(easyPages(3))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(match.Answers, []int{1, 0}) || len(match.Replies) != 2 {
		t.Errorf("match = %+v", match)
	}
	if len(gaps) != 3 {
		t.Fatalf("gaps = %+v", gaps)
	}
	if g := gaps[0]; g.Before != "The price was OK because" || g.Hint != "s_ _ _ _ _ _ _" || g.After != "was included." || g.Answer != "shipping" {
		t.Errorf("gap a = %+v", g)
	}
	if g := gaps[1]; g.Before != "It's good to read the" || g.After != "before buying online." {
		t.Errorf("gap b = %+v", g)
	}
	if g := gaps[2]; g.Hint != "b_ _ _ - b _ _ _ _ _" || g.After != "." || g.Answer != "bulk-buying" {
		t.Errorf("gap c = %+v", g)
	}
	want := &Speak{
		Questions:       []string{"What was the last thing you bought online?", "What do you like to buy online?"},
		ExampleQuestion: "What did you buy?", ExampleAnswer: "I bought some trousers.",
		Vocabulary: []string{"shipping", "return", "bulk-buying"},
	}
	if !reflect.DeepEqual(speak, want) {
		t.Errorf("speak = %+v, want %+v", speak, want)
	}
	// Pictures go to the sentences in reading order: the top row left to
	// right, then the next row; the logo goes to none.
	for i, g := range gaps {
		if len(g.Picture) != 1 || g.Picture[0] != byte(i) {
			t.Errorf("gap %d has picture %v", i, g.Picture)
		}
	}
}

func TestRealEasyWithoutSpeakingTask(t *testing.T) {
	pages := easyPages(3)
	_, _, speak, err := parseRealEasy([]pdftext.Page{pages[0], pages[2]})
	if err != nil || speak != nil {
		t.Errorf("speak = %+v, err = %v", speak, err)
	}
}

func TestRealEasyDropsGapsWithoutPictures(t *testing.T) {
	match, gaps, _, err := parseRealEasy(easyPages(2))
	if err != nil || match == nil {
		t.Fatalf("match = %v, err = %v", match, err)
	}
	if gaps != nil {
		t.Errorf("gaps were kept with 2 pictures for 3 sentences: %+v", gaps)
	}
}

func TestGapAccepts(t *testing.T) {
	g := Gap{Answer: "bulk-buying"}
	for _, typed := range []string{"bulk-buying", "Bulk Buying", " bulkbuying ", "bulk-buyings"} {
		if !g.Accepts(typed) {
			t.Errorf("%q was refused", typed)
		}
	}
	for _, typed := range []string{"", "bulk", "-"} {
		if g.Accepts(typed) {
			t.Errorf("%q was accepted", typed)
		}
	}
}

func TestLocate(t *testing.T) {
	sentences := []string{
		"Hello and welcome to the programme.",
		"She was ghosted by friends who stopped replying.",
		"You can't just put the blame down to bad luck.",
		"Don't lash out at people!",
		"That has stuck with me ever since.",
	}
	for _, tc := range []struct {
		phrase string
		want   int
	}{
		{"ghosting", 1},
		{"put something down to", 2},
		{"lash out", 3},
		{"stick with (you)", -1}, // "stuck" is irregular: not found rather than wrong
		{"put yourself in (someone's) path", -1},
		{"", -1},
	} {
		if got := Locate(tc.phrase, sentences); got != tc.want {
			t.Errorf("Locate(%q) = %d, want %d", tc.phrase, got, tc.want)
		}
	}
}

func TestProgress(t *testing.T) {
	s := &Sheet{
		Terms: []Term{{"a", "x"}, {"b", "y"}},
		Quiz:  []Choice{{Options: []string{"1", "2"}, Answer: 1}, {Options: []string{"1", "2"}, Answer: 0}},
		Match: &Match{Questions: []string{"q1", "q2"}, Replies: []string{"r1", "r2"}, Answers: []int{1, 0}},
		Gaps:  []Gap{{Answer: "shipping"}},
		Speak: &Speak{Questions: []string{"q1", "q2"}},
	}
	if got := s.Total(); got != 9 {
		t.Fatalf("Total = %d, want 9", got)
	}
	var p Progress
	p.See(0)
	p.PickQuiz(0, 1)
	p.PickQuiz(0, 0) // final: the first answer stands
	p.PickQuiz(1, 1)
	p.PickReply(0, 0)
	p.PickReply(0, 1) // can be changed
	p.HandIn(0, "Shipping")
	p.Answer(0, "I bought a TV.")
	p.Answer(1, "   ") // blank is no answer
	p.Assess(0, `{"score":4}`)
	if done, right := s.Done(p), s.Right(p); done != 6 || right != 3 {
		t.Errorf("Done = %d, Right = %d; want 6, 3", done, right)
	}
	p.Answer(0, "I bought a new TV.")
	if _, ok := p.Feedback[0]; ok {
		t.Error("the assessment of an answer outlived the answer")
	}
	p.Answer(0, "")
	if _, ok := p.Say[0]; ok {
		t.Error("an emptied answer is still kept")
	}
	p.Reset()
	if s.Done(p) != 0 || s.Right(p) != 0 {
		t.Error("Reset left progress behind")
	}
}

func TestTermID(t *testing.T) {
	for phrase, want := range map[string]string{
		"stick with (you)":                 "stick with",
		"Put yourself in (someone's) path": "put yourself in path",
		"lash out":                         "lash out",
	} {
		if got := (Term{Phrase: phrase}).ID(); got != want {
			t.Errorf("ID(%q) = %q, want %q", phrase, got, want)
		}
	}
}
