package reflector_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/qrotux/wireleaf/internal/corpus"
	"github.com/qrotux/wireleaf/reflector"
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
	// zero receiver; the baseline never walks it.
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

// Hooks whose result disagrees with the field's tags, behind one pointer and
// behind two, where the baseline never calls them.
type (
	rcDescDeep struct {
		V **corpus.DescS `json:"v" doc:"x"`
	}
	rcDescPtr struct {
		V *corpus.DescS `json:"v" doc:"x"`
	}
	rcIEnumDeep struct {
		V **corpus.IEnum `json:"v" doc:"x"`
	}
	rcIEnumPtr struct {
		V *corpus.IEnum `json:"v" doc:"x"`
	}
	rcRefDescDeep struct {
		V **corpus.RefDesc `json:"v" doc:"x"`
	}
	rcRefDescPtr struct {
		V *corpus.RefDesc `json:"v" doc:"x"`
	}
	rcEnumDeep struct {
		V **corpus.EnumS `json:"v" enum:"x,y"`
	}
	rcEnumPtr struct {
		V *corpus.EnumS `json:"v" enum:"x,y"`
	}
	// rcDescEnum's Description is short-circuited and its Enum is not: an
	// enum tag its $ref drops falls back on every method, not the description
	// alone, which would leave the $ref.
	rcDescEnum     string
	rcDescEnumDeep struct {
		V **rcDescEnum `json:"v" enum:"x,y"`
	}
	// rcIntEnum is written as an integer; behind two pointers the retry
	// writes it inline, where a part that is not an integer is the error.
	rcIntEnum     int
	rcIntEnumDeep struct {
		V **rcIntEnum `json:"v" enum:"1,x"`
	}
	// The same retry for an element behind two pointers.
	rcIntEnumItemsDeep struct {
		V []**rcIntEnum `json:"v" items.enum:"1,x"`
	}
	rcIntEnumItemsDeepOK struct {
		V []**rcIntEnum `json:"v" items.enum:"1,2"`
	}
	// Any element tag the inline retry refuses is the error, not only enum.
	rcIntItemsMaxLengthDeep struct {
		V []**rcIntEnum `json:"v" items.maxLength:"3"`
	}
	// The new reach rejects a short-circuited method, which falls back there
	// alone, in either field order.
	rcDescMixed struct {
		A **corpus.DescS `json:"a" doc:"x"`
		B corpus.DescS   `json:"b"`
	}
	rcDescMixedRev struct {
		B corpus.DescS   `json:"b"`
		A **corpus.DescS `json:"a" doc:"x"`
	}
	// An element tag refused for meeting rcDescEnum's $ref falls back on
	// every method behind two pointers, as the field's enum tag does: the
	// short-circuited Description alone would leave the $ref.
	rcDescEnumItemsDeep struct {
		V []**rcDescEnum `json:"v" items.enum:"x,y"`
	}
	rcDescEnumItemsDescDeep struct {
		V []**rcDescEnum `json:"v" items.description:"x"`
	}
	rcDescEnumItemsTitleDeep struct {
		V []**rcDescEnum `json:"v" items.title:"x"`
	}
	rcDescEnumValuesDescDeep struct {
		V map[string]**rcDescEnum `json:"v" additionalProperties.description:"x"`
	}
	rcDescEnumItemsDescPtr struct {
		V []*rcDescEnum `json:"v" items.description:"x"`
	}
	// rcArmsDeep's element tag rejects rcArms's arms behind two pointers,
	// beside a field that takes rcArms's reference after it, in rcArmsDeepRev
	// before it; rcArmsHold reaches rcArms plainly from another root.
	rcArms     int
	rcArmsDeep struct {
		X []**rcArms `json:"a" items.maximum:"5"`
		E rcArms     `json:"e"`
	}
	rcArmsDeepRev struct {
		E rcArms     `json:"e"`
		X []**rcArms `json:"a" items.maximum:"5"`
	}
	rcArmsHold struct {
		E rcArms `json:"e"`
	}
)

func (rcArms) JSONSchemaOneOf() []any { return []any{"", 0} }

