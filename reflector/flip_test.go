package reflector_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/internal/corpus"
	"github.com/qrotux/wireleaf/reflector"
)

type (
	// fcLevelS writes text through a value MarshalText and lists strings, which
	// the string it is written as admits.
	fcLevelS       int
	fcLevelSHolder struct {
		L fcLevelS `json:"l"`
	}
	// fcLevelI lists the integers of its kind instead.
	fcLevelI       int
	fcLevelIHolder struct {
		L fcLevelI `json:"l"`
	}
	fcLevelIDeep struct {
		L **fcLevelI `json:"l"`
	}
	// fcLvp has a pointer MarshalText only, so a map value is written as its
	// kind.
	fcLvp    int
	fcLvpMap struct {
		M map[string]fcLvp `json:"m" additionalProperties.enum:"1,2"`
	}
	// fcVTEnum is a struct written as text whose Enum lists objects, which
	// the string it is written as does not admit.
	fcVTEnum struct {
		N int `json:"n"`
	}
	fcVTEnumField struct {
		V fcVTEnum `json:"v"`
	}
	// fcLvList is a named collection written as text: its items tag reaches
	// no shared definition.
	fcLvList      []int
	fcLvListItems struct {
		V fcLvList `json:"v" items.minimum:"1"`
	}
	fcBytesEnum struct {
		V []corpus.MyByte `json:"v" enum:"1,2"`
	}
	fcDefaultLevel struct {
		V corpus.Level `json:"v" default:"x"`
	}
	fcMinLengthLevel struct {
		V corpus.Level `json:"v" minLength:"1"`
	}
	// fcLevelWords lists the strings a Level is written as, as a comma list
	// and as JSON.
	fcLevelWords struct {
		V corpus.Level `json:"v" enum:"low,high"`
	}
	// Quoted scalars stay as written on the string the field is written as.
	fcQuotedDefault struct {
		V corpus.Level `json:"v" default:"\"x\""`
	}
	fcQuotedConst struct {
		V corpus.Level `json:"v" const:"\"x\""`
	}
	fcQuotedExample struct {
		V corpus.Level `json:"v" example:"\"x\""`
	}
	// Values the string the field is written as takes as written.
	fcConstLevel struct {
		V corpus.Level `json:"v" const:"x"`
	}
	fcExampleLevel struct {
		V corpus.Level `json:"v" example:"x"`
	}
	fcExamplesLevel struct {
		V corpus.Level `json:"v" examples:"x"`
	}
	fcItemsWords struct {
		V []corpus.Level `json:"v" items.enum:"low,high"`
	}
	fcLevelWordsJSON struct {
		V corpus.Level `json:"v" enum:"[\"low\",\"high\"]"`
	}
)

func (fcLevelS) MarshalText() ([]byte, error) { return []byte("s"), nil }
func (fcLevelS) Enum() []any                  { return []any{"a", "b"} }
func (fcLevelI) MarshalText() ([]byte, error) { return []byte("i"), nil }
func (fcLevelI) Enum() []any                  { return []any{"a", 0} }
func (*fcLvp) MarshalText() ([]byte, error)   { return []byte("p"), nil }
func (fcVTEnum) MarshalText() ([]byte, error) { return []byte("v"), nil }
func (fcVTEnum) Enum() []any                  { return []any{map[string]any{"n": 1}} }
func (fcLvList) MarshalText() ([]byte, error) { return []byte("l"), nil }

// flipErrors are the tag-matrix cases whose tag does not apply to the JSON
// type the node is written as, or holds a value of another type.
var flipErrors = map[string]string{
	"Flip_bytes_examples_Blob":    "reflector: Flip_bytes_examples_Blob.v: tag examples value [1,2] is not a string, the JSON type the field is written as",
	"Flip_bytes_examples_MyBytes": "reflector: Flip_bytes_examples_MyBytes.v: tag examples value [1,2] is not a string, the JSON type the field is written as",
	// Blob is a shared definition, which the items tag reaches first.
	"Flip_bytes_itemsMinimum_Blob":          "reflector: Flip_bytes_itemsMinimum_Blob.v: tag items.minimum would constrain the shared definition Blob; put the constraint on Blob itself",
	"Flip_bytes_itemsMinimum_MyBytes":       "reflector: Flip_bytes_itemsMinimum_MyBytes.v: tag items.minimum does not apply to a string, the JSON type the field is written as",
	"Flip_bytes_maxItems_Blob":              "reflector: Flip_bytes_maxItems_Blob.v: tag maxItems does not apply to a string, the JSON type the field is written as",
	"Flip_bytes_maxItems_MyBytes":           "reflector: Flip_bytes_maxItems_MyBytes.v: tag maxItems does not apply to a string, the JSON type the field is written as",
	"Flip_bytes_minItems_Blob":              "reflector: Flip_bytes_minItems_Blob.v: tag minItems does not apply to a string, the JSON type the field is written as",
	"Flip_bytes_minItems_MyBytes":           "reflector: Flip_bytes_minItems_MyBytes.v: tag minItems does not apply to a string, the JSON type the field is written as",
	"Flip_bytes_uniqueItems_Blob":           "reflector: Flip_bytes_uniqueItems_Blob.v: tag uniqueItems does not apply to a string, the JSON type the field is written as",
	"Flip_bytes_uniqueItems_MyBytes":        "reflector: Flip_bytes_uniqueItems_MyBytes.v: tag uniqueItems does not apply to a string, the JSON type the field is written as",
	"Flip_mapvalue_aEnum_PTUMap":            "reflector: Flip_mapvalue_aEnum_PTUMap.v.additionalProperties: enum on an array or object lists values of another JSON type; put the enum on its elements with items.enum or additionalProperties.enum",
	"Flip_mapvalue_aFormat_BigIntMap":       "reflector: Flip_mapvalue_aFormat_BigIntMap.v: tag additionalProperties.format does not apply to an object, the JSON type the field is written as",
	"Flip_mapvalue_aFormat_PTUMap":          "reflector: Flip_mapvalue_aFormat_PTUMap.v: tag additionalProperties.format does not apply to an object, the JSON type the field is written as",
	"Flip_mapvalue_aMaxLength_BigIntMap":    "reflector: Flip_mapvalue_aMaxLength_BigIntMap.v: tag additionalProperties.maxLength does not apply to an object, the JSON type the field is written as",
	"Flip_mapvalue_aMaxLength_PTUMap":       "reflector: Flip_mapvalue_aMaxLength_PTUMap.v: tag additionalProperties.maxLength does not apply to an object, the JSON type the field is written as",
	"Flip_mapvalue_aMaxProperties_MixedMap": "reflector: Flip_mapvalue_aMaxProperties_MixedMap.v: tag additionalProperties.maxProperties does not apply to a string, the JSON type the field is written as",
	"Flip_mapvalue_aMinLength_BigIntMap":    "reflector: Flip_mapvalue_aMinLength_BigIntMap.v: tag additionalProperties.minLength does not apply to an object, the JSON type the field is written as",
	"Flip_mapvalue_aMinLength_PTUMap":       "reflector: Flip_mapvalue_aMinLength_PTUMap.v: tag additionalProperties.minLength does not apply to an object, the JSON type the field is written as",
	"Flip_mapvalue_aMinProperties_MixedMap": "reflector: Flip_mapvalue_aMinProperties_MixedMap.v: tag additionalProperties.minProperties does not apply to a string, the JSON type the field is written as",
	"Flip_mapvalue_aPattern_BigIntMap":      "reflector: Flip_mapvalue_aPattern_BigIntMap.v: tag additionalProperties.pattern does not apply to an object, the JSON type the field is written as",
	"Flip_mapvalue_aPattern_PTUMap":         "reflector: Flip_mapvalue_aPattern_PTUMap.v: tag additionalProperties.pattern does not apply to an object, the JSON type the field is written as",
	"Flip_mapvalue_aaMinimum_MixedMap":      "reflector: Flip_mapvalue_aaMinimum_MixedMap.v: tag additionalProperties.additionalProperties.minimum does not apply to a string, the JSON type the field is written as",
	"Flip_number_const_Number":              "reflector: reflecting corpus.Flip_number_const_Number: parsing const as JSON: invalid character 'a' looking for beginning of value",
	"Flip_number_default_Number":            "reflector: reflecting corpus.Flip_number_default_Number: V: parsing default as JSON: invalid character 'a' looking for beginning of value",
	"Flip_number_example_Number":            "reflector: reflecting corpus.Flip_number_example_Number: V: parsing example as JSON: invalid character 'a' looking for beginning of value",
	"Flip_number_examples_Number":           "reflector: Flip_number_examples_Number.v: tag examples value \"a\" is not a number, the JSON type the field is written as",
	"Flip_number_maxLength_Number":          "reflector: Flip_number_maxLength_Number.v: tag maxLength does not apply to a number, the JSON type the field is written as",
	"Flip_number_minLength_Number":          "reflector: Flip_number_minLength_Number.v: tag minLength does not apply to a number, the JSON type the field is written as",
	"Flip_number_pattern_Number":            "reflector: Flip_number_pattern_Number.v: tag pattern does not apply to a number, the JSON type the field is written as",
	"Flip_text_aMinimum_VT":                 "reflector: Flip_text_aMinimum_VT.v: tag additionalProperties.minimum does not apply to a string, the JSON type the field is written as",
	"Flip_text_examples_Level":              "reflector: Flip_text_examples_Level.v: tag examples value 1 is not a string, the JSON type the field is written as",
	"Flip_text_examples_VT":                 "reflector: Flip_text_examples_VT.v: tag examples value {\"N\":1} is not a string, the JSON type the field is written as",
	"Flip_text_exclusiveMaximum_Level":      "reflector: Flip_text_exclusiveMaximum_Level.v: tag exclusiveMaximum does not apply to a string, the JSON type the field is written as",
	"Flip_text_exclusiveMinimum_Level":      "reflector: Flip_text_exclusiveMinimum_Level.v: tag exclusiveMinimum does not apply to a string, the JSON type the field is written as",
	"Flip_text_maxProperties_VT":            "reflector: Flip_text_maxProperties_VT.v: tag maxProperties does not apply to a string, the JSON type the field is written as",
	"Flip_text_maximum_Level":               "reflector: Flip_text_maximum_Level.v: tag maximum does not apply to a string, the JSON type the field is written as",
	"Flip_text_minProperties_VT":            "reflector: Flip_text_minProperties_VT.v: tag minProperties does not apply to a string, the JSON type the field is written as",
	"Flip_text_minimum_Level":               "reflector: Flip_text_minimum_Level.v: tag minimum does not apply to a string, the JSON type the field is written as",
	"Flip_text_multipleOf_Level":            "reflector: Flip_text_multipleOf_Level.v: tag multipleOf does not apply to a string, the JSON type the field is written as",
}

