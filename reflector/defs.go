package reflector

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/qrotux/wireleaf/apidoc"
)

// definition is a named type's own schema, built once per call without any
// reach's context, so that its placement depends on the type alone.
type definition struct {
	// node is the form every reach that takes t's reference stands for, nil
	// when t has no component because its value reaches disagree.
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

	// defined: own was built from a fresh zero receiver.
	defined bool
	// own is t's form on a fresh zero receiver, or when a method of t fails
	// there (fail), the form without it.
	own  *apidoc.IRNode
	fail *methodFailure
	// decided: node is placed by the census. least is the value-reach form a
	// failing reach takes when node is nil.
	decided bool
	least   *apidoc.IRNode
	// mapNode is t's form as a map value without a usable write method,
	// when it closes a cycle and t has no definition of another form: then it
	// is the component.
	mapNode *apidoc.IRNode
	// mapCut: a map value inside the map-value form being built took t's
	// reference because t has a definition of another form.
	mapCut bool
	// cutBy are the inline types built between a map value of t and a nested
	// one that took t's reference.
	cutBy []inlineReach
	// err is why the definition could not be built, which every reach that
	// takes it reports.
	err error
	// placeErr is why t's placement from its value reaches failed, which every
	// later decide reports.
	placeErr error
	// mapBuilding: mapNode is being built. mapKids are the census keys of the
	// value reaches inside it, kept when it is built inside a census value
	// reach, which every reach of the form hands on alike.
	mapBuilding bool
	mapKids     []string
	// apart is the definition built apart from the one in progress, which a
	// map-value reach inside it compares its form with; placing marks that
	// build.
	apart   *apidoc.IRNode
	placing bool
	// mapForm is t's map-value form met inside the definition being built,
	// at mapFormPath, where it took the definition's reference.
	mapForm     *apidoc.IRNode
	mapFormPath string
	// pre is the Preparer's input at t's definition, which every other reach
	// hands it again with its own reached type and parent.
	pre []byte
}

func (d *definition) emitted() bool {
	switch {
	case !d.live:
		return false
	case d.mapNode != nil:
		return true
	case d.node == nil:
		return false
	}
	return !d.inline || d.root && d.node.Kind != apidoc.KindRef
}

// referable reports a definition a $ref to its name stands for: one being
// built, or one emitted once live, which is known only when the walk ends. An
// inlined definition has no component, and checkNames does not count its name,
// which another package's type may share.
func (d *definition) referable() bool {
	switch {
	case d.building || d.mapNode != nil:
		return true
	case d.node == nil:
		return false
	}
	return !d.inline || d.root && d.node.Kind != apidoc.KindRef
}

// form is the definition's emitted schema.
func (d *definition) form() *apidoc.IRNode {
	if d.mapNode != nil {
		return d.mapNode
	}
	return d.node
}

var (
	numberType    = reflect.TypeFor[json.Number]()
	byteSliceType = reflect.TypeFor[[]byte]()
)

// swaggestPkg is swaggest's package path: its types are matched by path and
// name so that the walk does not import it.
const swaggestPkg = "github.com/swaggest/jsonschema-go"

func isDate(t reflect.Type) bool { return t.PkgPath() == swaggestPkg && t.Name() == "Date" }

// definable reports whether t, a non-pointer type, is a definition candidate
// by its declaration alone; the walk widens it with walker.definable.
func definable(t reflect.Type) bool {
	return candidate(t) && !schemaInliner(t)
}

// candidate reports a type that is a definition candidate unless it declares
// InlineJSONSchema(). A kind encoding/json cannot write is never one, so its
// error names the reach.
func candidate(t reflect.Type) bool {
	if t.Name() == "" || t.PkgPath() == "" || t == timeType || t == rawMessageType || isDate(t) ||
		t == uuidStringType || t == dateStringType {
		return false
	}
	switch t.Kind() {
	case reflect.Func, reflect.Chan, reflect.Complex64, reflect.Complex128, reflect.UnsafePointer, reflect.Uintptr:
		return false
	}
	return true
}

// definable is definable(t) widened to the inline types the census found on
// a cycle of inline types, which have no other way to end their recursion.
func (w *walker) definable(t reflect.Type) bool {
	return definable(t) || w.promoted[t]
}

