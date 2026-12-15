package corpus

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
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
		// Every sample is marshalled both by value and through a pointer, which
		// write differently for pointer-receiver codecs; a Never equal to either
		// form is rejected.
		var written [][]byte
		for _, s := range c.Samples {
			forms := []any{s}
			if v := reflect.ValueOf(s); v.Type() == c.T {
				p := reflect.New(c.T)
				p.Elem().Set(v)
				forms = append(forms, p.Interface())
			} else {
				forms = append(forms, v.Elem().Interface())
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
		"RefDesc", "RefDescRoot", "BlankTags", "NestedElemTag", "AnonElemAnno", "InlineEnum", "BadTag", "AppendOnly",
		"PTField", "PTElem", "PTMapValue", "PTRoot", "MixedField", "MixedMapValue",
		"StringEnum", "PtrPort", "StatusEnum", "PTUField", "TemplateCycle",
		"EnumOldLevel", "EnumOldBlob", "EnumOldMixedMap", "UnmarshalTextOnly", "GenericHolder",
		"EnumColorField", "EnumStringCode", "EnumSplitTone",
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

// flipAndBlankCases are the tag-matrix additions after the numbered cases;
// manifests key on these exact names.
var flipAndBlankCases = []string{
	"Blank_additionalProperties_Embed", "Blank_additionalProperties_Plain",
	"Blank_maxProperties_Embed", "Blank_maxProperties_Plain",
	"Blank_minProperties_Embed", "Blank_minProperties_Plain",

	"Flip_bytes_const_Blob", "Flip_bytes_default_Blob", "Flip_bytes_enum_Blob",
	"Flip_bytes_example_Blob", "Flip_bytes_examples_Blob", "Flip_bytes_itemsMinimum_Blob",
	"Flip_bytes_maxItems_Blob", "Flip_bytes_minItems_Blob", "Flip_bytes_none_Blob",
	"Flip_bytes_title_Blob", "Flip_bytes_uniqueItems_Blob",

	"Flip_bytes_const_MyBytes", "Flip_bytes_default_MyBytes", "Flip_bytes_enum_MyBytes",
	"Flip_bytes_example_MyBytes", "Flip_bytes_examples_MyBytes", "Flip_bytes_itemsMinimum_MyBytes",
	"Flip_bytes_maxItems_MyBytes", "Flip_bytes_minItems_MyBytes", "Flip_bytes_none_MyBytes",
	"Flip_bytes_title_MyBytes", "Flip_bytes_uniqueItems_MyBytes",

	"Flip_mapvalue_aConst_BigIntMap", "Flip_mapvalue_aDefault_BigIntMap", "Flip_mapvalue_aEnum_BigIntMap",
	"Flip_mapvalue_aExample_BigIntMap", "Flip_mapvalue_aExamples_BigIntMap", "Flip_mapvalue_aFormat_BigIntMap",
	"Flip_mapvalue_aMaxLength_BigIntMap", "Flip_mapvalue_aMinLength_BigIntMap", "Flip_mapvalue_aPattern_BigIntMap",
	"Flip_mapvalue_aTitle_BigIntMap", "Flip_mapvalue_none_BigIntMap",

	"Flip_mapvalue_aConst_MixedMap", "Flip_mapvalue_aDefault_MixedMap", "Flip_mapvalue_aEnum_MixedMap",
	"Flip_mapvalue_aExample_MixedMap", "Flip_mapvalue_aExamples_MixedMap", "Flip_mapvalue_aMaxProperties_MixedMap",
	"Flip_mapvalue_aMinProperties_MixedMap", "Flip_mapvalue_aTitle_MixedMap", "Flip_mapvalue_aaMinimum_MixedMap",
	"Flip_mapvalue_none_MixedMap",

	"Flip_mapvalue_aConst_PTUMap", "Flip_mapvalue_aDefault_PTUMap", "Flip_mapvalue_aEnum_PTUMap",
	"Flip_mapvalue_aExample_PTUMap", "Flip_mapvalue_aExamples_PTUMap", "Flip_mapvalue_aFormat_PTUMap",
	"Flip_mapvalue_aMaxLength_PTUMap", "Flip_mapvalue_aMinLength_PTUMap", "Flip_mapvalue_aPattern_PTUMap",
	"Flip_mapvalue_aTitle_PTUMap", "Flip_mapvalue_none_PTUMap",

	"Flip_number_const_Number", "Flip_number_default_Number", "Flip_number_enum_Number",
	"Flip_number_example_Number", "Flip_number_examples_Number", "Flip_number_format_Number",
	"Flip_number_maxLength_Number", "Flip_number_minLength_Number", "Flip_number_none_Number",
	"Flip_number_pattern_Number", "Flip_number_title_Number",

	"Flip_text_const_Level", "Flip_text_default_Level", "Flip_text_enum_Level",
	"Flip_text_example_Level", "Flip_text_examples_Level", "Flip_text_exclusiveMaximum_Level",
	"Flip_text_exclusiveMinimum_Level", "Flip_text_maximum_Level", "Flip_text_minimum_Level",
	"Flip_text_multipleOf_Level", "Flip_text_none_Level", "Flip_text_title_Level",

	"Flip_text_aMinimum_VT", "Flip_text_const_VT", "Flip_text_default_VT",
	"Flip_text_enum_VT", "Flip_text_example_VT", "Flip_text_examples_VT",
	"Flip_text_maxProperties_VT", "Flip_text_minProperties_VT", "Flip_text_none_VT",
	"Flip_text_title_VT",
}

// The numbered cases come first in their order, then the additions sorted by
// name; a case's type carries its name, which the goldens key on.
func TestTagMatrixShape(t *testing.T) {
	const numbered = 450
	if got, want := len(TagMatrix), numbered+len(flipAndBlankCases); got != want {
		t.Fatalf("len(TagMatrix) = %d, want %d", got, want)
	}
	additions := slices.Sorted(slices.Values(flipAndBlankCases))
	seen := map[string]bool{}
	for i, c := range TagMatrix {
		if seen[c.Name] {
			t.Errorf("duplicate name %q", c.Name)
		}
		seen[c.Name] = true
		if c.T == nil || c.T.Name() != c.Name {
			t.Errorf("%s: type %v does not carry the case name", c.Name, c.T)
		}
		if i < numbered {
			if prefix := fmt.Sprintf("T%d_", i+1); !strings.HasPrefix(c.Name, prefix) {
				t.Errorf("case %d: %q does not start with %q", i, c.Name, prefix)
			}
		} else if want := additions[i-numbered]; c.Name != want {
			t.Errorf("case %d: %q, want %q", i, c.Name, want)
		}
	}
	for _, name := range []string{"T1_minimum_Str_", "T450_xext_Tm_"} {
		if !seen[name] {
			t.Errorf("no case %q", name)
		}
	}
}

// TestManifestFormat pins what both manifests' readers rely on: each
// (shape, config) is listed once across the two files, so routing a
// difference to one file is unambiguous. Shapes are not checked here, since
// some live outside this package.
func TestManifestFormat(t *testing.T) {
	files := map[string][]string{
		"flips-expected":         FlipSlugs,
		"newly-failing-expected": ErrorSlugs,
	}
	seen := map[[2]string]string{}
	for name, slugs := range files {
		lines, err := Manifest(name)
		if err != nil {
			t.Fatalf("Manifest(%q): %v", name, err)
		}
		if len(lines) == 0 {
			t.Errorf("%s: no lines", name)
		}
		for i, l := range lines {
			if l.Config != "*" && !slices.Contains(Configs, l.Config) {
				t.Errorf("%s: %s: unknown configuration %q", name, l.Shape, l.Config)
			}
			for j, s := range l.Slugs {
				if !slices.Contains(slugs, s) {
					t.Errorf("%s: %s %s: slug %q is not one of this file's slugs", name, l.Shape, l.Config, s)
				}
				if slices.Contains(l.Slugs[:j], s) {
					t.Errorf("%s: %s %s: slug %q repeated", name, l.Shape, l.Config, s)
				}
			}
			if i > 0 {
				p := lines[i-1]
				if c := strings.Compare(p.Shape, l.Shape); c > 0 || c == 0 && p.Config >= l.Config {
					t.Errorf("%s: %s %s is not after %s %s", name, l.Shape, l.Config, p.Shape, p.Config)
				}
			}
			configs := []string{l.Config}
			if l.Config == "*" {
				configs = Configs
			}
			for _, c := range configs {
				k := [2]string{l.Shape, c}
				if prev, ok := seen[k]; ok {
					t.Errorf("%s: %s %s is already listed in %s", name, l.Shape, c, prev)
				}
				seen[k] = name
			}
		}
	}
	for _, s := range FlipSlugs {
		if strings.HasPrefix(s, "err-") {
			t.Errorf("flip slug %q has the error prefix", s)
		}
	}
	for _, s := range ErrorSlugs {
		if !strings.HasPrefix(s, "err-") {
			t.Errorf("error slug %q lacks the err- prefix", s)
		}
	}
	if _, err := Manifest("no-such-manifest"); err == nil {
		t.Error("Manifest of an unknown name gave no error")
	}
}
