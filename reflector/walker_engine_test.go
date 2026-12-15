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

// walkerExcluded are the corpus shapes the comparison leaves out, each with
// its reason.
var walkerExcluded = map[string]string{
	"BadTag": "its tag name is read differently by the two encoding/json implementations; TestBadTagName pins it",
}

// walkerConfigs are the manifest configurations the comparison runs.
var walkerConfigs = map[string]*Reflector{
	"default": {},
	"strict":  {StrictMarshalers: true},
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
// engine on shape in config is listed under, in newly-failing-expected when
// newly is set, else in flips-expected.
func listedSlugs(t *testing.T, shape, config string, newly bool) []string {
	t.Helper()
	all, err := manifests()
	if err != nil {
		t.Fatalf("manifests: %v", err)
	}
	name := "flips-expected"
	if newly {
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

// strictPrefix starts the StrictMarshalers report, and strictList precedes
// its entries.
const (
	strictPrefix = "reflector: StrictMarshalers: "
	strictList   = "describe the difference with a Set delta: "
)

// componentsLine is the marshalled result, "strict: " and the entries of a
// StrictMarshalers report, or "error: " and the error.
func componentsLine(out map[string]*apidoc.IRNode, err error) string {
	if err != nil {
		if _, list, ok := strings.Cut(err.Error(), strictList); ok && strings.HasPrefix(err.Error(), strictPrefix) {
			return "strict: " + list
		}
		return "error: " + err.Error()
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "marshal error: " + err.Error()
	}
	return string(b)
}

// listed reports whether a difference between the walker's line and the
// engine's is in the manifests for shape in config. A walker error, or a
// report where the engine gives components, is a newly failing input, and
// only an err-strict- slug judges such a report; any other difference is a
// flip, and only strict-report judges a report.
func listed(t *testing.T, shape, config, walker, engine string) bool {
	t.Helper()
	isErr := func(l string) bool { return strings.HasPrefix(l, "error: ") }
	isStrict := func(l string) bool { return strings.HasPrefix(l, "strict: ") }
	isJSON := func(l string) bool { return !isErr(l) && !isStrict(l) }
	if isStrict(walker) && isJSON(engine) {
		return slices.ContainsFunc(listedSlugs(t, shape, config, true), func(s string) bool { return strings.HasPrefix(s, "err-strict-") })
	}
	if isErr(walker) && !isErr(engine) {
		return len(listedSlugs(t, shape, config, true)) > 0
	}
	slugs := listedSlugs(t, shape, config, false)
	switch {
	case isStrict(walker) || isStrict(engine):
		return slices.Contains(slugs, "strict-report")
	case isJSON(walker) && isJSON(engine):
		return slices.ContainsFunc(slugs, func(s string) bool { return s != "strict-report" })
	}
	return len(slugs) > 0
}

func TestWalkerMatchesEngine(t *testing.T) {
	// A renamed shape would otherwise drop out of the comparison silently.
	for name := range walkerExcluded {
		if _, ok := corpus.Find(name); !ok {
			t.Errorf("walkerExcluded: no corpus shape %q", name)
		}
	}
	for _, config := range slices.Sorted(maps.Keys(walkerConfigs)) {
		t.Run(config, func(t *testing.T) { walkerMatchesEngine(t, config) })
	}
}

// walkerMatchesEngine compares the walker with the engine on every corpus
// and tag-matrix shape in config, both ways: each difference is a manifest
// line, and each manifest line of a compared shape is a difference.
func walkerMatchesEngine(t *testing.T, config string) {
	r := walkerConfigs[config]
	var equal, differing, listedDiffering int
	compared := map[string]bool{}
	compare := func(t *testing.T, name string, roots []reflect.Type) string {
		t.Helper()
		compared[name] = true
		engine := componentsLine(r.ReflectComponents(roots, nil))
		// The engine reports after its walk, before converting, so a report
		// may hide an error the default run shows.
		if def := componentsLine((&Reflector{}).ReflectComponents(roots, nil)); strings.HasPrefix(def, "error: ") {
			engine = def
		}
		walker := componentsLine(r.walkComponents(roots, nil))
		newly := listedSlugs(t, name, config, true)
		flips := listedSlugs(t, name, config, false)
		if engine == walker {
			equal++
			if len(newly)+len(flips) > 0 {
				t.Errorf("listed under %v but equal to the engine:\n %s", slices.Concat(newly, flips), walker)
			}
			return walker
		}
		if len(newly)+len(flips) > 0 {
			listedDiffering++
		}
		// A newly failing line is an input the walker refuses: an error, or a
		// report for a StrictMarshalers slug.
		for _, s := range newly {
			want := "error: "
			if strings.HasPrefix(s, "err-strict-") {
				want = "strict: "
			}
			if !strings.HasPrefix(walker, want) {
				t.Errorf("listed under %s, but the walker gives %s", s, walker)
			}
		}
		if !listed(t, name, config, walker, engine) {
			t.Errorf("walker differs from the engine:\n walker %s\n engine %s", walker, engine)
			return walker
		}
		differing++
		return walker
	}
	for _, c := range corpus.Cases {
		if _, ok := walkerExcluded[c.Name]; ok {
			continue
		}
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
		// The tags the engine writes into a named collection's definition
		// are an error naming the tag and the definition.
		var want string
		if !strings.HasPrefix(c.Name, "Flip_") && slices.Contains(listedSlugs(t, c.Name, config, true), "err-items-named-collection") {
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
	if len(compared) == 0 {
		t.Error("no corpus shape compared")
	}
	t.Logf("%s: %d shapes, %d equal to the engine, %d differing and listed, %d listed and differing",
		config, len(compared), equal, differing, listedDiffering)
}
