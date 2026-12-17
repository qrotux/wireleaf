package reflector_test

import (
	"encoding/json"
	"errors"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/qrotux/wireleaf/reflector"
)

// adP writes text through a pointer only: encoding/json writes "p" where it is
// addressable and its fields elsewhere.
type adP struct{ X int }

func (*adP) MarshalText() ([]byte, error) { return []byte("p"), nil }

// adPU is adP with a pointer-receiver UnmarshalText.
type adPU struct{ X int }

func (*adPU) MarshalText() ([]byte, error) { return []byte("pu"), nil }
func (*adPU) UnmarshalText([]byte) error   { return nil }

// adMixed writes "mj" through a pointer and "mt" through a value.
type adMixed struct{ X int }

func (*adMixed) MarshalJSON() ([]byte, error) { return []byte(`"mj"`), nil }
func (adMixed) MarshalText() ([]byte, error)  { return []byte("mt"), nil }

type (
	adInP     struct{ P adP }
	adOuter   struct{ In adInP }
	adEmbV    struct{ adInP }
	adEmbPtr  struct{ *adInP }
	adInMixed struct{ V adMixed }
	adInPU    struct{ P adPU }
)

// adHolder puts adP behind every kind of reach that starts at a map value.
type adHolder struct {
	Direct   map[string]adInP              `json:"direct"`
	Arr      map[string][2]adInP           `json:"arr"`
	Deep     map[string]adOuter            `json:"deep"`
	EmbV     map[string]adEmbV             `json:"embV"`
	EmbPtr   map[string]adEmbPtr           `json:"embPtr"`
	PtrField map[string]struct{ P *adP }   `json:"ptrField"`
	Slice    map[string]struct{ S []adP }  `json:"slice"`
	Mixed    map[string]adInMixed          `json:"mixed"`
	ArrField map[string]struct{ A [1]adP } `json:"arrField"`
}

// adPUHolder holds adPU inside a map value, by a struct field and by an
// array element.
type adPUHolder struct {
	S map[string]adInPU   `json:"s"`
	A map[string][1]adPU  `json:"a"`
	F map[string]adOuterU `json:"f"`
}

type adOuterU struct{ In adInPU }

const (
	adObjX   = `{"type":"object","properties":{"X":{"type":"integer","format":"int64"}},"required":["X"]}`
	adInPObj = `{"type":"object","properties":{"P":` + adObjX + `},"required":["P"]}`
)

// TestNonAddressableFields pins that a value reached by value from a map
// value, through struct fields, promoted fields of a value embed and array
// elements, is not addressable, so a pointer-receiver write method is not
// called there; a pointer, an embedded pointer or a slice makes it addressable
// again. The component of a map value's own type keeps its addressable form.
func TestNonAddressableFields(t *testing.T) {
	limitStack(t)
	out, err := reflectWith(t, &reflector.Reflector{}, reflect.TypeFor[adHolder]())
	if err != nil {
		t.Fatal(err)
	}
	checkCompProps(t, out, "adHolder", []compPropWant{
		{"direct", `{"type":["object","null"],"additionalProperties":` + adInPObj + `}`, true},
		{"arr", `{"type":["object","null"],"additionalProperties":{"type":"array","minItems":2,"maxItems":2,"items":` + adInPObj + `}}`, true},
		{"deep", `{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"In":` + adInPObj + `},"required":["In"]}}`, true},
		{"embV", `{"type":["object","null"],"additionalProperties":` + adInPObj + `}`, true},
		{"embPtr", `{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adEmbPtr"}}`, true},
		{"ptrField", `{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"P":{"type":["string","null"]}},"required":["P"]}}`, true},
		{"slice", `{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"S":{"type":["array","null"],"items":{"type":"string"}}},"required":["S"]}}`, true},
		{"mixed", `{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"V":{"type":"string"}},"required":["V"]}}`, true},
		{"arrField", `{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"A":{"type":"array","minItems":1,"maxItems":1,"items":` + adObjX + `}},"required":["A"]}}`, true},
	})
	wantComponent(t, out, "adEmbPtr", `{"type":"object","properties":{"P":{"type":"string"}}}`)
	for _, name := range []string{"adInP", "adOuter", "adEmbV", "adP", "adInMixed", "adMixed"} {
		if _, ok := out[name]; ok {
			t.Errorf("%s has a component: %s", name, jsonOf(t, out[name]))
		}
	}
}

// TestNonAddressableFieldLabels pins the marshaler check at the same reaches:
// a pointer codec inside a map value is written from its fields, which the
// schema describes, so it is reported only for its unmarshal method, as a
// map value is. A map-value form that is its type's component reports what
// it holds, not what the type's addressable form would.
func TestNonAddressableFieldLabels(t *testing.T) {
	limitStack(t)
	for _, root := range []reflect.Type{reflect.TypeFor[adHolder](), reflect.TypeFor[adQHolder](), reflect.TypeFor[adN2Holder]()} {
		if err := strictErr(t, &reflector.Reflector{}, root); err != nil {
			t.Errorf("%v: %v, want no report", root, err)
		}
	}
	want := marWant(marTestPkg + "adPU (" + labelMapValue + ")")
	for _, root := range []reflect.Type{reflect.TypeFor[adPUHolder](), reflect.TypeFor[adQUHolder]()} {
		if err := strictErr(t, &reflector.Reflector{}, root); err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", root, err, want)
		}
	}
	// A field of a type reached at a root or field keeps the assumption.
	wantField := marWant(marTestPkg + "adPU (" + labelPointer + ")")
	if err := strictErr(t, &reflector.Reflector{}, reflect.TypeFor[adPUHolder](), reflect.TypeFor[adInPU]()); err == nil || err.Error() != wantField {
		t.Errorf("with adInPU as a root:\n got  %v\n want %s", err, wantField)
	}
}

type (
	// adN2 closes its cycle through an array in a map value.
	adN2 struct {
		K map[string][1]adN2 `json:"k"`
	}
	adN2Holder struct {
		M map[string]adN2 `json:"m"`
	}
	// adQ has no write method; its field P has one through a pointer only.
	adQ struct {
		P adP            `json:"p"`
		M map[string]adQ `json:"m"`
	}
	adQHolder struct {
		M map[string]adQ `json:"m"`
	}
	adQField struct {
		Q adQ `json:"q"`
	}
	adQU struct {
		P adPU            `json:"p"`
		M map[string]adQU `json:"m"`
	}
	adQUHolder struct {
		M map[string]adQU `json:"m"`
	}
	// adQS is reached only inside map values, but its slice elements are
	// addressable and give it a component of that form.
	adQS struct {
		P adP             `json:"p"`
		S []adQS          `json:"s"`
		M map[string]adQS `json:"m"`
	}
	adQSHolder struct {
		M map[string]adQS `json:"m"`
	}
	// adCA closes its cycle through the named struct adCB, whose addressable
	// definition, never emitted, holds adCA at a field.
	adCA struct {
		P adP             `json:"p"`
		M map[string]adCB `json:"m"`
	}
	adCB struct {
		A adCA `json:"a"`
	}
	adCR1 struct {
		M map[string]adCA `json:"m"`
	}
	adCR2 struct {
		M map[string]adCB `json:"m"`
	}
	// adCVHold holds adCA only in map values, but its template holds a
	// pointer to adCB, inside which adCA is addressable.
	adCVHold struct {
		M   map[string]adCA `json:"m"`
		Arm adCVArm         `json:"arm"`
	}
	// adOA1 is reached at a field and, through adOA3's definition, as a map
	// value, where its form is another but holds adOA1 only through adOA3's
	// component.
	adOA1 struct {
		F3 adOA3 `json:"f3"`
		P  adP   `json:"p"`
	}
	adOA3 struct {
		M map[string]adOA1 `json:"m"`
	}
	adOAH struct {
		A adOA1 `json:"a"`
	}
	adOA3H struct {
		V adOA3 `json:"v"`
	}
	adCVArm struct{}
	adCVTpl struct {
		V any `json:"v"`
	}
)

func (adCVArm) JSONSchemaOneOf() []any {
	return []any{adCVTpl{V: &adCB{A: adCA{M: map[string]adCB{"k": {}}}}}}
}

func (*adN2) MarshalText() ([]byte, error) { return []byte("n"), nil }

// adCAMap is adCA's map-value form; adCAField and adCBMap are the adCA and
// adCB components when adCA also has an addressable reach.
const (
	adCAMap   = `{"type":"object","properties":{"p":` + adObjX + `,"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adCB"}}},"required":["p","m"]}`
	adCAField = `"adCA":{"type":"object","properties":{"p":{"type":"string"},"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adCB"}}},"required":["p","m"]}`
	adCBMap   = `"adCB":{"type":"object","properties":{"a":` + adCAMap + `},"required":["a"]}`
)

// adCycAB is the adCA and adCB components when both are met only where they
// are not addressable.
const adCycAB = `"adCA":{"type":"object","properties":{"p":` + adObjX +
	`,"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adCB"}}},"required":["p","m"]},` +
	`"adCB":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/adCA"}},"required":["a"]}`

// adOA1's form as a map value, which writes its field p from its fields, and
// adOA3's definition holding that form inline, as it does when adOA1 also has
// a field and so a component of its addressable form; adOA is both
// components then.
const (
	adOA1Map = `{"type":"object","properties":{"f3":{"$ref":"#/components/schemas/adOA3"},"p":` + adObjX + `},"required":["f3","p"]}`
	adOA3Def = `{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":` + adOA1Map + `}},"required":["m"]}`
	adOA     = `"adOA1":{"type":"object","properties":{"f3":{"$ref":"#/components/schemas/adOA3"},"p":{"type":"string"}},"required":["f3","p"]},"adOA3":` + adOA3Def
	adOAHJ   = `"adOAH":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/adOA1"}},"required":["a"]}`
	adOA3HJ  = `"adOA3H":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/adOA3"}},"required":["v"]}`
)

