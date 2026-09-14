package include

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// plainRes implements Resource without the FetchConcurrencySource seam: the
// method set comes from the embedded interface, so nothing is promoted that
// FetchConcurrencyOf could find.
type plainRes struct{ Resource }

func TestFetchConcurrencyOf(t *testing.T) {
	declared := &toyRes{name: "Declared", fetchConcurrency: FetchConcurrencyParallel}
	if got := FetchConcurrencyOf(declared); got != FetchConcurrencyParallel {
		t.Errorf("declared = %v, want FetchConcurrencyParallel", got)
	}
	silent := &toyRes{name: "Silent"}
	if got := FetchConcurrencyOf(silent); got != FetchConcurrencyInherit {
		t.Errorf("undeclared = %v, want FetchConcurrencyInherit", got)
	}
	if got := FetchConcurrencyOf(&plainRes{}); got != FetchConcurrencyInherit {
		t.Errorf("non-source = %v, want FetchConcurrencyInherit", got)
	}
}

// runBothDrivers materializes plan over docs twice — once with the request
// silent (the sequential driver) and once with it asking for parallel — and
// returns the two byte sets. Both ctxs carry the same marshal so the only
// variable is the driver.
func runBothDrivers(t *testing.T, plan *PlanNode, docs []any, reg Registry) (seq, par []json.RawMessage) {
	t.Helper()
	seqOut, err := Materialize(plan, docs, byteCtx(reg))
	if err != nil {
		t.Fatalf("sequential: %v", err)
	}
	parCtx := byteCtx(reg)
	parCtx.Policies.FetchConcurrency = FetchConcurrencyParallel
	parOut, err := Materialize(plan, docs, parCtx)
	if err != nil {
		t.Fatalf("parallel: %v", err)
	}
	return seqOut, parOut
}

func assertSameBytes(t *testing.T, seq, par []json.RawMessage) {
	t.Helper()
	if len(seq) != len(par) {
		t.Fatalf("doc count: sequential %d, parallel %d", len(seq), len(par))
	}
	for i := range seq {
		if !bytes.Equal(seq[i], par[i]) {
			t.Errorf("doc %d differs:\n sequential %s\n parallel   %s", i, seq[i], par[i])
		}
	}
}

// fhmRow is a parent row carrying a forward-hasMany FK id list into toyB; the
// toy graph declares no such edge.
type fhmRow struct {
	id, name string
	bIDs     []string
}

// fhmRes mirrors toyA's scalar shape over fhmRow.
func fhmRes() *toyRes {
	return &toyRes{
		name:   "ToyA",
		slug:   "toyA",
		fields: []string{"id", "name"},
		idOf:   func(d any) string { return d.(fhmRow).id },
		serialize: func(d any, _ *Ctx) any {
			r := d.(fhmRow)
			return toyAWire{ID: r.id, Name: r.name}
		},
	}
}

func fhmEdge(target Resource, mods ...func(*Edge)) Edge {
	e := Edge{
		Target:      func() Resource { return target },
		Many:        true,
		Includable:  true,
		Limit:       2,
		ForeignKeys: func(a any) []string { return a.(fhmRow).bIDs },
	}
	for _, m := range mods {
		m(&e)
	}
	return e
}

func fixtureToOne(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	plan := rootWith(g.A, childNode("child", g.A.Edges()["child"], g.B))
	return plan, []any{
		toyARow{id: "a1", name: "Alpha", childFK: "b1"},
		toyARow{id: "a2", name: "Beta", childFK: "b2"},
	}, g.Reg
}

func fixtureToOneEmptyFK(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	plan := rootWith(g.A, childNode("child", g.A.Edges()["child"], g.B))
	return plan, []any{
		toyARow{id: "a1", name: "Alpha", childFK: ""},
		toyARow{id: "a2", name: "Beta", childFK: "zz"}, // dangling → null
	}, g.Reg
}

func fixtureForwardHasManyLimit(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	plan := rootWith(fhmRes(), childNode("bs", fhmEdge(g.B), g.B))
	// A deliberately non-DB fk order, over the limit: trimming, hasMore and the
	// per-parent reorder all run.
	return plan, []any{fhmRow{id: "a1", name: "Alpha", bIDs: []string{"b3", "b1", "b2"}}}, g.Reg
}

func fixtureForwardHasManyBare(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	bare := fhmEdge(g.B, func(e *Edge) { e.Bare = true; e.Limit = 0 })
	plan := rootWith(fhmRes(), childNode("bs", bare, g.B))
	return plan, []any{fhmRow{id: "a1", name: "Alpha", bIDs: []string{"b3", "b1"}}}, g.Reg
}

func fixtureReverse(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	plan := rootWith(g.A, childNode("kids", g.A.Edges()["kids"], g.B))
	return plan, []any{
		toyARow{id: "a1", name: "Alpha"},
		toyARow{id: "ghost", name: "Nobody"}, // no canned children → empty envelope
	}, g.Reg
}

func fixtureReverseBare(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	bare := Edge{Target: func() Resource { return g.B }, Many: true, Backref: "parentID", Includable: true, Bare: true}
	plan := rootWith(g.A, childNode("kids", bare, g.B))
	return plan, []any{toyARow{id: "a1", name: "Alpha"}}, g.Reg
}

func fixtureReverseCursor(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	reg := &stubParentsReg{result: map[string]ParentRows{
		"p1": {Rows: bRows("b1"), HasMore: true, NextCursor: "abc"},
		"p2": {Rows: bRows("b2"), HasMore: true}, // no cursor → key omitted
	}}
	plan := rootWith(g.A, childNode("kids", g.A.Edges()["kids"], g.B))
	return plan, []any{toyARow{id: "p1"}, toyARow{id: "p2"}}, reg
}

