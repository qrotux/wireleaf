package huma

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/apidoc/crosscheck"
	"github.com/qrotux/wireleaf/include"
	"github.com/qrotux/wireleaf/reflector"
)

type BodyNullSub struct {
	A int `json:"a"`
}

// bodyNullField holds a body type as a struct field, the reflector's form.
type bodyNullField[T any] struct {
	V T `json:"v"`
}

// nullShape renders a schema's types along its items and additionalProperties,
// "ref" for a reference and "|" between anyOf arms, so huma's and the
// reflector's spellings of the same nulls compare equal.
func nullShape(s any) string {
	m, _ := s.(map[string]any)
	if _, ok := m["$ref"]; ok {
		return "ref"
	}
	if arms, ok := m["anyOf"].([]any); ok {
		parts := make([]string, len(arms))
		for i, a := range arms {
			parts[i] = nullShape(a)
		}
		return strings.Join(parts, "|")
	}
	var out string
	switch v := m["type"].(type) {
	case string:
		out = v
	case []any:
		for i, x := range v {
			if i > 0 {
				out += "|"
			}
			out += x.(string)
		}
	}
	if it, ok := m["items"]; ok {
		out += "[" + nullShape(it) + "]"
	}
	if ap, ok := m["additionalProperties"].(map[string]any); ok {
		out += "{" + nullShape(ap) + "}"
	}
	return out
}

// fieldShape is nullShape of the reflector's property for a field of type B.
func fieldShape[B any](t *testing.T) string {
	t.Helper()
	ft := reflect.TypeFor[bodyNullField[B]]()
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{ft}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var prop *apidoc.IRNode
	for _, p := range out[reflector.ComponentName(ft)].Props {
		if p.Name == "v" {
			prop = p.Schema
		}
	}
	b, err := prop.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var m any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return nullShape(m)
}

// checkBodyNull pins the served request schema of a top-level B body and that
// its nulls, at every depth, are the reflector's for a B field, unless
// wantShape is empty. The codec types are acknowledged, as the marshaler
// check requires where their JSON writer is called.
func checkBodyNull[B any](t *testing.T, wantSchema, wantShape string) {
	t.Helper()
	acks := map[reflect.Type]bool{reflect.TypeFor[BodyNullCodec](): true, reflect.TypeFor[BodyNullCodecMap](): true, reflect.TypeFor[BodyNullPtrCodec](): true}
	_, api := humatest.New(t, NewConfig("t", "1", WithReflector(&reflector.Reflector{Marshalers: acks})))
	got := putBody[B](t, api, "/b")
	if got != wantSchema {
		t.Errorf("%v body schema = %s, want %s", reflect.TypeFor[B](), got, wantSchema)
	}
	if wantShape == "" {
		return
	}
	var m any
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatal(err)
	}
	if body, field := nullShape(m), fieldShape[B](t); body != wantShape || field != wantShape {
		t.Errorf("%v: body nulls %s, field nulls %s, want %s", reflect.TypeFor[B](), body, field, wantShape)
	}
}

// TestNonStructBodyNullFollowsTheWire pins that a non-struct body huma
// generates admits null where encoding/json writes one, whatever
// huma.DefaultArrayNullable says. It sets that global, so it is not parallel.
func TestNonStructBodyNullFollowsTheWire(t *testing.T) {
	prev := humav2.DefaultArrayNullable
	t.Cleanup(func() { humav2.DefaultArrayNullable = prev })
	for _, arrayNullable := range []bool{true, false} {
		humav2.DefaultArrayNullable = arrayNullable
		t.Run("DefaultArrayNullable="+map[bool]string{true: "true", false: "false"}[arrayNullable], func(t *testing.T) {
			checkBodyNull[[]BodyNullSub](t,
				`{"items":{"$ref":"#/components/schemas/BodyNullSub"},"type":["array","null"]}`,
				"array|null[ref]")
			checkBodyNull[[][]string](t,
				`{"items":{"items":{"type":"string"},"type":["array","null"]},"type":["array","null"]}`,
				"array|null[array|null[string]]")
			checkBodyNull[map[string]int](t,
				`{"additionalProperties":{"format":"int64","type":"integer"},"type":["object","null"]}`,
				"object|null{integer}")
			checkBodyNull[map[string][]int](t,
				`{"additionalProperties":{"items":{"format":"int64","type":"integer"},"type":["array","null"]},"type":["object","null"]}`,
				"object|null{array|null[integer]}")
			checkBodyNull[[]byte](t,
				`{"contentEncoding":"base64","type":["string","null"]}`,
				"string|null")
			checkBodyNull[[][]byte](t,
				`{"items":{"contentEncoding":"base64","type":["string","null"]},"type":["array","null"]}`,
				"array|null[string|null]")
			checkBodyNull[[2]int](t,
				`{"items":{"format":"int64","type":"integer"},"maxItems":2,"minItems":2,"type":"array"}`,
				"array[integer]")
			checkBodyNull[[]*BodyNullSub](t,
				`{"items":{"anyOf":[{"$ref":"#/components/schemas/BodyNullSub"},{"enum":[null],"type":"null"}]},"type":["array","null"]}`,
				"array|null[ref|null]")
			checkBodyNull[[]**BodyNullSub](t,
				`{"items":{"anyOf":[{"$ref":"#/components/schemas/BodyNullSub"},{"enum":[null],"type":"null"}]},"type":["array","null"]}`,
				"array|null[ref|null]")
			checkBodyNull[map[string]*BodyNullSub](t,
				`{"additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/BodyNullSub"},{"enum":[null],"type":"null"}]},"type":["object","null"]}`,
				"object|null{ref|null}")
			checkBodyNull[[]*string](t,
				`{"items":{"type":["string","null"]},"type":["array","null"]}`,
				"array|null[string|null]")
			checkBodyNull[[]*[2]int](t,
				`{"items":{"items":{"format":"int64","type":"integer"},"maxItems":2,"minItems":2,"type":["array","null"]},"type":["array","null"]}`,
				"array|null[array|null[integer]]")
			// huma inlines a codec type the reflector makes a component, so
			// only the nulls are compared.
			checkBodyNull[[]*BodyNullCodec](t,
				`{"items":{"items":{"format":"int64","type":"integer"},"type":["array","null"]},"type":["array","null"]}`,
				"")
			checkBodyNull[map[string]*BodyNullCodecMap](t,
				`{"additionalProperties":{"additionalProperties":{"format":"int64","type":"integer"},"type":["object","null"]},"type":["object","null"]}`,
				"")
			// A map value is not addressable: a pointer MarshalJSON is not called.
			checkBodyNull[map[string]BodyNullPtrCodec](t,
				`{"additionalProperties":{"items":{"format":"int64","type":"integer"},"type":["array","null"]},"type":["object","null"]}`,
				"")
		})
	}
}

// BodyNullCodec and BodyNullCodecMap write their own JSON, so only a nil
// pointer to one is null.
type (
	BodyNullCodec    []int
	BodyNullCodecMap map[string]int
	BodyNullAttrs    map[string]string
	BodyNullPtrCodec []int
)

func (BodyNullCodec) MarshalJSON() ([]byte, error)     { return []byte(`[]`), nil }
func (*BodyNullPtrCodec) MarshalJSON() ([]byte, error) { return []byte(`[]`), nil }
func (BodyNullCodecMap) MarshalJSON() ([]byte, error)  { return []byte(`{}`), nil }

// TestBoundElementAdmitsNull pins that a codec-less map element huma answers
// as a bound component's $ref admits null, as a nil one is written.
func TestBoundElementAdmitsNull(t *testing.T) {
	cfg := NewConfig("t", "1")
	c := BridgeOf(cfg.OpenAPI).Components()
	c.Add("BodyNullAttrs", apidoc.RawFragment(map[string]any{
		"type": "object", "additionalProperties": map[string]any{"type": "string"},
	}))
	c.RegisterType(reflect.TypeFor[BodyNullAttrs](), "BodyNullAttrs")
	_, api := humatest.New(t, cfg)
	want := `{"items":{"anyOf":[{"$ref":"#/components/schemas/BodyNullAttrs"},{"enum":[null],"type":"null"}]},"type":["array","null"]}`
	if got := putBody[[]BodyNullAttrs](t, api, "/attrs"); got != want {
		t.Errorf("[]BodyNullAttrs body schema = %s, want %s", got, want)
	}
}

