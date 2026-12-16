package compat

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/reflector"
)

type (
	pbLeaf struct {
		A int `json:"a"`
	}
	// pbPrep's Preparer writes into each property's description what it sees
	// there: whether it is a bare reference, and its type.
	pbPrep struct {
		L  *pbLeaf    `json:"l"`
		S  *string    `json:"s"`
		LS []*pbLeaf  `json:"ls"`
		SS [][]string `json:"ss"`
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
// and its nil-able elements' alike.
func TestPreparerSeesUnnulledSchema(t *testing.T) {
	want := `{"pbLeaf":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]},"pbPrep":{"type":"object","properties":{` +
		`"l":{"anyOf":[{"$ref":"#/components/schemas/pbLeaf"},{"type":"null","enum":[null]}],"description":"ref=true type=null"},` +
		`"s":{"type":["string","null"],"description":"ref=false type=\"string\""},` +
		`"ls":{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/pbLeaf"},{"type":"null","enum":[null]}]},"description":"ref=false type=\"array\" items ref=true type=null"},` +
		`"ss":{"type":["array","null"],"items":{"type":["array","null"],"items":{"type":"string"}},"description":"ref=false type=\"array\" items ref=false type=\"array\""}},` +
		`"required":["l","s","ls","ss"]}}`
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
	want := `{"pbA":{"type":"object","properties":{"b":{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/pbB"},{"type":"null","enum":[null]}]}}},"required":["b"]},` +
		`"pbB":{"type":"object","properties":{"a":{"type":["array","null"],"items":{"$ref":"#/components/schemas/pbA"}},"x":{"type":"integer","format":"int64"}},"required":["a","x"]}}`
	a, b := reflect.TypeFor[pbA](), reflect.TypeFor[pbB]()
	for _, roots := range [][]reflect.Type{{a, b}, {b, a}} {
		if got := walkJSON(t, nil, roots...); got != want {
			t.Errorf("%v:\n got  %s\n want %s", roots, got, want)
		}
	}
}

type (
	// pfFlip is written as text through a value MarshalText, and its Preparer
	// adds a property, which the string it is written as does not carry.
	pfFlip struct {
		N int `json:"n"`
	}
	pfFlipField struct {
		F pfFlip `json:"f"`
	}
	// pfFormat's Preparer writes only what the string it is written as takes.
	pfFormat struct {
		N int `json:"n"`
	}
	pfFormatField struct {
		F pfFormat `json:"f"`
	}
)

func (pfFlip) MarshalText() ([]byte, error) { return []byte("f"), nil }
func (pfFlip) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithPropertiesItem("extra", (&jsonschema.Schema{}).WithType(jsonschema.String.Type()).ToSchemaOrBool())
	return nil
}
func (pfFormat) MarshalText() ([]byte, error) { return []byte("f"), nil }
func (pfFormat) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithFormat("token")
	return nil
}

