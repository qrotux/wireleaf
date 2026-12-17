package huma

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/apidoc/crosscheck"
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

// byteJSONToUnacked lists the unacknowledged JSON codec byte types that build
// only on the v2 build.
var byteJSONToUnacked []unackedByteCase

type unackedByteCase struct {
	name string
	reg  func(humav2.API)
	typ  reflect.Type
}

// byteCodecAcks acknowledges the JSON codec byte types.
func byteCodecAcks() map[reflect.Type]bool {
	acks := map[reflect.Type]bool{
		reflect.TypeFor[ByteJSONArr](): true, reflect.TypeFor[ByteJSONSlice](): true, reflect.TypeFor[OuterJSON](): true,
		reflect.TypeFor[ElemJSON](): true, reflect.TypeFor[ElemJSONP](): true,
	}
	for _, typ := range byteJSONToAcks {
		acks[typ] = true
	}
	return acks
}

// byteCodecAPI is a test API whose reflector acknowledges the JSON codec
// byte types.
func byteCodecAPI(t *testing.T) humatest.TestAPI {
	t.Helper()
	_, api := humatest.New(t, NewConfig("t", "1", WithReflector(&reflector.Reflector{Marshalers: byteCodecAcks()})))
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
	for _, c := range append([]unackedByteCase{
		{"array", func(api humav2.API) { registerBody[ByteJSONArr](api, "post-a", "/a") }, reflect.TypeFor[ByteJSONArr]()},
		{"slice element", func(api humav2.API) { registerBody[[]ByteJSONSlice](api, "post-s", "/s") }, reflect.TypeFor[ByteJSONSlice]()},
		{"byte-kind element", func(api humav2.API) { registerBody[[]ElemJSON](api, "post-e", "/e") }, reflect.TypeFor[ElemJSON]()},
	}, byteJSONToUnacked...) {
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

// getWire registers GET path returning v as its response body through
// humav2.Register and returns servedWire's answer.
func getWire[B any](t *testing.T, api humatest.TestAPI, path string, v B) (schema, wire string) {
	t.Helper()
	humav2.Register(api, humav2.Operation{OperationID: "get" + strings.ReplaceAll(path, "/", "-"), Method: http.MethodGet, Path: path},
		func(context.Context, *struct{}) (*struct{ Body B }, error) { return &struct{ Body B }{Body: v}, nil })
	return servedWire(t, api, path)
}

// servedWire checks the bytes GET path answers against the response schema
// the document serves, and returns that schema and those bytes.
func servedWire(t *testing.T, api humatest.TestAPI, path string) (schema, wire string) {
	t.Helper()
	schema, val, body := servedResponse(t, api, path)
	if err := val.Validate(body); err != nil {
		t.Errorf("GET %s writes %s, which its schema %s refuses: %v", path, body, schema, err)
	}
	return schema, string(body)
}

// servedResponse returns the response schema the document serves for GET
// path, a validator for it with the served components, and the bytes GET path
// answers.
func servedResponse(t *testing.T, api humatest.TestAPI, path string) (schema string, val *crosscheck.Validator, body []byte) {
	t.Helper()
	doc := servedDoc(t, api)
	var node any = doc
	for _, k := range []string{"paths", path, "get", "responses", "200", "content", "application/json", "schema"} {
		m, ok := node.(map[string]any)
		if !ok {
			t.Fatalf("served document has no %q on the way to the %s response schema", k, path)
		}
		node = m[k]
	}
	schema = schemaJSON(t, node)
	comps := map[string]apidoc.Schema{}
	all, _ := doc["components"].(map[string]any)["schemas"].(map[string]any)
	for n, s := range all {
		comps[n] = opaque(t, schemaJSON(t, s))
	}
	const root = "ServedResponse"
	comps[root] = opaque(t, schema)
	val, err := crosscheck.Compile(comps, root)
	if err != nil {
		t.Fatal(err)
	}
	resp := api.Get(path)
	if !isSuccess(resp.Code) {
		t.Fatalf("GET %s = %d: %s", path, resp.Code, resp.Body.String())
	}
	return schema, val, resp.Body.Bytes()
}

func opaque(t *testing.T, raw string) apidoc.Schema {
	t.Helper()
	s, err := apidoc.OpaqueFragment(json.RawMessage(raw))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// reflectorElem is the reflector's items or additionalProperties for a field
// of type C, with sorted keys as schemaJSON writes them. ElemTextP is
// acknowledged too: in a map value it is written from its kind and read by its
// UnmarshalText, which the reflector reports.
func reflectorElem[C any](t *testing.T) string {
	t.Helper()
	ft := reflect.TypeFor[bodyNullField[C]]()
	acks := byteCodecAcks()
	acks[reflect.TypeFor[ElemTextP]()] = true
	out, err := (&reflector.Reflector{Marshalers: acks}).ReflectComponents([]reflect.Type{ft}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range out[reflector.ComponentName(ft)].Props {
		if p.Name == "v" {
			b, err := p.Schema.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			return schemaJSON(t, elementOf(t, b))
		}
	}
	t.Fatalf("%v: no property v", ft)
	return ""
}

// ElemJSONP is a byte-kind element whose JSON comes from a pointer receiver.
type ElemJSONP uint8

func (e *ElemJSONP) MarshalJSON() ([]byte, error) { return []byte(strconv.Itoa(int(*e) + 1)), nil }

// checkElemItems pins the bridge's element for an S body against the
// reflector's for an S field at the same reach, and the bytes encoding/json
// writes for v against the served schema.
func checkElemItems[S any](t *testing.T, v S, wire string) {
	t.Helper()
	schema, got := getWire(t, byteCodecAPI(t), "/e", v)
	if got != wire {
		t.Errorf("%v body writes %s, want %s", reflect.TypeFor[S](), got, wire)
	}
	if b, r := schemaJSON(t, elementOf(t, []byte(schema))), reflectorElem[S](t); b != r {
		t.Errorf("%v element: bridge %s, reflector %s", reflect.TypeFor[S](), b, r)
	}
}

// TestCodecElementItemsFollowReflector pins that the element of a slice or map
// body whose element type has its own codec is the reflector's schema for that
// element at the same reach, not huma's integer answer: an acknowledged JSON
// marshaler is its Go shape with the integer rule, a text writer a string
// where encoding/json calls it, on both builds.
func TestCodecElementItemsFollowReflector(t *testing.T) {
	if schema, _ := getWire(t, byteCodecAPI(t), "/id", []ElemJSON{1}); schemaJSON(t, elementOf(t, []byte(schema))) != uint8Rule {
		t.Errorf("[]ElemJSON items = %s, want %s", schema, uint8Rule)
	}
	checkElemItems(t, []ElemJSON{1, 2}, `[2,3]`)
	checkElemItems(t, map[string]ElemJSON{"a": 1}, `{"a":2}`)
	checkElemItems(t, []ElemJSONP{1, 2}, `[2,3]`)
	checkElemItems(t, map[string]ElemJSONP{"a": 1}, `{"a":1}`)
	checkElemItems(t, []ElemTextP{1, 2}, `["b","c"]`)
	checkElemItems(t, map[string]ElemTextP{"a": 1}, `{"a":1}`)
	checkElemItems(t, []ElemTextV{1, 2}, `["b","c"]`)
	checkElemItems(t, map[string]ElemTextV{"a": 1}, `{"a":"b"}`)
	if jsonshape.V2() {
		checkElemItems(t, []ElemAppend{1, 2}, `["b","c"]`)
		checkElemItems(t, map[string]ElemAppend{"a": 1}, `{"a":"b"}`)
	} else {
		checkElemItems(t, map[string]ElemAppend{"a": 1}, `{"a":1}`)
	}
}

// ArrTextP is a fixed array whose element writes text only through a pointer.
type ArrTextP [2]ElemTextP

// TestArrayPointerTextElementNonAddressable pins that the elements of a
// fixed-array body passed by value are not addressable, so a pointer-receiver
// MarshalText is not called and they are the integers encoding/json writes,
// as the reflector's array elements in a map value; behind a pointer they are
// the text.
func TestArrayPointerTextElementNonAddressable(t *testing.T) {
	want := `{"items":` + uint8Rule + `,"maxItems":2,"minItems":2,"type":"array"}`
	for _, c := range []struct {
		path   string
		get    func(humatest.TestAPI) (string, string)
		schema string
		wire   string
	}{
		{"[2]ElemTextP", func(api humatest.TestAPI) (string, string) { return getWire(t, api, "/a", [2]ElemTextP{1, 2}) }, want, `[1,2]`},
		{"ArrTextP", func(api humatest.TestAPI) (string, string) { return getWire(t, api, "/n", ArrTextP{1, 2}) }, want, `[1,2]`},
		{"*[2]ElemTextP", func(api humatest.TestAPI) (string, string) { return getWire(t, api, "/p", &[2]ElemTextP{1, 2}) },
			`{"items":{"type":"string"},"maxItems":2,"minItems":2,"type":["array","null"]}`, `["b","c"]`},
	} {
		schema, wire := c.get(byteCodecAPI(t))
		if schema != c.schema || wire != c.wire {
			t.Errorf("%s body = %s writing %s, want %s writing %s", c.path, schema, wire, c.schema, c.wire)
		}
	}
	if r := reflectorElem[map[string][2]ElemTextP](t); r != want {
		t.Errorf("reflector's map[string][2]ElemTextP value = %s, want %s", r, want)
	}
}

// Byte-kind slices and arrays whose only method of their own reads JSON.
type (
	ReadTextElems []ElemTextV
	ReadJSONElems []ElemJSON
	ReadBytes     []byte
	ReadByteArr   [2]byte
)

func (r *ReadTextElems) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, (*[]ElemTextV)(r)) }
func (r *ReadJSONElems) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, (*[]ElemJSON)(r)) }
func (r *ReadBytes) UnmarshalJSON(b []byte) error     { return json.Unmarshal(b, (*[]byte)(r)) }
func (r *ReadByteArr) UnmarshalJSON(b []byte) error   { return json.Unmarshal(b, (*[2]byte)(r)) }