// flipKept are the tag-matrix cases whose tag the written node takes, an
// annotation included, or that no node reads.
var flipKept = map[string]string{
	"Flip_bytes_const_Blob":             `{"Blob":{"type":"string","contentEncoding":"base64"},"Flip_bytes_const_Blob":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/Blob","const":"[1,2]"},{"type":"null"}]}},"required":["v"]}}`,
	"Flip_bytes_const_MyBytes":          `{"Flip_bytes_const_MyBytes":{"type":"object","properties":{"v":{"type":["string","null"],"const":"[1,2]","contentEncoding":"base64"}},"required":["v"]}}`,
	"Flip_bytes_default_Blob":           `{"Blob":{"type":"string","contentEncoding":"base64"},"Flip_bytes_default_Blob":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/Blob"},{"type":"null"}],"default":"[1,2]"}},"required":["v"]}}`,
	"Flip_bytes_default_MyBytes":        `{"Flip_bytes_default_MyBytes":{"type":"object","properties":{"v":{"type":["string","null"],"contentEncoding":"base64","default":"[1,2]"}},"required":["v"]}}`,
	"Flip_bytes_enum_Blob":              `{"Blob":{"type":"string","contentEncoding":"base64"},"Flip_bytes_enum_Blob":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/Blob"},{"type":"null"}]}},"required":["v"]}}`,
	"Flip_bytes_enum_MyBytes":           `{"Flip_bytes_enum_MyBytes":{"type":"object","properties":{"v":{"type":["string","null"],"enum":[[1,2],null],"contentEncoding":"base64"}},"required":["v"]}}`,
	"Flip_bytes_example_Blob":           `{"Blob":{"type":"string","contentEncoding":"base64"},"Flip_bytes_example_Blob":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/Blob"},{"type":"null"}],"examples":["[1,2]"]}},"required":["v"]}}`,
	"Flip_bytes_example_MyBytes":        `{"Flip_bytes_example_MyBytes":{"type":"object","properties":{"v":{"type":["string","null"],"contentEncoding":"base64","examples":["[1,2]"]}},"required":["v"]}}`,
	"Flip_bytes_none_Blob":              `{"Blob":{"type":"string","contentEncoding":"base64"},"Flip_bytes_none_Blob":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/Blob"},{"type":"null"}]}},"required":["v"]}}`,
	"Flip_bytes_none_MyBytes":           `{"Flip_bytes_none_MyBytes":{"type":"object","properties":{"v":{"type":["string","null"],"contentEncoding":"base64"}},"required":["v"]}}`,
	"Flip_bytes_title_Blob":             `{"Blob":{"type":"string","contentEncoding":"base64"},"Flip_bytes_title_Blob":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/Blob"},{"type":"null"}],"title":"T"}},"required":["v"]}}`,
	"Flip_bytes_title_MyBytes":          `{"Flip_bytes_title_MyBytes":{"type":"object","properties":{"v":{"type":["string","null"],"contentEncoding":"base64","title":"T"}},"required":["v"]}}`,
	"Flip_mapvalue_aConst_BigIntMap":    `{"Flip_mapvalue_aConst_BigIntMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object"}}},"required":["v"]}}`,
	"Flip_mapvalue_aConst_MixedMap":     `{"Flip_mapvalue_aConst_MixedMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"string"}}},"required":["v"]}}`,
	"Flip_mapvalue_aConst_PTUMap":       `{"Flip_mapvalue_aConst_PTUMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"N":{"type":"integer","format":"int64"}},"required":["N"]}}},"required":["v"]}}`,
	"Flip_mapvalue_aDefault_BigIntMap":  `{"Flip_mapvalue_aDefault_BigIntMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object"}}},"required":["v"]}}`,
	"Flip_mapvalue_aDefault_MixedMap":   `{"Flip_mapvalue_aDefault_MixedMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"string"}}},"required":["v"]}}`,
	"Flip_mapvalue_aDefault_PTUMap":     `{"Flip_mapvalue_aDefault_PTUMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"N":{"type":"integer","format":"int64"}},"required":["N"]}}},"required":["v"]}}`,
	"Flip_mapvalue_aEnum_BigIntMap":     `{"Flip_mapvalue_aEnum_BigIntMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object","enum":["a","b"]}}},"required":["v"]}}`,
	"Flip_mapvalue_aEnum_MixedMap":      `{"Flip_mapvalue_aEnum_MixedMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"string","enum":[{"N":1}]}}},"required":["v"]}}`,
	"Flip_mapvalue_aExample_BigIntMap":  `{"Flip_mapvalue_aExample_BigIntMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object"}}},"required":["v"]}}`,
	"Flip_mapvalue_aExample_MixedMap":   `{"Flip_mapvalue_aExample_MixedMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"string"}}},"required":["v"]}}`,
	"Flip_mapvalue_aExample_PTUMap":     `{"Flip_mapvalue_aExample_PTUMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"N":{"type":"integer","format":"int64"}},"required":["N"]}}},"required":["v"]}}`,
	"Flip_mapvalue_aExamples_BigIntMap": `{"Flip_mapvalue_aExamples_BigIntMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object"}}},"required":["v"]}}`,
	"Flip_mapvalue_aExamples_MixedMap":  `{"Flip_mapvalue_aExamples_MixedMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"string"}}},"required":["v"]}}`,
	"Flip_mapvalue_aExamples_PTUMap":    `{"Flip_mapvalue_aExamples_PTUMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"N":{"type":"integer","format":"int64"}},"required":["N"]}}},"required":["v"]}}`,
	"Flip_mapvalue_aTitle_BigIntMap":    `{"Flip_mapvalue_aTitle_BigIntMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object","title":"T"}}},"required":["v"]}}`,
	"Flip_mapvalue_aTitle_MixedMap":     `{"Flip_mapvalue_aTitle_MixedMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"string","title":"T"}}},"required":["v"]}}`,
	"Flip_mapvalue_aTitle_PTUMap":       `{"Flip_mapvalue_aTitle_PTUMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"N":{"type":"integer","format":"int64"}},"required":["N"],"title":"T"}}},"required":["v"]}}`,
	"Flip_mapvalue_none_BigIntMap":      `{"Flip_mapvalue_none_BigIntMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object"}}},"required":["v"]}}`,
	"Flip_mapvalue_none_MixedMap":       `{"Flip_mapvalue_none_MixedMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"string"}}},"required":["v"]}}`,
	"Flip_mapvalue_none_PTUMap":         `{"Flip_mapvalue_none_PTUMap":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"N":{"type":"integer","format":"int64"}},"required":["N"]}}},"required":["v"]}}`,
	"Flip_number_enum_Number":           `{"Flip_number_enum_Number":{"type":"object","properties":{"v":{"type":"number","enum":["a","b"]}},"required":["v"]}}`,
	"Flip_number_format_Number":         `{"Flip_number_format_Number":{"type":"object","properties":{"v":{"type":"number","format":"email"}},"required":["v"]}}`,
	"Flip_number_none_Number":           `{"Flip_number_none_Number":{"type":"object","properties":{"v":{"type":"number"}},"required":["v"]}}`,
	"Flip_number_title_Number":          `{"Flip_number_title_Number":{"type":"object","properties":{"v":{"type":"number","title":"T"}},"required":["v"]}}`,
	"Flip_text_const_Level":             `{"Flip_text_const_Level":{"type":"object","properties":{"v":{"type":"string","const":"1"}},"required":["v"]}}`,
	"Flip_text_const_VT":                `{"Flip_text_const_VT":{"type":"object","properties":{"v":{"type":"string","const":"{\"N\":1}"}},"required":["v"]}}`,
	"Flip_text_default_Level":           `{"Flip_text_default_Level":{"type":"object","properties":{"v":{"type":"string","default":"1"}},"required":["v"]}}`,
	"Flip_text_default_VT":              `{"Flip_text_default_VT":{"type":"object","properties":{"v":{"type":"string","default":"{\"N\":1}"}},"required":["v"]}}`,
	"Flip_text_enum_Level":              `{"Flip_text_enum_Level":{"type":"object","properties":{"v":{"type":"string","enum":[1,2]}},"required":["v"]}}`,
	"Flip_text_enum_VT":                 `{"Flip_text_enum_VT":{"type":"object","properties":{"v":{"type":"string","enum":[{"N":1}]}},"required":["v"]}}`,
	"Flip_text_example_Level":           `{"Flip_text_example_Level":{"type":"object","properties":{"v":{"type":"string","examples":["1"]}},"required":["v"]}}`,
	"Flip_text_example_VT":              `{"Flip_text_example_VT":{"type":"object","properties":{"v":{"type":"string","examples":["{\"N\":1}"]}},"required":["v"]}}`,
	"Flip_text_none_Level":              `{"Flip_text_none_Level":{"type":"object","properties":{"v":{"type":"string"}},"required":["v"]}}`,
	"Flip_text_none_VT":                 `{"Flip_text_none_VT":{"type":"object","properties":{"v":{"type":"string"}},"required":["v"]}}`,
	"Flip_text_title_Level":             `{"Flip_text_title_Level":{"type":"object","properties":{"v":{"type":"string","title":"T"}},"required":["v"]}}`,
	"Flip_text_title_VT":                `{"Flip_text_title_VT":{"type":"object","properties":{"v":{"type":"string","title":"T"}},"required":["v"]}}`,
}

