//go:build go1.27 && goexperiment.jsonv2

package jsonshape

import (
	"encoding/json/jsontext"
	"reflect"
	"testing"
)

type ToFrom int

func (ToFrom) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteToken(jsontext.String("to"))
}

func (ToFrom) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	_, err := dec.ReadToken()
	return err
}

type PtrToFrom int

func (*PtrToFrom) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteToken(jsontext.String("to"))
}

func (*PtrToFrom) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	_, err := dec.ReadToken()
	return err
}

type JSONToFrom interface {
	MarshalJSONTo(*jsontext.Encoder) error
	UnmarshalJSONFrom(*jsontext.Decoder) error
}

func TestCodecOfJSONTextMethods(t *testing.T) {
	cases := []struct {
		typ  reflect.Type
		want Method
	}{
		{reflect.TypeFor[ToFrom](), ValueMethod},
		{reflect.TypeFor[PtrToFrom](), PointerMethod},
		{reflect.TypeFor[*PtrToFrom](), ValueMethod},
		{reflect.TypeFor[JSONToFrom](), ValueMethod},
	}
	for _, tc := range cases {
		want := Codec{MarshalJSONTo: tc.want, UnmarshalJSONFrom: tc.want}
		if got := CodecOf(tc.typ); got != want {
			t.Errorf("CodecOf(%v) = %+v, want %+v", tc.typ, got, want)
		}
	}
}

func TestFieldsStringWithMarshalJSONTo(t *testing.T) {
	checkOptions(t, reflect.TypeFor[ToFrom](), "a,string", ToFrom(0), ToFrom(1))
	checkOptions(t, reflect.TypeFor[PtrToFrom](), "a,string", PtrToFrom(0), PtrToFrom(1))
}
