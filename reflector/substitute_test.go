package reflector_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/jsonshape"
	"github.com/qrotux/wireleaf/reflector"
)

type subRoot struct {
	A string `json:"a"`
}

type (
	subKey   struct{ V int }
	subOther struct{ V int }
	subWire  struct{ S string }
)

type subDeclared struct{ V int }

func (subDeclared) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"string"}`), nil }

const subPkg = "github.com/qrotux/wireleaf/reflector_test."

func TestSubstitutesValidation(t *testing.T) {
	key := reflect.TypeFor[subKey]()
	other := reflect.TypeFor[subOther]()
	wire := reflect.TypeFor[subWire]()
	root := reflect.TypeFor[subRoot]()
	prefix := func(name string) string { return "reflector: Substitutes[" + name + "]: " }

	cases := []struct {
		name  string
		subs  map[reflect.Type]reflector.Substitute
		roots []reflect.Type
		want  string
	}{
		{
			name: "nil As",
			subs: map[reflect.Type]reflector.Substitute{key: {}},
			want: prefix(subPkg+"subKey") + "As is nil",
		},
		{
			name: "As is the key",
			subs: map[reflect.Type]reflector.Substitute{key: {As: key}},
			want: prefix(subPkg+"subKey") + "As is the key itself",
		},
		{
			name: "As is the key under a pointer key",
			subs: map[reflect.Type]reflector.Substitute{reflect.PointerTo(key): {As: key}},
			want: prefix(subPkg+"subKey") + "As is the key itself",
		},
		{
			name: "As is itself a key",
			subs: map[reflect.Type]reflector.Substitute{key: {As: other}, other: {As: wire}},
			want: prefix(subPkg+"subKey") + "As " + subPkg + "subOther is itself substituted; chains are not supported",
		},
		{
			name: "As is itself a key under a pointer key",
			subs: map[reflect.Type]reflector.Substitute{key: {As: other}, reflect.PointerTo(other): {As: wire}},
			want: prefix(subPkg+"subKey") + "As " + subPkg + "subOther is itself substituted; chains are not supported",
		},
		{
			name: "As is a pointer",
			subs: map[reflect.Type]reflector.Substitute{key: {As: reflect.PointerTo(wire)}},
			want: prefix(subPkg+"subKey") + "As *reflector_test.subWire is a pointer; describe a null with Null",
		},
		{
			name: "unnamed key",
			subs: map[reflect.Type]reflector.Substitute{reflect.TypeFor[[]string](): {As: wire}},
			want: prefix("[]string") + "the key must be a named, non-interface type",
		},
		{
			name: "interface key",
			subs: map[reflect.Type]reflector.Substitute{reflect.TypeFor[fmt.Stringer](): {As: wire}},
			want: prefix("fmt.Stringer") + "the key must be a named, non-interface type",
		},
		{
			name:  "key requested as a root",
			subs:  map[reflect.Type]reflector.Substitute{key: {As: wire}},
			roots: []reflect.Type{root, key},
			want:  prefix(subPkg+"subKey") + "a substituted type cannot be a requested root",
		},
		{
			name:  "pointer to key requested as a root",
			subs:  map[reflect.Type]reflector.Substitute{key: {As: wire}},
			roots: []reflect.Type{reflect.PointerTo(key)},
			want:  prefix(subPkg+"subKey") + "a substituted type cannot be a requested root",
		},
		{
			name: "key given twice through pointers with different entries",
			subs: map[reflect.Type]reflector.Substitute{key: {As: wire}, reflect.PointerTo(key): {As: wire, Null: true}},
			want: prefix(subPkg+"subKey") + "given twice through pointers with different entries",
		},
		{
			name: "first bad key by name",
			subs: map[reflect.Type]reflector.Substitute{
				wire:                        {},
				other:                       {As: other},
				key:                         {As: reflect.PointerTo(wire)},
				reflect.TypeFor[[]string](): {As: wire},
			},
			want: prefix("[]string") + "the key must be a named, non-interface type",
		},
		{
			name: "first bad named key by name",
			subs: map[reflect.Type]reflector.Substitute{
				wire:  {},
				other: {As: other},
				key:   {As: reflect.PointerTo(wire)},
			},
			want: prefix(subPkg+"subKey") + "As *reflector_test.subWire is a pointer; describe a null with Null",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			roots := tc.roots
			if roots == nil {
				roots = []reflect.Type{root}
			}
			r := &reflector.Reflector{Substitutes: tc.subs}
			// Several runs, since a map's iteration order varies between them.
			for range 20 {
				_, err := r.ReflectComponents(roots, nil)
				if err == nil {
					t.Fatalf("want error %q, got nil", tc.want)
				}
				if err.Error() != tc.want {
					t.Fatalf("error:\n got %q\nwant %q", err.Error(), tc.want)
				}
			}
		})
	}
}

func TestSubstitutesAccepted(t *testing.T) {
	wire := reflect.TypeFor[subWire]()
	key := reflect.TypeFor[subKey]()
	cases := map[string]map[reflect.Type]reflector.Substitute{
		"time.Time key":               {reflect.TypeFor[time.Time](): {As: reflect.TypeFor[string]()}},
		"same entry through pointers": {key: {As: wire, Null: true}, reflect.PointerTo(key): {As: wire, Null: true}},
		"empty":                       {},
	}
	for name, subs := range cases {
		t.Run(name, func(t *testing.T) {
			r := &reflector.Reflector{Substitutes: subs}
			if _, err := r.ReflectComponents([]reflect.Type{reflect.TypeFor[subRoot]()}, nil); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSubstituteOf(t *testing.T) {
	key := reflect.TypeFor[subKey]()
	wire := reflect.TypeFor[subWire]()
	declared := reflect.TypeFor[subDeclared]()
	want := reflector.Substitute{As: wire, Null: true}

	for _, k := range []reflect.Type{key, reflect.PointerTo(key)} {
		r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{k: want}}
		for _, q := range []reflect.Type{key, reflect.PointerTo(key), reflect.PointerTo(reflect.PointerTo(key))} {
			got, ok := r.SubstituteOf(q)
			if !ok || got != want {
				t.Errorf("key %v, query %v: got %+v, %v; want %+v, true", k, q, got, ok, want)
			}
		}
		if got, ok := r.SubstituteOf(wire); ok {
			t.Errorf("key %v, query %v: got %+v, true; want false", k, wire, got)
		}
	}

	var nilR *reflector.Reflector
	if got, ok := nilR.SubstituteOf(key); ok {
		t.Errorf("nil receiver: got %+v, true; want false", got)
	}
	if got, ok := (&reflector.Reflector{}).SubstituteOf(nil); ok {
		t.Errorf("nil type: got %+v, true; want false", got)
	}
	if got, ok := (&reflector.Reflector{}).SubstituteOf(declared); ok {
		t.Errorf("declaring type without an entry: got %+v, true; want false", got)
	}
	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{declared: {As: wire}}}
	if got, ok := r.SubstituteOf(declared); !ok || got.As != wire {
		t.Errorf("declaring type with an entry: got %+v, %v; want As %v", got, ok, wire)
	}

	// SubstituteOf does not validate: of conflicting entries through
	// pointers, the one under the fewest pointers stands.
	r = &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
		reflect.PointerTo(reflect.PointerTo(key)): {As: wire, Null: true},
		key:                    {As: wire},
		reflect.PointerTo(key): {As: declared},
	}}
	for range 20 {
		if got, ok := r.SubstituteOf(reflect.PointerTo(key)); !ok || got != (reflector.Substitute{As: wire}) {
			t.Fatalf("conflicting entries: got %+v, %v; want the entry under no pointer", got, ok)
		}
	}
}

type (
	subRowDeclared struct{ V int }
	subRowPlain    struct{ V int }
	subRowHolder   struct {
		D subRowDeclared `json:"d"`
		P subRowPlain    `json:"p"`
	}
)

func (subRowDeclared) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"string"}`), nil }

