package reflector

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/bits"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/jsonshape"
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

// valueTypes is the types a tag is judged by: checkedTypes, but null alone on
// a node typed exactly null, which admits no other value and takes no
// constraint keyword or element key.
func valueTypes(types []string) []string {
	if slices.Equal(types, []string{"null"}) {
		return types
	}
	return checkedTypes(types)
}

// kindTypes is types, or for n an object or array with no type its kind,
// the only JSON type its keywords constrain, by which a tag is judged.
func kindTypes(n *apidoc.IRNode, types []string) []string {
	if valueTypes(types) == nil && (n.Kind == apidoc.KindObject || n.Kind == apidoc.KindArray) {
		return []string{n.Kind.String()}
	}
	return types
}

// checkKeys refuses a dialect keyword under prefix that applies to none of
// types, the node n's; where an element of n takes it, the error names the
// key that reaches the element.
func (w *walker) checkKeys(n *apidoc.IRNode, types []string, tag reflect.StructTag, prefix, path string) error {
	types = valueTypes(types)
	if types == nil {
		return nil
	}
	takes := func(types []string, key string) bool {
		return slices.ContainsFunc(types, func(typ string) bool { return slices.Contains(typeKeys[typ], key) })
	}
	for _, d := range dialectKeys {
		if _, ok := tag.Lookup(prefix + d.key); !ok || !typed(d.key) || takes(types, d.key) {
			continue
		}
		pe := notApplied(path, prefix+d.key, types).(*PathError)
		for _, e := range elementKeys {
			if el := e.elem(n); el != nil && takes(checkedTypes(el.Types), d.key) {
				return &PathError{Path: pe.Path, Err: fmt.Errorf("%w; put it on the elements with %s", pe.Err, prefix+e.prefix+d.key)}
			}
		}
		return pe
	}
	return nil
}

// notApplied is the error of the tag key that applies to none of types, named
// by the first.
func notApplied(path, key string, types []string) error {
	return pathErrorf(path, "tag %s does not apply to %s, the JSON type the field is written as", key, article(types[0]))
}

// notOfType is the error of the value text v of the tag key that has none of
// types, named by the first.
func notOfType(path, key, v string, types []string) error {
	return pathErrorf(path, "tag %s value %s is not %s, the JSON type the field is written as", key, v, article(types[0]))
}

// rangeErr is the error of the value text v of the tag key that lies outside
// the range of the Go kind.
func rangeErr(path, key, v, kind string) error {
	return pathErrorf(path, "tag %s value %s is out of range for %s", key, v, kind)
}

// fixedLength refuses a minItems or maxItems tag under prefix on n, the node
// of t, that differs from the length of t's array: encoding/json writes every
// element of an array. A named array's node is a $ref, whose tags sit beside
// it; null is added only after the tags.
func fixedLength(n *apidoc.IRNode, t reflect.Type, tag reflect.StructTag, prefix, path string) error {
	t = apidoc.DerefType(t)
	if (n.Kind != apidoc.KindArray && n.Kind != apidoc.KindRef) || t.Kind() != reflect.Array {
		return nil
	}
	for _, key := range []string{"minItems", "maxItems"} {
		raw, ok := tag.Lookup(prefix + key)
		if !ok {
			continue
		}
		if v, err := strconv.ParseInt(raw, 10, 64); err == nil && v != int64(t.Len()) {
			return pathErrorf(path, "tag %s %d contradicts the fixed length %d of %v", prefix+key, v, t.Len(), t)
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
// node's JSON types, or, on an integer node of a sized integer kind t or a
// number node of a float32, lies outside the kind's range. A float32's range
// error names v by text when set, the tag as written, since v's JSON
// rewrites an exponent. The value is not validated further: JSON Schema only
// recommends that a default validate.
func checkValue(types []string, t reflect.Type, key string, v any, text, path string) error {
	types = valueTypes(types)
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
		return notOfType(path, key, string(b), types)
	}
	if len(b) == 0 || b[0] == 'n' {
		return nil
	}
	if slices.Contains(types, "integer") && outOfRange(t, string(b)) {
		return rangeErr(path, key, string(b), t.Kind().String())
	}
	if slices.Contains(types, "number") && t != nil && t.Kind() == reflect.Float32 {
		if _, err := strconv.ParseFloat(string(b), 32); errors.Is(err, strconv.ErrRange) {
			if text == "" {
				text = string(b)
			}
			return rangeErr(path, key, text, t.Kind().String())
		}
	}
	return nil
}

// outOfRange reports that the JSON number text s lies outside the range of t's
// integer kind; a type of another kind takes any number. An integer literal
// is judged exactly, a fraction or exponent form through a float64.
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
		if _, err := strconv.ParseInt(s, 10, t.Bits()); err == nil || errors.Is(err, strconv.ErrRange) {
			return err != nil
		}
		lim := math.Ldexp(1, t.Bits()-1)
		return f < -lim || f >= lim
	case k >= reflect.Uint && k <= reflect.Uint64:
		if _, err := strconv.ParseUint(s, 10, t.Bits()); err == nil || errors.Is(err, strconv.ErrRange) {
			return err != nil
		}
		return f < 0 || f >= math.Ldexp(1, t.Bits())
	}
	return false
}

