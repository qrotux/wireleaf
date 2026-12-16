package reflector_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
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
// structural keyword is refused with the keyword named, while annotations,
// constraint keywords and additionalProperties beside it are kept and the
// allOf fix reflects.
func TestStructuralKeywordBesideDeclaredRef(t *testing.T) {
	const prefix = `is not representable on a $ref; drop it`
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[drHold[drType]](), `keyword "type" ` + prefix + `, or list it in an allOf arm of its own`},
		{reflect.TypeFor[drHold[drNullable]](), `keyword "type" ` + prefix + `, or write anyOf [{"$ref":...},{"type":"null"}] for a nullable reference`},
		{reflect.TypeFor[drHold[drProps]](), `keyword "properties" ` + prefix},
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
		{reflect.TypeFor[drHold[drClosed]](), `{"DrHoldDrClosed":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/X","additionalProperties":false}},"required":["f"]}}`},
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

// drSchema is what drDecl declares, so one type serves every row.
var drSchema string

type drDecl struct{}

func (drDecl) JSONSchemaBytes() ([]byte, error) { return []byte(drSchema), nil }

// TestDeclaredRefNamingNoComponentIsRefused pins that a declared $ref other
// than "#/definitions/<Name>" with a valid component name is refused with the
// declaring type named, as a typed node and inside an opaque fragment, whether
// the declarer is a root or held in a field, while the same object in an x-
// extension value is data and is kept as declared.
func TestDeclaredRefNamingNoComponentIsRefused(t *testing.T) {
	const tail = `, which names no component; write "#/definitions/<Name>" with <Name> matching ^[a-zA-Z0-9._-]+$, and list a schema owned outside the document with Components.ExternalRefs`
	t.Cleanup(func() { drSchema = "" })
	for _, ref := range []string{
		"#/$defs/X",
		"#/foo/X",
		"#/definitions/a/b",
		"#/definitions/",
		"#/components/schemas/X",
	} {
		q, _ := json.Marshal(ref)
		for _, schema := range []string{
			`{"$ref":` + string(q) + `}`,
			`{"not":{"$ref":` + string(q) + `}}`,
		} {
			drSchema = schema
			want := `reflector_test.drDecl declares $ref ` + string(q) + tail
			for _, root := range []reflect.Type{reflect.TypeFor[drDecl](), reflect.TypeFor[drHold[drDecl]]()} {
				_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{root}, nil)
				if err == nil || !strings.HasSuffix(err.Error(), want) {
					t.Errorf("%v %s: err = %v, want it to end with %q", root, schema, err, want)
				}
			}
		}
		drSchema = `{"type":"object","x-links":{"$ref":` + string(q) + `}}`
		out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[drDecl]()}, nil)
		if err != nil {
			t.Errorf("%s: %v", drSchema, err)
			continue
		}
		if got, want := componentJSON(t, out, "drDecl"), drSchema; got != want {
			t.Errorf("%s:\n got  %s\n want %s", drSchema, got, want)
		}
	}
}

// TestDanglingDeclaredRefResolvesAtAssembly pins that a well-formed declared
// $ref to a component the call does not produce passes the reflector and is
// reported by Components.Verify, since its target may be declared elsewhere.
func TestDanglingDeclaredRefResolvesAtAssembly(t *testing.T) {
	t.Cleanup(func() { drSchema = "" })
	drSchema = `{"$ref":"#/definitions/Nowhere"}`
	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[drHold[drDecl]]()}, nil)
	if err != nil {
		t.Fatalf("ReflectComponents: %v", err)
	}
	const holder = "DrHoldDrDecl"
	if got, want := componentJSON(t, out, holder), `{"type":"object","properties":{"f":{"$ref":"#/components/schemas/Nowhere"}},"required":["f"]}`; got != want {
		t.Errorf("%s:\n got  %s\n want %s", holder, got, want)
	}
	c := apidoc.NewComponents()
	if err := c.RegisterReflected(holder, out[holder], nil); err != nil {
		t.Fatalf("RegisterReflected: %v", err)
	}
	if err := c.Verify(); err == nil || !strings.Contains(err.Error(), holder+" -> Nowhere") {
		t.Errorf("Verify must report the dangling ref, got: %v", err)
	}
}

// TestDeclaredRefRefusalReportsSmallest pins that a fragment holding two refs
// that name no component reports the smaller one, whatever their order in the
// JSON, so the error is the same in every run.
func TestDeclaredRefRefusalReportsSmallest(t *testing.T) {
	const want = `reflector_test.drDecl declares $ref "#/a/X", which names no component`
	t.Cleanup(func() { drSchema = "" })
	for _, schema := range []string{
		`{"not":{"anyOf":[{"$ref":"#/z/X"},{"$ref":"#/a/X"}]}}`,
		`{"not":{"properties":{"a":{"$ref":"#/z/X"},"b":{"$ref":"#/a/X"}}}}`,
	} {
		drSchema = schema
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[drHold[drDecl]]()}, nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want it to contain %q", schema, err, want)
		}
	}
}

