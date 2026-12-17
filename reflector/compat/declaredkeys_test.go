package compat

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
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
	// dkClosedRefPrepared, dkMapRefPrepared and dkClosedOneOfPrepared are a
	// closed object and a map whose Preparer writes a $ref or arms of its own.
	dkClosedRefPrepared struct {
		_ struct{} `additionalProperties:"false"`
		A int
	}
	dkMapRefPrepared      map[string]int
	dkClosedOneOfPrepared struct {
		_ struct{} `additionalProperties:"false"`
		A int
	}
	dkRefHold struct {
		R dkRefPrepared         `json:"r"`
		C dkClosedRefPrepared   `json:"c"`
		M dkMapRefPrepared      `json:"m"`
		O dkClosedOneOfPrepared `json:"o"`
		T dkTarget              `json:"t"`
	}
	// dkObjectEnum is written as an object, so its string Enum value is
	// refused, with a Preparer or without.
	dkObjectEnum         struct{}
	dkObjectEnumPrepared struct{}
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
func (dkClosedRefPrepared) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithRef("#/definitions/dkTarget")
	return nil
}
func (dkMapRefPrepared) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithRef("#/definitions/dkTarget")
	return nil
}
func (dkClosedOneOfPrepared) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithOneOf(
		(&jsonschema.Schema{}).WithRef("#/definitions/dkTarget").ToSchemaOrBool(),
		(&jsonschema.Schema{}).WithType(jsonschema.String.Type()).ToSchemaOrBool(),
	)
	return nil
}
func (dkObjectEnum) Enum() []any                                        { return []any{"a"} }
func (dkObjectEnumPrepared) Enum() []any                                { return []any{"a"} }
func (dkObjectEnumPrepared) PrepareJSONSchema(*jsonschema.Schema) error { return nil }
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

	// A Preparer that turns an object or a map into a $ref or arms leaves the
	// walked type, properties and additionalProperties, which give way to it.
	if got, want := walkJSON(t, nil, reflect.TypeFor[dkRefHold]()),
		`{"dkClosedOneOfPrepared":{"oneOf":[{"$ref":"#/components/schemas/dkTarget"},{"type":"string"}]},`+
			`"dkRefHold":{"type":"object","properties":{"r":{"$ref":"#/components/schemas/dkTarget"},"c":{"$ref":"#/components/schemas/dkTarget"},`+
			`"m":{"anyOf":[{"$ref":"#/components/schemas/dkTarget"},{"type":"null","enum":[null]}]},"o":{"$ref":"#/components/schemas/dkClosedOneOfPrepared"},`+
			`"t":{"$ref":"#/components/schemas/dkTarget"}},"required":["r","c","m","o","t"]},`+
			`"dkTarget":{"type":"object","properties":{"B":{"type":"string"}},"required":["B"]}}`; got != want {
		t.Errorf("dkRefHold:\n got  %s\n want %s", got, want)
	}
	const refDoc = `{"r":{"B":"x"},"c":{"B":"x"},"m":{"B":"x"},"o":{"B":"x"},"t":{"B":"x"}}`
	if err := validateDoc(nil, reflect.TypeFor[dkRefHold](), []byte(refDoc)); err != nil {
		t.Errorf("%s: %v", refDoc, err)
	}

	const enumElems = `enum on an array or object lists values of another JSON type; put the enum on its elements with items.enum or additionalProperties.enum`
	const arm = ` is not representable on oneOf; drop it, or list it in an allOf arm of its own`
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[dkArmedRequired](), `reflector: dkArmedRequired: keyword "required"` + arm},
		{reflect.TypeFor[dkArmedRetyped](), `reflector: dkArmedRetyped: keyword "type"` + arm},
		{reflect.TypeFor[dkRefWidened](), `reflector: dkRefWidened: keyword "properties" is not representable on a $ref; drop it`},
		{reflect.TypeFor[dkObjectEnum](), `reflector: dkObjectEnum: ` + enumElems},
		{reflect.TypeFor[dkObjectEnumPrepared](), `reflector: dkObjectEnumPrepared: ` + enumElems},
	} {
		if _, err := reflectWith(t, nil, c.root); err == nil || err.Error() != c.want {
			t.Errorf("%v: err = %v, want %s", c.root, err, c.want)
		}
	}
}

