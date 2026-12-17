package huma

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/adapters/huma/internal/collide"
	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

type BridgeAux struct {
	Label string `json:"label"`
}

type BridgeBody struct {
	ID    string      `json:"id"`
	Aux   BridgeAux   `json:"aux"`
	Extra *BridgeAux  `json:"extra,omitempty"`
	Tags  []string    `json:"tags,omitempty"`
	When  time.Time   `json:"when"`
	List  []BridgeAux `json:"list,omitempty"`
}

type BridgeOther struct {
	N int `json:"n"`
}

// AppOwned is the wire type behind a hand-assembled component.
type AppOwned struct {
	ID string `json:"id"`
}

// newTestBridge wires a bridge over a fresh Components and the REAL reflector:
// reflector integration is the point of the adapter suite.
func newTestBridge() (*Registry, *apidoc.Components) {
	c := apidoc.NewComponents()
	return NewRegistry(c, &reflector.Reflector{}).(*Registry), c
}

// A type huma has never seen is reflected on demand, and EVERY component the
// reflector returned — the top and its auxiliaries — lands in the shared set.
func TestBridgeReflectsOnDemand(t *testing.T) {
	b, c := newTestBridge()
	s := b.Schema(reflect.TypeFor[BridgeBody](), true, "body")
	if s.Ref != apidoc.RefPrefix+"BridgeBody" {
		t.Fatalf("ref = %q", s.Ref)
	}
	m := b.Map()
	for _, want := range []string{"BridgeBody", "BridgeAux"} {
		if _, ok := m[want]; !ok {
			t.Fatalf("component %q missing from %v", want, keysOf(m))
		}
	}
	if err := c.Verify(); err != nil {
		t.Fatalf("shared set does not verify: %v", err)
	}
	// The type index is filled, so a later BuildInto/RegisterNode sees it.
	if name, ok := c.TypeName(reflect.TypeFor[BridgeBody]()); !ok || name != "BridgeBody" {
		t.Fatalf("type index = %q, %v", name, ok)
	}
}

// The same type is asked for many times over a document's assembly: an
// identical re-registration is a no-op, not a duplicate-name panic.
func TestBridgeIdempotentReRequest(t *testing.T) {
	b, c := newTestBridge()
	first := b.Schema(reflect.TypeFor[BridgeBody](), false, "body")
	second := b.Schema(reflect.TypeFor[BridgeBody](), false, "body")
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("second call differs")
	}
	if n := len(b.Map()); n != len(b.Map()) || n == 0 {
		t.Fatalf("unstable component set")
	}
	if err := c.Verify(); err != nil {
		t.Fatal(err)
	}
}

