package compat

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/qrotux/wireleaf/internal/corpus"
)

// The allowlist predicates judge a generated holder by its pool type,
// position, tag and configuration, from the reflector's documented flips and
// accepted errors. They never read the reflector's output; the only engine
// they run is the reference, to tell whether a tag takes effect there.

var genPools = []string{
	"string", "int", "float64", "bool", "[]string", "map[string]int",
	"StrList", "Leaf", "Port", "Level", "VT", "PT", "PTU", "Mixed", "big.Int", "json.Number",
	"MyByte", "Blob", "Status", "XS", "OneS", "EnumS", "DescS", "NE", "TS", "AnyS", "AllS", "NotS",
	"IEnum", "RefDesc", "LevelEnum", "BlobEnum", "MixedInt", "PrepFlip",
	"EnumColor", "CodeEnum", "ToneEnum",
}

var genPositions = []string{"field", "*", "**", "slice", "array", "map", "embed"}

// flip is the documented change of a pool type's node at a position. from,
// the old JSON type, is set when the change retypes the node, which makes a
// tag, an Enum value or a Preparer aimed at that type an error. container
// marks a flip of the field's own node, whose element the flip removes.
type flip struct {
	slug      string
	from      string
	container bool
}

// flipOf is the flip of pool at pos. An embed's flip is that of the field the
// embed becomes or of the holder itself.
func flipOf(pool, pos string) (flip, bool) {
	reach := pos != "embed"
	pointer := pos == "*" || pos == "**"
	switch pool {
	case "Level", "LevelEnum":
		// A value MarshalText is visible everywhere; the embed is a field.
		return flip{slug: "text-marshaler-string", from: "integer"}, true
	case "VT", "PrepFlip":
		// Embedded, the holder is a struct root and stays an object.
		if reach {
			return flip{slug: "text-marshaler-string", from: "object"}, true
		}
	case "PT":
		switch pos {
		case "field", "*", "**", "slice", "array":
			return flip{slug: "text-marshaler-string", from: "object"}, true
		case "map":
			// Both engines write an object there: the reference's is a $ref.
			return flip{slug: "map-value-pointer-only"}, true
		}
	case "PTU", "big.Int":
		switch pos {
		case "map":
			return flip{slug: "map-value-pointer-only", from: "string"}, true
		case "embed":
			// The holder becomes a string, trivially inlined, so as a root it
			// gets a component.
			return flip{slug: "trivial-root-component"}, true
		}
	case "Mixed":
		if pos == "map" {
			return flip{slug: "map-value-mixed-receiver", from: "object"}, true
		}
	case "MixedInt":
		switch pos {
		case "map":
			return flip{slug: "map-value-mixed-receiver", from: "integer"}, true
		case "**":
			return flip{slug: "hooks-behind-pointers"}, true
		}
	case "json.Number":
		return flip{slug: "json-number", from: "string"}, true
	case "EnumColor":
		switch {
		case pos == "**":
			// A tag aimed at the old node fails the type there, which is then
			// described without its methods, as the reference does: no error.
			return flip{slug: "marshaler-enum-type"}, true
		case reach:
			// Embedded, the holder is a struct, which Enum values never retype.
			return flip{slug: "marshaler-enum-type", from: "integer"}, true
		}
	case "MyByte":
		switch {
		case pos == "slice":
			return flip{slug: "byte-slice-base64", from: "array", container: true}, true
		case pointer:
			return flip{slug: "pointer-unsigned-inline"}, true
		}
	case "Blob", "BlobEnum":
		return flip{slug: "byte-slice-base64", from: "array"}, true
	case "Port":
		if pointer {
			return flip{slug: "pointer-unsigned-inline"}, true
		}
	case "XS", "RefDesc":
		if pos == "**" {
			return flip{slug: "exposer-behind-pointers"}, true
		}
	case "IEnum":
		switch pos {
		case "**":
			return flip{slug: "exposer-behind-pointers"}, true
		case "embed":
			return flip{slug: "trivial-root-component"}, true
		}
	case "OneS", "EnumS", "DescS", "NE", "TS", "AnyS", "AllS", "NotS":
		if pos == "**" {
			return flip{slug: "hooks-behind-pointers"}, true
		}
	}
	return flip{}, false
}

const (
	labelJSON = "json.Marshaler"
	labelText = "encoding.TextMarshaler"
	labelPtr  = "pointer-receiver codec"
	labelMap  = "pointer-receiver codec in a map value"
)

