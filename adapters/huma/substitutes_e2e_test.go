package huma

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/adapters/huma/internal/collide"
	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/include"
	"github.com/qrotux/wireleaf/jsonshape"
	"github.com/qrotux/wireleaf/reflector"
)

// SubNullText writes null when not Valid, the way a database null type does.
type SubNullText struct {
	S     string
	Valid bool
}

func (n SubNullText) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return []byte("null"), nil
	}
	return json.Marshal(n.S)
}

func (n *SubNullText) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*n = SubNullText{}
		return nil
	}
	n.Valid = true
	return json.Unmarshal(b, &n.S)
}

type SubTextBody struct {
	Note SubNullText `json:"note"`
}

// SubTarget is the As of SubRef: a named struct component reached only through SubRef.
type SubTarget struct {
	Name string `json:"name"`
}

type SubRef struct{ t SubTarget }

func (r SubRef) MarshalJSON() ([]byte, error) { return json.Marshal(r.t) }

func (r *SubRef) UnmarshalJSON(b []byte) error { return json.Unmarshal(b, &r.t) }

type SubRefBody struct {
	Ref SubRef `json:"ref"`
}

func substitutesAPI(t *testing.T, subs map[reflect.Type]reflector.Substitute) (humatest.TestAPI, *Registry) {
	t.Helper()
	cfg := NewConfig("t", "1", WithReflector(&reflector.Reflector{Substitutes: subs}))
	_, api := humatest.New(t, cfg)
	return api, BridgeOf(cfg.OpenAPI)
}

func TestSubstituteNullTextPassesRequestValidation(t *testing.T) {
	api, _ := substitutesAPI(t, map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[SubNullText](): {As: reflect.TypeFor[string](), Null: true},
	})
	humav2.Register(api, humav2.Operation{OperationID: "put-text", Method: http.MethodPut, Path: "/text"},
		func(_ context.Context, in *struct{ Body SubTextBody }) (*bodyOut[SubTextBody], error) {
			return &bodyOut[SubTextBody]{Body: in.Body}, nil
		})

	for _, body := range []string{`{"note":null}`, `{"note":"x"}`} {
		if r := api.Put("/text", strings.NewReader(body)); r.Code != http.StatusOK {
			t.Fatalf("%s = %d: %s", body, r.Code, r.Body.String())
		}
	}
	if r := api.Put("/text", strings.NewReader(`{"note":1}`)); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf(`{"note":1} = %d (must be 422): %s`, r.Code, r.Body.String())
	}
}

// An As component reached only through its substituted type gets its owner, so
// it is served typed and validated rather than opaque.
func TestSubstituteAsComponentIsServedWithItsSchema(t *testing.T) {
	api, bridge := substitutesAPI(t, map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[SubRef](): {As: reflect.TypeFor[SubTarget]()},
	})
	humav2.Register(api, humav2.Operation{OperationID: "put-ref", Method: http.MethodPut, Path: "/ref"},
		func(_ context.Context, in *struct{ Body SubRefBody }) (*bodyOut[SubRefBody], error) {
			return &bodyOut[SubRefBody]{Body: in.Body}, nil
		})

	if got := bridge.TypeFromRef(apidoc.RefPrefix + "SubTarget"); got != reflect.TypeFor[SubTarget]() {
		t.Fatalf("TypeFromRef(SubTarget) = %v, want %v", got, reflect.TypeFor[SubTarget]())
	}
	if s := bridge.SchemaFromRef(apidoc.RefPrefix + "SubTarget"); s == nil || s.Type != "object" {
		t.Fatalf("SubTarget is not served typed: %#v", s)
	}
	if _, ok := bridge.Components().Get("SubRef"); ok {
		t.Fatal("SubRef became a component")
	}
	if r := api.Put("/ref", strings.NewReader(`{"ref":{"name":"x"}}`)); r.Code != http.StatusOK {
		t.Fatalf("valid ref = %d: %s", r.Code, r.Body.String())
	}
	r := api.Put("/ref", strings.NewReader(`{"ref":{}}`))
	if r.Code != http.StatusUnprocessableEntity || !strings.Contains(r.Body.String(), "expected required property name to be present") {
		t.Fatalf("ref without name = %d (must be 422 naming the property): %s", r.Code, r.Body.String())
	}
}

type subCollideBody struct {
	A Addr          `json:"a"`
	K collide.Addr  `json:"k"`
	R *subRootTwice `json:"r"`
}

