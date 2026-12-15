package reflector_test

import (
	"encoding/json"
	"maps"
	"net/netip"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/apidoc/reflectortest"
	"github.com/qrotux/wireleaf/reflector"
	"github.com/qrotux/wireleaf/reflector/internal/collide"
)

// TestReflectorContract is the executable specification: the full reflector
// contract suite, run against the canonical reflector.
func TestReflectorContract(t *testing.T) {
	reflectortest.Run(t, &reflector.Reflector{})
}

// TestCustomNullabilityPolicyHonored pins that the policy alone decides
// nullability: a policy that force-nulls everything makes every field
// nullable and required.
func TestCustomNullabilityPolicyHonored(t *testing.T) {
	r := &reflector.Reflector{Nullability: func(reflect.StructField) apidoc.Verdict {
		return apidoc.VerdictNull
	}}
	got, err := r.ReflectComponents([]reflect.Type{reflect.TypeOf(reflectortest.Nullability{})}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	top := got["Nullability"]
	if top == nil {
		t.Fatalf("no Nullability component: %v", got)
	}
	for _, p := range top.Props {
		if !p.Required {
			t.Errorf("property %q: want required under a force-null policy", p.Name)
		}
		if !admitsNull(p.Schema) {
			t.Errorf("property %q: want nullable under a force-null policy, got %+v", p.Name, p.Schema)
		}
	}
}

func admitsNull(n *apidoc.IRNode) bool {
	if n == nil {
		return false
	}
	for _, t := range n.Types {
		if t == "null" {
			return true
		}
	}
	for _, a := range n.AnyOf {
		if admitsNull(a) {
			return true
		}
	}
	return false
}

// TestReflectHelpers pins the one-type helpers.
func TestReflectHelpers(t *testing.T) {
	s := reflector.Reflect[reflectortest.AuxCollect]()
	m := s.Map()
	if m["type"] != "object" {
		t.Fatalf("Reflect: want an object schema, got %v", m)
	}
	props, _ := m["properties"].(map[string]any)
	if props == nil {
		t.Fatalf("Reflect: no properties in %v", m)
	}
	one, _ := props["one"].(map[string]any)
	ref, _ := one["$ref"].(string)
	if !strings.HasSuffix(ref, "AuxInner") {
		t.Errorf("Reflect: property \"one\" must be a $ref to AuxInner, got %v", one)
	}
	when, _ := props["when"].(map[string]any)
	if when["format"] != "date-time" {
		t.Errorf("Reflect: property \"when\" must be a date-time string, got %v", when)
	}

	// ReflectType agrees with Reflect for the same type.
	a, _ := json.Marshal(reflector.ReflectType(reflect.TypeOf(reflectortest.AuxCollect{})).Map())
	b, _ := json.Marshal(m)
	if string(a) != string(b) {
		t.Errorf("ReflectType disagrees with Reflect:\n%s\n%s", a, b)
	}
}

// ---------------------------------------------------------------------------
// conversion errors are never swallowed
// ---------------------------------------------------------------------------

// NotExotic exposes a hand-written schema whose "not" arm carries a keyword the
// IR does not model. The arm must be CONVERTED (not dropped), so the violation
// surfaces as an error naming the keyword.
type NotExotic struct{}

// JSONSchemaBytes implements swaggest's raw-schema exposer.
func (NotExotic) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"object","not":{"patternProperties":{"^x":{"type":"string"}}}}`), nil
}

type notHolder struct {
	Weird NotExotic `json:"weird"`
}

func TestExoticaInsideNotIsAnError(t *testing.T) {
	r := &reflector.Reflector{}
	_, err := r.ReflectComponents([]reflect.Type{reflect.TypeOf(notHolder{})}, nil)
	if err == nil {
		t.Fatalf("want a conversion error for an exotic keyword inside \"not\"")
	}
	if !strings.Contains(err.Error(), "patternProperties") {
		t.Errorf("error must name the offending keyword, got: %v", err)
	}
}

// ---------------------------------------------------------------------------
// typeless schemas fold into one Opaque fragment
// ---------------------------------------------------------------------------

// typelessHolder carries the three typeless shapes: annotated "anything",
// annotated raw JSON, and a bare "anything".
type typelessHolder struct {
	Data any             `json:"data" description:"free form"`
	Raw  json.RawMessage `json:"raw" title:"payload"`
	Bare any             `json:"bare"`
}

func TestTypelessSchemasFoldIntoOpaque(t *testing.T) {
	got, err := (&reflector.Reflector{}).ReflectComponents(
		[]reflect.Type{reflect.TypeOf(typelessHolder{})}, nil)
	if err != nil {
		t.Fatalf("an annotated typeless field must convert, not fail: %v", err)
	}
	top := got["typelessHolder"]
	if top == nil {
		t.Fatalf("no typelessHolder component: %v", got)
	}
	if err := apidoc.ValidateComponent("typelessHolder", top); err != nil {
		t.Errorf("ValidateComponent: %v", err)
	}
	for _, tc := range []struct{ prop, want string }{
		{"data", `"description":"free form"`},
		{"raw", `"title":"payload"`},
		{"bare", `{}`},
	} {
		p, ok := propOf(top, tc.prop)
		if !ok {
			t.Errorf("no property %q", tc.prop)
			continue
		}
		if p.Schema.Kind != apidoc.KindOpaque {
			t.Errorf("property %q: want a KindOpaque node, got kind %v", tc.prop, p.Schema.Kind)
			continue
		}
		if !strings.Contains(string(p.Schema.Opaque), tc.want) {
			t.Errorf("property %q: Opaque bytes %s must carry %s", tc.prop, p.Schema.Opaque, tc.want)
		}
	}
	// Byte-identical between runs: the fragment is re-marshalled from a map, so
	// its keys are sorted rather than map-ordered.
	again, err := (&reflector.Reflector{}).ReflectComponents(
		[]reflect.Type{reflect.TypeOf(typelessHolder{})}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	if !reflect.DeepEqual(top, again["typelessHolder"]) {
		t.Errorf("the opaque fragment is not deterministic between two calls")
	}
}

// RefInNot exposes a TYPELESS schema that reaches a component from inside the
// fragment. The fold must rewrite swaggest's definitions location into the
// document's component location, and the ref must stay visible to components
// assembly's dangling-ref check.
type RefInNot struct{}

// JSONSchemaBytes implements swaggest's raw-schema exposer.
func (RefInNot) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"not":{"$ref":"#/definitions/Foo"}}`), nil
}

