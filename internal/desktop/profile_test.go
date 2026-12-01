package desktop

import (
	"image/png"
	"os"
	"testing"
	"time"

	"earloop/internal/study"
)

func TestLockedAbilityShowsWhatIsLeftInsteadOfOpening(t *testing.T) {
	a := learningApp(t)
	l := a.openLearning()
	l.record.Length = 100
	l.record.AddWatched(0, 40)
	tt := newTester(a, 1340, 900)
	if err := tt.Click("口语跟读"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.item().Session.Mode != study.Watch {
		t.Fatal("a locked ability must not open")
	}
	for _, text := range []string{"先完成「观看聆听」", "40%"} {
		if !tt.HasText(text) {
			t.Fatalf("the hint lacks %q", text)
		}
	}
	// Dictation waits for shadowing, which is not unlocked either.
	if err := tt.Click("听写练习"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("先完成「口语跟读」") {
		t.Fatal("dictation names the ability before it")
	}
}

func TestEpisodeStarsFollowTheLedger(t *testing.T) {
	a := learningApp(t)
	if _, err := a.store.AwardStar("learn", study.Watch, "2026-11-26"); err != nil {
		t.Fatal(err)
	}
	a.stars = starBook{}
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if earned := a.earnedOf("learn"); !earned[study.Watch] || earned[study.Shadow] || len(earned) != 1 {
		t.Fatalf("earned = %v", earned)
	}
}

func TestMonthWeeksStartOnMonday(t *testing.T) {
	// November 2026 starts on a Sunday and has 30 days: 6 weeks.
	weeks := monthWeeks(time.Date(2026, time.November, 15, 0, 0, 0, 0, time.Local))
	if len(weeks) != 6 {
		t.Fatalf("%d weeks", len(weeks))
	}
	if !weeks[0][5].IsZero() || weeks[0][6].Day() != 1 {
		t.Fatalf("the first is a Sunday: %v", weeks[0])
	}
	if weeks[5][0].Day() != 30 || !weeks[5][1].IsZero() {
		t.Fatalf("the last week: %v", weeks[5])
	}
	// February 2027 is exactly four weeks, from a Monday.
	if got := monthWeeks(time.Date(2027, time.February, 1, 0, 0, 0, 0, time.Local)); len(got) != 4 || got[0][0].Day() != 1 {
		t.Fatalf("february: %d weeks", len(got))
	}
}

func TestProfilePageShowsLevelAndCalendar(t *testing.T) {
	a := learningApp(t)
	today := time.Now().Format(dayFormat)
	for _, mode := range []study.Mode{study.Watch, study.Shadow, study.Dictation} {
		if _, err := a.store.AwardStar("learn", mode, today); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"x", "y"} {
		if _, err := a.store.AwardStar(id, study.Watch, today); err != nil {
			t.Fatal(err)
		}
	}
	a.stars = starBook{}
	a.page = pageHome
	tt := newTester(a, 1340, 900)
	if err := tt.Click("学习星星"); err != nil {
		t.Fatal(err)
	}
	if a.page != pageProfile {
		t.Fatal("the sidebar opens the page of stars")
	}
	for _, text := range []string{"等级 5", "累计 5 颗星星，本月 5 颗。再获得 3 颗星星，点亮下一个月亮。", "生成分享图"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q", text)
		}
	}
	if err := tt.Click("上个月"); err != nil {
		t.Fatal(err)
	}
	if a.shownMonth().Month() == time.Now().Month() {
		t.Fatal("the calendar moves back a month")
	}
}

func TestShareImageIsWrittenAsAPicture(t *testing.T) {
	a := learningApp(t)
	a.dataDir = t.TempDir()
	t.Setenv("HOME", t.TempDir()) // the picture goes to Downloads of the home folder
	if _, err := a.store.AwardStar("learn", study.Watch, time.Now().Format(dayFormat)); err != nil {
		t.Fatal(err)
	}
	a.stars = starBook{}
	data := shareData{total: a.totalStars(), byDay: a.stars.byDay, month: a.shownMonth(), monthStars: 1, today: time.Now()}
	path, err := a.saveShareImage(data)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil || img.Bounds().Dx() != shareWidth*shareScale || img.Bounds().Dy() != shareHeight*shareScale {
		t.Fatalf("picture %v, %v", img.Bounds(), err)
	}
}

func TestPrizeAnimationPlaysUntilItIsClosed(t *testing.T) {
	a := learningApp(t)
	a.egg.start = time.Now()
	tt := newTester(a, 1340, 900)
	tt.Frame()
	if tt.HasText("黄金声环") {
		t.Fatal("the cats fly before the reward shows")
	}
	a.egg.start = time.Now().Add(-time.Duration(nyanDuration(eggDefaultWidth) * float64(time.Second)))
	tt.Frame()
	for _, text := range []string{"黄金声环", "Loop Master"} {
		if !tt.HasText(text) {
			t.Fatalf("the prize lacks %q", text)
		}
	}
	if err := tt.Click("收下"); err != nil {
		t.Fatal(err)
	}
	if !a.egg.start.IsZero() {
		t.Fatal("the prize closes")
	}
}
