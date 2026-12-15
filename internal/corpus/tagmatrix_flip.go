package corpus

import (
	"encoding/json"
	"math/big"
	"reflect"
	"slices"
	"strings"
)

// Each Flip_ case puts one tag, or none, on a node whose JSON type on the wire
// differs from the one its kind, fields or text-method pair suggest; the tag's
// value has the suggested type.

// Level and VT have a value MarshalText and no UnmarshalText, so encoding/json
// writes a string; their tags constrain the integer or object of the kind or fields.

type Flip_text_minimum_Level struct {
	V Level `json:"v" minimum:"1"`
}
type Flip_text_maximum_Level struct {
	V Level `json:"v" maximum:"9"`
}
type Flip_text_exclusiveMinimum_Level struct {
	V Level `json:"v" exclusiveMinimum:"1"`
}
type Flip_text_exclusiveMaximum_Level struct {
	V Level `json:"v" exclusiveMaximum:"9"`
}
type Flip_text_multipleOf_Level struct {
	V Level `json:"v" multipleOf:"2"`
}
type Flip_text_enum_Level struct {
	V Level `json:"v" enum:"1,2"`
}
type Flip_text_const_Level struct {
	V Level `json:"v" const:"1"`
}
type Flip_text_default_Level struct {
	V Level `json:"v" default:"1"`
}
type Flip_text_example_Level struct {
	V Level `json:"v" example:"1"`
}
type Flip_text_examples_Level struct {
	V Level `json:"v" examples:"[1]"`
}
type Flip_text_none_Level struct {
	V Level `json:"v"`
}
type Flip_text_title_Level struct {
	V Level `json:"v" title:"T"`
}

type Flip_text_minProperties_VT struct {
	V VT `json:"v" minProperties:"1"`
}
type Flip_text_maxProperties_VT struct {
	V VT `json:"v" maxProperties:"9"`
}
type Flip_text_enum_VT struct {
	V VT `json:"v" enum:"[{\"N\":1}]"`
}
type Flip_text_const_VT struct {
	V VT `json:"v" const:"{\"N\":1}"`
}
type Flip_text_default_VT struct {
	V VT `json:"v" default:"{\"N\":1}"`
}
type Flip_text_example_VT struct {
	V VT `json:"v" example:"{\"N\":1}"`
}
type Flip_text_examples_VT struct {
	V VT `json:"v" examples:"[{\"N\":1}]"`
}
type Flip_text_aMinimum_VT struct {
	V VT `json:"v" additionalProperties.minimum:"1"`
}
type Flip_text_none_VT struct {
	V VT `json:"v"`
}
type Flip_text_title_VT struct {
	V VT `json:"v" title:"T"`
}

// json.Number is written as a number; its tags constrain a string.

type Flip_number_minLength_Number struct {
	V json.Number `json:"v" minLength:"1"`
}
type Flip_number_maxLength_Number struct {
	V json.Number `json:"v" maxLength:"9"`
}
type Flip_number_pattern_Number struct {
	V json.Number `json:"v" pattern:"^a"`
}
type Flip_number_format_Number struct {
	V json.Number `json:"v" format:"email"`
}
type Flip_number_enum_Number struct {
	V json.Number `json:"v" enum:"a,b"`
}
type Flip_number_const_Number struct {
	V json.Number `json:"v" const:"a"`
}
type Flip_number_default_Number struct {
	V json.Number `json:"v" default:"a"`
}
type Flip_number_example_Number struct {
	V json.Number `json:"v" example:"a"`
}
type Flip_number_examples_Number struct {
	V json.Number `json:"v" examples:"[\"a\"]"`
}
type Flip_number_none_Number struct {
	V json.Number `json:"v"`
}
type Flip_number_title_Number struct {
	V json.Number `json:"v" title:"T"`
}

// []MyByte and Blob are written as base64 strings; their tags constrain an
// array of integers.