// kindSize is the bit size and signedness of the integer kind k, 0 for
// another kind.
func kindSize(k reflect.Kind) (size int, signed bool) {
	switch k {
	case reflect.Int:
		return bits.UintSize, true
	case reflect.Int8:
		return 8, true
	case reflect.Int16:
		return 16, true
	case reflect.Int32:
		return 32, true
	case reflect.Int64:
		return 64, true
	case reflect.Uint:
		return bits.UintSize, false
	case reflect.Uint8:
		return 8, false
	case reflect.Uint16:
		return 16, false
	case reflect.Uint32:
		return 32, false
	case reflect.Uint64:
		return 64, false
	}
	return 0, false
}

// kindChecked reports that t's integer kind bounds the tags of a node of
// types, one that writes an integer.
func kindChecked(t reflect.Type, types []string) bool {
	return t != nil && kindType(t) == "integer" && slices.Contains(checkedTypes(types), "integer")
}

// kindBound refuses a bound tag under prefix, parsed into kw, that lies
// outside the range of t's integer kind, or of the integer format tag beside
// it: an integer literal judged exactly by its text, a fraction or exponent
// form by its float64. An exclusive bound may sit one outside the range. A
// bound whose float64, the number the document writes, lies past that range,
// or an exclusive bound one outside whose float64 is not exact, is dropped
// from kw: only a 64-bit limit rounds so, and the range already holds the
// bound.
func kindBound(t reflect.Type, types []string, tag reflect.StructTag, kw map[string]any, prefix, path string) error {
	if !kindChecked(t, types) {
		return nil
	}
	name := rangeName(t, types, tag, prefix)
	lo, hi := intRange(kindSize(t.Kind()))
	if f := tagFormat(t, types, tag, prefix); f != nil {
		lo, hi = f.bounds()
	}
	one := big.NewInt(1)
	for _, key := range []string{"maximum", "exclusiveMaximum", "minimum", "exclusiveMinimum"} {
		f, ok := kw[key].(float64)
		if !ok {
			continue
		}
		min, max := lo, hi
		switch key {
		case "exclusiveMinimum":
			min = new(big.Int).Sub(lo, one)
		case "exclusiveMaximum":
			max = new(big.Int).Add(hi, one)
		}
		raw := tag.Get(prefix + key)
		written := new(big.Float).SetFloat64(f)
		v := written
		if i, ok := new(big.Int).SetString(raw, 10); ok {
			v = new(big.Float).SetInt(i)
		}
		if !within(v, min, max) {
			return rangeErr(path, prefix+key, raw, name)
		}
		// An exclusive bound one outside adds nothing to the range, and a
		// float64 that rounds it inward would shut the limit out.
		if !within(written, min, max) || !within(v, lo, hi) && written.Cmp(v) != 0 {
			delete(kw, key)
		}
	}
	return nil
}

// rangeName names the range a number keyword under prefix is held to: that of
// the integer format tag beside it or of t's integer kind on a node that
// writes an integer, else float64's.
func rangeName(t reflect.Type, types []string, tag reflect.StructTag, prefix string) string {
	if !kindChecked(t, types) {
		return reflect.Float64.String()
	}
	if f := tagFormat(t, types, tag, prefix); f != nil {
		return f.name
	}
	return t.Kind().String()
}

