package huma

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/include"
	"github.com/qrotux/wireleaf/reflector"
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
	SelfPW struct {
		P SelfP `json:"p"`
	}
	SelfHidden struct {
		L SelfL `json:"-"`
		N int   `json:"n"`
	}
	SelfPL  *[]SelfPL
	SelfPLW struct {
		F SelfPL `json:"f"`
	}
	SelfText    []SelfText
	SelfPtrText []SelfPtrText
	SelfPtrMap  map[string]SelfPtrMap
	SelfJSON    []SelfJSON
	SelfUText   []SelfUText
	SelfSP      []SelfSP
	SelfST      []SelfST
	SelfSPA     []SelfSPB
	SelfSPB     []SelfSPA
	SelfPA      []SelfPB
	SelfPB      []SelfPA
	SelfMA3     map[string]SelfMB3
	SelfMB3     map[string]SelfMA3
	SelfWEmb    struct {
		X SelfW
	}
	SelfStr struct {
		L SelfL
	}
	FormSelfL struct {
		X SelfL
	}
	FormSelfLs struct {
		X []SelfL
	}
	FormSelfW struct {
		X SelfW
	}
	FormOK struct {
		File humav2.FormFile `form:"file"`
		Name string          `form:"name"`
	}
	FormTagged struct {
		X SelfL `form:"x"`
	}
	FormEmb struct {
		FormSelfL
	}
	// SelfAlias is answered as SelfW through RegisterTypeAlias.
	SelfAlias   struct{}
	FormAliased struct {
		X SelfAlias
	}
)

// SelfHintL and SelfHintSP ask for a self-holding type with an empty name
// hint, huma's generic SchemaProvider pattern, which gets the parameter rule.
type (
	SelfHintL  struct{}
	SelfHintSP struct{}
)

func (SelfHintL) Schema(r humav2.Registry) *humav2.Schema {
	return &humav2.Schema{Type: humav2.TypeObject, Properties: map[string]*humav2.Schema{"l": r.Schema(reflect.TypeFor[SelfL](), true, "")}}
}

func (SelfHintSP) Schema(r humav2.Registry) *humav2.Schema {
	return &humav2.Schema{Type: humav2.TypeObject, Properties: map[string]*humav2.Schema{"s": r.Schema(reflect.TypeFor[SelfSP](), true, "")}}
}

type SelfResolved struct {
	L SelfL
}

func (*SelfResolved) Resolve(humav2.Context) []error { return nil }

type (
	SelfWs []SelfW
	selfWs []SelfW
)

// Response bodies whose fields reach a self-holding container, and one renamed
// away from a reflector name the set binds to another type.
type (
	SelfLs struct {
		L []SelfL `json:"l"`
	}
	SelfPAW struct {
		A SelfPA `json:"a"`
	}
	SelfRenamed  []SelfRenamed
	SelfRenamedW struct {
		L SelfRenamed `json:"l"`
	}
)

// Named types of every kind the reflector defines a component for, and
// NamedPlain and NamedCSV, which it inlines.
type (
	NamedTags  []string
	NamedTagsW struct {
		T NamedTags `json:"t"`
	}
	NamedEnum  string
	NamedEnumW struct {
		E NamedEnum `json:"e"`
	}
	NamedPlain  string
	NamedPlainW struct {
		E NamedPlain `json:"e"`
	}
	NamedStruct struct {
		X string `json:"x"`
	}
	NamedStructW struct {
		P NamedStruct `json:"p"`
	}
	NamedIface  interface{ M() }
	NamedIfaceW struct {
		S NamedIface `json:"s"`
	}
	NamedMap  map[string]int
	NamedMapW struct {
		M NamedMap `json:"m"`
	}
	NamedArr  [2]int
	NamedArrW struct {
		A NamedArr `json:"a"`
	}
	// NamedCSV writes text, so the reflector inlines it as a string.
	NamedCSV  []string
	NamedCSVW struct {
		C NamedCSV `json:"c"`
	}
)

func (NamedEnum) Enum() []any { return []any{"a", "b"} }

func (NamedCSV) MarshalText() ([]byte, error) { return []byte("a,b"), nil }

func (SelfText) MarshalText() ([]byte, error)     { return []byte("t"), nil }
func (*SelfPtrText) MarshalText() ([]byte, error) { return []byte("t"), nil }
func (*SelfPtrMap) MarshalText() ([]byte, error)  { return []byte("t"), nil }
func (*SelfUText) UnmarshalText([]byte) error     { return nil }

// MarshalJSON writes the Go shape, a nil value as [].
func (l SelfJSON) MarshalJSON() ([]byte, error) {
	if l == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]SelfJSON(l))
}

func (SelfSP) Schema(humav2.Registry) *humav2.Schema {
	return &humav2.Schema{Type: humav2.TypeArray, Items: &humav2.Schema{Type: humav2.TypeArray}}
}

func (SelfST) TransformSchema(_ humav2.Registry, s *humav2.Schema) *humav2.Schema { return s }

func (SelfSPB) Schema(humav2.Registry) *humav2.Schema { return &humav2.Schema{Type: humav2.TypeArray} }

func (*SelfStr) String() string { return "s" }

func (*SelfMB3) MarshalText() ([]byte, error) { return []byte("t"), nil }
func (*SelfMB3) UnmarshalText([]byte) error   { return nil }

// selfHeldFix is the end of the panic for a registration through entry: only
// the bridge's Register tells the bridge which body huma asks for, so only
// its response body gets the response reason.
func selfHeldFix(entry string) string {
	reason := "which huma's walk of a request's input type never leaves; "
	if entry == "Register response" {
		reason = "which the reflector cannot describe; "
	}
	return " again through pointers, slices, arrays or maps with no struct between, " + reason +
		"wrap the recursive part in a named struct type (type T struct{ Items []T }) or use a named struct as the recursive element"
}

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

