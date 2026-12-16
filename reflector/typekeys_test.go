package reflector_test

import (
	"encoding/json"
	"math/big"
	"reflect"
	"testing"

	"github.com/qrotux/wireleaf/internal/corpus"
)

type (
	tkIntMaxLength struct {
		V int `json:"v" maxLength:"3"`
	}
	tkIntPattern struct {
		V int `json:"v" pattern:"^a"`
	}
	tkIntMinItems struct {
		V int `json:"v" minItems:"1"`
	}
	tkStringMinimum struct {
		V string `json:"v" minimum:"3"`
	}
	tkBoolFormat struct {
		V bool `json:"v" format:"x"`
	}
	tkIntDefault struct {
		V int `json:"v" default:"5.5"`
	}
	tkInt8Default struct {
		V int8 `json:"v" default:"300"`
	}
	tkInt64Default struct {
		V int64 `json:"v" default:"9223372036854775808"`
	}
	tkUint64Default struct {
		V uint64 `json:"v" default:"18446744073709551615"`
	}
	tkUint8Example struct {
		V uint8 `json:"v" example:"-1"`
	}
	tkIntExamples struct {
		V int `json:"v" examples:"[1,\"a\"]"`
	}
	tkItemsPattern struct {
		V []int `json:"v" items.pattern:"x"`
	}
	tkLevelMinimum struct {
		V corpus.Level `json:"v" minimum:"1"`
	}
	tkNumberMinLength struct {
		V json.Number `json:"v" minLength:"1"`
	}
	tkStructMinimum struct {
		V tkLeaf `json:"v" minimum:"1"`
	}
	tkLeaf struct {
		A int `json:"a"`
	}
	tkIntFormat struct {
		V int `json:"v" format:"int32"`
	}
	tkAnyMinimum struct {
		V any `json:"v" minimum:"1"`
	}
	tkStringDefault struct {
		V string `json:"v" default:"5"`
	}
	tkLevelPattern struct {
		V corpus.Level `json:"v" pattern:"^a"`
	}
	tkBlank struct {
		_ struct{} `minimum:"1"`
		A int      `json:"a"`
	}
	tkBytesItems struct {
		V []corpus.MyByte `json:"v" items.minimum:"1"`
	}
	tkStringItems struct {
		V string `json:"v" items.pattern:"x"`
	}
	tkIntValues struct {
		V int `json:"v" additionalProperties.minimum:"1"`
	}
	tkStructValues struct {
		V tkLeaf `json:"v" additionalProperties.minimum:"1"`
	}
	tkNestedItems struct {
		V [][]string `json:"v" items.items.items.pattern:"x"`
	}
	tkIntsItems struct {
		V []int `json:"v" items.minimum:"1"`
	}
	tkAnyItems struct {
		V any `json:"v" items.minimum:"1"`
	}
	tkStringOptionDefault struct {
		V int `json:"v,string" default:"5.5"`
	}
	tkStringOptionMinItems struct {
		V int `json:"v,string" minItems:"1"`
	}
	tkInt64Examples struct {
		V int64 `json:"v" examples:"[9223372036854775807]"`
	}
	tkUint64Examples struct {
		V uint64 `json:"v" examples:"[18446744073709551615]"`
	}
	tkInt64DefaultLow struct {
		V int64 `json:"v" default:"-9223372036854775809"`
	}
	tkIntDefaultWord struct {
		V int `json:"v" default:"abc"`
	}
	tkIntConstWord struct {
		V int `json:"v" const:"x"`
	}
	tkPtrIntMaxLength struct {
		V *int `json:"v" maxLength:"3"`
	}
	tkFloatNaN struct {
		V float64 `json:"v" default:"NaN"`
	}
	tkFloatInf struct {
		V float64 `json:"v" example:"Inf"`
	}
	tkFloat32Default struct {
		V float32 `json:"v" default:"1e39"`
	}
	tkFloat64DefaultWide struct {
		V float64 `json:"v" default:"1e400"`
	}
	tkFloat32ConstWide struct {
		V float32 `json:"v" const:"1e400"`
	}
	tkFloat64ExampleWide struct {
		V float64 `json:"v" example:"-1e400"`
	}
	tkFloat64StringDefaultWide struct {
		V float64 `json:"v,string" default:"1e400"`
	}
	// tkStrInt is written as a string or an integer.
	tkStrInt        int
	tkStrIntMinimum struct {
		V tkStrInt `json:"v" minimum:"1"`
	}
	// tkRec and tkKids reach their own definition while it is being built.
	tkRec struct {
		Next *tkRec `json:"next" additionalProperties.minimum:"1"`
	}
	tkKids struct {
		Kids []tkKids `json:"kids" items.additionalProperties.minimum:"1"`
	}
	tkRecItems struct {
		Next *tkRecItems `json:"next" items.minimum:"1"`
	}
	tkStringsPattern struct {
		V []string `json:"v" pattern:"^a"`
	}
	tkIntsPattern struct {
		V []int `json:"v" pattern:"^a"`
	}
	tkStringValuesMaxLength struct {
		V map[string]string `json:"v" maxLength:"3"`
	}
	tkNestedStringsPattern struct {
		V [][]string `json:"v" items.pattern:"^a"`
	}
)

