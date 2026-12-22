package desktop

import (
	"fmt"
	"os"

	"github.com/egoist/mygo/ui"
)

// reviewDownloaded lists the library episodes that can be practised right
// now: English with sentences and the media file present and unchanged.
func (a *app) reviewDownloaded() []int {
	var out []int
	for i, item := range a.items {
		ep := item.Episode
		if !isEnglish(ep) || len(ep.Segments) == 0 || ep.MediaPath == "" {
			continue
		}
		info, err := os.Stat(ep.MediaPath)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			continue
		}
		if ep.MediaModified != 0 && (info.Size() != ep.MediaSize || info.ModTime().UnixNano() != ep.MediaModified) {
			continue
		}
		out = append(out, i)
	}
	return out
}

// reviewHasHistory reports whether the learner has any dictation to look back
// on: a queued or removed sentence, or an old mismatch waiting to be imported.
func (a *app) reviewHasHistory() bool {
	if len(a.review.cards) > 0 {
		return true
	}
	if a.store == nil {
		return false
	}
	attempts, err := a.store.UnqueuedMistakes()
	return err == nil && len(attempts) > 0
}

// reviewEmptyList is the review page with nothing to review (board 92): the
// illustration and one sentence with the ways ahead, then the downloaded
// episodes that can be listened to, or the first lesson when nothing is
// downloaded yet.
func (a *app) reviewEmptyList(c *ui.Context) {
	downloaded := a.reviewDownloaded()
	history := a.reviewHasHistory()
	room := float32(0)
	if w, _ := c.Size(); w > 0 {
		room = w - a.sidebarSpan() - 2*space5
	}
	top, bottom := space2, space5
	if a.floatingChrome() {
		top += floatingNavClear(c)
		bottom += floatingPlayerClear()
	}
	ui.Scroll(c.Key("review-empty-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Column(c.Key("review-empty-page")).FillWidth().MaxWidth(952).Padding(top, 0, bottom, 0).Gap(space5).Children(func() {
				ui.Text(c, "复习清单").FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, "复习清单")).Bold().SingleLine()
				ui.Row(c.Key("review-empty-hero")).FillWidth().Gap(space5 + space4).AlignItems(ui.Center).Children(func() {
					ui.Box(c.Key("review-empty-art")).Size(220, 190).Shrink(0).AccessHidden(true).
						Draw(func(p *ui.Painter, r ui.Rect) { paintReviewEmptyArt(p, r) })
					ui.Column(c.Key("review-empty-copy")).Grow(1).MinWidth(0).Gap(space4).Children(func() {
						ui.Text(c, "还没有待复习的句子").FontSize(fontDisplay).LetterSpacing(trackingFor(fontDisplay, "还没有待复习的句子")).Bold().SingleLine()
						ui.Row(c.Key("review-empty-actions")).Wrap().Gap(space3).AlignItems(ui.Center).Children(func() {
							if len(downloaded) > 0 {
								button(c, "review-empty-practice", "去已下载选一集听写", "library", primaryButton).Height(heightLarge).OnClick(func() { a.page = pageLibrary })
							} else {
								button(c, "review-empty-practice", "下载并练习第一课", "download", primaryButton).Height(heightLarge).OnClick(a.startFirstLesson)
							}
							if history {
								button(c, "review-import", "从过去的听写找错句", "", secondaryButton).Height(heightLarge).OnClick(a.importReviewMistakes)
							}
						})
					})
				})
				divider(c)
				if len(downloaded) > 0 {
					a.reviewDownloads(c, downloaded, room)
					return
				}
				a.reviewFirstLessonEntry(c)
			})
		})
	})
}

// reviewDownloads lists the downloaded episodes in up to two columns.
func (a *app) reviewDownloads(c *ui.Context, indices []int, room float32) {
	cols := 1
	if room >= 700 {
		cols = 2
	}
	ui.Column(c.Key("review-downloads")).FillWidth().Gap(space3).Children(func() {
		ui.Text(c, "已下载").FontSize(fontBody).Bold()
		rows := cardRows(len(indices), cols)
		ui.Column(c.Key("review-downloads-rows")).FillWidth().Gap(space2).Children(func() {
			for r, span := range rows {
				ui.Row(c.Key(fmt.Sprintf("review-download-row-%d", r))).FillWidth().Gap(space5).Children(func() {
					for _, i := range indices[span[0]:span[1]] {
						ui.Column(c.Key(fmt.Sprintf("review-download-cell-%d", i))).Grow(1).Basis(0).MinWidth(0).Children(func() {
							a.reviewDownloadRow(c, i)
						})
					}
					for missing := cols - (span[1] - span[0]); missing > 0; missing-- {
						ui.Box(c).Grow(1).Basis(0)
					}
				})
			}
		})
	})
}

// reviewDownloadRow is one downloaded episode: its cover, title, source and
// the way into the study page.
func (a *app) reviewDownloadRow(c *ui.Context, i int) {
	ep := a.items[i].Episode
	b := ui.ButtonBase(c.Key("review-material-"+ep.ID)).Label(ep.Title).FillWidth().Padding(space1, space2).Radius(radiusControl).Transition(colorTransition)
	if b.Hovered() {
		b.Background(well)
	}
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			a.thumb(c, a.episodeThumb(ep), "headphones", 64, 44)
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, ep.Title).FontSize(fontReading).Bold().SingleLine().Tooltip(ep.Title)
				caption(c, reviewSource(ep)).SingleLine()
			})
			icon(c, "chevron", 16)
		})
	}).OnClick(func() {
		a.selectEpisode(i)
		a.showStudy()
	})
}

