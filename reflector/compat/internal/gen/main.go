// Command gen writes the generated differential's holder types to standard
// output: one type G<n> per pool type, position and tag set, holding the pool
// type in a field f or as its embed. Run it from reflector/compat:
//
//	go run ./internal/gen > generated_holders_test.go
package main

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"strconv"
)

// pool is a type the holders place. node is the JSON type of the reference
// engine's schema for it, and value a JSON value of that type, so every value
// tag fits the node the tag was written against.
type pool struct {
	name, expr  string
	node, value string
	// embeddable is false for an unnamed type and for a predeclared one, whose
	// embed encoding/json skips as unexported.
	embeddable bool
}

var pools = []pool{
	{"string", "string", "string", `"a"`, false},
	{"int", "int", "integer", `1`, false},
	{"float64", "float64", "number", `1.5`, false},
	{"bool", "bool", "boolean", `true`, false},
	{"[]string", "[]string", "array", `["a"]`, false},
	{"map[string]int", "map[string]int", "object", `{"k":1}`, false},
	{"StrList", "corpus.StrList", "array", `["a"]`, true},
	{"Leaf", "corpus.Leaf", "object", `{"a":1}`, true},
	{"Port", "corpus.Port", "integer", `1`, true},
	{"Level", "corpus.Level", "integer", `1`, true},
	{"VT", "corpus.VT", "object", `{"N":1}`, true},
	{"PT", "corpus.PT", "object", `{"N":1}`, true},
	{"PTU", "corpus.PTU", "string", `"a"`, true},
	{"Mixed", "corpus.Mixed", "object", `{"N":1}`, true},
	{"big.Int", "big.Int", "string", `"a"`, true},
	{"json.Number", "json.Number", "string", `"a"`, true},
	{"MyByte", "corpus.MyByte", "integer", `1`, true},
	{"Blob", "corpus.Blob", "array", `[1,2]`, true},
	{"Status", "corpus.Status", "string", `"a"`, true},
	{"XS", "corpus.XS", "string", `"a"`, true},
	{"OneS", "corpus.OneS", "string", `"a"`, true},
	{"EnumS", "corpus.EnumS", "string", `"a"`, true},
	{"DescS", "corpus.DescS", "string", `"a"`, true},
	{"NE", "corpus.NE", "string", `"a"`, true},
	{"TS", "corpus.TS", "string", `"a"`, true},
	{"AnyS", "corpus.AnyS", "string", `"a"`, true},
	{"AllS", "corpus.AllS", "object", `{"A":1}`, true},
	{"NotS", "corpus.NotS", "object", `{"a":1}`, true},
	{"IEnum", "corpus.IEnum", "string", `"a"`, true},
	{"RefDesc", "corpus.RefDesc", "object", `{"a":1}`, true},
	{"LevelEnum", "corpus.LevelEnum", "integer", `1`, true},
	{"BlobEnum", "corpus.BlobEnum", "array", `[1,2]`, true},
	{"MixedInt", "corpus.MixedInt", "integer", `1`, true},
	{"PrepFlip", "PrepFlipText", "object", `{"n":1}`, true},
}

type position struct {
	name, prefix string
	typ          func(string) string
}

var positions = []position{
	{"field", "", func(t string) string { return t }},
	{"*", "", func(t string) string { return "*" + t }},
	{"**", "", func(t string) string { return "**" + t }},
	{"slice", "items.", func(t string) string { return "[]" + t }},
	{"array", "items.", func(t string) string { return "[2]" + t }},
	{"map", "additionalProperties.", func(t string) string { return "map[string]" + t }},
	{"embed", "", nil},
}

// keys are the tag matrix's keys, in its order, with the values it uses for
// the keys whose value does not depend on the node.
var keys = []struct{ key, value string }{
	{"minimum", "1"}, {"maximum", "9"}, {"exclusiveMinimum", "1"}, {"exclusiveMaximum", "9"},
	{"multipleOf", "2"}, {"minLength", "1"}, {"maxLength", "9"}, {"pattern", "^a"},
	{"format", "email"}, {"title", "T"}, {"description", "D"}, {"doc", "D"},
	{"enum", ""}, {"const", ""}, {"default", ""}, {"example", ""}, {"examples", ""},
	{"readOnly", "true"}, {"writeOnly", "true"}, {"deprecated", "true"},
	{"minItems", "1"}, {"maxItems", "9"}, {"uniqueItems", "true"},
	{"minProperties", "1"}, {"maxProperties", "9"},
	{"contentEncoding", "base64"}, {"contentMediaType", "text/plain"},
	{"nullable", "true"}, {"required", "true"}, {"x-ext", "v"},
}

// tagValue is the value of key for p: a scalar enum is a comma list and a
// scalar string value is unquoted, as in the tag matrix.
func tagValue(key, fixed string, p pool) string {
	scalar := p.node != "array" && p.node != "object"
	switch key {
	case "enum":
		if !scalar {
			return "[" + p.value + "]"
		}
		second := map[string]string{"integer": "2", "number": "2.5", "boolean": "false", "string": `"b"`}[p.node]
		return unquote(p.value) + "," + unquote(second)
	case "const", "default", "example":
		return unquote(p.value)
	case "examples":
		return "[" + p.value + "]"
	}
	return fixed
}

func unquote(v string) string {
	if s, err := strconv.Unquote(v); err == nil {
		return s
	}
	return v
}

func main() {
	var types, cases bytes.Buffer
	n := 0
	add := func(p pool, pos position, tag string) {
		n++
		name := "G" + strconv.Itoa(n)
		switch {
		case pos.typ == nil:
			fmt.Fprintf(&types, "type %s struct{ %s }\n", name, p.expr)
		case tag == "":
			fmt.Fprintf(&types, "type %s struct {\n\tF %s `json:\"f\"`\n}\n", name, pos.typ(p.expr))
		default:
			fmt.Fprintf(&types, "type %s struct {\n\tF %s `json:\"f\" %s`\n}\n", name, pos.typ(p.expr), tag)
		}
		fmt.Fprintf(&cases, "\t{%q, %q, %q, %q, reflect.TypeOf(%s{})},\n", name, p.name, pos.name, tag, name)
	}
	for _, p := range pools {
		for _, pos := range positions {
			if pos.typ == nil {
				// An embed gets no tag sets: an embedded struct is walked in
				// place, so a tag on it has no node to target.
				if p.embeddable {
					add(p, pos, "")
				}
				continue
			}
			add(p, pos, "")
			for _, k := range keys {
				add(p, pos, pos.prefix+k.key+":"+strconv.Quote(tagValue(k.key, k.value, p)))
			}
		}
	}

	var out bytes.Buffer
	out.WriteString("// Code generated by go run ./internal/gen; DO NOT EDIT.\n\n")
	out.WriteString("package compat\n\n")
	out.WriteString("import (\n\t\"encoding/json\"\n\t\"math/big\"\n\t\"reflect\"\n\n\t\"github.com/qrotux/wireleaf/internal/corpus\"\n)\n\n")
	out.Write(types.Bytes())
	out.WriteString("\nvar genCases = []genCase{\n")
	out.Write(cases.Bytes())
	out.WriteString("}\n")
	src, err := format.Source(out.Bytes())
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
	if _, err := os.Stdout.Write(src); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}