// TestNonAddressableCycles pins types whose map-value form holds itself again
// through an array or a struct field: that form is the component when the
// type has no other reach, and an error when it has an addressable reach,
// whose form is another.
func TestNonAddressableCycles(t *testing.T) {
	limitStack(t)
	checkReaches(t, []reachCase{
		{"array cycle", roots(reflect.TypeFor[adN2Holder]()),
			`{"adN2":{"type":"object","properties":{"k":{"type":["object","null"],"additionalProperties":{"type":"array","minItems":1,"maxItems":1,"items":{"$ref":"#/components/schemas/adN2"}}}},"required":["k"]},` +
				`"adN2Holder":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adN2"}}},"required":["m"]}}`, false},
		{"array cycle and root", roots(reflect.TypeFor[adN2Holder](), reflect.TypeFor[adN2]()),
			nestedMapFormWant("adN2Holder.m.additionalProperties", "reflector_test.adN2", "adN2"), true},
		{"field cycle", roots(reflect.TypeFor[adQHolder]()),
			`{"adQ":{"type":"object","properties":{"p":` + adObjX + `,"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adQ"}}},"required":["p","m"]},` +
				`"adQHolder":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adQ"}}},"required":["m"]}}`, false},
		{"field cycle root", roots(reflect.TypeFor[adQ]()),
			nestedMapFormWant("adQ.m.additionalProperties", "reflector_test.adQ", "adQ"), true},
		{"field cycle and root", roots(reflect.TypeFor[adQHolder](), reflect.TypeFor[adQ]()),
			nestedMapFormWant("adQ.m.additionalProperties", "reflector_test.adQ", "adQ"), true},
		{"field cycle and field", roots(reflect.TypeFor[adQField]()),
			nestedMapFormWant("adQ.m.additionalProperties", "reflector_test.adQ", "adQ"), true},
		{"field cycle and slice element", roots(reflect.TypeFor[adQSHolder]()),
			nestedMapFormWant("adQS.m.additionalProperties", "reflector_test.adQS", "adQS"), true},
		{"cycle through a named struct", roots(reflect.TypeFor[adCR1]()), `{` + adCycAB +
			`,"adCR1":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adCA"}}},"required":["m"]}}`, false},
		{"cycle through a named struct, from it", roots(reflect.TypeFor[adCR2]()), `{` + adCycAB +
			`,"adCR2":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adCB"}}},"required":["m"]}}`, false},
		{"cycle through a named struct, both holders", roots(reflect.TypeFor[adCR1](), reflect.TypeFor[adCR2]()), `{` + adCycAB +
			`,"adCR1":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adCA"}}},"required":["m"]}` +
			`,"adCR2":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adCB"}}},"required":["m"]}}`, false},
		// adCA's map-value form holds adCA only through adCB's component, so it
		// is inline beside adCA's own component.
		{"cycle through a named struct and its root", roots(reflect.TypeFor[adCR1](), reflect.TypeFor[adCA]()), `{` + adCAField + `,` + adCBMap +
			`,"adCR1":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":` + adCAMap + `}},"required":["m"]}}`, false},
		{"cycle through a named struct, its root alone", roots(reflect.TypeFor[adCA]()), `{` + adCAField + `,` + adCBMap + `}`, false},
		{"other form through another component", roots(reflect.TypeFor[adOAH](), reflect.TypeFor[adOA3H]()), `{` + adOA + `,` + adOA3HJ + `,` + adOAHJ + `}`, false},
		{"other form through another component, field root", roots(reflect.TypeFor[adOAH]()), `{` + adOA + `,` + adOAHJ + `}`, false},
		{"other form through another component, map root", roots(reflect.TypeFor[adOA3H]()), `{"adOA1":` + adOA1Map + `,"adOA3":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adOA1"}}},"required":["m"]},` + adOA3HJ + `}`, false},
		// The template holds adCB where it is addressable, so adCB's component is
		// that form, and its map-value form holds itself through adCA's.
		{"cycle through a named struct held by pointer in a template", roots(reflect.TypeFor[adCVHold]()),
			nestedMapFormWant("adCA.m.additionalProperties", "reflector_test.adCB", "adCB"), true},
	}, reflect.TypeFor[adP]())
}

// adTS writes text through a pointer only; a nil one that is not addressable
// is written as null.
type adTS []int

func (*adTS) MarshalText() ([]byte, error) { return []byte("ts"), nil }

type (
	adTSIn struct {
		A [1]adTS `json:"a" component:"TS"`
	}
	adTSHolder struct {
		M map[string]adTSIn `json:"m"`
		F adTSIn            `json:"f"`
	}
)

// TestNonAddressableComponentElements pins a `component`-tagged array field
// whose elements are written as null when nil where they are not
// addressable: inside a map value, but not inside a field.
func TestNonAddressableComponentElements(t *testing.T) {
	limitStack(t)
	out, err := reflectWith(t, &reflector.Reflector{}, reflect.TypeFor[adTSHolder]())
	if err != nil {
		t.Fatal(err)
	}
	checkCompProps(t, out, "adTSHolder", []compPropWant{
		{"m", `{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"a":{"type":"array","minItems":1,"maxItems":1,"items":{"anyOf":[{"$ref":"#/components/schemas/TS"},{"type":"null","enum":[null]}]}}},"required":["a"]}}`, true},
		{"f", `{"$ref":"#/components/schemas/adTSIn"}`, true},
	})
	checkCompProps(t, out, "adTSIn", []compPropWant{
		{"a", `{"type":"array","minItems":1,"maxItems":1,"items":{"$ref":"#/components/schemas/TS"}}`, true},
	})
}

type (
	adIfTpl struct {
		V any `json:"v"`
	}
	adIfArm    struct{}
	adIfHolder struct {
		A adIfArm `json:"a"`
	}
)

func (adIfArm) JSONSchemaOneOf() []any {
	return []any{adIfTpl{V: adPU{}}, adIfTpl{V: adInPU{}}, adIfTpl{V: map[string]adPU{"k": {}}}}
}

// adIfSliceArm's template holds a slice of maps in an interface: the slice
// elements are addressable, but still inside the held value.
type (
	adIfSliceArm    struct{}
	adIfSliceHolder struct {
		A adIfSliceArm `json:"a"`
	}
)

func (adIfSliceArm) JSONSchemaOneOf() []any {
	return []any{adIfTpl{V: []map[string]adPU{{"k": {}}}}}
}

// TestHeldValueLabels pins that a value an interface holds is never reported
// for its unmarshal method, behind a slice element too: decoding into an
// interface never calls it.
func TestHeldValueLabels(t *testing.T) {
	limitStack(t)
	for _, root := range []reflect.Type{reflect.TypeFor[adIfHolder](), reflect.TypeFor[adIfSliceHolder]()} {
		if err := strictErr(t, &reflector.Reflector{}, root); err != nil {
			t.Errorf("%v: %v", root, err)
		}
	}
}

// TestHeldValueForms pins the forms of the values adIfArm's templates hold:
// a value an interface holds is not addressable, nor are its fields and map
// values, so adPU is written as its fields at each of them.
func TestHeldValueForms(t *testing.T) {
	limitStack(t)
	got := walkJSON(t, &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adPU](): true}}, reflect.TypeFor[adIfHolder]())
	want := `{"adIfArm":{"oneOf":[` +
		`{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/adPU"},{"type":"null","enum":[null]}]}},"required":["v"]},` +
		`{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/adInPU"},{"type":"null","enum":[null]}]}},"required":["v"]},` +
		`{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adPU"}}},"required":["v"]}]},` +
		`"adIfHolder":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/adIfArm"}},"required":["a"]},` +
		`"adInPU":{"type":"object","properties":{"P":{"$ref":"#/components/schemas/adPU"}},"required":["P"]},` +
		`"adPU":` + adObjX + `}`
	if got != want {
		t.Errorf("\n got  %s\n want %s", got, want)
	}
}

// adPJ writes JSON through a pointer only; adPJU reads it through a pointer
// too.
type (
	adPJ  struct{ X int }
	adPJU struct{ X int }
)

func (*adPJ) MarshalJSON() ([]byte, error)  { return []byte(`"pj"`), nil }
func (*adPJU) MarshalJSON() ([]byte, error) { return []byte(`"pju"`), nil }
func (*adPJU) UnmarshalJSON([]byte) error   { return nil }

// adMapAt holds T as a map value; adFieldAt holds it as a struct field
// inside one.
type (
	adMapAt[T any] struct {
		M map[string]T `json:"m"`
	}
	adFieldAt[T any] struct {
		M map[string]struct{ V T } `json:"m"`
	}
)

// TestMapValueLabelParity pins that a pointer-receiver codec held directly as
// a map value and one held as a struct field inside a map value get the same
// report: none without an unmarshal method, label 3 with one.
func TestMapValueLabelParity(t *testing.T) {
	limitStack(t)
	for _, c := range []struct {
		typ   reflect.Type
		roots []reflect.Type
		label string
	}{
		{reflect.TypeFor[adP](), roots(reflect.TypeFor[adMapAt[adP]](), reflect.TypeFor[adFieldAt[adP]]()), ""},
		{reflect.TypeFor[adPJ](), roots(reflect.TypeFor[adMapAt[adPJ]](), reflect.TypeFor[adFieldAt[adPJ]]()), ""},
		{reflect.TypeFor[adPU](), roots(reflect.TypeFor[adMapAt[adPU]](), reflect.TypeFor[adFieldAt[adPU]]()), labelMapValue},
		{reflect.TypeFor[adPJU](), roots(reflect.TypeFor[adMapAt[adPJU]](), reflect.TypeFor[adFieldAt[adPJU]]()), labelMapValue},
	} {
		for _, root := range c.roots {
			err := strictErr(t, &reflector.Reflector{}, root)
			switch {
			case c.label == "" && err != nil:
				t.Errorf("%v: %v, want no report", root, err)
			case c.label != "":
				want := marWant(marTestPkg + c.typ.Name() + " (" + c.label + ")")
				if err == nil || err.Error() != want {
					t.Errorf("%v:\n got  %v\n want %s", root, err, want)
				}
			}
		}
	}
}

// adEP0 to adEP8 each embed a pointer to adEPIn, whose field adP has a
// pointer write method, and hold every one of them as a map value. Through
// the embedded pointer the field is addressable, so no reach of them differs
// from its definition and each takes its reference.
type (
	adEPIn struct{ P adP }
	adEP0  struct {
		*adEPIn
		M0 map[string]adEP0 `json:"m0"`
		M1 map[string]adEP1 `json:"m1"`
		M2 map[string]adEP2 `json:"m2"`
		M3 map[string]adEP3 `json:"m3"`
		M4 map[string]adEP4 `json:"m4"`
		M5 map[string]adEP5 `json:"m5"`
		M6 map[string]adEP6 `json:"m6"`
		M7 map[string]adEP7 `json:"m7"`
		M8 map[string]adEP8 `json:"m8"`
	}
	adEP1 struct {
		*adEPIn
		M0 map[string]adEP0 `json:"m0"`
		M1 map[string]adEP1 `json:"m1"`
		M2 map[string]adEP2 `json:"m2"`
		M3 map[string]adEP3 `json:"m3"`
		M4 map[string]adEP4 `json:"m4"`
		M5 map[string]adEP5 `json:"m5"`
		M6 map[string]adEP6 `json:"m6"`
		M7 map[string]adEP7 `json:"m7"`
		M8 map[string]adEP8 `json:"m8"`
	}
	adEP2 struct {
		*adEPIn
		M0 map[string]adEP0 `json:"m0"`
		M1 map[string]adEP1 `json:"m1"`
		M2 map[string]adEP2 `json:"m2"`
		M3 map[string]adEP3 `json:"m3"`
		M4 map[string]adEP4 `json:"m4"`
		M5 map[string]adEP5 `json:"m5"`
		M6 map[string]adEP6 `json:"m6"`
		M7 map[string]adEP7 `json:"m7"`
		M8 map[string]adEP8 `json:"m8"`
	}
	adEP3 struct {
		*adEPIn
		M0 map[string]adEP0 `json:"m0"`
		M1 map[string]adEP1 `json:"m1"`
		M2 map[string]adEP2 `json:"m2"`
		M3 map[string]adEP3 `json:"m3"`
		M4 map[string]adEP4 `json:"m4"`
		M5 map[string]adEP5 `json:"m5"`
		M6 map[string]adEP6 `json:"m6"`
		M7 map[string]adEP7 `json:"m7"`
		M8 map[string]adEP8 `json:"m8"`
	}
	adEP4 struct {
		*adEPIn
		M0 map[string]adEP0 `json:"m0"`
		M1 map[string]adEP1 `json:"m1"`
		M2 map[string]adEP2 `json:"m2"`
		M3 map[string]adEP3 `json:"m3"`
		M4 map[string]adEP4 `json:"m4"`
		M5 map[string]adEP5 `json:"m5"`
		M6 map[string]adEP6 `json:"m6"`
		M7 map[string]adEP7 `json:"m7"`
		M8 map[string]adEP8 `json:"m8"`
	}
	adEP5 struct {
		*adEPIn
		M0 map[string]adEP0 `json:"m0"`
		M1 map[string]adEP1 `json:"m1"`
		M2 map[string]adEP2 `json:"m2"`
		M3 map[string]adEP3 `json:"m3"`
		M4 map[string]adEP4 `json:"m4"`
		M5 map[string]adEP5 `json:"m5"`
		M6 map[string]adEP6 `json:"m6"`
		M7 map[string]adEP7 `json:"m7"`
		M8 map[string]adEP8 `json:"m8"`
	}
	adEP6 struct {
		*adEPIn
		M0 map[string]adEP0 `json:"m0"`
		M1 map[string]adEP1 `json:"m1"`
		M2 map[string]adEP2 `json:"m2"`
		M3 map[string]adEP3 `json:"m3"`
		M4 map[string]adEP4 `json:"m4"`
		M5 map[string]adEP5 `json:"m5"`
		M6 map[string]adEP6 `json:"m6"`
		M7 map[string]adEP7 `json:"m7"`
		M8 map[string]adEP8 `json:"m8"`
	}
	adEP7 struct {
		*adEPIn
		M0 map[string]adEP0 `json:"m0"`
		M1 map[string]adEP1 `json:"m1"`
		M2 map[string]adEP2 `json:"m2"`
		M3 map[string]adEP3 `json:"m3"`
		M4 map[string]adEP4 `json:"m4"`
		M5 map[string]adEP5 `json:"m5"`
		M6 map[string]adEP6 `json:"m6"`
		M7 map[string]adEP7 `json:"m7"`
		M8 map[string]adEP8 `json:"m8"`
	}
	adEP8 struct {
		*adEPIn
		M0 map[string]adEP0 `json:"m0"`
		M1 map[string]adEP1 `json:"m1"`
		M2 map[string]adEP2 `json:"m2"`
		M3 map[string]adEP3 `json:"m3"`
		M4 map[string]adEP4 `json:"m4"`
		M5 map[string]adEP5 `json:"m5"`
		M6 map[string]adEP6 `json:"m6"`
		M7 map[string]adEP7 `json:"m7"`
		M8 map[string]adEP8 `json:"m8"`
	}
	adEPHolder struct {
		M map[string]adEP0 `json:"m"`
	}
)

