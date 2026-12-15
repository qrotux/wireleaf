package reflector_test

import (
	"math/big"
	"net"
	"reflect"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/include"
	"github.com/qrotux/wireleaf/internal/corpus"
	"github.com/qrotux/wireleaf/reflector"
)

// walkStrictErr is the error of a walk with StrictMarshalers on r, checking
// that no component map comes with it.
func walkStrictErr(t *testing.T, r *reflector.Reflector, roots ...reflect.Type) error {
	t.Helper()
	out, err := reflectWith(t, r, roots...)
	if err != nil && out != nil {
		t.Errorf("want a nil component map alongside the error, got %d components", len(out))
	}
	return err
}

func TestWalkerStrictReportsEveryType(t *testing.T) {
	anon := reflect.TypeOf(struct{ MarshalingInner }{}).String()
	want := marWant(
		marTestPkg+"PromotedOuter (json.Marshaler)",
		marTestPkg+"marCode (json.Marshaler)",
		marTestPkg+"marElem (json.Marshaler)",
		marTestPkg+"marMapVal (json.Marshaler)",
		marTestPkg+"marPointer (json.Marshaler)",
		marTestPkg+"marRoot (json.Marshaler)",
		marTestPkg+"marValue (json.Marshaler)",
		anon+" (json.Marshaler)",
	)
	err := walkStrictErr(t, &reflector.Reflector{StrictMarshalers: true},
		reflect.TypeFor[marRoot](), reflect.TypeFor[marSecondRoot]())
	if err == nil || err.Error() != want {
		t.Fatalf("got  %v\nwant %s", err, want)
	}
}

// PT has only a pointer-receiver MarshalText: encoding/json writes "pt"
// where PT is addressable and its fields elsewhere.
type PT struct{ N int }

func (*PT) MarshalText() ([]byte, error) { return []byte("pt"), nil }

// VT has a value-receiver MarshalText only: written as "vt" everywhere.
type VT struct{ N int }

func (VT) MarshalText() ([]byte, error) { return []byte("vt"), nil }

// PTU is PT with a pointer-receiver UnmarshalText.
type PTU struct{ N int }

func (*PTU) MarshalText() ([]byte, error) { return []byte("ptu"), nil }
func (*PTU) UnmarshalText([]byte) error   { return nil }

// Mixed writes "mj" through a pointer and "mt" through a value.
type Mixed struct{ N int }

func (*Mixed) MarshalJSON() ([]byte, error) { return []byte(`"mj"`), nil }
func (Mixed) MarshalText() ([]byte, error)  { return []byte("mt"), nil }

// prBytes is a named byte slice with a pointer-receiver MarshalJSON.
type prBytes []byte

func (*prBytes) MarshalJSON() ([]byte, error) { return []byte(`"pr"`), nil }

// ptPair is a named array of PT.
type ptPair [2]PT

// The holders put T at one position each.
type (
	posField[T any] struct {
		F T `json:"f"`
	}
	posPtr[T any] struct {
		F *T `json:"f"`
	}
	posElem[T any] struct {
		S []T `json:"s"`
	}
	posMap[T any] struct {
		M map[string]T `json:"m"`
	}
)

// posCell is what T gives at one position: the node there, T's own
// component ("" when it has none) and the report.
type posCell struct {
	pos       string
	node      string
	component string
	label     string
}

const (
	labelMarshaler = "json.Marshaler"
	labelPointer   = "pointer-receiver codec: written as its fields when marshalled through a value"
	labelMapValue  = "pointer-receiver codec in a map value: written as its fields, read by its method"
	labelText      = "encoding.TextMarshaler"
)

