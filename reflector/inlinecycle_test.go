package reflector_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/internal/corpus"
	"github.com/qrotux/wireleaf/reflector"
)

// limitStack turns a regression that recurses without end into a quick crash
// instead of exhausting memory.
func limitStack(t *testing.T) {
	t.Helper()
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
}

// permutations is every order of ts.
func permutations(ts []reflect.Type) [][]reflect.Type {
	if len(ts) <= 1 {
		return [][]reflect.Type{ts}
	}
	var out [][]reflect.Type
	for i := range ts {
		rest := append(append([]reflect.Type{}, ts[:i]...), ts[i+1:]...)
		for _, p := range permutations(rest) {
			out = append(out, append([]reflect.Type{ts[i]}, p...))
		}
	}
	return out
}

// holderJSON is the component of a holder whose only field v references name.
func holderJSON(holder, name string) string {
	return `"` + holder + `":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/` + name + `"}},"required":["v"]}`
}

type (
	inlNode struct {
		Name     string    `json:"name"`
		Children []inlNode `json:"children"`
	}
	inlMap struct {
		Kids map[string]inlMap `json:"kids"`
	}
	inlPtr struct {
		Next *inlPtr `json:"next"`
	}
	inlArm struct {
		V int `json:"v"`
	}
	inlNodeHolder struct {
		V inlNode `json:"v"`
	}
	inlMapHolder struct {
		V inlMap `json:"v"`
	}
	inlPtrHolder struct {
		V *inlPtr `json:"v"`
	}
	inlArmHolder struct {
		V inlArm `json:"v"`
	}
)

func (inlNode) InlineJSONSchema()     {}
func (inlMap) InlineJSONSchema()      {}
func (inlPtr) InlineJSONSchema()      {}
func (inlArm) InlineJSONSchema()      {}
func (inlArm) JSONSchemaOneOf() []any { return []any{inlArm{}, []inlArm{}} }