// TestNonStructBodyAcceptsNullElements pins the round trip: huma's validation
// accepts a null element or map value where the document admits one.
func TestNonStructBodyAcceptsNullElements(t *testing.T) {
	prev := humav2.DefaultArrayNullable
	t.Cleanup(func() { humav2.DefaultArrayNullable = prev })
	humav2.DefaultArrayNullable = false

	_, api := humatest.New(t, NewConfig("t", "1"))
	registerBody[[][]string](api, "post-lists", "/lists")
	registerBody[map[string][]int](api, "post-map", "/map")
	registerBody[[]BodyNullSub](api, "post-subs", "/subs")
	registerBody[[]*BodyNullSub](api, "post-ptr-subs", "/ptr-subs")
	registerBody[map[string]*BodyNullSub](api, "post-ptr-map", "/ptr-map")
	for _, c := range []struct {
		path, body string
		ok         bool
	}{
		{"/lists", `[null,["x"]]`, true},
		{"/lists", `null`, true},
		{"/map", `{"a":null,"b":[1]}`, true},
		{"/subs", `[null]`, false},
		{"/ptr-subs", `[null,{"a":1}]`, true},
		{"/ptr-subs", `[{}]`, false},
		{"/ptr-map", `{"x":null,"y":{"a":1}}`, true},
	} {
		r := api.Post(c.path, strings.NewReader(c.body))
		if ok := r.Code < 300; ok != c.ok {
			t.Errorf("POST %s %s = %d, want success %v: %s", c.path, c.body, r.Code, c.ok, r.Body.String())
		}
		if !c.ok && r.Code != http.StatusUnprocessableEntity {
			t.Errorf("POST %s %s = %d, want 422", c.path, c.body, r.Code)
		}
	}
}

// BodyNullList has no codec, so a nil one is null whatever its As says.
type BodyNullList []int

// TestSubstitutedBodyNullFollowsTheKey pins that a substituted body and its
// elements take their null from the key, as the reflector's field and element
// do, not from As.
func TestSubstitutedBodyNullFollowsTheKey(t *testing.T) {
	subs := map[reflect.Type]reflector.Substitute{reflect.TypeFor[BodyNullList](): {As: reflect.TypeFor[string]()}}
	for _, c := range []struct {
		body func(humatest.TestAPI) string
		want string
	}{
		{func(api humatest.TestAPI) string { return putBody[BodyNullList](t, api, "/b") }, `{"type":["string","null"]}`},
		{func(api humatest.TestAPI) string { return putBody[[]BodyNullList](t, api, "/b") }, `{"items":{"type":["string","null"]},"type":["array","null"]}`},
	} {
		api, _ := substitutesAPI(t, subs)
		if got := c.body(api); got != c.want {
			t.Errorf("request schema = %s, want %s", got, c.want)
		}
	}
}

// BodyNullPoint and BodyNullPair write their own JSON, never null, as their As
// describes.
type (
	BodyNullPoint struct{ X, Y float64 }
	BodyNullPair  struct{ A, B string }
)

func (BodyNullPoint) MarshalJSON() ([]byte, error) { return []byte(`[0,0]`), nil }
func (BodyNullPair) MarshalJSON() ([]byte, error)  { return []byte(`["",""]`), nil }

// TestSubstitutedAsTakesNoNullFromHuma pins that a substitute's As answer
// takes its null from the key, never from huma.DefaultArrayNullable: a struct
// key is written as its As, never null, and as an element admits null only
// from a Null entry or a pointer.
func TestSubstitutedAsTakesNoNullFromHuma(t *testing.T) {
	prev := humav2.DefaultArrayNullable
	t.Cleanup(func() { humav2.DefaultArrayNullable = prev })
	subs := map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[BodyNullPoint](): {As: reflect.TypeFor[[2]float64]()},
		reflect.TypeFor[BodyNullPair]():  {As: reflect.TypeFor[[]string]()},
	}
	const point = `{"items":{"format":"double","type":"number"},"maxItems":2,"minItems":2,"type":"array"}`
	const pair = `{"items":{"type":"string"},"type":"array"}`
	for _, arrayNullable := range []bool{true, false} {
		humav2.DefaultArrayNullable = arrayNullable
		for _, c := range []struct {
			body func(humatest.TestAPI) string
			want string
		}{
			{func(api humatest.TestAPI) string { return putBody[BodyNullPoint](t, api, "/b") }, point},
			{func(api humatest.TestAPI) string { return putBody[[]BodyNullPoint](t, api, "/b") }, `{"items":` + point + `,"type":["array","null"]}`},
			{func(api humatest.TestAPI) string { return putBody[BodyNullPair](t, api, "/b") }, pair},
			{func(api humatest.TestAPI) string { return putBody[[]BodyNullPair](t, api, "/b") }, `{"items":` + pair + `,"type":["array","null"]}`},
			{func(api humatest.TestAPI) string { return putBody[[]*BodyNullPair](t, api, "/b") }, `{"items":{"items":{"type":"string"},"type":["array","null"]},"type":["array","null"]}`},
		} {
			api, _ := substitutesAPI(t, subs)
			if got := c.body(api); got != c.want {
				t.Errorf("DefaultArrayNullable=%v: request schema = %s, want %s", arrayNullable, got, c.want)
			}
		}
	}
}

// BodyNullText writes its text, never null, through a value receiver.
type BodyNullText []int

func (BodyNullText) MarshalText() ([]byte, error) { return []byte("t"), nil }

// elemAdmitsNull reports whether an element schema admits null: a null type,
// a null arm, or no type at all, as {} and a bare description admit anything.
func elemAdmitsNull(s any) bool {
	m, _ := s.(map[string]any)
	if arms, ok := m["anyOf"].([]any); ok {
		for _, a := range arms {
			if elemAdmitsNull(a) {
				return true
			}
		}
		return false
	}
	switch v := m["type"].(type) {
	case string:
		return v == "null"
	case []any:
		for _, x := range v {
			if x == "null" {
				return true
			}
		}
		return false
	}
	_, ref := m["$ref"]
	return !ref
}

// elementOf is the items, or else the additionalProperties, of a JSON schema.
func elementOf(t *testing.T, raw []byte) any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if it, ok := m["items"]; ok {
		return it
	}
	return m["additionalProperties"]
}

// reflectorElemNull is whether the reflector's property for a field of type C
// admits null in its element. The codec element types are acknowledged, as
// the marshaler check requires.
func reflectorElemNull[C any](t *testing.T) bool {
	t.Helper()
	ft := reflect.TypeFor[bodyNullField[C]]()
	acks := map[reflect.Type]bool{reflect.TypeFor[BodyNullCodec](): true, reflect.TypeFor[BodyNullPtrCodec](): true}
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
			return elemAdmitsNull(elementOf(t, b))
		}
	}
	t.Fatalf("%v: no property v", ft)
	return false
}

// BodyNullIface is bound to a component on the bridge, so huma answers its
// $ref rather than an untyped {} that admits null by itself.
type BodyNullIface interface{ M() }

// bridgeElemNull is whether the bridge's request schema for a C body admits
// null in its element. The codec element types are acknowledged, as the
// marshaler check requires.
func bridgeElemNull[C any](t *testing.T) bool {
	t.Helper()
	acks := map[reflect.Type]bool{reflect.TypeFor[BodyNullCodec](): true, reflect.TypeFor[BodyNullPtrCodec](): true}
	cfg := NewConfig("t", "1", WithReflector(&reflector.Reflector{Marshalers: acks}))
	c := BridgeOf(cfg.OpenAPI).Components()
	c.Add("BodyNullIface", apidoc.RawFragment(map[string]any{"type": "object"}))
	c.RegisterType(reflect.TypeFor[BodyNullIface](), "BodyNullIface")
	_, api := humatest.New(t, cfg)
	return elemAdmitsNull(elementOf(t, []byte(putBody[C](t, api, "/b"))))
}

