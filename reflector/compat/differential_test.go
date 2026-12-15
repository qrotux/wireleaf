package compat

import (
	"flag"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/internal/corpus"
)

var update = flag.Bool("update", false, "rewrite the differential files")

// diffLine is one (shape, config) whose outputs differ between the engines.
type diffLine struct {
	Shape, Config, Ref, Cur string
	NewlyFailing            bool
}

func (d diffLine) String() string {
	return d.Shape + "\t" + d.Config + "\t" + d.Ref + "\t" + d.Cur
}

// diffShape runs roots through both engines in every configuration and
// routes each difference.
func diffShape(name string, roots []reflect.Type) []diffLine {
	var lines []diffLine
	for _, c := range configs {
		cur, ref := runBoth(c, roots)
		if d, ok := routeDiff(name, c, roots, cur, ref); ok {
			lines = append(lines, d)
		}
	}
	return lines
}

// routeDiff routes the outputs of roots in c: newly failing when the
// reflector errs where the reference does not, or reports where the reference
// writes JSON; a flip otherwise. ok is false when the outputs agree or both
// engines fail.
func routeDiff(name string, c config, roots []reflect.Type, cur, ref string) (diffLine, bool) {
	if cur == ref {
		return diffLine{}, false
	}
	refErr := ref == "error"
	// The reference reports before it converts and validates, so a report
	// can hide an error its default run shows.
	if strings.HasPrefix(ref, "strict:") {
		_, d := runBoth(configs[0], roots)
		refErr = d == "error"
	}
	if refErr && cur == "error" {
		return diffLine{}, false
	}
	newly := cur == "error" && !refErr ||
		strings.HasPrefix(cur, "strict:") && !refErr && !strings.HasPrefix(ref, "strict:")
	return diffLine{name, c.Name, ref, cur, newly}, true
}

func TestCorpusDifferential(t *testing.T) {
	names := make([]string, len(configs))
	for i, c := range configs {
		names[i] = c.Name
	}
	if !slices.Equal(names, corpus.Configs) {
		t.Fatalf("configs %v, want corpus.Configs %v", names, corpus.Configs)
	}

	if len(corpus.Cases) == 0 || len(corpus.TagMatrix) == 0 || len(compatCases) == 0 {
		t.Fatalf("empty shape list: %d corpus cases, %d tag cases, %d compat cases", len(corpus.Cases), len(corpus.TagMatrix), len(compatCases))
	}
	if _, ok := corpus.Find("BadTag"); !ok {
		t.Fatal("BadTag is not in the corpus")
	}

	var flips, newly []string
	add := func(lines []diffLine) {
		for _, d := range lines {
			if d.NewlyFailing {
				newly = append(newly, d.String())
			} else {
				flips = append(flips, d.String())
			}
		}
	}
	for _, c := range slices.Concat(corpus.Cases, compatCases) {
		if c.Name == "BadTag" {
			continue
		}
		roots := c.Roots
		if roots == nil {
			roots = []reflect.Type{c.T}
		}
		add(diffShape(c.Name, roots))
	}
	for _, c := range corpus.TagMatrix {
		add(diffShape(c.Name, []reflect.Type{c.T}))
	}
	checkLines(t, "testdata/flips.txt", flips)
	checkLines(t, "testdata/newly-failing.txt", newly)
}

func TestRenumberStructs(t *testing.T) {
	in := `{"A":{"properties":{"x":{"$ref":"#/components/schemas/struct7"},"y":{"$ref":"#/components/schemas/struct3"}}},"Struct1":{"$ref":"#/components/schemas/structure1"},"struct3":{"type":"object"},"struct7":{"type":"object"},"structure1":{"type":"string"}}`
	want := `{"A":{"properties":{"x":{"$ref":"#/components/schemas/struct1"},"y":{"$ref":"#/components/schemas/struct2"}}},"Struct1":{"$ref":"#/components/schemas/structure1"},"struct1":{"type":"object"},"struct2":{"type":"object"},"structure1":{"type":"string"}}`
	if got := string(renumberStructs([]byte(in))); got != want {
		t.Errorf("renumberStructs:\n got  %s\n want %s", got, want)
	}
	plain := `{"Struct1":{"type":"object"},"structure1":{"type":"string"}}`
	if got := string(renumberStructs([]byte(plain))); got != plain {
		t.Errorf("renumberStructs changed %s to %s", plain, got)
	}
}

// TestCompatCaseNames pins that every manifest shape the corpus does not hold
// is a compat case. Shapes that keep the reference's bytes have no line, so
// the check is one-way.
func TestCompatCaseNames(t *testing.T) {
	known := map[string]bool{}
	for _, c := range corpus.Cases {
		known[c.Name] = true
	}
	for _, c := range corpus.TagMatrix {
		known[c.Name] = true
	}
	compat := map[string]bool{}
	for _, c := range compatCases {
		if known[c.Name] || compat[c.Name] {
			t.Errorf("compat case %s repeats a shape name", c.Name)
		}
		compat[c.Name] = true
	}
	for _, name := range []string{"flips-expected", "newly-failing-expected"} {
		lines, err := corpus.Manifest(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range lines {
			if !known[l.Shape] && !compat[l.Shape] {
				t.Errorf("%s lists %s, which is neither a corpus nor a compat case", name, l.Shape)
			}
		}
	}
}

func checkLines(t *testing.T, path string, lines []string) {
	t.Helper()
	slices.Sort(lines)
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	got := b.String()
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
	if got == string(raw) {
		return
	}
	want := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	for _, l := range lines {
		if !slices.Contains(want, l) {
			t.Errorf("%s: unexpected line\n%s", path, l)
		}
	}
	for _, l := range want {
		if l != "" && !slices.Contains(lines, l) {
			t.Errorf("%s: missing line\n%s", path, l)
		}
	}
	t.Errorf("%s differs from the run", path)
}
