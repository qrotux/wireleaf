# apidoc — the code-first OpenAPI 3.1 document layer

## Overview

`apidoc` turns the graph declared with `graph`/`include` into OpenAPI 3.1
components and include-aware response schemas. Wire structs own the field
inventory; enumerated `Schema` deltas own the representation facts struct tags
cannot express; the emitted document is a build artifact, never hand-edited.
The package imports no reflection library: struct rendering goes through the
`Reflector` interface, and the canonical implementation lives in the separate
`reflector` module, keeping the core zero-dependency.

Relation to its siblings: `graph.Compile` produces the `include.Resource`
values this package walks; `include` supplies the edge model (`include.Edge`,
`include.IncludeTree`, `include.Limits`) that emission, `SchemaFor` and
`IncludePaths` consume; `reflector` implements `apidoc.Reflector`.

## Core concepts

### The IR

Every schema inside the doc layer is a typed `*IRNode`, never a
`map[string]any`. An `IRNode` has a `Kind` discriminator:

| Kind | Encodes | Required fields |
| --- | --- | --- |
| `KindObject` | `{type:"object", properties, required}` | `Props` (ordered `[]Prop`; non-nil, empty allowed) |
| `KindRef` | `{"$ref": …}` | `Ref` — the bare component name; `RefPrefix` (`#/components/schemas/`) is applied only at serialization |
| `KindArray` | `{type:"array", items}` | `Items` |
| `KindCombinator` | exactly one of `anyOf`/`oneOf`/`allOf` | one non-empty arm list |
| `KindScalar` | `{type:[…]}` | `Types` |
| `KindEnum` | `{type:[…], enum:[…]}` | `Types` and `Enum` |
| `KindOpaque` | a raw JSON fragment held verbatim | `Opaque` bytes and **nothing else** |

Beyond the structural fields, `IRNode` carries the typed
validation/annotation set (`Minimum`…`MaxProperties`, `Pattern`, `Format`,
`Description`, `Const`, `Default`, `Examples`, `DependentRequired`,
`ReadOnly`/`WriteOnly`/`Deprecated`, …) and an `Extensions map[string]any` for
`x-*` keys only. `required` has no standalone field: it is derived from the
`Prop.Required` flags, in `Props` order, at serialization.

Invariants philosophy: invalid IR fails **early and loudly**. Kind↔field
invariants (`checkInvariants`) are enforced shallowly at fragment ingress and
after every `Schema.Set`, and recursively over the whole tree at component
registration. Declaration-time API (`RawFragment`, the `Schema` deltas,
`Components.Add`) **panics** on a violation; conversion-pipeline API
(`OpaqueFragment`, `RegisterReflected`, emission, `SchemaFor`, `Verify`)
returns **errors**.

```go
func (n *IRNode) SetExtension(key string, v any) error
func (n *IRNode) MarshalJSON() ([]byte, error)
```

`SetExtension` is the one gate every `Extensions` writer goes through: it
refuses standard keywords and non-`x-` keys. An extension value is data: a
`$ref` inside it is never read as a reference, so `Verify` neither needs nor
checks a target for it. `Nullable(n *IRNode) *IRNode`
(exported for external `Reflector` implementations) returns the canonical
nullable form of a node — see "Nullability" below.

### Opaque nodes and byte-exactness

