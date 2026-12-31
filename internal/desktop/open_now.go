package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"earloop/internal/library"
	"earloop/internal/source"
)

// opening is a subscription episode the learner opened before it was in the
// library: they are waiting on a page for it, which opens it when it is ready.
// A download the learner only asked for in the background is not an opening,
// and neither is one whose page they have left: those finish in the library
// and take nobody anywhere.
type opening struct {
	show library.Show
	item library.ShowItem
	// page is where the learner waits: the study page, or the home page for
	// the first lesson, whose card shows the progress in place.
	page page
}

// matches reports whether the opening is for this episode.
func (o *opening) matches(show library.Show, item library.ShowItem) bool {
	return o != nil && o.show.ID == show.ID && o.item.GUID == item.GUID
}

// wanted reports whether the learner is still waiting for the episode of j on
// the page it was opened from.
func (a *app) wanted(j *importJob) bool {
	return a.opening.matches(j.show, j.item) && a.page == a.opening.page
}

// studyNow opens an episode on the study page at once: a page with its real
// title, source and cover, which turns into the episode as it becomes
// available. An episode in the library opens as it is. The download goes on in
// the background, first in line; leaving the page lets it finish without
// opening anything.
func (a *app) studyNow(show library.Show, item library.ShowItem) {
	if idx := a.libraryIndexOf(item); idx >= 0 {
		a.selectEpisode(idx)
		a.showStudy()
		return
	}
	if a.page != pageStudy {
		a.studyFrom = a.page
		a.studySidebarOpen = false
	}
	a.pageSwapped = true
	a.page = pageStudy
	a.waitFor(show, item, pageStudy)
}

// waitFor starts an episode's download for a learner who waits for it on the
// page, and puts it before the other downloads.
func (a *app) waitFor(show library.Show, item library.ShowItem, at page) {
	a.opening = &opening{show: show, item: item, page: at}
	a.clearFailure(downloadKey(show.ID, item.GUID))
	if j := a.jobFor(show.ID, item.GUID); j != nil {
		j.open = true
		a.pumpJobs()
		return
	}
	a.enqueueImport(show, item)
}

// syncOpening forgets the opening once its page is left, so that the download
// goes on without taking the learner anywhere.
func (a *app) syncOpening() {
	if a.opening != nil && a.page != a.opening.page {
		a.opening = nil
	}
}

// openEpisode opens an episode of the library on the study page.
func (a *app) openEpisode(id string) {
	for i := range a.items {
		if a.items[i].Episode.ID == id {
			a.selectEpisode(i)
			a.showStudy()
			return
		}
	}
}

// retryDownload tries a failed download again, for a learner who is waiting on
// its page as before.
func (a *app) retryDownload(show library.Show, item library.ShowItem) {
	a.clearFailure(downloadKey(show.ID, item.GUID))
	if a.opening.matches(show, item) {
		a.waitFor(show, item, a.opening.page)
		return
	}
	a.enqueueImport(show, item)
}

// openingPage is the study page of an episode that is still being prepared.
// Its top band spans the window like the study page's; below it the cover,
// title and status stand in the practice lane, with the workbench skeleton
// kept beside them, so the page becomes the episode without moving.
func (a *app) openingPage(c *ui.Context) {
	if vibrantOn && c.TitleBar().Right > 0 {
		// The Windows band spans the window clear of the caption buttons and the
		// workspace below ends on the band's trailing line.
		bar := c.TitleBar()
		ui.Column(c.Key("study-body")).Grow(1).FillWidth().MinHeight(0).Gap(space3).Children(func() {
			a.openingTopBar(c)
			workspace := ui.Column(c.Key("study-workspace")).Grow(1).FillWidth().MinHeight(0).Padding(0, bar.Right, 0, 0)
			workspace.Children(func() { a.openingSplit(c, workspace) })
		})
		return
	}
	body := ui.Column(c.Key("study-body")).Grow(1).FillWidth()
	if vibrantOn {
		body.MinHeight(0).Padding(0, space5, 0, 0).MaxWidth(studyWorkspaceMaxWidth).AlignSelf(ui.Center)
	}
	body.Gap(space3)
	body.Children(func() {
		if vibrantOn {
			a.openingTopBar(c)
		}
		a.openingSplit(c, body)
	})
}

