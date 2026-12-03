package desktop

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The icons the actions rely on are drawn; registerIcons refuses a fixed
// colour, so each one follows the skin.
func TestIconsForEveryActionAreDrawn(t *testing.T) {
	for _, name := range []string{"play", "pause", "stop", "previous", "next", "refresh", "history", "keyboard", "eye", "captions", "split", "import", "settings"} {
		if icons[name] == nil {
			t.Fatalf("icon %q is not drawn", name)
		}
	}
	defer func() {
		if recover() == nil {
			t.Fatal("a drawing in a fixed colour must be refused")
		}
	}()
	registerIcons(map[string]string{"bad": `<circle r="1" fill="white"/>`})
}

// Each action names its icon for what it means: a loop, a refresh and a replay
// are three drawings.
func TestIconsDrawOneMeaningEach(t *testing.T) {
	for _, pair := range [][2]string{{"repeat", "refresh"}, {"replay", "history"}, {"replay", "refresh"}, {"text", "captions"}, {"download", "import"}, {"course", "book"}, {"level-easy", "level-fit"}, {"level-fit", "level-hard"}, {"level-easy", "level-hard"}} {
		if icons[pair[0]] == icons[pair[1]] {
			t.Fatalf("%s and %s share a drawing", pair[0], pair[1])
		}
	}
}

// iconSheet draws every icon with its name, for looking at the set as a whole.
func TestIconSheet(t *testing.T) {
	names := make([]string, 0, len(icons))
	for name := range icons {
		if !strings.HasPrefix(name, "g-") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		ui.Grid(c).Columns(9).Gap(space3).Padding(space4).Background(canvas).FillWidth().Children(func() {
			for _, name := range names {
				ui.Column(c.Key(name)).AlignItems(ui.Center).Gap(space1).Children(func() {
					ui.Row(c).Gap(space3).AlignItems(ui.Center).Children(func() {
						icon(c, name, 15)
						icon(c, name, 24)
					})
					ui.Text(c, name).FontSize(10).TextColor(muted)
				})
			}
		})
	}, 900, 520)
	tt.Frame()
	focusVideoScreenshot(t, tt, fmt.Sprint("icon-sheet"), [2]int{900, 520})
}
