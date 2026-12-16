package jsonshape

import (
	"encoding/json"
	"reflect"
	"testing"
)

// writerRow pins the Writer per position for the v2-backed and the legacy
// encoding/json: index 0 is a non-addressable position, index 1 an addressable
// one.
type writerRow struct {
	name   string
	v      any
	v2     [2]Writer
	legacy [2]Writer
}

var writerRows = []writerRow{
	{"value MarshalJSON", wVJ{}, [2]Writer{JSONWriter, JSONWriter}, [2]Writer{JSONWriter, JSONWriter}},
	{"pointer MarshalJSON", wPJ{}, [2]Writer{NoWriter, JSONWriter}, [2]Writer{NoWriter, JSONWriter}},
	{"value MarshalText", wVT{}, [2]Writer{TextWriter, TextWriter}, [2]Writer{TextWriter, TextWriter}},
	{"pointer MarshalText", wPT{}, [2]Writer{NoWriter, TextWriter}, [2]Writer{NoWriter, TextWriter}},
	{"value AppendText", wVA{}, [2]Writer{TextWriter, TextWriter}, [2]Writer{NoWriter, NoWriter}},
	{"pointer AppendText", wPA{}, [2]Writer{NoWriter, TextWriter}, [2]Writer{NoWriter, NoWriter}},
	{"MarshalJSON over AppendText", wJA{}, [2]Writer{JSONWriter, JSONWriter}, [2]Writer{JSONWriter, JSONWriter}},
	{"pointer MarshalJSON, value MarshalText", wPJVT{}, [2]Writer{TextWriter, JSONWriter}, [2]Writer{TextWriter, JSONWriter}},
	{"pointer MarshalJSON, value AppendText", wPJVA{}, [2]Writer{TextWriter, JSONWriter}, [2]Writer{NoWriter, JSONWriter}},
}

func TestWriterOracle(t *testing.T) {
	for _, row := range writerRows {
		for i, addressable := range []bool{false, true} {
			want := row.legacy[i]
			if V2() {
				want = row.v2[i]
			}
			name := row.name + "/value"
			if addressable {
				name = row.name + "/addressable"
			}
			t.Run(name, func(t *testing.T) {
				typ := reflect.TypeOf(row.v)
				if got := CodecOf(typ).Writer(addressable); got != want {
					t.Fatalf("Writer = %v, want %v", got, want)
				}
				carrier := row.v
				if addressable {
					carrier = addrOf(row.v)
				}
				out, err := json.Marshal(carrier)
				if err != nil {
					t.Fatal(err)
				}
				marker := byte('{')
				switch want {
				case JSONWriter:
					marker = '['
				case TextWriter:
					marker = '"'
				}
				if out[0] != marker {
					t.Fatalf("json.Marshal wrote %s, want first byte %q", out, marker)
				}
			})
		}
	}
}

func TestCalledKeepsReadMethods(t *testing.T) {
	c := Codec{
		MarshalJSON: PointerMethod, UnmarshalJSON: PointerMethod,
		MarshalText: PointerMethod, UnmarshalText: PointerMethod,
		AppendText: PointerMethod, MarshalJSONTo: PointerMethod, UnmarshalJSONFrom: PointerMethod,
	}
	got := c.Called(false)
	if got.MarshalJSON != NoMethod || got.MarshalText != NoMethod || got.AppendText != NoMethod || got.MarshalJSONTo != NoMethod {
		t.Fatalf("write methods survive a non-addressable position: %+v", got)
	}
	if got.UnmarshalJSON != PointerMethod || got.UnmarshalText != PointerMethod || got.UnmarshalJSONFrom != PointerMethod {
		t.Fatalf("read methods changed: %+v", got)
	}
	if !V2() {
		got = c.Called(true)
		if got.AppendText != NoMethod || got.MarshalJSONTo != NoMethod || got.MarshalJSON != PointerMethod {
			t.Fatalf("legacy build keeps v2-only write methods: %+v", got)
		}
	}
}

type wVJ struct{ N int }

func (wVJ) MarshalJSON() ([]byte, error) { return []byte(`[7]`), nil }

type wPJ struct{ N int }

func (*wPJ) MarshalJSON() ([]byte, error) { return []byte(`[7]`), nil }

type wVT struct{ N int }

func (wVT) MarshalText() ([]byte, error) { return []byte("T"), nil }

type wPT struct{ N int }

func (*wPT) MarshalText() ([]byte, error) { return []byte("T"), nil }

type wVA struct{ N int }

func (wVA) AppendText(b []byte) ([]byte, error) { return append(b, 'T'), nil }

type wPA struct{ N int }

func (*wPA) AppendText(b []byte) ([]byte, error) { return append(b, 'T'), nil }

type wJA struct{ N int }

func (wJA) MarshalJSON() ([]byte, error)        { return []byte(`[7]`), nil }
func (wJA) AppendText(b []byte) ([]byte, error) { return append(b, 'T'), nil }

type wPJVT struct{ N int }

func (*wPJVT) MarshalJSON() ([]byte, error) { return []byte(`[7]`), nil }
func (wPJVT) MarshalText() ([]byte, error)  { return []byte("T"), nil }

type wPJVA struct{ N int }

func (*wPJVA) MarshalJSON() ([]byte, error)       { return []byte(`[7]`), nil }
func (wPJVA) AppendText(b []byte) ([]byte, error) { return append(b, 'T'), nil }

func addrOf(v any) any {
	p := reflect.New(reflect.TypeOf(v))
	p.Elem().Set(reflect.ValueOf(v))
	return p.Interface()
}
