package schemaref

import (
	"reflect"
	"strings"
	"testing"
)

func ref(s string) map[string]any { return map[string]any{"$ref": s} }

func TestRewriteSchemaPositions(t *testing.T) {
	t.Parallel()
	single := []string{"not", "if", "then", "else", "items", "contains", "additionalProperties",
		"propertyNames", "unevaluatedItems", "unevaluatedProperties", "contentSchema", "additionalItems"}
	maps := []string{"properties", "patternProperties", "$defs", "dependentSchemas", "definitions", "dependencies"}
	arrays := []string{"allOf", "anyOf", "oneOf", "prefixItems", "items"}

	type row struct {
		name string
		in   any
		want any
	}
	var rows []row
	for _, kw := range single {
		rows = append(rows, row{kw, map[string]any{kw: ref("a")}, map[string]any{kw: ref("A")}})
	}
	for _, kw := range maps {
		rows = append(rows, row{kw, map[string]any{kw: map[string]any{"n": ref("a")}}, map[string]any{kw: map[string]any{"n": ref("A")}}})
	}
	for _, kw := range arrays {
		rows = append(rows, row{kw + "[]", map[string]any{kw: []any{ref("a")}}, map[string]any{kw: []any{ref("A")}}})
	}
	rows = append(rows, row{"dependencies array is data",
		map[string]any{"dependencies": map[string]any{"n": []any{"$ref"}}},
		map[string]any{"dependencies": map[string]any{"n": []any{"$ref"}}}})
	rows = append(rows, row{"nested", map[string]any{"properties": map[string]any{"p": map[string]any{"items": ref("a")}}},
		map[string]any{"properties": map[string]any{"p": map[string]any{"items": ref("A")}}}})

	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			if got := Rewrite(r.in, strings.ToUpper); !reflect.DeepEqual(got, r.want) {
				t.Fatalf("got %v, want %v", got, r.want)
			}
		})
	}
}

func TestRewriteLeavesData(t *testing.T) {
	t.Parallel()
	for _, kw := range []string{"const", "enum", "default", "examples", "example", "required",
		"dependentRequired", "discriminator", "xml", "externalDocs", "x-links", "unknownKw"} {
		for name, val := range map[string]any{
			"object": map[string]any{"$ref": "a"},
			"array":  []any{"$ref"},
			"nested": []any{map[string]any{"$ref": "a"}},
		} {
			t.Run(kw+"/"+name, func(t *testing.T) {
				t.Parallel()
				in := map[string]any{kw: val}
				if got := Rewrite(in, strings.ToUpper); !reflect.DeepEqual(got, in) {
					t.Fatalf("got %v, want %v", got, in)
				}
			})
		}
	}
}

func TestRewriteIgnoresNonStringRef(t *testing.T) {
	t.Parallel()
	in := map[string]any{"$ref": 1.0, "not": map[string]any{"$ref": nil}}
	if got := Rewrite(in, strings.ToUpper); !reflect.DeepEqual(got, in) {
		t.Fatalf("got %v", got)
	}
}

func TestPropertyNamedRef(t *testing.T) {
	t.Parallel()
	in := map[string]any{"properties": map[string]any{"$ref": ref("a")}}
	want := map[string]any{"properties": map[string]any{"$ref": ref("A")}}
	if got := Rewrite(in, strings.ToUpper); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := Refs(in); !reflect.DeepEqual(got, []string{"a"}) {
		t.Fatalf("Refs = %v", got)
	}
}

func TestRefsOrder(t *testing.T) {
	t.Parallel()
	a := map[string]any{"anyOf": []any{ref("b"), ref("a"), ref("b")}}
	if got := Refs(a); !reflect.DeepEqual(got, []string{"b", "a"}) {
		t.Fatalf("Refs = %v", got)
	}
	p := map[string]any{"properties": map[string]any{"z": ref("z"), "a": ref("a")}}
	if got := Refs(p); !reflect.DeepEqual(got, []string{"a", "z"}) {
		t.Fatalf("Refs = %v", got)
	}
}

