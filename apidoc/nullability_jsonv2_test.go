//go:build go1.27 && goexperiment.jsonv2

package apidoc

import (
	"encoding/json"
	"encoding/json/jsontext"
	"reflect"
	"testing"
)

// nullJSONToTextSlice writes null through MarshalJSONTo, which encoding/json
// calls before MarshalText.
type nullJSONToTextSlice []int

func (nullJSONToTextSlice) MarshalText() ([]byte, error) { return []byte("t"), nil }

func (nullJSONToTextSlice) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteToken(jsontext.Null)
}

type jsonToFixture struct {
	F *nullJSONToTextSlice `json:"f,omitempty"`
}

// Pins that a slice with MarshalText and MarshalJSONTo is optional and nullable:
// the nil pointer is absent, a pointer to it is written by MarshalJSONTo.
func TestNullabilityPointerToJSONToMatchesEncodingJSON(t *testing.T) {
	f, _ := reflect.TypeFor[jsonToFixture]().FieldByName("F")
	if got := DefaultNullability(f); got != VerdictOptionalNull {
		t.Errorf("verdict %v, want %v", got, VerdictOptionalNull)
	}
	b, err := json.Marshal(jsonToFixture{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{}`; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
	if b, err = json.Marshal(jsonToFixture{F: new(nullJSONToTextSlice)}); err != nil {
		t.Fatal(err)
	}
	if got, want := string(b), `{"f":null}`; got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

// wrongJSONTo has MarshalJSONTo with a *jsontext.Decoder, which encoding/json
// does not call.
type wrongJSONTo []int

func (wrongJSONTo) MarshalJSONTo(*jsontext.Decoder) error { return nil }

func TestHasJSONToChecksTheParameterType(t *testing.T) {
	if hasJSONTo(reflect.TypeFor[wrongJSONTo]()) {
		t.Error("hasJSONTo accepts MarshalJSONTo(*jsontext.Decoder)")
	}
	if !hasJSONTo(reflect.TypeFor[nullJSONToTextSlice]()) {
		t.Error("hasJSONTo rejects MarshalJSONTo(*jsontext.Encoder)")
	}
}