type refInNotHolder struct {
	Held RefInNot `json:"held"`
}

func TestFoldedOpaqueRefIsRewrittenAndVisible(t *testing.T) {
	got, err := (&reflector.Reflector{}).ReflectComponents(
		[]reflect.Type{reflect.TypeOf(refInNotHolder{})}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	n := got["RefInNot"]
	if n == nil || n.Kind != apidoc.KindOpaque {
		t.Fatalf("want an opaque RefInNot component, got %+v", got)
	}
	body := string(n.Opaque)
	if strings.Contains(body, "#/definitions/") {
		t.Errorf("the folded fragment kept swaggest's definitions location: %s", body)
	}
	if !strings.Contains(body, `"$ref":"`+apidoc.RefPrefix+`Foo"`) {
		t.Errorf("the folded fragment must reference %sFoo, got %s", apidoc.RefPrefix, body)
	}
	// The rewritten ref is the form components assembly scans for: registering
	// the fragment and verifying must report Foo as unresolved.
	frag, err := apidoc.OpaqueFragment(n.Opaque)
	if err != nil {
		t.Fatalf("OpaqueFragment: %v", err)
	}
	c := apidoc.NewComponents()
	c.Add("RefInNot", frag)
	err = c.Verify()
	if err == nil || !strings.Contains(err.Error(), "RefInNot -> Foo") {
		t.Errorf("Verify must report the dangling ref inside the opaque fragment, got: %v", err)
	}
}

// XLinked exposes an "x-" extension whose value carries a $ref.
type XLinked struct{}

// JSONSchemaBytes implements swaggest's raw-schema exposer.
func (XLinked) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"object","x-links":{"$ref":"#/definitions/Bar"}}`), nil
}

type xLinkedHolder struct {
	Held XLinked `json:"held"`
}

func TestExtensionRefIsRewrittenAndVisible(t *testing.T) {
	got, err := (&reflector.Reflector{}).ReflectComponents(
		[]reflect.Type{reflect.TypeOf(xLinkedHolder{})}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	n := got["XLinked"]
	if n == nil {
		t.Fatalf("no XLinked component: %v", got)
	}
	link, _ := n.Extensions["x-links"].(map[string]any)
	if link == nil || link["$ref"] != apidoc.RefPrefix+"Bar" {
		t.Fatalf("x-links must carry the rewritten ref, got %v", n.Extensions)
	}
	// Registering the component makes the extension's ref visible to Verify.
	raw, err := json.Marshal(n)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	c := apidoc.NewComponents()
	c.Add("XLinked", apidoc.RawFragment(m))
	err = c.Verify()
	if err == nil || !strings.Contains(err.Error(), "XLinked -> Bar") {
		t.Errorf("Verify must report the dangling ref inside the extension, got: %v", err)
	}
}

func propOf(n *apidoc.IRNode, name string) (apidoc.Prop, bool) {
	for _, p := range n.Props {
		if p.Name == name {
			return p, true
		}
	}
	return apidoc.Prop{}, false
}

// ---------------------------------------------------------------------------
// component-name collisions
// ---------------------------------------------------------------------------

// Dup collides by name with collide.Dup.
type Dup struct {
	A string `json:"a"`
}

func TestComponentNameCollisionIsAnError(t *testing.T) {
	local, other := reflect.TypeOf(Dup{}), reflect.TypeOf(collide.Dup{})
	for _, order := range [][]reflect.Type{{local, other}, {other, local}} {
		_, err := (&reflector.Reflector{}).ReflectComponents(order, nil)
		if err == nil {
			t.Fatalf("%v: want an error: one component name cannot stand for two types", order)
		}
		if !strings.Contains(err.Error(), `component name "Dup" claimed by both`) {
			t.Errorf("%v: error must name the collision, got: %v", order, err)
		}
	}
}

func TestOverrideCollisionIsAnError(t *testing.T) {
	ov := map[reflect.Type]string{reflect.TypeOf(reflectortest.SharedAux{}): "NamingTopB"}
	_, err := (&reflector.Reflector{}).ReflectComponents(
		[]reflect.Type{reflect.TypeOf(reflectortest.NamingTopB{})}, ov)
	if err == nil || !strings.Contains(err.Error(), "claimed by both") {
		t.Fatalf("an override colliding with a Go type name must be an error, got: %v", err)
	}
}

// the golden pins the output of calls that claim no colliding name; a naming change must leave these bytes intact.
func TestNamingChangeIsMonotonic(t *testing.T) {
	want, err := os.ReadFile("testdata/naming_monotonic.golden")
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if got := renderNamingCases(t); got != string(want) {
		t.Errorf("naming output drifted from the golden:\n got: %s\nwant: %s", got, want)
	}
}

func renderNamingCases(t *testing.T) string {
	t.Helper()
	typesOf := func(vs ...any) []reflect.Type {
		out := make([]reflect.Type, len(vs))
		for i, v := range vs {
			out[i] = reflect.TypeOf(v)
		}
		return out
	}
	var lines []string
	for _, tc := range []struct {
		name      string
		types     []reflect.Type
		overrides map[reflect.Type]string
	}{
		{"fixtures", reflectortest.FixtureTypes(), nil},
		{"fixtures-override", reflectortest.FixtureTypes(), map[reflect.Type]string{reflect.TypeOf(reflectortest.NamingTopA{}): reflectortest.NamingOverrideName}},
		{"doc", typesOf(docTagHolder{}), nil},
		{"typeless", typesOf(typelessHolder{}, refInNotHolder{}, xLinkedHolder{}), nil},
		{"shadow", typesOf(ShadowOuter{}, ShadowTie{}), nil},
		{"parity", typesOf(bytesParityFixture{}), nil},
		{"dup-local", typesOf(Dup{}), nil},
		{"dup-other", typesOf(collide.Dup{}), nil},
	} {
		out, err := (&reflector.Reflector{}).ReflectComponents(tc.types, tc.overrides)
		if err != nil {
			t.Fatalf("%s: ReflectComponents: %v", tc.name, err)
		}
		for _, name := range slices.Sorted(maps.Keys(out)) {
			b, err := out[name].MarshalJSON()
			if err != nil {
				t.Fatalf("%s/%s: marshal: %v", tc.name, name, err)
			}
			lines = append(lines, tc.name+"/"+name+"="+string(b))
		}
	}
	return strings.Join(lines, "\n")
}

// State, Status, Label and Labels share their names with collide's types.
type State string

type Status struct {
	X int `json:"x"`
}

type Label string

type Labels []string

type stateHolder struct {
	A State         `json:"a"`
	B collide.State `json:"b"`
}

type labelHolder struct {
	S Label         `json:"s"`
	T collide.Label `json:"t"`
}

type labelHolderRev struct {
	T collide.Label `json:"t"`
	S Label         `json:"s"`
}

type labelsHolder struct {
	A Labels         `json:"a"`
	B collide.Labels `json:"b"`
}

type labelsHolderRev struct {
	B collide.Labels `json:"b"`
	A Labels         `json:"a"`
}

type statusHolder struct {
	A collide.Status `json:"a"`
	B Status         `json:"b"`
}

type statusScalarHolder struct {
	A collide.Status `json:"a"`
}

func propJSON(t *testing.T, out map[string]*apidoc.IRNode, comp, prop string) string {
	t.Helper()
	n := out[comp]
	if n == nil {
		t.Fatalf("no %s component: %v", comp, out)
	}
	p, ok := propOf(n, prop)
	if !ok {
		t.Fatalf("%s: no property %q (%s)", comp, prop, names(n))
	}
	b, err := p.Schema.MarshalJSON()
	if err != nil {
		t.Fatalf("%s.%s: marshal: %v", comp, prop, err)
	}
	return string(b)
}

func TestInlinedNamedScalarsClaimNoName(t *testing.T) {
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeOf(stateHolder{})}, nil)
	if err != nil {
		t.Fatalf("two inlined scalars named State must not collide: %v", err)
	}
	for _, prop := range []string{"a", "b"} {
		if got := propJSON(t, out, "stateHolder", prop); got != `{"type":"string"}` {
			t.Errorf("property %q = %s, want {\"type\":\"string\"}", prop, got)
		}
	}
}

func TestInlinedScalarYieldsNameToDefinition(t *testing.T) {
	for _, holder := range []any{labelHolder{}, labelHolderRev{}} {
		ht := reflect.TypeOf(holder)
		out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{ht}, nil)
		if err != nil {
			t.Fatalf("%v: an inlined scalar must not claim the name of a definition: %v", ht, err)
		}
		if n := out["Label"]; n == nil || n.Kind != apidoc.KindObject {
			t.Errorf("%v: want Label to be the object component, got %+v", ht, n)
		}
		if _, ok := out["LabelType2"]; ok {
			t.Errorf("%v: the definition was renamed to LabelType2", ht)
		}
		if got := propJSON(t, out, ht.Name(), "s"); got != `{"type":"string"}` {
			t.Errorf("%v: property s = %s, want {\"type\":\"string\"}", ht, got)
		}
		if got := propJSON(t, out, ht.Name(), "t"); got != `{"$ref":"#/components/schemas/Label"}` {
			t.Errorf("%v: property t = %s, want a $ref to Label", ht, got)
		}
	}
}

func TestNamedContainersStillCollide(t *testing.T) {
	var errs []error
	for _, holder := range []any{labelsHolder{}, labelsHolderRev{}} {
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeOf(holder)}, nil)
		if err == nil || !strings.Contains(err.Error(), `component name "Labels" claimed by both`) {
			t.Fatalf("%T: two named slices called Labels must collide, got: %v", holder, err)
		}
		errs = append(errs, err)
	}
	if errs[0].Error() != errs[1].Error() {
		t.Errorf("the collision message depends on field order:\n%v\n%v", errs[0], errs[1])
	}
}

func TestOverriddenInlinedScalarClaimsName(t *testing.T) {
	types := []reflect.Type{reflect.TypeOf(statusHolder{})}
	ov := map[reflect.Type]string{reflect.TypeOf(collide.Status("")): "Status"}
	_, err := (&reflector.Reflector{}).ReflectComponents(types, ov)
	if err == nil || !strings.Contains(err.Error(), `"Status" claimed by both`) {
		t.Errorf("an overridden scalar must claim its name against a same-named definition, got: %v", err)
	}
	if _, err := (&reflector.Reflector{}).ReflectComponents(types, nil); err != nil {
		t.Errorf("without the override the inlined scalar claims no name: %v", err)
	}
}

func TestOverrideBoundScalarStaysInline(t *testing.T) {
	ov := map[reflect.Type]string{reflect.TypeOf(collide.Status("")): "Status"}
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeOf(statusScalarHolder{})}, ov)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	if got := propJSON(t, out, "statusScalarHolder", "a"); got != `{"type":"string"}` {
		t.Errorf("property a = %s, want {\"type\":\"string\"}", got)
	}
	if _, ok := out["Status"]; ok {
		t.Errorf("an overridden inlined scalar must not become a Status component")
	}
}

// ---------------------------------------------------------------------------
// shadowed embedded fields (encoding/json depth dominance)
// ---------------------------------------------------------------------------

// ShadowBase is embedded by both shadow fixtures. The colliding field is
// deliberately UNTAGGED: `go vet`'s structtag check rejects a literal json tag
// repeated across an embedding, and the dominance rule is about the json NAME,
// which an untagged exported field carries just as well.
type ShadowBase struct {
	Name string
	Only string `json:"only"`
}

// ShadowOuter re-declares "Name" at depth 0: encoding/json writes the OUTER
// field and drops the promoted one — exactly one property, no duplicate key.
type ShadowOuter struct {
	ShadowBase
	Name string
}

// TieA and TieB both promote "Name" at the same depth, neither tagged:
// encoding/json resolves nothing and drops the name entirely.
type TieA struct {
	Name string
}
type TieB struct {
	Name string
	Kept string `json:"kept"`
}
type ShadowTie struct {
	TieA
	TieB
}

func TestShadowedEmbeddedFieldIsNotDuplicated(t *testing.T) {
	got, err := (&reflector.Reflector{}).ReflectComponents(
		[]reflect.Type{reflect.TypeOf(ShadowOuter{}), reflect.TypeOf(ShadowTie{})}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	outer := got["ShadowOuter"]
	if outer == nil {
		t.Fatalf("no ShadowOuter component: %v", got)
	}
	if n := countProps(outer, "Name"); n != 1 {
		t.Errorf("ShadowOuter: property \"Name\" appears %d times, want exactly 1 (%s)", n, names(outer))
	}
	if countProps(outer, "only") != 1 {
		t.Errorf("ShadowOuter: the un-shadowed promoted property \"only\" is missing (%s)", names(outer))
	}

	tie := got["ShadowTie"]
	if tie == nil {
		t.Fatalf("no ShadowTie component: %v", got)
	}
	if n := countProps(tie, "Name"); n != 0 {
		t.Errorf("ShadowTie: an unresolvable tie must drop the name, got %d occurrences (%s)", n, names(tie))
	}
	if countProps(tie, "kept") != 1 {
		t.Errorf("ShadowTie: the untied property \"kept\" is missing (%s)", names(tie))
	}
}

func countProps(n *apidoc.IRNode, name string) int {
	c := 0
	for _, p := range n.Props {
		if p.Name == name {
			c++
		}
	}
	return c
}

func names(n *apidoc.IRNode) string {
	out := make([]string, 0, len(n.Props))
	for _, p := range n.Props {
		out = append(out, p.Name)
	}
	return "properties: [" + strings.Join(out, " ") + "]"
}

func TestReflectPanicsOnNonStruct(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Errorf("Reflect[int]: want a panic")
		}
	}()
	_ = reflector.Reflect[int]()
}

// ---------------------------------------------------------------------------
// BYTES parity
// ---------------------------------------------------------------------------

// bytesParityFixture is a real Go value that exercises every verdict the
// nullability policy can reach, in the wire shapes that actually differ:
//
//   - Plain       → always emitted, never null;
//   - Null        → a pointer WITHOUT omitempty: the key is emitted, as null
//     when the pointer is nil;
//   - Optional    → omitempty / omitzero: the key VANISHES at its zero value;
//   - OptionalNull → omitempty / omitzero on a **T: the key vanishes when the
//     outer pointer is nil and is null when only the inner one is.
//
// The point of the test below is that it does not ask the policy what the
// document should say and then check the document against the policy — that
// would be circular. It MARSHALS this value with encoding/json and validates
// the resulting BYTES against the reflected schema.
type bytesParityFixture struct {
	// Plain: present with any value.
	ID    string `json:"id"`
	Count int    `json:"count"`

	// Null: pointer, no omitempty — the key is always present, the value may
	// be null. Both states appear in the cases below.
	NilPtr *string `json:"nilPtr"`
	SetPtr *string `json:"setPtr"`
	NilAux *pAux   `json:"nilAux"`
	SetAux *pAux   `json:"setAux"`

	// Optional: absent at the zero value.
	OmitEmpty string `json:"omitEmpty,omitempty"`
	OmitZero  int    `json:"omitZero,omitzero"`

	// OptionalNull: absent or null. Both states appear in the first case.
	OptNull    **string `json:"optNull,omitempty"`
	OptNullAux **pAux   `json:"optNullAux,omitzero"`

	// Nested struct and slice, to prove the walk reaches composites. Tags stays
	// non-nil in every case: a NIL slice marshals to JSON null while the policy
	// verdicts an untagged slice field Plain, a known boundary of the policy
	// that this test does not pin (give the field omitempty, or emit an empty
	// slice, to stay inside the document).
	Aux  pAux     `json:"aux"`
	Tags []string `json:"tags"`
}

type pAux struct {
	Label string `json:"label"`
}

// TestReflectedSchemaAgreesWithMarshalledBytes pins that for a REAL value
// marshalled by encoding/json, the emitted bytes and the reflected component
// agree on
//
//   - every emitted key is a declared property (no key the document omits);
//   - every REQUIRED property is present in the bytes;
//   - a property emitted as JSON null is one the schema ADMITS null for;
//   - a key that is absent is one the schema does NOT require.
//
// It reads the schema out of the reflector's IR and the keys out of
// encoding/json's output. It never consults the nullability policy, so it
// cannot pass by agreeing with itself.
func TestReflectedSchemaAgreesWithMarshalledBytes(t *testing.T) {
	set := "v"
	setPtr, setAux := &set, &pAux{Label: "o"}
	for _, tc := range []struct {
		name  string
		value bytesParityFixture
	}{
		{
			// The interesting case: nil pointers (emitted as null) AND
			// omitempty/omitzero fields at their zero value (absent).
			name:  "nil pointers, zero optionals",
			value: bytesParityFixture{ID: "a", OptNullAux: new(*pAux), Aux: pAux{Label: "l"}, Tags: []string{}},
		},
		{
			name: "everything populated",
			value: bytesParityFixture{
				ID: "a", Count: 3,
				SetPtr: &set, SetAux: &pAux{Label: "s"},
				OmitEmpty: "x", OmitZero: 7,
				OptNull: &setPtr, OptNullAux: &setAux,
				Aux: pAux{Label: "l"}, Tags: []string{"t"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.value)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			// json.RawMessage keeps each value's BYTES, so "null" stays
			// distinguishable from a decoded nil interface.
			var body map[string]json.RawMessage
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}

			comps, err := (&reflector.Reflector{}).ReflectComponents(
				[]reflect.Type{reflect.TypeOf(tc.value)}, nil)
			if err != nil {
				t.Fatalf("ReflectComponents: %v", err)
			}
			top := comps["bytesParityFixture"]
			if top == nil {
				t.Fatalf("no component for the fixture: %v", comps)
			}

			declared := map[string]*apidoc.Prop{}
			for i := range top.Props {
				declared[top.Props[i].Name] = &top.Props[i]
			}

			// (1) every emitted key is declared.
			for key := range body {
				if _, ok := declared[key]; !ok {
					t.Errorf("marshalled bytes carry the key %q, which the schema does not declare (%s)", key, raw)
				}
			}
			for name, p := range declared {
				val, present := body[name]

				// (2) a required property must be present in the bytes — read
				//     the other way, an ABSENT key must have been declared
				//     optional.
				if p.Required && !present {
					t.Errorf("schema requires %q, but the marshalled bytes omit it: %s", name, raw)
				}
				// (3) a value emitted as JSON null must be admitted by the
				//     property's schema.
				if present && string(val) == "null" && !admitsNull(p.Schema) {
					t.Errorf("key %q is null in the bytes, but its schema does not admit null: %+v", name, p.Schema)
				}
				// (4) a NON-null present value must not be forced to null-only.
				if present && string(val) != "null" && isNullOnly(p.Schema) {
					t.Errorf("key %q carries %s, but its schema admits only null", name, val)
				}
			}
		})
	}
}

// isNullOnly reports whether n admits nothing but JSON null.
func isNullOnly(n *apidoc.IRNode) bool {
	return n != nil && len(n.Types) == 1 && n.Types[0] == "null"
}

type omitDoublePtrHolder struct {
	P **int  `json:"p,omitempty"`
	S **pAux `json:"s,omitzero"`
}

// TestOmittedDoublePointerIsOptionalAndNullable pins an omitempty or omitzero
// **T field as optional and nullable, a reference in the canonical
// anyOf[$ref, null] form, against the bytes encoding/json writes for it.
func TestOmittedDoublePointerIsOptionalAndNullable(t *testing.T) {
	comps, err := (&reflector.Reflector{}).ReflectComponents(
		[]reflect.Type{reflect.TypeOf(omitDoublePtrHolder{})}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	top := comps["omitDoublePtrHolder"]
	if top == nil {
		t.Fatalf("no component for the holder: %v", comps)
	}
	b, err := top.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"object","properties":{"p":{"type":["integer","null"]},"s":{"anyOf":[{"$ref":"#/components/schemas/pAux"},{"type":"null"}]}}}`
	if string(b) != want {
		t.Fatalf("got  %s\nwant %s", b, want)
	}

	for _, tc := range []struct {
		value omitDoublePtrHolder
		want  string
	}{
		{omitDoublePtrHolder{}, `{}`},
		{omitDoublePtrHolder{P: new(*int), S: new(*pAux)}, `{"p":null,"s":null}`},
	} {
		raw, err := json.Marshal(tc.value)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != tc.want {
			t.Fatalf("encoding/json wrote %s, want %s", raw, tc.want)
		}
	}
}

