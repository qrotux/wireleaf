package huma

// registry.go — the read-write humav2.Registry bridge.
//
// wireleaf is the schema authority: huma keeps no schema map of its own. Every schema huma asks for is answered from the shared
// apidoc.Components — either a component wireleaf already owns, or one produced
// on demand by the canonical reflector and registered INTO the shared set. That
// is what makes huma-originated types (ErrorModel, input structs, nested body
// types) part of the same document as the graph-derived components.
//
// The shared set holds TYPED IR on both sides of the bridge: components enter
// through apidoc.Components.RegisterReflected (which owns idempotence — an
// identical re-registration is a no-op, a conflicting one an error) and are read
// back through Components.Get. There is no bridge-side shadow of the entries and
// no map round trip in either direction.
//
// BOUNDARY IDIOM — non-struct types. A type wireleaf does not model as a
// component (a scalar, slice, map, time.Time, url.URL, or anything providing its
// own schema) is generated as huma's own SchemaFromType generates it, with
// slices, arrays and maps built here so each element is met at its position
// (see inline), and nested component-worthy types still land in the shared set.
// That path is huma's, not wireleaf's, except where encoding/json writes
// otherwise: an integer kind's format and range (see sizedInteger), a scalar,
// byte type or container with a write method visible at its position (see
// scalar, byteArray and inline), a struct, the plain string of a text writer
// or else the reflector's form at its position (see heldStruct), and null,
// which a nil-able slice, map or []byte admits unless a visible method writes
// it and an array admits only through a pointer, so huma's
// DefaultArrayNullable is INERT against the bridge for those and for a
// substitute's As, as FieldsOptionalByDefault is below. A parameter keeps its
// kind (see kindOf); a SchemaProvider, SchemaTransformer or unmarshal-only
// codec type keeps huma's answer, except where kindOverText says encoding/json
// reads or writes its kind, and so does a struct asked for under Register as
// a response header or a text form field, which huma formats itself.
//
// LIMITATION — huma's registryConfig (Config.AllowAdditionalPropertiesByDefault,
// Config.FieldsOptionalByDefault) is applied by huma only to its own
// *mapRegistry, so both options are silently INERT against this bridge:
// additional-properties and required-ness are the canonical reflector's verdict,
// and NewConfig exposes neither option.
//
// NOTE — by default the canonical reflector does NOT emit
// "additionalProperties": false, while stock huma does for structs, so a body
// validated by wireleaf's components accepts unknown properties where stock huma
// would have rejected them. reflector.Reflector.CloseObjects turns it on.

import (
	"encoding"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	humav2 "github.com/danielgtaylor/huma/v2"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/jsonshape"
	"github.com/qrotux/wireleaf/reflector"
)

var (
	timeType              = reflect.TypeFor[time.Time]()
	urlType               = reflect.TypeFor[url.URL]()
	cookieType            = reflect.TypeFor[http.Cookie]()
	stringType            = reflect.TypeFor[string]()
	schemaProviderType    = reflect.TypeFor[humav2.SchemaProvider]()
	schemaTransformerType = reflect.TypeFor[humav2.SchemaTransformer]()
	textUnmarshalerType   = reflect.TypeFor[encoding.TextUnmarshaler]()
	errorType             = reflect.TypeFor[error]()
)

// Registry bridges huma's schema registry onto a shared apidoc.Components plus
// the canonical reflector.
//
// CONCURRENCY. Registration (Schema, RegisterTypeAlias) happens at startup
// wiring time and is NOT safe to run concurrently with itself. Serving is not
// read-only, though: SchemaFromRef is on huma's request-validation path and
// populates a lazy conversion cache, so it can run from many request goroutines
// at once. The maps it touches — converted (written by schemaFor) and types
// (read by TypeFromRef) — are therefore guarded by mu. aliases is
// registration-time only (written by RegisterTypeAlias, read by Schema) and
// stays unguarded, as does the shared *apidoc.Components, which is likewise
// only written during wiring and only read while serving.
type Registry struct {
	c *apidoc.Components
	r apidoc.Reflector

	// mu guards converted and types — the two maps that a request-time
	// SchemaFromRef can reach. See the CONCURRENCY note above.
	mu sync.RWMutex

	// types is the component name → owning Go type index behind TypeFromRef. It
	// covers everything THIS bridge registered, auxiliaries included;
	// application-registered components are found through the shared index
	// instead (Components.TypeOf). GUARDED by mu: written at registration time,
	// read on the request path through schemaFor.
	types map[string]reflect.Type
	// aliases implements RegisterTypeAlias. UNGUARDED: registration-time only.
	aliases map[reflect.Type]reflect.Type
	// converted caches the huma form per component name — SchemaFromRef is on
	// huma's request-validation hot path. A component's content never changes
	// once registered (Add rejects a duplicate, RegisterReflected requires an
	// identical IR), so the cache needs no invalidation. GUARDED by mu: this is
	// the one map written while serving.
	converted map[string]*humav2.Schema
	// inlining holds the substituted types being described by their As.
	// UNGUARDED: registration-time only.
	inlining map[reflect.Type]bool
	// notSelfHeld holds the types assertNotSelfHeld has cleared on each side,
	// with every struct each reaches on the request side: a struct whose field
	// holds itself is cleared for a response only. UNGUARDED:
	// registration-time only.
	notSelfHeld map[heldSide]bool
	// reqBody and respBody are the Body types of the operation Register is
	// registering that huma asks for, nil outside it and once asked; see
	// Schema. UNGUARDED: registration-time only.
	reqBody, respBody reflect.Type
	// response is set while Schema answers respBody, nested asks included.
	// UNGUARDED: registration-time only.
	response bool
	// out is the output type of the operation Register is registering, and
	// form the multipart form type huma asks for the fields of, nil outside
	// it; see askWhy. UNGUARDED: registration-time only.
	out, form reflect.Type
	// asking is set while Schema answers huma's outermost ask, and why and
	// textual hold askWhy for it, which the asks nested in it inherit: an
	// alias, an As or a SchemaProvider's ask is refused for the outer ask's
	// reason. UNGUARDED: registration-time only.
	asking  bool
	why     string
	textual bool
}

// heldSide is a type cleared by assertNotSelfHeld for a request or a response.
type heldSide struct {
	t        reflect.Type
	response bool
}

var (
	_ humav2.Registry = (*Registry)(nil)
	_ json.Marshaler  = (*Registry)(nil)
)

// NewRegistry returns the bridge over c and r. Both are required.
func NewRegistry(c *apidoc.Components, r apidoc.Reflector) humav2.Registry {
	if c == nil {
		panic("adapters/huma: NewRegistry: nil Components")
	}
	if r == nil {
		panic("adapters/huma: NewRegistry: nil Reflector")
	}
	return &Registry{
		c:           c,
		r:           r,
		types:       map[string]reflect.Type{},
		aliases:     map[reflect.Type]reflect.Type{},
		converted:   map[string]*humav2.Schema{},
		inlining:    map[reflect.Type]bool{},
		notSelfHeld: map[heldSide]bool{},
	}
}

// Components exposes the shared component set the bridge writes into.
func (b *Registry) Components() *apidoc.Components { return b.c }

// ---------------------------------------------------------------------------
// humav2.Registry
// ---------------------------------------------------------------------------

// Schema answers huma's schema request for t. Order matters:
//  1. a type registered through RegisterTypeAlias resolves as its alias
//     (the lookup recurses, so the alias walks the rest of this list);
//  2. a type the reflector substitutes resolves as its As, which walks the
//     rest of this list without being substituted again;
//  3. a node WRAPPER type resolves to the component its wire type owns;
//  4. a type already bound to a component name resolves to that component;
//  5. a struct matching the success-envelope convention (envelope.go) is
//     DERIVED as an envelope — before any reflection, so the document describes
//     the envelope rather than the Go field shape;
//  6. a type wireleaf does not model as a component is generated inline by huma
//     itself (see the boundary-idiom note at the top of this file), with the
//     null encoding/json writes, in a request body too (see wireNull): a
//     nil-able slice, map or []byte admits null, a fixed-length array only
//     through a pointer, and an element admits null by the reflector's element
//     rule (see elementNull), with the reflector's format and range for an
//     integer kind (see sizedInteger), and a scalar or byte type as
//     encoding/json writes it at its position (see scalar and byteArray), a
//     struct as the plain string of a text writer or the reflector's form at
//     that position (see heldStruct), in a request body in the form its read
//     methods take there (see positionWriter), a parameter as its kind;
//  7. anything else is reflected through the canonical reflector and every
//     component it returns (the top AND the auxiliaries) is registered.
//
// The request body of an operation Register registers is met where
// encoding/json reads it, addressable at every depth (see pos); anywhere else
// a top-level body is met as huma writes a response body. huma stores an
// operation's request and response schemas apart, so one type as both bodies
// is served in both forms. The response body of such an operation is checked
// for holding itself by the response rule of assertNotSelfHeld, and a slice,
// array or map in it that holds itself is answered by heldContainer ahead of
// step 6; anywhere else every exported field counts, as in huma's walk of a
// request's input type.
//
// A reflection or registration failure PANICS: this runs at startup wiring
// time, where a half-built document is worse than a loud stop.
func (b *Registry) Schema(t reflect.Type, allowRef bool, hint string) *humav2.Schema {
	// huma's findParams builds a parameter's schema with an empty hint and
	// names every body and element it asks for, except a default tag
	// findDefaults sets by kind, autopatch's struct body, the data of an sse
	// event registered under the empty name by sse.Register, which gets the
	// parameter rule though encoding/json writes it, and a multipart form field
	// multiPartFormFileSchema describes, which gets the body rule. Breaks if
	// huma names parameters: a codec parameter would get the body rule and
	// huma, which parses it by kind, would reject it or the wiring panic.
	if hint == "" && t == cookieType {
		// huma parses an http.Cookie parameter from the cookie's string value
		// (parseParamLocation) but describes the struct.
		t = stringType
	}
	p := pos{param: hint == ""}
	// huma asks for the request body before the response body and its
	// headers, so only the first ask for reqBody is the request body's.
	if !p.param && t != nil && t == b.reqBody {
		b.reqBody = nil
		p.addressable, p.request = true, true
	} else if !p.param && t != nil && t == b.respBody {
		b.respBody = nil
		b.response = true
		defer func() { b.response = false }()
	}
	if !b.asking {
		b.why, b.textual = b.askWhy(t, p, hint)
		b.asking = true
		defer func() { b.asking, b.why, b.textual = false, "", false }()
	}
	return b.schema(t, allowRef, hint, true, p)
}

