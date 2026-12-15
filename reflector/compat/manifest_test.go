package compat

import (
	"bytes"
	"encoding"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/internal/corpus"
)

// The gate tests read the differential files TestCorpusDifferential writes and
// judge them against the hand-written manifests. Each flip class is checked
// from its documented reference and reflector forms, from the Go types of the
// shape, from encoding/json's output for them, or from the reference engine;
// never from the reflector's own output.

func TestFlipsMatchManifest(t *testing.T) {
	matchManifest(t, "testdata/flips.txt", "flips-expected")
}

func TestNewlyFailingMatchManifest(t *testing.T) {
	matchManifest(t, "testdata/newly-failing.txt", "newly-failing-expected")
}

func TestFlipClasses(t *testing.T) {
	if got, want := slices.Sorted(maps.Keys(classChecks)), slices.Sorted(slices.Values(corpus.FlipSlugs)); !slices.Equal(got, want) {
		t.Fatalf("checks %v, want one per flip slug %v", got, want)
	}
	slugs := manifestPairs(t, "flips-expected")
	run := readRun(t, "testdata/flips.txt")
	byKey := map[[2]string]diffLine{}
	for _, d := range run {
		byKey[[2]string{d.Shape, d.Config}] = d
	}
	// lineOf adds to a strict line the default reference output and classes,
	// against which the reflector's JSON there is judged.
	lineOf := func(d diffLine, roots []reflect.Type) gateLine {
		l := gateLine{Shape: d.Shape, Config: d.Config, Roots: roots, Ref: d.Ref, Cur: d.Cur, Slugs: slugs[[2]string{d.Shape, d.Config}]}
		if d.Config == "strict" {
			if def, ok := byKey[[2]string{d.Shape, "default"}]; ok {
				l.DefaultRef, l.DefaultSlugs = def.Ref, slugs[[2]string{d.Shape, "default"}]
			} else {
				_, l.DefaultRef = runBoth(configs[0], roots)
			}
		}
		return l
	}
	counts := map[string]map[string]int{}
	for _, d := range run {
		s, ok := slugs[[2]string{d.Shape, d.Config}]
		if !ok {
			continue // TestFlipsMatchManifest reports it
		}
		roots, ok := shapeRoots(d.Shape)
		if !ok {
			t.Errorf("%s is neither a corpus, a tag-matrix nor a compat case", d.Shape)
			continue
		}
		if err := judgeFlip(lineOf(d, roots)); err != nil {
			t.Errorf("%s\t%s\t%s:\n%v\n ref %s\n cur %s", d.Shape, d.Config, strings.Join(s, ","), err, d.Ref, d.Cur)
		}
		for _, slug := range s {
			if counts[slug] == nil {
				counts[slug] = map[string]int{}
			}
			counts[slug][d.Config]++
		}
	}
	for _, slug := range corpus.FlipSlugs {
		t.Logf("%s: %v", slug, counts[slug])
	}

	t.Run("rejects", func(t *testing.T) {
		covered := map[string]bool{}
		for _, m := range classMutations {
			covered[m.slug] = true
			l := gateLine{Shape: m.shape, Config: m.config, Roots: m.roots, Ref: m.ref, Cur: m.cur, Slugs: []string{m.slug}}
			if m.ref == "" {
				d, ok := byKey[[2]string{m.shape, m.config}]
				if !ok {
					t.Fatalf("%s: no flips line %s %s", m.slug, m.shape, m.config)
				}
				roots, _ := shapeRoots(m.shape)
				l = lineOf(d, roots)
			}
			if err := judgeFlip(l); err != nil {
				t.Errorf("%s: the unmutated line fails: %v", m.slug, err)
			}
			mut := l
			for _, e := range append([][2]string{{m.from, m.to}}, m.more...) {
				if !strings.Contains(mut.Cur, e[0]) {
					t.Fatalf("%s: %q is not in %s", m.slug, e[0], mut.Cur)
				}
				mut.Cur = strings.ReplaceAll(mut.Cur, e[0], e[1])
			}
			g, err := newGate(mut)
			if err != nil {
				t.Fatalf("%s: %v", m.slug, err)
			}
			if err := classChecks[m.slug](g); err == nil {
				t.Errorf("%s accepts %s %s with %q for %q", m.slug, l.Shape, l.Config, m.to, m.from)
			} else {
				t.Logf("%s rejects %s %s with %q for %q: %v", m.slug, l.Shape, l.Config, m.to, m.from, err)
			}
			if judgeFlip(mut) == nil {
				t.Errorf("the gate accepts %s %s with %q for %q", l.Shape, l.Config, m.to, m.from)
			}
		}
		for _, s := range corpus.FlipSlugs {
			if !covered[s] {
				t.Errorf("no mutation for %s", s)
			}
		}
	})
}

// classMutations each break one class's difference. A mutation without ref
// edits the reflector's side of a flips line, from for to and then each of
// more; one with ref is a made-up line of a class no corpus shape exercises.
var classMutations = []struct {
	slug, shape, config string
	roots               []reflect.Type
	ref, cur            string
	from, to            string
	more                [][2]string
}{
	{slug: "text-marshaler-string", shape: "PTField", config: "default", from: `"f":{"type":"string"}`, to: `"f":{"type":"integer"}`},
	{slug: "map-value-mixed-receiver", shape: "MixedMapValue", config: "default", from: `"additionalProperties":{"type":"string"}`, to: `"additionalProperties":{"type":"string","title":"x"}`},
	{slug: "map-value-pointer-only", shape: "PTMapValue", config: "default", from: `{"N":{"type":"integer"}},"required":["N"]`, to: `{"n":{"type":"integer"}},"required":["n"]`},
	{slug: "json-number", shape: "Num", config: "default", from: `"number"`, to: `"integer"`},
	{slug: "string-option", shape: "StringEnum", config: "default", from: `"enum":["1","2"]`, to: `"enum":[1,2]`},
	{slug: "map-value-pointer-only", shape: "Flip_mapvalue_none_BigIntMap", config: "default", from: `"additionalProperties":{"type":"object"}`, to: `"additionalProperties":{"type":"object","required":["zz"],"additionalProperties":{"type":"boolean"}}`},
	{
		slug: "map-value-pointer-only", shape: "Flip_mapvalue_none_BigIntMap", config: "default",
		from: `"additionalProperties":{"type":"object"}`, to: `"additionalProperties":{"type":"object","additionalProperties":{"$ref":"#/components/schemas/Bogus"}}`,
		more: [][2]string{{`{"Flip_mapvalue_none_BigIntMap":`, `{"Bogus":{"type":"string"},"Flip_mapvalue_none_BigIntMap":`}},
	},
	{slug: "shadowing-field", shape: "DomFirst", config: "default", from: `"x":{"type":"integer"}`, to: `"x":{"type":"boolean"}`},
	{slug: "shadowing-field", shape: "DomFirst", config: "default", from: `"x":{"type":"integer"}`, to: `"x":{"type":"number"}`},
	{slug: "exposer-behind-pointers", shape: "hk-X2", config: "default", from: `"format":"xe"`, to: `"format":"xx"`},
	{slug: "hooks-behind-pointers", shape: "hk-D2", config: "default", from: `"described"`, to: `"other"`},
	{
		slug: "shared-exposer-value", shape: "SharedElem", config: "default", roots: []reflect.Type{reflect.TypeFor[HkX2]()},
		ref:  `{"HkX2":{"type":"object","properties":{"v":{"type":"array","items":{"type":"string"}}},"required":["v"]}}`,
		cur:  `{"HkX2":{"type":"object","properties":{"v":{"type":"array","items":{"type":["string","null"]}}},"required":["v"]}}`,
		from: `["string","null"]`, to: `["integer","null"]`,
	},
	{slug: "tagged-unexported-embed", shape: "Tg", config: "default", from: `"in"`, to: `"inn"`},
	{slug: "tagged-unexported-embed", shape: "Tg", config: "default", from: `"x":{"type":"integer"}`, to: `"x":{"type":"boolean"}`},
	{slug: "tagged-unexported-embed", shape: "Tg", config: "default", from: `"required":["x"]`, to: `"required":[]`},
	{
		slug: "tagged-unexported-embed", shape: "Tg", config: "default",
		from: `"x":{"type":"integer"}`, to: `"x":{"$ref":"#/components/schemas/Bogus"}`,
		more: [][2]string{{`{"Tg":`, `{"Bogus":{"type":"integer"},"Tg":`}},
	},
	{slug: "byte-slice-base64", shape: "NamedBytes", config: "default", from: `"format":"base64"`, to: `"format":"byte"`},
	{slug: "generic-name", shape: "GenericHolder", config: "default", from: `PageLeaf`, to: `Page_Leaf`},
	{
		slug: "trivial-root-component", shape: "PortRoot", config: "default", roots: []reflect.Type{reflect.TypeFor[corpus.Port]()},
		ref:  `{}`,
		cur:  `{"Port":{"type":"integer","minimum":0}}`,
		from: `"Port"`, to: `"Prt"`,
	},
	{slug: "pointer-unsigned-inline", shape: "PtrPort", config: "default", from: `"v":{"type":"integer","minimum":0}`, to: `"v":{"type":"integer","minimum":1}`},
	{slug: "strict-report", shape: "PTField", config: "strict", from: `(pointer-receiver codec: written as its fields when marshalled through a value)`, to: `(json.Marshaler)`},
	{slug: "strict-report", shape: "hk-X2", config: "strict", from: `"XE":{"type":"string","format":"xe"}`, to: `"XE":{"type":"boolean"}`},
	{slug: "strict-report", shape: "Lv", config: "strict", from: `"l":{"type":"string"}`, to: `"l":{"type":"integer"}`},
	{slug: "template-cycle", shape: "TemplateCycle", config: "default", from: `"oneOf":[{"type":"object","properties":{"next":{"anyOf":[{"$ref":"#/components/schemas/TCNode"},{"type":"null"}]}`, to: `"oneOf":[{"type":"object","properties":{"next":{"type":"null"}`},
	{slug: "map-value-cycle", shape: "FmtNode", config: "default", from: `"kids":{"type":"object","additionalProperties":{"$ref":"#/components/schemas/FmtNode"}}},"required":["kids"]}}`, to: `"kids":{"type":"object","additionalProperties":{"type":"string"}}},"required":["kids"]}}`},
	{slug: "value-reach-differs", shape: "TemplateIface", config: "default", from: `"payload":{}`, to: `"payload":{"type":"string"}`},
	{
		slug: "templates-disagree", shape: "Arms", config: "default",
		ref:  `{"Arms":{"oneOf":[{"$ref":"#/components/schemas/C"},{"$ref":"#/components/schemas/C"}]},"C":{"type":"string","format":"one"}}`,
		cur:  `{"Arms":{"oneOf":[{"type":"string","format":"one"},{"type":"string","format":"two"}]}}`,
		from: `"two"`, to: `"one"`,
	},
	{slug: "nested-element-field-tags", shape: "NestedElemTag", config: "default", from: `"maxLength":3`, to: `"maxLength":4`},
	{slug: "nested-element-field-tags", shape: "NestedElemTag", config: "default", from: `"additionalProperties":{"type":"integer","minimum":1}`, to: `"additionalProperties":{"type":"integer"}`},
	{slug: "anonymous-element-annotation", shape: "AnonElemAnno", config: "default", from: `"description":"d"`, to: `"description":"e"`},
	{slug: "marshaler-enum-type", shape: "EnumColorField", config: "default", from: `{"type":"string","enum":["red","green"]}`, to: `{"type":"boolean","enum":["red","green"]}`},
}

