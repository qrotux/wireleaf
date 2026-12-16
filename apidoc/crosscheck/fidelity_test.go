package crosscheck_test

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/apidoc/crosscheck"
	"github.com/qrotux/wireleaf/internal/corpus"
	"github.com/qrotux/wireleaf/reflector"
)

const divergencesPath = "testdata/corpus_expected_divergences.txt"

// fidelityExcluded names the cases TestCorpusFidelity does not run: BadTag is
// pinned by TestBadTagName, AppendOnly by TestAppendOnlyFidelity.
var fidelityExcluded = map[string]bool{"BadTag": true, "AppendOnly": true}

// acknowledged is the Reflector.Marshalers entry for a case's list.
func acknowledged(types []reflect.Type) map[reflect.Type]bool {
	out := map[reflect.Type]bool{}
	for _, t := range types {
		out[t] = true
	}
	return out
}

func caseRoots(c corpus.Case) []reflect.Type {
	if c.Roots == nil {
		return []reflect.Type{c.T}
	}
	return c.Roots
}

// compileCase reflects the case's roots with r and compiles the component
// named after T, the name the reflector gives a root's component.
func compileCase(r *reflector.Reflector, c corpus.Case) (*crosscheck.Validator, error) {
	irs, err := r.ReflectComponents(caseRoots(c), nil)
	if err != nil {
		return nil, fmt.Errorf("reflect: %w", err)
	}
	reg := apidoc.NewComponents()
	comps := make(map[string]apidoc.Schema, len(irs))
	for name, n := range irs {
		if err := reg.RegisterReflected(name, n, nil); err != nil {
			return nil, err
		}
		comps[name], _ = reg.Get(name)
	}
	return crosscheck.Compile(comps, c.T.Name())
}

// fidelityFailure returns the first way the reflected schemas disagree with
// what encoding/json writes for c, or "" when they agree.
func fidelityFailure(t *testing.T, c corpus.Case) string {
	t.Helper()
	v, err := compileCase(&reflector.Reflector{Marshalers: acknowledged(c.Marshalers)}, c)
	if err != nil {
		return err.Error()
	}
	for i, s := range c.Samples {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatalf("sample %d: %v", i, err)
		}
		if err := v.Validate(b); err != nil {
			return fmt.Sprintf("sample %d %s rejected: %v", i, b, err)
		}
	}
	for _, n := range c.Never {
		if v.Validate([]byte(n)) == nil {
			return fmt.Sprintf("Never %s accepted", n)
		}
	}
	if len(c.NeverClosed) == 0 {
		return ""
	}
	v, err = compileCase(&reflector.Reflector{CloseObjects: true, Marshalers: acknowledged(c.Marshalers)}, c)
	if err != nil {
		return "CloseObjects: " + err.Error()
	}
	for _, n := range c.NeverClosed {
		if v.Validate([]byte(n)) == nil {
			return fmt.Sprintf("NeverClosed %s accepted by the CloseObjects schema", n)
		}
	}
	return ""
}

// readDivergences parses the shape-to-reason list and rejects an unsorted,
// duplicated, unknown, excluded or reasonless line, so the list stays exact.
func readDivergences(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(divergencesPath)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	var prev string
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, reason, ok := strings.Cut(line, "\t")
		if !ok || strings.TrimSpace(reason) == "" {
			t.Fatalf("%s: %q: want <shape>\\t<reason>", divergencesPath, line)
		}
		if _, known := corpus.Find(name); !known || fidelityExcluded[name] {
			t.Fatalf("%s: %q is not a case TestCorpusFidelity runs", divergencesPath, name)
		}
		if name <= prev {
			t.Fatalf("%s: %q is out of order or repeated", divergencesPath, name)
		}
		prev = name
		out[name] = reason
	}
	return out
}

func readGolden(t *testing.T, path string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for line := range strings.Lines(string(raw)) {
		name, output, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		out[name] = output
	}
	return out
}

// TestCorpusFidelity pins which corpus shapes the reflected schemas describe
// faithfully: every case not on the divergence list must pass, every listed
// case must still fail, so the list can only shrink.
func TestCorpusFidelity(t *testing.T) {
	listed := readDivergences(t)
	golden := readGolden(t, "testdata/corpus.golden")
	for _, c := range corpus.Cases {
		if fidelityExcluded[c.Name] {
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			if _, err := (&reflector.Reflector{Marshalers: acknowledged(c.Marshalers)}).ReflectComponents(caseRoots(c), nil); err != nil {
				if _, isListed := listed[c.Name]; isListed {
					t.Fatalf("reflection fails, so the listed divergence is stale; remove it from %s: %v", divergencesPath, err)
				}
				if golden[c.Name] == "error" {
					t.Skipf("reflection fails as corpus.golden pins: %v", err)
				}
				t.Fatalf("reflect: %v (corpus.golden does not pin an error)", err)
			}
			failure := fidelityFailure(t, c)
			_, isListed := listed[c.Name]
			switch {
			case isListed && failure == "":
				t.Errorf("listed divergence now passes; remove it from %s", divergencesPath)
			case !isListed && failure != "":
				t.Errorf("%s", failure)
			case isListed:
				t.Logf("listed divergence: %s", failure)
			}
		})
	}
}

// appendProbe implements only encoding.TextAppender.
type appendProbe struct{ N int }

func (appendProbe) AppendText(b []byte) ([]byte, error) { return append(b, "p"...), nil }

// TestAppendOnlyFidelity pins AppendOnly on each build: the v2-backed
// encoding/json writes an AppendText-only type as a string, legacy writes its
// fields, and the reflector describes the wire of the build it links.
func TestAppendOnlyFidelity(t *testing.T) {
	b, err := json.Marshal(appendProbe{})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"AppendOnly":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/Appender"}},"required":["v"]},` +
		`"Appender":{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"]}}`
	if strings.HasPrefix(string(b), `"`) {
		want = `{"AppendOnly":{"type":"object","properties":{"v":{"type":"string"}},"required":["v"]}}`
	}
	c, ok := corpus.Find("AppendOnly")
	if !ok {
		t.Fatal("AppendOnly is not in the corpus")
	}
	if got := reflectLine(t, caseRoots(c), c.Marshalers); got != want {
		t.Errorf("components:\n got  %s\n want %s", got, want)
	}
	if failure := fidelityFailure(t, c); failure != "" {
		t.Error(failure)
	}
}
