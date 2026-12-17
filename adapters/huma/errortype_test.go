package huma

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/adapters/huma/internal/collide"
	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/include"
)

// NoteError is an application error type. It must not implement
// ContentTypeFilter, because the tests that use it expect application/json
// error responses.
type NoteError struct {
	Status  int               `json:"-"`
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details []NoteErrorDetail `json:"details,omitempty"`
}

func (e NoteError) Error() string  { return e.Code + ": " + e.Message }
func (e NoteError) GetStatus() int { return e.Status }

type NoteErrorDetail struct {
	Field string `json:"field"`
}

type NoteErrorWithBook struct {
	Code string        `json:"code"`
	Book *EdgeBookWire `json:"book,omitempty"`
}

// swapNewError makes huma build every error as a *NoteError for the rest of the test.
func swapNewError(t *testing.T) {
	t.Helper()
	prev := humav2.NewError
	humav2.NewError = func(s int, msg string, _ ...error) humav2.StatusError {
		return &NoteError{Status: s, Code: "ERR", Message: msg}
	}
	t.Cleanup(func() { humav2.NewError = prev })
}

var noteErrorType = reflect.TypeFor[NoteError]()

// VndError implements ContentTypeFilter, so huma serves and documents it under its own media type.
type VndError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e VndError) Error() string             { return e.Code + ": " + e.Message }
func (e VndError) GetStatus() int            { return e.Status }
func (e VndError) ContentType(string) string { return "application/vnd.err+json" }

// AppErr does not implement ContentTypeFilter, so huma documents it as application/json.
type AppErr struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e AppErr) Error() string  { return e.Code + ": " + e.Message }
func (e AppErr) GetStatus() int { return e.Status }

// swapNewErrorTo makes huma build every error through mk for the rest of the test.
func swapNewErrorTo(t *testing.T, mk func(status int, msg string) humav2.StatusError) {
	t.Helper()
	prev := humav2.NewError
	humav2.NewError = func(s int, msg string, _ ...error) humav2.StatusError { return mk(s, msg) }
	t.Cleanup(func() { humav2.NewError = prev })
}

func newVndError(s int, msg string) humav2.StatusError { return &VndError{Status: s, Message: msg} }

// problemErrorModel is the error content stock huma documents for every error response.
var problemErrorModel = map[string]any{"application/problem+json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/ErrorModel"}}}

var noteNotFound = ErrorDef{404, "NOTE_NOT_FOUND", "no such note"}

func registerNote(api humav2.API, op humav2.Operation) {
	humav2.Register(api, op, func(context.Context, *struct {
		ID string `path:"id"`
	}) (*bodyOut[CompatPong], error) {
		return &bodyOut[CompatPong]{}, nil
	})
}

func registerPong(api humav2.API, op humav2.Operation) {
	humav2.Register(api, op, func(context.Context, *struct{}) (*bodyOut[CompatPong], error) {
		return &bodyOut[CompatPong]{}, nil
	})
}

func getNoteOp() humav2.Operation {
	return humav2.Operation{OperationID: "get-note", Method: http.MethodGet, Path: "/notes/{id}"}
}

func errorContent(t *testing.T, doc map[string]any, path, method, status string) map[string]any {
	t.Helper()
	return dig(t, doc, "paths", path, method, "responses", status, "content")
}

func TestErrorsFollowStockNewError(t *testing.T) {
	cfg := NewConfig("t", "1")
	_, api := humatest.New(t, cfg)
	op := getNoteOp()
	op.Errors = []int{409}
	humav2.Register(api, Op(op, Errors(noteNotFound)), func(context.Context, *struct {
		ID string `path:"id"`
	}) (*bodyOut[CompatPong], error) {
		return nil, noteNotFound.Err("")
	})

	doc := servedDoc(t, api)
	for _, status := range []string{"404", "409", "422", "500"} {
		if got := errorContent(t, doc, "/notes/{id}", "get", status); !reflect.DeepEqual(got, problemErrorModel) {
			t.Errorf("%s content = %v, want %v", status, got, problemErrorModel)
		}
	}
	if _, ok := dig(t, doc, "components", "schemas")["Error"]; ok {
		t.Errorf("served schemas carry the unreferenced Error")
	}

	resp := api.Get("/notes/x")
	if resp.Code != http.StatusNotFound {
		t.Fatalf("GET /notes/x = %d: %s", resp.Code, resp.Body.String())
	}
	if ct := resp.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", ct)
	}
	if err := docValidator(t, BridgeOf(cfg.OpenAPI).Components(), "ErrorModel").Validate(resp.Body.Bytes()); err != nil {
		t.Errorf("404 body %s does not validate against ErrorModel: %v", resp.Body.String(), err)
	}
}