func fixtureTwoInArray(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	// Both children rewrite the SAME wire array, so the second one reads bytes
	// the first produced: their apply order is visible in the result.
	plan := rootWith(inArrRes(),
		childNode("attendees", inArrEdge(g.B), g.B),
		childNode("owners", inArrEdge(g.B, func(e *Edge) { e.SubField = "owner" }), g.B),
	)
	docs := []any{inArrRow{
		id:      "m1",
		arr:     json.RawMessage(`[{"role":"chair"},{"role":"guest"}]`),
		userIDs: []string{"b1", "b2"},
	}}
	return plan, docs, g.Reg
}

func fixtureComputed(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	edges := g.A.Edges()
	plan := rootWith(g.A,
		childNode("child", edges["child"], g.B),
		&PlanNode{Path: "stats", EdgeKey: "stats", Edge: &Edge{Computed: true, Includable: true}, Computed: true},
		childNode("kids", edges["kids"], g.B),
	)
	return plan, []any{toyARow{id: "a1", name: "Alpha", childFK: "b1"}}, g.Reg
}

func fixtureWrappedEnvelope(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	plan := rootWith(g.A, childNode("child", withEnv(g.A.Edges()["child"], Envelope{Key: "data"}), g.B))
	return plan, []any{
		toyARow{id: "a1", name: "Alpha", childFK: "b1"},
		toyARow{id: "a2", name: "Beta", childFK: ""},
	}, g.Reg
}

func fixtureWrappedPagination(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	plan := rootWith(g.A, childNode("kids", withEnv(g.A.Edges()["kids"], dataEnv), g.B))
	return plan, []any{toyARow{id: "a1", name: "Alpha"}}, g.Reg
}

func fixtureGuardPartial(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	only := func(_ *Ctx, doc any) bool { return doc.(toyARow).id == "a1" }
	child := g.A.Edges()["child"]
	child.Guard = only
	kids := g.A.Edges()["kids"]
	kids.Guard = only
	plan := rootWith(g.A,
		childNode("child", child, g.B),
		childNode("kids", kids, g.B),
	)
	return plan, []any{
		toyARow{id: "a1", name: "Alpha", childFK: "b1"},
		toyARow{id: "a2", name: "Beta", childFK: "b2"},
	}, g.Reg
}

func fixtureGuardAll(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	deny := func(*Ctx, any) bool { return false }
	child := g.A.Edges()["child"]
	child.Guard = deny
	kids := g.A.Edges()["kids"]
	kids.Guard = deny
	plan := rootWith(g.A,
		childNode("child", child, g.B),
		childNode("kids", kids, g.B),
	)
	return plan, []any{toyARow{id: "a1", name: "Alpha", childFK: "b1"}}, g.Reg
}

func fixtureDeep(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	edges := g.A.Edges()
	// a1 → self a2 → child b2: three levels, so the parallel driver recurses
	// after its group has joined at every one of them.
	plan := rootWith(g.A,
		childNode("self", edges["self"], g.A,
			childNode("child", edges["child"], g.B),
			childNode("kids", edges["kids"], g.B),
		),
		childNode("kids", edges["kids"], g.B),
	)
	return plan, []any{toyARow{id: "a1", name: "Alpha", childFK: "b1", selfFK: "a2"}}, g.Reg
}

func fixtureEmptyRoot(*testing.T) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	plan := rootWith(g.A,
		childNode("child", g.A.Edges()["child"], g.B),
		childNode("kids", g.A.Edges()["kids"], g.B),
	)
	return plan, []any{}, g.Reg
}

// The mode's headline contract: the same plan over the same data yields the
// same bytes whichever driver ran it. Every shape the engine can emit is
// listed, because a divergence would show up in exactly one of them.
func TestDriverEquivalence(t *testing.T) {
	cases := []struct {
		name  string
		build func(t *testing.T) (*PlanNode, []any, Registry)
	}{
		{"to-one", fixtureToOne},
		{"to-one null fk", fixtureToOneEmptyFK},
		{"forward-hasMany trimmed", fixtureForwardHasManyLimit},
		{"forward-hasMany bare", fixtureForwardHasManyBare},
		{"reverse enveloped", fixtureReverse},
		{"reverse bare", fixtureReverseBare},
		{"reverse with nextCursor", fixtureReverseCursor},
		{"two in-array children", fixtureTwoInArray},
		{"computed child", fixtureComputed},
		{"wrapped envelope", fixtureWrappedEnvelope},
		{"wrapped envelope with pagination", fixtureWrappedPagination},
		{"guard rejects some parents", fixtureGuardPartial},
		{"guard rejects every parent", fixtureGuardAll},
		{"three levels deep", fixtureDeep},
		{"empty root doc set", fixtureEmptyRoot},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan, docs, reg := tc.build(t)
			seq, par := runBothDrivers(t, plan, docs, reg)
			assertSameBytes(t, seq, par)
		})
	}
}

// TestDriverEquivalence would pass on two empty results, so the sequential
// side is pinned against the bytes the engine's own shape tests expect.
func TestDriverEquivalence_SequentialSideIsTheKnownShape(t *testing.T) {
	plan, docs, reg := fixtureDeep(t)
	seq, par := runBothDrivers(t, plan, docs, reg)
	want := `{"id":"a1","name":"Alpha","self":{"id":"a2","name":"Beta",` +
		`"child":{"id":"b2","label":"L2"},"kids":{"items":[],"hasMore":false}},` +
		`"kids":{"items":[{"id":"b1","label":"L1"},{"id":"b2","label":"L2"}],"hasMore":true}}`
	if string(seq[0]) != want {
		t.Errorf("sequential =\n  %s\nwant\n  %s", seq[0], want)
	}
	assertSameBytes(t, seq, par)
}

