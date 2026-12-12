package huma

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
)

type CompatRef struct {
	ID string `json:"id"`
}

type CompatNote struct {
	Title  string     `json:"title"`
	Parent *CompatRef `json:"parent"`
}

type CompatPong struct {
	OK bool `json:"ok"`
}

// assertGolden compares the served document with the fixture byte for byte.
func assertGolden(t *testing.T, got []byte, file string) {
	t.Helper()
	want, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("document drifted from %s:\n got: %s\nwant: %s", file, got, want)
	}
}

// the goldens pin the document an API serves when no option is set; an unrelated change must leave these bytes intact.
func TestDocumentBytesUnchangedWithoutOptions(t *testing.T) {
	t.Run("graph", func(t *testing.T) {
		_, h := edgeAPI(t)
		resp := h.Get("/openapi.json")
		if resp.Code != http.StatusOK {
			t.Fatalf("GET /openapi.json: %d", resp.Code)
		}
		assertGolden(t, resp.Body.Bytes(), "testdata/compat_graph.golden.json")
	})

	t.Run("nograph", func(t *testing.T) {
		cfg := NewConfig("Compat", "1.0.0")
		_, api := humatest.New(t, cfg)

		type noteInput struct {
			ID   string `path:"id"`
			Body CompatNote
		}
		type noteOutput struct{ Body CompatNote }
		humav2.Register(api, Op(humav2.Operation{OperationID: "put-note", Method: http.MethodPut, Path: "/notes/{id}"},
			Errors(ErrorDef{404, "NOTE_NOT_FOUND", "no such note"})),
			func(_ context.Context, i *noteInput) (*noteOutput, error) { return &noteOutput{Body: i.Body}, nil })

		type pongOutput struct{ Body CompatPong }
		humav2.Register(api, humav2.Operation{OperationID: "ping", Method: http.MethodGet, Path: "/ping"},
			func(_ context.Context, _ *struct{}) (*pongOutput, error) { return &pongOutput{}, nil })

		type rawInput struct{ RawBody []byte }
		humav2.Register(api, humav2.Operation{OperationID: "post-raw", Method: http.MethodPost, Path: "/raw"},
			func(_ context.Context, _ *rawInput) (*pongOutput, error) { return &pongOutput{}, nil })
		ApplyRequestBodyDoc(api.OpenAPI(), "POST", "/raw", reflect.TypeFor[CompatNote]())

		resp := api.Get("/openapi.json")
		if resp.Code != http.StatusOK {
			t.Fatalf("GET /openapi.json: %d", resp.Code)
		}
		assertGolden(t, resp.Body.Bytes(), "testdata/compat_nograph.golden.json")
	})
}

// the document's component schemas accept what the included-edge responses really carry.
func TestIncludedEdgeValidatesAgainstDocument(t *testing.T) {
	a, h := edgeAPI(t)
	for _, c := range []struct{ path, component, edge string }{
		{"/books/b1?include=author", "Book", "author"},
		{"/authors/a1?include=books", "Author", "books"},
	} {
		resp := h.Get(c.path)
		if resp.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", c.path, resp.Code, resp.Body)
		}
		var env struct {
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &env); err != nil {
			t.Fatalf("decode %s: %v", c.path, err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(env.Data, &fields); err != nil {
			t.Fatalf("decode data of %s: %v", c.path, err)
		}
		// The edge is optional in the schema, so the validator alone cannot tell it was hydrated.
		if v, ok := fields[c.edge]; !ok || string(v) == "null" {
			t.Errorf("%s: edge %q is not hydrated: %s", c.path, c.edge, env.Data)
		}
		data, err := json.Marshal(env.Data)
		if err != nil {
			t.Fatal(err)
		}
		if err := docValidator(t, a.Components(), c.component).Validate(data); err != nil {
			t.Errorf("%s: %v\nbody: %s", c.path, err, data)
		}
	}
}