An opaque node wraps a fragment the IR does not model. Its bytes are validated
as JSON, scanned once for `$ref` at schema positions (which still participate
in `Verify`; the scan refuses one into another document, see "References into
another document"), and thereafter held **byte-exact**: `MarshalJSON` returns a copy of
the original bytes, nothing inside them is reshaped, inlined, or re-escaped.
The flip side: an opaque node may carry no other fields, cannot be addressed by
`Set`, is never inlined as an auxiliary, and `Describe` on an opaque property
panics (put the description inside the fragment).

Byte-exactness has a caller obligation: `encoding/json` re-escapes `<`, `>`,
`&` inside a nested `json.RawMessage`, so the final document emitter must use
`json.Encoder` with `SetEscapeHTML(false)` (this applies to `Merge` output and
to feeding an `*IRNode` to plain `json.Marshal`).

### Components

`Components` is a passed-around registry value — there is no package global —
holding named IR fragments plus the type indexes the huma bridge needs.

### Nullability of wire fields

`Verdict` / `NullabilityPolicy` / `DefaultNullability(f reflect.StructField) Verdict`
is the one field-nullability policy shared by `graph.Compile` and the
reflector. In precedence order:

1. `omitzero`, or `omitempty` on a kind `encoding/json`'s emptiness covers
   (bool, ints, uints, floats, string, pointer, interface, slice, map, an array
   of length 0): `VerdictOptional` (may be absent, never null), except on an
   interface (`any`, `error`), whose non-nil value holding a nil pointer is
   neither empty nor zero and is written as `null`, and on a pointer to a
   pointer, interface, slice or map (`**T`, `*any`, `*[]T`, `*map[K]V`,
   `*json.RawMessage`), whose nil pointer is omitted and nil element written
   as `null`: both are `VerdictOptionalNull` (may be absent, may be null),
   unless the pointer implements `encoding.TextMarshaler` and neither
   `json.Marshaler` nor a `MarshalJSONTo(*jsontext.Encoder) error` method that
   `encoding/json` calls (the v2 build only) on a slice or map, whose text is
   never `null`.
2. `omitempty` on a struct (`time.Time` included) or an array of positive
   length omits nothing, so it is ignored and the rules below apply.
3. A pointer or an interface: `VerdictNull` (present, may be null).
4. A slice or map (`[]byte` included) whose type has no `MarshalJSON`,
   `MarshalText`, `AppendText` or `MarshalJSONTo` on `T` or `*T`:
   `VerdictNull`, since `encoding/json` writes a nil one as `null`. `AppendText`
   and `MarshalJSONTo(*jsontext.Encoder) error` count only where the linked
   `encoding/json` calls them (Go 1.27's default build); under
   `GOEXPERIMENT=nojsonv2`, or with another `MarshalJSONTo` signature, they do
   not.
5. Anything else: `VerdictPlain`.

Callers must filter `json:"-"` and unexported fields first. The codec check in
rule 4 errs towards a non-null verdict: any such method on `T` or `*T` makes
the field `VerdictPlain`, but `encoding/json` still writes `null` for a nil
value whenever it does not call the method. That happens for a pointer-receiver
method when the enclosing struct is marshalled by value (the field is not
addressable); the document then lacks a `null` the wire carries. An `omitzero`
slice or map type whose own `IsZero` reports false for nil is `VerdictOptional`
though it is written as `null`.

`Nullable` leaves an object or array node with no `Types` unchanged: it
constrains only objects or arrays, so it admits `null` already. With a `Const`
or a `Not`, which may refuse `null`, it is wrapped whole as
`anyOf[n, {"type":"null","enum":[null]}]`, as an allOf is. `RawFragment` keeps
such a node typeless: `{"properties":…}` or `{"items":…}` without `type` is
written back without one.

A nullable reference with annotations (`title`, `description`, `default`,
`examples`, `deprecated`, `readOnly`, `writeOnly`, `x-` extensions) carries them
on the wrapper: `{"anyOf":[{"$ref":…},{"type":"null","enum":[null]}],"description":"…"}`.
Validating siblings (`format`, `pattern`, …) stay on the `$ref` arm; a bare
reference is unchanged. An arm with a validating sibling is not a bare
reference, so `EmitComponents` keeps the helper type a component, as it does for
an `omitempty` field.

## Schema construction

`Schema` is a fluent wrapper over one `*IRNode`. **Delta methods mutate the
underlying node and return the receiver** — the convention is single-owner per
node; do not share a `Schema` between components.

```go
func (s Schema) IR() *IRNode
func (s Schema) Map() map[string]any
```

`IR` exposes the live node. `Map` returns a **detached copy** via a JSON round
trip: writes to it are lost, every number comes back as `float64`, and key
order is lost — use `IR().MarshalJSON()` when order or exact types matter.

Constructors:

| Constructor | Contract |
| --- | --- |
| `RefTo(component string) Schema` | bare `$ref` to a named component. |
| `StringEnum[S ~string](values ...S) Schema` | non-null string enum, `{"type":"string","enum":[…]}`, in declaration order; members are stored as plain `string`, so the component equals the same enum reflected from an `enum` tag, but not one reflected from a type whose `Enum()` returns typed values (`RegisterReflected` then fails with "re-registered with a different schema"). No value or a duplicate value panics. Null belongs to the property that references the component. |
| `AllOf(parts ...Schema) Schema`, `OneOf(...)`, `AnyOf(...)` | combinator over the parts' nodes, composed **by reference**; an empty part panics. |
| `AnyOfNull(inner Schema) Schema` | `anyOf[inner, {"type":"null","enum":[null]}]`; idempotent when inner is already an anyOf with an arm that admits null (a null arm, or a typeless array or object). |
| `RawFragment(m map[string]any) Schema` | hand-built fragment → typed IR, **forgiving** mode; panics on an unconvertible fragment. Properties are ordered by **sorted key** (a Go map has no order). |
| `OpaqueFragment(raw json.RawMessage) (Schema, error)` | wraps bytes verbatim as one opaque node; returns an error (its callers are pipelines, not declarations). |

An opaque fragment, from `OpaqueFragment` or from a `RawFragment` that goes
opaque, is carried verbatim except for what JSON Schema 2020-12 forbids: an
empty `anyOf`, `oneOf`, `allOf`, `prefixItems` or `type` list at any schema
position is refused with
`apidoc: keyword "<anyOf>" lists no schemas, which JSON Schema 2020-12 does not allow; list at least one, or drop it`
(for `type`, `lists no types`), and a tuple-form `items` (an array, draft-7's
tuple) with
`apidoc: keyword "items" lists a tuple of schemas, draft-7's form, which JSON Schema 2020-12 does not allow; write the tuple as "prefixItems", and an "additionalItems" schema beside it as "items"`,
for an empty tuple, which an empty `prefixItems` cannot replace,
`apidoc: keyword "items" lists an empty tuple, draft-7's form, which JSON Schema 2020-12 does not allow; drop it, and write an "additionalItems" schema beside it as "items"`;
`RawFragment` panics with either. An empty `enum`, which the metaschema
allows and which admits no value, is carried, and so is `prefixItems`. The
typed paths refuse the same with the same text: an empty arms list in a
`RawFragment` or `Set` value, and a tuple-form `items`, which `RawFragment`
writes opaque and so refuses as above, while `Set`, which carries no opaque
fragment of its own, adds `, in a RawFragment, which carries it opaque`:
`Set(path, RawFragment(...))` with `prefixItems` is the fix there.

### References into another document

A `$ref` names a component of the same document: the IR keeps the component
name and writes `RefPrefix` at serialization, and huma's validator resolves
only `#/components/schemas/`. A `$ref` into another document is therefore
refused where apidoc first reads it, each error ending with the working fix
`copy that schema into the document with Components.Add(<Name>, RawFragment(...)) and reference it by name`:

- a fragment `$ref` (`RawFragment`, `Set`) that does not start with `#`
  (`https://example.com/s.json#/X`, `other.json#/X`, `other.json`): the
  conversion fails with
  `apidoc: fragment $ref "<ref>" points into another document, which wireleaf does not resolve; …`,
  which `RawFragment` and `Set` panic with;
- the same `$ref` at a schema position of opaque bytes (`OpaqueFragment`, or
  a `RawFragment` that folds into one): `OpaqueFragment` returns
  `apidoc: opaque schema fragment $ref "<ref>" points into another document, which wireleaf does not resolve; …`;
- a `RefTo` or `Schema.Ref` target that does not start with `#` and holds a
  scheme, a path or a fragment (a `:`, `/` or `#`): the call panics with
  `apidoc: RefTo: invalid component name "<target>": a $ref into another document, which wireleaf does not resolve; …`
  (`apidoc: Ref("<key>"): …` for `Schema.Ref`). `RefTo("other.json")` is the
  component name `other.json`.

A `#` pointer that is not a component path (`#/definitions/X`,
`#/components/schemas/a:b`) keeps the name refusal at registration, whatever
its rest holds, or, inside opaque bytes, `Verify`'s unresolved report; so does
an `IRNode.Ref` set directly, which registration cannot tell from a pointer's
rest.

`RawFragment` conversion rule: a fragment made only of keywords the IR models
parses into a typed node; any standard-but-untyped keyword (`if`,
`patternProperties`, `$defs`, …), unknown non-`x-` key, or keyword combination
the kind dispatch cannot keep whole (`{"$ref":…, "properties":…}`,
`{"anyOf":…, "type":…}`) makes the **whole** fragment one opaque node — a
partial parse would silently drop keys. The typed ingress paths (`Set`, and
values handed to it) run the same parser in **strict** mode and reject exotica
instead.

## The delta DSL

All deltas target an object schema; a non-object receiver panics, and every
named key must exist (`mustProp` panics on a typo — a delta is never a silent
no-op). Grouped by concern:

**Required-set** — the emitted `required` list always follows property order,
not argument order:

| Method | Contract |
| --- | --- |
| `Required(keys ...string)` | **replaces** the required set with exactly `keys`. |
| `RequireAlso(keys ...string)` | **adds** to the existing set — reach for it after a merge built a required union that `Required` would discard. |
| `Optional(keys ...string)` | removes keys from required (keys must still exist). |
| `RequiredAll()` | marks every current property required. |

**Per-property rewrites:**

| Method | Contract |
| --- | --- |
| `Nullable(keys ...string)` | folds `"null"` in using the canonical idiom per shape (below); an annotated `$ref` keeps its annotations on the `anyOf` wrapper. Idempotent. An opaque property is wrapped via `AnyOfNull` instead of transformed. |
| `AnyOfNull(keys ...string)` | rewrites each property to `anyOf[<current>, {"type":"null","enum":[null]}]` regardless of shape. |
| `NullableEnum(key string, values ...string)` | replaces the property with a nullable string enum — `"null"` joins the type list **and** a `null` member joins the enum (without it the enum makes the null type unreachable). |
| `Enum(key string, values ...string)` | replaces the property with a non-null string enum. |
| `Ref(key, component string)` | replaces the property with a bare `$ref`. |
| `NoFormat(keys ...string)` | drops the `format` annotation. |
| `Describe(key, text string)` | sets the description; panics on an opaque property. |

**Shape-level:**

| Method | Contract |
| --- | --- |
| `Pick(keys ...string)` | projects properties onto `keys` (variant-view base); required follows the survivors, relative order kept. |
| `Omit(keys ...string)` | drops keys; required follows. |
| `OpenObject()` | removes `additionalProperties`, leaving the object open. |

**`Nullable` vs `AnyOfNull`.** `Nullable` picks the canonical OAS-3.1 idiom
for the node's kind: scalar/enum/array/object widen their type array (an enum
also gains a `null` member), a typeless array or object is left as is (see
"Nullability of wire fields"); a bare `$ref` becomes `anyOf[$ref, null]`; an
existing anyOf/oneOf gains a null arm unless an arm admits null already, a
typeless array or object arm included, beside which null would match twice
under oneOf; an allOf is wrapped whole as
`anyOf[allOf, null]` (appending null inside the allOf would make it
unsatisfiable). `AnyOfNull` always produces the wrapper form — the shape
reflected enums, `$ref`s and inline objects take in a committed document. Both
are idempotent.

**`Set(path string, v any) Schema`** is the enumerated escape hatch: a dotted
path into the typed IR. Structural segments `properties.<name>`, `items`,
`not`, `anyOf.<i>`/`oneOf.<i>`/`allOf.<i>` descend; the final segment lands in
its typed field (value-type-checked) or, for an `x-` key, in `Extensions`. A
final `properties.<name>` naming a new property **upserts** it; the value may
be a fragment map, a `Schema` (its node spliced in directly), or an `*IRNode`.
Every failure panics: unresolvable path, mistyped value, keyword outside the
typed set, addressing inside an opaque fragment, or a post-assignment
invariant violation. `properties`/`anyOf`/`oneOf`/`allOf` must be addressed
one member at a time.

## The Reflector seam

```go
type Reflector interface {
    ReflectComponents(types []reflect.Type, overrides map[reflect.Type]string) (map[string]*IRNode, error)
}
```

The one seam through which struct reflection reaches the doc layer; the
external `reflector` module is the canonical implementation. Contract every
implementation must honor: nullable scalar fields emit as type-arrays
(`{"type":["T","null"]}`); a non-omitempty pointer-to-struct field, and an
omitempty `**Struct` field, emits `anyOf[$ref, {"type":"null","enum":[null]}]`; a slice, map
or `[]byte` field under `VerdictNull` widens to `["array","null"]`,
`["object","null"]` or `["string","null"]`; an interface field under either
nullable verdict admits null on a typed schema (a `component` tag's
`anyOf[$ref, {"type":"null","enum":[null]}]`, a live template value's type array) and keeps
an opaque `{}` as it is; an `omitempty` struct field (`time.Time`
included) is required; a field promoted through an embedded pointer is not
required; auxiliary
nested-struct components are emitted alongside the requested tops, deduped by
name; `overrides` forces the component name for the given types; `IRNode.Ref`
carries the bare name, never `RefPrefix`. The canonical reflector also emits an element of a slice,
array or map in the `Nullable` form when it is a pointer, an interface, or a
slice or map that `DefaultNullability` makes `VerdictNull` as a field, or
that has codec methods on its pointer only at a map value or an array element
reached from one by value, which are not addressable (`[]*string` items `{"type":["string","null"]}`, `[]*Leaf` items
`anyOf[$ref, {"type":"null","enum":[null]}]`, `[][]string` items `{"type":["array","null"],…}`);
`reflectortest` does not check this. Returning IR rather than maps is what
preserves property order and opaque bytes end to end. `apidoc.Nullable` exists
so an implementation need not reimplement the widening rules, and
`reflectortest.Run` (below) is the executable contract.

Helpers on this seam: `DerefType(t reflect.Type) reflect.Type` strips pointer
indirections and panics on a pointer type that reaches itself (`type P *P`),
which has no type to strip to; `RefPrefix` is the shared `#/components/schemas/` constant.

The canonical `reflector` implementation also accepts a `doc` struct tag as an
alias of `description` (see docs/reflector.md), so wire types, bodies and
input structs can share one tag dialect.

## Components: registry, verification, merge

```go
func NewComponents() *Components                       // zero value works too
func (c *Components) Add(name string, s Schema)        // PANICS on duplicates, invalid names and invalid IR
func (c *Components) RegisterReflected(name string, n *IRNode, t reflect.Type) error
func (c *Components) Get(name string) (Schema, bool)   // shares the stored node — read-only unless you own it
func (c *Components) ExternalRefs(names ...string)     // PANICS on invalid names
func (c *Components) Verify() error
func (c *Components) Merge(dst map[string]any) error
func ValidateComponent(name string, n *IRNode) error
func ValidateComponentName(name string) error
var ErrInvalidComponentName error
```

- Component names follow the OAS 3.1.1 Components Object key pattern
  `^[a-zA-Z0-9._-]+$`. `Add`, `RegisterReflected` and `ValidateComponent`
  refuse a name outside it, and a typed `$ref` target (`IRNode.Ref`) anywhere
  in the component, with an error wrapping `ErrInvalidComponentName` (`Add`
  panics with its text). `RegisterType`, `RegisterWrapperType`, `RegisterNode`
  and `ExternalRefs` panic with the same text before they record anything
  (`ExternalRefs` checks every name first). A name is never sanitised: a
  renamed component would no longer match the name its references use.
  `ValidateComponentName` is the check on its own.
- `Add` is declaration-time: a duplicate name or invariant-violating IR
  panics — two writers for one fact is a wiring bug. `RegisterReflected` is
  the bridge-facing sibling: an **identical** re-registration
  (`reflect.DeepEqual` over the IR) is a no-op, a conflicting one is an error;
  `t` may be nil for an auxiliary with no owning wire type.
- `ValidateComponent` is the same name check and recursive invariant walk
  registration runs, exported so a `Reflector` (and `reflectortest`) can check output before
  handing it to assembly.
- `Verify` reports **every** unresolved `$ref` at once. A ref resolves when it
  names a registered entry or an `ExternalRefs` whitelist member, a component
  name of the same document; a `$ref` into another document never reaches
  `Verify`, it is refused earlier (see "References into another document"). The walk
  covers all typed sub-schemas plus the refs at schema positions of opaque
  bytes: the JSON Schema 2020-12 applicators and the draft-7 `definitions`,
  `dependencies`, `additionalItems` and array `items`. A `$ref` inside data
  (`const`, `enum`, `default`, `examples`, an `x-` value or any unknown key)
  is not a reference and is not checked.
- `Merge` inserts each fragment into `dst` (a `components/schemas` map) in
  sorted name order, as `json.RawMessage` produced by the component's own
  `MarshalJSON` — never a generic map. A name already in `dst` is an error,
  checked over all names before the first insert, so a rejected merge leaves
  `dst` untouched. The final emitter must encode with `SetEscapeHTML(false)`.

Type indexes (consumed mainly by the huma adapter's registry bridge):
`RegisterType(t, name)` binds wire type → component (same-name rebind is a
no-op, conflicting bind panics); `TypeName(t)` / `TypeOf(name)` are the two
directions (first binding wins for `TypeOf`), `TypeNames()` is every binding
as a fresh map the caller owns; `RegisterNode[W](c, component)`
binds both `W` and the wrapper `Node[W]`; `RegisterWrapperType(t, component)` /
`NodeComponent(t)` are the wrapper-side pair. `Components` is not safe for
concurrent mutation — registration time only.

## Emission: graph → components

```go
func EmitComponents(r Reflector, roots []include.Resource) (map[string]Schema, error)
func EmitComponent(r Reflector, node include.Resource) (string, Schema, error)
```

Emission runs in three passes: (a) reflect every reachable node's scalar-only
wire struct (acyclic — edge fields do not exist on wire structs); (b) stitch
each **includable or default** edge into the node's `Props` as a `$ref`-shaped
value, so cycles live in refs the reflector never traverses; (c) inline
auxiliary components by fixpoint substitution. Reachability follows includable
**and default** edges' targets (the engine materializes `Defaults()` ∪ client
keys, so a non-includable default is part of the wire shape), dedupes by
`Name()`, skips computed edges and doc-external targets, and errors on two
distinct nodes sharing one name. Edge keys are stitched in sorted order, so
repeated emission is byte-identical.

Reflecting a node's wire struct needs a zero-value sample: a node supplies it
by implementing the optional `WireProvider` Resource seam (`WireSample() any`,
which `graph.Compile`'s nodes satisfy).

Stitched edge keys are optional — the value shape alone encodes nullability —
except a `graph.Required()` to-one edge, which is stitched as a bare `$ref`
**and** listed in `required`. An edge key colliding with a wire field replaces
the field's schema but never revokes its requiredness.

**Auxiliary inlining** collapses reflector-emitted helper components (nested
structs that are not graph nodes) into their referencing schemas. Three rules
bound it: only a **bare** `$ref` is inlined (a ref carrying a description or
validation stays a ref — the annotation merge has no single right answer); an
**opaque** auxiliary is never inlined; a **cyclic** auxiliary (found by an SCC
pre-pass) is pinned as its own component. Survivors stay in the returned map;
unreferenced auxiliaries are dropped. Inlined subtrees are **shared by
pointer** across components: treat emitted IR as immutable and clone before
mutating, or a delta on one component silently rewrites others.

**`EmitComponent` caveat.** The singular form returns one `Schema` and nothing
else, so an auxiliary that survives inlining (sole-ref, opaque, or cyclic)
would leave a guaranteed dangling ref — that is an **error** naming the
survivors and pointing at `EmitComponents`. It also knows only one node name,
so a wire struct embedding another graph node's wire type gets that sibling
*inlined* where `EmitComponents` would keep the `$ref`. Use it only for a node
whose wire struct references plain, acyclic, non-opaque helpers (or none).

## Edge shapes and envelopes

One table (edgeshape.go) owns the value schema for every edge kind, so the
static component and the `SchemaFor` recompute cannot drift:

| Edge kind | Value schema |
| --- | --- |
| to-one | `anyOf[$ref, null]`; `Required()` → a bare `$ref`, no null arm |
| reverse / to-many (enveloped) | `anyOf[{items: array<$ref>, hasMore: boolean, nextCursor?: string}, null]` — `items` and `hasMore` required, `nextCursor` **optional** (omitted when the fetcher returns no continuation token) |
| bare (`graph.Bare()`) | `anyOf[array<$ref>, null]` |
| in-array | `anyOf[array<{subField: anyOf[$ref, null]}>, null]`, `subField` required |
| computed | the declared `ComputedSchema`'s IR, spliced verbatim by pointer |

A non-plain `include.Edge.Envelope` switches every kind to the wrapped table
(`wrappedEdgeShape`), used by both `EmitComponents` and `SchemaFor`; node
components themselves never change — the wrapper lives at the edge site:

| Edge kind | Value schema (`Key`=`data`, `Pagination`=`pagination`) |
| --- | --- |
| to-one | `{data: anyOf[$ref, null]}`, `data` required; `Required()` → `{data: $ref}` — no outer null arm |
| reverse / to-many | `{data: array<{data: $ref}>, pagination: {hasNextPage: boolean, nextCursor?: string}}`, `data` and `pagination` required — no outer null arm |
| bare, or `Pagination == ""` | `{data: array<{data: $ref}>}` |
| in-array | `anyOf[array<{subField: {data: anyOf[$ref, null]}}>, null]`, `subField` and `data` required |
| computed | unchanged — the declared `ComputedSchema` |

The pagination block is inline (no library component), mirroring how the plain
`{items, hasMore}` envelope is inlined today.

The to-one `Required()` shape deliberately does **not** vary with the engine's
`MissingRequiredPolicy`: the document says non-null; a tolerant engine emitting
`null` anyway is the declaring application's visible responsibility.

Related provider interfaces, one method each, read by an application's
operation layer (implementors also marshal their hydrated bytes verbatim):
`EnvelopeSchemaProvider` (`EnvelopeSchema() Schema` — a data field supplying
its own inline schema for a success envelope), `BodySchemaProvider`
(`BodySchema() Schema` — the entire 200 body, no `{data}` wrapper; also honored
per Union variant), and `RequestBodyProvider` (`RequestBodySchema() Schema` —
the request-side mirror).

`Node[W]` is the byte carrier for engine-hydrated JSON: `NodeOf[W](raw)` wraps
without copying, `MarshalJSON` writes the bytes verbatim (empty → `null`) —
it exists because `encoding/json` re-escapes a nested `RawMessage`.

## SchemaFor: include-aware response schemas

```go
func SchemaFor(r Reflector, root include.Resource, tree include.IncludeTree, lim include.Limits) (Schema, error)
```

Recomputes the root's response schema for one specific client include tree,
mirroring the planner (`include.ResolvePlan`): the children of every level are
the **effective** set `Defaults()` ∪ client keys — defaults first in
declaration order, client-only keys after, sorted (the byte order the engine
emits). Every effective child is present in the response, so its key is
promoted to `required`. A child whose own effective subtree is non-empty is
**inlined** in place of the `$ref` (it carries its own requiredness delta); an
effective leaf reuses the exact static edge shape. Inputs are the same
reflector, the resource, and a parsed `include.IncludeTree`.

Planner parity details: a client key that names no includable edge is an error
(the `INVALID_INCLUDE` analogue); a stale default is silently skipped; the
default-only expansion is cycle-guarded by the planner's target-name chain
(client edges are exempt); a computed edge's declared schema is spliced in as
required, and sub-includes under it are an error. The client tree limits
(`MaxDepth`/`MaxNodes`) are enforced before any schema work; pass the same
`include.Limits` as to the planner (zero value → `include.DefaultLimits`). The
base object runs the **same** auxiliary inlining as
`EmitComponents`, and hands the reflector the same node-name overrides for
every node reachable from root, so a node's wire struct nested as a plain
field is `$ref`'d by node name on both sides and every `$ref` `SchemaFor`
emits resolves against that component map. `SchemaFor` never writes through a
borrowed node.

## Unions

```go
type UnionVariant interface { VariantType() reflect.Type; VariantStatus() int }
type Variant[T any] struct{ Status int }        // implements UnionVariant
type Union struct { Discriminator string; Variants []UnionVariant }
func UnionOf(discriminator string, vs ...UnionVariant) Union   // panics on < 2 variants
func (u Union) Schema(r Reflector, c *Components) (Schema, error)   // errors on nil c
```

A `Union` models a multi-status response: one declared sum type is the single
fact both document arms derive from — `Schema` renders each variant through
the reflector and composes `{"oneOf": [...]}` in declaration order, while the
per-variant statuses are read by the application's operation layer for
envelope/response derivation. The runtime half (marshalling the returned value
and picking its status) is not in this package. `Discriminator` is stored but
**not** emitted into the fragment. A variant must be a struct. Arms resolve
against `c` the way the huma bridge resolves a body type: a variant that
implements `BodySchemaProvider` pins its entire arm to that schema; a variant
whose type `c` binds is a `$ref` to that component; otherwise the arm is
reflected inline with every binding of `c` as a name override, so a nested
struct `c` binds (a graph node's wire type) is `$ref`'d under its bound name,
and every other auxiliary is registered into `c` (no owner type) so no `$ref`
is left dangling. The variant itself goes to the reflector under its Go name,
the name a recursive variant refers to itself by. A Go name outside the
component-name alphabet (a generic instantiation, a non-ASCII identifier) is
replaced by the name `c` binds the type to, else by the placeholder
`apidoc.inline` (suffixed `-2`, `-3`, … while `c` uses the name). The
placeholder never reaches the document: when the reflected output refers to
it, `Schema` fails with `<T> refers to itself and its Go name is not a valid
component name; bind it with Components.RegisterType first`. `FieldUnion`
names its `T` the same way.

## Field unions

```go
type FieldArm struct {
    Value string // the discriminator's value for this arm
    Field string // the JSON property name the arm fills, not the Go field name
}
func Arm[S ~string](value S, field string) FieldArm
type FieldUnion struct {
    Type          reflect.Type
    Discriminator string
    Arms          []FieldArm
}
func FieldUnionOf[T any](discriminator string, arms ...FieldArm) FieldUnion   // panics on an invalid declaration
func (u FieldUnion) Schema(r Reflector, c *Components) (Schema, error)
```

A `FieldUnion` is a sum type carried by **one** struct `T`: a string
discriminator, common properties, and one property per variant — the shape of
an event whose `type` says which of `item`, `stream` or `comment` is set.
`Schema` reflects `T` once and composes one object per arm into a `oneOf`, in
declaration order. `field` is the property's **JSON name**, not the Go field
name (`Arm(EventArtifactComment, "comment")`); `Arm` takes any string-kinded
value (typically a typed constant) and stores it as a plain `string`. Two arms
may fill the same field.
`T` is reflected the way a `Union` variant is: every binding of `c` is a name
override, and every auxiliary component the reflector emits is registered into
`c` unless `c` already binds its name. `T` itself never becomes a component:
`Schema` reflects `T` even when `c` binds it, and uses the binding only to name
the references a recursive `T` makes to itself when its Go name is not a valid
component name.

Each arm is an object over `T`'s properties, in `T`'s order:

| Property of `T` | In the arm |
| --- | --- |
| the discriminator | required, `{"type":"string","const":<value>}`, keeping the property's title, description, `deprecated`, `readOnly`, `writeOnly` and `x-` extensions |
| the arm's own field | required and non-null: a pointer field's `anyOf[$ref, null]` becomes the bare `$ref` |
| another arm's field | absent |
| every other property | as reflected — the same schema node, the same `required` flag |

Contracts and gotchas:

- **The discriminator** must reflect to a string or a string enum. Against an
  enum, every arm's `Value` must be a member, which catches a typo in an arm.
  A discriminator under a `component` tag is a `$ref`: `Schema` resolves it
  through `c`, so register the component (typically a `StringEnum`) **before**
  calling `Schema`. A second `$ref` behind it is not followed.
- **`default` and `examples` of the discriminator are not carried** into the
  arms: they describe the discriminator's whole range, and in an arm that
  holds a single `const` another value's default would contradict it.
- **Arms are open while `T` is open** — no `additionalProperties`, like every
  object the reflector emits by default (README "Boundaries"). `oneOf` stays
  exclusive through the discriminator's `const`, so an event carrying another
  arm's property (the `"comment":null` Go writes for a field without
  `omitempty`) still matches one arm. A closed `T` (`reflector.Reflector`'s
  `CloseObjects`, or a `_` field with `additionalProperties:"false"`) closes
  every arm with `additionalProperties: false`, but only if Go really omits
  every arm field: each is a direct field of `T`, not required in `T`, and
  either a pointer or another kind `omitempty` can find empty (not a struct
  value, not a non-empty array such as `[2]string`) under `omitempty`, or any
  kind under `omitzero`. Otherwise it is the own-keyword error below: a closed
  arm would reject the value Go writes for another arm's field (`null` without
  `omitempty`, `{…}` for a struct value or `[…]` for a non-empty array under
  `omitempty`). Close an arm with the DSL if you need it closed
  regardless (`s.Set("oneOf.0.additionalProperties", false)`); it then
  rejects those values too.
- **An opaque arm field** (`json.RawMessage`) stays `{}`: the arm requires the
  property to be present but cannot forbid `null`.
- **`T`'s own keywords.** `title`, `description`, `deprecated` and `x-`
  extensions of `T`'s object move onto the `oneOf` wrapper, and
  `additionalProperties: false` moves onto every arm when Go really omits
  every arm field (above). Any other keyword on it (`additionalProperties`
  otherwise, `minProperties`, `default`, `examples`, `readOnly`, …) is an
  error: spread over the arms it would change their meaning, and dropping it
  would be silent.
- **Shared nodes.** The common properties' schema nodes are shared by pointer
  between the arms, as in `EmitComponents` output: treat the result as
  immutable, except for the arm objects themselves, which are fresh. Each
  `Schema` call reflects `T` anew, so two calls share nothing.

Errors. A declaration check runs in `FieldUnionOf`, which panics with
`apidoc: FieldUnionOf[<pkg.T>]("<discriminator>"): <msg>`, and again in `Schema`
(a struct literal bypasses the constructor), which returns
`apidoc: FieldUnion[<T>]: <msg>`. Its messages: `type … is not a named struct`
(an anonymous struct has no component name), `discriminator is empty`,
`need at least 2 arms, got N`, `arm "…": field is empty`,
`arm "…": field is the discriminator`, `duplicate arm value "…"`. `Schema`
then returns the first error in this order, every one but the first under the
`apidoc: FieldUnion[<T>]: ` prefix:

- `apidoc: FieldUnion.Schema: nil Components` (before the declaration check);
- the reflector's error, or a conflicting registration of an auxiliary into `c`;
- `<T> refers to itself and its Go name is not a valid component name; bind it with Components.RegisterType first`;
- `<T> reflects to a <kind>, not an object`;
- `<T>'s own keyword(s) <list> cannot be distributed over the arms`;
- `discriminator "…" is not a property of <T> (have …)`;
- `discriminator "…" refers to component "…", which c does not hold; register it before calling Schema`;
- `discriminator "…" is not a string property (got …)`;
- `arm "…": value is not in the discriminator's enum [...]`;
- `arm "…": field "…" is not a property of <T> (have …)`.

**Bind `T` to the union.** A struct that holds `T` (`Batch{Events []Event}`)
reflects `T` as a `$ref` to `Event` plus a flat auxiliary component `Event`.
`FieldUnion` does not bind `T` — you choose the name, as with `Union` — so bind
it yourself after registering the union:

```go
s, err := apidoc.FieldUnionOf[Event]("type", …).Schema(refl, c)
c.Add("Event", s)
c.RegisterType(reflect.TypeFor[Event](), "Event")
```

A recursive `T` (`Children []Event`) refers to itself under its Go name, so
the binding above resolves those references too. A `T` whose Go name is not a
valid component name (`Event[Item]`) refers to itself under its binding: call
`RegisterType` before `Schema`.

From then on every reflection that runs through `c`'s bindings refers to the
union and never registers the flat form: `Union.Schema`, `FieldUnion.Schema`,
the huma bridge, and your own loop if it skips bound names:

```go
out, err := refl.ReflectComponents(types, c.TypeNames())
for _, name := range slices.Sorted(maps.Keys(out)) {
	if _, bound := c.TypeOf(name); bound {
		continue // c already owns this name: the union, not the flat struct
	}
	if err := c.RegisterReflected(name, out[name], nil); err != nil { … }
}
```

Unbound under the **same** name, the flat registration fails loudly
(`component "Event" re-registered with a different schema`; `Add` panics).
Unbound under **another** name (`EventUnion`), nothing fails: the set holds
both the flat `Event` and `EventUnion`, and every reference to `T` points at
the flat form. Bind `T`.

## Include paths and input parameters

```go
const XIncludePaths = "x-include-paths"
func IncludePaths(root include.Resource, limits include.Limits) []string
func IncludeParamSchema(paths []string) map[string]any
```

`IncludePaths` enumerates every valid client `?include=` path from root — a
depth-first walk over includable edges, bounded by `limits.MaxDepth` (which is
also what terminates cyclic graphs) — sorted lexicographically. A computed
edge is an includable leaf. `IncludeParamSchema` wraps the list as a
`{"type":"string", "x-include-paths":[…]}` parameter fragment; attaching it to
an operation is the application's (or the huma adapter's) concern.

### InputParams

```go
type FilterSyntax string

const (
	FilterJSON    FilterSyntax = "json"    // ?where=<JSON object>
	FilterBracket FilterSyntax = "bracket" // ?where[path][op]=value
)

const (
	XFilterFields = "x-filter-fields" // {"<wire key>": ["eq", …]}
	XFilterSyntax = "x-filter-syntax" // "json" | "bracket"
)

type InputParam struct {
	Name        string
	Description string
	Schema      map[string]any
	Style       string
	Explode     bool
}

func InputParams(res include.Resource, limits include.Limits, syntax FilterSyntax) []InputParam
```

`InputParams` documents the list parameters of a root resource. It reads the
same `include.Inputs` (through `include.InputsOf`) that `include.ResolveInputs`
enforces, so the served document and the accepted requests cannot drift: a node
that declared no `Inputs` documents the default contract, and one that declared
a sort or a filter documents exactly the keys it will accept. Each `InputParam`
is a query parameter whose `Schema` is a JSON-schema fragment; `Style` and
`Explode` are set only for the bracket `where`. Attaching the parameters to an
operation is the application's (or the huma adapter's) concern.

