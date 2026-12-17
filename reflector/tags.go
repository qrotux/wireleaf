package reflector

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/internal/schemaref"
)

// dialectKeys are the scalar keywords swaggest's tag dialect reads, each under
// the tag name it gives the keyword's Go field (first letter lower-cased), in
// the field order its parse errors are joined in.
var dialectKeys = []struct {
	key  string
	kind byte // 's' string, 'f' float, 'i' int, 'b' bool
}{
	{"iD", 's'}, {"schema", 's'}, {"ref", 's'}, {"comment", 's'}, {"title", 's'}, {"description", 's'},
	{"readOnly", 'b'}, {"writeOnly", 'b'}, {"deprecated", 'b'},
	{"multipleOf", 'f'}, {"maximum", 'f'}, {"exclusiveMaximum", 'f'}, {"minimum", 'f'}, {"exclusiveMinimum", 'f'},
	{"maxLength", 'i'}, {"minLength", 'i'}, {"pattern", 's'}, {"maxItems", 'i'}, {"minItems", 'i'}, {"uniqueItems", 'b'},
	{"maxProperties", 'i'}, {"minProperties", 'i'}, {"format", 's'}, {"contentMediaType", 's'}, {"contentEncoding", 's'},
}

// exoticTags are dialect keys whose keyword the IR does not model.
var exoticTags = map[string]string{"iD": "$id", "schema": "$schema", "comment": "$comment"}

// stringOptionRefused are the keywords that would constrain the Go value a
// ,string field quotes, not the JSON string it is written as.
var stringOptionRefused = []string{
	"minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf",
	"minLength", "maxLength", "pattern", "format",
}

// clearKeyword is the value of a string keyword a "-" tag removes.
type clearKeyword struct{}

// tagSite is where a field's tags reach while its type is walked: the tag,
// the prefix its keys carry at this depth, and the field's path.
type tagSite struct {
	tag    reflect.StructTag
	prefix string
	path   string
}

func (s *tagSite) elem(prefix string) *tagSite {
	if s == nil {
		return nil
	}
	return &tagSite{tag: s.tag, prefix: s.prefix + prefix, path: s.path}
}

// dialectErr is an error raised while a field's tags are read, reported
// under the root being reflected.
func (w *walker) dialectErr(err error) error {
	return fmt.Errorf("reflector: reflecting %v: %w", w.root, err)
}

// trailPath is the path a tag error names: the property names from
// the reflected root, "[]" and "{}" for elements, then name.
func (w *walker) trailPath(name string) string {
	return strings.Join(append(slices.Clone(w.trail), name), ".")
}

// conversion is what a node gets only once the walk and the property hooks
// are done: the `component` tag sees a node without it.
type conversion struct {
	exotic string // the first keyword the IR does not model
	ref    string
	refKey string // the tag that wrote ref
	// tagged are the keywords the field's tags set, the only ones besides
	// annotations a ref keeps.
	tagged map[string]any
	enum   []any
	// names are a NamedEnum's names, written beside the enum.
	names []string
	// enumFrom is the method that listed an element's enum, which a ref tag
	// cannot carry.
	enumFrom string
	// ap is a blank field's additionalProperties tag, which a ref keeps.
	ap any
}

// finish applies c to n: an exotic keyword is refused first, then a ref
// replaces the node, else an enum lists its values.
func finish(n *apidoc.IRNode, c conversion, path string) (*apidoc.IRNode, error) {
	if c.exotic != "" {
		return nil, pathErrorf(path, "keyword %q is outside the typed IR", c.exotic)
	}
	if c.ref != "" {
		if len(c.enum) > 0 {
			return nil, pathErrorf(path, `keyword "enum" from %s is not representable on the $ref of tag %s; drop the tag or the method`, c.enumFrom, c.refKey)
		}
		return toRef(n, c, path)
	}
	if len(c.enum) == 0 {
		return n, nil
	}
	n, err := enumify(n, c.enum, path)
	if err != nil || len(c.names) == 0 {
		return n, err
	}
	if n, err = withExtension(n, "x-enum-names", c.names); err != nil {
		return nil, pathErrorf(path, "%w", err)
	}
	return n, nil
}

// applyTags writes the dialect's scalar keywords found under prefix onto n,
// except those settled at conversion, which it returns. The keywords are
// judged by types, n's JSON types, and by t, the Go type whose integer kind
// bounds them or whose array length fixes the counts, nil where none applies.
func (w *walker) applyTags(n *apidoc.IRNode, types []string, t reflect.Type, tag reflect.StructTag, prefix, path string) (*apidoc.IRNode, conversion, error) {
	kw := map[string]any{}
	var (
		errs []string
		c    conversion
		// wide are the number keywords beyond a float64, refused once the
		// keyword is known to apply.
		wide []string
	)
	for _, d := range dialectKeys {
		name := prefix + d.key
		raw, ok := tag.Lookup(name)
		if !ok {
			continue
		}
		switch d.kind {
		case 's':
			// swaggest's string reader: "-" removes a value already there.
			if raw == "-" && stringKeyword(n, d.key) != "" {
				kw[d.key] = clearKeyword{}
				continue
			}
			kw[d.key] = raw
		case 'f':
			v, err := strconv.ParseFloat(raw, 64)
			if errors.Is(err, strconv.ErrRange) {
				wide = append(wide, d.key)
				continue
			}
			if err != nil {
				errs = append(errs, fmt.Sprintf("failed to parse float value %s in tag %s: %v", raw, name, err))
				continue
			}
			// A -0 bounds or divides as 0 does and is written as 0.
			if v == 0 {
				v = 0
			}
			kw[d.key] = v
		case 'i':
			v, err := strconv.ParseInt(raw, 10, 64)
			if err != nil {
				errs = append(errs, fmt.Sprintf("failed to parse int value %s in tag %s: %v", raw, name, err))
				continue
			}
			kw[d.key] = int(v)
		case 'b':
			v, err := strconv.ParseBool(raw)
			if err != nil {
				errs = append(errs, fmt.Sprintf("failed to parse bool value %s in tag %s: %v", raw, name, err))
				continue
			}
			kw[d.key] = v
		}
	}
	if len(errs) > 0 {
		return nil, c, pathErrorf(path, "%s", strings.Join(errs, ", "))
	}
	if err := w.checkKeys(n, types, tag, prefix, path); err != nil {
		return nil, c, err
	}
	// A count on a Go array meets its fixed length before the count rules,
	// which leaves a negative count there to the length error.
	if t != nil {
		if err := fixedLength(n, t, tag, prefix, path); err != nil {
			return nil, c, err
		}
	}
	if len(wide) > 0 {
		k := prefix + wide[0]
		return nil, c, rangeErr(path, k, tag.Get(k), rangeName(t, types, tag, prefix))
	}
	if err := keywordValues(tag, kw, prefix, path); err != nil {
		return nil, c, err
	}
	if err := kindFormat(t, types, tag, prefix, path); err != nil {
		return nil, c, err
	}
	if err := kindBound(t, types, tag, kw, prefix, path); err != nil {
		return nil, c, err
	}
	// The format's bounds are derived, like the kind's they replace: a bound
	// tag overwrites them below, and a ref tag drops them as untagged.
	if f := tagFormat(t, types, tag, prefix); f != nil {
		n = formatBounds(n, t, f)
	}
	for _, d := range dialectKeys {
		if k, ok := exoticTags[d.key]; ok && kw[d.key] != nil {
			c.exotic = k
			break
		}
	}
	for k := range exoticTags {
		delete(kw, k)
	}
	c.ref, _ = kw["ref"].(string)
	c.refKey = prefix + "ref"
	delete(kw, "ref")
	if err := refTagCheck(c.ref, prefix+"ref", path); err != nil {
		return nil, c, err
	}
	c.tagged = maps.Clone(kw)
	maps.DeleteFunc(c.tagged, func(_ string, v any) bool { return v == clearKeyword{} })
	n, err := setKeywords(n, kw)
	return n, c, err
}

