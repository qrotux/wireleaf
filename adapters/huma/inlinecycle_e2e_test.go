package huma

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"

	"github.com/qrotux/wireleaf/apidoc"
)

// InlTree declares itself inline but reaches itself, so the reflector
// describes it as a component.
type InlTree struct {
	Name     string    `json:"name"`
	Children []InlTree `json:"children"`
}

func (InlTree) InlineJSONSchema() {}

// InlPair and InlPairArm reach each other through inline types only.
type InlPair struct {
	Arms []InlPairArm `json:"arms"`
}

type InlPairArm struct {
	Back *InlPair `json:"back"`
	N    int      `json:"n"`
}

func (InlPair) InlineJSONSchema()    {}
func (InlPairArm) InlineJSONSchema() {}

type inlTreeBody struct {
	Root InlTree `json:"root"`
	Pair InlPair `json:"pair"`
}

const (
	inlTreeComponent    = `{"properties":{"children":{"items":{"$ref":"#/components/schemas/InlTree"},"type":["array","null"]},"name":{"type":"string"}},"required":["name","children"],"type":"object"}`
	inlPairComponent    = `{"properties":{"arms":{"items":{"$ref":"#/components/schemas/InlPairArm"},"type":["array","null"]}},"required":["arms"],"type":"object"}`
	inlPairArmComponent = `{"properties":{"back":{"anyOf":[{"$ref":"#/components/schemas/InlPair"},{"enum":[null],"type":"null"}]},"n":{"format":"int64","type":"integer"}},"required":["back","n"],"type":"object"}`
)

// assertTyped fails unless the bridge owns name by want and serves it typed,
// so huma validates against it rather than passing an opaque fragment.
func assertTyped(t *testing.T, bridge *Registry, name string, want reflect.Type) {
	t.Helper()
	if got := bridge.TypeFromRef(apidoc.RefPrefix + name); got != want {
		t.Errorf("TypeFromRef(%s) = %v, want %v", name, got, want)
	}
	if s := bridge.SchemaFromRef(apidoc.RefPrefix + name); s == nil || s.Type != "object" {
		t.Errorf("%s is not served typed: %#v", name, s)
	}
}

// A self-reaching InlineJSONSchema type reached through a body field is
// served as a typed component the field references, and request validation
// descends through its recursion.
func TestInlineSelfReachServedAsComponent(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	api, bridge := substitutesAPI(t, nil)
	humav2.Register(api, humav2.Operation{OperationID: "put-tree", Method: http.MethodPut, Path: "/tree"},
		func(_ context.Context, in *struct{ Body inlTreeBody }) (*bodyOut[inlTreeBody], error) {
			return &bodyOut[inlTreeBody]{Body: in.Body}, nil
		})

	for name, want := range map[string]string{
		"InlTree":    inlTreeComponent,
		"InlPair":    inlPairComponent,
		"InlPairArm": inlPairArmComponent,
		"InlTreeBody": `{"properties":{"pair":{"$ref":"#/components/schemas/InlPair"},"root":{"$ref":"#/components/schemas/InlTree"}},` +
			`"required":["root","pair"],"type":"object"}`,
	} {
		if got := servedComponent(t, api, name); got != want {
			t.Errorf("%s:\n got  %s\n want %s", name, got, want)
		}
	}
	assertTyped(t, bridge, "InlTree", reflect.TypeFor[InlTree]())
	assertTyped(t, bridge, "InlPair", reflect.TypeFor[InlPair]())
	assertTyped(t, bridge, "InlPairArm", reflect.TypeFor[InlPairArm]())

	const pair = `"pair":{"arms":[{"n":1,"back":{"arms":[{"n":2,"back":null}]}}]}`
	ok := `{"root":{"name":"a","children":[{"name":"b","children":[{"name":"c","children":[]}]}]},` + pair + `}`
	if r := api.Put("/tree", strings.NewReader(ok)); r.Code != http.StatusOK {
		t.Fatalf("nested tree = %d: %s", r.Code, r.Body.String())
	}
	for _, bad := range []string{
		`{"root":{"name":"a","children":[{"name":"b","children":[{"name":1,"children":[]}]}]},` + pair + `}`,
		`{"root":{"name":"a","children":["b"]},` + pair + `}`,
		`{"root":{"name":"a","children":[]},"pair":{"arms":[{"n":1,"back":{"arms":[{"n":"2","back":null}]}}]}}`,
	} {
		if r := api.Put("/tree", strings.NewReader(bad)); r.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d (must be 422): %s", bad, r.Code, r.Body.String())
		}
	}
}

// A request and response body that is the self-reaching type, or a list of
// it, references the same typed component, whichever registration comes first.
func TestInlineSelfReachAsBody(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	register := map[string]func(humav2.API){
		"/one": func(api humav2.API) {
			humav2.Register(api, humav2.Operation{OperationID: "put-one", Method: http.MethodPut, Path: "/one"},
				func(_ context.Context, in *struct{ Body InlTree }) (*bodyOut[InlTree], error) {
					return &bodyOut[InlTree]{Body: in.Body}, nil
				})
		},
		"/list": func(api humav2.API) {
			humav2.Register(api, humav2.Operation{OperationID: "put-list", Method: http.MethodPut, Path: "/list"},
				func(_ context.Context, in *struct{ Body []InlTree }) (*bodyOut[[]InlTree], error) {
					return &bodyOut[[]InlTree]{Body: in.Body}, nil
				})
		},
	}
	for _, order := range [][]string{{"/one", "/list"}, {"/list", "/one"}} {
		t.Run(strings.TrimPrefix(order[0], "/")+"-first", func(t *testing.T) {
			api, bridge := substitutesAPI(t, nil)
			for _, path := range order {
				register[path](api)
			}
			doc := servedDoc(t, api)
			for path, want := range map[string]string{
				"/one":  `{"$ref":"#/components/schemas/InlTree"}`,
				"/list": `{"items":{"$ref":"#/components/schemas/InlTree"},"type":["array","null"]}`,
			} {
				for _, at := range [][]string{
					{"requestBody", "content", "application/json", "schema"},
					{"responses", "200", "content", "application/json", "schema"},
				} {
					var node any = doc
					for _, k := range append([]string{"paths", path, "put"}, at...) {
						m, ok := node.(map[string]any)
						if !ok {
							t.Fatalf("%s %s: no object at %q", path, at[0], k)
						}
						node = m[k]
					}
					if raw, _ := json.Marshal(node); string(raw) != want {
						t.Errorf("%s %s = %s, want %s", path, at[0], raw, want)
					}
				}
			}
			if got := servedComponent(t, api, "InlTree"); got != inlTreeComponent {
				t.Errorf("InlTree:\n got  %s\n want %s", got, inlTreeComponent)
			}
			assertTyped(t, bridge, "InlTree", reflect.TypeFor[InlTree]())

			const tree = `{"name":"a","children":[{"name":"b","children":[]}]}`
			for path, body := range map[string]string{"/one": tree, "/list": "[" + tree + "]"} {
				if r := api.Put(path, strings.NewReader(body)); r.Code != http.StatusOK {
					t.Errorf("%s nested tree = %d: %s", path, r.Code, r.Body.String())
				}
			}
			const bad = `{"name":"a","children":[{"name":1,"children":[]}]}`
			for path, body := range map[string]string{"/one": bad, "/list": "[" + bad + "]"} {
				if r := api.Put(path, strings.NewReader(body)); r.Code != http.StatusUnprocessableEntity {
					t.Errorf("%s wrong-typed child = %d (must be 422): %s", path, r.Code, r.Body.String())
				}
			}
		})
	}
}
