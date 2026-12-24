package desktop

import (
	"fmt"
	"math"
	"strings"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// Sizes of the review workspace, from the review layout: the media card is
// 434 × 538 in the default window and 360 × 454 in the minimum window, with
// the task column beside it (68 / 48 apart). The workspace is capped at the
// wider design's 1116 and centred, so the larger window keeps its air.
const (
	reviewMediaWidth     float32 = 434
	reviewMediaHeight    float32 = 538
	reviewMediaWidthMin  float32 = 360
	reviewMediaHeightMin float32 = 454
	reviewGap            float32 = 68
	reviewGapMin         float32 = 48
	reviewWorkspaceMax   float32 = 1116
	reviewRadius         float32 = 20
	reviewCoverSide              = 1024
)

type reviewSegmentState int

const (
	reviewSegmentPending reviewSegmentState = iota
	reviewSegmentCurrent
	reviewSegmentDone
)

// reviewSegments is the segmented progress shown at the head of a round: the
// answered units are filled, the current unanswered unit is hollow, and the
// rest wait on the quiet track.
func reviewSegments(done, total int) []reviewSegmentState {
	if total < 0 {
		total = 0
	}
	out := make([]reviewSegmentState, total)
	for i := range out {
		switch {
		case i < done:
			out[i] = reviewSegmentDone
		case i == done:
			out[i] = reviewSegmentCurrent
		default:
			out[i] = reviewSegmentPending
		}
	}
	return out
}

type reviewHeaderSpec struct {
	heading       string
	position      string
	done, total   int
	backLabel     string
	autoFocusBack bool
	onBack        func()
}

// reviewBackButton is the review page's way back: a quiet gray button with a
// chevron and what it returns to, never an outlined icon square.
func reviewBackButton(c *ui.Context, key, label string) ui.Element {
	rad := radiusControl
	bg := well
	if vibrantOn {
		rad = 999
		bg = surface
	}
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(heightLarge).Padding(0, space4).Gap(space2).Radius(rad).Background(bg).TextColor(ink).FontSize(fontBody).FontWeight(600).Shrink(0).Transition(colorTransition)
	if vibrantOn {
		b.Border(1, vibrantBorder()).Shadow(0, 2, 0, 0, vibrantBorder())
		pressFeedback(b, b.Pressed())
	}
	if b.Hovered() {
		b.Background(pressed)
	}
	if b.Pressed() {
		b.Background(mix(pressed, ink, .08))
	}
	b.Tooltip(label)
	b.Children(func() {
		icon(c, "back", 16)
		ui.Text(c, label).SingleLine()
	})
	return b
}

// reviewHeader is the band above the two columns: the way back, the round's
// name, the segmented progress and where the learner is.
func (a *app) reviewHeader(c *ui.Context, spec reviewHeaderSpec) {
	sizes := reviewSizes(c)
	progress := 0.0
	if spec.total > 0 {
		progress = math.Min(math.Max(float64(spec.done)/float64(spec.total), 0), 1)
	}
	WindowChrome(c.Key("review-header"), reviewChrome, func() {
		var right func()
		if spec.position != "" {
			right = func() {
				ui.Text(c, spec.position).FontSize(sizes.count).Bold().TextColor(ink).SingleLine()
			}
		}
		subpageHeaderRow(c, "review-header-row", func() {
			backKey := "review-leave"
			if spec.autoFocusBack {
				// A new identity on the result screen, so the back action gets
				// the focus when it appears.
				backKey = "review-leave-done"
			}
			back := reviewBackButton(c, backKey, spec.backLabel)
			if spec.autoFocusBack {
				back = back.AutoFocus()
			}
			if spec.onBack != nil {
				back.OnClick(spec.onBack)
			}
			ui.Text(c, spec.heading).FontSize(fontHeading).Bold().SingleLine()
		}, func() {
			ui.Row(c.Key("review-progress")).AlignItems(ui.Center).Gap(space3).Children(func() {
				// The visual segments carry the progress; this element keeps its
				// exact fraction for assistive technology and the keyboard.
				ui.Progress(c, progress).Label("本轮进度").Width(1).Height(1).Opacity(0)
				ui.Row(c.Key("review-progress-segments")).AlignItems(ui.Center).Gap(6).Children(func() {
					states := reviewSegments(spec.done, spec.total)
					segW := reviewSegmentWidth(spec.total)
					segH := float32(6)
					segR := float32(3)
					if vibrantOn {
						segH = 12
						segR = 999
					}
					for i, state := range states {
						seg := ui.Box(c.Key(fmt.Sprintf("segment-%d", i))).Width(segW).Height(segH).Radius(segR)
						switch state {
						case reviewSegmentDone:
							if vibrantOn {
								seg.LinearGradient(vibrantPrimaryGrad(90))
							} else {
								seg.Background(accent)
							}
						case reviewSegmentCurrent:
							if vibrantOn {
								seg.Background(accentSoft).Border(2, accent)
							} else {
								seg.Background(canvas).Border(1.5, accent)
							}
						default:
							seg.Background(pressed)
						}
					}
				})
			})
		}, right)
	})
}

// reviewSegmentWidth keeps the strip at the design's width: 30 DIP boxes for
// a round of five, narrower ones for a longer word round.
func reviewSegmentWidth(total int) float32 {
	if total <= 0 {
		return 30
	}
	const gap float32 = 6
	if total <= 5 {
		return 30
	}
	const target float32 = 190
	w := (target - float32(total-1)*gap) / float32(total)
	return max(6, w)
}

// reviewShell lays out the review page: the header, the hairline and the two
// columns (the dark media card and the task column). The task column takes
// the media card's height so its action row stays fixed at the foot while
// only the task body scrolls.
func (a *app) reviewShell(c *ui.Context, spec reviewHeaderSpec, media func(width, height float32), task func(width, height float32, compact bool)) {
	winW, winH := c.Size()
	compact := winW < 1280
	mediaW := float32(reviewMediaWidth)
	mediaH := float32(reviewMediaHeight)
	gap := float32(reviewGap)
	if compact {
		mediaW, mediaH, gap = reviewMediaWidthMin, reviewMediaHeightMin, reviewGapMin
	}
	side := a.sidebarSpan()
	if vibrantOn {
		side = 0
	}
	room := winW - side - 2*space5
	if room < mediaW+gap+260 {
		mediaW = max(240, room-gap-260)
	}
	if maxH := winH - 260; mediaH > maxH {
		mediaH = max(300, maxH)
	}
	topPad := float32(0)
	if vibrantOn {
		topPad = a.detailMetrics(c).topPad
	}
	ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
		ui.Column(c.Key("review-page")).FillWidth().MaxWidth(reviewWorkspaceMax).Padding(topPad, 0, 0, 0).Children(func() {
			a.reviewHeader(c, spec)
			ui.Box(c.Key("review-rule")).FillWidth().Height(1).Shrink(0).Background(line).Margin(space4, 0, 0, 0)
			ui.Row(c.Key("review-body")).FillWidth().Gap(gap).AlignItems(ui.Start).Margin(space5+space4, 0, 0, 0).Children(func() {
				media(mediaW, mediaH)
				taskCol := ui.Column(c.Key("review-task-column")).Grow(1).MinWidth(0).Height(mediaH)
				if vibrantOn {
					taskCol.Padding(24).Radius(26)
					softCard(taskCol)
				}
				taskCol.Children(func() {
					task(mediaW, mediaH, compact)
				})
			})
		})
	})
}

