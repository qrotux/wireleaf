package compat

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/reflector"
)

func nullFirstEnum() jsonschema.Schema {
	var s jsonschema.Schema
	s.AddType(jsonschema.Null)
	s.AddType(jsonschema.String)
	s.Enum = []any{"a", "b"}
	return s
}

// roCode declares a null-first nullable enum through an Exposer.
type roCode string

func (roCode) JSONSchema() (jsonschema.Schema, error) { return nullFirstEnum(), nil }

type roCodeP string

func (*roCodeP) JSONSchema() (jsonschema.Schema, error) { return nullFirstEnum(), nil }

func newShared() jsonschema.Schema {
	var s jsonschema.Schema
	s.AddType(jsonschema.Null)
	s.AddType(jsonschema.String)
	return s
}

// roShared is a package-level schema value that the reflector may edit in
// place; the test rebuilds it before each reflection.
var roShared = newShared()

type roCached string

func (roCached) JSONSchema() (jsonschema.Schema, error) { return roShared, nil }

// roPrep declares null and an enum through a Preparer.
type roPrep string

func (roPrep) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.AddType(jsonschema.Null)
	s.Enum = []any{"a", "b"}
	return nil
}

type roPrepObj struct {
	A int `json:"a"`
}

func (roPrepObj) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.AddType(jsonschema.Null)
	return nil
}

type roArm struct{}

func (roArm) JSONSchemaOneOf() []any { return []any{roCode(""), 1} }

type roNot struct{}

func (roNot) JSONSchemaNot() any { return roCode("") }

type (
	roCodeProp struct {
		V roCode `json:"v"`
	}
	roCodeElem struct {
		V []roCode `json:"v"`
	}
	roCodeMap struct {
		V map[string]roCode `json:"v"`
	}
	roCodePtrProp struct {
		V *roCode `json:"v"`
	}
	roCodeOmitProp struct {
		V roCode `json:"v,omitempty"`
	}
	roArmHolder struct {
		A roArm `json:"a"`
	}
	roNotHolder struct {
		N roNot `json:"n"`
	}
	roCodePProp struct {
		V roCodeP `json:"v"`
	}
	roCodePElem struct {
		V []roCodeP `json:"v"`
	}
	roCachedProp struct {
		V roCached `json:"v"`
	}
	roCachedElem struct {
		V []roCached `json:"v"`
	}
	roPrepProp struct {
		V roPrep `json:"v"`
	}
	roPrepElem struct {
		V []roPrep `json:"v"`
	}
	roPrepObjProp struct {
		V roPrepObj `json:"v"`
	}
	roPrepObjElem struct {
		V []roPrepObj `json:"v"`
	}
)

type orderPair struct {
	name string // "<A>\t<B>", the key in order-unequal.txt
	a, b reflect.Type
}

func swaggestOrderPairs() []orderPair {
	pair := func(a, b reflect.Type) orderPair {
		return orderPair{a.Name() + "\t" + b.Name(), a, b}
	}
	prop := reflect.TypeFor[roCodeProp]()
	return []orderPair{
		pair(prop, reflect.TypeFor[roCodeElem]()),
		pair(prop, reflect.TypeFor[roCodeMap]()),
		pair(prop, reflect.TypeFor[roArmHolder]()),
		pair(prop, reflect.TypeFor[roNotHolder]()),
		pair(prop, reflect.TypeFor[roCodePtrProp]()),
		pair(prop, reflect.TypeFor[roCodeOmitProp]()),
		pair(reflect.TypeFor[roCodePProp](), reflect.TypeFor[roCodePElem]()),
		pair(reflect.TypeFor[roCachedProp](), reflect.TypeFor[roCachedElem]()),
		pair(reflect.TypeFor[roPrepProp](), reflect.TypeFor[roPrepElem]()),
		pair(reflect.TypeFor[roPrepObjProp](), reflect.TypeFor[roPrepObjElem]()),
		pair(reflect.TypeFor[HkP1](), reflect.TypeFor[HkP2]()),
	}
}

const orderUnequalPath = "testdata/order-unequal.txt"

// readOrderUnequal parses the pairs whose two orders differ; it rejects an
// unsorted, repeated or malformed line, so the list stays exact.
func readOrderUnequal(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(orderUnequalPath)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	var prev string
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if a, b, ok := strings.Cut(line, "\t"); !ok || a == "" || b == "" || strings.Contains(b, "\t") {
			t.Fatalf("%s: %q: want <A>\\t<B>", orderUnequalPath, line)
		}
		if line <= prev {
			t.Fatalf("%s: %q is out of order or repeated", orderUnequalPath, line)
		}
		prev = line
		out[line] = true
	}
	return out
}

// TestReachOrderSwaggestPairs pins that reflecting [A, B] and [B, A] through
// the public reflector gives the same bytes, except for the listed pairs,
// which must still differ.
func TestReachOrderSwaggestPairs(t *testing.T) {
	listed := readOrderUnequal(t)
	seen := map[string]bool{}
	reflectOnce := func(roots ...reflect.Type) string {
		roShared = newShared()
		return output(false)((&reflector.Reflector{}).ReflectComponents(roots, nil))
	}
	for _, p := range swaggestOrderPairs() {
		seen[p.name] = true
		t.Run(strings.ReplaceAll(p.name, "\t", "_"), func(t *testing.T) {
			ab := reflectOnce(p.a, p.b)
			ba := reflectOnce(p.b, p.a)
			if ab == "error" || ba == "error" {
				t.Fatalf("a pair must reflect in both orders: [A, B] %s, [B, A] %s", ab, ba)
			}
			switch equal := ab == ba; {
			case equal && listed[p.name]:
				t.Errorf("listed as order-dependent but both orders agree:\n%s", ab)
			case !equal && !listed[p.name]:
				t.Errorf("reach order changes the result:\n [A, B] %s\n [B, A] %s", ab, ba)
			}
		})
	}
	for name := range listed {
		if !seen[name] {
			t.Errorf("%s lists %q, which is not a tested pair", orderUnequalPath, name)
		}
	}
}
