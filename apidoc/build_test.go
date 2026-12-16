package apidoc

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/include"
)

func TestMergeEmptyRegistryIsNoop(t *testing.T) {
	dst := map[string]any{}
	var c Components
	if err := c.Merge(dst); err != nil {
		t.Fatal(err)
	}
	if n := len(dst); n != 0 {
		t.Fatalf("no-op expected, %d components", n)
	}
}

// Merge inserts PRE-ENCODED bytes, not a map: property order and Opaque
// byte-exactness would not survive a generic map.
func TestMergeInsertsEncodedFragment(t *testing.T) {
	dst := map[string]any{}
	var c Components
	c.Add("Thing", RawFragment(map[string]any{
		"type":       "object",
		"properties": map[string]any{"id": map[string]any{"type": "string"}},
		"required":   []any{"id"},
	}))
	if err := c.Merge(dst); err != nil {
		t.Fatal(err)
	}
	raw, ok := dst["Thing"].(json.RawMessage)
	if !ok {
		t.Fatalf("Thing merged as %T, want json.RawMessage", dst["Thing"])
	}
	want := `{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}`
	if string(raw) != want {
		t.Fatalf("merge altered the fragment:\n got %s\nwant %s", raw, want)
	}
}

// The bytes Merge inserts are HTML-UNESCAPED; a document emitter must therefore
// encode with SetEscapeHTML(false) or encoding/json will re-escape them.
func TestMergeKeepsOpaqueBytesVerbatim(t *testing.T) {
	dst := map[string]any{}
	var c Components
	c.Add("Raw", RawFragment(map[string]any{
		"type":        "string",
		"description": "a<b&c>d",
		"$comment":    "unmodelled keyword forces the Opaque path",
	}))
	if err := c.Merge(dst); err != nil {
		t.Fatal(err)
	}
	raw := string(dst["Raw"].(json.RawMessage))
	if !strings.Contains(raw, "a<b&c>d") {
		t.Fatalf("Merge escaped the fragment bytes: %s", raw)
	}
}

func TestMergeClashGuard(t *testing.T) {
	dst := map[string]any{"Taken": map[string]any{"type": "object"}}
	var c Components
	c.Add("Fresh", RawFragment(map[string]any{"type": "object", "properties": map[string]any{}}))
	c.Add("Taken", RawFragment(map[string]any{"type": "string"}))
	if err := c.Merge(dst); err == nil {
		t.Fatalf("clash must error")
	}
	// The clash check runs over every name BEFORE the first insert: a partial
	// merge would leave the destination half-written.
	if _, wrote := dst["Fresh"]; wrote {
		t.Fatalf("clash must abort before any insert")
	}
	if got := dst["Taken"].(map[string]any)["type"]; got != "object" {
		t.Fatalf("pre-existing schema clobbered: %v", got)
	}
}

func TestComponentsAddDupPanics(t *testing.T) {
	c := NewComponents()
	c.Add("X", RawFragment(map[string]any{"type": "object"}))
	assertPanics(t, func() { c.Add("X", RawFragment(map[string]any{"type": "object"})) })
}

// Registration is the gate for the RECURSIVE invariant walk: checkInvariants is
// shallow and the constructors do not call it, so a malformed nested node would
// otherwise only surface mid-serialization.
func TestAddRejectsMalformedNestedNode(t *testing.T) {
	bad := newObject([]Prop{{
		Name:   "inner",
		Schema: &IRNode{Kind: KindRef}, // Ref is required
	}})
	c := NewComponents()
	assertPanics(t, func() { c.Add("Bad", Schema{n: bad}) })
}

func TestAddRejectsBadAdditionalProperties(t *testing.T) {
	bad := newObject([]Prop{{Name: "a", Schema: newScalar("string")}})
	bad.AdditionalProperties = "yes" // nil | bool | *IRNode only
	c := NewComponents()
	assertPanics(t, func() { c.Add("Bad", Schema{n: bad}) })
}

// ---------------------------------------------------------------------------
// component names
// ---------------------------------------------------------------------------