The returned order is fixed:

| # | Name | Present when | Schema |
|---|------|--------------|--------|
| 1 | `include` | always | `IncludeParamSchema(IncludePaths(res, limits))` |
| 2 | `sort` | `Inputs.Sort.Enabled` | `{"type":"string","enum":["k","-k",…]}`, plus `"default"` when `Sort.Default` is set |
| 3a | `page` | `Page.Mode == PageModeOffset` | `{"type":"integer","minimum":1,"default":1}` |
| 3b | `cursor` | `Page.Mode == PageModeCursor` | `{"type":"string"}` |
| 4 | `limit` | always | `{"type":"integer","minimum":1,"maximum":Page.MaxLimit,"default":Page.DefaultLimit}` |
| 5 | `where` | `Inputs.Filter.Enabled` | per syntax, below |

Slots 3a and 3b are **alternatives**, never both: the page mode picks one, so
position 3 holds `page` on an offset list and `cursor` on a cursor list.

The `sort` enum lists each wire key in both directions (`k` and `-k`), sorted
by key. A node that declared nothing yields `include`, `page`, `limit` only,
with the package defaults (`include.DefaultPageLimit` /
`include.DefaultMaxPageLimit`) on `limit`.

Both `where` syntaxes carry the same operator matrix under `x-filter-fields` —
`{"<wire key>": ["eq", …]}` from `include.FilterOpsFor(Column.Type)`, keys
sorted, so a client can see per field which operators are legal — and name the
spelling under `x-filter-syntax`:

