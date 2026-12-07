package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"earloop/internal/study"
	"earloop/internal/worksheet"
	"github.com/egoist/mygo/ui"
)

const bbcEpisodeURL = "https://www.bbc.co.uk/learningenglish/english/features/6-minute-english_2026/ep-261203"

// sampleSheet has one of every task, with the vocabulary of the sample
// transcript: "ghosting" is said in the sentence "g".
func sampleSheet(t *testing.T) *worksheet.Sheet {
	t.Helper()
	return &worksheet.Sheet{
		Version: worksheet.Version, Show: worksheet.SixMinute, PageURL: bbcEpisodeURL,
		PDFURL: "https://downloads.bbc.co.uk/x/worksheet.pdf",
		Gist:   &worksheet.Gist{Question: "When is the most common time to be ghosted?", Options: []string{"before the first date", "after a few dates"}},
		Terms: []worksheet.Term{
			{Phrase: "ghosting", Meaning: "ignoring someone without explaining why"},
			{Phrase: "lash out", Meaning: "react with anger"},
		},
		Quiz: []worksheet.Choice{
			{Prompt: "Has Phil ever ignored a message?", Options: []string{"yes", "no", "not given"}, Answer: 0},
			{Prompt: "Which word means ignoring someone?", Options: []string{"lashing out", "ghosting"}, Answer: 1, Term: 1},
		},
		Match: &worksheet.Match{
			Questions: []string{"What did you buy?", "What would you never buy?"},
			Replies:   []string{"I would never buy shoes.", "I bought a TV."},
			Answers:   []int{1, 0},
		},
		Speak: &worksheet.Speak{
			Questions:       []string{"What was the last thing you bought online?", "What would you never buy online?"},
			ExampleQuestion: "What did you buy?", ExampleAnswer: "I bought some trousers.",
			Vocabulary: []string{"shipping", "return"},
		},
		Gaps: []worksheet.Gap{{Before: "The price was OK because", Hint: "s_ _ _ _ _ _ _", After: "was included.", Answer: "shipping", Picture: solidPNG(t, 120)}},
	}
}

