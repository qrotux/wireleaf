package reflector

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/internal/schemaref"
	"github.com/qrotux/wireleaf/jsonshape"
)

// decodedKeys are the keywords swaggest's schema decoder reads. It keeps any
// other key, writeOnly and deprecated included, as an extra key, which only
// an x- extension may be.
var decodedKeys = map[string]bool{
	"$id": true, "$schema": true, "$ref": true, "$comment": true, "title": true, "description": true,
	"default": true, "readOnly": true, "examples": true, "multipleOf": true, "maximum": true,
	"exclusiveMaximum": true, "minimum": true, "exclusiveMinimum": true, "maxLength": true, "minLength": true,
	"pattern": true, "additionalItems": true, "items": true, "maxItems": true, "minItems": true,
	"uniqueItems": true, "contains": true, "maxProperties": true, "minProperties": true, "required": true,
	"additionalProperties": true, "definitions": true, "properties": true, "patternProperties": true,
	"dependencies": true, "propertyNames": true, "const": true, "enum": true, "type": true, "format": true,
	"contentMediaType": true, "contentEncoding": true, "if": true, "then": true, "else": true, "allOf": true,
	"anyOf": true, "oneOf": true, "not": true,
}

// ingestion is how a schema's JSON is read into IR.
type ingestion struct {
	// raw: JSONSchemaBytes' bytes, which swaggest decodes itself, so writeOnly
	// and deprecated are unknown keys there.
	raw bool
	// prepared: a Preparer's result, whose references may be written in the
	// document's form as well as swaggest's.
	prepared bool
	// declared: inside a schema a type declares, which owns its elements: no
	// element null is added and no reference is widened.
	declared bool
	// hidden: the value described is not addressable, nor what it holds by
	// value.
	hidden bool
	// owner: the type whose method returned the schema, which a refused $ref
	// names.
	owner reflect.Type
	// walked: the Preparer's input, at the top level of its result only. A
	// keyword the walker wrote there and the Preparer left unchanged is not a
	// declaration: it gives way to the kind the result picks, unrefused.
	walked map[string]any
}

// ingest reads a schema's JSON into IR under the typed-ingress rules: a
// keyword the IR does not model is an error, never dropped. t is the Go type
// the schema describes, which orders a struct's properties; it may be nil.
func (w *walker) ingest(raw []byte, t reflect.Type, path string, in ingestion) (*apidoc.IRNode, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, w.dialectErr(err)
	}
	return w.ingestMap(m, t, path, in)
}