// OAS 3.1.1 Components Object: every key matches ^[a-zA-Z0-9\.\-_]+$. A name
// outside it yields a broken JSON Pointer in every $ref to it.
func TestValidateComponentName(t *testing.T) {
	for _, tc := range []struct {
		name string
		ok   bool
	}{
		{"Book", true},
		{"a.b-c_1", true},
		{"", false},
		{"a b", false},
		{"a/b", false},
		{"Ünit", false},
		{"a~b", false},
	} {
		err := ValidateComponentName(tc.name)
		if tc.ok {
			if err != nil {
				t.Errorf("ValidateComponentName(%q) = %v, want nil", tc.name, err)
			}
			continue
		}
		if !errors.Is(err, ErrInvalidComponentName) {
			t.Errorf("ValidateComponentName(%q) = %v, want ErrInvalidComponentName", tc.name, err)
		}
	}
}

func TestRegisterReflectedRefusesInvalidName(t *testing.T) {
	c := NewComponents()
	err := c.RegisterReflected("a b/c", newScalar("string"), nil)
	if !errors.Is(err, ErrInvalidComponentName) {
		t.Fatalf("RegisterReflected = %v, want ErrInvalidComponentName", err)
	}
	if _, ok := c.Get("a b/c"); ok {
		t.Fatal("a refused name must not be registered")
	}
}

func TestAddPanicsOnInvalidComponentName(t *testing.T) {
	c := NewComponents()
	assertPanicsWith(t, "invalid component name", func() {
		c.Add("Ünit", RawFragment(map[string]any{"type": "object"}))
	})
}

// Every entry point that takes a component name refuses one outside the
// alphabet the way Add does, before it records anything.
func TestNameEntryPointsPanicOnInvalidName(t *testing.T) {
	const want = `apidoc: invalid component name "a b": want ^[a-zA-Z0-9._-]+$`
	wire, wrapper := reflect.TypeFor[regWire](), reflect.TypeFor[Node[regWire]]()
	for name, fn := range map[string]func(c *Components){
		"RegisterType":        func(c *Components) { c.RegisterType(wire, "a b") },
		"RegisterWrapperType": func(c *Components) { c.RegisterWrapperType(wrapper, "a b") },
		"RegisterNode":        func(c *Components) { RegisterNode[regWire](c, "a b") },
		"ExternalRefs":        func(c *Components) { c.ExternalRefs("Ok", "a b") },
	} {
		t.Run(name, func(t *testing.T) {
			c := NewComponents()
			func() {
				defer func() {
					if got := fmt.Sprint(recover()); got != want {
						t.Errorf("panic = %q, want %q", got, want)
					}
				}()
				fn(c)
			}()
			if len(c.byType) != 0 || len(c.byName) != 0 || len(c.nodeWrappers) != 0 || len(c.external) != 0 {
				t.Errorf("a refused name left state: types %v, wrappers %v, external %v", c.byType, c.nodeWrappers, c.external)
			}
		})
	}
}

func TestRegisterReflectedRefusesInvalidRefTarget(t *testing.T) {
	n := newObject([]Prop{{Name: "p", Schema: newRef("a b")}})
	err := NewComponents().RegisterReflected("Holder", n, nil)
	if !errors.Is(err, ErrInvalidComponentName) {
		t.Fatalf("RegisterReflected = %v, want ErrInvalidComponentName", err)
	}
	want := `apidoc: component "Holder": $ref: invalid component name "a b": want ^[a-zA-Z0-9._-]+$`
	if err.Error() != want {
		t.Fatalf("error %q, want %q", err, want)
	}
}

// ---------------------------------------------------------------------------
// RegisterReflected
// ---------------------------------------------------------------------------

type rrWireA struct{ V string }
type rrWireB struct{ V string }

