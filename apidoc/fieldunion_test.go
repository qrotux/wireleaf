package apidoc

import (
	"errors"
	"maps"
	"reflect"
	"testing"
)

type fuItem struct{ ID string }

type fuNote struct{ Body string }

type fuEvent struct {
	Type string  `json:"type"`
	Rev  int64   `json:"rev,omitempty"`
	Item *fuItem `json:"item,omitempty"`
	Note *fuNote `json:"note,omitempty"`
}

// fuValueEvent's item is a struct value, which omitempty never leaves out.
type fuValueEvent struct {
	Type string  `json:"type"`
	Item fuItem  `json:"item,omitempty"`
	Note *fuNote `json:"note,omitempty"`
}

type fuZeroEvent struct {
	Type string  `json:"type"`
	Item fuItem  `json:"item,omitzero"`
	Note *fuNote `json:"note,omitempty"`
}

type fuArrayEvent struct {
	Type string    `json:"type"`
	Item [2]string `json:"item,omitempty"`
	Note *fuNote   `json:"note,omitempty"`
}

type fuEmbeddedItem struct {
	Item *fuItem `json:"item,omitempty"`
}

type fuPromotedEvent struct {
	Type string `json:"type"`
	fuEmbeddedItem
	Note *fuNote `json:"note,omitempty"`
}

// fixedReflector returns a hand-built top under the name overrides give the
// requested type, plus a copy of aux: the shapes stubReflector cannot produce
// (type arrays, anyOf with null, enums, integers, opaque fields).
type fixedReflector struct {
	top *IRNode
	aux map[string]*IRNode
	err error
}

func (f fixedReflector) ReflectComponents(types []reflect.Type, overrides map[reflect.Type]string) (map[string]*IRNode, error) {
	if f.err != nil {
		return nil, f.err
	}
	d := DerefType(types[0])
	name, ok := overrides[d]
	if !ok {
		name = d.Name()
	}
	out := maps.Clone(f.aux)
	if out == nil {
		out = map[string]*IRNode{}
	}
	out[name] = f.top
	return out, nil
}

var _ Reflector = fixedReflector{}

func fuItemAux() map[string]*IRNode {
	return map[string]*IRNode{
		"fuItem": newObject([]Prop{{Name: "id", Schema: newScalar("string"), Required: true}}),
		"fuNote": newObject([]Prop{{Name: "body", Schema: newScalar("string"), Required: true}}),
	}
}

// fuTop is the fuEvent object with the discriminator and the item field
// replaced by the given nodes.
func fuTop(disc, item *IRNode) *IRNode {
	return newObject([]Prop{
		{Name: "type", Schema: disc, Required: true},
		{Name: "rev", Schema: newScalar("integer")},
		{Name: "item", Schema: item, Required: true},
		{Name: "note", Schema: irNullableRef("fuNote"), Required: true},
	})
}

func fuDefaultTop() *IRNode {
	return fuTop(newScalar("string"), irNullableRef("fuItem"))
}

// fuOptionalTop is fuDefaultTop with both arm fields optional, as omitempty fields reflect.
func fuOptionalTop() *IRNode {
	top := fuDefaultTop()
	for i := range top.Props {
		if p := top.Props[i].Name; p == "item" || p == "note" {
			top.Props[i].Required = false
		}
	}
	return top
}

func fuUnion(arms ...FieldArm) FieldUnion {
	if len(arms) == 0 {
		arms = []FieldArm{Arm("item", "item"), Arm("note", "note")}
	}
	return FieldUnion{Type: reflect.TypeFor[fuEvent](), Discriminator: "type", Arms: arms}
}

func findProp(n *IRNode, name string) (Prop, bool) {
	for _, p := range n.Props {
		if p.Name == name {
			return p, true
		}
	}
	return Prop{}, false
}

