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

		// The Format Registry defines int32 for numbers.
		{"format on an integer", roots(reflect.TypeFor[tkIntFormat]()),
			prop("tkIntFormat", `{"type":"integer","format":"int32"}`), false},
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
)

// TestEnumByNodeType pins that an enum tag is read by the JSON type the field
// is written as: a JSON array as written, else each part of a comma list
// parsed by that type and the Go kind's range, and that a $ref takes none.
func TestEnumByNodeType(t *testing.T) {
	const tail = ", the JSON type the field is written as"
	const hint = "; put the values on the elements with items.enum or additionalProperties.enum"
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
			`reflector: teArrayWords.v: tag enum value "a" is not an array` + tail + hint, true},
		{"comma list on an object", roots(reflect.TypeFor[teMapWords]()),
			`reflector: teMapWords.v: tag enum value "a" is not an object` + tail + hint, true},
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
	})
}