type subRootTwice struct {
	Name string `json:"name"`
}

type stubSubstituter map[reflect.Type]reflector.Substitute

func (s stubSubstituter) SubstituteOf(t reflect.Type) (reflector.Substitute, bool) {
	sub, ok := s[apidoc.DerefType(t)]
	return sub, ok
}

func TestAuxTypesSkipsSubstitutedTypes(t *testing.T) {
	addr, kAddr := reflect.TypeFor[Addr](), reflect.TypeFor[collide.Addr]()

	if got := auxTypes(reflect.TypeFor[subCollideBody](), nil)["Addr"]; !slices.Contains(got, kAddr) {
		t.Fatalf("without a substituter Addr candidates = %v, want collide.Addr among them", got)
	}

	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{kAddr: {As: reflect.TypeFor[string]()}}}
	if got := auxTypes(reflect.TypeFor[subCollideBody](), r)["Addr"]; !slices.Equal(got, []reflect.Type{addr}) {
		t.Fatalf("Addr candidates = %v, want only %v", got, addr)
	}

	// A substituted type reached by a field walks as its As; the root walks by its own fields.
	stub := stubSubstituter{
		reflect.TypeFor[subCollideBody](): {As: reflect.TypeFor[string]()},
		reflect.TypeFor[subRootTwice]():   {As: reflect.TypeFor[SubTarget]()},
	}
	got := auxTypes(reflect.TypeFor[subCollideBody](), stub)
	if _, ok := got["subRootTwice"]; ok {
		t.Fatalf("substituted subRootTwice is a candidate: %v", got)
	}
	for _, n := range []string{"subCollideBody", "SubTarget"} {
		if len(got[n]) != 1 {
			t.Fatalf("candidates of %s = %v, want one", n, got[n])
		}
	}
}

// putBody registers PUT path with body type B and returns the request body schema the document serves.
func putBody[B any](t *testing.T, api humatest.TestAPI, path string) string {
	t.Helper()
	humav2.Register(api, humav2.Operation{OperationID: "put" + strings.ReplaceAll(path, "/", "-"), Method: http.MethodPut, Path: path},
		func(context.Context, *struct{ Body B }) (*struct{}, error) { return nil, nil })
	var node any = servedDoc(t, api)
	for _, k := range []string{"paths", path, "put", "requestBody", "content", "application/json", "schema"} {
		m, ok := node.(map[string]any)
		if !ok {
			t.Fatalf("served document has no %q on the way to the %s request schema", k, path)
		}
		node = m[k]
	}
	raw, err := json.Marshal(node)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestSubstitutedBodyIsDescribedByAs(t *testing.T) {
	api, bridge := substitutesAPI(t, map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[SubNullText](): {As: reflect.TypeFor[string](), Null: true},
	})
	// A bare body takes no null from Null: only an element does.
	if got, want := putBody[SubNullText](t, api, "/bare"), `{"type":"string"}`; got != want {
		t.Fatalf("/bare request schema = %s, want %s", got, want)
	}
	if _, ok := bridge.Components().Get("SubNullText"); ok {
		t.Fatal("SubNullText became a component")
	}
	if r := api.Put("/bare", strings.NewReader(`"x"`)); r.Code >= 300 {
		t.Fatalf(`"x" = %d: %s`, r.Code, r.Body.String())
	}
	if r := api.Put("/bare", strings.NewReader(`1`)); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("1 = %d (must be 422): %s", r.Code, r.Body.String())
	}
}

func TestSubstitutedElementAdmitsNull(t *testing.T) {
	subs := map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[SubNullText](): {As: reflect.TypeFor[string](), Null: true},
		reflect.TypeFor[SubRef]():      {As: reflect.TypeFor[SubTarget](), Null: true},
	}
	api, _ := substitutesAPI(t, subs)
	if got, want := putBody[[]SubNullText](t, api, "/texts"), `{"items":{"type":["string","null"]},"type":["array","null"]}`; got != want {
		t.Fatalf("/texts request schema = %s, want %s", got, want)
	}
	if r := api.Put("/texts", strings.NewReader(`[null,"x"]`)); r.Code >= 300 {
		t.Fatalf(`[null,"x"] = %d: %s`, r.Code, r.Body.String())
	}
	if r := api.Put("/texts", strings.NewReader(`[1]`)); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("[1] = %d (must be 422): %s", r.Code, r.Body.String())
	}

	// The served document is built once, so the second body needs an API of its own.
	api, _ = substitutesAPI(t, subs)
	want := `{"items":{"anyOf":[{"$ref":"#/components/schemas/SubTarget"},{"enum":[null],"type":"null"}]},"type":["array","null"]}`
	if got := putBody[[]SubRef](t, api, "/refs"); got != want {
		t.Fatalf("/refs request schema = %s, want %s", got, want)
	}
	if r := api.Put("/refs", strings.NewReader(`[null,{"name":"x"}]`)); r.Code >= 300 {
		t.Fatalf(`[null,{"name":"x"}] = %d: %s`, r.Code, r.Body.String())
	}
	if r := api.Put("/refs", strings.NewReader(`[{}]`)); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("[{}] = %d (must be 422): %s", r.Code, r.Body.String())
	}
}