func TestFieldUnionOfPanics(t *testing.T) {
	for name, tc := range map[string]struct {
		fn   func()
		want string
	}{
		"not a struct": {
			func() { FieldUnionOf[int]("type", Arm("a", "a"), Arm("b", "b")) },
			`apidoc: FieldUnionOf[int]("type"): type int is not a named struct`,
		},
		"anonymous struct": {
			func() { FieldUnionOf[struct{ A string }]("type", Arm("a", "a"), Arm("b", "b")) },
			`apidoc: FieldUnionOf[struct { A string }]("type"): type struct { A string } is not a named struct`,
		},
		"empty discriminator": {
			func() { FieldUnionOf[fuEvent]("", Arm("item", "item"), Arm("note", "note")) },
			`apidoc: FieldUnionOf[apidoc.fuEvent](""): discriminator is empty`,
		},
		"one arm": {
			func() { FieldUnionOf[fuEvent]("type", Arm("item", "item")) },
			`apidoc: FieldUnionOf[apidoc.fuEvent]("type"): need at least 2 arms, got 1`,
		},
		"empty field": {
			func() { FieldUnionOf[fuEvent]("type", Arm("item", "item"), Arm("note", "")) },
			`apidoc: FieldUnionOf[apidoc.fuEvent]("type"): arm "note": field is empty`,
		},
		"field is the discriminator": {
			func() { FieldUnionOf[fuEvent]("type", Arm("item", "item"), Arm("note", "type")) },
			`apidoc: FieldUnionOf[apidoc.fuEvent]("type"): arm "note": field is the discriminator`,
		},
		"duplicate value": {
			func() { FieldUnionOf[fuEvent]("type", Arm("item", "item"), Arm("item", "note")) },
			`apidoc: FieldUnionOf[apidoc.fuEvent]("type"): duplicate arm value "item"`,
		},
	} {
		t.Run(name, func(t *testing.T) { assertPanicsWith(t, tc.want, tc.fn) })
	}

	type kind string
	u := FieldUnionOf[*fuEvent]("type", Arm(kind("item"), "item"), Arm(kind("again"), "item"))
	want := FieldUnion{
		Type:          reflect.TypeFor[*fuEvent](),
		Discriminator: "type",
		Arms:          []FieldArm{{Value: "item", Field: "item"}, {Value: "again", Field: "item"}},
	}
	if !reflect.DeepEqual(u, want) {
		t.Fatalf("two arms sharing a field: got %+v, want %+v", u, want)
	}
}

// A literal bypasses FieldUnionOf; Schema repeats its checks as an error.
func TestFieldUnionSchemaRechecksLiteral(t *testing.T) {
	u := FieldUnion{Type: reflect.TypeFor[fuEvent](), Discriminator: "type", Arms: []FieldArm{{"item", "item"}}}
	_, err := u.Schema(fixedReflector{top: fuDefaultTop()}, NewComponents())
	if want := "apidoc: FieldUnion[fuEvent]: need at least 2 arms, got 1"; err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
}

