package huma

import (
	"encoding/json"
	"reflect"
	"runtime/debug"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/apidoc/crosscheck"
	"github.com/qrotux/wireleaf/include"
	"github.com/qrotux/wireleaf/reflector"
)

// Request bodies json.Unmarshal reads more of than encoding/json writes.
type (
	BoundaryInt struct {
		N int `json:"n"`
	}
	BoundaryBytes struct {
		B []byte `json:"b"`
	}
)

// TestRequestLeniencyRefused pins that a request body json.Unmarshal reads
// without error, but which is not what encoding/json writes, is a 422 at
// validation, at the top, as a map value and as a slice element: null into a
// value that cannot hold it, [null] or numbers into a []byte, null into a
// slice or map whose own write method encoding/json calls, and an array of
// another length, which json.Unmarshal truncates or fills with zero values.
func TestRequestLeniencyRefused(t *testing.T) {
	for _, r := range []decodedRow{
		rowAsDecoded[int](`null`, `null`),
		rowAsDecoded[BoundaryInt](`null|{"n":null}`, `null|{"n":null}`),
		rowAsDecoded[[2]int](`null|[1,2,3]|[1]`, `null|[1,2,3]|[1]`),
		rowAsDecoded[[]byte](`[null]|[1,2]`, `[null]|[1,2]`),
		rowAsDecoded[BoundaryBytes](`{"b":[null]}|{"b":[1,2]}`, `{"b":[null]}|{"b":[1,2]}`),
		rowAsDecoded[CodecMapJ](`null`, `null`),
		rowAsDecoded[CodecListT](`null`, `null`),
	} {
		t.Run(r.name, r.check)
	}
}

// refusedWire returns the bytes GET path answers and fails unless the
// response schema the document serves, components included, refuses them.
func refusedWire(t *testing.T, h humatest.TestAPI, path string) string {
	t.Helper()
	doc := servedDoc(t, h)
	comps := map[string]apidoc.Schema{}
	all, _ := doc["components"].(map[string]any)["schemas"].(map[string]any)
	for n, s := range all {
		comps[n] = opaque(t, schemaJSON(t, s))
	}
	const root = "ServedResponse"
	comps[root] = opaque(t, docSchema(t, h, "paths", path, "get", "responses", "200", "content", "application/json", "schema"))
	val, err := crosscheck.Compile(comps, root)
	if err != nil {
		t.Fatal(err)
	}
	resp := h.Get(path)
	if !isSuccess(resp.Code) {
		t.Fatalf("GET %s = %d: %s", path, resp.Code, resp.Body.String())
	}
	if err := val.Validate(resp.Body.Bytes()); err == nil {
		t.Errorf("GET %s writes %s, which its schema accepts", path, resp.Body.String())
	}
	return resp.Body.String()
}

// Structs reaching BodyPtrJSONRT, whose MarshalJSON has a pointer receiver,
// where encoding/json cannot take its address, and their fixes.
type (
	BoundaryJSONMap struct {
		M map[string]BodyPtrJSONRT `json:"m"`
	}
	BoundaryJSONField struct {
		F BodyPtrJSONRT `json:"f"`
	}
	BoundaryJSONMapP struct {
		M map[string]*BodyPtrJSONRT `json:"m"`
	}
	BoundaryJSONMapV struct {
		M map[string]BodyValJSON `json:"m"`
	}
)

