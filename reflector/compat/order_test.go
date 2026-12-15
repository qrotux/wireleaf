package compat

import (
	"encoding/json"
	"reflect"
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
	name string
	a, b reflect.Type
}

func swaggestOrderPairs() []orderPair {
	pair := func(a, b reflect.Type) orderPair {
		return orderPair{a.Name() + "_" + b.Name(), a, b}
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

// TestReachOrderSwaggestPairs pins that reflecting [A, B] and [B, A] through
// the public reflector gives the same bytes for every pair.
func TestReachOrderSwaggestPairs(t *testing.T) {
	reflectOnce := func(t *testing.T, roots ...reflect.Type) string {
		t.Helper()
		roShared = newShared()
		out, err := (&reflector.Reflector{}).ReflectComponents(roots, nil)
		if err != nil {
			t.Fatalf("%v: %v", roots, err)
		}
		b, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for _, p := range swaggestOrderPairs() {
		t.Run(p.name, func(t *testing.T) {
			ab := reflectOnce(t, p.a, p.b)
			ba := reflectOnce(t, p.b, p.a)
			if ab != ba {
				t.Errorf("reach order changes the result:\n [A, B] %s\n [B, A] %s", ab, ba)
			}
		})
	}
}