// TestUnmarshalOnlyOuterCodecElement pins that a read method on a byte-kind
// slice or array leaves what encoding/json writes to the write rule: a slice
// whose element writes itself is the array of that element, null when nil,
// a [N]byte the array of its integers, and a plain byte slice huma's base64
// string.
func TestUnmarshalOnlyOuterCodecElement(t *testing.T) {
	for _, c := range []struct {
		name         string
		get          func(humatest.TestAPI) (string, string)
		schema, wire string
	}{
		{"ReadTextElems", func(api humatest.TestAPI) (string, string) { return getWire(t, api, "/t", ReadTextElems{1, 2}) },
			`{"items":{"type":"string"},"type":["array","null"]}`, `["b","c"]`},
		{"nil ReadTextElems", func(api humatest.TestAPI) (string, string) { return getWire(t, api, "/n", ReadTextElems(nil)) },
			`{"items":{"type":"string"},"type":["array","null"]}`, `null`},
		{"ReadJSONElems", func(api humatest.TestAPI) (string, string) { return getWire(t, api, "/j", ReadJSONElems{1, 2}) },
			`{"items":` + uint8Rule + `,"type":["array","null"]}`, `[2,3]`},
		{"map[string]ReadTextElems", func(api humatest.TestAPI) (string, string) {
			return getWire(t, api, "/m", map[string]ReadTextElems{"a": {1}})
		}, `{"additionalProperties":{"items":{"type":"string"},"type":["array","null"]},"type":["object","null"]}`, `{"a":["b"]}`},
		{"ReadByteArr", func(api humatest.TestAPI) (string, string) { return getWire(t, api, "/a", ReadByteArr{1, 2}) },
			`{"items":` + uint8Rule + `,"maxItems":2,"minItems":2,"type":"array"}`, `[1,2]`},
		{"ReadBytes", func(api humatest.TestAPI) (string, string) { return getWire(t, api, "/b", ReadBytes{1, 2}) },
			`{"contentEncoding":"base64","type":["string","null"]}`, `"AQI="`},
	} {
		schema, wire := c.get(byteCodecAPI(t))
		if schema != c.schema || wire != c.wire {
			t.Errorf("%s body = %s writing %s, want %s writing %s", c.name, schema, wire, c.schema, c.wire)
		}
	}
	if got := postBody[ReadTextElems](t, func() humatest.TestAPI { return byteCodecAPI(t) }, "/post-t", `["b","c"]`); !reflect.DeepEqual(got, ReadTextElems{1, 2}) {
		t.Errorf(`ReadTextElems from ["b","c"] = %v, want [1 2]`, got)
	}
}

