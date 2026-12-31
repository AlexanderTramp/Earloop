package desktop

import (
	"context"
	"testing"
)

func TestResetReturnsToTheFirstLaunch(t *testing.T) {
	a, downloaded, own := deletionApp(t)
	a.prefs.Region, a.prefs.Level = regionGlobal, "ielts"
	a.savePreferences()
	release := make(chan struct{})
	defer close(release)
	a.regionDetect = func(ctx context.Context) string {
		<-release
		return regionChina
	}
	a.page, a.settingsTab = pageSettings, settingsData
	tt := newTester(a, 1120, 760)
	if err := tt.Click("初始化…"); err != nil {
		t.Fatal(err)
	}
	// Without the phrase the confirmation does nothing.
	if err := tt.Click("确认初始化"); err == nil && (len(a.items) != 2 || !exists(downloaded)) {
		t.Fatal("reset ran without the phrase")
	}
	if err := tt.Click("输入确认文字"); err != nil {
		t.Fatal(err)
	}
	tt.Type(resetPhrase)
	if err := tt.Click("确认初始化"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.items) != 0 || exists(downloaded) || !exists(own) {
		t.Fatalf("episodes or their media remain: %d, %v", len(a.items), exists(downloaded))
	}
	if stored, err := a.store.List(); err != nil || len(stored) != 0 {
		t.Fatalf("store not empty: %v %v", stored, err)
	}
	if a.prefs.Region != "" || a.prefs.Level != defaultPreferences.Level || !a.needsSetup || !a.detectingRegion || a.page != pageHome {
		t.Fatalf("not at the first launch: %+v setup=%v detecting=%v page=%v", a.prefs, a.needsSetup, a.detectingRegion, a.page)
	}
	if !tt.HasText("正在准备…") {
		t.Fatal("reset must show the ripple loading screen while auto-detecting")
	}
	if a.resetting || a.err != "" {
		t.Fatalf("resetting=%v err=%q", a.resetting, a.err)
	}
	// Close before releasing the fake detector so it exits cleanly without mutating state.
	a.closed = true
}