// TestTableRowYieldsToDeclaredSchema pins the precedence of a type's own
// declared schema over its built-in row, beside a row that applies.
func TestTableRowYieldsToDeclaredSchema(t *testing.T) {
	declared, plain := reflect.TypeFor[subRowDeclared](), reflect.TypeFor[subRowPlain]()
	row := reflector.Substitute{As: reflect.TypeFor[int64](), Null: true}
	reflector.AddTableRow(t, subPkg+"subRowDeclared", row)
	reflector.AddTableRow(t, subPkg+"subRowPlain", row)

	r := &reflector.Reflector{}
	if got, ok := r.SubstituteOf(declared); ok {
		t.Errorf("SubstituteOf(subRowDeclared) = %+v, true; want false", got)
	}
	if got, ok := r.SubstituteOf(plain); !ok || got != row {
		t.Errorf("SubstituteOf(subRowPlain) = %+v, %v; want %+v, true", got, ok, row)
	}
	want := `{"subRowHolder":{"type":"object","properties":{"d":{"type":"string"},"p":{"type":["integer","null"],"format":"int64"}},"required":["d","p"]}}`
	if got := walkJSON(t, r, reflect.TypeFor[subRowHolder]()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// subK writes itself as subAs; its own field is not on the wire.
type subK struct{ Hidden int }

func (subK) MarshalJSON() ([]byte, error) { return []byte(`{"s":""}`), nil }

type subAs struct {
	S string `json:"s"`
}

type subIface struct {
	V any `json:"v"`
}

type (
	subFieldK struct {
		V subK `json:"v"`
	}
	subFieldAs struct {
		V subAs `json:"v"`
	}
	subPtrK struct {
		V *subK `json:"v"`
	}
	subPtrAs struct {
		V *subAs `json:"v"`
	}
	subSliceK struct {
		V []subK `json:"v"`
	}
	subSliceAs struct {
		V []subAs `json:"v"`
	}
	subSlicePtrK struct {
		V []*subK `json:"v"`
	}
	subSlicePtrAs struct {
		V []*subAs `json:"v"`
	}
	subArrayK struct {
		V [2]subK `json:"v"`
	}
	subArrayAs struct {
		V [2]subAs `json:"v"`
	}
	subMapK struct {
		V map[string]subK `json:"v"`
	}
	subMapAs struct {
		V map[string]subAs `json:"v"`
	}
	subEmbedMapK struct {
		X int             `json:"x"`
		M map[string]subK `json:",embed"`
	}
	subEmbedMapAs struct {
		X int              `json:"x"`
		M map[string]subAs `json:",embed"`
	}
	subArmK struct {
		X int `json:"x"`
	}
	subArmAs struct {
		X int `json:"x"`
	}
	subArmPtrK struct {
		X int `json:"x"`
	}
	subArmPtrAs struct {
		X int `json:"x"`
	}
	subIfaceK struct {
		X int `json:"x"`
	}
	subIfaceAs struct {
		X int `json:"x"`
	}
	subIfacePtrK struct {
		X int `json:"x"`
	}
	subIfacePtrAs struct {
		X int `json:"x"`
	}
)

func (subArmK) JSONSchemaOneOf() []any      { return []any{subK{}, ""} }
func (subArmAs) JSONSchemaOneOf() []any     { return []any{subAs{}, ""} }
func (subArmPtrK) JSONSchemaOneOf() []any   { return []any{(*subK)(nil), ""} }
func (subArmPtrAs) JSONSchemaOneOf() []any  { return []any{(*subAs)(nil), ""} }
func (subIfaceK) JSONSchemaOneOf() []any    { return []any{subIface{V: subK{}}, ""} }
func (subIfaceAs) JSONSchemaOneOf() []any   { return []any{subIface{V: subAs{}}, ""} }
func (subIfacePtrK) JSONSchemaOneOf() []any { return []any{subIface{V: &subK{}}, ""} }
func (subIfacePtrAs) JSONSchemaOneOf() []any {
	return []any{subIface{V: &subAs{}}, ""}
}

// subKAs substitutes subK by subAs.
func subKAs() map[reflect.Type]reflector.Substitute {
	return map[reflect.Type]reflector.Substitute{reflect.TypeFor[subK](): {As: reflect.TypeFor[subAs]()}}
}

// checkTwin pins that holder, reflected with subs, gives the components that
// twin gives without them, holder's own component under twin's name.
func checkTwin(t *testing.T, subs map[reflect.Type]reflector.Substitute, overrides map[reflect.Type]string, holder, twin reflect.Type) {
	t.Helper()
	got, err := (&reflector.Reflector{Substitutes: subs}).ReflectComponents([]reflect.Type{holder}, overrides)
	if err != nil {
		t.Fatalf("%v: %v", holder, err)
	}
	want, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{twin}, overrides)
	if err != nil {
		t.Fatalf("%v: %v", twin, err)
	}
	got[reflector.ComponentName(twin)] = got[reflector.ComponentName(holder)]
	delete(got, reflector.ComponentName(holder))
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if string(g) != string(w) {
		t.Errorf("%v:\n got  %s\n want %s", holder, g, w)
	}
}

func TestSubstituteReach(t *testing.T) {
	cases := []struct {
		name         string
		holder, twin reflect.Type
		v2           bool
	}{
		{"field", reflect.TypeFor[subFieldK](), reflect.TypeFor[subFieldAs](), false},
		{"pointer field", reflect.TypeFor[subPtrK](), reflect.TypeFor[subPtrAs](), false},
		{"slice element", reflect.TypeFor[subSliceK](), reflect.TypeFor[subSliceAs](), false},
		{"pointer slice element", reflect.TypeFor[subSlicePtrK](), reflect.TypeFor[subSlicePtrAs](), false},
		{"array element", reflect.TypeFor[subArrayK](), reflect.TypeFor[subArrayAs](), false},
		{"map value", reflect.TypeFor[subMapK](), reflect.TypeFor[subMapAs](), false},
		{"embed map value", reflect.TypeFor[subEmbedMapK](), reflect.TypeFor[subEmbedMapAs](), true},
		{"arm", reflect.TypeFor[subArmK](), reflect.TypeFor[subArmAs](), false},
		{"nil pointer arm", reflect.TypeFor[subArmPtrK](), reflect.TypeFor[subArmPtrAs](), false},
		{"interface holding a value", reflect.TypeFor[subIfaceK](), reflect.TypeFor[subIfaceAs](), false},
		{"interface holding a pointer", reflect.TypeFor[subIfacePtrK](), reflect.TypeFor[subIfacePtrAs](), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.v2 && !jsonshape.V2() {
				t.Skip("the embed option needs the v2-backed encoding/json")
			}
			checkTwin(t, subKAs(), nil, c.holder, c.twin)
		})
	}
}

