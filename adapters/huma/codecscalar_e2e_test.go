package huma

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/jsonshape"
	"github.com/qrotux/wireleaf/reflector"
)

// Scalar types with codec methods of their own: CodecPE writes text through
// a pointer receiver, CodecVE through a value receiver, CodecStatus writes a
// JSON string for an int, CodecLevel for an int8, and CodecPB is a byte slice whose only method is a
// pointer-receiver MarshalText.
type (
	CodecPE     uint8
	CodecVE     uint8
	CodecStatus int
	CodecLevel  int8
	CodecPB     []byte
)

func (e *CodecPE) MarshalText() ([]byte, error)    { return []byte(strings.Repeat("e", int(*e))), nil }
func (e *CodecPE) UnmarshalText(b []byte) error    { *e = CodecPE(len(b)); return nil }
func (e CodecVE) MarshalText() ([]byte, error)     { return []byte(strings.Repeat("e", int(e))), nil }
func (e *CodecVE) UnmarshalText(b []byte) error    { *e = CodecVE(len(b)); return nil }
func (s CodecStatus) MarshalJSON() ([]byte, error) { return []byte(fmt.Sprintf(`"s%d"`, int(s))), nil }
func (l CodecLevel) MarshalJSON() ([]byte, error)  { return []byte(fmt.Sprintf(`"l%d"`, int(l))), nil }
func (b *CodecPB) MarshalText() ([]byte, error)    { return []byte("pb"), nil }

// int64Rule is the reflector's rule for int on a 64-bit platform, which
// huma's answer already is; an int8 shows the rule apart from huma's int32.
const int64Rule = `{"format":"int64","type":"integer"}`

func codecScalarAPI(t *testing.T, acks ...reflect.Type) humatest.TestAPI {
	t.Helper()
	m := map[reflect.Type]bool{}
	for _, a := range acks {
		m[a] = true
	}
	_, api := humatest.New(t, NewConfig("t", "1", WithReflector(&reflector.Reflector{Marshalers: m})))
	return api
}

// checkBodySchema pins the request body schema the bridge serves for B, on a
// fresh API because huma serves the document it rendered first.
func checkBodySchema[B any](t *testing.T, api func() humatest.TestAPI, path, want string) {
	t.Helper()
	if got := putBody[B](t, api(), path); got != want {
		t.Errorf("%v body = %s, want %s", reflect.TypeFor[B](), got, want)
	}
}

// checkElemSchema pins the items or additionalProperties of B's body schema.
func checkElemSchema[B any](t *testing.T, api func() humatest.TestAPI, path, want string) {
	t.Helper()
	if got := schemaJSON(t, elementOf(t, []byte(putBody[B](t, api(), path)))); got != want {
		t.Errorf("%v element = %s, want %s", reflect.TypeFor[B](), got, want)
	}
}

// postBody registers POST path with body type B and returns what the handler saw.
func postBody[B any](t *testing.T, mk func() humatest.TestAPI, path, body string) B {
	t.Helper()
	api := mk()
	var got B
	humav2.Register(api, humav2.Operation{OperationID: "post" + strings.ReplaceAll(path, "/", "-"), Method: http.MethodPost, Path: path},
		func(_ context.Context, in *struct{ Body B }) (*struct{}, error) {
			got = in.Body
			return nil, nil
		})
	if resp := api.Post(path, strings.NewReader(body)); !isSuccess(resp.Code) {
		t.Errorf("POST %s %s = %d: %s", path, body, resp.Code, resp.Body.String())
	}
	return got
}

