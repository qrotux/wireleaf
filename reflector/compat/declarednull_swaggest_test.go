package compat

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
	"github.com/qrotux/wireleaf/reflector/internal/collide"
)

func dnNullString() jsonschema.Schema {
	var s jsonschema.Schema
	s.AddType(jsonschema.Null)
	s.AddType(jsonschema.String)
	s.Enum = []any{"a", "b"}
	return s
}

type dnCode string

func (dnCode) JSONSchema() (jsonschema.Schema, error) { return dnNullString(), nil }

type dnCodeP string

func (*dnCodeP) JSONSchema() (jsonschema.Schema, error) { return dnNullString(), nil }

type dnRaw string

func (dnRaw) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["null","string"],"enum":["a","b"]}`), nil
}

type dnRawP string

func (*dnRawP) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["null","string"],"enum":["a","b"]}`), nil
}

// The engine applies an Exposer before a RawExposer, so dnDual declares no null.
type dnDual string

func (dnDual) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.String)
	s.Enum = []any{"a", "b"}
	return s, nil
}
func (dnDual) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["null","string"],"enum":["a","b"]}`), nil
}

type dnPrep string

func (dnPrep) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.AddType(jsonschema.Null)
	s.Enum = []any{"a", "b"}
	return nil
}

type dnList []string

func (dnList) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["array","null"],"items":{"type":"string"},"minItems":1}`), nil
}

type dnEnumNull string

func (dnEnumNull) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["string","null"],"enum":["a",null]}`), nil
}

type dnNullOnly string

func (dnNullOnly) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"null","enum":[null]}`), nil
}

type dnNullType struct{}

func (dnNullType) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"null"}`), nil }

type dnArm struct{}

func (dnArm) JSONSchemaOneOf() []any { return []any{dnCode(""), 1} }

type dnArmNull struct{}

func (dnArmNull) JSONSchemaOneOf() []any { return []any{dnCode(""), dnNullType{}} }

type dnNot struct{}

func (dnNot) JSONSchemaNot() any { return dnCode("") }

// A reference written inside a declaration belongs to the declaration.
type dnBox []dnCode

func (dnBox) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"array","items":{"$ref":"#/definitions/dnCode"}}`), nil
}

type dnRoot struct {
	A int `json:"a"`
}