// inline marks t as built inline until leave runs: t met again while it is
// built, at the same inlineKey, closes a cycle of inline types, while its other
// form, a substituted key's walk or an interface's value ends the cycle there
// and t is walked on. The census cuts, with a nil leave, a reach that closes a
// cycle and one of t met again in its layer while its strongly connected group
// is open or once it closed on a cycle, except a reach with a live value or one
// met while a retry skips t's methods, whose children depend on more than the
// key.
func (w *walker) inline(t reflect.Type, at reach) (leave func(), err error) {
	key := inlineKey{t: t, addressable: at.addressable}
	for i, r := range w.inlined {
		if r.inlineKey != key || len(w.inlining) > r.keys || w.held > r.held {
			continue
		}
		if !w.census() {
			return nil, fmt.Errorf("reflector: internal error: %v reaches itself inline after the census", t)
		}
		for _, on := range w.inlined[i:] {
			w.cycles[on.t] = true
		}
		// A match lies in the current layer, so the top is in it too.
		top := w.inlined[len(w.inlined)-1].v
		if i == len(w.inlined)-1 {
			top.self = true
		}
		top.low = min(top.low, w.inlined[i].v.index)
		return nil, nil
	}
	if !w.census() {
		w.inlined = append(w.inlined, inlineReach{inlineKey: key, keys: len(w.inlining), held: w.held})
		n := len(w.inlined)
		return func() { w.inlined = w.inlined[:n-1] }, nil
	}
	var layer *inlineLayer
	if n := len(w.inlined); n > 0 && w.inlined[n-1].keys == len(w.inlining) && w.inlined[n-1].held == w.held {
		layer = w.inlined[n-1].layer
	} else {
		layer = &inlineLayer{seen: map[inlineKey]*inlineVisit{}}
	}
	stored := !at.val.IsValid() && w.skip[t] == nil
	if v := layer.seen[key]; stored && v != nil {
		if v.open {
			// t is recorded when its group closes on a cycle, which every
			// leave reaches before the walk ends, an error's included.
			top := w.inlined[len(w.inlined)-1].v
			top.low = min(top.low, v.index)
			return nil, nil
		}
		if v.cyclic {
			return nil, nil
		}
	}
	v := &inlineVisit{t: t, index: layer.next, low: layer.next, open: true}
	layer.next++
	if stored {
		layer.seen[key] = v
	}
	layer.stack = append(layer.stack, v)
	w.inlined = append(w.inlined, inlineReach{inlineKey: key, keys: len(w.inlining), held: w.held, layer: layer, v: v})
	n := len(w.inlined)
	return func() {
		w.inlined = w.inlined[:n-1]
		if v.low == v.index {
			i := len(layer.stack) - 1
			for layer.stack[i] != v {
				i--
			}
			group := layer.stack[i:]
			layer.stack = layer.stack[:i]
			cyclic := len(group) > 1 || v.self
			for _, on := range group {
				on.open, on.cyclic = false, cyclic
				if cyclic {
					w.cycles[on.t] = true
				}
			}
		}
		if n > 1 && w.inlined[n-2].layer == layer {
			top := w.inlined[n-2].v
			top.low = min(top.low, v.low)
		}
	}, nil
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

// define returns t's definition from a fresh zero receiver, building it at
// the first reach. A user method of t that fails there is recorded and left
// out of the form: a short-circuited one alone, any other with every user
// method of t.
func (w *walker) define(t reflect.Type) (*definition, error) {
	d, ok := w.defs[t]
	if ok && d.defined {
		if d.err != nil {
			return nil, d.err
		}
		return d, nil
	}
	if !ok {
		d = &definition{}
		w.defs[t] = d
	}
	// A definition met while its value form is being built stays in
	// progress until that form is.
	building := d.building
	d.defined, d.building = true, true
	// A definition's own reaches are reported whatever reach builds it first;
	// whether they count is decided by its liveness.
	// The definition is built outside every form the reach that meets it is
	// in, and a value reach of t inside it takes its reference.
	ctx, untracked, bare, hidden, kids := w.ctx, w.untracked, w.bare, w.hidden, w.kids
	forming, mapForming, apart, misCuts := w.forming, w.mapForming, w.apart, w.misCuts[t]
	w.ctx, w.untracked, w.bare, w.hidden, w.kids = t, 0, false, w.hiddenOnly(t), nil
	w.forming, w.mapForming, w.apart = map[reflect.Type]int{t: 1}, map[reflect.Type]int{}, 0
	at := reach{addressable: true, typ: t}
	if w.prev != nil && w.prev.rejects[t] != nil {
		// The census met new reaches whose tags reject a method's result:
		// the method fails as on the zero receiver.
		fail := w.prev.rejects[t]
		d.fail = fail
		w.facts.failed[t] = true
		w.skip[t] = map[string]bool{"*": !shortCircuited(fail.method), fail.method: true}
	}
	d.mapForm = nil
	n, err := w.build(t, w.name(t), nil, at)
	for fail := asFailure(err, t); fail != nil; fail = asFailure(err, t) {
		if d.fail == nil {
			d.fail = fail
			w.facts.failed[t] = true
		}
		if w.skip[t] == nil {
			w.skip[t] = map[string]bool{}
		}
		if shortCircuited(fail.method) {
			w.skip[t][fail.method] = true
		} else {
			w.skip[t]["*"] = true
		}
		d.mapForm = nil
		n, err = w.build(t, w.name(t), nil, at)
	}
	if err == nil && w.misCuts[t] > misCuts {
		// A template value inside holds t again where t's reference stands
		// for another form.
		err = w.heldFormError(t)
	}
	if err == nil {
		// A map value inside took t's reference, which stands for a value
		// reach's form, not this one, when the census places t from one.
		placed := n
		if w.prev != nil && d.mapForm != nil {
			if kind, _, _ := w.prev.placement(t); kind == fromValues {
				placed, err = w.apartForm(t, d)
			}
		}
		if err == nil {
			if err = d.mapFormErr(t, placed); err != nil {
				w.promoteCut(d)
			}
		}
	}
	delete(w.skip, t)
	w.forming, w.mapForming, w.apart = forming, mapForming, apart
	w.ctx, w.untracked, w.bare, w.hidden, w.kids = ctx, untracked, bare, hidden, kids
	d.building = building
	if err != nil {
		d.err = err
		return nil, err
	}
	d.own, d.pre = n, w.pre[t]
	if !d.decided {
		d.node, d.inline = n, trivial(n, t)
	}
	d.null = d.fail == nil && nullWithOtherType(n)
	if w.census() {
		w.facts.zeroFailed[t] = d.fail != nil
	}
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

// census reports the walk that records the facts the placing pass reads.
func (w *walker) census() bool { return w.prev == nil }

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
		if d := w.defs[t]; d != nil && d.mapNode != nil {
			mark(mapFormCtx(t))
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
// annotations only. A contentEncoding counts as a constraint, like a format.
// The format and bounds integerSchema derives from t's kind count as
// annotations, judged on t itself so that a pointer reach decides the same as
// a value one; a declared schema has no Go kind, so any of them counts there.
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
	kind := &apidoc.IRNode{}
	if k := integerSchema(t.Kind()); k != nil && !declares(t) {
		kind = k
	}
	if !derived(n.Minimum, kind.Minimum) || !derived(n.Maximum, kind.Maximum) || n.Format != "" && n.Format != kind.Format {
		return false
	}
	return n.ExclusiveMinimum == nil && n.ExclusiveMaximum == nil && n.MultipleOf == nil &&
		isZero(n.MinLength) && n.MaxLength == nil && n.Pattern == "" && n.ContentEncoding == "" &&
		isZero(n.MinItems) && n.MaxItems == nil && !n.UniqueItems && isZero(n.MinProperties) && n.MaxProperties == nil &&
		n.Const == nil && len(n.Enum) == 0 && n.Not == nil
}

// derived reports an absent bound v, or one equal to the kind-derived bound k.
func derived(v, k *float64) bool { return v == nil || k != nil && *v == *k }

// isZero reports an absent or zero lower bound, which swaggest cannot tell
// apart.
func isZero(v *int) bool { return v == nil || *v == 0 }

func nullWithOtherType(n *apidoc.IRNode) bool {
	return len(n.Types) > 1 && slices.Contains(n.Types, "null")
}

// component is a definition's emitted form. It never carries null in type,
// which its references carry instead, unless null is all it admits.
func component(n *apidoc.IRNode) *apidoc.IRNode {
	return stripNull(n)
}

// admitsNull reports that the form owning t's name, its component, lists null
// next to another type: a form placed from value reaches or a map value, else
// t's own. While t is being built, a Preparer type's fact comes from a walk of
// its own schema, which spares the second run where the zero form owns the
// name; where a value form does, answersHeld sends the answer to that run.
func (w *walker) admitsNull(t reflect.Type) bool {
	if d := w.defs[t]; d != nil && !d.building && d.form() != nil {
		if n := d.form(); n != d.own {
			return nullWithOtherType(n)
		}
		return d.null
	}
	if preparer(t) && !declares(t) {
		if w.isolated {
			return false
		}
		if v, ok := w.nullFacts[t]; ok {
			return v
		}
		x := &walker{
			policy: w.policy, overrides: w.overrides, root: w.root, roots: w.roots, isolated: true,
			calls: w.calls, prev: w.prev, subs: w.subs, promoted: w.promoted,
		}
		x.reset()
		x.cycles = w.cycles
		d, err := x.define(t)
		if w.refused == nil {
			w.refused = x.refused
		}
		v := err == nil && d.fail == nil && nullWithOtherType(d.own)
		w.nullFacts[t] = v
		return v
	}
	d := w.defs[t]
	return d != nil && d.null
}