type (
	subDeclaredK struct{ Hidden int }
	subEnumK     string
	subArmsK     struct{ Hidden int }
)

var subHookCalls int

func (subDeclaredK) JSONSchemaBytes() ([]byte, error) {
	subHookCalls++
	return []byte(`{"type":"integer"}`), nil
}

func (subEnumK) Enum() []any {
	subHookCalls++
	return []any{"a"}
}

func (subArmsK) JSONSchemaOneOf() []any {
	subHookCalls++
	return []any{1, ""}
}

type (
	subHooksK struct {
		D  subDeclaredK        `json:"d"`
		E  subEnumK            `json:"e"`
		A  subArmsK            `json:"a"`
		PS []*subEnumK         `json:"ps"`
		M  map[string]subArmsK `json:"m"`
		PD *subDeclaredK       `json:"pd"`
		AA [1]subDeclaredK     `json:"aa"`
	}
	subHooksAs struct {
		D  subAs            `json:"d"`
		E  string           `json:"e"`
		A  subAs            `json:"a"`
		PS []*string        `json:"ps"`
		M  map[string]subAs `json:"m"`
		PD *subAs           `json:"pd"`
		AA [1]subAs         `json:"aa"`
	}
)

// TestSubstituteHooksNeverRun pins that a key's own schema methods never run
// and that an entry wins over the schema the key declares.
func TestSubstituteHooksNeverRun(t *testing.T) {
	subs := map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[subDeclaredK](): {As: reflect.TypeFor[subAs]()},
		reflect.TypeFor[subEnumK]():     {As: reflect.TypeFor[string]()},
		reflect.TypeFor[subArmsK]():     {As: reflect.TypeFor[subAs]()},
	}
	subHookCalls = 0
	checkTwin(t, subs, nil, reflect.TypeFor[subHooksK](), reflect.TypeFor[subHooksAs]())
	if subHookCalls != 0 {
		t.Errorf("the keys' schema methods ran %d times, want 0", subHookCalls)
	}
}

