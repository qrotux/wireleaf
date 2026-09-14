// materialize.go — level-batched (breadth-first) expansion of a resolved
// PlanNode tree over a root doc set, producing one ordered json.RawMessage per
// input doc. A level runs each child edge in three passes — prepare, fetch,
// apply — which the sequential driver interleaves one child at a time. Covers
// to-one, forward-hasMany, reverse and in-array edges.

package include

import (
	"encoding/json"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/qrotux/wireleaf/jsonsplice"
)

// Default per-edge top-N when the edge declares no limit.
const (
	defaultHasManyLimit = 20
	defaultReverseLimit = 20
	// Per-parent row estimate for an UNBOUNDED edge (Bare / in-array) that
	// declares no EstimatedRows; feeds the plan-time cost model only.
	defaultUnboundedEstimate = 100
)

// nullRaw is the shared literal-null edge value.
var nullRaw = json.RawMessage("null")

// edgeLoad is one child edge's state across the three passes of a level:
// prepare fills everything down to fetch, the fetch pass fills rows/byParent
// and err, apply consumes the lot. One value per non-computed child.
type edgeLoad struct {
	child, parent *PlanNode
	kind          EdgeKindType

	// Forward kinds: the per-parent ids kept verbatim (nil = guarded out),
	// the guard flags, and the deduped non-empty union that feeds the fetch.
	perParent [][]string
	guarded   []bool
	union     []string
	// hasMore is the forward-hasMany probe, decided from the FK list itself
	// before anything is fetched.
	hasMore []bool

	// Reverse: one parent id per doc, the deduped request list, the membership
	// set the strict contract check reads back, and the resolved query.
	idPerDoc  []string
	parentIDs []string
	requested map[string]bool
	query     EdgeQuery

	// fetch is the bound fetcher call; nil when the edge has nothing to fetch.
	// It is the only thing the engine ever runs off the level's own goroutine.
	fetch func(*Ctx) error

	rows     []any
	byParent map[string]ParentRows

	// prepErr and err are surfaced by apply, in apply order, so the error the
	// request fails with is the one an interleaved run would have returned.
	prepErr, err error

	// panicVal holds a fetcher panic the parallel driver recovered. Apply
	// re-raises it when it reaches this load, so a later sibling's panic never
	// jumps ahead of an earlier sibling's ordinary error: the sequential
	// driver stops at that earlier error and never runs the panicking fetch.
	panicked bool
	panicVal any
}

// Materialize materializes one level breadth-first and returns one
// json.RawMessage per input doc, in the same order. Enrich runs before
// serialization; each child edge is then resolved IN PLAN ORDER with one batch
// fetch per edge for the whole level, and attached under its key (wrapped per
// Edge.Envelope as the LAST step, after every policy). A COMPUTED child is
// skipped entirely — no fetch, no key; an IN-ARRAY child is spliced into the
// parent's own array elements instead of getting a key. The plan tree is
// finite (ResolvePlan bounds it), so the recursion terminates.
func Materialize(plan *PlanNode, docs []any, ctx *Ctx) ([]json.RawMessage, error) {
	// Budget and cancellation, checked once per level BEFORE any work.
	if err := ctx.StdContext().Err(); err != nil {
		return nil, fmt.Errorf("include: materialize %q: %w", plan.Path, err)
	}
	if plan.Edge == nil { // root level: arm the budget for this hydrate call
		ctx.rows, ctx.maxRows = 0, plan.MaxRows
	}
	ctx.rows += len(docs)
	if ctx.maxRows > 0 && ctx.rows > ctx.maxRows {
		return nil, NewError(INCLUDE_BUDGET_EXCEEDED, fmt.Sprintf("%q: %d rows materialized, budget %d", plan.Path, ctx.rows, ctx.maxRows))
	}

	// Enrich the whole level BEFORE serialize; it may issue batch side-fetches.
	if err := plan.Resource.Enrich(docs, ctx); err != nil {
		return nil, err
	}

	scalar := make([]json.RawMessage, len(docs))
	for i, doc := range docs {
		wire := plan.Resource.Serialize(doc, ctx)
		b, err := ctx.marshal(wire)
		if err != nil {
			return nil, fmt.Errorf("include: serialize %s[%d]: %w", plan.Resource.Name(), i, err)
		}
		scalar[i] = b
	}

	// COMPUTED children are dropped here: the engine never fetches or emits
	// them. IN-ARRAY children are split off because they rewrite the scalar
	// bytes in place instead of contributing a top-level key, and because the
	// level applies them BEFORE the keyed ones.
	var inArrayKids, keyedKids []*PlanNode
	for _, child := range plan.Children {
		if child.Computed {
			continue
		}
		if EdgeKind(*child.Edge) == KindInArray {
			inArrayKids = append(inArrayKids, child)
			continue
		}
		keyedKids = append(keyedKids, child)
	}

	var edgeVals [][]json.RawMessage
	var err error
	if n := levelConcurrency(plan, ctx); n > 1 {
		edgeVals, err = loadLevelParallel(plan, inArrayKids, keyedKids, docs, scalar, ctx, n)
	} else {
		edgeVals, err = loadLevelSequential(plan, inArrayKids, keyedKids, docs, scalar, ctx)
	}
	if err != nil {
		return nil, err
	}

	out := make([]json.RawMessage, len(docs))
	for i := range docs {
		if len(keyedKids) == 0 {
			out[i] = scalar[i]
			continue
		}
		kvs := make([]kv, len(keyedKids))
		for ci, child := range keyedKids {
			kvs[ci] = kv{Key: child.EdgeKey, Val: edgeVals[ci][i]}
		}
		out[i] = assembleObject(scalar[i], kvs)
	}
	return out, nil
}