func TestErrorsFollowFilteringErrorType(t *testing.T) {
	swapNewErrorTo(t, newVndError)
	_, api := humatest.New(t, NewConfig("t", "1", WithErrorType(reflect.TypeFor[VndError]())))
	registerNote(api, Op(getNoteOp(), Errors(noteNotFound)))

	want := map[string]any{"application/vnd.err+json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/Error"}}}
	if got := errorContent(t, servedDoc(t, api), "/notes/{id}", "get", "404"); !reflect.DeepEqual(got, want) {
		t.Errorf("404 content = %v, want %v", got, want)
	}
}

func TestErrorsFollowSwappedNewErrorWithoutErrorType(t *testing.T) {
	swapNewErrorTo(t, func(s int, msg string) humav2.StatusError { return &AppErr{Status: s, Message: msg} })
	_, api := humatest.New(t, NewConfig("t", "1"))
	registerNote(api, Op(getNoteOp(), Errors(noteNotFound)))

	doc := servedDoc(t, api)
	want := map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/AppErr"}}}
	if got := errorContent(t, doc, "/notes/{id}", "get", "404"); !reflect.DeepEqual(got, want) {
		t.Errorf("404 content = %v, want %v", got, want)
	}
	if _, ok := dig(t, doc, "components", "schemas")["Error"]; ok {
		t.Errorf("served schemas carry the unreferenced Error")
	}
}

func TestErrorsWithErrorTypeButStockNewError(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1", WithErrorType(noteErrorType)))
	registerNote(api, Op(getNoteOp(), Errors(noteNotFound)))

	if got := errorContent(t, servedDoc(t, api), "/notes/{id}", "get", "404"); !reflect.DeepEqual(got, problemErrorModel) {
		t.Errorf("404 content = %v, want %v", got, problemErrorModel)
	}
}

// VndError's own media type separates sampling at filing from sampling at decoration; NoteError's
// filled content equals the placeholder, so a test built on it would pass with or without the fill.
func TestErrorsSampleNewErrorAtRegister(t *testing.T) {
	op := Op(getNoteOp(), Errors(noteNotFound))
	swapNewErrorTo(t, newVndError)
	_, api := humatest.New(t, NewConfig("t", "1", WithErrorType(reflect.TypeFor[VndError]())))
	registerNote(api, op)

	want := map[string]any{"application/vnd.err+json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/Error"}}}
	if got := errorContent(t, servedDoc(t, api), "/notes/{id}", "get", "404"); !reflect.DeepEqual(got, want) {
		t.Errorf("404 content = %v, want %v", got, want)
	}
}

func TestWithErrorTypeOwnsErrorComponent(t *testing.T) {
	c := apidoc.NewComponents()
	NewConfig("t", "1", WithRegistry(c), WithErrorType(noteErrorType))

	errSchema, ok := c.Get("Error")
	if !ok {
		t.Fatalf("Error component missing")
	}
	var names []string
	for _, p := range errSchema.IR().Props {
		names = append(names, p.Name)
	}
	if want := []string{"code", "message", "details"}; !slices.Equal(names, want) {
		t.Errorf("Error properties = %v, want %v", names, want)
	}
	m := errSchema.Map()
	if req := toStrings(m["required"]); !slices.Equal(req, []string{"code", "message"}) {
		t.Errorf("Error required = %v, want [code message]", req)
	}
	props, _ := m["properties"].(map[string]any)
	details, _ := props["details"].(map[string]any)
	items, _ := details["items"].(map[string]any)
	if items["$ref"] != apidoc.RefPrefix+"NoteErrorDetail" {
		t.Errorf("details = %#v, want items.$ref NoteErrorDetail", details)
	}
	if _, ok := c.Get("NoteErrorDetail"); !ok {
		t.Errorf("auxiliary NoteErrorDetail missing")
	}
	if name, _ := c.TypeName(noteErrorType); name != "Error" {
		t.Errorf("TypeName(NoteError) = %q, want Error", name)
	}
	if _, ok := c.Get("NoteError"); ok {
		t.Errorf("NoteError registered under its Go name as well")
	}
}