func TestRegisterReflectedIdempotentVsConflict(t *testing.T) {
	c := NewComponents()
	ta := reflect.TypeFor[rrWireA]()

	mk := func() *IRNode {
		return newObject([]Prop{{Name: "v", Schema: newScalar("string"), Required: true}})
	}
	if err := c.RegisterReflected("A", mk(), ta); err != nil {
		t.Fatalf("first registration: %v", err)
	}
	// An IDENTICAL re-request is not a duplicate: the bridge asks for the same
	// component once per referencing site.
	if err := c.RegisterReflected("A", mk(), ta); err != nil {
		t.Fatalf("identical re-registration must be a no-op, got %v", err)
	}
	if name, ok := c.TypeName(ta); !ok || name != "A" {
		t.Fatalf("TypeName = (%q, %v)", name, ok)
	}

	conflicting := newObject([]Prop{{Name: "v", Schema: newScalar("integer"), Required: true}})
	if err := c.RegisterReflected("A", conflicting, ta); err == nil {
		t.Fatal("a conflicting re-registration must error")
	}
	// The registry is unchanged by the rejected write.
	if got, _ := c.entries["A"].MarshalJSON(); !strings.Contains(string(got), `"string"`) {
		t.Fatalf("rejected registration mutated the entry: %s", got)
	}

	// Remapping a type to a second component name is also a conflict.
	if err := c.RegisterReflected("B", mk(), ta); err == nil {
		t.Fatal("remapping a wire type to a second component must error")
	}
	// A different type may legitimately reuse an identical schema under a new name.
	if err := c.RegisterReflected("B2", mk(), reflect.TypeFor[rrWireB]()); err != nil {
		t.Fatalf("distinct type + distinct name: %v", err)
	}
}

// TypeNames sees every binding whichever writer made it, and hands out a copy:
// the bridge adds its own override to the result without touching the set.
func TestTypeNamesIsACopyOfEveryBinding(t *testing.T) {
	c := NewComponents()
	if got := c.TypeNames(); got == nil || len(got) != 0 {
		t.Fatalf("empty set: TypeNames = %v, want an empty non-nil map", got)
	}
	ta, tb := reflect.TypeFor[rrWireA](), reflect.TypeFor[rrWireB]()
	c.RegisterType(ta, "A")
	if err := c.RegisterReflected("B", newScalar("string"), tb); err != nil {
		t.Fatal(err)
	}
	got := c.TypeNames()
	if !reflect.DeepEqual(got, map[reflect.Type]string{ta: "A", tb: "B"}) {
		t.Fatalf("TypeNames = %v", got)
	}
	got[ta] = "Elsewhere"
	if name, _ := c.TypeName(ta); name != "A" {
		t.Fatalf("mutating the result reached the set: %q", name)
	}
}

// ---------------------------------------------------------------------------
// type / wrapper indexes
// ---------------------------------------------------------------------------

type regWire struct{ V string }
type regWireOther struct{ V string }
type regAdapterNode struct{ Node[regWire] }

func TestRegisterNodeAndLookups(t *testing.T) {
	// No cleanup ritual: the registry is a VALUE, so each test owns its own.
	c := NewComponents()
	RegisterNode[regWire](c, "RegWireComponent")

	if name, ok := c.TypeName(reflect.TypeFor[regWire]()); !ok || name != "RegWireComponent" {
		t.Fatalf("TypeName: got (%q, %v)", name, ok)
	}
	if name, ok := c.NodeComponent(reflect.TypeFor[Node[regWire]]()); !ok || name != "RegWireComponent" {
		t.Fatalf("NodeComponent: got (%q, %v)", name, ok)
	}
	// The wrapper index is keyed by Node[W], NOT W.
	if name, ok := c.NodeComponent(reflect.TypeFor[regWire]()); ok {
		t.Fatalf("bare wire type must miss the wrapper index, got %q", name)
	}
	if name, ok := c.TypeName(reflect.TypeFor[regWireOther]()); ok {
		t.Fatalf("unregistered W must miss, got %q", name)
	}
	// Re-registering the SAME name is a no-op; a conflicting one panics.
	RegisterNode[regWire](c, "RegWireComponent")
	assertPanics(t, func() { RegisterNode[regWire](c, "Other") })
}