// levelConcurrency resolves how many of a level's fetches may run at once: 1
// selects the interleaved sequential driver, anything higher the parallel one.
// The node's declaration and the request's policy are two sides of one
// decision — either vetoes, either enables — and a ceiling below 2 cannot
// express parallel loading at all.
func levelConcurrency(parent *PlanNode, ctx *Ctx) int {
	node := FetchConcurrencyOf(parent.Resource)
	req := ctx.Policies.FetchConcurrency
	if node == FetchConcurrencySequential || req == FetchConcurrencySequential {
		return 1
	}
	if node != FetchConcurrencyParallel && req != FetchConcurrencyParallel {
		return 1
	}
	n := ctx.Policies.MaxConcurrentEdgeFetches
	if n == 0 {
		n = defaultMaxConcurrentEdgeFetches
	}
	if n < 2 {
		return 1
	}
	return n
}

// runLoads is the parallel driver's fetch pass: workers pull bound fetchers
// from a shared cursor in apply order, at most n in flight, so nothing waits
// for a slot and cancellation is checked between loads, never inside a wait.
// n is >= 2 here (levelConcurrency returns 1 for the sequential driver), so the
// only degenerate group is a single load.
func runLoads(ctx *Ctx, loads []*edgeLoad, n int) {
	// A recovered fetcher panic rides on its own load and apply re-raises it in
	// apply order, so it never jumps ahead of an earlier sibling's ordinary
	// error the way an eager re-panic here would.
	run := func(l *edgeLoad) {
		defer func() {
			if p := recover(); p != nil {
				l.panicked, l.panicVal = true, p
			}
		}()
		// The raw context error: the include: materialize wrapper belongs to
		// the level-entry check, and apply reports this one verbatim.
		if err := ctx.StdContext().Err(); err != nil {
			l.err = err
			return
		}
		if l.fetch != nil {
			l.err = l.fetch(ctx)
		}
	}
	if len(loads) == 1 {
		run(loads[0])
		return
	}
	workers := min(n, len(loads))
	var next atomic.Int64
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= len(loads) {
					return
				}
				run(loads[i])
			}
		}()
	}
	wg.Wait()
}

// loadLevelParallel prepares every child, fetches the whole level in one
// bounded group, then applies in apply order. The recursion into the child
// levels happens in apply, AFTER the group has joined, so exactly one group is
// ever in flight and ctx.rows stays single-threaded.
func loadLevelParallel(plan *PlanNode, inArrayKids, keyedKids []*PlanNode, docs []any, scalar []json.RawMessage, ctx *Ctx, n int) ([][]json.RawMessage, error) {
	loads := make([]*edgeLoad, 0, len(inArrayKids)+len(keyedKids))
	for _, child := range inArrayKids {
		loads = append(loads, prepareEdge(child, plan, docs, ctx))
	}
	for _, child := range keyedKids {
		loads = append(loads, prepareEdge(child, plan, docs, ctx))
	}
	runLoads(ctx, loads, n)

	for _, l := range loads[:len(inArrayKids)] {
		if err := applyInArray(l, docs, scalar, ctx); err != nil {
			return nil, err
		}
	}
	edgeVals := make([][]json.RawMessage, len(keyedKids))
	for ci, l := range loads[len(inArrayKids):] {
		vals, err := applyEdge(l, docs, ctx)
		if err != nil {
			return nil, err
		}
		edgeVals[ci] = vals
	}
	return edgeVals, nil
}

