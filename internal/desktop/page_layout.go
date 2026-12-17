package desktop

import "github.com/egoist/mygo/ui"

const detailPageWidth float32 = 820

// centeredDetailPage owns the scroll frame and reading width. Callers
// compose the card and its contents, and keep their own scroll identity.
func centeredDetailPage(c *ui.Context, scrollKey string, body func()) {
	ui.Scroll(c.Key(scrollKey)).Grow(1).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Column(c).Width(detailPageWidth).Padding(space1, 0, space5, 0).Children(body)
		})
	})
}

// formScroll gives settings-style sections one centred reading column. The
// page title and navigation sit in the same 720-wide column as the form.
func formScroll(c *ui.Context, key string, content func()) {
	ui.Scroll(c.Key(key)).Grow(1).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
			ui.Column(c).Width(formContentWidth).MaxWidth(formContentWidth).MinWidth(0).
				Gap(space5).Padding(space2, 0, space5, 0).Children(content)
		})
	})
}

// formTitle is the plain title above a form page, aligned with its column.
func formTitle(c *ui.Context, heading string) {
	ui.Text(c, heading).FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, heading)).Bold().SingleLine()
}

func pageHeader(c *ui.Context, heading, subtitle string) {
	ui.Column(c).FillWidth().Gap(space1).Children(func() {
		ui.Text(c, heading).FontSize(fontHeading).LetterSpacing(trackingFor(fontHeading, heading)).Bold().SingleLine()
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(fontSmall).TextColor(muted).MaxLines(1)
		}
		titleRule(c)
	})
}
