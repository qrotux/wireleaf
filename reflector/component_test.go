package reflector_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

type Inner struct {
	X int `json:"x"`
}

type Tags []string

type KindEnumed string

func (KindEnumed) Enum() []any { return []any{"a"} }

type compScalar struct {
	S string `json:"s" component:"MessageState" doc:"the state"`
	O string `json:"o,omitempty" component:"MessageState"`
}

type compNullable struct {
	P  *string `json:"p" component:"MessageState"`
	PD *string `json:"pd" component:"MessageState" doc:"d"`
}

type compSlice struct {
	L  []string  `json:"l" component:"TagKind" minItems:"1"`
	PL *[]string `json:"pl" component:"TagKind"`
	A  [2]string `json:"a" component:"TagKind"`
}

type compElemNull struct {
	LP []*string `json:"lp" component:"TagKind"`
}

type compMap struct {
	M  map[string]string  `json:"m" component:"V"`
	MP map[string]*string `json:"mp" component:"V"`
}

type compRaw struct {
	R  json.RawMessage  `json:"r" component:"DecisionInput"`
	PR *json.RawMessage `json:"pr" component:"DecisionInput"`
}

type compEmbedBase struct {
	E string `json:"e" component:"EK"`
}

type compPromoted struct {
	A string `json:"a"`
	compEmbedBase
	Z string `json:"z"`
}

type compTypeless struct {
	R []json.RawMessage          `json:"r" component:"Raw"`
	A []any                      `json:"a" component:"Raw"`
	M map[string]json.RawMessage `json:"m" component:"Raw"`
	// An interface element is null when nil, whatever the tag names.
	MA map[string]any `json:"ma" component:"Raw"`
}

// compIface's fields are interfaces, null when nil whatever the tag names.
type compIface struct {
	X  any `json:"x" component:"Payload"`
	XE any `json:"xe,omitempty" component:"Payload"`
	XZ any `json:"xz,omitzero" component:"Payload"`
}

func reflectComp(t *testing.T, holder any) map[string]*apidoc.IRNode {
	t.Helper()
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeOf(holder)}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	return out
}

type compPropWant struct {
	prop     string
	want     string
	required bool
}

func checkCompProps(t *testing.T, out map[string]*apidoc.IRNode, comp string, rows []compPropWant) {
	t.Helper()
	for _, r := range rows {
		if got := propJSON(t, out, comp, r.prop); got != r.want {
			t.Errorf("%s.%s:\n got  %s\n want %s", comp, r.prop, got, r.want)
		}
		if p, _ := propOf(out[comp], r.prop); p.Required != r.required {
			t.Errorf("%s.%s: required = %v, want %v", comp, r.prop, p.Required, r.required)
		}
	}
}

func TestComponentTagScalar(t *testing.T) {
	checkCompProps(t, reflectComp(t, compScalar{}), "compScalar", []compPropWant{
		{"s", `{"$ref":"#/components/schemas/MessageState","description":"the state"}`, true},
		{"o", `{"$ref":"#/components/schemas/MessageState"}`, false},
	})
}

func TestComponentTagNullable(t *testing.T) {
	checkCompProps(t, reflectComp(t, compNullable{}), "compNullable", []compPropWant{
		{"p", `{"anyOf":[{"$ref":"#/components/schemas/MessageState"},{"type":"null","enum":[null]}]}`, true},
		{"pd", `{"anyOf":[{"$ref":"#/components/schemas/MessageState"},{"type":"null","enum":[null]}],"description":"d"}`, true},
	})
}

func TestComponentTagSliceElement(t *testing.T) {
	out := reflectComp(t, compSlice{})
	checkCompProps(t, out, "compSlice", []compPropWant{
		{"l", `{"type":["array","null"],"minItems":1,"items":{"$ref":"#/components/schemas/TagKind"}}`, true},
		{"pl", `{"type":["array","null"],"items":{"$ref":"#/components/schemas/TagKind"}}`, true},
	})
	// A fixed-size array reflects to the same items shape as a slice; the
	// array-level keywords are whatever the reflector emits for it.
	var a map[string]json.RawMessage
	if err := json.Unmarshal([]byte(propJSON(t, out, "compSlice", "a")), &a); err != nil {
		t.Fatal(err)
	}
	if got, want := string(a["items"]), `{"$ref":"#/components/schemas/TagKind"}`; got != want {
		t.Errorf("compSlice.a items:\n got  %s\n want %s", got, want)
	}
}