// openingTopBar is the full-width band of the page that waits for an episode,
// on the same line as the window controls as the study page and the lobby.
func (a *app) openingTopBar(c *ui.Context) {
	o := a.opening
	gutter := space5
	if c.TitleBar().Right > 0 {
		gutter = 0
	}
	windowChrome(c.Key("study-top-bar"), subpageChrome, gutter, func() {
		subpageHeaderRow(c, "opening-top-row", func() {
			a.studyBackButton(c)
			studyMediaTitle(c, o.item.Title, o.show.Title)
		}, nil, func() { a.vibrantTaskPill(c) })
	})
}

// openingLane is the practice column of the page that waits for an episode:
// the way back, its title, source and cover, and where the preparing stands.
// It becomes the study card without moving.
func (a *app) openingLane(c *ui.Context) {
	o := a.opening
	viewport, height := c.Size()
	height -= studyHeaderInset(c) - studyTopInset
	practiceColumn(c, min(pictureLaneWidth(height, stageRatio), studyAudioLaneWidth(viewport)), 0, 0, space4, func() {
		if !vibrantOn {
			ui.Row(c.Key("opening-header")).FillWidth().Height(topBarHeight).Shrink(0).Gap(space2 + 2).AlignItems(ui.Center).DragWindow().Children(func() {
				if a.withShortcut(quietBackButton(c, "back", "返回"), scBack, "返回").Clicked() {
					a.leaveStudy()
				}
				ui.Row(c).Grow(1).MinWidth(0).Gap(space2 + 2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, o.item.Title).FontSize(fontTitle).Bold().SingleLine().Shrink(1).MinWidth(0).Tooltip(o.item.Title)
					caption(c, o.show.Title).FontSize(fontBody).SingleLine().Shrink(0).MaxWidth(240)
				})
			})
		}
		ui.Column(c.Key("opening-body")).FillWidth().Shrink(0).Gap(space4).Children(func() {
			ui.Box(c.Key("opening-cover")).FillWidth().Label("素材封面").Children(func() {
				a.coverThumb(c, itemThumb(&o.show, o.item), "headphones", "")
			})
			a.downloadStatus(c, o.show, o.item)
			openingSkeleton(c)
		})
	})
}

// openingWorkbench keeps the workbench in place while an episode is prepared.
// Its tabs and text will fill in when the transcript arrives; until then the
// pane is a quiet skeleton, not a hole in the page.
func (a *app) openingWorkbench(c *ui.Context) {
	panel := ui.Column(c.Key("opening-workbench")).FillWidth().Grow(1).MinHeight(sentenceListMinHeight).Gap(space3).Label("学习工作台加载中")
	if !vibrantOn {
		panel.Background(sidebarBg).Padding(0, space4)
	}
	panel.Children(func() {
		head := ui.Row(c.Key("opening-workbench-head")).FillWidth().Height(topBarHeight).Shrink(0).Gap(space1).AlignItems(ui.Center).DragWindow()
		if vibrantOn {
			head.Padding(0, space4)
		}
		head.Children(func() {
			ui.Row(c.Key("opening-workbench-tabs")).Height(32).Padding(3).Gap(2).Radius(radiusControl + 3).Background(well).AlignItems(ui.Center).Children(func() {
				for _, width := range []float32{58, 58, 58} {
					ui.Box(c).Width(width).Height(26).Radius(radiusControl).Background(surface).IgnoreInput(true)
				}
			})
		})
		content := ui.Column(c.Key("opening-workbench-content")).FillWidth().Grow(1).MinHeight(0).Gap(space4).Padding(space3, space4).Radius(radiusControl + space4).Background(sidebarBg)
		if appDark {
			content.Border(1, line)
		}
		content.Children(func() { openingWorkbenchSkeleton(c) })
	})
}

// openingWorkbenchSkeleton is the shape of the sentence list to come: the
// search field and a few rows, quiet enough that the real list arriving is the
// only thing that stands out.
func openingWorkbenchSkeleton(c *ui.Context) {
	ui.Column(c.Key("opening-workbench-skeleton")).FillWidth().Gap(space5).IgnoreInput(true).Children(func() {
		ui.Box(c.Key("opening-search-skeleton")).FillWidth().Height(36).Radius(radiusControl).Background(well)
		for i := range 4 {
			ui.Column(c.Key(fmt.Sprintf("opening-workbench-row-%d", i))).FillWidth().Gap(space3).Children(func() {
				ui.Box(c).Width(36).Height(8).Radius(4).Background(well)
				ui.Box(c).FillWidth().Height(16).Radius(8).Background(well)
				ui.Box(c).FillWidth().MaxWidth(260).Height(12).Radius(6).Background(well)
			})
		}
	})
}

