package compat

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

type virtualHolder struct {
	V jsonschema.Struct `json:"v"`
}

type embedsVirtual struct {
	jsonschema.Struct
}

type embedsVirtualHolder struct {
	V embedsVirtual `json:"v"`
}

// A jsonschema.Struct value carries its schema in the value, not in a Go
// type, so it has no component name and is refused, plain or embedded.
func TestEngineNamedDefinitionKeepsItsName(t *testing.T) {
	for _, c := range []struct {
		holder any
		path   string
	}{
		{virtualHolder{}, "virtualHolder.v"},
		{embedsVirtualHolder{}, "embedsVirtual.Struct"},
	} {
		ht := reflect.TypeOf(c.holder)
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{ht}, nil)
		want := "reflector: " + c.path + ": jsonschema.Struct is not supported; declare a named Go type"
		if err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", ht, err, want)
		}
	}
}

type elemNullFirst string

func (elemNullFirst) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.Null)
	s.AddType(jsonschema.String)
	return s, nil
}

type elemPlainExp string

func (elemPlainExp) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.String)
	return s, nil
}

type elemCode string

func (elemCode) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.Null)
	s.AddType(jsonschema.String)
	s.Enum = []any{"a", "b"}
	return s, nil
}

type elemIDs []*string

func (elemIDs) JSONSchema() (jsonschema.Schema, error) {
	var item, s jsonschema.Schema
	item.AddType(jsonschema.String)
	s.AddType(jsonschema.Array)
	s.Items = &jsonschema.Items{SchemaOrBool: &jsonschema.SchemaOrBool{TypeObject: &item}}
	return s, nil
}

// arrayOf wraps one item schema in an array schema.
func arrayOf(item jsonschema.Schema) jsonschema.Schema {
	var s jsonschema.Schema
	s.AddType(jsonschema.Array)
	s.Items = &jsonschema.Items{SchemaOrBool: &jsonschema.SchemaOrBool{TypeObject: &item}}
	return s
}

type elemGrid [][]*int

func (elemGrid) JSONSchema() (jsonschema.Schema, error) {
	var i jsonschema.Schema
	i.AddType(jsonschema.Integer)
	return arrayOf(arrayOf(i)), nil
}

type elemPtrRecv []*string

func (*elemPtrRecv) JSONSchema() (jsonschema.Schema, error) {
	var i jsonschema.Schema
	i.AddType(jsonschema.String)
	return arrayOf(i), nil
}

type elemRawVal []*string

func (elemRawVal) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"array","items":{"type":"string"}}`), nil
}

type elemRawPtr []*string

func (*elemRawPtr) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"array","items":{"type":"string"}}`), nil
}

type elemExpStruct struct {
	L []*string `json:"l"`
}

func (elemExpStruct) JSONSchema() (jsonschema.Schema, error) {
	var i, s jsonschema.Schema
	i.AddType(jsonschema.String)
	l := arrayOf(i)
	s.AddType(jsonschema.Object)
	s.Properties = map[string]jsonschema.SchemaOrBool{"l": {TypeObject: &l}}
	return s, nil
}

type elemOne struct{}

func (elemOne) JSONSchemaOneOf() []any { return []any{new(string), 1} }

type elemDeclared struct {
	Inline  []elemNullFirst  `json:"inline"`
	PtrDecl []*elemNullFirst `json:"ptrDecl"`
	PtrExp  []*elemPlainExp  `json:"ptrExp"`
	Prop    elemNullFirst    `json:"prop"`
	Codes   []elemCode       `json:"codes"`
	IDs     elemIDs          `json:"ids"`
	One     elemOne          `json:"one"`
	Grid    elemGrid         `json:"grid"`
	PtrRecv elemPtrRecv      `json:"ptrRecv"`
	RawVal  elemRawVal       `json:"rawVal"`
	RawPtr  elemRawPtr       `json:"rawPtr"`
	ExpS    elemExpStruct    `json:"expS"`
}