type Flip_bytes_minItems_MyBytes struct {
	V []MyByte `json:"v" minItems:"1"`
}
type Flip_bytes_maxItems_MyBytes struct {
	V []MyByte `json:"v" maxItems:"9"`
}
type Flip_bytes_uniqueItems_MyBytes struct {
	V []MyByte `json:"v" uniqueItems:"true"`
}
type Flip_bytes_enum_MyBytes struct {
	V []MyByte `json:"v" enum:"[[1,2]]"`
}
type Flip_bytes_const_MyBytes struct {
	V []MyByte `json:"v" const:"[1,2]"`
}
type Flip_bytes_default_MyBytes struct {
	V []MyByte `json:"v" default:"[1,2]"`
}
type Flip_bytes_example_MyBytes struct {
	V []MyByte `json:"v" example:"[1,2]"`
}
type Flip_bytes_examples_MyBytes struct {
	V []MyByte `json:"v" examples:"[[1,2]]"`
}
type Flip_bytes_itemsMinimum_MyBytes struct {
	V []MyByte `json:"v" items.minimum:"1"`
}
type Flip_bytes_none_MyBytes struct {
	V []MyByte `json:"v"`
}
type Flip_bytes_title_MyBytes struct {
	V []MyByte `json:"v" title:"T"`
}

type Flip_bytes_minItems_Blob struct {
	V Blob `json:"v" minItems:"1"`
}
type Flip_bytes_maxItems_Blob struct {
	V Blob `json:"v" maxItems:"9"`
}
type Flip_bytes_uniqueItems_Blob struct {
	V Blob `json:"v" uniqueItems:"true"`
}
type Flip_bytes_enum_Blob struct {
	V Blob `json:"v" enum:"[[1,2]]"`
}
type Flip_bytes_const_Blob struct {
	V Blob `json:"v" const:"[1,2]"`
}
type Flip_bytes_default_Blob struct {
	V Blob `json:"v" default:"[1,2]"`
}
type Flip_bytes_example_Blob struct {
	V Blob `json:"v" example:"[1,2]"`
}
type Flip_bytes_examples_Blob struct {
	V Blob `json:"v" examples:"[[1,2]]"`
}
type Flip_bytes_itemsMinimum_Blob struct {
	V Blob `json:"v" items.minimum:"1"`
}
type Flip_bytes_none_Blob struct {
	V Blob `json:"v"`
}
type Flip_bytes_title_Blob struct {
	V Blob `json:"v" title:"T"`
}

// As map values, big.Int and PTU are written as objects (their codecs have
// pointer receivers) and Mixed as a string; the tags target the string their
// text-method pair suggests and the object Mixed's fields suggest.

type Flip_mapvalue_aMinLength_BigIntMap struct {
	V map[string]big.Int `json:"v" additionalProperties.minLength:"1"`
}
type Flip_mapvalue_aMaxLength_BigIntMap struct {
	V map[string]big.Int `json:"v" additionalProperties.maxLength:"9"`
}
type Flip_mapvalue_aPattern_BigIntMap struct {
	V map[string]big.Int `json:"v" additionalProperties.pattern:"^a"`
}
type Flip_mapvalue_aFormat_BigIntMap struct {
	V map[string]big.Int `json:"v" additionalProperties.format:"email"`
}
type Flip_mapvalue_aEnum_BigIntMap struct {
	V map[string]big.Int `json:"v" additionalProperties.enum:"[\"a\",\"b\"]"`
}
type Flip_mapvalue_aConst_BigIntMap struct {
	V map[string]big.Int `json:"v" additionalProperties.const:"a"`
}
type Flip_mapvalue_aDefault_BigIntMap struct {
	V map[string]big.Int `json:"v" additionalProperties.default:"a"`
}
type Flip_mapvalue_aExample_BigIntMap struct {
	V map[string]big.Int `json:"v" additionalProperties.example:"a"`
}
type Flip_mapvalue_aExamples_BigIntMap struct {
	V map[string]big.Int `json:"v" additionalProperties.examples:"[\"a\"]"`
}
type Flip_mapvalue_none_BigIntMap struct {
	V map[string]big.Int `json:"v"`
}
type Flip_mapvalue_aTitle_BigIntMap struct {
	V map[string]big.Int `json:"v" additionalProperties.title:"T"`
}

