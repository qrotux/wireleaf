package reflector_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/qrotux/wireleaf/reflector"
)

// The mfZ types are inline structs and named slices and maps with a pointer
// MarshalText that hold one another, a shape whose map-value forms the walk
// once rebuilt inside one another at every inline expansion.
type mfZT0 struct {
	F0_0 map[string][2]mfZNS0 `json:"f0_0"`
	F1_1 [1]mfZNS1            `json:"f1_1"`
	F2_2 []struct{ A mfZT2 }  `json:"f2_2"`
	F3_3 [1]mfZT3             `json:"f3_3"`
	F4_4 [1]mfZT4             `json:"f4_4"`
	N    int                  `json:"n"`
}

func (mfZT0) InlineJSONSchema() {}

type mfZT1 struct {
	F0_0 map[string][]mfZT0 `json:"f0_0"`
	F1_1 map[string]mfZNM1  `json:"f1_1"`
	F3_2 []*mfZT3           `json:"f3_2"`
	N    int                `json:"n"`
}

func (mfZT1) InlineJSONSchema() {}

type mfZT2 struct {
	F0_0 []map[string]mfZT0 `json:"f0_0"`
	F1_1 mfZNM1             `json:"f1_1"`
	F2_2 map[string]mfZNS2  `json:"f2_2"`
	F3_3 map[string]mfZNS3  `json:"f3_3"`
}

func (mfZT2) InlineJSONSchema() {}

type mfZT3 struct {
	F0_0 map[string]*mfZT0 `json:"f0_0"`
	F1_1 map[string]mfZNM1 `json:"f1_1"`
	F2_2 map[string]mfZNM2 `json:"f2_2"`
	F3_3 map[string]mfZNS3 `json:"f3_3"`
	F4_4 *[1]mfZT4         `json:"f4_4"`
}

func (mfZT3) InlineJSONSchema() {}

type mfZT4 struct {
	F1_0 mfZNM1   `json:"f1_0"`
	F3_1 []mfZNS3 `json:"f3_1"`
	F4_2 []mfZT4  `json:"f4_2"`
}

func (mfZT4) InlineJSONSchema() {}

type mfZNS0 []mfZT0

func (*mfZNS0) MarshalText() ([]byte, error) { return []byte(`x`), nil }

type mfZNM0 map[string]mfZT0

func (*mfZNM0) MarshalText() ([]byte, error) { return []byte(`x`), nil }

type mfZNS1 []mfZT1

func (*mfZNS1) MarshalText() ([]byte, error) { return []byte(`x`), nil }

type mfZNM1 map[string]mfZT1

func (*mfZNM1) MarshalText() ([]byte, error) { return []byte(`x`), nil }

type mfZNS2 []mfZT2

func (*mfZNS2) MarshalText() ([]byte, error) { return []byte(`x`), nil }

type mfZNM2 map[string]mfZT2

func (*mfZNM2) MarshalText() ([]byte, error) { return []byte(`x`), nil }

type mfZNS3 []mfZT3

func (*mfZNS3) MarshalText() ([]byte, error) { return []byte(`x`), nil }

type mfZNM3 map[string]mfZT3

func (*mfZNM3) MarshalText() ([]byte, error) { return []byte(`x`), nil }

type mfZH0 struct {
	V *mfZT0 `json:"v"`
}
type mfZH1 struct {
	V mfZT2 `json:"v"`
}

