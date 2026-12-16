package reflector_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/bits"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"unsafe"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/internal/corpus"
	"github.com/qrotux/wireleaf/jsonshape"
	"github.com/qrotux/wireleaf/reflector"
)

func TestShadowingFieldKeepsItsType(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[corpus.DomFirst](), `{"DomFirst":{"type":"object","properties":{"x":{"type":"integer","format":"int64"},"k":{"type":"integer","format":"int64"}},"required":["x","k"]}}`},
		{reflect.TypeFor[corpus.Dom](), `{"Dom":{"type":"object","properties":{"k":{"type":"integer","format":"int64"},"x":{"type":"integer","format":"int64"}},"required":["k","x"]}}`},
	} {
		if got := walkJSON(t, nil, c.root); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.root, got, c.want)
		}
	}
}

type (
	wPort     uint16
	wPortHold struct {
		P *wPort `json:"p"`
		I wPort2 `json:"i"`
	}
	wPort2 struct {
		V wPort `json:"v"`
	}
	// wAddr declares a schema that is inlined at every reach.
	wAddr  struct{ S string }
	wOwner struct {
		A wAddr `json:"a"`
	}
)

func (wAddr) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"string"}`), nil }

// A trivially inlined type, a named unsigned type or a declared string, is
// inlined at a pointer reach and a value reach alike, so the order of the
// roots that reach it changes nothing.
func TestTrivialRootIsOrderIndependent(t *testing.T) {
	hold, port2 := reflect.TypeFor[wPortHold](), reflect.TypeFor[wPort2]()
	want := `{"wPort2":{"type":"object","properties":{"v":{"type":"integer","minimum":0,"maximum":65535,"format":"uint16"}},"required":["v"]},` +
		`"wPortHold":{"type":"object","properties":{"p":{"type":["integer","null"],"minimum":0,"maximum":65535,"format":"uint16"},"i":{"$ref":"#/components/schemas/wPort2"}},"required":["p","i"]}}`
	if got := walkJSON(t, nil, hold, port2); got != want {
		t.Errorf("[wPortHold, wPort2]:\n got  %s\n want %s", got, want)
	}
	if got := walkJSON(t, nil, port2, hold); got != want {
		t.Errorf("[wPort2, wPortHold]:\n got  %s\n want %s", got, want)
	}

	// An inlined declaration stays inline at every reach, and gets its own
	// component only when it is requested itself.
	owner, addr := reflect.TypeFor[wOwner](), reflect.TypeFor[wAddr]()
	want = `{"wAddr":{"type":"string"},"wOwner":{"type":"object","properties":{"a":{"type":"string"}},"required":["a"]}}`
	if got := walkJSON(t, nil, owner, addr); got != want {
		t.Errorf("[wOwner, wAddr]:\n got  %s\n want %s", got, want)
	}
	if got := walkJSON(t, nil, addr, owner); got != want {
		t.Errorf("[wAddr, wOwner]:\n got  %s\n want %s", got, want)
	}
	want = `{"wOwner":{"type":"object","properties":{"a":{"type":"string"}},"required":["a"]}}`
	if got := walkJSON(t, nil, owner); got != want {
		t.Errorf("[wOwner]:\n got  %s\n want %s", got, want)
	}

	want = `{"PtrPort":{"type":"object","properties":{"p":{"type":["integer","null"],"minimum":0,"maximum":65535,"format":"uint16"},"v":{"type":"integer","minimum":0,"maximum":65535,"format":"uint16"}},"required":["p","v"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[corpus.PtrPort]()); got != want {
		t.Errorf("PtrPort:\n got  %s\n want %s", got, want)
	}
}

type (
	GLeaf struct {
		A int `json:"a"`
	}
	GPage[T any] struct {
		Items []T `json:"items"`
	}
	GPair[K comparable, V any] struct {
		K K `json:"k"`
		V V `json:"v"`
	}
	GTree[T any] struct {
		V    T          `json:"v"`
		Kids []GTree[T] `json:"kids"`
	}
	GOpt[T any] struct {
		V T `json:"v"`
	}
	gOpts struct {
		A GOpt[string]  `json:"a"`
		B GOpt[*string] `json:"b"`
	}
	// Leaf shares its name with corpus.Leaf, so their pages collide.
	Leaf struct {
		B bool `json:"b"`
	}
	gPages struct {
		A GPage[Leaf]        `json:"a"`
		B GPage[corpus.Leaf] `json:"b"`
	}
	Ünit struct {
		N int `json:"n"`
	}
)

func TestGenericComponentNames(t *testing.T) {
	for in, want := range map[string]string{
		"Page[main.Leaf]":                                      "PageLeaf",
		"Page[example.com/gen/v2/sub.Leaf]":                    "PageLeaf",
		"Pair[string,map[string]example.com/gen/v2/sub.Leaf]":  "PairStringMapStringLeaf",
		"Page[main.Page[int]]":                                 "PagePageInt",
		"Page[struct { X int }]":                               "PageStructXInt",
		"Page[interface {}]":                                   "PageInterface",
		"Page[github.com/go-chi/x.Leaf]":                       "PageLeaf",
		"Page[gopkg.in/yaml.v3.Node]":                          "PageNode",
		"Pair[example.com/a.Leaf,*gopkg.in/yaml.v3.Node]":      "PairLeafPtrNode",
		"Page[map[example.com/a.Key][]example.com/b/v2.Value]": "PageMapKeyListValue",
	} {
		if got := reflector.SanitiseGenericName(in); got != want {
			t.Errorf("SanitiseGenericName(%q) = %q, want %q", in, got, want)
		}
	}

	// A pointer or slice argument leaves a token, so the forms stay apart; an
	// array length stays a bare piece.
	for _, c := range []struct{ in, want string }{
		{"Opt[string]", "OptString"},
		{"Opt[*string]", "OptPtrString"},
		{"Page[example.com/gen/v2/sub.Leaf]", "PageLeaf"},
		{"Page[*example.com/gen/v2/sub.Leaf]", "PagePtrLeaf"},
		{"Page[[]example.com/gen/v2/sub.Leaf]", "PageListLeaf"},
		{"Page[*[]example.com/gen/v2/sub.Leaf]", "PagePtrListLeaf"},
		{"Page[[]*example.com/gen/v2/sub.Leaf]", "PageListPtrLeaf"},
		{"Page[**example.com/gen/v2/sub.Leaf]", "PagePtrPtrLeaf"},
		{"Page[[][]example.com/gen/v2/sub.Leaf]", "PageListListLeaf"},
		{"Page[example.com/gen/v2/sub.Opt[*example.com/gen/v2/sub.Leaf]]", "PageOptPtrLeaf"},
		{"Pair[string,map[string]*example.com/gen/v2/sub.Leaf]", "PairStringMapStringPtrLeaf"},
		{"Page[map[string][]*example.com/gen/v2/sub.Leaf]", "PageMapStringListPtrLeaf"},
		{"Page[[2]example.com/gen/v2/sub.Leaf]", "Page2Leaf"},
		{"Page[[2]*example.com/gen/v2/sub.Leaf]", "Page2PtrLeaf"},
		{"Page[[][2]example.com/gen/v2/sub.Leaf]", "PageList2Leaf"},
		// A letter outside ASCII stays as written, so the name is refused
		// rather than collapsed onto Page[sub.Nit]'s or, upper-cased,
		// onto Page[sub.Id]'s (unicode.ToUpper maps ı to I and ſ to S).
		{"Page[example.com/gen/v2/sub.Ünit]", "PageÜnit"},
		{"Page[example.com/gen/v2/sub.ünit]", "Pageünit"},
		{"Page[example.com/gen/v2/sub.ıd]", "Pageıd"},
		{"Page[example.com/gen/v2/sub.ſtr]", "Pageſtr"},
		{"Page[example.com/gen/v2/sub.Nit]", "PageNit"},
		{"Page[[2]example.com/gen/v2/sub.Leaf٣]", "Page2Leaf٣"},
	} {
		if got := reflector.SanitiseGenericName(c.in); got != c.want {
			t.Errorf("SanitiseGenericName(%q) = %q, want %q", c.in, got, c.want)
		}
	}

	for _, c := range []struct {
		t    reflect.Type
		want string
	}{
		{reflect.TypeFor[GPage[GLeaf]](), "GPageGLeaf"},
		{reflect.TypeFor[*GPage[GLeaf]](), "GPageGLeaf"},
		{reflect.TypeFor[GPair[string, map[string]GLeaf]](), "GPairStringMapStringGLeaf"},
		{reflect.TypeFor[GPage[GPage[int]]](), "GPageGPageInt"},
		{reflect.TypeFor[GPage[*GLeaf]](), "GPagePtrGLeaf"},
		{reflect.TypeFor[GPage[[]GLeaf]](), "GPageListGLeaf"},
		{reflect.TypeFor[GPage[[2]GLeaf]](), "GPage2GLeaf"},
		{reflect.TypeFor[GLeaf](), "GLeaf"},
		{reflect.TypeFor[Ünit](), "Ünit"},
		{reflect.TypeFor[GPage[Ünit]](), "GPageÜnit"},
		{reflect.TypeFor[struct{ A int }](), ""},
		{reflect.TypeFor[[]GLeaf](), ""},
	} {
		if got := reflector.ComponentName(c.t); got != c.want {
			t.Errorf("ComponentName(%v) = %q, want %q", c.t, got, c.want)
		}
	}

	want := `{"GLeaf":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]},` +
		`"GPageGLeaf":{"type":"object","properties":{"items":{"type":["array","null"],"items":{"$ref":"#/components/schemas/GLeaf"}}},"required":["items"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[GPage[GLeaf]]()); got != want {
		t.Errorf("GPage[GLeaf]:\n got  %s\n want %s", got, want)
	}
	// Reflect finds the top component under its sanitised name.
	if got, err := json.Marshal(reflector.Reflect[GPage[GLeaf]]().IR()); err != nil || string(got) != `{"type":"object","properties":{"items":{"type":["array","null"],"items":{"$ref":"#/components/schemas/GLeaf"}}},"required":["items"]}` {
		t.Errorf("Reflect[GPage[GLeaf]]: %s (%v)", got, err)
	}

	for _, c := range []struct {
		roots []reflect.Type
		want  []string
	}{
		{[]reflect.Type{reflect.TypeFor[gOpts]()}, []string{"GOptPtrString", "GOptString", "gOpts"}},
		{
			[]reflect.Type{reflect.TypeFor[GPage[GLeaf]](), reflect.TypeFor[GPage[*GLeaf]](), reflect.TypeFor[GPage[[]GLeaf]]()},
			[]string{"GLeaf", "GPageGLeaf", "GPageListGLeaf", "GPagePtrGLeaf"},
		},
	} {
		out, err := reflectWith(t, nil, c.roots...)
		if err != nil {
			t.Errorf("%v: %v", c.roots, err)
			continue
		}
		if got := slices.Sorted(maps.Keys(out)); !slices.Equal(got, c.want) {
			t.Errorf("%v: components %q, want %q", c.roots, got, c.want)
		}
	}

	_, err := reflectWith(t, nil, reflect.TypeFor[gPages]())
	a, b := reflect.TypeFor[GPage[Leaf]](), reflect.TypeFor[GPage[corpus.Leaf]]()
	if a.PkgPath()+"."+a.Name() > b.PkgPath()+"."+b.Name() {
		a, b = b, a
	}
	wantErr := fmt.Sprintf("reflector: component name %q claimed by both %v and %v; use ReflectComponents' overrides to give one of them a distinct component name", "GPageLeaf", a, b)
	if err == nil || err.Error() != wantErr {
		t.Errorf("gPages: error %v, want %s", err, wantErr)
	}
}

type unitHolder struct {
	U Ünit `json:"u"`
}

// A name outside the OpenAPI component-key alphabet, generated or overridden,
// is refused with the type that claims it, before any component is checked.
func TestComponentNameAlphabet(t *testing.T) {
	unit := reflect.TypeFor[Ünit]()
	refusal := func(typ reflect.Type, name string) string {
		return fmt.Sprintf(`reflector: type %v: apidoc: invalid component name %q: want ^[a-zA-Z0-9._-]+$; give the type a valid component name through ReflectComponents' overrides or a Components.RegisterType binding`, typ, name)
	}
	for _, c := range []struct {
		roots     []reflect.Type
		overrides map[reflect.Type]string
		want      string
	}{
		{[]reflect.Type{unit}, nil, refusal(unit, "Ünit")},
		{[]reflect.Type{reflect.TypeFor[GPage[Ünit]]()}, nil, refusal(reflect.TypeFor[GPage[Ünit]](), "GPageÜnit")},
		{[]reflect.Type{reflect.TypeFor[GLeaf]()}, map[reflect.Type]string{reflect.TypeFor[GLeaf](): "a b/c"}, refusal(reflect.TypeFor[GLeaf](), "a b/c")},
		// A valid override on the holder does not cover the type it reaches.
		{[]reflect.Type{reflect.TypeFor[unitHolder]()}, map[reflect.Type]string{reflect.TypeFor[unitHolder](): "Holder"}, refusal(unit, "Ünit")},
	} {
		out, err := (&reflector.Reflector{}).ReflectComponents(c.roots, c.overrides)
		if err == nil || err.Error() != c.want || !errors.Is(err, apidoc.ErrInvalidComponentName) || out != nil {
			t.Errorf("%v %v: %d components, error\n got  %v\n want %s wrapping apidoc.ErrInvalidComponentName", c.roots, c.overrides, len(out), err, c.want)
		}
	}

	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[unitHolder]()}, map[reflect.Type]string{unit: "Unit"})
	if err != nil {
		t.Fatalf("unitHolder with Ünit as Unit: %v", err)
	}
	got, err := json.Marshal(out)
	if want := `{"Unit":{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"]},` +
		`"unitHolder":{"type":"object","properties":{"u":{"$ref":"#/components/schemas/Unit"}},"required":["u"]}}`; err != nil || string(got) != want {
		t.Errorf("unitHolder with Ünit as Unit:\n got  %s (%v)\n want %s", got, err, want)
	}
}

