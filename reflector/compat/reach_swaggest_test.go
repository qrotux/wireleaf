package compat

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/swaggest/jsonschema-go"
)

type (
	// icFmt writes text only through a pointer, so a map value is its fields;
	// its Preparer adds a format to its string form, so as a field it is a
	// definition of another form than its map value.
	icFmt struct {
		Kids map[string]icFmt `json:"kids"`
	}
	icFmtHolder struct {
		F icFmt            `json:"f"`
		M map[string]icFmt `json:"m"`
	}
)

func (*icFmt) MarshalText() ([]byte, error) { return []byte("f"), nil }

func (icFmt) PrepareJSONSchema(s *jsonschema.Schema) error {
	if s.Type != nil && s.Type.SimpleTypes != nil && *s.Type.SimpleTypes == jsonschema.String {
		s.WithFormat("fmt")
	}
	return nil
}

type (
	// rpTitled titles itself with the type its Preparer is handed.
	rpTitled struct {
		A int `json:"a"`
	}
	rpTitledHolder struct {
		V rpTitled   `json:"v"`
		P *rpTitled  `json:"p"`
		S []rpTitled `json:"s"`
	}
	rpTitledPtr struct {
		P *rpTitled `json:"p"`
	}
	rpTitledVal struct {
		V rpTitled `json:"v"`
	}
	// rpParent describes itself with the parent its Preparer is handed and
	// reaches itself, so every reach's form is built once.
	rpParent struct {
		Kids []rpParent `json:"kids"`
		Next *rpParent  `json:"next"`
	}
	rpParentHolder struct {
		P rpParent `json:"p"`
	}
	// rpSeen and rpArmed describe themselves with the schema their Preparer
	// is handed.
	rpSeen struct {
		A int     `json:"a"`
		B *string `json:"b,omitempty"`
		R int     `json:"r" required:"true"`
		N struct {
			X int `json:"x" required:"true"`
			Y int `json:"y"`
		} `json:"n"`
	}
	rpArmed struct {
		A int `json:"a"`
	}
	rpSeenHolder struct {
		S rpSeen  `json:"s"`
		A rpArmed `json:"a"`
	}
)

func (rpTitled) PrepareJSONSchema(s *jsonschema.Schema) error {
	s.WithTitle(fmt.Sprint(s.ReflectType))
	return nil
}

func (rpParent) PrepareJSONSchema(s *jsonschema.Schema) error {
	if s.Parent != nil {
		b, err := json.Marshal(s.Parent)
		if err != nil {
			return err
		}
		s.WithDescription(string(b))
	}
	return nil
}

func describeSeen(s *jsonschema.Schema) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	s.WithDescription(string(b))
	return nil
}

func (rpSeen) PrepareJSONSchema(s *jsonschema.Schema) error  { return describeSeen(s) }
func (rpArmed) PrepareJSONSchema(s *jsonschema.Schema) error { return describeSeen(s) }
func (rpArmed) JSONSchemaOneOf() []any                       { return []any{"", 0} }

// reachCase is a root set and the walker's expected result: the marshalled
// components, or with err set the error's text.
type reachCase struct {
	name  string
	roots []reflect.Type
	want  string
	err   bool
}

// checkReaches reflects every case's roots in the given order and in
// reverse, which must not change the result.
func checkReaches(t *testing.T, cases []reachCase) {
	t.Helper()
	for _, c := range cases {
		for _, roots := range [][]reflect.Type{c.roots, reversed(c.roots)} {
			out, err := reflectWith(t, nil, roots...)
			got := ""
			switch {
			case err != nil && c.err:
				got = err.Error()
			case err != nil:
				t.Errorf("%s %v: %v", c.name, roots, err)
				continue
			case c.err:
				t.Errorf("%s %v: no error, want %s", c.name, roots, c.want)
				continue
			default:
				b, err := json.Marshal(out)
				if err != nil {
					t.Fatal(err)
				}
				got = string(b)
			}
			if got != c.want {
				t.Errorf("%s %v:\n got  %s\n want %s", c.name, roots, got, c.want)
			}
		}
	}
}

