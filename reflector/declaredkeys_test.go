package reflector_test

import (
	"encoding/json"
	"reflect"
	"slices"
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
		enumElems  = `enum on an array or object lists values of another JSON type; put the enum on its elements with items.enum or additionalProperties.enum`
		itemsFalse = `keyword "items" false is not representable; write "maxItems":0 for an array that holds no element`
		noValues   = `keyword "enum" lists no values, so it admits none; list the values it admits, or drop it`
		noTypes    = `keyword "type" lists no types, which JSON Schema 2020-12 does not allow; list at least one, or drop it`
	)
	msg := func(k, on string) string { return `keyword "` + k + `" is not representable on ` + on }
	noSchemas := func(k string) string {
		return `keyword "` + k + `" lists no schemas, which JSON Schema 2020-12 does not allow; list at least one, or drop it`
	}
	multiType := func(kind string) string {
		return `keyword "type" lists another type beside "` + kind + `", which one node cannot carry; declare "type":"` + kind + `", or list each type in an anyOf arm of its own`
	}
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
		{reflect.TypeFor[drHold[dkTypelessInlineStruct]](), `{"type":"string","required":["a"]}`, msg("required", "a scalar") + arm},
		{reflect.TypeFor[drDecl](), `{"type":"string","items":{"type":"string"}}`, msg("items", "a scalar") + arm},
		{reflect.TypeFor[drDecl](), `{"type":"array","items":{"type":"string"},"required":["a"]}`, msg("required", "an array") + arm},
		{reflect.TypeFor[drHold[dkMap]](), `{"type":"object","additionalProperties":{"type":"string"},"required":["a"]}`, msg("required", "an object") + arm},
		{reflect.TypeFor[drDecl](), `{"additionalProperties":{"type":"string"},"items":{"type":"string"}}`, msg("items", "an object") + arm},
		{reflect.TypeFor[drDecl](), `{"type":["integer","null"],"const":null}`, `keyword "const" value null is not supported: a null default or const cannot be written; drop it`},
		{reflect.TypeFor[drDecl](), `{"type":"string","default":null}`, `keyword "default" value null is not supported: a null default or const cannot be written; drop it`},
		{reflect.TypeFor[drDecl](), `{"type":"array","items":false}`, itemsFalse},
		{reflect.TypeFor[drDecl](), `{"items":false}`, itemsFalse},
		{reflect.TypeFor[drDecl](), `{"type":"array","items":{"type":"string"},"enum":["a"]}`, enumElems},
		{reflect.TypeFor[drDecl](), `{"type":["array","null"],"enum":["a"]}`, enumElems},
		{reflect.TypeFor[drDecl](), `{"type":"object","enum":["a"]}`, enumElems},
		{reflect.TypeFor[drDecl](), `{"allOf":[{"type":"array","items":{"type":"string"}},{"enum":["a"],"type":"array"}]}`, enumElems},
		{reflect.TypeFor[drDecl](), `{"type":"string","enum":[]}`, noValues},
		{reflect.TypeFor[drDecl](), `{"$ref":"#/definitions/X","enum":[]}`, noValues},
		{reflect.TypeFor[drDecl](), `{"enum":[]}`, noValues},
		{reflect.TypeFor[drDecl](), `{"type":"array","items":{"type":"string","enum":[]}}`, noValues},
		{reflect.TypeFor[drDecl](), `{"type":"string","anyOf":[]}`, noSchemas("anyOf")},
		{reflect.TypeFor[drDecl](), `{"oneOf":[]}`, noSchemas("oneOf")},
		{reflect.TypeFor[drDecl](), `{"allOf":[],"not":{"type":"string"}}`, noSchemas("allOf")},
		{reflect.TypeFor[drDecl](), `{"type":[]}`, noTypes},
		{reflect.TypeFor[drDecl](), `{"type":["object","string"],"properties":{"a":{"type":"string"}}}`, multiType("object")},
		{reflect.TypeFor[drDecl](), `{"type":["object","array"]}`, multiType("object")},
		{reflect.TypeFor[drDecl](), `{"type":["string","array","null"],"items":{"type":"string"}}`, multiType("array")},
		{reflect.TypeFor[drHold[dkMap]](), `{"type":["object","string"],"additionalProperties":{"type":"string"}}`, multiType("object")},
	} {
		drSchema = c.schema
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err == nil || !strings.HasSuffix(err.Error(), c.want) {
			t.Errorf("%v %s: err = %v, want it to end with %q", c.root, c.schema, err, c.want)
		}
	}
}