func TestGenericRecursiveName(t *testing.T) {
	want := `{"GTreeInt":{"type":"object","properties":{"v":{"type":"integer","format":"int64"},"kids":{"type":["array","null"],"items":{"$ref":"#/components/schemas/GTreeInt"}}},"required":["v","kids"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[GTree[int]]()); got != want {
		t.Errorf("GTree[int]:\n got  %s\n want %s", got, want)
	}
}

type (
	neBoolKey struct {
		V map[bool]int `json:"v"`
	}
	neFloatKey struct {
		V map[float64]int `json:"v"`
	}
	neStringKey struct {
		V map[string]int `json:"v"`
	}
	neChan struct {
		C chan int `json:"c"`
	}
	neFunc struct {
		F func() `json:"f"`
	}
	neComplex struct {
		X complex128 `json:"x"`
	}
	neUnsafe struct {
		P unsafe.Pointer `json:"p"`
	}
	neUintptr struct {
		U uintptr `json:"u"`
	}
	neNested struct {
		L []map[string]chan int `json:"l"`
	}
	neFixed struct {
		A int `json:"a"`
	}
	neTags       []string
	neItemsNamed struct {
		V neTags `json:"v" items.minItems:"1"`
	}
	neItemsNamedFixed struct {
		V neTags `json:"v" minItems:"1"`
	}
	neLeaf struct {
		A int `json:"a"`
	}
	neItemsLeaf struct {
		V []neLeaf `json:"v" items.minItems:"1"`
	}
	neItemsLeafFixed struct {
		V []neLeaf `json:"v" minItems:"1"`
	}
	neValuesLeaf struct {
		V map[string]neLeaf `json:"v" additionalProperties.minItems:"1"`
	}
	neItemsMapLeaf struct {
		V map[string]neLeaf `json:"v" items.minItems:"1"`
	}
	neValuesLeafFixed struct {
		V map[string]neLeaf `json:"v"`
	}
	neStringMin struct {
		N int `json:"n,string" minimum:"1"`
	}
	neStringMinFixed struct {
		N int `json:"n" minimum:"1"`
	}
	neStringPattern struct {
		N int `json:"n,string" pattern:"^[0-9]+$"`
	}
	neStringPatternFixed struct {
		N int `json:"n,string"`
	}
	neBadName struct {
		A int `json:"it's"` //nolint:staticcheck // fixture: a name outside the legacy grammar
	}
	neBadNameFixed struct {
		A int `json:"its"`
	}
	NeBadIn struct {
		X int `json:"x"`
	}
	neBadEmbed struct {
		NeBadIn `json:"it's"` //nolint:staticcheck // fixture: a name outside the legacy grammar
	}
	neBadEmbedFixed struct {
		NeBadIn
	}
	NeReferIn struct {
		X int `json:"x"`
	}
	// NeReferEmb asks swaggest to reference it when embedded.
	NeReferEmb struct {
		X int `json:"x"`
	}
	neRefer struct {
		NeReferIn `refer:"true"`
	}
	neReferMethod struct {
		NeReferEmb
	}
	NeReferMid struct {
		NeReferIn `refer:"true"`
	}
	neReferDeep struct {
		NeReferMid
	}
	neReferFalse struct {
		NeReferEmb `refer:"false"`
	}
	neReferTagged struct {
		NeReferEmb `json:"e"`
	}
	neReferField struct {
		E NeReferEmb `json:"e"`
	}
)

func (NeReferEmb) ReferEmbedded() {}

type (
	// neLevel is written as text through a value MarshalText; neLevelEnum
	// lists the integers of its kind, neLevelWords the strings it writes.
	neLevel      int
	neLevelEnum  int
	neLevelWords int
	neFlipTag    struct {
		V neLevel `json:"v" minimum:"1"`
	}
	neFlipTagFixed struct {
		V neLevel `json:"v"`
	}
	neEnumOld struct {
		V neLevelEnum `json:"v"`
	}
	neEnumOldFixed struct {
		V neLevelWords `json:"v"`
	}
)

func (neLevel) MarshalText() ([]byte, error)      { return []byte("l"), nil }
func (neLevelEnum) MarshalText() ([]byte, error)  { return []byte("l"), nil }
func (neLevelEnum) Enum() []any                   { return []any{1, 2} }
func (neLevelWords) MarshalText() ([]byte, error) { return []byte("l"), nil }
func (neLevelWords) Enum() []any                  { return []any{"low", "high"} }

func TestNamedErrors(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[neBoolKey](), "reflector: neBoolKey.v: map key type bool is not encodable by encoding/json"},
		{reflect.TypeFor[neFloatKey](), "reflector: neFloatKey.v: map key type float64 is not encodable by encoding/json"},
		{reflect.TypeFor[neChan](), "reflector: neChan.c: type chan int is not supported by encoding/json"},
		{reflect.TypeFor[neFunc](), "reflector: neFunc.f: type func() is not supported by encoding/json"},
		{reflect.TypeFor[neComplex](), "reflector: neComplex.x: type complex128 is not supported by encoding/json"},
		{reflect.TypeFor[neUnsafe](), "reflector: neUnsafe.p: type unsafe.Pointer is not supported by encoding/json"},
		{reflect.TypeFor[neUintptr](), "reflector: neUintptr.u: type uintptr is not supported by encoding/json"},
		{reflect.TypeFor[neNested](), "reflector: neNested.l.items.additionalProperties: type chan int is not supported by encoding/json"},
		{reflect.TypeFor[neItemsNamed](), "reflector: neItemsNamed.v: tag items.minItems would constrain the shared definition neTags; put the constraint on neTags itself"},
		{reflect.TypeFor[neItemsLeaf](), "reflector: neItemsLeaf.v: tag items.minItems would constrain the shared definition neLeaf; put the constraint on neLeaf itself"},
		{reflect.TypeFor[neValuesLeaf](), "reflector: neValuesLeaf.v: tag additionalProperties.minItems would constrain the shared definition neLeaf; put the constraint on neLeaf itself"},
		{reflect.TypeFor[neStringMin](), "reflector: neStringMin.n: tag minimum cannot constrain a ,string field: the value is written as a JSON string"},
		{reflect.TypeFor[neStringPattern](), "reflector: neStringPattern.n: tag pattern cannot constrain a ,string field: the value is written as a JSON string"},
		{reflect.TypeFor[neBadName](), `reflector: neBadName.A: json tag name "it's" is not portable across encoding/json implementations; rename the field's tag`},
		{reflect.TypeFor[neBadEmbed](), `reflector: neBadEmbed.NeBadIn: json tag name "it's" is not portable across encoding/json implementations; rename the field's tag`},
		{reflect.TypeFor[neRefer](), "reflector: neRefer.NeReferIn: embed references (refer) are not supported"},
		{reflect.TypeFor[neReferMethod](), "reflector: neReferMethod.NeReferEmb: embed references (refer) are not supported"},
		{reflect.TypeFor[neReferDeep](), "reflector: neReferDeep.NeReferMid.NeReferIn: embed references (refer) are not supported"},
		{reflect.TypeFor[neFlipTag](), "reflector: neFlipTag.v: tag minimum does not apply to a string, the JSON type the field is written as"},
		// An items tag on a map has no element to reach.
		{reflect.TypeFor[neItemsMapLeaf](), "reflector: neItemsMapLeaf.v: tag items.minItems does not apply to an object, the JSON type the field is written as"},
		{reflect.TypeFor[neEnumOld](), "reflector: neLevelEnum: reflector_test.neLevelEnum.Enum value 1 is not a string, the JSON type the type is written as; return values of that type"},
	} {
		_, err := reflectWith(t, nil, c.root)
		if err == nil || err.Error() != c.want {
			t.Errorf("%v: error %v, want %s", c.root, err, c.want)
		}
	}

	// The caller fixes: a string key, and the field removed.
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[neStringKey](), `{"neStringKey":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"integer","format":"int64"}}},"required":["v"]}}`},
		{reflect.TypeFor[neFixed](), `{"neFixed":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}}`},
		// The constraint moves onto the shared definition's own reach, or off the
		// element.
		{reflect.TypeFor[neItemsNamedFixed](), `{"neItemsNamedFixed":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/neTags","minItems":1},{"type":"null","enum":[null]}]}},"required":["v"]},"neTags":{"type":"array","items":{"type":"string"}}}`},
		{reflect.TypeFor[neItemsLeafFixed](), `{"neItemsLeafFixed":{"type":"object","properties":{"v":{"type":["array","null"],"minItems":1,"items":{"$ref":"#/components/schemas/neLeaf"}}},"required":["v"]},"neLeaf":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}}`},
		{reflect.TypeFor[neValuesLeafFixed](), `{"neLeaf":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]},"neValuesLeafFixed":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/neLeaf"}}},"required":["v"]}}`},
		// Without the string option the constraint stays; without the
		// constraint the string option stays.
		{reflect.TypeFor[neStringMinFixed](), `{"neStringMinFixed":{"type":"object","properties":{"n":{"type":"integer","minimum":1,"format":"int64"}},"required":["n"]}}`},
		{reflect.TypeFor[neStringPatternFixed](), `{"neStringPatternFixed":{"type":"object","properties":{"n":{"type":"string"}},"required":["n"]}}`},
		{reflect.TypeFor[neBadNameFixed](), `{"neBadNameFixed":{"type":"object","properties":{"its":{"type":"integer","format":"int64"}},"required":["its"]}}`},
		{reflect.TypeFor[neBadEmbedFixed](), `{"neBadEmbedFixed":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"]}}`},
		// refer:"false", a tagged embed and a plain field of a ReferEmbedded type
		// are not embed references.
		{reflect.TypeFor[neReferFalse](), `{"neReferFalse":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"]}}`},
		{reflect.TypeFor[neReferTagged](), `{"NeReferEmb":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"]},"neReferTagged":{"type":"object","properties":{"e":{"$ref":"#/components/schemas/NeReferEmb"}},"required":["e"]}}`},
		{reflect.TypeFor[neReferField](), `{"NeReferEmb":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"]},"neReferField":{"type":"object","properties":{"e":{"$ref":"#/components/schemas/NeReferEmb"}},"required":["e"]}}`},
		// Without an integer constraint on a type written as a string, and
		// with an Enum of the strings the type writes.
		{reflect.TypeFor[neFlipTagFixed](), `{"neFlipTagFixed":{"type":"object","properties":{"v":{"type":"string"}},"required":["v"]}}`},
		{reflect.TypeFor[neEnumOldFixed](), `{"neEnumOldFixed":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/neLevelWords"}},"required":["v"]},"neLevelWords":{"type":"string","enum":["low","high"]}}`},
	} {
		if got := walkJSON(t, nil, c.root); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.root, got, c.want)
		}
	}
}

