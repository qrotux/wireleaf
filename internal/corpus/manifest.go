package corpus

import (
	"embed"
	"fmt"
	"strings"
)

// The manifests are written by hand from the reflector's documented flip
// classes and accepted new errors, never from an engine run: their value is
// that they are independent of the output they judge.
//
//go:embed testdata/*.txt
var manifests embed.FS

// ManifestLine names a shape whose reflection is expected to differ from the
// reference engine's in one configuration, and the classes of that difference.
type ManifestLine struct {
	Shape, Config string
	Slugs         []string
}

// FlipSlugs are the classes of a listed flip, the slugs of flips-expected.
var FlipSlugs = []string{
	"text-marshaler-string",
	"map-value-mixed-receiver",
	"map-value-pointer-only",
	"json-number",
	"string-option",
	"shadowing-field",
	"exposer-behind-pointers",
	"hooks-behind-pointers",
	"shared-exposer-value",
	"tagged-unexported-embed",
	"byte-slice-base64",
	"generic-name",
	"trivial-root-component",
	"pointer-unsigned-inline",
	"strict-report",
	"template-cycle",
	"map-value-cycle",
	"value-reach-differs",
	"templates-disagree",
	"nested-element-field-tags",
	"anonymous-element-annotation",
	"marshaler-enum-type",
}

// ErrorSlugs are the accepted new failures, the slugs of newly-failing-expected.
var ErrorSlugs = []string{
	"err-items-named-collection",
	"err-swaggest-struct",
	"err-embed-reference",
	"err-map-key",
	"err-strict-pointer-receiver",
	"err-generic-collision",
	"err-trivial-root-collision",
	"err-items-component-element",
	"err-string-option-validation",
	"err-strict-map-value",
	"err-flipped-constraint",
	"err-tagged-embed-contents",
	"err-enum-value-type",
	"err-enum-mixed-types",
}

// Configs are the differential's configurations; "*" in a manifest stands for all of them.
var Configs = []string{"default", "strict", "close", "nullpolicy", "order"}

// DialectKeys are swaggest/jsonschema-go v0.3.79's scalar Schema keys in field order, the tag dialect the reflector reads.
var DialectKeys = []string{
	"iD", "schema", "ref", "comment", "title", "description",
	"readOnly", "writeOnly", "deprecated",
	"multipleOf", "maximum", "exclusiveMaximum", "minimum", "exclusiveMinimum",
	"maxLength", "minLength", "pattern", "maxItems", "minItems", "uniqueItems",
	"maxProperties", "minProperties", "format", "contentMediaType", "contentEncoding",
}

// Manifest parses the embedded manifest name, "flips-expected" or
// "newly-failing-expected": one `<shape>\t<config|*>\t<slug>[,<slug>…]` per
// line, `#` lines and blank lines skipped.
func Manifest(name string) ([]ManifestLine, error) {
	if name != "flips-expected" && name != "newly-failing-expected" {
		return nil, fmt.Errorf("corpus: no manifest %q", name)
	}
	raw, err := manifests.ReadFile("testdata/" + name + ".txt")
	if err != nil {
		return nil, err
	}
	var out []ManifestLine
	for i, line := range strings.Split(string(raw), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 || f[0] == "" || f[1] == "" || f[2] == "" {
			return nil, fmt.Errorf("corpus: %s:%d: %q: want <shape>\\t<config>\\t<slugs>", name, i+1, line)
		}
		slugs := strings.Split(f[2], ",")
		for _, s := range slugs {
			if s == "" {
				return nil, fmt.Errorf("corpus: %s:%d: %q: empty slug", name, i+1, line)
			}
		}
		out = append(out, ManifestLine{Shape: f[0], Config: f[1], Slugs: slugs})
	}
	return out, nil
}
