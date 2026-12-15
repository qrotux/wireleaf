package reflector

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/jsonshape"
)

// baselineType is the JSON type swaggest's rules give the non-pointer type t
// at every reach, or "" where they give no single type the walker could
// differ from: a declared schema, an interface, an opaque codec struct.
func baselineType(t reflect.Type) string {
	switch {
	case declares(t), t.Kind() == reflect.Interface, t == rawMessageType, opaqueCodecStruct(t):
		return ""
	case t == numberType:
		return "string"
	}
	if n := fixedSchema(t); n != nil {
		return singleType(n.Types)
	}
	// swaggest's strings: a text pair without MarshalJSON, or a struct whose
	// pointer reads text.
	if implements(t, textUnmarshalerType) && implements(t, textMarshalerType) && !implements(t, jsonMarshalerType) ||
		t.Kind() == reflect.Struct && reflect.PointerTo(t).Implements(textUnmarshalerType) {
		return "string"
	}
	return kindType(t)
}

// walkerType is the JSON type the walker's codec and kind rules give the
// non-pointer type t at a reach, before any schema method runs.
func walkerType(t reflect.Type, visible bool) string {
	switch {
	case declares(t), t.Kind() == reflect.Interface, t == rawMessageType, opaqueCodecStruct(t):
		return ""
	}
	if n := fixedSchema(t); n != nil {
		return singleType(n.Types)
	}
	if textString(t, visible, false) || t.Kind() == reflect.Slice && base64Slice(t, visible) {
		return "string"
	}
	return kindType(t)
}

// enumType is the one scalar JSON type the Enum or NamedEnum values of the
// non-pointer scalar type t share, null counting for none, when a MarshalJSON
// visible at the reach writes t and its kind does not admit some value. It is
// "" otherwise, also for an Enum that fails or is skipped, whose failure the
// hooks meet, so that a reach never sees half a flip.
func (w *walker) enumType(t reflect.Type, visible bool) string {
	kind := kindType(t)
	switch kind {
	case "", "object", "array":
		return ""
	}
	if declares(t) || fixedSchema(t) != nil {
		return ""
	}
	if c, _ := visibleCodec(t, visible); c.MarshalJSON == jsonshape.NoMethod {
		return ""
	}
	vals, _, fail := w.typeEnum(t, reflect.Value{})
	if fail != nil {
		return ""
	}
	var typ string
	foreign := false
	for _, v := range vals {
		b, ok := admits(kind, v)
		if len(b) == 0 {
			return ""
		}
		var vt string
		switch b[0] {
		case 'n':
			continue
		case '"':
			vt = "string"
		case 't', 'f':
			vt = "boolean"
		case '{', '[':
			return ""
		default:
			vt = "number"
			if _, ok := admits("integer", v); ok {
				vt = "integer"
			}
		}
		foreign = foreign || !ok
		switch {
		case typ == "" || typ == vt:
			typ = vt
		case (typ == "integer" || typ == "number") && (vt == "integer" || vt == "number"):
			typ = "number"
		default:
			return ""
		}
	}
	if !foreign {
		return ""
	}
	return typ
}

func kindType(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		return "object"
	case reflect.Slice, reflect.Array:
		return "array"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.String:
		return "string"
	}
	return ""
}

// singleType is the one JSON type besides null in types, or "".
func singleType(types []string) string {
	var out string
	for _, s := range types {
		switch {
		case s == "null":
		case out != "":
			return ""
		default:
			out = s
		}
	}
	return out
}

// nodeType is the JSON type of n, t's node at a reach: a reference to t is
// read through t's definition.
func (w *walker) nodeType(n *apidoc.IRNode, t reflect.Type) string {
	if n.Kind == apidoc.KindRef {
		d := w.defs[t]
		if d == nil || n.Ref != w.name(t) {
			return ""
		}
		n = d.node
		if w.census() || n == nil {
			n = d.own
		}
		if n == nil {
			return ""
		}
	}
	switch n.Kind {
	case apidoc.KindRef, apidoc.KindOpaque, apidoc.KindCombinator:
		return ""
	}
	return singleType(n.Types)
}