// omitDoublePtrDeclared declares its own schema: the policy still decides its
// properties' null and required-ness.
type omitDoublePtrDeclared struct {
	P **int `json:"p,omitempty"`
}

func (omitDoublePtrDeclared) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"object","properties":{"p":{"type":"integer"}}}`), nil
}

func TestDeclaredOmittedDoublePointerIsOptionalAndNullable(t *testing.T) {
	wantComponent(t, reflectComp(t, omitDoublePtrDeclared{}), "omitDoublePtrDeclared",
		`{"type":"object","properties":{"p":{"type":["integer","null"]}}}`)
}

type docTagHolder struct {
	A string `json:"a" doc:"from doc"`
	B string `json:"b" doc:"same" description:"same"`
	C string `json:"c" description:"only description"`
}

type docTagConflict struct {
	A string `json:"a" doc:"one" description:"two"`
}

func TestDocTagBecomesDescription(t *testing.T) {
	got, err := (&reflector.Reflector{}).ReflectComponents(
		[]reflect.Type{reflect.TypeOf(docTagHolder{})}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	want := map[string]string{"a": "from doc", "b": "same", "c": "only description"}
	if n := len(got["docTagHolder"].Props); n != len(want) {
		t.Fatalf("docTagHolder has %d props, want %d", n, len(want))
	}
	for _, p := range got["docTagHolder"].Props {
		if p.Schema.Description != want[p.Name] {
			t.Errorf("%s: description = %q, want %q", p.Name, p.Schema.Description, want[p.Name])
		}
	}
}

func TestDocTagDisagreementIsAnError(t *testing.T) {
	_, err := (&reflector.Reflector{}).ReflectComponents(
		[]reflect.Type{reflect.TypeOf(docTagConflict{})}, nil)
	if err == nil || !strings.Contains(err.Error(), "reflector: a: doc and description tags disagree") {
		t.Fatalf("err = %v, want a doc/description disagreement at the bare field path", err)
	}
	_, err = (&reflector.Reflector{}).ReflectComponents(
		[]reflect.Type{reflect.TypeOf(docTagConflictHolder{})}, nil)
	if err == nil || !strings.Contains(err.Error(), "reflector: inner.a: doc") {
		t.Fatalf("err = %v, want the nested field path without the # root", err)
	}
}

type docTagConflictHolder struct {
	Inner docTagConflict `json:"inner"`
}

type virtualHolder struct {
	V jsonschema.Struct `json:"v"`
}

type embedsVirtual struct {
	jsonschema.Struct
}

type embedsVirtualHolder struct {
	V embedsVirtual `json:"v"`
}

// A jsonschema.Struct value carries its schema in the value, not in a Go
// type, so it has no component name and is refused, plain or embedded.
func TestEngineNamedDefinitionKeepsItsName(t *testing.T) {
	for _, c := range []struct {
		holder any
		path   string
	}{
		{virtualHolder{}, "virtualHolder.v"},
		{embedsVirtualHolder{}, "embedsVirtual.Struct"},
	} {
		ht := reflect.TypeOf(c.holder)
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{ht}, nil)
		want := "reflector: " + c.path + ": jsonschema.Struct is not supported; declare a named Go type"
		if err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", ht, err, want)
		}
	}
}

type DocInner struct {
	X string `json:"x"`
}

type docRefHolder struct {
	P *DocInner `json:"p" doc:"the p"`
}

func TestNullableStructRefKeepsDoc(t *testing.T) {
	got, err := (&reflector.Reflector{}).ReflectComponents(
		[]reflect.Type{reflect.TypeOf(docRefHolder{})}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	b, err := json.Marshal(got["docRefHolder"].Props[0].Schema)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"anyOf":[{"$ref":"#/components/schemas/DocInner"},{"type":"null"}],"description":"the p"}`
	if string(b) != want {
		t.Fatalf("got  %s\nwant %s", b, want)
	}
}