// A body that holds itself through containers or pointers alone is refused at
// registration with the fix, instead of recursing without end: huma's own
// walk of a request's input type would overflow the stack on it. The bridge's
// Register checks the whole input type, so its request refusal names the Body
// field (in, where set). The response body of Register is refused only where
// no named slice, array or map closes the cycle (see
// TestSelfHeldResponseBodyRegisters), and a struct field holding one there
// likewise (see TestSelfHeldClearedPerSide).
func TestSelfHeldBodyPanics(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	const reach = " holds itself: its elements reach huma."
	for name, c := range map[string]struct {
		regs     map[string]func(*testing.T)
		want, in string
	}{
		"slice": {selfHeldRegistrations[SelfL](), "adapters/huma: huma.SelfL" + reach + "SelfL",
			"adapters/huma: field Body of struct { Body huma.SelfL }, of type huma.SelfL," + reach + "SelfL"},
		"map": {selfHeldRegistrations[SelfM](), "adapters/huma: huma.SelfM" + reach + "SelfM",
			"adapters/huma: field Body of struct { Body huma.SelfM }, of type huma.SelfM," + reach + "SelfM"},
		"pointer element": {selfHeldRegistrations[SelfS](), "adapters/huma: huma.SelfS" + reach + "SelfS",
			"adapters/huma: field Body of struct { Body huma.SelfS }, of type huma.SelfS," + reach + "SelfS"},
		"pointer": {selfHeldRegistrations[SelfP](), "adapters/huma: huma.SelfP" + reach + "SelfP",
			"adapters/huma: field Body of struct { Body huma.SelfP }, of type huma.SelfP," + reach + "SelfP"},
		"unnamed slice": {selfHeldRegistrations[[]SelfL](), "adapters/huma: huma.SelfL, reached from []huma.SelfL," + reach + "SelfL",
			"adapters/huma: huma.SelfL, reached from field Body of struct { Body []huma.SelfL }, of type []huma.SelfL," + reach + "SelfL"},
		"unnamed map": {selfHeldRegistrations[map[string]SelfL](), "adapters/huma: huma.SelfL, reached from map[string]huma.SelfL," + reach + "SelfL",
			"adapters/huma: huma.SelfL, reached from field Body of struct { Body map[string]huma.SelfL }, of type map[string]huma.SelfL," + reach + "SelfL"},
		"struct field": {selfHeldRegistrations[SelfW](), "adapters/huma: field L of huma.SelfW, of type huma.SelfL," + reach + "SelfL", ""},
		"named pointer": {selfHeldRegistrations[SelfPL](), "adapters/huma: huma.SelfPL" + reach + "SelfPL",
			"adapters/huma: field Body of struct { Body huma.SelfPL }, of type huma.SelfPL," + reach + "SelfPL"},
		"named pointer field": {selfHeldRegistrations[SelfPLW](), "adapters/huma: field F of huma.SelfPLW, of type huma.SelfPL," + reach + "SelfPL", ""},
	} {
		for entry, register := range c.regs {
			if entry == "Register response" && name != "pointer" && name != "named pointer" && name != "named pointer field" {
				continue
			}
			want := c.want
			if entry == "Register request" && c.in != "" {
				want = c.in
			}
			t.Run(name+"/"+entry, func(t *testing.T) { assertPanicsWith(t, want+selfHeldFix(entry), func() { register(t) }) })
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
	want := "adapters/huma: field L of huma.SelfW, of type huma.SelfL, holds itself: its elements reach huma.SelfL" + selfHeldFix("Register request")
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

// An exported field encoding/json skips (json:"-") is refused in a request
// body, which huma's walk of a request's input type reads whatever its tag,
// and is not followed in a response body registered through Register, where
// the reflector describes struct fields. humav2.Register does not
// tell the bridge which body huma asks for, so there both bodies get the
// request rule.
func TestSelfHeldSkippedFieldPanics(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	for entry, register := range selfHeldRegistrations[SelfHidden]() {
		t.Run(entry, func(t *testing.T) {
			if entry == "Register response" {
				register(t)
				return
			}
			assertPanicsWith(t, "adapters/huma: field L of huma.SelfHidden, of type huma.SelfL, holds itself: its elements reach huma.SelfL"+selfHeldFix(entry),
				func() { register(t) })
		})
	}
}

// The self-holding check clears a type per side. A struct whose field holds
// itself, written or skipped by encoding/json, registers as a response body
// through Register, since the reflector describes it with a self-referring
// component and huma walks no output type, serves bytes its schema accepts,
// and is still refused as the request body of a later operation.
func TestSelfHeldClearedPerSide(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	a, h := ptrCodecAPI(t, false)
	registerGet(a, "/h", SelfHidden{L: SelfL{nil}, N: 1})
	registerGet(a, "/w", SelfW{L: SelfL{SelfL{}, nil}})
	assertPanicsWith(t, "adapters/huma: field L of huma.SelfHidden, of type huma.SelfL, holds itself: its elements reach huma.SelfL"+selfHeldFix("Register request"),
		func() {
			Register(a, humav2.Operation{OperationID: "put-h", Method: http.MethodPut, Path: "/h"},
				func(context.Context, *struct{ Body SelfHidden }) (*struct{}, error) { return &struct{}{}, nil })
		})
	assertPanicsWith(t, "adapters/huma: field L of huma.SelfW, of type huma.SelfL, holds itself: its elements reach huma.SelfL"+selfHeldFix("Register request"),
		func() {
			Register(a, humav2.Operation{OperationID: "put-w", Method: http.MethodPut, Path: "/w"},
				func(context.Context, *struct{ Body SelfW }) (*struct{}, error) { return &struct{}{}, nil })
		})
	if schema, wire := servedWire(t, h, "/h"); schema != `{"$ref":"#/components/schemas/SelfHidden"}` || wire != `{"n":1}` {
		t.Errorf("SelfHidden response body = %s writing %s, want its component writing {\"n\":1}", schema, wire)
	}
	if schema, wire := servedWire(t, h, "/w"); schema != `{"$ref":"#/components/schemas/SelfW"}` || wire != `{"l":[[],null]}` {
		t.Errorf("SelfW response body = %s writing %s, want its component writing {\"l\":[[],null]}", schema, wire)
	}
}

// A struct field whose type points to itself through pointers alone is
// refused on both sides, naming the field: the reflector, which describes a
// response body's struct fields, cannot dereference such a type.
func TestSelfHeldPointerFieldPanics(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	const what = "adapters/huma: field P of huma.SelfPW, of type huma.SelfP, holds itself: its elements reach huma.SelfP"
	for entry, register := range selfHeldRegistrations[SelfPW]() {
		t.Run(entry, func(t *testing.T) { assertPanicsWith(t, what+selfHeldFix(entry), func() { register(t) }) })
	}
}

// registerInput registers op with input I through the bridge's Register.
func registerInput[I any](op humav2.Operation) func(*API) {
	return func(a *API) {
		Register(a, op, func(context.Context, *I) (*struct{}, error) { return &struct{}{}, nil })
	}
}

// Register refuses a self-holding input field huma's walk of the input type
// follows, which without the check hangs inside huma, and registers the fields
// that walk skips and a struct-ended recursion.
func TestRegisterInputSelfHeld(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	put := humav2.Operation{OperationID: "put", Method: http.MethodPut, Path: "/b/{id}"}
	preset := put
	preset.RequestBody = &humav2.RequestBody{Content: map[string]*humav2.MediaType{
		"application/json": {Schema: &humav2.Schema{Type: humav2.TypeArray}},
	}}
	type id struct {
		ID string `path:"id"`
	}
	const reach = " holds itself: its elements reach huma."
	for name, c := range map[string]struct {
		register func(*API)
		want     string
	}{
		"field": {registerInput[struct {
			id
			X    SelfL
			Body int
		}](put), "field X of struct { huma.id; X huma.SelfL; Body int }, of type huma.SelfL," + reach + "SelfL"},
		"element": {registerInput[struct {
			id
			X []SelfL
		}](put), "huma.SelfL, reached from field X of struct { huma.id; X []huma.SelfL }, of type []huma.SelfL," + reach + "SelfL"},
		"struct field": {registerInput[struct {
			id
			X SelfW
		}](put), "field L of huma.SelfW, of type huma.SelfL," + reach + "SelfL"},
		"embedded": {registerInput[struct {
			id
			SelfW
		}](put), "field L of huma.SelfW, of type huma.SelfL," + reach + "SelfL"},
		"skipped field": {registerInput[struct {
			id
			X SelfL `json:"-"`
		}](put), `field X of struct { huma.id; X huma.SelfL "json:\"-\"" }, of type huma.SelfL,` + reach + "SelfL"},
		"pointer": {registerInput[struct {
			id
			X SelfP
		}](put), "field X of struct { huma.id; X huma.SelfP }, of type huma.SelfP," + reach + "SelfP"},
		"resolver": {registerInput[struct {
			id
			X SelfResolved
		}](put), "field L of huma.SelfResolved, of type huma.SelfL," + reach + "SelfL"},
		"declared body": {registerInput[struct {
			id
			Body SelfL
		}](preset), "field Body of struct { huma.id; Body huma.SelfL }, of type huma.SelfL," + reach + "SelfL"},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := paramTagAPI(t)
			assertPanicsWith(t, "adapters/huma: "+c.want+selfHeldFix("Register request"), func() { c.register(a) })
		})
	}
	for name, register := range map[string]func(*API){
		"unexported": registerInput[struct {
			id
			x    SelfL
			Body int
		}](put),
		"interface": registerInput[struct {
			id
			X    any
			Body int
		}](put),
		"tree": registerInput[struct {
			id
			Kids []SelfTree
			Body int
		}](put),
		"params and body": registerInput[struct {
			id
			Q    int    `query:"q"`
			H    string `header:"h"`
			Body SelfTree
		}](put),
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := paramTagAPI(t)
			register(a)
		})
	}
}

