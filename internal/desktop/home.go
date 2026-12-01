package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

const updateEntries = 20 // subscription episodes shown under 订阅更新

// homePage puts the next real practice ahead of subscription discovery.
func (a *app) homePage(c *ui.Context) {
	ui.Scroll(c.Key("home-scroll")).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(space5).Padding(0, space3, space5, 0).Children(func() {
			a.homePracticeCard(c)
			a.updatesSection(c)
		})
	})
}

type homePractice struct {
	index, segment int
	position       float64
	resume         bool
}

// A saved session, not the current library selection, determines what can be
// continued. Active playback wins so opening focus never swaps out its player.
func (a *app) suggestedPractice() homePractice {
	best := homePractice{index: -1}
	for i := range a.items {
		candidate := practiceSuggestion(a.items[i])
		candidate.index = i
		playing := i == a.current && a.player != nil && a.player.Playing()
		if playing {
			candidate.resume = true
			if a.pendingSeek == nil && time.Now().After(a.seekSettles) {
				candidate.position = a.player.Position().Seconds()
				candidate.segment = max(0, study.SegmentAt(a.items[i].Episode.Segments, candidate.position))
				segments, practice := a.items[i].Episode.Segments, a.items[i].Session.Practice
				if len(segments) > 0 && practice != nil {
					if practice.Completed {
						candidate.position = segments[candidate.segment].Start
					} else if start, end, valid := study.PracticeIndices(segments, practice); valid &&
						(candidate.segment < start || candidate.segment > end || candidate.position < segments[start].Start || candidate.position > segments[end].End) {
						candidate.segment, candidate.position = start, segments[start].Start
					}
				}
			}
		}
		if best.index >= 0 && !playing &&
			(!candidate.resume && best.resume || candidate.resume == best.resume && a.items[i].Updated <= a.items[best.index].Updated) {
			continue
		}
		if !a.homePracticeReady(i) {
			continue
		}
		best = candidate
		if playing {
			break
		}
	}
	return best
}

func practiceSuggestion(item library.Item) homePractice {
	segments, session := item.Episode.Segments, item.Session
	suggestion := homePractice{}
	if len(segments) == 0 {
		return suggestion
	}
	for i := range segments {
		if segments[i].ID == session.SegmentID {
			suggestion.segment = i
			break
		}
	}
	suggestion.position = max(segments[suggestion.segment].Start, session.Position)
	start, end, valid := study.PracticeIndices(segments, session.Practice)
	if session.Practice != nil && session.Practice.Completed {
		suggestion.segment = 0
		if valid && end+1 < len(segments) {
			suggestion.segment = end + 1
		}
		suggestion.position = segments[suggestion.segment].Start
		return suggestion
	}
	if valid {
		suggestion.resume = session.Practice != nil && session.Practice.Started ||
			suggestion.segment > start || suggestion.position > segments[start].Start ||
			session.Drafts[session.SegmentID] != ""
		if session.Practice != nil && (suggestion.segment < start || suggestion.segment > end ||
			suggestion.position > segments[end].End) {
			suggestion.segment, suggestion.position = start, segments[start].Start
		}
	}
	return suggestion
}

func (a *app) homePracticeReady(i int) bool {
	if i < 0 || i >= len(a.items) {
		return false
	}
	ep := a.items[i].Episode
	if len(ep.Segments) == 0 || ep.MediaPath == "" {
		return false
	}
	if i == a.current && (a.media != mediaUsable || a.player != nil && a.player.Err() != nil) {
		return false
	}
	info, err := os.Stat(ep.MediaPath)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0 &&
		(ep.MediaModified == 0 || info.Size() == ep.MediaSize && info.ModTime().UnixNano() == ep.MediaModified)
}