// Request types for the decoder rows: byte slices, byte-kind elements, and
// int slices and maps, each with one method set.
type (
	BytesPJ []byte
	BytesPT []byte
	BytesN  []byte
	BytesJJ []byte
	ElemVJ  uint8
	ElemVT  uint8
	ElemUJ  uint8
	ElemUT  uint8
	ListUJ  []int
	ListJJ  []int
	MapUJ   map[string]int
	MapJJ   map[string]int
)

func (*BytesPJ) MarshalJSON() ([]byte, error) { return []byte(`"j"`), nil }
func (*BytesPT) MarshalText() ([]byte, error) { return []byte("t"), nil }
func (BytesJJ) MarshalJSON() ([]byte, error)  { return []byte(`"AQI="`), nil }
func (s *BytesJJ) UnmarshalJSON(b []byte) error {
	type plain BytesJJ
	return json.Unmarshal(b, (*plain)(s))
}
func (ElemVJ) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }
func (ElemVT) MarshalText() ([]byte, error) { return []byte("t"), nil }
func (e *ElemUJ) UnmarshalJSON(b []byte) error {
	var n uint8
	err := json.Unmarshal(b, &n)
	*e = ElemUJ(n + 10)
	return err
}
func (e *ElemUT) UnmarshalText(b []byte) error { *e = ElemUT(len(b)); return nil }
func (l *ListUJ) UnmarshalJSON(b []byte) error {
	type plain ListUJ
	return json.Unmarshal(b, (*plain)(l))
}
func (ListJJ) MarshalJSON() ([]byte, error) { return []byte(`[9]`), nil }
func (l *ListJJ) UnmarshalJSON(b []byte) error {
	type plain ListJJ
	return json.Unmarshal(b, (*plain)(l))
}
func (m *MapUJ) UnmarshalJSON(b []byte) error {
	type plain MapUJ
	return json.Unmarshal(b, (*plain)(m))
}
func (MapJJ) MarshalJSON() ([]byte, error) { return []byte(`{"j":9}`), nil }
func (m *MapJJ) UnmarshalJSON(b []byte) error {
	type plain MapJJ
	return json.Unmarshal(b, (*plain)(m))
}