// flipped reports the old and new JSON types of t's node n at a reach where
// its write methods are visible or not. A node flips when swaggest's rules,
// which read t's kind or fields, give another JSON type than what
// encoding/json writes through a codec method; a tag, an Enum value or a
// Preparer result aimed at the old type is refused there, so that it never
// lands silently on a node of another type. A node that does not carry the
// type the codec rules give it, such as a reference to a struct root kept as
// an object, does not flip.
func (w *walker) flipped(t reflect.Type, n *apidoc.IRNode, visible bool) (old, cur string, ok bool) {
	old, cur = baselineType(t), w.enumType(t, visible)
	if cur == "" {
		cur = walkerType(t, visible)
	}
	if old == "" || cur == "" || old == cur || w.nodeType(n, t) != cur {
		return "", "", false
	}
	return old, cur, true
}

// baselineRef reports that swaggest's rules write t as a $ref: a named type
// whose schema is more than a scalar with annotations.
func (w *walker) baselineRef(t reflect.Type) bool {
	if !definable(t) {
		return false
	}
	switch baselineType(t) {
	case "object", "array":
		return true
	case "":
		return false
	}
	if enumer(t) || namedEnumer(t) {
		return true
	}
	if preparer(t) {
		return w.oldPrepared(t)
	}
	return false
}

// oldPrepared reports that t's Preparer, run on the scalar node of t's old
// type, makes that node more than a scalar with annotations. A Preparer that
// fails there leaves it scalar.
func (w *walker) oldPrepared(t reflect.Type) bool {
	if v, ok := w.oldRefs[t]; ok {
		return v
	}
	stub := &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{baselineType(t)}}
	if isUnsigned(t.Kind()) {
		zero := 0.0
		stub.Minimum = &zero
	}
	v := false
	if raw, err := json.Marshal(stub); err == nil {
		if out, fail := w.prepared(t, raw, reflect.Value{}, t, nil); fail == nil {
			if n, err := w.ingest(out, t, w.name(t), ingestion{prepared: true}); err == nil {
				v = !trivial(n, t)
			}
		}
	}
	if w.oldRefs == nil {
		w.oldRefs = map[reflect.Type]bool{}
	}
	w.oldRefs[t] = v
	return v
}

// oldTypeKeys are the validation keys of each old JSON type that a tag, a
// Preparer or an Enum value may not aim at once the node flips.
var oldTypeKeys = map[string][]string{
	"integer": {"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"},
	"number":  {"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"},
	"boolean": {"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"},
	"string":  {"minLength", "maxLength", "pattern", "format"},
	"array":   {"minItems", "maxItems", "uniqueItems"},
	"object":  {"minProperties", "maxProperties"},
}

var valueKeys = []string{"enum", "const", "default", "example", "examples"}

// structuralKeys are the keys that give an object or an array its structure.
var structuralKeys = map[string][]string{
	"object": {"properties", "required", "additionalProperties"},
	"array":  {"items"},
}

// annotationKey reports a key that describes a node without constraining
// it, which moves to the new node.
func annotationKey(k string) bool {
	switch k {
	case "title", "description", "doc", "deprecated", "readOnly", "writeOnly":
		return true
	}
	return strings.HasPrefix(k, "x-")
}

// article is the indefinite article of a JSON type name.
func article(typ string) string {
	if strings.ContainsRune("aeiou", rune(typ[0])) {
		return "an " + typ
	}
	return "a " + typ
}

// jsonTypes maps a flipped node's JSON type to a Go type whose kind reads an
// enum tag's comma list as that JSON type.
var jsonTypes = map[string]reflect.Type{
	"string":  reflect.TypeFor[string](),
	"integer": reflect.TypeFor[int64](),
	"number":  reflect.TypeFor[float64](),
}