// refLabel is the reference engine's StrictMarshalers label of a pool type
// wherever it walks the type: json.Marshaler when the type or its pointer has
// MarshalJSON, else encoding.TextMarshaler for a text marshaler without
// unmarshaler.
var refLabel = map[string]string{
	"Level": labelText, "LevelEnum": labelText, "VT": labelText, "PT": labelText, "PrepFlip": labelText,
	"Mixed": labelJSON, "MixedInt": labelJSON, "big.Int": labelJSON, "XS": labelJSON,
	"OneS": labelJSON, "AnyS": labelJSON, "AllS": labelJSON,
	"EnumColor": labelJSON, "ToneEnum": labelJSON,
}

// declared pool types carry an Exposer, which the reference engine sees
// through one pointer at most and the reflector at any depth.
var declared = map[string]bool{"XS": true, "IEnum": true, "RefDesc": true}

// refEntries are the reference engine's entries for a holder of pool at pos,
// "pool" or "holder" plus the label. An embedded non-struct is a field of its
// own; one with a JSON codec makes the holder an opaque {}.
func refEntries(pool, pos string) []string {
	label := refLabel[pool]
	if label == "" || declared[pool] && pos != "**" {
		return nil
	}
	if pos != "embed" {
		return []string{"pool " + label}
	}
	switch pool {
	case "MixedInt", "EnumColor", "ToneEnum":
		return nil
	case "Level", "LevelEnum":
		return []string{"holder " + label, "pool " + label}
	}
	return []string{"holder " + label}
}

// walkerEntries are the reflector's entries for a holder of pool at pos: the
// expected entries per type and position of its StrictMarshalers contract,
// with the holder of an embed as a root.
func walkerEntries(pool, pos string) []string {
	if pos == "embed" {
		switch pool {
		case "Level", "LevelEnum", "VT", "PT", "PrepFlip":
			// A struct root kept as an object.
			return []string{"holder " + labelText}
		case "PTU":
			return []string{"holder " + labelPtr}
		case "Mixed", "big.Int", "OneS", "AnyS", "AllS":
			return []string{"holder " + labelJSON}
		}
		return nil
	}
	switch pool {
	case "PT":
		if pos == "field" || pos == "array" {
			return []string{"pool " + labelPtr}
		}
	case "PTU":
		switch pos {
		case "field", "array":
			return []string{"pool " + labelPtr}
		case "map":
			return []string{"pool " + labelMap}
		}
	case "Mixed", "MixedInt":
		if pos != "map" {
			return []string{"pool " + labelJSON}
		}
	case "big.Int":
		if pos == "map" {
			return []string{"pool " + labelMap}
		}
		return []string{"pool " + labelJSON}
	case "OneS", "AnyS", "AllS":
		return []string{"pool " + labelJSON}
	}
	return nil
}

// flipSlug is the listed flip class of c in config. In strict, a report that
// differs from the reference's is strict-report; a report the reference does
// not make at all is a new failure instead.
func flipSlug(c genCase, config string) (string, bool) {
	if config == "strict" {
		ref, cur := refEntries(c.Pool, c.Position), walkerEntries(c.Pool, c.Position)
		if len(ref) > 0 && !slices.Equal(ref, cur) {
			return "strict-report", true
		}
	}
	f, ok := flipOf(c.Pool, c.Position)
	return f.slug, ok
}

// dialectKeys are the keys the tag dialect reads behind an items. or
// additionalProperties. prefix.
var dialectKeys = []string{
	"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf",
	"minLength", "maxLength", "pattern", "format", "title", "description", "enum",
	"readOnly", "writeOnly", "deprecated", "minItems", "maxItems", "uniqueItems",
	"minProperties", "maxProperties", "contentEncoding", "contentMediaType",
}

var oldTypeKeys = map[string][]string{
	"integer": {"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"},
	"number":  {"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"},
	"boolean": {"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"},
	"string":  {"minLength", "maxLength", "pattern", "format"},
	"array":   {"minItems", "maxItems", "uniqueItems"},
	"object":  {"minProperties", "maxProperties"},
}

var valueKeys = []string{"enum", "const", "default", "example", "examples"}

// mismatched reports whether key, relative to a node whose JSON type was
// from, is on that type's list. Annotations never are, behind a prefix or not.
func mismatched(from, key string) bool {
	last := key[strings.LastIndex(key, ".")+1:]
	switch {
	case strings.HasPrefix(last, "x-") || slices.Contains([]string{"title", "description", "doc", "deprecated", "readOnly", "writeOnly"}, last):
		return false
	case from == "array" && strings.HasPrefix(key, "items."),
		from == "object" && strings.HasPrefix(key, "additionalProperties."):
		return true
	}
	return slices.Contains(oldTypeKeys[from], key) || slices.Contains(valueKeys, key)
}