// TestFlipClassTags pins every flip class with each tag the tag matrix puts
// on it: a tag is judged by the JSON type the field is written as, never by
// the type its Go kind suggests.
func TestFlipClassTags(t *testing.T) {
	seen := 0
	for _, c := range corpus.TagMatrix {
		if !strings.HasPrefix(c.Name, "Flip_") {
			continue
		}
		seen++
		want, isErr := flipErrors[c.Name]
		if !isErr {
			var ok bool
			if want, ok = flipKept[c.Name]; !ok {
				t.Errorf("%s: no expectation", c.Name)
				continue
			}
		}
		acks := map[reflect.Type]bool{}
		for _, m := range c.Marshalers() {
			acks[m] = true
		}
		out, err := reflectWith(t, &reflector.Reflector{Marshalers: acks}, c.T)
		switch {
		case isErr && (err == nil || err.Error() != want):
			t.Errorf("%s: error %v\n want %s", c.Name, err, want)
		case !isErr && err != nil:
			t.Errorf("%s: %v", c.Name, err)
		case !isErr:
			b, err := json.Marshal(out)
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != want {
				t.Errorf("%s:\n got  %s\n want %s", c.Name, b, want)
			}
		}
	}
	if seen != len(flipErrors)+len(flipKept) {
		t.Errorf("%d Flip_ cases in the tag matrix, %d expectations", seen, len(flipErrors)+len(flipKept))
	}

	checkReaches(t, []reachCase{
		// A type's own Enum is checked by value against the type it is
		// written as.
		{"kind-typed enum", roots(reflect.TypeFor[corpus.EnumOldLevel]()),
			"reflector: LevelEnum: corpus.LevelEnum.Enum value 1 is not a string, the JSON type the type is written as; return values of that type", true},
		{"array-typed enum of a byte slice", roots(reflect.TypeFor[corpus.EnumOldBlob]()),
			"reflector: BlobEnum: corpus.BlobEnum.Enum value [1,2] is not a string, the JSON type the type is written as; return values of that type", true},
		{"kind-typed enum of a map value", roots(reflect.TypeFor[corpus.EnumOldMixedMap]()),
			"reflector: EnumOldMixedMap.m.additionalProperties: corpus.MixedInt.Enum value 1 is not a string, the JSON type the type is written as; return values of that type", true},
		{"foreign enum without a codec", roots(reflect.TypeFor[corpus.EnumStringCode]()),
			`reflector: CodeEnum: corpus.CodeEnum.Enum value "a" is not an integer, the JSON type the type is written as; return values of that type`, true},
		{"enum values of several types", roots(reflect.TypeFor[corpus.EnumSplitTone]()),
			"reflector: ToneEnum: corpus.ToneEnum.Enum values are of several JSON types (a string, an integer); a type with MarshalJSON takes its JSON type from its Enum values only when they share one", true},
		{"mixed enum values", roots(reflect.TypeFor[fcLevelIHolder]()),
			"reflector: fcLevelI: reflector_test.fcLevelI.Enum value 0 is not a string, the JSON type the type is written as; return values of that type", true},
		{"kind-typed enum behind two pointers", roots(reflect.TypeFor[fcLevelIDeep]()),
			"reflector: fcLevelI: reflector_test.fcLevelI.Enum value 0 is not a string, the JSON type the type is written as; return values of that type", true},
		{"string enum", roots(reflect.TypeFor[fcLevelSHolder]()),
			`{"fcLevelS":{"type":"string","enum":["a","b"]},` +
				`"fcLevelSHolder":{"type":"object","properties":{"l":{"$ref":"#/components/schemas/fcLevelS"}},"required":["l"]}}`, false},
		// A struct root is written as a string too.
		{"struct root enum", roots(reflect.TypeFor[fcVTEnum]()),
			`reflector: fcVTEnum: reflector_test.fcVTEnum.Enum value {"n":1} is not a string, the JSON type the type is written as; return values of that type`, true},
		{"struct field enum", roots(reflect.TypeFor[fcVTEnumField]()),
			`reflector: fcVTEnum: reflector_test.fcVTEnum.Enum value {"n":1} is not a string, the JSON type the type is written as; return values of that type`, true},
		{"struct root and field enum", roots(reflect.TypeFor[fcVTEnum](), reflect.TypeFor[fcVTEnumField]()),
			`reflector: fcVTEnum: reflector_test.fcVTEnum.Enum value {"n":1} is not a string, the JSON type the type is written as; return values of that type`, true},
		// A pointer-only MarshalText leaves a map value its kind, which the
		// tag applies to.
		{"pointer text map value", roots(reflect.TypeFor[fcLvpMap]()),
			`{"fcLvpMap":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"type":"integer","enum":[1,2],"format":"int64"}}},"required":["m"]}}`, false},
		// A string has no items for an items tag to reach.
		{"items tag on a named collection written as text", roots(reflect.TypeFor[fcLvListItems]()),
			"reflector: fcLvListItems.v: tag items.minimum does not apply to a string, the JSON type the field is written as", true},
		{"quoted default", roots(reflect.TypeFor[fcQuotedDefault]()),
			`{"fcQuotedDefault":{"type":"object","properties":{"v":{"type":"string","default":"\"x\""}},"required":["v"]}}`, false},
		{"quoted const", roots(reflect.TypeFor[fcQuotedConst]()),
			`{"fcQuotedConst":{"type":"object","properties":{"v":{"type":"string","const":"\"x\""}},"required":["v"]}}`, false},
		{"quoted example", roots(reflect.TypeFor[fcQuotedExample]()),
			`{"fcQuotedExample":{"type":"object","properties":{"v":{"type":"string","examples":["\"x\""]}},"required":["v"]}}`, false},
		{"const of the new type", roots(reflect.TypeFor[fcConstLevel]()),
			`{"fcConstLevel":{"type":"object","properties":{"v":{"type":"string","const":"x"}},"required":["v"]}}`, false},
		{"example of the new type", roots(reflect.TypeFor[fcExampleLevel]()),
			`{"fcExampleLevel":{"type":"object","properties":{"v":{"type":"string","examples":["x"]}},"required":["v"]}}`, false},
		{"element enum of the new type", roots(reflect.TypeFor[fcItemsWords]()),
			`{"fcItemsWords":{"type":"object","properties":{"v":{"type":["array","null"],"items":{"type":"string"}}},"required":["v"]}}`, false},
		// Examples that are no JSON list are the dialect's error.
		{"examples that do not parse", roots(reflect.TypeFor[fcExamplesLevel]()),
			"reflector: reflecting reflector_test.fcExamplesLevel: failed to parse examples in field V: invalid character 'x' looking for beginning of value", true},
		{"enum on a byte slice", roots(reflect.TypeFor[fcBytesEnum]()),
			`{"fcBytesEnum":{"type":"object","properties":{"v":{"type":["string","null"],"enum":["1","2",null],"contentEncoding":"base64"}},"required":["v"]}}`, false},
		{"default of the new type", roots(reflect.TypeFor[fcDefaultLevel]()),
			`{"fcDefaultLevel":{"type":"object","properties":{"v":{"type":"string","default":"x"}},"required":["v"]}}`, false},
		// An enum comma list is read by the Go kind, which drops the words an
		// integer kind does not parse; a JSON list is taken as written.
		{"enum of the new type", roots(reflect.TypeFor[fcLevelWords]()),
			`{"fcLevelWords":{"type":"object","properties":{"v":{"type":"string"}},"required":["v"]}}`, false},
		{"enum of the new type as JSON", roots(reflect.TypeFor[fcLevelWordsJSON]()),
			`{"fcLevelWordsJSON":{"type":"object","properties":{"v":{"type":"string","enum":["low","high"]}},"required":["v"]}}`, false},
		// A string keyword constrains the string the field is written as.
		{"string keyword moves", roots(reflect.TypeFor[fcMinLengthLevel]()),
			`{"fcMinLengthLevel":{"type":"object","properties":{"v":{"type":"string","minLength":1}},"required":["v"]}}`, false},
	})
}