// posNode is the node at T's position in the walk of the holder for pos,
// and T's component.
func posNode(t *testing.T, out map[string]*apidoc.IRNode, holder reflect.Type, pos, name string) (node, component string) {
	t.Helper()
	if c := out[name]; c != nil {
		component = jsonOf(t, c)
	}
	if pos == "root" {
		return component, component
	}
	h := out[reflector.ComponentName(holder)]
	if h == nil || len(h.Props) != 1 {
		t.Fatalf("%v: holder component %s missing or not one property: %v", holder, reflector.ComponentName(holder), out)
	}
	n := h.Props[0].Schema
	switch pos {
	case "elem":
		n = n.Items
	case "map":
		n = n.AdditionalProperties.(*apidoc.IRNode)
	}
	return jsonOf(t, n), component
}

func TestPointerReceiverCodecPositions(t *testing.T) {
	const (
		str       = `{"type":"string"}`
		strNull   = `{"type":["string","null"]}`
		objN      = `{"type":"object","properties":{"N":{"type":"integer"}},"required":["N"]}`
		objA      = `{"type":"object","properties":{"a":{"type":"integer"}},"required":["a"]}`
		refMixed  = `{"$ref":"#/components/schemas/Mixed"}`
		nullMixed = `{"anyOf":[{"$ref":"#/components/schemas/Mixed"},{"type":"null"}]}`
		refMarPtr = `{"$ref":"#/components/schemas/marPointer"}`
		nullMarP  = `{"anyOf":[{"$ref":"#/components/schemas/marPointer"},{"type":"null"}]}`
	)
	for _, c := range []struct {
		typ   reflect.Type
		name  string
		cells []posCell
	}{
		{reflect.TypeFor[PT](), "PT", []posCell{
			{"field", str, "", labelPointer},
			{"ptr", strNull, "", ""},
			{"elem", str, "", ""},
			{"map", objN, "", ""},
			{"root", objN, objN, labelText},
		}},
		{reflect.TypeFor[VT](), "VT", []posCell{
			{"field", str, "", ""},
			{"ptr", strNull, "", ""},
			{"elem", str, "", ""},
			{"map", str, "", ""},
			{"root", objN, objN, labelText},
		}},
		{reflect.TypeFor[PTU](), "PTU", []posCell{
			{"field", str, "", labelPointer},
			{"ptr", strNull, "", ""},
			{"elem", str, "", ""},
			{"map", objN, "", labelMapValue},
			{"root", str, str, labelPointer},
		}},
		{reflect.TypeFor[Mixed](), "Mixed", []posCell{
			{"field", refMixed, objN, labelMarshaler},
			{"ptr", nullMixed, objN, labelMarshaler},
			{"elem", refMixed, objN, labelMarshaler},
			{"map", str, "", ""},
			{"root", objN, objN, labelMarshaler},
		}},
		{reflect.TypeFor[big.Int](), "Int", []posCell{
			{"field", str, "", labelMarshaler},
			{"ptr", strNull, "", labelMarshaler},
			{"elem", str, "", labelMarshaler},
			{"map", `{"type":"object"}`, "", labelMapValue},
			{"root", str, str, labelMarshaler},
		}},
		{reflect.TypeFor[marPointer](), "marPointer", []posCell{
			{"field", refMarPtr, objA, labelMarshaler},
			{"ptr", nullMarP, objA, labelMarshaler},
			{"elem", refMarPtr, objA, labelMarshaler},
			{"map", refMarPtr, objA, ""},
			{"root", objA, objA, labelMarshaler},
		}},
	} {
		for _, cell := range c.cells {
			t.Run(c.name+"/"+cell.pos, func(t *testing.T) {
				root := posHolder(c.typ, cell.pos)
				out, err := reflectWith(t, nil, root)
				if err != nil {
					t.Fatalf("walk: %v", err)
				}
				node, component := posNode(t, out, root, cell.pos, c.name)
				if node != cell.node {
					t.Errorf("node:\n got  %s\n want %s", node, cell.node)
				}
				if component != cell.component {
					t.Errorf("%s component:\n got  %s\n want %s", c.name, component, cell.component)
				}
				err = walkStrictErr(t, &reflector.Reflector{StrictMarshalers: true}, root)
				switch {
				case cell.label == "" && err != nil:
					t.Errorf("strict: %v, want no report", err)
				case cell.label != "":
					want := marWant(c.typ.PkgPath() + "." + c.typ.Name() + " (" + cell.label + ")")
					if err == nil || err.Error() != want {
						t.Errorf("strict:\n got  %v\n want %s", err, want)
					}
					acks := map[reflect.Type]bool{reflect.PointerTo(c.typ): true}
					if err := walkStrictErr(t, &reflector.Reflector{StrictMarshalers: true, Marshalers: acks}, root); err != nil {
						t.Errorf("acknowledged: %v", err)
					}
				}
			})
		}
	}

	// An array element follows its container: through a field it is assumed
	// addressable, as the field is. A map value is never addressable, so a
	// pointer-only codec on a byte slice there leaves base64.
	for _, c := range []struct {
		root      reflect.Type
		pos       string
		node      string
		component string
		report    string
	}{
		{reflect.TypeFor[posField[[2]PT]](), "field", `{"type":"array","items":{"type":"string"}}`, "PT", marTestPkg + "PT (" + labelPointer + ")"},
		{reflect.TypeFor[posMap[prBytes]](), "map", `{"type":"string","format":"base64"}`, "prBytes", ""},
	} {
		out, err := reflectWith(t, nil, c.root)
		if err != nil {
			t.Fatalf("%v: %v", c.root, err)
		}
		if node, _ := posNode(t, out, c.root, c.pos, ""); node != c.node {
			t.Errorf("%v:\n got  %s\n want %s", c.root, node, c.node)
		}
		if _, ok := out[c.component]; ok {
			t.Errorf("%v: %s has a component", c.root, c.component)
		}
		err = walkStrictErr(t, &reflector.Reflector{StrictMarshalers: true}, c.root)
		if c.report == "" && err != nil {
			t.Errorf("%v strict: %v, want no report", c.root, err)
		}
		if c.report != "" && (err == nil || err.Error() != marWant(c.report)) {
			t.Errorf("%v strict:\n got  %v\n want %s", c.root, err, marWant(c.report))
		}
	}

	// A named array is one definition, but its elements are reported at the
	// reach that uses it.
	wantPair := marWant(marTestPkg + "PT (" + labelPointer + ")")
	if err := walkStrictErr(t, &reflector.Reflector{StrictMarshalers: true}, reflect.TypeFor[posField[ptPair]]()); err == nil || err.Error() != wantPair {
		t.Errorf("ptPair field:\n got  %v\n want %s", err, wantPair)
	}
	for _, root := range []reflect.Type{reflect.TypeFor[posPtr[ptPair]](), reflect.TypeFor[posElem[ptPair]]()} {
		if err := walkStrictErr(t, &reflector.Reflector{StrictMarshalers: true}, root); err != nil {
			t.Errorf("%v: %v, want no report", root, err)
		}
	}

	// One entry per type: the strongest of its reaches' labels.
	for _, c := range []struct {
		roots []reflect.Type
		want  string
	}{
		{[]reflect.Type{reflect.TypeFor[PT](), reflect.TypeFor[posField[PT]]()}, marTestPkg + "PT (" + labelPointer + ")"},
		{[]reflect.Type{reflect.TypeFor[posMap[PTU]](), reflect.TypeFor[posField[PTU]]()}, marTestPkg + "PTU (" + labelPointer + ")"},
		{[]reflect.Type{reflect.TypeFor[posMap[big.Int]](), reflect.TypeFor[posField[big.Int]]()}, "math/big.Int (" + labelMarshaler + ")"},
	} {
		if err := walkStrictErr(t, &reflector.Reflector{StrictMarshalers: true}, c.roots...); err == nil || err.Error() != marWant(c.want) {
			t.Errorf("%v:\n got  %v\n want %s", c.roots, err, marWant(c.want))
		}
	}
}

