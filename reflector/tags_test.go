package reflector_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/internal/corpus"
	"github.com/qrotux/wireleaf/jsonshape"
	"github.com/qrotux/wireleaf/reflector"
)

type (
	soEnum     int
	soEnumHold struct {
		E soEnum `json:"e,string"`
	}
	soTags struct {
		N int      `json:"n,string" default:"1" example:"2" examples:"[3]" enum:"1,2" title:"n"`
		B bool     `json:"b,string" const:"true"`
		S string   `json:"s,string" enum:"a"`
		P *float64 `json:"p,string" default:"1.5"`
	}
)

func (soEnum) Enum() []any { return []any{1, 2} }

type (
	soNamed     int
	soNamedHold struct {
		V soNamed `json:"v,string"`
		T soNamed `json:"t,string" enum:"1"`
	}
)

func (soNamed) NamedEnum() ([]any, []string) { return []any{1, 2}, []string{"One", "Two"} }

type (
	soArm     int
	soArmHold struct {
		V soArm `json:"v,string"`
	}
	soArmTag struct {
		V soArm `json:"v,string" enum:"1"`
	}
	soOnlyArm     int
	soOnlyArmHold struct {
		V soOnlyArm `json:"v,string"`
	}
	soOnlyArmTag struct {
		V soOnlyArm `json:"v,string" enum:"1"`
	}
)

func (soArm) Enum() []any { return []any{1, 2} }

func (soArm) JSONSchemaOneOf() []any { return []any{"", 0} }

func (soOnlyArm) JSONSchemaOneOf() []any { return []any{"", 0} }

type (
	soAnnotated     int
	soAnnotatedHold struct {
		V soAnnotated `json:"v,string"`
		W soAnnotated `json:"w,string" title:"w"`
	}
	soBytes     int
	soBytesHold struct {
		V soBytes `json:"v,string"`
	}
	soAnyOf     int
	soAnyOfHold struct {
		V soAnyOf `json:"v,string"`
	}
	soAllOf     int
	soAllOfHold struct {
		V soAllOf `json:"v,string"`
	}
	soNot     int
	soNotHold struct {
		V soNot `json:"v,string"`
	}
	soIf     int
	soIfHold struct {
		V soIf `json:"v,string"`
	}
)

