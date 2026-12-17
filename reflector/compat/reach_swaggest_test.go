package compat

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"testing"

	oracle "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/reflector"
)

type (
	// icFmt writes text only through a pointer, so a map value is its fields;
	// its Preparer adds a format to its string form, so as a field it is a
	// definition of another form than its map value.
	icFmt struct {
		Kids map[string]icFmt `json:"kids"`
	}
	icFmtHolder struct {
		F icFmt            `json:"f"`
		M map[string]icFmt `json:"m"`
	}
)

func (*icFmt) MarshalText() ([]byte, error) { return []byte("f"), nil }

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
		R int     `json:"r"`
		N struct {
			X int `json:"x"`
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

// TestPreparerReachArguments pins the type and parent each reach hands a
// Preparer: a reach whose result differs from the definition, which the
// Preparer builds for the type itself with no parent, is inline. A Preparer
// type that reaches itself is built once per reach outside its own form.
func TestPreparerReachArguments(t *testing.T) {
	checkReaches(t, []reachCase{
		{"reflect type", roots(reflect.TypeFor[rpTitledHolder]()),
			`{"rpTitled":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"],"title":"compat.rpTitled"},` +
				`"rpTitledHolder":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rpTitled"},` +
				`"p":{"type":["object","null"],"properties":{"a":{"type":"integer","format":"int64"}},"required":["a"],"title":"*compat.rpTitled"},` +
				`"s":{"type":["array","null"],"items":{"$ref":"#/components/schemas/rpTitled"}}},"required":["v","p","s"]}}`, false},
		{"reflect type, split", roots(reflect.TypeFor[rpTitledPtr](), reflect.TypeFor[rpTitledVal]()),
			`{"rpTitled":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"],"title":"compat.rpTitled"},` +
				`"rpTitledPtr":{"type":"object","properties":{"p":{"type":["object","null"],"properties":{"a":{"type":"integer","format":"int64"}},"required":["a"],"title":"*compat.rpTitled"}},"required":["p"]},` +
				`"rpTitledVal":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rpTitled"}},"required":["v"]}}`, false},
		{"parent", roots(reflect.TypeFor[rpParentHolder]()),
			`{"rpParent":{"type":"object","properties":{"kids":{"type":["array","null"],"items":{"$ref":"#/components/schemas/rpParent"}},"next":{"anyOf":[{"$ref":"#/components/schemas/rpParent"},{"type":"null","enum":[null]}]}},"required":["kids","next"]},` +
				`"rpParentHolder":{"type":"object","properties":{"p":{"type":"object","properties":{"kids":{"type":["array","null"],"items":{"$ref":"#/components/schemas/rpParent"}},` +
				`"next":{"anyOf":[{"$ref":"#/components/schemas/rpParent"},{"type":"null","enum":[null]}]}},"required":["kids","next"],"description":"{\"type\":\"object\"}"}},"required":["p"]}}`, false},
	})
}

type (
	// rpNeedsParent's Preparer dereferences the parent it is handed, so it
	// panics on the definition's arguments and works at every field reach.
	rpNeedsParent struct {
		A string `json:"a"`
	}
	rpNeedsParentHolder struct {
		V rpNeedsParent `json:"v"`
	}
	rpNeedsParentOther struct {
		W rpNeedsParent `json:"w"`
	}
	rpNeedsParentValPtr struct {
		V rpNeedsParent  `json:"v"`
		P *rpNeedsParent `json:"p"`
	}
	rpNeedsParentPtrVal struct {
		P *rpNeedsParent `json:"p"`
		V rpNeedsParent  `json:"v"`
	}
	// rpNeedsParentTitled also titles itself with its reached type, so its
	// value and pointer reaches disagree.
	rpNeedsParentTitled struct {
		A string `json:"a"`
	}
	rpNeedsParentTitledHolder struct {
		V rpNeedsParentTitled  `json:"v"`
		P *rpNeedsParentTitled `json:"p"`
	}
)

func (rpNeedsParent) PrepareJSONSchema(s *jsonschema.Schema) error {
	if s.Parent.Type != nil {
		s.WithDescription("has parent")
	}
	return nil
}

func (rpNeedsParentTitled) PrepareJSONSchema(s *jsonschema.Schema) error {
	if s.Parent.Type != nil {
		s.WithTitle(fmt.Sprint(s.ReflectType))
	}
	return nil
}

// TestPreparerFailingOnDefinitionArguments pins a Preparer that fails on the
// arguments T's definition is built with and works at its field reaches:
// agreeing reaches give T's component and disagreeing ones are inline. With
// no reach that works, as for a lone root, the error names the missing parent.
func TestPreparerFailingOnDefinitionArguments(t *testing.T) {
	const pp = `"rpNeedsParent":{"type":"object","properties":{"a":{"type":"string"}},"required":["a"],"description":"has parent"}`
	checkReaches(t, []reachCase{
		{"holder", roots(reflect.TypeFor[rpNeedsParentHolder]()),
			`{` + pp + `,"rpNeedsParentHolder":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rpNeedsParent"}},"required":["v"]}}`, false},
		{"value then pointer", roots(reflect.TypeFor[rpNeedsParentValPtr]()),
			`{` + pp + `,"rpNeedsParentValPtr":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rpNeedsParent"},` +
				`"p":{"anyOf":[{"$ref":"#/components/schemas/rpNeedsParent"},{"type":"null","enum":[null]}]}},"required":["v","p"]}}`, false},
		{"pointer then value", roots(reflect.TypeFor[rpNeedsParentPtrVal]()),
			`{` + pp + `,"rpNeedsParentPtrVal":{"type":"object","properties":{"p":{"anyOf":[{"$ref":"#/components/schemas/rpNeedsParent"},{"type":"null","enum":[null]}]},` +
				`"v":{"$ref":"#/components/schemas/rpNeedsParent"}},"required":["p","v"]}}`, false},
		{"two holders", roots(reflect.TypeFor[rpNeedsParentHolder](), reflect.TypeFor[rpNeedsParentOther]()),
			`{` + pp + `,"rpNeedsParentHolder":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rpNeedsParent"}},"required":["v"]},` +
				`"rpNeedsParentOther":{"type":"object","properties":{"w":{"$ref":"#/components/schemas/rpNeedsParent"}},"required":["w"]}}`, false},
		{"root alone", roots(reflect.TypeFor[rpNeedsParent]()),
			"reflector: rpNeedsParent: compat.rpNeedsParent.PrepareJSONSchema panicked on a nil Parent: " +
				"runtime error: invalid memory address or nil pointer dereference; a root has no parent schema", true},
		{"disagreeing reaches", roots(reflect.TypeFor[rpNeedsParentTitledHolder]()),
			`{"rpNeedsParentTitledHolder":{"type":"object","properties":{` +
				`"v":{"type":"object","properties":{"a":{"type":"string"}},"required":["a"],"title":"compat.rpNeedsParentTitled"},` +
				`"p":{"type":["object","null"],"properties":{"a":{"type":"string"}},"required":["a"],"title":"*compat.rpNeedsParentTitled"}},"required":["v","p"]}}`, false},
	})
}

type (
	// rpSeesX's Preparer reads whether its parent already has an x property,
	// dereferencing the parent; rpSeesXSafe's checks for none first.
	rpSeesX struct {
		A string `json:"a"`
	}
	rpSeesXWith struct {
		W rpSeesX `json:"w"`
		Y int     `json:"x"`
	}
	rpSeesXWithout struct {
		W rpSeesX `json:"w"`
	}
	// rpCountsParent's Preparer writes how many properties its parent has.
	rpCountsParent struct {
		A string `json:"a"`
	}
	rpCountsParentHolder struct {
		W rpCountsParent `json:"w"`
		Y int            `json:"y"`
	}
	rpSeesXSafe struct {
		A string `json:"a"`
	}
	rpSeesXSafeWith struct {
		W rpSeesXSafe `json:"w"`
		Y int         `json:"x"`
	}
	rpSeesXSafeWithout struct {
		W rpSeesXSafe `json:"w"`
	}
	rpSeesXArmWith    struct{}
	rpSeesXArmWithout struct{}
)

func (rpSeesX) PrepareJSONSchema(s *jsonschema.Schema) error {
	if _, ok := s.Parent.Properties["x"]; ok {
		s.WithDescription("has x")
	}
	return nil
}

func (rpCountsParent) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithDescription(fmt.Sprint(len(s.Parent.Properties)))
	return nil
}