// reviewTaskBody is the scrollable top part of the task column; the action
// row below it stays fixed so a long prompt or result never pushes the main
// action out of view.
func reviewTaskBody(c *ui.Context, key string, body func()) {
	ui.Scroll(c.Key(key)).Grow(1).FillWidth().Children(func() {
		ui.Column(c.Key("review-task")).FillWidth().Padding(space3, space2, space3, 0).Children(body)
	})
}

func reviewActions(c *ui.Context, actions func()) {
	ui.Row(c.Key("review-actions")).FillWidth().Gap(space2).AlignItems(ui.Center).Wrap().Margin(0, 0, space4, 0).Children(actions)
}

// reviewMediaSpec describes one dark media card of a review round: its
// picture or video, the real source and range, the title and the real
// playback controls at its foot.
type reviewMediaSpec struct {
	width, height float32
	icon          string
	ep            *study.Episode
	video         *ui.VideoPlayer
	hidePicture   bool
	source        string
	title         string
	span          string
	controls      func()
}

// reviewMediaCard draws the dark card: the cover, video or a neutral tile on
// top, and the source, real time range, title and playback controls on the
// dark foot.
func (a *app) reviewMediaCard(c *ui.Context, spec reviewMediaSpec) {
	th := reviewColours()
	visualH := spec.height * .62
	rad := reviewRadius
	if vibrantOn {
		rad = 24
	}
	card := ui.Column(c.Key("review-media")).Width(spec.width).Height(spec.height).Shrink(0).Radius(rad).Background(th.media).Clip()
	if vibrantOn {
		card.LinearGradient(ui.LinearGradient{
			Angle: 150,
			Stops: []ui.GradientStop{
				{Color: ui.Hex("#1B1045"), At: 0},
				{Color: ui.Hex("#2B1868"), At: 1},
			},
		}).Shadow(0, 18, 42, 0, withAlpha(ui.Hex("#4C1D95"), .24))
	} else if !appDark {
		card.Shadow(0, 1, 2, 0, shadowOf(.05)).Shadow(0, 8, 24, 0, shadowOf(.05))
	}
	card.Children(func() {
		if spec.hidePicture && spec.video != nil {
			coveredVideo(c, spec.video, "复习原声")
		}
		visual := ui.Box(c.Key("review-media-visual")).FillWidth().Height(visualH).Shrink(0).Background(th.mediaTile).Clip()
		switch {
		case spec.video != nil && !spec.hidePicture:
			visual.Children(func() {
				videoPicture(c, spec.video, "复习原声")
			})
		case spec.ep != nil && !spec.hidePicture:
			if bmp := a.thumbImageAt(a.episodeThumb(*spec.ep), reviewCoverSide); bmp != nil {
				fit := ui.Cover
				if w, h := bmp.Size(); w > 0 && h > 0 && float32(w)/float32(h) <= 1.25 {
					// Cover art with lettering is shown whole, never cropped.
					fit = ui.Contain
				}
				visual.Background(th.media)
				visual.Children(func() {
					ui.Image(c, bmp).Fill().Fit(fit)
				})
			} else {
				visual.Center().Children(func() {
					ui.Icon(c, icons[reviewIconName(spec.icon)]).Size(32, 32).TextColor(th.muted)
				})
			}
		default:
			visual.Center().Children(func() {
				ui.Icon(c, icons[reviewIconName(spec.icon)]).Size(32, 32).TextColor(th.muted)
			})
		}
		ui.Column(c.Key("review-media-info")).FillWidth().Grow(1).Padding(space4, space5, space5, space5).Children(func() {
			ui.Row(c.Key("review-media-meta")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				if spec.source != "" {
					ui.Text(c, spec.source).FontSize(fontSmall).TextColor(th.muted).Grow(1).SingleLine()
				} else {
					ui.Box(c).Grow(1)
				}
				if spec.span != "" {
					if vibrantOn {
						ui.Row(c).Padding(3, 10).Radius(999).Background(withAlpha(ui.Hex("#FFFFFF"), .14)).Shrink(0).Children(func() {
							ui.Text(c, spec.span).FontSize(11).Bold().TextColor(ui.Hex("#FEF08A")).SingleLine()
						})
					} else {
						ui.Text(c, spec.span).FontSize(fontSmall).TextColor(th.muted).Shrink(0).SingleLine()
					}
				}
			})
			if spec.title != "" {
				ui.Text(c, spec.title).FillWidth().FontSize(20).Bold().TextColor(th.text).LineHeight(1.25).MaxLines(2).Margin(space1, 0, 0, 0)
			}
			ui.Box(c).Grow(1)
			if spec.controls != nil {
				ui.Row(c.Key("review-media-controls")).FillWidth().Gap(space2).AlignItems(ui.Center).Wrap().Children(spec.controls)
			}
		})
	})
}

