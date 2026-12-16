package reflector_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/reflector"
)

// dkMap declares drSchema on a map type, whose object node takes no required
// from a struct's fields.
type dkMap map[string]string

func (dkMap) JSONSchemaBytes() ([]byte, error) { return []byte(drSchema), nil }

type dkPtrHold struct {
	F *drDecl `json:"f"`
}

// TestDeclaredKeyRefused pins that a declared keyword the chosen IR node
// cannot carry is refused, the smallest in sorted order, with the kind named
// and the fix: an allOf arm of its own, an enum's with a type, a nullable
// reference's anyOf, and none for properties.
func TestDeclaredKeyRefused(t *testing.T) {
	const (
		arm        = `; drop it, or list it in an allOf arm of its own`
		typedArm   = `; drop it, or list it with a type in an allOf arm of its own`
		nullable   = `; drop it, or write anyOf [{"$ref":...},{"type":"null"}] for a nullable reference`
		strInt     = `[{"type":"string"},{"type":"integer"}]`
		itemsFalse = `keyword "items" false is not representable; write "maxItems":0 for an array that holds no element`
	)
	msg := func(k, on string) string { return `keyword "` + k + `" is not representable on ` + on }
	t.Cleanup(func() { drSchema = "" })
	for _, c := range []struct {
		root   reflect.Type
		schema string
		want   string
	}{
		{reflect.TypeFor[drDecl](), `{"$ref":"#/definitions/X","required":["a"]}`, msg("required", "a $ref") + arm},
		{reflect.TypeFor[drDecl](), `{"$ref":"#/definitions/X","type":"object"}`, msg("type", "a $ref") + arm},
		{reflect.TypeFor[drDecl](), `{"$ref":"#/definitions/X","type":["object","null"]}`, msg("type", "a $ref") + nullable},
		{reflect.TypeFor[drDecl](), `{"$ref":"#/definitions/X","properties":{"a":{}}}`, msg("properties", "a $ref") + "; drop it"},
		{reflect.TypeFor[drDecl](), `{"$ref":"#/definitions/X","enum":["a"]}`, msg("enum", "a $ref") + typedArm},
		{reflect.TypeFor[drDecl](), `{"$ref":"#/definitions/X","anyOf":` + strInt + `}`, msg("anyOf", "a $ref") + arm},
		{reflect.TypeFor[drDecl](), `{"$ref":"#/definitions/X","type":"object","required":["a"],"items":{"type":"string"}}`, msg("items", "a $ref") + arm},
		{reflect.TypeFor[drDecl](), `{"anyOf":` + strInt + `,"type":"string"}`, msg("type", "anyOf") + arm},
		{reflect.TypeFor[drDecl](), `{"anyOf":` + strInt + `,"required":["a"]}`, msg("required", "anyOf") + arm},
		{reflect.TypeFor[drDecl](), `{"oneOf":` + strInt + `,"type":"string"}`, msg("type", "oneOf") + arm},
		{reflect.TypeFor[drDecl](), `{"allOf":` + strInt + `,"type":["string","null"]}`, msg("type", "allOf") + arm},
		{reflect.TypeFor[drDecl](), `{"enum":["a"],"type":"string","anyOf":[{"type":"string"}]}`, msg("enum", "anyOf") + typedArm},
		{reflect.TypeFor[drDecl](), `{"enum":["a"],"type":"string","required":["a"]}`, msg("required", "an enum") + arm},
		{reflect.TypeFor[drDecl](), `{"type":"string","required":["a"]}`, msg("required", "a scalar") + arm},
		{reflect.TypeFor[drDecl](), `{"type":"string","items":{"type":"string"}}`, msg("items", "a scalar") + arm},
		{reflect.TypeFor[drDecl](), `{"type":"array","items":{"type":"string"},"required":["a"]}`, msg("required", "an array") + arm},
		{reflect.TypeFor[drHold[dkMap]](), `{"type":"object","additionalProperties":{"type":"string"},"required":["a"]}`, msg("required", "an object") + arm},
		{reflect.TypeFor[drDecl](), `{"additionalProperties":{"type":"string"},"items":{"type":"string"}}`, msg("items", "an object") + arm},
		{reflect.TypeFor[drDecl](), `{"type":["integer","null"],"const":null}`, `keyword "const" value null is not supported: a null default or const cannot be written; drop it`},
		{reflect.TypeFor[drDecl](), `{"type":"string","default":null}`, `keyword "default" value null is not supported: a null default or const cannot be written; drop it`},
		{reflect.TypeFor[drDecl](), `{"type":"array","items":false}`, itemsFalse},
		{reflect.TypeFor[drDecl](), `{"items":false}`, itemsFalse},
	} {
		drSchema = c.schema
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err == nil || !strings.HasSuffix(err.Error(), c.want) {
			t.Errorf("%v %s: err = %v, want it to end with %q", c.root, c.schema, err, c.want)
		}
	}
}