func (tkStrInt) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["string","integer"]}`), nil
}

// TestTypeKeys pins that a tag is judged by the JSON type its node is
// written as: a keyword of another type, and a value of another type or out
// of the Go kind's range, are errors; a node with no type takes any keyword.
func TestTypeKeys(t *testing.T) {
	const tail = ", the JSON type the field is written as"
	prop := func(holder, node string) string {
		return `{"` + holder + `":{"type":"object","properties":{"v":` + node + `},"required":["v"]}}`
	}
	checkReaches(t, []reachCase{
		{"maxLength on an integer", roots(reflect.TypeFor[tkIntMaxLength]()),
			"reflector: tkIntMaxLength.v: tag maxLength does not apply to an integer" + tail, true},
		{"pattern on an integer", roots(reflect.TypeFor[tkIntPattern]()),
			"reflector: tkIntPattern.v: tag pattern does not apply to an integer" + tail, true},
		{"minItems on an integer", roots(reflect.TypeFor[tkIntMinItems]()),
			"reflector: tkIntMinItems.v: tag minItems does not apply to an integer" + tail, true},
		{"minimum on a string", roots(reflect.TypeFor[tkStringMinimum]()),
			"reflector: tkStringMinimum.v: tag minimum does not apply to a string" + tail, true},
		{"format on a boolean", roots(reflect.TypeFor[tkBoolFormat]()),
			"reflector: tkBoolFormat.v: tag format does not apply to a boolean" + tail, true},
		{"fractional default on an integer", roots(reflect.TypeFor[tkIntDefault]()),
			"reflector: tkIntDefault.v: tag default value 5.5 is not an integer" + tail, true},
		{"default out of int8", roots(reflect.TypeFor[tkInt8Default]()),
			"reflector: tkInt8Default.v: tag default value 300 is out of range for int8", true},
		{"default out of int64", roots(reflect.TypeFor[tkInt64Default]()),
			"reflector: tkInt64Default.v: tag default value 9223372036854775808 is out of range for int64", true},
		{"negative example on uint8", roots(reflect.TypeFor[tkUint8Example]()),
			"reflector: tkUint8Example.v: tag example value -1 is out of range for uint8", true},
		{"string among examples of an integer", roots(reflect.TypeFor[tkIntExamples]()),
			`reflector: tkIntExamples.v: tag examples value "a" is not an integer` + tail, true},
		{"items pattern on integers", roots(reflect.TypeFor[tkItemsPattern]()),
			"reflector: tkItemsPattern.v: tag items.pattern does not apply to an integer" + tail, true},
		// Level's value MarshalText writes a string, whatever its int kind.
		{"minimum on a text marshaler", roots(reflect.TypeFor[tkLevelMinimum]()),
			"reflector: tkLevelMinimum.v: tag minimum does not apply to a string" + tail, true},
		{"minLength on json.Number", roots(reflect.TypeFor[tkNumberMinLength]()),
			"reflector: tkNumberMinLength.v: tag minLength does not apply to a number" + tail, true},
		// A $ref is judged by its definition's type.
		{"minimum on a struct reference", roots(reflect.TypeFor[tkStructMinimum]()),
			"reflector: tkStructMinimum.v: tag minimum does not apply to an object" + tail, true},
		{"blank field configuring an object", roots(reflect.TypeFor[tkBlank]()),
			"reflector: tkBlank._: tag minimum does not apply to an object" + tail, true},
		// A prefixed key is judged where its prefix stops: a node of that
		// type with no such element.
		{"items tag on a byte slice written as a string", roots(reflect.TypeFor[tkBytesItems]()),
			"reflector: tkBytesItems.v: tag items.minimum does not apply to a string" + tail, true},
		{"items tag on a string", roots(reflect.TypeFor[tkStringItems]()),
			"reflector: tkStringItems.v: tag items.pattern does not apply to a string" + tail, true},
		{"additionalProperties tag on an integer", roots(reflect.TypeFor[tkIntValues]()),
			"reflector: tkIntValues.v: tag additionalProperties.minimum does not apply to an integer" + tail, true},
		{"additionalProperties tag on a struct reference", roots(reflect.TypeFor[tkStructValues]()),
			"reflector: tkStructValues.v: tag additionalProperties.minimum does not apply to an object" + tail, true},
		{"items tag below the innermost array", roots(reflect.TypeFor[tkNestedItems]()),
			"reflector: tkNestedItems.v: tag items.items.items.pattern does not apply to a string" + tail, true},
		// A ,string field's default is read by the kind, then quoted.
		{",string default of the wrong type", roots(reflect.TypeFor[tkStringOptionDefault]()),
			"reflector: tkStringOptionDefault.v: tag default value 5.5 is not an integer" + tail, true},
		{",string field takes string keywords only", roots(reflect.TypeFor[tkStringOptionMinItems]()),
			"reflector: tkStringOptionMinItems.v: tag minItems does not apply to a string" + tail, true},
		// The raw text is range-checked, not a float64 rounding of it.
		{"default below int64", roots(reflect.TypeFor[tkInt64DefaultLow]()),
			"reflector: tkInt64DefaultLow.v: tag default value -9223372036854775809 is out of range for int64", true},
		{"default that is no integer", roots(reflect.TypeFor[tkIntDefaultWord]()),
			`reflector: tkIntDefaultWord.v: tag default value "abc" is not an integer` + tail, true},
		{"const that is no integer", roots(reflect.TypeFor[tkIntConstWord]()),
			`reflector: tkIntConstWord.v: tag const value "x" is not an integer` + tail, true},
		// JSON writes no NaN or Inf, and a float32 holds no 1e39.
		{"NaN default", roots(reflect.TypeFor[tkFloatNaN]()),
			`reflector: tkFloatNaN.v: tag default value "NaN" is not a number` + tail, true},
		{"Inf example", roots(reflect.TypeFor[tkFloatInf]()),
			`reflector: tkFloatInf.v: tag example value "Inf" is not a number` + tail, true},
		{"default out of float32", roots(reflect.TypeFor[tkFloat32Default]()),
			"reflector: tkFloat32Default.v: tag default value 1e39 is out of range for float32", true},
		// A text beyond float64 is named by the kind, as an enum part is.
		{"default out of float64", roots(reflect.TypeFor[tkFloat64DefaultWide]()),
			"reflector: tkFloat64DefaultWide.v: tag default value 1e400 is out of range for float64", true},
		{"const out of float32", roots(reflect.TypeFor[tkFloat32ConstWide]()),
			"reflector: tkFloat32ConstWide.v: tag const value 1e400 is out of range for float32", true},
		{"example below float64", roots(reflect.TypeFor[tkFloat64ExampleWide]()),
			"reflector: tkFloat64ExampleWide.v: tag example value -1e400 is out of range for float64", true},
		{",string default out of float64", roots(reflect.TypeFor[tkFloat64StringDefaultWide]()),
			"reflector: tkFloat64StringDefaultWide.v: tag default value 1e400 is out of range for float64", true},
		// The article names the first type besides null.
		{"maxLength on a pointer to an integer", roots(reflect.TypeFor[tkPtrIntMaxLength]()),
			"reflector: tkPtrIntMaxLength.v: tag maxLength does not apply to an integer" + tail, true},
		// A definition still being built is judged by its Go kind.
		{"additionalProperties tag on a recursive struct", roots(reflect.TypeFor[tkRec]()),
			"reflector: tkRec.next: tag additionalProperties.minimum does not apply to an object" + tail, true},
		{"items tag below a recursive struct element", roots(reflect.TypeFor[tkKids]()),
			"reflector: tkKids.kids: tag items.additionalProperties.minimum does not apply to an object" + tail, true},
		{"items tag on a recursive struct", roots(reflect.TypeFor[tkRecItems]()),
			"reflector: tkRecItems.next: tag items.minimum does not apply to an object" + tail, true},
		// A keyword the elements take names the key that reaches them.
		{"pattern on an array of strings", roots(reflect.TypeFor[tkStringsPattern]()),
			"reflector: tkStringsPattern.v: tag pattern does not apply to an array" + tail + "; put it on the elements with items.pattern", true},
		{"pattern on an array of integers", roots(reflect.TypeFor[tkIntsPattern]()),
			"reflector: tkIntsPattern.v: tag pattern does not apply to an array" + tail, true},
		{"maxLength on a map of strings", roots(reflect.TypeFor[tkStringValuesMaxLength]()),
			"reflector: tkStringValuesMaxLength.v: tag maxLength does not apply to an object" + tail + "; put it on the elements with additionalProperties.maxLength", true},
		{"items pattern on an array of arrays", roots(reflect.TypeFor[tkNestedStringsPattern]()),
			"reflector: tkNestedStringsPattern.v: tag items.pattern does not apply to an array" + tail + "; put it on the elements with items.items.pattern", true},

		// The Format Registry defines int32 for numbers.
		{"format on an integer", roots(reflect.TypeFor[tkIntFormat]()),
			prop("tkIntFormat", `{"type":"integer","minimum":-2147483648,"maximum":2147483647,"format":"int32"}`), false},
		// Read exactly, not through a float64.
		{"largest uint64 default", roots(reflect.TypeFor[tkUint64Default]()),
			prop("tkUint64Default", `{"type":"integer","minimum":0,"format":"uint64","default":18446744073709551615}`), false},
		{"largest int64 among examples", roots(reflect.TypeFor[tkInt64Examples]()),
			prop("tkInt64Examples", `{"type":"integer","format":"int64","examples":[9223372036854775807]}`), false},
		{"largest uint64 among examples", roots(reflect.TypeFor[tkUint64Examples]()),
			prop("tkUint64Examples", `{"type":"integer","minimum":0,"format":"uint64","examples":[18446744073709551615]}`), false},
		// A node of several types takes a keyword of any of them.
		{"minimum on a string or integer", roots(reflect.TypeFor[tkStrIntMinimum]()),
			`{"tkStrInt":{"type":["string","integer"]},` +
				`"tkStrIntMinimum":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/tkStrInt","minimum":1}},"required":["v"]}}`, false},
		{"items tag on an array", roots(reflect.TypeFor[tkIntsItems]()),
			prop("tkIntsItems", `{"type":["array","null"],"items":{"type":"integer","minimum":1,"format":"int64"}}`), false},
		{"items tag on a node with no type", roots(reflect.TypeFor[tkAnyItems]()),
			prop("tkAnyItems", `{}`), false},
		{"minimum on a node with no type", roots(reflect.TypeFor[tkAnyMinimum]()),
			prop("tkAnyMinimum", `{"minimum":1}`), false},
		{"numeric default on a string", roots(reflect.TypeFor[tkStringDefault]()),
			prop("tkStringDefault", `{"type":"string","default":"5"}`), false},
		{"pattern on a text marshaler", roots(reflect.TypeFor[tkLevelPattern]()),
			prop("tkLevelPattern", `{"type":"string","pattern":"^a"}`), false},
	})
}