- **`FilterJSON`** → `{"type":"string", "x-filter-syntax":"json", "x-filter-fields":{…}}`.
  The value is one JSON object: `{"<path>": {"<op>": <value>}}`, `{"and": […]}`,
  `{"or": […]}`.
- **`FilterBracket`** → `{"type":"object", "properties":{…}, "x-filter-syntax":"bracket",
  "x-filter-fields":{…}}` with `Style: "deepObject"` and `Explode: true`, spelling
  the nesting out for a deepObject parameter: one property per filterable field,
  each an object whose properties are that field's operators. An operator's
  schema is the column's JSON scalar type (`bool` → `boolean`, any int/uint →
  `integer`, floats → `number`, everything else → `string`); `in` and `nin` take
  `{"type":"array","items":{"type":T}}` instead.

Only the fields listed in `Inputs.Filter.Fields` — the filterable columns of
the root itself — are enumerated. Whether a filter path may cross an edge is
`include.ResolveFilter`'s judgement, not this fragment's: the enumeration
documents the root vocabulary, it is not the schema a request is validated
against.

The bracket nesting (`where[path][op]=value`, `where[or][i][…]`) is a
wireleaf convention, marked by `x-filter-syntax: "bracket"`. OpenAPI 3.1.1
defines `deepObject` for scalar properties only: its Style Values entry reads
"Allows objects with scalar properties to be represented using form parameters.
The representation of array or object properties is not defined." Generic OpenAPI tooling therefore cannot derive the bracket encoding
from the schema. A client that needs portability uses the JSON syntax, whose
value is a single string parameter.

