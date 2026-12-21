package desktop

import (
	"strconv"
	"strings"
	"time"

	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

const (
	detailCardRadius float32 = 20

	detailWorkspaceMax   float32 = 1116
	detailCardWidthMax   float32 = 434
	detailCardWidthMin   float32 = 360
	detailCardHeightMax  float32 = 538
	detailCardHeightMin  float32 = 454
	detailColumnGapMax   float32 = 68
	detailColumnGapMin   float32 = 48
	detailHeaderHeight   float32 = 44
	detailRuleGapMax     float32 = 28
	detailRuleGapMin     float32 = 24
	detailBodyGapMax     float32 = 55
	detailBodyGapMin     float32 = 40
	detailTopDefault     float32 = 88
	detailTopCompact     float32 = 66
	detailProgressSeg    float32 = 28
	detailProgressHeight float32 = 6
	detailProgressGap    float32 = 6
	detailWaveBar        float32 = 3
	detailWaveGap        float32 = 2
	detailSkeletonGap    float32 = 18
	detailSkeletonHeight float32 = 16
)

var detailSkeletonWidths = [...]float32{.74, .62, .43}

// collectionDetailActive reports whether the collection currently shows one of
// its 28/30/96 detail views, where the sidebar folds into the icon rail.
func (a *app) collectionDetailActive() bool {
	if a.page != pageCollection {
		return false
	}
	if links := a.collection.links; links != nil {
		return links.blind != nil
	}
	return a.grammar.detail != nil && a.collectTab == collectGrammar
}

type detailMetrics struct {
	workspace    float32
	topPad       float32
	cardWidth    float32
	cardHeight   float32
	gap          float32
	rightWidth   float32
	compact      bool
	ruleGap      float32
	bodyGap      float32
	cardPadX     float32
	cardBottom   float32
	footerTop    float32
	rightTop     float32
	rightBottom  float32
	waveHeight   float32
	cardWave     float32
	actionGap    float32
	timeGap      float32
	labelGap     float32
	rowPadY      float32
	labelWidth   float32
	sentenceFont float32
}

// detailMetrics lays the detail stage out at the two checked window sizes:
// 1340×900 (1116 wide, 434/538 card, 68 gap) and 1120×760 (936 wide,
// 360/454 card, 48 gap). Intermediate windows interpolate by choosing the
// compact set when the workspace is narrower than the default one.
func (a *app) detailMetrics(c *ui.Context) detailMetrics {
	width, height := c.Size()
	side := a.sidebarSpan()
	if vibrantOn {
		side = 0
	}
	room := width - side - 120
	workspace := min(detailWorkspaceMax, room)
	if workspace < 1 {
		workspace = 1
	}
	compact := workspace < detailWorkspaceMax-24
	m := detailMetrics{workspace: workspace, compact: compact}
	if compact {
		m.cardWidth, m.cardHeight, m.gap = detailCardWidthMin, detailCardHeightMin, detailColumnGapMin
		m.ruleGap, m.bodyGap = detailRuleGapMin, detailBodyGapMin
		m.cardPadX, m.cardBottom, m.footerTop = space5, 24, space2
		m.rightTop, m.rightBottom = 10, 16
		m.waveHeight, m.cardWave = 44, 24
		m.actionGap, m.timeGap = 24, 10
		m.labelGap, m.rowPadY, m.labelWidth = space5, 10, 88
		m.sentenceFont = 26
	} else {
		m.cardWidth, m.cardHeight, m.gap = detailCardWidthMax, detailCardHeightMax, detailColumnGapMax
		m.ruleGap, m.bodyGap = detailRuleGapMax, detailBodyGapMax
		m.cardPadX, m.cardBottom, m.footerTop = space5+space1, 40, space4
		m.rightTop, m.rightBottom = 14, 28
		m.waveHeight, m.cardWave = 56, 28
		m.actionGap, m.timeGap = 44, 16
		m.labelGap, m.rowPadY, m.labelWidth = space5+space4, space4, 104
		m.sentenceFont = 30
	}
	m.rightWidth = max(workspace-m.cardWidth-m.gap, 120)
	// The workspace begins below the page's top band: 88 at 900 tall and 66 at
	// 760 tall, measured from the window's top edge.
	targetTop := detailTopDefault
	if height <= 760 {
		targetTop = detailTopCompact
	} else if height < 900 {
		t := (height - 760) / 140
		targetTop = detailTopCompact + t*(detailTopDefault-detailTopCompact)
	}
	contentTop := space5
	if bar := c.TitleBar(); bar.Right > 0 {
		contentTop = max(contentTop, bar.Height)
	}
	m.topPad = max(targetTop-contentTop, 0)
	return m
}

type detailPageSpec struct {
	key    string
	header func(c *ui.Context)
	card   func(c *ui.Context, width, height float32)
	right  func(c *ui.Context, width float32)
}

// detailPage owns the centred workspace, the header with its hairline and the
// two columns. Only the right column's body scrolls; its action row stays put.
func (a *app) detailPage(c *ui.Context, m detailMetrics, spec detailPageSpec) {
	ui.Row(c.Key(spec.key + "-frame")).FillWidth().Grow(1).AlignItems(ui.Start).Justify(ui.Center).Children(func() {
		ui.Column(c.Key(spec.key)).Width(m.workspace).Padding(m.topPad, 0, 0, 0).Children(func() {
			ui.Row(c.Key(spec.key + "-header")).FillWidth().Height(detailHeaderHeight).AlignItems(ui.Center).Gap(space3).Children(func() {
				spec.header(c)
			})
			ui.Box(c.Key(spec.key+"-rule")).FillWidth().Height(1).Background(line).Margin(m.ruleGap, 0, 0, 0)
			ui.Row(c.Key(spec.key+"-body")).FillWidth().Gap(m.gap).AlignItems(ui.Start).Margin(m.bodyGap, 0, 0, 0).Children(func() {
				spec.card(c, m.cardWidth, m.cardHeight)
				right := ui.Column(c.Key(spec.key + "-right")).Grow(1).Height(m.cardHeight).MinWidth(0)
				if vibrantOn {
					right.Padding(24).Radius(26)
					softCard(right)
				}
				right.Children(func() {
					spec.right(c, m.rightWidth)
				})
			})
		})
	})
}

// detailBack is the labelled return control of a detail page. Its visible text
// names the destination; label is the accessible name kept for callers.
func detailBack(c *ui.Context, key, label, text string) ui.Element {
	rad := radiusControl
	bg := well
	if vibrantOn {
		rad = 999
		bg = surface
	}
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(heightLarge).Padding(0, space4).Gap(space2).
		Radius(rad).Background(bg).TextColor(ink).Transition(colorTransition).Shrink(0)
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
	b.Tooltip(text)
	b.Children(func() {
		icon(c, "back", 16)
		ui.Text(c, text).FontSize(fontBody).FontWeight(600).SingleLine()
	})
	return b
}

// detailProgress draws the recorded segments at the end of the header. A
// segment shows the theme accent when it was heard, a softer accent for the
// current one while its subtitle is still hidden, and the hairline colour for
// the ones still to come.
func detailProgress(c *ui.Context, key, text string, total int, state func(i int) (done, current, revealed bool)) {
	if total <= 0 {
		return
	}
	ui.Row(c.Key(key)).AlignItems(ui.Center).Gap(space5).Children(func() {
		ui.Row(c.Key(key + "-segments")).Gap(detailProgressGap).AlignItems(ui.Center).Children(func() {
			for i := range total {
				done, current, revealed := state(i)
				col := line
				switch {
				case done:
					col = accent
				case current && revealed:
					col = accent
				case current:
					col = withAlpha(accent, .45)
				}
				ui.Box(c.Key(key + "-seg-" + strconv.Itoa(i))).Width(detailProgressSeg).Height(detailProgressHeight).Radius(detailProgressHeight / 2).Background(col)
			}
		})
		if text != "" {
			ui.Text(c.Key(key+"-text"), text).FontSize(fontSmall).Bold().SingleLine()
		}
	})
}

type detailMediaCardSpec struct {
	key         string
	title       string
	source      string
	timeRange   string
	cover       string
	neutralIcon string
	action      func(c *ui.Context)
	waveKey     string
	peaks       []float32
}

// detailMediaCard is the dark left column: artwork above, then source, time,
// title and the original-audio action with its waveform.
func (a *app) detailMediaCard(c *ui.Context, m detailMetrics, spec detailMediaCardSpec) ui.Element {
	rad := detailCardRadius
	if vibrantOn {
		rad = 24
	}
	card := ui.Column(c.Key(spec.key)).Width(m.cardWidth).Height(m.cardHeight).Shrink(0).
		Background(detailMediaBg).Radius(rad).Clip()
	if vibrantOn {
		card.LinearGradient(ui.LinearGradient{
			Angle: 150,
			Stops: []ui.GradientStop{
				{Color: ui.Hex("#1B1045"), At: 0},
				{Color: ui.Hex("#2B1868"), At: 1},
			},
		}).Shadow(0, 18, 42, 0, withAlpha(ui.Hex("#4C1D95"), .24))
	}
	card.Children(func() {
		picture := ui.Box(c.Key(spec.key + "-art")).FillWidth().Grow(1).MinWidth(0).MinHeight(0).Center()
		picture.Children(func() {
			iconName := spec.neutralIcon
			if iconName == "" {
				iconName = "headphones"
			}
			if bmp := a.thumbImage(spec.cover); bmp != nil {
				fit := ui.Cover
				if w, h := bmp.Size(); w > 0 && h > 0 && float32(w)/float32(h) < 1.35 {
					// Artwork that carries lettering is shown whole instead of
					// being cropped, as on the original-media card.
					fit = ui.Contain
				}
				ui.Image(c, bmp).Fill().Fit(fit)
				return
			}
			ui.Icon(c, icons[iconName]).Size(36, 36).TextColor(detailMediaMuted)
		})
		ui.Column(c.Key(spec.key+"-footer")).FillWidth().Shrink(0).
			Padding(m.footerTop, m.cardPadX, m.cardBottom, m.cardPadX).Gap(space2).Children(func() {
			ui.Row(c.Key(spec.key + "-meta")).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
				if spec.source != "" {
					srcCol := detailMediaMuted
					if vibrantOn {
						srcCol = ui.Hex("#C4BEE6")
					}
					ui.Text(c, spec.source).Grow(1).MinWidth(0).FontSize(fontSmall).Bold().TextColor(srcCol).SingleLine()
				} else {
					ui.Box(c).Grow(1)
				}
				if spec.timeRange != "" {
					if vibrantOn {
						ui.Row(c).Padding(3, 10).Radius(999).Background(withAlpha(ui.Hex("#FFFFFF"), .14)).Shrink(0).Children(func() {
							ui.Text(c, spec.timeRange).FontSize(11).Bold().TextColor(ui.Hex("#FEF08A")).SingleLine()
						})
					} else {
						ui.Text(c, spec.timeRange).FontSize(fontCaption).TextColor(detailMediaMuted).SingleLine().Shrink(0)
					}
				}
			})
			title := ui.Text(c.Key(spec.key+"-title"), spec.title).FillWidth().FontSize(detailCardTitleSize(m.compact)).
				Bold().LineHeight(1.28).TextColor(detailMediaInk).MaxLines(2)
			title.Tooltip(spec.title)
			ui.Row(c.Key(spec.key+"-actions")).FillWidth().Gap(space3).AlignItems(ui.Center).
				Margin(m.footerTop, 0, 0, 0).Children(func() {
				if spec.action != nil {
					spec.action(c)
				}
				if spec.waveKey != "" {
					detailWaveform(c, spec.waveKey, 0, true, spec.peaks).Grow(1).Height(m.cardWave).MinWidth(0)
				}
			})
		})
	})
	return card
}

