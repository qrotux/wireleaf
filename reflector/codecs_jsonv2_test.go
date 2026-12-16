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
