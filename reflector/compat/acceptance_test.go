package compat

import (
	"encoding/json"
	"errors"
	"math/big"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"

	oracle "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/reflector"
)

// acCase is a root set and the reflector's expected result: the marshalled
// components, or with err set the error's text.
type acCase struct {
	name  string
	roots []reflect.Type
	want  string
	err   bool
}

// checkAcceptance reflects every case's roots in the given order and in
// reverse, which must not change the result.
func checkAcceptance(t *testing.T, r *reflector.Reflector, cases []acCase) {
	t.Helper()
	for _, c := range cases {
		rev := make([]reflect.Type, len(c.roots))
		for i, rt := range c.roots {
			rev[len(c.roots)-1-i] = rt
		}
		for _, roots := range [][]reflect.Type{c.roots, rev} {
			out, err := r.ReflectComponents(roots, nil)
			var got string
			switch {
			case err != nil && c.err:
				got = err.Error()
			case err != nil:
				t.Errorf("%s %v: %v", c.name, roots, err)
				continue
			case c.err:
				t.Errorf("%s %v: no error, want %s", c.name, roots, c.want)
				continue
			default:
				b, err := json.Marshal(out)
				if err != nil {
					t.Fatal(err)
				}
				got = string(b)
			}
			if got != c.want {
				t.Errorf("%s %v:\n got  %s\n want %s", c.name, roots, got, c.want)
			}
		}
	}
}

func types(ts ...reflect.Type) []reflect.Type { return ts }

type acExposed struct {
	VS  []*XE            `json:"vs"`
	VSS []**XE           `json:"vss"`
	VPP **XE             `json:"vpp"`
	VM  map[string]**XE  `json:"vm"`
	PS  []*XEP           `json:"ps"`
	PSS []**XEP          `json:"pss"`
	PPP **XEP            `json:"ppp"`
	PM  map[string]**XEP `json:"pm"`
}

// TestExposerBehindPointers pins a declared schema at every pointer depth and
// in every container, through a value and a pointer receiver, the same
// whichever root comes first. A declared type describes what it writes, so
// the marshaler check does not report it.
func TestExposerBehindPointers(t *testing.T) {
	ref := func(name string) string {
		return `{"anyOf":[{"$ref":"#/components/schemas/` + name + `"},{"type":"null","enum":[null]}]}`
	}
	want := `{"XE":{"type":"string","format":"xe"},"XEP":{"type":"string","format":"xep"},"acExposed":{"type":"object","properties":{` +
		`"vs":{"type":["array","null"],"items":` + ref("XE") + `},` +
		`"vss":{"type":["array","null"],"items":` + ref("XE") + `},` +
		`"vpp":` + ref("XE") + `,` +
		`"vm":{"type":["object","null"],"additionalProperties":` + ref("XE") + `},` +
		`"ps":{"type":["array","null"],"items":` + ref("XEP") + `},` +
		`"pss":{"type":["array","null"],"items":` + ref("XEP") + `},` +
		`"ppp":` + ref("XEP") + `,` +
		`"pm":{"type":["object","null"],"additionalProperties":` + ref("XEP") + `}},` +
		`"required":["vs","vss","vpp","vm","ps","pss","ppp","pm"]}}`
	roots := types(reflect.TypeFor[acExposed](), reflect.TypeFor[XE]())
	checkAcceptance(t, &reflector.Reflector{}, []acCase{
		{"exposed", roots[:1], want, false},
		{"exposed and root", roots, want, false},
	})
}

// TestHooksBehindPointers pins a Preparer behind one and two pointers: both
// reaches resolve to the same schema, which carries the hook, in both root
// orders.
func TestHooksBehindPointers(t *testing.T) {
	want := `{"HkP1":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/PrepS"},{"type":"null","enum":[null]}]}},"required":["v"]},` +
		`"HkP2":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/PrepS"},{"type":"null","enum":[null]}]}},"required":["v"]},` +
		`"PrepS":{"type":"string","enum":["a"],"format":"prep"}}`
	checkAcceptance(t, &reflector.Reflector{}, []acCase{
		{"one and two pointers", types(reflect.TypeFor[HkP1](), reflect.TypeFor[HkP2]()), want, false},
	})
}