// posHolder is the root that puts typ at pos.
func posHolder(typ reflect.Type, pos string) reflect.Type {
	pick := map[reflect.Type][4]reflect.Type{
		reflect.TypeFor[PT]():         {reflect.TypeFor[posField[PT]](), reflect.TypeFor[posPtr[PT]](), reflect.TypeFor[posElem[PT]](), reflect.TypeFor[posMap[PT]]()},
		reflect.TypeFor[VT]():         {reflect.TypeFor[posField[VT]](), reflect.TypeFor[posPtr[VT]](), reflect.TypeFor[posElem[VT]](), reflect.TypeFor[posMap[VT]]()},
		reflect.TypeFor[PTU]():        {reflect.TypeFor[posField[PTU]](), reflect.TypeFor[posPtr[PTU]](), reflect.TypeFor[posElem[PTU]](), reflect.TypeFor[posMap[PTU]]()},
		reflect.TypeFor[Mixed]():      {reflect.TypeFor[posField[Mixed]](), reflect.TypeFor[posPtr[Mixed]](), reflect.TypeFor[posElem[Mixed]](), reflect.TypeFor[posMap[Mixed]]()},
		reflect.TypeFor[big.Int]():    {reflect.TypeFor[posField[big.Int]](), reflect.TypeFor[posPtr[big.Int]](), reflect.TypeFor[posElem[big.Int]](), reflect.TypeFor[posMap[big.Int]]()},
		reflect.TypeFor[marPointer](): {reflect.TypeFor[posField[marPointer]](), reflect.TypeFor[posPtr[marPointer]](), reflect.TypeFor[posElem[marPointer]](), reflect.TypeFor[posMap[marPointer]]()},
	}[typ]
	switch pos {
	case "field":
		return pick[0]
	case "ptr":
		return pick[1]
	case "elem":
		return pick[2]
	case "map":
		return pick[3]
	}
	return typ
}

