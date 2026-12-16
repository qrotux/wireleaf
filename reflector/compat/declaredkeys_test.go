package compat

import (
	"errors"
	"reflect"
	"testing"

	oracle "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/swaggest/jsonschema-go"
)

type (
	dkOpen        struct{}
	dkClosedRef   struct{}
	dkRequiredRef struct{}
	dkItemsTrue   struct{}
	dkNoItems     struct{}
	dkOracle      struct {
		O dkOpen        `json:"o"`
		C dkClosedRef   `json:"c"`
		R dkRequiredRef `json:"r"`
		T dkItemsTrue   `json:"t"`
		Z dkNoItems     `json:"z"`
	}
)

func (dkOpen) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"object"}`), nil }
func (dkClosedRef) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"$ref":"#/definitions/dkOpen","additionalProperties":false}`), nil
}
func (dkRequiredRef) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"allOf":[{"$ref":"#/definitions/dkOpen"},{"required":["a"]}]}`), nil
}
func (dkItemsTrue) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"array","items":true}`), nil
}

// dkNoItems is the fix a refused "items": false names.
func (dkNoItems) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"array","maxItems":0}`), nil
}

// TestDeclaredKeyOracle pins the validator's reading of what a declared
// keyword beside a $ref keeps: additionalProperties beside the $ref of an
// open object closes it, and required in an allOf arm of its own applies; an
// items true admits any element, and maxItems 0 none.
func TestDeclaredKeyOracle(t *testing.T) {
	root := reflect.TypeFor[dkOracle]()
	for _, doc := range []string{
		`{"o":{"a":1},"c":{},"r":{"a":1},"t":[1,"x"],"z":[]}`,
	} {
		if err := validateDoc(nil, root, []byte(doc)); err != nil {
			t.Errorf("%s: %v", doc, err)
		}
	}
	for _, doc := range []string{
		`{"o":{},"c":{"a":1},"r":{"a":1},"t":[],"z":[]}`,
		`{"o":{},"c":{},"r":{},"t":[],"z":[]}`,
		`{"o":{},"c":{},"r":{"a":1},"t":[],"z":[1]}`,
	} {
		var invalid *oracle.ValidationError
		if err := validateDoc(nil, root, []byte(doc)); !errors.As(err, &invalid) {
			t.Errorf("%s: err = %v, want a validation error", doc, err)
		}
	}
}

type (
	dkArmed         struct{ A int }
	dkArmedNoop     struct{ A int }
	dkArmedText     string
	dkArmedTextNoop string
	dkArmedRequired struct{ A int }
	dkArmedRetyped  struct{ A int }
	// dkTarget is an object arm that dkMapArmed's values and dkClosedArmed's
	// closed object would refuse, were their walked shape kept beside it.
	dkTarget       struct{ B string }
	dkMapArmed     map[string]int
	dkMapArmedNoop map[string]int
	dkClosedArmed  struct {
		_ struct{} `additionalProperties:"false"`
		A int
	}
	dkClosedArmedNoop struct {
		_ struct{} `additionalProperties:"false"`
		A int
	}
	dkArmedHold struct {
		A  dkArmed           `json:"a"`
		AN dkArmedNoop       `json:"an"`
		T  dkArmedText       `json:"t"`
		TN dkArmedTextNoop   `json:"tn"`
		M  dkMapArmed        `json:"m"`
		MN dkMapArmedNoop    `json:"mn"`
		C  dkClosedArmed     `json:"c"`
		CN dkClosedArmedNoop `json:"cn"`
	}
	dkRefPrepared struct{ A int }
	dkRefWidened  struct{ A int }
	dkRefHold     struct {
		R dkRefPrepared `json:"r"`
	}
)

func (dkMapArmed) JSONSchemaOneOf() []any                            { return []any{dkTarget{}, ""} }
func (dkMapArmedNoop) JSONSchemaOneOf() []any                        { return []any{dkTarget{}, ""} }
func (dkMapArmedNoop) PrepareJSONSchema(*jsonschema.Schema) error    { return nil }
func (dkClosedArmed) JSONSchemaOneOf() []any                         { return []any{dkTarget{}, ""} }
func (dkClosedArmedNoop) JSONSchemaOneOf() []any                     { return []any{dkTarget{}, ""} }
func (dkClosedArmedNoop) PrepareJSONSchema(*jsonschema.Schema) error { return nil }
func (dkRefPrepared) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithRef("#/definitions/dkTarget")
	return nil
}
func (dkRefWidened) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithRef("#/definitions/dkTarget")
	s.WithPropertiesItem("extra", (&jsonschema.Schema{}).WithType(jsonschema.String.Type()).ToSchemaOrBool())
	return nil
}

func (dkArmed) JSONSchemaOneOf() []any                             { return []any{"", 0} }
func (dkArmedNoop) JSONSchemaOneOf() []any                         { return []any{"", 0} }
func (dkArmedNoop) PrepareJSONSchema(*jsonschema.Schema) error     { return nil }
func (dkArmedText) JSONSchemaOneOf() []any                         { return []any{"", 0} }
func (dkArmedTextNoop) JSONSchemaOneOf() []any                     { return []any{"", 0} }
func (dkArmedTextNoop) PrepareJSONSchema(*jsonschema.Schema) error { return nil }
func (dkArmedRequired) JSONSchemaOneOf() []any                     { return []any{"", 0} }
func (dkArmedRequired) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithRequired("A")
	return nil
}
func (dkArmedRetyped) JSONSchemaOneOf() []any { return []any{"", 0} }
func (dkArmedRetyped) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithType(jsonschema.String.Type())
	return nil
}

// TestPreparerWalkedShapeGivesWay pins that the walked shape the walker hands
// a Preparer beside its arms, left unchanged, gives way to the arms as it does
// without a Preparer, while a keyword the Preparer adds or changes beside the
// arms is refused.
func TestPreparerWalkedShapeGivesWay(t *testing.T) {
	out, err := reflectWith(t, nil, reflect.TypeFor[dkArmedHold]())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{
		{"dkArmed", "dkArmedNoop"}, {"dkArmedText", "dkArmedTextNoop"},
		{"dkMapArmed", "dkMapArmedNoop"}, {"dkClosedArmed", "dkClosedArmedNoop"},
	} {
		if got, want := componentJSON(t, out, c[1]), componentJSON(t, out, c[0]); got != want {
			t.Errorf("%s:\n got  %s\n want %s", c[1], got, want)
		}
	}
	// The object arm admits a string B, which the walked map's integer values
	// or the walked struct's closed object would refuse.
	const doc = `{"a":"x","an":"x","t":"x","tn":"x","m":{"B":"x"},"mn":{"B":"x"},"c":{"B":"x"},"cn":{"B":"x"}}`
	if err := validateDoc(nil, reflect.TypeFor[dkArmedHold](), []byte(doc)); err != nil {
		t.Errorf("%s: %v", doc, err)
	}

	// A Preparer that turns the object into a $ref leaves the walked type and
	// properties, which give way to it.
	if got, want := walkJSON(t, nil, reflect.TypeFor[dkRefHold]()),
		`{"dkRefHold":{"type":"object","properties":{"r":{"$ref":"#/components/schemas/dkTarget"}},"required":["r"]}}`; got != want {
		t.Errorf("dkRefHold:\n got  %s\n want %s", got, want)
	}

	const arm = ` is not representable on oneOf; drop it, or list it in an allOf arm of its own`
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[dkArmedRequired](), `reflector: dkArmedRequired: keyword "required"` + arm},
		{reflect.TypeFor[dkArmedRetyped](), `reflector: dkArmedRetyped: keyword "type"` + arm},
		{reflect.TypeFor[dkRefWidened](), `reflector: dkRefWidened: keyword "properties" is not representable on a $ref; drop it`},
	} {
		if _, err := reflectWith(t, nil, c.root); err == nil || err.Error() != c.want {
			t.Errorf("%v: err = %v, want %s", c.root, err, c.want)
		}
	}
}