// TestExposerValueIsNotEdited pins an Exposer that returns a package-level
// schema value: a property reach leaves the value as it was, so a later
// element reach still sees the declared null.
func TestExposerValueIsNotEdited(t *testing.T) {
	roShared = newShared()
	before := newShared()
	r := &reflector.Reflector{}
	if _, err := r.ReflectComponents(types(reflect.TypeFor[roCachedProp]()), nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(roShared, before) {
		t.Fatalf("the property reach edited the declared value: %+v", roShared)
	}
	out, err := r.ReflectComponents(types(reflect.TypeFor[roCachedElem]()), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(roShared, before) {
		t.Fatalf("the element reach edited the declared value: %+v", roShared)
	}
	got, err := json.Marshal(out["roCachedElem"].Props[0].Schema.Items)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"type":["string","null"]}`; string(got) != want {
		t.Errorf("items = %s, want %s", got, want)
	}
}

// PDep reads a field in its Preparer, so it panics on a zero receiver.
type PDep struct{ P *DepInner }

func (d PDep) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithFormat(d.P.X)
	return nil
}

type (
	acDepArm   struct{}
	acPDepArm  struct{}
	acPDepTwo  struct{}
	acDepHold  struct{ A acDepArm }
	acPDepHold struct{ A acPDepArm }
	acPDepTwoH struct{ A acPDepTwo }
	acDepField struct {
		D Dep `json:"d"`
	}
	acPDepField struct {
		D PDep `json:"d"`
	}
	acPDepDeep struct {
		A **PDep `json:"a"`
		B PDep   `json:"b"`
	}
	acPDepDeepRev struct {
		B PDep   `json:"b"`
		A **PDep `json:"a"`
	}
	acPDepMixed struct {
		A acPDepArm `json:"a"`
		F PDep      `json:"f"`
	}
)

func (acDepArm) JSONSchemaOneOf() []any  { return []any{Dep{P: &DepInner{X: "a"}}, 0} }
func (acPDepArm) JSONSchemaOneOf() []any { return []any{PDep{P: &DepInner{X: "a"}}, 0} }
func (acPDepTwo) JSONSchemaOneOf() []any { return []any{PDep{P: &DepInner{X: "a"}}, PDep{}} }

// TestSchemaMethodReceivers pins the receiver each reach calls an Exposer or
// a Preparer on, and which reach defines the component.
func TestSchemaMethodReceivers(t *testing.T) {
	const nilDeref = "runtime error: invalid memory address or nil pointer dereference"
	checkAcceptance(t, &reflector.Reflector{}, []acCase{
		{"template", types(reflect.TypeFor[acDepHold]()), `{"Dep":{"type":"string","format":"a"},"acDepArm":{"oneOf":[{"$ref":"#/components/schemas/Dep"},{"type":"integer","format":"int64"}]},"acDepHold":{"type":"object","properties":{"A":{"$ref":"#/components/schemas/acDepArm"}},"required":["A"]}}`, false},
		{"preparer template", types(reflect.TypeFor[acPDepHold]()), `{"DepInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},"PDep":{"type":"object","format":"a","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/DepInner"},{"type":"null","enum":[null]}]}},"required":["P"]},"acPDepArm":{"oneOf":[{"$ref":"#/components/schemas/PDep"},{"type":"integer","format":"int64"}]},"acPDepHold":{"type":"object","properties":{"A":{"$ref":"#/components/schemas/acPDepArm"}},"required":["A"]}}`, false},
		{"field", types(reflect.TypeFor[acDepField]()), `reflector: acDepField.d: compat.Dep.JSONSchema panicked on a zero receiver: ` + nilDeref + `; a schema method must not depend on field values`, true},
		{"preparer field", types(reflect.TypeFor[acPDepField]()), `reflector: acPDepField.d: compat.PDep.PrepareJSONSchema panicked on a zero receiver: ` + nilDeref + `; a schema method must not depend on field values`, true},
		{"preparer field and template", types(reflect.TypeFor[acPDepMixed]()), `{"DepInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},"PDep":{"type":"object","format":"a","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/DepInner"},{"type":"null","enum":[null]}]}},"required":["P"]},"acPDepArm":{"oneOf":[{"$ref":"#/components/schemas/PDep"},{"type":"integer","format":"int64"}]},"acPDepMixed":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/acPDepArm"},"f":{"$ref":"#/components/schemas/PDep"}},"required":["a","f"]}}`, false},
		{"behind two pointers", types(reflect.TypeFor[acPDepDeep]()), `{"DepInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},"PDep":{"type":"object","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/DepInner"},{"type":"null","enum":[null]}]}},"required":["P"]},"acPDepDeep":{"type":"object","properties":{"a":{"anyOf":[{"$ref":"#/components/schemas/PDep"},{"type":"null","enum":[null]}]},"b":{"$ref":"#/components/schemas/PDep"}},"required":["a","b"]}}`, false},
		{"behind two pointers, reversed", types(reflect.TypeFor[acPDepDeepRev]()), `{"DepInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},"PDep":{"type":"object","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/DepInner"},{"type":"null","enum":[null]}]}},"required":["P"]},"acPDepDeepRev":{"type":"object","properties":{"b":{"$ref":"#/components/schemas/PDep"},"a":{"anyOf":[{"$ref":"#/components/schemas/PDep"},{"type":"null","enum":[null]}]}},"required":["b","a"]}}`, false},
		{"a populated and a panicking template", types(reflect.TypeFor[acPDepTwoH]()), `{"DepInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},"PDep":{"type":"object","format":"a","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/DepInner"},{"type":"null","enum":[null]}]}},"required":["P"]},"acPDepTwo":{"oneOf":[{"$ref":"#/components/schemas/PDep"},{"$ref":"#/components/schemas/PDep"}]},"acPDepTwoH":{"type":"object","properties":{"A":{"$ref":"#/components/schemas/acPDepTwo"}},"required":["A"]}}`, false},
	})
}

// acObjPrep is written as a string by its value MarshalText; its Preparer
// fails on any schema but an object.
type acObjPrep struct {
	N int `json:"n"`
}

func (acObjPrep) MarshalText() ([]byte, error) { return []byte("o"), nil }

func (acObjPrep) PrepareJSONSchema(s *jsonschema.Schema) error {
	if !s.HasType(jsonschema.Object) {
		return errors.New("not an object")
	}
	s.WithDescription("obj")
	return nil
}

// acLvPrep is an integer written as a string, whose Preparer writes a
// string enum.
type acLvPrep int

func (acLvPrep) MarshalText() ([]byte, error) { return []byte("low"), nil }

func (acLvPrep) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithEnum("low", "high")
	return nil
}

// PF is a struct written as a string whose Preparer reads a field, so it
// panics on a zero receiver; its string form stays trivially inlined.
type PF struct{ P *DepInner }

func (PF) MarshalText() ([]byte, error) { return []byte("pf"), nil }

func (p PF) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithDescription(p.P.X)
	return nil
}

type (
	acObjPrepDeep struct {
		V **acObjPrep `json:"v"`
	}
	acObjPrepField struct {
		V acObjPrep `json:"v"`
	}
	acLvPrepField struct {
		V acLvPrep `json:"v"`
	}
	acPFDeep struct {
		A **PF `json:"a"`
		B PF   `json:"b"`
	}
	acPFArm   struct{}
	acPFMixed struct {
		A acPFArm `json:"a"`
		F PF      `json:"f"`
	}
)

func (acPFArm) JSONSchemaOneOf() []any { return []any{PF{P: &DepInner{X: "a"}}, 0} }

// fmtNested is FmtHolder's error: the nested map values inside m would refer
// to FmtNode's component, the string its field f is written as.
const fmtNested = "reflector: FmtHolder.m.additionalProperties: compat.FmtNode has another form inside a map value, where encoding/json calls no pointer-receiver write method on it or on what it holds by value, and that form holds it again other than through another type's component; its component is the form it has at a root, field, slice element, pointer or template value, so the nested value has no component to refer to; hold it through a pointer inside map values, such as map[K]*FmtNode"

