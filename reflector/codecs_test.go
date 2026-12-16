package reflector_test

import (
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/include"
	"github.com/qrotux/wireleaf/internal/corpus"
	"github.com/qrotux/wireleaf/jsonshape"
	"github.com/qrotux/wireleaf/reflector"
)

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
		integer   = `{"type":"integer"}`
		objN      = `{"type":"object","properties":{"N":{"type":"integer","format":"int64"}},"required":["N"]}`
		objA      = `{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}`
		refMixed  = `{"$ref":"#/components/schemas/Mixed"}`
		nullMixed = `{"anyOf":[{"$ref":"#/components/schemas/Mixed"},{"type":"null","enum":[null]}]}`
		refMarPtr = `{"$ref":"#/components/schemas/marPointer"}`
		nullMarP  = `{"anyOf":[{"$ref":"#/components/schemas/marPointer"},{"type":"null","enum":[null]}]}`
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
			{"root", str, str, labelPointer},
		}},
		{reflect.TypeFor[VT](), "VT", []posCell{
			{"field", str, "", ""},
			{"ptr", strNull, "", ""},
			{"elem", str, "", ""},
			{"map", str, "", ""},
			{"root", str, str, ""},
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
			{"field", integer, "", labelPointer},
			{"ptr", `{"type":["integer","null"]}`, "", ""},
			{"elem", integer, "", ""},
			{"map", `{"type":"object"}`, "", labelMapValue},
			{"root", integer, integer, labelPointer},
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
				out, err := reflectWith(t, &reflector.Reflector{Marshalers: map[reflect.Type]bool{c.typ: true}}, root)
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
				err = strictErr(t, &reflector.Reflector{}, root)
				switch {
				case cell.label == "" && err != nil:
					t.Errorf("strict: %v, want no report", err)
				case cell.label != "":
					want := marWant(c.typ.PkgPath() + "." + c.typ.Name() + " (" + cell.label + ")")
					if err == nil || err.Error() != want {
						t.Errorf("strict:\n got  %v\n want %s", err, want)
					}
					acks := map[reflect.Type]bool{reflect.PointerTo(c.typ): true}
					if err := strictErr(t, &reflector.Reflector{Marshalers: acks}, root); err != nil {
						t.Errorf("acknowledged: %v", err)
					}
				}
			})
		}
	}

	// An array element follows its container: through a field it is assumed
	// addressable, as the field is.
	for _, c := range []struct {
		root      reflect.Type
		pos       string
		node      string
		component string
		report    string
	}{
		{reflect.TypeFor[posField[[2]PT]](), "field", `{"type":"array","minItems":2,"maxItems":2,"items":{"type":"string"}}`, "PT", marTestPkg + "PT (" + labelPointer + ")"},
	} {
		out, err := reflectWith(t, &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[PT](): true}}, c.root)
		if err != nil {
			t.Fatalf("%v: %v", c.root, err)
		}
		if node, _ := posNode(t, out, c.root, c.pos, ""); node != c.node {
			t.Errorf("%v:\n got  %s\n want %s", c.root, node, c.node)
		}
		if _, ok := out[c.component]; ok {
			t.Errorf("%v: %s has a component", c.root, c.component)
		}
		err = strictErr(t, &reflector.Reflector{}, c.root)
		if c.report == "" && err != nil {
			t.Errorf("%v strict: %v, want no report", c.root, err)
		}
		if c.report != "" && (err == nil || err.Error() != marWant(c.report)) {
			t.Errorf("%v strict:\n got  %v\n want %s", c.root, err, marWant(c.report))
		}
	}

	// A map value is never addressable, so a pointer-only codec on a byte slice
	// there leaves base64, null when nil, which is the acknowledged marshaler's
	// Go shape too: the value refers to the definition. walkJSON fails on a
	// report.
	if got, want := walkJSON(t, nil, reflect.TypeFor[posMap[prBytes]]()), `{"PosMapPrBytes":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/prBytes"},{"type":"null","enum":[null]}]}}},"required":["m"]},"prBytes":{"type":"string","contentEncoding":"base64"}}`; got != want {
		t.Errorf("prBytes map value:\n got  %s\n want %s", got, want)
	}

	// A named array is one definition, but its elements are reported at the
	// reach that uses it.
	wantPair := marWant(marTestPkg + "PT (" + labelPointer + ")")
	if err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[posField[ptPair]]()); err == nil || err.Error() != wantPair {
		t.Errorf("ptPair field:\n got  %v\n want %s", err, wantPair)
	}
	for _, root := range []reflect.Type{reflect.TypeFor[posPtr[ptPair]](), reflect.TypeFor[posElem[ptPair]]()} {
		if err := strictErr(t, &reflector.Reflector{}, root); err != nil {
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
		{[]reflect.Type{reflect.TypeFor[posMap[big.Int]](), reflect.TypeFor[posField[big.Int]]()}, "math/big.Int (" + labelPointer + ")"},
	} {
		if err := strictErr(t, &reflector.Reflector{}, c.roots...); err == nil || err.Error() != marWant(c.want) {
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

// The text rule: a visible MarshalText without a visible MarshalJSON is a
// string; a struct whose pointer reads text is still its fields or its
// MarshalJSON's kind walk.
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

func TestTextRules(t *testing.T) {
	want := `{"StatusEnum":{"type":"object","properties":{"s":{"type":"integer","format":"int64"}},"required":["s"]},` +
		`"txtCompat":{"type":"object","properties":{"in":{"$ref":"#/components/schemas/txtIn"},"inJSON":{"$ref":"#/components/schemas/txtInJSON"},"big":{"type":"integer"},"float":{"type":"string"},"rat":{"type":"string"},"code":{"type":"string"},"pair":{"type":"string"},"ip":{"type":"string"},"codes":{"type":["array","null"],"items":{"type":"string"}},"pIn":{"anyOf":[{"$ref":"#/components/schemas/txtIn"},{"type":"null","enum":[null]}]}},"required":["in","inJSON","big","float","rat","code","pair","ip","codes","pIn"]},` +
		`"txtIn":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]},` +
		`"txtInJSON":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}}`
	acks := map[reflect.Type]bool{
		reflect.TypeFor[txtIn](): true, reflect.TypeFor[txtInJSON](): true, reflect.TypeFor[corpus.State](): true,
		reflect.TypeFor[big.Int](): true, reflect.TypeFor[big.Float](): true, reflect.TypeFor[big.Rat](): true,
	}
	if got := walkJSON(t, &reflector.Reflector{Marshalers: acks}, reflect.TypeFor[txtCompat](), reflect.TypeFor[corpus.StatusEnum]()); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// txtEvent is a union carrier whose value MarshalText makes it a string, a
// root included.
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

// txtEdgeNode is txtEventNode with one default edge to itself.
type txtEdgeNode struct{ txtEventNode }

func (n txtEdgeNode) Edges() map[string]include.Edge {
	return map[string]include.Edge{"next": {Target: func() include.Resource { return n }}}
}
func (txtEdgeNode) Defaults() []string { return []string{"next"} }

// A struct root with a text marshaler is the string encoding/json writes, as
// at every other reach; apidoc's object-only operations refuse it.
func TestStructRootTextMarshaler(t *testing.T) {
	const str = `{"type":"string"}`
	vt, field := reflect.TypeFor[VT](), reflect.TypeFor[posField[VT]]()
	for _, roots := range [][]reflect.Type{{vt}, {vt, field}, {field, vt}} {
		out, err := reflectWith(t, nil, roots...)
		if err != nil {
			t.Fatalf("%v: %v", roots, err)
		}
		if got := componentJSON(t, out, "VT"); got != str {
			t.Errorf("%v: VT:\n got  %s\n want %s", roots, got, str)
		}
		if len(roots) > 1 {
			if got := jsonOf(t, out["PosFieldVT"].Props[0].Schema); got != str {
				t.Errorf("%v: the field: got %s, want an inline string", roots, got)
			}
		}
	}
	// A text-writing root is the string whichever root is walked first; its
	// fields are never walked.
	a, b := reflect.TypeFor[txtA](), reflect.TypeFor[txtB]()
	wantAB := `{"txtA":{"type":"string"},` +
		`"txtB":{"type":"object","properties":{"a":{"type":["string","null"]}},"required":["a"]}}`
	for _, roots := range [][]reflect.Type{{a, b}, {b, a}} {
		if got := walkJSON(t, nil, roots...); got != wantAB {
			t.Errorf("%v:\n got  %s\n want %s", roots, got, wantAB)
		}
	}
	if got, want := walkJSON(t, nil, reflect.TypeFor[txtSelf]()), `{"txtSelf":{"type":"string"}}`; got != want {
		t.Errorf("txtSelf:\n got  %s\n want %s", got, want)
	}

	if err := strictErr(t, &reflector.Reflector{}, vt, field); err != nil {
		t.Errorf("strict: %v, want no report", err)
	}
	if got := jsonOf(t, reflector.Reflect[VT]().Map()); got != str {
		t.Errorf("Reflect[VT]: got %s, want %s", got, str)
	}

	_, err := apidoc.SchemaFor(&reflector.Reflector{}, txtEventNode{}, include.IncludeTree{}, include.Limits{})
	if want := `apidoc: SchemaFor: node "txtEvent" base schema is a scalar, want an object`; err == nil || err.Error() != want {
		t.Errorf("SchemaFor:\n got  %v\n want %s", err, want)
	}
	_, err = apidoc.FieldUnionOf[txtEvent]("type", apidoc.Arm("item", "item"), apidoc.Arm("stream", "stream")).
		Schema(&reflector.Reflector{}, apidoc.NewComponents())
	if want := "apidoc: FieldUnion[txtEvent]: txtEvent reflects to a scalar, not an object"; err == nil || err.Error() != want {
		t.Errorf("FieldUnion:\n got  %v\n want %s", err, want)
	}

	_, _, err = apidoc.EmitComponent(&reflector.Reflector{}, txtEdgeNode{})
	if want := `apidoc: node "txtEvent" base schema is a scalar, want an object to stitch edges into`; err == nil || err.Error() != want {
		t.Errorf("stitch:\n got  %v\n want %s", err, want)
	}

	var got any
	func() {
		defer func() { got = recover() }()
		reflector.Reflect[VT]().Set("properties.x", map[string]any{"type": "string"})
	}()
	if want := `apidoc: Set("properties.x"): segment "properties": node is a scalar, not an object`; got != want {
		t.Errorf("Set:\n got  %v\n want %s", got, want)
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
		if err := strictErr(t, &reflector.Reflector{}, root); err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", root, err, want)
		}
	}
}

func TestStrictMarshalersMapValueLabel(t *testing.T) {
	ptu := reflect.TypeFor[posMap[PTU]]()
	want := marWant(marTestPkg + "PTU (pointer-receiver codec in a map value: written as its fields, read by its method)")
	if err := strictErr(t, &reflector.Reflector{}, ptu); err == nil || err.Error() != want {
		t.Errorf("map[string]PTU:\n got  %v\n want %s", err, want)
	}
	for _, root := range []reflect.Type{reflect.TypeFor[posMap[*PTU]](), reflect.TypeFor[posMap[VTU]]()} {
		if err := strictErr(t, &reflector.Reflector{}, root); err != nil {
			t.Errorf("%v: %v", root, err)
		}
	}
	acks := map[reflect.Type]bool{reflect.TypeFor[PTU](): true}
	if err := strictErr(t, &reflector.Reflector{Marshalers: acks}, ptu); err != nil {
		t.Errorf("acknowledged: %v", err)
	}
}

type (
	crBig struct {
		N *big.Int   `json:"n"`
		F *big.Float `json:"f"`
	}
	crBigValue struct {
		N big.Int `json:"n"`
	}
	crBigMap struct {
		M map[string]big.Int `json:"m"`
	}
	// crU, crCode and crName read text but write their fields or kind.
	crU struct {
		A int `json:"a"`
	}
	crUField struct {
		U crU `json:"u"`
	}
	crCode     int
	crCodeHold struct {
		C crCode `json:"c"`
	}
	crName     string
	crNameHold struct {
		N crName `json:"n"`
	}
	crBlob     []byte
	crBlobHold struct {
		B crBlob `json:"b"`
	}
	crBigPattern struct {
		N *big.Int `json:"n" pattern:"^1$"`
	}
	crUPattern struct {
		U crU `json:"u" pattern:"^1$"`
	}
)

func (*crU) UnmarshalText([]byte) error    { return nil }
func (*crCode) UnmarshalText([]byte) error { return nil }
func (*crName) UnmarshalText([]byte) error { return nil }
func (*crBlob) UnmarshalText([]byte) error { return nil }

// TestCodecRules pins each codec rule by the components it gives and the
// marshaler check's report.
func TestCodecRules(t *testing.T) {
	const labelTextUnmarshaler = "text unmarshaler: written as its kind or fields, read only from a JSON string"
	for _, c := range []struct {
		name   string
		roots  []reflect.Type
		want   string
		report string
	}{
		{"big pointers", []reflect.Type{reflect.TypeFor[crBig]()},
			`{"crBig":{"type":"object","properties":{"n":{"type":["integer","null"]},"f":{"type":["string","null"]}},"required":["n","f"]}}`, ""},
		{"big.Int by value", []reflect.Type{reflect.TypeFor[crBigValue]()},
			`{"crBigValue":{"type":"object","properties":{"n":{"type":"integer"}},"required":["n"]}}`,
			"math/big.Int (" + labelPointer + ")"},
		{"big.Int map value", []reflect.Type{reflect.TypeFor[crBigMap]()},
			`{"crBigMap":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"type":"object"}}},"required":["m"]}}`,
			"math/big.Int (" + labelMapValue + ")"},
		{"text unmarshaler struct", []reflect.Type{reflect.TypeFor[crUField]()},
			`{"crU":{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]},` +
				`"crUField":{"type":"object","properties":{"u":{"$ref":"#/components/schemas/crU"}},"required":["u"]}}`,
			marTestPkg + "crU (" + labelTextUnmarshaler + ")"},
		{"text unmarshaler int", []reflect.Type{reflect.TypeFor[crCodeHold]()},
			`{"crCodeHold":{"type":"object","properties":{"c":{"type":"integer","format":"int64"}},"required":["c"]}}`,
			marTestPkg + "crCode (" + labelTextUnmarshaler + ")"},
		{"text unmarshaler string", []reflect.Type{reflect.TypeFor[crNameHold]()},
			`{"crNameHold":{"type":"object","properties":{"n":{"type":"string"}},"required":["n"]}}`, ""},
		{"text unmarshaler byte slice", []reflect.Type{reflect.TypeFor[crBlobHold]()},
			`{"crBlob":{"type":"string","contentEncoding":"base64"},"crBlobHold":{"type":"object","properties":{"b":{"anyOf":[{"$ref":"#/components/schemas/crBlob"},{"type":"null","enum":[null]}]}},"required":["b"]}}`, ""},
		{"value text root", []reflect.Type{reflect.TypeFor[VT]()}, `{"VT":{"type":"string"}}`, ""},
		{"value text root and field", []reflect.Type{reflect.TypeFor[VT](), reflect.TypeFor[posField[VT]]()},
			`{"PosFieldVT":{"type":"object","properties":{"f":{"type":"string"}},"required":["f"]},"VT":{"type":"string"}}`, ""},
		{"pointer text root", []reflect.Type{reflect.TypeFor[PT]()}, `{"PT":{"type":"string"}}`,
			marTestPkg + "PT (" + labelPointer + ")"},
	} {
		t.Run(c.name, func(t *testing.T) {
			acks := map[reflect.Type]bool{
				reflect.TypeFor[big.Int](): true, reflect.TypeFor[crU](): true, reflect.TypeFor[crCode](): true, reflect.TypeFor[PT](): true,
			}
			if got := walkJSON(t, &reflector.Reflector{Marshalers: acks}, c.roots...); got != c.want {
				t.Errorf("components:\n got  %s\n want %s", got, c.want)
			}
			err := strictErr(t, &reflector.Reflector{}, c.roots...)
			switch {
			case c.report == "" && err != nil:
				t.Errorf("strict: %v, want no report", err)
			case c.report != "" && (err == nil || err.Error() != marWant(c.report)):
				t.Errorf("strict:\n got  %v\n want %s", err, marWant(c.report))
			}
		})
	}

	// A string keyword is judged by the JSON type encoding/json writes these
	// types as.
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[crBigPattern](), "reflector: crBigPattern.n: tag pattern does not apply to an integer, the JSON type the field is written as"},
		{reflect.TypeFor[crUPattern](), "reflector: crUPattern.u: tag pattern does not apply to an object, the JSON type the field is written as"},
	} {
		if _, err := reflectWith(t, nil, c.root); err == nil || err.Error() != c.want {
			t.Errorf("%v:\n got  %v\n want %s", c.root, err, c.want)
		}
	}
}

// wireAdmits reports whether n, its references resolved in out, admits the
// JSON value raw. It reads the keywords the codec oracles meet: type, $ref,
// anyOf, items with minItems and maxItems, properties with required,
// additionalProperties, minimum and maximum, and base64 contentEncoding.
func wireAdmits(out map[string]*apidoc.IRNode, n *apidoc.IRNode, raw json.RawMessage) bool {
	switch {
	case n == nil:
		return false
	case n.Ref != "":
		return wireAdmits(out, out[n.Ref], raw)
	case len(n.AnyOf) > 0:
		return slices.ContainsFunc(n.AnyOf, func(a *apidoc.IRNode) bool { return wireAdmits(out, a, raw) })
	case n.Kind == apidoc.KindOpaque:
		return string(n.Opaque) == "{}"
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return false
	}
	typ := ""
	switch x := v.(type) {
	case nil:
		typ = "null"
	case bool:
		typ = "boolean"
	case string:
		typ = "string"
		if n.ContentEncoding == "base64" {
			if _, err := base64.StdEncoding.DecodeString(x); err != nil {
				return false
			}
		}
	case json.Number:
		typ = "number"
		if !strings.ContainsAny(x.String(), ".eE") {
			typ = "integer"
		}
		f, _ := x.Float64()
		if n.Minimum != nil && f < *n.Minimum || n.Maximum != nil && f > *n.Maximum {
			return false
		}
	case []any:
		typ = "array"
		var items []json.RawMessage
		_ = json.Unmarshal(raw, &items)
		if n.MinItems != nil && len(items) < *n.MinItems || n.MaxItems != nil && len(items) > *n.MaxItems {
			return false
		}
		for _, it := range items {
			if n.Items != nil && !wireAdmits(out, n.Items, it) {
				return false
			}
		}
	case map[string]any:
		typ = "object"
		var props map[string]json.RawMessage
		_ = json.Unmarshal(raw, &props)
		for _, p := range n.Props {
			pv, ok := props[p.Name]
			if !ok && p.Required || ok && !wireAdmits(out, p.Schema, pv) {
				return false
			}
			delete(props, p.Name)
		}
		if ap, ok := n.AdditionalProperties.(*apidoc.IRNode); ok {
			for _, pv := range props {
				if !wireAdmits(out, ap, pv) {
					return false
				}
			}
		}
	}
	return len(n.Types) == 0 || slices.Contains(n.Types, typ) || typ == "integer" && slices.Contains(n.Types, "number")
}

// checkWire marshals v with encoding/json, expects the bytes want and checks
// that the component root, reflected with acks acknowledged, admits them.
func checkWire(t *testing.T, acks map[reflect.Type]bool, root reflect.Type, v any, want string) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal(%T): %v", v, err)
	}
	if string(b) != want {
		t.Errorf("json.Marshal(%T) = %s, want %s", v, b, want)
	}
	out, err := reflectWith(t, &reflector.Reflector{Marshalers: acks}, root)
	if err != nil {
		t.Fatalf("reflect %v: %v", root, err)
	}
	if n := out[reflector.ComponentName(root)]; !wireAdmits(out, n, b) {
		t.Errorf("%v: schema %s does not admit %s", root, jsonOf(t, out), b)
	}
}