func (soAnnotated) Title() string       { return "t" }
func (soAnnotated) Description() string { return "d" }
func (soBytes) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"integer","minimum":1}`), nil
}
func (soAnyOf) JSONSchemaAnyOf() []any { return []any{0} }
func (soAllOf) JSONSchemaAllOf() []any { return []any{0} }
func (soNot) JSONSchemaNot() any       { return "" }
func (soIf) JSONSchemaIf() any         { return "" }

// TestStringOptionRefusesDeclaredType pins that a ,string field of a type
// declaring its schema, a Preparer, arms, not or if is refused with the
// method named: encoding/json writes the value as a JSON string, which the
// declaration, describing the unquoted value, does not describe.
func TestStringOptionRefusesDeclaredType(t *testing.T) {
	const fix = ` does not describe; drop the ,string option or the method`
	for _, c := range []struct {
		root   reflect.Type
		typ    string
		method string
	}{
		{reflect.TypeFor[soBytesHold](), "soBytes", "JSONSchemaBytes"},
		{reflect.TypeFor[soOnlyArmHold](), "soOnlyArm", "JSONSchemaOneOf"},
		{reflect.TypeFor[soOnlyArmTag](), "soOnlyArm", "JSONSchemaOneOf"},
		{reflect.TypeFor[soAnyOfHold](), "soAnyOf", "JSONSchemaAnyOf"},
		{reflect.TypeFor[soAllOfHold](), "soAllOf", "JSONSchemaAllOf"},
		{reflect.TypeFor[soNotHold](), "soNot", "JSONSchemaNot"},
		{reflect.TypeFor[soIfHold](), "soIf", "JSONSchemaIf"},
	} {
		want := "reflector: " + c.root.Name() + ".v: option ,string writes reflector_test." + c.typ +
			" as a JSON string, which reflector_test." + c.typ + "." + c.method + fix
		if _, err := reflectWith(t, nil, c.root); err == nil || err.Error() != want {
			t.Errorf("%v: err = %v, want %s", c.root, err, want)
		}
	}
}

// TestStringOptionEnum pins the string option's node: a JSON string whose
// values are the JSON text encoding/json quotes.
func TestStringOptionEnum(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		// soEnum's Enum makes it a definition elsewhere; the string form is not
		// that definition, so none is emitted.
		{reflect.TypeFor[soEnumHold](), `{"soEnumHold":{"type":"object","properties":{"e":{"type":"string","enum":["1","2"]}},"required":["e"]}}`},
		{reflect.TypeFor[soTags](), `{"soTags":{"type":"object","properties":{` +
			`"n":{"type":"string","enum":["1","2"],"title":"n","default":"1","examples":["2","3"]},` +
			`"b":{"type":"string","const":"true"},` +
			`"s":{"type":"string","enum":["\"a\""]},` +
			`"p":{"type":["string","null"],"default":"1.5"}},"required":["n","b","s","p"]}}`},
		// A NamedEnum's names stand beside its quoted values; an enum tag's
		// values have none.
		{reflect.TypeFor[soNamedHold](), `{"soNamedHold":{"type":"object","properties":{"v":{"type":"string","enum":["1","2"],"x-enum-names":["One","Two"]},` +
			`"t":{"type":"string","enum":["1"]}},"required":["v","t"]}}`},
		// A Title or Description annotates a value of any JSON type, so it is
		// carried; a tag still wins.
		{reflect.TypeFor[soAnnotatedHold](), `{"soAnnotatedHold":{"type":"object","properties":{"v":{"type":"string","description":"d","title":"t"},` +
			`"w":{"type":"string","description":"d","title":"w"}},"required":["v","w"]}}`},
	} {
		if got := walkJSON(t, nil, c.root); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.root, got, c.want)
		}
	}
}

type (
	soEmptyArm     int
	soEmptyArmHold struct {
		V soEmptyArm `json:"v,string"`
	}
)

func (soEmptyArm) Enum() []any            { return []any{1} }
func (soEmptyArm) JSONSchemaOneOf() []any { return nil }

// TestStringOptionRefusesEnumBesideEmptyArms pins that an Enum beside an arms
// method returning no schemas is refused at a ,string reach, the only one,
// with the arms method's refusal, as its definition refuses it.
func TestStringOptionRefusesEnumBesideEmptyArms(t *testing.T) {
	const want = `reflector: soEmptyArmHold.v: reflector_test.soEmptyArm.JSONSchemaOneOf returns no schemas, which JSON Schema 2020-12 does not allow; return at least one, or drop the method`
	if _, err := reflectWith(t, nil, reflect.TypeFor[soEmptyArmHold]()); err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
}

type (
	soNoValues     int
	soNoValuesHold struct {
		V soNoValues `json:"v,string"`
	}
)

func (soNoValues) Enum() []any { return []any{} }

// TestStringOptionRefusesEnumWithoutValues pins that an Enum returning no
// values is refused at a ,string reach, the only one, as its definition
// refuses it, not read as no enum.
func TestStringOptionRefusesEnumWithoutValues(t *testing.T) {
	const want = `reflector: soNoValuesHold.v: reflector_test.soNoValues.Enum returns no values, so it admits none; return the values it admits, or drop the method`
	if _, err := reflectWith(t, nil, reflect.TypeFor[soNoValuesHold]()); err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
}

// TestStringOptionRefusesEnumBesideArms pins that a type's Enum beside its
// arms is refused at a ,string reach, the only one, as its definition refuses
// it, an enum tag on the field included.
func TestStringOptionRefusesEnumBesideArms(t *testing.T) {
	const msg = `keyword "enum" from reflector_test.soArm.Enum is not representable on oneOf; drop the method, or give the values and the arms types of their own and list both in JSONSchemaAllOf`
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[soArmHold](), "reflector: soArmHold.v: " + msg},
		{reflect.TypeFor[soArmTag](), "reflector: soArmTag.v: " + msg},
	} {
		_, err := reflectWith(t, nil, c.root)
		if err == nil || err.Error() != c.want {
			t.Errorf("%v: err = %v, want %s", c.root, err, c.want)
		}
	}
}

type (
	tdBadNumber struct {
		V int `json:"v" minimum:"x" maxLength:"y"`
	}
	tdBadBool struct {
		V int `json:"v" readOnly:"maybe"`
	}
	tdRequired struct {
		V string `json:"v" required:"true"`
	}
	tdRequiredOmit struct {
		S string `json:"s,omitempty" required:"false"`
	}
	tdRequiredJunk struct {
		V int `json:"v" required:"maybe"`
	}
	tdNullable struct {
		V *string `json:"v" nullable:"true"`
	}
	tdItemsNullable struct {
		V []string `json:"v" items.nullable:"true"`
	}
	tdMapRequired struct {
		V map[string]int `json:"v" additionalProperties.required:"true"`
	}
	tdDeepNullable struct {
		V []map[string]int `json:"v" items.additionalProperties.nullable:"false"`
	}
	tdNoElement struct {
		V string `json:"v" items.required:"true"`
	}
	tdPromoted struct {
		tdNullable
	}
	tdStringOption struct {
		V int `json:"v,string" nullable:"true"`
	}
	tdBlankNullable struct {
		_ struct{} `nullable:"true"`
		V int      `json:"v"`
	}
	tdEmbedNullable struct {
		M map[string]int `json:",embed" additionalProperties.nullable:"true"`
	}
	tdBadExamples struct {
		V int `json:"v" examples:"[1"`
	}
	tdBadItems struct {
		V []int `json:"v" items.minimum:"x"`
	}
	tdDocConflict struct {
		V string `json:"v" doc:"a" description:"b"`
	}
	tdBlankBad struct {
		_ struct{} `additionalProperties:"nope"`
		V int      `json:"v"`
	}
	tdHolder struct {
		X tdBadNumber `json:"x"`
	}
	tdBadDefault struct {
		V []int `json:"v" default:"x"`
	}
	tdDefaultHolder struct {
		L []struct {
			Y tdBadDefault `json:"y"`
		} `json:"l"`
	}
	tdAnyDefault struct {
		V any `json:"v" default:"x"`
	}
	tdAnyDefaultHolder struct {
		L []struct {
			Y tdAnyDefault `json:"y"`
		} `json:"l"`
	}
)

// TestTagDialectErrors pins the wording for a tag the dialect cannot read: a
// keyword, value or examples list that does not parse is refused at the
// field's path.
func TestTagDialectErrors(t *testing.T) {
	var junk []any
	examplesErr := json.Unmarshal([]byte("[1"), &junk)
	var v any
	defaultErr := json.Unmarshal([]byte("x"), &v)
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[tdBadNumber](), `reflector: tdBadNumber.v: failed to parse float value x in tag minimum: strconv.ParseFloat: parsing "x": invalid syntax, failed to parse int value y in tag maxLength: strconv.ParseInt: parsing "y": invalid syntax`},
		{reflect.TypeFor[tdBadBool](), `reflector: tdBadBool.v: failed to parse bool value maybe in tag readOnly: strconv.ParseBool: parsing "maybe": invalid syntax`},
		{reflect.TypeFor[tdBadExamples](), `reflector: tdBadExamples.v: failed to parse examples: ` + examplesErr.Error()},
		{reflect.TypeFor[tdBadItems](), `reflector: tdBadItems.v: failed to parse float value x in tag items.minimum: strconv.ParseFloat: parsing "x": invalid syntax`},
		{reflect.TypeFor[tdDocConflict](), `reflector: reflecting reflector_test.tdDocConflict: reflector: v: doc and description tags disagree ("a" vs "b")`},
		{reflect.TypeFor[tdBlankBad](), `reflector: tdBlankBad._: failed to parse bool value nope in tag additionalProperties: strconv.ParseBool: parsing "nope": invalid syntax`},
		{reflect.TypeFor[tdHolder](), `reflector: tdBadNumber.v: failed to parse float value x in tag minimum: strconv.ParseFloat: parsing "x": invalid syntax, failed to parse int value y in tag maxLength: strconv.ParseInt: parsing "y": invalid syntax`},
		// A value no JSON type of the node reads is named by that type.
		{reflect.TypeFor[tdDefaultHolder](), `reflector: tdBadDefault.v: tag default value "x" is not an array, the JSON type the field is written as`},
		{reflect.TypeFor[tdAnyDefaultHolder](), `reflector: tdAnyDefault.v: parsing default as JSON: ` + defaultErr.Error()},
	} {
		_, err := reflectWith(t, nil, c.root)
		if err == nil || err.Error() != c.want {
			t.Errorf("%v:\n got  %v\n want %s", c.root, err, c.want)
		}
	}
}

// TestRequiredNullableRefused pins the refusal of a required or nullable tag
// at any prefix and with any value, on every field whose tags are read.
func TestRequiredNullableRefused(t *testing.T) {
	const (
		required = ": tag %s is not read: a property is required unless encoding/json may omit it; use the json omitempty or omitzero option"
		nullable = ": tag %s is not read: null comes from the Go type and the nullability policy; use a pointer or set the policy"
	)
	for _, c := range []struct {
		root reflect.Type
		path string
		text string
		key  string
	}{
		{reflect.TypeFor[tdRequired](), "tdRequired.v", required, "required"},
		{reflect.TypeFor[tdRequiredOmit](), "tdRequiredOmit.s", required, "required"},
		{reflect.TypeFor[tdRequiredJunk](), "tdRequiredJunk.v", required, "required"},
		{reflect.TypeFor[tdNullable](), "tdNullable.v", nullable, "nullable"},
		{reflect.TypeFor[tdItemsNullable](), "tdItemsNullable.v", nullable, "items.nullable"},
		{reflect.TypeFor[tdMapRequired](), "tdMapRequired.v", required, "additionalProperties.required"},
		{reflect.TypeFor[tdDeepNullable](), "tdDeepNullable.v", nullable, "items.additionalProperties.nullable"},
		// The refusal comes before the check that the element exists.
		{reflect.TypeFor[tdNoElement](), "tdNoElement.v", required, "items.required"},
		{reflect.TypeFor[tdPromoted](), "tdPromoted.v", nullable, "nullable"},
		{reflect.TypeFor[tdStringOption](), "tdStringOption.v", nullable, "nullable"},
		{reflect.TypeFor[tdBlankNullable](), "tdBlankNullable._", nullable, "nullable"},
		{reflect.TypeFor[tdEmbedNullable](), "tdEmbedNullable.M", nullable, "additionalProperties.nullable"},
	} {
		if c.root == reflect.TypeFor[tdEmbedNullable]() && !jsonshape.V2() {
			continue
		}
		want := "reflector: " + c.path + fmt.Sprintf(c.text, c.key)
		_, err := reflectWith(t, nil, c.root)
		if err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", c.root, err, want)
		}
	}
}

// TestTagDialectCoversEngineTags pins the dialect's scalar keys to
// corpus.DialectKeys, which reflector/compat pins to swaggest's Schema; the
// order orders the joined parse errors.
func TestTagDialectCoversEngineTags(t *testing.T) {
	if got := reflector.DialectKeys(); !slices.Equal(got, corpus.DialectKeys) {
		t.Errorf("dialect keys:\n got  %v\n want %v", got, corpus.DialectKeys)
	}
}

type (
	refAnyFirst struct {
		F any `json:"f" ref:"#/definitions/X" description:"d"`
	}
	refAnyLast struct {
		F any `json:"f" description:"d" ref:"#/definitions/X"`
	}
	compEmbedTarget struct {
		F struct {
			M map[string]int `json:",embed"`
		} `json:"f" component:"X"`
	}
)

// TestWalkerComponentTag pins the `component` tag to the baseline's bytes and
// errors.
func TestWalkerComponentTag(t *testing.T) {
	for _, c := range []struct {
		holder any
		want   string
	}{
		{compScalar{}, `{"compScalar":{"type":"object","properties":{"s":{"$ref":"#/components/schemas/MessageState","description":"the state"},"o":{"$ref":"#/components/schemas/MessageState"}},"required":["s"]}}`},
		{compNullable{}, `{"compNullable":{"type":"object","properties":{"p":{"anyOf":[{"$ref":"#/components/schemas/MessageState"},{"type":"null","enum":[null]}]},"pd":{"anyOf":[{"$ref":"#/components/schemas/MessageState"},{"type":"null","enum":[null]}],"description":"d"}},"required":["p","pd"]}}`},
		{compSlice{}, `{"compSlice":{"type":"object","properties":{"l":{"type":["array","null"],"minItems":1,"items":{"$ref":"#/components/schemas/TagKind"}},"pl":{"type":["array","null"],"items":{"$ref":"#/components/schemas/TagKind"}},"a":{"type":"array","minItems":2,"maxItems":2,"items":{"$ref":"#/components/schemas/TagKind"}}},"required":["l","pl","a"]}}`},
		{compElemNull{}, `{"compElemNull":{"type":"object","properties":{"lp":{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/TagKind"},{"type":"null","enum":[null]}]}}},"required":["lp"]}}`},
		{compMap{}, `{"compMap":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/V"}},"mp":{"type":["object","null"],"additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/V"},{"type":"null","enum":[null]}]}}},"required":["m","mp"]}}`},
		{compRaw{}, `{"compRaw":{"type":"object","properties":{"r":{"$ref":"#/components/schemas/DecisionInput"},"pr":{"anyOf":[{"$ref":"#/components/schemas/DecisionInput"},{"type":"null","enum":[null]}]}},"required":["r","pr"]}}`},
		{compPromoted{}, `{"compPromoted":{"type":"object","properties":{"a":{"type":"string"},"e":{"$ref":"#/components/schemas/EK"},"z":{"type":"string"}},"required":["a","e","z"]}}`},
		{compTypeless{}, `{"compTypeless":{"type":"object","properties":{"r":{"type":["array","null"],"items":{"$ref":"#/components/schemas/Raw"}},"a":{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/Raw"},{"type":"null","enum":[null]}]}},"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/Raw"}},"ma":{"type":["object","null"],"additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/Raw"},{"type":"null","enum":[null]}]}}},"required":["r","a","m","ma"]}}`},
		// A ref tag replaces a typeless value and keeps its annotations, in
		// either tag order.
		{refAnyFirst{}, `{"refAnyFirst":{"type":"object","properties":{"f":{"anyOf":[{"$ref":"#/components/schemas/X"},{"type":"null","enum":[null]}],"description":"d"}},"required":["f"]}}`},
		{refAnyLast{}, `{"refAnyLast":{"type":"object","properties":{"f":{"anyOf":[{"$ref":"#/components/schemas/X"},{"type":"null","enum":[null]}],"description":"d"}},"required":["f"]}}`},
		{compAnnotated{}, `{"compAnnotated":{"type":"object","properties":{"s":{"$ref":"#/components/schemas/X","description":"d","title":"t","default":"z","readOnly":true,"deprecated":true},"w":{"$ref":"#/components/schemas/X","examples":["a","b"],"writeOnly":true},"l":{"type":["array","null"],"items":{"$ref":"#/components/schemas/X","description":"e"}},"lp":{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/X"},{"type":"null","enum":[null]}],"description":"e"}},"p":{"anyOf":[{"$ref":"#/components/schemas/X"},{"type":"null","enum":[null]}],"description":"d"}},"required":["s","w","l","lp","p"]}}`},
	} {
		if got := walkJSON(t, nil, reflect.TypeOf(c.holder)); got != c.want {
			t.Errorf("%T:\n got  %s\n want %s", c.holder, got, c.want)
		}
	}

	// The embed option's map is not the field's own, so the tag replaces the
	// whole struct.
	if jsonshape.V2() {
		want := `{"compEmbedTarget":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/X"}},"required":["f"]}}`
		if got := walkJSON(t, nil, reflect.TypeFor[compEmbedTarget]()); got != want {
			t.Errorf("compEmbedTarget:\n got  %s\n want %s", got, want)
		}
	}

	conflict := reflect.TypeFor[struct {
		F string `json:"f" component:"X" format:"uuid" pattern:"^a" enum:"a"`
	}]()
	onComponent := reflect.TypeFor[struct {
		F []Inner `json:"f" component:"X"`
	}]()
	badName := reflect.TypeFor[struct {
		F string `json:"f" component:"a b"`
	}]()
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[compFlatEmbed](), "reflector: compFlatEmbed.compEmbedBase: component tag on an embedded struct that is flattened; tag its fields instead"},
		{conflict, "reflector: reflecting " + conflict.String() + ": reflector: f: component tag cannot combine with enum, format, pattern: the $ref replaces the value they constrain"},
		{onComponent, "reflector: reflecting " + onComponent.String() + `: reflector: f: component tag on a value that reflects to component "Inner"; the tag replaces plain values only`},
		{badName, "reflector: reflecting " + badName.String() + `: reflector: f: component tag: apidoc: invalid component name "a b": want ^[a-zA-Z0-9._-]+$`},
	} {
		_, err := reflectWith(t, nil, c.root)
		if err == nil || err.Error() != c.want {
			t.Errorf("%v:\n got  %v\n want %s", c.root, err, c.want)
		}
	}
}

