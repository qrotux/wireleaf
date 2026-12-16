package crosscheck_test

import (
	"reflect"
	"runtime/debug"
	"testing"

	"github.com/qrotux/wireleaf/internal/corpus"
)

// adP writes "p" through a pointer only, so encoding/json writes its fields
// wherever the value is not addressable.
type adP struct{ X int }

func (*adP) MarshalText() ([]byte, error) { return []byte("p"), nil }

// adMixed writes "mj" through a pointer and "mt" through a value.
type adMixed struct{ X int }

func (*adMixed) MarshalJSON() ([]byte, error) { return []byte(`"mj"`), nil }
func (adMixed) MarshalText() ([]byte, error)  { return []byte("mt"), nil }

// adAT appends text through a pointer only: the v2-backed encoding/json writes
// it as a string where it is addressable and a nil one as null elsewhere;
// legacy encoding/json never calls AppendText.
type adAT []int

func (*adAT) AppendText(b []byte) ([]byte, error) { return append(b, "at"...), nil }

type adNS []int

func (*adNS) MarshalText() ([]byte, error) { return []byte("ns"), nil }

// adPtrSlice writes "[]" through a pointer only: a nil one in a value that is
// not addressable is written as null.
type adPtrSlice []int

func (*adPtrSlice) MarshalJSON() ([]byte, error) { return []byte(`[]`), nil }

type (
	adInP     struct{ P adP }
	adOuter   struct{ In adInP }
	adEmbV    struct{ adInP }
	adEmbPtr  struct{ *adInP }
	adInMixed struct{ V adMixed }

	adDirect struct {
		M map[string]adInP `json:"m"`
	}
	adArr struct {
		M map[string][2]adInP `json:"m"`
	}
	adDeep struct {
		M map[string]adOuter `json:"m"`
	}
	adEmbVHolder struct {
		M map[string]adEmbV `json:"m"`
	}
	adEmbPtrHolder struct {
		M map[string]adEmbPtr `json:"m"`
	}
	adPtrField struct {
		M map[string]struct{ P *adP } `json:"m"`
	}
	adSlice struct {
		M map[string]struct{ S []adP } `json:"m"`
	}
	adArrField struct {
		M map[string]struct{ A [1]adP } `json:"m"`
	}
	adMixedHolder struct {
		M map[string]adInMixed `json:"m"`
	}
	adSAT struct {
		A [1]adAT `json:"a"`
	}
	adSATHolder struct {
		M map[string]adSAT `json:"m"`
	}
	adNilElem struct {
		M map[string]struct{ A [1]adPtrSlice } `json:"m"`
	}
	// adNS writes text through a pointer only, so a nil one that is not
	// addressable is written as null.
	adNSIn struct {
		S adNS `json:"s"`
	}
	adNSMap    map[string]adNSIn
	adNSHolder struct {
		M map[string]adNSIn    `json:"m"`
		A map[string][1]adNSIn `json:"a"`
		N adNSMap              `json:"n"`
	}

	adN2 struct {
		K map[string][1]adN2 `json:"k"`
	}
	adN2Holder struct {
		M map[string]adN2 `json:"m"`
	}
	adQ struct {
		P adP            `json:"p"`
		M map[string]adQ `json:"m"`
	}
	adQHolder struct {
		M map[string]adQ `json:"m"`
	}
	// adCA closes its cycle through the named struct adCB.
	adCA struct {
		P adP             `json:"p"`
		M map[string]adCB `json:"m"`
	}
	adCB struct {
		A adCA `json:"a"`
	}
	adCR1 struct {
		M map[string]adCA `json:"m"`
	}
	adCR2 struct {
		M map[string]adCB `json:"m"`
	}
	// adOA1 is reached at a field and, inside adOA3, as a map value whose
	// form holds adOA1 only through adOA3's component.
	adOA1 struct {
		F3 adOA3 `json:"f3"`
		P  adP   `json:"p"`
	}
	adOA3 struct {
		M map[string]adOA1 `json:"m"`
	}
	adOAH struct {
		A adOA1 `json:"a"`
	}
	adOA3H struct {
		V adOA3 `json:"v"`
	}
)

func (*adN2) MarshalText() ([]byte, error) { return []byte("n"), nil }