// openingSkeleton is the shape of what the page becomes under the cover: the
// seek row and the sentence, as quiet bars, so that the page is the study page
// while it waits and nothing moves when the episode arrives. It takes no input.
func openingSkeleton(c *ui.Context) {
	bar := func(key string, width, height float32) ui.Element {
		return ui.Box(c.Key(key)).Width(width).Height(height).Radius(height / 2).Background(well).IgnoreInput(true)
	}
	ui.Column(c.Key("opening-skeleton")).FillWidth().Gap(space5).Padding(space2, space1, 0, space1).IgnoreInput(true).Children(func() {
		ui.Row(c.Key("opening-seek")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			bar("disc", 36, 36).Shrink(0)
			ui.Box(c.Key("track")).Grow(1).Height(4).Radius(2).Background(well)
		})
		ui.Column(c.Key("opening-lines")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			ui.Box(c.Key("line-1")).FillWidth().MaxWidth(420).Height(14).Radius(7).Background(well)
			ui.Box(c.Key("line-2")).FillWidth().MaxWidth(260).Height(14).Radius(7).Background(well)
		})
	})
}

// downloadStatus is where an episode's download stands, in place: its stage in
// one line with a thin line of progress when the progress is known at the
// start, and the action that applies at the end, which is to cancel while it
// runs and to try again when it failed. It draws nothing for an episode with no
// download.
func (a *app) downloadStatus(c *ui.Context, show library.Show, item library.ShowItem) {
	j := a.jobFor(show.ID, item.GUID)
	failure := a.failureOf(downloadKey(show.ID, item.GUID))
	if j == nil && failure == nil {
		return
	}
	ui.Row(c.Key("download-status-" + item.GUID)).FillWidth().Gap(space4).AlignItems(ui.Center).Children(func() {
		ui.Column(c.Key("download-state")).Grow(1).MinWidth(0).Gap(space2).Children(func() {
			switch {
			case j != nil:
				ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
					if !j.known {
						ui.Spinner(c)
					}
					ui.Text(c, j.status).FontSize(fontTitle).SingleLine().Tooltip(j.status)
				})
				if j.known {
					progressBar(c, float32(j.fraction))
				}
			default:
				text := ui.Text(c, "下载失败："+failure.message).FontSize(fontTitle)
				if !source.IsBrowserAccessGuide(failure.message) {
					text.MaxLines(3)
				}
			}
		})
		if j != nil {
			button(c, "download-cancel-"+item.GUID, "取消", "close", secondaryButton).Shrink(0).OnClick(func() { a.cancelJob(j) })
		} else {
			if _, system := source.BrowserAccessSettingsURL(failure.message); system {
				button(c, "download-system-settings-"+item.GUID, browserAccessLabel, "settings", secondaryButton).Shrink(0).OnClick(func() {
					a.openBrowserAccessSettings(c, failure.message)
				})
			}
			button(c, "download-retry-"+item.GUID, "重试", "refresh", primaryButton).Shrink(0).OnClick(func() { a.retryDownload(show, item) })
		}
	})
}