type (
	dtIntDefault struct {
		V int `json:"v" default:"null"`
	}
	dtIntConst struct {
		V int `json:"v" const:"null"`
	}
	dtIntExample struct {
		V int `json:"v" example:"null"`
	}
	dtIntOmitDefault struct {
		V int `json:"v,omitempty" default:"null"`
	}
	dtPtrDefault struct {
		V *int `json:"v" default:"null"`
	}
	dtPtrConst struct {
		V *int `json:"v" const:"null"`
	}
	dtStringDefault struct {
		V string `json:"v" default:"null"`
	}
	dtStringOption struct {
		V int `json:"v,string" default:"null"`
	}
	dtEmbedMinProperties struct {
		X int            `json:"x"`
		M map[string]int `json:",embed" minProperties:"1"`
	}
	dtEmbedDescription struct {
		X int            `json:"x"`
		M map[string]int `json:",embed" description:"x"`
	}
	dtEmbedItems struct {
		X int            `json:"x"`
		M map[string]int `json:",embed" items.maximum:"1"`
	}
	dtEmbedEnum struct {
		X int            `json:"x"`
		M map[string]int `json:",embed" enum:"1,2"`
	}
	dtEmbedValue struct {
		X int            `json:"x"`
		M map[string]int `json:",embed" additionalProperties.maximum:"5"`
	}
	dtEmbedRaw struct {
		X int             `json:"x"`
		R json.RawMessage `json:",embed" additionalProperties.maxLength:"1"`
	}
	dtBlankDefault struct {
		_ struct{} `default:"{}"`
		A int      `json:"a"`
	}
	dtBlankConst struct {
		_ struct{} `const:"{}"`
		A int      `json:"a"`
	}
	dtBlankEnum struct {
		_ struct{} `enum:"a"`
		A int      `json:"a"`
	}
	dtBlankDoc struct {
		_ struct{} `doc:"x"`
		A int      `json:"a"`
	}
	dtBlankItems struct {
		_ struct{} `items.maxLength:"1"`
		A int      `json:"a"`
	}
	dtBlankValue struct {
		_ struct{} `additionalProperties.minimum:"1"`
		A int      `json:"a"`
	}
	dtBlankKept struct {
		_ struct{} `description:"x" additionalProperties:"false"`
		A int      `json:"a"`
	}
	dtBlankExample struct {
		_ struct{} `example:"null"`
		A int      `json:"a"`
	}
	dtPtrExample struct {
		V *int `json:"v" example:"null"`
	}
	dtStringOptionExample struct {
		V *int `json:"v,string" example:"null"`
	}
	dtStringOptionPlainExample struct {
		V int `json:"v,string" example:"null"`
	}
	dtIntExamplesNull struct {
		V int `json:"v" examples:"[1,null]"`
	}
	dtPtrExamplesNull struct {
		V *int `json:"v" examples:"[1,null]"`
	}
	dtIntEnumNull struct {
		V int `json:"v" enum:"[1,null]"`
	}
	dtPtrEnumNull struct {
		V *int `json:"v" enum:"[1,null]"`
	}
	dtItemsEnumNull struct {
		V []int `json:"v" items.enum:"[1,null]"`
	}
	dtPtrItemsEnumNull struct {
		V []*int `json:"v" items.enum:"[1,null]"`
	}
	dtValuesEnumNull struct {
		V map[string]int `json:"v" additionalProperties.enum:"[1,null]"`
	}
	dtStringOptionEnumNull struct {
		V int `json:"v,string" enum:"[1,null]"`
	}
	dtAnyDefault struct {
		V any `json:"v" default:"null"`
	}
	dtAnyConst struct {
		V any `json:"v" const:"null"`
	}
	dtRawDefault struct {
		V json.RawMessage `json:"v" default:"null"`
	}
	dtAnyExample struct {
		V any `json:"v" example:"null"`
	}
	dtRawExample struct {
		V json.RawMessage `json:"v" example:"null"`
	}
	dtLiftE struct {
		V int `json:"v" default:"null"`
	}
	// dtLift promotes V through an embedded pointer, which makes it optional,
	// not null.
	dtLift struct {
		*dtLiftE
	}
	dtSubKey     int
	dtSubDefault struct {
		V dtSubKey `json:"v" default:"null"`
	}
	dtSubItems struct {
		V []dtSubKey `json:"v" items.enum:"[1,null]"`
	}
)