func (a *app) openHomePractice(suggestion homePractice) {
	if !a.homePracticeReady(suggestion.index) {
		a.notice = "这份素材暂时无法练习，请在已下载中检查媒体和字幕。"
		return
	}
	if suggestion.index != a.current || a.player == nil {
		a.selectEpisode(suggestion.index)
	}
	if a.current != suggestion.index || a.media != mediaUsable {
		return
	}
	if a.player == nil {
		a.notice = "媒体仍在准备，准备好后再开始练习。"
		return
	}
	if !suggestion.resume && a.item().Session.Practice == nil {
		// Nothing has been practised yet: open the normal playback page at the
		// suggested sentence. The 普通 / 专注 switch leads on into focus.
		a.seek(suggestion.segment, false)
		a.showStudy()
		return
	}
	item := a.item()
	if practice := item.Session.Practice; practice != nil && practice.Completed {
		if !a.startPractice(suggestion.segment) {
			return
		}
	} else if _, _, valid := study.PracticeIndices(item.Episode.Segments, practice); practice == nil || !valid {
		// Legacy sessions have a real sentence, timestamp and draft, but no
		// frozen range yet. Entering focus must not seek away from that place.
		item.Session.Practice = study.SelectPracticeRange(item.Episode.Segments, suggestion.segment)
		item.Session.Practice.Started = suggestion.resume
	}
	a.enterFocus()
}

func (a *app) homePracticeCard(c *ui.Context) {
	suggestion := a.suggestedPractice()
	preparing := a.importing || a.visibleImportCount() > 0
	for _, item := range a.items {
		if item.Episode.Pending != nil && len(item.Episode.Segments) == 0 {
			preparing = true
		}
	}
	panel(c.Key("home-practice")).FillWidth().Padding(space5).Gap(space3).Children(func() {
		if suggestion.index >= 0 {
			item := a.items[suggestion.index]
			label := "开始练一段"
			if suggestion.resume {
				label = "继续上次练习"
			}
			heading := "挑一份素材，练一小段"
			if suggestion.resume {
				heading = "接着上次的位置"
			}
			ui.Row(c).FillWidth().Gap(space5).AlignItems(ui.Center).Children(func() {
				const coverHeight float32 = 112
				coverWidth := coverHeight
				if videoExts[strings.ToLower(filepath.Ext(item.Episode.MediaPath))] {
					coverWidth *= stageRatio
				}
				ui.Box(c.Key("home-practice-cover")).Size(coverWidth, coverHeight).Shrink(0).Label("练习素材封面").Children(func() {
					a.thumb(c, a.episodeThumb(item.Episode), "headphones", coverWidth, coverHeight)
				})
				ui.Column(c).Grow(1).MinWidth(0).Gap(space3).Children(func() {
					caption(c, heading)
					ui.Text(c, item.Episode.Title).FillWidth().FontSize(fontHeading).Bold().MaxLines(2)
					caption(c, sourceLabel(item.Episode)).FillWidth().MaxLines(2)
					ui.Text(c, fmt.Sprintf("第 %d / %d 句 · %s", suggestion.segment+1, len(item.Episode.Segments), clock(suggestion.position))).FontSize(fontBody).TextColor(muted)
					ui.Row(c).Wrap().Gap(space2).Children(func() {
						button(c, "home-practice-start", label, "play", primaryButton).OnClick(func() { a.openHomePractice(suggestion) })
						button(c, "home-practice-choose", "换一份素材", "library", secondaryButton).Height(heightLarge).OnClick(func() { a.page = pageLibrary })
						a.homeReviews(c)
					})
					if preparing {
						caption(c, "新素材仍在准备，可以先练习这份。")
					}
				})
			})
			return
		}
		ui.Icon(c, icons["headphones"]).Size(28, 28)
		a.homeReviews(c)
		switch {
		case preparing:
			ui.Text(c, "素材准备中").FontSize(fontHeading).Bold()
			note(c, "下载和字幕准备完成后，就能开始练习。")
			if a.importing && a.importStatus != "" {
				caption(c, a.importStatus).MaxLines(2)
			}
			for _, job := range a.jobs {
				if job.cancelling {
					continue
				}
				caption(c, job.item.Title+" · "+job.status).MaxLines(2)
			}
			for _, item := range a.items {
				if item.Episode.Pending != nil && len(item.Episode.Segments) == 0 {
					caption(c, item.Episode.Title+" · 字幕准备中").MaxLines(2)
				}
			}
			button(c, "home-pending-import", "添加其他素材", "plus", secondaryButton).OnClick(func() { a.page = pageImport })
		case len(a.items) == 0:
			ui.Text(c, "从一份真实的英语开始").FontSize(fontHeading).Bold()
			note(c, "添加音视频和配套字幕，开始第一段练习。")
			button(c, "home-first-import", "添加第一份素材", "plus", primaryButton).OnClick(func() { a.page = pageImport })
		default:
			ui.Text(c, "还没有可练习的素材").FontSize(fontHeading).Bold()
			note(c, "已有素材的媒体或字幕尚不可用。学习记录仍保留在已下载中。")
			ui.Row(c).Gap(space2).Children(func() {
				button(c, "home-check-library", "查看已下载", "library", secondaryButton).OnClick(func() { a.page = pageLibrary })
				button(c, "home-other-import", "添加其他素材", "plus", secondaryButton).OnClick(func() { a.page = pageImport })
			})
		}
	})
}

