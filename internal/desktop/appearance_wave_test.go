package desktop

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func waveApp(t *testing.T) (*app, *ui.Tester) {
	a := learningApp(t)
	a.page = pageSettings
	a.settingsTab = settingsAppearance
	tt := newTester(a, 1340, 900)
	tt.SetDark(false)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	return a, tt
}

func TestAppearanceRipplesFromTheControlOverTheOldInterface(t *testing.T) {
	a, tt := waveApp(t)
	before := themeSkin("", false)
	if err := tt.Click("夜空暗色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.wave.active || a.prefs.Appearance != appearanceDark || !a.dark {
		t.Fatalf("the new interface is in place under the ripple: wave=%+v dark=%v", a.wave, a.dark)
	}
	if a.wave.was.canvas != before.canvas || a.wave.wasDark {
		t.Fatal("the ripple must remember the old colours")
	}
	if seg, ok := tt.Find("夜空暗色"); !ok || a.wave.x < seg.X-4 || a.wave.x > seg.X+seg.W+4 || a.wave.y < seg.Y-20 || a.wave.y > seg.Y+seg.H+20 {
		t.Fatalf("the ripple must start at the clicked option: %+v vs %+v", a.wave, seg)
	}
	tt.Advance(waveDuration / 2)
	if !a.wave.active || ghostBuild {
		t.Fatal("half way the ripple is still spreading, and the old copy is not left half built")
	}
	if canvas != themeSkin("", true).canvas {
		t.Fatalf("the tokens must stay the new ones after the old copy is built: %v", canvas)
	}
	tt.Advance(waveDuration)
	tt.Frame()
	if a.wave.active || canvas != themeSkin("", true).canvas {
		t.Fatalf("after the ripple the interface is dark: active=%v", a.wave.active)
	}
}

// Switching appearance on a page with a virtual list keeps the old copy of
// the window from sharing the live list's state.
func TestAppearanceRippleDrawsAPageWithAList(t *testing.T) {
	a, _ := newProviderApp(t)
	a.prefs.Region = regionGlobal
	a.page = pageDiscover
	a.fetchLatest = func(context.Context, string) (latestEpisode, error) {
		return latestEpisode{title: "Newest", published: time.Now().Unix()}, nil
	}
	a.thumbs.fetch = func(string) ([]byte, error) { return solidPNG(t, 80), nil }
	tt := newTester(a, 1340, 900)
	tt.Frame()
	a.chooseAppearance(appearanceDark, 200, 200)
	if !a.wave.active {
		t.Fatal("the appearance change did not start a ripple")
	}
	tt.Frame()
	tt.Advance(waveDuration / 2)
	tt.Frame()
	tt.Advance(waveDuration)
	tt.Frame()
	if a.wave.active || ghostBuild {
		t.Fatalf("the ripple did not finish: %+v ghost=%v", a.wave, ghostBuild)
	}
}

func TestAppearanceChangesAtOnceWithoutMotionOrWithoutDifference(t *testing.T) {
	a, tt := waveApp(t)
	if err := tt.Click("亮色活力"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.wave.active || a.prefs.Appearance != appearanceLight {
		t.Fatal("light under a light system looks the same: no ripple")
	}

	a, tt = waveApp(t)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if err := tt.Click("夜空暗色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.wave.active || a.prefs.Appearance != appearanceDark {
		t.Fatal("reduced motion switches at once")
	}
}