// TestNonAddressableFidelity checks what encoding/json writes for a value
// reached by value from a map value against the reflected schema: struct
// fields, promoted fields of a value embed and array elements there are not
// addressable, so a pointer-receiver write method is not called, while a
// pointer, an embedded pointer or a slice makes them addressable again. The
// Never bytes are the form the method would write.
func TestNonAddressableFidelity(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(64 << 20))
	n2 := func(k map[string][1]adN2) adN2 { return adN2{K: k} }
	q := func(m map[string]adQ) adQ { return adQ{M: m} }
	ca := func(m map[string]adCB) adCA { return adCA{M: m} }
	oa1 := func(in ...adOA1) adOA1 {
		if len(in) == 0 {
			return adOA1{}
		}
		return adOA1{F3: adOA3{M: map[string]adOA1{"k": in[0]}}}
	}
	cb := func(m map[string]adCB) adCB { return adCB{A: ca(m)} }
	for _, c := range []corpus.Case{
		{Name: "Direct", T: reflect.TypeFor[adDirect](),
			Samples: []any{adDirect{}, adDirect{M: map[string]adInP{"k": {}}}},
			Never:   []string{`{"m":{"k":{"P":"p"}}}`}},
		{Name: "Arr", T: reflect.TypeFor[adArr](),
			Samples: []any{adArr{}, adArr{M: map[string][2]adInP{"k": {}}}},
			Never:   []string{`{"m":{"k":[{"P":"p"},{"P":"p"}]}}`}},
		{Name: "Deep", T: reflect.TypeFor[adDeep](),
			Samples: []any{adDeep{}, adDeep{M: map[string]adOuter{"k": {}}}},
			Never:   []string{`{"m":{"k":{"In":{"P":"p"}}}}`}},
		{Name: "EmbV", T: reflect.TypeFor[adEmbVHolder](),
			Samples: []any{adEmbVHolder{}, adEmbVHolder{M: map[string]adEmbV{"k": {}}}},
			Never:   []string{`{"m":{"k":{"P":"p"}}}`}},
		{Name: "EmbPtr", T: reflect.TypeFor[adEmbPtrHolder](),
			Samples: []any{adEmbPtrHolder{}, adEmbPtrHolder{M: map[string]adEmbPtr{"k": {}, "j": {&adInP{}}}}},
			Never:   []string{`{"m":{"k":{"P":{"X":0}}}}`}},
		{Name: "PtrField", T: reflect.TypeFor[adPtrField](),
			Samples: []any{adPtrField{}, adPtrField{M: map[string]struct{ P *adP }{"k": {}, "j": {&adP{}}}}},
			Never:   []string{`{"m":{"k":{"P":{"X":0}}}}`}},
		{Name: "Slice", T: reflect.TypeFor[adSlice](),
			Samples: []any{adSlice{}, adSlice{M: map[string]struct{ S []adP }{"k": {}, "j": {S: []adP{{}}}}}},
			Never:   []string{`{"m":{"k":{"S":[{"X":0}]}}}`}},
		{Name: "ArrField", T: reflect.TypeFor[adArrField](),
			Samples: []any{adArrField{}, adArrField{M: map[string]struct{ A [1]adP }{"k": {}}}},
			Never:   []string{`{"m":{"k":{"A":["p"]}}}`}},
		{Name: "Mixed", T: reflect.TypeFor[adMixedHolder](),
			Samples: []any{adMixedHolder{}, adMixedHolder{M: map[string]adInMixed{"k": {}}}},
			Never:   []string{`{"m":{"k":{"V":{"X":0}}}}`}},
		{Name: "NilElem", T: reflect.TypeFor[adNilElem](),
			Samples:    []any{adNilElem{}, adNilElem{M: map[string]struct{ A [1]adPtrSlice }{"k": {}, "j": {A: [1]adPtrSlice{{1}}}}}},
			Marshalers: []reflect.Type{reflect.TypeFor[adPtrSlice]()}},
		{Name: "NilField", T: reflect.TypeFor[adNSHolder](),
			Samples: []any{adNSHolder{}, adNSHolder{
				M: map[string]adNSIn{"k": {}, "j": {S: adNS{1}}},
				A: map[string][1]adNSIn{"k": {}},
				N: adNSMap{"k": {}},
			}}},
		{Name: "AppendTextElem", T: reflect.TypeFor[adSATHolder](),
			Samples: []any{adSATHolder{}, adSATHolder{M: map[string]adSAT{"k": {}, "j": {A: [1]adAT{{1}}}}}}},
		{Name: "ArrayCycle", T: reflect.TypeFor[adN2Holder](),
			Samples: []any{adN2Holder{},
				adN2Holder{M: map[string]adN2{"a": n2(map[string][1]adN2{"b": {n2(nil)}})}},
				adN2Holder{M: map[string]adN2{"a": n2(map[string][1]adN2{"b": {n2(map[string][1]adN2{"c": {}})}})}}},
			Never: []string{`{"m":{"a":"n"}}`, `{"m":{"a":{"k":{"b":["n"]}}}}`}},
		{Name: "FieldCycle", T: reflect.TypeFor[adQHolder](),
			Samples: []any{adQHolder{},
				adQHolder{M: map[string]adQ{"a": q(map[string]adQ{"b": {}})}},
				adQHolder{M: map[string]adQ{"a": q(map[string]adQ{"b": q(map[string]adQ{"c": {}})})}}},
			Never: []string{`{"m":{"a":{"p":"p","m":null}}}`, `{"m":{"a":{"p":{"X":0},"m":{"b":{"p":"p","m":null}}}}}`}},
		{Name: "OtherFormField", T: reflect.TypeFor[adOAH](),
			Samples:    []any{&adOAH{}, &adOAH{A: oa1(oa1(oa1()))}},
			Never:      []string{`{"a":{"f3":{"m":{"k":{"f3":{"m":null},"p":"p"}}},"p":"p"}}`},
			Marshalers: []reflect.Type{reflect.TypeFor[adP]()}},
		{Name: "OtherFormMap", T: reflect.TypeFor[adOA3H](), Roots: []reflect.Type{reflect.TypeFor[adOAH](), reflect.TypeFor[adOA3H]()},
			Samples:    []any{adOA3H{}, adOA3H{V: oa1(oa1(oa1())).F3}},
			Never:      []string{`{"v":{"m":{"k":{"f3":{"m":null},"p":"p"}}}}`},
			Marshalers: []reflect.Type{reflect.TypeFor[adP]()}},
		{Name: "NamedCycle", T: reflect.TypeFor[adCR1](),
			Samples: []any{adCR1{},
				adCR1{M: map[string]adCA{"a": ca(map[string]adCB{"b": cb(nil)})}},
				adCR1{M: map[string]adCA{"a": ca(map[string]adCB{"b": cb(map[string]adCB{"c": cb(nil)})})}}},
			Never: []string{`{"m":{"a":{"p":"p","m":null}}}`, `{"m":{"a":{"p":{"X":0},"m":{"b":{"a":{"p":"p","m":null}}}}}}`}},
		{Name: "NamedCycleAndRoot", T: reflect.TypeFor[adCR1](), Roots: []reflect.Type{reflect.TypeFor[adCR1](), reflect.TypeFor[adCA]()},
			Samples: []any{adCR1{},
				adCR1{M: map[string]adCA{"a": ca(map[string]adCB{"b": cb(nil)})}},
				adCR1{M: map[string]adCA{"a": ca(map[string]adCB{"b": cb(map[string]adCB{"c": cb(nil)})})}}},
			Never:      []string{`{"m":{"a":{"p":"p","m":null}}}`},
			Marshalers: []reflect.Type{reflect.TypeFor[adP]()}},
		{Name: "NamedCycleRoot", T: reflect.TypeFor[adCA](), Roots: []reflect.Type{reflect.TypeFor[adCR1](), reflect.TypeFor[adCA]()},
			Samples: []any{&adCA{},
				&adCA{M: map[string]adCB{"b": cb(nil)}},
				&adCA{M: map[string]adCB{"b": cb(map[string]adCB{"c": cb(nil)})}}},
			Never:      []string{`{"p":{"X":0},"m":null}`, `{"p":"p","m":{"b":{"a":{"p":"p","m":null}}}}`},
			Marshalers: []reflect.Type{reflect.TypeFor[adP]()}},
		{Name: "NamedCycleFromB", T: reflect.TypeFor[adCR2](),
			Samples: []any{adCR2{},
				adCR2{M: map[string]adCB{"a": cb(map[string]adCB{"b": cb(nil)})}},
				adCR2{M: map[string]adCB{"a": cb(map[string]adCB{"b": cb(map[string]adCB{"c": cb(nil)})})}}},
			Never: []string{`{"m":{"a":{"a":{"p":"p","m":null}}}}`, `{"m":{"a":{"a":{"p":{"X":0},"m":{"b":{"a":{"p":"p","m":null}}}}}}}`}},
	} {
		t.Run(c.Name, func(t *testing.T) {
			if failure := fidelityFailure(t, c); failure != "" {
				t.Error(failure)
			}
		})
	}
}