// TestTypelessDeclarationEmptyListRefused pins that an empty arms or type
// list anywhere inside a typeless declaration, which is carried verbatim, is
// refused with the typed path's text, as JSON Schema 2020-12 requires one
// element.
func TestTypelessDeclarationEmptyListRefused(t *testing.T) {
	const tail = `, which JSON Schema 2020-12 does not allow; list at least one, or drop it`
	t.Cleanup(func() { drSchema = "" })
	for schema, want := range map[string]string{
		`{"minLength":1,"not":{"anyOf":[]}}`:       `keyword "anyOf" lists no schemas`,
		`{"not":{"items":{"oneOf":[]}}}`:           `keyword "oneOf" lists no schemas`,
		`{"not":{"properties":{"a":{"type":[]}}}}`: `keyword "type" lists no types`,
		`{"not":{"allOf":[{"allOf":[]}]}}`:         `keyword "allOf" lists no schemas`,
	} {
		drSchema = schema
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[drDecl]()}, nil)
		if want = "reflector: drDecl: " + want + tail; err == nil || err.Error() != want {
			t.Errorf("%s: err = %v, want %s", schema, err, want)
		}
	}
}

type (
	dkInlineRequired     string
	dkInlineRequiredHold struct {
		E dkInlineRequired `json:"e"`
	}
)

func (dkInlineRequired) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"string","required":["a"]}`), nil
}
func (dkInlineRequired) InlineJSONSchema() {}

// TestInlineDeclarationRefused pins that a declaration an inline type's node
// refuses at a plain field reach fails the call, as its definition's would,
// rather than the type being described without its methods.
func TestInlineDeclarationRefused(t *testing.T) {
	t.Cleanup(func() { drSchema = "" })
	for _, c := range []struct {
		schema string
		root   reflect.Type
		want   string
	}{
		{"", reflect.TypeFor[dkInlineRequiredHold](), `reflector: dkInlineRequiredHold.e: keyword "required" is not representable on a scalar; drop it, or list it in an allOf arm of its own`},
		{`{"additionalProperties":{"type":"string"}}`, reflect.TypeFor[dkEnumObject](), `reflector: dkEnumObject.h: field A (property "a") produced no schema`},
	} {
		drSchema = c.schema
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err == nil || err.Error() != c.want {
			t.Errorf("%v: err = %v, want %s", c.root, err, c.want)
		}
	}
}

// TestDeclaredTupleItemsRefused pins that draft-7's tuple-form items, which
// JSON Schema 2020-12 does not allow, is refused with the 2020-12 spelling
// named: on a typed array through an opaque component, inside a typeless
// declaration in place.
func TestDeclaredTupleItemsRefused(t *testing.T) {
	t.Cleanup(func() { drSchema = "" })
	for schema, want := range map[string]string{
		`{"type":"array","items":[{"type":"string"}]}`: `tuple-form "items" is not representable; JSON Schema 2020-12 writes a tuple as "prefixItems", which only an opaque fragment carries: ` +
			`add the schema with Components.Add(<Name>, apidoc.RawFragment(...)) and reference it as "#/definitions/<Name>"`,
		`{"not":{"items":[{"type":"string"}]}}`: `keyword "items" lists a tuple of schemas, draft-7's form, which JSON Schema 2020-12 does not allow; ` +
			`write the tuple as "prefixItems", and an "additionalItems" schema beside it as "items"`,
		`{"not":{"items":[]}}`: `keyword "items" lists an empty tuple, draft-7's form, which JSON Schema 2020-12 does not allow; ` +
			`drop it, and write an "additionalItems" schema beside it as "items"`,
	} {
		drSchema = schema
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[drDecl]()}, nil)
		if want = "reflector: drDecl: " + want; err == nil || err.Error() != want {
			t.Errorf("%s: err = %v, want %s", schema, err, want)
		}
	}
}

