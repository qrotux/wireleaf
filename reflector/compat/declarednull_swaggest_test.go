package compat

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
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

// The Preparer pass runs on its own engine, so it adds no marshaler report.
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

// dnArmLate reaches dnNullDef after the Preparer's combinator, so its $ref
// arm to it does not count as the null arm (docs/reflector.md).
type dnArmLate struct {
	C dnCode           `json:"c"`
	V dnPrepArmNullDef `json:"v"`
	N dnNullDef        `json:"n"`
}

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
// reference unwrapped, so null matches exactly one arm. A Preparer's $ref arm
// counts only when its definition is reached before the combinator.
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
		root := reflect.TypeFor[dnArmLate]()
		out, err := reflectWith(t, nil, root)
		if err != nil {
			t.Fatal(err)
		}
		wantComponent(t, out, "dnPrepArmNullDef", `{"oneOf":[`+dnCodeNull+`,`+nullDef+`]}`)
		err = validateDoc(&reflector.Reflector{}, root, []byte(`{"c":"a","n":null,"v":null}`))
		if err == nil || !strings.Contains(err.Error(), "'oneOf' failed") {
			t.Errorf("null at v: got %v, want a oneOf failure", err)
		}
	})
	// An exposer's $ref arm to a null-only definition counts only when the
	// definition is also reached outside that exposer's arms, in either order.
	t.Run("exposer arm", func(t *testing.T) {
		for _, c := range []struct {
			root    reflect.Type
			want    string
			doc     string
			failure bool
		}{
			{reflect.TypeFor[dnExpHold](), `{"oneOf":[` + nullDef + `,` + dnCodeRef + `]}`, `{"n":null,"v":null}`, false},
			{reflect.TypeFor[dnExpLate](), `{"oneOf":[` + nullDef + `,` + dnCodeRef + `]}`, `{"n":null,"v":null}`, false},
			{reflect.TypeFor[dnExpOnly](), `{"oneOf":[` + nullDef + `,` + dnCodeNull + `]}`, `{"v":null}`, true},
		} {
			t.Run(c.root.Name(), func(t *testing.T) {
				out, err := reflectWith(t, nil, c.root)
				if err != nil {
					t.Fatal(err)
				}
				wantComponent(t, out, "dnArmExposer", c.want)
				err = validateDoc(&reflector.Reflector{}, c.root, []byte(c.doc))
				switch {
				case c.failure && (err == nil || !strings.Contains(err.Error(), "'oneOf' failed")):
					t.Errorf("null at v: got %v, want a oneOf failure", err)
				case !c.failure && err != nil:
					t.Errorf("null at v: %v", err)
				}
			})
		}
	})
}