// ackBytes is a named byte slice whose MarshalJSON writes what its Go shape
// does.
type ackBytes []byte

func (b ackBytes) MarshalJSON() ([]byte, error) { return json.Marshal([]byte(b)) }

// An acknowledged JSON marshaler is described by its Go shape, which for a
// byte slice is the base64 string.
func TestAckMarshalJSONByteSlice(t *testing.T) {
	const str64 = `{"type":"string","contentEncoding":"base64"}`
	typ, root := reflect.TypeFor[ackBytes](), reflect.TypeFor[posField[ackBytes]]()
	acks := map[reflect.Type]bool{typ: true}
	out, err := reflectWith(t, &reflector.Reflector{Marshalers: acks}, root)
	if err != nil {
		t.Fatal(err)
	}
	if got := componentJSON(t, out, "ackBytes"); got != str64 {
		t.Errorf("ackBytes:\n got  %s\n want %s", got, str64)
	}
	if err := strictErr(t, &reflector.Reflector{}, root); err == nil || err.Error() != marWant(marTestPkg+"ackBytes ("+labelMarshaler+")") {
		t.Errorf("strict: %v", err)
	}
	checkWire(t, acks, root, &posField[ackBytes]{F: ackBytes{1, 2}}, `{"f":"AQI="}`)
	checkWire(t, acks, reflect.TypeFor[posMap[ackBytes]](), posMap[ackBytes]{M: map[string]ackBytes{"a": {1, 2}}}, `{"m":{"a":"AQI="}}`)
}