func reviewIconName(name string) string {
	if name == "" {
		return "headphones"
	}
	if _, ok := icons[name]; !ok {
		return "headphones"
	}
	return name
}

// reviewMediaButton is a quiet dark button on the media card.
func reviewMediaButton(c *ui.Context, key, label, iconName string, disabled bool, click func()) ui.Element {
	if vibrantOn {
		b := ui.ButtonBase(c.Key(key)).Label(label).Height(38).Padding(0, 16).Gap(space2).Radius(999).FontSize(13).Bold().Transition(colorTransition)
		if key == "review-listen" {
			b.LinearGradient(vibrantPrimaryGrad(135)).TextColor(ui.Hex("#FFFFFF")).Shadow(0, 4, 14, 0, withAlpha(vibrantRose, .34))
		} else {
			b.Background(withAlpha(ui.Hex("#FFFFFF"), .14)).Border(1, withAlpha(ui.Hex("#FFFFFF"), .20)).TextColor(ui.Hex("#FFFFFF"))
			if b.Hovered() && !disabled {
				b.Background(withAlpha(ui.Hex("#FFFFFF"), .22))
			}
		}
		if disabled {
			b.Disabled(true).Opacity(.55)
		}
		pressFeedback(b, b.Pressed())
		b.Children(func() {
			if iconName != "" {
				ui.Icon(c, icons[iconName]).Size(14, 14).TextColor(ui.Hex("#FFFFFF"))
			}
			ui.Text(c, label).TextColor(ui.Hex("#FFFFFF")).SingleLine()
		})
		if click != nil {
			b.OnClick(click)
		}
		return b
	}
	th := reviewColours()
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(heightLarge).Padding(0, space3).Gap(space2).Radius(radiusControl).Background(th.button).TextColor(th.text).FontSize(fontSmall).Transition(colorTransition)
	if disabled {
		b.Disabled(true).TextColor(th.muted)
	} else {
		if b.Hovered() {
			b.Background(th.buttonHover)
		}
		if b.Pressed() {
			b.Background(th.buttonPressed)
		}
	}
	b.Children(func() {
		if iconName != "" {
			icon(c, iconName, 15)
		}
		ui.Text(c, label).SingleLine()
	})
	if click != nil {
		b.OnClick(click)
	}
	return b
}

