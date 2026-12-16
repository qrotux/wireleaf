package huma

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
)

type nullFormItem struct {
	ID string `json:"id"`
}

type nullFormListInput struct {
	Body []*nullFormItem
}

type nullFormListOutput struct {
	Body []*nullFormItem
}

func plainNullArms(v any, path string, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		if x["type"] == "null" {
			if _, ok := x["enum"]; !ok {
				*out = append(*out, path)
			}
		}
		for k, c := range x {
			plainNullArms(c, path+"/"+k, out)
		}
	case []any:
		for i, c := range x {
			plainNullArms(c, fmt.Sprintf("%s/%d", path, i), out)
		}
	}
}

// TestNoPlainNullArmHuma pins that the served document, components and
// operation-level schemas alike, has no bare {"type":"null","enum":[null]} schema.
func TestNoPlainNullArmHuma(t *testing.T) {
	a, h := edgeAPI(t)
	Register(a, humav2.Operation{OperationID: "put-items", Method: http.MethodPut, Path: "/items"},
		func(_ context.Context, i *nullFormListInput) (*nullFormListOutput, error) {
			return &nullFormListOutput{Body: i.Body}, nil
		})

	resp := h.Get("/openapi.json")
	if resp.Code != http.StatusOK {
		t.Fatalf("GET /openapi.json: %d", resp.Code)
	}
	var doc map[string]any
	if err := json.Unmarshal(resp.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	var bad []string
	plainNullArms(doc, "", &bad)
	for _, p := range bad {
		t.Errorf("plain null arm at %s", p)
	}
	paths, _ := doc["paths"].(map[string]any)
	if _, ok := paths["/items"]; !ok {
		t.Fatalf("operation /items missing from the document")
	}
	var found bool
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if x["type"] == "null" {
				found = true
			}
			for _, c := range x {
				walk(c)
			}
		case []any:
			for _, c := range x {
				walk(c)
			}
		}
	}
	walk(paths["/items"])
	if !found {
		t.Errorf("the /items operation carries no null arm, so the scan did not reach an inline one")
	}
}
