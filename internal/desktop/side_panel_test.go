package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The divider between the task and the sentence list is dragged, keeps the
// room both need, comes back on a double click and is remembered.
func TestSentenceListDividerIsDraggedLimitedAndRemembered(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}} {
		a := docsApp(t)
		a.media = mediaUsable
		a.prefs.Workbench = workbenchOpen
		a.showStudy()
		tt := newTester(a, size[0], size[1])
		tt.Frame()
		tt.Advance(time.Second)
		divider, ok := tt.AccessByRole(ui.RoleSplitter, "")
		if !ok {
			t.Fatalf("%v: the divider is missing", size)
		}
		panel := func() float32 {
			d, ok := tt.AccessByRole(ui.RoleSplitter, "")
			if !ok {
				t.Fatalf("%v: the divider is missing", size)
			}
			return float32(size[0]) - space5 - right(d.Bounds)
		}
		if got := panel(); got < sentencePanelWidth-1 || got > sentencePanelWidth+1 {
			t.Fatalf("%v: the list starts %.0f wide, not %.0f", size, got, sentencePanelWidth)
		}
		x, y := divider.Bounds.X+divider.Bounds.W/2, divider.Bounds.Y+divider.Bounds.H/2

		// Dragged left, it widens, to no more than its limit.
		tt.Press(x, y)
		tt.Move(x-120, y)
		tt.Release(x-120, y)
		tt.Frame()
		// Leaving before the delayed write must still save the dragged width.
		chosen := a.sidePanel.width
		a.page = pageHome
		tt.Frame()
		tt.Advance(time.Second)
		if chosen != sentencePanelWidth && a.prefs.SidePanelWidth != chosen {
			t.Fatalf("lost width on leaving study: got %v, want %v", a.prefs.SidePanelWidth, chosen)
		}
		a.showStudy()
		tt.Frame()
		tt.Advance(time.Second)
		wide := panel()
		if size[0] >= 1340 && wide < sentencePanelWidth+100 {
			t.Fatalf("%v: dragging left left the list %.0f wide", size, wide)
		}
		if wide > sidePanelMaxWidth+1 {
			t.Fatalf("%v: the list is %.0f wide, over its limit", size, wide)
		}
		if size[0] >= 1340 && a.prefs.SidePanelWidth < sentencePanelWidth+100 {
			t.Fatalf("%v: the width was not remembered: %v", size, a.prefs.SidePanelWidth)
		}
		saveScreenshot(t, tt, "side-panel-wide", size)

		// Dragged far right, it keeps its least.
		divider, _ = tt.AccessByRole(ui.RoleSplitter, "")
		x, y = divider.Bounds.X+divider.Bounds.W/2, divider.Bounds.Y+divider.Bounds.H/2
		tt.Press(x, y)
		tt.Move(x+600, y)
		tt.Release(x+600, y)
		tt.Frame()
		tt.Advance(time.Second)
		if got := panel(); got < 320-1 {
			t.Fatalf("%v: the list shrank to %.0f", size, got)
		}

		// A double click brings the default back.
		if size[0] >= 1340 {
			divider, _ = tt.AccessByRole(ui.RoleSplitter, "")
			x, y = divider.Bounds.X+divider.Bounds.W/2, divider.Bounds.Y+divider.Bounds.H/2
			tt.Press(x, y)
			tt.Move(x-100, y)
			tt.Release(x-100, y)
			tt.Frame()
			tt.Advance(time.Second)
			divider, _ = tt.AccessByRole(ui.RoleSplitter, "")
			x, y = divider.Bounds.X+divider.Bounds.W/2, divider.Bounds.Y+divider.Bounds.H/2
			tt.ClickAt(x, y)
			tt.ClickAt(x, y)
			tt.Frame()
			tt.Advance(time.Second)
			if got := panel(); got < sentencePanelWidth-1 || got > sentencePanelWidth+1 {
				t.Fatalf("%v: a double click left the list %.0f wide", size, got)
			}
		}
	}
}

// A saved width is the list's width when the study page opens again, and the
// analysis of a sentence widens the list and gives it back.
func TestSentenceListWidthIsRestoredAndAnalysisWidensIt(t *testing.T) {
	a := docsApp(t)
	a.media = mediaUsable
	a.prefs.SidePanelWidth = 420
	a.showStudy()
	tt := newTester(a, 1340, 900)
	tt.Frame()
	tt.Advance(time.Second)
	if a.sidePanel.width != 420 {
		t.Fatalf("the saved width is %v, not 420", a.sidePanel.width)
	}
	s := &a.sidePanel
	s.follow(true, 460)
	if s.width != 460 || s.narrow != 420 {
		t.Fatalf("analysis: width %v, back to %v", s.width, s.narrow)
	}
	s.follow(false, 460)
	if s.width != 420 || s.narrow != 0 {
		t.Fatalf("analysis left: width %v, back to %v", s.width, s.narrow)
	}
	// A list the learner moved while the analysis was on stays where it is.
	s.follow(true, 460)
	s.width = 500
	s.moved(time.Now())
	s.follow(false, 460)
	if s.width != 500 {
		t.Fatalf("a moved divider was put back: %v", s.width)
	}
}
