package desktop

import (
	"testing"
	"time"

	"earloop/internal/library"
	"earloop/internal/progress"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// unlockAll gives every episode of the app the stars of watching and
// shadowing, which opens all three abilities.
func unlockAll(t *testing.T, a *app) {
	t.Helper()
	for _, item := range a.items {
		for _, mode := range []study.Mode{study.Watch, study.Shadow} {
			if _, err := a.store.AwardStar(item.Episode.ID, mode, time.Now().Format(dayFormat)); err != nil {
				t.Fatal(err)
			}
		}
	}
	a.stars = starBook{}
}

// learningApp is an app with one English episode of five sentences.
func learningApp(t *testing.T) *app {
	t.Helper()
	a, _ := newProviderApp(t)
	a.prefs.StarMode = true
	ep := study.Episode{ID: "learn", Title: "Practice", TranscriptVersion: "1", Segments: []study.Segment{
		{ID: "a", Text: "Could you fill me in?", Start: 0, End: 2},
		{ID: "b", Text: "That is a good question.", Start: 2, End: 4},
		{ID: "c", Text: "Let us take it slowly.", Start: 4, End: 6},
		{ID: "d", Text: "It makes sense in context.", Start: 6, End: 8},
		{ID: "e", Text: "I will think about it.", Start: 8, End: 10},
	}}
	if err := a.store.SaveEpisode(ep); err != nil {
		t.Fatal(err)
	}
	a.current = 0
	a.items = []library.Item{{Episode: ep, Session: study.Session{Mode: study.Watch, SegmentID: "a", Rate: 1}}}
	a.page = pageStudy
	return a
}

func TestAbilitiesUnlockOneAfterAnotherAndStarsComeWithThem(t *testing.T) {
	a := learningApp(t)
	if a.modeUnlocked(study.Shadow) || a.modeUnlocked(study.Dictation) || !a.modeUnlocked(study.Watch) {
		t.Fatal("only watching is open at first")
	}
	// Dictation cannot be opened by clicking while shadowing is not done.
	a.chooseMode(study.Dictation)
	if a.item().Session.Mode != study.Watch || a.lockHint != study.Dictation {
		t.Fatalf("a locked ability shows its hint: mode %v, hint %q", a.item().Session.Mode, a.lockHint)
	}

	// Watching: 98% of the media, seeking over the rest does not count.
	l := a.openLearning()
	l.record.Length = 100
	l.record.AddWatched(0, 50)
	a.awardWhenDone(study.Watch)
	if a.earnedOf("learn")[study.Watch] {
		t.Fatal("half the media is not watched")
	}
	l.record.AddWatched(60, 100)
	a.awardWhenDone(study.Watch)
	if a.earnedOf("learn")[study.Watch] {
		t.Fatal("90% is not watched")
	}
	l.record.AddWatched(50, 60)
	a.awardWhenDone(study.Watch)
	if !a.earnedOf("learn")[study.Watch] || !a.modeUnlocked(study.Shadow) || a.modeUnlocked(study.Dictation) {
		t.Fatal("watching opens shadowing only")
	}
	if a.notice == "" {
		t.Fatal("a star is told")
	}

	// Shadowing: 3 of 5 sentences read well; a poor score and a repeat count for nothing.
	a.noteSentence(study.Shadow, "a", 69)
	a.noteSentence(study.Shadow, "a", 90)
	a.noteSentence(study.Shadow, "a", 95)
	a.noteSentence(study.Shadow, "b", 90)
	if a.earnedOf("learn")[study.Shadow] {
		t.Fatal("2 of 5 sentences is not enough")
	}
	a.noteSentence(study.Shadow, "c", 70)
	if !a.earnedOf("learn")[study.Shadow] || !a.modeUnlocked(study.Dictation) {
		t.Fatal("60% of the sentences opens dictation")
	}
	a.chooseMode(study.Dictation)
	if a.item().Session.Mode != study.Dictation || a.lockHint != "" {
		t.Fatal("an open ability is entered")
	}

	// Dictation earns the third star, and the total follows.
	for _, id := range []string{"a", "b", "c"} {
		a.noteSentence(study.Dictation, id, 100)
	}
	if got := a.totalStars(); got != 3 || len(a.earnedOf("learn")) != 3 {
		t.Fatalf("stars = %d", got)
	}
	// Doing more earns nothing more, and nothing is lost by reopening.
	a.noteSentence(study.Dictation, "d", 100)
	a.stars = starBook{}
	if a.totalStars() != 3 {
		t.Fatal("a star is earned once")
	}
	a.learn = learning{}
	if a.fractionOf(study.Shadow) != 0.6 {
		t.Fatalf("progress is kept: %v", a.fractionOf(study.Shadow))
	}
}

func TestSentencesOfAnUnfinishedTranscriptEarnNothing(t *testing.T) {
	a := learningApp(t)
	unlockAll(t, a)
	a.item().Episode.Pending = &study.Pending{}
	for _, id := range []string{"a", "b", "c", "d"} {
		a.noteSentence(study.Dictation, id, 100)
	}
	if a.earnedOf("learn")[study.Dictation] {
		t.Fatal("speech recognition is still writing the transcript")
	}
	a.item().Episode.Pending = nil
	a.awardWhenDone(study.Dictation)
	if !a.earnedOf("learn")[study.Dictation] {
		t.Fatal("the star comes when the transcript is whole")
	}
}

func TestReachingTheGreatestLevelStartsThePrize(t *testing.T) {
	a := learningApp(t)
	for i := 0; i < progress.LoopLevel-1; i++ {
		if _, err := a.store.AwardStar("old-"+string(rune('A'+i/3))+string(rune('a'+i%3)), progress.Abilities[i%3], "2026-01-01"); err != nil {
			t.Fatal(err)
		}
	}
	a.stars = starBook{}
	if a.totalStars() != progress.LoopLevel-1 || !a.egg.start.IsZero() {
		t.Fatal("one star short")
	}
	l := a.openLearning()
	l.record.Length = 10
	l.record.AddWatched(0, 10)
	a.awardWhenDone(study.Watch)
	if a.totalStars() != progress.LoopLevel || a.egg.start.IsZero() {
		t.Fatal("the last star plays the prize")
	}
	if !a.prefs.RainbowTheme || !a.rainbowActive() {
		t.Fatal("the prize dresses the interface in the rainbow")
	}
}

func TestRainbowThemeWaitsForThePrizeAndCanBeHidden(t *testing.T) {
	a := learningApp(t)
	a.prefs.RainbowTheme = true
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if a.rainbowActive() || rainbowOn || ink != themeSkin("", false).ink {
		t.Fatal("before the greatest level the theme is not worn, whatever the preference")
	}
	for i := 0; i < progress.LoopLevel; i++ {
		if _, err := a.store.AwardStar("old-"+string(rune('A'+i/3))+string(rune('a'+i%3)), progress.Abilities[i%3], "2026-01-01"); err != nil {
			t.Fatal(err)
		}
	}
	a.stars = starBook{}
	tt.Frame()
	if !rainbowOn || ink != rainbowSkin.ink {
		t.Fatal("won, the interface turns rainbow")
	}
	a.page = pageProfile
	tt.Frame()
	if err := tt.Click("隐藏彩虹主题"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.prefs.RainbowTheme || rainbowOn || ink != themeSkin("", false).ink {
		t.Fatal("the switch hides the theme")
	}
	if !tt.HasText("显示彩虹主题") {
		t.Fatal("and offers to show it again")
	}
}

func TestStarModeOffOpensEverythingAndCountsNothing(t *testing.T) {
	a := learningApp(t)
	a.prefs.StarMode = false
	if !a.modeUnlocked(study.Shadow) || !a.modeUnlocked(study.Dictation) {
		t.Fatal("without star mode every ability is open")
	}
	a.chooseMode(study.Dictation)
	if a.item().Session.Mode != study.Dictation {
		t.Fatal("an ability can be entered at once")
	}
	for _, id := range []string{"a", "b", "c"} {
		a.noteSentence(study.Dictation, id, 100)
	}
	if a.totalStars() != 0 || len(a.earnedOf("learn")) != 0 {
		t.Fatal("nothing is counted")
	}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	a.page = pageHome
	tt.Frame()
	studyClick(t, tt, "生词宝库")
	if !tt.HasText("学习成果") {
		t.Fatal("the outcomes entry is visible without star mode")
	}
	if err := tt.Click("查看详细学习成果"); err != nil || a.page != pageProfile {
		t.Fatalf("the outcomes page opens without star mode: %v, page %d", err, a.page)
	}
	tt.Frame()
	if tt.HasText("生成分享图") || tt.HasText("等级 0") {
		t.Fatal("star rewards and share belong to star mode only")
	}
	for _, text := range []string{"学习天数", "练习句数", "掌握生词", "独立正确率"} {
		if !tt.HasText(text) {
			t.Fatalf("the outcomes page lacks %q", text)
		}
	}
	// Turned on again, the lock is back.
	a.prefs.StarMode = true
	if a.modeUnlocked(study.Dictation) {
		t.Fatal("star mode locks again")
	}
}

func TestStarModeRequiresExplicitOptIn(t *testing.T) {
	a := learningApp(t)
	for _, saved := range []string{`{}`, `{"starMode":true}`, `{"starMode":false}`} {
		if err := a.store.Set(preferencesKey, saved); err != nil {
			t.Fatal(err)
		}
		a.loadPreferences()
		if a.prefs.StarMode || !a.modeUnlocked(study.Dictation) || !a.modeUnlocked(study.Shadow) {
			t.Fatal("new and legacy preferences must open practice without stars")
		}
	}
	a.openSettings(settingsLearn)
	tt := newTester(a, 1340, 900)
	if err := tt.Click("开启积分模式"); err != nil {
		t.Fatal(err)
	}
	a.loadPreferences()
	if !a.prefs.StarMode {
		t.Fatal("explicitly enabled stars must survive preference reload")
	}
}

func TestEntriesUseTheRainbowPalette(t *testing.T) {
	rainbowOn = true
	defer func() { rainbowOn = false }()
	for _, key := range []string{"open-library", "open-collection", "open-profile", "open-settings", "a-key-long-enough-to-overflow-the-hash-many-times-over-and-over"} {
		found := false
		for _, p := range rainbowPastels {
			found = found || tintOf(key) == p
		}
		if !found {
			t.Fatalf("%s is not tinted by the rainbow", key)
		}
	}
	rainbowOn = false
	wasBranded := branded
	defer func() { branded = wasBranded }()
	branded = false
	if tintOf("open-library") != well {
		t.Fatal("the grayscale tints in gray")
	}
	branded = true
	if tintOf("open-library") != accentSoft {
		t.Fatal("a colour theme tints in its accent")
	}
}

func TestColorThemeIsChosenInSettingsAndPersists(t *testing.T) {
	a := learningApp(t)
	a.page = pageSettings
	a.settingsTab = settingsAppearance
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if ink != themeSkin(themeDefault, false).ink || !branded {
		t.Fatal("Earloop's own colours are the default")
	}
	want := themeSkin("nord", false)
	if err := tt.Click("Nord"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if a.prefs.ColorTheme != "nord" || ink != want.ink || canvas != want.canvas {
		t.Fatalf("Nord not applied: %q ink=%v", a.prefs.ColorTheme, ink)
	}
	if err := tt.Click("经典灰阶"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(300 * time.Millisecond)
	if a.prefs.ColorTheme != themeClassic || ink != classicSkin.ink {
		t.Fatal("grayscale not applied")
	}
}

func TestEveryColorThemeKeepsTextReadableInBothAppearances(t *testing.T) {
	if len(colorThemes) < 6 {
		t.Fatalf("expected the grayscale and every classic palette, got %d themes", len(colorThemes))
	}
	for _, theme := range colorThemes {
		for appearance, s := range map[string]skin{"light": theme.light, "dark": theme.dark} {
			for name, pair := range map[string][2]ui.Color{
				"ink on canvas":    {s.ink, s.canvas},
				"ink on surface":   {s.ink, s.surface},
				"muted on canvas":  {s.muted, s.canvas},
				"muted on sidebar": {s.muted, s.sidebarBg},
				"muted on well":    {s.muted, s.well},
				"onInk on ink":     {s.onInk, s.ink},
			} {
				if got := contrastRatio(pair[0], pair[1]); got < 4.5 {
					t.Errorf("%s (%s): %s contrast %.2f < 4.5", theme.name, appearance, name, got)
				}
			}
		}
	}
}

func TestInterfaceFollowsTheSystemAppearance(t *testing.T) {
	a := learningApp(t)
	tt := newTester(a, 1340, 900)
	tt.SetDark(false)
	tt.Frame()
	if a.dark || canvas != themeSkin("", false).canvas {
		t.Fatal("a light system gets the light interface")
	}
	tt.SetDark(true)
	tt.Frame()
	if !a.dark || canvas != themeSkin("", true).canvas || !appDark {
		t.Fatal("a dark system gets the dark interface")
	}
	a.prefs.Appearance = appearanceLight
	tt.Frame()
	if a.dark || canvas != themeSkin("", false).canvas {
		t.Fatal("light can be forced under a dark system")
	}
	a.prefs.Appearance = appearanceDark
	tt.SetDark(false)
	tt.Frame()
	if !a.dark || canvas != themeSkin("", true).canvas {
		t.Fatal("dark can be forced under a light system")
	}
	a.prefs.Appearance = appearanceSystem
	a.prefs.ColorTheme = "nord"
	tt.SetDark(true)
	tt.Frame()
	if ink != themeSkin("nord", true).ink {
		t.Fatal("a palette has its own dark skin")
	}
}
