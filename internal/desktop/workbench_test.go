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
