// Copyright (C) 2025 T-Force I/O
// SPDX-License-Identifier: MIT

package engine

import (
	"bytes"
	"encoding/json"
)

// Marshals v like json.MarshalIndent, but keeps arrays of scalars on one line, opens arrays of
// objects on their key's line ("[{"), and ends with a newline; encoding/json has no option for it.
// escapeHTML acts as json.Encoder.SetEscapeHTML, also inside json.RawMessage values.
func marshalCompactArrays(v any, indent string, escapeHTML bool) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(escapeHTML)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	compact := bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}) // Encode appends a newline

	w := compactArrayWriter{src: compact, dst: make([]byte, 0, len(compact)*2), indent: indent}
	w.writeValue(0)
	return append(w.dst, '\n'), nil
}

// compactArrayWriter re-indents compact JSON from src into dst; strings and numbers are copied
// verbatim, so escaping stays identical to encoding/json.
type compactArrayWriter struct {
	src    []byte
	pos    int
	dst    []byte
	indent string
}

// arrayLayout decides where the elements of an array are placed.
type arrayLayout int

const (
	layoutInline   arrayLayout = iota // scalars only: ["a", "b"]
	layoutHugged                      // objects only: [{ ... }, { ... }] with "]" on its own line
	layoutExpanded                    // anything else: one element per line, as json.MarshalIndent
)

func (w *compactArrayWriter) writeValue(depth int) {
	switch w.src[w.pos] {
	case '{':
		w.writeObject(depth+1, depth)
	case '[':
		w.writeArray(depth)
	default:
		w.writeScalar()
	}
}

// Writes members at memberDepth and the closing brace at closeDepth; they differ by two levels
// inside a hugged array, because the object shares its line with the array's "[".
func (w *compactArrayWriter) writeObject(memberDepth, closeDepth int) {
	w.pos++ // '{'
	w.dst = append(w.dst, '{')
	if w.src[w.pos] == '}' {
		w.pos++
		w.dst = append(w.dst, '}')
		return
	}
	for {
		w.writeNewline(memberDepth)
		w.writeScalar() // key
		w.pos++         // ':'
		w.dst = append(w.dst, ": "...)
		w.writeValue(memberDepth)
		if w.src[w.pos] != ',' {
			break
		}
		w.pos++
		w.dst = append(w.dst, ',')
	}
	w.pos++ // '}'
	w.writeNewline(closeDepth)
	w.dst = append(w.dst, '}')
}

func (w *compactArrayWriter) writeArray(depth int) {
	layout := w.arrayLayout()
	w.pos++ // '['
	w.dst = append(w.dst, '[')
	if w.src[w.pos] == ']' {
		w.pos++
		w.dst = append(w.dst, ']')
		return
	}
	for {
		switch layout {
		case layoutInline:
			w.writeScalar()
		case layoutHugged:
			w.writeObject(depth+2, depth+1)
		default:
			w.writeNewline(depth + 1)
			w.writeValue(depth + 1)
		}
		if w.src[w.pos] != ',' {
			break
		}
		w.pos++
		w.dst = append(w.dst, ',')
		if layout != layoutExpanded {
			w.dst = append(w.dst, ' ')
		}
	}
	w.pos++ // ']'
	if layout != layoutInline {
		w.writeNewline(depth)
	}
	w.dst = append(w.dst, ']')
}

// Scans the array starting at pos without consuming it; the layout must be known before the
// first element is written.
func (w *compactArrayWriter) arrayLayout() arrayLayout {
	hasScalar, hasObject, hasArray := false, false, false
	for i := w.pos + 1; w.src[i] != ']'; {
		switch w.src[i] {
		case '{':
			hasObject = true
		case '[':
			hasArray = true
		default:
			hasScalar = true
		}
		i = skipJSONValue(w.src, i)
		if w.src[i] == ',' {
			i++
		}
	}
	switch {
	case !hasObject && !hasArray:
		return layoutInline
	case !hasScalar && !hasArray:
		return layoutHugged
	default:
		return layoutExpanded
	}
}

// Copies one string, number, or literal verbatim.
func (w *compactArrayWriter) writeScalar() {
	end := skipJSONValue(w.src, w.pos)
	w.dst = append(w.dst, w.src[w.pos:end]...)
	w.pos = end
}

func (w *compactArrayWriter) writeNewline(depth int) {
	w.dst = append(w.dst, '\n')
	for range depth {
		w.dst = append(w.dst, w.indent...)
	}
}

// Returns the index just past the value starting at i; src must be valid compact JSON.
func skipJSONValue(src []byte, i int) int {
	nesting := 0
	for {
		switch src[i] {
		case '"':
			for i++; src[i] != '"'; i++ {
				if src[i] == '\\' {
					i++
				}
			}
		case '{', '[':
			nesting++
		case '}', ']':
			nesting--
		}
		i++
		if nesting == 0 && (i == len(src) || isJSONValueEnd(src[i])) {
			return i
		}
	}
}

func isJSONValueEnd(c byte) bool {
	return c == ',' || c == ':' || c == '}' || c == ']'
}
