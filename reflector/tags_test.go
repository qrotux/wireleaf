package reflector_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/swaggest/jsonschema-go"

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
	} {
		if got := walkJSON(t, nil, c.root); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.root, got, c.want)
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
	tdBadRequired struct {
		V int `json:"v" required:"maybe"`
	}
	tdBadExamples struct {
		V int `json:"v" examples:"1"`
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
)

// TestTagDialectErrors pins the engine's wording for a tag it cannot read:
// the whole message names the reflected root, and a value tag's names the
// path from it.
func TestTagDialectErrors(t *testing.T) {
	var junk []any
	examplesErr := json.Unmarshal([]byte("1"), &junk)
	var v any
	defaultErr := json.Unmarshal([]byte("x"), &v)
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[tdBadNumber](), `reflector: reflecting reflector_test.tdBadNumber: failed to parse float value x in tag minimum: strconv.ParseFloat: parsing "x": invalid syntax, failed to parse int value y in tag maxLength: strconv.ParseInt: parsing "y": invalid syntax`},
		{reflect.TypeFor[tdBadBool](), `reflector: reflecting reflector_test.tdBadBool: failed to parse bool value maybe in tag readOnly: strconv.ParseBool: parsing "maybe": invalid syntax`},
		{reflect.TypeFor[tdBadRequired](), `reflector: reflecting reflector_test.tdBadRequired: failed to parse bool value maybe in tag required: strconv.ParseBool: parsing "maybe": invalid syntax`},
		{reflect.TypeFor[tdBadExamples](), `reflector: reflecting reflector_test.tdBadExamples: failed to parse examples in field V: ` + examplesErr.Error()},
		{reflect.TypeFor[tdBadItems](), `reflector: reflecting reflector_test.tdBadItems: failed to parse float value x in tag items.minimum: strconv.ParseFloat: parsing "x": invalid syntax`},
		{reflect.TypeFor[tdDocConflict](), `reflector: reflecting reflector_test.tdDocConflict: reflector: v: doc and description tags disagree ("a" vs "b")`},
		{reflect.TypeFor[tdBlankBad](), `reflector: reflecting reflector_test.tdBlankBad: failed to parse bool value nope in tag additionalProperties: strconv.ParseBool: parsing "nope": invalid syntax`},
		{reflect.TypeFor[tdHolder](), `reflector: reflecting reflector_test.tdHolder: failed to parse float value x in tag minimum: strconv.ParseFloat: parsing "x": invalid syntax, failed to parse int value y in tag maxLength: strconv.ParseInt: parsing "y": invalid syntax`},
		{reflect.TypeFor[tdDefaultHolder](), `reflector: reflecting reflector_test.tdDefaultHolder: l.[].y.V: parsing default as JSON: ` + defaultErr.Error()},
	} {
		_, err := reflectWith(t, nil, c.root)
		if err == nil || err.Error() != c.want {
			t.Errorf("%v:\n got  %v\n want %s", c.root, err, c.want)
		}
	}
}