// TestPreparerOnFlippedNode pins a completed Preparer on a node written as a
// string where the Go type is a struct, at a field and as a root: its result
// is read as written, so a property added to the string is refused, and a
// string keyword works.
func TestPreparerOnFlippedNode(t *testing.T) {
	want := `reflector: pfFlip: keyword "properties" is not representable on a scalar; drop it`
	for _, root := range []reflect.Type{reflect.TypeFor[pfFlipField](), reflect.TypeFor[pfFlip]()} {
		if _, err := reflectWith(t, nil, root); err == nil || err.Error() != want {
			t.Errorf("%v: error %v, want %s", root, err, want)
		}
	}
	wantFormat := `{"pfFormat":{"type":"string","format":"token"},"pfFormatField":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/pfFormat"}},"required":["f"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[pfFormatField]()); got != wantFormat {
		t.Errorf("pfFormatField:\n got  %s\n want %s", got, wantFormat)
	}
}

type (
	// pfStringPattern is an int written as text whose Preparer constrains
	// the string it is handed, which makes the node a definition.
	pfStringPattern      int
	pfStringPatternField struct {
		V pfStringPattern `json:"v" enum:"1,2"`
	}
	// pfIntMaximum's Preparer constrains only an integer, so the string it is
	// handed stays inline.
	pfIntMaximum      int
	pfIntMaximumField struct {
		V pfIntMaximum `json:"v" enum:"1,2"`
	}
)

func (pfStringPattern) MarshalText() ([]byte, error) { return []byte("x"), nil }
func (pfStringPattern) PrepareJSONSchema(s *jsonschema.Schema) error {
	if s.HasType(jsonschema.String) {
		s.WithPattern("^x$")
	}
	return nil
}
func (pfIntMaximum) MarshalText() ([]byte, error) { return []byte("x"), nil }
func (pfIntMaximum) PrepareJSONSchema(s *jsonschema.Schema) error {
	if s.HasType(jsonschema.Integer) {
		s.WithMaximum(9)
	}
	return nil
}

// TestPreparerJudgesWrittenNode pins that a Preparer type is a $ref by what its
// Preparer writes on the node the type is written as: a $ref takes no enum
// tag, an inline node reads it by the string it is written as.
func TestPreparerJudgesWrittenNode(t *testing.T) {
	_, err := reflectWith(t, nil, reflect.TypeFor[pfStringPatternField]())
	if want := "reflector: pfStringPatternField.v: tag enum cannot constrain a $ref to pfStringPattern; put the constraint on pfStringPattern itself"; err == nil || err.Error() != want {
		t.Errorf("string pattern: error %v, want %s", err, want)
	}
	got := walkJSON(t, nil, reflect.TypeFor[pfIntMaximumField]())
	if want := `{"pfIntMaximumField":{"type":"object","properties":{"v":{"type":"string","enum":["1","2"]}},"required":["v"]}}`; got != want {
		t.Errorf("integer maximum:\n got  %s\n want %s", got, want)
	}
}

type (
	// pbMixed's Preparer writes the two JSON types its Enum values span.
	pbMixed       int
	pbMixedHolder struct {
		V pbMixed `json:"v"`
	}
	// pbPlain has no codec; its Preparer retypes the integer of its kind to
	// the strings its Enum lists.
	pbPlain       int
	pbPlainHolder struct {
		V pbPlain `json:"v"`
	}
)

func (pbMixed) MarshalJSON() ([]byte, error) { return []byte(`"a"`), nil }
func (pbMixed) Enum() []any                  { return []any{"a", 1} }
func (pbMixed) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithType(jsonschema.Type{SliceOfSimpleTypeValues: []jsonschema.SimpleType{jsonschema.String, jsonschema.Integer}})
	return nil
}
func (pbPlain) Enum() []any { return []any{"a", "b"} }
func (pbPlain) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithType(jsonschema.String.Type())
	return nil
}

// TestPreparerOwnsEnumType pins that a Preparer, handed the enum node of a
// type whose Enum values its walked node does not admit, settles the final
// schema: no scalar Enum error is raised before it runs.
func TestPreparerOwnsEnumType(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[pbMixedHolder](), `{"pbMixed":{"type":["string","integer"],"enum":["a",1],"format":"int64"},` +
			`"pbMixedHolder":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/pbMixed"}},"required":["v"]}}`},
		{reflect.TypeFor[pbPlainHolder](), `{"pbPlain":{"type":"string","enum":["a","b"]},` +
			`"pbPlainHolder":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/pbPlain"}},"required":["v"]}}`},
	} {
		out, err := reflectWith(t, &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[pbMixed](): true}}, c.root)
		if err != nil {
			t.Errorf("%v: %v", c.root, err)
			continue
		}
		b, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(b); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.root, got, c.want)
		}
	}
}

type (
	// pbRetyped's Preparer moves its integer kind to the strings it writes.
	pbRetyped       int32
	pbRetypedHolder struct {
		V pbRetyped `json:"v"`
	}
	// pbNumber's Preparer moves its integer kind to number under its own
	// maximum.
	pbNumber       int8
	pbNumberHolder struct {
		V pbNumber `json:"v"`
	}
)