// subFlipK is an int whose MarshalJSON writes the strings its Enum lists, so
// the walk types it by its Enum values.
type subFlipK int

var subFlipCalls int

func (subFlipK) MarshalJSON() ([]byte, error) { return []byte(`"red"`), nil }

func (subFlipK) Enum() []any {
	subFlipCalls++
	return []any{"red", "green"}
}

type (
	subFlipHolder struct {
		V subFlipK            `json:"v"`
		S []subFlipK          `json:"s"`
		M map[string]subFlipK `json:"m"`
	}
	subFlipTwin struct {
		V string            `json:"v"`
		S []string          `json:"s"`
		M map[string]string `json:"m"`
	}
)

// TestSubstituteEnumTypedMarshaler pins that a key the walk would type by its
// Enum values is described by As at a field and an element, its Enum never
// called.
func TestSubstituteEnumTypedMarshaler(t *testing.T) {
	subFlipCalls = 0
	plain := walkJSON(t, &reflector.Reflector{}, reflect.TypeFor[subFlipHolder]())
	if !strings.Contains(plain, `"subFlipK":{"type":"string","enum":["red","green"]}`) || subFlipCalls == 0 {
		t.Fatalf("without an entry subFlipK is not typed by its Enum values (%d calls): %s", subFlipCalls, plain)
	}
	subFlipCalls = 0
	subs := map[reflect.Type]reflector.Substitute{reflect.TypeFor[subFlipK](): {As: reflect.TypeFor[string]()}}
	checkTwin(t, subs, nil, reflect.TypeFor[subFlipHolder](), reflect.TypeFor[subFlipTwin]())
	if subFlipCalls != 0 {
		t.Errorf("the key's Enum ran %d times, want 0", subFlipCalls)
	}
}