type (
	teIntPtr struct {
		V *int `json:"v" enum:"1,2"`
	}
	teBool struct {
		V bool `json:"v" enum:"true,false"`
	}
	teIntWords struct {
		V int `json:"v" enum:"x,y"`
	}
	teIntMixed struct {
		V int `json:"v" enum:"1,x"`
	}
	teIntSpaced struct {
		V int `json:"v" enum:"1, 2"`
	}
	teUint8 struct {
		V uint8 `json:"v" enum:"1,-2,300"`
	}
	teFloat32 struct {
		V float32 `json:"v" enum:"1.5,2"`
	}
	teLevel struct {
		V corpus.Level `json:"v" enum:"1,2"`
	}
	teRef struct {
		S Inner `json:"s" enum:"a"`
	}
	teItems struct {
		V []int `json:"v" items.enum:"1,2"`
	}
	teStringOption struct {
		V int `json:"v,string" enum:"1,2"`
	}
	teStringOptionWord struct {
		V int `json:"v,string" enum:"x"`
	}
	teArrayJSON struct {
		V []int `json:"v" enum:"[[1,2]]"`
	}
	teArrayWords struct {
		V []string `json:"v" enum:"a,b"`
	}
	teRefTag struct {
		V int `json:"v" ref:"#/components/schemas/X" enum:"1"`
	}
	teRefTagDefinitions struct {
		V int `json:"v" ref:"#/definitions/X" enum:"1"`
	}
	teRefTagItems struct {
		V []int `json:"v" items.ref:"#/definitions/X" items.enum:"1"`
	}
	teRefTagString struct {
		V int `json:"v,string" ref:"#/definitions/X" enum:"1"`
	}
	teMapWords struct {
		V map[string]string `json:"v" enum:"a,b"`
	}
	teNestedItemsInts struct {
		V [][]int `json:"v" items.enum:"1,2"`
	}
	teInts struct {
		V []int `json:"v" enum:"1,2"`
	}
	teStringsNumber struct {
		V []string `json:"v" enum:"1,x"`
	}
	teBools struct {
		V []bool `json:"v" enum:"x"`
	}
	teIntValues struct {
		V map[string]int `json:"v" enum:"1"`
	}
	teJSONWrongType struct {
		V int `json:"v" enum:"[1,\"a\"]"`
	}
	teBigInt struct {
		V *big.Int `json:"v" enum:"99999999999999999999"`
	}
	teBigIntJSON struct {
		V *big.Int `json:"v" enum:"[99999999999999999999]"`
	}
	teInt64JSON struct {
		V int64 `json:"v" enum:"[99999999999999999999]"`
	}
	teInt64Wide struct {
		V int64 `json:"v" enum:"99999999999999999999"`
	}
	teInt8Wide struct {
		V int8 `json:"v" enum:"1,300"`
	}
	teFloat64Wide struct {
		V float64 `json:"v" enum:"1,1e400"`
	}
	teBoolPtrTwice struct {
		V *bool `json:"v" enum:"1,true"`
	}
	teIntTwice struct {
		V int `json:"v" enum:"1,01"`
	}
	teFloatTwice struct {
		V float64 `json:"v" enum:"1,1.0"`
	}
	teFloatZeroTwice struct {
		V float64 `json:"v" enum:"0,-0"`
	}
	teStringJSONTwice struct {
		V string `json:"v" enum:"[\"a\",\"a\"]"`
	}
	teItemsBoolTwice struct {
		V []bool `json:"v" items.enum:"t,true"`
	}
	teStringOptionTwice struct {
		V int `json:"v,string" enum:"1,+1"`
	}
)

// TestEnumByNodeType pins that an enum tag is read by the JSON type the field
// is written as: a JSON array as written, else each part of a comma list
// parsed by that type and the Go kind's range, and that a $ref takes none.
func TestEnumByNodeType(t *testing.T) {
	const tail = ", the JSON type the field is written as"
	const (
		items  = "; put the values on the elements with items.enum"
		values = "; put the values on the elements with additionalProperties.enum"
	)
	prop := func(holder, node string) string {
		return `{"` + holder + `":{"type":"object","properties":{"v":` + node + `},"required":["v"]}}`
	}
	checkReaches(t, []reachCase{
		{"pointer to an integer", roots(reflect.TypeFor[teIntPtr]()),
			prop("teIntPtr", `{"type":["integer","null"],"enum":[1,2,null],"format":"int64"}`), false},
		{"boolean", roots(reflect.TypeFor[teBool]()),
			prop("teBool", `{"type":"boolean","enum":[true,false]}`), false},
		{"words on an integer", roots(reflect.TypeFor[teIntWords]()),
			`reflector: teIntWords.v: tag enum value "x" is not an integer` + tail, true},
		{"a word among integers", roots(reflect.TypeFor[teIntMixed]()),
			`reflector: teIntMixed.v: tag enum value "x" is not an integer` + tail, true},
		// A comma list's parts are not trimmed.
		{"a spaced part", roots(reflect.TypeFor[teIntSpaced]()),
			`reflector: teIntSpaced.v: tag enum value " 2" is not an integer` + tail, true},
		{"out of uint8", roots(reflect.TypeFor[teUint8]()),
			"reflector: teUint8.v: tag enum value -2 is out of range for uint8", true},
		{"float32", roots(reflect.TypeFor[teFloat32]()),
			prop("teFloat32", `{"type":"number","enum":[1.5,2]}`), false},
		{"text marshaler of an int kind", roots(reflect.TypeFor[teLevel]()),
			prop("teLevel", `{"type":"string","enum":["1","2"]}`), false},
		{"struct reference", roots(reflect.TypeFor[teRef]()),
			"reflector: teRef.s: tag enum cannot constrain a $ref to Inner; put the constraint on Inner itself", true},
		{"items", roots(reflect.TypeFor[teItems]()),
			prop("teItems", `{"type":["array","null"],"items":{"type":"integer","enum":[1,2],"format":"int64"}}`), false},
		{",string integer", roots(reflect.TypeFor[teStringOption]()),
			prop("teStringOption", `{"type":"string","enum":["1","2"]}`), false},
		{",string word", roots(reflect.TypeFor[teStringOptionWord]()),
			`reflector: teStringOptionWord.v: tag enum value "x" is not an integer` + tail, true},
		{"JSON array on an array", roots(reflect.TypeFor[teArrayJSON]()),
			prop("teArrayJSON", `{"type":["array","null"],"enum":[[1,2],null]}`), false},
		{"comma list on an array", roots(reflect.TypeFor[teArrayWords]()),
			`reflector: teArrayWords.v: tag enum value "a" is not an array` + tail + items, true},
		{"comma list on an object", roots(reflect.TypeFor[teMapWords]()),
			`reflector: teMapWords.v: tag enum value "a" is not an object` + tail + values, true},
		// The hint names the key that reaches the elements, and only when they
		// read the value.
		{"items comma list on an array of arrays", roots(reflect.TypeFor[teNestedItemsInts]()),
			`reflector: teNestedItemsInts.v: tag items.enum value "1" is not an array` + tail + "; put the values on the elements with items.items.enum", true},
		{"comma list on an array of integers", roots(reflect.TypeFor[teInts]()),
			`reflector: teInts.v: tag enum value "1" is not an array` + tail + items, true},
		{"number on an array of strings", roots(reflect.TypeFor[teStringsNumber]()),
			`reflector: teStringsNumber.v: tag enum value "1" is not an array` + tail + items, true},
		{"word on an array of booleans", roots(reflect.TypeFor[teBools]()),
			`reflector: teBools.v: tag enum value "x" is not an array` + tail, true},
		{"comma list on a map of integers", roots(reflect.TypeFor[teIntValues]()),
			`reflector: teIntValues.v: tag enum value "1" is not an object` + tail + values, true},
		// A ref tag writes a $ref too, named by the tag's target.
		{"ref tag", roots(reflect.TypeFor[teRefTag]()),
			"reflector: teRefTag.v: tag enum cannot constrain a $ref to X; put the constraint on X itself", true},
		{"ref tag in definitions form", roots(reflect.TypeFor[teRefTagDefinitions]()),
			"reflector: teRefTagDefinitions.v: tag enum cannot constrain a $ref to X; put the constraint on X itself", true},
		{"items ref tag", roots(reflect.TypeFor[teRefTagItems]()),
			"reflector: teRefTagItems.v: tag items.enum cannot constrain a $ref to X; put the constraint on X itself", true},
		{",string ref tag", roots(reflect.TypeFor[teRefTagString]()),
			"reflector: teRefTagString.v: tag enum cannot constrain a $ref to X; put the constraint on X itself", true},
		{"JSON array value of another type", roots(reflect.TypeFor[teJSONWrongType]()),
			`reflector: teJSONWrongType.v: tag enum value "a" is not an integer` + tail, true},
		// big.Int has no integer kind to bound it: a wide literal is kept
		// exactly, from a comma list and a JSON array alike.
		{"wide integer on big.Int", roots(reflect.TypeFor[teBigInt]()),
			prop("teBigInt", `{"type":["integer","null"],"enum":[99999999999999999999,null]}`), false},
		{"wide JSON integer on big.Int", roots(reflect.TypeFor[teBigIntJSON]()),
			prop("teBigIntJSON", `{"type":["integer","null"],"enum":[99999999999999999999,null]}`), false},
		{"wide JSON integer on int64", roots(reflect.TypeFor[teInt64JSON]()),
			"reflector: teInt64JSON.v: tag enum value 99999999999999999999 is out of range for int64", true},
		// A sized signed kind keeps its range on the comma list too.
		{"wide integer on int64", roots(reflect.TypeFor[teInt64Wide]()),
			"reflector: teInt64Wide.v: tag enum value 99999999999999999999 is out of range for int64", true},
		{"out of int8", roots(reflect.TypeFor[teInt8Wide]()),
			"reflector: teInt8Wide.v: tag enum value 300 is out of range for int8", true},
		{"out of float64", roots(reflect.TypeFor[teFloat64Wide]()),
			"reflector: teFloat64Wide.v: tag enum value 1e400 is out of range for float64", true},
		// Values are compared as JSON writes them, after each is parsed.
		{"bool twice", roots(reflect.TypeFor[teBoolPtrTwice]()),
			"reflector: teBoolPtrTwice.v: tag enum lists true twice", true},
		{"integer twice", roots(reflect.TypeFor[teIntTwice]()),
			"reflector: teIntTwice.v: tag enum lists 1 twice", true},
		{"number twice", roots(reflect.TypeFor[teFloatTwice]()),
			"reflector: teFloatTwice.v: tag enum lists 1 twice", true},
		// JSON writes -0, but it equals 0.
		{"signed zero twice", roots(reflect.TypeFor[teFloatZeroTwice]()),
			"reflector: teFloatZeroTwice.v: tag enum lists 0 twice", true},
		{"JSON string twice", roots(reflect.TypeFor[teStringJSONTwice]()),
			`reflector: teStringJSONTwice.v: tag enum lists "a" twice`, true},
		{"items bool twice", roots(reflect.TypeFor[teItemsBoolTwice]()),
			"reflector: teItemsBoolTwice.v: tag items.enum lists true twice", true},
		{",string integer twice", roots(reflect.TypeFor[teStringOptionTwice]()),
			"reflector: teStringOptionTwice.v: tag enum lists 1 twice", true},
	})
}

