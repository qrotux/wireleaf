package huma

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/include"
	"github.com/qrotux/wireleaf/reflector"
)

// Containers with a write method of their own: J through a value receiver,
// PJ through a pointer receiver, both writing bytes of their Go shape that
// differ from the value, and T a value-receiver MarshalText.
type (
	CodecListJ  []int
	CodecListPJ []int
	CodecListT  []int
	CodecArrJ   [2]int
	CodecArrPJ  [2]int
	CodecArrT   [2]int
	CodecMapJ   map[string]int
	CodecMapPJ  map[string]int
	CodecMapT   map[string]int
)

func (CodecListJ) MarshalJSON() ([]byte, error)   { return []byte(`[9]`), nil }
func (*CodecListPJ) MarshalJSON() ([]byte, error) { return []byte(`[9]`), nil }
func (CodecListT) MarshalText() ([]byte, error)   { return []byte("t"), nil }
func (CodecArrJ) MarshalJSON() ([]byte, error)    { return []byte(`[9,9]`), nil }
func (*CodecArrPJ) MarshalJSON() ([]byte, error)  { return []byte(`[9,9]`), nil }
func (CodecArrT) MarshalText() ([]byte, error)    { return []byte("t"), nil }
func (CodecMapJ) MarshalJSON() ([]byte, error)    { return []byte(`{"j":9}`), nil }
func (*CodecMapPJ) MarshalJSON() ([]byte, error)  { return []byte(`{"j":9}`), nil }
func (CodecMapT) MarshalText() ([]byte, error)    { return []byte("t"), nil }

var codecContainerAcks = []reflect.Type{
	reflect.TypeFor[CodecListJ](), reflect.TypeFor[CodecListPJ](),
	reflect.TypeFor[CodecArrJ](), reflect.TypeFor[CodecArrPJ](),
	reflect.TypeFor[CodecMapJ](), reflect.TypeFor[CodecMapPJ](),
}

// codecContainerAPI is a bridge API attached to a test router whose reflector
// acknowledges acks.
func codecContainerAPI(t *testing.T, acks ...reflect.Type) (*API, humatest.TestAPI) {
	t.Helper()
	m := map[reflect.Type]bool{}
	for _, a := range acks {
		m[a] = true
	}
	a := New(inputsGraph(t), include.DefaultOptions, "t", "1", WithConfig(WithReflector(&reflector.Reflector{Marshalers: m})))
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	return a, h
}

// getCodecContainer registers GET path answering v through the bridge's
// Register and returns servedWire's answer.
func getCodecContainer[B any](t *testing.T, path string, v B, acks ...reflect.Type) (schema, wire string) {
	t.Helper()
	a, h := codecContainerAPI(t, acks...)
	registerGet(a, path, v)
	return servedWire(t, h, path)
}

// postCodecContainer registers POST path through the bridge's Register,
// checks body against the served request schema, posts it and returns the
// schema and what the handler saw.
func postCodecContainer[B any](t *testing.T, path, body string) (string, B) {
	t.Helper()
	a, h := codecContainerAPI(t)
	var got B
	Register(a, humav2.Operation{OperationID: "post" + strings.ReplaceAll(path, "/", "-"), Method: http.MethodPost, Path: path},
		func(_ context.Context, in *struct{ Body B }) (*struct{}, error) {
			got = in.Body
			return nil, nil
		})
	schema := servedRequest(t, h, path, body)
	if r := h.Post(path, strings.NewReader(body)); !isSuccess(r.Code) {
		t.Errorf("POST %s %s = %d: %s", path, body, r.Code, r.Body.String())
	}
	return schema, got
}

