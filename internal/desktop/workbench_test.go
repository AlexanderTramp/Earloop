package desktop

import (
	"fmt"
	"testing"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

func TestStudyWorkbenchControlsFollowTheirPaneOnWindows(t *testing.T) {
	bar := ui.TitleBar{Height: 32, Right: 138, Bottom: 32}
	for _, size := range [][2]int{{1920, 1032}, {1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := designApp(t, study.Watch)
			a.item().Episode.Title = "BBC Learning English — Real Easy English / Talking about Christmas"
			if size[0] == 1920 {
				a.prefs.SidePanelWidth = sidePanelMaxWidth
			}
			player, round := a.player, a.item().Session.Round
			tt := newTester(a, size[0], size[1])
			tt.SetTitleBar(bar)
			settle(tt)

			check := func() {
				t.Helper()
				bounds := func(role ui.Role, name string) ui.Rect {
					t.Helper()
					n, ok := tt.AccessByRole(role, name)
					if !ok {
						t.Fatalf("missing %q", name)
					}
					return n.Bounds
				}
				more := bounds(ui.RoleMenuButton, "更多")
				roundMenu := bounds(ui.RoleMenuButton, a.roundStatus())
				subtitles := bounds(ui.RoleTab, "字幕")
				subMenu := bounds(ui.RoleMenuButton, "更多字幕操作")
				split, ok := tt.AccessByRole(ui.RoleSplitter, "Divider")
				if !ok || subtitles.X < right(split.Bounds) {
					t.Fatalf("the workbench tabs must stay inside their pane: tabs=%+v split=%+v", subtitles, split.Bounds)
				}
				if bar.Right > 0 && right(more) > float32(size[0])-bar.Right-space4 {
					t.Fatalf("the top-band action overlaps the window controls: more=%+v controls=%+v", more, bar)
				}
				assertNear(t, "workbench tabs and round menu", centreY(subtitles), centreY(roundMenu))
				if roundMenu.Y < bottom(more) || subMenu.Y < bottom(roundMenu) {
					t.Fatalf("the workbench head must start below the top band: more=%+v round=%+v subtitle menu=%+v", more, roundMenu, subMenu)
				}
				for _, n := range tt.AccessAll() {
					if n.Name == "更多" && n.Role == ui.RoleMenuButton && n.Bounds != more {
						t.Fatalf("duplicate playback menu: %+v", n.Bounds)
					}
				}
			}
			check()
			saveScreenshot(t, tt, "study-workbench-windows", size)
			tt.SetDark(true)
			settle(tt)
			check()
			saveScreenshot(t, tt, "study-workbench-windows-dark", size)

			studyClick(t, tt, "字幕搜索")
			tt.Type("simple")
			studyClick(t, tt, "练习")
			settle(tt)
			studyClick(t, tt, "字幕")
			settle(tt)
			if a.query != "simple" {
				t.Fatalf("switching tabs lost the subtitle search: query=%q", a.query)
			}
			studyClick(t, tt, "字幕搜索")
			tt.Type(" question")
			if a.query != "simple question" || a.player != player || a.item().Session.Round != round {
				t.Fatalf("switching tabs lost search, player or round: query=%q", a.query)
			}
			if size[0] == 1920 {
				tt.SetSize(1120, 760)
				settle(tt)
				check()
				if a.sidePanel.width != sidePanelMaxWidth {
					t.Fatalf("resizing replaced the saved workbench width: %.0f", a.sidePanel.width)
				}
			}
		})
	}
}

// The task of a practice mode belongs to the 练习 tab once the workbench is
// beside the media. Opening 字幕 does not move it under the picture (or show a
// second copy of it); coming back brings the same task back.
func TestPracticeTaskStaysInThePracticeWorkbench(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		for _, tc := range []struct {
			mode  study.Mode
			label string
		}{
			{study.Dictation, "检查答案"},
			{study.Shadow, "跟读本句"},
		} {
			t.Run(fmt.Sprintf("%s-%dx%d", tc.mode, size[0], size[1]), func(t *testing.T) {
				a := designApp(t, tc.mode)
				tt := newTester(a, size[0], size[1])
				tt.SetTitleBar(macBar)
				settle(tt)
				if !tt.HasText(tc.label) {
					t.Fatalf("the %s task is missing in 练习: %v", tc.mode, tt.Texts())
				}
				studyClick(t, tt, "字幕")
				settle(tt)
				if tt.HasText(tc.label) {
					t.Fatalf("%s moved into the subtitle lane: %v", tc.label, tt.Texts())
				}
				if tc.mode == study.Dictation {
					wantTexts(t, tt, "在「练习」里输入")
				}
				studyClick(t, tt, "练习")
				settle(tt)
				if !tt.HasText(tc.label) {
					t.Fatalf("%s did not return to 练习", tc.label)
				}
				saveScreenshot(t, tt, "practice-task-back-in-workbench", size)
			})
		}
	}
}

// Returning to a study page whose saved mode is a practice mode opens on the
// tab holding its task, not on the masked reading area with no input in sight.
func TestReturningToAPracticeSessionOpensItsTask(t *testing.T) {
	for _, tc := range []struct {
		mode study.Mode
		want int
	}{
		{study.Dictation, tabPractice},
		{study.Shadow, tabPractice},
		{study.Watch, tabSentences},
	} {
		a := designApp(t, tc.mode)
		a.sidebarTab = tabSentences
		a.showStudy()
		if a.sidebarTab != tc.want {
			t.Fatalf("%s: returning opened tab %d, want %d", tc.mode, a.sidebarTab, tc.want)
		}
	}
}

func TestShadowWorkbenchShowsMergedBadgeWithoutDuplicatingCaption(t *testing.T) {
	a := designApp(t, study.Shadow)
	ep := &a.item().Episode
	ep.Segments = []study.Segment{
		{
			ID: "cue-1", Start: 62, End: 67,
			Text:        "I've had some years where I haven't felt very Christmassy at all,",
			Translation: "有些年份，我完全没有感受到圣诞节的氛围。",
		},
		{
			ID: "cue-2", Start: 67, End: 73,
			Text:        "and some years where I can feel that magic.",
			Translation: "有些年份里，我能感受到那种魔力。",
		},
	}
	a.invalidatePracticeUnits()
	a.subtitleView = subtitleBilingual
	a.seek(0, false)
	tt := newTester(a, 1340, 900)
	tt.SetTitleBar(macBar)
	settle(tt)

	if !tt.HasText("合并 2 句 · 01:02–01:13") {
		t.Fatalf("merged range badge missing: %v", tt.Texts())
	}
	// The full translation only appears once (in the media lane, not repeated inside the right card).
	mergedZh := "有些年份，我完全没有感受到圣诞节的氛围。 有些年份里，我能感受到那种魔力。"
	count := 0
	for _, txt := range tt.Texts() {
		if txt == mergedZh {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("shadow translation rendered %d times, want 1", count)
	}
	if a.listening.ShadowMethod != shadowRepeat {
		t.Fatalf("shadow must default to 逐句跟读, got %d", a.listening.ShadowMethod)
	}
	if !tt.HasText("听原句") {
		t.Fatalf("repeat shadow step line missing: %v", tt.Texts())
	}
}
