package reflector

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/internal/schemaref"
	"github.com/qrotux/wireleaf/jsonshape"
)

// walker is one pass of a walkComponents call: the definitions it builds
// and the types it reaches.
type walker struct {
	policy    apidoc.NullabilityPolicy
	overrides map[reflect.Type]string
	defs      map[reflect.Type]*definition
	// reached holds every definition candidate met, for the override claims.
	reached map[reflect.Type]bool
	// root is the requested type being walked, and trail the path from it;
	// both name the errors raised while tags are read.
	root  reflect.Type
	trail []string
	// roots holds every requested type, known before any is walked, since a
	// definition's form depends on whether its type is one.
	roots map[reflect.Type]bool
	// ctx is the type whose definition is being built, nil outside any.
	// uses and reports are kept per ctx, so that a definition built only to
	// be compared with a reach's own form adds no component and no report
	// unless something references it.
	ctx  reflect.Type
	uses map[reflect.Type]map[reflect.Type]bool
	// reports is nil in a walk that only reads a Preparer type's own schema.
	reports map[reflect.Type]map[reflect.Type]strictLabel
	// untracked counts the `component`-tagged fields being walked.
	untracked int
	// bare: the schema being built is a Preparer's input, which carries no
	// null a reach adds, neither the policy's nor an element's.
	bare bool
	// nullFacts caches whether a Preparer type's own schema admits null.
	nullFacts map[reflect.Type]bool
	// isolated: this walk only reads a Preparer type's own schema, where no
	// reference is widened, so it needs no such fact itself.
	isolated bool

	// calls caches user-method results on zero receivers for the whole call.
	calls map[callKey]callResult
	// prev holds the census's facts, nil in the census itself, and facts
	// those this walk records.
	prev, facts *facts
	// misCuts counts, per type, the references of the type taken inside its
	// own form in progress that stand for a definition of another form than
	// the reach writes: a form holding one is not written inline. cutPath is
	// where the last one was taken.
	misCuts map[reflect.Type]int
	cutPath map[reflect.Type]string
	// forming and mapForming count, per type, its own reach form and its form
	// as a map value without a usable write method being built: a reach of
	// the type met inside one takes its reference instead of building the
	// form again.
	forming, mapForming map[reflect.Type]int
	// apart counts the definitions being built apart, whose map-value reaches
	// take a reference in place of a form and so hold no form to judge by.
	apart int
	// skip holds, per type, the user methods a fallback build leaves out; "*"
	// leaves out all of them.
	skip map[reflect.Type]map[string]bool
	// pre holds a Preparer type's input at its definition's reach.
	pre    map[reflect.Type][]byte
	mapRec map[reflect.Type]bool
	// diffs caches formDiffers at a reach that is not addressable.
	diffs map[reflect.Type]bool
	// failed is the first method failure of the pass that the facts may
	// excuse, reported when the walk ends.
	failed error
	// kids collects the keys of the value reaches the census meets inside the
	// value form it is building.
	kids *[]string
	// hidden counts the tagged unexported embeds being walked, inside which
	// every reach is new.
	hidden int
	// failing is a user method failure the next new reach of its type takes:
	// the field's tags rejected the method's result there.
	failing *methodFailure
	// subs is Reflector.Substitutes, normalized and validated.
	subs map[reflect.Type]Substitute
	// inlining holds the keys whose As is being walked with no definition
	// built since, where a reach of the key again would recurse without end.
	inlining map[reflect.Type]bool
	// inlined holds the InlineJSONSchema types being built inline with no
	// definition built since. held counts the interface values being walked.
	inlined []inlineReach
	held    int
	// promoted holds the InlineJSONSchema types a previous census found on a
	// cycle of inline types, and cycles those this walk finds.
	promoted, cycles map[reflect.Type]bool
	// refused is the first key refusal the census met, raised once no further
	// census promotes a type that cuts it.
	refused error
	// formTypes holds the JSON types of the form each reference the census
	// writes for a value reach stands for, which its field's tags are judged by.
	formTypes map[*apidoc.IRNode][]string
	// finished is an earlier run of this pass, whose definitions every by-name
	// judgement of a $ref reads; without it a null judgement reads the
	// definitions built so far. asked and claimAsked hold each answer given.
	finished   *walker
	asked      map[nullAsk]bool
	claimAsked map[string]bool
}

// inlineReach is an InlineJSONSchema type being built inline, with the size of
// inlining and held when it was met; layer and v are nil outside the census.
type inlineReach struct {
	inlineKey
	keys, held int
	layer      *inlineLayer
	v          *inlineVisit
}

// inlineLayer is the census's Tarjan state for a run of inline reaches with
// one size of inlining and held, the reaches a cycle of inline types can join.
type inlineLayer struct {
	next  int
	seen  map[inlineKey]*inlineVisit
	stack []*inlineVisit
}

// inlineKey is an inline type with the part of its reach that decides what its
// build walks: a write method on its pointer is visible only where it is
// addressable.
type inlineKey struct {
	t           reflect.Type
	addressable bool
}

// inlineVisit is a type's Tarjan visit in a layer, open while on the layer's
// stack, where it stays after its walk until its group closes.
type inlineVisit struct {
	t                  reflect.Type
	index, low         int
	open, self, cyclic bool
}

// newWalker is a pass of a call whose zero-receiver results are calls, whose
// previous pass gathered prev and whose validated substitutes are subs.
func (r *Reflector) newWalker(overrides map[reflect.Type]string, calls map[callKey]callResult, prev *facts, subs map[reflect.Type]Substitute) *walker {
	w := &walker{
		policy:    r.policy(),
		overrides: overrides,
		roots:     map[reflect.Type]bool{},
		nullFacts: map[reflect.Type]bool{},
		calls:     calls,
		prev:      prev,
		subs:      subs,
		reports:   map[reflect.Type]map[reflect.Type]strictLabel{},
	}
	w.reset()
	return w
}

// reset clears what a walk builds.
func (w *walker) reset() {
	w.defs = map[reflect.Type]*definition{}
	w.reached = map[reflect.Type]bool{}
	w.uses = map[reflect.Type]map[reflect.Type]bool{}
	w.facts = newFacts()
	w.forming, w.mapForming = map[reflect.Type]int{}, map[reflect.Type]int{}
	w.misCuts, w.cutPath = map[reflect.Type]int{}, map[reflect.Type]string{}
	w.skip = map[reflect.Type]map[string]bool{}
	w.pre = map[reflect.Type][]byte{}
	w.mapRec = map[reflect.Type]bool{}
	w.diffs = map[reflect.Type]bool{}
	w.cycles = map[reflect.Type]bool{}
	w.formTypes = map[*apidoc.IRNode][]string{}
	w.asked = map[nullAsk]bool{}
	w.claimAsked = map[string]bool{}
}

// sortRoots is turned off only by tests, to see an order dependence the sort
// hides.
var sortRoots = true

