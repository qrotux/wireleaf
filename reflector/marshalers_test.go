package reflector_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/reflector"
)

type marValue struct {
	A int `json:"a"`
}

func (marValue) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

type marPointer struct {
	A int `json:"a"`
}

func (*marPointer) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

type marCode int

func (marCode) MarshalJSON() ([]byte, error) { return []byte(`"c"`), nil }

type marElem struct {
	A int `json:"a"`
}

func (marElem) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

type marMapVal struct {
	A int `json:"a"`
}

func (marMapVal) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

type MarshalingInner struct {
	X int `json:"x"`
}

func (MarshalingInner) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

type PromotedOuter struct {
	MarshalingInner
	B int `json:"b"`
}

type marRoot struct {
	Value    marValue             `json:"value"`
	Pointer  marPointer           `json:"pointer"`
	Code     marCode              `json:"code"`
	Elems    []marElem            `json:"elems"`
	Vals     map[string]marMapVal `json:"vals"`
	Promoted PromotedOuter        `json:"promoted"`
	Anon     struct {
		MarshalingInner
	} `json:"anon"`
	Again marValue `json:"again"`
}

func (marRoot) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

type marSecondRoot struct {
	Value marValue `json:"value"`
}

type marAck struct {
	A int `json:"a"`
}

func (marAck) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

type marAckHolder struct {
	A marAck `json:"a"`
}

type marText struct {
	A int `json:"a"`
}

func (marText) MarshalText() ([]byte, error) { return []byte("t"), nil }

type marTextInt int

func (marTextInt) MarshalText() ([]byte, error) { return []byte("t"), nil }

type marTextBoth struct {
	A int `json:"a"`
}

func (marTextBoth) MarshalText() ([]byte, error) { return []byte("t"), nil }

func (*marTextBoth) UnmarshalText([]byte) error { return nil }

type marTextJSON struct {
	A int `json:"a"`
}

func (marTextJSON) MarshalText() ([]byte, error) { return []byte("t"), nil }

func (marTextJSON) MarshalJSON() ([]byte, error) { return []byte(`"t"`), nil }

type marTextKey int

func (marTextKey) MarshalText() ([]byte, error) { return []byte("k"), nil }

type marTextRoot struct {
	Text  marText            `json:"text"`
	Int   marTextInt         `json:"int"`
	Both  marTextBoth        `json:"both"`
	JSON  marTextJSON        `json:"json"`
	Keyed map[marTextKey]int `json:"keyed"`
}

type marState string

func (marState) MarshalJSON() ([]byte, error) { return []byte(`"s"`), nil }

type marTagOnly struct {
	S marState `json:"s" component:"MessageState"`
}

type marTagAndPlain struct {
	S marState `json:"s" component:"MessageState"`
	T marState `json:"t"`
}

type marAfterTag struct {
	S string   `json:"s" component:"MessageState"`
	V marValue `json:"v"`
}

type marAfterTaggedSlice struct {
	L []string `json:"l" component:"TagKind"`
	V marValue `json:"v"`
}

// marTestPkg is the package path the report names this file's types under.
const marTestPkg = "github.com/qrotux/wireleaf/reflector_test."

// marWant is the exact marshaler-check error for entries already in report
// order.
func marWant(entries ...string) string {
	return "reflector: unacknowledged marshalers: " + strconv.Itoa(len(entries)) +
		" type(s) are reflected from their Go fields or kind, which may not match the bytes their codec methods write or read;" +
		" acknowledge each in Reflector.Marshalers and describe the difference with a Set delta, or describe it in Reflector.Substitutes: " +
		strings.Join(entries, ", ")
}

func strictErr(t *testing.T, r *reflector.Reflector, roots ...reflect.Type) error {
	t.Helper()
	out, err := r.ReflectComponents(roots, nil)
	if err != nil && out != nil {
		t.Errorf("want a nil component map alongside the error, got %d components", len(out))
	}
	return err
}

func TestStrictMarshalersReportsEveryType(t *testing.T) {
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
	err := strictErr(t, &reflector.Reflector{},
		reflect.TypeFor[marRoot](), reflect.TypeFor[marSecondRoot]())
	if err == nil || err.Error() != want {
		t.Fatalf("got  %v\nwant %s", err, want)
	}
}

