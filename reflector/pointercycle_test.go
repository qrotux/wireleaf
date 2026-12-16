package reflector_test

import (
	"encoding/json"
	"fmt"
	"reflect"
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
	pcPArm   struct{}
	pcQArm   struct{}
	pcKey    struct{}
	pcSubbed struct {
		V pcKey `json:"v"`
	}
)

func (pcPArm) JSONSchemaOneOf() []any { return []any{pcP(nil), ""} }
func (pcQArm) JSONSchemaOneOf() []any { return []any{pcQ(nil), ""} }

// pcCycleErr is the refusal of the pointer cycle through reflector_test.typ
// met at path.
func pcCycleErr(path, typ string) string {
	return "reflector: " + path + ": reflector_test." + typ + " reaches itself through pointers and unnamed slices, arrays or maps only, so no component cuts its recursion; hold the recursive part in a named struct type, such as type T struct{ Items []T }, or make a named slice or map the recursive element"
}

// TestPointerCycleRefused pins that a cycle whose only named types are
// pointers, which no component can cut, is an error at the reach that meets it
// rather than a walk without end: at a field, an element, a map value, a
// template value, an As and a root.
func TestPointerCycleRefused(t *testing.T) {
	limitStack(t)
	as := func(as reflect.Type) map[reflect.Type]reflector.Substitute {
		return map[reflect.Type]reflector.Substitute{reflect.TypeFor[pcKey](): {As: as}}
	}
	cases := []struct {
		name      string
		root      reflect.Type
		subs      map[reflect.Type]reflector.Substitute
		path, typ string
	}{
		{"PField", reflect.TypeFor[pcPField](), nil, "pcPField.v", "pcP"},
		{"PSlice", reflect.TypeFor[pcPSlice](), nil, "pcPSlice.v", "pcP"},
		{"PMap", reflect.TypeFor[pcPMap](), nil, "pcPMap.v", "pcP"},
		{"QField", reflect.TypeFor[pcQField](), nil, "pcQField.v", "pcQ"},
		{"QSlice", reflect.TypeFor[pcQSlice](), nil, "pcQSlice.v", "pcQ"},
		{"QMap", reflect.TypeFor[pcQMap](), nil, "pcQMap.v", "pcQ"},
		{"RField", reflect.TypeFor[pcRField](), nil, "pcRField.v", "pcR"},
		{"RSlice", reflect.TypeFor[pcRSlice](), nil, "pcRSlice.v", "pcR"},
		{"RMap", reflect.TypeFor[pcRMap](), nil, "pcRMap.v", "pcR"},
		{"AField", reflect.TypeFor[pcAField](), nil, "pcAField.v", "pcA"},
		{"ASlice", reflect.TypeFor[pcASlice](), nil, "pcASlice.v", "pcA"},
		{"AMap", reflect.TypeFor[pcAMap](), nil, "pcAMap.v", "pcA"},
		{"Embedded", reflect.TypeFor[pcEmbedded](), nil, "pcEmbedded.v", "pcQ"},
		{"PArm", reflect.TypeFor[pcPArm](), nil, "pcPArm.oneOf[0]", "pcP"},
		{"QArm", reflect.TypeFor[pcQArm](), nil, "pcQArm.oneOf[0]", "pcQ"},
		{"PAs", reflect.TypeFor[pcSubbed](), as(reflect.TypeFor[[]pcP]()), "pcSubbed.v.items", "pcP"},
		{"QAs", reflect.TypeFor[pcSubbed](), as(reflect.TypeFor[[]pcQ]()), "pcSubbed.v.items", "pcQ"},
		{"PRoot", reflect.TypeFor[pcP](), nil, "reflector_test.pcP", "pcP"},
		{"PtrPRoot", reflect.TypeFor[*pcP](), nil, "*reflector_test.pcP", "pcP"},
		{"QRoot", reflect.TypeFor[pcQ](), nil, "reflector_test.pcQ", "pcQ"},
		{"RRoot", reflect.TypeFor[pcR](), nil, "reflector_test.pcR", "pcR"},
		{"ARoot", reflect.TypeFor[pcA](), nil, "reflector_test.pcA", "pcA"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := (&reflector.Reflector{Substitutes: c.subs}).ReflectComponents([]reflect.Type{c.root}, nil)
			if want := pcCycleErr(c.path, c.typ); err == nil || err.Error() != want {
				t.Fatalf("err = %v, want %s", err, want)
			}
		})
	}
}

// TestPointerCycleRootOrder pins that of several such roots the error names
// the same one in every order, as the walk's own errors do.
func TestPointerCycleRootOrder(t *testing.T) {
	limitStack(t)
	p, q, s := reflect.TypeFor[pcP](), reflect.TypeFor[pcQ](), reflect.TypeFor[pcQField]()
	for _, roots := range permutations([]reflect.Type{q, s, p}) {
		_, err := (&reflector.Reflector{}).ReflectComponents(roots, nil)
		if want := pcCycleErr("reflector_test.pcP", "pcP"); err == nil || err.Error() != want {
			t.Errorf("%v: err = %v, want %s", roots, err, want)
		}
	}
}