// atList is a slice of int whose pointer AppendText only the v2-backed
// encoding/json calls; legacy writes a nil atList as null.
type atList []int

func (*atList) AppendText(b []byte) ([]byte, error) { return append(b, "at"...), nil }

// atPtr is a struct whose pointer AppendText only the v2-backed encoding/json
// calls, and only where atPtr is addressable.
type atPtr struct{ N int }

func (*atPtr) AppendText(b []byte) ([]byte, error) { return append(b, "p"...), nil }

// atQuad is a byte array whose AppendText only the v2-backed encoding/json
// calls.
type atQuad [4]byte

func (atQuad) AppendText(b []byte) ([]byte, error) { return append(b, "q"...), nil }

// An AppendText the linked encoding/json calls writes a string, an element of
// a slice included; one it does not call leaves the Go shape and its null.
func TestAppendTextAddressable(t *testing.T) {
	root := reflect.TypeFor[posElem[atList]]()
	want, wire := `{"PosElemAtList":{"type":"object","properties":{"s":{"type":["array","null"],"items":{"anyOf":[{"$ref":"#/components/schemas/atList"},{"type":"null","enum":[null]}]}}},"required":["s"]},`+
		`"atList":{"type":"array","items":{"type":"integer","format":"int64"}}}`, `{"s":[null,[1]]}`
	if jsonshape.V2() {
		want, wire = `{"PosElemAtList":{"type":"object","properties":{"s":{"type":["array","null"],"items":{"type":"string"}}},"required":["s"]}}`, `{"s":["at","at"]}`
	}
	if got := walkJSON(t, nil, root); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	checkWire(t, nil, root, &posElem[atList]{S: []atList{nil, {1}}}, wire)

	// A pointer AppendText is a writer like a pointer MarshalText: a field
	// assumes a pointer, and a map value is written from its fields.
	field, mapped := reflect.TypeFor[posField[atPtr]](), reflect.TypeFor[posMap[atPtr]]()
	ref := `{"$ref":"#/components/schemas/atPtr"}`
	fieldNode, mapNode, fieldWire, report := ref, ref, `{"f":{"N":0}}`, ""
	if jsonshape.V2() {
		fieldNode, mapNode, fieldWire, report = `{"type":"string"}`,
			`{"type":"object","properties":{"N":{"type":"integer","format":"int64"}},"required":["N"]}`,
			`{"f":"p"}`, marWant(marTestPkg+"atPtr ("+labelPointer+")")
	}
	acks := map[reflect.Type]bool{reflect.TypeFor[atPtr](): true}
	out, err := reflectWith(t, &reflector.Reflector{Marshalers: acks}, field, mapped)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := posNode(t, out, field, "field", ""); got != fieldNode {
		t.Errorf("field:\n got  %s\n want %s", got, fieldNode)
	}
	if got, _ := posNode(t, out, mapped, "map", ""); got != mapNode {
		t.Errorf("map value:\n got  %s\n want %s", got, mapNode)
	}
	if err := strictErr(t, &reflector.Reflector{}, field); report == "" && err != nil || report != "" && (err == nil || err.Error() != report) {
		t.Errorf("strict:\n got  %v\n want %s", err, report)
	}
	checkWire(t, acks, field, &posField[atPtr]{}, fieldWire)
	checkWire(t, acks, mapped, posMap[atPtr]{M: map[string]atPtr{"a": {}}}, `{"m":{"a":{"N":0}}}`)
}