// TestPointerJSONWriterUnaddressableMisdescribed pins that an acknowledged
// pointer JSON writer below a response body, as a map value of a struct or a
// field of a struct body held by value, is described by the component its Set
// delta gives every reach, while encoding/json writes its fields there.
func TestPointerJSONWriterUnaddressableMisdescribed(t *testing.T) {
	v := BodyPtrJSONRT{X: 1}
	for _, c := range []struct {
		name, comp, schema, wire string
		reg                      func(*API)
	}{
		{"map value", "BoundaryJSONMap",
			`{"properties":{"m":{"additionalProperties":{"$ref":"#/components/schemas/BodyPtrJSONRT"},"type":["object","null"]}},"required":["m"],"type":"object"}`,
			`{"m":{"k":{"X":1}}}`, func(a *API) { registerGet(a, "/b", BoundaryJSONMap{M: map[string]BodyPtrJSONRT{"k": v}}) }},
		{"field", "BoundaryJSONField",
			`{"properties":{"f":{"$ref":"#/components/schemas/BodyPtrJSONRT"}},"required":["f"],"type":"object"}`,
			`{"f":{"X":1}}`, func(a *API) { registerGet(a, "/b", BoundaryJSONField{F: v}) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, h := writerFixAPI(t)
			c.reg(a)
			if s := docSchema(t, h, "components", "schemas", c.comp); s != c.schema {
				t.Errorf("%s = %s, want %s", c.comp, s, c.schema)
			}
			if s := docSchema(t, h, "components", "schemas", "BodyPtrJSONRT"); s != `{"type":"string"}` {
				t.Errorf("BodyPtrJSONRT = %s, want the method's string", s)
			}
			if wire := refusedWire(t, h, "/b"); wire != c.wire {
				t.Errorf("GET /b writes %s, want %s", wire, c.wire)
			}
		})
	}
}

// TestPointerJSONWriterUnaddressableFixes pins that holding the writer through
// a pointer, or a value-receiver writer, writes the bytes the document
// describes.
func TestPointerJSONWriterUnaddressableFixes(t *testing.T) {
	v := BodyPtrJSONRT{X: 1}
	for _, c := range []struct {
		name, wire string
		reg        func(*API)
	}{
		{"pointer body", `{"f":"j"}`, func(a *API) { registerGet(a, "/b", &BoundaryJSONField{F: v}) }},
		{"pointer map value", `{"m":{"k":"j"}}`, func(a *API) {
			registerGet(a, "/b", BoundaryJSONMapP{M: map[string]*BodyPtrJSONRT{"k": &v}})
		}},
		{"value receiver", `{"m":{"k":"v"}}`, func(a *API) {
			registerGet(a, "/b", BoundaryJSONMapV{M: map[string]BodyValJSON{"k": {}}})
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, h := writerFixAPI(t)
			c.reg(a)
			if _, wire := servedWire(t, h, "/b"); wire != c.wire {
				t.Errorf("GET /b writes %s, want %s", wire, c.wire)
			}
		})
	}
}

// BoundarySub writes JSON only through a pointer receiver and BoundarySubV
// through a value receiver; both are substituted by a string.
type (
	BoundarySub    struct{ X int }
	BoundarySubV   struct{ X int }
	BoundarySubMap struct {
		M map[string]BoundarySub `json:"m"`
	}
	BoundarySubMapP struct {
		M map[string]*BoundarySub `json:"m"`
	}
)

func (*BoundarySub) MarshalJSON() ([]byte, error) { return []byte(`"j"`), nil }
func (BoundarySubV) MarshalJSON() ([]byte, error) { return []byte(`"v"`), nil }

// boundarySubAPI is an attached API whose reflector substitutes string for
// BoundarySub and BoundarySubV.
func boundarySubAPI(t *testing.T) (*API, humatest.TestAPI) {
	t.Helper()
	subs := map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[BoundarySub]():  {As: reflect.TypeFor[string]()},
		reflect.TypeFor[BoundarySubV](): {As: reflect.TypeFor[string]()},
	}
	a := New(inputsGraph(t), include.DefaultOptions, "t", "1", WithConfig(WithReflector(&reflector.Reflector{Substitutes: subs})))
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	return a, h
}

// TestSubstitutedPointerWriterUnaddressableMisdescribed pins that a
// substituted type with a pointer write method is described by its As where
// encoding/json writes its fields, as the body held by value, which Register's
// by-value check does not refuse for a substituted type, and as a struct's map
// value.
func TestSubstitutedPointerWriterUnaddressableMisdescribed(t *testing.T) {
	v := BoundarySub{X: 1}
	for _, c := range []struct {
		name, schema, wire string
		reg                func(*API)
	}{
		{"body", `{"type":"string"}`, `{"X":1}`, func(a *API) { registerGet(a, "/b", v) }},
		{"map value", `{"$ref":"#/components/schemas/BoundarySubMap"}`, `{"m":{"k":{"X":1}}}`, func(a *API) {
			registerGet(a, "/b", BoundarySubMap{M: map[string]BoundarySub{"k": v}})
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, h := boundarySubAPI(t)
			c.reg(a)
			if s := docSchema(t, h, "paths", "/b", "get", "responses", "200", "content", "application/json", "schema"); s != c.schema {
				t.Errorf("response schema = %s, want %s", s, c.schema)
			}
			if wire := refusedWire(t, h, "/b"); wire != c.wire {
				t.Errorf("GET /b writes %s, want %s", wire, c.wire)
			}
		})
	}
}

