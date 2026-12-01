// Package assets holds the files the app embeds from the assets folder.
package assets

import _ "embed"

// Mark is the Earloop logo mark, a single-colour SVG that takes the colour of
// the text around it.
//
//go:embed logo/earloop-mark.svg
var Mark []byte
