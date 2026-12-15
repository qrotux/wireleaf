package reflector

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/qrotux/wireleaf/apidoc"
)

// table holds the built-in substitutes of library types, keyed by
// PkgPath()+"."+Name(); a type that declares its own schema overrides its row.
var table = map[string]Substitute{}

// SubstituteOf reports the substitute that describes t: its entry in
// Substitutes, else its built-in one unless t declares its own schema.
func (r *Reflector) SubstituteOf(t reflect.Type) (Substitute, bool) {
	var subs map[reflect.Type]Substitute
	if r != nil {
		subs, _ = normalizeSubstitutes(r.Substitutes)
	}
	return substituteIn(subs, t)
}

// substituteOf is SubstituteOf over the walker's validated entries.
func (w *walker) substituteOf(t reflect.Type) (Substitute, bool) {
	return substituteIn(w.subs, t)
}

// substituted is what a reach of t walks when t is substituted: As under t's
// pointers, with no live value, since val holds the substituted type. It is t
// and val otherwise.
func (w *walker) substituted(t reflect.Type, val reflect.Value) (reflect.Type, reflect.Value, Substitute, bool) {
	s, ok := w.substituteOf(t)
	if !ok {
		return t, val, Substitute{}, false
	}
	as := s.As
	for range pointers(t) {
		as = reflect.PointerTo(as)
	}
	return as, reflect.Value{}, s, true
}

// liftNull is v with null admitted, as a pointer the policy cannot see would
// make it; required-ness stays v's.
func liftNull(v apidoc.Verdict) apidoc.Verdict {
	switch v {
	case apidoc.VerdictPlain:
		return apidoc.VerdictNull
	case apidoc.VerdictOptional:
		return apidoc.VerdictOptionalNull
	}
	return v
}

// substituteIn is the substitute of t given the normalized consumer entries.
func substituteIn(subs map[reflect.Type]Substitute, t reflect.Type) (Substitute, bool) {
	t = apidoc.DerefType(t)
	if t == nil {
		return Substitute{}, false
	}
	if s, ok := subs[t]; ok {
		return s, true
	}
	if t.Name() == "" || declares(t) {
		return Substitute{}, false
	}
	s, ok := table[t.PkgPath()+"."+t.Name()]
	return s, ok
}

// normalizeSubstitutes keys m by apidoc.DerefType. dup holds the types given
// under several pointer depths with different entries; the entry kept for one
// is the one under the fewest pointers, so that an unvalidated lookup is
// deterministic.
func normalizeSubstitutes(m map[reflect.Type]Substitute) (out map[reflect.Type]Substitute, dup map[reflect.Type]bool) {
	if len(m) == 0 {
		return nil, nil
	}
	out = make(map[reflect.Type]Substitute, len(m))
	depth := make(map[reflect.Type]int, len(m))
	for k, s := range m {
		t, n := apidoc.DerefType(k), 0
		if k != nil {
			n = pointers(k)
		}
		if prev, ok := out[t]; ok {
			if prev != s {
				if dup == nil {
					dup = map[reflect.Type]bool{}
				}
				dup[t] = true
			}
			if depth[t] <= n {
				continue
			}
		}
		out[t], depth[t] = s, n
	}
	return out, dup
}

// substitutes is Substitutes normalized and validated, nil when empty. When
// several entries are refused, the error names the first by substituteName.
func (r *Reflector) substitutes() (map[reflect.Type]Substitute, error) {
	if r == nil {
		return nil, nil
	}
	subs, dup := normalizeSubstitutes(r.Substitutes)
	keys := slices.SortedFunc(maps.Keys(subs), func(a, b reflect.Type) int {
		return strings.Compare(substituteName(a), substituteName(b))
	})
	for _, k := range keys {
		if msg := substituteFault(subs, k, dup[k]); msg != "" {
			return nil, fmt.Errorf("reflector: Substitutes[%s]: %s", substituteName(k), msg)
		}
	}
	return subs, nil
}

// substituteFault is why the entry of k is refused, "" when it is not.
func substituteFault(subs map[reflect.Type]Substitute, k reflect.Type, dup bool) string {
	as := subs[k].As
	switch {
	case dup:
		return "given twice through pointers with different entries"
	case k == nil || k.Name() == "" || k.Kind() == reflect.Interface:
		return "the key must be a named, non-interface type"
	case as == nil:
		return "As is nil"
	case as == k:
		return "As is the key itself"
	case as.Kind() == reflect.Pointer:
		return fmt.Sprintf("As %s is a pointer; describe a null with Null", substituteName(as))
	}
	if _, ok := substituteIn(subs, as); ok {
		return fmt.Sprintf("As %s is itself substituted; chains are not supported", substituteName(as))
	}
	return ""
}

// substituteName names t in Substitutes errors: PkgPath()+"."+Name() for a
// named type with a package, String() otherwise.
func substituteName(t reflect.Type) string {
	switch {
	case t == nil:
		return "nil"
	case t.Name() != "" && t.PkgPath() != "":
		return t.PkgPath() + "." + t.Name()
	}
	return t.String()
}