// refTagCheck refuses the ref tag key's target ref, when set, whose component
// name is not one apidoc accepts, wrapping apidoc's error as the component
// tag does, or apidoc's sentinel with the fix for a target in another document.
func refTagCheck(ref, key, path string) error {
	if ref == "" {
		return nil
	}
	// A bare component name is a relative reference too, so only a scheme, a
	// path or a fragment marks a target in another document.
	if schemaref.External(ref) && strings.ContainsAny(ref, ":/#") {
		return pathErrorf(path, "tag %s: apidoc: %w %q: a $ref into another document, which wireleaf does not resolve; copy that schema into the document with Components.Add(<Name>, apidoc.RawFragment(...)) and reference it by name",
			key, apidoc.ErrInvalidComponentName, ref)
	}
	if err := apidoc.ValidateComponentName(refTagName(ref)); err != nil {
		return pathErrorf(path, "tag %s: %w", key, err)
	}
	return nil
}

// toRef turns n into the reference c's ref tag writes, keeping its
// annotations, those of an Opaque node read from its bytes, the keywords
// tagged and a blank field's additionalProperties.
func toRef(n *apidoc.IRNode, c conversion, path string) (*apidoc.IRNode, error) {
	for _, k := range []struct {
		name string
		set  bool
	}{
		{"properties", len(n.Props) > 0}, {"items", n.Items != nil},
		{"additionalProperties", n.AdditionalProperties != nil && n.AdditionalProperties != c.ap},
		{"enum", len(n.Enum) > 0}, {"anyOf", len(n.AnyOf) > 0}, {"oneOf", len(n.OneOf) > 0}, {"allOf", len(n.AllOf) > 0},
	} {
		if k.set {
			return nil, pathErrorf(path, "keyword %q of the schema tag %s replaces is not representable on its $ref; drop the tag", k.name, c.refKey)
		}
	}
	meta := n
	if n.Kind == apidoc.KindOpaque {
		var err error
		if meta, err = opaqueAnnotations(n); err != nil {
			return nil, err
		}
	}
	// As under a component tag, a keyword the replaced node's type derives
	// (a kind's format and bounds, base64, date-time) describes that node, not
	// the target.
	r := &apidoc.IRNode{
		Kind: apidoc.KindRef, Ref: refTagName(c.ref),
		Title: meta.Title, Description: meta.Description, Deprecated: meta.Deprecated,
		ReadOnly: meta.ReadOnly, WriteOnly: meta.WriteOnly, Default: meta.Default, Examples: meta.Examples,
		AdditionalProperties: n.AdditionalProperties,
	}
	for _, k := range slices.Sorted(maps.Keys(c.tagged)) {
		setKeyword(r, k, c.tagged[k])
	}
	return r, nil
}

// typeHint is the JSON types a default, const or example tag is read by: a
// reference's are its definition's, as swaggest keeps them on the property
// while it reads the tag, or, for one the census writes for a value reach,
// those of the form it stands for.
func (w *walker) typeHint(n *apidoc.IRNode, t reflect.Type) []string {
	if n.Kind != apidoc.KindRef {
		return n.Types
	}
	if types, ok := w.formTypes[n]; ok {
		return types
	}
	t = apidoc.DerefType(t)
	d := w.defs[t]
	switch {
	case d == nil:
		return nil
	case d.node != nil:
		return d.node.Types
	case t.Kind() == reflect.Struct:
		// A struct's type is set before its fields are walked.
		return []string{"object"}
	}
	return nil
}