## Serialization guarantees

`IRNode.MarshalJSON` emits keywords in one fixed order (`$ref`, `type`,
`enum`/`const`, validations, `properties`+`required`, `items`, combinator
arms, `not`, `additionalProperties`, annotations, then extensions sorted by
key), preserves property declaration order, and writes opaque nodes byte-exact
— the same IR always serializes to the same bytes. A single-entry `Types`
emits as a bare string; an object with zero properties omits `properties`
entirely (`{"type":"object"}` round-trips to itself). Values are encoded
without HTML escaping — see the `SetEscapeHTML(false)` caveat for anything
that re-encodes the produced bytes. A node typed exactly `["null"]` with no
`enum` is written with `"enum":[null]` while the IR keeps `Types: ["null"]`;
an opaque fragment is written verbatim.

## Subpackages

### crosscheck/

Test-only nested module (own `go.mod`, depends on `santhosh-tekuri/jsonschema/v6`)
that answers the one question the doc layer cannot answer about itself: does a
sample a handler actually returns satisfy the emitted component?
`crosscheck.Compile(components map[string]apidoc.Schema, name string)` places
every component under `$defs` of one synthetic draft-2020-12 root, rewrites
each `$ref` of `#/components/schemas/X` at a schema position to `#/$defs/X`
(the same string inside data such as `const` or an `x-` value stays verbatim),
and compiles the named component with a real validator;
`(*Validator).Validate(sample []byte)`
checks one sample. `format` and `contentEncoding`/`contentMediaType` are
turned into assertions, and a dangling component ref fails compilation with
the component named. Run it in your test suite whenever the emitted document
changes (`bash scripts/go.sh -C apidoc/crosscheck test ./...` for the module's
own tests). The module's tests drive the real `reflector`; its production
code does not import it. Caveat: component names share one namespace with any
component-local `$defs`.

