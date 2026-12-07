package pdftext

import (
	"bytes"
	"errors"
	"strconv"
)

// parser reads PDF syntax: the values of an object and the operands of a
// content stream share it.
type parser struct {
	src []byte
	pos int
}

// operator is a bare keyword of a content stream, such as "Tj".
type operator string

// text is a string operand with its escapes undone.
type text []byte

func isSpace(b byte) bool {
	return b == ' ' || b == '\n' || b == '\r' || b == '\t' || b == '\f' || b == 0
}

func isDelimiter(b byte) bool {
	switch b {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func (p *parser) skipSpace() {
	for p.pos < len(p.src) {
		b := p.src[p.pos]
		if isSpace(b) {
			p.pos++
		} else if b == '%' {
			for p.pos < len(p.src) && p.src[p.pos] != '\n' && p.src[p.pos] != '\r' {
				p.pos++
			}
		} else {
			return
		}
	}
}

// errEnd reports that the input ended.
var errEnd = errors.New("pdftext: unexpected end")

// value reads one value: a number, name, string, array, dictionary,
// reference or, inside a content stream, an operator.
func (p *parser) value() (any, error) {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return nil, errEnd
	}
	switch b := p.src[p.pos]; {
	case b == '/':
		return p.name(), nil
	case b == '(':
		return p.literal(), nil
	case b == '[':
		p.pos++
		var items []any
		for {
			p.skipSpace()
			if p.pos >= len(p.src) {
				return items, errEnd
			}
			if p.src[p.pos] == ']' {
				p.pos++
				return items, nil
			}
			v, err := p.value()
			if err != nil {
				return items, err
			}
			items = append(items, v)
		}
	case b == '<' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '<':
		p.pos += 2
		d := dict{}
		for {
			p.skipSpace()
			if p.pos >= len(p.src) {
				return d, errEnd
			}
			if bytes.HasPrefix(p.src[p.pos:], []byte(">>")) {
				p.pos += 2
				return d, nil
			}
			key, ok := p.keyName()
			if !ok {
				return d, errors.New("pdftext: bad dictionary key")
			}
			v, err := p.value()
			if err != nil {
				return d, err
			}
			d[key] = v
		}
	case b == '<':
		return p.hexString(), nil
	case b == ']' || b == '>' || b == ')' || b == '{' || b == '}':
		p.pos++
		return operator(string(b)), nil
	}
	return p.word(), nil
}

func (p *parser) keyName() (name, bool) {
	if p.pos >= len(p.src) || p.src[p.pos] != '/' {
		return "", false
	}
	return p.name(), true
}

func (p *parser) name() name {
	p.pos++
	start := p.pos
	for p.pos < len(p.src) && !isSpace(p.src[p.pos]) && !isDelimiter(p.src[p.pos]) {
		p.pos++
	}
	raw := p.src[start:p.pos]
	// #xx escapes a byte of the name.
	if bytes.IndexByte(raw, '#') >= 0 {
		var out []byte
		for i := 0; i < len(raw); i++ {
			if raw[i] == '#' && i+3 <= len(raw) {
				if n, err := strconv.ParseUint(string(raw[i+1:i+3]), 16, 8); err == nil {
					out = append(out, byte(n))
					i += 2
					continue
				}
			}
			out = append(out, raw[i])
		}
		raw = out
	}
	return name(raw)
}

// word reads a number, "true", "null", an indirect reference or an operator.
func (p *parser) word() any {
	start := p.pos
	for p.pos < len(p.src) && !isSpace(p.src[p.pos]) && !isDelimiter(p.src[p.pos]) {
		p.pos++
	}
	if p.pos == start {
		p.pos++
		return operator(p.src[start:p.pos])
	}
	w := string(p.src[start:p.pos])
	if n, err := strconv.ParseFloat(w, 64); err == nil {
		if r, ok := p.reference(w, n); ok {
			return r
		}
		return n
	}
	switch w {
	case "true":
		return true
	case "false":
		return false
	case "null":
		return nil
	}
	return operator(w)
}

// reference completes "N G R" after N has been read, and reports false,
// leaving the position alone, when what follows is not a reference.
func (p *parser) reference(first string, n float64) (ref, bool) {
	if n < 0 || n != float64(int(n)) || containsDot(first) {
		return 0, false
	}
	save := p.pos
	p.skipSpace()
	gen := p.pos
	for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
		p.pos++
	}
	if p.pos == gen {
		p.pos = save
		return 0, false
	}
	p.skipSpace()
	if p.pos < len(p.src) && p.src[p.pos] == 'R' && (p.pos+1 >= len(p.src) || isSpace(p.src[p.pos+1]) || isDelimiter(p.src[p.pos+1])) {
		p.pos++
		return ref(int(n)), true
	}
	p.pos = save
	return 0, false
}

func containsDot(s string) bool { return bytes.IndexByte([]byte(s), '.') >= 0 }

// literal reads "(…)" with its escapes and balanced parentheses.
func (p *parser) literal() text {
	p.pos++
	var out []byte
	depth := 1
	for p.pos < len(p.src) {
		b := p.src[p.pos]
		p.pos++
		switch {
		case b == '\\' && p.pos < len(p.src):
			e := p.src[p.pos]
			p.pos++
			switch e {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '\r':
				if p.pos < len(p.src) && p.src[p.pos] == '\n' {
					p.pos++
				}
			case '\n':
			case '0', '1', '2', '3', '4', '5', '6', '7':
				v := int(e - '0')
				for i := 0; i < 2 && p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '7'; i++ {
					v = v*8 + int(p.src[p.pos]-'0')
					p.pos++
				}
				out = append(out, byte(v))
			default:
				out = append(out, e)
			}
		case b == '(':
			depth++
			out = append(out, b)
		case b == ')':
			depth--
			if depth == 0 {
				return out
			}
			out = append(out, b)
		default:
			out = append(out, b)
		}
	}
	return out
}

func (p *parser) hexString() text {
	p.pos++
	var digits []byte
	for p.pos < len(p.src) && p.src[p.pos] != '>' {
		if c := p.src[p.pos]; !isSpace(c) {
			digits = append(digits, c)
		}
		p.pos++
	}
	p.pos++
	if len(digits)%2 == 1 {
		digits = append(digits, '0')
	}
	out := make([]byte, 0, len(digits)/2)
	for i := 0; i+1 < len(digits); i += 2 {
		n, err := strconv.ParseUint(string(digits[i:i+2]), 16, 8)
		if err != nil {
			continue
		}
		out = append(out, byte(n))
	}
	return out
}
