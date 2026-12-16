package reflector_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

func wantComponent(t *testing.T, out map[string]*apidoc.IRNode, name, want string) {
	t.Helper()
	if got := componentJSON(t, out, name); got != want {
		t.Errorf("%s:\n got  %s\n want %s", name, got, want)
	}
}

type (
	nsEnum      struct{}
	nsPlain     struct{}
	nsEnumDesc  struct{}
	nsPlainDesc struct{}
)

func (nsEnum) JSONSchemaBytes() ([]byte, error)  { return []byte(`{"type":"null","enum":[null]}`), nil }
func (nsPlain) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"null"}`), nil }
func (nsEnumDesc) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"null","enum":[null],"description":"x","title":"t"}`), nil
}
func (nsPlainDesc) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"null","description":"x","title":"t"}`), nil
}

type (
	nsHold[T any] struct {
		F T            `json:"f"`
		E []T          `json:"e"`
		M map[string]T `json:"m"`
		A nsArm[T]     `json:"a"`
	}
	nsArm[T any] struct{}
)

func (nsArm[T]) JSONSchemaOneOf() []any {
	var z T
	return []any{z, ""}
}

// TestNullOnlySpellings pins that a type declaring null alone reflects the
// same whether it spells the enum or not, as a field, an element, a map value
// and a oneOf arm.
func TestNullOnlySpellings(t *testing.T) {
	doc := func(root reflect.Type, name string) string {
		t.Helper()
		out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{root}, nil)
		if err != nil {
			t.Fatalf("%v: %v", root, err)
		}
		b, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(b), name, "X")
	}
	const (
		null = `{"type":"null","enum":[null]}`
		desc = `{"type":"null","enum":[null],"description":"x","title":"t"}`
	)
	for _, c := range []struct {
		enum, plain  reflect.Type
		node, suffix string
	}{
		{reflect.TypeFor[nsHold[nsEnum]](), reflect.TypeFor[nsHold[nsPlain]](), null, ""},
		{reflect.TypeFor[nsHold[nsEnumDesc]](), reflect.TypeFor[nsHold[nsPlainDesc]](), desc, "Desc"},
	} {
		want := `{"NsArmX":{"oneOf":[` + c.node + `,{"type":"string"}]},"NsHoldX":{"type":"object","properties":{` +
			`"f":` + c.node + `,"e":{"type":["array","null"],"items":` + c.node + `},` +
			`"m":{"type":["object","null"],"additionalProperties":` + c.node + `},` +
			`"a":{"$ref":"#/components/schemas/NsArmX"}},"required":["f","e","m","a"]}}`
		if got := doc(c.plain, "NsPlain"+c.suffix); got != want {
			t.Errorf("%v:\n got  %s\n want %s", c.plain, got, want)
		}
		if got := doc(c.enum, "NsEnum"+c.suffix); got != want {
			t.Errorf("%v:\n got  %s\n want %s", c.enum, got, want)
		}
	}
}

type (
	nsRefEnum  struct{}
	nsRefPlain struct{}
)

func (nsRefEnum) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"$ref":"#/components/schemas/X","type":"null","enum":[null]}`), nil
}
func (nsRefPlain) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"$ref":"#/components/schemas/X","type":"null"}`), nil
}

// TestNullOnlyEnumBesideRef pins that the null enum spelling next to a $ref
// stays refused as a structural keyword, while the plain spelling is read as before.
func TestNullOnlyEnumBesideRef(t *testing.T) {
	_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[nsRefEnum]()}, nil)
	const want = "$ref combined with a structural keyword is not representable"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("enum spelling: err = %v, want it to contain %q", err, want)
	}

	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[nsRefPlain]()}, nil)
	if err != nil {
		t.Fatalf("plain spelling: %v", err)
	}
	if b, _ := json.Marshal(out); string(b) != "{}" {
		t.Errorf("plain spelling: got %s, want {}", b)
	}
}