type (
	// efColor is an int whose value MarshalJSON writes the strings its Enum
	// lists, which the integer of its kind does not admit.
	efColor       int
	efColorHolder struct {
		V efColor            `json:"v"`
		P *efColor           `json:"p"`
		D **efColor          `json:"d"`
		S []efColor          `json:"s"`
		A [2]efColor         `json:"a"`
		M map[string]efColor `json:"m"`
	}
	// efEnumer is the shape enumer generates with -json -text.
	efEnumer       int
	efEnumerHolder struct {
		V efEnumer `json:"v"`
	}
	efNamedColor       int
	efNamedColorHolder struct {
		V efNamedColor `json:"v"`
	}
	efUColor     uint
	efUColorDeep struct {
		V efUColor   `json:"v"`
		D **efUColor `json:"d"`
	}
	efCode       string
	efCodeHolder struct {
		V efCode `json:"v"`
	}
	efRatio       int
	efRatioHolder struct {
		V efRatio `json:"v"`
	}
	efFlag       int
	efFlagHolder struct {
		V efFlag `json:"v"`
	}
	efNColor       int
	efNColorHolder struct {
		V efNColor `json:"v"`
	}
	// efOk lists values its kind admits, so its node keeps the kind.
	efOk       int
	efOkHolder struct {
		V efOk `json:"v"`
	}
	efPanicColor       int
	efPanicColorHolder struct {
		V efPanicColor `json:"v"`
	}
	efPanicColorDeep struct {
		D **efPanicColor `json:"d"`
	}
)

