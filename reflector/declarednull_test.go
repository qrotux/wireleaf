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

// TestNullTypeBesideRefIsRefused pins that a null type next to a $ref is
// refused with the nullable-reference fix, in the enum spelling and the plain one.
func TestNullTypeBesideRefIsRefused(t *testing.T) {
	const want = `keyword "type" is not representable on a $ref; drop it, or write anyOf [{"$ref":...},{"type":"null"}] for a nullable reference`
	for _, root := range []reflect.Type{reflect.TypeFor[nsRefEnum](), reflect.TypeFor[nsRefPlain]()} {
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{root}, nil)
		if err == nil || !strings.HasSuffix(err.Error(), want) {
			t.Errorf("%v: err = %v, want it to end with %q", root, err, want)
		}
	}
}

// naNull declares null alone with a keyword that keeps it a definition, and
// naCode a string enum that admits null.
type (
	naNull  struct{}
	naCode  string
	naOneOf struct{}
	naNV    struct {
		N naNull  `json:"n"`
		V naOneOf `json:"v"`
	}
	naVN struct {
		V naOneOf `json:"v"`
		N naNull  `json:"n"`
	}
	naV struct {
		V naOneOf `json:"v"`
	}
	naN struct {
		N naNull `json:"n"`
	}
)

func (naNull) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"null","maxLength":3}`), nil }
func (naCode) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["string","null"],"enum":["a","b"]}`), nil
}
func (naOneOf) JSONSchemaOneOf() []any { return []any{naNull{}, naCode("")} }

// TestExposerNullArmEveryOrder pins that a JSONSchemaOneOf $ref arm to a
// null-only definition is the null arm in every root and field order, whether
// or not anything outside the arms reaches the definition, so the other arm's
// reference to a definition that admits null stays unwrapped.
func TestExposerNullArmEveryOrder(t *testing.T) {
	limitStack(t)
	reflector.DisableRootSort(t)
	const (
		ref    = `{"$ref":"#/components/schemas/`
		code   = `"naCode":{"type":"string","enum":["a","b"]},`
		shared = `"naNull":{"type":"null","enum":[null],"maxLength":3},` +
			`"naOneOf":{"oneOf":[` + ref + `naNull"},` + ref + `naCode"}]}`
		nv = `{"type":"object","properties":{"n":` + ref + `naNull"},"v":` + ref + `naOneOf"}},"required":["n","v"]}`
		vn = `{"type":"object","properties":{"v":` + ref + `naOneOf"},"n":` + ref + `naNull"}},"required":["v","n"]}`
		v  = `{"type":"object","properties":{"v":` + ref + `naOneOf"}},"required":["v"]}`
		n  = `{"type":"object","properties":{"n":` + ref + `naNull"}},"required":["n"]}`
	)
	for _, c := range []struct {
		roots []reflect.Type
		want  string
	}{
		{roots(reflect.TypeFor[naNV]()), `{` + code + `"naNV":` + nv + `,` + shared + `}`},
		{roots(reflect.TypeFor[naVN]()), `{` + code + shared + `,"naVN":` + vn + `}`},
		{roots(reflect.TypeFor[naV]()), `{` + code + shared + `,"naV":` + v + `}`},
		{roots(reflect.TypeFor[naV](), reflect.TypeFor[naN]()), `{` + code + `"naN":` + n + `,` + shared + `,"naV":` + v + `}`},
		{roots(reflect.TypeFor[naNV](), reflect.TypeFor[naVN](), reflect.TypeFor[naV]()),
			`{` + code + `"naNV":` + nv + `,` + shared + `,"naV":` + v + `,"naVN":` + vn + `}`},
	} {
		for _, rs := range permutations(c.roots) {
			out, err := reflectWith(t, &reflector.Reflector{}, rs...)
			if err != nil {
				t.Fatalf("%v: %v", rs, err)
			}
			if got := jsonOf(t, out); got != c.want {
				t.Errorf("%v:\n got  %s\n want %s", rs, got, c.want)
			}
		}
	}
}

type (
	naArmInt struct{}
	naNot    struct{}
	naTpl    struct {
		A naArmInt `json:"a"`
		N naNot    `json:"n"`
	}
)

func (naArmInt) JSONSchemaOneOf() []any { return []any{naCode(""), 1} }
func (naNot) JSONSchemaNot() any        { return naCode("") }

// TestTemplateOnlyRefAdmitsNull pins that an arm or a not whose template is
// the only reach of a definition that admits null wraps its reference: the
// placing pass, not the census, builds that definition.
func TestTemplateOnlyRefAdmitsNull(t *testing.T) {
	const (
		ref  = `{"$ref":"#/components/schemas/`
		code = `{"anyOf":[` + ref + `naCode"},{"type":"null","enum":[null]}]}`
		want = `{"naArmInt":{"oneOf":[` + code + `,{"type":"integer","format":"int64"}]},` +
			`"naCode":{"type":"string","enum":["a","b"]},"naNot":{"type":"object","not":` + code + `},` +
			`"naTpl":{"type":"object","properties":{"a":` + ref + `naArmInt"},"n":` + ref + `naNot"}},"required":["a","n"]}}`
	)
	if got := walkJSON(t, &reflector.Reflector{}, reflect.TypeFor[naTpl]()); got != want {
		t.Errorf("\n got  %s\n want %s", got, want)
	}
}