func (rcIfDecl) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"object","if":{"type":"object"},"then":{"type":"object"}}`), nil
}

func (rcEArr) Enum() []any { return []any{"a"} }

func (rcDescEnum) Description() string { return "d" }
func (rcDescEnum) Enum() []any         { return []any{"a", "b"} }
func (rcIntEnum) Enum() []any          { return []any{1, 2} }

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
)

func (*icNode) MarshalText() ([]byte, error) { return []byte("n"), nil }
func (icText) MarshalText() ([]byte, error)  { return []byte("t"), nil }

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

type (
	// qNDep's template holds a struct field, which the census writes as a
	// reference, as the zero receiver's form does.
	qNLeaf struct {
		A int `json:"a"`
	}
	qNDep struct {
		L qNLeaf `json:"l"`
	}
	qNArm    struct{}
	qNHolder struct {
		A qNArm `json:"a"`
	}
	qNField struct {
		D qNDep `json:"d"`
	}
	qExArg2    struct{}
	qExHolder2 struct {
		A qExArg2 `json:"a"`
	}
)

func (qNArm) JSONSchemaOneOf() []any   { return []any{qNDep{}, 1} }
func (qExArg2) JSONSchemaOneOf() []any { return []any{exExpr{}, "s"} }

type (
	// qmA and qmB are templates of each other through live pointers.
	qmA struct {
		V any  `json:"v"`
		B *qmB `json:"b"`
	}
	qmB struct {
		V any  `json:"v"`
		A *qmA `json:"a"`
	}
	qmArm    struct{}
	qmHolder struct {
		A qmArm `json:"a"`
	}
	qmField struct {
		A qmA `json:"a"`
	}
)

func (qmArm) JSONSchemaOneOf() []any {
	return []any{
		qmA{V: 1, B: &qmB{V: "s", A: &qmA{V: true}}},
		qmB{V: "s", A: &qmA{V: 1, B: &qmB{V: 2.5}}},
	}
}

type (
	// qY's definition holds a template of qX, which holds qY: whichever is
	// defined first, each is built outside the other's forms.
	qX struct {
		Y qY `json:"y"`
	}
	qY       struct{}
	qXArm    struct{}
	qXHolder struct {
		A qXArm `json:"a"`
	}
	qX2 struct {
		Y *qY2 `json:"y"`
	}
	qY2       struct{}
	qX2Arm    struct{}
	qX2Holder struct {
		A qX2Arm `json:"a"`
	}
	// qX3's two templates disagree.
	qX3 struct {
		Y *qY3 `json:"y"`
		V any  `json:"v"`
	}
	qY3       struct{}
	qX3Arm    struct{}
	qX3Holder struct {
		A qX3Arm `json:"a"`
	}
)

func (qY) JSONSchemaOneOf() []any     { return []any{qX{}, 1} }
func (qXArm) JSONSchemaOneOf() []any  { return []any{qX{}, "s"} }
func (qY2) JSONSchemaOneOf() []any    { return []any{qX2{}, 1} }
func (qX2Arm) JSONSchemaOneOf() []any { return []any{qX2{}, "s"} }
func (qY3) JSONSchemaOneOf() []any    { return []any{qX3{V: 1}, 1} }
func (qX3Arm) JSONSchemaOneOf() []any { return []any{qX3{V: "s"}, true} }

type (
	// qS, qS2, qF and qG title themselves through P, which a zero receiver
	// does not have, and each reaches itself inside its own value form. The
	// working templates of qS, qS2 and qF disagree; qG has one working
	// template and one whose title fails.
	qS struct {
		X    int  `json:"x"`
		Next *qS  `json:"next"`
		P    *int `json:"-"`
	}
	qSArm    struct{}
	qSHolder struct {
		A qSArm `json:"a"`
	}
	qS2 struct {
		X    int   `json:"x"`
		Kids []qS2 `json:"kids"`
		P    *int  `json:"-"`
	}
	qS2Arm    struct{}
	qS2Holder struct {
		A qS2Arm `json:"a"`
	}
	qF struct {
		X    int  `json:"x"`
		Next *qF  `json:"next"`
		P    *int `json:"-"`
	}
	qFArm    struct{}
	qFHolder struct {
		A qFArm `json:"a"`
	}
	qG struct {
		Next *qG  `json:"next"`
		P    *int `json:"-"`
	}
	qGArm    struct{}
	qGHolder struct {
		A qGArm `json:"a"`
	}
)

func (s qS) Title() string  { return fmt.Sprint(*s.P) }
func (s qS2) Title() string { return fmt.Sprint(*s.P) }
func (s qF) Title() string  { return fmt.Sprint(*s.P) }
func (s qG) Title() string  { return fmt.Sprint(*s.P) }

func (qSArm) JSONSchemaOneOf() []any {
	one, two := 1, 2
	return []any{qS{P: &one}, qS{P: &two}}
}

func (qS2Arm) JSONSchemaOneOf() []any {
	one, two := 1, 2
	return []any{qS2{P: &one}, qS2{P: &two}}
}

func (qFArm) JSONSchemaOneOf() []any {
	one, two := 1, 2
	return []any{qF{}, qF{P: &one}, qF{P: &two}}
}

func (qGArm) JSONSchemaOneOf() []any {
	one := 1
	return []any{qG{}, qG{P: &one}}
}

type (
	// qMVWrap's map value is an arms type with its own template.
	qMV struct {
		A int `json:"a"`
	}
	qMVArm  struct{}
	qMVArm2 struct{}
	qMVWrap struct {
		M map[string]qMVArm2 `json:"m"`
	}
	qMVHolder struct {
		A qMVArm `json:"a"`
	}
	// qIfOuter's template holds an arms type in an interface field.
	qIfInner struct {
		B int `json:"b"`
	}
	qIfInnerArm struct{}
	qIfOuter    struct {
		V any `json:"v"`
	}
	qIfArm    struct{}
	qIfHolder struct {
		A qIfArm `json:"a"`
	}
)

func (qMVArm) JSONSchemaOneOf() []any      { return []any{qMVWrap{M: map[string]qMVArm2{"k": {}}}, 1} }
func (qMVArm2) JSONSchemaOneOf() []any     { return []any{qMV{A: 3}, "s"} }
func (qIfInnerArm) JSONSchemaOneOf() []any { return []any{qIfInner{B: 1}, true} }
func (qIfArm) JSONSchemaOneOf() []any      { return []any{qIfOuter{V: qIfInnerArm{}}, 1} }

type (
	// rT's two templates agree, and rT has no zero reach, so it is placed
	// from them; rU, reached through rT's nil pointer, holds one of them.
	rT struct {
		Y *rU `json:"y"`
		V any `json:"v"`
	}
	rU      struct{}
	rArm    struct{}
	rHolder struct {
		A rArm `json:"a"`
	}
	// rT2 is rT with a field reach, so it is placed from its zero receiver.
	rT2 struct {
		Y *rU2 `json:"y"`
		V any  `json:"v"`
	}
	rU2      struct{}
	rArm2    struct{}
	rHolder2 struct {
		A rArm2 `json:"a"`
		F rT2   `json:"f"`
	}
)

func (rU) JSONSchemaOneOf() []any    { return []any{rT{V: 1}, 1} }
func (rArm) JSONSchemaOneOf() []any  { return []any{rT{V: 1}, true} }
func (rU2) JSONSchemaOneOf() []any   { return []any{rT2{}, 1} }
func (rArm2) JSONSchemaOneOf() []any { return []any{rT2{}, true} }

// reachCase is a root set and the walker's expected result: the marshalled
// components, or with err set the error's text.
type reachCase struct {
	name  string
	roots []reflect.Type
	want  string
	err   bool
}

// checkReaches reflects every case's roots in the given order and in
// reverse, which must not change the result, with marshalers acknowledged.
func checkReaches(t *testing.T, cases []reachCase, marshalers ...reflect.Type) {
	t.Helper()
	acks := map[reflect.Type]bool{}
	for _, m := range marshalers {
		acks[m] = true
	}
	for _, c := range cases {
		for _, roots := range [][]reflect.Type{c.roots, reversed(c.roots)} {
			out, err := reflectWith(t, &reflector.Reflector{Marshalers: acks}, roots...)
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
// marked as the baseline's are its bytes on these inputs.
func TestSchemaMethodReceivers(t *testing.T) {
	const nilDeref = "runtime error: invalid memory address or nil pointer dereference"
	checkReaches(t, []reachCase{
		// The baseline's: a populated template defines the type, value and
		// pointer receivers alike.
		{"template", roots(reflect.TypeFor[rcDepHolder]()),
			`{"rcDep":{"type":"string","format":"a"},"rcDepArm":{"oneOf":[{"$ref":"#/components/schemas/rcDep"},{"type":"integer","format":"int64"}]},` +
				`"rcDepHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcDepArm"}},"required":["a"]}}`, false},
		{"pointer template", roots(reflect.TypeFor[rcDepPHolder]()),
			`{"rcDepP":{"type":"string","format":"a"},"rcDepPArm":{"oneOf":[{"$ref":"#/components/schemas/rcDepP"},{"type":"integer","format":"int64"}]},` +
				`"rcDepPHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcDepPArm"}},"required":["a"]}}`, false},
		// The baseline crashes on both.
		{"field", roots(reflect.TypeFor[rcDepField]()),
			"reflector: rcDepField.d: reflector_test.rcDep.JSONSchemaBytes panicked on a zero receiver: " + nilDeref +
				"; a schema method must not depend on field values", true},
		{"pointer field", roots(reflect.TypeFor[rcDepPField]()),
			"reflector: rcDepPField.d: reflector_test.rcDepP.JSONSchemaBytes panicked on a zero receiver: " + nilDeref +
				"; a schema method must not depend on field values", true},
		// The baseline's: a field inside a populated template holds a live value.
		{"field in template", roots(reflect.TypeFor[rcInTplHolder]()),
			`{"rcDep":{"type":"string","format":"t"},"rcInTpl":{"type":"object","properties":{"d":{"$ref":"#/components/schemas/rcDep"}},"required":["d"]},` +
				`"rcInTplArm":{"oneOf":[{"$ref":"#/components/schemas/rcInTpl"},{"type":"integer","format":"int64"}]},` +
				`"rcInTplHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcInTplArm"}},"required":["a"]}}`, false},
		// The baseline's: a nil pointer template is a fresh zero value.
		{"nil template", roots(reflect.TypeFor[rcNilHolder]()),
			`{"rcNilArm":{"oneOf":[{"$ref":"#/components/schemas/rcVal"},{"type":"integer","format":"int64"}]},` +
				`"rcNilHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcNilArm"}},"required":["a"]},"rcVal":{"type":"string","format":"v-"}}`, false},
		// The baseline's: one definition for a field and an arm.
		{"working zero receiver", roots(reflect.TypeFor[rcOKHolder]()),
			`{"rcOK":{"type":"string","format":"ok"},"rcOKArm":{"oneOf":[{"$ref":"#/components/schemas/rcOK"},{"type":"integer","format":"int64"}]},` +
				`"rcOKHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcOKArm"},"v":{"$ref":"#/components/schemas/rcOK"}},"required":["a","v"]}}`, false},
		{"working zero receiver, split", roots(reflect.TypeFor[rcOKArmHolder](), reflect.TypeFor[rcOKField]()),
			`{"rcOK":{"type":"string","format":"ok"},"rcOKArm":{"oneOf":[{"$ref":"#/components/schemas/rcOK"},{"type":"integer","format":"int64"}]},` +
				`"rcOKArmHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcOKArm"}},"required":["a"]},` +
				`"rcOKField":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rcOK"}},"required":["v"]}}`, false},
		// Differing templates: no component, each arm its own declaration.
		{"templates disagree", roots(reflect.TypeFor[rcTwoHolder]()),
			`{"rcTwoArm":{"oneOf":[{"type":"string","format":"a"},{"type":"string","format":"b"}]},` +
				`"rcTwoHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcTwoArm"}},"required":["a"]}}`, false},
		{"templates disagree, split", roots(reflect.TypeFor[rcDepHolder](), reflect.TypeFor[rcDepBHolder]()),
			`{"rcDepArm":{"oneOf":[{"type":"string","format":"a"},{"type":"integer","format":"int64"}]},"rcDepBArm":{"oneOf":[{"type":"string","format":"b"},{"type":"integer","format":"int64"}]},` +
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
			`{"rcDep":{"type":"object","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/rcInner"},{"type":"null","enum":[null]}]}},"required":["P"]},` +
				`"rcInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]},` +
				`"rcTg":{"type":"object","properties":{"a":{"type":"integer","format":"int64"},"in":{"$ref":"#/components/schemas/rcTgInner"}},"required":["a","in"]},` +
				`"rcTgInner":{"type":"object","properties":{"d":{"$ref":"#/components/schemas/rcDep"}},"required":["d"]}}`, false},
		// The baseline's: an interface holding a struct in a template is the
		// struct's reference; one holding nothing is its own type's.
		{"interface in template", roots(reflect.TypeFor[rcIfaceHolder]()),
			`{"Stringer":{},"rcIfaceArm":{"oneOf":[{"$ref":"#/components/schemas/rcIfaceTpl"}]},` +
				`"rcIfaceHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcIfaceArm"}},"required":["a"]},` +
				`"rcIfaceTpl":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/rcInner"},{"type":"null","enum":[null]}]},"n":{"anyOf":[{"$ref":"#/components/schemas/Stringer"},{"type":"null","enum":[null]}]}},"required":["v","n"]},` +
				`"rcInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]}}`, false},
		// The baseline's: behind two pointers neither method runs, so each type
		// is described by its Go type.
		{"behind two pointers", roots(reflect.TypeFor[rcDeep]()),
			`{"rcDeep":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/rcDep"},{"type":"null","enum":[null]}]},"l":{"type":["string","null"]}},"required":["v","l"]},` +
				`"rcDep":{"type":"object","properties":{"P":{"anyOf":[{"$ref":"#/components/schemas/rcInner"},{"type":"null","enum":[null]}]}},"required":["P"]},` +
				`"rcInner":{"type":"object","properties":{"X":{"type":"string"}},"required":["X"]}}`, false},
		// The baseline's: the nested element of a recursive template is its own
		// reference, so its panicking method never runs.
		{"recursive template", roots(reflect.TypeFor[rcRecHolder]()),
			`{"rcRec":{"type":"object","properties":{"kids":{"type":["array","null"],"items":{"$ref":"#/components/schemas/rcRec"}}},"required":["kids"],"description":"r"},` +
				`"rcRecArm":{"oneOf":[{"$ref":"#/components/schemas/rcRec"},{"type":"integer","format":"int64"}]},` +
				`"rcRecHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcRecArm"}},"required":["a"]}}`, false},
		// The declared null is read on the form that owns the name: only the
		// template reaches rcNull, and its declaration lists null, so the arm's
		// reference is widened although the zero receiver panics.
		{"declared null", roots(reflect.TypeFor[rcNullHolder]()),
			`{"rcNull":{"type":"string","format":"n"},"rcNullArm":{"oneOf":[{"anyOf":[{"$ref":"#/components/schemas/rcNull"},{"type":"null","enum":[null]}]},{"type":"integer","format":"int64"}]},` +
				`"rcNullHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcNullArm"}},"required":["a"]}}`, false},
		// A template's map is walked through its value under the least key,
		// whatever the map's iteration order.
		{"map template", roots(reflect.TypeFor[rcMapHolder]()),
			`{"rcMapArm":{"oneOf":[{"$ref":"#/components/schemas/rcMapTpl"},{"type":"integer","format":"int64"}]},` +
				`"rcMapHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcMapArm"}},"required":["a"]},` +
				`"rcMapTpl":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"type":["integer","null"],"format":"int64"}}},"required":["m"]}}`, false},
		// The baseline's for the template; it crashes on the field.
		{"enum template", roots(reflect.TypeFor[rcLevelHolder]()),
			`{"rcLevel":{"type":"string","enum":["a","z"]},"rcLevelArm":{"oneOf":[{"$ref":"#/components/schemas/rcLevel"},{"type":"integer","format":"int64"}]},` +
				`"rcLevelHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rcLevelArm"}},"required":["a"]}}`, false},
		{"enum field", roots(reflect.TypeFor[rcLevelField]()),
			"reflector: rcLevelField.l: reflector_test.rcLevel.Enum panicked on a zero receiver: runtime error: slice bounds out of range [:1] with length 0" +
				"; a schema method must not depend on field values", true},
	})
}