### reflectortest/

The executable specification of the `Reflector` contract — the conformance
harness a custom implementation must pass:

```go
func TestMyReflector(t *testing.T) { reflectortest.Run(t, myreflector.New()) }
```

`Run` drives named subtests over the fixture types (exported via
`FixtureTypes()`), asserting on the returned IR, never on serialized bytes.
What is checked: pointer-without-omitempty widens a scalar to
`{"type":["T","null"]}` and a struct ref to `anyOf[$ref, null]` (never a
`nullable` keyword or a `$ref` with a sibling null type); a slice, map or
`[]byte` without an omit option admits null in the same type-array form;
`omitempty` means absent, not null, except where `DefaultNullability` says
`VerdictOptionalNull` (omitempty on an interface, or on a pointer to a
pointer, interface, slice or map), which is absent or null, and on a struct
such as `time.Time`, which it never omits, so the field stays required; a field promoted through an embedded
pointer is absent when the pointer is nil, so it is not required and keeps the
null its verdict gives; default naming by Go type name with per-type overrides;
untagged embedded structs flatten, tagged ones nest; nested named structs
become deduped auxiliary components (`time.Time` stays
`{"type":"string","format":"date-time"}`); constraint tags land in typed
fields, never `Extensions`; a self-referential type reaches itself through a
`$ref`; properties keep declaration order; every component passes
`apidoc.ValidateComponent`; output is deterministic under input reordering.
