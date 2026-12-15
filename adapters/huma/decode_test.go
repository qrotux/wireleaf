package huma

import (
	"encoding/json"
	"reflect"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"
)

type decodeName struct {
	Name string `json:"name,omitempty"`
}

type DecodeInner struct {
	Inner string `json:"inner"`
}

type decodeNested struct {
	List []decodeName          `json:"list"`
	Map  map[string]decodeName `json:"map"`
	Ptr  *decodeName           `json:"ptr"`
	DecodeInner
}

type decodeCaseIgnore struct {
	Ign  string `json:"ign,case:ignore"`
	Name string `json:"name"`
}

// decodeOpaque keeps the bytes its UnmarshalJSON receives.
type decodeOpaque struct{ raw string }

func (o *decodeOpaque) UnmarshalJSON(b []byte) error {
	o.raw = string(b)
	return nil
}

type decodeOpaqueHolder struct {
	Custom decodeOpaque    `json:"custom"`
	Raw    json.RawMessage `json:"raw"`
	Any    any             `json:"any"`
	Name   string          `json:"name"`
}

type decodeTree struct {
	Kids []decodeTree `json:"kids"`
	Pad  string       `json:"pad"`
}

// deepTreeBody nests depth decodeTree objects, with innerKey on the innermost.
func deepTreeBody(depth int, innerKey string) []byte {
	pad := strings.Repeat("p", 200)
	var b strings.Builder
	for range depth {
		b.WriteString(`{"pad":"` + pad + `","kids":[`)
	}
	b.WriteString(`{"` + innerKey + `":"x"}`)
	for range depth {
		b.WriteString(`]}`)
	}
	return []byte(b.String())
}

func decodeInto[T any](t *testing.T, in string) T {
	t.Helper()
	var v T
	if err := unmarshalBody([]byte(in), &v); err != nil {
		t.Fatalf("unmarshalBody(%s): %v", in, err)
	}
	return v
}

func TestUnmarshalBodyIgnoresMiscasedKey(t *testing.T) {
	if got := decodeInto[decodeName](t, `{"NAME":"toolong"}`); got.Name != "" {
		t.Errorf(`{"NAME":"toolong"}: Name = %q, want ""`, got.Name)
	}
	if got := decodeInto[decodeName](t, `{"name":"ok"}`); got.Name != "ok" {
		t.Errorf(`{"name":"ok"}: Name = %q, want "ok"`, got.Name)
	}
}

