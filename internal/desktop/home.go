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

// homeSplitMinWidth is the page width from which the practice and today's
// review stand side by side; narrower, the review is under it.
const homeSplitMinWidth float32 = 840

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

// homePreparing says that something is still being prepared for the library.
func (a *app) homePreparing() bool {
	preparing := a.importing || a.visibleImportCount() > 0
	for _, item := range a.items {
		if item.Episode.Pending != nil && len(item.Episode.Segments) == 0 {
			preparing = true
		}
	}
	return preparing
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

// progressBar draws a track filled to fraction in [0, 1]. In the vibrant
// theme it renders as a chunky glossy energy bar with a top specular highlight.
func progressBar(c *ui.Context, fraction float32) {
	height := float32(3)
	rad := float32(2)
	track := well
	if vibrantOn {
		height = 14
		rad = 999
		if !appDark {
			track = ui.Hex("#ECE8F8")
		}
	}
	ui.Row(c).FillWidth().Height(height).Background(track).Radius(rad).Clip().Children(func() {
		if fraction > 0 {
			fill := ui.Box(c.Key("fill")).Grow(fraction).FillHeight().Background(accent).Radius(rad)
			switch {
			case rainbowOn:
				fill.LinearGradient(rainbowGradient(90))
			case vibrantOn:
				fill.LinearGradient(vibrantPrimaryGrad(90)).Children(func() {
					ui.Box(c.Key("gloss")).Absolute().Top(2).Left(6).Right(6).Height(3).Radius(999).Background(withAlpha(ui.Hex("#FFFFFF"), .38))
				})
			}
		}
		ui.Box(c.Key("rest")).Grow(max(1-fraction, .001))
	})
}

// roundMarks is one mark for each sentence of a round: done ones in the
// accent, the one the learner is on half lit, the rest empty.
func roundMarks(c *ui.Context, at, size int) {
	h := float32(6)
	rad := float32(3)
	gap := float32(3)
	if vibrantOn {
		h = 12
		rad = 999
		gap = 6
	}
	ui.Row(c.Key("round-marks")).FillWidth().MaxWidth(360).Gap(gap).Children(func() {
		for i := range size {
			b := ui.Box(c.Key(i)).Grow(1).Height(h).Radius(rad)
			switch {
			case i < at-1 && vibrantOn:
				b.LinearGradient(vibrantPrimaryGrad(90))
			case i < at-1:
				b.Background(accent)
			case i == at-1:
				b.Background(withAlpha(accent, .45))
			default:
				b.Background(well)
			}
		}
	})
}

// homeTextLink is the quiet text action with a chevron that heads a section,
// such as 播放记录 or 检查全部更新.
func homeTextLink(c *ui.Context, key, label, name string, onClick func()) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(name).Height(heightControl).Padding(0, space2).Gap(space1).Radius(radiusControl).TextColor(muted)
	if b.Hovered() {
		b.Background(well).TextColor(ink)
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(fontSmall).SingleLine()
		ui.Icon(c, icons["chevron"]).Size(12, 12).TextColor(muted)
	})
	if b.Clicked() {
		onClick()
	}
	return b
}

func (a *app) showByID(id string) *library.Show {
	for i := range a.shows {
		if a.shows[i].ID == id {
			return &a.shows[i]
		}
	}
	if id != "" {
		if s, ok := a.courses[id]; ok {
			return &s
		}
		if a.course.ID == id {
			return &a.course
		}
	}
	return nil
}

// homeUpdateMeta describes a subscription update as the compact list shows it:
// when it came out and, when known, how long it is.
func homeUpdateMeta(item library.ShowItem, seconds float64, now time.Time) string {
	var when string
	if t, ok := published(item); ok {
		y1, m1, d1 := now.Date()
		y2, m2, d2 := t.Date()
		switch {
		case y1 == y2 && m1 == m2 && d1 == d2:
			when = "今天"
		default:
			y3, m3, d3 := t.AddDate(0, 0, 1).Date()
			if y1 == y3 && m1 == m3 && d1 == d3 {
				when = "昨天"
			} else {
				when = t.Format("01-02")
			}
		}
	}
	if length := homeMinutes(seconds); length != "" {
		if when == "" {
			return length
		}
		return when + " · " + length
	}
	if when == "" {
		return "订阅更新"
	}
	return when
}

func homeMinutes(seconds float64) string {
	if seconds <= 0 {
		return ""
	}
	return fmt.Sprintf("%d 分钟", max(1, int(seconds/60+.5)))
}