func (w *walker) ingestMap(m map[string]any, t reflect.Type, path string, in ingestion) (*apidoc.IRNode, error) {
	if err := checkShapes(m, path); err != nil {
		return nil, err
	}
	if err := checkEmpty(m, path); err != nil {
		return nil, err
	}
	if err := rejectKeywords(m, path); err != nil {
		return nil, err
	}
	walked := in.walked
	in.walked = nil
	// The walked shape in a Preparer's input, merged beside arms or left beside
	// the $ref or arms the Preparer writes, gives way to them unchanged, even
	// where they carry the keyword; when the input is itself a $ref, the
	// keywords are that $ref's.
	if walked != nil && (m["$ref"] != nil && walked["$ref"] == nil || declaresArms(m)) {
		m = maps.Clone(m)
		for _, k := range shapeKeywords {
			if reflect.DeepEqual(m[k], walked[k]) {
				delete(m, k)
			}
		}
	}
	ext := map[string]any{}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		switch {
		case decodedKeys[k] || !in.raw && (k == "writeOnly" || k == "deprecated"):
		case strings.HasPrefix(k, "x-"):
			ext[k] = m[k]
		default:
			return nil, pathErrorf(path, "keyword %q is outside the typed IR", k)
		}
	}
	dt := apidoc.DerefType(t)
	if dt != nil && declares(dt) {
		in.declared = true
	}
	if dt != t {
		in.hidden = false
	}
	types, err := typesOf(m["type"], path)
	if err != nil {
		return nil, err
	}
	props, hasProps := m["properties"].(map[string]any)
	ap := m["additionalProperties"]
	items := m["items"]
	enum, _ := m["enum"].([]any)
	// An enum of nulls on a null-only type restates the type: it reads as the
	// plain null node, which the serializer writes back with "enum":[null].
	if slices.Equal(types, []string{"null"}) && !slices.ContainsFunc(enum, func(v any) bool { return v != nil }) {
		enum = nil
	}
	// A keyword that implies a kind picks it only when no type is declared;
	// beside a declared type it is accounted for like any other keyword.
	objectKind := slices.Contains(types, "object") || len(types) == 0 && (hasProps || ap != nil)
	arrayKind := slices.Contains(types, "array") || len(types) == 0 && items != nil

	var kind apidoc.Kind
	switch {
	case m["$ref"] != nil:
		kind = apidoc.KindRef
	case declaresArms(m):
		kind = apidoc.KindCombinator
	case len(enum) > 0:
		kind = apidoc.KindEnum
	case objectKind:
		kind = apidoc.KindObject
	case arrayKind:
		kind = apidoc.KindArray
	case len(types) > 0:
		kind = apidoc.KindScalar
	default:
		kind = apidoc.KindOpaque
	}
	if kind == apidoc.KindObject || kind == apidoc.KindArray {
		own := map[apidoc.Kind]string{apidoc.KindObject: "object", apidoc.KindArray: "array"}[kind]
		if slices.ContainsFunc(types, func(t string) bool { return t != own && t != "null" }) {
			return nil, pathErrorf(path, `keyword "type" lists another type beside %q, which one node cannot carry; declare "type":%q, or list each type in an anyOf arm of its own`, own, own)
		}
	}
	if kind == apidoc.KindEnum {
		// The values of an enum on a node that is an array or an object alone
		// are arrays or objects; another value is meant for the elements.
		base := slices.DeleteFunc(slices.Clone(types), func(t string) bool { return t == "null" })
		open := byte(0)
		switch {
		case slices.Equal(base, []string{"array"}) || len(base) == 0 && items != nil:
			open = '['
		case slices.Equal(base, []string{"object"}) || len(base) == 0 && (len(props) > 0 || ap != nil):
			open = '{'
		}
		for _, v := range enum {
			if b, err := json.Marshal(v); err == nil && v != nil && open != 0 && len(b) > 0 && b[0] != open {
				return nil, pathErrorf(path, "enum on an array or object lists values of another JSON type; put the enum on its elements with items.enum or additionalProperties.enum")
			}
		}
	}
	if kind != apidoc.KindOpaque {
		carries := consumed(kind, dt != nil && dt.Kind() == reflect.Struct)
		for _, k := range slices.Sorted(maps.Keys(m)) {
			if carries(k) || k == "enum" && len(enum) == 0 || !present(m[k]) {
				continue
			}
			if !reflect.DeepEqual(m[k], walked[k]) {
				return nil, unrepresentable(kind, m, k, types, path)
			}
			// The walked enum is the type's Enum or NamedEnum values, its own
			// declaration rather than the walked shape, so it does not give way;
			// the failure is that method's.
			if k == "enum" && dt != nil && (enumer(dt) || namedEnumer(dt)) {
				method := enumMethod(dt)
				return nil, &methodFailure{t: dt, method: method, err: pathErrorf(path, "keyword %q from %v.%s is not representable on %s; drop the method, or have PrepareJSONSchema drop it or list it with a type in an allOf arm of its own", k, methodOwner(dt, method), method, kindPhrase(kind, m))}
			}
		}
	}

	var n *apidoc.IRNode
	switch kind {
	case apidoc.KindRef:
		ref, _ := m["$ref"].(string)
		name, ok := w.refName(ref, in)
		if !ok {
			return nil, refErr(ref, path, in)
		}
		n = &apidoc.IRNode{Kind: apidoc.KindRef, Ref: name}

	case apidoc.KindCombinator:
		if n, err = w.ingestArms(m, path, in); err != nil {
			return nil, err
		}

	case apidoc.KindEnum:
		if len(types) == 0 {
			return nil, pathErrorf(path, "enum without a type is not canonical")
		}
		n = &apidoc.IRNode{Kind: apidoc.KindEnum, Types: types, Enum: slices.Clone(enum)}

	case apidoc.KindObject:
		if n, err = w.ingestObject(props, dt, types, path, in); err != nil {
			return nil, err
		}

	case apidoc.KindArray:
		n = &apidoc.IRNode{Kind: apidoc.KindArray, Types: types}
		var et reflect.Type
		if dt != nil && (dt.Kind() == reflect.Slice || dt.Kind() == reflect.Array) {
			et, _, _, _ = w.substituted(dt.Elem(), reflect.Value{})
		}
		switch v := items.(type) {
		case []any:
			if len(v) > 0 {
				return nil, pathErrorf(path, `tuple-form "items" is not representable; JSON Schema 2020-12 writes a tuple as "prefixItems", which only an opaque fragment carries: add the schema with Components.Add(<Name>, apidoc.RawFragment(...)) and reference it as "#/definitions/<Name>"`)
			}
			n.Items = emptyOpaque()
		case map[string]any:
			sub := in
			if dt != nil && dt.Kind() == reflect.Slice {
				sub.hidden = false
			}
			el, err := w.ingestMap(v, et, path+".items", sub)
			if err != nil {
				return nil, err
			}
			n.Items = w.elementNull(el, dt, in)
		default:
			// An Opaque false is no JSON object, which the huma bridge needs;
			// true admits anything, which the IR spells as the empty fragment.
			if v == false {
				return nil, pathErrorf(path, `keyword "items" false is not representable; write "maxItems":0 for an array that holds no element`)
			}
			n.Items = emptyOpaque()
		}

	case apidoc.KindScalar:
		n = &apidoc.IRNode{Kind: apidoc.KindScalar, Types: types}

	default:
		// A typeless schema is any value; its keywords fold into the Opaque
		// bytes, written as swaggest writes them: keys sorted, zero lower bounds
		// and empty lists left out. Below the top level they are carried as
		// declared, so an empty arms or type list or a tuple-form items there
		// is refused.
		if k := schemaref.EmptyList(m); k != "" {
			return nil, emptyListErr(k, path)
		}
		if found, empty := schemaref.TupleItems(m); found && empty {
			return nil, pathErrorf(path, `keyword "items" lists an empty tuple, draft-7's form, which JSON Schema 2020-12 does not allow; drop it, and write an "additionalItems" schema beside it as "items"`)
		} else if found {
			return nil, pathErrorf(path, `keyword "items" lists a tuple of schemas, draft-7's form, which JSON Schema 2020-12 does not allow; write the tuple as "prefixItems", and an "additionalItems" schema beside it as "items"`)
		}
		v, err := w.refsInDocument(typelessKeys(m), path, in)
		if err != nil {
			return nil, err
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, pathErrorf(path, "%w", err)
		}
		frag, err := apidoc.OpaqueFragment(raw)
		if err != nil {
			return nil, pathErrorf(path, "%w", err)
		}
		return frag.IR(), nil
	}

	if err := w.ingestAdditional(n, ap, dt, path, in); err != nil {
		return nil, err
	}
	if err := w.ingestAnnotations(n, m, path, in); err != nil {
		return nil, err
	}
	for _, k := range slices.Sorted(maps.Keys(ext)) {
		if err := n.SetExtension(k, ext[k]); err != nil {
			return nil, pathErrorf(path, "%w", err)
		}
	}
	return n, nil
}