// askWhy is the reason a refusal by the request rule gives for an ask of t at
// p outside the bodies of the operation Register is registering, or "" for
// the side's own. huma asks for each field of form by its form name before
// the response body, and once past out's response body, or at once when it
// asks for none, for a response header's schema and then the error model's,
// which gets the header's reason too. A header of a form field's type is
// refused at the form field's ask, which comes first. textual reports an ask
// whose value huma formats itself, not through encoding/json: a response
// header, and a form field named hint that huma parses from its text value,
// which is every one but a field tagged contentType "application/json".
func (b *Registry) askWhy(t reflect.Type, p pos, hint string) (why string, textual bool) {
	if b.out == nil || b.response || p.param || p.request {
		return "", false
	}
	if b.form != nil {
		for i := range b.form.NumField() {
			f := b.form.Field(i)
			if f.Type != t {
				continue
			}
			why = fmt.Sprintf("which the bridge refuses by the request rule where huma asks for it as the schema of a multipart form field of %v", b.form)
			name := f.Name
			if key := f.Tag.Get("form"); key != "" {
				name = key
			}
			if name == hint {
				textual = f.Tag.Get("contentType") != "application/json"
				break
			}
		}
		if why != "" {
			return why, textual
		}
	}
	if b.respBody != nil {
		return "", false
	}
	return fmt.Sprintf("which the bridge refuses by the request rule where huma asks for it as the schema of a response header of %v", b.out), true
}

// typeName is t's name, or its spelling when t is unnamed.
func typeName(t reflect.Type) string {
	if t.Name() == "" {
		return t.String()
	}
	return t.Name()
}

// pos is where huma's own path meets a type. addressable is whether
// encoding/json can call a pointer-receiver method there: never for a
// top-level body, which huma's Register handler marshals from a copy of the
// output field, vo.Field(outBodyIndex).Interface(), or a map value, always for
// a slice element or a value behind a pointer, as its array for an array
// element. request marks the request body of an operation Register registers:
// huma decodes it into an addressable field and encoding/json decodes a map
// value into an addressable temporary, so every position in it is addressable.
// A parameter is parsed by huma from its kind, and encoding/json never reads
// it. in is the kind of the container whose element this is, reflect.Invalid
// for the type huma asks for.
type pos struct {
	addressable, param, request bool
	in                          reflect.Kind
}

// schema is Schema at p, with step 2 skipped unless substitute is set.
func (b *Registry) schema(t reflect.Type, allowRef bool, hint string, substitute bool, p pos) *humav2.Schema {
	if t != nil {
		b.assertNotSelfHeld(t, b.response, b.why)
	}
	orig := t
	t = apidoc.DerefType(t)
	if t == nil {
		panic("adapters/huma: Registry.Schema: nil type")
	}
	if orig.Kind() == reflect.Pointer {
		p.addressable = true
	}
	if alias, ok := b.aliases[t]; ok {
		return b.schema(alias, allowRef, hint, true, p)
	}
	// The reflector refuses a Substitutes key as a root; the bridge describes
	// any substituted type by its As. A bare body takes no null from Null.
	if sub, ok := b.substituteOf(t); ok && substitute {
		// The reflector's validation, which an empty call runs alone; As is
		// read only from entries it accepts.
		if _, err := b.r.ReflectComponents(nil, nil); err != nil {
			panic(fmt.Sprintf("adapters/huma: describing %v by its substitute: %v", t, err))
		}
		// Met again inside its own As, t is inside huma's inline generation,
		// which has no $ref to cut the recursion. huma inlines a named slice or
		// map the reflector defines, so here only a struct component cuts it.
		if b.inlining[t] {
			panic(fmt.Sprintf("adapters/huma: describing %v by its substitute: "+
				"As %v reaches the key again through types huma inlines; name the recursive part with a struct", t, sub.As))
		}
		b.inlining[t] = true
		defer delete(b.inlining, t)
		// As describes the bytes, while the null a nil value writes is t's own,
		// never the one huma.DefaultArrayNullable puts on an As slice or array.
		s := b.schema(sub.As, allowRef, hint, false, p)
		if s != nil && s.Nullable {
			c := *s
			c.Nullable = false
			s = &c
		}
		return wireNull(orig, s, p)
	}
	if name, ok := b.c.NodeComponent(t); ok {
		return b.answer(name, allowRef)
	}
	if name, ok := b.c.TypeName(t); ok {
		return b.answer(name, allowRef)
	}
	// The success-envelope data convention (envelope.go) is checked BEFORE the
	// canonical reflection: a body struct matching it documents an envelope,
	// not its Go field shape. Everything else falls through untouched.
	if ir, ok := b.envelopeIR(t, hint); ok {
		return b.answer(b.registerDerived(t, hint, ir), allowRef)
	}
	if b.response && p.param {
		// An empty hint inside a response body (a SchemaProvider asking for a
		// type) gets the parameter rule, whose inline schema ignores write
		// methods and has no $ref to end a cycle.
		if again, ok := selfHeld(t); ok && again == t && !providerOnCycle(t) {
			panic(selfHeldPanic(t.String(), t, "which the bridge describes by the parameter rule for a Schema call with an empty name hint, with no $ref to end it"))
		}
	} else if b.response {
		if s, ok := b.heldContainer(orig, t, allowRef, p); ok {
			return s
		}
	}
	if !componentWorthy(t) {
		s := b.elementNull(t, b.inline(orig, p), p)
		if substitute {
			s = wireNull(orig, s, p)
		}
		return s
	}
	return b.answer(b.reflectAndRegister(t, hint), allowRef)
}

// SchemaFromRef resolves a "#/components/schemas/X" reference. It is on huma's
// request-validation hot path, so the conversion is cached.
func (b *Registry) SchemaFromRef(ref string) *humav2.Schema {
	if !strings.HasPrefix(ref, apidoc.RefPrefix) {
		return nil
	}
	return b.schemaFor(strings.TrimPrefix(ref, apidoc.RefPrefix))
}

// TypeFromRef is the inverse index: the Go type a component was registered for,
// or the zero reflect.Type when it has none (an auxiliary the reflector named on
// its own, or a component assembled by hand).
//
// It consults the SHARED type index as well as the bridge's own, so a component
// the application registered together with its wire type (RegisterType, or
// RegisterNode's binding of W) answers here too. huma builds a Go struct type
// from this when it serves a response body, so an answer that exists must be
// found — see schemaFor for what happens when none does.
func (b *Registry) TypeFromRef(ref string) reflect.Type {
	name := strings.TrimPrefix(ref, apidoc.RefPrefix)
	b.mu.RLock()
	t, ok := b.types[name]
	b.mu.RUnlock()
	if ok {
		return t
	}
	if t, ok := b.c.TypeOf(name); ok {
		return t
	}
	return nil
}

// Map renders the WHOLE shared component set — the bridge's own registrations
// and everything the application registered directly — in huma form. The map is
// rebuilt per call from the live Components; mutating it does not write back.
func (b *Registry) Map() map[string]*humav2.Schema {
	out := map[string]*humav2.Schema{}
	for _, name := range b.names() {
		if s := b.schemaFor(name); s != nil {
			out[name] = s
		}
	}
	return out
}

// RegisterTypeAlias makes the bridge answer for t as if it were alias.
func (b *Registry) RegisterTypeAlias(t reflect.Type, alias reflect.Type) {
	b.aliases[apidoc.DerefType(t)] = alias
}

