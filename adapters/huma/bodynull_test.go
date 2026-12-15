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
// its nulls, at every depth, are the reflector's for a B field.
func checkBodyNull[B any](t *testing.T, wantSchema, wantShape string) {
	t.Helper()
	_, api := humatest.New(t, NewConfig("t", "1"))
	got := putBody[B](t, api, "/b")
	if got != wantSchema {
		t.Errorf("%v body schema = %s, want %s", reflect.TypeFor[B](), got, wantSchema)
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
		})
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
	for _, c := range []struct {
		path, body string
		ok         bool
	}{
		{"/lists", `[null,["x"]]`, true},
		{"/lists", `null`, true},
		{"/map", `{"a":null,"b":[1]}`, true},
		{"/subs", `[null]`, false},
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