// flipTags checks the tag keys under prefix that reach t's node n at a reach
// where its write methods are visible or not. When the node flips, a
// constraint key of the old JSON type that swaggest's dialect applies to the
// old node is an error, and so is a value tag holding a value of a type the
// new node does not admit, read as that dialect reads it; a key the dialect
// never reads there is removed from the returned tag, so it stays ignored.
// enumAs, when set, is the Go type the tag's enum list is read by: the new
// node's, since the old one's no longer describes the values. own marks the
// field's own node, whose value tags the dialect reads.
func (w *walker) flipTags(n *apidoc.IRNode, t reflect.Type, visible bool, tag reflect.StructTag, prefix, path string, own bool) (_ reflect.StructTag, enumAs reflect.Type, _ error) {
	t = apidoc.DerefType(t)
	old, cur, ok := w.flipped(t, n, visible)
	if !ok {
		return tag, nil, nil
	}
	ref := w.baselineRef(t)
	drop := map[string]bool{}
	set := map[string]string{}
	seen := map[string]bool{}
	for _, k := range tagKeys(tag) {
		if seen[k] || !strings.HasPrefix(k, prefix) || k == prefix {
			continue
		}
		seen[k] = true
		rel := k[len(prefix):]
		if i := strings.LastIndexByte(rel, '.'); i >= 0 {
			// Below the node: only its old structure took these keys.
			sub := map[string]string{"object": "additionalProperties.", "array": "items."}[old]
			if sub != "" && strings.HasPrefix(rel, sub) && !annotationKey(rel[i+1:]) && w.oldElementTakes(tag, t, prefix, k, ref) {
				return "", nil, flipTagError(path, k, old, cur)
			}
			continue
		}
		switch {
		case annotationKey(rel):
		case ignoredOn(rel, ref, own):
			drop[k] = true
		case slices.Contains(valueKeys, rel):
			vals, err := oldValues(tag, t, k, rel, old, own, path)
			if err != nil {
				return "", nil, err
			}
			for _, v := range vals {
				if _, ok := admits(cur, v); !ok {
					return "", nil, flipTagError(path, k, old, cur)
				}
			}
			if len(vals) > 0 {
				set[k] = valueText(rel, vals)
			}
		case slices.Contains(oldTypeKeys[old], rel) && oldDialectTakes(tag.Get(k), rel):
			return "", nil, flipTagError(path, k, old, cur)
		}
	}
	return retag(tag, drop, set), jsonTypes[cur], nil
}

func flipTagError(path, key, old, cur string) error {
	return fmt.Errorf("reflector: %s: tag %s constrains %s but the field is written as %s", path, key, article(old), article(cur))
}

// ignoredOn reports a key the dialect never reads on a node: an element
// written as a $ref takes no tag, and a field's $ref takes no enum.
func ignoredOn(key string, ref, own bool) bool {
	switch {
	case !ref:
		return false
	case own:
		return key == "enum"
	}
	return key == "enum" || slices.ContainsFunc(dialectKeys, func(d struct {
		key  string
		kind byte
	}) bool {
		return d.key == key
	})
}

// oldDialectTakes reports whether the dialect's scalar key rel with the
// value raw changed the node it was written onto: a value that does not
// parse is the dialect's error, and a zero lower bound or a false flag
// writes nothing.
func oldDialectTakes(raw, rel string) bool {
	for _, d := range dialectKeys {
		if d.key != rel {
			continue
		}
		switch d.kind {
		case 's':
			return raw != ""
		case 'f':
			_, err := strconv.ParseFloat(raw, 64)
			return err == nil
		case 'i':
			v, err := strconv.ParseInt(raw, 10, 64)
			return err == nil && (v != 0 || !strings.HasPrefix(rel, "min"))
		case 'b':
			v, err := strconv.ParseBool(raw)
			return err == nil && v
		}
	}
	return false
}

