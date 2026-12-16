package apidoc

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

type nullFixture struct {
	Plain    string  `json:"plain"`
	Null     *string `json:"null"`
	Optional *string `json:"optional,omitempty"`
	OptVal   int     `json:"optVal,omitempty"`
	OptZero  int     `json:"optZero,omitzero"`
	ZeroPtr  *string `json:"zeroPtr,omitzero"`
}

func TestNullabilityVerdicts(t *testing.T) {
	ty := reflect.TypeOf(nullFixture{})
	cases := map[string]Verdict{
		"Plain": VerdictPlain, "Null": VerdictNull,
		"Optional": VerdictOptional, "OptVal": VerdictOptional,
		"OptZero": VerdictOptional, "ZeroPtr": VerdictOptional,
	}
	for name, want := range cases {
		f, ok := ty.FieldByName(name)
		if !ok {
			t.Fatalf("no field %s", name)
		}
		if got := DefaultNullability(f); got != want {
			t.Errorf("%s: got %v want %v", name, got, want)
		}
	}
}

// Pins that the policy IS the rule encoding/json applies.
func TestNullabilityMatchesEncodingJSON(t *testing.T) {
	b, err := json.Marshal(nullFixture{Plain: "x"})
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	// Null present as null; Optional+OptVal (omitempty) and OptZero+ZeroPtr
	// (omitzero) all omitted at their zero values.
	want := `{"plain":"x","null":null}`
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}

	// ...and the omitzero fields are present once non-zero, i.e. Optional means
	// "may be absent", never "may be null".
	s := "y"
	b, err = json.Marshal(nullFixture{Plain: "x", OptZero: 1, ZeroPtr: &s})
	if err != nil {
		t.Fatal(err)
	}
	got = string(b)
	want = `{"plain":"x","null":null,"optZero":1,"zeroPtr":"y"}`
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

type doublePtrFixture struct {
	OptPP    **int         `json:"optPP,omitempty"`
	ZeroPP   **int         `json:"zeroPP,omitzero"`
	NullPP   **int         `json:"nullPP"`
	OptP     *int          `json:"optP,omitempty"`
	StructPP **nullFixture `json:"structPP,omitempty"`
}

func TestNullabilityDoublePointer(t *testing.T) {
	ty := reflect.TypeOf(doublePtrFixture{})
	cases := map[string]Verdict{
		"OptPP": VerdictOptionalNull, "ZeroPP": VerdictOptionalNull,
		"NullPP": VerdictNull, "OptP": VerdictOptional,
		"StructPP": VerdictOptionalNull,
	}
	for name, want := range cases {
		f, ok := ty.FieldByName(name)
		if !ok {
			t.Fatalf("no field %s", name)
		}
		if got := DefaultNullability(f); got != want {
			t.Errorf("%s: got %v want %v", name, got, want)
		}
	}
}