func TestWithErrorTypeAcceptsPointer(t *testing.T) {
	byValue := apidoc.NewComponents()
	NewConfig("t", "1", WithRegistry(byValue), WithErrorType(noteErrorType))
	byPointer := apidoc.NewComponents()
	NewConfig("t", "1", WithRegistry(byPointer), WithErrorType(reflect.TypeFor[*NoteError]()))

	want, _ := byValue.Get("Error")
	got, ok := byPointer.Get("Error")
	if !ok {
		t.Fatalf("Error component missing")
	}
	if !reflect.DeepEqual(got.IR(), want.IR()) {
		t.Errorf("Error from *NoteError = %#v, want %#v", got.Map(), want.Map())
	}
}

func TestWithErrorTypeRejectsNonStruct(t *testing.T) {
	assertPanicsWith(t, "adapters/huma: WithErrorType: string is not a named struct", func() {
		WithErrorType(reflect.TypeFor[string]())
	})
	assertPanicsWith(t, "adapters/huma: WithErrorType: struct { A int } is not a named struct", func() {
		WithErrorType(reflect.TypeFor[struct{ A int }]())
	})

	c := apidoc.NewComponents()
	NewConfig("t", "1", WithRegistry(c), WithErrorType(nil))
	if _, ok := c.Get("Error"); !ok {
		t.Fatalf("Error component missing")
	}
	if typ, ok := c.TypeOf("Error"); ok {
		t.Errorf("WithErrorType(nil) bound Error to %v, want the opaque Error", typ)
	}
}

func TestWithErrorTypeIsTheErrorOfEveryResponse(t *testing.T) {
	swapNewError(t)
	c := apidoc.NewComponents()
	_, api := humatest.New(t, NewConfig("t", "1", WithRegistry(c), WithErrorType(noteErrorType)))

	type pong struct{ Body CompatPong }
	humav2.Register(api, humav2.Operation{OperationID: "get-a", Method: http.MethodGet, Path: "/a"},
		func(context.Context, *struct{}) (*pong, error) { return &pong{}, nil })

	type putInput struct {
		ID   string `path:"id"`
		Body CompatNote
	}
	humav2.Register(api, Op(humav2.Operation{OperationID: "put-b", Method: http.MethodPut, Path: "/b/{id}", Errors: []int{409}},
		Errors(ErrorDef{404, "NOT_FOUND", "missing"})),
		func(context.Context, *putInput) (*pong, error) { return &pong{}, nil })

	doc := servedDoc(t, api)
	errRef := func(path, method, status string) any {
		t.Helper()
		responses := dig(t, doc, "paths", path, method, "responses")
		r, _ := responses[status].(map[string]any)
		content, _ := r["content"].(map[string]any)
		mt, _ := content["application/json"].(map[string]any)
		schema, _ := mt["schema"].(map[string]any)
		return schema["$ref"]
	}
	want := apidoc.RefPrefix + "Error"
	if got := errRef("/a", "get", "default"); got != want {
		t.Errorf("GET /a default $ref = %v, want %s", got, want)
	}
	for _, status := range []string{"404", "409", "422", "500"} {
		if got := errRef("/b/{id}", "put", status); got != want {
			t.Errorf("PUT /b/{id} %s $ref = %v, want %s", status, got, want)
		}
	}
	schemas := dig(t, doc, "components", "schemas")
	if _, ok := schemas["Error"]; !ok {
		t.Errorf("served schemas lack Error: %v", keysOfAny(schemas))
	}
	for _, name := range []string{"ErrorModel", "NoteError"} {
		if _, ok := schemas[name]; ok {
			t.Errorf("served schemas carry %s: %v", name, keysOfAny(schemas))
		}
	}

	resp := api.Put("/b/x", map[string]any{"title": 1})
	if resp.Code != http.StatusUnprocessableEntity {
		t.Fatalf("PUT /b/x with an invalid body = %d: %s", resp.Code, resp.Body.String())
	}
	if err := docValidator(t, c, "Error").Validate(resp.Body.Bytes()); err != nil {
		t.Errorf("422 body %s does not validate against Error: %v", resp.Body.String(), err)
	}
}