func (dnRoot) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["object","null"],"properties":{"a":{"type":"integer"}},"required":["a"]}`), nil
}

// dnSharedSchema is the shared value dnShared returns: a property reach edits
// its type in place.
var dnSharedSchema jsonschema.Schema

type dnShared string

func (dnShared) JSONSchema() (jsonschema.Schema, error) { return dnSharedSchema, nil }

type (
	dnCodeProp struct {
		V dnCode `json:"v"`
	}
	dnCodePtrProp struct {
		V *dnCode `json:"v"`
	}
	dnCodeOmitProp struct {
		V dnCode `json:"v,omitempty"`
	}
	dnCodeElem struct {
		V []dnCode `json:"v"`
	}
	dnCodeMap struct {
		V map[string]dnCode `json:"v"`
	}
	dnCodePE struct {
		P dnCode   `json:"p"`
		E []dnCode `json:"e"`
	}
	dnCodeEP struct {
		E []dnCode `json:"e"`
		P dnCode   `json:"p"`
	}
	dnArmHolder struct {
		A dnArm `json:"a"`
	}
	dnArmNullHolder struct {
		A dnArmNull `json:"a"`
		E []dnCode  `json:"e"`
	}
	dnNotHolder struct {
		N dnNot `json:"n"`
	}
	dnBoxHolder struct {
		B dnBox `json:"b"`
	}
	dnBoxCodeHolder struct {
		B dnBox  `json:"b"`
		C dnCode `json:"c"`
	}
	dnCodePProp struct {
		V dnCodeP `json:"v"`
	}
	dnCodePElem struct {
		V []dnCodeP `json:"v"`
	}
	dnRawProp struct {
		V dnRaw `json:"v"`
	}
	dnRawElem struct {
		V []dnRaw `json:"v"`
	}
	dnRawPProp struct {
		V dnRawP `json:"v"`
	}
	dnRawPElem struct {
		V []dnRawP `json:"v"`
	}
	dnDualElem struct {
		V []dnDual `json:"v"`
	}
	dnPrepProp struct {
		V dnPrep `json:"v"`
	}
	dnPrepElem struct {
		V []dnPrep `json:"v"`
	}
	dnListProp struct {
		V dnList `json:"v"`
	}
	dnListElem struct {
		V []dnList `json:"v"`
	}
	dnEnumNullProp struct {
		V dnEnumNull `json:"v"`
	}
	dnEnumNullElem struct {
		V []dnEnumNull `json:"v"`
	}
	dnNullDefProp struct {
		V dnNullDef `json:"v"`
	}
	dnNullDefElem struct {
		V []dnNullDef `json:"v"`
	}
	dnSharedProp struct {
		V dnShared `json:"v"`
	}
	dnSharedElem struct {
		V []dnShared `json:"v"`
	}
)

// reflectInOrders reflects types in the given order and reversed, failing
// unless both calls emit the same component bytes; it returns the first.
func reflectInOrders(t *testing.T, types ...reflect.Type) map[string]*apidoc.IRNode {
	t.Helper()
	r := &reflector.Reflector{}
	fwd, err := r.ReflectComponents(types, nil)
	if err != nil {
		t.Fatal(err)
	}
	rev := make([]reflect.Type, len(types))
	for i, typ := range types {
		rev[len(types)-1-i] = typ
	}
	back, err := r.ReflectComponents(rev, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(slices.Sorted(maps.Keys(fwd)), slices.Sorted(maps.Keys(back))) {
		t.Fatalf("component names depend on reach order: %v vs %v", slices.Sorted(maps.Keys(fwd)), slices.Sorted(maps.Keys(back)))
	}
	for name := range fwd {
		if a, b := componentJSON(t, fwd, name), componentJSON(t, back, name); a != b {
			t.Errorf("%s depends on reach order:\n %s\n %s", name, a, b)
		}
	}
	return fwd
}

func wantComponent(t *testing.T, out map[string]*apidoc.IRNode, name, want string) {
	t.Helper()
	if got := componentJSON(t, out, name); got != want {
		t.Errorf("%s:\n got  %s\n want %s", name, got, want)
	}
}

const (
	dnCodeDef  = `{"type":"string","enum":["a","b"]}`
	dnCodeRef  = `{"$ref":"#/components/schemas/dnCode"}`
	dnCodeNull = `{"anyOf":[{"$ref":"#/components/schemas/dnCode"},{"type":"null","enum":[null]}]}`
)

func TestDeclaredNullDefinitionIgnoresReachOrder(t *testing.T) {
	tf := reflect.TypeFor[dnCodeProp]()
	for _, other := range []reflect.Type{
		reflect.TypeFor[dnCodeElem](), reflect.TypeFor[dnCodeMap](), reflect.TypeFor[dnArmHolder](),
		reflect.TypeFor[dnNotHolder](), reflect.TypeFor[dnCodePtrProp](), reflect.TypeFor[dnCodeOmitProp](),
	} {
		out := reflectInOrders(t, tf, other)
		wantComponent(t, out, "dnCode", dnCodeDef)
	}
	out := reflectInOrders(t, tf, reflect.TypeFor[dnCodeElem](), reflect.TypeFor[dnCodeMap](),
		reflect.TypeFor[dnArmHolder](), reflect.TypeFor[dnNotHolder](), reflect.TypeFor[dnCodePtrProp](),
		reflect.TypeFor[dnCodeOmitProp](), reflect.TypeFor[dnArmNullHolder]())
	checkCompProps(t, out, "dnCodeProp", []compPropWant{{"v", dnCodeRef, true}})
	checkCompProps(t, out, "dnCodePtrProp", []compPropWant{{"v", dnCodeNull, true}})
	checkCompProps(t, out, "dnCodeOmitProp", []compPropWant{{"v", dnCodeRef, false}})
	checkCompProps(t, out, "dnCodeElem", []compPropWant{{"v", `{"type":["array","null"],"items":` + dnCodeNull + `}`, true}})
	checkCompProps(t, out, "dnCodeMap", []compPropWant{{"v", `{"type":["object","null"],"additionalProperties":` + dnCodeNull + `}`, true}})
	wantComponent(t, out, "dnArm", `{"oneOf":[`+dnCodeNull+`,{"type":"integer","format":"int64"}]}`)
	wantComponent(t, out, "dnNot", `{"type":"object","not":`+dnCodeNull+`}`)
	wantComponent(t, out, "dnArmNull", `{"oneOf":[`+dnCodeRef+`,{"type":"null","enum":[null]}]}`)

	for _, order := range [][]reflect.Type{
		{reflect.TypeFor[dnCodePE]()}, {reflect.TypeFor[dnCodeEP]()},
	} {
		out := reflectInOrders(t, order...)
		wantComponent(t, out, "dnCode", dnCodeDef)
	}

	for _, c := range []struct {
		prop, elem reflect.Type
		name, def  string
		itemNull   bool
	}{
		{reflect.TypeFor[dnCodePProp](), reflect.TypeFor[dnCodePElem](), "dnCodeP", dnCodeDef, true},
		{reflect.TypeFor[dnRawProp](), reflect.TypeFor[dnRawElem](), "dnRaw", dnCodeDef, true},
		{reflect.TypeFor[dnRawPProp](), reflect.TypeFor[dnRawPElem](), "dnRawP", dnCodeDef, true},
		{reflect.TypeFor[dnPrepProp](), reflect.TypeFor[dnPrepElem](), "dnPrep", dnCodeDef, true},
		{reflect.TypeFor[dnListProp](), reflect.TypeFor[dnListElem](), "dnList", `{"type":"array","minItems":1,"items":{"type":"string"}}`, true},
		{reflect.TypeFor[dnEnumNullProp](), reflect.TypeFor[dnEnumNullElem](), "dnEnumNull", `{"type":"string","enum":["a",null]}`, true},
		{reflect.TypeFor[dnNullDefProp](), reflect.TypeFor[dnNullDefElem](), "dnNullDef", `{"type":"null","enum":[null],"maxLength":1}`, false},
	} {
		out := reflectInOrders(t, c.prop, c.elem)
		wantComponent(t, out, c.name, c.def)
		item := `{"$ref":"#/components/schemas/` + c.name + `"}`
		if c.itemNull {
			item = `{"anyOf":[` + item + `,{"type":"null","enum":[null]}]}`
		}
		checkCompProps(t, out, c.elem.Name(), []compPropWant{{"v", `{"type":["array","null"],"items":` + item + `}`, true}})
	}

	out = reflectComp(t, dnDualElem{})
	wantComponent(t, out, "dnDual", dnCodeDef)
	checkCompProps(t, out, "dnDualElem", []compPropWant{{"v", `{"type":["array","null"],"items":{"$ref":"#/components/schemas/dnDual"}}`, true}})

	wantComponent(t, reflectComp(t, dnRoot{}), "dnRoot", `{"type":"object","properties":{"a":{"type":"integer"}},"required":["a"]}`)

	renamed, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[dnCodeElem]()},
		map[reflect.Type]string{reflect.TypeFor[dnCode](): "Renamed"})
	if err != nil {
		t.Fatal(err)
	}
	checkCompProps(t, renamed, "dnCodeElem", []compPropWant{
		{"v", `{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/Renamed"},{"type":"null","enum":[null]}]}}`, true},
	})

	// Separate calls, as the huma bridge makes them, must agree on a definition.
	box := reflectComp(t, dnBoxHolder{})
	boxCode := reflectComp(t, dnBoxCodeHolder{})
	wantComponent(t, box, "dnBox", `{"type":"array","items":`+dnCodeRef+`}`)
	wantComponent(t, boxCode, "dnBox", `{"type":"array","items":`+dnCodeRef+`}`)
	wantComponent(t, reflectComp(t, dnCodeProp{}), "dnCode", dnCodeDef)
	wantComponent(t, reflectComp(t, dnCodeElem{}), "dnCode", dnCodeDef)

	// Within one call the declared null is read before any property reach
	// edits the shared value.
	for _, order := range [][]reflect.Type{
		{reflect.TypeFor[dnSharedProp](), reflect.TypeFor[dnSharedElem]()},
		{reflect.TypeFor[dnSharedElem](), reflect.TypeFor[dnSharedProp]()},
	} {
		dnSharedSchema = dnNullString()
		out, err := (&reflector.Reflector{}).ReflectComponents(order, nil)
		if err != nil {
			t.Fatal(err)
		}
		checkCompProps(t, out, "dnSharedElem", []compPropWant{
			{"v", `{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/dnShared"},{"type":"null","enum":[null]}]}}`, true},
		})
	}
}

type dnInner struct{ X string }

// The dnDeref* schema methods need a populated receiver; each type is reached
// only as a oneOf template, which the engine calls on the template's value.
type dnDerefExp struct{ P *dnInner }

func (d dnDerefExp) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.String)
	s.WithEnum(d.P.X, "z")
	return s, nil
}

type dnDerefPrep struct {
	P *dnInner `json:"-"`
	N int      `json:"n"`
}

func (d dnDerefPrep) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithDescription(d.P.X)
	return nil
}

type dnDerefBoth struct{ P *dnInner }

func (d dnDerefBoth) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.String)
	s.WithEnum(d.P.X)
	return s, nil
}
func (dnDerefBoth) PrepareJSONSchema(*jsonschema.Schema) error { return nil }

type dnDerefErr struct {
	P *dnInner `json:"-"`
	N int      `json:"n"`
}

func (d dnDerefErr) PrepareJSONSchema(s *jsonschema.Schema) error {
	if d.P == nil {
		return errors.New("no inner")
	}
	s.WithDescription(d.P.X)
	return nil
}

type (
	dnDerefExpArm  struct{}
	dnDerefPrepArm struct{}
	dnDerefBothArm struct{}
	dnDerefErrArm  struct{}
)

func (dnDerefExpArm) JSONSchemaOneOf() []any  { return []any{dnDerefExp{P: &dnInner{X: "q"}}, 1} }
func (dnDerefPrepArm) JSONSchemaOneOf() []any { return []any{dnDerefPrep{P: &dnInner{X: "q"}}, 1} }
func (dnDerefBothArm) JSONSchemaOneOf() []any { return []any{dnDerefBoth{P: &dnInner{X: "q"}}, 1} }
func (dnDerefErrArm) JSONSchemaOneOf() []any  { return []any{dnDerefErr{P: &dnInner{X: "q"}}, 1} }

