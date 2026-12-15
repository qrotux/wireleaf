package apidoc_test

import (
	"fmt"
	"reflect"

	"github.com/qrotux/wireleaf/apidoc"
)

func ExampleNilAsNull() {
	type Post struct {
		Tags    []string          `json:"tags"`
		Authors []string          `json:"authors,omitempty"`
		Meta    map[string]string `json:"meta"`
	}
	names := map[apidoc.Verdict]string{
		apidoc.VerdictPlain:        "plain",
		apidoc.VerdictOptional:     "optional",
		apidoc.VerdictNull:         "null",
		apidoc.VerdictOptionalNull: "optional, null",
	}
	policy := apidoc.NilAsNull(nil)
	ty := reflect.TypeFor[Post]()
	for i := range ty.NumField() {
		f := ty.Field(i)
		fmt.Printf("%s: %s -> %s\n", f.Name, names[apidoc.DefaultNullability(f)], names[policy(f)])
	}
	// Output:
	// Tags: plain -> null
	// Authors: optional -> optional
	// Meta: plain -> null
}
