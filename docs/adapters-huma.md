# adapters/huma — the huma v2 bridge: wireleaf components as huma's schema registry

`adapters/huma` (import alias recommended, e.g. `wfhuma`) is a separate Go
module and the only huma-facing package in wireleaf. Its inversion is the whole
point: instead of huma keeping its own schema map and wireleaf patching the
document afterwards, the shared `*apidoc.Components` set **is** huma's schema
registry. Every schema huma asks for — input structs, response bodies, nested
types — is answered from that set, either as a component the graph layer already
registered or as one reflected on demand through the canonical
`reflector.Reflector` and registered into the same set. One document, one
component set, one reflector.

## Overview

The bridge has seven functional layers:

- **`Registry`** (registry.go) — implements `humav2.Registry` over a shared
  `*apidoc.Components` plus an `apidoc.Reflector`.
- **`NewConfig`** (config.go) — the `humav2.Config` wireleaf ships, built
  directly rather than from `huma.DefaultConfig`.
- **Operation layer** (op.go) — `Op` and its decorators (`Errors`,
  `IncludeParam`) run *before* `huma.Register`; `ApplyRequestBodyDoc` and
  `ApplyResponseHeaders` run *after* it, because they replace things huma emits.
- **Envelope derivation + library components** (envelope.go) — a body struct
  matching the `{data[,pagination,…]}` convention documents as an envelope, not
  as its Go field shape.
- **`Node[W]`** (node.go) — the typed wire wrapper for engine-hydrated bytes;
  documents as `$ref` to W's component.
- **`API`** (api.go, request.go) — the wiring object over graph + options +
  components + the huma API, with the `Include`/`Inputs` operation decorators,
  a guarded `Register`, and the middleware that fills `include.Request`.
- **`Bound[W]`** (bound.go) — the per-resource facade `Bind` returns:
  `Get`/`Hydrate`/`List` over the resource's `include.Hydrator`, with
  `ListQuery` in and `Node[W]`/`Page[W]` out, engine errors mapped to huma.

convert.go is the one IR → `humav2.Schema` converter every served schema goes
through; build.go's `BuildInto` merges a component set into a huma document
built *without* the bridge.

## Setup

[`examples/huma/main.go`](../examples/huma/main.go) is the runnable version of
this section: two services on one `http.ServeMux` — Books (offset pagination,
JSON `?where=`) and Authors (cursor pagination, bracket `?where[f][op]=`) —
with `Get`/`List`/`Hydrate` handlers, a POST, and the document printed back.

The order is **`New` → `Attach` → every `Bind` → `Register`**: `New` emits the
graph's components and builds the huma config over them, `Attach` installs the
middleware that fills `include.Request`, `Bind` ties one graph node to its wire
type (registering the `Node[W]` wrapper component), and `Register` refuses an
output carrying a wrapper no `Bind` wired.

```go
a := wfhuma.New(g, include.DefaultOptions, "Books", "1.0.0")
api := humago.New(mux, a.Config())   // any huma adapter
a.Attach(api)
book := wfhuma.Bind[BookWire](a, "Book")

wfhuma.Register(a, humav2.Operation{
    OperationID: "get-book", Method: http.MethodGet, Path: "/books/{id}",
}, func(ctx context.Context, in *getBookInput) (*getBookOutput, error) {
    b, err := book.Get(ctx, in.ID, in.Include)
    if err != nil {
        return nil, err
    }
    return &getBookOutput{Body: BookEnvelope{Data: b}}, nil
}, book.Include(), a.Errors(errBookNotFound))

wfhuma.Register(a, humav2.Operation{
    OperationID: "list-books", Method: http.MethodGet, Path: "/books",
}, func(ctx context.Context, in *listBooksInput) (*listBooksOutput, error) {
    page, err := book.List(ctx, in.ListQuery, listBooks(in.Q)) // include.ListFetcher
    if err != nil {
        return nil, err
    }
    return &listBooksOutput{Body: BookPageEnvelope{Data: page.Data, Pagination: page.Offset}}, nil
}, book.Inputs())
```

`listBooksInput` embeds `wfhuma.ListQuery` (the `include`/`sort`/`page`/
`cursor`/`limit`/`where` block) and may add parameters of its own;
`book.Inputs()` documents the list parameters from the node's `graph.Inputs`
declaration, and `book.List` enforces the same declaration through
`include.ResolveInputs`. `wfhuma.WithFilterSyntax(apidoc.FilterBracket)` on
`New` switches `?where` to the bracket spelling.

Two services can share one router: `Config()` returns the config by value, so
moving `cfg.OpenAPIPath` / `cfg.DocsPath` aside before handing it to the router
adapter keeps the two documents from colliding.

## Without a graph

A service with no resource graph skips `New`, `Attach`, `Bind` and the
wireleaf `Register`: they need a graph. It builds the config with `NewConfig`,
hands it to any huma router adapter and registers operations with huma's own
`Register`, decorated by `Op`.

The order is **`NewConfig(title, version, WithReflector(...), WithErrorType(...))`
→ optionally blank `cfg.OpenAPIPath` / `cfg.DocsPath` → `humago.New(mux, cfg)`
→ `huma.NewError` final → `humav2.Register(api, Op(op, Errors(...)), h)` →
`ApplyRequestBodyDoc` for every `RawBody` operation**. A blanked `OpenAPIPath`
or `DocsPath` leaves the document and the docs page to the application.

`Errors(...)` documents the type `huma.NewError` returns, with its media type,
filled when huma files the operation. Replacing `NewError` stays the
application's decision. `WithErrorType(T)` names `T`'s component `Error` and
does not make `NewError` return `T`; if `NewError` returns another type,
`Errors(...)` documents that type. `NewError` must be final before the first
`Register`. huma reflects the error responses it adds itself (`default`,
`422`, `500`) from the type `NewError` returns, but writes its own runtime
errors (validation, a handler error that is not a `StatusError`, failed
negotiation) through `huma.NewErrorWithContext`, whose default calls
`NewError`. Replacing `NewError` alone covers both; an application that also
replaces `NewErrorWithContext` must return the same type from it.