// TestDeclaredKeyKept pins that additionalProperties is kept on every kind, a
// $ref included, that a null, an empty list or an empty object reads as
// absent, and that the allOf fix of the refused $ref, anyOf, enum, scalar,
// array and map rows reflects.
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
		{reflect.TypeFor[drHold[drDecl]](), `{"$ref":"#/definitions/X","required":[],"properties":{},"type":null,"enum":null}`,
			held(`{"$ref":"#/components/schemas/X"}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"not":{},"const":[],"default":{},"x-a":[],"required":[],"examples":[]}`,
			component(`{"const":[],"default":{},"not":{},"x-a":[]}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"minLength":1,"not":null}`, component(`{"minLength":1}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"not":{"enum":[]}}`, component(`{"not":{"enum":[]}}`)},
		{reflect.TypeFor[drHold[dkMap]](), `{"anyOf":[{"type":"object","additionalProperties":{"type":"string"}},{"type":"string"}]}`,
			`{"DrHoldDkMap":{"type":"object","properties":{"f":{"anyOf":[{"$ref":"#/components/schemas/dkMap"},{"type":"null","enum":[null]}]}},"required":["f"]},` +
				`"dkMap":{"anyOf":[{"type":"object","additionalProperties":{"type":"string"}},{"type":"string"}]}}`},
		{reflect.TypeFor[drHold[drDecl]](), `{"type":"array","items":{"type":"string"},"additionalProperties":false}`,
			component(`{"type":"array","items":{"type":"string"},"additionalProperties":false}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"anyOf":` + strInt + `,"additionalProperties":false}`,
			component(`{"anyOf":` + strInt + `,"additionalProperties":false}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"enum":[{"a":1}],"type":"object","additionalProperties":false}`,
			component(`{"type":"object","enum":[{"a":1}],"additionalProperties":false}`)},
		{reflect.TypeFor[drHold[drDecl]](), `{"type":"array","enum":[["a"]]}`,
			component(`{"type":"array","enum":[["a"]]}`)},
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

// TestAnyKindIsWhatAnnotationsRead pins that the keywords every node carries
// are the ones ingestAnnotations reads, and that every keyword swaggest
// decodes is carried by some kind or refused as outside the typed IR.
func TestAnyKindIsWhatAnnotationsRead(t *testing.T) {
	samples := map[string]any{
		"const": "x", "contentEncoding": "x", "contentMediaType": "x", "default": "x", "deprecated": true,
		"description": "x", "examples": []any{"x"}, "exclusiveMaximum": 1.0, "exclusiveMinimum": 1.0,
		"format": "x", "maxItems": 1.0, "maxLength": 1.0, "maxProperties": 1.0, "maximum": 1.0,
		"minItems": 1.0, "minLength": 1.0, "minProperties": 1.0, "minimum": 1.0, "multipleOf": 1.0,
		"pattern": "x", "readOnly": true, "title": "x", "uniqueItems": true, "writeOnly": true,
	}
	anyKind := map[string]bool{}
	for _, k := range reflector.AnyKindKeys() {
		anyKind[k] = true
		if k == "additionalProperties" || k == "not" {
			continue
		}
		v, ok := samples[k]
		if !ok {
			t.Errorf("no sample for %q", k)
			continue
		}
		b, err := reflector.Annotated(map[string]any{k: v})
		if err != nil || !strings.Contains(string(b), `"`+k+`":`) {
			t.Errorf("%q: ingestAnnotations gives %s, %v", k, b, err)
		}
	}
	kinds := []string{"$ref", "allOf", "anyOf", "enum", "items", "oneOf", "properties", "required", "type"}
	outside := []string{"$comment", "$id", "$schema", "additionalItems", "contains", "definitions", "dependencies",
		"else", "if", "patternProperties", "propertyNames", "then"}
	for _, k := range append(reflector.DecodedKeys(), "writeOnly", "deprecated") {
		if !anyKind[k] && !slices.Contains(kinds, k) && !slices.Contains(outside, k) {
			t.Errorf("%q is neither carried nor refused", k)
		}
	}
}

type (
	// dkInlineEnum is inline with its enum, so a ref tag replaces the enum.
	dkInlineEnum string
	dkRefOnEnum  struct {
		F dkInlineEnum `json:"f" ref:"X"`
	}
	dkRefOnItems struct {
		F []string `json:"f" ref:"X"`
	}
	dkRefOnProps struct {
		F struct {
			Q int `json:"q"`
		} `json:"f" ref:"X"`
	}
	dkItemsRefOnEnum struct {
		F []dkInlineEnum `json:"f" items.ref:"X"`
	}
	dkBlankRefEnum struct {
		_ struct{} `ref:"X"`
	}
	dkRefOnMap struct {
		F map[string]int `json:"f" ref:"X"`
	}
	// dkBlankClosedRef's blank field writes a $ref and closes it.
	dkBlankClosedRef struct {
		_ struct{} `ref:"#/definitions/X" additionalProperties:"false" minProperties:"1" description:"d"`
	}
	dkBlankRefArms struct {
		_ struct{} `ref:"X"`
	}
)

func (dkInlineEnum) Enum() []any              { return []any{"a"} }
func (dkInlineEnum) InlineJSONSchema()        {}
func (dkBlankRefEnum) Enum() []any            { return []any{"a"} }
func (dkBlankRefArms) JSONSchemaOneOf() []any { return []any{"", 0} }

// TestRefCannotCarryKeyword pins that a $ref a ref tag writes, or a type's own
// $ref, refuses a keyword it would drop with the keyword, its source and a fix
// that works named.
func TestRefCannotCarryKeyword(t *testing.T) {
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[dkRefOnEnum](), `dkRefOnEnum.f: keyword "enum" of the schema tag ref replaces is not representable on its $ref; drop the tag`},
		{reflect.TypeFor[dkRefOnItems](), `dkRefOnItems.f: keyword "items" of the schema tag ref replaces is not representable on its $ref; drop the tag`},
		{reflect.TypeFor[dkRefOnProps](), `dkRefOnProps.f: keyword "properties" of the schema tag ref replaces is not representable on its $ref; drop the tag`},
		{reflect.TypeFor[dkRefOnMap](), `dkRefOnMap.f: keyword "additionalProperties" of the schema tag ref replaces is not representable on its $ref; drop the tag`},
		{reflect.TypeFor[dkItemsRefOnEnum](), `dkItemsRefOnEnum.f.items: keyword "enum" from reflector_test.dkInlineEnum.Enum is not representable on the $ref of tag items.ref; drop the tag or the method`},
		{reflect.TypeFor[dkBlankRefEnum](), `dkBlankRefEnum: keyword "enum" from reflector_test.dkBlankRefEnum.Enum is not representable on a $ref; drop the method or the ref tag`},
		{reflect.TypeFor[dkBlankRefArms](), `dkBlankRefArms: keyword "oneOf" from reflector_test.dkBlankRefArms.JSONSchemaOneOf is not representable on a $ref; drop the method or the ref tag`},
	} {
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err == nil || err.Error() != "reflector: "+c.want {
			t.Errorf("%v: err = %v, want reflector: %s", c.root, err, c.want)
		}
	}

	// A blank field's additionalProperties tag is kept beside the $ref its ref
	// tag writes, with the other keywords tagged there.
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[drHold[dkBlankClosedRef]]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"type":"object","properties":{"f":{"$ref":"#/components/schemas/X","minProperties":1,"additionalProperties":false,"description":"d"}},"required":["f"]}`
	if got := componentJSON(t, out, "DrHoldDkBlankClosedRef"); got != want {
		t.Errorf("DrHoldDkBlankClosedRef:\n got  %s\n want %s", got, want)
	}
}

type (
	// dkTypelessStruct declares its fields' properties with no type.
	dkTypelessStruct struct {
		A string `json:"a"`
	}
	// dkTypelessInline is drSchema built inline where it is held.
	dkTypelessInline     struct{}
	dkTypelessInlineHold struct {
		F *dkTypelessInline `json:"f"`
	}
	dkTypelessHold struct {
		P *drDecl  `json:"p"`
		E []drDecl `json:"e"`
	}
)

func (dkTypelessStruct) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"properties":{"a":{"type":"string"}}}`), nil
}
func (dkTypelessInline) JSONSchemaBytes() ([]byte, error) { return []byte(drSchema), nil }
func (dkTypelessInline) InlineJSONSchema()                {}

// TestTypelessDeclarationStaysTypeless pins that a declaration whose
// additionalProperties, items or properties picks its kind keeps no type, the
// allOf fix of a refused items included, and that its null is what it admits:
// held inline under a pointer it stays as declared, since a typeless object or
// array admits null already, while a typed one widens.
func TestTypelessDeclarationStaysTypeless(t *testing.T) {
	t.Cleanup(func() { drSchema = "" })
	component := func(c string) string {
		return `{"DrHoldDrDecl":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/drDecl"}},"required":["f"]},"drDecl":` + c + `}`
	}
	for _, c := range []struct{ schema, want string }{
		{`{"additionalProperties":{"type":"integer"}}`, component(`{"additionalProperties":{"type":"integer"}}`)},
		{`{"additionalProperties":false}`, component(`{"additionalProperties":false}`)},
		{`{"items":{"type":"string"}}`, component(`{"items":{"type":"string"}}`)},
		{`{"allOf":[{"type":"string"},{"items":{"type":"string"}}]}`, component(`{"allOf":[{"type":"string"},{"items":{"type":"string"}}]}`)},
		{`{"allOf":[{"$ref":"#/definitions/X"},{"items":{"type":"string"}}]}`, component(`{"allOf":[{"$ref":"#/components/schemas/X"},{"items":{"type":"string"}}]}`)},
		{`{"allOf":[{"type":"object"},{"items":{"type":"string"}}]}`, component(`{"allOf":[{"type":"object"},{"items":{"type":"string"}}]}`)},
	} {
		drSchema = c.schema
		out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[drHold[drDecl]]()}, nil)
		if err != nil {
			t.Errorf("%s: %v", c.schema, err)
			continue
		}
		if b, _ := json.Marshal(out); string(b) != c.want {
			t.Errorf("%s:\n got  %s\n want %s", c.schema, b, c.want)
		}
	}

	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[dkTypelessStruct]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := componentJSON(t, out, "dkTypelessStruct"), `{"properties":{"a":{"type":"string"}},"required":["a"]}`; got != want {
		t.Errorf("dkTypelessStruct:\n got  %s\n want %s", got, want)
	}

	for _, c := range []struct{ schema, inline, held string }{
		{`{"additionalProperties":{"type":"integer"}}`, `{"additionalProperties":{"type":"integer"}}`, `{"$ref":"#/components/schemas/drDecl"}`},
		{`{"items":{"type":"string"}}`, `{"items":{"type":"string"}}`, `{"$ref":"#/components/schemas/drDecl"}`},
		{`{"type":"object","additionalProperties":{"type":"integer"}}`, `{"type":["object","null"],"additionalProperties":{"type":"integer"}}`, `{"$ref":"#/components/schemas/drDecl"}`},
		{`{"type":["object","null"],"additionalProperties":{"type":"integer"}}`, `{"type":["object","null"],"additionalProperties":{"type":"integer"}}`,
			`{"anyOf":[{"$ref":"#/components/schemas/drDecl"},{"type":"null","enum":[null]}]}`},
	} {
		drSchema = c.schema
		out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[dkTypelessInlineHold](), reflect.TypeFor[dkTypelessHold]()}, nil)
		if err != nil {
			t.Errorf("%s: %v", c.schema, err)
			continue
		}
		if got, want := componentJSON(t, out, "dkTypelessInlineHold"), `{"type":"object","properties":{"f":`+c.inline+`},"required":["f"]}`; got != want {
			t.Errorf("%s inline:\n got  %s\n want %s", c.schema, got, want)
		}
		// A pointer property's null is the policy's, on a reference to either;
		// an element's is the definition's own.
		want := `{"type":"object","properties":{"p":{"anyOf":[{"$ref":"#/components/schemas/drDecl"},{"type":"null","enum":[null]}]},` +
			`"e":{"type":["array","null"],"items":` + c.held + `}},"required":["p","e"]}`
		if got := componentJSON(t, out, "dkTypelessHold"); got != want {
			t.Errorf("%s held:\n got  %s\n want %s", c.schema, got, want)
		}
	}
}