func (efColor) MarshalJSON() ([]byte, error)      { return []byte(`"red"`), nil }
func (efColor) Enum() []any                       { return []any{"red", "green"} }
func (efEnumer) MarshalJSON() ([]byte, error)     { return []byte(`"red"`), nil }
func (efEnumer) MarshalText() ([]byte, error)     { return []byte("red"), nil }
func (*efEnumer) UnmarshalText([]byte) error      { return nil }
func (*efEnumer) UnmarshalJSON([]byte) error      { return nil }
func (efEnumer) Enum() []any                      { return []any{"red", "green"} }
func (efNamedColor) MarshalJSON() ([]byte, error) { return []byte(`"red"`), nil }
func (efNamedColor) NamedEnum() ([]any, []string) {
	return []any{"red", "green"}, []string{"Red", "Green"}
}
func (efUColor) MarshalJSON() ([]byte, error)     { return []byte(`"red"`), nil }
func (efUColor) Enum() []any                      { return []any{"red", "green"} }
func (efCode) MarshalJSON() ([]byte, error)       { return []byte(`1`), nil }
func (efCode) Enum() []any                        { return []any{1, 2} }
func (efRatio) MarshalJSON() ([]byte, error)      { return []byte(`0.5`), nil }
func (efRatio) Enum() []any                       { return []any{0.5, 1.5} }
func (efFlag) MarshalJSON() ([]byte, error)       { return []byte(`true`), nil }
func (efFlag) Enum() []any                        { return []any{true, false} }
func (efNColor) MarshalJSON() ([]byte, error)     { return []byte(`"red"`), nil }
func (efNColor) Enum() []any                      { return []any{"red", "green", nil} }
func (efOk) MarshalJSON() ([]byte, error)         { return []byte(`1`), nil }
func (efOk) Enum() []any                          { return []any{1, 2} }
func (efPanicColor) MarshalJSON() ([]byte, error) { return []byte(`"red"`), nil }
func (efPanicColor) Enum() []any                  { panic("no colors") }

// TestEnumFlip pins a scalar whose visible MarshalJSON writes the one JSON
// type its Enum values share: the node takes that type, at every reach and as
// a root, and drops what the kind's node carries, such as a uint's minimum.
func TestEnumFlip(t *testing.T) {
	const colorDef = `"efColor":{"type":"string","enum":["red","green"]}`
	const colorRef = `{"$ref":"#/components/schemas/efColor"}`
	const colorNull = `{"anyOf":[{"$ref":"#/components/schemas/efColor"},{"type":"null"}]}`
	holder := func(name, def string) string {
		return `"` + name + `":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/` + def + `"}},"required":["v"]}`
	}
	checkReaches(t, []reachCase{
		{"every reach", roots(reflect.TypeFor[efColorHolder]()),
			`{` + colorDef + `,"efColorHolder":{"type":"object","properties":{` +
				`"v":` + colorRef + `,"p":` + colorNull + `,"d":` + colorNull + `,` +
				`"s":{"type":["array","null"],"items":` + colorRef + `},` +
				`"a":{"type":"array","items":` + colorRef + `},` +
				`"m":{"type":["object","null"],"additionalProperties":` + colorRef + `}},` +
				`"required":["v","p","d","s","a","m"]}}`, false},
		{"enumer shape", roots(reflect.TypeFor[efEnumerHolder]()),
			`{"efEnumer":{"type":"string","enum":["red","green"]},` +
				holder("efEnumerHolder", "efEnumer") + `}`, false},
		{"named enum", roots(reflect.TypeFor[efNamedColorHolder]()),
			`{"efNamedColor":{"type":"string","enum":["red","green"],"x-enum-names":["Red","Green"]},` +
				holder("efNamedColorHolder", "efNamedColor") + `}`, false},
		// Scalar roots are refused, so the component is the one definition
		// every reach of the type shares.
		{"uint, plain and behind two pointers", roots(reflect.TypeFor[efUColorDeep]()),
			`{"efUColor":{"type":"string","enum":["red","green"]},` +
				`"efUColorDeep":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/efUColor"},` +
				`"d":{"anyOf":[{"$ref":"#/components/schemas/efUColor"},{"type":"null"}]}},"required":["v","d"]}}`, false},
		{"string kind, integer values", roots(reflect.TypeFor[efCodeHolder]()),
			`{"efCode":{"type":"integer","enum":[1,2]},` + holder("efCodeHolder", "efCode") + `}`, false},
		{"fractional values", roots(reflect.TypeFor[efRatioHolder]()),
			`{"efRatio":{"type":"number","enum":[0.5,1.5]},` + holder("efRatioHolder", "efRatio") + `}`, false},
		{"boolean values", roots(reflect.TypeFor[efFlagHolder]()),
			`{"efFlag":{"type":"boolean","enum":[true,false]},` + holder("efFlagHolder", "efFlag") + `}`, false},
		// null stays in the enum and does not count for the type.
		{"null among strings", roots(reflect.TypeFor[efNColorHolder]()),
			`{"efNColor":{"type":"string","enum":["red","green",null]},` + holder("efNColorHolder", "efNColor") + `}`, false},
		// The kind admits every value: the node keeps it.
		{"values the kind admits", roots(reflect.TypeFor[efOkHolder]()),
			`{"efOk":{"type":"integer","enum":[1,2],"format":"int64"},` + holder("efOkHolder", "efOk") + `}`, false},
		// An Enum that fails gives no flip; the failure is the method's.
		{"panicking enum", roots(reflect.TypeFor[efPanicColorHolder]()),
			"reflector: efPanicColorHolder.v: reflector_test.efPanicColor.Enum panicked on a zero receiver: no colors" +
				"; a schema method must not depend on field values", true},
		// Behind two pointers a failing Enum leaves the type described by its
		// kind.
		{"panicking enum behind two pointers", roots(reflect.TypeFor[efPanicColorDeep]()),
			`{"efPanicColorDeep":{"type":"object","properties":{"d":{"type":["integer","null"],"format":"int64"}},"required":["d"]}}`, false},
	}, reflect.TypeFor[efOk](), reflect.TypeFor[efPanicColor]())
}