// walkComponents is ReflectComponents: a census pass, then a second pass
// when a type's placement depends on what the census met. A census that finds
// InlineJSONSchema types on a cycle of inline types is walked again with them
// as definitions, so that every fact the placing pass reads comes from a walk
// that places them as it does.
func (r *Reflector) walkComponents(types []reflect.Type, overrides map[reflect.Type]string) (map[string]*apidoc.IRNode, error) {
	// The roots are walked in one order whatever the caller's, since which
	// reach builds a form first can decide the result.
	keys := make(map[reflect.Type]string, len(types))
	for _, t := range types {
		keys[t] = rootKey(t)
	}
	types = slices.Clone(types)
	if sortRoots {
		slices.SortStableFunc(types, func(a, b reflect.Type) int { return cmp.Compare(keys[a], keys[b]) })
	}
	subs, err := r.substitutes()
	if err != nil {
		return nil, err
	}
	calls := map[callKey]callResult{}
	promoted := map[reflect.Type]bool{}
	for {
		newCensus := func() *walker {
			census := r.newWalker(overrides, calls, nil, subs)
			census.promoted = promoted
			return census
		}
		census, out, err, final := r.pass(types, newCensus)
		for len(census.cycles) > 0 {
			maps.Copy(promoted, census.cycles)
			census, out, err, final = r.pass(types, newCensus)
		}
		if census.refused != nil {
			return nil, census.refused
		}
		if final {
			return out, err
		}
		for t, d := range census.defs {
			if d.mapNode != nil {
				census.facts.mapNodes[t] = true
			}
		}
		census.facts.settle(census.roots)
		if !census.facts.placed() {
			return out, err
		}
		w, out, err, _ := r.pass(types, func() *walker {
			w := r.newWalker(overrides, calls, census.facts, subs)
			w.promoted = promoted
			return w
		})
		// Inline types that alone close a nested map value's cycle become
		// definitions, as on a cycle of inline types, and the call is walked
		// again.
		grown := false
		for t := range w.cycles {
			if !promoted[t] {
				promoted[t], grown = true, true
			}
		}
		if err == nil || !grown {
			return out, err
		}
	}
}

// pass runs a walk newPass makes and, when a by-name judgement of a $ref
// answered otherwise than the run's definitions do, a second walk that reads
// them. An answer only keeps, wraps or refuses a reference, never a
// definition's own type or name, so the second walk agrees unless a Preparer
// rewrites its type from the arms it is handed.
func (r *Reflector) pass(types []reflect.Type, newPass func() *walker) (w *walker, out map[string]*apidoc.IRNode, err error, final bool) {
	w = newPass()
	out, err, final = w.run(r, types)
	if !w.answersHeld() {
		done := w
		w = newPass()
		w.finished = done
		out, err, final = w.run(r, types)
	}
	return w, out, err, final
}

// rootKey orders the roots: by package path, then by the type's spelling,
// then, for types declared inside different functions, which share both, by
// their fields and method names. Types that share all of these keep the
// caller's order.
func rootKey(t reflect.Type) string {
	if t == nil {
		return ""
	}
	d := apidoc.DerefType(t)
	var b strings.Builder
	b.WriteString(d.PkgPath() + " " + t.String())
	if d.Kind() == reflect.Struct {
		for i := range d.NumField() {
			f := d.Field(i)
			fmt.Fprintf(&b, " %s %s %q %t", f.Name, f.Type, f.Tag, f.Anonymous)
		}
	}
	p := reflect.PointerTo(d)
	for i := range p.NumMethod() {
		b.WriteString(" " + p.Method(i).Name)
	}
	return b.String()
}

// run walks the roots once. final reports an error of the walk itself, which
// the placing pass meets too.
func (w *walker) run(r *Reflector, types []reflect.Type) (_ map[string]*apidoc.IRNode, _ error, final bool) {
	// A placing pass walks on past a failure it records with an empty
	// placeholder, which a later step may fail on; the recorded failure is the
	// cause.
	failed := func(err error) (map[string]*apidoc.IRNode, error, bool) {
		if w.failed != nil && !w.census() {
			return nil, w.failed, true
		}
		return nil, err, true
	}
	for _, t := range types {
		if st := apidoc.DerefType(t); st != nil {
			if _, ok := w.subs[st]; ok {
				return nil, fmt.Errorf("reflector: Substitutes[%s]: a substituted type cannot be a requested root", substituteName(st)), true
			}
			w.roots[st] = true
		}
	}
	for _, t := range types {
		st := apidoc.DerefType(t)
		if st == nil || st.Kind() != reflect.Struct {
			return nil, pathErrorf(fmt.Sprint(t), "only struct types can be reflected into components"), true
		}
		w.root = st
		at := reach{kind: reachRoot, addressable: true, assumed: true, typ: st}
		w.report(st, pointers(t), at)
		if !w.definable(st) {
			// An unnamed root has no component; it is walked for its errors.
			n, err := w.build(st, st.String(), nil, at)
			if _, err := w.settle(st, st.String(), nil, at, n, err); err != nil {
				return failed(err)
			}
			continue
		}
		w.reached[st] = true
		w.facts.edges = append(w.facts.edges, edge{t: st})
		w.notePlain(st)
		d, err := w.define(st)
		if err != nil {
			return failed(err)
		}
		if d.fail != nil {
			if _, err := w.failedReach(st, w.name(st), nil, at, d, d.fail); err != nil {
				return failed(err)
			}
		}
		d.root = true
	}
	if w.failed != nil {
		return nil, w.failed, false
	}
	w.formUses()
	live := w.live()
	for t, d := range w.defs {
		d.live = live[t]
	}
	if err := w.checkNames(); err != nil {
		return nil, err, false
	}
	acked := map[reflect.Type]bool{}
	if r != nil {
		for t, ok := range r.Marshalers {
			// A cycle key names no type the walk can reach.
			if _, loops := derefLoops(t); ok && !loops {
				acked[apidoc.DerefType(t)] = true
			}
		}
	}
	if err := w.strictErr(acked, live); err != nil {
		return nil, err, false
	}
	// checkNames leaves one emitted type per name, so the names order them and
	// the first validation error is the same in every run.
	emitted := map[string]*definition{}
	for t, d := range w.defs {
		if d.emitted() {
			emitted[w.name(t)] = d
		}
	}
	out := make(map[string]*apidoc.IRNode, len(emitted))
	for _, name := range slices.Sorted(maps.Keys(emitted)) {
		n := component(emitted[name].form())
		if r != nil && r.CloseObjects {
			n = closeObjects(n)
		}
		if err := apidoc.ValidateComponent(name, n); err != nil {
			return nil, fmt.Errorf("reflector: %w", err), false
		}
		out[name] = n
	}
	return out, nil, false
}