type (
	dkTypelessRefStruct struct {
		A string `json:"a"`
	}
	dkTypelessInlineStruct struct {
		A string `json:"a"`
	}
	dkTypelessTagAP struct {
		H dkTypelessInline `json:"h" additionalProperties.minLength:"1"`
	}
	dkTypelessTagItems struct {
		H dkTypelessInline `json:"h" items.minLength:"1"`
	}
	dkTypelessTagAPEnum struct {
		H dkTypelessInline `json:"h" additionalProperties.enum:"a"`
	}
	dkTypelessTagExample struct {
		H dkTypelessInline `json:"h" items.example:"a"`
	}
	dkTypelessTagRefAP struct {
		H drDecl `json:"h" additionalProperties.minLength:"1"`
	}
	dkTypelessTagRefItems struct {
		H *drDecl `json:"h" items.minLength:"1"`
	}
	dkTypelessTagStructAP struct {
		H dkTypelessInlineStruct `json:"h" additionalProperties.minLength:"1"`
	}
	dkTypelessTagStructItems struct {
		H dkTypelessRefStruct `json:"h" items.minLength:"1"`
	}
	dkTypelessTagNestedItems struct {
		H []dkTypelessInline `json:"h" items.items.minLength:"1"`
	}
	dkTypelessTagNestedAP struct {
		H []dkTypelessInline `json:"h" items.additionalProperties.minLength:"1"`
	}
)