type (
	// dkBlankClosedRef and dkBlankClosedRefNoop write a $ref to dkTarget with a
	// blank field and close it there; dkBlankOpenRef writes it alone.
	dkBlankClosedRef struct {
		_ struct{} `ref:"#/definitions/dkTarget" additionalProperties:"false"`
	}
	dkBlankClosedRefNoop struct {
		_ struct{} `ref:"#/definitions/dkTarget" additionalProperties:"false"`
	}
	dkBlankOpenRef struct {
		_ struct{} `ref:"#/definitions/dkTarget"`
	}
	// dkBlankClosedRetarget's Preparer points the closed $ref elsewhere.
	dkBlankClosedRetarget struct {
		_ struct{} `ref:"#/definitions/dkTarget" additionalProperties:"false"`
	}
	dkBlankRefHold struct {
		C  dkBlankClosedRef      `json:"c"`
		CN dkBlankClosedRefNoop  `json:"cn"`
		O  dkBlankOpenRef        `json:"o"`
		R  dkBlankClosedRetarget `json:"r"`
		T  dkTarget              `json:"t"`
		P  dkOpen                `json:"p"`
	}
)

func (dkBlankClosedRefNoop) PrepareJSONSchema(*jsonschema.Schema) error { return nil }
func (dkBlankClosedRetarget) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithRef("#/definitions/dkOpen")
	return nil
}

// TestBlankRefKeepsAdditionalProperties pins that a blank field's
// additionalProperties tag stays beside the $ref its ref tag writes, with a
// Preparer or without, a Preparer that retargets the $ref included, and that
// under JSON Schema 2020-12 it alone refuses a property the target admits.
func TestBlankRefKeepsAdditionalProperties(t *testing.T) {
	const (
		closed = `{"$ref":"#/components/schemas/dkTarget","additionalProperties":false}`
		open   = `{"$ref":"#/components/schemas/dkTarget"}`
	)
	root := reflect.TypeFor[dkBlankRefHold]()
	out, err := reflectWith(t, nil, root)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"object","properties":{"c":` + closed + `,"cn":` + closed + `,"o":` + open +
		`,"r":{"$ref":"#/components/schemas/dkOpen","additionalProperties":false}` +
		`,"t":{"$ref":"#/components/schemas/dkTarget"},"p":{"$ref":"#/components/schemas/dkOpen"}},"required":["c","cn","o","r","t","p"]}`
	wantComponent(t, out, "dkBlankRefHold", want)

	// B satisfies dkTarget, so only the sibling additionalProperties refuses it
	// at c and cn, while o admits it.
	const doc = `{"c":{"B":"x"},"cn":{"B":"x"},"o":{"B":"x"},"r":{},"t":{"B":"x"},"p":{}}`
	var invalid *oracle.ValidationError
	err = validateDoc(nil, root, []byte(doc))
	if !errors.As(err, &invalid) {
		t.Fatalf("%s: err = %v, want a validation error", doc, err)
	}
	msg := err.Error()
	for _, want := range []string{"at '/c': additional properties 'B' not allowed", "at '/cn': additional properties 'B' not allowed"} {
		if !strings.Contains(msg, want) {
			t.Errorf("%s: %v, want it to contain %q", doc, err, want)
		}
	}
	for _, not := range []string{"'/o'", "'/r'", "'/t'", "'/p'", "missing property"} {
		if strings.Contains(msg, not) {
			t.Errorf("%s: %v, want nothing at %s", doc, err, not)
		}
	}
}

type (
	dkTypelessMap    struct{}
	dkItemsOnScalar  struct{}
	dkItemsBesideRef struct{}
	dkItemsOnObject  struct{}
	dkTypelessOracle struct {
		M dkTypelessMap    `json:"m"`
		S dkItemsOnScalar  `json:"s"`
		R dkItemsBesideRef `json:"r"`
		O dkItemsOnObject  `json:"o"`
		P dkOpen           `json:"p"`
	}
)

func (dkTypelessMap) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"additionalProperties":{"type":"integer"}}`), nil
}