func (pbRetyped) MarshalJSON() ([]byte, error) { return []byte(`"x"`), nil }
func (pbRetyped) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithType(jsonschema.String.Type())
	s.WithEnum("x", "y")
	return nil
}
func (pbNumber) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithType(jsonschema.Number.Type())
	s.WithMaximum(100)
	return nil
}

// TestPreparerRetypesIntegerKind pins that a Preparer moving an integer kind
// off integer drops the format and bounds the kind derives, and keeps a bound
// it sets itself.
func TestPreparerRetypesIntegerKind(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[pbRetypedHolder](), `{"pbRetyped":{"type":"string","enum":["x","y"]},` +
			`"pbRetypedHolder":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/pbRetyped"}},"required":["v"]}}`},
		{reflect.TypeFor[pbNumberHolder](), `{"pbNumber":{"type":"number","maximum":100},` +
			`"pbNumberHolder":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/pbNumber"}},"required":["v"]}}`},
	} {
		acks := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[pbRetyped](): true}}
		if got := walkJSON(t, acks, c.root); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.root, got, c.want)
		}
	}
}

type (
	// pbTripleText's Preparer moves its array kind to a string, pbTripleNoted's
	// keeps the array and only describes it.
	pbTripleText   [3]int
	pbTripleNoted  [3]int
	pbTripleHolder struct {
		T pbTripleText  `json:"t"`
		N pbTripleNoted `json:"n"`
	}
)

func (pbTripleText) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithType(jsonschema.String.Type())
	s.Items = nil
	return nil
}
func (pbTripleNoted) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithDescription("three")
	return nil
}

// TestPreparerRetypesFixedArray pins that a Preparer moving a fixed array off
// array drops the length the kind derives, so the string stays inline, and
// one keeping the array keeps it.
func TestPreparerRetypesFixedArray(t *testing.T) {
	got := walkJSON(t, nil, reflect.TypeFor[pbTripleHolder]())
	want := `{"pbTripleHolder":{"type":"object","properties":{"t":{"type":"string"},"n":{"$ref":"#/components/schemas/pbTripleNoted"}},"required":["t","n"]},` +
		`"pbTripleNoted":{"type":"array","minItems":3,"maxItems":3,"items":{"type":"integer","format":"int64"},"description":"three"}}`
	if strconv.IntSize == 32 {
		want = strings.ReplaceAll(want, `"format":"int64"`, `"minimum":-2147483648,"maximum":2147483647,"format":"int32"`)
	}
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

type (
	// pbOwnMax's Preparer sets a maximum below its kind's, pbKindMax's the
	// kind's own.
	pbOwnMax  int8
	pbKindMax int8
	pbMaxHold struct {
		Own  pbOwnMax  `json:"own"`
		Kind pbKindMax `json:"kind"`
	}
)

func (pbOwnMax) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithMaximum(100)
	return nil
}
func (pbKindMax) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithMaximum(127)
	return nil
}