// loadLevelSequential is the interleaved driver: one child at a time, prepare
// then fetch then apply, so no edge's Guard runs before an earlier edge's
// fetch. In-array children go first, as the level's apply order says.
func loadLevelSequential(plan *PlanNode, inArrayKids, keyedKids []*PlanNode, docs []any, scalar []json.RawMessage, ctx *Ctx) ([][]json.RawMessage, error) {
	for _, child := range inArrayKids {
		l := prepareEdge(child, plan, docs, ctx)
		if l.fetch != nil {
			l.err = l.fetch(ctx)
		}
		if err := applyInArray(l, docs, scalar, ctx); err != nil {
			return nil, err
		}
	}
	edgeVals := make([][]json.RawMessage, len(keyedKids))
	for ci, child := range keyedKids {
		l := prepareEdge(child, plan, docs, ctx)
		if l.fetch != nil {
			l.err = l.fetch(ctx)
		}
		vals, err := applyEdge(l, docs, ctx)
		if err != nil {
			return nil, err
		}
		edgeVals[ci] = vals
	}
	return edgeVals, nil
}

// prepareEdge runs one child edge's pre-fetch pass and binds its fetcher. It
// performs no I/O; a wiring error is recorded on the load so apply reports it
// in apply order.
func prepareEdge(child, parent *PlanNode, docs []any, ctx *Ctx) *edgeLoad {
	l := &edgeLoad{child: child, parent: parent, kind: EdgeKind(*child.Edge)}
	switch l.kind {
	case KindToOne:
		prepareToOne(l, docs, ctx)
	case KindForwardHasMany:
		prepareForwardHasMany(l, docs, ctx)
	case KindInArray:
		prepareInArray(l, docs, ctx)
	case KindReverse:
		prepareReverse(l, docs, ctx)
	default:
		l.prepErr = fmt.Errorf("include: unexpected edge kind %q for %s", l.kind, child.EdgeKey)
	}
	return l
}

// bindFetchByIDs binds the forward batch fetch, or leaves fetch nil when the
// union is empty. An empty union does NOT reach the registry: an edge whose
// parents were all guarded out renders without a registered fetcher.
func bindFetchByIDs(l *edgeLoad, ctx *Ctx) {
	if len(l.union) == 0 {
		return
	}
	fetch, ok := ctx.Registry.FetchByIDs(l.child.Resource)
	if !ok {
		l.prepErr = fmt.Errorf("include: no FetchByIDs registered for %s (edge %s)", l.child.Resource.Name(), l.child.EdgeKey)
		return
	}
	l.fetch = func(c *Ctx) error {
		rows, err := fetch(c, l.union)
		l.rows = rows
		return err
	}
}

// applyEdge turns one fetched edge into its per-parent values. The recorded
// errors come first, in prepare-then-fetch order, so a wiring error still
// beats the fetch it prevented.
func applyEdge(l *edgeLoad, docs []any, ctx *Ctx) ([]json.RawMessage, error) {
	if l.panicked {
		panic(l.panicVal)
	}
	if l.prepErr != nil {
		return nil, l.prepErr
	}
	if l.err != nil {
		return nil, l.err
	}
	switch l.kind {
	case KindToOne:
		return applyToOne(l, docs, ctx)
	case KindForwardHasMany:
		return applyForwardHasMany(l, docs, ctx)
	case KindReverse:
		return applyReverse(l, docs, ctx)
	default:
		// In-array children are applied by applyInArray: they rewrite the
		// parent's scalar bytes and produce no per-parent edge value.
		return nil, fmt.Errorf("include: unexpected edge kind %q for %s", l.kind, l.child.EdgeKey)
	}
}

// guardPasses reports whether child's guard admits this parent doc. A nil guard
// always passes.
func guardPasses(child *PlanNode, doc any, ctx *Ctx) bool {
	if child.Edge.Guard == nil {
		return true
	}
	return child.Edge.Guard(ctx, doc)
}

// missingRequiredFor returns the missing-required policy in force for child's
// inbound edge: the edge's own override, else the engine-wide Ctx.Policies
// fallback. Meaningful only when Edge.Required.
func missingRequiredFor(child *PlanNode, ctx *Ctx) MissingRequiredPolicy {
	if child.Edge.MissingRequired != nil {
		return *child.Edge.MissingRequired
	}
	return ctx.Policies.MissingRequired
}

// missingForeignFor returns the dangling-FK policy in force for child's
// inbound edge: the edge's own override, else the engine-wide Ctx.Policies
// fallback.
func missingForeignFor(child *PlanNode, ctx *Ctx) MissingForeignPolicy {
	if child.Edge.MissingForeign != nil {
		return *child.Edge.MissingForeign
	}
	return ctx.Policies.MissingForeign
}