// TestPointerTextScalarByPosition pins that a pointer-receiver MarshalText
// counts only where encoding/json can take the value's address: a slice
// element, and an array element inside one, is written as text, while a
// top-level body, a map value and a top-level array's element are written as
// their kind.
func TestPointerTextScalarByPosition(t *testing.T) {
	api := func() humatest.TestAPI { return codecScalarAPI(t) }
	checkElemSchema[[]CodecPE](t, api, "/s", byteString)
	checkBodySchema[[]CodecPE](t, api, "/s2", `{"items":{"type":"string"},"type":["array","null"]}`)
	checkBodySchema[CodecPE](t, api, "/b", uint8Rule)
	checkBodySchema[*CodecPE](t, api, "/p", `{"type":["string","null"]}`)
	checkElemSchema[map[string]CodecPE](t, api, "/m", uint8Rule)
	checkBodySchema[[2]CodecPE](t, api, "/a", `{"items":`+uint8Rule+`,"maxItems":2,"minItems":2,"type":"array"}`)
	checkElemSchema[[][2]CodecPE](t, api, "/sa", `{"items":{"type":"string"},"maxItems":2,"minItems":2,"type":"array"}`)

	if got := postBody[[]CodecPE](t, api, "/post-s", `["e","ee"]`); !reflect.DeepEqual(got, []CodecPE{1, 2}) {
		t.Errorf(`[]CodecPE from ["e","ee"] = %v, want [1 2]`, got)
	}
	if got := postBody[[][2]CodecPE](t, api, "/post-sa", `[["e","ee"]]`); !reflect.DeepEqual(got, [][2]CodecPE{{1, 2}}) {
		t.Errorf(`[][2]CodecPE from [["e","ee"]] = %v, want [[1 2]]`, got)
	}
}

// TestValueTextScalarEverywhere pins that a value-receiver MarshalText writes
// text at every position.
func TestValueTextScalarEverywhere(t *testing.T) {
	api := func() humatest.TestAPI { return codecScalarAPI(t) }
	checkBodySchema[CodecVE](t, api, "/b", byteString)
	checkElemSchema[[]CodecVE](t, api, "/s", byteString)
	checkElemSchema[map[string]CodecVE](t, api, "/m", byteString)
	checkElemSchema[[2]CodecVE](t, api, "/a", byteString)
	if got := postBody[map[string]CodecVE](t, api, "/post-m", `{"k":"eee"}`); got["k"] != 3 {
		t.Errorf(`map[string]CodecVE from {"k":"eee"} = %v, want k: 3`, got)
	}
}

// TestJSONScalarIsReflected pins that an int with its own MarshalJSON is
// checked by the reflector as a field is: refused with the reflector's error
// unless acknowledged, and then described by its Go shape with the integer
// rule.
func TestJSONScalarIsReflected(t *testing.T) {
	hold := reflect.StructOf([]reflect.StructField{{Name: "V", Type: reflect.TypeFor[CodecStatus](), Tag: `json:"v"`}})
	_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{hold}, map[reflect.Type]string{hold: "Hold"})
	if err == nil || !strings.Contains(err.Error(), "unacknowledged marshalers") {
		t.Fatalf("reflector error for a CodecStatus field = %v, want an unacknowledged marshaler", err)
	}
	assertPanicsWith(t, err.Error(), func() { registerBody[[]CodecStatus](codecScalarAPI(t), "post-s", "/s") })
	assertPanicsWith(t, err.Error(), func() { registerBody[CodecStatus](codecScalarAPI(t), "post-b", "/b") })

	api := func() humatest.TestAPI {
		return codecScalarAPI(t, reflect.TypeFor[CodecStatus](), reflect.TypeFor[CodecLevel]())
	}
	checkElemSchema[[]CodecStatus](t, api, "/s", int64Rule)
	checkElemSchema[[]CodecLevel](t, api, "/l", int8Rule)
	checkBodySchema[CodecStatus](t, api, "/b", int64Rule)
	checkElemSchema[map[string]CodecStatus](t, api, "/m", int64Rule)
	if got := postBody[[]CodecStatus](t, api, "/post-s", `[3]`); !reflect.DeepEqual(got, []CodecStatus{3}) {
		t.Errorf(`[]CodecStatus from [3] = %v, want [3]`, got)
	}
}

