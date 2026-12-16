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
	// hkVal and hkPtr write their own JSON and declare it, through a value and
	// a pointer receiver.
	hkVal     struct{ A int }
	hkPtr     struct{ A int }
	hkExposed struct {
		VS  []*hkVal           `json:"vs"`
		VSS []**hkVal          `json:"vss"`
		VPP **hkVal            `json:"vpp"`
		VM  map[string]**hkVal `json:"vm"`
		PS  []*hkPtr           `json:"ps"`
		PSS []**hkPtr          `json:"pss"`
		PPP **hkPtr            `json:"ppp"`
		PM  map[string]**hkPtr `json:"pm"`
	}
)

func (hkVal) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"string","format":"val"}`), nil
}
func (hkVal) MarshalJSON() ([]byte, error) { return []byte(`"val"`), nil }
func (*hkPtr) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"string","format":"ptr"}`), nil
}
func (*hkPtr) MarshalJSON() ([]byte, error) { return []byte(`"ptr"`), nil }

// TestExposerBehindPointers pins a declared schema at every pointer depth and
// in every container, the same whichever root comes first. A declared type
// describes what it writes, so the marshaler check does not report it.
func TestExposerBehindPointers(t *testing.T) {
	ref := func(name string) string {
		return `{"anyOf":[{"$ref":"#/components/schemas/` + name + `"},{"type":"null","enum":[null]}]}`
	}
	want := `{"hkExposed":{"type":"object","properties":{` +
		`"vs":{"type":["array","null"],"items":` + ref("hkVal") + `},` +
		`"vss":{"type":["array","null"],"items":` + ref("hkVal") + `},` +
		`"vpp":` + ref("hkVal") + `,` +
		`"vm":{"type":["object","null"],"additionalProperties":` + ref("hkVal") + `},` +
		`"ps":{"type":["array","null"],"items":` + ref("hkPtr") + `},` +
		`"pss":{"type":["array","null"],"items":` + ref("hkPtr") + `},` +
		`"ppp":` + ref("hkPtr") + `,` +
		`"pm":{"type":["object","null"],"additionalProperties":` + ref("hkPtr") + `}},` +
		`"required":["vs","vss","vpp","vm","ps","pss","ppp","pm"]},` +
		`"hkPtr":{"type":"string","format":"ptr"},"hkVal":{"type":"string","format":"val"}}`
	exposed, val := reflect.TypeFor[hkExposed](), reflect.TypeFor[hkVal]()
	for _, roots := range [][]reflect.Type{{exposed, val}, {val, exposed}} {
		if got := walkJSON(t, nil, roots...); got != want {
			t.Errorf("%v:\n got  %s\n want %s", roots, got, want)
		}
		if err := strictErr(t, &reflector.Reflector{}, roots...); err != nil {
			t.Errorf("%v under the marshaler check: %v", roots, err)
		}
	}
}

type (
	hkPtrTitle  string
	hkPtrTitle1 struct {
		V *hkPtrTitle `json:"v"`
	}
	hkPtrTitle2 struct {
		V **hkPtrTitle `json:"v"`
	}
)

func (*hkPtrTitle) Title() string { return "pt" }

// TestHooksBehindPointers pins every one-level hook behind one and two
// pointers: both reaches resolve to the same schema, which carries the hook,
// in both root orders.
func TestHooksBehindPointers(t *testing.T) {
	// The combinator hook types write their own JSON.
	acks := &reflector.Reflector{Marshalers: map[reflect.Type]bool{
		reflect.TypeFor[corpus.OneS](): true, reflect.TypeFor[corpus.AnyS](): true, reflect.TypeFor[corpus.AllS](): true,
	}}
	for _, c := range []struct {
		one, two reflect.Type
		mark     string
	}{
		{reflect.TypeFor[corpus.HkN1](), reflect.TypeFor[corpus.HkN2](), `"enum":["a","b"]`},
		{reflect.TypeFor[corpus.HkNE1](), reflect.TypeFor[corpus.HkNE2](), `"x-enum-names":["A","B"]`},
		{reflect.TypeFor[corpus.HkD1](), reflect.TypeFor[corpus.HkD2](), `"description":"described"`},
		{reflect.TypeFor[corpus.HkT1](), reflect.TypeFor[corpus.HkT2](), `"title":"ts"`},
		{reflect.TypeFor[hkPtrTitle1](), reflect.TypeFor[hkPtrTitle2](), `"title":"pt"`},
		{reflect.TypeFor[corpus.HkO1](), reflect.TypeFor[corpus.HkO2](), `"oneOf":[{"type":"string"},{"type":"integer","format":"int64"}]`},
		{reflect.TypeFor[corpus.HkAny1](), reflect.TypeFor[corpus.HkAny2](), `"anyOf":[{"type":"string"},{"type":"integer","format":"int64"}]`},
		{reflect.TypeFor[corpus.HkAll1](), reflect.TypeFor[corpus.HkAll2](), `"allOf":[{"$ref":"#/components/schemas/Leaf2"}]`},
		{reflect.TypeFor[corpus.HkNot1](), reflect.TypeFor[corpus.HkNot2](), `"not":{"type":"string"}`},
	} {
		forward := walkJSON(t, acks, c.one, c.two)
		if backward := walkJSON(t, acks, c.two, c.one); backward != forward {
			t.Errorf("%v: the root order changes the result:\n %s\n %s", c.one, forward, backward)
		}
		if !strings.Contains(forward, c.mark) {
			t.Errorf("%v: no %s in %s", c.one, c.mark, forward)
		}
		var out map[string]struct {
			Properties map[string]json.RawMessage `json:"properties"`
		}
		if err := json.Unmarshal([]byte(forward), &out); err != nil {
			t.Fatal(err)
		}
		one, two := out[c.one.Name()].Properties["v"], out[c.two.Name()].Properties["v"]
		if string(one) != string(two) {
			t.Errorf("%v: one pointer gives %s, two give %s", c.one, one, two)
		}
	}
}

