package desktop

import (
	"slices"
	"strings"

	"earloop/internal/assistant"
	"earloop/internal/grammar"
	"earloop/internal/study"
	"github.com/egoist/mygo/ui"
)

type subtitleMark uint8

const (
	keyWord subtitleMark = iota + 1
	keyExpression
	expressionContinuation
)

type subtitleHighlight struct {
	kind subtitleMark
	expr *grammar.Expression
}

// Keep each match tied to its explanation. Sentence analysis comes first
// because it describes this specific use and may also include an example.
func (a *app) subtitleMarks(seg study.Segment, spans [][]int) map[int]subtitleHighlight {
	var marks map[int]subtitleHighlight
	add := func(text string, expr *grammar.Expression) {
		for _, match := range study.SpokenMatches(seg.Text, spans, text) {
			if marks == nil {
				marks = make(map[int]subtitleHighlight)
			}
			for i := match[0]; i < match[1]; i++ {
				if marks[i].expr != nil {
					continue
				}
				kind := keyWord
				if expr != nil {
					kind = keyExpression
					if i > match[0] && marks[i-1].expr == expr {
						kind = expressionContinuation
					}
				}
				marks[i] = subtitleHighlight{kind, expr}
			}
		}
	}
	sourceIDs := a.exerciseSourceIDs(seg.ID)
	analysed := a.analysed[seg.ID] != ""
	if !analysed {
		for _, id := range sourceIDs {
			if a.analysed[id] != "" {
				analysed = true
				break
			}
		}
	}
	if note := a.grammar.notes[seg.Text]; note != nil && note.state == noteReady && analysed {
		for i := range note.analysis.Expressions {
			expr := &note.analysis.Expressions[i]
			add(expr.Text, expr)
		}
	}
	if item := a.item(); item != nil {
		for _, p := range a.episodeExpressionPicks(item.Episode.ID) {
			if p.Kind != "expressions" {
				continue
			}
			text := strings.TrimSpace(p.Text)
			if !strings.Contains(text, " ") {
				continue
			}
			add(text, &grammar.Expression{Text: text, Meaning: strings.TrimSpace(p.Note)})
		}
	}
	for _, h := range seg.Highlights {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if strings.Contains(h, " ") {
			add(h, &grammar.Expression{Text: h})
		} else {
			add(h, nil)
		}
	}
	o, item := &a.overview, a.item()
	if o.data == nil || item == nil || o.key != overviewKey(item.Episode) {
		return marks
	}
	lines := item.Episode.Segments
	applies := func(line int) bool {
		if line == 0 {
			return true
		}
		if line < 0 || line > len(lines) {
			return false
		}
		return slices.Contains(sourceIDs, lines[line-1].ID)
	}
	for _, section := range [][]assistant.OverviewItem{o.data.KeyWords, o.data.HardWords, o.data.TechnicalWords} {
		for _, entry := range section {
			if applies(entry.Line) {
				add(entry.Text, nil)
			}
		}
	}
	for _, section := range [][]assistant.OverviewItem{o.data.Collocations, o.data.Informal} {
		for _, entry := range section {
			if applies(entry.Line) {
				add(entry.Text, &grammar.Expression{Text: entry.Text, Meaning: entry.Note})
			}
		}
	}
	return marks
}

// Use paint only so loading an analysis cannot reflow the subtitle.
func highlightSubtitle(e ui.Element, kind subtitleMark) {
	if kind == keyWord {
		e.Background(wordMark.bg).TextColor(wordMark.fg).Radius(space1)
	} else {
		// A small radius keeps the wash at glyph height across spaces.
		e.Background(expressionMark.bg).TextColor(expressionMark.fg).Radius(1)
	}
}