// collectIDs is the guard-then-collect pass every FORWARD edge kind starts
// with. The guard runs FIRST and fks is not called for a guarded-out parent
// (its ids never reach the DB); guarded lets the caller tell that parent from
// one whose fks came back empty, and how it renders is the caller's business.
// perParent keeps fks's result verbatim per doc; union holds the distinct
// non-empty ids in first-seen order ("" is a legitimate no-target, never a DB
// id). prepareReverse runs its own variant: one parent id per doc via IDOf, and
// its union keeps "".
func collectIDs(child *PlanNode, docs []any, ctx *Ctx, fks func(i int, doc any) []string) (perParent [][]string, guarded []bool, union []string) {
	perParent = make([][]string, len(docs))
	guarded = make([]bool, len(docs))
	seen := make(map[string]bool)
	union = make([]string, 0, len(docs))
	for i, doc := range docs {
		if !guardPasses(child, doc, ctx) {
			guarded[i] = true
			continue
		}
		ids := fks(i, doc)
		perParent[i] = ids
		for _, id := range ids {
			if id != "" && !seen[id] {
				seen[id] = true
				union = append(union, id)
			}
		}
	}
	return perParent, guarded, union
}

// prepareToOne collects the to-one edge's per-parent fk as a 0/1-element slice
// (empty = null: empty FK; guarded-out is flagged separately) and binds the
// fetch over the deduped non-empty union.
func prepareToOne(l *edgeLoad, docs []any, ctx *Ctx) {
	child := l.child
	l.perParent, l.guarded, l.union = collectIDs(child, docs, ctx, func(_ int, doc any) []string {
		if child.Edge.ForeignKey == nil {
			return nil
		}
		if fk := child.Edge.ForeignKey(doc); fk != "" {
			return []string{fk}
		}
		return nil
	})
	bindFetchByIDs(l, ctx)
}

// applyToOne renders a to-one forward edge across the level. A parent is null
// when guarded out, when its FK is "", or when the fetcher did not return the
// id. On a REQUIRED edge each of those null paths is subject to the resolved
// RequiredMissing policy, and the error names WHICH path produced it because
// the three have different causes.
func applyToOne(l *edgeLoad, docs []any, ctx *Ctx) ([]json.RawMessage, error) {
	child := l.child
	idx, err := indexRows(l, ctx)
	if err != nil {
		return nil, err
	}

	strictRequired := child.Edge.Required && missingRequiredFor(child, ctx) == MissingRequiredError
	strictForeign := missingForeignFor(child, ctx) == MissingForeignError
	env := child.Edge.Envelope

	out := make([]json.RawMessage, len(docs))
	for i, fks := range l.perParent {
		if len(fks) == 0 {
			if strictRequired {
				return nil, missingRequiredErr(child, docs[i], l.guarded[i])
			}
			out[i] = wrapData(nullRaw, env)
			continue
		}
		fk := fks[0]
		if raw, ok := idx[fk]; ok {
			out[i] = wrapData(raw, env)
			continue
		}
		// A non-empty FK that resolved to nothing is a DANGLING reference: both
		// policies can object to it, so either one set to Error fails the
		// request (the messages differ — they name different contracts).
		if strictRequired {
			return nil, fmt.Errorf(
				"include: required edge %s resolved to no target: the fetcher for %s did not return id %q (orphaned FK, or a fetcher filtering a row the contract declares always present)",
				child.Path, child.Resource.Name(), fk)
		}
		if strictForeign {
			return nil, danglingFKErr(child, fk)
		}
		out[i] = wrapData(nullRaw, env) // missing id = access-dropped
	}
	return out, nil
}

// danglingFKErr reports a non-empty FK that the edge's fetcher did not return.
func danglingFKErr(child *PlanNode, fk string) error {
	return fmt.Errorf(
		"include: edge %s holds a dangling foreign key: the fetcher for %s did not return id %q (orphaned FK, or a fetcher filtering a row the parent still references)",
		child.Path, child.Resource.Name(), fk)
}

// missingRequiredErr reports an empty-FK / guarded-out null on a required edge,
// naming which of the two it was.
func missingRequiredErr(child *PlanNode, doc any, guarded bool) error {
	if guarded {
		return fmt.Errorf(
			"include: required edge %s resolved to no target: its Guard rejected the parent (a required edge must not be guarded)",
			child.Path)
	}
	return fmt.Errorf(
		"include: required edge %s resolved to no target: the parent row carries an empty FK",
		child.Path)
}