// recentItems returns the library indices of the n most recently studied
// episodes.
func (a *app) recentItems(n int) []int {
	order := make([]int, len(a.items))
	for i := range order {
		order[i] = i
	}
	// Insertion sort: the library is small and mostly sorted already.
	for i := 1; i < len(order); i++ {
		for j := i; j > 0 && a.items[order[j]].Updated > a.items[order[j-1]].Updated; j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	return order[:min(n, len(order))]
}

// episodeThumb is the cover of a library episode: the video's own cover (the
// one its subscription lists, such as a YouTube thumbnail), a frame of a
// video file when it has none, and for audio the cover of its show. Audio the
// user imported from a file has no cover.
func (a *app) episodeThumb(ep study.Episode) string {
	from, ok := a.imported[ep.ID]
	if ok {
		if cover := videoCover(from.Item); cover != "" {
			return cover
		}
	}
	if videoExts[strings.ToLower(filepath.Ext(ep.MediaPath))] {
		return framePrefix + ep.MediaPath
	}
	if ok {
		return itemThumb(a.showByID(from.ShowID), from.Item)
	}
	return ""
}

// progressOf reports the 1-based current sentence and the sentence count.
func progressOf(item library.Item) (done, total int) {
	total = len(item.Episode.Segments)
	for i, s := range item.Episode.Segments {
		if s.ID == item.Session.SegmentID {
			return i + 1, total
		}
	}
	return min(1, total), total
}

// progressBar draws a thin track filled to fraction in [0, 1].
func progressBar(c *ui.Context, fraction float32) {
	ui.Row(c).FillWidth().Height(3).Background(well).Radius(2).Clip().Children(func() {
		if fraction > 0 {
			fill := ui.Box(c.Key("fill")).Grow(fraction).FillHeight().Background(ink)
			if rainbowOn {
				fill.LinearGradient(rainbowGradient(90))
			}
		}
		ui.Box(c.Key("rest")).Grow(max(1-fraction, .001))
	})
}

// updatesSection lists subscription episodes that are not imported yet.
func (a *app) updatesSection(c *ui.Context) {
	ui.Column(c).FillWidth().Gap(space2).Children(func() {
		// The heading, when the feeds were last checked and the actions share one row.
		ui.Row(c).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
			title(c, "订阅更新")
			ui.Box(c).Grow(1)
			caption(c, a.lastCheckText())
			label := "检查全部更新"
			if a.refreshing {
				label = "正在检查…"
			}
			if button(c, "home-refresh", label, "refresh", secondaryButton).Disabled(a.refreshing).Clicked() {
				a.refreshAllShows(true)
			}
			if button(c, "home-all-shows", fmt.Sprintf("全部订阅  %d", len(a.shows)), "chevron", secondaryButton).Clicked() {
				a.page = pageShows
				a.showID = ""
			}
		})
		if len(a.updates) == 0 {
			if len(a.shows) == 0 {
				note(c, "还没有订阅。在左侧「添加素材」里添加 RSS、YouTube 频道或播放列表。")
			} else {
				note(c, "订阅里没有待下载的新内容。")
			}
			return
		}
		day := "\x00"
		for _, u := range a.updates {
			t, ok := published(u.Item)
			if heading := updateDay(t, ok); heading != day {
				day = heading
				ui.Text(c, heading).FontSize(fontBody).Bold().TextColor(muted).Padding(space3, 0, space1, space1)
			}
			a.updateCard(c, u, t, ok)
		}
	})
}