// Pins that an omitted **T is absent when the outer pointer is nil and null
// when only the inner one is.
func TestNullabilityDoublePointerMatchesEncodingJSON(t *testing.T) {
	b, err := json.Marshal(doublePtrFixture{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"nullPP":null}`; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	b, err = json.Marshal(doublePtrFixture{OptPP: new(*int), ZeroPP: new(*int), StructPP: new(*nullFixture)})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"optPP":null,"zeroPP":null,"nullPP":null,"structPP":null}`; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

// textSlice writes MarshalText's string through a value receiver, so a
// non-nil pointer to its nil value is never null.
type textSlice []int

func (textSlice) MarshalText() ([]byte, error) { return []byte("t"), nil }

// ptrTextSlice is textSlice with a pointer receiver: the field's *E still
// implements encoding.TextMarshaler.
type ptrTextSlice []int

func (*ptrTextSlice) MarshalText() ([]byte, error) { return []byte("p"), nil }

// jsonTextMap implements both interfaces; MarshalJSON wins in encoding/json.
type jsonTextMap map[string]int

func (jsonTextMap) MarshalJSON() ([]byte, error) { return []byte(`"j"`), nil }
func (jsonTextMap) MarshalText() ([]byte, error) { return []byte("x"), nil }

// jsonToTextSlice's MarshalJSONTo has the wrong signature, so every encoder
// writes the text and the policy does not count it; nullability_jsonv2_test.go
// pins one with the jsontext signature that writes null.
type jsonToTextSlice []int

func (jsonToTextSlice) MarshalText() ([]byte, error) { return []byte("t"), nil }
func (jsonToTextSlice) MarshalJSONTo()               {}

type ptrNilableFixture struct {
	SliceE  *[]int           `json:"sliceE,omitempty"`
	SliceZ  *[]int           `json:"sliceZ,omitzero"`
	SliceN  *[]int           `json:"sliceN"`
	MapE    *map[string]int  `json:"mapE,omitempty"`
	MapZ    *map[string]int  `json:"mapZ,omitzero"`
	MapN    *map[string]int  `json:"mapN"`
	AnyE    *any             `json:"anyE,omitempty"`
	AnyZ    *any             `json:"anyZ,omitzero"`
	AnyN    *any             `json:"anyN"`
	RawE    *json.RawMessage `json:"rawE,omitempty"`
	RawZ    *json.RawMessage `json:"rawZ,omitzero"`
	RawN    *json.RawMessage `json:"rawN"`
	BytesE  *[]byte          `json:"bytesE,omitempty"`
	BytesZ  *[]byte          `json:"bytesZ,omitzero"`
	BytesN  *[]byte          `json:"bytesN"`
	ErrE    *error           `json:"errE,omitempty"`
	IntE    *int             `json:"intE,omitempty"`
	StructE *nullFixture     `json:"structE,omitempty"`
	TextE   *textSlice       `json:"textE,omitempty"`
	PtrText *ptrTextSlice    `json:"ptrText,omitempty"`
	JSONMap *jsonTextMap     `json:"jsonMap,omitzero"`
	JSONTo  *jsonToTextSlice `json:"jsonTo,omitempty"`
}

// ptrNilableCases holds each field's verdict and the bytes encoding/json writes
// for a non-nil pointer to the element's zero value.
var ptrNilableCases = []struct {
	field   string
	verdict Verdict
	written string
	// superset marks a nullable verdict for a field that is never written null.
	superset bool
}{
	{"SliceE", VerdictOptionalNull, `null`, false},
	{"SliceZ", VerdictOptionalNull, `null`, false},
	{"SliceN", VerdictNull, `null`, false},
	{"MapE", VerdictOptionalNull, `null`, false},
	{"MapZ", VerdictOptionalNull, `null`, false},
	{"MapN", VerdictNull, `null`, false},
	{"AnyE", VerdictOptionalNull, `null`, false},
	{"AnyZ", VerdictOptionalNull, `null`, false},
	{"AnyN", VerdictNull, `null`, false},
	{"RawE", VerdictOptionalNull, `null`, false},
	{"RawZ", VerdictOptionalNull, `null`, false},
	{"RawN", VerdictNull, `null`, false},
	{"BytesE", VerdictOptionalNull, `null`, false},
	{"BytesZ", VerdictOptionalNull, `null`, false},
	{"BytesN", VerdictNull, `null`, false},
	{"ErrE", VerdictOptionalNull, `null`, false},
	{"IntE", VerdictOptional, `0`, false},
	{"StructE", VerdictOptional, `{"plain":"","null":null}`, false},
	{"TextE", VerdictOptional, `"t"`, false},
	{"PtrText", VerdictOptional, `"p"`, false},
	// A json.Marshaler may write null, so the policy documents it nullable; this
	// one never does, which the document permits as a superset.
	{"JSONMap", VerdictOptionalNull, `"j"`, true},
	{"JSONTo", VerdictOptional, `"t"`, false},
}

func TestNullabilityPointerToNilable(t *testing.T) {
	ty := reflect.TypeOf(ptrNilableFixture{})
	for _, c := range ptrNilableCases {
		f, ok := ty.FieldByName(c.field)
		if !ok {
			t.Fatalf("no field %s", c.field)
		}
		if got := DefaultNullability(f); got != c.verdict {
			t.Errorf("%s: got %v want %v", c.field, got, c.verdict)
		}
	}
}

// Pins that an omitted pointer to a slice, map or interface is absent when the
// pointer is nil and null when it points at a nil value, unless the element
// marshals as text.
func TestNullabilityPointerToNilableMatchesEncodingJSON(t *testing.T) {
	b, err := json.Marshal(ptrNilableFixture{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"sliceN":null,"mapN":null,"anyN":null,"rawN":null,"bytesN":null}`; got != want {
		t.Fatalf("got %s want %s", got, want)
	}

	var v ptrNilableFixture
	rv := reflect.ValueOf(&v).Elem()
	for i := range rv.NumField() {
		rv.Field(i).Set(reflect.New(rv.Type().Field(i).Type.Elem()))
	}
	if b, err = json.Marshal(v); err != nil {
		t.Fatal(err)
	}
	var written map[string]json.RawMessage
	if err := json.Unmarshal(b, &written); err != nil {
		t.Fatal(err)
	}
	ty := rv.Type()
	for _, c := range ptrNilableCases {
		f, _ := ty.FieldByName(c.field)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		got, ok := written[name]
		if !ok {
			t.Errorf("%s: absent for a non-nil pointer", c.field)
			continue
		}
		if string(got) != c.written {
			t.Errorf("%s: encoding/json wrote %s, want %s", c.field, got, c.written)
		}
		nullable := c.verdict == VerdictNull || c.verdict == VerdictOptionalNull
		if (string(got) == "null") != nullable && !c.superset {
			t.Errorf("%s: encoding/json wrote %s but the verdict is %v", c.field, got, c.verdict)
		}
	}
}

type wireJSONSlice []string

func (wireJSONSlice) MarshalJSON() ([]byte, error) { return []byte(`[]`), nil }

type wirePtrJSONSlice []string

func (*wirePtrJSONSlice) MarshalJSON() ([]byte, error) { return []byte(`[]`), nil }

type wireTextMap map[string]int

func (wireTextMap) MarshalText() ([]byte, error) { return []byte("m"), nil }

type wirePtrTextMap map[string]int

func (*wirePtrTextMap) MarshalText() ([]byte, error) { return []byte("p"), nil }

type wireFixture struct {
	Slice       []string          `json:"slice"`
	Map         map[string]int    `json:"map"`
	Bytes       []byte            `json:"bytes"`
	SliceE      []string          `json:"sliceE,omitempty"`
	TimeE       time.Time         `json:"timeE,omitempty"`
	StructE     struct{ N int }   `json:"structE,omitempty"`
	ArrayE      [2]int            `json:"arrayE,omitempty"`
	EmptyArrayE [0]int            `json:"emptyArrayE,omitempty"`
	TimeZ       time.Time         `json:"timeZ,omitzero"`
	StructEZ    struct{ N int }   `json:"structEZ,omitempty,omitzero"`
	JSON        wireJSONSlice     `json:"json"`
	PtrJSON     wirePtrJSONSlice  `json:"ptrJSON"`
	Text        wireTextMap       `json:"text"`
	PtrText     wirePtrTextMap    `json:"ptrText"`
	Raw         json.RawMessage   `json:"raw"`
	Ptr         *nullFixture      `json:"ptr"`
	PtrSliceE   *[]string         `json:"ptrSliceE,omitempty"`
	IntE        int               `json:"intE,omitempty"`
	StringE     string            `json:"stringE,omitempty"`
	AnyE        any               `json:"anyE,omitempty"`
	MapE        map[string]string `json:"mapE,omitempty"`
	Any         any               `json:"any"`
	Err         error             `json:"err"`
	AnyZ        any               `json:"anyZ,omitzero"`
}

// Pins DefaultNullability to the bytes encoding/json writes for a zero value:
// omitempty omits only the kinds its legacy emptiness covers, and a nil
// interface, or slice or map without a codec method, is written as null.
func TestDefaultNullabilityWire(t *testing.T) {
	want := map[string]Verdict{
		"Slice": VerdictNull, "Map": VerdictNull, "Bytes": VerdictNull,
		"SliceE": VerdictOptional, "TimeE": VerdictPlain, "StructE": VerdictPlain,
		"ArrayE": VerdictPlain, "EmptyArrayE": VerdictOptional, "TimeZ": VerdictOptional,
		"StructEZ": VerdictOptional,
		"JSON":     VerdictPlain, "PtrJSON": VerdictPlain, "Text": VerdictPlain, "PtrText": VerdictPlain,
		"Raw": VerdictPlain, "Ptr": VerdictNull, "PtrSliceE": VerdictOptionalNull,
		"IntE": VerdictOptional, "StringE": VerdictOptional, "AnyE": VerdictOptionalNull, "MapE": VerdictOptional,
		"Any": VerdictNull, "Err": VerdictNull, "AnyZ": VerdictOptionalNull,
	}
	ty := reflect.TypeFor[wireFixture]()
	if len(want) != ty.NumField() {
		t.Fatalf("%d cases for %d fields", len(want), ty.NumField())
	}
	// A pointer keeps the fields addressable, so pointer-receiver codec methods run.
	b, err := json.Marshal(&wireFixture{})
	if err != nil {
		t.Fatal(err)
	}
	var written map[string]json.RawMessage
	if err := json.Unmarshal(b, &written); err != nil {
		t.Fatal(err)
	}
	for i := range ty.NumField() {
		f := ty.Field(i)
		if got := DefaultNullability(f); got != want[f.Name] {
			t.Errorf("%s: got %v want %v", f.Name, got, want[f.Name])
		}
		// Raw is opaque: its MarshalJSON writes null for nil, which the policy
		// leaves to the schema {} rather than a verdict.
		if f.Name == "Raw" {
			continue
		}
		key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		raw, present := written[key]
		seen := VerdictPlain
		switch {
		case !present:
			seen = VerdictOptional
		case string(raw) == "null":
			seen = VerdictNull
		}
		v := want[f.Name]
		if v == VerdictOptionalNull {
			v = VerdictOptional
		}
		if v != seen {
			t.Errorf("%s: verdict %v, but encoding/json wrote %s", f.Name, want[f.Name], b)
		}
	}

	// A typed nil is neither empty nor zero, so every interface field, omit
	// option or not, is written as null.
	typedNil := wireFixture{Any: (*int)(nil), Err: (*wireErr)(nil), AnyE: (*int)(nil), AnyZ: (*int)(nil)}
	if b, err = json.Marshal(&typedNil); err != nil {
		t.Fatal(err)
	}
	clear(written)
	if err := json.Unmarshal(b, &written); err != nil {
		t.Fatal(err)
	}
	for i := range ty.NumField() {
		f := ty.Field(i)
		if f.Type.Kind() != reflect.Interface {
			continue
		}
		key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if string(written[key]) != "null" {
			t.Errorf("%s: encoding/json wrote %s for a typed nil", f.Name, b)
		}
		if v := want[f.Name]; v != VerdictNull && v != VerdictOptionalNull {
			t.Errorf("%s: verdict %v, but encoding/json writes null for a typed nil", f.Name, v)
		}
	}
}

type wireErr struct{}

func (*wireErr) Error() string { return "e" }

type wireAppenderSlice []string

func (t wireAppenderSlice) AppendText(b []byte) ([]byte, error) {
	return append(b, strings.Join(t, ",")...), nil
}

type wireJSONToMap map[string]int

func (wireJSONToMap) MarshalJSONTo() {}

// Kept out of the oracle: JSONTo's MarshalJSONTo signature matches no encoder,
// so the policy does not count it and it is Null on both builds. Appender is
// Plain on v2 and Null on legacy, where AppendText is never called.
type wireCodecFixture struct {
	Appender wireAppenderSlice `json:"appender"`
	JSONTo   wireJSONToMap     `json:"jsonTo"`
}

func TestDefaultNullabilityCodecMethods(t *testing.T) {
	wantAppender := VerdictPlain
	if !hasV2() {
		wantAppender = VerdictNull
	}
	ty := reflect.TypeFor[wireCodecFixture]()
	for name, want := range map[string]Verdict{"Appender": wantAppender, "JSONTo": VerdictNull} {
		f, _ := ty.FieldByName(name)
		if got := DefaultNullability(f); got != want {
			t.Errorf("%s: got %v want %v", name, got, want)
		}
	}
}

type appendTextVal []int

func (appendTextVal) AppendText(b []byte) ([]byte, error) { return append(b, "x"...), nil }

type appendTextPtr []int

func (*appendTextPtr) AppendText(b []byte) ([]byte, error) { return append(b, "x"...), nil }

type appendTextFixture struct {
	Val appendTextVal `json:"val"`
	Ptr appendTextPtr `json:"ptr"`
}

// Pins that AppendText counts as writing nil only where encoding/json calls it:
// a nil slice is null exactly when the verdict is Null. The holder is marshalled
// by pointer so the pointer-receiver field is addressable.
func TestWritesOwnNilAppendText(t *testing.T) {
	b, err := json.Marshal(&appendTextFixture{})
	if err != nil {
		t.Fatal(err)
	}
	var written map[string]json.RawMessage
	if err := json.Unmarshal(b, &written); err != nil {
		t.Fatal(err)
	}
	ty := reflect.TypeFor[appendTextFixture]()
	for i := range ty.NumField() {
		f := ty.Field(i)
		key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		isNull := string(written[key]) == "null"
		if got := DefaultNullability(f) == VerdictNull; got != isNull {
			t.Errorf("%s: verdict null %v, but encoding/json wrote %s", f.Name, got, b)
		}
	}
}

type localEncoder struct{}

type foreignJSONToSlice []int

func (foreignJSONToSlice) MarshalText() ([]byte, error) { return []byte("t"), nil }

func (foreignJSONToSlice) MarshalJSONTo(*localEncoder) error { return nil }

type foreignJSONToFixture struct {
	F *foreignJSONToSlice `json:"f,omitempty"`
}

// Pins that a MarshalJSONTo whose parameter is not a *jsontext.Encoder is never
// called: the pointer to a nil slice is written as MarshalText's string.
func TestNullabilityForeignJSONToMatchesEncodingJSON(t *testing.T) {
	f, _ := reflect.TypeFor[foreignJSONToFixture]().FieldByName("F")
	if got := DefaultNullability(f); got != VerdictOptional {
		t.Errorf("verdict %v, want %v", got, VerdictOptional)
	}
	b, err := json.Marshal(foreignJSONToFixture{F: new(foreignJSONToSlice)})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"f":"t"}`; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

// TestNullableTypeless pins that a typeless object or array, which constrains
// only objects or arrays and so admits null already, comes back unchanged,
// unless a const or not may refuse null, which wraps it as an allOf is.
func TestNullableTypeless(t *testing.T) {
	obj := &IRNode{Kind: KindObject, Props: []Prop{}, AdditionalProperties: newScalar("integer")}
	arr := &IRNode{Kind: KindArray, Items: newScalar("string")}
	for _, n := range []*IRNode{obj, arr} {
		if got := Nullable(n); got != n {
			t.Errorf("Nullable(%s) = %+v, want the same node", n.Kind, got)
		}
	}
	withConst := &IRNode{Kind: KindObject, Props: []Prop{}, Const: map[string]any{"a": 1.0}}
	withNot := &IRNode{Kind: KindArray, Items: newScalar("string"), Not: &IRNode{Kind: KindArray, Items: newScalar("string"), MaxItems: new(int)}}
	for _, n := range []*IRNode{withConst, withNot} {
		got := Nullable(n)
		want := newAnyOf(n, newScalar("null"))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Nullable(%s) = %+v, want anyOf[n, null]", n.Kind, got)
		}
		if err := got.checkInvariants(); err != nil {
			t.Error(err)
		}
		if again := Nullable(got); !reflect.DeepEqual(again, got) {
			t.Errorf("Nullable is not idempotent on %s: %+v", n.Kind, again)
		}
		b, err := got.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), `"object"`) || strings.Contains(string(b), `"array"`) {
			t.Errorf("Nullable(%s) adds a type: %s", n.Kind, b)
		}
	}
}

// TestNullableUnionWithTypelessArm pins that an anyOf or oneOf with a typeless
// object or array arm, which admits null already, gains no null arm: under
// oneOf null would then match twice and fail. An arm whose const or not may
// refuse null does not count.
func TestNullableUnionWithTypelessArm(t *testing.T) {
	obj := &IRNode{Kind: KindObject, Props: []Prop{{Name: "a", Schema: newScalar("string")}}}
	arr := &IRNode{Kind: KindArray, Items: newScalar("string")}
	for _, arm := range []*IRNode{obj, arr} {
		for _, n := range []*IRNode{newOneOf(arm, newScalar("string")), newAnyOf(arm, newScalar("string"))} {
			if got := Nullable(n); got != n {
				t.Errorf("Nullable(%s arm) = %+v, want the same node", arm.Kind, got)
			}
		}
	}
	withNot := &IRNode{Kind: KindArray, Items: newScalar("string"), Not: &IRNode{Kind: KindArray, MaxItems: new(int)}}
	got := Nullable(newOneOf(withNot, newScalar("string")))
	if len(got.OneOf) != 3 || !got.OneOf[2].isNullType() {
		t.Errorf("Nullable(oneOf[not arm, string]) = %+v, want a null arm appended", got)
	}
}
