package huma

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

type NoteRef struct {
	ID string `json:"id"`
}

type NoteBody struct {
	Title   string   `json:"title"`
	Comment string   `json:"comment" note:"optional"`
	Parent  *NoteRef `json:"parent"`
}

type NoteInput struct {
	Title string `json:"title"`
}

type NoteRawResult struct {
	Size int `json:"size"`
}

// the service has no graph: a reflector policy, one application error type, an ordinary mux.
func TestGraphlessServiceOnServeMux(t *testing.T) {
	swapNewError(t)

	optionalByTag := func(f reflect.StructField) apidoc.Verdict {
		if f.Tag.Get("note") == "optional" {
			return apidoc.VerdictOptional
		}
		return apidoc.DefaultNullability(f)
	}
	cfg := NewConfig("Notes", "1.0.0",
		WithReflector(&reflector.Reflector{Nullability: optionalByTag, CloseObjects: true}),
		WithErrorType(reflect.TypeFor[NoteError]()))
	mux := http.NewServeMux()
	api := humago.New(mux, cfg)

	type noteIDInput struct {
		ID string `path:"id"`
	}
	type putInput struct {
		ID   string `path:"id"`
		Body NoteBody
	}
	type noteOutput struct{ Body NoteBody }
	type rawInput struct{ RawBody []byte }
	type rawOutput struct{ Body NoteRawResult }

	humav2.Register(api, Op(humav2.Operation{OperationID: "get-note", Method: http.MethodGet, Path: "/notes/{id}"},
		Errors(ErrorDef{404, "NOTE_NOT_FOUND", "no such note"})),
		func(_ context.Context, i *noteIDInput) (*noteOutput, error) {
			return &noteOutput{Body: NoteBody{Title: i.ID}}, nil
		})
	humav2.Register(api, humav2.Operation{OperationID: "put-note", Method: http.MethodPut, Path: "/notes/{id}"},
		func(_ context.Context, i *putInput) (*noteOutput, error) { return &noteOutput{Body: i.Body}, nil })
	humav2.Register(api, humav2.Operation{OperationID: "post-raw", Method: http.MethodPost, Path: "/notes/raw"},
		func(_ context.Context, i *rawInput) (*rawOutput, error) {
			return &rawOutput{Body: NoteRawResult{Size: len(i.RawBody)}}, nil
		})
	ApplyRequestBodyDoc(api.OpenAPI(), http.MethodPost, "/notes/raw", reflect.TypeFor[NoteInput]())

	do := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	components := BridgeOf(cfg.OpenAPI).Components()
	schema := func(name string) map[string]any {
		t.Helper()
		s, ok := components.Get(name)
		if !ok {
			t.Fatalf("component %q missing", name)
		}
		return s.Map()
	}
	docRec := do(http.MethodGet, "/openapi.json", "")
	var doc map[string]any
	if err := json.Unmarshal(docRec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode document: %v", err)
	}
	at := func(v any, keys ...string) any {
		for _, k := range keys {
			m, _ := v.(map[string]any)
			v = m[k]
		}
		return v
	}

	t.Run("policy", func(t *testing.T) {
		if got := toStrings(schema("NoteBody")["required"]); !slices.Equal(got, []string{"title", "parent"}) {
			t.Errorf("NoteBody.required = %v, want [title parent]", got)
		}
	})

	t.Run("nullable ref", func(t *testing.T) {
		want := map[string]any{"anyOf": []any{
			map[string]any{"$ref": "#/components/schemas/NoteRef"},
			map[string]any{"type": "null", "enum": []any{nil}},
		}}
		if got := at(schema("NoteBody"), "properties", "parent"); !reflect.DeepEqual(got, want) {
			t.Errorf("parent = %#v, want %#v", got, want)
		}
		rec := do(http.MethodGet, "/notes/n1", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET: %d %s", rec.Code, rec.Body)
		}
		if err := docValidator(t, components, "NoteBody").Validate(rec.Body.Bytes()); err != nil {
			t.Errorf("response does not validate: %v\n%s", err, rec.Body)
		}
	})

	t.Run("one Error", func(t *testing.T) {
		schemas, _ := at(doc, "components", "schemas").(map[string]any)
		if _, ok := schemas["Error"]; !ok {
			t.Errorf("Error component missing")
		}
		for _, n := range []string{"ErrorModel", "NoteError"} {
			if _, ok := schemas[n]; ok {
				t.Errorf("component %s present", n)
			}
		}
		const ref = "#/components/schemas/Error"
		if got := at(doc, "paths", "/notes/{id}", "get", "responses", "404", "content", "application/json", "schema", "$ref"); got != ref {
			t.Errorf("GET 404 $ref = %v, want %s", got, ref)
		}
		if got := at(doc, "paths", "/notes/{id}", "put", "responses", "default", "content", "application/json", "schema", "$ref"); got != ref {
			t.Errorf("PUT default $ref = %v, want %s", got, ref)
		}
		rec := do(http.MethodPut, "/notes/n1", `{"title":5,"parent":null}`)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("PUT title=5: %d %s", rec.Code, rec.Body)
		}
		if err := docValidator(t, components, "Error").Validate(rec.Body.Bytes()); err != nil {
			t.Errorf("error body does not validate: %v\n%s", err, rec.Body)
		}
	})

	t.Run("raw body", func(t *testing.T) {
		got := at(doc, "paths", "/notes/raw", "post", "requestBody", "content", "application/json", "schema", "$ref")
		if got != "#/components/schemas/NoteInput" {
			t.Errorf("request body $ref = %v, want NoteInput", got)
		}
		if rec := do(http.MethodPost, "/notes/raw", "not json"); rec.Code != http.StatusOK {
			t.Errorf("POST not json: %d %s, want 200", rec.Code, rec.Body)
		}
	})

	t.Run("closed objects", func(t *testing.T) {
		if got := schema("NoteBody")["additionalProperties"]; got != false {
			t.Errorf("NoteBody.additionalProperties = %v, want false", got)
		}
		if got := schema("Error")["additionalProperties"]; got != false {
			t.Errorf("Error.additionalProperties = %v, want false", got)
		}
		rec := do(http.MethodGet, "/notes/n1", "")
		var m map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		m["extra"] = 1
		extra, _ := json.Marshal(m)
		if err := docValidator(t, components, "NoteBody").Validate(extra); err == nil {
			t.Errorf("response with an extra key validates: %s", extra)
		}
		if rec := do(http.MethodPut, "/notes/x", `{"title":"a","parent":null}`); rec.Code != http.StatusOK {
			t.Errorf("PUT valid body: %d %s, want 200", rec.Code, rec.Body)
		}
		if rec := do(http.MethodPut, "/notes/n1", `{"title":"a","parent":null,"extra":1}`); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("PUT extra key: %d %s, want 422", rec.Code, rec.Body)
		}
	})

	t.Run("service routes", func(t *testing.T) {
		if docRec.Code != http.StatusOK {
			t.Errorf("GET /openapi.json: %d", docRec.Code)
		}
	})
}