type (
	dnDerefExpHolder struct {
		A dnDerefExpArm `json:"a"`
	}
	dnDerefPrepHolder struct {
		A dnDerefPrepArm `json:"a"`
	}
	dnDerefBothHolder struct {
		A dnDerefBothArm `json:"a"`
	}
	dnDerefErrHolder struct {
		A dnDerefErrArm `json:"a"`
	}
)

// A schema method that cannot run on a zero value, by a panic or an error,
// declares no null; each holder reflects to the same bytes as when nothing
// reads the declaration.
func TestDeclaredNullZeroReceiver(t *testing.T) {
	holder := func(arm, def string) map[string]string {
		return map[string]string{
			def + "Holder": `{"type":"object","properties":{"a":{"$ref":"#/components/schemas/` + def + `Arm"}},"required":["a"]}`,
			def + "Arm":    `{"oneOf":[{"$ref":"#/components/schemas/` + def + `"},{"type":"integer","format":"int64"}]}`,
			def:            arm,
		}
	}
	for _, c := range []struct {
		name   string
		holder any
		want   map[string]string
	}{
		{"exposer", dnDerefExpHolder{}, holder(`{"type":"string","enum":["q","z"]}`, "dnDerefExp")},
		{"preparer", dnDerefPrepHolder{}, holder(`{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"],"description":"q"}`, "dnDerefPrep")},
		{"both", dnDerefBothHolder{}, holder(`{"type":"string","enum":["q"]}`, "dnDerefBoth")},
		{"error", dnDerefErrHolder{}, holder(`{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"],"description":"q"}`, "dnDerefErr")},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := reflectComp(t, c.holder)
			if got := slices.Sorted(maps.Keys(out)); !slices.Equal(got, slices.Sorted(maps.Keys(c.want))) {
				t.Fatalf("components %v", got)
			}
			for name, want := range c.want {
				wantComponent(t, out, name, want)
			}
		})
	}
}

type dnPrepObj struct {
	A int `json:"a"`
}

func (dnPrepObj) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.AddType(jsonschema.Null)
	return nil
}

type (
	dnPrepObjProp struct {
		V dnPrepObj `json:"v"`
	}
	dnPrepObjElem struct {
		V []dnPrepObj `json:"v"`
	}
)

func TestDeclaredNullStructPreparer(t *testing.T) {
	out := reflectInOrders(t, reflect.TypeFor[dnPrepObjProp](), reflect.TypeFor[dnPrepObjElem]())
	wantComponent(t, out, "dnPrepObj", `{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}`)
	checkCompProps(t, out, "dnPrepObjProp", []compPropWant{{"v", `{"$ref":"#/components/schemas/dnPrepObj"}`, true}})
	checkCompProps(t, out, "dnPrepObjElem", []compPropWant{
		{"v", `{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/dnPrepObj"},{"type":"null","enum":[null]}]}}`, true},
	})
}

type dnPrepMar struct {
	A int `json:"a"`
}

func (dnPrepMar) PrepareJSONSchema(*jsonschema.Schema) error { return nil }
func (dnPrepMar) MarshalJSON() ([]byte, error)               { return []byte(`{}`), nil }

type dnPrepMarHolder struct {
	V []dnPrepMar `json:"v"`
}

// Judging an element's null for a Preparer type adds no second marshaler
// report.
func TestDeclaredNullPreparerPassReportsNoMarshaler(t *testing.T) {
	err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[dnPrepMarHolder]())
	if want := marWant(marTestPkg + "dnPrepMar (json.Marshaler)"); err == nil || err.Error() != want {
		t.Fatalf("got  %v\nwant %s", err, want)
	}
}

// dnNullDef declares null alone with a keyword that keeps it a definition.
type dnNullDef struct{}

func (dnNullDef) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"null","maxLength":1}`), nil
}

type (
	dnArmNullEnum struct{}
	dnArmNullDef  struct{}
)

func (dnArmNullEnum) JSONSchemaOneOf() []any { return []any{dnCode(""), dnNullOnly("")} }
func (dnArmNullDef) JSONSchemaOneOf() []any  { return []any{dnCode(""), dnNullDef{}} }

type (
	dnPrepArmNull     string
	dnPrepArmNullEnum string
	dnPrepArmNullDef  string
)

func (dnPrepArmNull) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/definitions/dnCode"},{"type":"null"}]}`), s)
}
func (dnPrepArmNullEnum) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/definitions/dnCode"},{"type":"null","enum":[null]}]}`), s)
}
func (dnPrepArmNullDef) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/definitions/dnCode"},{"$ref":"#/definitions/dnNullDef"}]}`), s)
}

// dnArmHold reaches dnCode and dnNullDef before the combinator, so a
// Preparer's references name definitions that exist.
type dnArmHold[T any] struct {
	C dnCode    `json:"c"`
	N dnNullDef `json:"n"`
	V T         `json:"v"`
}

// dnArmLate, dnArmFirst and dnArmLatePlaced reach dnNullDef after the
// Preparer's combinator, and dnArmFirst dnCode too; dnArmLatePlaced's template
// arm makes the call take a placing pass.
type (
	dnArmLate struct {
		C dnCode           `json:"c"`
		V dnPrepArmNullDef `json:"v"`
		N dnNullDef        `json:"n"`
	}
	dnArmFirst struct {
		V dnPrepArmNullDef `json:"v"`
		C dnCode           `json:"c"`
		N dnNullDef        `json:"n"`
	}
	dnArmLatePlaced struct {
		C dnCode           `json:"c"`
		V dnPrepArmNullDef `json:"v"`
		A *dnArm           `json:"a,omitempty"`
		N dnNullDef        `json:"n"`
	}
)

// The roots sort by name, so dnOrdAPrep is walked before dnOrdBNull and
// dnOrdANull before dnOrdBPrep.
type (
	dnOrdAPrep struct {
		C dnCode           `json:"c"`
		V dnPrepArmNullDef `json:"v"`
	}
	dnOrdBNull struct {
		N dnNullDef `json:"n"`
	}
	dnOrdANull struct {
		N dnNullDef `json:"n"`
	}
	dnOrdBPrep struct {
		C dnCode           `json:"c"`
		V dnPrepArmNullDef `json:"v"`
	}
)

type dnArmExposer struct{}

func (dnArmExposer) JSONSchemaOneOf() []any { return []any{dnNullDef{}, dnCode("")} }

type (
	dnExpHold struct {
		N dnNullDef    `json:"n"`
		V dnArmExposer `json:"v"`
	}
	dnExpLate struct {
		V dnArmExposer `json:"v"`
		N dnNullDef    `json:"n"`
	}
	dnExpOnly struct {
		V dnArmExposer `json:"v"`
	}
)

