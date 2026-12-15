package reflector_test

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

type UnionItem struct {
	ID string `json:"id"`
}
type UnionStream struct {
	ID string `json:"id"`
}
type UnionComment struct {
	Body string `json:"body"`
}
type UnionEvent struct {
	Type    string        `json:"type"`
	Rev     int64         `json:"rev,omitempty"`
	Item    *UnionItem    `json:"item,omitempty"`
	Stream  *UnionStream  `json:"stream,omitempty"`
	Comment *UnionComment `json:"comment"` // VerdictNull: anyOf[$ref,null] in T, non-null in its arm
}

type UnionBatch struct {
	Events []UnionEvent `json:"events"`
}

type TaggedEvent struct {
	Type   string       `json:"type" component:"EventKind"`
	Item   *UnionItem   `json:"item,omitempty"`
	Stream *UnionStream `json:"stream,omitempty"`
}

type UnionBase struct {
	Type string `json:"type"`
}

type PromotedEvent struct {
	ID string `json:"id"`
	UnionBase
	Item   *UnionItem   `json:"item,omitempty"`
	Stream *UnionStream `json:"stream,omitempty"`
}

type TypedEventKind string

const (
	TypedKindItem   TypedEventKind = "item"
	TypedKindStream TypedEventKind = "stream"
)

func (TypedEventKind) Enum() []any { return []any{TypedKindItem, TypedKindStream} }

type TypedEvent struct {
	Type   TypedEventKind `json:"type"`
	Item   *UnionItem     `json:"item,omitempty"`
	Stream *UnionStream   `json:"stream,omitempty"`
}

const fieldUnionGolden = `{"oneOf":[{"type":"object","properties":{"type":{"type":"string","const":"item"},"rev":{"type":"integer","format":"int64"},"item":{"$ref":"#/components/schemas/UnionItem"}},"required":["type","item"]},{"type":"object","properties":{"type":{"type":"string","const":"stream"},"rev":{"type":"integer","format":"int64"},"stream":{"$ref":"#/components/schemas/UnionStream"}},"required":["type","stream"]},{"type":"object","properties":{"type":{"type":"string","const":"artifact_comment"},"rev":{"type":"integer","format":"int64"},"comment":{"$ref":"#/components/schemas/UnionComment"}},"required":["type","comment"]}]}`

func unionEventSchema(c *apidoc.Components) (apidoc.Schema, error) {
	return apidoc.FieldUnionOf[UnionEvent]("type",
		apidoc.Arm("item", "item"),
		apidoc.Arm("stream", "stream"),
		apidoc.Arm("artifact_comment", "comment")).
		Schema(&reflector.Reflector{}, c)
}

func componentNames(t *testing.T, c *apidoc.Components) []string {
	t.Helper()
	dst := map[string]any{}
	if err := c.Merge(dst); err != nil {
		t.Fatalf("Merge: %v", err)
	}
	return slices.Sorted(maps.Keys(dst))
}

func TestFieldUnionGoldenBytes(t *testing.T) {
	c := apidoc.NewComponents()
	s, err := unionEventSchema(c)
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	got, err := s.IR().MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	if string(got) != fieldUnionGolden {
		t.Fatalf("bytes differ\n got: %s\nwant: %s", got, fieldUnionGolden)
	}
	wantNames := []string{"UnionComment", "UnionItem", "UnionStream"}
	if names := componentNames(t, c); !slices.Equal(names, wantNames) {
		t.Fatalf("components = %v, want %v", names, wantNames)
	}

	s2, err := unionEventSchema(c)
	if err != nil {
		t.Fatalf("second Schema: %v", err)
	}
	got2, err := s2.IR().MarshalJSON()
	if err != nil {
		t.Fatalf("second MarshalJSON: %v", err)
	}
	if string(got2) != fieldUnionGolden {
		t.Fatalf("second call bytes differ\n got: %s", got2)
	}
	if names := componentNames(t, c); !slices.Equal(names, wantNames) {
		t.Fatalf("components after second call = %v, want %v", names, wantNames)
	}
}

// reflectBatch runs the consumer loop that registers reflected components the set does not already own.
func reflectBatch(c *apidoc.Components) (map[string]*apidoc.IRNode, error) {
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[UnionBatch]()}, c.TypeNames())
	if err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(out)) {
		if _, bound := c.TypeOf(name); bound {
			continue
		}
		if err := c.RegisterReflected(name, out[name], nil); err != nil {
			return out, err
		}
	}
	return out, nil
}

func eventsItems(t *testing.T, out map[string]*apidoc.IRNode) string {
	t.Helper()
	batch := out["UnionBatch"]
	if batch == nil {
		t.Fatalf("UnionBatch missing from reflected components")
	}
	for _, p := range batch.Props {
		if p.Name == "events" {
			b, err := p.Schema.Items.MarshalJSON()
			if err != nil {
				t.Fatalf("MarshalJSON: %v", err)
			}
			return string(b)
		}
	}
	t.Fatalf("UnionBatch has no events property")
	return ""
}