func TestFieldUnionSchemaErrors(t *testing.T) {
	str := newScalar("string")
	strictTop := func() *IRNode {
		n := fuDefaultTop()
		n.AdditionalProperties = false
		return n
	}
	withProp := func(name string, s *IRNode) *IRNode {
		n := fuDefaultTop()
		n.Props[0] = Prop{Name: name, Schema: s, Required: true}
		return n
	}
	combinator := newAnyOf(newScalar("string"), newScalar("integer"))
	opaque, err := newOpaque([]byte(`{"type":"string"}`))
	if err != nil {
		t.Fatal(err)
	}
	refToRef := NewComponents()
	refToRef.Add("EventKind", RefTo("OtherKind"))

	for _, tc := range []struct {
		name string
		u    FieldUnion
		r    Reflector
		c    *Components
		want string
	}{
		{"nil components", fuUnion(), fixedReflector{top: fuDefaultTop()}, nil,
			"apidoc: FieldUnion.Schema: nil Components"},
		{"nil components before declaration", FieldUnion{Type: reflect.TypeFor[int]()}, fixedReflector{top: fuDefaultTop()}, nil,
			"apidoc: FieldUnion.Schema: nil Components"},
		{"declaration", FieldUnion{Type: reflect.TypeFor[int](), Discriminator: "type", Arms: []FieldArm{{"a", "a"}, {"b", "b"}}},
			fixedReflector{top: fuDefaultTop()}, NewComponents(),
			"apidoc: FieldUnion[int]: type int is not a named struct"},
		{"reflector error", fuUnion(), fixedReflector{err: errors.New("boom")}, NewComponents(),
			"apidoc: FieldUnion[fuEvent]: boom"},
		{"no top", fuUnion(), fixedReflector{}, NewComponents(),
			"apidoc: FieldUnion[fuEvent]: reflector emitted no top component"},
		{"top not an object", fuUnion(), fixedReflector{top: str}, NewComponents(),
			"apidoc: FieldUnion[fuEvent]: fuEvent reflects to a scalar, not an object"},
		{"own keyword before discriminator", fuUnion(), fixedReflector{top: func() *IRNode {
			n := strictTop()
			n.Props[0].Schema = newScalar("integer")
			return n
		}()}, NewComponents(),
			"apidoc: FieldUnion[fuEvent]: fuEvent's own keyword(s) additionalProperties cannot be distributed over the arms"},
		{"no discriminator property", fuUnion(), fixedReflector{top: withProp("kind", str)}, NewComponents(),
			`apidoc: FieldUnion[fuEvent]: discriminator "type" is not a property of fuEvent (have kind, rev, item, note)`},
		{"integer discriminator", fuUnion(), fixedReflector{top: withProp("type", newScalar("integer", "null"))}, NewComponents(),
			`apidoc: FieldUnion[fuEvent]: discriminator "type" is not a string property (got scalar integer)`},
		{"opaque discriminator", fuUnion(), fixedReflector{top: withProp("type", opaque)}, NewComponents(),
			`apidoc: FieldUnion[fuEvent]: discriminator "type" is not a string property (got opaque)`},
		{"object discriminator", fuUnion(), fixedReflector{top: withProp("type", newObject(nil))}, NewComponents(),
			`apidoc: FieldUnion[fuEvent]: discriminator "type" is not a string property (got object)`},
		{"combinator discriminator", fuUnion(), fixedReflector{top: withProp("type", combinator)}, NewComponents(),
			`apidoc: FieldUnion[fuEvent]: discriminator "type" is not a string property (got combinator)`},
		{"ref to ref", fuUnion(), fixedReflector{top: withProp("type", newRef("EventKind"))}, refToRef,
			`apidoc: FieldUnion[fuEvent]: discriminator "type" is not a string property (got ref)`},
		{"ref not held", fuUnion(), fixedReflector{top: withProp("type", newRef("EventKind"))}, NewComponents(),
			`apidoc: FieldUnion[fuEvent]: discriminator "type" refers to component "EventKind", which c does not hold; register it before calling Schema`},
		{"discriminator before arm fields", fuUnion(Arm("item", "missing"), Arm("note", "note")),
			fixedReflector{top: withProp("type", newScalar("integer"))}, NewComponents(),
			`apidoc: FieldUnion[fuEvent]: discriminator "type" is not a string property (got scalar integer)`},
		{"value not in enum", fuUnion(Arm("item", "item"), Arm("bogus", "note")),
			fixedReflector{top: withProp("type", newEnum("string", false, "item", "note"))}, NewComponents(),
			`apidoc: FieldUnion[fuEvent]: arm "bogus": value is not in the discriminator's enum [item note]`},
		{"arm field missing, first in declaration order", fuUnion(Arm("item", "item"), Arm("note", "comment"), Arm("other", "other")),
			fixedReflector{top: fuDefaultTop()}, NewComponents(),
			`apidoc: FieldUnion[fuEvent]: arm "note": field "comment" is not a property of fuEvent (have type, rev, item, note)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.u.Schema(tc.r, tc.c)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("err = %v\nwant %q", err, tc.want)
			}
		})
	}
}

func TestFieldUnionArmShapes(t *testing.T) {
	t.Run("example arm", func(t *testing.T) {
		disc := newScalar("string")
		disc.Description = "kind"
		top := fuTop(disc, irNullableRef("fuItem"))
		c := NewComponents()
		s, err := fuUnion().Schema(fixedReflector{top: top, aux: fuItemAux()}, c)
		if err != nil {
			t.Fatal(err)
		}
		arms := s.IR().OneOf
		if len(arms) != 2 {
			t.Fatalf("oneOf arms = %d, want 2", len(arms))
		}
		want := `{"type":"object","properties":{"type":{"type":"string","const":"item","description":"kind"},"rev":{"type":"integer"},"item":{"$ref":"#/components/schemas/fuItem"}},"required":["type","item"]}`
		if got := irJSON(t, arms[0]); got != want {
			t.Fatalf("arm 0 =\n%s\nwant\n%s", got, want)
		}
		if _, ok := findProp(arms[1], "item"); ok {
			t.Fatal("the item arm's field leaked into the note arm")
		}
		note, ok := findProp(arms[1], "note")
		if !ok || !note.Required || irJSON(t, note.Schema) != `{"$ref":"#/components/schemas/fuNote"}` {
			t.Fatalf("note arm's field = %+v", note)
		}
		// Common properties share the reflected node.
		rev, _ := findProp(arms[1], "rev")
		if rev.Schema != top.Props[1].Schema || rev.Required {
			t.Fatalf("common property = %+v, want the reflected node, not required", rev)
		}
		for _, name := range []string{"fuItem", "fuNote"} {
			if _, ok := c.Get(name); !ok {
				t.Fatalf("auxiliary %q was not registered", name)
			}
		}
		if _, ok := c.Get("fuEvent"); ok {
			t.Fatal("the union's own type must not become a component")
		}
	})

	describedRef := irNullableRef("fuItem")
	describedRef.Description = "the item"
	nullableString := newScalar("string", "null")
	nullableEnum := newEnum("string", true, "a", "b")
	stringOrNullOrInt := newAnyOf(newScalar("string", "null"), newScalar("integer"))
	opaque, err := newOpaque([]byte(`{"type":"object","x-raw":true}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		field *IRNode
		want  string
	}{
		{"nullable ref", irNullableRef("fuItem"), `{"$ref":"#/components/schemas/fuItem"}`},
		{"nullable ref with description", describedRef, `{"$ref":"#/components/schemas/fuItem","description":"the item"}`},
		{"type array", nullableString, `{"type":"string"}`},
		{"nullable enum", nullableEnum, `{"type":"string","enum":["a","b"]}`},
		{"null inside an anyOf arm", stringOrNullOrInt, `{"anyOf":[{"type":"string"},{"type":"integer"}]}`},
		{"opaque", opaque, `{"type":"object","x-raw":true}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			top := fuTop(newScalar("string"), tc.field)
			top.Props[2].Required = false
			s, err := fuUnion().Schema(fixedReflector{top: top, aux: fuItemAux()}, NewComponents())
			if err != nil {
				t.Fatal(err)
			}
			p, ok := findProp(s.IR().OneOf[0], "item")
			if !ok || !p.Required {
				t.Fatalf("item in its arm = %+v, want required", p)
			}
			if got := irJSON(t, p.Schema); got != tc.want {
				t.Fatalf("item = %s, want %s", got, tc.want)
			}
		})
	}

	t.Run("required common property", func(t *testing.T) {
		top := fuDefaultTop()
		id := Prop{Name: "id", Schema: newScalar("string"), Required: true}
		top.Props = append([]Prop{id}, top.Props...)
		s, err := fuUnion().Schema(fixedReflector{top: top, aux: fuItemAux()}, NewComponents())
		if err != nil {
			t.Fatal(err)
		}
		for i, arm := range s.IR().OneOf {
			if p, ok := findProp(arm, "id"); !ok || !p.Required || p.Schema != id.Schema {
				t.Fatalf("arm %d id = %+v, want the reflected node, required", i, p)
			}
		}
	})

	t.Run("two arms share a field", func(t *testing.T) {
		u := fuUnion(Arm("item", "item"), Arm("again", "item"), Arm("note", "note"))
		s, err := u.Schema(fixedReflector{top: fuDefaultTop(), aux: fuItemAux()}, NewComponents())
		if err != nil {
			t.Fatal(err)
		}
		for i, arm := range s.IR().OneOf[:2] {
			if p, ok := findProp(arm, "item"); !ok || !p.Required {
				t.Fatalf("arm %d item = %+v, want required", i, p)
			}
			if _, ok := findProp(arm, "note"); ok {
				t.Fatalf("arm %d carries another arm's field", i)
			}
		}
	})

	t.Run("discriminator metadata", func(t *testing.T) {
		disc := newScalar("string", "null")
		disc.Title = "Kind"
		disc.Description = "kind"
		disc.Default = "item"
		disc.Examples = []any{"note"}
		if err := disc.SetExtension("x-kind", "k"); err != nil {
			t.Fatal(err)
		}
		s, err := fuUnion().Schema(fixedReflector{top: fuTop(disc, irNullableRef("fuItem")), aux: fuItemAux()}, NewComponents())
		if err != nil {
			t.Fatal(err)
		}
		p, _ := findProp(s.IR().OneOf[1], "type")
		want := `{"type":"string","const":"note","description":"kind","title":"Kind","x-kind":"k"}`
		if got := irJSON(t, p.Schema); got != want || !p.Required {
			t.Fatalf("discriminator = %s (required %v), want %s", got, p.Required, want)
		}
	})
}

func TestFieldUnionTopKeywords(t *testing.T) {
	t.Run("metadata moves to the oneOf", func(t *testing.T) {
		top := fuDefaultTop()
		top.Title = "Event"
		top.Description = "one event"
		top.Deprecated = true
		if err := top.SetExtension("x-links", map[string]any{"$ref": RefPrefix + "fuNote"}); err != nil {
			t.Fatal(err)
		}
		s, err := fuUnion().Schema(fixedReflector{top: top, aux: fuItemAux()}, NewComponents())
		if err != nil {
			t.Fatal(err)
		}
		w := s.IR()
		if w.Title != "Event" || w.Description != "one event" || !w.Deprecated ||
			!reflect.DeepEqual(w.Extensions, top.Extensions) || !reflect.DeepEqual(w.extRefs, []string{"fuNote"}) {
			t.Fatalf("wrapper = %+v", w)
		}
		if w.Extensions["x-other"] = true; top.Extensions["x-other"] != nil {
			t.Fatal("the wrapper shares the top's extension map")
		}
		for i, arm := range w.OneOf {
			if arm.Title != "" || arm.Description != "" || arm.Deprecated || arm.Extensions != nil {
				t.Fatalf("arm %d carries the top's metadata: %+v", i, arm)
			}
		}
	})

	minProps := 1
	for _, tc := range []struct {
		name string
		set  func(*IRNode)
		want string
	}{
		{"validating keywords", func(n *IRNode) { n.AdditionalProperties = false; n.MinProperties = &minProps },
			"apidoc: FieldUnion[fuEvent]: fuEvent's own keyword(s) additionalProperties, minProperties cannot be distributed over the arms"},
		{"default", func(n *IRNode) { n.Default = map[string]any{} },
			"apidoc: FieldUnion[fuEvent]: fuEvent's own keyword(s) default cannot be distributed over the arms"},
		{"readOnly", func(n *IRNode) { n.ReadOnly = true },
			"apidoc: FieldUnion[fuEvent]: fuEvent's own keyword(s) readOnly cannot be distributed over the arms"},
		{"examples", func(n *IRNode) { n.Examples = []any{map[string]any{}} },
			"apidoc: FieldUnion[fuEvent]: fuEvent's own keyword(s) examples cannot be distributed over the arms"},
		{"writeOnly", func(n *IRNode) { n.WriteOnly = true },
			"apidoc: FieldUnion[fuEvent]: fuEvent's own keyword(s) writeOnly cannot be distributed over the arms"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			top := fuDefaultTop()
			tc.set(top)
			_, err := fuUnion().Schema(fixedReflector{top: top}, NewComponents())
			if err == nil || err.Error() != tc.want {
				t.Fatalf("err = %v\nwant %q", err, tc.want)
			}
		})
	}
}

func TestFieldUnionDiscriminatorEnum(t *testing.T) {
	t.Run("value outside the enum", func(t *testing.T) {
		top := fuTop(newEnum("string", false, "item", "note"), irNullableRef("fuItem"))
		_, err := fuUnion(Arm("bogus", "item"), Arm("note", "note")).Schema(fixedReflector{top: top}, NewComponents())
		want := `apidoc: FieldUnion[fuEvent]: arm "bogus": value is not in the discriminator's enum [item note]`
		if err == nil || err.Error() != want {
			t.Fatalf("err = %v\nwant %q", err, want)
		}
	})

	// A type whose Enum() returns typed constants yields members of that
	// named type, not plain strings.
	t.Run("typed enum members", func(t *testing.T) {
		type fuKind string
		top := fuTop(&IRNode{Kind: KindEnum, Types: []string{"string"}, Enum: []any{fuKind("item"), fuKind("note")}}, irNullableRef("fuItem"))
		s, err := fuUnion().Schema(fixedReflector{top: top, aux: fuItemAux()}, NewComponents())
		if err != nil {
			t.Fatal(err)
		}
		p, _ := findProp(s.IR().OneOf[0], "type")
		if got, want := irJSON(t, p.Schema), `{"type":"string","const":"item"}`; got != want {
			t.Fatalf("discriminator = %s, want %s", got, want)
		}
		_, err = fuUnion(Arm("item", "item"), Arm("bogus", "note")).Schema(fixedReflector{top: top, aux: fuItemAux()}, NewComponents())
		if want := `apidoc: FieldUnion[fuEvent]: arm "bogus": value is not in the discriminator's enum [item note]`; err == nil || err.Error() != want {
			t.Fatalf("err = %v\nwant %q", err, want)
		}
	})

	refDisc := func() *IRNode {
		n := newRef("EventKind")
		n.Description = "kind"
		return n
	}

	t.Run("ref to a held StringEnum", func(t *testing.T) {
		c := NewComponents()
		c.Add("EventKind", StringEnum("item", "note").Set("description", "all kinds"))
		top := fuTop(refDisc(), irNullableRef("fuItem"))
		s, err := fuUnion().Schema(fixedReflector{top: top, aux: fuItemAux()}, c)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := findProp(s.IR().OneOf[0], "type")
		if got, want := irJSON(t, p.Schema), `{"type":"string","const":"item","description":"kind"}`; got != want {
			t.Fatalf("discriminator = %s, want %s", got, want)
		}
		_, err = fuUnion(Arm("item", "item"), Arm("bogus", "note")).Schema(fixedReflector{top: top, aux: fuItemAux()}, c)
		if want := `apidoc: FieldUnion[fuEvent]: arm "bogus": value is not in the discriminator's enum [item note]`; err == nil || err.Error() != want {
			t.Fatalf("err = %v\nwant %q", err, want)
		}
	})

	t.Run("ref not held", func(t *testing.T) {
		top := fuTop(refDisc(), irNullableRef("fuItem"))
		_, err := fuUnion().Schema(fixedReflector{top: top}, NewComponents())
		want := `apidoc: FieldUnion[fuEvent]: discriminator "type" refers to component "EventKind", which c does not hold; register it before calling Schema`
		if err == nil || err.Error() != want {
			t.Fatalf("err = %v\nwant %q", err, want)
		}
	})
}

// A binding for T itself is the usual state after the union is registered;
// Schema must still produce the arms, not a $ref to the binding.
func TestFieldUnionIgnoresBindingOfT(t *testing.T) {
	for _, name := range []string{"fuEvent", "Event"} {
		t.Run(name, func(t *testing.T) {
			c := NewComponents()
			c.Add(name, RefTo("fuItem"))
			c.RegisterType(reflect.TypeFor[fuEvent](), name)
			s, err := fuUnion().Schema(fixedReflector{top: fuDefaultTop(), aux: fuItemAux()}, c)
			if err != nil {
				t.Fatal(err)
			}
			w := s.IR()
			if w.Kind != KindCombinator || len(w.OneOf) != 2 {
				t.Fatalf("result = %s, want a oneOf of two objects", irJSON(t, w))
			}
			for i, arm := range w.OneOf {
				if arm.Kind != KindObject {
					t.Fatalf("arm %d = %s, want an object", i, irJSON(t, arm))
				}
			}
		})
	}
}

func TestFieldUnionClosedTopWithOptionalArmFields(t *testing.T) {
	open, err := fuUnion().Schema(fixedReflector{top: fuOptionalTop(), aux: fuItemAux()}, NewComponents())
	if err != nil {
		t.Fatal(err)
	}
	closedTop := fuOptionalTop()
	closedTop.AdditionalProperties = false
	closed, err := fuUnion().Schema(fixedReflector{top: closedTop, aux: fuItemAux()}, NewComponents())
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	openArms, closedArms := open.IR().OneOf, closed.IR().OneOf
	if len(closedArms) != len(openArms) {
		t.Fatalf("arms = %d, want %d", len(closedArms), len(openArms))
	}
	for i := range openArms {
		openArms[i].AdditionalProperties = false
		want, err := openArms[i].MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		got, err := closedArms[i].MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Errorf("arm %d\n got: %s\nwant: %s", i, got, want)
		}
	}
	if ap := closed.IR().AdditionalProperties; ap != nil {
		t.Fatalf("oneOf wrapper additionalProperties = %v, want none", ap)
	}
}