// node is the schema of t at a reach: a $ref to t's definition, or an inline
// schema. Pointers are transparent for the shape; the reach adds their null,
// and they make pointer methods visible. site carries the tags of the field
// being walked, which never reach a definition.
func (w *walker) node(t reflect.Type, path string, site *tagSite, at reach) (*apidoc.IRNode, error) {
	k := pointers(t)
	at.typ = t
	at.val = liveElem(at.val, k)
	t = apidoc.DerefType(t)
	// A pointer makes every method callable and leaves nothing assumed.
	if k > 0 {
		at.addressable, at.assumed = true, false
	}
	if k > 1 || w.hidden > 0 {
		at.fresh = true
	}
	if at.fresh {
		at.val = reflect.Value{}
	}
	// At a value reach an interface holding a value is described by the
	// value's own type, which the value is not addressable as.
	if t.Kind() == reflect.Interface && at.val.IsValid() && !at.val.IsNil() {
		leave, err := w.enter(at.val.Elem().Type(), path)
		if err != nil {
			return nil, err
		}
		if leave == nil {
			return emptyOpaque(), nil
		}
		defer leave()
		held, val, _, _ := w.substituted(at.val.Elem().Type(), at.val.Elem())
		w.held++
		defer func() { w.held-- }()
		return w.node(held, path, site, reach{kind: at.kind, held: true, val: val, parent: at.parent})
	}
	visible := at.addressable
	if swaggestStruct(t) {
		return nil, pathErrorf(path, "jsonschema.Struct is not supported; declare a named Go type")
	}
	w.report(t, k, at)
	def := w.definable(t)
	met := w.inlined
	if def && (len(w.inlining) > 0 || len(w.inlined) > 0) {
		// Every way through a definable type cuts its recursion with a $ref.
		inlining, inlined := w.inlining, w.inlined
		w.inlining, w.inlined = nil, nil
		defer func() { w.inlining, w.inlined = inlining, inlined }()
	}
	if !def && candidate(t) {
		leave, err := w.inline(t, at)
		if err != nil {
			return nil, err
		}
		if leave == nil {
			// The census is walked again with t as a definition.
			return &apidoc.IRNode{Kind: apidoc.KindRef, Ref: w.name(t)}, nil
		}
		defer leave()
	}
	if f := w.failing; f != nil && f.t == t && at.fresh {
		// A user method of t whose result the field's tags reject here.
		w.failing = nil
		if !def {
			return w.settle(t, path, site, at, nil, f)
		}
		d, err := w.define(t)
		if err != nil {
			return nil, err
		}
		return w.failedReach(t, path, site, at, d, f)
	}
	if !def {
		n, err := w.build(t, path, site, at)
		return w.settle(t, path, site, at, n, err)
	}
	w.reached[t] = true
	if at.val.IsValid() {
		w.facts.edges = append(w.facts.edges, edge{ctx: w.ctx, t: t, class: classValue})
		return w.valueReach(t, path, site, at)
	}
	w.note(t, at)
	d, err := w.define(t)
	if err != nil {
		// A map value whose form holds t again takes that form when no reach
		// takes the zero receiver's definition, whose failure then fails none.
		if !at.addressable && k == 0 && jsonshape.CodecOf(t).Writer(false) == jsonshape.NoWriter &&
			w.formDiffers(t, false) && w.mapRecursive(t) && w.zeroUnused(t, w.defs[t]) {
			return w.mapFormReach(t, path, site, at, w.defs[t], met)
		}
		// A reach whose own form may differ is built on its own, so that the
		// definition, which nothing takes there, does not fail it; t met
		// again inside has no definition to cut it with.
		if visible || w.forming[t] > 0 || !w.formDiffers(t, false) {
			return nil, err
		}
		w.forming[t]++
		defer func() { w.forming[t]-- }()
		return w.build(t, path, site, at)
	}
	// A reach inside t's own value form takes t's reference, whatever fails
	// on its receiver; the census records it as a cut. One met while t's
	// definition is being built goes on to the reference below.
	if w.forming[t] > 0 && !d.building {
		w.noteRef(t)
		w.facts.cut[t] = true
		w.noteCut(t, path, at)
		return w.usualRef(t, d, at, site)
	}
	if d.fail != nil && !d.building {
		return w.failedReach(t, path, site, at, d, d.fail)
	}
	// A value that is not addressable, with no write method left, is written
	// as its kind or fields in a form of its own, which may hold the same
	// value again.
	if !at.addressable && k == 0 && jsonshape.CodecOf(t).Writer(false) == jsonshape.NoWriter &&
		w.formDiffers(t, false) && w.mapRecursive(t) {
		return w.mapFormReach(t, path, site, at, d, met)
	}
	if !d.building && w.formDiffers(t, visible) {
		// The comparison is with the definition, which has its nulls.
		bare := w.bare
		w.bare = false
		own, err := w.ownForm(t, path, nil, at)
		w.bare = bare
		if err != nil {
			return nil, err
		}
		if !sameSchema(own, d.node) {
			if site == nil {
				return own, nil
			}
			return w.ownForm(t, path, site, at)
		}
	}
	w.notePlain(t)
	if !d.building && d.pre != nil && !w.canonical(t, at) {
		// Each reach hands the Preparer its own reached type and parent; a
		// result other than the definition's stays at its reach. A failure
		// here leaves the definition, which the Preparer built.
		own, err := w.prepareAt(t, d, path, at)
		if err == nil && !sameSchema(own, d.node) {
			if site == nil {
				return own, nil
			}
			return w.ownForm(t, path, site, at)
		}
		if err != nil && asFailure(err, t) == nil {
			return nil, err
		}
	}
	return w.usualRef(t, d, at, site)
}

// note records a zero or new reach of t.
func (w *walker) note(t reflect.Type, at reach) {
	class := classZero
	switch {
	case w.hidden > 0:
		class = classHidden
	case at.fresh:
		class = classFresh
	}
	w.facts.edges = append(w.facts.edges, edge{ctx: w.ctx, t: t, class: class})
}

// fixedSchema is the schema of a well-known type, the same at every reach,
// or nil. An interface type is never asked for methods: its zero value is
// nil.
func fixedSchema(t reflect.Type) *apidoc.IRNode {
	switch {
	case t.Kind() == reflect.Interface || t == rawMessageType:
		return emptyOpaque()
	case t == timeType:
		return &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"string"}, Format: "date-time"}
	case isDate(t) || t == dateStringType:
		return &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"string"}, Format: "date"}
	case t == byteSliceType:
		return &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"string"}, ContentEncoding: "base64"}
	case t == numberType:
		// encoding/json writes a json.Number as a bare number literal.
		return &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"number"}}
	case wellKnownUUID(t) || t == uuidStringType:
		return &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"string"}, Format: "uuid",
			Examples: []any{"248df4b7-aa70-47b8-a036-33ac447e668d"}}
	}
	return nil
}

// build is the schema of the non-pointer type t: the schema it declares, a
// well-known type's fixed schema, else what its codec methods write or its
// kind, with its one-level schema methods applied. at is the position after
// its pointers.
func (w *walker) build(t reflect.Type, path string, site *tagSite, at reach) (*apidoc.IRNode, error) {
	none := w.skipped(t, "*")
	switch {
	case t.Kind() == reflect.Interface:
	case declares(t) && !none:
		return w.declared(t, path, at.val)
	case swaggestStruct(t):
		return nil, pathErrorf(path, "jsonschema.Struct is not supported; declare a named Go type")
	}
	if n := fixedSchema(t); n != nil {
		return n, nil
	}
	if opaqueCodecStruct(t) {
		return emptyOpaque(), nil
	}
	bare := w.bare
	// A skipped Preparer leaves the walked shape final, not its input.
	w.bare = bare || preparer(t) && !w.skipped(t, "PrepareJSONSchema")
	defer func() { w.bare = bare }()
	n, err := w.shape(t, path, site, at)
	if err != nil || none {
		return n, err
	}
	return w.hooks(n, t, path, at)
}

// skipped reports a user method of t that a fallback build leaves out.
func (w *walker) skipped(t reflect.Type, method string) bool {
	return w.skip[t]["*"] || w.skip[t][method]
}