func TestComponentTagElementNullability(t *testing.T) {
	checkCompProps(t, reflectComp(t, compElemNull{}), "compElemNull", []compPropWant{
		{"lp", `{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/TagKind"},{"type":"null","enum":[null]}]}}`, true},
	})
}

func TestComponentTagMapValue(t *testing.T) {
	checkCompProps(t, reflectComp(t, compMap{}), "compMap", []compPropWant{
		{"m", `{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/V"}}`, true},
		{"mp", `{"type":["object","null"],"additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/V"},{"type":"null","enum":[null]}]}}`, true},
	})
}

func TestComponentTagRawMessage(t *testing.T) {
	checkCompProps(t, reflectComp(t, compRaw{}), "compRaw", []compPropWant{
		{"r", `{"$ref":"#/components/schemas/DecisionInput"}`, true},
		{"pr", `{"anyOf":[{"$ref":"#/components/schemas/DecisionInput"},{"type":"null","enum":[null]}]}`, true},
	})
}

func TestComponentTagPromotedField(t *testing.T) {
	out := reflectComp(t, compPromoted{})
	if got, want := names(out["compPromoted"]), "properties: [a e z]"; got != want {
		t.Fatalf("property order = %s, want %s", got, want)
	}
	checkCompProps(t, out, "compPromoted", []compPropWant{
		{"e", `{"$ref":"#/components/schemas/EK"}`, true},
	})
}

// Typeless elements still get an items/additionalProperties schema (an empty
// one), so the tag replaces the element, not the container.
func TestComponentTagTypelessElements(t *testing.T) {
	checkCompProps(t, reflectComp(t, compTypeless{}), "compTypeless", []compPropWant{
		{"r", `{"type":["array","null"],"items":{"$ref":"#/components/schemas/Raw"}}`, true},
		{"a", `{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/Raw"},{"type":"null","enum":[null]}]}}`, true},
		{"ma", `{"type":["object","null"],"additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/Raw"},{"type":"null","enum":[null]}]}}`, true},
		{"m", `{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/Raw"}}`, true},
	})
}

func TestComponentTagInterfaceField(t *testing.T) {
	const null = `{"anyOf":[{"$ref":"#/components/schemas/Payload"},{"type":"null","enum":[null]}]}`
	checkCompProps(t, reflectComp(t, compIface{}), "compIface", []compPropWant{
		{"x", null, true},
		{"xe", null, false},
		{"xz", null, false},
	})
}

func TestComponentTagThroughReflect(t *testing.T) {
	props, _ := reflector.Reflect[compScalar]().Map()["properties"].(map[string]any)
	s, _ := props["s"].(map[string]any)
	if got, want := s["$ref"], "#/components/schemas/MessageState"; got != want {
		t.Fatalf("property s: $ref = %v, want %q (schema %v)", got, want, s)
	}
}

type compAnnotated struct {
	S  string    `json:"s" component:"X" doc:"d" title:"t" deprecated:"true" readOnly:"true" default:"z"`
	W  string    `json:"w" component:"X" writeOnly:"true" examples:"[\"a\",\"b\"]"`
	L  []string  `json:"l" component:"X" items.description:"e"`
	LP []*string `json:"lp" component:"X" items.description:"e"`
	P  *string   `json:"p" component:"X" doc:"d"`
}

func TestComponentTagKeepsAnnotations(t *testing.T) {
	out := reflectComp(t, compAnnotated{})
	n := out["compAnnotated"]
	prop := func(name string) *apidoc.IRNode {
		t.Helper()
		p, ok := propOf(n, name)
		if !ok {
			t.Fatalf("no property %q", name)
		}
		return p.Schema
	}

	s := prop("s")
	if s.Kind != apidoc.KindRef || s.Ref != "X" || s.Description != "d" || s.Title != "t" ||
		!s.Deprecated || !s.ReadOnly || s.Default != "z" {
		t.Errorf("s: want a $ref to X carrying every annotation, got %+v", s)
	}

	w := prop("w")
	if w.Kind != apidoc.KindRef || w.Ref != "X" || !w.WriteOnly || !reflect.DeepEqual(w.Examples, []any{"a", "b"}) {
		t.Errorf("w: want a $ref to X carrying writeOnly and examples, got %+v", w)
	}

	l := prop("l").Items
	if l == nil || l.Kind != apidoc.KindRef || l.Ref != "X" || l.Description != "e" {
		t.Errorf("l: want items to be a $ref to X with description e, got %+v", l)
	}

	// A nullable target keeps its annotations on the anyOf wrapper, never on
	// the $ref arm.
	for _, c := range []struct {
		name string
		n    *apidoc.IRNode
		desc string
	}{
		{"lp items", prop("lp").Items, "e"},
		{"p", prop("p"), "d"},
	} {
		if c.n == nil || c.n.Kind != apidoc.KindCombinator || len(c.n.AnyOf) != 2 {
			t.Errorf("%s: want anyOf[$ref, null], got %+v", c.name, c.n)
			continue
		}
		if c.n.Description != c.desc || c.n.AnyOf[0].Ref != "X" || c.n.AnyOf[0].Description != "" {
			t.Errorf("%s: want description %q on the wrapper and a bare $ref to X, got %+v / %+v", c.name, c.desc, c.n, c.n.AnyOf[0])
		}
	}
}