// TestFlipClassTags pins a Preparer on a type whose node flips: its result is
// read as written, so properties added to the string are refused where the
// node flips, and are kept where it does not; one
// that fails there follows the fallbacks of any failing method.
func TestFlipClassTags(t *testing.T) {
	fmtNode := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[FmtNode](): true}}
	checkAcceptance(t, fmtNode, []acCase{
		{"preparer on a flipped field", types(reflect.TypeFor[PrepFlipHolder]()), `reflector: PrepFlipText: keyword "properties" is not representable on a scalar; drop it`, true},
		{"preparer root", types(reflect.TypeFor[PrepFlipText]()), `reflector: PrepFlipText: keyword "properties" is not representable on a scalar; drop it`, true},
		{"string enum", types(reflect.TypeFor[acLvPrepField]()), `{"acLvPrep":{"type":"string","enum":["low","high"]},"acLvPrepField":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/acLvPrep"}},"required":["v"]}}`, false},
		{"failing behind two pointers", types(reflect.TypeFor[acObjPrepDeep]()), `{"acObjPrepDeep":{"type":"object","properties":{"v":{"type":["string","null"]}},"required":["v"]}}`, false},
		{"failing at a root", types(reflect.TypeFor[acObjPrep]()), `reflector: reflecting compat.acObjPrep: not an object`, true},
		{"failing at a field", types(reflect.TypeFor[acObjPrepField]()), `reflector: reflecting compat.acObjPrepField: not an object`, true},
		{"format on a map-value cycle", types(reflect.TypeFor[FmtHolder]()), fmtNested, true},
		{"panicking behind two pointers", types(reflect.TypeFor[acPFDeep]()), `{"acPFDeep":{"type":"object","properties":{"a":{"type":["string","null"]},"b":{"type":"string"}},"required":["a","b"]}}`, false},
		{"panicking field beside a template", types(reflect.TypeFor[acPFMixed]()), `{"acPFArm":{"oneOf":[{"type":"string","description":"a"},{"type":"integer","format":"int64"}]},"acPFMixed":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/acPFArm"},"f":{"type":"string","description":"a"}},"required":["a","f"]}}`, false},
	})
}

// acCyc's Preparer reads the value, so a live template differs from the zero
// receiver; acCycEq's does not.
type acCyc struct {
	Next *acCyc `json:"next"`
	V    int    `json:"v"`
}

func (c acCyc) PrepareJSONSchema(s *jsonschema.Schema) error {
	if c.V != 0 {
		s.WithTitle("live")
	}
	return nil
}

type acCycEq struct {
	Next *acCycEq `json:"next"`
	V    int      `json:"v"`
}

func (acCycEq) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithTitle("cyc")
	return nil
}

type (
	acCycArm    struct{}
	acCycEqArm  struct{}
	acCycHolder struct {
		A acCycArm `json:"a"`
		N acCyc    `json:"n"`
	}
	acCycEqHolder struct {
		A acCycEqArm `json:"a"`
		N acCycEq    `json:"n"`
	}
)

func (acCycArm) JSONSchemaOneOf() []any {
	c := &acCyc{V: 1}
	c.Next = c
	return []any{c}
}

func (acCycEqArm) JSONSchemaOneOf() []any {
	c := &acCycEq{V: 1}
	c.Next = c
	return []any{c}
}

// TestInlineCycles pins a Preparer type whose map-value form contains itself,
// and a template holding a pointer to itself.
func TestInlineCycles(t *testing.T) {
	fmtNode := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[FmtNode](): true}}
	checkAcceptance(t, fmtNode, []acCase{
		{"map-value cycle", types(reflect.TypeFor[FmtHolder]()), fmtNested, true},
		{"self-referential template", types(reflect.TypeFor[acCycHolder]()), `{"acCyc":{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/acCyc"},{"type":"null","enum":[null]}]},"v":{"type":"integer","format":"int64"}},"required":["next","v"]},"acCycArm":{"oneOf":[{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/acCyc"},{"type":"null","enum":[null]}]},"v":{"type":"integer","format":"int64"}},"required":["next","v"],"title":"live"}]},"acCycHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/acCycArm"},"n":{"$ref":"#/components/schemas/acCyc"}},"required":["a","n"]}}`, false},
		{"self-referential template, same form", types(reflect.TypeFor[acCycEqHolder]()), `{"acCycEq":{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/acCycEq"},{"type":"null","enum":[null]}]},"v":{"type":"integer","format":"int64"}},"required":["next","v"],"title":"cyc"},"acCycEqArm":{"oneOf":[{"$ref":"#/components/schemas/acCycEq"}]},"acCycEqHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/acCycEqArm"},"n":{"$ref":"#/components/schemas/acCycEq"}},"required":["a","n"]}}`, false},
	})
	// The walk refuses the shape before the marshaler check runs.
	checkAcceptance(t, &reflector.Reflector{}, []acCase{
		{"map-value cycle, unacknowledged", types(reflect.TypeFor[FmtHolder]()), fmtNested, true},
	})
	t.Run("another form", func(t *testing.T) {
		checkReaches(t, []reachCase{
			// The field defines the string form, so the map values nested in
			// the holder's map value have no component of their own form.
			{"another form", roots(reflect.TypeFor[icFmtHolder]()),
				"reflector: icFmtHolder.m.additionalProperties: compat.icFmt has another form inside a map value, where encoding/json calls no pointer-receiver write method on it or on what it holds by value, and that form holds it again other than through another type's component; its component is the form it has at a root, field, slice element, pointer or template value, so the nested value has no component to refer to; hold it through a pointer inside map values, such as map[K]*icFmt", true},
		}, reflect.TypeFor[icFmt]())
	})
}

type (
	acFmtMap struct {
		M map[string]FmtNode `json:"m"`
	}
	acFmtPtr struct {
		P *FmtNode `json:"p"`
	}
	acFmtField struct {
		F FmtNode `json:"f"`
	}
	acFmtSlice struct {
		S []FmtNode `json:"s"`
	}
	acFmtMapPtr struct {
		M map[string]*FmtNode `json:"m"`
	}
	acFmtPtrMap struct {
		P *FmtNode           `json:"p"`
		M map[string]FmtNode `json:"m"`
	}
	acFmtPtrMapPtr struct {
		P *FmtNode            `json:"p"`
		M map[string]*FmtNode `json:"m"`
	}
	acFmtSliceMap struct {
		S []FmtNode          `json:"s"`
		M map[string]FmtNode `json:"m"`
	}
	acFmtArm struct{}
	acFmtTpl struct {
		A acFmtArm           `json:"a"`
		M map[string]FmtNode `json:"m"`
	}
	acFmtStructMap struct {
		M map[string]struct {
			A FmtNode `json:"a"`
		} `json:"m"`
		P *FmtNode `json:"p"`
	}
	acFmtArrMap struct {
		M map[string][1]FmtNode `json:"m"`
		P *FmtNode              `json:"p"`
	}
)

