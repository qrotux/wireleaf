package jsonshape

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type StrList []string
type PtrList []*string
type Dict map[string]int
type Arr [2]int
type strList []string    //nolint:unused // fixture: an unexported non-struct embed
type dict map[string]int //nolint:unused // fixture: an unexported non-struct embed

type ES struct{ StrList }
type EP struct{ PtrList }
type EM struct{ Dict }
type ESu struct{ strList } //nolint:unused // fixture: encoding/json skips this embed
type EMu struct{ dict }    //nolint:unused // fixture: encoding/json skips this embed
type ESp struct{ *StrList }
type EMp struct{ *Dict }
type ESt struct {
	StrList `json:"tags"`
}
type ESo struct {
	StrList `json:"tags,omitempty"`
}
type ESx struct {
	StrList
	A int `json:"a"`
}
type ESdash struct {
	StrList `json:"-"`
	A       int `json:"a"`
}
type EA struct{ Arr }

type Inner struct {
	X int    `json:"x"`
	Y string `json:"y"`
}
type EmbPtr struct {
	*Inner
	Z int `json:"z"`
}
type EmbTagged struct {
	Inner `json:"inner"`
	Z     int `json:"z"`
}
type inner2 struct {
	A int `json:"a"`
}
type EmbUnexp struct {
	inner2
	B int `json:"b"`
}
type EmbUnexpPtr struct {
	*inner2
	B int `json:"b"`
}
type Base struct {
	X string `json:"x"`
	K int    `json:"k"`
}
type Dom struct {
	Base
	X int `json:"x"`
}
type DomFirst struct {
	X int `json:"x"`
	Base
}
type T1 struct {
	N int `json:"n"`
}
type T2 struct {
	N string `json:"n"`
}
type T3 struct {
	N int `json:"n"`
}
type T4 struct{ N string }
type TieTag struct {
	T3
	T4
}

// T5's untagged N and T6's tagged "N" meet at one depth; the tagged one wins.
type T5 struct{ N string }
type T6 struct {
	M int `json:"N"`
}
type TagWins struct {
	T5
	T6
}

type DiaL struct{ Inner }
type DiaR struct{ Inner }

// Tie and Diamond repeat a json key at one depth, which go vet's structtag
// check refuses in a declaration, so they are built at run time. Tie is
// struct{ T1; T2; Z int `json:"z"` }; Diamond embeds DiaL and DiaR, so Inner
// reaches it twice at the same depth and both its fields drop.
var (
	tieType = reflect.StructOf([]reflect.StructField{
		{Name: "T1", Type: reflect.TypeFor[T1](), Anonymous: true},
		{Name: "T2", Type: reflect.TypeFor[T2](), Anonymous: true},
		{Name: "Z", Type: reflect.TypeFor[int](), Tag: `json:"z"`},
	})
	diamondType = reflect.StructOf([]reflect.StructField{
		{Name: "DiaL", Type: reflect.TypeFor[DiaL](), Anonymous: true},
		{Name: "DiaR", Type: reflect.TypeFor[DiaR](), Anonymous: true},
		{Name: "Z", Type: reflect.TypeFor[int](), Tag: `json:"z"`},
	})
)

type inner struct{ X int }
type Tg struct {
	A     int `json:"it's"` //nolint:staticcheck // fixture: a name outside the legacy grammar
	inner `json:"in"`
}

type UTag struct {
	strList `json:"tags"` //nolint:unused // fixture: encoding/json skips this embed, tag or not
	A       int           `json:"a"`
}

type Cyc struct {
	*Cyc
	V int `json:"v"`
}

type in struct{ X int }
type In2 struct{ Y int }
type zeroer struct{ A int }

func (zeroer) IsZero() bool { return true }

// S mixes tag names and options, some of which the two encoding/json
// implementations read apart. Z and Arr are never written, whatever they hold.
type S struct {
	Bad  int `json:"it's"` //nolint:staticcheck // fixture: a name outside the legacy grammar
	Sp   int `json:"a b"`
	Uni  int `json:"ü"`
	Dash int `json:"-,"` //nolint:staticcheck // fixture: the key "-"
	Pct  int `json:"x%"`
	Emp  int `json:""`
	*in  `json:"pin"`
	In2
	Z   zeroer    `json:"z,omitzero"`
	T   time.Time `json:"t,omitzero"`
	PS  *int      `json:"ps,string"`
	SS  string    `json:"ss,string"`
	Arr [0]int    `json:"arr,omitempty"`
	St  struct{}  `json:"st,omitempty"`
}

type Page[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}
type GenEmb struct {
	Page[int]
	Z int `json:"z"`
}

type Stringly struct {
	N int     `json:"n,string"`
	B bool    `json:"b,string"`
	F float64 `json:"f,string"`
	P *int    `json:"p,string"`
}

type Lvl int

func (Lvl) MarshalText() ([]byte, error) { return []byte("lvl"), nil }

type NP *int

type AppendInt int

func (AppendInt) AppendText(b []byte) ([]byte, error) { return append(b, "app"...), nil }

type Opts struct {
	Skip   int       `json:"-"`
	Dash   int       `json:"-,"` //nolint:staticcheck // fixture: the key "-"
	Zero   int       `json:",omitzero"`
	Both   []int     `json:"both,omitempty,omitzero"`
	Ptr    *Inner    `json:"ptr,omitzero"`
	Arr    Arr       `json:"arr,omitempty"`
	Struct Inner     `json:"struct,omitempty"`
	Str    string    `json:"str,string"`
	Uptr   uintptr   `json:"uptr,string"`
	PInt   *int      `json:"pint,omitempty,string"`
	Text   Lvl       `json:"text,string"`
	Named  NP        `json:"named,string"`
	App    AppendInt `json:"app,string"`
	Slice  []int     `json:"slice,string"` //nolint:staticcheck // fixture: string has no effect on a slice
}

// Codec shapes: each struct writes or reads through a codec method of its own
// or one promoted from an embed.

type CodecList []string