// inlineValue reads a default, const or example tag as swaggest's
// checkInlineValue does: by the first JSON type of n that parses it, else as
// JSON, else as a bracketed list of strings for an array of strings. A text
// that none of n's types reads is refused at path, on a node with no type
// with the JSON parse error; a number beyond float64 is out of range for t's
// float kind. A JSON null is a value of another type on a typed node unless
// nullable, the field's verdict, admits null; where null is admitted, a node
// with no type or one typed exactly null included, an example takes it and a
// default or const is refused.
func (w *walker) inlineValue(n *apidoc.IRNode, types []string, t reflect.Type, tag reflect.StructTag, key, path string, nullable bool) (any, bool, error) {
	raw, ok := tag.Lookup(key)
	if !ok {
		return nil, false, nil
	}
	has := func(typ string) bool { return slices.Contains(types, typ) }
	wide := false
	if has("number") {
		// NaN and ±Inf, which JSON cannot write, are left to another type or
		// refused as a text no type reads, as enumPart refuses them.
		v, err := strconv.ParseFloat(raw, 64)
		if err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			return v, true, nil
		}
		wide = errors.Is(err, strconv.ErrRange)
	}
	if has("integer") {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err == nil {
			return v, true, nil
		}
		// Above math.MaxInt64 the JSON fallback would round to a float64.
		if v, err := strconv.ParseUint(raw, 10, 64); err == nil {
			return v, true, nil
		}
		// Beyond 64 bits the literal is kept for the range check to name.
		if b, ok := new(big.Int).SetString(raw, 10); ok && errors.Is(err, strconv.ErrRange) {
			return json.Number(b.String()), true, nil
		}
	}
	if has("boolean") {
		if v, err := strconv.ParseBool(raw); err == nil {
			return v, true, nil
		}
	}
	if has("string") {
		return raw, true, nil
	}
	if raw == "" {
		return nil, false, nil
	}
	// json.Unmarshal skips the surrounding whitespace the parsers above refuse,
	// so a padded text is refused here, as an untrimmed enum part is.
	if checked := valueTypes(types); checked != nil && strings.TrimSpace(raw) != raw {
		return nil, false, notOfType(path, key, strconv.Quote(raw), checked)
	}
	var v any
	err := json.Unmarshal([]byte(raw), &v)
	if err == nil && v == nil {
		if checked := checkedTypes(types); checked != nil && !nullable {
			return nil, false, notOfType(path, key, "null", checked)
		}
		if key[strings.LastIndexByte(key, '.')+1:] == "example" {
			return nil, true, nil
		}
		// The IR reads a nil default or const as absent, so a null cannot be
		// written.
		return nil, false, pathErrorf(path, "tag %s value null is not supported: a null default or const cannot be written; drop the tag", key)
	}
	if err == nil {
		return v, true, nil
	}
	if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") &&
		n.Kind == apidoc.KindArray && n.Items != nil && n.Items.Kind != apidoc.KindRef && slices.Contains(n.Items.Types, "string") {
		return strings.Split(raw[1:len(raw)-1], ","), true, nil
	}
	if checked := valueTypes(types); checked != nil {
		if wide {
			kind := reflect.Float64
			if t != nil && kindType(t) == "number" {
				kind = t.Kind()
			}
			return nil, false, rangeErr(path, key, raw, kind.String())
		}
		return nil, false, notOfType(path, key, strconv.Quote(raw), checked)
	}
	return nil, false, pathErrorf(path, "parsing %s as JSON: %w", key, err)
}

// enumValues reads the enum tag key by types, the JSON types of the node n: a
// JSON array as written, its values checked, a null only where nullable, else
// a comma list each part of which one of the types parses. t, the
// dereferenced Go type, sizes an integer or a number where its kind is
// written as that type. Two values JSON writes alike are refused. n is nil
// where no element can take the values.
func enumValues(raw string, n *apidoc.IRNode, types []string, t reflect.Type, key, path string, nullable bool) ([]any, error) {
	if err := paddedArray(raw, key, path); err != nil {
		return nil, err
	}
	var out []any
	array := json.Unmarshal([]byte(raw), &out) == nil
	// A JSON null decodes to a nil slice: a string node reads the text as a
	// one-value comma list, another typed node refuses it as a bare null, and
	// a node with no type finds no values in it.
	if checked := valueTypes(types); array && out == nil && checked != nil {
		if !slices.Contains(checked, "string") {
			return nil, pathErrorf(path, "tag %s value null is a bare null, not a list; write the values as a JSON array", key)
		}
		array = false
	}
	if array {
		// An empty enum, or a null on a node with no type, admits no value;
		// JSON Schema expects at least one.
		if len(out) == 0 {
			return nil, pathErrorf(path, "tag %s lists no values", key)
		}
		if err := checkList(raw, out, types, t, key, path, nullable); err != nil {
			return nil, elementHint(err, n, t, key, func(el []string, et reflect.Type) bool {
				return checkList(raw, slices.Clone(out), el, et, key, path, slices.Contains(el, "null")) == nil
			})
		}
		return out, distinct(out, key, path)
	}
	types = valueTypes(types)
	parts := strings.Split(raw, ",")
	out = make([]any, 0, len(parts))
	for _, s := range parts {
		v, ok, kind := enumPart(s, types, t)
		switch {
		case !ok && kind != "":
			return nil, rangeErr(path, key, s, kind)
		case !ok:
			return nil, elementHint(notOfType(path, key, strconv.Quote(s), types), n, t, key, func(el []string, et reflect.Type) bool {
				_, ok, _ := enumPart(s, checkedTypes(el), et)
				return ok
			})
		}
		out = append(out, v)
	}
	return out, distinct(out, key, path)
}

// paddedArray refuses the tag key's text raw when it is a JSON array with
// JSON's whitespace (space, tab, CR, LF) around it, which json.Unmarshal skips
// and a comma list keeps in its first or last value; any other space leaves
// the text no JSON array.
func paddedArray(raw, key, path string) error {
	if trimmed := strings.Trim(raw, " \t\r\n"); trimmed != raw && strings.HasPrefix(trimmed, "[") && json.Valid([]byte(trimmed)) {
		return pathErrorf(path, "tag %s value %q has surrounding spaces; write the list without them", key, raw)
	}
	return nil
}

// elementHint is err of the enum list that the array or object n refuses,
// pointing at the key that reaches n's elements when fits accepts the whole
// list for an element's types and Go type. t is n's dereferenced Go type,
// whose element sizes the values by its kind.
func elementHint(err error, n *apidoc.IRNode, t reflect.Type, key string, fits func(types []string, et reflect.Type) bool) error {
	pe, ok := err.(*PathError)
	if n == nil || !ok {
		return err
	}
	var et reflect.Type
	if t != nil && slices.Contains([]reflect.Kind{reflect.Slice, reflect.Array, reflect.Map}, t.Kind()) {
		et = apidoc.DerefType(t.Elem())
	}
	for _, e := range elementKeys {
		el := e.elem(n)
		if el == nil {
			continue
		}
		// A node with no type takes any value, and the enum it would be given
		// is refused there.
		if checkedTypes(el.Types) != nil {
			if fits(el.Types, et) {
				return &PathError{Path: pe.Path, Err: fmt.Errorf("%w; put the values on the elements with %s", pe.Err, strings.TrimSuffix(key, "enum")+e.prefix+"enum")}
			}
		}
	}
	return err
}

