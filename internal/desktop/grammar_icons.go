package desktop

import "earloop/internal/grammar"

func init() {
	registerIcons(map[string]string{
		// The sentence tree: the header of the analysis.
		"g-tree": `<circle cx="12" cy="5" r="2"/><circle cx="6" cy="19" r="2"/><circle cx="18" cy="19" r="2"/><path d="M12 7v4M12 11l-6 6M12 11l6 6"/>`,
		// One drawing for each role a span can play.
		"g-subject":     `<circle cx="12" cy="8" r="3.5"/><path d="M5 20a7 7 0 0 1 14 0"/>`,
		"g-predicate":   `<path d="M13 3 5 14h6l-1 7 8-11h-6z"/>`,
		"g-object":      `<path d="M12 3 4 7v10l8 4 8-4V7z"/><path d="m4 7 8 4 8-4M12 11v10"/>`,
		"g-complement":  `<path d="M5 9h14M5 15h14"/>`,
		"g-attributive": `<path d="M3 12V4h8l10 10-8 8z"/><circle cx="7.5" cy="8.5" r="1"/>`,
		"g-adverbial":   `<circle cx="12" cy="12" r="8"/><path d="M12 8v4l3 2"/>`,
		"g-appositive":  `<path d="M10 14a4 4 0 0 0 5.6 0l3-3a4 4 0 0 0-5.6-5.6l-1 1M14 10a4 4 0 0 0-5.6 0l-3 3a4 4 0 0 0 5.6 5.6l1-1"/>`,
		"g-connector":   `<circle cx="5.5" cy="12" r="2.5"/><circle cx="18.5" cy="12" r="2.5"/><path d="M8 12h8"/>`,
		// A whole clause: braces.
		"g-clause": `<path d="M9 4C6 4 8 8 5 12c3 4 1 8 4 8M15 4c3 0 1 4 4 8-3 4-1 8-4 8"/>`,
		// What makes a span hard, and the plain word order that undoes it.
		"g-hard":    `<path d="M12 4 3 20h18z"/><path d="M12 10v4M12 17.5v.01"/>`,
		"g-restore": `<path d="M4 9h11a5 5 0 0 1 0 10H8M4 9l4-4M4 9l4 4"/>`,
	})
}

// annotationIcon is the drawing of a marked span: braces for a clause, else
// the one of its role.
func annotationIcon(m grammar.Annotation) string {
	if m.Clause() {
		return "g-clause"
	}
	return "g-" + m.Type
}
