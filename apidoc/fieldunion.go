package apidoc

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// FieldArm maps one discriminator value to the property of the union's type it fills.
type FieldArm struct {
	Value string // the discriminator's value for this arm
	Field string // the JSON property name the arm fills, not the Go field name
}

// Arm declares one FieldUnion arm.
func Arm[S ~string](value S, field string) FieldArm {
	return FieldArm{Value: string(value), Field: field}
}

// FieldUnion is a sum type carried by ONE struct: a string discriminator,
// common properties, and one property per variant.
type FieldUnion struct {
	Type          reflect.Type
	Discriminator string
	Arms          []FieldArm
}

// FieldUnionOf declares a field union over T.
func FieldUnionOf[T any](discriminator string, arms ...FieldArm) FieldUnion {
	u := FieldUnion{Type: reflect.TypeFor[T](), Discriminator: discriminator, Arms: arms}
	if err := u.check(); err != nil {
		panic(fmt.Sprintf("apidoc: FieldUnionOf[%v](%q): %v", reflect.TypeFor[T](), discriminator, err))
	}
	return u
}

// namedStruct returns u.Type without pointers, or nil unless that is a named
// struct. An anonymous struct is rejected too: the reflector emits no component
// for it, so there is no name to pick the reflected object out by.
func (u FieldUnion) namedStruct() reflect.Type {
	if d := DerefType(u.Type); d != nil && d.Kind() == reflect.Struct && d.Name() != "" {
		return d
	}
	return nil
}

// check validates the declaration. Schema repeats it, since a literal bypasses
// FieldUnionOf.
func (u FieldUnion) check() error {
	if u.namedStruct() == nil {
		return fmt.Errorf("type %v is not a named struct", u.Type)
	}
	if u.Discriminator == "" {
		return errors.New("discriminator is empty")
	}
	if len(u.Arms) < 2 {
		return fmt.Errorf("need at least 2 arms, got %d", len(u.Arms))
	}
	seen := make(map[string]bool, len(u.Arms))
	for _, a := range u.Arms {
		switch {
		case a.Field == "":
			return fmt.Errorf("arm %q: field is empty", a.Value)
		case a.Field == u.Discriminator:
			return fmt.Errorf("arm %q: field is the discriminator", a.Value)
		case seen[a.Value]:
			return fmt.Errorf("duplicate arm value %q", a.Value)
		}
		seen[a.Value] = true
	}
	return nil
}

// Schema reflects T once and composes one object per arm into a oneOf.
//
// It never binds T and ignores a binding c already holds for T: bind T to the
// union's component with RegisterType so that references to T reach the union.
// When T sets additionalProperties to false and encoding/json may leave out
// every arm field, every arm is closed too. Nodes are shared between the arms,
// so treat the result as immutable.
func (u FieldUnion) Schema(r Reflector, c *Components) (Schema, error) {
	if c == nil {
		return Schema{}, fmt.Errorf("apidoc: FieldUnion.Schema: nil Components")
	}
	d := u.namedStruct()
	if err := u.check(); err != nil {
		label := fmt.Sprintf("%v", u.Type)
		if d != nil {
			label = d.Name()
		}
		return Schema{}, fmt.Errorf("apidoc: FieldUnion[%s]: %w", label, err)
	}
	name := d.Name()
	top, err := reflectInline(r, c, d, "FieldUnion["+name+"]")
	if err != nil {
		return Schema{}, err
	}
	fail := func(format string, args ...any) (Schema, error) {
		return Schema{}, fmt.Errorf("apidoc: FieldUnion[%s]: %s", name, fmt.Sprintf(format, args...))
	}
	if top.Kind != KindObject {
		return fail("%s reflects to a %s, not an object", name, top.Kind)
	}
	closeArms := top.AdditionalProperties == false && armFieldsOmitted(top, d, u.Arms)
	if own, err := ownKeywords(top, closeArms); err != nil {
		return Schema{}, fmt.Errorf("apidoc: FieldUnion[%s]: %w", name, err)
	} else if len(own) > 0 {
		return fail("%s's own keyword(s) %s cannot be distributed over the arms", name, strings.Join(own, ", "))
	}

	have := func() string {
		names := make([]string, len(top.Props))
		for i, p := range top.Props {
			names[i] = p.Name
		}
		return strings.Join(names, ", ")
	}
	i := slices.IndexFunc(top.Props, func(p Prop) bool { return p.Name == u.Discriminator })
	if i < 0 {
		return fail("discriminator %q is not a property of %s (have %s)", u.Discriminator, name, have())
	}
	// disc carries the property's own metadata onto every const; kind is what
	// the property admits, looked up through a $ref when it is one.
	disc := irNonNull(top.Props[i].Schema)
	kind := disc
	if disc.Kind == KindRef {
		comp, ok := c.Get(disc.Ref)
		if !ok {
			return fail("discriminator %q refers to component %q, which c does not hold; register it before calling Schema", u.Discriminator, disc.Ref)
		}
		kind = irNonNull(comp.IR())
	}
	if (kind.Kind != KindScalar && kind.Kind != KindEnum) || !slices.Equal(kind.Types, []string{"string"}) {
		got := kind.Kind.String()
		if kind.Kind == KindScalar || kind.Kind == KindEnum {
			got += " " + strings.Join(kind.Types, ",")
		}
		return fail("discriminator %q is not a string property (got %s)", u.Discriminator, got)
	}
	if kind.Kind == KindEnum {
		// A type whose Enum() returns typed constants yields members of that
		// named type, so a member matches by its string value.
		for _, a := range u.Arms {
			if !slices.ContainsFunc(kind.Enum, func(m any) bool {
				v := reflect.ValueOf(m)
				return v.Kind() == reflect.String && v.String() == a.Value
			}) {
				return fail("arm %q: value is not in the discriminator's enum %v", a.Value, kind.Enum)
			}
		}
	}

	fields := make(map[string]bool, len(u.Arms))
	for _, a := range u.Arms {
		if !slices.ContainsFunc(top.Props, func(p Prop) bool { return p.Name == a.Field }) {
			return fail("arm %q: field %q is not a property of %s (have %s)", a.Value, a.Field, name, have())
		}
		fields[a.Field] = true
	}

	arms := make([]Schema, len(u.Arms))
	for j, a := range u.Arms {
		props := make([]Prop, 0, len(top.Props))
		for _, p := range top.Props {
			switch {
			case p.Name == u.Discriminator:
				// default and examples describe the whole range of the
				// discriminator; with a single const they would contradict it.
				cn := &IRNode{Kind: KindScalar, Types: []string{"string"}, Const: a.Value}
				copyMetadata(cn, disc)
				cn.Default, cn.Examples = nil, nil
				props = append(props, Prop{Name: p.Name, Schema: cn, Required: true})
			case p.Name == a.Field:
				props = append(props, Prop{Name: p.Name, Schema: irNonNull(p.Schema), Required: true})
			case fields[p.Name]: // another arm's field stays out of this arm
			default:
				props = append(props, p)
			}
		}
		arm := newObject(props)
		if closeArms {
			arm.AdditionalProperties = false
		}
		arms[j] = Schema{n: arm}
	}
	w := OneOf(arms...)
	w.n.Title, w.n.Description, w.n.Deprecated = top.Title, top.Description, top.Deprecated
	if len(top.Extensions) > 0 {
		w.n.Extensions = maps.Clone(top.Extensions)
		w.n.extRefs = collectRefs(w.n.Extensions)
	}
	return w, nil
}

