package reflector

import (
	"encoding/json"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/internal/corpus"
)

// walkerGroups are the corpus groups the walker already covers.
var walkerGroups = []string{"ptr", "embcoll", "embstruct", "named", "mapkey"}

// walkerSkip holds the shapes of walkerGroups the walker does not cover yet.
var walkerSkip = map[string]string{
	"IfaceFields": "interface fields, not covered yet",
}

// manifestLines are both corpus manifests, read once.
var manifestLines = sync.OnceValues(func() ([]corpus.ManifestLine, error) {
	flips, err := corpus.Manifest("flips-expected")
	if err != nil {
		return nil, err
	}
	failing, err := corpus.Manifest("newly-failing-expected")
	if err != nil {
		return nil, err
	}
	return slices.Concat(flips, failing), nil
})

// expectedDifference reports whether a manifest lists shape in config, the
// only way the walker may reflect it differently from the engine.
func expectedDifference(t *testing.T, shape, config string) bool {
	t.Helper()
	lines, err := manifestLines()
	if err != nil {
		t.Fatalf("manifests: %v", err)
	}
	return slices.ContainsFunc(lines, func(l corpus.ManifestLine) bool {
		return l.Shape == shape && (l.Config == config || l.Config == "*")
	})
}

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
			if engine != walker && !expectedDifference(t, c.Name, "default") {
				t.Errorf("walker differs from the engine:\n walker %s\n engine %s", walker, engine)
			}
		})
	}
}
