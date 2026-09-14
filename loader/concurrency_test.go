package loader

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/qrotux/wireleaf/include"
)

// overlap counts how many fetchers are inside their critical section at once
// and remembers the peak, so a run that silently fell back to the sequential
// driver is distinguishable from a genuinely parallel one.
type overlap struct {
	mu        sync.Mutex
	cur, peak int
}

func (o *overlap) enter() {
	o.mu.Lock()
	o.cur++
	if o.cur > o.peak {
		o.peak = o.cur
	}
	o.mu.Unlock()
}

func (o *overlap) leave() {
	o.mu.Lock()
	o.cur--
	o.mu.Unlock()
}

// await blocks until the peak reaches want, or the deadline passes. It waits
// on the PEAK, not the live count: a straggler that arrives after the others
// have left would otherwise wait out the whole deadline. It never fails the
// test on its own — a sequential run must reach the assertions and report a
// peak of 1 rather than hang.
func (o *overlap) await(want int, d time.Duration) {
	deadline := time.Now().Add(d)
	for {
		if o.peakSeen() >= want || time.Now().After(deadline) {
			return
		}
		time.Sleep(200 * time.Microsecond)
	}
}

func (o *overlap) peakSeen() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.peak
}

// stubRes is an inline include.Resource: loader may not import graph (cycle),
// so the fixture declares its nodes by hand.
type stubRes struct {
	name   string
	edges  map[string]include.Edge
	enrich func(docs []any, c *include.Ctx) error
}

type stubRow struct {
	ID string `json:"id"`
}

func (r *stubRes) Name() string                          { return r.name }
func (r *stubRes) Slug() string                          { return r.name }
func (r *stubRes) Fields() []string                      { return []string{"id"} }
func (r *stubRes) Defaults() []string                    { return nil }
func (r *stubRes) Edges() map[string]include.Edge        { return r.edges }
func (r *stubRes) IDOf(doc any) string                   { return doc.(stubRow).ID }
func (r *stubRes) Serialize(doc any, _ *include.Ctx) any { return doc.(stubRow) }

func (r *stubRes) Enrich(docs []any, c *include.Ctx) error {
	if r.enrich == nil {
		return nil
	}
	return r.enrich(docs, c)
}

// stubReg resolves forward fetchers by target resource; the fixture declares
// to-one edges only, so the reverse seams are never consulted.
type stubReg map[include.Resource]include.FetchByIDs

func (g stubReg) FetchByIDs(r include.Resource) (include.FetchByIDs, bool) {
	f, ok := g[r]
	return f, ok
}

func (g stubReg) FetchByParents(include.Resource) (include.FetchByParents, bool) { return nil, false }

func (g stubReg) FetchByEdge(include.Resource, string) (include.FetchByParents, bool) {
	return nil, false
}

// siblingFixture builds one root level with n sibling to-one edges, each to
// its own target node so each edge gets its own fetcher call. Every fetcher
// runs warm before returning its rows; every target's Enrich reads the warmed
// value back with read and fails the test on a miss.
func siblingFixture(t *testing.T, n int, warm func(*include.Ctx) error, read func(*include.Ctx) bool) (*include.PlanNode, []any, include.Registry) {
	t.Helper()
	docs := []any{stubRow{ID: "r1"}, stubRow{ID: "r2"}}
	root := &stubRes{name: "Root", edges: map[string]include.Edge{}}
	reg := stubReg{}
	kids := make([]*include.PlanNode, 0, n)

	for i := range n {
		key := fmt.Sprintf("e%d", i)
		target := &stubRes{name: "Target" + key, edges: map[string]include.Edge{}}
		target.enrich = func(docs []any, c *include.Ctx) error {
			for _, d := range docs {
				if !read(c) {
					t.Errorf("%s: Enrich read a miss for %s", target.name, d.(stubRow).ID)
				}
			}
			return nil
		}
		reg[target] = func(c *include.Ctx, ids []string) ([]any, error) {
			if err := warm(c); err != nil {
				return nil, err
			}
			rows := make([]any, len(ids))
			for j, id := range ids {
				rows[j] = stubRow{ID: id}
			}
			return rows, nil
		}
		edge := include.Edge{
			Target:     func() include.Resource { return target },
			Includable: true,
			ForeignKey: func(parent any) string { return parent.(stubRow).ID },
		}
		root.edges[key] = edge
		kids = append(kids, &include.PlanNode{
			Path:     key,
			EdgeKey:  key,
			Edge:     &edge,
			Resource: target,
		})
	}
	return &include.PlanNode{Resource: root, Children: kids}, docs, reg
}

// Sibling edges of one parallel level warm the SAME loader with overlapping
// keys: Warm single-flights, so each key reaches the underlying fetch once
// however many edges asked for it. The fetchers rendezvous before warming, so
// the overlap assertion fails a run that silently went sequential.
func TestLoader_SharedAcrossParallelSiblings(t *testing.T) {
	const siblings = 4
	var calls atomic.Int64
	var ov overlap
	perms := New(func(c *include.Ctx, ids []string) (map[string]bool, error) {
		calls.Add(1)
		out := make(map[string]bool, len(ids))
		for _, id := range ids {
			out[id] = true
		}
		return out, nil
	})

	plan, docs, reg := siblingFixture(t, siblings, func(c *include.Ctx) error {
		ov.enter()
		defer ov.leave()
		ov.await(siblings, 2*time.Second)
		return perms.Warm(c, "k1", "k2") // every sibling asks for the same keys
	}, func(c *include.Ctx) bool {
		v, ok := perms.Get(c, "k1")
		return ok && v
	})

	out, err := include.Materialize(plan, docs, &include.Ctx{
		Registry: reg,
		Policies: include.Policies{FetchConcurrency: include.FetchConcurrencyParallel},
	})
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	if len(out) != len(docs) {
		t.Fatalf("out = %d docs, want %d", len(out), len(docs))
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("underlying fetch ran %d times, want 1 (Warm single-flights)", got)
	}
	if got := ov.peakSeen(); got < 2 {
		t.Errorf("peak in-flight fetchers = %d, want >= 2 (the level ran sequentially)", got)
	}
}
