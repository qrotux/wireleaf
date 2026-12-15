package compat

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/swaggest/jsonschema-go"

	"github.com/qrotux/wireleaf/internal/corpus"
)

// TestTagDialectCoversEngineTags pins corpus.DialectKeys, the reflector's tag
// dialect, to swaggest's: every scalar field of jsonschema.Schema, named by
// lower-casing its first letter, in field order.
func TestTagDialectCoversEngineTags(t *testing.T) {
	scalar := map[reflect.Type]bool{}
	for _, v := range []any{"", new(string), int64(0), new(int64), float64(0), new(float64), false, new(bool)} {
		scalar[reflect.TypeOf(v)] = true
	}
	var want []string
	st := reflect.TypeFor[jsonschema.Schema]()
	for i := range st.NumField() {
		if f := st.Field(i); scalar[f.Type] {
			want = append(want, strings.ToLower(f.Name[:1])+f.Name[1:])
		}
	}
	if !slices.Equal(corpus.DialectKeys, want) {
		t.Errorf("dialect keys:\n got  %v\n want %v", corpus.DialectKeys, want)
	}
}
