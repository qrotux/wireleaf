package apidoc

import (
	"reflect"
	"strings"
)

// Verdict classifies a wire-struct field's nullability under the ONE policy
// shared by graph.Compile's shape derivation and the reflector's struct walk.
// Bytes agree with the document because this is, by construction, the rule
// encoding/json already applies — with one
// documented approximation: the omitempty => Optional arm assumes an omittable
// kind (bool, numbers, string, pointer, interface, slice, map, array). On a
// non-omittable kind (e.g. a struct such as time.Time) encoding/json emits the
// field regardless, so "optional" in the document is a superset of the actual
// always-present bytes: every real response still validates, but the document
// permits an absence the encoder never produces.
//
// Precondition: callers must filter out fields tagged `json:"-"` and
// unexported fields BEFORE calling the policy. It answers "given a field that
// IS serialized, how does it appear", and does not itself detect skipped fields.
type Verdict int

const (
	VerdictPlain        Verdict = iota // always present, never null
	VerdictOptional                    // omitempty: may be absent, never null
	VerdictNull                        // pointer w/o omitempty: present, may be null
	VerdictOptionalNull                // omitempty pointer to a pointer, interface, slice or map: may be absent, may be null
)

// NullabilityPolicy decides a field's verdict; the type exists so tests can
// substitute DefaultNullability.
type NullabilityPolicy func(f reflect.StructField) Verdict

// DefaultNullability is the policy: a pointer without omitempty/omitzero
// => Null; omitempty or omitzero on a pointer to a pointer, interface, slice
// or map => OptionalNull (a nil pointer is omitted, a nil element written as
// null), except a slice or map whose pointer has MarshalText and neither
// MarshalJSON nor MarshalJSONTo; any other omitempty or omitzero => Optional
// (absent, never null); else Plain.
func DefaultNullability(f reflect.StructField) Verdict {
	tag := f.Tag.Get("json")
	omit := false
	if idx := strings.Index(tag, ","); idx >= 0 {
		for _, opt := range strings.Split(tag[idx+1:], ",") {
			if opt == "omitempty" || opt == "omitzero" {
				omit = true
			}
		}
	}
	if omit {
		if f.Type.Kind() == reflect.Pointer {
			switch f.Type.Elem().Kind() {
			case reflect.Pointer, reflect.Interface:
				return VerdictOptionalNull
			case reflect.Slice, reflect.Map:
				// encoding/json writes MarshalText's string for a nil slice or
				// map, never null, unless MarshalJSON or MarshalJSONTo takes
				// precedence. MarshalJSONTo is matched by name because
				// encoding/json/jsontext builds only under goexperiment.jsonv2.
				_, jsonTo := f.Type.MethodByName("MarshalJSONTo")
				if jsonTo || !f.Type.Implements(textMarshalerType) || f.Type.Implements(jsonMarshalerType) {
					return VerdictOptionalNull
				}
			}
		}
		return VerdictOptional
	}
	if f.Type.Kind() == reflect.Pointer {
		return VerdictNull
	}
	return VerdictPlain
}