func (c CodecList) MarshalJSON() ([]byte, error) { return json.Marshal([]string(c)) }

type CodecM []string

func (CodecM) MarshalJSON() ([]byte, error) { return []byte(`"m"`), nil }

type CodecSym []string

func (c CodecSym) MarshalJSON() ([]byte, error) { return json.Marshal([]string(c)) }
func (c *CodecSym) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, (*[]string)(c))
}

type codecLow []string

func (codecLow) MarshalJSON() ([]byte, error) { return []byte(`"u"`), nil }

type CodecOneOrMany []string

func (c *CodecOneOrMany) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*c = CodecOneOrMany{one}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(c))
}

type CodecMoney int64

func (CodecMoney) MarshalJSON() ([]byte, error) { return []byte(`"1.00"`), nil }

type codLeaf struct {
	X int `json:"x"`
}

type CodecKind string

type ERaw struct{ json.RawMessage }
type EAL struct{ CodecList }
type EMJ struct {
	CodecM
	A int `json:"a"`
}
type SymEmb struct{ CodecSym }
type UEmb struct{ codecLow }
type MOEmb struct{ CodecM }
type OMEmb struct{ CodecOneOrMany }
type PAEmb struct{ *CodecList }
type codInner struct{ CodecList }
type NestA struct {
	codInner
	B int `json:"b"`
}
type OwnM struct {
	CodecKind
	A int `json:"a"`
}

func (OwnM) MarshalJSON() ([]byte, error) { return []byte(`"own"`), nil }

type AliasU struct {
	CodecKind
	A int `json:"a"`
}

func (c *AliasU) UnmarshalJSON(b []byte) error {
	type plain AliasU
	return json.Unmarshal(b, (*plain)(c))
}

type MoneyEmb struct {
	CodecMoney
	Note string `json:"note"`
}
type IfaceEmb struct{ json.Marshaler }
type SE struct {
	*SE
	CodecList
}
type OwnS struct {
	codLeaf
	A int `json:"a"`
}

func (OwnS) MarshalJSON() ([]byte, error) { return []byte(`"own"`), nil }

// NoCodec sits next to a codec shape at the same depth. Its fields shadow every
// codec method promoted from deeper and make one declared at that depth
// ambiguous, so the wrapper has no codec method and encoding/json writes and
// reads the shape's fields one level down.
type NoCodec struct {
	MarshalJSON       struct{} `json:"-"`
	UnmarshalJSON     struct{} `json:"-"`
	MarshalText       struct{} `json:"-"`
	UnmarshalText     struct{} `json:"-"`
	AppendText        struct{} `json:"-"`
	MarshalJSONTo     struct{} `json:"-"`
	UnmarshalJSONFrom struct{} `json:"-"`
}

type BareERaw struct {
	ERaw
	NoCodec
}
type BareEAL struct {
	EAL
	NoCodec
}
type BareEMJ struct {
	EMJ
	NoCodec
}
type BareSymEmb struct {
	SymEmb
	NoCodec
}
type BareUEmb struct {
	UEmb
	NoCodec
}
type BareMOEmb struct {
	MOEmb
	NoCodec
}
type BareOMEmb struct {
	OMEmb
	NoCodec
}
type BarePAEmb struct {
	PAEmb
	NoCodec
}
type BareNestA struct {
	NestA
	NoCodec
}
type BareOwnM struct {
	OwnM
	NoCodec
}
type BareAliasU struct {
	AliasU
	NoCodec
}
type BareMoneyEmb struct {
	MoneyEmb
	NoCodec
}
type BareIfaceEmb struct {
	IfaceEmb
	NoCodec
}
type BareSE struct {
	SE
	NoCodec
}
type BareOwnS struct {
	OwnS
	NoCodec
}
type BarePT struct {
	PT
	NoCodec
}
type BareMixed struct {
	Mixed
	NoCodec
}

type shape struct {
	name string
	typ  reflect.Type // the type Fields reads
	// mk returns a pointer to the value the tests marshal: typ itself, or a
	// Bare wrapper whose first field is typ. Unexported embedded pointers on
	// the field paths are allocated by mk, because reflect cannot set them.
	mk func() any
}

func plain[T any](name string) shape {
	return shape{name, reflect.TypeFor[T](), func() any { return new(T) }}
}

func built(name string, typ reflect.Type) shape {
	return shape{name, typ, func() any { return reflect.New(typ).Interface() }}
}

func bare[T, W any](name string) shape {
	return shape{name, reflect.TypeFor[T](), func() any { return new(W) }}
}

var shapes = []shape{
	plain[Dom]("Dom"),
	plain[DomFirst]("DomFirst"),
	built("Tie", tieType),
	plain[TieTag]("TieTag"),
	plain[TagWins]("TagWins"),
	built("Diamond", diamondType),
	plain[EmbTagged]("EmbTagged"),
	plain[EmbUnexp]("EmbUnexp"),
	plain[EmbPtr]("EmbPtr"),
	{"EmbUnexpPtr", reflect.TypeFor[EmbUnexpPtr](), func() any { return &EmbUnexpPtr{inner2: &inner2{}} }},
	plain[ES]("ES"),
	plain[EP]("EP"),
	plain[EM]("EM"),
	plain[ESu]("ESu"),
	plain[EMu]("EMu"),
	plain[ESp]("ESp"),
	plain[EMp]("EMp"),
	plain[ESt]("ESt"),
	plain[ESo]("ESo"),
	plain[ESx]("ESx"),
	plain[ESdash]("ESdash"),
	plain[EA]("EA"),
	plain[Stringly]("Stringly"),
	plain[Opts]("Opts"),
	plain[Tg]("Tg"),
	// pin is allocated up front: encoding/json can write and fill it, but
	// reflect cannot set an unexported embedded pointer.
	{"S", reflect.TypeFor[S](), func() any { return &S{in: &in{}} }},
	plain[UTag]("UTag"),
	plain[Cyc]("Cyc"),
	plain[Page[Inner]]("Page"),
	plain[GenEmb]("GenEmb"),
	bare[ERaw, BareERaw]("ERaw"),
	bare[EAL, BareEAL]("EAL"),
	bare[EMJ, BareEMJ]("EMJ"),
	bare[SymEmb, BareSymEmb]("SymEmb"),
	bare[UEmb, BareUEmb]("UEmb"),
	bare[MOEmb, BareMOEmb]("MOEmb"),
	bare[OMEmb, BareOMEmb]("OMEmb"),
	bare[PAEmb, BarePAEmb]("PAEmb"),
	bare[NestA, BareNestA]("NestA"),
	bare[OwnM, BareOwnM]("OwnM"),
	bare[AliasU, BareAliasU]("AliasU"),
	bare[MoneyEmb, BareMoneyEmb]("MoneyEmb"),
	bare[IfaceEmb, BareIfaceEmb]("IfaceEmb"),
	bare[SE, BareSE]("SE"),
	bare[OwnS, BareOwnS]("OwnS"),
	bare[PT, BarePT]("PT"),
	bare[Mixed, BareMixed]("Mixed"),
}