// TestKindBoundJudgedAsAnnotation pins that a bound equal to the one a sized
// integer kind derives keeps a named type inline, while a differing one is a
// constraint that makes it a component.
func TestKindBoundJudgedAsAnnotation(t *testing.T) {
	got := walkJSON(t, nil, reflect.TypeFor[pbMaxHold]())
	want := `{"pbMaxHold":{"type":"object","properties":{` +
		`"own":{"$ref":"#/components/schemas/pbOwnMax"},` +
		`"kind":{"type":"integer","minimum":-128,"maximum":127,"format":"int8"}},"required":["own","kind"]},` +
		`"pbOwnMax":{"type":"integer","minimum":-128,"maximum":100,"format":"int8"}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

type (
	PpBase struct {
		F int  `json:"f"`
		P *int `json:"p"`
	}
	// ppEmbed's no-op Preparer sends the struct through the read-back of its
	// schema, which applies the policy again.
	ppEmbed struct {
		*PpBase
		A int `json:"a"`
	}
)

func (ppEmbed) PrepareJSONSchema(*jsonschema.Schema) error { return nil }

// TestPreparerKeepsEmbeddedPointerLift pins that the read-back makes a field
// promoted through an embedded pointer optional, as the walk does.
func TestPreparerKeepsEmbeddedPointerLift(t *testing.T) {
	want := `{"ppEmbed":{"type":"object","properties":{"f":{"type":"integer","format":"int64"},"p":{"type":["integer","null"],"format":"int64"},"a":{"type":"integer","format":"int64"}},"required":["a"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[ppEmbed]()); got != want {
		t.Errorf("ppEmbed:\n got  %s\n want %s", got, want)
	}
}

// ppNS writes text through a pointer only, so a nil one is null where it is
// not addressable.
type ppNS []int

func (*ppNS) MarshalText() ([]byte, error) { return []byte("ns"), nil }

type (
	ppNSPrep struct {
		S ppNS    `json:"s"`
		A [1]ppNS `json:"a"`
		E ppNS    `json:"e,omitempty"`
	}
	ppNSHolder struct {
		M map[string]ppNSPrep `json:"m"`
	}
)

func (ppNSPrep) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithTitle("ns")
	return nil
}

// TestPreparerKeepsHiddenNil pins that the read-back admits null for a field
// and an array element written as null when nil inside a map value, as the
// walk does, and not for an omitempty field, whose nil value is left out.
func TestPreparerKeepsHiddenNil(t *testing.T) {
	want := `{"ppNSHolder":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":` +
		`{"type":"object","properties":{"s":{"type":["array","null"],"items":{"type":"integer","format":"int64"}},` +
		`"a":{"type":"array","minItems":1,"maxItems":1,"items":{"type":["array","null"],"items":{"type":"integer","format":"int64"}}},` +
		`"e":{"type":"array","items":{"type":"integer","format":"int64"}}},"required":["s","a"],"title":"ns"}}},"required":["m"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[ppNSHolder]()); got != want {
		t.Errorf("ppNSHolder:\n got  %s\n want %s", got, want)
	}
}

type (
	// ptEnum's definition is its Preparer's result, which replaces its Enum
	// values.
	ptEnum    int
	ptEnumMax struct {
		V []**ptEnum `json:"v" items.maximum:"5"`
	}
)

func (ptEnum) Enum() []any { return []any{1, 2} }

func (ptEnum) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithEnum(7)
	return nil
}

type (
	// ptStr's Preparer writes an integer enum, which the JSON string a ,string
	// field writes ("7") would fail.
	ptStr     int
	ptStrHold struct {
		V ptStr `json:"v,string"`
	}
)

func (ptStr) Enum() []any { return []any{1, 2} }

func (ptStr) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithEnum(7)
	return nil
}

// TestPreparerStringOptionEnum pins that a ,string field whose type has a
// Preparer is refused: the Preparer describes the unquoted value, so neither
// its result nor the type's Enum values describe the string written.
func TestPreparerStringOptionEnum(t *testing.T) {
	const want = `reflector: ptStrHold.v: option ,string writes compat.ptStr as a JSON string, which compat.ptStr.PrepareJSONSchema does not describe; drop the ,string option or the method`
	if _, err := reflectWith(t, nil, reflect.TypeFor[ptStrHold]()); err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
}

// TestPreparerTwoPointerElementEnum pins that an element behind two pointers
// retried inline, whose type has a Preparer, keeps its kind without the
// type's Enum values.
func TestPreparerTwoPointerElementEnum(t *testing.T) {
	want := `{"ptEnumMax":{"type":"object","properties":{"v":{"type":["array","null"],"items":{"type":["integer","null"],"maximum":5,"format":"int64"}}},"required":["v"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[ptEnumMax]()); got != want {
		t.Errorf("ptEnumMax:\n got  %s\n want %s", got, want)
	}
}

type (
	prLeaf struct {
		A int `json:"a"`
	}
	// prDocRef's Preparer points a property at prLeaf in the document's form,
	// which only a Preparer's result may write, and copies that ref into an
	// extension, where it is data.
	prDocRef struct {
		L prLeaf `json:"l"`
	}
	prDefsRef struct {
		V int `json:"v"`
	}
	// prData's Preparer writes "$ref" objects only as data: a const in the
	// document's form and an extension value in no component form at all.
	prData struct{}
	// prDefault's no-op Preparer receives a default holding a "$ref" object.
	prDefault struct {
		F any `json:"f" default:"{\"$ref\":\"#/components/schemas/Q\"}"`
	}
)

func (prDocRef) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.Properties["l"] = (&jsonschema.Schema{}).WithRef("#/components/schemas/prLeaf").ToSchemaOrBool()
	s.WithExtraPropertiesItem("x-links", map[string]any{"$ref": "#/components/schemas/prLeaf"})
	return nil
}

func (prDefsRef) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.Properties["v"] = (&jsonschema.Schema{}).WithRef("#/$defs/prLeaf").ToSchemaOrBool()
	return nil
}

func (prData) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.Type = nil
	s.WithConst(map[string]any{"$ref": "#/components/schemas/Q"})
	s.WithExtraPropertiesItem("x-links", map[string]any{"$ref": "#/$defs/prLeaf"})
	return nil
}

