package reflector_test

import (
	"encoding/json"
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
)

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

		// The Format Registry defines int32 for numbers.
		{"format on an integer", roots(reflect.TypeFor[tkIntFormat]()),
			prop("tkIntFormat", `{"type":"integer","format":"int32"}`), false},
		// Read exactly, not through a float64.
		{"largest uint64 default", roots(reflect.TypeFor[tkUint64Default]()),
			prop("tkUint64Default", `{"type":"integer","minimum":0,"format":"uint64","default":18446744073709551615}`), false},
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