// intRange is the range of the integers of size bits, signed or not.
func intRange(size int, signed bool) (lo, hi *big.Int) {
	one := big.NewInt(1)
	if !signed {
		return new(big.Int), new(big.Int).Sub(new(big.Int).Lsh(one, uint(size)), one)
	}
	lim := new(big.Int).Lsh(one, uint(size-1))
	return new(big.Int).Neg(lim), lim.Sub(lim, one)
}

// within reports that v lies in [lo, hi], compared exactly.
func within(v *big.Float, lo, hi *big.Int) bool {
	return v.Cmp(new(big.Float).SetInt(lo)) >= 0 && v.Cmp(new(big.Float).SetInt(hi)) <= 0
}

// keywordValues refuses a number tag under prefix that is NaN or infinite,
// which JSON cannot write, a count tag below zero and a multipleOf tag not
// above zero: JSON Schema requires a count to be non-negative and multipleOf
// to be above zero.
func keywordValues(tag reflect.StructTag, kw map[string]any, prefix, path string) error {
	for _, d := range dialectKeys {
		name := prefix + d.key
		switch v := kw[d.key].(type) {
		case int:
			if v < 0 {
				return pathErrorf(path, "tag %s value %s is negative; a count takes a non-negative integer", name, tag.Get(name))
			}
		case float64:
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return pathErrorf(path, "tag %s value %s is not a finite number", name, tag.Get(name))
			}
			if d.key == "multipleOf" && !(v > 0) {
				return pathErrorf(path, "tag %s value %s is not positive", name, tag.Get(name))
			}
		}
	}
	return nil
}

// integerFormat is an integer format of the OpenAPI Format Registry, by the
// integer range it names.
type integerFormat struct {
	name   string
	size   int
	signed bool
}

// integerFormatRanges are the integer formats in the order an error lists
// them; double-int's ±(2^53-1) lies within 54 signed bits and no fewer.
var integerFormatRanges = []integerFormat{
	{"int8", 8, true}, {"int16", 16, true}, {"int32", 32, true}, {"int64", 64, true},
	{"uint8", 8, false}, {"uint16", 16, false}, {"uint32", 32, false}, {"uint64", 64, false},
	{"double-int", 54, true},
}

// bounds is the range f names.
func (f integerFormat) bounds() (lo, hi *big.Int) {
	if f.name == "double-int" {
		hi = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 53), big.NewInt(1))
		return new(big.Int).Neg(hi), hi
	}
	return intRange(f.size, f.signed)
}

// integerFormats is the Format Registry integer formats whose range lies
// within that of the integer kind k.
func integerFormats(k reflect.Kind) []string {
	size, signed := kindSize(k)
	var out []string
	for _, f := range integerFormatRanges {
		if f.signed == signed && f.size <= size || !f.signed && signed && f.size < size {
			out = append(out, f.name)
		}
	}
	return out
}

// kindFormat refuses a format tag under prefix that names no integer format
// within t's integer kind range, on a node written as an integer only: a
// node that may also write a string takes a string format. "-", which clears
// the derived format, is refused too.
func kindFormat(t reflect.Type, types []string, tag reflect.StructTag, prefix, path string) error {
	raw, ok := tag.Lookup(prefix + "format")
	if !ok || !kindChecked(t, types) || !slices.Equal(checkedTypes(types), []string{"integer"}) {
		return nil
	}
	formats := integerFormats(t.Kind())
	if slices.Contains(formats, raw) {
		return nil
	}
	use := formats[len(formats)-1]
	if len(formats) > 1 {
		use = strings.Join(formats[:len(formats)-1], ", ") + " or " + use
	}
	return pathErrorf(path, "tag %s value %q is not an integer format within the range of %s; use %s", prefix+"format", raw, t.Kind(), use)
}

// tagFormat is the integer format a format tag under prefix names, one
// kindFormat accepts, or nil.
func tagFormat(t reflect.Type, types []string, tag reflect.StructTag, prefix string) *integerFormat {
	raw, ok := tag.Lookup(prefix + "format")
	if !ok || !kindChecked(t, types) || !slices.Equal(checkedTypes(types), []string{"integer"}) ||
		!slices.Contains(integerFormats(t.Kind()), raw) {
		return nil
	}
	i := slices.IndexFunc(integerFormatRanges, func(f integerFormat) bool { return f.name == raw })
	return &integerFormatRanges[i]
}

