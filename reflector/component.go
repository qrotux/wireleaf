package reflector

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/internal/schemaref"
)

// componentConflictKeys are the structural and validation keywords a tag can
// set: under a `component` tag they would constrain a value the $ref replaces.
var componentConflictKeys = map[string]bool{
	"iD": true, "schema": true, "ref": true, "comment": true, "multipleOf": true, "maximum": true,
	"exclusiveMaximum": true, "minimum": true, "exclusiveMinimum": true, "maxLength": true,
	"minLength": true, "pattern": true, "maxItems": true, "minItems": true, "uniqueItems": true,
	"maxProperties": true, "minProperties": true, "format": true, "contentMediaType": true,
	"contentEncoding": true, "enum": true, "const": true,
}

// componentMetaKeys are the annotations that survive the replacement: they
// move onto the $ref.
var componentMetaKeys = map[string]bool{
	"title": true, "description": true, "deprecated": true, "readOnly": true,
	"writeOnly": true, "default": true, "examples": true,
}

// componentConflicts returns the field's tag keys, sorted, that constrain the
// target under prefix or anything below it. An unprefixed enum or ref on a
// container is one too: the enum is read onto the container ahead of its
// items, and a ref replaces the container itself.
func componentConflicts(tag reflect.StructTag, prefix string) []string {
	var out []string
	for _, k := range tagKeys(tag) {
		if prefix != "" && (k == "enum" || k == "ref") {
			out = append(out, k)
			continue
		}
		rest, ok := strings.CutPrefix(k, prefix)
		if !ok {
			continue
		}
		if componentConflictKeys[rest] {
			out = append(out, k)
			continue
		}
		below := false
		for {
			r, ok := strings.CutPrefix(rest, "items.")
			if !ok {
				r, ok = strings.CutPrefix(rest, "additionalProperties.")
			}
			if !ok {
				break
			}
			rest, below = r, true
		}
		if below && (componentConflictKeys[rest] || componentMetaKeys[rest]) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// tagKeys lists the keys of a struct tag, parsed by the grammar of
// reflect.StructTag.Lookup.
func tagKeys(tag reflect.StructTag) []string {
	var keys []string
	for tag != "" {
		i := 0
		for i < len(tag) && tag[i] == ' ' {
			i++
		}
		tag = tag[i:]
		if tag == "" {
			break
		}
		i = 0
		for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
			i++
		}
		if i == 0 || i+1 >= len(tag) || tag[i] != ':' || tag[i+1] != '"' {
			break
		}
		name := string(tag[:i])
		tag = tag[i+1:]
		i = 1
		for i < len(tag) && tag[i] != '"' {
			if tag[i] == '\\' {
				i++
			}
			i++
		}
		if i >= len(tag) {
			break
		}
		tag = tag[i+1:]
		keys = append(keys, name)
	}
	return keys
}

// firstRef returns the first "$ref" at a schema position of the serialized IR
// node, walking object keys in sorted order so the pick is stable; a "$ref"
// inside data such as a default is a value, not a reference.
func firstRef(s any) (string, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return "", fmt.Errorf("component tag target is not serializable: %w", err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", fmt.Errorf("component tag target is not serializable: %w", err)
	}
	if refs := schemaref.Refs(v); len(refs) > 0 {
		return refs[0], nil
	}
	return "", nil
}

// checkFlattenedComponentTags refuses a `component` tag on an embedded struct
// that is flattened: its fields take the embed's place, so the tag has no
// value to replace and would be dropped silently. It follows the flattening
// rules of collectFields.
func checkFlattenedComponentTags(st reflect.Type, path string) error {
	inProgress := map[reflect.Type]bool{}
	var walk func(st reflect.Type, path string) error
	walk = func(st reflect.Type, path string) error {
		if inProgress[st] {
			return nil
		}
		inProgress[st] = true
		defer delete(inProgress, st)

		for i := 0; i < st.NumField(); i++ {
			f := st.Field(i)
			tag := f.Tag.Get("json")
			if tag == "-" || !f.Anonymous || tagName(tag) != "" {
				continue
			}
			et := apidoc.DerefType(f.Type)
			if et == nil || et.Kind() != reflect.Struct {
				continue
			}
			// The embed has no property name; its Go field name stands in.
			fpath := path + "." + f.Name
			if _, ok := f.Tag.Lookup("component"); ok {
				return pathErrorf(fpath, "component tag on an embedded struct that is flattened; tag its fields instead")
			}
			if err := walk(et, fpath); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(st, path)
}

// applyComponentTag replaces the value a field's `component` tag names on
// the walker's property node n with a $ref: the items of an array, else the
// values of a map, else n itself. propPath is the property's path in the
// tag dialect's messages.
func (w *walker) applyComponentTag(n *apidoc.IRNode, f reflect.StructField, propPath string) (*apidoc.IRNode, error) {
	name := f.Tag.Get("component")
	if err := apidoc.ValidateComponentName(name); err != nil {
		return nil, w.dialectErr(pathErrorf(propPath, "component tag: %w", err))
	}
	// Only a slice, an array or a map field targets its items or values: a
	// struct's embed-option map is not the field's own, so the whole struct
	// is the target there.
	target, prefix := n, ""
	ft := apidoc.DerefType(f.Type)
	switch ft.Kind() {
	case reflect.Slice, reflect.Array:
		if n.Kind == apidoc.KindArray && n.Items != nil {
			target, prefix = n.Items, "items."
		}
	case reflect.Map:
		if ap, ok := n.AdditionalProperties.(*apidoc.IRNode); ok {
			target, prefix = ap, "additionalProperties."
		}
	}
	if conflicts := componentConflicts(f.Tag, prefix); len(conflicts) > 0 {
		return nil, w.dialectErr(pathErrorf(propPath, "component tag cannot combine with %s: the $ref replaces the value they constrain", strings.Join(conflicts, ", ")))
	}
	found, err := firstRef(target)
	if err != nil {
		return nil, w.dialectErr(pathErrorf(propPath, "%w", err))
	}
	if found != "" {
		return nil, w.dialectErr(pathErrorf(propPath, "component tag on a value that reflects to component %q; the tag replaces plain values only", strings.TrimPrefix(found, apidoc.RefPrefix)))
	}
	meta := target
	if target.Kind == apidoc.KindOpaque {
		if meta, err = opaqueAnnotations(target); err != nil {
			return nil, err
		}
	}
	repl := &apidoc.IRNode{
		Kind: apidoc.KindRef, Ref: name,
		Title: meta.Title, Description: meta.Description, Deprecated: meta.Deprecated,
		ReadOnly: meta.ReadOnly, WriteOnly: meta.WriteOnly, Default: meta.Default, Examples: meta.Examples,
	}
	if prefix == "" {
		return repl, nil
	}
	// The $ref admits null by the element rule, or where the replaced node
	// declares one, as it does for an array's elements inside a map value,
	// which are not addressable.
	if sub, _ := w.substituteOf(ft.Elem()); nilElement(ft.Elem(), ft.Kind() != reflect.Map) || sub.Null || admitsNull(target, w.isNullArm) {
		repl = w.nullable(repl)
	}
	c := *n
	if prefix == "items." {
		c.Items = repl
	} else {
		c.AdditionalProperties = repl
	}
	return &c, nil
}

func admitsNull(n *apidoc.IRNode, isNullArm func(*apidoc.IRNode) bool) bool {
	if slices.Contains(n.Types, "null") {
		return true
	}
	return slices.ContainsFunc(n.AnyOf, isNullArm) || slices.ContainsFunc(n.OneOf, isNullArm)
}

// nullable widens n to admit null, unless n is a union an arm of which admits
// null already, read by name when it is a $ref: under oneOf a null arm beside
// it would match null twice. apidoc.Nullable reads inline arms only.
func (w *walker) nullable(n *apidoc.IRNode) *apidoc.IRNode {
	if n.Kind == apidoc.KindCombinator && w.holdsNull(n) {
		return n
	}
	return apidoc.Nullable(n)
}

// holdsNull reports a node that admits null as it stands, a $ref read by the
// definition it names.
func (w *walker) holdsNull(n *apidoc.IRNode) bool {
	return admitsNullBy(n, w.refHoldsNull)
}

// refHoldsNull reports that the component named admits null without its
// references' null: null alone, by being typeless, or through its arms.
func (w *walker) refHoldsNull(name string) bool {
	return w.namedNull(name, nullAlone) || w.namedNull(name, nullTypeless) || w.namedNull(name, nullArms)
}

// admitsNullBy reports a node that admits null as it stands: a typeless one,
// or one whose types or anyOf or oneOf arms do, a reference widened to its
// definition's null included. byName judges a $ref.
func admitsNullBy(n *apidoc.IRNode, byName func(string) bool) bool {
	if n.Kind == apidoc.KindRef {
		return byName(n.Ref)
	}
	arm := func(a *apidoc.IRNode) bool { return admitsNullBy(a, byName) }
	return typelessNullArm(n) || len(n.AllOf) == 0 && admitsNull(n, arm)
}

// opaqueAnnotations reads the annotations an Opaque node holds in its bytes
// onto a node of their own, so the component tag carries them as it carries
// a typed node's.
func opaqueAnnotations(n *apidoc.IRNode) (*apidoc.IRNode, error) {
	var m struct {
		Minimum          *float64 `json:"minimum"`
		Maximum          *float64 `json:"maximum"`
		ExclusiveMinimum *float64 `json:"exclusiveMinimum"`
		ExclusiveMaximum *float64 `json:"exclusiveMaximum"`
		MultipleOf       *float64 `json:"multipleOf"`
		MinLength        *int     `json:"minLength"`
		MaxLength        *int     `json:"maxLength"`
		MinItems         *int     `json:"minItems"`
		MaxItems         *int     `json:"maxItems"`
		MinProperties    *int     `json:"minProperties"`
		MaxProperties    *int     `json:"maxProperties"`
		UniqueItems      bool     `json:"uniqueItems"`
		Pattern          string   `json:"pattern"`
		Format           string   `json:"format"`
		Description      string   `json:"description"`
		Title            string   `json:"title"`
		ContentEncoding  string   `json:"contentEncoding"`
		ContentMediaType string   `json:"contentMediaType"`
		Const            any      `json:"const"`
		Default          any      `json:"default"`
		Examples         []any    `json:"examples"`
		ReadOnly         bool     `json:"readOnly"`
		WriteOnly        bool     `json:"writeOnly"`
		Deprecated       bool     `json:"deprecated"`
	}
	if err := json.Unmarshal(n.Opaque, &m); err != nil {
		return nil, err
	}
	return &apidoc.IRNode{
		Minimum: m.Minimum, Maximum: m.Maximum, ExclusiveMinimum: m.ExclusiveMinimum, ExclusiveMaximum: m.ExclusiveMaximum,
		MultipleOf: m.MultipleOf, MinLength: m.MinLength, MaxLength: m.MaxLength, MinItems: m.MinItems, MaxItems: m.MaxItems,
		MinProperties: m.MinProperties, MaxProperties: m.MaxProperties, UniqueItems: m.UniqueItems,
		Pattern: m.Pattern, Format: m.Format, Description: m.Description, Title: m.Title,
		ContentEncoding: m.ContentEncoding, ContentMediaType: m.ContentMediaType,
		Const: m.Const, Default: m.Default, Examples: m.Examples,
		ReadOnly: m.ReadOnly, WriteOnly: m.WriteOnly, Deprecated: m.Deprecated,
	}, nil
}