// prepareForwardHasMany collects the per-parent trimmed id list (nil =
// guarded-out → empty) and the hasMore probe. The limit is the same resolved
// per-edge limit a reverse edge gets (0 when Bare); hasMore is decided from the
// FK list itself (len > limit) before the fetch, and the trim happens INSIDE
// the closure so only the kept window feeds the fetch union.
func prepareForwardHasMany(l *edgeLoad, docs []any, ctx *Ctx) {
	child := l.child
	bare := child.Edge.Bare
	limit := resolvedLimit(child, defaultHasManyLimit)
	l.hasMore = make([]bool, len(docs))
	l.perParent, l.guarded, l.union = collectIDs(child, docs, ctx, func(i int, doc any) []string {
		var fks []string
		if child.Edge.ForeignKeys != nil {
			fks = child.Edge.ForeignKeys(doc)
		}
		if !bare && len(fks) > limit {
			l.hasMore[i] = true
			fks = fks[:limit]
		}
		return fks
	})
	bindFetchByIDs(l, ctx)
}

// applyForwardHasMany renders a parent-holds-FK-array edge across the level.
// Items keep the parent's FK order; the value is never null (empty → [] or
// {items:[],hasMore:false}).
func applyForwardHasMany(l *edgeLoad, docs []any, ctx *Ctx) ([]json.RawMessage, error) {
	child := l.child
	bare := child.Edge.Bare
	env := child.Edge.Envelope

	idx, err := indexRows(l, ctx)
	if err != nil {
		return nil, err
	}

	strictForeign := missingForeignFor(child, ctx) == MissingForeignError

	out := make([]json.RawMessage, len(docs))
	for i, fks := range l.perParent {
		// Rebuild items in the parent's (trimmed) fk order; drop ids the fetch
		// did not return (access-dropped / missing). Guarded-out (fks==nil) → empty.
		items := make([]json.RawMessage, 0, len(fks))
		for _, id := range fks {
			if raw, ok := idx[id]; ok {
				items = append(items, raw)
				continue
			}
			// A silently vanished list item is the same dangling reference a
			// to-one edge would render as null (an EMPTY id is not one).
			if id != "" && strictForeign {
				return nil, danglingFKErr(child, id)
			}
		}
		out[i] = marshalEdgeValue(wrapItems(items, env), l.hasMore[i], "", bare, env)
	}
	return out, nil
}

// prepareInArray collects the per-parent ids of an in-array edge verbatim
// (their length is checked against the wire array at apply time) and binds the
// fetch over the level-wide deduped union.
func prepareInArray(l *edgeLoad, docs []any, ctx *Ctx) {
	child := l.child
	l.perParent, l.guarded, l.union = collectIDs(child, docs, ctx, func(_ int, doc any) []string {
		if child.Edge.ForeignKeys == nil {
			return nil
		}
		return child.Edge.ForeignKeys(doc)
	})
	bindFetchByIDs(l, ctx)
}

// applyInArray renders an IN-ARRAY edge across the level and rewrites the
// parents' scalar bytes IN PLACE (scalar is aligned with docs). Unlike every
// other edge kind it produces no top-level key: the hydrated targets live
// inside the parent's own array field.
//
//   - a guarded-out parent gets `SubField: null` on every element, and its
//     collected ids are not even length-checked (they never reached the DB);
//   - the stitch is byte-level (jsonsplice): Edge.ArrayPath is the wire FIELD
//     name, which need not equal the edge key; an element that already
//     carries SubField has the value replaced in place. Every byte outside the
//     array frame survives verbatim; the one normalization is that
//     inter-element whitespace is dropped when the array is rebuilt;
//   - an ABSENT or null array member skips the edge for that parent. A
//     non-object element, or an id list whose length differs from the wire
//     array's, is a developer error and fails the request.
func applyInArray(l *edgeLoad, docs []any, scalar []json.RawMessage, ctx *Ctx) error {
	if l.panicked {
		panic(l.panicVal)
	}
	if l.prepErr != nil {
		return l.prepErr
	}
	if l.err != nil {
		return l.err
	}
	child := l.child
	idx, err := indexRows(l, ctx)
	if err != nil {
		return err
	}

	strictForeign := missingForeignFor(child, ctx) == MissingForeignError
	env := child.Edge.Envelope

	for i := range docs {
		arr, ok, err := jsonsplice.Member(scalar[i], child.Edge.ArrayPath)
		if err != nil {
			return fmt.Errorf("include: in-array %s: %w", child.EdgeKey, err)
		}
		if !ok || isJSONNull(arr) {
			continue // absent / null array member → edge skipped for this parent
		}
		els, err := jsonsplice.Elements(arr)
		if err != nil {
			return fmt.Errorf("include: in-array %s: %w", child.EdgeKey, err)
		}
		fks := l.perParent[i]
		if !l.guarded[i] && len(fks) != len(els) {
			return fmt.Errorf("include: in-array length mismatch on %s: %d ids, %d elements",
				child.EdgeKey, len(fks), len(els))
		}

		spliced := make([]json.RawMessage, len(els))
		for j, el := range els {
			val := nullRaw
			if !l.guarded[i] {
				if raw, hit := idx[fks[j]]; hit {
					val = raw // missing id = access-dropped → stays null
				} else if fks[j] != "" && strictForeign {
					return danglingFKErr(child, fks[j])
				}
			}
			b, err := jsonsplice.Splice(el, child.Edge.SubField, wrapData(val, env))
			if err != nil {
				return fmt.Errorf("include: in-array %s element %d: %w", child.EdgeKey, j, err)
			}
			spliced[j] = b
		}

		newArr := marshalFlatArray(spliced)
		out, err := jsonsplice.Splice(scalar[i], child.Edge.ArrayPath, newArr)
		if err != nil {
			return fmt.Errorf("include: in-array %s: %w", child.EdgeKey, err)
		}
		scalar[i] = out
	}
	return nil
}

