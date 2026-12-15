package huma

import (
	"context"
	"net/http"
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

// TestFixedArrayTagOnHumaPath pins a bridge boundary: on huma's own path huma
// applies a maxItems tag after Registry.Schema, so a parameter's tag that
// contradicts its fixed length is served as written, where the reflector
// refuses it.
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
}
