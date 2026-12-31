package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// An empty library still has one useful destination: the built-in first
// lesson. It uses the home page's import intent so leaving cancels navigation.
func (a *app) emptyLibrary(c *ui.Context) {
	width, _ := c.Size()
	size := float32(302)
	maxWidth := float32(952)
	if width < 1200 {
		size, maxWidth = 252, 776
	}
	ui.Scroll(c.Key("empty-library")).Grow(1).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MaxWidth(maxWidth).Gap(space5).Padding(space3, 0, space5, 0).Children(func() {
				if !vibrantOn || len(a.groups) > 0 {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						if !vibrantOn {
							ui.Text(c, "素材库").FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, "素材库")).Bold().Grow(1)
						} else {
							ui.Box(c).Grow(1)
						}
						if len(a.groups) > 0 {
							button(c, "manage-groups", "管理分组", "", secondaryButton).Height(heightLarge).
								FocusBind(&a.groupUI.editor.focus, "manage-groups").OnClick(a.toggleGroupManage)
						}
					})
				}
				a.manageGroups(c)
				ui.Row(c).FillWidth().Gap(space5 * 2).AlignItems(ui.Center).Children(func() {
					ui.Box(c.Key("library-art")).Size(size, size).Draw(drawLibraryFolder)
					ui.Column(c).Grow(1).Gap(space5).Children(func() {
						ui.Text(c, "素材库里还没有内容").FontSize(fontDisplay).Bold()
						ui.Row(c).Gap(space3).Children(func() {
							button(c, "empty-import", "添加素材", "plus", primaryButton).MinWidth(136).OnClick(func() { a.page = pageImport })
							button(c, "empty-discover", "推荐订阅", "compass", secondaryButton).Height(heightLarge).OnClick(a.openDiscover)
						})
					})
				})
				divider(c)
				a.libraryFirstLesson(c)
			})
		})
	})
}

func (a *app) libraryFirstLesson(c *ui.Context) {
	show, lesson := firstLessonListing()
	if lesson.GUID == "" {
		return
	}
	ui.Text(c, show.Title).FontSize(fontTitle).Bold()
	ui.Row(c.Key("library-lesson")).FillWidth().Gap(space5).AlignItems(ui.Center).Children(func() {
		a.thumb(c, itemThumb(&show, lesson), "headphones", 176, 99)
		ui.Column(c).Grow(1).MinWidth(0).Gap(space2).Children(func() {
			ui.Text(c, lesson.Title).FillWidth().FontSize(fontHeading).Bold().MaxLines(2)
			if job := a.firstLessonJob(); job != nil {
				note(c, job.status)
				if job.known {
					progressBar(c, float32(job.fraction))
				}
			} else if a.firstLessonFailed {
				note(c, "下载失败，请重试。")
			} else {
				caption(c, fmt.Sprintf("前 %d 句", firstLessonSize))
			}
		})
		if job := a.firstLessonJob(); job != nil {
			button(c, "library-cancel-lesson", "取消准备", "close", secondaryButton).Height(heightLarge).OnClick(func() { a.cancelJob(job) })
		} else {
			label := "下载并练习"
			if a.firstLessonFailed {
				label = "重试"
			}
			button(c, "library-start-lesson", label, "download", secondaryButton).Height(heightLarge).MinWidth(144).OnClick(a.startFirstLesson)
		}
	})
}

// The folder and record are a single non-interactive illustration.
func drawLibraryFolder(p *ui.Painter, r ui.Rect) {
	scale := min(r.W, r.H) / 310
	box := func(x, y, w, h float32) ui.Rect {
		return ui.Rect{X: r.X + x*scale, Y: r.Y + y*scale, W: w * scale, H: h * scale}
	}
	p.Fill(box(26, 252, 260, 16), shadowOf(.09), 8*scale)
	p.Fill(box(26, 63, 100, 108), accentActive, 16*scale)
	p.Fill(box(26, 85, 250, 155), accentActive, 16*scale)
	p.Fill(box(76, 28, 206, 206), ink, 103*scale)
	for radius := float32(46); radius < 102; radius += 5 {
		p.Stroke(box(179-radius, 131-radius, 2*radius, 2*radius), withAlpha(onInk, .18), radius*scale, scale)
	}
	p.Fill(box(139, 91, 80, 80), accentSoft, 40*scale)
	p.Fill(box(170, 122, 18, 18), ink, 9*scale)
	p.Fill(box(19, 129, 272, 126), accent, 18*scale)
	for j, h := range []float32{15, 28, 46, 24, 36, 22, 12} {
		p.Fill(box(122+float32(j)*10, 192-h/2, 6, h), onAccent, 3*scale)
	}
}