func (dkTypelessRefStruct) JSONSchemaBytes() ([]byte, error)    { return []byte(drSchema), nil }
func (dkTypelessInlineStruct) JSONSchemaBytes() ([]byte, error) { return []byte(drSchema), nil }
func (dkTypelessInlineStruct) InlineJSONSchema()                {}

// TestTypelessDeclarationRefusesMissingElementTag pins that an element tag
// naming an element a typeless object or array declaration lacks is refused
// as on the typed declaration, inline, behind a $ref and nested.
func TestTypelessDeclarationRefusesMissingElementTag(t *testing.T) {
	t.Cleanup(func() { drSchema = "" })
	notApplied := func(root, key, kind string) string {
		return `reflector: ` + root + `.h: tag ` + key + ` does not apply to ` + kind + `, the JSON type the field is written as`
	}
	for _, c := range []struct {
		schema string
		root   reflect.Type
		key    string
		kind   string
	}{
		{`{"items":{"type":"string"}}`, reflect.TypeFor[dkTypelessTagAP](), "additionalProperties.minLength", "an array"},
		{`{"items":{"type":"string"}}`, reflect.TypeFor[dkTypelessTagAPEnum](), "additionalProperties.enum", "an array"},
		{`{"items":{"type":"string"}}`, reflect.TypeFor[dkTypelessTagRefAP](), "additionalProperties.minLength", "an array"},
		{`{"items":{"type":"string"}}`, reflect.TypeFor[dkTypelessTagStructAP](), "additionalProperties.minLength", "an array"},
		{`{"items":{"type":"string"}}`, reflect.TypeFor[dkTypelessTagNestedAP](), "items.additionalProperties.minLength", "an array"},
		{`{"additionalProperties":{"type":"string"}}`, reflect.TypeFor[dkTypelessTagItems](), "items.minLength", "an object"},
		{`{"additionalProperties":{"type":"string"}}`, reflect.TypeFor[dkTypelessTagExample](), "items.example", "an object"},
		{`{"additionalProperties":{"type":"string"}}`, reflect.TypeFor[dkTypelessTagRefItems](), "items.minLength", "an object"},
		{`{"additionalProperties":{"type":"string"}}`, reflect.TypeFor[dkTypelessTagNestedItems](), "items.items.minLength", "an object"},
		{`{"properties":{"a":{"type":"string"}}}`, reflect.TypeFor[dkTypelessTagItems](), "items.minLength", "an object"},
		{`{"properties":{"a":{"type":"string"}}}`, reflect.TypeFor[dkTypelessTagAP](), "additionalProperties.minLength", "an object"},
		{`{"properties":{"a":{"type":"string"}}}`, reflect.TypeFor[dkTypelessTagStructAP](), "additionalProperties.minLength", "an object"},
		{`{"properties":{"a":{"type":"string"}}}`, reflect.TypeFor[dkTypelessTagStructItems](), "items.minLength", "an object"},
	} {
		drSchema = c.schema
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if want := notApplied(c.root.Name(), c.key, c.kind); err == nil || err.Error() != want {
			t.Errorf("%s %v: err = %v, want %s", c.schema, c.root, err, want)
		}
	}
}

