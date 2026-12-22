package desktop

import (
	"fmt"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestCollectionDetailActiveOnlyOnTheDetailViews(t *testing.T) {
	a, _, _ := overviewTestApp(t)
	if a.collectionDetailActive() {
		t.Fatal("study page is not a collection detail")
	}
	a.openCollection(collectGrammar)
	if a.collectionDetailActive() {
		t.Fatal("the collection list is not a detail")
	}
	entry := grammarEntry{episode: a.items[0].Episode, segment: a.items[0].Episode.Segments[1]}
	a.openGrammarDetail(entry)
	if !a.collectionDetailActive() {
		t.Fatal("a grammar analysis detail must fold the sidebar")
	}
	a.grammar.detail = nil
	state := &expressionLinks{text: "Another one", returnTo: pageCollection, loading: false, used: map[string]bool{}}
	link := study.ExpressionLink{EpisodeID: a.items[0].Episode.ID, Version: a.items[0].Episode.TranscriptVersion, Segment: a.items[0].Episode.Segments[1]}
	state.matches = []study.ExpressionLink{link}
	state.used[expressionLinkID(link)] = true
	state.blind = &link
	a.collection.links = state
	if !a.collectionDetailActive() {
		t.Fatal("an original-audio listen detail must fold the sidebar")
	}
	state.blind = nil
	if a.collectionDetailActive() {
		t.Fatal("the expression source list is not a detail")
	}
	a.collection.links = nil
	a.page = pageStudy
	if a.collectionDetailActive() {
		t.Fatal("leaving the collection must leave the detail state")
	}
}

func TestGrammarDetailTwoColumnLayoutAtBothSizes(t *testing.T) {
	sentence := "We open the doors at seven every morning."
	document := `{"translation":"我们每天早上七点开门。","annotations":[` +
		`{"text":"We","type":"subject"},` +
		`{"text":"open","type":"predicate","note":"表示每天重复的动作"},` +
		`{"text":"the doors","type":"object"},` +
		`{"text":"at seven every morning","type":"adverbial","sense":"time"}` +
		`],"expressions":[{"text":"every morning","meaning":"每天早上","usage":"说明频率"}]}`
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a, _, _ := overviewTestApp(t)
			ep := &a.items[0].Episode
			ep.Title, ep.Source = "A Morning at the Bakery", "播客 · London Stories"
			ep.Segments[1].Text = sentence
			if err := a.store.SaveGrammarNote(*ep, "b", document); err != nil {
				t.Fatal(err)
			}
			a.prefs.CompactSidebar = true
			a.openCollection(collectGrammar)
			tt := newTester(a, size[0], size[1])
			tt.Frame()
			if err := tt.Click("查看分析 b"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(time.Second)
			if !a.collectionDetailActive() {
				t.Fatal("detail not active")
			}
			for _, text := range []string{
				"返回收藏", "语法分析", "A Morning at the Bakery", "London Stories",
				sentence, "我们每天早上七点开门。", "主语", "谓语", "宾语", "只看主干", "断句", "详情",
				"every morning", "每天早上", "说明频率",
				"播放原句", "加入复习",
			} {
				if !tt.HasText(text) {
					t.Fatalf("missing %q: %v", text, tt.Texts())
				}
			}
			compact := size[0] <= 1120
			back, ok := tt.AccessByRole(ui.RoleButton, "语法列表")
			if !ok {
				t.Fatal("back button is not named for its destination")
			}
			title, ok := tt.Find("A Morning at the Bakery")
			if !ok {
				t.Fatal("card title not found")
			}
			pad := float32(28)
			if compact {
				pad = 24
			}
			line, ok := tt.Find(sentence)
			if !ok {
				t.Fatal("sentence not found")
			}
			if vibrantOn {
				summary, found := tt.Find("本句语法结构")
				if !found || summary.X < .55*float32(size[0]) || line.X >= summary.X || title.X < summary.X-2 || line.Y < bottom(back.Bounds) || !tt.HasText("1 处") {
					t.Fatalf("expected sentence on left and structure with source on right: %v %v %v", line, summary, title)
				}
			} else {
				wantBackX, wantCardX := float32(144), float32(144)
				if compact {
					wantBackX, wantCardX = 124, 124
				}
				assertNear(t, "back X", back.Bounds.X, wantBackX)
				assertNear(t, "card title X", title.X, wantCardX+pad)
				cardW, gap := float32(434), float32(68)
				if compact {
					cardW, gap = 360, 48
				}
				assertNear(t, "right column X", line.X, wantCardX+cardW+gap+space1)
			}
			// Dark appearance keeps the same content and remains readable.
			tt.SetDark(true)
			tt.Frame()
			if !tt.HasText(sentence) || !tt.HasText("返回收藏") {
				t.Fatal("dark mode lost the detail content")
			}
			tt.SetDark(false)
			tt.Frame()
			saveScreenshot(t, tt, "grammar-detail", size)
			if tt.HasText("表示每天重复的动作") {
				t.Fatal("details should start folded")
			}
			for _, name := range []string{"只看主干", "断句", "详情"} {
				studyClick(t, tt, name)
			}
			if !a.grammar.trunkOnly || !a.grammar.slashes || !a.grammar.details || !tt.HasText("表示每天重复的动作") || !tt.HasText("状语 · 时间") {
				t.Fatalf("analysis switches failed: %v", tt.Texts())
			}
			saveScreenshot(t, tt, "grammar-detail-expanded", size)
			studyClick(t, tt, "加入复习")
			key := study.ReviewKey{EpisodeID: ep.ID, Version: ep.TranscriptVersion, SegmentID: "b"}
			if !a.reviewing(key) {
				t.Fatal("saved sentence was not added to review")
			}
			studyClick(t, tt, "移出复习")
			if a.reviewing(key) {
				t.Fatal("saved sentence was not removed from review")
			}
			// Both the visible label and the kept accessible name leave the page.
			if err := tt.Click("返回收藏"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.grammar.detail != nil || a.collectionDetailActive() {
				t.Fatal("back did not return to the collection")
			}
		})
	}
}

