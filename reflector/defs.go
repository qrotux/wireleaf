package reflector

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"

	"github.com/qrotux/wireleaf/apidoc"
)

// definition is a named type's own schema, built once per call without any
// reach's context, so that its placement depends on the type alone.
type definition struct {
	node *apidoc.IRNode
	// inline: every reach gets a copy of node instead of a $ref.
	inline bool
	// root: the type was requested, so an inline node is emitted too, unless
	// it is a $ref, which no component stands for.
	root bool
	// building: a reach met now is recursive and gets a $ref.
	building bool
	// null: node's type lists null next to another type, so an element or map
	// value reference to it admits null.
	null bool
	// live: a root, or used by a reach a root leads to.
	live bool
}

func (d *definition) emitted() bool {
	return d.live && (!d.inline || d.root && d.node.Kind != apidoc.KindRef)
}

var (
	numberType    = reflect.TypeFor[json.Number]()
	byteSliceType = reflect.TypeFor[[]byte]()
)

// swaggestPkg is swaggest's package path: its types are matched by path and
// name so that the walk does not import it.
const swaggestPkg = "github.com/swaggest/jsonschema-go"

func isDate(t reflect.Type) bool { return t.PkgPath() == swaggestPkg && t.Name() == "Date" }

// definable reports whether t, a non-pointer type, is a definition candidate.
// The others are inlined at every reach. A kind encoding/json cannot write is
// never one, so its error names the reach.
func definable(t reflect.Type) bool {
	if t.Name() == "" || t.PkgPath() == "" || t == timeType || t == rawMessageType || isDate(t) {
		return false
	}
	switch t.Kind() {
	case reflect.Func, reflect.Chan, reflect.Complex64, reflect.Complex128, reflect.UnsafePointer, reflect.Uintptr:
		return false
	}
	return !schemaInliner(t)
}

// schemaInliner reports swaggest's SchemaInliner marker, InlineJSONSchema(),
// in t's own method set, which is where swaggest looks for it.
func schemaInliner(t reflect.Type) bool {
	m, ok := t.MethodByName("InlineJSONSchema")
	if !ok {
		return false
	}
	in := 1
	if t.Kind() == reflect.Interface {
		in = 0
	}
	return m.Type.NumIn() == in && m.Type.NumOut() == 0
}

// define returns t's definition, building it at the first reach.
func (w *walker) define(t reflect.Type) (*definition, error) {
	if d, ok := w.defs[t]; ok {
		return d, nil
	}
	d := &definition{building: true}
	w.defs[t] = d
	// A definition's own reaches are reported whatever reach builds it first;
	// whether they count is decided by its liveness.
	ctx, untracked, bare := w.ctx, w.untracked, w.bare
	w.ctx, w.untracked, w.bare = t, 0, false
	n, err := w.build(t, w.name(t), nil, reach{addressable: true}, w.roots[t])
	w.ctx, w.untracked, w.bare = ctx, untracked, bare
	d.building = false
	if err != nil {
		return nil, err
	}
	d.node, d.inline, d.null = n, trivial(n, t), nullWithOtherType(n)
	return d, nil
}

// use records that the definition being built, or the walk outside any, takes
// t's definition.
func (w *walker) use(t reflect.Type) {
	used := w.uses[w.ctx]
	if used == nil {
		used = map[reflect.Type]bool{}
		w.uses[w.ctx] = used
	}
	used[t] = true
}

// live is the set of definitions the roots lead to through their uses.
func (w *walker) live() map[reflect.Type]bool {
	live := map[reflect.Type]bool{}
	var mark func(t reflect.Type)
	mark = func(t reflect.Type) {
		if live[t] {
			return
		}
		live[t] = true
		for u := range w.uses[t] {
			mark(u)
		}
	}
	for u := range w.uses[nil] {
		mark(u)
	}
	for t, d := range w.defs {
		if d.root {
			mark(t)
		}
	}
	return live
}

// sameSchema reports whether two nodes serialise to the same bytes.
func sameSchema(a, b *apidoc.IRNode) bool {
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(x, y)
}

// trivial reports whether a type's own schema stays inline, by swaggest's
// IsTrivial and the $ref test before it: a $ref, or a scalar type with
// annotations only. minimum 0 counts as an annotation on an unsigned kind,
// judged on t itself so that a pointer reach decides the same as a value one;
// a declared schema has no Go kind to swaggest, so any minimum counts there.
func trivial(n *apidoc.IRNode, t reflect.Type) bool {
	if n.Kind == apidoc.KindRef {
		return true
	}
	if n.Kind != apidoc.KindScalar || len(n.Types) == 0 {
		return false
	}
	if len(n.Types) > 1 && !slices.Contains(n.Types, "null") {
		return false
	}
	if n.Minimum != nil && (*n.Minimum != 0 || !isUnsigned(t.Kind()) || declares(t)) {
		return false
	}
	return n.Maximum == nil && n.ExclusiveMinimum == nil && n.ExclusiveMaximum == nil && n.MultipleOf == nil &&
		isZero(n.MinLength) && n.MaxLength == nil && n.Pattern == "" && n.Format == "" &&
		isZero(n.MinItems) && n.MaxItems == nil && !n.UniqueItems && isZero(n.MinProperties) && n.MaxProperties == nil &&
		n.Const == nil && len(n.Enum) == 0 && n.Not == nil
}

// isZero reports an absent or zero lower bound, which swaggest cannot tell
// apart.
func isZero(v *int) bool { return v == nil || *v == 0 }

func isUnsigned(k reflect.Kind) bool {
	switch k {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return true
	}
	return false
}

func nullWithOtherType(n *apidoc.IRNode) bool {
	return len(n.Types) > 1 && slices.Contains(n.Types, "null")
}

// component is a definition's emitted form. It never carries null in type,
// which its references carry instead, unless null is all it admits.
func component(n *apidoc.IRNode) *apidoc.IRNode {
	if slices.Equal(n.Types, []string{"null"}) {
		return n
	}
	return stripNull(n)
}

// refNull widens a $ref element or map value to null when the definition it
// names lists null in its own type. A property's null is the policy's
// instead.
func (w *walker) refNull(n *apidoc.IRNode, t reflect.Type) *apidoc.IRNode {
	if n.Kind != apidoc.KindRef || !w.admitsNull(apidoc.DerefType(t)) {
		return n
	}
	return apidoc.Nullable(n)
}

// admitsNull reports that t's definition lists null in its own type. A
// Preparer type's fact comes from its own schema, built by a walk of its own,
// so a reference met while t is still being built knows it too, and the
// result does not depend on which root reaches t first.
func (w *walker) admitsNull(t reflect.Type) bool {
	if preparer(t) && !declares(t) {
		if w.isolated {
			return false
		}
		if v, ok := w.nullFacts[t]; ok {
			return v
		}
		x := &walker{
			policy: w.policy, overrides: w.overrides, root: w.root, roots: w.roots, isolated: true,
			defs: map[reflect.Type]*definition{}, reached: map[reflect.Type]bool{}, uses: map[reflect.Type]map[reflect.Type]bool{},
		}
		d, err := x.define(t)
		v := err == nil && nullWithOtherType(d.node)
		w.nullFacts[t] = v
		return v
	}
	d := w.defs[t]
	return d != nil && d.null
}