// decodedAcks acknowledges the JSON writers the decoder rows read through a
// JSON read method.
var decodedAcks = []reflect.Type{reflect.TypeFor[BytesJJ](), reflect.TypeFor[ElemJSON](), reflect.TypeFor[ListJJ](), reflect.TypeFor[MapJJ]()}

// decodedRow checks one request type against the decoder.
type decodedRow struct {
	name  string
	check func(*testing.T)
}

// decodedRowsV2 lists the rows whose types build only on the v2 build.
var decodedRowsV2 []decodedRow

const (
	bytesIn = `null|"AQI="|[1,2]|["a"]`
	listIn  = `null|[1,2]|"x"`
	mapIn   = `null|{"a":1}|"x"`
)

// rowAsDecoded is the row for B posted with each of the inputs in, which
// are separated by "|", as are those of unwritten, the inputs json.Unmarshal
// reads into B that encoding/json never writes for it.
func rowAsDecoded[B any](in, unwritten string) decodedRow {
	return decodedRow{reflect.TypeFor[B]().String(), func(t *testing.T) {
		refused := strings.Split(unwritten, "|")
		for v := range strings.SplitSeq(in, "|") {
			written := !slices.Contains(refused, v)
			checkAsDecoded[B](t, v, written)
			checkAsDecoded[map[string]B](t, `{"k":`+v+`}`, written)
			checkAsDecoded[[]B](t, `[`+v+`]`, written)
		}
	}}
}

// checkAsDecoded posts body as a B request body of an operation Register
// registers and checks that huma's validator admits it exactly when
// json.Unmarshal accepts it and it is written, and that an admitted body
// reaches the handler as json.Unmarshal decodes it. A body that is not
// written is one json.Unmarshal accepts and huma refuses with 422.
func checkAsDecoded[B any](t *testing.T, body string, written bool) {
	t.Helper()
	var want B
	decErr := json.Unmarshal([]byte(body), &want)
	if !written && decErr != nil {
		t.Errorf("%v request %s is listed as unwritten, but json.Unmarshal refuses it: %v", reflect.TypeFor[B](), body, decErr)
	}
	a, h := codecContainerAPI(t, decodedAcks...)
	var got B
	Register(a, humav2.Operation{OperationID: "post-r", Method: http.MethodPost, Path: "/r"},
		func(_ context.Context, in *struct{ Body B }) (*struct{}, error) {
			got = in.Body
			return nil, nil
		})
	oapi := h.OpenAPI()
	schema := oapi.Paths["/r"].Post.RequestBody.Content["application/json"].Schema
	var parsed any
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		t.Fatal(err)
	}
	res := &humav2.ValidateResult{}
	humav2.Validate(oapi.Components.Schemas, schema, humav2.NewPathBuffer(nil, 0), humav2.ModeWriteToServer, parsed, res)
	if admits := len(res.Errors) == 0; admits != (written && decErr == nil) {
		t.Errorf("%v request %s: schema %s admits it = %v, written = %v, json.Unmarshal error = %v",
			reflect.TypeFor[B](), body, schemaJSON(t, schema), admits, written, decErr)
	}
	resp := h.Post("/r", strings.NewReader(body))
	switch {
	case !written && resp.Code != http.StatusUnprocessableEntity:
		t.Errorf("POST %v %s = %d, want 422 for what encoding/json never writes: %s", reflect.TypeFor[B](), body, resp.Code, resp.Body.String())
	case !written:
	case decErr == nil && (!isSuccess(resp.Code) || !reflect.DeepEqual(got, want)):
		t.Errorf("POST %v %s = %d, handler saw %#v, want 2xx and %#v: %s", reflect.TypeFor[B](), body, resp.Code, got, want, resp.Body.String())
	case decErr != nil && (resp.Code < 400 || resp.Code >= 500):
		t.Errorf("POST %v %s = %d, want 4xx as json.Unmarshal refuses it: %v", reflect.TypeFor[B](), body, resp.Code, decErr)
	}
}