// checkShapes refuses a structural keyword whose value has a JSON type
// swaggest's decoder does not read, which would otherwise drop the keyword.
// A null reads as absent.
func checkShapes(m map[string]any, path string) error {
	for _, k := range slices.Sorted(maps.Keys(m)) {
		v := m[k]
		if v == nil {
			continue
		}
		_, isMap := v.(map[string]any)
		_, isList := v.([]any)
		_, isBool := v.(bool)
		_, isString := v.(string)
		var want string
		switch k {
		case "$ref", "$id", "$schema", "$comment":
			if !isString {
				want = "a string"
			}
		case "enum", "examples", "allOf", "anyOf", "oneOf":
			if !isList {
				want = "an array"
			}
		case "required":
			if !isList {
				want = "an array"
				break
			}
			for _, r := range v.([]any) {
				if _, ok := r.(string); !ok {
					want = "an array of strings"
				}
			}
		case "definitions", "patternProperties", "dependencies":
			if !isMap {
				want = "an object"
			}
		case "properties":
			if !isMap {
				want = "an object"
				break
			}
			for _, p := range v.(map[string]any) {
				if _, ok := p.(map[string]any); !ok && p != nil {
					if _, ok := p.(bool); !ok {
						want = "an object of schemas"
					}
				}
			}
		case "additionalProperties", "additionalItems", "contains", "propertyNames", "if", "then", "else", "not":
			if !isMap && !isBool {
				want = "a schema"
			}
		case "items":
			if !isMap && !isBool && !isList {
				want = "a schema or an array"
			}
		}
		if want != "" {
			return pathErrorf(path, "keyword %q is not %s", k, want)
		}
	}
	return nil
}