// A declared null never meets the pointer-null strip; the inline row breaks if
// the strip ever runs on a declared schema. The declared containers below pin
// that a declaration owns its elements at every depth, for every receiver kind.
func TestDeclaredElementNullIsCanonical(t *testing.T) {
	out := reflectComp(t, elemDeclared{})
	checkCompProps(t, out, "elemDeclared", []compPropWant{
		{"inline", `{"type":["array","null"],"items":{"type":["string","null"]}}`, true},
		{"ptrDecl", `{"type":["array","null"],"items":{"type":["string","null"]}}`, true},
		{"ptrExp", `{"type":["array","null"],"items":{"type":["string","null"]}}`, true},
		{"prop", `{"type":"string"}`, true},
		{"codes", `{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/elemCode"},{"type":"null","enum":[null]}]}}`, true},
	})
	for name, want := range map[string]string{
		"elemCode":      `{"type":"string","enum":["a","b"]}`,
		"elemIDs":       `{"type":"array","items":{"type":"string"}}`,
		"elemOne":       `{"oneOf":[{"type":"string"},{"type":"integer","format":"int64"}]}`,
		"elemGrid":      `{"type":"array","items":{"type":"array","items":{"type":"integer"}}}`,
		"elemPtrRecv":   `{"type":"array","items":{"type":"string"}}`,
		"elemRawVal":    `{"type":"array","items":{"type":"string"}}`,
		"elemRawPtr":    `{"type":"array","items":{"type":"string"}}`,
		"elemExpStruct": `{"type":"object","properties":{"l":{"type":["array","null"],"items":{"type":"string"}}},"required":["l"]}`,
	} {
		if got := componentJSON(t, out, name); got != want {
			t.Errorf("%s:\n got  %s\n want %s", name, got, want)
		}
	}
}

// componentJSON is the emitted bytes of one component.
func componentJSON(t *testing.T, out map[string]*apidoc.IRNode, name string) string {
	t.Helper()
	n := out[name]
	if n == nil {
		t.Fatalf("no %s component", name)
	}
	b, err := n.MarshalJSON()
	if err != nil {
		t.Fatalf("%s: marshal: %v", name, err)
	}
	return string(b)
}

func propOf(n *apidoc.IRNode, name string) (apidoc.Prop, bool) {
	for _, p := range n.Props {
		if p.Name == name {
			return p, true
		}
	}
	return apidoc.Prop{}, false
}

func propJSON(t *testing.T, out map[string]*apidoc.IRNode, comp, prop string) string {
	t.Helper()
	n := out[comp]
	if n == nil {
		t.Fatalf("no %s component: %v", comp, out)
	}
	p, ok := propOf(n, prop)
	if !ok {
		t.Fatalf("%s: no property %q (%s)", comp, prop, names(n))
	}
	b, err := p.Schema.MarshalJSON()
	if err != nil {
		t.Fatalf("%s.%s: marshal: %v", comp, prop, err)
	}
	return string(b)
}

func names(n *apidoc.IRNode) string {
	out := make([]string, 0, len(n.Props))
	for _, p := range n.Props {
		out = append(out, p.Name)
	}
	return "properties: [" + strings.Join(out, " ") + "]"
}

// reflectWith reflects roots through ReflectComponents; a nil r behaves as
// the zero Reflector.
func reflectWith(t *testing.T, r *reflector.Reflector, roots ...reflect.Type) (map[string]*apidoc.IRNode, error) {
	t.Helper()
	return r.ReflectComponents(roots, nil)
}

// walkJSON is the marshalled result of reflectWith, failing the test on an
// error.
func walkJSON(t *testing.T, r *reflector.Reflector, roots ...reflect.Type) string {
	t.Helper()
	out, err := reflectWith(t, r, roots...)
	if err != nil {
		t.Fatalf("reflect %v: %v", roots, err)
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal %v: %v", roots, err)
	}
	return string(b)
}