// MarshalJSON serves the components/schemas object of the document: huma
// marshals Components.Schemas through this. It agrees with Map by construction,
// which matters because huma's unused-schema pruning marshals Map's result
// directly instead.
func (b *Registry) MarshalJSON() ([]byte, error) { return json.Marshal(b.Map()) }

// MarshalYAML mirrors mapRegistry's. huma's own YAML path goes through JSON, so
// nothing in huma calls this; it exists so the bridge is a drop-in for code that
// marshals a registry with a YAML encoder.
func (b *Registry) MarshalYAML() (any, error) { return b.Map(), nil }

// ---------------------------------------------------------------------------
// registration
// ---------------------------------------------------------------------------

// reflectAndRegister reflects t into the component huma's namer gives it.
func (b *Registry) reflectAndRegister(t reflect.Type, hint string) string {
	return b.reflectAndRegisterAs(t, componentName(t, hint))
}

// reflectAndRegisterAs reflects t through the canonical reflector into the
// component name and registers every component it produced. Returns name.
//
// The reflector names a nested struct after its Go type, but the shared set
// may already bind that type under another name (a graph node is Book, its
// wire struct BookWire). Every known binding therefore goes in as a name
// override, so the top's $ref lands on the bound name — and the component the
// reflector emits under that name is SKIPPED: the set's version (stitched with
// edges, or hand-assembled) is the authority, and re-registering the raw
// reflection would be a second writer for the same fact, unless a reached type
// the set does not bind defines that name; that case panics.
func (b *Registry) reflectAndRegisterAs(t reflect.Type, name string) string {
	b.assertNoNodeWrappers(t)
	overrides := b.c.TypeNames()
	overrides[t] = name
	comps, err := b.r.ReflectComponents([]reflect.Type{t}, overrides)
	if err != nil {
		panic(fmt.Sprintf("adapters/huma: reflecting %v into component %q: %v", t, name, err))
	}
	if _, ok := comps[name]; !ok {
		// The reflector defines no component for a root anonymous struct, nor for
		// a type whose declared schema is a $ref, so the requested name is never produced.
		if t.Name() == "" {
			panic(fmt.Sprintf("adapters/huma: reflector did not return the requested component %q for %v "+
				"(an anonymous struct cannot be reflected into a component — use a named body type)", name, t))
		}
		panic(fmt.Sprintf("adapters/huma: reflector did not return the requested component %q for %v "+
			"(the reflector defines no component for a type whose declared schema is a $ref; "+
			"wrap it in a named struct or give it a huma SchemaProvider)", name, t))
	}
	// Every component gets its owning Go type when one is known, auxiliaries
	// included. huma needs the type back for any component it serves as a
	// response body (see schemaFor), and an auxiliary here is just a nested struct
	// that another operation may well use as a body of its own.
	b.registerReached(t, name, comps, overrides, true)
	return name
}

// registerReached registers comps, the components reflecting t reached, in
// name order so a conflicting set fails the same way every time. t owns top,
// bound to it in the set when bindTop is set and otherwise in the bridge's
// index alone, and every other component is owned by the reached type that
// defines it (see ownerOf), in the bridge's index alone when componentWorthy
// rejects it. A component the set binds is skipped when it is already the
// definition or, unless a reached type the set does not bind defines it, when
// a type the set binds to that name defines it alone (see boundMayDefine);
// otherwise the $ref would point at another schema, so it panics, as does one
// whose name holds another schema.
func (b *Registry) registerReached(t reflect.Type, top string, comps map[string]*apidoc.IRNode, overrides map[reflect.Type]string, bindTop bool) {
	sub, _ := b.r.(substituter)
	cands := auxTypes(t, sub)
	// huma's namer may name t otherwise than reflector.ComponentName does.
	if !slices.Contains(cands[top], t) {
		cands[top] = append([]reflect.Type{t}, cands[top]...)
	}
	for _, n := range slices.Sorted(maps.Keys(comps)) {
		var owner, bind reflect.Type
		if n == top && bindTop {
			// The requested type owns the requested name, whatever it is called.
			owner, bind = t, t
		} else if _, bound := b.c.TypeOf(n); bound {
			if set, _ := b.c.Get(n); reflect.DeepEqual(set.IR(), comps[n]) {
				continue
			}
			// comps[top] is t's own definition, so t needs no solo reflection,
			// which may fail where the holder's did not.
			if n == top {
				panic(b.nameClashPanic(t, t, n, "binds to another type"))
			}
			// A reached type the set does not bind that defines n alone would be
			// $ref'd to another schema; otherwise a candidate only names the type
			// in the refusal below, one that cannot be reflected alone.
			var definer, unsure reflect.Type
			for _, cand := range cands[n] {
				if overrides[cand] != "" {
					continue
				}
				got, err := b.reflectAlone(cand, overrides)
				if err == nil && got[n] != nil && reflect.DeepEqual(got[n], comps[n]) {
					definer = cand
					break
				}
				if err != nil && unsure == nil {
					unsure = cand
				}
			}
			if definer != nil {
				panic(b.nameClashPanic(t, definer, n, "binds to another type"))
			}
			if b.boundMayDefine(n, comps[n], overrides) {
				continue // the set's component is the authority over its bound type's raw form
			}
			panic(b.nameClashPanic(t, unsure, n, "binds to another type"))
		} else if n == top {
			owner = t
		} else {
			owner = b.ownerOf(n, cands[n], comps[n], overrides)
			// Bound in the set, a struct huma gives no $ref of its own would be
			// answered by this one wherever met, a parameter included.
			if owner != nil && componentWorthy(owner) {
				bind = owner
			}
		}
		if err := b.c.RegisterReflected(n, comps[n], bind); err != nil {
			// An error under an equal schema is a type binding's, not a clash of names.
			if prev, ok := b.c.Get(n); ok && !reflect.DeepEqual(prev.IR(), comps[n]) {
				for _, cand := range cands[n] {
					if b.definesAlone(cand, n, comps[n], overrides) {
						panic(b.nameClashPanic(t, cand, n, fmt.Sprintf("already gives a different schema (%v)", err)))
					}
				}
			}
			panic(fmt.Sprintf("adapters/huma: registering component %q for %v: %v", n, t, err))
		}
		if owner != nil {
			b.mu.Lock()
			b.types[n] = owner
			b.mu.Unlock()
		}
	}
}

// assertNoNodeWrappers is a LOUD startup guard on the reflection path.
//
// A node wrapper carries its payload in an unexported field: the canonical
// reflector, which knows nothing about nodes, sees a struct with zero exported
// fields and emits an empty object. That is a silently wrong contract — the
// document would promise {} where the engine sends a whole resource — so a
// wrapper reached from a type on its way to the reflector STOPS the wiring
// instead.
//
// A node legitimately appears only where the bridge itself resolves it: as an
// envelope's data field (envelope.go's convention), as an open-page extra field
// routed back through Schema, or as a body type of its own (which never reaches
// here — the NodeComponent lookup in Schema answers first).
//
// SCOPE: the walk is transitive, so an ENVELOPE nested inside a plain struct
// panics too. That is deliberate. Reached as a field, an envelope struct is
// reflected as an ordinary struct (the derivation runs on the type the bridge is
// ASKED for, not on the types it walks into), so the document would promise
// {data:{}} — the same silent lie, one level down. Compose envelopes at the body
// type, not inside one.
func (b *Registry) assertNoNodeWrappers(root reflect.Type) {
	seen := map[reflect.Type]bool{}
	var walk func(reflect.Type)
	walk = func(cur reflect.Type) {
		cur = apidoc.DerefType(cur)
		if cur == nil || seen[cur] {
			return
		}
		seen[cur] = true
		switch cur.Kind() {
		case reflect.Slice, reflect.Array, reflect.Map:
			walk(cur.Elem())
		case reflect.Struct:
			for i := range cur.NumField() {
				f := cur.Field(i)
				if !f.IsExported() || f.Tag.Get("json") == "-" {
					continue
				}
				if wrapper, ok := b.nodeWrapperIn(f.Type); ok {
					panic(fmt.Sprintf(
						"adapters/huma: node wrapper %v reached the canonical reflector via %v.%s; "+
							"nodes may only appear as an envelope data field (or an open-page extra routed through the bridge)",
						wrapper, cur, f.Name))
				}
				walk(f.Type)
			}
		}
	}
	walk(root)
}

// nodeWrapperIn unwraps pointers, slices, arrays and maps down to the value
// type and reports whether it is a registered node wrapper.
func (b *Registry) nodeWrapperIn(t reflect.Type) (reflect.Type, bool) {
	seen := map[reflect.Type]bool{}
	for {
		t = apidoc.DerefType(t)
		if t == nil || seen[t] {
			return nil, false
		}
		seen[t] = true
		if _, ok := b.c.NodeComponent(t); ok {
			return t, true
		}
		switch t.Kind() {
		case reflect.Slice, reflect.Array, reflect.Map:
			t = t.Elem()
		default:
			return nil, false
		}
	}
}

