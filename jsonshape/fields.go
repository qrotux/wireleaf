package jsonshape

import (
	"cmp"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Field is one struct field encoding/json writes and reads.
type Field struct {
	Name      string            // the JSON object key
	Index     []int             // for reflect.Value.FieldByIndex; may cross embedded pointers
	Type      reflect.Type      // the field's declared type
	OmitEmpty bool              // the linked encoding/json omits the key for an empty value
	OmitZero  bool              // the linked encoding/json omits the key for a zero value
	AsString  bool              // the string option is in effect: the value is written as a JSON string
	Embed     bool              // a map or json.RawMessage whose members are written in place of the field, after every named field; Name is empty
	Tag       reflect.StructTag // the field's whole struct tag, for keys other than json
}

var fieldsCache sync.Map // map[reflect.Type][]Field

// Fields returns the fields encoding/json writes and reads for t, in the order
// it writes them. It dereferences pointers; for a non-struct type it returns
// nil. On decode, encoding/json matches keys against these names
// case-insensitively, unless Go 1.27's default meets a case:strict option, and
// it fails on a field reached through a nil embedded pointer to an unexported
// struct, which it still writes when the pointer is set.
func Fields(t reflect.Type) []Field {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	cached, ok := fieldsCache.Load(t)
	if !ok {
		cached, _ = fieldsCache.LoadOrStore(t, typeFields(t))
	}
	fs := slices.Clone(cached.([]Field))
	for i := range fs {
		fs[i].Index = slices.Clone(fs[i].Index)
	}
	return fs
}

type field struct {
	Field
	tagged bool
}

// typeFields follows encoding/json's typeFields: a breadth-first walk of the
// embedded structs, then dominance per name, then index order with the Embed
// field, if any, last.
func typeFields(t reflect.Type) []Field {
	type queued struct {
		typ   reflect.Type
		index []int
	}
	var current []queued
	next := []queued{{typ: t}}

	// How many times a type was queued at the current level and the next. A
	// type reached twice at one level contributes each field twice, so
	// dominance drops them as a tie.
	var count, nextCount map[reflect.Type]int

	visited := map[reflect.Type]bool{}

	var fields []field

	for len(next) > 0 {
		current, next = next, current[:0]
		count, nextCount = nextCount, map[reflect.Type]int{}

		for _, q := range current {
			if visited[q.typ] {
				continue
			}
			visited[q.typ] = true

			for i := range q.typ.NumField() {
				sf := q.typ.Field(i)
				if sf.Anonymous {
					et := sf.Type
					if et.Kind() == reflect.Pointer {
						et = et.Elem()
					}
					if !sf.IsExported() && et.Kind() != reflect.Struct {
						continue
					}
				} else if !sf.IsExported() {
					continue
				}
				tag := sf.Tag.Get("json")
				if tag == "-" {
					continue
				}
				index := append(slices.Clone(q.index), i)

				ft := sf.Type
				if ft.Name() == "" && ft.Kind() == reflect.Pointer {
					ft = ft.Elem()
				}

				name, opts, _ := strings.Cut(tag, ",")
				walk := sf.Anonymous && ft.Kind() == reflect.Struct
				inPlace, embed := false, false
				switch {
				case isValidTag(name):
					walk = false
				case name != "":
					name, walk = probeName(tag, walk)
				}
				// A tag name the linked encoding/json does not read, such as
				// 'n', leaves the field as unnamed as an empty one.
				if name == "" && sf.IsExported() && embedOption(opts) {
					inPlace = true
					walk = ft.Kind() == reflect.Struct
					embed = !walk && embeddable(ft)
				}

				if !walk {
					tagged := name != ""
					if name == "" && !embed {
						name = sf.Name
					}
					f := field{Field: Field{Name: name, Index: index, Type: sf.Type, Embed: embed, Tag: sf.Tag}, tagged: tagged}
					// The v2-backed encoding/json drops every other option of a
					// field whose embed option it reads, even where the field's
					// type cannot be written in place.
					if !inPlace {
						f.OmitEmpty, f.OmitZero, f.AsString = optionsOf(tag, sf.Type)
					}
					fields = append(fields, f)
					if count[q.typ] > 1 {
						fields = append(fields, f)
					}
					continue
				}

				nextCount[ft]++
				if nextCount[ft] == 1 {
					next = append(next, queued{typ: ft, index: index})
				}
			}
		}
	}

	slices.SortFunc(fields, func(a, b field) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		if c := cmp.Compare(len(a.Index), len(b.Index)); c != 0 {
			return c
		}
		if a.tagged != b.tagged {
			if a.tagged {
				return -1
			}
			return +1
		}
		return slices.Compare(a.Index, b.Index)
	})

	// Per name, the shallowest field wins, a tagged one over untagged ones at
	// its depth; two candidates left at that depth drop the name altogether.
	var out []Field
	for i := 0; i < len(fields); {
		j := i + 1
		for j < len(fields) && fields[j].Name == fields[i].Name {
			j++
		}
		if j-i == 1 || len(fields[i].Index) != len(fields[i+1].Index) || fields[i].tagged != fields[i+1].tagged {
			out = append(out, fields[i].Field)
		}
		i = j
	}

	// The v2-backed encoding/json writes an embedded map's members after every
	// named field, wherever the map is declared.
	slices.SortFunc(out, func(a, b Field) int {
		if a.Embed != b.Embed {
			if a.Embed {
				return +1
			}
			return -1
		}
		return slices.Compare(a.Index, b.Index)
	})
	return out
}

