package reflector_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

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

// TestInlineCompleteCycle pins that a group of seven inline types each
// reaching every other ends with each a component, within a small allocation
// bound that walking every simple path through them exceeds.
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
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	got := walkJSON(t, nil, reflect.TypeFor[inlKHolder]())
	runtime.ReadMemStats(&after)
	if got != want.String() {
		t.Errorf("got  %s\nwant %s", got, want.String())
	}
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 16<<20 {
		t.Errorf("allocated %d bytes, want at most %d", alloc, 16<<20)
	}
}

type (
	// inlP0..inlP2 reach each other, as do inlQ0..inlQ2, and inlP2 and then
	// inlP1 reach the Q group, which reaches no P back.
	inlP0 struct {
		P1 []inlP1 `json:"p1"`
		P2 []inlP2 `json:"p2"`
		S  inlS    `json:"s"`
	}
	inlP1 struct {
		P0 []inlP0 `json:"p0"`
		P2 []inlP2 `json:"p2"`
		S  inlS    `json:"s"`
		Q0 []inlQ0 `json:"q0"`
	}
	inlP2 struct {
		P0 []inlP0 `json:"p0"`
		P1 []inlP1 `json:"p1"`
		Q0 []inlQ0 `json:"q0"`
	}
	inlQ0 struct {
		Q1 []inlQ1 `json:"q1"`
		Q2 []inlQ2 `json:"q2"`
	}
	inlQ1 struct {
		Q0 []inlQ0 `json:"q0"`
		Q2 []inlQ2 `json:"q2"`
	}
	inlQ2 struct {
		Q0 []inlQ0 `json:"q0"`
		Q1 []inlQ1 `json:"q1"`
	}
	// inlS is reached from the P group and lies on no cycle.
	inlS struct {
		N int `json:"n"`
	}
	inlPH struct {
		V inlP0 `json:"v"`
	}
	inlQH struct {
		V inlQ1 `json:"v"`
	}
	inlSH struct {
		V inlS `json:"v"`
	}

	// inlR0..inlR3 reach each other, and inlR3 also reaches inlR1 through
	// inlRN, a definition.
	inlR0 struct {
		R1 []inlR1 `json:"r1"`
		R2 []inlR2 `json:"r2"`
		R3 []inlR3 `json:"r3"`
	}
	inlR1 struct {
		R0 []inlR0 `json:"r0"`
		R2 []inlR2 `json:"r2"`
		R3 []inlR3 `json:"r3"`
	}
	inlR2 struct {
		R0 []inlR0 `json:"r0"`
		R1 []inlR1 `json:"r1"`
		R3 []inlR3 `json:"r3"`
	}
	inlR3 struct {
		R0 []inlR0 `json:"r0"`
		R1 []inlR1 `json:"r1"`
		R2 []inlR2 `json:"r2"`
		N  inlRN   `json:"n"`
	}
	inlRN struct {
		R1 []inlR1 `json:"r1"`
	}
	inlRH0 struct {
		V inlR0 `json:"v"`
	}
	inlRH2 struct {
		V inlR2 `json:"v"`
	}
)

func (inlP0) InlineJSONSchema() {}
func (inlP1) InlineJSONSchema() {}
func (inlP2) InlineJSONSchema() {}
func (inlQ0) InlineJSONSchema() {}
func (inlQ1) InlineJSONSchema() {}
func (inlQ2) InlineJSONSchema() {}
func (inlS) InlineJSONSchema()  {}
func (inlR0) InlineJSONSchema() {}
func (inlR1) InlineJSONSchema() {}
func (inlR2) InlineJSONSchema() {}
func (inlR3) InlineJSONSchema() {}