// registerOutput registers a GET with output O through the bridge's Register.
func registerOutput[O any](a *API) {
	Register(a, humav2.Operation{OperationID: "get", Method: http.MethodGet, Path: "/b"},
		func(context.Context, *struct{}) (*O, error) { return new(O), nil })
}

// Register refuses an output field huma's header search follows without end,
// which without the check hangs inside huma, and registers the fields that
// search skips, a struct-ended recursion and a self-holding Body.
func TestRegisterOutputSelfHeld(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	const (
		reach = " holds itself: its elements reach huma."
		fix   = " again through pointers, slices, arrays or maps with no struct between, " +
			"which huma's search of a response's fields for headers never leaves; " +
			"wrap the recursive part in a named struct type (type T struct{ Items []T }) or use a named struct as the recursive element"
	)
	for name, c := range map[string]struct {
		register func(*API)
		want     string
	}{
		"field": {registerOutput[struct {
			X    SelfL
			Body int
		}], "field X of struct { X huma.SelfL; Body int }, of type huma.SelfL," + reach + "SelfL"},
		"element": {registerOutput[struct {
			X    []SelfL
			Body int
		}], "huma.SelfL, reached from field X of struct { X []huma.SelfL; Body int }, of type []huma.SelfL," + reach + "SelfL"},
		"embedded": {registerOutput[struct {
			SelfW
			Body int
		}], "field L of huma.SelfW, of type huma.SelfL," + reach + "SelfL"},
		"embedded container": {registerOutput[struct {
			SelfL
			Body int
		}], "field SelfL of struct { huma.SelfL; Body int }, of type huma.SelfL," + reach + "SelfL"},
		"embedded container of structs": {registerOutput[struct {
			SelfWs
			Body int
		}], "field L of huma.SelfW, of type huma.SelfL," + reach + "SelfL"},
		"skipped field": {registerOutput[struct {
			X    SelfL `json:"-"`
			Body int
		}], `field X of struct { X huma.SelfL "json:\"-\""; Body int }, of type huma.SelfL,` + reach + "SelfL"},
		"hidden field": {registerOutput[struct {
			X    SelfL `hidden:"true"`
			Body int
		}], `field X of struct { X huma.SelfL "hidden:\"true\""; Body int }, of type huma.SelfL,` + reach + "SelfL"},
		"pointer": {registerOutput[struct {
			X    SelfP
			Body int
		}], "field X of struct { X huma.SelfP; Body int }, of type huma.SelfP," + reach + "SelfP"},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := paramTagAPI(t)
			assertPanicsWith(t, "adapters/huma: "+c.want+fix, func() { c.register(a) })
		})
	}
	for name, register := range map[string]func(*API){
		"unexported": registerOutput[struct {
			x    SelfL
			Body int
		}],
		"interface": registerOutput[struct {
			X    any
			Body int
		}],
		"unexported embedded": registerOutput[struct {
			selfWs
			Body int
		}],
		"tree": registerOutput[struct {
			X    SelfTree
			Kids []SelfTree
			Body int
		}],
		"self-holding body": registerOutput[struct {
			H    string `header:"h"`
			Body SelfL
		}],
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := paramTagAPI(t)
			register(a)
		})
	}
}

// A self-holding output type that is not a struct reaches huma's own refusal
// instead of the header check, which would follow it without end.
func TestRegisterNonStructOutputSelfHeld(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	for name, register := range map[string]func(*API){
		"slice":   registerOutput[SelfL],
		"pointer": registerOutput[SelfP],
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := paramTagAPI(t)
			assertPanicsWith(t, "output must be a struct", func() { register(a) })
		})
	}
}

// A header field whose type holds a self-holding field is refused by the
// request rule where huma asks for that type's schema, with a reason naming the
// output type, also when huma asks for no response body first; one huma never
// asks about, hidden or written through String, registers.
// The test runs in a child process, which fails on a stack overflow or a timeout.
func TestRegisterHeaderSelfHeld(t *testing.T) {
	if !inChild(t, 60*time.Second) {
		return
	}
	debug.SetMaxStack(64 << 20)
	const field = "adapters/huma: field L of huma.SelfW, of type huma.SelfL, holds itself: its elements reach huma.SelfL " +
		"again through pointers, slices, arrays or maps with no struct between, " +
		"which the bridge refuses by the request rule where huma asks for it as the schema of a response header of "
	const why = "; " +
		"wrap the recursive part in a named struct type (type T struct{ Items []T }) or use a named struct as the recursive element"
	for name, c := range map[string]struct {
		register func(*API)
		want     string
	}{
		"struct": {registerOutput[struct {
			X    SelfW
			Body int
		}], "struct { X huma.SelfW; Body int }"},
		"slice": {registerOutput[struct {
			X    []SelfW
			Body int
		}], "struct { X []huma.SelfW; Body int }"},
		"pointer": {registerOutput[struct {
			X    *SelfW
			Body int
		}], "struct { X *huma.SelfW; Body int }"},
		"map": {registerOutput[struct {
			X    map[string]SelfW
			Body int
		}], "struct { X map[string]huma.SelfW; Body int }"},
		"embedded": {registerOutput[struct {
			SelfWEmb
			Body int
		}], "struct { huma.SelfWEmb; Body int }"},
		"no body": {registerOutput[struct {
			X SelfW
		}], "struct { X huma.SelfW }"},
		"streamed body": {registerOutput[struct {
			X    SelfW
			Body func(humav2.Context)
		}], "struct { X huma.SelfW; Body func(huma.Context) }"},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := paramTagAPI(t)
			assertPanicsExactly(t, field+c.want+why, func() { c.register(a) })
		})
	}
	for name, register := range map[string]func(*API){
		"hidden": registerOutput[struct {
			X    SelfW `hidden:"true"`
			Body int
		}],
		"hidden embedded": registerOutput[struct {
			SelfWEmb `hidden:"true"`
			Body     int
		}],
		"stringer": registerOutput[struct {
			X    SelfStr
			Body int
		}],
		"stringers": registerOutput[struct {
			X    []SelfStr
			Body int
		}],
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := paramTagAPI(t)
			register(a)
		})
	}
}