// TestNullArmOneOfValid pins that a oneOf with a null arm, inline in either
// spelling or a reference to a null-only definition, leaves its other
// reference unwrapped, so null matches exactly one arm, in every reach order.
func TestNullArmOneOfValid(t *testing.T) {
	const (
		null    = `{"type":"null","enum":[null]}`
		nullDef = `{"$ref":"#/components/schemas/dnNullDef"}`
	)
	for _, c := range []struct {
		root reflect.Type
		name string
		want string
	}{
		{reflect.TypeFor[dnArmHold[dnArmNull]](), "dnArmNull", `{"oneOf":[` + dnCodeRef + `,` + null + `]}`},
		{reflect.TypeFor[dnArmHold[dnArmNullEnum]](), "dnArmNullEnum", `{"oneOf":[` + dnCodeRef + `,` + null + `]}`},
		{reflect.TypeFor[dnArmHold[dnArmNullDef]](), "dnArmNullDef", `{"oneOf":[` + dnCodeRef + `,` + nullDef + `]}`},
		{reflect.TypeFor[dnArmHold[dnPrepArmNull]](), "dnPrepArmNull", `{"oneOf":[` + dnCodeRef + `,` + null + `]}`},
		{reflect.TypeFor[dnArmHold[dnPrepArmNullEnum]](), "dnPrepArmNullEnum", `{"oneOf":[` + dnCodeRef + `,` + null + `]}`},
		{reflect.TypeFor[dnArmHold[dnPrepArmNullDef]](), "dnPrepArmNullDef", `{"oneOf":[` + dnCodeRef + `,` + nullDef + `]}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := reflectWith(t, nil, c.root)
			if err != nil {
				t.Fatal(err)
			}
			wantComponent(t, out, c.name, c.want)
			wantComponent(t, out, "dnNullDef", `{"type":"null","enum":[null],"maxLength":1}`)
			r := &reflector.Reflector{}
			for _, doc := range []string{`{"c":"a","n":null,"v":null}`, `{"c":"a","n":null,"v":"a"}`} {
				if err := validateDoc(r, c.root, []byte(doc)); err != nil {
					t.Errorf("%s: %v", doc, err)
				}
			}
			if err := validateDoc(r, c.root, []byte(`{"c":"a","n":null,"v":"z"}`)); err == nil {
				t.Errorf(`"z" validates against %s`, c.want)
			}
		})
	}

	t.Run("definition reached late", func(t *testing.T) {
		for _, root := range []reflect.Type{reflect.TypeFor[dnArmLate](), reflect.TypeFor[dnArmFirst](), reflect.TypeFor[dnArmLatePlaced]()} {
			t.Run(root.Name(), func(t *testing.T) {
				out, err := reflectWith(t, nil, root)
				if err != nil {
					t.Fatal(err)
				}
				wantComponent(t, out, "dnPrepArmNullDef", `{"oneOf":[`+dnCodeRef+`,`+nullDef+`]}`)
				r := &reflector.Reflector{}
				for _, doc := range []string{`{"c":"a","n":null,"v":null}`, `{"c":"a","n":null,"v":"a"}`} {
					if err := validateDoc(r, root, []byte(doc)); err != nil {
						t.Errorf("%s: %v", doc, err)
					}
				}
				if err := validateDoc(r, root, []byte(`{"c":"a","n":null,"v":"z"}`)); err == nil {
					t.Errorf(`"z" validates at v`)
				}
			})
		}
	})
	t.Run("root order", func(t *testing.T) {
		prep := `{"$ref":"#/components/schemas/dnPrepArmNullDef"}`
		shared := `"dnCode":` + dnCodeDef + `,"dnNullDef":{"type":"null","enum":[null],"maxLength":1},`
		holders := `{"type":"object","properties":{"c":` + dnCodeRef + `,"v":` + prep + `},"required":["c","v"]}`
		nulls := `{"type":"object","properties":{"n":` + nullDef + `},"required":["n"]}`
		arms := `"dnPrepArmNullDef":{"oneOf":[` + dnCodeRef + `,` + nullDef + `]}`
		for _, c := range []struct {
			roots []reflect.Type
			want  string
		}{
			{
				[]reflect.Type{reflect.TypeFor[dnOrdAPrep](), reflect.TypeFor[dnOrdBNull]()},
				`{` + shared + `"dnOrdAPrep":` + holders + `,"dnOrdBNull":` + nulls + `,` + arms + `}`,
			},
			{
				[]reflect.Type{reflect.TypeFor[dnOrdANull](), reflect.TypeFor[dnOrdBPrep]()},
				`{` + shared + `"dnOrdANull":` + nulls + `,"dnOrdBPrep":` + holders + `,` + arms + `}`,
			},
		} {
			if got := walkJSON(t, nil, c.roots...); got != c.want {
				t.Errorf("%v:\n got  %s\n want %s", c.roots, got, c.want)
			}
		}
	})
	// An exposer's $ref arm to a null-only definition counts whether or not
	// anything outside its arms reaches the definition.
	t.Run("exposer arm", func(t *testing.T) {
		for _, c := range []struct {
			root reflect.Type
			doc  string
		}{
			{reflect.TypeFor[dnExpHold](), `{"n":null,"v":null}`},
			{reflect.TypeFor[dnExpLate](), `{"n":null,"v":null}`},
			{reflect.TypeFor[dnExpOnly](), `{"v":null}`},
		} {
			t.Run(c.root.Name(), func(t *testing.T) {
				out, err := reflectWith(t, nil, c.root)
				if err != nil {
					t.Fatal(err)
				}
				wantComponent(t, out, "dnArmExposer", `{"oneOf":[`+nullDef+`,`+dnCodeRef+`]}`)
				if err := validateDoc(&reflector.Reflector{}, c.root, []byte(c.doc)); err != nil {
					t.Errorf("null at v: %v", err)
				}
			})
		}
	})
}

type dnPrepArmInt string

func (dnPrepArmInt) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/definitions/dnCode"},{"type":"integer"}]}`), s)
}

// The roots sort by name, so dnIntAPrep is walked before dnIntBCode and
// dnIntACode before dnIntBPrep.
type (
	dnIntCV struct {
		C dnCode       `json:"c"`
		V dnPrepArmInt `json:"v"`
	}
	dnIntVC struct {
		V dnPrepArmInt `json:"v"`
		C dnCode       `json:"c"`
	}
	dnIntOnly struct {
		V dnPrepArmInt `json:"v"`
	}
	dnIntAPrep struct {
		V dnPrepArmInt `json:"v"`
	}
	dnIntBCode struct {
		C dnCode `json:"c"`
	}
	dnIntACode struct {
		C dnCode `json:"c"`
	}
	dnIntBPrep struct {
		V dnPrepArmInt `json:"v"`
	}
)

