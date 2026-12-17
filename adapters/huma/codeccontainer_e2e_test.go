package huma

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/netip"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/apidoc"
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
// method is described by the writer encoding/json calls at each position of a
// response, an unacknowledged JSON writer refused. A request body with no read
// method is read as its kind whatever it writes, and a slice, array or map
// there admits null only where encoding/json writes it.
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

	if s, got := postCodecContainer[CodecListJ](t, "/l", `[1,2]`); s != list || !reflect.DeepEqual(got, CodecListJ{1, 2}) {
		t.Errorf("CodecListJ request = %s reading %v, want %s reading [1 2]", s, got, list)
	}
	if s, got := postCodecContainer[CodecListPJ](t, "/lp", `[1,2]`); s != list || !reflect.DeepEqual(got, CodecListPJ{1, 2}) {
		t.Errorf("CodecListPJ request = %s reading %v, want %s reading [1 2]", s, got, list)
	}
	if s, got := postCodecContainer[CodecListT](t, "/lt", `[1,2]`); s != list || !reflect.DeepEqual(got, CodecListT{1, 2}) {
		t.Errorf("CodecListT request = %s reading %v, want %s reading [1 2]", s, got, list)
	}
	if s, got := postCodecContainer[CodecArrJ](t, "/a", `[1,2]`); s != arr || got != (CodecArrJ{1, 2}) {
		t.Errorf("CodecArrJ request = %s reading %v, want %s reading [1 2]", s, got, arr)
	}
	if s, got := postCodecContainer[CodecArrPJ](t, "/ap", `[1,2]`); s != arr || got != (CodecArrPJ{1, 2}) {
		t.Errorf("CodecArrPJ request = %s reading %v, want %s reading [1 2]", s, got, arr)
	}
	if s, got := postCodecContainer[CodecArrT](t, "/at", `[1,2]`); s != arr || got != (CodecArrT{1, 2}) {
		t.Errorf("CodecArrT request = %s reading %v, want %s reading [1 2]", s, got, arr)
	}
	if s, got := postCodecContainer[CodecMapJ](t, "/m", `{"a":1}`); s != obj || got["a"] != 1 {
		t.Errorf("CodecMapJ request = %s reading %v, want %s reading a: 1", s, got, obj)
	}
	if s, got := postCodecContainer[CodecMapPJ](t, "/mp", `{"a":1}`); s != obj || got["a"] != 1 {
		t.Errorf("CodecMapPJ request = %s reading %v, want %s reading a: 1", s, got, obj)
	}
	if s, got := postCodecContainer[CodecMapT](t, "/mt", `{"a":1}`); s != obj || got["a"] != 1 {
		t.Errorf("CodecMapT request = %s reading %v, want %s reading a: 1", s, got, obj)
	}
}

// CodecMapST writes itself and transforms huma's schema for it.
type CodecMapST map[string]int

func (CodecMapST) MarshalJSON() ([]byte, error) { return []byte(`{"j":9}`), nil }
func (CodecMapST) TransformSchema(_ humav2.Registry, s *humav2.Schema) *humav2.Schema {
	return s
}

// selfWrittenPointer is the request and response schemas of a nil *B body
// through Register, failing unless both admit the null encoding/json writes
// for it.
func selfWrittenPointer[B any](t *testing.T) (request, response string) {
	t.Helper()
	request, codes := requestAsWritten[*B](t, `null`)
	if !isSuccess(codes[0]) {
		t.Errorf("POST *%v null = %d, want 2xx", reflect.TypeFor[B](), codes[0])
	}
	response, wire := getCodecContainer(t, "/r", (*B)(nil), append([]reflect.Type{reflect.TypeFor[ByteJSONSlice](), reflect.TypeFor[ByteJSONArr](), reflect.TypeFor[CodecMapST]()}, codecContainerAcks...)...)
	if wire != `null` {
		t.Errorf("GET nil *%v writes %s, want null", reflect.TypeFor[B](), wire)
	}
	return request, response
}