// TestTagDialectCoversEngineTags pins the dialect's scalar keys to the
// engine's: every scalar field of jsonschema.Schema, named by lower-casing
// its first letter, in field order, which orders the joined parse errors.
func TestTagDialectCoversEngineTags(t *testing.T) {
	scalar := map[reflect.Type]bool{}
	for _, v := range []any{"", new(string), int64(0), new(int64), float64(0), new(float64), false, new(bool)} {
		scalar[reflect.TypeOf(v)] = true
	}
	var want []string
	st := reflect.TypeFor[jsonschema.Schema]()
	for i := range st.NumField() {
		if f := st.Field(i); scalar[f.Type] {
			want = append(want, strings.ToLower(f.Name[:1])+f.Name[1:])
		}
	}
	if got := reflector.DialectKeys(); !slices.Equal(got, want) {
		t.Errorf("dialect keys:\n got  %v\n want %v", got, want)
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

// TestWalkerComponentTag pins the `component` tag on the walker to the
// engine's bytes and errors.
func TestWalkerComponentTag(t *testing.T) {
	for _, c := range []struct {
		holder any
		want   string
	}{
		{compScalar{}, `{"compScalar":{"type":"object","properties":{"s":{"$ref":"#/components/schemas/MessageState","description":"the state"},"o":{"$ref":"#/components/schemas/MessageState"}},"required":["s"]}}`},
		{compNullable{}, `{"compNullable":{"type":"object","properties":{"p":{"anyOf":[{"$ref":"#/components/schemas/MessageState"},{"type":"null"}]},"pd":{"anyOf":[{"$ref":"#/components/schemas/MessageState"},{"type":"null"}],"description":"d"}},"required":["p","pd"]}}`},
		{compSlice{}, `{"compSlice":{"type":"object","properties":{"l":{"type":"array","minItems":1,"items":{"$ref":"#/components/schemas/TagKind"}},"pl":{"type":["array","null"],"items":{"$ref":"#/components/schemas/TagKind"}},"a":{"type":"array","items":{"$ref":"#/components/schemas/TagKind"}}},"required":["l","pl","a"]}}`},
		{compElemNull{}, `{"compElemNull":{"type":"object","properties":{"lp":{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/TagKind"},{"type":"null"}]}}},"required":["lp"]}}`},
		{compMap{}, `{"compMap":{"type":"object","properties":{"m":{"type":"object","additionalProperties":{"$ref":"#/components/schemas/V"}},"mp":{"type":"object","additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/V"},{"type":"null"}]}}},"required":["m","mp"]}}`},
		{compRaw{}, `{"compRaw":{"type":"object","properties":{"r":{"$ref":"#/components/schemas/DecisionInput"},"pr":{"anyOf":[{"$ref":"#/components/schemas/DecisionInput"},{"type":"null"}]}},"required":["r","pr"]}}`},
		{compPromoted{}, `{"compPromoted":{"type":"object","properties":{"a":{"type":"string"},"e":{"$ref":"#/components/schemas/EK"},"z":{"type":"string"}},"required":["a","e","z"]}}`},
		{compTypeless{}, `{"compTypeless":{"type":"object","properties":{"r":{"type":"array","items":{"$ref":"#/components/schemas/Raw"}},"a":{"type":"array","items":{"$ref":"#/components/schemas/Raw"}},"m":{"type":"object","additionalProperties":{"$ref":"#/components/schemas/Raw"}}},"required":["r","a","m"]}}`},
		// A ref tag replaces a typeless value and keeps its annotations, in
		// either tag order.
		{refAnyFirst{}, `{"refAnyFirst":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/X","description":"d"}},"required":["f"]}}`},
		{refAnyLast{}, `{"refAnyLast":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/X","description":"d"}},"required":["f"]}}`},
		{compAnnotated{}, `{"compAnnotated":{"type":"object","properties":{"s":{"$ref":"#/components/schemas/X","description":"d","title":"t","default":"z","readOnly":true,"deprecated":true},"w":{"$ref":"#/components/schemas/X","examples":["a","b"],"writeOnly":true},"l":{"type":"array","items":{"$ref":"#/components/schemas/X","description":"e"}},"lp":{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/X"},{"type":"null"}],"description":"e"}},"p":{"anyOf":[{"$ref":"#/components/schemas/X"},{"type":"null"}],"description":"d"}},"required":["s","w","l","lp","p"]}}`},
	} {
		if got := walkJSON(t, nil, reflect.TypeOf(c.holder)); got != c.want {
			t.Errorf("%T:\n got  %s\n want %s", c.holder, got, c.want)
		}
	}

	// The embed option's map is no target: the engine does not know it, so
	// the tag replaces the whole struct.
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
		{badName, "reflector: reflecting " + badName.String() + `: reflector: f: component tag "a b" is not a component name (want ^[A-Za-z0-9._-]+$)`},
	} {
		_, err := reflectWith(t, nil, c.root)
		if err == nil || err.Error() != c.want {
			t.Errorf("%v:\n got  %v\n want %s", c.root, err, c.want)
		}
	}
}
