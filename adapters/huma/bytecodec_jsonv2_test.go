//go:build go1.27 && goexperiment.jsonv2

package huma

import (
	"encoding/json/jsontext"
	"testing"

	"github.com/qrotux/wireleaf/jsonshape"
)

// ByteJSONToArr and ByteJSONToSlice write their JSON through MarshalJSONTo only.
type (
	ByteJSONToArr   [4]byte
	ByteJSONToSlice []byte
)

func (ByteJSONToArr) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteToken(jsontext.String("j"))
}

func (ByteJSONToSlice) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteToken(jsontext.String("j"))
}

// TestByteJSONToOnHumaPath pins the JSON marshaler branch jsonshape.V2()
// selects for a MarshalJSONTo-only byte type: the reflector accepts it
// unacknowledged, so it is the shape of the same type without the method.
func TestByteJSONToOnHumaPath(t *testing.T) {
	if !jsonshape.V2() {
		t.Fatal("a goexperiment.jsonv2 build links a legacy encoding/json")
	}
	checkByteCodec[ByteJSONToArr](t, byteArray4)
	checkByteCodec[ByteJSONToSlice](t, byteBase64)
}
