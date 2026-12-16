package compat

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

type compPointerElem struct {
	Anon []*struct {
		X int `json:"x"`
	} `json:"anon" component:"K"`
	Raw      []*json.RawMessage `json:"raw" component:"K"`
	Declared []*elemNullFirst   `json:"declared" component:"K"`
}

// A pointer element wraps its $ref once, whether or not its target carried a
// null.
func TestComponentTagPointerElement(t *testing.T) {
	want := `{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/K"},{"type":"null","enum":[null]}]}}`
	checkCompProps(t, reflectComp(t, compPointerElem{}), "compPointerElem", []compPropWant{
		{"anon", want, true},
		{"raw", want, true},
		{"declared", want, true},
	})
}

func reflectComp(t *testing.T, holder any) map[string]*apidoc.IRNode {
	t.Helper()
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeOf(holder)}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	return out
}

type compPropWant struct {
	prop     string
	want     string
	required bool
}

func checkCompProps(t *testing.T, out map[string]*apidoc.IRNode, comp string, rows []compPropWant) {
	t.Helper()
	for _, r := range rows {
		if got := propJSON(t, out, comp, r.prop); got != r.want {
			t.Errorf("%s.%s:\n got  %s\n want %s", comp, r.prop, got, r.want)
		}
		if p, _ := propOf(out[comp], r.prop); p.Required != r.required {
			t.Errorf("%s.%s: required = %v, want %v", comp, r.prop, p.Required, r.required)
		}
	}
}