// TestDeclaredKeyKept pins that additionalProperties is kept on every kind, a
// $ref included, that a null, an empty list or an empty object reads as
// absent, and that the allOf fix of every refused row reflects.
func TestDeclaredKeyKept(t *testing.T) {
	const strInt = `[{"type":"string"},{"type":"integer"}]`
	held := func(f string) string {
		return `{"DrHoldDrDecl":{"type":"object","properties":{"f":` + f + `},"required":["f"]}}`
	}
	component := func(c string) string {
		return `{"DrHoldDrDecl":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/drDecl"}},"required":["f"]},"drDecl":` + c + `}`
	}
	t.Cleanup(func() { drSchema = "" })
	for _, c := range []struct {
		root   reflect.Type
		schema string
		want   string
	}{
		{reflect.TypeFor[drHold[drDecl]](), `{"$ref":"#/definitions/X","additionalProperties":false}`,
			held(`{"$ref":"#/components/schemas/X","additionalProperties":false}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"$ref":"#/definitions/X","additionalProperties":{"$ref":"#/definitions/Y"}}`,
			held(`{"$ref":"#/components/schemas/X","additionalProperties":{"$ref":"#/components/schemas/Y"}}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"$ref":"#/definitions/X","required":[],"properties":{},"type":null,"enum":[]}`,
			held(`{"$ref":"#/components/schemas/X"}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"type":"array","items":{"type":"string"},"additionalProperties":false}`,
			component(`{"type":"array","items":{"type":"string"},"additionalProperties":false}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"anyOf":` + strInt + `,"additionalProperties":false}`,
			component(`{"anyOf":` + strInt + `,"additionalProperties":false}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"enum":[{"a":1}],"type":"object","additionalProperties":false}`,
			component(`{"type":"object","enum":[{"a":1}],"additionalProperties":false}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"type":"array","items":true}`,
			component(`{"type":"array","items":{}}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"type":"string","additionalProperties":false}`,
			held(`{"type":"string","additionalProperties":false}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"enum":["a"],"type":"string","additionalProperties":false}`,
			component(`{"type":"string","enum":["a"],"additionalProperties":false}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"allOf":[{"$ref":"#/definitions/X"},{"required":["a"]}]}`,
			component(`{"allOf":[{"$ref":"#/components/schemas/X"},{"required":["a"]}]}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"allOf":[{"$ref":"#/definitions/X"},{"enum":["a"],"type":"string"}]}`,
			component(`{"allOf":[{"$ref":"#/components/schemas/X"},{"type":"string","enum":["a"]}]}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"anyOf":[{"$ref":"#/definitions/X"},{"type":"null"}]}`,
			component(`{"anyOf":[{"$ref":"#/components/schemas/X"},{"type":"null","enum":[null]}]}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"allOf":[{"anyOf":` + strInt + `},{"type":"string"}]}`,
			component(`{"allOf":[{"anyOf":` + strInt + `},{"type":"string"}]}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"allOf":[{"anyOf":` + strInt + `},{"required":["a"]}]}`,
			component(`{"allOf":[{"anyOf":` + strInt + `},{"required":["a"]}]}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"allOf":[{"type":"string"},{"required":["a"]}]}`,
			component(`{"allOf":[{"type":"string"},{"required":["a"]}]}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"allOf":[{"type":"array","items":{"type":"string"}},{"required":["a"]}]}`,
			component(`{"allOf":[{"type":"array","items":{"type":"string"}},{"required":["a"]}]}`)},
		{reflect.TypeFor[drHold[dkMap]](), `{"allOf":[{"type":"object","additionalProperties":{"type":"string"}},{"required":["a"]}]}`,
			`{"DrHoldDkMap":{"type":"object","properties":{"f":{"anyOf":[{"$ref":"#/components/schemas/dkMap"},{"type":"null","enum":[null]}]}},"required":["f"]},` +
				`"dkMap":{"allOf":[{"type":"object","additionalProperties":{"type":"string"}},{"required":["a"]}]}}`},
	} {
		drSchema = c.schema
		out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err != nil {
			t.Errorf("%s: %v", c.schema, err)
			continue
		}
		if b, _ := json.Marshal(out); string(b) != c.want {
			t.Errorf("%s:\n got  %s\n want %s", c.schema, b, c.want)
		}
	}
}

// TestDeclaredKeyNullableRef pins that a pointer field to a type declaring a
// $ref with additionalProperties keeps it on the reference arm of the
// nullable anyOf.
func TestDeclaredKeyNullableRef(t *testing.T) {
	t.Cleanup(func() { drSchema = "" })
	drSchema = `{"$ref":"#/definitions/X","additionalProperties":false}`
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[dkPtrHold]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"type":"object","properties":{"f":{"anyOf":[{"$ref":"#/components/schemas/X","additionalProperties":false},{"type":"null","enum":[null]}]}},"required":["f"]}`
	if got := componentJSON(t, out, "dkPtrHold"); got != want {
		t.Errorf("dkPtrHold:\n got  %s\n want %s", got, want)
	}
}
