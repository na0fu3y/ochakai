package domain

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// NULAt reports where in v a NUL (U+0000) sits, as the path a caller
// would name it by — `title`, `sources[0].resource`, `attrs.x-team` —
// and whether there is one at all.
//
// A NUL is not text ochakai can keep. Everything it stores lands in
// PostgreSQL's text and jsonb, and neither can hold U+0000: the write
// failed in the database and came back a 500 that blamed the server for
// the caller's byte. An OKF document is UTF-8 Markdown, and the only way
// a YAML frontmatter can carry a NUL is the `\0` escape, so refusing one
// costs no document anybody writes as text — the same line ValidStatus
// draws for a status. Callers check here once, where a request's values
// arrive, so that the refusal is a 400 naming the value rather than a
// check scattered over every column.
//
// v is walked the way it travels as JSON: a struct field by its json
// name (a field tagged "-" is not on the wire and is skipped — the
// caller checks it on its own terms), a map by its keys and values, a
// slice by index. A NUL in a map key reports the path of that key.
func NULAt(v any) (string, bool) {
	return nulAt(reflect.ValueOf(v), "")
}

func nulAt(v reflect.Value, path string) (string, bool) {
	switch v.Kind() {
	case reflect.String:
		return path, strings.ContainsRune(v.String(), 0)
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return "", false
		}
		return nulAt(v.Elem(), path)
	case reflect.Slice, reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			return "", false // bytes are not text: a file's contents are its own
		}
		for i := range v.Len() {
			if p, ok := nulAt(v.Index(i), fmt.Sprintf("%s[%d]", path, i)); ok {
				return p, true
			}
		}
	case reflect.Map:
		keys := v.MapKeys()
		// Sorted so that a value with two NULs names the same one every
		// time it is sent.
		slices.SortFunc(keys, func(a, b reflect.Value) int {
			return strings.Compare(fmt.Sprint(a.Interface()), fmt.Sprint(b.Interface()))
		})
		for _, k := range keys {
			name := fmt.Sprint(k.Interface())
			if strings.ContainsRune(name, 0) {
				// Quoted, so the answer does not carry the byte it refuses.
				return fieldPath(path, strconv.Quote(name)), true
			}
			p := fieldPath(path, name)
			if p, ok := nulAt(v.MapIndex(k), p); ok {
				return p, true
			}
		}
	case reflect.Struct:
		t := v.Type()
		for i := range t.NumField() {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			p := path
			if !f.Anonymous {
				p = fieldPath(path, name)
			}
			if p, ok := nulAt(v.Field(i), p); ok {
				return p, true
			}
		}
	default:
		// Numbers, booleans and the kinds JSON cannot carry hold no text.
	}
	return "", false
}

func fieldPath(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// NULRefusal is the sentence a refused NUL is answered with, naming
// where it was: one wording on every surface, so that a caller meets the
// same reason whether it wrote through REST, MCP or an import.
func NULRefusal(where string) string {
	return fmt.Sprintf("%s holds a NUL (U+0000), which no text ochakai stores can carry — remove it", where)
}

// UTF8Refusal is the sentence bytes that are not UTF-8 are answered
// with. PostgreSQL refuses them as it refuses a NUL, and storing a
// repaired copy would keep text nobody wrote.
func UTF8Refusal(where string) string {
	return fmt.Sprintf("%s is not valid UTF-8, which is the only encoding ochakai stores text in — convert it to UTF-8", where)
}

// NULInDocumentRefusal is NULRefusal for a value read out of a document,
// where the NUL is most likely a YAML `\0` escape the writer did not
// mean as a byte.
func NULInDocumentRefusal(where string) string {
	return NULRefusal(where) + " (in YAML, the escape `\\0` spells one; an OKF document is UTF-8 Markdown text)"
}
