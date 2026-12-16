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
	dkOracle      struct {
		O dkOpen        `json:"o"`
		C dkClosedRef   `json:"c"`
		R dkRequiredRef `json:"r"`
	}
)

func (dkOpen) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"object"}`), nil }
func (dkClosedRef) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"$ref":"#/definitions/dkOpen","additionalProperties":false}`), nil
}
func (dkRequiredRef) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"allOf":[{"$ref":"#/definitions/dkOpen"},{"required":["a"]}]}`), nil
}

// TestDeclaredKeyOracle pins the validator's reading of what a declared
// keyword beside a $ref keeps: additionalProperties beside the $ref of an
// open object closes it, and required in an allOf arm of its own applies.
func TestDeclaredKeyOracle(t *testing.T) {
	root := reflect.TypeFor[dkOracle]()
	for _, doc := range []string{
		`{"o":{"a":1},"c":{},"r":{"a":1}}`,
	} {
		if err := validateDoc(nil, root, []byte(doc)); err != nil {
			t.Errorf("%s: %v", doc, err)
		}
	}
	for _, doc := range []string{
		`{"o":{},"c":{"a":1},"r":{"a":1}}`,
		`{"o":{},"c":{},"r":{}}`,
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
	dkArmedHold     struct {
		A  dkArmed         `json:"a"`
		AN dkArmedNoop     `json:"an"`
		T  dkArmedText     `json:"t"`
		TN dkArmedTextNoop `json:"tn"`
	}
)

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
	for _, c := range [][2]string{{"dkArmed", "dkArmedNoop"}, {"dkArmedText", "dkArmedTextNoop"}} {
		if got, want := componentJSON(t, out, c[1]), componentJSON(t, out, c[0]); got != want {
			t.Errorf("%s:\n got  %s\n want %s", c[1], got, want)
		}
	}

	const arm = ` is not representable on oneOf; drop it, or list it in an allOf arm of its own`
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[dkArmedRequired](), `reflector: dkArmedRequired: keyword "required"` + arm},
		{reflect.TypeFor[dkArmedRetyped](), `reflector: dkArmedRetyped: keyword "type"` + arm},
	} {
		if _, err := reflectWith(t, nil, c.root); err == nil || err.Error() != c.want {
			t.Errorf("%v: err = %v, want %s", c.root, err, c.want)
		}
	}
}