// checkElemNull compares the bridge's element null for E with the reflector's,
// as a slice element and as a map value.
func checkElemNull[E any](t *testing.T) {
	t.Helper()
	e := reflect.TypeFor[E]()
	if r, b := reflectorElemNull[[]E](t), bridgeElemNull[[]E](t); r != b {
		t.Errorf("[]%v: reflector element null %v, bridge %v", e, r, b)
	}
	if r, b := reflectorElemNull[map[string]E](t), bridgeElemNull[map[string]E](t); r != b {
		t.Errorf("map[string]%v: reflector value null %v, bridge %v", e, r, b)
	}
}

// TestElementNullMatchesReflector pins the bridge's copy of the reflector's
// element rule to the original, at a slice element and at a map value, which
// is not addressable. huma.DefaultArrayNullable is off, so huma adds no null of
// its own to a codec type's array, which the bridge keeps; hence not parallel.
func TestElementNullMatchesReflector(t *testing.T) {
	prev := humav2.DefaultArrayNullable
	t.Cleanup(func() { humav2.DefaultArrayNullable = prev })
	humav2.DefaultArrayNullable = false
	checkElemNull[*BodyNullSub](t)
	checkElemNull[*string](t)
	checkElemNull[any](t)
	checkElemNull[fmt.Stringer](t)
	checkElemNull[BodyNullIface](t)
	checkElemNull[[]int](t)
	checkElemNull[map[string]int](t)
	checkElemNull[[]byte](t)
	checkElemNull[BodyNullCodec](t)
	checkElemNull[BodyNullPtrCodec](t)
	checkElemNull[BodyNullText](t)
	checkElemNull[json.RawMessage](t)
	checkElemNull[[2]int](t)
	checkElemNull[BodyNullSub](t)
}

type BodyNullOptional struct {
	Opt *int   `json:"opt,omitempty"`
	S   string `json:"s,omitempty"`
}

// TestOptionalPropertyNullPassesHuma pins a huma boundary: its validator skips
// a null optional property the served document refuses, and encoding/json
// reads that null as a no-op, so the handler sees the zero value. A huma
// upgrade that starts refusing the null fails here; docs/adapters-huma.md
// describes it.
func TestOptionalPropertyNullPassesHuma(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	var got BodyNullOptional
	humav2.Register(api, humav2.Operation{OperationID: "put-opt", Method: http.MethodPut, Path: "/opt"},
		func(_ context.Context, in *struct{ Body BodyNullOptional }) (*struct{}, error) {
			got = in.Body
			return nil, nil
		})
	want := `{"properties":{"opt":{"format":"int64","type":"integer"},"s":{"type":"string"}},"type":"object"}`
	if comp := servedComponent(t, api, "BodyNullOptional"); comp != want {
		t.Errorf("BodyNullOptional = %s, want %s", comp, want)
	}
	resp := api.Put("/opt", strings.NewReader(`{"opt":null,"s":null}`))
	if !isSuccess(resp.Code) || got.Opt != nil || got.S != "" {
		t.Errorf(`PUT {"opt":null,"s":null} = %d, handler saw %+v, want 2xx and the zero value: %s`, resp.Code, got, resp.Body.String())
	}
}

type BodyNullRequired struct {
	Req int `json:"req"`
}

// TestRequiredPropertyNullIs422 pins the other half of that boundary: huma
// refuses a required property's null at its location.
func TestRequiredPropertyNullIs422(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	called := false
	humav2.Register(api, humav2.Operation{OperationID: "put-req", Method: http.MethodPut, Path: "/req"},
		func(context.Context, *struct{ Body BodyNullRequired }) (*struct{}, error) {
			called = true
			return nil, nil
		})
	resp := api.Put("/req", strings.NewReader(`{"req":null}`))
	if resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), `"location":"body.req"`) || called {
		t.Errorf(`PUT {"req":null} = %d %s (handler called: %v), want 422 at body.req`, resp.Code, resp.Body.String(), called)
	}
}

type BodyDecodeRefused struct {
	I   int     `json:"i,omitempty"`
	I64 int64   `json:"i64,omitempty"`
	U64 uint64  `json:"u64,omitempty"`
	F32 float32 `json:"f32,omitempty"`
	S   int     `json:"s,omitempty,string"`
}

// TestDecoderRefusedValuesAre422 pins the values the served schema admits and
// encoding/json refuses: huma's validation lets them through, and the decode
// error is a 422 at "body" carrying the decoder's message, as
// docs/reflector.md lists them.
func TestDecoderRefusedValuesAre422(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	registerBody[BodyDecodeRefused](api, "post-refused", "/refused")
	for _, body := range []string{
		`{"i":1e2}`, `{"i":5.0}`, `{"i64":9223372036854775808}`,
		`{"u64":18446744073709551616}`, `{"f32":1e39}`, `{"s":"x"}`,
	} {
		resp := api.Post("/refused", strings.NewReader(body))
		var problem struct {
			Errors []struct{ Message, Location string }
		}
		_ = json.Unmarshal(resp.Body.Bytes(), &problem)
		if resp.Code != http.StatusUnprocessableEntity || len(problem.Errors) != 1 ||
			problem.Errors[0].Location != "body" || !strings.HasPrefix(problem.Errors[0].Message, "json: ") {
			t.Errorf("POST %s = %d %s, want 422 with the decoder's error at body", body, resp.Code, resp.Body.String())
		}
	}
}

// TestMapValueArrayElementsAreNotAddressable pins that an array held at a map
// value, and an array nested in it, has non-addressable elements: a
// BodyNullPtrCodec there is not asked for its JSON, so a nil one is null.
// It sets huma.DefaultArrayNullable, so it is not parallel.
func TestMapValueArrayElementsAreNotAddressable(t *testing.T) {
	prev := humav2.DefaultArrayNullable
	t.Cleanup(func() { humav2.DefaultArrayNullable = prev })
	const codec = `{"items":{"format":"int64","type":"integer"},"type":["array","null"]}`
	for _, arrayNullable := range []bool{true, false} {
		humav2.DefaultArrayNullable = arrayNullable
		t.Run(fmt.Sprintf("DefaultArrayNullable=%v", arrayNullable), func(t *testing.T) {
			checkBodyNull[map[string][2]BodyNullPtrCodec](t,
				`{"additionalProperties":{"items":`+codec+`,"maxItems":2,"minItems":2,"type":"array"},"type":["object","null"]}`,
				"")
			checkBodyNull[map[string][1][2]BodyNullPtrCodec](t,
				`{"additionalProperties":{"items":{"items":`+codec+`,"maxItems":2,"minItems":2,"type":"array"},"maxItems":1,"minItems":1,"type":"array"},"type":["object","null"]}`,
				"")
		})
	}

	humav2.DefaultArrayNullable = false
	if !reflectorMapValueItemsNull[map[string][2]BodyNullPtrCodec](t) {
		t.Error("map[string][2]BodyNullPtrCodec: the reflector's array element admits no null")
	}

	_, api := humatest.New(t, NewConfig("t", "1"))
	registerBody[map[string][2]BodyNullPtrCodec](api, "post-arr", "/arr")
	registerBody[map[string][1][2]BodyNullPtrCodec](api, "post-arr2", "/arr2")
	for _, c := range []struct {
		path string
		v    any
		want string
	}{
		{"/arr", map[string][2]BodyNullPtrCodec{"a": {}}, `{"a":[null,null]}`},
		{"/arr2", map[string][1][2]BodyNullPtrCodec{"a": {}}, `{"a":[[null,null]]}`},
	} {
		b, err := json.Marshal(c.v)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("encoding/json writes %s, want %s", b, c.want)
		}
		if r := api.Post(c.path, strings.NewReader(string(b))); r.Code >= 300 {
			t.Errorf("POST %s %s = %d: %s", c.path, b, r.Code, r.Body.String())
		}
	}
}