func TestRegisterWrapperTypeAndDupPanic(t *testing.T) {
	c := NewComponents()
	at := reflect.TypeFor[regAdapterNode]()
	c.RegisterWrapperType(at, "AdapterComponent")
	if name, ok := c.NodeComponent(at); !ok || name != "AdapterComponent" {
		t.Fatalf("got (%q, %v)", name, ok)
	}
	c.RegisterWrapperType(at, "AdapterComponent") // idempotent
	assertPanics(t, func() { c.RegisterWrapperType(at, "Other") })
}

// Two registries are independent.
func TestRegistriesAreIndependent(t *testing.T) {
	a, b := NewComponents(), NewComponents()
	a.Add("Shared", RawFragment(map[string]any{"type": "object"}))
	b.Add("Shared", RawFragment(map[string]any{"type": "string"})) // no panic
	RegisterNode[regWireOther](a, "InA")
	if _, ok := b.TypeName(reflect.TypeFor[regWireOther]()); ok {
		t.Fatal("type index leaked between registries")
	}
}

// ---------------------------------------------------------------------------
// Verify
// ---------------------------------------------------------------------------

func TestVerifyPassesOnResolvedRefs(t *testing.T) {
	c := NewComponents()
	c.Add("Book", RawFragment(map[string]any{
		"type":       "object",
		"properties": map[string]any{"author": map[string]any{"$ref": RefPrefix + "Author"}},
	}))
	c.Add("Author", RawFragment(map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}}}))
	if err := c.Verify(); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

// Every violation is reported at once: finding them one at a time turns
// assembly into a guessing loop.
func TestVerifyDanglingRefListsAll(t *testing.T) {
	c := NewComponents()
	c.Add("Book", RawFragment(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"author": map[string]any{"$ref": RefPrefix + "Author"},
			"tags":   map[string]any{"type": "array", "items": map[string]any{"$ref": RefPrefix + "Tag"}},
		},
	}))
	err := c.Verify()
	if err == nil {
		t.Fatal("dangling refs must error")
	}
	for _, want := range []string{"Author", "Tag"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error must name %q: %v", want, err)
		}
	}
}

// A name on the ExternalRefs whitelist is owned by the platform, not this
// document: referencing it is legal.
func TestVerifyExternalRefsWhitelist(t *testing.T) {
	c := NewComponents()
	c.Add("Book", RawFragment(map[string]any{
		"type":       "object",
		"properties": map[string]any{"img": map[string]any{"$ref": RefPrefix + "Image"}},
	}))
	if err := c.Verify(); err == nil {
		t.Fatal("expected a dangling ref before whitelisting")
	}
	c.ExternalRefs("Image")
	if err := c.Verify(); err != nil {
		t.Fatalf("whitelisted ref must resolve: %v", err)
	}
}

// A ref buried in an Opaque fragment's raw bytes still counts — the names were
// collected at construction time exactly so this check can see them.
func TestVerifySeesOpaqueCarriedRef(t *testing.T) {
	c := NewComponents()
	c.Add("Exotic", RawFragment(map[string]any{
		"$comment":          "unmodelled keyword forces the Opaque path",
		"patternProperties": map[string]any{"^x": map[string]any{"$ref": RefPrefix + "Hidden"}},
	}))
	err := c.Verify()
	if err == nil || !strings.Contains(err.Error(), "Hidden") {
		t.Fatalf("Verify must see refs inside Opaque bytes, got %v", err)
	}
	c.ExternalRefs("Hidden")
	if err := c.Verify(); err != nil {
		t.Fatalf("whitelisted opaque-carried ref must resolve: %v", err)
	}
}