type (
	dkEnumObject struct {
		H dkTypelessInlineStruct `json:"h" enum:"[{\"a\":\"x\"}]"`
	}
	dkEnumObjectPtr struct {
		H *dkTypelessInlineStruct `json:"h" enum:"[{\"a\":\"x\"}]"`
	}
	dkEnumMap struct {
		H dkTypelessInline `json:"h" enum:"[{\"a\":\"x\"}]"`
	}
	dkEnumArray struct {
		H dkTypelessInline `json:"h" enum:"[[\"a\"]]"`
	}
	dkEnumText struct {
		H dkTypelessInline `json:"h" enum:"a"`
	}
	dkEnumTextStruct struct {
		H dkTypelessInlineStruct `json:"h" enum:"a"`
	}
	dkEnumItemsText struct {
		H []dkTypelessInline `json:"h" items.enum:"a"`
	}
	dkEnumItemsObject struct {
		H []dkTypelessInline `json:"h" items.enum:"[{\"a\":\"x\"}]"`
	}
)

// TestTypelessDeclarationEnumTag pins that an enum tag on a typeless object
// or array declaration is judged by its kind: values all of that kind are
// carried with its type, which admits the same values, and another value is
// refused with a hint only to an element the node has.
func TestTypelessDeclarationEnumTag(t *testing.T) {
	t.Cleanup(func() { drSchema = "" })
	const (
		props = `{"properties":{"a":{"type":"string"}}}`
		ap    = `{"additionalProperties":{"type":"string"}}`
		items = `{"items":{"type":"string"}}`
	)
	notOf := func(root, key, v, kind string) string {
		return `reflector: ` + root + `.h: tag ` + key + ` value ` + v + ` is not ` + kind + `, the JSON type the field is written as`
	}
	for _, c := range []struct {
		schema string
		root   reflect.Type
		want   string
	}{
		{props, reflect.TypeFor[dkEnumObject](), `{"type":"object","enum":[{"a":"x"}]}`},
		{props, reflect.TypeFor[dkEnumObjectPtr](), `{"type":["object","null"],"enum":[{"a":"x"},null]}`},
		{ap, reflect.TypeFor[dkEnumMap](), `{"type":"object","enum":[{"a":"x"}]}`},
		{props, reflect.TypeFor[dkEnumMap](), `{"type":"object","enum":[{"a":"x"}]}`},
		{items, reflect.TypeFor[dkEnumArray](), `{"type":"array","enum":[["a"]]}`},
		{ap, reflect.TypeFor[dkEnumItemsObject](), `{"type":["array","null"],"items":{"type":"object","enum":[{"a":"x"}]}}`},
	} {
		drSchema = c.schema
		out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err != nil {
			t.Errorf("%s %v: %v", c.schema, c.root, err)
			continue
		}
		if got, want := componentJSON(t, out, c.root.Name()), `{"type":"object","properties":{"h":`+c.want+`},"required":["h"]}`; got != want {
			t.Errorf("%s %v:\n got  %s\n want %s", c.schema, c.root, got, want)
		}
	}
	for _, c := range []struct {
		schema string
		root   reflect.Type
		want   string
	}{
		{props, reflect.TypeFor[dkEnumText](), notOf("dkEnumText", "enum", `"a"`, "an object")},
		{props, reflect.TypeFor[dkEnumTextStruct](), notOf("dkEnumTextStruct", "enum", `"a"`, "an object")},
		{props, reflect.TypeFor[dkEnumArray](), notOf("dkEnumArray", "enum", `["a"]`, "an object")},
		{props, reflect.TypeFor[dkEnumItemsText](), notOf("dkEnumItemsText", "items.enum", `"a"`, "an object")},
		{ap, reflect.TypeFor[dkEnumText](), notOf("dkEnumText", "enum", `"a"`, "an object") + `; put the values on the elements with additionalProperties.enum`},
		{ap, reflect.TypeFor[dkEnumItemsText](), notOf("dkEnumItemsText", "items.enum", `"a"`, "an object") + `; put the values on the elements with items.additionalProperties.enum`},
		{items, reflect.TypeFor[dkEnumText](), notOf("dkEnumText", "enum", `"a"`, "an array") + `; put the values on the elements with items.enum`},
		{items, reflect.TypeFor[dkEnumItemsText](), notOf("dkEnumItemsText", "items.enum", `"a"`, "an array") + `; put the values on the elements with items.items.enum`},
		{items, reflect.TypeFor[dkEnumMap](), notOf("dkEnumMap", "enum", `{"a":"x"}`, "an array")},
		{items, reflect.TypeFor[dkEnumItemsObject](), notOf("dkEnumItemsObject", "items.enum", `{"a":"x"}`, "an array")},
	} {
		drSchema = c.schema
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err == nil || err.Error() != c.want {
			t.Errorf("%s %v: err = %v, want %s", c.schema, c.root, err, c.want)
		}
	}
}