// updateDay titles the group of updates published on one day.
func updateDay(t time.Time, ok bool) string {
	if !ok {
		return "更早"
	}
	return t.Format("2006-01-02")
}

// updateCard is one new episode in the feed: who published it and when, then
// the episode itself. Clicking either the card body or 下载 downloads it.
func (a *app) updateCard(c *ui.Context, u library.RecentItem, t time.Time, dated bool) {
	show := a.showByID(u.ShowID)
	name := ""
	if show != nil {
		name = show.Title
	}
	cover := ""
	if show != nil {
		cover = show.Cover
	}
	kind := "音频更新"
	if isVideo(u.Item) {
		kind = "视频更新"
	}
	if dated {
		kind = t.Format("15:04") + " · " + kind
	}
	ui.Box(c.Key("update-" + u.ShowID + u.Item.GUID)).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Background(canvas).Border(1, line).Radius(radiusCard).Clip().Children(func() {
			ui.Row(c).FillWidth().Gap(space3).Padding(space4, space4, space2, space4).AlignItems(ui.Center).Children(func() {
				a.avatar(c, cover, "rss", 40)
				ui.Column(c).Grow(1).Children(func() {
					link := ui.Text(c.Key("update-show-"+u.ShowID+u.Item.GUID), name).FontSize(fontBody).Bold().SingleLine().Cursor(ui.CursorPointer)
					if link.Hovered() {
						link.DottedUnderline()
					}
					if link.Clicked() && show != nil {
						a.openShow(show.ID)
					}
					caption(c, kind).SingleLine()
				})
				if button(c, "update-import-"+u.ShowID+u.Item.GUID, "下载", "download", secondaryButton).Clicked() && show != nil {
					a.importItem(*show, u.Item)
				}
			})
			listRowPlain(c, u.Item.Title, func() {
				ui.Row(c).FillWidth().Gap(space4).Children(func() {
					a.thumb(c, itemThumb(show, u.Item), "headphones", 128, 72)
					ui.Column(c).Grow(1).Gap(space1).Children(func() {
						ui.Text(c, u.Item.Title).FontSize(fontTitle).LineHeight(lineHeight).MaxLines(2)
						caption(c, a.itemMeta(u.Item)).MaxLines(2)
					})
				})
			}).OnClick(func() {
				if show != nil {
					a.importItem(*show, u.Item)
				}
			})
		})
		a.jobOverlay(c, u.ShowID, u.Item.GUID)
	})
}

// listRowPlain is a full width, borderless button for the body of a card.
func listRowPlain(c *ui.Context, label string, body func()) ui.Element {
	b := ui.ButtonBase(c).FillWidth().Padding(space2, space4, space4, space4).Label(label)
	if b.Hovered() {
		b.Background(surface)
	}
	return b.Children(body)
}

func (a *app) showByID(id string) *library.Show {
	for i := range a.shows {
		if a.shows[i].ID == id {
			return &a.shows[i]
		}
	}
	return nil
}
