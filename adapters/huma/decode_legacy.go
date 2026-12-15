//go:build !go1.27 || !goexperiment.jsonv2

package huma

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/qrotux/wireleaf/jsonshape"
)

// unmarshalBody is json.Unmarshal with object keys matched to struct fields
// byte-for-byte, as the strict-casing validator matches them; a field tagged
// case:ignore still matches any case. This encoding/json folds every key, so
// the members no field takes exactly are dropped before it decodes.
func unmarshalBody(data []byte, v any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() {
		return json.Unmarshal(data, v)
	}
	t, ok := decodedType(rv.Type().Elem())
	if !ok || !json.Valid(data) {
		return json.Unmarshal(data, v)
	}
	w := keyFilter{data: data}
	w.value(skipSpace(data, 0), t)
	if w.dropped {
		data = w.out.Bytes()
	}
	return json.Unmarshal(data, v)
}

// keyFilter copies valid JSON to out in one pass, following the Go type each
// value decodes into and leaving out the members no struct field takes. Each
// byte of data is scanned once: breaks if a value it descends into is also
// skipped whole, which makes a deep recursive body quadratic.
type keyFilter struct {
	data    []byte
	out     bytes.Buffer
	dropped bool
}

// value copies the value starting at data[i] and returns the index after it.
func (w *keyFilter) value(i int, t reflect.Type) int {
	if t != nil {
		if t, ok := decodedType(t); ok {
			switch c := w.data[i]; {
			case c == '{' && t.Kind() == reflect.Struct:
				return w.object(i, lookupOf(t).field)
			case c == '{' && t.Kind() == reflect.Map:
				return w.object(i, func(string) (reflect.Type, bool) { return t.Elem(), true })
			case c == '[' && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array):
				return w.array(i, t.Elem())
			}
		}
	}
	end := skipValue(w.data, i)
	w.out.Write(w.data[i:end])
	return end
}

// object copies the object at data[i], keeping the members member keeps and
// walking each kept value with the type member returns.
func (w *keyFilter) object(i int, member func(key string) (reflect.Type, bool)) int {
	w.out.WriteByte('{')
	i = skipSpace(w.data, i+1)
	first := true
	for w.data[i] != '}' {
		end := skipString(w.data, i)
		key := w.data[i:end]
		i = skipSpace(w.data, skipSpace(w.data, end)+1) // past the colon
		if t, keep := member(decodeKey(key)); keep {
			if !first {
				w.out.WriteByte(',')
			}
			first = false
			w.out.Write(key)
			w.out.WriteByte(':')
			i = w.value(i, t)
		} else {
			w.dropped = true
			i = skipValue(w.data, i)
		}
		if i = skipSpace(w.data, i); w.data[i] == ',' {
			i = skipSpace(w.data, i+1)
		}
	}
	w.out.WriteByte('}')
	return i + 1
}

// array copies the array at data[i], walking each element as elem.
func (w *keyFilter) array(i int, elem reflect.Type) int {
	w.out.WriteByte('[')
	i = skipSpace(w.data, i+1)
	first := true
	for w.data[i] != ']' {
		if !first {
			w.out.WriteByte(',')
		}
		first = false
		if i = skipSpace(w.data, w.value(i, elem)); w.data[i] == ',' {
			i = skipSpace(w.data, i+1)
		}
	}
	w.out.WriteByte(']')
	return i + 1
}

// decodedType dereferences t and reports whether json.Unmarshal decodes into
// it member by member: a struct, map, slice or array with no UnmarshalJSON,
// UnmarshalText or UnmarshalJSONFrom (read when encoding/json is v2-backed) on
// any pointer level, since those take the bytes whole.
func decodedType(t reflect.Type) (reflect.Type, bool) {
	for {
		c := jsonshape.CodecOf(t)
		if c.UnmarshalJSON != jsonshape.NoMethod || c.UnmarshalText != jsonshape.NoMethod ||
			c.UnmarshalJSONFrom != jsonshape.NoMethod {
			return nil, false
		}
		if t.Kind() != reflect.Pointer {
			break
		}
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct, reflect.Map, reflect.Slice, reflect.Array:
		return t, true
	}
	return nil, false
}

// fieldLookup is the key matching of one struct type, built once from
// jsonshape.Fields so the cost per key does not grow with the field count.
type fieldLookup struct {
	exact      map[string]reflect.Type
	caseIgnore []jsonshape.Field
	embed      bool
}

var fieldLookups sync.Map // map[reflect.Type]*fieldLookup

func lookupOf(t reflect.Type) *fieldLookup {
	if l, ok := fieldLookups.Load(t); ok {
		return l.(*fieldLookup)
	}
	fields := jsonshape.Fields(t)
	l := &fieldLookup{exact: make(map[string]reflect.Type, len(fields))}
	for _, f := range fields {
		if f.Embed {
			l.embed = true
			continue
		}
		if _, dup := l.exact[f.Name]; !dup {
			l.exact[f.Name] = f.Type
		}
		if caseIgnore(f) {
			l.caseIgnore = append(l.caseIgnore, f)
		}
	}
	cached, _ := fieldLookups.LoadOrStore(t, l)
	return cached.(*fieldLookup)
}

// field returns the type of the field that takes key, and whether one does.
// An embed field takes every key, so it returns a nil type to stop there.
func (l *fieldLookup) field(key string) (reflect.Type, bool) {
	if t, ok := l.exact[key]; ok {
		return t, true
	}
	for _, f := range l.caseIgnore {
		if strings.EqualFold(f.Name, key) {
			return f.Type, true
		}
	}
	return nil, l.embed
}

// caseIgnore reports whether f's json tag carries the case:ignore option, under
// which keys that fold onto f's name stay for json.Unmarshal to match.
func caseIgnore(f jsonshape.Field) bool {
	_, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
	for opts != "" {
		var opt string
		opt, opts, _ = strings.Cut(opts, ",")
		if opt == "case:ignore" {
			return true
		}
	}
	return false
}

// decodeKey returns the string the quoted key decodes to, invalid UTF-8
// replaced as json.Unmarshal replaces it.
func decodeKey(quoted []byte) string {
	inner := quoted[1 : len(quoted)-1]
	if bytes.IndexByte(inner, '\\') < 0 && utf8.Valid(inner) {
		return string(inner)
	}
	var s string
	if err := json.Unmarshal(quoted, &s); err != nil {
		return ""
	}
	return s
}

func skipSpace(data []byte, i int) int {
	for i < len(data) {
		switch data[i] {
		case ' ', '\t', '\n', '\r':
			i++
		default:
			return i
		}
	}
	return i
}

// skipString returns the index after the string whose opening quote is at data[i].
func skipString(data []byte, i int) int {
	for i++; i < len(data); i++ {
		switch data[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return i
}

// skipValue returns the index after the valid JSON value starting at data[i].
func skipValue(data []byte, i int) int {
	switch data[i] {
	case '"':
		return skipString(data, i)
	case '{', '[':
		depth := 0
		for i < len(data) {
			switch data[i] {
			case '"':
				i = skipString(data, i)
				continue
			case '{', '[':
				depth++
			case '}', ']':
				if depth--; depth == 0 {
					return i + 1
				}
			}
			i++
		}
		return i
	}
	for i < len(data) {
		switch data[i] {
		case ',', '}', ']', ' ', '\t', '\n', '\r':
			return i
		}
		i++
	}
	return i
}
