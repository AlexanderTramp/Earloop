package desktop

import (
	"fmt"
	"math"
	"time"

	"earloop/internal/progress"
	"github.com/egoist/mygo/ui"
)

// eggState is the prize animation of the Golden Loop: it plays from start until
// the learner closes it.
type eggState struct {
	start time.Time
}

const (
	eggFrame = 33 * time.Millisecond // one frame of the animation
	// The window's size before the first frame has measured it.
	eggDefaultWidth, eggDefaultHeight = 1340, 900
)

// eggOverlay plays the prize over the whole window: cats fly across with
// rainbows behind them first; when they are gone the Golden Loop is shown as
// the reward.
func (a *app) eggOverlay(c *ui.Context) {
	if a.egg.start.IsZero() {
		return
	}
	t := time.Since(a.egg.start).Seconds()
	c.After(eggFrame)
	ui.Overlay(c, func() {
		backdrop := ui.Box(c.Key("egg")).Absolute().Left(0).Right(0).Top(0).Bottom(0).Background(withAlpha(canvas, .94)).Clip()
		width, height := backdrop.Bounds().W, backdrop.Bounds().H
		if width <= 0 || height <= 0 {
			width, height = eggDefaultWidth, eggDefaultHeight
		}
		backdrop.Children(func() {
			if t < nyanDuration(width) {
				for i := range nyanCats {
					nyanCat(c, i, t, height)
				}
				return
			}
			t -= nyanDuration(width)
			eggLayer(c, "egg-message").Children(func() { a.eggCard(c, t) })
		})
	})
}

// eggLayer is a box over the whole window that centers what is in it.
func eggLayer(c *ui.Context, key string) ui.Element {
	return ui.Box(c.Key(key)).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center()
}

// eggCard is the message in the middle: the Golden Loop, its name and the way
// to close it.
func (a *app) eggCard(c *ui.Context, t float64) {
	// The loop breathes: it swells and settles about once in two seconds.
	size := float32(88 + 8*math.Sin(t*math.Pi))
	ui.Column(c.Key("egg-card")).Gap(space3).AlignItems(ui.Center).Children(func() {
		symbolIcon(c, symbolLoop, styleColor, size)
		ui.Text(c, "黄金声环").FontSize(fontDisplay).Bold().TextColor(ink)
		ui.Text(c, "Loop Master").FontSize(fontTitle).Bold().TextColor(loopGold)
		ui.Text(c, fmt.Sprintf("你已点亮 %d 颗星星，听见了自己的回响。", max(a.totalStars(), progress.LoopLevel))).FontSize(fontBody).TextColor(muted)
		ui.Box(c).Height(space3)
		if button(c, "egg-close", "收下", "", primaryButton).Clicked() {
			a.egg.start = time.Time{}
		}
	})
}
