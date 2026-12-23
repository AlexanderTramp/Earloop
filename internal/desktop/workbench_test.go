package desktop

import (
	"fmt"
	"strings"
	"testing"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// Without a saved choice the workbench opens beside the picture on wide
// windows and stays folded on narrow ones, in 观看聆听. The practice modes
// still open it when they are entered, and 观看聆听 returns to the width rule.
func TestWorkbenchDefaultsByWidthAndMode(t *testing.T) {
	cases := []struct {
		size   [2]int
		folded bool
	}{
		{[2]int{1340, 900}, false},
		{[2]int{1120, 760}, true},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%dx%d", tc.size[0], tc.size[1]), func(t *testing.T) {
			a := docsApp(t)
			a.prefs.Workbench = workbenchAuto
			a.showStudy()
			tt := newTester(a, tc.size[0], tc.size[1])
			tt.SetTitleBar(macBar)
			settle(tt)

			if a.hideSidebar != tc.folded {
				t.Fatalf("Watch workbench folded=%v, want %v", a.hideSidebar, tc.folded)
			}
			if tc.folded {
				if !tt.HasText("工作台") {
					t.Fatal("the folded page lost its 工作台 toggle")
				}
				if _, ok := tt.AccessByRole(ui.RoleTab, "字幕"); ok {
					t.Fatal("a narrow folded page should not show the workbench tabs")
				}
			} else if _, ok := tt.AccessByRole(ui.RoleTab, "字幕"); !ok {
				t.Fatal("a wide page should show the workbench tabs")
			}

			a.setMode(study.Dictation)
			settle(tt)
			if a.hideSidebar || a.sidebarTab != tabPractice {
				t.Fatalf("entering 听写练习 should open the 练习 workbench: folded=%v tab=%d", a.hideSidebar, a.sidebarTab)
			}
			if _, ok := tt.AccessByRole(ui.RoleTab, "练习"); !ok {
				t.Fatal("the 练习 tab is missing after entering 听写练习")
			}

			a.setMode(study.Watch)
			settle(tt)
			if a.hideSidebar != tc.folded {
				t.Fatalf("returning to 观看聆听 folded=%v, want %v", a.hideSidebar, tc.folded)
			}
		})
	}
}

// The learner's own toggle is saved, outlives a reload and holds against the
// window-width default; practice modes still open the workbench, and leaving
// them returns to the saved 观看聆听 state.
func TestWorkbenchChoiceIsRemembered(t *testing.T) {
	a := docsApp(t)
	a.prefs.Workbench = workbenchAuto
	a.showStudy()
	tt := newTester(a, 1340, 900)
	tt.SetTitleBar(macBar)
	settle(tt)
	if a.hideSidebar {
		t.Fatal("a wide Watch page should start with the workbench open")
	}

	studyClick(t, tt, "收起句子列表")
	settle(tt)
	if !a.hideSidebar || a.prefs.Workbench != workbenchFolded {
		t.Fatalf("folding the workbench was not remembered: folded=%v pref=%q", a.hideSidebar, a.prefs.Workbench)
	}
	if saved, _ := a.store.Get(preferencesKey); !strings.Contains(saved, `"workbench":"folded"`) {
		t.Fatalf("the folded choice was not saved: %s", saved)
	}

	// A fresh start reads the saved choice and keeps the wide page folded.
	a.hideSidebar, a.prefs.Workbench = false, workbenchAuto
	a.loadPreferences()
	settle(tt)
	if !a.hideSidebar || a.prefs.Workbench != workbenchFolded {
		t.Fatalf("the reload lost the folded choice: folded=%v pref=%q", a.hideSidebar, a.prefs.Workbench)
	}

	studyClick(t, tt, "听写练习")
	settle(tt)
	if a.hideSidebar || a.sidebarTab != tabPractice {
		t.Fatalf("听写练习 should open the workbench even after it was folded: folded=%v tab=%d", a.hideSidebar, a.sidebarTab)
	}
	studyClick(t, tt, "观看聆听")
	settle(tt)
	if !a.hideSidebar {
		t.Fatal("leaving 听写练习 should restore the saved folded workbench")
	}

	studyClick(t, tt, "展开句子列表")
	settle(tt)
	if a.hideSidebar || a.prefs.Workbench != workbenchOpen {
		t.Fatalf("opening the workbench was not remembered: folded=%v pref=%q", a.hideSidebar, a.prefs.Workbench)
	}
	narrow := newTester(a, 1120, 760)
	narrow.SetTitleBar(macBar)
	settle(narrow)
	if a.hideSidebar {
		t.Fatal("an explicit open choice should hold on a narrow window")
	}
	if _, ok := narrow.AccessByRole(ui.RoleTab, "字幕"); !ok {
		t.Fatal("the remembered open workbench is missing at the narrow size")
	}
}

func TestStudyWorkbenchControlsFollowTheirPaneOnWindows(t *testing.T) {
	bar := ui.TitleBar{Height: 32, Right: 138, Bottom: 32}
	for _, size := range [][2]int{{1920, 1032}, {1340, 900}, {1120, 760}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := designApp(t, study.Watch)
			a.prefs.Workbench = workbenchOpen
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
				fold := bounds(ui.RoleButton, "收起句子列表")
				more := bounds(ui.RoleMenuButton, "更多")
				roundMenu := bounds(ui.RoleMenuButton, a.roundStatus())
				subtitles := bounds(ui.RoleTab, "字幕")
				subMenu := bounds(ui.RoleMenuButton, "更多字幕操作")
				split, ok := tt.AccessByRole(ui.RoleSplitter, "Divider")
				if !ok || right(more) > split.Bounds.X || subtitles.X < right(split.Bounds) {
					t.Fatalf("playback and workbench controls crossed the split: more=%+v tabs=%+v split=%+v", more, subtitles, split.Bounds)
				}
				assertNear(t, "workbench tabs and fold", centreY(subtitles), centreY(fold))
				assertNear(t, "round menu and fold", centreY(roundMenu), centreY(fold))
				assertNear(t, "media and workbench headers", centreY(more), centreY(fold))
				assertNear(t, "fold and subtitle menu trailing edges", right(fold), right(subMenu))
				if fold.Y < bar.Bottom || more.Y < bar.Bottom || subMenu.Y < bottom(fold) {
					t.Fatalf("controls intersect the native or workbench header: %+v %+v %+v", fold, more, subMenu)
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
			studyClick(t, tt, "收起句子列表")
			settle(tt)
			if _, ok := tt.Find("字幕搜索"); ok {
				t.Fatal("folding left the subtitle search visible")
			}
			studyClick(t, tt, "展开句子列表")
			settle(tt)
			check()
			studyClick(t, tt, "字幕搜索")
			tt.Type(" question")
			if a.query != "simple question" || a.player != player || a.item().Session.Round != round {
				t.Fatalf("fold and reopen lost search, player or round: query=%q", a.query)
			}
			if size[0] == 1920 {
				for _, width := range []int{1120, 1920} {
					tt.SetSize(width, 760)
					settle(tt)
					split, _ := tt.AccessByRole(ui.RoleSplitter, "Divider")
					fold := homeAction(t, tt, "收起句子列表").Bounds
					assertNear(t, "visible pane width", right(fold)+space4-right(split.Bounds), studyPanelWidthLimit(float32(width)))
					if a.sidePanel.width != sidePanelMaxWidth {
						t.Fatalf("resizing replaced the saved workbench width: %.0f", a.sidePanel.width)
					}
				}
			}
		})
	}
}