// selfHeld returns the first type t's element chain, through pointers,
// slices, arrays and maps alone, meets a second time (type L []L).
func selfHeld(t reflect.Type) (reflect.Type, bool) {
	seen := map[reflect.Type]bool{}
	for t != nil {
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		default:
			return nil, false
		}
		if seen[t] {
			return t, true
		}
		seen[t] = true
		t = t.Elem()
	}
	return nil, false
}

// pointerCycle returns the first type t's element chain meets a second time
// when every named type on the cycle is a pointer (type P *P, type Q *[]Q).
// The reflector defines a named slice, array or map on a cycle as a component
// whose $ref ends it, and has nothing to define for a named pointer, which it
// dereferences.
func pointerCycle(t reflect.Type) (reflect.Type, bool) {
	var chain []reflect.Type
	for t != nil {
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		default:
			return nil, false
		}
		if i := slices.Index(chain, t); i >= 0 {
			for _, c := range chain[i:] {
				if c.Kind() != reflect.Pointer && c.Name() != "" {
					return nil, false
				}
			}
			return t, true
		}
		chain = append(chain, t)
		t = t.Elem()
	}
	return nil, false
}

// assertNotSelfHeld panics on t, or a field of a struct t reaches, that
// selfHeld finds. For a request, or a body whose side is unknown, every
// exported field counts: huma's walk of a request's input type reads them
// all, json:"-" or embedded too, and follows such a chain without end. For a
// response t's container chain and the fields encoding/json writes count, and
// only a pointer cycle (see pointerCycle): huma walks no response body, and the
// reflector describes a self-holding slice, array or map (see heldContainer)
// and a struct field with a component that can refer to itself, but cannot
// dereference *P. why, when set, replaces the side's reason in the panic.
func (b *Registry) assertNotSelfHeld(t reflect.Type, response bool, why string) {
	if b.notSelfHeld[heldSide{t, response}] {
		return
	}
	switch {
	case why != "":
	case response:
		why = "which the reflector cannot describe"
	default:
		why = "which huma's walk of a request's input type never leaves"
	}
	seen := map[reflect.Type]bool{}
	var walk func(cur reflect.Type, field string)
	walk = func(cur reflect.Type, field string) {
		again, ok := selfHeld(cur)
		if ok && response {
			if again, ok = pointerCycle(cur); !ok {
				// A chain of containers that meets a type again holds no struct.
				return
			}
		}
		if ok {
			panic(selfHeldPanic(selfHeldWhat(cur, again, field), again, why))
		}
		for k := cur.Kind(); k == reflect.Pointer || k == reflect.Slice || k == reflect.Array || k == reflect.Map; k = cur.Kind() {
			cur = cur.Elem()
		}
		if cur.Kind() != reflect.Struct || seen[cur] || b.notSelfHeld[heldSide{cur, response}] {
			return
		}
		seen[cur] = true
		if response {
			for _, f := range jsonshape.Fields(cur) {
				walk(f.Type, fmt.Sprintf("field %s of %v", cur.FieldByIndex(f.Index).Name, cur))
			}
			return
		}
		for i := range cur.NumField() {
			if f := cur.Field(i); f.IsExported() {
				walk(f.Type, fmt.Sprintf("field %s of %v", f.Name, cur))
			}
		}
	}
	walk(t, "")
	b.notSelfHeld[heldSide{t, response}] = true
	for s := range seen {
		b.notSelfHeld[heldSide{s, response}] = true
	}
}

// selfHeldWhat names cur, held by field when field is set, whose elements
// reach again a second time.
func selfHeldWhat(cur, again reflect.Type, field string) string {
	what := cur.String()
	if field != "" {
		what = fmt.Sprintf("%s, of type %v,", field, cur)
	}
	if again != cur {
		what = fmt.Sprintf("%v, reached from %s", again, strings.TrimSuffix(what, ",")+",")
	}
	return what
}

// selfHeldPanic is the refusal of what, whose elements reach again a second
// time, for the reason why.
func selfHeldPanic(what string, again reflect.Type, why string) string {
	return fmt.Sprintf("adapters/huma: %s holds itself: its elements reach %v again through pointers, slices, arrays or maps "+
		"with no struct between, %s; "+
		"wrap the recursive part in a named struct type (type T struct{ Items []T }) or use a named struct as the recursive element", what, again, why)
}

// heldContainer is the schema of t, a slice, array or map on a cycle of its
// own elements, at p in a response body, where huma's inline schema would
// recurse without end: the component the reflector defines for it when a
// struct field holds it, whose $ref ends the cycle, admitting null where
// encoding/json writes it. It reports false for any other t, for a cycle with
// a SchemaProvider on it, and for a text writer encoding/json calls at p,
// which is written whole and so not walked into; it panics where that
// component would not be what encoding/json writes at p, or huma would recurse
// anyway.
func (b *Registry) heldContainer(orig, t reflect.Type, allowRef bool, p pos) (*humav2.Schema, bool) {
	if again, ok := selfHeld(t); !ok || again != t {
		return nil, false
	}
	// The reflector ignores a SchemaProvider, so one anywhere on the cycle
	// leaves t to the inline path, which stops at the provider.
	if providerOnCycle(t) {
		return nil, false
	}
	pt := reflect.PointerTo(t)
	if t.Implements(schemaTransformerType) || pt.Implements(schemaTransformerType) {
		panic(selfHeldPanic(t.String(), t, "which huma describes inline from its SchemaTransformer, with no $ref to end it"))
	}
	c := jsonshape.CodecOf(t)
	switch c.Writer(p.addressable) {
	case jsonshape.TextWriter:
		return nil, false
	case jsonshape.NoWriter:
		// The reflector's component describes what a field writes, where the
		// method is called.
		if c.Writer(true) != jsonshape.NoWriter {
			panic(fmt.Sprintf("adapters/huma: %v holds itself, and encoding/json calls its write method only through a pointer, "+
				"which is not where it is met here (a response body, a map value, an element of an array held by value); "+
				"hold it through a pointer there (Body *%[2]s, map[K]*%[2]s, [N]*%[2]s) or give the method a value receiver", t, typeName(t)))
		}
	}
	s := b.answer(b.reflectHeld(t), allowRef)
	if orig.Kind() == reflect.Pointer {
		return nullable(s), true
	}
	return wireNull(orig, s, p), true
}

// responseReflector is the reflector for a response holder struct{ V v }:
// when it is a *reflector.Reflector, a copy that also acknowledges the types
// on v's element chain the reflector reports only for being read otherwise
// than written, since a response is not read. Such a type has no JSON write
// method, so no report of what it writes is hidden, and an acknowledgement
// changes no description. A pointer text writer is acknowledged only where no
// reach assumes it addressable (v itself, an array's element by way of it),
// where the reflector reports what it writes. The caller's Marshalers stay as
// they are.
func (b *Registry) responseReflector(v reflect.Type) apidoc.Reflector {
	rr, ok := b.r.(*reflector.Reflector)
	if !ok || rr == nil {
		return b.r
	}
	cp := *rr
	cp.Marshalers = maps.Clone(rr.Marshalers)
	if cp.Marshalers == nil {
		cp.Marshalers = map[reflect.Type]bool{}
	}
	seen := map[reflect.Type]bool{}
	for c, assumed := v, true; !seen[c]; {
		seen[c] = true
		if cc := jsonshape.CodecOf(c); c.Kind() != reflect.Pointer && (jsonReader(cc) || cc.UnmarshalText != jsonshape.NoMethod) {
			if w := cc.Writer(true); w == jsonshape.NoWriter || w == jsonshape.TextWriter && cc.Writer(false) == jsonshape.NoWriter && !assumed {
				cp.Marshalers[c] = true
			}
		}
		switch c.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Map:
			assumed = false
		case reflect.Array:
		default:
			return &cp
		}
		c = c.Elem()
	}
	return &cp
}

// providerOnCycle reports whether a non-pointer type on the element cycle
// of t, which selfHeld returns as its own, is a SchemaProvider, where huma's
// inline schema stops.
func providerOnCycle(t reflect.Type) bool {
	for c := t; ; {
		if c.Kind() != reflect.Pointer && (c.Implements(schemaProviderType) || reflect.PointerTo(c).Implements(schemaProviderType)) {
			return true
		}
		if c = c.Elem(); c == t {
			return false
		}
	}
}

