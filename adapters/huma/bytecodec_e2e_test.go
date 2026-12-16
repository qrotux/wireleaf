package huma

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/jsonshape"
	"github.com/qrotux/wireleaf/reflector"
)

// Byte types whose bytes encoding/json writes through their own method.
type (
	ByteTextRT      [4]byte
	ByteTextArr     [4]byte
	ByteTextSlice   []byte
	ByteJSONArr     [4]byte
	ByteJSONSlice   []byte
	ByteAppendArr   [4]byte
	ByteAppendSlice []byte
)

func (ByteTextRT) MarshalText() ([]byte, error)    { return []byte("abcd"), nil }
func (r *ByteTextRT) UnmarshalText(b []byte) error { copy(r[:], b); return nil }
func (ByteTextArr) MarshalText() ([]byte, error)   { return []byte("t"), nil }
func (ByteTextSlice) MarshalText() ([]byte, error) { return []byte("t"), nil }
func (ByteJSONArr) MarshalJSON() ([]byte, error)   { return []byte(`"j"`), nil }
func (ByteJSONSlice) MarshalJSON() ([]byte, error) { return []byte(`"j"`), nil }
func (ByteAppendArr) AppendText(b []byte) ([]byte, error) {
	return append(b, 'a'), nil
}
func (ByteAppendSlice) AppendText(b []byte) ([]byte, error) {
	return append(b, 'a'), nil
}

// byteCodecAPI is a test API whose reflector acknowledges the JSON codec
// byte types.
func byteCodecAPI(t *testing.T) humatest.TestAPI {
	t.Helper()
	acks := map[reflect.Type]bool{reflect.TypeFor[ByteJSONArr](): true, reflect.TypeFor[ByteJSONSlice](): true}
	_, api := humatest.New(t, NewConfig("t", "1", WithReflector(&reflector.Reflector{Marshalers: acks})))
	return api
}

// checkByteCodec pins the bridge's schema for a B body, a []B element and a
// map[string]B value.
func checkByteCodec[B any](t *testing.T, want string) {
	t.Helper()
	b := reflect.TypeFor[B]()
	if got := putBody[B](t, byteCodecAPI(t), "/b"); got != want {
		t.Errorf("%v body = %s, want %s", b, got, want)
	}
	if got := schemaJSON(t, elementOf(t, []byte(putBody[[]B](t, byteCodecAPI(t), "/l")))); got != want {
		t.Errorf("[]%v element = %s, want %s", b, got, want)
	}
	if got := schemaJSON(t, elementOf(t, []byte(putBody[map[string]B](t, byteCodecAPI(t), "/m")))); got != want {
		t.Errorf("map[string]%v value = %s, want %s", b, got, want)
	}
}

const (
	byteString = `{"type":"string"}`
	byteBase64 = `{"contentEncoding":"base64","type":"string"}`
	byteArray4 = `{"items":` + uint8Rule + `,"maxItems":4,"minItems":4,"type":"array"}`
)

// TestByteCodecOnHumaPath pins that a byte array or slice huma would write as
// a base64 string is described as encoding/json writes it when it has a
// marshal method: a text marshaler as a plain string, an AppendText one as a
// string only where the linked encoding/json calls AppendText, and an
// acknowledged JSON marshaler as the reflector's Go shape, never null, whatever
// huma.DefaultArrayNullable says. It sets that global, so it is not parallel.
func TestByteCodecOnHumaPath(t *testing.T) {
	prev := humav2.DefaultArrayNullable
	t.Cleanup(func() { humav2.DefaultArrayNullable = prev })
	for _, arrayNullable := range []bool{true, false} {
		humav2.DefaultArrayNullable = arrayNullable
		t.Run("DefaultArrayNullable="+map[bool]string{true: "true", false: "false"}[arrayNullable], checkByteCodecs)
	}
}

func checkByteCodecs(t *testing.T) {
	checkByteCodec[ByteTextRT](t, byteString)
	checkByteCodec[ByteTextArr](t, byteString)
	checkByteCodec[ByteTextSlice](t, byteString)
	checkByteCodec[ByteJSONArr](t, byteArray4)
	checkByteCodec[ByteJSONSlice](t, byteBase64)
	if jsonshape.V2() {
		checkByteCodec[ByteAppendArr](t, byteString)
		checkByteCodec[ByteAppendSlice](t, byteString)
	} else {
		checkByteCodec[ByteAppendArr](t, byteArray4)
		checkByteCodec[ByteAppendSlice](t, byteBase64)
	}
	checkByteCodec[[4]byte](t, byteArray4)
	if got := putBody[[]byte](t, byteCodecAPI(t), "/b"); got != `{"contentEncoding":"base64","type":["string","null"]}` {
		t.Errorf("[]byte body = %s, want the nullable base64 string", got)
	}
	if got := schemaJSON(t, elementOf(t, []byte(putBody[map[string][]byte](t, byteCodecAPI(t), "/m")))); got != `{"contentEncoding":"base64","type":["string","null"]}` {
		t.Errorf("map[string][]byte value = %s, want the nullable base64 string", got)
	}
}

// TestByteTextBodyReachesHandler pins the request side of a text byte array:
// the text the document admits reaches the handler through UnmarshalText.
func TestByteTextBodyReachesHandler(t *testing.T) {
	api := byteCodecAPI(t)
	var got ByteTextRT
	humav2.Register(api, humav2.Operation{OperationID: "post-rt", Method: http.MethodPost, Path: "/rt"},
		func(_ context.Context, in *struct{ Body ByteTextRT }) (*struct{}, error) {
			got = in.Body
			return nil, nil
		})
	if resp := api.Post("/rt", strings.NewReader(`"wxyz"`)); !isSuccess(resp.Code) || got != (ByteTextRT{'w', 'x', 'y', 'z'}) {
		t.Errorf(`POST /rt "wxyz" = %d, handler saw %v, want 2xx and wxyz: %s`, resp.Code, got, resp.Body.String())
	}
}

// TestUnacknowledgedByteJSONCodecPanics pins that the bridge refuses a JSON
// codec byte type the reflector refuses, with the reflector's own error.
func TestUnacknowledgedByteJSONCodecPanics(t *testing.T) {
	for _, c := range []struct {
		name string
		reg  func(humav2.API)
		typ  reflect.Type
	}{
		{"array", func(api humav2.API) { registerBody[ByteJSONArr](api, "post-a", "/a") }, reflect.TypeFor[ByteJSONArr]()},
		{"slice element", func(api humav2.API) { registerBody[[]ByteJSONSlice](api, "post-s", "/s") }, reflect.TypeFor[ByteJSONSlice]()},
	} {
		t.Run(c.name, func(t *testing.T) {
			hold := reflect.StructOf([]reflect.StructField{{Name: "V", Type: c.typ, Tag: `json:"v"`}})
			_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{hold}, map[reflect.Type]string{hold: "Hold"})
			if err == nil || !strings.Contains(err.Error(), "unacknowledged marshalers") {
				t.Fatalf("reflector error for a %v field = %v, want an unacknowledged marshaler", c.typ, err)
			}
			_, api := humatest.New(t, NewConfig("t", "1"))
			assertPanicsWith(t, err.Error(), func() { c.reg(api) })
		})
	}
}