// shape is what t's codec methods write, else its kind.
func (w *walker) shape(t reflect.Type, path string, site *tagSite, at reach) (*apidoc.IRNode, error) {
	if textString(t, at.addressable) {
		return &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"string"}}, nil
	}
	if bigInteger(t, at.addressable) {
		return &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"integer"}}, nil
	}
	if typ := w.enumType(t, at.addressable); typ != "" {
		return &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{typ}}, nil
	}
	switch t.Kind() {
	case reflect.Struct:
		return w.object(t, path, at)
	case reflect.Slice:
		if base64Slice(t) {
			return &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"string"}, ContentEncoding: "base64"}, nil
		}
		return w.array(t, path, site, reach{kind: reachElem, addressable: true, held: at.held, val: liveItem(at.val)})
	case reflect.Array:
		return w.array(t, path, site, reach{kind: reachElem, addressable: at.addressable, assumed: at.assumed, held: at.held, val: liveItem(at.val)})
	case reflect.Map:
		if !encodableKey(t.Key()) {
			return nil, pathErrorf(path, "map key type %v is not encodable by encoding/json", t.Key())
		}
		n := &apidoc.IRNode{Kind: apidoc.KindObject, Types: []string{"object"}, Props: []apidoc.Prop{}}
		ap, err := w.element(t.Elem(), path+".additionalProperties", site.elem("additionalProperties."), "{}",
			reach{kind: reachMapValue, held: at.held, val: liveMapValue(at.val), parent: n})
		if err != nil {
			return nil, err
		}
		n.AdditionalProperties = ap
		return n, nil
	case reflect.Bool:
		return &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"boolean"}}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return integerSchema(t.Kind()), nil
	case reflect.Float32, reflect.Float64:
		return &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"number"}}, nil
	case reflect.String:
		return &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"string"}}, nil
	}
	// uintptr is refused although encoding/json writes it as a number, as
	// swaggest refuses it.
	return nil, pathErrorf(path, "type %v is not supported by encoding/json", t)
}

// integerSchema is an integer kind's schema, its OpenAPI Format Registry
// format and the range encoding/json decodes into it, or nil for another kind.
// A 64-bit kind gets no bound but an unsigned 0: its maximum is not exact as a
// float64.
func integerSchema(k reflect.Kind) *apidoc.IRNode {
	size, signed := kindSize(k)
	if size == 0 {
		return nil
	}
	n := &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"integer"}, Format: "int" + strconv.Itoa(size)}
	var lo, hi float64
	switch {
	case !signed:
		n.Format = "u" + n.Format
		lo, hi = 0, float64(uint64(1)<<size-1)
		n.Minimum = &lo
	case size < 64:
		lo, hi = -float64(int64(1)<<(size-1)), float64(int64(1)<<(size-1)-1)
		n.Minimum = &lo
	}
	if size < 64 {
		n.Maximum = &hi
	}
	return n
}

// pointers is the number of pointers t is reached through.
func pointers(t reflect.Type) int {
	k := 0
	for t.Kind() == reflect.Pointer {
		t, k = t.Elem(), k+1
	}
	return k
}

// pointerCycle returns the first named type of a cycle t's element chain
// enters when every named type on it is a pointer (type P *P, type Q *[]Q). A
// named slice, array or map on a cycle is a definition whose $ref cuts it; a
// named pointer is dereferenced and has nothing to define. Go has no cycle of
// unnamed types, so the cycle holds a named one.
func pointerCycle(t reflect.Type) (reflect.Type, bool) {
	var chain []reflect.Type
	for {
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		default:
			return nil, false
		}
		if i := slices.Index(chain, t); i >= 0 {
			var named reflect.Type
			for _, c := range chain[i:] {
				switch {
				case c.Name() == "":
				case c.Kind() != reflect.Pointer:
					return nil, false
				case named == nil:
					named = c
				}
			}
			return named, true
		}
		chain = append(chain, t)
		t = t.Elem()
	}
}

// pointerCycleErr refuses a reach of the type pointerCycle returns.
func pointerCycleErr(path string, t reflect.Type) error {
	return pathErrorf(path, "%v reaches itself through pointers and unnamed slices, arrays or maps only, so no component cuts its recursion; hold the recursive part in a named struct type, such as type T struct{ Items []T }, or make a named slice or map the recursive element", t)
}

// derefLoops reports whether dereferencing the pointer t never ends (type P *P),
// with the first named type on its cycle.
func derefLoops(t reflect.Type) (reflect.Type, bool) {
	if t == nil || t.Kind() != reflect.Pointer {
		return nil, false
	}
	return pointerCycle(t)
}

// rootCycle refuses a requested root derefLoops reports, with its cycle's
// type.
func rootCycle(t reflect.Type) (reflect.Type, error) {
	c, ok := derefLoops(t)
	if !ok {
		return nil, nil
	}
	return c, pointerCycleErr(fmt.Sprint(t), c)
}

func emptyOpaque() *apidoc.IRNode {
	return &apidoc.IRNode{Kind: apidoc.KindOpaque, Opaque: json.RawMessage("{}")}
}

func wellKnownUUID(t reflect.Type) bool {
	switch t.PkgPath() + "." + t.Name() {
	case "github.com/google/uuid.UUID", "github.com/gofrs/uuid.UUID", "github.com/gofrs/uuid/v5.UUID":
		return true
	}
	return false
}

// base64Slice reports a byte slice kind whose Go shape is the base64 string:
// a uint8 element with no write method encoding/json calls on it or its
// pointer. The slice's own write methods are settled before its Go shape is
// asked for: a text writer is a string, a JSON writer has this shape.
func base64Slice(t reflect.Type) bool {
	return t.Elem().Kind() == reflect.Uint8 && jsonshape.CodecOf(t.Elem()).Writer(true) == jsonshape.NoWriter
}

// encodableKey is legacy encoding/json's key set, plus AppendText where the
// linked implementation calls it. A key is never addressable, so a pointer
// method does not count.
func encodableKey(k reflect.Type) bool {
	switch k.Kind() {
	case reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return true
	}
	c := jsonshape.CodecOf(k)
	return c.MarshalText == jsonshape.ValueMethod || c.AppendText == jsonshape.ValueMethod && jsonshape.V2()
}

// object is a struct's object node at the reach at, its properties the
// fields encoding/json writes, in its order, each with its field's tags
// applied.
func (w *walker) object(t reflect.Type, path string, at reach) (*apidoc.IRNode, error) {
	val := at.val
	// Before any check that dereferences a field's type, which never ends on
	// type P *P.
	for _, f := range jsonshape.Fields(t) {
		if c, ok := pointerCycle(f.Type); ok {
			return nil, pointerCycleErr(path+"."+f.Name, c)
		}
	}
	if err := portableNames(t, path); err != nil {
		return nil, err
	}
	if err := embedReferences(t, path); err != nil {
		return nil, err
	}
	if !jsonshape.V2() {
		if err := legacyEmbed(t, path); err != nil {
			return nil, err
		}
	}
	if err := checkFlattenedComponentTags(t, path); err != nil {
		return nil, err
	}
	n := &apidoc.IRNode{Kind: apidoc.KindObject, Types: []string{"object"}, Props: []apidoc.Prop{}}
	// Blank fields go first, so an embed field's additionalProperties wins.
	n, conv, err := w.blankTags(n, t, path)
	if err != nil {
		return nil, err
	}
	for _, f := range jsonshape.Fields(t) {
		sf := t.FieldByIndex(f.Index)
		// A field is as addressable as its struct, unless an embedded pointer
		// leads to it.
		fat := reach{kind: reachField, addressable: at.addressable, assumed: at.addressable, held: at.held, val: liveField(val, f.Index), parent: n}
		if throughEmbeddedPointer(t, f.Index) {
			fat.addressable, fat.assumed = true, false
		}
		if f.Embed {
			ap, err := w.embeddedField(f, sf, path, fat)
			if err != nil {
				return nil, err
			}
			n.AdditionalProperties = ap
			continue
		}
		// The policy sees the key; a Null entry lifts its verdict.
		verdict := w.policy(sf)
		if s, _ := w.substituteOf(sf.Type); s.Null {
			verdict = liftNull(verdict)
		}
		if throughEmbeddedPointer(t, f.Index) {
			verdict = liftOptional(verdict)
		}
		if verdict == apidoc.VerdictPlain && hiddenNil(sf.Type, fat.addressable) {
			verdict = apidoc.VerdictNull
		}
		nullable := verdict == apidoc.VerdictNull || verdict == apidoc.VerdictOptionalNull
		child, err := w.property(f, sf, path+"."+f.Name, fat, nullable)
		if err != nil {
			return nil, err
		}
		child = stripNull(child)
		// A Preparer's input carries no required list, since a required tag is
		// refused; the policy's comes after it.
		required := !w.bare && verdict != apidoc.VerdictOptional && verdict != apidoc.VerdictOptionalNull
		if !w.bare && nullable {
			child = apidoc.Nullable(child)
		}
		n.Props = append(n.Props, apidoc.Prop{Name: f.Name, Schema: child, Required: required})
	}
	return finish(n, conv, path)
}