// reflectHeld registers the components the reflector defines for a struct
// field of the self-holding type t and returns the name of t's.
func (b *Registry) reflectHeld(t reflect.Type) string {
	overrides := b.c.TypeNames()
	// The types on t's cycle, which the holder reaches.
	cycle := map[reflect.Type]bool{}
	for c := t; !cycle[c]; c = c.Elem() {
		cycle[c] = true
	}
	comps, err := reflectHolder(b.responseReflector(t), t, overrides)
	if err != nil {
		panic(fmt.Sprintf("adapters/huma: describing %v: %v", t, err))
	}
	name := reflector.ComponentName(t)
	if _, ok := comps[name]; !ok {
		panic(fmt.Sprintf("adapters/huma: describing %v: the reflector defines no component %q for it", t, name))
	}
	names := make([]string, 0, len(comps))
	for n := range comps {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if owner, bound := b.c.TypeOf(n); bound {
			// A component that is already the definition keeps its $ref, as on the
			// struct path.
			if set, _ := b.c.Get(n); reflect.DeepEqual(set.IR(), comps[n]) {
				continue
			}
			for c := range cycle {
				if c != owner && overrides[c] == "" && c.Name() != "" && reflector.ComponentName(c) == n {
					panic(b.nameClashPanic(t, c, n, "binds to another type"))
				}
			}
			continue // named by an override: the set already owns this component
		}
		// Bound to no type: a bound t would be answered ahead of heldContainer,
		// without the null a nil value writes.
		if err := b.c.RegisterReflected(n, comps[n], nil); err != nil {
			for c := range cycle {
				if _, taken := b.c.Get(n); taken && c.Name() != "" && reflector.ComponentName(c) == n {
					panic(b.nameClashPanic(t, c, n, fmt.Sprintf("already gives a different schema (%v)", err)))
				}
			}
			panic(fmt.Sprintf("adapters/huma: registering component %q for %v: %v", n, t, err))
		}
	}
	return name
}

// reflectHolder reflects v as the field of an anonymous holder struct through
// r with overrides. The reflector defines no component for an anonymous root,
// so the holder's own is absent, and its name's "-" is in no name the
// reflector gives a Go type.
func reflectHolder(r apidoc.Reflector, v reflect.Type, overrides map[reflect.Type]string) (map[string]*apidoc.IRNode, error) {
	hold := reflect.StructOf([]reflect.StructField{{Name: "V", Type: v, Tag: `json:"v"`}})
	overrides = maps.Clone(overrides)
	overrides[hold] = "wireleaf-hold"
	return r.ReflectComponents([]reflect.Type{hold}, overrides)
}

// nameClashPanic is the refusal of c, which t is or reaches, whose component
// name n the component set binds to another type or gives another schema, as
// clash says; a nil c is a reached type the bridge cannot identify. Where
// another type owns n, either may be the one the caller cannot rename (a
// standard-library or third-party type), so the fix names both.
func (b *Registry) nameClashPanic(t, c reflect.Type, n, clash string) string {
	fix := "rename the type, or bind it to a component of its own with RegisterType and Add that component"
	if c == nil {
		if other := b.TypeFromRef(apidoc.RefPrefix + n); other != nil {
			fix = fmt.Sprintf("rename whichever of that type and %v is yours, or bind it to a component of its own with RegisterType and Add that component", other)
		}
		return fmt.Sprintf("adapters/huma: %v reaches a type whose component name is %q, a name the component set %s; %s", t, n, clash, fix)
	}
	which := c.String()
	if c != t {
		which = fmt.Sprintf("%v reaches %v", t, c)
	}
	if other := b.TypeFromRef(apidoc.RefPrefix + n); other != nil && other != c {
		mine, theirs := clashNames(c, other)
		fix = fmt.Sprintf("rename whichever of %s and %s is yours, or bind it to a component of its own with RegisterType and Add that component", mine, theirs)
	}
	return fmt.Sprintf("adapters/huma: %s, whose component name is %q, a name the component set %s; %s", which, n, clash, fix)
}

// clashNames spells the different types a and b apart: by their String, else
// by import path, else, for a type declared inside a function under the name
// of another in its package, with its shape too.
func clashNames(a, b reflect.Type) (string, string) {
	if a.String() != b.String() {
		return a.String(), b.String()
	}
	qa, qb := a.PkgPath()+"."+a.Name(), b.PkgPath()+"."+b.Name()
	if qa != qb {
		return qa, qb
	}
	return qa + " " + shapeOf(a), qb + " " + shapeOf(b)
}

// shapeOf is t's underlying type written out, one level deep.
func shapeOf(t reflect.Type) string {
	if t.Kind() != reflect.Struct {
		return t.Kind().String()
	}
	fields := make([]string, t.NumField())
	for i := range t.NumField() {
		fields[i] = t.Field(i).Name + " " + t.Field(i).Type.String()
	}
	return "struct { " + strings.Join(fields, "; ") + " }"
}

// registerDerived registers a DERIVED component (a success envelope) under the
// name huma's namer gives t, bound to t so the bridge serves it typed and huma
// can build the Go type back from the $ref. The binding also short-circuits the
// derivation on the next request for t: the TypeName lookup in Schema answers
// first.
func (b *Registry) registerDerived(t reflect.Type, hint string, ir *apidoc.IRNode) string {
	name := componentName(t, hint)
	if err := b.c.RegisterReflected(name, ir, t); err != nil {
		panic(fmt.Sprintf("adapters/huma: registering derived component %q for %v: %v", name, t, err))
	}
	b.mu.Lock()
	b.types[name] = t
	b.mu.Unlock()
	return name
}

// substituter is the part of reflector.Reflector the bridge follows; a
// reflector without it substitutes nothing.
type substituter interface {
	SubstituteOf(reflect.Type) (reflector.Substitute, bool)
}

// substituteOf is the bridge reflector's substitute for t.
func (b *Registry) substituteOf(t reflect.Type) (reflector.Substitute, bool) {
	if sub, ok := b.r.(substituter); ok {
		return sub.SubstituteOf(t)
	}
	return reflector.Substitute{}, false
}

// inline is huma's schema of orig at p, with what encoding/json writes where
// the two differ; a container is built here so each element is met at its own
// position, and a struct is the plain string of a text writer or the
// reflector's form (see heldStruct). huma's string for a container's or
// struct's UnmarshalText stays for a parameter, and for read methods only
// unless kindOverText makes it its kind.
func (b *Registry) inline(orig reflect.Type, p pos) *humav2.Schema {
	t := apidoc.DerefType(orig)
	pt := reflect.PointerTo(t)
	for _, iface := range []reflect.Type{schemaProviderType, schemaTransformerType} {
		if t.Implements(iface) || pt.Implements(iface) {
			return humav2.SchemaFromType(b, orig)
		}
	}
	if _, ok := bareKinds[t.Kind()]; ok {
		return b.scalar(orig, p)
	}
	switch t.Kind() {
	case reflect.Struct:
		// A substituted type met here is an As walked unsubstituted, which the
		// reflector would substitute, and huma formats a response header and
		// parses a text form field itself, not through encoding/json.
		if _, ok := b.substituteOf(t); p.param || ok || b.textual {
			break
		}
		switch c := jsonshape.CodecOf(t); b.positionWriter(orig, p) {
		case jsonshape.TextWriter:
			return textSchema(humav2.SchemaFromType(b, orig))
		case jsonshape.NoWriter:
			if c != (jsonshape.Codec{}) && c == readMethods(c) && !b.kindOverText(c, p) {
				break
			}
			fallthrough
		default:
			if s := b.heldStruct(orig, p); s != nil {
				return s
			}
		}
	case reflect.Slice, reflect.Array, reflect.Map:
		if t.Kind() != reflect.Map && t.Elem().Kind() == reflect.Uint8 {
			return b.byteArray(orig, humav2.SchemaFromType(b, orig), p)
		}
		if !p.param {
			switch b.positionWriter(orig, p) {
			case jsonshape.TextWriter:
				return writtenWhole(orig, &humav2.Schema{Type: humav2.TypeString})
			case jsonshape.JSONWriter:
				return writtenWhole(orig, b.container(t, p))
			}
		}
		text := t.Implements(textUnmarshalerType) || pt.Implements(textUnmarshalerType)
		c := jsonshape.CodecOf(t)
		if !text || !p.param && (c != readMethods(c) || b.kindOverText(c, p)) {
			return b.container(t, p)
		}
	}
	return humav2.SchemaFromType(b, orig)
}

// heldStruct is the reflector's form for the struct kind orig at p: a field's
// where p is addressable and a map value's elsewhere, admitting null through a
// pointer, with the components it reaches registered and owned as on the struct
// path. A refusal panics with the reflector's error. A struct the reflector
// inlines there is described by its definition alone, and one it never defines
// (time.Time) gets nil, keeping huma's answer.
func (b *Registry) heldStruct(orig reflect.Type, p pos) *humav2.Schema {
	t := apidoc.DerefType(orig)
	held, root := reflect.MapOf(stringType, t), t
	if p.addressable {
		held, root = reflect.PointerTo(t), reflect.PointerTo(t)
	}
	overrides := b.c.TypeNames()
	r := b.r
	if b.response {
		r = b.responseReflector(held)
	}
	comps, err := reflectHolder(r, held, overrides)
	if err != nil {
		b.assertHeldAddressably(t, p, overrides)
		panic(fmt.Sprintf("adapters/huma: describing %v: %v", orig, err))
	}
	name := reflector.ComponentName(t)
	var s *humav2.Schema
	if _, ok := comps[name]; ok {
		s = &humav2.Schema{Ref: apidoc.RefPrefix + name}
	} else {
		// The reflector defines a root it inlines at a field, and a definition
		// does not depend on the referencing field.
		ov := b.c.TypeNames()
		ov[t] = "wireleaf-hold"
		def, err := r.ReflectComponents([]reflect.Type{root}, ov)
		if err != nil {
			panic(fmt.Sprintf("adapters/huma: describing %v: %v", orig, err))
		}
		n, ok := def["wireleaf-hold"]
		if !ok {
			return nil
		}
		if s, err = toHuma(n); err != nil {
			panic(fmt.Sprintf("adapters/huma: describing %v: %v", orig, err))
		}
	}
	// t owns its component in the bridge's index alone: bound in the set, t
	// would be answered by its $ref wherever met, a parameter included.
	b.registerReached(t, name, comps, overrides, false)
	if orig.Kind() == reflect.Pointer {
		return nullable(s)
	}
	return s
}