// The mfD types each write text through a pointer only and hold every one of
// them as a map value, where each is written as its fields.
type (
	mfD0 struct {
		M0 map[string]mfD0 `json:"m0"`
		M1 map[string]mfD1 `json:"m1"`
		M2 map[string]mfD2 `json:"m2"`
		M3 map[string]mfD3 `json:"m3"`
		M4 map[string]mfD4 `json:"m4"`
		M5 map[string]mfD5 `json:"m5"`
		M6 map[string]mfD6 `json:"m6"`
		M7 map[string]mfD7 `json:"m7"`
		M8 map[string]mfD8 `json:"m8"`
		M9 map[string]mfD9 `json:"m9"`
	}
	mfD1 struct {
		M0 map[string]mfD0 `json:"m0"`
		M1 map[string]mfD1 `json:"m1"`
		M2 map[string]mfD2 `json:"m2"`
		M3 map[string]mfD3 `json:"m3"`
		M4 map[string]mfD4 `json:"m4"`
		M5 map[string]mfD5 `json:"m5"`
		M6 map[string]mfD6 `json:"m6"`
		M7 map[string]mfD7 `json:"m7"`
		M8 map[string]mfD8 `json:"m8"`
		M9 map[string]mfD9 `json:"m9"`
	}
	mfD2 struct {
		M0 map[string]mfD0 `json:"m0"`
		M1 map[string]mfD1 `json:"m1"`
		M2 map[string]mfD2 `json:"m2"`
		M3 map[string]mfD3 `json:"m3"`
		M4 map[string]mfD4 `json:"m4"`
		M5 map[string]mfD5 `json:"m5"`
		M6 map[string]mfD6 `json:"m6"`
		M7 map[string]mfD7 `json:"m7"`
		M8 map[string]mfD8 `json:"m8"`
		M9 map[string]mfD9 `json:"m9"`
	}
	mfD3 struct {
		M0 map[string]mfD0 `json:"m0"`
		M1 map[string]mfD1 `json:"m1"`
		M2 map[string]mfD2 `json:"m2"`
		M3 map[string]mfD3 `json:"m3"`
		M4 map[string]mfD4 `json:"m4"`
		M5 map[string]mfD5 `json:"m5"`
		M6 map[string]mfD6 `json:"m6"`
		M7 map[string]mfD7 `json:"m7"`
		M8 map[string]mfD8 `json:"m8"`
		M9 map[string]mfD9 `json:"m9"`
	}
	mfD4 struct {
		M0 map[string]mfD0 `json:"m0"`
		M1 map[string]mfD1 `json:"m1"`
		M2 map[string]mfD2 `json:"m2"`
		M3 map[string]mfD3 `json:"m3"`
		M4 map[string]mfD4 `json:"m4"`
		M5 map[string]mfD5 `json:"m5"`
		M6 map[string]mfD6 `json:"m6"`
		M7 map[string]mfD7 `json:"m7"`
		M8 map[string]mfD8 `json:"m8"`
		M9 map[string]mfD9 `json:"m9"`
	}
	mfD5 struct {
		M0 map[string]mfD0 `json:"m0"`
		M1 map[string]mfD1 `json:"m1"`
		M2 map[string]mfD2 `json:"m2"`
		M3 map[string]mfD3 `json:"m3"`
		M4 map[string]mfD4 `json:"m4"`
		M5 map[string]mfD5 `json:"m5"`
		M6 map[string]mfD6 `json:"m6"`
		M7 map[string]mfD7 `json:"m7"`
		M8 map[string]mfD8 `json:"m8"`
		M9 map[string]mfD9 `json:"m9"`
	}
	mfD6 struct {
		M0 map[string]mfD0 `json:"m0"`
		M1 map[string]mfD1 `json:"m1"`
		M2 map[string]mfD2 `json:"m2"`
		M3 map[string]mfD3 `json:"m3"`
		M4 map[string]mfD4 `json:"m4"`
		M5 map[string]mfD5 `json:"m5"`
		M6 map[string]mfD6 `json:"m6"`
		M7 map[string]mfD7 `json:"m7"`
		M8 map[string]mfD8 `json:"m8"`
		M9 map[string]mfD9 `json:"m9"`
	}
	mfD7 struct {
		M0 map[string]mfD0 `json:"m0"`
		M1 map[string]mfD1 `json:"m1"`
		M2 map[string]mfD2 `json:"m2"`
		M3 map[string]mfD3 `json:"m3"`
		M4 map[string]mfD4 `json:"m4"`
		M5 map[string]mfD5 `json:"m5"`
		M6 map[string]mfD6 `json:"m6"`
		M7 map[string]mfD7 `json:"m7"`
		M8 map[string]mfD8 `json:"m8"`
		M9 map[string]mfD9 `json:"m9"`
	}
	mfD8 struct {
		M0 map[string]mfD0 `json:"m0"`
		M1 map[string]mfD1 `json:"m1"`
		M2 map[string]mfD2 `json:"m2"`
		M3 map[string]mfD3 `json:"m3"`
		M4 map[string]mfD4 `json:"m4"`
		M5 map[string]mfD5 `json:"m5"`
		M6 map[string]mfD6 `json:"m6"`
		M7 map[string]mfD7 `json:"m7"`
		M8 map[string]mfD8 `json:"m8"`
		M9 map[string]mfD9 `json:"m9"`
	}
	mfD9 struct {
		M0 map[string]mfD0 `json:"m0"`
		M1 map[string]mfD1 `json:"m1"`
		M2 map[string]mfD2 `json:"m2"`
		M3 map[string]mfD3 `json:"m3"`
		M4 map[string]mfD4 `json:"m4"`
		M5 map[string]mfD5 `json:"m5"`
		M6 map[string]mfD6 `json:"m6"`
		M7 map[string]mfD7 `json:"m7"`
		M8 map[string]mfD8 `json:"m8"`
		M9 map[string]mfD9 `json:"m9"`
	}
	mfDH struct {
		M map[string]mfD0 `json:"m"`
	}
)

