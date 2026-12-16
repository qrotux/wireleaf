// Package schemaref finds and rewrites "$ref" strings of a JSON Schema only at
// schema positions, so a "$ref" inside data (const, enum, default, examples,
// x-* values) is never taken for a reference.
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
)

// Rewrite returns a deep copy of the schema v with every "$ref" string at a schema position replaced by f(ref).
func Rewrite(v any, f func(ref string) string) any {
	return schema(v, f)
}

// Refs returns the "$ref" strings at schema positions of v in visit order with object keys sorted, duplicates dropped.
func Refs(v any) []string {
	var out []string
	seen := map[string]bool{}
	schema(v, func(ref string) string {
		if !seen[ref] {
			seen[ref] = true
			out = append(out, ref)
		}
		return ref
	})
	return out
}

// External reports whether ref points into another document: anything but a
// fragment of the same document, which is empty or starts with "#".
func External(ref string) bool { return ref != "" && ref[0] != '#' }

func schema(v any, f func(string) string) any {
	m, ok := v.(map[string]any)
	if !ok {
		return clone(v)
	}
	out := make(map[string]any, len(m))
	for _, k := range sortedKeys(m) {
		val := m[k]
		switch {
		case k == "$ref":
			if s, ok := val.(string); ok {
				out[k] = f(s)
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
func schemaMap(v any, skipArrays bool, f func(string) string) any {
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

func schemaArray(v any, f func(string) string) any {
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