// atText writes "abcd" through AppendText and reads text through UnmarshalText.
type atText [4]byte

func (a atText) AppendText(b []byte) ([]byte, error) { return append(b, a[:]...), nil }
func (a *atText) UnmarshalText(b []byte) error       { copy(a[:], b); return nil }

// Where encoding/json does not call AppendText, legacy, a text unmarshaler with
// it is written as its kind and read only from a string: label 4. On the v2
// build it writes the string it reads.
func TestAppendTextUnmarshalText(t *testing.T) {
	root := reflect.TypeFor[posField[atText]]()
	const label4 = "text unmarshaler: written as its kind or fields, read only from a JSON string"
	node, wire, report := `{"$ref":"#/components/schemas/atText"}`, `{"f":[97,98,99,100]}`, marWant(marTestPkg+"atText ("+label4+")")
	if jsonshape.V2() {
		node, wire, report = `{"type":"string"}`, `{"f":"abcd"}`, ""
	}
	acks := map[reflect.Type]bool{reflect.TypeFor[atText](): true}
	out, err := reflectWith(t, &reflector.Reflector{Marshalers: acks}, root)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := posNode(t, out, root, "field", ""); got != node {
		t.Errorf("field:\n got  %s\n want %s", got, node)
	}
	if err := strictErr(t, &reflector.Reflector{}, root); report == "" && err != nil || report != "" && (err == nil || err.Error() != report) {
		t.Errorf("strict:\n got  %v\n want %s", err, report)
	}
	checkWire(t, acks, root, &posField[atText]{F: atText{'a', 'b', 'c', 'd'}}, wire)

	// The written bytes read back only where they are the string; a non-string
	// never reads.
	if err := json.Unmarshal([]byte(wire), &posField[atText]{}); (err == nil) != jsonshape.V2() {
		t.Errorf("decode %s: %v, want success only on the v2 build", wire, err)
	}
	if err := json.Unmarshal([]byte(`{"f":[97,98,99,100]}`), &posField[atText]{}); err == nil {
		t.Error("decode an array: no error, want UnmarshalText's refusal")
	}
	var got posField[atText]
	if err := json.Unmarshal([]byte(`{"f":"abcd"}`), &got); err != nil || got.F != (atText{'a', 'b', 'c', 'd'}) {
		t.Errorf(`decode "abcd" = %v, %v`, got.F, err)
	}
}