func TestLevelConcurrency_VetoTable(t *testing.T) {
	cases := []struct {
		node, req FetchConcurrencyPolicy
		parallel  bool
	}{
		{FetchConcurrencyInherit, FetchConcurrencyInherit, false},
		{FetchConcurrencyInherit, FetchConcurrencySequential, false},
		{FetchConcurrencyInherit, FetchConcurrencyParallel, true},
		{FetchConcurrencySequential, FetchConcurrencyInherit, false},
		{FetchConcurrencySequential, FetchConcurrencySequential, false},
		{FetchConcurrencySequential, FetchConcurrencyParallel, false},
		{FetchConcurrencyParallel, FetchConcurrencyInherit, true},
		{FetchConcurrencyParallel, FetchConcurrencySequential, false},
		{FetchConcurrencyParallel, FetchConcurrencyParallel, true},
	}
	for _, tc := range cases {
		plan := &PlanNode{Resource: &toyRes{name: "N", fetchConcurrency: tc.node}}
		ctx := &Ctx{Policies: Policies{FetchConcurrency: tc.req}}
		got := levelConcurrency(plan, ctx) > 1
		if got != tc.parallel {
			t.Errorf("node=%v req=%v → parallel=%v, want %v", tc.node, tc.req, got, tc.parallel)
		}
	}
}

// A node that declares nothing at all leaves the request policy as the whole
// decision.
func TestLevelConcurrency_NonSourceInheritsRequest(t *testing.T) {
	plan := &PlanNode{Resource: &plainRes{}}
	for _, tc := range []struct {
		req      FetchConcurrencyPolicy
		parallel bool
	}{
		{FetchConcurrencyInherit, false},
		{FetchConcurrencySequential, false},
		{FetchConcurrencyParallel, true},
	} {
		ctx := &Ctx{Policies: Policies{FetchConcurrency: tc.req}}
		if got := levelConcurrency(plan, ctx) > 1; got != tc.parallel {
			t.Errorf("req=%v → parallel=%v, want %v", tc.req, got, tc.parallel)
		}
	}
}

func TestLevelConcurrency_Ceiling(t *testing.T) {
	plan := &PlanNode{Resource: &toyRes{name: "N", fetchConcurrency: FetchConcurrencyParallel}}
	for _, tc := range []struct{ max, want int }{{0, 8}, {1, 1}, {2, 2}, {5, 5}} {
		ctx := &Ctx{Policies: Policies{MaxConcurrentEdgeFetches: tc.max}}
		if got := levelConcurrency(plan, ctx); got != tc.want {
			t.Errorf("MaxConcurrentEdgeFetches %d → %d, want %d", tc.max, got, tc.want)
		}
	}
}

// An edge whose parents are ALL guarded out reaches no fetcher, so a registry
// with nothing registered is not a wiring error under either driver.
func TestGuardedOutEdgeNeedsNoFetcher_BothDrivers(t *testing.T) {
	g := buildToyGraph()
	deny := func(*Ctx, any) bool { return false }
	child := g.A.Edges()["child"]
	child.Guard = deny
	plan := rootWith(g.A, childNode("child", child, g.B))
	docs := []any{toyARow{id: "a1", name: "Alpha", childFK: "b1"}}

	seq, par := runBothDrivers(t, plan, docs, emptyReg{})
	want := `{"id":"a1","name":"Alpha","child":null}`
	if string(seq[0]) != want {
		t.Errorf("sequential = %s, want %s", seq[0], want)
	}
	assertSameBytes(t, seq, par)
}

// callLog records the engine's observable callbacks. The parallel driver runs
// fetches off the level goroutine, so the log needs its own lock.
type callLog struct {
	mu sync.Mutex
	ev []string
}

func (c *callLog) add(s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ev = append(c.ev, s)
}

func (c *callLog) events() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.ev...)
}

// logReg records which batch fetch actually ran, at the moment it runs.
type logReg struct {
	inner Registry
	log   *callLog
}

var _ Registry = (*logReg)(nil)

func (r *logReg) FetchByEdge(p Resource, k string) (FetchByParents, bool) {
	return r.inner.FetchByEdge(p, k)
}

func (r *logReg) FetchByIDs(res Resource) (FetchByIDs, bool) {
	inner, ok := r.inner.FetchByIDs(res)
	if !ok {
		return nil, false
	}
	name := res.Name()
	return func(c *Ctx, ids []string) ([]any, error) {
		r.log.add("fetchIDs:" + name)
		return inner(c, ids)
	}, true
}

func (r *logReg) FetchByParents(res Resource) (FetchByParents, bool) {
	inner, ok := r.inner.FetchByParents(res)
	if !ok {
		return nil, false
	}
	name := res.Name()
	return func(c *Ctx, ids []string, q EdgeQuery) (map[string]ParentRows, error) {
		r.log.add("fetchParents:" + name)
		return inner(c, ids, q)
	}, true
}

// buildLoggedPlan wires a two-child level whose Guard, fetch and Enrich calls
// all land in log, with every node declaring node.
func buildLoggedPlan(node FetchConcurrencyPolicy, log *callLog) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	g.A.fetchConcurrency, g.B.fetchConcurrency = node, node
	g.A.enrich = func([]any, *Ctx) error { log.add("enrich:ToyA"); return nil }
	g.B.enrich = func([]any, *Ctx) error { log.add("enrich:ToyB"); return nil }

	child := g.A.Edges()["child"]
	child.Guard = func(*Ctx, any) bool { log.add("guard:child"); return true }
	kids := g.A.Edges()["kids"]
	kids.Guard = func(*Ctx, any) bool { log.add("guard:kids"); return true }

	plan := rootWith(g.A,
		childNode("child", child, g.B),
		childNode("kids", kids, g.B),
	)
	return plan, []any{toyARow{id: "a1", name: "Alpha", childFK: "b1"}}, &logReg{inner: g.Reg, log: log}
}