// TestSelfWrittenPointerNull pins that a pointer to a slice, array or map its
// own method writes admits null on both sides, as encoding/json writes a nil
// one, with huma.DefaultArrayNullable off, a SchemaTransformer included. It
// sets that global, so it is not parallel.
func TestSelfWrittenPointerNull(t *testing.T) {
	prev := humav2.DefaultArrayNullable
	t.Cleanup(func() { humav2.DefaultArrayNullable = prev })
	humav2.DefaultArrayNullable = false
	const (
		listNul     = `{"items":` + int64Rule + `,"type":["array","null"]}`
		objNul      = `{"additionalProperties":` + int64Rule + `,"type":["object","null"]}`
		strNul      = `{"type":["string","null"]}`
		base64Nul   = `{"contentEncoding":"base64","type":["string","null"]}`
		byteArr4Nul = `{"items":` + uint8Rule + `,"maxItems":4,"minItems":4,"type":["array","null"]}`
	)
	for _, c := range []struct {
		name              string
		get               func(*testing.T) (string, string)
		request, response string
	}{
		{"*CodecListJ", selfWrittenPointer[CodecListJ], listNul, listNul},
		{"*CodecListPJ", selfWrittenPointer[CodecListPJ], listNul, listNul},
		{"*CodecListT", selfWrittenPointer[CodecListT], listNul, strNul},
		{"*CodecMapJ", selfWrittenPointer[CodecMapJ], objNul, objNul},
		{"*CodecMapPJ", selfWrittenPointer[CodecMapPJ], objNul, objNul},
		{"*CodecMapT", selfWrittenPointer[CodecMapT], objNul, strNul},
		{"*ByteJSONSlice", selfWrittenPointer[ByteJSONSlice], base64Nul, base64Nul},
		{"*ByteTextSlice", selfWrittenPointer[ByteTextSlice], base64Nul, strNul},
		{"*ByteJSONArr", selfWrittenPointer[ByteJSONArr], byteArr4Nul, byteArr4Nul},
		{"*CodecMapST", selfWrittenPointer[CodecMapST], objNul, objNul},
	} {
		t.Run(c.name, func(t *testing.T) {
			if request, response := c.get(t); request != c.request || response != c.response {
				t.Errorf("request %s, response %s, want %s and %s", request, response, c.request, c.response)
			}
		})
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

// JSON writers of their Go shape whose elements encoding/json reads
// otherwise than it writes them (CodecIntU, CodecPE), and one whose element
// writes JSON of its own (CodecStatus).
type (
	CodecListJU []CodecIntU
	CodecMapJPE map[string]CodecPE
	CodecListJS []CodecStatus
)

func (l CodecListJU) MarshalJSON() ([]byte, error) { return json.Marshal([]CodecIntU(l)) }
func (m CodecMapJPE) MarshalJSON() ([]byte, error) { return json.Marshal(map[string]CodecPE(m)) }
func (l CodecListJS) MarshalJSON() ([]byte, error) { return json.Marshal([]CodecStatus(l)) }

// An acknowledged JSON writer container on the response side of Register is
// not refused for an element encoding/json reads otherwise than it writes,
// which the bridge does not check there: its elements are described as the
// same elements are without the writer, the wire validates, and the caller's
// Marshalers stay as they are. An element with an unacknowledged JSON writer
// is still refused.
func TestCodecContainerElementsByWrites(t *testing.T) {
	acks := map[reflect.Type]bool{reflect.TypeFor[CodecListJU](): true, reflect.TypeFor[CodecMapJPE](): true, reflect.TypeFor[CodecListJS](): true}
	r := &reflector.Reflector{Marshalers: acks}
	a := New(inputsGraph(t), include.DefaultOptions, "t", "1", WithConfig(WithReflector(r)))
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	registerGet(a, "/ju", CodecListJU{1, 2})
	registerGet(a, "/u", []CodecIntU{1, 2})
	registerGet(a, "/jpe", CodecMapJPE{"k": 3})
	registerGet(a, "/pe", map[string]CodecPE{"k": 3})
	assertPanicsWith(t, "adapters/huma: describing huma.CodecListJS: reflector: unacknowledged marshalers: 1 type(s)", func() {
		registerGet(a, "/js", CodecListJS{1})
	})
	for path, want := range map[string]string{
		"/ju":  `{"items":` + int64Rule + `,"type":"array"}`,
		"/u":   `{"items":` + int64Rule + `,"type":["array","null"]}`,
		"/jpe": `{"additionalProperties":` + uint8Rule + `,"type":"object"}`,
		"/pe":  `{"additionalProperties":` + uint8Rule + `,"type":["object","null"]}`,
	} {
		if schema, _ := servedWire(t, h, path); schema != want {
			t.Errorf("GET %s: response schema %s, want %s", path, schema, want)
		}
	}
	if len(acks) != 3 {
		t.Errorf("the caller's Marshalers = %v, want the three acknowledgements alone", acks)
	}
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

// postAs is postCodecContainer for a table row, reporting whether the handler
// saw what json.Unmarshal reads from body.
func postAs[B any](t *testing.T, path, body string) (string, bool) {
	t.Helper()
	schema, got := postCodecContainer[B](t, path, body)
	var want B
	if err := json.Unmarshal([]byte(body), &want); err != nil {
		t.Fatal(err)
	}
	return schema, reflect.DeepEqual(got, want)
}

// TestStructOnHumaPathAsWritten pins that a struct kind the bridge leaves to
// huma is described as encoding/json writes it at its position, in a request
// and a response: a big.Int, whose MarshalJSON writes a number wherever the
// value is addressable, is the reflector's integer, a url.URL its fields
// component, a netip.Addr the plain string its MarshalText writes, "" for the
// zero value, a time.Time keeps huma's date-time string, and a struct with
// read methods only is its Go-shape component in a response and the string
// UnmarshalText reads in a request. A by-value big.Int
// as a response body, map value or array element is refused (see
// TestStructOnHumaPathRefusals), so those rows are requests only.
func TestStructOnHumaPathAsWritten(t *testing.T) {
	n := big.NewInt(5)
	u := &url.URL{Scheme: "https", Host: "example.com", Path: "/x"}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	ip := netip.MustParseAddr("1.2.3.4")
	const (
		integer = `{"type":"integer"}`
		intNull = `{"type":["integer","null"]}`
		urlRef  = `{"$ref":"#/components/schemas/URL"}`
		urlWire = `{"Scheme":"https","Opaque":"","User":null,"Host":"example.com","Path":"/x","Fragment":"","RawQuery":"","RawPath":"","RawFragment":"","ForceQuery":false,"OmitHost":false}`
		stamp   = `{"format":"date-time","type":"string"}`
	)
	for _, c := range []struct {
		name         string
		get          func(*testing.T) (string, string)
		post         func(*testing.T, string, string) (string, bool)
		schema, wire string
	}{
		{"*big.Int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", n) },
			postAs[*big.Int], intNull, `5`},
		{"[]*big.Int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", []*big.Int{n, nil}) },
			postAs[[]*big.Int], `{"items":` + intNull + `,"type":["array","null"]}`, `[5,null]`},
		{"map[string]*big.Int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", map[string]*big.Int{"a": n}) },
			postAs[map[string]*big.Int], `{"additionalProperties":` + intNull + `,"type":["object","null"]}`, `{"a":5}`},
		{"[1]*big.Int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", [1]*big.Int{n}) },
			postAs[[1]*big.Int], `{"items":` + intNull + `,"maxItems":1,"minItems":1,"type":"array"}`, `[5]`},
		{"[]big.Int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", []big.Int{*n}) },
			postAs[[]big.Int], `{"items":` + integer + `,"type":["array","null"]}`, `[5]`},
		{"big.Int", nil, postAs[big.Int], integer, `5`},
		{"map[string]big.Int", nil, postAs[map[string]big.Int], `{"additionalProperties":` + integer + `,"type":["object","null"]}`, `{"a":5}`},
		{"[1]big.Int", nil, postAs[[1]big.Int], `{"items":` + integer + `,"maxItems":1,"minItems":1,"type":"array"}`, `[5]`},
		{"*[1]big.Int", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", &[1]big.Int{*n}) },
			postAs[*[1]big.Int], `{"items":` + integer + `,"maxItems":1,"minItems":1,"type":["array","null"]}`, `[5]`},
		{"url.URL", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", *u) },
			postAs[url.URL], urlRef, urlWire},
		{"*url.URL", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", u) },
			postAs[*url.URL], `{"anyOf":[` + urlRef + `,{"enum":[null],"type":"null"}]}`, urlWire},
		{"time.Time", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", at) },
			postAs[time.Time], stamp, `"2026-01-02T03:04:05Z"`},
		{"*time.Time", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", &at) },
			postAs[*time.Time], `{"format":"date-time","type":["string","null"]}`, `"2026-01-02T03:04:05Z"`},
		{"netip.Addr", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", ip) },
			postAs[netip.Addr], `{"type":"string"}`, `"1.2.3.4"`},
		{"zero netip.Addr", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", netip.Addr{}) },
			postAs[netip.Addr], `{"type":"string"}`, `""`},
		{"*netip.Addr", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", &ip) },
			postAs[*netip.Addr], `{"type":["string","null"]}`, `"1.2.3.4"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.get != nil {
				if schema, wire := c.get(t); schema != c.schema || wire != c.wire {
					t.Errorf("response schema %s writing %s, want %s writing %s", schema, wire, c.schema, c.wire)
				}
			}
			schema, read := c.post(t, "/w", c.wire)
			if schema != c.schema {
				t.Errorf("request schema %s, want %s", schema, c.schema)
			}
			if !read {
				t.Errorf("POST %s: the handler did not see what json.Unmarshal reads", c.wire)
			}
		})
	}
	t.Run("read methods only", func(t *testing.T) {
		if schema, wire := getCodecContainer(t, "/r", StructReadText{X: 1}); schema != `{"$ref":"#/components/schemas/StructReadText"}` || wire != `{"X":1}` {
			t.Errorf("response schema %s writing %s, want the Go-shape component writing {\"X\":1}", schema, wire)
		}
		if schema, got := postCodecContainer[StructReadText](t, "/w", `"abc"`); schema != `{"type":"string"}` || got.X != 3 {
			t.Errorf("request schema %s reading %+v, want the string UnmarshalText reads", schema, got)
		}
	})
}

// TestStructOnHumaPathComponentValidates pins that the components a url.URL
// body is described by, its own and url.Userinfo's, are served typed, so huma
// refuses a body against their schema before encoding/json reads it, and that
// a url.URL parameter of a later operation keeps huma's string.
func TestStructOnHumaPathComponentValidates(t *testing.T) {
	a, h := codecContainerAPI(t)
	Register(a, humav2.Operation{OperationID: "post-u", Method: http.MethodPost, Path: "/u"},
		func(context.Context, *struct{ Body url.URL }) (*struct{}, error) { return nil, nil })
	Register(a, humav2.Operation{OperationID: "get-q", Method: http.MethodGet, Path: "/q"},
		func(context.Context, *struct {
			U url.URL `query:"u"`
		}) (*struct{}, error) {
			return nil, nil
		})
	r := h.Post("/u", strings.NewReader(`{"Scheme":5}`))
	if r.Code != http.StatusUnprocessableEntity || !strings.Contains(r.Body.String(), `{"message":"expected string","location":"body.Scheme","value":5}`) {
		t.Errorf(`POST {"Scheme":5} = %d, want 422 by the URL component's schema: %s`, r.Code, r.Body.String())
	}
	if got := BridgeOf(h.OpenAPI()).TypeFromRef(apidoc.RefPrefix + "Userinfo"); got != reflect.TypeFor[url.Userinfo]() {
		t.Errorf("Userinfo is owned by %v, want url.Userinfo", got)
	}
	r = h.Post("/u", strings.NewReader(`{"User":5}`))
	if r.Code != http.StatusUnprocessableEntity || !strings.Contains(r.Body.String(), `"location":"body.User"`) {
		t.Errorf(`POST {"User":5} = %d, want 422 by the Userinfo component's schema: %s`, r.Code, r.Body.String())
	}
	if s := docSchema(t, h, "paths", "/q", "get", "parameters"); s != `[{"explode":false,"in":"query","name":"u","schema":{"format":"uri","type":"string"}}]` {
		t.Errorf("url.URL parameter = %s, want huma's uri string", s)
	}
	if r := h.Get("/q?u=https://example.com/x"); !isSuccess(r.Code) {
		t.Errorf("GET /q?u=https://example.com/x = %d: %s", r.Code, r.Body.String())
	}
}