// TestNewReachRejectedResult pins a declaration the IR refuses behind two
// pointers, where the baseline never calls the method: the Go type describes
// it. As a field it keeps the baseline's error. Every literal is the baseline's.
func TestNewReachRejectedResult(t *testing.T) {
	checkReaches(t, []reachCase{
		{"if behind two pointers", roots(reflect.TypeFor[rcIfDeep]()),
			`{"rcIfDecl":{"type":"object","properties":{"A":{"type":"integer","format":"int64"}},"required":["A"]},` +
				`"rcIfDeep":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/rcIfDecl"},{"type":"null","enum":[null]}]}},"required":["v"]}}`, false},
		{"array enum behind two pointers", roots(reflect.TypeFor[rcEArrDeep]()),
			`{"rcEArr":{"type":"array","items":{"type":"string"}},` +
				`"rcEArrDeep":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/rcEArr"},{"type":"null","enum":[null]}]}},"required":["v"]}}`, false},
		{"if field", roots(reflect.TypeFor[rcIfField]()), `reflector: rcIfDecl: keyword "if" is outside the typed IR`, true},
		{"array enum field", roots(reflect.TypeFor[rcEArrField]()),
			"reflector: rcEArr: enum on an array or object lists values of another JSON type; put the enum on its elements with items.enum or additionalProperties.enum", true},
	})
}