// distinct refuses the first of vals whose JSON text an earlier one has:
// a comma list reads 1 and true, or 1 and 1.0, as the same value. A float's
// -0 equals 0, so it is compared as 0, though JSON writes it as -0.
func distinct(vals []any, key, path string) error {
	seen := make(map[string]bool, len(vals))
	for _, v := range vals {
		if f, ok := v.(float64); ok && f == 0 {
			v = 0.0
		}
		b, _ := json.Marshal(v)
		if seen[string(b)] {
			return pathErrorf(path, "tag %s lists %s twice", key, b)
		}
		seen[string(b)] = true
	}
	return nil
}

// enumPart parses s by the first of types that reads it, a node with no type
// taking it as written. kind names the Go kind whose range an integer or a
// number s exceeds.
func enumPart(s string, types []string, t reflect.Type) (v any, ok bool, kind string) {
	if types == nil {
		return s, true, ""
	}
	sized := func(typ string, k reflect.Kind) (int, reflect.Kind) {
		if t != nil && kindType(t) == typ {
			return t.Bits(), t.Kind()
		}
		return 64, k
	}
	for _, typ := range []string{"integer", "number", "boolean", "string"} {
		if !slices.Contains(types, typ) {
			continue
		}
		switch typ {
		case "integer":
			bits, k := sized(typ, reflect.Int64)
			var err error
			if k >= reflect.Uint && k <= reflect.Uint64 {
				var u uint64
				if u, err = strconv.ParseUint(strings.TrimPrefix(s, "+"), 10, bits); err == nil {
					return u, true, ""
				}
				// ParseUint reads no sign: a negative integer is out of range.
				if i, ierr := strconv.ParseInt(s, 10, 64); ierr == nil && i == 0 {
					return uint64(0), true, ""
				} else if ierr == nil || errors.Is(ierr, strconv.ErrRange) {
					err = strconv.ErrRange
				}
			} else {
				var i int64
				if i, err = strconv.ParseInt(s, 10, bits); err == nil {
					return i, true, ""
				}
				// A type with no integer kind, such as big.Int, has no range:
				// a literal beyond int64 is kept exactly, as inlineValue keeps it.
				if b, ok := new(big.Int).SetString(s, 10); ok && errors.Is(err, strconv.ErrRange) && (t == nil || kindType(t) != typ) {
					return json.Number(b.String()), true, ""
				}
			}
			if errors.Is(err, strconv.ErrRange) {
				kind = k.String()
			}
		case "number":
			bits, k := sized(typ, reflect.Float64)
			if _, err := strconv.ParseFloat(s, bits); errors.Is(err, strconv.ErrRange) {
				kind = k.String()
				continue
			}
			// The literal's float64 is what encoding/json writes for a float32
			// holding it too.
			if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsInf(f, 0) && !math.IsNaN(f) {
				return f, true, ""
			}
		case "boolean":
			if b, err := strconv.ParseBool(s); err == nil {
				return b, true, ""
			}
		case "string":
			return s, true, ""
		}
	}
	return nil, false, kind
}

// enumify turns n into an enum node listing vals: a combinator or reference
// keeps no enum, and an array or object loses its structure to it.
func enumify(n *apidoc.IRNode, vals []any, path string) (*apidoc.IRNode, error) {
	switch n.Kind {
	case apidoc.KindRef, apidoc.KindCombinator:
		return n, nil
	}
	var open byte
	switch n.Kind {
	case apidoc.KindArray:
		open = '['
	case apidoc.KindObject:
		open = '{'
	}
	if open != 0 {
		for _, v := range vals {
			if v == nil {
				continue
			}
			if b, err := json.Marshal(v); err == nil && len(b) > 0 && b[0] != open {
				return nil, pathErrorf(path, "enum on an array or object lists values of another JSON type; put the enum on its elements with items.enum or additionalProperties.enum")
			}
		}
	}
	// Values all of a typeless object's or array's kind admit what its type
	// beside them admits.
	types := kindTypes(n, n.Types)
	if len(types) == 0 {
		return nil, pathErrorf(path, "enum without a type is not canonical")
	}
	c := *n
	c.Kind, c.Types, c.Enum = apidoc.KindEnum, types, slices.Clone(vals)
	c.Items, c.Props, c.AdditionalProperties = nil, nil, nil
	return &c, nil
}

// fieldTags applies a field's own tags to its property node n in the
// dialect's order: default, const, the scalar keywords, example and examples.
// The enum and ref keywords are returned for the conversion.
func (w *walker) fieldTags(n *apidoc.IRNode, f reflect.StructField, path string, val reflect.Value, nullable bool) (*apidoc.IRNode, conversion, error) {
	types := w.typeHint(n, f.Type)
	t := apidoc.DerefType(f.Type)
	var none conversion
	v, ok, err := w.inlineValue(n, types, t, f.Tag, "default", path, nullable)
	if err != nil {
		return nil, none, err
	}
	if ok {
		if err = checkValue(types, t, "default", v, f.Tag.Get("default"), path); err != nil {
			return nil, none, err
		}
		if n, err = setKeywords(n, map[string]any{"default": v}); err != nil {
			return nil, none, err
		}
	}
	set := map[string]any{}
	if v, ok, err = w.inlineValue(n, types, t, f.Tag, "const", path, nullable); err != nil {
		return nil, none, err
	} else if ok {
		if err = checkValue(types, t, "const", v, f.Tag.Get("const"), path); err != nil {
			return nil, none, err
		}
		set["const"] = v
		if n, err = setKeywords(n, set); err != nil {
			return nil, none, err
		}
	}
	n, c, err := w.applyTags(n, types, t, f.Tag, "", path)
	if err != nil {
		return nil, none, err
	}
	maps.Copy(c.tagged, set)
	// A component tag refuses every key below the field with its own error.
	if _, tagged := f.Tag.Lookup("component"); !tagged {
		if err = w.checkElements(n, f.Type, f.Tag, "", path); err != nil {
			return nil, none, err
		}
	}
	if n, err = w.examples(n, types, t, f.Tag, "", path, nullable, nil); err != nil {
		return nil, none, err
	}
	// An inline node takes its type's own enum again, which a declared schema
	// does not carry. A reference takes no enum: its definition's values
	// stand. A component tag refuses an enum tag with its own error.
	switch _, tagged := f.Tag.Lookup("component"); {
	case tagged && f.Tag.Get("enum") != "":
	case c.ref != "":
		if f.Tag.Get("enum") != "" {
			return nil, none, &PathError{Path: path, Err: &refEnumError{key: "enum", name: refTagName(c.ref)}}
		}
	case n.Kind == apidoc.KindRef:
		if f.Tag.Get("enum") != "" {
			return nil, none, &PathError{Path: path, Err: &refEnumError{key: "enum", name: n.Ref}}
		}
	default:
		if c.enum, c.names, err = w.reachEnum(n, f.Type, f.Tag, "", val, types, path, nullable); err != nil {
			return nil, none, err
		}
	}
	return n, c, nil
}

