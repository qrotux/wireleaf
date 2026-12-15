package apidoc

import (
	"encoding"
	"encoding/json"
	"reflect"
	"strings"
)

// NilAsNull returns a policy that marks a slice or map field without an omit
// option as nullable, since encoding/json writes a nil slice or map as null;
// nil base means DefaultNullability.
func NilAsNull(base NullabilityPolicy) NullabilityPolicy {
	if base == nil {
		base = DefaultNullability
	}
	return func(f reflect.StructField) Verdict {
		v := base(f)
		if v != VerdictPlain {
			return v
		}
		if k := f.Type.Kind(); k != reflect.Slice && k != reflect.Map {
			return v
		}
		if hasOmitOption(f.Tag.Get("json")) || writesOwnNil(f.Type) {
			return v
		}
		return VerdictNull
	}
}

func hasOmitOption(tag string) bool {
	_, opts, _ := strings.Cut(tag, ",")
	for _, opt := range strings.Split(opts, ",") {
		if opt == "omitempty" || opt == "omitzero" {
			return true
		}
	}
	return false
}

var (
	jsonMarshalerType = reflect.TypeFor[json.Marshaler]()
	textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()
	textAppenderType  = reflect.TypeFor[encoding.TextAppender]()
)

// writesOwnNil reports whether a codec method may decide how a nil value is
// written. Pointer receivers and the methods only one encoder honours count too,
// so the answer errs towards leaving the field to the base policy.
func writesOwnNil(t reflect.Type) bool {
	for _, c := range []reflect.Type{t, reflect.PointerTo(t)} {
		if c.Implements(jsonMarshalerType) || c.Implements(textMarshalerType) || c.Implements(textAppenderType) {
			return true
		}
		if _, ok := c.MethodByName("MarshalJSONTo"); ok {
			return true
		}
	}
	return false
}
