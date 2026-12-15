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
			a.homeTop(c)
			a.homeOutcomeRow(c)
			a.homeRecentSection(c)
			a.updatesSection(c)
		})
	})
}

// homeSplitMinWidth is the page width from which the card to continue and the
// review that is due stand side by side; narrower, the review is under it.
const homeSplitMinWidth float32 = 840

// homeTop is the head of the home page: the card that goes on with the
// practice and, when something is due, the review of the day, beside it in a
// wide window and under it in a narrow one. With nothing due the review is
// one quiet line.
func (a *app) homeTop(c *ui.Context) {
	h, known := a.homeReviewState(c)
	task := known && (h.sentences > 0 || h.words > 0)
	switch {
	case task && a.homeRoom(c) >= homeSplitMinWidth:
		ui.Row(c.Key("home-top")).FillWidth().Gap(space4).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(3).Basis(0).MinWidth(0).Children(func() { a.homePracticeCard(c, true) })
			ui.Column(c).Grow(2).Basis(0).MinWidth(280).MaxWidth(420).Children(func() { a.homeReviewCard(c, h, true) })
		})
	case task:
		ui.Column(c.Key("home-top")).FillWidth().Gap(space4).Children(func() {
			a.homePracticeCard(c, false)
			a.homeReviewCard(c, h, false)
		})
	default:
		a.homePracticeCard(c, false)
		if known {
			a.homeReviewIdle(c, h)
		}
	}
}

type homePractice struct {
	index, segment int
	position       float64
	resume         bool
}

// A saved session, not the current library selection, determines what can be
// continued. Active playback wins so opening the study page never swaps out its player.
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
	suggestion.resume = suggestion.segment > 0 || suggestion.position > segments[0].Start ||
		session.Drafts[session.SegmentID] != ""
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
	if !suggestion.resume {
		// Nothing has been practised yet: open at the suggested sentence.
		a.seek(suggestion.segment, false)
	}
	a.showStudy()
}

func (a *app) homePracticeCard(c *ui.Context, stretch bool) {
	suggestion := a.suggestedPractice()
	preparing := a.importing || a.visibleImportCount() > 0
	for _, item := range a.items {
		if item.Episode.Pending != nil && len(item.Episode.Segments) == 0 {
			preparing = true
		}
	}
	card := panel(c.Key("home-practice")).FillWidth().Padding(space5).Gap(space3)
	if stretch {
		card.FillHeight()
	}
	ground := surface
	if branded && suggestion.index >= 0 {
		ground = accentSoft
		card.Background(ground).BorderColor(withAlpha(accent, .3))
	}
	card.Children(func() {
		if suggestion.index >= 0 {
			a.homeMainCard(c, suggestion, preparing, ground)
			return
		}
		if len(a.items) == 0 && (a.firstLessonJob() != nil || !preparing) {
			a.firstLessonCard(c)
			return
		}
		switch {
		case preparing:
			ui.Icon(c, icons["headphones"]).Size(28, 28)
			ui.Text(c, "素材准备中").FontSize(fontHeading).Bold()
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
		default:
			emptyState(c, "headphones", "还没有可练习的素材", func() {
				ui.Row(c).Gap(space2).Wrap().Justify(ui.Center).Children(func() {
					button(c, "home-check-library", "查看已下载", "library", secondaryButton).OnClick(func() { a.page = pageLibrary })
					button(c, "home-other-import", "添加其他素材", "plus", primaryButton).OnClick(func() { a.page = pageImport })
				})
			})
		}
	})
}