type (
	// sePlain has no codec, so it is written as its kind, which its Enum
	// values do not fit.
	sePlain       int
	sePlainHolder struct {
		V sePlain `json:"v"`
	}
	seNamed       int
	seNamedHolder struct {
		V seNamed `json:"v"`
	}
	// sePtrColor's pointer MarshalJSON is visible at a field and hidden at a
	// map value, where encoding/json writes its kind.
	sePtrColor      int
	sePtrColorField struct {
		V sePtrColor `json:"v"`
	}
	sePtrColorMap struct {
		M map[string]sePtrColor `json:"m"`
	}
	sePtrColorBoth struct {
		V sePtrColor            `json:"v"`
		M map[string]sePtrColor `json:"m"`
	}
	seMixed       int
	seMixedHolder struct {
		V seMixed `json:"v"`
	}
	seMixedNum       string
	seMixedNumHolder struct {
		V seMixedNum `json:"v"`
	}
	seObject       int
	seObjectHolder struct {
		V seObject `json:"v"`
	}
	seArray       int
	seArrayHolder struct {
		V seArray `json:"v"`
	}
	// seTextStruct reads text through its pointer but writes through
	// MarshalJSON, so it is written as its fields.
	seTextStruct struct {
		A int `json:"a"`
	}
	seTextStructHolder struct {
		V seTextStruct `json:"v"`
	}
	// seLive's Enum reads its receiver: a zero one lists strings, a live one
	// integers.
	seLive    int
	seLiveTpl struct {
		V seLive `json:"v"`
	}
	seLiveArm    struct{}
	seLiveHolder struct {
		A seLiveArm `json:"a"`
		V seLive    `json:"v"`
	}
	// sePlainLive lists integers on a zero receiver and a string on a live one.
	sePlainLive    int
	sePlainLiveTpl struct {
		V sePlainLive `json:"v"`
	}
	sePlainLiveArm    struct{}
	sePlainLiveHolder struct {
		A sePlainLiveArm `json:"a"`
	}
)

func (sePlain) Enum() []any { return []any{"red", "green"} }
func (seNamed) NamedEnum() ([]any, []string) {
	return []any{1, "red"}, []string{"One", "Red"}
}
func (*sePtrColor) MarshalJSON() ([]byte, error)  { return []byte(`"red"`), nil }
func (sePtrColor) Enum() []any                    { return []any{"red", "green"} }
func (seMixed) MarshalJSON() ([]byte, error)      { return []byte(`"a"`), nil }
func (seMixed) Enum() []any                       { return []any{"a", nil, 1} }
func (seMixedNum) MarshalJSON() ([]byte, error)   { return []byte(`1`), nil }
func (seMixedNum) Enum() []any                    { return []any{1, true, 0.5, "x"} }
func (seObject) Enum() []any                      { return []any{map[string]any{}} }
func (seArray) MarshalJSON() ([]byte, error)      { return []byte(`[1]`), nil }
func (seArray) Enum() []any                       { return []any{[]any{1}} }
func (seTextStruct) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }
func (*seTextStruct) UnmarshalText([]byte) error  { return nil }
func (seTextStruct) Enum() []any                  { return []any{1, 2} }
func (seLive) MarshalJSON() ([]byte, error)       { return []byte(`"red"`), nil }
func (l seLive) Enum() []any {
	if l != 0 {
		return []any{1, 2}
	}
	return []any{"red", "green"}
}
func (seLiveArm) JSONSchemaOneOf() []any { return []any{seLiveTpl{V: 1}, true} }
func (l sePlainLive) Enum() []any {
	if l != 0 {
		return []any{"x"}
	}
	return []any{1, 2}
}
func (sePlainLiveArm) JSONSchemaOneOf() []any { return []any{sePlainLiveTpl{V: 1}, true} }

// TestEnumFlipScalarEnum pins the errors for a scalar whose Enum values its
// node does not admit: a value of another JSON type where no MarshalJSON is
// visible, values of several JSON types beside one, and an object or array
// value on a scalar.
func TestEnumFlipScalarEnum(t *testing.T) {
	const tail = ", the JSON type the type is written as; return values of that type"
	const several = "; a type with MarshalJSON takes its JSON type from its Enum values only when they share one"
	checkReaches(t, []reachCase{
		{"no codec", roots(reflect.TypeFor[sePlainHolder]()),
			`reflector: sePlain: reflector_test.sePlain.Enum value "red" is not an integer` + tail, true},
		{"named enum", roots(reflect.TypeFor[seNamedHolder]()),
			`reflector: seNamed: reflector_test.seNamed.NamedEnum value "red" is not an integer` + tail, true},
		// A pointer MarshalJSON visible at a field flips the node; hidden at a
		// map value it leaves the kind, which the values do not fit.
		{"pointer marshaler at a field", roots(reflect.TypeFor[sePtrColorField]()),
			`{"sePtrColor":{"type":"string","enum":["red","green"]},` +
				`"sePtrColorField":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/sePtrColor"}},"required":["v"]}}`, false},
		{"pointer marshaler at a map value", roots(reflect.TypeFor[sePtrColorMap]()),
			`reflector: sePtrColorMap.m.additionalProperties: reflector_test.sePtrColor.Enum value "red" is not an integer` + tail, true},
		{"pointer marshaler at a field and a map value", roots(reflect.TypeFor[sePtrColorBoth]()),
			`reflector: sePtrColorBoth.m.additionalProperties: reflector_test.sePtrColor.Enum value "red" is not an integer` + tail, true},
		{"pointer marshaler, two roots", roots(reflect.TypeFor[sePtrColorField](), reflect.TypeFor[sePtrColorMap]()),
			`reflector: sePtrColorMap.m.additionalProperties: reflector_test.sePtrColor.Enum value "red" is not an integer` + tail, true},
		// null counts for no type.
		{"marshaler, several types", roots(reflect.TypeFor[seMixedHolder]()),
			"reflector: seMixed: reflector_test.seMixed.Enum values are of several JSON types (a string, an integer)" + several, true},
		{"marshaler, several types with a fraction", roots(reflect.TypeFor[seMixedNumHolder]()),
			"reflector: seMixedNum: reflector_test.seMixedNum.Enum values are of several JSON types (a number, a boolean, a string)" + several, true},
		{"object value", roots(reflect.TypeFor[seObjectHolder]()),
			"reflector: seObject: reflector_test.seObject.Enum value {} is not an integer" + tail, true},
		{"array value beside a marshaler", roots(reflect.TypeFor[seArrayHolder]()),
			"reflector: seArray: reflector_test.seArray.Enum value [1] is not an integer" + tail, true},
		// An object node lists its Enum values as any object does.
		{"struct reading text", roots(reflect.TypeFor[seTextStructHolder]()),
			"reflector: seTextStruct: enum on an array or object lists values of another JSON type; put the enum on its elements with items.enum or additionalProperties.enum", true},
		// The node's type is read on a zero receiver; the live values it does
		// not admit fail as any other.
		{"live values beside a flip", roots(reflect.TypeFor[seLiveHolder]()),
			"reflector: seLiveArm.oneOf[0].v: reflector_test.seLive.Enum value 1 is not a string" + tail, true},
		{"live value without a flip", roots(reflect.TypeFor[sePlainLiveHolder]()),
			`reflector: sePlainLiveArm.oneOf[0].v: reflector_test.sePlainLive.Enum value "x" is not an integer` + tail, true},
		{"written as text", roots(reflect.TypeFor[fcLevelIHolder]()),
			"reflector: fcLevelI: reflector_test.fcLevelI.Enum value 0 is not a string" + tail, true},
	}, reflect.TypeFor[sePtrColor]())
}

