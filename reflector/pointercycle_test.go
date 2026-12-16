package reflector_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/reflector"
)

type (
	pcP *pcP
	pcQ *[]pcQ
	pcR *map[string]pcR
	pcA *[2]pcA

	pcPField struct {
		V pcP `json:"v"`
	}
	pcPSlice struct {
		V []pcP `json:"v"`
	}
	pcPMap struct {
		V map[string]pcP `json:"v"`
	}
	pcQField struct {
		V pcQ `json:"v"`
	}
	pcQSlice struct {
		V []pcQ `json:"v"`
	}
	pcQMap struct {
		V map[string]pcQ `json:"v"`
	}
	pcRField struct {
		V pcR `json:"v"`
	}
	pcRSlice struct {
		V []pcR `json:"v"`
	}
	pcRMap struct {
		V map[string]pcR `json:"v"`
	}
	pcAField struct {
		V pcA `json:"v"`
	}
	pcASlice struct {
		V []pcA `json:"v"`
	}
	pcAMap struct {
		V map[string]pcA `json:"v"`
	}
	pcEmbedded struct {
		pcQField
	}
	pcArm struct{}
)

func (pcArm) JSONSchemaOneOf() []any { return []any{pcQ(nil), ""} }

// TestPointerCycleRefused pins that a cycle whose only named types are
// pointers, which no component can cut, is an error at the reach that meets it
// rather than a walk without end.
func TestPointerCycleRefused(t *testing.T) {
	limitStack(t)
	const fix = "hold the recursive part in a named struct type, such as type T struct{ Items []T }, or make a named slice or map the recursive element"
	cases := []struct {
		root      reflect.Type
		path, typ string
	}{
		{reflect.TypeFor[pcPField](), "pcPField.v", "pcP"},
		{reflect.TypeFor[pcPSlice](), "pcPSlice.v", "pcP"},
		{reflect.TypeFor[pcPMap](), "pcPMap.v", "pcP"},
		{reflect.TypeFor[pcQField](), "pcQField.v", "pcQ"},
		{reflect.TypeFor[pcQSlice](), "pcQSlice.v", "pcQ"},
		{reflect.TypeFor[pcQMap](), "pcQMap.v", "pcQ"},
		{reflect.TypeFor[pcRField](), "pcRField.v", "pcR"},
		{reflect.TypeFor[pcRSlice](), "pcRSlice.v", "pcR"},
		{reflect.TypeFor[pcRMap](), "pcRMap.v", "pcR"},
		{reflect.TypeFor[pcAField](), "pcAField.v", "pcA"},
		{reflect.TypeFor[pcASlice](), "pcASlice.v", "pcA"},
		{reflect.TypeFor[pcAMap](), "pcAMap.v", "pcA"},
		{reflect.TypeFor[pcEmbedded](), "pcEmbedded.v", "pcQ"},
		{reflect.TypeFor[pcArm](), "pcArm.oneOf[0]", "pcQ"},
	}
	for _, c := range cases {
		t.Run(c.root.Name(), func(t *testing.T) {
			_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
			want := "reflector: " + c.path + ": reflector_test." + c.typ + " reaches itself through pointers and unnamed slices, arrays or maps only, so no component cuts its recursion; " + fix
			if err == nil || err.Error() != want {
				t.Fatalf("err = %v, want %s", err, want)
			}
		})
	}
}

// TestPointerCycleRoot pins that such a type requested as a root is refused
// as any non-struct root is.
func TestPointerCycleRoot(t *testing.T) {
	limitStack(t)
	for _, root := range []reflect.Type{reflect.TypeFor[pcQ](), reflect.TypeFor[pcR](), reflect.TypeFor[pcA]()} {
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{root}, nil)
		if err == nil || !strings.Contains(err.Error(), "only struct types can be reflected into components") {
			t.Errorf("%v: err = %v, want the non-struct root error", root, err)
		}
	}
}

type (
	pcL  []pcL
	pcS  []*pcS
	pcM  map[string]pcM
	pcT  struct{ Kids []pcT }
	pcPT *pcT

	pcCut struct {
		L  pcL  `json:"l"`
		S  pcS  `json:"s"`
		M  pcM  `json:"m"`
		T  pcT  `json:"t"`
		PT pcPT `json:"pt"`
	}
)

// TestPointerCycleCutByComponent pins that a cycle through a named slice, map
// or struct, which its component cuts, and a named pointer to a struct are
// not refused.
func TestPointerCycleCutByComponent(t *testing.T) {
	limitStack(t)
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[pcCut]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"pcCut":{"type":"object","properties":{"l":{"anyOf":[{"$ref":"#/components/schemas/pcL"},{"type":"null","enum":[null]}]},"s":{"anyOf":[{"$ref":"#/components/schemas/pcS"},{"type":"null","enum":[null]}]},"m":{"anyOf":[{"$ref":"#/components/schemas/pcM"},{"type":"null","enum":[null]}]},"t":{"$ref":"#/components/schemas/pcT"},"pt":{"anyOf":[{"$ref":"#/components/schemas/pcT"},{"type":"null","enum":[null]}]}},"required":["l","s","m","t","pt"]},` +
		`"pcL":{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/pcL"},{"type":"null","enum":[null]}]}},` +
		`"pcM":{"type":"object","additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/pcM"},{"type":"null","enum":[null]}]}},` +
		`"pcS":{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/pcS"},{"type":"null","enum":[null]}]}},` +
		`"pcT":{"type":"object","properties":{"Kids":{"type":["array","null"],"items":{"$ref":"#/components/schemas/pcT"}}},"required":["Kids"]}}`
	if string(raw) != want {
		t.Fatalf("got  %s\nwant %s", raw, want)
	}
}

type pcIgnored struct {
	A int `json:"a"`
	X pcP `json:"-"`
	y pcQ
}

// TestPointerCycleIgnoredField pins that a field encoding/json neither writes
// nor reads is not refused for its type.
func TestPointerCycleIgnoredField(t *testing.T) {
	limitStack(t)
	_ = pcIgnored{}.y
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[pcIgnored]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"pcIgnored":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}}`
	if string(raw) != want {
		t.Fatalf("got  %s\nwant %s", raw, want)
	}
}

type (
	pcKey    struct{}
	pcSubbed struct {
		V pcKey `json:"v"`
	}
)

// TestPointerCycleAs pins the refusal of such a cycle met inside a substitute.
func TestPointerCycleAs(t *testing.T) {
	limitStack(t)
	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[pcKey](): {As: reflect.TypeFor[[]pcQ]()},
	}}
	_, err := r.ReflectComponents([]reflect.Type{reflect.TypeFor[pcSubbed]()}, nil)
	want := "reflector: pcSubbed.v.items: reflector_test.pcQ reaches itself through pointers"
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("err = %v, want %s…", err, want)
	}
}