// refTagName is the component a ref tag's target names, without the prefix of
// its definitions or document form.
func refTagName(ref string) string {
	return strings.TrimPrefix(strings.TrimPrefix(ref, defPrefix), apidoc.RefPrefix)
}

// refEnumError refuses an enum tag on a field or element written as a $ref.
// A new reach's hooks take it as the tags a reference drops, not as a tag
// the node refuses.
type refEnumError struct{ key, name string }

func (e *refEnumError) Error() string {
	return fmt.Sprintf("tag %s cannot constrain a $ref to %s; put the constraint on %s itself", e.key, e.name, e.name)
}

// reachEnum is the enum of the inline node n of type t under prefix, whose
// JSON types are types: the enum tag's values, else t's own read on val, the
// reach's live value if any, with t's NamedEnum names either way; the tag
// lists a null only where nullable. A method that fails here failed at the
// node's own build already, which settled the node without it.
func (w *walker) reachEnum(n *apidoc.IRNode, t reflect.Type, tag reflect.StructTag, prefix string, val reflect.Value, types []string, path string, nullable bool) ([]any, []string, error) {
	var (
		vals  []any
		names []string
	)
	// A type whose methods other than a short-circuited one fail lends none.
	if d := w.defs[apidoc.DerefType(t)]; d == nil || d.fail == nil || shortCircuited(d.fail.method) {
		vals, names, _ = w.typeEnum(apidoc.DerefType(t), liveElem(val, pointers(t)))
	}
	if raw := tag.Get(prefix + "enum"); raw != "" {
		var err error
		if vals, err = enumValues(raw, n, kindTypes(n, types), apidoc.DerefType(t), prefix+"enum", path, nullable); err != nil {
			return nil, nil, err
		}
	}
	if len(vals) == 0 {
		return nil, nil, nil
	}
	return vals, names, nil
}

// examples applies the example tag under prefix, which replaces the
// examples, then the examples tag, a JSON array appended to them, each value
// checked against types and t's range. encode, when set, rewrites each value.
func (w *walker) examples(n *apidoc.IRNode, types []string, t reflect.Type, tag reflect.StructTag, prefix, path string, nullable bool, encode func(any) any) (*apidoc.IRNode, error) {
	if encode == nil {
		encode = func(v any) any { return v }
	}
	v, ok, err := w.inlineValue(n, types, t, tag, prefix+"example", path, nullable)
	if err != nil {
		return nil, err
	}
	if ok {
		if err = checkValue(types, t, prefix+"example", v, tag.Get(prefix+"example"), path); err != nil {
			return nil, err
		}
		if n, err = setKeywords(n, map[string]any{"examples": []any{encode(v)}}); err != nil {
			return nil, err
		}
	}
	raw, ok := tag.Lookup(prefix + "examples")
	if !ok {
		return n, nil
	}
	if err := paddedArray(raw, prefix+"examples", path); err != nil {
		return nil, err
	}
	var parsed any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, pathErrorf(path, "failed to parse %sexamples: %w", prefix, err)
	}
	// A null would decode to no examples and drop the tag unseen.
	more, ok := parsed.([]any)
	if !ok {
		return nil, pathErrorf(path, "tag %sexamples value %s is not a JSON array; examples takes a JSON array of values", prefix, raw)
	}
	if len(more) == 0 {
		return nil, pathErrorf(path, "tag %sexamples lists no values", prefix)
	}
	if err := checkList(raw, more, types, t, prefix+"examples", path, nullable); err != nil {
		return nil, err
	}
	for i := range more {
		more[i] = encode(more[i])
	}
	return setKeywords(n, map[string]any{"examples": slices.Concat(examplesOf(n), more)})
}

// elementTags applies a field's prefixed tags to the element node n of type
// et, as swaggest does for an element that is not a reference, in a field's
// order with doc after the examples, and et's own enum, also where no field's
// tags reach. nullable is whether the element admits null, which a value tag
// may then hold. retried reports the inline retry of an element whose $ref the
// tags rejected.
func (w *walker) elementTags(n *apidoc.IRNode, et reflect.Type, s *tagSite, path string, val reflect.Value, nullable, retried bool) (*apidoc.IRNode, error) {
	if s != nil {
		if err := w.checkElements(n, et, s.tag, s.prefix, s.path); err != nil {
			return nil, err
		}
	}
	if n.Kind == apidoc.KindRef {
		if s != nil && s.tag.Get(s.prefix+"enum") != "" {
			return nil, &PathError{Path: s.path, Err: &refEnumError{key: s.prefix + "enum", name: n.Ref}}
		}
		return n, nil
	}
	var (
		c         conversion
		tag       reflect.StructTag
		pre, site string
		err       error
	)
	if s != nil {
		tag, pre, site = s.tag, s.prefix, s.path
		t := apidoc.DerefType(et)
		set := map[string]any{}
		for _, k := range []string{"default", "const"} {
			v, ok, err := w.inlineValue(n, n.Types, t, tag, pre+k, site, nullable)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			if err = checkValue(n.Types, t, pre+k, v, tag.Get(pre+k), site); err != nil {
				return nil, err
			}
			set[k] = v
			if n, err = setKeywords(n, map[string]any{k: v}); err != nil {
				return nil, err
			}
		}
		if n, c, err = w.applyTags(n, n.Types, t, tag, pre, site); err != nil {
			return nil, err
		}
		maps.Copy(c.tagged, set)
		if c.ref != "" && tag.Get(pre+"enum") != "" {
			return nil, &PathError{Path: site, Err: &refEnumError{key: pre + "enum", name: refTagName(c.ref)}}
		}
		if n, err = w.examples(n, n.Types, t, tag, pre, site, nullable, nil); err != nil {
			return nil, err
		}
		if n, err = w.docTag(n, tag, pre, site); err != nil {
			return nil, err
		}
	}
	if c.enum, c.names, err = w.reachEnum(n, et, tag, pre, val, n.Types, site, nullable); err != nil {
		return nil, err
	}
	if len(c.enum) == 0 && s != nil && (pointers(et) > 1 || w.hidden > 0) && w.rejected(apidoc.DerefType(et), retried) {
		c.enum, c.names = w.rejectedEnum(apidoc.DerefType(et))
	}
	// Beside a ref tag an enum tag is refused, so the values are et's own.
	if t := apidoc.DerefType(et); len(c.enum) > 0 {
		c.enumFrom = fmt.Sprintf("%v.%s", methodOwner(t, enumMethod(t)), enumMethod(t))
	}
	return finish(n, c, path)
}