func detailCardTitleSize(compact bool) float32 {
	if compact {
		return 17
	}
	return 20
}

// detailMediaButton is the quiet dark button of a media card (or its stop
// companion): it has the card's own surface colours, so the accent stays for
// the page's primary action.
func detailMediaButton(c *ui.Context, key, label, text, iconName string, loading, playing bool, click func()) ui.Element {
	if vibrantOn {
		b := ui.ButtonBase(c.Key(key)).Label(label).Height(38).Padding(0, 16).Gap(space2).
			Radius(999).LinearGradient(vibrantPrimaryGrad(135)).TextColor(ui.Hex("#FFFFFF")).
			FontSize(13).Bold().Shrink(0).Shadow(0, 4, 14, 0, withAlpha(vibrantRose, .34)).Transition(colorTransition)
		if loading {
			b.Disabled(true)
		} else if click != nil {
			b.OnClick(click)
		}
		pressFeedback(b, b.Pressed())
		b.Children(func() {
			switch {
			case loading:
				ui.Spinner(c).TextColor(ui.Hex("#FFFFFF"))
			case iconName != "":
				ui.Icon(c, icons[iconName]).Size(14, 14).TextColor(ui.Hex("#FFFFFF"))
			}
			ui.Text(c, text).TextColor(ui.Hex("#FFFFFF")).SingleLine()
		})
		return b
	}
	b := ui.ButtonBase(c.Key(key)).Label(label).Height(heightLarge).Padding(0, space3).Gap(space2).
		Radius(radiusControl).Background(detailMediaBtnBg).TextColor(detailMediaInk).FontSize(fontBody).FontWeight(600).
		Shrink(0).Transition(colorTransition)
	if loading {
		b.Disabled(true)
	} else {
		if b.Hovered() {
			b.Background(detailMediaBtnHover)
		}
		if b.Pressed() {
			b.Background(detailMediaBtnPress)
		}
		if click != nil {
			b.OnClick(click)
		}
	}
	b.Children(func() {
		switch {
		case loading:
			ui.Spinner(c).TextColor(detailMediaInk)
		case iconName != "":
			icon(c, iconName, 15)
		}
		ui.Text(c, text).SingleLine()
	})
	return b
}

