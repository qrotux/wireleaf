package reflector_test

import (
	"encoding/json"
	"reflect"
	"strconv"
	"testing"

	"github.com/swaggest/jsonschema-go"
)

type (
	pbLeaf struct {
		A int `json:"a"`
	}
	// pbPrep's Preparer writes into each property's description what it sees
	// there: whether it is a bare reference, and its type.
	pbPrep struct {
		L  *pbLeaf   `json:"l"`
		S  *string   `json:"s"`
		LS []*pbLeaf `json:"ls"`
	}
)

func (pbPrep) PrepareJSONSchema(s *jsonschema.Schema) error {
	seen := func(p *jsonschema.Schema) string {
		t, _ := json.Marshal(p.Type)
		return "ref=" + strconv.FormatBool(p.Ref != nil) + " type=" + string(t)
	}
	for name, p := range s.Properties {
		o := p.TypeObject
		d := seen(o)
		if o.Items != nil && o.Items.SchemaOrBool != nil {
			d += " items " + seen(o.Items.SchemaOrBool.TypeObject)
		}
		o.WithDescription(d)
		s.Properties[name] = p
	}
	return nil
}

// TestPreparerSeesUnnulledSchema pins what a Preparer is handed: the type's
// own schema before any null a reach adds, its properties' from the policy
// and its pointer elements' alike.
func TestPreparerSeesUnnulledSchema(t *testing.T) {
	want := `{"pbLeaf":{"type":"object","properties":{"a":{"type":"integer"}},"required":["a"]},"pbPrep":{"type":"object","properties":{` +
		`"l":{"anyOf":[{"$ref":"#/components/schemas/pbLeaf"},{"type":"null"}],"description":"ref=true type=null"},` +
		`"s":{"type":["string","null"],"description":"ref=false type=\"string\""},` +
		`"ls":{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/pbLeaf"},{"type":"null"}]},"description":"ref=false type=\"array\" items ref=true type=null"}},` +
		`"required":["l","s","ls"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[pbPrep]()); got != want {
		t.Errorf("pbPrep:\n got  %s\n want %s", got, want)
	}
}

type (
	pbA struct {
		B []pbB `json:"b"`
	}
	// pbB's Preparer adds null to its type, so a reference to it from an
	// element admits null, also one met while pbB is being built.
	pbB struct {
		A []pbA `json:"a"`
		X int   `json:"x"`
	}
)

func (pbB) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.AddType(jsonschema.Null)
	return nil
}

func TestPreparerDeclaredNullIsOrderIndependent(t *testing.T) {
	want := `{"pbA":{"type":"object","properties":{"b":{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/pbB"},{"type":"null"}]}}},"required":["b"]},` +
		`"pbB":{"type":"object","properties":{"a":{"type":"array","items":{"$ref":"#/components/schemas/pbA"}},"x":{"type":"integer"}},"required":["a","x"]}}`
	a, b := reflect.TypeFor[pbA](), reflect.TypeFor[pbB]()
	for _, roots := range [][]reflect.Type{{a, b}, {b, a}} {
		if got := walkJSON(t, nil, roots...); got != want {
			t.Errorf("%v:\n got  %s\n want %s", roots, got, want)
		}
	}
}
