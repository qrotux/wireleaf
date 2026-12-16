package reflector

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/qrotux/wireleaf/apidoc"
)

// ComponentName returns the component name of t, after its pointers and
// without an override: its Go type name, sanitised for a generic
// instantiation (Page[pkg.Leaf] is PageLeaf), or "" for an unnamed type or a
// pointer cycle such as type P *P.
func ComponentName(t reflect.Type) string {
	if _, ok := derefLoops(t); ok {
		return ""
	}
	t = apidoc.DerefType(t)
	if t == nil {
		return ""
	}
	name := t.Name()
	if !strings.Contains(name, "[") {
		return name
	}
	return sanitiseGenericName(name)
}

// sanitiseGenericName folds a generic instantiation's reflect name into the
// component-name alphabet: a pointer becomes Ptr and a slice List, every
// package qualifier goes, then each run of letters, digits and _ becomes one
// piece with an ASCII first letter upper-cased. A letter or digit outside
// ASCII stays as written, so checkNames refuses the name instead of two types
// sharing it: unicode.ToUpper folds ı onto I and ſ onto S.
func sanitiseGenericName(name string) string {
	// Without the tokens Page[Leaf], Page[*Leaf] and Page[[]Leaf] share one
	// name. Only a slice writes "[]": a type-argument list or an array length
	// never closes right after it opens.
	name = strings.NewReplacer("[]", " List ", "*", " Ptr ").Replace(name)
	var b strings.Builder
	for _, tok := range strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune("[],* ", r) }) {
		// The qualifier ends at the last dot before an identifier, so the dots
		// of a path such as gopkg.in/yaml.v3.Node all go with it.
		for i := strings.LastIndexByte(tok, '.'); i >= 0; i = strings.LastIndexByte(tok[:i], '.') {
			if r, _ := utf8.DecodeRuneInString(tok[i+1:]); r == '_' || unicode.IsLetter(r) {
				tok = tok[i+1:]
				break
			}
		}
		for _, piece := range strings.FieldsFunc(tok, func(r rune) bool {
			return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}) {
			if r := piece[0]; 'a' <= r && r <= 'z' {
				b.WriteByte(r - 'a' + 'A')
				piece = piece[1:]
			}
			b.WriteString(piece)
		}
	}
	return b.String()
}

// name is the component name of t in this call.
func (w *walker) name(t reflect.Type) string {
	if n, ok := w.overrides[t]; ok && n != "" {
		return n
	}
	return ComponentName(t)
}

// checkNames refuses a claimed name outside the OpenAPI component-key
// alphabet, and two different types claiming one name, since one component
// would silently stand for two shapes. Every emitted definition claims its
// name, and so does every reached type with an override.
func (w *walker) checkNames() error {
	claims := map[string][]reflect.Type{}
	claim := func(name string, t reflect.Type) {
		if !slices.Contains(claims[name], t) {
			claims[name] = append(claims[name], t)
		}
	}
	for t, d := range w.defs {
		if d.emitted() {
			claim(w.name(t), t)
		}
	}
	for t := range w.reached {
		if n := w.overrides[t]; n != "" {
			claim(n, t)
		}
	}
	names := slices.Sorted(maps.Keys(claims))
	key := func(t reflect.Type) string { return t.PkgPath() + "." + t.Name() }
	for _, name := range names {
		slices.SortFunc(claims[name], func(a, b reflect.Type) int { return strings.Compare(key(a), key(b)) })
	}
	for _, name := range names {
		if err := apidoc.ValidateComponentName(name); err != nil {
			return nameRefusal(claims[name][0], err)
		}
	}
	for _, name := range names {
		if ts := claims[name]; len(ts) > 1 {
			return fmt.Errorf("reflector: component name %q claimed by both %v and %v; use ReflectComponents' overrides to give one of them a distinct component name", name, ts[0], ts[1])
		}
	}
	return nil
}

// nameRefusal is the error for type t claiming a name ValidateComponentName
// refuses with err.
func nameRefusal(t reflect.Type, err error) error {
	return fmt.Errorf("reflector: type %v: %w; give the type a valid component name through ReflectComponents' overrides or a Components.RegisterType binding", t, err)
}