// worksheetApp is the panel app on a BBC episode whose worksheet is stored.
func worksheetApp(t *testing.T) *app {
	t.Helper()
	a := panelApp(t)
	ep := &a.items[0].Episode
	ep.SourceURL = bbcEpisodeURL
	ep.Segments = append(ep.Segments, study.Segment{ID: "g", Start: 60, End: 70, Text: "Many people have been ghosted by friends.", Translation: "很多人被朋友冷落过。"})
	encoded, err := json.Marshal(sampleSheet(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveWorksheet(ep.ID, string(encoded)); err != nil {
		t.Fatal(err)
	}
	a.worksheetGet = func(context.Context, string) ([]byte, error) { return nil, errors.New("offline") }
	a.selectEpisode(0)
	return a
}

func TestWorksheetTabIsOnlyForBBCWorksheets(t *testing.T) {
	a := panelApp(t)
	tt := ui.NewTester(a.sentencePanel, 340, 700)
	tt.Frame()
	if tt.HasText("练习") {
		t.Fatal("an episode that is not from BBC has the practice tab")
	}
	a.items[0].Episode.SourceURL = "https://www.bbc.co.uk/learningenglish/english/features/the-english-we-speak/261130"
	a.openWorksheet(&a.items[0])
	tt.Frame()
	if tt.HasText("练习") {
		t.Fatal("The English We Speak has no worksheet to practise, yet it has the tab")
	}
}

func TestWorksheetPracticeIsAnsweredAndKept(t *testing.T) {
	a := worksheetApp(t)
	// Tall enough to show every task without scrolling.
	tt := ui.NewTester(a.sentencePanel, 340, 3600)
	tt.Frame()
	if !tt.HasText("练习  0/9") {
		t.Fatalf("tab does not show the work to do: %v", tt.Texts())
	}
	if err := tt.Click("练习  0/9"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, text := range []string{"听主旨", "词汇", "小测", "配对", "补字母", "已完成 0 / 9 · 答对 0", "下载原 PDF"} {
		if !tt.HasText(text) {
			t.Errorf("practice tab has no %q", text)
		}
	}
	if tt.HasText("react with anger") {
		t.Fatal("a meaning is shown before it was asked for")
	}

	if err := tt.Click("显示释义 lash out"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("react with anger") || !tt.HasText("练习  1/9") {
		t.Fatal("asking for a meaning shows it and counts it")
	}
	if err := tt.Click("第 2 题选项 b ghosting"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("第 1 题选项 b no"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.worksheet.progress.Quiz; len(got) != 2 || got[0] != 1 || got[1] != 1 {
		t.Fatalf("quiz answers = %v", got)
	}
	// An answer is final: another click on question 1 changes nothing.
	if err := tt.Click("第 1 题选项 a yes"); err != nil {
		t.Fatal(err)
	}
	if a.worksheet.progress.Quiz[0] != 1 {
		t.Fatal("an answer was changed after it was given")
	}
	if !tt.HasText("已完成 3 / 9 · 答对 1") || !tt.HasText("听原句") {
		t.Fatalf("score or the hear-it-again button is missing: %v", tt.Texts())
	}

	// The word and the sentence it is said in go to the word book.
	if err := tt.Click("加入生词本 ghosting"); err != nil {
		t.Fatal(err)
	}
	word, ok := a.words().Words["ghosting"]
	if !ok || word.Sentence != "Many people have been ghosted by friends." || word.Context != "ignoring someone without explaining why" {
		t.Fatalf("saved word = %+v, %v", word, ok)
	}
	tt.Frame()
	if tt.HasText("加入生词本 ghosting") {
		t.Fatal("a saved term can be saved again")
	}

	// A gap is answered by typing the word.
	if err := tt.Click("第 1 张图的单词"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Shipping")
	if err := tt.Click("检查"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("正确") || a.worksheet.progress.Gaps[0] != "Shipping" {
		t.Fatalf("gap was not checked: %v", tt.Texts())
	}

	// Leaving the tab and the episode keeps the work.
	if err := tt.Click("字幕  7"); err != nil {
		t.Fatal(err)
	}
	a.selectEpisode(0)
	tt.Frame()
	if !tt.HasText("练习  4/9") {
		t.Fatalf("progress was lost on reopening: %v", tt.Texts())
	}
	if err := tt.Click("练习  4/9"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("react with anger") || a.worksheet.typed[0] != "Shipping" {
		t.Fatal("what was shown and typed is not back")
	}
}

func TestWorksheetMatchMenu(t *testing.T) {
	a := worksheetApp(t)
	a.sidebarTab = tabWorksheet
	// Tall enough to show every task without scrolling.
	tt := ui.NewTester(a.sentencePanel, 340, 3600)
	tt.Frame()
	if err := tt.Click("问题 a 的回答：选择回答"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("I bought a TV."); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got, ok := a.worksheet.progress.Match[0]; !ok || got != 1 {
		t.Fatalf("match answers = %v", a.worksheet.progress.Match)
	}
	if !tt.HasText("已完成 1 / 9 · 答对 1") {
		t.Fatalf("a right reply is not counted: %v", tt.Texts())
	}
}

func TestWorksheetRestart(t *testing.T) {
	a := worksheetApp(t)
	a.sidebarTab = tabWorksheet
	a.worksheet.progress.See(0)
	a.worksheet.progress.PickQuiz(0, 0)
	tt := ui.NewTester(a.sentencePanel, 340, 800)
	tt.Frame()
	if err := tt.Click("重做"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("已完成 0 / 9 · 答对 0") || tt.HasText("重做") {
		t.Fatalf("restart left work behind: %v", tt.Texts())
	}
	if saved, _ := a.store.WorksheetProgress(a.worksheet.episode); strings.Contains(saved, "quiz") {
		t.Fatalf("stored progress was not cleared: %s", saved)
	}
}

func TestWorksheetTabGoesWhileAnswersAreHidden(t *testing.T) {
	a := worksheetApp(t)
	a.sidebarTab = tabWorksheet
	a.item().Episode.Segments[0].Text = "Before the practice begins, we say hello to the English listeners."
	tt := ui.NewTester(a.sentencePanel, 340, 800)
	tt.Frame()
	if !tt.HasText("词汇") {
		t.Fatal("practice tab was not shown")
	}
	a.listening.Blind = blindHints
	tt.Frame()
	if tt.HasText("练习") || tt.HasText("词汇") {
		if a.concealsPracticeAnswer() {
			t.Fatalf("vocabulary stays on screen during blind listening: %v", tt.Texts())
		}
		t.Skip("the sample transcript is not recognised as English")
	}
	a.listening.Blind = blindOff
	tt.Frame()
	if !tt.HasText("练习  0/9") {
		t.Fatal("the tab does not come back")
	}
}

func TestWorksheetFetchFailures(t *testing.T) {
	a := panelApp(t)
	a.items[0].Episode.SourceURL = bbcEpisodeURL
	a.items[0].Episode.ID = "bbc-sheet"

	a.worksheetGet = func(context.Context, string) ([]byte, error) { return nil, errors.New("offline") }
	a.selectEpisode(0)
	a.sidebarTab = tabWorksheet
	tt := ui.NewTester(a.sentencePanel, 340, 700)
	tt.Frame()
	for _, text := range []string{"这一期的练习暂时无法显示。", "重试", "在 BBC 查看"} {
		if !tt.HasText(text) {
			t.Errorf("failed tab has no %q: %v", text, tt.Texts())
		}
	}

	// The page names the PDF but the file cannot be read: the original is
	// still offered, and a retry asks again.
	asked := 0
	a.worksheetGet = func(_ context.Context, url string) ([]byte, error) {
		asked++
		if strings.HasSuffix(url, ".pdf") {
			return []byte("not a pdf"), nil
		}
		return []byte(`<a href="https://downloads.bbc.co.uk/x/ep_worksheet.pdf">PDF</a>`), nil
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if asked != 2 || !tt.HasText("下载原 PDF") || tt.HasText("在 BBC 查看") {
		t.Fatalf("asked %d times; texts %v", asked, tt.Texts())
	}
	if saved, _ := a.store.Worksheet("bbc-sheet"); saved != "" {
		t.Fatal("a failed read was stored as a worksheet")
	}
}

func TestWorksheetResultForAnotherEpisodeIsDropped(t *testing.T) {
	a := panelApp(t)
	a.items[0].Episode.SourceURL = bbcEpisodeURL
	a.worksheet.episode = "somewhere-else"
	a.selectEpisode(0)
	if a.worksheet.episode != a.items[0].Episode.ID {
		t.Fatalf("worksheet belongs to %q", a.worksheet.episode)
	}
}

func TestWorksheetLayout(t *testing.T) {
	for _, size := range [][2]int{{413, 760}, {340, 600}} {
		a := worksheetApp(t)
		a.sidebarTab = tabWorksheet
		tt := ui.NewTester(a.sentencePanel, size[0], size[1])
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
		for _, text := range []string{"听主旨", "已完成 0 / 9 · 答对 0", "下载原 PDF"} {
			rect, ok := tt.Find(text)
			if !ok {
				t.Fatalf("%dx%d: %q is not on screen", size[0], size[1], text)
			}
			if rect.X < 0 || rect.X+rect.W > float32(size[0]) || rect.Y+rect.H > float32(size[1]) {
				t.Errorf("%dx%d: %q at %+v leaves the panel", size[0], size[1], text, rect)
			}
		}
		focusVideoScreenshot(t, tt, "worksheet", size)
	}
}