func TestFieldUnionBindingRoutesReferences(t *testing.T) {
	t.Run("bound", func(t *testing.T) {
		c := apidoc.NewComponents()
		s, err := unionEventSchema(c)
		if err != nil {
			t.Fatalf("Schema: %v", err)
		}
		c.Add("UnionEvent", s)
		c.RegisterType(reflect.TypeFor[UnionEvent](), "UnionEvent")
		out, err := reflectBatch(c)
		if err != nil {
			t.Fatalf("reflectBatch: %v", err)
		}
		if got, want := eventsItems(t, out), `{"$ref":"#/components/schemas/UnionEvent"}`; got != want {
			t.Fatalf("items = %s, want %s", got, want)
		}
		ev, ok := c.Get("UnionEvent")
		if !ok || len(ev.IR().OneOf) != 3 {
			t.Fatalf("UnionEvent is not the oneOf union: %v", ok)
		}
		if err := c.Verify(); err != nil {
			t.Fatalf("Verify: %v", err)
		}
	})

	t.Run("same name, not bound", func(t *testing.T) {
		c := apidoc.NewComponents()
		s, err := unionEventSchema(c)
		if err != nil {
			t.Fatalf("Schema: %v", err)
		}
		c.Add("UnionEvent", s)
		_, err = reflectBatch(c)
		const want = `component "UnionEvent" re-registered with a different schema`
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want containing %q", err, want)
		}
	})

	t.Run("other name, not bound", func(t *testing.T) {
		c := apidoc.NewComponents()
		s, err := unionEventSchema(c)
		if err != nil {
			t.Fatalf("Schema: %v", err)
		}
		c.Add("EventUnion", s)
		out, err := reflectBatch(c)
		if err != nil {
			t.Fatalf("reflectBatch: %v", err)
		}
		for _, name := range []string{"EventUnion", "UnionEvent"} {
			if _, ok := c.Get(name); !ok {
				t.Fatalf("component %q missing; have %v", name, componentNames(t, c))
			}
		}
		if got, want := eventsItems(t, out), `{"$ref":"#/components/schemas/UnionEvent"}`; got != want {
			t.Fatalf("items = %s, want %s", got, want)
		}
	})
}

func TestFieldUnionDiscriminatorWithComponentTag(t *testing.T) {
	union := apidoc.FieldUnionOf[TaggedEvent]("type", apidoc.Arm("item", "item"), apidoc.Arm("stream", "stream"))

	c := apidoc.NewComponents()
	c.Add("EventKind", apidoc.StringEnum("item", "stream"))
	s, err := union.Schema(&reflector.Reflector{}, c)
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	arms := s.IR().OneOf
	if len(arms) != 2 {
		t.Fatalf("arms = %d, want 2", len(arms))
	}
	for i, want := range []string{"item", "stream"} {
		if got := armProp(t, arms[i], "type").Const; got != want {
			t.Fatalf("arm %d const = %v, want %q", i, got, want)
		}
	}

	_, err = union.Schema(&reflector.Reflector{}, apidoc.NewComponents())
	const want = `refers to component "EventKind", which c does not hold; register it before calling Schema`
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want containing %q", err, want)
	}
}

// The reflector copies Enum() members verbatim, so the discriminator's enum
// holds TypedEventKind values while every arm value is a plain string.
func TestFieldUnionTypedEnumDiscriminator(t *testing.T) {
	s, err := apidoc.FieldUnionOf[TypedEvent]("type", apidoc.Arm(TypedKindItem, "item"), apidoc.Arm(TypedKindStream, "stream")).
		Schema(&reflector.Reflector{}, apidoc.NewComponents())
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	arms := s.IR().OneOf
	if len(arms) != 2 {
		t.Fatalf("arms = %d, want 2", len(arms))
	}
	for i, want := range []string{"item", "stream"} {
		if got := armProp(t, arms[i], "type").Const; got != want {
			t.Fatalf("arm %d const = %v, want %q", i, got, want)
		}
	}
}

func armProp(t *testing.T, arm *apidoc.IRNode, name string) *apidoc.IRNode {
	t.Helper()
	for _, p := range arm.Props {
		if p.Name == name {
			return p.Schema
		}
	}
	t.Fatalf("arm has no property %q", name)
	return nil
}