// StructDecimal is shaped like a decimal type: it writes the JSON string of
// its value through a value-receiver MarshalJSON.
type StructDecimal struct{ v int }

func (d StructDecimal) MarshalJSON() ([]byte, error) {
	return []byte(`"` + strconv.Itoa(d.v) + `"`), nil
}
func (d *StructDecimal) UnmarshalJSON(b []byte) error {
	n, err := strconv.Atoi(strings.Trim(string(b), `"`))
	d.v = n
	return err
}
func (d StructDecimal) MarshalText() ([]byte, error) { return []byte(strconv.Itoa(d.v)), nil }
func (d *StructDecimal) UnmarshalText(b []byte) error {
	n, err := strconv.Atoi(string(b))
	d.v = n
	return err
}

// TestStructOnHumaPathRefusals pins the two refusals a struct kind on huma's
// path meets, each with the fix that registers: an unacknowledged JSON writer,
// which a Substitutes entry describes, and a by-value pointer-codec struct met
// where encoding/json cannot take its address in a body registered through
// humav2.Register (the body, a request body alone included, a map value, an
// array element), named by where it is held, which a pointer fixes (Body *T,
// [N]*T and map[K]*T register and serve their wire), beside Register's own
// by-value refusal of a response map value.
func TestStructOnHumaPathRefusals(t *testing.T) {
	const unacked = "reflector: unacknowledged marshalers: 1 type(s) are reflected from their Go fields or kind, " +
		"which may not match the bytes their codec methods write or read; " +
		"acknowledge each in Reflector.Marshalers and describe the difference with a Set delta, " +
		"or describe it in Reflector.Substitutes: "
	a, _ := codecContainerAPI(t)
	assertPanicsExactly(t, "adapters/huma: describing huma.StructDecimal: "+unacked+
		"github.com/qrotux/wireleaf/adapters/huma.StructDecimal (json.Marshaler)",
		func() { registerGet(a, "/d", StructDecimal{v: 2}) })

	sub := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[StructDecimal](): {As: reflect.TypeFor[string]()},
	}}
	a = New(inputsGraph(t), include.DefaultOptions, "t", "1", WithConfig(WithReflector(sub)))
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	registerGet(a, "/d", []StructDecimal{{v: 2}})
	if schema, wire := servedWire(t, h, "/d"); schema != `{"items":{"type":"string"},"type":["array","null"]}` || wire != `["2"]` {
		t.Errorf("substituted []StructDecimal = %s writing %s, want string items writing [\"2\"]", schema, wire)
	}

	const byValue = ", where encoding/json cannot take its address when huma writes it, so it is written as its fields but read by its method; hold it through a pointer ("
	const orRegister = "), or, for a request body, register the operation through adapters/huma's Register, whose request body is addressable"
	_, h = codecContainerAPI(t)
	assertPanicsExactly(t, "adapters/huma: big.Float is held by value as the body itself"+byValue+"Body *big.Float"+orRegister,
		func() {
			humav2.Register(h, humav2.Operation{OperationID: "get-f", Method: http.MethodGet, Path: "/f"},
				func(context.Context, *struct{}) (*struct{ Body big.Float }, error) {
					return &struct{ Body big.Float }{}, nil
				})
		})
	_, h = codecContainerAPI(t)
	assertPanicsExactly(t, "adapters/huma: big.Int is held by value as the body itself"+byValue+"Body *big.Int"+orRegister,
		func() {
			humav2.Register(h, humav2.Operation{OperationID: "post-i", Method: http.MethodPost, Path: "/i"},
				func(context.Context, *struct{ Body big.Int }) (*struct{}, error) { return nil, nil })
		})
	a, h = codecContainerAPI(t)
	var got big.Int
	Register(a, humav2.Operation{OperationID: "post-i", Method: http.MethodPost, Path: "/i"},
		func(_ context.Context, in *struct{ Body big.Int }) (*struct{}, error) {
			got = in.Body
			return nil, nil
		})
	if r := h.Post("/i", strings.NewReader(`5`)); !isSuccess(r.Code) || got.Int64() != 5 {
		t.Errorf("POST 5 to a request big.Int body through Register = %d reading %v: %s", r.Code, &got, r.Body.String())
	}
	_, h = codecContainerAPI(t)
	assertPanicsExactly(t, "adapters/huma: describing big.Int: "+unacked+
		"math/big.Int (pointer-receiver codec in a map value: written as its fields, read by its method)",
		func() {
			humav2.Register(h, humav2.Operation{OperationID: "get-m", Method: http.MethodGet, Path: "/m"},
				func(context.Context, *struct{}) (*struct{ Body map[string]big.Int }, error) { return nil, nil })
		})
	_, h = codecContainerAPI(t)
	assertPanicsExactly(t, "adapters/huma: big.Int is held by value as an element of an array held by value"+byValue+"[N]*big.Int"+orRegister,
		func() {
			humav2.Register(h, humav2.Operation{OperationID: "get-a", Method: http.MethodGet, Path: "/a"},
				func(context.Context, *struct{}) (*struct{ Body [1]big.Int }, error) { return nil, nil })
		})
	a, _ = codecContainerAPI(t)
	assertPanicsExactly(t, "adapters/huma: big.Int is held by value in the response body map[string]big.Int, "+
		"where encoding/json cannot take its address (huma marshals a copy of the response body, and a map value or an element of an array held by value is not addressable), "+
		"so its pointer-receiver write method is never called and the bytes are not the ones its schema describes; "+
		"hold it through a pointer in the body (map[K]*Int, [N]*Int), which the reflector describes once Reflector.Marshalers acknowledges Int, "+
		"or give the method a value receiver (a value-receiver MarshalJSON still needs that acknowledgement)",
		func() { registerGet(a, "/m", map[string]big.Int{"a": *big.NewInt(5)}) })
	_, h = codecContainerAPI(t)
	if schema, wire := getWire(t, h, "/m", map[string]*big.Int{"a": big.NewInt(5)}); schema != `{"additionalProperties":{"type":["integer","null"]},"type":["object","null"]}` || wire != `{"a":5}` {
		t.Errorf("map[string]*big.Int through humav2.Register = %s writing %s", schema, wire)
	}

	_, h = codecContainerAPI(t)
	if schema, wire := getWire(t, h, "/f", big.NewFloat(1.5)); schema != `{"type":["string","null"]}` || wire != `"1.5"` {
		t.Errorf("*big.Float through humav2.Register = %s writing %s, want the nullable string writing \"1.5\"", schema, wire)
	}
	_, h = codecContainerAPI(t)
	if schema, wire := getWire(t, h, "/a", [1]*big.Int{big.NewInt(5)}); schema != `{"items":{"type":["integer","null"]},"maxItems":1,"minItems":1,"type":"array"}` || wire != `[5]` {
		t.Errorf("[1]*big.Int through humav2.Register = %s writing %s", schema, wire)
	}
	_, h = codecContainerAPI(t)
	var read *big.Int
	humav2.Register(h, humav2.Operation{OperationID: "post-p", Method: http.MethodPost, Path: "/p"},
		func(_ context.Context, in *struct{ Body *big.Int }) (*struct{}, error) {
			read = in.Body
			return nil, nil
		})
	if s := docSchema(t, h, "paths", "/p", "post", "requestBody", "content", "application/json", "schema"); s != `{"type":["integer","null"]}` {
		t.Errorf("request *big.Int through humav2.Register = %s", s)
	}
	if r := h.Post("/p", strings.NewReader(`5`)); !isSuccess(r.Code) || read == nil || read.Int64() != 5 {
		t.Errorf("POST 5 to a request *big.Int body through humav2.Register = %d reading %v: %s", r.Code, read, r.Body.String())
	}
}