// subject is one shape under test: the value to marshal and its fields, with
// Index rebased onto that value.
type subject struct {
	outer  reflect.Type
	fields []Field
}

func subjectOf(t *testing.T, s shape) subject {
	t.Helper()
	outer := reflect.TypeOf(s.mk()).Elem()
	if CodecOf(outer) != (Codec{}) {
		t.Fatalf("%v has codec methods %+v; wrap the shape in a Bare type", outer, CodecOf(outer))
	}
	fs := Fields(s.typ)
	if outer != s.typ {
		for i := range fs {
			fs[i].Index = append([]int{0}, fs[i].Index...)
		}
	}
	return subject{outer, fs}
}

// at walks index from the struct v points to. With alloc it allocates nil
// embedded pointers on the way; without it a nil pointer fails the test.
func at(t *testing.T, v reflect.Value, index []int, alloc bool) reflect.Value {
	t.Helper()
	v = v.Elem()
	for _, i := range index {
		if v.Kind() == reflect.Pointer {
			if v.IsNil() {
				if !alloc || !v.CanSet() {
					t.Fatalf("nil embedded pointer %v on path %v", v.Type(), index)
				}
				v.Set(reflect.New(v.Type().Elem()))
			}
			v = v.Elem()
		}
		v = v.Field(i)
	}
	return v
}

var (
	timeType = reflect.TypeFor[time.Time]()
	vmType   = reflect.TypeFor[VM]()
)

// fill sets v to a non-zero value distinct from every other value the counter
// produced. A read-only struct, reached through an unexported embed, is filled
// through its exported fields, and a read-only pointer through its target.
func fill(v reflect.Value, n *int) {
	*n++
	if !v.CanSet() {
		switch {
		case v.Kind() == reflect.Struct:
			for i := range v.NumField() {
				fill(v.Field(i), n)
			}
		case v.Kind() == reflect.Pointer && !v.IsNil():
			fill(v.Elem(), n)
		}
		return
	}
	switch v.Type() {
	case rawMessageType:
		v.SetBytes([]byte(strconv.Itoa(*n)))
		return
	case timeType:
		// UTC, so the value decodes back DeepEqual.
		v.Set(reflect.ValueOf(time.Unix(int64(*n), 0).UTC()))
		return
	}
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(int64(*n))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		v.SetUint(uint64(*n))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(float64(*n) + 0.5)
	case reflect.String:
		v.SetString("s" + strconv.Itoa(*n))
	case reflect.Pointer:
		p := reflect.New(v.Type().Elem())
		fill(p.Elem(), n)
		v.Set(p)
	case reflect.Slice:
		s := reflect.MakeSlice(v.Type(), 1, 1)
		fill(s.Index(0), n)
		v.Set(s)
	case reflect.Array:
		for i := range v.Len() {
			fill(v.Index(i), n)
		}
	case reflect.Map:
		m := reflect.MakeMap(v.Type())
		k, e := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		fill(k, n)
		fill(e, n)
		m.SetMapIndex(k, e)
		v.Set(m)
	case reflect.Struct:
		for i := range v.NumField() {
			fill(v.Field(i), n)
		}
	case reflect.Interface:
		switch {
		case vmType.Implements(v.Type()):
			v.Set(reflect.ValueOf(VM{N: *n}))
		case v.Type().NumMethod() == 0:
			v.Set(reflect.ValueOf("s" + strconv.Itoa(*n)))
		}
	}
}

// equal compares two values with reflect.DeepEqual, descending into a struct
// or a pointer that is read-only because an unexported embed reaches it.
func equal(a, b reflect.Value) bool {
	if a.CanInterface() && b.CanInterface() {
		return reflect.DeepEqual(a.Interface(), b.Interface())
	}
	if a.Type() != b.Type() {
		return false
	}
	if a.Kind() == reflect.Pointer {
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return equal(a.Elem(), b.Elem())
	}
	if a.Kind() != reflect.Struct {
		return false
	}
	for i := range a.NumField() {
		if a.Type().Field(i).IsExported() && !equal(a.Field(i), b.Field(i)) {
			return false
		}
	}
	return true
}

func populated(t *testing.T, s shape, sub subject) reflect.Value {
	t.Helper()
	p := reflect.ValueOf(s.mk())
	n := 0
	for _, f := range sub.fields {
		fill(at(t, p, f.Index, true), &n)
	}
	return p
}

// zero has every field at its zero value but every embedded pointer on a field
// path allocated, so the options alone decide which keys are written.
func zero(t *testing.T, s shape, sub subject) reflect.Value {
	t.Helper()
	p := reflect.ValueOf(s.mk())
	for _, f := range sub.fields {
		at(t, p, f.Index, true)
	}
	return p
}

type member struct {
	key string
	raw json.RawMessage
}

func members(t *testing.T, b []byte) []member {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(b))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		t.Fatalf("not an object: %s", b)
	}
	var out []member
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatalf("reading a key of %s: %v", b, err)
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			t.Fatalf("reading a value of %s: %v", b, err)
		}
		out = append(out, member{tok.(string), raw})
	}
	return out
}

