package huma

import (
	"context"
	"testing"

	"github.com/qrotux/wireleaf/include"
)

// TestWithSequentialFetches_KeepsOtherPolicies pins that the per-request
// switch changes ONLY FetchConcurrency: every other Policies field a handler
// sees must still be the value WithPolicies set at the API level.
func TestWithSequentialFetches_KeepsOtherPolicies(t *testing.T) {
	a := New(inputsGraph(t), include.DefaultOptions, "t", "1", WithPolicies(include.Policies{
		MissingForeign:           include.MissingForeignError,
		FetchConcurrency:         include.FetchConcurrencyParallel,
		MaxConcurrentEdgeFetches: 4,
	}))
	b := Bind[BookWireT](a, "Book")

	base := b.ctx(context.Background())
	if base.Policies.FetchConcurrency != include.FetchConcurrencyParallel {
		t.Errorf("API policies did not reach the Ctx: %+v", base.Policies)
	}
	over := b.ctx(WithSequentialFetches(context.Background()))
	if over.Policies.FetchConcurrency != include.FetchConcurrencySequential {
		t.Errorf("FetchConcurrency = %v, want Sequential", over.Policies.FetchConcurrency)
	}
	if over.Policies.MissingForeign != include.MissingForeignError ||
		over.Policies.MaxConcurrentEdgeFetches != 4 {
		t.Errorf("the request override dropped API policies: %+v", over.Policies)
	}
}