// TestEmbeddedPointerGroupCost pins that the walk does not build a map-value
// form for a dense group whose differing fields are all reached through an
// embedded pointer: that form would be rebuilt inside every other one, about
// n! builds.
func TestEmbeddedPointerGroupCost(t *testing.T) {
	limitStack(t)
	start := time.Now()
	if _, err := reflectWith(t, nil, reflect.TypeFor[adEPHolder]()); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("took %v, want well under 3s", d)
	}
}

type (
	// adMJ writes JSON through a pointer only; its map-value form, the walk of
	// its fields, is its definition's, since its field is a pointer.
	adMJ struct {
		F *[1]adMJArr `json:"f"`
	}
	adMJArr struct {
		M map[string]adMJ `json:"m"`
	}
	adMJSlice struct {
		V []adMJArr `json:"v"`
	}
	adMJField struct {
		V adMJ `json:"v"`
	}
)

func (*adMJ) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

// TestMapFormSameAsDefinition pins that a map-value form equal to its type's
// definition takes the definition's reference in every root order, also
// where the definition is still being built.
func TestMapFormSameAsDefinition(t *testing.T) {
	limitStack(t)
	acks := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adMJ](): true}}
	want := `{"adMJ":{"type":"object","properties":{"f":{"type":["array","null"],"minItems":1,"maxItems":1,"items":{"$ref":"#/components/schemas/adMJArr"}}},"required":["f"]},` +
		`"adMJArr":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adMJ"}}},"required":["m"]},` +
		`"adMJField":{"type":"object","properties":{"v":{"$ref":"#/components/schemas/adMJ"}},"required":["v"]},` +
		`"adMJSlice":{"type":"object","properties":{"v":{"type":["array","null"],"items":{"$ref":"#/components/schemas/adMJArr"}}},"required":["v"]}}`
	for _, roots := range permutations([]reflect.Type{reflect.TypeFor[adMJSlice](), reflect.TypeFor[adMJField]()}) {
		if got := walkJSON(t, acks, roots...); got != want {
			t.Errorf("%v:\n got  %s\n want %s", roots, got, want)
		}
	}
}

// TestNestedMapFormErrorIsOrderFree pins that the walk reports the same
// nested map value error in every root order when the roots meet several.
func TestNestedMapFormErrorIsOrderFree(t *testing.T) {
	limitStack(t)
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adP](): true}}
	want := nestedMapFormWant("adQ.m.additionalProperties", "reflector_test.adQ", "adQ")
	for _, roots := range permutations([]reflect.Type{reflect.TypeFor[adQSHolder](), reflect.TypeFor[adQField]()}) {
		if _, err := reflectWith(t, r, roots...); err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", roots, err, want)
		}
	}
}

type (
	// adHNS writes text through a pointer only, so a nil one that is not
	// addressable is written as null, unless an omit option leaves it out.
	adHNS   []int
	adHNSIn struct {
		P adHNS `json:"p"`
		E adHNS `json:"e,omitempty"`
		Z adHNS `json:"z,omitzero"`
	}
	adHNSHolder struct {
		M map[string]adHNSIn `json:"m"`
	}
)

func (*adHNS) MarshalText() ([]byte, error) { return []byte("h"), nil }

// TestHiddenNilVerdict pins the verdict of a slice field written as null
// when nil inside a map value: a plain one admits null, while omitempty or
// omitzero leaves the nil one out, so it stays optional without null.
func TestHiddenNilVerdict(t *testing.T) {
	limitStack(t)
	out, err := reflectWith(t, &reflector.Reflector{}, reflect.TypeFor[adHNSHolder]())
	if err != nil {
		t.Fatal(err)
	}
	items := `"items":{"type":"integer","format":"int64"}`
	checkCompProps(t, out, "adHNSHolder", []compPropWant{
		{"m", `{"type":["object","null"],"additionalProperties":{"type":"object","properties":{` +
			`"p":{"type":["array","null"],` + items + `},"e":{"type":"array",` + items + `},"z":{"type":"array",` + items + `}},"required":["p"]}}`, true},
	})
}

type (
	adTagIn struct {
		C adHNS `json:"c" minItems:"1"`
	}
	adTagHolder struct {
		M map[string]adTagIn `json:"m"`
	}
	adTagStrIn struct {
		C adHNS `json:"c" minLength:"1"`
	}
	adTagStrHolder struct {
		M map[string]adTagStrIn `json:"m"`
	}
	adTagBoth struct {
		F adTagIn            `json:"f"`
		M map[string]adTagIn `json:"m"`
	}
)

// TestTagsJudgedByTheEmittedForm pins that a field's tags are judged by the
// form that is emitted: a struct met only inside map values, where its
// adHNS field is the array encoding/json writes, takes minItems and refuses
// minLength, and one also met at a field, where that field is the string
// MarshalText writes, refuses minItems there.
func TestTagsJudgedByTheEmittedForm(t *testing.T) {
	limitStack(t)
	acks := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adHNS](): true}}
	out, err := reflectWith(t, acks, reflect.TypeFor[adTagHolder]())
	if err != nil {
		t.Fatal(err)
	}
	checkCompProps(t, out, "adTagHolder", []compPropWant{
		{"m", `{"type":["object","null"],"additionalProperties":{"type":"object","properties":{` +
			`"c":{"type":["array","null"],"minItems":1,"items":{"type":"integer","format":"int64"}}},"required":["c"]}}`, true},
	})
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[adTagStrHolder](), "minLength"},
		{reflect.TypeFor[adTagBoth](), "minItems"},
	} {
		if _, err := reflectWith(t, acks, c.root); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, want an error on %s", c.root, err, c.want)
		}
	}
}

// The adIC, adNC and adOC types close a map-value cycle of adXT2, which also
// has an addressable reach, through adXT0, a map value: adIC's adXT0 embeds
// the InlineJSONSchema type adICT4, whose pointer MarshalText it gains; adNC's
// adNCT4 has no inline marker; adOC declares the method on adOCT0 itself.
type (
	adICT0 struct {
		F2 [2]adICT2 `json:"f2"`
		adICT4
	}
	adICT1 struct {
		F4 []map[string]adICT4 `json:"f4"`
	}
	adICT2 struct {
		F0 []map[string]adICT0 `json:"f0"`
		F4 [1]adICT4           `json:"f4"`
	}
	adICT3 struct {
		F2 *adICT2 `json:"f2"`
	}
	adICT4 struct {
		F3 []adICT3 `json:"f3"`
	}
	adICH struct {
		V map[string]adICT1 `json:"v"`
	}
	adICF struct {
		V adICT1 `json:"v"`
	}
)

func (adICT4) InlineJSONSchema() {}

func (*adICT4) MarshalText() ([]byte, error) { return []byte("x"), nil }

type (
	adNCT0 struct {
		F2 [2]adNCT2 `json:"f2"`
		adNCT4
	}
	adNCT1 struct {
		F4 []map[string]adNCT4 `json:"f4"`
	}
	adNCT2 struct {
		F0 []map[string]adNCT0 `json:"f0"`
		F4 [1]adNCT4           `json:"f4"`
	}
	adNCT3 struct {
		F2 *adNCT2 `json:"f2"`
	}
	adNCT4 struct {
		F3 []adNCT3 `json:"f3"`
	}
	adNCH struct {
		V map[string]adNCT1 `json:"v"`
	}
	adNCF struct {
		V adNCT1 `json:"v"`
	}
)

func (*adNCT4) MarshalText() ([]byte, error) { return []byte("x"), nil }

type (
	adOCT0 struct {
		F2 [2]adOCT2 `json:"f2"`
		adOCT4
	}
	adOCT1 struct {
		F4 []map[string]adOCT4 `json:"f4"`
	}
	adOCT2 struct {
		F0 []map[string]adOCT0 `json:"f0"`
		F4 [1]adOCT4           `json:"f4"`
	}
	adOCT3 struct {
		F2 *adOCT2 `json:"f2"`
	}
	adOCT4 struct {
		F3 []adOCT3 `json:"f3"`
	}
	adOCH struct {
		V map[string]adOCT1 `json:"v"`
	}
	adOCF struct {
		V adOCT1 `json:"v"`
	}
)

func (adOCT4) InlineJSONSchema() {}

func (*adOCT0) MarshalText() ([]byte, error) { return []byte("x"), nil }

// TestInlineTypeOnMapFormCycle pins that an inline type that alone closes the
// map-value cycle of a type with another form becomes a definition, as on a
// cycle of inline types, so that the cycle has a component to refer to; the
// same shape with a definable adXT0 needs no promotion. Every root order gives
// the same document.
func TestInlineTypeOnMapFormCycle(t *testing.T) {
	limitStack(t)
	for _, c := range []struct {
		name  string
		roots []reflect.Type
		acks  []reflect.Type
	}{
		{"inline", roots(reflect.TypeFor[adICH](), reflect.TypeFor[adICF]()),
			roots(reflect.TypeFor[adICT0](), reflect.TypeFor[adICT2](), reflect.TypeFor[adICT4]())},
		{"definable", roots(reflect.TypeFor[adNCH](), reflect.TypeFor[adNCF]()),
			roots(reflect.TypeFor[adNCT0](), reflect.TypeFor[adNCT2](), reflect.TypeFor[adNCT4]())},
		{"method on the holder", roots(reflect.TypeFor[adOCH](), reflect.TypeFor[adOCF]()),
			roots(reflect.TypeFor[adOCT0](), reflect.TypeFor[adOCT2]())},
	} {
		acks := map[reflect.Type]bool{}
		for _, a := range c.acks {
			acks[a] = true
		}
		var first string
		for _, rs := range permutations(c.roots) {
			got := walkJSON(t, &reflector.Reflector{Marshalers: acks}, rs...)
			if first == "" {
				first = got
			} else if got != first {
				t.Errorf("%s %v:\n got  %s\n want %s", c.name, rs, got, first)
			}
		}
	}
	out, err := reflectWith(t, &reflector.Reflector{Marshalers: map[reflect.Type]bool{
		reflect.TypeFor[adICT0](): true, reflect.TypeFor[adICT2](): true, reflect.TypeFor[adICT4](): true,
	}}, reflect.TypeFor[adICH]())
	if err != nil {
		t.Fatal(err)
	}
	wantComponent(t, out, "adICT0", `{"type":"object","properties":{"f2":{"type":"array","minItems":2,"maxItems":2,"items":{"type":"object","properties":{`+
		`"f0":{"type":["array","null"],"items":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adICT0"}}},`+
		`"f4":{"type":"array","minItems":1,"maxItems":1,"items":{"type":"object","properties":{"f3":{"type":["array","null"],"items":{"$ref":"#/components/schemas/adICT3"}}},"required":["f3"]}}},"required":["f0","f4"]}},`+
		`"f3":{"type":["array","null"],"items":{"$ref":"#/components/schemas/adICT3"}}},"required":["f2","f3"]}`)
}

