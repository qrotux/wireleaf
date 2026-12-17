// Package reflector is wireleaf's canonical struct reflector: it turns Go wire
// structs into typed apidoc IR components.
//
// The walk follows encoding/json, through jsonshape: a type is described as
// encoding/json writes it at the position it is met, its codec methods
// included, and the result is independent of the order of the requested
// types.
//
//   - a field's nullability is decided by the apidoc.NullabilityPolicy and an
//     element's by its Go type: a nullable scalar widens to
//     {"type":["T","null"]}, a nullable component reference becomes
//     anyOf[$ref,{"type":"null","enum":[null]}], and the keyword "nullable" is never emitted;
//   - required is the policy's verdict too (absence of an omit option), not a
//     `required` tag;
//   - property ORDER is the order encoding/json writes the fields in;
//   - a standard keyword the IR does not model is an ERROR naming the keyword,
//     never a silent drop; "x-" keys land in Extensions. The one exception is a
//     TYPELESS schema (interface{}, json.RawMessage), which has no IR kind at
//     all: it is a single Opaque node whose bytes are the whole fragment.
//
// User-declared schemas keep working through swaggest/jsonschema-go's
// interfaces, recognised by method set without importing it.
//
// The package passes apidoc/reflectortest in full.
package reflector

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/internal/schemaref"
)

// defPrefix is the definitions prefix of a swaggest declaration's $ref. It
// never reaches the IR: a $ref carries the bare component name
// (apidoc.RefPrefix is applied by the serializer).
const defPrefix = "#/definitions/"

// Reflector renders Go wire structs into typed IR components.
//
// The zero value is ready to use and applies apidoc.DefaultNullability. It is
// stateless between calls.
type Reflector struct {
	// Nullability decides, per struct field, whether the field is required and
	// whether it admits null. nil means apidoc.DefaultNullability.
	Nullability apidoc.NullabilityPolicy

	// Marshalers acknowledges types the marshaler check reports, whatever the
	// report's label; keys are normalized through apidoc.DerefType, and a
	// pointer cycle such as type P *P, which the walk refuses wherever it meets one,
	// is skipped. Without an acknowledgement, ReflectComponents fails on every reachable type
	// whose schema may not match the bytes its codec methods write or read.
	Marshalers map[reflect.Type]bool

	// CloseObjects sets additionalProperties to false on every object schema
	// ReflectComponents returns that does not set it.
	CloseObjects bool

	// Substitutes describes each key type's wire form by another Go type;
	// keys are normalized through apidoc.DerefType.
	Substitutes map[reflect.Type]Substitute
}