// reviewMediaIconButton is the square transport control on the dark card,
// such as pause beside the sentence's play button.
func reviewMediaIconButton(c *ui.Context, key, label, iconName string, disabled bool, click func()) ui.Element {
	if vibrantOn {
		b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Size(38, 38).Radius(999).
			Background(withAlpha(ui.Hex("#FFFFFF"), .14)).Border(1, withAlpha(ui.Hex("#FFFFFF"), .20)).
			TextColor(ui.Hex("#FFFFFF")).Transition(colorTransition)
		if disabled {
			b.Disabled(true).Opacity(.45)
		} else if b.Hovered() {
			b.Background(withAlpha(ui.Hex("#FFFFFF"), .24))
		}
		pressFeedback(b, b.Pressed())
		b.Children(func() { ui.Icon(c, icons[iconName]).Size(15, 15).TextColor(ui.Hex("#FFFFFF")) })
		if click != nil {
			b.OnClick(click)
		}
		return b
	}
	th := reviewColours()
	b := ui.ButtonBase(c.Key(key)).Label(label).Size(heightLarge, heightLarge).Radius(radiusControl).Background(th.button).TextColor(th.text).Transition(colorTransition)
	if disabled {
		b.Disabled(true).TextColor(th.muted)
	} else {
		if b.Hovered() {
			b.Background(th.buttonHover)
		}
		if b.Pressed() {
			b.Background(th.buttonPressed)
		}
	}
	b.Tooltip(label)
	b.Children(func() { icon(c, iconName, 16) })
	if click != nil {
		b.OnClick(click)
	}
	return b
}

// reviewMediaAnswerButton is the dark card's audio button for a word or its
// example: it shows 准备中 while loading and 停止 while playing in the same
// fixed box, as the app's other answer buttons do.
func (a *app) reviewMediaAnswerButton(c *ui.Context, key, label, iconName, busyLabel string, busy bool, click func()) ui.Element {
	th := reviewColours()
	b := ui.ButtonBase(c.Key(key)).Height(heightLarge).Width(96).Padding(0, space3).Gap(space2).Radius(radiusControl).Background(th.button).TextColor(th.text).FontSize(fontSmall).Center().Transition(colorTransition)
	if busy {
		b.Label(busyLabel).Disabled(true)
		b.Children(func() {
			ui.Spinner(c).TextColor(th.text)
			ui.Text(c, busyLabel).SingleLine()
		})
		return b
	}
	if b.Hovered() {
		b.Background(th.buttonHover)
	}
	if b.Pressed() {
		b.Background(th.buttonPressed)
	}
	b.Label(label)
	b.Children(func() {
		icon(c, iconName, 15)
		ui.Text(c, label).SingleLine()
	})
	if click != nil {
		b.OnClick(click)
	}
	return b
}

