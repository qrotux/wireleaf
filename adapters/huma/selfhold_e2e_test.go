package huma

import (
	"context"
	"net/http"
	"reflect"
	"runtime/debug"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/include"
)

type (
	SelfL []SelfL
	SelfM map[string]SelfM
	SelfS []*SelfS
	SelfP *SelfP
	SelfW struct {
		L SelfL `json:"l"`
	}
	SelfTree struct {
		Kids []SelfTree `json:"kids"`
	}
	SelfHidden struct {
		L SelfL `json:"-"`
		N int   `json:"n"`
	}
)

const selfHeldFix = " again through pointers, slices, arrays or maps with no struct between, which huma's walk of a request's input type never leaves; " +
	"wrap the recursive part in a named struct type (type T struct{ Items []T }) or use a named struct as the recursive element"

// selfHeldRegistrations registers B as the request body and as the response
// body, each through the bridge's Register and through humav2.Register.
func selfHeldRegistrations[B any]() map[string]func(*testing.T) {
	put := humav2.Operation{OperationID: "put", Method: http.MethodPut, Path: "/b"}
	get := humav2.Operation{OperationID: "get", Method: http.MethodGet, Path: "/b"}
	in := func(context.Context, *struct{ Body B }) (*struct{}, error) { return &struct{}{}, nil }
	out := func(context.Context, *struct{}) (*struct{ Body B }, error) { return &struct{ Body B }{}, nil }
	return map[string]func(*testing.T){
		"Register request":         func(t *testing.T) { a, _ := paramTagAPI(t); Register(a, put, in) },
		"Register response":        func(t *testing.T) { a, _ := paramTagAPI(t); Register(a, get, out) },
		"humav2.Register request":  func(t *testing.T) { api, _ := substitutesAPI(t, nil); humav2.Register(api, put, in) },
		"humav2.Register response": func(t *testing.T) { api, _ := substitutesAPI(t, nil); humav2.Register(api, get, out) },
	}
}

// A body that holds itself through containers or pointers alone, directly or
// as a struct field, is refused at registration with the fix, on both entry
// points and both sides, instead of recursing without end: huma's own walk of
// a request's input type would overflow the stack on it.
func TestSelfHeldBodyPanics(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	for name, c := range map[string]struct {
		regs map[string]func(*testing.T)
		want string
	}{
		"slice":           {selfHeldRegistrations[SelfL](), "adapters/huma: huma.SelfL holds itself: its elements reach huma.SelfL"},
		"map":             {selfHeldRegistrations[SelfM](), "adapters/huma: huma.SelfM holds itself: its elements reach huma.SelfM"},
		"pointer element": {selfHeldRegistrations[SelfS](), "adapters/huma: huma.SelfS holds itself: its elements reach huma.SelfS"},
		"pointer":         {selfHeldRegistrations[SelfP](), "adapters/huma: huma.SelfP holds itself: its elements reach huma.SelfP"},
		"unnamed slice": {selfHeldRegistrations[[]SelfL](),
			"adapters/huma: huma.SelfL, reached from []huma.SelfL, holds itself: its elements reach huma.SelfL"},
		"unnamed map": {selfHeldRegistrations[map[string]SelfL](),
			"adapters/huma: huma.SelfL, reached from map[string]huma.SelfL, holds itself: its elements reach huma.SelfL"},
		"struct field": {selfHeldRegistrations[SelfW](),
			"adapters/huma: field L of huma.SelfW, of type huma.SelfL, holds itself: its elements reach huma.SelfL"},
	} {
		for entry, register := range c.regs {
			t.Run(name+"/"+entry, func(t *testing.T) { assertPanicsWith(t, c.want+selfHeldFix, func() { register(t) }) })
		}
	}
}

// A struct the component set already binds is answered by its component
// without reflection, and is still refused when a field holds itself: huma
// walks the request's input type whatever answers its schema.
func TestSelfHeldBoundStructPanics(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	cfg := NewConfig("t", "1")
	c := BridgeOf(cfg.OpenAPI).Components()
	c.Add("SelfW", apidoc.RawFragment(map[string]any{"type": "object"}))
	c.RegisterType(reflect.TypeFor[SelfW](), "SelfW")
	_, api := humatest.New(t, cfg)
	const want = "adapters/huma: field L of huma.SelfW, of type huma.SelfL, holds itself: its elements reach huma.SelfL" + selfHeldFix
	put := humav2.Operation{OperationID: "put", Method: http.MethodPut, Path: "/b"}
	in := func(context.Context, *struct{ Body SelfW }) (*struct{}, error) { return &struct{}{}, nil }
	assertPanicsWith(t, want, func() { humav2.Register(api, put, in) })

	a := New(inputsGraph(t), include.DefaultOptions, "t", "1")
	a.Components().Add("SelfW", apidoc.RawFragment(map[string]any{"type": "object"}))
	a.Components().RegisterType(reflect.TypeFor[SelfW](), "SelfW")
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	assertPanicsWith(t, want, func() { Register(a, put, in) })
}

// A type that recurses through a named struct registers on both entry points
// and both sides: the struct is a component whose $ref cuts the recursion.
func TestSelfHeldThroughStructRegisters(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	for entry, register := range selfHeldRegistrations[SelfTree]() {
		t.Run(entry, register)
	}
}

// An exported field encoding/json skips (json:"-") is still refused: huma's
// walk of a request's input type reads every exported field whatever its tag
// and overflows on it, though the field is never on the wire.
func TestSelfHeldSkippedFieldPanics(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	for entry, register := range selfHeldRegistrations[SelfHidden]() {
		t.Run(entry, func(t *testing.T) {
			assertPanicsWith(t, "adapters/huma: field L of huma.SelfHidden, of type huma.SelfL, holds itself: its elements reach huma.SelfL"+selfHeldFix,
				func() { register(t) })
		})
	}
}
