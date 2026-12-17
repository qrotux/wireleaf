# wireleaf

Declare your resource graph once — nodes, their wire shapes, and the edges
between them — on a builder, `Compile()` it, and get back, from that single
declaration:

- **include/exclude responses** with batched child loading (`?include=author,books`),
- **OpenAPI 3.1 components** for every node, with edges stitched into the schemas,
- **include-aware response schemas** (`SchemaFor`), where the edges a request
  actually asked for become `required`,
- **`x-include-paths`** — the enumerated set of include paths an operation accepts,
- a **huma bridge** that makes the same component set huma's own schema registry.

No ORM, no query builder: you supply the fetch closures, the engine supplies
the plan, the batching, and the bytes.

> **Status: v0. The API is unstable** and may change without a deprecation
> path, as v0 semver allows. Pin a version.

## Install

```
go get github.com/qrotux/wireleaf
```

The core module has **zero dependencies**. The reflector and the huma adapter
are separate nested modules, so huma reaches only consumers who import the
adapter, and no module a consumer imports requires `jsonschema-go`:

```
go get github.com/qrotux/wireleaf/reflector
go get github.com/qrotux/wireleaf/adapters/huma
```

## Quick start

[`examples/basic/main.go`](examples/basic/main.go) is the runnable version of
everything below: declaration → request time → build time.

### 1. Declare the graph

Rows are what the database hands you; wires are what the client sees.

```go
b := graph.NewBuilder()

book := graph.Node[bookRow, BookWire](b, "Book").
	Slug("book").
	Wire(func(r bookRow, _ *include.Ctx) BookWire {
		return BookWire{ID: r.ID, Title: r.Title}
	}).
	PrimaryKey(func(r bookRow) string { return r.ID })
author := graph.Node[authorRow, AuthorWire](b, "Author").
	Slug("author").
	Wire(func(r authorRow, _ *include.Ctx) AuthorWire {
		return AuthorWire{ID: r.ID, Name: r.Name}
	}).
	PrimaryKey(func(r authorRow) string { return r.ID })

// An edge addresses its target by the target's WIRE TYPE, resolved in Compile:
// declaration order (and even declaration file) does not matter, cyclic graphs
// need no late binding, and a typo in the type is a Go compile error. The
// ForeignKey/Guard closures are typed by the node's own Row — a wrong Row does
// not build. Includable is deny-by-default: an edge is invisible to ?include=
// until it is declared includable.
book.Edge("author", graph.ToOne[AuthorWire]()).
	ForeignKey(func(r bookRow) string { return r.AuthorID }).
	Inverse("books").
	Includable()
author.Edge("books", graph.Reverse[BookWire]("authorId")).
	Inverse("author").
	Limit(10).
	Includable()

// The fetchers the engine calls when an include pulls a node in. FetchIDs is
// the forward batch (ids → rows); FetchParents is the reverse batch (one call
// per level, rows keyed by parent id).
graph.FetchIDs(b, author, func(_ *include.Ctx, ids []string) ([]authorRow, error) { … })
graph.FetchParents(b, book, func(_ *include.Ctx, parentIDs []string, q include.EdgeQuery) (map[string]graph.ParentRows[bookRow], error) { … })

b.Root(book)

g, err := b.Compile() // *graph.CompileError lists every finding at once
```

`Compile` validates every declaration together and returns the immutable
`*graph.Graph`, which is also the engine's registry. Wiring bugs fail at
start-up, not at request time.

### 2. Request time: hydrate

```go
inc, err := include.ParseInclude("author")
if err != nil {
	return err // a malformed include string
}
ctx := &include.Ctx{Registry: g} // the compiled graph IS the registry
raw, _, err := include.HydrateByID(g.Resource("Book"), "b1", inc, nil,
	func(_ *include.Ctx, id string) (any, error) {
		bk, ok := books[id]
		if !ok {
			return nil, nil // nil doc → NOT_FOUND (404)
		}
		return bk, nil
	},
	ctx, include.DefaultOptions)
if err != nil {
	return err // *include.Error: Code / Path / Status for the HTTP layer
}
```

```json
{"id":"b1","title":"The Hobbit","author":{"id":"a1","name":"J. R. R. Tolkien"}}
```

The facades are `HydrateByID`, `HydrateByQuery` (a root list) and
`HydrateEntity` (a document you already have). All three resolve the plan
**before** calling any fetch closure, so a bad include string costs no database
round-trip.

### 3. Build time: components from the same declaration

```go
c := apidoc.NewComponents()      // the one shared component set
refl := &reflector.Reflector{}   // the canonical reflector (its own module)

// Reachable walks the includable edges out of Book, so one root reaches Author.
frags, err := apidoc.EmitComponents(refl, g.Reachable(g.Resource("Book")))
if err != nil {
	return err
}
for name, s := range frags {
	c.Add(name, s) // duplicate names PANIC: two writers for one fact is a bug
}
if err := c.Verify(); err != nil { // every $ref must resolve
	return err
}

bookComponent, _ := c.Get("Book")
pretty, err := bookComponent.IR().MarshalJSON() // preserves property/keyword order
if err != nil {
	return err
}
fmt.Println(string(pretty))
```

```json
{"type":"object","properties":{"id":{"type":"string"},"title":{"type":"string"},"author":{"anyOf":[{"$ref":"#/components/schemas/Author"},{"type":"null","enum":[null]}]}},"required":["id","title"]}
```

`apidoc.IncludePaths(res, include.DefaultLimits)` enumerates every include path
a client may legally ask for; `apidoc.SchemaFor(refl, res, tree, limits)` returns the
response schema for one *specific* include tree, where the requested edges are
`required`.

## Edge kinds

Five kinds, each with the options `Compile` accepts on it. Anything outside the
matrix (a `Limit` on a to-one, `ForeignKeys` on a reverse edge, `Bare` + `Limit`
together) is a compile finding, not a runtime surprise.

| Kind | How it is fetched | Response shape |
| --- | --- | --- |
| `graph.ToOne[TargetWire]()` | the parent's scalar FK (`.ForeignKey`), batched through the target's `FetchIDs` | the object, or `null` — a bare, non-null `$ref` under `Required()` |
| `graph.ToMany[TargetWire]()` | the parent's FK **array** (`.ForeignKeys`), batched through `FetchIDs` | `{items, hasMore}` (flat array under `Bare()`) |
| `graph.Reverse[TargetWire]("backref")` | the child's back-FK, one `FetchParents` call per level | `{items, hasMore}` (flat array under `Bare()`) |
| `graph.InArray[TargetWire](arrayPath, subField)` | `.ForeignKeys` harvests one id **per element** of the parent's `arrayPath`, in array order; loaded through `FetchIDs` | each element of `arrayPath` gains `subField` |
| `graph.Computed(schema)` | not fetched — application code produces the value | whatever `schema` documents |

When the target's wire type is a run-time value rather than a type parameter (an adapter building the graph from an external description), `graph.ToOneWire`, `ToManyWire`, `ReverseWire` and `InArrayWire` take a `reflect.Type` and build the same `EdgeKind`; the generic constructors are wrappers over them. See [docs/graph.md](docs/graph.md#kinds).

```go
// Columns come from the TARGET wire struct's `col:"sql_name[,sort][,filter]"`
// tags — `sort` makes the field a legal sort key (so graph.Sort below has
// something to name), `filter` a legal filter column; the legacy
// `sortCol:"x"` is `col:"x,sort"`:
//
//	type BookWire struct {
//		CreatedAt time.Time `json:"createdAt" col:"created_at,sort,filter"`
//	}

book.Edge("author", graph.ToOne[AuthorWire]()).
	ForeignKey(func(r bookRow) string { return r.AuthorID }). // "" → null
	Required().                                               // DOC-only: bare $ref, in `required`
	Includable()
book.Edge("tags", graph.ToMany[TagWire]()).
	ForeignKeys(func(r bookRow) []string { return r.TagIDs }).
	Bare(). // flat array, no envelope, fetch-all (q.Limit == 0)
	Includable()
author.Edge("books", graph.Reverse[BookWire]("authorId")).
	Limit(10).
	Sort("-createdAt").
	Args(graph.Arg("page", validatePage)).
	Guard(func(c *include.Ctx, r authorRow) bool { return r.Public }).
	Includable()
book.Edge("lineItems", graph.InArray[ProductWire]("items", "product")).
	ForeignKeys(func(r bookRow) []string { return r.ItemProductIDs }). // positional, 1:1 with "items"
	Includable()
book.Edge("participants", graph.Computed(schema)).Includable()
```

