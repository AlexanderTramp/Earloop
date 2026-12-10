package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// openCard opens the card of a word of the lookup fixture's first sentence.
func openCard(t *testing.T, a *app, word string, size [2]int, dark bool) *ui.Tester {
	t.Helper()
	tt := newTester(a, size[0], size[1])
	tt.SetDark(dark)
	tt.Advance(time.Second)
	if err := tt.Click(word); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	return tt
}

func TestWordCardShowsLevelSensesAndExamplesInsideTheWindow(t *testing.T) {
	for _, size := range [][2]int{{1340, 900}, {1120, 760}, {940, 656}} {
		for _, dark := range []bool{false, true} {
			a := lookupApp(t)
			tt := openCard(t, a, "emerging", size, dark)
			for _, want := range []string{"emerge", "CEFR B2", "v.  出现, 浮现, 露出", "The sun emerged from behind the clouds.", "太阳从云层后面露了出来。", "加入生词本"} {
				r, ok := tt.Find(want)
				if !ok {
					t.Fatalf("%v dark=%v: the card lacks %q", size, dark, want)
				}
				if r.Y < 0 || r.Y+r.H > float32(size[1]) || r.X < 0 || r.X+r.W > float32(size[0]) {
					t.Fatalf("%v dark=%v: %q at %v is outside the window", size, dark, want, r)
				}
			}
			saveScreenshot(t, tt, fmt.Sprintf("word-card-dark%t", dark), size)
		}
	}
}

func TestWordCardForAHeadwordOnlyECDICTHasHasNoLevelOrExamples(t *testing.T) {
	a := lookupApp(t)
	a.items[0].Episode.Segments[0].Text = "The aging idea is emerging."
	tt := openCard(t, a, "aging", [2]int{1120, 760}, false)
	if !tt.HasText("老化, 变陈") || tt.HasText("CEFR") {
		t.Fatalf("the card shows ECDICT's meaning and no level: %v", tt.Texts())
	}
	saveScreenshot(t, tt, "word-card-ecdict", [2]int{1120, 760})
}

func TestWordCardMeaningKeepsRegisterLabelsApart(t *testing.T) {
	a := lookupApp(t)
	a.items[0].Episode.Segments[0].Text = "A big idea is emerging."
	tt := openCard(t, a, "big", [2]int{1120, 760}, false)
	if !tt.HasText("口语") || tt.HasText("[口语]") {
		t.Fatalf("a register label stands apart, without its brackets: %v", tt.Texts())
	}
}

func TestAboutNamesTheDictionarySourcesAndTheirLicences(t *testing.T) {
	a := lookupApp(t)
	tt := ui.NewTester(a.aboutSettings, 800, 900)
	tt.Frame()
	for _, want := range []string{"词典数据", "open-learner-dict · CC BY-SA 4.0", "ECDICT · MIT"} {
		if !tt.HasText(want) {
			t.Fatalf("about lacks %q: %v", want, tt.Texts())
		}
	}
}