// TestSubstitutedPointerWriterUnaddressableFixes pins that holding the
// substituted type through a pointer, or a value-receiver writer, writes the
// As the document describes.
func TestSubstitutedPointerWriterUnaddressableFixes(t *testing.T) {
	v := BoundarySub{X: 1}
	for _, c := range []struct {
		name, wire string
		reg        func(*API)
	}{
		{"pointer body", `"j"`, func(a *API) { registerGet(a, "/b", &v) }},
		{"pointer map value", `{"m":{"k":"j"}}`, func(a *API) {
			registerGet(a, "/b", BoundarySubMapP{M: map[string]*BoundarySub{"k": &v}})
		}},
		{"value receiver", `"v"`, func(a *API) { registerGet(a, "/b", BoundarySubV{}) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, h := boundarySubAPI(t)
			c.reg(a)
			if _, wire := servedWire(t, h, "/b"); wire != c.wire {
				t.Errorf("GET /b writes %s, want %s", wire, c.wire)
			}
		})
	}
}

// BoundaryPair writes its JSON through a value receiver from elements whose
// MarshalText has a pointer receiver; BoundaryPairP holds them through a
// pointer and BoundaryPairV holds elements with a value-receiver MarshalText.
type (
	BoundaryPE    uint8
	BoundaryPEV   uint8
	BoundaryPair  [2]BoundaryPE
	BoundaryPairP [2]*BoundaryPE
	BoundaryPairV [2]BoundaryPEV

	BoundaryPairHold struct {
		P BoundaryPair `json:"p"`
	}
	BoundaryPairPHold struct {
		P BoundaryPairP `json:"p"`
	}
	BoundaryPairVHold struct {
		P BoundaryPairV `json:"p"`
	}
)

func (e *BoundaryPE) MarshalText() ([]byte, error) { return []byte{'a' + byte(*e)}, nil }
func (e BoundaryPEV) MarshalText() ([]byte, error) { return []byte{'a' + byte(e)}, nil }
func (p BoundaryPair) MarshalJSON() ([]byte, error) {
	return json.Marshal([]string{string(rune('a' + p[0])), string(rune('a' + p[1]))})
}
func (p BoundaryPairP) MarshalJSON() ([]byte, error) {
	return json.Marshal([]string{string(rune('a' + *p[0])), string(rune('a' + *p[1]))})
}
func (p BoundaryPairV) MarshalJSON() ([]byte, error) {
	return json.Marshal([]string{string(rune('a' + p[0])), string(rune('a' + p[1]))})
}

// unackedOne is the reflector's refusal of one unacknowledged type of this
// package, up to the type's name.
const unackedOne = "reflector: unacknowledged marshalers: 1 type(s) are reflected from their Go fields or kind, " +
	"which may not match the bytes their codec methods write or read; " +
	"acknowledge each in Reflector.Marshalers and describe the difference with a Set delta, " +
	"or describe it in Reflector.Substitutes: github.com/qrotux/wireleaf/adapters/huma."

// TestPointerTextElementsOfJSONWriterArrayPanic pins that an array with a
// value JSON write method whose elements write text through a pointer is
// refused with the reflector's report on the element, as a response body and
// as a struct field, though Marshalers acknowledges the array.
func TestPointerTextElementsOfJSONWriterArrayPanic(t *testing.T) {
	const elem = "BoundaryPE (pointer-receiver codec: written as its fields when marshalled through a value)"
	a, _ := codecContainerAPI(t, reflect.TypeFor[BoundaryPair]())
	assertPanicsExactly(t, "adapters/huma: describing huma.BoundaryPair: "+unackedOne+elem,
		func() { registerGet(a, "/b", BoundaryPair{0, 1}) })
	a, _ = codecContainerAPI(t, reflect.TypeFor[BoundaryPair]())
	assertPanicsExactly(t, `adapters/huma: reflecting huma.BoundaryPairHold into component "BoundaryPairHold": `+unackedOne+elem,
		func() { registerGet(a, "/h", BoundaryPairHold{P: BoundaryPair{0, 1}}) })
}