// registerForm registers op taking the multipart form F and answering O
// through the bridge's Register; the handler stores the form it gets in got.
func registerForm[F, O any](got *F) func(*API, humav2.Operation) {
	return func(a *API, op humav2.Operation) {
		Register(a, op, func(_ context.Context, in *struct{ RawBody humav2.MultipartFormFiles[F] }) (*O, error) {
			*got = *in.RawBody.Data()
			return new(O), nil
		})
	}
}

// postForm posts a multipart form with a file and the field name=bob to /f.
func postForm(t *testing.T, h humatest.TestAPI) {
	t.Helper()
	body := "--B\r\nContent-Disposition: form-data; name=\"name\"\r\n\r\nbob\r\n" +
		"--B\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.txt\"\r\nContent-Type: text/plain\r\n\r\nhi\r\n--B--\r\n"
	if r := h.Post("/f", "Content-Type: multipart/form-data; boundary=B", strings.NewReader(body)); r.Code >= 300 {
		t.Fatalf("POST /f = %d: %s", r.Code, r.Body)
	}
}

// huma asks the registry for each non-file field of a multipart form under its
// form name before its parameter search of the form, which follows a
// self-holding field without end, so the bridge refuses such a field there by
// the request rule with a reason naming the form type, whether or not huma
// asks for a response body; a form without one registers and is served. The
// test runs in a child process, where a hang inside huma fails it.
func TestRegisterFormSelfHeld(t *testing.T) {
	if !inChild(t, 60*time.Second) {
		return
	}
	debug.SetMaxStack(64 << 20)
	post := humav2.Operation{OperationID: "post-form", Method: http.MethodPost, Path: "/f"}
	const (
		self = " holds itself: its elements reach huma.SelfL again through pointers, slices, arrays or maps with no struct between, " +
			"which the bridge refuses by the request rule where huma asks for it as the schema of a multipart form field of huma."
		fix = "; wrap the recursive part in a named struct type (type T struct{ Items []T }) or use a named struct as the recursive element"
	)
	for name, c := range map[string]struct {
		register func(*API, humav2.Operation)
		want     string
	}{
		"field":                  {registerForm[FormSelfL, struct{ Body int }](nil), "huma.SelfL" + self + "FormSelfL"},
		"element":                {registerForm[FormSelfLs, struct{ Body int }](nil), "huma.SelfL, reached from []huma.SelfL," + self + "FormSelfLs"},
		"struct field":           {registerForm[FormSelfW, struct{ Body int }](nil), "field L of huma.SelfW, of type huma.SelfL," + self + "FormSelfW"},
		"field, no body":         {registerForm[FormSelfL, struct{}](nil), "huma.SelfL" + self + "FormSelfL"},
		"struct field, no body":  {registerForm[FormSelfW, struct{}](nil), "field L of huma.SelfW, of type huma.SelfL," + self + "FormSelfW"},
		"struct field, a header": {registerForm[FormSelfW, struct{ H string }](nil), "field L of huma.SelfW, of type huma.SelfL," + self + "FormSelfW"},
		// The alias is described inside the form field's ask, which gives the reason.
		"aliased field": {func(a *API, op humav2.Operation) {
			BridgeOf(a.huma.OpenAPI()).RegisterTypeAlias(reflect.TypeFor[SelfAlias](), reflect.TypeFor[SelfW]())
			registerForm[FormAliased, struct{ Body int }](nil)(a, op)
		}, "field L of huma.SelfW, of type huma.SelfL," + self + "FormAliased"},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := paramTagAPI(t)
			assertPanicsExactly(t, "adapters/huma: "+c.want+fix, func() { c.register(a, post) })
		})
	}
	for name, register := range map[string]func(*FormOK) func(*API, humav2.Operation){
		"body":    registerForm[FormOK, struct{ Body int }],
		"no body": registerForm[FormOK, struct{}],
	} {
		t.Run(name, func(t *testing.T) {
			a, h := paramTagAPI(t)
			var got FormOK
			register(&got)(a, post)
			postForm(t, h)
			if got.Name != "bob" || got.File.Filename != "a.txt" {
				t.Errorf("the handler got name %q and file %q, want bob and a.txt", got.Name, got.File.Filename)
			}
		})
	}
}

