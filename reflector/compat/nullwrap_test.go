package compat

import (
	"encoding/json"
	"errors"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	oracle "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

// Inline unions whose $ref arm names a definition that admits null alone
// (dnNullDef), by being typeless (dkTypelessMap), next to another type
// (dnList) or through its own arms (dnArmNullDef), and one whose $ref arm
// admits none (nwPlain).
type (
	nwUnionOne    struct{}
	nwUnionAny    struct{}
	nwNullOne     struct{}
	nwNullAny     struct{}
	nwTypelessOne struct{}
	nwTypelessAny struct{}
	nwListOne     struct{}
	nwListAny     struct{}
	nwPlainOne    struct{}
	nwPlain       struct {
		X int `json:"x"`
	}
)

func (nwUnionOne) InlineJSONSchema()         {}
func (nwUnionOne) JSONSchemaOneOf() []any    { return []any{dnArmNullDef{}, 1} }
func (nwUnionAny) InlineJSONSchema()         {}
func (nwUnionAny) JSONSchemaAnyOf() []any    { return []any{dnArmNullDef{}, 1} }
func (nwNullOne) InlineJSONSchema()          {}
func (nwNullOne) JSONSchemaOneOf() []any     { return []any{dnNullDef{}, ""} }
func (nwNullAny) InlineJSONSchema()          {}
func (nwNullAny) JSONSchemaAnyOf() []any     { return []any{dnNullDef{}, ""} }
func (nwTypelessOne) InlineJSONSchema()      {}
func (nwTypelessOne) JSONSchemaOneOf() []any { return []any{dkTypelessMap{}, ""} }
func (nwTypelessAny) InlineJSONSchema()      {}
func (nwTypelessAny) JSONSchemaAnyOf() []any { return []any{dkTypelessMap{}, ""} }
func (nwListOne) InlineJSONSchema()          {}
func (nwListOne) JSONSchemaOneOf() []any     { return []any{dnList{}, ""} }
func (nwListAny) InlineJSONSchema()          {}
func (nwListAny) JSONSchemaAnyOf() []any     { return []any{dnList{}, ""} }
func (nwPlainOne) InlineJSONSchema()         {}
func (nwPlainOne) JSONSchemaOneOf() []any    { return []any{nwPlain{}, ""} }

// nwDefsFirst reaches the definitions before the union, nwDefsLast after it,
// and nwOnly through the union's arm alone.
type (
	nwDefsFirst[T any] struct {
		N dnNullDef     `json:"n"`
		M dkTypelessMap `json:"m"`
		L dnList        `json:"l"`
		U dnArmNullDef  `json:"u"`
		P *T            `json:"p"`
	}
	nwDefsLast[T any] struct {
		P *T            `json:"p"`
		N dnNullDef     `json:"n"`
		M dkTypelessMap `json:"m"`
		L dnList        `json:"l"`
		U dnArmNullDef  `json:"u"`
	}
	nwOnly[T any] struct {
		P *T `json:"p"`
	}
	nwElem[T any] struct {
		P []*T `json:"p"`
	}
)

// The roots sort by name, so nwAHold is walked before nwBDefs and nwADefs
// before nwBHold.
type (
	nwAHold struct {
		P *nwNullOne     `json:"p"`
		Q *nwListOne     `json:"q"`
		R *nwTypelessOne `json:"r"`
		U *nwUnionOne    `json:"u"`
	}
	nwBDefs struct {
		N dnNullDef     `json:"n"`
		L dnList        `json:"l"`
		M dkTypelessMap `json:"m"`
		U dnArmNullDef  `json:"u"`
	}
	nwADefs struct {
		N dnNullDef     `json:"n"`
		L dnList        `json:"l"`
		M dkTypelessMap `json:"m"`
		U dnArmNullDef  `json:"u"`
	}
	nwBHold struct {
		P *nwNullOne     `json:"p"`
		Q *nwListOne     `json:"q"`
		R *nwTypelessOne `json:"r"`
		U *nwUnionOne    `json:"u"`
	}
)

// nwPrepNull and nwPrepList are a Preparer's result whose pointer field holds
// a union with a $ref arm, as do its pointer elements.
type (
	nwPrepNull struct {
		N dnNullDef `json:"n"`
		L dnList    `json:"l"`
		P *string   `json:"p"`
		E []*string `json:"e"`
	}
	nwPrepList struct {
		N dnNullDef `json:"n"`
		L dnList    `json:"l"`
		P *string   `json:"p"`
		E []*string `json:"e"`
	}
)

func (nwPrepNull) PrepareJSONSchema(s *jsonschema.Schema) error { return nwPrepared(s, "dnNullDef") }
func (nwPrepList) PrepareJSONSchema(s *jsonschema.Schema) error { return nwPrepared(s, "dnList") }

func nwPrepared(s *jsonschema.Schema, def string) error {
	union := `{"oneOf":[{"$ref":"#/definitions/` + def + `"},{"type":"string"}]}`
	return json.Unmarshal([]byte(`{"type":"object","properties":{`+
		`"n":{"$ref":"#/definitions/dnNullDef"},"l":{"$ref":"#/definitions/dnList"},`+
		`"p":`+union+`,"e":{"type":"array","items":`+union+`}}}`), s)
}

const (
	nwNullDefRef  = `{"$ref":"#/components/schemas/dnNullDef"}`
	nwTypelessRef = `{"$ref":"#/components/schemas/dkTypelessMap"}`
	nwListNull    = `{"anyOf":[{"$ref":"#/components/schemas/dnList"},{"type":"null","enum":[null]}]}`
	nwString      = `{"type":"string"}`
	nwUnionRef    = `{"$ref":"#/components/schemas/dnArmNullDef"}`
	nwInteger     = `{"type":"integer","format":"int64"}`
	nwNull        = `{"type":"null","enum":[null]}`
)

// nwUnion is a union held behind a pointer with the property it reflects to,
// a value it admits besides null and one it refuses. A typeless arm admits
// every non-object, so a string matches both of its arms.
type nwUnion struct {
	name      string
	typ       reflect.Type
	want      string
	good, bad string
}

var nwUnions = []nwUnion{
	{"null-only oneOf", reflect.TypeFor[nwNullOne](), `{"oneOf":[` + nwNullDefRef + `,` + nwString + `]}`, `"x"`, `1`},
	{"null-only anyOf", reflect.TypeFor[nwNullAny](), `{"anyOf":[` + nwNullDefRef + `,` + nwString + `]}`, `"x"`, `1`},
	{"typeless oneOf", reflect.TypeFor[nwTypelessOne](), `{"oneOf":[` + nwTypelessRef + `,` + nwString + `]}`, `{"a":1}`, `{"a":"x"}`},
	{"typeless anyOf", reflect.TypeFor[nwTypelessAny](), `{"anyOf":[` + nwTypelessRef + `,` + nwString + `]}`, `{"a":1}`, `{"a":"x"}`},
	{"null in types oneOf", reflect.TypeFor[nwListOne](), `{"oneOf":[` + nwListNull + `,` + nwString + `]}`, `"x"`, `1`},
	{"null in types anyOf", reflect.TypeFor[nwListAny](), `{"anyOf":[` + nwListNull + `,` + nwString + `]}`, `"x"`, `1`},
	{"union oneOf", reflect.TypeFor[nwUnionOne](), `{"oneOf":[` + nwUnionRef + `,` + nwInteger + `]}`, `1`, `"x"`},
	{"union anyOf", reflect.TypeFor[nwUnionAny](), `{"anyOf":[` + nwUnionRef + `,` + nwInteger + `]}`, `1`, `"x"`},
	{"no null arm", reflect.TypeFor[nwPlainOne](), `{"oneOf":[{"$ref":"#/components/schemas/nwPlain"},` + nwString + `,` + nwNull + `]}`, `"x"`, `1`},
}

// nwHolders instantiates each holder for u's union type.
func nwHolders(u reflect.Type) []reflect.Type {
	switch u {
	case reflect.TypeFor[nwNullOne]():
		return nwHoldersOf[nwNullOne]()
	case reflect.TypeFor[nwNullAny]():
		return nwHoldersOf[nwNullAny]()
	case reflect.TypeFor[nwTypelessOne]():
		return nwHoldersOf[nwTypelessOne]()
	case reflect.TypeFor[nwTypelessAny]():
		return nwHoldersOf[nwTypelessAny]()
	case reflect.TypeFor[nwListOne]():
		return nwHoldersOf[nwListOne]()
	case reflect.TypeFor[nwListAny]():
		return nwHoldersOf[nwListAny]()
	case reflect.TypeFor[nwUnionOne]():
		return nwHoldersOf[nwUnionOne]()
	case reflect.TypeFor[nwUnionAny]():
		return nwHoldersOf[nwUnionAny]()
	case reflect.TypeFor[nwPlainOne]():
		return nwHoldersOf[nwPlainOne]()
	}
	panic(u)
}

func nwHoldersOf[T any]() []reflect.Type {
	return []reflect.Type{reflect.TypeFor[nwDefsFirst[T]](), reflect.TypeFor[nwDefsLast[T]](), reflect.TypeFor[nwOnly[T]]()}
}

// nwValid checks that p admits null and good and refuses bad; other is the
// rest of a document root accepts.
func nwValid(t *testing.T, root reflect.Type, other, good, bad string) {
	t.Helper()
	for _, p := range []string{`null`, good} {
		if err := validateDoc(&reflector.Reflector{}, root, []byte(`{"p":`+p+other+`}`)); err != nil {
			t.Errorf("p %s: %v", p, err)
		}
	}
	var invalid *oracle.ValidationError
	if err := validateDoc(&reflector.Reflector{}, root, []byte(`{"p":`+bad+other+`}`)); !errors.As(err, &invalid) {
		t.Errorf("p %s: err = %v, want a validation error", bad, err)
	}
}

// TestHeldUnionReadsRefArmNull pins that a union held behind a pointer gains
// no null arm when one of its arms admits null already, a $ref arm read by the
// definition it names: under oneOf null would match twice. The definition
// reached before, after or only through the union gives the same bytes; a
// union whose $ref arm admits no null gets exactly one null arm.
func TestHeldUnionReadsRefArmNull(t *testing.T) {
	others := []string{`,"n":null,"m":{},"l":["a"],"u":"a"`, `,"n":null,"m":{},"l":["a"],"u":"a"`, ``}
	for _, u := range nwUnions {
		t.Run(u.name, func(t *testing.T) {
			for i, root := range nwHolders(u.typ) {
				out, err := reflectWith(t, nil, root)
				if err != nil {
					t.Fatal(err)
				}
				if got := propJSON(t, out, reflector.ComponentName(root), "p"); got != u.want {
					t.Errorf("%s p:\n got  %s\n want %s", root, got, u.want)
				}
				nwValid(t, root, others[i], u.good, u.bad)
			}
		})
	}
}

// TestHeldUnionElementReadsRefArmNull pins the same for a pointer element.
func TestHeldUnionElementReadsRefArmNull(t *testing.T) {
	for _, u := range nwUnions {
		t.Run(u.name, func(t *testing.T) {
			root := nwElemOf(u.typ)
			out, err := reflectWith(t, nil, root)
			if err != nil {
				t.Fatal(err)
			}
			want := `{"type":["array","null"],"items":` + u.want + `}`
			if got := propJSON(t, out, reflector.ComponentName(root), "p"); got != want {
				t.Errorf("p:\n got  %s\n want %s", got, want)
			}
			for _, doc := range []string{`{"p":[null,` + u.good + `]}`, `{"p":null}`} {
				if err := validateDoc(&reflector.Reflector{}, root, []byte(doc)); err != nil {
					t.Errorf("%s: %v", doc, err)
				}
			}
			var invalid *oracle.ValidationError
			if err := validateDoc(&reflector.Reflector{}, root, []byte(`{"p":[`+u.bad+`]}`)); !errors.As(err, &invalid) {
				t.Errorf("p [%s]: err = %v, want a validation error", u.bad, err)
			}
		})
	}
}

func nwElemOf(u reflect.Type) reflect.Type {
	switch u {
	case reflect.TypeFor[nwNullOne]():
		return reflect.TypeFor[nwElem[nwNullOne]]()
	case reflect.TypeFor[nwNullAny]():
		return reflect.TypeFor[nwElem[nwNullAny]]()
	case reflect.TypeFor[nwTypelessOne]():
		return reflect.TypeFor[nwElem[nwTypelessOne]]()
	case reflect.TypeFor[nwTypelessAny]():
		return reflect.TypeFor[nwElem[nwTypelessAny]]()
	case reflect.TypeFor[nwListOne]():
		return reflect.TypeFor[nwElem[nwListOne]]()
	case reflect.TypeFor[nwListAny]():
		return reflect.TypeFor[nwElem[nwListAny]]()
	case reflect.TypeFor[nwUnionOne]():
		return reflect.TypeFor[nwElem[nwUnionOne]]()
	case reflect.TypeFor[nwUnionAny]():
		return reflect.TypeFor[nwElem[nwUnionAny]]()
	case reflect.TypeFor[nwPlainOne]():
		return reflect.TypeFor[nwElem[nwPlainOne]]()
	}
	panic(u)
}

// TestHeldUnionRootOrder pins that the other roots, walked before or after
// the holder, leave its unions' bytes alone.
func TestHeldUnionRootOrder(t *testing.T) {
	want := map[string]string{
		"p": `{"oneOf":[` + nwNullDefRef + `,` + nwString + `]}`,
		"q": `{"oneOf":[` + nwListNull + `,` + nwString + `]}`,
		"r": `{"oneOf":[` + nwTypelessRef + `,` + nwString + `]}`,
		"u": `{"oneOf":[` + nwUnionRef + `,` + nwInteger + `]}`,
	}
	for _, c := range []struct {
		roots []reflect.Type
		hold  string
	}{
		{[]reflect.Type{reflect.TypeFor[nwAHold](), reflect.TypeFor[nwBDefs]()}, "nwAHold"},
		{[]reflect.Type{reflect.TypeFor[nwADefs](), reflect.TypeFor[nwBHold]()}, "nwBHold"},
	} {
		out, err := reflectWith(t, nil, c.roots...)
		if err != nil {
			t.Fatal(err)
		}
		for _, prop := range []string{"p", "q", "r", "u"} {
			if got := propJSON(t, out, c.hold, prop); got != want[prop] {
				t.Errorf("%s %s:\n got  %s\n want %s", c.hold, prop, got, want[prop])
			}
		}
	}
	for _, hold := range []reflect.Type{reflect.TypeFor[nwAHold](), reflect.TypeFor[nwBHold]()} {
		for _, doc := range []string{`{"p":null,"q":null,"r":null,"u":null}`, `{"p":"x","q":["a"],"r":{"a":1},"u":1}`} {
			if err := validateDoc(&reflector.Reflector{}, hold, []byte(doc)); err != nil {
				t.Errorf("%s %s: %v", hold.Name(), doc, err)
			}
		}
	}
}

// nwCycA and nwCycB are union definitions each of which names the other in
// an arm, with no other null source; nwCycHeld holds a union with a $ref arm
// to one of them.
type (
	nwCycA    struct{}
	nwCycB    struct{}
	nwCycHeld struct{}
	nwCycHold struct {
		P *nwCycHeld   `json:"p"`
		E []*nwCycHeld `json:"e"`
	}
)

func (nwCycA) JSONSchemaOneOf() []any    { return []any{nwCycB{}, ""} }
func (nwCycB) JSONSchemaOneOf() []any    { return []any{nwCycA{}, 0} }
func (nwCycHeld) InlineJSONSchema()      {}
func (nwCycHeld) JSONSchemaOneOf() []any { return []any{nwCycA{}, true} }

// TestHeldUnionRefArmCycle pins that a cycle of union definitions through
// their arms admits no null of its own, so a union held behind a pointer with
// a $ref arm into it gets exactly one null arm. The oracle cannot judge it: a
// $ref cycle at one instance location loops.
func TestHeldUnionRefArmCycle(t *testing.T) {
	debug.SetMaxStack(64 << 20)
	root := reflect.TypeFor[nwCycHold]()
	out, err := reflectWith(t, nil, root)
	if err != nil {
		t.Fatal(err)
	}
	union := `{"oneOf":[{"$ref":"#/components/schemas/nwCycA"},{"type":"boolean"},` + nwNull + `]}`
	if got := propJSON(t, out, "nwCycHold", "p"); got != union {
		t.Errorf("p:\n got  %s\n want %s", got, union)
	}
	if got, want := propJSON(t, out, "nwCycHold", "e"), `{"type":["array","null"],"items":`+union+`}`; got != want {
		t.Errorf("e:\n got  %s\n want %s", got, want)
	}
}

// TestPreparedUnionReadsRefArmNull pins that a Preparer's result holding a
// union with a $ref arm that admits null, at a pointer field or a pointer
// element, gains no null arm.
func TestPreparedUnionReadsRefArmNull(t *testing.T) {
	for _, c := range []struct {
		root  reflect.Type
		union string
	}{
		{reflect.TypeFor[nwPrepNull](), `{"oneOf":[` + nwNullDefRef + `,` + nwString + `]}`},
		{reflect.TypeFor[nwPrepList](), `{"oneOf":[` + nwListNull + `,` + nwString + `]}`},
	} {
		t.Run(c.root.Name(), func(t *testing.T) {
			out, err := reflectWith(t, nil, c.root)
			if err != nil {
				t.Fatal(err)
			}
			name := reflector.ComponentName(c.root)
			if got := propJSON(t, out, name, "p"); got != c.union {
				t.Errorf("p:\n got  %s\n want %s", got, c.union)
			}
			if got, want := propJSON(t, out, name, "e"), `{"type":["array","null"],"items":`+c.union+`}`; got != want {
				t.Errorf("e:\n got  %s\n want %s", got, want)
			}
			for _, doc := range []string{`{"n":null,"l":["a"],"p":null,"e":[null,"x"]}`, `{"n":null,"l":null,"p":"x","e":null}`} {
				if err := validateDoc(&reflector.Reflector{}, c.root, []byte(doc)); err != nil {
					t.Errorf("%s: %v", doc, err)
				}
			}
			var invalid *oracle.ValidationError
			if err := validateDoc(&reflector.Reflector{}, c.root, []byte(`{"n":null,"l":null,"p":1,"e":null}`)); !errors.As(err, &invalid) {
				t.Errorf("p 1: err = %v, want a validation error", err)
			}
		})
	}
}

// nwBesideOne, nwBesideAny and nwBesidePrep are definitions whose arms are a
// $ref to dnArmNullDef, which admits null through its own arms, and a $ref to
// dnList, which admits null next to another type.
type (
	nwBesideOne  struct{}
	nwBesideAny  struct{}
	nwBesidePrep string
)

func (nwBesideOne) JSONSchemaOneOf() []any { return []any{dnArmNullDef{}, dnList{}} }
func (nwBesideAny) JSONSchemaAnyOf() []any { return []any{dnArmNullDef{}, dnList{}} }
func (nwBesidePrep) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/definitions/dnArmNullDef"},{"$ref":"#/definitions/dnList"}]}`), s)
}

