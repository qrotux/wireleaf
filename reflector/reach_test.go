package reflector_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/qrotux/wireleaf/internal/corpus"
	"github.com/swaggest/jsonschema-go"
)

type rcInner struct{ X string }

type (
	// rcDep declares a format read through P, so a zero receiver panics.
	rcDep struct{ P *rcInner }
	// rcDepP is rcDep with a pointer receiver.
	rcDepP struct{ P *rcInner }
	// rcVal declares a format from F, which a zero receiver reads as "".
	rcVal struct{ F string }
	// rcOK declares a constant schema.
	rcOK struct{ A int }
	// rcNull declares null beside string, through P.
	rcNull struct{ P *rcInner }
	// rcLevel's Enum reads its first byte, so a zero receiver panics.
	rcLevel string
)

func (d rcDep) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"string","format":"` + d.P.X + `"}`), nil
}

func (d *rcDepP) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"string","format":"` + d.P.X + `"}`), nil
}

func (v rcVal) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"string","format":"v-` + v.F + `"}`), nil
}

func (rcOK) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"string","format":"ok"}`), nil }

func (d rcNull) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["string","null"],"format":"` + d.P.X + `"}`), nil
}

func (l rcLevel) Enum() []any { return []any{string(l[:1]), "z"} }

type (
	rcDepArm    struct{}
	rcDepPArm   struct{}
	rcTwoArm    struct{}
	rcValArm    struct{}
	rcOKArm     struct{}
	rcNilArm    struct{}
	rcNullArm   struct{}
	rcLevelArm  struct{}
	rcInTplArm  struct{}
	rcRecArm    struct{}
	rcDepHolder struct {
		A rcDepArm `json:"a"`
	}
	rcDepPHolder struct {
		A rcDepPArm `json:"a"`
	}
	rcDepField struct {
		D rcDep `json:"d"`
	}
	rcDepPField struct {
		D rcDepP `json:"d"`
	}
	rcTwoHolder struct {
		A rcTwoArm `json:"a"`
	}
	rcValHolder struct {
		A rcValArm `json:"a"`
		V rcVal    `json:"v"`
	}
	rcOKHolder struct {
		A rcOKArm `json:"a"`
		V rcOK    `json:"v"`
	}
	rcNilHolder struct {
		A rcNilArm `json:"a"`
	}
	rcNullHolder struct {
		A rcNullArm `json:"a"`
	}
	rcDeep struct {
		V **rcDep   `json:"v"`
		L **rcLevel `json:"l"`
	}
	rcLevelHolder struct {
		A rcLevelArm `json:"a"`
	}
	rcLevelField struct {
		L rcLevel `json:"l"`
	}
	// rcInTpl holds a Dep field that the template populates.
	rcInTpl struct {
		D rcDep `json:"d"`
	}
	rcInTplHolder struct {
		A rcInTplArm `json:"a"`
	}
	// rcRec is a recursive template type whose nested element's method
	// panics on its live value.
	rcRec struct {
		P    *rcInner `json:"-"`
		Kids []rcRec  `json:"kids"`
	}
	rcRecHolder struct {
		A rcRecArm `json:"a"`
	}
)

func (r rcRec) Description() string { return r.P.X }

func (rcDepArm) JSONSchemaOneOf() []any  { return []any{rcDep{P: &rcInner{X: "a"}}, 1} }
func (rcDepPArm) JSONSchemaOneOf() []any { return []any{&rcDepP{P: &rcInner{X: "a"}}, 1} }
func (rcTwoArm) JSONSchemaOneOf() []any {
	return []any{rcDep{P: &rcInner{X: "a"}}, rcDep{P: &rcInner{X: "b"}}}
}
func (rcValArm) JSONSchemaOneOf() []any  { return []any{rcVal{F: "x"}, rcVal{}} }
func (rcOKArm) JSONSchemaOneOf() []any   { return []any{rcOK{A: 1}, 1} }
func (rcNilArm) JSONSchemaOneOf() []any  { return []any{(*rcVal)(nil), 1} }
func (rcNullArm) JSONSchemaOneOf() []any { return []any{rcNull{P: &rcInner{X: "n"}}, 1} }
func (rcLevelArm) JSONSchemaOneOf() []any {
	return []any{rcLevel("a"), 1}
}
func (rcInTplArm) JSONSchemaOneOf() []any {
	return []any{rcInTpl{D: rcDep{P: &rcInner{X: "t"}}}, 1}
}
func (rcRecArm) JSONSchemaOneOf() []any {
	return []any{rcRec{P: &rcInner{X: "r"}, Kids: []rcRec{{}}}, 1}
}

type (
	rcValArmHolder struct {
		A rcValArm `json:"a"`
	}
	rcValField struct {
		V rcVal `json:"v"`
	}
	rcOKArmHolder struct {
		A rcOKArm `json:"a"`
	}
	rcOKField struct {
		V rcOK `json:"v"`
	}
	rcDepBArm    struct{}
	rcDepBHolder struct {
		A rcDepBArm `json:"a"`
	}
	// rcTg's tagged unexported embed holds a field whose method panics on a
	// zero receiver; the engine never walks it.
	rcTgInner struct {
		D rcDep `json:"d"`
	}
	rcTg struct {
		A         int `json:"a"`
		rcTgInner `json:"in"`
	}
	// rcIfaceTpl's template holds a struct in one interface field and
	// nothing in another.
	rcIfaceTpl struct {
		V any          `json:"v"`
		N fmt.Stringer `json:"n"`
	}
	rcIfaceArm    struct{}
	rcIfaceHolder struct {
		A rcIfaceArm `json:"a"`
	}
)

func (rcDepBArm) JSONSchemaOneOf() []any  { return []any{rcDep{P: &rcInner{X: "b"}}, 1} }
func (rcIfaceArm) JSONSchemaOneOf() []any { return []any{rcIfaceTpl{V: rcInner{X: "q"}}} }

type (
	// rcMapTpl's template holds a map whose values have different types.
	rcMapTpl struct {
		M map[string]any `json:"m"`
	}
	rcMapArm    struct{}
	rcMapHolder struct {
		A rcMapArm `json:"a"`
	}
)

func (rcMapArm) JSONSchemaOneOf() []any {
	return []any{rcMapTpl{M: map[string]any{"b": "x", "a": 1, "c": true}}, 1}
}

type (
	// rcIfDecl declares if and then, which the IR does not model.
	rcIfDecl struct{ A int }
	// rcEArr's Enum lists strings on an array type.
	rcEArr   []string
	rcIfDeep struct {
		V **rcIfDecl `json:"v"`
	}
	rcIfField struct {
		V rcIfDecl `json:"v"`
	}
	rcEArrDeep struct {
		V **rcEArr `json:"v"`
	}
	rcEArrField struct {
		V rcEArr `json:"v"`
	}
)

func (rcIfDecl) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"object","if":{"type":"object"},"then":{"type":"object"}}`), nil
}