type (
	// inlEU has a pointer-receiver MarshalText: as a map value it is an
	// object reaching inlEA, and as a slice element a string reaching nothing.
	inlEA struct {
		M map[string]inlEU `json:"m"`
		T []inlET          `json:"t"`
	}
	inlEU struct {
		A []inlEA `json:"a"`
	}
	inlET struct {
		U []inlEU `json:"u"`
	}
	inlEH struct {
		V inlEA `json:"v"`
	}
	inlETH struct {
		V inlET `json:"v"`
	}

	// inlFA is inlEA with its fields swapped, so inlFU is met as a string
	// before it is met as an object.
	inlFA struct {
		T []inlFT          `json:"t"`
		M map[string]inlFU `json:"m"`
	}
	inlFU struct {
		A []inlFA `json:"a"`
	}
	inlFT struct {
		U []inlFU `json:"u"`
	}
	inlFH struct {
		V inlFA `json:"v"`
	}
	inlFTH struct {
		V inlFT `json:"v"`
	}
)

func (inlEA) InlineJSONSchema()             {}
func (inlEU) InlineJSONSchema()             {}
func (*inlEU) MarshalText() ([]byte, error) { return nil, nil }
func (inlET) InlineJSONSchema()             {}
func (inlFA) InlineJSONSchema()             {}
func (inlFU) InlineJSONSchema()             {}
func (*inlFU) MarshalText() ([]byte, error) { return nil, nil }
func (inlFT) InlineJSONSchema()             {}

type (
	// inlMT has a pointer-receiver MarshalText: as a map value it is an object
	// reaching inlMY, and as a slice element a string. inlMY and inlMW reach
	// each other.
	inlMT struct {
		A []inlMA `json:"a"`
	}
	inlMA struct {
		Y []inlMY `json:"y"`
	}
	inlMY struct {
		T []inlMT `json:"t"`
		W []inlMW `json:"w"`
	}
	inlMW struct {
		Y []inlMY `json:"y"`
	}
	inlMYH struct {
		V []inlMY `json:"v"`
	}
	inlMTH struct {
		V map[string]inlMT `json:"v"`
	}

	// inlNT is reached as a map value and again as the field of inlNS, itself
	// a map value.
	inlNT struct {
		B []inlNB `json:"b"`
	}
	inlNB struct {
		S map[string]inlNS `json:"s"`
	}
	inlNS struct {
		T inlNT `json:"t"`
	}
	inlNTH struct {
		V map[string]inlNT `json:"v"`
	}
	inlNBH struct {
		V inlNB `json:"v"`
	}
)

func (inlMT) InlineJSONSchema()             {}
func (*inlMT) MarshalText() ([]byte, error) { return nil, nil }
func (inlMA) InlineJSONSchema()             {}
func (inlMY) InlineJSONSchema()             {}
func (inlMW) InlineJSONSchema()             {}
func (inlNT) InlineJSONSchema()             {}
func (*inlNT) MarshalText() ([]byte, error) { return nil, nil }
func (inlNB) InlineJSONSchema()             {}
func (inlNS) InlineJSONSchema()             {}

type (
	// inlVX's arms depend on its receiver: the template inlVZ hands out
	// reaches inlVY, which reaches inlVZ back, while its zero value has none.
	inlVX struct {
		Back bool    `json:"back"`
		Self []inlVX `json:"self"`
	}
	inlVY struct {
		Z []inlVZ `json:"z"`
	}
	inlVZ struct {
		N int `json:"n"`
	}
	// inlVW meets inlVX's zero value first, at the key of the template reach.
	inlVW struct {
		A []inlVX `json:"a"`
		C []inlVZ `json:"c"`
	}
	inlVH struct {
		V inlVW `json:"v"`
	}
	inlVXH struct {
		V []inlVX `json:"v"`
	}

	// inlUT declares a string, which inlUW's doc tag rejects behind two
	// pointers; the retry walks inlUT's fields, on a cycle with inlUQ and
	// inlUW, and meets inlUT again as a map value. inlUR and inlUS reach
	// inlUT's declaration afterwards, which reaches nothing.
	inlUT struct {
		Q []inlUQ `json:"q"`
	}
	inlUQ struct {
		W []inlUW          `json:"w"`
		M map[string]inlUT `json:"m"`
	}
	inlUW struct {
		T **inlUT `json:"t" doc:"x"`
		R []inlUR `json:"r"`
		S []inlUS `json:"s"`
	}
	inlUR struct {
		T []inlUT `json:"t"`
	}
	inlUS struct {
		M map[string]inlUT `json:"m"`
	}
	inlUH struct {
		V []inlUW `json:"v"`
	}
	inlURH struct {
		V []inlUR `json:"v"`
	}
)