type enumOfArrays struct {
	L []int `json:"l" enum:"[[1,2],[3,4]]"`
}

type enumOfObjects struct {
	M map[string]int `json:"m" enum:"[{\"a\":1}]"`
}

func TestEnumOfContainerValuesStillPasses(t *testing.T) {
	got, err := (&reflector.Reflector{}).ReflectComponents(
		[]reflect.Type{reflect.TypeOf(enumOfArrays{}), reflect.TypeOf(enumOfObjects{})}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	if g, want := propJSON(t, got, "enumOfArrays", "l"), `{"type":"array","enum":[[1,2],[3,4]]}`; g != want {
		t.Fatalf("got  %s\nwant %s", g, want)
	}
}

type enumOnSlice struct {
	L []string `json:"l" enum:"a,b"`
}

type enumOnMap struct {
	M map[string]string `json:"m" enum:"a,b"`
}

type EnumKinds []string

func (EnumKinds) Enum() []any { return []any{"a", "b"} }

type enumKindsHolder struct {
	K EnumKinds `json:"k"`
}

type enumOnElements struct {
	L []string          `json:"l" items.enum:"a,b"`
	M map[string]string `json:"m" additionalProperties.enum:"a,b"`
}

func TestEnumOnContainerIsAnError(t *testing.T) {
	for _, c := range []struct {
		name string
		typ  any
		want string
	}{
		{"slice", enumOnSlice{}, "reflector: enumOnSlice.l: enum on an array or object"},
		{"map", enumOnMap{}, "reflector: enumOnMap.m: enum on an array or object"},
		{"named slice", enumKindsHolder{}, "reflector: EnumKinds: enum on an array or object"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeOf(c.typ)}, nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to contain %q", err, c.want)
			}
			if !strings.Contains(err.Error(), "lists values of another JSON type; put the enum on its elements with items.enum or additionalProperties.enum") {
				t.Fatalf("err = %v: message tail differs", err)
			}
		})
	}

	got, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeOf(enumOnElements{})}, nil)
	if err != nil {
		t.Fatalf("elements: %v", err)
	}
	if g, want := propJSON(t, got, "enumOnElements", "l"), `{"type":"array","items":{"type":"string","enum":["a","b"]}}`; g != want {
		t.Fatalf("l: got  %s\nwant %s", g, want)
	}
	if g, want := propJSON(t, got, "enumOnElements", "m"), `{"type":"object","additionalProperties":{"type":"string","enum":["a","b"]}}`; g != want {
		t.Fatalf("m: got  %s\nwant %s", g, want)
	}
}

