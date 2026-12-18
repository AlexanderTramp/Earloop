package desktop

import (
	"fmt"

	"earloop/internal/library"
	"earloop/internal/playback"
	"github.com/egoist/mygo/ui"
)

// The player bar sits under browsing pages; the study page has its own
// controls. It shows the episode studied last and the way back into it;
// the button on its right opens the playlist of recent episodes above it.

const (
	playerBarHeight  float32 = 72
	playlistMax              = 10            // episodes in the playlist
	barPreviewWidth  float32 = 50 * 16.0 / 9 // the preview the episode plays in, 16:9
	barPreviewHeight float32 = 50
	playlistWidth    float32 = 380
	playlistHeight   float32 = 340
)

// playerBarSwap slides the bar in from the bottom edge and back out as the
// study page opens and closes, sharing the Smooth spring with the stage flight.
var playerBarSwap = ui.ElementTransition{
	Animation: &ui.Smooth,
	Enter:     &ui.Motion{Opacity: 1, YPercent: 100},
	Exit:      &ui.Motion{Opacity: 1, YPercent: 100},
}

// playerBar draws the bar, and the playlist when it is open.
func (a *app) playerBar(c *ui.Context) {
	recent := a.recentItems(playlistMax)
	if a.page == pageStudy || len(recent) == 0 {
		a.playlistOpen = false
		return
	}
	// The episode being played, which may not be stamped as the newest yet.
	i := recent[0]
	if a.current >= 0 && a.current < len(a.items) {
		i = a.current
	}
	item := a.items[i]
	done, total := progressOf(item)
	var loaded *playback.Player
	if a.current == i {
		loaded = a.player
	}
	width, _ := c.Size()
	ui.Row(c.Key("player-bar")).Transition(playerBarSwap).FillWidth().Height(playerBarHeight).Shrink(0).Padding(0, space5).AlignItems(ui.Center).Background(surface).BorderWidth(1, 0, 0, 0).BorderColor(line).Children(func() {
		// Reserve the same transport position for short and long titles.
		ui.Box(c).Width(width/2-space5-14).Padding(0, space4, 0, 0).Children(func() {
			a.barEpisode(c, i, item, loaded, percent(done, total))
		})
		a.barTransport(c, i, item, loaded, done-1)
		ui.Box(c).Grow(1)
		a.playlistToggle(c)
	})
	if a.playlistOpen {
		ui.Box(c).Absolute().Right(space4).Bottom(playerBarHeight + space2).Children(func() { a.playlistPanel(c, recent) })
	}
}

// The transport follows whole practice sentences, including grouped subtitles.
// It never opens a practice completion screen on a browsing page.
func (a *app) barTransport(c *ui.Context, i int, item library.Item, loaded *playback.Player, index int) {
	units := a.homeUnitsOf(item.Episode)
	at := unitIndexAt(units, index)
	step := func(delta int, key, label, glyph string) {
		to := at + delta
		enabled := at >= 0 && to >= 0 && to < len(units) && !units[min(at, to)].GapAfter
		if barControl(c, key, label, glyph, enabled) {
			if a.current != i || a.player == nil {
				a.selectEpisode(i)
			}
			if a.current == i {
				a.seek(units[to].First, true)
				if a.player == nil && a.converting == item.Episode.ID {
					a.playWhenReady = true
				}
			}
		}
	}
	pos, duration := item.Session.Position, episodeSeconds(item.Episode)
	if loaded != nil && loaded.Duration() > 0 {
		pos, duration = loaded.Position().Seconds(), loaded.Duration().Seconds()
	}
	end := durationText(duration)
	if end == "" {
		end = "--:--"
	}
	ui.Row(c.Key("bar-transport")).Gap(space2).AlignItems(ui.Center).Children(func() {
		step(-1, "bar-previous", "上一句", "previous")
		label, glyph := "播放这一集", "play"
		if loaded != nil && loaded.Playing() {
			label, glyph = "暂停", "pause"
		}
		if barControl(c, "bar-play", label, glyph, true) {
			a.playInBar(i)
		}
		step(1, "bar-next", "下一句", "next")
		ui.Text(c, clock(pos)+" / "+end).Margin(0, 0, 0, 6).FontSize(fontBody).TextColor(muted).SingleLine()
	})
}

func barControl(c *ui.Context, key, label, glyph string, enabled bool) bool {
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Size(34, 34).Radius(radiusControl).TextColor(muted).Disabled(!enabled).Transition(colorTransition)
	if enabled && b.Hovered() {
		b.Background(well).TextColor(ink)
	}
	return b.Children(func() { icon(c, glyph, 22) }).Clicked()
}

// Clicking the preview or its metadata opens the study page.
func (a *app) barEpisode(c *ui.Context, i int, item library.Item, loaded *playback.Player, learned int) {
	ui.ButtonBase(c.Key("recent-" + item.Episode.ID)).Label("继续学习 " + item.Episode.Title).FillWidth().Height(playerBarHeight - space3).Radius(radiusControl).Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			a.barPreview(c, item, loaded)
			ui.Column(c).Grow(1).MinWidth(0).Gap(space1).Children(func() {
				ui.Text(c, item.Episode.Title).FillWidth().FontSize(14).Bold().SingleLine().TextAlign(ui.Start)
				ui.Row(c).FillWidth().Gap(space2).AlignItems(ui.Center).Children(func() {
					ui.Text(c, a.detailSource(item.Episode)).MinWidth(0).Shrink(1).FontSize(fontSmall).TextColor(muted).SingleLine()
					ui.Text(c, fmt.Sprintf("·   已学 %d%%", learned)).Shrink(0).FontSize(fontSmall).TextColor(muted).SingleLine()
				})
			})
		})
	}).OnClick(func() { a.continueStudying(i) })
}