// drPromoted declares its schema through drDecl's promoted method.
type drPromoted struct{ drDecl }

// TestPromotedDeclarerRefusedRefNamesDeclarer pins that a refused $ref from a
// method promoted through an embedded field names the embedded type that
// declares the method, not the type it is promoted to.
func TestPromotedDeclarerRefusedRefNamesDeclarer(t *testing.T) {
	const want = `: reflector_test.drDecl declares $ref "#/foo/X", which names no component`
	t.Cleanup(func() { drSchema = "" })
	drSchema = `{"$ref":"#/foo/X"}`
	for _, root := range []reflect.Type{reflect.TypeFor[drPromoted](), reflect.TypeFor[drHold[drPromoted]]()} {
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{root}, nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: err = %v, want it to contain %q", root, err, want)
		}
	}
}

// TestDataRefIsNotARef pins that a "$ref" key inside data (const, default,
// examples, an x- value) is a value, kept byte for byte and never refused,
// while one at a schema position is still read as a reference.
func TestDataRefIsNotARef(t *testing.T) {
	t.Cleanup(func() { drSchema = "" })
	for _, schema := range []string{
		`{"const":{"$ref":"nope"},"default":{"$ref":"#/definitions/Y"},"examples":[{"$ref":"x"}]}`,
		`{"type":"string","x-data":{"$ref":"nope"}}`,
	} {
		drSchema = schema
		out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[drDecl]()}, nil)
		if err != nil {
			t.Errorf("%s: %v", schema, err)
			continue
		}
		if got := componentJSON(t, out, "drDecl"); got != schema {
			t.Errorf("%s:\n got  %s\n want %s", schema, got, schema)
		}
	}

	drSchema = `{"not":{"$ref":"nope"}}`
	const want = `reflector_test.drDecl declares $ref "nope" into another document`
	_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[drDecl]()}, nil)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%s: err = %v, want it to contain %q", drSchema, err, want)
	}
}

// TestDeclaredRefIntoAnotherDocumentNamesFix pins that a declared $ref into
// another document, an absolute URI or a relative reference, is refused with
// the working fix named, as a typed node and inside an opaque fragment,
// whether the declarer is a root or held in a field.
func TestDeclaredRefIntoAnotherDocumentNamesFix(t *testing.T) {
	const tail = ` into another document, which wireleaf does not resolve; copy that schema into the document with Components.Add(<Name>, apidoc.RawFragment(...)) and reference it as "#/definitions/<Name>"`
	t.Cleanup(func() { drSchema = "" })
	for _, ref := range []string{
		"https://example.com/s.json#/X",
		"other.json#/X",
		"other.json",
		"other.json#/definitions/X",
		"X",
	} {
		q, _ := json.Marshal(ref)
		for _, schema := range []string{
			`{"$ref":` + string(q) + `}`,
			`{"not":{"$ref":` + string(q) + `}}`,
		} {
			drSchema = schema
			want := `reflector_test.drDecl declares $ref ` + string(q) + tail
			for _, root := range []reflect.Type{reflect.TypeFor[drDecl](), reflect.TypeFor[drHold[drDecl]]()} {
				_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{root}, nil)
				if err == nil || !strings.HasSuffix(err.Error(), want) {
					t.Errorf("%v %s: err = %v, want it to end with %q", root, schema, err, want)
				}
			}
		}
	}
}

type (
	drTagURI struct {
		V int `json:"v" ref:"https://example.com/s.json"`
	}
	drTagItems struct {
		V []int `json:"v" items.ref:"other.json#/X"`
	}
	drTagValues struct {
		V map[string]int `json:"v" additionalProperties.ref:"dir/other.json"`
	}
)

// TestRefTagIntoAnotherDocumentNamesFix pins that a ref tag whose target is a
// reference into another document is refused at the field with the working
// fix named, still wrapping apidoc.ErrInvalidComponentName.
func TestRefTagIntoAnotherDocumentNamesFix(t *testing.T) {
	const fix = `: a $ref into another document, which wireleaf does not resolve; copy that schema into the document with Components.Add(<Name>, apidoc.RawFragment(...)) and reference it by name`
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[drTagURI](), `reflector: drTagURI.v: tag ref: apidoc: invalid component name "https://example.com/s.json"` + fix},
		{reflect.TypeFor[drTagItems](), `reflector: drTagItems.v: tag items.ref: apidoc: invalid component name "other.json#/X"` + fix},
		{reflect.TypeFor[drTagValues](), `reflector: drTagValues.v: tag additionalProperties.ref: apidoc: invalid component name "dir/other.json"` + fix},
	} {
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.root}, nil)
		if err == nil || err.Error() != c.want || !errors.Is(err, apidoc.ErrInvalidComponentName) {
			t.Errorf("%v: err = %v, want %q wrapping apidoc.ErrInvalidComponentName", c.root, err, c.want)
		}
	}
}