// TestDroppedTagsRefused pins the refusal of a tag the document could not
// carry: a null value where the node admits none, a null default or const,
// a key on an ,embed field that reaches no schema, and a key a blank _ field
// does not read. A null example where null is admitted is written.
func TestDroppedTagsRefused(t *testing.T) {
	const (
		notInteger  = ": tag %s value null is not an integer, the JSON type the field is written as"
		unsupported = ": tag %s value null is not supported: a null default or const cannot be written; drop the tag"
		embed       = ": tag %s reaches no schema: encoding/json writes an ,embed field's members in place of the field; " +
			"constrain the values with additionalProperties. keys, or the object with a blank _ field"
		blank      = ": tag %s is not read on a blank _ field, which sets the object's own keywords; "
		blankDoc   = blank + "use description"
		blankField = blank + "put it on a field"
		blankElem  = blank + "put it on the slice or map field it constrains"
	)
	refused := func(root reflect.Type, path, text, key string) reachCase {
		return reachCase{root.Name() + " " + key, roots(root), "reflector: " + path + fmt.Sprintf(text, key), true}
	}
	cases := []reachCase{
		refused(reflect.TypeFor[dtIntDefault](), "dtIntDefault.v", notInteger, "default"),
		refused(reflect.TypeFor[dtIntConst](), "dtIntConst.v", notInteger, "const"),
		refused(reflect.TypeFor[dtIntExample](), "dtIntExample.v", notInteger, "example"),
		refused(reflect.TypeFor[dtIntOmitDefault](), "dtIntOmitDefault.v", notInteger, "default"),
		refused(reflect.TypeFor[dtPtrDefault](), "dtPtrDefault.v", unsupported, "default"),
		refused(reflect.TypeFor[dtPtrConst](), "dtPtrConst.v", unsupported, "const"),
		refused(reflect.TypeFor[dtStringOption](), "dtStringOption.v", notInteger, "default"),
		// A string node reads the text as a string.
		{"string default", roots(reflect.TypeFor[dtStringDefault]()),
			`{"dtStringDefault":{"type":"object","properties":{"v":{"type":"string","default":"null"}},"required":["v"]}}`, false},
		refused(reflect.TypeFor[dtBlankDefault](), "dtBlankDefault._", blankField, "default"),
		refused(reflect.TypeFor[dtBlankConst](), "dtBlankConst._", blankField, "const"),
		refused(reflect.TypeFor[dtBlankEnum](), "dtBlankEnum._", blankField, "enum"),
		refused(reflect.TypeFor[dtBlankDoc](), "dtBlankDoc._", blankDoc, "doc"),
		refused(reflect.TypeFor[dtBlankItems](), "dtBlankItems._", blankElem, "items.maxLength"),
		refused(reflect.TypeFor[dtBlankValue](), "dtBlankValue._", blankElem, "additionalProperties.minimum"),
		{"blank kept", roots(reflect.TypeFor[dtBlankKept]()),
			`{"dtBlankKept":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"],"additionalProperties":false,"description":"x"}}`, false},
		{"blank example", roots(reflect.TypeFor[dtBlankExample]()),
			"reflector: dtBlankExample._: tag example value null is not an object, the JSON type the field is written as", true},

		// A null example is written where null is admitted, as a list's null is.
		{"null example", roots(reflect.TypeFor[dtPtrExample]()),
			`{"dtPtrExample":{"type":"object","properties":{"v":{"type":["integer","null"],"format":"int64","examples":[null]}},"required":["v"]}}`, false},
		{",string null example", roots(reflect.TypeFor[dtStringOptionExample]()),
			`{"dtStringOptionExample":{"type":"object","properties":{"v":{"type":["string","null"],"examples":[null]}},"required":["v"]}}`, false},
		refused(reflect.TypeFor[dtStringOptionPlainExample](), "dtStringOptionPlainExample.v", notInteger, "example"),
		refused(reflect.TypeFor[dtIntExamplesNull](), "dtIntExamplesNull.v", notInteger, "examples"),
		{"null in examples", roots(reflect.TypeFor[dtPtrExamplesNull]()),
			`{"dtPtrExamplesNull":{"type":"object","properties":{"v":{"type":["integer","null"],"format":"int64","examples":[1,null]}},"required":["v"]}}`, false},
		refused(reflect.TypeFor[dtIntEnumNull](), "dtIntEnumNull.v", notInteger, "enum"),
		{"null in enum", roots(reflect.TypeFor[dtPtrEnumNull]()),
			`{"dtPtrEnumNull":{"type":"object","properties":{"v":{"type":["integer","null"],"enum":[1,null],"format":"int64"}},"required":["v"]}}`, false},
		refused(reflect.TypeFor[dtItemsEnumNull](), "dtItemsEnumNull.v", notInteger, "items.enum"),
		{"null in items.enum", roots(reflect.TypeFor[dtPtrItemsEnumNull]()),
			`{"dtPtrItemsEnumNull":{"type":"object","properties":{"v":{"type":["array","null"],"items":{"type":["integer","null"],"enum":[1,null],"format":"int64"}}},"required":["v"]}}`, false},
		refused(reflect.TypeFor[dtValuesEnumNull](), "dtValuesEnumNull.v", notInteger, "additionalProperties.enum"),
		refused(reflect.TypeFor[dtStringOptionEnumNull](), "dtStringOptionEnumNull.v", notInteger, "enum"),

		// A node with no type admits null, but the IR cannot write a null
		// default or const there either.
		refused(reflect.TypeFor[dtAnyDefault](), "dtAnyDefault.v", unsupported, "default"),
		refused(reflect.TypeFor[dtAnyConst](), "dtAnyConst.v", unsupported, "const"),
		refused(reflect.TypeFor[dtRawDefault](), "dtRawDefault.v", unsupported, "default"),
		{"null example with no type", roots(reflect.TypeFor[dtAnyExample]()),
			`{"dtAnyExample":{"type":"object","properties":{"v":{"examples":[null]}},"required":["v"]}}`, false},
		{"null example on json.RawMessage", roots(reflect.TypeFor[dtRawExample]()),
			`{"dtRawExample":{"type":"object","properties":{"v":{"examples":[null]}},"required":["v"]}}`, false},
		refused(reflect.TypeFor[dtLift](), "dtLift.v", notInteger, "default"),
	}
	if jsonshape.V2() {
		cases = append(cases,
			refused(reflect.TypeFor[dtEmbedMinProperties](), "dtEmbedMinProperties.M", embed, "minProperties"),
			refused(reflect.TypeFor[dtEmbedDescription](), "dtEmbedDescription.M", embed, "description"),
			refused(reflect.TypeFor[dtEmbedItems](), "dtEmbedItems.M", embed, "items.maximum"),
			refused(reflect.TypeFor[dtEmbedEnum](), "dtEmbedEnum.M", embed, "enum"),
			refused(reflect.TypeFor[dtEmbedRaw](), "dtEmbedRaw.R", embed, "additionalProperties.maxLength"),
			// A prefixed key reaches the map's values.
			reachCase{"embed value", roots(reflect.TypeFor[dtEmbedValue]()),
				`{"dtEmbedValue":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"type":"integer","maximum":5,"format":"int64"}}}`, false},
		)
	}
	checkReaches(t, cases)

	// A policy that admits no null on a pointer makes the null of another type.
	plain := &reflector.Reflector{Nullability: func(reflect.StructField) apidoc.Verdict { return apidoc.VerdictPlain }}
	want := "reflector: dtPtrDefault.v" + fmt.Sprintf(notInteger, "default")
	if _, err := reflectWith(t, plain, reflect.TypeFor[dtPtrDefault]()); err == nil || err.Error() != want {
		t.Errorf("dtPtrDefault under VerdictPlain:\n got  %v\n want %s", err, want)
	}

	// A Null substitute lifts the field's verdict and makes its elements null.
	sub := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[dtSubKey](): {As: reflect.TypeFor[int](), Null: true},
	}}
	want = "reflector: dtSubDefault.v" + fmt.Sprintf(unsupported, "default")
	if _, err := reflectWith(t, sub, reflect.TypeFor[dtSubDefault]()); err == nil || err.Error() != want {
		t.Errorf("dtSubDefault under a Null substitute:\n got  %v\n want %s", err, want)
	}
	want = `{"dtSubItems":{"type":"object","properties":{"v":{"type":["array","null"],"items":{"type":["integer","null"],"enum":[1,null],"format":"int64"}}},"required":["v"]}}`
	if got := walkJSON(t, sub, reflect.TypeFor[dtSubItems]()); got != want {
		t.Errorf("dtSubItems under a Null substitute:\n got  %s\n want %s", got, want)
	}
}

type (
	rtComponents struct {
		V Leaf `json:"v" ref:"#/components/schemas/Other"`
	}
	rtComponentsItems struct {
		V []string `json:"v" items.ref:"#/components/schemas/Other"`
	}
	rtDefinitions struct {
		V Leaf `json:"v" ref:"#/definitions/Other"`
	}
	rtBare struct {
		V Leaf `json:"v" ref:"Other"`
	}
	rtInt8 struct {
		V int8 `json:"v" ref:"Other"`
	}
	rtBytes struct {
		V []uint8 `json:"v" ref:"Other"`
	}
	rtInt16Items struct {
		V []int16 `json:"v" items.ref:"Other"`
	}
	rtUint32Values struct {
		V map[string]uint32 `json:"v" additionalProperties.ref:"Other"`
	}
	rtInt8Maximum struct {
		V int8 `json:"v" ref:"Other" maximum:"5"`
	}
	rtInt8Description struct {
		V int8 `json:"v" ref:"Other" description:"d"`
	}
	rtInt8Format struct {
		V int8 `json:"v" ref:"Other" format:"int8"`
	}
	rtInt8Const struct {
		V int8 `json:"v" ref:"Other" const:"3"`
	}
	rtTime struct {
		V time.Time `json:"v" ref:"Other"`
	}
	rtTimeItems struct {
		V []time.Time `json:"v" items.ref:"Other"`
	}
	// rtPtrBytes writes text through a pointer receiver, which a map value
	// does not reach, so the value is written as base64.
	rtPtrBytes       []byte
	rtPtrBytesValues struct {
		V map[string]rtPtrBytes `json:"v" additionalProperties.ref:"Other"`
	}
	rtBadName struct {
		V Leaf `json:"v" ref:"bad name"`
	}
	rtBadNameItems struct {
		V []string `json:"v" items.ref:"#/components/schemas/a b"`
	}
	rtBadNameValues struct {
		V map[string]int `json:"v" additionalProperties.ref:"#/definitions/a/b"`
	}
	rtBadNameBlank struct {
		_ struct{} `ref:"#/definitions/"`
		V int      `json:"v"`
	}
)

func (*rtPtrBytes) MarshalText() ([]byte, error) { return []byte("p"), nil }

