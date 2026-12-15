package huma

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/reflector"
)

type IntRangeLevel int8

// IntRangeProvided shares one schema between every reach.
type IntRangeProvided int8

var intRangeProvidedSchema = &humav2.Schema{Type: "integer", Format: "int32"}

func (IntRangeProvided) Schema(humav2.Registry) *humav2.Schema { return intRangeProvidedSchema }

type IntRangeCodec int8

func (IntRangeCodec) MarshalJSON() ([]byte, error) { return []byte(`0`), nil }

// IntRangeTransformed marks its schema, so a test sees huma's answer kept.
type IntRangeTransformed int8

func (IntRangeTransformed) TransformSchema(_ humav2.Registry, s *humav2.Schema) *humav2.Schema {
	s.Description = "transformed"
	return s
}

type IntRangeSubKey struct{ A, B string }

func schemaJSON(t *testing.T, s any) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const int8Rule = `{"format":"int8","maximum":127,"minimum":-128,"type":"integer"}`

func TestHumaPathIntegerParams(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	humav2.Register(api, humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x"},
		func(context.Context, *struct {
			I8    int8                `query:"i8"`
			Level IntRangeLevel       `query:"level"`
			U     uint                `query:"u"`
			Min   int8                `query:"min" minimum:"-5"`
			Prov  IntRangeProvided    `query:"prov"`
			Codec IntRangeCodec       `query:"codec"`
			Tr    IntRangeTransformed `query:"tr"`
		}) (*struct{}, error) {
			return nil, nil
		})
	op := docOp(t, api, "/x", "get")
	for name, want := range map[string]string{
		"i8":    int8Rule,
		"level": int8Rule,
		"u":     `{"format":"uint64","minimum":0,"type":"integer"}`,
		"min":   `{"format":"int8","maximum":127,"minimum":-5,"type":"integer"}`,
		"prov":  `{"format":"int32","type":"integer"}`,
		"codec": `{"format":"int32","type":"integer"}`,
		"tr":    `{"description":"transformed","format":"int32","type":"integer"}`,
	} {
		if got := schemaJSON(t, paramSchema(t, op, "query", name)); got != want {
			t.Errorf("query %s = %s, want %s", name, got, want)
		}
	}
	if s := intRangeProvidedSchema; s.Format != "int32" || s.Minimum != nil || s.Maximum != nil {
		t.Errorf("the provider's schema changed: %+v", s)
	}
}

func TestHumaPathIntegerBodies(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	humav2.Register(api, humav2.Operation{OperationID: "put-s", Method: http.MethodPut, Path: "/s"},
		func(context.Context, *struct{ Body []uint16 }) (*struct{}, error) { return nil, nil })
	humav2.Register(api, humav2.Operation{OperationID: "put-m", Method: http.MethodPut, Path: "/m"},
		func(context.Context, *struct{ Body map[string]int8 }) (*struct{}, error) { return nil, nil })
	humav2.Register(api, humav2.Operation{OperationID: "put-p", Method: http.MethodPut, Path: "/p"},
		func(context.Context, *struct{ Body []*int8 }) (*struct{}, error) { return nil, nil })
	humav2.Register(api, humav2.Operation{OperationID: "put-v", Method: http.MethodPut, Path: "/v"},
		func(context.Context, *struct{ Body []IntRangeProvided }) (*struct{}, error) { return nil, nil })
	for _, c := range []struct{ path, key, want string }{
		{"/s", "items", `{"format":"uint16","maximum":65535,"minimum":0,"type":"integer"}`},
		{"/m", "additionalProperties", int8Rule},
		{"/p", "items", `{"format":"int8","maximum":127,"minimum":-128,"type":["integer","null"]}`},
		{"/v", "items", `{"format":"int32","type":"integer"}`},
	} {
		s := bodySchema(t, api, docOp(t, api, c.path, "put"))
		if got := schemaJSON(t, s[c.key]); got != c.want {
			t.Errorf("%s body %s = %s, want %s", c.path, c.key, got, c.want)
		}
	}
	if s := intRangeProvidedSchema; s.Format != "int32" || s.Minimum != nil || s.Maximum != nil {
		t.Errorf("the provider's schema changed: %+v", s)
	}
}

// TestHumaPathIntegerSubstituteAs pins that a substitute's integer As reads as
// the reflector describes it, at the top level and as an element.
func TestHumaPathIntegerSubstituteAs(t *testing.T) {
	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[IntRangeSubKey](): {As: reflect.TypeFor[int8]()},
	}}
	_, api := humatest.New(t, NewConfig("t", "1", WithReflector(r)))
	humav2.Register(api, humav2.Operation{OperationID: "put-ks", Method: http.MethodPut, Path: "/ks"},
		func(context.Context, *struct{ Body []IntRangeSubKey }) (*struct{}, error) { return nil, nil })
	if got := putBody[IntRangeSubKey](t, api, "/k"); got != int8Rule {
		t.Errorf("substituted body = %s, want %s", got, int8Rule)
	}
	if got := schemaJSON(t, bodySchema(t, api, docOp(t, api, "/ks", "put"))["items"]); got != int8Rule {
		t.Errorf("substituted element = %s, want %s", got, int8Rule)
	}
}