// A request-side or ceiling veto must restore the interleaving exactly: the
// recorded call sequence of a level whose nodes all ask for parallel is the
// one a level that asks for nothing produces.
func TestForcedSequential_CallSequenceUnchanged(t *testing.T) {
	record := func(node FetchConcurrencyPolicy, pol Policies) []string {
		log := &callLog{}
		plan, docs, reg := buildLoggedPlan(node, log)
		ctx := byteCtx(reg)
		ctx.Policies = pol
		if _, err := Materialize(plan, docs, ctx); err != nil {
			t.Fatalf("Materialize: %v", err)
		}
		return log.events()
	}

	silent := record(FetchConcurrencyInherit, Policies{})
	for _, tc := range []struct {
		name string
		pol  Policies
	}{
		{"request forced sequential", Policies{FetchConcurrency: FetchConcurrencySequential}},
		{"ceiling of one", Policies{MaxConcurrentEdgeFetches: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := record(FetchConcurrencyParallel, tc.pol); !slices.Equal(got, silent) {
				t.Errorf("sequence =\n  %v\nwant\n  %v", got, silent)
			}
		})
	}

	// The two sequences above are only meaningful if the parallel driver
	// produces a different one: it prepares every child (running both Guards)
	// before either fetch.
	par := record(FetchConcurrencyParallel, Policies{})
	if slices.Index(par, "guard:kids") > slices.Index(par, "fetchIDs:ToyB") {
		t.Errorf("parallel sequence should prepare both edges before fetching: %v", par)
	}
	if slices.Equal(par, silent) {
		t.Errorf("parallel and sequential sequences are identical (%v); the veto test proves nothing", par)
	}
}

// boomReg answers FetchByIDs only for the resources named in errs, and always
// with the error — so an unnamed target is a wiring (prepare) fault instead.
type boomReg struct{ errs map[string]error }

var _ Registry = boomReg{}

func (r boomReg) FetchByIDs(res Resource) (FetchByIDs, bool) {
	err, ok := r.errs[res.Name()]
	if !ok {
		return nil, false
	}
	return func(*Ctx, []string) ([]any, error) { return nil, err }, true
}

func (r boomReg) FetchByParents(Resource) (FetchByParents, bool)      { return nil, false }
func (r boomReg) FetchByEdge(Resource, string) (FetchByParents, bool) { return nil, false }

// boomRes is a leaf target that only ever has to be named in an error.
func boomRes(name string) *toyRes {
	return &toyRes{
		name:      name,
		slug:      name,
		fields:    []string{"id", "label"},
		idOf:      func(d any) string { return d.(toyBRow).id },
		serialize: func(d any, _ *Ctx) any { r := d.(toyBRow); return toyBWire{ID: r.id, Label: r.label} },
	}
}

var (
	errBoomFirst  = errors.New("boom-first")
	errBoomSecond = errors.New("boom-second")
)

// Apply order decides which of several failures the request fails with, and
// the parallel driver — which has both errors in hand at once — must pick the
// same one.
func TestErrorOrder_BothDrivers(t *testing.T) {
	both := func(t *testing.T, plan *PlanNode, docs []any, reg Registry, want error) {
		t.Helper()
		for _, tc := range []struct {
			name string
			pol  Policies
		}{
			{"sequential", Policies{}},
			{"parallel", Policies{FetchConcurrency: FetchConcurrencyParallel}},
		} {
			ctx := byteCtx(reg)
			ctx.Policies = tc.pol
			_, err := Materialize(plan, docs, ctx)
			if !errors.Is(err, want) {
				t.Errorf("%s: err = %v, want %v", tc.name, err, want)
			}
		}
	}

	t.Run("first keyed sibling wins", func(t *testing.T) {
		g := buildToyGraph()
		first, second := boomRes("First"), boomRes("Second")
		toOne := func(target Resource) Edge {
			return Edge{Target: func() Resource { return target }, Includable: true,
				ForeignKey: func(a any) string { return a.(toyARow).childFK }}
		}
		plan := rootWith(g.A,
			childNode("one", toOne(first), first),
			childNode("two", toOne(second), second),
		)
		reg := boomReg{errs: map[string]error{"First": errBoomFirst, "Second": errBoomSecond}}
		both(t, plan, []any{toyARow{id: "a1", childFK: "b1"}}, reg, errBoomFirst)
	})

	t.Run("in-array beats a later-declared keyed child", func(t *testing.T) {
		arr, keyed := boomRes("First"), boomRes("Second")
		// The keyed child is FIRST in plan order; in-array children still apply
		// before it, so its error is the one that never surfaces.
		plan := rootWith(inArrRes(),
			childNode("owner", Edge{Target: func() Resource { return keyed }, Includable: true,
				ForeignKey: func(any) string { return "k1" }}, keyed),
			childNode("attendees", inArrEdge(arr), arr),
		)
		docs := []any{inArrRow{id: "m1", arr: json.RawMessage(`[{"role":"chair"}]`), userIDs: []string{"u1"}}}
		reg := boomReg{errs: map[string]error{"First": errBoomFirst, "Second": errBoomSecond}}
		both(t, plan, docs, reg, errBoomFirst)
	})

	t.Run("in-array fetch error beats a keyed wiring error", func(t *testing.T) {
		arr, keyed := boomRes("First"), boomRes("Unregistered")
		plan := rootWith(inArrRes(),
			childNode("owner", Edge{Target: func() Resource { return keyed }, Includable: true,
				ForeignKey: func(any) string { return "k1" }}, keyed),
			childNode("attendees", inArrEdge(arr), arr),
		)
		docs := []any{inArrRow{id: "m1", arr: json.RawMessage(`[{"role":"chair"}]`), userIDs: []string{"u1"}}}
		// "Unregistered" has no fetcher, so its load carries a prepare error the
		// parallel driver holds alongside the in-array fetch error.
		reg := boomReg{errs: map[string]error{"First": errBoomFirst}}
		both(t, plan, docs, reg, errBoomFirst)

		ctx := byteCtx(reg)
		ctx.Policies.FetchConcurrency = FetchConcurrencyParallel
		if _, err := Materialize(plan, docs, ctx); strings.Contains(err.Error(), "Unregistered") {
			t.Errorf("the keyed wiring error surfaced instead: %v", err)
		}
	})
}