type (
	embIn struct {
		Y int    `json:"y"`
		Z string `json:"z"`
	}
	EmbAnonIn struct {
		W int `json:"w"`
	}
	embInPtr   *embIn
	embTextKey string

	embStructHolder struct {
		X  int   `json:"x"`
		In embIn `json:",embed"`
	}
	embPtrStructHolder struct {
		X  int    `json:"x"`
		In *embIn `json:",embed"`
	}
	embAnonHolder struct {
		EmbAnonIn `json:",embed"`
		X         int `json:"x"`
	}
	embAnonPtrHolder struct {
		*EmbAnonIn `json:",embed"`
		X          int `json:"x"`
	}
	EmbAnonDict      map[string]int
	embAnonMapHolder struct {
		EmbAnonDict `json:",embed"`
		X           int `json:"x"`
	}
	embAnonRawHolder struct {
		json.RawMessage `json:",embed"`
		X               int `json:"x"`
	}
	embDomIn struct {
		X string `json:"x"`
		Y int    `json:"y"`
	}
	embDom struct {
		X  int      `json:"x"`
		In embDomIn `json:",embed"`
	}
	embMid struct {
		Y  int   `json:"y"`
		In embIn `json:",embed"`
	}
	embNestHolder struct {
		X   int    `json:"x"`
		Mid embMid `json:",embed"`
	}
	embAnyHolder struct {
		X int            `json:"x"`
		M map[string]any `json:",embed"`
	}
	embKey       string
	embKeyHolder struct {
		X int            `json:"x"`
		M map[embKey]int `json:",embed"`
	}
	embTwoMaps struct {
		A map[string]int    `json:",embed"`
		B map[string]string `json:",embed"`
		X int               `json:"x"`
	}
	embOptsHolder struct {
		X int            `json:"x"`
		M map[string]int `json:",embed,omitempty,string"` //nolint:staticcheck // fixture: options the embed option drops
	}
	embUnexpHolder struct {
		embIn `json:",embed"`
		X     int `json:"x"`
	}
	EmbQuotedIn struct {
		M map[string]int `json:",embed"`
	}
	embQuoted struct {
		EmbQuotedIn `json:"'q'"` //nolint:staticcheck // fixture: a name legacy does not read
		X           int          `json:"x"`
	}
	embMapHolder struct {
		X int              `json:"x"`
		M map[string]GLeaf `json:",embed"`
	}
	embStrMapHolder struct {
		M map[string]string `json:",embed"`
		X int               `json:"x"`
	}
	embTaggedMapHolder struct {
		X int               `json:"x"`
		M map[string]string `json:",embed" additionalProperties.maxLength:"3"`
	}
	embMapPtrHolder struct {
		X int             `json:"x"`
		M *map[string]int `json:",embed"`
	}
	embCompMapHolder struct {
		X int               `json:"x"`
		M map[string]string `json:",embed" component:"EmbVal"`
	}
	embCompPtrMapHolder struct {
		X int                 `json:"x"`
		M *map[string]*string `json:",embed" component:"EmbVal" additionalProperties.description:"a value"`
	}
	embRawHolder struct {
		X int             `json:"x"`
		R json.RawMessage `json:",embed"`
	}
	embRawPtrHolder struct {
		X int              `json:"x"`
		R *json.RawMessage `json:",embed"`
	}
	embIgnored struct {
		In embIn              `json:"in,embed"`
		D  map[string]int     `json:"-,embed"` //nolint:staticcheck // fixture: the key "-"
		L  []int              `json:",embed"`
		MI map[int]string     `json:",embed"`
		MK map[embTextKey]int `json:",embed"`
		P  embInPtr           `json:",embed"`
		A  any                `json:",embed"`
	}
	embJunk struct {
		X int            `json:"x"`
		M map[string]int `json:",embed=1"` //nolint:staticcheck // fixture: an option outside the clean grammar
	}
)

