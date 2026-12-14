// Package reflector is wireleaf's canonical struct reflector: it turns Go wire
// structs into typed apidoc IR components.
//
// swaggest/jsonschema-go drives the struct walk and the constraint-tag parsing;
// it is a HIDDEN engine — no jsonschema type appears in any exported identifier
// here, and its draft-07 idioms are normalized to OAS 3.1 at the boundary:
//
//   - a field's nullability is decided by the apidoc.NullabilityPolicy and a
//     pointer element's by its Go type, never by the engine: a nullable scalar
//     widens to {"type":["T","null"]}, a nullable component reference becomes
//     anyOf[$ref,{"type":"null"}], and the keyword "nullable" is never emitted;
//   - required is the policy's verdict too (absence of an omit option), not the
//     engine's `required` tag;
//   - property ORDER is the struct's declaration order (embedded structs
//     flattened in place), recovered by walking the Go type in parallel with the
//     engine's property map;
//   - a standard keyword the IR does not model is a conversion ERROR naming the
//     keyword, never a silent drop; "x-" keys land in Extensions. The one
//     exception is a TYPELESS schema (interface{}, json.RawMessage), which has
//     no IR kind at all: it folds into a single Opaque node whose bytes are the
//     whole fragment.
//
// The package passes apidoc/reflectortest in full.
package reflector

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/apidoc"
)

// defPrefix is the engine-side definitions prefix. It never reaches the IR: a
// $ref carries the bare component name (apidoc.RefPrefix is applied by the
// serializer).
const defPrefix = "#/definitions/"

// Reflector renders Go wire structs into typed IR components.
//
// The zero value is ready to use and applies apidoc.DefaultNullability. It is
// stateless between calls: every ReflectComponents call builds its own engine,
// though an Exposer returning a shared schema value is edited in place by a
// property reach.
type Reflector struct {
	// Nullability decides, per struct field, whether the field is required and
	// whether it admits null. nil means apidoc.DefaultNullability.
	Nullability apidoc.NullabilityPolicy

	// StrictMarshalers makes ReflectComponents fail on every reachable type that
	// writes its own JSON but is reflected from its Go fields, unless Marshalers
	// acknowledges it.
	StrictMarshalers bool

	// Marshalers acknowledges types whose MarshalJSON output the caller has
	// described; keys are normalized through apidoc.DerefType.
	Marshalers map[reflect.Type]bool

	// CloseObjects sets additionalProperties to false on every object schema
	// ReflectComponents returns that does not set it.
	CloseObjects bool
}

var _ apidoc.Reflector = (*Reflector)(nil)

// policy returns the effective nullability policy.
func (r *Reflector) policy() apidoc.NullabilityPolicy {
	if r != nil && r.Nullability != nil {
		return r.Nullability
	}
	return apidoc.DefaultNullability
}