type (
	subWireRenamed struct {
		S string `json:"s"`
	}
	subInlineAs struct {
		S string `json:"s"`
	}
	subAsHolderK struct {
		V subK `json:"v"`
	}
	subAsAnyTwin struct {
		V any `json:"v"`
	}
	subAsRawTwin struct {
		V json.RawMessage `json:"v"`
	}
	subAsInlineTwin struct {
		V subInlineAs `json:"v"`
	}
	subAsRenamedTwin struct {
		V subWireRenamed `json:"v"`
	}
)

func (subInlineAs) InlineJSONSchema() {}

// TestSubstituteAsFollowsNormalRules pins that As is described as at any
// reach of its own: a named struct is its own component, renamed by an
// override, and an inline or typeless As stays inline.
func TestSubstituteAsFollowsNormalRules(t *testing.T) {
	holder := reflect.TypeFor[subAsHolderK]()
	key := reflect.TypeFor[subK]()
	cases := []struct {
		name      string
		as, twin  reflect.Type
		overrides map[reflect.Type]string
	}{
		{"InlineJSONSchema", reflect.TypeFor[subInlineAs](), reflect.TypeFor[subAsInlineTwin](), nil},
		{"any", reflect.TypeFor[any](), reflect.TypeFor[subAsAnyTwin](), nil},
		{"json.RawMessage", reflect.TypeFor[json.RawMessage](), reflect.TypeFor[subAsRawTwin](), nil},
		{"override", reflect.TypeFor[subWireRenamed](), reflect.TypeFor[subAsRenamedTwin](),
			map[reflect.Type]string{reflect.TypeFor[subWireRenamed](): "Wire"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			checkTwin(t, map[reflect.Type]reflector.Substitute{key: {As: c.as}}, c.overrides, holder, c.twin)
		})
	}

	// The verdict is the struct key's, so an unnamed slice As is not nullable
	// as a []string field would be.
	strs := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{key: {As: reflect.TypeFor[[]string]()}}}
	if got, want := walkJSON(t, strs, holder), `{"subAsHolderK":{"type":"object","properties":{"v":{"type":"array","items":{"type":"string"}}},"required":["v"]}}`; got != want {
		t.Errorf("unnamed slice:\n got  %s\n want %s", got, want)
	}

	out, err := (&reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{key: {As: reflect.TypeFor[subWireRenamed]()}}}).
		ReflectComponents([]reflect.Type{holder}, map[reflect.Type]string{reflect.TypeFor[subWireRenamed](): "Wire"})
	if err != nil {
		t.Fatal(err)
	}
	if out["Wire"] == nil || out["subWireRenamed"] != nil {
		t.Errorf("override: want component Wire only, got %v", slices.Sorted(maps.Keys(out)))
	}
}

type (
	subRecK  struct{ Hidden int }
	subRecAs struct {
		Next *subRecK `json:"next"`
		N    int      `json:"n"`
	}
	subRecHolder struct {
		V subRecK `json:"v"`
	}
)