// isJSONNull reports whether v is the literal `null` (jsonsplice hands back a
// value span with no surrounding whitespace).
func isJSONNull(v []byte) bool { return string(v) == "null" }

// prepareReverse resolves the query and the deduped parent-id list of a
// reverse (FK-on-child) edge and binds ONE FetchByParents call for the WHOLE
// level.
func prepareReverse(l *edgeLoad, docs []any, ctx *Ctx) {
	child, parent := l.child, l.parent
	l.byParent = map[string]ParentRows{}
	l.query = EdgeQuery{
		Limit: resolvedLimit(child, defaultReverseLimit),
		Sort:  reverseSortKey(child),
		Args:  edgeQueryArgs(child),
		Edge:  EdgeRef{Parent: parent.Resource.Name(), Key: child.EdgeKey},
	}

	// Guard first: per-doc parent id ("" = guarded-out → empty node), plus the
	// deduped request list in doc order.
	l.idPerDoc = make([]string, len(docs))
	l.guarded = make([]bool, len(docs))
	l.requested = make(map[string]bool, len(docs))
	l.parentIDs = make([]string, 0, len(docs))
	for i, doc := range docs {
		if !guardPasses(child, doc, ctx) {
			l.guarded[i] = true
			continue
		}
		id := parent.Resource.IDOf(doc)
		l.idPerDoc[i] = id
		if !l.requested[id] {
			l.requested[id] = true
			l.parentIDs = append(l.parentIDs, id)
		}
	}
	// No guard-passing parent → no registry lookup and no DB call at all.
	if len(l.parentIDs) == 0 {
		return
	}
	fetch, ok := reverseFetcher(ctx.Registry, parent.Resource, child.EdgeKey, child.Resource)
	if !ok {
		l.prepErr = fmt.Errorf("include: no FetchByParents registered for edge %s (neither on the edge nor on node %s)", l.query.Edge, child.Resource.Name())
		return
	}
	l.fetch = func(c *Ctx) error {
		got, err := fetch(c, l.parentIDs, l.query)
		if got != nil {
			l.byParent = got
		}
		return err
	}
}