// TestPreparerRefArmAdmitsNull pins that a Preparer's $ref arm to a definition
// that admits null is widened whenever the call reaches the named type,
// before or after the Preparer, and left alone when the call never does.
func TestPreparerRefArmAdmitsNull(t *testing.T) {
	const (
		prep    = `{"$ref":"#/components/schemas/dnPrepArmInt"}`
		widened = `"dnPrepArmInt":{"oneOf":[` + dnCodeNull + `,{"type":"integer"}]}`
		both    = `{"type":"object","properties":{"c":` + dnCodeRef + `,"v":` + prep + `},"required":["c","v"]}`
		vc      = `{"type":"object","properties":{"v":` + prep + `,"c":` + dnCodeRef + `},"required":["v","c"]}`
		onlyV   = `{"type":"object","properties":{"v":` + prep + `},"required":["v"]}`
		onlyC   = `{"type":"object","properties":{"c":` + dnCodeRef + `},"required":["c"]}`
	)
	for _, c := range []struct {
		roots []reflect.Type
		want  string
	}{
		{[]reflect.Type{reflect.TypeFor[dnIntCV]()}, `{"dnCode":` + dnCodeDef + `,"dnIntCV":` + both + `,` + widened + `}`},
		{[]reflect.Type{reflect.TypeFor[dnIntVC]()}, `{"dnCode":` + dnCodeDef + `,"dnIntVC":` + vc + `,` + widened + `}`},
		{
			[]reflect.Type{reflect.TypeFor[dnIntAPrep](), reflect.TypeFor[dnIntBCode]()},
			`{"dnCode":` + dnCodeDef + `,"dnIntAPrep":` + onlyV + `,"dnIntBCode":` + onlyC + `,` + widened + `}`,
		},
		{
			[]reflect.Type{reflect.TypeFor[dnIntACode](), reflect.TypeFor[dnIntBPrep]()},
			`{"dnCode":` + dnCodeDef + `,"dnIntACode":` + onlyC + `,"dnIntBPrep":` + onlyV + `,` + widened + `}`,
		},
		{
			[]reflect.Type{reflect.TypeFor[dnIntOnly]()},
			`{"dnIntOnly":` + onlyV + `,"dnPrepArmInt":{"oneOf":[` + dnCodeRef + `,{"type":"integer"}]}}`,
		},
	} {
		if got := walkJSON(t, nil, c.roots...); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.roots, got, c.want)
		}
	}
	r := &reflector.Reflector{}
	for _, root := range []reflect.Type{reflect.TypeFor[dnIntCV](), reflect.TypeFor[dnIntVC]()} {
		for _, doc := range []string{`{"c":"a","v":null}`, `{"c":"a","v":"a"}`, `{"c":"a","v":1}`} {
			if err := validateDoc(r, root, []byte(doc)); err != nil {
				t.Errorf("%v %s: %v", root, doc, err)
			}
		}
		if err := validateDoc(r, root, []byte(`{"c":"a","v":"z"}`)); err == nil {
			t.Errorf(`%v: "z" validates at v`, root)
		}
	}
}

// dnZeroFail's Preparer fails on the zero receiver and declares null alone on
// a template value, so its component is the template's form while its zero
// reach still builds a failing form of its own.
type dnZeroFail struct {
	P *dnInner `json:"-"`
}

func (z dnZeroFail) PrepareJSONSchema(s *jsonschema.Schema) error {
	if z.P == nil {
		return errors.New("no inner")
	}
	return json.Unmarshal([]byte(`{"type":"null","maxLength":3}`), s)
}

type dnZeroFailArm struct{}

func (dnZeroFailArm) JSONSchemaOneOf() []any {
	return []any{dnZeroFail{P: &dnInner{X: "q"}}, dnCode("")}
}

// The roots sort by name, so dnZfAArm is walked before dnZfBNull and
// dnZfANull before dnZfBArm.
type (
	dnZeroFailNV struct {
		N dnZeroFail    `json:"n"`
		V dnZeroFailArm `json:"v"`
	}
	dnZeroFailVN struct {
		V dnZeroFailArm `json:"v"`
		N dnZeroFail    `json:"n"`
	}
	dnZfAArm struct {
		V dnZeroFailArm `json:"v"`
	}
	dnZfBNull struct {
		N dnZeroFail `json:"n"`
	}
	dnZfANull struct {
		N dnZeroFail `json:"n"`
	}
	dnZfBArm struct {
		V dnZeroFailArm `json:"v"`
	}
)

// TestNullArmPlacedForm pins that a $ref arm counts as the null arm by the
// component its name stands for: the template's null-only form, though the
// zero receiver's form fails, so the other arm stays unwrapped.
func TestNullArmPlacedForm(t *testing.T) {
	const (
		ref   = `{"$ref":"#/components/schemas/`
		code  = `"dnCode":` + dnCodeDef + `,`
		def   = `"dnZeroFail":{"type":"null","enum":[null],"maxLength":3},`
		arm   = `"dnZeroFailArm":{"oneOf":[` + ref + `dnZeroFail"},` + dnCodeRef + `]}`
		nv    = `{"type":"object","properties":{"n":` + ref + `dnZeroFail"},"v":` + ref + `dnZeroFailArm"}},"required":["n","v"]}`
		vn    = `{"type":"object","properties":{"v":` + ref + `dnZeroFailArm"},"n":` + ref + `dnZeroFail"}},"required":["v","n"]}`
		onlyV = `{"type":"object","properties":{"v":` + ref + `dnZeroFailArm"}},"required":["v"]}`
		onlyN = `{"type":"object","properties":{"n":` + ref + `dnZeroFail"}},"required":["n"]}`
	)
	for _, c := range []struct {
		roots []reflect.Type
		want  string
	}{
		{[]reflect.Type{reflect.TypeFor[dnZeroFailNV]()}, `{` + code + def + arm + `,"dnZeroFailNV":` + nv + `}`},
		{[]reflect.Type{reflect.TypeFor[dnZeroFailVN]()}, `{` + code + def + arm + `,"dnZeroFailVN":` + vn + `}`},
		{
			[]reflect.Type{reflect.TypeFor[dnZfAArm](), reflect.TypeFor[dnZfBNull]()},
			`{` + code + def + arm + `,"dnZfAArm":` + onlyV + `,"dnZfBNull":` + onlyN + `}`,
		},
		{
			[]reflect.Type{reflect.TypeFor[dnZfANull](), reflect.TypeFor[dnZfBArm]()},
			`{` + code + def + arm + `,"dnZfANull":` + onlyN + `,"dnZfBArm":` + onlyV + `}`,
		},
	} {
		if got := walkJSON(t, nil, c.roots...); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.roots, got, c.want)
		}
	}
	r := &reflector.Reflector{}
	for _, root := range []reflect.Type{reflect.TypeFor[dnZeroFailNV](), reflect.TypeFor[dnZeroFailVN]()} {
		for _, doc := range []string{`{"n":null,"v":null}`, `{"n":null,"v":"a"}`} {
			if err := validateDoc(r, root, []byte(doc)); err != nil {
				t.Errorf("%v %s: %v", root, doc, err)
			}
		}
		if err := validateDoc(r, root, []byte(`{"n":null,"v":"z"}`)); err == nil {
			t.Errorf(`%v: "z" validates at v`, root)
		}
	}
}

// dnBadÜ is trivial, so it is inlined and claims no name, having no
// component; dnBadÜE's enum makes it a component.
type (
	dnBadÜ  string
	dnBadÜE string
)

func (dnBadÜE) Enum() []any { return []any{"a", "b"} }

type (
	dnPrepBad     string
	dnPrepBadE    string
	dnPrepBadO    string
	dnPrepBadNone string
)

func (dnPrepBad) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/components/schemas/dnBadÜ"},{"type":"integer"}]}`), s)
}
func (dnPrepBadE) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/components/schemas/dnBadÜE"},{"type":"integer"}]}`), s)
}
func (dnPrepBadO) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/components/schemas/bad name"},{"type":"integer"}]}`), s)
}
func (dnPrepBadNone) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/components/schemas/no name"},{"type":"integer"}]}`), s)
}