// TestNewReachTagConflict pins a hook reached only behind two pointers whose
// result the field's tags reject: the hook falls back there, as the baseline
// never calls it, so the bytes are the baseline's, except that an element
// retried inline keeps its type's enum. Behind one pointer the baseline's
// error or bytes stay. Every other literal is the baseline's.
func TestNewReachTagConflict(t *testing.T) {
	checkReaches(t, []reachCase{
		{"description behind two pointers", roots(reflect.TypeFor[rcDescDeep]()),
			`{"rcDescDeep":{"type":"object","properties":{"v":{"type":["string","null"],"description":"x"}},"required":["v"]}}`, false},
		{"declared description behind two pointers", roots(reflect.TypeFor[rcIEnumDeep]()),
			`{"rcIEnumDeep":{"type":"object","properties":{"v":{"type":["string","null"],"description":"x"}},"required":["v"]}}`, false},
		{"declared reference behind two pointers", roots(reflect.TypeFor[rcRefDescDeep]()),
			`{"RefDesc":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]},` +
				`"rcRefDescDeep":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/RefDesc"},{"type":"null","enum":[null]}],"description":"x"}},"required":["v"]}}`, false},
		{"enum behind two pointers", roots(reflect.TypeFor[rcEnumDeep]()),
			`{"rcEnumDeep":{"type":"object","properties":{"v":{"type":["string","null"],"enum":["x","y",null]}},"required":["v"]}}`, false},
		{"described enum behind two pointers", roots(reflect.TypeFor[rcDescEnumDeep]()),
			`{"rcDescEnumDeep":{"type":"object","properties":{"v":{"type":["string","null"],"enum":["x","y",null]}},"required":["v"]}}`, false},
		{"enum part of another type behind two pointers", roots(reflect.TypeFor[rcIntEnumDeep]()),
			`reflector: rcIntEnumDeep.v: tag enum value "x" is not an integer, the JSON type the field is written as`, true},
		{"items enum part of another type behind two pointers", roots(reflect.TypeFor[rcIntEnumItemsDeep]()),
			`reflector: rcIntEnumItemsDeep.v: tag items.enum value "x" is not an integer, the JSON type the field is written as`, true},
		{"items enum behind two pointers", roots(reflect.TypeFor[rcIntEnumItemsDeepOK]()),
			`{"rcIntEnumItemsDeepOK":{"type":"object","properties":{"v":{"type":["array","null"],"items":{"type":["integer","null"],"enum":[1,2,null],"format":"int64"}}},"required":["v"]}}`, false},
		{"items keyword of another type behind two pointers", roots(reflect.TypeFor[rcIntItemsMaxLengthDeep]()),
			`reflector: rcIntItemsMaxLengthDeep.v: tag items.maxLength does not apply to an integer, the JSON type the field is written as`, true},
		{"description behind a pointer", roots(reflect.TypeFor[rcDescPtr]()),
			`reflector: reflecting reflector_test.rcDescPtr: reflector: v: doc and description tags disagree ("x" vs "described")`, true},
		{"declared description behind a pointer", roots(reflect.TypeFor[rcIEnumPtr]()),
			`reflector: reflecting reflector_test.rcIEnumPtr: reflector: v: doc and description tags disagree ("x" vs "e")`, true},
		{"declared reference behind a pointer", roots(reflect.TypeFor[rcRefDescPtr]()),
			`reflector: reflecting reflector_test.rcRefDescPtr: reflector: v: doc and description tags disagree ("x" vs "d")`, true},
		// The walker's: Description falls back at a alone and b keeps it, in
		// either field order.
		{"short-circuited method beside a plain reach", roots(reflect.TypeFor[rcDescMixed]()),
			`{"rcDescMixed":{"type":"object","properties":{"a":{"type":["string","null"],"description":"x"},"b":{"type":"string","description":"described"}},"required":["a","b"]}}`, false},
		{"short-circuited method beside a plain reach, reversed", roots(reflect.TypeFor[rcDescMixedRev]()),
			`{"rcDescMixedRev":{"type":"object","properties":{"b":{"type":"string","description":"described"},"a":{"type":["string","null"],"description":"x"}},"required":["b","a"]}}`, false},
		{"described enum element behind two pointers", roots(reflect.TypeFor[rcDescEnumItemsDeep]()),
			`{"rcDescEnumItemsDeep":{"type":"object","properties":{"v":{"type":["array","null"],"items":{"type":["string","null"],"enum":["x","y",null]}}},"required":["v"]}}`, false},
		{"described enum element with a description behind two pointers", roots(reflect.TypeFor[rcDescEnumItemsDescDeep]()),
			`{"rcDescEnumItemsDescDeep":{"type":"object","properties":{"v":{"type":["array","null"],"items":{"type":["string","null"],"enum":["a","b",null],"description":"x"}}},"required":["v"]}}`, false},
		{"described enum element with a title behind two pointers", roots(reflect.TypeFor[rcDescEnumItemsTitleDeep]()),
			`{"rcDescEnumItemsTitleDeep":{"type":"object","properties":{"v":{"type":["array","null"],"items":{"type":["string","null"],"enum":["a","b",null],"title":"x"}}},"required":["v"]}}`, false},
		{"described enum map value with a description behind two pointers", roots(reflect.TypeFor[rcDescEnumValuesDescDeep]()),
			`{"rcDescEnumValuesDescDeep":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":["string","null"],"enum":["a","b",null],"description":"x"}}},"required":["v"]}}`, false},
		{"described enum element with a description behind a pointer", roots(reflect.TypeFor[rcDescEnumItemsDescPtr]()),
			"reflector: rcDescEnumItemsDescPtr.v: tag items.description would constrain the shared definition rcDescEnum; put the constraint on rcDescEnum itself", true},
		// The $ref takes no enum tag.
		{"enum behind a pointer", roots(reflect.TypeFor[rcEnumPtr]()),
			"reflector: rcEnumPtr.v: tag enum cannot constrain a $ref to EnumS; put the constraint on EnumS itself", true},
	})
}