// checkEmpty refuses an empty enum, which admits no value, and an empty arms
// or type list, which JSON Schema 2020-12 does not allow. Other empty lists
// and objects say nothing and read as absent.
func checkEmpty(m map[string]any, path string) error {
	for _, k := range []string{"allOf", "anyOf", "enum", "oneOf", "type"} {
		if v, ok := m[k].([]any); !ok || len(v) > 0 {
			continue
		}
		if k == "enum" {
			return pathErrorf(path, `keyword "enum" lists no values, so it admits none; list the values it admits, or drop it`)
		}
		return emptyListErr(k, path)
	}
	return nil
}

// emptyListErr refuses keyword k, an arms or type list with no element.
func emptyListErr(k, path string) error {
	if k == "type" {
		return pathErrorf(path, `keyword "type" lists no types, which JSON Schema 2020-12 does not allow; list at least one, or drop it`)
	}
	return pathErrorf(path, "keyword %q lists no schemas, which JSON Schema 2020-12 does not allow; list at least one, or drop it", k)
}

// rejectKeywords refuses the first standard keyword, in this order, that the
// IR does not model.
func rejectKeywords(m map[string]any, path string) error {
	nonEmpty := func(k string) bool {
		v, _ := m[k].(map[string]any)
		return len(v) > 0
	}
	for _, k := range []struct {
		name string
		set  bool
	}{
		{"$id", m["$id"] != nil},
		{"$schema", m["$schema"] != nil},
		{"$comment", m["$comment"] != nil},
		{"additionalItems", m["additionalItems"] != nil},
		{"contains", m["contains"] != nil},
		{"patternProperties", nonEmpty("patternProperties")},
		{"dependencies", nonEmpty("dependencies")},
		{"propertyNames", m["propertyNames"] != nil},
		{"if", m["if"] != nil},
		{"then", m["then"] != nil},
		{"else", m["else"] != nil},
		{"not", m["not"] != nil && !isObject(m["not"])},
		{"definitions", nonEmpty("definitions")},
	} {
		if k.set {
			return pathErrorf(path, "keyword %q is outside the typed IR", k.name)
		}
	}
	return nil
}

func isObject(v any) bool {
	_, ok := v.(map[string]any)
	return ok
}

func declaresArms(m map[string]any) bool {
	for _, k := range []string{"anyOf", "oneOf", "allOf"} {
		if a, _ := m[k].([]any); len(a) > 0 {
			return true
		}
	}
	return false
}

// anyKind are the keywords a node of every kind carries: those
// ingestAnnotations reads, not, and additionalProperties, which JSON Schema
// 2020-12 applies beside a $ref and to a value of any type.
var anyKind = map[string]bool{
	"additionalProperties": true, "const": true, "contentEncoding": true, "contentMediaType": true,
	"default": true, "deprecated": true, "description": true, "examples": true, "exclusiveMaximum": true,
	"exclusiveMinimum": true, "format": true, "maxItems": true, "maxLength": true, "maxProperties": true,
	"maximum": true, "minItems": true, "minLength": true, "minProperties": true, "minimum": true,
	"multipleOf": true, "not": true, "pattern": true, "readOnly": true, "title": true, "uniqueItems": true,
	"writeOnly": true,
}

// shapeKeywords are the keywords that give an object, an array or a scalar its
// shape: those kinds' own keywords and additionalProperties.
var shapeKeywords = func() []string {
	out := []string{"additionalProperties"}
	for _, k := range []apidoc.Kind{apidoc.KindObject, apidoc.KindArray, apidoc.KindScalar} {
		for _, kw := range kindKeywords(k, true) {
			if !slices.Contains(out, kw) {
				out = append(out, kw)
			}
		}
	}
	return out
}()

