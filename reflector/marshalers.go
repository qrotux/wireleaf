package reflector

import (
	"cmp"
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/apidoc"
)

var (
	jsonMarshalerType   = reflect.TypeFor[json.Marshaler]()
	textMarshalerType   = reflect.TypeFor[encoding.TextMarshaler]()
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
	timeType            = reflect.TypeFor[time.Time]()
	dateType            = reflect.TypeFor[jsonschema.Date]()
	// Matched by identity, not by name: on the current toolchain
	// json.RawMessage prints as jsontext.Value.
	rawMessageType = reflect.TypeFor[json.RawMessage]()
)

// implements reports whether t or *t implements iface: encoding/json finds a
// pointer method on an addressable value too.
func implements(t, iface reflect.Type) bool {
	return t.Implements(iface) || reflect.PointerTo(t).Implements(iface)
}

var jsonUnmarshalerType = reflect.TypeFor[json.Unmarshaler]()

// opaqueCodec describes as any value a struct whose JSON codec comes from an
// embedded non-struct type: encoding/json then reads or writes the whole
// struct through that codec, whose bytes its Go fields do not describe.
func opaqueCodec(params jsonschema.InterceptSchemaParams) (bool, error) {
	if params.Processed || !params.Value.IsValid() {
		return false, nil
	}
	t := apidoc.DerefType(params.Value.Type())
	if t == nil || t.Kind() != reflect.Struct || !hasCodec(t) || !embedsCodec(t, map[reflect.Type]bool{}) {
		return false, nil
	}
	*params.Schema = jsonschema.Schema{}
	return true, nil
}

func hasCodec(t reflect.Type) bool {
	return implements(t, jsonMarshalerType) || implements(t, jsonUnmarshalerType)
}

// embedsCodec reports whether a non-struct type reached through t's anonymous
// fields, directly or through embedded structs, has a JSON codec; only
// anonymous fields promote methods.
func embedsCodec(t reflect.Type, seen map[reflect.Type]bool) bool {
	if seen[t] {
		return false
	}
	seen[t] = true
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.Anonymous {
			continue
		}
		ft := apidoc.DerefType(f.Type)
		if ft.Kind() == reflect.Struct {
			if embedsCodec(ft, seen) {
				return true
			}
		} else if hasCodec(ft) {
			return true
		}
	}
	return false
}

// marshalerCase names the interface through which t writes JSON that its
// reflected schema may not describe.
func marshalerCase(t reflect.Type) (string, bool) {
	switch {
	// The reflector already maps time.Time to date-time and jsonschema.Date to
	// date; json.RawMessage and interfaces reflect as the typeless schema that
	// admits any bytes.
	case t == timeType || t == dateType || t == rawMessageType || t.Kind() == reflect.Interface:
		return "", false
	case implements(t, jsonMarshalerType):
		return "json.Marshaler", true
	// The engine reflects a TextMarshaler as a string only when it also
	// unmarshals text; otherwise it walks the fields or the kind, while
	// encoding/json writes the MarshalText output as a string.
	case implements(t, textMarshalerType) && !implements(t, textUnmarshalerType):
		return "encoding.TextMarshaler", true
	}
	return "", false
}

// recordMarshaler is the InterceptSchema option behind StrictMarshalers; it
// never changes the schema. An Exposer never reaches it: the engine's own
// setup hook runs first and stops the chain on one.
func (e *engine) recordMarshaler(params jsonschema.InterceptSchemaParams) (bool, error) {
	// Under a `component` tag the value becomes a $ref, and the tag refuses a
	// target holding a $ref, so nothing below it reaches the document.
	if params.Processed || e.componentDepth > 0 || !params.Value.IsValid() {
		return false, nil
	}
	t := apidoc.DerefType(params.Value.Type())
	if c, ok := marshalerCase(t); ok {
		e.marshalers[t] = c
	}
	return false, nil
}

// marshalerErr reports every unacknowledged type recordMarshaler saw.
func (e *engine) marshalerErr() error {
	type entry struct{ name, kind string }
	var entries []entry
	for t, c := range e.marshalers {
		if e.acked[t] {
			continue
		}
		name := t.String()
		if t.Name() != "" {
			name = t.PkgPath() + "." + t.Name()
		}
		entries = append(entries, entry{name, c})
	}
	if len(entries) == 0 {
		return nil
	}
	slices.SortFunc(entries, func(a, b entry) int {
		return cmp.Or(strings.Compare(a.name, b.name), strings.Compare(a.kind, b.kind))
	})
	list := make([]string, len(entries))
	for i, en := range entries {
		list[i] = en.name + " (" + en.kind + ")"
	}
	return fmt.Errorf("reflector: StrictMarshalers: %d type(s) write their own JSON but are reflected from their Go fields, which may not match the bytes they write; acknowledge each in Reflector.Marshalers and describe the difference with a Set delta: %s", len(entries), strings.Join(list, ", "))
}
