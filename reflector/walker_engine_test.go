package reflector

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/internal/corpus"
)

// walkerGroups are the corpus groups the walker already covers.
var walkerGroups = []string{"ptr", "embcoll", "embstruct", "named", "mapkey"}

// walkerSkip holds the shapes of walkerGroups left out of the comparison:
// either the walker differs from the engine on purpose, which their own
// tests pin, or the walker does not cover them yet.
var walkerSkip = map[string]string{
	"DomFirst":      "shadowing-field",
	"GenericHolder": "generic-name",
	"PtrPort":       "pointer-unsigned-inline",
	"IfaceFields":   "interface fields, not covered yet",
}

// expectedDifference reports whether shape may reflect differently on the
// walker and on the engine in config.
func expectedDifference(shape, config string) bool { return false }

// componentsLine is the marshalled result, or the error.
func componentsLine(out map[string]*apidoc.IRNode, err error) string {
	if err != nil {
		return "error: " + err.Error()
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "marshal error: " + err.Error()
	}
	return string(b)
}

func TestWalkerMatchesEngine(t *testing.T) {
	// A renamed group or shape would otherwise drop out of the comparison
	// silently.
	for _, g := range walkerGroups {
		if !slices.ContainsFunc(corpus.Cases, func(c corpus.Case) bool { return c.Group == g }) {
			t.Errorf("walkerGroups: no corpus group %q", g)
		}
	}
	for name := range walkerSkip {
		if _, ok := corpus.Find(name); !ok {
			t.Errorf("walkerSkip: no corpus shape %q", name)
		}
	}
	compared := 0
	defer func() {
		if compared == 0 {
			t.Error("no corpus shape compared")
		}
	}()
	for _, c := range corpus.Cases {
		if !slices.Contains(walkerGroups, c.Group) {
			continue
		}
		if _, skip := walkerSkip[c.Name]; skip {
			continue
		}
		compared++
		t.Run(c.Name, func(t *testing.T) {
			roots := c.Roots
			if roots == nil {
				roots = []reflect.Type{c.T}
			}
			r := &Reflector{}
			engine := componentsLine(r.ReflectComponents(roots, nil))
			walker := componentsLine(r.walkComponents(roots, nil))
			if engine != walker && !expectedDifference(c.Name, "default") {
				t.Errorf("walker differs from the engine:\n walker %s\n engine %s", walker, engine)
			}
		})
	}
}