Name bindings go on the component set before the bridge reflects any type that
reaches them: before `NewConfig` when the error type reaches the bound type,
before the first `humav2.Register` that reaches it otherwise. A binding is
`RegisterType` on the set passed through `WithRegistry`, next to the component
the application `Add`s under that name; the bridge `$ref`s the bound name and
never reflects the type, so a binding without its component leaves the `$ref`
dangling. A type the bridge has already reflected, at the top or nested, is
bound to its Go name, and a later `RegisterType` to another name panics. A
reached named type whose definition differs from the set's component under its
name panics at wiring (see "A reached named type whose name holds another
schema panics" under Contracts and gotchas).

```go
optionalByTag := func(f reflect.StructField) apidoc.Verdict {
	if f.Tag.Get("note") == "optional" {
		return apidoc.VerdictOptional
	}
	return apidoc.DefaultNullability(f)
}
cfg := wfhuma.NewConfig("Notes", "1.0.0",
	wfhuma.WithReflector(&reflector.Reflector{Nullability: optionalByTag, CloseObjects: true}),
	wfhuma.WithErrorType(reflect.TypeFor[NoteError]()))
api := humago.New(mux, cfg)

// Without this, Errors(...) and huma's own error responses document ErrorModel.
humav2.NewError = func(status int, msg string, errs ...error) humav2.StatusError {
	return &NoteError{Status: status, Code: "ERR", Message: msg}
}

humav2.Register(api, wfhuma.Op(humav2.Operation{
	OperationID: "get-note", Method: http.MethodGet, Path: "/notes/{id}",
}, wfhuma.Errors(wfhuma.ErrorDef{Status: 404, Code: "NOTE_NOT_FOUND", Message: "no such note"})), getNote)

humav2.Register(api, humav2.Operation{
	OperationID: "post-raw", Method: http.MethodPost, Path: "/notes/raw",
}, postRaw) // input struct{ RawBody []byte }: huma does not parse the body
wfhuma.ApplyRequestBodyDoc(api.OpenAPI(), http.MethodPost, "/notes/raw", reflect.TypeFor[NoteInput]())
```

`CloseObjects` makes every reflected object `additionalProperties: false`, so
huma answers an extra request key with 422. The runnable version is
`TestGraphlessServiceOnServeMux`.

huma applies a parameter field's tags unchecked on this path. `CheckParams`
runs the check `Register` runs on a graph service and returns the reflector's
refusal as an error, so `Loose int8` tagged `query:"x" maximum:"1000"` is
caught before huma documents `maximum: 1000`. It reads the component set as
it stands, so call it after the bindings, before the register call or in a
test that loops over the input types; the loop checks against the final
component set, where a parameter type a later operation binds is checked as
its `$ref`:

```go
if err := wfhuma.BridgeOf(api.OpenAPI()).CheckParams(reflect.TypeFor[GetNoteInput]()); err != nil {
	panic(err)
}
humav2.Register(api, op, getNote) // getNote takes *GetNoteInput
```

A reflector with a `SubstituteOf` method, as `*reflector.Reflector` has, carries
its substitutes (its `Substitutes` entries and its built-in table) into the
bridge. A body that is itself a substituted type is documented and validated as
its `As` type; `Null` or a pointer makes it admit `null` only as the element of
a top-level slice, array or map body, never as a bare body, and the null
`huma.DefaultArrayNullable` puts on an `As` slice or array is dropped. A key
that is itself a slice or map without a codec method of its own admits `null` as
a bare body and as an element, whatever its `As`, as a field of it does, and so
does a slice, array or map key behind a pointer, whatever its methods, on both
the request and the response side, as `encoding/json` writes a nil pointer as
`null`. Owner indexing follows the substitutes too, so an `As` struct reached
only through a substituted field is served typed. A reflector without
`SubstituteOf` substitutes nothing on the bridge side. See
[`docs/reflector.md` → Substitutes](reflector.md#substitutes).

huma marks a `RawBody []byte` request body required, so an empty body answers
400 until `ApplyRequestBodyDoc` writes `Required: false`. That write reaches
the handler only for an operation registered on the API itself: under a
`humav2.Group` with a prefix the document holds a copy of the operation, and an
empty body stays a 400. An input with `RawBody` and no `Body` gets no default
`MaxBodyBytes` or `BodyReadTimeout`, so the read is unbounded until the
operation sets them. huma answers 413 once the body reaches `MaxBodyBytes`, so
a body of exactly that size is refused and a limit of N bytes takes
`MaxBodyBytes: N+1`.

## Config (config.go)

```go
func NewConfig(title, version string, opts ...ConfigOpt) humav2.Config
func WithRegistry(c *apidoc.Components) ConfigOpt
func WithReflector(r apidoc.Reflector) ConfigOpt   // nil keeps &reflector.Reflector{}
func WithErrorType(t reflect.Type) ConfigOpt       // nil keeps the opaque Error
func BridgeOf(oapi *humav2.OpenAPI) *Registry   // panics if not NewConfig-built
```

`New` calls `NewConfig` for you, with `WithRegistry` pointed at the components
it emitted from the graph — `a.Config()` is that result. Calling `NewConfig`
by hand is the no-graph path: without `WithRegistry` it bridges over a fresh
`apidoc.NewComponents()`, only useful for a document with no graph-derived
components.

What `NewConfig` fixes relative to `huma.DefaultConfig`:

- **No `SchemaLinkTransformer`, no `/schemas` route** (`SchemasPath` empty). The
  transformer injects a `$schema` field into every response body — drift against
  the generated client — and its `TypeFromRef` dereference is a latent panic on
  hand-assembled components.
- **`OpenAPIPath: "/openapi"`, `DocsPath: "/docs"`** — DefaultConfig's values,
  kept.
- **JSON format is wireleaf's own** (registered as `"application/json"` and
  `"json"`, `DefaultFormat: "application/json"`): no trailing newline, no HTML
  escaping — a body must be byte-identical to the jsonsplice fragments it was
  spliced from. Request bodies decode case-sensitively (below). CBOR is
  deliberately absent.
- **`humav2.ValidateStrictCasing = true`**, set once per process via
  `sync.Once`. Gotcha: this is a huma package global, so it changes validation
  for *every* huma API in the process; an application wanting case-insensitive
  matching must reset it after building the config.
- **Request bodies decode with the validator's key matching.** The format's
  `Unmarshal` matches object keys to struct fields byte-for-byte, as strict
  casing validates them; plain `json.Unmarshal` folds case and would fill a
  declared field from a key the validator treats as unknown, past that field's
  constraints. It decodes every body huma reads through this format, the JSON
  fields of a multipart form included. On Go 1.27's default `encoding/json` it is
  `encoding/json/v2` with `MatchCaseInsensitiveNames(false)`; on Go 1.26 and
  under `GOEXPERIMENT=nojsonv2` one linear pass drops each object member whose
  key is not exactly a field name, then `json.Unmarshal` decodes the rest. A
  mis-cased key is therefore an additional property: ignored with open objects,
  a 422 under `reflector.Reflector{CloseObjects: true}`. No new error code.
  - A field tagged with the `case:ignore` option reads a key in any casing,
    because its author asked for it. The document cannot express that, so with
    open objects a mis-cased key fills such a field without its constraints
    being checked; under `CloseObjects` it is a 422.
  - A type with its own `UnmarshalJSON` or `UnmarshalText`, or
    `UnmarshalJSONFrom` where `encoding/json` is backed by
    `encoding/json/v2`, and an `any` or `json.RawMessage` value, receives its
    bytes untouched and matches keys by its own rules.
  - Known edge: on Go 1.26 built with `GOEXPERIMENT=jsonv2`, a struct with a
    `json:",embed"` field keeps all its keys, so a mis-cased key may still fold
    onto a named field.
  - Known edge: with a `case:ignore` field and a plain field whose names differ
    only in case (`ign` with `case:ignore` next to `IGN`), which of them a third
    casing (`Ign`) lands in can differ between the two implementations.
- **`readOnly` stays in `required`.** One component serves both a GET response
  and a PUT or POST body, and OpenAPI 3.1.1 ("Validating `readOnly` and
  `writeOnly`") permits a property that is both `required` and `readOnly` in
  such a schema. huma does not require a `readOnly` property in a request, and
  a value the client sends reaches the handler, which as the owning authority
  ignores or rejects it.
- **A null optional property passes validation.** huma's validator skips a
  property whose value is null unless the property is required, so
  `{"opt":null}` passes although the served document admits no null for
  `opt` (a `*int` with `omitempty` is an integer without null). `encoding/json`
  reads that null as a no-op, so the handler sees the field's zero value, as
  if the key were absent. A required property's null is a 422.
- **A nil response body pointer writes `null` against a bare `$ref`.** A
  handler that returns `Body *T` with a nil pointer answers `null` with its
  status, while the served schema of a struct body, a generic envelope
  included, is its component's bare `$ref`, which refuses `null`. The
  document describes the body the operation returns and a nil body is a
  handler choice, so the bridge adds no `null`: return a non-nil body, declare
  `Body T`, or answer with a status that has no body (204). A bound
  self-holding slice or map that is the body is served the same way, so its
  component should admit `null`.
- **Input `encoding/json` reads beyond the document is a 422.** A request
  schema describes what a client should send: what `encoding/json` writes at
  that position, or what its read method reads where that differs (step 6 of
  [the Registry bridge](#the-registry-bridge-registrygo)). huma validates a
  body against it before `encoding/json` decodes it, so input the decoder
  would also accept is refused with a 422 `validation failed` at its
  location: null for a value that cannot hold it (an `int`, a struct or a
  fixed-length array as the body or an element), `[null]` or an array of
  numbers for a `[]byte`, a struct's `[]byte` field included, null for a slice
  or map whose own write method `encoding/json` calls, and an array of another
  length for a `[N]T`, which `encoding/json` truncates or fills with zero
  values. Send what the document describes.
- **A schema without a `type` is not validated as an object or array.** A
  declared object or array that keeps no `type` (`{"properties":…}`,
  `{"additionalProperties":…}`, `{"items":…}`, see
  [reflector.md → Schema methods](reflector.md#schema-methods)) converts as
  declared, but huma's validator applies the object and array keywords
  (`properties`, `required`, `dependentRequired`, `additionalProperties`,
  `minProperties`/`maxProperties`, `items`, `minItems`/`maxItems`,
  `uniqueItems`) only under `"type":"object"` or `"type":"array"`, so it
  accepts any value there. Declare the `type` to have huma validate it.
- **A validation keyword beside a `$ref` is not checked.** A declared
  `{"$ref":…,"maxProperties":3}`, a `ref` tag whose constraints stay beside
  its `$ref`, or any other validation keyword beside a `$ref` is served as
  declared, but huma's validator (`huma.Validate`) follows `s.Ref` to the
  target and drops the sibling keywords, so a request is checked against the
  target alone, while JSON Schema 2020-12 applies them. Only `readOnly` and
  `writeOnly` beside a property's `$ref` are honoured. Move the
  keyword into an `allOf` arm beside the `$ref`, with the `type` it applies to
  (`{"allOf":[{"$ref":…},{"type":"object","minProperties":1}]}`), since huma
  validates every `allOf` arm and applies an object keyword only under
  `"type":"object"`.
- **A value the decoder refuses is a 422 at `body`.** A value the schema
  admits and `encoding/json` refuses (`5.0` for an `int`, `1e39` for a
  `float32`; the full list is in
  [reflector.md → Known boundaries](reflector.md#known-boundaries)) passes
  validation and fails decoding: huma answers 422 `validation failed` with one
  error at location `body` carrying the decoder's message, not an error at
  the property. The message differs between the two `encoding/json`
  implementations for a `,string` field.
- **Request parameters admit no null.** A filing hook removes top-level null
  from the schema of every documented query, path, header and cookie
  parameter: it clears `Nullable` and drops an `anyOf` arm of type `null`.
  huma builds a parameter schema through the same registry call as a body
  field, so a slice or map parameter would otherwise read `["array","null"]`,
  yet a parameter value is a string and cannot be JSON null. The hook files a
  copy, so a `SchemaProvider` schema shared with a body keeps its null there,
  and huma's validation is unchanged. Only the top level changes: `items` and
  `additionalProperties` keep their null. A config assembled by hand around
  `NewRegistry`, one whose `OnAddOperation` the application replaces, or one
  that uses an `OperationDocumenter` that files operations without
  `AddOperation`, does not get the hook.
- **One reflector.** `New` passes the reflector from
  `WithConfig(WithReflector(r))` to both the graph emission and the bridge, and
  it is the only reflector of the document.
- **Library components installed** on the component set: `CursorPagination`,
  `CursorPaginationTotal`, `PagePagination`, `Error` (exported name constants
  `*Component`). Without `WithErrorType`, `Error` is the opaque
  `{code, message}` fragment; it stays installed, but with stock `NewError`
  nothing references it and huma's served document prunes it. Idempotent for
  identical re-registration; a conflicting application component squatting a
  name panics, and so does mixing the opaque and a reflected `Error` over one
  component set.
- **`WithErrorType(t)`** reflects `Error` from `t` (pointer or value of a named
  struct; anything else panics): its nested structs become components alongside
  it, and `t` is bound to `"Error"`, so huma resolves the type to that
  component. It does not make `huma.NewError` return `t`: huma's own error
  responses and `Errors(...)` document `Error` only when `NewError` returns
  `t`, and otherwise the type `NewError` returns (`ErrorModel` on stock huma).
  huma adds those responses at `Register`: `500` when `Operation.Errors` is
  non-empty, `422` as well when the operation also has any parameter (path,
  query, header or cookie) or a body, and `default` when `Operation.Errors` is
  empty and there is at most one response. `Errors(...)` writes `Responses`,
  not `Operation.Errors`, so on its own it triggers none of them.
- **Error type versus node wire types.** Under `New`, the error type must not
  reach a node wire type: reflecting it registers that wire type under its Go
  name before `Bind` binds it, and `Bind` panics. With `NewConfig` +
  `WithRegistry` after `RegisterNode`, the wire type is already bound and the
  error type may reach it.

There are deliberately **no knobs** for `AllowAdditionalPropertiesByDefault` /
`FieldsOptionalByDefault`: huma applies them only to its own map registry, so
they would be silently inert against the bridge. huma's global
`DefaultArrayNullable` is inert too for a slice without a codec method, which
the bridge always answers nullable, and for a substitute's `As`, which takes
its null from its key. Required-ness and
additional-properties are the canonical reflector's verdict. Note the migration
gotcha: by default the reflector does *not* emit `additionalProperties: false`,
so bodies accept unknown properties where stock huma rejects them; pass
`WithReflector(&reflector.Reflector{CloseObjects: true})` to close every
reflected object ([`docs/reflector.md` → Closed objects](reflector.md#closed-objects)).
huma's own `required:"true"` and `nullable:"true"` tags on a body type are
reflection errors: required-ness follows the `json` tag's omit options and
null the Go type, both through the `Nullability` policy
([`docs/reflector.md` → Nullability](reflector.md#nullability)). Instead of
`required`, use an omit option (`omitempty`, `omitzero`) on the fields that
may be absent; instead of `nullable`, a pointer or a custom `Nullability`
policy.

## The Registry bridge (registry.go)

```go
func NewRegistry(c *apidoc.Components, r apidoc.Reflector) humav2.Registry // panics on nil args
func (b *Registry) Components() *apidoc.Components
func (b *Registry) CheckParams(in reflect.Type) error // see the parameter tag check under API
```

`Schema(t, allowRef, hint)` resolution order: (1) `RegisterTypeAlias` aliases;
(2) types the reflector substitutes → resolved as their `As` type, which is not
substituted again (an entry the reflector refuses panics with its error); (3)
node wrapper types → `$ref` to W's component; (4) types already bound to a
component name; (5) the success-envelope derivation (before any reflection); (6)
non-component-worthy types (scalars, slices, maps, `time.Time`, `url.URL`,
`SchemaProvider`/`TextUnmarshaler` implementors) → huma's own `SchemaFromType`
answer, with every slice, array and map built by the bridge so each element is
met at its position, and with the null `encoding/json` writes: a slice, map or
`[]byte` without a write method `encoding/json` calls at its position is
nullable and a fixed-length array is nullable only through a pointer
(`*[2]int8`), whatever `huma.DefaultArrayNullable` says, and an element admits
`null` by the reflector's element rule (a pointer, an interface, or such a slice
or map, a bound component's `$ref` included: `[]*Sub` items
`anyOf[$ref, {"type":"null","enum":[null]}]`), so a top-level body and its
elements read as a struct field of the same type does in the reflector (a
`SchemaProvider` type keeps huma's answer, and the rule reaches parameter
schemas huma builds through the registry too, whose top-level null `NewConfig`'s
filing hook then removes, so a slice parameter reads `"type":"array"`). The
elements of an array held as a map's value, at every depth, are not addressable,
so a slice or map with pointer-receiver codec methods only admits `null` there
too (`map[string][2]T` items), as `encoding/json` writes a nil one. An integer
kind gets the reflector's `format` and range where huma writes `int32` for
`int8` … `uint32`, `int64` for `uint64` and no upper bound (`int8` is
`{"type":"integer","format":"int8","minimum":-128,"maximum":127}`, `uint` and
`uint64` `{"type":"integer","format":"uint64","minimum":0}`; see
[reflector.md](reflector.md)), so huma validates the value against the range the
handler's Go type holds, at the top level, as an element and as a parameter,
where a `minimum`/`maximum`/`format` field tag still replaces the derived value
(an unmarshal-only codec, `SchemaProvider` or `SchemaTransformer` type keeps
huma's answer, except in the bodies of an operation `wfhuma.Register` registers,
below), and a `[N]byte`, which huma writes as a base64 string, is the array of
`N` integers `encoding/json` writes (`[3]uint8` is
`{"type":"array","minItems":3,"maxItems":3,"items":{"type":"integer","format":"uint8","minimum":0,"maximum":255}}`;
a `[]byte` stays base64, and a `[]E` of a byte kind whose element has
`MarshalJSON` or `MarshalText` on either receiver, or `AppendText` or
`MarshalJSONTo` on Go 1.27's default `encoding/json`, is the array of `E`
`encoding/json` writes; a `[N]byte` or `[]E` with only a read method of its own,
such as `UnmarshalJSON`, is that array too), while a scalar, a byte array or
slice, or any other slice, array or map with a write method is what
`encoding/json` writes, as the reflector describes it: `{"type":"string"}` for
`MarshalText`, or `AppendText` on Go 1.27's default `encoding/json`, and
otherwise the shape of the same type without the method, with the integer rule,
a JSON marshaler (`MarshalJSON`, or `MarshalJSONTo` on Go 1.27's default
`encoding/json`) only once the reflector accepts it (an unmarshal-only codec,
`SchemaProvider` or `SchemaTransformer` type keeps huma's answer, except an
unmarshal-only codec in the bodies of an operation `wfhuma.Register` registers,
below). In the response body of such an operation, which is not read, the
reflector's reports on the elements of a JSON marshaler container for being read
otherwise than written are not applied: with a `*reflector.Reflector` the bridge
acknowledges those element types in a copy of it for that check, never one with
a JSON write method, nor a pointer text writer where the reflector assumes it
addressable (a `[N]T` element). So a `type Pair [2]PE` with a value
`MarshalJSON`, whose `PE` has `(*PE).MarshalText`, panics with the reflector's
report on `PE`, as a response body and as a struct field, even when
`Marshalers` acknowledges `Pair`. Hold the elements through a pointer
(`[2]*PE`) or give `PE`'s method a value receiver, and `Pair`'s schema has the
elements' text. A slice, array or map its own visible write method writes
admits `null` only behind a pointer, since `encoding/json` calls the method on
a nil one, whatever `huma.DefaultArrayNullable` says (`type Tags []string` with
a value `MarshalText` is `{"type":"string"}`, `*Tags`
`{"type":["string","null"]}`). A pointer-receiver method counts only where
`encoding/json` can take the value's address, as in the reflector: in a slice
element, behind a pointer, and in an array element where its array can, never
in a top-level response body or a map value, so a `type PE uint8` with
`(*PE).MarshalText` is `{"type":"string"}` items in `[]PE` and in `[][2]PE`, but
the integer rule as a response body, a map value and the items of a response
body `[2]PE`; without an `UnmarshalText` such a type cannot be sent in a request
body where it is a string, because `encoding/json` reads only a number into it.
The request body of an operation `wfhuma.Register` registers is addressable at
every depth: huma decodes it into an addressable field, and `encoding/json`
decodes a map value into an addressable temporary. huma's `Registry.Schema` call
does not say which body it asks for, so `Register` tells the bridge `I`'s and
`O`'s `Body` types for the duration of the registration. There a scalar or byte
type is what `encoding/json` reads, whatever its write methods: the plain string
for a type with `UnmarshalText` and no JSON read method (`UnmarshalJSON`, or
`UnmarshalJSONFrom` where `encoding/json` is backed by `encoding/json/v2`), its
kind for a type with no read method, and the rule above for a type with a JSON
read method, which `encoding/json` calls ahead of `UnmarshalText`, so such a
type with no write method is its kind, not huma's string for its
`UnmarshalText`: a request `Body T` with `UnmarshalJSON` beside `UnmarshalText`
is the integer rule for an `int` and accepts `3`, a slice, array or map of that
kind is an array or object, and a `[N]byte` the array of `N` integers. There a
slice, array or map admits `null` only where `encoding/json` writes it at that
addressable position, by the null rule above, so an array only behind a
pointer, whatever its methods: a request `[]int` or
`map[string]int` admits `null`, while a request `Body Scores`, `type Scores
map[string]int` with a value `MarshalJSON`, is
`{"type":"object","additionalProperties":…}` and refuses `null`, and a request
`Body Tags`, `type Tags []string` with a value `MarshalText`, is
`{"type":"array","items":{"type":"string"}}`. A byte slice not read as text,
`[]byte` included, is the base64 string, or the array of its elements where its
element writes itself, never both, with that null rule: a request
`Body []byte` is `{"type":["string","null"],"contentEncoding":"base64"}` and
accepts `"AQI="` and `null` but not `[1,2]`, a byte slice with a value
`MarshalText` `{"type":"string","contentEncoding":"base64"}`, and a `[]E` of a
byte kind whose `E` writes itself the array of `E`'s request schema, which
accepts `[1,2]` and `null` but not `"AQI="`, while a `[]E` whose `E` only reads
itself, through `UnmarshalJSON` or `UnmarshalText`, is the base64 string. A
byte slice read through `UnmarshalText` alone is the plain string,
`{"type":["string","null"]}` without a write method. A struct the body reaches
is its component, which serves both directions with the reflector's rules, so
its `[]byte` and map fields are the written form, as a request body of their
type is, admitting null by the field's nullability verdict (`json:"b"` does,
`json:"b,omitempty"` does not): a `[]byte` field is the base64 string, and a
request with `[1,2]` there is a 422 (see [Config](#config-configgo)). A
request `Body PE` with `(*PE).UnmarshalText` is `{"type":"string"}` and accepts
`"eee"`, as do the values of a `Body map[string]PE`; without the `UnmarshalText`
it is the integer rule and accepts `3`; a response `Body PE` is the integer
rule, as is the response `Body map[string]PE` value that `encoding/json` writes
as `{"k":3}`.
The reflector refuses such a map value unless `Marshalers` acknowledges it,
because its one component serves both directions; the bridge does not apply that
check, because it serves the request schema and the response schema apart, each
as `encoding/json` reads or writes it. On huma's own path in the response body
of such an operation, elements and map values included, a type with no write
method `encoding/json` calls there is the kind `encoding/json` writes, with the
element and null rules, not huma's string for its `UnmarshalText`: a
`type Code int` with only `(*Code).UnmarshalText` is the integer rule, a
`type Tags []int` with only `UnmarshalText` the array of `int`, a `[16]byte`
with only `UnmarshalText` the array of 16 integers and such a `[]byte` the
base64 string, and an `int8` with only `UnmarshalJSON` the reflector's `int8`
range where huma writes `int32`. A struct the body reaches is its component,
where the reflector refuses a field of such a text unmarshaler unless
`Marshalers` acknowledges it, except a string kind or a base64 byte slice, which
writes the JSON string it reads. A body registered through `humav2.Register`
directly, whose side the bridge cannot tell, keeps huma's string for a type with
read methods only, which describes what `UnmarshalText` reads, not what
`encoding/json` writes, while a type whose write method `encoding/json` cannot
call there is its kind, as in a response: a request body `type Tags []int` with
`(*Tags).MarshalText` and `(*Tags).UnmarshalText` registered that way is
described as an array although `encoding/json` reads only a string into it. A
struct reached inside a request body is its shared component, described as the
reflector describes it, so a map field inside it keeps the reflector's map value
rule. One type as both the request and the response body of an operation is
served in both forms, because huma stores the two schemas apart: a `Body PE` on
both sides is `{"type":"string"}` in the request and the integer rule in the
response, and a `ZLevel int` with a value `MarshalText` and no read method is
the integer rule in the request and `{"type":"string"}` in the response. A
request body registered through `humav2.Register` directly is met as a response
body is (see the parameter tag bullet below). A struct kind on huma's own path
(a text unmarshaler, `time.Time`, `url.URL`) is what `encoding/json` writes at
its position too: the plain string for a text writer `encoding/json` calls
there, so `netip.Addr` is `{"type":"string"}`, not huma's `format: ip`, which
its `MarshalText` does not guarantee (the zero value writes `""`), and
otherwise the reflector's form for a field of that type, or for a map value
where the value is not addressable, with null through a pointer: `*big.Int`,
whose `MarshalJSON` writes a number, is `{"type":["integer","null"]}` as a
body, an element or a map value, and `url.URL`, which `encoding/json` writes as
its fields, is `{"$ref":"#/components/schemas/URL"}`, the reflector's
component, which the bridge serves typed and validates but binds to no type,
so a `url.URL` parameter keeps huma's `{"type":"string","format":"uri"}`; the
components it reaches, such as `url.Userinfo`'s, are owned and bound as on the
struct path. `time.Time` keeps huma's date-time string, which is the
reflector's, and a struct with read methods only keeps huma's string where a
scalar does. A struct asked for as a response header keeps huma's answer
(`*url.URL` is `{"type":["string","null"],"format":"uri"}`), since huma writes
a header through its own formatting, not `encoding/json`, and so does a
multipart form field huma parses from its text value (see the bullets below,
and the response header bullet for `humav2.Register`). A parameter keeps its kind with the
integer rule whatever its methods, since huma parses it by kind and
`encoding/json` never reads it, and an `http.Cookie` parameter is
`{"type":"string"}`, the cookie value huma parses it from, where huma describes
the struct; (7) everything else → canonical reflector, with the top component
*and* every auxiliary registered into the shared set. Every binding the set
already holds (`Components.TypeNames`) goes to the reflector as a name override,
so a nested wire type the graph binds as `Book` is `$ref`'d as `Book`, not
`BookWire`; the component the reflector emits under such a name is skipped,
since the set's version is the authority.

Contracts and gotchas:

- **Anonymous structs cannot become components** — the reflector inlines them,
  and the bridge panics with a message telling you to name the body type. A named
  type whose schema the reflector inlines (a struct that declares a trivial schema
  of its own) gets its own component when it is a top-level body or a slice
  element, the root the bridge reflects; a same-named type elsewhere is a name
  collision. A type whose declared schema is a `$ref` gets no component even
  there, and the bridge panics with a message saying to wrap it in a named
  struct or give it a huma `SchemaProvider`.
- **The default reflector runs the marshaler check.** A body that reaches a type
  writing its own JSON (a visible `MarshalJSON`, or another codec its schema may
  not match) panics at registration with
  `adapters/huma: reflecting <T> into component "<name>": reflector: unacknowledged marshalers: …`.
  A scalar, slice, array or map on huma's own path with a `MarshalJSON` (or
  `MarshalJSONTo` on Go 1.27's default `encoding/json`) visible at its position
  gets the same check and panics with
  `adapters/huma: describing <T>: reflector: unacknowledged marshalers: …`; a
  parameter does not, except a type the component set binds that carries a tag
  `Register` checks (see [API](#api-apigo-requestgo-boundgo)). The same check
  makes `New` panic with `adapters/huma: emitting graph components: …` for a
  node wire type that writes its own JSON, and `NewConfig` panic for such a
  `WithErrorType` type. Describe the type's bytes and acknowledge it with
  `WithReflector(&reflector.Reflector{Marshalers: map[reflect.Type]bool{reflect.TypeFor[T](): true}})`,
  or describe it in `Substitutes` (see [reflector.md → Marshaler
  check](reflector.md#marshaler-check)). A struct kind on huma's own path with
  such a writer, which the reflector describes by its Go fields once
  acknowledged, panics the same way (a decimal-like struct with a value
  `MarshalJSON` and `UnmarshalText` panics with
  `adapters/huma: describing <T>: reflector: unacknowledged marshalers: … <T> (json.Marshaler)`);
  give it a `Substitutes` entry, `As: string` for one that writes a JSON string
  (`decimal.Decimal` is a built-in row), or acknowledge it with a `Set` delta.
- **A parameter is a schema request with an empty hint.** huma builds every
  parameter schema with an empty name hint and names every body and element
  it asks for, and the bridge relies on that to give a parameter its kind
  instead of the codec rule. The exceptions are huma's own: a `default` tag,
  which huma converts with an empty hint and sets by kind, so the parameter
  answer is right there; autopatch's JSON Patch body, which resolves to a
  reflected struct either way; the data of an `sse.Register` event under the
  empty name, the default event, which gets the parameter rule though
  `encoding/json` writes it, so a type with a visible `MarshalText` is
  documented there by its kind; and a multipart form field (below). A direct
  `Registry.Schema` call with an empty hint, a `SchemaProvider`'s included, is
  treated as a parameter.
- **A response header gets the body rule.** huma asks for a response header's
  schema under a name hint, like a body's, though it writes the header by
  kind. A header type with a visible `MarshalText` is documented as a string,
  and one with an unacknowledged `MarshalJSON` panics at registration. A
  struct kind keeps huma's answer there under `wfhuma.Register`, which tells
  the bridge that huma asks for the headers after the response body; through
  `humav2.Register` directly the bridge cannot tell the header's ask from a
  body's, so a `*url.URL` header is documented as the `URL` component's `$ref`
  while huma writes its string. Declare such a header as `url.URL` by value,
  for which huma asks for `string`, or as a `string`.
- **huma writes a `[]byte` response body raw.** When a response `Body` holds
  a value of type `[]byte` exactly, huma writes its bytes as they are, not
  through the JSON format, and sets no `Content-Type` of its own, so unless an
  output `header:"Content-Type"` field sets one, `net/http` sniffs one from
  the bytes (`application/octet-stream` for `{1,2,'h','i'}`,
  `text/plain; charset=utf-8` for `hi`); a nil slice is an empty body. The
  document still describes it as `application/json` with
  `{"type":["string","null"],"contentEncoding":"base64"}`, the JSON string
  `encoding/json` would write. A named byte slice (`type B []byte`) is not
  written raw: huma encodes it as that base64 JSON string (`"aGk="`).
- **A multipart form field gets the body rule in the document.** huma
  documents a `MultipartFormFiles[T]` field under its form name, like a body
  element, but parses and validates it as a `form` parameter, by kind. A field
  type with a visible `MarshalText` (`type VE uint8` with a value
  `MarshalText`) is documented as `{"type":"string"}` while huma accepts only
  the integer it parses (`v=3` reaches the handler, `v=eee` is a 422), and one
  with an unacknowledged `MarshalJSON` panics at registration. Declare such a
  form field with its underlying kind for the document to match. Under
  `wfhuma.Register` a struct kind there keeps huma's answer, since huma parses
  it from the text value (a `url.URL` field is
  `{"type":"string","format":"uri"}`), except a field tagged
  `contentType:"application/json"`, which huma reads with `encoding/json` and
  which gets the body rule (`$ref URL`).
- **The elements of a `SchemaTransformer` slice or map are resolved by huma**,
  which asks for them without a position, so a pointer-receiver method of the
  element type never counts there.
- **An auxiliary component's owner** (the Go type the bridge serves and validates
  it as) is the reached type the reflector defined under that name, found by
  `reflector.ComponentName`, so a generic instantiation (`Page[Leaf]` as
  `PageLeaf`) is owned and validated too. A same-named type the reflector
  inlines is not bound to it when a reached struct defines the name. When the
  reflector's answer is ambiguous, the component gets no owner and is served
  opaque. A same-named type the reflector never reaches, held only by a type
  that declares its schema or is written through its text or JSON codec,
  is not its owner, even when it fails reflected alone. Behind a text or JSON
  codec holder, though, such a type that defines the same schema alone makes
  the answer ambiguous, so the component is served opaque; behind a type that
  declares its schema it is never considered.
- **A reached owner whose Preparer needs its parent is not found.** When
  reached types share a name, the owner search reflects each as a root, where
  a Preparer that reads `Parent` fails; that owner counts as not defining the
  name, so the component gets no owner and is served opaque, or is owned by a
  same-named type that defines it alone.
- **A reached named type whose name holds another schema panics.** When a body
  reaches a named type the reflector defines as a component (a struct; a named
  slice, array or map, self-holding or not; a scalar with `Enum()`; a named
  interface) under its `reflector.ComponentName`, the sanitised name of a
  generic instantiation included, and the set's component under that name,
  bound to another type or not, is not that type's definition (for example
  another `Error` under `WithErrorType`), the bridge panics at wiring instead of
  `$ref`ing it to that component; rename the type, or `Add` a component of its
  own and bind it with `RegisterType`. A self-holding body is refused the same
  way; bound so, such a body is served as a bare `$ref` to that component (see
  [Config](#config-configgo) for its nil body). A component that is the type's
  definition keeps registering, and a named type the reflector inlines (`type
  State string`, a slice with a value `MarshalText`) is not checked. Stock huma
  reflects `huma.ErrorModel` and `huma.ErrorDetail` through the bridge on every
  `Register`, so those two names
  are always bound: an application struct named `ErrorModel` or `ErrorDetail`
  panics too, and the panic may name huma's type as the reaching side; rename
  the application's type. When another type owns the name, the panic names
  both, since either may be the one the caller cannot rename (a
  standard-library or third-party type): `rename whichever of <T> and <U> is
  yours, or bind it to a component of its own with RegisterType and Add that
  component`; two types that print alike are named by import path, and a type
  declared inside a function under a package-level type's name by its fields
  too. A struct huma's own path meets (a `url.URL` body, step 6) is
  checked the same way, in either order: an application struct `app.URL`
  registered first and a `url.URL` body then panics with
  `adapters/huma: url.URL, whose component name is "URL", a name the component set binds to another type; rename whichever of url.URL and app.URL is yours, or bind it to a component of its own with RegisterType and Add that component`,
  the other order with the refusal of `app.URL`, and `url.Userinfo` beside an
  application `Userinfo` likewise. So is such a struct reached as a field
  (`Link *url.URL`, or a struct with `UnmarshalText` that `Marshalers`
  acknowledges), with the body named as reaching it
  (`adapters/huma: app.Link reaches url.URL, whose component name is "URL", …`).
  Rename the application's type, or `Add` a component such as `StdURL` and
  `RegisterType(reflect.TypeFor[url.URL](), "StdURL")`. `time.Time`, which the
  reflector defines no component for, never clashes with an application
  `Time`. A type huma names
  otherwise than the reflector does (`lowerClash` as `LowerClash`) is refused
  under huma's name the same way.
- **A component name outside the OpenAPI key alphabet panics.** A body that
  reaches a struct whose name lies outside `^[a-zA-Z0-9._-]+$` (`type Ünit`, or
  a generic instantiation over it) panics at wiring with the reflector's
  `invalid component name` error naming the type, instead of emitting a key
  that breaks every `$ref` to it; rename the type, or `Add` a component under
  a legal name and bind it with `RegisterType`.
- **A substituted body is answered as its `As`.** A table type whose `As` is
  the reflector's uuid or date string (`pgtype.UUID`, a `NullUUID`,
  `pgtype.Date`), as a top-level body or the element of a slice or map body,
  is generated by huma as a plain `{"type":"string"}`, without the `format`
  the reflector writes for it as a field, so validation of that body is looser.
  An unnamed struct `As` on such a body panics as an anonymous body struct
  does; give the `As` a name. An `As` that reaches its own key again through
  types huma inlines panics rather than recursing: `[]K`, which the reflector
  refuses too, and a named slice or map (`type L []K`), which the reflector
  defines and accepts. Name the recursive part with a struct.
- **A body that holds itself through containers alone panics, except where the
  reflector describes it.** A slice, array, map or pointer type whose elements
  reach the same type again with no struct between (`type L []L`,
  `type M map[string]M`, `type S []*S`, `type P *P`) panics at registration,
  naming the type (and the field) and the fix: wrap the recursive part in a
  named struct type (`type T struct{ Items []T }`) or use a named struct as the
  recursive element, which the reflector serves as a component that refers to
  itself. In a request body, and in any body registered through
  `humav2.Register`, which does not tell the bridge which body huma asks for, it
  panics as the body, as its element (`[]L`), or held by an exported field of a
  struct the body reaches (`type W struct{ L L }`; a struct the set binds and a
  field tagged `json:"-"` included, while an unexported field or an interface is
  not followed): huma's own walk of a request's input type, which looks for
  resolvers, reads every exported field and follows a container's element
  without remembering where it has been, so it never ends on one. With the
  bridge registry, `wfhuma.Register` applies that rule to the whole input type
  before it calls huma, so a field that is neither the body nor a parameter
  (`struct{ X L; Body int }`, ``struct{ X L `json:"-"` }``, an embedded struct
  holding one, a `Resolver`'s field) or a body the operation already declares a
  schema for panics too, naming the field (`field Body of struct { Body L }` for
  the body itself). huma walks such a field in its parameter search and its
  resolver search without asking the registry about it, so an operation
  registered through `humav2.Register` directly cannot be protected there: it
  hangs inside huma. The same holds for an output field other than `Body` and
  `Status` (`struct{ X L; Body int }`, embedded, `json:"-"` or `hidden:"true"`
  included), which huma's search for response headers follows without end:
  `wfhuma.Register` with the bridge registry refuses it naming the field, and
  `humav2.Register` directly stays unprotected. huma does not enter a named
  header field's struct (`struct{ X W; Body int }`), but asks the registry for
  the schema of each header it documents (the element type for a slice field,
  `string` for a field it writes through `String`, nothing for a
  `hidden:"true"` field), which the bridge answers by the request rule, so a
  self-holding field of that struct panics there; under `wfhuma.Register`,
  which tells the bridge that huma asks for the headers after the response
  body, the panic says the type is asked for as a
  response header's schema and names the output type. huma asks for a field of
  `T` in a `MultipartFormFiles[T]` raw body the same way, under its form name,
  before it searches `T` for parameters, so the request rule refuses a
  self-holding form field there (`struct{ X L }`, `struct{ X []L }`,
  `struct{ X W }` as `T`); under `wfhuma.Register` the panic says the type is
  asked for as a multipart form field's schema and names `T`. Where the
  operation, or a `Body` field with `contentType:"multipart/form-data"`,
  already declares a `multipart/form-data` schema, or the raw body's
  `contentType` is another, huma asks for none of them but still searches `T`
  for parameters, which follows a field whose own type holds itself
  (`struct{ X L }`, embedded too), or a `T` that holds itself
  (`MultipartFormFiles[L]`), without end: `wfhuma.Register` refuses it first,
  naming the field or `RawBody`, and `humav2.Register` directly hangs. In the
  response body of an operation `wfhuma.Register` registers, a named slice,
  array or map on such a cycle is described by the component the reflector
  defines for it when a struct field holds it, whose `$ref` ends the recursion
  huma's inline schema never would, with the null a nil value writes: `Body L` is `L`'s
  `$ref` or null, with `L` an array of `L`
  or null, and `[]L`, `map[string]L`, `*L` and `type S []*S` reach a component
  the same way. That component has no Go type, so `TypeFromRef` answers none for
  it. A self-holding container on a cycle with a `SchemaProvider` type, where
  huma's schema stops at the provider (`type A []B; type B []A` with `B` a
  provider, as `Body A` or `Body []B`), or which a text write method
  `encoding/json` calls at its position writes whole, is not walked into and
  keeps that answer. A JSON write method needs the acknowledgement in
  `Reflector.Marshalers` the reflector asks for, as it does inline. One with
  `UnmarshalText` and no write method needs none, and neither does a member that
  writes text through a pointer and is met only where `encoding/json` cannot
  call it (`type A map[string]B; type B map[string]A`, `(*B).MarshalText` and
  `(*B).UnmarshalText`): `encoding/json` writes their Go shape and a response is
  not read, so with a `*reflector.Reflector` the bridge acknowledges such types
  on the cycle in a copy of it for this one call, leaving the caller's
  `Marshalers` as they are; another `apidoc.Reflector` gets no such
  acknowledgement. Held by a struct field, one with `UnmarshalText` and no
  write method is in the struct's component, which serves both directions, so
  the reflector reports it as read only from a JSON string (`struct{ U U }`,
  `type U []U` with `(*U).UnmarshalText`) and the registration panics until
  `Marshalers` acknowledges it; acknowledged, its component is its Go shape,
  which is what `encoding/json` writes. A self-holding response body still
  panics where nothing describes it: a cycle no named slice, array or map closes
  (`type P *P`, `type Q *[]Q`), which the reflector cannot dereference, as the
  body, along its container chain or as a field `encoding/json` writes
  (`struct{ P P }`); a container whose write method needs a pointer, met by
  value (the body, a map value, an element of an array held by value), where
  `encoding/json` writes its elements while the reflector's component describes
  the method's bytes, with the fix to hold it through a pointer there
  (`Body *L`, `map[K]*L`) or give the method a value receiver; one whose schema
  huma builds inline from a `SchemaTransformer`; one whose component name, or
  that of a type on its cycle, holds another schema (see "A reached named type
  whose name holds another schema panics"); and one a `SchemaProvider` asks
  for with an empty name hint, which gets the parameter rule, whose inline
  schema has no `$ref` to end it. huma walks no output type and the reflector
  describes any other self-holding field with a component that refers to
  itself, so `type W struct{ L L }` and ``struct{ L L `json:"-"`; N int }``
  register as that response body and are refused as a request body. The panic gives the
  reason of its side, or under `wfhuma.Register` of the ask (a response header,
  a multipart form field).
- **A fixed-length array has its exact length on both paths.** A `[N]T` in a
  component comes from the reflector and one huma generates (a top-level body,
  its elements) from huma, both with `minItems` and `maxItems` `N`, a
  `[N]byte` included unless it writes its own text (see step 6). For `[0]T` the reflector leaves out the zero
  `minItems` while huma writes `minItems: 0`, which means the same. huma reads
  no array query parameter at request time (`[2]int8` with `query:"a"`
  answers 422 `unsupported param type`), so such a parameter shows only in the
  document. `Register` refuses a `minItems`/`maxItems` tag there that
  contradicts the length, as the reflector does on a struct field (see the
  parameter tag check below), and `CheckParams` returns the same refusal for
  an operation registered through `humav2.Register` directly; without that
  call huma applies the tag unchecked, so `[3]int` tagged `maxItems:"5"` is
  documented with `maxItems: 5`.
- **`Register` checks parameter tags; `CheckParams` checks them for huma's
  own `Register`; huma's own path elsewhere does not.**
  huma applies a field's tags after `Registry.Schema`, which sees only the
  type, so `Register` checks the parameters itself (see
  [API](#api-apigo-requestgo-boundgo)), as it checks a response body that
  holds a struct by value (see below). An operation registered through
  `humav2.Register` directly is checked only by calling
  `BridgeOf(api.OpenAPI()).CheckParams` on its input type (see
  [Without a graph](#without-a-graph)), its response body is not
  checked, and its request body is described as a response body is, not
  addressable at its top level or in its map values. Still applied
  unchecked: the tags of a parameter of such an
  operation without that call, of a request or response `Body` field itself,
  of a response header field and of a multipart form field, and the tags huma
  reads that the dialect does not (`doc`, `encoding`, `nullable`,
  `patternDescription`, `timeFormat`), with an array parameter's `default`,
  `example` and `const`.
  There `Loose int8` tagged `maximum:"1000"` is documented with
  `maximum: 1000`, and `default:"300"` on an `int8` documents `44`, the value
  huma converts it to, and answers every request that omits it with a 422.
- **`Register` refuses a response struct held by value whose write method needs
  a pointer.** huma's `Register` handler marshals
  `vo.Field(outBodyIndex).Interface()`, a copy of the response body, so a
  `Body T` is not addressable, and neither is a map value or the element of an
  array held by value. A value behind a pointer and a slice element are
  addressable, so the check follows pointers and slices to the map values and
  array elements they hold: `Body *T` and `Body []T` are not refused, while
  `Body *map[string]T` and `Body []map[string]T` are. When the write method
  `encoding/json` calls for a struct `T` held so in `O`'s `Body` differs from
  the one it calls through a pointer (`T` with only `(*T).MarshalText` is
  written from its fields, not as the text its schema describes),
  `wfhuma.Register` panics with
  `adapters/huma: <T> is held by value in the response body <B>, where encoding/json cannot take its address …`,
  whether or not `Reflector.Marshalers` acknowledges `T`. Declare `Body *T`,
  hold a map value or array element as `*T`, or, for a map whose `T` has a
  pointer text write method (`MarshalText`, `AppendText`), make the body a named
  struct type holding it; the reflector describes `*T` once `Marshalers`
  acknowledges `T`. A named holder does not fix a pointer JSON write method: its
  map value is `T`'s component, which a `Set` delta makes the method's bytes, so
  the panic does not offer it there. Or give the method a value receiver; a
  value-receiver `MarshalJSON` still needs that acknowledgement. The check reads
  `T`'s own methods only, so a by-value field of `T` with a pointer write method
  (`T{F PT}`) is still described in its addressable form while `encoding/json`
  writes it from its fields; hold the field through a pointer (`F *PT`) or
  declare `Body *T`. Likewise a map value of any struct the body reaches whose
  type has a pointer JSON write method acknowledged in `Marshalers`
  (`struct{ M map[string]PJ }`) keeps the component its `Set` delta describes
  while `encoding/json` writes its fields; hold it as `map[K]*PJ`. Either way a
  value receiver on the method fixes it too. The bridge cannot ask the
  reflector which fields these are: the reflector describes a type with a JSON
  write method acknowledged in `Marshalers` by its Go shape at every reach,
  leaving the method's bytes to a `Set` delta or a substitute's `As` that every
  reach shares, and it gives a text write method's field form only inside a
  named type holding `T` as a map value, which the bridge cannot declare at run
  time. The check stops at a map, a slice or an array with its own write method
  that `encoding/json` calls there (`type Tags map[string]T` with a value
  `MarshalJSON`), which writes its elements itself. A request body is decoded
  into an addressable field and is not checked, and neither is a
  `SchemaProvider` or substituted `T`. A substitute's `As` describes every
  reach, so a substituted `T` with a pointer write method is documented as its
  `As` where `encoding/json` writes its fields instead (`Body T`, a map value, a
  by-value field); hold it through a pointer there or give the method a value
  receiver. In a body registered through `humav2.Register` directly, where this
  check does not run, a struct kind the bridge leaves to huma (one with
  `UnmarshalText`, such as `big.Int` or `big.Float`) whose write methods need a
  pointer, met by value where `encoding/json` cannot take its address, panics,
  in a request body alone too, which the bridge cannot tell from a response
  body there. The body itself, or an element of an array held by value, is
  named with its fixes:
  `adapters/huma: big.Float is held by value as the body itself, where encoding/json cannot take its address when huma writes it, so it is written as its fields but read by its method; hold it through a pointer (Body *big.Float), or, for a request body, register the operation through adapters/huma's Register, whose request body is addressable`
  (`[N]*big.Float` for an array element). A map value gets the reflector's report,
  `adapters/huma: describing big.Float: reflector: unacknowledged marshalers: … math/big.Float (pointer-receiver codec in a map value: written as its fields, read by its method)`;
  hold it as `map[K]*big.Float`, or register a request body through
  `wfhuma.Register`.
- **An unnamed map body documents its values by their component.** huma inlines
  a body of an unnamed map type (`map[string]T`) and asks the bridge for `T`,
  which answers `T`'s component `$ref`, the form `T` has where it is
  addressable. When a value `T` holds by value has a pointer-receiver write
  method, `encoding/json` writes it from its fields inside the map's values
  instead, so the document and the validation describe another form than the
  wire. Use `map[K]*T`, whose values are addressable, or, when that method is a
  text write method, name the body type, a struct holding the map, whose map
  value the reflector describes as `encoding/json` writes it; a JSON write
  method keeps the component every reach shares there. A write method on `T`
  itself makes `Register` panic (see above).
- **Node wrappers must never reach the reflector.** A transitive walk guards the
  reflection path: a wrapper (or an envelope struct nested inside a plain
  struct) found on the way panics at wiring time, because the reflector would
  emit `{}` for it. Nodes appear only as an envelope `data` field, an open-page
  extra, or a body type of their own.
- **Serving rule**: a component whose Go wire type is known and is a struct is
  served typed (documented *and* validated); anything else — no wire type, or a
  non-struct binding — is served as one opaque `Extensions` fragment. The served
  document is byte-identical either way; only huma-side validation is lost.
- **Concurrency**: registration (`Schema`, `RegisterTypeAlias`) is
  wiring-time-only and not self-concurrent; `SchemaFromRef` is on the
  request-validation hot path and caches conversions under a mutex.
- Any reflection/registration failure **panics** — a half-built document is
  worse than a loud stop at startup.

## API (api.go, request.go, bound.go)

Everything above is a free function over something the application assembles by
hand. `API` is the one object that owns the decisions which must agree with each
other: the compiled graph, the `include.Options` the planner enforces, the
component set the document is written into, and the huma API the operations are
registered on.

```go
func New(g *graph.Graph, opts include.Options, title, version string, o ...Option) *API
func WithFilterSyntax(s apidoc.FilterSyntax) Option   // default apidoc.FilterJSON
func WithConfig(c ...ConfigOpt) Option                // forwarded to NewConfig
func WithPolicies(p include.Policies) Option          // default: the zero Policies

func WithSequentialFetches(ctx context.Context) context.Context

func (a *API) Config() humav2.Config                  // build the router adapter with this
func (a *API) Components() *apidoc.Components
func (a *API) Graph() *graph.Graph
func (a *API) Options() include.Options
func (a *API) Attach(h humav2.API)

func (a *API) Include(res include.Resource) OpOpt
func (a *API) Inputs(res include.Resource) OpOpt
func (a *API) Errors(defs ...ErrorDef) OpOpt

func Register[I, O any](a *API, op humav2.Operation,
    handler func(context.Context, *I) (*O, error), opts ...OpOpt)
```

**`WithPolicies`** is the only way to give the engine an `include.Policies` from
the bridge: without it every `Bound` hands the engine the zero value, which
leaves `MissingRequired`, `MissingForeign`, `FetcherContract`,
`FetchConcurrency` and `MaxConcurrentEdgeFetches` unreachable from here. It is
API-level — one set for every `Bound` of this `API`.

**`WithSequentialFetches`** is the per-request off switch for parallel edge
loading: it returns a context under which `Bound.ctx` sets
`FetchConcurrency = include.FetchConcurrencySequential` **over** the API-level
policies, touching no other field. That is what a handler running inside one
`*sql.Tx` needs, since a transaction is not safe for concurrent use. A
per-request replacement of the whole `include.Policies` is deliberately not
offered: a handler passing a partly filled struct would silently zero
`MissingRequired`, `MissingForeign` and `FetcherContract`, making the
transactional request the most lenient one in the service — with no compile
error to show for it. The context key is private, like the request snapshot's.

**Order: `New` → `Attach` → every `Bind` → `Register`.** Both steps are guarded,
loudly:

- `Register` before `Attach` panics with `adapters/huma: Register before
  Attach` — there is no huma API to register on yet.
- A second `Attach` panics with `adapters/huma: Attach called twice` — it would
  install the middleware and the document hook twice over.
- `Register` walks the output type `O` (through pointers, slices, arrays, map
  keys and values, and struct fields) and panics on a `Node[W]` wrapper —
  this package's or the core `apidoc.Node[W]` — no `Bind` registered.
  Without the guard the same wiring bug surfaces later, deep inside huma's
  reflection, as `Node[W].Schema` failing to find W's component.
- `Register` panics on a struct `O`'s `Body` holds by value, directly or as a
  map value or an array element held by value, behind pointers and slices
  too, whose write method needs a pointer (see the Registry bridge's
  "`Register` refuses a response struct held by value" note).
- `Register` tells the bridge the `Body` types of `I` and `O` while huma
  registers the operation, so `I`'s body is described where `encoding/json`
  reads it, addressable at every depth, up to a struct, which is its shared
  component as the reflector describes it, map fields included, and panics
  when one type is both bodies and the two forms differ (see step 6 of the
  Registry bridge's resolution order). An operation that already holds a request body schema
  for the body's content type keeps it, and huma never asks for `I`'s body.
- `Register` reflects each parameter field of `I` (a `path`, `query`,
  `header`, `form` or `cookie` tag, found as huma finds them) through the
  bridge's reflector as a one-field struct, and panics with
  `adapters/huma: parameter <name> (field <Field> of <input type>): …`, the
  reflector's message without its holder path, when the reflector refuses its
  tags. The field is reflected as the type the bridge describes the
  parameter as: a type the component set binds as itself, so its tags are
  checked beside its `$ref` as on a struct field, its kind for a scalar,
  whatever its codec methods, a string for a text unmarshaler (a
  `[16]byte` UUID with `UnmarshalText` included) and for a struct huma
  describes as a string (`url.URL`, whose `{"type":"string","format":"uri"}`
  takes `maxLength` or `format:"uri-reference"`) and for `http.Cookie`,
  and `[]byte` for another
  byte slice or array; the type of a `SchemaProvider` or `SchemaTransformer`
  is not checked. huma's own tags are left out, and the tags huma puts on an
  array parameter's items (`format`,
  `enum`, the bounds, `multipleOf`, `minLength`, `maxLength`, `pattern`) are
  checked as `items.` tags. So `X int8` tagged `query:"x" default:"300"`
  panics, as `[3]int` tagged `maxItems:"5"` does, and
  `[]int8` tagged `enum:"1,300"` panics on `items.enum`. The schema of the
  check is discarded: the parameter keeps the kind answer of step 6. Because
  a bound type is checked as a struct field of that type is, a bound type
  with its own `MarshalJSON` needs the marshaler acknowledgement as a
  parameter once it carries a checked tag, and panics with
  `adapters/huma: parameter <name> (field <Field> of <input type>): reflector: unacknowledged marshalers: …`
  without it.
- `Registry.CheckParams(in)` runs the same check on the input type `in`
  (pointers dereferenced) and returns the first refusal as an error with
  `Register`'s panic text instead of panicking; the error unwraps to the
  reflector's own, so `errors.As` finds a `*reflector.PathError` when the
  reflector returned one. A nil
  `*Registry` returns `adapters/huma: CheckParams on a nil *Registry`, and an
  `in` that is not a struct, `nil` included, returns
  `adapters/huma: CheckParams: input <in> is not a struct`, as huma requires
  a struct input.
- Both keep the reflector's element hint and add `; on a parameter, drop
  the tag` after it, as in `tag minimum does not apply to an object, …; put
  it on the elements with additionalProperties.minimum; on a parameter, drop
  the tag` for a `map[string]int` parameter (and `…; put the values on the
  elements with additionalProperties.enum; on a parameter, drop the tag` for
  its `enum`). Element keyword tags (`items.*`, `additionalProperties.*`) are
  not applied to parameters: huma does not read them and the bridge does not
  forward them. huma puts an array parameter's plain scalar tags on its
  items, which the check reads as `items.` tags.

`New` does the emission itself: `apidoc.EmitComponents(&reflector.Reflector{},
g.Roots())` collects the reachable set from the roots and its fragments are
added, in sorted order, to a fresh `apidoc.NewComponents()`; the config is
`NewConfig(title, version, WithRegistry(c), extra…)`. A zero `opts` means
`include.DefaultOptions`. Any emission failure is a wiring error and panics, as
does a graph node named like a library component (`Error`, `PagePagination`,
`CursorPagination`, `CursorPaginationTotal`): `adapters/huma: node "Error"
collides with the library component of the same name`.

### Include and Inputs

`a.Include(res)` is `IncludeParamWithLimits(res, a.Options().Limits)` plus the
`400 INVALID_INCLUDE` response — the API's own limits, so the enumerated
`x-include-paths` cannot describe a deeper tree than the planner accepts.

`a.Inputs(res)` appends one query parameter per `apidoc.InputParams(res,
limits, syntax)` entry — `include`, `sort` (when enabled), `page` or `cursor`,
`limit`, `where` (when enabled) — copying each fragment's schema plus `Style` /
`Explode` (the bracket `where` is a `deepObject`). It is **idempotent**: a
parameter of the same name already declared in the `query` location is left
alone, since two same-named parameters in one location is an invalid OpenAPI
document. It also declares the 400 codes the resolver can produce:
`INVALID_INCLUDE` and `INVALID_PAGINATION` always, `INVALID_SORT` when sort is
enabled, `INVALID_FILTER` when filter is enabled — merged into the single `400`
response by `Errors`.

> **`Inputs()` parameters are DOCUMENTATION ONLY.** huma validates a query
> parameter against the tags of the *input struct's own field* and nothing
> else, so a parameter that exists only in `Operation.Parameters` is never
> checked by huma. The enforcement is `Bound.List` → `include.ResolveInputs`,
> which reads the same `include.Inputs` this documents — so the two cannot
> drift, but they are two different mechanisms, and the 400s come from the
> resolver, not from huma's validator.

`Inputs()` also **prunes**: every query parameter huma derives from `ListQuery`
that `apidoc.InputParams` did not document (the off-mode `page` or `cursor`,
`sort` with sorting disabled, `where` with filtering disabled) is removed, so
the document never advertises an input the resolver will reject. The removal
cannot happen in the decorator — huma appends the struct-derived parameters
*after* the decorators run — so `Inputs()` records the names in the operation's
metadata under `wireleaf:drop-query-params` (`Metadata` is `yaml:"-"`, so it
never reaches the document) and the `OnAddOperation` hook `Attach` installed
prunes them off the operation huma files. A hook, not a step after `Register`,
because `h` may be a `humav2.Group`: a group rewrites `op.Path` through its
prefix modifier on the way into the document, so the path `Register` holds is
not the path the operation is filed under. The parameters a decorator declared
**before** `Inputs()` in the option list are exempt from both the documenting
and the pruning; one listed after it is invisible to `Inputs()`.

### The request middleware (request.go)

`Attach` installs one `UseMiddleware` middleware. huma runs middlewares *after*
routing, so `ctx.Operation()` and `ctx.Param()` are already known; it snapshots
the request once into an `*include.Request` and stores it on the Go context
under a package-private key:

| field | source |
| --- | --- |
| `Method` | `ctx.Method()` |
| `Path` | `ctx.URL().Path` — as requested |
| `Route` | `ctx.Operation().Path` — the matched template |
| `OperationID` | `ctx.Operation().OperationID` |
| `PathParams` | `ctx.Param(name)` for every `{name}` of the template |
| `Query` | `ctx.URL().Query()` |
| `Header` | every header, via `ctx.EachHeader` (canonical keys) |
| `RemoteAddr` | `ctx.RemoteAddr()` |

The binding layer reads it back and hangs it off `include.Ctx.Request`, where
`Ctx.Header` / `Ctx.PathParam` / `Ctx.QueryValue` reach it from Wire functions,
guards, enrich hooks and fetchers. It is **raw, untrusted client input** — a
header is whatever the client or the edge proxy sent; interpreted per-request
state (the authenticated viewer, the tenant) belongs in `Ctx.Env`. The context
key is private, so nothing outside this package can substitute a forged
snapshot; outside HTTP (tests, workers) there is simply no snapshot and the
`Ctx` accessors tolerate `nil`.

### Bound (bound.go)

`Bind` ties **one** graph node to **one** wire type `W` and returns the value a
handler closes over: the resource for the document decorators, the
`include.Hydrator` for the engine calls, and the mapping of engine errors onto
huma status errors.

```go
func Bind[W any](a *API, node string) *Bound[W]

func (b *Bound[W]) Resource() include.Resource
func (b *Bound[W]) Include() OpOpt   // a.Include(b.Resource())
func (b *Bound[W]) Inputs() OpOpt    // a.Inputs(b.Resource())

func (b *Bound[W]) Get(ctx context.Context, id, inc string) (Node[W], error)
func (b *Bound[W]) Hydrate(ctx context.Context, doc any, inc string) (Node[W], error)
func (b *Bound[W]) List(ctx context.Context, q ListQuery, fetch include.ListFetcher) (Page[W], error)
```

`Bind` is **wiring**, so every failure panics:

- an unknown node panics inside `a.Graph().Resource(node)` (`graph: unknown
  resource <name>`);
- a node whose declared wire type is not `W` panics with `wire type mismatch
  for node …: graph declares X, Bind asked for Y` — the check is
  `apidoc.DerefType(reflect.TypeOf(node.WireSample())) == reflect.TypeFor[W]()`.

On success it calls `RegisterNode[W](a.Components(), node)` **once** per the
pair `(node, Node[W])` — the node name is also the component name — and records
`Node[W]` in the API's bound set, which is what `Register`'s output-type guard
reads. Hence the order `New → Attach → every Bind → Register`.

The key is the **pair**, not `W` alone: a second `Bind` of `W` under a different
node name still reaches `RegisterNode`, where apidoc refuses the remap
(`node type … already registered as "X", cannot remap to "Y"`). Keying on `W`
would skip registration and silently document that node's payloads as a `$ref`
to the first component.

`Get`, `Hydrate` and `List` each build a fresh
`&include.Ctx{Context: ctx, Registry: a.Graph(), Request: requestOf(ctx),
Policies: …}`, so a Wire function, guard or fetcher sees the request snapshot
the middleware stored (and tolerates its absence off the HTTP path). The
policies are the API's own (`WithPolicies`), with
`FetchConcurrency = include.FetchConcurrencySequential` forced on top when the
handler's context came through `WithSequentialFetches`.

**Error mapping.** An `*include.Error` (found with `errors.As`) becomes
`humav2.NewError(e.Status, e.Error())`: a bad `?include` / `?sort` / `?page` /
`?where` is the resolver's 400, a missing document is `NOT_FOUND` 404. Any other
error is returned **unchanged**, so an infrastructure fault stays a 500 and is
not dressed up as a client mistake.

**List parameters.** `ListQuery` is embedded anonymously in the operation's
input struct:

```go
type ListQuery struct {
    Include string `query:"include"`
    Sort    string `query:"sort"`
    Page    int    `query:"page"`
    Cursor  string `query:"cursor"`
    Limit   int    `query:"limit"`
    Where   string `query:"where"`
}
```

The tags carry **only the names**: the document comes from `Inputs()`, the
validation from `include.ResolveInputs` inside `List` (see the note above — they
share `include.Inputs`, but they are two mechanisms).

**Where comes from the API's filter syntax**, not from a per-call choice:

| `WithFilterSyntax` | source | parser |
| --- | --- | --- |
| `apidoc.FilterJSON` (default) | `q.Where` (empty → no filter) | `filters.ParseJSON` |
| `apidoc.FilterBracket` | `where[…]` keys of the request snapshot | `filters.ParseQuery` |

In bracket mode the filter comes from the `where[…]` keys, and a call with no
snapshot on the context fails with `adapters/huma: bracket filter needs Attach
…` — the keys can only be read off a real request. A **non-empty** `q.Where` in
that mode is the JSON spelling of a document that describes `where` as a
`deepObject`, so `?where={"title":{"eq":"x"}}` is a `400 INVALID_FILTER`, not a
silently unfiltered page. It cannot misfire: huma binds `ListQuery.Where` from a
literal `where=` key only, never from a `where[…]` one.

`List` then runs `ResolveInputs` and `Hydrator.Query(ctx, args, q.Include,
fetch)` and assembles the page:

```go
type Page[W any] struct {
    Data   []Node[W]             `json:"data"`
    Mode   include.PageMode      `json:"-"`
    Offset PagePagination        `json:"-"`
    Cursor CursorPaginationTotal `json:"-"`
}
```

Only the block of the resource's own mode is filled; the other stays zero.
Cursor mode fills `Cursor` (nullable `nextCursor` / `prevCursor` from the
fetcher's tokens, `hasNextPage` from `HasMore`, `hasPrevPage` from a non-empty
previous token, `limit` from the resolved limit, and `totalDocs` only when the
fetcher reported a total). Offset mode fills `Offset` with
`totalPages = ceil(total/limit)` and `hasPrevPage = page > 1`.

The pagination fields are `json:"-"` because the **application** owns its
envelope: a handler picks the block of its mode and returns its own
`{Data, Pagination}` body, which is what the envelope convention below derives
a document for.

> `Page[W]` is **not** usable as a huma response body — the envelope derivation
> refuses a `{data}` struct whose second field is not `json:"pagination"`, and
> the reflector then refuses the `Node[W]` it carries. Copy `Data` and the
> pagination block of the resource's mode into the application's own envelope
> struct.

## Operation layer (op.go)

```go
func Op(base humav2.Operation, opts ...OpOpt) humav2.Operation
func Errors(defs ...ErrorDef) OpOpt
func IncludeParam(res include.Resource) OpOpt
func IncludeParamWithLimits(res include.Resource, lim include.Limits) OpOpt
type ErrorDef struct{ Status int; Code, Message string }
func (d ErrorDef) Err(detail string) error
```

`Op` takes `base` **by value** and detaches the two reference fields before any
decorator runs: `Responses` is cloned, `Parameters` is capacity-clamped so an
append allocates. A shared base template therefore cannot leak one route's
errors or parameters into the next.

- **`Errors`** merges by status (sorted): codes sharing a status join into one
  description as `"CODE (HTTP n): message"` separated by `"; "`. The body is
  the schema huma uses for `NewError`'s type, with its media type:
  `application/problem+json` `$ref ErrorModel` on stock huma, `$ref Error`
  when `WithErrorType` names the type `NewError` returns. The hook `NewConfig`
  installs fills it when huma files the operation. Without `NewConfig` (a
  hand-built `NewRegistry`, `BuildInto`) the placeholder, an
  `application/json` `$ref Error`, stays. The placeholder also stays when the
  application replaces `cfg.OpenAPI.OnAddOperation` instead of appending to
  it, or uses an `OperationDocumenter` that files operations without
  `AddOperation`. Merging works on declarations, before filing: two `Errors`
  calls (or a base template plus an `Errors` call) contributing to the same
  status merge their **declarations** — kept in `Operation.Metadata`, never
  re-parsed from the rendered description, so a message containing `"; "`
  survives — instead of one overwriting the other; a duplicate def is not
  repeated. A response at that status that is not the placeholder is the
  application's own: `Errors` replaces it instead of merging into it, and the
  filing hook leaves it alone. No last-writer-wins on distinct codes.
- **`ErrorDef.Err(detail)`** returns the runtime error the def documents: a
  huma status error with status `d.Status` and message `"CODE: message"`, plus
  `" (detail)"` when `detail` is non-empty. It goes through `huma.NewError`,
  so under `NewConfig` the documented response and the runtime error agree by
  construction.
- **`IncludeParam`** appends an optional `include` query parameter of type
  string whose valid paths are enumerated from the graph itself (depth-first
  walk over includable edges bounded by `include.DefaultLimits`; use
  `IncludeParamWithLimits` with the handler's own `Limits` when they differ,
  a zero value meaning the defaults) and carried
  under the `x-include-paths` extension — documented for generators, not an
  enum, since the value is a comma-separated path list with per-edge arguments.
  Idempotent: an operation already declaring an `include` query parameter is
  left alone. Panics if the parameter schema cannot be built.

Post-registration fixes (both **panic** on an unregistered method/path — a miss
is a caller typo, not a runtime condition):

```go
func ApplyRequestBodyDoc(oapi *humav2.OpenAPI, method, path string, bodyT reflect.Type)
func ApplyResponseHeaders(oapi *humav2.OpenAPI, method, path string, headers map[int][]ResponseHeader)
type ResponseHeader struct{ Name, Description string; Schema map[string]any; Required bool }
```

- `ApplyRequestBodyDoc` replaces the `application/octet-stream` request body
  huma derives from a `RawBody []byte` input with bodyT's JSON schema — from
  bodyT's `apidoc.RequestBodyProvider` when it has one, else via the bridge with
  a per-operation naming hint (`<OperationID>RequestBody`, or method+path).
  The document's `Required` is always false. The handler sees that only when
  the operation is registered on the API itself, because under a prefixed
  `humav2.Group` huma's handler keeps its own required body and answers an
  empty one with 400.
- `ApplyResponseHeaders` attaches headers to already-emitted responses
  (copy-on-write — a shared `*Response` from a base template is shallow-copied,
  never written through). A status with no response yet gets a bare
  header-only one.

## Envelope convention and wire shapes (envelope.go, node.go)

A body struct qualifies as a success envelope when field 0 is `json:"data"`
typed as a registered node wrapper, a slice of one, or an
`apidoc.EnvelopeSchemaProvider`; then either it is the only field (`{data}`), or
field 1 is `json:"pagination"` typed `CursorPagination`/`CursorPaginationTotal`
(exactly two fields) or `PagePagination` (an *open* envelope: any further fields
are each documented and required, and nothing writes `additionalProperties`). An
`apidoc.BodySchemaProvider` short-circuits the whole convention. Anything else
reflects canonically.

The pagination doc schemas are hand-built and `number`-typed (not
`integer`/`int64`) to match the TypeScript client; `totalDocs` on
`CursorPaginationTotal` is optional. The Go structs exist only for
serialization.

`Node[W]` (`wfhuma.RegisterNode[W](c, "Component")`, `NodeOf[W](raw)`) carries
engine-hydrated bytes verbatim and implements `humav2.SchemaProvider` as a
`$ref` to W's component. It panics when reflected into a document whose registry
is not the wireleaf bridge, or when W was never registered — a missing
`RegisterNode` is a wiring bug, not something to auto-register silently.

## IR conversion (convert.go)

`toHuma` is a field-by-field copy with three real seams: a type array wider than
`["T","null"]` is an **error** (huma models one type plus a nullable flag);
`contentMediaType` rides through `Extensions`; `KindOpaque` fragments become a
zero schema with `Extensions` — served byte-identically but not validated by
huma. A null-only node gets `"enum":[null]` so huma's validator, which has no null
case, actually enforces it (semantically identical in 2020-12; apidoc output
carries the same form). Property order is lost (huma sorts a map on marshal).

## BuildInto (build.go)

`BuildInto(oapi *humav2.OpenAPI, c *apidoc.Components) error` verifies `c`
first (unresolved `$ref` stops assembly), then: no-op when the doc's registry is
already the bridge over the *same* `Components`; an **error** when it bridges a
different set (two component sets in one document is a wiring mistake); against
a plain huma registry, components merge in sorted order via the `Extensions`
bridge, with the name-clash check run over every name before the first insert —
a rejected merge leaves the doc untouched. Gotcha: this fallback path routes
fragments through a Go map, losing keyword/property order; the bridge wiring
does not, which is one more reason it is the shipped path.

## Build-time panics vs request-time behavior

Panics (at wiring/startup time, except a component conversion error, below): nil
`Components`/`Reflector`, reflection or registration failure (a component name
two types claim, or one outside the OpenAPI key alphabet, included), anonymous
body structs and named types whose declared schema is a `$ref`, a response
struct held by value (a body, a map value, an array element) whose write method
needs a pointer (through `Register`), a reached named type whose definition
differs from the set's component under its name, node wrappers reaching the
reflector, unregistered `Node[W]`, a body, input or output field or struct field
that holds itself through slices, arrays, maps or pointers alone (an input or
output field through `Register` with the bridge registry; in a response body
through `Register` only where the reflector does not describe it: a pointer
cycle, a pointer-receiver write method met by value, a `SchemaTransformer`, a
component name that holds another schema than its definition, a
`SchemaProvider`'s empty-hint ask), a parameter tag the reflector refuses
(through `Register`),
`BridgeOf`/`operationAt` on a wrong document, library-component name conflicts.
Errors (returned): `BuildInto`'s verify, clash, and wiring checks; `toHuma` on
an unrepresentable type array (surfaced as a panic at wiring time for
query-parameter and declared request-body schemas).
For a component, `Registry.schemaFor` converts on use and caches only a
successful conversion: a struct-bound component (served typed) whose type array
has no huma form panics on every validated request and every document fetch, and
also at wiring time when a caller requests a full schema (`Registry.Schema` with
`allowRef=false`) or resolves the reference during registration, as huma's
schema link transformer does through `SchemaFromRef`, while a component served
opaque never goes through `toHuma`. Otherwise nothing new panics at request
time, and validation follows the served document (strict casing, open objects).
Body decoding agrees with it: a key validation treats as unknown never reaches
a field, except one tagged `case:ignore`, and a `readOnly` value a client sends
reaches the handler (see [Config](#config-configgo)). Two departures, both
described there: a null for an optional property passes validation, and a
value the schema admits and `encoding/json` refuses fails decoding with a 422
at `body`. Input `encoding/json` reads but the document does not admit is a
422 at validation, also described there.

## Versions

go.mod pins `github.com/danielgtaylor/huma/v2 v2.39.1` and Go 1.26, plus
`github.com/qrotux/wireleaf` and `…/reflector` pseudo-versions (replaced by the
sibling checkouts inside the repo). `apidoc/crosscheck` is test-only.