// reflectorMapValueItemsNull is whether the reflector's property for a field
// of type C admits null in the items of its additionalProperties.
func reflectorMapValueItemsNull[C any](t *testing.T) bool {
	t.Helper()
	ft := reflect.TypeFor[bodyNullField[C]]()
	acks := map[reflect.Type]bool{reflect.TypeFor[BodyNullPtrCodec](): true}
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
			var m struct {
				AdditionalProperties struct {
					Items any `json:"items"`
				} `json:"additionalProperties"`
			}
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatal(err)
			}
			return elemAdmitsNull(m.AdditionalProperties.Items)
		}
	}
	t.Fatalf("%v: no property v", ft)
	return false
}

// BodyAddrP writes text only through its pointer, which encoding/json does not
// take at a value reached by value from a map value.
type BodyAddrP struct{ X int }

func (*BodyAddrP) MarshalText() ([]byte, error) { return []byte("p"), nil }

type (
	BodyAddrInP struct{ P BodyAddrP }
	BodyAddrMap struct{ M map[string]BodyAddrInP }
)

// TestNamedBodyHoldsMapValueForm pins that a named body struct holding a map of
// a struct with a pointer-method field documents that field as the object
// encoding/json writes there, and that huma accepts those bytes.
func TestNamedBodyHoldsMapValueForm(t *testing.T) {
	acks := map[reflect.Type]bool{reflect.TypeFor[BodyAddrP](): true}
	cfg := NewConfig("t", "1", WithReflector(&reflector.Reflector{Marshalers: acks}))
	_, api := humatest.New(t, cfg)
	if got, want := putBody[BodyAddrMap](t, api, "/m"), `{"$ref":"#/components/schemas/BodyAddrMap"}`; got != want {
		t.Fatalf("request schema = %s, want %s", got, want)
	}
	comp, err := json.Marshal(servedDoc(t, api)["components"].(map[string]any)["schemas"].(map[string]any)["BodyAddrMap"])
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"properties":{"M":{"additionalProperties":{"properties":{"P":{"properties":{"X":{"format":"int64","type":"integer"}},"required":["X"],"type":"object"}},"required":["P"],"type":"object"},"type":["object","null"]}},"required":["M"],"type":"object"}`
	if string(comp) != want {
		t.Errorf("BodyAddrMap = %s, want %s", comp, want)
	}
	b, err := json.Marshal(BodyAddrMap{M: map[string]BodyAddrInP{"a": {}}})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"M":{"a":{"P":{"X":0}}}}` {
		t.Errorf("encoding/json writes %s", b)
	}
	if r := api.Put("/m", strings.NewReader(string(b))); r.Code >= 300 {
		t.Errorf("PUT /m %s = %d: %s", b, r.Code, r.Body.String())
	}
}

// BodyPtrTextArr writes its text only through a pointer receiver.
type BodyPtrTextArr [2]int

func (*BodyPtrTextArr) MarshalText() ([]byte, error) { return []byte("t"), nil }

// TestTopLevelBodyPointerMethod pins that huma writes a response body from a
// copy of the output field (huma.go Register: vo.Field(outBodyIndex).Interface()),
// which encoding/json cannot take the address of: a write method with a
// pointer receiver is not called, so the body is its kind with the null its
// value writes. Behind a pointer the method writes it.
func TestTopLevelBodyPointerMethod(t *testing.T) {
	acks := map[reflect.Type]bool{reflect.TypeFor[BodyNullPtrCodec](): true}
	api := func() humatest.TestAPI {
		_, api := humatest.New(t, NewConfig("t", "1", WithReflector(&reflector.Reflector{Marshalers: acks})))
		return api
	}
	ints := `{"items":{"format":"int64","type":"integer"},"type":["array","null"]}`
	arr := `{"items":{"format":"int64","type":"integer"},"maxItems":2,"minItems":2,"type":"array"}`
	for _, c := range []struct {
		name         string
		get          func(humatest.TestAPI) (string, string)
		schema, wire string
	}{
		{"BodyNullPtrCodec", func(a humatest.TestAPI) (string, string) { return getWire(t, a, "/s", BodyNullPtrCodec{1}) }, ints, `[1]`},
		{"nil BodyNullPtrCodec", func(a humatest.TestAPI) (string, string) { return getWire(t, a, "/n", BodyNullPtrCodec(nil)) }, ints, `null`},
		{"BodyPtrTextArr", func(a humatest.TestAPI) (string, string) { return getWire(t, a, "/a", BodyPtrTextArr{1, 2}) }, arr, `[1,2]`},
		{"CodecPB", func(a humatest.TestAPI) (string, string) { return getWire(t, a, "/b", CodecPB{1, 2}) },
			`{"contentEncoding":"base64","type":["string","null"]}`, `"AQI="`},
		{"nil CodecPB", func(a humatest.TestAPI) (string, string) { return getWire(t, a, "/bn", CodecPB(nil)) },
			`{"contentEncoding":"base64","type":["string","null"]}`, `null`},
		{"CodecPE", func(a humatest.TestAPI) (string, string) { return getWire(t, a, "/e", CodecPE(3)) }, uint8Rule, `3`},
		{"*CodecPE", func(a humatest.TestAPI) (string, string) { v := CodecPE(3); return getWire(t, a, "/pe", &v) },
			`{"type":["string","null"]}`, `"eee"`},
	} {
		schema, wire := c.get(api())
		if schema != c.schema || wire != c.wire {
			t.Errorf("%s body = %s writing %s, want %s writing %s", c.name, schema, wire, c.schema, c.wire)
		}
	}
}

// servedRequest checks body against the request schema the document serves
// for POST path and returns that schema.
func servedRequest(t *testing.T, api humatest.TestAPI, path, body string) string {
	t.Helper()
	doc := servedDoc(t, api)
	var node any = doc
	for _, k := range []string{"paths", path, "post", "requestBody", "content", "application/json", "schema"} {
		m, ok := node.(map[string]any)
		if !ok {
			t.Fatalf("served document has no %q on the way to the %s request schema", k, path)
		}
		node = m[k]
	}
	schema := schemaJSON(t, node)
	comps := map[string]apidoc.Schema{}
	all, _ := doc["components"].(map[string]any)["schemas"].(map[string]any)
	for n, s := range all {
		comps[n] = opaque(t, schemaJSON(t, s))
	}
	const root = "ServedRequest"
	comps[root] = opaque(t, schema)
	val, err := crosscheck.Compile(comps, root)
	if err != nil {
		t.Fatal(err)
	}
	if err := val.Validate([]byte(body)); err != nil {
		t.Errorf("POST %s schema %s refuses %s: %v", path, schema, body, err)
	}
	return schema
}

