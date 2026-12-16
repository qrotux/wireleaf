package huma

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

// The tags huma's SchemaFromField applies to a parameter schema that the
// reflector's dialect reads too (dialectKeys in reflector/tags.go, plus enum,
// const, default and example); both lists must match those two sources.
// huma puts itemKeys on an array's items (its targetSchema).
var (
	itemKeys = []string{"format", "enum", "minimum", "exclusiveMinimum", "maximum", "exclusiveMaximum",
		"multipleOf", "minLength", "maxLength", "pattern"}
	nodeKeys = []string{"minItems", "maxItems", "uniqueItems", "minProperties", "maxProperties",
		"readOnly", "writeOnly", "deprecated"}
)

// elementHint matches the reflector's element hint (reflector/typekeys.go and
// reflector/tags.go), always the last clause of its message, which names an
// items. or additionalProperties. key that neither huma nor this check reads
// on a parameter. The anchor keeps a quoted tag value with the same words out.
var elementHint = regexp.MustCompile(`; put (?:it|the values) on the elements with \S+$`)

// CheckParams returns what Register panics with, as an error, for the first
// parameter field of in whose tags the reflector refuses, or nil. Call it
// before humav2.Register, which applies the tags unchecked; it reads the
// component set as it stands at the call.
func (b *Registry) CheckParams(in reflect.Type) error {
	if b == nil {
		return errors.New("adapters/huma: CheckParams on a nil *Registry")
	}
	if d := apidoc.DerefType(in); d == nil || d.Kind() != reflect.Struct {
		return fmt.Errorf("adapters/huma: CheckParams: input %v is not a struct", in)
	}
	return b.checkParams(in)
}

