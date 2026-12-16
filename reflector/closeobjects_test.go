package reflector_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

type CloseLeaf struct {
	Label string `json:"label"`
}

type CloseTop struct {
	Leaf   CloseLeaf            `json:"leaf"`
	Maybe  *CloseLeaf           `json:"maybe"`
	List   []CloseLeaf          `json:"list"`
	ByKey  map[string]CloseLeaf `json:"byKey"`
	Free   map[string]any       `json:"free"`
	Empty  struct{}             `json:"empty"`
	Inline struct {
		N int `json:"n"`
	} `json:"inline"`
}

var closedComponents = map[string]string{
	"CloseLeaf": `{"type":"object","properties":{"label":{"type":"string"}},"required":["label"],"additionalProperties":false}`,
	"CloseTop":  `{"type":"object","properties":{"leaf":{"$ref":"#/components/schemas/CloseLeaf"},"maybe":{"anyOf":[{"$ref":"#/components/schemas/CloseLeaf"},{"type":"null","enum":[null]}]},"list":{"type":["array","null"],"items":{"$ref":"#/components/schemas/CloseLeaf"}},"byKey":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/CloseLeaf"}},"free":{"type":["object","null"],"additionalProperties":{}},"empty":{"type":"object","additionalProperties":false},"inline":{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"],"additionalProperties":false}},"required":["leaf","maybe","list","byKey","free","empty","inline"],"additionalProperties":false}`,
}

func reflectCloseTop(t *testing.T, r *reflector.Reflector) map[string]*apidoc.IRNode {
	t.Helper()
	out, err := r.ReflectComponents([]reflect.Type{reflect.TypeFor[CloseTop]()}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	if len(out) != len(closedComponents) {
		t.Fatalf("components = %d, want %d", len(out), len(closedComponents))
	}
	return out
}

func assertComponentBytes(t *testing.T, out map[string]*apidoc.IRNode, want map[string]string) {
	t.Helper()
	for name, w := range want {
		n, ok := out[name]
		if !ok {
			t.Fatalf("component %q missing", name)
		}
		got, err := json.Marshal(n)
		if err != nil {
			t.Fatalf("marshal %s: %v", name, err)
		}
		if string(got) != w {
			t.Errorf("%s bytes differ\n got: %s\nwant: %s", name, got, w)
		}
	}
}

func TestCloseObjectsClosesEveryReflectedObject(t *testing.T) {
	assertComponentBytes(t, reflectCloseTop(t, &reflector.Reflector{CloseObjects: true}), closedComponents)
}

func TestCloseObjectsIsOffByDefault(t *testing.T) {
	want := map[string]string{}
	for name, b := range closedComponents {
		want[name] = strings.ReplaceAll(b, `,"additionalProperties":false`, "")
	}
	if n := strings.Count(closedComponents["CloseTop"], `,"additionalProperties":false`); n != 3 {
		t.Fatalf("CloseTop expectation closes %d objects, want 3", n)
	}
	assertComponentBytes(t, reflectCloseTop(t, &reflector.Reflector{}), want)
}

func TestCloseObjectsPassClonesSharedNodes(t *testing.T) {
	object := func(props ...apidoc.Prop) *apidoc.IRNode {
		return &apidoc.IRNode{Kind: apidoc.KindObject, Types: []string{"object"}, Props: append([]apidoc.Prop{}, props...)}
	}
	shared := object()
	a := object(apidoc.Prop{Name: "s", Schema: shared})
	b := object(apidoc.Prop{Name: "s", Schema: shared})

	ca := reflector.CloseObjectsPass(a)
	if shared.AdditionalProperties != nil || a.AdditionalProperties != nil {
		t.Fatalf("the pass wrote to its input: shared=%v a=%v", shared.AdditionalProperties, a.AdditionalProperties)
	}
	if ca.Props[0].Schema == shared {
		t.Fatal("the result shares the input's child node")
	}
	if ca.AdditionalProperties != false || ca.Props[0].Schema.AdditionalProperties != false {
		t.Fatalf("result not closed: top=%v child=%v", ca.AdditionalProperties, ca.Props[0].Schema.AdditionalProperties)
	}
	if b.Props[0].Schema != shared {
		t.Fatal("the pass rewired another tree's child")
	}

	open := object()
	open.AdditionalProperties = true
	if got := reflector.CloseObjectsPass(open).AdditionalProperties; got != true {
		t.Fatalf("open object: additionalProperties = %v, want true", got)
	}

	inner := object()
	m := object()
	m.AdditionalProperties = inner
	cm := reflector.CloseObjectsPass(m)
	ci, ok := cm.AdditionalProperties.(*apidoc.IRNode)
	if !ok || ci == inner || ci.AdditionalProperties != false {
		t.Fatalf("map value not closed in a fresh node: %#v", cm.AdditionalProperties)
	}
	if inner.AdditionalProperties != nil || m.AdditionalProperties != inner {
		t.Fatal("the pass wrote to the map node's input")
	}
}
