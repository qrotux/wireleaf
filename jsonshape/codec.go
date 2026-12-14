package jsonshape

import (
	"encoding"
	"encoding/json"
	"reflect"
	"sync"
)

// Method says where a codec method is declared.
type Method uint8

const (
	NoMethod      Method = iota // neither T nor *T has the method
	ValueMethod                 // T's method set has it, so *T's has it too
	PointerMethod               // only *T's method set has it
)

// Codec reports where a type's codec methods are declared. Every field is a
// method-set fact, whatever the linked encoding/json does with the method.
type Codec struct {
	MarshalJSON       Method // json.Marshaler
	UnmarshalJSON     Method // json.Unmarshaler
	MarshalText       Method // encoding.TextMarshaler
	UnmarshalText     Method // encoding.TextUnmarshaler
	AppendText        Method // encoding.TextAppender
	MarshalJSONTo     Method // MarshalJSONTo(*jsontext.Encoder) error
	UnmarshalJSONFrom Method // UnmarshalJSONFrom(*jsontext.Decoder) error
}

var (
	marshalerType       = reflect.TypeFor[json.Marshaler]()
	unmarshalerType     = reflect.TypeFor[json.Unmarshaler]()
	textMarshalerType   = reflect.TypeFor[encoding.TextMarshaler]()
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
	textAppenderType    = reflect.TypeFor[encoding.TextAppender]()
	errorType           = reflect.TypeFor[error]()
)

// jsontextPkg is matched by path because encoding/json/jsontext builds only
// under goexperiment.jsonv2, so it cannot be imported here.
const jsontextPkg = "encoding/json/jsontext"

// CodecOf returns the codec methods of t. It does not dereference t: a pointer
// type reports its own method set.
func CodecOf(t reflect.Type) Codec {
	pt := reflect.PointerTo(t)
	return Codec{
		MarshalJSON:       where(t, pt, func(x reflect.Type) bool { return x.Implements(marshalerType) }),
		UnmarshalJSON:     where(t, pt, func(x reflect.Type) bool { return x.Implements(unmarshalerType) }),
		MarshalText:       where(t, pt, func(x reflect.Type) bool { return x.Implements(textMarshalerType) }),
		UnmarshalText:     where(t, pt, func(x reflect.Type) bool { return x.Implements(textUnmarshalerType) }),
		AppendText:        where(t, pt, func(x reflect.Type) bool { return x.Implements(textAppenderType) }),
		MarshalJSONTo:     where(t, pt, func(x reflect.Type) bool { return hasJSONTextMethod(x, "MarshalJSONTo") }),
		UnmarshalJSONFrom: where(t, pt, func(x reflect.Type) bool { return hasJSONTextMethod(x, "UnmarshalJSONFrom") }),
	}
}

func where(t, pt reflect.Type, has func(reflect.Type) bool) Method {
	switch {
	case has(t):
		return ValueMethod
	case has(pt):
		return PointerMethod
	}
	return NoMethod
}

// hasJSONTextMethod matches name(*jsontext.X) error by the parameter's package
// path. An interface type's method has no receiver parameter, a concrete
// type's does.
func hasJSONTextMethod(t reflect.Type, name string) bool {
	m, ok := t.MethodByName(name)
	if !ok {
		return false
	}
	ft, param := m.Type, 1
	if t.Kind() == reflect.Interface {
		param = 0
	}
	if ft.NumIn() != param+1 || ft.NumOut() != 1 || ft.Out(0) != errorType {
		return false
	}
	in := ft.In(param)
	return in.Kind() == reflect.Pointer && in.Elem().PkgPath() == jsontextPkg
}

// v2Probe has only AppendText, which encoding/json calls only when it is
// backed by encoding/json/v2.
type v2Probe struct{}

func (v2Probe) AppendText(b []byte) ([]byte, error) { return append(b, 'x'), nil }

var v2 = sync.OnceValue(func() bool {
	out, err := json.Marshal(v2Probe{})
	return err == nil && len(out) > 0 && out[0] == '"'
})

// V2 reports whether the linked encoding/json is backed by encoding/json/v2,
// and so also calls AppendText, MarshalJSONTo and UnmarshalJSONFrom.
func V2() bool { return v2() }