// collections are the named slices that become definitions; elements are the
// pool types that are definitions as an element or map value, by position.
var (
	collections = map[string]bool{"StrList": true, "Blob": true, "BlobEnum": true}
	elements    = map[string]bool{
		"StrList": true, "Leaf": true, "Blob": true, "BlobEnum": true, "XS": true, "OneS": true,
		"EnumS": true, "NE": true, "AnyS": true, "AllS": true, "NotS": true, "EnumColor": true,
	}
)

func elementDefinition(pool, pos string) bool {
	if pool == "Mixed" || pool == "MixedInt" {
		// As a map value it is a string, inlined.
		return pos != "map"
	}
	return elements[pool]
}

// oldEnum pool types return Enum values of the JSON type their node had
// before it flips.
var oldEnum = map[string]bool{"LevelEnum": true, "BlobEnum": true, "MixedInt": true}

// enumErrors are the pool types whose Enum values the scalar they are written
// as does not admit, by the error that refuses them wherever they are a
// scalar node. Embedded, ToneEnum promotes its MarshalJSON and leaves the
// holder an opaque {}; CodeEnum, with no codec, is a field of its own.
var enumErrors = map[string]string{"CodeEnum": "err-enum-value-type", "ToneEnum": "err-enum-mixed-types"}

// failSlug is the accepted error of c in config. The pool type's own Enum
// comes first, then the checks on named collections and component elements,
// then those on a flipped node, then the StrictMarshalers labels the
// reference never gives.
func failSlug(c genCase, config string) (string, bool) {
	if s, ok := enumErrors[c.Pool]; ok && (c.Pool != "ToneEnum" || c.Position != "embed") {
		return s, true
	}
	key, _, _ := strings.Cut(c.Tags, ":")
	prefix, rest, prefixed := strings.Cut(key, ".")
	prefixed = prefixed && (prefix == "items" || prefix == "additionalProperties")
	elementPos := c.Position == "slice" || c.Position == "array" || c.Position == "map"
	if prefixed && slices.Contains(dialectKeys, rest) {
		if !elementPos && collections[c.Pool] {
			return "err-items-named-collection", true
		}
		if elementPos && elementDefinition(c.Pool, c.Position) {
			return "err-items-component-element", true
		}
	}
	f, flipped := flipOf(c.Pool, c.Position)
	if flipped && f.from != "" {
		if oldEnum[c.Pool] || c.Pool == "PrepFlip" {
			return "err-flipped-constraint", true
		}
		target := key
		if elementPos && !f.container {
			target = rest
		}
		if key != "" && mismatched(f.from, target) && tagTakesEffect(c) {
			return "err-flipped-constraint", true
		}
	}
	if config == "strict" && len(refEntries(c.Pool, c.Position)) == 0 {
		cur := walkerEntries(c.Pool, c.Position)
		switch {
		case len(cur) == 0:
		case strings.HasSuffix(cur[0], labelMap):
			return "err-strict-map-value", true
		case strings.HasSuffix(cur[0], labelPtr):
			return "err-strict-pointer-receiver", true
		}
	}
	return "", false
}

// tagTakesEffect reports whether c's tag changes the reference engine's
// output against the untagged holder of the same pool type and position: a
// tag that engine ignores stays ignored, so it never constrains an old node.
func tagTakesEffect(c genCase) bool {
	u, ok := untagged()[c.Pool+" "+c.Position]
	return ok && refDefault(c) != refDefault(u)
}

var untagged = sync.OnceValue(func() map[string]genCase {
	m := map[string]genCase{}
	for _, c := range genCases {
		if c.Tags == "" {
			m[c.Pool+" "+c.Position] = c
		}
	}
	return m
})

// refDefault is the reference engine's default output for c, with the
// holder's component renamed so that holders of one pool type compare.
func refDefault(c genCase) string {
	_, l := configs[0].New()
	ref := output(false)(l.ReflectComponents([]reflect.Type{c.T}, nil))
	if ref == "error" {
		return ref
	}
	var comps map[string]json.RawMessage
	if err := json.Unmarshal([]byte(ref), &comps); err != nil {
		panic(c.Name + ": " + err.Error())
	}
	if g, ok := comps[c.Name]; ok {
		delete(comps, c.Name)
		comps["G"] = g
	}
	b, err := json.Marshal(comps)
	if err != nil {
		panic(c.Name + ": " + err.Error())
	}
	return string(b)
}