// URL and Userinfo are application structs whose names the reflector also
// gives url.URL and url.Userinfo.
type (
	URL      struct{ Name string }
	Userinfo struct{ Name string }
)

// TestStructOnHumaPathNameClash pins that a component huma's path registers
// for a struct is refused when its name holds another schema, in either
// order, with a fix naming both types, either of which may be the caller's,
// and that both fixes register: renaming the application's type, or binding
// url.URL to a component of its own. A component the set already binds to
// another type under the same definition keeps that owner.
func TestStructOnHumaPathNameClash(t *testing.T) {
	const named = `whose component name is "URL", a name the component set `
	stdBody := func(a *API, path string) {
		Register(a, humav2.Operation{OperationID: "post" + strings.ReplaceAll(path, "/", "-"), Method: http.MethodPost, Path: path},
			func(context.Context, *struct{ Body url.URL }) (*struct{}, error) { return nil, nil })
	}
	appBody := func(a *API, path string) {
		Register(a, humav2.Operation{OperationID: "post" + strings.ReplaceAll(path, "/", "-"), Method: http.MethodPost, Path: path},
			func(context.Context, *struct{ Body URL }) (*struct{}, error) { return nil, nil })
	}
	a, _ := codecContainerAPI(t)
	stdBody(a, "/s")
	assertPanicsExactly(t, "adapters/huma: huma.URL, "+named+"already gives a different schema "+
		`(apidoc: component "URL" re-registered with a different schema); `+eitherClashFix("huma.URL", "url.URL"),
		func() { appBody(a, "/a") })
	a, _ = codecContainerAPI(t)
	appBody(a, "/a")
	assertPanicsExactly(t, "adapters/huma: url.URL, "+named+"binds to another type; "+eitherClashFix("url.URL", "huma.URL"),
		func() { stdBody(a, "/s") })

	a, _ = codecContainerAPI(t)
	Register(a, humav2.Operation{OperationID: "post-u", Method: http.MethodPost, Path: "/u"},
		func(context.Context, *struct{ Body Userinfo }) (*struct{}, error) { return nil, nil })
	assertPanicsExactly(t, `adapters/huma: url.URL reaches url.Userinfo, whose component name is "Userinfo", `+
		"a name the component set binds to another type; "+eitherClashFix("url.Userinfo", "huma.Userinfo"),
		func() { stdBody(a, "/s") })
	a, h := codecContainerAPI(t)
	type AppUserinfo Userinfo
	Register(a, humav2.Operation{OperationID: "post-u", Method: http.MethodPost, Path: "/u"},
		func(context.Context, *struct{ Body AppUserinfo }) (*struct{}, error) { return nil, nil })
	stdBody(a, "/s")
	if got := BridgeOf(h.OpenAPI()).TypeFromRef(apidoc.RefPrefix + "Userinfo"); got != reflect.TypeFor[url.Userinfo]() {
		t.Errorf("Userinfo beside a renamed application type is owned by %v, want url.Userinfo", got)
	}

	a, h = codecContainerAPI(t)
	type AppURL URL
	Register(a, humav2.Operation{OperationID: "post-a", Method: http.MethodPost, Path: "/a"},
		func(context.Context, *struct{ Body AppURL }) (*struct{}, error) { return nil, nil })
	stdBody(a, "/s")
	if s := docSchema(t, h, "paths", "/s", "post", "requestBody", "content", "application/json", "schema"); s != `{"$ref":"#/components/schemas/URL"}` {
		t.Errorf("url.URL beside a renamed application type = %s", s)
	}

	a, h = codecContainerAPI(t)
	c := BridgeOf(h.OpenAPI()).Components()
	c.Add("StdURL", apidoc.RawFragment(map[string]any{"type": "object"}))
	c.RegisterType(reflect.TypeFor[url.URL](), "StdURL")
	for _, register := range []func(){func() { stdBody(a, "/s") }, func() { appBody(a, "/a") }} {
		register()
	}
	if s := docSchema(t, h, "paths", "/s", "post", "requestBody", "content", "application/json", "schema"); s != `{"$ref":"#/components/schemas/StdURL"}` {
		t.Errorf("url.URL bound to StdURL = %s", s)
	}

	a, h = codecContainerAPI(t)
	c = BridgeOf(h.OpenAPI()).Components()
	same, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[AppURLCopy]()},
		map[reflect.Type]string{reflect.TypeFor[AppURLCopy](): "URL"})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"URL", "Userinfo"} {
		var owner reflect.Type
		if n == "URL" {
			owner = reflect.TypeFor[AppURLCopy]()
		}
		if err := c.RegisterReflected(n, same[n], owner); err != nil {
			t.Fatal(err)
		}
	}
	stdBody(a, "/s")
	if got := BridgeOf(h.OpenAPI()).TypeFromRef(apidoc.RefPrefix + "URL"); got != reflect.TypeFor[AppURLCopy]() {
		t.Errorf("URL, bound to AppURLCopy under the same definition, is owned by %v after a url.URL body", got)
	}
}

