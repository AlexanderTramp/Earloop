package desktop

import (
	"context"
	"reflect"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestFocusRouteSavedRangeDoesNotRestrictStudy(t *testing.T) {
	a := focusTransportApp(t)
	a.exitFocus()
	before := *a.item().Session.Practice
	if a.practiceActive() || a.practiceOutside() {
		t.Fatal("a saved range must not activate practice")
	}
	if start, end, ok := a.practiceBounds(); !ok || start != 1 || end != 3 {
		t.Fatal("the saved range must remain available for explicit resume")
	}
	if got := a.visibleSentences(); !reflect.DeepEqual(got, []int{0, 1, 2, 3, 4}) {
		t.Fatalf("normal transcript was scoped: %v", got)
	}
	a.seek(3, false)
	if a.practicePositionLabel() != "4 / 5" || !a.advanceSentence(false) || a.index() != 4 {
		t.Fatal("ordinary next must cross the saved end with episode-relative counts")
	}
	a.playMedia()
	if !a.player.Playing() || a.finishPracticeAt(27) || *a.item().Session.Practice != before {
		t.Fatal("ordinary playback must not start or finish the saved practice")
	}
	a.player.Pause()
	a.seek(0, false)
	if a.practiceContext || a.practiceReturnID != "" {
		t.Fatal("ordinary seeking must not create practice context")
	}
	tt := ui.NewTester(a.stageControls, 800, 100)
	slider, ok := tt.AccessByRole(ui.RoleSlider, "播放位置")
	if !ok || slider.Min != 0 || slider.Max != 27 {
		t.Fatalf("ordinary timeline was restricted: %+v", slider)
	}
	if a.completePractice() || a.nextPractice() || *a.item().Session.Practice != before {
		t.Fatal("inactive practice operations must not mutate the saved range")
	}
}

func TestFocusRouteEntryExitPreservePlayerRangeDraftsAndPosition(t *testing.T) {
	a := focusTransportApp(t)
	a.seek(2, false)
	a.seekToPosition(11.25)
	a.answer = "draft before leaving focus"
	a.item().Session.Practice.Started = true
	before := *a.item().Session.Practice
	player := a.player
	a.exitFocus()
	if a.page != pageStudy || a.player != player || a.player.Playing() || a.item().Session.Position != 11.25 || a.answer != "draft before leaving focus" {
		t.Fatal("exit must preserve the original player, position and answer, paused")
	}
	stored := persistedPracticeSession(t, a)
	if stored.Practice == nil || *stored.Practice != before || stored.Drafts["3"] != a.answer || stored.Position != 11.25 {
		t.Fatalf("exit lost persisted state: %+v", stored)
	}
	a.rng = loopRange{state: rangeOn, start: 0, end: 4}
	a.item().Session.Loop = true
	a.playWhenReady = true
	a.enterFocus()
	if !a.practiceActive() || a.player != player || a.player.Playing() || a.playWhenReady || a.rangeActive() || a.item().Session.Loop {
		t.Fatal("entry must reuse the paused player and retire competing loops/autoplay")
	}
	if a.index() != 2 || a.item().Session.Position != 11.25 || a.answer != stored.Drafts["3"] || *a.item().Session.Practice != before {
		t.Fatal("resume changed the saved task, position, or draft")
	}
}

func TestFocusRouteEntrySelectsOnlyWithoutValidSavedRange(t *testing.T) {
	for _, invalid := range []bool{false, true} {
		t.Run(map[bool]string{false: "absent", true: "invalid"}[invalid], func(t *testing.T) {
			a := focusTranscriptState()
			a.page = pageStudy
			a.answer = "current answer"
			a.item().Session.Practice = nil
			if invalid {
				a.item().Session.Practice = &study.PracticeRange{StartID: "missing", EndID: "e"}
			}
			a.enterFocus()
			start, end, ok := a.practiceBounds()
			if !a.practiceActive() || !ok || start != 3 || end != 5 || a.index() != 3 || a.item().Session.Drafts["d"] != "current answer" || a.item().Session.Practice.Started {
				t.Fatal("entry must select a complete-sentence task from the current sentence, without starting")
			}
		})
	}
	a := focusTranscriptState()
	a.page = pageStudy
	a.item().Session.SegmentID, a.item().Session.Position = "a", 0
	before := *a.item().Session.Practice
	a.enterFocus()
	if a.index() != 2 || *a.item().Session.Practice != before || a.item().Session.Position != 20 {
		t.Fatal("an out-of-range entry must return to the saved range, not replace it")
	}
}

func TestFocusRouteStudyEntryIsExplicitAndRestoresFullLayout(t *testing.T) {
	a := focusTransportApp(t)
	a.exitFocus()
	tt := ui.NewTester(a.view, 1340, 900)
	for _, label := range []string{"专注", "字幕搜索", "单句循环"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("normal study is missing %q", label)
		}
	}
	for _, text := range tt.Texts() {
		if text == "本段字幕  3" || text == "专注练习" {
			t.Fatalf("ordinary study leaked a focus-only label: %q", text)
		}
	}
	focusTransportClick(t, tt, "专注")
	if !a.practiceActive() {
		t.Fatal("explicit entry did not switch routes")
	}
	for _, label := range []string{"字幕搜索", "单句循环", "已下载", "继续学习 Synthetic focus practice fixture"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("global/full-study control %q leaked into focus", label)
		}
	}
	a.item().Session.Practice.Started = true
	focusTransportClick(t, tt, "普通")
	if _, ok := tt.Find("专注"); !ok {
		t.Fatal("a saved started task must offer explicit continuation")
	}
	if _, ok := tt.Find("字幕搜索"); !ok {
		t.Fatal("exit did not restore the full original layout")
	}
}

