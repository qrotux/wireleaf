package reflector_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/qrotux/wireleaf/reflector"
)

type (
	elemNilCodecVal []string
	elemNilCodecPtr []string
	// elemNilDecl declares inner items that a nil []string would make null.
	elemNilDecl [][]string
	// elemNilSubStruct writes an array, never null; elemNilSubSlice has no
	// codec, so a nil one is null whatever its As says.
	elemNilSubStruct struct{ Hidden int }
	elemNilSubSlice  []int
	elemNilSubNull   struct{ Hidden int }
)

func (elemNilCodecVal) MarshalJSON() ([]byte, error)  { return []byte(`[]`), nil }
func (*elemNilCodecPtr) MarshalJSON() ([]byte, error) { return []byte(`[]`), nil }
func (elemNilDecl) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"array","items":{"type":"array","items":{"type":"string"}}}`), nil
}
func (elemNilSubStruct) MarshalJSON() ([]byte, error) { return []byte(`["x"]`), nil }
func (elemNilSubNull) MarshalJSON() ([]byte, error)   { return []byte(`null`), nil }

type elemNilShapes struct {
	SliceSlice [][]string                `json:"sliceSlice"`
	MapSlice   map[string][]int          `json:"mapSlice"`
	SliceMap   []map[string]int          `json:"sliceMap"`
	SliceBytes [][]byte                  `json:"sliceBytes"`
	ArrSlice   [1][]string               `json:"arrSlice"`
	Any        []any                     `json:"any"`
	Stringer   []fmt.Stringer            `json:"stringer"`
	AnyTagged  []any                     `json:"anyTagged" items.description:"d"`
	CodecVal   []elemNilCodecVal         `json:"codecVal"`
	CodecPtr   []elemNilCodecPtr         `json:"codecPtr"`
	Raw        []json.RawMessage         `json:"raw"`
	Decl       []elemNilDecl             `json:"decl"`
	SubStruct  []elemNilSubStruct        `json:"subStruct"`
	SubSlice   []elemNilSubSlice         `json:"subSlice"`
	SubNull    map[string]elemNilSubNull `json:"subNull"`
	SubPlain   []elemNilSubNull          `json:"subPlain"`
	// A map value is not addressable, so only a value method writes it.
	MapCodecVal map[string]elemNilCodecVal    `json:"mapCodecVal"`
	MapCodecPtr map[string]elemNilCodecPtr    `json:"mapCodecPtr"`
	MapArrPtr   map[string][1]elemNilCodecPtr `json:"mapArrPtr"`
}

// elemNilReflector substitutes the elemNilSub types, elemNilSubNull with the
// given Null, and acknowledges the codec element types.
func elemNilReflector(null bool) *reflector.Reflector {
	return &reflector.Reflector{
		Substitutes: map[reflect.Type]reflector.Substitute{
			reflect.TypeFor[elemNilSubStruct](): {As: reflect.TypeFor[[]string]()},
			reflect.TypeFor[elemNilSubSlice]():  {As: reflect.TypeFor[string]()},
			reflect.TypeFor[elemNilSubNull]():   {As: reflect.TypeFor[string](), Null: null},
		},
		Marshalers: map[reflect.Type]bool{reflect.TypeFor[elemNilCodecVal](): true, reflect.TypeFor[elemNilCodecPtr](): true},
	}
}

// elemNilValue holds a nil, or nil-writing, element in every property.
var elemNilValue = elemNilShapes{
	SliceSlice:  [][]string{nil},
	MapSlice:    map[string][]int{"a": nil},
	SliceMap:    []map[string]int{nil},
	SliceBytes:  [][]byte{nil},
	ArrSlice:    [1][]string{nil},
	Any:         []any{nil},
	Stringer:    []fmt.Stringer{nil},
	AnyTagged:   []any{nil},
	CodecVal:    []elemNilCodecVal{nil},
	CodecPtr:    []elemNilCodecPtr{nil},
	Raw:         []json.RawMessage{nil},
	Decl:        []elemNilDecl{nil},
	SubStruct:   []elemNilSubStruct{{}},
	SubSlice:    []elemNilSubSlice{nil},
	SubNull:     map[string]elemNilSubNull{"a": {}},
	SubPlain:    []elemNilSubNull{{}},
	MapCodecVal: map[string]elemNilCodecVal{"a": nil},
	MapCodecPtr: map[string]elemNilCodecPtr{"a": nil},
	MapArrPtr:   map[string][1]elemNilCodecPtr{"a": {nil}},
}

// TestElementNullability pins that an element admits null when encoding/json
// may write one there: a nil slice, map or []byte without a codec of its own,
// or a nil interface. A substituted element follows its key, as a field's
// verdict does, and a declared container keeps its own items.
func TestElementNullability(t *testing.T) {
	out, err := elemNilReflector(true).ReflectComponents([]reflect.Type{reflect.TypeFor[elemNilShapes]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkCompProps(t, out, "elemNilShapes", []compPropWant{
		{"sliceSlice", `{"type":["array","null"],"items":{"type":["array","null"],"items":{"type":"string"}}}`, true},
		{"mapSlice", `{"type":["object","null"],"additionalProperties":{"type":["array","null"],"items":{"type":"integer","format":"int64"}}}`, true},
		{"sliceMap", `{"type":["array","null"],"items":{"type":["object","null"],"additionalProperties":{"type":"integer","format":"int64"}}}`, true},
		{"sliceBytes", `{"type":["array","null"],"items":{"type":["string","null"],"contentEncoding":"base64"}}`, true},
		{"arrSlice", `{"type":"array","minItems":1,"maxItems":1,"items":{"type":["array","null"],"items":{"type":"string"}}}`, true},
		{"any", `{"type":["array","null"],"items":{}}`, true},
		{"stringer", `{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/Stringer"},{"type":"null","enum":[null]}]}}`, true},
		{"anyTagged", `{"type":["array","null"],"items":{"description":"d"}}`, true},
		{"codecVal", `{"type":["array","null"],"items":{"$ref":"#/components/schemas/elemNilCodecVal"}}`, true},
		{"codecPtr", `{"type":["array","null"],"items":{"$ref":"#/components/schemas/elemNilCodecPtr"}}`, true},
		{"raw", `{"type":["array","null"],"items":{}}`, true},
		{"decl", `{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/elemNilDecl"},{"type":"null","enum":[null]}]}}`, true},
		{"subStruct", `{"type":["array","null"],"items":{"type":"array","items":{"type":"string"}}}`, true},
		{"subSlice", `{"type":["array","null"],"items":{"type":["string","null"]}}`, true},
		{"subNull", `{"type":["object","null"],"additionalProperties":{"type":["string","null"]}}`, true},
		{"subPlain", `{"type":["array","null"],"items":{"type":["string","null"]}}`, true},
		{"mapCodecVal", `{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/elemNilCodecVal"}}`, true},
		{"mapCodecPtr", `{"type":["object","null"],"additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/elemNilCodecPtr"},{"type":"null","enum":[null]}]}}`, true},
		{"mapArrPtr", `{"type":["object","null"],"additionalProperties":{"type":"array","minItems":1,"maxItems":1,"items":{"anyOf":[{"$ref":"#/components/schemas/elemNilCodecPtr"},{"type":"null","enum":[null]}]}}}`, true},
	})
	wantComponent(t, out, "elemNilDecl", `{"type":"array","items":{"type":"array","items":{"type":"string"}}}`)

	plain, err := elemNilReflector(false).ReflectComponents([]reflect.Type{reflect.TypeFor[elemNilShapes]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkCompProps(t, plain, "elemNilShapes", []compPropWant{
		{"subNull", `{"type":["object","null"],"additionalProperties":{"type":"string"}}`, true},
		{"subPlain", `{"type":["array","null"],"items":{"type":"string"}}`, true},
	})
}

type (
	elemNilLiveTpl struct {
		L []any `json:"l"`
	}
	elemNilLiveArm    struct{}
	elemNilLiveHolder struct {
		A elemNilLiveArm `json:"a"`
	}
)

func (elemNilLiveArm) JSONSchemaOneOf() []any { return []any{elemNilLiveTpl{L: []any{"x"}}, 1} }

// TestElementNullabilityLiveInterface pins that an interface element
// described by the value it holds still admits null.
func TestElementNullabilityLiveInterface(t *testing.T) {
	checkCompProps(t, reflectComp(t, elemNilLiveHolder{}), "elemNilLiveTpl", []compPropWant{
		{"l", `{"type":["array","null"],"items":{"type":["string","null"]}}`, true},
	})
}

type (
	fieldNilLiveTpl struct {
		X any `json:"x"`
	}
	fieldNilLiveArm    struct{}
	fieldNilLiveHolder struct {
		A fieldNilLiveArm `json:"a"`
	}
)

func (fieldNilLiveArm) JSONSchemaOneOf() []any { return []any{fieldNilLiveTpl{X: "x"}, 1} }

// TestFieldNullabilityLiveInterface pins that an interface field described by
// the value it holds still admits null.
func TestFieldNullabilityLiveInterface(t *testing.T) {
	checkCompProps(t, reflectComp(t, fieldNilLiveHolder{}), "fieldNilLiveTpl", []compPropWant{
		{"x", `{"type":["string","null"]}`, true},
	})
}

// TestElementNullabilityOracle pins that each element schema admits null
// exactly where encoding/json writes one for elemNilValue; a schema with no
// type ({}, a description) admits it without saying so.
func TestElementNullabilityOracle(t *testing.T) {
	b, err := json.Marshal(elemNilValue)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(b, &wire); err != nil {
		t.Fatal(err)
	}
	for _, null := range []bool{true, false} {
		out, err := elemNilReflector(null).ReflectComponents([]reflect.Type{reflect.TypeFor[elemNilShapes]()}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for name, raw := range wire {
			if !null && (name == "subNull" || name == "subPlain") {
				// The entry says the key never writes null; its MarshalJSON lies.
				continue
			}
			var elem json.RawMessage
			var list []json.RawMessage
			var dict map[string]json.RawMessage
			switch {
			case json.Unmarshal(raw, &list) == nil:
				elem = list[0]
			case json.Unmarshal(raw, &dict) == nil:
				elem = dict["a"]
			default:
				t.Fatalf("%s: %s is neither an array nor an object", name, raw)
			}
			var s map[string]any
			if err := json.Unmarshal([]byte(propJSON(t, out, "elemNilShapes", name)), &s); err != nil {
				t.Fatal(err)
			}
			sub, _ := s["items"].(map[string]any)
			if sub == nil {
				sub, _ = s["additionalProperties"].(map[string]any)
			}
			if _, typed := sub["type"]; !typed {
				if _, ref := sub["$ref"]; !ref {
					continue
				}
			}
			written := string(elem) == "null"
			if admits := schemaAdmitsNull(sub); admits != written {
				t.Errorf("Null %v: %s: element %s, schema %v admits null = %v", null, name, elem, sub, admits)
			}
		}
	}
}

// schemaAdmitsNull reports a null type or a null anyOf arm.
func schemaAdmitsNull(s map[string]any) bool {
	switch v := s["type"].(type) {
	case string:
		return v == "null"
	case []any:
		return slices.Contains(v, any("null"))
	}
	arms, _ := s["anyOf"].([]any)
	for _, arm := range arms {
		if arm.(map[string]any)["type"] == "null" {
			return true
		}
	}
	return false
}
