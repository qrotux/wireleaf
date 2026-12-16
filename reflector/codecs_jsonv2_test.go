//go:build go1.27 && goexperiment.jsonv2

package reflector_test

import (
	"encoding/base64"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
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

// readString reads one JSON value from d and refuses any but a string.
func readString(d *jsontext.Decoder) error {
	v, err := d.ReadValue()
	if err != nil {
		return err
	}
	if v.Kind() != '"' {
		return errors.New("want a JSON string")
	}
	return nil
}

// jfMap writes itself through a pointer MarshalJSONTo and reads only a JSON
// string through a pointer UnmarshalJSONFrom.
type jfMap struct{ X int }

func (*jfMap) MarshalJSONTo(e *jsontext.Encoder) error     { return e.WriteToken(jsontext.String("jf")) }
func (*jfMap) UnmarshalJSONFrom(d *jsontext.Decoder) error { return readString(d) }

// A map value hides the pointer MarshalJSONTo, so it is written from its
// fields, but decoding reads it through UnmarshalJSONFrom.
func TestUnmarshalJSONFromMapValue(t *testing.T) {
	root := reflect.TypeFor[posMap[jfMap]]()
	want := marWant(marTestPkg + "jfMap (" + labelMapValue + ")")
	if err := strictErr(t, &reflector.Reflector{}, root); err == nil || err.Error() != want {
		t.Errorf("strict:\n got  %v\n want %s", err, want)
	}
	const wire = `{"m":{"k":{"X":1}}}`
	checkWire(t, map[reflect.Type]bool{reflect.TypeFor[jfMap](): true}, root, posMap[jfMap]{M: map[string]jfMap{"k": {X: 1}}}, wire)
	if err := json.Unmarshal([]byte(wire), new(posMap[jfMap])); err == nil {
		t.Errorf("json.Unmarshal(%s) succeeded, want UnmarshalJSONFrom to refuse the written fields", wire)
	}
}

// jfList reads itself only from a JSON string, through UnmarshalJSONFrom
// alone; jfOpaque takes that method over through its embed.
type (
	jfList   []int
	jfOpaque struct {
		jfList
		N int `json:"n"`
	}
)

func (*jfList) UnmarshalJSONFrom(d *jsontext.Decoder) error { return readString(d) }

// A struct whose UnmarshalJSONFrom is promoted from an embedded non-struct
// type is read whole by it, so it is {} and never reported.
func TestUnmarshalJSONFromPromotedOpaque(t *testing.T) {
	root := reflect.TypeFor[posField[jfOpaque]]()
	const want = `{"PosFieldJfOpaque":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/jfOpaque"}},"required":["f"]},"jfOpaque":{}}`
	if got := walkJSON(t, nil, root); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if err := strictErr(t, &reflector.Reflector{}, root); err != nil {
		t.Errorf("strict: %v, want no report", err)
	}
	const wire = `{"f":{"n":2}}`
	checkWire(t, nil, root, &posField[jfOpaque]{F: jfOpaque{N: 2}}, wire)
	if err := json.Unmarshal([]byte(wire), new(posField[jfOpaque])); err == nil {
		t.Errorf("json.Unmarshal(%s) succeeded, want the promoted UnmarshalJSONFrom to refuse the fields", wire)
	}
	if err := json.Unmarshal([]byte(`{"f":"s"}`), new(posField[jfOpaque])); err != nil {
		t.Errorf("json.Unmarshal of a string: %v", err)
	}
}

// jfCode writes its kind and reads any JSON value through UnmarshalJSONFrom,
// which encoding/json calls before UnmarshalText.
type jfCode int

func (c *jfCode) UnmarshalJSONFrom(d *jsontext.Decoder) error {
	if _, err := d.ReadValue(); err != nil {
		return err
	}
	*c = 7
	return nil
}
func (*jfCode) UnmarshalText([]byte) error { return errors.New("jfCode: text") }

// UnmarshalJSONFrom reads more than a JSON string, so its UnmarshalText does
// not make the type a text unmarshaler.
func TestUnmarshalJSONFromNotTextUnmarshaler(t *testing.T) {
	root := reflect.TypeFor[posField[jfCode]]()
	if err := strictErr(t, &reflector.Reflector{}, root); err != nil {
		t.Errorf("strict: %v, want no report", err)
	}
	const wire = `{"f":3}`
	checkWire(t, nil, root, &posField[jfCode]{F: 3}, wire)
	var got posField[jfCode]
	if err := json.Unmarshal([]byte(wire), &got); err != nil || got.F != 7 {
		t.Errorf("json.Unmarshal(%s) = %v, F %d; want UnmarshalJSONFrom to read the number", wire, err, got.F)
	}
}