// The zero Reflector runs the check, and so does Reflect, which has no
// Marshalers to acknowledge with and panics.
func TestStrictMarshalersZeroReflector(t *testing.T) {
	want := marWant(marTestPkg + "marAck (json.Marshaler)")
	if err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[marAckHolder]()); err == nil || err.Error() != want {
		t.Fatalf("zero Reflector:\n got  %v\n want %s", err, want)
	}
	defer func() {
		wantPanic := "reflector: Reflect[reflector_test.marAckHolder]: " + want
		if r := recover(); r != wantPanic {
			t.Fatalf("Reflect:\n got  %v\n want %s", r, wantPanic)
		}
	}()
	reflector.Reflect[marAckHolder]()
}

func TestStrictMarshalersAcknowledged(t *testing.T) {
	root := reflect.TypeFor[marAckHolder]()
	ack := reflect.TypeFor[marAck]()
	for _, c := range []struct {
		name string
		acks map[reflect.Type]bool
		want string
	}{
		{"value", map[reflect.Type]bool{ack: true}, ""},
		{"pointer", map[reflect.Type]bool{reflect.PointerTo(ack): true}, ""},
		{"false", map[reflect.Type]bool{ack: false}, marWant(marTestPkg + "marAck (json.Marshaler)")},
		// An acknowledgement of a type that is not a marshaler, or is never
		// reached, is not an error.
		{"extra", map[reflect.Type]bool{ack: true, reflect.TypeFor[Inner](): true, reflect.TypeFor[marCode](): true}, ""},
	} {
		err := strictErr(t, &reflector.Reflector{Marshalers: c.acks}, root)
		if c.want == "" && err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if c.want != "" && (err == nil || err.Error() != c.want) {
			t.Errorf("%s:\n got  %v\n want %s", c.name, err, c.want)
		}
	}
}

// A text marshaler without MarshalJSON is described as the string it writes,
// so only marTextJSON, whose MarshalJSON the schema cannot see, is reported.
func TestStrictMarshalersTextMarshaler(t *testing.T) {
	root := reflect.TypeFor[marTextRoot]()
	want := marWant(marTestPkg + "marTextJSON (json.Marshaler)")
	if err := strictErr(t, &reflector.Reflector{}, root); err == nil || err.Error() != want {
		t.Fatalf("got  %v\nwant %s", err, want)
	}
	acks := map[reflect.Type]bool{
		reflect.TypeFor[marText]():     true,
		reflect.TypeFor[marTextInt]():  true,
		reflect.TypeFor[marTextJSON](): true,
	}
	if err := strictErr(t, &reflector.Reflector{Marshalers: acks}, root); err != nil {
		t.Fatalf("acknowledged: %v", err)
	}
}

func TestStrictMarshalersComponentTag(t *testing.T) {
	r := &reflector.Reflector{}
	if err := strictErr(t, r, reflect.TypeFor[marTagOnly]()); err != nil {
		t.Errorf("only under the tag: %v", err)
	}
	want := marWant(marTestPkg + "marState (json.Marshaler)")
	if err := strictErr(t, r, reflect.TypeFor[marTagAndPlain]()); err == nil || err.Error() != want {
		t.Errorf("also untagged:\n got  %v\n want %s", err, want)
	}
}

// A tag inside a tagged value leaves the outer hook's decrement pending when
// reflection fails; the guard pins that the counter does not leak into the
// next call or into a sibling field.
func TestStrictMarshalersComponentDepthGuard(t *testing.T) {
	wantValue := marWant(marTestPkg + "marValue (json.Marshaler)")

	nested := reflect.TypeOf(struct {
		F struct {
			G string `json:"g" component:"Y"`
		} `json:"f" component:"X"`
	}{})
	if err := strictErr(t, &reflector.Reflector{}, nested); err == nil || !strings.Contains(err.Error(), "reflects to component") {
		t.Errorf("nested tags: got %v, want the reflects-to-component error", err)
	}

	r := &reflector.Reflector{}
	midWalk := reflect.TypeOf(struct {
		F struct {
			G string `json:"g" component:"a b"`
		} `json:"f" component:"X"`
	}{})
	if err := strictErr(t, r, midWalk); err == nil || !strings.Contains(err.Error(), `component tag: apidoc: invalid component name "a b"`) {
		t.Errorf("error mid-walk: got %v, want the invalid-name error", err)
	}
	if err := strictErr(t, r, reflect.TypeFor[marAfterTag]()); err == nil || err.Error() != wantValue {
		t.Errorf("same Reflector after an error:\n got  %v\n want %s", err, wantValue)
	}

	if err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[marAfterTaggedSlice]()); err == nil || err.Error() != wantValue {
		t.Errorf("sibling after a tagged field:\n got  %v\n want %s", err, wantValue)
	}
}