func keysOf(ms []member) []string {
	keys := make([]string, len(ms))
	for i, m := range ms {
		keys[i] = m.key
	}
	return keys
}

func marshal(t *testing.T, v reflect.Value) []byte {
	t.Helper()
	b, err := json.Marshal(v.Elem().Interface())
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return b
}

func tagOptions(f Field) string {
	_, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
	return opts
}

func hasOption(f Field, opt string) bool {
	return slices.Contains(strings.Split(tagOptions(f), ","), opt)
}

// plainScalar reports whether the string option can only show as a quoted
// value: a bool or number kind, behind at most one pointer of either kind,
// with no codec method that writes it another way.
func plainScalar(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
	default:
		return false
	}
	c := CodecOf(t)
	return c.MarshalJSON == NoMethod && c.MarshalText == NoMethod && c.AppendText == NoMethod && c.MarshalJSONTo == NoMethod
}

// omits reports whether json.Marshal leaves out v under exactly the omit
// options Fields reports for f. encoding/json answers, so an IsZero method or
// a type that is always empty counts as it counts them.
func omits(t *testing.T, f Field, v reflect.Value) bool {
	t.Helper()
	if !f.OmitEmpty && !f.OmitZero {
		return false
	}
	if !v.CanInterface() {
		t.Fatalf("%s: a read-only value cannot be copied to ask json.Marshal about its omit options", f.Name)
	}
	_, ok := writeAlone(t, f.Type, omitTag(f), v, false)
	return !ok
}

// omitTag is a json tag naming the field v with exactly the omit options
// Fields reports for f.
func omitTag(f Field) string {
	tag := "v"
	if f.OmitEmpty {
		tag += ",omitempty"
	}
	if f.OmitZero {
		tag += ",omitzero"
	}
	return tag
}

// writeAlone marshals a struct whose one field V has type ft, json tag tag and
// value v, through a pointer when addressable is set, and returns the member
// written for V, if any.
func writeAlone(t *testing.T, ft reflect.Type, tag string, v reflect.Value, addressable bool) (member, bool) {
	t.Helper()
	st := reflect.StructOf([]reflect.StructField{{Name: "V", Type: ft, Tag: reflect.StructTag("json:" + strconv.Quote(tag))}})
	p := reflect.New(st)
	p.Elem().Field(0).Set(v)
	carrier := p.Elem().Interface()
	if addressable {
		carrier = p.Interface()
	}
	b, err := json.Marshal(carrier)
	if err != nil {
		t.Fatalf("json.Marshal of a %v tagged %q: %v", ft, tag, err)
	}
	switch ms := members(t, b); len(ms) {
	case 0:
		return member{}, false
	case 1:
		return ms[0], true
	default:
		t.Fatalf("json.Marshal of a %v tagged %q writes %s", ft, tag, b)
	}
	return member{}, false
}

// written returns the fields json.Marshal writes for the value p points to, in
// order: those whose value their reported omit options keep.
func written(t *testing.T, p reflect.Value, sub subject) []Field {
	t.Helper()
	var out []Field
	for _, f := range sub.fields {
		if !omits(t, f, at(t, p, f.Index, false)) {
			out = append(out, f)
		}
	}
	return out
}

func namesOf(fs []Field) []string {
	names := make([]string, len(fs))
	for i, f := range fs {
		names[i] = f.Name
	}
	return names
}

// checkKeysAndOrder compares the names, order and options Fields reports for a
// shape with json.Marshal of a populated and of a zero value.
func checkKeysAndOrder(t *testing.T, s shape) {
	t.Helper()
	sub := subjectOf(t, s)
	for _, f := range sub.fields {
		sf := sub.outer.FieldByIndex(f.Index)
		if f.Type != sf.Type || f.Tag != sf.Tag {
			t.Errorf("%s: Type %v, Tag %q; the field at %v has %v, %q", f.Name, f.Type, f.Tag, f.Index, sf.Type, sf.Tag)
		}
	}

	p := populated(t, s, sub)
	b := marshal(t, p)
	ms := members(t, b)
	fs := written(t, p, sub)
	if got, want := keysOf(ms), namesOf(fs); !slices.Equal(got, want) {
		t.Fatalf("json.Marshal writes keys %q (%s), Fields reports %q", got, b, want)
	}
	for i, f := range fs {
		raw := ms[i].raw
		switch {
		case f.AsString:
			plainBytes, err := json.Marshal(at(t, p, f.Index, false).Interface())
			var inner string
			if err != nil || json.Unmarshal(raw, &inner) != nil || inner != string(plainBytes) {
				t.Errorf("%s: AsString, but json.Marshal writes %s, not %s quoted", f.Name, raw, plainBytes)
			}
		case raw[0] == '"' && hasOption(f, "string") && plainScalar(f.Type):
			t.Errorf("%s: not AsString, but json.Marshal writes %s", f.Name, raw)
		}
	}

	z := zero(t, s, sub)
	b = marshal(t, z)
	if got, want := keysOf(members(t, b)), namesOf(written(t, z, sub)); !slices.Equal(got, want) {
		t.Fatalf("zero value: json.Marshal writes keys %q (%s), Fields' options keep %q", got, b, want)
	}
}

func TestFieldsKeysAndOrder(t *testing.T) {
	for _, s := range shapes {
		t.Run(s.name, func(t *testing.T) { checkKeysAndOrder(t, s) })
	}
}

// survives reports whether the field's own bytes decode back to want, under
// the field's json options. A field whose codec cannot read what it writes
// fails this, and the round trip has nothing to compare for it.
func survives(f Field, raw json.RawMessage, want reflect.Value) bool {
	tag := `json:"v`
	if opts := tagOptions(f); opts != "" {
		tag += "," + opts
	}
	st := reflect.StructOf([]reflect.StructField{{Name: "V", Type: f.Type, Tag: reflect.StructTag(tag + `"`)}})
	d := reflect.New(st)
	in := append(append([]byte(`{"v":`), raw...), '}')
	return json.Unmarshal(in, d.Interface()) == nil && equal(d.Elem().Field(0), want)
}