type compTypo struct {
	S string `json:"s" component:"MesageState"`
}

func TestComponentTagUnknownNameReportedByVerify(t *testing.T) {
	out := reflectComp(t, compTypo{})
	c := apidoc.NewComponents()
	for name, n := range out {
		if err := c.RegisterReflected(name, n, nil); err != nil {
			t.Fatalf("RegisterReflected(%s): %v", name, err)
		}
	}
	c.Add("MessageState", apidoc.StringEnum("queued"))
	err := c.Verify()
	if err == nil || err.Error() != "apidoc: 1 unresolved $ref(s): compTypo -> MesageState" {
		t.Fatalf("Verify = %v, want the misspelt component reported", err)
	}
}

// reflectErr reflects one holder and returns the error, failing when a
// component map comes back alongside it.
func reflectErr(t *testing.T, holder reflect.Type) error {
	t.Helper()
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{holder}, nil)
	if out != nil {
		t.Errorf("%v: want a nil component map alongside the error, got %d components", holder, len(out))
	}
	return err
}

func TestComponentTagConflicts(t *testing.T) {
	for _, c := range []struct {
		holder any
		keys   string
	}{
		{struct {
			F string `json:"f" component:"X" enum:"a"`
		}{}, "enum"},
		{struct {
			F string `json:"f" component:"X" format:"uuid"`
		}{}, "format"},
		{struct {
			F string `json:"f" component:"X" const:"a"`
		}{}, "const"},
		{struct {
			F string `json:"f" component:"X" pattern:"^a"`
		}{}, "pattern"},
		{struct {
			F string `json:"f" component:"X" minLength:"1"`
		}{}, "minLength"},
		{struct {
			F string `json:"f" component:"X" ref:"X"`
		}{}, "ref"},
		{struct {
			F []string `json:"f" component:"X" items.enum:"a"`
		}{}, "items.enum"},
		{struct {
			F []string `json:"f" component:"X" items.pattern:"^a"`
		}{}, "items.pattern"},
		{struct {
			F []string `json:"f" component:"X" items.ref:"X"`
		}{}, "items.ref"},
		{struct {
			F []string `json:"f" component:"X" enum:"a"`
		}{}, "enum"},
		{struct {
			F []string `json:"f" component:"X" ref:"X"`
		}{}, "ref"},
		{struct {
			F [][]string `json:"f" component:"X" items.items.pattern:"^a"`
		}{}, "items.items.pattern"},
		{struct {
			F [][]string `json:"f" component:"X" items.items.description:"d"`
		}{}, "items.items.description"},
		{struct {
			F map[string]string `json:"f" component:"X" additionalProperties.format:"uuid"`
		}{}, "additionalProperties.format"},
		{struct {
			F map[string][]string `json:"f" component:"X" additionalProperties.items.format:"uuid"`
		}{}, "additionalProperties.items.format"},
		{struct {
			F string `json:"f" component:"X" format:"uuid" pattern:"^a" enum:"a"`
		}{}, "enum, format, pattern"},
		// A scalar target has nothing below it, yet an address below it is still
		// a key the replacement would drop.
		{struct {
			F string `json:"f" component:"X" items.pattern:"^a"`
		}{}, "items.pattern"},
	} {
		ht := reflect.TypeOf(c.holder)
		want := "reflector: f: component tag cannot combine with " + c.keys + ": the $ref replaces the value they constrain"
		if err := reflectErr(t, ht); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v:\n got  %v\n want %s", ht, err, want)
		}
	}

	// A container keyword stays on the container the element sits in.
	if _, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeOf(struct {
		F []string `json:"f" component:"X" minItems:"1"`
	}{})}, nil); err != nil {
		t.Errorf("minItems on a tagged slice: %v", err)
	}
}

