package compat

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
	"github.com/qrotux/wireleaf/reflector/compat/internal/legacy"
)

// config builds the reflector under test and the reference engine with the
// same options.
type config struct {
	Name string
	New  func() (cur *reflector.Reflector, ref *legacy.Reflector)
}

// configs are the differential's configurations, in the order of corpus.Configs.
var configs = []config{
	{"default", func() (*reflector.Reflector, *legacy.Reflector) {
		return &reflector.Reflector{}, &legacy.Reflector{}
	}},
	{"strict", func() (*reflector.Reflector, *legacy.Reflector) {
		return &reflector.Reflector{StrictMarshalers: true}, &legacy.Reflector{StrictMarshalers: true}
	}},
	{"close", func() (*reflector.Reflector, *legacy.Reflector) {
		return &reflector.Reflector{CloseObjects: true}, &legacy.Reflector{CloseObjects: true}
	}},
	{"nullpolicy", func() (*reflector.Reflector, *legacy.Reflector) {
		return &reflector.Reflector{Nullability: nullPolicy}, &legacy.Reflector{Nullability: nullPolicy}
	}},
	{"order", func() (*reflector.Reflector, *legacy.Reflector) {
		return &reflector.Reflector{}, &legacy.Reflector{}
	}},
}

// nullPolicy departs from apidoc.DefaultNullability on omitempty and omitzero:
// a pointer is always nullable and a slice always required.
func nullPolicy(f reflect.StructField) apidoc.Verdict {
	switch f.Type.Kind() {
	case reflect.Pointer:
		return apidoc.VerdictNull
	case reflect.Slice:
		return apidoc.VerdictPlain
	}
	return apidoc.DefaultNullability(f)
}

type reflectFunc func([]reflect.Type) (map[string]*apidoc.IRNode, error)

// runBoth reflects roots with both engines of c. In "order" each engine also
// reflects the reversed roots (a single root runs once, so it equals
// "default"); see bothOrders for how the two results combine.
func runBoth(c config, roots []reflect.Type) (cur, ref string) {
	r, l := c.New()
	strict := r.StrictMarshalers
	curRun := func(ts []reflect.Type) (map[string]*apidoc.IRNode, error) { return r.ReflectComponents(ts, nil) }
	refRun := func(ts []reflect.Type) (map[string]*apidoc.IRNode, error) { return l.ReflectComponents(ts, nil) }
	if c.Name == "order" {
		return bothOrders(curRun, roots), bothOrders(refRun, roots)
	}
	return output(strict)(curRun(roots)), output(strict)(refRun(roots))
}

// bothOrders is the result shared by both orders, else "error" when either
// order fails, so routing sees a one-sided failure, else the two results
// joined by a space.
func bothOrders(run reflectFunc, roots []reflect.Type) string {
	fwd := output(false)(run(roots))
	if len(roots) < 2 {
		return fwd
	}
	reversed := slices.Clone(roots)
	slices.Reverse(reversed)
	rev := output(false)(run(reversed))
	switch {
	case rev == fwd:
		return fwd
	case fwd == "error" || rev == "error":
		return "error"
	}
	return fwd + " " + rev
}

// output renders a result in the golden format: the marshalled components or
// the literal "error"; with strict, a StrictMarshalers report becomes
// "strict:" and its sorted entries, so the report lists are compared.
func output(strict bool) func(map[string]*apidoc.IRNode, error) string {
	return func(comps map[string]*apidoc.IRNode, err error) string {
		if err != nil {
			if strict {
				if list, ok := strictEntries(err.Error()); ok {
					return "strict:" + strings.Join(list, ";")
				}
			}
			return "error"
		}
		b, err := json.Marshal(comps)
		if err != nil {
			panic("marshal components: " + err.Error())
		}
		return string(renumberStructs(b))
	}
}

var (
	structName = regexp.MustCompile(`^struct[0-9]+$`)
	structRef  = regexp.MustCompile(`"#/components/schemas/(struct[0-9]+)"`)
)