type (
	// seMixedArm's arms replace its enum, whose values span two types.
	seMixedArm       int
	seMixedArmHolder struct {
		V seMixedArm `json:"v"`
	}
	sePlainArm       int
	sePlainArmHolder struct {
		V sePlainArm `json:"v"`
	}
	seObjectFirst       int
	seObjectFirstHolder struct {
		V seObjectFirst `json:"v"`
	}
	seNamedMixed       int
	seNamedMixedHolder struct {
		V seNamedMixed `json:"v"`
	}
	sePlainDeep struct {
		D **sePlain `json:"d"`
	}
	seMixedDeep struct {
		D **seMixed `json:"d"`
	}
)

func (seMixedArm) MarshalJSON() ([]byte, error)    { return []byte(`"a"`), nil }
func (seMixedArm) Enum() []any                     { return []any{"a", 1} }
func (seMixedArm) JSONSchemaOneOf() []any          { return []any{"", 0} }
func (sePlainArm) Enum() []any                     { return []any{"a", "b"} }
func (sePlainArm) JSONSchemaOneOf() []any          { return []any{"", 0} }
func (seObjectFirst) MarshalJSON() ([]byte, error) { return []byte(`"a"`), nil }
func (seObjectFirst) Enum() []any                  { return []any{"a", map[string]any{}} }
func (seNamedMixed) MarshalJSON() ([]byte, error)  { return []byte(`"a"`), nil }
func (seNamedMixed) NamedEnum() ([]any, []string) {
	return []any{true, "a"}, []string{"Yes", "A"}
}

// TestEnumFlipScalarEnumBounds pins where the scalar Enum check stays out:
// arms replace the enum, so its values judge nothing. It also pins the value
// E1 names beside a MarshalJSON, the NamedEnum supplier in E2, and the error
// at a reach behind two pointers, which no method failure fallback swallows.
func TestEnumFlipScalarEnumBounds(t *testing.T) {
	const tail = ", the JSON type the type is written as; return values of that type"
	const several = "; a type with MarshalJSON takes its JSON type from its Enum values only when they share one"
	checkReaches(t, []reachCase{
		{"arms beside mixed values", roots(reflect.TypeFor[seMixedArmHolder]()), `{"seMixedArm":{"oneOf":[{"type":"string"},{"type":"integer","format":"int64"}]},` +
			`"seMixedArmHolder":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/seMixedArm"}},"required":["v"]}}`, false},
		{"arms beside a plain mismatch", roots(reflect.TypeFor[sePlainArmHolder]()), `{"sePlainArm":{"oneOf":[{"type":"string"},{"type":"integer","format":"int64"}]},` +
			`"sePlainArmHolder":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/sePlainArm"}},"required":["v"]}}`, false},
		{"object value beside a marshaler", roots(reflect.TypeFor[seObjectFirstHolder]()),
			"reflector: seObjectFirst: reflector_test.seObjectFirst.Enum value {} is not an integer" + tail, true},
		{"named enum, several types", roots(reflect.TypeFor[seNamedMixedHolder]()),
			"reflector: seNamedMixed: reflector_test.seNamedMixed.NamedEnum values are of several JSON types (a boolean, a string)" + several, true},
		{"no codec behind two pointers", roots(reflect.TypeFor[sePlainDeep]()), `reflector: sePlain: reflector_test.sePlain.Enum value "red" is not an integer` + tail, true},
		{"several types behind two pointers", roots(reflect.TypeFor[seMixedDeep]()), "reflector: seMixed: reflector_test.seMixed.Enum values are of several JSON types (a string, an integer)" + several, true},
	}, reflect.TypeFor[seMixedArm]())
}

type (
	efDefault struct {
		V efColor `json:"v" default:"red"`
	}
	efDefaultOld struct {
		V efColor `json:"v" default:"1"`
	}
	efMinimum struct {
		V efColor `json:"v" minimum:"1"`
	}
	efEnumTag struct {
		V efColor `json:"v" enum:"red,green"`
	}
	efAnnotated struct {
		V efColor `json:"v" title:"T" description:"D"`
	}
	efItemsDefault struct {
		S []efColor `json:"s" items.default:"red"`
	}
	efItemsMinimum struct {
		S []efColor `json:"s" items.minimum:"1"`
	}
	efItemsEnum struct {
		S []efColor `json:"s" items.enum:"red,green"`
	}
	efItemsTitle struct {
		S []efColor `json:"s" items.title:"T"`
	}
	// efInline is efColor written inline, where the dialect reads a field's
	// enum tag.
	efInline        int
	efInlineDefault struct {
		V efInline `json:"v" default:"red"`
	}
	efInlineDefaultOld struct {
		V efInline `json:"v" default:"1"`
	}
	efInlineMinimum struct {
		V efInline `json:"v" minimum:"1"`
	}
	efInlineEnum struct {
		V efInline `json:"v" enum:"red,green"`
	}
	// The reversed list tells the tag's values from efInline's own Enum.
	efInlineEnumReversed struct {
		V efInline `json:"v" enum:"green,red"`
	}
	efInlineEnumOld struct {
		V efInline `json:"v" enum:"1,2"`
	}
	efInlineAnnotated struct {
		V efInline `json:"v" title:"T" description:"D"`
	}
	efInlineItems struct {
		S []efInline `json:"s" items.enum:"green,red" items.default:"green" items.title:"T"`
	}
	efInlineItemsMinimum struct {
		S []efInline `json:"s" items.minimum:"1"`
	}
	efInlineItemsEnumOld struct {
		S []efInline `json:"s" items.enum:"1,2"`
	}
	// Behind two pointers a tag the string refuses fails efInline's Enum, so
	// the field falls back to its kind without methods, as efColor's does;
	// a default the string takes keeps the methods.
	efInlineDeepMinimum struct {
		D **efInline `json:"d" minimum:"1"`
	}
	efInlineDeepDefault struct {
		D **efInline `json:"d" default:"1"`
	}
	efDeepMinimum struct {
		D **efColor `json:"d" minimum:"1"`
	}
	efInlineDeepItems struct {
		S []**efInline `json:"s" items.minimum:"1"`
	}
	efDeepItems struct {
		S []**efColor `json:"s" items.minimum:"1"`
	}
)

func (efInline) MarshalJSON() ([]byte, error) { return []byte(`"red"`), nil }
func (efInline) Enum() []any                  { return []any{"red", "green"} }
func (efInline) InlineJSONSchema()            {}