func (subRecK) MarshalJSON() ([]byte, error) { return []byte(`{"next":null,"n":0}`), nil }

func TestSubstituteRecursionThroughAs(t *testing.T) {
	subs := map[reflect.Type]reflector.Substitute{reflect.TypeFor[subRecK](): {As: reflect.TypeFor[subRecAs]()}}
	want := `{"subRecAs":{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/subRecAs"},{"type":"null","enum":[null]}]},"n":{"type":"integer","format":"int64"}},"required":["next","n"]},` +
		`"subRecHolder":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/subRecAs"}},"required":["v"]}}`
	if got := walkJSON(t, &reflector.Reflector{Substitutes: subs}, reflect.TypeFor[subRecHolder]()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

type (
	subLoopK      struct{ Hidden int }
	subLoopHolder struct {
		F subLoopK `json:"f"`
	}
	subLoopInline struct {
		K subLoopK `json:"k"`
	}
	subLoopNamed struct {
		K subLoopK `json:"k"`
	}
	subLoopArms string
)

func (subLoopK) MarshalJSON() ([]byte, error) { return []byte(`[]`), nil }
func (subLoopInline) InlineJSONSchema()       {}
func (subLoopArms) InlineJSONSchema()         {}
func (subLoopArms) JSONSchemaOneOf() []any    { return []any{subLoopK{}, ""} }

// TestSubstituteInlineAsReachesKey pins that an inline As holding its own key
// is refused, since nothing cuts the recursion there, while a named type
// between the two reaches cuts it with a $ref.
func TestSubstituteInlineAsReachesKey(t *testing.T) {
	// A regression recurses without end; a small stack turns it into a quick
	// crash instead of exhausting memory.
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	key := reflect.TypeFor[subLoopK]()
	holder := reflect.TypeFor[subLoopHolder]()
	for _, as := range []reflect.Type{
		reflect.TypeFor[[]subLoopK](),
		reflect.TypeFor[map[string]subLoopK](),
		reflect.TypeFor[struct {
			X subLoopK `json:"x"`
		}](),
		reflect.TypeFor[subLoopInline](),
		reflect.TypeFor[subLoopArms](),
	} {
		t.Run(as.String(), func(t *testing.T) {
			r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{key: {As: as}}}
			_, err := r.ReflectComponents([]reflect.Type{holder}, nil)
			want := "reflector: Substitutes[" + subPkg + "subLoopK]: As " + as.String() + " reaches the key again without a named type; name the recursive part"
			if err == nil || err.Error() != want {
				t.Errorf("error:\n got %v\nwant %s", err, want)
			}
		})
	}

	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{key: {As: reflect.TypeFor[[]subLoopNamed]()}}}
	want := `{"subLoopHolder":{"type":"object","properties":{"f":{"type":"array","items":{"$ref":"#/components/schemas/subLoopNamed"}}},"required":["f"]},` +
		`"subLoopNamed":{"type":"object","properties":{"k":{"type":"array","items":{"$ref":"#/components/schemas/subLoopNamed"}}},"required":["k"]}}`
	if got := walkJSON(t, r, holder); got != want {
		t.Errorf("named boundary:\n got  %s\n want %s", got, want)
	}
}

type (
	subOrdA struct {
		V subK `json:"v"`
	}
	subOrdB struct {
		W []*subK `json:"w"`
	}
)

func TestSubstituteOrderIndependent(t *testing.T) {
	r := &reflector.Reflector{Substitutes: subKAs()}
	a, b := reflect.TypeFor[subOrdA](), reflect.TypeFor[subOrdB]()
	ab, ba := walkJSON(t, r, a, b), walkJSON(t, r, b, a)
	if ab != ba {
		t.Errorf("roots in order:\n a, b: %s\n b, a: %s", ab, ba)
	}
	if strings.Contains(ab, "subK") {
		t.Errorf("subK is described: %s", ab)
	}
}

// subTagK writes a string; its fields are not on the wire.
type subTagK struct{ Hidden int }

func (subTagK) MarshalJSON() ([]byte, error) { return []byte(`"a"`), nil }

