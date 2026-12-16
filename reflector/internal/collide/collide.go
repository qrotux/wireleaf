// Package collide exists only for the reflector's tests: its types share their
// NAMES with types of the test package, which is how a component-name claim from
// two packages is exercised.
package collide

// Dup collides by name with the test package's own Dup.
type Dup struct {
	B string `json:"b"`
}

// State collides by name with the test package's own State.
type State string

// Status collides by name with the test package's own Status.
type Status string

// Label collides by name with the test package's own Label.
type Label struct {
	X int `json:"x"`
}

// Labels collides by name with the test package's own Labels.
type Labels []string

// Shared collides by name with a compat test type. It declares a trivial
// schema that admits null, so it is inlined and has no component.
type Shared struct{}

// JSONSchemaBytes declares the schema.
func (Shared) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":["string","null"]}`), nil }

// NullOnly collides by name with a compat test type. It declares null alone,
// a trivial schema, so it is inlined and has no component.
type NullOnly struct{}

// JSONSchemaBytes declares the schema.
func (NullOnly) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"null"}`), nil }

// Hidden collides by name with a compat test type whose definition is built
// but never emitted.
type Hidden struct {
	B int `json:"b"`
}