// oldValues are the values swaggest's dialect reads from the value tag k,
// rel under the node's prefix, by t's old JSON type old: the values checked,
// and written when the new node admits them. A value it cannot read by that
// type is read later by the new one. A scalar enum on an old array is the
// dialect's own error, which stays.
func oldValues(tag reflect.StructTag, t reflect.Type, k, rel, old string, own bool, path string) ([]any, error) {
	raw := tag.Get(k)
	stub := &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{old}}
	switch old {
	case "array":
		stub.Kind = apidoc.KindArray
	case "object":
		stub.Kind = apidoc.KindObject
	}
	switch {
	case rel == "enum":
		vals := enumValues(raw, t)
		if len(vals) > 0 && old == "array" {
			if _, err := enumify(stub, vals, path); err != nil {
				return nil, err
			}
		}
		return vals, nil
	case !own:
		return nil, nil
	case rel == "examples":
		var more []any
		if json.Unmarshal([]byte(raw), &more) != nil {
			return nil, nil
		}
		return more, nil
	}
	if v, ok, err := inlineValue(stub, []string{old}, tag, rel); err == nil && ok {
		return []any{v}, nil
	}
	return nil, nil
}

// oldElementTakes reports whether swaggest's dialect writes the tag key k,
// below prefix, inside t's old node: into the shared definition a
// $ref names, or onto the inline elements it walked.
func (w *walker) oldElementTakes(tag reflect.StructTag, t reflect.Type, prefix, k string, ref bool) bool {
	if ref {
		return slices.Contains(constrainedKeys(tag, t, prefix, false, map[reflect.Type]bool{}), k)
	}
	var sub string
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		sub = prefix + "items."
	case reflect.Map:
		sub = prefix + "additionalProperties."
	default:
		return false
	}
	if !strings.HasPrefix(k, sub) {
		return false
	}
	et := apidoc.DerefType(t.Elem())
	elemRef := w.baselineRef(et)
	rel := k[len(sub):]
	if strings.ContainsRune(rel, '.') {
		return !elemRef && w.oldElementTakes(tag, et, sub, k, false)
	}
	if elemRef {
		return false
	}
	if rel == "enum" {
		return len(enumValues(tag.Get(k), et)) > 0
	}
	return slices.ContainsFunc(dialectKeys, func(d struct {
		key  string
		kind byte
	}) bool {
		return d.key == rel
	})
}

// valueText is the tag text the dialect reads back as vals, the values the
// value tag rel held as swaggest's dialect reads them: a JSON list for an
// enum or examples, else the one value, a string as itself, which is how the
// new node's type reads it.
func valueText(rel string, vals []any) string {
	if rel != "enum" && rel != "examples" {
		if s, ok := vals[0].(string); ok {
			return s
		}
		b, _ := json.Marshal(vals[0])
		return string(b)
	}
	b, _ := json.Marshal(vals)
	return string(b)
}

// retag is tag with the keys in drop removed and those in set given the
// value there.
func retag(tag reflect.StructTag, drop map[string]bool, set map[string]string) reflect.StructTag {
	if len(drop) == 0 && len(set) == 0 {
		return tag
	}
	var b strings.Builder
	seen := map[string]bool{}
	for _, k := range tagKeys(tag) {
		if drop[k] || seen[k] {
			continue
		}
		seen[k] = true
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		v, ok := set[k]
		if !ok {
			v = tag.Get(k)
		}
		b.WriteString(k + ":" + strconv.Quote(v))
	}
	return reflect.StructTag(b.String())
}

// flipEnum refuses an Enum or NamedEnum value of t that the node n, t's
// walked shape at a reach, does not admit once its JSON type flips.
func flipEnum(t reflect.Type, n *apidoc.IRNode, vals []any, path string) error {
	old, cur := baselineType(t), singleType(n.Types)
	if old == "" || cur == "" || old == cur {
		return nil
	}
	for _, v := range vals {
		if b, ok := admits(cur, v); !ok {
			method := enumMethod(t)
			return fmt.Errorf("reflector: %s: %v.%s value %s constrains %s but the type is written as %s",
				path, methodOwner(t, method), method, b, article(old), article(cur))
		}
	}
	return nil
}

