package corpus

import (
	"encoding/json"
	"io"
	"math/big"
	"reflect"
	"strings"
)

var addedCases = []Case{
	{Name: "ERaw", Group: "embcodec", T: reflect.TypeFor[ERaw](), Samples: []any{ERaw{json.RawMessage(`[1]`)}, ERaw{}}},
	{Name: "EAL", Group: "embcodec", T: reflect.TypeFor[EAL](), Samples: []any{EAL{CodecList{"a"}}, EAL{}}, Never: []string{`{"CodecList":["a"]}`, `[1]`}},
	{Name: "EMJ", Group: "embcodec", T: reflect.TypeFor[EMJ](), Samples: []any{EMJ{CodecM{"a"}, 1}}, Never: []string{`{"CodecM":["a"],"a":1}`, `["a"]`}},
	{Name: "SymEmb", Group: "embcodec", T: reflect.TypeFor[SymEmb](), Samples: []any{SymEmb{CodecSym{"a"}}, SymEmb{}}, Never: []string{`{"CodecSym":["a"]}`, `[1]`}},
	{Name: "UEmb", Group: "embcodec", T: reflect.TypeFor[UEmb](), Samples: []any{UEmb{codecLow{"a"}}}, Never: []string{`["a"]`}},
	{Name: "MOEmb", Group: "embcodec", T: reflect.TypeFor[MOEmb](), Samples: []any{MOEmb{MOnly{"a"}}}, Never: []string{`{"MOnly":["a"]}`, `["a"]`}},
	{Name: "OMEmb", Group: "embcodec", T: reflect.TypeFor[OMEmb](), Samples: []any{OMEmb{CodecOneOrMany{"a"}}, OMEmb{}}, Never: []string{`[]`, `{"CodecOneOrMany":"a"}`}},
	{Name: "PAEmb", Group: "embcodec", T: reflect.TypeFor[PAEmb](), Samples: []any{PAEmb{&CodecList{"a"}}}, Never: []string{`{"CodecList":["a"]}`, `[1]`}},
	{Name: "NestA", Group: "embcodec", T: reflect.TypeFor[NestA](), Samples: []any{NestA{codInner{CodecList{"a"}}, 1}}, Never: []string{`{"CodecList":["a"],"b":1}`, `[1]`}},
	{Name: "OwnM", Group: "embcodec", T: reflect.TypeFor[OwnM](), Samples: []any{OwnM{"k", 1}}, Never: []string{`{"CodecKind":"k","a":1}`}, Marshalers: []reflect.Type{reflect.TypeFor[OwnM]()}},
	{Name: "AliasU", Group: "embcodec", T: reflect.TypeFor[AliasU](), Samples: []any{AliasU{"k", 1}}, Never: []string{`[]`, `{"CodecKind":1,"a":1}`}},
	{Name: "MoneyEmb", Group: "embcodec", T: reflect.TypeFor[MoneyEmb](), Samples: []any{MoneyEmb{1, "n"}}, Never: []string{`{"CodecMoney":1,"note":"n"}`}},
	{Name: "IfaceEmb", Group: "embcodec", T: reflect.TypeFor[IfaceEmb](), Samples: []any{IfaceEmb{CodecList{"a"}}}},
	{Name: "SE", Group: "embcodec", T: reflect.TypeFor[SE](), Samples: []any{SE{CodecList: CodecList{"a"}}, SE{}}, Never: []string{`{"CodecList":["a"]}`, `[1]`}},
	{Name: "OwnS", Group: "embcodec", T: reflect.TypeFor[OwnS](), Samples: []any{OwnS{codLeaf{1}, 2}}, Never: []string{`{"x":1,"a":2}`}, Marshalers: []reflect.Type{reflect.TypeFor[OwnS]()}},

	{Name: "hk-R1", Group: "hook", T: reflect.TypeFor[HkR1](), Samples: []any{HkR1{[]*XS{{}, nil}}}, Never: []string{`[]`, `{"v":[{"A":0}]}`}},
	{Name: "hk-R2", Group: "hook", T: reflect.TypeFor[HkR2](), Samples: []any{HkR2{[]**XS{pp(XS{}), new(*XS), nil}}}, Never: []string{`[]`, `{"v":[{"A":0}]}`}},
	{Name: "hk-R2P", Group: "hook", T: reflect.TypeFor[HkR2P](), Samples: []any{HkR2P{pp(XS{})}, HkR2P{}}, Never: []string{`[]`, `{"v":{"A":0}}`}},
	{Name: "hk-O1", Group: "hook", T: reflect.TypeFor[HkO1](), Samples: []any{HkO1{&OneS{}}, HkO1{}}, Never: []string{`[]`, `{"v":{"A":0}}`}, Marshalers: []reflect.Type{reflect.TypeFor[OneS]()}},
	{Name: "hk-O2", Group: "hook", T: reflect.TypeFor[HkO2](), Samples: []any{HkO2{pp(OneS{})}, HkO2{}}, Never: []string{`[]`, `{"v":{"A":0}}`}, Marshalers: []reflect.Type{reflect.TypeFor[OneS]()}},
	{Name: "hk-N1", Group: "hook", T: reflect.TypeFor[HkN1](), Samples: []any{HkN1{}, HkN1{ptr(EnumS("a"))}}, Never: []string{`[]`, `{"v":1}`}},
	{Name: "hk-N2", Group: "hook", T: reflect.TypeFor[HkN2](), Samples: []any{HkN2{}, HkN2{pp(EnumS("a"))}}, Never: []string{`[]`, `{"v":1}`}},
	{Name: "hk-D1", Group: "hook", T: reflect.TypeFor[HkD1](), Samples: []any{HkD1{}, HkD1{ptr(DescS("d"))}}, Never: []string{`[]`, `{"v":1}`}},
	{Name: "hk-D2", Group: "hook", T: reflect.TypeFor[HkD2](), Samples: []any{HkD2{}, HkD2{pp(DescS("d"))}}, Never: []string{`[]`, `{"v":1}`}},
	{Name: "hk-NE1", Group: "hook", T: reflect.TypeFor[HkNE1](), Samples: []any{HkNE1{}, HkNE1{ptr(NE("a"))}}, Never: []string{`[]`, `{"v":1}`}},
	{Name: "hk-NE2", Group: "hook", T: reflect.TypeFor[HkNE2](), Samples: []any{HkNE2{}, HkNE2{pp(NE("a"))}}, Never: []string{`[]`, `{"v":1}`}},
	{Name: "hk-T1", Group: "hook", T: reflect.TypeFor[HkT1](), Samples: []any{HkT1{}, HkT1{ptr(TS("t"))}}, Never: []string{`[]`, `{"v":1}`}},
	{Name: "hk-T2", Group: "hook", T: reflect.TypeFor[HkT2](), Samples: []any{HkT2{}, HkT2{pp(TS("t"))}}, Never: []string{`[]`, `{"v":1}`}},
	{Name: "hk-Any1", Group: "hook", T: reflect.TypeFor[HkAny1](), Samples: []any{HkAny1{}, HkAny1{&AnyS{}}}, Never: []string{`[]`, `{"v":{"A":"x"}}`}, Marshalers: []reflect.Type{reflect.TypeFor[AnyS]()}},
	{Name: "hk-Any2", Group: "hook", T: reflect.TypeFor[HkAny2](), Samples: []any{HkAny2{}, HkAny2{pp(AnyS{})}}, Never: []string{`[]`, `{"v":{"A":"x"}}`}, Marshalers: []reflect.Type{reflect.TypeFor[AnyS]()}},
	{Name: "hk-All1", Group: "hook", T: reflect.TypeFor[HkAll1](), Samples: []any{HkAll1{}, HkAll1{&AllS{}}}, Never: []string{`[]`, `{"v":{"A":1,"b":2}}`}, Marshalers: []reflect.Type{reflect.TypeFor[AllS]()}},
	{Name: "hk-All2", Group: "hook", T: reflect.TypeFor[HkAll2](), Samples: []any{HkAll2{}, HkAll2{pp(AllS{})}}, Never: []string{`[]`, `{"v":{"A":1,"b":2}}`}, Marshalers: []reflect.Type{reflect.TypeFor[AllS]()}},
	{Name: "hk-Not1", Group: "hook", T: reflect.TypeFor[HkNot1](), Samples: []any{HkNot1{}, HkNot1{&NotS{}}}, Never: []string{`[]`, `{"v":{"a":"x"}}`}},
	{Name: "hk-Not2", Group: "hook", T: reflect.TypeFor[HkNot2](), Samples: []any{HkNot2{}, HkNot2{pp(NotS{})}}, Never: []string{`[]`, `{"v":{"a":"x"}}`}},
	{Name: "IfaceMethods", Group: "hook", T: reflect.TypeFor[IfaceMethods](), Samples: []any{IfaceMethods{}, IfaceMethods{XS{}, EnumS("a"), DescS("d")}}, Never: []string{`[]`, `{"r":null,"e":null}`}},
	{Name: "InlineEnum", Group: "hook", T: reflect.TypeFor[InlineEnum](), Samples: []any{InlineEnum{"a", []IEnum{"b"}, map[string]IEnum{"k": "a"}}, InlineEnum{F: "b"}}, Never: []string{`[]`, `{"f":1,"s":["b"],"m":{"k":"a"}}`}},
	{Name: "RefDesc", Group: "hook", T: reflect.TypeFor[RefDescHolder](), Samples: []any{RefDescHolder{RefDesc{1}, Leaf{2}}}, Never: []string{`[]`, `{"r":{"a":"x"},"l":{"a":2}}`}},
	{Name: "RefDescRoot", Group: "hook", T: reflect.TypeFor[RefDesc](), Samples: []any{RefDesc{1}}, Never: []string{`[]`, `{"a":"x"}`}, Roots: []reflect.Type{reflect.TypeFor[RefDesc](), reflect.TypeFor[Leaf]()}},

	{Name: "InlineCycle", Group: "cycle", T: reflect.TypeFor[InlineCycle](), Samples: []any{InlineCycle{map[string]CycNode{"a": {map[string]CycNode{"b": {Kids: map[string]CycNode{}}}}}}}, Never: []string{`[]`, `{"M":{"a":"node"}}`}},
	{Name: "Wrap", Group: "cycle", T: reflect.TypeFor[Wrap](), Samples: []any{Wrap{map[string]WrapNode{"a": {W: Wrap{M: map[string]WrapNode{}}}}}}, Never: []string{`[]`, `{"M":{"a":"node"}}`}, Roots: []reflect.Type{reflect.TypeFor[WrapNode](), reflect.TypeFor[Wrap]()}, Marshalers: []reflect.Type{reflect.TypeFor[WrapNode]()}},
	{Name: "TemplateCycle", Group: "cycle", T: reflect.TypeFor[TemplateCycle](), Samples: []any{TemplateCycle{}, TemplateCycle{N: TCNode{V: 1, Next: &TCNode{}}}}, Never: []string{`[]`, `{"a":{},"n":{"next":1,"v":null}}`}},

	{Name: "VTField", Group: "text", T: reflect.TypeFor[VTField](), Samples: []any{VTField{}}, Never: []string{`[]`, `{"v":{"N":0}}`}},
	{Name: "VTRoot", Group: "text", T: reflect.TypeFor[VT](), Samples: []any{VT{}}, Never: []string{`{"N":0}`}},
	{Name: "PTField", Group: "text", T: reflect.TypeFor[PTField](), Samples: []any{&PTField{PT{1}}}, Never: []string{`[]`, `{"f":1}`}, Marshalers: []reflect.Type{reflect.TypeFor[PT]()}},
	{Name: "PTElem", Group: "text", T: reflect.TypeFor[PTElem](), Samples: []any{PTElem{[]PT{{1}}}}, Never: []string{`[]`, `{"s":[{"N":1}]}`}},
	{Name: "PTMapValue", Group: "text", T: reflect.TypeFor[PTMapValue](), Samples: []any{PTMapValue{map[string]PT{"k": {1}}}}, Never: []string{`[]`, `{"m":{"k":"pt"}}`}},
	{Name: "ArrPT", Group: "text", T: reflect.TypeFor[ArrPT](), Samples: []any{&ArrPT{}}, Never: []string{`[]`, `{"a":1}`}, Marshalers: []reflect.Type{reflect.TypeFor[PT]()}},
	{Name: "PTRoot", Group: "text", T: reflect.TypeFor[PT](), Samples: []any{PT{1}}, Never: []string{`[]`, `{"N":"x"}`}, Marshalers: []reflect.Type{reflect.TypeFor[PT]()}},
	{Name: "PTUField", Group: "text", T: reflect.TypeFor[PTUField](), Samples: []any{&PTUField{PTU{1}}}, Never: []string{`[]`, `{"f":1}`}, Marshalers: []reflect.Type{reflect.TypeFor[PTU]()}},
	{Name: "PTUMapValue", Group: "text", T: reflect.TypeFor[PTUMapValue](), Samples: []any{PTUMapValue{map[string]PTU{"k": {1}}}}, Never: []string{`[]`, `{"m":{"k":"ptu"}}`}, Marshalers: []reflect.Type{reflect.TypeFor[PTU]()}},
	{Name: "MixedField", Group: "text", T: reflect.TypeFor[MixedField](), Samples: []any{MixedField{Mixed{1}}}, Never: []string{`[]`, `{"f":{"N":1}}`}, Marshalers: []reflect.Type{reflect.TypeFor[Mixed]()}},
	{Name: "MixedMapValue", Group: "text", T: reflect.TypeFor[MixedMapValue](), Samples: []any{MixedMapValue{map[string]Mixed{"k": {1}}}}, Never: []string{`[]`, `{"m":{"k":{"N":1}}}`}},
	{Name: "StatusEnum", Group: "text", T: reflect.TypeFor[StatusEnum](), Samples: []any{StatusEnum{0}, StatusEnum{1}}, Never: []string{`[]`, `{"s":1}`}, Marshalers: []reflect.Type{reflect.TypeFor[State]()}},
	{Name: "UnmarshalTextOnly", Group: "text", T: reflect.TypeFor[UnmarshalTextOnly](), Samples: []any{UnmarshalTextOnly{TextIn{1}}}, Never: []string{`[]`, `{"v":"x"}`}, Marshalers: []reflect.Type{reflect.TypeFor[TextIn]()}},
	{Name: "AppendOnly", Group: "text", T: reflect.TypeFor[AppendOnly](), Samples: []any{AppendOnly{Appender{1}}}, Never: []string{`[]`, `{"v":1}`}},
	{Name: "BigIntForms", Group: "text", T: reflect.TypeFor[BigIntForms](), Samples: []any{BigIntForms{S: []big.Int{*big.NewInt(1)}, P: big.NewInt(7), M: map[string]big.Int{"k": *big.NewInt(2)}}}, Never: []string{`[]`, `{"f":{},"s":[{}],"p":7,"m":{"k":{}}}`, `{"f":{},"s":[1],"p":{},"m":{"k":{}}}`, `{"f":{},"s":[1],"p":7,"m":{"k":1}}`}, Marshalers: []reflect.Type{reflect.TypeFor[big.Int]()}},

	{Name: "StringEnum", Group: "flip", T: reflect.TypeFor[StringEnum](), Samples: []any{StringEnum{1}}, Never: []string{`[]`, `{"e":1}`}},
	{Name: "NamedBytes", Group: "flip", T: reflect.TypeFor[NamedBytes](), Samples: []any{NamedBytes{[]MyByte{1, 2}, Blob{3}}}, Never: []string{`[]`, `{"b":[1],"l":"Aw=="}`}},
	{Name: "MapPtrBytes", Group: "flip", T: reflect.TypeFor[MapPtrBytes](), Samples: []any{MapPtrBytes{M: map[string]prBytes{"k": {1, 2}}}}, Never: []string{`[]`, `{"m":1}`}},
	{Name: "NumField", Group: "flip", T: reflect.TypeFor[NumField](), Samples: []any{NumField{ptr(json.Number("1.5")), []json.Number{"2"}}}, Never: []string{`[]`, `{"p":"1.5","s":[2]}`}},
	{Name: "EnumOldLevel", Group: "flip", T: reflect.TypeFor[EnumOldLevel](), Samples: []any{EnumOldLevel{1}}, Never: []string{`[]`, `{"l":1}`}},
	{Name: "EnumOldBlob", Group: "flip", T: reflect.TypeFor[EnumOldBlob](), Samples: []any{EnumOldBlob{BlobEnum{1, 2}}}, Never: []string{`[]`, `{"b":[1,2]}`}},
	{Name: "EnumOldMixedMap", Group: "flip", T: reflect.TypeFor[EnumOldMixedMap](), Samples: []any{EnumOldMixedMap{map[string]MixedInt{"k": 1}}}, Never: []string{`[]`, `{"m":{"k":1}}`}},
	{Name: "EnumColorField", Group: "flip", T: reflect.TypeFor[EnumColorField](), Samples: []any{EnumColorField{1}}, Never: []string{`[]`, `{"c":1}`, `{"c":"blue"}`}},
	{Name: "EnumStringCode", Group: "flip", T: reflect.TypeFor[EnumStringCode](), Samples: []any{EnumStringCode{1}}, Never: []string{`[]`, `{"c":"a"}`}},
	{Name: "EnumSplitTone", Group: "flip", T: reflect.TypeFor[EnumSplitTone](), Samples: []any{EnumSplitTone{1}}, Never: []string{`[]`, `{"t":1}`}},

	{Name: "Tg", Group: "tag", T: reflect.TypeFor[Tg](), Samples: []any{Tg{1, inner{2}}}, Never: []string{`[]`, `{"a":1,"in":{"x":"a"}}`}},
	{Name: "TgChan", Group: "tag", T: reflect.TypeFor[TgChan](), Never: []string{`[]`}},
	{Name: "BadTag", Group: "tag", T: reflect.TypeFor[BadTag](), Never: []string{`{"it's":1}`}},
	{Name: "BlankTags", Group: "tag", T: reflect.TypeFor[BlankTags](), Samples: []any{BlankTags{A: 1, BlankBase: BlankBase{B: 2}}}, Never: []string{`[]`, `{"a":"x","b":2}`, `{"a":1,"b":2,"x":1}`}},
	{Name: "NestedElemTag", Group: "tag", T: reflect.TypeFor[NestedElemTag](), Samples: []any{NestedElemTag{L: []pqLeaf{{T: []string{"abc"}}}, M: map[string]pqMapLeaf{"k": {N: map[string]int{"x": 1}}}}}, Never: []string{`[]`, `{"l":[{"t":[1]}],"m":{}}`, `{"l":[],"m":{"k":{"n":{"x":"a"}}}}`}},
	{Name: "AnonElemAnno", Group: "tag", T: reflect.TypeFor[AnonElemAnno](), Samples: []any{AnonElemAnno{V: []struct {
		A int `json:"a"`
	}{{A: 1}}}}, Never: []string{`[]`, `{"v":[{"a":"x"}]}`}},

	{Name: "GenericHolder", Group: "named", T: reflect.TypeFor[GenericHolder](), Samples: []any{GenericHolder{Page[Leaf]{[]Leaf{{1}}}}}, Never: []string{`[]`, `{"p":{"items":[{"a":"x"}]}}`}},
	{Name: "IfaceFields", Group: "named", T: reflect.TypeFor[IfaceFields](), Samples: []any{IfaceFields{}, IfaceFields{CodecList{"a"}, strings.NewReader("x"), 1}}, Never: []string{`[]`, `{"m":null,"r":null}`}},
	{Name: "PtrPort", Group: "named", T: reflect.TypeFor[PtrPort](), Samples: []any{PtrPort{nil, 80}, PtrPort{ptr(Port(443)), 80}}, Never: []string{`[]`, `{"p":null,"v":-1}`}},
}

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