// assertHeldAddressably panics, naming where t is held, when the reflector
// refuses t held by value at p, the body itself or an element of an array held
// by value, outside a response Register registers, and describes it through a
// pointer: the reflector reports it at the map value heldStruct reflects it as.
func (b *Registry) assertHeldAddressably(t reflect.Type, p pos, overrides map[reflect.Type]string) {
	var where, fix string
	switch {
	case p.addressable || b.response:
		return
	case p.in == reflect.Invalid:
		where, fix = "as the body itself", "Body *"+t.String()
	case p.in == reflect.Array:
		where, fix = "as an element of an array held by value", "[N]*"+t.String()
	default:
		return
	}
	if _, err := reflectHolder(b.r, reflect.PointerTo(t), overrides); err != nil {
		return
	}
	panic(fmt.Sprintf("adapters/huma: %v is held by value %s, where encoding/json cannot take its address when huma writes it, "+
		"so it is written as its fields but read by its method; hold it through a pointer (%s), "+
		"or, for a request body, register the operation through adapters/huma's Register, whose request body is addressable", t, where, fix))
}

// container is huma's schema for the slice, array or map t at p, with its
// element met at the element's position.
func (b *Registry) container(t reflect.Type, p pos) *humav2.Schema {
	elem := p
	elem.in = t.Kind()
	var s *humav2.Schema
	switch t.Kind() {
	case reflect.Map:
		elem.addressable = p.request
		s = &humav2.Schema{Type: humav2.TypeObject, AdditionalProperties: b.schema(t.Elem(), true, t.Name()+"Value", true, elem)}
	case reflect.Slice:
		elem.addressable = true
		s = &humav2.Schema{Type: humav2.TypeArray, Nullable: humav2.DefaultArrayNullable,
			Items: b.schema(t.Elem(), true, t.Name()+"Item", true, elem)}
	default:
		n := t.Len()
		s = &humav2.Schema{Type: humav2.TypeArray, Nullable: humav2.DefaultArrayNullable,
			Items: b.schema(t.Elem(), true, t.Name()+"Item", true, elem), MinItems: &n, MaxItems: &n}
	}
	s.PrecomputeMessages()
	return s
}

// writtenWhole is s for a container its own write method writes: never null
// by value, since encoding/json calls the method on a nil one, while a nil
// pointer to it is null.
func writtenWhole(orig reflect.Type, s *humav2.Schema) *humav2.Schema {
	s.Nullable = orig.Kind() == reflect.Pointer
	s.PrecomputeMessages()
	return s
}

// bareKinds is the predeclared type of each scalar kind huma describes.
var bareKinds = map[reflect.Kind]reflect.Type{
	reflect.Bool: reflect.TypeFor[bool](), reflect.String: reflect.TypeFor[string](),
	reflect.Int: reflect.TypeFor[int](), reflect.Int8: reflect.TypeFor[int8](), reflect.Int16: reflect.TypeFor[int16](),
	reflect.Int32: reflect.TypeFor[int32](), reflect.Int64: reflect.TypeFor[int64](),
	reflect.Uint: reflect.TypeFor[uint](), reflect.Uint8: reflect.TypeFor[uint8](), reflect.Uint16: reflect.TypeFor[uint16](),
	reflect.Uint32: reflect.TypeFor[uint32](), reflect.Uint64: reflect.TypeFor[uint64](),
	reflect.Float32: reflect.TypeFor[float32](), reflect.Float64: reflect.TypeFor[float64](),
}

// scalar is the schema of the scalar-kind orig at p. A parameter is its kind
// (see kindOf), and so is a value whose write methods encoding/json does not
// call at p; a text writer makes it a string, and a type with no write method
// on any build keeps huma's answer, with the integer rule when it has no codec
// method at all (see sizedInteger), unless kindOverText makes it its kind.
func (b *Registry) scalar(orig reflect.Type, p pos) *humav2.Schema {
	t := apidoc.DerefType(orig)
	switch c := jsonshape.CodecOf(t); {
	case p.param:
	case c == readMethods(c) && !b.kindOverText(c, p):
		return sizedInteger(t, humav2.SchemaFromType(b, orig))
	case b.positionWriter(orig, p) == jsonshape.TextWriter:
		return textSchema(humav2.SchemaFromType(b, orig))
	}
	return b.kindOf(orig)
}

// kindOverText reports whether a type with read methods only is its kind at
// p rather than huma's string for its UnmarshalText: in a request body a JSON
// read method reads it ahead of UnmarshalText, and in the response body of an
// operation Register registers encoding/json writes it as its kind. A body
// registered through humav2.Register directly may be either, so it keeps
// huma's answer.
func (b *Registry) kindOverText(c jsonshape.Codec, p pos) bool {
	if p.request {
		return jsonReader(c)
	}
	return b.response
}

// readMethods is c without its write methods. A codec equal to it has none on
// either receiver, whether or not the linked encoding/json would call them.
func readMethods(c jsonshape.Codec) jsonshape.Codec {
	return jsonshape.Codec{UnmarshalJSON: c.UnmarshalJSON, UnmarshalText: c.UnmarshalText, UnmarshalJSONFrom: c.UnmarshalJSONFrom}
}

// kindOf is huma's answer for orig's kind alone, with the integer rule: what
// encoding/json writes for a value whose own methods it does not call, and
// what huma parses a parameter as.
func (b *Registry) kindOf(orig reflect.Type) *humav2.Schema {
	bare := bareKinds[apidoc.DerefType(orig).Kind()]
	at := bare
	if orig.Kind() == reflect.Pointer {
		at = reflect.PointerTo(bare)
	}
	return sizedInteger(bare, humav2.SchemaFromType(b, at))
}

// visibleWriter is the write method encoding/json calls for orig at p. A JSON
// writer other than a struct, which heldStruct reflects at its position, is
// first reflected as a field, so one the reflector refuses panics with its
// error; one it accepts it describes by the Go shape, which the caller writes.
func (b *Registry) visibleWriter(orig reflect.Type, p pos) jsonshape.Writer {
	t := apidoc.DerefType(orig)
	w := jsonshape.CodecOf(t).Writer(p.addressable)
	if w == jsonshape.JSONWriter && t.Kind() != reflect.Struct {
		// A container's holder reaches the structs its elements hold, so the
		// set's bindings name them as in reflectAndRegisterAs.
		r := b.r
		if b.response {
			r = b.responseReflector(orig)
		}
		if _, err := reflectHolder(r, orig, b.c.TypeNames()); err != nil {
			panic(fmt.Sprintf("adapters/huma: describing %v: %v", orig, err))
		}
	}
	return w
}

// positionWriter is visibleWriter, except in a request body, which
// encoding/json reads, calling every read method there: UnmarshalText alone
// reads the string TextWriter describes and no read method reads what NoWriter
// does, while a JSON read method keeps visibleWriter's answer.
func (b *Registry) positionWriter(orig reflect.Type, p pos) jsonshape.Writer {
	if p.request {
		c := jsonshape.CodecOf(apidoc.DerefType(orig))
		if !jsonReader(c) {
			if c.UnmarshalText != jsonshape.NoMethod {
				return jsonshape.TextWriter
			}
			return jsonshape.NoWriter
		}
	}
	return b.visibleWriter(orig, p)
}

// jsonReader reports a JSON read method the linked encoding/json calls, which
// it calls ahead of UnmarshalText.
func jsonReader(c jsonshape.Codec) bool {
	return c.UnmarshalJSON != jsonshape.NoMethod || jsonshape.V2() && c.UnmarshalJSONFrom != jsonshape.NoMethod
}

// textSchema is s, huma's answer, as the plain string a text marshaler
// writes; a copy, so a shared answer stays as it is.
func textSchema(s *humav2.Schema) *humav2.Schema {
	out := *s
	out.Type, out.Format, out.ContentEncoding = humav2.TypeString, "", ""
	out.Minimum, out.Maximum, out.ExclusiveMinimum, out.ExclusiveMaximum = nil, nil, nil, nil
	out.PrecomputeMessages()
	return &out
}