type (
	subTagHolder struct {
		E subTagK   `json:"e" enum:"a,b"`
		D subTagK   `json:"d" default:"x"`
		L *subTagK  `json:"l" maxLength:"3"`
		S []subTagK `json:"s" items.enum:"a,b"`
	}
	subTagTwin struct {
		E string   `json:"e" enum:"a,b"`
		D string   `json:"d" default:"x"`
		L *string  `json:"l" maxLength:"3"`
		S []string `json:"s" items.enum:"a,b"`
	}
)

func TestSubstituteTagsReadByAs(t *testing.T) {
	subs := map[reflect.Type]reflector.Substitute{reflect.TypeFor[subTagK](): {As: reflect.TypeFor[string]()}}
	checkTwin(t, subs, nil, reflect.TypeFor[subTagHolder](), reflect.TypeFor[subTagTwin]())
}

type (
	// subCount has no codec, so the string option quotes it.
	subCount int
	// subCode writes itself, so the string option has no effect on it.
	subCode int

	subStringOption struct {
		N subCount `json:"n,string"`
	}
	subStringCodec struct {
		N subCode `json:"n,string"`
	}
)

func (subCode) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

func TestSubstituteStringOption(t *testing.T) {
	subs := map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[subCount](): {As: reflect.TypeFor[int64]()},
		reflect.TypeFor[subCode]():  {As: reflect.TypeFor[int64]()},
	}
	_, err := (&reflector.Reflector{Substitutes: subs}).ReflectComponents([]reflect.Type{reflect.TypeFor[subStringOption]()}, nil)
	want := "reflector: Substitutes[" + subPkg + "subCount]: subStringOption.n: the ,string option is decided by the key's own type; drop the option"
	if err == nil || err.Error() != want {
		t.Errorf("error:\n got %v\nwant %s", err, want)
	}

	// The option has no effect on a key that writes itself; As is described
	// as written, unquoted.
	got := walkJSON(t, &reflector.Reflector{Substitutes: subs}, reflect.TypeFor[subStringCodec]())
	if want := `{"subStringCodec":{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"]}}`; got != want {
		t.Errorf("subStringCodec:\n got  %s\n want %s", got, want)
	}
}

type (
	// subMarAs writes itself, so the marshaler check reports it.
	subMarAs struct {
		A int `json:"a"`
	}
	subStrictHolder struct {
		V subK  `json:"v"`
		P *subK `json:"p"`
	}
)

func (subMarAs) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

func TestSubstituteStrict(t *testing.T) {
	root := reflect.TypeFor[subStrictHolder]()
	if err := strictErr(t, &reflector.Reflector{Substitutes: subKAs()}, root); err != nil {
		t.Errorf("a substituted key is reported: %v", err)
	}
	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[subK](): {As: reflect.TypeFor[subMarAs]()},
	}}
	want := marWant(marTestPkg + "subMarAs (json.Marshaler)")
	if err := strictErr(t, r, root); err == nil || err.Error() != want {
		t.Errorf("error:\n got %v\nwant %s", err, want)
	}
}

type (
	subNullFields struct {
		P  subTagK  `json:"p"`
		O  subTagK  `json:"o,omitempty"`
		N  *subTagK `json:"n"`
		ON *subTagK `json:"on,omitempty"`
	}
	subNullFieldsTwin struct {
		P  string  `json:"p"`
		O  string  `json:"o"` // omitempty never omits the struct subTagK
		N  *string `json:"n"`
		ON *string `json:"on,omitempty"`
	}
	subNullOne struct {
		V subTagK `json:"v"`
	}
	subNullElems struct {
		S  []subTagK          `json:"s"`
		SP []*subTagK         `json:"sp"`
		M  map[string]subTagK `json:"m"`
		R  []subK             `json:"r"`
	}
)

// subNullTagK substitutes subTagK by a string that may be null.
func subNullTagK() map[reflect.Type]reflector.Substitute {
	return map[reflect.Type]reflector.Substitute{reflect.TypeFor[subTagK](): {As: reflect.TypeFor[string](), Null: true}}
}