// A name the APPLICATION registered first is not automatically a conflict: what
// decides is the IR. An identical schema is an idempotent re-request (the
// application and the reflector simply agree about the type); a different one is
// two writers for one fact and must stop assembly.
func TestBridgeSharedNameIdempotentVsConflicting(t *testing.T) {
	// Identical: seed the component with the very IR the reflector produces.
	{
		b, c := newTestBridge()
		comps, err := (&reflector.Reflector{}).ReflectComponents(
			[]reflect.Type{reflect.TypeFor[BridgeOther]()}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.RegisterReflected("BridgeOther", comps["BridgeOther"], nil); err != nil {
			t.Fatal(err)
		}
		s := b.Schema(reflect.TypeFor[BridgeOther](), true, "other")
		if s.Ref != apidoc.RefPrefix+"BridgeOther" {
			t.Fatalf("ref = %q", s.Ref)
		}
		if n := len(b.Map()); n != 1 {
			t.Fatalf("an identical re-registration must not add a component: %v", keysOf(b.Map()))
		}
		if err := c.Verify(); err != nil {
			t.Fatal(err)
		}
	}
	// Different: another writer already owns the name.
	{
		b, c := newTestBridge()
		c.Add("BridgeOther", apidoc.RawFragment(map[string]any{"type": "string"}))
		assertPanics(t, func() { b.Schema(reflect.TypeFor[BridgeOther](), true, "other") })
	}
}

// allowRef picks between a reference and the full converted schema.
func TestBridgeAllowRef(t *testing.T) {
	b, _ := newTestBridge()
	ref := b.Schema(reflect.TypeFor[BridgeAux](), true, "aux")
	if ref.Ref == "" || ref.Type != "" {
		t.Fatalf("allowRef=true must yield a bare $ref, got %#v", ref)
	}
	full := b.Schema(reflect.TypeFor[BridgeAux](), false, "aux")
	if full.Ref != "" || full.Type != "object" || full.Properties["label"] == nil {
		t.Fatalf("allowRef=false must yield the full schema, got %#v", full)
	}
}

// SchemaFromRef / TypeFromRef / Map round-trip.
func TestBridgeRefRoundTrip(t *testing.T) {
	b, _ := newTestBridge()
	ref := b.Schema(reflect.TypeFor[BridgeBody](), true, "body")
	s := b.SchemaFromRef(ref.Ref)
	if s == nil || s.Type != "object" {
		t.Fatalf("SchemaFromRef = %#v", s)
	}
	if got := b.TypeFromRef(ref.Ref); got != reflect.TypeFor[BridgeBody]() {
		t.Fatalf("TypeFromRef = %v", got)
	}
	if b.SchemaFromRef("#/nope/Thing") != nil || b.SchemaFromRef(apidoc.RefPrefix+"Nope") != nil {
		t.Fatalf("unknown refs must resolve to nil")
	}
	// An auxiliary carries its owning type too: huma needs one back for any
	// component it serves as a response body, and a nested struct here is a
	// body of its own elsewhere.
	if got := b.TypeFromRef(apidoc.RefPrefix + "BridgeAux"); got != reflect.TypeFor[BridgeAux]() {
		t.Fatalf("auxiliary type = %v", got)
	}
	if _, ok := b.Map()["BridgeBody"]; !ok {
		t.Fatalf("Map missing the top component")
	}
}

// Non-struct types never become components: huma generates them inline, and the
// bridge stays out of the reflector's way (it only reflects structs).
func TestBridgeInlinesNonComponentTypes(t *testing.T) {
	b, c := newTestBridge()
	if s := b.Schema(reflect.TypeFor[string](), true, "s"); s.Type != "string" {
		t.Fatalf("string = %#v", s)
	}
	if s := b.Schema(reflect.TypeFor[time.Time](), true, "t"); s.Type != "string" || s.Format != "date-time" {
		t.Fatalf("time.Time = %#v", s)
	}
	if s := b.Schema(reflect.TypeFor[[]BridgeAux](), true, "list"); s.Type != "array" || s.Items.Ref != apidoc.RefPrefix+"BridgeAux" {
		t.Fatalf("[]BridgeAux = %#v", s)
	}
	// The element type still landed in the shared set.
	if _, ok := b.Map()["BridgeAux"]; !ok {
		t.Fatalf("element component not registered")
	}
	if err := c.Verify(); err != nil {
		t.Fatal(err)
	}
}

// A pointer decays to its element, and an alias redirects.
func TestBridgePointerAndAlias(t *testing.T) {
	b, _ := newTestBridge()
	if s := b.Schema(reflect.TypeFor[*BridgeAux](), true, "aux"); s.Ref != apidoc.RefPrefix+"BridgeAux" {
		t.Fatalf("pointer = %#v", s)
	}
	b.RegisterTypeAlias(reflect.TypeFor[BridgeOther](), reflect.TypeFor[BridgeAux]())
	if s := b.Schema(reflect.TypeFor[BridgeOther](), true, "other"); s.Ref != apidoc.RefPrefix+"BridgeAux" {
		t.Fatalf("alias = %#v", s)
	}
}

// MarshalJSON is how huma serves components/schemas: it must emit every
// component in the shared set, the bridge's and the application's alike, with
// the same key set a plain huma registry would have produced for its own.
func TestBridgeMarshalJSONEmitsEveryComponent(t *testing.T) {
	b, c := newTestBridge()
	b.Schema(reflect.TypeFor[BridgeBody](), true, "body")
	c.Add("AppOwned", apidoc.RawFragment(map[string]any{"type": "object"}))

	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"BridgeBody", "BridgeAux", "AppOwned"} {
		if _, ok := got[want]; !ok {
			t.Fatalf("component %q missing from the marshalled registry: %s", want, raw)
		}
	}
	if len(got) != len(b.Map()) {
		t.Fatalf("MarshalJSON and Map disagree: %d vs %d", len(got), len(b.Map()))
	}
	// The wireleaf side of the doc is shaped like huma's own: the reference form
	// a mapRegistry produces for the same nested type is what the bridge emits.
	var body struct {
		Properties map[string]struct {
			Ref string `json:"$ref"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(got["BridgeBody"], &body); err != nil {
		t.Fatal(err)
	}
	if body.Properties["aux"].Ref != apidoc.RefPrefix+"BridgeAux" {
		t.Fatalf("nested component is not referenced: %s", got["BridgeBody"])
	}
}

// An application-registered component reaches huma as a TYPED schema — the
// shared set holds IR whoever wrote it, so huma can validate against it exactly
// as against a reflected one — PROVIDED its wire type is bound, which is what
// lets huma serve it in response position (see schemaFor). Only a genuinely
// opaque component rides the Extensions bridge.
func TestBridgeServesApplicationComponentsTyped(t *testing.T) {
	b, c := newTestBridge()
	c.Add("AppOwned", apidoc.RawFragment(map[string]any{
		"type":       "object",
		"properties": map[string]any{"id": map[string]any{"type": "string"}},
		"required":   []any{"id"},
	}))
	c.RegisterType(reflect.TypeFor[AppOwned](), "AppOwned")
	s := b.SchemaFromRef(apidoc.RefPrefix + "AppOwned")
	if s == nil {
		t.Fatalf("application component not visible to huma")
	}
	if s.Type != "object" || s.Properties["id"] == nil || len(s.Extensions) != 0 {
		t.Fatalf("application component is not typed: %#v", s)
	}
	// Typed means ENFORCED: the required property is validated, which the
	// Extensions bridge cannot do.
	res := &humav2.ValidateResult{}
	humav2.Validate(b, s, humav2.NewPathBuffer([]byte(""), 0), humav2.ModeWriteToServer, map[string]any{}, res)
	if len(res.Errors) == 0 {
		t.Fatalf("an application component must validate like any other")
	}

	// A genuinely opaque component still comes through byte for byte.
	opaque, err := apidoc.OpaqueFragment(json.RawMessage(`{"if":{"type":"string"},"then":{"maxLength":3}}`))
	if err != nil {
		t.Fatal(err)
	}
	c.Add("AppOpaque", opaque)
	raw, err := json.Marshal(b.SchemaFromRef(apidoc.RefPrefix + "AppOpaque"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"if":{"type":"string"},"then":{"maxLength":3}}` {
		t.Fatalf("opaque component lost: %s", raw)
	}
}

func TestNewRegistryRejectsNilArguments(t *testing.T) {
	assertPanics(t, func() { NewRegistry(nil, &reflector.Reflector{}) })
	assertPanics(t, func() { NewRegistry(apidoc.NewComponents(), nil) })
}

func keysOf(m map[string]*humav2.Schema) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// BridgeEmbed is bound in the shared set under a name that is NOT its Go type
// name — the normal case for a graph node (Book vs BookWire) — and BridgeHost
// nests it.
type BridgeEmbed struct {
	URL string `json:"url"`
}

type BridgeHost struct {
	ID    string      `json:"id"`
	Embed BridgeEmbed `json:"embed"`
}

// A nested type the set already binds under its own component name is
// referenced under THAT name: the reflector must not rename it after its Go
// type, and the set's component stays the authority (it is not re-registered).
func TestBridgeNestedTypeKeepsExistingBinding(t *testing.T) {
	b, c := newTestBridge()
	c.Add("BridgeEmbedNode", apidoc.RawFragment(map[string]any{"type": "object", "description": "graph-owned"}))
	c.RegisterType(reflect.TypeFor[BridgeEmbed](), "BridgeEmbedNode")

	s := b.Schema(reflect.TypeFor[BridgeHost](), true, "body")
	if s.Ref != apidoc.RefPrefix+"BridgeHost" {
		t.Fatalf("ref = %q", s.Ref)
	}
	m := b.Map()
	if got := keysOf(m); len(got) != 2 {
		t.Fatalf("components = %v, want [BridgeEmbedNode BridgeHost]", got)
	}
	if got := m["BridgeHost"].Properties["embed"].Ref; got != apidoc.RefPrefix+"BridgeEmbedNode" {
		t.Fatalf("embed ref = %q, want the bound name", got)
	}
	if got := m["BridgeEmbedNode"].Description; got != "graph-owned" {
		t.Fatalf("the set's component was replaced: %+v", m["BridgeEmbedNode"])
	}
	if err := c.Verify(); err != nil {
		t.Fatal(err)
	}
}

// bridgeBase holds BridgeEmbed in an unexported embedded struct whose fields
// encoding/json promotes.
type bridgeBase struct {
	Embed BridgeEmbed `json:"embed"`
}

type BridgeHostEmbedded struct {
	bridgeBase
	ID string `json:"id"`
}

// bookBase holds BookWire, a node's wire type, in an unexported embedded
// struct whose fields encoding/json promotes.
type bookBase struct {
	Book BookWire `json:"book"`
}

type BookHostEmbedded struct {
	bookBase
	ID string `json:"id"`
}

// A type the set binds under a name of its own keeps that binding when a body
// reaches it through an unexported embedded struct, bound with RegisterType or
// as a node's wire type with RegisterNode: the set's component stays the
// authority over the raw form the reflector emits under the bound name.
func TestBridgeNestedTypeKeepsExistingBindingThroughUnexportedEmbed(t *testing.T) {
	for name, c := range map[string]struct {
		bind       func(*apidoc.Components)
		host       reflect.Type
		field, ref string
	}{
		"RegisterType": {func(c *apidoc.Components) { c.RegisterType(reflect.TypeFor[BridgeEmbed](), "BridgeEmbedNode") },
			reflect.TypeFor[BridgeHostEmbedded](), "embed", "BridgeEmbedNode"},
		"RegisterNode": {func(c *apidoc.Components) { RegisterNode[BookWire](c, "BookNode") },
			reflect.TypeFor[BookHostEmbedded](), "book", "BookNode"},
	} {
		t.Run(name, func(t *testing.T) {
			b, set := newTestBridge()
			set.Add(c.ref, apidoc.RawFragment(map[string]any{"type": "object", "description": "graph-owned"}))
			c.bind(set)
			if s := b.Schema(c.host, true, "body"); s.Ref != apidoc.RefPrefix+c.host.Name() {
				t.Fatalf("ref = %q", s.Ref)
			}
			m := b.Map()
			if got := keysOf(m); len(got) != 2 {
				t.Fatalf("components = %v, want [%s %s]", got, c.ref, c.host.Name())
			}
			if got := m[c.host.Name()].Properties[c.field].Ref; got != apidoc.RefPrefix+c.ref {
				t.Fatalf("%s ref = %q, want the bound name", c.field, got)
			}
			if got := m[c.ref].Description; got != "graph-owned" {
				t.Fatalf("the set's component was replaced: %+v", m[c.ref])
			}
			if err := set.Verify(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// BridgeArmPet reaches BridgeEmbed only as a oneOf template arm.
type BridgeArmPet struct{ Name string }

func (BridgeArmPet) JSONSchemaOneOf() []any { return []any{BridgeEmbed{}} }

type BridgeArmHost struct {
	P BridgeArmPet `json:"p"`
}

// A type the set binds under a name of its own keeps that binding when a body
// reaches it only as a oneOf template arm, which no walk of the body finds:
// the arm is a $ref to the bound name and the set's component is kept.
func TestBridgeNestedTypeKeepsExistingBindingThroughTemplateArm(t *testing.T) {
	b, set := newTestBridge()
	set.Add("BridgeEmbedNode", apidoc.RawFragment(map[string]any{"type": "object", "description": "graph-owned"}))
	set.RegisterType(reflect.TypeFor[BridgeEmbed](), "BridgeEmbedNode")
	if s := b.Schema(reflect.TypeFor[BridgeArmHost](), true, "body"); s.Ref != apidoc.RefPrefix+"BridgeArmHost" {
		t.Fatalf("ref = %q", s.Ref)
	}
	m := b.Map()
	if got := keysOf(m); len(got) != 3 {
		t.Fatalf("components = %v, want [BridgeArmHost BridgeArmPet BridgeEmbedNode]", got)
	}
	if got := m["BridgeArmHost"].Properties["p"].Ref; got != apidoc.RefPrefix+"BridgeArmPet" {
		t.Fatalf("p ref = %q", got)
	}
	if arms := m["BridgeArmPet"].OneOf; len(arms) != 1 || arms[0].Ref != apidoc.RefPrefix+"BridgeEmbedNode" {
		t.Fatalf("BridgeArmPet oneOf = %+v, want one $ref to the bound name", arms)
	}
	if got := m["BridgeEmbedNode"].Description; got != "graph-owned" {
		t.Fatalf("the set's component was replaced: %+v", m["BridgeEmbedNode"])
	}
	if err := set.Verify(); err != nil {
		t.Fatal(err)
	}
}

type bodyOut[B any] struct{ Body B }

// A type that declares a trivial schema gets its own component when it is
// requested as a slice-element body; a same-named component already owned by
// another type is a name collision.
func TestTrivialSchemaBodyPanicNamesTheCause(t *testing.T) {
	cfg := NewConfig("t", "1")
	_, api := humatest.New(t, cfg)
	getBody[[]collide.Addr](api, "/addrs")
	c := BridgeOf(cfg.OpenAPI).Components()
	if got, _ := c.TypeOf("Addr"); got != reflect.TypeFor[collide.Addr]() {
		t.Fatalf("TypeOf(Addr) = %v, want %v", got, reflect.TypeFor[collide.Addr]())
	}
	addr, ok := c.Get("Addr")
	if !ok {
		t.Fatal("no Addr component")
	}
	if got, err := json.Marshal(addr.IR()); err != nil || string(got) != `{"type":"string"}` {
		t.Fatalf("Addr = %s (%v), want the declared string", got, err)
	}

	// An auxiliary "Addr" owned by another type must not lend collide.Addr its $ref.
	cfg = NewConfig("t", "1")
	_, api = humatest.New(t, cfg)
	getBody[ownerExposerFirst](api, "/owner")
	want := `adapters/huma: collide.Addr, whose component name is "Addr", a name the component set already gives a different schema ` +
		`(apidoc: component "Addr" re-registered with a different schema); ` + eitherClashFix("collide.Addr", "huma.Addr")
	var msg string
	func() {
		defer func() { msg = fmt.Sprint(recover()) }()
		getBody[[]collide.Addr](api, "/addrs")
	}()
	if msg != want {
		t.Fatalf("panic:\n got  %s\n want %s", msg, want)
	}
}

// Ünit's name lies outside the OpenAPI component-key alphabet.
type Ünit struct {
	N int `json:"n"`
}

// A body type whose name the component set cannot take panics at registration
// instead of emitting a key that breaks every $ref to it.
func TestBodyNameOutsideAlphabetPanics(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	var msg string
	func() {
		defer func() { msg = fmt.Sprint(recover()) }()
		getBody[Ünit](api, "/unit")
	}()
	const want = `adapters/huma: reflecting huma.Ünit into component "Ünit": reflector: type huma.Ünit: apidoc: invalid component name "Ünit": want ^[a-zA-Z0-9._-]+$; give the type a valid component name through ReflectComponents' overrides or a Components.RegisterType binding`
	if msg != want {
		t.Errorf("panic:\n got  %s\n want %s", msg, want)
	}
}

type Addr struct {
	Street string `json:"street"`
	City   string `json:"city"`
}

// The inlined collide.Addr comes first, so walk order cannot pick the owner.
type ownerExposerFirst struct {
	A collide.Addr `json:"a"`
	B Addr         `json:"b"`
}

type ownerStructFirst struct {
	B Addr         `json:"b"`
	A collide.Addr `json:"a"`
}

func getBody[B any](api humatest.TestAPI, path string) {
	humav2.Register(api, humav2.Operation{OperationID: "get" + strings.ReplaceAll(path, "/", "-"), Method: http.MethodGet, Path: path},
		func(context.Context, *struct{}) (*bodyOut[B], error) { return &bodyOut[B]{}, nil })
}

func TestAuxOwnerIsTheDefinedType(t *testing.T) {
	cfg := NewConfig("t", "1")
	_, api := humatest.New(t, cfg)
	c := BridgeOf(cfg.OpenAPI).Components()
	getBody[ownerExposerFirst](api, "/owner")

	if n, ok := c.TypeName(reflect.TypeFor[Addr]()); !ok || n != "Addr" {
		t.Fatalf("TypeName(Addr) = %q, %v; want \"Addr\", true", n, ok)
	}
	if n, ok := c.TypeName(reflect.TypeFor[collide.Addr]()); ok {
		t.Fatalf("collide.Addr is bound to %q; the reflector inlines it", n)
	}
	if got, _ := c.TypeOf("Addr"); got != reflect.TypeFor[Addr]() {
		t.Fatalf("TypeOf(Addr) = %v, want %v", got, reflect.TypeFor[Addr]())
	}
}

func TestAuxOwnerSurvivesLaterRegistrations(t *testing.T) {
	cfg := NewConfig("t", "1")
	_, api := humatest.New(t, cfg)
	getBody[ownerExposerFirst](api, "/owner")
	// An unrecovered panic in humav2.Register would kill the test binary.
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("second registration panicked: %v", r)
			}
		}()
		getBody[ownerStructFirst](api, "/struct")
	}()
	getBody[Addr](api, "/addr")

	doc := servedDoc(t, api)
	var node any = doc
	for _, k := range []string{"paths", "/addr", "get", "responses", "200", "content", "application/json", "schema"} {
		m, ok := node.(map[string]any)
		if !ok {
			t.Fatalf("served document has no %q on the way to the /addr response schema", k)
		}
		node = m[k]
	}
	got, err := json.Marshal(node)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"$ref":"#/components/schemas/Addr"}`; string(got) != want {
		t.Fatalf("/addr response schema = %s, want %s", got, want)
	}
}

func TestAuxOwnerKeepsValidation(t *testing.T) {
	cfg := NewConfig("t", "1")
	_, api := humatest.New(t, cfg)
	humav2.Register(api, humav2.Operation{OperationID: "put-owner", Method: http.MethodPut, Path: "/owner"},
		func(_ context.Context, in *struct{ Body ownerExposerFirst }) (*bodyOut[ownerExposerFirst], error) {
			return &bodyOut[ownerExposerFirst]{Body: in.Body}, nil
		})

	resp := api.Put("/owner", map[string]any{"a": "x", "b": map[string]any{"street": "s"}})
	if resp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", resp.Code, resp.Body.String())
	}
	for _, want := range []string{"expected required property city to be present", "body.b"} {
		if !strings.Contains(resp.Body.String(), want) {
			t.Fatalf("body does not contain %q: %s", want, resp.Body.String())
		}
	}
}

// stubReflector answers its top type with the requested name plus aux, and any other type through solo.
type stubReflector struct {
	top  reflect.Type
	aux  map[string]*apidoc.IRNode
	solo func(reflect.Type) (map[string]*apidoc.IRNode, error)
}

func (s stubReflector) ReflectComponents(types []reflect.Type, overrides map[reflect.Type]string) (map[string]*apidoc.IRNode, error) {
	if types[0] != s.top {
		return s.solo(types[0])
	}
	// Keyed by the override: huma's namer gives OwnerExposerFirst, not the Go name.
	out := map[string]*apidoc.IRNode{overrides[s.top]: apidoc.RawFragment(map[string]any{"type": "object"}).IR()}
	for n, ir := range s.aux {
		out[n] = ir
	}
	return out, nil
}

func TestAuxOwnerUnresolvedBindsNone(t *testing.T) {
	x := apidoc.RawFragment(map[string]any{
		"type":       "object",
		"properties": map[string]any{"street": map[string]any{"type": "string"}},
	}).IR()
	for _, tc := range []struct {
		name string
		solo func(reflect.Type) (map[string]*apidoc.IRNode, error)
	}{
		{"both qualify", func(reflect.Type) (map[string]*apidoc.IRNode, error) {
			return map[string]*apidoc.IRNode{"Addr": x}, nil
		}},
		{"none qualify", func(reflect.Type) (map[string]*apidoc.IRNode, error) {
			return nil, errors.New("solo")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := apidoc.NewComponents()
			stub := stubReflector{
				top:  reflect.TypeFor[ownerExposerFirst](),
				aux:  map[string]*apidoc.IRNode{"Addr": x},
				solo: tc.solo,
			}
			b := NewRegistry(c, stub).(*Registry)
			b.Schema(reflect.TypeFor[ownerExposerFirst](), true, "")

			if got, ok := c.TypeOf("Addr"); ok {
				t.Fatalf("Addr is bound to %v; an ambiguous owner binds none", got)
			}
			s := b.Map()["Addr"]
			if s == nil || s.Type != "" || s.Extensions == nil {
				t.Fatalf("Addr is not served opaque: %+v", s)
			}
		})
	}
}

type Leaf struct {
	X int `json:"x"`
}

// leafHider declares its own schema, so the reflector never reaches the
// collide.Leaf it holds.
type leafHider struct {
	L collide.Leaf `json:"l"`
}

func (leafHider) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"string"}`), nil }

func (leafHider) MarshalJSON() ([]byte, error) { return []byte(`""`), nil }

// leafTextHider is written as its MarshalText string, so the reflector never
// reaches the collide.Leaf it holds.
type leafTextHider struct {
	L collide.Leaf `json:"l"`
}

func (leafTextHider) MarshalText() ([]byte, error) { return nil, nil }

type leafCodec []byte

func (leafCodec) MarshalJSON() ([]byte, error) { return []byte(`""`), nil }

// leafCodecHider is written through the MarshalJSON its embedded leafCodec
// promotes, so the reflector never reaches the collide.Leaf it holds.
type leafCodecHider struct {
	leafCodec
	L collide.Leaf `json:"l"`
}

type leafHiderBody struct {
	A Leaf      `json:"a"`
	H leafHider `json:"h"`
}

type leafTextHiderBody struct {
	A Leaf          `json:"a"`
	H leafTextHider `json:"h"`
}

type leafCodecHiderBody struct {
	A Leaf           `json:"a"`
	H leafCodecHider `json:"h"`
}

// TestOwnerSearchHiddenLeaf pins that a same-named type the reflector never
// reaches, which fails reflected alone, neither stops registration nor takes
// the owner from the reached one.
func TestOwnerSearchHiddenLeaf(t *testing.T) {
	for _, body := range []reflect.Type{
		reflect.TypeFor[leafHiderBody](),
		reflect.TypeFor[leafTextHiderBody](),
		reflect.TypeFor[leafCodecHiderBody](),
	} {
		t.Run(body.Name(), func(t *testing.T) {
			b, c := newTestBridge()
			b.Schema(body, true, "")
			if got, ok := c.TypeOf("Leaf"); !ok || got != reflect.TypeFor[Leaf]() {
				t.Fatalf("Leaf is bound to %v, %v, want huma.Leaf", got, ok)
			}
		})
	}
}

type Twin struct {
	X int `json:"x"`
}

// twinHider declares its own schema, so the reflector never reaches the
// collide.Twin it holds, which defines the same schema as Twin alone.
type twinHider struct {
	T collide.Twin `json:"t"`
}

func (twinHider) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"string"}`), nil }

func (twinHider) MarshalJSON() ([]byte, error) { return []byte(`""`), nil }

type twinHiderBody struct {
	A Twin      `json:"a"`
	H twinHider `json:"h"`
}

// TestOwnerSearchPrunesDeclaredSchema pins that the owner search does not
// look inside a type that declares its schema: the hidden twin would define
// Twin alone as well and leave the component without an owner.
func TestOwnerSearchPrunesDeclaredSchema(t *testing.T) {
	b, c := newTestBridge()
	b.Schema(reflect.TypeFor[twinHiderBody](), true, "")
	if got, ok := c.TypeOf("Twin"); !ok || got != reflect.TypeFor[Twin]() {
		t.Fatalf("Twin is bound to %v, %v, want huma.Twin", got, ok)
	}
	if s := b.Map()["Twin"]; s == nil || s.Type != "object" || s.Properties["x"] == nil {
		t.Fatalf("Twin is not served typed: %+v", s)
	}
}

type BookA struct {
	T string `json:"t"`
}

type BookB struct {
	T string `json:"t"`
}

type bookBHolder struct {
	B BookB `json:"b"`
}

func TestSecondTypeBoundToOneNameStaysValid(t *testing.T) {
	c := apidoc.NewComponents()
	c.Add("Book", apidoc.RawFragment(map[string]any{"type": "object"}))
	c.RegisterType(reflect.TypeFor[BookA](), "Book")
	c.RegisterType(reflect.TypeFor[BookB](), "Book")
	b := NewRegistry(c, &reflector.Reflector{}).(*Registry)

	b.Schema(reflect.TypeFor[bookBHolder](), true, "")
	holder := b.Map()["BookBHolder"]
	if holder == nil {
		t.Fatalf("BookBHolder component missing")
	}
	if got := holder.Properties["b"].Ref; got != apidoc.RefPrefix+"Book" {
		t.Fatalf("b ref = %q, want the bound Book", got)
	}
}

// A bound name under which the reflector emitted another schema than the
// set's, which no type bound to it defines alone, is refused even where no
// reached type defines it alone, naming the bound type as the other side since
// the bridge cannot name the definer; the set's own schema under that name
// keeps registering.
func TestReachedLookalikeWithoutDefinition(t *testing.T) {
	setError := apidoc.RawFragment(map[string]any{"type": "object"}).IR()
	reason := apidoc.RawFragment(map[string]any{
		"type":       "object",
		"properties": map[string]any{"reason": map[string]any{"type": "string"}},
	}).IR()
	registry := func(aux *apidoc.IRNode) (*apidoc.Components, *Registry) {
		c := apidoc.NewComponents()
		c.Add("Error", apidoc.RawFragment(map[string]any{"type": "object"}))
		c.RegisterType(noteErrorType, "Error")
		return c, NewRegistry(c, stubReflector{
			top:  reflect.TypeFor[collideHolder](),
			aux:  map[string]*apidoc.IRNode{"Error": aux},
			solo: func(reflect.Type) (map[string]*apidoc.IRNode, error) { return map[string]*apidoc.IRNode{}, nil },
		}).(*Registry)
	}
	t.Run("another schema", func(t *testing.T) {
		_, b := registry(reason)
		assertPanicsExactly(t, `adapters/huma: huma.collideHolder reaches a type whose component name is "Error", `+
			"a name the component set binds to another type; rename whichever of that type and huma.NoteError is yours, "+
			"or bind it to a component of its own with RegisterType and Add that component",
			func() { b.Schema(reflect.TypeFor[collideHolder](), true, "") })
	})
	t.Run("the set's schema", func(t *testing.T) {
		c, b := registry(setError)
		b.Schema(reflect.TypeFor[collideHolder](), true, "")
		if got, ok := c.Get("Error"); !ok || !reflect.DeepEqual(got.IR(), setError) {
			t.Fatalf("Error = %v, want the Added fragment", ok)
		}
	})
}

type PtrElemLeaf struct {
	A int `json:"a"`
}

type PtrElemBody struct {
	M map[string]*string `json:"m"`
	S []*string          `json:"s"`
	L []*PtrElemLeaf     `json:"l"`
}

type PtrElemIn struct{ Body PtrElemBody }

// servedProps decodes the properties of one served component; fetching the
// document forces the lazy component conversion.
func servedProps(t *testing.T, api humatest.TestAPI, comp string) map[string]any {
	t.Helper()
	resp := api.Get("/openapi.json")
	if resp.Code != http.StatusOK {
		t.Fatalf("GET /openapi.json: %d", resp.Code)
	}
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]any `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	s, ok := doc.Components.Schemas[comp]
	if !ok {
		t.Fatalf("no %s component served", comp)
	}
	return s.Properties
}

