package compat

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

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
		return `{"anyOf":[{"$ref":"#/components/schemas/` + name + `"},{"type":"null"}]}`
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
	want := `{"HkP1":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/PrepS"},{"type":"null"}]}},"required":["v"]},` +
		`"HkP2":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/PrepS"},{"type":"null"}]}},"required":["v"]},` +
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
		{"preparer template", types(reflect.TypeFor[acPDepHold]()), `{"DepInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},"PDep":{"type":"object","format":"a","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/DepInner"},{"type":"null"}]}},"required":["P"]},"acPDepArm":{"oneOf":[{"$ref":"#/components/schemas/PDep"},{"type":"integer","format":"int64"}]},"acPDepHold":{"type":"object","properties":{"A":{"$ref":"#/components/schemas/acPDepArm"}},"required":["A"]}}`, false},
		{"field", types(reflect.TypeFor[acDepField]()), `reflector: acDepField.d: compat.Dep.JSONSchema panicked on a zero receiver: ` + nilDeref + `; a schema method must not depend on field values`, true},
		{"preparer field", types(reflect.TypeFor[acPDepField]()), `reflector: acPDepField.d: compat.PDep.PrepareJSONSchema panicked on a zero receiver: ` + nilDeref + `; a schema method must not depend on field values`, true},
		{"preparer field and template", types(reflect.TypeFor[acPDepMixed]()), `{"DepInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},"PDep":{"type":"object","format":"a","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/DepInner"},{"type":"null"}]}},"required":["P"]},"acPDepArm":{"oneOf":[{"$ref":"#/components/schemas/PDep"},{"type":"integer","format":"int64"}]},"acPDepMixed":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/acPDepArm"},"f":{"$ref":"#/components/schemas/PDep"}},"required":["a","f"]}}`, false},
		{"behind two pointers", types(reflect.TypeFor[acPDepDeep]()), `{"DepInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},"PDep":{"type":"object","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/DepInner"},{"type":"null"}]}},"required":["P"]},"acPDepDeep":{"type":"object","properties":{"a":{"anyOf":[{"$ref":"#/components/schemas/PDep"},{"type":"null"}]},"b":{"$ref":"#/components/schemas/PDep"}},"required":["a","b"]}}`, false},
		{"behind two pointers, reversed", types(reflect.TypeFor[acPDepDeepRev]()), `{"DepInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},"PDep":{"type":"object","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/DepInner"},{"type":"null"}]}},"required":["P"]},"acPDepDeepRev":{"type":"object","properties":{"b":{"$ref":"#/components/schemas/PDep"},"a":{"anyOf":[{"$ref":"#/components/schemas/PDep"},{"type":"null"}]}},"required":["b","a"]}}`, false},
		{"a populated and a panicking template", types(reflect.TypeFor[acPDepTwoH]()), `{"DepInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},"PDep":{"type":"object","format":"a","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/DepInner"},{"type":"null"}]}},"required":["P"]},"acPDepTwo":{"oneOf":[{"$ref":"#/components/schemas/PDep"},{"$ref":"#/components/schemas/PDep"}]},"acPDepTwoH":{"type":"object","properties":{"A":{"$ref":"#/components/schemas/acPDepTwo"}},"required":["A"]}}`, false},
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