// throughEmbeddedPointer reports whether the field at index in struct t is
// promoted through an embedded pointer, whose nil value makes encoding/json
// omit every field promoted through it.
func throughEmbeddedPointer(t reflect.Type, index []int) bool {
	for _, i := range index[:len(index)-1] {
		f := t.Field(i)
		if f.Type.Kind() == reflect.Pointer {
			return true
		}
		t = f.Type
	}
	return false
}

// liftOptional is v for a field that may also be absent.
func liftOptional(v apidoc.Verdict) apidoc.Verdict {
	switch v {
	case apidoc.VerdictPlain:
		return apidoc.VerdictOptional
	case apidoc.VerdictNull:
		return apidoc.VerdictOptionalNull
	}
	return v
}

// property is the node of the field f, whose declaration is sf, at the reach
// at, with its tags applied in the dialect's order; nullable is whether the
// field's verdict admits null.
func (w *walker) property(f jsonshape.Field, sf reflect.StructField, path string, at reach, nullable bool) (*apidoc.IRNode, error) {
	if err := unreadKey(f.Tag, path); err != nil {
		return nil, err
	}
	var (
		n   *apidoc.IRNode
		c   conversion
		err error
	)
	if f.AsString {
		// jsonshape decides the option by the key's own type, which As may
		// not share.
		if k := apidoc.DerefType(f.Type); w.subs[k].As != nil {
			return nil, pathErrorf(path, "Substitutes[%s]: the ,string option is decided by the key's own type; drop the option", substituteName(k))
		}
		if n, c, err = w.stringOption(sf, path, nullable); err == nil {
			n, err = w.docTag(n, f.Tag, "", w.trailPath(f.Name))
		}
	} else {
		var leave func()
		if leave, err = w.enter(f.Type, path); err != nil {
			return nil, err
		}
		if leave == nil {
			return emptyOpaque(), nil
		}
		defer leave()
		// Every later reading of the field's type, the component tag's
		// included, reads As.
		f.Type, at.val, _, _ = w.substituted(f.Type, at.val)
		sf.Type = f.Type
		_, tagged := f.Tag.Lookup("component")
		if tagged {
			w.untracked++
		}
		n, c, err = w.fieldNode(f, sf, path, at, nullable)
		if tagged {
			w.untracked--
		}
	}
	if err != nil {
		return nil, err
	}
	propPath := w.trailPath(f.Name)
	if _, ok := f.Tag.Lookup("component"); ok {
		if n, err = w.applyComponentTag(n, sf, propPath); err != nil {
			return nil, err
		}
	}
	return finish(n, c, path)
}

// fieldNode is the node of the field f, whose declaration is sf, with its
// own tags and its doc applied: its type's node at the field's reach at, then
// the tags in the dialect's order. A hook result the tags reject at a new
// reach is left out there.
func (w *walker) fieldNode(f jsonshape.Field, sf reflect.StructField, path string, at reach, nullable bool) (*apidoc.IRNode, conversion, error) {
	hidden := sf.Anonymous && !sf.IsExported()
	attempt := func() (*apidoc.IRNode, conversion, bool, error) {
		var none conversion
		w.trail = append(w.trail, f.Name)
		if hidden {
			w.hidden++
		}
		n, err := w.node(f.Type, path, &tagSite{tag: f.Tag, path: path}, at)
		if hidden {
			w.hidden--
		}
		w.trail = w.trail[:len(w.trail)-1]
		if err != nil {
			return nil, none, true, err
		}
		n, c, err := w.fieldTags(n, sf, path, at.val, nullable)
		if err == nil {
			n, err = w.docTag(n, f.Tag, "", w.trailPath(f.Name))
		}
		if _, tagged := f.Tag.Lookup("component"); err == nil && !tagged {
			// The conversion's refusal is the tags' too. A `component`-tagged
			// field converts once the tag has replaced its value, so a tag
			// conflict is reported before a keyword the $ref drops.
			_, err = finish(n, c, path)
		}
		return n, c, false, err
	}
	n, c, inNode, err := attempt()
	if inNode {
		return nil, c, err
	}
	t := apidoc.DerefType(f.Type)
	if w.rejectsHook(t, pointers(f.Type) > 1 || hidden || w.hidden > 0, n, err, f.Tag.Get("enum") != "") {
		m, mc, ok, rerr := w.retryRejected(t, rejectedHook(t, err), err, func() (*apidoc.IRNode, conversion, error) {
			m, c, _, err := attempt()
			return m, c, err
		})
		if ok {
			return m, mc, nil
		}
		err = rerr
	}
	return n, c, err
}

// docTag sets the doc tag under prefix as n's description, which must not
// contradict one n already has; path names the disagreement.
func (w *walker) docTag(n *apidoc.IRNode, tag reflect.StructTag, prefix, path string) (*apidoc.IRNode, error) {
	doc, ok := tag.Lookup(prefix + "doc")
	if !ok {
		return n, nil
	}
	if d := description(n); d != "" && d != doc {
		return nil, w.dialectErr(pathErrorf(path, "%sdoc and %sdescription tags disagree (%q vs %q)", prefix, prefix, doc, d))
	}
	return setKeywords(n, map[string]any{"description": doc})
}

// embeddedField is the additionalProperties the embed-option field f, whose
// declaration is sf, gives the object parent. A `component` tag on a map
// replaces its values, as on a map property; the embed has no property
// name, so its Go name stands in on the error path. at is the field's reach.
func (w *walker) embeddedField(f jsonshape.Field, sf reflect.StructField, path string, at reach) (*apidoc.IRNode, error) {
	if err := unreadKey(f.Tag, path+"."+sf.Name); err != nil {
		return nil, err
	}
	if err := embedKey(f.Tag, apidoc.DerefType(f.Type) == rawMessageType, path+"."+sf.Name); err != nil {
		return nil, err
	}
	_, tagged := f.Tag.Lookup("component")
	if tagged {
		w.untracked++
	}
	ap, err := w.embedded(f.Type, path, &tagSite{tag: f.Tag, path: path + "." + sf.Name}, at)
	if tagged {
		w.untracked--
	}
	if err != nil || !tagged || apidoc.DerefType(f.Type).Kind() != reflect.Map {
		return ap, err
	}
	holder := &apidoc.IRNode{Kind: apidoc.KindObject, Types: []string{"object"}, AdditionalProperties: ap}
	n, err := w.applyComponentTag(holder, sf, w.trailPath(sf.Name))
	if err != nil {
		return nil, err
	}
	return n.AdditionalProperties.(*apidoc.IRNode), nil
}