type (
	dkArmsEnum      string
	dkArmsNamedEnum string
	dkAllOfEnum     string
)

func (dkArmsEnum) Enum() []any                       { return []any{"a"} }
func (dkArmsEnum) JSONSchemaOneOf() []any            { return []any{"", 0} }
func (dkArmsNamedEnum) NamedEnum() ([]any, []string) { return []any{"a"}, []string{"A"} }
func (dkArmsNamedEnum) JSONSchemaAnyOf() []any       { return []any{"", 0} }
func (dkAllOfEnum) Enum() []any                      { return []any{"a"} }
func (dkAllOfEnum) JSONSchemaAllOf() []any           { return []any{""} }

// TestArmsMethodRefusesEnum pins that a type's own Enum or NamedEnum beside
// its arms method, which the arms would replace, is refused with the method
// named and a fix that keeps both.
func TestArmsMethodRefusesEnum(t *testing.T) {
	const fix = `; drop the method, or give the values and the arms types of their own and list both in JSONSchemaAllOf`
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[drHold[dkArmsEnum]](), `dkArmsEnum: keyword "enum" from reflector_test.dkArmsEnum.Enum is not representable on oneOf` + fix},
		{reflect.TypeFor[drHold[dkArmsNamedEnum]](), `dkArmsNamedEnum: keyword "enum" from reflector_test.dkArmsNamedEnum.NamedEnum is not representable on anyOf` + fix},
		{reflect.TypeFor[drHold[dkAllOfEnum]](), `dkAllOfEnum: keyword "enum" from reflector_test.dkAllOfEnum.Enum is not representable on allOf` + fix},
	} {
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err == nil || err.Error() != "reflector: "+c.want {
			t.Errorf("%v: err = %v, want reflector: %s", c.root, err, c.want)
		}
	}
}