// TestCodecScalarParams pins that a parameter keeps its kind with the integer
// rule whatever its codec methods: huma parses it by kind and encoding/json
// never reads it, so an unacknowledged MarshalJSON does not stop the wiring.
// It also pins the empty hint huma builds a parameter schema with, which is
// how the bridge tells a parameter from a body.
func TestCodecScalarParams(t *testing.T) {
	api := codecScalarAPI(t)
	var status CodecStatus
	var pe CodecPE
	var ve CodecVE
	humav2.Register(api, humav2.Operation{OperationID: "get-q", Method: http.MethodGet, Path: "/q"},
		func(_ context.Context, in *struct {
			Status CodecStatus   `query:"status"`
			P      CodecPE       `query:"p"`
			V      CodecVE       `query:"v"`
			Level  CodecLevel    `query:"level"`
			List   []CodecStatus `query:"list"`
		}) (*struct{}, error) {
			status, pe, ve = in.Status, in.P, in.V
			return nil, nil
		})
	op := docOp(t, api, "/q", "get")
	for name, want := range map[string]string{
		"status": int64Rule, "level": int8Rule, "p": uint8Rule, "v": uint8Rule,
		"list": `{"items":` + int64Rule + `,"type":"array"}`,
	} {
		if got := schemaJSON(t, paramSchema(t, op, "query", name)); got != want {
			t.Errorf("query %s = %s, want %s", name, got, want)
		}
	}
	if resp := api.Get("/q?status=3&p=7&v=2"); !isSuccess(resp.Code) || status != 3 || pe != 7 || ve != 2 {
		t.Errorf("GET /q?status=3&p=7&v=2 = %d, handler saw %d %d %d: %s", resp.Code, status, pe, ve, resp.Body.String())
	}
}

// TestPointerTextByteSliceByPosition pins that a byte slice whose only method
// is a pointer-receiver MarshalText is huma's base64 string with null where
// that method is not called, and the method's string in a slice.
func TestPointerTextByteSliceByPosition(t *testing.T) {
	api := func() humatest.TestAPI { return codecScalarAPI(t) }
	nullBase64 := `{"contentEncoding":"base64","type":["string","null"]}`
	checkBodySchema[CodecPB](t, api, "/b", nullBase64)
	checkElemSchema[map[string]CodecPB](t, api, "/m", nullBase64)
	checkElemSchema[[]CodecPB](t, api, "/s", byteString)
	if got := postBody[CodecPB](t, api, "/post-b", `"AQI="`); !reflect.DeepEqual(got, CodecPB{1, 2}) {
		t.Errorf(`CodecPB from "AQI=" = %v, want [1 2]`, got)
	}
}

// CodecPJ writes its JSON, and CodecPA its text, through a pointer receiver.
type (
	CodecPJ int8
	CodecPA uint16
)

func (j *CodecPJ) MarshalJSON() ([]byte, error)        { return []byte(`"pj"`), nil }
func (a *CodecPA) AppendText(b []byte) ([]byte, error) { return append(b, 'a'), nil }