// The compatibility rules keep swaggest's strings: a struct whose pointer
// reads text, whatever else it has, and a type with both text methods and no
// MarshalJSON.
type (
	txtIn struct {
		A int `json:"a"`
	}
	txtInJSON struct {
		A int `json:"a"`
	}
	txtCode int
	txtPair struct {
		A int `json:"a"`
	}
	txtCompat struct {
		In     txtIn     `json:"in"`
		InJSON txtInJSON `json:"inJSON"`
		Big    big.Int   `json:"big"`
		Float  big.Float `json:"float"`
		Rat    big.Rat   `json:"rat"`
		Code   txtCode   `json:"code"`
		Pair   txtPair   `json:"pair"`
		IP     net.IP    `json:"ip"`
		Codes  []txtCode `json:"codes"`
		PIn    *txtIn    `json:"pIn"`
	}
)

func (*txtIn) UnmarshalText([]byte) error      { return nil }
func (txtInJSON) MarshalJSON() ([]byte, error) { return []byte(`"j"`), nil }
func (*txtInJSON) UnmarshalText([]byte) error  { return nil }
func (txtCode) MarshalText() ([]byte, error)   { return []byte("c"), nil }
func (*txtCode) UnmarshalText([]byte) error    { return nil }
func (txtPair) MarshalText() ([]byte, error)   { return []byte("p"), nil }
func (*txtPair) UnmarshalText([]byte) error    { return nil }

