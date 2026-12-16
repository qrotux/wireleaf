package compat

import (
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/reflector"
)

// XE declares a string through an Exposer and writes one through MarshalJSON,
// so a reach that ignores the Exposer is a marshaler-check report.
type XE struct{ A int }

func (XE) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.String)
	s.WithFormat("xe")
	return s, nil
}

func (XE) MarshalJSON() ([]byte, error) { return []byte(`"xe"`), nil }

// XEP is XE with a pointer-receiver Exposer.
type XEP struct{ A int }

func (*XEP) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.String)
	s.WithFormat("xep")
	return s, nil
}

func (XEP) MarshalJSON() ([]byte, error) { return []byte(`"xep"`), nil }

// PrepS adds a format and an enum through a Preparer and has no codec method.
type PrepS string

func (PrepS) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithFormat("prep")
	s.WithEnum("a")
	return nil
}

type HkP1 struct {
	V *PrepS `json:"v"`
}

type HkP2 struct {
	V **PrepS `json:"v"`
}

// PrepProps edits the property it reads and adds one that matches no field.
type PrepProps struct {
	A int    `json:"a"`
	B string `json:"b,omitempty"`
}

func (PrepProps) PrepareJSONSchema(s *jsonschema.Schema) error {
	if a := s.Properties["a"].TypeObject; a != nil && a.HasType(jsonschema.Integer) {
		a.WithMinimum(1).WithDescription("edited")
	}
	s.WithPropertiesItem("extra", jsonschema.String.ToSchemaOrBool())
	return nil
}

// PrepRequired marks every property required, which the nullability policy
// overrides.
type PrepRequired struct {
	A *int   `json:"a"`
	B string `json:"b,omitempty"`
}

func (PrepRequired) PrepareJSONSchema(s *jsonschema.Schema) error {
	for name := range s.Properties {
		s.Required = append(s.Required, name)
	}
	return nil
}

// PrepItems constrains the items it is given.
type PrepItems []string

func (PrepItems) PrepareJSONSchema(s *jsonschema.Schema) error {
	if s.Items != nil && s.Items.SchemaOrBool != nil && s.Items.SchemaOrBool.TypeObject != nil {
		s.Items.SchemaOrBool.TypeObject.WithMinLength(2)
	}
	s.WithMinItems(1)
	return nil
}

type PrepItemsHolder struct {
	L PrepItems   `json:"l"`
	S []PrepItems `json:"s"`
}

// PrepExtra writes an extension key and edits the map values it is given.
type PrepExtra map[string]int

func (PrepExtra) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithExtraPropertiesItem("x-prep", "map")
	if ap := s.AdditionalProperties; ap != nil && ap.TypeObject != nil {
		ap.TypeObject.WithMaximum(9)
	}
	return nil
}

type PrepExtraHolder struct {
	M PrepExtra `json:"m"`
}

// PrepFlipText is written as a string by its value MarshalText, and its
// Preparer adds a property, which completes on any schema.
type PrepFlipText struct {
	N int `json:"n"`
}

func (PrepFlipText) MarshalText() ([]byte, error) { return []byte("flip"), nil }

func (PrepFlipText) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithPropertiesItem("added", jsonschema.Integer.ToSchemaOrBool())
	return nil
}

type PrepFlipHolder struct {
	F PrepFlipText `json:"f"`
}

// FmtNode has a pointer-receiver MarshalText, a Preparer that adds a format,
// and a map of itself: its map-value form is recursive.
type FmtNode struct {
	Kids map[string]FmtNode `json:"kids"`
}

func (*FmtNode) MarshalText() ([]byte, error) { return []byte("node"), nil }

func (FmtNode) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithFormat("node")
	return nil
}

type FmtHolder struct {
	F FmtNode            `json:"f"`
	M map[string]FmtNode `json:"m"`
}

type IfaceLeaf struct {
	B string `json:"b"`
}

type IfaceTmpl struct {
	Payload any `json:"payload"`
}

type IfaceArm struct{}

// JSONSchemaOneOf fills Payload, so the template describes it by its dynamic
// type while the field W sees an empty interface.
func (IfaceArm) JSONSchemaOneOf() []any { return []any{IfaceTmpl{Payload: IfaceLeaf{}}, ""} }

// TemplateIface reaches the template before the field W.
type TemplateIface struct {
	A IfaceArm  `json:"a"`
	W IfaceTmpl `json:"w"`
	L IfaceLeaf `json:"l"`
}

type DepInner struct{ X string }

// Dep reads a field in its Exposer, so it panics on a zero receiver.
type Dep struct{ P *DepInner }

func (d Dep) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.String)
	s.WithFormat(d.P.X)
	return s, nil
}

type DepTmpl struct {
	D Dep `json:"d"`
}

