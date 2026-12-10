package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"earloop/internal/study"
)

// generatedLabel says how far the subtitles of an episode are made, or "" for
// a transcript that is whole.
func generatedLabel(ep study.Episode) string {
	if ep.Pending == nil {
		return ""
	}
	label := "已生成至 " + clock(ep.Pending.Done)
	if n := len(ep.Pending.Skipped); n > 0 {
		label += fmt.Sprintf("，另有 %d 段待补", n)
	}
	return label
}

// missingLabel names the stretches that have no subtitles yet, for the tip of
// the coverage line.
func missingLabel(ep study.Episode) string {
	if ep.Pending == nil {
		return ""
	}
	text := "尚无字幕的部分："
	for i, span := range ep.Pending.Missing() {
		if i > 0 {
			text += "、"
		}
		text += clock(span.From) + "–"
		if span.To > 0 {
			text += clock(span.To)
		}
	}
	return text
}

// coverageLine is a thin line under the seek bar that shows where subtitles
// exist while the rest of the episode is being made: the made stretches in the
// accent, the missing ones faint. Its tip says where none exist yet. It takes
// no input, and draws nothing for a whole transcript.
func (a *app) coverageLine(c *ui.Context, ep study.Episode, duration float64) {
	if ep.Pending == nil {
		return
	}
	total := max(duration, ep.Pending.Total)
	if total <= 0 {
		return
	}
	missing := ep.Pending.Missing()
	tip := generatedLabel(ep) + "\n" + missingLabel(ep)
	ui.Box(c.Key("coverage-line")).Absolute().Left(0).Right(0).Bottom(0).Height(2).Label(generatedLabel(ep)).Tooltip(tip).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, well, 1)
		covered := 0.0
		for _, span := range append(missing, study.Span{From: total, To: total}) {
			if span.From > covered {
				p.Fill(ui.Rect{X: r.X + r.W*float32(covered/total), Y: r.Y, W: r.W * float32((span.From-covered)/total), H: r.H}, accent, 1)
			}
			covered = max(covered, span.To)
		}
	})
}

// generatedFooter is the line at the end of the sentence list that says how
// far the subtitles are made, so that its end is not taken for the episode's.
func (a *app) generatedFooter(c *ui.Context) {
	ep := a.item().Episode
	label := generatedLabel(ep)
	if label == "" {
		return
	}
	ui.Row(c.Key("generated-footer")).FillWidth().Shrink(0).Height(24).Gap(space2).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		if a.recognizing(ep.ID) && a.rec.episode == ep.ID && a.rec.running {
			ui.Spinner(c)
		}
		caption(c, label).SingleLine()
	})
}