// huma does not ask for the fields of a multipart form whose schema the
// operation or a multipart Body field already declares, or whose raw body has
// another content type, but still searches it for parameters, which follows a
// self-holding field, or a self-holding non-struct form, without end, so
// Register refuses it first, naming it. A field of a struct type, which that
// search does not enter, and a form without one register, and the form is
// served. The test runs in a child process, where a hang
// inside huma fails it.
func TestRegisterDeclaredFormSelfHeld(t *testing.T) {
	if !inChild(t, 60*time.Second) {
		return
	}
	debug.SetMaxStack(64 << 20)
	// huma writes into the operation's RequestBody, so each registration gets its own.
	declared := func() humav2.Operation {
		return humav2.Operation{OperationID: "post-form", Method: http.MethodPost, Path: "/f", RequestBody: &humav2.RequestBody{
			Content: map[string]*humav2.MediaType{"multipart/form-data": {
				Schema:   &humav2.Schema{Type: humav2.TypeObject},
				Encoding: map[string]*humav2.Encoding{"file": {ContentType: "text/plain"}},
			}},
		}}
	}
	post := humav2.Operation{OperationID: "post-form", Method: http.MethodPost, Path: "/f"}
	const (
		reach = " holds itself: its elements reach huma.SelfL again through pointers, slices, arrays or maps with no struct between, "
		fix   = "; wrap the recursive part in a named struct type (type T struct{ Items []T }) or use a named struct as the recursive element"
		self  = reach + "which huma's search of a multipart form's fields for parameters never leaves" + fix
	)
	type (
		octet struct {
			RawBody humav2.MultipartFormFiles[FormSelfL] `contentType:"application/octet-stream"`
		}
		bodyForm struct {
			Body    string `contentType:"multipart/form-data"`
			RawBody humav2.MultipartFormFiles[FormSelfL]
		}
		heldForm struct {
			RawBody humav2.MultipartFormFiles[SelfL]
		}
	)
	for name, c := range map[string]struct {
		register func(*API)
		want     string
	}{
		"field":          {func(a *API) { registerForm[FormSelfL, struct{ Body int }](nil)(a, declared()) }, "field X of huma.FormSelfL, of type huma.SelfL," + self},
		"element":        {func(a *API) { registerForm[FormSelfLs, struct{ Body int }](nil)(a, declared()) }, "huma.SelfL, reached from field X of huma.FormSelfLs, of type []huma.SelfL," + self},
		"tagged":         {func(a *API) { registerForm[FormTagged, struct{ Body int }](nil)(a, declared()) }, "field X of huma.FormTagged, of type huma.SelfL," + self},
		"embedded":       {func(a *API) { registerForm[FormEmb, struct{ Body int }](nil)(a, declared()) }, "field X of huma.FormSelfL, of type huma.SelfL," + self},
		"content type":   {registerInput[octet](post), "field X of huma.FormSelfL, of type huma.SelfL," + self},
		"multipart body": {registerInput[bodyForm](post), "field X of huma.FormSelfL, of type huma.SelfL," + self},
		"non-struct form": {func(a *API) { registerInput[heldForm](declared())(a) },
			"the form type of field RawBody of " + reflect.TypeFor[heldForm]().String() + ", of type huma.SelfL," + reach +
				"which huma's search of a multipart form for parameters never leaves" + fix},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := paramTagAPI(t)
			assertPanicsExactly(t, "adapters/huma: "+c.want, func() { c.register(a) })
		})
	}
	// A non-struct form that does not hold itself keeps huma's answer: one it
	// does not describe registers, one it describes panics in huma.
	for name, register := range map[string]func(*API){
		"struct field": func(a *API) { registerForm[FormSelfW, struct{ Body int }](new(FormSelfW))(a, declared()) },
		"slice form": func(a *API) {
			registerInput[struct {
				RawBody humav2.MultipartFormFiles[[]int]
			}](declared())(a)
		},
		"int form": func(a *API) {
			registerInput[struct {
				RawBody humav2.MultipartFormFiles[int]
			}](declared())(a)
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := paramTagAPI(t)
			register(a)
		})
	}
	t.Run("described slice form", func(t *testing.T) {
		a, _ := paramTagAPI(t)
		assertPanicsWith(t, "reflect: NumField of non-struct type []int",
			func() {
				registerInput[struct {
					RawBody humav2.MultipartFormFiles[[]int]
				}](post)(a)
			})
	})
	t.Run("served", func(t *testing.T) {
		a, h := paramTagAPI(t)
		var got FormOK
		registerForm[FormOK, struct{ Body int }](&got)(a, declared())
		postForm(t, h)
		if got.Name != "bob" || got.File.Filename != "a.txt" {
			t.Errorf("the handler got name %q and file %q, want bob and a.txt", got.Name, got.File.Filename)
		}
	})
}

// A self-holding container asked for with an empty name hint inside a
// response body gets the parameter rule, which has no $ref to end it, so it
// is refused with the fix; one on a SchemaProvider cycle keeps huma's answer.
// The test runs in a child process, where unbounded recursion fails it.
func TestSelfHeldEmptyHintInResponseBody(t *testing.T) {
	if !inChild(t, 60*time.Second) {
		return
	}
	debug.SetMaxStack(64 << 20)
	a, _ := selfHeldAPI(t)
	assertPanicsExactly(t, "adapters/huma: huma.SelfL holds itself: its elements reach huma.SelfL again through pointers, slices, arrays or maps "+
		"with no struct between, which the bridge describes by the parameter rule for a Schema call with an empty name hint, with no $ref to end it; "+
		"wrap the recursive part in a named struct type (type T struct{ Items []T }) or use a named struct as the recursive element",
		func() { registerGet(a, "/p", []SelfHintL{{}}) })
	registerGet(a, "/sp", []SelfHintSP{{}})
}

// selfHeldAPI is an attached API whose reflector acknowledges acks.
func selfHeldAPI(t *testing.T, acks ...reflect.Type) (*API, humatest.TestAPI) {
	t.Helper()
	m := map[reflect.Type]bool{}
	for _, typ := range acks {
		m[typ] = true
	}
	a := New(inputsGraph(t), include.DefaultOptions, "t", "1", WithConfig(WithReflector(&reflector.Reflector{Marshalers: m})))
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	return a, h
}

// checkServed fails unless GET path serves the response schema want writing
// wire, which servedWire checks against that schema, components included.
func checkServed(t *testing.T, h humatest.TestAPI, path, want, wire string) {
	t.Helper()
	if schema, got := servedWire(t, h, path); schema != want || got != wire {
		t.Errorf("GET %s: response schema %s writing %s, want %s writing %s", path, schema, got, want, wire)
	}
}

// selfLRef is a response body schema of the component SelfL admitting null.
const selfLRef = `{"anyOf":[{"$ref":"#/components/schemas/SelfL"},{"enum":[null],"type":"null"}]}`

// A named slice, array or map that holds itself registers as the response
// body of Register, also reached through an unnamed container or a pointer:
// it is described by the component the reflector defines for it when a field
// holds it, whose $ref ends the recursion huma's inline schema never would,
// with the null a nil value writes. Each serves bytes its schema accepts, and
// the type is still refused as a request body.
func TestSelfHeldResponseBodyRegisters(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	a, h := selfHeldAPI(t)
	registerGet(a, "/l", SelfL{{}, {{}}})
	registerGet(a, "/l-nil", SelfL(nil))
	registerGet(a, "/m", SelfM{"a": {"b": {}}})
	registerGet(a, "/s", SelfS{nil, &SelfS{}})
	registerGet(a, "/ls", []SelfL{nil, {}})
	registerGet(a, "/ml", map[string]SelfL{"a": nil, "b": {{}}})
	registerGet(a, "/pl", &SelfL{{}})
	assertPanicsWith(t, "adapters/huma: field Body of struct { Body huma.SelfL }, of type huma.SelfL, holds itself: its elements reach huma.SelfL"+selfHeldFix("Register request"), func() {
		Register(a, humav2.Operation{OperationID: "put-l", Method: http.MethodPut, Path: "/l"},
			func(context.Context, *struct{ Body SelfL }) (*struct{}, error) { return &struct{}{}, nil })
	})
	checkServed(t, h, "/l", selfLRef, `[[],[[]]]`)
	checkServed(t, h, "/l-nil", selfLRef, `null`)
	checkServed(t, h, "/m", `{"anyOf":[{"$ref":"#/components/schemas/SelfM"},{"enum":[null],"type":"null"}]}`, `{"a":{"b":{}}}`)
	checkServed(t, h, "/s", `{"anyOf":[{"$ref":"#/components/schemas/SelfS"},{"enum":[null],"type":"null"}]}`, `[null,[]]`)
	checkServed(t, h, "/ls", `{"items":`+selfLRef+`,"type":["array","null"]}`, `[null,[]]`)
	checkServed(t, h, "/ml", `{"additionalProperties":`+selfLRef+`,"type":["object","null"]}`, `{"a":null,"b":[[]]}`)
	checkServed(t, h, "/pl", selfLRef, `[[]]`)
	comps := servedDoc(t, h)["components"].(map[string]any)["schemas"].(map[string]any)
	for name, want := range map[string]string{
		"SelfL": `{"items":` + selfLRef + `,"type":"array"}`,
		"SelfM": `{"additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/SelfM"},{"enum":[null],"type":"null"}]},"type":"object"}`,
		"SelfS": `{"items":{"anyOf":[{"$ref":"#/components/schemas/SelfS"},{"enum":[null],"type":"null"}]},"type":"array"}`,
	} {
		if got := schemaJSON(t, comps[name]); got != want {
			t.Errorf("component %s = %s, want %s", name, got, want)
		}
	}
}