func TestComponentTagOnComponentValue(t *testing.T) {
	for _, c := range []struct {
		holder any
		name   string
	}{
		{struct {
			F Inner `json:"f" component:"X"`
		}{}, "Inner"},
		{struct {
			F *Inner `json:"f" component:"X"`
		}{}, "Inner"},
		{struct {
			F []Inner `json:"f" component:"X"`
		}{}, "Inner"},
		{struct {
			F map[string]Inner `json:"f" component:"X"`
		}{}, "Inner"},
		{struct {
			F Tags `json:"f" component:"X"`
		}{}, "Tags"},
		{struct {
			F KindEnumed `json:"f" component:"X"`
		}{}, "KindEnumed"},
		// The first $ref by sorted key: property "a" precedes "b".
		{struct {
			F struct {
				B Inner `json:"b"`
				A Tags  `json:"a"`
			} `json:"f" component:"X"`
		}{}, "Tags"},
	} {
		ht := reflect.TypeOf(c.holder)
		err := reflectErr(t, ht)
		want := `reflector: f: component tag on a value that reflects to component "` + c.name + `"; the tag replaces plain values only`
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v:\n got  %v\n want %s", ht, err, want)
			continue
		}
		if strings.Contains(err.Error(), "wireleaf:") {
			t.Errorf("%v: an internal definition name leaks into %v", ht, err)
		}
	}
}

// TestComponentTagOnDataRef pins that a "$ref" object inside data, here a
// default, is a value: the tag still replaces the plain value it sits on.
func TestComponentTagOnDataRef(t *testing.T) {
	type holder struct {
		F any `json:"f" component:"X" default:"{\"$ref\":\"nope\"}"`
	}
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[holder]()}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	if got, want := propJSON(t, out, "holder", "f"), `{"anyOf":[{"$ref":"#/components/schemas/X"},{"type":"null","enum":[null]}],"default":{"$ref":"nope"}}`; got != want {
		t.Errorf("f:\n got  %s\n want %s", got, want)
	}
}

type compFlatEmbed struct {
	compEmbedBase `component:"X"`
}

type compMidEmbed struct {
	compFlatEmbed
}

type compOuterEmbed struct {
	compMidEmbed
}

func TestComponentTagOnFlattenedEmbed(t *testing.T) {
	for _, c := range []struct {
		holder any
		want   string
	}{
		{compFlatEmbed{}, "reflector: compFlatEmbed.compEmbedBase: component tag on an embedded struct that is flattened; tag its fields instead"},
		{compOuterEmbed{}, "reflector: compOuterEmbed.compMidEmbed.compFlatEmbed.compEmbedBase: component tag on an embedded struct that is flattened; tag its fields instead"},
	} {
		ht := reflect.TypeOf(c.holder)
		if err := reflectErr(t, ht); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v:\n got  %v\n want %s", ht, err, c.want)
		}
	}
}

func TestComponentTagInvalidName(t *testing.T) {
	for _, c := range []struct {
		holder any
		name   string
	}{
		{struct {
			F string `json:"f" component:""`
		}{}, ""},
		{struct {
			F string `json:"f" component:"#/components/schemas/X"`
		}{}, "#/components/schemas/X"},
		{struct {
			F string `json:"f" component:"a b"`
		}{}, "a b"},
	} {
		ht := reflect.TypeOf(c.holder)
		want := "reflector: f: component tag: apidoc: invalid component name " + strconv.Quote(c.name) + ": want ^[a-zA-Z0-9._-]+$"
		if err := reflectErr(t, ht); err == nil || !strings.Contains(err.Error(), want) || !errors.Is(err, apidoc.ErrInvalidComponentName) {
			t.Errorf("%v:\n got  %v\n want %s wrapping apidoc.ErrInvalidComponentName", ht, err, want)
		}
	}
}

// Every scalar key of the tag dialect is either a keyword the component tag's
// $ref would drop or an annotation that moves onto the $ref; a key added to
// the dialect fails this test until it joins one of the two sets.
func TestComponentTagConflictListCoversEngineTags(t *testing.T) {
	for _, k := range reflector.DialectKeys() {
		if !reflector.ComponentConflictKeys[k] && !reflector.ComponentMetaKeys[k] {
			t.Errorf("dialect key %q is in neither the conflict nor the annotation set", k)
		}
	}
}
