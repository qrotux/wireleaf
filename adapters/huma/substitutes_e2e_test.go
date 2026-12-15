package huma

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/adapters/huma/internal/collide"
	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

// SubNullText writes null when not Valid, the way a database null type does.
type SubNullText struct {
	S     string
	Valid bool
}

func (n SubNullText) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return []byte("null"), nil
	}
	return json.Marshal(n.S)
}

func (n *SubNullText) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*n = SubNullText{}
		return nil
	}
	n.Valid = true
	return json.Unmarshal(b, &n.S)
}

type SubTextBody struct {
	Note SubNullText `json:"note"`
}

// SubTarget is the As of SubRef: a named struct component reached only through SubRef.
type SubTarget struct {
	Name string `json:"name"`
}

type SubRef struct{ t SubTarget }

func (r SubRef) MarshalJSON() ([]byte, error) { return json.Marshal(r.t) }

func (r *SubRef) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &r.t) }

type SubRefBody struct {
	Ref SubRef `json:"ref"`
}

func substitutesAPI(t *testing.T, subs map[reflect.Type]reflector.Substitute) (humatest.TestAPI, *Registry) {
	t.Helper()
	cfg := NewConfig("t", "1", WithReflector(&reflector.Reflector{Substitutes: subs}))
	_, api := humatest.New(t, cfg)
	return api, BridgeOf(cfg.OpenAPI)
}

func TestSubstituteNullTextPassesRequestValidation(t *testing.T) {
	api, _ := substitutesAPI(t, map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[SubNullText](): {As: reflect.TypeFor[string](), Null: true},
	})
	humav2.Register(api, humav2.Operation{OperationID: "put-text", Method: http.MethodPut, Path: "/text"},
		func(_ context.Context, in *struct{ Body SubTextBody }) (*bodyOut[SubTextBody], error) {
			return &bodyOut[SubTextBody]{Body: in.Body}, nil
		})

	for _, body := range []string{`{"note":null}`, `{"note":"x"}`} {
		if r := api.Put("/text", strings.NewReader(body)); r.Code != http.StatusOK {
			t.Fatalf("%s = %d: %s", body, r.Code, r.Body.String())
		}
	}
	if r := api.Put("/text", strings.NewReader(`{"note":1}`)); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf(`{"note":1} = %d (must be 422): %s`, r.Code, r.Body.String())
	}
}

// An As component reached only through its substituted type gets its owner, so
// it is served typed and validated rather than opaque.
func TestSubstituteAsComponentIsServedWithItsSchema(t *testing.T) {
	api, bridge := substitutesAPI(t, map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[SubRef](): {As: reflect.TypeFor[SubTarget]()},
	})
	humav2.Register(api, humav2.Operation{OperationID: "put-ref", Method: http.MethodPut, Path: "/ref"},
		func(_ context.Context, in *struct{ Body SubRefBody }) (*bodyOut[SubRefBody], error) {
			return &bodyOut[SubRefBody]{Body: in.Body}, nil
		})

	if got := bridge.TypeFromRef(apidoc.RefPrefix + "SubTarget"); got != reflect.TypeFor[SubTarget]() {
		t.Fatalf("TypeFromRef(SubTarget) = %v, want %v", got, reflect.TypeFor[SubTarget]())
	}
	if s := bridge.SchemaFromRef(apidoc.RefPrefix + "SubTarget"); s == nil || s.Type != "object" {
		t.Fatalf("SubTarget is not served typed: %#v", s)
	}
	if _, ok := bridge.Components().Get("SubRef"); ok {
		t.Fatal("SubRef became a component")
	}
	if r := api.Put("/ref", strings.NewReader(`{"ref":{"name":"x"}}`)); r.Code != http.StatusOK {
		t.Fatalf("valid ref = %d: %s", r.Code, r.Body.String())
	}
	r := api.Put("/ref", strings.NewReader(`{"ref":{}}`))
	if r.Code != http.StatusUnprocessableEntity || !strings.Contains(r.Body.String(), "expected required property name to be present") {
		t.Fatalf("ref without name = %d (must be 422 naming the property): %s", r.Code, r.Body.String())
	}
}

type subCollideBody struct {
	A Addr          `json:"a"`
	K collide.Addr  `json:"k"`
	R *subRootTwice `json:"r"`
}

type subRootTwice struct {
	Name string `json:"name"`
}

type stubSubstituter map[reflect.Type]reflector.Substitute

func (s stubSubstituter) SubstituteOf(t reflect.Type) (reflector.Substitute, bool) {
	sub, ok := s[apidoc.DerefType(t)]
	return sub, ok
}

func TestAuxTypesSkipsSubstitutedTypes(t *testing.T) {
	addr, kAddr := reflect.TypeFor[Addr](), reflect.TypeFor[collide.Addr]()

	if got := auxTypes(reflect.TypeFor[subCollideBody](), nil)["Addr"]; !slices.Contains(got, kAddr) {
		t.Fatalf("without a substituter Addr candidates = %v, want collide.Addr among them", got)
	}

	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{kAddr: {As: reflect.TypeFor[string]()}}}
	if got := auxTypes(reflect.TypeFor[subCollideBody](), r)["Addr"]; !slices.Equal(got, []reflect.Type{addr}) {
		t.Fatalf("Addr candidates = %v, want only %v", got, addr)
	}

	// A substituted type reached by a field walks as its As; the root walks by its own fields.
	stub := stubSubstituter{
		reflect.TypeFor[subCollideBody](): {As: reflect.TypeFor[string]()},
		reflect.TypeFor[subRootTwice]():   {As: reflect.TypeFor[SubTarget]()},
	}
	got := auxTypes(reflect.TypeFor[subCollideBody](), stub)
	if _, ok := got["subRootTwice"]; ok {
		t.Fatalf("substituted subRootTwice is a candidate: %v", got)
	}
	for _, n := range []string{"subCollideBody", "SubTarget"} {
		if len(got[n]) != 1 {
			t.Fatalf("candidates of %s = %v, want one", n, got[n])
		}
	}
}