// elementNull adds null to the element of s, huma's schema for the slice,
// array or map t at p, by the reflector's element rule (see nilElement) or
// for a substitute with a Null entry. huma answers a component's $ref, and a
// substitute's As, with no null of its own; an element huma already marks
// nullable stays as it is.
func (b *Registry) elementNull(t reflect.Type, s *humav2.Schema, p pos) *humav2.Schema {
	switch t.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
	default:
		return s
	}
	if t.Implements(schemaProviderType) || reflect.PointerTo(t).Implements(schemaProviderType) {
		return s // the provider's own schema, which may be shared
	}
	addressable := t.Kind() == reflect.Slice || t.Kind() == reflect.Array && p.addressable || p.request
	if sub, ok := b.substituteOf(t.Elem()); !nilElement(t.Elem(), addressable) && (!ok || !sub.Null) {
		return s
	}
	if s.Items != nil {
		s.Items = nullable(s.Items)
	}
	if v, ok := s.AdditionalProperties.(*humav2.Schema); ok {
		// huma precomputes messages through Items but not AdditionalProperties.
		v = nullable(v)
		v.PrecomputeMessages()
		s.AdditionalProperties = v
	}
	return s
}

// nilElement is the reflector's rule for null at a position: encoding/json
// may write a nil pointer, interface, or slice or map the default policy
// makes VerdictNull as a field as null. Where the value is not addressable
// only its value methods are called, so a slice or map with pointer methods
// alone is null too.
func nilElement(t reflect.Type, addressable bool) bool {
	if t.Kind() == reflect.Interface || apidoc.DefaultNullability(reflect.StructField{Type: t}) == apidoc.VerdictNull {
		return true
	}
	if addressable || t.Kind() != reflect.Slice && t.Kind() != reflect.Map {
		return false
	}
	return jsonshape.CodecOf(t).Writer(false) == jsonshape.NoWriter
}

// sizedInteger is s, huma's answer for t, with the format and range the
// reflector gives t's integer kind, where huma writes int32 up to 32 bits,
// int64 for uint and uint64, and no upper bound. A SchemaProvider,
// SchemaTransformer or codec type keeps huma's answer.
func sizedInteger(t reflect.Type, s *humav2.Schema) *humav2.Schema {
	if s == nil || s.Type != humav2.TypeInteger {
		return s
	}
	format, lo, hi, ok := integerKind(t.Kind())
	if !ok || jsonshape.CodecOf(t) != (jsonshape.Codec{}) {
		return s
	}
	pt := reflect.PointerTo(t)
	for _, iface := range []reflect.Type{schemaProviderType, schemaTransformerType} {
		if t.Implements(iface) || pt.Implements(iface) {
			return s
		}
	}
	c := *s
	c.Format, c.Minimum, c.Maximum = format, lo, hi
	c.PrecomputeMessages()
	return &c
}

// byteArray is s, huma's answer for the byte array or slice orig at p, as
// encoding/json writes it where huma writes a base64 string for every uint8
// element kind: a write method visible at p makes it what visibleWriter
// says, and otherwise a [N]byte, and a []E whose element writes itself, is the
// array of its elements, whatever read methods the type has. A parameter
// keeps huma's answer, as does a text unmarshaler with read methods only,
// which huma describes as a plain string, unless kindOverText makes it what
// encoding/json writes.
func (b *Registry) byteArray(orig reflect.Type, s *humav2.Schema, p pos) *humav2.Schema {
	t := apidoc.DerefType(orig)
	if s == nil || p.param {
		return s
	}
	text := s.Type == humav2.TypeString && s.ContentEncoding == "" &&
		(t.Implements(textUnmarshalerType) || reflect.PointerTo(t).Implements(textUnmarshalerType))
	if !text && (s.Type != humav2.TypeString || s.ContentEncoding != "base64") {
		return s
	}
	w := b.positionWriter(orig, p)
	if w == jsonshape.TextWriter {
		return textSchema(s)
	}
	if text {
		c := jsonshape.CodecOf(t)
		if w == jsonshape.NoWriter && c == readMethods(c) && !b.kindOverText(c, p) {
			return s
		}
		// huma's answer for the type without its UnmarshalText.
		s = &humav2.Schema{Type: humav2.TypeString, ContentEncoding: "base64",
			Nullable: orig.Kind() == reflect.Pointer}
		s.PrecomputeMessages()
	}
	called := w != jsonshape.NoWriter
	if t.Kind() == reflect.Slice {
		// encoding/json writes base64 only when no element method, on either
		// receiver, writes the element itself, and a nil slice as null unless
		// an outer method writes it.
		if jsonshape.CodecOf(t.Elem()).Writer(true) == jsonshape.NoWriter {
			return s
		}
		out := &humav2.Schema{
			Type: humav2.TypeArray, Nullable: !called,
			Items: b.schema(t.Elem(), true, t.Name()+"Item", true, pos{addressable: true, request: p.request}),
		}
		out.PrecomputeMessages()
		return out
	}
	n := t.Len()
	// Outside a request body wireNull keeps the answer for a type that writes
	// itself, so such an array, never null as a value, takes no null from
	// huma.DefaultArrayNullable.
	out := &humav2.Schema{
		Type: humav2.TypeArray, Nullable: humav2.DefaultArrayNullable && !called,
		Items:    b.schema(t.Elem(), true, t.Name()+"Item", true, pos{addressable: p.addressable, request: p.request}),
		MinItems: &n, MaxItems: &n,
	}
	out.PrecomputeMessages()
	return out
}

// wireNull is s, huma's answer for t at p, admitting null as encoding/json
// writes it whatever huma.DefaultArrayNullable says: a slice or map admits
// null through a pointer or by nilElement, an array only through a pointer.
// In a request body, which describes what encoding/json writes, the null
// huma.DefaultArrayNullable gives a slice or array that writes itself is
// dropped by value: encoding/json never writes it there, read method or not.
// A SchemaProvider's schema, which may be shared, and
// elsewhere an array by value with a writer encoding/json calls at p keep
// huma's answer.
func wireNull(t reflect.Type, s *humav2.Schema, p pos) *humav2.Schema {
	ptr := t.Kind() == reflect.Pointer
	t = apidoc.DerefType(t)
	if s == nil || t.Implements(schemaProviderType) || reflect.PointerTo(t).Implements(schemaProviderType) {
		return s
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Map:
		null := ptr || nilElement(t, p.addressable)
		if !s.Nullable && null {
			return nullable(s)
		}
		if p.request && s.Nullable && !null {
			out := *s
			out.Nullable = false
			return &out
		}
	case reflect.Array:
		if ptr && !s.Nullable {
			return nullable(s)
		}
		if !p.request && jsonshape.CodecOf(t).Writer(p.addressable) != jsonshape.NoWriter {
			return s
		}
		if !ptr && s.Nullable {
			out := *s
			out.Nullable = false
			return &out
		}
	}
	return s
}

// nullable is e admitting null; the null arm of a $ref carries "enum":[null]
// for the reason convert.go gives.
func nullable(e *humav2.Schema) *humav2.Schema {
	switch {
	case e.Ref != "":
		return &humav2.Schema{AnyOf: []*humav2.Schema{e, {Type: "null", Enum: []any{nil}}}}
	case e.Type != "":
		c := *e
		c.Nullable = true
		return &c
	}
	return e
}

// auxTypes walks t's wire shape and indexes the named types it reaches under
// their reflector.ComponentName, in walk order. ReflectComponents returns
// names and IR, not types, so this is how a component gets its owning type
// back (see ownerOf) and how registerReached finds the reached types that may
// define a name, which definesAlone narrows to those with a component.
//
// Every struct is indexed and walked, one componentWorthy rejects too: the
// reflector defines url.URL and an acknowledged UnmarshalText struct as
// components of their own, and a type it defines none for (time.Time) is never
// looked up.
//
// A type sub substitutes is walked as its As, so it is never a candidate; the
// root, an embedded field encoding/json flattens and an As itself keep their
// own type, as they do in the reflector. A nil sub substitutes nothing.
func auxTypes(t reflect.Type, sub substituter) map[string][]reflect.Type {
	out := map[string][]reflect.Type{}
	seen := map[reflect.Type]bool{}
	root := apidoc.DerefType(t)
	subbed := map[reflect.Type]bool{}
	var walk func(cur reflect.Type, kept bool)
	walk = func(cur reflect.Type, kept bool) {
		cur = apidoc.DerefType(cur)
		if cur == nil {
			return
		}
		if sub != nil && cur != root && !kept {
			if s, ok := sub.SubstituteOf(cur); ok {
				if !subbed[cur] {
					subbed[cur] = true
					walk(s.As, true)
				}
				return
			}
		}
		if seen[cur] {
			return
		}
		seen[cur] = true
		// The reflector takes a declared schema whole and reaches nothing in it.
		inside := !declaresSchema(cur)
		if cur.Kind() != reflect.Struct {
			if n := reflector.ComponentName(cur); n != "" {
				out[n] = append(out[n], cur)
			}
		}
		switch cur.Kind() {
		case reflect.Slice, reflect.Array, reflect.Map:
			if inside {
				walk(cur.Elem(), false)
			}
		case reflect.Struct:
			if n := reflector.ComponentName(cur); n != "" {
				out[n] = append(out[n], cur)
			}
			if !inside {
				return
			}
			// An embedded field jsonshape lists under its own index is written
			// under a key, so the reflector substitutes it; a field written in
			// place under the embed option, embedded or not, keeps its type,
			// only a map's elements are. An unexported embedded struct is walked
			// when encoding/json promotes fields through it.
			keyed, embed, promotes := map[int]bool{}, map[int]bool{}, map[int]bool{}
			for _, f := range jsonshape.Fields(cur) {
				if len(f.Index) == 1 {
					keyed[f.Index[0]], embed[f.Index[0]] = !f.Embed, f.Embed
				} else {
					promotes[f.Index[0]] = true
				}
			}
			for i := range cur.NumField() {
				f := cur.Field(i)
				if !f.IsExported() && !promotes[i] || f.Tag.Get("json") == "-" {
					continue
				}
				walk(f.Type, f.Anonymous && !keyed[i] || embed[i])
			}
		}
	}
	walk(t, false)
	return out
}