// downloadControl is the download entry of an episode that is not in the
// library: an icon that prepares it in the background, which becomes a ring
// while it is queued or running (a click cancels) and a retry once it failed.
// Place it beside the row or card that opens the episode, not inside it.
func (a *app) downloadControl(c *ui.Context, show library.Show, item library.ShowItem) ui.Element {
	key := "download-" + item.GUID
	j := a.jobFor(show.ID, item.GUID)
	failure := a.failureOf(downloadKey(show.ID, item.GUID))
	const size float32 = 32
	switch {
	case j != nil:
		label := "取消下载《" + item.Title + "》"
		state := "排队中"
		if j.running {
			state = "正在下载"
			if j.known {
				state = fmt.Sprintf("正在下载 %d%%", int(j.fraction*100))
			}
		}
		b := ui.ButtonBase(c.Key(key)).Label(state+"，"+label).Tooltip(state+" · 点击取消").Size(size, size).Radius(size / 2)
		if vibrantOn {
			b.Radius(999).Shrink(0).Transition(colorTransition)
			applyVibrantSecondary(b, b.Hovered(), b.Pressed())
			pressFeedback(b, b.Pressed())
		} else if b.Hovered() {
			b.Background(pressed)
		}
		if b.Children(func() { a.downloadRing(c, j) }).Clicked() {
			a.cancelJob(j)
		}
		return b
	case failure != nil:
		if vibrantOn {
			b := ui.ButtonBase(c.Key(key)).Label("重试下载《"+item.Title+"》").Tooltip(failure.message).
				Size(size, size).Radius(999).Shrink(0).Transition(colorTransition)
			bg, border, lip, fg := ui.Hex("#FFF1F2"), ui.Hex("#FECDD3"), ui.Hex("#FECDD3"), ui.Hex("#E11D48")
			lipY := float32(2)
			if appDark {
				bg, border, lip, fg = withAlpha(ui.Hex("#E11D48"), .18), withAlpha(ui.Hex("#FB7185"), .38), withAlpha(ui.Hex("#000000"), .35), ui.Hex("#FDA4AF")
			} else if !vibrantDefaultTheme {
				bg, border, lip, fg = badSoft, withAlpha(bad, .35), withAlpha(bad, .25), bad
			}
			if b.Hovered() {
				bg = mix(bg, fg, .10)
			}
			if b.Pressed() {
				lipY = 0
			}
			b.Background(bg).Border(1, border).TextColor(fg).Shadow(0, lipY, 0, 0, lip)
			pressFeedback(b, b.Pressed())
			if b.Children(func() { icon(c, "refresh", 16) }).Clicked() {
				a.retryDownload(show, item)
			}
			return b
		}
		b := toneIconAction(c, key, "重试下载《"+item.Title+"》", "refresh", onCanvas()).Size(size, size).Radius(size / 2).Tooltip(failure.message)
		if b.Clicked() {
			a.retryDownload(show, item)
		}
		return b
	}
	if vibrantOn {
		b := vibrantIconPill(c, key, "下载《"+item.Title+"》", "下载到素材库", "download", size)
		if b.Clicked() {
			a.importItem(show, item)
		}
		return b
	}
	b := toneIconAction(c, key, "下载《"+item.Title+"》", "download", onCanvas()).Size(size, size).Radius(size / 2).Tooltip("下载到素材库")
	if b.Clicked() {
		a.importItem(show, item)
	}
	return b
}

// downloadRing is the ring of a download: a faint track, the part that is
// done, or a spinner while the progress is not known, and a small stop mark at
// its centre. A queued download has the track alone.
func (a *app) downloadRing(c *ui.Context, j *importJob) {
	const size float32 = 22
	trackColor := line
	if vibrantOn && vibrantDefaultTheme && !appDark {
		trackColor = withAlpha(vibrantViolet, .18)
	} else if vibrantOn && appDark {
		trackColor = withAlpha(ui.Hex("#FFFFFF"), .22)
	}
	ui.Box(c).Size(size, size).Shrink(0).Center().Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy, radius := r.X+r.W/2, r.Y+r.H/2, r.W/2-1.5
		var track ui.Path
		track.Circle(cx, cy, radius)
		p.StrokePath(&track, 2, trackColor)
		if j.running && j.known && j.fraction > 0 {
			var arc ui.Path
			arc.Circle(cx, cy, radius)
			arc.Trim(0, float32(min(j.fraction, 1)))
			p.StrokePath(&arc, 2, accent)
		}
	}).Children(func() {
		if j.running && !j.known {
			ui.Spinner(c)
			return
		}
		stopColor := muted
		if vibrantOn {
			stopColor = vibrantSecondaryText()
		}
		ui.Icon(c, icons["close"]).Size(9, 9).TextColor(stopColor)
	})
}

// downloadLine is the one line under an episode that says where its download
// stands, with a thin line of progress when the progress is known; nothing
// for an episode with no download. The layout is the card's own: the line
// takes the room of the status, never the whole card.
func (a *app) downloadLine(c *ui.Context, show library.Show, item library.ShowItem) {
	j := a.jobFor(show.ID, item.GUID)
	failure := a.failureOf(downloadKey(show.ID, item.GUID))
	if j == nil && failure == nil {
		return
	}
	var text string
	if j != nil {
		text = j.status
	} else {
		text = "下载失败：" + failure.message
	}
	ui.Column(c.Key("download-line-" + item.GUID)).FillWidth().Gap(space1).Children(func() {
		caption(c, text).SingleLine().Tooltip(text)
		if j != nil && j.known {
			progressBar(c, float32(j.fraction))
		}
	})
}