// rejected reports that t's node at this reach is its kind only because the
// field's tags rejected a method's result: in this retry, or at every reach
// of t, which t's definition then takes as its failure. A method that fails
// on its own leaves t's values out.
func (w *walker) rejected(t reflect.Type, retried bool) bool {
	if d := w.defs[t]; d != nil && d.fail != nil {
		return d.fail.rejected
	}
	return retried
}

// valuesReplaced reports whether t's definition does not settle its Enum and
// NamedEnum values: a Preparer may replace them, and sub-schema arms refuse them.
func valuesReplaced(t reflect.Type) bool {
	if preparer(t) {
		return true
	}
	for _, m := range []string{"JSONSchemaOneOf", "JSONSchemaAnyOf", "JSONSchemaAllOf"} {
		if armsExposer(t, m) {
			return true
		}
	}
	return false
}

// rejectedEnum is t's own enum on an inline element, behind two pointers or
// inside a tagged unexported embed, whose $ref the field's tags rejected: the
// methods work, so the values stand, as t's definition has already judged
// them. A type whose definition the values do not settle keeps its kind
// without them: a Preparer may replace them, sub-schema arms refuse them, and a
// MarshalJSON writes them as their own JSON type (see "Flipped nodes" in
// docs/reflector.md).
func (w *walker) rejectedEnum(t reflect.Type) ([]any, []string) {
	if valuesReplaced(t) {
		return nil, nil
	}
	skip, skipped := w.skip[t]
	delete(w.skip, t)
	defer func() {
		if skipped {
			w.skip[t] = skip
		}
	}()
	if w.enumType(t, true) != "" {
		return nil, nil
	}
	vals, names, fail := w.typeEnum(t, reflect.Value{})
	if fail != nil {
		return nil, nil
	}
	return vals, names
}

// sharedTags refuses the field's tags that swaggest would write into the
// shared definition of t, which a reach at s meets as a reference: every
// dialect key under s's prefix, and those under the element prefixes t's
// structure continues with.
func (w *walker) sharedTags(t reflect.Type, s *tagSite) error {
	if s == nil {
		return nil
	}
	keys := constrainedKeys(s.tag, apidoc.DerefType(t), s.prefix, s.prefix != "", map[reflect.Type]bool{})
	if len(keys) == 0 {
		return nil
	}
	return &PathError{Path: s.path, Err: &sharedTagsError{key: keys[0], name: w.name(apidoc.DerefType(t))}}
}

// sharedTagsError refuses the element tags a $ref would carry into its shared
// definition. A new reach that retries the node inline reports the retry's
// error instead.
type sharedTagsError struct{ key, name string }

func (e *sharedTagsError) Error() string {
	return fmt.Sprintf("tag %s would constrain the shared definition %s; put the constraint on %s itself", e.key, e.name, e.name)
}

// constrainedKeys lists the tag's keys swaggest applies at prefix within t:
// the dialect keys and value keys there when self is set, then its element's.
// swaggest gives []byte, json.RawMessage, a text type and a declared schema
// no element.
func constrainedKeys(tag reflect.StructTag, t reflect.Type, prefix string, self bool, seen map[reflect.Type]bool) []string {
	var out []string
	if self {
		for _, d := range dialectKeys {
			if _, ok := tag.Lookup(prefix + d.key); ok {
				out = append(out, prefix+d.key)
			}
		}
		for _, k := range valueKeys {
			if valueKeyAt(tag, prefix, k) {
				out = append(out, prefix+k)
			}
		}
	}
	t = apidoc.DerefType(t)
	text := implements(t, textUnmarshalerType) && implements(t, textMarshalerType) && !implements(t, jsonMarshalerType)
	if seen[t] || text || t == byteSliceType || t == rawMessageType || declares(t) {
		return out
	}
	var sub string
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		sub = "items."
	case reflect.Map:
		sub = "additionalProperties."
	default:
		return out
	}
	seen[t] = true
	defer delete(seen, t)
	return append(out, constrainedKeys(tag, t.Elem(), prefix+sub, true, seen)...)
}

