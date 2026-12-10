package desktop

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// The stage of an audio episode is a vinyl record on the page itself, with no
// box around it: the episode's cover is the label, and the record turns while
// the sound plays and stays where it stopped when it is paused.
//
// MyGo checked (v0.10.0): `Image` and `Icon` show a picture and `Spinner` a
// wait, but none of them is a turning record; `Loop` and `AnimatePose` cannot
// hold their angle at a pause. The record is therefore the face (tier 1 of
// mygo-drawing) of a `ButtonBase` that keeps the click, label and focus, and
// its `Draw` only paints from values the view hands it.

const (
	// vinylSize is the record's diameter at its largest, as large as the cover
	// it replaces. A window too short for it gets a smaller record (see
	// vinylDiameter).
	vinylSize float32 = 176
	// vinylMinSize is the smallest record the study page draws: under it the
	// cover on the label is no longer recognisable.
	vinylMinSize float32 = 96
	// vinylWidthRatio and vinylHeightRatio give the drawing's box from the
	// diameter: the record, the halo around it and, above it, the room the
	// tonearm swings in.
	vinylWidthRatio  float32 = 1.12
	vinylHeightRatio float32 = 1.38
	// vinylWidth and vinylHeight are that box at the full size.
	vinylWidth  = vinylSize * vinylWidthRatio
	vinylHeight = vinylSize * vinylHeightRatio
	// vinylTurn is the time one turn takes; a real record turns far faster,
	// but a turn every few seconds reads as calm rather than as a spinner.
	vinylTurn = 12 * time.Second
	// vinylSwing is the time the tonearm takes to lower or lift.
	vinylSwing = 450 * time.Millisecond
	// vinylLabel is the label's diameter as a fraction of the record's.
	vinylLabel float32 = 0.68
	// vinylArmUp is the tonearm's angle, in degrees counterclockwise, when it
	// is lifted off the record at a pause; lowered, at play, it is 0.
	vinylArmUp float32 = -38
)

// vinylGrooves are the diameters of the grooves, as fractions of the record's.
var vinylGrooves = [...]float32{0.74, 0.80, 0.86, 0.92, 0.97}

// vinylSpin is where the record's turn and the tonearm stand. It changes in
// the view only when the playing state flips, so that both are continuous.
type vinylSpin struct {
	angle    float64   // the record's degrees at since
	since    time.Time // when the record last started or stopped
	spinning bool

	armFrom  float32       // the tonearm's angle when it last started to move
	armSince time.Time     // when it started
	armSwing time.Duration // how long it takes; 0 where motion is reduced
	armDown  bool          // it rests on the record
}

// set moves the record and the tonearm to a new state at now, keeping the
// angles they reached. Without animate the record stays still and the arm
// jumps.
func (v *vinylSpin) set(now time.Time, playing, animate bool) {
	if spinning := playing && animate; spinning != v.spinning {
		v.angle, v.since, v.spinning = float64(v.at(now)), now, spinning
	}
	if playing != v.armDown {
		v.armFrom, v.armSince, v.armDown = v.armAt(now), now, playing
	}
	v.armSwing = 0
	if animate {
		v.armSwing = vinylSwing
	}
}

// at is the record's angle in degrees, in [0, 360), at the time now.
func (v vinylSpin) at(now time.Time) float32 {
	angle := v.angle
	if v.spinning {
		angle += 360 * float64(now.Sub(v.since)) / float64(vinylTurn)
	}
	return float32(math.Mod(angle, 360))
}

// armAt is the tonearm's angle at the time now: 0 on the record, vinylArmUp
// lifted, and between them while it swings.
func (v vinylSpin) armAt(now time.Time) float32 {
	target := vinylArmUp
	if v.armDown {
		target = 0
	}
	if !v.armMoving(now) {
		return target
	}
	t := float32(now.Sub(v.armSince)) / float32(v.armSwing)
	return v.armFrom + (target-v.armFrom)*ui.EaseInOut(t)
}

// armMoving reports whether the tonearm is still on its way at now.
func (v vinylSpin) armMoving(now time.Time) bool {
	return v.armSwing > 0 && now.Sub(v.armSince) < v.armSwing
}

// vinylStage reports whether the stage shows the record: the media is usable
// and has no picture and owes none: a video whose picture is still arriving, or
// failed, shows its poster. A lesson of
// the course has its illustrations.
func (a *app) vinylStage() bool {
	if a.media != mediaUsable {
		return false
	}
	ep := a.item().Episode
	if episodeHasVideo(ep) || a.player != nil && a.player.Video() != nil {
		return false
	}
	_, owed := a.videoOwed(ep)
	return !owed && !a.hasIllustration(ep)
}

