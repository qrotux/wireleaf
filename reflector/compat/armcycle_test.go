package compat

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"reflect"
	"runtime/debug"
	"testing"
	"time"

	oracle "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/swaggest/jsonschema-go"
)

// xcX and xcY are named types whose JSONSchemaOneOf templates hold each
// other; the holders reach them at every kind of reach.
type (
	xcX    struct{}
	xcY    struct{}
	xcBoth struct {
		X xcX `json:"x"`
		Y xcY `json:"y"`
	}
	xcOne struct {
		X xcX `json:"x"`
	}
	xcPtr struct {
		X *xcX `json:"x"`
		Y *xcY `json:"y"`
	}
	xcElems struct {
		X []xcX `json:"x"`
		Y []xcY `json:"y"`
	}
	xcPtrElems struct {
		X []*xcX `json:"x"`
		Y []*xcY `json:"y"`
	}
	xcMaps struct {
		X map[string]xcX `json:"x"`
		Y map[string]xcY `json:"y"`
	}
	xcHeld    struct{}
	xcArmHold struct {
		P *xcHeld `json:"p"`
	}
)

func (xcX) JSONSchemaOneOf() []any    { return []any{xcY{}, ""} }
func (xcY) JSONSchemaOneOf() []any    { return []any{xcX{}, 0} }
func (xcHeld) InlineJSONSchema()      {}
func (xcHeld) JSONSchemaOneOf() []any { return []any{xcX{}, true} }

// xcPX and xcPY are such a cycle of types with a Preparer.
type (
	xcPX   struct{}
	xcPY   struct{}
	xcPrep struct {
		X xcPX `json:"x"`
		Y xcPY `json:"y"`
	}
)

func (xcPX) JSONSchemaOneOf() []any                       { return []any{xcPY{}, ""} }
func (xcPY) JSONSchemaOneOf() []any                       { return []any{xcPX{}, 0} }
func (xcPX) PrepareJSONSchema(s *jsonschema.Schema) error { s.WithDescription("x"); return nil }
func (xcPY) PrepareJSONSchema(s *jsonschema.Schema) error { s.WithDescription("y"); return nil }

// xcAX's oneOf template is xcAY, whose anyOf template holds xcAX again.
type (
	xcAX  struct{}
	xcAY  struct{}
	xcAny struct {
		X xcAX `json:"x"`
		Y xcAY `json:"y"`
	}
)

func (xcAX) JSONSchemaOneOf() []any { return []any{xcAY{}, ""} }
func (xcAY) JSONSchemaAnyOf() []any {
	return []any{struct {
		X xcAX `json:"x"`
	}{}, 0}
}

// xcU1 and xcU2 name each other beside a shared struct arm, reached as a
// pointer element and as a map value, in both field orders.
type (
	xcU1  struct{}
	xcU2  struct{}
	xcCat struct {
		X int `json:"x"`
	}
	xcTwo struct {
		A []*xcU1         `json:"a"`
		B map[string]xcU2 `json:"b"`
	}
	xcTwoRev struct {
		B map[string]xcU2 `json:"b"`
		A []*xcU1         `json:"a"`
	}
)

func (xcU1) JSONSchemaOneOf() []any { return []any{xcU2{}, xcCat{}} }
func (xcU2) JSONSchemaOneOf() []any { return []any{xcU1{}, xcCat{}} }

// xcTX, xcTY and xcTZ close a cycle of three.
type (
	xcTX  struct{}
	xcTY  struct{}
	xcTZ  struct{}
	xcTri struct {
		X xcTX `json:"x"`
		Y xcTY `json:"y"`
		Z xcTZ `json:"z"`
	}
)

func (xcTX) JSONSchemaOneOf() []any { return []any{xcTY{}, ""} }
func (xcTY) JSONSchemaOneOf() []any { return []any{xcTZ{}, 0} }
func (xcTZ) JSONSchemaOneOf() []any { return []any{xcTX{}, true} }