// TestRefTag pins the ref tag's target, read without its definitions or
// components prefix, and the $ref it writes, which keeps only the
// annotations and the keywords the tags set: a format, bounds or encoding the
// replaced type derives goes, a tag's stays even where it equals the derived
// one. The field's own type is still reached.
func TestRefTag(t *testing.T) {
	const (
		other = `{"$ref":"#/components/schemas/Other"}`
		// wantName is apidoc's reason for refusing a component name.
		wantName = "want ^[a-zA-Z0-9._-]+$"
		leaf     = `{"Leaf":{"type":"object","properties":{"b":{"type":"boolean"}},"required":["b"]},`
	)
	checkReaches(t, []reachCase{
		{"components form", roots(reflect.TypeFor[rtComponents]()),
			leaf + `"rtComponents":{"type":"object","properties":{"v":` + other + `},"required":["v"]}}`, false},
		{"components form on items", roots(reflect.TypeFor[rtComponentsItems]()),
			`{"rtComponentsItems":{"type":"object","properties":{"v":{"type":["array","null"],"items":` + other + `}},"required":["v"]}}`, false},
		{"definitions form", roots(reflect.TypeFor[rtDefinitions]()),
			leaf + `"rtDefinitions":{"type":"object","properties":{"v":` + other + `},"required":["v"]}}`, false},
		{"bare name", roots(reflect.TypeFor[rtBare]()),
			leaf + `"rtBare":{"type":"object","properties":{"v":` + other + `},"required":["v"]}}`, false},
		{"integer kind", roots(reflect.TypeFor[rtInt8]()),
			`{"rtInt8":{"type":"object","properties":{"v":` + other + `},"required":["v"]}}`, false},
		{"byte slice", roots(reflect.TypeFor[rtBytes]()),
			`{"rtBytes":{"type":"object","properties":{"v":{"anyOf":[` + other + `,{"type":"null","enum":[null]}]}},"required":["v"]}}`, false},
		{"integer items", roots(reflect.TypeFor[rtInt16Items]()),
			`{"rtInt16Items":{"type":"object","properties":{"v":{"type":["array","null"],"items":` + other + `}},"required":["v"]}}`, false},
		{"integer map values", roots(reflect.TypeFor[rtUint32Values]()),
			`{"rtUint32Values":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":` + other + `}},"required":["v"]}}`, false},
		{"tag bound", roots(reflect.TypeFor[rtInt8Maximum]()),
			`{"rtInt8Maximum":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/Other","maximum":5}},"required":["v"]}}`, false},
		{"tag description", roots(reflect.TypeFor[rtInt8Description]()),
			`{"rtInt8Description":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/Other","description":"d"}},"required":["v"]}}`, false},
		{"tag format equal to the derived one", roots(reflect.TypeFor[rtInt8Format]()),
			`{"rtInt8Format":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/Other","format":"int8"}},"required":["v"]}}`, false},
		{"tag const", roots(reflect.TypeFor[rtInt8Const]()),
			`{"rtInt8Const":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/Other","const":3}},"required":["v"]}}`, false},
		{"type format", roots(reflect.TypeFor[rtTime]()),
			`{"rtTime":{"type":"object","properties":{"v":` + other + `},"required":["v"]}}`, false},
		{"type format on items", roots(reflect.TypeFor[rtTimeItems]()),
			`{"rtTimeItems":{"type":"object","properties":{"v":{"type":["array","null"],"items":` + other + `}},"required":["v"]}}`, false},
		{"base64 map value", roots(reflect.TypeFor[rtPtrBytesValues]()),
			`{"rtPtrBytesValues":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"anyOf":[` + other + `,{"type":"null","enum":[null]}]}}},"required":["v"]}}`, false},
		// The target is a component name, checked where the tag is read.
		{"invalid name", roots(reflect.TypeFor[rtBadName]()),
			`reflector: rtBadName.v: tag ref: apidoc: invalid component name "bad name": ` + wantName, true},
		{"invalid name on items", roots(reflect.TypeFor[rtBadNameItems]()),
			`reflector: rtBadNameItems.v: tag items.ref: apidoc: invalid component name "a b": ` + wantName, true},
		{"invalid name on map values", roots(reflect.TypeFor[rtBadNameValues]()),
			`reflector: rtBadNameValues.v: tag additionalProperties.ref: apidoc: invalid component name "a/b": ` + wantName, true},
		{"empty name on a blank field", roots(reflect.TypeFor[rtBadNameBlank]()),
			`reflector: rtBadNameBlank._: tag ref: apidoc: invalid component name "": ` + wantName, true},
	})
	for _, rt := range roots(reflect.TypeFor[rtBadName](), reflect.TypeFor[rtBadNameItems](), reflect.TypeFor[rtBadNameValues](), reflect.TypeFor[rtBadNameBlank]()) {
		if _, err := reflectWith(t, &reflector.Reflector{}, rt); !errors.Is(err, apidoc.ErrInvalidComponentName) {
			t.Errorf("%v: %v does not wrap apidoc.ErrInvalidComponentName", rt, err)
		}
	}
}

type (
	evDefault struct {
		V []int `json:"v" items.default:"5"`
	}
	evInt8Default struct {
		V []int8 `json:"v" items.default:"300"`
	}
	evPtrExample struct {
		V []*int `json:"v" items.example:"null"`
	}
	evIntExample struct {
		V []int `json:"v" items.example:"null"`
	}
	evPtrDefault struct {
		V []*int `json:"v" items.default:"null"`
	}
	evSubKey     int
	evSubExample struct {
		V []evSubKey `json:"v" items.example:"null"`
	}
	evMixedChain struct {
		V []map[string]int `json:"v" items.additionalProperties.default:"1"`
	}
	evValueDoc struct {
		V map[string]string `json:"v" additionalProperties.doc:"d"`
	}
	evDocConflict struct {
		V []string `json:"v" items.doc:"a" items.description:"b"`
	}
	evDocAgrees struct {
		V []string `json:"v" items.doc:"a" items.description:"a"`
	}
	evConstExamples struct {
		V []string `json:"v" items.const:"a" items.examples:"[\"a\"]"`
	}
	evShared struct {
		V []Leaf `json:"v" items.default:"{}"`
	}
	evLevel      int
	evDeepLevels struct {
		V []**evLevel `json:"v" items.default:"1"`
	}
	evDeepLevelsText struct {
		V []**evLevel `json:"v" items.default:"x"`
	}
	evAnyDefault struct {
		V []any `json:"v" items.default:"x"`
	}
	evBadExamples struct {
		V []int `json:"v" items.examples:"[1"`
	}
	evNoItems struct {
		V string `json:"v" items.default:"x"`
	}
	evNoValues struct {
		V []int `json:"v" additionalProperties.const:"1"`
	}
	evNested struct {
		V [][]int `json:"v" items.items.default:"1"`
	}
	evEmbedDefault struct {
		X int            `json:"x"`
		M map[string]int `json:",embed" additionalProperties.default:"1"`
	}
)

func (evLevel) Enum() []any { return []any{1, 2} }

// TestElementValueTags pins that default, const, example, examples and doc
// below items. or additionalProperties. reach an inline element as a field's
// own reach the field, judged by the element's types, kind and null rule.
func TestElementValueTags(t *testing.T) {
	prop := func(holder, node string) string {
		return `{"` + holder + `":{"type":"object","properties":{"v":` + node + `},"required":["v"]}}`
	}
	cases := []reachCase{
		{"items default", roots(reflect.TypeFor[evDefault]()),
			prop("evDefault", `{"type":["array","null"],"items":{"type":"integer","format":"int64","default":5}}`), false},
		{"items default out of range", roots(reflect.TypeFor[evInt8Default]()),
			"reflector: evInt8Default.v: tag items.default value 300 is out of range for int8", true},
		{"null example on a nullable element", roots(reflect.TypeFor[evPtrExample]()),
			prop("evPtrExample", `{"type":["array","null"],"items":{"type":["integer","null"],"format":"int64","examples":[null]}}`), false},
		{"null example on a plain element", roots(reflect.TypeFor[evIntExample]()),
			"reflector: evIntExample.v: tag items.example value null is not an integer, the JSON type the field is written as", true},
		{"null default on a nullable element", roots(reflect.TypeFor[evPtrDefault]()),
			"reflector: evPtrDefault.v: tag items.default value null is not supported: a null default or const cannot be written; drop the tag", true},
		{"values default under items", roots(reflect.TypeFor[evMixedChain]()),
			prop("evMixedChain", `{"type":["array","null"],"items":{"type":["object","null"],"additionalProperties":{"type":"integer","format":"int64","default":1}}}`), false},
		{"value doc", roots(reflect.TypeFor[evValueDoc]()),
			prop("evValueDoc", `{"type":["object","null"],"additionalProperties":{"type":"string","description":"d"}}`), false},
		{"items doc against description", roots(reflect.TypeFor[evDocConflict]()),
			`reflector: reflecting reflector_test.evDocConflict: reflector: evDocConflict.v: items.doc and items.description tags disagree ("a" vs "b")`, true},
		{"items doc beside the same description", roots(reflect.TypeFor[evDocAgrees]()),
			prop("evDocAgrees", `{"type":["array","null"],"items":{"type":"string","description":"a"}}`), false},
		{"items const and examples", roots(reflect.TypeFor[evConstExamples]()),
			prop("evConstExamples", `{"type":["array","null"],"items":{"type":"string","const":"a","examples":["a"]}}`), false},
		{"items default on a shared definition", roots(reflect.TypeFor[evShared]()),
			"reflector: evShared.v: tag items.default would constrain the shared definition Leaf; put the constraint on Leaf itself", true},
		// Behind two pointers the element is retried inline with its Enum.
		{"items default behind two pointers", roots(reflect.TypeFor[evDeepLevels]()),
			prop("evDeepLevels", `{"type":["array","null"],"items":{"type":["integer","null"],"enum":[1,2,null],"format":"int64","default":1}}`), false},
		{"items default the inline element refuses", roots(reflect.TypeFor[evDeepLevelsText]()),
			`reflector: evDeepLevelsText.v: tag items.default value "x" is not an integer, the JSON type the field is written as`, true},
		// A value or examples that are no JSON are refused at the field.
		{"items default on an element with no type", roots(reflect.TypeFor[evAnyDefault]()),
			"reflector: evAnyDefault.v: parsing items.default as JSON: invalid character 'x' looking for beginning of value", true},
		{"items examples that are no JSON", roots(reflect.TypeFor[evBadExamples]()),
			"reflector: evBadExamples.v: failed to parse items.examples: unexpected end of JSON input", true},
		{"items default on a string", roots(reflect.TypeFor[evNoItems]()),
			"reflector: evNoItems.v: tag items.default does not apply to a string, the JSON type the field is written as", true},
		{"values const on an array", roots(reflect.TypeFor[evNoValues]()),
			"reflector: evNoValues.v: tag additionalProperties.const does not apply to an array, the JSON type the field is written as", true},
		{"nested items default", roots(reflect.TypeFor[evNested]()),
			prop("evNested", `{"type":["array","null"],"items":{"type":["array","null"],"items":{"type":"integer","format":"int64","default":1}}}`), false},
	}
	if jsonshape.V2() {
		cases = append(cases, reachCase{"embed values default", roots(reflect.TypeFor[evEmbedDefault]()),
			`{"evEmbedDefault":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"type":"integer","format":"int64","default":1}}}`, false})
	}
	checkReaches(t, cases)

	// A Null substitute makes the element admit null, so its example is written.
	sub := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[evSubKey](): {As: reflect.TypeFor[int](), Null: true},
	}}
	want := prop("evSubExample", `{"type":["array","null"],"items":{"type":["integer","null"],"format":"int64","examples":[null]}}`)
	if got := walkJSON(t, sub, reflect.TypeFor[evSubExample]()); got != want {
		t.Errorf("evSubExample under a Null substitute:\n got  %s\n want %s", got, want)
	}
}