func (*mfD0) MarshalText() ([]byte, error) { return []byte("d"), nil }
func (*mfD1) MarshalText() ([]byte, error) { return []byte("d"), nil }
func (*mfD2) MarshalText() ([]byte, error) { return []byte("d"), nil }
func (*mfD3) MarshalText() ([]byte, error) { return []byte("d"), nil }
func (*mfD4) MarshalText() ([]byte, error) { return []byte("d"), nil }
func (*mfD5) MarshalText() ([]byte, error) { return []byte("d"), nil }
func (*mfD6) MarshalText() ([]byte, error) { return []byte("d"), nil }
func (*mfD7) MarshalText() ([]byte, error) { return []byte("d"), nil }
func (*mfD8) MarshalText() ([]byte, error) { return []byte("d"), nil }
func (*mfD9) MarshalText() ([]byte, error) { return []byte("d"), nil }

// TestMapFormCost pins that a map-value form is built once per pass, however
// many other map-value forms reach it: without that the build count grows
// with the factorial of the types that reach one another.
func TestMapFormCost(t *testing.T) {
	limitStack(t)
	zAcks := map[reflect.Type]bool{}
	for _, a := range []reflect.Type{
		reflect.TypeFor[mfZNM0](), reflect.TypeFor[mfZNM1](), reflect.TypeFor[mfZNM2](), reflect.TypeFor[mfZNM3](),
		reflect.TypeFor[mfZNS0](), reflect.TypeFor[mfZNS1](), reflect.TypeFor[mfZNS2](), reflect.TypeFor[mfZNS3](),
		reflect.TypeFor[mfZT0](), reflect.TypeFor[mfZT1](), reflect.TypeFor[mfZT2](), reflect.TypeFor[mfZT3](), reflect.TypeFor[mfZT4](),
	} {
		zAcks[a] = true
	}
	for _, c := range []struct {
		name  string
		r     *reflector.Reflector
		roots []reflect.Type
	}{
		{"inline and named codecs", &reflector.Reflector{Marshalers: zAcks}, roots(reflect.TypeFor[mfZH0](), reflect.TypeFor[mfZH1]())},
		{"inline and named codecs, reversed", &reflector.Reflector{Marshalers: zAcks}, roots(reflect.TypeFor[mfZH1](), reflect.TypeFor[mfZH0]())},
		{"dense pointer codecs", nil, roots(reflect.TypeFor[mfDH]())},
	} {
		start := time.Now()
		if _, err := reflectWith(t, c.r, c.roots...); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if d := time.Since(start); d > time.Second {
			t.Errorf("%s took %v, want well under 1s", c.name, d)
		}
	}
}
