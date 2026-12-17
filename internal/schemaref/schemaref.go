// Package schemaref finds and rewrites "$ref" strings, and finds the lists JSON
// Schema 2020-12 does not allow, of a JSON Schema only at schema positions, so
// a "$ref" or a list inside data (const, enum, default, examples, x-* values)
// is never taken for a keyword.
//
// A schema position is a subschema keyword of JSON Schema 2020-12 or one of
// the draft-7 spellings (definitions, dependencies, additionalItems, array
// items) that a schema written in either dialect uses to hold schemas.
package schemaref

import "sort"

var (
	singleKeywords = map[string]bool{
		"not": true, "if": true, "then": true, "else": true, "items": true,
		"contains": true, "additionalProperties": true, "propertyNames": true,
		"unevaluatedItems": true, "unevaluatedProperties": true,
		"contentSchema": true, "additionalItems": true,
	}
	mapKeywords = map[string]bool{
		"properties": true, "patternProperties": true, "$defs": true,
		"dependentSchemas": true, "definitions": true, "dependencies": true,
	}
	arrayKeywords = map[string]bool{
		"allOf": true, "anyOf": true, "oneOf": true, "prefixItems": true, "items": true,
	}
	// nonEmptyKeywords are the lists JSON Schema 2020-12 requires to hold at
	// least one element, sorted.
	nonEmptyKeywords = []string{"allOf", "anyOf", "oneOf", "prefixItems", "type"}
)

// visitor is what the walk does at schema positions: ref maps each "$ref"
// string, and node, when set, sees each schema object before its subschemas.
type visitor struct {
	ref  func(string) string
	node func(map[string]any)
}

// Rewrite returns a deep copy of the schema v with every "$ref" string at a schema position replaced by f(ref).
func Rewrite(v any, f func(ref string) string) any {
	return schema(v, visitor{ref: f})
}

// Refs returns the "$ref" strings at schema positions of v in visit order with object keys sorted, duplicates dropped.
func Refs(v any) []string {
	var out []string
	seen := map[string]bool{}
	schema(v, visitor{ref: func(ref string) string {
		if !seen[ref] {
			seen[ref] = true
			out = append(out, ref)
		}
		return ref
	}})
	return out
}

// EmptyList returns the first of allOf, anyOf, oneOf, prefixItems and type that
// lists nothing at a schema position of v, which JSON Schema 2020-12 does not
// allow, in visit order with object keys sorted; "" when there is none.
func EmptyList(v any) string {
	first := ""
	schema(v, visitor{ref: unchanged, node: func(m map[string]any) {
		for _, k := range nonEmptyKeywords {
			if l, ok := m[k].([]any); ok && len(l) == 0 && first == "" {
				first = k
			}
		}
	}})
	return first
}

// TupleItems reports an "items" array, draft-7's tuple form, at a schema
// position of v, and whether the first in visit order is empty; JSON Schema
// 2020-12 allows only a schema there and writes a tuple as "prefixItems".
func TupleItems(v any) (found, empty bool) {
	schema(v, visitor{ref: unchanged, node: func(m map[string]any) {
		if l, ok := m["items"].([]any); ok && !found {
			found, empty = true, len(l) == 0
		}
	}})
	return found, empty
}

func unchanged(ref string) string { return ref }

// External reports whether ref points into another document: anything but a
// fragment of the same document, which is empty or starts with "#".
func External(ref string) bool { return ref != "" && ref[0] != '#' }

func schema(v any, f visitor) any {
	m, ok := v.(map[string]any)
	if !ok {
		return clone(v)
	}
	if f.node != nil {
		f.node(m)
	}
	out := make(map[string]any, len(m))
	for _, k := range sortedKeys(m) {
		val := m[k]
		switch {
		case k == "$ref":
			if s, ok := val.(string); ok {
				out[k] = f.ref(s)
			} else {
				out[k] = clone(val)
			}
		case mapKeywords[k]:
			out[k] = schemaMap(val, k == "dependencies", f)
		case arrayKeywords[k] && isArray(val):
			out[k] = schemaArray(val, f)
		case singleKeywords[k]:
			out[k] = schema(val, f)
		default:
			out[k] = clone(val)
		}
	}
	return out
}

// schemaMap treats every value as a schema; with skipArrays, array values are
// kept as data because a draft-7 dependency may list property names.
func schemaMap(v any, skipArrays bool, f visitor) any {
	m, ok := v.(map[string]any)
	if !ok {
		return clone(v)
	}
	out := make(map[string]any, len(m))
	for _, k := range sortedKeys(m) {
		if _, arr := m[k].([]any); arr && skipArrays {
			out[k] = clone(m[k])
			continue
		}
		out[k] = schema(m[k], f)
	}
	return out
}

func schemaArray(v any, f visitor) any {
	a := v.([]any)
	out := make([]any, len(a))
	for i, e := range a {
		out[i] = schema(e, f)
	}
	return out
}

func isArray(v any) bool {
	_, ok := v.([]any)
	return ok
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func clone(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = clone(e)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = clone(e)
		}
		return out
	default:
		return v
	}
}