// scalarEnum refuses an Enum or NamedEnum value of t that the scalar node n,
// t's walked shape at a reach, does not admit outside a flip. marshaler
// reports a MarshalJSON visible at the reach: its values then take the node's
// type only when they share one, so values of several JSON types are named,
// and an object or array value is named before a scalar the kind refuses.
func scalarEnum(t reflect.Type, n *apidoc.IRNode, vals []any, marshaler bool, path string) error {
	typ := singleType(n.Types)
	if n.Kind != apidoc.KindScalar || typ == "" {
		return nil
	}
	method := enumMethod(t)
	refused := func(b []byte) error {
		return fmt.Errorf("reflector: %s: %v.%s value %s is not %s, the JSON type the type is written as; return values of that type",
			path, methodOwner(t, method), method, b, article(typ))
	}
	if marshaler {
		var kinds []string
		var nested []byte
		number := "integer"
		for _, v := range vals {
			b, err := json.Marshal(v)
			if err != nil || len(b) == 0 {
				continue
			}
			var k string
			switch b[0] {
			case 'n':
				continue
			case '{', '[':
				if nested == nil {
					nested = b
				}
				continue
			case '"':
				k = "string"
			case 't', 'f':
				k = "boolean"
			default:
				k = "number"
				if _, ok := admits("integer", v); !ok {
					number = "number"
				}
			}
			if !slices.Contains(kinds, k) {
				kinds = append(kinds, k)
			}
		}
		if len(kinds) > 1 {
			names := make([]string, len(kinds))
			for i, k := range kinds {
				if k == "number" {
					k = number
				}
				names[i] = article(k)
			}
			return fmt.Errorf("reflector: %s: %v.%s values are of several JSON types (%s); a type with MarshalJSON takes its JSON type from its Enum values only when they share one",
				path, methodOwner(t, method), method, strings.Join(names, ", "))
		}
		if nested != nil {
			return refused(nested)
		}
	}
	for _, v := range vals {
		if b, ok := admits(typ, v); !ok {
			return refused(b)
		}
	}
	return nil
}

// admits reports whether a node of JSON type typ admits the value v, and v's
// JSON text. null is a matter of the node's nullability, not of its type.
func admits(typ string, v any) ([]byte, bool) {
	b, err := json.Marshal(v)
	if err != nil || len(b) == 0 {
		return b, true
	}
	switch b[0] {
	case 'n':
		return b, true
	case '"':
		return b, typ == "string"
	case '{':
		return b, typ == "object"
	case '[':
		return b, typ == "array"
	case 't', 'f':
		return b, typ == "boolean"
	}
	f, err := strconv.ParseFloat(string(b), 64)
	return b, typ == "number" || typ == "integer" && err == nil && f == math.Trunc(f)
}

// flipPrepared refuses a Preparer result on t's flipped node that aims at
// the old JSON type: a structural or validation key of the old type added or
// changed, or a value key holding a value the new type does not admit. in is
// the Preparer's input, whose type is the new node's.
func flipPrepared(t reflect.Type, in, out []byte, path string) error {
	var before, after map[string]any
	if json.Unmarshal(in, &before) != nil || json.Unmarshal(out, &after) != nil {
		return nil
	}
	old, cur := baselineType(t), typeOfSchema(before["type"])
	if old == "" || cur == "" || old == cur {
		return nil
	}
	refused := func() error {
		return fmt.Errorf("reflector: %s: %v.PrepareJSONSchema targets %s but the type is written as %s",
			path, methodOwner(t, "PrepareJSONSchema"), article(old), article(cur))
	}
	for _, k := range slices.Concat(structuralKeys[old], oldTypeKeys[old], valueKeys) {
		v, ok := after[k]
		if !ok || reflect.DeepEqual(before[k], v) {
			continue
		}
		vals := []any{v}
		switch {
		case !slices.Contains(valueKeys, k):
			return refused()
		case k == "enum" || k == "examples":
			vals, _ = v.([]any)
		}
		for _, x := range vals {
			if _, ok := admits(cur, x); !ok {
				return refused()
			}
		}
	}
	return nil
}

// typeOfSchema is the one JSON type besides null a schema's type keyword
// names, or "".
func typeOfSchema(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case []any:
		var types []string
		for _, s := range v {
			if s, ok := s.(string); ok {
				types = append(types, s)
			}
		}
		return singleType(types)
	}
	return ""
}
