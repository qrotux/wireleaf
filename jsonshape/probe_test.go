package jsonshape

import (
	"encoding/json"
	"reflect"
	"strconv"
	"testing"
)

// The expected names come from json.Marshal at run time, so these pass on the
// legacy and on the v2-backed encoding/json, which names some of them apart.
func TestFieldsInvalidTagNames(t *testing.T) {
	// The last two cut down, on the v2-backed encoding/json, to a probe field
	// name.
	for _, name := range []string{"it's", "a b", "x%", "ü", "'a,b'", "JSONShapeProbe's", "JSONShapeInner's"} {
		for _, opts := range []string{"", ",omitempty"} {
			tag := reflect.StructTag("json:" + strconv.Quote(name+opts))
			z := reflect.StructField{Name: "Z", Type: reflect.TypeFor[int](), Tag: `json:"z"`}
			for _, s := range []shape{
				built("plain "+string(tag), reflect.StructOf([]reflect.StructField{
					{Name: "V", Type: reflect.TypeFor[int](), Tag: tag}, z,
				})),
				built("embedded "+string(tag), reflect.StructOf([]reflect.StructField{
					{Name: "Inner", Type: reflect.TypeFor[Inner](), Anonymous: true, Tag: tag}, z,
				})),
			} {
				t.Run(s.name, func(t *testing.T) {
					checkKeysAndOrder(t, s)
					checkRoundTrip(t, s)
				})
			}
		}
	}
}

// Each option runs on an int, where omitempty and omitzero agree, and on an
// empty slice and a zero struct, where they part, so the test pins which one
// is recognised.
func TestFieldsOptionProbe(t *testing.T) {
	one := 1
	for _, opts := range []string{
		"omitempty=1", "omitempty:1", "omitempty x", "omitempty'", "omitempty\t",
		"omitzero=1", "string=1", " omitempty", "omitempty,omitzero=1", "omitzero=1,omitempty",
	} {
		tag := "a," + opts
		t.Run(strconv.Quote(tag), func(t *testing.T) {
			checkOptions(t, reflect.TypeFor[int](), tag, 0, 1)
			checkOptions(t, reflect.TypeFor[[]int](), tag, []int(nil), []int{}, []int{1})
			checkOptions(t, reflect.TypeFor[Inner](), tag, Inner{}, Inner{X: 1})
		})
	}
	t.Run("string on a named pointer", func(t *testing.T) {
		checkOptions(t, reflect.TypeFor[NP](), "a,string", NP(nil), NP(&one))
	})
	t.Run("string on an int with only AppendText", func(t *testing.T) {
		checkOptions(t, reflect.TypeFor[AppendInt](), "a,string", AppendInt(0), AppendInt(1))
	})
	// The v2-backed json.Number has a MarshalJSONTo that honours the string
	// option, unlike the MarshalJSONTo of other types.
	n := json.Number("12")
	t.Run("string on json.Number", func(t *testing.T) {
		checkOptions(t, reflect.TypeFor[json.Number](), "a,string", json.Number(""), n)
		checkOptions(t, reflect.TypeFor[*json.Number](), "a,string", (*json.Number)(nil), &n)
		checkOptions(t, reflect.TypeFor[json.Number](), "a,string=1", json.Number(""), n)
	})
}