func (acFmtArm) JSONSchemaOneOf() []any { return []any{FmtNode{}} }

// TestFmtNodeWire pins FmtNode against what encoding/json writes: a string
// wherever it is addressable, its recursive object inside map values. Met in
// one of the two forms it has a document the wire validates against; met in
// both, the map values nested in the object would refer to the string
// component, so the walk refuses the shape, and holding it through a pointer
// inside map values gives a document.
func TestFmtNodeWire(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(64 << 20))
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[FmtNode](): true}}
	ref := `{"$ref":"#/components/schemas/FmtNode"}`
	nullRef := `{"anyOf":[` + ref + `,{"type":"null","enum":[null]}]}`
	asObject := `"FmtNode":{"type":"object","format":"node","properties":{"kids":{"type":["object","null"],"additionalProperties":` + ref + `}},"required":["kids"]}`
	asString := `"FmtNode":{"type":"string","format":"node"}`
	holder := func(name, prop, schema string) string {
		return `"` + name + `":{"type":"object","properties":{"` + prop + `":` + schema + `},"required":["` + prop + `"]}`
	}
	nested := func(path string) string {
		return strings.Replace(fmtNested, "FmtHolder.m.additionalProperties", path, 1)
	}
	kids := map[string]FmtNode{"a": {Kids: map[string]FmtNode{"b": {}}}}
	const kidsWire = `{"a":{"kids":{"b":{"kids":null}}}}`

	// The roots are marshalled through a pointer, as the reflector assumes.
	docs := []struct {
		root reflect.Type
		want string
		v    any
		wire string
	}{
		{reflect.TypeFor[acFmtMap](), `{` + asObject + `,` + holder("acFmtMap", "m", `{"type":["object","null"],"additionalProperties":`+ref+`}`) + `}`,
			&acFmtMap{M: kids}, `{"m":` + kidsWire + `}`},
		{reflect.TypeFor[acFmtPtr](), `{` + asString + `,` + holder("acFmtPtr", "p", nullRef) + `}`,
			&acFmtPtr{P: &FmtNode{Kids: kids}}, `{"p":"node"}`},
		{reflect.TypeFor[acFmtField](), `{` + asString + `,` + holder("acFmtField", "f", ref) + `}`,
			&acFmtField{F: FmtNode{Kids: kids}}, `{"f":"node"}`},
		{reflect.TypeFor[acFmtSlice](), `{` + asString + `,` + holder("acFmtSlice", "s", `{"type":["array","null"],"items":`+ref+`}`) + `}`,
			&acFmtSlice{S: []FmtNode{{Kids: kids}}}, `{"s":["node"]}`},
		{reflect.TypeFor[acFmtMapPtr](), `{` + asString + `,` + holder("acFmtMapPtr", "m", `{"type":["object","null"],"additionalProperties":`+nullRef+`}`) + `}`,
			&acFmtMapPtr{M: map[string]*FmtNode{"a": {Kids: kids}, "z": nil}}, `{"m":{"a":"node","z":null}}`},
		{reflect.TypeFor[acFmtPtrMapPtr](), `{` + asString + `,"acFmtPtrMapPtr":{"type":"object","properties":{"p":` + nullRef +
			`,"m":{"type":["object","null"],"additionalProperties":` + nullRef + `}},"required":["p","m"]}}`,
			&acFmtPtrMapPtr{P: &FmtNode{Kids: kids}, M: map[string]*FmtNode{"a": {Kids: kids}, "z": nil}}, `{"p":"node","m":{"a":"node","z":null}}`},
	}
	var cases []acCase
	for _, d := range docs {
		cases = append(cases, acCase{d.root.Name(), types(d.root), d.want, false})
	}
	ptr, mapped := reflect.TypeFor[acFmtPtr](), reflect.TypeFor[acFmtMap]()
	checkAcceptance(t, r, append(cases,
		acCase{"field beside map values", types(reflect.TypeFor[FmtHolder]()), fmtNested, true},
		acCase{"pointer beside map values", types(reflect.TypeFor[acFmtPtrMap]()), nested("acFmtPtrMap.m.additionalProperties"), true},
		acCase{"slice beside map values", types(reflect.TypeFor[acFmtSliceMap]()), nested("acFmtSliceMap.m.additionalProperties"), true},
		acCase{"template beside map values", types(reflect.TypeFor[acFmtTpl]()), nested("acFmtTpl.m.additionalProperties"), true},
		acCase{"struct field in map values", types(reflect.TypeFor[acFmtStructMap]()), nested("acFmtStructMap.m.additionalProperties.a"), true},
		acCase{"array in map values", types(reflect.TypeFor[acFmtArrMap]()), nested("acFmtArrMap.m.additionalProperties.items"), true},
		acCase{"pointer and map values at two roots", types(ptr, mapped), nested("acFmtMap.m.additionalProperties"), true},
	))
	for _, d := range docs {
		doc, err := json.Marshal(d.v)
		if err != nil {
			t.Fatal(err)
		}
		if string(doc) != d.wire {
			t.Errorf("%s wire:\n got  %s\n want %s", d.root.Name(), doc, d.wire)
		}
		if err := validateDoc(r, d.root, doc); err != nil {
			t.Errorf("%s %s: %v", d.root.Name(), doc, err)
		}
	}
	// The string component refuses the object a map value writes, so it cannot
	// stand for both forms.
	if validateDoc(r, ptr, []byte(`{"p":{"kids":null}}`)) == nil {
		t.Error("acFmtPtr admits FmtNode's object form")
	}

	// Each refused shape writes FmtNode as a string at its addressable reach
	// and as an object inside map values, nested ones included; the arm's
	// template value is addressable as a root is.
	for _, c := range []struct {
		v    any
		want string
	}{
		{&FmtHolder{F: FmtNode{Kids: kids}, M: kids}, `{"f":"node","m":` + kidsWire + `}`},
		{&acFmtPtrMap{P: &FmtNode{Kids: kids}, M: kids}, `{"p":"node","m":` + kidsWire + `}`},
		{&acFmtSliceMap{S: []FmtNode{{Kids: kids}}, M: kids}, `{"s":["node"],"m":` + kidsWire + `}`},
		{&FmtNode{Kids: kids}, `"node"`},
		{&acFmtTpl{M: kids}, `{"a":{},"m":` + kidsWire + `}`},
		{&acFmtStructMap{M: map[string]struct {
			A FmtNode `json:"a"`
		}{"x": {A: FmtNode{Kids: kids}}}, P: &FmtNode{}}, `{"m":{"x":{"a":{"kids":` + kidsWire + `}}},"p":"node"}`},
		{&acFmtArrMap{M: map[string][1]FmtNode{"x": {{Kids: kids}}}, P: &FmtNode{}}, `{"m":{"x":[{"kids":` + kidsWire + `}]},"p":"node"}`},
	} {
		b, err := json.Marshal(c.v)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("%T wire:\n got  %s\n want %s", c.v, b, c.want)
		}
	}
}