func adLocalA() reflect.Type {
	type adLocal struct {
		A int `json:"a"`
	}
	return reflect.TypeFor[adLocal]()
}

func adLocalB() reflect.Type {
	type adLocal struct {
		B string `json:"b"`
	}
	return reflect.TypeFor[adLocal]()
}

// TestRootOrderOfLocalTypes pins that two types declared inside different
// functions with one name and package, which print the same, still get
// distinct root keys, so the walk orders them the same whatever the caller's
// order; with overrides naming them apart, the document is the same too.
func TestRootOrderOfLocalTypes(t *testing.T) {
	a, b := adLocalA(), adLocalB()
	if a.String() != b.String() || a.PkgPath() != b.PkgPath() {
		t.Fatalf("%v and %v differ in spelling or package", a, b)
	}
	if reflector.RootKey(a) == reflector.RootKey(b) {
		t.Errorf("RootKey(%v) == RootKey(%v): %q", a, b, reflector.RootKey(a))
	}
	overrides := map[reflect.Type]string{a: "adLocalA", b: "adLocalB"}
	var first string
	for _, rs := range permutations([]reflect.Type{a, b}) {
		out, err := (&reflector.Reflector{}).ReflectComponents(rs, overrides)
		if err != nil {
			t.Fatal(err)
		}
		if got := jsonOf(t, out); first == "" {
			first = got
		} else if got != first {
			t.Errorf("%v:\n got  %s\n want %s", rs, got, first)
		}
	}
}

type (
	// adSEItem's map-value form holds adSEOwner's, whose field s, of type
	// adSEItems, holds adSEItem as an addressable slice element: two forms of
	// adSEItem, an object p in map values and a string p in the slice.
	adSEItem struct {
		P adP                  `json:"p"`
		Y map[string]adSEOwner `json:"y"`
	}
	adSEOwner struct {
		M map[string]adSEItem `json:"m"`
		S adSEItems           `json:"s"`
	}
	adSEItems  []adSEItem
	adSEHolder struct {
		V map[string]adSEItem `json:"v"`
	}
)

func (*adSEItems) MarshalText() ([]byte, error) { return []byte("s"), nil }