// checkParams walks the parameter fields of in as huma's findParams finds
// them and returns the first refusal from checkParam.
func (b *Registry) checkParams(in reflect.Type) error {
	seen := map[reflect.Type]bool{}
	var walk func(reflect.Type) error
	walk = func(t reflect.Type) error {
		t = apidoc.DerefType(t)
		if t.Kind() != reflect.Struct || seen[t] {
			return nil
		}
		seen[t] = true
		for i := range t.NumField() {
			f := t.Field(i)
			var err error
			switch {
			case !f.IsExported() || f.Name == "Body":
			case f.Anonymous:
				err = walk(f.Type)
			default:
				if name, ok := paramName(f); ok {
					err = b.checkParam(t, f, name)
				}
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	return walk(in)
}

// paramError is a refused parameter: its text names the parameter, and it
// unwraps to the reflector's whole error, so errors.As still finds the
// PathError whose location the text replaces.
type paramError struct {
	msg string
	err error
}

func (e *paramError) Error() string { return e.msg }

func (e *paramError) Unwrap() error { return e.err }

// paramName is the name of the parameter f declares, read as huma reads it.
func paramName(f reflect.StructField) (string, bool) {
	for _, loc := range []string{"path", "query", "header", "form", "cookie"} {
		if v := f.Tag.Get(loc); v != "" {
			name, _, _ := strings.Cut(v, ",")
			return name, true
		}
	}
	return "", false
}

// checkParam reflects a holder of f's tags, a field of the struct owner, on
// the type the bridge describes f as, its schema discarded.
func (b *Registry) checkParam(owner reflect.Type, f reflect.StructField, name string) error {
	t := f.Type
	if t == cookieType {
		t = stringType // as Schema describes it
	}
	shape, ok := b.paramShape(t, map[reflect.Type]bool{})
	if !ok {
		return nil
	}
	d := apidoc.DerefType(shape)
	// huma puts no keyword on the items of a bound type's $ref.
	_, bound := b.c.TypeName(d)
	array := (d.Kind() == reflect.Slice || d.Kind() == reflect.Array) && d.Elem().Kind() != reflect.Uint8 && !bound
	var tag strings.Builder
	add := func(key, as string) {
		if v := f.Tag.Get(key); v != "" {
			fmt.Fprintf(&tag, " %s:%s", as, strconv.Quote(v))
		}
	}
	for _, k := range itemKeys {
		if array {
			add(k, "items."+k)
		} else {
			add(k, k)
		}
	}
	for _, k := range nodeKeys {
		add(k, k)
	}
	// huma reads an array's default and example as a comma list, and puts
	// const on the items, where the reflector reads none of them.
	if !array {
		for _, k := range []string{"const", "default", "example"} {
			add(k, k)
		}
	}
	if tag.Len() == 0 {
		return nil
	}
	hold := reflect.StructOf([]reflect.StructField{{Name: "V", Type: shape, Tag: reflect.StructTag(`json:"v"` + tag.String())}})
	overrides := b.c.TypeNames()
	overrides[hold] = d.Name() + "Hold"
	if _, err := b.r.ReflectComponents([]reflect.Type{hold}, overrides); err != nil {
		msg := err.Error()
		if pe := (*reflector.PathError)(nil); errors.As(err, &pe) && pe.Path == hold.String()+".v" {
			msg = pe.Err.Error()
		}
		if elementHint.MatchString(msg) {
			msg += "; on a parameter, drop the tag"
		}
		return &paramError{msg: fmt.Sprintf("adapters/huma: parameter %s (field %s of %v): %s", name, f.Name, owner, msg), err: err}
	}
	return nil
}

// paramShape is the type the bridge describes the parameter type t as (see
// Schema and kindOf): a bound type itself, which the holder reaches as its
// $ref, a scalar's kind, a text unmarshaler or a struct huma describes
// itself (url.URL; see componentWorthy) as a string, a byte slice or
// array as []byte, a container of such elements. ok is false for a type that
// keeps huma's answer.
func (b *Registry) paramShape(t reflect.Type, seen map[reflect.Type]bool) (reflect.Type, bool) {
	d := apidoc.DerefType(t)
	if seen[d] {
		return nil, false
	}
	seen[d] = true
	defer delete(seen, d)
	ptr := func(s reflect.Type, ok bool) (reflect.Type, bool) {
		if ok && t.Kind() == reflect.Pointer {
			s = reflect.PointerTo(s)
		}
		return s, ok
	}
	if alias, ok := b.aliases[d]; ok {
		return ptr(b.paramShape(alias, seen))
	}
	if sub, ok := b.substituteOf(d); ok {
		return ptr(b.paramShape(sub.As, seen))
	}
	if name, ok := b.c.NodeComponent(d); ok {
		w, ok := b.c.TypeOf(name)
		return ptr(w, ok)
	}
	if _, ok := b.c.TypeName(d); ok {
		return ptr(d, true)
	}
	pd := reflect.PointerTo(d)
	for _, iface := range []reflect.Type{schemaProviderType, schemaTransformerType} {
		if d.Implements(iface) || pd.Implements(iface) {
			return nil, false
		}
	}
	switch k := d.Kind(); {
	case bareKinds[k] != nil:
		return ptr(bareKinds[k], true)
	case d.Implements(textUnmarshalerType) || pd.Implements(textUnmarshalerType),
		k == reflect.Struct && !componentWorthy(d):
		return ptr(reflect.TypeFor[string](), true)
	case (k == reflect.Slice || k == reflect.Array) && d.Elem().Kind() == reflect.Uint8:
		return ptr(reflect.TypeFor[[]byte](), true)
	case k == reflect.Slice || k == reflect.Array || k == reflect.Map:
		e, ok := b.paramShape(d.Elem(), seen)
		switch {
		case !ok:
			return nil, false
		case k == reflect.Slice:
			return ptr(reflect.SliceOf(e), true)
		case k == reflect.Array:
			return ptr(reflect.ArrayOf(d.Len(), e), true)
		}
		return ptr(reflect.MapOf(d.Key(), e), true)
	}
	return ptr(d, true)
}