func (inlVX) InlineJSONSchema() {}
func (x inlVX) JSONSchemaOneOf() []any {
	if x.Back {
		return []any{inlVY{}}
	}
	return nil
}
func (inlVY) InlineJSONSchema()      {}
func (inlVZ) InlineJSONSchema()      {}
func (inlVZ) JSONSchemaOneOf() []any { return []any{inlVX{Back: true}} }
func (inlVW) InlineJSONSchema()      {}
func (inlUT) InlineJSONSchema()      {}
func (inlUT) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"string","description":"d"}`), nil
}
func (inlUQ) InlineJSONSchema() {}
func (inlUW) InlineJSONSchema() {}
func (inlUR) InlineJSONSchema() {}
func (inlUS) InlineJSONSchema() {}

type (
	// inlDF meets inlDV after inlDV is walked while its group is still open;
	// inlDE and inlDD reach inlDR back only through inlDF.
	inlDR struct {
		V []inlDV `json:"v"`
		E []inlDE `json:"e"`
	}
	inlDV struct {
		R []inlDR `json:"r"`
	}
	inlDE struct {
		D []inlDD `json:"d"`
	}
	inlDD struct {
		F []inlDF `json:"f"`
	}
	inlDF struct {
		V []inlDV `json:"v"`
	}
	inlDH struct {
		X []inlDR `json:"x"`
	}
)

func (inlDR) InlineJSONSchema() {}
func (inlDV) InlineJSONSchema() {}
func (inlDE) InlineJSONSchema() {}
func (inlDD) InlineJSONSchema() {}
func (inlDF) InlineJSONSchema() {}

// TestInlineSCCShapes pins the components of groups of inline types that
// reach each other: a group another group reaches is its own, an inline type
// several members reach stays inline at each reach, a member reached again
// through a definition is walked there anew, a group met again while open
// takes in every type on the way, and a type whose pointer codec
// makes it a string where addressable joins a group only where it is not: a
// reach of its string form ends the cycle there. A template value and a
// retried rejected hook are walked anew, their types reaching what the zero
// value or the hook does not.
func TestInlineSCCShapes(t *testing.T) {
	limitStack(t)
	arr := func(field, name string) string {
		return `"` + field + `":{"type":["array","null"],"items":{"$ref":"#/components/schemas/` + name + `"}}`
	}
	obj := func(name string, fields ...string) string {
		var req []string
		for _, f := range fields {
			req = append(req, f[:strings.Index(f[1:], `"`)+2])
		}
		return `"` + name + `":{"type":"object","properties":{` + strings.Join(fields, ",") + `},"required":[` + strings.Join(req, ",") + `]}`
	}
	s := `"s":{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"]}`
	m := func(name string) string {
		return `{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/` + name + `"}}`
	}
	// inlNT is written as its fields as a map value, which the marshaler check
	// asks to acknowledge.
	ackNT := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[inlNT](): true}}
	// inlNB, whose map values hold inlNT as an addressable field: a string.
	nb := `{"type":"object","properties":{"s":{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"t":{"type":"string"}},"required":["t"]}}},"required":["s"]}`
	// inlUT's declaration, as inlUR and a map value write it.
	ud := `{"type":"string","description":"d"}`
	ur := `{"type":"object","properties":{"t":{"type":["array","null"],"items":` + ud + `}},"required":["t"]}`
	um := `{"type":["object","null"],"additionalProperties":` + ud + `}`
	// The codec types' slice element, whose MarshalText writes a string.
	text := `{"type":"object","properties":{"u":{"type":["array","null"],"items":{"type":"string"}}},"required":["u"]}`
	p := obj("inlP0", arr("p1", "inlP1"), arr("p2", "inlP2"), s) + `,` +
		obj("inlP1", arr("p0", "inlP0"), arr("p2", "inlP2"), s, arr("q0", "inlQ0")) + `,` +
		obj("inlP2", arr("p0", "inlP0"), arr("p1", "inlP1"), arr("q0", "inlQ0")) + `,` +
		holderJSON("inlPH", "inlP0") + `,` +
		obj("inlQ0", arr("q1", "inlQ1"), arr("q2", "inlQ2")) + `,` +
		obj("inlQ1", arr("q0", "inlQ0"), arr("q2", "inlQ2")) + `,` +
		obj("inlQ2", arr("q0", "inlQ0"), arr("q1", "inlQ1"))
	for _, c := range []struct {
		name  string
		r     *reflector.Reflector
		roots []reflect.Type
		want  string
	}{
		{"bridge", nil, []reflect.Type{reflect.TypeFor[inlPH](), reflect.TypeFor[inlQH]()},
			`{` + p + `,` + holderJSON("inlQH", "inlQ1") + `}`},
		{"shared-leaf", nil, []reflect.Type{reflect.TypeFor[inlPH](), reflect.TypeFor[inlSH]()},
			`{` + p + `,"inlSH":{"type":"object","properties":{"v":{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"]}},"required":["v"]}}`},
		{"skip-open", nil, []reflect.Type{reflect.TypeFor[inlRH0](), reflect.TypeFor[inlRH2](), reflect.TypeFor[inlRN]()},
			`{` + obj("inlR0", arr("r1", "inlR1"), arr("r2", "inlR2"), arr("r3", "inlR3")) + `,` +
				obj("inlR1", arr("r0", "inlR0"), arr("r2", "inlR2"), arr("r3", "inlR3")) + `,` +
				obj("inlR2", arr("r0", "inlR0"), arr("r1", "inlR1"), arr("r3", "inlR3")) + `,` +
				obj("inlR3", arr("r0", "inlR0"), arr("r1", "inlR1"), arr("r2", "inlR2"), `"n":{"$ref":"#/components/schemas/inlRN"}`) + `,` +
				holderJSON("inlRH0", "inlR0") + `,` + holderJSON("inlRH2", "inlR2") + `,` +
				obj("inlRN", arr("r1", "inlR1")) + `}`},
		{"codec-reach", nil, []reflect.Type{reflect.TypeFor[inlEH](), reflect.TypeFor[inlETH]()},
			`{"inlEA":{"type":"object","properties":{"m":` + m("inlEU") + `,"t":{"type":["array","null"],"items":` + text + `}},"required":["m","t"]},` +
				holderJSON("inlEH", "inlEA") + `,"inlETH":{"type":"object","properties":{"v":` + text + `},"required":["v"]},` +
				obj("inlEU", arr("a", "inlEA")) + `}`},
		{"codec-other-form", nil, []reflect.Type{reflect.TypeFor[inlMYH](), reflect.TypeFor[inlMTH]()},
			`{"inlMTH":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"a":{"type":["array","null"],"items":` +
				`{"type":"object","properties":{` + arr("y", "inlMY") + `},"required":["y"]}}},"required":["a"]}}},"required":["v"]},` +
				obj("inlMW", arr("y", "inlMY")) + `,` +
				obj("inlMY", `"t":{"type":["array","null"],"items":{"type":"string"}}`, arr("w", "inlMW")) + `,` +
				obj("inlMYH", arr("v", "inlMY")) + `}`},
		{"codec-field-in-map-value", ackNT, []reflect.Type{reflect.TypeFor[inlNTH](), reflect.TypeFor[inlNBH]()},
			`{"inlNBH":{"type":"object","properties":{"v":` + nb + `},"required":["v"]},` +
				`"inlNTH":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"b":{"type":["array","null"],"items":` + nb + `}},"required":["b"]}}},"required":["v"]}}`},
		{"template-value", nil, []reflect.Type{reflect.TypeFor[inlVH](), reflect.TypeFor[inlVXH]()},
			`{"inlVH":{"type":"object","properties":{"v":{"type":"object","properties":{` + arr("a", "inlVX") + `,` + arr("c", "inlVZ") + `},"required":["a","c"]}},"required":["v"]},` +
				obj("inlVX", `"back":{"type":"boolean"}`, arr("self", "inlVX")) + `,` + obj("inlVXH", arr("v", "inlVX")) + `,` +
				obj("inlVY", arr("z", "inlVZ")) + `,"inlVZ":{"oneOf":[{"oneOf":[{"$ref":"#/components/schemas/inlVY"}]}]}}`},
		{"rejected-hook-retry", nil, []reflect.Type{reflect.TypeFor[inlUH](), reflect.TypeFor[inlURH]()},
			`{` + obj("inlUH", arr("v", "inlUW")) + `,` + obj("inlUQ", arr("w", "inlUW"), `"m":`+um) + `,` +
				`"inlURH":{"type":"object","properties":{"v":{"type":["array","null"],"items":` + ur + `}},"required":["v"]},` +
				`"inlUW":{"type":"object","properties":{"t":{"type":["object","null"],"properties":{` + arr("q", "inlUQ") + `},"required":["q"],"description":"x"},` +
				`"r":{"type":["array","null"],"items":` + ur + `},"s":{"type":["array","null"],"items":{"type":"object","properties":{"m":` + um + `},"required":["m"]}}},"required":["t","r","s"]}}`},
		{"open-group-reached-again", nil, []reflect.Type{reflect.TypeFor[inlDH](), reflect.TypeFor[inlSH]()},
			`{` + obj("inlDD", arr("f", "inlDF")) + `,` + obj("inlDE", arr("d", "inlDD")) + `,` + obj("inlDF", arr("v", "inlDV")) + `,` +
				obj("inlDH", arr("x", "inlDR")) + `,` + obj("inlDR", arr("v", "inlDV"), arr("e", "inlDE")) + `,` + obj("inlDV", arr("r", "inlDR")) + `,` +
				`"inlSH":{"type":"object","properties":{"v":{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"]}},"required":["v"]}}`},
		{"codec-reach-string-first", nil, []reflect.Type{reflect.TypeFor[inlFH](), reflect.TypeFor[inlFTH]()},
			`{"inlFA":{"type":"object","properties":{"t":{"type":["array","null"],"items":` + text + `},"m":` + m("inlFU") + `},"required":["t","m"]},` +
				holderJSON("inlFH", "inlFA") + `,"inlFTH":{"type":"object","properties":{"v":` + text + `},"required":["v"]},` +
				obj("inlFU", arr("a", "inlFA")) + `}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, roots := range permutations(c.roots) {
				if got := walkJSON(t, c.r, roots...); got != c.want {
					t.Errorf("%v:\n got  %s\n want %s", roots, got, c.want)
				}
			}
		})
	}
}

type (
	inlJ0 struct {
		F1  []inlJ1  `json:"f1"`
		F2  []inlJ2  `json:"f2"`
		F3  []inlJ3  `json:"f3"`
		F4  []inlJ4  `json:"f4"`
		F5  []inlJ5  `json:"f5"`
		F6  []inlJ6  `json:"f6"`
		F7  []inlJ7  `json:"f7"`
		F8  []inlJ8  `json:"f8"`
		F9  []inlJ9  `json:"f9"`
		F10 []inlJ10 `json:"f10"`
		F11 []inlJ11 `json:"f11"`
	}
	inlJ1 struct {
		F0  []inlJ0  `json:"f0"`
		F2  []inlJ2  `json:"f2"`
		F3  []inlJ3  `json:"f3"`
		F4  []inlJ4  `json:"f4"`
		F5  []inlJ5  `json:"f5"`
		F6  []inlJ6  `json:"f6"`
		F7  []inlJ7  `json:"f7"`
		F8  []inlJ8  `json:"f8"`
		F9  []inlJ9  `json:"f9"`
		F10 []inlJ10 `json:"f10"`
		F11 []inlJ11 `json:"f11"`
	}
	inlJ2 struct {
		F0  []inlJ0  `json:"f0"`
		F1  []inlJ1  `json:"f1"`
		F3  []inlJ3  `json:"f3"`
		F4  []inlJ4  `json:"f4"`
		F5  []inlJ5  `json:"f5"`
		F6  []inlJ6  `json:"f6"`
		F7  []inlJ7  `json:"f7"`
		F8  []inlJ8  `json:"f8"`
		F9  []inlJ9  `json:"f9"`
		F10 []inlJ10 `json:"f10"`
		F11 []inlJ11 `json:"f11"`
	}
	inlJ3 struct {
		F0  []inlJ0  `json:"f0"`
		F1  []inlJ1  `json:"f1"`
		F2  []inlJ2  `json:"f2"`
		F4  []inlJ4  `json:"f4"`
		F5  []inlJ5  `json:"f5"`
		F6  []inlJ6  `json:"f6"`
		F7  []inlJ7  `json:"f7"`
		F8  []inlJ8  `json:"f8"`
		F9  []inlJ9  `json:"f9"`
		F10 []inlJ10 `json:"f10"`
		F11 []inlJ11 `json:"f11"`
	}
	inlJ4 struct {
		F0  []inlJ0  `json:"f0"`
		F1  []inlJ1  `json:"f1"`
		F2  []inlJ2  `json:"f2"`
		F3  []inlJ3  `json:"f3"`
		F5  []inlJ5  `json:"f5"`
		F6  []inlJ6  `json:"f6"`
		F7  []inlJ7  `json:"f7"`
		F8  []inlJ8  `json:"f8"`
		F9  []inlJ9  `json:"f9"`
		F10 []inlJ10 `json:"f10"`
		F11 []inlJ11 `json:"f11"`
	}
	inlJ5 struct {
		F0  []inlJ0  `json:"f0"`
		F1  []inlJ1  `json:"f1"`
		F2  []inlJ2  `json:"f2"`
		F3  []inlJ3  `json:"f3"`
		F4  []inlJ4  `json:"f4"`
		F6  []inlJ6  `json:"f6"`
		F7  []inlJ7  `json:"f7"`
		F8  []inlJ8  `json:"f8"`
		F9  []inlJ9  `json:"f9"`
		F10 []inlJ10 `json:"f10"`
		F11 []inlJ11 `json:"f11"`
	}
	inlJ6 struct {
		F0  []inlJ0  `json:"f0"`
		F1  []inlJ1  `json:"f1"`
		F2  []inlJ2  `json:"f2"`
		F3  []inlJ3  `json:"f3"`
		F4  []inlJ4  `json:"f4"`
		F5  []inlJ5  `json:"f5"`
		F7  []inlJ7  `json:"f7"`
		F8  []inlJ8  `json:"f8"`
		F9  []inlJ9  `json:"f9"`
		F10 []inlJ10 `json:"f10"`
		F11 []inlJ11 `json:"f11"`
	}
	inlJ7 struct {
		F0  []inlJ0  `json:"f0"`
		F1  []inlJ1  `json:"f1"`
		F2  []inlJ2  `json:"f2"`
		F3  []inlJ3  `json:"f3"`
		F4  []inlJ4  `json:"f4"`
		F5  []inlJ5  `json:"f5"`
		F6  []inlJ6  `json:"f6"`
		F8  []inlJ8  `json:"f8"`
		F9  []inlJ9  `json:"f9"`
		F10 []inlJ10 `json:"f10"`
		F11 []inlJ11 `json:"f11"`
	}
	inlJ8 struct {
		F0  []inlJ0  `json:"f0"`
		F1  []inlJ1  `json:"f1"`
		F2  []inlJ2  `json:"f2"`
		F3  []inlJ3  `json:"f3"`
		F4  []inlJ4  `json:"f4"`
		F5  []inlJ5  `json:"f5"`
		F6  []inlJ6  `json:"f6"`
		F7  []inlJ7  `json:"f7"`
		F9  []inlJ9  `json:"f9"`
		F10 []inlJ10 `json:"f10"`
		F11 []inlJ11 `json:"f11"`
	}
	inlJ9 struct {
		F0  []inlJ0  `json:"f0"`
		F1  []inlJ1  `json:"f1"`
		F2  []inlJ2  `json:"f2"`
		F3  []inlJ3  `json:"f3"`
		F4  []inlJ4  `json:"f4"`
		F5  []inlJ5  `json:"f5"`
		F6  []inlJ6  `json:"f6"`
		F7  []inlJ7  `json:"f7"`
		F8  []inlJ8  `json:"f8"`
		F10 []inlJ10 `json:"f10"`
		F11 []inlJ11 `json:"f11"`
	}
	inlJ10 struct {
		F0  []inlJ0  `json:"f0"`
		F1  []inlJ1  `json:"f1"`
		F2  []inlJ2  `json:"f2"`
		F3  []inlJ3  `json:"f3"`
		F4  []inlJ4  `json:"f4"`
		F5  []inlJ5  `json:"f5"`
		F6  []inlJ6  `json:"f6"`
		F7  []inlJ7  `json:"f7"`
		F8  []inlJ8  `json:"f8"`
		F9  []inlJ9  `json:"f9"`
		F11 []inlJ11 `json:"f11"`
	}
	inlJ11 struct {
		F0  []inlJ0  `json:"f0"`
		F1  []inlJ1  `json:"f1"`
		F2  []inlJ2  `json:"f2"`
		F3  []inlJ3  `json:"f3"`
		F4  []inlJ4  `json:"f4"`
		F5  []inlJ5  `json:"f5"`
		F6  []inlJ6  `json:"f6"`
		F7  []inlJ7  `json:"f7"`
		F8  []inlJ8  `json:"f8"`
		F9  []inlJ9  `json:"f9"`
		F10 []inlJ10 `json:"f10"`
	}
	inlJHolder struct {
		V inlJ0 `json:"v"`
	}
)

func (inlJ0) InlineJSONSchema()  {}
func (inlJ1) InlineJSONSchema()  {}
func (inlJ2) InlineJSONSchema()  {}
func (inlJ3) InlineJSONSchema()  {}
func (inlJ4) InlineJSONSchema()  {}
func (inlJ5) InlineJSONSchema()  {}
func (inlJ6) InlineJSONSchema()  {}
func (inlJ7) InlineJSONSchema()  {}
func (inlJ8) InlineJSONSchema()  {}
func (inlJ9) InlineJSONSchema()  {}
func (inlJ10) InlineJSONSchema() {}
func (inlJ11) InlineJSONSchema() {}

// TestInlineCompleteCycleBounded pins that a group of twelve inline types
// each reaching every other ends with each a component in bounded time and
// memory, where walking every simple path through them would not end.
func TestInlineCompleteCycleBounded(t *testing.T) {
	limitStack(t)
	const n = 12
	var comps []string
	for i := range n {
		var props, req []string
		for j := range n {
			if j != i {
				props = append(props, fmt.Sprintf(`"f%d":{"type":["array","null"],"items":{"$ref":"#/components/schemas/inlJ%d"}}`, j, j))
				req = append(req, fmt.Sprintf(`"f%d"`, j))
			}
		}
		comps = append(comps, fmt.Sprintf(`"inlJ%d":{"type":"object","properties":{%s},"required":[%s]}`, i, strings.Join(props, ","), strings.Join(req, ",")))
	}
	// Components come in name order, where inlJ10 precedes inlJ2.
	slices.Sort(comps)
	want := "{" + strings.Join(comps, ",") + "," + holderJSON("inlJHolder", "inlJ0") + "}"
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	start := time.Now()
	got := walkJSON(t, nil, reflect.TypeFor[inlJHolder]())
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if elapsed > time.Second {
		t.Errorf("took %v, want under a second", elapsed)
	}
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 64<<20 {
		t.Errorf("allocated %d bytes, want at most %d", alloc, 64<<20)
	}
}

type (
	inlO0 struct {
		Self []inlO0 `json:"self"`
		A    []inlO1 `json:"a"`
		B    []inlO1 `json:"b"`
	}
	inlO1 struct {
		Self []inlO1 `json:"self"`
		A    []inlO2 `json:"a"`
		B    []inlO2 `json:"b"`
	}
	inlO2 struct {
		Self []inlO2 `json:"self"`
		A    []inlO3 `json:"a"`
		B    []inlO3 `json:"b"`
	}
	inlO3 struct {
		Self []inlO3 `json:"self"`
		A    []inlO4 `json:"a"`
		B    []inlO4 `json:"b"`
	}
	inlO4 struct {
		Self []inlO4 `json:"self"`
		A    []inlO5 `json:"a"`
		B    []inlO5 `json:"b"`
	}
	inlO5 struct {
		Self []inlO5 `json:"self"`
		A    []inlO6 `json:"a"`
		B    []inlO6 `json:"b"`
	}
	inlO6 struct {
		Self []inlO6 `json:"self"`
		A    []inlO7 `json:"a"`
		B    []inlO7 `json:"b"`
	}
	inlO7 struct {
		Self []inlO7 `json:"self"`
		A    []inlO8 `json:"a"`
		B    []inlO8 `json:"b"`
	}
	inlO8 struct {
		Self []inlO8 `json:"self"`
		A    []inlO9 `json:"a"`
		B    []inlO9 `json:"b"`
	}
	inlO9 struct {
		Self []inlO9  `json:"self"`
		A    []inlO10 `json:"a"`
		B    []inlO10 `json:"b"`
	}
	inlO10 struct {
		Self []inlO10 `json:"self"`
		A    []inlO11 `json:"a"`
		B    []inlO11 `json:"b"`
	}
	inlO11 struct {
		Self []inlO11 `json:"self"`
	}
	inlOHolder struct {
		V []inlO0 `json:"v"`
	}
)

func (inlO0) InlineJSONSchema()  {}
func (inlO1) InlineJSONSchema()  {}
func (inlO2) InlineJSONSchema()  {}
func (inlO3) InlineJSONSchema()  {}
func (inlO4) InlineJSONSchema()  {}
func (inlO5) InlineJSONSchema()  {}
func (inlO6) InlineJSONSchema()  {}
func (inlO7) InlineJSONSchema()  {}
func (inlO8) InlineJSONSchema()  {}
func (inlO9) InlineJSONSchema()  {}
func (inlO10) InlineJSONSchema() {}
func (inlO11) InlineJSONSchema() {}

// TestInlineSelfReachChainBounded pins that a chain of inline types, each
// reaching itself and the next twice, ends with each a component within a
// small allocation bound, which walking each type again at every reach exceeds.
func TestInlineSelfReachChainBounded(t *testing.T) {
	limitStack(t)
	const n = 12
	var comps []string
	for i := range n {
		props := []string{fmt.Sprintf(`"self":{"type":["array","null"],"items":{"$ref":"#/components/schemas/inlO%d"}}`, i)}
		req := `"self"`
		if i < n-1 {
			for _, f := range []string{"a", "b"} {
				props = append(props, fmt.Sprintf(`"%s":{"type":["array","null"],"items":{"$ref":"#/components/schemas/inlO%d"}}`, f, i+1))
			}
			req += `,"a","b"`
		}
		comps = append(comps, fmt.Sprintf(`"inlO%d":{"type":"object","properties":{%s},"required":[%s]}`, i, strings.Join(props, ","), req))
	}
	slices.Sort(comps)
	want := "{" + strings.Join(comps, ",") + `,"inlOHolder":{"type":"object","properties":{"v":{"type":["array","null"],"items":{"$ref":"#/components/schemas/inlO0"}}},"required":["v"]}}`
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	got := walkJSON(t, nil, reflect.TypeFor[inlOHolder]())
	runtime.ReadMemStats(&after)
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 16<<20 {
		t.Errorf("allocated %d bytes, want at most %d", alloc, 16<<20)
	}
}
