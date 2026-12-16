//go:build go1.27 && goexperiment.jsonv2

package reflector_test

import (
	"encoding/base64"
	"encoding/json/jsontext"
	"reflect"
	"testing"

	"github.com/qrotux/wireleaf/reflector"
)

// jtOnly writes itself through MarshalJSONTo alone, doubling A so that the
// bytes show the method ran.
type jtOnly struct {
	A int `json:"a"`
}

func (j jtOnly) MarshalJSONTo(e *jsontext.Encoder) error {
	for _, tok := range []jsontext.Token{jsontext.BeginObject, jsontext.String("a"), jsontext.Int(int64(2 * j.A)), jsontext.EndObject} {
		if err := e.WriteToken(tok); err != nil {
			return err
		}
	}
	return nil
}

// jtBytes is a byte slice whose MarshalJSONTo, which encoding/json prefers to
// its MarshalText, writes the base64 string.
type jtBytes []byte

func (b jtBytes) MarshalJSONTo(e *jsontext.Encoder) error {
	return e.WriteToken(jsontext.String(base64.StdEncoding.EncodeToString(b)))
}
func (jtBytes) MarshalText() ([]byte, error) { return []byte("text"), nil }

// jtList writes itself through MarshalJSONTo; jtOpaque takes that method over
// through its embed.
type (
	jtList   []int
	jtOpaque struct {
		jtList
		N int `json:"n"`
	}
)

func (jtList) MarshalJSONTo(e *jsontext.Encoder) error { return e.WriteToken(jsontext.String("jt")) }

// A struct whose MarshalJSONTo is promoted from an embedded non-struct type is
// written whole by it, so it is {} and never reported.
func TestMarshalJSONToPromotedOpaque(t *testing.T) {
	root := reflect.TypeFor[posField[jtOpaque]]()
	const want = `{"PosFieldJtOpaque":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/jtOpaque"}},"required":["f"]},"jtOpaque":{}}`
	if got := walkJSON(t, nil, root); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if err := strictErr(t, &reflector.Reflector{}, root); err != nil {
		t.Errorf("strict: %v, want no report", err)
	}
	checkWire(t, nil, root, &posField[jtOpaque]{F: jtOpaque{jtList: jtList{1}, N: 2}}, `{"f":"jt"}`)
}

func TestMarshalJSONToOnlyIsMarshaler(t *testing.T) {
	typ := reflect.TypeFor[jtOnly]()
	want := marWant(marTestPkg + "jtOnly (" + labelMarshaler + ")")
	if err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[posField[jtOnly]]()); err == nil || err.Error() != want {
		t.Errorf("strict:\n got  %v\n want %s", err, want)
	}
	acks := map[reflect.Type]bool{typ: true}
	const goShape = `{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}`
	out, err := reflectWith(t, &reflector.Reflector{Marshalers: acks}, typ)
	if err != nil {
		t.Fatal(err)
	}
	if got := componentJSON(t, out, "jtOnly"); got != goShape {
		t.Errorf("jtOnly:\n got  %s\n want %s", got, goShape)
	}
	checkWire(t, acks, reflect.TypeFor[posField[jtOnly]](), &posField[jtOnly]{F: jtOnly{A: 1}}, `{"f":{"a":2}}`)
	checkWire(t, acks, reflect.TypeFor[posMap[jtOnly]](), posMap[jtOnly]{M: map[string]jtOnly{"k": {A: 1}}}, `{"m":{"k":{"a":2}}}`)
}

func TestMarshalJSONToBeatsMarshalText(t *testing.T) {
	typ := reflect.TypeFor[jtBytes]()
	want := marWant(marTestPkg + "jtBytes (" + labelMarshaler + ")")
	if err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[posField[jtBytes]]()); err == nil || err.Error() != want {
		t.Errorf("strict:\n got  %v\n want %s", err, want)
	}
	acks := map[reflect.Type]bool{typ: true}
	const str64 = `{"type":"string","contentEncoding":"base64"}`
	out, err := reflectWith(t, &reflector.Reflector{Marshalers: acks}, reflect.TypeFor[posField[jtBytes]]())
	if err != nil {
		t.Fatal(err)
	}
	if got := componentJSON(t, out, "jtBytes"); got != str64 {
		t.Errorf("jtBytes:\n got  %s\n want %s", got, str64)
	}
	checkWire(t, acks, reflect.TypeFor[posField[jtBytes]](), &posField[jtBytes]{F: jtBytes{1, 2}}, `{"f":"AQI="}`)
	checkWire(t, acks, reflect.TypeFor[posMap[jtBytes]](), posMap[jtBytes]{M: map[string]jtBytes{"k": {1, 2}}}, `{"m":{"k":"AQI="}}`)
}