// The expected bytes are the ones the swaggest engine gives.
func TestTextCompatibilityRules(t *testing.T) {
	want := `{"StatusEnum":{"type":"object","properties":{"s":{"type":"integer"}},"required":["s"]},` +
		`"txtCompat":{"type":"object","properties":{"in":{"type":"string"},"inJSON":{"type":"string"},"big":{"type":"string"},"float":{"type":"string"},"rat":{"type":"string"},"code":{"type":"string"},"pair":{"type":"string"},"ip":{"type":"string"},"codes":{"type":"array","items":{"type":"string"}},"pIn":{"type":["string","null"]}},"required":["in","inJSON","big","float","rat","code","pair","ip","codes","pIn"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[txtCompat](), reflect.TypeFor[corpus.StatusEnum]()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// txtEvent is a union carrier whose value MarshalText makes it a string
// wherever it is not a root.
type txtEvent struct {
	Type   string       `json:"type"`
	Item   *UnionItem   `json:"item,omitempty"`
	Stream *UnionStream `json:"stream,omitempty"`
}

func (txtEvent) MarshalText() ([]byte, error) { return []byte("e"), nil }

// txtA and txtSelf write text and reach themselves through their own
// fields, txtA by way of txtB.
type (
	txtA struct {
		B txtB `json:"b"`
	}
	txtB struct {
		A *txtA `json:"a"`
	}
	txtSelf struct {
		N    int      `json:"n"`
		Next *txtSelf `json:"next"`
	}
)

func (txtA) MarshalText() ([]byte, error)    { return []byte("a"), nil }
func (txtSelf) MarshalText() ([]byte, error) { return []byte("s"), nil }

// walkerReflector serves apidoc's operations from the walker.
type walkerReflector struct{}

func (walkerReflector) ReflectComponents(types []reflect.Type, overrides map[reflect.Type]string) (map[string]*apidoc.IRNode, error) {
	return reflector.WalkComponents(nil, types, overrides)
}

// txtEventNode is a resource without edges whose wire struct is txtEvent.
type txtEventNode struct{}

func (txtEventNode) Name() string                          { return "txtEvent" }
func (txtEventNode) Slug() string                          { return "txt-event" }
func (txtEventNode) Fields() []string                      { return []string{"type"} }
func (txtEventNode) Defaults() []string                    { return nil }
func (txtEventNode) Edges() map[string]include.Edge        { return nil }
func (txtEventNode) IDOf(any) string                       { return "" }
func (txtEventNode) Serialize(doc any, _ *include.Ctx) any { return doc }
func (txtEventNode) Enrich([]any, *include.Ctx) error      { return nil }
func (txtEventNode) WireSample() any                       { return txtEvent{} }

// A struct root with a text marshaler stays the object apidoc's object-only
// operations need; reached anywhere else it is the string encoding/json
// writes.
func TestStructRootTextMarshaler(t *testing.T) {
	const obj = `{"type":"object","properties":{"N":{"type":"integer"}},"required":["N"]}`
	vt, field := reflect.TypeFor[VT](), reflect.TypeFor[posField[VT]]()
	for _, roots := range [][]reflect.Type{{vt}, {vt, field}, {field, vt}} {
		out, err := reflectWith(t, nil, roots...)
		if err != nil {
			t.Fatalf("%v: %v", roots, err)
		}
		if got := componentJSON(t, out, "VT"); got != obj {
			t.Errorf("%v: VT:\n got  %s\n want %s", roots, got, obj)
		}
		if len(roots) > 1 {
			if got := jsonOf(t, out["PosFieldVT"].Props[0].Schema); got != `{"type":"string"}` {
				t.Errorf("%v: the field: got %s, want an inline string", roots, got)
			}
		}
	}
	// A text-writing root reached inside its own definition is the string
	// there too, whichever root is walked first.
	a, b := reflect.TypeFor[txtA](), reflect.TypeFor[txtB]()
	wantAB := `{"txtA":{"type":"object","properties":{"b":{"$ref":"#/components/schemas/txtB"}},"required":["b"]},` +
		`"txtB":{"type":"object","properties":{"a":{"type":["string","null"]}},"required":["a"]}}`
	for _, roots := range [][]reflect.Type{{a, b}, {b, a}} {
		if got := walkJSON(t, nil, roots...); got != wantAB {
			t.Errorf("%v:\n got  %s\n want %s", roots, got, wantAB)
		}
	}
	wantSelf := `{"txtSelf":{"type":"object","properties":{"n":{"type":"integer"},"next":{"type":["string","null"]}},"required":["n","next"]}}`
	if got := walkJSON(t, nil, reflect.TypeFor[txtSelf]()); got != wantSelf {
		t.Errorf("txtSelf:\n got  %s\n want %s", got, wantSelf)
	}

	want := marWant(marTestPkg + "VT (encoding.TextMarshaler)")
	if err := walkStrictErr(t, &reflector.Reflector{StrictMarshalers: true}, vt, field); err == nil || err.Error() != want {
		t.Errorf("strict:\n got  %v\n want %s", err, want)
	}

	s, err := apidoc.SchemaFor(walkerReflector{}, txtEventNode{}, include.IncludeTree{}, include.Limits{})
	if err != nil {
		t.Fatalf("SchemaFor: %v", err)
	}
	if s.IR().Kind != apidoc.KindObject {
		t.Errorf("SchemaFor: got a %s, want an object", s.IR().Kind)
	}
	u, err := apidoc.FieldUnionOf[txtEvent]("type", apidoc.Arm("item", "item"), apidoc.Arm("stream", "stream")).
		Schema(walkerReflector{}, apidoc.NewComponents())
	if err != nil {
		t.Fatalf("FieldUnion: %v", err)
	}
	if n := len(u.IR().OneOf); n != 2 {
		t.Errorf("FieldUnion: %d arms, want 2", n)
	}
}

// VTU has value-receiver text methods, which a map value reaches.
type VTU struct{ N int }

func (VTU) MarshalText() ([]byte, error) { return []byte("vtu"), nil }
func (VTU) UnmarshalText([]byte) error   { return nil }

// tagHeld writes text through a value and JSON through a pointer, and holds
// a json.Marshaler of its own.
type tagHeld struct {
	V marValue `json:"v"`
}

func (*tagHeld) MarshalJSON() ([]byte, error) { return []byte(`"j"`), nil }
func (tagHeld) MarshalText() ([]byte, error)  { return []byte("t"), nil }

// tagHeldFirst reaches tagHeld under a component tag before a plain field
// does; tagHeldLast the other way round.
type (
	tagHeldFirst struct {
		M map[string]tagHeld `json:"m" component:"Held"`
		F tagHeld            `json:"f"`
	}
	tagHeldLast struct {
		F tagHeld            `json:"f"`
		M map[string]tagHeld `json:"m" component:"Held"`
	}
)

// A definition first built under a component tag still reports what its own
// fields reach once a plain reach uses it.
func TestWalkerStrictComponentTagOrder(t *testing.T) {
	want := marWant(marTestPkg+"marValue (json.Marshaler)", marTestPkg+"tagHeld (json.Marshaler)")
	for _, root := range []reflect.Type{reflect.TypeFor[tagHeldFirst](), reflect.TypeFor[tagHeldLast]()} {
		if err := walkStrictErr(t, &reflector.Reflector{StrictMarshalers: true}, root); err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", root, err, want)
		}
	}
}

func TestStrictMarshalersMapValueLabel(t *testing.T) {
	ptu := reflect.TypeFor[posMap[PTU]]()
	want := marWant(marTestPkg + "PTU (pointer-receiver codec in a map value: written as its fields, read by its method)")
	if err := walkStrictErr(t, &reflector.Reflector{StrictMarshalers: true}, ptu); err == nil || err.Error() != want {
		t.Errorf("map[string]PTU:\n got  %v\n want %s", err, want)
	}
	for _, root := range []reflect.Type{reflect.TypeFor[posMap[*PTU]](), reflect.TypeFor[posMap[VTU]]()} {
		if err := walkStrictErr(t, &reflector.Reflector{StrictMarshalers: true}, root); err != nil {
			t.Errorf("%v: %v", root, err)
		}
	}
	acks := map[reflect.Type]bool{reflect.TypeFor[PTU](): true}
	if err := walkStrictErr(t, &reflector.Reflector{StrictMarshalers: true, Marshalers: acks}, ptu); err != nil {
		t.Errorf("acknowledged: %v", err)
	}
}