// TestNestedFormMetInsideItsOwnDefinition pins the nested map value error in
// every root order, also when adSEOwner's map-value form, which holds
// adSEItem's slice element reach, is met only inside adSEOwner's own
// definition. Which of the two errors a walk meets first depends on the order
// the roots are walked in. The holder alone, where adSEOwner has no
// addressable reach, is a document.
func TestNestedFormMetInsideItsOwnDefinition(t *testing.T) {
	limitStack(t)
	wire, err := json.Marshal(adSEHolder{V: map[string]adSEItem{"a": {Y: map[string]adSEOwner{"b": {S: adSEItems{{}}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"v":{"a":{"p":{"X":0},"y":{"b":{"m":null,"s":[{"p":"p","y":null}]}}}}}`; string(wire) != want {
		t.Fatalf("wire:\n got  %s\n want %s", wire, want)
	}
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adP](): true, reflect.TypeFor[adSEItems](): true}}
	holder, owner := reflect.TypeFor[adSEHolder](), reflect.TypeFor[adSEOwner]()
	fromHolder := nestedMapFormWant("adSEItem.y.additionalProperties", "reflector_test.adSEOwner", "adSEOwner")
	fromOwner := nestedMapFormWant("adSEOwner.m.additionalProperties", "reflector_test.adSEItem", "adSEItem")
	check := func(t *testing.T, roots []reflect.Type, want string) {
		t.Helper()
		if _, err := reflectWith(t, r, roots...); err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", roots, err, want)
		}
	}
	for _, roots := range permutations([]reflect.Type{holder, owner}) {
		check(t, roots, fromHolder)
	}
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		for _, roots := range permutations([]reflect.Type{holder, owner}) {
			want := fromOwner
			if roots[0] == holder {
				want = fromHolder
			}
			check(t, roots, want)
		}
	})
	itemMap := `{"type":"object","properties":{"p":` + adObjX + `,"y":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adSEOwner"}}},"required":["p","y"]}`
	alone := `{"adSEHolder":{"type":"object","properties":{"v":{"type":["object","null"],"additionalProperties":` + itemMap + `}},"required":["v"]},` +
		`"adSEItem":{"type":"object","properties":{"p":{"type":"string"},"y":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adSEOwner"}}},"required":["p","y"]},` +
		`"adSEItems":{"type":"array","items":{"$ref":"#/components/schemas/adSEItem"}},` +
		`"adSEOwner":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":` + itemMap + `},` +
		`"s":{"anyOf":[{"$ref":"#/components/schemas/adSEItems"},{"type":"null","enum":[null]}]}},"required":["m","s"]}}`
	if got := walkJSON(t, r, holder); got != alone {
		t.Errorf("holder alone:\n got  %s\n want %s", got, alone)
	}
}

type (
	// adCVValHold holds adCA in map values and adCB by value in its template,
	// where an interface holds it: encoding/json writes both where they are
	// not addressable. adCVAHold holds adCB in map values and adCA in its
	// template, and adQVHold holds adQ in both.
	adCVValHold struct {
		M   map[string]adCA `json:"m"`
		Arm adCVValArm      `json:"arm"`
	}
	adCVValArm   struct{}
	adCVValZHold struct {
		M   map[string]adCA `json:"m"`
		Arm adCVValZArm     `json:"arm"`
	}
	adCVValZArm struct{}
	adCVAHold   struct {
		M   map[string]adCB `json:"m"`
		Arm adCVAArm        `json:"arm"`
	}
	adCVAArm struct{}
	adQVHold struct {
		M   map[string]adQ `json:"m"`
		Arm adQVArm        `json:"arm"`
	}
	adQVArm struct{}
)

func (adCVValArm) JSONSchemaOneOf() []any {
	return []any{adCVTpl{V: adCB{A: adCA{M: map[string]adCB{"k": {}}}}}}
}

func (adCVValZArm) JSONSchemaOneOf() []any { return []any{adCVTpl{V: adCB{}}} }
func (adCVAArm) JSONSchemaOneOf() []any    { return []any{adCVTpl{V: adCA{}}} }
func (adQVArm) JSONSchemaOneOf() []any     { return []any{adCVTpl{V: adQ{M: map[string]adQ{"k": {}}}}} }

// TestTemplateValueBesideMapValues pins that a struct an interface holds by
// value in a template, beside map values of the same types, takes the
// components of the form encoding/json writes at both, in every root order.
func TestTemplateValueBesideMapValues(t *testing.T) {
	limitStack(t)
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adP](): true}}
	tpl := func(name string) string {
		return `"adCVTpl":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/` + name + `"},{"type":"null","enum":[null]}]}},"required":["v"]}`
	}
	holder := func(name, value, arm string) string {
		return `"` + name + `Arm":{"oneOf":[{"$ref":"#/components/schemas/adCVTpl"}]},` +
			`"` + name + `Hold":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/` + value + `"}},` +
			`"arm":{"$ref":"#/components/schemas/` + arm + `"}},"required":["m","arm"]}`
	}
	adQDef := `"adQ":{"type":"object","properties":{"p":` + adObjX + `,"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adQ"}}},"required":["p","m"]}`
	val, zero := reflect.TypeFor[adCVValHold](), reflect.TypeFor[adCVValZHold]()
	for _, c := range []struct {
		name  string
		roots []reflect.Type
		want  string
	}{
		{"populated", roots(val), `{` + adCycAB + `,` + tpl("adCB") + `,` + holder("adCVVal", "adCA", "adCVValArm") + `}`},
		{"zero", roots(zero), `{` + adCycAB + `,` + tpl("adCB") + `,` + holder("adCVValZ", "adCA", "adCVValZArm") + `}`},
		{"both", roots(val, zero), `{` + adCycAB + `,` + tpl("adCB") + `,` + holder("adCVVal", "adCA", "adCVValArm") + `,` +
			holder("adCVValZ", "adCA", "adCVValZArm") + `}`},
		{"other type in the template", roots(reflect.TypeFor[adCVAHold]()), `{` + adCycAB + `,` + holder("adCVA", "adCB", "adCVAArm") + `,` + tpl("adCA") + `}`},
		{"field cycle", roots(reflect.TypeFor[adQVHold]()), `{` + tpl("adQ") + `,` + adQDef + `,` + holder("adQV", "adQ", "adQVArm") + `}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			check := func(t *testing.T) {
				t.Helper()
				for _, rs := range permutations(c.roots) {
					out, err := reflectWith(t, r, rs...)
					if err != nil {
						t.Fatalf("%v: %v", rs, err)
					}
					if got := jsonOf(t, out); got != c.want {
						t.Errorf("%v:\n got  %s\n want %s", rs, got, c.want)
					}
				}
			}
			check(t)
			t.Run("caller order", func(t *testing.T) {
				reflector.DisableRootSort(t)
				check(t)
			})
		})
	}
	// Each template value and each holder with a populated map is written
	// with p as adP's fields, the form the type's component gives p.
	for _, c := range []struct {
		holder      reflect.Type
		name, typ   string
		tpl, hold   any
		value       any
		wTpl, wHold string
	}{
		{val, "adCVValHold", "adCA",
			adCVTpl{V: adCB{A: adCA{M: map[string]adCB{"k": {}}}}}, adCVValHold{M: map[string]adCA{"k": {M: map[string]adCB{"j": {}}}}}, adCA{},
			`{"v":{"a":{"p":{"X":0},"m":{"k":{"a":{"p":{"X":0},"m":null}}}}}}`, `{"m":{"k":{"p":{"X":0},"m":{"j":{"a":{"p":{"X":0},"m":null}}}}},"arm":{}}`},
		{reflect.TypeFor[adCVAHold](), "adCVAHold", "adCA",
			adCVTpl{V: adCA{}}, adCVAHold{M: map[string]adCB{"k": {A: adCA{M: map[string]adCB{"j": {}}}}}}, adCA{},
			`{"v":{"p":{"X":0},"m":null}}`, `{"m":{"k":{"a":{"p":{"X":0},"m":{"j":{"a":{"p":{"X":0},"m":null}}}}}},"arm":{}}`},
		{reflect.TypeFor[adQVHold](), "adQVHold", "adQ",
			adCVTpl{V: adQ{M: map[string]adQ{"k": {}}}}, adQVHold{M: map[string]adQ{"k": {M: map[string]adQ{"j": {}}}}}, adQ{M: map[string]adQ{"k": {}}},
			`{"v":{"p":{"X":0},"m":{"k":{"p":{"X":0},"m":null}}}}`, `{"m":{"k":{"p":{"X":0},"m":{"j":{"p":{"X":0},"m":null}}}},"arm":{}}`},
	} {
		out, err := reflectWith(t, r, c.holder)
		if err != nil {
			t.Fatal(err)
		}
		if got := jsonOf(t, c.tpl); got != c.wTpl {
			t.Errorf("%s template wire:\n got  %s\n want %s", c.name, got, c.wTpl)
		}
		if got := jsonOf(t, c.hold); got != c.wHold {
			t.Errorf("%s wire:\n got  %s\n want %s", c.name, got, c.wHold)
		}
		checkWireAgrees(t, out[c.typ], c.value)
		checkWireAgrees(t, out[c.name], c.hold)
		if got := jsonOf(t, out[c.typ].Props[0].Schema); got != adObjX {
			t.Errorf("%s %s.p:\n got  %s\n want %s", c.name, c.typ, got, adObjX)
		}
	}
	// adCB's component admits the template value of adCVValHold.
	out, err := reflectWith(t, r, val)
	if err != nil {
		t.Fatal(err)
	}
	checkWireAgrees(t, out["adCB"], adCB{A: adCA{M: map[string]adCB{"k": {}}}})
}

type (
	// adAEItem is a map value of adAEMap, where its field f holds adAEOwner
	// by value, and an element of adAEItems, which is addressable: there
	// adAEOwner's s is written by its pointer MarshalText.
	adAEItem struct {
		F adAEOwner `json:"f"`
	}
	adAEOwner struct {
		Z []adAEMap `json:"z"`
		S adAEItems `json:"s"`
	}
	adAEMap struct {
		F map[string]adAEItem `json:"f"`
	}
	adAEItems []adAEItem
)

func (*adAEItems) MarshalText() ([]byte, error) { return []byte("x"), nil }

// TestAddressableElementOfMapForm pins that a type met as a map value and as
// an element of a named slice written as its elements there takes its
// addressable form as its component, which the element refers to, with its
// map-value form inline in every root order.
func TestAddressableElementOfMapForm(t *testing.T) {
	limitStack(t)
	elem := adAEItem{F: adAEOwner{S: adAEItems{}}}
	v := adAEMap{F: map[string]adAEItem{"a": {F: adAEOwner{S: adAEItems{elem}}}}}
	wire, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"f":{"a":{"f":{"z":null,"s":[{"f":{"z":null,"s":"x"}}]}}}}`; string(wire) != want {
		t.Fatalf("wire:\n got  %s\n want %s", wire, want)
	}
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adAEItems](): true}}
	owner, holder := reflect.TypeFor[adAEOwner](), reflect.TypeFor[adAEMap]()
	want := `{"adAEItem":{"type":"object","properties":{"f":{"$ref":"#/components/schemas/adAEOwner"}},"required":["f"]},` +
		`"adAEItems":{"type":"array","items":{"$ref":"#/components/schemas/adAEItem"}},` +
		`"adAEMap":{"type":"object","properties":{"f":{"type":["object","null"],"additionalProperties":{"type":"object","properties":{"f":` +
		`{"type":"object","properties":{"z":{"type":["array","null"],"items":{"$ref":"#/components/schemas/adAEMap"}},"s":{"anyOf":[{"$ref":"#/components/schemas/adAEItems"},{"type":"null","enum":[null]}]}},"required":["z","s"]}},` +
		`"required":["f"]}}},"required":["f"]},` +
		`"adAEOwner":{"type":"object","properties":{"z":{"type":["array","null"],"items":{"$ref":"#/components/schemas/adAEMap"}},"s":{"type":"string"}},"required":["z","s"]}}`
	check := func(t *testing.T, roots []reflect.Type) {
		t.Helper()
		out, err := reflectWith(t, r, roots...)
		if err != nil {
			t.Fatal(err)
		}
		if got := jsonOf(t, out); got != want {
			t.Errorf("%v:\n got  %s\n want %s", roots, got, want)
		}
		checkWireAgrees(t, out["adAEItem"], &elem)
	}
	for _, roots := range append(permutations([]reflect.Type{owner, holder}), []reflect.Type{owner}) {
		check(t, roots)
	}
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		for _, roots := range permutations([]reflect.Type{owner, holder}) {
			check(t, roots)
		}
	})
}

type (
	// adSNNode's s is a string where adSNNode is addressable and, inside
	// adSNKids' values, the array of adSNInner elements, each addressable
	// and so a string: adSNInner's elements are never written.
	adSNNode struct {
		S adSNOuter           `json:"s"`
		M map[string]adSNKids `json:"m"`
	}
	adSNOuter []adSNInner
	adSNInner []adSNNode
	adSNKids  map[string]adSNNode
)

func (*adSNOuter) MarshalText() ([]byte, error) { return []byte("x"), nil }
func (*adSNInner) MarshalText() ([]byte, error) { return []byte("x"), nil }
func (*adSNKids) MarshalText() ([]byte, error)  { return []byte("x"), nil }

// TestNamedSliceWrittenOnlyAsText pins the document of a named slice met only
// where it is addressable, inside a map-value form met only inside its own
// type's definition: it is a string at every reach and has no component.
func TestNamedSliceWrittenOnlyAsText(t *testing.T) {
	limitStack(t)
	v := adSNNode{S: adSNOuter{nil}, M: map[string]adSNKids{"k": {"a": {S: adSNOuter{nil}}}}}
	wire, err := json.Marshal(&v)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"s":"x","m":{"k":{"a":{"s":["x"],"m":null}}}}`; string(wire) != want {
		t.Fatalf("wire:\n got  %s\n want %s", wire, want)
	}
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{
		reflect.TypeFor[adSNOuter](): true, reflect.TypeFor[adSNInner](): true, reflect.TypeFor[adSNKids](): true,
	}}
	want := `{"adSNKids":{"type":"object","additionalProperties":{"type":"object","properties":{"s":{"anyOf":[{"$ref":"#/components/schemas/adSNOuter"},{"type":"null","enum":[null]}]},` +
		`"m":{"type":["object","null"],"additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/adSNKids"},{"type":"null","enum":[null]}]}}},"required":["s","m"]}},` +
		`"adSNNode":{"type":"object","properties":{"s":{"type":"string"},"m":{"type":["object","null"],"additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/adSNKids"},{"type":"null","enum":[null]}]}}},"required":["s","m"]},` +
		`"adSNOuter":{"type":"array","items":{"type":"string"}}}`
	check := func(t *testing.T) {
		t.Helper()
		out, err := reflectWith(t, r, reflect.TypeFor[adSNNode]())
		if err != nil {
			t.Fatal(err)
		}
		if got := jsonOf(t, out); got != want {
			t.Errorf("got  %s\n want %s", got, want)
		}
		checkWireAgrees(t, out["adSNNode"], &v)
	}
	check(t)
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		check(t)
	})
}

type (
	// adABNode's field in holds adABInner by value, whose s is written by its
	// pointer MarshalText only where adABNode is addressable; m, promoted
	// through the embedded pointer, holds adABNode again in a map value.
	adABNode struct {
		L  []adABLeaf `json:"l"`
		In adABInner  `json:"in"`
		*adABInner
	}
	adABInner struct {
		S adABLeaves          `json:"s"`
		M map[string]adABNode `json:"m"`
	}
	adABLeaf struct {
		M map[string]adABNode `json:"m"`
	}
	adABLeaves []adABLeaf
)

func (*adABLeaves) MarshalText() ([]byte, error) { return []byte("x"), nil }

// TestNestedFormBuiltApart pins the nested map value error in every root
// order, also when adABNode's map-value form is first met inside adABInner's
// definition built apart. Only the error's path depends on the root order.
func TestNestedFormBuiltApart(t *testing.T) {
	limitStack(t)
	node := adABNode{In: adABInner{S: adABLeaves{}}}
	for _, c := range []struct {
		v    any
		want string
	}{
		{&node, `{"l":null,"in":{"s":"x","m":null}}`},
		{map[string]adABNode{"a": node}, `{"a":{"l":null,"in":{"s":[],"m":null}}}`},
	} {
		if wire, err := json.Marshal(c.v); err != nil || string(wire) != c.want {
			t.Fatalf("wire:\n got  %s, %v\n want %s", wire, err, c.want)
		}
	}
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adABLeaves](): true}}
	inner, nodeT := reflect.TypeFor[adABInner](), reflect.TypeFor[adABNode]()
	fromInner := nestedMapFormWant("adABLeaf.m.additionalProperties", "reflector_test.adABNode", "adABNode")
	fromNode := nestedMapFormWant("adABInner.m.additionalProperties", "reflector_test.adABNode", "adABNode")
	check := func(t *testing.T, roots []reflect.Type, want string) {
		t.Helper()
		if _, err := reflectWith(t, r, roots...); err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", roots, err, want)
		}
	}
	for _, roots := range permutations([]reflect.Type{inner, nodeT}) {
		check(t, roots, fromInner)
	}
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		for _, roots := range permutations([]reflect.Type{inner, nodeT}) {
			want := fromNode
			if roots[0] == inner {
				want = fromInner
			}
			check(t, roots, want)
		}
	})
}

// TestTemplateValueBesideFieldReach pins adCA held at a root, where it is
// addressable, and by value in templates of both adCA and adCB: inside
// adCA's template the map values of adCB are written where nothing is
// addressable, so they refer to adCB's component, the form its template
// gives, never to adCA's string form, in every root order.
func TestTemplateValueBesideFieldReach(t *testing.T) {
	limitStack(t)
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adP](): true}}
	for _, c := range []struct {
		v    any
		want string
	}{
		{adCVAArm{}.JSONSchemaOneOf()[0], `{"v":{"p":{"X":0},"m":null}}`},
		{adCVValZArm{}.JSONSchemaOneOf()[0], `{"v":{"a":{"p":{"X":0},"m":null}}}`},
		{adCVTpl{V: adCA{M: map[string]adCB{"k": {}}}}, `{"v":{"p":{"X":0},"m":{"k":{"a":{"p":{"X":0},"m":null}}}}}`},
	} {
		if got := jsonOf(t, c.v); got != c.want {
			t.Errorf("wire:\n got  %s\n want %s", got, c.want)
		}
	}
	ref := func(name string) string { return `{"$ref":"#/components/schemas/` + name + `"}` }
	nonAddr := `{"p":` + adObjX + `,"m":{"type":["object","null"],"additionalProperties":` + ref("adCB") + `}},"required":["p","m"]}`
	want := `{` + adCAField + `,"adCB":{"type":"object","properties":{"a":{"type":"object","properties":` + nonAddr + `},"required":["a"]},` +
		`"adCVAArm":{"oneOf":[{"type":"object","properties":{"v":{"type":["object","null"],"properties":` + nonAddr + `},"required":["v"]}]},` +
		`"adCVValZArm":{"oneOf":[{"type":"object","properties":{"v":{"anyOf":[` + ref("adCB") + `,{"type":"null","enum":[null]}]}},"required":["v"]}]}}`
	set := []reflect.Type{reflect.TypeFor[adCA](), reflect.TypeFor[adCVAArm](), reflect.TypeFor[adCVValZArm]()}
	check := func(t *testing.T) {
		t.Helper()
		for _, rs := range permutations(set) {
			out, err := reflectWith(t, r, rs...)
			if err != nil {
				t.Errorf("%v: %v", rs, err)
				continue
			}
			if got := jsonOf(t, out); got != want {
				t.Errorf("%v:\n got  %s\n want %s", rs, got, want)
			}
		}
	}
	check(t)
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		check(t)
	})
}

type (
	// adXA's template holds adXA again by value in an interface, so a reach of
	// adXA inside its own template form is not addressable.
	adXA struct {
		P adP `json:"p"`
		X any `json:"x"`
	}
	adXArm struct {
		V any `json:"v"`
	}
	adXHold struct {
		A adXA   `json:"a"`
		G adXArm `json:"g"`
	}
	// adXL reaches adXHold only through its own definition, which a map
	// value of adXB builds when adXL is walked first.
	adXL struct {
		P adP             `json:"p"`
		M map[string]adXB `json:"m"`
		U adXHold         `json:"u"`
	}
	adXB struct {
		A adXL `json:"a"`
	}
)

func (adXArm) JSONSchemaOneOf() []any { return []any{adCVTpl{V: adXA{X: adXA{}}}} }

// TestCutInsideLazyDefinition pins that adXL and adXHold give the same
// outcome in every root order, adXA's refused template value, also when
// adXHold's definition is first built inside adXB's map-value form.
func TestCutInsideLazyDefinition(t *testing.T) {
	limitStack(t)
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adP](): true}}
	want := heldFormWant("adXArm.oneOf[0].v.x", "reflector_test.adXA")
	check := func(t *testing.T) {
		t.Helper()
		for _, rs := range permutations([]reflect.Type{reflect.TypeFor[adXL](), reflect.TypeFor[adXHold]()}) {
			if _, err := reflectWith(t, r, rs...); err == nil || err.Error() != want {
				t.Errorf("%v:\n got  %v\n want %s", rs, err, want)
			}
		}
	}
	check(t)
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		check(t)
	})
}

// heldFormWant is the error for typ held at path inside its own form in a
// template value where it is not addressable while its component is its
// addressable form; heldAddressableWant is the one for the reverse.
func heldFormWant(path, typ string) string {
	return "reflector: " + path + ": " + typ + " is held here inside its own form in a template value, where encoding/json calls no pointer-receiver write method on it or on what it holds by value, " +
		"so it has another form than its component, the form it has where it is addressable, and the value has no component to refer to; " +
		"make it addressable here: hold it, or the value that holds it here by value, through a pointer"
}

func heldAddressableWant(path, typ string) string {
	return "reflector: " + path + ": " + typ + " is held here inside its own form in a template value, where it is addressable and encoding/json calls pointer-receiver write methods on it or on what it holds by value, " +
		"so it has another form than its component, the form it has where it is not addressable, and the value has no component to refer to; " +
		"hold it by value, with no pointer or slice element between it and the interface that holds it"
}

type (
	// adXPArm holds adXA through a pointer and again by value inside it;
	// adXVArm holds it by value and again through a pointer. Met only there,
	// adXA's component is the outer value's form, which the inner one does
	// not write.
	adXPArm struct{}
	adXVArm struct{}
)

func (adXPArm) JSONSchemaOneOf() []any { return []any{adCVTpl{V: &adXA{X: adXA{}}}} }
func (adXVArm) JSONSchemaOneOf() []any { return []any{adCVTpl{V: adXA{X: &adXA{}}}} }

type (
	// adXWArm holds adXA again through adXW, by value; adXDArm holds it
	// again through a pointer to adXD. The error names the inner adXA.
	adXW struct {
		A adXA `json:"a"`
	}
	adXD struct {
		C adXA `json:"c"`
	}
	adXWArm  struct{}
	adXWHold struct {
		A adXA    `json:"a"`
		G adXWArm `json:"g"`
	}
	adXDArm struct{}
)

func (adXWArm) JSONSchemaOneOf() []any { return []any{adCVTpl{V: adXA{X: adXW{}}}} }
func (adXDArm) JSONSchemaOneOf() []any { return []any{adCVTpl{V: adXA{X: &adXD{}}}} }

// TestTemplateValueHoldsItselfOtherWay pins both ways a template value can
// hold adXA again in another form than adXA's component, directly or through
// another type; the error names the inner value. The fixes it names are
// pinned against the wire in reflector/compat.
func TestTemplateValueHoldsItselfOtherWay(t *testing.T) {
	limitStack(t)
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adP](): true}}
	for _, c := range []struct {
		arm        reflect.Type
		tpl        any
		wire, want string
	}{
		{reflect.TypeFor[adXPArm](), adXPArm{}.JSONSchemaOneOf()[0], `{"v":{"p":"p","x":{"p":{"X":0},"x":null}}}`,
			heldFormWant("adXPArm.oneOf[0].v.x", "reflector_test.adXA")},
		{reflect.TypeFor[adXVArm](), adXVArm{}.JSONSchemaOneOf()[0], `{"v":{"p":{"X":0},"x":{"p":"p","x":null}}}`,
			heldAddressableWant("adXVArm.oneOf[0].v.x", "reflector_test.adXA")},
		{reflect.TypeFor[adXWHold](), adXWArm{}.JSONSchemaOneOf()[0], `{"v":{"p":{"X":0},"x":{"a":{"p":{"X":0},"x":null}}}}`,
			heldFormWant("adXWArm.oneOf[0].v.x.a", "reflector_test.adXA")},
		{reflect.TypeFor[adXDArm](), adXDArm{}.JSONSchemaOneOf()[0], `{"v":{"p":{"X":0},"x":{"c":{"p":"p","x":null}}}}`,
			heldAddressableWant("adXDArm.oneOf[0].v.x.c", "reflector_test.adXA")},
	} {
		if got := jsonOf(t, c.tpl); got != c.wire {
			t.Errorf("%v wire:\n got  %s\n want %s", c.arm, got, c.wire)
		}
		if _, err := reflectWith(t, r, c.arm); err == nil || err.Error() != c.want {
			t.Errorf("%v:\n got  %v\n want %s", c.arm, err, c.want)
		}
	}
}

// TestTemplateValueHoldsItself pins adXA, a field of adXHold, whose template
// holds adXA by value and again inside it, with no map on the way: the inner
// value writes p as an object, which adXA's component, the string form, does
// not describe, so the walk refuses it in every root order.
func TestTemplateValueHoldsItself(t *testing.T) {
	limitStack(t)
	if got, want := jsonOf(t, adXArm{}.JSONSchemaOneOf()[0]), `{"v":{"p":{"X":0},"x":{"p":{"X":0},"x":null}}}`; got != want {
		t.Fatalf("wire:\n got  %s\n want %s", got, want)
	}
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adP](): true}}
	want := heldFormWant("adXArm.oneOf[0].v.x", "reflector_test.adXA")
	check := func(t *testing.T) {
		t.Helper()
		for _, rs := range append(permutations([]reflect.Type{reflect.TypeFor[adXA](), reflect.TypeFor[adXArm]()}), roots(reflect.TypeFor[adXHold]())) {
			_, err := reflectWith(t, r, rs...)
			var pe *reflector.PathError
			if err == nil || err.Error() != want || !errors.As(err, &pe) {
				t.Errorf("%v:\n got  %v\n want %s", rs, err, want)
			}
		}
	}
	check(t)
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		check(t)
	})
}

type (
	// adZS's arm is inline, so its template, which holds adZS by value in an
	// interface, is built inside adZS's own definition.
	adZS struct {
		P adP    `json:"p"`
		K adZArm `json:"k"`
	}
	adZArm struct {
		V any `json:"v"`
	}
	// adZL builds adZS's definition inside adZB's map-value form when it is
	// walked first.
	adZL struct {
		P adP             `json:"p"`
		M map[string]adZB `json:"m"`
		U *adZS           `json:"u"`
	}
	adZB struct {
		A adZL `json:"a"`
	}
)

func (adZArm) InlineJSONSchema() {}
func (adZArm) JSONSchemaOneOf() []any {
	return []any{struct {
		V any `json:"v"`
	}{V: adZS{}}}
}

// TestTemplateValueInsideOwnDefinition pins adZS, whose inline arm's
// template holds adZS by value inside adZS's own definition: the value
// writes p as an object, which adZS's component, the string form, does not
// describe, so the walk refuses it in every root order, also when adZS's
// definition is first built inside adZB's map-value form.
func TestTemplateValueInsideOwnDefinition(t *testing.T) {
	limitStack(t)
	if got, want := jsonOf(t, adZArm{}.JSONSchemaOneOf()[0]), `{"v":{"p":{"X":0},"k":{"v":null}}}`; got != want {
		t.Fatalf("wire:\n got  %s\n want %s", got, want)
	}
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adP](): true}}
	want := heldFormWant("adZS.k.oneOf[0].v", "reflector_test.adZS")
	check := func(t *testing.T) {
		t.Helper()
		for _, rs := range append(permutations([]reflect.Type{reflect.TypeFor[adZL](), reflect.TypeFor[adZS]()}), roots(reflect.TypeFor[adZS]()), roots(reflect.TypeFor[adZL]())) {
			if _, err := reflectWith(t, r, rs...); err == nil || err.Error() != want {
				t.Errorf("%v:\n got  %v\n want %s", rs, err, want)
			}
		}
	}
	check(t)
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		check(t)
	})
}

type (
	// adR2A's template holds adR2A again at x, and in map values of adR2B,
	// which the map-value route resolves to adR2B's component; adR3A
	// declares the map before x.
	adR2A struct {
		P adP              `json:"p"`
		X any              `json:"x"`
		M map[string]adR2B `json:"m"`
	}
	adR2B struct {
		A adR2A `json:"a"`
	}
	adR2ArmA struct{}
	adR2ArmB struct{}
	adR2Hold struct {
		A adR2A    `json:"a"`
		K adR2ArmB `json:"k"`
		G adR2ArmA `json:"g"`
	}
	adR3A struct {
		P adP              `json:"p"`
		M map[string]adR3B `json:"m"`
		X any              `json:"x"`
	}
	adR3B struct {
		A adR3A `json:"a"`
	}
	adR3ArmA struct{}
	adR3ArmB struct{}
	adR3Hold struct {
		A adR3A    `json:"a"`
		K adR3ArmB `json:"k"`
		G adR3ArmA `json:"g"`
	}
)

func (adR2ArmA) JSONSchemaOneOf() []any { return []any{adCVTpl{V: adR2A{X: adR2A{}}}} }
func (adR2ArmB) JSONSchemaOneOf() []any { return []any{adCVTpl{V: adR2B{}}} }
func (adR3ArmA) JSONSchemaOneOf() []any { return []any{adCVTpl{V: adR3A{X: adR3A{}}}} }
func (adR3ArmB) JSONSchemaOneOf() []any { return []any{adCVTpl{V: adR3B{}}} }

// TestHeldFormErrorNamesTheOffender pins that the held-form error names x,
// where the template holds the type again by value, whatever the field
// order, and never the map value inside the template, which refers to the
// map-value type's component.
func TestHeldFormErrorNamesTheOffender(t *testing.T) {
	limitStack(t)
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adP](): true}}
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[adR2Hold](), heldFormWant("adR2ArmA.oneOf[0].v.x", "reflector_test.adR2A")},
		{reflect.TypeFor[adR3Hold](), heldFormWant("adR3ArmA.oneOf[0].v.x", "reflector_test.adR3A")},
	} {
		if _, err := reflectWith(t, r, c.root); err == nil || err.Error() != c.want {
			t.Errorf("%v:\n got  %v\n want %s", c.root, err, c.want)
		}
	}
}

type (
	// adDCItem's template value, which an interface holds by value, holds
	// adDCPair values in a map; adDCPair is placed from that value reach and
	// holds adDCItem again through a pointer, where its p is a string.
	adDCItem struct {
		P adP                 `json:"p"`
		M map[string]adDCPair `json:"m"`
	}
	adDCPair struct {
		I *adDCItem `json:"i"`
		P adP       `json:"p"`
	}
	adDCArm struct {
		V any `json:"v"`
	}
	adDCTpl struct {
		V any `json:"v"`
	}
	adDCHold struct {
		T adDCArm `json:"t"`
	}
)

func (adDCArm) JSONSchemaOneOf() []any {
	return []any{adDCTpl{V: adDCItem{M: map[string]adDCPair{"k": {}}}}}
}

// TestMapValuePlacedFromValueReach pins that a map value inside a template
// value refers to adDCPair's component, placed from that value reach, which
// admits what the map value writes: p as an object, and through the pointer
// an adDCItem whose p is a string.
func TestMapValuePlacedFromValueReach(t *testing.T) {
	limitStack(t)
	v := adDCHold{T: adDCArm{V: adDCItem{M: map[string]adDCPair{"k": {I: &adDCItem{}}}}}}
	wire, err := json.Marshal(&v)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"t":{"v":{"p":{"X":0},"m":{"k":{"i":{"p":"p","m":null},"p":{"X":0}}}}}}`; string(wire) != want {
		t.Fatalf("wire:\n got  %s\n want %s", wire, want)
	}
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adP](): true}}
	want := `{"adDCArm":{"oneOf":[{"$ref":"#/components/schemas/adDCTpl"}]},` +
		`"adDCHold":{"type":"object","properties":{"t":{"$ref":"#/components/schemas/adDCArm"}},"required":["t"]},` +
		`"adDCItem":{"type":"object","properties":{"p":{"type":"string"},"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adDCPair"}}},"required":["p","m"]},` +
		`"adDCPair":{"type":"object","properties":{"i":{"anyOf":[{"$ref":"#/components/schemas/adDCItem"},{"type":"null","enum":[null]}]},` +
		`"p":{"type":"object","properties":{"X":{"type":"integer","format":"int64"}},"required":["X"]}},"required":["i","p"]},` +
		`"adDCTpl":{"type":"object","properties":{"v":{"type":["object","null"],"properties":{` +
		`"p":{"type":"object","properties":{"X":{"type":"integer","format":"int64"}},"required":["X"]},` +
		`"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adDCPair"}}},"required":["p","m"]}},"required":["v"]}}`
	roots := []reflect.Type{reflect.TypeFor[adDCHold](), reflect.TypeFor[adDCItem]()}
	check := func(t *testing.T, roots []reflect.Type) {
		t.Helper()
		if got := walkJSON(t, r, roots...); got != want {
			t.Errorf("%v:\n got  %s\n want %s", roots, got, want)
		}
	}
	for _, rs := range append(permutations(roots), roots[:1]) {
		check(t, rs)
	}
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		for _, rs := range append(permutations(roots), roots[:1]) {
			check(t, rs)
		}
	})
}