// TestRequestBodyPointerMethod pins that Register describes a request body as
// encoding/json reads it: huma decodes it into an addressable field, so a
// pointer-receiver method counts at its top level and in its map values, while
// the same type as a response body, which huma writes from a copy, is its kind.
func TestRequestBodyPointerMethod(t *testing.T) {
	a, h := ptrCodecAPI(t, false)
	var got CodecPE
	var gotMap map[string]CodecPE
	Register(a, humav2.Operation{OperationID: "post-e", Method: http.MethodPost, Path: "/e"},
		func(_ context.Context, in *struct{ Body CodecPE }) (*struct{}, error) {
			got = in.Body
			return nil, nil
		})
	Register(a, humav2.Operation{OperationID: "post-m", Method: http.MethodPost, Path: "/m"},
		func(_ context.Context, in *struct{ Body map[string]CodecPE }) (*struct{}, error) {
			gotMap = in.Body
			return nil, nil
		})
	registerGet(a, "/r", CodecPE(3))
	// Value receivers read and write the same form, so one type serves both.
	Register(a, humav2.Operation{OperationID: "post-v", Method: http.MethodPost, Path: "/v"},
		func(_ context.Context, in *struct{ Body CodecVE }) (*struct{ Body CodecVE }, error) {
			return &struct{ Body CodecVE }{Body: in.Body}, nil
		})

	if r := h.Post("/e", strings.NewReader(`"eee"`)); !isSuccess(r.Code) || got != 3 {
		t.Errorf(`POST /e "eee" = %d, handler saw %d, want 2xx and 3: %s`, r.Code, got, r.Body.String())
	}
	if r := h.Post("/e", strings.NewReader(`3`)); r.Code != http.StatusUnprocessableEntity {
		t.Errorf(`POST /e 3 = %d, want 422: %s`, r.Code, r.Body.String())
	}
	if r := h.Post("/m", strings.NewReader(`{"k":"eee"}`)); !isSuccess(r.Code) || gotMap["k"] != 3 {
		t.Errorf(`POST /m {"k":"eee"} = %d, handler saw %v, want 2xx and k: 3: %s`, r.Code, gotMap, r.Body.String())
	}
	if r := h.Post("/v", strings.NewReader(`"ee"`)); !isSuccess(r.Code) || r.Body.String() != `"ee"` {
		t.Errorf(`POST /v "ee" = %d writing %s, want 2xx writing "ee"`, r.Code, r.Body.String())
	}
	if s := servedRequest(t, h, "/e", `"eee"`); s != `{"type":"string"}` {
		t.Errorf("CodecPE request body = %s, want the text string", s)
	}
	if s := servedRequest(t, h, "/m", `{"k":"eee"}`); s != `{"additionalProperties":{"type":"string"},"type":["object","null"]}` {
		t.Errorf("map[string]CodecPE request body = %s, want text values", s)
	}
	if schema, wire := servedWire(t, h, "/r"); schema != uint8Rule || wire != `3` {
		t.Errorf("CodecPE response body = %s writing %s, want %s writing 3", schema, wire, uint8Rule)
	}
}

// ReqPW writes text through a pointer receiver and has no read method.
type ReqPW uint8

func (w *ReqPW) MarshalText() ([]byte, error) { return []byte(strings.Repeat("w", int(*w))), nil }

// TestRequestBodyReadMethod pins that Register describes a request body by the
// read method encoding/json calls there, not by its write method: a type that
// writes text through a pointer but has no UnmarshalText is read as its kind,
// at the top level and as a map value, and a byte slice so is read as base64.
func TestRequestBodyReadMethod(t *testing.T) {
	a, h := ptrCodecAPI(t, false)
	var got ReqPW
	var gotMap map[string]ReqPW
	var gotPB CodecPB
	Register(a, humav2.Operation{OperationID: "post-w", Method: http.MethodPost, Path: "/w"},
		func(_ context.Context, in *struct{ Body ReqPW }) (*struct{}, error) {
			got = in.Body
			return nil, nil
		})
	Register(a, humav2.Operation{OperationID: "post-wm", Method: http.MethodPost, Path: "/wm"},
		func(_ context.Context, in *struct{ Body map[string]ReqPW }) (*struct{}, error) {
			gotMap = in.Body
			return nil, nil
		})
	Register(a, humav2.Operation{OperationID: "post-pb", Method: http.MethodPost, Path: "/pb"},
		func(_ context.Context, in *struct{ Body CodecPB }) (*struct{}, error) {
			gotPB = in.Body
			return nil, nil
		})

	if r := h.Post("/w", strings.NewReader(`3`)); !isSuccess(r.Code) || got != 3 {
		t.Errorf(`POST /w 3 = %d, handler saw %d, want 2xx and 3: %s`, r.Code, got, r.Body.String())
	}
	if r := h.Post("/w", strings.NewReader(`"eee"`)); r.Code != http.StatusUnprocessableEntity {
		t.Errorf(`POST /w "eee" = %d, want 422: %s`, r.Code, r.Body.String())
	}
	if r := h.Post("/wm", strings.NewReader(`{"k":3}`)); !isSuccess(r.Code) || gotMap["k"] != 3 {
		t.Errorf(`POST /wm {"k":3} = %d, handler saw %v, want 2xx and k: 3: %s`, r.Code, gotMap, r.Body.String())
	}
	if r := h.Post("/pb", strings.NewReader(`"AQI="`)); !isSuccess(r.Code) || string(gotPB) != "\x01\x02" {
		t.Errorf(`POST /pb "AQI=" = %d, handler saw %v, want 2xx and [1 2]: %s`, r.Code, gotPB, r.Body.String())
	}
	if s := servedRequest(t, h, "/w", `3`); s != uint8Rule {
		t.Errorf("ReqPW request body = %s, want %s", s, uint8Rule)
	}
	if s := servedRequest(t, h, "/wm", `{"k":3}`); s != `{"additionalProperties":`+uint8Rule+`,"type":["object","null"]}` {
		t.Errorf("map[string]ReqPW request body = %s, want integer values", s)
	}
	if s := servedRequest(t, h, "/pb", `"AQI="`); s != byteBase64 {
		t.Errorf("CodecPB request body = %s, want %s", s, byteBase64)
	}
	if r := h.Post("/pb", strings.NewReader(`null`)); r.Code != http.StatusUnprocessableEntity {
		t.Errorf(`POST /pb null = %d, want 422: %s`, r.Code, r.Body.String())
	}
}

// docSchema is the schema the served document holds at the keys along path.
func docSchema(t *testing.T, api humatest.TestAPI, path ...string) string {
	t.Helper()
	var node any = servedDoc(t, api)
	for _, k := range path {
		m, ok := node.(map[string]any)
		if !ok {
			t.Fatalf("served document has no %q on the way along %v", k, path)
		}
		node = m[k]
	}
	return schemaJSON(t, node)
}

// TestPresetRequestSchemaKeepsResponseRule pins that a request body schema
// the operation already holds, for which huma never asks the registry, leaves
// the request rule unused, so the response body of the same type keeps the
// response rule.
func TestPresetRequestSchemaKeepsResponseRule(t *testing.T) {
	a, h := ptrCodecAPI(t, false)
	op := humav2.Operation{OperationID: "post-p", Method: http.MethodPost, Path: "/p", RequestBody: &humav2.RequestBody{
		Content: map[string]*humav2.MediaType{"application/json": {Schema: &humav2.Schema{Type: humav2.TypeString}}},
	}}
	Register(a, op, func(_ context.Context, in *struct{ Body CodecPE }) (*struct{ Body CodecPE }, error) {
		return &struct{ Body CodecPE }{Body: in.Body}, nil
	})
	if r := h.Post("/p", strings.NewReader(`"eee"`)); !isSuccess(r.Code) || r.Body.String() != `3` {
		t.Errorf(`POST /p "eee" = %d writing %s, want 2xx writing 3`, r.Code, r.Body.String())
	}
	if s := docSchema(t, h, "paths", "/p", "post", "responses", "200", "content", "application/json", "schema"); s != uint8Rule {
		t.Errorf("CodecPE response body = %s, want %s", s, uint8Rule)
	}
}

// TestRequestRuleSkipsResponseHeader pins that only the first ask for the
// request body's type takes the request rule: a response header of the same
// type, which huma asks for later under a name hint, keeps the body rule of a
// value encoding/json cannot take the address of.
func TestRequestRuleSkipsResponseHeader(t *testing.T) {
	a, h := ptrCodecAPI(t, false)
	Register(a, humav2.Operation{OperationID: "post-h", Method: http.MethodPost, Path: "/h"},
		func(_ context.Context, in *struct{ Body CodecPE }) (*struct {
			H CodecPE `header:"X-H"`
		}, error) {
			return nil, nil
		})
	if s := docSchema(t, h, "paths", "/h", "post", "requestBody", "content", "application/json", "schema"); s != `{"type":"string"}` {
		t.Errorf("CodecPE request body = %s, want the text string", s)
	}
	if s := docSchema(t, h, "paths", "/h", "post", "responses", "204", "headers", "X-H", "schema"); s != uint8Rule {
		t.Errorf("CodecPE response header = %s, want %s", s, uint8Rule)
	}
}