// A closed arm would reject the null Go writes for a required arm field of another arm.
func TestFieldUnionClosedTopWithRequiredArmFieldKeepsTheError(t *testing.T) {
	top := fuOptionalTop()
	for i := range top.Props {
		if top.Props[i].Name == "note" {
			top.Props[i].Required = true
		}
	}
	top.AdditionalProperties = false
	_, err := fuUnion().Schema(fixedReflector{top: top, aux: fuItemAux()}, NewComponents())
	const want = "apidoc: FieldUnion[fuEvent]: fuEvent's own keyword(s) additionalProperties cannot be distributed over the arms"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v\nwant %q", err, want)
	}
}

func fuClosedOptionalTop() *IRNode {
	top := fuOptionalTop()
	top.AdditionalProperties = false
	return top
}

func TestFieldUnionClosedTopWithStructValueArmField(t *testing.T) {
	u := FieldUnion{Type: reflect.TypeFor[fuValueEvent](), Discriminator: "type", Arms: []FieldArm{Arm("item", "item"), Arm("note", "note")}}
	_, err := u.Schema(fixedReflector{top: fuClosedOptionalTop(), aux: fuItemAux()}, NewComponents())
	const want = "apidoc: FieldUnion[fuValueEvent]: fuValueEvent's own keyword(s) additionalProperties cannot be distributed over the arms"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v\nwant %q", err, want)
	}
}