type acNamedStruct struct {
	V DepInner `json:"v"`
}

// TestNamedErrors pins the errors only swaggest's types reach, each with the
// caller's fix.
func TestNamedErrors(t *testing.T) {
	checkAcceptance(t, &reflector.Reflector{}, []acCase{
		{"jsonschema.Struct", types(reflect.TypeFor[SwStruct]()), `reflector: SwStruct.v: jsonschema.Struct is not supported; declare a named Go type`, true},
		{"embedded jsonschema.Struct", types(reflect.TypeFor[SwStructEmbed]()), `reflector: swEmbedsStruct.Struct: jsonschema.Struct is not supported; declare a named Go type`, true},
		{"a named type instead", types(reflect.TypeFor[acNamedStruct]()), `{"DepInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},"acNamedStruct":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/DepInner"}},"required":["v"]}}`, false},
		{"preparer on a flipped node", types(reflect.TypeFor[PrepFlipHolder]()), `reflector: PrepFlipText: keyword "properties" is not representable on a scalar; drop it`, true},
		{"preparer that targets the string", types(reflect.TypeFor[acLvPrepField]()), `{"acLvPrep":{"type":"string","enum":["low","high"]},"acLvPrepField":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/acLvPrep"}},"required":["v"]}}`, false},
	})
}

// acTP writes text only through a pointer, so acTA's p is a string at a field
// and an object where acTA is not addressable.
type acTP struct{ X int }

func (*acTP) MarshalText() ([]byte, error) { return []byte("p"), nil }

type (
	acTA struct {
		P acTP            `json:"p"`
		M map[string]acTB `json:"m"`
	}
	acTB struct {
		A acTA `json:"a"`
	}
	// acTArmA and acTArmB write what their templates hold: an interface holds
	// acTA or acTB by value, where neither is addressable.
	acTArmA struct {
		V any `json:"v"`
	}
	acTArmB struct {
		V any `json:"v"`
	}
	acTTpl struct {
		V any `json:"v"`
	}
	acTHold struct {
		A acTA    `json:"a"`
		K acTArmB `json:"k"`
		G acTArmA `json:"g"`
	}
)

func (acTArmA) JSONSchemaOneOf() []any { return []any{acTTpl{V: acTA{}}} }
func (acTArmB) JSONSchemaOneOf() []any { return []any{acTTpl{V: acTB{}}} }

// TestTemplateValueBesideFieldWire pins a type with a field reach whose
// template value, which an interface holds by value, holds a map of another
// template-held type: the map values inside that template are written where
// nothing is addressable, so the document must admit an object p there, the
// template values and the holder alike.
func TestTemplateValueBesideFieldWire(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(64 << 20))
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[acTP](): true}}
	root := reflect.TypeFor[acTHold]()
	marshal := func(v any) string {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// Each template value sits at its arm in a holder whose other arm is nil.
	atG := func(v string) string { return `{"a":{"p":"p","m":null},"k":{"v":null},"g":` + v + `}` }
	atK := func(v string) string { return `{"a":{"p":"p","m":null},"k":` + v + `,"g":{"v":null}}` }
	full := acTA{M: map[string]acTB{"k": {}}}
	for _, c := range []struct {
		name, got, wire string
		doc             func(string) string
	}{
		{"template of acTA", marshal(acTArmA{}.JSONSchemaOneOf()[0]), `{"v":{"p":{"X":0},"m":null}}`, atG},
		{"template of acTB", marshal(acTArmB{}.JSONSchemaOneOf()[0]), `{"v":{"a":{"p":{"X":0},"m":null}}}`, atK},
		{"acTA with map values", marshal(acTTpl{V: full}), `{"v":{"p":{"X":0},"m":{"k":{"a":{"p":{"X":0},"m":null}}}}}`, atG},
		{"acTB with map values", marshal(acTTpl{V: acTB{A: full}}), `{"v":{"a":{"p":{"X":0},"m":{"k":{"a":{"p":{"X":0},"m":null}}}}}}`, atK},
		{"holder", marshal(&acTHold{A: full, K: acTArmB{V: acTB{A: full}}, G: acTArmA{V: full}}),
			`{"a":{"p":"p","m":{"k":{"a":{"p":{"X":0},"m":null}}}},"k":{"v":{"a":{"p":{"X":0},"m":{"k":{"a":{"p":{"X":0},"m":null}}}}}},"g":{"v":{"p":{"X":0},"m":{"k":{"a":{"p":{"X":0},"m":null}}}}}}`,
			func(v string) string { return v }},
	} {
		if c.got != c.wire {
			t.Errorf("%s wire:\n got  %s\n want %s", c.name, c.got, c.wire)
		}
		if err := validateDoc(r, root, []byte(c.doc(c.got))); err != nil {
			t.Errorf("%s %s: %v", c.name, c.doc(c.got), err)
		}
	}
}

