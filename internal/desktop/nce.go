package desktop

import (
	"earloop/internal/library"
	"earloop/internal/source"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

// 新概念英语 is a course built into the app, not a subscription: it is listed
// in the sidebar for every region, cannot be unsubscribed from and has nothing
// to refresh. Its lessons are stored like the episodes of a show, so that
// importing, progress and the lesson list work as they do for a podcast.

// nceShowID is the identity of the course among the stored shows.
var nceShowID = source.FeedID(source.NCEFeedURL)

// nceAbout credits where the audio and subtitles come from.
const nceAbout = "路易·亚历山大《新概念英语》全四册：美音课文朗读，逐句中英对照字幕。音频与字幕来自 iChochy/NCE 项目，仅供个人学习。"

// isNCE reports whether a show is the built-in course.
func isNCE(show library.Show) bool { return show.ID == nceShowID }

// seedNCE stores the course's lessons. It runs at every start so that lessons
// added to the catalogue appear, while what was imported stays marked.
func (a *app) seedNCE() {
	feed := source.NCEFeed()
	feed.Profile.About = nceAbout
	show, items := newShow(source.NCEFeedURL, feed)
	if _, err := a.store.SaveShow(show, items); err != nil {
		a.reportError("新概念英语未能载入：" + err.Error())
	}
}

// splitCourse takes the built-in course out of the stored shows, which are the
// learner's subscriptions.
func splitCourse(stored []library.Show) (subscriptions []library.Show, course library.Show) {
	for _, show := range stored {
		if isNCE(show) {
			course = show
		} else {
			subscriptions = append(subscriptions, show)
		}
	}
	return subscriptions, course
}

// openNCE shows the lessons of the course.
func (a *app) openNCE() { a.openShow(nceShowID) }

// nceOpen reports whether the course's page is the one on screen.
func (a *app) nceOpen() bool { return a.page == pageShows && a.showID == nceShowID }

// bookSwitch chooses which of the four books the course lists; only one is
// shown at a time. It sits in the filter row, ahead of the other controls.
// Changing it starts the list from its top.
func (a *app) bookSwitch(c *ui.Context) {
	if i := segmented(c, "nce-book", source.NCEBookNames(), a.showFilter.book); i >= 0 && i != a.showFilter.book {
		a.showFilter.book = i
		a.showList = &ui.ListState{}
	}
}

// lessonScenes are the illustrations of a lesson of the course, which the
// stage shows in place of the record; nil for any other episode.
func (a *app) lessonScenes(ep study.Episode) []source.NCEScene {
	from, ok := a.imported[ep.ID]
	if !ok {
		return nil
	}
	return source.NCEScenes(from.Item.GUID)
}

// hasIllustration reports whether an episode is a lesson with pictures.
func (a *app) hasIllustration(ep study.Episode) bool { return len(a.lessonScenes(ep)) > 0 }

// illustrationSide is the longest side the scenes are decoded at: the stage is
// never wider, and each lesson keeps several of them in memory.
const illustrationSide = 960

// illustrationOf is the scene that goes with the sentence being studied, and
// its address. The scene after it is fetched ahead so that the story does not
// stall at a change; while the scene itself is still arriving, the one before
// it stays. The picture is nil until the first one has been fetched.
func (a *app) illustrationOf(ep study.Episode) (*ui.Bitmap, string) {
	scenes := a.lessonScenes(ep)
	at := a.segment().Start
	current := 0
	for i, scene := range scenes {
		if scene.At <= at+sceneTolerance {
			current = i
		}
	}
	if current+1 < len(scenes) {
		a.thumbImageAt(scenes[current+1].URL, illustrationSide)
	}
	for i := current; i >= 0; i-- {
		if bmp := a.thumbImageAt(scenes[i].URL, illustrationSide); bmp != nil {
			return bmp, scenes[i].URL
		}
	}
	return nil, ""
}

// sceneRatio is the width over the height of the illustrations (2760×1504).
const sceneRatio float32 = 2760.0 / 1504

// sceneTolerance lets a sentence whose subtitle starts a moment before the
// time a scene is listed at still belong to that scene.
const sceneTolerance = 0.3

// illustrationStage is the lesson's picture, which plays and pauses the sound
// as a video does. A change of scene fades like any other switch.
func (a *app) illustrationStage(c *ui.Context, pic *ui.Bitmap, scene string, ready, playing bool) {
	if pic == nil {
		ui.Box(c.Key("scene-loading")).Fill().Center().Children(func() { ui.Spinner(c) })
		return
	}
	ui.Box(c.Key("scene-" + scene)).Fill().Transition(practiceSwap).Children(func() {
		a.posterStage(c, pic, ready, playing)
	})
}

// The course's lessons are cards like a video channel's, as many across as
// the page has room for.
const (
	nceCardMinWidth float32 = 240
	nceCardMaxCols          = 4
)

// columnsFor is how many episodes of a subscription sit side by side: a
// channel's own count, and for built-in courses as many cards as fit.
func (a *app) columnsFor(c *ui.Context, show library.Show) int {
	if isBuiltinCourse(show) {
		return a.cardColumns(c, nceCardMinWidth, nceCardMaxCols)
	}
	if source.IsDouyinSpace(show.FeedURL) {
		return a.cardColumns(c, douyinCardMinWidth, douyinCardMaxCols)
	}
	return columnsOf(show)
}