// SubTableText stands in for a library type the reflector's built-in table describes.
type SubTableText struct {
	String string
	Valid  bool
}

func (n SubTableText) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return []byte("null"), nil
	}
	return json.Marshal(n.String)
}

func (n *SubTableText) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*n = SubTableText{}
		return nil
	}
	n.Valid = true
	return json.Unmarshal(b, &n.String)
}

// tableReflector reports SubTableText the way the built-in table reports a library type.
type tableReflector struct{ *reflector.Reflector }

func (r tableReflector) SubstituteOf(t reflect.Type) (reflector.Substitute, bool) {
	if apidoc.DerefType(t) == reflect.TypeFor[SubTableText]() {
		return reflector.Substitute{As: reflect.TypeFor[string](), Null: true}, true
	}
	return r.Reflector.SubstituteOf(t)
}

func TestTableTypeBodyIsDescribedByAs(t *testing.T) {
	cfg := NewConfig("t", "1", WithReflector(tableReflector{&reflector.Reflector{}}))
	_, api := humatest.New(t, cfg)
	if got, want := putBody[SubTableText](t, api, "/table"), `{"type":"string"}`; got != want {
		t.Fatalf("/table request schema = %s, want %s", got, want)
	}
	if _, ok := BridgeOf(cfg.OpenAPI).Components().Get("SubTableText"); ok {
		t.Fatal("SubTableText is documented by its Go fields")
	}
}

type SubEmbedded struct {
	X string `json:"x"`
}

type subEmbedOnly struct{ SubEmbedded }

type subEmbedAndField struct {
	SubEmbedded
	F SubEmbedded `json:"f"`
}

// An embedded struct encoding/json flattens is not substituted, as in the reflector; a field of the same type still is.
func TestAuxTypesKeepsEmbeddedTypes(t *testing.T) {
	stub := stubSubstituter{reflect.TypeFor[SubEmbedded](): {As: reflect.TypeFor[SubTarget]()}}

	got := auxTypes(reflect.TypeFor[subEmbedOnly](), stub)
	if len(got["SubEmbedded"]) != 1 || len(got["SubTarget"]) != 0 {
		t.Fatalf("embedded: candidates = %v, want SubEmbedded and no SubTarget", got)
	}
	got = auxTypes(reflect.TypeFor[subEmbedAndField](), stub)
	if len(got["SubEmbedded"]) != 1 || len(got["SubTarget"]) != 1 {
		t.Fatalf("embedded and field: candidates = %v, want one SubEmbedded and one SubTarget", got)
	}
}

func TestSubstitutedMapValueAdmitsNull(t *testing.T) {
	subs := map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[SubNullText](): {As: reflect.TypeFor[string](), Null: true},
		reflect.TypeFor[SubRef]():      {As: reflect.TypeFor[SubTarget](), Null: true},
	}
	api, _ := substitutesAPI(t, subs)
	if got, want := putBody[map[string]SubNullText](t, api, "/texts"), `{"additionalProperties":{"type":["string","null"]},"type":["object","null"]}`; got != want {
		t.Fatalf("/texts request schema = %s, want %s", got, want)
	}
	if r := api.Put("/texts", strings.NewReader(`{"a":null,"b":"x"}`)); r.Code >= 300 {
		t.Fatalf(`{"a":null,"b":"x"} = %d: %s`, r.Code, r.Body.String())
	}
	if r := api.Put("/texts", strings.NewReader(`{"a":1}`)); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf(`{"a":1} = %d (must be 422): %s`, r.Code, r.Body.String())
	}

	api, _ = substitutesAPI(t, subs)
	want := `{"additionalProperties":{"anyOf":[{"$ref":"#/components/schemas/SubTarget"},{"enum":[null],"type":"null"}]},"type":["object","null"]}`
	if got := putBody[map[string]SubRef](t, api, "/refs"); got != want {
		t.Fatalf("/refs request schema = %s, want %s", got, want)
	}
	if r := api.Put("/refs", strings.NewReader(`{"a":null,"b":{"name":"x"}}`)); r.Code >= 300 {
		t.Fatalf(`{"a":null,"b":{"name":"x"}} = %d: %s`, r.Code, r.Body.String())
	}
	if r := api.Put("/refs", strings.NewReader(`{"a":{}}`)); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf(`{"a":{}} = %d (must be 422): %s`, r.Code, r.Body.String())
	}
}

