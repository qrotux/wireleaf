package compat

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/reflector"
)

type marExposer struct {
	A int `json:"a"`
}

func (marExposer) JSONSchema() (jsonschema.Schema, error) {
	var s jsonschema.Schema
	s.AddType(jsonschema.String)
	return s, nil
}

func (marExposer) MarshalJSON() ([]byte, error) { return []byte(`"e"`), nil }

type marExcluded struct {
	T  time.Time        `json:"t"`
	PT *time.Time       `json:"pt"`
	D  jsonschema.Date  `json:"d"`
	PD *jsonschema.Date `json:"pd"`
	R  json.RawMessage  `json:"r"`
	M  json.Marshaler   `json:"m"`
	E  marExposer       `json:"e"`
}

// marTestPkg is the package path the report names this package's types under.
const marTestPkg = "github.com/qrotux/wireleaf/reflector/compat."

// marWant is the exact StrictMarshalers error for entries already in report
// order.
func marWant(entries ...string) string {
	return "reflector: StrictMarshalers: " + strconv.Itoa(len(entries)) +
		" type(s) write their own JSON but are reflected from their Go fields, which may not match the bytes they write;" +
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

func TestStrictMarshalersExclusions(t *testing.T) {
	if err := strictErr(t, &reflector.Reflector{StrictMarshalers: true}, reflect.TypeFor[marExcluded]()); err != nil {
		t.Fatal(err)
	}
}

// TestStrictMarshalersOffByDefault holds the swaggest-typed root of the
// reflector's test of the same name; no type under it needs acknowledging.
func TestStrictMarshalersOffByDefault(t *testing.T) {
	roots := []reflect.Type{reflect.TypeFor[marExcluded]()}
	off, err := (&reflector.Reflector{}).ReflectComponents(roots, nil)
	if err != nil {
		t.Fatalf("zero Reflector: %v", err)
	}
	strict, err := (&reflector.Reflector{StrictMarshalers: true}).ReflectComponents(roots, nil)
	if err != nil {
		t.Fatalf("strict: %v", err)
	}
	if !reflect.DeepEqual(off, strict) {
		t.Fatal("StrictMarshalers changes the reflected components")
	}
}
