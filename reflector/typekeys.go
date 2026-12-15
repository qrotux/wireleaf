package reflector

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/qrotux/wireleaf/apidoc"
)

// typeKeys are the dialect keywords that constrain only some JSON types,
// under each type they apply to. A keyword listed under no type, an
// annotation or a value key, applies to every type. format stays on numbers:
// the Format Registry defines int32, int64, float and double.
var typeKeys = map[string][]string{
	"integer": {"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf", "format"},
	"number":  {"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf", "format"},
	"string":  {"minLength", "maxLength", "pattern", "format", "contentEncoding", "contentMediaType"},
	"array":   {"minItems", "maxItems", "uniqueItems"},
	"object":  {"minProperties", "maxProperties"},
	"boolean": nil,
}

// checkedTypes is types without null, nil when none is left: a node with no
// type is not checked.
func checkedTypes(types []string) []string {
	var out []string
	for _, s := range types {
		if s != "null" {
			out = append(out, s)
		}
	}
	return out
}

// checkKeys refuses a dialect keyword under prefix that applies to none of
// the node's JSON types.
func (w *walker) checkKeys(types []string, tag reflect.StructTag, prefix, path string) error {
	types = checkedTypes(types)
	if types == nil {
		return nil
	}
	for _, d := range dialectKeys {
		if _, ok := tag.Lookup(prefix + d.key); !ok || !typed(d.key) {
			continue
		}
		if !slices.ContainsFunc(types, func(typ string) bool { return slices.Contains(typeKeys[typ], d.key) }) {
			return fmt.Errorf("reflector: %s: tag %s does not apply to %s, the JSON type the field is written as", path, prefix+d.key, article(types[0]))
		}
	}
	return nil
}

// typed reports a keyword that some JSON type takes and another does not.
func typed(key string) bool {
	for _, keys := range typeKeys {
		if slices.Contains(keys, key) {
			return true
		}
	}
	return false
}

// checkValue refuses the value v of the value tag key that has none of the
// node's JSON types, or, on an integer node of a sized integer kind t, lies
// outside the kind's range. The value is not validated further: JSON Schema
// only recommends that a default validate.
func checkValue(types []string, t reflect.Type, key string, v any, path string) error {
	types = checkedTypes(types)
	if types == nil {
		return nil
	}
	var b []byte
	fits := false
	for _, typ := range types {
		var ok bool
		if b, ok = admits(typ, v); ok {
			fits = true
			break
		}
	}
	if !fits {
		return fmt.Errorf("reflector: %s: tag %s value %s is not %s, the JSON type the field is written as", path, key, b, article(types[0]))
	}
	if !slices.Contains(types, "integer") || len(b) == 0 || b[0] == 'n' || !outOfRange(t, string(b)) {
		return nil
	}
	return fmt.Errorf("reflector: %s: tag %s value %s is out of range for %s", path, key, b, t.Kind())
}

// outOfRange reports that the JSON number text s lies outside the range of t's
// integer kind; a type of another kind takes any number.
func outOfRange(t reflect.Type, s string) bool {
	if t == nil {
		return false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return false
	}
	switch k := t.Kind(); {
	case k >= reflect.Int && k <= reflect.Int64:
		if _, err := strconv.ParseInt(s, 10, t.Bits()); err == nil {
			return false
		}
		lim := math.Ldexp(1, t.Bits()-1)
		return f < -lim || f >= lim
	case k >= reflect.Uint && k <= reflect.Uint64:
		if _, err := strconv.ParseUint(s, 10, t.Bits()); err == nil {
			return false
		}
		return f < 0 || f >= math.Ldexp(1, t.Bits())
	}
	return false
}

// elementKeys are the prefixes a tag key names an element by, and whether a
// node has that element.
var elementKeys = []struct {
	prefix string
	has    func(n *apidoc.IRNode) bool
}{
	{"items.", func(n *apidoc.IRNode) bool { return n.Kind == apidoc.KindArray && n.Items != nil }},
	{"additionalProperties.", func(n *apidoc.IRNode) bool {
		ap, _ := n.AdditionalProperties.(*apidoc.IRNode)
		return ap != nil
	}},
}

// checkElements refuses a dialect or enum key below prefix whose element n,
// t's node, does not have: the key would reach no node. A $ref is judged by
// its definition, and a node with no type, or a definition not built yet, is
// not checked.
func (w *walker) checkElements(n *apidoc.IRNode, t reflect.Type, tag reflect.StructTag, prefix, path string) error {
	if n.Kind == apidoc.KindRef {
		d := w.defs[apidoc.DerefType(t)]
		if d == nil || d.node == nil || n.Ref != w.name(apidoc.DerefType(t)) {
			return nil
		}
		n = d.node
	}
	types := checkedTypes(n.Types)
	if types == nil || n.Kind == apidoc.KindOpaque || n.Kind == apidoc.KindCombinator || n.Kind == apidoc.KindRef {
		return nil
	}
	for _, k := range tagKeys(tag) {
		rel, ok := strings.CutPrefix(k, prefix)
		if !ok || !elementKey(rel) {
			continue
		}
		for _, e := range elementKeys {
			if strings.HasPrefix(rel, e.prefix) && !e.has(n) {
				return fmt.Errorf("reflector: %s: tag %s does not apply to %s, the JSON type the field is written as", path, k, article(types[0]))
			}
		}
	}
	return nil
}

// elementKey reports a key below an element prefix that the dialect reads
// there: a scalar keyword or enum.
func elementKey(rel string) bool {
	i := strings.LastIndexByte(rel, '.')
	if i < 0 {
		return false
	}
	last := rel[i+1:]
	return last == "enum" || slices.ContainsFunc(dialectKeys, func(d struct {
		key  string
		kind byte
	}) bool {
		return d.key == last
	})
}
