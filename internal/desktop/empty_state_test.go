package desktop

import (
	"fmt"
	"testing"
	"time"
)

func TestExpressionLinksEmptyState(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a, _, _ := overviewTestApp(t)
			a.openCollection(collectExpressions)
			state := &expressionLinks{text: "in the post", returnTo: pageCollection, loading: true}
			a.collection.links = state
			tt := newTester(a, size[0], size[1])
			tt.Frame()
			wantTexts(t, tt, "正在查找出处…")
			if tt.HasText("暂无其他出处") {
				t.Fatal("empty state shown before lookup completed")
			}
			state.loading = false
			tt.Frame()
			tt.Advance(400 * time.Millisecond)
			wantTexts(t, tt, "in the post", "暂无其他出处")
			title, titleOK := tt.Find("in the post")
			empty, emptyOK := tt.Find("暂无其他出处")
			centerX := (title.X + float32(size[0]) - space5) / 2
			if x := empty.X + empty.W/2; !titleOK || !emptyOK || x < centerX-1 || x > centerX+1 || empty.Y < float32(size[1])/3 {
				t.Fatalf("empty state not centered in remaining content: title=%+v empty=%+v want x=%v", title, empty, centerX)
			}
			saveScreenshot(t, tt, "expression-links-empty", size)
			studyClick(t, tt, "返回")
			wantTexts(t, tt, "还没有收藏的表达。")
			if tt.HasText("暂无其他出处") {
				t.Fatal("lookup empty state remained after returning")
			}
		})
	}
}