func (k embTextKey) MarshalText() ([]byte, error) { return []byte(k), nil }

func TestEmbedOption(t *testing.T) {
	const leaf = `"GLeaf":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}`
	honoured := []struct {
		root      reflect.Type
		field, v2 string
		close     bool
	}{
		{reflect.TypeFor[embStructHolder](), "In",
			`{"embStructHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"},"y":{"type":"integer","format":"int64"},"z":{"type":"string"}},"required":["x","y","z"]}}`, false},
		{reflect.TypeFor[embPtrStructHolder](), "In",
			`{"embPtrStructHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"},"y":{"type":"integer","format":"int64"},"z":{"type":"string"}},"required":["x"]}}`, false},
		{reflect.TypeFor[embDom](), "In",
			`{"embDom":{"type":"object","properties":{"x":{"type":"integer","format":"int64"},"y":{"type":"integer","format":"int64"}},"required":["x","y"]}}`, false},
		{reflect.TypeFor[embNestHolder](), "Mid",
			`{"embNestHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"},"y":{"type":"integer","format":"int64"},"z":{"type":"string"}},"required":["x","y","z"]}}`, false},
		{reflect.TypeFor[embAnyHolder](), "M",
			`{"embAnyHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{}}}`, false},
		{reflect.TypeFor[embKeyHolder](), "M",
			`{"embKeyHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"type":"integer","format":"int64"}}}`, false},
		// Two embedded maps at one depth cancel out: neither is written.
		{reflect.TypeFor[embTwoMaps](), "A",
			`{"embTwoMaps":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"]}}`, false},
		// The other options do not keep the field from being written in place.
		{reflect.TypeFor[embOptsHolder](), "M",
			`{"embOptsHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"type":"integer","format":"int64"}}}`, false},
		{reflect.TypeFor[embAnonMapHolder](), "EmbAnonDict",
			`{"embAnonMapHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"type":"integer","format":"int64"}}}`, false},
		{reflect.TypeFor[embMapHolder](), "M",
			`{` + leaf + `,"embMapHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"$ref":"#/components/schemas/GLeaf"}}}`, false},
		{reflect.TypeFor[embMapHolder](), "M",
			`{"GLeaf":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"],"additionalProperties":false},"embMapHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"$ref":"#/components/schemas/GLeaf"}}}`, true},
		{reflect.TypeFor[embStrMapHolder](), "M",
			`{"embStrMapHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"type":"string"}}}`, false},
		{reflect.TypeFor[embStrMapHolder](), "M",
			`{"embStrMapHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"type":"string"}}}`, true},
		{reflect.TypeFor[embMapPtrHolder](), "M",
			`{"embMapPtrHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"type":"integer","format":"int64"}}}`, false},
		{reflect.TypeFor[embTaggedMapHolder](), "M",
			`{"embTaggedMapHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"type":"string","maxLength":3}}}`, false},
		// A component tag replaces the map's values, as on a map property.
		{reflect.TypeFor[embCompMapHolder](), "M",
			`{"embCompMapHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"$ref":"#/components/schemas/EmbVal"}}}`, false},
		{reflect.TypeFor[embCompPtrMapHolder](), "M",
			`{"embCompPtrMapHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],` +
				`"additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/EmbVal"},{"type":"null","enum":[null]}],"description":"a value"}}}`, false},
		{reflect.TypeFor[embRawHolder](), "R",
			`{"embRawHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{}}}`, false},
		{reflect.TypeFor[embRawPtrHolder](), "R",
			`{"embRawPtrHolder":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{}}}`, false},
	}
	for _, c := range honoured {
		r := &reflector.Reflector{CloseObjects: c.close}
		if jsonshape.V2() {
			if got := walkJSON(t, r, c.root); got != c.v2 {
				t.Errorf("%v (close %v):\n got  %s\n want %s", c.root, c.close, got, c.v2)
			}
			continue
		}
		_, err := reflectWith(t, r, c.root)
		want := "reflector: " + c.root.Name() + "." + c.field + ": option ,embed is not supported by this encoding/json; build with Go 1.27 or drop the option"
		if err == nil || err.Error() != want {
			t.Errorf("%v: error %v, want %s", c.root, err, want)
		}
	}

	// An embed whose tag name legacy does not read is walked in place there
	// and named on v2, so the name is refused before either reading applies.
	_, err := reflectWith(t, nil, reflect.TypeFor[embQuoted]())
	want := `reflector: embQuoted.EmbQuotedIn: json tag name "'q'" is not portable across encoding/json implementations; rename the field's tag`
	if err == nil || err.Error() != want {
		t.Errorf("embQuoted: error %v, want %s", err, want)
	}

	// An embedded struct is walked in place by both implementations, so the
	// option changes nothing there.
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[embAnonHolder](), `{"embAnonHolder":{"type":"object","properties":{"w":{"type":"integer","format":"int64"},"x":{"type":"integer","format":"int64"}},"required":["w","x"]}}`},
		{reflect.TypeFor[embAnonPtrHolder](), `{"embAnonPtrHolder":{"type":"object","properties":{"w":{"type":"integer","format":"int64"},"x":{"type":"integer","format":"int64"}},"required":["x"]}}`},
		{reflect.TypeFor[embUnexpHolder](), `{"embUnexpHolder":{"type":"object","properties":{"y":{"type":"integer","format":"int64"},"z":{"type":"string"},"x":{"type":"integer","format":"int64"}},"required":["y","z","x"]}}`},
	} {
		if got := walkJSON(t, nil, c.root); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.root, got, c.want)
		}
	}

	// An unexported field is skipped by both implementations, option or not.
	unexported := reflect.StructOf([]reflect.StructField{
		{Name: "u", PkgPath: "github.com/qrotux/wireleaf/reflector_test", Type: reflect.TypeFor[map[string]int](), Tag: `json:",embed"`},
		{Name: "X", Type: reflect.TypeFor[int](), Tag: `json:"x"`},
	})
	holder := reflect.StructOf([]reflect.StructField{{Name: "H", Type: unexported, Tag: `json:"h"`}})
	if _, err := reflectWith(t, nil, holder); err != nil {
		t.Errorf("unexported embed field: %v", err)
	}
	if got := reflect.New(unexported).Elem().Interface(); jsonOf(t, got) != `{"x":0}` {
		t.Errorf("json.Marshal of the unexported embed field's struct = %s, want {\"x\":0}", jsonOf(t, got))
	}

	// Both implementations write a struct embedding json.RawMessage through
	// its MarshalJSON, so the option is not refused there either.
	if _, err := reflectWith(t, nil, reflect.TypeFor[embAnonRawHolder]()); err != nil {
		t.Errorf("embAnonRawHolder: %v", err)
	}

	// Forms the v2-backed encoding/json does not honour are ordinary fields on
	// both implementations.
	want = `{"embIgnored":{"type":"object","properties":{` +
		`"in":{"$ref":"#/components/schemas/embIn"},` +
		`"-":{"type":["object","null"],"additionalProperties":{"type":"integer","format":"int64"}},` +
		`"L":{"type":["array","null"],"items":{"type":"integer","format":"int64"}},` +
		`"MI":{"type":["object","null"],"additionalProperties":{"type":"string"}},` +
		`"MK":{"type":["object","null"],"additionalProperties":{"type":"integer","format":"int64"}},` +
		`"P":{"anyOf":[{"$ref":"#/components/schemas/embIn"},{"type":"null","enum":[null]}]},` +
		`"A":{}},"required":["in","-","L","MI","MK","P","A"]},` +
		`"embIn":{"type":"object","properties":{"y":{"type":"integer","format":"int64"},"z":{"type":"string"}},"required":["y","z"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[embIgnored]()); got != want {
		t.Errorf("embIgnored:\n got  %s\n want %s", got, want)
	}

	// An option outside the clean grammar is read as embed by the v2-backed
	// encoding/json only, and legacy cannot ask it, so there it stays a field.
	want = `{"embJunk":{"type":"object","properties":{"x":{"type":"integer","format":"int64"}},"required":["x"],"additionalProperties":{"type":"integer","format":"int64"}}}`
	if !jsonshape.V2() {
		want = `{"embJunk":{"type":"object","properties":{"x":{"type":"integer","format":"int64"},"M":{"type":["object","null"],"additionalProperties":{"type":"integer","format":"int64"}}},"required":["x","M"]}}`
	}
	if got := walkJSON(t, nil, reflect.TypeFor[embJunk]()); got != want {
		t.Errorf("embJunk:\n got  %s\n want %s", got, want)
	}
}

type (
	wRecA struct {
		B *wRecB `json:"b"`
	}
	wRecB struct {
		A []wRecA `json:"a"`
	}
	wRecMap struct {
		Kids map[string]wRecMap `json:"kids"`
	}
	wRecList     []wRecList
	wRecListHold struct {
		L wRecList `json:"l"`
	}
)

func TestRecursiveDefinitions(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[wRecA](), `{"wRecA":{"type":"object","properties":{"b":{"anyOf":[{"$ref":"#/components/schemas/wRecB"},{"type":"null","enum":[null]}]}},"required":["b"]},"wRecB":{"type":"object","properties":{"a":{"type":["array","null"],"items":{"$ref":"#/components/schemas/wRecA"}}},"required":["a"]}}`},
		{reflect.TypeFor[wRecMap](), `{"wRecMap":{"type":"object","properties":{"kids":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/wRecMap"}}},"required":["kids"]}}`},
		{reflect.TypeFor[wRecListHold](), `{"wRecList":{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/wRecList"},{"type":"null","enum":[null]}]}},"wRecListHold":{"type":"object","properties":{"l":{"anyOf":[{"$ref":"#/components/schemas/wRecList"},{"type":"null","enum":[null]}]}},"required":["l"]}}`},
		{reflect.TypeFor[corpus.Node](), `{"Node":{"type":"object","properties":{"kids":{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/Node"},{"type":"null","enum":[null]}]}},"next":{"$ref":"#/components/schemas/Node"}},"required":["kids"]}}`},
	} {
		if got := walkJSON(t, nil, c.root); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.root, got, c.want)
		}
	}
}