type elemLeaf struct {
	A int `json:"a"`
}

type elemStatus string

func (elemStatus) Enum() []any { return []any{"a", "b"} }

type elemTags []string

type elemDict map[string]int

type elemMaybe *string

type elemLeafMap map[string]*elemLeaf

type elemNode struct {
	Kids []*elemNode          `json:"kids"`
	ByID map[string]*elemNode `json:"byId"`
}

type elemShapes struct {
	MapPtr    map[string]*string   `json:"mapPtr"`
	SlicePtr  []*string            `json:"slicePtr"`
	ArrPtr    [2]*string           `json:"arrPtr"`
	MapSlice  map[string][]*string `json:"mapSlice"`
	SliceDeep [][]*int             `json:"sliceDeep"`
	Named     []elemMaybe          `json:"named"`
	PtrPtr    map[string]**string  `json:"ptrPtr"`
	Time      []*time.Time         `json:"time"`
	Text      []*netip.Addr        `json:"text"`
	Enum      []*string            `json:"enum" items.enum:"x,y"`
	Format    []*string            `json:"format" items.format:"email" items.description:"d"`
	Anon      []*struct {
		X int `json:"x"`
	} `json:"anon"`
	PtrSlice []*[]string          `json:"ptrSlice"`
	PtrMap   []*map[string]int    `json:"ptrMap"`
	Leaf     []*elemLeaf          `json:"leaf"`
	LeafMap  map[string]*elemLeaf `json:"leafMap"`
	Any      []*any               `json:"any"`
	Raw      []*json.RawMessage   `json:"raw"`
	Plain    []string             `json:"plain"`
	PlainS   []elemLeaf           `json:"plainS"`
	Nested   [][]string           `json:"nested"`
}