func (rpSeesXSafe) PrepareJSONSchema(s *jsonschema.Schema) error {
	if s.Parent == nil {
		return nil
	}
	if _, ok := s.Parent.Properties["x"]; ok {
		s.WithDescription("has x")
	}
	return nil
}

func (rpSeesXArmWith) JSONSchemaOneOf() []any    { return []any{rpSeesXSafeWith{}} }
func (rpSeesXArmWithout) JSONSchemaOneOf() []any { return []any{rpSeesXSafeWithout{}} }

// TestPreparerSeesParentAsReached pins the parent a recorded reach is built
// again with: the one the reach saw, before the properties that follow it. A
// fuller parent would make the reach's form
// differ from itself and leave the placement to the order of the roots.
func TestPreparerSeesParentAsReached(t *testing.T) {
	const (
		sx   = `"rpSeesX":{"type":"object","properties":{"a":{"type":"string"}},"required":["a"]}`
		with = `"rpSeesXWith":{"type":"object","properties":{"w":{"$ref":"#/components/schemas/rpSeesX"},"x":{"type":"integer","format":"int64"}},"required":["w","x"]}`
	)
	checkReaches(t, []reachCase{
		{"two holders", roots(reflect.TypeFor[rpSeesXWith](), reflect.TypeFor[rpSeesXWithout]()),
			`{` + sx + `,` + with + `,"rpSeesXWithout":{"type":"object","properties":{"w":{"$ref":"#/components/schemas/rpSeesX"}},"required":["w"]}}`, false},
		{"one holder", roots(reflect.TypeFor[rpSeesXWith]()), `{` + sx + `,` + with + `}`, false},
		{"property count", roots(reflect.TypeFor[rpCountsParentHolder]()),
			`{"rpCountsParent":{"type":"object","properties":{"a":{"type":"string"}},"required":["a"],"description":"0"},` +
				`"rpCountsParentHolder":{"type":"object","properties":{"w":{"$ref":"#/components/schemas/rpCountsParent"},"y":{"type":"integer","format":"int64"}},"required":["w","y"]}}`, false},
		{"templates", roots(reflect.TypeFor[rpSeesXArmWith](), reflect.TypeFor[rpSeesXArmWithout]()),
			`{"rpSeesXArmWith":{"oneOf":[{"$ref":"#/components/schemas/rpSeesXSafeWith"}]},"rpSeesXArmWithout":{"oneOf":[{"$ref":"#/components/schemas/rpSeesXSafeWithout"}]},` +
				`"rpSeesXSafe":{"type":"object","properties":{"a":{"type":"string"}},"required":["a"]},` +
				`"rpSeesXSafeWith":{"type":"object","properties":{"w":{"$ref":"#/components/schemas/rpSeesXSafe"},"x":{"type":"integer","format":"int64"}},"required":["w","x"]},` +
				`"rpSeesXSafeWithout":{"type":"object","properties":{"w":{"$ref":"#/components/schemas/rpSeesXSafe"}},"required":["w"]}}`, false},
	})
}