// TestFlipClassTags pins a Preparer on a type whose node flips: one that
// completes and writes the old type's keys is refused where the node flips,
// and kept where it does not; one that fails there follows the fallbacks of
// any failing method.
func TestFlipClassTags(t *testing.T) {
	fmtNode := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[FmtNode](): true}}
	checkAcceptance(t, fmtNode, []acCase{
		{"preparer on a flipped field", types(reflect.TypeFor[PrepFlipHolder]()), `reflector: PrepFlipText: compat.PrepFlipText.PrepareJSONSchema targets an object but the type is written as a string`, true},
		{"preparer root", types(reflect.TypeFor[PrepFlipText]()), `reflector: PrepFlipText: compat.PrepFlipText.PrepareJSONSchema targets an object but the type is written as a string`, true},
		{"string enum", types(reflect.TypeFor[acLvPrepField]()), `{"acLvPrep":{"type":"string","enum":["low","high"]},"acLvPrepField":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/acLvPrep"}},"required":["v"]}}`, false},
		{"failing behind two pointers", types(reflect.TypeFor[acObjPrepDeep]()), `{"acObjPrepDeep":{"type":"object","properties":{"v":{"type":["string","null"]}},"required":["v"]}}`, false},
		{"failing at a root", types(reflect.TypeFor[acObjPrep]()), `reflector: reflecting compat.acObjPrep: not an object`, true},
		{"failing at a field", types(reflect.TypeFor[acObjPrepField]()), `reflector: reflecting compat.acObjPrepField: not an object`, true},
		{"format on a map-value cycle", types(reflect.TypeFor[FmtHolder]()), `{"FmtHolder":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/FmtNode"},"m":{"type":["object","null"],"additionalProperties":{"type":"object","format":"node","properties":{"kids":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/FmtNode"}}},"required":["kids"]}}},"required":["f","m"]},"FmtNode":{"type":"string","format":"node"}}`, false},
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
		{"map-value cycle", types(reflect.TypeFor[FmtHolder]()), `{"FmtHolder":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/FmtNode"},"m":{"type":["object","null"],"additionalProperties":{"type":"object","format":"node","properties":{"kids":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/FmtNode"}}},"required":["kids"]}}},"required":["f","m"]},"FmtNode":{"type":"string","format":"node"}}`, false},
		{"self-referential template", types(reflect.TypeFor[acCycHolder]()), `{"acCyc":{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/acCyc"},{"type":"null"}]},"v":{"type":"integer","format":"int64"}},"required":["next","v"]},"acCycArm":{"oneOf":[{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/acCyc"},{"type":"null"}]},"v":{"type":"integer","format":"int64"}},"required":["next","v"],"title":"live"}]},"acCycHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/acCycArm"},"n":{"$ref":"#/components/schemas/acCyc"}},"required":["a","n"]}}`, false},
		{"self-referential template, same form", types(reflect.TypeFor[acCycEqHolder]()), `{"acCycEq":{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/acCycEq"},{"type":"null"}]},"v":{"type":"integer","format":"int64"}},"required":["next","v"],"title":"cyc"},"acCycEqArm":{"oneOf":[{"$ref":"#/components/schemas/acCycEq"}]},"acCycEqHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/acCycEqArm"},"n":{"$ref":"#/components/schemas/acCycEq"}},"required":["a","n"]}}`, false},
	})
	// FmtNode's pointer-only MarshalText leaves the map value written as its
	// fields, which the marshaler check reports.
	checkAcceptance(t, &reflector.Reflector{}, []acCase{
		{"map-value cycle, unacknowledged", types(reflect.TypeFor[FmtHolder]()), `reflector: unacknowledged marshalers: 1 type(s) are reflected from their Go fields or kind, which may not match the bytes their codec methods write or read; acknowledge each in Reflector.Marshalers and describe the difference with a Set delta, or describe it in Reflector.Substitutes: github.com/qrotux/wireleaf/reflector/compat.FmtNode (pointer-receiver codec: written as its fields when marshalled through a value)`, true},
	})
	t.Run("another form", func(t *testing.T) {
		checkReaches(t, []reachCase{
			// The field defines the string form; the holder's map value is the
			// object inline, and the map value inside it the reference.
			{"another form", roots(reflect.TypeFor[icFmtHolder]()),
				`{"icFmt":{"type":"string","format":"fmt"},"icFmtHolder":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/icFmt"},` +
					`"m":{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"kids":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/icFmt"}}},"required":["kids"]}}},"required":["f","m"]}}`, false},
		}, reflect.TypeFor[icFmt]())
	})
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
		{"preparer on a flipped node", types(reflect.TypeFor[PrepFlipHolder]()), `reflector: PrepFlipText: compat.PrepFlipText.PrepareJSONSchema targets an object but the type is written as a string`, true},
		{"preparer that targets the string", types(reflect.TypeFor[acLvPrepField]()), `{"acLvPrep":{"type":"string","enum":["low","high"]},"acLvPrepField":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/acLvPrep"}},"required":["v"]}}`, false},
	})
}