func TestPointerElementNullability(t *testing.T) {
	checkCompProps(t, reflectComp(t, elemShapes{}), "elemShapes", []compPropWant{
		{"mapPtr", `{"type":"object","additionalProperties":{"type":["string","null"]}}`, true},
		{"slicePtr", `{"type":"array","items":{"type":["string","null"]}}`, true},
		{"arrPtr", `{"type":"array","items":{"type":["string","null"]}}`, true},
		{"mapSlice", `{"type":"object","additionalProperties":{"type":"array","items":{"type":["string","null"]}}}`, true},
		{"sliceDeep", `{"type":"array","items":{"type":"array","items":{"type":["integer","null"]}}}`, true},
		{"named", `{"type":"array","items":{"type":["string","null"]}}`, true},
		{"ptrPtr", `{"type":"object","additionalProperties":{"type":["string","null"]}}`, true},
		{"time", `{"type":"array","items":{"type":["string","null"],"format":"date-time"}}`, true},
		{"text", `{"type":"array","items":{"type":["string","null"]}}`, true},
		{"enum", `{"type":"array","items":{"type":["string","null"],"enum":["x","y",null]}}`, true},
		{"format", `{"type":"array","items":{"type":["string","null"],"format":"email","description":"d"}}`, true},
		{"anon", `{"type":"array","items":{"type":["object","null"],"properties":{"x":{"type":"integer"}},"required":["x"]}}`, true},
		{"ptrSlice", `{"type":"array","items":{"type":["array","null"],"items":{"type":"string"}}}`, true},
		{"ptrMap", `{"type":"array","items":{"type":["object","null"],"additionalProperties":{"type":"integer"}}}`, true},
		{"leaf", `{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/elemLeaf"},{"type":"null"}]}}`, true},
		{"leafMap", `{"type":"object","additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/elemLeaf"},{"type":"null"}]}}`, true},
		{"any", `{"type":"array","items":{}}`, true},
		{"raw", `{"type":"array","items":{}}`, true},
		{"plain", `{"type":"array","items":{"type":"string"}}`, true},
		{"plainS", `{"type":"array","items":{"$ref":"#/components/schemas/elemLeaf"}}`, true},
		{"nested", `{"type":"array","items":{"type":"array","items":{"type":"string"}}}`, true},
	})
}