// TestRequestByteSliceAsDecoded pins that a request body, at its top, as a
// map value and as a slice element, admits what json.Unmarshal reads there on
// the linked build except the inputs a row lists as unwritten: the array of a
// byte slice's elements, or its base64 string where the element writes itself,
// and null for a slice or map whose own write method writes a nil one.
func TestRequestByteSliceAsDecoded(t *testing.T) {
	for _, r := range append([]decodedRow{
		rowAsDecoded[[]byte](bytesIn, `[1,2]`),
		rowAsDecoded[*[]byte](bytesIn, `[1,2]`),
		rowAsDecoded[json.RawMessage](bytesIn, ""),
		rowAsDecoded[BytesPJ](bytesIn, `null|[1,2]`),
		rowAsDecoded[BytesPT](bytesIn, `null|[1,2]`),
		rowAsDecoded[ByteJSONSlice](bytesIn, `null|[1,2]`),
		rowAsDecoded[ByteTextSlice](bytesIn, `null|[1,2]`),
		rowAsDecoded[BytesN](bytesIn, `[1,2]`),
		rowAsDecoded[CodecBytesU](bytesIn, ""),
		rowAsDecoded[ReadBytes](bytesIn, `[1,2]`),
		rowAsDecoded[CodecBytesJR](bytesIn, `[1,2]`),
		rowAsDecoded[BytesJJ](bytesIn, `null|[1,2]`),
		rowAsDecoded[[]ElemVJ](bytesIn, `"AQI="`),
		rowAsDecoded[[]ElemJSONP](bytesIn, `"AQI="`),
		rowAsDecoded[[]ElemVT](bytesIn, `"AQI="`),
		rowAsDecoded[[]ElemTextP](bytesIn, `"AQI="`),
		rowAsDecoded[[]ElemUJ](bytesIn, `[1,2]`),
		rowAsDecoded[[]ElemJSON](bytesIn, `"AQI="`),
		rowAsDecoded[[]ElemUT](bytesIn, `["a"]`),
		rowAsDecoded[[]int](listIn, ""),
		rowAsDecoded[CodecListJ](listIn, "null"),
		rowAsDecoded[CodecListPJ](listIn, "null"),
		rowAsDecoded[CodecListT](listIn, "null"),
		rowAsDecoded[CodecListPT](listIn, "null"),
		rowAsDecoded[CodecListU](listIn, ""),
		rowAsDecoded[ListUJ](listIn, ""),
		rowAsDecoded[ListJJ](listIn, "null"),
		rowAsDecoded[map[string]int](mapIn, ""),
		rowAsDecoded[CodecMapJ](mapIn, "null"),
		rowAsDecoded[CodecMapPJ](mapIn, "null"),
		rowAsDecoded[CodecMapT](mapIn, "null"),
		rowAsDecoded[CodecMapU](mapIn, ""),
		rowAsDecoded[MapUJ](mapIn, ""),
		rowAsDecoded[MapJJ](mapIn, "null"),
	}, decodedRowsV2...) {
		t.Run(r.name, r.check)
	}
}