func TestPointerElementBodyServesAndValidates(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	var got *PtrElemBody
	humav2.Register(api, humav2.Operation{OperationID: "post-elem", Method: http.MethodPost, Path: "/elem"},
		func(_ context.Context, in *PtrElemIn) (*struct{}, error) {
			got = &in.Body
			return nil, nil
		})

	props := servedProps(t, api, "PtrElemBody")
	for _, c := range []struct{ prop, key, want string }{
		{"m", "additionalProperties", `{"type":["string","null"]}`},
		{"s", "items", `{"type":["string","null"]}`},
		{"l", "items", `{"anyOf":[{"$ref":"#/components/schemas/PtrElemLeaf"},{"enum":[null],"type":"null"}]}`},
	} {
		b, _ := json.Marshal(props[c.prop].(map[string]any)[c.key])
		if string(b) != c.want {
			t.Errorf("%s.%s = %s, want %s", c.prop, c.key, b, c.want)
		}
	}

	resp := api.Post("/elem", strings.NewReader(`{"m":{"k":null},"s":[null,"x"],"l":[{"a":1},null]}`))
	if resp.Code >= 300 {
		t.Fatalf("null elements: %d %s", resp.Code, resp.Body.String())
	}
	if got == nil {
		t.Fatal("handler was not called")
	}
	if _, ok := got.M["k"]; !ok || got.M["k"] != nil || got.S[0] != nil || got.L[1] != nil {
		t.Fatalf("handler did not receive the nil elements: %+v", got)
	}

	resp = api.Post("/elem", strings.NewReader(`{"m":{},"s":[1],"l":[]}`))
	if resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), `"location":"body.s[0]"`) {
		t.Fatalf("wrong element type: %d %s", resp.Code, resp.Body.String())
	}
}