// ReflectComponents renders every requested type into a named IR component,
// alongside the auxiliary components they reach (nested structs, through slices
// and maps too), deduped by name. An entry in overrides forces the component
// name of THAT type only; every other type is named after its Go type.
//
// An ANONYMOUS struct has no Go type name, so it yields NO definition: it is
// INLINED wherever it appears, and a root anonymous type is simply absent from
// the result map (an override cannot rescue it — the engine never defines it).
// Callers that require a named component must therefore name the type.
//
// The result is independent of the order of types, except for a type whose
// schema methods the engine reads on the value or one pointer only and that
// is also reached behind two or more pointers, an Exposer that returns a
// shared schema value (a property reach edits it in place, so a later call
// differs), and a field's items./additionalProperties. tags, which reach a
// named collection's definition from its first reach only.
func (r *Reflector) ReflectComponents(types []reflect.Type, overrides map[reflect.Type]string) (map[string]*apidoc.IRNode, error) {
	e := newEngine(r.policy(), overrides)
	if r != nil && r.StrictMarshalers {
		e.strict = true
		e.acked = map[reflect.Type]bool{}
		for t, ok := range r.Marshalers {
			if ok {
				e.acked[apidoc.DerefType(t)] = true
			}
		}
		e.marshalers = map[reflect.Type]string{}
	}
	if err := e.collect(types); err != nil {
		return nil, err
	}
	if err := e.checkNames(); err != nil {
		return nil, err
	}
	if err := e.marshalerErr(); err != nil {
		return nil, err
	}
	out := make(map[string]*apidoc.IRNode, len(e.defs))
	for internal, s := range e.defs {
		name := e.refName(internal)
		n, err := e.convert(&s, e.defTypes[internal], name)
		if err != nil {
			return nil, err
		}
		// A definition never carries null in type: a field's null is the policy's
		// and an element's is its reference's. A null-only declaration is left
		// whole, since stripping it leaves no type.
		if len(n.Types) != 1 || n.Types[0] != "null" {
			n = stripNull(n)
		}
		if r != nil && r.CloseObjects {
			n = closeObjects(n)
		}
		if err := apidoc.ValidateComponent(name, n); err != nil {
			return nil, fmt.Errorf("reflector: %w", err)
		}
		out[name] = n
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// engine: the jsonschema-go pass
// ---------------------------------------------------------------------------

type engine struct {
	policy    apidoc.NullabilityPolicy
	overrides map[reflect.Type]string

	// internal maps every type the engine asked a name for to its internal name.
	internal map[reflect.Type]string
	// defTypes maps an internal name back to the Go type it came from — the
	// engine's property map has no order, so conversion re-walks the struct.
	defTypes map[string]reflect.Type
	// final maps an internal name to the component name it is emitted under.
	final map[string]string
	// defs holds the collected engine schemas, deduped by internal name.
	defs map[string]jsonschema.Schema

	strict bool
	acked  map[reflect.Type]bool
	// marshalers maps every type recordMarshaler records to the interface it
	// writes its own JSON through.
	marshalers map[reflect.Type]string
	// componentDepth counts the `component`-tagged fields the walk is inside.
	componentDepth int
	// declaredDepth counts the enclosing nodes whose Go type declares its own
	// schema (Exposer, RawExposer).
	declaredDepth int

	jr   *jsonschema.Reflector
	opts []func(*jsonschema.ReflectContext)
	// declNull records whether a type's own Exposer or RawExposer declares null in type next to another type.
	declNull map[reflect.Type]bool
	// nullDefs holds the component names whose type declares null in type next to another type.
	nullDefs map[string]bool
}

func newEngine(policy apidoc.NullabilityPolicy, overrides map[reflect.Type]string) *engine {
	return &engine{
		policy:    policy,
		overrides: overrides,
		internal:  map[reflect.Type]string{},
		defTypes:  map[string]reflect.Type{},
		final:     map[string]string{},
		defs:      map[string]jsonschema.Schema{},
		declNull:  map[reflect.Type]bool{},
		nullDefs:  map[string]bool{},
	}
}

// collect runs the engine once per top type, gathering every definition.
func (e *engine) collect(types []reflect.Type) error {
	e.setup()
	for _, t := range types {
		st := apidoc.DerefType(t)
		if st == nil || st.Kind() != reflect.Struct {
			return fmt.Errorf("reflector: %v: only struct types can be reflected into components", t)
		}
		if _, err := e.jr.Reflect(reflect.New(st).Elem().Interface(), e.opts...); err != nil {
			return fmt.Errorf("reflector: reflecting %v: %w", st, err)
		}
	}
	e.markNullDefs()
	return nil
}

func (e *engine) setup() {
	e.jr = &jsonschema.Reflector{}
	e.opts = []func(*jsonschema.ReflectContext){
		jsonschema.RootRef,
		jsonschema.DefinitionsPrefix(defPrefix),
		// Untagged exported fields are serialized by encoding/json, so they are
		// part of the wire shape; the engine skips them without this.
		jsonschema.ProcessWithoutTags,
		// encoding/json writes an embedded slice, map or array as a field named
		// after its type; without this the engine reflects the whole struct as
		// the embedded collection.
		jsonschema.SkipEmbeddedMapsSlices,
		jsonschema.CollectDefinitions(func(name string, schema jsonschema.Schema) {
			if _, seen := e.defs[name]; !seen {
				e.defs[name] = schema
			}
		}),
		// The engine asks for a name for every named type, inlined scalars
		// included, and settles a clash itself with a "Type2" suffix, which would
		// silently rename a struct after a same-named scalar. A unique internal
		// name per type leaves the engine nothing to settle; ":" lies outside the
		// component-name alphabet, so it never meets a real name.
		jsonschema.InterceptDefName(func(t reflect.Type, defaultDefName string) string {
			if internal, ok := e.internal[t]; ok {
				return internal
			}
			e.readDeclaration(t)
			internal := "wireleaf:" + strconv.Itoa(len(e.internal))
			e.internal[t] = internal
			e.defTypes[internal] = t
			e.final[internal] = e.defName(t, defaultDefName)
			return internal
		}),
		// The POLICY owns nullability: strip whatever the engine
		// added, then re-derive it per field during conversion.
		jsonschema.InterceptNullability(func(params jsonschema.InterceptNullabilityParams) {
			if params.Schema != nil {
				params.Schema.RemoveType(jsonschema.Null)
			}
		}),
		// The engine adds null to every pointer's schema before it knows where the
		// schema lands, so a named type first reached through a pointer element
		// would keep it in its shared definition. Properties get null back from the
		// policy, elements from elementNull.
		jsonschema.InterceptSchema(func(params jsonschema.InterceptSchemaParams) (bool, error) {
			if !params.Processed {
				params.Schema.RemoveType(jsonschema.Null)
			}
			return false, nil
		}),
		// After the engine's own setup hook, so a declared schema wins; before
		// recordMarshaler, so the typeless result is not reported.
		jsonschema.InterceptSchema(opaqueCodec),
		// `doc` is the tag dialect huma uses on input structs; accepting it on
		// wire types and bodies gives the application ONE dialect. `description`
		// stays for swaggest compatibility; the two disagreeing is a bug, not a
		// preference, so it fails reflection.
		jsonschema.InterceptProp(func(params jsonschema.InterceptPropParams) error {
			if !params.Processed {
				return nil
			}
			doc, ok := params.Field.Tag.Lookup("doc")
			if !ok {
				return nil
			}
			if d := params.PropertySchema.Description; d != nil && *d != doc {
				return fmt.Errorf("reflector: %s: doc and description tags disagree (%q vs %q)", propPath(params), doc, *d)
			}
			params.PropertySchema.Description = &doc
			return nil
		}),
		// Runs after the doc hook, so a description from `doc` is already on
		// the value the tag replaces.
		jsonschema.InterceptProp(e.componentHook),
	}
	if e.strict {
		e.opts = append(e.opts, jsonschema.InterceptSchema(e.recordMarshaler))
	}
}

// checkNames refuses two DIFFERENT types claiming one component name, since one
// component would silently stand for two shapes; a name is claimed by every
// collected definition and by every reached type with an explicit override,
// inlined or not.
func (e *engine) checkNames() error {
	claims := map[string][]reflect.Type{}
	claim := func(name string, t reflect.Type) {
		if !slices.Contains(claims[name], t) {
			claims[name] = append(claims[name], t)
		}
	}
	for internal := range e.defs {
		claim(e.refName(internal), e.defTypes[internal])
	}
	for t, internal := range e.internal {
		if e.overrides[t] != "" {
			claim(e.final[internal], t)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(claims)) {
		ts := claims[name]
		if len(ts) < 2 {
			continue
		}
		// A definition named by a jsonschema.Struct value has no Go type here.
		key := func(t reflect.Type) string {
			if t == nil {
				return ""
			}
			return t.PkgPath() + "." + t.Name()
		}
		slices.SortFunc(ts, func(a, b reflect.Type) int { return strings.Compare(key(a), key(b)) })
		return fmt.Errorf("reflector: component name %q claimed by both %v and %v; use ReflectComponents' overrides to give one of them a distinct component name", name, ts[0], ts[1])
	}
	return nil
}

// refName maps an internal name to its component name; any other name (one a
// raw schema passes through the engine) is returned as is.
func (e *engine) refName(name string) string {
	if final, ok := e.final[name]; ok {
		return final
	}
	return name
}

// defName is the component name for a type: an override when one applies, the
// Go type name otherwise. The engine's own default is package-prefixed
// (ReflectortestSharedAux), which is not the wireleaf naming rule.
func (e *engine) defName(t reflect.Type, defaultDefName string) string {
	if name, ok := e.overrides[t]; ok && name != "" {
		return name
	}
	if n := t.Name(); n != "" {
		return n
	}
	return defaultDefName
}

// readDeclaration records whether t's own declaration puts null in type. It
// runs at t's first reach, before a property reach can edit a shared declared
// schema in place. A declaration that fails here declares no null; a real error
// is the engine's to report right after.
func (e *engine) readDeclaration(t reflect.Type) {
	if s, ok, err := declaration(t); ok {
		e.declNull[t] = err == nil && nullWithOther(s.Type)
	}
}

// declaration calls t's own Exposer or RawExposer on a zero value, in the order
// the engine's schema setup looks them up.
func declaration(t reflect.Type) (jsonschema.Schema, bool, error) {
	v, p := reflect.New(t).Elem().Interface(), reflect.New(t).Interface()
	var s jsonschema.Schema
	x, ok := v.(jsonschema.Exposer)
	if !ok {
		x, ok = p.(jsonschema.Exposer)
	}
	if ok {
		err := zeroCall(func() (err error) { s, err = x.JSONSchema(); return err })
		return s, true, err
	}
	raw, ok := v.(jsonschema.RawExposer)
	if !ok {
		raw, ok = p.(jsonschema.RawExposer)
	}
	if !ok {
		return s, false, nil
	}
	var b []byte
	if err := zeroCall(func() (err error) { b, err = raw.JSONSchemaBytes(); return err }); err != nil {
		return s, true, err
	}
	err := json.Unmarshal(b, &s)
	return s, true, err
}

// zeroCall runs f and returns a panic in it as an error.
func zeroCall(f func() error) (err error) {
	defer func() {
		// The engine calls a template's method on its own value; a zero one may not support it.
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return f()
}

func nullWithOther(t *jsonschema.Type) bool {
	return t != nil && t.SimpleTypes == nil && len(t.SliceOfSimpleTypeValues) > 1 &&
		slices.Contains(t.SliceOfSimpleTypeValues, jsonschema.Null)
}

func (e *engine) markNullDefs() {
	preparer := reflect.TypeFor[jsonschema.Preparer]()
	for _, internal := range slices.Sorted(maps.Keys(e.defs)) {
		t := e.defTypes[internal]
		if t == nil {
			continue
		}
		null, ok := e.declNull[t]
		if !ok {
			if !t.Implements(preparer) && !reflect.PointerTo(t).Implements(preparer) {
				continue
			}
			// A Preparer edits the schema the engine reflected, so only the
			// engine can reproduce it; a throwaway engine keeps the main pass's
			// names, definitions and marshaler records untouched, and an element
			// reach never shares its type with the stored definition.
			x := newEngine(e.policy, e.overrides)
			x.setup()
			// The recover spans the whole Reflect: the engine has no hook around the Preparer call alone.
			err := zeroCall(func() error {
				_, err := x.jr.Reflect(reflect.New(reflect.SliceOf(t)).Elem().Interface(), x.opts...)
				return err
			})
			null = err == nil && nullWithOther(x.defs[x.internal[t]].Type)
		}
		if null {
			e.nullDefs[e.refName(internal)] = true
		}
	}
}

// ---------------------------------------------------------------------------
// conversion: engine schema -> typed IR
// ---------------------------------------------------------------------------

// convert turns one engine schema into a typed IR node. t is the Go type the
// schema was reflected from, used to recover property order and to decide
// whether the node is a schema a type declares itself and whether its elements
// admit null; it may be nil.
func (e *engine) convert(s *jsonschema.Schema, t reflect.Type, path string) (*apidoc.IRNode, error) {
	if s == nil {
		return nil, fmt.Errorf("reflector: %s: nil schema", path)
	}
	if err := rejectExotica(s, path); err != nil {
		return nil, err
	}
	ext, err := e.extensions(s, path)
	if err != nil {
		return nil, err
	}
	if dt := apidoc.DerefType(t); dt != nil && exposesSchema(dt) {
		e.declaredDepth++
		defer func() { e.declaredDepth-- }()
	}

	types := simpleTypes(s.Type)
	var n *apidoc.IRNode

	switch {
	case s.Ref != nil:
		if len(s.Properties) > 0 || s.Items != nil || len(s.Enum) > 0 || hasArms(s) {
			return nil, fmt.Errorf("reflector: %s: $ref combined with a structural keyword is not representable", path)
		}
		n = &apidoc.IRNode{Kind: apidoc.KindRef, Ref: e.refName(strings.TrimPrefix(*s.Ref, defPrefix))}

	case hasArms(s):
		n, err = e.combinator(s, path)
		if err != nil {
			return nil, err
		}

	case len(s.Enum) > 0:
		if enumKindMismatch(s) {
			return nil, fmt.Errorf("reflector: %s: enum on an array or object lists values of another JSON type; put the enum on its elements with items.enum or additionalProperties.enum", path)
		}
		if len(types) == 0 {
			return nil, fmt.Errorf("reflector: %s: enum without a type is not canonical", path)
		}
		n = &apidoc.IRNode{Kind: apidoc.KindEnum, Types: types, Enum: append([]any(nil), s.Enum...)}

	case slices.Contains(types, "object") || s.Properties != nil || s.AdditionalProperties != nil:
		n, err = e.object(s, t, types, path)
		if err != nil {
			return nil, err
		}

	case slices.Contains(types, "array") || s.Items != nil:
		n, err = e.array(s, t, types, path)
		if err != nil {
			return nil, err
		}

	case len(types) > 0:
		n = &apidoc.IRNode{Kind: apidoc.KindScalar, Types: types}

	default:
		// A typeless schema (interface{}, json.RawMessage) models "anything",
		// and the IR has no kind for that — so this is the ONE place the
		// reflector deliberately reaches for the Opaque escape hatch. A bare
		// one is the empty fragment; one carrying keywords folds them INTO the
		// bytes, because the IR invariants forbid annotations ON an Opaque
		// node, which makes the fragment the only representable shape. Nothing
		// is dropped and nothing is refused.
		raw, err := e.opaqueBytes(s)
		if err != nil {
			return nil, fmt.Errorf("reflector: %s: %w", path, err)
		}
		// Through apidoc's own constructor, never a struct literal: it scans the
		// bytes for "$ref" so a reference made from INSIDE the fragment still
		// takes part in components assembly's dangling-ref check.
		frag, err := apidoc.OpaqueFragment(raw)
		if err != nil {
			return nil, fmt.Errorf("reflector: %s: %w", path, err)
		}
		return frag.IR(), nil
	}

	if err := e.applyAnnotations(n, s, path); err != nil {
		return nil, err
	}
	// Extensions go in through apidoc's own gate, one key at a time: it refuses
	// a standard keyword riding in Extensions and re-collects the "$ref" names
	// hiding inside extension values, which a direct map assignment would leave
	// invisible to the dangling-ref check.
	for _, k := range slices.Sorted(maps.Keys(ext)) {
		if err := n.SetExtension(k, ext[k]); err != nil {
			return nil, fmt.Errorf("reflector: %s: %w", path, err)
		}
	}
	return n, nil
}

// object builds an object node. When t is a struct the properties are ordered
// by the struct's own field order (embedded structs flattened in place) and
// their required/nullable facts come from the policy.
func (e *engine) object(s *jsonschema.Schema, t reflect.Type, types []string, path string) (*apidoc.IRNode, error) {
	n := &apidoc.IRNode{Kind: apidoc.KindObject, Types: types, Props: []apidoc.Prop{}}
	if len(n.Types) == 0 {
		n.Types = []string{"object"}
	}
	st := apidoc.DerefType(t)
	if st != nil && st.Kind() == reflect.Struct {
		if err := e.checkFlattenedComponentTags(st, path); err != nil {
			return nil, err
		}
		for _, f := range jsonFields(st) {
			sub, ok := s.Properties[f.name]
			if !ok || sub.TypeObject == nil {
				return nil, fmt.Errorf("reflector: %s: field %s (property %q) produced no schema", path, f.field.Name, f.name)
			}
			child, err := e.convert(sub.TypeObject, f.field.Type, path+"."+f.name)
			if err != nil {
				return nil, err
			}
			verdict := e.policy(f.field)
			child = stripNull(child)
			if verdict == apidoc.VerdictNull {
				child = apidoc.Nullable(child)
			}
			n.Props = append(n.Props, apidoc.Prop{
				Name:     f.name,
				Schema:   child,
				Required: verdict != apidoc.VerdictOptional,
			})
		}
	} else if len(s.Properties) > 0 {
		return nil, fmt.Errorf("reflector: %s: properties without a struct type to order them by", path)
	}
	if s.AdditionalProperties != nil {
		switch {
		case s.AdditionalProperties.TypeBoolean != nil:
			n.AdditionalProperties = *s.AdditionalProperties.TypeBoolean
		case s.AdditionalProperties.TypeObject != nil:
			var vt reflect.Type
			if st != nil && st.Kind() == reflect.Map {
				vt = st.Elem()
			}
			ap, err := e.convert(s.AdditionalProperties.TypeObject, vt, path+".additionalProperties")
			if err != nil {
				return nil, err
			}
			n.AdditionalProperties = e.elementNull(ap, t)
		}
	}
	return n, nil
}

// array builds an array node.
func (e *engine) array(s *jsonschema.Schema, t reflect.Type, types []string, path string) (*apidoc.IRNode, error) {
	n := &apidoc.IRNode{Kind: apidoc.KindArray, Types: types}
	if len(n.Types) == 0 {
		n.Types = []string{"array"}
	}
	var et reflect.Type
	if dt := apidoc.DerefType(t); dt != nil && (dt.Kind() == reflect.Slice || dt.Kind() == reflect.Array) {
		et = dt.Elem()
	}
	switch {
	case s.Items != nil && len(s.Items.SchemaArray) > 0:
		return nil, fmt.Errorf("reflector: %s: tuple-form %q is not representable", path, "items")
	case s.Items == nil || s.Items.SchemaOrBool == nil || s.Items.SchemaOrBool.TypeObject == nil:
		// No usable item schema (absent, or the boolean form): the items admit
		// anything, which the IR spells as the empty Opaque fragment.
		n.Items = &apidoc.IRNode{Kind: apidoc.KindOpaque, Opaque: json.RawMessage("{}")}
	default:
		items, err := e.convert(s.Items.SchemaOrBool.TypeObject, et, path+".items")
		if err != nil {
			return nil, err
		}
		n.Items = e.elementNull(items, t)
	}
	return n, nil
}

// combinator builds an anyOf/oneOf/allOf node.
func (e *engine) combinator(s *jsonschema.Schema, path string) (*apidoc.IRNode, error) {
	arms := func(label string, in []jsonschema.SchemaOrBool) ([]*apidoc.IRNode, error) {
		out := make([]*apidoc.IRNode, 0, len(in))
		for i, a := range in {
			if a.TypeObject == nil {
				return nil, fmt.Errorf("reflector: %s: boolean %s arm is not representable", path, label)
			}
			n, err := e.convert(a.TypeObject, nil, fmt.Sprintf("%s.%s[%d]", path, label, i))
			if err != nil {
				return nil, err
			}
			out = append(out, n)
		}
		// A second arm admitting null would make null match two oneOf arms.
		if !slices.ContainsFunc(out, isNullArm) {
			for i := range out {
				out[i] = e.refNull(out[i])
			}
		}
		return out, nil
	}
	n := &apidoc.IRNode{Kind: apidoc.KindCombinator}
	groups := []struct {
		label string
		in    []jsonschema.SchemaOrBool
		dst   *[]*apidoc.IRNode
	}{
		{"anyOf", s.AnyOf, &n.AnyOf},
		{"oneOf", s.OneOf, &n.OneOf},
		{"allOf", s.AllOf, &n.AllOf},
	}
	nonEmpty := 0
	for _, g := range groups {
		if len(g.in) > 0 {
			nonEmpty++
		}
	}
	if nonEmpty > 1 {
		return nil, fmt.Errorf("reflector: %s: more than one of anyOf/oneOf/allOf is not representable", path)
	}
	for _, g := range groups {
		if len(g.in) == 0 {
			continue
		}
		a, err := arms(g.label, g.in)
		if err != nil {
			return nil, err
		}
		*g.dst = a
	}
	return n, nil
}

// ---------------------------------------------------------------------------
// canonical nullability idioms
// ---------------------------------------------------------------------------

// stripNull removes the null type from a property's schema or a definition,
// whether the engine or an Exposer declared it: a field's null is the policy's
// verdict alone, and a definition's is carried by its references. An element or
// a combinator arm keeps a declared null, and elementNull adds a pointer
// element's.
func stripNull(n *apidoc.IRNode) *apidoc.IRNode {
	if n == nil || !slices.Contains(n.Types, "null") {
		return n
	}
	c := *n
	c.Types = slices.DeleteFunc(slices.Clone(n.Types), func(t string) bool { return t == "null" })
	return &c
}

// elementNull widens a pointer element of a slice, array or map to admit null:
// encoding/json writes null for a nil pointer element and no field option can
// omit it. Inside a schema that a type declares itself (Exposer, RawExposer),
// the declaration owns its elements, because such a type usually writes its own
// bytes. A reference to a type that declares null in its own type is wrapped
// too, outside a declared schema.
func (e *engine) elementNull(n *apidoc.IRNode, container reflect.Type) *apidoc.IRNode {
	n = e.refNull(n)
	if e.declaredDepth > 0 {
		return n
	}
	ct := apidoc.DerefType(container)
	if ct == nil {
		return n
	}
	switch ct.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
		if ct.Elem().Kind() == reflect.Pointer {
			return apidoc.Nullable(n)
		}
	}
	return n
}

// refNull carries a referenced type's declared null to a non-property use site;
// a reference written inside a declared schema belongs to that declaration.
func (e *engine) refNull(n *apidoc.IRNode) *apidoc.IRNode {
	if e.declaredDepth == 0 && n.Kind == apidoc.KindRef && e.nullDefs[n.Ref] {
		return apidoc.Nullable(n)
	}
	return n
}

func isNullArm(n *apidoc.IRNode) bool {
	return n.Kind == apidoc.KindScalar && slices.Equal(n.Types, []string{"null"})
}

func exposesSchema(t reflect.Type) bool {
	exposer := reflect.TypeFor[jsonschema.Exposer]()
	raw := reflect.TypeFor[jsonschema.RawExposer]()
	pt := reflect.PointerTo(t)
	return t.Implements(exposer) || t.Implements(raw) || pt.Implements(exposer) || pt.Implements(raw)
}

// ---------------------------------------------------------------------------
// keyword translation
// ---------------------------------------------------------------------------

// rejectExotica rejects the engine-side keywords the IR does not model. Meeting
// one is a conversion ERROR naming the keyword (typed ingress: an unmodelled
// construct is a bug to surface, not a silent drop).
func rejectExotica(s *jsonschema.Schema, path string) error {
	for _, k := range []struct {
		name string
		set  bool
	}{
		{"$id", s.ID != nil},
		{"$schema", s.Schema != nil},
		{"$comment", s.Comment != nil},
		{"additionalItems", s.AdditionalItems != nil},
		{"contains", s.Contains != nil},
		{"patternProperties", len(s.PatternProperties) > 0},
		{"dependencies", len(s.Dependencies) > 0},
		{"propertyNames", s.PropertyNames != nil},
		{"if", s.If != nil},
		{"then", s.Then != nil},
		{"else", s.Else != nil},
		{"not", s.Not != nil && s.Not.TypeObject == nil},
		{"definitions", len(s.Definitions) > 0},
	} {
		if k.set {
			return fmt.Errorf("reflector: %s: keyword %q is outside the typed IR", path, k.name)
		}
	}
	return nil
}

// opaqueBytes renders a typeless schema as the JSON fragment an Opaque node
// carries. Two normalizations happen on the way:
//
//   - every "$ref" is rewritten from the engine's "#/definitions/" location to
//     apidoc.RefPrefix, exactly as the KindRef path does — the fragment is
//     emitted verbatim, so a ref left in engine coordinates would neither
//     resolve in the document nor be recognized by the dangling-ref check;
//   - the bytes are re-marshalled from a map, because the engine's own
//     marshaller merges ExtraProperties in map-iteration order. encoding/json
//     writes map keys SORTED, which is what makes the fragment — and therefore
//     the whole component — byte-identical between two runs.
func (e *engine) opaqueBytes(s *jsonschema.Schema) (json.RawMessage, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, fmt.Errorf("typeless schema is not serializable: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("typeless schema is not serializable: %w", err)
	}
	if len(m) == 0 {
		return json.RawMessage("{}"), nil
	}
	out, err := json.Marshal(rewriteRefs(m, e.refName))
	if err != nil {
		return nil, fmt.Errorf("typeless schema is not serializable: %w", err)
	}
	return out, nil
}

// rewriteRefs walks a decoded JSON value and moves every "$ref" from the
// engine's definitions location to the document's component location, passing
// the bare name through rename. Values that are not refs are returned untouched.
func rewriteRefs(v any, rename func(string) string) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, sub := range t {
			if k == "$ref" {
				if s, ok := sub.(string); ok {
					out[k] = apidoc.RefPrefix + rename(strings.TrimPrefix(s, defPrefix))
					continue
				}
			}
			out[k] = rewriteRefs(sub, rename)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, sub := range t {
			out[i] = rewriteRefs(sub, rename)
		}
		return out
	default:
		return v
	}
}

// extensions splits the engine's unmatched keys: "x-" keys are document-only
// Extensions, anything else is a keyword the IR should have modelled.
func (e *engine) extensions(s *jsonschema.Schema, path string) (map[string]any, error) {
	if len(s.ExtraProperties) == 0 {
		return nil, nil
	}
	out := make(map[string]any, len(s.ExtraProperties))
	for k, v := range s.ExtraProperties {
		if !strings.HasPrefix(k, "x-") {
			return nil, fmt.Errorf("reflector: %s: keyword %q is outside the typed IR", path, k)
		}
		// An extension value is arbitrary JSON and may carry a "$ref"; it is
		// rewritten into document coordinates like every other ref.
		out[k] = rewriteRefs(v, e.refName)
	}
	return out, nil
}

// applyAnnotations copies the typed validation/annotation keywords across. They
// never ride in Extensions: the IR has a field for each.
func (e *engine) applyAnnotations(n *apidoc.IRNode, s *jsonschema.Schema, path string) error {
	n.Minimum = s.Minimum
	n.Maximum = s.Maximum
	n.ExclusiveMinimum = s.ExclusiveMinimum
	n.ExclusiveMaximum = s.ExclusiveMaximum
	n.MultipleOf = s.MultipleOf
	n.MaxLength = intPtr(s.MaxLength)
	n.MinLength = intVal(s.MinLength)
	n.MaxItems = intPtr(s.MaxItems)
	n.MinItems = intVal(s.MinItems)
	n.MaxProperties = intPtr(s.MaxProperties)
	n.MinProperties = intVal(s.MinProperties)
	if s.UniqueItems != nil {
		n.UniqueItems = *s.UniqueItems
	}
	n.Pattern = str(s.Pattern)
	n.Format = str(s.Format)
	n.Description = str(s.Description)
	n.Title = str(s.Title)
	n.ContentEncoding = str(s.ContentEncoding)
	n.ContentMediaType = str(s.ContentMediaType)
	if s.Const != nil {
		n.Const = *s.Const
	}
	if s.Default != nil {
		n.Default = *s.Default
	}
	if len(s.Examples) > 0 {
		n.Examples = append([]any(nil), s.Examples...)
	}
	if s.ReadOnly != nil {
		n.ReadOnly = *s.ReadOnly
	}
	if s.WriteOnly != nil {
		n.WriteOnly = *s.WriteOnly
	}
	if s.Deprecated != nil {
		n.Deprecated = *s.Deprecated
	}
	if s.Not != nil && s.Not.TypeObject != nil {
		// A "not" arm is reachable only through an Exposer; it is modelled, but
		// it carries no Go type to order properties by. It converts through THIS
		// engine (same overrides, same policy) and its errors propagate: a
		// swallowed error here would silently drop the arm and widen the schema.
		sub, err := e.convert(s.Not.TypeObject, nil, path+".not")
		if err != nil {
			return err
		}
		n.Not = e.refNull(sub)
	}
	return nil
}

// ---------------------------------------------------------------------------
// struct walk (encoding/json rules)
// ---------------------------------------------------------------------------

// visibleField is one serialized field of a struct, in declaration order.
type visibleField struct {
	name   string
	field  reflect.StructField
	depth  int
	tagged bool
}

// jsonFields returns the fields encoding/json serializes for t, in declaration
// order, with untagged embedded structs FLATTENED IN PLACE — the promoted field
// takes the embedded field's position, it is not appended at the end.
//
// A json name declared at several embedding depths is resolved by DEPTH
// DOMINANCE, the same rule graph.Compile's deriveShape (graph/compile.go)
// mirrors — keep the two in lockstep: the unique shallowest field wins (the
// standard Base-embed-override idiom); a tie at the shallowest depth is broken
// in favour of a SINGLE json-tagged candidate; a tie that survives both rules
// makes encoding/json drop the name entirely, so it is dropped here too — the
// document must not promise a key the encoder never writes.
func jsonFields(t reflect.Type) []visibleField {
	var cands []visibleField
	collectFields(t, 0, map[reflect.Type]bool{}, &cands)

	// per name: the shallowest depth, how many candidates share it, and how many
	// of THOSE carry an explicit json tag name.
	type dominance struct{ depth, tied, tagged int }
	best := make(map[string]dominance, len(cands))
	for _, c := range cands {
		d, ok := best[c.name]
		switch {
		case !ok || c.depth < d.depth:
			d = dominance{depth: c.depth, tied: 1}
			if c.tagged {
				d.tagged = 1
			}
		case c.depth == d.depth:
			d.tied++
			if c.tagged {
				d.tagged++
			}
		}
		best[c.name] = d
	}

	out := make([]visibleField, 0, len(cands))
	for _, c := range cands {
		d := best[c.name]
		if c.depth != d.depth {
			continue // dominated by a shallower declaration: legally shadowed
		}
		if d.tied > 1 {
			if d.tagged != 1 || !c.tagged {
				continue // the tagged sibling wins, or the tie kills the name
			}
		}
		out = append(out, c)
	}
	return out
}

// collectFields appends every serialized field of t (recursing through
// flattened embeds, in place) to out, tagging each with its embedding depth.
func collectFields(t reflect.Type, depth int, inProgress map[reflect.Type]bool, out *[]visibleField) {
	if inProgress[t] {
		return // a self-embedding struct cannot terminate; stop the recursion
	}
	inProgress[t] = true
	defer delete(inProgress, t)

	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name := tagName(tag)
		if f.Anonymous && name == "" {
			if et := apidoc.DerefType(f.Type); et != nil && et.Kind() == reflect.Struct {
				collectFields(et, depth+1, inProgress, out)
				continue
			}
		}
		if f.PkgPath != "" { // unexported
			continue
		}
		tagged := name != ""
		if name == "" {
			name = f.Name
		}
		*out = append(*out, visibleField{name: name, field: f, depth: depth, tagged: tagged})
	}
}

// tagName is the property name a json tag asks for ("" when it asks for none).
func tagName(tag string) string {
	if i := strings.Index(tag, ","); i >= 0 {
		return tag[:i]
	}
	return tag
}

// ---------------------------------------------------------------------------
// one-type helpers
// ---------------------------------------------------------------------------

// Reflect reflects a single wire struct T into its flat OAS-3.1 object schema
// through the SAME pipeline ReflectComponents uses, so the two agree on shape,
// naming and nullability.
//
// It is NOT byte-identical to what the emitter writes for the same type: the
// result is carried across through apidoc.RawFragment, which orders properties
// by sorted key (a Go map has no order) and decodes every number as float64.
// Reach for ReflectComponents when declaration order or exact numeric types
// matter.
//
// Only the top-level schema of T is returned; nested struct fields reflect to
// $refs. Panics on a non-struct T or a reflection error: Reflect runs at
// registration/test time, never per-request.
func Reflect[T any]() apidoc.Schema {
	return reflectOne(reflect.TypeFor[T]())
}

// ReflectType is the reflect.Type-keyed sibling of Reflect, for callers holding
// a runtime type. Same contract and panics as Reflect.
func ReflectType(t reflect.Type) apidoc.Schema { return reflectOne(t) }

func reflectOne(orig reflect.Type) apidoc.Schema {
	t := apidoc.DerefType(orig)
	if t == nil || t.Kind() != reflect.Struct {
		panic(fmt.Sprintf("reflector: Reflect[%v]: T must be a struct", orig))
	}
	r := &Reflector{}
	out, err := r.ReflectComponents([]reflect.Type{t}, nil)
	if err != nil {
		panic(fmt.Sprintf("reflector: Reflect[%s]: %v", t, err))
	}
	// With no overrides the component name is just the Go type name; an
	// anonymous struct's "" never matches a component and panics below.
	name := t.Name()
	top, ok := out[name]
	if !ok {
		panic(fmt.Sprintf("reflector: Reflect[%s]: the top component %q was not emitted", t, name))
	}
	raw, err := json.Marshal(top)
	if err != nil {
		panic(fmt.Sprintf("reflector: Reflect[%s]: %v", t, err))
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		panic(fmt.Sprintf("reflector: Reflect[%s]: %v", t, err))
	}
	return apidoc.RawFragment(m)
}

// ---------------------------------------------------------------------------
// small helpers
// ---------------------------------------------------------------------------

// simpleTypes flattens the engine's type union into the IR's string slice; null
// goes last, the order apidoc.Nullable writes, whatever order a declaration used.
func simpleTypes(t *jsonschema.Type) []string {
	if t == nil {
		return nil
	}
	if t.SimpleTypes != nil {
		return []string{string(*t.SimpleTypes)}
	}
	out := make([]string, 0, len(t.SliceOfSimpleTypeValues))
	null := false
	for _, st := range t.SliceOfSimpleTypeValues {
		if st == jsonschema.Null {
			null = true
			continue
		}
		out = append(out, string(st))
	}
	if null {
		out = append(out, "null")
	}
	return out
}

func hasArms(s *jsonschema.Schema) bool {
	return len(s.AnyOf) > 0 || len(s.OneOf) > 0 || len(s.AllOf) > 0
}

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// intPtr narrows an optional int64 keyword to the IR's *int.
func intPtr(v *int64) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

// intVal narrows a NON-pointer int64 keyword. The engine models minLength,
// minItems and minProperties as plain int64, so a zero is indistinguishable
// from an absent keyword and is treated as absent (it constrains nothing).
func intVal(v int64) *int {
	if v == 0 {
		return nil
	}
	n := int(v)
	return &n
}

// enumKindMismatch reports an enum on an array or object schema whose
// non-nil member is not of the container's JSON kind: such an enum almost
// always meant its elements.
func enumKindMismatch(s *jsonschema.Schema) bool {
	var open byte
	switch {
	case s.Items != nil:
		open = '['
	case len(s.Properties) > 0 || s.AdditionalProperties != nil:
		open = '{'
	default:
		return false
	}
	for _, m := range s.Enum {
		if m == nil {
			continue
		}
		if b, err := json.Marshal(m); err == nil && len(b) > 0 && b[0] != open {
			return true
		}
	}
	return false
}