type (
	dkEmptyArmsEnum string
	dkEmptyArms     string
)

func (dkEmptyArmsEnum) Enum() []any            { return []any{"a"} }
func (dkEmptyArmsEnum) JSONSchemaOneOf() []any { return []any{} }
func (dkEmptyArms) JSONSchemaAnyOf() []any     { return nil }

type dkPanicArmsEnum string

func (dkPanicArmsEnum) Enum() []any            { return []any{"a"} }
func (dkPanicArmsEnum) JSONSchemaOneOf() []any { panic("boom") }

// TestArmsMethodWithoutSchemasRefused pins that an arms method returning no
// schemas, which JSON Schema 2020-12 does not allow as a list, is refused,
// beside an Enum or alone, not read as no arms; and that an arms method's
// failure beside an Enum is reported, not the Enum's on the placeholder the
// failed definition leaves.
func TestArmsMethodWithoutSchemasRefused(t *testing.T) {
	const fix = ` returns no schemas, which JSON Schema 2020-12 does not allow; return at least one, or drop the method`
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[drHold[dkEmptyArmsEnum]](), `dkEmptyArmsEnum: reflector_test.dkEmptyArmsEnum.JSONSchemaOneOf` + fix},
		{reflect.TypeFor[drHold[dkEmptyArms]](), `dkEmptyArms: reflector_test.dkEmptyArms.JSONSchemaAnyOf` + fix},
		{reflect.TypeFor[drHold[dkPanicArmsEnum]](), `DrHoldDkPanicArmsEnum.f: reflector_test.dkPanicArmsEnum.JSONSchemaOneOf panicked on a zero receiver: boom; a schema method must not depend on field values`},
	} {
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err == nil || err.Error() != "reflector: "+c.want {
			t.Errorf("%v: err = %v, want reflector: %s", c.root, err, c.want)
		}
	}
}

type (
	dkNoValues      string
	dkNoNamedValues int
)

func (dkNoValues) Enum() []any                       { return []any{} }
func (dkNoNamedValues) NamedEnum() ([]any, []string) { return nil, nil }

// TestEnumMethodWithoutValuesRefused pins that an Enum or NamedEnum returning
// no values, which as an enum would admit none, is refused, not read as no enum.
func TestEnumMethodWithoutValuesRefused(t *testing.T) {
	const fix = ` returns no values, so it admits none; return the values it admits, or drop the method`
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[drHold[dkNoValues]](), `dkNoValues: reflector_test.dkNoValues.Enum` + fix},
		{reflect.TypeFor[drHold[dkNoNamedValues]](), `dkNoNamedValues: reflector_test.dkNoNamedValues.NamedEnum` + fix},
	} {
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err == nil || err.Error() != "reflector: "+c.want {
			t.Errorf("%v: err = %v, want reflector: %s", c.root, err, c.want)
		}
	}
}