func (rcEArr) Enum() []any { return []any{"a"} }

type (
	// rcNL declares a non-empty string array; rcNilEmbed promotes its method
	// through a nil pointer.
	rcNL       []string
	rcNilEmbed struct {
		*rcNL
		A int `json:"a"`
	}
	rcValEmbed struct {
		rcNL
		A int `json:"a"`
	}
)

func (rcNL) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"array","items":{"type":"string"},"minItems":1}`), nil
}

type (
	// icNode writes text through a pointer only, so as a map value it is
	// written as its fields, which lead back to the same map value.
	icNode struct {
		M map[string]icNode `json:"m"`
	}
	icHolder struct {
		M map[string]icNode `json:"m"`
	}
	// icText writes text through a value, so a map value is the string.
	icText struct {
		M map[string]icText `json:"m"`
	}
	icTextHolder struct {
		M map[string]icText `json:"m"`
	}
	// icFmt is icNode whose Preparer adds a format to its string form, so
	// as a field it is a definition of another form than its map value.
	icFmt struct {
		Kids map[string]icFmt `json:"kids"`
	}
	icFmtHolder struct {
		F icFmt            `json:"f"`
		M map[string]icFmt `json:"m"`
	}
)

func (*icNode) MarshalText() ([]byte, error) { return []byte("n"), nil }
func (icText) MarshalText() ([]byte, error)  { return []byte("t"), nil }
func (*icFmt) MarshalText() ([]byte, error)  { return []byte("f"), nil }

func (icFmt) PrepareJSONSchema(s *jsonschema.Schema) error {
	if s.Type != nil && s.Type.SimpleTypes != nil && *s.Type.SimpleTypes == jsonschema.String {
		s.WithFormat("fmt")
	}
	return nil
}

type (
	// rpTitled titles itself with the type its Preparer is handed.
	rpTitled struct {
		A int `json:"a"`
	}
	rpTitledHolder struct {
		V rpTitled   `json:"v"`
		P *rpTitled  `json:"p"`
		S []rpTitled `json:"s"`
	}
	rpTitledPtr struct {
		P *rpTitled `json:"p"`
	}
	rpTitledVal struct {
		V rpTitled `json:"v"`
	}
	// rpParent describes itself with the parent its Preparer is handed and
	// reaches itself, so every reach's form is built once.
	rpParent struct {
		Kids []rpParent `json:"kids"`
		Next *rpParent  `json:"next"`
	}
	rpParentHolder struct {
		P rpParent `json:"p"`
	}
	// rpSeen and rpArmed describe themselves with the schema their Preparer
	// is handed.
	rpSeen struct {
		A int     `json:"a"`
		B *string `json:"b,omitempty"`
		R int     `json:"r" required:"true"`
		N struct {
			X int `json:"x" required:"true"`
			Y int `json:"y"`
		} `json:"n"`
	}
	rpArmed struct {
		A int `json:"a"`
	}
	rpSeenHolder struct {
		S rpSeen  `json:"s"`
		A rpArmed `json:"a"`
	}
)

func (rpTitled) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithTitle(fmt.Sprint(s.ReflectType))
	return nil
}

func (rpParent) PrepareJSONSchema(s *jsonschema.Schema) error {
	if s.Parent != nil {
		b, err := json.Marshal(s.Parent)
		if err != nil {
			return err
		}
		s.WithDescription(string(b))
	}
	return nil
}

func describeSeen(s *jsonschema.Schema) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	s.WithDescription(string(b))
	return nil
}

func (rpSeen) PrepareJSONSchema(s *jsonschema.Schema) error  { return describeSeen(s) }
func (rpArmed) PrepareJSONSchema(s *jsonschema.Schema) error { return describeSeen(s) }
func (rpArmed) JSONSchemaOneOf() []any                       { return []any{"", 0} }

type (
	// rsReq declares a required list that is not all strings.
	rsReq       map[string]int
	rsReqHolder struct {
		V rsReq `json:"v"`
	}
)

func (rsReq) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"object","required":[5]}`), nil
}