// writeOnly reports whether encoding/json cannot read back what it writes for
// t: an interface, which it cannot allocate, or a codec that writes without
// the matching read method.
func writeOnly(t reflect.Type) bool {
	if t.Kind() == reflect.Interface {
		return true
	}
	c := CodecOf(t)
	return c.MarshalJSON != NoMethod && c.UnmarshalJSON == NoMethod ||
		c.MarshalText != NoMethod && c.UnmarshalText == NoMethod ||
		V2() && c.AppendText != NoMethod && c.UnmarshalText == NoMethod
}

// unexportedPointers reports whether some field path goes through an embedded
// pointer to an unexported struct, which encoding/json cannot allocate on
// decode, and whether some path ends at one, which a tag names as a field.
func unexportedPointers(sub subject) (crosses, ends bool) {
	for _, f := range sub.fields {
		typ := sub.outer
		for k, i := range f.Index {
			if typ.Kind() == reflect.Pointer {
				typ = typ.Elem()
			}
			sf := typ.Field(i)
			if sf.Anonymous && !sf.IsExported() && sf.Type.Kind() == reflect.Pointer {
				crosses = true
				ends = ends || k == len(f.Index)-1
			}
			typ = sf.Type
		}
	}
	return crosses, ends
}

// decodePanics is json.Unmarshal with a panic reported apart from an error:
// encoding/json panics on a nil embedded pointer to an unexported struct that
// a tag names as a field, because reflect cannot set it.
func decodePanics(b []byte, v any) (err error, panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			err, panicked = fmt.Errorf("%v", r), true
		}
	}()
	return json.Unmarshal(b, v), false
}

// checkRoundTrip writes a populated value of a shape, reads it back into a
// fresh one and compares every field Fields reports through its Index.
func checkRoundTrip(t *testing.T, s shape) {
	t.Helper()
	sub := subjectOf(t, s)
	p := populated(t, s, sub)
	ms := members(t, marshal(t, p))
	fs := written(t, p, sub)
	if got, want := keysOf(ms), namesOf(fs); !slices.Equal(got, want) {
		t.Fatalf("json.Marshal writes keys %q, Fields reports %q", got, want)
	}

	kept := map[string]bool{}
	var in bytes.Buffer
	in.WriteByte('{')
	for i, f := range fs {
		if !survives(f, ms[i].raw, at(t, p, f.Index, false)) {
			if !writeOnly(f.Type) {
				t.Errorf("%s: %s does not decode back to the value at %v", f.Name, ms[i].raw, f.Index)
			}
			t.Logf("%s: %s does not decode back on its own; left out", f.Name, ms[i].raw)
			continue
		}
		if in.Len() > 1 {
			in.WriteByte(',')
		}
		key, _ := json.Marshal(ms[i].key)
		in.Write(key)
		in.WriteByte(':')
		in.Write(ms[i].raw)
		kept[f.Name] = true
	}
	in.WriteByte('}')

	fresh := reflect.ValueOf(s.mk())
	dec := json.NewDecoder(bytes.NewReader(in.Bytes()))
	dec.DisallowUnknownFields()
	if err := dec.Decode(fresh.Interface()); err != nil {
		t.Fatalf("decoding %s: %v", in.Bytes(), err)
	}
	for _, f := range fs {
		if kept[f.Name] && !equal(at(t, fresh, f.Index, false), at(t, p, f.Index, false)) {
			t.Errorf("%s at %v does not survive the round trip through %s", f.Name, f.Index, in.Bytes())
		}
	}

	err, panicked := decodePanics(in.Bytes(), reflect.New(sub.outer).Interface())
	crosses, ends := unexportedPointers(sub)
	if panicked && !ends {
		t.Errorf("decoding into a zero value panics: %v", err)
	}
	if (err != nil) != crosses {
		t.Errorf("decoding into a zero value: err = %v, but a field path crosses a nil unexported embedded pointer: %v", err, crosses)
	}
}

func TestFieldsRoundTrip(t *testing.T) {
	for _, s := range shapes {
		t.Run(s.name, func(t *testing.T) { checkRoundTrip(t, s) })
	}
}

func TestFieldsNonStruct(t *testing.T) {
	if got := Fields(reflect.TypeFor[int]()); got != nil {
		t.Errorf("Fields(int) = %v, want nil", got)
	}
	if got := Fields(reflect.TypeFor[*StrList]()); got != nil {
		t.Errorf("Fields(*StrList) = %v, want nil", got)
	}
	want := Fields(reflect.TypeFor[Dom]())
	if got := Fields(reflect.TypeFor[**Dom]()); !reflect.DeepEqual(got, want) {
		t.Errorf("Fields(**Dom) = %v, want Fields(Dom) = %v", got, want)
	}
}

func TestFieldsReturnsFreshSlices(t *testing.T) {
	typ := reflect.TypeFor[EmbPtr]()
	first := Fields(typ)
	want := slices.Clone(first)
	for i := range want {
		want[i].Index = slices.Clone(want[i].Index)
	}
	if len(first) == 0 || len(first[0].Index) < 2 {
		t.Fatalf("Fields(EmbPtr) = %v, want a field behind the embedded pointer first", first)
	}
	first[0].Index[0] = 99
	first[0].Name = "changed"
	first[1] = Field{}
	_ = append(first[:1], Field{Name: "appended"})
	if got := Fields(typ); !reflect.DeepEqual(got, want) {
		t.Fatalf("after editing a returned slice, Fields = %v, want %v", got, want)
	}
}