// xcUnions are xcU1 and xcU2. Under oneOf a value of xcCat matches both arms
// of each, the second through the other's component, so neither admits one.
var xcUnions = map[string]string{
	"xcU1":  `{"oneOf":[` + xcRef + `xcU2"},` + xcRef + `xcCat"}]}`,
	"xcU2":  `{"oneOf":[` + xcRef + `xcU1"},` + xcRef + `xcCat"}]}`,
	"xcCat": `{"type":"object","properties":{"x":` + xcInt + `},"required":["x"]}`,
}

const (
	xcRef    = `{"$ref":"#/components/schemas/`
	xcString = `{"type":"string"}`
	xcInt    = `{"type":"integer","format":"int64"}`
	xcBool   = `{"type":"boolean"}`
)

// TestTemplateCycleAtEveryReach pins that a cycle of named types through
// their sub-schema exposer templates is cut by component references however
// the types are reached: each arm is a $ref to the next type's component.
// It runs in a child process, which a stack overflow fails.
func TestTemplateCycleAtEveryReach(t *testing.T) {
	if !inChild(t, 60*time.Second) {
		return
	}
	debug.SetMaxStack(64 << 20)
	pair := map[string]string{
		"xcX": `{"oneOf":[` + xcRef + `xcY"},` + xcString + `]}`,
		"xcY": `{"oneOf":[` + xcRef + `xcX"},` + xcInt + `]}`,
	}
	type check struct {
		root        reflect.Type
		valid, fail string
	}
	var (
		both  = check{reflect.TypeFor[xcBoth](), `{"x":"a","y":1}`, `{"x":true,"y":1}`}
		armed = check{reflect.TypeFor[xcArmHold](), `{"p":1}`, `{"p":{}}`}
		x     = check{reflect.TypeFor[xcX](), `"a"`, `true`}
	)
	for _, c := range []struct {
		name   string
		roots  []reflect.Type
		want   map[string]string
		checks []check
	}{
		{"field both", []reflect.Type{both.root}, pair, []check{both}},
		{"field one", []reflect.Type{reflect.TypeFor[xcOne]()}, pair,
			[]check{{reflect.TypeFor[xcOne](), `{"x":1}`, `{"x":true}`}}},
		{"pointer field", []reflect.Type{reflect.TypeFor[xcPtr]()}, pair,
			[]check{{reflect.TypeFor[xcPtr](), `{"x":null,"y":"a"}`, `{"x":true,"y":null}`}}},
		{"element", []reflect.Type{reflect.TypeFor[xcElems]()}, pair,
			[]check{{reflect.TypeFor[xcElems](), `{"x":["a",1],"y":null}`, `{"x":[true],"y":[]}`}}},
		{"pointer element", []reflect.Type{reflect.TypeFor[xcPtrElems]()}, pair,
			[]check{{reflect.TypeFor[xcPtrElems](), `{"x":["a",null],"y":[1]}`, `{"x":[true],"y":[]}`}}},
		{"map value", []reflect.Type{reflect.TypeFor[xcMaps]()}, pair,
			[]check{{reflect.TypeFor[xcMaps](), `{"x":{"k":"a"},"y":null}`, `{"x":{"k":true},"y":{}}`}}},
		{"root one", []reflect.Type{x.root}, pair, []check{x}},
		{"root both", []reflect.Type{x.root, reflect.TypeFor[xcY]()}, pair,
			[]check{x, {reflect.TypeFor[xcY](), `1`, `true`}}},
		{"arm", []reflect.Type{armed.root}, pair, []check{armed}},
		{"arm then field", []reflect.Type{armed.root, both.root}, pair, []check{armed, both}},
		{"field then arm", []reflect.Type{both.root, armed.root}, pair, []check{both, armed}},
		{"preparer", []reflect.Type{reflect.TypeFor[xcPrep]()}, map[string]string{
			"xcPX": `{"oneOf":[` + xcRef + `xcPY"},` + xcString + `],"description":"x"}`,
			"xcPY": `{"oneOf":[` + xcRef + `xcPX"},` + xcInt + `],"description":"y"}`,
		}, []check{{reflect.TypeFor[xcPrep](), `{"x":"a","y":1}`, `{"x":true,"y":1}`}}},
		{"anyOf holder", []reflect.Type{reflect.TypeFor[xcAny]()}, map[string]string{
			"xcAX": `{"oneOf":[` + xcRef + `xcAY"},` + xcString + `]}`,
			"xcAY": `{"anyOf":[{"type":"object","properties":{"x":` + xcRef + `xcAX"}},"required":["x"]},` + xcInt + `]}`,
		}, []check{{reflect.TypeFor[xcAny](), `{"x":"a","y":{"x":1}}`, `{"x":true,"y":1}`}}},
		{"pointer element and map value", []reflect.Type{reflect.TypeFor[xcTwo]()}, xcUnions,
			[]check{{reflect.TypeFor[xcTwo](), `{"a":[null],"b":{}}`, `{"a":[true],"b":null}`}}},
		{"map value and pointer element", []reflect.Type{reflect.TypeFor[xcTwoRev]()}, xcUnions,
			[]check{{reflect.TypeFor[xcTwoRev](), `{"b":null,"a":null}`, `{"b":{"k":true},"a":[]}`}}},
		{"three", []reflect.Type{reflect.TypeFor[xcTri]()}, map[string]string{
			"xcTX": `{"oneOf":[` + xcRef + `xcTY"},` + xcString + `]}`,
			"xcTY": `{"oneOf":[` + xcRef + `xcTZ"},` + xcInt + `]}`,
			"xcTZ": `{"oneOf":[` + xcRef + `xcTX"},` + xcBool + `]}`,
		}, []check{{reflect.TypeFor[xcTri](), `{"x":"a","y":1,"z":true}`, `{"x":{},"y":1,"z":true}`}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := reflectWith(t, nil, c.roots...)
			if err != nil {
				t.Fatal(err)
			}
			for name, want := range c.want {
				if got := componentJSON(t, out, name); got != want {
					t.Errorf("%s:\n got  %s\n want %s", name, got, want)
				}
			}
			for _, k := range c.checks {
				sch, err := componentsValidator(out, k.root)
				if err != nil {
					t.Fatalf("%s: %v", k.root.Name(), err)
				}
				if err := xcValidate(sch, k.valid); err != nil {
					t.Errorf("%s %s: %v", k.root.Name(), k.valid, err)
				}
				if xcValidate(sch, k.fail) == nil {
					t.Errorf("%s %s: accepted", k.root.Name(), k.fail)
				}
			}
		})
	}
}

func xcValidate(sch *oracle.Schema, doc string) error {
	v, err := oracle.UnmarshalJSON(bytes.NewReader([]byte(doc)))
	if err != nil {
		return err
	}
	return sch.Validate(v)
}

// xcChildEnv names the test a child process of the test binary runs.
const xcChildEnv = "WIRELEAF_COMPAT_CHILD"

// inChild reports whether the calling test runs in the child process it
// starts, bounded by timeout, so that a fatal stack overflow there fails the
// test instead of ending the run. The parent fails unless the child passes.
func inChild(t *testing.T, timeout time.Duration) bool {
	t.Helper()
	if os.Getenv(xcChildEnv) == t.Name() {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1", "-test.timeout="+timeout.String())
	cmd.Env = append(os.Environ(), xcChildEnv+"="+t.Name(), "GOMEMLIMIT=2GiB")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if len(out) > 4000 {
			out = out[:4000]
		}
		t.Fatalf("child run of %s: %v\n%s", t.Name(), err, out)
	}
	return false
}