// audioStatusRoom is the height the record's budget keeps for its status line
// (a failure, a conversion, a download), which is always one line, so that a
// status arriving still leaves the task its room.
const audioStatusRoom = space3 + 16

// vinylDiameter is the record's diameter in a window of this height: the
// largest one that, with its padding and the status line, fits in the height
// the stage may take (stageMaxHeight). A short window therefore shrinks the
// record before it takes room from the seek row, the toolbar or the task.
func vinylDiameter(window float32) float32 {
	room := stageMaxHeight(window) - 2*space2 - audioStatusRoom
	return min(max(room/vinylHeightRatio, vinylMinSize), vinylSize)
}

// vinylBox is the size of the drawing of a record d across.
func vinylBox(d float32) (w, h float32) { return d * vinylWidthRatio, d * vinylHeightRatio }

// vinylFit is the diameter of the record that a drawing box r holds.
func vinylFit(r ui.Rect) float32 { return min(r.W/vinylWidthRatio, r.H/vinylHeightRatio) }

// audioStage is the record d across, with what the learner needs to know about
// the sound below it. On the study page the record plays and pauses the sound.
func (a *app) audioStage(c *ui.Context, d float32) {
	p := a.player
	ready, playing := p != nil && p.Ready(), p != nil && p.Playing()
	a.vinyl.set(c.Now(), playing, !c.Preferences().ReduceMotion)
	ui.Column(c.Key("audio-stage")).AlignItems(ui.Center).Gap(space3).Children(func() {
		a.vinylRecord(c, ready, playing, d)
		a.audioStatus(c)
	})
}

// vinylRecord draws the record d across; it is a button on the study page.
func (a *app) vinylRecord(c *ui.Context, ready, playing bool, d float32) {
	spin := a.vinyl
	cover := a.thumbImage(a.episodeThumb(a.item().Episode))
	face := func(p *ui.Painter, r ui.Rect) {
		now := p.Now()
		if spin.spinning || spin.armMoving(now) {
			p.AnimationFrame()
		}
		paintVinyl(p, r, cover, spin.at(now), spin.armAt(now))
	}
	w, h := vinylBox(d)
	if a.page != pageStudy {
		ui.Box(c.Key("vinyl")).Size(w, h).Draw(face)
		return
	}
	label := "点击音频播放"
	if playing {
		label = "点击音频暂停"
	}
	ui.ButtonBase(c.Key("stage-audio-play")).Size(w, h).Radius(radiusCard).Label(label).Disabled(!ready).Draw(face).OnClick(a.togglePlay)
}

// compactDisc is the diameter of the small record that stands in the header of
// the practice modes, where the task, not the record, is the centre of the page.
const (
	compactDisc    float32 = 56
	compactDiscBox         = compactDisc * 1.12
)

// compactAudioHeader is the media header of an audio episode in the practice
// modes: a small record that still turns while the sound plays and plays and
// pauses it, and beside it where the learner is and why there is no sound
// yet. It takes a sixth of the height the full record does, so that the answer,
// the feedback and the recording are in the middle of the page.
func (a *app) compactAudioHeader(c *ui.Context) {
	p := a.player
	ready, playing := p != nil && p.Ready(), p != nil && p.Playing()
	a.vinyl.set(c.Now(), playing, !c.Preferences().ReduceMotion)
	ui.Row(c.Key("audio-stage")).AlignItems(ui.Center).Gap(space3).Children(func() {
		spin := a.vinyl
		cover := a.thumbImage(a.episodeThumb(a.item().Episode))
		face := func(p *ui.Painter, r ui.Rect) {
			now := p.Now()
			if spin.spinning {
				p.AnimationFrame()
			}
			paintRecord(p, ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, compactDisc, cover, spin.at(now))
		}
		label := "点击音频播放"
		if playing {
			label = "点击音频暂停"
		}
		ui.ButtonBase(c.Key("stage-audio-play")).Size(compactDiscBox, compactDiscBox).Radius(compactDiscBox / 2).Label(label).Disabled(!ready).Draw(face).OnClick(a.togglePlay)
		ui.Column(c).Gap(2).Children(func() {
			ui.Text(c, a.practicePositionLabel()).FontSize(fontTitle).Bold().SingleLine()
			a.audioStatus(c)
		})
	})
}

// audioStatus is the one line under the record that says why there is no
// sound yet: a failure, a conversion, or a picture still downloading.
func (a *app) audioStatus(c *ui.Context) {
	p := a.player
	switch {
	case p != nil && p.Err() != nil:
		// One line, whatever the message: the room under the record is
		// budgeted for it (audioStatusRoom), and the full text is the tooltip.
		note(c, p.Err().Error()).SingleLine().TextAlign(ui.Center).Tooltip(p.Err().Error())
	case p != nil && !p.Ready():
		ui.Spinner(c)
	case p == nil && a.converting == a.item().Episode.ID:
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
			ui.Spinner(c)
			caption(c, "正在转换音频格式，完成后即可播放…")
		})
	default:
		if status := a.pictures.status[a.item().Episode.ID]; status != "" {
			caption(c, status).SingleLine()
		}
	}
}