type (
	ikInt8Max struct {
		V int8 `json:"v" maximum:"1000"`
	}
	ikInt8Min struct {
		V int8 `json:"v" minimum:"-129"`
	}
	ikUint8Min struct {
		V uint8 `json:"v" minimum:"-1"`
	}
	ikUint16ExclMin struct {
		V uint16 `json:"v" exclusiveMinimum:"-2"`
	}
	ikInt8ExclMax struct {
		V int8 `json:"v" exclusiveMaximum:"128"`
	}
	ikInt8ExclMaxPast struct {
		V int8 `json:"v" exclusiveMaximum:"129"`
	}
	ikInt8ExclMaxFraction struct {
		V int8 `json:"v" exclusiveMaximum:"128.5"`
	}
	ikInt8ExclMin struct {
		V int8 `json:"v" exclusiveMinimum:"-129"`
	}
	ikUint8ExclMin struct {
		V uint8 `json:"v" exclusiveMinimum:"-1"`
	}
	ikInt64ExclMax struct {
		V int64 `json:"v" exclusiveMaximum:"9223372036854775808"`
	}
	ikInt64ExclMaxExp struct {
		V int64 `json:"v" exclusiveMaximum:"9.223372036854775808e18"`
	}
	ikInt64ExclMaxPast struct {
		V int64 `json:"v" exclusiveMaximum:"9223372036854775809"`
	}
	ikInt64ExclMinPast struct {
		V int64 `json:"v" exclusiveMinimum:"-9223372036854775809"`
	}
	ikUint64ExclMax struct {
		V uint64 `json:"v" exclusiveMaximum:"18446744073709551616"`
	}
	ikInt64Below struct {
		V int64 `json:"v" maximum:"9223372036854774784"`
	}
	ikInt8Fraction struct {
		V int8 `json:"v" maximum:"127.5"`
	}
	ikInt8NaN struct {
		V int8 `json:"v" maximum:"NaN"`
	}
	ikInt64Exp struct {
		V int64 `json:"v" maximum:"1e19"`
	}
	ikInt64Max struct {
		V int64 `json:"v" maximum:"9223372036854775807"`
	}
	ikInt64Min struct {
		V int64 `json:"v" minimum:"-9223372036854775808"`
	}
	ikUint64Max struct {
		V uint64 `json:"v" maximum:"18446744073709551615"`
	}
	ikIntExp struct {
		V int `json:"v" maximum:"1e19"`
	}
	ikInt8Tighter struct {
		V int8 `json:"v" maximum:"100"`
	}
	ikInt8Email struct {
		V int8 `json:"v" format:"email"`
	}
	ikInt8Wider struct {
		V int8 `json:"v" format:"int64"`
	}
	ikUint8Signed struct {
		V uint8 `json:"v" format:"int8"`
	}
	ikInt8Clear struct {
		V int8 `json:"v" format:"-"`
	}
	ikInt16Unsigned struct {
		V int16 `json:"v" format:"uint16"`
	}
	ikInt64Unsigned struct {
		V int64 `json:"v" format:"uint64"`
	}
	ikInt64Narrow struct {
		V int64 `json:"v" format:"int32"`
	}
	ikIntDouble struct {
		V int `json:"v" format:"double-int"`
	}
	ikUint32Narrow struct {
		V uint32 `json:"v" format:"uint16"`
	}
	ikItems struct {
		V []int8 `json:"v" items.maximum:"1000"`
	}
	ikInt32Uint16 struct {
		V int32 `json:"v" format:"uint16"`
	}
	ikInt64DoubleInt struct {
		V int64 `json:"v" format:"double-int"`
	}
	ikInt64Int64 struct {
		V int64 `json:"v" format:"int64"`
	}
	ikUint64Uint64 struct {
		V uint64 `json:"v" format:"uint64"`
	}
	ikFormatMaxPast struct {
		V int32 `json:"v" format:"uint16" maximum:"70000"`
	}
	ikFormatMinPast struct {
		V int64 `json:"v" format:"double-int" minimum:"-9007199254740992"`
	}
	ikFormatMax struct {
		V int32 `json:"v" format:"uint16" maximum:"100"`
	}
	ikFormatExclMin struct {
		V int32 `json:"v" format:"uint16" exclusiveMinimum:"-1"`
	}
	ikItemsFormat struct {
		V []int16 `json:"v" items.format:"uint8"`
	}
	ikColFormat struct {
		V ikCol `json:"v" format:"uint8"`
	}
	ikColFormatMax struct {
		V ikCol `json:"v" format:"uint8" maximum:"300"`
	}
	ikRefFormat struct {
		V int32 `json:"v" ref:"Other" format:"uint16"`
	}
	ikValues struct {
		V map[string]uint16 `json:"v" additionalProperties.format:"int8"`
	}
	ikPtr struct {
		V *int8 `json:"v" maximum:"1000"`
	}
	tkSmall int8
	ikNamed struct {
		V tkSmall `json:"v" maximum:"1000"`
	}
	// ikCol has an Enum, which makes it a definition the field refers to.
	ikCol    uint16
	ikColMax struct {
		V ikCol `json:"v" maximum:"70000"`
	}
	ikFloat struct {
		V float64 `json:"v" maximum:"1e300"`
	}
	ikNumber struct {
		V json.Number `json:"v" format:"email"`
	}
)