// boundMayDefine reports whether a type overrides gives n defines it alone as
// ir, or cannot be reflected alone to tell: the reflector emits a bound type's
// own raw form under its bound name wherever it reaches it, a template or an
// embedded struct included, so no walk of the root has to find it.
func (b *Registry) boundMayDefine(n string, ir *apidoc.IRNode, overrides map[reflect.Type]string) bool {
	for bound, name := range overrides {
		if name != n {
			continue
		}
		got, err := b.reflectAlone(bound, overrides)
		if err != nil || got[n] != nil && reflect.DeepEqual(got[n], ir) {
			return true
		}
	}
	return false
}

// ownerOf returns the reached type the reflector defined under n, or nil when
// not exactly one reached type defines it. Solo reflection is safe because a
// definition does not depend on the referencing field, unless a Preparer reads
// Parent (see definesAlone), and a type the reflector inlines at its reaches
// defines alone only its own trivial schema.
func (b *Registry) ownerOf(n string, cands []reflect.Type, ir *apidoc.IRNode, overrides map[reflect.Type]string) reflect.Type {
	// Only a struct owns its component here: a non-struct's stays bound to no
	// type, since a bound self-holding container would be answered ahead of
	// heldContainer (see reflectHeld).
	cands = slices.DeleteFunc(slices.Clone(cands), func(c reflect.Type) bool { return c.Kind() != reflect.Struct })
	switch len(cands) {
	case 0:
		return nil
	case 1:
		return cands[0]
	}
	var owner reflect.Type
	for _, cand := range cands {
		if !b.definesAlone(cand, n, ir, overrides) {
			continue
		}
		if owner != nil {
			return nil
		}
		owner = cand
	}
	return owner
}

// definesAlone reports whether reflecting cand on its own defines n as ir; a
// solo error counts as not defining it. That also holds for a reached owner
// whose Preparer works at a field but fails as a root on a nil Parent, so its
// component gets no owner, or a same-named type that defines it alone.
func (b *Registry) definesAlone(cand reflect.Type, n string, ir *apidoc.IRNode, overrides map[reflect.Type]string) bool {
	got, err := b.reflectAlone(cand, overrides)
	if err != nil {
		return false
	}
	def, ok := got[n]
	return ok && reflect.DeepEqual(def, ir)
}

// reflectAlone reflects cand on its own; the reflector takes only a struct
// root, so a container is reflected as a field.
func (b *Registry) reflectAlone(cand reflect.Type, overrides map[reflect.Type]string) (map[string]*apidoc.IRNode, error) {
	if cand.Kind() == reflect.Struct {
		return b.r.ReflectComponents([]reflect.Type{cand}, overrides)
	}
	return reflectHolder(b.r, cand, overrides)
}

// ---------------------------------------------------------------------------
// reading the shared set
// ---------------------------------------------------------------------------

// names returns every component name in the shared set, sorted. apidoc.Merge is
// the only exported enumeration seam over a Components; it is used HERE ONLY —
// on the document-emission path, never per registration or per request.
func (b *Registry) names() []string {
	scratch := map[string]any{}
	if err := b.c.Merge(scratch); err != nil {
		panic(fmt.Sprintf("adapters/huma: reading components: %v", err))
	}
	out := make([]string, 0, len(scratch))
	for name := range scratch {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// schemaFor converts one component to huma form, cached.
//
// SERVING RULE: a component is served TYPED — the full converter, so huma both
// documents and VALIDATES it — only when its Go wire type is known and is a
// struct. Otherwise it is served through the Extensions bridge, as one opaque
// fragment.
//
// The reason is huma's SchemaLinkTransformer (installed by DefaultConfig). For
// every response body whose schema has "type":"object" it builds a wrapper Go
// struct out of deref(registry.TypeFromRef(ref)) and reads its fields
// (OnAddOperation) — with no nil check, and outside its own recover(). A
// component with no wire type can NEVER satisfy TypeFromRef, so serving it typed
// in response position is a guaranteed panic at huma.Register. Serving it opaque
// leaves Type == "", which makes the transformer bail one line earlier and skip
// it. The same holds for a component bound to a non-struct type: NumField would
// panic on the very same line.
//
// The served document is byte-identical either way.
//
// CONCURRENCY: the cache is read and written under mu; the conversion itself
// runs unlocked over the immutable IR, and a racing duplicate is resolved on
// insert so every caller for a name gets the same *humav2.Schema pointer.
func (b *Registry) schemaFor(name string) *humav2.Schema {
	b.mu.RLock()
	s, ok := b.converted[name]
	b.mu.RUnlock()
	if ok {
		return s
	}
	entry, ok := b.c.Get(name)
	if !ok {
		return nil
	}
	if servableAsType(b.TypeFromRef(apidoc.RefPrefix + name)) {
		var err error
		if s, err = toHuma(entry.IR()); err != nil {
			panic(fmt.Sprintf("adapters/huma: converting component %q: %v", name, err))
		}
	} else {
		s = opaqueSchema(name, entry.IR())
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if prev, ok := b.converted[name]; ok {
		return prev // a concurrent caller won the race; one schema per name
	}
	b.converted[name] = s
	return s
}

// servableAsType reports whether huma's response-body machinery can build a
// wrapper struct from t.
func servableAsType(t reflect.Type) bool {
	return apidoc.DerefType(t) != nil && apidoc.DerefType(t).Kind() == reflect.Struct
}

// opaqueSchema renders a component as one Extensions-bridge fragment: a zero
// typed Schema whose Extensions hold the whole thing marshals to exactly it.
func opaqueSchema(name string, n *apidoc.IRNode) *humav2.Schema {
	raw, err := n.MarshalJSON()
	if err != nil {
		panic(fmt.Sprintf("adapters/huma: serializing component %q: %v", name, err))
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		panic(fmt.Sprintf("adapters/huma: component %q is not a JSON object: %v", name, err))
	}
	s := &humav2.Schema{Extensions: m}
	s.PrecomputeMessages()
	return s
}

// answer returns either a reference to the named component or its full schema.
func (b *Registry) answer(name string, allowRef bool) *humav2.Schema {
	if allowRef {
		return &humav2.Schema{Ref: apidoc.RefPrefix + name}
	}
	return b.schemaFor(name)
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

// componentWorthy reports whether t is a type wireleaf renders as a NAMED
// component. It follows huma's own getsRef rule so the two registries agree on
// what earns a $ref, and it keeps non-struct types away from the reflector,
// which only reflects structs.
//
// It is huma's rule, so it matches the canonical reflector's notion of a
// definition only APPROXIMATELY: url.URL, humav2.SchemaProvider implementors
// and encoding.TextUnmarshaler implementors are excluded here on huma's
// authority, and the reflector may or may not treat them the same way.
func componentWorthy(t reflect.Type) bool {
	if t.Kind() != reflect.Struct || t == timeType || t == urlType {
		return false
	}
	pt := reflect.PointerTo(t)
	for _, iface := range []reflect.Type{schemaProviderType, textUnmarshalerType} {
		if t.Implements(iface) || pt.Implements(iface) {
			return false
		}
	}
	return true
}

// declaresSchema reports a type whose whole schema the reflector takes from
// swaggest's JSONSchema or JSONSchemaBytes method, on either receiver, as the
// reflector's own method test does; the jsonschema-go package is matched by
// path so the bridge does not import it.
func declaresSchema(t reflect.Type) bool {
	if t.Kind() == reflect.Interface {
		return false
	}
	pt := reflect.PointerTo(t)
	if m, ok := pt.MethodByName("JSONSchema"); ok {
		mt := m.Type
		if mt.NumIn() == 1 && mt.NumOut() == 2 && mt.Out(1) == errorType &&
			mt.Out(0).PkgPath() == "github.com/swaggest/jsonschema-go" && mt.Out(0).Name() == "Schema" {
			return true
		}
	}
	m, ok := pt.MethodByName("JSONSchemaBytes")
	return ok && m.Type.NumIn() == 1 && m.Type.NumOut() == 2 &&
		m.Type.Out(0) == reflect.TypeFor[[]byte]() && m.Type.Out(1) == errorType
}

// componentName is huma's naming rule, which agrees with the reflector's own
// default (the Go type name) for ordinary named structs and supplies huma's
// hint-derived name for anonymous ones.
func componentName(t reflect.Type, hint string) string {
	return humav2.DefaultSchemaNamer(t, hint)
}