func TestSubstitutedPointerElementAdmitsNull(t *testing.T) {
	subs := map[reflect.Type]reflector.Substitute{reflect.TypeFor[SubNullText](): {As: reflect.TypeFor[string]()}}

	api, _ := substitutesAPI(t, subs)
	if got, want := putBody[[]*SubNullText](t, api, "/texts"), `{"items":{"type":["string","null"]},"type":["array","null"]}`; got != want {
		t.Fatalf("/texts request schema = %s, want %s", got, want)
	}
	if r := api.Put("/texts", strings.NewReader(`[null,"x"]`)); r.Code >= 300 {
		t.Fatalf(`[null,"x"] = %d: %s`, r.Code, r.Body.String())
	}

	api, _ = substitutesAPI(t, subs)
	if got, want := putBody[map[string]*SubNullText](t, api, "/map"), `{"additionalProperties":{"type":["string","null"]},"type":["object","null"]}`; got != want {
		t.Fatalf("/map request schema = %s, want %s", got, want)
	}
	if r := api.Put("/map", strings.NewReader(`{"a":null,"b":"x"}`)); r.Code >= 300 {
		t.Fatalf(`{"a":null,"b":"x"} = %d: %s`, r.Code, r.Body.String())
	}
}

// subProvidedTexts declares its own huma schema; the bridge must not edit it.
type subProvidedTexts []SubNullText

var subProvidedSchema = &humav2.Schema{Type: "array", Items: &humav2.Schema{Type: "string"}}

func (subProvidedTexts) Schema(humav2.Registry) *humav2.Schema { return subProvidedSchema }

func TestElementNullLeavesASchemaProviderAlone(t *testing.T) {
	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[SubNullText](): {As: reflect.TypeFor[string](), Null: true},
	}}
	bridge := NewRegistry(apidoc.NewComponents(), r).(*Registry)
	bridge.Schema(reflect.TypeFor[subProvidedTexts](), true, "")
	if subProvidedSchema.Items.Nullable {
		t.Fatal("the bridge edited a SchemaProvider's own schema")
	}
}

type SubKeys []string

type subEmbedSlice struct{ SubKeys }

type subEmbedNamed struct {
	SubEmbedded `json:"e"`
}

// An embedded field encoding/json writes under a key of its own is a regular
// field, and the reflector substitutes it.
func TestAuxTypesSubstitutesUnflattenedEmbeds(t *testing.T) {
	stub := stubSubstituter{
		reflect.TypeFor[SubKeys]():     {As: reflect.TypeFor[SubTarget]()},
		reflect.TypeFor[SubEmbedded](): {As: reflect.TypeFor[SubTarget]()},
	}
	for _, root := range []reflect.Type{reflect.TypeFor[subEmbedSlice](), reflect.TypeFor[subEmbedNamed]()} {
		got := auxTypes(root, stub)
		if len(got["SubTarget"]) != 1 || len(got["SubEmbedded"]) != 0 {
			t.Fatalf("%v: candidates = %v, want SubTarget and no SubEmbedded", root, got)
		}
	}
}

type SubMembers map[string]SubKeys

type subEmbedMembers struct {
	SubMembers `json:",embed"`
}

// A map written in place under the embed option keeps its own type, as in the
// reflector, which substitutes only its elements.
func TestAuxTypesKeepsAnEmbedOptionMap(t *testing.T) {
	if !jsonshape.V2() {
		t.Skip("the embed option needs the v2-backed encoding/json")
	}
	stub := stubSubstituter{
		reflect.TypeFor[SubMembers](): {As: reflect.TypeFor[subRootTwice]()},
		reflect.TypeFor[SubKeys]():    {As: reflect.TypeFor[SubTarget]()},
	}
	got := auxTypes(reflect.TypeFor[subEmbedMembers](), stub)
	if len(got["SubTarget"]) != 1 || len(got["subRootTwice"]) != 0 {
		t.Fatalf("candidates = %v, want SubTarget and no subRootTwice", got)
	}
}

