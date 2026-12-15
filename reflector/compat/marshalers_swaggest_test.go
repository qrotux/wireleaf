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

// marWant is the exact marshaler-check error for entries already in report
// order.
func marWant(entries ...string) string {
	return "reflector: unacknowledged marshalers: " + strconv.Itoa(len(entries)) +
		" type(s) are reflected from their Go fields or kind, which may not match the bytes their codec methods write or read;" +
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
	if err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[marExcluded]()); err != nil {
		t.Fatal(err)
	}
}
