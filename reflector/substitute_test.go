package reflector_test

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/qrotux/wireleaf/reflector"
)

type subRoot struct {
	A string `json:"a"`
}

type (
	subKey   struct{ V int }
	subOther struct{ V int }
	subWire  struct{ S string }
)

type subDeclared struct{ V int }

func (subDeclared) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"string"}`), nil }

const subPkg = "github.com/qrotux/wireleaf/reflector_test."

func TestSubstitutesValidation(t *testing.T) {
	key := reflect.TypeFor[subKey]()
	other := reflect.TypeFor[subOther]()
	wire := reflect.TypeFor[subWire]()
	root := reflect.TypeFor[subRoot]()
	prefix := func(name string) string { return "reflector: Substitutes[" + name + "]: " }

	cases := []struct {
		name  string
		subs  map[reflect.Type]reflector.Substitute
		roots []reflect.Type
		want  string
	}{
		{
			name: "nil As",
			subs: map[reflect.Type]reflector.Substitute{key: {}},
			want: prefix(subPkg+"subKey") + "As is nil",
		},
		{
			name: "As is the key",
			subs: map[reflect.Type]reflector.Substitute{key: {As: key}},
			want: prefix(subPkg+"subKey") + "As is the key itself",
		},
		{
			name: "As is the key under a pointer key",
			subs: map[reflect.Type]reflector.Substitute{reflect.PointerTo(key): {As: key}},
			want: prefix(subPkg+"subKey") + "As is the key itself",
		},
		{
			name: "As is itself a key",
			subs: map[reflect.Type]reflector.Substitute{key: {As: other}, other: {As: wire}},
			want: prefix(subPkg+"subKey") + "As " + subPkg + "subOther is itself substituted; chains are not supported",
		},
		{
			name: "As is itself a key under a pointer key",
			subs: map[reflect.Type]reflector.Substitute{key: {As: other}, reflect.PointerTo(other): {As: wire}},
			want: prefix(subPkg+"subKey") + "As " + subPkg + "subOther is itself substituted; chains are not supported",
		},
		{
			name: "As is a pointer",
			subs: map[reflect.Type]reflector.Substitute{key: {As: reflect.PointerTo(wire)}},
			want: prefix(subPkg+"subKey") + "As *reflector_test.subWire is a pointer; describe a null with Null",
		},
		{
			name: "unnamed key",
			subs: map[reflect.Type]reflector.Substitute{reflect.TypeFor[[]string](): {As: wire}},
			want: prefix("[]string") + "the key must be a named, non-interface type",
		},
		{
			name: "interface key",
			subs: map[reflect.Type]reflector.Substitute{reflect.TypeFor[fmt.Stringer](): {As: wire}},
			want: prefix("fmt.Stringer") + "the key must be a named, non-interface type",
		},
		{
			name:  "key requested as a root",
			subs:  map[reflect.Type]reflector.Substitute{key: {As: wire}},
			roots: []reflect.Type{root, key},
			want:  prefix(subPkg+"subKey") + "a substituted type cannot be a requested root",
		},
		{
			name:  "pointer to key requested as a root",
			subs:  map[reflect.Type]reflector.Substitute{key: {As: wire}},
			roots: []reflect.Type{reflect.PointerTo(key)},
			want:  prefix(subPkg+"subKey") + "a substituted type cannot be a requested root",
		},
		{
			name: "key given twice through pointers with different entries",
			subs: map[reflect.Type]reflector.Substitute{key: {As: wire}, reflect.PointerTo(key): {As: wire, Null: true}},
			want: prefix(subPkg+"subKey") + "given twice through pointers with different entries",
		},
		{
			name: "first bad key by name",
			subs: map[reflect.Type]reflector.Substitute{
				wire:                        {},
				other:                       {As: other},
				key:                         {As: reflect.PointerTo(wire)},
				reflect.TypeFor[[]string](): {As: wire},
			},
			want: prefix("[]string") + "the key must be a named, non-interface type",
		},
		{
			name: "first bad named key by name",
			subs: map[reflect.Type]reflector.Substitute{
				wire:  {},
				other: {As: other},
				key:   {As: reflect.PointerTo(wire)},
			},
			want: prefix(subPkg+"subKey") + "As *reflector_test.subWire is a pointer; describe a null with Null",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			roots := tc.roots
			if roots == nil {
				roots = []reflect.Type{root}
			}
			r := &reflector.Reflector{Substitutes: tc.subs}
			// Several runs, since a map's iteration order varies between them.
			for range 20 {
				_, err := r.ReflectComponents(roots, nil)
				if err == nil {
					t.Fatalf("want error %q, got nil", tc.want)
				}
				if err.Error() != tc.want {
					t.Fatalf("error:\n got %q\nwant %q", err.Error(), tc.want)
				}
			}
		})
	}
}

func TestSubstitutesAccepted(t *testing.T) {
	wire := reflect.TypeFor[subWire]()
	key := reflect.TypeFor[subKey]()
	cases := map[string]map[reflect.Type]reflector.Substitute{
		"time.Time key":               {reflect.TypeFor[time.Time](): {As: reflect.TypeFor[string]()}},
		"same entry through pointers": {key: {As: wire, Null: true}, reflect.PointerTo(key): {As: wire, Null: true}},
		"empty":                       {},
	}
	for name, subs := range cases {
		t.Run(name, func(t *testing.T) {
			r := &reflector.Reflector{Substitutes: subs}
			if _, err := r.ReflectComponents([]reflect.Type{reflect.TypeFor[subRoot]()}, nil); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSubstituteOf(t *testing.T) {
	key := reflect.TypeFor[subKey]()
	wire := reflect.TypeFor[subWire]()
	declared := reflect.TypeFor[subDeclared]()
	want := reflector.Substitute{As: wire, Null: true}

	for _, k := range []reflect.Type{key, reflect.PointerTo(key)} {
		r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{k: want}}
		for _, q := range []reflect.Type{key, reflect.PointerTo(key), reflect.PointerTo(reflect.PointerTo(key))} {
			got, ok := r.SubstituteOf(q)
			if !ok || got != want {
				t.Errorf("key %v, query %v: got %+v, %v; want %+v, true", k, q, got, ok, want)
			}
		}
		if got, ok := r.SubstituteOf(wire); ok {
			t.Errorf("key %v, query %v: got %+v, true; want false", k, wire, got)
		}
	}

	var nilR *reflector.Reflector
	if got, ok := nilR.SubstituteOf(key); ok {
		t.Errorf("nil receiver: got %+v, true; want false", got)
	}
	if got, ok := (&reflector.Reflector{}).SubstituteOf(nil); ok {
		t.Errorf("nil type: got %+v, true; want false", got)
	}
	if got, ok := (&reflector.Reflector{}).SubstituteOf(declared); ok {
		t.Errorf("declaring type without an entry: got %+v, true; want false", got)
	}
	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{declared: {As: wire}}}
	if got, ok := r.SubstituteOf(declared); !ok || got.As != wire {
		t.Errorf("declaring type with an entry: got %+v, %v; want As %v", got, ok, wire)
	}
}
