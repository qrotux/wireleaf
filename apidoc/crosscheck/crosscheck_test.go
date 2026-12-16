// The tests live in package crosscheck_test on purpose: everything a consumer
// touches is exported, and an external test package is the proof.
package crosscheck_test

import (
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/apidoc/crosscheck"
)

// bookComponents is the fixture exercising the two shapes the doc layer emits
// for nullability: a type-array scalar ("note") and an anyOf-with-null arm
// around a $ref ("author").
func bookComponents() map[string]apidoc.Schema {
	book := apidoc.RawFragment(map[string]any{
		"type":     "object",
		"required": []any{"id"},
		"properties": map[string]any{
			"id":   map[string]any{"type": "string"},
			"note": map[string]any{"type": []any{"string", "null"}},
			"author": map[string]any{"anyOf": []any{
				map[string]any{"$ref": apidoc.RefPrefix + "Author"},
				map[string]any{"type": "null", "enum": []any{nil}},
			}},
		},
	})
	author := apidoc.RawFragment(map[string]any{
		"type":     "object",
		"required": []any{"id", "name"},
		"properties": map[string]any{
			"id":   map[string]any{"type": "string"},
			"name": map[string]any{"type": "string"},
		},
	})
	return map[string]apidoc.Schema{"Book": book, "Author": author}
}

func TestCompileValidatesGoodSamples(t *testing.T) {
	v, err := crosscheck.Compile(bookComponents(), "Book")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	good := []string{
		`{"id":"b1"}`,
		`{"id":"b1","note":null,"author":null}`,
		`{"id":"b1","note":"hi","author":{"id":"a1","name":"Ann"}}`,
	}
	for _, s := range good {
		if err := v.Validate([]byte(s)); err != nil {
			t.Errorf("Validate(%s): unexpected error: %v", s, err)
		}
	}
}

func TestCompileRejectsBadSamples(t *testing.T) {
	v, err := crosscheck.Compile(bookComponents(), "Book")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	bad := map[string]string{
		"missing required id":  `{"note":"hi"}`,
		"wrong type for id":    `{"id":42}`,
		"null where forbidden": `{"id":null}`,
		"author non-null-blob": `{"id":"b1","author":"Ann"}`,
		"author missing name":  `{"id":"b1","author":{"id":"a1"}}`,
		"note wrong type":      `{"id":"b1","note":7}`,
	}
	for name, s := range bad {
		if err := v.Validate([]byte(s)); err == nil {
			t.Errorf("%s: Validate(%s) accepted an invalid sample", name, s)
		}
	}
}

// TestFormatIsAsserted pins that "format", an annotation under 2020-12, is
// asserted here: without AssertFormat the bad sample would read green.
func TestFormatIsAsserted(t *testing.T) {
	comps := map[string]apidoc.Schema{
		"Id": apidoc.RawFragment(map[string]any{"type": "string", "format": "uuid"}),
	}
	v, err := crosscheck.Compile(comps, "Id")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if err := v.Validate([]byte(`"7d3f8b0a-1c2e-4f5a-9b8c-0d1e2f3a4b5c"`)); err != nil {
		t.Errorf("Validate(valid uuid): unexpected error: %v", err)
	}
	if err := v.Validate([]byte(`"not-a-uuid"`)); err == nil {
		t.Error(`Validate("not-a-uuid"): accepted a malformed uuid — format is not asserted`)
	}
}

// TestContentEncodingIsAsserted covers the AssertContent half of the same rule.
func TestContentEncodingIsAsserted(t *testing.T) {
	comps := map[string]apidoc.Schema{
		"Blob": apidoc.RawFragment(map[string]any{
			"type":            "string",
			"contentEncoding": "base64",
		}),
	}
	v, err := crosscheck.Compile(comps, "Blob")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if err := v.Validate([]byte(`"aGVsbG8="`)); err != nil {
		t.Errorf("Validate(valid base64): unexpected error: %v", err)
	}
	if err := v.Validate([]byte(`"!!!not base64!!!"`)); err == nil {
		t.Error("Validate(bad base64): accepted — contentEncoding is not asserted")
	}
}

