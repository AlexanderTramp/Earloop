package desktop

import (
	"earloop/internal/library"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// episodeSeconds is how long an imported episode is: the end of its last
// sentence once the transcript is complete, else the length speech recognition
// was told, and 0 when neither is known.
func episodeSeconds(ep study.Episode) float64 {
	if ep.Pending != nil {
		return ep.Pending.Total
	}
	if n := len(ep.Segments); n > 0 {
		return ep.Segments[n-1].End
	}
	return 0
}

// itemSeconds is how long a listed episode is: what the listing says, else
// what is known of it once it is in the library.
func (a *app) itemSeconds(item library.ShowItem) float64 {
	if item.Duration > 0 {
		return item.Duration
	}
	if i := a.libraryIndexOf(item); i >= 0 {
		return episodeSeconds(a.items[i].Episode)
	}
	return 0
}

// durationText is a length as the player shows it, or "" when it is not known.
func durationText(seconds float64) string {
	if seconds <= 0 {
		return ""
	}
	return clock(seconds)
}

// durationBadge is the length laid over the foot of a picture, as on a video
// site, so that it takes no line of its own.
func durationBadge(c *ui.Context, text string) {
	if text == "" {
		return
	}
	ui.Text(c, text).Font("monospace").FontSize(fontCaption).TextColor(onInk).SingleLine().Padding(1, space1).
		Absolute().Right(space2).Bottom(space2).Background(ui.RGBA(0, 0, 0, .65)).Radius(space1)
}