// Only a schema position of an Opaque fragment holds a reference: a "$ref"
// inside const or default is data, and one under anyOf still counts.
func TestVerifyReadsOpaqueSchemaPositionsOnly(t *testing.T) {
	data := `{"const":{"$ref":"#/components/schemas/Gone"},"default":{"$ref":"#/components/schemas/Gone"}}`
	opaque, err := OpaqueFragment(json.RawMessage(data))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]Schema{"RawFragment": RawFragment(m), "OpaqueFragment": opaque} {
		c := NewComponents()
		c.Add("Data", s)
		if err := c.Verify(); err != nil {
			t.Errorf("%s: a $ref inside const or default is data, got %v", name, err)
		}
	}

	c := NewComponents()
	c.Add("Arm", RawFragment(map[string]any{
		"$comment":    "unmodelled keyword forces the Opaque path",
		"anyOf":       []any{map[string]any{"$ref": RefPrefix + "Gone"}},
		"description": "d",
	}))
	if err := c.Verify(); err == nil || !strings.Contains(err.Error(), "-> Gone") {
		t.Fatalf("Verify must see a $ref under anyOf of an Opaque fragment, got %v", err)
	}
}

// An x- extension value is data: a "$ref" inside it is never read as a
// reference, whichever typed ingress path wrote it.
func TestVerifyIgnoresExtensionCarriedRef(t *testing.T) {
	cases := []struct {
		name string
		make func() Schema
	}{
		{"fragmentToIR", func() Schema {
			return RawFragment(map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "string"},
				},
				"x-links": map[string]any{
					"owner": map[string]any{"$ref": RefPrefix + "Hidden"},
				},
			})
		}},
		{"Set", func() Schema {
			s := RawFragment(map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}}})
			return s.Set("x-links", map[string]any{"owner": map[string]any{"$ref": RefPrefix + "Hidden"}})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := NewComponents()
			c.Add("Book", tc.make())
			if err := c.Verify(); err != nil {
				t.Fatalf("a $ref inside an extension value is data, got %v", err)
			}
		})
	}
}

// Verify covers every typed sub-schema position, with no special casing.
func TestVerifyWalksAllPositions(t *testing.T) {
	c := NewComponents()
	n := newObject([]Prop{{Name: "p", Schema: newRef("FromProp")}})
	n.AdditionalProperties = newRef("FromAdditional")
	n.Not = newRef("FromNot")
	c.Add("Wide", Schema{n: n})
	c.Add("Arms", AnyOf(RefTo("FromArm"), Schema{n: newArray(newRef("FromItems"))}))

	err := c.Verify()
	if err == nil {
		t.Fatal("expected unresolved refs")
	}
	for _, want := range []string{"FromProp", "FromAdditional", "FromNot", "FromArm", "FromItems"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Verify missed the %s position: %v", want, err)
		}
	}
}

// The set EmitComponents produces verifies clean once the doc-external target
// is whitelisted — that is the whole contract between the two.
func TestVerifyOverEmittedComponents(t *testing.T) {
	g := buildToyGraph()
	out, err := EmitComponents(stubReflector{}, []include.Resource{g.Book})
	if err != nil {
		t.Fatal(err)
	}
	c := NewComponents()
	for _, name := range slices.Sorted(maps.Keys(out)) {
		c.Add(name, out[name])
	}
	if err := c.Verify(); err == nil {
		t.Fatal("the doc-external Image ref must dangle until whitelisted")
	}
	c.ExternalRefs("Image")
	if err := c.Verify(); err != nil {
		t.Fatalf("Verify: %v", err)
	}
}

// Get is the READ side of the registry: an assembler in another module (the
// huma adapter's bridge) serves a registered component from its typed IR
// instead of re-parsing the serialized fragment.
func TestComponentsGet(t *testing.T) {
	c := NewComponents()
	c.Add("Thing", RawFragment(map[string]any{
		"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}},
	}))
	got, ok := c.Get("Thing")
	if !ok {
		t.Fatalf("registered component not readable")
	}
	if got.IR() == nil || got.IR().Kind != KindObject || len(got.IR().Props) != 1 {
		t.Fatalf("Get returned the wrong IR: %#v", got.IR())
	}
	// The node is SHARED with the registry, not a copy.
	if entry, _ := c.Get("Thing"); entry.IR() != got.IR() {
		t.Fatalf("Get must return the stored node")
	}
	if _, ok := c.Get("Missing"); ok {
		t.Fatalf("unknown name must report absent")
	}
	// It also sees what RegisterReflected wrote.
	if err := c.RegisterReflected("Reflected", newScalar("string"), nil); err != nil {
		t.Fatal(err)
	}
	if s, ok := c.Get("Reflected"); !ok || s.IR().Types[0] != "string" {
		t.Fatalf("reflected component not readable")
	}
}