type (
	// acAcct holds a big.Int by value and itself through pointers inside map
	// values, so its pointer MarshalJSON writes the integer at every reach.
	acAcct struct {
		Bal big.Int            `json:"bal"`
		Sub map[string]*acAcct `json:"sub"`
	}
	acAcctHold struct {
		A acAcct `json:"a"`
	}
	// acSEOwner's s writes acSEItem as a slice element when acSEOwner is not
	// addressable; the acSE types hold acSEOwner through a pointer inside map
	// values, the acSI types acSIItem.
	acSEItem struct {
		P acTP                  `json:"p"`
		Y map[string]*acSEOwner `json:"y"`
	}
	acSEOwner struct {
		M map[string]acSEItem `json:"m"`
		S acSEItems           `json:"s"`
	}
	acSEItems  []acSEItem
	acSEHolder struct {
		V map[string]acSEItem `json:"v"`
	}
	acSIItem struct {
		P acTP                 `json:"p"`
		Y map[string]acSIOwner `json:"y"`
	}
	acSIOwner struct {
		M map[string]*acSIItem `json:"m"`
		S acSIItems            `json:"s"`
	}
	acSIItems  []acSIItem
	acSIHolder struct {
		V map[string]*acSIItem `json:"v"`
	}
	// acTMHold and acTMField hold acTA through a pointer inside map values,
	// beside a template value of acTB, which an interface holds by value.
	acTMArm struct {
		V any `json:"v"`
	}
	acTMHold struct {
		M   map[string]*acTA `json:"m"`
		Arm acTMArm          `json:"arm"`
	}
	acTMField struct {
		M   map[string]*acTA `json:"m"`
		Arm acTArmB          `json:"arm"`
		F   acTA             `json:"f"`
	}
	// acHNS writes text through a pointer only. acGM is met by value only in
	// its template, whose x holds acGM through a pointer, and through
	// pointers inside map values.
	acHNS []int
	acGM  struct {
		C    acHNS            `json:"c"`
		X    any              `json:"x"`
		Kids map[string]*acGM `json:"kids"`
	}
	acGArm struct {
		V any `json:"v"`
	}
	acGU struct {
		P acTP             `json:"p"`
		N map[string]*acGM `json:"n"`
		M map[string]acGU  `json:"m"`
	}
	acGBoth struct {
		U map[string]acGU `json:"u"`
		A acGArm          `json:"a"`
	}
	// acNNT is acNN under a type of its own for the template value, so each
	// type is met where it is not addressable in one way only.
	acNN struct {
		C acHNS `json:"c" minItems:"1"`
	}
	acNNT   acNN
	acNNArm struct {
		V any `json:"v"`
	}
	acNNHold struct {
		M   map[string]acNN `json:"m"`
		Arm acNNArm         `json:"arm"`
	}
)

func (*acSEItems) MarshalText() ([]byte, error) { return []byte("s"), nil }
func (*acSIItems) MarshalText() ([]byte, error) { return []byte("s"), nil }
func (*acHNS) MarshalText() ([]byte, error)     { return []byte("h"), nil }
func (acTMArm) JSONSchemaOneOf() []any {
	return []any{acTTpl{V: acTB{A: acTA{M: map[string]acTB{"k": {}}}}}}
}
func (acGArm) JSONSchemaOneOf() []any  { return []any{acTTpl{V: acGM{X: &acGM{}}}} }
func (acNNArm) JSONSchemaOneOf() []any { return []any{acTTpl{V: acNNT{}}} }

// TestNestedFormFixWire pins the fix docs/reflector.md names for each shape
// the walk refuses with one component per type: each fixed root set is a
// document, the same in both root orders, that admits what encoding/json
// writes for a populated value of each root.
func TestNestedFormFixWire(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(64 << 20))
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{
		reflect.TypeFor[acTP](): true, reflect.TypeFor[acHNS](): true, reflect.TypeFor[big.Int](): true,
		reflect.TypeFor[acSEItems](): true, reflect.TypeFor[acSIItems](): true,
	}}
	acct := acAcct{Bal: *big.NewInt(5), Sub: map[string]*acAcct{"x": {Bal: *big.NewInt(7), Sub: map[string]*acAcct{"y": nil}}}}
	ta := acTA{M: map[string]acTB{"k": {}}}
	marshal := func(v any) string {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	type value struct {
		v    any
		wire string
	}
	for _, c := range []struct {
		name   string
		roots  []reflect.Type
		values []value
	}{
		{"big.Int by value", types(reflect.TypeFor[acAcctHold](), reflect.TypeFor[acAcct]()), []value{
			{&acAcctHold{A: acct}, `{"a":{"bal":5,"sub":{"x":{"bal":7,"sub":{"y":null}}}}}`},
			{&acct, `{"bal":5,"sub":{"x":{"bal":7,"sub":{"y":null}}}}`},
		}},
		{"named slice, owner through a pointer", types(reflect.TypeFor[acSEHolder](), reflect.TypeFor[acSEOwner]()), []value{
			{&acSEHolder{V: map[string]acSEItem{"a": {Y: map[string]*acSEOwner{"b": {M: map[string]acSEItem{"c": {}}, S: acSEItems{{}}}}}}},
				`{"v":{"a":{"p":{"X":0},"y":{"b":{"m":{"c":{"p":{"X":0},"y":null}},"s":"s"}}}}}`},
			{&acSEOwner{M: map[string]acSEItem{"c": {}}, S: acSEItems{{}}}, `{"m":{"c":{"p":{"X":0},"y":null}},"s":"s"}`},
		}},
		{"named slice, element through a pointer", types(reflect.TypeFor[acSIHolder](), reflect.TypeFor[acSIOwner]()), []value{
			{&acSIHolder{V: map[string]*acSIItem{"a": {Y: map[string]acSIOwner{"b": {M: map[string]*acSIItem{"c": {}}, S: acSIItems{{}}}}}}},
				`{"v":{"a":{"p":"p","y":{"b":{"m":{"c":{"p":"p","y":null}},"s":[{"p":"p","y":null}]}}}}}`},
			{&acSIOwner{M: map[string]*acSIItem{"c": {}}, S: acSIItems{{}}}, `{"m":{"c":{"p":"p","y":null}},"s":"s"}`},
		}},
		{"template value beside map values and a root", types(reflect.TypeFor[acTMHold](), reflect.TypeFor[acTA]()), []value{
			{&acTMHold{M: map[string]*acTA{"k": &ta}, Arm: acTMArm{V: acTB{A: ta}}},
				`{"m":{"k":{"p":"p","m":{"k":{"a":{"p":{"X":0},"m":null}}}}},"arm":{"v":{"a":{"p":{"X":0},"m":{"k":{"a":{"p":{"X":0},"m":null}}}}}}}`},
			{&ta, `{"p":"p","m":{"k":{"a":{"p":{"X":0},"m":null}}}}`},
		}},
		{"template value beside map values and a field", types(reflect.TypeFor[acTMField]()), []value{
			{&acTMField{M: map[string]*acTA{"k": &ta}, Arm: acTArmB{V: acTB{A: ta}}, F: ta},
				`{"m":{"k":{"p":"p","m":{"k":{"a":{"p":{"X":0},"m":null}}}}},"arm":{"v":{"a":{"p":{"X":0},"m":{"k":{"a":{"p":{"X":0},"m":null}}}}}},"f":{"p":"p","m":{"k":{"a":{"p":{"X":0},"m":null}}}}}`},
		}},
		{"template value holding itself beside map values", types(reflect.TypeFor[acGBoth]()), []value{
			{&acGBoth{
				U: map[string]acGU{"u": {N: map[string]*acGM{"n": {C: acHNS{1}, X: 1, Kids: map[string]*acGM{"k": {}}}}, M: map[string]acGU{"m": {}}}},
				A: acGArm{V: acGM{C: acHNS{1}, X: &acGM{}}},
			}, `{"u":{"u":{"p":{"X":0},"n":{"n":{"c":"h","x":1,"kids":{"k":{"c":"h","x":null,"kids":null}}}},"m":{"m":{"p":{"X":0},"n":null,"m":null}}}},` +
				`"a":{"v":{"c":[1],"x":{"c":"h","x":null,"kids":null},"kids":null}}}`},
		}},
		{"tag in a template value of its own type", types(reflect.TypeFor[acNNHold]()), []value{
			{&acNNHold{M: map[string]acNN{"a": {C: acHNS{1}}}, Arm: acNNArm{V: acNNT{C: acHNS{1}}}}, `{"m":{"a":{"c":[1]}},"arm":{"v":{"c":[1]}}}`},
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := r.ReflectComponents(c.roots, nil)
			if err != nil {
				t.Fatal(err)
			}
			rev, err := r.ReflectComponents(reversed(c.roots), nil)
			if err != nil {
				t.Fatal(err)
			}
			if a, b := marshal(out), marshal(rev); a != b {
				t.Errorf("reversed roots:\n got  %s\n want %s", b, a)
			}
			for _, v := range c.values {
				wire := marshal(v.v)
				if wire != v.wire {
					t.Errorf("%T wire:\n got  %s\n want %s", v.v, wire, v.wire)
				}
				sch, err := componentsValidator(out, reflect.TypeOf(v.v).Elem())
				if err != nil {
					t.Fatal(err)
				}
				doc, err := oracle.UnmarshalJSON(strings.NewReader(wire))
				if err != nil {
					t.Fatal(err)
				}
				if err := sch.Validate(doc); err != nil {
					t.Errorf("%s: %v", wire, err)
				}
			}
		})
	}
}

