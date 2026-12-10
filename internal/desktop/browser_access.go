package desktop

import (
	"github.com/egoist/mygo/ui"

	"earloop/internal/source"
)

// browserAccessLabel names the button that opens the system pane of a browser
// access guide.
const browserAccessLabel = "打开系统设置"

// openBrowserAccessSettings opens the system pane the guide in message names.
// A message that is not a guide opens nothing.
func (a *app) openBrowserAccessSettings(c *ui.Context, message string) {
	url, ok := source.BrowserAccessSettingsURL(message)
	if !ok {
		return
	}
	c.OpenURLThen(url, func(err error) {
		if err != nil {
			a.reportError("无法打开系统设置，请手动前往「系统设置 → 隐私与安全性」。")
		}
	})
}