// manifestPairs expands the manifest name over "*" to (shape, config) keys.
func manifestPairs(t *testing.T, name string) map[[2]string][]string {
	t.Helper()
	lines, err := corpus.Manifest(name)
	if err != nil {
		t.Fatal(err)
	}
	out := map[[2]string][]string{}
	for _, l := range lines {
		cs := []string{l.Config}
		if l.Config == "*" {
			cs = corpus.Configs
		}
		for _, c := range cs {
			out[[2]string{l.Shape, c}] = l.Slugs
		}
	}
	return out
}

// readRun parses a file TestCorpusDifferential writes.
func readRun(t *testing.T, path string) []diffLine {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []diffLine
	for i, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			t.Fatalf("%s:%d: want <shape>\\t<config>\\t<ref>\\t<cur>", path, i+1)
		}
		out = append(out, diffLine{Shape: f[0], Config: f[1], Ref: f[2], Cur: f[3]})
	}
	return out
}

func matchManifest(t *testing.T, path, manifest string) {
	want := manifestPairs(t, manifest)
	got := map[[2]string]bool{}
	for _, d := range readRun(t, path) {
		k := [2]string{d.Shape, d.Config}
		if got[k] {
			t.Errorf("%s lists %s %s twice", path, d.Shape, d.Config)
		}
		got[k] = true
		if _, ok := want[k]; !ok {
			t.Errorf("%s %s differs from the reference, and %s does not list it:\n ref %s\n cur %s", d.Shape, d.Config, manifest, d.Ref, d.Cur)
		}
	}
	missing := map[string]bool{}
	for _, k := range slices.SortedFunc(maps.Keys(want), func(a, b [2]string) int { return strings.Compare(a[0]+"\t"+a[1], b[0]+"\t"+b[1]) }) {
		if !got[k] {
			t.Errorf("%s lists %s %s, which matches the reference in the run", manifest, k[0], k[1])
		}
		if _, ok := shapeRoots(k[0]); !ok && !missing[k[0]] {
			missing[k[0]] = true
			t.Errorf("%s lists %s, which is neither a corpus, a tag-matrix nor a compat case", manifest, k[0])
		}
	}
}

func shapeRoots(name string) ([]reflect.Type, bool) {
	for _, c := range slices.Concat(corpus.Cases, compatCases) {
		if c.Name == name {
			if c.Roots != nil {
				return c.Roots, true
			}
			return []reflect.Type{c.T}, true
		}
	}
	for _, c := range corpus.TagMatrix {
		if c.Name == name {
			return []reflect.Type{c.T}, true
		}
	}
	return nil, false
}

// gateLine is one flips line with the roots of its shape and its classes. A
// strict line also carries the reference's default output and, when that
// line is a flip, its classes.
type gateLine struct {
	Shape, Config string
	Roots         []reflect.Type
	Ref, Cur      string
	Slugs         []string
	DefaultRef    string
	DefaultSlugs  []string
}

// gate holds a line's parsed components and the paths its class checks
// account for.
type gate struct {
	line     gateLine
	cfg      config
	ref, cur map[string]any
	named    map[string]reflect.Type
	claims   [][]string
}

func newGate(l gateLine) (*gate, error) {
	g := &gate{line: l, named: namedTypes(l.Roots)}
	i := slices.IndexFunc(configs, func(c config) bool { return c.Name == l.Config })
	if i < 0 {
		return nil, fmt.Errorf("no configuration %q", l.Config)
	}
	g.cfg = configs[i]
	if strings.HasPrefix(l.Ref, "strict:") || strings.HasPrefix(l.Cur, "strict:") {
		return g, nil
	}
	if l.Ref == "error" || l.Cur == "error" {
		return nil, errors.New("no flip class judges a failing side")
	}
	if err := json.Unmarshal([]byte(l.Ref), &g.ref); err != nil {
		return nil, fmt.Errorf("reference output: %w", err)
	}
	if err := json.Unmarshal([]byte(l.Cur), &g.cur); err != nil {
		return nil, fmt.Errorf("reflector output: %w", err)
	}
	return g, nil
}

// judgeFlip runs the checks of the line's classes; on a JSON line their claims
// together must cover every path at which the two outputs differ.
func judgeFlip(l gateLine) error {
	g, err := newGate(l)
	if err != nil {
		return err
	}
	strict := g.ref == nil
	if strict != slices.Contains(l.Slugs, "strict-report") || strict && len(l.Slugs) != 1 {
		return errors.New("strict-report must be the only class of a line with a StrictMarshalers report, and the class of no other line")
	}
	var errs []error
	for _, s := range l.Slugs {
		check, ok := classChecks[s]
		if !ok {
			errs = append(errs, fmt.Errorf("%s: no check", s))
			continue
		}
		if err := check(g); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", s, err))
		}
	}
	if !strict {
		if un := g.unaccounted(); len(un) > 0 {
			errs = append(errs, fmt.Errorf("no class of %v accounts for %s", l.Slugs, strings.Join(un, ", ")))
		}
	}
	return errors.Join(errs...)
}

func (g *gate) claim(p ...string) { g.claims = append(g.claims, slices.Clone(p)) }

func (g *gate) claimed(p []string) bool {
	for _, c := range g.claims {
		if len(c) <= len(p) && slices.Equal(c, p[:len(c)]) {
			return true
		}
	}
	return false
}

// unaccounted lists the differing paths no claim covers. A component on one
// side only is covered when every reference to it on that side is.
func (g *gate) unaccounted() []string {
	for changed := true; changed; {
		changed = false
		for _, side := range [][2]map[string]any{{g.ref, g.cur}, {g.cur, g.ref}} {
			for _, name := range slices.Sorted(maps.Keys(side[0])) {
				if _, both := side[1][name]; both || g.claimed([]string{name}) {
					continue
				}
				refs := 0
				all := true
				walkNodes(side[0], nil, func(p []string, n map[string]any) {
					if r, ok := refName(n); ok && r == name && p[0] != name {
						refs++
						all = all && g.claimed(p)
					}
				})
				if refs > 0 && all {
					g.claim(name)
					changed = true
				}
			}
		}
	}
	var diffs [][]string
	diffPaths(any(g.ref), any(g.cur), nil, &diffs)
	var out []string
	for _, p := range diffs {
		if !g.claimed(p) {
			out = append(out, "/"+strings.Join(p, "/"))
		}
	}
	return out
}

func diffPaths(r, c any, p []string, out *[][]string) {
	rm, rok := r.(map[string]any)
	cm, cok := c.(map[string]any)
	if rok && cok {
		keys := maps.Clone(rm)
		maps.Copy(keys, cm)
		for _, k := range slices.Sorted(maps.Keys(keys)) {
			rv, rin := rm[k]
			cv, cin := cm[k]
			if rin && cin {
				diffPaths(rv, cv, append(slices.Clip(p), k), out)
			} else {
				*out = append(*out, append(slices.Clip(p), k))
			}
		}
		return
	}
	ra, rok := r.([]any)
	ca, cok := c.([]any)
	if rok && cok && len(ra) == len(ca) {
		for i := range ra {
			diffPaths(ra[i], ca[i], append(slices.Clip(p), strconv.Itoa(i)), out)
		}
		return
	}
	if !reflect.DeepEqual(r, c) {
		*out = append(*out, p)
	}
}