// An AppendText-only type is a string where encoding/json calls the method and
// its Go shape elsewhere, at every reach, and never reported.
func TestAppendTextOnly(t *testing.T) {
	field, mapped := reflect.TypeFor[posField[atQuad]](), reflect.TypeFor[posMap[atQuad]]()
	want, fieldWire, mapWire := `{"PosFieldAtQuad":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/atQuad"}},"required":["f"]},`+
		`"PosMapAtQuad":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/atQuad"}}},"required":["m"]},`+
		`"atQuad":{"type":"array","minItems":4,"maxItems":4,"items":{"type":"integer","minimum":0,"maximum":255,"format":"uint8"}}}`,
		`{"f":[1,2,3,4]}`, `{"m":{"a":[1,2,3,4]}}`
	if jsonshape.V2() {
		want, fieldWire, mapWire = `{"PosFieldAtQuad":{"type":"object","properties":{"f":{"type":"string"}},"required":["f"]},`+
			`"PosMapAtQuad":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"type":"string"}}},"required":["m"]}}`,
			`{"f":"q"}`, `{"m":{"a":"q"}}`
	}
	if got := walkJSON(t, nil, field, mapped); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	checkWire(t, nil, field, &posField[atQuad]{F: atQuad{1, 2, 3, 4}}, fieldWire)
	checkWire(t, nil, mapped, posMap[atQuad]{M: map[string]atQuad{"a": {1, 2, 3, 4}}}, mapWire)
}