// The adIC, adNC and adOC types close a map-value cycle of adXT2, which also
// has an addressable reach, through adXT0, a map value: adIC's adXT0 embeds
// the InlineJSONSchema type adICT4, whose pointer MarshalText it gains; adNC's
// adNCT4 has no inline marker; adOC declares the method on adOCT0 itself.
type (
	adICT0 struct {
		F2 [2]adICT2 `json:"f2"`
		adICT4
	}
	adICT1 struct {
		F4 []map[string]adICT4 `json:"f4"`
	}
	adICT2 struct {
		F0 []map[string]adICT0 `json:"f0"`
		F4 [1]adICT4           `json:"f4"`
	}
	adICT3 struct {
		F2 *adICT2 `json:"f2"`
	}
	adICT4 struct {
		F3 []adICT3 `json:"f3"`
	}
	adICH struct {
		V map[string]adICT1 `json:"v"`
	}
	adICF struct {
		V adICT1 `json:"v"`
	}
)

func (adICT4) InlineJSONSchema() {}

func (*adICT4) MarshalText() ([]byte, error) { return []byte("x"), nil }

type (
	adNCT0 struct {
		F2 [2]adNCT2 `json:"f2"`
		adNCT4
	}
	adNCT1 struct {
		F4 []map[string]adNCT4 `json:"f4"`
	}
	adNCT2 struct {
		F0 []map[string]adNCT0 `json:"f0"`
		F4 [1]adNCT4           `json:"f4"`
	}
	adNCT3 struct {
		F2 *adNCT2 `json:"f2"`
	}
	adNCT4 struct {
		F3 []adNCT3 `json:"f3"`
	}
	adNCH struct {
		V map[string]adNCT1 `json:"v"`
	}
	adNCF struct {
		V adNCT1 `json:"v"`
	}
)