// SubLoopK writes itself as a list of its own kind.
type SubLoopK struct{ Hidden int }

func (SubLoopK) MarshalJSON() ([]byte, error) { return []byte(`[]`), nil }

// SubLoopList is a named list of SubLoopK, which the reflector defines.
type SubLoopList []SubLoopK

type subLoopHolder struct {
	V SubLoopK `json:"v"`
}

// An As reaching its key again through types huma inlines stops the wiring,
// where huma's inline generation would otherwise recurse without end: an
// unnamed list, and a named one the reflector cuts with a $ref and accepts.
func TestInlineAsReachingItsKeyPanics(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	key := reflect.TypeFor[SubLoopK]()
	for _, as := range []reflect.Type{reflect.TypeFor[[]SubLoopK](), reflect.TypeFor[SubLoopList]()} {
		t.Run(as.String(), func(t *testing.T) {
			r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{key: {As: as}}}
			if as.Name() != "" {
				if _, err := r.ReflectComponents([]reflect.Type{reflect.TypeFor[subLoopHolder]()}, nil); err != nil {
					t.Fatalf("the reflector refuses %v: %v", as, err)
				}
			}
			b := NewRegistry(apidoc.NewComponents(), r)
			want := "adapters/huma: describing huma.SubLoopK by its substitute: " +
				"As " + as.String() + " reaches the key again through types huma inlines; name the recursive part with a struct"
			var msg string
			func() {
				defer func() { msg = fmt.Sprint(recover()) }()
				b.Schema(key, true, "")
			}()
			if msg != want {
				t.Fatalf("panic:\n got  %s\n want %s", msg, want)
			}
		})
	}
}

// SubTableStamp stands for a table type whose As is time.Time.
type SubTableStamp struct{ T time.Time }

func (s SubTableStamp) MarshalJSON() ([]byte, error) { return json.Marshal(s.T) }

// stampReflector reports SubTableStamp the way the built-in table reports pgtype.Timestamptz.
type stampReflector struct{ *reflector.Reflector }

func (r stampReflector) SubstituteOf(t reflect.Type) (reflector.Substitute, bool) {
	if apidoc.DerefType(t) == reflect.TypeFor[SubTableStamp]() {
		return reflector.Substitute{As: reflect.TypeFor[time.Time](), Null: true}, true
	}
	return r.Reflector.SubstituteOf(t)
}

// Substitution happens once on the bridge too: an entry for time.Time does
// not reach a row whose As is time.Time.
func TestSubstituteAsIsNotSubstitutedAgain(t *testing.T) {
	r := stampReflector{&reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[time.Time](): {As: reflect.TypeFor[string]()},
	}}}
	_, api := humatest.New(t, NewConfig("t", "1", WithReflector(r)))
	if got, want := putBody[[]SubTableStamp](t, api, "/stamps"), `{"items":{"format":"date-time","type":["string","null"]},"type":["array","null"]}`; got != want {
		t.Fatalf("/stamps request schema = %s, want %s", got, want)
	}
}

// Owner indexing does not substitute an As again either.
func TestAuxTypesDoesNotSubstituteAsAgain(t *testing.T) {
	stub := stubSubstituter{
		reflect.TypeFor[SubRef]():    {As: reflect.TypeFor[SubTarget]()},
		reflect.TypeFor[SubTarget](): {As: reflect.TypeFor[SubEmbedded]()},
	}
	got := auxTypes(reflect.TypeFor[subChainHolder](), stub)
	if len(got["SubTarget"]) != 1 || len(got["SubEmbedded"]) != 0 {
		t.Fatalf("auxTypes: candidates = %v, want SubTarget and no SubEmbedded", got)
	}
}

type subChainHolder struct {
	F SubRef `json:"f"`
}

// SubSelfK is its own As, which the reflector refuses.
type SubSelfK struct{ Hidden int }

func (SubSelfK) MarshalJSON() ([]byte, error) { return []byte(`{}`), nil }