// The budget trips on row counts, which both drivers accumulate on the level
// goroutine; the failure must be the same structured error either way.
func TestBudgetExceeded_BothDrivers(t *testing.T) {
	build := func() (*PlanNode, []any, Registry) {
		g := buildToyGraph()
		reg := newFakeReg()
		reg.putChildren(g.B, "a1", []any{toyBRow{id: "b1", parentID: "a1"}, toyBRow{id: "b2", parentID: "a1"}})
		root := rootWith(g.A, childNode("kids", g.A.Edges()["kids"], g.B))
		root.MaxRows = 2
		return root, []any{toyARow{id: "a1"}}, reg
	}

	fail := func(pol Policies) (*Error, int) {
		plan, docs, reg := build()
		ctx := byteCtx(reg)
		ctx.Policies = pol
		_, err := Materialize(plan, docs, ctx)
		var e *Error
		if !errors.As(err, &e) {
			t.Fatalf("err = %v, want an *Error", err)
		}
		return e, ctx.Rows()
	}

	seqErr, seqRows := fail(Policies{})
	parErr, parRows := fail(Policies{FetchConcurrency: FetchConcurrencyParallel})
	if seqErr.Code != INCLUDE_BUDGET_EXCEEDED || parErr.Code != INCLUDE_BUDGET_EXCEEDED {
		t.Fatalf("codes = %v / %v, want INCLUDE_BUDGET_EXCEEDED", seqErr.Code, parErr.Code)
	}
	if seqErr.Path != parErr.Path {
		t.Errorf("Path = %q (sequential) vs %q (parallel)", seqErr.Path, parErr.Path)
	}
	if seqRows != parRows {
		t.Errorf("Rows() = %d (sequential) vs %d (parallel)", seqRows, parRows)
	}
}

// gauge counts fetches in flight and remembers the peak. It is the only way
// the tests can see concurrency: the engine exposes no counter.
type gauge struct {
	inFlight, peak atomic.Int64
	// arrived/open are a one-shot counting barrier: a fetch that returned
	// before its siblings started would make overlap invisible.
	arrived atomic.Int64
	want    int64
	wait    time.Duration
	open    chan struct{}
}

// newGauge arms a barrier for want concurrent fetches, released after wait even
// if they never all arrive — a hung test says less than a weaker assertion.
func newGauge(want int, wait time.Duration) *gauge {
	return &gauge{want: int64(want), wait: wait, open: make(chan struct{})}
}

func (g *gauge) enter() {
	v := g.inFlight.Add(1)
	for {
		p := g.peak.Load()
		if v <= p || g.peak.CompareAndSwap(p, v) {
			break
		}
	}
}

func (g *gauge) leave() { g.inFlight.Add(-1) }

// hold is the body of a gauge-backed fetcher: count in, park on the barrier,
// count out.
func (g *gauge) hold() {
	g.enter()
	defer g.leave()
	if g.want <= 0 {
		return
	}
	// Only the want-th arrival closes; later rounds find the barrier open.
	if g.arrived.Add(1) == g.want {
		close(g.open)
	}
	select {
	case <-g.open:
	case <-time.After(g.wait):
	}
}

// fnReg answers FetchByIDs from a name → fetcher map and nothing else: the
// concurrency fixtures need one instrumented fetcher per target, not canned
// rows.
type fnReg struct{ byIDs map[string]FetchByIDs }

var _ Registry = (*fnReg)(nil)

func (r *fnReg) FetchByIDs(res Resource) (FetchByIDs, bool) {
	f, ok := r.byIDs[res.Name()]
	return f, ok
}

func (r *fnReg) FetchByParents(Resource) (FetchByParents, bool)      { return nil, false }
func (r *fnReg) FetchByEdge(Resource, string) (FetchByParents, bool) { return nil, false }

// leafRows answers a FetchByIDs call with one row per requested id.
func leafRows(ids []string) []any {
	rows := make([]any, len(ids))
	for i, id := range ids {
		rows[i] = toyBRow{id: id, label: "L"}
	}
	return rows
}

// toOneTo is the plain forward to-one edge every concurrency fixture uses:
// each sibling reads the same FK off the parent, so the loads differ only in
// their target (and therefore in their fetcher).
func toOneTo(target Resource) Edge {
	return Edge{
		Target:     func() Resource { return target },
		Includable: true,
		ForeignKey: func(a any) string { return a.(toyARow).childFK },
	}
}

// siblingFixture builds one level of n to-one edges onto n distinct leaf
// targets over a single root doc: n independent loads, fetcher i from fetch.
func siblingFixture(n int, fetch func(i int) FetchByIDs) (*PlanNode, []any, Registry) {
	g := buildToyGraph()
	reg := &fnReg{byIDs: make(map[string]FetchByIDs, n)}
	kids := make([]*PlanNode, n)
	for i := range n {
		target := boomRes(fmt.Sprintf("Leaf%d", i))
		reg.byIDs[target.Name()] = fetch(i)
		kids[i] = childNode(fmt.Sprintf("e%d", i), toOneTo(target), target)
	}
	return rootWith(g.A, kids...), []any{toyARow{id: "a1", name: "Alpha", childFK: "b1"}}, reg
}