func TestFieldsConcurrent(t *testing.T) {
	// S and Tg carry a tag name only the name probe answers; this type carries
	// options only the option probe answers.
	types := []reflect.Type{reflect.StructOf([]reflect.StructField{
		{Name: "V", Type: reflect.TypeFor[int](), Tag: `json:"v,omitempty=1,string=1"`},
	})}
	for _, s := range shapes {
		types = append(types, s.typ)
	}
	want := map[reflect.Type][]Field{}
	for _, typ := range types {
		want[typ] = Fields(typ)
	}
	// Empty caches make the goroutines race to fill them, not only read them.
	fieldsCache.Clear()
	nameCache.Clear()
	optionCache.Clear()

	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for _, typ := range types {
				if got := Fields(typ); !reflect.DeepEqual(got, want[typ]) {
					t.Errorf("Fields(%v) = %v, want %v", typ, got, want[typ])
				}
				CodecOf(typ)
			}
		})
	}
	wg.Wait()
}

// checkOptions compares the options Fields reports for a field of type ft and
// json tag tag with json.Marshal of each value, written through a pointer so
// that a pointer-receiver marshaler counts. The key is written exactly when a
// field with the reported omit options only writes it; a string option that
// takes effect quotes the bytes written without it, one ignored changes none.
func checkOptions(t *testing.T, ft reflect.Type, tag string, vals ...any) {
	t.Helper()
	fs := Fields(reflect.StructOf([]reflect.StructField{{Name: "V", Type: ft, Tag: reflect.StructTag("json:" + strconv.Quote(tag))}}))
	if len(fs) != 1 {
		t.Fatalf("%q on %v: Fields = %+v, want one field", tag, ft, fs)
	}
	f := fs[0]
	for _, v := range vals {
		rv := reflect.ValueOf(v)
		got, ok := writeAlone(t, ft, tag, rv, true)
		want, wantOK := writeAlone(t, ft, omitTag(f), rv, true)
		var quoted string
		switch {
		case ok != wantOK:
			t.Errorf("%q on %v = %#v: json.Marshal writes the key: %v; with the reported options %+v it would: %v", tag, ft, v, ok, f, wantOK)
		case !ok:
		case got.key != f.Name:
			t.Errorf("%q on %v: json.Marshal writes the key %q, Fields reports %q", tag, ft, got.key, f.Name)
		case f.AsString && string(want.raw) == "null":
			// A nil pointer is null whatever the string option says.
			if !bytes.Equal(got.raw, want.raw) {
				t.Errorf("%q on %v = %#v: json.Marshal writes %s, not null", tag, ft, v, got.raw)
			}
		case f.AsString && (json.Unmarshal(got.raw, &quoted) != nil || quoted != string(want.raw)):
			t.Errorf("%q on %v = %#v: AsString, but json.Marshal writes %s, not %s quoted", tag, ft, v, got.raw, want.raw)
		case !f.AsString && !bytes.Equal(got.raw, want.raw):
			t.Errorf("%q on %v = %#v: not AsString, but json.Marshal writes %s, not %s", tag, ft, v, got.raw, want.raw)
		}
	}
}

// PR has a pointer-receiver MarshalText, which encoding/json calls for an
// addressable value instead of applying the string option.
type PR int

func (*PR) MarshalText() ([]byte, error) { return []byte("pr"), nil }

func TestFieldsStringWithPointerMarshalText(t *testing.T) {
	ft := reflect.TypeFor[PR]()
	f := Fields(reflect.StructOf([]reflect.StructField{{Name: "V", Type: ft, Tag: `json:"v,string"`}}))[0]
	if f.AsString {
		t.Errorf("AsString on a ,string %v whose pointer has MarshalText", ft)
	}
	checkOptions(t, ft, "v,string", PR(0), PR(1))
}

// Fixtures for the embed option, which Go 1.27's default encoding/json follows
// and legacy ignores.

type EmbInner struct {
	A int `json:"a"`
	B int `json:"b"`
}
type EmbMid struct {
	M  int      `json:"m"`
	In EmbInner `json:",embed"`
}
type EmbCodec struct {
	C int `json:"c"`
}

func (EmbCodec) MarshalJSON() ([]byte, error) { return []byte(`"codec"`), nil }

type EmbKey string
type EmbTextKey string

func (EmbTextKey) MarshalText() ([]byte, error) { return []byte("t"), nil }

// Only the pointers of these key types have a codec method, which still
// keeps the v2-backed encoding/json from writing the map in place.
type EmbPtrUnmarshalKey string
type EmbPtrMarshalKey string

func (*EmbPtrUnmarshalKey) UnmarshalText([]byte) error { return nil }
func (*EmbPtrMarshalKey) MarshalText() ([]byte, error) { return []byte("t"), nil }

type EmbInnerPtr *EmbInner
type EmbDict map[string]int
type EmbMapHolder struct {
	M map[string]int `json:",embed"`
}

type EmbStruct struct {
	X  int      `json:"x"`
	In EmbInner `json:",embed"`
}

// EmbOuterWins's a sits at depth 0, the promoted a at depth 1.
type EmbOuterWins struct {
	In EmbInner `json:",embed"`
	A  string   `json:"a"`
}
type EmbNested struct {
	X   int    `json:"x"`
	Mid EmbMid `json:",embed"`
}
type EmbPtrStruct struct {
	X  int       `json:"x"`
	In *EmbInner `json:",embed"`
}
type EmbCodecField struct {
	X  int      `json:"x"`
	In EmbCodec `json:",embed"`
}

// EmbMap declares its map before y; the v2-backed encoding/json writes the
// map's entries after every named field.
type EmbMap struct {
	X int            `json:"x"`
	M map[string]int `json:",embed"`
	Y int            `json:"y"`
}
type EmbMapKey struct {
	X int            `json:"x"`
	M map[EmbKey]int `json:",embed"`
}
type EmbMapAny struct {
	X int            `json:"x"`
	M map[string]any `json:",embed"`
}
type EmbMapRaw struct {
	X int                        `json:"x"`
	M map[string]json.RawMessage `json:",embed"`
}
type EmbMapPtr struct {
	X int             `json:"x"`
	M *map[string]int `json:",embed"`
}
type EmbRaw struct {
	X int             `json:"x"`
	R json.RawMessage `json:",embed"`
}
type EmbRawPtr struct {
	X int              `json:"x"`
	R *json.RawMessage `json:",embed"`
}
type EmbAnonMap struct {
	EmbDict `json:",embed"`
	X       int `json:"x"`
}