- **`graph.Bare()`** (reverse / to-many only) drops the `{items, hasMore}`
  envelope for a flat array *and* fetches everything: it compiles to `Limit 0`,
  which is exactly the "limit 0 → fetch all, never report `HasMore`" branch of
  the fetcher contract below. Safe only for bounded relations; `Bare` and
  `Limit` together is a compile error.
- **`.Required()`** is legal on a to-one edge only: the emitter renders the
  edge as a bare `$ref` (no `null` arm) and lists the key in the component's
  `required` set. What the ENGINE does when the target is missing anyway (an
  empty or orphaned FK) is `include.MissingRequiredPolicy` — silent `null` by
  default, a failed request under `MissingRequiredError`; a dangling FK on ANY
  forward edge answers to `include.MissingForeignPolicy` the same way. Both
  have engine-wide defaults on `include.Ctx.Policies` and per-edge overrides
  via `.Policies(...)`.
  **`Required()` implies default-included:** because the engine only
  materializes edges the include tree asked for, a required key must be in the
  node's `Defaults()` — and since that is the only legal configuration,
  `Compile` constructs it, appending required keys after the explicit defaults
  in edge-declaration order. `Required()` + `Guard()` is rejected too (a guard-false parent
  would null a required key), and an `?exclude=` of a required key is never
  honoured (silently under `ExcludeRequiredTolerant`, as `INVALID_INCLUDE`
  under `ExcludeRequiredStrict`).
- **`.Guard(fn)`** is a cheap, pure, no-DB visibility check on the parent
  row; `false` → the edge value is `null` and no fetch happens. Legal on every
  kind except `Computed` (and not on `Required()` edges, see above).
- **`.Sort(key)` is reverse-only** — not legal on `ToOne`, `ToMany` or
  `InArray`. **`.Args(...)`** is legal on `Reverse` and `Computed` edges
  only.
- **`Envelope`** wraps edge values. Declare it once on the builder
  (`graph.NewBuilder().Envelope(graph.EnvelopeData)`), override it per target
  node (`graph.Node[...](b, "Tag").Envelope(graph.EnvelopePlain)`) or per edge
  (`.Envelope(include.Envelope{Key: "values", Pagination: "meta"})`); the
  closest declaration wins, `Compile` resolves it into `include.Edge.Envelope`.
  `graph.EnvelopeData` is `{Key: "data", Pagination: "pagination"}`. Under it a
  to-one is `{"data": obj}` (`{"data": null}` when absent), a list is
  `{"data": [{"data": obj}, …], "pagination": {"hasNextPage": bool, "nextCursor"?: string}}`
  (`Bare()` or an empty `Pagination` drops the block), and an in-array
  `subField` holds `{"data": obj}`. List elements are wrapped too, so a node
  has one shape wherever it appears. The root envelope stays the handler's
  job. Illegal on `Computed` edges; `Pagination` without `Key`, `Key ==
  Pagination`, and names needing JSON escaping are compile findings.

```json
{
  "data": {
    "id": "b1", "title": "The Hobbit",
    "author": {"data": {"id": "a1", "name": "J. R. R. Tolkien",
      "books": {"data": [{"data": {"id": "b1", "title": "The Hobbit"}}],
                "pagination": {"hasNextPage": true, "nextCursor": "opaque"}}}},
    "tags": [{"id": "t1", "name": "fantasy"}]
  },
  "pagination": {"page": 1, "totalPages": 3, "totalDocs": 41, "hasNextPage": true, "hasPrevPage": false}
}
```
(outer `data`/`pagination` written by the handler; `Tag` declared `EnvelopePlain` + `Bare()`)
- **In-array edges** carry no `{items, hasMore}` frame and take no `EdgeQuery`: `Limit`, `Bare`
  and `Sort` are not legal on them.

## Declarative nodes and relations

The chained builder has a struct-literal twin, so a node can be declared next
to its wire type — one file (or one domain package) per node — and the links
between nodes can be declared once, in both directions, wherever the handles
meet. Both are sugar over the chain: `Compile` sees the same declarations.

```go
// domain/author/author.go — knows nothing about books
var Node = graph.Spec[Row, Wire]{
	Name:       "Author",
	Wire:       func(r Row, _ *include.Ctx) Wire { return Wire{ID: r.ID, Name: r.Name} },
	PrimaryKey: func(r Row) string { return r.ID },
	FetchIDs:   fetchByIDs,
}

// api/graph.go — the one package that imports every domain
b := graph.NewBuilder()
bk := graph.Add(b, book.Node)   // the same *NodeHandle graph.Node returns
au := graph.Add(b, author.Node)

graph.OneToMany(au, bk, "books", "author").                   // targets inferred from the handles
	ForeignKey("authorId", func(r book.Row) string { return r.AuthorID }). // name + reader, typed by book.Row
	Includable().                                              // both directions
	Limit(10).                                                 // the many side
	FetchParents(book.FetchByAuthor)                           // bound next to the link it serves

b.Root(bk)
g, err := b.Compile()
```

`Spec.Edges` (a `[]graph.EdgeSpec[Row]`) lets a node declare its own edges in
the same literal when the whole graph lives in one package; `graph.ManyToMany`
is the id-list counterpart of `OneToMany`. Domain packages never import each
other, so cyclic graphs split across packages need no tricks. See
[`examples/declarative`](examples/declarative) (`node_spec.go` for `Spec`,
`graph_to_many.go` for the relations), [`examples/modular`](examples/modular)
for the per-package split, and [docs/graph.md](docs/graph.md).

## huma integration

`adapters/huma` is a separate module and the only huma-facing package. It is
imported under an alias, since it shares the upstream package name.

```go
import (
	"net/http"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	wfhuma "github.com/qrotux/wireleaf/adapters/huma"
	"github.com/qrotux/wireleaf/include"
)

// New emits the graph's components and builds huma's config over them — the
// document's schema registry IS the bridge, so huma reflects request and
// response bodies through wireleaf's reflector into the same set.
a := wfhuma.New(g, include.DefaultOptions, "Books", "1.0.0")
api := humago.New(mux, a.Config())
a.Attach(api)                              // fills include.Request (Ctx.Header)
book := wfhuma.Bind[BookWire](a, "Book")   // node → wire type → Node[W] component

wfhuma.Register(a, humav2.Operation{
	OperationID: "get-book", Method: http.MethodGet, Path: "/books/{id}",
}, func(ctx context.Context, in *getBookInput) (*getBookOutput, error) {
	b, err := book.Get(ctx, in.ID, in.Include) // hydrated Node[BookWire]
	if err != nil {
		return nil, err
	}
	return &getBookOutput{Body: BookEnvelope{Data: b}}, nil
}, book.Include(), a.Errors(errBookNotFound)) // ?include= + x-include-paths + 404

wfhuma.Register(a, humav2.Operation{
	OperationID: "list-books", Method: http.MethodGet, Path: "/books",
}, func(ctx context.Context, in *listBooksInput) (*listBooksOutput, error) {
	page, err := book.List(ctx, in.ListQuery, listBooks(in.Q))
	if err != nil {
		return nil, err
	}
	return &listBooksOutput{Body: BookPageEnvelope{Data: page.Data, Pagination: page.Offset}}, nil
}, book.Inputs()) // ?sort/?page/?limit/?where from the node's graph.Inputs
```

`wfhuma.WithConfig(wfhuma.WithReflector(r))` hands one reflector, for example with a custom `NullabilityPolicy`, to the graph emission and to every body schema. `wfhuma.WithConfig(wfhuma.WithErrorType(reflect.TypeFor[AppError]()))` names the application's error type `Error`, and `Errors(...)` documents whatever `huma.NewError` returns (huma's `ErrorModel` as `application/problem+json` on stock huma).