// barPreview is the picture on the left of the bar: the playing video, or the
// episode's cover. Pointing at it shows an expand icon, since clicking it opens
// the study page.
func (a *app) barPreview(c *ui.Context, item library.Item, loaded *playback.Player) {
	preview := ui.Box(c.Key("bar-preview")).Size(barPreviewWidth, barPreviewHeight).Radius(radiusControl).Clip().Transition(studyStageTransition(item.Episode.ID))
	hovered := preview.Hovered()
	preview.Children(func() {
		if loaded != nil && loaded.Video() != nil {
			a.barVideo(c, item, loaded)
		} else {
			a.thumb(c, a.episodeThumb(item.Episode), "headphones", barPreviewWidth, barPreviewHeight)
		}
		if hovered {
			ui.Box(c).Absolute().Left(0).Top(0).Size(barPreviewWidth, barPreviewHeight).Background(ui.RGBA(0, 0, 0, .45)).Center().Children(func() {
				ui.Icon(c, icons["expand"]).Size(20, 20).TextColor(onInk)
			})
		}
	})
}

// barVideo is the preview of a loaded video. The video is built from the
// start: it gets its first picture, and so becomes ready, only in a frame
// that builds it. The episode's cover covers it until then.
func (a *app) barVideo(c *ui.Context, item library.Item, loaded *playback.Player) {
	ui.Box(c).Size(barPreviewWidth, barPreviewHeight).Radius(radiusControl).Background(ink).Clip().Children(func() {
		videoPicture(c, loaded.Video(), "播放预览")
		if !loaded.Ready() {
			ui.Box(c).Absolute().Left(0).Top(0).Children(func() {
				a.thumb(c, a.episodeThumb(item.Episode), "headphones", barPreviewWidth, barPreviewHeight)
			})
		}
	})
}

// playInBar starts or pauses an episode on the current page.
func (a *app) playInBar(i int) {
	a.stopWordAudio()
	if a.current != i || a.player == nil {
		a.selectEpisode(i)
	}
	p := a.player
	switch {
	case p == nil:
	case p.Playing():
		p.Pause()
	case !p.Ready():
		a.playWhenReady = true
	default:
		a.togglePlay()
	}
}

func percent(done, total int) int {
	return int(float32(done)/float32(max(total, 1))*100 + .5)
}

// continueButton is the round play button.
func continueButton(c *ui.Context, key, label string, onClick func()) {
	b := ui.ButtonBase(c.Key(key)).Label(label).Size(40, 40).Radius(20).Background(well).TextColor(ink).Transition(colorTransition)
	if b.Hovered() {
		b.Background(pressed)
	}
	if b.Children(func() { icon(c, "play", 16) }).Clicked() {
		onClick()
	}
}

func (a *app) playlistToggle(c *ui.Context) {
	b := ui.ButtonBase(c.Key("playlist")).Label("播放列表").Height(heightLarge).Padding(0, space3).Radius(radiusControl).TextColor(ink).Transition(colorTransition)
	if a.playlistOpen || b.Hovered() {
		b.Background(well)
	}
	b.Children(func() {
		ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
			icon(c, "history", 19)
			ui.Text(c, "播放列表").FontSize(fontBody).SingleLine()
		})
	})
	if b.Clicked() {
		a.playlistOpen = !a.playlistOpen
	}
}

// playlistPanel lists the episodes studied recently, newest first. Picking
// one continues its study.
func (a *app) playlistPanel(c *ui.Context, recent []int) {
	ui.Column(c.Key("playlist")).Width(playlistWidth).Background(canvas).Border(1, line).Radius(radiusCard).Shadow(0, 8, 24, 0, shadowOf(.12)).Children(func() {
		ui.Column(c).FillWidth().Padding(space3, space4).Gap(space1).BorderWidth(0, 0, 1, 0).BorderColor(line).Children(func() {
			title(c, "播放列表")
			caption(c, fmt.Sprintf("%d 个项目", len(recent)))
		})
		ui.Scroll(c.Key("playlist-scroll")).FillWidth().MaxHeight(playlistHeight).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for n, i := range recent {
					a.playlistRow(c, i, n == 0)
				}
			})
		})
	})
}

func (a *app) playlistRow(c *ui.Context, i int, playing bool) {
	item := a.items[i]
	done, total := progressOf(item)
	ui.Row(c.Key("playlist-row-"+item.Episode.ID)).FillWidth().Padding(space2, space3).Gap(space2).AlignItems(ui.Center).Background(rowFill(playing)).Children(func() {
		a.thumb(c, a.episodeThumb(item.Episode), "headphones", 64, 36)
		ui.Column(c).Grow(1).Gap(space1).Children(func() {
			ui.Text(c, item.Episode.Title).FontSize(fontSmall).LineHeight(lineHeight).MaxLines(2).TextAlign(ui.Start)
			caption(c, fmt.Sprintf("%s · 已学 %d%%", sourceLabel(item.Episode), percent(done, total))).SingleLine()
		})
		a.deleteControl(c, item.Episode)
		if a.confirmDelete != item.Episode.ID {
			continueButton(c, "playlist-play-"+item.Episode.ID, "学习 "+item.Episode.Title, func() { a.continueStudying(i) })
		}
	})
}

func rowFill(playing bool) ui.Color {
	if playing {
		return well
	}
	return ui.Color{}
}

// continueStudying opens an episode on the study page. The episode already
// open keeps its player, so playback goes on where it was.
func (a *app) continueStudying(i int) {
	if a.current != i || a.player == nil {
		a.selectEpisode(i)
	}
	a.showStudy()
	a.playlistOpen = false
}