// EmbJunk's option carries trailing junk, which the v2-backed encoding/json
// reads as embed, as it reads omitempty=1 as omitempty.
type EmbJunk struct {
	X int            `json:"x"`
	M map[string]int `json:",embed=1"` //nolint:staticcheck // fixture: an option with trailing junk
}

// EmbBadName's tag names are ones the v2-backed encoding/json does not read,
// so its fields are as unnamed as with an empty name.
type EmbBadName struct {
	X  int            `json:"x"`
	In EmbInner       `json:"'n',embed"` //nolint:staticcheck // fixture: a single-quoted name
	M  map[string]int `json:"\\,embed"`  //nolint:staticcheck // fixture: a name outside the legacy grammar
}

// EmbCodecMap's MarshalJSON is not used under the embed option.
type EmbCodecMap map[string]int

func (EmbCodecMap) MarshalJSON() ([]byte, error) { return []byte(`"codec"`), nil }

type EmbMapCodec struct {
	X int         `json:"x"`
	M EmbCodecMap `json:",embed"`
}
type EmbTwoMaps struct {
	A map[string]int `json:",embed"`
	B map[string]int `json:",embed"`
}
type EmbDepth struct {
	EmbMapHolder
	N map[string]int `json:",embed"`
	X int            `json:"x"`
}

// EmbTwice reaches EmbMapHolder's map twice at one depth, a tie like any name's.
type EmbTwice struct {
	A EmbMapHolder `json:",embed"`
	B EmbMapHolder `json:",embed"`
	X int          `json:"x"`
}

// EmbIgnored holds the forms whose embed option the v2-backed encoding/json
// ignores too: each is an ordinary field.
type EmbIgnored struct {
	In EmbInner                   `json:"in,embed"`
	D  map[string]int             `json:"-,embed"` //nolint:staticcheck // fixture: the key "-"
	L  []int                      `json:",embed"`
	A  any                        `json:",embed"`
	MI map[int]string             `json:",embed"`
	MK map[EmbTextKey]int         `json:",embed"`
	P  EmbInnerPtr                `json:",embed"`
	PU map[EmbPtrUnmarshalKey]int `json:",embed"`
	PM map[EmbPtrMarshalKey]int   `json:",embed"`
}

// embUnexported is struct{ u EmbInner `json:",embed"`; X int `json:"x"` }, built
// at run time because go vet refuses a json tag on an unexported field.
var embUnexported = reflect.StructOf([]reflect.StructField{
	{Name: "u", PkgPath: "github.com/qrotux/wireleaf/jsonshape", Type: reflect.TypeFor[EmbInner](), Tag: `json:",embed"`},
	{Name: "X", Type: reflect.TypeFor[int](), Tag: `json:"x"`},
})

// reach follows index from the struct v points to and reports false at a nil
// pointer on the way, where encoding/json writes nothing.
func reach(v reflect.Value, index []int) (reflect.Value, bool) {
	v = v.Elem()
	for _, i := range index {
		if v.Kind() == reflect.Pointer {
			if v.IsNil() {
				return reflect.Value{}, false
			}
			v = v.Elem()
		}
		v = v.Field(i)
	}
	return v, true
}

// embeddedKeys returns the member names an Embed field's value holds: a map's
// keys, sorted as encoding/json writes them, or a json.RawMessage's keys.
func embeddedKeys(t *testing.T, v reflect.Value) []string {
	t.Helper()
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.Type() == rawMessageType {
		if v.Len() == 0 {
			return nil
		}
		return keysOf(members(t, v.Bytes()))
	}
	var keys []string
	for _, k := range v.MapKeys() {
		keys = append(keys, k.String())
	}
	slices.Sort(keys)
	return keys
}

// checkEmbed compares Fields for the struct p points to with json.Marshal of
// it: the named fields' keys in order, then the members of the one Embed
// field, if any. wantEmbed says whether the v2-backed encoding/json writes the
// members of some map or json.RawMessage in place.
func checkEmbed(t *testing.T, p any, wantEmbed bool) []Field {
	t.Helper()
	v := reflect.ValueOf(p)
	fs := Fields(v.Type())
	var want []string
	embeds := 0
	for i, f := range fs {
		sf := v.Type().Elem().FieldByIndex(f.Index)
		if f.Type != sf.Type || f.Tag != sf.Tag {
			t.Errorf("%q: Type %v, Tag %q; the field at %v has %v, %q", f.Name, f.Type, f.Tag, f.Index, sf.Type, sf.Tag)
		}
		fv, ok := reach(v, f.Index)
		switch {
		case !f.Embed:
			if f.Name == "" {
				t.Errorf("field at %v has no name and no Embed", f.Index)
			}
			if ok {
				want = append(want, f.Name)
			}
		case f.Name != "" || i != len(fs)-1 || f.OmitEmpty || f.OmitZero || f.AsString:
			t.Errorf("Embed field %+v: want no name, no options, last of %d", f, len(fs))
		default:
			embeds++
			if ok {
				want = append(want, embeddedKeys(t, fv)...)
			}
		}
	}
	if want := wantEmbed && V2(); (embeds == 1) != want {
		t.Errorf("%d Embed fields in %+v, want one: %v", embeds, fs, want)
	}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if got := keysOf(members(t, b)); !slices.Equal(got, want) {
		t.Errorf("json.Marshal writes keys %q (%s), Fields reports %q", got, b, want)
	}
	return fs
}

