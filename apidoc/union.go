package apidoc

// A Union value is the single fact both document arms derive from: the oneOf
// fragment (Schema below) and the per-variant statuses an application's
// operation layer reads for envelope derivation. The runtime half — marshalling
// the value a handler actually returned and picking its status — is not part of
// this package.

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
)

// UnionVariant is one arm of a Union: a wire type plus the HTTP status that
// carries it. Implemented by Variant[T].
type UnionVariant interface {
	VariantType() reflect.Type
	VariantStatus() int
}

// Variant declares one Union arm, e.g. apidoc.Variant[Created]{Status: 201}.
type Variant[T any] struct{ Status int }

func (v Variant[T]) VariantType() reflect.Type { return reflect.TypeFor[T]() }

func (v Variant[T]) VariantStatus() int { return v.Status }

// Union is a declared sum type over 2+ wire variants. Discriminator names the
// property that distinguishes the arms; it is STORED but not emitted into the
// document fragment.
type Union struct {
	Discriminator string
	Variants      []UnionVariant
}

// UnionOf declares a sum type. Fewer than 2 variants is a wiring bug — a
// 1-armed union is just the type itself — so it panics (declaration time, never
// per-request).
func UnionOf(discriminator string, vs ...UnionVariant) Union {
	if len(vs) < 2 {
		panic(fmt.Sprintf("apidoc: UnionOf(%q): need at least 2 variants, got %d", discriminator, len(vs)))
	}
	return Union{Discriminator: discriminator, Variants: vs}
}

// Schema renders each variant through r and composes {"oneOf": [...]} in
// declaration order (deterministic committed document). The Discriminator is
// deliberately NOT emitted here (see Union).
//
// c is the shared component set the arms are resolved against and written
// into, the same way the huma adapter's registry bridge resolves a body type:
// an arm whose type c already binds is a $ref to that component; a nested
// struct c binds is $ref'd under its bound name; every other auxiliary the
// reflector emits is registered into c (a nil owner type), so a nested struct
// never leaves a $ref to a Go type name no component has. A variant that
// implements BodySchemaProvider pins its ENTIRE arm body to that schema (e.g.
// RefTo a pre-registered named component) instead of struct reflection.
func (u Union) Schema(r Reflector, c *Components) (Schema, error) {
	if c == nil {
		return Schema{}, fmt.Errorf("apidoc: Union.Schema: nil Components")
	}
	parts := make([]Schema, len(u.Variants))
	for i, v := range u.Variants {
		s, err := variantSchema(r, c, v.VariantType())
		if err != nil {
			return Schema{}, err
		}
		parts[i] = s
	}
	return OneOf(parts...), nil
}

// variantSchema resolves one arm: a BodySchemaProvider whole-body override, a
// type c already binds, or struct reflection whose auxiliaries land in c.
func variantSchema(r Reflector, c *Components, t reflect.Type) (Schema, error) {
	d := DerefType(t)
	if d == nil || d.Kind() != reflect.Struct {
		return Schema{}, fmt.Errorf("apidoc: union variant %v must be a struct", t)
	}
	if p, ok := reflect.New(d).Elem().Interface().(BodySchemaProvider); ok {
		return p.BodySchema(), nil
	}
	if name, ok := c.TypeName(d); ok {
		return RefTo(name), nil
	}
	top, err := reflectInline(r, c, d, "union variant "+d.Name())
	if err != nil {
		return Schema{}, err
	}
	return Schema{n: top}, nil
}

// reflectInline reflects struct d as a standalone object: every binding c holds
// goes in as a name override, d itself under its Go name (see topName), and
// every auxiliary the reflector emits is registered into c unless c already
// binds its name. label prefixes every error it returns.
func reflectInline(r Reflector, c *Components, d reflect.Type, label string) (*IRNode, error) {
	// Overriding d's name picks the top fragment out of the result regardless
	// of the implementation's default naming. The name reaches the document
	// through every reference a recursive d makes to itself.
	name, placeholder := c.topName(d)
	overrides := c.TypeNames()
	overrides[d] = name
	out, err := r.ReflectComponents([]reflect.Type{d}, overrides)
	if err != nil {
		return nil, fmt.Errorf("apidoc: %s: %w", label, err)
	}
	top, ok := out[name]
	if !ok || top == nil {
		return nil, fmt.Errorf("apidoc: %s: reflector emitted no top component", label)
	}
	if placeholder {
		for _, n := range out {
			if slices.Contains(refsOf(n), name) {
				return nil, fmt.Errorf("apidoc: %s: %v refers to itself and its Go name is not a valid component name; bind it with Components.RegisterType first", label, d)
			}
		}
	}
	for _, aux := range slices.Sorted(maps.Keys(out)) {
		if aux == name {
			continue // d itself is inlined by the caller, never a component
		}
		if _, bound := c.TypeOf(aux); bound {
			continue // named by an override: c already owns this component
		}
		if err := c.RegisterReflected(aux, out[aux], nil); err != nil {
			return nil, fmt.Errorf("apidoc: %s: %w", label, err)
		}
	}
	return top, nil
}

// topName names reflectInline's top fragment: d's Go name when it is a valid
// component name, else the name c binds d to, else a placeholder that must not
// reach the document (placeholder reports the last case).
func (c *Components) topName(d reflect.Type) (name string, placeholder bool) {
	if ValidateComponentName(d.Name()) == nil {
		return d.Name(), false
	}
	if name, ok := c.TypeName(d); ok {
		return name, false
	}
	return c.inlineTopName(), true
}

// inlineTopName returns a component name for reflectInline's top fragment that
// no Go type can be named after (generated names hold no '.') and that c does
// not use.
func (c *Components) inlineTopName() string {
	name := "apidoc.inline"
	for i := 2; c.nameInUse(name); i++ {
		name = fmt.Sprintf("apidoc.inline-%d", i)
	}
	return name
}

// nameInUse reports whether name is registered, bound to a type, or whitelisted
// as external in c.
func (c *Components) nameInUse(name string) bool {
	_, entry := c.entries[name]
	_, bound := c.byName[name]
	return entry || bound || c.external[name]
}