// ntNull declares a schema that admits null alone.
type ntNull struct{}

func (ntNull) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"null"}`), nil }

type (
	ntItemsDefault struct {
		V []ntNull `json:"v" items.default:"null"`
	}
	ntItemsConst struct {
		V []ntNull `json:"v" items.const:"null"`
	}
	ntItemsExample struct {
		V []ntNull `json:"v" items.example:"null"`
	}
	ntItemsExamples struct {
		V []ntNull `json:"v" items.examples:"[null]"`
	}
	ntItemsNumber struct {
		V []ntNull `json:"v" items.default:"5"`
	}
	ntItemsText struct {
		V []ntNull `json:"v" items.example:"abc"`
	}
	ntItemsPadded struct {
		V []ntNull `json:"v" items.example:" null"`
	}
	ntItemsListed struct {
		V []ntNull `json:"v" items.examples:"[null,5]"`
	}
	ntValuesDefault struct {
		V map[string]ntNull `json:"v" additionalProperties.default:"null"`
	}
	ntValuesExample struct {
		V map[string]ntNull `json:"v" additionalProperties.example:"null"`
	}
	ntItemsEnumNull struct {
		V []ntNull `json:"v" items.enum:"[null]"`
	}
	ntItemsEnumArray struct {
		V []ntNull `json:"v" items.enum:"[5]"`
	}
	ntItemsEnumList struct {
		V []ntNull `json:"v" items.enum:"5"`
	}
	ntItemsEnumBare struct {
		V []ntNull `json:"v" items.enum:"null"`
	}
	ntStringDefault struct {
		V []*string `json:"v" items.default:"null"`
	}
)

// TestNullOnlyNodeValueTags pins that an element typed exactly null reads its
// value tags as null alone: an example or an enum null is written, a default
// or const is refused as a null one is elsewhere, and any other value is of
// another type.
func TestNullOnlyNodeValueTags(t *testing.T) {
	prop := func(holder, node string) string {
		return `{"` + holder + `":{"type":"object","properties":{"v":` + node + `},"required":["v"]}}`
	}
	const unsupported = " value null is not supported: a null default or const cannot be written; drop the tag"
	checkReaches(t, []reachCase{
		{"items default null", roots(reflect.TypeFor[ntItemsDefault]()),
			"reflector: ntItemsDefault.v: tag items.default" + unsupported, true},
		{"items const null", roots(reflect.TypeFor[ntItemsConst]()),
			"reflector: ntItemsConst.v: tag items.const" + unsupported, true},
		{"items example null", roots(reflect.TypeFor[ntItemsExample]()),
			prop("ntItemsExample", `{"type":["array","null"],"items":{"type":"null","enum":[null],"examples":[null]}}`), false},
		{"items examples null", roots(reflect.TypeFor[ntItemsExamples]()),
			prop("ntItemsExamples", `{"type":["array","null"],"items":{"type":"null","enum":[null],"examples":[null]}}`), false},
		{"items default number", roots(reflect.TypeFor[ntItemsNumber]()),
			"reflector: ntItemsNumber.v: tag items.default value 5 is not null, the JSON type the field is written as", true},
		{"items example text", roots(reflect.TypeFor[ntItemsText]()),
			`reflector: ntItemsText.v: tag items.example value "abc" is not null, the JSON type the field is written as`, true},
		{"items example padded", roots(reflect.TypeFor[ntItemsPadded]()),
			`reflector: ntItemsPadded.v: tag items.example value " null" is not null, the JSON type the field is written as`, true},
		{"items examples number", roots(reflect.TypeFor[ntItemsListed]()),
			"reflector: ntItemsListed.v: tag items.examples value 5 is not null, the JSON type the field is written as", true},
		{"values default null", roots(reflect.TypeFor[ntValuesDefault]()),
			"reflector: ntValuesDefault.v: tag additionalProperties.default" + unsupported, true},
		{"values example null", roots(reflect.TypeFor[ntValuesExample]()),
			prop("ntValuesExample", `{"type":["object","null"],"additionalProperties":{"type":"null","enum":[null],"examples":[null]}}`), false},
		{"items enum null", roots(reflect.TypeFor[ntItemsEnumNull]()),
			prop("ntItemsEnumNull", `{"type":["array","null"],"items":{"type":"null","enum":[null]}}`), false},
		{"items enum array", roots(reflect.TypeFor[ntItemsEnumArray]()),
			"reflector: ntItemsEnumArray.v: tag items.enum value 5 is not null, the JSON type the field is written as", true},
		{"items enum list", roots(reflect.TypeFor[ntItemsEnumList]()),
			`reflector: ntItemsEnumList.v: tag items.enum value "5" is not null, the JSON type the field is written as`, true},
		{"items enum bare null", roots(reflect.TypeFor[ntItemsEnumBare]()),
			"reflector: ntItemsEnumBare.v: tag items.enum value null is a bare null, not a list; write the values as a JSON array", true},
		// A nullable string element reads the text as a string first.
		{"nullable string element", roots(reflect.TypeFor[ntStringDefault]()),
			prop("ntStringDefault", `{"type":["array","null"],"items":{"type":["string","null"],"default":"null"}}`), false},
	})
}

type (
	ntField struct {
		V ntNull `json:"v"`
	}
	ntFieldElem struct {
		V []ntNull `json:"v"`
	}
	ntFieldDefault struct {
		V ntNull `json:"v" default:"null"`
	}
	ntFieldExample struct {
		V ntNull `json:"v" example:"null"`
	}
	ntFieldNumber struct {
		V ntNull `json:"v" default:"5"`
	}
	ntFieldMaxLen struct {
		V ntNull `json:"v" maxLength:"3"`
	}
	ntFieldPtr struct {
		V *ntNull `json:"v"`
	}
	ntFieldOmit struct {
		V ntNull `json:"v,omitempty"`
	}
	ntDescribed       struct{}
	ntDescribedFields struct {
		Example ntDescribed `json:"example" example:"null"`
		Plain   ntDescribed `json:"plain"`
	}
	ntDescribedNumber struct {
		V ntDescribed `json:"v" default:"5"`
	}
	ntDefined      struct{}
	ntDefinedField struct {
		V ntDefined `json:"v" example:"null"`
	}
	ntDefinedNumber struct {
		V ntDefined `json:"v" default:"5"`
	}
	ntKept      struct{}
	ntKeptField struct {
		V ntKept `json:"v" example:"null"`
	}
	ntKeptNumber struct {
		V ntKept `json:"v" default:"5"`
	}
)

// ntDescribed and ntDefined are inlined, ntDefined's enum restating its type;
// ntKept's maxLength makes it a definition.
func (ntDescribed) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"null","description":"x"}`), nil
}
func (ntDefined) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"null","enum":[null]}`), nil
}
func (ntKept) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"null","maxLength":1}`), nil
}