// URLField reaches url.URL, and url.Userinfo through it, as a field.
type URLField struct {
	Name string   `json:"name"`
	Link *url.URL `json:"link"`
}

// ReadTextField reaches StructReadText, which the reflector defines as a
// component once acknowledged, as a field.
type ReadTextField struct {
	R *StructReadText `json:"r"`
}

// TestReachedStdStructNameClash pins that a struct body reaching, as a field,
// a struct the reflector defines but huma's rule keeps off a $ref of its own
// (url.URL, url.Userinfo through it, an acknowledged UnmarshalText struct) is
// refused in either order where an application type takes its component name,
// with the fix naming both types, and that renaming the application's type or
// binding either type to a component of its own registers, as does an
// unrelated bound name. time.Time, which the reflector defines no component
// for, registers beside an application Time.
func TestReachedStdStructNameClash(t *testing.T) {
	u, err := url.Parse("https://example.com/x")
	if err != nil {
		t.Fatal(err)
	}
	link, linkWire := URLField{Name: "n", Link: u},
		`{"name":"n","link":{"Scheme":"https","Opaque":"","User":null,"Host":"example.com","Path":"/x","Fragment":"","RawQuery":"","RawPath":"","RawFragment":"","ForceQuery":false,"OmitHost":false}}`
	t.Run("url.URL", func(t *testing.T) {
		type AppURL URL
		checkReachedStdClash[URL, AppURL](t, "URL", reflect.TypeFor[url.URL](), "url.URL", "huma.URL", link, linkWire)
	})
	t.Run("url.Userinfo", func(t *testing.T) {
		type AppUserinfo Userinfo
		checkReachedStdClash[Userinfo, AppUserinfo](t, "Userinfo", reflect.TypeFor[url.Userinfo](), "url.Userinfo", "huma.Userinfo", link, linkWire)
	})
	t.Run("UnmarshalText struct", func(t *testing.T) {
		type StructReadText struct{ Name string }
		type AppReadText StructReadText
		const path = "github.com/qrotux/wireleaf/adapters/huma.StructReadText"
		checkReachedStdClash[StructReadText, AppReadText](t, "StructReadText", reflect.TypeFor[StructReadText2](),
			path+" struct { X int }", path+" struct { Name string }", ReadTextField{R: &StructReadText2{X: 1}}, `{"r":{"X":1}}`,
			reflect.TypeFor[StructReadText2]())
	})
	t.Run("time.Time", func(t *testing.T) {
		type Time struct{ A int }
		type Stamp struct {
			At time.Time `json:"at"`
		}
		type Both struct {
			At time.Time `json:"at"`
			T  Time      `json:"t"`
		}
		at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		for name, order := range map[string][]func(*API){
			"application type first": {func(a *API) { registerGet(a, "/a", Time{}) }, func(a *API) { registerGet(a, "/s", Stamp{At: at}) }},
			"field first":            {func(a *API) { registerGet(a, "/s", Stamp{At: at}) }, func(a *API) { registerGet(a, "/a", Time{}) }},
		} {
			t.Run(name, func(t *testing.T) {
				a, h := codecContainerAPI(t)
				for _, register := range order {
					register(a)
				}
				registerGet(a, "/b", Both{At: at, T: Time{A: 1}})
				checkServed(t, h, "/s", `{"$ref":"#/components/schemas/Stamp"}`, `{"at":"2026-01-02T03:04:05Z"}`)
				checkServed(t, h, "/b", `{"$ref":"#/components/schemas/Both"}`, `{"at":"2026-01-02T03:04:05Z","t":{"A":1}}`)
			})
		}
	})
}