// TestSubstituteNullLift pins that Null lifts the default policy's verdict
// as a pointer the policy cannot see would, leaving required-ness the
// policy's: omitempty omits no struct, so "o" is required, an omitted pointer
// is optional, and neither is doubly null.
func TestSubstituteNullLift(t *testing.T) {
	got := walkJSON(t, &reflector.Reflector{Substitutes: subNullTagK()}, reflect.TypeFor[subNullFields]())
	want := `{"subNullFields":{"type":"object","properties":{` +
		`"p":{"type":["string","null"]},"o":{"type":["string","null"]},` +
		`"n":{"type":["string","null"]},"on":{"type":["string","null"]}},"required":["p","o","n"]}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// TestSubstituteNullLiftCustomPolicy pins that the lift applies over a
// custom policy's verdict, which is asked about the key's own field.
func TestSubstituteNullLiftCustomPolicy(t *testing.T) {
	required := `{"subNullOne":{"type":"object","properties":{"v":{"type":["string","null"]}},"required":["v"]}}`
	optional := `{"subNullOne":{"type":"object","properties":{"v":{"type":["string","null"]}}}}`
	cases := []struct {
		verdict apidoc.Verdict
		want    string
	}{
		{apidoc.VerdictPlain, required},
		{apidoc.VerdictOptional, optional},
		{apidoc.VerdictNull, required},
		{apidoc.VerdictOptionalNull, optional},
	}
	for _, c := range cases {
		var seen []reflect.Type
		r := &reflector.Reflector{Substitutes: subNullTagK(), Nullability: func(f reflect.StructField) apidoc.Verdict {
			seen = append(seen, f.Type)
			return c.verdict
		}}
		if got := walkJSON(t, r, reflect.TypeFor[subNullOne]()); got != c.want {
			t.Errorf("verdict %d:\n got  %s\n want %s", c.verdict, got, c.want)
		}
		if len(seen) == 0 || slices.ContainsFunc(seen, func(ft reflect.Type) bool { return ft != reflect.TypeFor[subTagK]() }) {
			t.Errorf("verdict %d: the policy saw %v, want only %v", c.verdict, seen, reflect.TypeFor[subTagK]())
		}
	}
}

func TestSubstituteNoNullNoLift(t *testing.T) {
	subs := map[reflect.Type]reflector.Substitute{reflect.TypeFor[subTagK](): {As: reflect.TypeFor[string]()}}
	checkTwin(t, subs, nil, reflect.TypeFor[subNullFields](), reflect.TypeFor[subNullFieldsTwin]())
}

// TestSubstituteNullElements pins that an element or map value of a Null
// key admits null once, also under a pointer, and that a named struct As is
// referenced through the anyOf idiom.
func TestSubstituteNullElements(t *testing.T) {
	subs := subNullTagK()
	subs[reflect.TypeFor[subK]()] = reflector.Substitute{As: reflect.TypeFor[subAs](), Null: true}
	got := walkJSON(t, &reflector.Reflector{Substitutes: subs}, reflect.TypeFor[subNullElems]())
	want := `{"subAs":{"type":"object","properties":{"s":{"type":"string"}},"required":["s"]},` +
		`"subNullElems":{"type":"object","properties":{` +
		`"s":{"type":["array","null"],"items":{"type":["string","null"]}},` +
		`"sp":{"type":["array","null"],"items":{"type":["string","null"]}},` +
		`"m":{"type":["object","null"],"additionalProperties":{"type":["string","null"]}},` +
		`"r":{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/subAs"},{"type":"null","enum":[null]}]}}},` +
		`"required":["s","sp","m","r"]}}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

type subSentinelHolder struct {
	U subKey   `json:"u"`
	D []subKey `json:"d"`
}

// TestSubstituteSentinels pins the As types of the built-in uuid and date
// rows: the fixed uuid and date schemas, inline, claiming no component.
func TestSubstituteSentinels(t *testing.T) {
	for _, c := range []struct {
		as   reflect.Type
		want string
	}{
		{reflector.UUIDStringType, `{"type":"string","format":"uuid","examples":["248df4b7-aa70-47b8-a036-33ac447e668d"]}`},
		{reflector.DateStringType, `{"type":"string","format":"date"}`},
	} {
		subs := map[reflect.Type]reflector.Substitute{reflect.TypeFor[subKey](): {As: c.as}}
		want := `{"subSentinelHolder":{"type":"object","properties":{"u":` + c.want + `,"d":{"type":["array","null"],"items":` + c.want + `}},"required":["u","d"]}}`
		if got := walkJSON(t, &reflector.Reflector{Substitutes: subs}, reflect.TypeFor[subSentinelHolder]()); got != want {
			t.Errorf("As %v:\ngot  %s\nwant %s", c.as, got, want)
		}
	}
}
