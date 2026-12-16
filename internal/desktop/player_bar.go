package desktop

import (
	"fmt"
	"time"

	"earloop/internal/library"
	"earloop/internal/playback"
	"github.com/egoist/mygo/ui"
)

// The player bar sits under browsing pages; the study page has its own
// controls. It shows the episode studied last and the way back into it;
// the button on its right opens the playlist of recent episodes above it.

const (
	playerBarHeight  float32 = 72
	playlistMax              = 10 // episodes in the playlist
	barPreviewWidth  float32 = 88 // the preview the episode plays in, 16:9
	barPreviewHeight float32 = 50
	playlistWidth    float32 = 380
	playlistHeight   float32 = 340
)

// playerBarSwap slides the bar in from the bottom edge and back out as the
// study page opens and closes.
var playerBarSwap = ui.ElementTransition{
	Duration: 200 * time.Millisecond,
	Enter:    &ui.Motion{Opacity: 1, YPercent: 100},
	Exit:     &ui.Motion{Opacity: 1, YPercent: 100},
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
	fraction := float32(done) / float32(max(total, 1))
	var loaded *playback.Player
	if a.current == i {
		loaded = a.player
	}
	if loaded != nil && loaded.Duration() > 0 {
		fraction = min(1, float32(loaded.Position().Seconds()/loaded.Duration().Seconds()))
	}
	ui.Column(c.Key("player-bar")).Transition(playerBarSwap).FillWidth().Background(surface).BorderWidth(1, 0, 0, 0).BorderColor(line).Shadow(0, -6, 20, 0, shadowOf(.12)).Children(func() {
		progressBar(c, fraction)
		ui.Row(c).FillWidth().Height(playerBarHeight).Padding(0, space4).Gap(space3).AlignItems(ui.Center).Children(func() {
			a.barEpisode(c, i, item, loaded)
			caption(c, barProgress(done, total, loaded)).SingleLine()
			a.barPlayButton(c, i, loaded)
			a.playlistToggle(c, len(recent))
		})
	})
	if a.playlistOpen {
		ui.Box(c).Absolute().Right(space4).Bottom(playerBarHeight + space2).Children(func() { a.playlistPanel(c, recent) })
	}
}

// barProgress is the text on the right of the bar: the time while the
// episode is loaded, otherwise how far the study has got.
func barProgress(done, total int, loaded *playback.Player) string {
	if loaded != nil && loaded.Duration() > 0 {
		return clock(loaded.Position().Seconds()) + " / " + clock(loaded.Duration().Seconds())
	}
	return fmt.Sprintf("已学 %d%% · 第 %d / %d 句", percent(done, total), done, total)
}

// barEpisode is the left part of the bar: the preview, the title, and the
// sentence the study stopped at. Playing happens in the preview; clicking it
// opens the study page.
func (a *app) barEpisode(c *ui.Context, i int, item library.Item, loaded *playback.Player) {
	ui.ButtonBase(c.Key("recent-" + item.Episode.ID)).Label("继续学习 " + item.Episode.Title).Grow(1).Height(playerBarHeight - space3).Radius(radiusControl).Children(func() {
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			a.barPreview(c, item, loaded)
			ui.Column(c).Grow(1).Gap(space1).Children(func() {
				ui.Text(c, item.Episode.Title).FontSize(fontBody).Bold().SingleLine().TextAlign(ui.Start)
				caption(c, currentSentence(item)).SingleLine()
			})
		})
	}).OnClick(func() { a.continueStudying(i) })
}

// barPreview is the picture on the left of the bar: the playing video, or the
// episode's cover. Pointing at it shows an expand icon, since clicking it opens
// the study page.
func (a *app) barPreview(c *ui.Context, item library.Item, loaded *playback.Player) {
	preview := ui.Box(c.Key("bar-preview")).Size(barPreviewWidth, barPreviewHeight).Radius(radiusControl).Clip()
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

// barPlayButton plays or pauses the episode in the bar's own preview, without
// leaving the page. An episode that is not open yet is opened first.
func (a *app) barPlayButton(c *ui.Context, i int, loaded *playback.Player) {
	label, name := "播放这一集", "play"
	if loaded != nil && loaded.Playing() {
		label, name = "暂停", "pause"
	}
	b := ui.ButtonBase(c.Key("bar-play")).Label(label).Size(40, 40).Radius(20).Background(well).TextColor(ink).Transition(colorTransition)
	if b.Hovered() {
		b.Background(pressed)
	}
	if b.Children(func() { icon(c, name, 16) }).Clicked() {
		a.playInBar(i)
	}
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

// currentSentence is the sentence a study stopped at, or where the episode
// is from when it has none.
func currentSentence(item library.Item) string {
	for _, s := range item.Episode.Segments {
		if s.ID == item.Session.SegmentID && s.Text != "" {
			return s.Text
		}
	}
	return sourceLabel(item.Episode)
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

// playlistToggle is the button that opens and closes the playlist; a badge
// counts the episodes in it.
func (a *app) playlistToggle(c *ui.Context, count int) {
	ui.Box(c).Size(40, 40).Children(func() {
		b := toneIconAction(c, "playlist", "播放列表", "queue", onCanvas()).Size(40, 40).Radius(20)
		if a.playlistOpen {
			b.Background(well).TextColor(ink)
		}
		if b.Clicked() {
			a.playlistOpen = !a.playlistOpen
		}
		ui.Box(c).Absolute().Top(0).Right(0).MinWidth(16).Height(16).Padding(0, 4).Radius(8).Background(accent).Center().Children(func() {
			ui.Text(c, fmt.Sprint(count)).FontSize(fontCaption).TextColor(onAccent).SingleLine()
		})
	})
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