func TestStrictMarshalersAllAcknowledged(t *testing.T) {
	roots := []reflect.Type{
		reflect.TypeFor[marRoot](), reflect.TypeFor[marSecondRoot](), reflect.TypeFor[marAckHolder](),
		reflect.TypeFor[marTextRoot](), reflect.TypeFor[marTagAndPlain](),
		reflect.TypeFor[marTagOnly](), reflect.TypeFor[marAfterTag](), reflect.TypeFor[marAfterTaggedSlice](),
	}
	acks := map[reflect.Type]bool{}
	for _, v := range []any{
		marRoot{}, marValue{}, marPointer{}, marCode(0), marElem{}, marMapVal{}, PromotedOuter{},
		struct{ MarshalingInner }{}, marAck{}, marText{}, marTextInt(0), marTextJSON{}, marState(""),
	} {
		acks[reflect.TypeOf(v)] = true
	}
	got := walkJSON(t, &reflector.Reflector{Marshalers: acks}, roots...)

	// Acknowledging changes no schema: extra entries for reached plain types,
	// pointers to acknowledged types and unreached codecs leave the bytes alone.
	more := map[reflect.Type]bool{reflect.TypeFor[marEnumColor](): true, reflect.TypeFor[marPtrColor](): true}
	for ack := range acks {
		more[ack], more[reflect.PointerTo(ack)] = true, true
	}
	for _, root := range roots {
		more[root] = true
	}
	if wide := walkJSON(t, &reflector.Reflector{Marshalers: more}, roots...); wide != got {
		t.Errorf("extra acknowledgements change the components:\n got  %s\n want %s", wide, got)
	}
}

// marEnumColor's node takes the string its Enum values share, which is what
// its MarshalJSON writes.
type marEnumColor int

func (marEnumColor) MarshalJSON() ([]byte, error) { return []byte(`"red"`), nil }
func (marEnumColor) Enum() []any                  { return []any{"red", "green"} }

type marEnumColorHolder struct {
	C marEnumColor            `json:"c"`
	M map[string]marEnumColor `json:"m"`
}

// marPtrColor's pointer MarshalJSON is assumed visible at a field reached by
// value, where its node takes the string type.
type marPtrColor int

func (*marPtrColor) MarshalJSON() ([]byte, error) { return []byte(`"red"`), nil }
func (marPtrColor) Enum() []any                   { return []any{"red", "green"} }

type marPtrColorHolder struct {
	C marPtrColor `json:"c"`
}

// marTextPtrColor writes through its value MarshalJSON at every reach; its
// pointer MarshalText is never called by encoding/json.
type marTextPtrColor int

func (marTextPtrColor) MarshalJSON() ([]byte, error)  { return []byte(`"red"`), nil }
func (*marTextPtrColor) MarshalText() ([]byte, error) { return []byte("red"), nil }
func (marTextPtrColor) Enum() []any                   { return []any{"red", "green"} }

type marTextPtrColorHolder struct {
	C marTextPtrColor `json:"c"`
}

// marDescColor is written inline and its Description panics, so behind two
// pointers its node falls back to its kind.
type marDescColor int

func (marDescColor) MarshalJSON() ([]byte, error) { return []byte(`"red"`), nil }
func (marDescColor) Enum() []any                  { return []any{"red", "green"} }
func (marDescColor) Description() string          { panic("no description") }
func (marDescColor) InlineJSONSchema()            {}

type marDescColorDeep struct {
	D **marDescColor `json:"d"`
}

// marPtrOk's codec is hidden at a map value, and its Enum values are of its
// kind: no flip there.
type marPtrOk int

func (*marPtrOk) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }
func (*marPtrOk) UnmarshalJSON([]byte) error   { return nil }
func (marPtrOk) Enum() []any                   { return []any{1, 2} }

type marPtrOkHolder struct {
	M map[string]marPtrOk `json:"m"`
}