// stringOption is a ,string field's node: a JSON string, its value tags and
// its type's own enum read by the node of its kind, then quoted as
// encoding/json writes them. The type is not walked: the string form is not
// its definition, so a type with a method that describes the unquoted value
// is refused, and its title and description are carried.
func (w *walker) stringOption(f reflect.StructField, path string, nullable bool) (*apidoc.IRNode, conversion, error) {
	var none conversion
	for _, k := range tagKeys(f.Tag) {
		if slices.Contains(stringOptionRefused, k) {
			return nil, none, pathErrorf(path, "tag %s cannot constrain a ,string field: the value is written as a JSON string", k)
		}
	}
	t := apidoc.DerefType(f.Type)
	kind := fixedSchema(t)
	if kind == nil {
		var err error
		if kind, err = w.shape(t, path, nil, reach{addressable: true}); err != nil {
			return nil, none, err
		}
	}
	n := &apidoc.IRNode{Kind: apidoc.KindScalar, Types: []string{"string"}}
	// A title or description annotates a value of any JSON type; the tags
	// applied below win over it.
	for _, a := range []struct {
		method string
		has    func(reflect.Type) bool
		dst    *string
	}{{"Title", titled, &n.Title}, {"Description", described, &n.Description}} {
		v, _, fail := w.annotation(t, a.method, a.has, reflect.Value{})
		if fail != nil {
			return nil, none, fail.reported(path, true)
		}
		*a.dst = v
	}
	set := map[string]any{}
	for _, key := range []string{"default", "const"} {
		v, ok, err := w.inlineValue(kind, kind.Types, t, f.Tag, key, path, nullable)
		if err != nil {
			return nil, none, err
		}
		if ok {
			if err = checkValue(kind.Types, t, key, v, f.Tag.Get(key), path); err != nil {
				return nil, none, err
			}
			set[key] = quoted(v)
			if n, err = setKeywords(n, map[string]any{key: quoted(v)}); err != nil {
				return nil, none, err
			}
		}
	}
	n, c, err := w.applyTags(n, n.Types, nil, f.Tag, "", path)
	if err != nil {
		return nil, none, err
	}
	maps.Copy(c.tagged, set)
	if err = w.checkElements(n, f.Type, f.Tag, "", path); err != nil {
		return nil, none, err
	}
	if n, err = w.examples(n, kind.Types, t, f.Tag, "", path, nullable, quoted); err != nil {
		return nil, none, err
	}
	if c.ref != "" {
		if f.Tag.Get("enum") != "" {
			return nil, none, &PathError{Path: path, Err: &refEnumError{key: "enum", name: refTagName(c.ref)}}
		}
		return n, c, nil
	}
	vals, names, fail := w.stringEnum(t, path)
	if fail != nil {
		return nil, none, fail.reported(path, true)
	}
	if m := declaration(t); m != "" {
		return nil, none, pathErrorf(path, "option ,string writes %v as a JSON string, which %v.%s does not describe; drop the ,string option or the method", t, methodOwner(t, m), m)
	}
	c.names = names
	if raw := f.Tag.Get("enum"); raw != "" {
		if vals, err = enumValues(raw, nil, kind.Types, t, "enum", path, nullable); err != nil {
			return nil, none, err
		}
		c.names = nil
	}
	for _, v := range vals {
		c.enum = append(c.enum, quoted(v))
	}
	return n, c, nil
}

// declaration is the first of t's methods that describes the value a ,string
// field quotes, not the JSON string it writes; "" when t has none.
func declaration(t reflect.Type) string {
	if declares(t) {
		return declaredMethod(t)
	}
	if preparer(t) {
		return "PrepareJSONSchema"
	}
	for _, m := range []string{"JSONSchemaOneOf", "JSONSchemaAnyOf", "JSONSchemaAllOf"} {
		if armsExposer(t, m) {
			return m
		}
	}
	for _, m := range []string{"JSONSchemaNot", "JSONSchemaIf", "JSONSchemaThen", "JSONSchemaElse"} {
		if valueExposer(t, m) {
			return m
		}
	}
	return ""
}

// stringEnum is t's own enum at a ,string reach. The string form is not t's
// definition, which may be met nowhere else, so the values are refused here as
// the definition refuses them.
func (w *walker) stringEnum(t reflect.Type, path string) ([]any, []string, *methodFailure) {
	if !enumer(t) && !namedEnumer(t) {
		return nil, nil, nil
	}
	armed, fail := w.armedMethod(t, reflect.Value{})
	if fail != nil {
		return nil, nil, fail
	}
	vals, names, fail := w.typeEnum(t, reflect.Value{})
	if fail == nil {
		if fail = w.noValues(t, vals, path); fail == nil {
			fail = enumBesideArms(t, armed, vals, path)
		}
	}
	if fail != nil {
		return nil, nil, fail
	}
	return vals, names, nil
}

// quoted is the JSON text of v, the string a ,string field writes for it. A
// nil stays null, which encoding/json writes unquoted.
func quoted(v any) any {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	return string(b)
}

// typeEnum is t's own enum read on recv: NamedEnum's values and names, then
// Enum's values over them, as swaggest reads them.
func (w *walker) typeEnum(t reflect.Type, recv reflect.Value) (vals []any, names []string, fail *methodFailure) {
	if namedEnumer(t) && !w.skipped(t, "NamedEnum") {
		out, fail := w.call(t, "NamedEnum", recv)
		if fail != nil {
			return nil, nil, fail
		}
		vals, _ = out[0].Interface().([]any)
		names, _ = out[1].Interface().([]string)
	}
	if enumer(t) && !w.skipped(t, "Enum") {
		out, fail := w.call(t, "Enum", recv)
		if fail != nil {
			return nil, nil, fail
		}
		vals, _ = out[0].Interface().([]any)
	}
	return vals, names, nil
}

