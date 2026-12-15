package reflector

import (
	"encoding"
	"encoding/json"
	"math/big"
	"reflect"
	"time"
)

var (
	jsonMarshalerType   = reflect.TypeFor[json.Marshaler]()
	textMarshalerType   = reflect.TypeFor[encoding.TextMarshaler]()
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
	timeType            = reflect.TypeFor[time.Time]()
	bigIntType          = reflect.TypeFor[big.Int]()
	// Matched by identity, not by name: on the current toolchain
	// json.RawMessage prints as jsontext.Value.
	rawMessageType = reflect.TypeFor[json.RawMessage]()
)

// implements reports whether t or *t implements iface: encoding/json finds a
// pointer method on an addressable value too.
func implements(t, iface reflect.Type) bool {
	return t.Implements(iface) || reflect.PointerTo(t).Implements(iface)
}
