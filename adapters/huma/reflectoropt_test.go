package huma

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/include"
	"github.com/qrotux/wireleaf/reflector"
)

type spyReflector struct {
	inner apidoc.Reflector
	seen  []reflect.Type
}

func (s *spyReflector) ReflectComponents(types []reflect.Type, overrides map[reflect.Type]string) (map[string]*apidoc.IRNode, error) {
	s.seen = append(s.seen, types...)
	return s.inner.ReflectComponents(types, overrides)
}

func newSpy() *spyReflector {
	allOptional := func(reflect.StructField) apidoc.Verdict { return apidoc.VerdictOptional }
	return &spyReflector{inner: &reflector.Reflector{Nullability: allOptional}}
}

func TestWithReflectorDrivesTheBridge(t *testing.T) {
	spy := newSpy()
	cfg := NewConfig("t", "1", WithReflector(spy))
	_, api := humatest.New(t, cfg)
	humav2.Register(api, humav2.Operation{
		OperationID: "put-thing", Method: http.MethodPut, Path: "/thing",
	}, func(ctx context.Context, in *e2eInput) (*e2eOutput, error) {
		return &e2eOutput{Body: in.Body}, nil
	})

	frag, ok := BridgeOf(cfg.OpenAPI).Components().Get("E2EBody")
	if !ok {
		t.Fatal("E2EBody component missing")
	}
	if _, has := frag.Map()["required"]; has {
		t.Fatalf("E2EBody has required despite the all-optional policy: %v", frag.Map())
	}
	if !slices.Contains(spy.seen, reflect.TypeFor[E2EBody]()) {
		t.Fatalf("spy did not see E2EBody: %v", spy.seen)
	}
}

func TestNewEmitsTheGraphWithTheConfiguredReflector(t *testing.T) {
	spy := newSpy()
	a := New(inputsGraph(t), include.Options{}, "t", "1", WithConfig(WithReflector(spy)))

	frag, ok := a.Components().Get("Book")
	if !ok {
		t.Fatal("Book component missing")
	}
	if _, has := frag.Map()["required"]; has {
		t.Fatalf("Book has required despite the all-optional policy: %v", frag.Map())
	}
	if !slices.Contains(spy.seen, reflect.TypeFor[BookWireT]()) {
		t.Fatalf("spy did not see BookWireT: %v", spy.seen)
	}
}

func TestNewHandsOneReflectorToTheBridge(t *testing.T) {
	spy := newSpy()
	a := New(inputsGraph(t), include.Options{}, "t", "1", WithConfig(WithReflector(spy)))
	if BridgeOf(a.Config().OpenAPI).r != apidoc.Reflector(spy) {
		t.Fatal("the bridge does not hold the configured reflector")
	}

	d := New(inputsGraph(t), include.Options{}, "t", "1")
	if _, ok := BridgeOf(d.Config().OpenAPI).r.(*reflector.Reflector); !ok {
		t.Fatalf("default bridge reflector = %T, want *reflector.Reflector", BridgeOf(d.Config().OpenAPI).r)
	}
}

func TestWithReflectorNilIsTheDefault(t *testing.T) {
	cfg := NewConfig("t", "1", WithReflector(nil))
	r, ok := BridgeOf(cfg.OpenAPI).r.(*reflector.Reflector)
	if !ok || r == nil {
		t.Fatalf("bridge reflector = %T, want non-nil *reflector.Reflector", BridgeOf(cfg.OpenAPI).r)
	}
}

type NilAsNullBody struct {
	Name string   `json:"name"`
	Tags []string `json:"tags"`
}

type nilAsNullIn struct{ Body NilAsNullBody }

func nilAsNullBodySchema(t *testing.T, opts ...ConfigOpt) map[string]any {
	t.Helper()
	cfg := NewConfig("t", "1", opts...)
	_, api := humatest.New(t, cfg)
	humav2.Register(api, humav2.Operation{
		OperationID: "put-tags", Method: http.MethodPut, Path: "/tags",
	}, func(context.Context, *nilAsNullIn) (*struct{}, error) { return nil, nil })
	frag, ok := BridgeOf(cfg.OpenAPI).Components().Get("NilAsNullBody")
	if !ok {
		t.Fatal("NilAsNullBody component missing")
	}
	return frag.Map()
}

func TestWithReflectorNilAsNull(t *testing.T) {
	got := nilAsNullBodySchema(t, WithReflector(&reflector.Reflector{Nullability: apidoc.NilAsNull(nil)}))
	def := nilAsNullBodySchema(t)

	props, ok := got["properties"].(map[string]any)
	if !ok {
		t.Fatalf("NilAsNullBody has no properties: %v", got)
	}
	tags, err := json.Marshal(props["tags"])
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"items":{"type":"string"},"type":["array","null"]}`; string(tags) != want {
		t.Errorf("tags = %s, want %s", tags, want)
	}
	if !reflect.DeepEqual(got["required"], def["required"]) {
		t.Errorf("required = %v, want the default reflector's %v", got["required"], def["required"])
	}
}