// Substitute describes a type's wire form by another Go type.
type Substitute struct {
	// As is the type whose schema describes the wire form.
	As reflect.Type
	// Null reports that the type writes null by itself.
	Null bool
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
// name of THAT type only; every other type is named by ComponentName.
//
// An ANONYMOUS struct has no Go type name, so it yields NO definition: it is
// INLINED wherever it appears, and a root anonymous type is simply absent from
// the result map (an override cannot rescue it).
// Callers that require a named component must therefore name the type.
//
// The result is independent of the order of types: the roots are walked
// sorted by package path, type spelling, then fields and method names, and
// when several fail, the error returned is the first in that sorted order.
// Roots alike in all of these keep the caller's order.
func (r *Reflector) ReflectComponents(types []reflect.Type, overrides map[reflect.Type]string) (map[string]*apidoc.IRNode, error) {
	// Ahead of the walk, whose root order dereferences each root; of several
	// such roots the error names the first by package path and spelling.
	var refused error
	first := ""
	for _, t := range types {
		if c, err := rootCycle(t); err != nil {
			if key := c.PkgPath() + " " + t.String(); refused == nil || key < first {
				refused, first = err, key
			}
		}
	}
	if refused != nil {
		return nil, refused
	}
	return r.walkComponents(types, overrides)
}

// ---------------------------------------------------------------------------
// canonical nullability idioms
// ---------------------------------------------------------------------------

// stripNull removes the null type from a property's schema or a definition,
// whether a reach or a declaration put it there: a field's null is the policy's
// verdict alone, and a definition's is carried by its references. A node typed
// exactly null keeps it, as null is all it admits.
func stripNull(n *apidoc.IRNode) *apidoc.IRNode {
	if n == nil || !slices.Contains(n.Types, "null") || slices.Equal(n.Types, []string{"null"}) {
		return n
	}
	c := *n
	c.Types = slices.DeleteFunc(slices.Clone(n.Types), func(t string) bool { return t == "null" })
	return &c
}

// isNullArm reports an arm that admits null alone: the null-only node, or a
// reference to a definition that is one, read back by its component name.
func (w *walker) isNullArm(n *apidoc.IRNode) bool {
	if n.Kind != apidoc.KindRef {
		return nullOnly(n)
	}
	return w.namedNull(n.Ref, nullAlone)
}

// nullKind is what a by-name judgement asks of a definition: that it admits
// null alone, admits null next to another type, admits it by being a typeless
// object or array, or is a oneOf or anyOf an arm of which admits it.
type nullKind uint8

const (
	nullAlone nullKind = iota
	nullBeside
	nullTypeless
	nullArms
)

// nullAsk is an answer a by-name judgement gave about the definition named
// name.
type nullAsk struct {
	name   string
	kind   nullKind
	answer bool
}

// namedNull judges the definition a $ref names against the finished run when
// there is one, and records the answer.
func (w *walker) namedNull(name string, kind nullKind) bool {
	src, ended := w, false
	if w.finished != nil {
		src, ended = w.finished, true
	}
	v := src.nullFact(name, kind, ended)
	w.asked[nullAsk{name, kind, v}] = true
	return v
}

func (w *walker) nullFact(name string, kind nullKind, ended bool) bool {
	return w.nullFactOn(name, kind, ended, nil)
}

// nullFactOn is nullFact with the union definitions whose arms are being
// judged on the way, so that a cycle of them admits no null through itself.
func (w *walker) nullFactOn(name string, kind nullKind, ended bool, on map[string]bool) bool {
	if kind == nullArms {
		if on[name] {
			return false
		}
		if on == nil {
			on = map[string]bool{}
		}
		on[name] = true
		defer delete(on, name)
	}
	byName := func(ref string) bool {
		return w.nullFactOn(ref, nullAlone, ended, on) || w.nullFactOn(ref, nullTypeless, ended, on) || w.nullFactOn(ref, nullArms, ended, on)
	}
	union := func(n *apidoc.IRNode) bool { return n.Kind == apidoc.KindCombinator && admitsNullBy(n, byName) }
	for t, d := range w.defs {
		if w.name(t) != name || !d.referable(ended) {
			continue
		}
		switch {
		case kind == nullAlone && ownedForm(d, nullOnly),
			kind == nullBeside && w.admitsNull(t),
			kind == nullTypeless && ownedForm(d, typelessNullArm),
			kind == nullArms && ownedForm(d, union):
			return true
		}
	}
	return false
}

// answersHeld reports that every by-name judgement of the run answered as its
// finished definitions do.
func (w *walker) answersHeld() bool {
	for a := range w.asked {
		if w.nullFact(a.name, a.kind, true) != a.answer {
			return false
		}
	}
	for name, v := range w.claimAsked {
		if w.claims(name) != v {
			return false
		}
	}
	return true
}

// ownedForm applies is to the definition's component, the form that owns
// its name. A failing method vetoes the zero receiver's form, which is built
// without it, not a form placed from value reaches.
func ownedForm(d *definition, is func(*apidoc.IRNode) bool) bool {
	n := d.form()
	return n != nil && (n != d.own || d.fail == nil) && is(n)
}

func nullOnly(n *apidoc.IRNode) bool {
	return n.Kind == apidoc.KindScalar && slices.Equal(n.Types, []string{"null"})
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
// $refs; a struct written as text returns its string schema. Panics
// on a non-struct T or a reflection error: Reflect runs at registration/test
// time, never per-request.
func Reflect[T any]() apidoc.Schema {
	return reflectOne(reflect.TypeFor[T]())
}

// ReflectType is the reflect.Type-keyed sibling of Reflect, for callers holding
// a runtime type. Same contract and panics as Reflect.
func ReflectType(t reflect.Type) apidoc.Schema { return reflectOne(t) }

func reflectOne(orig reflect.Type) apidoc.Schema {
	if _, err := rootCycle(orig); err != nil {
		panic(fmt.Sprintf("reflector: Reflect[%v]: %v", orig, err))
	}
	t := apidoc.DerefType(orig)
	if t == nil || t.Kind() != reflect.Struct {
		panic(fmt.Sprintf("reflector: Reflect[%v]: T must be a struct", orig))
	}
	// An anonymous struct's "" never matches a component and panics below.
	name := ComponentName(t)
	var overrides map[reflect.Type]string
	refused := name != "" && apidoc.ValidateComponentName(name) != nil
	if refused {
		// The top schema is returned inline, so a name outside the alphabet
		// matters only when T refers to itself. No Go or generated name holds
		// a '.', so none collides with the placeholder.
		name = "reflector.inline"
		overrides = map[reflect.Type]string{t: name}
	}
	r := &Reflector{}
	out, err := r.ReflectComponents([]reflect.Type{t}, overrides)
	if err != nil {
		panic(fmt.Sprintf("reflector: Reflect[%s]: %v", t, err))
	}
	if refused {
		raw, err := json.Marshal(out)
		if err != nil {
			panic(fmt.Sprintf("reflector: Reflect[%s]: %v", t, err))
		}
		var comps map[string]any
		if err := json.Unmarshal(raw, &comps); err != nil {
			panic(fmt.Sprintf("reflector: Reflect[%s]: %v", t, err))
		}
		for _, c := range comps {
			if slices.Contains(schemaref.Refs(c), apidoc.RefPrefix+name) {
				panic(fmt.Sprintf("reflector: Reflect[%s]: %v", t, nameRefusal(t, apidoc.ValidateComponentName(ComponentName(t)))))
			}
		}
	}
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