// consumed reports whether a node of kind carries a keyword. An object
// carries required only for a struct type, whose fields and the policy own
// required-ness.
func consumed(kind apidoc.Kind, structType bool) func(keyword string) bool {
	own := kindKeywords(kind, structType)
	return func(k string) bool {
		return anyKind[k] || strings.HasPrefix(k, "x-") || slices.Contains(own, k)
	}
}

// kindKeywords are the keywords a node of kind carries beyond anyKind.
func kindKeywords(kind apidoc.Kind, structType bool) []string {
	var own []string
	switch kind {
	case apidoc.KindRef:
		own = []string{"$ref"}
	case apidoc.KindCombinator:
		own = []string{"anyOf", "oneOf", "allOf"}
	case apidoc.KindEnum:
		own = []string{"type", "enum"}
	case apidoc.KindObject:
		own = []string{"type", "properties"}
		if structType {
			own = append(own, "required")
		}
	case apidoc.KindArray:
		own = []string{"type", "items"}
	case apidoc.KindScalar:
		own = []string{"type"}
	}
	return own
}

// present reports a keyword value that says something: a null, an empty list
// and an empty object read as absent.
func present(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	return true
}

// kindPhrase names the node of kind that m is read into.
func kindPhrase(kind apidoc.Kind, m map[string]any) string {
	if kind == apidoc.KindCombinator {
		for _, a := range []string{"anyOf", "oneOf", "allOf"} {
			if present(m[a]) {
				return a
			}
		}
	}
	return map[apidoc.Kind]string{
		apidoc.KindRef: "a $ref", apidoc.KindEnum: "an enum", apidoc.KindObject: "an object",
		apidoc.KindArray: "an array", apidoc.KindScalar: "a scalar",
	}[kind]
}

// unrepresentable refuses keyword k of m, which a node of kind does not
// carry, with the fix that keeps it.
func unrepresentable(kind apidoc.Kind, m map[string]any, k string, types []string, path string) error {
	on := kindPhrase(kind, m)
	hint := ", or list it in an allOf arm of its own"
	switch {
	case k == "type" && kind == apidoc.KindRef && slices.Contains(types, "null"):
		// Beside a $ref the null would still have to satisfy the target.
		hint = `, or write anyOf [{"$ref":...},{"type":"null"}] for a nullable reference`
	case k == "properties":
		// An arm of properties alone has no struct type to order them by.
		hint = ""
	case k == "enum":
		hint = ", or list it with a type in an allOf arm of its own"
	}
	return pathErrorf(path, "keyword %q is not representable on %s; drop it%s", k, on, hint)
}

// ingestArms is an anyOf, oneOf or allOf node.
func (w *walker) ingestArms(m map[string]any, path string, in ingestion) (*apidoc.IRNode, error) {
	n := &apidoc.IRNode{Kind: apidoc.KindCombinator}
	groups := []struct {
		label string
		dst   *[]*apidoc.IRNode
	}{{"anyOf", &n.AnyOf}, {"oneOf", &n.OneOf}, {"allOf", &n.AllOf}}
	nonEmpty := 0
	for _, g := range groups {
		if a, _ := m[g.label].([]any); len(a) > 0 {
			nonEmpty++
		}
	}
	if nonEmpty > 1 {
		return nil, pathErrorf(path, "more than one of anyOf/oneOf/allOf is not representable")
	}
	for _, g := range groups {
		arms, _ := m[g.label].([]any)
		if len(arms) == 0 {
			continue
		}
		out := make([]*apidoc.IRNode, 0, len(arms))
		for i, a := range arms {
			am, ok := a.(map[string]any)
			if _, isBool := a.(bool); isBool {
				return nil, pathErrorf(path, "boolean %s arm is not representable", g.label)
			} else if !ok {
				return nil, pathErrorf(path, "keyword %q lists a value that is not a schema", g.label)
			}
			arm, err := w.ingestMap(am, nil, fmt.Sprintf("%s.%s[%d]", path, g.label, i), in)
			if err != nil {
				return nil, err
			}
			out = append(out, arm)
		}
		*g.dst = w.armsNull(out, in)
	}
	return n, nil
}