// embedOption reports whether the linked encoding/json reads an embed option
// among opts, the options of an unnamed field's tag. Legacy reads none.
func embedOption(opts string) bool {
	if !V2() {
		return false
	}
	for opts != "" {
		var opt string
		opt, opts, _ = strings.Cut(opts, ",")
		switch opt {
		case "embed":
			return true
		case "", "omitempty", "omitzero", "string":
		default:
			if _, _, _, embed := probeOption(opt); embed {
				return true
			}
		}
	}
	return false
}

// embeddable reports whether the v2-backed encoding/json writes the members of
// a field of type ft, after one unnamed pointer, in place under an embed
// option: a json.RawMessage, or a map whose string-kind key has no codec
// method on the key type or its pointer.
func embeddable(ft reflect.Type) bool {
	return ft == rawMessageType ||
		ft.Kind() == reflect.Map && ft.Key().Kind() == reflect.String && CodecOf(ft.Key()) == (Codec{})
}

// optionsOf reads the options of a json tag for a field of type ft. The three
// words both implementations read are matched directly; any other option is
// asked of the linked encoding/json.
func optionsOf(tag string, ft reflect.Type) (omitEmpty, omitZero, asString bool) {
	_, opts, _ := strings.Cut(tag, ",")
	str := false
	for opts != "" {
		var opt string
		opt, opts, _ = strings.Cut(opts, ",")
		switch opt {
		case "":
		case "omitempty":
			omitEmpty = true
		case "omitzero":
			omitZero = true
		case "string":
			str = true
		default:
			e, z, s, _ := probeOption(opt)
			omitEmpty, omitZero, str = omitEmpty || e, omitZero || z, str || s
		}
	}
	return omitEmpty, omitZero, str && quotable(ft)
}

// quotable reports whether a recognised string option takes effect for a field
// of type ft. The v2-backed encoding/json also follows a named pointer type,
// and also writes through MarshalJSONTo or AppendText instead of quoting.
func quotable(ft reflect.Type) bool {
	if ft.Kind() == reflect.Pointer && (ft.Name() == "" || V2()) {
		ft = ft.Elem()
	}
	switch ft.Kind() {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.String:
	default:
		return false
	}
	// NoMethod means neither ft nor *ft has the method, so this is the
	// addressable form, where a pointer-receiver marshaler takes over.
	c := CodecOf(ft)
	if c.MarshalJSON != NoMethod || c.MarshalText != NoMethod {
		return false
	}
	// json.Number's MarshalJSONTo honours the string option.
	return !V2() || ((c.MarshalJSONTo == NoMethod || ft == numberType) && c.AppendText == NoMethod)
}

var (
	numberType     = reflect.TypeFor[json.Number]()
	rawMessageType = reflect.TypeFor[json.RawMessage]()
)

// isValidTag is encoding/json's legacy rule for a tag name.
func isValidTag(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		switch {
		case strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", c):
			// Backslash and quote characters are reserved, but any other
			// punctuation is allowed in a tag name.
		case !unicode.IsLetter(c) && !unicode.IsDigit(c):
			return false
		}
	}
	return true
}