type (
	hkRawIface  interface{ JSONSchemaBytes() ([]byte, error) }
	hkEnumIface interface{ Enum() []any }
	hkDescIface interface{ Description() string }
	hkIfaces    struct {
		R  hkRawIface                                     `json:"r"`
		E  hkEnumIface                                    `json:"e"`
		D  hkDescIface                                    `json:"d"`
		UR interface{ JSONSchemaBytes() ([]byte, error) } `json:"ur"`
		UE interface{ Enum() []any }                      `json:"ue"`
		UD interface{ Description() string }              `json:"ud"`
	}
)

// TestInterfaceKindNeverReceiver pins interface fields whose method sets
// match a schema method: a nil interface has no receiver, so each is any
// value, a named one through its own component.
func TestInterfaceKindNeverReceiver(t *testing.T) {
	want := `{"hkDescIface":{},"hkEnumIface":{},"hkIfaces":{"type":"object","properties":{` +
		`"r":{"anyOf":[{"$ref":"#/components/schemas/hkRawIface"},{"type":"null","enum":[null]}]},"e":{"anyOf":[{"$ref":"#/components/schemas/hkEnumIface"},{"type":"null","enum":[null]}]},"d":{"anyOf":[{"$ref":"#/components/schemas/hkDescIface"},{"type":"null","enum":[null]}]},` +
		`"ur":{},"ue":{},"ud":{}},"required":["r","e","d","ur","ue","ud"]},"hkRawIface":{}}`
	if got := walkJSON(t, nil, reflect.TypeFor[hkIfaces]()); got != want {
		t.Errorf("hkIfaces:\n got  %s\n want %s", got, want)
	}
}

type (
	hkBadEnum      string
	hkBadItems     []string
	hkBadRef       string
	hkBadArms      string
	hkBadEnumHold  struct{ V hkBadEnum }
	hkBadItemsHold struct{ V hkBadItems }
	hkBadRefHold   struct{ V hkBadRef }
	hkBadArmsHold  struct{ V hkBadArms }
)

func (hkBadEnum) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"string","enum":"x"}`), nil
}
func (hkBadItems) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"array","items":5}`), nil }
func (hkBadRef) JSONSchemaBytes() ([]byte, error)   { return []byte(`{"$ref":5}`), nil }
func (hkBadArms) JSONSchemaBytes() ([]byte, error)  { return []byte(`{"oneOf":5}`), nil }

// TestMistypedDeclarationIsRefused pins a declared structural keyword whose
// value has the wrong JSON type: an error, never a dropped keyword.
func TestMistypedDeclarationIsRefused(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[hkBadEnumHold](), `reflector: hkBadEnum: keyword "enum" is not an array`},
		{reflect.TypeFor[hkBadItemsHold](), `reflector: hkBadItems: keyword "items" is not a schema or an array`},
		{reflect.TypeFor[hkBadRefHold](), `reflector: hkBadRef: keyword "$ref" is not a string`},
		{reflect.TypeFor[hkBadArmsHold](), `reflector: hkBadArms: keyword "oneOf" is not an array`},
	} {
		if _, err := reflectWith(t, nil, c.root); err == nil || err.Error() != c.want {
			t.Errorf("%v: error %v, want %s", c.root, err, c.want)
		}
	}
}