// ingestObject is an object node. A struct's properties are its fields, in
// its order, each from the schema of its name, with its required-ness and
// null from the policy, lifted by a Null entry and by an embedded pointer it
// is promoted through; a property no field writes is dropped.
func (w *walker) ingestObject(props map[string]any, dt reflect.Type, types []string, path string, in ingestion) (*apidoc.IRNode, error) {
	n := &apidoc.IRNode{Kind: apidoc.KindObject, Types: types, Props: []apidoc.Prop{}}
	if dt != nil && dt.Kind() == reflect.Struct {
		if err := checkFlattenedComponentTags(dt, path); err != nil {
			return nil, err
		}
		for _, f := range jsonshape.Fields(dt) {
			if f.Embed {
				continue
			}
			sf := dt.FieldByIndex(f.Index)
			sub, ok := props[f.Name].(map[string]any)
			if !ok {
				return nil, pathErrorf(path, "field %s (property %q) produced no schema", sf.Name, f.Name)
			}
			// The walk built a substituted field as As, so the result reads by As.
			ft, _, _, _ := w.substituted(sf.Type, reflect.Value{})
			fin := in
			if throughEmbeddedPointer(dt, f.Index) {
				fin.hidden = false
			}
			child, err := w.ingestMap(sub, ft, path+"."+f.Name, fin)
			if err != nil {
				return nil, err
			}
			verdict := w.policy(sf)
			if s, _ := w.substituteOf(sf.Type); s.Null {
				verdict = liftNull(verdict)
			}
			if throughEmbeddedPointer(dt, f.Index) {
				verdict = liftOptional(verdict)
			}
			if verdict == apidoc.VerdictPlain && hiddenNil(sf.Type, !fin.hidden) {
				verdict = apidoc.VerdictNull
			}
			child = stripNull(child)
			if verdict == apidoc.VerdictNull || verdict == apidoc.VerdictOptionalNull {
				child = apidoc.Nullable(child)
			}
			n.Props = append(n.Props, apidoc.Prop{Name: f.Name, Schema: child, Required: verdict != apidoc.VerdictOptional && verdict != apidoc.VerdictOptionalNull})
		}
	} else if len(props) > 0 {
		return nil, pathErrorf(path, "properties without a struct type to order them by")
	}
	return n, nil
}

// ingestAdditional reads additionalProperties onto a node of any kind. Only
// an object's subschema describes the values of dt, so on another kind it is
// read with no Go type.
func (w *walker) ingestAdditional(n *apidoc.IRNode, ap any, dt reflect.Type, path string, in ingestion) error {
	switch v := ap.(type) {
	case bool:
		n.AdditionalProperties = v
	case map[string]any:
		if n.Kind != apidoc.KindObject {
			dt = nil
		}
		var vt reflect.Type
		sub := in
		if dt != nil && dt.Kind() == reflect.Map {
			vt, _, _, _ = w.substituted(dt.Elem(), reflect.Value{})
			sub.hidden = true
		}
		el, err := w.ingestMap(v, vt, path+".additionalProperties", sub)
		if err != nil {
			return err
		}
		n.AdditionalProperties = w.elementNull(el, dt, in)
	}
	return nil
}

// elementNull widens an element of the container type ct as the walk does: a
// reference to a definition that admits null, a nilElement and a Null entry's
// key. Inside a declared schema the declaration owns its elements.
func (w *walker) elementNull(n *apidoc.IRNode, ct reflect.Type, in ingestion) *apidoc.IRNode {
	if in.declared {
		return n
	}
	n = w.refNullByName(n)
	if ct == nil {
		return n
	}
	switch ct.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
		addressable := ct.Kind() == reflect.Slice || ct.Kind() == reflect.Array && !in.hidden
		if s, _ := w.substituteOf(ct.Elem()); nilElement(ct.Elem(), addressable) || s.Null {
			return apidoc.Nullable(n)
		}
	}
	return n
}

// armsNull widens the arms that reference a definition admitting null,
// unless an arm admits null already, which would then match twice.
func (w *walker) armsNull(arms []*apidoc.IRNode, in ingestion) []*apidoc.IRNode {
	if in.declared || slices.ContainsFunc(arms, w.isNullArm) || slices.ContainsFunc(arms, w.typelessArm) {
		return arms
	}
	for i := range arms {
		arms[i] = w.refNullByName(arms[i])
	}
	return arms
}