// formatBounds gives n, t's inline node, the bounds of the integer format f in
// place of those t's kind derives, as integerSchema derives a kind's: a
// 64-bit format has no bound but an unsigned 0. A bound not the kind's stays,
// and a $ref's derived bounds are its definition's.
func formatBounds(n *apidoc.IRNode, t reflect.Type, f *integerFormat) *apidoc.IRNode {
	if n.Kind == apidoc.KindRef || n.Kind == apidoc.KindOpaque {
		return n
	}
	k := integerSchema(t.Kind())
	lo, hi := f.bounds()
	c := *n
	if (!f.signed || f.size < 64) && derived(n.Minimum, k.Minimum) {
		v, _ := new(big.Float).SetInt(lo).Float64()
		c.Minimum = &v
	}
	if f.size < 64 && derived(n.Maximum, k.Maximum) {
		v, _ := new(big.Float).SetInt(hi).Float64()
		c.Maximum = &v
	}
	return &c
}

// checkList checks each value of vals, the JSON array raw decoded, against
// types and t's range by its literal text, which a float64 would round, and
// refuses a null on a typed node unless nullable, the field's or element's
// verdict, admits it. An integer node takes each integer it is handed
// exactly, one beyond 64 bits as its literal.
func checkList(raw string, vals []any, types []string, t reflect.Type, key, path string, nullable bool) error {
	var lits []any
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&lits); err != nil || len(lits) != len(vals) {
		return err
	}
	integer := slices.Contains(types, "integer")
	for i, lit := range lits {
		if checked := checkedTypes(types); lit == nil && checked != nil && !nullable {
			return notOfType(path, key, "null", checked)
		}
		if err := checkValue(types, t, key, lit, "", path); err != nil {
			return err
		}
		num, ok := lit.(json.Number)
		if !ok || !integer {
			continue
		}
		if v, err := strconv.ParseInt(string(num), 10, 64); err == nil {
			vals[i] = v
		} else if v, err := strconv.ParseUint(string(num), 10, 64); err == nil {
			vals[i] = v
		} else if _, ok := new(big.Int).SetString(string(num), 10); ok {
			vals[i] = num
		}
	}
	return nil
}

// elementKeys are the prefixes a tag key names an element by, and the node's
// element there, nil when it has none.
var elementKeys = []struct {
	prefix string
	elem   func(n *apidoc.IRNode) *apidoc.IRNode
}{
	{"items.", func(n *apidoc.IRNode) *apidoc.IRNode {
		if n.Kind != apidoc.KindArray {
			return nil
		}
		return n.Items
	}},
	{"additionalProperties.", func(n *apidoc.IRNode) *apidoc.IRNode {
		ap, _ := n.AdditionalProperties.(*apidoc.IRNode)
		return ap
	}},
}

// checkElements refuses a dialect or enum key below prefix whose element n,
// t's node, does not have: the key would reach no node. A $ref is judged by
// its definition, one still being built by its Go kind; a typeless object or
// array by its kind, and another node with no type is not checked.
func (w *walker) checkElements(n *apidoc.IRNode, t reflect.Type, tag reflect.StructTag, prefix, path string) error {
	if n.Kind == apidoc.KindRef {
		dt := apidoc.DerefType(t)
		d := w.defs[dt]
		if d == nil || n.Ref != w.name(dt) {
			return nil
		}
		if n = d.node; n == nil && d.building {
			n = kindSkeleton(dt)
		}
		if n == nil {
			return nil
		}
	}
	types := valueTypes(kindTypes(n, n.Types))
	if types == nil || n.Kind == apidoc.KindOpaque || n.Kind == apidoc.KindCombinator || n.Kind == apidoc.KindRef {
		return nil
	}
	for _, k := range tagKeys(tag) {
		rel, ok := strings.CutPrefix(k, prefix)
		if !ok || !elementKey(rel) {
			continue
		}
		for _, e := range elementKeys {
			if strings.HasPrefix(rel, e.prefix) && e.elem(n) == nil {
				return notApplied(path, k, types)
			}
		}
	}
	return nil
}