// nwBesideFirst reaches the arms' definitions before the union, nwBesideLast
// after it.
type (
	nwBesideFirst[T any] struct {
		U dnArmNullDef `json:"u"`
		L dnList       `json:"l"`
		V T            `json:"v"`
	}
	nwBesideLast[T any] struct {
		V T            `json:"v"`
		U dnArmNullDef `json:"u"`
		L dnList       `json:"l"`
	}
)

// TestRefArmBesideUnionArmStaysBare pins that a $ref arm to a definition
// admitting null next to another type is not widened beside a $ref arm to a
// union definition that admits null through its arms: under oneOf null would
// then match both arms.
func TestRefArmBesideUnionArmStaysBare(t *testing.T) {
	const arms = `[` + nwUnionRef + `,{"$ref":"#/components/schemas/dnList"}]`
	for _, c := range []struct {
		name  string
		roots []reflect.Type
		want  string
	}{
		{"nwBesideOne", []reflect.Type{reflect.TypeFor[nwBesideFirst[nwBesideOne]](), reflect.TypeFor[nwBesideLast[nwBesideOne]]()}, `{"oneOf":` + arms + `}`},
		{"nwBesideAny", []reflect.Type{reflect.TypeFor[nwBesideFirst[nwBesideAny]](), reflect.TypeFor[nwBesideLast[nwBesideAny]]()}, `{"anyOf":` + arms + `}`},
		{"nwBesidePrep", []reflect.Type{reflect.TypeFor[nwBesideFirst[nwBesidePrep]](), reflect.TypeFor[nwBesideLast[nwBesidePrep]]()}, `{"oneOf":` + arms + `}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, root := range c.roots {
				out, err := reflectWith(t, nil, root)
				if err != nil {
					t.Fatal(err)
				}
				wantComponent(t, out, c.name, c.want)
				for _, v := range []string{`null`, `"a"`, `["a"]`} {
					if err := validateDoc(&reflector.Reflector{}, root, []byte(`{"u":"a","l":["a"],"v":`+v+`}`)); err != nil {
						t.Errorf("%s v %s: %v", root, v, err)
					}
				}
				var invalid *oracle.ValidationError
				if err := validateDoc(&reflector.Reflector{}, root, []byte(`{"u":"a","l":["a"],"v":1}`)); !errors.As(err, &invalid) {
					t.Errorf("%s v 1: err = %v, want a validation error", root, err)
				}
			}
		})
	}
}

// nwK1 to nwK7 are union definitions each of which names every other one in
// an arm, with no null source among them.
type (
	nwK1      struct{}
	nwK2      struct{}
	nwK3      struct{}
	nwK4      struct{}
	nwK5      struct{}
	nwK6      struct{}
	nwK7      struct{}
	nwKHeld   struct{}
	nwKHolder struct {
		P *nwKHeld `json:"p"`
	}
)

func nwClique(self int) []any {
	out := []any{}
	for i, v := range []any{nwK1{}, nwK2{}, nwK3{}, nwK4{}, nwK5{}, nwK6{}, nwK7{}} {
		if i != self {
			out = append(out, v)
		}
	}
	return out
}

func (nwK1) JSONSchemaOneOf() []any    { return nwClique(0) }
func (nwK2) JSONSchemaOneOf() []any    { return nwClique(1) }
func (nwK3) JSONSchemaOneOf() []any    { return nwClique(2) }
func (nwK4) JSONSchemaOneOf() []any    { return nwClique(3) }
func (nwK5) JSONSchemaOneOf() []any    { return nwClique(4) }
func (nwK6) JSONSchemaOneOf() []any    { return nwClique(5) }
func (nwK7) JSONSchemaOneOf() []any    { return nwClique(6) }
func (nwKHeld) InlineJSONSchema()      {}
func (nwKHeld) JSONSchemaOneOf() []any { return []any{nwK1{}, true} }

// TestHeldUnionRefArmClique pins that judging a $ref arm into a clique of
// union definitions visits each definition once per question: walking every
// path through seven of them takes minutes, against well under a second. The
// oracle cannot judge the clique, whose $ref cycles stay at one instance
// location.
func TestHeldUnionRefArmClique(t *testing.T) {
	debug.SetMaxStack(64 << 20)
	start := time.Now()
	out, err := reflectWith(t, nil, reflect.TypeFor[nwKHolder]())
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("reflect took %v", d)
	}
	want := `{"oneOf":[{"$ref":"#/components/schemas/nwK1"},{"type":"boolean"},` + nwNull + `]}`
	if got := propJSON(t, out, "nwKHolder", "p"); got != want {
		t.Errorf("p:\n got  %s\n want %s", got, want)
	}
}

// nwElemFirst reaches dnArmNullDef before the pointer elements, nwElemLast
// after them; nwAElem and nwBElem are walked after and before nwADefs and
// nwBDefs, which reach it as roots.
type (
	nwElemFirst struct {
		U dnArmNullDef  `json:"u"`
		P []*nwUnionOne `json:"p"`
	}
	nwElemLast struct {
		P []*nwUnionOne `json:"p"`
		U dnArmNullDef  `json:"u"`
	}
	nwAElem struct {
		P []*nwUnionOne `json:"p"`
	}
	nwBElem struct {
		P []*nwUnionOne `json:"p"`
	}
)

// TestHeldUnionElementRefArmOrders pins that a pointer element holding a
// union with a $ref arm to a union definition that admits null gains no null
// arm, whichever reach or root comes first.
func TestHeldUnionElementRefArmOrders(t *testing.T) {
	want := `{"type":["array","null"],"items":{"oneOf":[` + nwUnionRef + `,` + nwInteger + `]}}`
	for _, c := range []struct {
		roots []reflect.Type
		hold  reflect.Type
	}{
		{[]reflect.Type{reflect.TypeFor[nwElemFirst]()}, reflect.TypeFor[nwElemFirst]()},
		{[]reflect.Type{reflect.TypeFor[nwElemLast]()}, reflect.TypeFor[nwElemLast]()},
		{[]reflect.Type{reflect.TypeFor[nwAElem](), reflect.TypeFor[nwBDefs]()}, reflect.TypeFor[nwAElem]()},
		{[]reflect.Type{reflect.TypeFor[nwADefs](), reflect.TypeFor[nwBElem]()}, reflect.TypeFor[nwBElem]()},
	} {
		t.Run(c.hold.Name(), func(t *testing.T) {
			out, err := reflectWith(t, nil, c.roots...)
			if err != nil {
				t.Fatal(err)
			}
			if got := propJSON(t, out, c.hold.Name(), "p"); got != want {
				t.Errorf("p:\n got  %s\n want %s", got, want)
			}
			sch, err := componentsValidator(out, c.hold)
			if err != nil {
				t.Fatal(err)
			}
			nwOracle(t, sch, `{"u":"a","p":[null,1]}`, `{"u":"a","p":["x"]}`)
		})
	}
}

// nwOracle checks that sch admits good and refuses bad.
func nwOracle(t *testing.T, sch *oracle.Schema, good, bad string) {
	t.Helper()
	for doc, valid := range map[string]bool{good: true, bad: false} {
		v, err := oracle.UnmarshalJSON(strings.NewReader(doc))
		if err != nil {
			t.Fatal(err)
		}
		var invalid *oracle.ValidationError
		if err := sch.Validate(v); valid && err != nil {
			t.Errorf("%s: %v", doc, err)
		} else if !valid && !errors.As(err, &invalid) {
			t.Errorf("%s: err = %v, want a validation error", doc, err)
		}
	}
}

// nwTagUnion reflects inline to a union one of whose arms lists null among
// its types.
type (
	nwTagUnion struct{}
	nwTagHold  struct {
		T []dkTypelessArm `json:"t" component:"KT"`
		U []nwTagUnion    `json:"u" component:"KU"`
	}
)

func (nwTagUnion) InlineJSONSchema() {}
func (nwTagUnion) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"oneOf":[{"type":["string","null"]},{"type":"integer"}]}`), nil
}

// TestComponentTagElementAdmitsNull pins that a component-tagged element
// whose inline schema admits null, by being typeless or through an arm with
// null among its types, references its component with null beside it. The
// oracle reads the components as the replaced schemas.
func TestComponentTagElementAdmitsNull(t *testing.T) {
	root := reflect.TypeFor[nwTagHold]()
	out, err := reflectWith(t, nil, root)
	if err != nil {
		t.Fatal(err)
	}
	items := func(name string) string {
		return `{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/` + name + `"},` + nwNull + `]}}`
	}
	checkCompProps(t, out, "nwTagHold", []compPropWant{{"t", items("KT"), true}, {"u", items("KU"), true}})
	for name, raw := range map[string]string{
		"KT": `{"additionalProperties":{"type":"integer"}}`,
		"KU": `{"oneOf":[{"type":["string","null"]},{"type":"integer"}]}`,
	} {
		s, err := apidoc.OpaqueFragment(json.RawMessage(raw))
		if err != nil {
			t.Fatal(err)
		}
		out[name] = s.IR()
	}
	sch, err := componentsValidator(out, root)
	if err != nil {
		t.Fatal(err)
	}
	nwOracle(t, sch, `{"t":[null,{"a":1}],"u":[null,"x",1]}`, `{"t":[{"a":"x"}],"u":[true]}`)
}