// applyReverse renders one reverse edge's fetched rows. A guarded-out parent
// gets the same EMPTY shape a guard-pass with zero rows yields — a reverse edge
// is never null. The result map is read per requested id: unrequested keys are
// dropped and rows are truncated to q.Limit defensively; every parent's rows
// are materialized in ONE recursive level call so the grandchildren stay
// batched. A bare edge ignores HasMore and NextCursor entirely.
func applyReverse(l *edgeLoad, docs []any, ctx *Ctx) ([]json.RawMessage, error) {
	child := l.child
	bare := child.Edge.Bare
	env := child.Edge.Envelope
	q := l.query
	byParent := l.byParent

	// Contract: only requested parent ids may come back. Tolerant mode simply
	// never reads the extras (dropped below); strict mode names them.
	strictContract := ctx.Policies.FetcherContract == FetcherContractStrict
	if strictContract {
		for id := range byParent {
			if !l.requested[id] {
				return nil, fmt.Errorf(
					"include: fetcher contract violated on edge %s: FetchByParents for %s returned parent id %q that was not requested",
					child.Path, child.Resource.Name(), id)
			}
		}
	}

	// Flatten the requested parents' rows into ONE slice (recording each
	// parent's window) so the child level is materialized in a single call.
	type window struct {
		start, n   int
		hasMore    bool
		nextCursor string
	}
	windows := make(map[string]window, len(l.parentIDs))
	rows := make([]any, 0, len(l.parentIDs))
	for _, id := range l.parentIDs {
		pr, ok := byParent[id] // an absent parent → empty collection
		if !ok {
			windows[id] = window{start: len(rows)}
			continue
		}
		got := pr.Rows
		if q.Limit > 0 && len(got) > q.Limit {
			// Probe contract: "select limit+1, return at most limit rows".
			if strictContract {
				return nil, fmt.Errorf(
					"include: fetcher contract violated on edge %s: FetchByParents for %s returned %d rows for parent %q, limit is %d (the probe contract returns at most limit rows and sets HasMore)",
					child.Path, child.Resource.Name(), len(got), id, q.Limit)
			}
			got = got[:q.Limit] // defensive truncation: the fetcher over-returned
		}
		if q.Limit == 0 && pr.HasMore && strictContract {
			// A bare edge fetches ALL rows: nothing can exist beyond them.
			return nil, fmt.Errorf(
				"include: fetcher contract violated on edge %s: FetchByParents for %s set HasMore for parent %q on a bare edge (Limit 0 = fetch-all, HasMore MUST be false)",
				child.Path, child.Resource.Name(), id)
		}
		windows[id] = window{start: len(rows), n: len(got), hasMore: pr.HasMore, nextCursor: pr.NextCursor}
		rows = append(rows, got...)
	}
	// Keys the engine never asked for are simply never read — dropped.

	items, err := Materialize(child, rows, ctx)
	if err != nil {
		return nil, err
	}

	out := make([]json.RawMessage, len(docs))
	for i := range docs {
		var w window
		if !l.guarded[i] {
			w = windows[l.idPerDoc[i]]
		}
		slice := items[w.start : w.start+w.n]
		// Bare: HasMore/NextCursor ignored by marshalEdgeValue.
		out[i] = marshalEdgeValue(wrapItems(slice, env), w.hasMore, w.nextCursor, bare, env)
	}
	return out, nil
}

// resolvedLimit resolves the effective per-parent top-N for a to-many edge:
// bare → 0 (fetch-all); otherwise clamp(client :limit, 1, ceiling) where the
// ceiling is Edge.Limit (def when the edge declares none). The client value is
// the int coerced at plan time (validateArgs); anything else is ignored.
func resolvedLimit(child *PlanNode, def int) int {
	if child.Edge.Bare {
		return 0
	}
	ceiling := child.Edge.Limit
	if ceiling <= 0 {
		ceiling = def
	}
	n, ok := child.Args["limit"].(int)
	if !ok {
		return ceiling
	}
	return min(max(n, 1), ceiling)
}

// edgeQueryArgs returns the plan args MINUS the built-ins ("limit", "sort"),
// which are already resolved into EdgeQuery.Limit/Sort. nil when nothing remains.
func edgeQueryArgs(child *PlanNode) map[string]any {
	var out map[string]any
	for k, v := range child.Args {
		if k == "limit" || k == "sort" {
			continue
		}
		if out == nil {
			out = make(map[string]any, len(child.Args))
		}
		out[k] = v
	}
	return out
}

// indexRows runs the fetcher-contract check over the fetched rows,
// materializes the child level and returns id → serialized child bytes. An
// edge that fetched nothing yields an empty index without entering the child
// level at all.
func indexRows(l *edgeLoad, ctx *Ctx) (map[string]json.RawMessage, error) {
	child := l.child
	if len(l.union) == 0 {
		return map[string]json.RawMessage{}, nil
	}
	if ctx.Policies.FetcherContract == FetcherContractStrict {
		requested := make(map[string]bool, len(l.union))
		for _, id := range l.union {
			requested[id] = true
		}
		for _, row := range l.rows {
			if id := child.Resource.IDOf(row); !requested[id] {
				return nil, fmt.Errorf(
					"include: fetcher contract violated on edge %s: FetchIDs for %s returned row id %q that was not requested",
					child.Path, child.Resource.Name(), id)
			}
		}
	}
	serialized, err := Materialize(child, l.rows, ctx)
	if err != nil {
		return nil, err
	}
	idx := make(map[string]json.RawMessage, len(l.rows))
	for j, row := range l.rows {
		idx[child.Resource.IDOf(row)] = serialized[j]
	}
	return idx, nil
}

