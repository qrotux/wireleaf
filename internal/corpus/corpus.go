// Package corpus holds engine-neutral wire shapes: Go types with the JSON
// samples encoding/json writes for them and JSON it never writes. A schema
// reflected for a type must accept the samples and reject the Never bytes.
package corpus

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"math/big"
	"net"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"time"
)

// Case is one wire shape.
type Case struct {
	Name, Group string
	T           reflect.Type
	Samples     []any
	// Never holds bytes encoding/json writes for no value of T and a faithful
	// default-configuration schema rejects.
	Never []string
	// NeverClosed holds an object with a key T has no field for, which a schema
	// reflected with CloseObjects rejects.
	NeverClosed []string
	// Roots lists the types reflected together; nil means just T.
	Roots []reflect.Type
	// Marshalers lists the types the reflector's marshaler check reports for
	// the case, acknowledged so that its schema is reflected.
	Marshalers []reflect.Type
}

// Cases lists every shape, sorted by Name.
var Cases = build(slices.Concat([]Case{
	{Name: "PStr", Group: "ptr", T: reflect.TypeFor[PStr](), Samples: []any{PStr{}, PStr{s("a")}}, Never: []string{`[]`, `{"v":1}`}},
	{Name: "PPStr", Group: "ptr", T: reflect.TypeFor[PPStr](), Samples: []any{PPStr{}, PPStr{new(*string)}, PPStr{func() **string { p := s("a"); return &p }()}}, Never: []string{`[]`, `{"v":1}`}},
	{Name: "SPStr", Group: "ptr", T: reflect.TypeFor[SPStr](), Samples: []any{SPStr{[]*string{nil, s("a")}}}, Never: []string{`[]`, `{"v":{}}`, `{"v":[1]}`}},
	{Name: "SPPStr", Group: "ptr", T: reflect.TypeFor[SPPStr](), Samples: []any{SPPStr{[]**string{nil, new(*string)}}}, Never: []string{`[]`, `{"v":[1]}`}},
	{Name: "MPStr", Group: "ptr", T: reflect.TypeFor[MPStr](), Samples: []any{MPStr{map[string]*string{"k": nil, "j": s("a")}}}, Never: []string{`[]`, `{"v":{"k":1}}`}},
	{Name: "PSlice", Group: "ptr", T: reflect.TypeFor[PSlice](), Samples: []any{PSlice{}, PSlice{&[]string{"a"}}}, Never: []string{`[]`, `{"v":{}}`}},
	{Name: "SPLeaf", Group: "ptr", T: reflect.TypeFor[SPLeaf](), Samples: []any{SPLeaf{[]*Leaf{nil, {1}}}}, Never: []string{`[]`, `{"v":[1]}`}},
	{Name: "MPLeaf", Group: "ptr", T: reflect.TypeFor[MPLeaf](), Samples: []any{MPLeaf{map[string]*Leaf{"k": nil}}}, Never: []string{`[]`, `{"v":{"k":1}}`}},
	{Name: "PPLeaf", Group: "ptr", T: reflect.TypeFor[PPLeaf](), Samples: []any{PPLeaf{}, PPLeaf{new(*Leaf)}}, Never: []string{`[]`, `{"v":[]}`}},
	{Name: "SSPInt", Group: "ptr", T: reflect.TypeFor[SSPInt](), Samples: []any{SSPInt{[][]*int{{nil, i(1)}}}}, Never: []string{`[]`, `{"v":[["a"]]}`}},
	{Name: "APInt", Group: "ptr", T: reflect.TypeFor[APInt](), Samples: []any{APInt{[2]*int{nil, i(1)}}}, Never: []string{`[]`, `{"v":[1,"a"]}`}},
	{Name: "PSPLeaf", Group: "ptr", T: reflect.TypeFor[PSPLeaf](), Samples: []any{PSPLeaf{}, PSPLeaf{&[]*Leaf{nil}}}, Never: []string{`[]`, `{"v":[1]}`}},
	{Name: "PStrOmit", Group: "ptr", T: reflect.TypeFor[PStrOmit](), Samples: []any{PStrOmit{}, PStrOmit{s("a")}}, Never: []string{`[]`, `{"v":null}`}},
	{Name: "NilSlice", Group: "ptr", T: reflect.TypeFor[NilSlice](), Samples: []any{NilSlice{[]string{"a"}}, NilSlice{}}, Never: []string{`[]`, `{"v":[1]}`}},
	{Name: "NilMap", Group: "ptr", T: reflect.TypeFor[NilMap](), Samples: []any{NilMap{map[string]int{"a": 1}}, NilMap{}}, Never: []string{`[]`, `{"v":{"a":"x"}}`}},
	{Name: "OmitZero", Group: "ptr", T: reflect.TypeFor[OmitZero](), Samples: []any{OmitZero{}, OmitZero{Leaf{1}, time.Unix(0, 0).UTC()}}, Never: []string{`[]`, `{"v":1}`, `{"t":1}`}},

	{Name: "ES", Group: "embcoll", T: reflect.TypeFor[ES](), Samples: []any{ES{StrList{"a"}}}, Never: []string{`[]`, `["a"]`, `{"StrList":{}}`}},
	{Name: "EP", Group: "embcoll", T: reflect.TypeFor[EP](), Samples: []any{EP{PtrList{s("x"), nil}}}, Never: []string{`[]`, `["a"]`, `{"PtrList":{}}`}},
	{Name: "EM", Group: "embcoll", T: reflect.TypeFor[EM](), Samples: []any{EM{Dict{"k": 1}}}, Never: []string{`[]`, `{"Dict":[]}`}},
	{Name: "ESu", Group: "embcoll", T: reflect.TypeFor[ESu](), Samples: []any{ESu{strList{"a"}}}, Never: []string{`[]`, `["a"]`}},
	{Name: "EMu", Group: "embcoll", T: reflect.TypeFor[EMu](), Samples: []any{EMu{dict{"k": 1}}}, Never: []string{`[]`}},
	{Name: "ESp", Group: "embcoll", T: reflect.TypeFor[ESp](), Samples: []any{ESp{}, ESp{&StrList{"a"}}}, Never: []string{`[]`, `{"StrList":{}}`}},
	{Name: "EMp", Group: "embcoll", T: reflect.TypeFor[EMp](), Samples: []any{EMp{}, EMp{&Dict{"k": 1}}}, Never: []string{`[]`, `{"Dict":[]}`}},
	{Name: "ESt", Group: "embcoll", T: reflect.TypeFor[ESt](), Samples: []any{ESt{StrList{"a"}}}, Never: []string{`[]`, `{"tags":{}}`}},
	{Name: "ESo", Group: "embcoll", T: reflect.TypeFor[ESo](), Samples: []any{ESo{}, ESo{StrList{"a"}}}, Never: []string{`[]`, `{"tags":{}}`}},
	{Name: "ESx", Group: "embcoll", T: reflect.TypeFor[ESx](), Samples: []any{ESx{StrList{"a"}, 1}}, Never: []string{`[]`, `{"StrList":["a"],"a":"x"}`}},
	{Name: "ESdash", Group: "embcoll", T: reflect.TypeFor[ESdash](), Samples: []any{ESdash{StrList{"a"}, 1}}, Never: []string{`[]`, `{"a":"x"}`}},
	{Name: "EA", Group: "embcoll", T: reflect.TypeFor[EA](), Samples: []any{EA{Arr{1, 2}}}, Never: []string{`[]`, `{"Arr":{}}`}},

	{Name: "EmbPtr", Group: "embstruct", T: reflect.TypeFor[EmbPtr](), Samples: []any{EmbPtr{nil, 1}, EmbPtr{&Inner{1, "y"}, 1}}, Never: []string{`[]`, `{"x":"a","y":"y","z":1}`, `{"z":"a"}`}},
	{Name: "EmbTagged", Group: "embstruct", T: reflect.TypeFor[EmbTagged](), Samples: []any{EmbTagged{Inner{1, "y"}, 2}}, Never: []string{`[]`, `{"inner":[],"z":2}`, `{"inner":{"x":1,"y":"y"},"z":"a"}`}},
	{Name: "EmbUnexp", Group: "embstruct", T: reflect.TypeFor[EmbUnexp](), Samples: []any{EmbUnexp{inner2{1}, 2}}, Never: []string{`[]`, `{"a":"x","b":2}`}},
	{Name: "Dom", Group: "embstruct", T: reflect.TypeFor[Dom](), Samples: []any{Dom{Base{"s", 1}, 2}}, Never: []string{`[]`, `{"k":1,"x":"a"}`}},
	{Name: "DomFirst", Group: "embstruct", T: reflect.TypeFor[DomFirst](), Samples: []any{DomFirst{2, Base{"s", 1}}}, Never: []string{`[]`, `{"x":"a","k":1}`}},
	{Name: "Tie", Group: "embstruct", T: reflect.TypeFor[Tie](), Samples: []any{Tie{T1{1}, T2{"a"}, 3}}, Never: []string{`[]`, `{"z":"a"}`}},
	{Name: "TieTag", Group: "embstruct", T: reflect.TypeFor[TieTag](), Samples: []any{TieTag{T3{1}, T4{"a"}}}, Never: []string{`[]`, `{"n":"a","N":"a"}`, `{"n":1,"N":1}`}},
	{Name: "Untagged", Group: "embstruct", T: reflect.TypeFor[Untagged](), Samples: []any{Untagged{"n", 0}, Untagged{"n", 2}}, Never: []string{`[]`, `{"Name":1}`}},

	{Name: "Named", Group: "named", T: reflect.TypeFor[Named](), Samples: []any{Named{"a", Tags{"t"}, Dict{"k": 1}, Leaf{1}, []Leaf{{1}}, map[string]Leaf{"k": {1}}, nil}}, Never: []string{`[]`, `{"s":1,"t":["t"],"d":{"k":1},"l":{"a":1},"e":[{"a":1}],"m":{"k":{"a":1}},"p":null}`, `{"s":null,"t":["t"],"d":{"k":1},"l":{"a":1},"e":[{"a":1}],"m":{"k":{"a":1}},"p":null}`}},
	{Name: "Node", Group: "named", T: reflect.TypeFor[Node](), Samples: []any{Node{Kids: []*Node{nil, {Kids: []*Node{}}}, Next: &Node{Kids: []*Node{}}}}, Never: []string{`[]`, `{"kids":{}}`}},
	{Name: "Anon", Group: "named", T: reflect.TypeFor[Anon](), Samples: []any{Anon{}}, Never: []string{`[]`, `{"v":[]}`}},

	{Name: "MapInt", Group: "mapkey", T: reflect.TypeFor[MapInt](), Samples: []any{MapInt{map[int]string{-1: "a", 2: "b"}}}, Never: []string{`[]`, `{"v":{"1":2}}`}},
	{Name: "MapU8", Group: "mapkey", T: reflect.TypeFor[MapU8](), Samples: []any{MapU8{map[uint8]bool{7: true}}}, Never: []string{`[]`, `{"v":{"1":"x"}}`}},
	{Name: "MapTK", Group: "mapkey", T: reflect.TypeFor[MapTK](), Samples: []any{MapTK{map[TK]int{{"a", "b"}: 1}}}, Never: []string{`[]`, `{"v":{"a:b":"x"}}`}},

	{Name: "Price", Group: "codec", T: reflect.TypeFor[Price](), Samples: []any{Price{}}, Never: []string{`[]`, `{"m":{}}`}, Marshalers: []reflect.Type{reflect.TypeFor[Money]()}},
	{Name: "Lv", Group: "codec", T: reflect.TypeFor[Lv](), Samples: []any{Lv{}}, Never: []string{`[]`, `{"l":1}`}},
	{Name: "Dur", Group: "codec", T: reflect.TypeFor[Dur](), Samples: []any{Dur{time.Second}}, Never: []string{`[]`, `{"d":"1s"}`, `{"d":null}`}},
	{Name: "Num", Group: "codec", T: reflect.TypeFor[Num](), Samples: []any{Num{"1.5"}}, Never: []string{`[]`, `{"n":"1.5"}`, `{"n":[]}`}},
	{Name: "Bytes", Group: "codec", T: reflect.TypeFor[Bytes](), Samples: []any{Bytes{[]byte{1, 2}}, Bytes{}}, Never: []string{`[]`, `{"b":1}`}},
	{Name: "Bytes4", Group: "codec", T: reflect.TypeFor[Bytes4](), Samples: []any{Bytes4{[4]byte{1, 2, 3, 4}}}, Never: []string{`[]`, `{"b":"AQIDBA=="}`, `{"b":1}`}},
	{Name: "Stringly", Group: "codec", T: reflect.TypeFor[Stringly](), Samples: []any{Stringly{1, true, 1.5, i(2)}, Stringly{}}, Never: []string{`[]`, `{"n":1,"b":"true","f":"1.5","p":"2"}`}},
	{Name: "IPs", Group: "codec", T: reflect.TypeFor[IPs](), Samples: []any{IPs{net.ParseIP("10.0.0.1"), netip.MustParseAddr("::1")}}, Never: []string{`[]`, `{"ip":1,"addr":"::1"}`}},
	{Name: "BigN", Group: "codec", T: reflect.TypeFor[BigN](), Samples: []any{BigN{big.NewInt(7)}, BigN{}}, Never: []string{`[]`, `{"n":[]}`}},
	{Name: "Any", Group: "codec", T: reflect.TypeFor[Any](), Samples: []any{Any{1}, Any{"x"}, Any{}}, Never: []string{`[]`, `{}`}},
	{Name: "Raw", Group: "codec", T: reflect.TypeFor[Raw](), Samples: []any{Raw{json.RawMessage(`[1]`)}, Raw{}}, Never: []string{`[]`, `{}`}},
	{Name: "Unsigned", Group: "codec", T: reflect.TypeFor[Unsigned](), Samples: []any{Unsigned{7}}, Never: []string{`[]`, `{"u":-1}`, `{"u":256}`}},
	{Name: "TA", Group: "codec", T: reflect.TypeFor[TA](), Samples: []any{TA{}}, Never: []string{`[]`, `{"t":"1970-01-01T00:00:00Z"}`, `{"t":1}`}},
	{Name: "NullStr", Group: "codec", T: reflect.TypeFor[NullStr](), Samples: []any{NullStr{sql.NullString{String: "x", Valid: true}}}, Never: []string{`[]`, `{"n":"x"}`}},
}, addedCases))

// Find returns the case named name.
func Find(name string) (Case, bool) {
	for _, c := range Cases {
		if c.Name == name {
			return c, true
		}
	}
	return Case{}, false
}

// build sorts cases and, where the first sample writes an object, makes that
// object plus an extra key the case's NeverClosed.
func build(cases []Case) []Case {
	for i := range cases {
		c := &cases[i]
		if len(c.Samples) == 0 {
			continue
		}
		b, err := json.Marshal(c.Samples[0])
		if err != nil {
			panic(c.Name + ": " + err.Error())
		}
		if !bytes.HasPrefix(b, []byte("{")) {
			continue
		}
		extra := `"unknown":1}`
		if s := string(b); s == "{}" {
			c.NeverClosed = []string{"{" + extra}
		} else {
			c.NeverClosed = []string{strings.TrimSuffix(s, "}") + "," + extra}
		}
	}
	slices.SortFunc(cases, func(a, b Case) int { return strings.Compare(a.Name, b.Name) })
	return cases
}

func s(v string) *string { return &v }
func i(v int) *int       { return &v }