// nodePair is a schema object present at the same path on both sides, with
// different contents.
type nodePair struct {
	p    []string
	r, c map[string]any
}

func (g *gate) pairs() []nodePair {
	var out []nodePair
	var rec func(p []string, r, c any)
	rec = func(p []string, r, c any) {
		if reflect.DeepEqual(r, c) {
			return
		}
		if rm, ok := r.(map[string]any); ok {
			cm, ok := c.(map[string]any)
			if !ok {
				return
			}
			if len(p) > 0 && lastRole(p) != "properties" {
				out = append(out, nodePair{p, rm, cm})
			}
			for _, k := range slices.Sorted(maps.Keys(rm)) {
				if cv, ok := cm[k]; ok {
					rec(append(slices.Clip(p), k), rm[k], cv)
				}
			}
			return
		}
		ra, rok := r.([]any)
		ca, cok := c.([]any)
		if rok && cok && len(ra) == len(ca) {
			for i := range ra {
				rec(append(slices.Clip(p), strconv.Itoa(i)), ra[i], ca[i])
			}
		}
	}
	rec(nil, any(g.ref), any(g.cur))
	return out
}

func walkNodes(v any, p []string, fn func(p []string, n map[string]any)) {
	switch x := v.(type) {
	case map[string]any:
		if len(p) > 0 {
			fn(p, x)
		}
		for _, k := range slices.Sorted(maps.Keys(x)) {
			walkNodes(x[k], append(slices.Clip(p), k), fn)
		}
	case []any:
		for i, e := range x {
			walkNodes(e, append(slices.Clip(p), strconv.Itoa(i)), fn)
		}
	}
}

func nodeAt(v any, p []string) map[string]any {
	for _, s := range p {
		switch x := v.(type) {
		case map[string]any:
			v = x[s]
		case []any:
			i, err := strconv.Atoi(s)
			if err != nil || i < 0 || i >= len(x) {
				return nil
			}
			v = x[i]
		default:
			return nil
		}
	}
	m, _ := v.(map[string]any)
	return m
}

// lastRole names what the path's last step reaches: "property", "items",
// "additionalProperties", "properties" for a property map, or the raw key.
func lastRole(p []string) string {
	role := ""
	for i := 1; i < len(p); i++ {
		if p[i] == "properties" && i+1 < len(p) {
			role = "property"
			i++
			continue
		}
		role = p[i]
	}
	return role
}

const schemaPrefix = "#/components/schemas/"

func refName(n map[string]any) (string, bool) {
	s, ok := n["$ref"].(string)
	if !ok || !strings.HasPrefix(s, schemaPrefix) {
		return "", false
	}
	return strings.TrimPrefix(s, schemaPrefix), true
}

func containsRef(v any, name string) bool {
	found := false
	walkNodes(v, []string{"."}, func(_ []string, n map[string]any) {
		if r, ok := refName(n); ok && r == name {
			found = true
		}
	})
	return found
}

// schemaType reads a type keyword: one type, or one type and "null".
func schemaType(n map[string]any) (typ string, nullable, ok bool) {
	switch t := n["type"].(type) {
	case string:
		return t, false, true
	case []any:
		if len(t) == 2 && t[1] == "null" {
			s, ok := t[0].(string)
			return s, true, ok
		}
	}
	return "", false, false
}

func typed(t string, nullable bool) map[string]any {
	if nullable {
		return map[string]any{"type": []any{t, "null"}}
	}
	return map[string]any{"type": t}
}

// base resolves n to the schema it describes: the component of a $ref, also
// as the first arm of a nullable anyOf, or n without a null in its type.
// siblings are the keys beside a $ref.
func base(doc, n map[string]any, p []string) (b map[string]any, nullable bool, bp []string, siblings map[string]any) {
	if arms, ok := n["anyOf"].([]any); ok && len(n) == 1 && len(arms) == 2 && reflect.DeepEqual(arms[1], map[string]any{"type": "null"}) {
		if a0, ok := arms[0].(map[string]any); ok && len(a0) == 1 {
			if name, ok := refName(a0); ok {
				return nodeAt(doc, []string{name}), true, []string{name}, map[string]any{}
			}
		}
	}
	if name, ok := refName(n); ok {
		sib := maps.Clone(n)
		delete(sib, "$ref")
		return nodeAt(doc, []string{name}), false, []string{name}, sib
	}
	if t, null, ok := schemaType(n); ok && null {
		b := maps.Clone(n)
		b["type"] = t
		return b, true, p, map[string]any{}
	}
	return n, false, p, map[string]any{}
}

var structuralKeys = []string{"type", "$ref", "properties", "required", "additionalProperties", "items"}

func nonstructural(n map[string]any) map[string]any {
	out := maps.Clone(n)
	for _, k := range structuralKeys {
		delete(out, k)
	}
	return out
}

func structural(n map[string]any) map[string]any {
	out := maps.Clone(n)
	maps.DeleteFunc(out, func(k string, _ any) bool { return !slices.Contains(structuralKeys, k) })
	return out
}

func merge(ms ...map[string]any) map[string]any {
	out := map[string]any{}
	for _, m := range ms {
		maps.Copy(out, m)
	}
	return out
}

