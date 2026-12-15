package huma

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/apidoc"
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
// wantShape is empty.
func checkBodyNull[B any](t *testing.T, wantSchema, wantShape string) {
	t.Helper()
	_, api := humatest.New(t, NewConfig("t", "1"))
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