// The roots sort by name, so dnBadAPrep is walked before dnBadBName and
// dnBadAName before dnBadBPrep.
type (
	dnBadUP struct {
		U dnBadÜ    `json:"u"`
		P dnPrepBad `json:"p"`
	}
	dnBadPU struct {
		P dnPrepBad `json:"p"`
		U dnBadÜ    `json:"u"`
	}
	dnBadAPrep struct {
		P dnPrepBad `json:"p"`
	}
	dnBadBName struct {
		U dnBadÜ `json:"u"`
	}
	dnBadAName struct {
		U dnBadÜ `json:"u"`
	}
	dnBadBPrep struct {
		P dnPrepBad `json:"p"`
	}
	dnBadUPE struct {
		U dnBadÜE    `json:"u"`
		P dnPrepBadE `json:"p"`
	}
	dnBadPUE struct {
		P dnPrepBadE `json:"p"`
		U dnBadÜE    `json:"u"`
	}
	dnBadUPO struct {
		U dnCode     `json:"u"`
		P dnPrepBadO `json:"p"`
	}
	dnBadPUO struct {
		P dnPrepBadO `json:"p"`
		U dnCode     `json:"u"`
	}
	dnBadNone struct {
		U dnCode        `json:"u"`
		P dnPrepBadNone `json:"p"`
	}
)

// TestPreparerRefToBadNameEveryOrder pins that a Preparer's $ref to a name
// outside the pattern is judged by whether the call gives that name to a type
// at all, so each shape fails with one error in every reach order.
func TestPreparerRefToBadNameEveryOrder(t *testing.T) {
	const pattern = `: want ^[a-zA-Z0-9._-]+$`
	refusal := func(typ, name string) string {
		return `reflector: type compat.` + typ + `: apidoc: invalid component name "` + name + `"` + pattern +
			`; give the type a valid component name through ReflectComponents' overrides or a Components.RegisterType binding`
	}
	for _, c := range []struct {
		name      string
		roots     [][]reflect.Type
		overrides map[reflect.Type]string
		want      string
	}{
		{
			"inlined claimant",
			[][]reflect.Type{
				{reflect.TypeFor[dnBadUP]()}, {reflect.TypeFor[dnBadPU]()},
				{reflect.TypeFor[dnBadAPrep](), reflect.TypeFor[dnBadBName]()},
				{reflect.TypeFor[dnBadAName](), reflect.TypeFor[dnBadBPrep]()},
			},
			nil,
			`reflector: dnPrepBad.oneOf[0]: compat.dnPrepBad declares $ref "#/components/schemas/dnBadÜ", which names no component; ` +
				`write "#/definitions/<Name>", or "#/components/schemas/<Name>" in a Preparer's result, with <Name> matching ^[a-zA-Z0-9._-]+$, ` +
				`and list a schema owned outside the document with Components.ExternalRefs`,
		},
		{
			"component claimant",
			[][]reflect.Type{{reflect.TypeFor[dnBadUPE]()}, {reflect.TypeFor[dnBadPUE]()}},
			nil,
			refusal("dnBadÜE", "dnBadÜE"),
		},
		{
			"override claimant",
			[][]reflect.Type{{reflect.TypeFor[dnBadUPO]()}, {reflect.TypeFor[dnBadPUO]()}},
			map[reflect.Type]string{reflect.TypeFor[dnCode](): "bad name"},
			refusal("dnCode", "bad name"),
		},
		{
			"no claimant",
			[][]reflect.Type{{reflect.TypeFor[dnBadNone]()}},
			nil,
			`reflector: dnPrepBadNone.oneOf[0]: compat.dnPrepBadNone declares $ref "#/components/schemas/no name", which names no component; ` +
				`write "#/definitions/<Name>", or "#/components/schemas/<Name>" in a Preparer's result, with <Name> matching ^[a-zA-Z0-9._-]+$, ` +
				`and list a schema owned outside the document with Components.ExternalRefs`,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, roots := range c.roots {
				_, err := (&reflector.Reflector{}).ReflectComponents(roots, c.overrides)
				if err == nil || err.Error() != c.want {
					t.Errorf("%v:\n got  %v\n want %s", roots, err, c.want)
				}
			}
		})
	}
}

// dnIz's Preparer, on the zero receiver, lists null and a $ref to a name
// nothing claims, and on a template value a string alone; only a template
// reaches it.
type dnIz struct {
	P *dnInner `json:"-"`
}

func (z dnIz) PrepareJSONSchema(s *jsonschema.Schema) error {
	if z.P == nil {
		return json.Unmarshal([]byte(`{"type":["string","null"],"not":{"$ref":"#/components/schemas/bad name"}}`), s)
	}
	return json.Unmarshal([]byte(`{"type":"string","minLength":2}`), s)
}

type (
	dnIzArm struct{}
	dnIq    string
)

func (dnIzArm) JSONSchemaOneOf() []any { return []any{dnIz{P: &dnInner{X: "q"}}, 1} }
func (dnIq) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/components/schemas/dnIz"},{"type":"integer"}]}`), s)
}

// The roots sort by name, so dnIzAArm is walked before dnIzBQ and dnIzAQ
// before dnIzBArm.
type (
	dnIzAQ struct {
		A dnIzArm `json:"a"`
		Q dnIq    `json:"q"`
	}
	dnIzQA struct {
		Q dnIq    `json:"q"`
		A dnIzArm `json:"a"`
	}
	dnIzAArm struct {
		A dnIzArm `json:"a"`
	}
	dnIzBQ struct {
		Q dnIq `json:"q"`
	}
	dnIzAQ2 struct {
		Q dnIq `json:"q"`
	}
	dnIzBArm struct {
		A dnIzArm `json:"a"`
	}
)

// TestZeroFormUnclaimedNameGivesNoNull pins that dnIz, whose zero receiver
// lists null beside a $ref to a name nothing claims, gives its references no
// null: only templates reach it, so its component is the template's form.
func TestZeroFormUnclaimedNameGivesNoNull(t *testing.T) {
	const (
		ref = `{"$ref":"#/components/schemas/`
		iqz = `"dnIq":{"oneOf":[` + ref + `dnIz"},{"type":"integer"}]},"dnIz":{"type":"string","minLength":2},`
		arm = `"dnIzArm":{"oneOf":[` + ref + `dnIz"},{"type":"integer","format":"int64"}]}`
		a   = `{"type":"object","properties":{"a":` + ref + `dnIzArm"}},"required":["a"]}`
		q   = `{"type":"object","properties":{"q":` + ref + `dnIq"}},"required":["q"]}`
	)
	for _, c := range []struct {
		roots []reflect.Type
		want  string
	}{
		{
			[]reflect.Type{reflect.TypeFor[dnIzAQ]()},
			`{` + iqz + `"dnIzAQ":{"type":"object","properties":{"a":` + ref + `dnIzArm"},"q":` + ref + `dnIq"}},"required":["a","q"]},` + arm + `}`,
		},
		{
			[]reflect.Type{reflect.TypeFor[dnIzQA]()},
			`{` + iqz + arm + `,"dnIzQA":{"type":"object","properties":{"q":` + ref + `dnIq"},"a":` + ref + `dnIzArm"}},"required":["q","a"]}}`,
		},
		{[]reflect.Type{reflect.TypeFor[dnIzAArm](), reflect.TypeFor[dnIzBQ]()}, `{` + iqz + `"dnIzAArm":` + a + `,` + arm + `,"dnIzBQ":` + q + `}`},
		{[]reflect.Type{reflect.TypeFor[dnIzAQ2](), reflect.TypeFor[dnIzBArm]()}, `{` + iqz + `"dnIzAQ2":` + q + `,` + arm + `,"dnIzBArm":` + a + `}`},
	} {
		if got := walkJSON(t, nil, c.roots...); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.roots, got, c.want)
		}
	}
	r := &reflector.Reflector{}
	for _, root := range []reflect.Type{reflect.TypeFor[dnIzAQ](), reflect.TypeFor[dnIzQA]()} {
		for _, doc := range []string{`{"a":"ab","q":"ab"}`, `{"a":1,"q":1}`} {
			if err := validateDoc(r, root, []byte(doc)); err != nil {
				t.Errorf("%v %s: %v", root, doc, err)
			}
		}
		for _, doc := range []string{`{"a":null,"q":1}`, `{"a":1,"q":null}`} {
			if err := validateDoc(r, root, []byte(doc)); err == nil {
				t.Errorf("%v %s validates, though dnIz admits no null", root, doc)
			}
		}
	}
}

