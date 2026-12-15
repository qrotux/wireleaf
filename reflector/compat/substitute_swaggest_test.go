package compat

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/reflector"
)

type (
	subSwAs struct {
		S string `json:"s"`
	}
	subExposerK  struct{ Hidden int }
	subPreparerK struct{ Hidden int }

	// subPrepHolder is a Preparer type reached as an element, whose own
	// schema is read by a walk of its own to learn whether it admits null.
	subPrepHolder struct {
		E subExposerK `json:"e"`
	}
	subPrepHolderTwin struct {
		E subSwAs `json:"e"`
	}

	subSwHolder struct {
		E subExposerK     `json:"e"`
		P *subPreparerK   `json:"p"`
		L []subPrepHolder `json:"l"`
	}
	subSwTwin struct {
		E subSwAs             `json:"e"`
		P *subSwAs            `json:"p"`
		L []subPrepHolderTwin `json:"l"`
	}
)

var subSwCalls int

func (subExposerK) JSONSchema() (jsonschema.Schema, error) {
	subSwCalls++
	var s jsonschema.Schema
	s.AddType(jsonschema.Integer)
	return s, nil
}

func (subPreparerK) PrepareJSONSchema(*jsonschema.Schema) error {
	subSwCalls++
	return nil
}

func (subPrepHolder) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithDescription("prepared")
	return nil
}

func (subPrepHolderTwin) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithDescription("prepared")
	return nil
}

// TestSubstituteSwaggestHooksNeverRun pins that an entry wins over the
// schema its key exposes and that a key's Preparer never runs, also inside a
// Preparer type's own walk.
func TestSubstituteSwaggestHooksNeverRun(t *testing.T) {
	as := reflect.TypeFor[subSwAs]()
	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[subExposerK]():  {As: as},
		reflect.TypeFor[subPreparerK](): {As: as},
	}}
	subSwCalls = 0
	got, err := r.ReflectComponents([]reflect.Type{reflect.TypeFor[subSwHolder]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if subSwCalls != 0 {
		t.Errorf("the keys' schema methods ran %d times, want 0", subSwCalls)
	}
	want, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[subSwTwin]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	twin := strings.NewReplacer(`"subSwHolder"`, `"subSwTwin"`, `"subPrepHolder"`, `"subPrepHolderTwin"`,
		`/subPrepHolder"`, `/subPrepHolderTwin"`).Replace(string(g))
	if twin != string(w) {
		t.Errorf("got  %s\nwant %s", g, w)
	}
}