// embedded is the additionalProperties of an object whose field of type ft
// encoding/json writes in place under the embed option: a map's value at a
// map-value reach, or anything for a json.RawMessage. at is the field's
// reach.
func (w *walker) embedded(ft reflect.Type, path string, site *tagSite, at reach) (*apidoc.IRNode, error) {
	val := at.val
	if ft.Name() == "" && ft.Kind() == reflect.Pointer {
		ft, val = ft.Elem(), liveElem(val, 1)
	}
	if ft == rawMessageType {
		return emptyOpaque(), nil
	}
	return w.element(ft.Elem(), path+".additionalProperties", site.elem("additionalProperties."), "{}",
		reach{kind: reachMapValue, held: at.held, val: liveMapValue(val), parent: at.parent})
}

// array is a slice or array node whose elements are at elem. An array's node
// has the exact length encoding/json writes.
func (w *walker) array(t reflect.Type, path string, site *tagSite, elem reach) (*apidoc.IRNode, error) {
	n := &apidoc.IRNode{Kind: apidoc.KindArray, Types: []string{"array"}}
	if t.Kind() == reflect.Array {
		n.MinItems, n.MaxItems = countPtr(t.Len(), true), countPtr(t.Len(), false)
	}
	elem.parent = n
	items, err := w.element(t.Elem(), path+".items", site.elem("items."), "[]", elem)
	if err != nil {
		return nil, err
	}
	n.Items = items
	return n, nil
}

// element is a slice, array or map element, with the field's tags under
// site's prefix. No option omits an element, so it admits null wherever
// encoding/json may write one: see nilElement, and a Null entry's key. step is
// the element's segment of the error path.
func (w *walker) element(et reflect.Type, path string, site *tagSite, step string, at reach) (*apidoc.IRNode, error) {
	leave, err := w.enter(et, path)
	if err != nil {
		return nil, err
	}
	if leave == nil {
		return emptyOpaque(), nil
	}
	defer leave()
	null := nilElement(et, at.addressable)
	var sub Substitute
	et, at.val, sub, _ = w.substituted(et, at.val)
	attempt := func(retried bool) (*apidoc.IRNode, conversion, error) {
		var none conversion
		w.trail = append(w.trail, step)
		n, err := w.node(et, path, site, at)
		w.trail = w.trail[:len(w.trail)-1]
		if err != nil {
			return nil, none, err
		}
		n, err = w.elementTags(n, et, site, path, at.val, null || sub.Null, retried)
		return n, none, err
	}
	n, _, err := attempt(false)
	t := apidoc.DerefType(et)
	if site != nil && w.rejectsHook(t, pointers(et) > 1 || w.hidden > 0, n, err, prefixedKeys(site)) {
		retry := func() (*apidoc.IRNode, conversion, error) { return attempt(true) }
		if m, _, ok, rerr := w.retryRejected(t, rejectedHook(t, err), err, retry); ok {
			n, err = m, nil
		} else {
			err = rerr
		}
	}
	if err != nil {
		return nil, err
	}
	if w.bare {
		return n, nil
	}
	n = w.refNullByName(n)
	if null || sub.Null {
		n = apidoc.Nullable(n)
	}
	return n, nil
}

// nilElement reports an element type encoding/json may write as null: an
// interface, or what the default policy calls VerdictNull on a field, read on
// the type as declared since a substitute's As does not change what its key
// writes. A non-addressable element, such as a map value, is written by its
// value methods only, so a slice or map with pointer methods alone is null.
func nilElement(t reflect.Type, addressable bool) bool {
	if t.Kind() == reflect.Interface || apidoc.DefaultNullability(reflect.StructField{Type: t}) == apidoc.VerdictNull {
		return true
	}
	if addressable || t.Kind() != reflect.Slice && t.Kind() != reflect.Map {
		return false
	}
	return jsonshape.CodecOf(t).Writer(false) == jsonshape.NoWriter
}

// hiddenNil reports a slice or map type that encoding/json writes as null
// when nil where it is not addressable, though not where it is: its write
// methods all need a pointer. Only a plain field admits that null; an omit
// option leaves the nil value out.
func hiddenNil(t reflect.Type, addressable bool) bool {
	return !addressable && nilElement(t, false) && !nilElement(t, true)
}

