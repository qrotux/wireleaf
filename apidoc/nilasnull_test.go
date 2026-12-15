package apidoc

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

type nilAsNullJSON []string

func (nilAsNullJSON) MarshalJSON() ([]byte, error) { return []byte(`[]`), nil }

type nilAsNullText []string

func (t nilAsNullText) MarshalText() ([]byte, error) { return []byte(strings.Join(t, ",")), nil }

type nilAsNullTags []string

type nilAsNullFixture struct {
	Slice     []int          `json:"slice"`
	OmitEmpty []int          `json:"omitEmpty,omitempty"`
	OmitZero  []int          `json:"omitZero,omitzero"`
	Map       map[string]int `json:"map"`
	Bytes     []byte         `json:"bytes"`
	PtrSlice  *[]int         `json:"ptrSlice"`
	Array     [3]int         `json:"array"`
	JSON      nilAsNullJSON  `json:"json"`
	Text      nilAsNullText  `json:"text"`
	Struct    struct {
		N int `json:"n"`
	} `json:"struct"`
	Tags nilAsNullTags `json:"tags"`
}

type nilAsNullPtrJSON []string

func (*nilAsNullPtrJSON) MarshalJSON() ([]byte, error) { return []byte(`[]`), nil }

type nilAsNullAppender []string

func (t nilAsNullAppender) AppendText(b []byte) ([]byte, error) {
	return append(b, strings.Join(t, ",")...), nil
}

type nilAsNullJSONTo []string

func (nilAsNullJSONTo) MarshalJSONTo() {}

// Kept out of the oracle: a nil value of each type marshals as null, PtrJSON when
// the struct is not addressable, Appender under the v1 encoder, and JSONTo under
// both encoders since its MarshalJSONTo signature does not match. NilAsNull
// leaves all three to the base by design.
type nilAsNullCodecFixture struct {
	PtrJSON  nilAsNullPtrJSON  `json:"ptrJSON"`
	Appender nilAsNullAppender `json:"appender"`
	JSONTo   nilAsNullJSONTo   `json:"jsonTo"`
}

func nilAsNullField(t *testing.T, name string) reflect.StructField {
	t.Helper()
	for _, ty := range []reflect.Type{reflect.TypeFor[nilAsNullFixture](), reflect.TypeFor[nilAsNullCodecFixture]()} {
		if f, ok := ty.FieldByName(name); ok {
			return f
		}
	}
	t.Fatalf("no field %s", name)
	return reflect.StructField{}
}

func TestNilAsNullVerdicts(t *testing.T) {
	overDefault := map[string]Verdict{
		"Slice": VerdictNull, "OmitEmpty": VerdictOptional, "OmitZero": VerdictOptional,
		"Map": VerdictNull, "Bytes": VerdictNull, "PtrSlice": VerdictNull,
		"Array": VerdictPlain, "JSON": VerdictPlain, "Text": VerdictPlain,
		"Struct": VerdictPlain, "Tags": VerdictNull,
		"PtrJSON": VerdictPlain, "Appender": VerdictPlain, "JSONTo": VerdictPlain,
	}
	overPlain := map[string]Verdict{
		"Slice": VerdictNull, "OmitEmpty": VerdictPlain, "OmitZero": VerdictPlain,
		"Map": VerdictNull, "Bytes": VerdictNull, "PtrSlice": VerdictPlain,
		"Array": VerdictPlain, "JSON": VerdictPlain, "Text": VerdictPlain,
		"Struct": VerdictPlain, "Tags": VerdictNull,
		"PtrJSON": VerdictPlain, "Appender": VerdictPlain, "JSONTo": VerdictPlain,
	}
	allPlain := func(reflect.StructField) Verdict { return VerdictPlain }
	sliceOptional := func(f reflect.StructField) Verdict {
		if f.Name == "Slice" {
			return VerdictOptional
		}
		return DefaultNullability(f)
	}
	policies := []struct {
		name   string
		policy NullabilityPolicy
		want   map[string]Verdict
	}{
		{"default base", NilAsNull(DefaultNullability), overDefault},
		{"nil base", NilAsNull(nil), overDefault},
		{"all-plain base", NilAsNull(allPlain), overPlain},
		{"optional base", NilAsNull(sliceOptional), map[string]Verdict{"Slice": VerdictOptional, "Map": VerdictNull}},
	}
	for _, p := range policies {
		for name, want := range p.want {
			if got := p.policy(nilAsNullField(t, name)); got != want {
				t.Errorf("%s: %s: got %v want %v", p.name, name, got, want)
			}
		}
	}
}

// Pins NilAsNull to the bytes encoding/json writes for a zero value: Null is
// present as null, Optional is absent, Plain is present and not null.
func TestNilAsNullMatchesEncodingJSON(t *testing.T) {
	b, err := json.Marshal(nilAsNullFixture{})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	policy := NilAsNull(nil)
	ty := reflect.TypeFor[nilAsNullFixture]()
	for i := range ty.NumField() {
		f := ty.Field(i)
		key, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		raw, present := got[key]
		seen := VerdictPlain
		switch {
		case !present:
			seen = VerdictOptional
		case string(raw) == "null":
			seen = VerdictNull
		}
		if v := policy(f); v != seen {
			t.Errorf("%s: verdict %v, marshalled %s as %v", f.Name, v, b, seen)
		}
	}
}