// A self-holding container is not walked into where huma takes its schema
// from a SchemaProvider, or where encoding/json calls a text write method,
// which writes it whole. A JSON write method's Go shape is the reflector's to
// describe, so it needs the acknowledgement the reflector asks for.
func TestSelfHeldCodecResponseBody(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	a, h := selfHeldAPI(t, reflect.TypeFor[SelfJSON]())
	registerGet(a, "/sp", SelfSP{{}})
	registerGet(a, "/text", SelfText{{}})
	registerGet(a, "/ptr-text", &SelfPtrText{{}})
	registerGet(a, "/ptr-texts", []SelfPtrText{{}})
	registerGet(a, "/ptr-map", &SelfPtrMap{})
	registerGet(a, "/json", SelfJSON{nil, {{}}})
	checkServed(t, h, "/sp", `{"items":{"type":"array"},"type":"array"}`, `[[]]`)
	checkServed(t, h, "/text", `{"type":"string"}`, `"t"`)
	checkServed(t, h, "/ptr-text", `{"type":["string","null"]}`, `"t"`)
	checkServed(t, h, "/ptr-texts", `{"items":{"type":"string"},"type":["array","null"]}`, `["t"]`)
	checkServed(t, h, "/ptr-map", `{"type":["string","null"]}`, `"t"`)
	checkServed(t, h, "/json", `{"$ref":"#/components/schemas/SelfJSON"}`, `[[],[[]]]`)

	b, _ := selfHeldAPI(t)
	assertPanicsWith(t, "adapters/huma: describing huma.SelfJSON: reflector: unacknowledged marshalers",
		func() { registerGet(b, "/json", SelfJSON{}) })
}

// A self-holding container with UnmarshalText and no write method registers
// as a response body with no acknowledgement, as one that does not hold
// itself does: encoding/json writes its Go shape, which the reflector
// describes once the bridge acknowledges it on its own copy of the
// reflector, leaving the caller's acknowledgements as they are.
func TestSelfHeldTextUnmarshalerResponseBody(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	acks := map[reflect.Type]bool{}
	r := &reflector.Reflector{Marshalers: acks}
	a := New(inputsGraph(t), include.DefaultOptions, "t", "1", WithConfig(WithReflector(r)))
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	registerGet(a, "/utext", SelfUText{{}, nil})
	registerGet(a, "/utext-nil", SelfUText(nil))
	checkServed(t, h, "/utext", `{"anyOf":[{"$ref":"#/components/schemas/SelfUText"},{"enum":[null],"type":"null"}]}`, `[[],null]`)
	checkServed(t, h, "/utext-nil", `{"anyOf":[{"$ref":"#/components/schemas/SelfUText"},{"enum":[null],"type":"null"}]}`, `null`)
	if len(acks) != 0 || len(r.Marshalers) != 0 {
		t.Errorf("the caller's Marshalers = %v, want it left empty", r.Marshalers)
	}
}

// A self-holding map cycle whose member writes text through a pointer, which
// encoding/json never calls on a map value, registers with no acknowledgement:
// the member is written as the map it is, as the reflector describes it, and
// only read through UnmarshalText, which a response is not.
func TestSelfHeldPointerTextMemberResponseBody(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	acks := map[reflect.Type]bool{}
	a := New(inputsGraph(t), include.DefaultOptions, "t", "1", WithConfig(WithReflector(&reflector.Reflector{Marshalers: acks})))
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	registerGet(a, "/ma", SelfMA3{"a": {"b": {}}})
	checkServed(t, h, "/ma", `{"anyOf":[{"$ref":"#/components/schemas/SelfMA3"},{"enum":[null],"type":"null"}]}`, `{"a":{"b":{}}}`)
	if len(acks) != 0 {
		t.Errorf("the caller's Marshalers = %v, want it left empty", acks)
	}
}

// A SchemaProvider elsewhere on a self-holding cycle keeps its schema whichever
// type of the cycle the body holds: the reflector would describe its Go shape.
func TestSelfHeldProviderOnCycleResponseBody(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	a, h := selfHeldAPI(t)
	registerGet(a, "/spa", SelfSPA{{}, nil})
	registerGet(a, "/spb", []SelfSPB{{}, nil})
	const want = `{"items":{"type":["array","null"]},"type":["array","null"]}`
	checkServed(t, h, "/spa", want, `[[],null]`)
	checkServed(t, h, "/spb", want, `[[],null]`)
}

// A response body is still refused where the bridge cannot describe what
// encoding/json writes: a self-holding container whose write method needs a
// pointer, met by value, which the reflector's component for it describes as
// the method's bytes, with the fix; one whose schema huma builds inline from
// a SchemaTransformer, with no $ref to end it; and one whose component name
// the component set binds to another type, which its $ref would describe, or
// gives another schema.
func TestSelfHeldResponseBodyPanics(t *testing.T) {
	if !inChild(t, 60*time.Second) {
		return
	}
	debug.SetMaxStack(64 << 20)
	const byValue = " holds itself, and encoding/json calls its write method only through a pointer, " +
		"which is not where it is met here (a response body, a map value, an element of an array held by value); " +
		"hold it through a pointer there (Body *"
	for name, c := range map[string]struct {
		register func(*API)
		want     string
	}{
		"slice":     {func(a *API) { registerGet(a, "/b", SelfPtrText{}) }, "adapters/huma: huma.SelfPtrText" + byValue + "SelfPtrText, map[K]*SelfPtrText, [N]*SelfPtrText) or give the method a value receiver"},
		"map":       {func(a *API) { registerGet(a, "/b", SelfPtrMap{}) }, "adapters/huma: huma.SelfPtrMap" + byValue + "SelfPtrMap, map[K]*SelfPtrMap, [N]*SelfPtrMap) or give the method a value receiver"},
		"map value": {func(a *API) { registerGet(a, "/b", map[string]SelfPtrText{}) }, "adapters/huma: huma.SelfPtrText" + byValue + "SelfPtrText, map[K]*SelfPtrText, [N]*SelfPtrText) or give the method a value receiver"},
		"transformer": {func(a *API) { registerGet(a, "/b", SelfST{}) },
			"adapters/huma: huma.SelfST holds itself: its elements reach huma.SelfST again through pointers, slices, arrays or maps with no struct between, " +
				"which huma describes inline from its SchemaTransformer, with no $ref to end it; wrap the recursive part in a named struct type"},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := selfHeldAPI(t)
			assertPanicsWith(t, c.want, func() { c.register(a) })
		})
	}
	for name, c := range map[string]struct {
		register func(*API)
		want     string
	}{
		"bound name": {func(a *API) {
			bindElsewhere(a, "SelfL")
			registerGet(a, "/b", SelfL{})
		}, `adapters/huma: huma.SelfL, which the reflector names "SelfL", a name the component set binds to another type; ` + eitherClashFix("huma.SelfL", "huma.SelfTree")},
		"bound member name": {func(a *API) {
			bindElsewhere(a, "SelfPB")
			registerGet(a, "/b", SelfPA{})
		}, `adapters/huma: huma.SelfPA reaches huma.SelfPB, which the reflector names "SelfPB", a name the component set binds to another type; ` + eitherClashFix("huma.SelfPB", "huma.SelfTree")},
		"taken name": {func(a *API) {
			type SelfL map[string]SelfL
			registerGet(a, "/a", SelfL{})
			registerGet(a, "/b", SelfL2{})
		}, `adapters/huma: huma.SelfL, which the reflector names "SelfL", a name the component set already gives a different schema ` +
			`(apidoc: component "SelfL" re-registered with a different schema); ` + nameClashFix},
		"taken member name": {func(a *API) {
			type SelfPB map[string]SelfPB
			registerGet(a, "/a", SelfPB{})
			registerGet(a, "/b", SelfPA{})
		}, `adapters/huma: huma.SelfPA reaches huma.SelfPB, which the reflector names "SelfPB", a name the component set already gives a different schema ` +
			`(apidoc: component "SelfPB" re-registered with a different schema); ` + nameClashFix},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := selfHeldAPI(t)
			assertPanicsExactly(t, c.want, func() { c.register(a) })
		})
	}
}

