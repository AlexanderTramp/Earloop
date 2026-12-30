package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestVideoDictationShowsShortResultAboveActions(t *testing.T) {
	const original = "What do you remember from your childhood?"
	for _, size := range homeSizes {
		a := studyApp(t)
		// Exercise the 16:9 video stage without requiring native decoding.
		a.item().Episode.MediaPath = "fixture.mp4"
		a.item().Episode.Segments[a.index()].Text = original
		a.listening.AnswerMode = fullDictation
		a.setMode(study.Dictation)
		tt := newTester(a, size[0], size[1])
		tt.Advance(time.Second)
		first, firstOK := tt.Find("第 1 个词")
		last, lastOK := tt.Find("第 7 个词")
		if !firstOK || !lastOK || last.Y < first.Y {
			t.Fatalf("%v: seven word boxes must be laid out in order: %v, %v", size, first, last)
		}
		writeAnswer(t, tt, "What you remember from your childhood?")
		studyClick(t, tt, "检查答案")
		tt.Advance(time.Second)
		checkedFirst, firstOK := tt.Find("第 1 个词")
		checkedLast, lastOK := tt.Find("第 7 个词")
		if !firstOK || !lastOK || checkedFirst.Y != first.Y || checkedLast.Y != last.Y {
			t.Fatalf("%v: checking should keep the word layout stable: %v, %v", size, checkedFirst, checkedLast)
		}
		score, scoreOK := tt.Find("答对 6 / 7 词")
		detail, detailOK := tt.Find("文本匹配率 85%；漏写 do")
		if !scoreOK || !detailOK || score.Y+score.H <= detail.Y || detail.Y+detail.H <= score.Y {
			t.Fatalf("%v: score and detail should share one row: %v, %v", size, score, detail)
		}
		line, lineOK := tt.Find(original)
		retry, retryOK := tt.Find("重新听写")
		if !scoreOK || !lineOK || !retryOK || score.Y+score.H > line.Y || line.Y+line.H > retry.Y || retry.Y+retry.H > float32(size[1]) {
			t.Fatalf("%v: result and action should be visible in order: score %v (%v), original %v (%v), retry %v (%v)", size, score, scoreOK, line, lineOK, retry, retryOK)
		}
		saveScreenshot(t, tt, "video-dictation-result", size)
		studyClick(t, tt, "重新听写")
		if tt.HasText("答对 6 / 7 词") {
			t.Fatal("retry kept the old result")
		}
		writeAnswer(t, tt, original)
		studyClick(t, tt, "检查答案")
		wantTexts(t, tt, "独立写对")
	}
}

func TestDictationWordRowsShareLeftEdge(t *testing.T) {
	for _, size := range homeSizes {
		a := studyApp(t)
		a.item().Episode.Segments[a.index()].Text = strings.TrimSpace(strings.Repeat("elephant ", 18))
		a.listening.AnswerMode = fullDictation
		a.setMode(study.Dictation)
		tt := newTester(a, size[0], size[1])
		tt.Advance(time.Second)
		first, ok := tt.Find("第 1 个词")
		if !ok {
			t.Fatal("first word box is missing")
		}
		for i := 2; i <= 18; i++ {
			box, ok := tt.Find(fmt.Sprintf("第 %d 个词", i))
			if !ok || box.Y <= first.Y {
				continue
			}
			if box.X != first.X {
				t.Fatalf("%v: first and wrapped row start at %v and %v", size, first.X, box.X)
			}
			saveScreenshot(t, tt, "dictation-aligned-wrap", size)
			break
		}
		last, ok := tt.Find("第 18 个词")
		if !ok || last.Y <= first.Y {
			t.Fatalf("%v: long answer did not wrap", size)
		}
	}
}

