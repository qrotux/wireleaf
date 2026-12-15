package corpus

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func TestCasesNamesUnique(t *testing.T) {
	if len(Cases) == 0 {
		t.Fatal("Cases is empty")
	}
	seen := map[string]bool{}
	for i, c := range Cases {
		if c.Name == "" || c.Group == "" {
			t.Errorf("case %d: empty Name or Group: %+v", i, c)
		}
		if seen[c.Name] {
			t.Errorf("duplicate name %q", c.Name)
		}
		seen[c.Name] = true
		if i > 0 && Cases[i-1].Name >= c.Name {
			t.Errorf("%q is not after %q: Cases must be sorted by Name", c.Name, Cases[i-1].Name)
		}
	}
}

// noSamples are the cases json.Marshal gives no portable bytes for: TgChan
// fails on every implementation, BadTag's key depends on it.
var noSamples = map[string]bool{"BadTag": true, "TgChan": true}

// anyJSON are the cases whose promoted MarshalJSON writes any valid JSON value,
// so no bytes are impossible for them.
var anyJSON = map[string]bool{"ERaw": true, "IfaceEmb": true}

func TestCasesSamplesMarshal(t *testing.T) {
	for _, c := range Cases {
		if c.T == nil {
			t.Errorf("%s: nil T", c.Name)
			continue
		}
		if got := len(c.Samples) == 0; got != noSamples[c.Name] {
			t.Errorf("%s: no samples = %v, want %v", c.Name, got, noSamples[c.Name])
		}
		for i, s := range c.Samples {
			if got := reflect.TypeOf(s); got != c.T && got != reflect.PointerTo(c.T) {
				t.Errorf("%s sample %d: type %v, want %v or its pointer", c.Name, i, got, c.T)
			}
			if _, err := json.Marshal(s); err != nil {
				t.Errorf("%s sample %d: %v", c.Name, i, err)
			}
		}
	}
}

func TestCasesHaveNever(t *testing.T) {
	for _, c := range Cases {
		if got := len(c.Never) == 0; got != anyJSON[c.Name] {
			t.Errorf("%s: no Never bytes = %v, want %v", c.Name, got, anyJSON[c.Name])
		}
		if len(c.NeverClosed) > 0 && !slices.Contains(c.Never, `[]`) {
			t.Errorf("%s: the root writes an object, but [] is not a Never", c.Name)
		}
		// A by-value sample is also marshalled through a pointer, which reaches
		// pointer-receiver codecs, so a Never cannot hide one of their forms.
		var written [][]byte
		for _, s := range c.Samples {
			forms := []any{s}
			if v := reflect.ValueOf(s); v.Type() == c.T {
				p := reflect.New(c.T)
				p.Elem().Set(v)
				forms = append(forms, p.Interface())
			}
			for _, f := range forms {
				b, err := json.Marshal(f)
				if err != nil {
					t.Fatalf("%s: %v", c.Name, err)
				}
				written = append(written, b)
			}
		}
		for _, n := range slices.Concat(c.Never, c.NeverClosed) {
			if !json.Valid([]byte(n)) {
				t.Errorf("%s: %q is not valid JSON", c.Name, n)
			}
			for _, w := range written {
				if bytes.Equal([]byte(n), w) {
					t.Errorf("%s: %q is a marshalled sample", c.Name, n)
				}
			}
		}
		for _, n := range c.NeverClosed {
			var m map[string]json.RawMessage
			if err := json.Unmarshal([]byte(n), &m); err != nil {
				t.Errorf("%s: NeverClosed %q is not an object: %v", c.Name, n, err)
			}
		}
	}
}

// A root writes objects for all its samples or for none, and only an
// object-writing root has NeverClosed bytes.
func TestNeverClosedExactlyForObjectRoots(t *testing.T) {
	for _, c := range Cases {
		objects := 0
		for _, s := range c.Samples {
			if b, _ := json.Marshal(s); bytes.HasPrefix(b, []byte("{")) {
				objects++
			}
		}
		if objects != 0 && objects != len(c.Samples) {
			t.Errorf("%s: %d of %d samples write an object", c.Name, objects, len(c.Samples))
		}
		if got := len(c.NeverClosed) > 0; got != (objects > 0) {
			t.Errorf("%s: NeverClosed present = %v, but object samples = %d", c.Name, got, objects)
		}
	}
}

func TestFind(t *testing.T) {
	c, ok := Find("PStr")
	if !ok || c.Name != "PStr" {
		t.Fatalf("Find(PStr) = %v, %v", c.Name, ok)
	}
	if _, ok := Find("NoSuchShape"); ok {
		t.Fatal("Find(NoSuchShape) found a case")
	}
}

func TestAddedShapesPresent(t *testing.T) {
	for _, name := range []string{
		"Tg", "TgChan", "IfaceMethods", "InlineCycle", "Wrap", "VTField", "VTRoot", "IfaceFields",
		"RefDesc", "RefDescRoot", "BlankTags", "InlineEnum", "BadTag", "AppendOnly",
		"PTField", "PTElem", "PTMapValue", "PTRoot", "MixedField", "MixedMapValue",
		"StringEnum", "PtrPort", "StatusEnum", "PTUField", "TemplateCycle",
		"EnumOldLevel", "EnumOldBlob", "EnumOldMixedMap", "UnmarshalTextOnly", "GenericHolder",
		"NamedBytes", "BigIntForms", "PTUMapValue", "NumField",
		"ERaw", "EAL", "EMJ", "SymEmb", "UEmb", "OMEmb", "PAEmb", "NestA", "OwnM", "AliasU",
		"MoneyEmb", "IfaceEmb", "SE", "OwnS", "MOEmb",
		"hk-O1", "hk-O2", "hk-N1", "hk-N2", "hk-D1", "hk-D2", "hk-R1", "hk-R2", "hk-R2P",
		"hk-NE1", "hk-NE2", "hk-T1", "hk-T2", "hk-Any1", "hk-Any2", "hk-All1", "hk-All2",
		"hk-Not1", "hk-Not2",
	} {
		if _, ok := Find(name); !ok {
			t.Errorf("Find(%q): no such case", name)
		}
	}
}