// legacyEmbed refuses a field that the v2-backed encoding/json writes in
// place under the embed option while legacy writes it nested under its Go
// name. It mirrors jsonshape's test statically: an exported field, an empty
// tag name, the embed option spelled exactly, and a type the option applies
// to. It follows the embeds legacy walks in place.
func legacyEmbed(st reflect.Type, path string) error {
	inProgress := map[reflect.Type]bool{}
	var walk func(st reflect.Type, path string) error
	walk = func(st reflect.Type, path string) error {
		if inProgress[st] {
			return nil
		}
		inProgress[st] = true
		defer delete(inProgress, st)

		for i := range st.NumField() {
			f := st.Field(i)
			tag := f.Tag.Get("json")
			if tag == "-" {
				continue
			}
			name, opts, _ := strings.Cut(tag, ",")
			if name == "" && f.IsExported() && slices.Contains(strings.Split(opts, ","), "embed") &&
				embedTakes(f.Type) && (!f.Anonymous || !embeddedAlike(f.Type)) {
				return pathErrorf(path+"."+f.Name, "option ,embed is not supported by this encoding/json; build with Go 1.27 or drop the option")
			}
			ft := f.Type
			if ft.Name() == "" && ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if f.Anonymous && ft.Kind() == reflect.Struct && !legacyValidTag(name) {
				if err := walk(ft, path+"."+f.Name); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(st, path)
}

// embeddedAlike reports an embedded field type that both implementations
// write the same way with or without the embed option: a struct, whose
// fields both walk in place, or a type whose MarshalJSON or MarshalText the
// parent takes over, such as json.RawMessage.
func embeddedAlike(ft reflect.Type) bool {
	if ft.Name() == "" && ft.Kind() == reflect.Pointer {
		ft = ft.Elem()
	}
	c := jsonshape.CodecOf(ft)
	return ft.Kind() == reflect.Struct || c.MarshalJSON != jsonshape.NoMethod || c.MarshalText != jsonshape.NoMethod
}

// legacyValidTag is legacy encoding/json's isValidTag: a tag name it does not
// read leaves an embedded struct walked in place, as an empty one does.
func legacyValidTag(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		switch {
		case strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", c):
		case !unicode.IsLetter(c) && !unicode.IsDigit(c):
			return false
		}
	}
	return true
}

// embedTakes reports a type the embed option applies to, after at most one
// unnamed pointer: a struct, json.RawMessage, or a map whose string-kind key
// has no codec method.
func embedTakes(ft reflect.Type) bool {
	if ft.Name() == "" && ft.Kind() == reflect.Pointer {
		ft = ft.Elem()
	}
	return ft.Kind() == reflect.Struct || ft == rawMessageType ||
		ft.Kind() == reflect.Map && ft.Key().Kind() == reflect.String && jsonshape.CodecOf(ft.Key()) == (jsonshape.Codec{})
}

// declared is the schema t declares, read from its JSON. A declaration that
// cannot be read is its method's failure.
func (w *walker) declared(t reflect.Type, path string, recv reflect.Value) (*apidoc.IRNode, error) {
	raw, fromBytes, fail := w.declaredJSON(t, recv)
	if fail != nil {
		return nil, fail
	}
	n, err := w.ingest(raw, t, path, ingestion{raw: fromBytes, owner: methodOwner(t, declaredMethod(t))})
	if err != nil {
		return nil, &methodFailure{t: t, method: declaredMethod(t), err: err}
	}
	return n, nil
}

// hooks applies t's one-level schema methods to n, t's walked schema, called
// on the reach's receiver. It reflects the arm and not templates, refuses an
// If, Then or Else exposer and reads the enum; then it sets the description
// and title, turns n into the combinator or the enum, and runs the Preparer
// last. As in swaggest, arms replace the walked shape, while an enum beside
// them, which they would drop, is refused; a description or title from a
// blank field's tags wins over the method's. A failure, the methods' results
// refused included, is the failing method's.
func (w *walker) hooks(n *apidoc.IRNode, t reflect.Type, path string, at reach) (*apidoc.IRNode, error) {
	recv := at.val
	failed := func(method string, err error) error { return &methodFailure{t: t, method: method, err: err} }
	groups := make([]struct {
		label, method string
		arms          []*apidoc.IRNode
	}, len(armsMethods))
	for i, a := range armsMethods {
		groups[i].label, groups[i].method = a.label, a.method
	}
	var armed []string
	for i := range groups {
		g := &groups[i]
		vals, fail := w.armsOf(t, g.method, recv, path)
		if fail != nil {
			return nil, fail
		}
		for j, v := range vals {
			a, err := w.arm(v, fmt.Sprintf("%s.%s[%d]", path, g.label, j), n)
			if err != nil {
				return nil, err
			}
			g.arms = append(g.arms, a)
		}
		if len(vals) > 0 {
			armed = append(armed, g.method)
		}
	}
	var not *apidoc.IRNode
	if valueExposer(t, "JSONSchemaNot") && !w.skipped(t, "JSONSchemaNot") {
		v, fail := w.templateOf(t, "JSONSchemaNot", recv)
		if fail != nil {
			return nil, fail
		}
		a, err := w.arm(v, path+".not", n)
		if err != nil {
			return nil, err
		}
		not = a
		if !w.bare {
			not = w.refNullByName(a)
		}
	}
	for _, k := range []string{"If", "Then", "Else"} {
		if valueExposer(t, "JSONSchema"+k) && !w.skipped(t, "JSONSchema"+k) {
			return nil, failed("JSONSchema"+k, pathErrorf(path, "keyword %q is outside the typed IR", strings.ToLower(k)))
		}
	}
	vals, names, fail := w.typeEnum(t, recv)
	if fail != nil {
		return nil, fail
	}
	if fail := w.noValues(t, vals, path); fail != nil {
		return nil, fail
	}
	// An enum beside arms is refused below and a Preparer settles the final
	// schema, so the walked node judges the values only without either.
	if len(armed) == 0 && (!preparer(t) || w.skipped(t, "PrepareJSONSchema")) {
		if err := scalarEnum(t, n, vals, jsonWriter(t, at.addressable), path); err != nil {
			return nil, err
		}
	}
	if n.Kind == apidoc.KindRef && (len(armed) > 0 || len(vals) > 0) {
		method, k := enumMethod(t), "enum"
		for _, g := range groups {
			if len(armed) > 0 && g.method == armed[0] {
				method, k = g.method, g.label
			}
		}
		return nil, failed(method, pathErrorf(path, "keyword %q from %v.%s is not representable on a $ref; drop the method or the ref tag", k, methodOwner(t, method), method))
	}
	if len(armed) > 1 {
		return nil, failed(armed[1], pathErrorf(path, "more than one of anyOf/oneOf/allOf is not representable"))
	}
	if len(armed) == 1 {
		if fail := enumBesideArms(t, armed[0], vals, path); fail != nil {
			return nil, fail
		}
	}

	walked := n
	c := *n
	n = &c
	if d, ok, fail := w.annotation(t, "Description", described, recv); fail != nil {
		return nil, fail
	} else if ok && n.Description == "" {
		n.Description = d
	}
	if d, ok, fail := w.annotation(t, "Title", titled, recv); fail != nil {
		return nil, fail
	} else if ok && n.Title == "" {
		n.Title = d
	}
	var err error
	switch {
	case len(armed) == 1:
		n.Kind, n.Types, n.Props, n.Items, n.AdditionalProperties, n.Enum = apidoc.KindCombinator, nil, nil, nil, nil, nil
		// The kind's format, bounds and length belong to the replaced shape,
		// not to the arms.
		dropKindKeys(n, t)
		n.OneOf = w.armsNull(groups[0].arms, ingestion{declared: w.bare})
		n.AnyOf = w.armsNull(groups[1].arms, ingestion{declared: w.bare})
		n.AllOf = w.armsNull(groups[2].arms, ingestion{declared: w.bare})
	case len(vals) > 0:
		if n, err = enumify(n, vals, path); err != nil {
			return nil, failed(enumMethod(t), err)
		}
	}
	if len(vals) > 0 && len(names) > 0 {
		if n, err = withExtension(n, "x-enum-names", names); err != nil {
			return nil, failed("NamedEnum", pathErrorf(path, "%w", err))
		}
	}
	if not != nil {
		n.Not = not
	}
	if preparer(t) && !w.skipped(t, "PrepareJSONSchema") {
		if len(armed) == 0 {
			walked = nil
		}
		return w.prepare(n, walked, t, path, at)
	}
	return n, nil
}

// noValues refuses t's Enum or NamedEnum that returns no values: as an enum
// the empty list admits no value, so it is not read as no enum.
func (w *walker) noValues(t reflect.Type, vals []any, path string) *methodFailure {
	for _, m := range []string{"Enum", "NamedEnum"} {
		if len(vals) == 0 && (m == "Enum" && enumer(t) || m == "NamedEnum" && namedEnumer(t)) && !w.skipped(t, m) {
			return &methodFailure{t: t, method: m, err: pathErrorf(path, "%v.%s returns no values, so it admits none; return the values it admits, or drop the method", methodOwner(t, m), m)}
		}
	}
	return nil
}

// enumBesideArms refuses t's Enum or NamedEnum values beside the arms its
// method armed returns, which a combinator cannot carry, at every reach of t.
func enumBesideArms(t reflect.Type, armed string, vals []any, path string) *methodFailure {
	if armed == "" || len(vals) == 0 {
		return nil
	}
	var on string
	for _, a := range armsMethods {
		if a.method == armed {
			on = a.label
		}
	}
	method := enumMethod(t)
	return &methodFailure{t: t, method: method, err: pathErrorf(path, "keyword %q from %v.%s is not representable on %s; drop the method, or give the values and the arms types of their own and list both in JSONSchemaAllOf", "enum", methodOwner(t, method), method, on)}
}

// armsMethods are swaggest's sub-schema arms methods with their keywords, in
// the order hooks reads them.
var armsMethods = []struct{ label, method string }{
	{"oneOf", "JSONSchemaOneOf"}, {"anyOf", "JSONSchemaAnyOf"}, {"allOf", "JSONSchemaAllOf"},
}

// armsOf is what t's arms method returns on recv, nil when t has none or a
// fallback skips it. A method that returns no schemas fails: JSON Schema
// 2020-12 does not allow an empty list of arms.
func (w *walker) armsOf(t reflect.Type, method string, recv reflect.Value, path string) ([]any, *methodFailure) {
	if !armsExposer(t, method) || w.skipped(t, method) {
		return nil, nil
	}
	vals, fail := w.templates(t, method, recv)
	if fail == nil && len(vals) == 0 {
		fail = &methodFailure{t: t, method: method, err: pathErrorf(path, "%v.%s returns no schemas, which JSON Schema 2020-12 does not allow; return at least one, or drop the method", methodOwner(t, method), method)}
	}
	return vals, fail
}

// armedMethod is the first of t's arms methods that returns arms on recv; ""
// when t has none.
func (w *walker) armedMethod(t reflect.Type, recv reflect.Value, path string) (string, *methodFailure) {
	for _, a := range armsMethods {
		vals, fail := w.armsOf(t, a.method, recv, path)
		if fail != nil {
			return "", fail
		}
		if len(vals) > 0 {
			return a.method, nil
		}
	}
	return "", nil
}

// enumMethod is the method t's enum comes from.
func enumMethod(t reflect.Type) string {
	if enumer(t) {
		return "Enum"
	}
	return "NamedEnum"
}

// arm is the schema of a template an exposer returns, at an arm: a template
// is not a wire value, so its pointer adds no null. A nil template is any
// value; a nil pointer template is a fresh zero value of its element type.
func (w *walker) arm(v any, path string, parent *apidoc.IRNode) (*apidoc.IRNode, error) {
	if v == nil {
		return emptyOpaque(), nil
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer && rv.IsNil() {
		rv = reflect.New(rv.Type().Elem())
	}
	leave, err := w.enter(rv.Type(), path)
	if err != nil {
		return nil, err
	}
	if leave == nil {
		return emptyOpaque(), nil
	}
	defer leave()
	t, val, _, _ := w.substituted(rv.Type(), rv)
	return w.node(t, path, nil, reach{kind: reachArm, addressable: true, val: val, parent: parent})
}

// prepare runs t's Preparer on n, t's own schema before any reach, handed
// over as JSON with references in swaggest's form, and reads its result
// back: the properties by t's fields, their required-ness and null by the
// policy again. Beside arms the Preparer also sees the walked shape they
// replace, as swaggest builds both before it.
func (w *walker) prepare(n, walked *apidoc.IRNode, t reflect.Type, path string, at reach) (*apidoc.IRNode, error) {
	m, err := swaggestJSON(n)
	if err != nil {
		return nil, pathErrorf(path, "%w", err)
	}
	if walked != nil {
		wm, err := swaggestJSON(walked)
		if err != nil {
			return nil, pathErrorf(path, "%w", err)
		}
		for k, v := range wm.(map[string]any) {
			if _, ok := m.(map[string]any)[k]; !ok {
				m.(map[string]any)[k] = v
			}
		}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, pathErrorf(path, "%w", err)
	}
	if w.canonical(t, at) {
		w.pre[t] = raw
	}
	return w.prepareRaw(raw, t, path, at)
}

// prepareRaw runs t's Preparer at the reach at on raw and reads its result.
func (w *walker) prepareRaw(raw []byte, t reflect.Type, path string, at reach) (*apidoc.IRNode, error) {
	var parent []byte
	if at.parent != nil {
		if m, err := swaggestJSON(at.parent); err == nil {
			parent, _ = json.Marshal(m)
		}
	}
	reached := at.typ
	if reached == nil {
		reached = t
	}
	out, fail := w.prepared(t, raw, at.val, reached, parent)
	if fail != nil {
		return nil, fail
	}
	var walked map[string]any
	if err := json.Unmarshal(raw, &walked); err != nil {
		return nil, pathErrorf(path, "%w", err)
	}
	n, err := w.ingest(out, t, path, ingestion{prepared: true, hidden: !at.addressable, owner: methodOwner(t, "PrepareJSONSchema"), walked: walked})
	if f := asFailure(err, t); f != nil {
		return nil, f
	}
	if err != nil {
		return nil, &methodFailure{t: t, method: "PrepareJSONSchema", err: err}
	}
	// The Preparer is handed the format, bounds and length t's kind derives;
	// once it moves the type off integer or array they describe nothing, while
	// a differing value is its own. A typeless array still describes arrays.
	if (integerSchema(t.Kind()) != nil && !slices.Contains(n.Types, "integer")) ||
		(t.Kind() == reflect.Array && !slices.Contains(n.Types, "array") && n.Kind != apidoc.KindArray) {
		c := *n
		n = &c
		dropKindKeys(n, t)
	}
	return n, nil
}

// dropKindKeys removes from n the format and bounds integerSchema derives
// from t's kind, or an array's length; a differing value is not the kind's
// and stays.
func dropKindKeys(n *apidoc.IRNode, t reflect.Type) {
	if t.Kind() == reflect.Array {
		if n.MinItems != nil && *n.MinItems == t.Len() {
			n.MinItems = nil
		}
		if n.MaxItems != nil && *n.MaxItems == t.Len() {
			n.MaxItems = nil
		}
		return
	}
	k := integerSchema(t.Kind())
	if k == nil {
		return
	}
	if n.Format == k.Format {
		n.Format = ""
	}
	if derived(n.Minimum, k.Minimum) {
		n.Minimum = nil
	}
	if derived(n.Maximum, k.Maximum) {
		n.Maximum = nil
	}
}

// canonical reports the reach t's definition is built at: t itself, at no
// enclosing schema and with no live value.
func (w *walker) canonical(t reflect.Type, at reach) bool {
	return (at.typ == nil || at.typ == t) && at.parent == nil && !at.val.IsValid()
}

// swaggestJSON is n decoded from its JSON, references in swaggest's form.
func swaggestJSON(n *apidoc.IRNode) (any, error) {
	raw, err := json.Marshal(n)
	if err != nil {
		return nil, err
	}
	var m any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return schemaref.Rewrite(m, func(ref string) string { return defPrefix + strings.TrimPrefix(ref, apidoc.RefPrefix) }), nil
}

// withExtension is a copy of n with the extension k set, its map copied so
// that the node n was copied from keeps its own.
func withExtension(n *apidoc.IRNode, k string, v any) (*apidoc.IRNode, error) {
	c := *n
	c.Extensions = maps.Clone(n.Extensions)
	if err := c.SetExtension(k, v); err != nil {
		return nil, err
	}
	return &c, nil
}

// embedReferences refuses swaggest's embed references, which turn an
// embedded struct into an allOf reference instead of fields in place: an
// untagged embedded struct with refer:"true", or whose own type has
// ReferEmbedded and no refer tag. It follows the embeds swaggest walks in
// place, where it refuses an embedded swaggest Struct too.
func embedReferences(st reflect.Type, path string) error {
	inProgress := map[reflect.Type]bool{}
	var walk func(st reflect.Type, path string) error
	walk = func(st reflect.Type, path string) error {
		if inProgress[st] {
			return nil
		}
		inProgress[st] = true
		defer delete(inProgress, st)
		for i := range st.NumField() {
			f := st.Field(i)
			tag := f.Tag.Get("json")
			if name, _, _ := strings.Cut(tag, ","); tag == "-" || name != "" || !f.Anonymous {
				continue
			}
			// Only an embedded type is dereferenced: Go embeds no named
			// pointer, so its chain ends, which on type P *P it never does.
			et := deepIndirect(f.Type)
			if et.Kind() != reflect.Struct {
				continue
			}
			p := path + "." + f.Name
			switch refer := f.Tag.Get("refer"); {
			case swaggestStruct(et):
				return pathErrorf(p, "jsonschema.Struct is not supported; declare a named Go type")
			case refer == "true" || refer == "" && embedReferencer(f.Type):
				return pathErrorf(p, "embed references (refer) are not supported")
			}
			if err := walk(et, p); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(st, path)
}