func TestPointerElementRecursiveType(t *testing.T) {
	checkCompProps(t, reflectComp(t, elemNode{}), "elemNode", []compPropWant{
		{"kids", `{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/elemNode"},{"type":"null"}]}}`, true},
		{"byId", `{"type":"object","additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/elemNode"},{"type":"null"}]}}`, true},
	})
}

type elemNamedHolder struct {
	V elemLeafMap `json:"v"`
}

// componentJSON is the emitted bytes of one component.
func componentJSON(t *testing.T, out map[string]*apidoc.IRNode, name string) string {
	t.Helper()
	n := out[name]
	if n == nil {
		t.Fatalf("no %s component", name)
	}
	b, err := n.MarshalJSON()
	if err != nil {
		t.Fatalf("%s: marshal: %v", name, err)
	}
	return string(b)
}

func TestPointerElementNamedContainer(t *testing.T) {
	out := reflectComp(t, elemNamedHolder{})
	checkCompProps(t, out, "elemNamedHolder", []compPropWant{
		{"v", `{"$ref":"#/components/schemas/elemLeafMap"}`, true},
	})
	want := `{"type":"object","additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/elemLeaf"},{"type":"null"}]}}`
	if got := componentJSON(t, out, "elemLeafMap"); got != want {
		t.Errorf("elemLeafMap:\n got  %s\n want %s", got, want)
	}
}

type (
	elemViaPtr struct {
		S []*elemStatus        `json:"s"`
		T []*elemTags          `json:"t"`
		D map[string]*elemDict `json:"d"`
	}
	elemPlainStatus struct {
		V elemStatus `json:"v"`
	}
	elemPtrStatus struct {
		V []*elemStatus `json:"v"`
	}
	elemPtrProps struct {
		P *elemStatus `json:"p"`
		T *elemTags   `json:"t"`
	}
)

// A type first reached through a pointer element keeps null out of its shared
// definition; the null goes on the reference.
func TestPointerElementKeepsDefinitionClean(t *testing.T) {
	clean := map[string]string{
		"elemStatus": `{"type":"string","enum":["a","b"]}`,
		"elemTags":   `{"type":"array","items":{"type":"string"}}`,
		"elemDict":   `{"type":"object","additionalProperties":{"type":"integer"}}`,
	}
	out := reflectComp(t, elemViaPtr{})
	for name, want := range clean {
		if got := componentJSON(t, out, name); got != want {
			t.Errorf("%s:\n got  %s\n want %s", name, got, want)
		}
	}
	checkCompProps(t, out, "elemViaPtr", []compPropWant{
		{"s", `{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/elemStatus"},{"type":"null"}]}}`, true},
		{"t", `{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/elemTags"},{"type":"null"}]}}`, true},
		{"d", `{"type":"object","additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/elemDict"},{"type":"null"}]}}`, true},
	})

	r := &reflector.Reflector{}
	plain, ptr := reflect.TypeFor[elemPlainStatus](), reflect.TypeFor[elemPtrStatus]()
	ab, err := r.ReflectComponents([]reflect.Type{plain, ptr}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ba, err := r.ReflectComponents([]reflect.Type{ptr, plain}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ab, ba) {
		t.Errorf("output depends on input order: elemStatus %s vs %s", componentJSON(t, ab, "elemStatus"), componentJSON(t, ba, "elemStatus"))
	}

	props := reflectComp(t, elemPtrProps{})
	checkCompProps(t, props, "elemPtrProps", []compPropWant{
		{"p", `{"anyOf":[{"$ref":"#/components/schemas/elemStatus"},{"type":"null"}]}`, true},
		{"t", `{"anyOf":[{"$ref":"#/components/schemas/elemTags"},{"type":"null"}]}`, true},
	})
	for _, name := range []string{"elemStatus", "elemTags"} {
		if got := componentJSON(t, props, name); got != clean[name] {
			t.Errorf("%s via pointer property:\n got  %s\n want %s", name, got, clean[name])
		}
	}
}

type elemNullFirst string

func (elemNullFirst) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.Null)
	s.AddType(jsonschema.String)
	return s, nil
}

type elemPlainExp string

func (elemPlainExp) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.String)
	return s, nil
}

type elemCode string

func (elemCode) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.Null)
	s.AddType(jsonschema.String)
	s.Enum = []any{"a", "b"}
	return s, nil
}

type elemIDs []*string

func (elemIDs) JSONSchema() (jsonschema.Schema, error) {
	var item, s jsonschema.Schema
	item.AddType(jsonschema.String)
	s.AddType(jsonschema.Array)
	s.Items = &jsonschema.Items{SchemaOrBool: &jsonschema.SchemaOrBool{TypeObject: &item}}
	return s, nil
}

// arrayOf wraps one item schema in an array schema.
func arrayOf(item jsonschema.Schema) jsonschema.Schema {
	var s jsonschema.Schema
	s.AddType(jsonschema.Array)
	s.Items = &jsonschema.Items{SchemaOrBool: &jsonschema.SchemaOrBool{TypeObject: &item}}
	return s
}

type elemGrid [][]*int

