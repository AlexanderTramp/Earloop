package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// icons holds the drawings, by name. Draw a new one by the rules below, so the
// set stays one family, and give it a name for what it means, not for how it
// looks: a name is used for one meaning only (a loop is not a refresh).
//
//   - Grid: 24×24, the drawing inside 3…21 so every icon has the same optical
//     size. Strokes are 1.75 wide with round caps and joins.
//   - One colour: strokes and fills are currentColor, never a fixed colour, so
//     an icon follows the button's text colour in every skin and appearance.
//   - Line by default. Solid shapes (fill="currentColor") are only the
//     transport glyphs (play, pause, previous, next, stop), small dots, and a
//     state that is on (bookmark-on). Nothing else is filled.
//   - Corners: a container (frame, card, key row) has rx 2.5; a bar or knob
//     is round. Arrow heads are 45° with legs of 6.
//   - A knob or dot that sits on a line breaks the line around it instead of
//     covering it with a fill.
//   - Sizes: 15 beside a button's text, 16 on its own, 20 in a header.
var icons = map[string]*ui.SVG{}

func init() {
	registerIcons(map[string]string{
		// Subscription sources.
		"bilibili":   `<rect x="3" y="7" width="18" height="13" rx="2.5"/><path d="m7 3 4 4m6-4-4 4m-5 5v3m8-3v3"/>`,
		"douyin":     `<path d="M13.5 4v10.5a3.75 3.75 0 1 1-2.8-3.63"/><path d="M13.5 6.5c1.3 1.9 3.1 3 5.2 3.3"/>`,
		"youtube":    `<rect x="3" y="5.5" width="18" height="13" rx="2.5"/><path d="M10 9.25v5.5L15 12z" fill="currentColor"/>`,
		"xiaoyuzhou": `<circle cx="12" cy="12" r="6.5"/><path d="M5.5 13C3 15.5 4 18 12 14.8S21 7 18 8.5M14 9.5h.01"/>`,
		"bbc":        `<path d="M3 7.5v9h2.2a2.25 2.25 0 0 0 0-4.5H3h2a2.25 2.25 0 0 0 0-4.5zM10.2 7.5v9h2.2a2.25 2.25 0 0 0 0-4.5h-2.2h2a2.25 2.25 0 0 0 0-4.5zM21 9.2a3.2 3.2 0 0 0-4.5 2.8 3.2 3.2 0 0 0 4.5 2.8"/>`,
		// Navigation and structure.
		"plus":         `<path d="M12 5v14M5 12h14"/>`,
		"close":        `<path d="m6.5 6.5 11 11m0-11-11 11"/>`,
		"check":        `<path d="m5 12.5 4.5 4.5L19 7.5"/>`,
		"back":         `<path d="m15 6-6 6 6 6"/>`,
		"chevron":      `<path d="m9 6 6 6-6 6"/>`,
		"chevron-down": `<path d="m6 9 6 6 6-6"/>`,
		"resize-width": `<path d="m9 7-5 5 5 5"/><path d="m15 7 5 5-5 5"/>`,
		"arrow":        `<path d="M12 19V5m-6 6 6-6 6 6"/>`,
		"arrow-down":   `<path d="M12 5v14m-6-6 6 6 6-6"/>`,
		"more":         `<circle cx="6" cy="12" r="1.25" fill="currentColor"/><circle cx="12" cy="12" r="1.25" fill="currentColor"/><circle cx="18" cy="12" r="1.25" fill="currentColor"/>`,
		"sidebar":      `<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M15 4v16"/>`,
		"sidebar-left": `<rect x="3" y="4" width="18" height="16" rx="2.5"/><path d="M9 4v16"/>`,
		"expand":       `<path d="M14 4h6v6M10 20H4v-6m16-10-7 7M4 20l7-7"/>`,
		"shrink":       `<path d="M20 10h-6V4M4 14h6v6m4-10 6-6M10 14l-6 6"/>`,
		"search":       `<circle cx="10.5" cy="10.5" r="6.5"/><path d="m20 20-4.9-4.9"/>`,
		"undo":         `<path d="M9 14 4.5 9.5 9 5M4.5 9.5H15a4.5 4.5 0 0 1 0 9h-3"/>`,
		"waveform":     `<path d="M4.5 10v4M8.25 6.5v11M12 8.5v7M15.75 5.5v13M19.5 10.5v3"/>`,
		"check-circle": `<circle cx="12" cy="12" r="8.5"/><path d="m8.4 12.3 2.4 2.4 4.8-5"/>`,
		"add-circle":   `<circle cx="12" cy="12" r="8.5"/><path d="M12 8.5v7M8.5 12h7"/>`,

		// Places: what the sidebar and the settings tabs open.
		"home":       `<path d="m4 11 8-7 8 7M6 9.5V20h12V9.5M10 20v-5h4v5"/>`,
		"library":    `<rect x="4" y="4" width="5" height="16" rx="1.5"/><path d="M12.5 4v16m4-16 3.5 15.5"/>`,
		"history":    `<path d="M3.5 12a8.5 8.5 0 1 0 2.5-6L3.5 8.5M3.5 3.5v5h5M12 8v4.5l3 1.5"/>`,
		"headphones": `<path d="M4 14v-2a8 8 0 0 1 16 0v2"/><rect x="3" y="13" width="4.5" height="7" rx="2.25"/><rect x="16.5" y="13" width="4.5" height="7" rx="2.25"/>`,
		"review":     `<path d="M10.5 6H20M10.5 12H20M10.5 18H20M3.5 6l1.5 1.5L8 4.5M3.5 12l1.5 1.5L8 10.5M3.5 18l1.5 1.5L8 16.5"/>`,
		"book":       `<path d="M5 4.5h11a3 3 0 0 1 3 3V20H8a3 3 0 0 1-3-3zM5 17a3 3 0 0 1 3-3h11"/>`,
		"course":     `<path d="M12 6.5C10 5 7 4.5 4 4.5V18c3 0 6 .5 8 2 2-1.5 5-2 8-2V4.5c-3 0-6 .5-8 2zM12 6.5V20"/>`,
		"star":       `<path d="M12 3.5 14.6 9l6 .8-4.4 4.1 1.2 5.9L12 16.8 6.6 19.8l1.2-5.9L3.4 9.8l6-.8z"/>`,
		"compass":    `<circle cx="12" cy="12" r="9"/><path d="m15.5 8.5-2 5-5 2 2-5z"/>`,
		"rss":        `<path d="M5 11a8 8 0 0 1 8 8M5 5a14 14 0 0 1 14 14"/><circle cx="6" cy="18" r="1.25" fill="currentColor"/>`,
		"settings":   `<path d="M4 7h7.5m5 0H20M4 17h3.5m5 0H20"/><circle cx="14" cy="7" r="2.5"/><circle cx="10" cy="17" r="2.5"/>`,
		"keyboard":   `<rect x="2.5" y="6" width="19" height="12" rx="2.5"/><path d="M6.5 10h.01M10 10h.01M14 10h.01M17.5 10h.01M8 14h8"/>`,
		"palette":    `<path d="M12 3a9 9 0 1 0 0 18c1.1 0 1.8-.8 1.8-1.7 0-.5-.2-.9-.5-1.2-.3-.3-.4-.7-.4-1.1 0-.9.7-1.6 1.6-1.6H17a4 4 0 0 0 4-4C21 6.4 17 3 12 3z"/><circle cx="7.5" cy="11" r="1" fill="currentColor"/><circle cx="10" cy="7" r="1" fill="currentColor"/><circle cx="14.5" cy="7" r="1" fill="currentColor"/>`,
		"database":   `<ellipse cx="12" cy="6" rx="7" ry="3"/><path d="M5 6v12c0 1.7 3.1 3 7 3s7-1.3 7-3V6M5 12c0 1.7 3.1 3 7 3s7-1.3 7-3"/>`,
		"calendar":   `<rect x="4" y="5" width="16" height="15" rx="2.5"/><path d="M4 10h16M9 3v4m6-4v4"/>`,
		"outcome":    `<path d="M4 19V5M4 19h16M7 15l3.5-4 3 3 4.5-7"/><circle cx="7" cy="15" r="1" fill="currentColor"/><circle cx="10.5" cy="11" r="1" fill="currentColor"/><circle cx="13.5" cy="14" r="1" fill="currentColor"/><circle cx="18" cy="7" r="1" fill="currentColor"/>`,
		"info":       `<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-8v.01"/>`,
		"lock":       `<rect x="5" y="11" width="14" height="9" rx="2.5"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>`,
		"wave":       `<path d="M3.5 10v4m4-8v12m4.5-15v18m4.5-14v10m4-7v4"/>`,
		"spark":      `<path d="m12 3 2.5 6.5L21 12l-6.5 2.5L12 21l-2.5-6.5L3 12l6.5-2.5zM20 2v4m-2-2h4"/>`,

		// Media: sound, video and the transport. The transport glyphs are solid.
		"play":         `<path d="m8.5 6 9.5 6-9.5 6z" fill="currentColor"/>`,
		"pause":        `<rect x="6.5" y="5.5" width="3.5" height="13" rx="1" fill="currentColor"/><rect x="14" y="5.5" width="3.5" height="13" rx="1" fill="currentColor"/>`,
		"stop":         `<rect x="6.5" y="6.5" width="11" height="11" rx="2.5" fill="currentColor"/>`,
		"previous":     `<path d="M6.5 5.5v13"/><path d="M17.5 6.5 10 12l7.5 5.5z" fill="currentColor"/>`,
		"next":         `<path d="M17.5 5.5v13"/><path d="M6.5 6.5 14 12l-7.5 5.5z" fill="currentColor"/>`,
		"repeat-one":   `<path d="m17 3.5 3 3-3 3M4 11v-1.5a3 3 0 0 1 3-3h13M7 20.5l-3-3 3-3m13-1.5v1.5a3 3 0 0 1-3 3H4M11 10.75l1.25-1v4.75"/>`,
		"replay":       `<path d="M3.5 12a8.5 8.5 0 1 0 2.5-6L3.5 8.5M3.5 3.5v5h5"/>`,
		"repeat-range": `<path d="m17 3.5 3 3-3 3M4 11v-1.5a3 3 0 0 1 3-3h13M7 20.5l-3-3 3-3m13-1.5v1.5a3 3 0 0 1-3 3H4M10.25 10v4m3.5-4v4"/>`,
		"gauge":        `<path d="M4 19a9 9 0 1 1 16 0"/><path d="m12 15 4.5-6.5"/><circle cx="12" cy="15" r="1.25" fill="currentColor"/>`,
		"refresh":      `<path d="M20 11a8 8 0 0 0-14.5-4.5L4 8M4 4v4h4M4 13a8 8 0 0 0 14.5 4.5L20 16M20 20v-4h-4"/>`,
		"volume-one":   `<path d="M4 9v6h4l5 4V5L8 9zM16.5 8.5a5 5 0 0 1 0 7"/>`,
		"volume":       `<path d="M4 9v6h4l5 4V5L8 9zM16.5 8.5a5 5 0 0 1 0 7M19 6a8.5 8.5 0 0 1 0 12"/>`,
		"pen":          `<path d="M4 20l1-4L16.5 4.5a2.1 2.1 0 0 1 3 3L8 19zM14 7l3 3"/>`,
		"mic":          `<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5 11a7 7 0 0 0 14 0M12 18v3"/>`,
		"video":        `<rect x="3" y="4.5" width="18" height="15" rx="2.5"/><path d="m10.5 9 4.5 3-4.5 3z" fill="currentColor"/>`,
		"tasks":        `<path d="M4 7h11M4 12h6M4 17h6"/><path d="m14 16.5 2.5 2.5 4.5-5"/>`,
		"queue":        `<path d="M4 6h11M4 12h11M4 18h6m7.5-3v-5l4 2.5z"/>`,
		"translate":    `<path d="M3 5.5h11M8.5 3.5v2m3 0c-1 4.5-3.5 7.5-7.5 9.5m2-7.5c1 2 3 4 6 5.5M13 21l4.5-11 4.5 11m-7.2-4h5.4"/>`,

		// Text on the screen: what is heard, read, revealed or corrected.
		"text":        `<path d="M4 5.5h16M4 10.5h16M4 15.5h11M4 20.5h8"/>`,
		"image":       `<rect x="3" y="5" width="18" height="14" rx="2.5"/><circle cx="8.5" cy="10" r="1.5"/><path d="m4.5 17 4.5-4 3 3 2.5-2 5 4"/>`,
		"captions":    `<rect x="3" y="5" width="18" height="14" rx="2.5"/><path d="M7 11h3.5m3 0H17M7 15h5.5m3 0H17"/>`,
		"eye":         `<path d="M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12z"/><circle cx="12" cy="12" r="3"/>`,
		"split":       `<path d="M3 8h6.5m5 0H21M3 16h6.5m5 0H21M12 3.5v17"/>`,
		"bookmark":    `<path d="M6.5 4h11v16.5L12 17l-5.5 3.5z"/>`,
		"bookmark-on": `<path d="M6.5 4h11v16.5L12 17l-5.5 3.5z" fill="currentColor"/>`,

		// Difficulty: three bars that rise, one more lit for each level. Lit bars
		// are the "on" state, so they are solid.
		"level-easy": `<rect x="4" y="14" width="4" height="6" rx="1" fill="currentColor"/><rect x="10" y="10" width="4" height="10" rx="1"/><rect x="16" y="6" width="4" height="14" rx="1"/>`,
		"level-fit":  `<rect x="4" y="14" width="4" height="6" rx="1" fill="currentColor"/><rect x="10" y="10" width="4" height="10" rx="1" fill="currentColor"/><rect x="16" y="6" width="4" height="14" rx="1"/>`,
		"level-hard": `<rect x="4" y="14" width="4" height="6" rx="1" fill="currentColor"/><rect x="10" y="10" width="4" height="10" rx="1" fill="currentColor"/><rect x="16" y="6" width="4" height="14" rx="1" fill="currentColor"/>`,

		// Files and sharing.
		"download": `<path d="M12 4v11m-4.5-4.5L12 15l4.5-4.5M5 20h14"/>`,
		"import":   `<path d="M12 3.5v11m-4.5-4.5 4.5 4.5 4.5-4.5M4 15v3a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-3"/>`,
		"share":    `<path d="M12 15V4m-4 4 4-4 4 4M5 13v6a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-6"/>`,
		"folder":   `<path d="M3 7.5a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`,
		"link":     `<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>`,
		"trash":    `<path d="M4 7h16M10 11v6m4-6v6M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12M9 7V4h6v3"/>`,
	})
}

// registerIcons parses the drawings, given as the inside of a 24×24 line-icon
// SVG, and makes them available to icon by name.
func registerIcons(paths map[string]string) {
	for name, path := range paths {
		if strings.Contains(path, "white") || strings.Contains(path, "#") || strings.Contains(path, "rgb") {
			panic("icon " + name + " uses a fixed colour; draw it in currentColor")
		}
		icons[name] = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">` + path + `</svg>`))
	}
}