// detailWaveform paints the audio motif of a clip. It is drawing only; the
// played part follows the actual playback state handed in by the caller.
func detailWaveform(c *ui.Context, key string, progress float32, onDark bool, peaks []float32) ui.Element {
	if progress < 0 {
		progress = 0
	}
	if progress > 1 {
		progress = 1
	}
	box := ui.Box(c.Key(key))
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		n := int((r.W + detailWaveGap) / (detailWaveBar + detailWaveGap))
		if n <= 0 {
			return
		}
		total := float32(n)*detailWaveBar + float32(n-1)*detailWaveGap
		x0 := r.X + (r.W-total)/2
		played, rest := detailWaveColors(onDark)
		cut := progress * float32(n)
		for i := range n {
			var amp float32
			if len(peaks) > 0 {
				amp = peaks[i*len(peaks)/n]
			}
			h := max(detailWaveBar, amp*r.H)
			y := r.Y + (r.H-h)/2
			col := rest
			if float32(i) < cut {
				col = played
			}
			p.Fill(ui.Rect{X: x0 + float32(i)*(detailWaveBar+detailWaveGap), Y: y, W: detailWaveBar, H: h}, col, detailWaveBar/2)
		}
	})
	return box
}

func detailWaveColors(onDark bool) (played, rest ui.Color) {
	if onDark {
		if vibrantOn {
			return vibrantCoral, withAlpha(ui.Hex("#D6D1F0"), .42)
		}
		played = detailMediaInk
		if branded {
			played = accent
		}
		return played, withAlpha(detailMediaMuted, .55)
	}
	return accent, line
}

func detailClockRange(start, end float64) string {
	if end > start {
		return clock(start) + " – " + clock(end)
	}
	return clock(start)
}

// detailSource names the programme a card belongs to without the internal
// kind prefix ("播客 · 节目").
func (a *app) detailSource(ep study.Episode) string {
	if rec, ok := a.imported[ep.ID]; ok {
		if show := a.showByID(rec.ShowID); show != nil && show.Title != "" {
			return show.Title
		}
	}
	if kind, rest, ok := strings.Cut(ep.Source, " · "); ok && kind != "" && rest != "" {
		return rest
	}
	if s := strings.TrimSpace(ep.Source); s != "" {
		return s
	}
	return "本地文件"
}

// detailPlayTick refreshes a playing waveform at a calm, low frequency.
const detailPlayTick = 80 * time.Millisecond
