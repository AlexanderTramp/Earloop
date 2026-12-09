package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	// sidePanelMaxWidth is the widest the learner can drag the sentence list.
	sidePanelMaxWidth float32 = 640
	// sidePanelSaveDelay is how long the divider rests before its place is
	// saved, so that a drag is one write and not one for every frame.
	sidePanelSaveDelay = 400 * time.Millisecond
)

// sidePanelState is the width of the sentence list of the study page, which
// the divider beside it changes. The analysis of a sentence needs more room
// than the list: while it is on, the list is widened, and it goes back to the
// width the learner had once the analysis is left, unless the learner moved
// the divider meanwhile.
type sidePanelState struct {
	// width is what the divider shows; it is the one value the split holds.
	width float32
	// wide is whether the analysis has widened the list, and narrow the width
	// to go back to.
	wide   bool
	narrow float32
	// movedAt is when the divider last moved, until its place is saved.
	movedAt time.Time
}

// follow widens the list as the analysis comes on, to want at least, and puts
// it back as the analysis goes.
func (s *sidePanelState) follow(analysis bool, want float32) {
	switch {
	case analysis && !s.wide:
		s.wide = true
		if s.width != 0 && s.width < want {
			s.narrow, s.width = s.width, want
		}
	case !analysis && s.wide:
		s.wide = false
		if s.narrow != 0 {
			s.width, s.narrow = s.narrow, 0
		}
	}
}

// moved notes that the learner moved the divider: the width is theirs now,
// and nothing is put back.
func (s *sidePanelState) moved(now time.Time) {
	s.narrow, s.movedAt = 0, now
}

// saveSidePanel runs even when the study page has been left. An analysis
// may temporarily widen the panel while a user resize is waiting to save.
func (a *app) saveSidePanel(c *ui.Context) {
	s := &a.sidePanel
	if s.movedAt.IsZero() {
		return
	}
	if c != nil {
		if left := sidePanelSaveDelay - c.Now().Sub(s.movedAt); left > 0 {
			c.After(left)
			return
		}
	}
	s.movedAt = time.Time{}
	width := s.width
	if s.narrow != 0 {
		width = s.narrow
	}
	a.prefs.SidePanelWidth = width
	a.savePreferences()
}