type PtrElemStatus string

func (PtrElemStatus) Enum() []any { return []any{"a", "b"} }

type PtrElemPlainHolder struct {
	V PtrElemStatus `json:"v"`
}

type PtrElemPtrHolder struct {
	V []*PtrElemStatus `json:"v"`
}

func TestPointerElementSharedDefinitionRegistersTwice(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	humav2.Register(api, humav2.Operation{OperationID: "post-plain", Method: http.MethodPost, Path: "/plain"},
		func(context.Context, *struct{ Body PtrElemPlainHolder }) (*struct{}, error) { return nil, nil })
	humav2.Register(api, humav2.Operation{OperationID: "post-ptr", Method: http.MethodPost, Path: "/ptr"},
		func(context.Context, *struct{ Body PtrElemPtrHolder }) (*struct{}, error) { return nil, nil })
	if resp := api.Get("/openapi.json"); resp.Code != http.StatusOK {
		t.Fatalf("GET /openapi.json: %d", resp.Code)
	}
}

func TestPointerElementRequestBodyDocServes(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	humav2.Register(api, humav2.Operation{OperationID: "post-raw-elem", Method: http.MethodPost, Path: "/raw-elem"},
		func(context.Context, *struct{ RawBody []byte }) (*struct{}, error) { return nil, nil })
	ApplyRequestBodyDoc(api.OpenAPI(), http.MethodPost, "/raw-elem", reflect.TypeFor[PtrElemBody]())
	b, _ := json.Marshal(servedProps(t, api, "PtrElemBody")["s"])
	if want := `{"items":{"type":["string","null"]},"type":["array","null"]}`; string(b) != want {
		t.Errorf("s = %s, want %s", b, want)
	}
}

