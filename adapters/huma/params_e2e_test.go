package huma

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
)

type ParamsBody struct {
	Tags []string `json:"tags"`
	IDs  []int    `json:"ids"`
}

type paramsSlicesInput struct {
	Tags []string `query:"tags"`
	IDs  []int    `query:"ids"`
	Body ParamsBody
}

// paramsProvided shares one schema between a parameter and a body.
type paramsProvided []string

var paramsProvidedSchema = &humav2.Schema{Type: "array", Items: &humav2.Schema{Type: "string"}, Nullable: true}

func (paramsProvided) Schema(humav2.Registry) *humav2.Schema { return paramsProvidedSchema }

type paramsAnyOf string

var paramsAnyOfSchema = &humav2.Schema{AnyOf: []*humav2.Schema{{Type: "string"}, {Type: "null"}}}

func (paramsAnyOf) Schema(humav2.Registry) *humav2.Schema { return paramsAnyOfSchema }

// docOp returns the served operation method on path.
func docOp(t *testing.T, api humatest.TestAPI, path, method string) map[string]any {
	t.Helper()
	paths, _ := servedDoc(t, api)["paths"].(map[string]any)
	item, _ := paths[path].(map[string]any)
	op, ok := item[method].(map[string]any)
	if !ok {
		t.Fatalf("served document has no %s %s", method, path)
	}
	return op
}

// paramSchema returns the schema of the parameter name in loc of op.
func paramSchema(t *testing.T, op map[string]any, loc, name string) map[string]any {
	t.Helper()
	params, _ := op["parameters"].([]any)
	for _, p := range params {
		m, _ := p.(map[string]any)
		if m["in"] == loc && m["name"] == name {
			s, _ := m["schema"].(map[string]any)
			return s
		}
	}
	t.Fatalf("operation has no %s parameter %q: %v", loc, name, params)
	return nil
}

// bodySchema returns op's JSON request body schema, resolving one $ref
// against the served components.
func bodySchema(t *testing.T, api humatest.TestAPI, op map[string]any) map[string]any {
	t.Helper()
	var node any = op
	for _, k := range []string{"requestBody", "content", "application/json", "schema"} {
		m, _ := node.(map[string]any)
		node = m[k]
	}
	s, ok := node.(map[string]any)
	if !ok {
		t.Fatalf("operation has no JSON request body schema: %v", op)
	}
	if ref, ok := s["$ref"].(string); ok {
		comps, _ := servedDoc(t, api)["components"].(map[string]any)
		schemas, _ := comps["schemas"].(map[string]any)
		s, _ = schemas[strings.TrimPrefix(ref, "#/components/schemas/")].(map[string]any)
	}
	return s
}