// vinylCenter is the middle of the record inside the drawing's box r, and
// pivot the tonearm's axis, above it on the same vertical line.
func vinylCenter(r ui.Rect) (center, pivot ui.Point) {
	d := vinylFit(r)
	pivot = ui.Point{X: r.X + r.W/2, Y: r.Y + d*0.06}
	return ui.Point{X: pivot.X, Y: pivot.Y + d*0.28 + d/2}, pivot
}

// paintVinyl draws the record inside r at the given angle, with the tonearm
// at arm degrees: the disc, its grooves and the label turn together, the
// gleam across them stays put, and the tonearm is over all of it.
func paintVinyl(p *ui.Painter, r ui.Rect, cover *ui.Bitmap, angle, arm float32) {
	center, pivot := vinylCenter(r)
	d := vinylFit(r)
	paintRecord(p, center, d, cover, angle)
	paintTonearm(p, pivot, d, arm)
}

// paintRecord draws the disc alone, d across, centred on center, at the given
// angle: its halo and shadow, the grooves and the label that turn together,
// and the gleam across them, which stays put.
func paintRecord(p *ui.Painter, center ui.Point, d float32, cover *ui.Bitmap, angle float32) {
	circle := func(at ui.Point, diameter float32) ui.Rect {
		return ui.Rect{X: at.X - diameter/2, Y: at.Y - diameter/2, W: diameter, H: diameter}
	}
	halo, disc := circle(center, d*1.08), circle(center, d)
	p.Fill(halo, withAlpha(ink, .08), halo.W/2)
	p.Shadow(disc, d/2, 0, 4, 14, 0, shadowOf(.22))
	// Vinyl is black whatever the theme: a black that shows the page through.
	p.Fill(disc, ui.RGBA(0, 0, 0, .9), d/2)
	p.Transform(ui.Rotation(angle), center.X, center.Y, func() {
		for _, f := range vinylGrooves {
			p.Stroke(circle(center, d*f), ui.RGBA(255, 255, 255, .06), d*f/2, 1)
		}
		label := circle(center, d*vinylLabel)
		p.Clip(label, label.W/2, func() {
			if cover != nil {
				p.Image(cover, label, ui.Cover)
				return
			}
			p.Fill(label, accent, label.W/2)
			p.Icon(icons["headphones"], circle(center, label.W*0.4), onAccent)
		})
	})
	gleam, clear := ui.RGBA(255, 255, 255, .10), ui.RGBA(255, 255, 255, 0)
	p.FillConicGradient(disc, ui.ConicGradient{Stops: []ui.GradientStop{
		{Color: clear, At: 0}, {Color: gleam, At: .08}, {Color: clear, At: .16},
		{Color: clear, At: .5}, {Color: gleam, At: .58}, {Color: clear, At: .66},
		{Color: clear, At: 1},
	}, Angle: 20}, d/2)
}

// paintTonearm draws the arm about its pivot, for a record d across, turned
// arm degrees counterclockwise from the pose that rests on the record.
func paintTonearm(p *ui.Painter, pivot ui.Point, d, arm float32) {
	at := func(x, y float32) (float32, float32) { return pivot.X + x*d, pivot.Y + y*d }
	p.Transform(ui.Rotation(arm), pivot.X, pivot.Y, func() {
		var path ui.Path
		path.MoveTo(pivot.X, pivot.Y)
		c1x, c1y := at(.012, .12)
		c2x, c2y := at(.06, .24)
		ex, ey := at(.19, .385)
		path.CubeTo(c1x, c1y, c2x, c2y, ex, ey)
		tx, ty := at(.25, .445)
		path.LineTo(tx, ty)
		p.StrokePath(&path, d*0.024, ink)
		// The head sits along the last stretch of the arm, which runs 46
		// degrees from straight down.
		p.Transform(ui.Rotation(-46), tx, ty, func() {
			head := ui.Rect{X: tx - d*0.03, Y: ty - d*0.01, W: d * 0.06, H: d * 0.085}
			p.Fill(head, ink, 3)
		})
		cap := ui.Rect{X: pivot.X - d*0.03, Y: pivot.Y - d*0.03, W: d * 0.06, H: d * 0.06}
		p.Fill(cap, ink, cap.W/2)
	})
	pin := ui.Rect{X: pivot.X - d*0.012, Y: pivot.Y - d*0.012, W: d * 0.024, H: d * 0.024}
	p.Fill(pin, canvas, pin.W/2)
}
