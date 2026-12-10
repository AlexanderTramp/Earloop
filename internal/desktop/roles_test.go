package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Every supporting hue reads as text on the grounds it is drawn on, in every
// colour theme and both appearances, and its bar is visible on the canvas.
func TestRolesReadOnEveryTheme(t *testing.T) {
	restore := captureSkin()
	defer restore()
	for _, theme := range colorThemes {
		for _, dark := range []bool{false, true} {
			s := theme.light
			if dark {
				s = theme.dark
			}
			setSkin(s, dark)
			for role := 0; role < roleCount; role++ {
				tone := roleOf(role)
				for name, ground := range map[string]ui.Color{"canvas": s.canvas, "surface": s.surface, "sidebar": s.sidebarBg} {
					if got := contrastRatio(tone.fg, ground); got < roleTextContrast {
						t.Errorf("%s dark=%v role %d: text on %s is %.2f", theme.id, dark, role, name, got)
					}
				}
				if got := contrastRatio(tone.bar, s.canvas); got < roleBarContrast {
					t.Errorf("%s dark=%v role %d: bar on the canvas is %.2f", theme.id, dark, role, got)
				}
			}
		}
	}
}

// The default theme tells its areas apart by hue: watching, speaking and
// dictation wear three different colours, none of them the accent.
func TestDefaultThemeGivesEachModeItsOwnHue(t *testing.T) {
	restore := captureSkin()
	defer restore()
	var theme themeChoice
	for _, choice := range colorThemes {
		if choice.id == themeDefault {
			theme = choice
		}
	}
	for _, dark := range []bool{false, true} {
		s := theme.light
		if dark {
			s = theme.dark
		}
		setSkin(s, dark)
		seen := map[ui.Color]bool{}
		for _, role := range []int{roleWatch, roleSpeak, roleDictate} {
			fg := roleOf(role).fg
			if seen[fg] {
				t.Errorf("dark=%v: two modes share the hue %v", dark, fg)
			}
			seen[fg] = true
			if fg == accent {
				t.Errorf("dark=%v: a mode wears the accent", dark)
			}
		}
	}
}

// The grayscale keeps no hue: every role is the same gray, so each distinction
// must also be carried by a word, a shape or an icon.
func TestGrayscaleRolesHaveNoHue(t *testing.T) {
	restore := captureSkin()
	defer restore()
	for _, dark := range []bool{false, true} {
		s := withGrayRoles(colorThemes[0].light)
		if dark {
			s = withGrayRoles(colorThemes[0].dark)
		}
		for role := 1; role < roleCount; role++ {
			if s.roles[role] != s.roles[0] {
				t.Errorf("dark=%v: role %d differs from role 0 in the grayscale", dark, role)
			}
		}
	}
}
