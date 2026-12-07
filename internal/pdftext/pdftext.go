// Package pdftext reads the text of a PDF with the position of every run, and
// the pictures drawn on its pages. It is meant for the plain documents that
// publishers hand out as worksheets and transcripts, and for them only: it
// reads simple one-byte fonts and objects that are not packed into object
// streams, and says so with an error when a file is otherwise.
//
// The positions matter: a worksheet is laid out in columns and tables, and
// the order of the runs in the file is not the order a reader follows. The
// caller gets lines of cells, top to bottom and left to right, and decides
// what the cells mean.
package pdftext

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"math"
	"sort"
	"strings"
)

// Page is what one page shows.
type Page struct {
	// Height is the page's height in points, 0 when it names no size.
	Height float64
	// Lines run from the top of the page down.
	Lines []Line
	// Images are the pictures drawn on the page, in no particular order.
	Images []Image
}

// Line is the runs that share a baseline. Y is the baseline's distance from
// the page's bottom edge, in points.
type Line struct {
	Y     float64
	Cells []Cell
}

// Cell is a run of text without a wide gap inside it. X is the distance of
// its left edge from the page's left edge.
type Cell struct {
	X, End, Size float64
	Text         string
}

// Text is the cells of the line joined by a space.
func (l Line) Text() string {
	parts := make([]string, 0, len(l.Cells))
	for _, c := range l.Cells {
		parts = append(parts, c.Text)
	}
	return strings.Join(parts, " ")
}

// Image is a picture on a page. The box is where it is drawn, in points from
// the page's bottom left corner.
type Image struct {
	X, Y, W, H float64
	// Format is "jpeg" or "png"; Data is a whole file of that format.
	Format string
	Data   []byte
}

// matrix is [a b c d e f] of the PDF transformation matrices.
type matrix [6]float64

var identity = matrix{1, 0, 0, 1, 0, 0}

// mul is m followed by n: the point is moved by m, then by n.
func (m matrix) mul(n matrix) matrix {
	return matrix{
		m[0]*n[0] + m[1]*n[2], m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2], m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4], m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

// Parse reads the pages of a PDF file.
func Parse(data []byte) ([]Page, error) {
	doc, err := load(data)
	if err != nil {
		return nil, err
	}
	pages := doc.pages()
	if len(pages) == 0 {
		return nil, errors.New("pdftext: no pages found")
	}
	out := make([]Page, 0, len(pages))
	for _, p := range pages {
		runs, images := doc.interpret(p)
		out = append(out, Page{Height: doc.pageHeight(p), Lines: assemble(runs), Images: images})
	}
	return out, nil
}

// pageHeight is the height of a page's MediaBox, 0 when it has none.
func (d *document) pageHeight(page dict) float64 {
	box := d.array(page["MediaBox"])
	if len(box) != 4 {
		return 0
	}
	bottom, _ := d.number(box[1])
	top, _ := d.number(box[3])
	return top - bottom
}

// pages lists the page dictionaries in reading order, by walking the page
// tree from its root.
func (d *document) pages() []dict {
	var root dict
	for _, obj := range d.objects {
		if attrs, ok := obj.value.(dict); ok && attrs["Type"] == name("Catalog") {
			root = d.dict(attrs["Pages"])
		}
	}
	var out []dict
	var walk func(node dict, inherited dict, depth int)
	walk = func(node dict, inherited dict, depth int) {
		if node == nil || depth > 16 {
			return
		}
		merged := dict{}
		for k, v := range inherited {
			merged[k] = v
		}
		for _, key := range []name{"Resources", "MediaBox"} {
			if v, ok := node[key]; ok {
				merged[key] = v
			}
		}
		if kids := d.array(node["Kids"]); kids != nil {
			for _, kid := range kids {
				walk(d.dict(kid), merged, depth+1)
			}
			return
		}
		page := dict{}
		for k, v := range node {
			page[k] = v
		}
		for k, v := range merged {
			if _, ok := page[k]; !ok {
				page[k] = v
			}
		}
		out = append(out, page)
	}
	walk(root, nil, 0)
	if len(out) > 0 {
		return out
	}
	// Without a usable tree, take the page objects by number.
	numbers := make([]int, 0)
	for n, obj := range d.objects {
		if attrs, ok := obj.value.(dict); ok && attrs["Type"] == name("Page") {
			numbers = append(numbers, n)
		}
	}
	sort.Ints(numbers)
	for _, n := range numbers {
		out = append(out, d.objects[n].value.(dict))
	}
	return out
}

// run is a shown string with where it starts and ends.
type run struct {
	x, end, y, size float64
	text            string
}

// graphics is the part of the graphics state the text and pictures depend on.
type graphics struct {
	ctm        matrix
	font       *font
	size       float64
	charSpace  float64
	wordSpace  float64
	hScale     float64
	leading    float64
	textMatrix matrix
	lineMatrix matrix
}