func typeJSON(t *testing.T, s map[string]any) string {
	t.Helper()
	b, err := json.Marshal(s["type"])
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParamsNotNull_QuerySlices(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	humav2.Register(api, humav2.Operation{OperationID: "put-x", Method: http.MethodPut, Path: "/x"},
		func(context.Context, *paramsSlicesInput) (*struct{}, error) { return nil, nil })
	op := docOp(t, api, "/x", "put")
	for name, item := range map[string]string{"tags": "string", "ids": "integer"} {
		s := paramSchema(t, op, "query", name)
		if got := typeJSON(t, s); got != `"array"` {
			t.Errorf("query %s type = %s, want \"array\"", name, got)
		}
		if items, _ := s["items"].(map[string]any); items["type"] != item {
			t.Errorf("query %s items = %v, want type %s", name, s["items"], item)
		}
	}
	props, _ := bodySchema(t, api, op)["properties"].(map[string]any)
	for _, name := range []string{"tags", "ids"} {
		p, _ := props[name].(map[string]any)
		if got := typeJSON(t, p); got != `["array","null"]` {
			t.Errorf("body %s type = %s, want [\"array\",\"null\"]", name, got)
		}
	}
}

// TestParamsNotNull_HeaderCookiePath covers the other locations; huma parses
// a slice from each of them as comma-separated values.
func TestParamsNotNull_HeaderCookiePath(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	humav2.Register(api, humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x/{ids}"},
		func(context.Context, *struct {
			IDs []string `path:"ids"`
			H   []string `header:"X-Tags"`
			C   []string `cookie:"tags"`
		}) (*struct{}, error) {
			return nil, nil
		})
	op := docOp(t, api, "/x/{ids}", "get")
	for _, p := range [][2]string{{"path", "ids"}, {"header", "X-Tags"}, {"cookie", "tags"}} {
		if got := typeJSON(t, paramSchema(t, op, p[0], p[1])); got != `"array"` {
			t.Errorf("%s %s type = %s, want \"array\"", p[0], p[1], got)
		}
	}
}

func TestParamsNotNull_DeepObjectMap(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	humav2.Register(api, humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x"},
		func(context.Context, *struct {
			F map[string]string `query:"f,deepObject"`
		}) (*struct{}, error) {
			return nil, nil
		})
	if got := typeJSON(t, paramSchema(t, docOp(t, api, "/x", "get"), "query", "f")); got != `"object"` {
		t.Errorf("deepObject f type = %s, want \"object\"", got)
	}
}

// TestParamsNotNull_SharedProvider pins that the parameter gets a copy: the
// provider's schema is the body's schema too, and both keep their null.
func TestParamsNotNull_SharedProvider(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	humav2.Register(api, humav2.Operation{OperationID: "put-x", Method: http.MethodPut, Path: "/x"},
		func(context.Context, *struct {
			P    paramsProvided `query:"p"`
			Body paramsProvided
		}) (*struct{}, error) {
			return nil, nil
		})
	op := docOp(t, api, "/x", "put")
	if got := typeJSON(t, paramSchema(t, op, "query", "p")); got != `"array"` {
		t.Errorf("query p type = %s, want \"array\"", got)
	}
	if got := typeJSON(t, bodySchema(t, api, op)); got != `["array","null"]` {
		t.Errorf("body type = %s, want [\"array\",\"null\"]", got)
	}
	if !paramsProvidedSchema.Nullable {
		t.Error("the provider's schema lost Nullable")
	}
}

func TestParamsNotNull_AnyOfNullArm(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	humav2.Register(api, humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x"},
		func(context.Context, *struct {
			A paramsAnyOf `query:"a"`
		}) (*struct{}, error) {
			return nil, nil
		})
	s := paramSchema(t, docOp(t, api, "/x", "get"), "query", "a")
	if got, err := json.Marshal(s); err != nil || string(got) != `{"anyOf":[{"type":"string"}]}` {
		t.Errorf("query a schema = %s, want {\"anyOf\":[{\"type\":\"string\"}]}", got)
	}
	if len(paramsAnyOfSchema.AnyOf) != 2 || paramsAnyOfSchema.AnyOf[1].Type != "null" {
		t.Errorf("the provider's anyOf changed: %v", paramsAnyOfSchema.AnyOf)
	}
}

// TestParamsNotNull_Request pins that huma still parses and validates the
// parameters the hook rewrote.
func TestParamsNotNull_Request(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	var gotTags []string
	var gotIDs []int
	humav2.Register(api, humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x"},
		func(_ context.Context, in *struct {
			Tags []string `query:"tags"`
			IDs  []int    `query:"ids"`
		}) (*struct{}, error) {
			gotTags, gotIDs = in.Tags, in.IDs
			return nil, nil
		})
	resp := api.Get("/x?tags=a,b&ids=1,2")
	if resp.Code != http.StatusNoContent && resp.Code != http.StatusOK {
		t.Fatalf("GET /x = %d: %s", resp.Code, resp.Body.String())
	}
	if !reflect.DeepEqual(gotTags, []string{"a", "b"}) || !reflect.DeepEqual(gotIDs, []int{1, 2}) {
		t.Errorf("handler saw tags %v ids %v, want [a b] [1 2]", gotTags, gotIDs)
	}
}

func TestParamsNotNull_Downgrade(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	humav2.Register(api, humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x"},
		func(context.Context, *struct {
			Tags []string `query:"tags"`
		}) (*struct{}, error) {
			return nil, nil
		})
	b, err := api.OpenAPI().Downgrade()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	paths, _ := doc["paths"].(map[string]any)
	item, _ := paths["/x"].(map[string]any)
	s := paramSchema(t, item["get"].(map[string]any), "query", "tags")
	if _, ok := s["nullable"]; ok {
		t.Errorf("3.0 tags schema carries nullable: %v", s)
	}
	if s["type"] != "array" {
		t.Errorf("3.0 tags type = %v, want array", s["type"])
	}
}

// TestParamsNotNull_Template pins that a base template's parameter keeps its
// null: Op shares the template's *Param values and backing array.
func TestParamsNotNull_Template(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	schema := &humav2.Schema{Type: "array", Items: &humav2.Schema{Type: "string"}, Nullable: true}
	param := &humav2.Param{Name: "tags", In: "query", Schema: schema}
	base := humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x", Parameters: []*humav2.Param{param}}
	humav2.Register(api, Op(base), func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
	if got := typeJSON(t, paramSchema(t, docOp(t, api, "/x", "get"), "query", "tags")); got != `"array"` {
		t.Errorf("query tags type = %s, want \"array\"", got)
	}
	if base.Parameters[0] != param || param.Schema != schema || !schema.Nullable {
		t.Errorf("the template's parameter changed: %+v", base.Parameters[0])
	}
}