type typeOfSecond struct{ X string }

// TypeOf is the reverse of TypeName. Both registration paths feed it, the node
// WRAPPER index does not, and the answer is stable when two types name one
// component.
func TestComponentsTypeOf(t *testing.T) {
	c := NewComponents()
	c.Add("Thing", RawFragment(map[string]any{"type": "object"}))
	c.RegisterType(reflect.TypeFor[rrWireA](), "Thing")
	if got, ok := c.TypeOf("Thing"); !ok || got != reflect.TypeFor[rrWireA]() {
		t.Fatalf("TypeOf = %v, %v", got, ok)
	}
	// RegisterReflected binds it too.
	if err := c.RegisterReflected("Reflected", newScalar("string"), reflect.TypeFor[rrWireB]()); err != nil {
		t.Fatal(err)
	}
	if got, ok := c.TypeOf("Reflected"); !ok || got != reflect.TypeFor[rrWireB]() {
		t.Fatalf("TypeOf(reflected) = %v, %v", got, ok)
	}
	// A component with no type binding has no answer.
	c.Add("Handmade", RawFragment(map[string]any{"type": "object"}))
	if _, ok := c.TypeOf("Handmade"); ok {
		t.Fatalf("a hand-assembled component has no wire type")
	}
	if _, ok := c.TypeOf("Nope"); ok {
		t.Fatalf("unknown name must report absent")
	}
	// A WRAPPER is not the component's type.
	c.RegisterWrapperType(reflect.TypeFor[Node[rrWireA]](), "Handmade")
	if _, ok := c.TypeOf("Handmade"); ok {
		t.Fatalf("the wrapper index must not answer TypeOf")
	}
	// Two types naming one component: the FIRST binding wins, every time.
	c.RegisterType(reflect.TypeFor[typeOfSecond](), "Thing")
	for range 20 {
		if got, _ := c.TypeOf("Thing"); got != reflect.TypeFor[rrWireA]() {
			t.Fatalf("TypeOf is not deterministic: %v", got)
		}
	}
}

