package reflector

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/apidoc"
)

// componentName is the OpenAPI 3.1 alphabet of a components.schemas key.
var componentName = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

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

// propPath is the dotted path of the property a hook is called for.
func propPath(params jsonschema.InterceptPropParams) string {
	// params.Path starts at the "#" document root, which names nothing a Go
	// author recognises; it aliases the engine's live path, hence the copy.
	path := params.Path
	if len(path) > 0 && path[0] == "#" {
		path = path[1:]
	}
	return strings.Join(append(append([]string{}, path...), params.Name), ".")
}

// componentHook is the InterceptProp option behind the `component` tag.
func (e *engine) componentHook(params jsonschema.InterceptPropParams) error {
	if _, ok := params.Field.Tag.Lookup("component"); !ok {
		return nil
	}
	if !params.Processed {
		e.componentDepth++
		return nil
	}
	e.componentDepth--
	return e.applyComponentTag(params)
}

// applyComponentTag replaces the tagged value with a $ref to the named
// component. The value is located by the engine's schema shape, not the Go
// kind: json.RawMessage is a slice yet reflects without items, so it is
// replaced whole.
func (e *engine) applyComponentTag(params jsonschema.InterceptPropParams) error {
	name := params.Field.Tag.Get("component")
	if !componentName.MatchString(name) {
		return fmt.Errorf("reflector: %s: component tag %q is not a component name (want ^[A-Za-z0-9._-]+$)", propPath(params), name)
	}
	ps := params.PropertySchema

	// prefix is the tag prefix the engine reads the target's keywords under;
	// set writes the replacement where the target lives.
	var (
		target = ps
		prefix string
		set    func(*jsonschema.Schema)
	)
	switch {
	case ps.Items != nil && ps.Items.SchemaOrBool != nil && ps.Items.SchemaOrBool.TypeObject != nil:
		target, prefix = ps.Items.SchemaOrBool.TypeObject, "items."
		set = func(s *jsonschema.Schema) { ps.Items.SchemaOrBool.TypeObject = s }
	case ps.AdditionalProperties != nil && ps.AdditionalProperties.TypeObject != nil:
		target, prefix = ps.AdditionalProperties.TypeObject, "additionalProperties."
		set = func(s *jsonschema.Schema) { ps.AdditionalProperties.TypeObject = s }
	default:
		set = func(s *jsonschema.Schema) { *ps = *s }
	}
	element := prefix != ""

	// The tag check runs first: the engine's own `ref` tag puts a $ref on the
	// target, and the $ref check would otherwise report it instead.
	if conflicts := componentConflicts(params.Field.Tag, prefix); len(conflicts) > 0 {
		return fmt.Errorf("reflector: %s: component tag cannot combine with %s: the $ref replaces the value they constrain", propPath(params), strings.Join(conflicts, ", "))
	}
	found, err := firstRef(target)
	if err != nil {
		return fmt.Errorf("reflector: %s: %w", propPath(params), err)
	}
	if found != "" {
		// The engine has already emitted that component's definition, so
		// replacing the value would leave it in the output as an orphan.
		return fmt.Errorf("reflector: %s: component tag on a value that reflects to component %q; the tag replaces plain values only", propPath(params), e.refName(strings.TrimPrefix(found, defPrefix)))
	}

	ref := defPrefix + name
	repl := &jsonschema.Schema{
		Title:       target.Title,
		Description: target.Description,
		Deprecated:  target.Deprecated,
		ReadOnly:    target.ReadOnly,
		WriteOnly:   target.WriteOnly,
		Default:     target.Default,
		Examples:    target.Examples,
	}
	if element && target.HasType(jsonschema.Null) {
		// An element whose own schema declares null keeps it, in the shape
		// apidoc.Nullable gives a reference. A pointer element gets its null
		// during conversion.
		repl.AnyOf = []jsonschema.SchemaOrBool{
			{TypeObject: &jsonschema.Schema{Ref: &ref}},
			jsonschema.Null.ToSchemaOrBool(),
		}
	} else {
		repl.Ref = &ref
	}
	set(repl)
	return nil
}

// componentConflicts returns the field's tag keys, sorted, that constrain the
// target under prefix or anything below it. An unprefixed enum or ref on a
// container is one too: the engine puts an enum on the container ahead of its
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