func TestFocusRouteFromPlaybackUsesCurrentSentence(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		index     int
		completed bool
	}{{"inside", 2, false}, {"outside", 4, false}, {"completed", 2, true}} {
		t.Run(scenario.name, func(t *testing.T) {
			a := focusTransportApp(t)
			a.exitFocus()
			p := a.player
			item := a.item()
			item.Session.Practice.Started = true
			item.Session.Practice.Completed = scenario.completed
			current := item.Episode.Segments[scenario.index]
			a.seekSettles = time.Time{}
			p.Seek(seconds(current.Start + 0.25))
			p.Play()
			tt := ui.NewTester(a.view, 1340, 900)
			focusTransportClick(t, tt, "专注")
			if !a.practiceActive() || a.segment().ID != current.ID || item.Session.Practice.Completed || a.player != p {
				t.Fatalf("focus opened at %q, want %q, range %+v", a.segment().ID, current.ID, item.Session.Practice)
			}
		})
	}
}

func TestFocusRouteModeAndExitCancelConflictingAudio(t *testing.T) {
	a := focusTransportApp(t)
	for _, mode := range []study.Mode{study.Dictation, study.Watch} {
		ctx, cancel := context.WithCancel(context.Background())
		a.lookup.audio = &wordAudio{page: pageFocus, cancel: cancel}
		a.answer = "draft across modes"
		a.playWhenReady = true
		a.setMode(mode)
		if ctx.Err() == nil || a.lookup.audio != nil || a.playWhenReady || a.answer != "draft across modes" || a.item().Session.Drafts["2"] != a.answer || !a.practiceActive() {
			t.Fatal("mode changes must retain the focused sentence and draft without stray audio")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.lookup.audio = &wordAudio{page: pageFocus, cancel: cancel}
	a.exitFocus()
	if ctx.Err() == nil || a.lookup.audio != nil {
		t.Fatal("leaving focus must cancel its lookup audio immediately")
	}
}

func TestFocusRouteTickOnlyCompletesAnActiveRange(t *testing.T) {
	a := focusTransportApp(t)
	a.exitFocus()
	a.player.Seek(seconds(21))
	a.player.Play()
	a.seekSettles = time.Time{}
	tt := ui.NewTester(a.view, 1340, 900)
	if !a.player.Playing() || a.item().Session.Practice.Started || a.item().Session.Practice.Completed || a.index() != 4 {
		t.Fatal("ordinary ticks must cross the saved boundary without practice side effects")
	}
	a.player.Pause()
	a.enterFocus()
	a.player.Seek(seconds(20))
	a.seekSettles = time.Time{}
	tt.Frame()
	if !a.item().Session.Practice.Completed || a.player.Playing() || a.index() != 3 {
		t.Fatal("the same boundary must finish only after explicit entry")
	}
}

func TestFocusRouteGlobalNavigationSavesAndReleasesFocus(t *testing.T) {
	for _, target := range []page{pageSettings, pageGrammar} {
		t.Run(map[page]string{pageSettings: "settings", pageGrammar: "grammar"}[target], func(t *testing.T) {
			a := focusTransportApp(t)
			a.answer = "draft before navigation"
			a.playWhenReady = true
			if target == pageSettings {
				a.openSettings(settingsLearn)
			} else {
				a.openGrammarBook()
			}
			if a.page != target || a.playWhenReady || a.player.Playing() || a.focus.Auxiliary != "" || persistedPracticeSession(t, a).Drafts["2"] != a.answer {
				t.Fatal("global navigation must save the task and retire focus-only playback")
			}
		})
	}
}