// renumberStructs renames the struct<N> components, and their references, to
// struct1, struct2, … by first appearance, because jsonschema-go numbers an
// unnamed jsonschema.Struct from a process-global counter.
func renumberStructs(b []byte) []byte {
	first := map[string]int{}
	dec := json.NewDecoder(bytes.NewReader(b))
	if _, err := dec.Token(); err != nil {
		panic("read components: " + err.Error())
	}
	comps := map[string]json.RawMessage{}
	for dec.More() {
		at := int(dec.InputOffset())
		tok, err := dec.Token()
		if err != nil {
			panic("read components: " + err.Error())
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			panic("read components: " + err.Error())
		}
		name := tok.(string)
		comps[name] = raw
		if structName.MatchString(name) {
			first[name] = at
		}
	}
	if len(first) == 0 {
		return b
	}
	for _, m := range structRef.FindAllSubmatchIndex(b, -1) {
		name := string(b[m[2]:m[3]])
		if at, ok := first[name]; ok && m[0] < at {
			first[name] = m[0]
		}
	}
	names := slices.SortedFunc(maps.Keys(first), func(x, y string) int { return first[x] - first[y] })
	rename := make(map[string]string, len(names))
	for i, n := range names {
		rename[n] = "struct" + strconv.Itoa(i+1)
	}
	out := make(map[string]json.RawMessage, len(comps))
	for name, raw := range comps {
		raw = structRef.ReplaceAllFunc(raw, func(ref []byte) []byte {
			n := structRef.FindSubmatch(ref)[1]
			if to, ok := rename[string(n)]; ok {
				return []byte(`"#/components/schemas/` + to + `"`)
			}
			return ref
		})
		if to, ok := rename[name]; ok {
			name = to
		}
		out[name] = raw
	}
	b, err := json.Marshal(out)
	if err != nil {
		panic("marshal components: " + err.Error())
	}
	return b
}

// strictEntries parses the type list of a StrictMarshalers error, after the
// reference engine's advice or the current one's, which also names
// Reflector.Substitutes. Entries are split on "), " because a label's own text
// may hold ", ".
func strictEntries(msg string) ([]string, bool) {
	if !strings.HasPrefix(msg, "reflector: StrictMarshalers: ") {
		return nil, false
	}
	_, list, ok := strings.Cut(msg, "with a Set delta: ")
	if !ok {
		_, list, ok = strings.Cut(msg, "with a Set delta, or describe it in Reflector.Substitutes: ")
	}
	if !ok {
		return nil, false
	}
	entries := strings.Split(list, "), ")
	for i := range entries[:len(entries)-1] {
		entries[i] += ")"
	}
	slices.Sort(entries)
	return entries, true
}

// TestStrictEntries pins that the reference engine's wording and the current
// one's give the same sorted list, so the differential compares the lists.
func TestStrictEntries(t *testing.T) {
	const head = "reflector: StrictMarshalers: 2 type(s) write their own JSON but are reflected from their Go fields, which may not match the bytes they write; acknowledge each in Reflector.Marshalers and describe the difference with a Set delta"
	const list = "pkg.B (json.Marshaler), pkg.A (pointer-receiver codec: written as its fields when marshalled through a value)"
	want := []string{"pkg.A (pointer-receiver codec: written as its fields when marshalled through a value)", "pkg.B (json.Marshaler)"}
	for _, msg := range []string{head + ": " + list, head + ", or describe it in Reflector.Substitutes: " + list} {
		got, ok := strictEntries(msg)
		if !ok || !slices.Equal(got, want) {
			t.Errorf("%s:\n got %q, %v\nwant %q, true", msg, got, ok, want)
		}
	}
	if _, ok := strictEntries("reflector: StrictMarshalers: something else"); ok {
		t.Error("a message without the advice parsed")
	}
}

// TestBothOrders pins how bothOrders combines the two orders: a failure in
// either is "error", so routing sees it, and equal results print once.
func TestBothOrders(t *testing.T) {
	a, b := reflect.TypeFor[int](), reflect.TypeFor[string]()
	one := map[string]*apidoc.IRNode{"A": {}}
	two := map[string]*apidoc.IRNode{"B": {}}
	fail := errors.New("fail")
	type result struct {
		comps map[string]*apidoc.IRNode
		err   error
	}
	for _, tc := range []struct {
		name     string
		fwd, rev result
		want     string
	}{
		{"forward fails", result{nil, fail}, result{one, nil}, "error"},
		{"reverse fails", result{one, nil}, result{nil, fail}, "error"},
		{"both fail", result{nil, fail}, result{nil, fail}, "error"},
		{"equal", result{one, nil}, result{one, nil}, `{"A":{}}`},
		{"different", result{one, nil}, result{two, nil}, `{"A":{}} {"B":{}}`},
	} {
		run := func(ts []reflect.Type) (map[string]*apidoc.IRNode, error) {
			if ts[0] == a {
				return tc.fwd.comps, tc.fwd.err
			}
			return tc.rev.comps, tc.rev.err
		}
		if got := bothOrders(run, []reflect.Type{a, b}); got != tc.want {
			t.Errorf("%s: bothOrders = %q, want %q", tc.name, got, tc.want)
		}
	}
	single := func([]reflect.Type) (map[string]*apidoc.IRNode, error) { return one, nil }
	if got := bothOrders(single, []reflect.Type{a}); got != `{"A":{}}` {
		t.Errorf("single root: bothOrders = %q", got)
	}
}