// dnTplObj lists null beside object on the zero receiver only; dnTplStr lists
// null beside string on a template value only, its zero receiver panicking.
// Only templates reach either, so a template's form is each one's component.
type (
	dnTplObj struct {
		P *dnInner `json:"-"`
	}
	dnTplStr struct {
		P *dnInner `json:"-"`
	}
)

func (o dnTplObj) PrepareJSONSchema(s *jsonschema.Schema) error {
	if o.P == nil {
		return json.Unmarshal([]byte(`{"type":["object","null"]}`), s)
	}
	return json.Unmarshal([]byte(`{"type":"string","minLength":2}`), s)
}

func (o dnTplStr) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["string","null"],"minLength":2,"description":"` + o.P.X + `"}`), nil
}

type (
	dnTplObjArm struct{}
	dnTplStrArm struct{}
	dnTplObjQ   string
	dnTplStrQ   string
)

func (dnTplObjArm) JSONSchemaOneOf() []any { return []any{dnTplObj{P: &dnInner{X: "q"}}, 1} }
func (dnTplStrArm) JSONSchemaOneOf() []any { return []any{dnTplStr{P: &dnInner{X: "q"}}, 1} }
func (dnTplObjQ) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/components/schemas/dnTplObj"},{"type":"integer"}]}`), s)
}
func (dnTplStrQ) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/components/schemas/dnTplStr"},{"type":"integer"}]}`), s)
}

type dnTplHold[A, Q any] struct {
	A A `json:"a"`
	Q Q `json:"q"`
}

type dnTplHoldQA[A, Q any] struct {
	Q Q `json:"q"`
	A A `json:"a"`
}

// The roots sort by name, so dnTplAArm is walked before dnTplBQ and dnTplAQ
// before dnTplBArm.
type (
	dnTplAArm[A any] struct {
		A A `json:"a"`
	}
	dnTplBQ[Q any] struct {
		Q Q `json:"q"`
	}
	dnTplAQ[Q any] struct {
		Q Q `json:"q"`
	}
	dnTplBArm[A any] struct {
		A A `json:"a"`
	}
)

// TestNullFromOwningForm pins that a reference admits null by the form that
// owns the name it carries: a template's form where only templates reach the
// type, whatever its zero receiver declares, in every reach order.
func TestNullFromOwningForm(t *testing.T) {
	for _, c := range []struct {
		name, arm, q string
		roots        [][]reflect.Type
		def          string
		null         bool
	}{
		{
			"dnTplObj", "dnTplObjArm", "dnTplObjQ",
			[][]reflect.Type{
				{reflect.TypeFor[dnTplHold[dnTplObjArm, dnTplObjQ]]()}, {reflect.TypeFor[dnTplHoldQA[dnTplObjArm, dnTplObjQ]]()},
				{reflect.TypeFor[dnTplAArm[dnTplObjArm]](), reflect.TypeFor[dnTplBQ[dnTplObjQ]]()},
				{reflect.TypeFor[dnTplAQ[dnTplObjQ]](), reflect.TypeFor[dnTplBArm[dnTplObjArm]]()},
			},
			`{"type":"string","minLength":2}`, false,
		},
		{
			"dnTplStr", "dnTplStrArm", "dnTplStrQ",
			[][]reflect.Type{
				{reflect.TypeFor[dnTplHold[dnTplStrArm, dnTplStrQ]]()}, {reflect.TypeFor[dnTplHoldQA[dnTplStrArm, dnTplStrQ]]()},
				{reflect.TypeFor[dnTplAArm[dnTplStrArm]](), reflect.TypeFor[dnTplBQ[dnTplStrQ]]()},
				{reflect.TypeFor[dnTplAQ[dnTplStrQ]](), reflect.TypeFor[dnTplBArm[dnTplStrArm]]()},
			},
			`{"type":"string","minLength":2,"description":"q"}`, true,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			ref := `{"$ref":"#/components/schemas/` + c.name + `"}`
			if c.null {
				ref = `{"anyOf":[` + ref + `,{"type":"null","enum":[null]}]}`
			}
			want := map[string]string{
				c.name: c.def,
				c.arm:  `{"oneOf":[` + ref + `,{"type":"integer","format":"int64"}]}`,
				c.q:    `{"oneOf":[` + ref + `,{"type":"integer"}]}`,
			}
			for _, roots := range c.roots {
				out, err := reflectWith(t, nil, roots...)
				if err != nil {
					t.Fatalf("%v: %v", roots, err)
				}
				for name, w := range want {
					if got := componentJSON(t, out, name); got != w {
						t.Errorf("%v %s:\n got  %s\n want %s", roots, name, got, w)
					}
				}
			}
			r := &reflector.Reflector{}
			for _, roots := range c.roots[:2] {
				root := roots[0]
				for _, doc := range []string{`{"a":"ab","q":"ab"}`, `{"a":1,"q":1}`} {
					if err := validateDoc(r, root, []byte(doc)); err != nil {
						t.Errorf("%v %s: %v", root, doc, err)
					}
				}
				for _, doc := range []string{`{"a":null,"q":1}`, `{"a":1,"q":null}`} {
					switch err := validateDoc(r, root, []byte(doc)); {
					case c.null && err != nil:
						t.Errorf("%v %s: %v", root, doc, err)
					case !c.null && err == nil:
						t.Errorf("%v %s validates, though %s admits no null", root, doc, c.name)
					}
				}
			}
		})
	}
}

// Shared and NullOnly share their names with collide's inlined types, which
// have no component, so a reference to either name stands for these.
type (
	Shared struct {
		X string `json:"x"`
	}
	NullOnly struct {
		X string `json:"x"`
	}
	dnSharedArm   struct{}
	dnNullOnlyArm struct{}
)

func (dnSharedArm) JSONSchemaOneOf() []any   { return []any{Shared{}, 1} }
func (dnNullOnlyArm) JSONSchemaOneOf() []any { return []any{NullOnly{}, dnCode("")} }

type dnInlinedName struct {
	A collide.Shared    `json:"a"`
	N collide.NullOnly  `json:"n"`
	L []Shared          `json:"l"`
	M map[string]Shared `json:"m"`
	O dnSharedArm       `json:"o"`
	P dnNullOnlyArm     `json:"p"`
}