func TestUnmarshalBodyNested(t *testing.T) {
	got := decodeInto[decodeNested](t, `{"list":[{"NAME":"l"}],"map":{"k":{"NAME":"m"}},"ptr":{"NAME":"p"},"INNER":"i"}`)
	want := decodeNested{List: []decodeName{{}}, Map: map[string]decodeName{"k": {}}, Ptr: &decodeName{}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("mis-cased keys: got %+v, want %+v", got, want)
	}

	got = decodeInto[decodeNested](t, `{"list":[{"name":"l"}],"map":{"k":{"name":"m"}},"ptr":{"name":"p"},"inner":"i"}`)
	want = decodeNested{
		List:        []decodeName{{Name: "l"}},
		Map:         map[string]decodeName{"k": {Name: "m"}},
		Ptr:         &decodeName{Name: "p"},
		DecodeInner: DecodeInner{Inner: "i"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("exact keys: got %+v, want %+v", got, want)
	}
}

func TestUnmarshalBodyEscapedKey(t *testing.T) {
	if got := decodeInto[decodeName](t, `{"\u006eame":"x"}`); got.Name != "x" {
		t.Errorf(`escaped "name": Name = %q, want "x"`, got.Name)
	}
	if got := decodeInto[decodeName](t, `{"\u004eAME":"x"}`); got.Name != "" {
		t.Errorf(`escaped "NAME": Name = %q, want ""`, got.Name)
	}
}

func TestUnmarshalBodyDuplicateKeys(t *testing.T) {
	if got := decodeInto[decodeName](t, `{"name":"a","name":"b"}`); got.Name != "b" {
		t.Errorf("duplicate exact keys: Name = %q, want the last one", got.Name)
	}
	// Pins that a later mis-cased duplicate does not overwrite the exact key.
	if got := decodeInto[decodeName](t, `{"name":"a","NAME":"b"}`); got.Name != "a" {
		t.Errorf("exact then mis-cased key: Name = %q, want %q", got.Name, "a")
	}
}

func TestUnmarshalBodyCaseIgnoreField(t *testing.T) {
	got := decodeInto[decodeCaseIgnore](t, `{"IGN":"y","NAME":"z"}`)
	if want := (decodeCaseIgnore{Ign: "y"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestUnmarshalBodyOpaqueTypes(t *testing.T) {
	raw := `{ "NAME" : "r" }`
	got := decodeInto[decodeOpaqueHolder](t, `{"custom":{"NAME":"c"},"raw":`+raw+`,"any":{"NAME":"a"},"NAME":"x"}`)
	if got.Custom.raw != `{"NAME":"c"}` {
		t.Errorf("UnmarshalJSON received %s", got.Custom.raw)
	}
	if string(got.Raw) != raw {
		t.Errorf("RawMessage = %s, want %s", got.Raw, raw)
	}
	if want := map[string]any{"NAME": "a"}; !reflect.DeepEqual(got.Any, want) {
		t.Errorf("any = %#v, want %#v", got.Any, want)
	}
	if got.Name != "" {
		t.Errorf(`Name = %q, want ""`, got.Name)
	}
}

func TestUnmarshalBodyErrorMatchesStdlib(t *testing.T) {
	for _, in := range []string{
		`{"name":`,
		`{"name":"a"} x`,
		`{"name":1}`,
		`{"NAME":"x","name":1}`,
		`[{"name":"a"}]`,
	} {
		var got, want decodeName
		gotErr := unmarshalBody([]byte(in), &got)
		wantErr := json.Unmarshal([]byte(in), &want)
		if gotErr == nil || wantErr == nil {
			t.Fatalf("%s: unmarshalBody error %v, json.Unmarshal error %v, want both non-nil", in, gotErr, wantErr)
		}
		if gotErr.Error() != wantErr.Error() {
			t.Errorf("%s: error %q, want %q", in, gotErr, wantErr)
		}
	}
}

func TestUnmarshalBodyAny(t *testing.T) {
	in := `{"name":"a","NAME":"b","n":1.50,"list":[{"Name":null}]}`
	var got, want any
	if err := unmarshalBody([]byte(in), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(in), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

// Pins that the cost of unmarshalBody stays within a constant factor of
// json.Unmarshal on a body whose nesting depth the client chooses; a walk that
// rescans each nested value grows with size times depth.
func TestUnmarshalBodyDeepRecursiveBodyIsLinear(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(64 << 20))
	const depth = 4000
	body := deepTreeBody(depth, "PAD")
	if len(body) > 1<<20 {
		t.Fatalf("body is %d bytes, over huma's default 1 MB limit", len(body))
	}

	var want decodeTree
	if err := json.Unmarshal(deepTreeBody(depth, "pad"), &want); err != nil {
		t.Fatal(err)
	}
	inner := &want
	for len(inner.Kids) > 0 {
		inner = &inner.Kids[0]
	}
	inner.Pad = ""

	timed := func(decode func([]byte, any) error) time.Duration {
		start := time.Now()
		var got decodeTree
		if err := decode(body, &got); err != nil {
			t.Fatal(err)
		}
		return time.Since(start)
	}
	base := min(timed(json.Unmarshal), timed(json.Unmarshal), timed(json.Unmarshal))
	limit := max(50*base, 500*time.Millisecond)
	cost := timed(unmarshalBody)
	for range 2 {
		if cost <= limit {
			break
		}
		cost = min(cost, timed(unmarshalBody))
	}
	if cost > limit {
		t.Errorf("unmarshalBody took %v on a %d-byte body nested %d deep, json.Unmarshal %v", cost, len(body), depth, base)
	}

	var got decodeTree
	if err := unmarshalBody(body, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Error("decoded tree differs from json.Unmarshal's with the innermost key dropped")
	}
}

// Pins that the cost per key of unmarshalBody does not grow with the number of
// fields: a wide struct gets a body of unmatched keys, within a constant
// factor of json.Unmarshal.
func TestUnmarshalBodyWideStructIsLinear(t *testing.T) {
	const width, keys = 60, 160000
	fields := make([]reflect.StructField, width)
	for i := range fields {
		fields[i] = reflect.StructField{
			Name: "F" + strconv.Itoa(i),
			Type: reflect.TypeFor[int](),
			Tag:  reflect.StructTag(`json:"f` + strconv.Itoa(i) + `"`),
		}
	}
	wide := reflect.StructOf(fields)
	last := `"f` + strconv.Itoa(width-1) + `":1`
	body := []byte("{" + strings.Repeat(`"A":0,`, keys) + last + "}")
	if len(body) > 1<<20 {
		t.Fatalf("body is %d bytes, over huma's default 1 MB limit", len(body))
	}

	timed := func(decode func([]byte, any) error) (time.Duration, reflect.Value) {
		v := reflect.New(wide)
		start := time.Now()
		if err := decode(body, v.Interface()); err != nil {
			t.Fatal(err)
		}
		return time.Since(start), v.Elem()
	}
	base := time.Duration(1<<63 - 1)
	for range 3 {
		d, _ := timed(json.Unmarshal)
		base = min(base, d)
	}
	limit := max(10*base, 50*time.Millisecond)
	cost, got := timed(unmarshalBody)
	for range 2 {
		if cost <= limit {
			break
		}
		d, _ := timed(unmarshalBody)
		cost = min(cost, d)
	}
	if cost > limit {
		t.Errorf("unmarshalBody took %v on %d unmatched keys into %d fields, json.Unmarshal %v", cost, keys, width, base)
	}
	for i := range width - 1 {
		if got.Field(i).Int() != 0 {
			t.Fatalf("field %d = %d, want 0", i, got.Field(i).Int())
		}
	}
	if got.Field(width-1).Int() != 1 {
		t.Errorf("exact key %s did not decode", last)
	}
}