// servedComponent returns one served component's bytes, sorted by key as huma
// writes them; fetching the document forces the lazy component conversion.
func servedComponent(t *testing.T, api humatest.TestAPI, comp string) string {
	t.Helper()
	resp := api.Get("/openapi.json")
	if resp.Code != http.StatusOK {
		t.Fatalf("GET /openapi.json: %d", resp.Code)
	}
	var doc struct {
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	s, ok := doc.Components.Schemas[comp]
	if !ok {
		t.Fatalf("no %s component served", comp)
	}
	return string(s)
}

func registerBody[B any](api humav2.API, id, path string) {
	humav2.Register(api, humav2.Operation{OperationID: id, Method: http.MethodPost, Path: path},
		func(context.Context, *struct{ Body B }) (*struct{}, error) { return nil, nil })
}

type CodecOneOrMany []string

func (c *CodecOneOrMany) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*c = CodecOneOrMany{one}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(c))
}

type CodecMOnly []string

func (CodecMOnly) MarshalJSON() ([]byte, error) { return []byte(`"m"`), nil }

type CodecSym []string

func (c CodecSym) MarshalJSON() ([]byte, error) { return json.Marshal([]string(c)) }
func (c *CodecSym) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, (*[]string)(c))
}

type CodecOMBody struct{ CodecOneOrMany }
type CodecMOBody struct{ CodecMOnly }
type CodecRawBody struct{ json.RawMessage }
type CodecSymBody struct{ CodecSym }
type CodecFixedBody struct{ CodecSym }

