package compat

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// genCase is one generated holder: T, named Name, holds the Pool type at the
// Position, in a field f with the extra tag Tags, or as its embed.
type genCase struct {
	Name, Pool, Position, Tags string
	T                          reflect.Type
}

// TestGeneratedDifferential runs every generated holder through both engines
// in default and strict. Each difference must be a listed flip, confined to
// f's node and the pool type's own components, or an accepted new failure.
func TestGeneratedDifferential(t *testing.T) {
	if len(genCases) == 0 {
		t.Fatal("no generated cases")
	}
	for _, c := range configs {
		if c.Name != "default" && c.Name != "strict" {
			continue
		}
		for _, g := range genCases {
			roots := []reflect.Type{g.T}
			cur, ref := runBoth(c, roots)
			if ref != "error" && reflect.PointerTo(g.T).NumMethod() == 0 {
				for _, out := range []string{ref, cur} {
					if msg := holds(g, out); msg != "" {
						t.Errorf("%s %s (%s %s %s): %s", g.Name, c.Name, g.Pool, g.Position, g.Tags, msg)
					}
				}
			}
			if slug, ok := failSlug(g, c.Name); ok {
				if msg := fails(slug, cur); msg != "" {
					t.Errorf("%s %s (%s %s %s): %s", g.Name, c.Name, g.Pool, g.Position, g.Tags, msg)
				}
			}
			d, ok := routeDiff(g.Name, c, roots, cur, ref)
			if !ok {
				continue
			}
			if msg := judge(g, d); msg != "" {
				t.Errorf("%s (%s %s %s): %s\n%s", g.Name, g.Pool, g.Position, g.Tags, msg, d)
			}
		}
	}
}

// fails is empty when cur is the failure the accepted error slug names: a
// report for a StrictMarshalers label, an error otherwise. Checked for every
// case the slug covers, whether or not the reference differs.
func fails(slug, cur string) string {
	if strings.HasPrefix(slug, "err-strict-") {
		if !strings.HasPrefix(cur, "strict:") {
			return slug + " expects a report, got " + cur
		}
		return ""
	}
	if cur != "error" {
		return slug + " expects an error, got " + cur
	}
	return ""
}

// judge is empty when d is allowed: a newly failing case needs an accepted
// error, a flip a listed class, and only strict-report judges a report.
func judge(g genCase, d diffLine) string {
	if d.NewlyFailing {
		slug, ok := failSlug(g, d.Config)
		switch {
		case !ok:
			return "newly failing, and no accepted error covers it"
		case strings.HasPrefix(d.Cur, "strict:") != strings.HasPrefix(slug, "err-strict-"):
			// A report is accepted only as a report, an error only as an error.
			return "newly failing, but " + slug + " names the other kind of failure"
		}
		return ""
	}
	report := strings.HasPrefix(d.Ref, "strict:") || strings.HasPrefix(d.Cur, "strict:")
	config := d.Config
	if !report {
		// Neither engine reports, so the line compares what default compares.
		config = "default"
	}
	slug, ok := flipSlug(g, config)
	switch {
	case !ok:
		return "a flip no listed class covers"
	case report && slug != "strict-report":
		return "a report difference under " + slug
	case report || d.Ref == "error":
		return ""
	}
	return confined(g, d.Ref, d.Cur)
}

// holds is empty when out is not a schema, or holds g's component with the
// property f or, for an embed, the embedded type's properties.
func holds(g genCase, out string) string {
	if !strings.HasPrefix(out, "{") {
		return ""
	}
	var comps map[string]struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal([]byte(out), &comps); err != nil {
		return err.Error()
	}
	node, ok := comps[g.Name]
	if !ok {
		return "no component " + g.Name + " in " + out
	}
	for _, p := range holderProps(g) {
		if _, ok := node.Properties[p]; !ok {
			return "no property " + p + " in " + out
		}
	}
	return ""
}

// holderProps are the properties a method-less holder writes: f, or the
// embed's promoted fields, or the embedded non-struct under its type name.
func holderProps(g genCase) []string {
	f := g.T.Field(0)
	if g.Position != "embed" {
		return []string{"f"}
	}
	if f.Type.Kind() != reflect.Struct {
		return []string{f.Name}
	}
	var names []string
	for i := range f.Type.NumField() {
		sf := f.Type.Field(i)
		if !sf.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if name == "" {
			name = sf.Name
		}
		names = append(names, name)
	}
	return names
}

// confined is empty when ref and cur differ only inside g's property f (all
// of g's component for an embed) and in the pool type's own components.
func confined(g genCase, ref, cur string) string {
	var r, c map[string]json.RawMessage
	if err := json.Unmarshal([]byte(ref), &r); err != nil {
		return err.Error()
	}
	if err := json.Unmarshal([]byte(cur), &c); err != nil {
		return err.Error()
	}
	own := poolComponents(g)
	for name := range joinKeys(r, c) {
		switch {
		case slices.Contains(own, name), name == g.Name && g.Position == "embed":
		case name == g.Name:
			rf, err1 := withoutF(r[name])
			cf, err2 := withoutF(c[name])
			if err1 != nil || err2 != nil || !bytes.Equal(rf, cf) {
				return fmt.Sprintf("%s differs outside f", name)
			}
		case !bytes.Equal(r[name], c[name]):
			return fmt.Sprintf("component %s differs, and it is not the pool type's", name)
		}
	}
	return ""
}

func joinKeys(a, b map[string]json.RawMessage) map[string]bool {
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	return keys
}

// withoutF is a holder's component without its property f.
func withoutF(raw json.RawMessage) ([]byte, error) {
	var node map[string]json.RawMessage
	if err := json.Unmarshal(raw, &node); err != nil {
		return nil, err
	}
	var props map[string]json.RawMessage
	if err := json.Unmarshal(node["properties"], &props); err != nil {
		return nil, err
	}
	delete(props, "f")
	b, err := json.Marshal(props)
	if err != nil {
		return nil, err
	}
	node["properties"] = b
	return json.Marshal(node)
}

// poolComponents are the components the pool type's node may define: the
// type's own, and those its declared allOf references.
func poolComponents(g genCase) []string {
	t := g.T.Field(0).Type
	for t.Name() == "" && (t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map) {
		t = t.Elem()
	}
	if g.Pool == "AllS" {
		return []string{t.Name(), "Leaf2"}
	}
	return []string{t.Name()}
}