func TestInvalidSubstitutePanicsWithItsError(t *testing.T) {
	prev := debug.SetMaxStack(64 << 20)
	t.Cleanup(func() { debug.SetMaxStack(prev) })
	key := reflect.TypeFor[SubSelfK]()
	b := NewRegistry(apidoc.NewComponents(), &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{key: {As: key}}})
	const want = "adapters/huma: describing huma.SubSelfK by its substitute: reflector: Substitutes[github.com/qrotux/wireleaf/adapters/huma.SubSelfK]: As is the key itself"
	var msg string
	func() {
		defer func() { msg = fmt.Sprint(recover()) }()
		b.Schema(key, true, "")
	}()
	if msg != want {
		t.Fatalf("panic:\n got  %s\n want %s", msg, want)
	}
}

type subEmbedFieldMembers struct {
	M SubMembers `json:",embed"`
}

// A named field under the embed option is written in place too, so it keeps
// its own type as in the reflector.
func TestAuxTypesKeepsAnEmbedOptionField(t *testing.T) {
	if !jsonshape.V2() {
		t.Skip("the embed option needs the v2-backed encoding/json")
	}
	stub := stubSubstituter{
		reflect.TypeFor[SubMembers](): {As: reflect.TypeFor[subRootTwice]()},
		reflect.TypeFor[SubKeys]():    {As: reflect.TypeFor[SubTarget]()},
	}
	got := auxTypes(reflect.TypeFor[subEmbedFieldMembers](), stub)
	if len(got["SubTarget"]) != 1 || len(got["subRootTwice"]) != 0 {
		t.Fatalf("candidates = %v, want SubTarget and no subRootTwice", got)
	}
}

// Substitute keys that write themselves, so only a nil pointer to one is null.
type (
	SubKeyList []string
	SubKeyMap  map[string]string
	SubKeyArr  [2]string
)

func (SubKeyList) MarshalJSON() ([]byte, error) { return []byte(`"k"`), nil }
func (SubKeyMap) MarshalJSON() ([]byte, error)  { return []byte(`"k"`), nil }
func (SubKeyArr) MarshalJSON() ([]byte, error)  { return []byte(`"k"`), nil }

// subKeyBody registers B as the request and the response body of operations
// Register registers, with each SubKey substituted by a string, and returns
// both schemas and what a zero B writes.
func subKeyBody[B any](t *testing.T) (request, response, wire string) {
	t.Helper()
	str := reflect.TypeFor[string]()
	subs := map[reflect.Type]reflector.Substitute{
		reflect.TypeFor[SubKeyList](): {As: str}, reflect.TypeFor[SubKeyMap](): {As: str}, reflect.TypeFor[SubKeyArr](): {As: str},
	}
	a := New(inputsGraph(t), include.DefaultOptions, "t", "1", WithConfig(WithReflector(&reflector.Reflector{Substitutes: subs})))
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	Register(a, humav2.Operation{OperationID: "post-r", Method: http.MethodPost, Path: "/r"},
		func(context.Context, *struct{ Body B }) (*struct{}, error) { return nil, nil })
	var zero B
	registerGet(a, "/g", zero)
	request = docSchema(t, h, "paths", "/r", "post", "requestBody", "content", "application/json", "schema")
	response, wire = servedWire(t, h, "/g")
	return request, response, wire
}

// TestSubstitutedPointerBodyAdmitsNull pins that a bare body behind a pointer
// to a substituted slice, array or map key admits null on both sides,
// whatever the key's methods, as encoding/json writes a nil one, while the key
// by value, which writes itself, does not.
func TestSubstitutedPointerBodyAdmitsNull(t *testing.T) {
	const (
		str    = `{"type":"string"}`
		strNul = `{"type":["string","null"]}`
	)
	for _, c := range []struct {
		name                    string
		body                    func(*testing.T) (string, string, string)
		request, response, wire string
	}{
		{"*SubKeyList", subKeyBody[*SubKeyList], strNul, strNul, `null`},
		{"*SubKeyMap", subKeyBody[*SubKeyMap], strNul, strNul, `null`},
		{"*SubKeyArr", subKeyBody[*SubKeyArr], strNul, strNul, `null`},
		{"SubKeyList", subKeyBody[SubKeyList], str, str, `"k"`},
		{"SubKeyMap", subKeyBody[SubKeyMap], str, str, `"k"`},
		{"SubKeyArr", subKeyBody[SubKeyArr], str, str, `"k"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			request, response, wire := c.body(t)
			if request != c.request || response != c.response || wire != c.wire {
				t.Errorf("request %s, response %s writing %s, want %s, %s writing %s", request, response, wire, c.request, c.response, c.wire)
			}
		})
	}
}
