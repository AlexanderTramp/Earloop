package desktop

import (
	"strings"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestStudyTaskBelowMediaScrollsAndPreservesDraft(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := focusTransportApp(t)
		a.exitFocus()
		a.setMode(study.Dictation)
		tt := ui.NewTester(a.view, size[0], size[1])
		transport, found := tt.Find("播放位置")
		answer, ok := tt.Find("第 1 个词")
		if !found || !ok || answer.Y <= transport.Y+transport.H || answer.Y >= float32(size[1]) {
			t.Fatalf("answer must be visible below the transport: %+v, transport %+v", answer, transport)
		}
		focusTransportClick(t, tt, "第 1 个词")
		tt.Type("We can practise")
		for _, label := range []string{"加入复习", "移出复习"} {
			grade, gradeOK := tt.Find("检查答案")
			review, reviewOK := tt.Find(label)
			if !gradeOK || !reviewOK || review.X <= grade.X+grade.W || review.Y >= grade.Y+grade.H || review.Y+review.H <= grade.Y {
				t.Fatalf("%s must share the answer action row: %+v, grade %+v", label, review, grade)
			}
			focusTransportClick(t, tt, label)
		}
		focusVideoScreenshot(t, tt, "study-dictation", size)
		a.setMode(study.Watch)
		text := strings.Repeat("这是需要滚动阅读的字幕。", 140)
		a.item().Episode.Segments[a.index()].Translation = text
		tt.Frame()
		line, ok := tt.Find(text)
		if !ok || line.Y >= float32(size[1]) {
			t.Fatalf("translation is not visible: %+v", line)
		}
		tt.Scroll(line.X+line.W/2, line.Y+10, 0, 120)
		moved, _ := tt.Find(text)
		if moved.Y >= line.Y {
			t.Fatalf("translation did not scroll: %+v -> %+v", line, moved)
		}
		a.setMode(study.Dictation)
		tt.Frame()
		if a.answer != "We can practise" {
			t.Fatalf("draft after returning to dictation = %q", a.answer)
		}
		if shadowSupported {
			a.setMode(study.Shadow)
			a.item().Episode.Segments[a.index()].Translation = ""
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
			if follow, ok := tt.Find("跟读本句"); !ok || follow.Y <= transport.Y+transport.H || follow.Y+follow.H > float32(size[1]) {
				t.Fatalf("shadowing must be visible below the transport: %+v", follow)
			}
			focusVideoScreenshot(t, tt, "study-shadow", size)
			focusTransportClick(t, tt, "跟读本句")
			if a.shadow.stage != shadowListening || !a.player.Playing() {
				t.Fatal("the normal page should play the original before recording")
			}
		}
	}
}
