//go:build !go1.27 || !goexperiment.jsonv2

package huma

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"

	"github.com/qrotux/wireleaf/jsonshape"
)

// unmarshalBody is json.Unmarshal with object keys matched to struct fields
// byte-for-byte, as the strict-casing validator matches them; a field tagged
// case:ignore still matches any case. This encoding/json folds every key, so
// the members no field takes exactly are dropped before it decodes.
func unmarshalBody(data []byte, v any) error {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || !json.Valid(data) {
		return json.Unmarshal(data, v)
	}
	if out, dropped := dropMiscased(data, rv.Type().Elem()); dropped {
		data = out
	}
	return json.Unmarshal(data, v)
}

// dropMiscased follows t through data the way json.Unmarshal does and reports
// whether it dropped a member somewhere; it returns data itself otherwise.
func dropMiscased(data []byte, t reflect.Type) ([]byte, bool) {
	t, ok := decodedType(t)
	if !ok {
		return data, false
	}
	if t.Kind() == reflect.Struct {
		fields := jsonshape.Fields(t)
		return dropMembers(data, func(key string) (reflect.Type, bool) { return fieldFor(fields, key) })
	}
	elem := t.Elem()
	if _, ok := decodedType(elem); !ok {
		return data, false
	}
	if t.Kind() == reflect.Map {
		return dropMembers(data, func(string) (reflect.Type, bool) { return elem, true })
	}
	return dropInElements(data, elem)
}

// decodedType dereferences t and reports whether json.Unmarshal decodes into
// it member by member: a struct, map, slice or array with no UnmarshalJSON or
// UnmarshalText on any pointer level, since those take the bytes whole.
func decodedType(t reflect.Type) (reflect.Type, bool) {
	for {
		c := jsonshape.CodecOf(t)
		if c.UnmarshalJSON != jsonshape.NoMethod || c.UnmarshalText != jsonshape.NoMethod {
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

// fieldFor returns the type of the field that takes key, and whether one does.
// An embed field takes every key, so it returns a nil type to stop there.
func fieldFor(fields []jsonshape.Field, key string) (reflect.Type, bool) {
	for _, f := range fields {
		if f.Name == key && !f.Embed {
			return f.Type, true
		}
	}
	for _, f := range fields {
		if caseIgnore(f) && strings.EqualFold(f.Name, key) {
			return f.Type, true
		}
	}
	for _, f := range fields {
		if f.Embed {
			return nil, true
		}
	}
	return nil, false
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

// dropMembers rebuilds the object data without the members member does not
// keep, recursing into each kept value with the type member returns.
func dropMembers(data []byte, member func(key string) (reflect.Type, bool)) ([]byte, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return data, false
	}
	var out bytes.Buffer
	out.WriteByte('{')
	dropped := false
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return data, false
		}
		key, _ := tok.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return data, false
		}
		t, keep := member(key)
		if !keep {
			dropped = true
			continue
		}
		if t != nil {
			if v, ok := dropMiscased(value, t); ok {
				value, dropped = v, true
			}
		}
		k, err := json.Marshal(key)
		if err != nil {
			return data, false
		}
		if out.Len() > 1 {
			out.WriteByte(',')
		}
		out.Write(k)
		out.WriteByte(':')
		out.Write(value)
	}
	if !dropped {
		return data, false
	}
	out.WriteByte('}')
	return out.Bytes(), true
}

// dropInElements rebuilds the array data with each element passed through
// dropMiscased for elem.
func dropInElements(data []byte, elem reflect.Type) ([]byte, bool) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return data, false
	}
	var out bytes.Buffer
	out.WriteByte('[')
	dropped := false
	for dec.More() {
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return data, false
		}
		if v, ok := dropMiscased(value, elem); ok {
			value, dropped = v, true
		}
		if out.Len() > 1 {
			out.WriteByte(',')
		}
		out.Write(value)
	}
	if !dropped {
		return data, false
	}
	out.WriteByte(']')
	return out.Bytes(), true
}