// TestNullOnlyField pins that a field of a type declaring null alone is the
// node its element gets, under the policy's verdict, with the element's value
// tag rules.
func TestNullOnlyField(t *testing.T) {
	const null = `{"type":"null","enum":[null]}`
	checkReaches(t, []reachCase{
		{"field", roots(reflect.TypeFor[ntField]()),
			`{"ntField":{"type":"object","properties":{"v":` + null + `},"required":["v"]}}`, false},
		{"element", roots(reflect.TypeFor[ntFieldElem]()),
			`{"ntFieldElem":{"type":"object","properties":{"v":{"type":["array","null"],"items":` + null + `}},"required":["v"]}}`, false},
		{"default null", roots(reflect.TypeFor[ntFieldDefault]()),
			"reflector: ntFieldDefault.v: tag default value null is not supported: a null default or const cannot be written; drop the tag", true},
		{"example null", roots(reflect.TypeFor[ntFieldExample]()),
			`{"ntFieldExample":{"type":"object","properties":{"v":{"type":"null","enum":[null],"examples":[null]}},"required":["v"]}}`, false},
		{"default number", roots(reflect.TypeFor[ntFieldNumber]()),
			"reflector: ntFieldNumber.v: tag default value 5 is not null, the JSON type the field is written as", true},
		{"constraint keyword", roots(reflect.TypeFor[ntFieldMaxLen]()),
			"reflector: ntFieldMaxLen.v: tag maxLength does not apply to null, the JSON type the field is written as", true},
		// The pointer's null is the node's own, and omitempty never omits a
		// struct, so both stay required.
		{"pointer", roots(reflect.TypeFor[ntFieldPtr]()),
			`{"ntFieldPtr":{"type":"object","properties":{"v":` + null + `},"required":["v"]}}`, false},
		{"omitempty", roots(reflect.TypeFor[ntFieldOmit]()),
			`{"ntFieldOmit":{"type":"object","properties":{"v":` + null + `},"required":["v"]}}`, false},
		{"declared description", roots(reflect.TypeFor[ntDescribedFields]()),
			`{"ntDescribedFields":{"type":"object","properties":{` +
				`"example":{"type":"null","enum":[null],"description":"x","examples":[null]},` +
				`"plain":{"type":"null","enum":[null],"description":"x"}},"required":["example","plain"]}}`, false},
		{"declared description, default number", roots(reflect.TypeFor[ntDescribedNumber]()),
			"reflector: ntDescribedNumber.v: tag default value 5 is not null, the JSON type the field is written as", true},
		{"declared enum", roots(reflect.TypeFor[ntDefinedField]()),
			`{"ntDefinedField":{"type":"object","properties":{"v":{"type":"null","enum":[null],"examples":[null]}},"required":["v"]}}`, false},
		{"declared enum, default number", roots(reflect.TypeFor[ntDefinedNumber]()),
			"reflector: ntDefinedNumber.v: tag default value 5 is not null, the JSON type the field is written as", true},
		// A reference is judged by its definition's type, null alone here.
		{"definition", roots(reflect.TypeFor[ntKeptField]()),
			`{"ntKept":{"type":"null","enum":[null],"maxLength":1},"ntKeptField":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/ntKept","examples":[null]}},"required":["v"]}}`, false},
		{"definition, default number", roots(reflect.TypeFor[ntKeptNumber]()),
			"reflector: ntKeptNumber.v: tag default value 5 is not null, the JSON type the field is written as", true},
	})
}

type (
	nkMinimum struct {
		V ntNull `json:"v" minimum:"3"`
	}
	nkTitle struct {
		V ntNull `json:"v" title:"t"`
	}
	nkItems struct {
		V ntNull `json:"v" items.maxLength:"3"`
	}
	nkValuesDefault struct {
		V ntNull `json:"v" additionalProperties.default:"x"`
	}
	nkElemMinimum struct {
		V []ntNull `json:"v" items.minimum:"1"`
	}
	nkElemItems struct {
		V []ntNull `json:"v" items.items.maxLength:"1"`
	}
	nkValueMaximum struct {
		V map[string]ntNull `json:"v" additionalProperties.maximum:"1"`
	}
	nkArrayMaxLength struct {
		V []ntNull `json:"v" maxLength:"3"`
	}
	nkKeptMinimum struct {
		V ntKept `json:"v" minimum:"1"`
	}
	nkKeptItems struct {
		V ntKept `json:"v" items.default:"x"`
	}
	nkEnumBare struct {
		V ntNull `json:"v" enum:"null"`
	}
	nkPtrMaxLength struct {
		V *ntNull `json:"v" maxLength:"3"`
	}
	nkPtrPtrElemMinimum struct {
		V []**ntNull `json:"v" items.minimum:"1"`
	}
)

// TestNullOnlyNodeKeys pins that a node typed exactly null is judged by null
// for a constraint keyword and has no element for a prefixed key, at a field,
// an element, a map value and a reference, while an annotation stays; an
// array of such elements gets no element hint for a keyword the element
// refuses too.
func TestNullOnlyNodeKeys(t *testing.T) {
	const tail = " does not apply to null, the JSON type the field is written as"
	checkReaches(t, []reachCase{
		{"minimum", roots(reflect.TypeFor[nkMinimum]()),
			"reflector: nkMinimum.v: tag minimum" + tail, true},
		{"annotation", roots(reflect.TypeFor[nkTitle]()),
			`{"nkTitle":{"type":"object","properties":{"v":{"type":"null","enum":[null],"title":"t"}},"required":["v"]}}`, false},
		{"items key", roots(reflect.TypeFor[nkItems]()),
			"reflector: nkItems.v: tag items.maxLength" + tail, true},
		{"additionalProperties key", roots(reflect.TypeFor[nkValuesDefault]()),
			"reflector: nkValuesDefault.v: tag additionalProperties.default" + tail, true},
		{"element keyword", roots(reflect.TypeFor[nkElemMinimum]()),
			"reflector: nkElemMinimum.v: tag items.minimum" + tail, true},
		{"element items key", roots(reflect.TypeFor[nkElemItems]()),
			"reflector: nkElemItems.v: tag items.items.maxLength" + tail, true},
		{"map value keyword", roots(reflect.TypeFor[nkValueMaximum]()),
			"reflector: nkValueMaximum.v: tag additionalProperties.maximum" + tail, true},
		{"array keyword, no element hint", roots(reflect.TypeFor[nkArrayMaxLength]()),
			"reflector: nkArrayMaxLength.v: tag maxLength does not apply to an array, the JSON type the field is written as", true},
		{"definition keyword", roots(reflect.TypeFor[nkKeptMinimum]()),
			"reflector: nkKeptMinimum.v: tag minimum" + tail, true},
		{"definition items key", roots(reflect.TypeFor[nkKeptItems]()),
			"reflector: nkKeptItems.v: tag items.default" + tail, true},
		{"enum bare null", roots(reflect.TypeFor[nkEnumBare]()),
			"reflector: nkEnumBare.v: tag enum value null is a bare null, not a list; write the values as a JSON array", true},
		{"pointer keyword", roots(reflect.TypeFor[nkPtrMaxLength]()),
			"reflector: nkPtrMaxLength.v: tag maxLength" + tail, true},
		{"double pointer element keyword", roots(reflect.TypeFor[nkPtrPtrElemMinimum]()),
			"reflector: nkPtrPtrElemMinimum.v: tag items.minimum" + tail, true},
	})
}

type (
	aehInts struct {
		V []int `json:"v" enum:"[1,2]"`
	}
	aehMap struct {
		V map[string]int `json:"v" enum:"[1,2]"`
	}
	aehMixed struct {
		V []int `json:"v" enum:"[1,\"x\"]"`
	}
	aehNested struct {
		V [][]int `json:"v" items.enum:"[1,2]"`
	}
	aehNullables struct {
		V []*int `json:"v" enum:"[1,null]"`
	}
)

// TestArrayEnumElementHint pins that a JSON-array enum on a container points
// at the element key when every listed value fits the element, and stays
// without the hint when one value does not.
func TestArrayEnumElementHint(t *testing.T) {
	const tail = ", the JSON type the field is written as"
	checkReaches(t, []reachCase{
		{"array of integers", roots(reflect.TypeFor[aehInts]()),
			"reflector: aehInts.v: tag enum value 1 is not an array" + tail + "; put the values on the elements with items.enum", true},
		{"map of integers", roots(reflect.TypeFor[aehMap]()),
			"reflector: aehMap.v: tag enum value 1 is not an object" + tail + "; put the values on the elements with additionalProperties.enum", true},
		{"a value the element refuses", roots(reflect.TypeFor[aehMixed]()),
			"reflector: aehMixed.v: tag enum value 1 is not an array" + tail, true},
		{"array of arrays", roots(reflect.TypeFor[aehNested]()),
			"reflector: aehNested.v: tag items.enum value 1 is not an array" + tail + "; put the values on the elements with items.items.enum", true},
		{"null on a nullable element", roots(reflect.TypeFor[aehNullables]()),
			"reflector: aehNullables.v: tag enum value 1 is not an array" + tail + "; put the values on the elements with items.enum", true},
	})
}

type (
	tpE   int
	tpN   int
	tpMax struct {
		V []**tpE `json:"v" items.maximum:"5"`
	}
	tpMapMax struct {
		V map[string]**tpE `json:"v" additionalProperties.maximum:"5"`
	}
	tpNamedMax struct {
		V []**tpN `json:"v" items.maximum:"5"`
	}
	tpEnumTag struct {
		V []**tpE `json:"v" items.enum:"1"`
	}
	tpBelow struct {
		V []**tpE `json:"v" items.maximum:"1"`
	}
	tpBare struct {
		V []**tpE `json:"v"`
	}
	tpText    int
	tpTextMax struct {
		V []**tpText `json:"v" items.maximum:"5"`
	}
	// tpArm's definition, arms beside Enum values, is refused, but the element
	// retried inline is its kind without either (see "Receivers").
	tpArm    int
	tpArmMax struct {
		V []**tpArm `json:"v" items.maximum:"5"`
	}
)

func (tpE) Enum() []any              { return []any{1, 2} }
func (tpText) Enum() []any           { return []any{"x"} }
func (tpArm) Enum() []any            { return []any{"a", "b"} }
func (tpArm) JSONSchemaOneOf() []any { return []any{"", 0} }

func (tpN) NamedEnum() ([]any, []string) { return []any{1, 2}, []string{"a", "b"} }