func TestCompileDanglingRefFails(t *testing.T) {
	comps := bookComponents()
	delete(comps, "Author")
	_, err := crosscheck.Compile(comps, "Book")
	if err == nil {
		t.Fatal("Compile: expected an error for a dangling $ref")
	}
	if !strings.Contains(err.Error(), "Author") {
		t.Errorf("Compile error does not name the missing component: %v", err)
	}
}

// TestExtensionRefIsData pins that a "$ref" inside an "x-" extension is data:
// no target is required for it. The fixture is also Opaque-shaped
// ("patternProperties" forces the whole fragment into one Opaque node), so this
// exercises the marshal-then-decode path for opaque bytes.
func TestExtensionRefIsData(t *testing.T) {
	comps := map[string]apidoc.Schema{
		"Shelf": apidoc.RawFragment(map[string]any{
			"type": "object",
			"patternProperties": map[string]any{
				"^slot": map[string]any{"type": "string"},
			},
			"x-links": map[string]any{
				"owner": map[string]any{"$ref": apidoc.RefPrefix + "Owner"},
			},
		}),
	}
	v, err := crosscheck.Compile(comps, "Shelf")
	if err != nil {
		t.Fatalf("Compile: a $ref inside x-links is data, got %v", err)
	}
	if err := v.Validate([]byte(`{"slotA":"x"}`)); err != nil {
		t.Errorf("Validate(good): unexpected error: %v", err)
	}
	if err := v.Validate([]byte(`{"slotA":7}`)); err == nil {
		t.Error("Validate(bad): patternProperties not enforced through the Opaque path")
	}
}

// TestConstRefIsData pins that only a "$ref" at a schema position is rewritten
// to "#/$defs/": a const holding the document-shaped pointer keeps it verbatim,
// while a typed "$ref" to the same component still resolves.
func TestConstRefIsData(t *testing.T) {
	comps := map[string]apidoc.Schema{
		"Holder":  apidoc.RawFragment(map[string]any{"const": map[string]any{"$ref": apidoc.RefPrefix + "Leaf"}}),
		"Pointer": apidoc.RefTo("Leaf"),
		"Leaf":    apidoc.RawFragment(map[string]any{"type": "string"}),
	}
	holder, err := crosscheck.Compile(comps, "Holder")
	if err != nil {
		t.Fatalf("Compile(Holder): %v", err)
	}
	if err := holder.Validate([]byte(`{"$ref":"#/components/schemas/Leaf"}`)); err != nil {
		t.Errorf("Validate(const verbatim): unexpected error: %v", err)
	}
	if err := holder.Validate([]byte(`{"$ref":"#/$defs/Leaf"}`)); err == nil {
		t.Error("Validate(rewritten const): the const value was rewritten as a reference")
	}

	pointer, err := crosscheck.Compile(comps, "Pointer")
	if err != nil {
		t.Fatalf("Compile(Pointer): %v", err)
	}
	if err := pointer.Validate([]byte(`"x"`)); err != nil {
		t.Errorf("Validate(Pointer good): unexpected error: %v", err)
	}
	if err := pointer.Validate([]byte(`7`)); err == nil {
		t.Error("Validate(Pointer bad): the typed $ref no longer resolves to Leaf")
	}
}

func TestCompileUnknownRootFails(t *testing.T) {
	if _, err := crosscheck.Compile(bookComponents(), "Nope"); err == nil {
		t.Fatal("Compile: expected an error for an unknown root component")
	}
}

func TestValidateRejectsMalformedSample(t *testing.T) {
	v, err := crosscheck.Compile(bookComponents(), "Book")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if err := v.Validate([]byte(`{"id":`)); err == nil {
		t.Fatal("Validate: expected an error for malformed JSON")
	}
}