// dkItemsOnScalar, dkItemsBesideRef and dkItemsOnObject are the allOf fix a
// refused items names on a scalar, beside a $ref and on an object.
func (dkItemsOnScalar) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"allOf":[{"type":"string"},{"items":{"type":"string"}}]}`), nil
}
func (dkItemsBesideRef) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"allOf":[{"$ref":"#/definitions/dkOpen"},{"items":{"type":"string"}}]}`), nil
}
func (dkItemsOnObject) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"allOf":[{"type":"object"},{"items":{"type":"string"}}]}`), nil
}

// TestTypelessOracle pins the validator's reading of a declaration without a
// type: additionalProperties alone constrains only an object's values, so an
// array, a string and null pass; and the typeless items arm of an allOf fix
// leaves the scalar or object the original declaration meant admitted.
func TestTypelessOracle(t *testing.T) {
	root := reflect.TypeFor[dkTypelessOracle]()
	for _, doc := range []string{
		`{"m":[1],"s":"x","r":{"a":1},"o":{"a":1},"p":{}}`,
		`{"m":"s","s":"x","r":{},"o":{},"p":{}}`,
		`{"m":null,"s":"x","r":{},"o":{},"p":{}}`,
		`{"m":{"a":1},"s":"x","r":{},"o":{},"p":{}}`,
	} {
		if err := validateDoc(nil, root, []byte(doc)); err != nil {
			t.Errorf("%s: %v", doc, err)
		}
	}
	for _, doc := range []string{
		`{"m":{"a":"x"},"s":"x","r":{},"o":{},"p":{}}`,
		`{"m":{},"s":1,"r":{},"o":{},"p":{}}`,
		`{"m":{},"s":"x","r":"x","o":{},"p":{}}`,
		`{"m":{},"s":"x","r":{},"o":["x"],"p":{}}`,
	} {
		var invalid *oracle.ValidationError
		if err := validateDoc(nil, root, []byte(doc)); !errors.As(err, &invalid) {
			t.Errorf("%s: err = %v, want a validation error", doc, err)
		}
	}
}

type (
	// dkTypelessArray's Preparer drops the type of the array it is handed.
	dkTypelessArray     [2]int
	dkTypelessArrayHold struct {
		A dkTypelessArray `json:"a"`
	}
)

func (dkTypelessArray) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.Type = nil
	return nil
}

// TestTypelessPreparedArrayKeepsLength pins that a Preparer's typeless array
// keeps the length the Go array derives, as a typeless array still describes
// arrays only.
func TestTypelessPreparedArrayKeepsLength(t *testing.T) {
	out, err := reflectWith(t, nil, reflect.TypeFor[dkTypelessArrayHold]())
	if err != nil {
		t.Fatal(err)
	}
	wantComponent(t, out, "dkTypelessArray", `{"minItems":2,"maxItems":2,"items":{"type":"integer","format":"int64"}}`)
}

type (
	dkTypelessUnion    struct{}
	dkTypelessArm      struct{}
	dkTypelessArmUnion struct{}
	dkTypelessUnionPtr struct {
		D *dkTypelessUnion    `json:"d"`
		M *dkTypelessArmUnion `json:"m"`
	}
)

func (dkTypelessUnion) InlineJSONSchema() {}
func (dkTypelessUnion) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"oneOf":[{"additionalProperties":{"type":"integer"}},{"type":"string"}]}`), nil
}