// urlBase holds a url.URL in an unexported embedded struct whose fields
// encoding/json promotes.
type urlBase struct {
	Link *url.URL `json:"link"`
}

// EmbeddedURLField reaches url.URL through an unexported embedded struct.
type EmbeddedURLField struct {
	urlBase
	Name string `json:"name"`
}

// TestReachedStdStructNameClashThroughUnexportedEmbed pins that a url.URL
// field promoted from an unexported embedded struct is refused in either order
// beside an application URL, with both types named, as a direct field is.
func TestReachedStdStructNameClashThroughUnexportedEmbed(t *testing.T) {
	a, _ := codecContainerAPI(t)
	registerGet(a, "/a", URL{})
	assertPanicsExactly(t, `adapters/huma: huma.EmbeddedURLField reaches url.URL, whose component name is "URL", a name the component set binds to another type; `+
		eitherClashFix("url.URL", "huma.URL"), func() { registerGet(a, "/h", EmbeddedURLField{}) })
	a, _ = codecContainerAPI(t)
	registerGet(a, "/h", EmbeddedURLField{})
	assertPanicsExactly(t, `adapters/huma: huma.URL, whose component name is "URL", a name the component set already gives a different schema `+
		`(apidoc: component "URL" re-registered with a different schema); `+eitherClashFix("huma.URL", "url.URL"),
		func() { registerGet(a, "/a", URL{}) })
}

