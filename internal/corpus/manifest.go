package corpus

// DialectKeys are swaggest/jsonschema-go v0.3.79's scalar Schema keys in field order, the tag dialect the reflector reads.
var DialectKeys = []string{
	"iD", "schema", "ref", "comment", "title", "description",
	"readOnly", "writeOnly", "deprecated",
	"multipleOf", "maximum", "exclusiveMaximum", "minimum", "exclusiveMinimum",
	"maxLength", "minLength", "pattern", "maxItems", "minItems", "uniqueItems",
	"maxProperties", "minProperties", "format", "contentMediaType", "contentEncoding",
}
