package reflector

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/qrotux/wireleaf/apidoc"
)

// uuidString and dateString are the As types of library types written as a
// uuid or a date string; fixedSchema describes them, inline at every reach.
type (
	uuidString string
	dateString string
)

var (
	uuidStringType = reflect.TypeFor[uuidString]()
	dateStringType = reflect.TypeFor[dateString]()
)

// table holds the built-in substitutes of library types, keyed by
// PkgPath()+"."+Name(); a type that declares its own schema overrides its row.
// Known writes outside their row: pgtype.Numeric's NaN and infinities, the
// infinities of pgtype's Timestamptz and Date, and a Decimal or NullDecimal
// under decimal.MarshalJSONWithoutQuotes.
var table = builtinTable()

func builtinTable() map[string]Substitute {
	var (
		str = reflect.TypeFor[string]()
		i16 = reflect.TypeFor[int16]()
		i32 = reflect.TypeFor[int32]()
		i64 = reflect.TypeFor[int64]()
		f64 = reflect.TypeFor[float64]()
		bln = reflect.TypeFor[bool]()
	)
	null := func(as reflect.Type) Substitute { return Substitute{As: as, Null: true} }
	t := map[string]Substitute{
		"github.com/jackc/pgx/v5/pgtype.Text":        null(str),
		"github.com/jackc/pgx/v5/pgtype.Bool":        null(bln),
		"github.com/jackc/pgx/v5/pgtype.Int2":        null(i16),
		"github.com/jackc/pgx/v5/pgtype.Int4":        null(i32),
		"github.com/jackc/pgx/v5/pgtype.Int8":        null(i64),
		"github.com/jackc/pgx/v5/pgtype.Uint32":      null(reflect.TypeFor[uint32]()),
		"github.com/jackc/pgx/v5/pgtype.Float4":      null(f64),
		"github.com/jackc/pgx/v5/pgtype.Float8":      null(f64),
		"github.com/jackc/pgx/v5/pgtype.Numeric":     null(f64),
		"github.com/jackc/pgx/v5/pgtype.Timestamptz": null(timeType),
		// Timestamp writes no zone, so its text is not an RFC 3339 date-time.
		"github.com/jackc/pgx/v5/pgtype.Timestamp":  null(str),
		"github.com/jackc/pgx/v5/pgtype.Date":       null(dateStringType),
		"github.com/jackc/pgx/v5/pgtype.UUID":       null(uuidStringType),
		"github.com/google/uuid.NullUUID":           null(uuidStringType),
		"github.com/gofrs/uuid.NullUUID":            null(uuidStringType),
		"github.com/gofrs/uuid/v5.NullUUID":         null(uuidStringType),
		"github.com/shopspring/decimal.Decimal":     {As: str},
		"github.com/shopspring/decimal.NullDecimal": null(str),
		"gorm.io/gorm.DeletedAt":                    null(timeType),
		"gorm.io/datatypes.JSON":                    {As: reflect.TypeFor[any]()},
		// datatypes.Date writes a full RFC 3339 date-time, not a date.
		"gorm.io/datatypes.Date": {As: timeType},
		"gorm.io/datatypes.Time": {As: str},
		"gorm.io/datatypes.URL":  {As: str},
	}
	for _, p := range []string{"github.com/guregu/null/v6", "github.com/guregu/null/v5", "gopkg.in/guregu/null.v4", "github.com/guregu/null"} {
		t[p+".String"] = null(str)
		t[p+".Int"] = null(i64)
		t[p+".Float"] = null(f64)
		t[p+".Bool"] = null(bln)
		t[p+".Time"] = null(timeType)
	}
	for _, p := range []string{"github.com/guregu/null/v6", "github.com/guregu/null/v5"} {
		t[p+".Int16"] = null(i16)
		t[p+".Int32"] = null(i32)
		t[p+".Byte"] = null(reflect.TypeFor[uint8]())
	}
	return t
}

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

// enter marks t's As, when t is substituted, as walked inline until leave
// runs. Met there again with no definition built between, t is refused: an
// inline As holding its own key has no $ref to cut the recursion. The census
// records the refusal and cuts the reach with a nil leave, walking on, since
// a cycle it finds later may make a type on the way a definition.
func (w *walker) enter(t reflect.Type, path string) (leave func(), err error) {
	// A struct's fields are checked in object; this catches the reaches of an
	// element, a template value and an As before anything dereferences them.
	if t.Kind() == reflect.Pointer {
		if c, ok := pointerCycle(t); ok {
			return nil, pointerCycleErr(path, c)
		}
	}
	k := apidoc.DerefType(t)
	s, ok := w.substituteOf(k)
	if !ok {
		return func() {}, nil
	}
	if w.inlining[k] {
		err := fmt.Errorf("reflector: Substitutes[%s]: As %s reaches the key again without a named type; name the recursive part", substituteName(k), s.As)
		if !w.census() {
			return nil, err
		}
		if w.refused == nil {
			w.refused = err
		}
		return nil, nil
	}
	if w.inlining == nil {
		w.inlining = map[reflect.Type]bool{}
	}
	m := w.inlining
	m[k] = true
	return func() { delete(m, k) }, nil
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
	if c, ok := derefLoops(t); ok {
		s, ok := subs[c]
		return s, ok
	}
	t = apidoc.DerefType(t)
	if t == nil {
		return Substitute{}, false
	}
	if s, ok := subs[t]; ok {
		return s, true
	}
	if t.Name() == "" {
		return Substitute{}, false
	}
	s, ok := table[t.PkgPath()+"."+t.Name()]
	if !ok || declares(t) {
		return Substitute{}, false
	}
	return s, true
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
		// A cycle key, which DerefType cannot normalize, is keyed by its
		// cycle's first named type, at the depth of the steps to it, for the
		// validation to refuse.
		var t reflect.Type
		n := 0
		c, cyc := derefLoops(k)
		if cyc {
			for t = k; t != c; t = t.Elem() {
				n++
			}
		} else {
			t = apidoc.DerefType(k)
			if k != nil {
				n = pointers(k)
			}
		}
		if prev, ok := out[t]; ok {
			// A cycle key is refused whatever its entry.
			if prev != s && !cyc {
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
	_, loops := derefLoops(k)
	switch {
	case dup:
		return "given twice through pointers with different entries"
	case loops:
		return "the key reaches itself through pointers and unnamed slices, arrays or maps only, so no named type is left to describe; key a named, non-pointer type"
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