func (CodecFixedBody) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"array","items":{"type":"string"}}`), nil
}

func TestEmbeddedCodecBodyServes(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	registerBody[CodecOMBody](api, "om", "/om")
	registerBody[CodecMOBody](api, "mo", "/mo")
	registerBody[CodecRawBody](api, "raw", "/raw")
	registerBody[CodecSymBody](api, "sym", "/sym")
	registerBody[CodecFixedBody](api, "fixed", "/fixed")
	for _, name := range []string{"CodecOMBody", "CodecMOBody", "CodecRawBody", "CodecSymBody"} {
		if got := servedComponent(t, api, name); got != `{}` {
			t.Errorf("%s served %s, want {}", name, got)
		}
	}
	if got, want := servedComponent(t, api, "CodecFixedBody"), `{"items":{"type":"string"},"type":"array"}`; got != want {
		t.Errorf("CodecFixedBody served %s, want %s", got, want)
	}
	for _, c := range []struct{ path, body string }{
		{"/om", `"a"`},
		{"/om", `["a"]`},
		{"/mo", `{"CodecMOnly":["a"]}`},
		{"/raw", `[1]`},
		{"/sym", `["a"]`},
		{"/fixed", `["a"]`},
	} {
		if resp := api.Post(c.path, strings.NewReader(c.body)); resp.Code >= 300 {
			t.Errorf("POST %s %s: %d %s", c.path, c.body, resp.Code, resp.Body.String())
		}
	}
}

type EmbStrs []string
type EmbDict map[string]int
type EmbSliceBody struct{ EmbStrs }
type EmbMapBody struct{ EmbDict }

func TestEmbeddedSliceBodyServesAndValidates(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	registerBody[EmbSliceBody](api, "slice", "/slice")
	registerBody[EmbMapBody](api, "map", "/map")
	for name, want := range map[string]string{
		"EmbSliceBody": `{"properties":{"EmbStrs":{"anyOf":[{"$ref":"#/components/schemas/EmbStrs"},{"enum":[null],"type":"null"}]}},"required":["EmbStrs"],"type":"object"}`,
		"EmbStrs":      `{"items":{"type":"string"},"type":"array"}`,
		"EmbMapBody":   `{"properties":{"EmbDict":{"anyOf":[{"$ref":"#/components/schemas/EmbDict"},{"enum":[null],"type":"null"}]}},"required":["EmbDict"],"type":"object"}`,
		"EmbDict":      `{"additionalProperties":{"format":"int64","type":"integer"},"type":"object"}`,
	} {
		if got := servedComponent(t, api, name); got != want {
			t.Errorf("%s served %s, want %s", name, got, want)
		}
	}
	for _, c := range []struct{ path, body string }{
		{"/slice", `{"EmbStrs":["a"]}`},
		{"/map", `{"EmbDict":{"k":1}}`},
	} {
		if resp := api.Post(c.path, strings.NewReader(c.body)); resp.Code >= 300 {
			t.Errorf("POST %s %s: %d %s", c.path, c.body, resp.Code, resp.Body.String())
		}
	}
	resp := api.Post("/slice", strings.NewReader(`["a"]`))
	if resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), "expected object") {
		t.Errorf("POST /slice [\"a\"]: %d %s", resp.Code, resp.Body.String())
	}
}

type DNCode string

func (DNCode) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["null","string"],"enum":["a","b"]}`), nil
}