func (dkTypelessArm) InlineJSONSchema() {}
func (dkTypelessArm) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"additionalProperties":{"type":"integer"}}`), nil
}

func (dkTypelessArmUnion) InlineJSONSchema()      {}
func (dkTypelessArmUnion) JSONSchemaOneOf() []any { return []any{dkTypelessArm{}, ""} }

// TestTypelessArmNullOracle pins that an inline union whose arm is typeless,
// and so admits null already, gains no null arm when held through a pointer:
// under oneOf null would match twice and fail.
func TestTypelessArmNullOracle(t *testing.T) {
	root := reflect.TypeFor[dkTypelessUnionPtr]()
	out, err := reflectWith(t, nil, root)
	if err != nil {
		t.Fatal(err)
	}
	const union = `{"oneOf":[{"additionalProperties":{"type":"integer"}},{"type":"string"}]}`
	wantComponent(t, out, "dkTypelessUnionPtr", `{"type":"object","properties":{"d":`+union+`,"m":`+union+`},"required":["d","m"]}`)
	for _, doc := range []string{`{"d":null,"m":null}`, `{"d":{"a":1},"m":{"a":1}}`} {
		if err := validateDoc(nil, root, []byte(doc)); err != nil {
			t.Errorf("%s: %v", doc, err)
		}
	}
	for _, doc := range []string{`{"d":{"a":"x"},"m":null}`, `{"d":null,"m":{"a":"x"}}`} {
		var invalid *oracle.ValidationError
		if err := validateDoc(nil, root, []byte(doc)); !errors.As(err, &invalid) {
			t.Errorf("%s: err = %v, want a validation error", doc, err)
		}
	}
}

type (
	dkTypelessArmExposer struct{}
	dkTypelessArmPrep    string
	// dkTypelessRefExposer's typeless arm is a definition, so its arm is a $ref.
	dkTypelessRefExposer struct{}
	dkTypelessRefHold    struct {
		C dnCode               `json:"c"`
		M dkTypelessMap        `json:"m"`
		V dkTypelessRefExposer `json:"v"`
	}
	dkTypelessRefLate struct {
		C dnCode               `json:"c"`
		V dkTypelessRefExposer `json:"v"`
		M dkTypelessMap        `json:"m"`
	}
	// dkTypelessRefOnly reaches dkTypelessMap through the exposer's arm alone.
	dkTypelessRefOnly struct {
		C dnCode               `json:"c"`
		V dkTypelessRefExposer `json:"v"`
	}
)

func (dkTypelessArmExposer) JSONSchemaOneOf() []any { return []any{dkTypelessArm{}, dnCode("")} }
func (dkTypelessRefExposer) JSONSchemaOneOf() []any { return []any{dkTypelessMap{}, dnCode("")} }
func (dkTypelessArmPrep) PrepareJSONSchema(s *jsonschema.Schema) error {
	return json.Unmarshal([]byte(`{"oneOf":[{"$ref":"#/definitions/dnCode"},{"additionalProperties":{"type":"integer"}}]}`), s)
}

// TestTypelessArmKeepsRefArmBare pins that a typeless arm counts as the arm
// that admits null, so a $ref arm beside it to a definition admitting null
// stays bare: widened, it would match null a second time under oneOf.
func TestTypelessArmKeepsRefArmBare(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		name string
		want string
	}{
		{reflect.TypeFor[dnArmHold[dkTypelessArmExposer]](), "dkTypelessArmExposer", `{"oneOf":[{"additionalProperties":{"type":"integer"}},` + dnCodeRef + `]}`},
		{reflect.TypeFor[dnArmHold[dkTypelessArmPrep]](), "dkTypelessArmPrep", `{"oneOf":[` + dnCodeRef + `,{"additionalProperties":{"type":"integer"}}]}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := reflectWith(t, nil, c.root)
			if err != nil {
				t.Fatal(err)
			}
			wantComponent(t, out, c.name, c.want)
			for _, doc := range []string{`{"c":"a","n":null,"v":null}`, `{"c":"a","n":null,"v":{"a":1}}`} {
				if err := validateDoc(nil, c.root, []byte(doc)); err != nil {
					t.Errorf("%s: %v", doc, err)
				}
			}
			var invalid *oracle.ValidationError
			if err := validateDoc(nil, c.root, []byte(`{"c":"a","n":null,"v":{"a":"x"}}`)); !errors.As(err, &invalid) {
				t.Errorf(`{"v":{"a":"x"}}: err = %v, want a validation error`, err)
			}
		})
	}
}

// TestTypelessRefArmKeepsRefArmBare pins that a $ref arm to a typeless
// definition counts as the arm that admits null, as a $ref arm to a null-only
// definition does: whether the definition is also reached outside the
// exposer's arms, in either order, or not, the other $ref arm stays bare.
func TestTypelessRefArmKeepsRefArmBare(t *testing.T) {
	const want = `{"oneOf":[{"$ref":"#/components/schemas/dkTypelessMap"},` + dnCodeRef + `]}`
	for _, root := range []reflect.Type{reflect.TypeFor[dkTypelessRefHold](), reflect.TypeFor[dkTypelessRefLate](), reflect.TypeFor[dkTypelessRefOnly]()} {
		t.Run(root.Name(), func(t *testing.T) {
			out, err := reflectWith(t, nil, root)
			if err != nil {
				t.Fatal(err)
			}
			wantComponent(t, out, "dkTypelessRefExposer", want)
			for _, doc := range []string{`{"c":"a","m":{},"v":null}`, `{"c":"a","m":{},"v":{"a":1}}`} {
				if err := validateDoc(nil, root, []byte(doc)); err != nil {
					t.Errorf("%s: %v", doc, err)
				}
			}
			var invalid *oracle.ValidationError
			if err := validateDoc(nil, root, []byte(`{"c":"a","m":{},"v":{"a":"x"}}`)); !errors.As(err, &invalid) {
				t.Errorf(`{"v":{"a":"x"}}: err = %v, want a validation error`, err)
			}
		})
	}
}