// TestRejectedReachFallsBackAlone pins a short-circuited method rejected at
// one reach behind two pointers: that reach is described without the type's
// user methods, and the definition every other reach takes keeps them, in
// every root set and order, whichever field of the holder comes first.
func TestRejectedReachFallsBackAlone(t *testing.T) {
	limitStack(t)
	reflector.DisableRootSort(t)
	const (
		arms = `"rcArms":{"oneOf":[{"type":"string"},{"type":"integer","format":"int64"}]}`
		deep = `"rcArmsDeep":{"type":"object","properties":{"a":{"type":["array","null"],` +
			`"items":{"type":["integer","null"],"maximum":5,"format":"int64"}},` +
			`"e":{"$ref":"#/components/schemas/rcArms"}},"required":["a","e"]}`
		rev = `"rcArmsDeepRev":{"type":"object","properties":{"e":{"$ref":"#/components/schemas/rcArms"},` +
			`"a":{"type":["array","null"],"items":{"type":["integer","null"],"maximum":5,"format":"int64"}}},"required":["e","a"]}`
		hold = `"rcArmsHold":{"type":"object","properties":{"e":{"$ref":"#/components/schemas/rcArms"}},"required":["e"]}`
	)
	for _, c := range []struct {
		roots []reflect.Type
		want  string
	}{
		{roots(reflect.TypeFor[rcArmsHold]()), `{` + arms + `,` + hold + `}`},
		{roots(reflect.TypeFor[rcArmsDeep]()), `{` + arms + `,` + deep + `}`},
		{roots(reflect.TypeFor[rcArmsHold](), reflect.TypeFor[rcArmsDeep]()), `{` + arms + `,` + deep + `,` + hold + `}`},
		{roots(reflect.TypeFor[rcArmsDeepRev]()), `{` + arms + `,` + rev + `}`},
		{roots(reflect.TypeFor[rcArmsHold](), reflect.TypeFor[rcArmsDeep](), reflect.TypeFor[rcArmsDeepRev]()),
			`{` + arms + `,` + deep + `,` + rev + `,` + hold + `}`},
	} {
		for _, rs := range permutations(c.roots) {
			out, err := reflectWith(t, &reflector.Reflector{}, rs...)
			if err != nil {
				t.Fatalf("%v: %v", rs, err)
			}
			if got := jsonOf(t, out); got != c.want {
				t.Errorf("%v:\n got  %s\n want %s", rs, got, c.want)
			}
		}
	}
}

// TestPromotedMethodThroughNilEmbed pins a declaration promoted through a nil
// embedded pointer, which panics on the zero receiver and is not retried with
// the embed allocated: the wire is the struct's object, not the declaration.
// Through a value embed it is the baseline's bytes.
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
// own value form, each in both root orders. Literals marked as the baseline's
// are its bytes.
func TestInlineCycles(t *testing.T) {
	cycNode := `{"CycNode":{"type":"object","properties":{"Kids":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/CycNode"}}},"required":["Kids"]},` +
		`"InlineCycle":{"type":"object","properties":{"M":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/CycNode"}}},"required":["M"]}}`
	wrap := `{"Wrap":{"type":"object","properties":{"M":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/WrapNode"}}},"required":["M"]},` +
		`"WrapNode":{"type":"object","properties":{"W":{"$ref":"#/components/schemas/Wrap"}},"required":["W"]}}`
	icHolderWant := `{"icHolder":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/icNode"}}},"required":["m"]},` +
		`"icNode":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/icNode"}}},"required":["m"]}}`
	// A root's component is the string its pointer methods write, so a map
	// value nested in its map-value form has nothing to refer to.
	cycNodeRoot := nestedMapFormWant("InlineCycle.M.additionalProperties", "corpus.CycNode", "CycNode")
	icNodeRoot := nestedMapFormWant("icHolder.m.additionalProperties", "reflector_test.icNode", "icNode")
	checkReaches(t, []reachCase{
		// The baseline's: the node's only definition is its map-value form.
		{"map value", roots(reflect.TypeFor[corpus.InlineCycle]()), cycNode, false},
		{"map value and root", roots(reflect.TypeFor[corpus.InlineCycle](), reflect.TypeFor[corpus.CycNode]()), cycNodeRoot, true},
		// The baseline's: the cycle closes through a named definition.
		{"wrap", roots(reflect.TypeFor[corpus.Wrap]()), wrap, false},
		{"wrap and root", roots(reflect.TypeFor[corpus.WrapNode](), reflect.TypeFor[corpus.Wrap]()),
			`{"Wrap":{"type":"object","properties":{"M":{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"W":{"$ref":"#/components/schemas/Wrap"}},"required":["W"]}}},"required":["M"]},` +
				`"WrapNode":{"type":"string"}}`, false},
		{"root map value", roots(reflect.TypeFor[icNode](), reflect.TypeFor[icHolder]()), icNodeRoot, true},
		{"pointer root map value", roots(reflect.TypeFor[*icNode](), reflect.TypeFor[icHolder]()), icNodeRoot, true},
		{"holder", roots(reflect.TypeFor[icHolder]()), icHolderWant, false},
		// A value-receiver text root and its map values are the string
		// encoding/json writes.
		{"value text root", roots(reflect.TypeFor[icText](), reflect.TypeFor[icTextHolder]()),
			`{"icText":{"type":"string"},` +
				`"icTextHolder":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"type":"string"}}},"required":["m"]}}`, false},
		// The template's value form differs from the field's zero receiver:
		// the arm is inline, and its live pointer the zero-receiver reference.
		{"template cycle", roots(reflect.TypeFor[corpus.TemplateCycle]()),
			`{"TCArm":{"oneOf":[{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/TCNode"},{"type":"null","enum":[null]}]},"v":{"type":["integer","null"],"format":"int64"}},"required":["next","v"]}]},` +
				`"TCNode":{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/TCNode"},{"type":"null","enum":[null]}]},"v":{}},"required":["next","v"]},` +
				`"TemplateCycle":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/TCArm"},"n":{"$ref":"#/components/schemas/TCNode"}},"required":["a","n"]}}`, false},
	}, reflect.TypeFor[corpus.WrapNode]())
}

