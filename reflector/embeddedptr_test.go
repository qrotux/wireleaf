package reflector_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

type EmbPtrBase struct {
	F int      `json:"f"`
	P *int     `json:"p"`
	S []string `json:"s"`
	O int      `json:"o,omitempty"`
}

type (
	embPtrTop struct {
		*EmbPtrBase
		A int `json:"a"`
	}
	embPtrValue struct {
		EmbPtrBase
		A int `json:"a"`
	}
	embPtrShadow struct {
		*EmbPtrBase
		F string `json:"f"`
	}
	EmbPtrInnerB struct {
		B int `json:"b"`
	}
	EmbPtrMidPtr struct {
		*EmbPtrInnerB
		M int `json:"m"`
	}
	EmbPtrMidVal struct {
		EmbPtrInnerB
		M int `json:"m"`
	}
	embPtrPtrPtr struct {
		*EmbPtrMidPtr
		A int `json:"a"`
	}
	embPtrPtrVal struct {
		*EmbPtrMidVal
		A int `json:"a"`
	}
	embPtrValPtr struct {
		EmbPtrMidPtr
		A int `json:"a"`
	}
)

const (
	embPtrInt     = `{"type":"integer","format":"int64"}`
	embPtrNullInt = `{"type":["integer","null"],"format":"int64"}`
	embPtrNullArr = `{"type":["array","null"],"items":{"type":"string"}}`
)

// TestEmbeddedPointerPromotedFieldsAreOptional pins that a field promoted
// through an embedded pointer is optional, keeping the null its policy verdict
// gives: encoding/json omits every promoted field of a nil embedded pointer.
func TestEmbeddedPointerPromotedFieldsAreOptional(t *testing.T) {
	for _, c := range []struct {
		value any
		rows  []compPropWant
	}{
		{embPtrTop{}, []compPropWant{
			{"f", embPtrInt, false}, {"p", embPtrNullInt, false}, {"s", embPtrNullArr, false},
			{"o", embPtrInt, false}, {"a", embPtrInt, true},
		}},
		{embPtrValue{}, []compPropWant{
			{"f", embPtrInt, true}, {"p", embPtrNullInt, true}, {"s", embPtrNullArr, true},
			{"o", embPtrInt, false}, {"a", embPtrInt, true},
		}},
		{embPtrShadow{}, []compPropWant{
			{"f", `{"type":"string"}`, true}, {"p", embPtrNullInt, false}, {"s", embPtrNullArr, false},
			{"o", embPtrInt, false},
		}},
		{embPtrPtrPtr{}, []compPropWant{{"b", embPtrInt, false}, {"m", embPtrInt, false}, {"a", embPtrInt, true}}},
		{embPtrPtrVal{}, []compPropWant{{"b", embPtrInt, false}, {"m", embPtrInt, false}, {"a", embPtrInt, true}}},
		{embPtrValPtr{}, []compPropWant{{"b", embPtrInt, false}, {"m", embPtrInt, true}, {"a", embPtrInt, true}}},
	} {
		name := reflect.TypeOf(c.value).Name()
		t.Run(name, func(t *testing.T) {
			out := reflectComp(t, c.value)
			checkCompProps(t, out, name, c.rows)
			if n := len(out[name].Props); n != len(c.rows) {
				t.Errorf("%s has %d properties, want %d", name, n, len(c.rows))
			}
			checkEmbeddedPointerWire(t, out[name], c.value)
		})
	}
}

// checkEmbeddedPointerWire is the oracle: the zero value, whose embedded
// pointers are nil, writes exactly the required keys, and the value with every
// embedded pointer set writes null only where the schema admits it.
func checkEmbeddedPointerWire(t *testing.T, top *apidoc.IRNode, zero any) {
	t.Helper()
	body := marshalObject(t, zero)
	for _, p := range top.Props {
		if _, ok := body[p.Name]; ok != p.Required {
			t.Errorf("zero value: %q written = %v, but required = %v", p.Name, ok, p.Required)
		}
	}
	filled := reflect.New(reflect.TypeOf(zero)).Elem()
	setEmbeddedPointers(filled)
	for k, raw := range marshalObject(t, filled.Interface()) {
		p, ok := propOf(top, k)
		if !ok {
			t.Errorf("filled value: key %q is not declared", k)
			continue
		}
		b, _ := p.Schema.MarshalJSON()
		if string(raw) == "null" && !strings.Contains(string(b), `"null"`) {
			t.Errorf("filled value: %q is null, but its schema %s does not admit null", k, b)
		}
	}
}

func marshalObject(t *testing.T, v any) map[string]json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("wire %s is not an object: %v", raw, err)
	}
	return body
}

// setEmbeddedPointers allocates every nil embedded pointer to a struct in v,
// at every depth.
func setEmbeddedPointers(v reflect.Value) {
	for i := range v.NumField() {
		f, sf := v.Field(i), v.Type().Field(i)
		if !sf.Anonymous || !sf.IsExported() {
			continue
		}
		if f.Kind() == reflect.Pointer && f.Type().Elem().Kind() == reflect.Struct {
			f.Set(reflect.New(f.Type().Elem()))
			f = f.Elem()
		}
		if f.Kind() == reflect.Struct {
			setEmbeddedPointers(f)
		}
	}
}

// TestEmbeddedPointerLiftFollowsACustomPolicy pins that the lift applies to
// the verdict a custom policy gives, after it.
func TestEmbeddedPointerLiftFollowsACustomPolicy(t *testing.T) {
	allNull := func(reflect.StructField) apidoc.Verdict { return apidoc.VerdictNull }
	out, err := (&reflector.Reflector{Nullability: allNull}).ReflectComponents([]reflect.Type{reflect.TypeFor[embPtrTop]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkCompProps(t, out, "embPtrTop", []compPropWant{
		{"f", embPtrNullInt, false}, {"o", embPtrNullInt, false}, {"a", embPtrNullInt, true},
	})
}
