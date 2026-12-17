//go:build go1.27 && goexperiment.jsonv2

package huma

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"reflect"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"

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

// ByteJSONToTextArr and ByteJSONToTextSlice also have MarshalText, which
// encoding/json v2 does not call beside MarshalJSONTo; their MarshalJSONTo
// writes the bytes of the Go shape.
type (
	ByteJSONToTextArr   [4]byte
	ByteJSONToTextSlice []byte
)

func (ByteJSONToTextArr) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteValue(jsontext.Value(`[1,2,3,4]`))
}
func (ByteJSONToTextArr) MarshalText() ([]byte, error) { return []byte("t"), nil }

func (ByteJSONToTextSlice) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteValue(jsontext.Value(`"AQIDBA=="`))
}
func (ByteJSONToTextSlice) MarshalText() ([]byte, error) { return []byte("t"), nil }

// Types read through UnmarshalJSONFrom alone.
type (
	BytesUF []byte
	ListUF  []int
	MapUF   map[string]int
)

func (s *BytesUF) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	type plain BytesUF
	return jsonv2.UnmarshalDecode(dec, (*plain)(s), json.DefaultOptionsV1())
}

func (l *ListUF) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	type plain ListUF
	return jsonv2.UnmarshalDecode(dec, (*plain)(l), json.DefaultOptionsV1())
}

func (m *MapUF) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	type plain MapUF
	return jsonv2.UnmarshalDecode(dec, (*plain)(m), json.DefaultOptionsV1())
}

func init() {
	decodedRowsV2 = append(decodedRowsV2, rowAsDecoded[BytesUF](bytesIn, `[1,2]`), rowAsDecoded[ListUF](listIn, ""), rowAsDecoded[MapUF](mapIn, ""))
	byteJSONToAcks = append(byteJSONToAcks, reflect.TypeFor[ByteJSONToArr](), reflect.TypeFor[ByteJSONToSlice](),
		reflect.TypeFor[ByteJSONToTextArr](), reflect.TypeFor[ByteJSONToTextSlice]())
	byteJSONToUnacked = append(byteJSONToUnacked,
		unackedByteCase{"array MarshalJSONTo", func(api humav2.API) { registerBody[ByteJSONToArr](api, "post-ta", "/ta") }, reflect.TypeFor[ByteJSONToArr]()},
		unackedByteCase{"slice element MarshalJSONTo", func(api humav2.API) { registerBody[[]ByteJSONToSlice](api, "post-ts", "/ts") }, reflect.TypeFor[ByteJSONToSlice]()})
}

// TestByteJSONToOnHumaPath pins that an acknowledged byte type writing
// through MarshalJSONTo, with or without MarshalText beside it, is described
// by the shape of the same type without the method, and that the served
// schema admits the bytes encoding/json writes for the types whose method
// writes that shape.
func TestByteJSONToOnHumaPath(t *testing.T) {
	if !jsonshape.V2() {
		t.Fatal("a goexperiment.jsonv2 build links a legacy encoding/json")
	}
	checkByteCodec[ByteJSONToArr](t, byteArray4)
	checkByteCodec[ByteJSONToSlice](t, byteBase64)
	checkByteCodec[ByteJSONToTextArr](t, byteArray4)
	checkByteCodec[ByteJSONToTextSlice](t, byteBase64)
	if schema, wire := getWire(t, byteCodecAPI(t), "/ta", ByteJSONToTextArr{}); schema != byteArray4 || wire != `[1,2,3,4]` {
		t.Errorf("ByteJSONToTextArr body = %s writing %s, want %s writing [1,2,3,4]", schema, wire, byteArray4)
	}
	if schema, wire := getWire(t, byteCodecAPI(t), "/ts", ByteJSONToTextSlice{}); schema != byteBase64 || wire != `"AQIDBA=="` {
		t.Errorf("ByteJSONToTextSlice body = %s writing %s, want %s writing the base64 string", schema, wire, byteBase64)
	}
}
