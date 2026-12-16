package reflector_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/qrotux/wireleaf/internal/corpus"
	"github.com/qrotux/wireleaf/reflector"
)

// plainNullArms lists the JSON paths of every object typed exactly "null"
// that has no enum, walking the decoded document.
func plainNullArms(v any, path string, out *[]string) {
	switch x := v.(type) {
	case map[string]any:
		if x["type"] == "null" {
			if _, ok := x["enum"]; !ok {
				*out = append(*out, path)
			}
		}
		for k, c := range x {
			plainNullArms(c, path+"/"+k, out)
		}
	case []any:
		for i, c := range x {
			plainNullArms(c, fmt.Sprintf("%s/%d", path, i), out)
		}
	}
}

// TestNoPlainNullArmReflector pins that no corpus root reflects to a
// null-only schema without enum, which huma's validator would not enforce.
func TestNoPlainNullArmReflector(t *testing.T) {
	scanned := 0
	check := func(name string, roots, marshalers []reflect.Type) {
		ack := map[reflect.Type]bool{}
		for _, m := range marshalers {
			ack[m] = true
		}
		comps, err := (&reflector.Reflector{Marshalers: ack}).ReflectComponents(roots, nil)
		if err != nil {
			return // roots that fail to reflect have no document to scan
		}
		scanned++
		b, err := json.Marshal(comps)
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		var doc any
		if err := json.Unmarshal(b, &doc); err != nil {
			t.Fatalf("%s: decode: %v", name, err)
		}
		var bad []string
		plainNullArms(doc, "", &bad)
		for _, p := range bad {
			t.Errorf("%s: plain null arm at %s", name, p)
		}
	}
	for _, c := range corpus.Cases {
		roots := c.Roots
		if roots == nil {
			roots = []reflect.Type{c.T}
		}
		check(c.Name, roots, c.Marshalers)
	}
	for _, c := range corpus.TagMatrix {
		check(c.Name, []reflect.Type{c.T}, c.Marshalers())
	}
	if scanned < 10 {
		t.Errorf("scanned %d corpus roots, want many more", scanned)
	}
}
