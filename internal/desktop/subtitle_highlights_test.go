package desktop

import (
	"testing"
	"time"

	"earloop/internal/assistant"
	"earloop/internal/grammar"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestSubtitleHighlights(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := studyApp(t)
		a.prefs.Lookup, a.prefs.MarkNew = true, true
		ep := &a.item().Episode
		ep.Segments[1].Text = "We can pick up new vocabulary on the go."
		ep.Segments[1].Translation = "我们可以在路上学到新词。"
		seg := a.segment()
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		english, en := tt.Find(seg.Text)
		chinese, zh := tt.Find(seg.Translation)
		if gap := chinese.Y - english.Y - english.H; !en || !zh || gap < space2-1 || gap > space2+1 {
			t.Fatalf("%v: caption gap %.1f, English %v, Chinese %v", size, gap, english, chinese)
		}
		before, ok := tt.Find("vocabulary")
		if !ok {
			t.Fatal(tt.Texts())
		}
		a.overview = overviewState{key: overviewKey(*ep), data: &assistant.Overview{
			KeyWords:     []assistant.OverviewItem{{Text: "vocabulary", Line: 2}, {Text: "can", Line: 1}},
			Collocations: []assistant.OverviewItem{{Text: "on the go", Line: 2}},
		}}
		a.analysed = map[string]string{seg.ID: "saved"}
		a.grammar.notes = map[string]*grammarNote{seg.Text: {state: noteReady, analysis: grammar.Analysis{Expressions: []grammar.Expression{{Text: "pick up"}}}}}
		marks := a.subtitleMarks(seg, study.SpokenWordSpans(seg.Text))
		if marks[1].kind != 0 || marks[2].kind != keyExpression || marks[3].kind != expressionContinuation || marks[5].kind != keyWord || marks[8].kind != expressionContinuation {
			t.Fatal(marks)
		}
		tt.Frame()
		tt.Advance(time.Second)
		saveScreenshot(t, tt, "subtitle-highlights", size)
		if after, _ := tt.Find("vocabulary"); after != before {
			t.Fatalf("word moved: %v -> %v", before, after)
		}
		for _, label := range []string{"pick", "up", "vocabulary", "on", "the", "go"} {
			box, found := tt.Find(label)
			want := expressionMark
			if label == "vocabulary" {
				want = wordMark
			}
			n, fill := 0, 0
			img := tt.Image()
			for y := int(box.Y); y < int(box.Y+box.H); y++ {
				for x := int(box.X); x < int(box.X+box.W); x++ {
					if near(img.At(x, y), want.fg, 8) {
						n++
					}
					if near(img.At(x, y), want.bg, 3) {
						fill++
					}
				}
			}
			if !found || n < 3 || fill < 3 {
				t.Fatalf("missing highlight on %s: %v", label, box)
			}
		}
		a.player.Seek(seconds(5.3))
		a.seekSettles = time.Time{}
		tt.Frame()
		tt.Advance(time.Second)
		saveScreenshot(t, tt, "subtitle-highlights-playing", size)
		if err := tt.Click("pick"); err != nil || a.lookup.target == nil || a.lookup.target.token != "pick" {
			t.Fatalf("lookup inside expression: %v", err)
		}
		tt.ClickAt(4, 700)
		tt.Frame()
		tt.SetDark(true)
		tt.Advance(time.Second)
		tt.Frame()
		saveScreenshot(t, tt, "subtitle-highlights-dark", size)
		a.prefs.ColorTheme = "rose-pine"
		tt.Frame()
		tt.Advance(time.Second)
		theme := themeSkin("rose-pine", true)
		if wordMark != theme.wordMark || expressionMark != theme.expressionMark {
			t.Fatal("subtitle highlights did not follow the theme switch")
		}
		saveScreenshot(t, tt, "subtitle-highlights-rose-pine", size)
		a.overview.key = "stale"
		if a.subtitleMarks(seg, study.SpokenWordSpans(seg.Text))[8].kind != 0 {
			t.Fatal("stale overview")
		}
	}
}

func TestExpressionLookupFromCaptionAndList(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := studyApp(t)
		ep := &a.item().Episode
		ep.Segments[1].Text = "We can pick up new vocabulary."
		ep.Segments[2].Text = "Listen on the go."
		seg := a.segment()
		a.overview = overviewState{key: overviewKey(*ep), data: &assistant.Overview{Collocations: []assistant.OverviewItem{
			{Text: "on the go", Note: "在路上，忙碌中", Line: 3},
			{Text: "pick up", Note: "捡起", Line: 2},
		}}}
		a.analysed = map[string]string{seg.ID: "saved"}
		expr := grammar.Expression{Text: "pick up", Meaning: "不经意间学会", Usage: "常用于语言或技能。", Example: "I picked up some French.", ExampleZH: "我学会了一些法语。"}
		a.grammar.notes = map[string]*grammarNote{seg.Text: {state: noteReady, analysis: grammar.Analysis{Expressions: []grammar.Expression{expr}}}}
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		for _, token := range []string{"pick", "up"} {
			if err := tt.Click(token); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			for _, label := range []string{expr.Text, expr.Meaning, expr.Usage, expr.Example, expr.ExampleZH, "查单词 " + token} {
				if !tt.HasText(label) {
					t.Fatalf("%v: %q missing after clicking %q", size, label, token)
				}
			}
			if token == "pick" {
				saveScreenshot(t, tt, "expression-caption", size)
				if err := tt.Click("查单词 pick"); err != nil || !tt.HasText("加入生词本") {
					t.Fatalf("word lookup: %v", err)
				}
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if a.lookup.target != nil {
				t.Fatal("card stayed open")
			}
		}
		tt.SetDark(true)
		tt.Frame()
		if err := tt.Click("go"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		if !tt.HasText("在路上，忙碌中") || a.segment().ID != seg.ID {
			t.Fatal("list expression did not open in place")
		}
		saveScreenshot(t, tt, "expression-list", size)
		a.overview.data = nil
		tt.Frame()
		if a.lookup.target != nil {
			t.Fatal("stale expression card")
		}
	}
}