func TestFieldUnionPromotedDiscriminator(t *testing.T) {
	s, err := apidoc.FieldUnionOf[PromotedEvent]("type", apidoc.Arm("item", "item"), apidoc.Arm("stream", "stream")).
		Schema(&reflector.Reflector{}, apidoc.NewComponents())
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	arms := s.IR().OneOf
	if len(arms) != 2 {
		t.Fatalf("arms = %d, want 2", len(arms))
	}
	for i, field := range []string{"item", "stream"} {
		var names []string
		for _, p := range arms[i].Props {
			names = append(names, p.Name)
		}
		if want := []string{"id", "type", field}; !slices.Equal(names, want) {
			t.Fatalf("arm %d props = %v, want %v", i, names, want)
		}
		if got := armProp(t, arms[i], "type").Const; got != field {
			t.Fatalf("arm %d type const = %v, want %q", i, got, field)
		}
	}
}

func TestFieldUnionUnderCloseObjects(t *testing.T) {
	s, err := apidoc.FieldUnionOf[TypedEvent]("type", apidoc.Arm(TypedKindItem, "item"), apidoc.Arm(TypedKindStream, "stream")).
		Schema(&reflector.Reflector{CloseObjects: true}, apidoc.NewComponents())
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	got, err := s.IR().MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	const want = `{"oneOf":[{"type":"object","properties":{"type":{"type":"string","const":"item"},"item":{"$ref":"#/components/schemas/UnionItem"}},"required":["type","item"],"additionalProperties":false},{"type":"object","properties":{"type":{"type":"string","const":"stream"},"stream":{"$ref":"#/components/schemas/UnionStream"}},"required":["type","stream"],"additionalProperties":false}]}`
	if string(got) != want {
		t.Fatalf("bytes differ\n got: %s\nwant: %s", got, want)
	}
}

// UnionEvent's comment has no omitempty, so it is required in T and a closed arm cannot forbid it.
func TestFieldUnionUnderCloseObjectsWithRequiredArmField(t *testing.T) {
	_, err := apidoc.FieldUnionOf[UnionEvent]("type",
		apidoc.Arm("item", "item"),
		apidoc.Arm("stream", "stream"),
		apidoc.Arm("artifact_comment", "comment")).
		Schema(&reflector.Reflector{CloseObjects: true}, apidoc.NewComponents())
	const want = "apidoc: FieldUnion[UnionEvent]: UnionEvent's own keyword(s) additionalProperties cannot be distributed over the arms"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v\nwant %q", err, want)
	}
}

type RecEvent struct {
	Type     string     `json:"type"`
	Item     *UnionItem `json:"item,omitempty"`
	Note     *UnionItem `json:"note,omitempty"`
	Children []RecEvent `json:"children"`
}

type RecGenEvent[T any] struct {
	Type     string           `json:"type"`
	Item     *T               `json:"item,omitempty"`
	Note     *T               `json:"note,omitempty"`
	Children []RecGenEvent[T] `json:"children"`
}

func childrenItems(t *testing.T, s apidoc.Schema) string {
	t.Helper()
	b, err := armProp(t, s.IR().OneOf[0], "children").Items.MarshalJSON()
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	return string(b)
}

// A recursive T refers to itself under its Go name, the name the README flow
// then binds to the union.
func TestFieldUnionRecursiveSelfRef(t *testing.T) {
	c := apidoc.NewComponents()
	s, err := apidoc.FieldUnionOf[RecEvent]("type", apidoc.Arm("item", "item"), apidoc.Arm("note", "note")).
		Schema(&reflector.Reflector{}, c)
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	if got, want := childrenItems(t, s), `{"$ref":"#/components/schemas/RecEvent"}`; got != want {
		t.Fatalf("children.items = %s, want %s", got, want)
	}
	c.Add("RecEvent", s)
	c.RegisterType(reflect.TypeFor[RecEvent](), "RecEvent")
	if err := c.Verify(); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

// A recursive T whose Go name is not a component name refers to itself under
// its binding, and without one Schema refuses it.
func TestFieldUnionRecursiveGeneric(t *testing.T) {
	union := apidoc.FieldUnionOf[RecGenEvent[UnionItem]]("type", apidoc.Arm("item", "item"), apidoc.Arm("note", "note"))

	_, err := union.Schema(&reflector.Reflector{}, apidoc.NewComponents())
	const want = "apidoc: FieldUnion[RecGenEvent[github.com/qrotux/wireleaf/reflector_test.UnionItem]]: reflector_test.RecGenEvent[github.com/qrotux/wireleaf/reflector_test.UnionItem] refers to itself and its Go name is not a valid component name; bind it with Components.RegisterType first"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v\nwant %q", err, want)
	}

	c := apidoc.NewComponents()
	c.RegisterType(reflect.TypeFor[RecGenEvent[UnionItem]](), "Event")
	s, err := union.Schema(&reflector.Reflector{}, c)
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	if got, want := childrenItems(t, s), `{"$ref":"#/components/schemas/Event"}`; got != want {
		t.Fatalf("children.items = %s, want %s", got, want)
	}
	c.Add("Event", s)
	if err := c.Verify(); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}