type (
	// dkPrepEnumArms and dkPrepEnumRef keep the Enum values the walker hands
	// their Preparer beside the arms or the $ref it writes.
	dkPrepEnumArms string
	dkPrepEnumRef  string
	// dkPrepEnumFixed moves the values into an allOf arm with a type, the fix
	// the refusal names.
	dkPrepEnumFixed string
	dkEnumValues    string
	dkEnumArms      string
	// dkEnumAllOfFix is the fix the refusal of an Enum beside an arms method
	// names: the values and the arms on types of their own, listed in allOf.
	dkEnumAllOfFix string
	dkEnumFixHold  struct {
		A dkEnumAllOfFix  `json:"a"`
		P dkPrepEnumFixed `json:"p"`
	}
)

func (dkPrepEnumArms) Enum() []any { return []any{"a"} }
func (dkPrepEnumArms) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithOneOf(
		(&jsonschema.Schema{}).WithType(jsonschema.String.Type()).ToSchemaOrBool(),
		(&jsonschema.Schema{}).WithType(jsonschema.Integer.Type()).ToSchemaOrBool(),
	)
	return nil
}
func (dkPrepEnumRef) Enum() []any { return []any{"a"} }
func (dkPrepEnumRef) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithRef("#/definitions/dkTarget")
	return nil
}
func (dkPrepEnumFixed) Enum() []any { return []any{"a"} }
func (dkPrepEnumFixed) PrepareJSONSchema(s *jsonschema.Schema) error {
	values := (&jsonschema.Schema{}).WithType(jsonschema.String.Type()).WithEnum(s.Enum...)
	s.Enum = nil
	s.WithAllOf(
		(&jsonschema.Schema{}).WithOneOf(
			(&jsonschema.Schema{}).WithType(jsonschema.String.Type()).ToSchemaOrBool(),
			(&jsonschema.Schema{}).WithType(jsonschema.Integer.Type()).ToSchemaOrBool(),
		).ToSchemaOrBool(),
		values.ToSchemaOrBool(),
	)
	return nil
}
func (dkEnumValues) Enum() []any              { return []any{"a"} }
func (dkEnumArms) JSONSchemaOneOf() []any     { return []any{"", 0} }
func (dkEnumAllOfFix) JSONSchemaAllOf() []any { return []any{dkEnumValues(""), dkEnumArms("")} }

// TestPreparerKeepsEnumBesideArmsRefused pins that the values of a type's
// Enum, which the walker hands its Preparer, are refused when left beside the
// arms or $ref the Preparer writes: they are the type's declaration, not the
// walked shape, so they do not give way.
func TestPreparerKeepsEnumBesideArmsRefused(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[dnArmHold[dkPrepEnumArms]](), `keyword "enum" from compat.dkPrepEnumArms.Enum is not representable on oneOf; drop the method, or have PrepareJSONSchema drop it or list it with a type in an allOf arm of its own`},
		{reflect.TypeFor[dnArmHold[dkPrepEnumRef]](), `keyword "enum" from compat.dkPrepEnumRef.Enum is not representable on a $ref; drop the method, or have PrepareJSONSchema drop it or list it with a type in an allOf arm of its own`},
	} {
		_, err := reflectWith(t, nil, reflect.TypeFor[dkTarget](), c.root)
		if err == nil || !strings.HasSuffix(err.Error(), c.want) {
			t.Errorf("%v: err = %v, want it to end with %q", c.root, err, c.want)
		}
	}
}

// TestEnumBesideArmsFixOracle validates the fixes the refusals of an Enum
// beside arms name: the values and the arms keep both constraints.
func TestEnumBesideArmsFixOracle(t *testing.T) {
	root := reflect.TypeFor[dkEnumFixHold]()
	if err := validateDoc(nil, root, []byte(`{"a":"a","p":"a"}`)); err != nil {
		t.Errorf("a: %v", err)
	}
	for _, doc := range []string{`{"a":"b","p":"a"}`, `{"a":0,"p":"a"}`, `{"a":"a","p":"b"}`, `{"a":"a","p":0}`} {
		var invalid *oracle.ValidationError
		if err := validateDoc(nil, root, []byte(doc)); !errors.As(err, &invalid) {
			t.Errorf("%s: err = %v, want a validation error", doc, err)
		}
	}
}

