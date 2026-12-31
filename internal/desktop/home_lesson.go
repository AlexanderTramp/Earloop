package desktop

import (
	"fmt"
	"sync"

	"earloop/internal/library"
	"earloop/internal/source"
	"github.com/egoist/mygo/ui"
)

// firstLessonSize is how many sentences the first lesson asks for.
const firstLessonSize = 5

// firstLessonListing is the first lesson of the built-in course, as the course
// catalogue lists it: the lesson a learner with nothing yet practises. It is
// listed without a network.
var firstLessonListing = sync.OnceValues(func() (library.Show, library.ShowItem) {
	feed := source.NCEFeed()
	if len(feed.Items) == 0 {
		return library.Show{}, library.ShowItem{}
	}
	feed.Profile.About = nceAbout
	show, items := newShow(source.NCEFeedURL, feed)
	return show, items[0]
})

// isFirstLesson says that an episode is the first lesson of the course.
func (a *app) isFirstLesson(item library.Item) bool {
	_, lesson := firstLessonListing()
	return lesson.GUID != "" && a.imported[item.Episode.ID].Item.GUID == lesson.GUID
}

// startFirstLesson brings in the first lesson, which opens with a round of
// firstLessonSize sentences once it is ready (beginFirstLesson).
func (a *app) startFirstLesson() {
	show, lesson := firstLessonListing()
	if lesson.GUID == "" {
		return
	}
	a.firstLesson, a.firstLessonFailed = lesson.GUID, false
	a.waitFor(show, lesson, a.page)
}

// beginFirstLesson starts the first round on the first lesson once it has been
// imported. It acts only on the episode the import actually produced, and only
// if that is the one open on the study page and has not been practised: a
// lesson that arrived while something else was playing is left in the library.
func (a *app) beginFirstLesson(guid, episodeID string) {
	if a.firstLesson == "" || a.firstLesson != guid {
		return
	}
	a.firstLesson = ""
	item := a.item()
	if item == nil || episodeID == "" || item.Episode.ID != episodeID || a.page != pageStudy ||
		item.Session.Round != nil || len(item.Episode.Segments) == 0 {
		return
	}
	a.beginRound(firstLessonSize, false)
}

// dropFirstLesson forgets the first lesson that was being brought in, when its
// import was cancelled.
func (a *app) dropFirstLesson(guid string) {
	if a.firstLesson == guid {
		a.firstLesson, a.firstLessonFailed = "", false
	}
}

// failFirstLesson forgets the first lesson whose import failed, and keeps the
// failure to offer a retry.
func (a *app) failFirstLesson(guid string) {
	if a.firstLesson == guid {
		a.firstLesson, a.firstLessonFailed = "", true
	}
}

// firstLessonJob is the import of the first lesson that is waiting or running.
func (a *app) firstLessonJob() *importJob {
	_, lesson := firstLessonListing()
	for _, j := range a.jobs {
		if !j.cancelling && lesson.GUID != "" && j.item.GUID == lesson.GUID {
			return j
		}
	}
	return nil
}