func TestFieldUnionClosedTopWithOmitzeroArmField(t *testing.T) {
	u := FieldUnion{Type: reflect.TypeFor[fuZeroEvent](), Discriminator: "type", Arms: []FieldArm{Arm("item", "item"), Arm("note", "note")}}
	s, err := u.Schema(fixedReflector{top: fuClosedOptionalTop(), aux: fuItemAux()}, NewComponents())
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	for i, arm := range s.IR().OneOf {
		if arm.AdditionalProperties != false {
			t.Fatalf("arm %d additionalProperties = %v, want false", i, arm.AdditionalProperties)
		}
	}
}

// A promoted arm field is not looked up through the embed, so it counts as one Go may write.
func TestFieldUnionClosedTopWithPromotedArmField(t *testing.T) {
	u := FieldUnion{Type: reflect.TypeFor[fuPromotedEvent](), Discriminator: "type", Arms: []FieldArm{Arm("item", "item"), Arm("note", "note")}}
	_, err := u.Schema(fixedReflector{top: fuClosedOptionalTop(), aux: fuItemAux()}, NewComponents())
	const want = "apidoc: FieldUnion[fuPromotedEvent]: fuPromotedEvent's own keyword(s) additionalProperties cannot be distributed over the arms"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v\nwant %q", err, want)
	}
}

