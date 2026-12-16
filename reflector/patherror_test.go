package reflector_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

type (
	peTag struct {
		X int8 `maximum:"1000"`
	}
	peChan struct {
		C chan int `json:"c"`
	}
	peMapKey struct {
		M map[bool]string `json:"m"`
	}
	pePanic       int
	pePanicHolder struct {
		V pePanic `json:"v"`
	}
	peMixed       int
	peMixedHolder struct {
		V peMixed `json:"v"`
	}
	peIfDecl       struct{ A int }
	peIfDeclHolder struct {
		V peIfDecl `json:"v"`
	}
	peRef struct {
		V string `json:"v" ref:"bad name"`
	}
	peDoc struct {
		A string `json:"a" doc:"one" description:"two"`
	}
	peScalar   int
	peParseInt struct {
		V int `json:"v" maxLength:"abc"`
	}
	peParseJSON struct {
		V any `json:"v" default:"x"`
	}
	peBlankBool struct {
		_ struct{} `additionalProperties:"nope"`
		V int      `json:"v"`
	}
	peBlankFloat struct {
		_ struct{} `minimum:"x"`
		V int      `json:"v"`
	}
	peExamples struct {
		V int `json:"v" examples:"[1"`
	}
	peEnumHint struct {
		L []string `json:"l" enum:"a"`
	}
	peKeyHint struct {
		M map[string]int `json:"m" minimum:"1"`
	}
	peCount     int
	peSubString struct {
		N peCount `json:"n,string"`
	}
)

func (pePanic) Enum() []any { panic("no values") }

func (peMixed) Enum() []any { return []any{"one"} }

func (peIfDecl) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"object","if":{"type":"object"}}`), nil
}

// TestPathError pins that a reflection error at a location is a
// *reflector.PathError found through every wrapper the walk adds, with the
// location as Path and the rest of the message as Err.
func TestPathError(t *testing.T) {
	limitStack(t)
	for _, c := range []struct {
		name string
		root reflect.Type
		path string
		msg  string
		is   error
	}{
		{"tag", reflect.TypeFor[peTag](), "peTag.X",
			"tag maximum value 1000 is out of range for int8", nil},
		{"unsupported type", reflect.TypeFor[peChan](), "peChan.c",
			"type chan int is not supported by encoding/json", nil},
		{"unencodable map key", reflect.TypeFor[peMapKey](), "peMapKey.m",
			"map key type bool is not encodable by encoding/json", nil},
		{"zero receiver panic", reflect.TypeFor[pePanicHolder](), "pePanicHolder.v",
			"reflector_test.pePanic.Enum panicked on a zero receiver: no values; a schema method must not depend on field values", nil},
		{"enum value of another type", reflect.TypeFor[peMixedHolder](), "peMixed",
			`reflector_test.peMixed.Enum value "one" is not an integer, the JSON type the type is written as; return values of that type`, nil},
		// A refusal of a declared schema's keyword is reported at the declaring type.
		{"declared keyword", reflect.TypeFor[peIfDeclHolder](), "peIfDecl",
			`keyword "if" is outside the typed IR`, nil},
		{"invalid ref name", reflect.TypeFor[peRef](), "peRef.v",
			`tag ref: apidoc: invalid component name "bad name": want ^[a-zA-Z0-9._-]+$`, apidoc.ErrInvalidComponentName},
		// The disagreement is wrapped in "reflecting <root>", which names no
		// location of its own.
		{"doc and description", reflect.TypeFor[peDoc](), "a",
			`doc and description tags disagree ("one" vs "two")`, nil},
		{"tag that does not parse", reflect.TypeFor[peParseInt](), "peParseInt.v",
			`failed to parse int value abc in tag maxLength: strconv.ParseInt: parsing "abc": invalid syntax`, nil},
		{"tag that is no JSON", reflect.TypeFor[peParseJSON](), "peParseJSON.v",
			"parsing default as JSON: invalid character 'x' looking for beginning of value", nil},
		{"blank field tag that does not parse", reflect.TypeFor[peBlankBool](), "peBlankBool._",
			`failed to parse bool value nope in tag additionalProperties: strconv.ParseBool: parsing "nope": invalid syntax`, nil},
		{"blank field keyword that does not parse", reflect.TypeFor[peBlankFloat](), "peBlankFloat._",
			`failed to parse float value x in tag minimum: strconv.ParseFloat: parsing "x": invalid syntax`, nil},
		{"examples that are no JSON", reflect.TypeFor[peExamples](), "peExamples.v",
			"failed to parse examples: unexpected end of JSON input", nil},
		// The hint naming the elements' key belongs to Err.
		{"enum hint", reflect.TypeFor[peEnumHint](), "peEnumHint.l",
			`tag enum value "a" is not an array, the JSON type the field is written as; put the values on the elements with items.enum`, nil},
		{"keyword hint", reflect.TypeFor[peKeyHint](), "peKeyHint.m",
			"tag minimum does not apply to an object, the JSON type the field is written as; put it on the elements with additionalProperties.minimum", nil},
		{"string option on a substituted key", reflect.TypeFor[peSubString](), "peSubString.n",
			"Substitutes[" + subPkg + "peCount]: the ,string option is decided by the key's own type; drop the option", nil},
		{"held form in a template value", reflect.TypeFor[adXPArm](), "adXPArm.oneOf[0].v.x",
			"reflector_test.adXA is held here inside its own form in a template value, where encoding/json calls no pointer-receiver write method on it or on what it holds by value, " +
				"so it has another form than its component, the form it has where it is addressable, and the value has no component to refer to; " +
				"make it addressable here: hold it, or the value that holds it here by value, through a pointer", nil},
		{"nested map-value form", reflect.TypeFor[adQ](), "adQ.m.additionalProperties",
			"reflector_test.adQ has another form inside a map value, where encoding/json calls no pointer-receiver write method on it or on what it holds by value, " +
				"and that form holds it again other than through another type's component; its component is the form it has at a root, field, slice element, pointer or template value, so the nested value has no component to refer to; " +
				"hold it through a pointer inside map values, such as map[K]*adQ", nil},
		{"key on a null-only node", reflect.TypeFor[ntFieldMaxLen](), "ntFieldMaxLen.v",
			"tag maxLength does not apply to null, the JSON type the field is written as", nil},
		{"non-struct root", reflect.TypeFor[peScalar](), "reflector_test.peScalar",
			"only struct types can be reflected into components", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Only peCount is substituted and only adP acknowledged, which
			// rows other than theirs do not reach.
			r := &reflector.Reflector{
				Substitutes: map[reflect.Type]reflector.Substitute{reflect.TypeFor[peCount](): {As: reflect.TypeFor[int64]()}},
				Marshalers:  map[reflect.Type]bool{reflect.TypeFor[adP](): true},
			}
			_, err := r.ReflectComponents([]reflect.Type{c.root}, nil)
			var pe *reflector.PathError
			if !errors.As(err, &pe) {
				t.Fatalf("err = %v, want a *reflector.PathError", err)
			}
			if pe.Path != c.path || pe.Err.Error() != c.msg {
				t.Errorf("Path, Err = %q, %q\nwant         %q, %q", pe.Path, pe.Err, c.path, c.msg)
			}
			if !strings.HasSuffix(err.Error(), pe.Error()) {
				t.Errorf("err %q does not end with the PathError's %q", err, pe)
			}
			if c.is != nil && !errors.Is(err, c.is) {
				t.Errorf("err %v does not wrap %v", err, c.is)
			}
		})
	}
}