type MOnly []string

func (MOnly) MarshalJSON() ([]byte, error) { return []byte(`"m"`), nil }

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

// ERaw takes the MarshalJSON of a non-struct embed, as do EAL, EMJ, SymEmb,
// UEmb, MOEmb, PAEmb, NestA, MoneyEmb and IfaceEmb, so encoding/json writes the
// embed's bytes, not the struct's fields. A nil PAEmb or IfaceEmb embed makes
// json.Marshal panic.
type ERaw struct{ json.RawMessage }
type EAL struct{ CodecList }
type EMJ struct {
	CodecM
	A int `json:"a"`
}
type SymEmb struct{ CodecSym }
type UEmb struct{ codecLow }
type MOEmb struct{ MOnly }
type PAEmb struct{ *CodecList }
type codInner struct{ CodecList }
type NestA struct {
	codInner
	B int `json:"b"`
}
type MoneyEmb struct {
	CodecMoney
	Note string `json:"note"`
}
type IfaceEmb struct{ json.Marshaler }

// SE writes its own CodecList, which at depth one beats the one promoted through *SE.
type SE struct {
	*SE
	CodecList
}

// OMEmb has only an unmarshal method, so encoding/json writes its field.
type OMEmb struct{ CodecOneOrMany }

// OwnM declares its codec on the struct itself, next to a codec-less embed, as
// do AliasU and OwnS.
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