// blankTags applies the tags of the blank fields that configure st's object
// n at path, its own and those of the untagged embedded structs swaggest
// walks in place, in declaration order. What the conversion settles is
// returned for once the properties are in.
func (w *walker) blankTags(n *apidoc.IRNode, st reflect.Type, path string) (*apidoc.IRNode, conversion, error) {
	var conv conversion
	inProgress := map[reflect.Type]bool{}
	var walk func(st reflect.Type) error
	walk = func(st reflect.Type) error {
		if inProgress[st] {
			return nil
		}
		inProgress[st] = true
		defer delete(inProgress, st)
		for i := range st.NumField() {
			f := st.Field(i)
			tag := f.Tag.Get("json")
			if tag == "-" {
				continue
			}
			if name, _, _ := strings.Cut(tag, ","); name == "" && f.Anonymous {
				if et := deepIndirect(f.Type); et.Kind() == reflect.Struct {
					if err := walk(et); err != nil {
						return err
					}
					continue
				}
			}
			if f.Name != "_" {
				continue
			}
			if err := unreadKey(f.Tag, path+"."+f.Name); err != nil {
				return err
			}
			if err := blankKey(f.Tag, path+"."+f.Name); err != nil {
				return err
			}
			var (
				c   conversion
				err error
			)
			if n, c, err = w.applyTags(n, n.Types, nil, f.Tag, "", path+"."+f.Name); err != nil {
				return err
			}
			if conv.exotic == "" {
				conv.exotic = c.exotic
			}
			if c.ref != "" {
				conv.ref, conv.refKey = c.ref, c.refKey
			}
			if conv.tagged == nil {
				conv.tagged = map[string]any{}
			}
			maps.Copy(conv.tagged, c.tagged)
			if raw, ok := f.Tag.Lookup("additionalProperties"); ok {
				v, err := strconv.ParseBool(raw)
				if err != nil {
					return pathErrorf(path+"."+f.Name, "failed to parse bool value %s in tag additionalProperties: %w", raw, err)
				}
				n.AdditionalProperties, conv.ap = v, v
			}
			if n, err = w.examples(n, n.Types, st, f.Tag, "", path+"."+f.Name, false, nil); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(st); err != nil {
		return nil, conv, err
	}
	return n, conv, nil
}

func deepIndirect(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

// portableNames refuses a json tag name that legacy encoding/json does not
// read: legacy writes the Go name there and the v2-backed implementation the
// tag's, so no document fits both. It reads every field encoding/json
// considers, through the embedded structs it walks in place.
func portableNames(st reflect.Type, path string) error {
	inProgress := map[reflect.Type]bool{}
	var walk func(st reflect.Type, path string) error
	walk = func(st reflect.Type, path string) error {
		if inProgress[st] {
			return nil
		}
		inProgress[st] = true
		defer delete(inProgress, st)
		for i := range st.NumField() {
			f := st.Field(i)
			tag := f.Tag.Get("json")
			if tag == "-" {
				continue
			}
			ft := f.Type
			if ft.Name() == "" && ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if !f.IsExported() && (!f.Anonymous || ft.Kind() != reflect.Struct) {
				continue
			}
			name, _, _ := strings.Cut(tag, ",")
			if name != "" && !legacyValidTag(name) {
				return pathErrorf(path+"."+f.Name, "json tag name %q is not portable across encoding/json implementations; rename the field's tag", name)
			}
			if name == "" && f.Anonymous && ft.Kind() == reflect.Struct {
				if err := walk(ft, path+"."+f.Name); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(st, path)
}

// description reads n's description, which an Opaque node holds in its
// bytes.
func description(n *apidoc.IRNode) string {
	if n.Kind != apidoc.KindOpaque {
		return n.Description
	}
	var m map[string]any
	_ = json.Unmarshal(n.Opaque, &m)
	s, _ := m["description"].(string)
	return s
}

func examplesOf(n *apidoc.IRNode) []any {
	if n.Kind != apidoc.KindOpaque {
		return n.Examples
	}
	var m map[string]any
	_ = json.Unmarshal(n.Opaque, &m)
	ex, _ := m["examples"].([]any)
	return ex
}

func stringKeyword(n *apidoc.IRNode, k string) string {
	if n.Kind == apidoc.KindOpaque {
		var m map[string]any
		_ = json.Unmarshal(n.Opaque, &m)
		s, _ := m[k].(string)
		return s
	}
	if p := stringField(n, k); p != nil {
		return *p
	}
	return ""
}

func stringField(n *apidoc.IRNode, k string) *string {
	switch k {
	case "title":
		return &n.Title
	case "description":
		return &n.Description
	case "pattern":
		return &n.Pattern
	case "format":
		return &n.Format
	case "contentMediaType":
		return &n.ContentMediaType
	case "contentEncoding":
		return &n.ContentEncoding
	}
	return nil
}

// setKeywords writes keywords onto a copy of n. An Opaque node holds them in
// its bytes, as a typeless schema is marshalled: keys sorted, a zero lower
// bound left out.
func setKeywords(n *apidoc.IRNode, kw map[string]any) (*apidoc.IRNode, error) {
	if len(kw) == 0 {
		return n, nil
	}
	if n.Kind == apidoc.KindOpaque {
		m := map[string]any{}
		if err := json.Unmarshal(n.Opaque, &m); err != nil {
			return nil, err
		}
		for k, v := range kw {
			switch {
			case v == clearKeyword{}:
				delete(m, k)
			case (k == "minLength" || k == "minItems" || k == "minProperties") && v == 0:
				delete(m, k)
			default:
				m[k] = v
			}
		}
		raw, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		frag, err := apidoc.OpaqueFragment(raw)
		if err != nil {
			return nil, err
		}
		return frag.IR(), nil
	}
	c := *n
	for _, k := range slices.Sorted(maps.Keys(kw)) {
		setKeyword(&c, k, kw[k])
	}
	return &c, nil
}

// setKeyword writes one keyword the dialect parsed, whose value has the type
// its parser gives.
func setKeyword(n *apidoc.IRNode, k string, v any) {
	if p := stringField(n, k); p != nil {
		s, _ := v.(string)
		*p = s
		return
	}
	switch k {
	case "multipleOf":
		n.MultipleOf = floatPtr(v)
	case "maximum":
		n.Maximum = floatPtr(v)
	case "exclusiveMaximum":
		n.ExclusiveMaximum = floatPtr(v)
	case "minimum":
		n.Minimum = floatPtr(v)
	case "exclusiveMinimum":
		n.ExclusiveMinimum = floatPtr(v)
	case "maxLength":
		n.MaxLength = countPtr(v, false)
	case "maxItems":
		n.MaxItems = countPtr(v, false)
	case "maxProperties":
		n.MaxProperties = countPtr(v, false)
	case "minLength":
		n.MinLength = countPtr(v, true)
	case "minItems":
		n.MinItems = countPtr(v, true)
	case "minProperties":
		n.MinProperties = countPtr(v, true)
	case "readOnly":
		n.ReadOnly = v.(bool)
	case "writeOnly":
		n.WriteOnly = v.(bool)
	case "deprecated":
		n.Deprecated = v.(bool)
	case "uniqueItems":
		n.UniqueItems = v.(bool)
	case "default":
		n.Default = v
	case "const":
		n.Const = v
	case "examples":
		n.Examples = v.([]any)
	}
}

func floatPtr(v any) *float64 {
	f := v.(float64)
	return &f
}

// countPtr is a count keyword's value. swaggest's dialect cannot tell a zero
// lower bound from an absent one, so zeroAbsent drops it.
func countPtr(v any, zeroAbsent bool) *int {
	i := v.(int)
	if zeroAbsent && i == 0 {
		return nil
	}
	return &i
}
