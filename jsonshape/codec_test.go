package jsonshape

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

type VM struct{ N int }

func (VM) MarshalJSON() ([]byte, error) { return []byte(`"J"`), nil }
func (*VM) UnmarshalJSON([]byte) error  { return nil }

type PT struct{ N int }

func (*PT) MarshalText() ([]byte, error) { return []byte("T"), nil }
func (*PT) UnmarshalText([]byte) error   { return nil }

type Mixed struct{ N int }

func (*Mixed) MarshalJSON() ([]byte, error) { return []byte(`"J"`), nil }
func (Mixed) MarshalText() ([]byte, error)  { return []byte("T"), nil }

type Promoted struct {
	VM
	M int
}

type PromotedPtr struct {
	PT
	M int
}

type DupA struct{}

func (DupA) MarshalJSON() ([]byte, error) { return []byte(`"J"`), nil }

type DupB struct{}

func (DupB) MarshalJSON() ([]byte, error) { return []byte(`"J"`), nil }

type Dup struct {
	DupA
	DupB
	N int
}

type Plain struct{ N int }

type AppendOnly struct{ N int }

func (AppendOnly) AppendText(b []byte) ([]byte, error) { return append(b, "app"...), nil }

func TestCodecOfMethods(t *testing.T) {
	type want struct{ mj, uj, mt, ut Method }
	cases := []struct {
		name string
		v    any
		want want
	}{
		{"value MarshalJSON", VM{}, want{mj: ValueMethod, uj: PointerMethod}},
		{"pointer MarshalText", PT{}, want{mt: PointerMethod, ut: PointerMethod}},
		{"mixed receivers", Mixed{}, want{mj: PointerMethod, mt: ValueMethod}},
		{"promoted value method", Promoted{}, want{mj: ValueMethod, uj: PointerMethod}},
		{"promoted pointer method", PromotedPtr{}, want{mt: PointerMethod, ut: PointerMethod}},
		{"same method from two embeds", Dup{}, want{}},
		{"pointer type", &PT{}, want{mt: ValueMethod, ut: ValueMethod}},
		{"no methods", Plain{}, want{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := CodecOf(reflect.TypeOf(tc.v))
			got := want{c.MarshalJSON, c.UnmarshalJSON, c.MarshalText, c.UnmarshalText}
			if got != tc.want {
				t.Fatalf("CodecOf = %+v, want %+v", got, tc.want)
			}
			if c.AppendText != NoMethod || c.MarshalJSONTo != NoMethod || c.UnmarshalJSONFrom != NoMethod {
				t.Fatalf("v2 methods reported on a type without them: %+v", c)
			}
			crossCheckWrite(t, tc.v, c)
		})
	}
}

// crossCheckWrite compares the write methods of c with what json.Marshal does
// at four positions: only a ValueMethod is visible at the non-addressable map
// value position, and MarshalJSON wins over MarshalText.
func crossCheckWrite(t *testing.T, v any, c Codec) {
	t.Helper()
	typ := reflect.TypeOf(v)
	val := reflect.New(typ).Elem()
	if typ.Kind() == reflect.Pointer {
		val.Set(reflect.New(typ.Elem()))
	} else {
		val.Set(reflect.ValueOf(v))
	}

	slice := reflect.MakeSlice(reflect.SliceOf(typ), 1, 1)
	slice.Index(0).Set(val)
	m := reflect.MakeMap(reflect.MapOf(reflect.TypeOf(""), typ))
	m.SetMapIndex(reflect.ValueOf("k"), val)

	positions := []struct {
		name        string
		carrier     any
		addressable bool
		wrap        func(string) string
	}{
		{"value", val.Interface(), false, func(s string) string { return s }},
		{"pointer", nil, true, func(s string) string { return s }},
		{"slice element", slice.Interface(), true, func(s string) string { return "[" + s + "]" }},
		{"map value", m.Interface(), false, func(s string) string { return `{"k":` + s + `}` }},
	}
	p := reflect.New(typ)
	p.Elem().Set(val)
	positions[1].carrier = p.Interface()

	visible := func(m Method, addressable bool) bool {
		return m == ValueMethod || (addressable && m == PointerMethod)
	}
	for _, pos := range positions {
		out, err := json.Marshal(pos.carrier)
		if err != nil {
			t.Fatalf("%s: json.Marshal: %v", pos.name, err)
		}
		got := string(out)
		switch {
		case visible(c.MarshalJSON, pos.addressable):
			if want := pos.wrap(`"J"`); got != want {
				t.Errorf("%s: got %s, want %s (MarshalJSON %v)", pos.name, got, want, c.MarshalJSON)
			}
		case visible(c.MarshalText, pos.addressable):
			if want := pos.wrap(`"T"`); got != want {
				t.Errorf("%s: got %s, want %s (MarshalText %v)", pos.name, got, want, c.MarshalText)
			}
		default:
			if strings.Contains(got, `"J"`) || strings.Contains(got, `"T"`) {
				t.Errorf("%s: %s went through a codec method CodecOf does not report", pos.name, got)
			}
		}
	}
}

func TestV2MatchesMarshal(t *testing.T) {
	if got := CodecOf(reflect.TypeOf(AppendOnly{})).AppendText; got != ValueMethod {
		t.Fatalf("AppendText = %v, want ValueMethod", got)
	}

	out, err := json.Marshal(AppendOnly{})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	wroteString := len(out) > 0 && out[0] == '"'
	if V2() != wroteString {
		t.Fatalf("V2() = %v, but json.Marshal(AppendOnly{}) = %s", V2(), out)
	}

	keyed := reflect.MakeMap(reflect.TypeFor[map[AppendOnly]int]())
	keyed.SetMapIndex(reflect.ValueOf(AppendOnly{N: 1}), reflect.ValueOf(1))
	_, err = json.Marshal(keyed.Interface())
	if (err == nil) != V2() {
		t.Fatalf("V2() = %v, but marshalling a map keyed by AppendOnly gave err = %v", V2(), err)
	}
}
