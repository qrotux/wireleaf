package compat

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/apidoc"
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

type (
	subPK struct{ Hidden int }
	subPH struct {
		E subPK `json:"e"`
	}
	subPR struct {
		L []subPH `json:"l"`
	}
	subPHX struct {
		E subExposerK `json:"e"`
	}
	subPRX struct {
		L []subPHX `json:"l"`
	}

	// subPInlineAs is inline, and its fields are not subPK's.
	subPInlineAs struct {
		A string `json:"a"`
		B int    `json:"b"`
	}

	subPTPtrs struct {
		E []*int `json:"e"`
	}
	subPRPtrs struct {
		L []subPTPtrs `json:"l"`
	}
	subPTMap struct {
		E map[string]any `json:"e"`
	}
	subPRMap struct {
		L []subPTMap `json:"l"`
	}
	subPTInline struct {
		E subPInlineAs `json:"e"`
	}
	subPRInline struct {
		L []subPTInline `json:"l"`
	}
)

func (subPInlineAs) InlineJSONSchema() {}

func (subPH) PrepareJSONSchema(s *jsonschema.Schema) error { s.WithDescription("prepared"); return nil }
func (subPHX) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithDescription("prepared")
	return nil
}
func (subPTPtrs) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithDescription("prepared")
	return nil
}
func (subPTMap) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithDescription("prepared")
	return nil
}
func (subPTInline) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithDescription("prepared")
	return nil
}

// TestSubstitutePreparerReadBack pins that a Preparer's result is read back
// by As's Go type at a substituted field, as the walk built it.
func TestSubstitutePreparerReadBack(t *testing.T) {
	ptrs, anyMap, inline := reflect.TypeFor[[]*int](), reflect.TypeFor[map[string]any](), reflect.TypeFor[subPInlineAs]()
	key := reflect.TypeFor[subPK]()
	cases := []struct {
		name                         string
		subs                         map[reflect.Type]reflector.Substitute
		root, holder, twinRoot, twin reflect.Type
	}{
		{"pointer elements", map[reflect.Type]reflector.Substitute{key: {As: ptrs}},
			reflect.TypeFor[subPR](), reflect.TypeFor[subPH](), reflect.TypeFor[subPRPtrs](), reflect.TypeFor[subPTPtrs]()},
		{"map of any", map[reflect.Type]reflector.Substitute{key: {As: anyMap}},
			reflect.TypeFor[subPR](), reflect.TypeFor[subPH](), reflect.TypeFor[subPRMap](), reflect.TypeFor[subPTMap]()},
		{"InlineJSONSchema", map[reflect.Type]reflector.Substitute{key: {As: inline}},
			reflect.TypeFor[subPR](), reflect.TypeFor[subPH](), reflect.TypeFor[subPRInline](), reflect.TypeFor[subPTInline]()},
		{"key declares JSONSchema", map[reflect.Type]reflector.Substitute{reflect.TypeFor[subExposerK](): {As: ptrs}},
			reflect.TypeFor[subPRX](), reflect.TypeFor[subPHX](), reflect.TypeFor[subPRPtrs](), reflect.TypeFor[subPTPtrs]()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := (&reflector.Reflector{Substitutes: c.subs}).ReflectComponents([]reflect.Type{c.root}, nil)
			if err != nil {
				t.Fatal(err)
			}
			// The substituted field takes the struct key's verdict, so the
			// twin's slice or map field is asked about as the key.
			var keyType reflect.Type
			for k := range c.subs {
				keyType = k
			}
			asKey := func(f reflect.StructField) apidoc.Verdict {
				if f.Name == "E" {
					f.Type = keyType
				}
				return apidoc.DefaultNullability(f)
			}
			want, err := (&reflector.Reflector{Nullability: asKey}).ReflectComponents([]reflect.Type{c.twinRoot}, nil)
			if err != nil {
				t.Fatal(err)
			}
			g, _ := json.Marshal(got)
			w, _ := json.Marshal(want)
			root, holder := c.root.Name(), c.holder.Name()
			twin := strings.NewReplacer(`"`+root+`"`, `"`+c.twinRoot.Name()+`"`, `"`+holder+`"`, `"`+c.twin.Name()+`"`,
				`/`+holder+`"`, `/`+c.twin.Name()+`"`).Replace(string(g))
			// Renamed components sort again by their new names.
			var renamed map[string]json.RawMessage
			if err := json.Unmarshal([]byte(twin), &renamed); err != nil {
				t.Fatal(err)
			}
			if g, _ = json.Marshal(renamed); string(g) != string(w) {
				t.Errorf("got  %s\nwant %s", g, w)
			}
		})
	}
}

type (
	// subNullTextK writes a string; its own field is not on the wire.
	subNullTextK struct{ Hidden int }

	subNullPrep struct {
		P subNullTextK            `json:"p"`
		O subNullTextK            `json:"o,omitempty"`
		L []subNullTextK          `json:"l"`
		M map[string]subNullTextK `json:"m"`
		R []subPK                 `json:"r"`
	}
	// subNullWalked is subNullPrep without a Preparer.
	subNullWalked struct {
		P subNullTextK            `json:"p"`
		O subNullTextK            `json:"o,omitempty"`
		L []subNullTextK          `json:"l"`
		M map[string]subNullTextK `json:"m"`
		R []subPK                 `json:"r"`
	}
)

func (subNullTextK) MarshalJSON() ([]byte, error) { return []byte(`"a"`), nil }

var subNullPrepInput string

func (subNullPrep) PrepareJSONSchema(s *jsonschema.Schema) error {
	b, err := json.Marshal(s)
	subNullPrepInput = string(b)
	return err
}

// TestSubstituteNullPreparer pins that a Preparer is handed its type's schema
// with no null a Null entry adds, and that its result gets the null back, as
// the walk gives it.
func TestSubstituteNullPreparer(t *testing.T) {
	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[subNullTextK](): {As: reflect.TypeFor[string](), Null: true},
		reflect.TypeFor[subPK]():        {As: reflect.TypeFor[subSwAs](), Null: true},
	}}
	subNullPrepInput = ""
	got := walkJSON(t, r, reflect.TypeFor[subNullPrep]())
	if subNullPrepInput == "" || strings.Contains(subNullPrepInput, "null") {
		t.Errorf("Preparer input: %s, want one with no null", subNullPrepInput)
	}
	want := `{"subNullWalked":{"type":"object","properties":{` +
		`"p":{"type":["string","null"]},"o":{"type":["string","null"]},` +
		`"l":{"type":["array","null"],"items":{"type":["string","null"]}},` +
		`"m":{"type":["object","null"],"additionalProperties":{"type":["string","null"]}},` +
		`"r":{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/subSwAs"},{"type":"null","enum":[null]}]}}},` +
		`"required":["p","o","l","m","r"]},` +
		`"subSwAs":{"type":"object","properties":{"s":{"type":"string"}},"required":["s"]}}`
	if walked := walkJSON(t, r, reflect.TypeFor[subNullWalked]()); walked != want {
		t.Errorf("walked:\n got  %s\n want %s", walked, want)
	}
	if prepared := strings.Replace(got, `"subNullPrep"`, `"subNullWalked"`, 1); prepared != want {
		t.Errorf("prepared:\n got  %s\n want %s", got, want)
	}
}