// nestedMapFormWant is the error for a map value of typ at path whose form
// holds typ again while typ's component is another form.
func nestedMapFormWant(path, typ, name string) string {
	return "reflector: " + path + ": " + typ + " has another form inside a map value, where encoding/json calls no pointer-receiver write method on it or on what it holds by value, " +
		"and that form holds it again other than through another type's component; its component is the form it has at a root, field, slice element, pointer or template value, so the nested value has no component to refer to; " +
		"hold it through a pointer inside map values, such as map[K]*" + name
}

// TestMistypedRequiredIsRefused pins a declared required list with a
// non-string element, which the baseline's decoder refuses: an error, never a
// dropped keyword.
func TestMistypedRequiredIsRefused(t *testing.T) {
	checkReaches(t, []reachCase{
		{"required", roots(reflect.TypeFor[rsReqHolder]()), `reflector: rsReq: keyword "required" is not an array of strings`, true},
	})
}

// TestTemplateChains pins plain structs nested inside a template, four and
// six deep: each level is its own component, as the baseline gives. The census
// records every value reach whatever its depth, so the depth needs no more
// walks. Every literal is the baseline's.
func TestTemplateChains(t *testing.T) {
	chain := `"ch1":{"type":"object","properties":{"l":{"$ref":"#/components/schemas/chL"}},"required":["l"]},` +
		`"ch2":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch1"}},"required":["t"]},` +
		`"ch3":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch2"}},"required":["t"]},` +
		`"ch4":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch3"}},"required":["t"]},`
	leaf := `"chL":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}}`
	checkReaches(t, []reachCase{
		{"four deep", roots(reflect.TypeFor[ch4Holder]()),
			`{` + chain + `"ch4Arm":{"oneOf":[{"$ref":"#/components/schemas/ch4"},{"type":"integer","format":"int64"}]},` +
				`"ch4Holder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/ch4Arm"}},"required":["a"]},` + leaf, false},
		{"six deep", roots(reflect.TypeFor[ch6Holder]()),
			`{` + chain + `"ch5":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch4"}},"required":["t"]},` +
				`"ch6":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch5"}},"required":["t"]},` +
				`"ch6Arm":{"oneOf":[{"$ref":"#/components/schemas/ch6"},{"type":"integer","format":"int64"}]},` +
				`"ch6Holder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/ch6Arm"}},"required":["a"]},` + leaf, false},
	})
}

// TestSelfReachedDefinitions pins a type that is a template value inside its
// own definition: the template takes the definition's reference, in both
// root orders. Every literal is the baseline's.
func TestSelfReachedDefinitions(t *testing.T) {
	ex := `"exArg":{"oneOf":[{"$ref":"#/components/schemas/exExpr"},{"$ref":"#/components/schemas/exLit"}]},` +
		`"exExpr":{"type":"object","properties":{"op":{"type":"string"},"args":{"type":["array","null"],"items":{"$ref":"#/components/schemas/exArg"}}},"required":["op","args"]},`
	lit := `"exLit":{"type":"object","properties":{"v":{"type":"integer","format":"int64"}},"required":["v"]}}`
	checkReaches(t, []reachCase{
		{"root", roots(reflect.TypeFor[exExpr]()), `{` + ex + lit, false},
		{"field", roots(reflect.TypeFor[exHolder]()),
			`{` + ex + `"exHolder":{"type":"object","properties":{"e":{"$ref":"#/components/schemas/exExpr"}},"required":["e"]},` + lit, false},
		{"arm and root", roots(reflect.TypeFor[exArg](), reflect.TypeFor[exExpr]()), `{` + ex + lit, false},
		{"own template", roots(reflect.TypeFor[selfHolder]()),
			`{"selfArm":{"oneOf":[{"$ref":"#/components/schemas/selfArm"},{"type":"integer","format":"int64"}]},` +
				`"selfHolder":{"type":"object","properties":{"s":{"$ref":"#/components/schemas/selfArm"}},"required":["s"]}}`, false},
	})
}

// TestValueReachMatchesComponent pins templates whose form is the component
// of a type that also has a zero reach: they take its reference. Every
// literal is the baseline's.
func TestValueReachMatchesComponent(t *testing.T) {
	checkReaches(t, []reachCase{
		{"nested struct and field", roots(reflect.TypeFor[qNHolder](), reflect.TypeFor[qNField]()), `{"qNArm":{"oneOf":[{"$ref":"#/components/schemas/qNDep"},{"type":"integer","format":"int64"}]},` +
			`"qNDep":{"type":"object","properties":{"l":{"$ref":"#/components/schemas/qNLeaf"}},"required":["l"]},` +
			`"qNField":{"type":"object","properties":{"d":{"$ref":"#/components/schemas/qNDep"}},"required":["d"]},` +
			`"qNHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qNArm"}},"required":["a"]},` +
			`"qNLeaf":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}}`, false},
		{"nested struct and root", roots(reflect.TypeFor[qNHolder](), reflect.TypeFor[qNDep]()), `{"qNArm":{"oneOf":[{"$ref":"#/components/schemas/qNDep"},{"type":"integer","format":"int64"}]},` +
			`"qNDep":{"type":"object","properties":{"l":{"$ref":"#/components/schemas/qNLeaf"}},"required":["l"]},` +
			`"qNHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qNArm"}},"required":["a"]},` +
			`"qNLeaf":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}}`, false},
		{"chain and root", roots(reflect.TypeFor[ch4Holder](), reflect.TypeFor[ch4]()), `{"ch1":{"type":"object","properties":{"l":{"$ref":"#/components/schemas/chL"}},"required":["l"]},` +
			`"ch2":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch1"}},"required":["t"]},` +
			`"ch3":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch2"}},"required":["t"]},` +
			`"ch4":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/ch3"}},"required":["t"]},` +
			`"ch4Arm":{"oneOf":[{"$ref":"#/components/schemas/ch4"},{"type":"integer","format":"int64"}]},` +
			`"ch4Holder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/ch4Arm"}},"required":["a"]},` +
			`"chL":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}}`, false},
		{"own template and another arm", roots(reflect.TypeFor[exExpr](), reflect.TypeFor[qExHolder2]()), `{"exArg":{"oneOf":[{"$ref":"#/components/schemas/exExpr"},{"$ref":"#/components/schemas/exLit"}]},` +
			`"exExpr":{"type":"object","properties":{"op":{"type":"string"},"args":{"type":["array","null"],"items":{"$ref":"#/components/schemas/exArg"}}},` +
			`"required":["op","args"]},"exLit":{"type":"object","properties":{"v":{"type":"integer","format":"int64"}},"required":["v"]},` +
			`"qExArg2":{"oneOf":[{"$ref":"#/components/schemas/exExpr"},{"type":"string"}]},` +
			`"qExHolder2":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qExArg2"}},"required":["a"]}}`, false},
		// Mutual templates agree, each cut inside the other.
		{"mutual templates", roots(reflect.TypeFor[qmHolder]()), `{"qmA":{"type":"object","properties":{"v":{"type":["integer","null"],"format":"int64"},"b":{"anyOf":[{"$ref":"#/components/schemas/qmB"},{"type":"null","enum":[null]}]}},` +
			`"required":["v","b"]},"qmArm":{"oneOf":[{"$ref":"#/components/schemas/qmA"},{"$ref":"#/components/schemas/qmB"}]},` +
			`"qmB":{"type":"object","properties":{"v":{"type":["string","null"]},"a":{"anyOf":[{"$ref":"#/components/schemas/qmA"},{"type":"null","enum":[null]}]}},"required":["v","a"]},` +
			`"qmHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qmArm"}},"required":["a"]}}`, false},
	})
}