// A scalar typed by its Enum values is described as what its MarshalJSON
// writes, so it is not reported as a json.Marshaler and its acknowledgement
// changes nothing; the pointer-codec label, and the report where the flip does
// not apply, stay.
func TestStrictMarshalersEnumFlip(t *testing.T) {
	root := reflect.TypeFor[marEnumColorHolder]()
	if err := strictErr(t, &reflector.Reflector{}, root); err != nil {
		t.Errorf("flipped: %v", err)
	}
	// The flip assumes a pointer; through a value json.Marshal writes the kind.
	wantPtr := marWant(marTestPkg + "marPtrColor (pointer-receiver codec: written as its fields when marshalled through a value)")
	if err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[marPtrColorHolder]()); err == nil || err.Error() != wantPtr {
		t.Errorf("pointer marshaler at a field:\n got  %v\n want %s", err, wantPtr)
	}
	if err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[marTextPtrColorHolder]()); err != nil {
		t.Errorf("value marshaler with a pointer MarshalText at a field: %v", err)
	}
	plain, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{root}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, ack := range []bool{true, false} {
		acked, err := (&reflector.Reflector{
			Marshalers: map[reflect.Type]bool{reflect.TypeFor[marEnumColor](): ack}}).ReflectComponents([]reflect.Type{root}, nil)
		if err != nil {
			t.Errorf("acknowledged %v: %v", ack, err)
		}
		if !reflect.DeepEqual(plain, acked) {
			t.Errorf("acknowledged %v: the entry changes the components", ack)
		}
	}
	// Behind two pointers a tag of the kind or a panicking method makes the
	// field fall back to its kind, which does not describe what MarshalJSON
	// writes.
	for _, root := range []reflect.Type{reflect.TypeFor[efDeepMinimum](), reflect.TypeFor[efDeepItems](),
		reflect.TypeFor[efInlineDeepMinimum](), reflect.TypeFor[efInlineDeepItems](), reflect.TypeFor[marDescColorDeep]()} {
		name := strings.TrimPrefix(root.Field(0).Type.String(), "[]")
		want := marWant(marTestPkg + strings.TrimLeft(name, "*")[len("reflector_test."):] + " (json.Marshaler)")
		if err := strictErr(t, &reflector.Reflector{}, root); err == nil || err.Error() != want {
			t.Errorf("%v, kind fallback behind two pointers:\n got  %v\n want %s", root, err, want)
		}
	}
	want := marWant(marTestPkg + "marPtrOk (pointer-receiver codec in a map value: written as its fields, read by its method)")
	if err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[marPtrOkHolder]()); err == nil || err.Error() != want {
		t.Errorf("hidden at a map value:\n got  %v\n want %s", err, want)
	}
}

// tuHeld reads only a JSON string, through UnmarshalText, and writes its
// kind.
type tuHeld int

func (*tuHeld) UnmarshalText([]byte) error { return errors.New("tuHeld: text") }

// tuHeldArm reaches tuHeld only as the value an interface holds; tuHeldPlain
// reaches it as a field too.
type (
	tuHeldTpl struct {
		X any `json:"x"`
	}
	tuHeldArm  struct{}
	tuHeldRoot struct {
		A tuHeldArm `json:"a"`
	}
	tuHeldPlain struct {
		A tuHeldArm `json:"a"`
		P tuHeld    `json:"p"`
	}
)

func (tuHeldArm) JSONSchemaOneOf() []any { return []any{tuHeldTpl{X: tuHeld(1)}, 1} }

// Decoding into an interface never calls the held value's UnmarshalText, so
// a text unmarshaler held there is read as it is written.
func TestTextUnmarshalerHeld(t *testing.T) {
	const label = "text unmarshaler: written as its kind or fields, read only from a JSON string"
	checkWire(t, nil, reflect.TypeFor[tuHeldTpl](), &tuHeldTpl{X: tuHeld(1)}, `{"x":1}`)
	if err := json.Unmarshal([]byte(`{"x":1}`), &tuHeldTpl{X: tuHeld(1)}); err != nil {
		t.Errorf("decode into the interface: %v", err)
	}
	if err := json.Unmarshal([]byte(`{"p":1}`), &tuHeldPlain{}); err == nil {
		t.Error("decode into the field: no error, want UnmarshalText's refusal of a number")
	}

	if err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[tuHeldRoot]()); err != nil {
		t.Errorf("held only: %v, want no report", err)
	}
	want := marWant(marTestPkg + "tuHeld (" + label + ")")
	if err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[tuHeldPlain]()); err == nil || err.Error() != want {
		t.Errorf("held and plain:\n got  %v\n want %s", err, want)
	}
}
