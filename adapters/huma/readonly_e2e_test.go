package huma

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
)

type ReadOnlyMeta struct {
	Rev int `json:"rev"`
}

type ReadOnlyBody struct {
	ID   string       `json:"id" readOnly:"true"`
	Meta ReadOnlyMeta `json:"meta" readOnly:"true"`
	Name string       `json:"name"`
}

// readOnlyAPI registers GET /thing returning ReadOnlyBody and POST /thing
// recording the decoded body into the returned pointer.
func readOnlyAPI(t *testing.T) (humatest.TestAPI, *ReadOnlyBody) {
	t.Helper()
	_, api := humatest.New(t, NewConfig("readonly", "1.0.0"))
	got := new(ReadOnlyBody)
	humav2.Register(api, humav2.Operation{OperationID: "get-thing", Method: http.MethodGet, Path: "/thing"},
		func(_ context.Context, _ *struct{}) (*struct{ Body ReadOnlyBody }, error) {
			return &struct{ Body ReadOnlyBody }{Body: ReadOnlyBody{ID: "x", Meta: ReadOnlyMeta{Rev: 1}, Name: "a"}}, nil
		})
	humav2.Register(api, humav2.Operation{OperationID: "post-thing", Method: http.MethodPost, Path: "/thing"},
		func(_ context.Context, in *struct{ Body ReadOnlyBody }) (*struct{}, error) {
			*got = in.Body
			return nil, nil
		})
	return api, got
}

// Pins OAS 3.1.1 §4.8.24.3.2: a readOnly property stays required in the one
// shared component, so a GET response still has to carry it.
func TestReadOnlyStaysRequiredInDocument(t *testing.T) {
	api, _ := readOnlyAPI(t)
	resp := api.Get("/openapi.json")
	if resp.Code != http.StatusOK {
		t.Fatalf("GET /openapi.json: %d", resp.Code)
	}
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Required   []string                   `json:"required"`
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode document: %v", err)
	}
	body, ok := doc.Components.Schemas["ReadOnlyBody"]
	if !ok {
		t.Fatalf("no ReadOnlyBody component: %s", resp.Body)
	}
	for _, name := range []string{"id", "meta"} {
		if !slices.Contains(body.Required, name) {
			t.Errorf("ReadOnlyBody.required = %v, want it to contain %q", body.Required, name)
		}
		var prop struct {
			ReadOnly bool `json:"readOnly"`
		}
		if err := json.Unmarshal(body.Properties[name], &prop); err != nil {
			t.Fatalf("decode ReadOnlyBody.properties.%s: %v", name, err)
		}
		if !prop.ReadOnly {
			t.Errorf("ReadOnlyBody.properties.%s = %s, want readOnly: true on the property schema", name, body.Properties[name])
		}
	}
}

// huma skips required for a readOnly property in a request only when readOnly
// sits on the property schema itself, next to a $ref, not on the component or
// inside an allOf arm.
func TestReadOnlyNotRequiredInRequest(t *testing.T) {
	api, _ := readOnlyAPI(t)
	resp := api.Post("/thing", strings.NewReader(`{"name":"a"}`))
	if !isSuccess(resp.Code) {
		t.Errorf(`{"name":"a"} = %d, want 2xx: %s`, resp.Code, resp.Body)
	}
}

// A server may ignore readOnly in a request, so a sent value reaches the handler
// instead of being dropped or rejected.
func TestReadOnlyValuePassedToHandler(t *testing.T) {
	api, got := readOnlyAPI(t)
	resp := api.Post("/thing", strings.NewReader(`{"id":"x","meta":{"rev":7},"name":"a"}`))
	if !isSuccess(resp.Code) {
		t.Fatalf("POST /thing = %d, want 2xx: %s", resp.Code, resp.Body)
	}
	want := ReadOnlyBody{ID: "x", Meta: ReadOnlyMeta{Rev: 7}, Name: "a"}
	if *got != want {
		t.Errorf("handler saw %+v, want %+v", *got, want)
	}
}