// TestRefIntoAnotherDocumentNamesFix pins that a $ref into another document is
// refused where apidoc first sees it, with the working fix named: a
// RawFragment or Set $ref and an opaque fragment's when the fragment is built,
// a RefTo or Schema.Ref target holding a scheme, a path or a fragment when it
// is handed over. A same-document pointer that names no component keeps the
// name refusal at registration, whatever its rest holds, and "other.json"
// handed to RefTo is a component name.
func TestRefIntoAnotherDocumentNamesFix(t *testing.T) {
	const fix = `, which wireleaf does not resolve; copy that schema into the document with Components.Add(<Name>, RawFragment(...)) and reference it by name`
	panicText := func(fn func()) (got string) {
		defer func() { got = fmt.Sprint(recover()) }()
		fn()
		return ""
	}
	for _, ref := range []string{"https://example.com/s.json#/X", "other.json#/X", "other.json"} {
		q, _ := json.Marshal(ref)
		frag := `apidoc: fragment $ref ` + string(q) + ` points into another document` + fix
		for name, fn := range map[string]func(){
			"RawFragment": func() { RawFragment(map[string]any{"$ref": ref}) },
			"RawFragment property": func() {
				RawFragment(map[string]any{"type": "object", "properties": map[string]any{"p": map[string]any{"$ref": ref}}})
			},
			"Set": func() { RawFragment(map[string]any{"type": "object"}).Set("$ref", ref) },
		} {
			if got := panicText(fn); !strings.HasSuffix(got, frag) {
				t.Errorf("%s %s: panic = %q, want it to end with %q", name, ref, got, frag)
			}
		}
		opaque := `apidoc: opaque schema fragment $ref ` + string(q) + ` points into another document` + fix
		if got := panicText(func() { RawFragment(map[string]any{"$ref": ref, "if": map[string]any{}}) }); got != opaque {
			t.Errorf("opaque RawFragment %s: panic = %q, want %q", ref, got, opaque)
		}
		for _, raw := range []string{`{"$ref":` + string(q) + `}`, `{"not":{"anyOf":[{"$ref":"#/components/schemas/A"},{"$ref":` + string(q) + `}]}}`} {
			if _, err := OpaqueFragment(json.RawMessage(raw)); err == nil || err.Error() != opaque {
				t.Errorf("OpaqueFragment %s: err = %v, want %q", raw, err, opaque)
			}
		}
	}

	for _, ref := range []string{"https://example.com/s.json#/X", "other.json#/X", "urn:x", "dir/other.json"} {
		tail := `: invalid component name "` + ref + `": a $ref into another document` + fix
		for name, fn := range map[string]func(){
			"RefTo": func() { RefTo(ref) },
			"Ref": func() {
				RawFragment(map[string]any{"type": "object", "properties": map[string]any{"p": map[string]any{"type": "string"}}}).Ref("p", ref)
			},
		} {
			want := `apidoc: RefTo` + tail
			if name == "Ref" {
				want = `apidoc: Ref("p")` + tail
			}
			if got := panicText(fn); got != want {
				t.Errorf("%s %s: panic = %q, want %q", name, ref, got, want)
			}
		}
	}

	for ref, name := range map[string]string{
		"#/definitions/X":            "#/definitions/X",
		RefPrefix + "A/properties/b": "A/properties/b",
		RefPrefix + "a:b":            "a:b",
		RefPrefix + "other.json#/X":  "other.json#/X",
	} {
		err := NewComponents().RegisterReflected("Holder", RawFragment(map[string]any{"$ref": ref}).IR(), nil)
		if want := `apidoc: component "Holder": $ref: invalid component name "` + name + `": want ^[a-zA-Z0-9._-]+$`; err == nil || err.Error() != want {
			t.Errorf("%s: err = %v, want %q", ref, err, want)
		}
	}
	opaque, err := OpaqueFragment(json.RawMessage(`{"not":{"$ref":"#/definitions/X"}}`))
	if err != nil {
		t.Fatalf("OpaqueFragment: %v", err)
	}
	c := NewComponents()
	c.Add("Holder", opaque)
	if err := c.Verify(); err == nil || err.Error() != `apidoc: 1 unresolved $ref(s): Holder -> #/definitions/X` {
		t.Errorf("opaque #/definitions/X: Verify = %v", err)
	}

	if got := RefTo("other.json").Map()["$ref"]; got != RefPrefix+"other.json" {
		t.Errorf(`RefTo("other.json") = %v, want a component reference`, got)
	}
}

// TestCopiedSchemaResolves pins the fix a refused $ref into another document
// names: the schema copied in under a component name resolves from a typed
// $ref, an opaque fragment's and RefTo alike.
func TestCopiedSchemaResolves(t *testing.T) {
	c := NewComponents()
	c.Add("Ext", RawFragment(map[string]any{"type": "object", "properties": map[string]any{"a": map[string]any{"type": "string"}}}))
	c.Add("Typed", RawFragment(map[string]any{"type": "object", "properties": map[string]any{"e": map[string]any{"$ref": RefPrefix + "Ext"}}}))
	opaque, err := OpaqueFragment(json.RawMessage(`{"not":{"$ref":"#/components/schemas/Ext"}}`))
	if err != nil {
		t.Fatalf("OpaqueFragment: %v", err)
	}
	c.Add("Opaque", opaque)
	c.Add("Named", RefTo("Ext"))
	if err := c.Verify(); err != nil {
		t.Errorf("Verify = %v, want nil", err)
	}
}