// firstLessonCard is the home card of a learner with nothing yet: the lesson
// they would hear, with its source and cover, and the way to bring it in.
// While it is being downloaded the card stays and shows the progress; a
// failure offers a retry.
func (a *app) firstLessonCard(c *ui.Context) {
	show, lesson := firstLessonListing()
	if lesson.GUID == "" {
		return
	}
	job := a.firstLessonJob()
	if vibrantOn {
		card := ui.Row(c.Key("first-lesson")).FillWidth().Padding(24, 28).Gap(28).AlignItems(ui.Center).Radius(26).Clip()
		softCard(card)
		card.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(space2 + 2).AlignItems(ui.Start).Children(func() {
				ui.Row(c).Gap(space2).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Row(c).Padding(4, 11).Radius(999).Background(accentSoft).Children(func() {
						ui.Text(c, "新手起步").FontSize(11).Bold().TextColor(accentFg).SingleLine()
					})
					caption(c, show.Title+" · "+lesson.Description).SingleLine()
				})
				ui.Text(c, lesson.Title).FillWidth().FontSize(28).LetterSpacing(trackingFor(28, lesson.Title)).Bold().MaxLines(2).Tooltip(lesson.Title)
				ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icons["headphones"]).Size(14, 14).TextColor(muted)
					ui.Text(c, fmt.Sprintf("先练前 %d 句", firstLessonSize)).FontSize(fontBody).TextColor(muted)
				})
				switch {
				case job != nil:
					ui.Column(c.Key("first-lesson-progress")).FillWidth().MaxWidth(360).Gap(space2).Children(func() {
						note(c, job.status)
						if job.known {
							progressBar(c, float32(job.fraction))
						}
					})
					ui.Row(c).Wrap().Gap(space2).Children(func() {
						button(c, "first-lesson-cancel", "取消准备", "close", secondaryButton).Height(heightLarge).OnClick(func() { a.cancelJob(job) })
					})
				default:
					label := "下载并练习"
					if a.firstLessonFailed {
						label = "重试"
						note(c, "下载失败，请检查网络后重试。")
					}
					ui.Row(c).Wrap().Gap(space2).Margin(space1, 0, 0, 0).Children(func() {
						button(c, "home-first-lesson", label, "download", primaryButton).OnClick(a.startFirstLesson)
						button(c, "home-first-import", "选择其他素材", "plus", secondaryButton).Height(heightLarge).OnClick(func() { a.page = pageImport })
					})
				}
			})
			width, _ := c.Size()
			coverW := min(320, max(200, width*0.26))
			coverH := coverW * 0.62
			ui.Box(c.Key("first-lesson-cover")).Size(coverW, coverH).Radius(16).Clip().Shrink(0).Background(well).Center().
				Shadow(0, 10, 24, 0, withAlpha(ui.Hex("#171429"), .12)).Label("课程封面").Children(func() {
				a.fillThumb(c, itemThumb(&show, lesson), "headphones")
			})
		})
		return
	}
	side := workspaceCoverSide(a.homeRoom(c))
	ui.Row(c.Key("first-lesson")).FillWidth().Gap(space5).AlignItems(ui.Center).Children(func() {
		ui.Box(c.Key("first-lesson-cover")).Size(side, side).Shrink(0).Label("课程封面").Children(func() {
			a.thumb(c, itemThumb(&show, lesson), "headphones", side, side)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(space3).Children(func() {
			caption(c, show.Title+" · "+lesson.Description).FillWidth().MaxLines(2)
			ui.Text(c, lesson.Title).FillWidth().FontSize(fontDisplay).LetterSpacing(trackingFor(fontDisplay, lesson.Title)).Bold().MaxLines(2).Tooltip(lesson.Title)
			ui.Row(c).Gap(space2).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons["headphones"]).Size(14, 14).TextColor(muted)
				ui.Text(c, fmt.Sprintf("先练前 %d 句", firstLessonSize)).FontSize(fontBody)
			})
			switch {
			case job != nil:
				ui.Column(c.Key("first-lesson-progress")).FillWidth().MaxWidth(360).Gap(space2).Children(func() {
					note(c, job.status)
					if job.known {
						progressBar(c, float32(job.fraction))
					}
				})
				ui.Row(c).Wrap().Gap(space2).Children(func() {
					button(c, "first-lesson-cancel", "取消准备", "close", secondaryButton).Height(heightLarge).OnClick(func() { a.cancelJob(job) })
				})
			default:
				label := "下载并练习"
				if a.firstLessonFailed {
					label = "重试"
					note(c, "下载失败，请检查网络后重试。")
				}
				ui.Row(c).Wrap().Gap(space2).Children(func() {
					button(c, "home-first-lesson", label, "download", primaryButton).OnClick(a.startFirstLesson)
					button(c, "home-first-import", "选择其他素材", "plus", secondaryButton).Height(heightLarge).OnClick(func() { a.page = pageImport })
				})
			}
		})
	})
}