// TestTwoPointerElementKeepsEnum pins that an element retried inline behind
// two pointers keeps its type's Enum or NamedEnum values, null added, unless
// an enum tag replaces them. A tag the values contradict is written beside
// them, not refused; a value the kind refuses is the type's own error. A
// type with sub-schema arms keeps its kind without the values.
func TestTwoPointerElementKeepsEnum(t *testing.T) {
	prop := func(holder, node string) string {
		return `{"` + holder + `":{"type":"object","properties":{"v":` + node + `},"required":["v"]}}`
	}
	checkReaches(t, []reachCase{
		{"items maximum", roots(reflect.TypeFor[tpMax]()),
			prop("tpMax", `{"type":["array","null"],"items":{"type":["integer","null"],"enum":[1,2,null],"maximum":5,"format":"int64"}}`), false},
		{"additionalProperties maximum", roots(reflect.TypeFor[tpMapMax]()),
			prop("tpMapMax", `{"type":["object","null"],"additionalProperties":{"type":["integer","null"],"enum":[1,2,null],"maximum":5,"format":"int64"}}`), false},
		{"named values", roots(reflect.TypeFor[tpNamedMax]()),
			prop("tpNamedMax", `{"type":["array","null"],"items":{"type":["integer","null"],"enum":[1,2,null],"maximum":5,"format":"int64","x-enum-names":["a","b"]}}`), false},
		{"enum tag replaces the values", roots(reflect.TypeFor[tpEnumTag]()),
			prop("tpEnumTag", `{"type":["array","null"],"items":{"type":["integer","null"],"enum":[1,null],"format":"int64"}}`), false},
		{"a bound below a value", roots(reflect.TypeFor[tpBelow]()),
			prop("tpBelow", `{"type":["array","null"],"items":{"type":["integer","null"],"enum":[1,2,null],"maximum":1,"format":"int64"}}`), false},
		{"no tag keeps the reference", roots(reflect.TypeFor[tpBare]()),
			`{"tpBare":{"type":"object","properties":{"v":{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/tpE"},{"type":"null","enum":[null]}]}}},"required":["v"]},` +
				`"tpE":{"type":"integer","enum":[1,2],"format":"int64"}}`, false},
		{"arms and values give way to the kind", roots(reflect.TypeFor[tpArmMax]()),
			prop("tpArmMax", `{"type":["array","null"],"items":{"type":["integer","null"],"maximum":5,"format":"int64"}}`), false},
		{"a value the kind refuses", roots(reflect.TypeFor[tpTextMax]()),
			`reflector: tpText: reflector_test.tpText.Enum value "x" is not an integer, the JSON type the type is written as; return values of that type`, true},
	})
}

// thPT's pointer-only MarshalText gives its holders another form inside a map
// value, which walks the tagged embed there inline; without it the embed's own
// definition refuses the items tag.
type (
	thE       int
	thN       int
	thArm     int
	thOnlyArm int
	thPT      struct{ X int }

	thSlice struct {
		A []thE `json:"a" items.maximum:"5"`
		P thPT  `json:"p"`
	}
	thSliceOuter struct {
		thSlice `json:"in"`
	}
	thSliceRoot struct {
		M map[string]thSliceOuter `json:"m"`
		E thE                     `json:"e"`
	}

	thPtr struct {
		A []*thE `json:"a" items.maximum:"5"`
		P thPT   `json:"p"`
	}
	thPtrOuter struct {
		thPtr `json:"in"`
	}
	thPtrRoot struct {
		M map[string]thPtrOuter `json:"m"`
		E thE                   `json:"e"`
	}

	thMap struct {
		A map[string]thE `json:"a" additionalProperties.maximum:"5"`
		P thPT           `json:"p"`
	}
	thMapOuter struct {
		thMap `json:"in"`
	}
	thMapRoot struct {
		M map[string]thMapOuter `json:"m"`
		E thE                   `json:"e"`
	}

	thNamed struct {
		A []thN `json:"a" items.maximum:"5"`
		P thPT  `json:"p"`
	}
	thNamedOuter struct {
		thNamed `json:"in"`
	}
	thNamedRoot struct {
		M map[string]thNamedOuter `json:"m"`
		E thN                     `json:"e"`
	}

	thArms struct {
		A []thArm `json:"a" items.maximum:"5"`
		P thPT    `json:"p"`
	}
	thArmsOuter struct {
		thArms `json:"in"`
	}
	thArmsRoot struct {
		M map[string]thArmsOuter `json:"m"`
		E thArm                  `json:"e"`
	}

	thOnlyArms struct {
		A []thOnlyArm `json:"a" items.maximum:"5"`
		P thPT        `json:"p"`
	}
	thOnlyArmsOuter struct {
		thOnlyArms `json:"in"`
	}
	thOnlyArmsRoot struct {
		M map[string]thOnlyArmsOuter `json:"m"`
	}
	// thUsedArms is thOnlyArms with a field ahead of a that takes
	// thOnlyArm's reference.
	thUsedArms struct {
		E thOnlyArm   `json:"e"`
		A []thOnlyArm `json:"a" items.maximum:"5"`
		P thPT        `json:"p"`
	}
	thUsedArmsOuter struct {
		thUsedArms `json:"in"`
	}
	thUsedArmsRoot struct {
		M map[string]thUsedArmsOuter `json:"m"`
	}
)

func (thE) Enum() []any                    { return []any{1, 2} }
func (thN) NamedEnum() ([]any, []string)   { return []any{1, 2}, []string{"a", "b"} }
func (thArm) Enum() []any                  { return []any{1, 2} }
func (thArm) JSONSchemaOneOf() []any       { return []any{"", 0} }
func (thOnlyArm) JSONSchemaOneOf() []any   { return []any{"", 0} }
func (*thPT) MarshalText() ([]byte, error) { return []byte("p"), nil }

// TestHiddenEmbedElementKeepsEnum pins that an element retried inline inside a
// tagged unexported embed reached through a map value keeps its type's Enum or
// NamedEnum values, as behind two pointers; a type with sub-schema arms beside
// them is refused, and one with arms alone is its kind there, without them,
// while a field beside it keeps the arms' component.
func TestHiddenEmbedElementKeepsEnum(t *testing.T) {
	doc := func(root, elem, def, a string) string {
		return `{"` + elem + `":` + def + `,"` + root + `":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":` +
			`{"type":"object","properties":{"in":{"type":"object","properties":{"a":` + a +
			`,"p":{"type":"object","properties":{"X":{"type":"integer","format":"int64"}},"required":["X"]}},"required":["a","p"]}},"required":["in"]}},` +
			`"e":{"$ref":"#/components/schemas/` + elem + `"}},"required":["m","e"]}}`
	}
	const (
		thEDef = `{"type":"integer","enum":[1,2],"format":"int64"}`
		thNDef = `{"type":"integer","enum":[1,2],"format":"int64","x-enum-names":["a","b"]}`
	)
	checkReaches(t, []reachCase{
		{"slice", roots(reflect.TypeFor[thSliceRoot]()), doc("thSliceRoot", "thE", thEDef,
			`{"type":["array","null"],"items":{"type":"integer","enum":[1,2],"maximum":5,"format":"int64"}}`), false},
		{"slice of pointers", roots(reflect.TypeFor[thPtrRoot]()), doc("thPtrRoot", "thE", thEDef,
			`{"type":["array","null"],"items":{"type":["integer","null"],"enum":[1,2,null],"maximum":5,"format":"int64"}}`), false},
		{"map", roots(reflect.TypeFor[thMapRoot]()), doc("thMapRoot", "thE", thEDef,
			`{"type":["object","null"],"additionalProperties":{"type":"integer","enum":[1,2],"maximum":5,"format":"int64"}}`), false},
		{"named values", roots(reflect.TypeFor[thNamedRoot]()), doc("thNamedRoot", "thN", thNDef,
			`{"type":["array","null"],"items":{"type":"integer","enum":[1,2],"maximum":5,"format":"int64","x-enum-names":["a","b"]}}`), false},
		{"arms beside the values", roots(reflect.TypeFor[thArmsRoot]()),
			`reflector: thArm: keyword "enum" from reflector_test.thArm.Enum is not representable on oneOf; drop the method, or give the values and the arms types of their own and list both in JSONSchemaAllOf`, true},
		{"arms alone", roots(reflect.TypeFor[thOnlyArmsRoot]()),
			`{"thOnlyArmsRoot":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":` +
				`{"type":"object","properties":{"in":{"type":"object","properties":{"a":{"type":["array","null"],"items":{"type":"integer","maximum":5,"format":"int64"}}` +
				`,"p":{"type":"object","properties":{"X":{"type":"integer","format":"int64"}},"required":["X"]}},"required":["a","p"]}},"required":["in"]}}},"required":["m"]}}`, false},
		{"arms beside their reference", roots(reflect.TypeFor[thUsedArmsRoot]()),
			`{"thOnlyArm":{"oneOf":[{"type":"string"},{"type":"integer","format":"int64"}]},` +
				`"thUsedArmsRoot":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":` +
				`{"type":"object","properties":{"in":{"type":"object","properties":{"e":{"$ref":"#/components/schemas/thOnlyArm"},` +
				`"a":{"type":["array","null"],"items":{"type":"integer","maximum":5,"format":"int64"}}` +
				`,"p":{"type":"object","properties":{"X":{"type":"integer","format":"int64"}},"required":["X"]}},"required":["e","a","p"]}},"required":["in"]}}},"required":["m"]}}`, false},
	})
}