type namedItemsHolder struct {
	F corpus.StrList `json:"f" items.minimum:"1"`
}

func TestAllowlistPredicates(t *testing.T) {
	find := func(pool, pos, tags string) genCase {
		for _, c := range genCases {
			if c.Pool == pool && c.Position == pos && c.Tags == tags {
				return c
			}
		}
		t.Fatalf("no generated case %s %s %q", pool, pos, tags)
		return genCase{}
	}
	namedItems := genCase{"namedItemsHolder", "StrList", "field", `items.minimum:"1"`, reflect.TypeOf(namedItemsHolder{})}
	for _, tc := range []struct {
		c              genCase
		config         string
		flip, accepted string
	}{
		// One flip per class of a node whose JSON type changes.
		{find("Level", "field", ""), "default", "text-marshaler-string", ""},
		{find("json.Number", "map", ""), "default", "json-number", ""},
		// The old object's key, which the reference ignores behind its $ref, stays
		// ignored: not mismatched.
		{find("Mixed", "map", `additionalProperties.minProperties:"1"`), "default", "map-value-mixed-receiver", ""},
		// The old array's keyword, which the reference applies beside the $ref.
		{find("Blob", "field", `maxItems:"9"`), "default", "byte-slice-base64", "err-flipped-constraint"},
		// An annotation on the removed element node is not mismatched.
		{find("MyByte", "slice", `items.title:"T"`), "default", "byte-slice-base64", ""},
		{find("LevelEnum", "**", ""), "default", "text-marshaler-string", "err-flipped-constraint"},
		{find("EnumColor", "field", ""), "default", "marshaler-enum-type", ""},
		{find("EnumColor", "field", `minimum:"1"`), "default", "marshaler-enum-type", "err-flipped-constraint"},
		{find("EnumColor", "**", `minimum:"1"`), "default", "marshaler-enum-type", ""},
		{find("EnumColor", "slice", `items.minimum:"1"`), "default", "marshaler-enum-type", "err-items-component-element"},
		{find("EnumColor", "field", ""), "strict", "strict-report", ""},
		{find("CodeEnum", "embed", ""), "default", "", "err-enum-value-type"},
		{find("ToneEnum", "map", `additionalProperties.minimum:"1"`), "default", "", "err-enum-mixed-types"},
		{find("ToneEnum", "embed", ""), "default", "", ""},
		{namedItems, "default", "", "err-items-named-collection"},
		{find("PT", "field", ""), "strict", "strict-report", ""},
		{find("PTU", "map", ""), "strict", "map-value-pointer-only", "err-strict-map-value"},
		{find("Leaf", "map", ""), "default", "", ""},
	} {
		name := tc.c.Pool + " " + tc.c.Position + " " + tc.c.Tags + " " + tc.config
		if got, _ := flipSlug(tc.c, tc.config); got != tc.flip {
			t.Errorf("%s: flipSlug = %q, want %q", name, got, tc.flip)
		}
		if got, _ := failSlug(tc.c, tc.config); got != tc.accepted {
			t.Errorf("%s: failSlug = %q, want %q", name, got, tc.accepted)
		}
	}
}

// TestGeneratedCaseDomain pins that every generated case names a pool type and
// a position the predicates know, and that every slug they return is listed.
func TestGeneratedCaseDomain(t *testing.T) {
	names := map[string]bool{}
	for _, c := range genCases {
		if names[c.Name] {
			t.Errorf("%s repeats a name", c.Name)
		}
		names[c.Name] = true
		if !slices.Contains(genPools, c.Pool) || !slices.Contains(genPositions, c.Position) {
			t.Errorf("%s: unknown pool type %q or position %q", c.Name, c.Pool, c.Position)
		}
		for _, config := range []string{"default", "strict"} {
			if s, ok := flipSlug(c, config); ok && !slices.Contains(corpus.FlipSlugs, s) {
				t.Errorf("%s %s: flipSlug %q is not a flip slug", c.Name, config, s)
			}
			if s, ok := failSlug(c, config); ok && !slices.Contains(corpus.ErrorSlugs, s) {
				t.Errorf("%s %s: failSlug %q is not an error slug", c.Name, config, s)
			}
		}
	}
}