type OwnS struct {
	codLeaf
	A int `json:"a"`
}

func (OwnS) MarshalJSON() ([]byte, error) { return []byte(`"own"`), nil }

// XS writes "xs" and declares exactly that.
type XS struct{ A int }

func (XS) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"string","format":"xs"}`), nil }
func (XS) MarshalJSON() ([]byte, error)     { return []byte(`"xs"`), nil }

type HkR1 struct {
	V []*XS `json:"v"`
}
type HkR2 struct {
	V []**XS `json:"v"`
}
type HkR2P struct {
	V **XS `json:"v"`
}

// OneS writes 1 and declares oneOf string|integer.
type OneS struct{ A int }

func (OneS) JSONSchemaOneOf() []any       { return []any{"", 0} }
func (OneS) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

type HkO1 struct {
	V *OneS `json:"v"`
}
type HkO2 struct {
	V **OneS `json:"v"`
}

type EnumS string

func (EnumS) Enum() []any { return []any{"a", "b"} }

type HkN1 struct {
	V *EnumS `json:"v"`
}
type HkN2 struct {
	V **EnumS `json:"v"`
}

type DescS string

func (DescS) Description() string { return "described" }

type HkD1 struct {
	V *DescS `json:"v"`
}
type HkD2 struct {
	V **DescS `json:"v"`
}

type NE string

func (NE) NamedEnum() ([]any, []string) { return []any{"a", "b"}, []string{"A", "B"} }

type HkNE1 struct {
	V *NE `json:"v"`
}
type HkNE2 struct {
	V **NE `json:"v"`
}

type TS string

func (TS) Title() string { return "ts" }

type HkT1 struct {
	V *TS `json:"v"`
}
type HkT2 struct {
	V **TS `json:"v"`
}

// AnyS writes 1, which its declared anyOf admits.
type AnyS struct{ A int }

func (AnyS) JSONSchemaAnyOf() []any       { return []any{"", 0} }
func (AnyS) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

// AllS writes an object that satisfies both its Go fields and its declared allOf.
type AllS struct{ A int }

func (AllS) JSONSchemaAllOf() []any       { return []any{Leaf2{}} }
func (AllS) MarshalJSON() ([]byte, error) { return []byte(`{"A":1,"b":"b"}`), nil }

type Leaf2 struct {
	B string `json:"b"`
}

// NotS writes its fields: the declared not joins the object schema.
type NotS struct {
	A int `json:"a"`
}

func (NotS) JSONSchemaNot() any { return "" }

type HkAny1 struct {
	V *AnyS `json:"v"`
}
type HkAny2 struct {
	V **AnyS `json:"v"`
}
type HkAll1 struct {
	V *AllS `json:"v"`
}
type HkAll2 struct {
	V **AllS `json:"v"`
}
type HkNot1 struct {
	V *NotS `json:"v"`
}
type HkNot2 struct {
	V **NotS `json:"v"`
}

// RawIface carries a schema method, but a nil interface value has no receiver.
type RawIface interface{ JSONSchemaBytes() ([]byte, error) }

type IfaceMethods struct {
	R RawIface                          `json:"r"`
	E interface{ Enum() []any }         `json:"e"`
	D interface{ Description() string } `json:"d"`
}

// IEnum has a trivially inlined declaration, so its enum belongs at every reach.
type IEnum string

func (IEnum) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"string","description":"e"}`), nil
}
func (IEnum) Enum() []any { return []any{"a", "b"} }