func TestExpressionBlindDetailTwoColumnAndPrivacy(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a, _, _ := overviewTestApp(t)
			firstSentence := "Another one came by."
			a.items = append(a.items,
				library.Item{Episode: study.Episode{
					ID: "other1", Title: firstSentence, Source: "播客 · London Stories",
					MediaPath: "missing-expression-test.wav", TranscriptVersion: "1",
					Segments: []study.Segment{{ID: "m1", Text: firstSentence, Translation: "又来了一个。", Start: 1, End: 5}},
				}},
				library.Item{Episode: study.Episode{
					ID: "other2", Title: "Second Show", Source: "播客 · Show B",
					MediaPath: "missing-expression-test.wav", TranscriptVersion: "1",
					Segments: []study.Segment{{ID: "m2", Text: "Another one wins.", Translation: "另一个赢了。", Start: 10, End: 14}},
				}},
				library.Item{Episode: study.Episode{
					ID: "other3", Title: "Third Show", Source: "播客 · Show C",
					MediaPath: "missing-expression-test.wav", TranscriptVersion: "1",
					Segments: []study.Segment{{ID: "m3", Text: "Another one is enough.", Translation: "另一个就够了。", Start: 20, End: 24}},
				}},
			)
			if err := a.store.SetPick(library.Pick{EpisodeID: "e", Kind: "expressions", Text: "Another one", SegmentID: "b"}, true); err != nil {
				t.Fatal(err)
			}
			a.prefs.CompactSidebar = true
			a.openCollection(collectExpressions)
			tt := newTester(a, size[0], size[1])
			tt.Frame()
			if err := tt.Click("跨素材出处 Another one"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Frame()
			if a.collectionDetailActive() {
				t.Fatal("the source list is not a detail view")
			}
			if err := tt.Click("换一段原声"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			if !a.collectionDetailActive() {
				t.Fatal("the original-audio detail must be active")
			}
			if tt.HasText(firstSentence) || tt.HasText("又来了一个。") || tt.HasText("Another one wins.") {
				t.Fatal("the hidden state leaked a subtitle or a title that repeats it")
			}
			wantTexts(t, tt, "原声复听", "字幕已隐藏", "1 / 3", "查看字幕", "London Stories", "00:01 – 00:05")
			if tt.HasText("打开素材") || tt.HasText("换一段原声") {
				t.Fatal("the hidden state must only offer revealing the subtitle")
			}
			back, ok := tt.AccessByRole(ui.RoleButton, "返回出处")
			if !ok {
				t.Fatal("back to sources is missing")
			}
			wantBackX := float32(144)
			cardW, gap := float32(434), float32(68)
			if size[0] <= 1120 {
				wantBackX, cardW, gap = 124, 360, 48
			}
			progress, ok := tt.Find("1 / 3")
			if !ok {
				t.Fatal("progress count not found")
			}
			workspaceW := float32(1116)
			if size[0] <= 1120 {
				workspaceW = 936
			}
			if vibrantOn {
				if progress.X+progress.W <= back.Bounds.X+back.Bounds.W {
					t.Fatalf("progress should sit right of back: back=%+v progress=%+v", back.Bounds, progress)
				}
			} else {
				assertNear(t, "back X", back.Bounds.X, wantBackX)
				assertNear(t, "progress right", progress.X+progress.W, wantBackX+workspaceW)
			}
			saveScreenshot(t, tt, "original-listen-hidden", size)
			if err := tt.Click("查看字幕"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			tt.Advance(time.Second)
			wantTexts(t, tt, "原声字幕", firstSentence, "又来了一个。", "换一段原声", "打开素材")
			translation, ok := tt.Find("又来了一个。")
			if !ok {
				t.Fatal("revealed translation not found")
			}
			if vibrantOn {
				if translation.X <= back.Bounds.X+200 {
					t.Fatalf("right column not beside left card: back=%+v translation=%+v", back.Bounds, translation)
				}
			} else {
				assertNear(t, "right column X", translation.X, wantBackX+cardW+gap)
			}
			saveScreenshot(t, tt, "original-listen-revealed", size)
			if err := tt.Click("换一段原声"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(400 * time.Millisecond)
			tt.Frame()
			if tt.HasText(firstSentence) || tt.HasText("又来了一个。") || tt.HasText("Another one wins.") {
				t.Fatal("the next hidden sample leaked its subtitle")
			}
			wantTexts(t, tt, "字幕已隐藏", "2 / 3", "查看字幕", "Second Show")
			if err := tt.Click("查看字幕"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			wantTexts(t, tt, "Another one wins.", "另一个赢了。")
			line, ok := tt.Find("Another one wins.")
			if !ok {
				t.Fatal("revealed second sentence not found")
			}
			if vibrantOn {
				if line.X <= back.Bounds.X+200 {
					t.Fatalf("right column not beside left card: back=%+v line=%+v", back.Bounds, line)
				}
			} else {
				assertNear(t, "right column X", line.X, wantBackX+cardW+gap)
			}
			// Opening the material locates the sentence and leaves the detail.
			if err := tt.Click("打开素材"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if item := a.item(); a.page != pageStudy || item.Episode.ID != "other2" || item.Session.SegmentID != "m2" {
				t.Fatal("opening the source did not locate its sentence")
			}
			if a.collectionDetailActive() {
				t.Fatal("leaving for the material must end the detail view")
			}
		})
	}
}
