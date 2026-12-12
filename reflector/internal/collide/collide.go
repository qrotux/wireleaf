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
