// Package collide exists only for the adapter's tests: its types share their
// NAMES with types or component names of the test package, which is how a
// component-name claim from two packages is exercised.
package collide

import "encoding/json"

// Addr declares a trivial schema of its own, so the reflector inlines it
// wherever it is reached and defines a component only when it is a root.
type Addr struct{ v string }

// JSONSchemaBytes returns the trivial string schema Addr declares.
func (Addr) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"string"}`), nil }

// MarshalJSON encodes Addr as a JSON string.
func (a Addr) MarshalJSON() ([]byte, error) { return json.Marshal(a.v) }

// UnmarshalJSON decodes a JSON string into Addr.
func (a *Addr) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &a.v) }

// Error shares its Go name with the component WithErrorType binds to the application's error type.
type Error struct {
	Reason string `json:"reason"`
}

// Leaf shares its name with the test package's Leaf and fails reflected
// alone: encoding/json writes no chan.
type Leaf struct {
	C chan int `json:"c"`
}

// Twin shares its name and its schema with the test package's Twin.
type Twin struct {
	X int `json:"x"`
}