// marshalEnvelope builds `{"items":[...],"hasMore":bool}` from pre-serialized
// item bytes (byte-exact; items already JSON fragments), appending
// `,"nextCursor":"…"` ONLY when the fetcher set a non-empty cursor. The cursor
// is opaque: it is copied through as-is, merely JSON-string-quoted.
func marshalEnvelope(items []json.RawMessage, hasMore bool, nextCursor string) json.RawMessage {
	out := make([]byte, 0, 32+len(nextCursor)+jsonLen(items))
	out = append(out, `{"items":`...)
	out = appendJSONArray(out, items)
	out = append(out, `,"hasMore":`...)
	if hasMore {
		out = append(out, "true"...)
	} else {
		out = append(out, "false"...)
	}
	if nextCursor != "" {
		out = append(out, `,"nextCursor":`...)
		out = appendJSONString(out, nextCursor)
	}
	out = append(out, '}')
	return out
}

// wrapData wraps ONE node value (an object, or the literal null) as
// `{"<Key>":<raw>}` under env; the plain style returns raw untouched (no
// copy). An empty raw is treated as null. The key is inserted verbatim:
// graph.Compile guarantees it needs no JSON escaping.
func wrapData(raw json.RawMessage, env Envelope) json.RawMessage {
	if env.Plain() {
		return raw
	}
	if len(raw) == 0 {
		raw = nullRaw
	}
	out := make([]byte, 0, len(env.Key)+len(raw)+5)
	out = append(out, '{', '"')
	out = append(out, env.Key...)
	out = append(out, '"', ':')
	out = append(out, raw...)
	out = append(out, '}')
	return out
}

// wrapItems applies wrapData to every list element. The plain style returns
// the input slice itself.
func wrapItems(items []json.RawMessage, env Envelope) []json.RawMessage {
	if env.Plain() {
		return items
	}
	out := make([]json.RawMessage, len(items))
	for i, it := range items {
		out[i] = wrapData(it, env)
	}
	return out
}

// marshalEdgeValue builds a to-many edge VALUE from pre-serialized (already
// wrapped, if the style wraps) item bytes:
//
//   - plain:   `{"items":[…],"hasMore":b(,"nextCursor":"…")}`, or a flat
//     `[…]` when bare;
//   - wrapped: `{"<Key>":[…]}`, plus `,"<Pagination>":{"hasNextPage":b
//     (,"nextCursor":"…")}` ONLY when the edge is not bare AND env.Pagination
//     is set. A wrapped list is never null and never a bare array.
func marshalEdgeValue(items []json.RawMessage, hasMore bool, nextCursor string, bare bool, env Envelope) json.RawMessage {
	if env.Plain() {
		if bare {
			return marshalFlatArray(items)
		}
		return marshalEnvelope(items, hasMore, nextCursor)
	}
	out := make([]byte, 0, 48+len(env.Key)+len(env.Pagination)+len(nextCursor)+jsonLen(items))
	out = append(out, '{', '"')
	out = append(out, env.Key...)
	out = append(out, '"', ':')
	out = appendJSONArray(out, items)
	if !bare && env.Pagination != "" {
		out = append(out, ',', '"')
		out = append(out, env.Pagination...)
		out = append(out, `":{"hasNextPage":`...)
		if hasMore {
			out = append(out, "true"...)
		} else {
			out = append(out, "false"...)
		}
		if nextCursor != "" {
			out = append(out, `,"nextCursor":`...)
			out = appendJSONString(out, nextCursor)
		}
		out = append(out, '}')
	}
	out = append(out, '}')
	return out
}

// appendJSONString appends s as a JSON string literal (no HTML escaping — the
// cursor is opaque and must survive the round trip byte-for-byte).
func appendJSONString(dst []byte, s string) []byte {
	b, err := MarshalNoEscape(s)
	if err != nil {
		// A string never fails to marshal; degrade to the empty literal.
		return append(dst, `""`...)
	}
	return append(dst, b...)
}

// marshalFlatArray builds a bare `[...]` from pre-serialized item bytes (empty → `[]`).
func marshalFlatArray(items []json.RawMessage) json.RawMessage {
	out := make([]byte, 0, 2+jsonLen(items))
	return appendJSONArray(out, items)
}

// appendJSONArray appends `[i0,i1,...]` of raw JSON fragments onto dst.
func appendJSONArray(dst []byte, items []json.RawMessage) []byte {
	dst = append(dst, '[')
	for i, it := range items {
		if i > 0 {
			dst = append(dst, ',')
		}
		dst = append(dst, it...)
	}
	dst = append(dst, ']')
	return dst
}

// jsonLen sums the byte lengths of items (+ commas) for buffer pre-sizing.
func jsonLen(items []json.RawMessage) int {
	n := 0
	for _, it := range items {
		n += len(it) + 1
	}
	return n
}