func (elemGrid) JSONSchema() (jsonschema.Schema, error) {
	var i jsonschema.Schema
	i.AddType(jsonschema.Integer)
	return arrayOf(arrayOf(i)), nil
}

type elemPtrRecv []*string

func (*elemPtrRecv) JSONSchema() (jsonschema.Schema, error) {
	var i jsonschema.Schema
	i.AddType(jsonschema.String)
	return arrayOf(i), nil
}

type elemRawVal []*string

func (elemRawVal) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"array","items":{"type":"string"}}`), nil
}

type elemRawPtr []*string

func (*elemRawPtr) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"array","items":{"type":"string"}}`), nil
}

type elemExpStruct struct {
	L []*string `json:"l"`
}

func (elemExpStruct) JSONSchema() (jsonschema.Schema, error) {
	var i, s jsonschema.Schema
	i.AddType(jsonschema.String)
	l := arrayOf(i)
	s.AddType(jsonschema.Object)
	s.Properties = map[string]jsonschema.SchemaOrBool{"l": {TypeObject: &l}}
	return s, nil
}

type elemOne struct{}

func (elemOne) JSONSchemaOneOf() []any { return []any{new(string), 1} }

type elemDeclared struct {
	Inline  []elemNullFirst  `json:"inline"`
	PtrDecl []*elemNullFirst `json:"ptrDecl"`
	PtrExp  []*elemPlainExp  `json:"ptrExp"`
	Prop    elemNullFirst    `json:"prop"`
	Codes   []elemCode       `json:"codes"`
	IDs     elemIDs          `json:"ids"`
	One     elemOne          `json:"one"`
	Grid    elemGrid         `json:"grid"`
	PtrRecv elemPtrRecv      `json:"ptrRecv"`
	RawVal  elemRawVal       `json:"rawVal"`
	RawPtr  elemRawPtr       `json:"rawPtr"`
	ExpS    elemExpStruct    `json:"expS"`
}

// A declared null never meets the pointer-null strip; the inline row breaks if
// the strip ever runs on a declared schema. The declared containers below pin
// that a declaration owns its elements at every depth, for every receiver kind.
func TestDeclaredElementNullIsCanonical(t *testing.T) {
	out := reflectComp(t, elemDeclared{})
	checkCompProps(t, out, "elemDeclared", []compPropWant{
		{"inline", `{"type":"array","items":{"type":["string","null"]}}`, true},
		{"ptrDecl", `{"type":"array","items":{"type":["string","null"]}}`, true},
		{"ptrExp", `{"type":"array","items":{"type":["string","null"]}}`, true},
		{"prop", `{"type":"string"}`, true},
		{"codes", `{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/elemCode"},{"type":"null"}]}}`, true},
	})
	for name, want := range map[string]string{
		"elemCode":      `{"type":"string","enum":["a","b"]}`,
		"elemIDs":       `{"type":"array","items":{"type":"string"}}`,
		"elemOne":       `{"oneOf":[{"type":"string"},{"type":"integer"}]}`,
		"elemGrid":      `{"type":"array","items":{"type":"array","items":{"type":"integer"}}}`,
		"elemPtrRecv":   `{"type":"array","items":{"type":"string"}}`,
		"elemRawVal":    `{"type":"array","items":{"type":"string"}}`,
		"elemRawPtr":    `{"type":"array","items":{"type":"string"}}`,
		"elemExpStruct": `{"type":"object","properties":{"l":{"type":"array","items":{"type":"string"}}},"required":["l"]}`,
	} {
		if got := componentJSON(t, out, name); got != want {
			t.Errorf("%s:\n got  %s\n want %s", name, got, want)
		}
	}
}

type elemPolicy struct {
	P *string   `json:"p"`
	V []*string `json:"v"`
}

func TestElementNullabilityIgnoresPolicy(t *testing.T) {
	r := &reflector.Reflector{Nullability: func(reflect.StructField) apidoc.Verdict { return apidoc.VerdictPlain }}
	out, err := r.ReflectComponents([]reflect.Type{reflect.TypeFor[elemPolicy]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkCompProps(t, out, "elemPolicy", []compPropWant{
		{"p", `{"type":"string"}`, true},
		{"v", `{"type":"array","items":{"type":["string","null"]}}`, true},
	})
}

type elemMarshaler struct {
	A int `json:"a"`
}

func (elemMarshaler) MarshalJSON() ([]byte, error) { return []byte(`"x"`), nil }

type elemOptions struct {
	Opt  []*string `json:"opt,omitempty"`
	Anon []*struct {
		X int `json:"x"`
	} `json:"anon"`
	LeafMap map[string]*elemLeaf `json:"leafMap"`
}

type elemStrict struct {
	V []*elemMarshaler `json:"v"`
}

func TestPointerElementWithReflectorOptions(t *testing.T) {
	checkCompProps(t, reflectComp(t, elemOptions{}), "elemOptions", []compPropWant{
		{"opt", `{"type":"array","items":{"type":["string","null"]}}`, false},
	})

	closed, err := (&reflector.Reflector{CloseObjects: true}).ReflectComponents([]reflect.Type{reflect.TypeFor[elemOptions]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkCompProps(t, closed, "elemOptions", []compPropWant{
		{"anon", `{"type":"array","items":{"type":["object","null"],"properties":{"x":{"type":"integer"}},"required":["x"],"additionalProperties":false}}`, true},
		{"leafMap", `{"type":"object","additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/elemLeaf"},{"type":"null"}]}}`, true},
	})

	_, err = (&reflector.Reflector{StrictMarshalers: true}).ReflectComponents([]reflect.Type{reflect.TypeFor[elemStrict]()}, nil)
	if err == nil || !strings.Contains(err.Error(), "reflector_test.elemMarshaler (json.Marshaler)") {
		t.Errorf("StrictMarshalers on a pointer element: err = %v", err)
	}

	renamed, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[elemStrict]()},
		map[reflect.Type]string{reflect.TypeFor[elemMarshaler](): "Renamed"})
	if err != nil {
		t.Fatal(err)
	}
	checkCompProps(t, renamed, "elemStrict", []compPropWant{
		{"v", `{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/Renamed"},{"type":"null"}]}}`, true},
	})
}