type (
	// chL to ch6 nest plain structs inside a template, one level each.
	chL struct {
		A int `json:"a"`
	}
	ch1 struct {
		L chL `json:"l"`
	}
	ch2 struct {
		T ch1 `json:"t"`
	}
	ch3 struct {
		T ch2 `json:"t"`
	}
	ch4 struct {
		T ch3 `json:"t"`
	}
	ch5 struct {
		T ch4 `json:"t"`
	}
	ch6 struct {
		T ch5 `json:"t"`
	}
	ch4Arm    struct{}
	ch6Arm    struct{}
	ch4Holder struct {
		A ch4Arm `json:"a"`
	}
	ch6Holder struct {
		A ch6Arm `json:"a"`
	}
)

func (ch4Arm) JSONSchemaOneOf() []any { return []any{ch4{}, 1} }
func (ch6Arm) JSONSchemaOneOf() []any { return []any{ch6{}, 1} }

type (
	// exExpr's arguments are templates of exExpr itself or a literal, so
	// exExpr is a template value inside its own definition.
	exExpr struct {
		Op   string  `json:"op"`
		Args []exArg `json:"args"`
	}
	exLit struct {
		V int `json:"v"`
	}
	exArg    struct{}
	exHolder struct {
		E exExpr `json:"e"`
	}
	// selfArm's template is itself.
	selfArm struct {
		X int `json:"x"`
	}
	selfHolder struct {
		S selfArm `json:"s"`
	}
)

func (exArg) JSONSchemaOneOf() []any   { return []any{exExpr{}, exLit{}} }
func (selfArm) JSONSchemaOneOf() []any { return []any{selfArm{X: 1}, 1} }

// reachCase is a root set and the walker's expected result: the marshalled
// components, or with err set the error's text.
type reachCase struct {
	name  string
	roots []reflect.Type
	want  string
	err   bool
}

