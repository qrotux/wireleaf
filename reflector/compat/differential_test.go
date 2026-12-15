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
// routes each difference: newly failing when the reflector errs where the
// reference does not, or reports where the reference writes JSON; a flip
// otherwise.
func diffShape(name string, roots []reflect.Type) []diffLine {
	var lines []diffLine
	for _, c := range configs {
		cur, ref := runBoth(c, roots)
		if cur == ref {
			continue
		}
		refErr := ref == "error"
		// The reference reports before it converts and validates, so a report
		// can hide an error its default run shows.
		if strings.HasPrefix(ref, "strict:") {
			_, d := runBoth(configs[0], roots)
			refErr = d == "error"
		}
		if refErr && cur == "error" {
			continue
		}
		newly := cur == "error" && !refErr ||
			strings.HasPrefix(cur, "strict:") && !refErr && !strings.HasPrefix(ref, "strict:")
		lines = append(lines, diffLine{name, c.Name, ref, cur, newly})
	}
	return lines
}

func TestCorpusDifferential(t *testing.T) {
	names := make([]string, len(configs))
	for i, c := range configs {
		names[i] = c.Name
	}
	if !slices.Equal(names, corpus.Configs) {
		t.Fatalf("configs %v, want corpus.Configs %v", names, corpus.Configs)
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
	for _, c := range corpus.Cases {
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