// typelessNullArm reports a typeless object or array arm that admits null,
// which apidoc.Nullable tells by leaving it as it is.
func typelessNullArm(n *apidoc.IRNode) bool {
	return (n.Kind == apidoc.KindObject || n.Kind == apidoc.KindArray) && len(n.Types) == 0 && apidoc.Nullable(n) == n
}

// typelessArm reports an arm that admits null by being typeless: inline, or a
// reference to a definition that is, read back by its component name.
func (w *walker) typelessArm(n *apidoc.IRNode) bool {
	if n.Kind != apidoc.KindRef {
		return typelessNullArm(n)
	}
	for t, d := range w.defs {
		if w.name(t) == n.Ref && d.fail == nil && d.own != nil && typelessNullArm(d.own) {
			return true
		}
	}
	return false
}

// refNullByName widens a reference to null when the definition it names
// admits null. A property's null is the policy's instead.
func (w *walker) refNullByName(n *apidoc.IRNode) *apidoc.IRNode {
	if n.Kind != apidoc.KindRef || !w.namedNull(n.Ref, false) {
		return n
	}
	return apidoc.Nullable(n)
}

// ingestAnnotations copies the validation and annotation keywords onto n.
func (w *walker) ingestAnnotations(n *apidoc.IRNode, m map[string]any, path string, in ingestion) error {
	var errs []string
	num := func(k string) *float64 {
		switch v := m[k].(type) {
		case nil:
			return nil
		case float64:
			return &v
		}
		errs = append(errs, fmt.Sprintf("keyword %q is not a number", k))
		return nil
	}
	count := func(k string, zeroAbsent bool) *int {
		f := num(k)
		if f == nil {
			return nil
		}
		if *f != math.Trunc(*f) {
			errs = append(errs, fmt.Sprintf("keyword %q is not an integer", k))
			return nil
		}
		i := int(*f)
		if zeroAbsent && i == 0 {
			return nil
		}
		return &i
	}
	text := func(k string) string {
		switch v := m[k].(type) {
		case nil:
			return ""
		case string:
			return v
		}
		errs = append(errs, fmt.Sprintf("keyword %q is not a string", k))
		return ""
	}
	flag := func(k string) bool {
		switch v := m[k].(type) {
		case nil:
			return false
		case bool:
			return v
		}
		errs = append(errs, fmt.Sprintf("keyword %q is not a boolean", k))
		return false
	}
	n.Minimum, n.Maximum = num("minimum"), num("maximum")
	n.ExclusiveMinimum, n.ExclusiveMaximum = num("exclusiveMinimum"), num("exclusiveMaximum")
	n.MultipleOf = num("multipleOf")
	n.MaxLength, n.MinLength = count("maxLength", false), count("minLength", true)
	n.MaxItems, n.MinItems = count("maxItems", false), count("minItems", true)
	n.MaxProperties, n.MinProperties = count("maxProperties", false), count("minProperties", true)
	n.UniqueItems = flag("uniqueItems")
	n.Pattern, n.Format = text("pattern"), text("format")
	n.Description, n.Title = text("description"), text("title")
	n.ContentEncoding, n.ContentMediaType = text("contentEncoding"), text("contentMediaType")
	for _, k := range []string{"const", "default"} {
		// The IR reads a nil default or const as absent.
		if v, ok := m[k]; ok && v == nil {
			return pathErrorf(path, "keyword %q value null is not supported: a null default or const cannot be written; drop it", k)
		}
	}
	n.Const, n.Default = m["const"], m["default"]
	if ex, _ := m["examples"].([]any); len(ex) > 0 {
		n.Examples = slices.Clone(ex)
	}
	n.ReadOnly, n.WriteOnly, n.Deprecated = flag("readOnly"), flag("writeOnly"), flag("deprecated")
	if len(errs) > 0 {
		return pathErrorf(path, "%s", strings.Join(errs, ", "))
	}
	if not, ok := m["not"].(map[string]any); ok {
		sub, err := w.ingestMap(not, nil, path+".not", in)
		if err != nil {
			return err
		}
		if !in.declared {
			sub = w.refNullByName(sub)
		}
		n.Not = sub
	}
	return nil
}