// interpret runs the content stream of a page and collects its text runs and
// pictures.
func (d *document) interpret(page dict) ([]run, []Image) {
	resources := d.dict(page["Resources"])
	fonts := map[name]*font{}
	for key, v := range d.dict(resources["Font"]) {
		fonts[key] = d.loadFont(v)
	}
	xobjects := d.dict(resources["XObject"])

	var content []byte
	switch c := d.resolve(page["Contents"]).(type) {
	case []any:
		for _, item := range c {
			if data, _, err := d.decoded(item); err == nil {
				content = append(content, data...)
				content = append(content, '\n')
			}
		}
	default:
		if data, _, err := d.decoded(page["Contents"]); err == nil {
			content = data
		}
	}

	var runs []run
	var images []Image
	gs := graphics{ctm: identity, hScale: 1, textMatrix: identity, lineMatrix: identity}
	var stack []graphics
	var operands []any
	p := &parser{src: content}

	// show records one string and moves the text position past it. gap is
	// the adjustment of a TJ array in thousandths of the font size.
	var current *run
	flush := func() {
		if current != nil && strings.TrimSpace(current.text) != "" {
			runs = append(runs, *current)
		}
		current = nil
	}
	show := func(s []byte) {
		combined := gs.textMatrix.mul(gs.ctm)
		if current == nil {
			current = &run{x: combined[4], y: combined[5], size: gs.size * math.Hypot(combined[0], combined[1])}
		}
		current.text += gs.font.decode(s)
		for _, code := range s {
			advance := gs.font.width(code)/1000*gs.size + gs.charSpace
			if code == ' ' {
				advance += gs.wordSpace
			}
			gs.textMatrix = matrix{1, 0, 0, 1, advance * gs.hScale, 0}.mul(gs.textMatrix)
		}
		combined = gs.textMatrix.mul(gs.ctm)
		current.end = combined[4]
	}
	adjust := func(thousandths float64) {
		gs.textMatrix = matrix{1, 0, 0, 1, -thousandths / 1000 * gs.size * gs.hScale, 0}.mul(gs.textMatrix)
		combined := gs.textMatrix.mul(gs.ctm)
		if current != nil {
			// A wide negative adjustment is a word space.
			if thousandths < -150 {
				current.text += " "
			}
			current.end = combined[4]
		}
	}
	nextLine := func(tx, ty float64) {
		gs.lineMatrix = matrix{1, 0, 0, 1, tx, ty}.mul(gs.lineMatrix)
		gs.textMatrix = gs.lineMatrix
	}
	num := func(i int) float64 {
		if i < len(operands) {
			if n, ok := operands[i].(float64); ok {
				return n
			}
		}
		return 0
	}

	for {
		v, err := p.value()
		if err != nil {
			break
		}
		op, isOp := v.(operator)
		if !isOp {
			operands = append(operands, v)
			if len(operands) > 64 {
				operands = operands[1:]
			}
			continue
		}
		switch op {
		case "q":
			stack = append(stack, gs)
		case "Q":
			if len(stack) > 0 {
				gs = stack[len(stack)-1]
				stack = stack[:len(stack)-1]
			}
		case "cm":
			if len(operands) >= 6 {
				m := matrix{num(len(operands) - 6), num(len(operands) - 5), num(len(operands) - 4), num(len(operands) - 3), num(len(operands) - 2), num(len(operands) - 1)}
				gs.ctm = m.mul(gs.ctm)
			}
		case "BT":
			flush()
			gs.textMatrix, gs.lineMatrix = identity, identity
		case "ET":
			flush()
		case "Tf":
			if len(operands) >= 2 {
				if n, ok := operands[len(operands)-2].(name); ok {
					gs.font = fonts[n]
				}
				gs.size = num(len(operands) - 1)
			}
		case "Tc":
			gs.charSpace = num(len(operands) - 1)
		case "Tw":
			gs.wordSpace = num(len(operands) - 1)
		case "Tz":
			gs.hScale = num(len(operands)-1) / 100
		case "TL":
			gs.leading = num(len(operands) - 1)
		case "Tm":
			if len(operands) >= 6 {
				flush()
				gs.textMatrix = matrix{num(len(operands) - 6), num(len(operands) - 5), num(len(operands) - 4), num(len(operands) - 3), num(len(operands) - 2), num(len(operands) - 1)}
				gs.lineMatrix = gs.textMatrix
			}
		case "Td":
			flush()
			nextLine(num(len(operands)-2), num(len(operands)-1))
		case "TD":
			flush()
			gs.leading = -num(len(operands) - 1)
			nextLine(num(len(operands)-2), num(len(operands)-1))
		case "T*":
			flush()
			nextLine(0, -gs.leading)
		case "Tj":
			if len(operands) > 0 {
				if s, ok := operands[len(operands)-1].(text); ok {
					show(s)
				}
			}
		case "'", "\"":
			flush()
			nextLine(0, -gs.leading)
			if len(operands) > 0 {
				if s, ok := operands[len(operands)-1].(text); ok {
					show(s)
				}
			}
		case "TJ":
			if len(operands) > 0 {
				if items, ok := operands[len(operands)-1].([]any); ok {
					for _, item := range items {
						switch x := item.(type) {
						case text:
							show(x)
						case float64:
							adjust(x)
						}
					}
				}
			}
		case "Do":
			if len(operands) > 0 {
				if n, ok := operands[len(operands)-1].(name); ok {
					if img, ok := d.image(xobjects[n], gs.ctm); ok {
						images = append(images, img)
					}
				}
			}
		case "BI":
			// An inline image: skip its data up to the EI that ends it.
			if end := bytes.Index(p.src[p.pos:], []byte("EI")); end >= 0 {
				p.pos += end + 2
			}
		}
		operands = operands[:0]
	}
	flush()
	return runs, images
}

