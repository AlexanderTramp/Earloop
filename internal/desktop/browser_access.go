package desktop

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"earloop/internal/source"
)

// browserAccessLabel names the button that opens the system pane of a browser
// access guide.
const browserAccessLabel = "打开系统设置"

// resetBrowserAccess is replaced by tests: the real one changes system
// permissions.
var resetBrowserAccess = source.ResetBrowserAccess

// openBrowserAccessSettings opens the system pane the guide in message names.
// It first clears the grants macOS holds for this app: an update leaves them
// bound to the old build, so turning the switch on would not hold. The pane
// then lists the running build, and the learner allows it there and retries.
// The reset is slow and off the UI thread; a second click while it runs does
// nothing. A reset that fails still opens the pane, and the guide stays on
// screen. A message that is not a guide opens nothing.
func (a *app) openBrowserAccessSettings(c *ui.Context, message string) {
	url, ok := source.BrowserAccessSettingsURL(message)
	if !ok || a.accessResetting {
		return
	}
	a.accessResetting = true
	services, browser := c.Services(), a.prefs.Browser
	var err error
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err = resetBrowserAccess(ctx, browser)
	}, func() {
		a.accessResetting = false
		if err != nil {
			recordError(a.dataDir, "重置授权失败："+err.Error())
		}
		services.OpenURL(url)
	})
}