// reviewFirstLessonEntry is the way in for a learner with no downloaded
// material: the real first lesson of the built-in course, with its cover,
// title and source, and how its preparation stands.
func (a *app) reviewFirstLessonEntry(c *ui.Context) {
	show, lesson := firstLessonListing()
	if lesson.GUID == "" {
		return
	}
	ui.Column(c.Key("review-first-lesson")).FillWidth().Gap(space3).Children(func() {
		ui.Text(c, "第一课").FontSize(fontBody).Bold()
		ui.Row(c.Key("review-first-lesson-row")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Box(c.Key("review-first-lesson-cover")).Size(64, 44).Children(func() {
				a.thumb(c, itemThumb(&show, lesson), "headphones", 64, 44)
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, lesson.Title).FontSize(fontReading).Bold().SingleLine().Tooltip(lesson.Title)
				caption(c, show.Title).SingleLine()
			})
			if job := a.firstLessonJob(); job != nil {
				ui.Column(c).Gap(space1).AlignItems(ui.End).Children(func() {
					caption(c, job.status)
					button(c, "review-first-lesson-cancel", "取消准备", "close", secondaryButton).OnClick(func() { a.cancelJob(job) })
				})
			} else if a.firstLessonFailed {
				button(c, "review-first-lesson-retry", "重试", "refresh", secondaryButton).OnClick(a.startFirstLesson)
			}
		})
	})
}

// paintReviewEmptyArt paints the empty review list's clipboard and pencil,
// using the active theme's tokens so it reads in every appearance. It only
// paints.
func paintReviewEmptyArt(p *ui.Painter, r ui.Rect) {
	th := reviewColours()
	inkC := ink
	paper := surface
	if appDark {
		paper = mix(surface, ink, .06)
	}
	frame := accent
	if contrastRatio(frame, canvas) < 1.5 {
		frame = muted
	}
	if appDark && !branded {
		frame = ink
	}
	// Ground shadow.
	cx, cy := r.X+r.W*.5, r.Y+r.H*.88
	rx, ry := r.W*.36, r.H*.065
	shadow := (&ui.Path{}).MoveTo(cx-rx, cy).
		CubeTo(cx-rx, cy-ry*1.35, cx+rx, cy-ry*1.35, cx+rx, cy).
		CubeTo(cx+rx, cy+ry*1.35, cx-rx, cy+ry*1.35, cx-rx, cy).Close()
	p.FillPath(shadow, withAlpha(ink, .12))

	// Back sheet, tilted left.
	back := ui.Rect{X: r.X + r.W*.26, Y: r.Y + r.H*.16, W: r.W * .36, H: r.H * .62}
	p.Transform(ui.Rotation(-12), back.X+back.W/2, back.Y+back.H/2, func() {
		p.Fill(back, mix(th.media, th.text, .12), 12)
	})

	// Front clipboard, tilted a touch the other way.
	board := ui.Rect{X: r.X + r.W*.39, Y: r.Y + r.H*.13, W: r.W * .43, H: r.H * .68}
	p.Transform(ui.Rotation(5), board.X+board.W/2, board.Y+board.H/2, func() {
		p.Fill(board, frame, 15)
		inner := ui.Rect{X: board.X + 8, Y: board.Y + 8, W: board.W - 16, H: board.H - 16}
		p.Fill(inner, paper, 10)
		// Clip at the top.
		clip := ui.Rect{X: board.X + board.W*.28, Y: board.Y - 12, W: board.W * .44, H: 28}
		p.Fill(clip, inkC, 9)
		slot := ui.Rect{X: clip.X + clip.W*.28, Y: clip.Y + 7, W: clip.W * .44, H: 6}
		p.Fill(slot, paper, 3)
		// Three checklist rows.
		lineC := withAlpha(muted, .62)
		boxC := withAlpha(muted, .8)
		top := inner.Y + inner.H*.17
		step := inner.H * .25
		for i := 0; i < 3; i++ {
			y := top + float32(i)*step
			box := ui.Rect{X: inner.X + inner.W*.14, Y: y, W: inner.H * .11, H: inner.H * .11}
			p.Stroke(box, boxC, 3, 1.8)
			lineY := y + box.H/2
			p.Fill(ui.Rect{X: inner.X + inner.W*.34, Y: lineY - 2, W: inner.W * .44, H: 4}, lineC, 2)
			p.Fill(ui.Rect{X: inner.X + inner.W*.34, Y: lineY + 8, W: inner.W * .28, H: 4}, withAlpha(muted, .42), 2)
		}
	})

	// Pencil across the lower right corner.
	body := ui.Rect{X: r.X + r.W*.62, Y: r.Y + r.H*.36, W: r.W * .075, H: r.H * .44}
	p.Transform(ui.Rotation(38), body.X+body.W/2, body.Y+body.H/2, func() {
		p.Fill(body, inkC, 4)
		// Eraser and ferrule at the top.
		eraser := ui.Rect{X: body.X, Y: body.Y - 14, W: body.W, H: 16}
		p.Fill(eraser, frame, 4)
		p.Fill(ui.Rect{X: body.X, Y: body.Y + 1, W: body.W, H: 5}, paper, 1)
		// Sharpened tip at the bottom.
		tipY := body.Y + body.H
		tip := (&ui.Path{}).MoveTo(body.X, tipY).LineTo(body.X+body.W, tipY).LineTo(body.X+body.W/2, tipY+22).Close()
		p.FillPath(tip, paper)
		lead := (&ui.Path{}).MoveTo(body.X+body.W*.28, tipY+12).LineTo(body.X+body.W*.72, tipY+12).LineTo(body.X+body.W/2, tipY+22).Close()
		p.FillPath(lead, inkC)
	})
}