type Flip_mapvalue_aMinLength_PTUMap struct {
	V map[string]PTU `json:"v" additionalProperties.minLength:"1"`
}
type Flip_mapvalue_aMaxLength_PTUMap struct {
	V map[string]PTU `json:"v" additionalProperties.maxLength:"9"`
}
type Flip_mapvalue_aPattern_PTUMap struct {
	V map[string]PTU `json:"v" additionalProperties.pattern:"^a"`
}
type Flip_mapvalue_aFormat_PTUMap struct {
	V map[string]PTU `json:"v" additionalProperties.format:"email"`
}
type Flip_mapvalue_aEnum_PTUMap struct {
	V map[string]PTU `json:"v" additionalProperties.enum:"[\"a\",\"b\"]"`
}
type Flip_mapvalue_aConst_PTUMap struct {
	V map[string]PTU `json:"v" additionalProperties.const:"a"`
}
type Flip_mapvalue_aDefault_PTUMap struct {
	V map[string]PTU `json:"v" additionalProperties.default:"a"`
}
type Flip_mapvalue_aExample_PTUMap struct {
	V map[string]PTU `json:"v" additionalProperties.example:"a"`
}
type Flip_mapvalue_aExamples_PTUMap struct {
	V map[string]PTU `json:"v" additionalProperties.examples:"[\"a\"]"`
}
type Flip_mapvalue_none_PTUMap struct {
	V map[string]PTU `json:"v"`
}
type Flip_mapvalue_aTitle_PTUMap struct {
	V map[string]PTU `json:"v" additionalProperties.title:"T"`
}

// tagMarshalers holds the map-value cases whose tags the reflector takes, so
// that the marshaler check, which runs after the tags, reports the value type.
var tagMarshalers = map[string][]reflect.Type{
	"Flip_mapvalue_none_BigIntMap":      {reflect.TypeFor[big.Int]()},
	"Flip_mapvalue_aEnum_BigIntMap":     {reflect.TypeFor[big.Int]()},
	"Flip_mapvalue_aConst_BigIntMap":    {reflect.TypeFor[big.Int]()},
	"Flip_mapvalue_aDefault_BigIntMap":  {reflect.TypeFor[big.Int]()},
	"Flip_mapvalue_aExample_BigIntMap":  {reflect.TypeFor[big.Int]()},
	"Flip_mapvalue_aExamples_BigIntMap": {reflect.TypeFor[big.Int]()},
	"Flip_mapvalue_aTitle_BigIntMap":    {reflect.TypeFor[big.Int]()},
	"Flip_mapvalue_none_PTUMap":         {reflect.TypeFor[PTU]()},
	"Flip_mapvalue_aConst_PTUMap":       {reflect.TypeFor[PTU]()},
	"Flip_mapvalue_aDefault_PTUMap":     {reflect.TypeFor[PTU]()},
	"Flip_mapvalue_aExample_PTUMap":     {reflect.TypeFor[PTU]()},
	"Flip_mapvalue_aExamples_PTUMap":    {reflect.TypeFor[PTU]()},
	"Flip_mapvalue_aTitle_PTUMap":       {reflect.TypeFor[PTU]()},
}

type Flip_mapvalue_aMinProperties_MixedMap struct {
	V map[string]Mixed `json:"v" additionalProperties.minProperties:"1"`
}
type Flip_mapvalue_aMaxProperties_MixedMap struct {
	V map[string]Mixed `json:"v" additionalProperties.maxProperties:"9"`
}
type Flip_mapvalue_aEnum_MixedMap struct {
	V map[string]Mixed `json:"v" additionalProperties.enum:"[{\"N\":1}]"`
}
type Flip_mapvalue_aConst_MixedMap struct {
	V map[string]Mixed `json:"v" additionalProperties.const:"{\"N\":1}"`
}
type Flip_mapvalue_aDefault_MixedMap struct {
	V map[string]Mixed `json:"v" additionalProperties.default:"{\"N\":1}"`
}
type Flip_mapvalue_aExample_MixedMap struct {
	V map[string]Mixed `json:"v" additionalProperties.example:"{\"N\":1}"`
}
type Flip_mapvalue_aExamples_MixedMap struct {
	V map[string]Mixed `json:"v" additionalProperties.examples:"[{\"N\":1}]"`
}
type Flip_mapvalue_aaMinimum_MixedMap struct {
	V map[string]Mixed `json:"v" additionalProperties.additionalProperties.minimum:"1"`
}
type Flip_mapvalue_none_MixedMap struct {
	V map[string]Mixed `json:"v"`
}
type Flip_mapvalue_aTitle_MixedMap struct {
	V map[string]Mixed `json:"v" additionalProperties.title:"T"`
}

