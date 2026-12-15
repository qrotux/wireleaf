package compat

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"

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
// reflects the reversed roots, and its output is the two results joined by a
// space when they differ; a single root runs once, so it equals "default".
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

func bothOrders(run reflectFunc, roots []reflect.Type) string {
	fwd := output(false)(run(roots))
	if len(roots) < 2 {
		return fwd
	}
	reversed := slices.Clone(roots)
	slices.Reverse(reversed)
	rev := output(false)(run(reversed))
	if rev == fwd {
		return fwd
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
		return string(b)
	}
}

// strictEntries parses the type list of a StrictMarshalers error. Entries are
// split on "), " because a label's own text may hold ", ".
func strictEntries(msg string) ([]string, bool) {
	if !strings.HasPrefix(msg, "reflector: StrictMarshalers: ") {
		return nil, false
	}
	_, list, ok := strings.Cut(msg, "with a Set delta: ")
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
