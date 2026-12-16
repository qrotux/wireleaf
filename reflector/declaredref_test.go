package reflector_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/reflector"
)

type (
	drType        struct{}
	drNullable    struct{}
	drClosed      struct{}
	drProps       struct{}
	drAnnotations struct{}
	drAllOf       struct{}
	drHold[T any] struct {
		F T `json:"f"`
	}
)

func (drType) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"$ref":"#/definitions/X","type":"object"}`), nil
}
func (drNullable) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"$ref":"#/definitions/X","type":["object","null"]}`), nil
}
func (drClosed) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"$ref":"#/definitions/X","additionalProperties":false}`), nil
}
func (drProps) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"$ref":"#/definitions/X","properties":{"a":{}}}`), nil
}
func (drAnnotations) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"$ref":"#/definitions/X","description":"d","maxLength":3}`), nil
}
func (drAllOf) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"allOf":[{"$ref":"#/definitions/X"},{"type":"object"}]}`), nil
}

// TestStructuralKeywordBesideDeclaredRef pins that a declared $ref beside a
// structural keyword is refused with the keyword named, while annotations
// and constraint keywords beside it are kept and the allOf fix reflects.
func TestStructuralKeywordBesideDeclaredRef(t *testing.T) {
	const (
		prefix   = `$ref combined with a structural keyword is not representable: `
		nullable = `; for a nullable reference write anyOf [{"$ref":...},{"type":"null"}]`
	)
	fix := func(k string) string {
		return prefix + `"` + k + `"; drop it, or list the $ref and "` + k + `" as allOf arms`
	}
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[drHold[drType]](), fix("type")},
		{reflect.TypeFor[drHold[drNullable]](), fix("type") + nullable},
		{reflect.TypeFor[drHold[drClosed]](), fix("additionalProperties")},
		{reflect.TypeFor[drHold[drProps]](), fix("properties")},
	} {
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err == nil || !strings.HasSuffix(err.Error(), c.want) {
			t.Errorf("%v: err = %v, want it to end with %q", c.root, err, c.want)
		}
	}

	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[drHold[drAnnotations]](), `{"DrHoldDrAnnotations":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/X","maxLength":3,"description":"d"}},"required":["f"]}}`},
		{reflect.TypeFor[drHold[drAllOf]](), `{"DrHoldDrAllOf":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/drAllOf"}},"required":["f"]},"drAllOf":{"allOf":[{"$ref":"#/components/schemas/X"},{"type":"object"}]}}`},
	} {
		out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err != nil {
			t.Errorf("%v: %v", c.root, err)
			continue
		}
		if b, _ := json.Marshal(out); string(b) != c.want {
			t.Errorf("%v:\n got  %s\n want %s", c.root, b, c.want)
		}
	}
}