// TestPreparerRefForms pins that a Preparer's result may reference a
// component in the document's form as well as swaggest's, and that any other
// form is refused with both forms named.
func TestPreparerRefForms(t *testing.T) {
	want := `{"prDocRef":{"type":"object","properties":{"l":{"$ref":"#/components/schemas/prLeaf"}},"required":["l"],"x-links":{"$ref":"#/components/schemas/prLeaf"}},` +
		`"prLeaf":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[prDocRef]()); got != want {
		t.Errorf("prDocRef:\n got  %s\n want %s", got, want)
	}
	const refused = `compat.prDefsRef declares $ref "#/$defs/prLeaf", which names no component; write "#/definitions/<Name>", or "#/components/schemas/<Name>" in a Preparer's result, with <Name> matching ^[a-zA-Z0-9._-]+$, and list a schema owned outside the document with Components.ExternalRefs`
	if _, err := reflectWith(t, &reflector.Reflector{}, reflect.TypeFor[prDefsRef]()); err == nil || !strings.HasSuffix(err.Error(), refused) {
		t.Errorf("prDefsRef: err = %v, want it to end with %q", err, refused)
	}
}

// prExternal is the $ref prExtRef and prExtNot write, so two types serve every row.
var prExternal string

type (
	prExtRef struct {
		V int `json:"v"`
	}
	prExtNot struct {
		V int `json:"v"`
	}
)

func (prExtRef) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.Properties["v"] = (&jsonschema.Schema{}).WithRef(prExternal).ToSchemaOrBool()
	return nil
}

func (prExtNot) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.Properties["v"] = (&jsonschema.Schema{}).WithNot((&jsonschema.Schema{}).WithRef(prExternal).ToSchemaOrBool()).ToSchemaOrBool()
	return nil
}

// TestPreparerRefIntoAnotherDocumentNamesFix pins that a Preparer's $ref into
// another document, as a typed node or inside an opaque fragment, is refused
// with the working fix and both component forms named.
func TestPreparerRefIntoAnotherDocumentNamesFix(t *testing.T) {
	t.Cleanup(func() { prExternal = "" })
	for _, ref := range []string{"https://example.com/s.json#/X", "other.json#/X", "other.json"} {
		prExternal = ref
		for _, c := range []struct {
			root  reflect.Type
			owner string
		}{
			{reflect.TypeFor[prExtRef](), "compat.prExtRef"},
			{reflect.TypeFor[prExtNot](), "compat.prExtNot"},
		} {
			want := c.owner + ` declares $ref "` + ref + `" into another document, which wireleaf does not resolve; copy that schema into the document with Components.Add(<Name>, apidoc.RawFragment(...)) and reference it as "#/definitions/<Name>" or "#/components/schemas/<Name>"`
			if _, err := reflectWith(t, &reflector.Reflector{}, c.root); err == nil || !strings.HasSuffix(err.Error(), want) {
				t.Errorf("%v %s: err = %v, want it to end with %q", c.root, ref, err, want)
			}
		}
	}
}