// armFieldsOmitted reports whether every arm field is optional in top and left
// out by encoding/json when empty, so that a closed arm never meets another
// arm's field in real output. A field top lacks passes: Schema reports it
// later.
func armFieldsOmitted(top *IRNode, d reflect.Type, arms []FieldArm) bool {
	for _, a := range arms {
		i := slices.IndexFunc(top.Props, func(p Prop) bool { return p.Name == a.Field })
		if i >= 0 && (top.Props[i].Required || !goOmits(d, a.Field)) {
			return false
		}
	}
	return true
}

// goOmits reports whether exactly one direct field of struct d encodes as
// property name and encoding/json can leave it out. A field promoted through
// an embed is not resolved and reports false.
func goOmits(d reflect.Type, name string) bool {
	var match []reflect.StructField
	for i := range d.NumField() {
		f := d.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		tagName, _, _ := strings.Cut(tag, ",")
		ft := DerefType(f.Type)
		if f.Anonymous {
			if tagName == "" && ft.Kind() == reflect.Struct {
				continue // flattened: its fields are promoted
			}
			if !f.IsExported() && ft.Kind() != reflect.Struct {
				continue
			}
		} else if !f.IsExported() {
			continue
		}
		if tagName == "" {
			tagName = f.Name
		}
		if tagName == name {
			match = append(match, f)
		}
	}
	if len(match) != 1 {
		return false
	}
	f := match[0]
	_, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
	optList := strings.Split(opts, ",")
	if slices.Contains(optList, "omitzero") {
		return true
	}
	if !slices.Contains(optList, "omitempty") {
		return false
	}
	// The kinds encoding/json's omitempty can find empty; an array only when it
	// has no elements.
	switch f.Type.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64:
		return true
	case reflect.Array:
		return f.Type.Len() == 0
	}
	return false
}

// ownKeywords lists, sorted, the keywords of top other than its object
// structure, the metadata Schema moves onto the oneOf and, when closeArms is
// set, the additionalProperties Schema moves onto every arm.
func ownKeywords(top *IRNode, closeArms bool) ([]string, error) {
	rest := top.shallowClone()
	rest.Kind, rest.Types, rest.Props = 0, nil, nil
	rest.Title, rest.Description, rest.Deprecated = "", "", false
	rest.Extensions, rest.extRefs = nil, nil
	if closeArms {
		rest.AdditionalProperties = nil
	}
	b, err := rest.MarshalJSON()
	if err != nil {
		return nil, err
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(b, &keys); err != nil {
		return nil, err
	}
	delete(keys, "type")
	return slices.Sorted(maps.Keys(keys)), nil
}