// homeMainCard is the card of the episode to practise: its title first, then
// where it comes from and how it is practised, where the learner is, and the
// action that goes on.
func (a *app) homeMainCard(c *ui.Context, suggestion homePractice, preparing bool, ground ui.Color) {
	item := a.items[suggestion.index]
	card := a.homeCardOf(suggestion)
	ui.Row(c).FillWidth().Gap(space5).AlignItems(ui.Center).Children(func() {
		const coverHeight float32 = 128
		coverWidth := coverHeight
		if videoExts[strings.ToLower(filepath.Ext(item.Episode.MediaPath))] {
			coverWidth *= stageRatio
		}
		ui.Box(c.Key("home-practice-cover")).Size(coverWidth, coverHeight).Shrink(0).Label("练习素材封面").Children(func() {
			a.thumb(c, a.episodeThumb(item.Episode), "headphones", coverWidth, coverHeight)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(space3).Children(func() {
			homeTag(c, "continue-tag", "play", "继续学习", accent, ground)
			ui.Text(c, item.Episode.Title).FillWidth().FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, item.Episode.Title)).Bold().MaxLines(2).Tooltip(item.Episode.Title)
			caption(c, card.source).FillWidth().MaxLines(2)
			homeProgress(c, card)
			ui.Row(c).Wrap().Gap(space2).Children(func() {
				button(c, "home-practice-start", card.action, "play", primaryButton).OnClick(func() { a.startHomeRound(suggestion) })
				if card.free {
					button(c, "home-practice-free", "自由练习", "headphones", secondaryButton).Height(heightLarge).OnClick(func() { a.openFreePractice(suggestion) })
				}
				button(c, "home-practice-choose", "换一份素材", "library", secondaryButton).Height(heightLarge).OnClick(func() { a.page = pageLibrary })
			})
			if preparing {
				caption(c, "新素材仍在准备，可以先练习这份。")
			}
		})
	})
}

// homeTag is the small label that says what a card of the home page is: an
// icon and a word in one colour, on a wash of it.
func homeTag(c *ui.Context, key, glyph, text string, hue, ground ui.Color) {
	wash := mix(ground, hue, .12)
	fg := tuned(toRGB(hue), toRGB(ink), roleTextContrast, wash)
	ui.Row(c.Key(key + "-line")).FillWidth().Children(func() {
		ui.Row(c.Key(key)).Gap(space1).AlignItems(ui.Center).Padding(2, space2, 2, space2).Radius(space3).Background(wash).Children(func() {
			ui.Icon(c, icons[glyph]).Size(12, 12).TextColor(fg)
			ui.Text(c, text).FontSize(fontCaption).Bold().TextColor(fg).SingleLine()
		})
	})
}

// homeProgress shows where the learner is: the sentences of the round as a
// row of marks, the sentence they are on among them, or the whole episode as
// a bar, and the same in words under it.
func homeProgress(c *ui.Context, card homeCardModel) {
	ui.Column(c.Key("home-progress")).FillWidth().Gap(space2).Children(func() {
		switch {
		case card.roundSize > 0:
			roundMarks(c, card.roundDone, card.roundSize)
		case card.fraction > 0:
			ui.Box(c.Key("episode-bar")).FillWidth().MaxWidth(360).Children(func() { progressBar(c, card.fraction) })
		}
		ui.Text(c, card.progress).FillWidth().FontSize(fontBody).TextColor(muted).MaxLines(2)
	})
}

// roundMarks is one mark for each sentence of a round: done ones in the
// accent, the one the learner is on half lit, the rest empty.
func roundMarks(c *ui.Context, at, size int) {
	ui.Row(c.Key("round-marks")).FillWidth().MaxWidth(360).Gap(3).Children(func() {
		for i := range size {
			fill := well
			switch {
			case i < at-1:
				fill = accent
			case i == at-1:
				fill = withAlpha(accent, .45)
			}
			ui.Box(c.Key(i)).Grow(1).Height(6).Radius(3).Background(fill)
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
	if cover := a.materialCoverAddress(ep.ID); cover != "" {
		return cover
	}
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
			fill := ui.Box(c.Key("fill")).Grow(fraction).FillHeight().Background(accent)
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
		if len(a.shows) == 0 {
			// Nothing to check yet: the way to find something to subscribe to.
			ui.Row(c.Key("home-no-shows")).FillWidth().Gap(space3).AlignItems(ui.Center).Children(func() {
				title(c, "订阅更新")
				ui.Box(c).Grow(1)
				button(c, "home-find-shows", "浏览推荐订阅", "compass", secondaryButton).OnClick(a.openDiscover)
			})
			return
		}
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
			note(c, "订阅里没有待下载的新内容。")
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
// the episode itself. Clicking the card body opens its study page at once; the
// download icon prepares it in the background.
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
				if show != nil && a.libraryIndexOf(u.Item) < 0 {
					a.downloadControl(c, *show, u.Item)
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
					a.studyNow(*show, u.Item)
				}
			})
			if show != nil {
				ui.Box(c).FillWidth().Padding(0, space4, space3, space4).Children(func() { a.downloadLine(c, *show, u.Item) })
			}
		})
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
	if id != "" && a.course.ID == id {
		return &a.course
	}
	return nil
}
