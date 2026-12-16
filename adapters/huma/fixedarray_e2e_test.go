package huma

import (
	"context"
	"net/http"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
)

type FixedArrayHold struct {
	Pair [2]int `json:"pair"`
}

// TestFixedArrayLengthAgrees pins that a [2]int has its exact length both in
// a component, which the reflector writes, and in a top-level body element,
// which huma writes.
func TestFixedArrayLengthAgrees(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	humav2.Register(api, humav2.Operation{OperationID: "put-c", Method: http.MethodPut, Path: "/c"},
		func(context.Context, *struct{ Body FixedArrayHold }) (*struct{}, error) { return nil, nil })
	humav2.Register(api, humav2.Operation{OperationID: "put-l", Method: http.MethodPut, Path: "/l"},
		func(context.Context, *struct{ Body [][2]int }) (*struct{}, error) { return nil, nil })
	props, _ := bodySchema(t, api, docOp(t, api, "/c", "put"))["properties"].(map[string]any)
	field, _ := props["pair"].(map[string]any)
	elem, _ := bodySchema(t, api, docOp(t, api, "/l", "put"))["items"].(map[string]any)
	if field["minItems"] != 2.0 || field["maxItems"] != 2.0 {
		t.Errorf("component field = %s, want minItems and maxItems 2", schemaJSON(t, field))
	}
	if got, want := schemaJSON(t, elem), schemaJSON(t, field); got != want {
		t.Errorf("body element = %s, component field %s", got, want)
	}
}

// TestFixedArrayTagOnHumaPath pins a bridge boundary in the document only:
// huma applies a maxItems tag after Registry.Schema, so a parameter's tag
// that contradicts its fixed length is documented as written, where the
// reflector refuses it. huma reads no array query parameter at request time.
func TestFixedArrayTagOnHumaPath(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	humav2.Register(api, humav2.Operation{OperationID: "get-q", Method: http.MethodGet, Path: "/q"},
		func(context.Context, *struct {
			Q [3]int `query:"q" maxItems:"5"`
		}) (*struct{}, error) {
			return nil, nil
		})
	s := paramSchema(t, docOp(t, api, "/q", "get"), "query", "q")
	if s["maxItems"] != 5.0 || s["minItems"] != 3.0 {
		t.Errorf("query q = %s, want maxItems 5 beside minItems 3", schemaJSON(t, s))
	}
	if resp := api.Get("/q?q=1,2,3"); resp.Code != http.StatusUnprocessableEntity ||
		!strings.Contains(resp.Body.String(), "unsupported param type") {
		t.Errorf("GET /q?q=1,2,3 = %d %s, want 422 unsupported param type", resp.Code, resp.Body.String())
	}
}

const uint8Rule = `{"format":"uint8","maximum":255,"minimum":0,"type":"integer"}`

// TestByteArrayOnHumaPath pins that a [N]byte huma generates is the array of
// N integers encoding/json writes, not huma's base64 string, as a map value,
// a slice element and a top-level body, while a []byte stays base64.
func TestByteArrayOnHumaPath(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	var gotMap map[string][3]uint8
	humav2.Register(api, humav2.Operation{OperationID: "post-m", Method: http.MethodPost, Path: "/m"},
		func(_ context.Context, in *struct{ Body map[string][3]uint8 }) (*struct{}, error) {
			gotMap = in.Body
			return nil, nil
		})
	humav2.Register(api, humav2.Operation{OperationID: "post-l", Method: http.MethodPost, Path: "/l"},
		func(context.Context, *struct{ Body [][4]byte }) (*struct{}, error) { return nil, nil })
	var gotTop [2]byte
	humav2.Register(api, humav2.Operation{OperationID: "post-t", Method: http.MethodPost, Path: "/t"},
		func(_ context.Context, in *struct{ Body [2]byte }) (*struct{}, error) {
			gotTop = in.Body
			return nil, nil
		})
	humav2.Register(api, humav2.Operation{OperationID: "post-b", Method: http.MethodPost, Path: "/b"},
		func(context.Context, *struct{ Body [][]byte }) (*struct{}, error) { return nil, nil })

	for _, c := range []struct {
		path, key, want string
	}{
		{"/m", "additionalProperties", `{"items":` + uint8Rule + `,"maxItems":3,"minItems":3,"type":"array"}`},
		{"/l", "items", `{"items":` + uint8Rule + `,"maxItems":4,"minItems":4,"type":"array"}`},
		{"/b", "items", `{"contentEncoding":"base64","type":["string","null"]}`},
	} {
		s := bodySchema(t, api, docOp(t, api, c.path, "post"))
		if got := schemaJSON(t, s[c.key]); got != c.want {
			t.Errorf("%s body %s = %s, want %s", c.path, c.key, got, c.want)
		}
	}
	if got, want := schemaJSON(t, bodySchema(t, api, docOp(t, api, "/t", "post"))),
		`{"items":`+uint8Rule+`,"maxItems":2,"minItems":2,"type":"array"}`; got != want {
		t.Errorf("/t body = %s, want %s", got, want)
	}

	if resp := api.Post("/m", strings.NewReader(`{"a":[1,2,3]}`)); !isSuccess(resp.Code) || gotMap["a"] != [3]uint8{1, 2, 3} {
		t.Errorf(`POST /m {"a":[1,2,3]} = %d, handler saw %v, want 2xx and [1 2 3]: %s`, resp.Code, gotMap, resp.Body.String())
	}
	if resp := api.Post("/m", strings.NewReader(`{"a":[1,2]}`)); resp.Code != http.StatusUnprocessableEntity {
		t.Errorf(`POST /m {"a":[1,2]} = %d, want 422: %s`, resp.Code, resp.Body.String())
	}
	if resp := api.Post("/t", strings.NewReader(`[7,8]`)); !isSuccess(resp.Code) || gotTop != [2]byte{7, 8} {
		t.Errorf(`POST /t [7,8] = %d, handler saw %v, want 2xx and [7 8]: %s`, resp.Code, gotTop, resp.Body.String())
	}
	if resp := api.Post("/l", strings.NewReader(`[[1,2,3,256]]`)); resp.Code != http.StatusUnprocessableEntity {
		t.Errorf(`POST /l [[1,2,3,256]] = %d, want 422: %s`, resp.Code, resp.Body.String())
	}
}