func (*adNCT4) MarshalText() ([]byte, error) { return []byte("x"), nil }

type (
	adOCT0 struct {
		F2 [2]adOCT2 `json:"f2"`
		adOCT4
	}
	adOCT1 struct {
		F4 []map[string]adOCT4 `json:"f4"`
	}
	adOCT2 struct {
		F0 []map[string]adOCT0 `json:"f0"`
		F4 [1]adOCT4           `json:"f4"`
	}
	adOCT3 struct {
		F2 *adOCT2 `json:"f2"`
	}
	adOCT4 struct {
		F3 []adOCT3 `json:"f3"`
	}
	adOCH struct {
		V map[string]adOCT1 `json:"v"`
	}
	adOCF struct {
		V adOCT1 `json:"v"`
	}
)

func (adOCT4) InlineJSONSchema() {}

func (*adOCT0) MarshalText() ([]byte, error) { return []byte("x"), nil }

// TestInlineTypeOnMapFormCycleFidelity checks the documents of the adIC, adNC
// and adOC shapes against what encoding/json writes, three map values deep.
func TestInlineTypeOnMapFormCycleFidelity(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(64 << 20))
	adic := func() adICH {
		inner := adICT2{F0: []map[string]adICT0{{"c": {}}}}
		t2 := &adICT2{F0: []map[string]adICT0{{"b": {F2: [2]adICT2{inner, {}}}}}}
		return adICH{V: map[string]adICT1{"k": {F4: []map[string]adICT4{{"a": {F3: []adICT3{{F2: t2}}}}}}}}
	}()
	adnc := func() adNCH {
		inner := adNCT2{F0: []map[string]adNCT0{{"c": {}}}}
		t2 := &adNCT2{F0: []map[string]adNCT0{{"b": {F2: [2]adNCT2{inner, {}}}}}}
		return adNCH{V: map[string]adNCT1{"k": {F4: []map[string]adNCT4{{"a": {F3: []adNCT3{{F2: t2}}}}}}}}
	}()
	adoc := func() adOCH {
		inner := adOCT2{F0: []map[string]adOCT0{{"c": {}}}}
		t2 := &adOCT2{F0: []map[string]adOCT0{{"b": {F2: [2]adOCT2{inner, {}}}}}}
		return adOCH{V: map[string]adOCT1{"k": {F4: []map[string]adOCT4{{"a": {F3: []adOCT3{{F2: t2}}}}}}}}
	}()
	for _, c := range []corpus.Case{
		{Name: "Inline", T: reflect.TypeFor[adICH](), Roots: []reflect.Type{reflect.TypeFor[adICH](), reflect.TypeFor[adICF]()},
			Samples:    []any{adICH{}, adic},
			Marshalers: []reflect.Type{reflect.TypeFor[adICT0](), reflect.TypeFor[adICT2](), reflect.TypeFor[adICT4]()}},
		{Name: "Definable", T: reflect.TypeFor[adNCH](), Roots: []reflect.Type{reflect.TypeFor[adNCH](), reflect.TypeFor[adNCF]()},
			Samples:    []any{adNCH{}, adnc},
			Marshalers: []reflect.Type{reflect.TypeFor[adNCT0](), reflect.TypeFor[adNCT2](), reflect.TypeFor[adNCT4]()}},
		{Name: "MethodOnHolder", T: reflect.TypeFor[adOCH](), Roots: []reflect.Type{reflect.TypeFor[adOCH](), reflect.TypeFor[adOCF]()},
			Samples:    []any{adOCH{}, adoc},
			Marshalers: []reflect.Type{reflect.TypeFor[adOCT0](), reflect.TypeFor[adOCT2]()}},
	} {
		t.Run(c.Name, func(t *testing.T) {
			if failure := fidelityFailure(t, c); failure != "" {
				t.Error(failure)
			}
		})
	}
}