// TestEnumFlipTags pins that tags on a field typed by its Enum values are
// judged by that type even where the field is a $ref, whose definition
// supplies it.
func TestEnumFlipTags(t *testing.T) {
	const colorDef = `"efColor":{"type":"string","enum":["red","green"]}`
	const colorRef = `"#/components/schemas/efColor"`
	prop := func(holder, key, node string) string {
		return `"` + holder + `":{"type":"object","properties":{"` + key + `":` + node + `},"required":["` + key + `"]}`
	}
	const inline = `"type":"string","enum":["red","green"]`
	checkReaches(t, []reachCase{
		{"default of the new type", roots(reflect.TypeFor[efDefault]()),
			`{` + colorDef + `,` + prop("efDefault", "v", `{"$ref":`+colorRef+`,"default":"red"}`) + `}`, false},
		// The string takes the default as written.
		{"numeric default", roots(reflect.TypeFor[efDefaultOld]()),
			`{` + colorDef + `,` + prop("efDefaultOld", "v", `{"$ref":`+colorRef+`,"default":"1"}`) + `}`, false},
		{"minimum", roots(reflect.TypeFor[efMinimum]()),
			"reflector: efMinimum.v: tag minimum does not apply to a string, the JSON type the field is written as", true},
		// A field's $ref takes no enum tag; the definition lists the values.
		{"enum on a reference", roots(reflect.TypeFor[efEnumTag]()),
			`{` + colorDef + `,` + prop("efEnumTag", "v", `{"$ref":`+colorRef+`}`) + `}`, false},
		{"annotations", roots(reflect.TypeFor[efAnnotated]()),
			`{` + prop("efAnnotated", "v", `{"$ref":`+colorRef+`,"description":"D","title":"T"}`) + `,` + colorDef + `}`, false},
		// The dialect reads no value tag below a field, and writes its other
		// element keys into the shared definition, as for any element written
		// as a $ref.
		{"items default", roots(reflect.TypeFor[efItemsDefault]()),
			`{` + colorDef + `,` + prop("efItemsDefault", "s", `{"type":["array","null"],"items":{"$ref":`+colorRef+`}}`) + `}`, false},
		{"items minimum", roots(reflect.TypeFor[efItemsMinimum]()),
			"reflector: efItemsMinimum.s: tag items.minimum would constrain the shared definition efColor; put the constraint on efColor itself", true},
		{"items enum", roots(reflect.TypeFor[efItemsEnum]()),
			"reflector: efItemsEnum.s: tag items.enum would constrain the shared definition efColor; put the constraint on efColor itself", true},
		{"items title", roots(reflect.TypeFor[efItemsTitle]()),
			"reflector: efItemsTitle.s: tag items.title would constrain the shared definition efColor; put the constraint on efColor itself", true},
		{"inline default of the new type", roots(reflect.TypeFor[efInlineDefault]()),
			`{` + prop("efInlineDefault", "v", `{`+inline+`,"default":"red"}`) + `}`, false},
		{"inline numeric default", roots(reflect.TypeFor[efInlineDefaultOld]()),
			`{` + prop("efInlineDefaultOld", "v", `{`+inline+`,"default":"1"}`) + `}`, false},
		{"inline minimum", roots(reflect.TypeFor[efInlineMinimum]()),
			"reflector: efInlineMinimum.v: tag minimum does not apply to a string, the JSON type the field is written as", true},
		{"inline enum of the new type", roots(reflect.TypeFor[efInlineEnum]()),
			`{` + prop("efInlineEnum", "v", `{"type":"string","enum":["red","green"]}`) + `}`, false},
		// The comma list is read by the int kind: words are dropped and the
		// type's own Enum stands, numbers are kept as numbers.
		{"inline enum of the new type, reversed", roots(reflect.TypeFor[efInlineEnumReversed]()),
			`{` + prop("efInlineEnumReversed", "v", `{"type":"string","enum":["red","green"]}`) + `}`, false},
		{"inline enum of the kind", roots(reflect.TypeFor[efInlineEnumOld]()),
			`{` + prop("efInlineEnumOld", "v", `{"type":"string","enum":[1,2]}`) + `}`, false},
		{"inline annotations", roots(reflect.TypeFor[efInlineAnnotated]()),
			`{` + prop("efInlineAnnotated", "v", `{`+inline+`,"description":"D","title":"T"}`) + `}`, false},
		{"inline items", roots(reflect.TypeFor[efInlineItems]()),
			`{` + prop("efInlineItems", "s", `{"type":["array","null"],"items":{"type":"string","enum":["red","green"],"title":"T"}}`) + `}`, false},
		{"inline items minimum", roots(reflect.TypeFor[efInlineItemsMinimum]()),
			"reflector: efInlineItemsMinimum.s: tag items.minimum does not apply to a string, the JSON type the field is written as", true},
		{"inline items enum of the kind", roots(reflect.TypeFor[efInlineItemsEnumOld]()),
			`{` + prop("efInlineItemsEnumOld", "s", `{"type":["array","null"],"items":{"type":"string","enum":[1,2]}}`) + `}`, false},
		{"minimum behind two pointers", roots(reflect.TypeFor[efDeepMinimum]()),
			`{` + prop("efDeepMinimum", "d", `{"type":["integer","null"],"minimum":1,"format":"int64"}`) + `}`, false},
		{"inline minimum behind two pointers", roots(reflect.TypeFor[efInlineDeepMinimum]()),
			`{` + prop("efInlineDeepMinimum", "d", `{"type":["integer","null"],"minimum":1,"format":"int64"}`) + `}`, false},
		{"inline numeric default behind two pointers", roots(reflect.TypeFor[efInlineDeepDefault]()),
			`{` + prop("efInlineDeepDefault", "d", `{"type":["string","null"],"enum":["red","green",null],"default":"1"}`) + `}`, false},
		{"items minimum behind two pointers", roots(reflect.TypeFor[efDeepItems]()),
			`{` + prop("efDeepItems", "s", `{"type":["array","null"],"items":{"type":["integer","null"],"minimum":1,"format":"int64"}}`) + `}`, false},
		{"inline items minimum behind two pointers", roots(reflect.TypeFor[efInlineDeepItems]()),
			`{` + prop("efInlineDeepItems", "s", `{"type":["array","null"],"items":{"type":["integer","null"],"minimum":1,"format":"int64"}}`) + `}`, false},
	}, reflect.TypeFor[efColor](), reflect.TypeFor[efInline]())
}

type (
	efQuoted struct {
		C efColor `json:"c,string"`
	}
	efQuotedPtr struct {
		C sePtrColor `json:"c,string"`
	}
)

// TestEnumFlipStringOption pins that the string option leaves a field typed by
// its Enum values to its MarshalJSON under the linked encoding/json, so the
// field's node is the flipped type's, not a quoted string.
func TestEnumFlipStringOption(t *testing.T) {
	for _, c := range []struct {
		v    any
		want string
	}{
		{efQuoted{}, `{"c":"red"}`},
		{&efQuotedPtr{}, `{"c":"red"}`},
	} {
		// Only the addressable reach is pinned: the walker assumes it for a
		// field, as for every pointer marshaler.
		b, err := json.Marshal(c.v)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("json.Marshal(%T) = %s, want %s", c.v, b, c.want)
		}
	}
	checkReaches(t, []reachCase{
		{"value marshaler", roots(reflect.TypeFor[efQuoted]()),
			`{"efColor":{"type":"string","enum":["red","green"]},` +
				`"efQuoted":{"type":"object","properties":{"c":{"$ref":"#/components/schemas/efColor"}},"required":["c"]}}`, false},
		{"pointer marshaler", roots(reflect.TypeFor[efQuotedPtr]()),
			`{"efQuotedPtr":{"type":"object","properties":{"c":{"$ref":"#/components/schemas/sePtrColor"}},"required":["c"]},` +
				`"sePtrColor":{"type":"string","enum":["red","green"]}}`, false},
	}, reflect.TypeFor[sePtrColor]())
}