type (
	// adSANode and adSAInner write JSON through a pointer only, so each is
	// its fields wherever it is; adSAInner's definition is built apart while
	// adSANode's map-value form is built, and meets adSAY there first.
	adSANode struct {
		L  []adSALeaf `json:"l"`
		In adSAInner  `json:"in"`
		Y  *adSAY     `json:"y"`
	}
	adSAInner struct {
		M map[string]adSANode `json:"m"`
	}
	adSALeaf struct {
		M map[string]adSANode `json:"m"`
	}
	adSAY struct {
		P adP              `json:"p"`
		M map[string]adSAY `json:"m"`
	}
)

func (*adSANode) MarshalJSON() ([]byte, error)  { return []byte(`1`), nil }
func (*adSAInner) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

// TestNestedFormOfTypeDefinedApart pins the nested map value error of a type
// whose definition is first built inside another type's definition built
// apart, in every root order.
func TestNestedFormOfTypeDefinedApart(t *testing.T) {
	limitStack(t)
	wire, err := json.Marshal(&adSAY{M: map[string]adSAY{"k": {}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"p":"p","m":{"k":{"p":{"X":0},"m":null}}}`; string(wire) != want {
		t.Fatalf("wire:\n got  %s\n want %s", wire, want)
	}
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{
		reflect.TypeFor[adP](): true, reflect.TypeFor[adSANode](): true, reflect.TypeFor[adSAInner](): true,
	}}
	want := nestedMapFormWant("adSAY.m.additionalProperties", "reflector_test.adSAY", "adSAY")
	roots := []reflect.Type{reflect.TypeFor[adSANode](), reflect.TypeFor[adSAInner]()}
	check := func(t *testing.T, roots []reflect.Type) {
		t.Helper()
		if _, err := reflectWith(t, r, roots...); err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", roots, err, want)
		}
	}
	for _, rs := range append(permutations(roots), roots[:1]) {
		check(t, rs)
	}
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		for _, rs := range append(permutations(roots), roots[:1]) {
			check(t, rs)
		}
	})
}

type (
	// adTagNode is met only inside map values, where its form, the array
	// adHNS's fields write, holds itself again and is its component; its
	// definition, where c is the string MarshalText writes, is never emitted.
	adTagNode struct {
		C    adHNS                `json:"c" minItems:"1"`
		Kids map[string]adTagNode `json:"kids"`
	}
	adTagNodeHolder struct {
		M map[string]adTagNode `json:"m"`
	}
	adTagStrNode struct {
		C    adHNS                   `json:"c" minLength:"1"`
		Kids map[string]adTagStrNode `json:"kids"`
	}
	adTagStrNodeHolder struct {
		M map[string]adTagStrNode `json:"m"`
	}
)

// TestTagsJudgedByTheEmittedRecursiveForm pins that a recursive struct met
// only inside map values has its tags judged by its map-value form, which is
// its component: minItems applies to the array c is written as there, and
// minLength, which applies to the string c is only where it is addressable,
// is refused.
func TestTagsJudgedByTheEmittedRecursiveForm(t *testing.T) {
	limitStack(t)
	v := adTagNodeHolder{M: map[string]adTagNode{"a": {C: adHNS{1}, Kids: map[string]adTagNode{"b": {C: adHNS{2}}}}}}
	wire, err := json.Marshal(&v)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"m":{"a":{"c":[1],"kids":{"b":{"c":[2],"kids":null}}}}}`; string(wire) != want {
		t.Fatalf("wire:\n got  %s\n want %s", wire, want)
	}
	acks := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adHNS](): true}}
	want := `{"adTagNode":{"type":"object","properties":{"c":{"type":["array","null"],"minItems":1,"items":{"type":"integer","format":"int64"}},` +
		`"kids":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adTagNode"}}},"required":["c","kids"]},` +
		`"adTagNodeHolder":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adTagNode"}}},"required":["m"]}}`
	if got := walkJSON(t, acks, reflect.TypeFor[adTagNodeHolder]()); got != want {
		t.Errorf("got  %s\n want %s", got, want)
	}
	if _, err := reflectWith(t, acks, reflect.TypeFor[adTagStrNodeHolder]()); err == nil ||
		err.Error() != "reflector: adTagStrNodeHolder.m.additionalProperties.c: tag minLength does not apply to an array, the JSON type the field is written as" {
		t.Errorf("%v, want the minLength error on the array c", err)
	}
}