func TestRewriteDoesNotMutate(t *testing.T) {
	t.Parallel()
	in := map[string]any{
		"$ref":       "a",
		"properties": map[string]any{"p": ref("b")},
		"allOf":      []any{ref("c")},
		"const":      map[string]any{"$ref": "d"},
	}
	snapshot := map[string]any{
		"$ref":       "a",
		"properties": map[string]any{"p": ref("b")},
		"allOf":      []any{ref("c")},
		"const":      map[string]any{"$ref": "d"},
	}
	out := Rewrite(in, strings.ToUpper).(map[string]any)
	if !reflect.DeepEqual(in, snapshot) {
		t.Fatalf("input mutated: %v", in)
	}
	out["const"].(map[string]any)["x"] = 1
	if !reflect.DeepEqual(in, snapshot) {
		t.Fatalf("output aliases input: %v", in)
	}
}

func TestExternal(t *testing.T) {
	t.Parallel()
	for ref, want := range map[string]bool{
		"": false, "#": false, "#/definitions/X": false, "#/components/schemas/X": false,
		"https://example.com/s.json#/X": true, "other.json#/X": true, "other.json": true, "X": true,
	} {
		if got := External(ref); got != want {
			t.Errorf("External(%q) = %v, want %v", ref, got, want)
		}
	}
}

func TestEmptyList(t *testing.T) {
	t.Parallel()
	empty := []any{}
	for _, c := range []struct {
		name string
		in   any
		want string
	}{
		{"top level anyOf", map[string]any{"anyOf": empty}, "anyOf"},
		{"top level type", map[string]any{"type": empty}, "type"},
		{"prefixItems", map[string]any{"prefixItems": empty}, "prefixItems"},
		{"under not", map[string]any{"minLength": 1.0, "not": map[string]any{"anyOf": empty}}, "anyOf"},
		{"under items", map[string]any{"not": map[string]any{"items": map[string]any{"oneOf": empty}}}, "oneOf"},
		{"under properties", map[string]any{"properties": map[string]any{"p": map[string]any{"type": empty}}}, "type"},
		{"under an allOf arm", map[string]any{"allOf": []any{map[string]any{"allOf": empty}}}, "allOf"},
		{"under $defs", map[string]any{"$defs": map[string]any{"d": map[string]any{"oneOf": empty}}}, "oneOf"},
		{"own keyword before a subschema's", map[string]any{"allOf": []any{map[string]any{"type": empty}}, "oneOf": empty}, "oneOf"},
		{"sorted keys", map[string]any{"properties": map[string]any{"b": map[string]any{"anyOf": empty}, "a": map[string]any{"type": empty}}}, "type"},
		{"empty enum", map[string]any{"not": map[string]any{"enum": empty}}, ""},
		{"empty required", map[string]any{"required": empty}, ""},
		{"data", map[string]any{"const": map[string]any{"anyOf": empty}, "x-a": map[string]any{"type": empty}}, ""},
		{"property named type", map[string]any{"properties": map[string]any{"type": map[string]any{"type": "string"}}}, ""},
		{"draft-7 dependency list", map[string]any{"dependencies": map[string]any{"a": empty}}, ""},
		{"non-empty", map[string]any{"anyOf": []any{true}, "type": []any{"string"}}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := EmptyList(c.in); got != c.want {
				t.Fatalf("EmptyList = %q, want %q", got, c.want)
			}
		})
	}
}

func TestTupleItems(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name         string
		in           any
		found, empty bool
	}{
		{"top level", map[string]any{"items": []any{map[string]any{}}}, true, false},
		{"empty tuple", map[string]any{"items": []any{}}, true, true},
		{"under not", map[string]any{"not": map[string]any{"items": []any{true}}}, true, false},
		{"under an anyOf arm", map[string]any{"anyOf": []any{map[string]any{"items": []any{true}}}}, true, false},
		{"first in visit order", map[string]any{"not": map[string]any{"items": []any{true}}, "allOf": []any{map[string]any{"items": []any{}}}}, true, true},
		{"schema", map[string]any{"items": map[string]any{"type": "string"}}, false, false},
		{"prefixItems", map[string]any{"prefixItems": []any{true}}, false, false},
		{"data", map[string]any{"const": map[string]any{"items": []any{}}, "x-a": map[string]any{"items": []any{}}}, false, false},
		{"property named items", map[string]any{"properties": map[string]any{"items": map[string]any{"type": "array"}}}, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if found, empty := TupleItems(c.in); found != c.found || empty != c.empty {
				t.Fatalf("TupleItems = %v, %v, want %v, %v", found, empty, c.found, c.empty)
			}
		})
	}
}
