package desktop

import (
	"strings"
	"sync"
	"time"
)

// post runs an update on the UI thread while the app is open.
func (a *app) post(fn func()) {
	update := func() {
		if !a.closed {
			fn()
		}
	}
	if a.win == nil {
		update()
	} else {
		a.win.Update(update)
	}
}

// background runs work off the UI thread, then posts its result. Tests run
// synchronously when there is no window.
func (a *app) background(work, done func()) {
	if a.win == nil {
		work()
		done()
		return
	}
	go func() {
		work()
		a.post(done)
	}()
}

// progressReporter throttles concurrent worker updates before posting them.
func (a *app) progressReporter(update func(string)) func(string) {
	var mu sync.Mutex
	var last time.Time
	var lastStage string
	return func(text string) {
		mu.Lock()
		defer mu.Unlock()
		stage, _, _ := strings.Cut(text, " ")
		if stage != lastStage || time.Since(last) >= 120*time.Millisecond {
			last = time.Now()
			lastStage = stage
			a.post(func() { update(text) })
		}
	}
}