// servedPut sends body to PUT path, checks it against the request schema the
// document serves and the bytes answered against the response schema, and
// returns both schemas and those bytes.
func servedPut(t *testing.T, api humatest.TestAPI, path, body string) (req, resp, wire string) {
	t.Helper()
	r := api.Put(path, strings.NewReader(body))
	if !isSuccess(r.Code) {
		t.Fatalf("PUT %s %s = %d: %s", path, body, r.Code, r.Body.String())
	}
	doc := servedDoc(t, api)
	comps := map[string]apidoc.Schema{}
	all, _ := doc["components"].(map[string]any)["schemas"].(map[string]any)
	for n, s := range all {
		comps[n] = opaque(t, schemaJSON(t, s))
	}
	check := func(sample []byte, keys ...string) string {
		var node any = doc
		for _, k := range append([]string{"paths", path, "put"}, keys...) {
			m, ok := node.(map[string]any)
			if !ok {
				t.Fatalf("served document has no %q on the way along %v", k, keys)
			}
			node = m[k]
		}
		schema := schemaJSON(t, node)
		const root = "ServedPut"
		comps[root] = opaque(t, schema)
		val, err := crosscheck.Compile(comps, root)
		if err != nil {
			t.Fatal(err)
		}
		if err := val.Validate(sample); err != nil {
			t.Errorf("PUT %s schema %s at %v refuses %s: %v", path, schema, keys, sample, err)
		}
		return schema
	}
	req = check([]byte(body), "requestBody", "content", "application/json", "schema")
	resp = check(r.Body.Bytes(), "responses", "200", "content", "application/json", "schema")
	return req, resp, r.Body.String()
}

// ZLevel writes text through a value receiver and has no read method, so
// encoding/json reads it as an integer and writes it as a string.
type ZLevel int

func (l ZLevel) MarshalText() ([]byte, error) { return []byte(strings.Repeat("z", int(l))), nil }

// TestSharedBodyServesBothForms pins that one non-struct type as both the
// request and the response body of an operation is described in each
// direction by what encoding/json does there: huma stores the two schemas
// apart, so the request schema is the form read into an addressable field and
// the response schema the form written from a copy. The request rule ends
// with the registration: a body registered through humav2.Register afterwards
// keeps the non-addressable rule.
func TestSharedBodyServesBothForms(t *testing.T) {
	a, h := ptrCodecAPI(t, false)
	var pe CodecPE
	var mpe map[string]CodecPE
	var z ZLevel
	Register(a, humav2.Operation{OperationID: "put-e", Method: http.MethodPut, Path: "/e"},
		func(_ context.Context, in *struct{ Body CodecPE }) (*struct{ Body CodecPE }, error) {
			pe = in.Body
			return &struct{ Body CodecPE }{Body: in.Body}, nil
		})
	Register(a, humav2.Operation{OperationID: "put-m", Method: http.MethodPut, Path: "/m"},
		func(_ context.Context, in *struct{ Body map[string]CodecPE }) (*struct{ Body map[string]CodecPE }, error) {
			mpe = in.Body
			return &struct{ Body map[string]CodecPE }{Body: in.Body}, nil
		})
	Register(a, humav2.Operation{OperationID: "put-z", Method: http.MethodPut, Path: "/z"},
		func(_ context.Context, in *struct{ Body ZLevel }) (*struct{ Body ZLevel }, error) {
			z = in.Body
			return &struct{ Body ZLevel }{Body: in.Body}, nil
		})
	humav2.Register(h, humav2.Operation{OperationID: "post-d", Method: http.MethodPost, Path: "/d"},
		func(context.Context, *struct{ Body CodecPE }) (*struct{}, error) { return nil, nil })

	for _, c := range []struct{ path, body, req, resp, wire string }{
		{"/e", `"eee"`, `{"type":"string"}`, uint8Rule, `3`},
		{"/m", `{"k":"eee"}`, `{"additionalProperties":{"type":"string"},"type":["object","null"]}`,
			`{"additionalProperties":` + uint8Rule + `,"type":["object","null"]}`, `{"k":3}`},
		{"/z", `2`, int64Rule, `{"type":"string"}`, `"zz"`},
	} {
		req, resp, wire := servedPut(t, h, c.path, c.body)
		if req != c.req || resp != c.resp || wire != c.wire {
			t.Errorf("PUT %s %s: request %s, response %s writing %s; want request %s, response %s writing %s",
				c.path, c.body, req, resp, wire, c.req, c.resp, c.wire)
		}
	}
	if pe != 3 || mpe["k"] != 3 || z != 2 {
		t.Errorf("handlers saw %d, %v, %d; want 3, k: 3, 2", pe, mpe, z)
	}
	if s := servedRequest(t, h, "/d", `3`); s != uint8Rule {
		t.Errorf("CodecPE request body through humav2.Register = %s, want %s", s, uint8Rule)
	}
}

// BodyPtrTextObj writes text only through a pointer receiver; BodyPtrJSONRT
// and BodyPtrTextRT read and write only through pointer receivers.
type (
	BodyPtrTextObj struct{ X int }
	BodyPtrJSONRT  struct{ X int }
	BodyPtrTextRT  struct{ X int }
	// BodyPtrTextList is a slice huma describes through SchemaTransformer,
	// asking for its elements without a position.
	BodyPtrTextList []BodyPtrTextObj
)

func (*BodyPtrTextObj) MarshalText() ([]byte, error) { return []byte("t"), nil }
func (*BodyPtrJSONRT) MarshalJSON() ([]byte, error)  { return []byte(`"j"`), nil }
func (r *BodyPtrJSONRT) UnmarshalJSON(b []byte) error {
	type plain BodyPtrJSONRT
	return json.Unmarshal(b, (*plain)(r))
}
func (*BodyPtrTextRT) MarshalText() ([]byte, error) { return []byte("t"), nil }
func (r *BodyPtrTextRT) UnmarshalText(b []byte) error {
	r.X = len(b)
	return nil
}
func (BodyPtrTextList) TransformSchema(_ humav2.Registry, s *humav2.Schema) *humav2.Schema { return s }

// ptrCodecAPI is a bridge API attached to a test router whose reflector
// acknowledges the pointer-codec body types, or none.
func ptrCodecAPI(t *testing.T, ack bool) (*API, humatest.TestAPI) {
	t.Helper()
	acks := map[reflect.Type]bool{}
	if ack {
		for _, typ := range []reflect.Type{reflect.TypeFor[BodyPtrTextObj](), reflect.TypeFor[BodyPtrJSONRT](), reflect.TypeFor[BodyPtrTextRT]()} {
			acks[typ] = true
		}
	}
	a := New(inputsGraph(t), include.DefaultOptions, "t", "1", WithConfig(WithReflector(&reflector.Reflector{Marshalers: acks})))
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	return a, h
}

// registerGet registers GET path through the bridge's Register, answering v.
func registerGet[B any](a *API, path string, v B) {
	Register(a, humav2.Operation{OperationID: "get" + strings.ReplaceAll(path, "/", "-"), Method: http.MethodGet, Path: path},
		func(context.Context, *struct{}) (*struct{ Body B }, error) { return &struct{ Body B }{Body: v}, nil })
}

