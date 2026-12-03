package desktop

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestFocusRouteStudyIsNotRestrictedByFocus(t *testing.T) {
	a := focusTransportApp(t)
	a.exitFocus()
	if a.practiceActive() {
		t.Fatal("study must not be the focus page")
	}
	if got := a.visibleSentences(); !reflect.DeepEqual(got, []int{0, 1, 2, 3, 4}) {
		t.Fatalf("normal transcript was scoped: %v", got)
	}
	a.seek(3, false)
	if a.practicePositionLabel() != "4 / 5" || !a.advanceSentence(false) || a.index() != 4 {
		t.Fatal("ordinary next must count the subtitle blocks of the episode")
	}
	a.playMedia()
	if !a.player.Playing() || a.finishPracticeAt(27) || a.focus.Finished {
		t.Fatal("ordinary playback must not finish the focus practice")
	}
	a.player.Pause()
	tt := ui.NewTester(a.stageControls, 800, 100)
	slider, ok := tt.AccessByRole(ui.RoleSlider, "播放位置")
	if !ok || slider.Min != 0 || slider.Max != 27 {
		t.Fatalf("ordinary timeline was restricted: %+v", slider)
	}
}

func TestFocusRouteEntryExitPreservePlayerDraftsAndPosition(t *testing.T) {
	a := focusTransportApp(t)
	a.seek(2, false)
	a.seekToPosition(11.25)
	a.answer = "draft before leaving focus"
	player := a.player
	a.exitFocus()
	if a.page != pageStudy || a.player != player || a.player.Playing() || a.item().Session.Position != 11.25 || a.answer != "draft before leaving focus" {
		t.Fatal("exit must preserve the original player, position and answer, paused")
	}
	stored := persistedPracticeSession(t, a)
	if stored.Drafts["3"] != a.answer || stored.Position != 11.25 {
		t.Fatalf("exit lost persisted state: %+v", stored)
	}
	a.rng = loopRange{state: rangeOn, start: 0, end: 4}
	a.item().Session.Loop = true
	a.playWhenReady = true
	a.enterFocus()
	if !a.practiceActive() || a.player != player || a.player.Playing() || a.playWhenReady || a.rangeActive() || a.item().Session.Loop {
		t.Fatal("entry must reuse the paused player and retire competing loops/autoplay")
	}
	if a.index() != 2 || a.item().Session.Position != 11.25 || a.answer != stored.Drafts["3"] {
		t.Fatal("resume changed the saved position or draft")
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
		if strings.HasPrefix(text, "第 ") && strings.HasSuffix(text, " 句") {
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
	focusTransportClick(t, tt, "普通")
	if _, ok := tt.Find("专注"); !ok {
		t.Fatal("the normal page must offer the focus switch again")
	}
	if _, ok := tt.Find("字幕搜索"); !ok {
		t.Fatal("exit did not restore the full original layout")
	}
}

func TestFocusRouteFromPlaybackUsesCurrentSentence(t *testing.T) {
	for _, index := range []int{2, 4} {
		t.Run(fmt.Sprintf("sentence-%d", index), func(t *testing.T) {
			a := focusTransportApp(t)
			a.exitFocus()
			p := a.player
			current := a.item().Episode.Segments[index]
			a.seekSettles = time.Time{}
			p.Seek(seconds(current.Start + 0.25))
			p.Play()
			tt := ui.NewTester(a.view, 1340, 900)
			focusTransportClick(t, tt, "专注")
			if !a.practiceActive() || a.segment().ID != current.ID || a.player != p {
				t.Fatalf("focus opened at %q, want %q", a.segment().ID, current.ID)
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

func TestFocusRouteTickOnlyFinishesOnTheFocusPage(t *testing.T) {
	a := focusTransportApp(t)
	a.exitFocus()
	a.player.Seek(seconds(26))
	a.player.Play()
	a.seekSettles = time.Time{}
	tt := ui.NewTester(a.view, 1340, 900)
	if !a.player.Playing() || a.focus.Finished || a.index() != 4 {
		t.Fatal("ordinary ticks must play to the end without practice side effects")
	}
	a.player.Pause()
	a.enterFocus()
	a.player.Seek(seconds(27))
	a.seekSettles = time.Time{}
	tt.Frame()
	if !a.focus.Finished || a.player.Playing() || a.index() != 4 {
		t.Fatal("the same end must finish only after explicit entry")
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