func (ikCol) Enum() []any { return []any{1, 2} }

// TestIntegerKindTags pins that a bound or format tag on a Go integer kind
// may only tighten what the kind derives: a bound is judged on the float64
// the document writes, a format by the Format Registry range it names.
func TestIntegerKindTags(t *testing.T) {
	const fmtTail = " is not an integer format within the range of "
	prop := func(holder, node string) string {
		return `{"` + holder + `":{"type":"object","properties":{"v":` + node + `},"required":["v"]}}`
	}
	checkReaches(t, []reachCase{
		{"maximum above int8", roots(reflect.TypeFor[ikInt8Max]()),
			"reflector: ikInt8Max.v: tag maximum value 1000 is out of range for int8", true},
		{"minimum below int8", roots(reflect.TypeFor[ikInt8Min]()),
			"reflector: ikInt8Min.v: tag minimum value -129 is out of range for int8", true},
		{"negative minimum on uint8", roots(reflect.TypeFor[ikUint8Min]()),
			"reflector: ikUint8Min.v: tag minimum value -1 is out of range for uint8", true},
		// An exclusive bound may sit one outside the range, no further.
		{"exclusiveMinimum two below uint16", roots(reflect.TypeFor[ikUint16ExclMin]()),
			"reflector: ikUint16ExclMin.v: tag exclusiveMinimum value -2 is out of range for uint16", true},
		{"exclusiveMaximum two past int8", roots(reflect.TypeFor[ikInt8ExclMaxPast]()),
			"reflector: ikInt8ExclMaxPast.v: tag exclusiveMaximum value 129 is out of range for int8", true},
		{"fractional exclusiveMaximum past int8", roots(reflect.TypeFor[ikInt8ExclMaxFraction]()),
			"reflector: ikInt8ExclMaxFraction.v: tag exclusiveMaximum value 128.5 is out of range for int8", true},
		// Judged by its text, not by its float64, which is 2^63.
		{"exclusiveMaximum two past int64", roots(reflect.TypeFor[ikInt64ExclMaxPast]()),
			"reflector: ikInt64ExclMaxPast.v: tag exclusiveMaximum value 9223372036854775809 is out of range for int64", true},
		{"fractional maximum past int8", roots(reflect.TypeFor[ikInt8Fraction]()),
			"reflector: ikInt8Fraction.v: tag maximum value 127.5 is out of range for int8", true},
		// A non-finite bound is refused before the kind's range is asked.
		{"NaN maximum on int8", roots(reflect.TypeFor[ikInt8NaN]()),
			"reflector: ikInt8NaN.v: tag maximum value NaN is not a finite number", true},
		{"exponent maximum above int64", roots(reflect.TypeFor[ikInt64Exp]()),
			"reflector: ikInt64Exp.v: tag maximum value 1e19 is out of range for int64", true},
		{"exponent maximum above int", roots(reflect.TypeFor[ikIntExp]()),
			"reflector: ikIntExp.v: tag maximum value 1e19 is out of range for int", true},
		{"email format on int8", roots(reflect.TypeFor[ikInt8Email]()),
			`reflector: ikInt8Email.v: tag format value "email"` + fmtTail + "int8; use int8", true},
		{"wider format on int8", roots(reflect.TypeFor[ikInt8Wider]()),
			`reflector: ikInt8Wider.v: tag format value "int64"` + fmtTail + "int8; use int8", true},
		{"signed format on uint8", roots(reflect.TypeFor[ikUint8Signed]()),
			`reflector: ikUint8Signed.v: tag format value "int8"` + fmtTail + "uint8; use uint8", true},
		// "-" clears the derived format, which loosens it.
		{"cleared format on int8", roots(reflect.TypeFor[ikInt8Clear]()),
			`reflector: ikInt8Clear.v: tag format value "-"` + fmtTail + "int8; use int8", true},
		{"unsigned format on int16", roots(reflect.TypeFor[ikInt16Unsigned]()),
			`reflector: ikInt16Unsigned.v: tag format value "uint16"` + fmtTail + "int16; use int8, int16 or uint8", true},
		{"uint64 format on int64", roots(reflect.TypeFor[ikInt64Unsigned]()),
			`reflector: ikInt64Unsigned.v: tag format value "uint64"` + fmtTail +
				"int64; use int8, int16, int32, int64, uint8, uint16, uint32 or double-int", true},
		{"items maximum above int8", roots(reflect.TypeFor[ikItems]()),
			"reflector: ikItems.v: tag items.maximum value 1000 is out of range for int8", true},
		{"additionalProperties format on uint16", roots(reflect.TypeFor[ikValues]()),
			`reflector: ikValues.v: tag additionalProperties.format value "int8"` + fmtTail + "uint16; use uint8 or uint16", true},
		{"maximum above a pointer's int8", roots(reflect.TypeFor[ikPtr]()),
			"reflector: ikPtr.v: tag maximum value 1000 is out of range for int8", true},
		{"maximum above a named int8", roots(reflect.TypeFor[ikNamed]()),
			"reflector: ikNamed.v: tag maximum value 1000 is out of range for int8", true},
		{"maximum above a uint16 definition", roots(reflect.TypeFor[ikColMax]()),
			"reflector: ikColMax.v: tag maximum value 70000 is out of range for uint16", true},
		// A format tag's range bounds the bound tags beside it.
		{"maximum above a uint16 format", roots(reflect.TypeFor[ikFormatMaxPast]()),
			"reflector: ikFormatMaxPast.v: tag maximum value 70000 is out of range for uint16", true},
		{"minimum below a double-int format", roots(reflect.TypeFor[ikFormatMinPast]()),
			"reflector: ikFormatMinPast.v: tag minimum value -9007199254740992 is out of range for double-int", true},
		{"maximum above a uint8 format beside a definition", roots(reflect.TypeFor[ikColFormatMax]()),
			"reflector: ikColFormatMax.v: tag maximum value 300 is out of range for uint8", true},

		// A bound inside the range replaces the derived one.
		{"maximum inside int8", roots(reflect.TypeFor[ikInt8Tighter]()),
			prop("ikInt8Tighter", `{"type":"integer","minimum":-128,"maximum":100,"format":"int8"}`), false},
		{"exclusiveMaximum one past int8", roots(reflect.TypeFor[ikInt8ExclMax]()),
			prop("ikInt8ExclMax", `{"type":"integer","minimum":-128,"maximum":127,"exclusiveMaximum":128,"format":"int8"}`), false},
		{"exclusiveMinimum one below int8", roots(reflect.TypeFor[ikInt8ExclMin]()),
			prop("ikInt8ExclMin", `{"type":"integer","minimum":-128,"maximum":127,"exclusiveMinimum":-129,"format":"int8"}`), false},
		{"exclusiveMinimum one below uint8", roots(reflect.TypeFor[ikUint8ExclMin]()),
			prop("ikUint8ExclMin", `{"type":"integer","minimum":0,"maximum":255,"exclusiveMinimum":-1,"format":"uint8"}`), false},
		// 2^63 and 2^64 are exact as a float64, written in their shortest form.
		{"exclusiveMaximum one past int64", roots(reflect.TypeFor[ikInt64ExclMax]()),
			prop("ikInt64ExclMax", `{"type":"integer","exclusiveMaximum":9223372036854776000,"format":"int64"}`), false},
		{"exponent exclusiveMaximum one past int64", roots(reflect.TypeFor[ikInt64ExclMaxExp]()),
			prop("ikInt64ExclMaxExp", `{"type":"integer","exclusiveMaximum":9223372036854776000,"format":"int64"}`), false},
		// One below int64's minimum rounds to -2^63, which would shut the
		// minimum out, so the bound is not written.
		{"exclusiveMinimum one below int64", roots(reflect.TypeFor[ikInt64ExclMinPast]()),
			prop("ikInt64ExclMinPast", `{"type":"integer","format":"int64"}`), false},
		{"exclusiveMaximum one past uint64", roots(reflect.TypeFor[ikUint64ExclMax]()),
			prop("ikUint64ExclMax", `{"type":"integer","minimum":0,"exclusiveMaximum":18446744073709552000,"format":"uint64"}`), false},
		// The kind's maximum is in range, but its float64 lies past it, so the
		// tag adds nothing to the kind's range and is not written.
		{"largest int64 as maximum", roots(reflect.TypeFor[ikInt64Max]()),
			prop("ikInt64Max", `{"type":"integer","format":"int64"}`), false},
		{"largest uint64 as maximum", roots(reflect.TypeFor[ikUint64Max]()),
			prop("ikUint64Max", `{"type":"integer","minimum":0,"format":"uint64"}`), false},
		{"int64 maximum exact below 2^63", roots(reflect.TypeFor[ikInt64Below]()),
			prop("ikInt64Below", `{"type":"integer","maximum":9223372036854775000,"format":"int64"}`), false},
		// -2^63 is exact as a float64, written in its shortest form.
		{"smallest int64 as minimum", roots(reflect.TypeFor[ikInt64Min]()),
			prop("ikInt64Min", `{"type":"integer","minimum":-9223372036854776000,"format":"int64"}`), false},
		// A narrower format tag replaces the derived bounds with its range; a
		// 64-bit format derives as a 64-bit kind does.
		{"int32 format on int64", roots(reflect.TypeFor[ikInt64Narrow]()),
			prop("ikInt64Narrow", `{"type":"integer","minimum":-2147483648,"maximum":2147483647,"format":"int32"}`), false},
		{"double-int format on int", roots(reflect.TypeFor[ikIntDouble]()),
			prop("ikIntDouble", `{"type":"integer","minimum":-9007199254740991,"maximum":9007199254740991,"format":"double-int"}`), false},
		{"uint16 format on uint32", roots(reflect.TypeFor[ikUint32Narrow]()),
			prop("ikUint32Narrow", `{"type":"integer","minimum":0,"maximum":65535,"format":"uint16"}`), false},
		{"uint16 format on int32", roots(reflect.TypeFor[ikInt32Uint16]()),
			prop("ikInt32Uint16", `{"type":"integer","minimum":0,"maximum":65535,"format":"uint16"}`), false},
		{"double-int format on int64", roots(reflect.TypeFor[ikInt64DoubleInt]()),
			prop("ikInt64DoubleInt", `{"type":"integer","minimum":-9007199254740991,"maximum":9007199254740991,"format":"double-int"}`), false},
		{"int64 format on int64", roots(reflect.TypeFor[ikInt64Int64]()),
			prop("ikInt64Int64", `{"type":"integer","format":"int64"}`), false},
		{"uint64 format on uint64", roots(reflect.TypeFor[ikUint64Uint64]()),
			prop("ikUint64Uint64", `{"type":"integer","minimum":0,"format":"uint64"}`), false},
		{"maximum inside a uint16 format", roots(reflect.TypeFor[ikFormatMax]()),
			prop("ikFormatMax", `{"type":"integer","minimum":0,"maximum":100,"format":"uint16"}`), false},
		{"exclusiveMinimum one below a uint16 format", roots(reflect.TypeFor[ikFormatExclMin]()),
			prop("ikFormatExclMin", `{"type":"integer","minimum":0,"maximum":65535,"exclusiveMinimum":-1,"format":"uint16"}`), false},
		{"items uint8 format on int16", roots(reflect.TypeFor[ikItemsFormat]()),
			prop("ikItemsFormat", `{"type":["array","null"],"items":{"type":"integer","minimum":0,"maximum":255,"format":"uint8"}}`), false},
		// A $ref's derived bounds are its definition's; a ref tag drops what
		// the replaced node derives, as it drops the kind's bounds.
		{"uint8 format beside a uint16 definition", roots(reflect.TypeFor[ikColFormat]()),
			`{"ikCol":{"type":"integer","enum":[1,2],"minimum":0,"maximum":65535,"format":"uint16"},` +
				`"ikColFormat":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/ikCol","format":"uint8"}},"required":["v"]}}`, false},
		{"uint16 format beside a ref tag", roots(reflect.TypeFor[ikRefFormat]()),
			prop("ikRefFormat", `{"$ref":"#/components/schemas/Other","format":"uint16"}`), false},
		// No integer kind, no kind range.
		{"maximum on float64", roots(reflect.TypeFor[ikFloat]()),
			prop("ikFloat", `{"type":"number","maximum":1e+300}`), false},
		{"email format on json.Number", roots(reflect.TypeFor[ikNumber]()),
			prop("ikNumber", `{"type":"number","format":"email"}`), false},
	})
}