// requestAsWritten registers a B request body through Register and returns
// the served request schema and the status of a POST of each body.
func requestAsWritten[B any](t *testing.T, bodies ...string) (string, []int) {
	t.Helper()
	a, h := codecContainerAPI(t, decodedAcks...)
	Register(a, humav2.Operation{OperationID: "post-r", Method: http.MethodPost, Path: "/r"},
		func(context.Context, *struct{ Body B }) (*struct{}, error) { return nil, nil })
	codes := make([]int, len(bodies))
	for i, b := range bodies {
		codes[i] = h.Post("/r", strings.NewReader(b)).Code
	}
	return docSchema(t, h, "paths", "/r", "post", "requestBody", "content", "application/json", "schema"), codes
}

// TestRequestBodyAsWritten pins that a request body describes what a client
// sends as encoding/json writes it, though json.Unmarshal reads more: a slice
// or map admits null only where no write method of its own writes a nil one,
// an array that writes itself only behind a pointer, and a byte slice is the base64 string, or the array of its elements where
// the element writes itself, never both.
func TestRequestBodyAsWritten(t *testing.T) {
	for _, c := range []struct {
		name, schema string
		post         func(*testing.T, ...string) (string, []int)
		ok, refused  []string
	}{
		{"[]int", `{"items":` + int64Rule + `,"type":["array","null"]}`, requestAsWritten[[]int],
			[]string{`null`, `[1,2]`}, nil},
		{"map[string]int", `{"additionalProperties":` + int64Rule + `,"type":["object","null"]}`, requestAsWritten[map[string]int],
			[]string{`null`, `{"a":1}`}, nil},
		{"map value MarshalJSON", `{"additionalProperties":` + int64Rule + `,"type":"object"}`, requestAsWritten[CodecMapJ],
			[]string{`{"a":1}`}, []string{`null`}},
		{"[]int MarshalText", `{"items":` + int64Rule + `,"type":"array"}`, requestAsWritten[CodecListT],
			[]string{`[1,2]`}, []string{`null`}},
		{"[2]int value MarshalJSON", `{"items":` + int64Rule + `,"maxItems":2,"minItems":2,"type":"array"}`, requestAsWritten[CodecArrJ],
			[]string{`[1,2]`}, []string{`null`}},
		{"*[2]int value MarshalJSON", `{"items":` + int64Rule + `,"maxItems":2,"minItems":2,"type":["array","null"]}`, requestAsWritten[*CodecArrJ],
			[]string{`[1,2]`, `null`}, nil},
		{"[2]int pointer MarshalJSON", `{"items":` + int64Rule + `,"maxItems":2,"minItems":2,"type":"array"}`, requestAsWritten[CodecArrPJ],
			[]string{`[1,2]`}, []string{`null`}},
		{"*[2]int pointer MarshalJSON", `{"items":` + int64Rule + `,"maxItems":2,"minItems":2,"type":["array","null"]}`, requestAsWritten[*CodecArrPJ],
			[]string{`[1,2]`, `null`}, nil},
		{"[2]int MarshalText", `{"items":` + int64Rule + `,"maxItems":2,"minItems":2,"type":"array"}`, requestAsWritten[CodecArrT],
			[]string{`[1,2]`}, []string{`null`}},
		{"*[2]int MarshalText", `{"items":` + int64Rule + `,"maxItems":2,"minItems":2,"type":["array","null"]}`, requestAsWritten[*CodecArrT],
			[]string{`[1,2]`, `null`}, nil},
		{"[]byte", `{"contentEncoding":"base64","type":["string","null"]}`, requestAsWritten[[]byte],
			[]string{`"AQI="`, `null`}, []string{`[1,2]`}},
		{"[]byte MarshalText", byteBase64, requestAsWritten[ByteTextSlice],
			[]string{`"AQI="`}, []string{`null`, `[1,2]`}},
		{"[]E whose E writes itself", `{"items":` + uint8Rule + `,"type":["array","null"]}`, requestAsWritten[[]ElemVJ],
			[]string{`[1,2]`, `null`}, []string{`"AQI="`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			schema, codes := c.post(t, append(slices.Clone(c.ok), c.refused...)...)
			if schema != c.schema {
				t.Errorf("request schema = %s, want %s", schema, c.schema)
			}
			for i, body := range c.ok {
				if !isSuccess(codes[i]) {
					t.Errorf("POST %s = %d, want 2xx", body, codes[i])
				}
			}
			for i, body := range c.refused {
				if code := codes[len(c.ok)+i]; code != http.StatusUnprocessableEntity {
					t.Errorf("POST %s = %d, want 422", body, code)
				}
			}
		})
	}
}