// acEP writes no text and has no pointer-receiver write method, so the
// acE types write one form wherever they are.
type acEP struct{ X int }

type (
	acEA struct {
		P acEP            `json:"p"`
		M map[string]acEB `json:"m"`
	}
	acEB struct {
		A acEA `json:"a"`
	}
	acEX struct {
		P acEP `json:"p"`
		X any  `json:"x"`
	}
	acES struct {
		P acEP    `json:"p"`
		K acESArm `json:"k"`
	}
	acEArmA struct {
		V any `json:"v"`
	}
	acEArmB struct {
		V any `json:"v"`
	}
	acEArmX struct {
		V any `json:"v"`
	}
	acESArm struct {
		V any `json:"v"`
	}
	// acEMapHold is acTHold's shape, acEXHold holds a template value that
	// holds its type again, and acES's inline arm holds acES inside its own
	// definition.
	acEMapHold struct {
		A acEA    `json:"a"`
		K acEArmB `json:"k"`
		G acEArmA `json:"g"`
	}
	acEXHold struct {
		A acEX    `json:"a"`
		G acEArmX `json:"g"`
	}
)

func (acEArmA) JSONSchemaOneOf() []any { return []any{acTTpl{V: acEA{M: map[string]acEB{"k": {}}}}} }
func (acEArmB) JSONSchemaOneOf() []any { return []any{acTTpl{V: acEB{}}} }
func (acEArmX) JSONSchemaOneOf() []any { return []any{acTTpl{V: acEX{X: acEX{}}}} }
func (acESArm) InlineJSONSchema()      {}
func (acESArm) JSONSchemaOneOf() []any {
	return []any{struct {
		V any `json:"v"`
	}{V: acES{}}}
}

// acHX, acHW and acHVC write p as text only through a pointer; their
// templates hold them again the way the held-form error's fix names.
type (
	acHX struct {
		P acTP `json:"p"`
		X any  `json:"x"`
	}
	acHW struct {
		P acTP `json:"p"`
		Y any  `json:"y"`
	}
	acHWB struct {
		A acHW `json:"a"`
	}
	acHVC struct {
		P acTP `json:"p"`
		Y any  `json:"y"`
	}
	acHVD struct {
		C acHVC `json:"c"`
	}
	acHS struct {
		P acTP    `json:"p"`
		K acHSArm `json:"k"`
	}
	acHXArm struct {
		V any `json:"v"`
	}
	acHWArm struct {
		V any `json:"v"`
	}
	acHXVArm struct {
		V any `json:"v"`
	}
	acHVArm struct {
		V any `json:"v"`
	}
	acHSArm struct {
		V any `json:"v"`
	}
	// The field holders make each component the addressable form; the
	// template-only holders make it the form of the template value.
	acHXHold struct {
		A acHX    `json:"a"`
		G acHXArm `json:"g"`
	}
	acHWHold struct {
		A acHW    `json:"a"`
		G acHWArm `json:"g"`
	}
	acHXVHold struct {
		G acHXVArm `json:"g"`
	}
	acHVHold struct {
		G acHVArm `json:"g"`
	}
)

func (acHXArm) JSONSchemaOneOf() []any  { return []any{acTTpl{V: acHX{X: &acHX{}}}} }
func (acHWArm) JSONSchemaOneOf() []any  { return []any{acTTpl{V: acHW{Y: &acHWB{}}}} }
func (acHXVArm) JSONSchemaOneOf() []any { return []any{acTTpl{V: acHX{X: acHX{}}}} }
func (acHVArm) JSONSchemaOneOf() []any  { return []any{acTTpl{V: acHVC{Y: acHVD{}}}} }
func (acHSArm) InlineJSONSchema()       {}
func (acHSArm) JSONSchemaOneOf() []any {
	return []any{struct {
		V any `json:"v"`
	}{V: &acHS{}}}
}