// image decodes a picture drawn under the given matrix. A picture it cannot
// decode is dropped, not reported: the pages it is wanted for work without.
func (d *document) image(v any, ctm matrix) (Image, bool) {
	r, ok := v.(ref)
	if !ok {
		return Image{}, false
	}
	data, attrs, err := d.decoded(r)
	if err != nil || d.name(attrs["Subtype"]) != "Image" {
		return Image{}, false
	}
	out := Image{X: math.Min(ctm[4], ctm[4]+ctm[0]), Y: math.Min(ctm[5], ctm[5]+ctm[3]), W: math.Abs(ctm[0]), H: math.Abs(ctm[3])}
	filters := d.filterNames(attrs["Filter"])
	if len(filters) > 0 && (filters[len(filters)-1] == "DCTDecode" || filters[len(filters)-1] == "DCT") {
		out.Format, out.Data = "jpeg", data
		return out, true
	}
	width, _ := d.number(attrs["Width"])
	height, _ := d.number(attrs["Height"])
	if bits, _ := d.number(attrs["BitsPerComponent"]); bits != 8 || width <= 0 || height <= 0 || width*height > 64<<20 {
		return Image{}, false
	}
	w, h := int(width), int(height)
	switch d.components(attrs["ColorSpace"]) {
	case 3:
		if len(data) < w*h*3 {
			return Image{}, false
		}
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < w*h; i++ {
			img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = data[i*3], data[i*3+1], data[i*3+2], 255
		}
		var buf bytes.Buffer
		if png.Encode(&buf, img) != nil {
			return Image{}, false
		}
		out.Format, out.Data = "png", buf.Bytes()
		return out, true
	case 1:
		if len(data) < w*h {
			return Image{}, false
		}
		img := image.NewGray(image.Rect(0, 0, w, h))
		copy(img.Pix, data[:w*h])
		var buf bytes.Buffer
		if png.Encode(&buf, img) != nil {
			return Image{}, false
		}
		out.Format, out.Data = "png", buf.Bytes()
		return out, true
	}
	return Image{}, false
}

// components is the number of channels of a colour space: 3 for RGB (also
// when described by an ICC profile), 1 for gray, 0 when not understood.
func (d *document) components(v any) int {
	switch cs := d.resolve(v).(type) {
	case name:
		switch cs {
		case "DeviceRGB", "CalRGB":
			return 3
		case "DeviceGray", "CalGray":
			return 1
		}
	case []any:
		if len(cs) >= 2 && d.name(cs[0]) == "ICCBased" {
			if attrs := d.dict(cs[1]); attrs != nil {
				n, _ := d.number(attrs["N"])
				return int(n)
			}
		}
		if len(cs) >= 1 {
			return d.components(cs[0])
		}
	}
	return 0
}

// assemble sorts the runs of a page into lines, and each line into cells.
func assemble(runs []run) []Line {
	sort.SliceStable(runs, func(i, j int) bool { return runs[i].y > runs[j].y })
	var lines [][]run
	for _, r := range runs {
		placed := false
		for i := range lines {
			// Compare with the line's first run: a line is a baseline, and
			// drift inside one is a fraction of the type size.
			if math.Abs(lines[i][0].y-r.y) <= 0.35*math.Max(r.size, 1) {
				lines[i] = append(lines[i], r)
				placed = true
				break
			}
		}
		if !placed {
			lines = append(lines, []run{r})
		}
	}
	out := make([]Line, 0, len(lines))
	for _, l := range lines {
		sort.SliceStable(l, func(i, j int) bool { return l[i].x < l[j].x })
		line := Line{Y: l[0].y}
		// endsSpace says the run before ended in a space, which the cell
		// text does not keep.
		endsSpace := false
		for _, r := range l {
			trimmed := strings.TrimSpace(r.text)
			if trimmed == "" {
				continue
			}
			size := math.Max(r.size, 1)
			n := len(line.Cells)
			gap := 0.0
			if n > 0 {
				gap = r.x - line.Cells[n-1].End
			}
			// A gap of a space or less joins words, or the halves of one word
			// that kerning cut; more than a few spaces' width is a column.
			if n > 0 && gap < 1.0*size {
				last := &line.Cells[n-1]
				if endsSpace || strings.HasPrefix(r.text, " ") || gap > 0.1*size {
					last.Text += " "
				}
				last.Text += trimmed
				last.End = r.end
			} else {
				line.Cells = append(line.Cells, Cell{X: r.x, End: r.end, Size: r.size, Text: trimmed})
			}
			endsSpace = strings.HasSuffix(r.text, " ")
		}
		if len(line.Cells) > 0 {
			out = append(out, line)
		}
	}
	return out
}