// checkReaches reflects every case's roots in the given order and in
// reverse, which must not change the result.
func checkReaches(t *testing.T, cases []reachCase) {
	t.Helper()
	for _, c := range cases {
		for _, roots := range [][]reflect.Type{c.roots, reversed(c.roots)} {
			out, err := reflectWith(t, nil, roots...)
			got := ""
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

func reversed(ts []reflect.Type) []reflect.Type {
	out := make([]reflect.Type, len(ts))
	for i, t := range ts {
		out[len(ts)-1-i] = t
	}
	return out
}

func roots(ts ...reflect.Type) []reflect.Type { return ts }

// TestSchemaMethodReceivers pins the receiver each reach calls a declared
// schema or an Enum on, and which reach defines the component. Literals
// marked as the engine's are its bytes on these inputs.
func TestSchemaMethodReceivers(t *testing.T) {
	const nilDeref = "runtime error: invalid memory address or nil pointer dereference"
	checkReaches(t, []reachCase{
		// The engine's: a populated template defines the type, value and
		// pointer receivers alike.
		{"template", roots(reflect.TypeFor[rcDepHolder]()),
			`{"rcDep":{"type":"string","format":"a"},"rcDepArm":{"oneOf":[{"$ref":"#/components/schemas/rcDep"},{"type":"integer"}]},` +
				`"rcDepHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcDepArm"}},"required":["a"]}}`, false},
		{"pointer template", roots(reflect.TypeFor[rcDepPHolder]()),
			`{"rcDepP":{"type":"string","format":"a"},"rcDepPArm":{"oneOf":[{"$ref":"#/components/schemas/rcDepP"},{"type":"integer"}]},` +
				`"rcDepPHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcDepPArm"}},"required":["a"]}}`, false},
		// The engine crashes on both.
		{"field", roots(reflect.TypeFor[rcDepField]()),
			"reflector: rcDepField.d: reflector_test.rcDep.JSONSchemaBytes panicked on a zero receiver: " + nilDeref +
				"; a schema method must not depend on field values", true},
		{"pointer field", roots(reflect.TypeFor[rcDepPField]()),
			"reflector: rcDepPField.d: reflector_test.rcDepP.JSONSchemaBytes panicked on a zero receiver: " + nilDeref +
				"; a schema method must not depend on field values", true},
		// The engine's: a field inside a populated template holds a live value.
		{"field in template", roots(reflect.TypeFor[rcInTplHolder]()),
			`{"rcDep":{"type":"string","format":"t"},"rcInTpl":{"type":"object","properties":{"d":{"$ref":"#/components/schemas/rcDep"}},"required":["d"]},` +
				`"rcInTplArm":{"oneOf":[{"$ref":"#/components/schemas/rcInTpl"},{"type":"integer"}]},` +
				`"rcInTplHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcInTplArm"}},"required":["a"]}}`, false},
		// The engine's: a nil pointer template is a fresh zero value.
		{"nil template", roots(reflect.TypeFor[rcNilHolder]()),
			`{"rcNilArm":{"oneOf":[{"$ref":"#/components/schemas/rcVal"},{"type":"integer"}]},` +
				`"rcNilHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcNilArm"}},"required":["a"]},"rcVal":{"type":"string","format":"v-"}}`, false},
		// The engine's: one definition for a field and an arm.
		{"working zero receiver", roots(reflect.TypeFor[rcOKHolder]()),
			`{"rcOK":{"type":"string","format":"ok"},"rcOKArm":{"oneOf":[{"$ref":"#/components/schemas/rcOK"},{"type":"integer"}]},` +
				`"rcOKHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcOKArm"},"v":{"$ref":"#/components/schemas/rcOK"}},"required":["a","v"]}}`, false},
		{"working zero receiver, split", roots(reflect.TypeFor[rcOKArmHolder](), reflect.TypeFor[rcOKField]()),
			`{"rcOK":{"type":"string","format":"ok"},"rcOKArm":{"oneOf":[{"$ref":"#/components/schemas/rcOK"},{"type":"integer"}]},` +
				`"rcOKArmHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcOKArm"}},"required":["a"]},` +
				`"rcOKField":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rcOK"}},"required":["v"]}}`, false},
		// Differing templates: no component, each arm its own declaration.
		{"templates disagree", roots(reflect.TypeFor[rcTwoHolder]()),
			`{"rcTwoArm":{"oneOf":[{"type":"string","format":"a"},{"type":"string","format":"b"}]},` +
				`"rcTwoHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcTwoArm"}},"required":["a"]}}`, false},
		{"templates disagree, split", roots(reflect.TypeFor[rcDepHolder](), reflect.TypeFor[rcDepBHolder]()),
			`{"rcDepArm":{"oneOf":[{"type":"string","format":"a"},{"type":"integer"}]},"rcDepBArm":{"oneOf":[{"type":"string","format":"b"},{"type":"integer"}]},` +
				`"rcDepBHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcDepBArm"}},"required":["a"]},` +
				`"rcDepHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcDepArm"}},"required":["a"]}}`, false},
		// A template that differs from the zero receiver's definition is
		// inline; one that agrees takes the reference.
		{"value reach differs", roots(reflect.TypeFor[rcValArm](), reflect.TypeFor[rcValHolder]()),
			`{"rcVal":{"type":"string","format":"v-"},"rcValArm":{"oneOf":[{"type":"string","format":"v-x"},{"$ref":"#/components/schemas/rcVal"}]},` +
				`"rcValHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcValArm"},"v":{"$ref":"#/components/schemas/rcVal"}},"required":["a","v"]}}`, false},
		{"value reach differs, split", roots(reflect.TypeFor[rcValArmHolder](), reflect.TypeFor[rcValField]()),
			`{"rcVal":{"type":"string","format":"v-"},"rcValArm":{"oneOf":[{"type":"string","format":"v-x"},{"$ref":"#/components/schemas/rcVal"}]},` +
				`"rcValArmHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcValArm"}},"required":["a"]},` +
				`"rcValField":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rcVal"}},"required":["v"]}}`, false},
		// Inside a tagged unexported embed every reach is new, so the field's
		// panicking method leaves its Go type, with no error.
		{"tagged unexported embed", roots(reflect.TypeFor[rcTg]()),
			`{"rcDep":{"type":"object","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/rcInner"},{"type":"null"}]}},"required":["P"]},` +
				`"rcInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},` +
				`"rcTg":{"type":"object","properties":{"a":{"type":"integer"},"in":{"$ref":"#/components/schemas/rcTgInner"}},"required":["a","in"]},` +
				`"rcTgInner":{"type":"object","properties":{"d":{"$ref":"#/components/schemas/rcDep"}},"required":["d"]}}`, false},
		// The engine's: an interface holding a struct in a template is the
		// struct's reference; one holding nothing is its own type's.
		{"interface in template", roots(reflect.TypeFor[rcIfaceHolder]()),
			`{"Stringer":{},"rcIfaceArm":{"oneOf":[{"$ref":"#/components/schemas/rcIfaceTpl"}]},` +
				`"rcIfaceHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcIfaceArm"}},"required":["a"]},` +
				`"rcIfaceTpl":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rcInner"},"n":{"$ref":"#/components/schemas/Stringer"}},"required":["v","n"]},` +
				`"rcInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]}}`, false},
		// The engine's: behind two pointers neither method runs, so each type
		// is described by its Go type.
		{"behind two pointers", roots(reflect.TypeFor[rcDeep]()),
			`{"rcDeep":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/rcDep"},{"type":"null"}]},"l":{"type":["string","null"]}},"required":["v","l"]},` +
				`"rcDep":{"type":"object","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/rcInner"},{"type":"null"}]}},"required":["P"]},` +
				`"rcInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]}}`, false},
		// The engine's: the nested element of a recursive template is its own
		// reference, so its panicking method never runs.
		{"recursive template", roots(reflect.TypeFor[rcRecHolder]()),
			`{"rcRec":{"type":"object","properties":{"kids":{"type":"array","items":{"$ref":"#/components/schemas/rcRec"}}},"required":["kids"],"description":"r"},` +
				`"rcRecArm":{"oneOf":[{"$ref":"#/components/schemas/rcRec"},{"type":"integer"}]},` +
				`"rcRecHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcRecArm"}},"required":["a"]}}`, false},
		// The engine's: the declared null is read on a zero receiver, where it
		// panics, so the arm's reference is not widened.
		{"declared null", roots(reflect.TypeFor[rcNullHolder]()),
			`{"rcNull":{"type":"string","format":"n"},"rcNullArm":{"oneOf":[{"$ref":"#/components/schemas/rcNull"},{"type":"integer"}]},` +
				`"rcNullHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcNullArm"}},"required":["a"]}}`, false},
		// A template's map is walked through its value under the least key,
		// whatever the map's iteration order.
		{"map template", roots(reflect.TypeFor[rcMapHolder]()),
			`{"rcMapArm":{"oneOf":[{"$ref":"#/components/schemas/rcMapTpl"},{"type":"integer"}]},` +
				`"rcMapHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcMapArm"}},"required":["a"]},` +
				`"rcMapTpl":{"type":"object","properties":{"m":{"type":"object","additionalProperties":{"type":"integer"}}},"required":["m"]}}`, false},
		// The engine's for the template; it crashes on the field.
		{"enum template", roots(reflect.TypeFor[rcLevelHolder]()),
			`{"rcLevel":{"type":"string","enum":["a","z"]},"rcLevelArm":{"oneOf":[{"$ref":"#/components/schemas/rcLevel"},{"type":"integer"}]},` +
				`"rcLevelHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcLevelArm"}},"required":["a"]}}`, false},
		{"enum field", roots(reflect.TypeFor[rcLevelField]()),
			"reflector: rcLevelField.l: reflector_test.rcLevel.Enum panicked on a zero receiver: runtime error: slice bounds out of range [:1] with length 0" +
				"; a schema method must not depend on field values", true},
	})
}

// TestNewReachRejectedResult pins a declaration the IR refuses behind two
// pointers, where the engine never calls the method: the Go type describes
// it. As a field it keeps the engine's error. Every literal is the engine's.
func TestNewReachRejectedResult(t *testing.T) {
	checkReaches(t, []reachCase{
		{"if behind two pointers", roots(reflect.TypeFor[rcIfDeep]()),
			`{"rcIfDecl":{"type":"object","properties":{"A":{"type":"integer"}},"required":["A"]},` +
				`"rcIfDeep":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/rcIfDecl"},{"type":"null"}]}},"required":["v"]}}`, false},
		{"array enum behind two pointers", roots(reflect.TypeFor[rcEArrDeep]()),
			`{"rcEArr":{"type":"array","items":{"type":"string"}},` +
				`"rcEArrDeep":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/rcEArr"},{"type":"null"}]}},"required":["v"]}}`, false},
		{"if field", roots(reflect.TypeFor[rcIfField]()), `reflector: rcIfDecl: keyword "if" is outside the typed IR`, true},
		{"array enum field", roots(reflect.TypeFor[rcEArrField]()),
			"reflector: rcEArr: enum on an array or object lists values of another JSON type; put the enum on its elements with items.enum or additionalProperties.enum", true},
	})
}

// TestPromotedMethodThroughNilEmbed pins a declaration promoted through a nil
// embedded pointer, which panics on the zero receiver and is not retried with
// the embed allocated: the wire is the struct's object, not the declaration.
// Through a value embed it is the engine's bytes.
func TestPromotedMethodThroughNilEmbed(t *testing.T) {
	checkReaches(t, []reachCase{
		{"nil embed", roots(reflect.TypeFor[rcNilEmbed]()),
			"reflector: rcNilEmbed: reflector_test.rcNL.JSONSchemaBytes panicked on a zero receiver: " +
				"runtime error: invalid memory address or nil pointer dereference; a schema method must not depend on field values", true},
		{"value embed", roots(reflect.TypeFor[rcValEmbed]()), `{"rcValEmbed":{"type":"array","minItems":1,"items":{"type":"string"}}}`, false},
	})
}

// TestInlineCycles pins map values written as their fields, for want of a
// write method without a pointer, that contain themselves, and a template's
// own value form, each in both root orders. Literals marked as the engine's
// are its bytes.
func TestInlineCycles(t *testing.T) {
	cycNode := `{"CycNode":{"type":"object","properties":{"Kids":{"type":"object","additionalProperties":{"$ref":"#/components/schemas/CycNode"}}},"required":["Kids"]},` +
		`"InlineCycle":{"type":"object","properties":{"M":{"type":"object","additionalProperties":{"$ref":"#/components/schemas/CycNode"}}},"required":["M"]}}`
	wrap := `{"Wrap":{"type":"object","properties":{"M":{"type":"object","additionalProperties":{"$ref":"#/components/schemas/WrapNode"}}},"required":["M"]},` +
		`"WrapNode":{"type":"object","properties":{"W":{"$ref":"#/components/schemas/Wrap"}},"required":["W"]}}`
	icHolderWant := `{"icHolder":{"type":"object","properties":{"m":{"type":"object","additionalProperties":{"$ref":"#/components/schemas/icNode"}}},"required":["m"]},` +
		`"icNode":{"type":"object","properties":{"m":{"type":"object","additionalProperties":{"$ref":"#/components/schemas/icNode"}}},"required":["m"]}}`
	checkReaches(t, []reachCase{
		// The engine's: the node's only definition is its map-value form.
		{"map value", roots(reflect.TypeFor[corpus.InlineCycle]()), cycNode, false},
		{"map value and root", roots(reflect.TypeFor[corpus.InlineCycle](), reflect.TypeFor[corpus.CycNode]()), cycNode, false},
		// The engine's: the cycle closes through a named definition.
		{"wrap", roots(reflect.TypeFor[corpus.Wrap]()), wrap, false},
		{"wrap and root", roots(reflect.TypeFor[corpus.WrapNode](), reflect.TypeFor[corpus.Wrap]()), wrap, false},
		// The engine's: a struct root kept as an object is its map-value form.
		{"root map value", roots(reflect.TypeFor[icNode](), reflect.TypeFor[icHolder]()), icHolderWant, false},
		{"holder", roots(reflect.TypeFor[icHolder]()), icHolderWant, false},
		// A value-receiver text root is an object; its map values are the
		// string encoding/json writes.
		{"value text root", roots(reflect.TypeFor[icText](), reflect.TypeFor[icTextHolder]()),
			`{"icText":{"type":"object","properties":{"m":{"type":"object","additionalProperties":{"type":"string"}}},"required":["m"]},` +
				`"icTextHolder":{"type":"object","properties":{"m":{"type":"object","additionalProperties":{"type":"string"}}},"required":["m"]}}`, false},
		// The field defines the string form; the holder's map value is the
		// object inline, and the map value inside it the reference.
		{"another form", roots(reflect.TypeFor[icFmtHolder]()),
			`{"icFmt":{"type":"string","format":"fmt"},"icFmtHolder":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/icFmt"},` +
				`"m":{"type":"object","additionalProperties":{"type":"object","properties":{"kids":{"type":"object","additionalProperties":{"$ref":"#/components/schemas/icFmt"}}},"required":["kids"]}}},"required":["f","m"]}}`, false},
		// The template's value form differs from the field's zero receiver:
		// the arm is inline, and its live pointer the zero-receiver reference.
		{"template cycle", roots(reflect.TypeFor[corpus.TemplateCycle]()),
			`{"TCArm":{"oneOf":[{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/TCNode"},{"type":"null"}]},"v":{"type":"integer"}},"required":["next","v"]}]},` +
				`"TCNode":{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/TCNode"},{"type":"null"}]},"v":{}},"required":["next","v"]},` +
				`"TemplateCycle":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/TCArm"},"n":{"$ref":"#/components/schemas/TCNode"}},"required":["a","n"]}}`, false},
	})
}

// TestPreparerReachArguments pins the type and parent each reach hands a
// Preparer: a reach whose result differs from the definition, which the
// Preparer builds for the type itself with no parent, is inline. A Preparer
// type that reaches itself is built once per reach outside its own form.
func TestPreparerReachArguments(t *testing.T) {
	checkReaches(t, []reachCase{
		{"reflect type", roots(reflect.TypeFor[rpTitledHolder]()),
			`{"rpTitled":{"type":"object","properties":{"a":{"type":"integer"}},"required":["a"],"title":"reflector_test.rpTitled"},` +
				`"rpTitledHolder":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rpTitled"},` +
				`"p":{"type":["object","null"],"properties":{"a":{"type":"integer"}},"required":["a"],"title":"*reflector_test.rpTitled"},` +
				`"s":{"type":"array","items":{"$ref":"#/components/schemas/rpTitled"}}},"required":["v","p","s"]}}`, false},
		{"reflect type, split", roots(reflect.TypeFor[rpTitledPtr](), reflect.TypeFor[rpTitledVal]()),
			`{"rpTitled":{"type":"object","properties":{"a":{"type":"integer"}},"required":["a"],"title":"reflector_test.rpTitled"},` +
				`"rpTitledPtr":{"type":"object","properties":{"p":{"type":["object","null"],"properties":{"a":{"type":"integer"}},"required":["a"],"title":"*reflector_test.rpTitled"}},"required":["p"]},` +
				`"rpTitledVal":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rpTitled"}},"required":["v"]}}`, false},
		{"parent", roots(reflect.TypeFor[rpParentHolder]()),
			`{"rpParent":{"type":"object","properties":{"kids":{"type":"array","items":{"$ref":"#/components/schemas/rpParent"}},"next":{"anyOf":[{"$ref":"#/components/schemas/rpParent"},{"type":"null"}]}},"required":["kids","next"]},` +
				`"rpParentHolder":{"type":"object","properties":{"p":{"type":"object","properties":{"kids":{"type":"array","items":{"$ref":"#/components/schemas/rpParent"}},` +
				`"next":{"anyOf":[{"$ref":"#/components/schemas/rpParent"},{"type":"null"}]}},"required":["kids","next"],"description":"{\"type\":\"object\"}"}},"required":["p"]}}`, false},
	})
}

// TestPreparerInputMatchesEngine pins the schema a Preparer is handed with
// the engine's bytes: required only from the required tag, and the walked
// shape beside the arms.
func TestPreparerInputMatchesEngine(t *testing.T) {
	checkReaches(t, []reachCase{
		{"input", roots(reflect.TypeFor[rpSeenHolder]()),
			`{"rpArmed":{"oneOf":[{"type":"string"},{"type":"integer"}],` +
				`"description":"{\"properties\":{\"a\":{\"type\":\"integer\"}},\"type\":\"object\",\"oneOf\":[{\"type\":\"string\"},{\"type\":\"integer\"}]}"},` +
				`"rpSeen":{"type":"object","properties":{"a":{"type":"integer"},"b":{"type":"string"},"r":{"type":"integer"},` +
				`"n":{"type":"object","properties":{"x":{"type":"integer"},"y":{"type":"integer"}},"required":["x","y"]}},"required":["a","r","n"],` +
				`"description":"{\"required\":[\"r\"],\"properties\":{\"a\":{\"type\":\"integer\"},\"b\":{\"type\":\"string\"},` +
				`\"n\":{\"required\":[\"x\"],\"properties\":{\"x\":{\"type\":\"integer\"},\"y\":{\"type\":\"integer\"}},\"type\":\"object\"},` +
				`\"r\":{\"type\":\"integer\"}},\"type\":\"object\"}"},` +
				`"rpSeenHolder":{"type":"object","properties":{"s":{"$ref":"#/components/schemas/rpSeen"},"a":{"$ref":"#/components/schemas/rpArmed"}},"required":["s","a"]}}`, false},
	})
}

// TestMistypedRequiredIsRefused pins a declared required list with a
// non-string element, which the engine's decoder refuses: an error, never a
// dropped keyword.
func TestMistypedRequiredIsRefused(t *testing.T) {
	checkReaches(t, []reachCase{
		{"required", roots(reflect.TypeFor[rsReqHolder]()), `reflector: rsReq: keyword "required" is not an array of strings`, true},
	})
}

// TestTemplateChains pins plain structs nested inside a template, four and
// six deep: each level is its own component, as the engine gives. The census
// records every value reach whatever its depth, so the depth needs no more
// walks. Every literal is the engine's.
func TestTemplateChains(t *testing.T) {
	chain := `"ch1":{"type":"object","properties":{"l":{"$ref":"#/components/schemas/chL"}},"required":["l"]},` +
		`"ch2":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch1"}},"required":["t"]},` +
		`"ch3":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch2"}},"required":["t"]},` +
		`"ch4":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch3"}},"required":["t"]},`
	leaf := `"chL":{"type":"object","properties":{"a":{"type":"integer"}},"required":["a"]}}`
	checkReaches(t, []reachCase{
		{"four deep", roots(reflect.TypeFor[ch4Holder]()),
			`{` + chain + `"ch4Arm":{"oneOf":[{"$ref":"#/components/schemas/ch4"},{"type":"integer"}]},` +
				`"ch4Holder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/ch4Arm"}},"required":["a"]},` + leaf, false},
		{"six deep", roots(reflect.TypeFor[ch6Holder]()),
			`{` + chain + `"ch5":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch4"}},"required":["t"]},` +
				`"ch6":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch5"}},"required":["t"]},` +
				`"ch6Arm":{"oneOf":[{"$ref":"#/components/schemas/ch6"},{"type":"integer"}]},` +
				`"ch6Holder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/ch6Arm"}},"required":["a"]},` + leaf, false},
	})
}

// TestSelfReachedDefinitions pins a type that is a template value inside its
// own definition: the template takes the definition's reference, in both
// root orders. Every literal is the engine's.
func TestSelfReachedDefinitions(t *testing.T) {
	ex := `"exArg":{"oneOf":[{"$ref":"#/components/schemas/exExpr"},{"$ref":"#/components/schemas/exLit"}]},` +
		`"exExpr":{"type":"object","properties":{"op":{"type":"string"},"args":{"type":"array","items":{"$ref":"#/components/schemas/exArg"}}},"required":["op","args"]},`
	lit := `"exLit":{"type":"object","properties":{"v":{"type":"integer"}},"required":["v"]}}`
	checkReaches(t, []reachCase{
		{"root", roots(reflect.TypeFor[exExpr]()), `{` + ex + lit, false},
		{"field", roots(reflect.TypeFor[exHolder]()),
			`{` + ex + `"exHolder":{"type":"object","properties":{"e":{"$ref":"#/components/schemas/exExpr"}},"required":["e"]},` + lit, false},
		{"arm and root", roots(reflect.TypeFor[exArg](), reflect.TypeFor[exExpr]()), `{` + ex + lit, false},
		{"own template", roots(reflect.TypeFor[selfHolder]()),
			`{"selfArm":{"oneOf":[{"$ref":"#/components/schemas/selfArm"},{"type":"integer"}]},` +
				`"selfHolder":{"type":"object","properties":{"s":{"$ref":"#/components/schemas/selfArm"}},"required":["s"]}}`, false},
	})
}