// TestPointerCycleReflect pins that Reflect and ReflectType panic with the
// refusal, not with apidoc.DerefType's.
func TestPointerCycleReflect(t *testing.T) {
	limitStack(t)
	want := "reflector: Reflect[reflector_test.pcP]: " + pcCycleErr("reflector_test.pcP", "pcP")
	for name, call := range map[string]func(){
		"Reflect":     func() { reflector.Reflect[pcP]() },
		"ReflectType": func() { reflector.ReflectType(reflect.TypeFor[pcP]()) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if got := fmt.Sprint(recover()); got != want {
					t.Fatalf("panic = %s, want %s", got, want)
				}
			}()
			call()
		})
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

// TestPointerCycleSubstitutes pins that a Substitutes key or As that is a
// pointer cycle is refused by the entry check, and that SubstituteOf answers
// for one without dereferencing it.
func TestPointerCycleSubstitutes(t *testing.T) {
	limitStack(t)
	const pkg = "github.com/qrotux/wireleaf/reflector_test."
	const loops = "the key reaches itself through pointers and unnamed slices, arrays or maps only, so no named type is left to describe; key a named, non-pointer type"
	cases := []struct {
		name    string
		key, as reflect.Type
		want    string
	}{
		{"PKey", reflect.TypeFor[pcP](), reflect.TypeFor[string](), "reflector: Substitutes[" + pkg + "pcP]: " + loops},
		{"PtrPKey", reflect.TypeFor[*pcP](), reflect.TypeFor[string](), "reflector: Substitutes[" + pkg + "pcP]: " + loops},
		{"QKey", reflect.TypeFor[pcQ](), reflect.TypeFor[string](), "reflector: Substitutes[" + pkg + "pcQ]: " + loops},
		{"PAs", reflect.TypeFor[pcKey](), reflect.TypeFor[pcP](), "reflector: Substitutes[" + pkg + "pcKey]: As " + pkg + "pcP is a pointer; describe a null with Null"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{c.key: {As: c.as}}}
			_, err := r.ReflectComponents([]reflect.Type{reflect.TypeFor[pcIgnored]()}, nil)
			if err == nil || err.Error() != c.want {
				t.Fatalf("err = %v, want %s", err, c.want)
			}
		})
	}
	// P and *P name one key, as T and *T do, and get the cycle refusal, not
	// the duplicate one.
	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[pcP]():  {As: reflect.TypeFor[string]()},
		reflect.TypeFor[*pcP](): {As: reflect.TypeFor[int]()},
	}}
	_, err := r.ReflectComponents([]reflect.Type{reflect.TypeFor[pcIgnored]()}, nil)
	if want := "reflector: Substitutes[" + pkg + "pcP]: " + loops; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %s", err, want)
	}
	entry := reflector.Substitute{As: reflect.TypeFor[string]()}
	keys := []reflect.Type{reflect.TypeFor[pcP](), reflect.TypeFor[*pcP]()}
	for _, key := range keys {
		if s, ok := (&reflector.Reflector{}).SubstituteOf(key); ok {
			t.Errorf("SubstituteOf(%v) with no entry = %+v, true", key, s)
		}
		r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{key: entry}}
		for _, asked := range keys {
			if s, ok := r.SubstituteOf(asked); !ok || s != entry {
				t.Errorf("SubstituteOf(%v) under the key %v = %+v, %t, want its entry", asked, key, s, ok)
			}
		}
	}
}

// TestPointerCycleMarshalers pins that a Marshalers key that is a pointer
// cycle, which no walk reaches, is skipped.
func TestPointerCycleMarshalers(t *testing.T) {
	limitStack(t)
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{
		reflect.TypeFor[pcP](): true, reflect.TypeFor[*pcP](): true, reflect.TypeFor[pcQ](): true,
	}}
	out, err := r.ReflectComponents([]reflect.Type{reflect.TypeFor[pcIgnored]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := out["pcIgnored"]; !ok {
		t.Fatalf("pcIgnored missing from %v", out)
	}
}

// TestPointerCycleComponentName pins that a pointer cycle has no component
// name.
func TestPointerCycleComponentName(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeFor[pcP](), reflect.TypeFor[*pcP](), reflect.TypeFor[pcQ]()} {
		if got := reflector.ComponentName(typ); got != "" {
			t.Errorf("ComponentName(%v) = %q, want \"\"", typ, got)
		}
	}
}

type (
	pcMT struct {
		V pcP             `json:"v"`
		K map[string]pcMT `json:"k"`
	}
	pcMTHolder struct {
		M map[string]pcMT `json:"m"`
	}
)

func (*pcMT) MarshalText() ([]byte, error) { return nil, nil }
func (*pcMT) UnmarshalText([]byte) error   { return nil }

// TestPointerCycleMapForm pins the refusal of such a field in a type whose
// map-value form is searched for itself before its fields are walked.
func TestPointerCycleMapForm(t *testing.T) {
	limitStack(t)
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[pcMT](): true}}
	_, err := r.ReflectComponents([]reflect.Type{reflect.TypeFor[pcMTHolder]()}, nil)
	if want := pcCycleErr("pcMTHolder.m.additionalProperties.v", "pcP"); err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %s", err, want)
	}
}
