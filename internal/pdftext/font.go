package pdftext

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

// font turns the codes of a shown string into text and widths. Only simple
// one-byte fonts are read, which is what word processors and print dialogs
// write for Latin text.
type font struct {
	first    int
	widths   []float64
	missing  float64
	toUni    map[int]string
	encoding map[int]rune
}

// macRomanHigh is codes 128 to 255 of the Mac OS Roman encoding.
const macRomanHigh = "ÄÅÇÉÑÖÜáàâäãåçéèêëíìîïñóòôöõúùûü†°¢£§•¶ß®©™´¨≠ÆØ∞±≤≥¥µ∂∑∏π∫ªºΩæø¿¡¬√ƒ≈∆«»… ÀÃÕŒœ–—“”‘’÷◊ÿŸ⁄€‹›ﬁﬂ‡·‚„‰ÂÊÁËÈÍÎÏÌÓÔÒÚÛÙıˆ˜¯˘˙˚¸˝˛ˇ"

// winAnsiHigh is codes 128 to 159 of Windows-1252; 160 to 255 are Latin-1.
const winAnsiHigh = "€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ"

func (d *document) loadFont(v any) *font {
	attrs := d.dict(v)
	if attrs == nil {
		return nil
	}
	f := &font{}
	if n, ok := d.number(attrs["FirstChar"]); ok {
		f.first = int(n)
	}
	for _, w := range d.array(attrs["Widths"]) {
		n, _ := d.number(w)
		f.widths = append(f.widths, n)
	}
	if desc := d.dict(attrs["FontDescriptor"]); desc != nil {
		f.missing, _ = d.number(desc["MissingWidth"])
	}
	f.encoding = encodingOf(d, attrs["Encoding"])
	if toUni, ok := attrs["ToUnicode"].(ref); ok {
		if data, _, err := d.decoded(toUni); err == nil {
			f.toUni = parseToUnicode(data)
		}
	}
	return f
}

// encodingOf names the code-to-character table of a font's /Encoding: a
// name, or a dictionary whose /BaseEncoding and /Differences refine one.
func encodingOf(d *document, v any) map[int]rune {
	table := map[int]rune{}
	base := name("")
	switch e := d.resolve(v).(type) {
	case name:
		base = e
	case dict:
		base = d.name(e["BaseEncoding"])
	}
	high := macRomanHigh
	if base == "WinAnsiEncoding" {
		high = winAnsiHigh
	}
	for code := 32; code < 127; code++ {
		table[code] = rune(code)
	}
	runes := []rune(high)
	for i := 0; i < 128; i++ {
		code := 128 + i
		switch {
		case base == "WinAnsiEncoding" && code >= 160:
			table[code] = rune(code)
		case i < len(runes):
			table[code] = runes[i]
		}
	}
	if attrs, ok := d.resolve(v).(dict); ok {
		code := 0
		for _, item := range d.array(attrs["Differences"]) {
			switch x := d.resolve(item).(type) {
			case float64:
				code = int(x)
			case name:
				if r, ok := glyphNames[string(x)]; ok {
					table[code] = r
				}
				code++
			}
		}
	}
	return table
}

// glyphNames covers the glyph names that /Differences commonly gives to
// punctuation; others are left to the base encoding.
var glyphNames = map[string]rune{
	"space": ' ', "quotesingle": '\'', "quoteright": '’', "quoteleft": '‘', "quotedblleft": '“', "quotedblright": '”',
	"endash": '–', "emdash": '—', "bullet": '•', "ellipsis": '…', "hyphen": '-', "fi": 'ﬁ', "fl": 'ﬂ',
}

var (
	bfChar  = regexp.MustCompile(`<([0-9a-fA-F]+)>\s*<([0-9a-fA-F]+)>`)
	bfRange = regexp.MustCompile(`<([0-9a-fA-F]+)>\s*<([0-9a-fA-F]+)>\s*<([0-9a-fA-F]+)>`)
)

// parseToUnicode reads the bfchar and bfrange sections of a ToUnicode CMap.
func parseToUnicode(cmap []byte) map[int]string {
	out := map[int]string{}
	src := string(cmap)
	for {
		start := strings.Index(src, "beginbfchar")
		if start < 0 {
			break
		}
		end := strings.Index(src[start:], "endbfchar")
		if end < 0 {
			break
		}
		for _, m := range bfChar.FindAllStringSubmatch(src[start:start+end], -1) {
			if code, err := strconv.ParseInt(m[1], 16, 32); err == nil {
				out[int(code)] = utf16Hex(m[2])
			}
		}
		src = src[start+end:]
	}
	src = string(cmap)
	for {
		start := strings.Index(src, "beginbfrange")
		if start < 0 {
			break
		}
		end := strings.Index(src[start:], "endbfrange")
		if end < 0 {
			break
		}
		for _, m := range bfRange.FindAllStringSubmatch(src[start:start+end], -1) {
			lo, err1 := strconv.ParseInt(m[1], 16, 32)
			hi, err2 := strconv.ParseInt(m[2], 16, 32)
			first, err3 := strconv.ParseInt(m[3], 16, 32)
			if err1 != nil || err2 != nil || err3 != nil || hi < lo || hi-lo > 255 {
				continue
			}
			for c := lo; c <= hi; c++ {
				out[int(c)] = string(rune(first + (c - lo)))
			}
		}
		src = src[start+end:]
	}
	return out
}

// utf16Hex decodes the digits of a CMap destination: one byte for a
// single-byte code, otherwise UTF-16BE.
func utf16Hex(digits string) string {
	if len(digits) <= 2 {
		n, _ := strconv.ParseUint(digits, 16, 8)
		return string(rune(n))
	}
	var units []uint16
	for i := 0; i+4 <= len(digits); i += 4 {
		n, err := strconv.ParseUint(digits[i:i+4], 16, 16)
		if err != nil {
			return ""
		}
		units = append(units, uint16(n))
	}
	return string(utf16.Decode(units))
}

// decode returns the text of one shown string.
func (f *font) decode(s []byte) string {
	var b strings.Builder
	for _, code := range s {
		if f != nil {
			if t, ok := f.toUni[int(code)]; ok {
				b.WriteString(t)
				continue
			}
			if r, ok := f.encoding[int(code)]; ok {
				b.WriteRune(r)
				continue
			}
		}
		if code >= 32 && code < 127 {
			b.WriteByte(code)
		}
	}
	return b.String()
}

// width is the advance of a code in thousandths of the font size.
func (f *font) width(code byte) float64 {
	if f == nil {
		return 500
	}
	i := int(code) - f.first
	if i >= 0 && i < len(f.widths) {
		return f.widths[i]
	}
	if f.missing > 0 {
		return f.missing
	}
	return 500
}