type DNBox []DNCode

func (DNBox) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"array","items":{"$ref":"#/definitions/DNCode"}}`), nil
}

type DNPropBody struct {
	V DNCode `json:"v"`
}
type DNElemBody struct {
	V []DNCode `json:"v"`
}
type DNBoxBody struct {
	B DNBox `json:"b"`
}
type DNBoxCodeBody struct {
	B DNBox  `json:"b"`
	C DNCode `json:"c"`
}

func TestDeclaredNullComponentRegistersForBothReaches(t *testing.T) {
	for _, propFirst := range []bool{true, false} {
		_, api := humatest.New(t, NewConfig("t", "1"))
		if propFirst {
			registerBody[DNPropBody](api, "prop", "/prop")
			registerBody[DNElemBody](api, "elem", "/elem")
		} else {
			registerBody[DNElemBody](api, "elem", "/elem")
			registerBody[DNPropBody](api, "prop", "/prop")
		}
		if got, want := servedComponent(t, api, "DNCode"), `{"enum":["a","b"],"type":"string"}`; got != want {
			t.Errorf("propFirst=%v: DNCode served %s, want %s", propFirst, got, want)
		}
		b, _ := json.Marshal(servedProps(t, api, "DNElemBody")["v"].(map[string]any)["items"])
		if want := `{"anyOf":[{"$ref":"#/components/schemas/DNCode"},{"enum":[null],"type":"null"}]}`; string(b) != want {
			t.Errorf("propFirst=%v: DNElemBody.v.items = %s, want %s", propFirst, b, want)
		}
	}

	_, api := humatest.New(t, NewConfig("t", "1"))
	registerBody[DNBoxBody](api, "box", "/box")
	registerBody[DNBoxCodeBody](api, "boxcode", "/boxcode")
	if got, want := servedComponent(t, api, "DNBox"), `{"items":{"$ref":"#/components/schemas/DNCode"},"type":"array"}`; got != want {
		t.Errorf("DNBox served %s, want %s", got, want)
	}
}

type GenOpt[T any] struct {
	V T `json:"v"`
}

type GenOptBody struct {
	A GenOpt[string]  `json:"a"`
	B GenOpt[*string] `json:"b"`
}

// A pointer type argument names its own component, apart from the value one.
func TestGenericPointerArgumentGetsItsOwnComponent(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	registerBody[GenOptBody](api, "post-opts", "/opts")
	props := servedProps(t, api, "GenOptBody")
	for p, want := range map[string]string{"a": "GenOptString", "b": "GenOptPtrString"} {
		ref, _ := props[p].(map[string]any)["$ref"].(string)
		name, ok := strings.CutPrefix(ref, "#/components/schemas/")
		if !ok || name != want {
			t.Fatalf("%s = %v, want a $ref to %s", p, props[p], want)
		}
		servedProps(t, api, name)
	}
}

type GenPage[T any] struct {
	Items []T `json:"items"`
}

type GenLeaf struct {
	A int `json:"a"`
}

type GenPageBody struct {
	P GenPage[GenLeaf] `json:"p"`
}

// GenPageGenLeaf is a plain type named like GenPage[GenLeaf]'s component.
type GenPageGenLeaf struct {
	X string `json:"x"`
}

// A generic auxiliary is owned by its instantiation, found under the sanitised
// name the reflector gives it, so it is served typed and validated.
func TestGenericAuxiliaryOwner(t *testing.T) {
	page := reflect.TypeFor[GenPage[GenLeaf]]()

	cfg := NewConfig("t", "1")
	_, api := humatest.New(t, cfg)
	c := BridgeOf(cfg.OpenAPI).Components()
	humav2.Register(api, humav2.Operation{OperationID: "put-page", Method: http.MethodPut, Path: "/page"},
		func(_ context.Context, in *struct{ Body GenPageBody }) (*bodyOut[GenPageBody], error) {
			return &bodyOut[GenPageBody]{Body: in.Body}, nil
		})
	if got, _ := c.TypeOf("GenPageGenLeaf"); got != page {
		t.Fatalf("TypeOf(GenPageGenLeaf) = %v, want %v", got, page)
	}
	resp := api.Put("/page", map[string]any{"p": map[string]any{"items": []any{map[string]any{"a": "x"}}}})
	if resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), "body.p.items[0].a") {
		t.Fatalf("status = %d, want 422 naming body.p.items[0].a: %s", resp.Code, resp.Body.String())
	}

	// The sanitised name bound to another type panics, as a plain name does.
	cfg = NewConfig("t", "1")
	_, api = humatest.New(t, cfg)
	getBody[GenPageGenLeaf](api, "/plain")
	assertPanicsWith(t, `whose component name is "GenPageGenLeaf", a name the component set binds to another type`,
		func() { getBody[GenPageBody](api, "/page") })

	// The remedy: the instantiation bound under a distinct name, next to its
	// component, which the bridge $refs and never registers itself.
	cfg = NewConfig("t", "1")
	_, api = humatest.New(t, cfg)
	c = BridgeOf(cfg.OpenAPI).Components()
	getBody[GenPageGenLeaf](api, "/plain")
	c.RegisterType(page, "GenLeafPage")
	c.Add("GenLeafPage", reflector.ReflectType(page))
	getBody[GenPageBody](api, "/page")
	if ref, _ := servedProps(t, api, "GenPageBody")["p"].(map[string]any)["$ref"].(string); ref != "#/components/schemas/GenLeafPage" {
		t.Fatalf("p = %q, want a $ref to GenLeafPage", ref)
	}
	if err := c.Verify(); err != nil {
		t.Fatal(err)
	}
}