// reviewRingCard is the finished round's dark card: a segmented ring showing
// how much of the round is done, with the round's count and 本轮完成 at its
// centre.
func reviewRingCard(c *ui.Context, width, height float32, done, total int) {
	th := reviewColours()
	sizes := reviewSizes(c)
	card := ui.Column(c.Key("review-media")).Width(width).Height(height).Shrink(0).Radius(reviewRadius).Background(th.media).Center().Clip()
	if !appDark {
		card.Shadow(0, 1, 2, 0, shadowOf(.05)).Shadow(0, 8, 24, 0, shadowOf(.05))
	}
	ring := width * .68
	card.Children(func() {
		ui.Column(c.Key("review-ring")).Size(ring, ring).AlignItems(ui.Center).Justify(ui.Center).Gap(space1).
			Draw(func(p *ui.Painter, r ui.Rect) {
				paintReviewRing(p, r, th, done, total)
			}).Children(func() {
			ui.Icon(c, icons["check"]).Size(24, 24).TextColor(th.accentOnMedia)
			ui.Text(c, fmt.Sprintf("%d / %d", done, total)).FontSize(sizes.word * .88).Bold().TextColor(th.text).SingleLine()
			ui.Text(c, "本轮完成").FontSize(fontTitle).Bold().TextColor(th.text).SingleLine()
		})
	})
}

// paintReviewRing paints one group of radial ticks per unit of the round,
// the answered part in the accent and the rest on a quiet track. It only
// paints.
func paintReviewRing(p *ui.Painter, r ui.Rect, th reviewTheme, done, total int) {
	if total <= 0 {
		return
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	outer := min(r.W, r.H)/2 - 2
	inner := outer * .80
	groups := total
	if groups > 12 {
		groups = 12
	}
	// Keep about sixty ticks around the ring whatever the round's length;
	// each unit of the round is one group of ticks with a small gap after it.
	ticksPerGroup := max(6, int(math.Round(60/float64(groups))))
	if groups == 1 {
		ticksPerGroup = 60
	}
	totalTicks := groups * ticksPerGroup
	filled := float64(done) / float64(total) * float64(totalTicks)
	gap := float32(0)
	if groups > 1 {
		gap = 7.5 / float32(groups)
	}
	span := 360/float32(groups) - gap
	track := withAlpha(th.muted, .22)
	var filledPath, trackPath ui.Path
	filledPath.Cap(ui.RoundCap)
	trackPath.Cap(ui.RoundCap)
	hasFilled, hasTrack := false, false
	idx := 0
	for g := 0; g < groups; g++ {
		start := -90 + float32(g)*(360/float32(groups)) + gap/2
		for k := 0; k < ticksPerGroup; k++ {
			angle := (start + span*float32(k)/float32(max(ticksPerGroup-1, 1))) * math.Pi / 180
			x1, y1 := cx+inner*float32(math.Cos(float64(angle))), cy+inner*float32(math.Sin(float64(angle)))
			x2, y2 := cx+outer*float32(math.Cos(float64(angle))), cy+outer*float32(math.Sin(float64(angle)))
			if float64(idx)+.5 <= filled {
				filledPath.MoveTo(x1, y1).LineTo(x2, y2)
				hasFilled = true
			} else {
				trackPath.MoveTo(x1, y1).LineTo(x2, y2)
				hasTrack = true
			}
			idx++
		}
	}
	if hasTrack {
		p.StrokePath(&trackPath, 3.5, track)
	}
	if hasFilled {
		p.StrokePath(&filledPath, 3.5, th.accentOnMedia)
	}
}

// reviewTranslation looks up the real translation of the sentence being
// reviewed, when the episode is still open and changed nothing.
func (a *app) reviewTranslation(card study.SentenceReview) string {
	i, valid := a.reviewEpisode(card.ReviewKey)
	if !valid || i < 0 || i >= len(a.items) {
		return ""
	}
	for _, s := range a.items[i].Episode.Segments {
		if s.ID == card.Prompt.ID && s.Text == card.Prompt.Text {
			return s.Translation
		}
	}
	return ""
}

// reviewSourceLine is the episode's real source, without the subtitle origin
// that belongs to the study page's metadata.
func reviewSource(ep study.Episode) string {
	label, _, _ := strings.Cut(ep.Source, " / ")
	if strings.TrimSpace(label) == "" {
		return "本地文件"
	}
	return label
}
