package reflector

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/jsonshape"
)

// enumType is the one scalar JSON type the Enum or NamedEnum values of the
// non-pointer scalar type t share, null counting for none, when a MarshalJSON
// visible at the reach writes t and its kind does not admit some value. It is
// "" otherwise, also for an Enum that fails or is skipped, whose failure the
// hooks meet, so that a reach never sees half a flip.
func (w *walker) enumType(t reflect.Type, visible bool) string {
	kind := kindType(t)
	switch kind {
	case "", "object", "array":
		return ""
	}
	if declares(t) || fixedSchema(t) != nil {
		return ""
	}
	if c, _ := visibleCodec(t, visible); c.MarshalJSON == jsonshape.NoMethod {
		return ""
	}
	vals, _, fail := w.typeEnum(t, reflect.Value{})
	if fail != nil {
		return ""
	}
	var typ string
	foreign := false
	for _, v := range vals {
		b, ok := admits(kind, v)
		if len(b) == 0 {
			return ""
		}
		var vt string
		switch b[0] {
		case 'n':
			continue
		case '"':
			vt = "string"
		case 't', 'f':
			vt = "boolean"
		case '{', '[':
			return ""
		default:
			vt = "number"
			if _, ok := admits("integer", v); ok {
				vt = "integer"
			}
		}
		foreign = foreign || !ok
		switch {
		case typ == "" || typ == vt:
			typ = vt
		case (typ == "integer" || typ == "number") && (vt == "integer" || vt == "number"):
			typ = "number"
		default:
			return ""
		}
	}
	if !foreign {
		return ""
	}
	return typ
}

func kindType(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		return "object"
	case reflect.Slice, reflect.Array:
		return "array"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.String:
		return "string"
	}
	return ""
}

// singleType is the one JSON type besides null in types, or "".
func singleType(types []string) string {
	var out string
	for _, s := range types {
		switch {
		case s == "null":
		case out != "":
			return ""
		default:
			out = s
		}
	}
	return out
}

// article is the indefinite article of a JSON type name; null, a single
// value, takes none.
func article(typ string) string {
	if typ == "null" {
		return typ
	}
	if strings.ContainsRune("aeiou", rune(typ[0])) {
		return "an " + typ
	}
	return "a " + typ
}

// scalarEnum refuses an Enum or NamedEnum value of t that the scalar node n,
// t's walked shape at a reach, does not admit, or that lies outside t's kind
// range on an integer or float32 node, as checkValue holds a tag. marshaler
// reports a MarshalJSON visible at the reach: its values then take the
// node's type only when they share one, so values of several JSON types are
// named, and an object or array value is named before a scalar the kind
// refuses.
func scalarEnum(t reflect.Type, n *apidoc.IRNode, vals []any, marshaler bool, path string) error {
	typ := singleType(n.Types)
	if n.Kind != apidoc.KindScalar || typ == "" {
		return nil
	}
	method := enumMethod(t)
	refused := func(b []byte) error {
		return pathErrorf(path, "%v.%s value %s is not %s, the JSON type the type is written as; return values of that type",
			methodOwner(t, method), method, b, article(typ))
	}
	if marshaler {
		var kinds []string
		var nested []byte
		number := "integer"
		for _, v := range vals {
			b, err := json.Marshal(v)
			if err != nil || len(b) == 0 {
				continue
			}
			var k string
			switch b[0] {
			case 'n':
				continue
			case '{', '[':
				if nested == nil {
					nested = b
				}
				continue
			case '"':
				k = "string"
			case 't', 'f':
				k = "boolean"
			default:
				k = "number"
				if _, ok := admits("integer", v); !ok {
					number = "number"
				}
			}
			if !slices.Contains(kinds, k) {
				kinds = append(kinds, k)
			}
		}
		if len(kinds) > 1 {
			names := make([]string, len(kinds))
			for i, k := range kinds {
				if k == "number" {
					k = number
				}
				names[i] = article(k)
			}
			return pathErrorf(path, "%v.%s values are of several JSON types (%s); a type with MarshalJSON takes its JSON type from its Enum values only when they share one",
				methodOwner(t, method), method, strings.Join(names, ", "))
		}
		if nested != nil {
			return refused(nested)
		}
	}
	for _, v := range vals {
		b, ok := admits(typ, v)
		if !ok {
			return refused(b)
		}
		if len(b) == 0 || b[0] == 'n' {
			continue
		}
		wide := typ == "integer" && outOfRange(t, string(b))
		if typ == "number" && t.Kind() == reflect.Float32 {
			_, err := strconv.ParseFloat(string(b), 32)
			wide = errors.Is(err, strconv.ErrRange)
		}
		if wide {
			return pathErrorf(path, "%v.%s value %s is out of range for %s; return values in range",
				methodOwner(t, method), method, b, t.Kind())
		}
	}
	return nil
}

// admits reports whether a node of JSON type typ admits the value v, and v's
// JSON text. null is a matter of the node's nullability, not of its type.
func admits(typ string, v any) ([]byte, bool) {
	b, err := json.Marshal(v)
	if err != nil || len(b) == 0 {
		return b, true
	}
	switch b[0] {
	case 'n':
		return b, true
	case '"':
		return b, typ == "string"
	case '{':
		return b, typ == "object"
	case '[':
		return b, typ == "array"
	case 't', 'f':
		return b, typ == "boolean"
	}
	f, err := strconv.ParseFloat(string(b), 64)
	return b, typ == "number" || typ == "integer" && err == nil && f == math.Trunc(f)
}