// TestByValueStructPointerWriterPanics pins that the bridge's Register refuses
// a response body holding by value a struct whose write method needs a
// pointer, directly, as a map value or as an array element, whether or not
// the reflector acknowledges it: huma marshals a copy of the body, so
// encoding/json writes the fields, not the text its schema describes. A
// request body is decoded into an addressable field and registers; behind a
// pointer the response is the text, and a SchemaTransformer slice, whose
// elements huma asks for without a position, is not refused.
func TestByValueStructPointerWriterPanics(t *testing.T) {
	v := BodyPtrTextObj{X: 1}
	for _, c := range []struct {
		v    any
		want string
	}{{v, `{"X":1}`}, {map[string]BodyPtrTextObj{"a": v}, `{"a":{"X":1}}`}, {[1]BodyPtrTextObj{v}, `[{"X":1}]`}, {&v, `"t"`}} {
		if b, err := json.Marshal(c.v); err != nil || string(b) != c.want {
			t.Errorf("encoding/json writes %s, %v for %T, want %s", b, err, c.v, c.want)
		}
	}
	const (
		array  = "hold it through a pointer in the body ([N]*BodyPtrTextObj), which the reflector describes"
		held   = "adapters/huma: huma.BodyPtrTextObj is held by value in the response body "
		direct = "declare the field as Body *BodyPtrTextObj, which the reflector describes once Reflector.Marshalers acknowledges BodyPtrTextObj, " +
			"or give the method a value receiver (a value-receiver MarshalJSON still needs that acknowledgement)"
		nested = "hold it through a pointer in the body (map[K]*BodyPtrTextObj, [N]*BodyPtrTextObj), or make the body a named struct type holding the map"
	)
	for _, ack := range []bool{false, true} {
		a, _ := ptrCodecAPI(t, ack)
		assertPanicsWith(t, held+"huma.BodyPtrTextObj", func() { registerGet(a, "/b", v) })
		assertPanicsWith(t, direct, func() { registerGet(a, "/b2", v) })
		assertPanicsWith(t, nested, func() { registerGet(a, "/m", map[string]BodyPtrTextObj{"a": v}) })
		assertPanicsWith(t, held+"[1]huma.BodyPtrTextObj", func() { registerGet(a, "/a", [1]BodyPtrTextObj{v}) })
		assertPanicsWith(t, array, func() { registerGet(a, "/a2", [1]BodyPtrTextObj{v}) })
		assertPanicsWith(t, "huma.BodyPtrJSONRT is held by value", func() { registerGet(a, "/j", BodyPtrJSONRT{}) })
		assertPanicsWith(t, "huma.BodyPtrTextRT is held by value", func() { registerGet(a, "/r", BodyPtrTextRT{}) })
	}

	a, h := ptrCodecAPI(t, true)
	func() {
		defer func() {
			if msg := fmt.Sprint(recover()); strings.Contains(msg, "named struct type") {
				t.Errorf("the array body panic offers a named holder: %s", msg)
			}
		}()
		registerGet(a, "/a3", [1]BodyPtrTextObj{v})
	}()
	var gotJ BodyPtrJSONRT
	var gotT BodyPtrTextRT
	Register(a, humav2.Operation{OperationID: "post-j", Method: http.MethodPost, Path: "/j"},
		func(_ context.Context, in *struct{ Body BodyPtrJSONRT }) (*struct{}, error) {
			gotJ = in.Body
			return nil, nil
		})
	Register(a, humav2.Operation{OperationID: "post-t", Method: http.MethodPost, Path: "/t"},
		func(_ context.Context, in *struct{ Body BodyPtrTextRT }) (*struct{}, error) {
			gotT = in.Body
			return nil, nil
		})
	if r := h.Post("/j", strings.NewReader(`{"X":2}`)); !isSuccess(r.Code) || gotJ.X != 2 {
		t.Errorf(`POST /j {"X":2} = %d, handler saw %v: %s`, r.Code, gotJ, r.Body.String())
	}
	if r := h.Post("/t", strings.NewReader(`"abc"`)); !isSuccess(r.Code) || gotT.X != 3 {
		t.Errorf(`POST /t "abc" = %d, handler saw %v: %s`, r.Code, gotT, r.Body.String())
	}

	registerGet(a, "/p", &v)
	schema, wire := servedWire(t, h, "/p")
	comp := schemaJSON(t, servedDoc(t, h)["components"].(map[string]any)["schemas"].(map[string]any)["BodyPtrTextObj"])
	if schema != `{"$ref":"#/components/schemas/BodyPtrTextObj"}` || comp != `{"type":"string"}` || wire != `"t"` {
		t.Errorf("*BodyPtrTextObj body = %s (component %s) writing %s, want the text string", schema, comp, wire)
	}
	// huma serves the document it rendered first, so this is a fresh API.
	a, h = ptrCodecAPI(t, true)
	registerGet(a, "/x", BodyPtrTextList{v})
	if _, wire := servedWire(t, h, "/x"); wire != `["t"]` {
		t.Errorf("BodyPtrTextList body writes %s, want [\"t\"]", wire)
	}
}

// TestResponseBodyCheckWalksPointersAndSlices pins that the response-body
// check follows pointers and slices, whose elements are addressable, to the
// map values and by-value array elements that are not: a pointer-writer struct
// reached there is refused, while one reached addressably registers and is
// served as the text encoding/json writes.
func TestResponseBodyCheckWalksPointersAndSlices(t *testing.T) {
	v := BodyPtrTextObj{X: 1}
	m := map[string]BodyPtrTextObj{"k": v}
	for _, c := range []struct {
		v    any
		want string
	}{
		{&m, `{"k":{"X":1}}`}, {[]map[string]BodyPtrTextObj{m}, `[{"k":{"X":1}}]`}, {&[1]BodyPtrTextObj{v}, `["t"]`},
		{[]BodyPtrTextObj{v}, `["t"]`}, {map[string]*BodyPtrTextObj{"k": &v}, `{"k":"t"}`}, {[][1]BodyPtrTextObj{{v}}, `[["t"]]`},
	} {
		if b, err := json.Marshal(c.v); err != nil || string(b) != c.want {
			t.Errorf("encoding/json writes %s, %v for %T, want %s", b, err, c.v, c.want)
		}
	}
	const (
		held   = "adapters/huma: huma.BodyPtrTextObj is held by value in the response body "
		nested = "hold it through a pointer in the body (map[K]*BodyPtrTextObj, [N]*BodyPtrTextObj), or make the body a named struct type holding the map"
	)
	for _, ack := range []bool{false, true} {
		a, _ := ptrCodecAPI(t, ack)
		assertPanicsWith(t, held+"*map[string]huma.BodyPtrTextObj", func() { registerGet(a, "/pm", &m) })
		assertPanicsWith(t, nested, func() { registerGet(a, "/pm2", &m) })
		assertPanicsWith(t, held+"[]map[string]huma.BodyPtrTextObj", func() { registerGet(a, "/sm", []map[string]BodyPtrTextObj{m}) })
		assertPanicsWith(t, held+"*[]map[string]huma.BodyPtrTextObj", func() { registerGet(a, "/psm", &[]map[string]BodyPtrTextObj{m}) })
		assertPanicsWith(t, held+"[]map[string][1]huma.BodyPtrTextObj", func() { registerGet(a, "/sma", []map[string][1]BodyPtrTextObj{{"k": {v}}}) })
	}
	for _, c := range []struct {
		path string
		reg  func(*API, string)
		want string
	}{
		{"/s", func(a *API, p string) { registerGet(a, p, []BodyPtrTextObj{v}) }, `["t"]`},
		{"/pa", func(a *API, p string) { registerGet(a, p, &[1]BodyPtrTextObj{v}) }, `["t"]`},
		{"/sa", func(a *API, p string) { registerGet(a, p, [][1]BodyPtrTextObj{{v}}) }, `[["t"]]`},
		{"/mp", func(a *API, p string) { registerGet(a, p, map[string]*BodyPtrTextObj{"k": &v}) }, `{"k":"t"}`},
	} {
		// huma serves the document it rendered first, so each is a fresh API.
		a, h := ptrCodecAPI(t, true)
		c.reg(a, c.path)
		if _, wire := servedWire(t, h, c.path); wire != c.want {
			t.Errorf("%s body writes %s, want %s", c.path, wire, c.want)
		}
	}
}

// BodyValJSON and BodyValText write through value receivers; BodyPtrTextHold
// is a named body holding pointer-text map values.
type (
	BodyValJSON     struct{ X int }
	BodyValText     struct{ X int }
	BodyPtrTextHold struct {
		V map[string]BodyPtrTextObj `json:"v"`
	}
)

func (BodyValJSON) MarshalJSON() ([]byte, error) { return []byte(`"v"`), nil }
func (BodyValText) MarshalText() ([]byte, error) { return []byte("v"), nil }