// Blank cases put an object tag on a _ field, which configures the enclosing
// object, also from an untagged embed.

type Blank_additionalProperties_Plain struct {
	_ struct{} `additionalProperties:"false"`
	V int      `json:"v"`
}
type BlankBase_additionalProperties struct {
	_ struct{} `additionalProperties:"false"`
	V int      `json:"v"`
}
type Blank_additionalProperties_Embed struct {
	A int `json:"a"`
	BlankBase_additionalProperties
}
type Blank_minProperties_Plain struct {
	_ struct{} `minProperties:"1"`
	V int      `json:"v"`
}
type BlankBase_minProperties struct {
	_ struct{} `minProperties:"1"`
	V int      `json:"v"`
}
type Blank_minProperties_Embed struct {
	A int `json:"a"`
	BlankBase_minProperties
}
type Blank_maxProperties_Plain struct {
	_ struct{} `maxProperties:"9"`
	V int      `json:"v"`
}
type BlankBase_maxProperties struct {
	_ struct{} `maxProperties:"9"`
	V int      `json:"v"`
}
type Blank_maxProperties_Embed struct {
	A int `json:"a"`
	BlankBase_maxProperties
}

var addedTagCases = []TagCase{
	{"Flip_text_minimum_Level", reflect.TypeFor[Flip_text_minimum_Level]()},
	{"Flip_text_maximum_Level", reflect.TypeFor[Flip_text_maximum_Level]()},
	{"Flip_text_exclusiveMinimum_Level", reflect.TypeFor[Flip_text_exclusiveMinimum_Level]()},
	{"Flip_text_exclusiveMaximum_Level", reflect.TypeFor[Flip_text_exclusiveMaximum_Level]()},
	{"Flip_text_multipleOf_Level", reflect.TypeFor[Flip_text_multipleOf_Level]()},
	{"Flip_text_enum_Level", reflect.TypeFor[Flip_text_enum_Level]()},
	{"Flip_text_const_Level", reflect.TypeFor[Flip_text_const_Level]()},
	{"Flip_text_default_Level", reflect.TypeFor[Flip_text_default_Level]()},
	{"Flip_text_example_Level", reflect.TypeFor[Flip_text_example_Level]()},
	{"Flip_text_examples_Level", reflect.TypeFor[Flip_text_examples_Level]()},
	{"Flip_text_none_Level", reflect.TypeFor[Flip_text_none_Level]()},
	{"Flip_text_title_Level", reflect.TypeFor[Flip_text_title_Level]()},
	{"Flip_text_minProperties_VT", reflect.TypeFor[Flip_text_minProperties_VT]()},
	{"Flip_text_maxProperties_VT", reflect.TypeFor[Flip_text_maxProperties_VT]()},
	{"Flip_text_enum_VT", reflect.TypeFor[Flip_text_enum_VT]()},
	{"Flip_text_const_VT", reflect.TypeFor[Flip_text_const_VT]()},
	{"Flip_text_default_VT", reflect.TypeFor[Flip_text_default_VT]()},
	{"Flip_text_example_VT", reflect.TypeFor[Flip_text_example_VT]()},
	{"Flip_text_examples_VT", reflect.TypeFor[Flip_text_examples_VT]()},
	{"Flip_text_aMinimum_VT", reflect.TypeFor[Flip_text_aMinimum_VT]()},
	{"Flip_text_none_VT", reflect.TypeFor[Flip_text_none_VT]()},
	{"Flip_text_title_VT", reflect.TypeFor[Flip_text_title_VT]()},
	{"Flip_number_minLength_Number", reflect.TypeFor[Flip_number_minLength_Number]()},
	{"Flip_number_maxLength_Number", reflect.TypeFor[Flip_number_maxLength_Number]()},
	{"Flip_number_pattern_Number", reflect.TypeFor[Flip_number_pattern_Number]()},
	{"Flip_number_format_Number", reflect.TypeFor[Flip_number_format_Number]()},
	{"Flip_number_enum_Number", reflect.TypeFor[Flip_number_enum_Number]()},
	{"Flip_number_const_Number", reflect.TypeFor[Flip_number_const_Number]()},
	{"Flip_number_default_Number", reflect.TypeFor[Flip_number_default_Number]()},
	{"Flip_number_example_Number", reflect.TypeFor[Flip_number_example_Number]()},
	{"Flip_number_examples_Number", reflect.TypeFor[Flip_number_examples_Number]()},
	{"Flip_number_none_Number", reflect.TypeFor[Flip_number_none_Number]()},
	{"Flip_number_title_Number", reflect.TypeFor[Flip_number_title_Number]()},
	{"Flip_bytes_minItems_MyBytes", reflect.TypeFor[Flip_bytes_minItems_MyBytes]()},
	{"Flip_bytes_maxItems_MyBytes", reflect.TypeFor[Flip_bytes_maxItems_MyBytes]()},
	{"Flip_bytes_uniqueItems_MyBytes", reflect.TypeFor[Flip_bytes_uniqueItems_MyBytes]()},
	{"Flip_bytes_enum_MyBytes", reflect.TypeFor[Flip_bytes_enum_MyBytes]()},
	{"Flip_bytes_const_MyBytes", reflect.TypeFor[Flip_bytes_const_MyBytes]()},
	{"Flip_bytes_default_MyBytes", reflect.TypeFor[Flip_bytes_default_MyBytes]()},
	{"Flip_bytes_example_MyBytes", reflect.TypeFor[Flip_bytes_example_MyBytes]()},
	{"Flip_bytes_examples_MyBytes", reflect.TypeFor[Flip_bytes_examples_MyBytes]()},
	{"Flip_bytes_itemsMinimum_MyBytes", reflect.TypeFor[Flip_bytes_itemsMinimum_MyBytes]()},
	{"Flip_bytes_none_MyBytes", reflect.TypeFor[Flip_bytes_none_MyBytes]()},
	{"Flip_bytes_title_MyBytes", reflect.TypeFor[Flip_bytes_title_MyBytes]()},
	{"Flip_bytes_minItems_Blob", reflect.TypeFor[Flip_bytes_minItems_Blob]()},
	{"Flip_bytes_maxItems_Blob", reflect.TypeFor[Flip_bytes_maxItems_Blob]()},
	{"Flip_bytes_uniqueItems_Blob", reflect.TypeFor[Flip_bytes_uniqueItems_Blob]()},
	{"Flip_bytes_enum_Blob", reflect.TypeFor[Flip_bytes_enum_Blob]()},
	{"Flip_bytes_const_Blob", reflect.TypeFor[Flip_bytes_const_Blob]()},
	{"Flip_bytes_default_Blob", reflect.TypeFor[Flip_bytes_default_Blob]()},
	{"Flip_bytes_example_Blob", reflect.TypeFor[Flip_bytes_example_Blob]()},
	{"Flip_bytes_examples_Blob", reflect.TypeFor[Flip_bytes_examples_Blob]()},
	{"Flip_bytes_itemsMinimum_Blob", reflect.TypeFor[Flip_bytes_itemsMinimum_Blob]()},
	{"Flip_bytes_none_Blob", reflect.TypeFor[Flip_bytes_none_Blob]()},
	{"Flip_bytes_title_Blob", reflect.TypeFor[Flip_bytes_title_Blob]()},
	{"Flip_mapvalue_aMinLength_BigIntMap", reflect.TypeFor[Flip_mapvalue_aMinLength_BigIntMap]()},
	{"Flip_mapvalue_aMaxLength_BigIntMap", reflect.TypeFor[Flip_mapvalue_aMaxLength_BigIntMap]()},
	{"Flip_mapvalue_aPattern_BigIntMap", reflect.TypeFor[Flip_mapvalue_aPattern_BigIntMap]()},
	{"Flip_mapvalue_aFormat_BigIntMap", reflect.TypeFor[Flip_mapvalue_aFormat_BigIntMap]()},
	{"Flip_mapvalue_aEnum_BigIntMap", reflect.TypeFor[Flip_mapvalue_aEnum_BigIntMap]()},
	{"Flip_mapvalue_aConst_BigIntMap", reflect.TypeFor[Flip_mapvalue_aConst_BigIntMap]()},
	{"Flip_mapvalue_aDefault_BigIntMap", reflect.TypeFor[Flip_mapvalue_aDefault_BigIntMap]()},
	{"Flip_mapvalue_aExample_BigIntMap", reflect.TypeFor[Flip_mapvalue_aExample_BigIntMap]()},
	{"Flip_mapvalue_aExamples_BigIntMap", reflect.TypeFor[Flip_mapvalue_aExamples_BigIntMap]()},
	{"Flip_mapvalue_none_BigIntMap", reflect.TypeFor[Flip_mapvalue_none_BigIntMap]()},
	{"Flip_mapvalue_aTitle_BigIntMap", reflect.TypeFor[Flip_mapvalue_aTitle_BigIntMap]()},
	{"Flip_mapvalue_aMinLength_PTUMap", reflect.TypeFor[Flip_mapvalue_aMinLength_PTUMap]()},
	{"Flip_mapvalue_aMaxLength_PTUMap", reflect.TypeFor[Flip_mapvalue_aMaxLength_PTUMap]()},
	{"Flip_mapvalue_aPattern_PTUMap", reflect.TypeFor[Flip_mapvalue_aPattern_PTUMap]()},
	{"Flip_mapvalue_aFormat_PTUMap", reflect.TypeFor[Flip_mapvalue_aFormat_PTUMap]()},
	{"Flip_mapvalue_aEnum_PTUMap", reflect.TypeFor[Flip_mapvalue_aEnum_PTUMap]()},
	{"Flip_mapvalue_aConst_PTUMap", reflect.TypeFor[Flip_mapvalue_aConst_PTUMap]()},
	{"Flip_mapvalue_aDefault_PTUMap", reflect.TypeFor[Flip_mapvalue_aDefault_PTUMap]()},
	{"Flip_mapvalue_aExample_PTUMap", reflect.TypeFor[Flip_mapvalue_aExample_PTUMap]()},
	{"Flip_mapvalue_aExamples_PTUMap", reflect.TypeFor[Flip_mapvalue_aExamples_PTUMap]()},
	{"Flip_mapvalue_none_PTUMap", reflect.TypeFor[Flip_mapvalue_none_PTUMap]()},
	{"Flip_mapvalue_aTitle_PTUMap", reflect.TypeFor[Flip_mapvalue_aTitle_PTUMap]()},
	{"Flip_mapvalue_aMinProperties_MixedMap", reflect.TypeFor[Flip_mapvalue_aMinProperties_MixedMap]()},
	{"Flip_mapvalue_aMaxProperties_MixedMap", reflect.TypeFor[Flip_mapvalue_aMaxProperties_MixedMap]()},
	{"Flip_mapvalue_aEnum_MixedMap", reflect.TypeFor[Flip_mapvalue_aEnum_MixedMap]()},
	{"Flip_mapvalue_aConst_MixedMap", reflect.TypeFor[Flip_mapvalue_aConst_MixedMap]()},
	{"Flip_mapvalue_aDefault_MixedMap", reflect.TypeFor[Flip_mapvalue_aDefault_MixedMap]()},
	{"Flip_mapvalue_aExample_MixedMap", reflect.TypeFor[Flip_mapvalue_aExample_MixedMap]()},
	{"Flip_mapvalue_aExamples_MixedMap", reflect.TypeFor[Flip_mapvalue_aExamples_MixedMap]()},
	{"Flip_mapvalue_aaMinimum_MixedMap", reflect.TypeFor[Flip_mapvalue_aaMinimum_MixedMap]()},
	{"Flip_mapvalue_none_MixedMap", reflect.TypeFor[Flip_mapvalue_none_MixedMap]()},
	{"Flip_mapvalue_aTitle_MixedMap", reflect.TypeFor[Flip_mapvalue_aTitle_MixedMap]()},
	{"Blank_additionalProperties_Plain", reflect.TypeFor[Blank_additionalProperties_Plain]()},
	{"Blank_additionalProperties_Embed", reflect.TypeFor[Blank_additionalProperties_Embed]()},
	{"Blank_minProperties_Plain", reflect.TypeFor[Blank_minProperties_Plain]()},
	{"Blank_minProperties_Embed", reflect.TypeFor[Blank_minProperties_Embed]()},
	{"Blank_maxProperties_Plain", reflect.TypeFor[Blank_maxProperties_Plain]()},
	{"Blank_maxProperties_Embed", reflect.TypeFor[Blank_maxProperties_Embed]()},
}

func sortedTagCases(cases []TagCase) []TagCase {
	slices.SortFunc(cases, func(a, b TagCase) int { return strings.Compare(a.Name, b.Name) })
	return cases
}