// kindSkeleton is the elements t's Go kind gives its node, for a definition
// still being built: a struct an object with additionalProperties only
// through an embed field, a slice or array an array, a map an object of
// values. It is nil where a schema method or codec may write t otherwise.
func kindSkeleton(t reflect.Type) *apidoc.IRNode {
	if declares(t) || preparer(t) || jsonshape.CodecOf(t) != (jsonshape.Codec{}) || fixedSchema(t) != nil ||
		slices.ContainsFunc([]string{"JSONSchemaOneOf", "JSONSchemaAnyOf", "JSONSchemaAllOf"}, func(m string) bool { return armsExposer(t, m) }) {
		return nil
	}
	elem := emptyOpaque()
	switch t.Kind() {
	case reflect.Struct:
		n := &apidoc.IRNode{Kind: apidoc.KindObject, Types: []string{"object"}}
		if slices.ContainsFunc(jsonshape.Fields(t), func(f jsonshape.Field) bool { return f.Embed }) {
			n.AdditionalProperties = elem
		}
		return n
	case reflect.Slice, reflect.Array:
		return &apidoc.IRNode{Kind: apidoc.KindArray, Types: []string{"array"}, Items: elem}
	case reflect.Map:
		return &apidoc.IRNode{Kind: apidoc.KindObject, Types: []string{"object"}, AdditionalProperties: elem}
	}
	return nil
}

// elementKey reports a key below an element prefix that the dialect reads
// there: a scalar keyword or a value key.
func elementKey(rel string) bool {
	i := strings.LastIndexByte(rel, '.')
	return i >= 0 && schemaKey(rel[i+1:])
}

// unreadKey refuses a required or nullable key below any chain of items. and
// additionalProperties. prefixes, whatever its value: required-ness follows
// encoding/json's omit options and null the Go type, both through the policy,
// so a tag that decided either would let the schema disagree with the wire.
func unreadKey(tag reflect.StructTag, path string) error {
	for _, k := range tagKeys(tag) {
		rest := k
		for {
			r, ok := strings.CutPrefix(rest, "items.")
			if !ok {
				r, ok = strings.CutPrefix(rest, "additionalProperties.")
			}
			if !ok {
				break
			}
			rest = r
		}
		switch rest {
		case "required":
			return pathErrorf(path, "tag %s is not read: a property is required unless encoding/json may omit it; use the json omitempty or omitzero option", k)
		case "nullable":
			return pathErrorf(path, "tag %s is not read: null comes from the Go type and the nullability policy; use a pointer or set the policy", k)
		}
	}
	return nil
}

// valueKeys are the tag keys besides the dialect's scalar keywords that the
// walk reads onto a node.
var valueKeys = []string{"enum", "default", "const", "example", "examples", "doc"}

// valueKeyAt reports the value key k under prefix in tag; an empty enum lists
// nothing and is not read.
func valueKeyAt(tag reflect.StructTag, prefix, k string) bool {
	raw, ok := tag.Lookup(prefix + k)
	return ok && (k != "enum" || raw != "")
}

// embedKey refuses a key of the ,embed field at path that names no node: the
// field has none of its own and no items, and a json.RawMessage, raw, has no
// walked value under additionalProperties.
func embedKey(tag reflect.StructTag, raw bool, path string) error {
	for _, k := range tagKeys(tag) {
		switch {
		case strings.HasPrefix(k, "items."):
		case strings.HasPrefix(k, "additionalProperties."):
			if !raw {
				continue
			}
		case strings.Contains(k, "."):
			continue
		}
		if schemaKey(k[strings.LastIndexByte(k, '.')+1:]) {
			return pathErrorf(path, "tag %s reaches no schema: encoding/json writes an ,embed field's members in place of the field; "+
				"constrain the values with additionalProperties. keys, or the object with a blank _ field", k)
		}
	}
	return nil
}

// schemaKey reports a dialect scalar keyword or a value key.
func schemaKey(k string) bool {
	if slices.Contains(valueKeys, k) {
		return true
	}
	for _, d := range dialectKeys {
		if d.key == k {
			return true
		}
	}
	return false
}

// blankKey refuses a key of the blank _ field at path that the object it
// configures does not read: a value key of its own, or any key of an element.
func blankKey(tag reflect.StructTag, path string) error {
	for _, k := range tagKeys(tag) {
		var fix string
		switch {
		case k == "doc":
			fix = "use description"
		case slices.Contains([]string{"default", "const", "enum"}, k):
			fix = "put it on a field"
		case strings.HasPrefix(k, "items.") || strings.HasPrefix(k, "additionalProperties."):
			fix = "put it on the slice or map field it constrains"
		default:
			continue
		}
		return pathErrorf(path, "tag %s is not read on a blank _ field, which sets the object's own keywords; %s", k, fix)
	}
	return nil
}