// TestPreparerInputMatchesEngine pins the schema a Preparer is handed:
// no required list, the policy's coming after it, and the walked shape beside
// the arms.
func TestPreparerInputMatchesEngine(t *testing.T) {
	checkReaches(t, []reachCase{
		{"input", roots(reflect.TypeFor[rpSeenHolder]()),
			`{"rpArmed":{"oneOf":[{"type":"string"},{"type":"integer","format":"int64"}],` +
				`"description":"{\"properties\":{\"a\":{\"type\":\"integer\",\"format\":\"int64\"}},\"type\":\"object\",\"oneOf\":[{\"type\":\"string\"},{\"type\":\"integer\",\"format\":\"int64\"}]}"},` +
				`"rpSeen":{"type":"object","properties":{"a":{"type":"integer","format":"int64"},"b":{"type":"string"},"r":{"type":"integer","format":"int64"},` +
				`"n":{"type":"object","properties":{"x":{"type":"integer","format":"int64"},"y":{"type":"integer","format":"int64"}},"required":["x","y"]}},"required":["a","r","n"],` +
				`"description":"{\"properties\":{\"a\":{\"type\":\"integer\",\"format\":\"int64\"},\"b\":{\"type\":\"string\"},` +
				`\"n\":{\"properties\":{\"x\":{\"type\":\"integer\",\"format\":\"int64\"},\"y\":{\"type\":\"integer\",\"format\":\"int64\"}},\"type\":\"object\"},` +
				`\"r\":{\"type\":\"integer\",\"format\":\"int64\"}},\"type\":\"object\"}"},` +
				`"rpSeenHolder":{"type":"object","properties":{"s":{"$ref":"#/components/schemas/rpSeen"},"a":{"$ref":"#/components/schemas/rpArmed"}},"required":["s","a"]}}`, false},
	})
}