// TestPointerTextElementsOfJSONWriterArrayFixes pins that the array registers
// with its elements held through a pointer, or with a value-receiver
// MarshalText, as a response body and as a struct field, and writes the
// elements' text its schema describes.
func TestPointerTextElementsOfJSONWriterArrayFixes(t *testing.T) {
	zero, one := BoundaryPE(0), BoundaryPE(1)
	for _, c := range []struct {
		name, schema, wire string
		reg                func(*API)
		ack                reflect.Type
	}{
		{"pointer elements", `{"items":{"type":["string","null"]},"maxItems":2,"minItems":2,"type":"array"}`, `["a","b"]`,
			func(a *API) { registerGet(a, "/b", BoundaryPairP{&zero, &one}) }, reflect.TypeFor[BoundaryPairP]()},
		{"pointer elements field", `{"$ref":"#/components/schemas/BoundaryPairPHold"}`, `{"p":["a","b"]}`,
			func(a *API) { registerGet(a, "/b", BoundaryPairPHold{P: BoundaryPairP{&zero, &one}}) }, reflect.TypeFor[BoundaryPairP]()},
		{"value receiver", `{"items":{"type":"string"},"maxItems":2,"minItems":2,"type":"array"}`, `["a","b"]`,
			func(a *API) { registerGet(a, "/b", BoundaryPairV{0, 1}) }, reflect.TypeFor[BoundaryPairV]()},
		{"value receiver field", `{"$ref":"#/components/schemas/BoundaryPairVHold"}`, `{"p":["a","b"]}`,
			func(a *API) { registerGet(a, "/b", BoundaryPairVHold{P: BoundaryPairV{0, 1}}) }, reflect.TypeFor[BoundaryPairV]()},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, h := codecContainerAPI(t, c.ack)
			c.reg(a)
			if schema, wire := servedWire(t, h, "/b"); schema != c.schema || wire != c.wire {
				t.Errorf("GET /b: response schema %s writing %s, want %s writing %s", schema, wire, c.schema, c.wire)
			}
		})
	}
}

// BoundaryUTextHold holds SelfUText, which holds itself and has UnmarshalText
// and no write method.
type BoundaryUTextHold struct {
	U SelfUText `json:"u"`
}

// TestSelfHeldTextUnmarshalerFieldPanics pins that a self-holding text
// unmarshaler held by a response struct's field, unlike one as the body, is
// refused until Marshalers acknowledges it: the struct's component serves both
// directions. The test runs in a child process, which fails on a stack
// overflow or a timeout.
func TestSelfHeldTextUnmarshalerFieldPanics(t *testing.T) {
	if !inChild(t, 60*time.Second) {
		return
	}
	debug.SetMaxStack(64 << 20)
	a, _ := selfHeldAPI(t)
	assertPanicsExactly(t, `adapters/huma: reflecting huma.BoundaryUTextHold into component "BoundaryUTextHold": `+unackedOne+
		"SelfUText (text unmarshaler: written as its kind or fields, read only from a JSON string)",
		func() { registerGet(a, "/u", BoundaryUTextHold{U: SelfUText{{}, nil}}) })
}

// TestSelfHeldTextUnmarshalerFieldAcknowledged pins that, acknowledged, the
// field registers and the response validates its written bytes. The test runs
// in a child process, which fails on a stack overflow or a timeout.
func TestSelfHeldTextUnmarshalerFieldAcknowledged(t *testing.T) {
	if !inChild(t, 60*time.Second) {
		return
	}
	debug.SetMaxStack(64 << 20)
	a, h := selfHeldAPI(t, reflect.TypeFor[SelfUText]())
	registerGet(a, "/u", BoundaryUTextHold{U: SelfUText{{}, nil}})
	checkServed(t, h, "/u", `{"$ref":"#/components/schemas/BoundaryUTextHold"}`, `{"u":[[],null]}`)
}