// TestPreparerDataRefIsKept pins that a "$ref" object a Preparer writes as a
// const or an extension value is data, kept as written whatever form it
// takes.
func TestPreparerDataRefIsKept(t *testing.T) {
	want := `{"prData":{"const":{"$ref":"#/components/schemas/Q"},"x-links":{"$ref":"#/$defs/prLeaf"}}}`
	if got := walkJSON(t, nil, reflect.TypeFor[prData]()); got != want {
		t.Errorf("prData:\n got  %s\n want %s", got, want)
	}
}

func (prDefault) PrepareJSONSchema(*jsonschema.Schema) error { return nil }

// TestPreparerInputKeepsDataRef pins that a Preparer's input moves only the
// refs at schema positions into swaggest's form: a "$ref" object in a default
// is handed over, and so read back, as declared.
func TestPreparerInputKeepsDataRef(t *testing.T) {
	want := `{"prDefault":{"type":"object","properties":{"f":{"default":{"$ref":"#/components/schemas/Q"}}},"required":["f"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[prDefault]()); got != want {
		t.Errorf("prDefault:\n got  %s\n want %s", got, want)
	}
}

// dataConst declares a const whose value is an object with a "$ref" key.
type dataConst struct{}

func (dataConst) JSONSchemaBytes() ([]byte, error) { return []byte(`{"const":{"$ref":"nope"}}`), nil }

// TestDataRefConstOracle pins with a JSON Schema 2020-12 validator that the
// component reflected from a const holding {"$ref":"nope"} accepts that object
// as an instance and refuses any other.
func TestDataRefConstOracle(t *testing.T) {
	if err := validateDoc(nil, reflect.TypeFor[dataConst](), []byte(`{"$ref":"nope"}`)); err != nil {
		t.Errorf(`{"$ref":"nope"}: %v`, err)
	}
	if err := validateDoc(nil, reflect.TypeFor[dataConst](), []byte(`{}`)); err == nil {
		t.Errorf(`{}: want a const mismatch`)
	}
}

type (
	Café struct {
		A int `json:"a"`
	}
	prBadName struct {
		C Café `json:"c"`
	}
	prBadOverride struct {
		L prLeaf `json:"l"`
	}
)

func (prBadName) PrepareJSONSchema(*jsonschema.Schema) error     { return nil }
func (prBadOverride) PrepareJSONSchema(*jsonschema.Schema) error { return nil }

// TestPreparerKeepsReflectorRefToBadName pins that the reference the walk
// itself writes into a Preparer's input, to a type whose component name is
// outside the alphabet, is reported as that type's name, not as a $ref the
// Preparer declares.
func TestPreparerKeepsReflectorRefToBadName(t *testing.T) {
	for _, c := range []struct {
		root      reflect.Type
		overrides map[reflect.Type]string
		name      string
	}{
		{reflect.TypeFor[prBadName](), nil, "Café"},
		{reflect.TypeFor[prBadOverride](), map[reflect.Type]string{reflect.TypeFor[prLeaf](): "My Leaf"}, "My Leaf"},
	} {
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, c.overrides)
		if err == nil || !strings.Contains(err.Error(), `invalid component name "`+c.name+`"`) ||
			!strings.Contains(err.Error(), "give the type a valid component name") || strings.Contains(err.Error(), "declares $ref") {
			t.Errorf("%v: err = %v, want the invalid component name %q refused for the type", c.root, err, c.name)
		}
	}
}