type (
	// rrArmsDeep's element tag rejects rrArms's arms behind two pointers,
	// beside a field that takes rrArms's reference.
	rrArms     int
	rrArmsDeep struct {
		X []**rrArms `json:"a" items.maximum:"5"`
		E rrArms     `json:"e"`
	}
	rrArmsHold struct {
		E rrArms `json:"e"`
	}
)

func (rrArms) JSONSchemaOneOf() []any { return []any{"", 0} }

// TestRejectedReachWire validates what encoding/json writes against the
// schema of each root: the rejected reach keeps the element tag, and the
// plain reaches the arms, which admit an integer.
func TestRejectedReachWire(t *testing.T) {
	small, big := rrArms(3), rrArms(7)
	ps, pb := &small, &big
	for _, c := range []struct {
		root  reflect.Type
		v     any
		valid bool
	}{
		{reflect.TypeFor[rrArmsDeep](), rrArmsDeep{X: []**rrArms{&ps, nil}, E: 9}, true},
		{reflect.TypeFor[rrArmsDeep](), rrArmsDeep{X: []**rrArms{&pb}, E: 9}, false},
		{reflect.TypeFor[rrArmsHold](), rrArmsHold{E: 9}, true},
	} {
		doc, err := json.Marshal(c.v)
		if err != nil {
			t.Fatal(err)
		}
		err = validateDoc(nil, c.root, doc)
		var invalid *oracle.ValidationError
		switch {
		case c.valid && err != nil:
			t.Errorf("%s: %v", doc, err)
		case !c.valid && !errors.As(err, &invalid):
			t.Errorf("%s: err = %v, want a validation error", doc, err)
		}
	}
}

type (
	// rrM writes its own JSON, so a reach of it is reported.
	rrM struct{ A int }
	// rrQ's arms reach rrM; its Preparer describes any reach but its
	// definition's.
	rrQ       struct{ B int }
	rrDocDeep struct {
		X **rrQ `json:"a" doc:"x"`
	}
	// rrDead's arms reach rrQ, and rrDeadH's element tag rejects them, so
	// only the first attempt at that element meets rrQ through rrDead.
	rrDead  int
	rrDeadH struct {
		X []**rrDead `json:"x" items.maximum:"5"`
	}
)