// StructReadText2 is StructReadText under a name a function's own
// StructReadText does not shadow.
type StructReadText2 = StructReadText

// checkReachedStdClash runs TestReachedStdStructNameClash's rows for the body
// holder, served as wire, whose field reaches the type reached the reflector
// names name, beside the application type A of that name and its rename R;
// mine and theirs spell reached and A apart.
func checkReachedStdClash[A, R, H any](t *testing.T, name string, reached reflect.Type, mine, theirs string, holder H, wire string, acks ...reflect.Type) {
	t.Helper()
	hold, app := reflect.TypeFor[H](), reflect.TypeFor[A]()
	holderRef := fmt.Sprintf(`{"$ref":"#/components/schemas/%s"}`, hold.Name())
	t.Run("application type first", func(t *testing.T) {
		a, _ := codecContainerAPI(t, acks...)
		registerGet(a, "/a", *new(A))
		assertPanicsExactly(t, fmt.Sprintf("adapters/huma: %v reaches %v, whose component name is %q, a name the component set binds to another type; ", hold, reached, name)+
			eitherClashFix(mine, theirs), func() { registerGet(a, "/h", holder) })
	})
	t.Run("field first", func(t *testing.T) {
		a, _ := codecContainerAPI(t, acks...)
		registerGet(a, "/h", holder)
		assertPanicsExactly(t, fmt.Sprintf("adapters/huma: %v, whose component name is %q, a name the component set already gives a different schema "+
			"(apidoc: component %q re-registered with a different schema); ", app, name, name)+eitherClashFix(theirs, mine),
			func() { registerGet(a, "/a", *new(A)) })
	})
	// Each row binds before either registration, then registers the other
	// type before and after the holder.
	for row, c := range map[string]struct{ bind, other func(*API) }{
		"renamed": {func(*API) {}, func(a *API) { registerGet(a, "/a", *new(R)) }},
		"reached type on its own component": {func(a *API) {
			a.Components().Add(name+"Own", apidoc.RawFragment(map[string]any{"type": "object"}))
			a.Components().RegisterType(reached, name+"Own")
		}, func(a *API) { registerGet(a, "/a", *new(A)) }},
		"application type on its own component": {func(a *API) {
			a.Components().Add(name+"App", apidoc.RawFragment(map[string]any{"type": "object"}))
			a.Components().RegisterType(app, name+"App")
		}, func(a *API) { registerGet(a, "/a", *new(A)) }},
		"unrelated bound name": {func(a *API) { bindElsewhere(a, name+"Other") }, func(*API) {}},
	} {
		t.Run(row, func(t *testing.T) {
			for _, first := range []bool{true, false} {
				a, h := codecContainerAPI(t, acks...)
				c.bind(a)
				if first {
					c.other(a)
				}
				registerGet(a, "/h", holder)
				if !first {
					c.other(a)
				}
				checkServed(t, h, "/h", holderRef, wire)
			}
		})
	}
}

// TestNameClashSpellsAlikeTypesApart pins that a clash between two types
// that print alike names them apart: a function-local struct named like a
// package-level one, by import path and fields.
func TestNameClashSpellsAlikeTypesApart(t *testing.T) {
	type URL struct{ A int }
	a, _ := codecContainerAPI(t)
	registerGet(a, "/p", PackageURL{})
	const path = "github.com/qrotux/wireleaf/adapters/huma.URL"
	assertPanicsExactly(t, `adapters/huma: huma.URL, whose component name is "URL", a name the component set already gives a different schema `+
		`(apidoc: component "URL" re-registered with a different schema); `+
		eitherClashFix(path+" struct { A int }", path+" struct { Name string }"),
		func() { registerGet(a, "/l", URL{}) })
}

// PackageURL is the package-level URL under a name a function's own URL does
// not shadow.
type PackageURL = URL

// failingRoot is a reflector that refuses url.URL reflected alone, as a
// Preparer that reads its Parent does, and reflects everything else.
type failingRoot struct{ r *reflector.Reflector }

func (f failingRoot) ReflectComponents(types []reflect.Type, overrides map[reflect.Type]string) (map[string]*apidoc.IRNode, error) {
	if len(types) == 1 && types[0] == reflect.TypeFor[url.URL]() {
		return nil, errors.New("refused alone")
	}
	return f.r.ReflectComponents(types, overrides)
}