A service without a graph can use the doc layer alone: `NewConfig` with `WithReflector` and `WithErrorType`, `Op` and huma's own `Register`. huma applies parameter tags unchecked there; `wfhuma.BridgeOf(api.OpenAPI()).CheckParams(reflect.TypeFor[In]())` before the register call, or in a test loop over the input types, returns the reflector's refusal as an error; the loop checks against the final component set, where a parameter type a later operation binds is checked as its `$ref`. The setup order and a code sketch are in [docs/adapters-huma.md](docs/adapters-huma.md#without-a-graph).

`listBooksInput` embeds `wfhuma.ListQuery`; `book.Inputs()` documents the list
parameters from the node's declaration and `book.List` enforces the same one,
so the document and the 400s cannot drift. Field documentation uses huma's
`doc:"…"` tag on wire types, input structs and bodies alike — the reflector
reads it as the equivalent of `description:"…"`, so one dialect annotates the
whole surface.

`NewConfig` builds huma's config directly rather than from `DefaultConfig`: the
`SchemaLinkTransformer` (which injects a `$schema` field into every body) and
the `/schemas` route it points at are deliberately absent, because the emitted
document is the contract a client is generated from. It installs the library
components (`Error`, the pagination blocks), a filing hook that makes
`Errors(...)` document the type `huma.NewError` returns, and one that
documents query, path, header and cookie parameters without null.

`Op` takes its base operation **by value** and detaches `Responses` and
`Parameters`, so a shared base template cannot leak one route's errors into the
next. Other pieces: `wfhuma.RegisterNode[W]` for a `Node[W]` body wrapper,
`BuildInto` to merge a component set into a live `humav2.OpenAPI`,
`ApplyRequestBodyDoc` / `ApplyResponseHeaders` for post-registration fixes.

`wfhuma.WithPolicies(include.Policies)` is a `New` option and the only way to
give the engine an `include.Policies` from the bridge — without it every `Bound`
passes the zero value, leaving `MissingRequired`, `MissingForeign`,
`FetcherContract`, `FetchConcurrency` and `MaxConcurrentEdgeFetches` at their
defaults. `wfhuma.WithSequentialFetches(ctx)` is the per-request off switch: it
returns a context under which that one request loads every edge sequentially and
**nothing else changes**, which is what a handler running inside a `*sql.Tx`
needs.

## Module layout

| Module | Path | Depends on | What it holds |
| --- | --- | --- | --- |
| core | `.` | **nothing** | `include` (the engine) and `include/filters` (the two shipped filter syntaxes), `graph` (the typed builder, `Compile`), `loader` (the request-scoped batch loader), `apidoc` (the doc core and IR), `jsonsplice`, plus the `graph/loadertest` and `apidoc/reflectortest` harnesses. |
| jsonshape | `jsonshape` | **nothing** (standard library) | `jsonshape.Fields`, `jsonshape.CodecOf` (with `Writer`) and `jsonshape.V2`: the struct fields `encoding/json` writes and reads, where a type declares its `encoding/json` codec methods, which write method it calls at a position, and whether the linked `encoding/json` also calls the `encoding/json/v2` ones. |
| reflector | `reflector` | `jsonshape` | `*reflector.Reflector` — the canonical `apidoc.Reflector`: Go struct → wireleaf IR, with the nullability policy, naming, and constraint mapping the whole stack agrees on; `reflector.ComponentName`, the component name a type is emitted under (a generic instantiation's name sanitised, `Page[pkg.Leaf]` as `PageLeaf`, `Page[*pkg.Leaf]` as `PagePtrLeaf`, `Page[[]pkg.Leaf]` as `PageListLeaf`); a name outside the OpenAPI key alphabet (`type Ünit`) is a reflection error wrapping `apidoc.ErrInvalidComponentName`, fixed through an `overrides` entry. |
| compat | `reflector/compat` | `jsonschema-go`, `santhosh-tekuri/jsonschema/v6`, the library types of the reflector's built-in table (pgx v5, `google/uuid`, `gofrs/uuid`, `shopspring/decimal`, gorm, gorm `datatypes`, guregu `null`), `reflector` (tests only) | Test-only and untagged; no module requires it. It holds the tests that need swaggest's own types or a library type, so that it is the only module that requires `jsonschema-go` or those libraries; among them, the oracle tests of every built-in substitute row. |
| crosscheck | `apidoc/crosscheck` | `santhosh-tekuri/jsonschema/v6`, `reflector` (tests only) | Test-only: compiles an emitted component set with a real draft-2020-12 validator and validates instances against it. |
| huma adapter | `adapters/huma` | huma, reflector, jsonshape | The `API` facade (`New`, `Attach`, `Bind` → `Bound[W]` with `Get`/`Hydrate`/`List`/`ListQuery`/`Page[W]`, `Register`), `NewConfig` / `WithRegistry` / `WithReflector` / `WithErrorType`, the `Registry` bridge (`CheckParams` for operations registered with huma directly), `Op` and its decorators, the envelope and `Node[W]` types, `BuildInto`. |
| examples | `examples` | core, reflector, huma adapter | `basic`, `policies`, `costlimit`, `filter`, `huma`, `declarative`, `modular` — runnable programs, `basic` is the quick-start. |

An application on another documentation stack implements `apidoc.Reflector`
itself and imports neither `reflector` nor `adapters/huma`.

Per-package reference documentation — contracts, signatures, and gotchas beyond
this overview — lives in [`docs/`](docs/README.md).

### jsonshape

`jsonshape` answers how `encoding/json` writes and reads a type, from the
linked implementation's own behaviour. `Fields(t)` returns the struct fields it
writes and reads, in write order, with each field's JSON key, index path,
declared type and options, after `encoding/json`'s embedding and dominance
rules; on the v2-backed implementation that includes the `embed` option, which
promotes a struct's fields or marks a map or `json.RawMessage` written in place
with `Embed`.
`CodecOf(t)` returns, for each of seven codec methods, whether `T`, only `*T`,
or neither declares it; `Writer(addressable)` names the write method
(`JSONWriter`, `TextWriter` or `NoWriter`) the linked `encoding/json` calls at
a position. `V2()` says whether the linked `encoding/json` is backed by
`encoding/json/v2`. Go 1.27's default `encoding/json` is backed by it.
Go 1.26's default is not, and neither is any toolchain under
`GOEXPERIMENT=nojsonv2`. See [docs/jsonshape.md](docs/jsonshape.md).

## Key contracts

**Fetchers.** Two names, one fetcher: `graph.FetchParents` (and `FetchIDs`) is
the *binder* you call on the builder, while `graph.FetchByParents[Row]` — erased
to `include.FetchByParents` inside the engine — is the *contract type* of the
closure you hand it. A reverse fetcher can also be bound to one edge instead
of the whole target node (`graph.FetchEdge`, or a relation's `FetchParents`);
the engine prefers the edge's fetcher and falls back to the node's. The rules
below are the closure's.

`FetchByParents` is the *probe* contract: given `q.Limit == n`,
select `n+1` rows, return at most `n`, and set `HasMore` iff the extra row
existed — so a parent with `T` rows returns exactly `min(n, T)` rows and
`HasMore == (T > n)`. `q.Limit == 0` is a **bare** edge: fetch everything and
never report `HasMore`. Return only the parent keys you were asked for; a
parent with no children is an absent key or empty rows, never an error. Be safe
for concurrent use. `graph.PerParent` adapts a one-parent-at-a-time closure to
the batch signature.

With parallel loading enabled (see [Policies](#policies)), the engine runs
sibling fetchers concurrently. Other processing remains sequential: `Guard`,
`ForeignKey`, `ForeignKeys`, `IDOf`, `Enrich`, `Serialize`/`Wire`,
`Ctx.Marshal`, `jsonsplice` and the JSON assembly all stay on the level's own
goroutine, whatever the policy says.

**`loader.Loader[K, V]`** is the request-scoped batch loader for side data that
is not part of the graph (permissions, counters, flags). Two phases: `Warm`
fetches — batching every still-unknown key into one call and single-flighting
concurrent warms — and `Get` reads, never fetching. Cached values live on the
`*include.Ctx` of one request and die with it.

Build one with **`loader.New`** — a hand-assembled `Loader{}` has a nil
fetch and every `Warm` fails loudly rather than negative-caching every key. The
loader is a package-level value; it holds no data of its own.

```go
var perms = loader.New(func(c *include.Ctx, ids []string) (map[string]Perm, error) { … })

// in a MapFn / EnrichFn:
if err := perms.Warm(c, ids...); err != nil { … }
p, ok := perms.Get(c, id)
```

**Computed edges** (`graph.Computed(schema)`) have no target node: the value is
produced by application code and documented by the schema you hand the edge.
`jsonsplice` is the sanctioned tool for writing that value into the
materialized document — an order-preserving, string-aware byte splice over a
JSON object's top-level members, so key spellings, escapes and number
formatting survive untouched.

**List inputs** are enforced by `include.ResolveInputs`, never by the
framework's parameter schema. A node's `graph.Inputs` declaration compiles into
one `include.Inputs` value; `apidoc.InputParams` renders it as documentation
and `ResolveInputs` judges the request against the same value, so an
`?sort=`/`?limit=`/`?page=`/`?where=` the document does not describe is a
`400`, whatever the adapter's own query binding accepted.

**Nullability.** One policy, `apidoc.DefaultNullability`, decides each wire
field's `required` and null for the graph compiler and the reflector alike,
following what `encoding/json` writes: a pointer or an interface without an
omit option is required and nullable (`VerdictNull`), and so is a slice or
map (`[]byte` included) without an omit option and without a codec method of
its own, since a nil one is written as `null`. `omitzero`, or `omitempty` on
a kind `encoding/json` can find empty (bool, numbers, string, pointer, interface,
slice, map, an array of length 0), makes a field optional and never null
(`VerdictOptional`), except on an interface, whose typed nil is neither empty
nor zero and is written as `null`, and on a pointer to a pointer, interface,
slice or map (`**T`, `*any`, `*[]T`, `*map[K]V`, `*json.RawMessage`), whose
nil pointer is omitted and nil element written as `null`: such a field is
optional and nullable (`VerdictOptionalNull`); a slice or map with
`MarshalText` and neither `MarshalJSON` nor `MarshalJSONTo` is written as
text, never `null`, and stays `VerdictOptional`. `omitempty` on a struct
(`time.Time` included) or an array of positive length omits nothing, so such
a field follows the rules without an omit option. Any other field is required
and never null (`VerdictPlain`).
A field promoted through an embedded pointer (`struct{ *Base; A int }`) is
omitted with the rest of a nil one, so its verdict, a custom policy's
included, turns optional: `VerdictPlain` becomes `VerdictOptional` and
`VerdictNull` becomes `VerdictOptionalNull`.
`reflector.Reflector.Nullability` swaps in a custom policy; a `required` or
`nullable` struct tag is an error.
See [`docs/reflector.md`](docs/reflector.md#nullability).

**Substitutes.** A type that writes its own JSON is reflected from its Go
fields unless something says what it writes. `reflector.Reflector.Substitutes`
maps such a type to a `reflector.Substitute`: `As`, the Go type whose schema
is the wire form, and `Null`, set when the type writes `null` by itself. Every
field, element, map value and arm of the type is then described as `As`
rather than from the type's own fields, and `Null` lifts the policy's verdict
to nullable while leaving required-ness alone. A built-in table already
describes common library types (pgx v5's `pgtype`, the `NullUUID` types,
`decimal.Decimal`, `decimal.NullDecimal`, gorm's `DeletedAt` and `datatypes`,
guregu's `null`); an entry wins over its row, and a type's own `JSONSchema`
wins over the table.
`Reflector.SubstituteOf` reports the substitute in effect for a type, and the
huma bridge follows it. See
[`docs/reflector.md` → Substitutes](docs/reflector.md#substitutes) for the
rules, the table with the library versions it is tested against, and its
known edges.

**Harnesses.** `graph/loadertest` turns the fetcher contract above into
subtests you add to your own suite (`RunFetchByParents`, `RunFetchIDs`; run
them with `-race`). `apidoc/reflectortest` does the same for a custom
`apidoc.Reflector` (`reflectortest.Run(t, r)`). `apidoc/crosscheck` compiles
your components with an independent validator so the document is checked
against a real implementation, not against wireleaf's own reading of the spec.

## Wire contract without a graph

The graph is optional. An application whose wire types are plain Go structs
(events on a stream, messages on a queue) gets the same typed components from
the reflector alone: `ReflectComponents` renders the structs, a `Components`
set holds them next to hand-declared schemas, refuses a component name or
`$ref` target outside the OpenAPI key pattern `^[a-zA-Z0-9._-]+$`
(`apidoc.ErrInvalidComponentName`), checks every `$ref` (`Verify`), and `Merge`
writes them into a document's `components/schemas`. `Verify` and the reflector
read a `$ref` only at schema positions; the values of `x-` extensions, `const`,
`default`, `enum` and `examples` are data, and a `$ref` inside them is kept as
written.
Four tools cover what plain reflection cannot say:

- **`apidoc.StringEnum(values...)`** declares a string enum from typed Go
  constants (`type MessageState string`), in declaration order, so the
  constants stay the one source of the values. Register it under a name and
  point fields at it.
- **The `component:"Name"` struct tag** (reflector) replaces a field's plain
  value with a `$ref` to a named component — the element of a slice, the value
  of a map. Annotations (`doc`, `title`, …) stay on the `$ref`; nullability and
  `required` stay the policy's verdict, and an element admits null where
  `encoding/json` may write one (a pointer, an interface, or a slice or map
  without a codec method of its own); a
  constraint tag next to it is an error. See
  [`docs/reflector.md`](docs/reflector.md).
- **`apidoc.FieldUnionOf[T](discriminator, arms...)`** documents a sum type
  that ONE struct carries: a string discriminator, common properties, and one
  property per variant. `Schema` composes one object per arm into a `oneOf`,
  each pinning the discriminator with `const` and requiring its own property.
  See [`docs/apidoc.md` → Field unions](docs/apidoc.md#field-unions).
- **The marshaler check** makes reflection fail on every reachable type whose
  schema may not match the bytes it writes or reads: a visible `MarshalJSON`
  (or `MarshalJSONTo` on Go 1.27's default) over a schema from its Go fields,
  a pointer-receiver codec whose bytes depend on whether it is marshalled
  through a pointer, and a type written as its kind or fields but read only
  from a JSON string by its `UnmarshalText`. It
  always runs, in the huma bridge's default reflector too;
  `Reflector.Marshalers` acknowledges the types whose bytes you have described
  with a delta. See
  [`docs/reflector.md` → Marshaler check](docs/reflector.md#marshaler-check).

```go
type MessageState string

const (
	StateQueued MessageState = "queued"
	StateSent   MessageState = "sent"
)

type Item struct {
	ID    string       `json:"id"`
	State MessageState `json:"state" component:"MessageState"`
}
type Comment struct {
	Body string `json:"body"`
}
type Event struct {
	Type    string   `json:"type"`
	Item    *Item    `json:"item,omitempty"`
	Comment *Comment `json:"comment,omitempty"`
}
type Batch struct {
	Events []Event `json:"events"`
}

refl := &reflector.Reflector{}
c := apidoc.NewComponents()
c.Add("MessageState", apidoc.StringEnum(StateQueued, StateSent))

ev, err := apidoc.FieldUnionOf[Event]("type",
	apidoc.Arm("item", "item"),
	apidoc.Arm("artifact_comment", "comment"),
).Schema(refl, c) // registers Item and Comment into c
if err != nil {
	return err
}
c.Add("Event", ev)
c.RegisterType(reflect.TypeFor[Event](), "Event") // a reference to Event reaches the union

out, err := refl.ReflectComponents([]reflect.Type{reflect.TypeFor[Batch]()}, c.TypeNames())
if err != nil {
	return err
}
for _, name := range slices.Sorted(maps.Keys(out)) {
	if _, bound := c.TypeOf(name); bound {
		continue // c already owns this name: the union, not the flat struct
	}
	if err := c.RegisterReflected(name, out[name], nil); err != nil {
		return err
	}
}
if err := c.Verify(); err != nil {
	return err
}
schemas := map[string]any{}
if err := c.Merge(schemas); err != nil {
	return err
}
```

`Batch.events` comes out as an array of `$ref` to `Event`, the `oneOf`. Without
the `RegisterType` line the loop would try to register the flat `Event` struct
under the union's name and fail with `component "Event" re-registered with a
different schema`.

## Policies

Everything policy-shaped is an explicit option, and the zero value is the
strict, safe choice.

**`Ctx.Marshal`** — how a wire value becomes bytes. `nil` means
`include.MarshalNoEscape`: `JSON.stringify`-parity bytes with raw `&`, `<`,
`>`. Set `Ctx.Marshal = include.MarshalStd` to opt back into `encoding/json`'s
HTML escaping.

**`Options.SortPolicy`** — an unknown client `:sort()` key on an edge whose
target wire struct declares sortable columns (`Compile` derives the whitelist
from the `sort` option of `col` struct tags, or the legacy `sortCol` tag (an
empty `sortCol:""` is now a compile finding, and a comma inside its value is a
finding too — the legacy tag grants `sort` and nothing else; see
[`docs/graph.md`](docs/graph.md)) — tag presence *is*
membership, deny-by-default):
`SortStrict` (default) fails the plan with `INVALID_INCLUDE`; `SortFallback`
falls back to the edge's own `graph.Sort(key)` default. The client string never
reaches SQL: it is only ever a lookup key for the tag-declared SQL-side value.
An edge whose target declares **no** sortable columns (`SortCols == nil`)
declares no sort at all, so there `:sort()` is an *undeclared argument* judged
by `ArgPolicy`, not by `SortPolicy`.

**`Options.ArgPolicy`** — a client `:name(...)` argument the edge never declared
(via `graph.Args`/`graph.Arg`, beyond the built-in `limit`): `ArgsStrict`
(default) fails the plan; `ArgsTolerant` passes it through to `PlanNode.Args`.
An `EdgeArg` may carry `Validate func(raw any) error`; a rejection is
`INVALID_INCLUDE` at `path:arg`.

The built-in `limit` is parsed and validated like any declared argument and
lands in `PlanNode.Args` for the application to read — the engine itself never
applies it. The per-edge top-N the engine passes to a fetcher is the edge's own
`graph.Limit(n)`, which a client cannot change. The default of 20 is stamped
only on to-many edges that carry the `{items, hasMore}` frame (`Reverse`,
`ToMany`, non-bare); bare and in-array
edges compile to `Limit 0`.

**`Policies.FetchConcurrency`** controls whether sibling edges load sequentially
or in parallel. To enable parallel loading for a request, set its policies:

```go
ctx.Policies.FetchConcurrency = include.FetchConcurrencyParallel
// Optional: at most 4 edge fetches at once (default: 8).
ctx.Policies.MaxConcurrentEdgeFetches = 4
```

For example, `Book.author`, `Book.reviews` and `Book.publisher` can load together.
Only fetchers run concurrently; the engine waits for all of them before
processing their results. See [Parallel edge loading](docs/include.md#parallel-edge-loading)
for ordering, errors, panics and cancellation.

The request setting combines with the **parent node's** policy. Set the node
policy through `graph.Builder.FetchConcurrency` (the graph default) or
`NodeHandle.FetchConcurrency` (one node). `Book`'s policy controls its direct
edges; `Author`'s policy controls the edges inside `Author`.

- `Sequential` at either level disables parallel loading.
- Otherwise, `Parallel` at either level enables it.
- If both are `Inherit` (the zero value), loading stays sequential.

| | request `Inherit` | request `Sequential` | request `Parallel` |
| --- | --- | --- | --- |
| node `Inherit` | sequential | sequential | **parallel** |
| node `Sequential` | sequential | sequential | sequential |
| node `Parallel` | **parallel** | sequential | **parallel** |

A zero `Policies` leaves node settings in effect, including `Parallel`.
To force sequential loading for the entire request, set
`Policies.FetchConcurrency = include.FetchConcurrencySequential`.
Custom resources can declare a policy through `include.FetchConcurrencySource`;
resources without that interface use `Inherit`. Unrecognized policy values also
use `Inherit`.

**`Policies.MaxConcurrentEdgeFetches`** limits simultaneous edge fetches within
one hydration call:

- `0` uses the default limit of `8`.
- `1` or a negative value forces sequential loading.
- `2` or greater sets the limit; parallel loading still requires the policy above.

The limit counts child-edge `FetchByIDs` and `FetchByParents` calls. It does not
limit the root fetch or database calls made by `Enrich`, `loader.Loader.Warm`
or `Wire`. Actual concurrency also depends on how many edges the level loads.
The limit applies separately to each hydration call, not to the application's
shared connection pool. See [Boundaries](#boundaries) for pool sizing and
requirements for fetchers.

**`Options.Limits`** — nested loading is bounded at four levels; the full
guide is [`docs/include.md` → Limits](docs/include.md#limits-bounding-nested-loading).

1. **Per edge, at declaration.** `Limit(n)` is the per-parent ceiling of an
   enveloped to-many edge (default 20) and the value a client `:limit()` is
   clamped to. `Bare()` fetches all rows (no ceiling); such an edge carries
   `EstimatedRows(n)` for the cost model (default 100), and `Compile` requires
   it when the edge sits on a node reached through a to-many edge.
2. **Per request, `Options.Limits`.** `DefaultLimits` is `MaxDepth: 4,
   MaxNodes: 50, MaxCost: 5000, MaxRows: 50000`; zero `MaxCost`/`MaxRows`
   mean the defaults. `MaxDepth`/`MaxNodes` count client edges. `MaxCost`
   caps a static row estimate for one root document — per-edge limits
   multiplied down every path and summed over all nodes, defaults included
   (`author,reviews.author` costs 41; `kids.kids.kids` costs 8 421 and is
   refused). `MaxRows` caps the rows actually materialized by one hydrate
   call, checked per level and up front in `HydrateByQuery` as
   `Cost × page size`.
3. **Per request, from the client.** `?include=reviews:limit(5)` lowers a
   limit; it is clamped to the edge ceiling and can never raise it.
4. **Read back.** `plan.Cost` is the estimate and `ctx.Rows()` the actual
   count — the two inputs for a cost-based rate limiter in the application;
   [`examples/costlimit/main.go`](examples/costlimit/main.go) is a reference
   reserve-then-settle bucket built on them.

Not bounded by the library: the root page size (`QueryArgs.Limit`), and the
rows a `Bare()` fetcher really returns beyond its `EstimatedRows`.

`include.DefaultOptions` is `{Limits: DefaultLimits}`: strict sort, strict args.

## Filters

The core carries a filter **model** and the two spellings that parse into it;
generating the SQL stays the application's job. A wire field with
`col:"…,filter"` is a filterable column, an edge with `.Filterable()` may be
traversed — to-one as a join, reverse / to-many with a quantifier per hop
(`any`, `all`, `none`) that the adapter renders as `EXISTS` / `NOT EXISTS`
(deny-by-default, independent of `Includable()`, never with `Guard()`).

`filters.ParseJSON` reads a JSON `where` node and `filters.ParseQuery` the
`?where[field][op]=` bracket query string — the `include/filters` subpackage,
where syntax lives apart from judgement; both produce an `include.Filter` tree
over client-side names. `include.ResolveFilter` then checks that tree against
the compiled graph and returns SQL-side names only — so the parsers never
decide what is filterable, and a hand-written parser can still feed
`ResolveFilter` the same tree. `include.FilterOpsFor` reports the operators
legal for a column type, which is what `apidoc`'s `FilterSyntax` documentation
is generated from.

Rendering the resolved tree as SQL (joins, `EXISTS`) is the application
adapter's job; the resolved filter reaches its root fetcher through
`include.QueryArgs.Where`.
[`examples/filter/main.go`](examples/filter/main.go) is the reference for the
piece an application owns — a SQL renderer over `ResolveFilter`, fed by
`filters.ParseJSON` — and [`examples/costlimit`](examples/costlimit/main.go)
shows `include.FilterSubqueries` in a cost bucket.
See [`docs/include.md` → Filters](docs/include.md#filters).

## Errors

Planning failures are `*include.Error{Code, Path, Status, Reason}` — a
structured value the HTTP layer maps onto its own error type. `Status` defaults
to 400. `Reason` is set only where `Path` cannot say which half of the client's
spelling is wrong — today the quantifier faults of `INVALID_FILTER`, as one of
the `include.Reason*` constants — and is `""` everywhere else; `Error()` shows
it in brackets after the path.

| Code | Status | Meaning |
| --- | --- | --- |
| `INVALID_INCLUDE` | 400 | An include path is unknown, not marked `Includable`, or carries a rejected argument. `Path` points at the offending segment (`"a.b"`, or `"a.b:arg"`). |
| `INCLUDE_TOO_DEEP` | 400 | The client tree exceeds `Limits.MaxDepth` or `Limits.MaxNodes`. |
| `INCLUDE_TOO_EXPENSIVE` | 400 | The plan's static row estimate exceeds `Limits.MaxCost`. Lower `:limit()` values or drop a nested collection. |
| `INCLUDE_BUDGET_EXCEEDED` | 400 | Rows materialized (or `Cost × page size` in `HydrateByQuery`) exceed `Limits.MaxRows`. |
| `NOT_FOUND` | 404 | `HydrateByID`'s fetch closure returned a nil doc. |
| `INVALID_FILTER` | 400 | `ResolveFilter`: unknown/non-filterable edge or column, root without columns, empty group, a to-many hop without a quantifier, a quantifier on a to-one hop, an unknown quantifier, unknown operator or operator illegal for the column type (`Path` is `"a.b.field"`, the path up to the bad edge, `"a.b.field:op"`, or `"a.b:quant"`). A quantifier fault also carries `Reason`: `unknown-quantifier`, `quantifier-on-to-one`, `quantifier-required` from the resolver; `quantifier-on-unknown-path`, `quantifier-without-many-hop`, `quantifier-ambiguous`, `quantifier-twice` from the parsers' field-suffix sugar. |
| `FILTER_TOO_DEEP` | 400 | `Limits.MaxFilterDepth`, `Limits.MaxFilterMany` **or** `Limits.MaxFilterNodes` exceeded. |
| `FILTER_TOO_EXPENSIVE` | 400 | `Limits.MaxFilterSubqueries` exceeded: the filter tree's to-many hops, summed over every condition, are more correlated subqueries than allowed. Drop conditions that cross to-many edges. |

A reflection error of the form `reflector: <path>: …`, `<path>` a walk path
or a root type, is a `*reflector.PathError` with that location as `Path` and
the rest as the wrapped `Err`. `errors.As` finds one through the reflector's
own wrappers; inside the `reflector: reflecting <Root>: …` wrapper, `Path` is
the trail from that root. See
[`docs/reflector.md` → Errors](docs/reflector.md#errors).

A declared schema (`JSONSchema`, `JSONSchemaBytes`, a Preparer's result) is
read into one IR node, and every keyword it writes is carried by that node or
refused, with two exceptions: a struct's properties and `required` come from
its fields and the policy, and a key the walker wrote into a Preparer's input
that the Preparer left unchanged gives way to the kind its result picks; when
that is a `$ref` or arms, so do the walked `type`, `properties`, `required`,
`items` and `additionalProperties`, unless the input is itself a `$ref`.
The values of a type's `Enum()`/`NamedEnum()` are its declaration, not the
walked shape: beside its `JSONSchemaOneOf`/`AnyOf`/`AllOf` arms, or left by its
Preparer beside the arms or `$ref` it writes, they are refused with the method
named.
`additionalProperties` is carried on every kind, a `$ref` included. A `null`
`const` or `default` and `"items": false` on a typed node are refused, as are
an empty `enum`, which admits no value, an empty `anyOf`, `oneOf`, `allOf` or
`type` list, which JSON Schema 2020-12 does not allow, and a `type` listing
another type beside `object` or `array` on the node it picks, whose fix is
each type in an `anyOf` arm of its own. Any
other keyword the node cannot carry fails with
`keyword "<k>" is not representable on <a $ref|anyOf|oneOf|allOf|an enum|an object|an array|a scalar>; drop it`
and the fix: `, or list it in an allOf arm of its own`, for `enum`
`, or list it with a type in an allOf arm of its own`, for a `type` listing
`"null"` beside a `$ref`
`, or write anyOf [{"$ref":...},{"type":"null"}] for a nullable reference`,
and none for `properties`. See
[`docs/reflector.md` → Rejected constructs](docs/reflector.md#rejected-constructs).

## Boundaries

Known, deliberate limits — read these before porting an existing huma service.

- **Named body types only.** The bridge reflects a request/response body
  through the canonical reflector, which names a component after its Go type. A
  root **anonymous struct** body cannot be reflected into a component and
  panics at registration; give the body a named type. A named type with a
  trivial schema of its own is a component of its own as a body or a slice
  element, so another type of the same name there is a name collision.
- **Documents follow `encoding/json`.** The reflector describes what
  `encoding/json` writes at each position: a `json.Number` is a number, a
  named byte slice a base64 string, a text marshaler a string at every
  position, a requested root included, a `big.Int` an integer, a
  pointer-receiver codec as a map value, or held in one by value, is written
  from its fields, and a scalar with `MarshalJSON` whose `Enum()` values
  include one its kind does not admit is the one JSON type they share. A tag
  is judged by that JSON type: a constraint keyword of another type, or a
  `default`, `const`, `example` or `enum` value of another type, is a
  reflection error, and so is an `Enum()` value of another type or outside
  the Go kind's range. An `enum` comma list is parsed by that type, and an
  `enum` tag on a field written as a `$ref` is an error. See
  [`docs/reflector.md` → Flipped nodes](docs/reflector.md#flipped-nodes).
- **Strict casing is process-global.** `NewConfig` sets
  `huma.ValidateStrictCasing = true` once, so property names are matched
  byte-for-byte, as JSON Schema says and as the emitted document claims. huma
  ships case-*insensitive* matching, under which the runtime and the document
  disagree. The flag is a huma package variable, so this affects **every** huma
  API in the process, wireleaf-backed or not.
- **Request bodies decode case-sensitively.** wireleaf's JSON format matches
  object keys to struct fields byte-for-byte on both `encoding/json`
  implementations, as strict casing validates them, so a mis-cased key is an
  additional property: ignored with open objects, a 422 under `CloseObjects`.
  A field tagged `case:ignore` and a type with its own `UnmarshalJSON` or
  `UnmarshalText`, or `UnmarshalJSONFrom` where `encoding/json` is backed by
  `encoding/json/v2`, keep their own matching; see
  [`docs/adapters-huma.md` → Config](docs/adapters-huma.md#config-configgo).
- **`readOnly` properties stay required.** One component serves responses and
  requests, so a `readOnly` property stays in `required`, as OpenAPI 3.1.1
  permits. huma does not require it in a request, and a sent value reaches the
  handler, which ignores or rejects it.
- **A null optional property passes huma's validation.** huma skips a null
  for a property that is not required, though the document admits none there;
  `encoding/json` reads it as a no-op, so the handler sees the zero value.
- **A schema without a `type` is not validated as an object or array.** A
  declared `{"properties":…}`, `{"additionalProperties":…}` or `{"items":…}`
  with no `type` is served as declared, but huma's validator applies the object
  and array keywords (`properties`, `required`, `dependentRequired`,
  `additionalProperties`, `minProperties`/`maxProperties`, `items`,
  `minItems`/`maxItems`, `uniqueItems`) only under that `type`, so it accepts
  any value there. Declare the `type` to have huma validate it.
- **A validation keyword beside a `$ref` is not checked.** A declared
  `{"$ref":…,"maxProperties":3}`, a `ref` tag's constraints, or any other
  validation keyword beside a `$ref` is served as declared, but huma's
  validator follows the `$ref` and drops its siblings (`readOnly`/`writeOnly`
  beside a property's `$ref` aside), so a request is checked against the
  target alone. Move
  the keyword into an `allOf` arm beside the `$ref`, with the `type` it
  applies to (`{"allOf":[{"$ref":…},{"type":"object","minProperties":1}]}`),
  to have huma check it.
- **`additionalProperties` is not emitted by default.** The canonical
  reflector writes no `"additionalProperties": false` unless
  `reflector.Reflector.CloseObjects` is set, while stock huma does for structs.
  By default a body validated against wireleaf's components therefore accepts
  unknown properties where stock huma would have rejected them. `CloseObjects`
  closes every object the reflector returns, but not the shapes assembled after
  it (edge values, derived `{data}` envelopes); see
  [`docs/reflector.md` → Closed objects](docs/reflector.md#closed-objects).
  Tighten a specific object with the `apidoc` DSL otherwise.
- **Config knobs that do not reach the bridge.** huma's
  `AllowAdditionalPropertiesByDefault` and `FieldsOptionalByDefault` are applied
  by huma only to its own `mapRegistry` and are inert here;
  additional-properties and required-ness are the reflector's verdict.
  `NewConfig` does not accept them.
- **Non-struct top-level bodies** (`[]T` and friends) are generated as huma's
  own `SchemaFromType` generates them, with every slice, array and map built by
  the bridge so each element is met at its position, and with wireleaf's null: a
  slice, map or `[]byte` without a write method `encoding/json` calls there
  admits null, a fixed-length array only through a pointer, and an element
  admits null where the reflector's does (a pointer, an interface, such a slice
  or map), at the top level and at every depth, as for a struct field of the
  same type. huma's `DefaultArrayNullable` is inert for them and for a
  substitute's `As`, whose null comes from its key; a `SchemaProvider` type
  keeps huma's answer. A request parameter (query, path, header, cookie) of the
  same type admits no null at its top level: `NewConfig`'s filing hook removes
  it, because a parameter value cannot be JSON null. An integer kind there, a
  parameter included, gets the reflector's `format` and range (`int8` is
  `format: int8`, `-128`…`127`; `uint` and `uint64` are `format: uint64`,
  `minimum: 0`), not huma's `int32`/`int64`, so huma answers an out-of-range
  value with a 422 at its location, where it would otherwise wrap a parameter
  (`?q=200` reaching an `int8` as `-56`); a field tag still replaces it, and an
  unmarshal-only codec, `SchemaProvider` or `SchemaTransformer` type keeps
  huma's answer, except an unmarshal-only codec in the bodies of an operation
  `wfhuma.Register` registers (below). A fixed-length array `[N]T` has
  `minItems` and `maxItems` `N` there as in a component, and a `[N]byte` is that
  array of integers, not huma's base64 string; a scalar, byte type, slice, array
  or map with `MarshalText`, or `AppendText` on Go 1.27's default
  `encoding/json`, is a plain string there, and one with `MarshalJSON`, or
  `MarshalJSONTo` on that default, is the shape of the same type without the
  method, with the integer rule, once the reflector accepts it and panics at
  registration otherwise, and a slice, array or map written so admits null only
  behind a pointer; a slice of a byte kind whose element writes itself is an
  array of that element, whatever read methods the slice has. As in the
  reflector, a pointer-receiver method counts only where `encoding/json` can
  take the value's address (a slice element, a value behind a pointer, an array
  element where its array can), never in a top-level response body or a map
  value. The request body of an operation `wfhuma.Register` registers, which
  huma decodes into an addressable field, is addressable at every depth, map
  values included, and a scalar or byte type there is what `encoding/json`
  reads: a string through `UnmarshalText` alone, its kind without a read method,
  and with a JSON read method, which `encoding/json` calls ahead of
  `UnmarshalText`, the write rule above, so its kind when it has no write
  method, a slice, array, map or `[N]byte` included; a slice, array or map there
  admits null only where `encoding/json` writes it at that addressable position,
  by the null rule above (`map[string]int` admits null, a map or slice whose own
  write method writes a nil one does not, an array only behind a pointer), and a
  byte slice not read as text, `[]byte` included, is the base64 string, or the
  array of its elements where its element writes itself, never both (a request
  `[]byte` accepts `"AQI="` and `null`, not `[1,2]`); one type as both the
  request and the response body gets each form in its own schema, and a request
  body registered through `humav2.Register` directly is described as a response
  body is. On huma's own path in the response body of an operation
  `wfhuma.Register` registers, a type with no write method `encoding/json` calls
  there is the kind it writes, not huma's string for its `UnmarshalText`;
  through `humav2.Register` directly, whose side the bridge cannot tell, a type
  with read methods only keeps huma's string. A struct kind on huma's own path
  (a text unmarshaler such as `big.Int` or `netip.Addr`, `url.URL`) is the
  plain string of a text writer `encoding/json` calls at its position, and
  otherwise the reflector's form for a field of that type (`*big.Int` is
  `{"type":["integer","null"]}`, `url.URL` a `$ref` to its fields component),
  with the reflector's marshaler check. A parameter keeps its kind with the
  integer rule whatever its methods, because huma parses it by kind, and an
  `http.Cookie` parameter is the string huma parses it from: the bridge
  recognises one by the empty name hint huma builds its schema with, so a direct
  `Registry.Schema` call with an empty hint is treated as a parameter, as is the
  data of an `sse` event registered under the empty name, while a response
  header and a multipart form field, which huma asks for under a name hint, get
  the body rule in the document though huma handles them by kind, except a
  struct kind asked for under `wfhuma.Register` as a response header or as a
  form field huma parses from text, which keeps huma's answer; through
  `humav2.Register` directly the bridge cannot tell that ask from a body's, so
  a `*url.URL` header is documented as a `$ref` to the `URL` component:
  declare it as `url.URL` by value or as a `string` (see
  `docs/adapters-huma.md`). huma reads no array query parameter
  at request time (it answers 422 `unsupported param type`), so such a
  parameter shows only in the document. `wfhuma.Register` runs each parameter
  field's tags through the reflector's tag check and panics at registration
  with its error (`default:"300"` on an `int8`, `maxItems:"5"` on a `[3]int`).
  For an operation registered through `humav2.Register` directly,
  `wfhuma.BridgeOf(api.OpenAPI()).CheckParams(reflect.TypeFor[In]())` runs the
  same check and returns the error; without it huma applies those tags
  unchecked. huma applies tags unchecked elsewhere on its own path: a `Body`
  field's own tags, a response header and a multipart form field (see
  `docs/adapters-huma.md`).
- **A body that holds itself through containers alone panics, except where the
  reflector describes it.** A slice, array, map or pointer type whose elements
  reach the same type again with no struct between (`type L []L`, `type S []*S`)
  panics at registration; wrap the recursive part in a named struct type
  (`type T struct{ Items []T }`) or use a named struct as the recursive element.
  In a request body, and in any body registered through `humav2.Register`, it
  panics as the body or as any exported field of a struct the body reaches,
  `json:"-"` included, because huma's own walk of a request's input type never
  ends on it. With the bridge registry, `wfhuma.Register` applies this rule to
  the whole input type before calling huma, so a field that is neither the body
  nor a parameter (`struct{ X L; Body int }`) panics too, naming the field;
  through `humav2.Register` directly huma hangs on such a field before it asks
  the bridge anything, so that path cannot be protected. A self-holding output
  field other than `Body` and `Status`, which huma's search for response headers
  never leaves, is refused, and left unprotected through `humav2.Register`, the
  same way. In the response body of an operation `wfhuma.Register` registers, a
  named slice, array or map on such a cycle is described by the component the
  reflector defines for it, whose `$ref` ends the recursion, and struct fields
  are left to the reflector, which describes them with a component that refers
  to itself. It panics there only where nothing describes it: a pointer cycle
  (`type P *P`), a container whose write method needs a pointer met by value, a
  `SchemaTransformer`, a component name under which the set holds another
  schema, bound to another type or not (also where a struct field reaches it),
  or a `SchemaProvider` asking for it with an empty name hint (see
  `docs/adapters-huma.md`).
- **A `[]byte` response body is written raw.** huma writes a response `Body`
  of type `[]byte` exactly as its bytes, with no JSON encoding and no
  `Content-Type` of its own, while the document describes the base64 JSON
  string `encoding/json` would write. A named byte slice type is encoded as
  that string; see `docs/adapters-huma.md`.
- **A response struct held by value whose write method needs a pointer panics.**
  huma marshals a copy of the response body, so `encoding/json` never calls a
  pointer-receiver write method on a `Body T`, a map value or an element of an
  array held by value. `wfhuma.Register` panics on a struct `T` written another
  way there (only `(*T).MarshalText`: its fields, not its text), acknowledged or
  not; declare `Body *T`, hold map values as `*T` or array elements as `*T` (a
  map of a `T` with a pointer text write method may instead be held by a named
  struct type as the body), with `T` acknowledged in `Reflector.Marshalers`, or
  give the method a value receiver. The check follows pointers and slices, whose
  elements are addressable, so `Body []T` is not refused while
  `Body []map[string]T` is, and it stops at a map, a slice or an array with its
  own write method that `encoding/json` calls there. It reads `T`'s own methods
  only, so a by-value field of `T` with a pointer write method (`T{F PT}`) is
  still described in its addressable form while `encoding/json` writes its
  fields; hold the field as `F *PT` or declare `Body *T`. So is a map value of
  any struct the body reaches whose type has an acknowledged pointer JSON write
  method (`struct{ M map[string]PJ }`); hold it as `map[K]*PJ`. A value
  receiver on the method fixes either. The reflector cannot tell the
  bridge which fields these are (it describes an acknowledged JSON writer by
  one schema at every reach). A request body, which huma decodes into an
  addressable field, is not checked, nor is a substituted `T`, which is
  documented as its `As` where `encoding/json` writes its fields instead, and
  `humav2.Register` directly does not check.
- **An unnamed map body documents its values by their component.** A body of an
  unnamed map type (`map[string]T`) whose value type `T` holds by value a value
  with a pointer-receiver write method documents its values as `$ref T`, the
  form `T` has where it is addressable, while `encoding/json` writes that value
  from its fields. Use `map[K]*T`, or, for a text write method, name the body
  type, a struct holding the map, whose map value is described as
  `encoding/json` writes it (a JSON write method keeps its shared component
  there); see [`docs/adapters-huma.md` → The Registry
  bridge](docs/adapters-huma.md#the-registry-bridge-registrygo).
- **Components not bound to a struct type are served opaque — and unvalidated.**
  A component whose Go wire type is unknown or is not a struct (a map alias, a
  hand-assembled fragment, some `RegisterType` bindings) is handed to huma as
  one opaque `Extensions` fragment with no `type`, because huma's response
  machinery would otherwise panic building a wrapper struct from it. The
  *document* is byte-identical either way, but huma performs **no request-body
  validation** against such a component — silently. Bind a struct type if you
  need the body validated.
- **A `StringEnum` behind a `component` tag is not validated by huma.** The
  enum component has no struct type, so it falls under "Components not bound
  to a struct type are served opaque — and unvalidated": the served document
  carries the enum, but huma's runtime validation does not enforce it.
- **The tag dialect's `ref` tag passes through.** `ref:"X"` (and `items.ref`,
  `additionalProperties.ref`) still yields a `$ref`, with none of the
  `component` tag's checks besides a valid component name; the target may
  carry a `#/definitions/` or `#/components/schemas/` prefix. The properties,
  items, a map's `additionalProperties`, an enum or arms of an inline type it
  replaces are refused, and only what a replaced scalar derives (format,
  bounds) gives way. The supported path is `component`; see
  [`docs/reflector.md` → Known boundaries](docs/reflector.md#known-boundaries).
- **A `$ref` into another document is not resolved.** A reference names a
  component of the same document, and huma's validator resolves only
  `#/components/schemas/`. A `$ref` that does not start with `#` (an absolute
  URI such as `https://example.com/s.json#/X`, a relative reference such as
  `other.json#/X` or `other.json`) is refused where wireleaf first reads it,
  and the error names the fix: copy that schema into the document and
  reference it by name. A declared schema or a Preparer's result gives
  `<pkg.Type> declares $ref "<ref>" into another document, which wireleaf does not resolve; copy that schema into the document with Components.Add(<Name>, apidoc.RawFragment(...)) and reference it as "#/definitions/<Name>"`;
  a `ref` tag target that is a URI or a path, a `RawFragment`, `Set` or
  `OpaqueFragment` `$ref`, and a `RefTo` or `Schema.Ref` target that is a URI
  or a path end with
  `copy that schema into the document with Components.Add(<Name>, RawFragment(...)) and reference it by name`,
  which the reflector's tag error spells `apidoc.RawFragment`. `Components.ExternalRefs`
  whitelists component names of the same document, not other documents. See
  [`docs/reflector.md` → Known boundaries](docs/reflector.md#known-boundaries)
  and [`docs/apidoc.md` → References into another document](docs/apidoc.md#references-into-another-document).
- **`component` replaces plain values only.** A value that already reflects to
  a component of its own (a named struct, a named slice or map, `[]Inner`) is a
  reflection error under the tag; such a type is named through `overrides` or a
  `Components` binding instead.
- **Null arms are documented as `{"type":"null","enum":[null]}`**, in apidoc and
  huma output alike (an opaque fragment is written as given). It is an
  equivalent form of `{"type":"null"}`, since the set of admitted values is
  unchanged, and it is there because huma's validator has no `"null"` type case: without the enum the arm would match *any* value and every
  nullable reference in the document would go unenforced at runtime.

Parallel edge loading preserves output bytes and error precedence when
handlers do not depend on side effects from sibling edges. Before enabling
[`FetchConcurrency`](#policies), check these differences in execution order:

- **Sibling fetches still run when one fails.** The engine waits for all fetches
  at the current level, then processes results in the usual order. Query counts,
  cache contents and other fetcher side effects can therefore differ from
  sequential loading.
- **Guards and key extraction run before any sibling fetch.** The engine calls
  `Guard`, `ForeignKey`, `ForeignKeys` and the preparation-time `IDOf` calls for
  all siblings first. These calls can happen even when an earlier sibling later
  fails. They must not depend on data that another sibling fetches or enriches.
  For example, a guard using `loader.Loader.Get` may see a cache miss if it
  expects an earlier sibling's `Enrich` to call `Warm`. That can change the
  guard's decision and the resulting JSON. Supply the data in `Env` before
  hydration, or have the guard call `Warm` itself.
- **Sibling preparation does not see later `Enrich` mutations.** If a child
  fetcher returns the same objects held by the parent level, enriching those
  objects cannot affect another sibling's already-completed guard or key
  extraction. This matters for self-referencing edges backed by a shared row
  cache.

Use sequential loading when fetchers share one `*sql.Tx` or write to an
unsynchronized `map` in `Env`. Set
`Policies.FetchConcurrency = include.FetchConcurrencySequential`, or use
`wfhuma.WithSequentialFetches(ctx)` for one request through the huma adapter.
For shared cached lookups, `loader.Loader` supports concurrent use, but a guard
must still obtain the data it needs without relying on a sibling to warm it.

Parallel fetches can use more pool connections at once. Reaching the same
resource through two paths may also cause two source queries where sequential
loading would reuse a cache entry. The engine does not inspect your connection
pool. One possible starting point for a per-hydration limit is:

```go
n := 8
if max := db.Stats().MaxOpenConnections; max > 0 { // 0 means an unlimited pool
	n = max / 2
	if n < 2 {
		n = 2
	}
}
policies.MaxConcurrentEdgeFetches = n
```

## Development

The seven modules are independent (no `go.work`), so each is built from its own
directory or with `go -C`. `scripts/check.sh` is the one-shot gate CI runs:
gofmt, then `go vet` and the tests of every module, run under the toolchain's
default `encoding/json` and again under `GOEXPERIMENT=nojsonv2`. Extra arguments
are passed to `go test` (`bash scripts/check.sh -race`).

```
bash scripts/check.sh
go test -C adapters/huma ./... -count=1
golangci-lint run ./...          # per module: cd adapters/huma && golangci-lint run ./...
go run -C examples ./basic
```

`scripts/go.sh` runs the same `go` inside a throwaway `golang` container for a
host without a Go toolchain (`bash scripts/go.sh -C reflector test ./...`).

Inside the repo every module builds against the sibling checkouts via `replace`
directives. External consumers resolve the versions pinned in each `go.mod`,
so the nested modules are tagged alongside the core: `vX.Y.Z`,
`jsonshape/vX.Y.Z`, `reflector/vX.Y.Z`, `apidoc/crosscheck/vX.Y.Z`,
`adapters/huma/vX.Y.Z`. `reflector/compat` is never tagged: no module requires
it, so it never reaches a consumer's module graph.

Dependabot opens one grouped weekly PR for the third-party libraries of
`reflector/compat`, and CI runs the oracle tests on it. Dependabot does not
propose a new major module path, so `.github/workflows/major-watch.yml` opens
an issue when the next major of a library in the reflector's built-in table
appears on proxy.golang.org; a change that adds a table row for a new major
moves that library's entry in the workflow's list to the next major.

## License

MIT — see [LICENSE](LICENSE).