// TestCodecContainerBody pins that a slice, array or map with its own write
// method is described as encoding/json writes it at each position of a
// response: a JSON writer visible there is checked by the reflector, refused
// unless acknowledged and then described by its Go shape, a visible text
// writer is the string it writes, and neither admits null by value; a
// pointer-receiver writer counts only where the value is addressable, and
// elsewhere the container is its Go shape with the null rule. A request body
// with no read method is read as its kind whatever it writes, null included.
func TestCodecContainerBody(t *testing.T) {
	const (
		list    = `{"items":` + int64Rule + `,"type":"array"}`
		listNul = `{"items":` + int64Rule + `,"type":["array","null"]}`
		arr     = `{"items":` + int64Rule + `,"maxItems":2,"minItems":2,"type":"array"}`
		arrNul  = `{"items":` + int64Rule + `,"maxItems":2,"minItems":2,"type":["array","null"]}`
		obj     = `{"additionalProperties":` + int64Rule + `,"type":"object"}`
		objNul  = `{"additionalProperties":` + int64Rule + `,"type":["object","null"]}`
		str     = `{"type":"string"}`
	)
	acks := codecContainerAcks
	for _, c := range []struct {
		name         string
		get          func(*testing.T) (string, string)
		schema, wire string
	}{
		{"[]int value MarshalJSON", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecListJ{1, 2}, acks...) }, list, `[9]`},
		{"[]int value MarshalJSON nil", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecListJ(nil), acks...) }, list, `[9]`},
		{"*[]int value MarshalJSON", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", &CodecListJ{1}, acks...) }, listNul, `[9]`},
		{"[]int pointer MarshalJSON", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecListPJ{1, 2}) }, listNul, `[1,2]`},
		{"[]int MarshalText", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecListT{1, 2}) }, str, `"t"`},
		{"[]int MarshalText nil", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecListT(nil)) }, str, `"t"`},
		{"*[]int MarshalText", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", (*CodecListT)(nil)) }, `{"type":["string","null"]}`, `null`},
		{"[2]int value MarshalJSON", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecArrJ{1, 2}, acks...) }, arr, `[9,9]`},
		{"[2]int pointer MarshalJSON", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecArrPJ{1, 2}) }, arr, `[1,2]`},
		{"[2]int MarshalText", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecArrT{1, 2}) }, str, `"t"`},
		{"map value MarshalJSON", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecMapJ{"a": 1}, acks...) }, obj, `{"j":9}`},
		{"map pointer MarshalJSON", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecMapPJ{"a": 1}) }, objNul, `{"a":1}`},
		{"map MarshalText", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecMapT{"a": 1}) }, str, `"t"`},

		{"slice of []int value MarshalJSON", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", []CodecListJ{{1}}, acks...)
		}, `{"items":` + list + `,"type":["array","null"]}`, `[[9]]`},
		{"slice of []int pointer MarshalJSON", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", []CodecListPJ{{1}}, acks...)
		}, `{"items":` + list + `,"type":["array","null"]}`, `[[9]]`},
		{"slice of []int MarshalText", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", []CodecListT{{1}})
		}, `{"items":` + str + `,"type":["array","null"]}`, `["t"]`},
		{"slice of [2]int value MarshalJSON", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", []CodecArrJ{{1, 2}}, acks...)
		}, `{"items":` + arr + `,"type":["array","null"]}`, `[[9,9]]`},
		{"slice of [2]int pointer MarshalJSON", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", []CodecArrPJ{{1, 2}}, acks...)
		}, `{"items":` + arr + `,"type":["array","null"]}`, `[[9,9]]`},
		{"slice of [2]int MarshalText", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", []CodecArrT{{1, 2}})
		}, `{"items":` + str + `,"type":["array","null"]}`, `["t"]`},
		{"slice of map value MarshalJSON", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", []CodecMapJ{{"a": 1}}, acks...)
		}, `{"items":` + obj + `,"type":["array","null"]}`, `[{"j":9}]`},
		{"slice of map pointer MarshalJSON", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", []CodecMapPJ{{"a": 1}}, acks...)
		}, `{"items":` + obj + `,"type":["array","null"]}`, `[{"j":9}]`},
		{"slice of map MarshalText", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", []CodecMapT{{"a": 1}})
		}, `{"items":` + str + `,"type":["array","null"]}`, `["t"]`},

		{"map of []int value MarshalJSON", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecListJ{"k": {1}}, acks...)
		}, `{"additionalProperties":` + list + `,"type":["object","null"]}`, `{"k":[9]}`},
		{"map of []int pointer MarshalJSON", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecListPJ{"k": {1, 2}})
		}, `{"additionalProperties":` + listNul + `,"type":["object","null"]}`, `{"k":[1,2]}`},
		{"map of []int MarshalText", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecListT{"k": {1}})
		}, `{"additionalProperties":` + str + `,"type":["object","null"]}`, `{"k":"t"}`},
		{"map of [2]int value MarshalJSON", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecArrJ{"k": {1, 2}}, acks...)
		}, `{"additionalProperties":` + arr + `,"type":["object","null"]}`, `{"k":[9,9]}`},
		{"map of [2]int pointer MarshalJSON", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecArrPJ{"k": {1, 2}})
		}, `{"additionalProperties":` + arr + `,"type":["object","null"]}`, `{"k":[1,2]}`},
		{"map of [2]int MarshalText", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecArrT{"k": {1, 2}})
		}, `{"additionalProperties":` + str + `,"type":["object","null"]}`, `{"k":"t"}`},
		{"map of map value MarshalJSON", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecMapJ{"k": {"a": 1}}, acks...)
		}, `{"additionalProperties":` + obj + `,"type":["object","null"]}`, `{"k":{"j":9}}`},
		{"map of map pointer MarshalJSON", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecMapPJ{"k": {"a": 1}})
		}, `{"additionalProperties":` + objNul + `,"type":["object","null"]}`, `{"k":{"a":1}}`},
		{"map of map MarshalText", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecMapT{"k": {"a": 1}})
		}, `{"additionalProperties":` + str + `,"type":["object","null"]}`, `{"k":"t"}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if schema, wire := c.get(t); schema != c.schema || wire != c.wire {
				t.Errorf("schema %s writing %s, want %s writing %s", schema, wire, c.schema, c.wire)
			}
		})
	}

	if s, got := postCodecContainer[CodecListJ](t, "/l", `[1,2]`); s != listNul || !reflect.DeepEqual(got, CodecListJ{1, 2}) {
		t.Errorf("CodecListJ request = %s reading %v, want %s reading [1 2]", s, got, listNul)
	}
	if s, got := postCodecContainer[CodecListPJ](t, "/lp", `[1,2]`); s != listNul || !reflect.DeepEqual(got, CodecListPJ{1, 2}) {
		t.Errorf("CodecListPJ request = %s reading %v, want %s reading [1 2]", s, got, listNul)
	}
	if s, got := postCodecContainer[CodecListT](t, "/lt", `[1,2]`); s != listNul || !reflect.DeepEqual(got, CodecListT{1, 2}) {
		t.Errorf("CodecListT request = %s reading %v, want %s reading [1 2]", s, got, listNul)
	}
	if s, got := postCodecContainer[CodecArrJ](t, "/a", `[1,2]`); s != arrNul || got != (CodecArrJ{1, 2}) {
		t.Errorf("CodecArrJ request = %s reading %v, want %s reading [1 2]", s, got, arrNul)
	}
	if s, got := postCodecContainer[CodecArrPJ](t, "/ap", `[1,2]`); s != arrNul || got != (CodecArrPJ{1, 2}) {
		t.Errorf("CodecArrPJ request = %s reading %v, want %s reading [1 2]", s, got, arrNul)
	}
	if s, got := postCodecContainer[CodecArrT](t, "/at", `[1,2]`); s != arrNul || got != (CodecArrT{1, 2}) {
		t.Errorf("CodecArrT request = %s reading %v, want %s reading [1 2]", s, got, arrNul)
	}
	if s, got := postCodecContainer[CodecMapJ](t, "/m", `{"a":1}`); s != objNul || got["a"] != 1 {
		t.Errorf("CodecMapJ request = %s reading %v, want %s reading a: 1", s, got, objNul)
	}
	if s, got := postCodecContainer[CodecMapPJ](t, "/mp", `{"a":1}`); s != objNul || got["a"] != 1 {
		t.Errorf("CodecMapPJ request = %s reading %v, want %s reading a: 1", s, got, objNul)
	}
	if s, got := postCodecContainer[CodecMapT](t, "/mt", `{"a":1}`); s != objNul || got["a"] != 1 {
		t.Errorf("CodecMapT request = %s reading %v, want %s reading a: 1", s, got, objNul)
	}
}

// TestCodecContainerUnacknowledged pins that a JSON writer visible at a
// container's position is refused with the reflector's error unless
// acknowledged, and that a pointer-receiver one is not checked where
// encoding/json cannot call it.
func TestCodecContainerUnacknowledged(t *testing.T) {
	const want = "unacknowledged marshalers"
	for name, register := range map[string]func(*API){
		"[]int top":       func(a *API) { registerGet(a, "/r", CodecListJ{}) },
		"[2]int top":      func(a *API) { registerGet(a, "/r", CodecArrJ{}) },
		"map top":         func(a *API) { registerGet(a, "/r", CodecMapJ{}) },
		"[]int map value": func(a *API) { registerGet(a, "/r", map[string]CodecListJ{}) },
		"pointer element": func(a *API) { registerGet(a, "/r", []CodecListPJ{}) },
		"pointer array":   func(a *API) { registerGet(a, "/r", []CodecArrPJ{}) },
		"pointer map":     func(a *API) { registerGet(a, "/r", []CodecMapPJ{}) },
		"behind pointer":  func(a *API) { registerGet(a, "/r", &CodecListPJ{}) },
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := codecContainerAPI(t)
			assertPanicsWith(t, want, func() { register(a) })
		})
	}
	a, _ := codecContainerAPI(t)
	registerGet(a, "/l", CodecListPJ{})
	registerGet(a, "/a", CodecArrPJ{})
	registerGet(a, "/m", map[string]CodecMapPJ{})
}

// Types read through a pointer-receiver UnmarshalText with no write method,
// and CodecListPT, which also writes text through a pointer receiver.
type (
	CodecIntU   int
	CodecListU  []int
	CodecArrU   [2]int
	CodecMapU   map[string]int
	CodecListPT []int
)

func (*CodecIntU) UnmarshalText([]byte) error     { return nil }
func (*CodecListU) UnmarshalText([]byte) error    { return nil }
func (*CodecArrU) UnmarshalText([]byte) error     { return nil }
func (*CodecMapU) UnmarshalText([]byte) error     { return nil }
func (*CodecListPT) MarshalText() ([]byte, error) { return []byte("t"), nil }
func (*CodecListPT) UnmarshalText([]byte) error   { return nil }

// TestResponseTextUnmarshalerIsItsKind pins that in the response body of an
// operation Register registers a type whose UnmarshalText is its only codec,
// or whose writer encoding/json cannot call there, is described as the kind
// encoding/json writes, with the element and null rules, not as huma's string
// for UnmarshalText. A request body keeps the string UnmarshalText reads, and
// a body registered through humav2.Register directly, whose side the bridge
// cannot tell, keeps huma's string.
func TestResponseTextUnmarshalerIsItsKind(t *testing.T) {
	const (
		list    = `{"items":` + int64Rule + `,"type":["array","null"]}`
		arr     = `{"items":` + int64Rule + `,"maxItems":2,"minItems":2,"type":"array"}`
		obj     = `{"additionalProperties":` + int64Rule + `,"type":["object","null"]}`
		str     = `{"type":"string"}`
		strNull = `{"type":["string","null"]}`
	)
	for _, c := range []struct {
		name         string
		get          func(*testing.T) (string, string)
		schema, wire string
	}{
		{"int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecIntU(3)) }, int64Rule, `3`},
		{"[]int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecListU{1, 2}) }, list, `[1,2]`},
		{"nil []int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecListU(nil)) }, list, `null`},
		{"[2]int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecArrU{1, 2}) }, arr, `[1,2]`},
		{"map", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecMapU{"a": 1}) }, obj, `{"a":1}`},
		{"[]int pointer MarshalText", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", CodecListPT{1, 2})
		}, list, `[1,2]`},

		{"slice of int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", []CodecIntU{3}) },
			`{"items":` + int64Rule + `,"type":["array","null"]}`, `[3]`},
		{"slice of []int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", []CodecListU{{1}, nil}) },
			`{"items":` + list + `,"type":["array","null"]}`, `[[1],null]`},
		{"slice of [2]int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", []CodecArrU{{1, 2}}) },
			`{"items":` + arr + `,"type":["array","null"]}`, `[[1,2]]`},
		{"slice of map", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", []CodecMapU{{"a": 1}}) },
			`{"items":` + obj + `,"type":["array","null"]}`, `[{"a":1}]`},
		{"slice of []int pointer MarshalText", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", []CodecListPT{{1}})
		}, `{"items":` + str + `,"type":["array","null"]}`, `["t"]`},

		{"map of int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", map[string]CodecIntU{"k": 3}) },
			`{"additionalProperties":` + int64Rule + `,"type":["object","null"]}`, `{"k":3}`},
		{"map of []int", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecListU{"k": {1}})
		},
			`{"additionalProperties":` + list + `,"type":["object","null"]}`, `{"k":[1]}`},
		{"map of [2]int", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecArrU{"k": {1, 2}})
		},
			`{"additionalProperties":` + arr + `,"type":["object","null"]}`, `{"k":[1,2]}`},
		{"map of map", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecMapU{"k": {"a": 1}})
		},
			`{"additionalProperties":` + obj + `,"type":["object","null"]}`, `{"k":{"a":1}}`},
		{"map of []int pointer MarshalText", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecListPT{"k": {1, 2}})
		}, `{"additionalProperties":` + list + `,"type":["object","null"]}`, `{"k":[1,2]}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if schema, wire := c.get(t); schema != c.schema || wire != c.wire {
				t.Errorf("schema %s writing %s, want %s writing %s", schema, wire, c.schema, c.wire)
			}
		})
	}

	if s, _ := postCodecContainer[CodecIntU](t, "/i", `"x"`); s != str {
		t.Errorf("CodecIntU request = %s, want %s", s, str)
	}
	if s, _ := postCodecContainer[CodecListU](t, "/l", `"x"`); s != strNull {
		t.Errorf("CodecListU request = %s, want %s", s, strNull)
	}
	if s, _ := postCodecContainer[CodecArrU](t, "/a", `"x"`); s != str {
		t.Errorf("CodecArrU request = %s, want %s", s, str)
	}
	if s, _ := postCodecContainer[CodecMapU](t, "/m", `"x"`); s != strNull {
		t.Errorf("CodecMapU request = %s, want %s", s, strNull)
	}

	_, h := codecContainerAPI(t)
	humav2.Register(h, humav2.Operation{OperationID: "get-d", Method: http.MethodGet, Path: "/d"},
		func(context.Context, *struct{}) (*struct{ Body CodecIntU }, error) {
			return &struct{ Body CodecIntU }{}, nil
		})
	if s := docSchema(t, h, "paths", "/d", "get", "responses", "200", "content", "application/json", "schema"); s != str {
		t.Errorf("CodecIntU response through humav2.Register = %s, want huma's %s", s, str)
	}
}