// TestStructOnHumaPathTopClashWithoutSoloReflection pins that a struct on
// huma's path, or one a body reaches as a field, whose component name the set
// binds to another type with another schema is refused even when the reflector
// cannot reflect it alone, instead of being answered by the other type's $ref.
func TestStructOnHumaPathTopClashWithoutSoloReflection(t *testing.T) {
	api := func() *API {
		a := New(inputsGraph(t), include.DefaultOptions, "t", "1", WithConfig(WithReflector(failingRoot{&reflector.Reflector{}})))
		_, h := humatest.New(t, a.Config())
		a.Attach(h)
		Register(a, humav2.Operation{OperationID: "post-a", Method: http.MethodPost, Path: "/a"},
			func(context.Context, *struct{ Body URL }) (*struct{}, error) { return nil, nil })
		return a
	}
	a := api()
	assertPanicsExactly(t, `adapters/huma: url.URL, whose component name is "URL", a name the component set binds to another type; `+
		eitherClashFix("url.URL", "huma.URL"),
		func() {
			Register(a, humav2.Operation{OperationID: "post-s", Method: http.MethodPost, Path: "/s"},
				func(context.Context, *struct{ Body url.URL }) (*struct{}, error) { return nil, nil })
		})
	a = api()
	assertPanicsExactly(t, `adapters/huma: huma.URLField reaches url.URL, whose component name is "URL", a name the component set binds to another type; `+
		eitherClashFix("url.URL", "huma.URL"),
		func() { registerGet(a, "/f", URLField{}) })
}

// StructReadText is read only through UnmarshalText: encoding/json writes its
// fields.
type StructReadText struct{ X int }

func (r *StructReadText) UnmarshalText(b []byte) error {
	r.X = len(b)
	return nil
}

// AppURLCopy has url.URL's fields, so the reflector defines it as url.URL.
type AppURLCopy url.URL

// LowerClash and lowerClash share huma's name "LowerClash", which the
// reflector gives only the first.
type (
	LowerClash struct{ B string }
	lowerClash struct{ A int }
)

// TestLowerCaseNameClash pins that a type huma's namer names otherwise than
// the reflector does is refused with the fix naming both types when its name
// holds another schema.
func TestLowerCaseNameClash(t *testing.T) {
	a, _ := codecContainerAPI(t)
	registerGet(a, "/u", LowerClash{})
	assertPanicsExactly(t, `adapters/huma: huma.lowerClash, whose component name is "LowerClash", `+
		`a name the component set already gives a different schema (apidoc: component "LowerClash" re-registered with a different schema); `+
		eitherClashFix("huma.lowerClash", "huma.LowerClash"),
		func() { registerGet(a, "/l", lowerClash{}) })
}

// TestStructOnHumaPathResponseHeader pins that a struct asked for as a
// response header of an operation Register registers keeps huma's answer:
// huma writes a header through its own formatting, not encoding/json.
func TestStructOnHumaPathResponseHeader(t *testing.T) {
	type out struct {
		U    *url.URL `header:"X-U"`
		Body string
	}
	a, h := codecContainerAPI(t)
	Register(a, humav2.Operation{OperationID: "get-h", Method: http.MethodGet, Path: "/h"},
		func(context.Context, *struct{}) (*out, error) {
			u, _ := url.Parse("https://example.com/x")
			return &out{U: u, Body: "b"}, nil
		})
	if s := docSchema(t, h, "paths", "/h", "get", "responses", "200", "headers"); s != `{"X-U":{"schema":{"format":"uri","type":["string","null"]}}}` {
		t.Errorf("*url.URL response header = %s, want huma's nullable uri string", s)
	}
	if r := h.Get("/h"); !isSuccess(r.Code) || r.Header().Get("X-U") != "https://example.com/x" {
		t.Errorf("GET /h = %d with X-U %q", r.Code, r.Header().Get("X-U"))
	}
}

// TestStructOnHumaPathFormField pins that a struct asked for as a multipart
// form field of an operation Register registers keeps huma's answer, since
// huma parses the field from its text value, while a field tagged
// contentType "application/json", which huma reads with encoding/json, gets
// the body rule.
func TestStructOnHumaPathFormField(t *testing.T) {
	type form struct {
		U url.URL `form:"u"`
		J url.URL `form:"j" contentType:"application/json"`
	}
	a, h := codecContainerAPI(t)
	var got form
	Register(a, humav2.Operation{OperationID: "post-f", Method: http.MethodPost, Path: "/f"},
		func(_ context.Context, in *struct {
			RawBody humav2.MultipartFormFiles[form]
		}) (*struct{}, error) {
			got = *in.RawBody.Data()
			return nil, nil
		})
	props := docSchema(t, h, "paths", "/f", "post", "requestBody", "content", "multipart/form-data", "schema", "properties")
	if want := `{"j":{"$ref":"#/components/schemas/URL"},"u":{"format":"uri","type":"string"}}`; props != want {
		t.Errorf("form properties = %s, want %s", props, want)
	}
	const wire = `{"Scheme":"https","Opaque":"","User":null,"Host":"example.com","Path":"/j","Fragment":"","RawQuery":"","RawPath":"","RawFragment":"","ForceQuery":false,"OmitHost":false}`
	body := "--B\r\nContent-Disposition: form-data; name=\"u\"\r\n\r\nhttps://example.com/u\r\n" +
		"--B\r\nContent-Disposition: form-data; name=\"j\"\r\n\r\n" + wire + "\r\n--B--\r\n"
	r := h.Post("/f", "Content-Type: multipart/form-data; boundary=B", strings.NewReader(body))
	if !isSuccess(r.Code) || got.U.String() != "https://example.com/u" || got.J.String() != "https://example.com/j" {
		t.Errorf("POST /f = %d, handler saw u %q and j %q: %s", r.Code, got.U.String(), got.J.String(), r.Body.String())
	}
}