// SelfL2 is SelfL under a name a function's own SelfL does not shadow.
type SelfL2 = SelfL

// nameClashFix ends the refusal of a type whose reflector name the component
// set binds to another type or gives another schema.
const nameClashFix = "rename the type, or bind it to a component of its own with RegisterType and Add that component"

// eitherClashFix ends the refusal of c whose reflector name the component set
// gives to the type other, either of which may be the caller's.
func eitherClashFix(c, other string) string {
	return "rename whichever of " + c + " and " + other + " is yours, or bind it to a component of its own with RegisterType and Add that component"
}

// bindElsewhere binds name to SelfTree with a component that describes no
// self-holding container.
func bindElsewhere(a *API, name string) {
	a.Components().Add(name, apidoc.RawFragment(map[string]any{"type": "object"}))
	a.Components().RegisterType(reflect.TypeFor[SelfTree](), name)
}

// bindOwn binds SelfL to a component of its own, SelfLOwn, that describes it.
func bindOwn(a *API) {
	a.Components().Add("SelfLOwn", apidoc.RawFragment(map[string]any{"type": "array", "items": map[string]any{
		"anyOf": []any{map[string]any{"$ref": apidoc.RefPrefix + "SelfLOwn"}, map[string]any{"type": "null"}}}}))
	a.Components().RegisterType(reflect.TypeFor[SelfL](), "SelfLOwn")
}

// A struct body whose field reaches a self-holding container, directly, as
// an element or through a member of its cycle, is refused where the set binds
// the container's reflector name to another type, whose component its $ref
// would describe, or gives that name another schema, with the bare body's
// wording and fixes.
func TestSelfHeldReachedNameClashPanics(t *testing.T) {
	if !inChild(t, 60*time.Second) {
		return
	}
	debug.SetMaxStack(64 << 20)
	const bound, taken = "a name the component set binds to another type; ", "a name the component set already gives a different schema "
	for name, c := range map[string]struct {
		register func(*API)
		want     string
	}{
		"field": {func(a *API) { bindElsewhere(a, "SelfL"); registerGet(a, "/b", SelfW{}) },
			`adapters/huma: huma.SelfW reaches huma.SelfL, which the reflector names "SelfL", ` + bound + eitherClashFix("huma.SelfL", "huma.SelfTree")},
		"element": {func(a *API) { bindElsewhere(a, "SelfL"); registerGet(a, "/b", SelfLs{}) },
			`adapters/huma: huma.SelfLs reaches huma.SelfL, which the reflector names "SelfL", ` + bound + eitherClashFix("huma.SelfL", "huma.SelfTree")},
		"cycle member": {func(a *API) { bindElsewhere(a, "SelfPB"); registerGet(a, "/b", SelfPAW{}) },
			`adapters/huma: huma.SelfPAW reaches huma.SelfPB, which the reflector names "SelfPB", ` + bound + eitherClashFix("huma.SelfPB", "huma.SelfTree")},
		"taken field": {func(a *API) {
			type SelfL map[string]SelfL
			registerGet(a, "/a", SelfL{})
			registerGet(a, "/b", SelfW{})
		}, `adapters/huma: huma.SelfW reaches huma.SelfL, which the reflector names "SelfL", ` + taken +
			`(apidoc: component "SelfL" re-registered with a different schema); ` + nameClashFix},
		"taken cycle member": {func(a *API) {
			type SelfPB map[string]SelfPB
			registerGet(a, "/a", SelfPB{})
			registerGet(a, "/b", SelfPAW{})
		}, `adapters/huma: huma.SelfPAW reaches huma.SelfPB, which the reflector names "SelfPB", ` + taken +
			`(apidoc: component "SelfPB" re-registered with a different schema); ` + nameClashFix},
	} {
		t.Run(name, func(t *testing.T) {
			a, _ := selfHeldAPI(t)
			assertPanicsExactly(t, c.want, func() { c.register(a) })
		})
	}
}

