package desktop

import (
	"fmt"
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
)

func TestExpressionLinksBrowseListenRevealAndReturn(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a, _, _ := overviewTestApp(t)
			a.items = append(a.items, library.Item{Episode: study.Episode{
				ID: "other", Title: "Interview", MediaPath: "missing-expression-test.wav", TranscriptVersion: "1",
				Segments: []study.Segment{
					{ID: "before", Text: "Before the example.", Start: 0, End: 2},
					{ID: "match", Text: "Another one came by.", Translation: "又来了一个。", Start: 2, End: 4},
				},
			}})
			if err := a.store.SetPick(library.Pick{EpisodeID: "e", Kind: "expressions", Text: "Another one", SegmentID: "b"}, true); err != nil {
				t.Fatal(err)
			}
			tt := newTester(a, size[0], size[1])
			tt.Frame()
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatalf("%s: %v (%v)", label, err, tt.Texts())
				}
				tt.Advance(400 * time.Millisecond)
				tt.Frame()
			}
			choosePanelView(t, tt, "精听")
			click("生成")
			click("固定搭配/惯用表达")
			if _, ok := tt.Find("跨素材出处 Another one"); ok {
				t.Fatal("folded expression exposed its source action")
			}
			click("固定搭配/惯用表达 Another one")
			wantTexts(t, tt, "再来一个", "跨素材出处")
			saveScreenshot(t, tt, "overview-expression-source", size)
			click("固定搭配/惯用表达 Another one")
			if _, ok := tt.Find("跨素材出处 Another one"); ok {
				t.Fatal("collapsing the expression did not hide its source action")
			}
			click("固定搭配/惯用表达 Another one")
			click("跨素材出处 Another one")
			wantTexts(t, tt, "Another one came by.")
			click("返回")
			if a.page != pageStudy || a.sidebarTab != tabOverview || a.item().Episode.ID != "e" {
				t.Fatal("backlinks must return to the same overview")
			}
			a.openCollection(collectExpressions)
			tt.Frame()
			click("跨素材出处 Another one")
			wantTexts(t, tt, "Another one came by.", "又来了一个。")
			saveScreenshot(t, tt, "expression-links", size)
			click("换一段原声")
			if tt.HasText("Another one came by.") || tt.HasText("又来了一个。") {
				t.Fatal("blind sample leaked its subtitle")
			}
			click("查看字幕")
			wantTexts(t, tt, "Another one came by.")
			click("返回出处")
			click("返回")
			wantTexts(t, tt, "跨素材出处")
			click("跨素材出处 Another one")
			click("打开素材")
			if item := a.item(); a.page != pageStudy || item.Episode.ID != "other" || item.Session.SegmentID != "match" {
				t.Fatal("opening a source must locate its subtitle")
			}
			saveScreenshot(t, tt, "expression-link-study", size)
		})
	}
}