type InlineEnum struct {
	F IEnum            `json:"f"`
	S []IEnum          `json:"s"`
	M map[string]IEnum `json:"m"`
}

// RefDesc writes what Leaf writes and declares a reference to Leaf.
type RefDesc struct {
	A int `json:"a"`
}

func (RefDesc) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"$ref":"#/definitions/Leaf","description":"d"}`), nil
}

type RefDescHolder struct {
	R RefDesc `json:"r"`
	L Leaf    `json:"l"`
}

// CycNode and WrapNode have a pointer-receiver MarshalText, which a map value
// cannot reach, so their map-value form is an object whose fields lead back to
// the same map value.
type CycNode struct{ Kids map[string]CycNode }

func (*CycNode) MarshalText() ([]byte, error) { return []byte("node"), nil }

type InlineCycle struct{ M map[string]CycNode }

type WrapNode struct{ W Wrap }

func (*WrapNode) MarshalText() ([]byte, error) { return []byte("node"), nil }

type Wrap struct{ M map[string]WrapNode }

type TCNode struct {
	Next *TCNode `json:"next"`
	V    any     `json:"v"`
}

type TCArm struct{}

// JSONSchemaOneOf fills V of its template, so that TCNode differs from the zero
// TCNode the field N reaches; Next is a live pointer to TCNode inside it.
func (TCArm) JSONSchemaOneOf() []any { return []any{TCNode{V: 1, Next: &TCNode{V: "s"}}} }

// TemplateCycle reaches the template before the field, so an engine that keeps
// the first form it builds defines TCNode from the template.
type TemplateCycle struct {
	A TCArm  `json:"a"`
	N TCNode `json:"n"`
}

// VT has a value MarshalText only: written as "vt" everywhere, a root included.
type VT struct{ N int }

func (VT) MarshalText() ([]byte, error) { return []byte("vt"), nil }

type VTField struct {
	V VT `json:"v"`
}

// PT has only a pointer-receiver codec: encoding/json writes "pt" where PT is
// addressable (a slice element, a field marshalled through a pointer) and its
// fields elsewhere.
type PT struct{ N int }

func (*PT) MarshalText() ([]byte, error) { return []byte("pt"), nil }

type PTField struct {
	F PT `json:"f"`
}
type PTElem struct {
	S []PT `json:"s"`
}
type PTMapValue struct {
	M map[string]PT `json:"m"`
}

// ArrPT holds an array whose elements are addressable only when json.Marshal
// is given a pointer, which writes them as "pt".
type ArrPT struct {
	A [2]PT `json:"a"`
}

type PTU struct{ N int }

func (*PTU) MarshalText() ([]byte, error) { return []byte("ptu"), nil }
func (*PTU) UnmarshalText([]byte) error   { return nil }

type PTUField struct {
	F PTU `json:"f"`
}
type PTUMapValue struct {
	M map[string]PTU `json:"m"`
}

// Mixed writes "mj" through a pointer and "mt" through a value, never an object.
type Mixed struct{ N int }

func (*Mixed) MarshalJSON() ([]byte, error) { return []byte(`"mj"`), nil }
func (Mixed) MarshalText() ([]byte, error)  { return []byte("mt"), nil }

type MixedField struct {
	F Mixed `json:"f"`
}
type MixedMapValue struct {
	M map[string]Mixed `json:"m"`
}

// State is the int enum pattern: written as its name, never as a number.
type State int

func (s State) MarshalText() ([]byte, error) {
	if s == 0 {
		return []byte("off"), nil
	}
	return []byte("on"), nil
}
func (s State) MarshalJSON() ([]byte, error) {
	b, _ := s.MarshalText()
	return json.Marshal(string(b))
}
func (s *State) UnmarshalText(b []byte) error {
	*s = 0
	if string(b) == "on" {
		*s = 1
	}
	return nil
}

type StatusEnum struct {
	S State `json:"s"`
}

type TextIn struct {
	A int `json:"a"`
}

func (*TextIn) UnmarshalText([]byte) error { return nil }

type UnmarshalTextOnly struct {
	V TextIn `json:"v"`
}

// Appender is written through AppendText by the v2-backed encoding/json only;
// legacy writes its fields.
type Appender struct {
	N int `json:"n"`
}

func (Appender) AppendText(b []byte) ([]byte, error) { return append(b, "app"...), nil }

type AppendOnly struct {
	V Appender `json:"v"`
}

// BigIntForms holds big.Int, whose codec has pointer receivers: a field
// marshalled through a value and a map value write its unexported fields as {}.
type BigIntForms struct {
	F big.Int            `json:"f"`
	S []big.Int          `json:"s"`
	P *big.Int           `json:"p"`
	M map[string]big.Int `json:"m"`
}

type EnumInt int

func (EnumInt) Enum() []any { return []any{1, 2} }

type StringEnum struct {
	E EnumInt `json:"e,string"`
}

// MyByte is a method-less uint8 kind, so a slice of it is written as base64, like []byte.
type MyByte uint8
type Blob []byte

type NamedBytes struct {
	B []MyByte `json:"b"`
	L Blob     `json:"l"`
}

// prBytes has a pointer-receiver MarshalJSON, which a map value cannot
// reach, so encoding/json writes it there as base64.
type prBytes []byte

func (*prBytes) MarshalJSON() ([]byte, error) { return []byte(`"pr"`), nil }

type MapPtrBytes struct {
	M map[string]prBytes `json:"m"`
}

type NumField struct {
	P *json.Number  `json:"p"`
	S []json.Number `json:"s"`
}

// LevelEnum returns Enum values of the JSON type its kind would have, not of
// the type encoding/json writes, as do BlobEnum and MixedInt.
type LevelEnum int

func (LevelEnum) MarshalText() ([]byte, error) { return []byte("lvl"), nil }
func (LevelEnum) Enum() []any                  { return []any{1, 2} }

type EnumOldLevel struct {
	L LevelEnum `json:"l"`
}

type BlobEnum []byte

func (BlobEnum) Enum() []any { return []any{[]any{1, 2}} }

type EnumOldBlob struct {
	B BlobEnum `json:"b"`
}

type MixedInt int

func (*MixedInt) MarshalJSON() ([]byte, error) { return []byte(`"mi"`), nil }
func (MixedInt) MarshalText() ([]byte, error)  { return []byte("mi"), nil }
func (MixedInt) Enum() []any                   { return []any{1, 2} }

type EnumOldMixedMap struct {
	M map[string]MixedInt `json:"m"`
}

// EnumColor is written as a string by its MarshalJSON, whose Enum values,
// all strings, give its node that type in place of its kind's.
type EnumColor int

func (EnumColor) MarshalJSON() ([]byte, error) { return []byte(`"red"`), nil }
func (EnumColor) Enum() []any                  { return []any{"red", "green"} }

type EnumColorField struct {
	C EnumColor `json:"c"`
}

// CodeEnum has no codec, so its string Enum values contradict the integer
// encoding/json writes.
type CodeEnum int

func (CodeEnum) Enum() []any { return []any{"a", "b"} }

type EnumStringCode struct {
	C CodeEnum `json:"c"`
}

// ToneEnum returns Enum values of two JSON types, so they give the type its
// MarshalJSON writes no one schema type.
type ToneEnum int

func (ToneEnum) MarshalJSON() ([]byte, error) { return []byte(`"lo"`), nil }
func (ToneEnum) Enum() []any                  { return []any{"lo", 1} }

type EnumSplitTone struct {
	T ToneEnum `json:"t"`
}

type inner struct {
	X int `json:"x"`
}

// Tg has an unexported but tagged embed, which encoding/json writes under "in".
type Tg struct {
	A     int `json:"a"`
	inner `json:"in"`
}

type chanInner struct {
	C chan int `json:"c"`
}

// TgChan makes json.Marshal fail on every value: its tagged embed holds a chan.
type TgChan struct {
	A         int `json:"a"`
	chanInner `json:"in"`
}

// BadTag has a tag name outside the json grammar: legacy encoding/json writes
// the Go name, the v2-backed one writes "it".
type BadTag struct {
	A int `json:"it's"` //nolint:staticcheck // fixture: a name outside the legacy grammar
}

// BlankBase carries object tags on a _ field, which configure the enclosing
// object even from an untagged embed.
type BlankBase struct {
	_ struct{} `additionalProperties:"false" description:"from the embed"`
	B int      `json:"b"`
}
type BlankTags struct {
	_ struct{} `title:"blank"`
	A int      `json:"a"`
	BlankBase
}

// NestedElemTag reaches pqLeaf and pqMapLeaf first as elements, whose own
// fields' prefixed tags still apply.
type NestedElemTag struct {
	L []pqLeaf             `json:"l"`
	M map[string]pqMapLeaf `json:"m"`
}
type pqLeaf struct {
	T []string `json:"t" items.maxLength:"3"`
}
type pqMapLeaf struct {
	N map[string]int `json:"n" additionalProperties.minimum:"1"`
}

// AnonElemAnno annotates an anonymous struct element through a prefixed tag.
type AnonElemAnno struct {
	V []struct {
		A int `json:"a"`
	} `json:"v" items.description:"d"`
}

type Page[T any] struct {
	Items []T `json:"items"`
}

type GenericHolder struct {
	P Page[Leaf] `json:"p"`
}

type IfaceFields struct {
	M json.Marshaler `json:"m"`
	R io.Reader      `json:"r"`
	A any            `json:"a"`
}

type Port uint16

// PtrPort reaches Port through a pointer before it reaches it as a value.
type PtrPort struct {
	P *Port `json:"p"`
	V Port  `json:"v"`
}

func ptr[T any](v T) *T { return &v }
func pp[T any](v T) **T { p := &v; return &p }