type (
	erInt8        int8
	erInt8Holder  struct{ V erInt8 }
	erUint8       uint8
	erUint8Holder struct{ V erUint8 }
	erFloat32     float32
	erFloatHolder struct{ V erFloat32 }
	erNamed       int8
	erNamedHolder struct{ V erNamed }
	// erCodec writes itself as an integer, so its Enum values keep the
	// integer node and the kind's range.
	erCodec        int8
	erCodecHolder  struct{ V erCodec }
	erInRange      int8
	erInRangeHold  struct{ V erInRange }
	erFloatOK      float32
	erFloatOKHold  struct{ V erFloatOK }
	erStringer     int8
	erStringerHold struct{ V erStringer }
)

func (erInt8) Enum() []any    { return []any{1, 200} }
func (erUint8) Enum() []any   { return []any{-1} }
func (erFloat32) Enum() []any { return []any{1.5, 1e39} }
func (erNamed) NamedEnum() ([]any, []string) {
	return []any{1, 300}, []string{"One", "Big"}
}
func (erCodec) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }
func (erCodec) Enum() []any                  { return []any{1, 200} }
func (erInRange) Enum() []any                { return []any{-128, 127} }
func (erFloatOK) Enum() []any                { return []any{1.5, 3e38} }
func (erStringer) MarshalText() ([]byte, error) {
	return []byte("x"), nil
}
func (erStringer) Enum() []any { return []any{"300"} }

// TestEnumMethodRange pins that a type's own Enum or NamedEnum values are
// held to its Go kind's range as a tag's are: an integer node of an integer
// kind, a number node of a float32, a codec included.
func TestEnumMethodRange(t *testing.T) {
	const tail = "; return values in range"
	checkReaches(t, []reachCase{
		{"int8 value 200", roots(reflect.TypeFor[erInt8Holder]()),
			"reflector: erInt8: reflector_test.erInt8.Enum value 200 is out of range for int8" + tail, true},
		{"uint8 value -1", roots(reflect.TypeFor[erUint8Holder]()),
			"reflector: erUint8: reflector_test.erUint8.Enum value -1 is out of range for uint8" + tail, true},
		{"float32 value 1e39", roots(reflect.TypeFor[erFloatHolder]()),
			"reflector: erFloat32: reflector_test.erFloat32.Enum value 1e+39 is out of range for float32" + tail, true},
		{"named enum value 300", roots(reflect.TypeFor[erNamedHolder]()),
			"reflector: erNamed: reflector_test.erNamed.NamedEnum value 300 is out of range for int8" + tail, true},
		{"codec value 200", roots(reflect.TypeFor[erCodecHolder]()),
			"reflector: erCodec: reflector_test.erCodec.Enum value 200 is out of range for int8" + tail, true},
		{"int8 values in range", roots(reflect.TypeFor[erInRangeHold]()),
			`{"erInRange":{"type":"integer","enum":[-128,127],"minimum":-128,"maximum":127,"format":"int8"},` +
				`"erInRangeHold":{"type":"object","properties":{"V":{"$ref":"#/components/schemas/erInRange"}},"required":["V"]}}`, false},
		{"float32 values in range", roots(reflect.TypeFor[erFloatOKHold]()),
			`{"erFloatOK":{"type":"number","enum":[1.5,3e+38]},` +
				`"erFloatOKHold":{"type":"object","properties":{"V":{"$ref":"#/components/schemas/erFloatOK"}},"required":["V"]}}`, false},
		// A text marshaler writes a string, which no kind range bounds.
		{"text marshaler on int8", roots(reflect.TypeFor[erStringerHold]()),
			`{"erStringer":{"type":"string","enum":["300"]},` +
				`"erStringerHold":{"type":"object","properties":{"V":{"$ref":"#/components/schemas/erStringer"}},"required":["V"]}}`, false},
	}, reflect.TypeFor[erCodec]())
}

