package apidoc

import (
	"encoding"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
)

// Verdict classifies a wire-struct field's nullability under the ONE policy
// shared by graph.Compile's shape derivation and the reflector's struct walk.
// Bytes agree with the document because this is, by construction, the rule
// encoding/json already applies.
//
// Precondition: callers must filter out fields tagged `json:"-"` and
// unexported fields BEFORE calling the policy. It answers "given a field that
// IS serialized, how does it appear", and does not itself detect skipped fields.
type Verdict int

const (
	VerdictPlain        Verdict = iota // always present, never null
	VerdictOptional                    // omitted when empty or zero: may be absent, never null
	VerdictNull                        // pointer, interface, slice or map without an omit option: present, may be null
	VerdictOptionalNull                // omitted interface, or pointer to a pointer, interface, slice or map: may be absent, may be null
)

// NullabilityPolicy decides a field's verdict; the type exists so tests can
// substitute DefaultNullability.
type NullabilityPolicy func(f reflect.StructField) Verdict

// DefaultNullability is the policy: omitzero, or omitempty on a kind
// encoding/json can find empty, => Optional, or OptionalNull on an interface or
// on a pointer to a pointer, interface, slice or map (a nil pointer is omitted,
// a nil element written as null) except a slice or map whose pointer has
// MarshalText and neither MarshalJSON nor MarshalJSONTo; otherwise a pointer,
// an interface, or a slice or map without a codec method of its own, => Null;
// else Plain.
func DefaultNullability(f reflect.StructField) Verdict {
	_, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
	omitEmpty, omitZero := false, false
	for _, opt := range strings.Split(opts, ",") {
		switch opt {
		case "omitempty":
			omitEmpty = true
		case "omitzero":
			omitZero = true
		}
	}
	if omitZero || omitEmpty && emptiable(f.Type) {
		// A non-nil interface holding a nil pointer is neither empty nor zero,
		// so encoding/json writes it as null.
		if f.Type.Kind() == reflect.Interface {
			return VerdictOptionalNull
		}
		if f.Type.Kind() == reflect.Pointer {
			switch f.Type.Elem().Kind() {
			case reflect.Pointer, reflect.Interface:
				return VerdictOptionalNull
			case reflect.Slice, reflect.Map:
				// encoding/json writes MarshalText's string for a nil slice or
				// map, never null, unless MarshalJSON or MarshalJSONTo takes
				// precedence.
				if hasJSONTo(f.Type) || !f.Type.Implements(textMarshalerType) || f.Type.Implements(jsonMarshalerType) {
					return VerdictOptionalNull
				}
			}
		}
		return VerdictOptional
	}
	switch f.Type.Kind() {
	case reflect.Pointer, reflect.Interface:
		return VerdictNull
	case reflect.Slice, reflect.Map:
		if !writesOwnNil(f.Type) {
			return VerdictNull
		}
	}
	return VerdictPlain
}

// emptiable reports whether omitempty can omit a value of t: encoding/json's
// legacy emptiness never holds for a struct or an array of positive length, so
// omitempty on those is a no-op.
func emptiable(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		return true
	case reflect.Array:
		return t.Len() == 0
	}
	return false
}

var (
	jsonMarshalerType = reflect.TypeFor[json.Marshaler]()
	textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()
	textAppenderType  = reflect.TypeFor[encoding.TextAppender]()
	errorType         = reflect.TypeFor[error]()
)

// appendTextProbe has only AppendText, which encoding/json calls only when it
// is backed by encoding/json/v2.
type appendTextProbe struct{}

func (appendTextProbe) AppendText(b []byte) ([]byte, error) { return append(b, 'x'), nil }

// hasV2 reports whether the linked encoding/json is backed by encoding/json/v2;
// core cannot import jsonshape's probe, which lives in a separate module.
var hasV2 = sync.OnceValue(func() bool {
	out, err := json.Marshal(appendTextProbe{})
	return err == nil && len(out) > 0 && out[0] == '"'
})

// hasJSONTo reports whether encoding/json calls a MarshalJSONTo method of t:
// only the v2 build does, and only for MarshalJSONTo(*jsontext.Encoder) error.
// The parameter is matched by package path and type name because
// encoding/json/jsontext builds only under goexperiment.jsonv2.
func hasJSONTo(t reflect.Type) bool {
	if !hasV2() {
		return false
	}
	m, ok := t.MethodByName("MarshalJSONTo")
	if !ok {
		return false
	}
	ft := m.Type
	if ft.NumIn() != 2 || ft.NumOut() != 1 || ft.Out(0) != errorType {
		return false
	}
	in := ft.In(1)
	return in.Kind() == reflect.Pointer && in.Elem().PkgPath() == "encoding/json/jsontext" && in.Elem().Name() == "Encoder"
}

// writesOwnNil reports whether a codec method may decide how a nil value is
// written. Pointer receivers count too, and AppendText and MarshalJSONTo only
// where encoding/json calls them, so the answer errs towards a non-null verdict.
func writesOwnNil(t reflect.Type) bool {
	v2 := hasV2()
	for _, c := range []reflect.Type{t, reflect.PointerTo(t)} {
		if c.Implements(jsonMarshalerType) || c.Implements(textMarshalerType) {
			return true
		}
		if !v2 {
			continue
		}
		if c.Implements(textAppenderType) {
			return true
		}
		if hasJSONTo(c) {
			return true
		}
	}
	return false
}