// checkCapture decodes members with and without a named field into a fresh
// value of p's type: the unknown ones land in the Embed field exactly when
// Fields reports one, and in no other map or json.RawMessage, including those
// inside struct fields, such as a deeper embedded map that loses.
func checkCapture(t *testing.T, p any) {
	t.Helper()
	typ := reflect.TypeOf(p).Elem()
	fresh := reflect.New(typ)
	if err := json.Unmarshal([]byte(`{"x":1,"k":2,"q":3}`), fresh.Interface()); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	embedAt := []int(nil)
	for _, f := range Fields(typ) {
		if f.Embed {
			embedAt = f.Index
		}
	}
	var walk func(st reflect.Type, prefix []int)
	walk = func(st reflect.Type, prefix []int) {
		for i := range st.NumField() {
			index := append(slices.Clone(prefix), i)
			ft := st.Field(i).Type
			if ft.Kind() == reflect.Struct {
				walk(ft, index)
				continue
			}
			if ft.Kind() == reflect.Pointer && ft.Name() == "" {
				ft = ft.Elem()
			}
			if ft.Kind() != reflect.Map && ft != rawMessageType {
				continue
			}
			var want []string
			if slices.Equal(index, embedAt) {
				want = []string{"k", "q"}
			}
			fv, _ := reach(fresh, index)
			if got := embeddedKeys(t, fv); !slices.Equal(got, want) {
				t.Errorf("the field at %v holds %q after decoding, want %q", index, got, want)
			}
		}
	}
	walk(typ, nil)
}

func TestFieldsEmbedOption(t *testing.T) {
	one := map[string]int{"k": 1}
	raw := json.RawMessage(`{"k":1}`)
	written := []struct {
		name      string
		p         any
		wantEmbed bool
		capture   bool
	}{
		{"struct", &EmbStruct{1, EmbInner{2, 3}}, false, false},
		{"outer wins", &EmbOuterWins{EmbInner{1, 2}, "s"}, false, false},
		{"nested", &EmbNested{1, EmbMid{2, EmbInner{3, 4}}}, false, false},
		{"pointer set", &EmbPtrStruct{1, &EmbInner{2, 3}}, false, false},
		{"pointer nil", &EmbPtrStruct{X: 1}, false, false},
		{"codec", &EmbCodecField{1, EmbCodec{2}}, false, false},
		{"map", &EmbMap{1, one, 2}, true, true},
		{"named key", &EmbMapKey{1, map[EmbKey]int{"k": 1}}, true, true},
		{"any values", &EmbMapAny{1, map[string]any{"k": "s"}}, true, true},
		{"raw values", &EmbMapRaw{1, map[string]json.RawMessage{"k": raw}}, true, true},
		{"map pointer", &EmbMapPtr{1, &one}, true, true},
		{"map pointer nil", &EmbMapPtr{X: 1}, true, true},
		{"raw", &EmbRaw{1, raw}, true, true},
		{"raw pointer", &EmbRawPtr{1, &raw}, true, true},
		{"anonymous map", &EmbAnonMap{EmbDict{"k": 1}, 2}, true, true},
		{"junk option", &EmbJunk{1, one}, true, true},
		{"unread names", &EmbBadName{1, EmbInner{2, 3}, one}, true, true},
		{"codec map", &EmbMapCodec{1, EmbCodecMap{"k": 1}}, true, true},
		{"two maps", &EmbTwoMaps{one, map[string]int{"q": 2}}, false, true},
		{"map reached twice", &EmbTwice{EmbMapHolder{one}, EmbMapHolder{map[string]int{"q": 2}}, 3}, false, true},
		{"depth", &EmbDepth{EmbMapHolder{one}, map[string]int{"q": 2}, 3}, true, true},
		{"ignored", &EmbIgnored{
			EmbInner{1, 2}, one, []int{1}, "s", map[int]string{1: "s"}, map[EmbTextKey]int{"k": 1}, &EmbInner{3, 4},
			map[EmbPtrUnmarshalKey]int{"k": 1}, map[EmbPtrMarshalKey]int{"k": 1},
		}, false, true},
	}
	for _, c := range written {
		t.Run(c.name, func(t *testing.T) {
			fs := checkEmbed(t, c.p, c.wantEmbed)
			if c.capture {
				checkCapture(t, c.p)
			}
			switch c.name {
			case "two maps":
				if b, _ := json.Marshal(c.p); V2() && string(b) != "{}" {
					t.Errorf("json.Marshal = %s, want {}", b)
				}
			case "depth":
				if last := fs[len(fs)-1]; V2() && (!last.Embed || !slices.Equal(last.Index, []int{1})) {
					t.Errorf("last field %+v, want the depth-0 map at [1] as Embed", last)
				}
			case "ignored":
				if got, want := namesOf(fs), []string{"in", "-", "L", "A", "MI", "MK", "P", "PU", "PM"}; !slices.Equal(got, want) {
					t.Errorf("Fields names %q, want %q", got, want)
				}
			}
		})
	}

	t.Run("unexported", func(t *testing.T) {
		p := reflect.New(embUnexported)
		p.Elem().Field(1).SetInt(1)
		fs := checkEmbed(t, p.Interface(), false)
		if got := namesOf(fs); !slices.Equal(got, []string{"x"}) {
			t.Errorf("Fields names %q, want [x]", got)
		}
	})

	// An embed option the field's type cannot take still clears the field's
	// other options on the v2-backed encoding/json.
	t.Run("options", func(t *testing.T) {
		checkOptions(t, reflect.TypeFor[[]int](), ",embed,omitempty", []int(nil), []int{1})
		checkOptions(t, reflect.TypeFor[int](), ",embed,string", 0, 5)
		checkOptions(t, reflect.TypeFor[int](), ",omitzero,embed", 0, 5)
		checkOptions(t, reflect.TypeFor[[]int](), ",embed=1,omitempty", []int(nil), []int{1})
	})

	// Spellings the option probe must not read as embed: each leaves an
	// ordinary field under its Go name.
	t.Run("not embed", func(t *testing.T) {
		for _, tag := range []string{", embed", ",Embed", ",'embed'"} {
			checkOptions(t, reflect.TypeFor[map[string]int](), tag, map[string]int{"k": 1})
			checkOptions(t, reflect.TypeFor[EmbInner](), tag, EmbInner{1, 2})
		}
	})
}