// TestRefNamesNoInlinedDefinition pins that a reference's null is judged by
// the definition its name stands for, never by an inlined one of another
// package that shares the name: an element, a map value and an arm to Shared
// admit no null, and an arm to NullOnly is not the null arm.
func TestRefNamesNoInlinedDefinition(t *testing.T) {
	const (
		ref    = `{"$ref":"#/components/schemas/`
		shared = ref + `Shared"}`
	)
	out, err := reflectWith(t, nil, reflect.TypeFor[dnInlinedName]())
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"Shared":        `{"type":"object","properties":{"x":{"type":"string"}},"required":["x"]}`,
		"NullOnly":      `{"type":"object","properties":{"x":{"type":"string"}},"required":["x"]}`,
		"dnSharedArm":   `{"oneOf":[` + shared + `,{"type":"integer","format":"int64"}]}`,
		"dnNullOnlyArm": `{"oneOf":[` + ref + `NullOnly"},` + dnCodeNull + `]}`,
		"dnInlinedName": `{"type":"object","properties":{"a":{"type":"string"},"n":{"type":"null","enum":[null]},` +
			`"l":{"type":["array","null"],"items":` + shared + `},"m":{"type":["object","null"],"additionalProperties":` + shared + `},` +
			`"o":` + ref + `dnSharedArm"},"p":` + ref + `dnNullOnlyArm"}},"required":["a","n","l","m","o","p"]}`,
	} {
		wantComponent(t, out, name, want)
	}
	r := &reflector.Reflector{}
	root := reflect.TypeFor[dnInlinedName]()
	if err := validateDoc(r, root, []byte(`{"a":"s","n":null,"l":[{"x":""}],"m":{"k":{"x":""}},"o":1,"p":{"x":""}}`)); err != nil {
		t.Errorf("valid document: %v", err)
	}
	for _, doc := range []string{
		`{"a":"s","n":null,"l":[null],"m":{},"o":1,"p":"a"}`,
		`{"a":"s","n":null,"l":[],"m":{"k":null},"o":1,"p":"a"}`,
		`{"a":"s","n":null,"l":[],"m":{},"o":null,"p":"a"}`,
	} {
		if err := validateDoc(r, root, []byte(doc)); err == nil {
			t.Errorf("%s validates, though Shared admits no null", doc)
		}
	}
	if err := validateDoc(r, root, []byte(`{"a":"s","n":null,"l":[],"m":{},"o":1,"p":null}`)); err != nil {
		t.Errorf("null at p: %v", err)
	}
}

// dnHidL writes itself only through a pointer, so a map value holding it
// admits a null its definition lacks: Hidden and dnHidÜ, reached only as map
// values, have definitions that are built and never emitted.
type (
	dnHidL []string
	Hidden struct{ F dnHidL }
	dnHidÜ struct{ F dnHidL }
)

func (*dnHidL) MarshalJSON() ([]byte, error) { return []byte(`[]`), nil }

func (Hidden) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.AddType(jsonschema.Null)
	return nil
}

type (
	dnHidArm   struct{}
	dnPrepHidU string
)

func (dnHidArm) JSONSchemaOneOf() []any { return []any{collide.Hidden{}, 1} }
func (dnPrepHidU) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/components/schemas/dnHidÜ"},{"type":"integer"}]}`), s)
}

type (
	dnHidFirst struct {
		H map[string]Hidden         `json:"h"`
		L []collide.Hidden          `json:"l"`
		M map[string]collide.Hidden `json:"m"`
		O dnHidArm                  `json:"o"`
	}
	dnHidLast struct {
		O dnHidArm                  `json:"o"`
		M map[string]collide.Hidden `json:"m"`
		L []collide.Hidden          `json:"l"`
		H map[string]Hidden         `json:"h"`
	}
	dnHidUFirst struct {
		U map[string]dnHidÜ `json:"u"`
		P dnPrepHidU        `json:"p"`
	}
	dnHidULast struct {
		P dnPrepHidU        `json:"p"`
		U map[string]dnHidÜ `json:"u"`
	}
	dnHidFailFirst struct {
		U dnBadÜE    `json:"u"`
		N dnZeroFail `json:"n"`
		P dnPrepBadE `json:"p"`
	}
	dnHidFailLast struct {
		P dnPrepBadE `json:"p"`
		N dnZeroFail `json:"n"`
		U dnBadÜE    `json:"u"`
	}
)

// TestRefNamesNoHiddenDefinition pins that a name resolves only to a
// definition the call emits: Hidden shares its name with collide's emitted
// type, so an element, a map value and an arm to Hidden admit no null, and a
// Preparer's $ref to dnHidÜ names no component. A walk that ends in dnZeroFail's
// failure still emits dnBadÜE, so the $ref to it is kept and the failure is
// the error.
func TestRefNamesNoHiddenDefinition(t *testing.T) {
	const hidden = `{"$ref":"#/components/schemas/Hidden"}`
	for _, root := range []reflect.Type{reflect.TypeFor[dnHidFirst](), reflect.TypeFor[dnHidLast]()} {
		out, err := reflectWith(t, nil, root)
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]string{
			"Hidden":   `{"type":"object","properties":{"b":{"type":"integer","format":"int64"}},"required":["b"]}`,
			"dnHidArm": `{"oneOf":[` + hidden + `,{"type":"integer","format":"int64"}]}`,
		} {
			wantComponent(t, out, name, want)
		}
		checkCompProps(t, out, root.Name(), []compPropWant{
			{"l", `{"type":["array","null"],"items":` + hidden + `}`, true},
			{"m", `{"type":["object","null"],"additionalProperties":` + hidden + `}`, true},
		})
		r := &reflector.Reflector{}
		if err := validateDoc(r, root, []byte(`{"h":{"k":null},"l":[{"b":1}],"m":{"k":{"b":1}},"o":1}`)); err != nil {
			t.Errorf("%v valid document: %v", root, err)
		}
		for _, doc := range []string{
			`{"h":{},"l":[null],"m":{},"o":1}`,
			`{"h":{},"l":[],"m":{"k":null},"o":1}`,
			`{"h":{},"l":[],"m":{},"o":null}`,
		} {
			if err := validateDoc(r, root, []byte(doc)); err == nil {
				t.Errorf("%v %s validates, though Hidden admits no null", root, doc)
			}
		}
	}
	const want = `reflector: dnPrepHidU.oneOf[0]: compat.dnPrepHidU declares $ref "#/components/schemas/dnHidÜ", which names no component; ` +
		`write "#/definitions/<Name>", or "#/components/schemas/<Name>" in a Preparer's result, with <Name> matching ^[a-zA-Z0-9._-]+$, ` +
		`and list a schema owned outside the document with Components.ExternalRefs`
	for _, root := range []reflect.Type{reflect.TypeFor[dnHidUFirst](), reflect.TypeFor[dnHidULast]()} {
		if _, err := reflectWith(t, nil, root); err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", root, err, want)
		}
	}
	for _, root := range []reflect.Type{reflect.TypeFor[dnHidFailFirst](), reflect.TypeFor[dnHidFailLast]()} {
		want := "reflector: reflecting " + root.String() + ": no inner"
		if _, err := reflectWith(t, nil, root); err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", root, err, want)
		}
	}
}
