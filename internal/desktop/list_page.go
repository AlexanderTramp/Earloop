package desktop

import "github.com/egoist/mygo/ui"

// listPageWidth is the reading column of the browsing list pages (播放记录,
// 推荐订阅), centred in the main area so both edges hold the same margin.
const listPageWidth float32 = 964

// listPageColumn places a browsing list page in its centred reading column,
// with the page's outer breathing room above and below.
func listPageColumn(c *ui.Context, key string, body func()) {
	ui.Row(c).Grow(1).FillWidth().Justify(ui.Center).Children(func() {
		ui.Column(c.Key(key)).FillWidth().FillHeight().MaxWidth(listPageWidth).MinWidth(0).
			Padding(space5*2, 0, space5, 0).Gap(space4).Children(body)
	})
}