func TestFieldUnionClosedTopWithNonEmptyArrayArmField(t *testing.T) {
	u := FieldUnion{Type: reflect.TypeFor[fuArrayEvent](), Discriminator: "type", Arms: []FieldArm{Arm("item", "item"), Arm("note", "note")}}
	_, err := u.Schema(fixedReflector{top: fuClosedOptionalTop(), aux: fuItemAux()}, NewComponents())
	const want = "apidoc: FieldUnion[fuArrayEvent]: fuArrayEvent's own keyword(s) additionalProperties cannot be distributed over the arms"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v\nwant %q", err, want)
	}
}

type fuGenEvent[T any] struct {
	Type string  `json:"type"`
	Rev  int64   `json:"rev,omitempty"`
	Item *T      `json:"item,omitempty"`
	Note *fuNote `json:"note,omitempty"`
}

// T is inlined, so a generic T's Go name must not reach the reflector as a
// component name.
func TestFieldUnionOverGenericType(t *testing.T) {
	r := validatingReflector{fixedReflector{top: fuDefaultTop(), aux: fuItemAux()}}
	plain, err := fuUnion().Schema(r, NewComponents())
	if err != nil {
		t.Fatal(err)
	}
	gen := FieldUnionOf[fuGenEvent[fuItem]]("type", Arm("item", "item"), Arm("note", "note"))
	got, err := gen.Schema(r, NewComponents())
	if err != nil {
		t.Fatal(err)
	}
	if g, w := irJSON(t, got.IR()), irJSON(t, plain.IR()); g != w {
		t.Fatalf("generic = %s\nwant      %s", g, w)
	}
}