func TestStudyTaskBelowMediaScrollsAndPreservesDraft(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := studyApp(t)
		a.listening.AnswerMode = fullDictation
		a.setMode(study.Dictation)
		tt := ui.NewTester(a.view, size[0], size[1])
		transport, found := tt.Find("播放位置")
		answer, ok := tt.Find("第 1 个词")
		beside := answer.X >= transport.X+transport.W
		if !found || !ok || (!beside && answer.Y <= transport.Y+transport.H) || answer.Y >= float32(size[1]) {
			t.Fatalf("answer must be visible in the workbench or below the transport: %+v, transport %+v", answer, transport)
		}
		studyClick(t, tt, "第 1 个词")
		tt.Type("We can practise")
		for _, label := range []string{"加入复习", "移出复习"} {
			grade, gradeOK := tt.Find("检查答案")
			review, reviewOK := tt.Find(label)
			if !gradeOK || !reviewOK || review.Y+review.H > float32(size[1]) || grade.Y+grade.H > float32(size[1]) {
				t.Fatalf("%s and 检查答案 must stay visible in the workbench: %+v, grade %+v", label, review, grade)
			}
			studyClick(t, tt, label)
		}
		saveScreenshot(t, tt, "study-dictation", size)
		a.setMode(study.Watch)
		a.subtitleView = subtitleBilingual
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
			a.listening.ShadowMethod = shadowRepeat
			a.setMode(study.Shadow)
			a.item().Episode.Segments[a.index()].Translation = ""
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
			if follow, ok := tt.Find("跟读本句"); !ok || follow.Y <= transport.Y+transport.H || follow.Y+follow.H > float32(size[1]) {
				t.Fatalf("shadowing must be visible below the transport: %+v", follow)
			}
			saveScreenshot(t, tt, "study-shadow", size)
			studyClick(t, tt, "跟读本句")
			if a.shadow.stage != shadowListening || !a.player.Playing() {
				t.Fatal("the normal page should play the original before recording")
			}
		}
	}
}

func TestDictationBackspaceDeletesContinuouslyAcrossSlots(t *testing.T) {
	a := studyApp(t)
	a.listening.AnswerMode = fullDictation
	a.setMode(study.Dictation)
	tt := ui.NewTester(a.view, 1280, 800)
	studyClick(t, tt, "第 1 个词")
	tt.Type("We can go")
	tt.Frame()
	if a.answer != "We can go" {
		t.Fatalf("typed answer = %q, want %q", a.answer, "We can go")
	}
	// Backspace continuously across "go" -> "can" -> "We" without stopping at slot boundaries.
	for range 12 {
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
	}
	if a.answer != "" {
		t.Fatalf("after continuous backspace, answer = %q, want empty", a.answer)
	}
}

func TestStudyWorkbenchLayoutForDictation(t *testing.T) {
	a := studyApp(t)
	tt := ui.NewTester(a.view, 1340, 900)
	tt.Frame()

	// Watching keeps the mode tabs and the listening method in view.
	for _, want := range []string{"观看聆听", "口语跟读", "听写练习", "带字幕听"} {
		if !tt.HasText(want) {
			t.Fatalf("watching page missing %q", want)
		}
	}

	// Clicking 听写练习 opens the right workbench on 练习 tab (default: 听音选词).
	studyClick(t, tt, "听写练习")
	tt.Frame()
	if a.sidebarTab != tabPractice {
		t.Fatalf("expected right workbench on 练习 tab, got tab=%d", a.sidebarTab)
	}
	if a.listening.AnswerMode != fillByChoice {
		t.Fatalf("dictation must default to 听音选词, got %d", a.listening.AnswerMode)
	}
	chooseMethod(t, a, tt, "整句听写")
	seek, ok := tt.Find("播放位置")
	if !ok {
		t.Fatal("missing seek bar")
	}
	slot, ok := tt.Find("第 1 个词")
	if !ok {
		t.Fatal("missing underline dictation slot in right workbench")
	}
	if vibrantOn {
		primary, ok := tt.Find("检查答案")
		if !ok || primary.W < 300 || primary.H < 44 || primary.Y < bottom(slot) || seek.H < 30 {
			t.Fatalf("expected large primary action below slots and a usable seek target: %v %v %v", primary, slot, seek)
		}
	}
	if slot.X <= seek.X+seek.W {
		t.Fatalf("dictation slot (%+v) must sit in the right workbench beside seek bar (%+v)", slot, seek)
	}
}
