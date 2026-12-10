package desktop

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"earloop/internal/progress"
	"github.com/egoist/mygo/ui"
)

// shareBackground is the warm white behind the share picture.
var shareBackground = ui.Hex("#FFFBF2")

// The share picture is a page of its own, drawn only to be saved as a picture:
// the learner's level and a calendar of one month on a warm white ground.
const (
	shareWidth  = 540
	shareHeight = 900
	shareScale  = 2 // pixels per DIP, so the picture is sharp on a phone
)

// shareData is what the share picture shows, copied so that drawing it does
// not depend on the app.
type shareData struct {
	total      int
	byDay      map[string]int
	month      time.Time
	monthStars int
	today      time.Time
}

// shareProgress draws the share picture of the month on the calendar, saves it
// as a PNG in the Downloads folder (or the data folder when there is none) and
// says where it is.
func (a *app) shareProgress() {
	a.loadStars()
	data := shareData{total: a.stars.total, byDay: a.stars.byDay, month: a.shownMonth(), today: time.Now()}
	data.monthStars = a.monthStars(data.month)
	path, err := a.saveShareImage(data)
	if err != nil {
		a.reportError("分享图未能保存：" + err.Error())
		return
	}
	a.profile.shared = path
	a.notice = "分享图已保存到 " + path
	if a.win != nil && runtime.GOOS == "darwin" {
		// Show the picture in Finder, where it can be dragged into a chat.
		_ = exec.Command("open", "-R", path).Start()
	}
}

// saveShareImage renders the share picture and writes it, returning its path.
func (a *app) saveShareImage(data shareData) (string, error) {
	dir := a.shareDir()
	path := filepath.Join(dir, fmt.Sprintf("Earloop-星星-%s.png", data.today.Format("20060102-150405")))
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	if err = png.Encode(f, renderShareImage(data)); err != nil {
		f.Close()
		return "", err
	}
	return path, f.Close()
}

// renderShareImage draws the share picture off screen.
func renderShareImage(data shareData) *image.RGBA {
	// The card has its own light paper, whatever appearance the window wears.
	defer captureSkin()()
	setSkin(classicSkin, false)
	tester := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(appTheme())
		shareCard(c, data)
	}, shareWidth, shareHeight)
	tester.SetScale(shareScale)
	tester.Frame()
	return tester.Image()
}

// shareDir is where share pictures go: Downloads when it exists, else the data
// folder.
func (a *app) shareDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		dir := filepath.Join(home, "Downloads")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return a.dataDir
}

// shareCard is the picture itself.
func shareCard(c *ui.Context, d shareData) {
	rank := progress.RankOf(d.total)
	ui.Column(c).Fill().Background(shareBackground).TextColor(ink).Padding(40).Gap(space5).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
			brandIcon(c, 26, d.total >= progress.LoopLevel)
			ui.Text(c, "Earloop").FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, "Earloop")).Bold().TextColor(ink)
		})
		ui.Column(c).Gap(space2).AlignItems(ui.Center).Padding(space5, 0, 0, 0).Children(func() {
			ui.Text(c, fmt.Sprintf("Lv.%d", progress.Level(d.total))).FontSize(64).Bold().TextColor(shareLevelColor(rank))
			ui.Row(c).Gap(space1).AlignItems(ui.Center).Children(func() { rankRow(c, d.total, 36) })
			ui.Text(c, fmt.Sprintf("累计 %d 颗星星 · 本月 %d 颗", d.total, d.monthStars)).FontSize(fontTitle).TextColor(muted)
		})
		ui.Text(c, fmt.Sprintf("%d 年 %d 月", d.month.Year(), int(d.month.Month()))).FontSize(fontTitle).Bold().TextColor(ink)
		calendarGrid(c, d.month, d.byDay)
		ui.Box(c).Grow(1)
		ui.Text(c, "看完 · 跟读 · 听写，每天一点点").FontSize(fontBody).TextColor(muted)
		ui.Text(c, d.today.Format(dayFormat)).FontSize(fontCaption).TextColor(muted)
	})
}

// shareLevelColor is the colour of the level on the picture: the colour of the
// greatest symbol the learner has.
func shareLevelColor(r progress.Rank) ui.Color {
	switch {
	case r.Loops > 0:
		return loopGold
	case r.Suns > 0:
		return sunOrange
	case r.Moons > 0:
		return moonBlue
	}
	return starGold
}