// firstRef returns the first "$ref" in the serialized schema, an engine
// schema or an IR node, walking object keys in sorted order, so every keyword
// is searched and the pick is stable.
func firstRef(s any) (string, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return "", fmt.Errorf("component tag target is not serializable: %w", err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", fmt.Errorf("component tag target is not serializable: %w", err)
	}
	var walk func(any) string
	walk = func(v any) string {
		switch t := v.(type) {
		case map[string]any:
			for _, k := range slices.Sorted(maps.Keys(t)) {
				if r, ok := t[k].(string); ok && k == "$ref" {
					return r
				}
				if r := walk(t[k]); r != "" {
					return r
				}
			}
		case []any:
			for _, sub := range t {
				if r := walk(sub); r != "" {
					return r
				}
			}
		}
		return ""
	}
	return walk(v), nil
}

func (e *engine) checkFlattenedComponentTags(st reflect.Type, path string) error {
	return checkFlattenedComponentTags(st, path)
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
				return fmt.Errorf("reflector: %s: component tag on an embedded struct that is flattened; tag its fields instead", fpath)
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
// values of a map, else n itself. propPath is the engine's path of the
// property, which its messages name.
func (w *walker) applyComponentTag(n *apidoc.IRNode, f reflect.StructField, propPath string) (*apidoc.IRNode, error) {
	name := f.Tag.Get("component")
	if !componentName.MatchString(name) {
		return nil, w.dialectErr(fmt.Errorf("reflector: %s: component tag %q is not a component name (want ^[A-Za-z0-9._-]+$)", propPath, name))
	}
	target, prefix := n, ""
	if n.Kind == apidoc.KindArray && n.Items != nil {
		target, prefix = n.Items, "items."
	} else if ap, ok := n.AdditionalProperties.(*apidoc.IRNode); ok {
		target, prefix = ap, "additionalProperties."
	}
	if conflicts := componentConflicts(f.Tag, prefix); len(conflicts) > 0 {
		return nil, w.dialectErr(fmt.Errorf("reflector: %s: component tag cannot combine with %s: the $ref replaces the value they constrain", propPath, strings.Join(conflicts, ", ")))
	}
	found, err := firstRef(target)
	if err != nil {
		return nil, w.dialectErr(fmt.Errorf("reflector: %s: %w", propPath, err))
	}
	if found != "" {
		return nil, w.dialectErr(fmt.Errorf("reflector: %s: component tag on a value that reflects to component %q; the tag replaces plain values only", propPath, strings.TrimPrefix(found, apidoc.RefPrefix)))
	}
	meta := target
	if target.Kind == apidoc.KindOpaque {
		if meta, err = opaqueMeta(target); err != nil {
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
	// An element keeps the null its own node admits: a pointer element's, or
	// a declared one.
	if apidoc.DerefType(f.Type).Elem().Kind() == reflect.Pointer || admitsNull(target) {
		repl = apidoc.Nullable(repl)
	}
	c := *n
	if prefix == "items." {
		c.Items = repl
	} else {
		c.AdditionalProperties = repl
	}
	return &c, nil
}

func admitsNull(n *apidoc.IRNode) bool {
	if slices.Contains(n.Types, "null") {
		return true
	}
	return slices.ContainsFunc(n.AnyOf, isNullArm) || slices.ContainsFunc(n.OneOf, isNullArm)
}

// opaqueMeta reads the annotations a $ref keeps from the bytes of an Opaque
// node.
func opaqueMeta(n *apidoc.IRNode) (*apidoc.IRNode, error) {
	var m struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Deprecated  bool   `json:"deprecated"`
		ReadOnly    bool   `json:"readOnly"`
		WriteOnly   bool   `json:"writeOnly"`
		Default     any    `json:"default"`
		Examples    []any  `json:"examples"`
	}
	if err := json.Unmarshal(n.Opaque, &m); err != nil {
		return nil, err
	}
	return &apidoc.IRNode{
		Title: m.Title, Description: m.Description, Deprecated: m.Deprecated,
		ReadOnly: m.ReadOnly, WriteOnly: m.WriteOnly, Default: m.Default, Examples: m.Examples,
	}, nil
}