type (
	kvMinLength struct {
		V string `json:"v" minLength:"-1"`
	}
	kvMaxItems struct {
		V []int `json:"v" maxItems:"-2"`
	}
	kvMinProperties struct {
		V map[string]int `json:"v" minProperties:"-1"`
	}
	kvItemsMinLength struct {
		V []string `json:"v" items.minLength:"-1"`
	}
	kvIntMultipleOf struct {
		V int `json:"v" multipleOf:"0"`
	}
	kvFloatMultipleOf struct {
		V float64 `json:"v" multipleOf:"-2"`
	}
	kvEmptyEnum struct {
		V int `json:"v" enum:"[]"`
	}
	kvItemsEmptyEnum struct {
		V []int `json:"v" items.enum:"[]"`
	}
	kvIntDefault struct {
		V int `json:"v" default:" 5"`
	}
	kvIntConst struct {
		V int `json:"v" const:"5 "`
	}
	kvBoolExample struct {
		V bool `json:"v" example:" true"`
	}
	kvStringDefault struct {
		V string `json:"v" default:" 5"`
	}
	kvZeroCounts struct {
		V string `json:"v" minLength:"0" maxLength:"0"`
	}
	kvArrayDefault struct {
		V []int `json:"v" default:"[1, 2]"`
	}
	kvNullEnum struct {
		V int `json:"v" enum:"null"`
	}
	kvItemsNullEnum struct {
		V []int `json:"v" items.enum:"null"`
	}
	kvRawNullEnum struct {
		V json.RawMessage `json:"v" enum:"null"`
	}
	kvPtrNullEnum struct {
		V *int `json:"v" enum:"null"`
	}
	kvStringNullEnum struct {
		V string `json:"v" enum:"null"`
	}
	kvItemsStringNullEnum struct {
		V []string `json:"v" items.enum:"null"`
	}
	kvNaNMaximum struct {
		V float64 `json:"v" maximum:"NaN"`
	}
	kvInfMinimum struct {
		V float64 `json:"v" minimum:"-Inf"`
	}
	kvInfExclusiveMaximum struct {
		V float64 `json:"v" exclusiveMaximum:"+Inf"`
	}
	kvInfExclusiveMinimum struct {
		V float64 `json:"v" exclusiveMinimum:"Inf"`
	}
	kvItemsNaNMultipleOf struct {
		V []float64 `json:"v" items.multipleOf:"NaN"`
	}
	kvItemsZeroMultipleOf struct {
		V []float64 `json:"v" items.multipleOf:"0"`
	}
	kvBlankMinProperties struct {
		_ struct{} `minProperties:"-1"`
		A int      `json:"a"`
	}
	kvWideMaximum struct {
		V float64 `json:"v" maximum:"1e400"`
	}
	kvWideInt8Minimum struct {
		V int8 `json:"v" minimum:"-1e400"`
	}
	kvWideFormatMaximum struct {
		V int32 `json:"v" format:"uint16" exclusiveMaximum:"1e400"`
	}
	kvWideItemsMultipleOf struct {
		V []float64 `json:"v" items.multipleOf:"1e400"`
	}
	kvWideNumber struct {
		V json.Number `json:"v" maximum:"1e400"`
	}
	kvNegativeZero struct {
		V float64 `json:"v" minimum:"-0" exclusiveMaximum:"-0.0"`
	}
	kvItemsNegativeZero struct {
		V []int `json:"v" items.maximum:"-0"`
	}
)

// TestKeywordValues pins the refused keyword values: a negative count and a
// multipleOf not above zero, which JSON Schema forbids; a non-finite number,
// which JSON cannot write; an enum with no value, which admits none, or a bare
// null, which a string node reads as a comma list; and a value text with
// surrounding whitespace that only the JSON fallback reads.
func TestKeywordValues(t *testing.T) {
	const negative = " is negative; a count takes a non-negative integer"
	const bareNull = " is a bare null, not a list; write the values as a JSON array or a comma list"
	prop := func(holder, node string) string {
		return `{"` + holder + `":{"type":"object","properties":{"v":` + node + `},"required":["v"]}}`
	}
	checkReaches(t, []reachCase{
		{"negative minLength", roots(reflect.TypeFor[kvMinLength]()),
			"reflector: kvMinLength.v: tag minLength value -1" + negative, true},
		{"negative maxItems", roots(reflect.TypeFor[kvMaxItems]()),
			"reflector: kvMaxItems.v: tag maxItems value -2" + negative, true},
		{"negative minProperties", roots(reflect.TypeFor[kvMinProperties]()),
			"reflector: kvMinProperties.v: tag minProperties value -1" + negative, true},
		{"negative items.minLength", roots(reflect.TypeFor[kvItemsMinLength]()),
			"reflector: kvItemsMinLength.v: tag items.minLength value -1" + negative, true},
		{"zero multipleOf", roots(reflect.TypeFor[kvIntMultipleOf]()),
			"reflector: kvIntMultipleOf.v: tag multipleOf value 0 is not positive", true},
		{"negative multipleOf", roots(reflect.TypeFor[kvFloatMultipleOf]()),
			"reflector: kvFloatMultipleOf.v: tag multipleOf value -2 is not positive", true},
		{"empty enum", roots(reflect.TypeFor[kvEmptyEnum]()),
			"reflector: kvEmptyEnum.v: tag enum lists no values", true},
		{"empty items.enum", roots(reflect.TypeFor[kvItemsEmptyEnum]()),
			"reflector: kvItemsEmptyEnum.v: tag items.enum lists no values", true},
		{"null enum", roots(reflect.TypeFor[kvNullEnum]()),
			"reflector: kvNullEnum.v: tag enum value null" + bareNull, true},
		{"null items.enum", roots(reflect.TypeFor[kvItemsNullEnum]()),
			"reflector: kvItemsNullEnum.v: tag items.enum value null" + bareNull, true},
		// A pointer admits null but reads no list from a bare one; a node with
		// no type finds no values in it.
		{"null enum on a pointer", roots(reflect.TypeFor[kvPtrNullEnum]()),
			"reflector: kvPtrNullEnum.v: tag enum value null" + bareNull, true},
		{"null enum with no type", roots(reflect.TypeFor[kvRawNullEnum]()),
			"reflector: kvRawNullEnum.v: tag enum lists no values", true},
		{"NaN maximum", roots(reflect.TypeFor[kvNaNMaximum]()),
			"reflector: kvNaNMaximum.v: tag maximum value NaN is not a finite number", true},
		{"-Inf minimum", roots(reflect.TypeFor[kvInfMinimum]()),
			"reflector: kvInfMinimum.v: tag minimum value -Inf is not a finite number", true},
		{"+Inf exclusiveMaximum", roots(reflect.TypeFor[kvInfExclusiveMaximum]()),
			"reflector: kvInfExclusiveMaximum.v: tag exclusiveMaximum value +Inf is not a finite number", true},
		{"Inf exclusiveMinimum", roots(reflect.TypeFor[kvInfExclusiveMinimum]()),
			"reflector: kvInfExclusiveMinimum.v: tag exclusiveMinimum value Inf is not a finite number", true},
		{"NaN items.multipleOf", roots(reflect.TypeFor[kvItemsNaNMultipleOf]()),
			"reflector: kvItemsNaNMultipleOf.v: tag items.multipleOf value NaN is not a finite number", true},
		{"zero items.multipleOf", roots(reflect.TypeFor[kvItemsZeroMultipleOf]()),
			"reflector: kvItemsZeroMultipleOf.v: tag items.multipleOf value 0 is not positive", true},
		{"negative count on a blank field", roots(reflect.TypeFor[kvBlankMinProperties]()),
			"reflector: kvBlankMinProperties._: tag minProperties value -1" + negative, true},
		// A number beyond float64 is out of range for the kind, or the format
		// beside it, on an integer node of an integer kind, else for float64.
		{"maximum beyond float64", roots(reflect.TypeFor[kvWideMaximum]()),
			"reflector: kvWideMaximum.v: tag maximum value 1e400 is out of range for float64", true},
		{"minimum beyond float64 on int8", roots(reflect.TypeFor[kvWideInt8Minimum]()),
			"reflector: kvWideInt8Minimum.v: tag minimum value -1e400 is out of range for int8", true},
		{"exclusiveMaximum beyond float64 beside a uint16 format", roots(reflect.TypeFor[kvWideFormatMaximum]()),
			"reflector: kvWideFormatMaximum.v: tag exclusiveMaximum value 1e400 is out of range for uint16", true},
		{"items.multipleOf beyond float64", roots(reflect.TypeFor[kvWideItemsMultipleOf]()),
			"reflector: kvWideItemsMultipleOf.v: tag items.multipleOf value 1e400 is out of range for float64", true},
		{"maximum beyond float64 on json.Number", roots(reflect.TypeFor[kvWideNumber]()),
			"reflector: kvWideNumber.v: tag maximum value 1e400 is out of range for float64", true},
		{"padded integer default", roots(reflect.TypeFor[kvIntDefault]()),
			`reflector: kvIntDefault.v: tag default value " 5" is not an integer, the JSON type the field is written as`, true},
		{"padded integer const", roots(reflect.TypeFor[kvIntConst]()),
			`reflector: kvIntConst.v: tag const value "5 " is not an integer, the JSON type the field is written as`, true},
		{"padded boolean example", roots(reflect.TypeFor[kvBoolExample]()),
			`reflector: kvBoolExample.v: tag example value " true" is not a boolean, the JSON type the field is written as`, true},

		// A string node reads null as a one-value comma list.
		{"null enum on a string", roots(reflect.TypeFor[kvStringNullEnum]()),
			prop("kvStringNullEnum", `{"type":"string","enum":["null"]}`), false},
		{"null items.enum on strings", roots(reflect.TypeFor[kvItemsStringNullEnum]()),
			prop("kvItemsStringNullEnum", `{"type":["array","null"],"items":{"type":"string","enum":["null"]}}`), false},
		// A string reads the text as written; a count of zero and inner
		// whitespace in a JSON value are valid.
		{"padded string default", roots(reflect.TypeFor[kvStringDefault]()),
			prop("kvStringDefault", `{"type":"string","default":" 5"}`), false},
		{"zero counts", roots(reflect.TypeFor[kvZeroCounts]()),
			prop("kvZeroCounts", `{"type":"string","maxLength":0}`), false},
		{"negative zero bounds", roots(reflect.TypeFor[kvNegativeZero]()),
			prop("kvNegativeZero", `{"type":"number","minimum":0,"exclusiveMaximum":0}`), false},
		{"negative zero items.maximum", roots(reflect.TypeFor[kvItemsNegativeZero]()),
			prop("kvItemsNegativeZero", `{"type":["array","null"],"items":{"type":"integer","maximum":0,"format":"int64"}}`), false},
		{"array default with inner spaces", roots(reflect.TypeFor[kvArrayDefault]()),
			prop("kvArrayDefault", `{"type":["array","null"],"items":{"type":"integer","format":"int64"},"default":[1,2]}`), false},
	})
}