func parallelCtx(reg Registry, max int) *Ctx {
	ctx := byteCtx(reg)
	ctx.Policies = Policies{FetchConcurrency: FetchConcurrencyParallel, MaxConcurrentEdgeFetches: max}
	return ctx
}

// The ceiling is a hard bound on fetches in flight, not a hint: eight ready
// loads still overlap at most two at a time.
func TestParallel_CeilingBoundsFetchesInFlight(t *testing.T) {
	g := newGauge(2, 50*time.Millisecond)
	plan, docs, reg := siblingFixture(8, func(int) FetchByIDs {
		return func(_ *Ctx, ids []string) ([]any, error) {
			g.hold()
			return leafRows(ids), nil
		}
	})
	if _, err := Materialize(plan, docs, parallelCtx(reg, 2)); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if peak := g.peak.Load(); peak > 2 {
		t.Errorf("peak in flight = %d, want <= 2 (the ceiling)", peak)
	}
	if left := g.inFlight.Load(); left != 0 {
		t.Errorf("in flight after Materialize = %d, want 0", left)
	}
}

// Under the default ceiling a level of eight edges takes ONE round: the eighth
// fetch starts before the first returns, which is what the barrier of eight
// can only report if all eight overlapped.
func TestParallel_LevelCompletesInOneRound(t *testing.T) {
	g := newGauge(8, 5*time.Second)
	plan, docs, reg := siblingFixture(8, func(int) FetchByIDs {
		return func(_ *Ctx, ids []string) ([]any, error) {
			g.hold()
			return leafRows(ids), nil
		}
	})
	if _, err := Materialize(plan, docs, parallelCtx(reg, 0)); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if peak := g.peak.Load(); peak != 8 {
		t.Errorf("peak in flight = %d, want 8 (one round under the default ceiling)", peak)
	}
}

// parallelNode is a gauge-backed node of the deep fixture: it declares parallel
// loading and registers its own fetcher.
func parallelNode(name string, g *gauge, reg *fnReg) *toyRes {
	reg.byIDs[name] = func(_ *Ctx, ids []string) ([]any, error) {
		g.hold()
		return leafRows(ids), nil
	}
	return &toyRes{
		name:             name,
		slug:             name,
		fields:           []string{"id", "label"},
		fetchConcurrency: FetchConcurrencyParallel,
		idOf:             func(d any) string { return d.(toyBRow).id },
		serialize:        func(d any, _ *Ctx) any { r := d.(toyBRow); return toyBWire{ID: r.id, Label: r.label} },
	}
}

// deepParallelFixture builds a plan of the given depth where every node has
// arity to-one children and declares parallel loading; all fetchers share g.
func deepParallelFixture(g *gauge, depth, arity int) (*PlanNode, []any, Registry) {
	reg := &fnReg{byIDs: map[string]FetchByIDs{}}
	n := 0
	var kidsOf func(level int) []*PlanNode
	kidsOf = func(level int) []*PlanNode {
		if level >= depth {
			return nil
		}
		kids := make([]*PlanNode, arity)
		for i := range arity {
			n++
			res := parallelNode(fmt.Sprintf("N%d", n), g, reg)
			key := fmt.Sprintf("e%d_%d", level, i)
			// Every level re-reads the parent's own id as the FK, so the tree
			// is bounded by the plan alone.
			e := Edge{Target: func() Resource { return res }, Includable: true,
				ForeignKey: func(d any) string { return d.(toyBRow).id }}
			kids[i] = childNode(key, e, res, kidsOf(level+1)...)
		}
		return kids
	}
	root := parallelNode("Root", g, reg)
	return rootWith(root, kidsOf(1)...), []any{toyBRow{id: "r1", label: "L"}}, reg
}

// Recursion lives in apply, which runs after the group has joined, so exactly
// one level's group is ever in flight. On a plan whose every level is parallel
// the peak therefore stays at the ceiling instead of multiplying with depth.
func TestParallel_OneGroupInFlight(t *testing.T) {
	g := newGauge(4, 5*time.Second)
	// Three levels, 4 edges each: 20 fetches, every node parallel.
	plan, docs, reg := deepParallelFixture(g, 3, 4)

	if _, err := Materialize(plan, docs, parallelCtx(reg, 4)); err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if peak := g.peak.Load(); peak > 4 {
		t.Errorf("peak in flight = %d, want <= 4 (the ceiling, whatever the depth)", peak)
	}
	if peak := g.peak.Load(); peak < 2 {
		t.Errorf("peak in flight = %d: nothing overlapped, the bound above proves nothing", peak)
	}
	if left := g.inFlight.Load(); left != 0 {
		t.Errorf("in flight after Materialize = %d, want 0", left)
	}
}