func TestWithErrorTypeIsIdempotentOverSharedComponents(t *testing.T) {
	c := apidoc.NewComponents()
	NewConfig("t", "1", WithRegistry(c), WithErrorType(noteErrorType))
	NewConfig("t", "1", WithRegistry(c), WithErrorType(noteErrorType))
}

func TestWithErrorTypeConflictsWithOpaqueError(t *testing.T) {
	const want = `"Error" re-registered with a different schema`

	c := apidoc.NewComponents()
	NewConfig("t", "1", WithRegistry(c))
	assertPanicsWith(t, want, func() {
		NewConfig("t", "1", WithRegistry(c), WithErrorType(noteErrorType))
	})

	r := apidoc.NewComponents()
	NewConfig("t", "1", WithRegistry(r), WithErrorType(noteErrorType))
	assertPanicsWith(t, want, func() {
		NewConfig("t", "1", WithRegistry(r))
	})
}

// Under New the graph's wire types are bound only at Bind, so an error type
// that reaches one claims it first under its Go name.
func TestWithErrorTypeReachingNodeWirePanicsAtBind(t *testing.T) {
	a := New(edgeGraph(t), include.Options{}, "t", "1",
		WithConfig(WithErrorType(reflect.TypeFor[NoteErrorWithBook]())))
	assertPanicsWith(t, `cannot remap to "Book"`, func() { Bind[EdgeBookWire](a, "Book") })
}

// An error type the set already binds to a component of its own is refused
// by the type binding's own error, not as a name another schema holds: the
// component under "Error" is the error type's definition.
func TestWithErrorTypeAlreadyBoundElsewherePanics(t *testing.T) {
	c := apidoc.NewComponents()
	c.Add("MyErr", apidoc.RawFragment(map[string]any{"type": "object"}))
	c.RegisterType(reflect.TypeFor[collide.Error](), "MyErr")
	assertPanicsExactly(t, `adapters/huma: registering component "Error" for collide.Error: `+
		`apidoc: type collide.Error already maps to component "MyErr", cannot remap to "Error"`, func() {
		NewConfig("t", "1", WithRegistry(c), WithErrorType(reflect.TypeFor[collide.Error]()))
	})
}

type collideHolder struct {
	Err collide.Error `json:"err"`
}

type collideListHolder struct {
	Errs []*collide.Error `json:"errs"`
}

func TestReachedTypeNamedLikeBoundComponentPanics(t *testing.T) {
	const want = `reaches collide.Error, which the reflector names "Error", a name the component set binds to another type`
	t.Run("field", func(t *testing.T) {
		_, api := humatest.New(t, NewConfig("t", "1", WithErrorType(noteErrorType)))
		// RegisterType alone leaves a dangling $ref: the fix needs the component
		// too (see TestGenericAuxiliaryOwner).
		assertPanicsExactly(t, "adapters/huma: huma.collideHolder "+want+"; rename the type, "+
			"or bind it to a component of its own with RegisterType and Add that component",
			func() { getBody[collideHolder](api, "/holder") })
	})
	t.Run("slice", func(t *testing.T) {
		_, api := humatest.New(t, NewConfig("t", "1", WithErrorType(noteErrorType)))
		assertPanicsWith(t, want, func() { getBody[collideListHolder](api, "/holder") })
	})
}

type noteHolder struct {
	Err NoteError `json:"err"`
}

func TestBoundTypeReachedKeepsItsComponent(t *testing.T) {
	cfg := NewConfig("t", "1", WithErrorType(noteErrorType))
	_, api := humatest.New(t, cfg)
	getBody[noteHolder](api, "/note")

	b := BridgeOf(cfg.OpenAPI)
	holder := b.Map()["NoteHolder"]
	if holder == nil {
		t.Fatalf("NoteHolder component missing")
	}
	if got := holder.Properties["err"].Ref; got != apidoc.RefPrefix+"Error" {
		t.Fatalf("err ref = %q, want the bound Error", got)
	}
	if _, ok := b.Components().Get("NoteError"); ok {
		t.Fatalf("NoteError registered under its Go name as well")
	}
}
