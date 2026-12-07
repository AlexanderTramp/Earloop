package pdftext

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
)

// ref is an indirect reference, "12 0 R".
type ref int

// name is a PDF name, "/Font".
type name string

// dict is a PDF dictionary.
type dict map[name]any

// object is one top-level "N 0 obj" body: its value and, for a stream, the
// bytes between "stream" and "endstream" as stored.
type object struct {
	value  any
	stream []byte
}

// document is the objects of a file by number.
type document struct {
	objects map[int]object
}

var objectHeader = regexp.MustCompile(`(\d+)\s+(\d+)\s+obj\b`)

// errUnsupported marks files this reader does not handle, such as ones that
// pack objects into object streams.
var errUnsupported = errors.New("pdftext: unsupported file")

// load reads every "N G obj" of data. The files this package targets come
// from word processors and print dialogs and keep their objects in plain
// sight; one that compresses them into object streams is refused.
func load(data []byte) (*document, error) {
	if !bytes.HasPrefix(bytes.TrimLeft(data, "\xef\xbb\xbf \r\n"), []byte("%PDF-")) {
		return nil, errors.New("pdftext: not a PDF file")
	}
	if bytes.Contains(data, []byte("/ObjStm")) || bytes.Contains(data, []byte("/Encrypt")) {
		return nil, errUnsupported
	}
	doc := &document{objects: map[int]object{}}
	for _, loc := range objectHeader.FindAllSubmatchIndex(data, -1) {
		number, _ := strconv.Atoi(string(data[loc[2]:loc[3]]))
		body := data[loc[1]:]
		p := &parser{src: body}
		value, err := p.value()
		if err != nil {
			continue
		}
		obj := object{value: value}
		if d, ok := value.(dict); ok {
			p.skipSpace()
			if bytes.HasPrefix(p.src[p.pos:], []byte("stream")) {
				obj.stream = streamBytes(p, d, doc)
			}
		}
		doc.objects[number] = obj
	}
	if len(doc.objects) == 0 {
		return nil, errors.New("pdftext: no objects found")
	}
	return doc, nil
}

// streamBytes returns the raw bytes of the stream that starts at p. A direct
// /Length is trusted when "endstream" follows it; otherwise the keyword is
// searched for.
func streamBytes(p *parser, d dict, doc *document) []byte {
	start := p.pos + len("stream")
	if start < len(p.src) && p.src[start] == '\r' {
		start++
	}
	if start < len(p.src) && p.src[start] == '\n' {
		start++
	}
	if n, ok := d["Length"].(float64); ok {
		end := start + int(n)
		if end <= len(p.src) && bytes.HasPrefix(bytes.TrimLeft(p.src[end:], "\r\n "), []byte("endstream")) {
			return p.src[start:end]
		}
	}
	end := bytes.Index(p.src[start:], []byte("endstream"))
	if end < 0 {
		return p.src[start:]
	}
	return bytes.TrimRight(p.src[start:start+end], "\r\n")
}

// resolve follows references to the value they name.
func (d *document) resolve(v any) any {
	for i := 0; i < 16; i++ {
		r, ok := v.(ref)
		if !ok {
			return v
		}
		v = d.objects[int(r)].value
	}
	return nil
}

func (d *document) dict(v any) dict {
	out, _ := d.resolve(v).(dict)
	return out
}

func (d *document) array(v any) []any {
	out, _ := d.resolve(v).([]any)
	return out
}

func (d *document) number(v any) (float64, bool) {
	n, ok := d.resolve(v).(float64)
	return n, ok
}

func (d *document) name(v any) name {
	n, _ := d.resolve(v).(name)
	return n
}

// decoded returns the stream of the object a reference names, with its
// filters undone. Only FlateDecode (without a predictor) and DCTDecode are
// known: the second is returned untouched, as image data.
func (d *document) decoded(v any) ([]byte, dict, error) {
	r, ok := v.(ref)
	if !ok {
		return nil, nil, errors.New("pdftext: not a stream reference")
	}
	obj, ok := d.objects[int(r)]
	if !ok || obj.stream == nil {
		return nil, nil, fmt.Errorf("pdftext: object %d is not a stream", int(r))
	}
	attrs, _ := obj.value.(dict)
	filters := d.filterNames(attrs["Filter"])
	data := obj.stream
	for _, f := range filters {
		switch f {
		case "FlateDecode", "Fl":
			zr, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				return nil, attrs, err
			}
			out, err := io.ReadAll(zr)
			if err != nil && len(out) == 0 {
				return nil, attrs, err
			}
			data = out
		case "DCTDecode", "DCT":
			return data, attrs, nil
		default:
			return nil, attrs, fmt.Errorf("pdftext: filter %s is not supported", f)
		}
	}
	return data, attrs, nil
}

func (d *document) filterNames(v any) []name {
	switch f := d.resolve(v).(type) {
	case name:
		return []name{f}
	case []any:
		out := make([]name, 0, len(f))
		for _, item := range f {
			out = append(out, d.name(item))
		}
		return out
	}
	return nil
}