type (
	// adTagArm's template holds adTagNode by value in an interface, where it
	// is not addressable, as in a map value; adTagArmP's holds a pointer to it.
	adTagArm struct {
		V any `json:"v"`
	}
	adTagArmP struct {
		V any `json:"v"`
	}
	adTagTpl struct {
		V any `json:"v"`
	}
	adTagValHold struct {
		A adTagArm `json:"a"`
	}
	adTagPtrHold struct {
		A adTagArmP `json:"a"`
	}
	adTagPtrField struct {
		P *adTagNode `json:"p"`
	}
)

func (adTagArm) JSONSchemaOneOf() []any  { return []any{adTagTpl{V: adTagNode{}}} }
func (adTagArmP) JSONSchemaOneOf() []any { return []any{adTagTpl{V: &adTagNode{}}} }

// TestTagsOfRecursiveFormBesideOtherReaches pins, in every root order, the
// tags of adTagNode beside its map values: a template value holding it by
// value writes the same array c, so the document keeps minItems there, while
// a pointer, in a template or at a field, takes the definition, where c is a
// string, and the tag is refused.
func TestTagsOfRecursiveFormBesideOtherReaches(t *testing.T) {
	limitStack(t)
	acks := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adHNS](): true}}
	v := adTagValHold{A: adTagArm{V: adTagNode{C: adHNS{1}, Kids: map[string]adTagNode{"k": {C: adHNS{2}}}}}}
	wire, err := json.Marshal(&v)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"a":{"v":{"c":[1],"kids":{"k":{"c":[2],"kids":null}}}}}`; string(wire) != want {
		t.Fatalf("wire:\n got  %s\n want %s", wire, want)
	}
	if wire, _ := json.Marshal(&adTagPtrField{P: &adTagNode{C: adHNS{1}}}); string(wire) != `{"p":{"c":"h","kids":null}}` {
		t.Fatalf("pointer wire: %s", wire)
	}
	holder := reflect.TypeFor[adTagNodeHolder]()
	doc := `{"adTagArm":{"oneOf":[{"$ref":"#/components/schemas/adTagTpl"}]},` +
		`"adTagNode":{"type":"object","properties":{"c":{"type":["array","null"],"minItems":1,"items":{"type":"integer","format":"int64"}},` +
		`"kids":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adTagNode"}}},"required":["c","kids"]},` +
		`"adTagNodeHolder":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adTagNode"}}},"required":["m"]},` +
		`"adTagTpl":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/adTagNode"},{"type":"null","enum":[null]}]}},"required":["v"]},` +
		`"adTagValHold":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/adTagArm"}},"required":["a"]}}`
	notString := " does not apply to a string, the JSON type the field is written as"
	minItems := "reflector: adTagNode.c: tag minItems" + notString
	for _, c := range []struct {
		other     reflect.Type
		want, err string
	}{
		{reflect.TypeFor[adTagValHold](), doc, ""},
		{reflect.TypeFor[adTagPtrHold](), "", "reflector: adTagArmP.oneOf[0].v.c: tag minItems" + notString},
		{reflect.TypeFor[adTagPtrField](), "", minItems},
	} {
		check := func(t *testing.T, roots []reflect.Type) {
			t.Helper()
			out, err := reflectWith(t, acks, roots...)
			got, gotErr := "", ""
			if err != nil {
				gotErr = err.Error()
			} else {
				got = jsonOf(t, out)
			}
			if got != c.want || gotErr != c.err {
				t.Errorf("%v:\n got  %s%s\n want %s%s", roots, got, gotErr, c.want, c.err)
			}
		}
		for _, roots := range permutations([]reflect.Type{holder, c.other}) {
			check(t, roots)
		}
		t.Run(c.other.Name()+" in caller order", func(t *testing.T) {
			reflector.DisableRootSort(t)
			for _, roots := range permutations([]reflect.Type{holder, c.other}) {
				check(t, roots)
			}
		})
	}
}

type (
	// adEnE writes text through a pointer only, so it is the string "e"
	// where it is addressable and the integer of its kind elsewhere; its
	// integer Enum values fit only the latter.
	adEnE    int
	adEnNode struct {
		E    adEnE               `json:"e"`
		Kids map[string]adEnNode `json:"kids"`
	}
	adEnHolder struct {
		M map[string]adEnNode `json:"m"`
	}
	adHNSField struct {
		F adHNS `json:"f"`
	}
	adTagInArm struct {
		V any `json:"v"`
	}
	adTagInHold struct {
		A adTagInArm `json:"a"`
	}
)

func (*adEnE) MarshalText() ([]byte, error) { return []byte("e"), nil }
func (adEnE) Enum() []any                   { return []any{1, 2} }
func (adTagInArm) JSONSchemaOneOf() []any   { return []any{adTagTpl{V: adTagIn{}}} }

// TestUntakenDefinitionFailure pins that a definition no reach takes fails
// no reach: adEnNode, met only inside map values, has its map-value form as
// its component, where adEnE is an integer its Enum fits, though its
// definition, where adEnE is a string, refuses the Enum values.
func TestUntakenDefinitionFailure(t *testing.T) {
	limitStack(t)
	v := adEnHolder{M: map[string]adEnNode{"a": {E: 1, Kids: map[string]adEnNode{"b": {E: 2}}}}}
	wire, err := json.Marshal(&v)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"m":{"a":{"e":1,"kids":{"b":{"e":2,"kids":null}}}}}`; string(wire) != want {
		t.Fatalf("wire:\n got  %s\n want %s", wire, want)
	}
	acks := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adEnE](): true}}
	want := `{"adEnHolder":{"type":"object","properties":{"m":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adEnNode"}}},"required":["m"]},` +
		`"adEnNode":{"type":"object","properties":{"e":{"type":"integer","enum":[1,2],"format":"int64"},` +
		`"kids":{"type":["object","null"],"additionalProperties":{"$ref":"#/components/schemas/adEnNode"}}},"required":["e","kids"]}}`
	if got := walkJSON(t, acks, reflect.TypeFor[adEnHolder]()); got != want {
		t.Errorf("got  %s\n want %s", got, want)
	}
}

// TestTemplateValueTagsJudgedByItsForm pins that a template value's field is
// judged by the form written there in every root order: adTagIn, held by
// value in an interface, writes the array c that minItems fits, also when a
// field reach of adHNS, the string MarshalText writes, is walked first.
func TestTemplateValueTagsJudgedByItsForm(t *testing.T) {
	limitStack(t)
	wire, err := json.Marshal(adTagTpl{V: adTagIn{C: adHNS{1}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"v":{"c":[1]}}`; string(wire) != want {
		t.Fatalf("wire:\n got  %s\n want %s", wire, want)
	}
	acks := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adHNS](): true}}
	roots := []reflect.Type{reflect.TypeFor[adHNSField](), reflect.TypeFor[adTagInHold]()}
	want := `{"adHNSField":{"type":"object","properties":{"f":{"type":"string"}},"required":["f"]},` +
		`"adTagIn":{"type":"object","properties":{"c":{"type":["array","null"],"minItems":1,"items":{"type":"integer","format":"int64"}}},"required":["c"]},` +
		`"adTagInArm":{"oneOf":[{"$ref":"#/components/schemas/adTagTpl"}]},` +
		`"adTagInHold":{"type":"object","properties":{"a":{"$ref":"#/components/schemas/adTagInArm"}},"required":["a"]},` +
		`"adTagTpl":{"type":"object","properties":{"v":{"anyOf":[{"$ref":"#/components/schemas/adTagIn"},{"type":"null","enum":[null]}]}},"required":["v"]}}`
	check := func(t *testing.T, roots []reflect.Type) {
		t.Helper()
		if got := walkJSON(t, acks, roots...); got != want {
			t.Errorf("%v:\n got  %s\n want %s", roots, got, want)
		}
	}
	for _, rs := range permutations(roots) {
		check(t, rs)
	}
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		for _, rs := range permutations(roots) {
			check(t, rs)
		}
	})
}

type (
	// adVPV is placed from the template's pointer to it, where p is the
	// string MarshalText writes, while its map values write p as an object
	// and hold adVPV again.
	adVPV struct {
		P adP              `json:"p"`
		M map[string]adVPV `json:"m"`
	}
	adVPTpl struct {
		V any `json:"v"`
	}
	adVPArm struct {
		V any `json:"v"`
	}
	adVPNode struct {
		L  []adVPLeaf `json:"l"`
		In adVPInner  `json:"in"`
		A  adVPArm    `json:"a"`
	}
	adVPInner struct {
		M map[string]adVPNode `json:"m"`
	}
	adVPLeaf struct {
		M map[string]adVPNode `json:"m"`
	}
	adVQArm struct {
		V any `json:"v"`
	}
	adVQHold struct {
		A adVQArm `json:"a"`
	}
	adVQNode struct {
		L  []adVQLeaf       `json:"l"`
		In adVQInner        `json:"in"`
		Y  map[string]adVPV `json:"y"`
	}
	adVQInner struct {
		M map[string]adVQNode `json:"m"`
	}
	adVQLeaf struct {
		M map[string]adVQNode `json:"m"`
	}
)

func (adVPArm) InlineJSONSchema()               {}
func (adVPArm) JSONSchemaOneOf() []any          { return []any{adVPTpl{V: &adVPV{}}} }
func (*adVPNode) MarshalJSON() ([]byte, error)  { return []byte(`1`), nil }
func (*adVPInner) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }
func (adVQArm) JSONSchemaOneOf() []any          { return []any{adVPTpl{V: &adVPV{}}} }
func (*adVQNode) MarshalJSON() ([]byte, error)  { return []byte(`1`), nil }
func (*adVQInner) MarshalJSON() ([]byte, error) { return []byte(`1`), nil }

// TestNestedFormOfAddressableValuePlacedType pins the nested map value error
// of adVPV, placed from a template value it is addressable in, when its map
// value is met inside another type's form: the map value writes another form
// than adVPV's component, in every root order.
func TestNestedFormOfAddressableValuePlacedType(t *testing.T) {
	limitStack(t)
	wire, err := json.Marshal(adVPTpl{V: &adVPV{M: map[string]adVPV{"k": {}}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"v":{"p":"p","m":{"k":{"p":{"X":0},"m":null}}}}`; string(wire) != want {
		t.Fatalf("wire:\n got  %s\n want %s", wire, want)
	}
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{
		reflect.TypeFor[adP](): true, reflect.TypeFor[adVPNode](): true, reflect.TypeFor[adVPInner](): true,
		reflect.TypeFor[adVQNode](): true, reflect.TypeFor[adVQInner](): true,
	}}
	want := nestedMapFormWant("adVPV.m.additionalProperties", "reflector_test.adVPV", "adVPV")
	check := func(t *testing.T, roots []reflect.Type) {
		t.Helper()
		if _, err := reflectWith(t, r, roots...); err == nil || err.Error() != want {
			t.Errorf("%v:\n got  %v\n want %s", roots, err, want)
		}
	}
	sets := [][]reflect.Type{{reflect.TypeFor[adVPInner]()}, {reflect.TypeFor[adVQInner](), reflect.TypeFor[adVQHold]()}}
	for _, set := range sets {
		for _, roots := range permutations(set) {
			check(t, roots)
		}
	}
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		for _, set := range sets {
			for _, roots := range permutations(set) {
				check(t, roots)
			}
		}
	})
}

type (
	// adGM is placed from the template's value, where an interface holds it
	// by value and its x holds adGM again by value; adGU's map values hold
	// adGM in map values too.
	adGM struct {
		C    adHNS           `json:"c"`
		X    any             `json:"x"`
		Kids map[string]adGM `json:"kids"`
	}
	adGArm struct {
		V any `json:"v"`
	}
	adGTpl struct {
		V any `json:"v"`
	}
	adGU struct {
		P adP             `json:"p"`
		N map[string]adGM `json:"n"`
		M map[string]adGU `json:"m"`
	}
	adGBoth struct {
		U map[string]adGU `json:"u"`
		A adGArm          `json:"a"`
	}
	// adSBS's inline arm holds a pointer to adSBS, where it is addressable,
	// while the template holds it by value.
	adSBS struct {
		P adP              `json:"p"`
		K adSBArmIn        `json:"k"`
		M map[string]adSBS `json:"m"`
	}
	adSBArmIn struct {
		V any `json:"v"`
	}
	adSBArmV struct {
		V any `json:"v"`
	}
	adSBU struct {
		P adP              `json:"p"`
		N map[string]adSBS `json:"n"`
		M map[string]adSBU `json:"m"`
	}
	adSBBoth struct {
		U map[string]adSBU `json:"u"`
		A adSBArmV         `json:"a"`
	}
)

func (adGArm) JSONSchemaOneOf() []any { return []any{adGTpl{V: adGM{X: adGM{}}}} }
func (adSBArmIn) InlineJSONSchema()   {}
func (adSBArmIn) JSONSchemaOneOf() []any {
	return []any{struct {
		V any `json:"v"`
	}{V: &adSBS{}}}
}
func (adSBArmV) JSONSchemaOneOf() []any { return []any{adGTpl{V: adSBS{}}} }

// TestPlacementFailureInsideAnotherDefinition pins the nested map value error
// of a type whose placement from its template value fails while another
// type's definition is built: the failure stays for every later reach of the
// type, in both sort modes. adSBS writes p as an object by value and as a
// string through the inline arm's pointer.
func TestPlacementFailureInsideAnotherDefinition(t *testing.T) {
	limitStack(t)
	wire, err := json.Marshal(adGTpl{V: adSBS{K: adSBArmIn{V: &adSBS{}}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"v":{"p":{"X":0},"k":{"v":{"p":"p","k":{"v":null},"m":null}},"m":null}}`; string(wire) != want {
		t.Fatalf("wire:\n got  %s\n want %s", wire, want)
	}
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[adP](): true, reflect.TypeFor[adHNS](): true}}
	for _, c := range []struct {
		root reflect.Type
		want string
	}{
		{reflect.TypeFor[adGBoth](), nestedMapFormWant("adGArm.oneOf[0].v.kids.additionalProperties", "reflector_test.adGM", "adGM")},
		{reflect.TypeFor[adSBBoth](), nestedMapFormWant("adSBArmV.oneOf[0].v.m.additionalProperties", "reflector_test.adSBS", "adSBS")},
	} {
		check := func(t *testing.T) {
			t.Helper()
			if _, err := reflectWith(t, r, c.root); err == nil || err.Error() != c.want {
				t.Errorf("%v:\n got  %v\n want %s", c.root, err, c.want)
			}
		}
		check(t)
		t.Run(c.root.Name()+" in caller order", func(t *testing.T) {
			reflector.DisableRootSort(t)
			check(t)
		})
	}
}

type (
	// adBAcct holds a big.Int by value, whose pointer MarshalJSON writes the
	// integer where adBAcct is addressable and is hidden inside sub's map
	// values, which write bal as its fields and hold adBAcct again.
	adBAcct struct {
		Bal big.Int            `json:"bal"`
		Sub map[string]adBAcct `json:"sub"`
	}
	adBHold struct {
		A adBAcct `json:"a"`
	}
	// adCFHold holds adCA at a field beside map values of adCA and a template
	// value of adCB, which an interface holds by value.
	adCFHold struct {
		M   map[string]adCA `json:"m"`
		Arm adCVValZArm     `json:"arm"`
		F   adCA            `json:"f"`
	}
	// adTagMixHold holds adTagIn by value in a template and in map values,
	// both of which write c as the array minItems fits.
	adTagMixHold struct {
		M map[string]adTagIn `json:"m"`
		A adTagInArm         `json:"a"`
	}
)

// TestRefusedFormsInEveryOrder pins shapes the walk refuses although
// encoding/json writes them: a type whose map-value form holds itself beside
// an addressable reach, or a template value, of another form, and a tag
// judged against the definition of a struct no reach writes addressably. The
// error is the same in every root order, in both sort modes.
func TestRefusedFormsInEveryOrder(t *testing.T) {
	limitStack(t)
	wire, err := json.Marshal(&adBHold{A: adBAcct{Bal: *big.NewInt(5), Sub: map[string]adBAcct{"x": {Bal: *big.NewInt(7)}}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"a":{"bal":5,"sub":{"x":{"bal":{},"sub":null}}}}`; string(wire) != want {
		t.Fatalf("wire:\n got  %s\n want %s", wire, want)
	}
	r := &reflector.Reflector{Marshalers: map[reflect.Type]bool{
		reflect.TypeFor[adP](): true, reflect.TypeFor[adHNS](): true, reflect.TypeFor[big.Int](): true,
	}}
	acct, hold := reflect.TypeFor[adBAcct](), reflect.TypeFor[adBHold]()
	ca := reflect.TypeFor[adCA]()
	acctWant := nestedMapFormWant("adBAcct.sub.additionalProperties", "reflector_test.adBAcct", "adBAcct")
	tagWant := "reflector: adTagIn.c: tag minItems does not apply to a string, the JSON type the field is written as"
	sets := []struct {
		set  []reflect.Type
		want string
	}{
		{roots(hold), acctWant},
		{roots(acct), acctWant},
		{roots(hold, acct), acctWant},
		{roots(reflect.TypeFor[adCVValHold](), ca), nestedMapFormWant("adCVValHold.m.additionalProperties", "reflector_test.adCA", "adCA")},
		{roots(reflect.TypeFor[adCVValZHold](), ca), nestedMapFormWant("adCVValZHold.m.additionalProperties", "reflector_test.adCA", "adCA")},
		{roots(reflect.TypeFor[adCFHold]()), nestedMapFormWant("adCFHold.m.additionalProperties", "reflector_test.adCA", "adCA")},
		{roots(reflect.TypeFor[adTagMixHold]()), tagWant},
		{roots(reflect.TypeFor[adTagHolder](), reflect.TypeFor[adTagInHold]()), tagWant},
	}
	check := func(t *testing.T) {
		t.Helper()
		for _, s := range sets {
			for _, rs := range permutations(s.set) {
				if _, err := reflectWith(t, r, rs...); err == nil || err.Error() != s.want {
					t.Errorf("%v:\n got  %v\n want %s", rs, err, s.want)
				}
			}
		}
	}
	check(t)
	t.Run("caller order", func(t *testing.T) {
		reflector.DisableRootSort(t)
		check(t)
	})
}