// Both fixes of the name clash register, the struct body and the bare one
// alike, and serve bytes their schema accepts: binding the container to a
// component of its own, also where another schema takes its name, and
// renaming it; a name bound to another type whose component is the
// container's own schema, and a bound name the reflector gives no reached
// type, change nothing.
func TestSelfHeldNameClashFixesRegister(t *testing.T) {
	if !inChild(t, 60*time.Second) {
		return
	}
	debug.SetMaxStack(64 << 20)
	const ownRef = `{"$ref":"#/components/schemas/SelfLOwn"}`
	const wRef = `{"$ref":"#/components/schemas/SelfW"}`
	t.Run("own component", func(t *testing.T) {
		a, h := selfHeldAPI(t)
		bindElsewhere(a, "SelfL")
		bindOwn(a)
		registerGet(a, "/w", SelfW{L: SelfL{{}, nil}})
		registerGet(a, "/l", SelfL{{}, nil})
		checkServed(t, h, "/w", wRef, `{"l":[[],null]}`)
		checkServed(t, h, "/l", ownRef, `[[],null]`)
	})
	t.Run("own component, name taken", func(t *testing.T) {
		a, h := selfHeldAPI(t)
		type SelfL map[string]SelfL
		registerGet(a, "/a", SelfL{})
		bindOwn(a)
		registerGet(a, "/w", SelfW{L: SelfL2{{}, nil}})
		registerGet(a, "/l", SelfL2{{}, nil})
		checkServed(t, h, "/w", wRef, `{"l":[[],null]}`)
		checkServed(t, h, "/l", ownRef, `[[],null]`)
	})
	t.Run("bound to the same schema", func(t *testing.T) {
		a, h := selfHeldAPI(t)
		a.Components().Add("SelfL", apidoc.RawFragment(map[string]any{"type": "array", "items": map[string]any{
			"anyOf": []any{map[string]any{"$ref": apidoc.RefPrefix + "SelfL"}, map[string]any{"type": "null"}}}}))
		a.Components().RegisterType(reflect.TypeFor[SelfTree](), "SelfL")
		registerGet(a, "/w", SelfW{L: SelfL{{}, nil}})
		registerGet(a, "/l", SelfL{{}, nil})
		checkServed(t, h, "/w", wRef, `{"l":[[],null]}`)
		checkServed(t, h, "/l", selfLRef, `[[],null]`)
	})
	t.Run("renamed", func(t *testing.T) {
		a, h := selfHeldAPI(t)
		bindElsewhere(a, "SelfL")
		registerGet(a, "/w", SelfRenamedW{L: SelfRenamed{{}, nil}})
		registerGet(a, "/l", SelfRenamed{{}, nil})
		checkServed(t, h, "/w", `{"$ref":"#/components/schemas/SelfRenamedW"}`, `{"l":[[],null]}`)
		checkServed(t, h, "/l", `{"anyOf":[{"$ref":"#/components/schemas/SelfRenamed"},{"enum":[null],"type":"null"}]}`, `[[],null]`)
	})
	t.Run("unrelated bound name", func(t *testing.T) {
		a, h := selfHeldAPI(t)
		bindElsewhere(a, "SelfOther")
		registerGet(a, "/w", SelfW{L: SelfL{{}, nil}})
		registerGet(a, "/l", SelfL{{}, nil})
		checkServed(t, h, "/w", wRef, `{"l":[[],null]}`)
		checkServed(t, h, "/l", selfLRef, `[[],null]`)
	})
}

// A struct body reaching a named type the reflector defines a component for,
// whatever its kind, is refused with the same wording and fixes where the set
// gives the type's reflector name another schema, bound to another type or
// not, and registers where the component under that name is the type's own
// schema, where the type is bound to a component of its own, or where the
// bound name is another. A named type the reflector inlines is not refused.
func TestReachedNamedTypeNameClash(t *testing.T) {
	tags := apidoc.RawFragment(map[string]any{"type": "array", "items": map[string]any{"type": "string"}})
	enum := apidoc.RawFragment(map[string]any{"type": "string", "enum": []any{"a", "b"}})
	t.Run("slice", func(t *testing.T) { checkNameClash(t, "NamedTags", NamedTagsW{T: NamedTags{"x"}}, `{"t":["x"]}`, tags) })
	t.Run("enum", func(t *testing.T) { checkNameClash(t, "NamedEnum", NamedEnumW{E: "a"}, `{"e":"a"}`, enum) })
	integer := map[string]any{"type": "integer", "format": "int64"}
	t.Run("map", func(t *testing.T) {
		own := apidoc.RawFragment(map[string]any{"type": "object", "additionalProperties": integer})
		checkNameClash(t, "NamedMap", NamedMapW{M: NamedMap{"k": 1}}, `{"m":{"k":1}}`, own)
	})
	t.Run("array", func(t *testing.T) {
		own := apidoc.RawFragment(map[string]any{"type": "array", "minItems": 2, "maxItems": 2, "items": integer})
		checkNameClash(t, "NamedArr", NamedArrW{A: NamedArr{1, 2}}, `{"a":[1,2]}`, own)
	})
	t.Run("struct", func(t *testing.T) {
		own := apidoc.RawFragment(map[string]any{"type": "object", "properties": map[string]any{"x": map[string]any{"type": "string"}}, "required": []any{"x"}})
		checkNameClash(t, "NamedStruct", NamedStructW{P: NamedStruct{X: "x"}}, `{"p":{"x":"x"}}`, own)
	})
	t.Run("interface", func(t *testing.T) {
		checkNameClash(t, "NamedIface", NamedIfaceW{}, `{"s":null}`, apidoc.RawFragment(map[string]any{}))
	})
	t.Run("plain scalar", func(t *testing.T) {
		a, h := selfHeldAPI(t)
		bindElsewhere(a, "NamedPlain")
		registerGet(a, "/w", NamedPlainW{E: "x"})
		checkServed(t, h, "/w", `{"$ref":"#/components/schemas/NamedPlainW"}`, `{"e":"x"}`)
	})
	t.Run("plain container", func(t *testing.T) {
		a, h := selfHeldAPI(t)
		bindElsewhere(a, "NamedCSV")
		registerGet(a, "/w", NamedCSVW{C: NamedCSV{"a"}})
		checkServed(t, h, "/w", `{"$ref":"#/components/schemas/NamedCSVW"}`, `{"c":"a,b"}`)
	})
}

// checkNameClash runs TestReachedNamedTypeNameClash's rows for a body w whose
// field holds the named type the reflector names name and defines as own,
// served as wire.
func checkNameClash[W any](t *testing.T, name string, w W, wire string, own apidoc.Schema) {
	t.Helper()
	body := reflect.TypeFor[W]()
	reach := fmt.Sprintf("adapters/huma: %v reaches %v, which the reflector names %q, ", body, body.Field(0).Type, name)
	t.Run("bound", func(t *testing.T) {
		a, _ := selfHeldAPI(t)
		bindElsewhere(a, name)
		assertPanicsExactly(t, reach+"a name the component set binds to another type; "+
			eitherClashFix(body.Field(0).Type.String(), "huma.SelfTree"), func() { registerGet(a, "/w", w) })
	})
	t.Run("taken", func(t *testing.T) {
		a, _ := selfHeldAPI(t)
		a.Components().Add(name, apidoc.RawFragment(map[string]any{"type": "object"}))
		assertPanicsExactly(t, reach+"a name the component set already gives a different schema "+
			fmt.Sprintf("(apidoc: component %q re-registered with a different schema); ", name)+nameClashFix, func() { registerGet(a, "/w", w) })
	})
	for row, setup := range map[string]func(*API){
		"bound to the same schema": func(a *API) {
			a.Components().Add(name, own)
			a.Components().RegisterType(reflect.TypeFor[SelfTree](), name)
		},
		"own component": func(a *API) {
			bindElsewhere(a, name)
			a.Components().Add(name+"Own", own)
			a.Components().RegisterType(body.Field(0).Type, name+"Own")
		},
		"unrelated bound name": func(a *API) { bindElsewhere(a, "NamedOther") },
	} {
		t.Run(row, func(t *testing.T) {
			a, h := selfHeldAPI(t)
			setup(a)
			registerGet(a, "/w", w)
			checkServed(t, h, "/w", fmt.Sprintf(`{"$ref":"#/components/schemas/%s"}`, body.Name()), wire)
		})
	}
}