// extraKeys lists the keys c adds to r, or nil when c drops or changes one of r's.
func extraKeys(r, c map[string]any) []string {
	for k, v := range r {
		if !reflect.DeepEqual(c[k], v) {
			return nil
		}
	}
	var out []string
	for k := range c {
		if _, ok := r[k]; !ok {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

func keysOf(v any) []string {
	m, _ := v.(map[string]any)
	return slices.Sorted(maps.Keys(m))
}

func errNoFit(want string) error {
	return fmt.Errorf("no difference fits: the reflector should give %s", want)
}

// Go types.

var (
	jsonMarshalerT   = reflect.TypeFor[json.Marshaler]()
	jsonUnmarshalerT = reflect.TypeFor[json.Unmarshaler]()
	textMarshalerT   = reflect.TypeFor[encoding.TextMarshaler]()
	textUnmarshalerT = reflect.TypeFor[encoding.TextUnmarshaler]()
)

// methods are a type's codec methods: write methods by receiver, read
// methods on either.
type methods struct{ mjV, mjP, mtV, mtP, ut, uj bool }

func methodsOf(t reflect.Type) methods {
	pt := reflect.PointerTo(t)
	m := methods{mjV: t.Implements(jsonMarshalerT), mtV: t.Implements(textMarshalerT)}
	m.mjP = !m.mjV && pt.Implements(jsonMarshalerT)
	m.mtP = !m.mtV && pt.Implements(textMarshalerT)
	m.ut = pt.Implements(textUnmarshalerT)
	m.uj = pt.Implements(jsonUnmarshalerT)
	return m
}

// pointerWritesOnly reports write methods that all have pointer receivers,
// which a map value hides.
func (m methods) pointerWritesOnly() bool { return (m.mjP || m.mtP) && !m.mjV && !m.mtV }

func derefType(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

func pointers(t reflect.Type) int {
	k := 0
	for ; t.Kind() == reflect.Pointer; t = t.Elem() {
		k++
	}
	return k
}

func isDeclared(t reflect.Type) bool {
	pt := reflect.PointerTo(t)
	_, raw := pt.MethodByName("JSONSchemaBytes")
	_, exp := pt.MethodByName("JSONSchema")
	return raw || exp
}

func isWellKnown(t reflect.Type) bool {
	switch t {
	case reflect.TypeFor[time.Time](), reflect.TypeFor[json.RawMessage](), reflect.TypeFor[json.Number](), reflect.TypeFor[[]byte]():
		return true
	}
	switch t.PkgPath() + "." + t.Name() {
	case "github.com/google/uuid.UUID", "github.com/gofrs/uuid.UUID", "github.com/gofrs/uuid/v5.UUID", "github.com/swaggest/jsonschema-go.Date":
		return true
	}
	return false
}

type jsonField struct {
	name string
	f    reflect.StructField
}

// jsonFields lists the fields encoding/json writes for struct t, untagged
// embedded structs flattened, a shallower field hiding a deeper one.
func jsonFields(t reflect.Type) []jsonField {
	var out []jsonField
	seen := map[string]bool{}
	visited := map[reflect.Type]bool{}
	for level := []reflect.Type{t}; len(level) > 0; {
		var next []reflect.Type
		var names []string
		cands := map[string][]jsonField{}
		tagged := map[string]int{}
		for _, st := range level {
			if visited[st] {
				continue
			}
			visited[st] = true
			for i := range st.NumField() {
				sf := st.Field(i)
				tag := sf.Tag.Get("json")
				if tag == "-" {
					continue
				}
				name, _, _ := strings.Cut(tag, ",")
				ft := derefType(sf.Type)
				if sf.Anonymous {
					if !sf.IsExported() && ft.Kind() != reflect.Struct {
						continue
					}
				} else if !sf.IsExported() {
					continue
				}
				if sf.Anonymous && name == "" && ft.Kind() == reflect.Struct {
					next = append(next, ft)
					continue
				}
				if name != "" {
					tagged[orName(name, sf.Name)]++
				}
				n := orName(name, sf.Name)
				if _, ok := cands[n]; !ok {
					names = append(names, n)
				}
				cands[n] = append(cands[n], jsonField{n, sf})
			}
		}
		for _, n := range names {
			if seen[n] {
				continue
			}
			seen[n] = true
			if c := cands[n]; len(c) == 1 {
				out = append(out, c[0])
			} else if tagged[n] == 1 {
				for _, f := range c {
					if name, _, _ := strings.Cut(f.f.Tag.Get("json"), ","); name != "" {
						out = append(out, f)
					}
				}
			}
		}
		level = next
	}
	return out
}

func orName(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func fieldByJSON(t reflect.Type, name string) (reflect.StructField, bool) {
	for _, f := range jsonFields(t) {
		if f.name == name {
			return f.f, true
		}
	}
	return reflect.StructField{}, false
}

// namedTypes indexes the named types the roots reach by component name.
func namedTypes(roots []reflect.Type) map[string]reflect.Type {
	out := map[string]reflect.Type{}
	seen := map[reflect.Type]bool{}
	var visit func(t reflect.Type)
	visit = func(t reflect.Type) {
		t = derefType(t)
		if seen[t] {
			return
		}
		seen[t] = true
		if n := t.Name(); n != "" {
			if _, dup := out[n]; !dup {
				out[n] = t
			}
			if strings.Contains(n, "[") {
				out[sanitizeGeneric(n)] = t
			}
		}
		switch t.Kind() {
		case reflect.Struct:
			for i := range t.NumField() {
				visit(t.Field(i).Type)
			}
		case reflect.Slice, reflect.Array:
			visit(t.Elem())
		case reflect.Map:
			visit(t.Key())
			visit(t.Elem())
		}
	}
	for _, r := range roots {
		visit(r)
	}
	return out
}

// goAt maps a schema path to the Go type it describes, the struct field of
// its last property step and the tag prefix that addresses it from there.
func (g *gate) goAt(p []string) (t reflect.Type, f *reflect.StructField, prefix string, ok bool) {
	if len(p) == 0 || g.named[p[0]] == nil {
		return nil, nil, "", false
	}
	t = g.named[p[0]]
	for i := 1; i < len(p); i++ {
		t = derefType(t)
		switch p[i] {
		case "properties":
			if i+1 == len(p) || t.Kind() != reflect.Struct {
				return nil, nil, "", false
			}
			sf, found := fieldByJSON(t, p[i+1])
			if !found {
				return nil, nil, "", false
			}
			f, t, prefix = &sf, sf.Type, ""
			i++
		case "items":
			if t.Kind() != reflect.Slice && t.Kind() != reflect.Array {
				return nil, nil, "", false
			}
			t, prefix = t.Elem(), prefix+"items."
		case "additionalProperties":
			if t.Kind() != reflect.Map {
				return nil, nil, "", false
			}
			t, prefix = t.Elem(), prefix+"additionalProperties."
		case "anyOf":
			i++ // the $ref arm of a nullable anyOf describes the same type
		default:
			return nil, nil, "", false
		}
	}
	return derefType(t), f, prefix, true
}

func annotationTags(f *reflect.StructField, prefix string) map[string]any {
	out := map[string]any{}
	if f == nil {
		return out
	}
	for _, k := range []string{"title", "description"} {
		if v, ok := f.Tag.Lookup(prefix + k); ok {
			out[k] = v
		}
	}
	return out
}

func tagValue(s string) any {
	var v any
	if json.Unmarshal([]byte(s), &v) == nil {
		return v
	}
	return s
}

// wire decodes what json.Marshal writes for v.
func wire(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	return out, json.Unmarshal(b, &out)
}

// mapValueWire is what encoding/json writes for a zero t as a map value,
// where t is not addressable.
func mapValueWire(t reflect.Type) (any, error) {
	m := reflect.MakeMap(reflect.MapOf(reflect.TypeFor[string](), t))
	m.SetMapIndex(reflect.ValueOf("k"), reflect.Zero(t))
	w, err := wire(m.Interface())
	if err != nil {
		return nil, err
	}
	return w.(map[string]any)["k"], nil
}

// kindType is the JSON type of a scalar Go kind, "" for any other kind.
func kindType(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	}
	return ""
}

// fieldsObject is the object schema of struct t's fields, which must be of
// scalar kinds, under the line's nullability policy and CloseObjects.
func (g *gate) fieldsObject(t reflect.Type) (map[string]any, error) {
	r, _ := g.cfg.New()
	policy := r.Nullability
	if policy == nil {
		policy = apidoc.DefaultNullability
	}
	out := map[string]any{"type": "object"}
	props := map[string]any{}
	var req []any
	for _, f := range jsonFields(t) {
		typ := kindType(derefType(f.f.Type))
		if typ == "" {
			return nil, fmt.Errorf("%s field %s is not of a scalar kind", t, f.name)
		}
		v := policy(f.f)
		props[f.name] = typed(typ, v == apidoc.VerdictNull || v == apidoc.VerdictOptionalNull)
		if v == apidoc.VerdictPlain || v == apidoc.VerdictNull {
			req = append(req, f.name)
		}
	}
	if len(props) > 0 {
		out["properties"] = props
	}
	if len(req) > 0 {
		out["required"] = req
	}
	if r.CloseObjects {
		out["additionalProperties"] = false
	}
	return out, nil
}

type position int

const (
	posRoot position = iota
	posField
	posElem
	posMapValue
)

// visitReaches calls fn for every reach of the roots' Go structure, with the
// type's pointers stripped and counted; fn tells whether to walk on into it.
// An array element is at its container's position.
func visitReaches(roots []reflect.Type, fn func(t reflect.Type, k int, pos position) bool) {
	type key struct {
		t   reflect.Type
		ptr bool
		pos position
	}
	seen := map[key]bool{}
	var visit func(t reflect.Type, pos position)
	visit = func(t reflect.Type, pos position) {
		k := pointers(t)
		t = derefType(t)
		if seen[key{t, k > 0, pos}] {
			return
		}
		seen[key{t, k > 0, pos}] = true
		if !fn(t, k, pos) {
			return
		}
		switch t.Kind() {
		case reflect.Struct:
			for _, f := range jsonFields(t) {
				visit(f.f.Type, posField)
			}
		case reflect.Slice:
			visit(t.Elem(), posElem)
		case reflect.Array:
			if k > 0 {
				pos = posElem
			}
			visit(t.Elem(), pos)
		case reflect.Map:
			visit(t.Elem(), posMapValue)
		}
	}
	for _, r := range roots {
		visit(r, posRoot)
	}
}

const (
	labelMarshaler   = " (json.Marshaler)"
	labelPointer     = " (pointer-receiver codec: written as its fields when marshalled through a value)"
	labelMapValue    = " (pointer-receiver codec in a map value: written as its fields, read by its method)"
	labelTextMarshal = " (encoding.TextMarshaler)"
)

// strictExpected is the StrictMarshalers list for the roots: per reach the
// label its position and codec methods give, per type the lowest label.
func strictExpected(roots []reflect.Type) []string {
	labels := map[reflect.Type]int{}
	visitReaches(roots, func(t reflect.Type, k int, pos position) bool {
		if t.Kind() == reflect.Interface || isDeclared(t) || isWellKnown(t) {
			return false
		}
		m := methodsOf(t)
		hidden := k == 0 && pos == posMapValue
		mjVis := m.mjV || m.mjP && !hidden
		mtVis := m.mtV || m.mtP && !hidden
		noneLeft := (m.mjV || m.mjP || m.mtV || m.mtP) && !mjVis && !mtVis
		keptRoot := k == 0 && pos == posRoot && t.Kind() == reflect.Struct && mtVis && !mjVis && !m.ut
		// A type its Enum values retype where its MarshalJSON is visible gets no
		// label, except a pointer method's at a field or root reached by value,
		// or an array element through one.
		enumTyped := mjVis && enumType(t) != ""
		label := 0
		switch {
		case enumTyped && k == 0 && (pos == posRoot || pos == posField) && m.mjP:
			label = 2
		case enumTyped:
		case mjVis:
			label = 1
		case keptRoot:
			label = 4
		case k == 0 && (pos == posRoot || pos == posField) && (m.mjP || m.mtP):
			label = 2
		case noneLeft && (m.ut || m.uj):
			label = 3
		}
		if label > 0 && (labels[t] == 0 || label < labels[t]) {
			labels[t] = label
		}
		switch {
		case noneLeft, mjVis, keptRoot:
			return true
		case t.Kind() == reflect.Struct && m.ut, mtVis:
			return false
		}
		return true
	})
	text := map[int]string{1: labelMarshaler, 2: labelPointer, 3: labelMapValue, 4: labelTextMarshal}
	var out []string
	for t, l := range labels {
		out = append(out, t.PkgPath()+"."+t.Name()+text[l])
	}
	slices.Sort(out)
	return out
}

// deepReach is a root field, or its element or map value, behind two or more pointers.
type deepReach struct {
	p []string
	t reflect.Type
}

func deepReaches(roots []reflect.Type) []deepReach {
	var out []deepReach
	for _, r := range roots {
		if derefType(r).Kind() != reflect.Struct {
			continue
		}
		for _, f := range jsonFields(derefType(r)) {
			p := []string{derefType(r).Name(), "properties", f.name}
			t := f.f.Type
			switch {
			case pointers(t) >= 2:
			case (t.Kind() == reflect.Slice || t.Kind() == reflect.Array) && pointers(t.Elem()) >= 2:
				p, t = append(p, "items"), t.Elem()
			case t.Kind() == reflect.Map && pointers(t.Elem()) >= 2:
				p, t = append(p, "additionalProperties"), t.Elem()
			default:
				continue
			}
			out = append(out, deepReach{p, derefType(t)})
		}
	}
	return out
}

// referenceDoc reflects roots with the reference engine in the line's
// configuration, without StrictMarshalers.
func (g *gate) referenceDoc(roots ...reflect.Type) (map[string]any, error) {
	_, l := g.cfg.New()
	l.StrictMarshalers = false
	comps, err := l.ReflectComponents(roots, nil)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(comps)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	return doc, json.Unmarshal(b, &doc)
}

// zeroDefinition is the reference engine's component for t reflected alone,
// where t is reached only at its zero value.
func (g *gate) zeroDefinition(name string) (map[string]any, error) {
	t := g.named[name]
	if t == nil {
		return nil, fmt.Errorf("no Go type for component %s", name)
	}
	doc, err := g.referenceDoc(t)
	if err != nil {
		return nil, err
	}
	return nodeAt(doc, []string{name}), nil
}

func declaration(t reflect.Type) (any, error) {
	v := reflect.New(t)
	var raw []byte
	if m := v.MethodByName("JSONSchemaBytes"); m.IsValid() {
		out := m.Call(nil)
		if err, _ := out[1].Interface().(error); err != nil {
			return nil, err
		}
		raw = out[0].Bytes()
	} else {
		out := v.MethodByName("JSONSchema").Call(nil)
		if err, _ := out[1].Interface().(error); err != nil {
			return nil, err
		}
		b, err := json.Marshal(out[0].Interface())
		if err != nil {
			return nil, err
		}
		raw = b
	}
	var d any
	return d, json.Unmarshal(raw, &d)
}

var hookMethods = []string{"Enum", "NamedEnum", "Description", "Title", "JSONSchemaOneOf", "JSONSchemaAnyOf", "JSONSchemaAllOf", "JSONSchemaNot", "PrepareJSONSchema"}

func hasHook(t reflect.Type) bool {
	pt := reflect.PointerTo(t)
	return slices.ContainsFunc(hookMethods, func(m string) bool { _, ok := pt.MethodByName(m); return ok })
}

// hooked is t's node with its hooks applied as the reference engine applies
// them behind one pointer: its component there, or, where the reference
// inlines t, rb with the one-level hooks' values.
func (g *gate) hooked(t reflect.Type, rb map[string]any) (map[string]any, map[string]any, error) {
	holder := reflect.StructOf([]reflect.StructField{{Name: "V", Type: reflect.PointerTo(t), Tag: `json:"v"`}})
	doc, err := g.referenceDoc(holder)
	if err != nil {
		return nil, nil, err
	}
	if c := nodeAt(doc, []string{t.Name()}); c != nil {
		return c, doc, nil
	}
	want := maps.Clone(rb)
	v := reflect.New(t)
	call := func(name string) []reflect.Value {
		if m := v.MethodByName(name); m.IsValid() {
			return m.Call(nil)
		}
		return nil
	}
	if out := call("Description"); out != nil {
		want["description"] = out[0].String()
	}
	if out := call("Title"); out != nil {
		want["title"] = out[0].String()
	}
	for _, name := range []string{"Enum", "NamedEnum"} {
		out := call(name)
		if out == nil {
			continue
		}
		enum, err := wire(out[0].Interface())
		if err != nil {
			return nil, nil, err
		}
		want["enum"] = enum
		if name == "NamedEnum" {
			if want["x-enum-names"], err = wire(out[1].Interface()); err != nil {
				return nil, nil, err
			}
		}
	}
	for _, name := range []string{"JSONSchemaOneOf", "JSONSchemaAnyOf", "JSONSchemaAllOf", "JSONSchemaNot", "PrepareJSONSchema"} {
		if v.MethodByName(name).IsValid() {
			return nil, nil, fmt.Errorf("%s has %s, and the reference gives it no component to compare", t, name)
		}
	}
	return want, nil, nil
}

// sanitizeGeneric is the component name of a generic instantiation: package
// qualifiers dropped, Ptr for each pointer and List for each slice, pieces
// capitalised and joined.
func sanitizeGeneric(name string) string {
	var b strings.Builder
	start := 0
	for i := 0; i <= len(name); i++ {
		if i < len(name) && !strings.ContainsRune("[],* ", rune(name[i])) {
			continue
		}
		tok := name[start:i]
		for j := len(tok) - 2; j >= 0; j-- {
			if c := tok[j+1]; tok[j] == '.' && (c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') {
				tok = tok[j+1:]
				break
			}
		}
		b.WriteString(tok)
		if i < len(name) {
			b.WriteByte(name[i])
		}
		start = i + 1
	}
	s := strings.NewReplacer("[]", " List ", "*", " Ptr ").Replace(b.String())
	var out strings.Builder
	for _, piece := range nonIdent.Split(s, -1) {
		if piece != "" {
			out.WriteString(strings.ToUpper(piece[:1]) + piece[1:])
		}
	}
	return out.String()
}

var nonIdent = regexp.MustCompile(`[^A-Za-z0-9_]+`)

func renameRefs(v any, to map[string]string) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, e := range x {
			out[k] = renameRefs(e, to)
		}
		if name, ok := refName(x); ok && to[name] != "" {
			out["$ref"] = schemaPrefix + to[name]
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = renameRefs(e, to)
		}
		return out
	}
	return v
}

// The class checks. Each claims the paths whose difference it explains and
// fails when none of the line's differences has its documented form.

var classChecks map[string]func(*gate) error

// init fills classChecks, which judgeFlip reads and checkStrictReport reaches
// through judgeFlip.
func init() {
	classChecks = map[string]func(*gate) error{
		"text-marshaler-string":        checkTextString,
		"map-value-mixed-receiver":     checkMixedMapValue,
		"map-value-pointer-only":       checkPointerOnlyMapValue,
		"json-number":                  checkJSONNumber,
		"string-option":                checkStringOption,
		"shadowing-field":              checkShadowingField,
		"exposer-behind-pointers":      checkExposerBehindPointers,
		"hooks-behind-pointers":        checkHooksBehindPointers,
		"shared-exposer-value":         checkSharedExposerValue,
		"tagged-unexported-embed":      checkTaggedEmbed,
		"byte-slice-base64":            checkByteSlice,
		"generic-name":                 checkGenericName,
		"trivial-root-component":       checkTrivialRoot,
		"pointer-unsigned-inline":      checkUnsignedInline,
		"strict-report":                checkStrictReport,
		"template-cycle":               checkTemplateCycle,
		"map-value-cycle":              checkMapValueCycle,
		"value-reach-differs":          checkValueReach,
		"templates-disagree":           checkTemplatesDisagree,
		"nested-element-field-tags":    checkNestedElementTags,
		"anonymous-element-annotation": checkAnonElementAnnotation,
		"marshaler-enum-type":          checkMarshalerEnum,
	}
}

var kindOrObject = []string{"integer", "number", "boolean", "object"}

// checkTextString: a text marshaler without unmarshaler or MarshalJSON, at a
// visible position other than a struct root, goes from its kind or fields to
// a string.
func checkTextString(g *gate) error {
	fits := 0
	for _, pr := range g.pairs() {
		if typ, _, ok := schemaType(pr.c); !ok || typ != "string" {
			continue
		}
		t, f, prefix, ok := g.goAt(pr.p)
		if !ok {
			continue
		}
		m := methodsOf(t)
		mapValue := lastRole(pr.p) == "additionalProperties"
		if textOnly := (m.mtV || m.mtP && !mapValue) && !m.ut && !m.mjV && !m.mjP; !textOnly {
			continue
		}
		if len(pr.p) == 1 && t.Kind() == reflect.Struct && slices.Contains(g.line.Roots, t) {
			continue
		}
		rb, rnull, _, sib := base(g.ref, pr.r, pr.p)
		if rb == nil {
			continue
		}
		if rt, _, ok := schemaType(rb); !ok || !slices.Contains(kindOrObject, rt) {
			continue
		}
		if !reflect.DeepEqual(pr.c, merge(nonstructural(rb), sib, annotationTags(f, prefix), typed("string", rnull))) {
			continue
		}
		g.claim(pr.p...)
		fits++
	}
	if fits == 0 {
		return errNoFit(`{"type":"string"} for a text marshaler's kind or fields`)
	}
	return nil
}

// checkMixedMapValue: a pointer MarshalJSON and a value MarshalText, as a map
// value, go from the kind or a $ref to an inline string.
func checkMixedMapValue(g *gate) error {
	fits := 0
	for _, pr := range g.pairs() {
		if lastRole(pr.p) != "additionalProperties" {
			continue
		}
		t, f, prefix, ok := g.goAt(pr.p)
		if !ok {
			continue
		}
		if m := methodsOf(t); !m.mjP || !m.mtV {
			continue
		}
		rb, rnull, _, sib := base(g.ref, pr.r, pr.p)
		if rb == nil || rnull {
			continue
		}
		if rt, _, ok := schemaType(rb); !ok || !slices.Contains(kindOrObject, rt) {
			continue
		}
		if !reflect.DeepEqual(pr.c, merge(nonstructural(rb), sib, annotationTags(f, prefix), typed("string", false))) {
			continue
		}
		g.claim(pr.p...)
		fits++
	}
	if fits == 0 {
		return errNoFit(`an inline {"type":"string"} for a mixed-receiver map value`)
	}
	return nil
}

// checkPointerOnlyMapValue: a type whose write methods all have pointer
// receivers, as a map value, goes from the reference's $ref or string to the
// inline object encoding/json writes there.
func checkPointerOnlyMapValue(g *gate) error {
	fits := 0
	for _, pr := range g.pairs() {
		if lastRole(pr.p) != "additionalProperties" {
			continue
		}
		t, _, _, ok := g.goAt(pr.p)
		if !ok {
			continue
		}
		if !methodsOf(t).pointerWritesOnly() {
			continue
		}
		if _, isRef := refName(pr.c); isRef || pr.c["type"] != "object" {
			continue
		}
		w, err := mapValueWire(t)
		if err != nil {
			return err
		}
		if !slices.Equal(keysOf(pr.c["properties"]), keysOf(w)) {
			continue
		}
		rb, rnull, _, sib := base(g.ref, pr.r, pr.p)
		if rb == nil || rnull {
			continue
		}
		// The reference gives the $ref of the object or the string of a text pair.
		switch rb["type"] {
		case "object":
			if slices.ContainsFunc([]string{"properties", "required", "additionalProperties"}, func(k string) bool { return !reflect.DeepEqual(pr.c[k], rb[k]) }) {
				continue
			}
		case "string":
			want, err := g.fieldsObject(t)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(structural(pr.c), want) {
				continue
			}
		default:
			continue
		}
		if !reflect.DeepEqual(nonstructural(pr.c), merge(nonstructural(rb), sib)) {
			continue
		}
		g.claim(pr.p...)
		fits++
	}
	if fits == 0 {
		return errNoFit("an inline object of the fields encoding/json writes for a pointer-only codec map value")
	}
	return nil
}

// checkJSONNumber: json.Number goes from a string to a number.
func checkJSONNumber(g *gate) error {
	fits := 0
	for _, pr := range g.pairs() {
		if t, _, _, ok := g.goAt(pr.p); !ok || t != reflect.TypeFor[json.Number]() {
			continue
		}
		rt, rnull, _ := schemaType(pr.r)
		if rt != "string" {
			continue
		}
		want := maps.Clone(pr.r)
		want["type"] = typed("number", rnull)["type"]
		if !reflect.DeepEqual(pr.c, want) {
			continue
		}
		g.claim(pr.p...)
		fits++
	}
	if fits == 0 {
		return errNoFit(`{"type":"number"} for json.Number`)
	}
	return nil
}

// checkStringOption: a ,string field goes from its kind to a string, enum
// values re-encoded as their JSON text.
func checkStringOption(g *gate) error {
	fits := 0
	for _, pr := range g.pairs() {
		_, f, prefix, ok := g.goAt(pr.p)
		if !ok || f == nil || prefix != "" {
			continue
		}
		_, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if !slices.Contains(strings.Split(opts, ","), "string") {
			continue
		}
		rb, rnull, _, sib := base(g.ref, pr.r, pr.p)
		if rb == nil {
			continue
		}
		if rt, _, ok := schemaType(rb); !ok || !slices.Contains([]string{"integer", "number", "boolean"}, rt) {
			continue
		}
		want := merge(nonstructural(rb), sib, typed("string", rnull))
		if enum, ok := rb["enum"].([]any); ok {
			re := make([]any, len(enum))
			for i, v := range enum {
				b, err := json.Marshal(v)
				if err != nil {
					return err
				}
				re[i] = string(b)
			}
			want["enum"] = re
		}
		if !reflect.DeepEqual(pr.c, want) {
			continue
		}
		g.claim(pr.p...)
		fits++
	}
	if fits == 0 {
		return errNoFit(`{"type":"string"} with string enum values for a ,string field`)
	}
	return nil
}

// checkShadowingField: a field that hides an embedded one goes from the
// hidden field's type to the type encoding/json writes for it.
func checkShadowingField(g *gate) error {
	fits := 0
	for _, pr := range g.pairs() {
		if lastRole(pr.p) != "property" {
			continue
		}
		name := pr.p[len(pr.p)-1]
		owner, _, _, ok := g.goAt(pr.p[:len(pr.p)-2])
		if !ok || owner.Kind() != reflect.Struct || !embedsName(owner, name) {
			continue
		}
		winner, _ := fieldByJSON(owner, name)
		kind := kindType(derefType(winner.Type))
		rt, rnull, rok := schemaType(pr.r)
		ct, cnull, cok := schemaType(pr.c)
		if !rok || !cok || rnull != cnull || kind == "" || ct != kind || rt == kind {
			continue
		}
		want := maps.Clone(pr.r)
		want["type"] = pr.c["type"]
		if !reflect.DeepEqual(pr.c, want) {
			continue
		}
		g.claim(pr.p...)
		fits++
	}
	if fits == 0 {
		return errNoFit("the winning field's type where a field hides an embedded one")
	}
	return nil
}

func embedsName(owner reflect.Type, name string) bool {
	for i := range owner.NumField() {
		sf := owner.Field(i)
		tag, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if ft := derefType(sf.Type); sf.Anonymous && tag == "" && ft.Kind() == reflect.Struct {
			if _, ok := fieldByJSON(ft, name); ok {
				return true
			}
		}
	}
	return false
}

// checkExposerBehindPointers: an Exposer reached behind two or more pointers
// goes from the object of its Go fields to its declaration.
func checkExposerBehindPointers(g *gate) error {
	fits := 0
	for _, dr := range deepReaches(g.line.Roots) {
		if !isDeclared(dr.t) {
			continue
		}
		rn, cn := nodeAt(g.ref, dr.p), nodeAt(g.cur, dr.p)
		if rn == nil || cn == nil {
			continue
		}
		rb, rnull, rp, _ := base(g.ref, rn, dr.p)
		cb, cnull, cp, _ := base(g.cur, cn, dr.p)
		decl, err := declaration(dr.t)
		if err != nil {
			return err
		}
		if cb == nil || rnull != cnull || !reflect.DeepEqual(any(cb), decl) {
			return fmt.Errorf("%s: the reflector gives %v, the declaration of %s is %v", strings.Join(dr.p, "/"), cb, dr.t, decl)
		}
		var names []string
		for _, f := range jsonFields(dr.t) {
			names = append(names, f.name)
		}
		slices.Sort(names)
		if rb == nil || rb["type"] != "object" || !slices.Equal(keysOf(rb["properties"]), names) {
			return fmt.Errorf("%s: the reference gives %v, not the object of %s's fields", strings.Join(dr.p, "/"), rb, dr.t)
		}
		g.claim(dr.p...)
		g.claim(rp...)
		g.claim(cp...)
		fits++
	}
	if fits == 0 {
		return errNoFit("the declaration of an Exposer behind two pointers")
	}
	return nil
}

// checkHooksBehindPointers: a hook of a type reached behind two or more
// pointers goes from lost to applied as at one pointer.
func checkHooksBehindPointers(g *gate) error {
	fits := 0
	for _, dr := range deepReaches(g.line.Roots) {
		if isDeclared(dr.t) || !hasHook(dr.t) {
			continue
		}
		rn, cn := nodeAt(g.ref, dr.p), nodeAt(g.cur, dr.p)
		if rn == nil || cn == nil {
			continue
		}
		rb, rnull, rp, _ := base(g.ref, rn, dr.p)
		cb, cnull, cp, _ := base(g.cur, cn, dr.p)
		if rb == nil {
			continue
		}
		want, comps, err := g.hooked(dr.t, rb)
		if err != nil {
			return err
		}
		if rnull != cnull || !reflect.DeepEqual(cb, want) {
			return fmt.Errorf("%s: the reflector gives %v, the hooks of %s applied give %v", strings.Join(dr.p, "/"), cb, dr.t, want)
		}
		if reflect.DeepEqual(rb, want) {
			return fmt.Errorf("%s: the reference already applies the hooks of %s", strings.Join(dr.p, "/"), dr.t)
		}
		for _, name := range slices.Sorted(maps.Keys(comps)) {
			if !reflect.DeepEqual(g.cur[name], comps[name]) {
				return fmt.Errorf("component %s: the reflector gives %v, the reference behind one pointer %v", name, g.cur[name], comps[name])
			}
		}
		g.claim(dr.p...)
		g.claim(rp...)
		g.claim(cp...)
		fits++
	}
	if fits == 0 {
		return errNoFit("a hook applied behind two pointers")
	}
	return nil
}

// checkSharedExposerValue: an Exposer element's items go from a string to a
// nullable string.
func checkSharedExposerValue(g *gate) error {
	fits := 0
	for _, pr := range g.pairs() {
		if lastRole(pr.p) != "items" {
			continue
		}
		if t, _, _, ok := g.goAt(pr.p); !ok || !isDeclared(t) {
			continue
		}
		if rt, rnull, _ := schemaType(pr.r); rt != "string" || rnull {
			continue
		}
		want := maps.Clone(pr.r)
		want["type"] = []any{"string", "null"}
		if !reflect.DeepEqual(pr.c, want) {
			continue
		}
		g.claim(pr.p...)
		fits++
	}
	if fits == 0 {
		return errNoFit(`items {"type":["string","null"]} for a shared Exposer value`)
	}
	return nil
}

// checkTaggedEmbed: an unexported embed with a json name goes from missing
// to the property encoding/json writes under that name.
func checkTaggedEmbed(g *gate) error {
	fits := 0
	for _, root := range g.line.Roots {
		if root.Kind() != reflect.Struct {
			continue
		}
		name := root.Name()
		for i := range root.NumField() {
			sf := root.Field(i)
			tn, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
			if !sf.Anonymous || sf.IsExported() || tn == "" || tn == "-" {
				continue
			}
			p := []string{name, "properties", tn}
			if nodeAt(g.ref, p) != nil {
				return fmt.Errorf("the reference already has %s", strings.Join(p, "/"))
			}
			cn := nodeAt(g.cur, p)
			if cn == nil {
				return fmt.Errorf("the reflector gives no %s, encoding/json writes the embed there", strings.Join(p, "/"))
			}
			want, err := g.fieldsObject(derefType(sf.Type))
			if err != nil {
				return err
			}
			cb, _, cp, _ := base(g.cur, cn, p)
			if !reflect.DeepEqual(cb, want) {
				return fmt.Errorf("%s: the reflector gives %v, the embed's fields give %v", strings.Join(p, "/"), cb, want)
			}
			g.claim(p...)
			g.claim(cp...)
			rreq, _ := nodeAt(g.ref, []string{name})["required"].([]any)
			creq, _ := nodeAt(g.cur, []string{name})["required"].([]any)
			if slices.Contains(creq, any(tn)) && !slices.Contains(rreq, any(tn)) && len(creq) == len(rreq)+1 &&
				!slices.ContainsFunc(rreq, func(v any) bool { return !slices.Contains(creq, v) }) {
				g.claim(name, "required")
			}
			fits++
		}
	}
	if fits == 0 {
		return errNoFit("the property of a tagged unexported embed")
	}
	return nil
}

// checkByteSlice: a byte slice other than []byte, with no codec usable at
// its position, goes from an array of integers to a base64 string.
func checkByteSlice(g *gate) error {
	array := map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": float64(0)}}
	fits := 0
	for _, pr := range g.pairs() {
		t, _, _, ok := g.goAt(pr.p)
		if !ok || t.Kind() != reflect.Slice || t.Elem().Kind() != reflect.Uint8 || t == reflect.TypeFor[[]byte]() {
			continue
		}
		m := methodsOf(t)
		if m.mjV || m.mtV || (m.mjP || m.mtP) && lastRole(pr.p) != "additionalProperties" {
			continue
		}
		rb, rnull, _, sib := base(g.ref, pr.r, pr.p)
		if rb == nil {
			continue
		}
		if !reflect.DeepEqual(structural(rb), array) {
			continue
		}
		want := merge(nonstructural(rb), sib, typed("string", rnull), map[string]any{"format": "base64"})
		if !reflect.DeepEqual(pr.c, want) {
			continue
		}
		g.claim(pr.p...)
		fits++
	}
	if fits == 0 {
		return errNoFit(`{"type":"string","format":"base64"} for a byte slice`)
	}
	return nil
}

// checkGenericName: a generic instantiation's component goes from its raw
// name to the sanitised one, references included.
func checkGenericName(g *gate) error {
	to := map[string]string{}
	for name := range g.ref {
		if strings.Contains(name, "[") {
			to[name] = sanitizeGeneric(name)
		}
	}
	for _, n := range slices.Sorted(maps.Keys(to)) {
		s := to[n]
		if _, ok := g.cur[n]; ok {
			return fmt.Errorf("the reflector keeps %s, the sanitised name is %s", n, s)
		}
		if _, ok := g.ref[s]; ok {
			return fmt.Errorf("the reference already has %s", s)
		}
		if want := renameRefs(g.ref[n], to); !reflect.DeepEqual(g.cur[s], want) {
			return fmt.Errorf("component %s: the reflector gives %v, the reference's %s renamed is %v", s, g.cur[s], n, want)
		}
		g.claim(n)
		g.claim(s)
	}
	walkNodes(g.ref, nil, func(p []string, n map[string]any) {
		if name, ok := refName(n); ok && to[name] != "" {
			if cname, _ := refName(nodeAt(g.cur, p)); cname == to[name] {
				g.claim(append(slices.Clip(p), "$ref")...)
			}
		}
	})
	if len(to) == 0 {
		return errNoFit("a sanitised component name for a generic instantiation")
	}
	return nil
}

// checkTrivialRoot: a trivially inlined root goes from no component to its own.
func checkTrivialRoot(g *gate) error {
	fits := 0
	for _, r := range g.line.Roots {
		n := derefType(r).Name()
		cn := nodeAt(g.cur, []string{n})
		if _, inRef := g.ref[n]; inRef || cn == nil {
			continue
		}
		if _, isRef := refName(cn); isRef || len(cn) == 0 {
			continue
		}
		g.claim(n)
		fits++
	}
	if fits == 0 {
		return errNoFit("a component for a trivially inlined root")
	}
	return nil
}

// checkUnsignedInline: a named unsigned type's definition goes away, and each
// of its references, nullable or not, becomes the definition inline.
func checkUnsignedInline(g *gate) error {
	fits := 0
	for _, name := range slices.Sorted(maps.Keys(g.ref)) {
		t := g.named[name]
		if t == nil || !slices.Contains([]reflect.Kind{reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr}, t.Kind()) {
			continue
		}
		if _, ok := g.cur[name]; ok {
			continue
		}
		def := nodeAt(g.ref, []string{name})
		var errs []error
		walkNodes(g.ref, nil, func(p []string, n map[string]any) {
			if p[0] == name {
				return
			}
			b, nullable, bp, sib := base(g.ref, n, p)
			if len(bp) != 1 || bp[0] != name || lastRole(p) == "0" && len(p) > 2 && p[len(p)-2] == "anyOf" {
				return
			}
			want := merge(def, sib)
			if nullable {
				typ, _, _ := schemaType(b)
				want["type"] = typed(typ, true)["type"]
			}
			if c := nodeAt(g.cur, p); !reflect.DeepEqual(c, want) {
				errs = append(errs, fmt.Errorf("%s: the reflector gives %v, %s inline is %v", strings.Join(p, "/"), c, name, want))
				return
			}
			g.claim(p...)
			fits++
		})
		if len(errs) > 0 {
			return errors.Join(errs...)
		}
	}
	if fits == 0 {
		return errNoFit("a named unsigned type inline at every reference")
	}
	return nil
}

// checkStrictReport compares the reflector's StrictMarshalers list with the
// labels of every reach of the shape.
func checkStrictReport(g *gate) error {
	if g.line.Config != "strict" {
		return errors.New("a StrictMarshalers report outside the strict configuration")
	}
	want := strictExpected(g.line.Roots)
	if len(want) > 0 {
		if w := "strict:" + strings.Join(want, ";"); g.line.Cur != w {
			return fmt.Errorf("the reflector gives %s, the labels give %s", g.line.Cur, w)
		}
		return nil
	}
	if !strings.HasPrefix(g.line.Cur, "{") {
		return fmt.Errorf("the reflector gives %s, the labels give no report", g.line.Cur)
	}
	// The reflector's JSON here is its default output, so it is judged as the
	// default line is, or must equal the reference's default output.
	if g.line.DefaultRef == "" {
		return errors.New("no default reference output to judge the reflector's JSON against")
	}
	if len(g.line.DefaultSlugs) == 0 {
		if g.line.Cur != g.line.DefaultRef {
			return fmt.Errorf("the reflector gives %s, the reference's default output is %s", g.line.Cur, g.line.DefaultRef)
		}
		return nil
	}
	def := gateLine{Shape: g.line.Shape, Config: "default", Roots: g.line.Roots, Ref: g.line.DefaultRef, Cur: g.line.Cur, Slugs: g.line.DefaultSlugs}
	if err := judgeFlip(def); err != nil {
		return fmt.Errorf("against the default reference output: %w", err)
	}
	return nil
}

// valueReach is a component the reference references at paths where the
// reflector writes a node inline.
type valueReach struct {
	comp   string
	inline [][]string
}

func (g *gate) valueReaches() []valueReach {
	var out []valueReach
	for _, name := range slices.Sorted(maps.Keys(g.ref)) {
		if _, ok := g.cur[name]; !ok {
			continue
		}
		var qs [][]string
		walkNodes(g.ref, nil, func(p []string, n map[string]any) {
			if r, ok := refName(n); !ok || r != name || len(n) != 1 {
				return
			}
			if c := nodeAt(g.cur, p); c != nil {
				if _, isRef := refName(c); !isRef {
					qs = append(qs, p)
				}
			}
		})
		if len(qs) > 0 {
			out = append(out, valueReach{name, qs})
		}
	}
	return out
}

// checkValueReach: a type reached at its zero value and at a differing value
// reach is defined by its zero-receiver form, the value reach inline.
func checkValueReach(g *gate) error {
	fits := 0
	for _, vr := range g.valueReaches() {
		zero, err := g.zeroDefinition(vr.comp)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(g.cur[vr.comp], any(zero)) {
			return fmt.Errorf("component %s: the reflector gives %v, the zero-receiver definition is %v", vr.comp, g.cur[vr.comp], zero)
		}
		refDef := g.ref[vr.comp]
		for _, q := range vr.inline {
			x := nodeAt(g.cur, q)
			if reflect.DeepEqual(x, zero) {
				return fmt.Errorf("%s: the reflector inlines the zero-receiver definition of %s", strings.Join(q, "/"), vr.comp)
			}
			if !reflect.DeepEqual(refDef, any(zero)) && !reflect.DeepEqual(any(x), refDef) {
				return fmt.Errorf("%s: the reflector gives %v, the reference defines %s from that reach as %v", strings.Join(q, "/"), x, vr.comp, refDef)
			}
			g.claim(q...)
		}
		g.claim(vr.comp)
		fits++
	}
	if fits == 0 {
		return errNoFit("the zero-receiver definition with the differing value reach inline")
	}
	return nil
}

// checkTemplateCycle: a cycle inside an inline value reach closes on $ref T,
// T's zero-receiver definition.
func checkTemplateCycle(g *gate) error {
	fits := 0
	for _, vr := range g.valueReaches() {
		zero, err := g.zeroDefinition(vr.comp)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(g.cur[vr.comp], any(zero)) {
			continue
		}
		for _, q := range vr.inline {
			if containsRef(nodeAt(g.cur, q), vr.comp) {
				g.claim(vr.comp)
				fits++
			}
		}
	}
	if fits == 0 {
		return errNoFit("an inline value reach whose cycle closes on the zero-receiver definition")
	}
	return nil
}

// checkTemplatesDisagree: templates of one type with differing schemas go
// from one shared component to each arm inline.
func checkTemplatesDisagree(g *gate) error {
	fits := 0
	for _, name := range slices.Sorted(maps.Keys(g.ref)) {
		if _, ok := g.cur[name]; ok {
			continue
		}
		var qs [][]string
		var xs []map[string]any
		walkNodes(g.ref, nil, func(p []string, n map[string]any) {
			if r, ok := refName(n); ok && r == name && len(n) == 1 {
				qs = append(qs, p)
				xs = append(xs, nodeAt(g.cur, p))
			}
		})
		arms := !slices.ContainsFunc(qs, func(q []string) bool {
			return len(q) < 3 || !slices.Contains([]string{"oneOf", "anyOf", "allOf"}, q[len(q)-2])
		})
		inline := !slices.ContainsFunc(xs, func(x map[string]any) bool { _, isRef := refName(x); return x == nil || isRef })
		disagree := slices.ContainsFunc(xs, func(x map[string]any) bool { return !reflect.DeepEqual(x, xs[0]) })
		own := slices.ContainsFunc(xs, func(x map[string]any) bool { return reflect.DeepEqual(any(x), g.ref[name]) })
		if len(qs) < 2 || !arms || !inline || !disagree || !own {
			continue
		}
		for _, q := range qs {
			g.claim(q...)
		}
		fits++
	}
	if fits == 0 {
		return errNoFit("each disagreeing template arm inline, with no shared component")
	}
	return nil
}

// checkMapValueCycle: a map value whose recursive form differs from T's
// definition is that form inline, closing on T's usual reference.
func checkMapValueCycle(g *gate) error {
	fits := 0
	for _, pr := range g.pairs() {
		name, ok := refName(pr.r)
		if lastRole(pr.p) != "additionalProperties" || !ok || len(pr.r) != 1 {
			continue
		}
		if _, isRef := refName(pr.c); isRef || g.named[name] == nil {
			continue
		}
		if !methodsOf(g.named[name]).pointerWritesOnly() {
			continue
		}
		def, ok := g.cur[name]
		if !ok || reflect.DeepEqual(def, any(pr.c)) || !reflect.DeepEqual(any(pr.c), g.ref[name]) {
			continue
		}
		closes := false
		walkNodes(pr.c, pr.p, func(p []string, n map[string]any) {
			if r, ok := refName(n); ok && r == name && len(n) == 1 && lastRole(p) == "additionalProperties" {
				closes = true
			}
		})
		if !closes {
			continue
		}
		g.claim(pr.p...)
		fits++
	}
	if fits == 0 {
		return errNoFit("the recursive map-value form inline, closing on T's reference")
	}
	return nil
}

// checkNestedElementTags: a field tag of a struct reached as an element or
// map value goes from dropped to applied.
func checkNestedElementTags(g *gate) error {
	nested := map[reflect.Type]bool{}
	visitReaches(g.line.Roots, func(t reflect.Type, _ int, pos position) bool {
		if pos == posElem || pos == posMapValue {
			nested[t] = true
		}
		return true
	})
	fits := 0
	for _, pr := range g.pairs() {
		extra := extraKeys(pr.r, pr.c)
		if len(extra) == 0 {
			continue
		}
		_, f, prefix, ok := g.goAt(pr.p)
		if !ok || f == nil {
			continue
		}
		i := len(pr.p) - 1
		for ; i > 0 && pr.p[i] != "properties"; i-- {
		}
		owner, _, _, ok := g.goAt(pr.p[:i])
		if !ok || !nested[owner] {
			continue
		}
		for _, k := range extra {
			if v, ok := f.Tag.Lookup(prefix + k); !ok || !reflect.DeepEqual(pr.c[k], tagValue(v)) {
				return fmt.Errorf("%s: the reflector adds %s %v, the field's tag %q is %q", strings.Join(pr.p, "/"), k, pr.c[k], prefix+k, v)
			}
		}
		for _, k := range extra {
			g.claim(append(slices.Clip(pr.p), k)...)
		}
		fits++
	}
	// Every prefixed tag of such a field takes effect, not only the ones that
	// make a difference.
	for _, t := range slices.SortedFunc(maps.Keys(nested), func(a, b reflect.Type) int { return strings.Compare(a.String(), b.String()) }) {
		if t.Kind() != reflect.Struct {
			continue
		}
		for _, f := range jsonFields(t) {
			for _, k := range tagKeys(f.f.Tag) {
				if !strings.HasPrefix(k, "items.") && !strings.HasPrefix(k, "additionalProperties.") {
					continue
				}
				segs := strings.Split(k, ".")
				p := append([]string{t.Name(), "properties", f.name}, segs[:len(segs)-1]...)
				v, _ := f.f.Tag.Lookup(k)
				if n := nodeAt(g.cur, p); n == nil || !reflect.DeepEqual(n[segs[len(segs)-1]], tagValue(v)) {
					return fmt.Errorf("%s: the reflector gives %v, the tag %s is %q", strings.Join(p, "/"), n, k, v)
				}
			}
		}
	}
	if fits == 0 {
		return errNoFit("the written keyword on a field of a struct reached as an element or map value")
	}
	return nil
}

// tagKeys lists the keys of a conventional struct tag.
func tagKeys(tag reflect.StructTag) []string {
	var keys []string
	for s := strings.TrimLeft(string(tag), " "); s != ""; s = strings.TrimLeft(s, " ") {
		i := strings.Index(s, ":\"")
		if i <= 0 {
			break
		}
		keys = append(keys, s[:i])
		q, err := strconv.QuotedPrefix(s[i+1:])
		if err != nil {
			break
		}
		s = s[i+1+len(q):]
	}
	return keys
}

// checkAnonElementAnnotation: a prefixed description on an anonymous-struct
// element goes from dropped to the element's description.
func checkAnonElementAnnotation(g *gate) error {
	fits := 0
	for _, pr := range g.pairs() {
		if lastRole(pr.p) != "items" || !slices.Equal(extraKeys(pr.r, pr.c), []string{"description"}) {
			continue
		}
		t, f, prefix, ok := g.goAt(pr.p)
		if !ok || f == nil || prefix != "items." || t.Kind() != reflect.Struct || t.Name() != "" {
			continue
		}
		if v, ok := f.Tag.Lookup("items.description"); !ok || pr.c["description"] != v {
			continue
		}
		g.claim(append(slices.Clip(pr.p), "description")...)
		fits++
	}
	if fits == 0 {
		return errNoFit(`the items.description tag on an anonymous-struct element`)
	}
	return nil
}

// enumType is the one JSON type the Enum or NamedEnum values of scalar t
// share, when its kind does not admit that type; "" otherwise. Nulls count
// for no type, and integers beside numbers are numbers.
func enumType(t reflect.Type) string {
	kind := kindType(t)
	if kind == "" || isDeclared(t) {
		return ""
	}
	var vals []any
	switch v := reflect.Zero(t).Interface().(type) {
	case interface{ Enum() []any }:
		vals = v.Enum()
	case interface{ NamedEnum() ([]any, []string) }:
		vals, _ = v.NamedEnum()
	}
	typ := ""
	for _, v := range vals {
		b, err := json.Marshal(v)
		if err != nil || len(b) == 0 {
			return ""
		}
		vt := ""
		switch b[0] {
		case 'n':
			continue
		case '"':
			vt = "string"
		case 't', 'f':
			vt = "boolean"
		case '{', '[':
			return ""
		default:
			vt = "integer"
			if bytes.ContainsAny(b, ".eE") {
				vt = "number"
			}
		}
		switch {
		case typ == "" || typ == vt:
			typ = vt
		case (typ == "integer" || typ == "number") && (vt == "integer" || vt == "number"):
			typ = "number"
		default:
			return ""
		}
	}
	if typ == "" || typ == kind || kind == "number" && typ == "integer" {
		return ""
	}
	return typ
}

// checkMarshalerEnum: a scalar type with a visible MarshalJSON whose Enum
// values share one JSON type its kind does not admit goes from its kind to
// that type, the values kept.
func checkMarshalerEnum(g *gate) error {
	fits := 0
	for _, pr := range g.pairs() {
		t, _, _, ok := g.goAt(pr.p)
		if !ok {
			continue
		}
		mapValue := lastRole(pr.p) == "additionalProperties"
		if m := methodsOf(t); !m.mjV && (!m.mjP || mapValue) {
			continue
		}
		typ := enumType(t)
		rt, rnull, _ := schemaType(pr.r)
		if typ == "" || rt != kindType(t) {
			continue
		}
		want := maps.Clone(pr.r)
		want["type"] = typed(typ, rnull)["type"]
		if !reflect.DeepEqual(pr.c, want) {
			continue
		}
		g.claim(pr.p...)
		fits++
	}
	if fits == 0 {
		return errNoFit(`the Enum values' JSON type for a scalar MarshalJSON type`)
	}
	return nil
}