type (
	eaNull struct {
		V int `json:"v" examples:"null"`
	}
	eaNumber struct {
		V int `json:"v" examples:"5"`
	}
	eaItemsObject struct {
		V []int `json:"v" items.examples:"{}"`
	}
	eaString struct {
		V string `json:"v" examples:"\"a\""`
	}
	eaLeading struct {
		V int `json:"v" examples:" [1]"`
	}
	eaTrailing struct {
		V int `json:"v" examples:"[1]\n"`
	}
	eaItemsLeading struct {
		V []int `json:"v" items.examples:"\t[1]"`
	}
	eaEmpty struct {
		V int `json:"v" examples:"[]"`
	}
	eaItemsEmpty struct {
		V []int `json:"v" items.examples:"[]"`
	}
	eaInner struct {
		V int `json:"v" examples:"[1, 2]"`
	}
)

// TestExamplesArray pins that an examples tag, at any prefix, is a JSON
// array of at least one value, written without surrounding whitespace: valid
// JSON of another shape, null included, is refused rather than dropped or
// read as a list.
func TestExamplesArray(t *testing.T) {
	const (
		notArray = " is not a JSON array; examples takes a JSON array of values"
		spaces   = " has surrounding spaces; write the list without them"
	)
	checkReaches(t, []reachCase{
		{"null", roots(reflect.TypeFor[eaNull]()),
			"reflector: eaNull.v: tag examples value null" + notArray, true},
		{"number", roots(reflect.TypeFor[eaNumber]()),
			"reflector: eaNumber.v: tag examples value 5" + notArray, true},
		{"object on items", roots(reflect.TypeFor[eaItemsObject]()),
			"reflector: eaItemsObject.v: tag items.examples value {}" + notArray, true},
		{"string on a string", roots(reflect.TypeFor[eaString]()),
			`reflector: eaString.v: tag examples value "a"` + notArray, true},
		{"leading space", roots(reflect.TypeFor[eaLeading]()),
			`reflector: eaLeading.v: tag examples value " [1]"` + spaces, true},
		{"trailing newline", roots(reflect.TypeFor[eaTrailing]()),
			`reflector: eaTrailing.v: tag examples value "[1]\n"` + spaces, true},
		{"leading tab on items", roots(reflect.TypeFor[eaItemsLeading]()),
			`reflector: eaItemsLeading.v: tag items.examples value "\t[1]"` + spaces, true},
		{"empty", roots(reflect.TypeFor[eaEmpty]()),
			"reflector: eaEmpty.v: tag examples lists no values", true},
		{"empty on items", roots(reflect.TypeFor[eaItemsEmpty]()),
			"reflector: eaItemsEmpty.v: tag items.examples lists no values", true},
		{"inner space", roots(reflect.TypeFor[eaInner]()),
			`{"eaInner":{"type":"object","properties":{"v":{"type":"integer","format":"int64","examples":[1,2]}},"required":["v"]}}`, false},
	})
}

type (
	epLeading struct {
		V int `json:"v" enum:" [1,2]"`
	}
	epTrailing struct {
		V int `json:"v" enum:"[1,2] "`
	}
	epItems struct {
		V []int `json:"v" items.enum:" [1]"`
	}
	epStringList struct {
		V string `json:"v" enum:"a,b "`
	}
	epStringArray struct {
		V string `json:"v" enum:" [\"a\"]"`
	}
	// U+00A0 is not JSON whitespace, so the text is no JSON array.
	epStringNBSP struct {
		V string `json:"v" enum:"\u00a0[\"a\"]"`
	}
	epInner struct {
		V int `json:"v" enum:"[1, 2]"`
	}
)

// TestEnumSurroundingSpaces pins that a JSON-array enum tag, at any prefix,
// is refused when its text starts or ends with whitespace, which
// json.Unmarshal would skip; a comma list keeps its parts as written, and
// space inside a JSON array is JSON's own.
func TestEnumSurroundingSpaces(t *testing.T) {
	const spaces = " has surrounding spaces; write the list without them"
	checkReaches(t, []reachCase{
		{"leading", roots(reflect.TypeFor[epLeading]()),
			`reflector: epLeading.v: tag enum value " [1,2]"` + spaces, true},
		{"trailing", roots(reflect.TypeFor[epTrailing]()),
			`reflector: epTrailing.v: tag enum value "[1,2] "` + spaces, true},
		{"items", roots(reflect.TypeFor[epItems]()),
			`reflector: epItems.v: tag items.enum value " [1]"` + spaces, true},
		{"JSON array on a string", roots(reflect.TypeFor[epStringArray]()),
			`reflector: epStringArray.v: tag enum value " [\"a\"]"` + spaces, true},
		{"comma list on a string", roots(reflect.TypeFor[epStringList]()),
			`{"epStringList":{"type":"object","properties":{"v":{"type":"string","enum":["a","b "]}},"required":["v"]}}`, false},
		{"no-break space on a string", roots(reflect.TypeFor[epStringNBSP]()),
			"{\"epStringNBSP\":{\"type\":\"object\",\"properties\":{\"v\":{\"type\":\"string\",\"enum\":[\"\u00a0[\\\"a\\\"]\"]}},\"required\":[\"v\"]}}", false},
		{"inner space", roots(reflect.TypeFor[epInner]()),
			`{"epInner":{"type":"object","properties":{"v":{"type":"integer","enum":[1,2],"format":"int64"}},"required":["v"]}}`, false},
	})
}
