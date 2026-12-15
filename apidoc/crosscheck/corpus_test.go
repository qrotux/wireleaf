package crosscheck_test

import (
	"encoding/json"
	"flag"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/internal/corpus"
	"github.com/qrotux/wireleaf/reflector"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// reflectLine is the golden output of one case: the marshalled components of
// a Reflector acknowledging the case's marshalers, or the literal "error".
// Error text never reaches a golden; the tests that pin messages assert them
// exactly.
func reflectLine(t *testing.T, roots, marshalers []reflect.Type) string {
	t.Helper()
	comps, err := (&reflector.Reflector{Marshalers: acknowledged(marshalers)}).ReflectComponents(roots, nil)
	if err != nil {
		return "error"
	}
	b, err := json.Marshal(comps)
	if err != nil {
		t.Fatalf("marshal components: %v", err)
	}
	return string(b)
}

func checkGolden(t *testing.T, path string, got string) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v (run with -update to create it)", path, err)
	}
	want := string(raw)
	if got == want {
		return
	}
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	reported := 0
	for i := 0; i < max(len(g), len(w)) && reported < 5; i++ {
		var gl, wl string
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl == wl {
			continue
		}
		name, _, _ := strings.Cut(gl, "\t")
		if gl == "" {
			name, _, _ = strings.Cut(wl, "\t")
		}
		t.Errorf("%s: line %d, case %q differs\n got: %s\nwant: %s", path, i+1, name, gl, wl)
		reported++
	}
	if reported == 0 {
		t.Errorf("%s differs", path)
	}
}

func TestCorpusGolden(t *testing.T) {
	var b strings.Builder
	for _, c := range corpus.Cases {
		if c.Name == "BadTag" {
			continue
		}
		b.WriteString(c.Name + "\t" + reflectLine(t, caseRoots(c), c.Marshalers) + "\n")
	}
	checkGolden(t, "testdata/corpus.golden", b.String())
}

func TestTagMatrixGolden(t *testing.T) {
	var b strings.Builder
	for _, c := range corpus.TagMatrix {
		b.WriteString(c.Name + "\t" + reflectLine(t, []reflect.Type{c.T}, c.Marshalers()) + "\n")
	}
	checkGolden(t, "testdata/tagmatrix.golden", b.String())
}

// BadTag's tag name is one the two encoding/json implementations read
// differently, so the reflector refuses it rather than describe either.
func TestBadTagName(t *testing.T) {
	c, ok := corpus.Find("BadTag")
	if !ok {
		t.Fatal("BadTag is not in the corpus")
	}
	_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.T}, nil)
	const want = `reflector: BadTag.A: json tag name "it's" is not portable across encoding/json implementations; rename the field's tag`
	if err == nil || err.Error() != want {
		t.Errorf("got  %v\nwant %s", err, want)
	}
}