// A context already cancelled at level entry never reaches a driver: the error
// carries the level wrapper both drivers share.
func TestParallel_CancelledBeforeLevel(t *testing.T) {
	var called atomic.Int64
	plan, docs, reg := siblingFixture(4, func(int) FetchByIDs {
		return func(_ *Ctx, ids []string) ([]any, error) {
			called.Add(1)
			return leafRows(ids), nil
		}
	})
	c, cancel := context.WithCancel(context.Background())
	cancel()
	ctx := parallelCtx(reg, 2)
	ctx.Context = c

	_, err := Materialize(plan, docs, ctx)
	if err == nil || !strings.Contains(err.Error(), "include: materialize") {
		t.Fatalf("err = %v, want the level-entry wrapper", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want it to wrap context.Canceled", err)
	}
	if n := called.Load(); n != 0 {
		t.Errorf("%d fetchers ran, want 0", n)
	}
}

// A cancellation that lands while the group runs stops the loads no worker has
// claimed yet; the request fails with the context error.
func TestParallel_CancelledMidGroup(t *testing.T) {
	c, cancel := context.WithCancel(context.Background())
	defer cancel()
	cancelled := make(chan struct{})
	var called [4]atomic.Int64

	plan, docs, reg := siblingFixture(4, func(i int) FetchByIDs {
		return func(_ *Ctx, ids []string) ([]any, error) {
			called[i].Add(1)
			switch i {
			case 0:
				cancel()
				close(cancelled)
			case 1:
				// Hold the second worker inside its own load until the
				// cancellation has happened, so the later loads are claimed
				// after it whatever the scheduler does.
				select {
				case <-cancelled:
				case <-timeAfter():
				}
			}
			return leafRows(ids), nil
		}
	})
	ctx := parallelCtx(reg, 2)
	ctx.Context = c

	_, err := Materialize(plan, docs, ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	// With two workers pinned to loads 0 and 1, the last two loads are claimed
	// only after the cancel, and runLoads must not call their fetchers.
	for i := 2; i < 4; i++ {
		if n := called[i].Load(); n != 0 {
			t.Errorf("fetcher %d ran %d times after cancellation, want 0", i, n)
		}
	}
}

// A load no worker started records the RAW context error: the level wrapper
// belongs to the entry check alone. Cancelling from the last edge's Guard —
// prepare runs on the level goroutine, before any fetch — makes every load
// unstarted, so the first one in apply order carries that raw error.
func TestParallel_UnstartedLoadCarriesRawContextError(t *testing.T) {
	c, cancel := context.WithCancel(context.Background())
	defer cancel()
	var called atomic.Int64

	plan, docs, reg := siblingFixture(4, func(int) FetchByIDs {
		return func(_ *Ctx, ids []string) ([]any, error) {
			called.Add(1)
			return leafRows(ids), nil
		}
	})
	last := plan.Children[len(plan.Children)-1]
	last.Edge.Guard = func(*Ctx, any) bool { cancel(); return true }
	ctx := parallelCtx(reg, 2)
	ctx.Context = c

	_, err := Materialize(plan, docs, ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if strings.Contains(err.Error(), "include: materialize") {
		t.Errorf("err = %v, want the raw context error without the level wrapper", err)
	}
	if n := called.Load(); n != 0 {
		t.Errorf("%d fetchers ran, want 0", n)
	}
}

var (
	errPanicFirst  = errors.New("panic-first")
	errPanicSecond = errors.New("panic-second")
)

// A fetcher panic reaches the caller's goroutine exactly as it does under the
// sequential driver — and, when several siblings panic at once, it is the one
// apply order would have hit first.
func TestParallel_FetcherPanicParity(t *testing.T) {
	t.Run("earliest sibling in apply order wins", func(t *testing.T) {
		g := newGauge(4, 5*time.Second)
		plan, docs, reg := siblingFixture(4, func(i int) FetchByIDs {
			return func(_ *Ctx, ids []string) ([]any, error) {
				g.hold()
				switch i {
				case 1:
					panic(errPanicFirst)
				case 3:
					panic(errPanicSecond)
				}
				return leafRows(ids), nil
			}
		})
		ctx := parallelCtx(reg, 4)

		func() {
			defer func() {
				if p := recover(); p != errPanicFirst {
					t.Errorf("recovered %v, want %v", p, errPanicFirst)
				}
			}()
			_, _ = Materialize(plan, docs, ctx)
			t.Errorf("Materialize returned; want the fetcher panic")
		}()
		// The re-panic happens after wg.Wait, so every worker has joined.
		if left := g.inFlight.Load(); left != 0 {
			t.Errorf("in flight after the panic = %d, want 0", left)
		}
	})

	t.Run("group of one re-raises from the inline path", func(t *testing.T) {
		plan, docs, reg := siblingFixture(1, func(int) FetchByIDs {
			return func(*Ctx, []string) ([]any, error) { panic(errPanicFirst) }
		})
		ctx := parallelCtx(reg, 4)

		defer func() {
			if p := recover(); p != errPanicFirst {
				t.Errorf("recovered %v, want %v", p, errPanicFirst)
			}
		}()
		_, _ = Materialize(plan, docs, ctx)
		t.Errorf("Materialize returned; want the fetcher panic")
	})

	// A later sibling's fetch panic must not jump the queue: the sequential
	// driver stops at the earlier sibling's ordinary error and never reaches
	// the panicking one, so the parallel driver must surface that same error
	// in apply order rather than re-raising the later panic.
	t.Run("earlier sibling error beats a later sibling panic", func(t *testing.T) {
		boom := errors.New("fetch failed")
		g := newGauge(4, 5*time.Second)
		plan, docs, reg := siblingFixture(4, func(i int) FetchByIDs {
			return func(_ *Ctx, ids []string) ([]any, error) {
				g.hold()
				switch i {
				case 1:
					return nil, boom
				case 3:
					panic(errPanicSecond)
				}
				return leafRows(ids), nil
			}
		})
		ctx := parallelCtx(reg, 4)

		var err error
		func() {
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("Materialize panicked with %v; want it to return %v", p, boom)
				}
			}()
			_, err = Materialize(plan, docs, ctx)
		}()
		if !errors.Is(err, boom) {
			t.Errorf("err = %v, want %v (earlier error beats the later panic)", err, boom)
		}
		if left := g.inFlight.Load(); left != 0 {
			t.Errorf("in flight after the failure = %d, want 0", left)
		}
	})
}

// ptrRes is a leaf over *toyBRow whose Enrich WRITES to the rows it is handed.
func ptrRes(name string) *toyRes {
	return &toyRes{
		name:      name,
		slug:      name,
		fields:    []string{"id", "label"},
		idOf:      func(d any) string { return d.(*toyBRow).id },
		serialize: func(d any, _ *Ctx) any { r := d.(*toyBRow); return toyBWire{ID: r.id, Label: r.label} },
		enrich: func(docs []any, _ *Ctx) error {
			for _, d := range docs {
				d.(*toyBRow).label = "enriched"
			}
			return nil
		},
	}
}

// Two sibling edges may hand back the SAME row pointers — a shared row cache
// behind both fetchers. Enrich mutates them, and it runs in apply, on the
// level goroutine, after the group has joined: under -race this is the witness
// that no write races a concurrent fetch.
func TestParallel_SharedRowPointersAreRaceFree(t *testing.T) {
	shared := []any{&toyBRow{id: "b1", label: "L1"}}
	siblingStarted := make(chan struct{})
	firstReturning := make(chan struct{})
	siblingFinished := make(chan struct{})
	enrichStarted := make(chan struct{}, 2)
	enrichCalls := 0
	reg := &fnReg{byIDs: map[string]FetchByIDs{}}
	kids := make([]*PlanNode, 2)
	for i := range 2 {
		target := ptrRes(fmt.Sprintf("Ptr%d", i))
		enrich := target.enrich
		target.enrich = func(docs []any, ctx *Ctx) error {
			select {
			case <-siblingFinished:
			default:
				t.Error("Enrich began while a sibling fetch was still active")
			}
			enrichCalls++
			enrichStarted <- struct{}{}
			return enrich(docs, ctx)
		}
		reg.byIDs[target.Name()] = func(*Ctx, []string) ([]any, error) {
			if i == 0 {
				<-siblingStarted
				defer close(firstReturning)
			} else {
				close(siblingStarted)
				<-firstReturning
				// Keep this fetch active after the first can return, giving
				// premature application a chance to reach Enrich.
				select {
				case <-enrichStarted:
					t.Error("Enrich did not wait for the sibling fetch")
				case <-time.After(50 * time.Millisecond):
				}
				defer close(siblingFinished)
			}
			// Read the field Enrich writes, not just the slice of pointers.
			if got := shared[0].(*toyBRow).label; got != "L1" {
				t.Errorf("label during fetch = %q, want L1", got)
			}
			return slices.Clone(shared), nil
		}
		kids[i] = childNode(fmt.Sprintf("p%d", i), toOneTo(target), target)
	}
	plan := rootWith(buildToyGraph().A, kids...)
	docs := []any{toyARow{id: "a1", name: "Alpha", childFK: "b1"}}

	out, err := Materialize(plan, docs, parallelCtx(reg, 2))
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if enrichCalls != 2 {
		t.Errorf("Enrich calls = %d, want 2", enrichCalls)
	}
	want := `{"id":"a1","name":"Alpha","p0":{"id":"b1","label":"enriched"},"p1":{"id":"b1","label":"enriched"}}`
	if string(out[0]) != want {
		t.Errorf("doc =\n  %s\nwant\n  %s", out[0], want)
	}
}

// ghostParentsReg answers every reverse fetch with rows keyed under a parent id
// that was never requested; forward fetches go to the inner fakeReg so a
// sibling edge on the same level can load without violating anything.
type ghostParentsReg struct{ inner *fakeReg }

var _ Registry = (*ghostParentsReg)(nil)

func (r *ghostParentsReg) FetchByIDs(res Resource) (FetchByIDs, bool) {
	return r.inner.FetchByIDs(res)
}

func (r *ghostParentsReg) FetchByEdge(p Resource, k string) (FetchByParents, bool) {
	return r.inner.FetchByEdge(p, k)
}

func (r *ghostParentsReg) FetchByParents(Resource) (FetchByParents, bool) {
	return func(*Ctx, []string, EdgeQuery) (map[string]ParentRows, error) {
		return map[string]ParentRows{"ghost": {Rows: []any{toyBRow{id: "b9"}}}}, nil
	}, true
}

// A FetcherContractStrict violation is the same failure whichever driver ran
// the level: both plans carry two edges, so the parallel run goes through the
// worker pool rather than the single-load inline path.
func TestFetcherContract_SameMessageBothDrivers(t *testing.T) {
	both := func(t *testing.T, plan *PlanNode, docs []any, reg Registry) {
		t.Helper()
		run := func(pol Policies) string {
			ctx := byteCtx(reg)
			ctx.Policies = pol
			_, err := Materialize(plan, docs, ctx)
			if err == nil {
				t.Fatalf("%+v: want a contract violation, got nil", pol)
			}
			return err.Error()
		}
		seq := run(Policies{FetcherContract: FetcherContractStrict})
		par := run(Policies{FetcherContract: FetcherContractStrict, FetchConcurrency: FetchConcurrencyParallel})
		if seq != par {
			t.Errorf("message differs:\n sequential %q\n parallel   %q", seq, par)
		}
	}

	t.Run("forward unrequested row", func(t *testing.T) {
		g := buildToyGraph()
		reg := &extraRowsReg{inner: newFakeReg(), extra: toyBRow{id: "stowaway"}}
		reg.inner.putByID(g.B, "b1", toyBRow{id: "b1"})
		// "kids" has no children registered, so it fetches cleanly and only the
		// forward edge violates.
		plan := rootWith(g.A,
			childNode("child", g.A.Edges()["child"], g.B),
			childNode("kids", g.A.Edges()["kids"], g.B),
		)
		both(t, plan, []any{toyARow{id: "a1", childFK: "b1"}}, reg)
	})

	t.Run("reverse unrequested parent", func(t *testing.T) {
		g := buildToyGraph()
		reg := &ghostParentsReg{inner: newFakeReg()}
		reg.inner.putByID(g.B, "b1", toyBRow{id: "b1"})
		plan := rootWith(g.A,
			childNode("kids", g.A.Edges()["kids"], g.B),
			childNode("child", g.A.Edges()["child"], g.B),
		)
		both(t, plan, []any{toyARow{id: "a1", childFK: "b1"}}, reg)
	})
}