// TestPointerWriterScalarByPosition pins the position rule for a
// pointer-receiver MarshalJSON and AppendText: the reflector's check runs, and
// the text is a string, only where encoding/json can take the value's
// address; elsewhere the value is its kind. AppendText counts only where the
// linked encoding/json calls it.
func TestPointerWriterScalarByPosition(t *testing.T) {
	hold := reflect.StructOf([]reflect.StructField{{Name: "V", Type: reflect.TypeFor[CodecPJ](), Tag: `json:"v"`}})
	_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{hold}, map[reflect.Type]string{hold: "Hold"})
	if err == nil || !strings.Contains(err.Error(), "unacknowledged marshalers") {
		t.Fatalf("reflector error for a CodecPJ field = %v, want an unacknowledged marshaler", err)
	}
	assertPanicsWith(t, err.Error(), func() { registerBody[[]CodecPJ](codecScalarAPI(t), "post-s", "/s") })
	assertPanicsWith(t, err.Error(), func() { registerBody[*CodecPJ](codecScalarAPI(t), "post-p", "/p") })

	api := func() humatest.TestAPI { return codecScalarAPI(t) }
	checkBodySchema[CodecPJ](t, api, "/b", int8Rule)
	checkElemSchema[map[string]CodecPJ](t, api, "/m", int8Rule)

	uint16Rule := `{"format":"uint16","maximum":65535,"minimum":0,"type":"integer"}`
	items := uint16Rule
	if jsonshape.V2() {
		items = byteString
	}
	checkElemSchema[[]CodecPA](t, api, "/as", items)
	checkBodySchema[CodecPA](t, api, "/ab", uint16Rule)
	checkElemSchema[map[string]CodecPA](t, api, "/am", uint16Rule)
}

// TestPointerCodecMapValueBothDirections pins that a map value or an element
// of an array held by value with pointer-receiver MarshalText and
// UnmarshalText registers unacknowledged, where the reflector refuses it: the
// bridge serves the response the kind encoding/json writes there and the
// request the string it reads, and each validates its own direction.
func TestPointerCodecMapValueBothDirections(t *testing.T) {
	hold := reflect.TypeFor[struct {
		V map[string]CodecPE `json:"v"`
	}]()
	_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{hold}, map[reflect.Type]string{hold: "Hold"})
	if err == nil || !strings.Contains(err.Error(), "pointer-receiver codec in a map value") {
		t.Fatalf("reflector error for a map[string]CodecPE field = %v, want the map value label", err)
	}
	a, h := ptrCodecAPI(t, false)
	var m map[string]CodecPE
	var arr [2]CodecPE
	registerGet(a, "/m", map[string]CodecPE{"k": 3})
	registerGet(a, "/a", [2]CodecPE{3, 1})
	Register(a, humav2.Operation{OperationID: "post-m", Method: http.MethodPost, Path: "/m"},
		func(_ context.Context, in *struct{ Body map[string]CodecPE }) (*struct{}, error) {
			m = in.Body
			return nil, nil
		})
	Register(a, humav2.Operation{OperationID: "post-a", Method: http.MethodPost, Path: "/a"},
		func(_ context.Context, in *struct{ Body [2]CodecPE }) (*struct{}, error) {
			arr = in.Body
			return nil, nil
		})
	for _, c := range []struct{ path, schema, wire string }{
		{"/m", `{"additionalProperties":` + uint8Rule + `,"type":["object","null"]}`, `{"k":3}`},
		{"/a", `{"items":` + uint8Rule + `,"maxItems":2,"minItems":2,"type":"array"}`, `[3,1]`},
	} {
		if schema, wire := servedWire(t, h, c.path); schema != c.schema || wire != c.wire {
			t.Errorf("GET %s = %s writing %s, want %s writing %s", c.path, schema, wire, c.schema, c.wire)
		}
	}
	for _, c := range []struct{ path, body, schema string }{
		{"/m", `{"k":"eee"}`, `{"additionalProperties":{"type":"string"},"type":["object","null"]}`},
		{"/a", `["eee","e"]`, `{"items":{"type":"string"},"maxItems":2,"minItems":2,"type":"array"}`},
	} {
		if s := servedRequest(t, h, c.path, c.body); s != c.schema {
			t.Errorf("POST %s request schema = %s, want %s", c.path, s, c.schema)
		}
		if r := h.Post(c.path, strings.NewReader(c.body)); !isSuccess(r.Code) {
			t.Errorf("POST %s %s = %d: %s", c.path, c.body, r.Code, r.Body.String())
		}
	}
	if m["k"] != 3 || arr != [2]CodecPE{3, 1} {
		t.Errorf("handlers saw %v and %v, want k: 3 and [3 1]", m, arr)
	}
}