// TestInlineSelfReachIsComponent pins that an InlineJSONSchema type reaching
// itself through types the walk inlines is described as a component, as if it
// had no marker, and every reach references it, whatever the roots' order.
func TestInlineSelfReachIsComponent(t *testing.T) {
	limitStack(t)
	for _, c := range []struct {
		name  string
		roots []reflect.Type
		want  string
	}{
		{"slice", []reflect.Type{reflect.TypeFor[inlNodeHolder](), reflect.TypeFor[inlNode]()},
			`{"inlNode":{"type":"object","properties":{"name":{"type":"string"},"children":{"type":["array","null"],"items":{"$ref":"#/components/schemas/inlNode"}}},"required":["name","children"]},` +
				holderJSON("inlNodeHolder", "inlNode") + `}`},
		{"map value", []reflect.Type{reflect.TypeFor[inlMapHolder](), reflect.TypeFor[inlMap]()},
			`{"inlMap":{"type":"object","properties":{"kids":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/inlMap"}}},"required":["kids"]},` +
				holderJSON("inlMapHolder", "inlMap") + `}`},
		{"pointer", []reflect.Type{reflect.TypeFor[inlPtrHolder](), reflect.TypeFor[inlPtr]()},
			`{"inlPtr":{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/inlPtr"},{"type":"null"}]}},"required":["next"]},` +
				`"inlPtrHolder":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/inlPtr"},{"type":"null"}]}},"required":["v"]}}`},
		{"arm", []reflect.Type{reflect.TypeFor[inlArmHolder](), reflect.TypeFor[inlArm]()},
			`{"inlArm":{"oneOf":[{"$ref":"#/components/schemas/inlArm"},{"type":"array","items":{"$ref":"#/components/schemas/inlArm"}}]},` +
				holderJSON("inlArmHolder", "inlArm") + `}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, roots := range append(permutations(c.roots), c.roots[:1]) {
				if got := walkJSON(t, nil, roots...); got != c.want {
					t.Errorf("%v:\n got  %s\n want %s", roots, got, c.want)
				}
			}
			// The type requested alone is its component alone.
			i := strings.Index(c.want, `,"`+c.roots[0].Name()+`":`)
			if i < 0 {
				t.Fatalf("want has no %s component", c.roots[0].Name())
			}
			want := c.want[:i] + `}`
			if got := walkJSON(t, nil, c.roots[1]); got != want {
				t.Errorf("%v:\n got  %s\n want %s", c.roots[1], got, want)
			}
		})
	}
}

type (
	inlA struct {
		Bs []inlB `json:"bs"`
		C  inlC   `json:"c"`
	}
	inlB struct {
		A *inlA `json:"a"`
	}
	// inlC is reached from the cycle but lies on none.
	inlC struct {
		N int `json:"n"`
	}
	inlAH struct {
		V inlA `json:"v"`
	}
	inlBH struct {
		V inlB `json:"v"`
	}

	inlX struct {
		Y []inlY `json:"y"`
	}
	inlY struct {
		Z map[string]inlZ `json:"z"`
	}
	inlZ struct {
		X *inlX  `json:"x"`
		Y []inlY `json:"y"`
	}
	inlXH struct {
		V inlX `json:"v"`
	}
	inlYH struct {
		V inlY `json:"v"`
	}
	inlZH struct {
		V inlZ `json:"v"`
	}
)

func (inlA) InlineJSONSchema() {}
func (inlB) InlineJSONSchema() {}
func (inlC) InlineJSONSchema() {}
func (inlX) InlineJSONSchema() {}
func (inlY) InlineJSONSchema() {}
func (inlZ) InlineJSONSchema() {}

// TestInlineCycleIsComponents pins that every InlineJSONSchema type on a
// cycle of inline types is a component, whichever of them the walk enters
// first, while an inline type off the cycle stays inline.
func TestInlineCycleIsComponents(t *testing.T) {
	limitStack(t)
	for _, c := range []struct {
		name  string
		roots []reflect.Type
		want  string
	}{
		{"mutual", []reflect.Type{reflect.TypeFor[inlAH](), reflect.TypeFor[inlBH]()},
			`{"inlA":{"type":"object","properties":{"bs":{"type":["array","null"],"items":{"$ref":"#/components/schemas/inlB"}},"c":{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"]}},"required":["bs","c"]},` +
				holderJSON("inlAH", "inlA") + `,` +
				`"inlB":{"type":"object","properties":{"a":{"anyOf":[{"$ref":"#/components/schemas/inlA"},{"type":"null"}]}},"required":["a"]},` +
				holderJSON("inlBH", "inlB") + `}`},
		{"three", []reflect.Type{reflect.TypeFor[inlXH](), reflect.TypeFor[inlYH](), reflect.TypeFor[inlZH]()},
			`{"inlX":{"type":"object","properties":{"y":{"type":["array","null"],"items":{"$ref":"#/components/schemas/inlY"}}},"required":["y"]},` +
				holderJSON("inlXH", "inlX") + `,` +
				`"inlY":{"type":"object","properties":{"z":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/inlZ"}}},"required":["z"]},` +
				holderJSON("inlYH", "inlY") + `,` +
				`"inlZ":{"type":"object","properties":{"x":{"anyOf":[{"$ref":"#/components/schemas/inlX"},{"type":"null"}]},"y":{"type":["array","null"],"items":{"$ref":"#/components/schemas/inlY"}}},"required":["x","y"]},` +
				holderJSON("inlZH", "inlZ") + `}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, roots := range permutations(c.roots) {
				if got := walkJSON(t, nil, roots...); got != c.want {
					t.Errorf("%v:\n got  %s\n want %s", roots, got, c.want)
				}
			}
		})
	}
}

type (
	inlWrap struct {
		T inlTree `json:"t"`
	}
	inlTree struct {
		Kids []inlTree `json:"kids"`
	}
	inlWrapHolder struct {
		V inlWrap   `json:"v"`
		W []inlWrap `json:"w"`
	}
	inlLeaf struct {
		N int `json:"n"`
	}
	// inlHeld holds itself only through an interface's value, which ends.
	inlHeld struct {
		V any `json:"v"`
	}
	inlHeldArms   struct{ N int }
	inlHeldHolder struct {
		A inlHeldArms `json:"a"`
	}
	inlLeafHolder struct {
		A inlLeaf             `json:"a"`
		B []inlLeaf           `json:"b"`
		C map[string]*inlLeaf `json:"c"`
		D *inlLeaf            `json:"d"`
	}
)

func (inlWrap) InlineJSONSchema()          {}
func (inlLeaf) InlineJSONSchema()          {}
func (inlHeld) InlineJSONSchema()          {}
func (inlHeldArms) JSONSchemaOneOf() []any { return []any{inlHeld{V: inlHeld{V: 1}}} }

// TestInlineWithoutCycleStaysInline pins that an InlineJSONSchema type on no
// cycle of inline types is inlined at every reach, also when it reaches a
// recursive type that is a component or holds itself in an interface's value.
func TestInlineWithoutCycleStaysInline(t *testing.T) {
	limitStack(t)
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[inlWrapHolder](),
			`{"inlTree":{"type":"object","properties":{"kids":{"type":["array","null"],"items":{"$ref":"#/components/schemas/inlTree"}}},"required":["kids"]},` +
				`"inlWrapHolder":{"type":"object","properties":{"v":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/inlTree"}},"required":["t"]},` +
				`"w":{"type":["array","null"],"items":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/inlTree"}},"required":["t"]}}},"required":["v","w"]}}`},
		{reflect.TypeFor[inlLeafHolder](),
			`{"inlLeafHolder":{"type":"object","properties":{"a":{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"]},` +
				`"b":{"type":["array","null"],"items":{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"]}},` +
				`"c":{"type":["object","null"],"additionalProperties":{"type":["object","null"],"properties":{"n":{"type":"integer","format":"int64"}},"required":["n"]}},` +
				`"d":{"type":["object","null"],"properties":{"n":{"type":"integer","format":"int64"}},"required":["n"]}},"required":["a","b","c","d"]}}`},
		{reflect.TypeFor[inlHeldHolder](),
			`{"inlHeldArms":{"oneOf":[{"type":"object","properties":{"v":{"type":["object","null"],"properties":{"v":{"type":["integer","null"],"format":"int64"}},"required":["v"]}},"required":["v"]}]},` +
				`"inlHeldHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/inlHeldArms"}},"required":["a"]}}`},
	} {
		if got := walkJSON(t, nil, c.root); got != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.root, got, c.want)
		}
	}
}

type (
	// inlG ignores T but carries its name, so inlG[Leaf] and
	// inlG[corpus.Leaf] share a component name and reach no Leaf.
	inlG[T any] struct {
		Kids []inlG[T] `json:"kids"`
	}
	inlGHolder struct {
		A inlG[Leaf]        `json:"a"`
		B inlG[corpus.Leaf] `json:"b"`
	}
)

func (inlG[T]) InlineJSONSchema() {}

// TestInlineCycleComponentName pins that a component made of an inline type on
// a cycle is named as any other: an override renames it, and two such types
// claiming one name are refused.
func TestInlineCycleComponentName(t *testing.T) {
	limitStack(t)
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[inlNodeHolder]()},
		map[reflect.Type]string{reflect.TypeFor[inlNode](): "Tree"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(raw); got != `{"Tree":{"type":"object","properties":{"name":{"type":"string"},"children":{"type":["array","null"],"items":{"$ref":"#/components/schemas/Tree"}}},"required":["name","children"]},`+
		holderJSON("inlNodeHolder", "Tree")+`}` {
		t.Errorf("override:\n got %s", got)
	}

	_, err = reflectWith(t, nil, reflect.TypeFor[inlGHolder]())
	a, b := reflect.TypeFor[inlG[Leaf]](), reflect.TypeFor[inlG[corpus.Leaf]]()
	if a.PkgPath()+"."+a.Name() > b.PkgPath()+"."+b.Name() {
		a, b = b, a
	}
	want := "reflector: component name \"" + reflector.ComponentName(a) + "\" claimed by both " + a.String() + " and " + b.String() +
		"; use ReflectComponents' overrides to give one of them a distinct component name"
	if err == nil || err.Error() != want {
		t.Errorf("collision:\n got  %v\n want %s", err, want)
	}
}

type inlSubHolder struct {
	X subLoopInline `json:"x"`
}

// TestInlineCycleThroughSubstitute pins that a cycle of inline types passing
// through a substituted key stays the substitute's error, also when the walk
// enters it at the inline As rather than at the key.
func TestInlineCycleThroughSubstitute(t *testing.T) {
	limitStack(t)
	key := reflect.TypeFor[subLoopK]()
	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{key: {As: reflect.TypeFor[subLoopInline]()}}}
	for _, roots := range permutations([]reflect.Type{reflect.TypeFor[inlSubHolder](), reflect.TypeFor[subLoopHolder]()}) {
		for _, rs := range [][]reflect.Type{roots, roots[:1]} {
			_, err := r.ReflectComponents(rs, nil)
			want := "reflector: Substitutes[" + subPkg + "subLoopK]: As reflector_test.subLoopInline reaches the key again without a named type; name the recursive part"
			if err == nil || err.Error() != want {
				t.Errorf("%v:\n got  %v\n want %s", rs, err, want)
			}
		}
	}
}

type (
	// inlSubSelfFirst and inlSubKeyFirst are an inline As holding its key and,
	// in either field order, a cycle of their own that makes them components.
	inlSubSelfFirst struct {
		Self []inlSubSelfFirst `json:"self"`
		K    subLoopK          `json:"k"`
	}
	inlSubKeyFirst struct {
		K    subLoopK         `json:"k"`
		Self []inlSubKeyFirst `json:"self"`
	}
	inlSubSelfHolder struct {
		X inlSubSelfFirst `json:"x"`
	}
	inlSubKeyHolder struct {
		X inlSubKeyFirst `json:"x"`
	}
)

func (inlSubSelfFirst) InlineJSONSchema() {}
func (inlSubKeyFirst) InlineJSONSchema()  {}

// TestInlineCycleCutsSubstitute pins that an inline As that is a component by
// a cycle of its own cuts its key's recursion with its $ref, whichever field
// the walk meets first and whichever root reaches it first.
func TestInlineCycleCutsSubstitute(t *testing.T) {
	limitStack(t)
	key := reflect.TypeFor[subLoopK]()
	ref := func(name string) string { return `{"$ref":"#/components/schemas/` + name + `"}` }
	for _, c := range []struct {
		as     reflect.Type
		holder reflect.Type
		want   string
	}{
		{reflect.TypeFor[inlSubSelfFirst](), reflect.TypeFor[inlSubSelfHolder](),
			`{"inlSubSelfFirst":{"type":"object","properties":{"self":{"type":["array","null"],"items":` + ref("inlSubSelfFirst") + `},"k":` + ref("inlSubSelfFirst") + `},"required":["self","k"]},` +
				`"inlSubSelfHolder":{"type":"object","properties":{"x":` + ref("inlSubSelfFirst") + `},"required":["x"]},` +
				`"subLoopHolder":{"type":"object","properties":{"f":` + ref("inlSubSelfFirst") + `},"required":["f"]}}`},
		{reflect.TypeFor[inlSubKeyFirst](), reflect.TypeFor[inlSubKeyHolder](),
			`{"inlSubKeyFirst":{"type":"object","properties":{"k":` + ref("inlSubKeyFirst") + `,"self":{"type":["array","null"],"items":` + ref("inlSubKeyFirst") + `}},"required":["k","self"]},` +
				`"inlSubKeyHolder":{"type":"object","properties":{"x":` + ref("inlSubKeyFirst") + `},"required":["x"]},` +
				`"subLoopHolder":{"type":"object","properties":{"f":` + ref("inlSubKeyFirst") + `},"required":["f"]}}`},
	} {
		r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{key: {As: c.as}}}
		for _, roots := range permutations([]reflect.Type{reflect.TypeFor[subLoopHolder](), c.holder}) {
			if got := walkJSON(t, r, roots...); got != c.want {
				t.Errorf("%v:\n got  %s\n want %s", roots, got, c.want)
			}
		}
	}
}

type (
	inlK0 struct {
		F1 []inlK1 `json:"f1"`
		F2 []inlK2 `json:"f2"`
		F3 []inlK3 `json:"f3"`
		F4 []inlK4 `json:"f4"`
		F5 []inlK5 `json:"f5"`
		F6 []inlK6 `json:"f6"`
	}
	inlK1 struct {
		F0 []inlK0 `json:"f0"`
		F2 []inlK2 `json:"f2"`
		F3 []inlK3 `json:"f3"`
		F4 []inlK4 `json:"f4"`
		F5 []inlK5 `json:"f5"`
		F6 []inlK6 `json:"f6"`
	}
	inlK2 struct {
		F0 []inlK0 `json:"f0"`
		F1 []inlK1 `json:"f1"`
		F3 []inlK3 `json:"f3"`
		F4 []inlK4 `json:"f4"`
		F5 []inlK5 `json:"f5"`
		F6 []inlK6 `json:"f6"`
	}
	inlK3 struct {
		F0 []inlK0 `json:"f0"`
		F1 []inlK1 `json:"f1"`
		F2 []inlK2 `json:"f2"`
		F4 []inlK4 `json:"f4"`
		F5 []inlK5 `json:"f5"`
		F6 []inlK6 `json:"f6"`
	}
	inlK4 struct {
		F0 []inlK0 `json:"f0"`
		F1 []inlK1 `json:"f1"`
		F2 []inlK2 `json:"f2"`
		F3 []inlK3 `json:"f3"`
		F5 []inlK5 `json:"f5"`
		F6 []inlK6 `json:"f6"`
	}
	inlK5 struct {
		F0 []inlK0 `json:"f0"`
		F1 []inlK1 `json:"f1"`
		F2 []inlK2 `json:"f2"`
		F3 []inlK3 `json:"f3"`
		F4 []inlK4 `json:"f4"`
		F6 []inlK6 `json:"f6"`
	}
	inlK6 struct {
		F0 []inlK0 `json:"f0"`
		F1 []inlK1 `json:"f1"`
		F2 []inlK2 `json:"f2"`
		F3 []inlK3 `json:"f3"`
		F4 []inlK4 `json:"f4"`
		F5 []inlK5 `json:"f5"`
	}
	inlKHolder struct {
		V inlK0 `json:"v"`
	}
)

func (inlK0) InlineJSONSchema() {}
func (inlK1) InlineJSONSchema() {}
func (inlK2) InlineJSONSchema() {}
func (inlK3) InlineJSONSchema() {}
func (inlK4) InlineJSONSchema() {}
func (inlK5) InlineJSONSchema() {}
func (inlK6) InlineJSONSchema() {}

// TestInlineCompleteCycle pins that a cycle where every inline type reaches
// every other ends, each a component; the first census walks every simple path
// through them, which grows factorially with their number.
func TestInlineCompleteCycle(t *testing.T) {
	limitStack(t)
	const n = 7
	var want strings.Builder
	want.WriteString("{")
	for i := range n {
		fmt.Fprintf(&want, `"inlK%d":{"type":"object","properties":{`, i)
		var req []string
		for j := range n {
			if j == i {
				continue
			}
			if len(req) > 0 {
				want.WriteString(",")
			}
			fmt.Fprintf(&want, `"f%d":{"type":["array","null"],"items":{"$ref":"#/components/schemas/inlK%d"}}`, j, j)
			req = append(req, fmt.Sprintf(`"f%d"`, j))
		}
		fmt.Fprintf(&want, `},"required":[%s]},`, strings.Join(req, ","))
	}
	want.WriteString(holderJSON("inlKHolder", "inlK0") + "}")
	if got := walkJSON(t, nil, reflect.TypeFor[inlKHolder]()); got != want.String() {
		t.Errorf("got  %s\nwant %s", got, want.String())
	}
}