type (
	GLeafAlias   = GLeaf
	wAliasHolder struct {
		A GLeaf      `json:"a"`
		B GLeafAlias `json:"b"`
	}
)

func TestAliasSharesComponent(t *testing.T) {
	want := `{"GLeaf":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]},"wAliasHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/GLeaf"},"b":{"$ref":"#/components/schemas/GLeaf"}},"required":["a","b"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[wAliasHolder]()); got != want {
		t.Errorf("wAliasHolder:\n got  %s\n want %s", got, want)
	}
}

type (
	wEmpty       struct{}
	wEmptyHolder struct {
		E  wEmpty            `json:"e"`
		A  struct{}          `json:"a"`
		L  []wEmpty          `json:"l"`
		M  map[string]wEmpty `json:"m"`
		P  *struct{}         `json:"p"`
		AL []struct{}        `json:"al"`
	}
)

// The expected bytes are the baseline's.
func TestEmptyStructs(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[wEmpty](), `{"wEmpty":{"type":"object"}}`},
		{reflect.TypeFor[wEmptyHolder](), `{"wEmpty":{"type":"object"},"wEmptyHolder":{"type":"object","properties":{"e":{"$ref":"#/components/schemas/wEmpty"},"a":{"type":"object"},"l":{"type":["array","null"],"items":{"$ref":"#/components/schemas/wEmpty"}},"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/wEmpty"}},"p":{"type":["object","null"]},"al":{"type":["array","null"],"items":{"type":"object"}}},"required":["e","a","l","m","p","al"]}}`},
	} {
		if got := walkJSON(t, nil, c.root); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.root, got, c.want)
		}
	}
}

func TestReflectComponentsConcurrent(t *testing.T) {
	roots := []reflect.Type{
		reflect.TypeFor[corpus.Named](), reflect.TypeFor[corpus.Node](), reflect.TypeFor[wRecA](),
		reflect.TypeFor[GTree[int]](), reflect.TypeFor[wEmptyHolder](), reflect.TypeFor[corpus.EmbPtr](),
	}
	want := walkJSON(t, nil, roots...)
	var wg sync.WaitGroup
	errs := make(chan string, 16)
	for range 16 {
		wg.Go(func() {
			out, err := reflectWith(t, nil, roots...)
			if err != nil {
				errs <- err.Error()
				return
			}
			b, _ := json.Marshal(out)
			if string(b) != want {
				errs <- string(b)
			}
		})
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Errorf("concurrent reflection differs: %s", strings.TrimSpace(e))
	}
}

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(b)
}

type (
	wBlob      []byte
	wBytesHold struct {
		Raw  []byte `json:"raw"`
		Blob wBlob  `json:"blob"`
	}
)

func TestByteSlicesAreContentEncodedBase64(t *testing.T) {
	got := walkJSON(t, nil, reflect.TypeFor[wBytesHold]())
	want := `{"wBlob":{"type":"string","contentEncoding":"base64"},"wBytesHold":{"type":"object","properties":{"raw":{"type":["string","null"],"contentEncoding":"base64"},"blob":{"anyOf":[{"$ref":"#/components/schemas/wBlob"},{"type":"null","enum":[null]}]}},"required":["raw","blob"]}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

type (
	wID       int64
	wLevel    uint8
	wDeclID   int64
	wIntsHold struct {
		I      int               `json:"i"`
		I8     int8              `json:"i8"`
		I16    int16             `json:"i16"`
		I32    int32             `json:"i32"`
		I64    int64             `json:"i64"`
		U      uint              `json:"u"`
		U8     uint8             `json:"u8"`
		U16    uint16            `json:"u16"`
		U32    uint32            `json:"u32"`
		U64    uint64            `json:"u64"`
		P      *int8             `json:"p"`
		S      []uint16          `json:"s"`
		M      map[string]uint32 `json:"m"`
		Tagged int8              `json:"tagged" minimum:"1" maximum:"10" format:"int8"`
		ID     wID               `json:"id"`
		Level  *wLevel           `json:"level"`
		Decl   wDeclID           `json:"decl"`
	}
)

func (wDeclID) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"integer","format":"int64"}`), nil
}

// A named integer type stays inline: the format and bounds of its own kind
// are annotations, while a declared schema's are constraints.
func TestIntegerKindsCarryFormatAndBounds(t *testing.T) {
	i, u := `{"type":"integer","format":"int64"}`, `{"type":"integer","minimum":0,"format":"uint64"}`
	if bits.UintSize == 32 {
		i, u = `{"type":"integer","minimum":-2147483648,"maximum":2147483647,"format":"int32"}`, `{"type":"integer","minimum":0,"maximum":4294967295,"format":"uint32"}`
	}
	got := walkJSON(t, nil, reflect.TypeFor[wIntsHold]())
	want := `{"wDeclID":{"type":"integer","format":"int64"},"wIntsHold":{"type":"object","properties":{` +
		`"i":` + i + `,` +
		`"i8":{"type":"integer","minimum":-128,"maximum":127,"format":"int8"},` +
		`"i16":{"type":"integer","minimum":-32768,"maximum":32767,"format":"int16"},` +
		`"i32":{"type":"integer","minimum":-2147483648,"maximum":2147483647,"format":"int32"},` +
		`"i64":{"type":"integer","format":"int64"},` +
		`"u":` + u + `,` +
		`"u8":{"type":"integer","minimum":0,"maximum":255,"format":"uint8"},` +
		`"u16":{"type":"integer","minimum":0,"maximum":65535,"format":"uint16"},` +
		`"u32":{"type":"integer","minimum":0,"maximum":4294967295,"format":"uint32"},` +
		`"u64":{"type":"integer","minimum":0,"format":"uint64"},` +
		`"p":{"type":["integer","null"],"minimum":-128,"maximum":127,"format":"int8"},` +
		`"s":{"type":["array","null"],"items":{"type":"integer","minimum":0,"maximum":65535,"format":"uint16"}},` +
		`"m":{"type":["object","null"],"additionalProperties":{"type":"integer","minimum":0,"maximum":4294967295,"format":"uint32"}},` +
		`"tagged":{"type":"integer","minimum":1,"maximum":10,"format":"int8"},` +
		`"id":{"type":"integer","format":"int64"},` +
		`"level":{"type":["integer","null"],"minimum":0,"maximum":255,"format":"uint8"},` +
		`"decl":{"$ref":"#/components/schemas/wDeclID"}},` +
		`"required":["i","i8","i16","i32","i64","u","u8","u16","u32","u64","p","s","m","tagged","id","level","decl"]}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

type (
	wArmLevel uint8
	wArmHold  struct {
		V wArmLevel `json:"v"`
	}
)

func (wArmLevel) JSONSchemaOneOf() []any { return []any{"", 0} }

// Arms replace the walked shape, so the kind's format and bounds, a uint's
// minimum 0 included, do not stay beside them.
func TestArmsDropKindDerivedIntegerKeys(t *testing.T) {
	got := walkJSON(t, nil, reflect.TypeFor[wArmHold]())
	want := `{"wArmHold":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/wArmLevel"}},"required":["v"]},` +
		`"wArmLevel":{"oneOf":[{"type":"string"},{"type":"integer","format":"int64"}]}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

type (
	wFixedHold struct {
		Two    [2]int     `json:"two"`
		Zero   [0]int     `json:"zero"`
		Ptr    *[3]string `json:"ptr"`
		Bytes  [2]byte    `json:"bytes"`
		Nested [2][3]int  `json:"nested"`
		Tagged [2]int     `json:"tagged" minItems:"2" maxItems:"2"`
		Elems  [][3]int   `json:"elems" items.maxItems:"3"`
	}
	wFixedArm  [3]int
	wFixedArms struct {
		V wFixedArm `json:"v"`
	}
	wFixedFieldMax struct {
		V [3]int `json:"v" maxItems:"5"`
	}
	wFixedFieldMin struct {
		V [3]int `json:"v" minItems:"0"`
	}
	wFixedItemsMin struct {
		V [][3]int `json:"v" items.minItems:"1"`
	}
	wFixedValuesMax struct {
		V map[string][3]int `json:"v" additionalProperties.maxItems:"2"`
	}
	wFixedNamed    [3]int
	wFixedNamedMax struct {
		V wFixedNamed `json:"v" maxItems:"2"`
	}
	wFixedNamedPtrMax struct {
		V *wFixedNamed `json:"v" maxItems:"2"`
	}
	wFixedNamedEqual struct {
		V wFixedNamed `json:"v" maxItems:"3"`
	}
	wFixedNamedItemsMax struct {
		V []wFixedNamed `json:"v" items.maxItems:"2"`
	}
)

func (wFixedArm) JSONSchemaOneOf() []any { return []any{"", []int{}} }

// encoding/json writes exactly N elements for [N]T, so every array node gets
// that length; a zero lower bound is left out, as anywhere else.
func TestFixedArraysCarryExactLength(t *testing.T) {
	i := `{"type":"integer","format":"int64"}`
	if bits.UintSize == 32 {
		i = `{"type":"integer","minimum":-2147483648,"maximum":2147483647,"format":"int32"}`
	}
	got := walkJSON(t, nil, reflect.TypeFor[wFixedHold]())
	want := `{"wFixedHold":{"type":"object","properties":{` +
		`"two":{"type":"array","minItems":2,"maxItems":2,"items":` + i + `},` +
		`"zero":{"type":"array","maxItems":0,"items":` + i + `},` +
		`"ptr":{"type":["array","null"],"minItems":3,"maxItems":3,"items":{"type":"string"}},` +
		`"bytes":{"type":"array","minItems":2,"maxItems":2,"items":{"type":"integer","minimum":0,"maximum":255,"format":"uint8"}},` +
		`"nested":{"type":"array","minItems":2,"maxItems":2,"items":{"type":"array","minItems":3,"maxItems":3,"items":` + i + `}},` +
		`"tagged":{"type":"array","minItems":2,"maxItems":2,"items":` + i + `},` +
		`"elems":{"type":["array","null"],"items":{"type":"array","minItems":3,"maxItems":3,"items":` + i + `}}},` +
		`"required":["two","zero","ptr","bytes","nested","tagged","elems"]}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// Arms replace the walked shape, so the length the array kind derives does
// not stay beside them.
func TestArmsDropFixedArrayLength(t *testing.T) {
	got := walkJSON(t, nil, reflect.TypeFor[wFixedArms]())
	want := `{"wFixedArm":{"oneOf":[{"type":"string"},{"type":"array","items":{"type":"integer","format":"int64"}}]},` +
		`"wFixedArms":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/wFixedArm"}},"required":["v"]}}`
	if bits.UintSize == 32 {
		want = strings.ReplaceAll(want, `"format":"int64"`, `"minimum":-2147483648,"maximum":2147483647,"format":"int32"`)
	}
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// A minItems or maxItems tag other than N on a [N]T node contradicts what
// encoding/json writes, on the field and under an element prefix alike.
func TestFixedArrayLengthTagContradiction(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[wFixedFieldMax](), "reflector: wFixedFieldMax.v: tag maxItems 5 contradicts the fixed length 3 of [3]int"},
		{reflect.TypeFor[wFixedFieldMin](), "reflector: wFixedFieldMin.v: tag minItems 0 contradicts the fixed length 3 of [3]int"},
		{reflect.TypeFor[wFixedItemsMin](), "reflector: wFixedItemsMin.v: tag items.minItems 1 contradicts the fixed length 3 of [3]int"},
		{reflect.TypeFor[wFixedValuesMax](), "reflector: wFixedValuesMax.v: tag additionalProperties.maxItems 2 contradicts the fixed length 3 of [3]int"},
		// A field of a named array is a $ref to its definition; its own tag sits
		// beside the $ref and still constrains the N elements written.
		{reflect.TypeFor[wFixedNamedMax](), "reflector: wFixedNamedMax.v: tag maxItems 2 contradicts the fixed length 3 of reflector_test.wFixedNamed"},
		{reflect.TypeFor[wFixedNamedPtrMax](), "reflector: wFixedNamedPtrMax.v: tag maxItems 2 contradicts the fixed length 3 of reflector_test.wFixedNamed"},
		// An element prefix on a shared definition keeps the shared-definition
		// error.
		{reflect.TypeFor[wFixedNamedItemsMax](), "reflector: wFixedNamedItemsMax.v: tag items.maxItems would constrain the shared definition wFixedNamed; put the constraint on wFixedNamed itself"},
	} {
		_, err := reflectWith(t, nil, c.root)
		if err == nil || err.Error() != c.want {
			t.Errorf("%v:\n got  %v\n want %s", c.root, err, c.want)
		}
	}
	if _, err := reflectWith(t, nil, reflect.TypeFor[wFixedNamedEqual]()); err != nil {
		t.Errorf("a maxItems tag equal to the length: %v", err)
	}
}

type (
	wFixedNegativeMin struct {
		V [3]int `json:"v" minItems:"-1"`
	}
	wFixedShortMax struct {
		V [3]int `json:"v" maxItems:"2"`
	}
	wFixedNamedNegativeMin struct {
		V wFixedNamed `json:"v" minItems:"-1"`
	}
	wFixedItemsNegativeMax struct {
		V [][3]int `json:"v" items.maxItems:"-1"`
	}
	wFixedItemsKindBound struct {
		V [3]int8 `json:"v" items.maximum:"1000"`
	}
	wFixedCountsAndBound struct {
		V [3]int8 `json:"v" minItems:"3" items.maximum:"100"`
	}
)

// A count tag on a [N]T node meets the fixed length before the count rules,
// so a negative count there gets the length error; an element's kind bound is
// judged on the element apart from the array's length.
func TestFixedArrayLengthAndCountTags(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[wFixedNegativeMin](), "reflector: wFixedNegativeMin.v: tag minItems -1 contradicts the fixed length 3 of [3]int"},
		{reflect.TypeFor[wFixedShortMax](), "reflector: wFixedShortMax.v: tag maxItems 2 contradicts the fixed length 3 of [3]int"},
		{reflect.TypeFor[wFixedNamedNegativeMin](), "reflector: wFixedNamedNegativeMin.v: tag minItems -1 contradicts the fixed length 3 of reflector_test.wFixedNamed"},
		{reflect.TypeFor[wFixedItemsNegativeMax](), "reflector: wFixedItemsNegativeMax.v: tag items.maxItems -1 contradicts the fixed length 3 of [3]int"},
		{reflect.TypeFor[wFixedItemsKindBound](), "reflector: wFixedItemsKindBound.v: tag items.maximum value 1000 is out of range for int8"},
	} {
		_, err := reflectWith(t, nil, c.root)
		if err == nil || err.Error() != c.want {
			t.Errorf("%v:\n got  %v\n want %s", c.root, err, c.want)
		}
	}
	got := walkJSON(t, nil, reflect.TypeFor[wFixedCountsAndBound]())
	want := `{"wFixedCountsAndBound":{"type":"object","properties":{"v":{"type":"array","minItems":3,"maxItems":3,` +
		`"items":{"type":"integer","minimum":-128,"maximum":100,"format":"int8"}}},"required":["v"]}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
