package desktop

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"earloop/internal/library"
	"earloop/internal/source"
)

// episodeFilter narrows the episode list of a subscription.
type episodeFilter int

const (
	filterAll episodeFilter = iota
	filterUnfinished
	filterWatched
	filterSubtitled
	filterDownloaded
)

var filterNames = []string{"全部", "未看完", "已看", "有字幕"}

// showFilter is what the viewer has asked of a subscription's episode list.
type showFilter struct {
	biliOrder int
	kind      episodeFilter
	query     string
	// book is the book of the course shown, as an index into the four books;
	// the course lists one book at a time.
	book  int
	year  int // the year the calendar shows
	month int // 1-12 narrows the list to that month; 0 means the whole year
	// calendar is whether the month calendar is open.
	calendar bool
}

// columnsOf is how many episodes sit side by side in a subscription's page.
func columnsOf(show library.Show) int { return layoutOf(show).columns }

// showRowKind says what one row of the subscription page is.
type showRowKind int

const (
	rowHead showRowKind = iota
	rowCalendar
	rowFilters
	rowEpisodes
	rowMore
	rowNothing
)

// showRow is one row of the subscription page, which scrolls as one list.
type showRow struct {
	kind  showRowKind
	text  string // the reason nothing is listed
	items []int  // indices into the show's episodes, for rowEpisodes
}

func (r showRow) key() string {
	return fmt.Sprintf("%d/%s/%v", r.kind, r.text, r.items)
}

// published is when an episode came out, in the viewer's time zone.
func published(item library.ShowItem) (time.Time, bool) {
	if item.Published <= 0 {
		return time.Time{}, false
	}
	return time.Unix(item.Published, 0).In(time.Local), true
}

// watched reports whether an imported episode was studied to its last sentence.
func (a *app) watched(item library.ShowItem) bool {
	i := a.libraryIndexOf(item)
	if i < 0 {
		return false
	}
	done, total := progressOf(a.items[i])
	return total > 0 && done >= total
}

func (a *app) libraryIndexOf(item library.ShowItem) int {
	if item.EpisodeID == "" {
		return -1
	}
	return a.libraryIndex(item.EpisodeID)
}

// hasSubtitles reports whether the listing carries subtitles or the episode is
// in the library, which has them by construction.
func (a *app) hasSubtitles(item library.ShowItem) bool {
	return item.TranscriptURL != "" || a.libraryIndexOf(item) >= 0
}

func (a *app) matches(item library.ShowItem, f showFilter) bool {
	if book, ok := source.NCEBookOf(item.GUID); ok && book != f.book {
		return false
	}
	switch f.kind {
	case filterUnfinished:
		if a.watched(item) {
			return false
		}
	case filterWatched:
		if !a.watched(item) {
			return false
		}
	case filterSubtitled:
		if !a.hasSubtitles(item) {
			return false
		}
	case filterDownloaded:
		if a.libraryIndexOf(item) < 0 {
			return false
		}
	}
	if q := strings.ToLower(strings.TrimSpace(f.query)); q != "" {
		if !strings.Contains(strings.ToLower(item.Title+"\n"+item.Description), q) {
			return false
		}
	}
	if f.month > 0 {
		t, ok := published(item)
		if !ok || t.Year() != f.year || int(t.Month()) != f.month {
			return false
		}
	}
	return true
}

// showRows lays out the whole subscription page: the channel's heading, the
// filter bar, the month calendar when open, the matching episodes in rows of
// columns, and a way to load older ones when the source has them.
func (a *app) showRows(items []library.ShowItem, f showFilter, columns int, more bool) []showRow {
	rows := []showRow{{kind: rowHead}, {kind: rowFilters}}
	if f.calendar {
		rows = append(rows, showRow{kind: rowCalendar})
	}
	var shown []int
	for i, item := range items {
		if a.matches(item, f) {
			shown = append(shown, i)
		}
	}
	if f.biliOrder == 1 {
		sort.SliceStable(shown, func(i, j int) bool { return items[shown[i]].Views > items[shown[j]].Views })
	}
	for start := 0; start < len(shown); start += columns {
		rows = append(rows, showRow{kind: rowEpisodes, items: shown[start:min(start+columns, len(shown))]})
	}
	if more {
		rows = append(rows, showRow{kind: rowMore})
	}
	if len(shown) == 0 && !more {
		reason := "没有符合条件的单集"
		if len(items) == 0 {
			reason = "还没有单集。"
		}
		rows = append(rows, showRow{kind: rowNothing, text: reason})
	}
	return rows
}

// agoText dates an episode: recent ones relative to now, older ones by day.
func agoText(t time.Time, now time.Time) string {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, now.Location())
	days := int(today.Sub(day).Hours()/24 + .5)
	switch {
	case days <= 0:
		return "今天"
	case days == 1:
		return "昨天"
	case days < 7:
		return fmt.Sprintf("%d 天前", days)
	case t.Year() == now.Year():
		return fmt.Sprintf("%d月%d日", int(t.Month()), t.Day())
	}
	return fmt.Sprintf("%d年%d月%d日", t.Year(), int(t.Month()), t.Day())
}

// yearSpan is the first and last year any episode was published in; both are
// the current year when none has a date.
func yearSpan(items []library.ShowItem, now time.Time) (first, last int) {
	first, last = now.Year(), now.Year()
	seen := false
	for _, item := range items {
		t, ok := published(item)
		if !ok {
			continue
		}
		if !seen {
			first, last, seen = t.Year(), t.Year(), true
		}
		first, last = min(first, t.Year()), max(last, t.Year())
	}
	return first, last
}

// anyDated reports whether any episode says when it was published.
func anyDated(items []library.ShowItem) bool {
	for _, item := range items {
		if _, ok := published(item); ok {
			return true
		}
	}
	return false
}

// monthCounts counts the episodes published in each month of a year.
func monthCounts(items []library.ShowItem, year int) (counts [12]int) {
	for _, item := range items {
		if t, ok := published(item); ok && t.Year() == year {
			counts[t.Month()-1]++
		}
	}
	return counts
}

// isVideo guesses from the listing whether an episode has pictures.
func isVideo(item library.ShowItem) bool {
	if _, ok := source.VideoOf(item.AudioURL); ok {
		return true
	}
	url := strings.ToLower(item.AudioURL)
	if i := strings.IndexAny(url, "?#"); i >= 0 {
		url = url[:i]
	}
	for _, ext := range []string{".mp4", ".m4v", ".mov", ".webm"} {
		if strings.HasSuffix(url, ext) {
			return true
		}
	}
	return false
}

// viewsText says how often a video was watched, in Chinese units; it is empty
// when the feed does not say.
func viewsText(n int64) string {
	switch {
	case n <= 0:
		return ""
	case n < 10000:
		return fmt.Sprintf("%d次观看", n)
	case n < 100000000:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/10000), ".0") + "万次观看"
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/100000000), ".0") + "亿次观看"
}