func (rrM) MarshalJSON() ([]byte, error) { return []byte(`{}`), nil }
func (rrQ) JSONSchemaOneOf() []any       { return []any{rrM{}, 0} }
func (rrQ) PrepareJSONSchema(s *jsonschema.Schema) error {
	if s.ReflectType != reflect.TypeFor[rrQ]() || s.Parent != nil {
		s.WithDescription("p")
	}
	return nil
}
func (rrDead) JSONSchemaOneOf() []any { return []any{rrQ{}, 0} }

// TestRejectedAttemptReportsNothing pins that what a rejected reach's first
// attempt reported is dropped with it: no output reaches rrM, so the call
// needs no acknowledgement, and one changes nothing.
func TestRejectedAttemptReportsNothing(t *testing.T) {
	const want = `{"rrDeadH":{"type":"object","properties":{"x":{"type":["array","null"],` +
		`"items":{"type":["integer","null"],"maximum":5,"format":"int64"}}},"required":["x"]},` +
		`"rrDocDeep":{"type":"object","properties":{"a":{"type":["object","null"],"properties":{"B":{"type":"integer","format":"int64"}},` +
		`"required":["B"],"description":"x"}},"required":["a"]}}`
	cases := []reachCase{{"dead arms", roots(reflect.TypeFor[rrDeadH](), reflect.TypeFor[rrDocDeep]()), want, false}}
	checkReaches(t, cases)
	checkReaches(t, cases, reflect.TypeFor[rrM]())
}

// rrQHold reaches rrQ by value, where its Preparer's description stands.
type rrQHold struct {
	Q rrQ `json:"q"`
}

// TestRejectedReachDependsOnRoots pins that the bytes at a reach whose tags
// reject a method depend on the call's other roots, in either order: alone,
// rrDocDeep's a takes rrQ's definition without the Preparer; beside a reach
// that keeps the Preparer, or a root whose own tag rejects rrDead's arms,
// which hold rrQ, a is rrQ's fields without any of its methods.
func TestRejectedReachDependsOnRoots(t *testing.T) {
	const (
		mDef   = `"rrM":{"type":"object","properties":{"A":{"type":"integer","format":"int64"}},"required":["A"]}`
		bare   = `{"type":["object","null"],"properties":{"B":{"type":"integer","format":"int64"}},"required":["B"],"description":"x"}`
		docRef = `{"anyOf":[{"$ref":"#/components/schemas/rrQ"},{"type":"null","enum":[null]}],"description":"x"}`
		arms   = `{"oneOf":[{"$ref":"#/components/schemas/rrM"},{"type":"integer","format":"int64"}]`
	)
	deep := func(a string) string {
		return `"rrDocDeep":{"type":"object","properties":{"a":` + a + `},"required":["a"]}`
	}
	checkReaches(t, []reachCase{
		{"alone", roots(reflect.TypeFor[rrDocDeep]()), `{` + deep(docRef) + `,` + mDef + `,"rrQ":` + arms + `}}`, false},
		{"beside a plain reach", roots(reflect.TypeFor[rrDocDeep](), reflect.TypeFor[rrQHold]()),
			`{` + deep(bare) + `,` + mDef + `,"rrQHold":{"type":"object","properties":{"q":` + arms + `,"description":"p"}},"required":["q"]}}`, false},
		{"beside a rejected holder", roots(reflect.TypeFor[rrDocDeep](), reflect.TypeFor[rrDeadH]()),
			`{"rrDeadH":{"type":"object","properties":{"x":{"type":["array","null"],"items":{"type":["integer","null"],"maximum":5,"format":"int64"}}},"required":["x"]},` + deep(bare) + `}`, false},
	}, reflect.TypeFor[rrM]())
}