type DepArm struct{}

func (DepArm) JSONSchemaOneOf() []any {
	return []any{DepTmpl{D: Dep{P: &DepInner{X: "a"}}}, 0}
}

// DepInTemplate reaches Dep only inside a populated template.
type DepInTemplate struct {
	A DepArm `json:"a"`
}

type NilLeaf struct {
	B string `json:"b"`
}

func (NilLeaf) Description() string { return "nil template" }

type NilArm struct{}

func (NilArm) JSONSchemaOneOf() []any { return []any{(*NilLeaf)(nil), ""} }

type NilTemplate struct {
	A NilArm `json:"a"`
}

type SwDate struct {
	D  jsonschema.Date  `json:"d"`
	PD *jsonschema.Date `json:"pd"`
}

type SwStruct struct {
	V jsonschema.Struct `json:"v"`
}

type swEmbedsStruct struct {
	jsonschema.Struct
}

type SwStructEmbed struct {
	V swEmbedsStruct `json:"v"`
}

type UUIDField struct {
	ID uuid.UUID `json:"id"`
}

// TestSwaggestShapes pins the bytes of the swaggest-typed shapes no other test
// reflects: Preparer edits read back into properties, items, map values and
// required, templates holding a value, and swaggest's Date.
func TestSwaggestShapes(t *testing.T) {
	cases := []acCase{
		{"preparer edits properties", types(reflect.TypeFor[PrepProps]()), `{"PrepProps":{"type":"object","properties":{"a":{"type":"integer","minimum":1,"format":"int64","description":"edited"},"b":{"type":"string"}},"required":["a"]}}`, false},
		{"preparer marks required", types(reflect.TypeFor[PrepRequired]()), `{"PrepRequired":{"type":"object","properties":{"a":{"type":["integer","null"],"format":"int64"},"b":{"type":"string"}},"required":["a"]}}`, false},
		{"preparer edits items", types(reflect.TypeFor[PrepItemsHolder]()), `{"PrepItems":{"type":"array","minItems":1,"items":{"type":"string","minLength":2}},"PrepItemsHolder":{"type":"object","properties":{"l":{"anyOf":[{"$ref":"#/components/schemas/PrepItems"},{"type":"null","enum":[null]}]},"s":{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/PrepItems"},{"type":"null","enum":[null]}]}}},"required":["l","s"]}}`, false},
		{"preparer edits map values", types(reflect.TypeFor[PrepExtraHolder]()), `{"PrepExtra":{"type":"object","additionalProperties":{"type":"integer","maximum":9,"format":"int64"},"x-prep":"map"},"PrepExtraHolder":{"type":"object","properties":{"m":{"anyOf":[{"$ref":"#/components/schemas/PrepExtra"},{"type":"null","enum":[null]}]}},"required":["m"]}}`, false},
		{"template holding an interface value", types(reflect.TypeFor[TemplateIface]()), `{"IfaceArm":{"oneOf":[{"type":"object","properties":{"payload":{"anyOf":[{"$ref":"#/components/schemas/IfaceLeaf"},{"type":"null","enum":[null]}]}},"required":["payload"]},{"type":"string"}]},"IfaceLeaf":{"type":"object","properties":{"b":{"type":"string"}},"required":["b"]},"IfaceTmpl":{"type":"object","properties":{"payload":{}},"required":["payload"]},"TemplateIface":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/IfaceArm"},"w":{"$ref":"#/components/schemas/IfaceTmpl"},"l":{"$ref":"#/components/schemas/IfaceLeaf"}},"required":["a","w","l"]}}`, false},
		{"populated template", types(reflect.TypeFor[DepInTemplate]()), `{"Dep":{"type":"string","format":"a"},"DepArm":{"oneOf":[{"$ref":"#/components/schemas/DepTmpl"},{"type":"integer","format":"int64"}]},"DepInTemplate":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/DepArm"}},"required":["a"]},"DepTmpl":{"type":"object","properties":{"d":{"$ref":"#/components/schemas/Dep"}},"required":["d"]}}`, false},
		{"nil pointer template", types(reflect.TypeFor[NilTemplate]()), `{"NilArm":{"oneOf":[{"$ref":"#/components/schemas/NilLeaf"},{"type":"string"}]},"NilLeaf":{"type":"object","properties":{"b":{"type":"string"}},"required":["b"],"description":"nil template"},"NilTemplate":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/NilArm"}},"required":["a"]}}`, false},
		{"swaggest Date", types(reflect.TypeFor[SwDate]()), `{"SwDate":{"type":"object","properties":{"d":{"type":"string","format":"date"},"pd":{"type":["string","null"],"format":"date"}},"required":["d","pd"]}}`, false},
	}
	checkAcceptance(t, &reflector.Reflector{}, cases)
}