// typesOf reads a type keyword into the IR's list, null last.
func typesOf(v any, path string) ([]string, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case string:
		return []string{t}, nil
	case []any:
		out := make([]string, 0, len(t))
		null := false
		for _, x := range t {
			s, ok := x.(string)
			if !ok {
				return nil, pathErrorf(path, "type %v is not a string", x)
			}
			if s == "null" {
				null = true
				continue
			}
			out = append(out, s)
		}
		if null {
			out = append(out, "null")
		}
		return out, nil
	}
	return nil, pathErrorf(path, "type keyword %v is not a string or an array", v)
}

// typelessKeys drops the keys swaggest's encoder leaves out: a null, a zero
// lower bound, an empty list or map. A const, default or x- value, an empty
// or null one included, and an empty not say something, so they stay, as
// swaggest's encoder keeps them.
func typelessKeys(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if k == "const" || k == "default" || k == "not" && v != nil || strings.HasPrefix(k, "x-") {
			out[k] = v
			continue
		}
		switch x := v.(type) {
		case nil:
			continue
		case float64:
			if x == 0 && (k == "minLength" || k == "minItems" || k == "minProperties") {
				continue
			}
		case []any:
			if len(x) == 0 {
				continue
			}
		case map[string]any:
			if len(x) == 0 {
				continue
			}
		}
		out[k] = v
	}
	return out
}

// refName is the component name a $ref names, and false when it names none.
// A declaration writes swaggest's definitions prefix; a Preparer may also
// write the document's. apidoc resolves component names only, so any other
// form, a name outside the component alphabet included, can never resolve,
// except in a Preparer's result a name this walk gives a type: the walk wrote
// it into the Preparer's input, and checkNames refuses it for that type.
func (w *walker) refName(ref string, in ingestion) (string, bool) {
	name, ok := strings.CutPrefix(ref, defPrefix)
	if !ok && in.prepared {
		name, ok = strings.CutPrefix(ref, apidoc.RefPrefix)
	}
	return name, ok && (apidoc.ValidateComponentName(name) == nil || in.prepared && w.claimed(name))
}

// claimed reports whether the walk gives name to a type, read from the
// finished run and recorded. Without a finished run the name is taken as
// claimed, since refusing it would end the walk before a later claimant is
// met; answersHeld sends a wrong guess to a second run. A Preparer's own walk
// is never checked, so it reads its own claims.
func (w *walker) claimed(name string) bool {
	if w.isolated {
		return w.claims(name)
	}
	v := true
	if w.finished != nil {
		v = w.finished.claims(name)
	}
	w.claimAsked[name] = v
	return v
}

// claims reports a defined type's component name or a reached type's override.
func (w *walker) claims(name string) bool {
	for t := range w.defs {
		if w.name(t) == name {
			return true
		}
	}
	for t := range w.reached {
		if w.overrides[t] == name {
			return true
		}
	}
	return false
}

// refErr refuses a declared $ref that names no component, naming the copy
// into the document as the fix for one into another document.
func refErr(ref, path string, in ingestion) error {
	if schemaref.External(ref) {
		form := `"` + defPrefix + `<Name>"`
		if in.prepared {
			form += ` or "` + apidoc.RefPrefix + `<Name>"`
		}
		return pathErrorf(path, "%v declares $ref %q into another document, which wireleaf does not resolve; copy that schema into the document with Components.Add(<Name>, apidoc.RawFragment(...)) and reference it as %s",
			in.owner, ref, form)
	}
	form := `"` + defPrefix + `<Name>"`
	if in.prepared {
		form += `, or "` + apidoc.RefPrefix + `<Name>" in a Preparer's result,`
	}
	return pathErrorf(path, "%v declares $ref %q, which names no component; write %s with <Name> matching ^[a-zA-Z0-9._-]+$, and list a schema owned outside the document with Components.ExternalRefs",
		in.owner, ref, form)
}

// refsInDocument moves every "$ref" at a schema position of a decoded JSON
// schema into the document's form, refusing the first, in sorted order, that
// names no component.
func (w *walker) refsInDocument(v any, path string, in ingestion) (any, error) {
	var bad []string
	out := schemaref.Rewrite(v, func(ref string) string {
		name, ok := w.refName(ref, in)
		if !ok {
			bad = append(bad, ref)
		}
		return apidoc.RefPrefix + name
	})
	if len(bad) > 0 {
		return nil, refErr(slices.Min(bad), path, in)
	}
	return out, nil
}