type (
	// acTTplOnly holds acTA and acTB only in templates, so both components
	// are the forms a template value writes.
	acTTplOnly struct {
		K acTArmB `json:"k"`
		G acTArmA `json:"g"`
	}
	// acR2A's template holds acR2A again at x through a pointer, as the
	// held-form error's fix names, beside map values of acR2B; acR3A
	// declares the map before x.
	acR2A struct {
		P acTP             `json:"p"`
		X any              `json:"x"`
		M map[string]acR2B `json:"m"`
	}
	acR2B struct {
		A acR2A `json:"a"`
	}
	acR2ArmA struct {
		V any `json:"v"`
	}
	acR2ArmB struct {
		V any `json:"v"`
	}
	acR2Hold struct {
		A acR2A    `json:"a"`
		K acR2ArmB `json:"k"`
		G acR2ArmA `json:"g"`
	}
	acR3A struct {
		P acTP             `json:"p"`
		M map[string]acR3B `json:"m"`
		X any              `json:"x"`
	}
	acR3B struct {
		A acR3A `json:"a"`
	}
	acR3ArmA struct {
		V any `json:"v"`
	}
	acR3ArmB struct {
		V any `json:"v"`
	}
	acR3Hold struct {
		A acR3A    `json:"a"`
		K acR3ArmB `json:"k"`
		G acR3ArmA `json:"g"`
	}
)

func (acR2ArmA) JSONSchemaOneOf() []any { return []any{acTTpl{V: acR2A{X: &acR2A{}}}} }
func (acR2ArmB) JSONSchemaOneOf() []any { return []any{acTTpl{V: acR2B{}}} }
func (acR3ArmA) JSONSchemaOneOf() []any { return []any{acTTpl{V: acR3A{X: &acR3A{}}}} }
func (acR3ArmB) JSONSchemaOneOf() []any { return []any{acTTpl{V: acR3B{}}} }

// TestTemplateValueOneFormWire pins, for each route that refuses a type held
// again in another form inside its own template value, shapes where the
// type's forms differ but the reference on that route stands for the form
// written there, so the route must give a document the wire validates
// against: the map-value route (a map value inside the template), the value
// route (a value an interface holds) and the definition route (an inline
// arm's template inside the type's definition). The value and definition
// rows are the fixes the held-form error names. Shapes whose type writes one
// form everywhere give a document too. Every template value is validated as
// it sits at its arm in a sample of its root.
func TestTemplateValueOneFormWire(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(64 << 20))
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[acTP](): true}}
	full := acTA{M: map[string]acTB{"k": {}}}
	// splice is root's sample with the value at key replaced by tpl, both as
	// json.Marshal writes them.
	splice := func(root any, key string, tpl any) (string, string) {
		t.Helper()
		b, err := json.Marshal(root)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(b, &fields); err != nil {
			t.Fatal(err)
		}
		v, err := json.Marshal(tpl)
		if err != nil {
			t.Fatal(err)
		}
		fields[key] = v
		doc, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		return string(v), string(doc)
	}
	for _, c := range []struct {
		name string
		root any
		key  string
		tpl  any
		wire string
	}{
		{"one form everywhere: map value of another type", &acEMapHold{A: acEA{M: map[string]acEB{"k": {}}}}, "g", acEArmA{}.JSONSchemaOneOf()[0],
			`{"v":{"p":{"X":0},"m":{"k":{"a":{"p":{"X":0},"m":null}}}}}`},
		{"one form everywhere: map value of another type, its template", &acEMapHold{}, "k", acEArmB{}.JSONSchemaOneOf()[0], `{"v":{"a":{"p":{"X":0},"m":null}}}`},
		{"one form everywhere: by value in an interface", &acEXHold{}, "g", acEArmX{}.JSONSchemaOneOf()[0], `{"v":{"p":{"X":0},"x":{"p":{"X":0},"x":null}}}`},
		{"one form everywhere: inside its own definition", &acES{}, "k", acESArm{}.JSONSchemaOneOf()[0], `{"v":{"p":{"X":0},"k":{"v":null}}}`},
		{"map-value route: reference to the map value's component", &acTHold{A: full}, "g", acTTpl{V: full},
			`{"v":{"p":{"X":0},"m":{"k":{"a":{"p":{"X":0},"m":null}}}}}`},
		{"map-value route: components of the template forms", &acTTplOnly{}, "g", acTTpl{V: full},
			`{"v":{"p":{"X":0},"m":{"k":{"a":{"p":{"X":0},"m":null}}}}}`},
		{"map-value route: components of the template forms, the other template", &acTTplOnly{}, "k", acTTpl{V: acTB{A: full}},
			`{"v":{"a":{"p":{"X":0},"m":{"k":{"a":{"p":{"X":0},"m":null}}}}}}`},
		{"value route: through a pointer", &acHXHold{}, "g", acHXArm{}.JSONSchemaOneOf()[0], `{"v":{"p":{"X":0},"x":{"p":"p","x":null}}}`},
		{"value route: its holder through a pointer", &acHWHold{}, "g", acHWArm{}.JSONSchemaOneOf()[0], `{"v":{"p":{"X":0},"y":{"a":{"p":"p","y":null}}}}`},
		{"value route: by value", &acHXVHold{}, "g", acHXVArm{}.JSONSchemaOneOf()[0], `{"v":{"p":{"X":0},"x":{"p":{"X":0},"x":null}}}`},
		{"value route: its holder by value", &acHVHold{}, "g", acHVArm{}.JSONSchemaOneOf()[0], `{"v":{"p":{"X":0},"y":{"c":{"p":{"X":0},"y":null}}}}`},
		{"value route: through a pointer beside map values, x first", &acR2Hold{}, "g", acR2ArmA{}.JSONSchemaOneOf()[0],
			`{"v":{"p":{"X":0},"x":{"p":"p","x":null,"m":null},"m":null}}`},
		{"value route: through a pointer beside map values, map first", &acR3Hold{}, "g", acR3ArmA{}.JSONSchemaOneOf()[0],
			`{"v":{"p":{"X":0},"m":null,"x":{"p":"p","m":null,"x":null}}}`},
		{"definition route: through a pointer", &acHS{}, "k", acHSArm{}.JSONSchemaOneOf()[0], `{"v":{"p":"p","k":{"v":null}}}`},
	} {
		root := reflect.TypeOf(c.root).Elem()
		got, doc := splice(c.root, c.key, c.tpl)
		if got != c.wire {
			t.Errorf("%s wire:\n got  %s\n want %s", c.name, got, c.wire)
		}
		if err := validateDoc(r, root, []byte(doc)); err != nil {
			t.Errorf("%s %s: %v", c.name, doc, err)
		}
	}
}