type (
	dkNotNothing  struct{}
	dkConstEmpty  struct{}
	dkTypesAsArms map[string]string
	dkEmptyOracle struct {
		N *dkNotNothing `json:"n,omitempty"`
		C *dkConstEmpty `json:"c,omitempty"`
		T dkTypesAsArms `json:"t"`
	}
)

func (dkNotNothing) JSONSchemaBytes() ([]byte, error) { return []byte(`{"not":{}}`), nil }
func (dkConstEmpty) JSONSchemaBytes() ([]byte, error) { return []byte(`{"const":[]}`), nil }

// dkTypesAsArms is the fix a refused "type":["object","string"] beside
// additionalProperties names: each type in an anyOf arm of its own.
func (dkTypesAsArms) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"anyOf":[{"type":"object","additionalProperties":{"type":"string"}},{"type":"string"}]}`), nil
}

// TestEmptyKeywordOracle pins the validator's reading of the empty values a
// declaration keeps: {"not":{}} admits no value and {"const":[]} only the
// empty array, so dropping either would widen them; and the anyOf fix of a
// multi-type object admits both types.
func TestEmptyKeywordOracle(t *testing.T) {
	root := reflect.TypeFor[dkEmptyOracle]()
	for _, doc := range []string{`{"t":{"a":"x"}}`, `{"t":"s","c":[]}`} {
		if err := validateDoc(nil, root, []byte(doc)); err != nil {
			t.Errorf("%s: %v", doc, err)
		}
	}
	for _, doc := range []string{`{"t":{"a":1}}`, `{"t":1}`, `{"t":"s","n":{}}`, `{"t":"s","n":"x"}`, `{"t":"s","c":[1]}`, `{"t":"s","c":{}}`} {
		var invalid *oracle.ValidationError
		if err := validateDoc(nil, root, []byte(doc)); !errors.As(err, &invalid) {
			t.Errorf("%s: err = %v, want a validation error", doc, err)
		}
	}
}

// TestEmptyEnumAdmitsNothing pins the premise of refusing an empty enum: under
// JSON Schema 2020-12 it is valid and admits no value, so reading it as
// absent would widen the schema.
func TestEmptyEnumAdmitsNothing(t *testing.T) {
	c := oracle.NewCompiler()
	c.DefaultDraft(oracle.Draft2020)
	if err := c.AddResource("mem://enum", map[string]any{"type": "string", "enum": []any{}}); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("mem://enum")
	if err != nil {
		t.Fatal(err)
	}
	var invalid *oracle.ValidationError
	if err := sch.Validate("a"); !errors.As(err, &invalid) {
		t.Errorf(`"a": err = %v, want a validation error`, err)
	}
}

// TestOpaqueEmptyListOracle pins the premise of refusing an empty arms or type
// list and draft-7's tuple-form items inside a typeless declaration: the JSON
// Schema 2020-12 metaschema rejects a schema carrying one at any depth, and
// accepts the empty enum such a declaration still carries and prefixItems,
// the tuple's fix.
func TestOpaqueEmptyListOracle(t *testing.T) {
	compile := func(schema string) error {
		var doc map[string]any
		if err := json.Unmarshal([]byte(schema), &doc); err != nil {
			t.Fatal(err)
		}
		c := oracle.NewCompiler()
		c.DefaultDraft(oracle.Draft2020)
		if err := c.AddResource("mem://s", doc); err != nil {
			return err
		}
		_, err := c.Compile("mem://s")
		return err
	}
	for _, s := range []string{
		`{"minLength":1,"not":{"anyOf":[]}}`,
		`{"not":{"items":{"oneOf":[]}}}`,
		`{"not":{"properties":{"a":{"type":[]}}}}`,
		`{"not":{"allOf":[{"allOf":[]}]}}`,
		`{"not":{"prefixItems":[]}}`,
		`{"not":{"items":[{"type":"string"}]}}`,
		`{"not":{"items":[]}}`,
		`{"type":"array","items":[{"type":"string"}]}`,
	} {
		if err := compile(s); err == nil {
			t.Errorf("%s compiles, want a metaschema error", s)
		}
	}
	for _, s := range []string{
		`{"minLength":1,"not":{"enum":[]}}`,
		`{"not":{"prefixItems":[{"type":"string"}],"items":{"type":"integer"}}}`,
		`{"type":"array","prefixItems":[{"type":"string"}]}`,
	} {
		if err := compile(s); err != nil {
			t.Errorf("%s: %v", s, err)
		}
	}
}

type (
	dkExposerEmptyEnum     string
	dkExposerEmptyEnumHold struct {
		E dkExposerEmptyEnum `json:"e"`
	}
)

func (dkExposerEmptyEnum) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.String)
	s.Enum = []any{}
	return s, nil
}

// TestExposerEmptyEnumIsLost pins a documented boundary (docs/reflector.md,
// "Known boundaries"): swaggest's own encoder leaves an empty Enum out before
// the walk reads the schema, so the type is a plain string, not refused.
func TestExposerEmptyEnumIsLost(t *testing.T) {
	const want = `{"dkExposerEmptyEnumHold":{"type":"object","properties":{"e":{"type":"string"}},"required":["e"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[dkExposerEmptyEnumHold]()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

type (
	dkExposerRequired       string
	dkExposerRequiredInline string
	dkExposerHold           struct {
		R dkExposerRequired       `json:"r"`
		E dkExposerRequiredInline `json:"e"`
	}
	dkExposerInlineHold struct {
		E dkExposerRequiredInline `json:"e"`
	}
	dkPreparedNested struct {
		A string `json:"a"`
	}
)

func requiredString() jsonschema.Schema {
	var s jsonschema.Schema
	s.AddType(jsonschema.String)
	s.WithRequired("a")
	return s
}

func (dkExposerRequired) JSONSchema() (jsonschema.Schema, error)       { return requiredString(), nil }
func (dkExposerRequiredInline) JSONSchema() (jsonschema.Schema, error) { return requiredString(), nil }
func (dkExposerRequiredInline) InlineJSONSchema()                      {}
func (dkPreparedNested) PrepareJSONSchema(s *jsonschema.Schema) error {
	a := s.Properties["a"].TypeObject
	a.WithRequired("x")
	s.Properties["a"] = a.ToSchemaOrBool()
	return nil
}

// TestSwaggestDeclarationRefused pins one refusal on each path a swaggest-typed
// declaration takes into the output: an Exposer's schema, as a component and
// inline, and a keyword a Preparer writes below its result's top level.
func TestSwaggestDeclarationRefused(t *testing.T) {
	const scalar = `keyword "required" is not representable on a scalar; drop it, or list it in an allOf arm of its own`
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[dkExposerHold](), `reflector: dkExposerRequired: ` + scalar},
		{reflect.TypeFor[dkExposerInlineHold](), `reflector: dkExposerInlineHold.e: ` + scalar},
		{reflect.TypeFor[dkPreparedNested](), `reflector: dkPreparedNested.a: ` + scalar},
	} {
		if _, err := reflectWith(t, nil, c.root); err == nil || err.Error() != c.want {
			t.Errorf("%v: err = %v, want %s", c.root, err, c.want)
		}
	}
}

type (
	dkStringExposer      int
	dkStringPreparer     int
	dkStringDeclaredHold struct {
		E dkStringExposer  `json:"e,string"`
		P dkStringPreparer `json:"p,string"`
	}
	dkStringPreparerHold struct {
		P dkStringPreparer `json:"p,string"`
	}
)

func (dkStringExposer) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.Integer)
	return s, nil
}
func (dkStringPreparer) PrepareJSONSchema(*jsonschema.Schema) error { return nil }

// TestStringOptionRefusesSwaggestDeclaration pins the ,string refusal for the
// two declaration sources typed by swaggest: an Exposer and a Preparer.
func TestStringOptionRefusesSwaggestDeclaration(t *testing.T) {
	const fix = ` does not describe; drop the ,string option or the method`
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[dkStringDeclaredHold](), `reflector: dkStringDeclaredHold.e: option ,string writes compat.dkStringExposer as a JSON string, which compat.dkStringExposer.JSONSchema` + fix},
		{reflect.TypeFor[dkStringPreparerHold](), `reflector: dkStringPreparerHold.p: option ,string writes compat.dkStringPreparer as a JSON string, which compat.dkStringPreparer.PrepareJSONSchema` + fix},
	} {
		if _, err := reflectWith(t, nil, c.root); err == nil || err.Error() != c.want {
			t.Errorf("%v: err = %v, want %s", c.root, err, c.want)
		}
	}
}