// writerFixAPI is ptrCodecAPI with BodyValJSON acknowledged too, and the JSON
// writers' components describing their method's string, as a Set delta would.
func writerFixAPI(t *testing.T) (*API, humatest.TestAPI) {
	t.Helper()
	acks := map[reflect.Type]bool{reflect.TypeFor[BodyPtrTextObj](): true, reflect.TypeFor[BodyPtrJSONRT](): true, reflect.TypeFor[BodyValJSON](): true}
	a := New(inputsGraph(t), include.DefaultOptions, "t", "1", WithConfig(WithReflector(&reflector.Reflector{Marshalers: acks})))
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	c := a.huma.OpenAPI().Components.Schemas.(*Registry).Components()
	for _, typ := range []reflect.Type{reflect.TypeFor[BodyPtrJSONRT](), reflect.TypeFor[BodyValJSON]()} {
		c.Add(typ.Name(), apidoc.RawFragment(map[string]any{"type": "string"}))
		c.RegisterType(typ, typ.Name())
	}
	return a, h
}

// TestResponseBodyPanicFixesByWriter pins that the response-body panic offers
// a named struct holding the map only for a pointer text writer: the reflector
// describes such a map value from its fields, while it describes a JSON writer's
// map value by the component every reach shares, which describes the method's
// bytes. Each fix offered is served with a schema the wire validates against.
func TestResponseBodyPanicFixesByWriter(t *testing.T) {
	const (
		holder  = "or make the body a named struct type holding the map"
		jsonFix = "hold it through a pointer in the body (map[K]*BodyPtrJSONRT, [N]*BodyPtrJSONRT), which the reflector describes"
	)
	for _, ack := range []bool{false, true} {
		a, _ := ptrCodecAPI(t, ack)
		assertPanicsWith(t, holder, func() { registerGet(a, "/t", map[string]BodyPtrTextObj{"k": {}}) })
		assertPanicsWith(t, jsonFix, func() { registerGet(a, "/j", map[string]BodyPtrJSONRT{"k": {}}) })
		func() {
			defer func() {
				if msg := fmt.Sprint(recover()); strings.Contains(msg, "named struct type") {
					t.Errorf("the pointer JSON writer's map body panic offers a named holder: %s", msg)
				}
			}()
			registerGet(a, "/j2", map[string]BodyPtrJSONRT{"k": {}})
		}()
	}
	text, jsonW := BodyPtrTextObj{X: 1}, BodyPtrJSONRT{X: 1}
	for _, c := range []struct {
		path string
		reg  func(*API, string)
		want string
	}{
		{"/tp", func(a *API, p string) { registerGet(a, p, &text) }, `"t"`},
		{"/tm", func(a *API, p string) { registerGet(a, p, map[string]*BodyPtrTextObj{"k": &text}) }, `{"k":"t"}`},
		{"/ta", func(a *API, p string) { registerGet(a, p, [1]*BodyPtrTextObj{&text}) }, `["t"]`},
		{"/th", func(a *API, p string) { registerGet(a, p, BodyPtrTextHold{V: map[string]BodyPtrTextObj{"k": text}}) }, `{"v":{"k":{"X":1}}}`},
		{"/tv", func(a *API, p string) { registerGet(a, p, map[string]BodyValText{"k": {}}) }, `{"k":"v"}`},
		{"/jp", func(a *API, p string) { registerGet(a, p, &jsonW) }, `"j"`},
		{"/jm", func(a *API, p string) { registerGet(a, p, map[string]*BodyPtrJSONRT{"k": &jsonW}) }, `{"k":"j"}`},
		{"/ja", func(a *API, p string) { registerGet(a, p, [1]*BodyPtrJSONRT{&jsonW}) }, `["j"]`},
		{"/jv", func(a *API, p string) { registerGet(a, p, map[string]BodyValJSON{"k": {}}) }, `{"k":"v"}`},
	} {
		// huma serves the document it rendered first, so each is a fresh API.
		a, h := writerFixAPI(t)
		c.reg(a, c.path)
		if _, wire := servedWire(t, h, c.path); wire != c.want {
			t.Errorf("%s body writes %s, want %s", c.path, wire, c.want)
		}
	}
}

// BodyCycleL and BodyCycleM hold themselves as their own element.
type (
	BodyCycleL []BodyCycleL
	BodyCycleM map[string]BodyCycleM
)

// TestResponseBodyCheckStopsOnACycle pins that the response-body check
// returns on a body type that holds itself through a slice or a map.
func TestResponseBodyCheckStopsOnACycle(t *testing.T) {
	a, _ := ptrCodecAPI(t, false)
	b := a.huma.OpenAPI().Components.Schemas.(*Registry)
	for _, out := range []reflect.Type{reflect.TypeFor[struct{ Body BodyCycleL }](), reflect.TypeFor[struct{ Body BodyCycleM }]()} {
		done := make(chan struct{})
		go func() {
			defer close(done)
			b.checkResponseBody(out)
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("checkResponseBody(%v) does not return", out)
		}
	}
}

// TestByValueUnnamedStructPanicNamesIt pins that the response-body panic
// spells an unnamed struct out where it names the type to declare and to
// acknowledge, rather than leaving the name empty.
func TestByValueUnnamedStructPanicNamesIt(t *testing.T) {
	type unnamed = struct{ BodyPtrTextObj }
	const spelled = "struct { huma.BodyPtrTextObj }"
	for _, c := range []struct {
		reg  func(*API)
		want string
	}{
		{func(a *API) { registerGet(a, "/u", unnamed{}) }, "declare the field as Body *" + spelled + ", "},
		{func(a *API) { registerGet(a, "/um", map[string]unnamed{}) }, "(map[K]*" + spelled + ", [N]*" + spelled + ")"},
	} {
		a, _ := ptrCodecAPI(t, true)
		func() {
			defer func() {
				msg := fmt.Sprint(recover())
				if !strings.Contains(msg, c.want) || !strings.Contains(msg, "acknowledges "+spelled+", ") ||
					strings.Contains(msg, "*,") || strings.Contains(msg, "acknowledges ,") {
					t.Errorf("panic = %q, want it to name %s", msg, spelled)
				}
			}()
			c.reg(a)
		}()
	}
}

// BodyTagsMap, BodyTagsArr and BodyTagsSlice hold a pointer-writer struct by
// value but write themselves whole through a value MarshalJSON, so
// encoding/json never reaches their elements.
type (
	BodyTagsMap   map[string]BodyPtrTextObj
	BodyTagsArr   [1]BodyPtrTextObj
	BodyTagsSlice []map[string]BodyPtrTextObj
)

func (BodyTagsMap) MarshalJSON() ([]byte, error)   { return []byte(`{"a":"t"}`), nil }
func (BodyTagsArr) MarshalJSON() ([]byte, error)   { return []byte(`["t"]`), nil }
func (BodyTagsSlice) MarshalJSON() ([]byte, error) { return []byte(`[{"a":"t"}]`), nil }

// TestSelfWritingContainerBodyRegisters pins that the response-body check
// stops at a map, an array or a slice that encoding/json writes through a
// value write method, whose elements it never reaches, and that the served
// schema admits the bytes written.
func TestSelfWritingContainerBodyRegisters(t *testing.T) {
	acks := map[reflect.Type]bool{
		reflect.TypeFor[BodyPtrTextObj](): true, reflect.TypeFor[BodyTagsMap](): true, reflect.TypeFor[BodyTagsArr](): true,
		reflect.TypeFor[BodyTagsSlice](): true,
	}
	for _, c := range []struct {
		name string
		reg  func(*API)
		want string
	}{
		{"map", func(a *API) { registerGet(a, "/c", BodyTagsMap{"a": {X: 1}}) }, `{"a":"t"}`},
		{"array", func(a *API) { registerGet(a, "/c", BodyTagsArr{{X: 1}}) }, `["t"]`},
		{"slice", func(a *API) { registerGet(a, "/c", BodyTagsSlice{{"a": {X: 1}}}) }, `[{"a":"t"}]`},
	} {
		a := New(inputsGraph(t), include.DefaultOptions, "t", "1", WithConfig(WithReflector(&reflector.Reflector{Marshalers: acks})))
		_, h := humatest.New(t, a.Config())
		a.Attach(h)
		c.reg(a)
		if _, wire := servedWire(t, h, "/c"); wire != c.want {
			t.Errorf("%s body writes %s, want %s", c.name, wire, c.want)
		}
	}
}
