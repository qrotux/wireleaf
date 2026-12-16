package huma

import (
	"context"
	"net/http"
	"reflect"
	"strconv"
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

// byteJSONToAcks lists the JSON codec byte types that build only on the v2
// build.
var byteJSONToAcks []reflect.Type

// byteCodecAPI is a test API whose reflector acknowledges the JSON codec
// byte types.
func byteCodecAPI(t *testing.T) humatest.TestAPI {
	t.Helper()
	acks := map[reflect.Type]bool{
		reflect.TypeFor[ByteJSONArr](): true, reflect.TypeFor[ByteJSONSlice](): true, reflect.TypeFor[OuterJSON](): true,
		reflect.TypeFor[ElemJSON](): true,
	}
	for _, typ := range byteJSONToAcks {
		acks[typ] = true
	}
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
		checkByteCodec[ByteAppendSlice](t, `{"contentEncoding":"base64","type":["string","null"]}`)
	}
	checkByteCodec[[4]byte](t, byteArray4)
	ptrAppend := `{"type":["string","null"]}`
	if !jsonshape.V2() {
		ptrAppend = `{"items":` + uint8Rule + `,"maxItems":4,"minItems":4,"type":["array","null"]}`
	}
	if got := putBody[*ByteAppendArr](t, byteCodecAPI(t), "/p"); got != ptrAppend {
		t.Errorf("*ByteAppendArr body = %s, want %s", got, ptrAppend)
	}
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
		{"byte-kind element", func(api humav2.API) { registerBody[[]ElemJSON](api, "post-e", "/e") }, reflect.TypeFor[ElemJSON]()},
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

// Byte-kind element types with codec methods of their own.
type (
	ElemTextV  uint8
	ElemTextP  uint8
	ElemJSON   uint8
	ElemAppend uint8
)

func (e ElemTextV) MarshalText() ([]byte, error)  { return []byte{'a' + byte(e)}, nil }
func (e *ElemTextV) UnmarshalText(b []byte) error { *e = ElemTextV(b[0] - 'a'); return nil }
func (e *ElemTextP) MarshalText() ([]byte, error) { return []byte{'a' + byte(*e)}, nil }
func (e *ElemTextP) UnmarshalText(b []byte) error { *e = ElemTextP(b[0] - 'a'); return nil }
func (e ElemJSON) MarshalJSON() ([]byte, error)   { return []byte(strconv.Itoa(int(e) + 1)), nil }
func (e *ElemJSON) UnmarshalJSON(b []byte) error {
	n, err := strconv.Atoi(string(b))
	*e = ElemJSON(n - 1)
	return err
}
func (e ElemAppend) AppendText(b []byte) ([]byte, error) { return append(b, 'a'+byte(e)), nil }

// checkElemCodecSlice pins the bridge's schema for an S body, an S map value
// and a [2]E body, where S is a slice of the byte-kind E; arrItems is the
// [2]E body's items, an element that is not addressable there.
func checkElemCodecSlice[S ~[]E, E any](t *testing.T, items, arrItems string) {
	t.Helper()
	want := `{"items":` + items + `,"type":["array","null"]}`
	if got := putBody[S](t, byteCodecAPI(t), "/b"); got != want {
		t.Errorf("%v body = %s, want %s", reflect.TypeFor[S](), got, want)
	}
	if got := schemaJSON(t, elementOf(t, []byte(putBody[map[string]S](t, byteCodecAPI(t), "/m")))); got != want {
		t.Errorf("map[string]%v value = %s, want %s", reflect.TypeFor[S](), got, want)
	}
	arr := `{"items":` + arrItems + `,"maxItems":2,"minItems":2,"type":"array"}`
	if got := putBody[[2]E](t, byteCodecAPI(t), "/a"); got != arr {
		t.Errorf("[2]%v body = %s, want %s", reflect.TypeFor[E](), got, arr)
	}
}

// OuterJSON and OuterAppend are slices whose elements write themselves and
// which have a method of their own for the whole value.
type (
	OuterJSON   []ElemTextV
	OuterAppend []ElemTextV
)

func (OuterJSON) MarshalJSON() ([]byte, error)          { return []byte(`["x"]`), nil }
func (OuterAppend) AppendText(b []byte) ([]byte, error) { return append(b, 'o'), nil }

// TestElemCodecSliceIsArray pins that a slice of byte-kind values whose
// element writes itself, through a value or pointer method, is the array
// encoding/json writes, not huma's base64 string; AppendText counts only
// where the linked encoding/json calls it. A fixed array of them is an array
// on every build. A nil one is null unless an outer method the linked
// encoding/json calls writes it, whatever huma.DefaultArrayNullable says. It
// sets that global, so it is not parallel.
func TestElemCodecSliceIsArray(t *testing.T) {
	prev := humav2.DefaultArrayNullable
	t.Cleanup(func() { humav2.DefaultArrayNullable = prev })
	for _, arrayNullable := range []bool{true, false} {
		humav2.DefaultArrayNullable = arrayNullable
		t.Run("DefaultArrayNullable="+map[bool]string{true: "true", false: "false"}[arrayNullable], checkElemCodecSlices)
	}
}

// checkOuterCodec pins the bridge's schema for an S body and an S map value.
func checkOuterCodec[S any](t *testing.T, want string) {
	t.Helper()
	if got := putBody[S](t, byteCodecAPI(t), "/b"); got != want {
		t.Errorf("%v body = %s, want %s", reflect.TypeFor[S](), got, want)
	}
	if got := schemaJSON(t, elementOf(t, []byte(putBody[map[string]S](t, byteCodecAPI(t), "/m")))); got != want {
		t.Errorf("map[string]%v value = %s, want %s", reflect.TypeFor[S](), got, want)
	}
}

func checkElemCodecSlices(t *testing.T) {
	checkOuterCodec[OuterJSON](t, `{"items":{"type":"string"},"type":"array"}`)
	if jsonshape.V2() {
		checkOuterCodec[OuterAppend](t, byteString)
	} else {
		checkOuterCodec[OuterAppend](t, `{"items":{"type":"string"},"type":["array","null"]}`)
	}
	checkElemCodecSlice[[]ElemTextV](t, byteString, byteString)
	checkElemCodecSlice[[]ElemTextP](t, byteString, uint8Rule)
	checkElemCodecSlice[[]ElemJSON](t, uint8Rule, uint8Rule)
	if jsonshape.V2() {
		checkElemCodecSlice[[]ElemAppend](t, byteString, byteString)
	} else if got := putBody[[]ElemAppend](t, byteCodecAPI(t), "/b"); got != `{"contentEncoding":"base64","type":["string","null"]}` {
		t.Errorf("[]ElemAppend body = %s, want the nullable base64 string", got)
	}
}

// TestElemCodecSliceReachesHandler pins the request side: the array the
// document admits decodes through the element's own methods.
func TestElemCodecSliceReachesHandler(t *testing.T) {
	api := byteCodecAPI(t)
	var text []ElemTextP
	humav2.Register(api, humav2.Operation{OperationID: "post-t", Method: http.MethodPost, Path: "/t"},
		func(_ context.Context, in *struct{ Body []ElemTextP }) (*struct{}, error) {
			text = in.Body
			return nil, nil
		})
	var js map[string][]ElemJSON
	humav2.Register(api, humav2.Operation{OperationID: "post-j", Method: http.MethodPost, Path: "/j"},
		func(_ context.Context, in *struct{ Body map[string][]ElemJSON }) (*struct{}, error) {
			js = in.Body
			return nil, nil
		})
	if resp := api.Post("/t", strings.NewReader(`["b","c"]`)); !isSuccess(resp.Code) || !reflect.DeepEqual(text, []ElemTextP{1, 2}) {
		t.Errorf(`POST /t ["b","c"] = %d, handler saw %v, want 2xx and [1 2]: %s`, resp.Code, text, resp.Body.String())
	}
	if resp := api.Post("/j", strings.NewReader(`{"k":[2,3]}`)); !isSuccess(resp.Code) || !reflect.DeepEqual(js["k"], []ElemJSON{1, 2}) {
		t.Errorf(`POST /j {"k":[2,3]} = %d, handler saw %v, want 2xx and [1 2]: %s`, resp.Code, js, resp.Body.String())
	}
}
