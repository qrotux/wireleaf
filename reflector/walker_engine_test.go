package reflector

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/internal/corpus"
)

// walkerGroups are the corpus groups the walker already covers.
var walkerGroups = []string{"ptr", "embcoll", "embstruct", "named", "mapkey"}

// walkerShapes are the corpus shapes outside walkerGroups the walker covers.
var walkerShapes = []string{"BlankTags", "Stringly", "StringEnum", "Tg", "TgChan", "NestedElemTag", "AnonElemAnno"}

// walkerSkip holds the shapes of walkerGroups the walker does not cover yet.
var walkerSkip = map[string]string{
	"IfaceFields": "interface fields, not covered yet",
}

// manifests are the corpus manifests by name, read once.
var manifests = sync.OnceValues(func() (map[string][]corpus.ManifestLine, error) {
	out := map[string][]corpus.ManifestLine{}
	for _, name := range []string{"flips-expected", "newly-failing-expected"} {
		lines, err := corpus.Manifest(name)
		if err != nil {
			return nil, err
		}
		out[name] = lines
	}
	return out, nil
})

// listedSlugs returns the slugs a difference between the walker and the
// engine on shape in config is listed under: a newly failing input when only
// the walker fails, a flip otherwise. None means the difference is a bug.
func listedSlugs(t *testing.T, shape, config string, walkerErr, engineErr bool) []string {
	t.Helper()
	all, err := manifests()
	if err != nil {
		t.Fatalf("manifests: %v", err)
	}
	name := "flips-expected"
	if walkerErr && !engineErr {
		name = "newly-failing-expected"
	}
	var slugs []string
	for _, l := range all[name] {
		if l.Shape == shape && (l.Config == config || l.Config == "*") {
			slugs = append(slugs, l.Slugs...)
		}
	}
	return slugs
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
	for _, name := range slices.Concat(walkerShapes, slices.Collect(maps.Keys(walkerSkip))) {
		if _, ok := corpus.Find(name); !ok {
			t.Errorf("no corpus shape %q", name)
		}
	}
	var equal, listed int
	compare := func(t *testing.T, name string, roots []reflect.Type) string {
		t.Helper()
		r := &Reflector{}
		engine := componentsLine(r.ReflectComponents(roots, nil))
		walker := componentsLine(r.walkComponents(roots, nil))
		if engine == walker {
			equal++
			return walker
		}
		if len(listedSlugs(t, name, "default", strings.HasPrefix(walker, "error: "), strings.HasPrefix(engine, "error: "))) == 0 {
			t.Errorf("walker differs from the engine:\n walker %s\n engine %s", walker, engine)
			return walker
		}
		listed++
		return walker
	}
	compared := 0
	for _, c := range corpus.Cases {
		if !slices.Contains(walkerGroups, c.Group) && !slices.Contains(walkerShapes, c.Name) {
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
			compare(t, c.Name, roots)
		})
	}
	named := 0
	for _, c := range corpus.TagMatrix {
		// Tags on a node whose JSON type flips are not covered yet.
		if strings.HasPrefix(c.Name, "Flip_") {
			continue
		}
		compared++
		// The tags the engine writes into a named collection's definition
		// are an error naming the tag and the definition.
		var want string
		if slices.Contains(listedSlugs(t, c.Name, "default", true, false), "err-items-named-collection") {
			named++
			key := "items." + strings.Split(c.Name, "_")[1]
			coll := c.T.Field(0).Type.Name()
			want = "error: reflector: " + c.Name + ".v: tag " + key + " would constrain the shared definition " + coll + "; put the constraint on " + coll + " itself"
		}
		t.Run(c.Name, func(t *testing.T) {
			if walker := compare(t, c.Name, []reflect.Type{c.T}); want != "" && walker != want {
				t.Errorf("walker:\n got  %s\n want %s", walker, want)
			}
		})
	}
	if named != 22 {
		t.Errorf("%d tag-matrix cases are listed under err-items-named-collection, want 22", named)
	}
	if compared == 0 {
		t.Error("no corpus shape compared")
	}
	t.Logf("%d equal to the engine, %d differing and listed", equal, listed)
}