func reversed(ts []reflect.Type) []reflect.Type {
	out := make([]reflect.Type, len(ts))
	for i, t := range ts {
		out[len(ts)-1-i] = t
	}
	return out
}

func roots(ts ...reflect.Type) []reflect.Type { return ts }

// TestPreparerReachArguments pins the type and parent each reach hands a
// Preparer: a reach whose result differs from the definition, which the
// Preparer builds for the type itself with no parent, is inline. A Preparer
// type that reaches itself is built once per reach outside its own form.
func TestPreparerReachArguments(t *testing.T) {
	checkReaches(t, []reachCase{
		{"reflect type", roots(reflect.TypeFor[rpTitledHolder]()),
			`{"rpTitled":{"type":"object","properties":{"a":{"type":"integer"}},"required":["a"],"title":"compat.rpTitled"},` +
				`"rpTitledHolder":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rpTitled"},` +
				`"p":{"type":["object","null"],"properties":{"a":{"type":"integer"}},"required":["a"],"title":"*compat.rpTitled"},` +
				`"s":{"type":"array","items":{"$ref":"#/components/schemas/rpTitled"}}},"required":["v","p","s"]}}`, false},
		{"reflect type, split", roots(reflect.TypeFor[rpTitledPtr](), reflect.TypeFor[rpTitledVal]()),
			`{"rpTitled":{"type":"object","properties":{"a":{"type":"integer"}},"required":["a"],"title":"compat.rpTitled"},` +
				`"rpTitledPtr":{"type":"object","properties":{"p":{"type":["object","null"],"properties":{"a":{"type":"integer"}},"required":["a"],"title":"*compat.rpTitled"}},"required":["p"]},` +
				`"rpTitledVal":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/rpTitled"}},"required":["v"]}}`, false},
		{"parent", roots(reflect.TypeFor[rpParentHolder]()),
			`{"rpParent":{"type":"object","properties":{"kids":{"type":"array","items":{"$ref":"#/components/schemas/rpParent"}},"next":{"anyOf":[{"$ref":"#/components/schemas/rpParent"},{"type":"null"}]}},"required":["kids","next"]},` +
				`"rpParentHolder":{"type":"object","properties":{"p":{"type":"object","properties":{"kids":{"type":"array","items":{"$ref":"#/components/schemas/rpParent"}},` +
				`"next":{"anyOf":[{"$ref":"#/components/schemas/rpParent"},{"type":"null"}]}},"required":["kids","next"],"description":"{\"type\":\"object\"}"}},"required":["p"]}}`, false},
	})
}

// TestPreparerInputMatchesEngine pins the schema a Preparer is handed with
// the baseline's bytes: required only from the required tag, and the walked
// shape beside the arms.
func TestPreparerInputMatchesEngine(t *testing.T) {
	checkReaches(t, []reachCase{
		{"input", roots(reflect.TypeFor[rpSeenHolder]()),
			`{"rpArmed":{"oneOf":[{"type":"string"},{"type":"integer"}],` +
				`"description":"{\"properties\":{\"a\":{\"type\":\"integer\"}},\"type\":\"object\",\"oneOf\":[{\"type\":\"string\"},{\"type\":\"integer\"}]}"},` +
				`"rpSeen":{"type":"object","properties":{"a":{"type":"integer"},"b":{"type":"string"},"r":{"type":"integer"},` +
				`"n":{"type":"object","properties":{"x":{"type":"integer"},"y":{"type":"integer"}},"required":["x","y"]}},"required":["a","r","n"],` +
				`"description":"{\"required\":[\"r\"],\"properties\":{\"a\":{\"type\":\"integer\"},\"b\":{\"type\":\"string\"},` +
				`\"n\":{\"required\":[\"x\"],\"properties\":{\"x\":{\"type\":\"integer\"},\"y\":{\"type\":\"integer\"}},\"type\":\"object\"},` +
				`\"r\":{\"type\":\"integer\"}},\"type\":\"object\"}"},` +
				`"rpSeenHolder":{"type":"object","properties":{"s":{"$ref":"#/components/schemas/rpSeen"},"a":{"$ref":"#/components/schemas/rpArmed"}},"required":["s","a"]}}`, false},
	})
}