func TestHumaPathIntegerValidates(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	var gotQ int8
	humav2.Register(api, humav2.Operation{OperationID: "get-q", Method: http.MethodGet, Path: "/q"},
		func(_ context.Context, in *struct {
			Q int8 `query:"q"`
		}) (*struct{}, error) {
			gotQ = in.Q
			return nil, nil
		})
	humav2.Register(api, humav2.Operation{OperationID: "post-b", Method: http.MethodPost, Path: "/b"},
		func(context.Context, *struct{ Body []int8 }) (*struct{}, error) { return nil, nil })

	if resp := api.Get("/q?q=200"); resp.Code != http.StatusUnprocessableEntity {
		t.Errorf("GET /q?q=200 = %d, want 422 (handler saw %d): %s", resp.Code, gotQ, resp.Body.String())
	}
	if resp := api.Get("/q?q=127"); resp.Code >= 300 || gotQ != 127 {
		t.Errorf("GET /q?q=127 = %d, handler saw %d, want 2xx and 127: %s", resp.Code, gotQ, resp.Body.String())
	}
	resp := api.Post("/b", strings.NewReader(`[200]`))
	if resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), `"location":"body[0]"`) {
		t.Errorf("POST /b [200] = %d %s, want 422 at body[0]", resp.Code, resp.Body.String())
	}
}

type intRangeField[T any] struct{ V T }

// TestIntegerKindMatchesReflector pins integerKind to the literal rule for each
// integer kind and to the reflector's schema for a lone field of that kind, so
// both a change in the rule and a kind indexed to the wrong field fail here.
func TestIntegerKindMatchesReflector(t *testing.T) {
	wordFormat, wordMin, wordMax, uwordFormat, uwordMax := "int64", "nil", "nil", "uint64", "nil"
	if strconv.IntSize == 32 {
		wordFormat, wordMin, wordMax, uwordFormat, uwordMax = "int32", "-2147483648", "2147483647", "uint32", "4294967295"
	}
	for _, c := range []struct {
		typ              reflect.Type
		format, min, max string
	}{
		{reflect.TypeFor[intRangeField[int]](), wordFormat, wordMin, wordMax},
		{reflect.TypeFor[intRangeField[int8]](), "int8", "-128", "127"},
		{reflect.TypeFor[intRangeField[int16]](), "int16", "-32768", "32767"},
		{reflect.TypeFor[intRangeField[int32]](), "int32", "-2147483648", "2147483647"},
		{reflect.TypeFor[intRangeField[int64]](), "int64", "nil", "nil"},
		{reflect.TypeFor[intRangeField[uint]](), uwordFormat, "0", uwordMax},
		{reflect.TypeFor[intRangeField[uint8]](), "uint8", "0", "255"},
		{reflect.TypeFor[intRangeField[uint16]](), "uint16", "0", "65535"},
		{reflect.TypeFor[intRangeField[uint32]](), "uint32", "0", "4294967295"},
		{reflect.TypeFor[intRangeField[uint64]](), "uint64", "0", "nil"},
	} {
		k := c.typ.Field(0).Type.Kind()
		format, lo, hi, ok := integerKind(k)
		if !ok || format != c.format || ptrStr(lo) != c.min || ptrStr(hi) != c.max {
			t.Errorf("integerKind(%v) = %q %s %s %v, want %q %s %s", k, format, ptrStr(lo), ptrStr(hi), ok, c.format, c.min, c.max)
		}
		comps, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{c.typ}, map[reflect.Type]string{c.typ: "F"})
		if err != nil {
			t.Fatalf("%v: %v", k, err)
		}
		want := comps["F"].Props[0].Schema
		if format != want.Format || ptrStr(lo) != ptrStr(want.Minimum) || ptrStr(hi) != ptrStr(want.Maximum) {
			t.Errorf("integerKind(%v) = %q %s %s, reflector field %q %s %s", k, format, ptrStr(lo), ptrStr(hi),
				want.Format, ptrStr(want.Minimum), ptrStr(want.Maximum))
		}
	}
	for _, k := range []reflect.Kind{reflect.Float64, reflect.String, reflect.Uintptr, reflect.Bool} {
		if _, _, _, ok := integerKind(k); ok {
			t.Errorf("integerKind(%v) reports an integer rule", k)
		}
	}
}

func ptrStr(p *float64) string {
	if p == nil {
		return "nil"
	}
	b, _ := json.Marshal(*p)
	return string(b)
}