// TestTemplatePlacementIsOrderFree pins placements whose result does not
// depend on which reach builds a definition first: the baseline's where it is
// order-free, the walker's own bytes otherwise.
func TestTemplatePlacementIsOrderFree(t *testing.T) {
	checkReaches(t, []reachCase{
		// The baseline's.
		{"definition holds a template of its holder", roots(reflect.TypeFor[qXHolder]()), `{"qX":{"type":"object","properties":{"y":{"$ref":"#/components/schemas/qY"}},"required":["y"]},"qXArm":{"oneOf":[{"$ref":"#/components/schemas/qX"},` +
			`{"type":"string"}]},"qXHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qXArm"}},"required":["a"]},` +
			`"qY":{"oneOf":[{"$ref":"#/components/schemas/qX"},{"type":"integer","format":"int64"}]}}`, false},
		{"and the held type", roots(reflect.TypeFor[qXHolder](), reflect.TypeFor[qY]()), `{"qX":{"type":"object","properties":{"y":{"$ref":"#/components/schemas/qY"}},"required":["y"]},"qXArm":{"oneOf":[{"$ref":"#/components/schemas/qX"},` +
			`{"type":"string"}]},"qXHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qXArm"}},"required":["a"]},` +
			`"qY":{"oneOf":[{"$ref":"#/components/schemas/qX"},{"type":"integer","format":"int64"}]}}`, false},
		{"and the holder", roots(reflect.TypeFor[qXHolder](), reflect.TypeFor[qX]()), `{"qX":{"type":"object","properties":{"y":{"$ref":"#/components/schemas/qY"}},"required":["y"]},"qXArm":{"oneOf":[{"$ref":"#/components/schemas/qX"},` +
			`{"type":"string"}]},"qXHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qXArm"}},"required":["a"]},` +
			`"qY":{"oneOf":[{"$ref":"#/components/schemas/qX"},{"type":"integer","format":"int64"}]}}`, false},
		{"through a pointer", roots(reflect.TypeFor[qX2Holder](), reflect.TypeFor[qY2]()), `{"qX2":{"type":"object","properties":{"y":{"anyOf":[{"$ref":"#/components/schemas/qY2"},{"type":"null","enum":[null]}]}},"required":["y"]},` +
			`"qX2Arm":{"oneOf":[{"$ref":"#/components/schemas/qX2"},{"type":"string"}]},` +
			`"qX2Holder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qX2Arm"}},"required":["a"]},` +
			`"qY2":{"oneOf":[{"$ref":"#/components/schemas/qX2"},{"type":"integer","format":"int64"}]}}`, false},
		{"template in a map value", roots(reflect.TypeFor[qMVHolder]()), `{"qMV":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]},"qMVArm":{"oneOf":[{"$ref":"#/components/schemas/qMVWrap"},` +
			`{"type":"integer","format":"int64"}]},"qMVArm2":{"oneOf":[{"$ref":"#/components/schemas/qMV"},{"type":"string"}]},` +
			`"qMVHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qMVArm"}},"required":["a"]},` +
			`"qMVWrap":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/qMVArm2"}}},"required":["m"]}}`, false},
		{"template in an interface", roots(reflect.TypeFor[qIfHolder]()), `{"qIfArm":{"oneOf":[{"$ref":"#/components/schemas/qIfOuter"},{"type":"integer","format":"int64"}]},` +
			`"qIfHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qIfArm"}},"required":["a"]},` +
			`"qIfInner":{"type":"object","properties":{"b":{"type":"integer","format":"int64"}},"required":["b"]},"qIfInnerArm":{"oneOf":[{"$ref":"#/components/schemas/qIfInner"},` +
			`{"type":"boolean"}]},"qIfOuter":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/qIfInnerArm"},{"type":"null","enum":[null]}]}},"required":["v"]}}`, false},
		// The walker's: disagreeing templates of qX3 give no component, in
		// either order.
		{"disagreeing templates", roots(reflect.TypeFor[qX3Holder](), reflect.TypeFor[qY3]()), `{"qX3Arm":{"oneOf":[{"type":"object","properties":{"y":{"anyOf":[{"$ref":"#/components/schemas/qY3"},{"type":"null","enum":[null]}]},"v":{"type":["string","null"]}},` +
			`"required":["y","v"]},{"type":"boolean"}]},"qX3Holder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qX3Arm"}},"required":["a"]},` +
			`"qY3":{"oneOf":[{"type":"object","properties":{"y":{"anyOf":[{"$ref":"#/components/schemas/qY3"},{"type":"null","enum":[null]}]},"v":{"type":["integer","null"],"format":"int64"}},` +
			`"required":["y","v"]},{"type":"integer","format":"int64"}]}}`, false},
		// The walker's: qmA has a zero reach, whose form the templates differ
		// from.
		{"mutual templates and a field", roots(reflect.TypeFor[qmHolder](), reflect.TypeFor[qmField]()), `{"qmA":{"type":"object","properties":{"v":{},"b":{"anyOf":[{"$ref":"#/components/schemas/qmB"},{"type":"null","enum":[null]}]}},"required":["v","b"]},` +
			`"qmArm":{"oneOf":[{"type":"object","properties":{"v":{"type":["integer","null"],"format":"int64"},"b":{"type":["object","null"],"properties":{"v":{"type":["string","null"]},` +
			`"a":{"anyOf":[{"$ref":"#/components/schemas/qmA"},{"type":"null","enum":[null]}]}},"required":["v","a"]}},"required":["v","b"]},` +
			`{"type":"object","properties":{"v":{"type":["string","null"]},"a":{"type":["object","null"],"properties":{"v":{"type":["integer","null"],"format":"int64"},` +
			`"b":{"anyOf":[{"$ref":"#/components/schemas/qmB"},{"type":"null","enum":[null]}]}},"required":["v","b"]}},"required":["v","a"]}]},` +
			`"qmB":{"type":"object","properties":{"v":{},"a":{"anyOf":[{"$ref":"#/components/schemas/qmA"},{"type":"null","enum":[null]}]}},"required":["v","a"]},` +
			`"qmField":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qmA"}},"required":["a"]},` +
			`"qmHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qmArm"}},"required":["a"]}}`, false},
	})
}

// TestDisagreeingTemplatesReachThemselves pins types which reach themselves
// inside their own value form: the least working form is the component, the
// templates that agree with it and the inner reaches take its reference, and
// a template whose method fails takes it too. These are the walker's bytes:
// the baseline crashes on qF and qG, and for qS and qS2 makes the first
// template the component both arms reference.
func TestDisagreeingTemplatesReachThemselves(t *testing.T) {
	checkReaches(t, []reachCase{
		{"pointer to itself", roots(reflect.TypeFor[qSHolder]()), `{"qS":{"type":"object","properties":{"x":{"type":"integer","format":"int64"},"next":{"anyOf":[{"$ref":"#/components/schemas/qS"},{"type":"null","enum":[null]}]}},` +
			`"required":["x","next"],"title":"1"},"qSArm":{"oneOf":[{"$ref":"#/components/schemas/qS"},{"type":"object","properties":{"x":{"type":"integer","format":"int64"},` +
			`"next":{"anyOf":[{"$ref":"#/components/schemas/qS"},{"type":"null","enum":[null]}]}},"required":["x","next"],"title":"2"}]},` +
			`"qSHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qSArm"}},"required":["a"]}}`, false},
		{"slice of itself", roots(reflect.TypeFor[qS2Holder]()), `{"qS2":{"type":"object","properties":{"x":{"type":"integer","format":"int64"},"kids":{"type":["array","null"],"items":{"$ref":"#/components/schemas/qS2"}}},` +
			`"required":["x","kids"],"title":"1"},"qS2Arm":{"oneOf":[{"$ref":"#/components/schemas/qS2"},{"type":"object","properties":{"x":{"type":"integer","format":"int64"},` +
			`"kids":{"type":["array","null"],"items":{"$ref":"#/components/schemas/qS2"}}},"required":["x","kids"],"title":"2"}]},` +
			`"qS2Holder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qS2Arm"}},"required":["a"]}}`, false},
		{"a failing template first", roots(reflect.TypeFor[qFHolder]()), `{"qF":{"type":"object","properties":{"x":{"type":"integer","format":"int64"},"next":{"anyOf":[{"$ref":"#/components/schemas/qF"},{"type":"null","enum":[null]}]}},` +
			`"required":["x","next"],"title":"1"},"qFArm":{"oneOf":[{"$ref":"#/components/schemas/qF"},{"$ref":"#/components/schemas/qF"},` +
			`{"type":"object","properties":{"x":{"type":"integer","format":"int64"},"next":{"anyOf":[{"$ref":"#/components/schemas/qF"},{"type":"null","enum":[null]}]}},` +
			`"required":["x","next"],"title":"2"}]},"qFHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qFArm"}},"required":["a"]}}`, false},
		{"a failing and a working template", roots(reflect.TypeFor[qGHolder]()), `{"qG":{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/qG"},{"type":"null","enum":[null]}]}},"required":["next"],"title":"1"},` +
			`"qGArm":{"oneOf":[{"$ref":"#/components/schemas/qG"},{"$ref":"#/components/schemas/qG"}]},` +
			`"qGHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/qGArm"}},"required":["a"]}}`, false},
	})
}

// TestTemplateInsideValueDefinition pins a template of a type met while that
// type's definition, built from its agreeing templates, is in progress: it
// takes the reference when it is that form, as the zero receiver's case does.
// Every literal is the baseline's.
func TestTemplateInsideValueDefinition(t *testing.T) {
	checkReaches(t, []reachCase{
		{"placed from values", roots(reflect.TypeFor[rHolder](), reflect.TypeFor[rU]()), `{"rArm":{"oneOf":[{"$ref":"#/components/schemas/rT"},{"type":"boolean"}]},` +
			`"rHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rArm"}},"required":["a"]},` +
			`"rT":{"type":"object","properties":{"y":{"anyOf":[{"$ref":"#/components/schemas/rU"},{"type":"null","enum":[null]}]},"v":{"type":["integer","null"],"format":"int64"}},"required":["y","v"]},` +
			`"rU":{"oneOf":[{"$ref":"#/components/schemas/rT"},{"type":"integer","format":"int64"}]}}`, false},
		{"placed from values, holder alone", roots(reflect.TypeFor[rHolder]()), `{"rArm":{"oneOf":[{"$ref":"#/components/schemas/rT"},{"type":"boolean"}]},` +
			`"rHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rArm"}},"required":["a"]},` +
			`"rT":{"type":"object","properties":{"y":{"anyOf":[{"$ref":"#/components/schemas/rU"},{"type":"null","enum":[null]}]},"v":{"type":["integer","null"],"format":"int64"}},"required":["y","v"]},` +
			`"rU":{"oneOf":[{"$ref":"#/components/schemas/rT"},{"type":"integer","format":"int64"}]}}`, false},
		{"placed from the zero receiver", roots(reflect.TypeFor[rHolder2](), reflect.TypeFor[rU2]()), `{"rArm2":{"oneOf":[{"$ref":"#/components/schemas/rT2"},{"type":"boolean"}]},` +
			`"rHolder2":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/rArm2"},"f":{"$ref":"#/components/schemas/rT2"}},"required":["a","f"]},` +
			`"rT2":{"type":"object","properties":{"y":{"anyOf":[{"$ref":"#/components/schemas/rU2"},{"type":"null","enum":[null]}]},"v":{}},"required":["y","v"]},` +
			`"rU2":{"oneOf":[{"$ref":"#/components/schemas/rT2"},{"type":"integer","format":"int64"}]}}`, false},
	})
}
