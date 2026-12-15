# reflector — the canonical Go-struct → IR reflector

## Overview

`github.com/qrotux/wireleaf/reflector` turns Go wire structs into typed
`apidoc` IR components. It is the canonical implementation of the
`apidoc.Reflector` interface — the one seam the doc core leaves open — and it
is a **separate Go module** (its own `go.mod`, nested in the repo) so that its
engine, `swaggest/jsonschema-go`, never reaches consumers of the zero-dependency
core. Install it explicitly:

```
go get github.com/qrotux/wireleaf/reflector
```

jsonschema-go is a *hidden* engine: no jsonschema type appears in any exported
identifier, and its draft-07 idioms are normalized to OAS 3.1 at the boundary.
The package's governing rule is **typed ingress**: a standard JSON Schema
keyword the IR does not model is a conversion *error naming the keyword*, never
a silent drop. The single deliberate exception is the typeless schema (see
"Opaque fallback").

## Entry points

```go
type Reflector struct {
    // Nullability decides, per struct field, whether the field is required
    // and whether it admits null. nil means apidoc.DefaultNullability.
    Nullability apidoc.NullabilityPolicy

    // StrictMarshalers makes ReflectComponents fail on every reachable type that
    // writes its own JSON but is reflected from its Go fields, unless Marshalers
    // acknowledges it.
    StrictMarshalers bool

    // Marshalers acknowledges types whose MarshalJSON output the caller has
    // described; keys are normalized through apidoc.DerefType.
    Marshalers map[reflect.Type]bool

    // CloseObjects sets additionalProperties to false on every object schema
    // ReflectComponents returns that does not set it.
    CloseObjects bool
}

func (r *Reflector) ReflectComponents(types []reflect.Type, overrides map[reflect.Type]string) (map[string]*apidoc.IRNode, error)

func Reflect[T any]() apidoc.Schema
func ReflectType(t reflect.Type) apidoc.Schema
func ComponentName(t reflect.Type) string
```

- **`ReflectComponents`** is the `apidoc.Reflector` method and the primary
  path. It renders every requested type into a named component, *plus* every
  auxiliary component reachable from it (nested structs, through slices, maps
  and pointers), deduped by name. The result is independent of input order,
  with three exceptions: a type whose schema methods (Exposer, RawExposer,
  Preparer, `Enum`, `NamedEnum`, `Description`, `Title`, the
  oneOf/anyOf/allOf/not/if/then/else exposers) the engine reads on the value
  or one pointer only, when it is also reached behind two or more pointers; an
  Exposer that returns a shared `jsonschema.Schema` value, which a property
  reach edits in place, so a later call differs; and a field's
  `items.`/`additionalProperties.` tags, which reach a named collection's
  definition from its first reach only.
  Only struct types (possibly behind pointers) are accepted at the top level;
  anything else is an error.
- **`Reflect[T]` / `ReflectType`** are one-type conveniences that run the same
  pipeline and return the *top-level* schema of `T` as an `apidoc.Schema`
  (nested structs still reflect to `$ref`s). Gotchas: the result goes through
  `apidoc.RawFragment`, so properties come out in **sorted-key order** and
  numbers decode as `float64` — not byte-identical to the emitter's output.
  Both **panic** on a non-struct `T` or a reflection failure: they are meant
  for registration and test time, never per-request. Reach for
  `ReflectComponents` when declaration order or exact numeric types matter.
- **`ComponentName`** returns the component name of a type, after its
  pointers, when no `overrides` entry applies (see "Naming and collisions"),
  and `""` for an unnamed type. Code that keys components by Go type, such as
  the huma bridge, uses it to find the name a type is emitted under.

The zero value `&reflector.Reflector{}` is ready to use and stateless between
calls; every `ReflectComponents` call builds its own engine. An Exposer that
returns a shared `jsonschema.Schema` value is the exception: a property reach
removes the declared null from that value in place, so a later call sees the
edited schema. `StrictMarshalers` and `Marshalers` are described under "Strict
marshalers", `CloseObjects` under "Closed objects".

### Registering with apidoc / graph

The compiled graph never sees the reflector directly — you hand it to the doc
core's entry points:

```go
refl := &reflector.Reflector{}
frags, err := apidoc.EmitComponents(refl, g.Reachable(g.Resource("Book")))
schema, err := apidoc.SchemaFor(refl, g.Resource("Book"), tree, include.DefaultLimits)
```

The huma adapter (`adapters/huma`) routes huma's own body reflection through
the same instance via `wfhuma.WithRegistry`.

## Nullability

A field's nullability and required-ness are the **policy's** verdict, and an
element's nullability follows its Go type (see "Elements" below). Neither comes
from the engine.
`Reflector.Nullability` is an `apidoc.NullabilityPolicy`
(`func(reflect.StructField) apidoc.Verdict`); `nil` means
`apidoc.DefaultNullability`:

| Field shape | Verdict | Document effect |
| --- | --- | --- |
| plain value, no omit option | `VerdictPlain` | in `required`, no null |
| `omitempty` / `omitzero` in the json tag | `VerdictOptional` | not in `required`, no null |
| pointer without an omit option | `VerdictNull` | in `required`, admits null |

The canonical null forms (produced via `apidoc.Nullable` — the reflector no
longer carries a local copy): a nullable scalar widens to
`{"type":["T","null"]}`; a nullable component reference becomes
`anyOf[$ref, {"type":"null"}]`, and a `doc` tag on a `*Struct` field lands on
the wrapper (`{"anyOf":[{"$ref":…},{"type":"null"}],"description":"…"}`). The keyword `nullable` is never emitted.

**Precedence gotcha:** at the *property* level the policy overrides an
Exposer's own declared null — the engine's null type is stripped and re-derived
per field.

**Elements.** No field verdict reaches an array item or an
`additionalProperties` value, and a custom `NullabilityPolicy` governs fields
only. An element whose Go type is a pointer admits null, because
`encoding/json` writes `null` for a nil element: `[]*string` items are
`{"type":["string","null"]}`, `[]*Leaf` items are
`{"anyOf":[{"$ref":…},{"type":"null"}]}`. Nil slices and maps as elements
(`[][]string`) stay non-null, as non-pointer slice and map fields do under
`DefaultNullability`. Inside a schema that a type declares itself
(`JSONSchema()` or `JSONSchemaBytes()` on a container or a struct, value or
pointer receiver), elements keep their declared nullability at every depth,
while the field policy still decides a declared struct's own properties. A
`component`-tagged pointer element becomes `anyOf[$ref, {"type":"null"}]`. An
element's own declared null stands, written null-last. When a type whose own
schema (Exposer, RawExposer or Preparer) declares null next to another type in
`type` becomes a component definition — a non-trivial schema, such as one with
an enum — the definition carries no null, in every reach order. An item, a map
value, a combinator arm or a `not` that references it becomes
`anyOf[$ref, {"type":"null"}]`, while a property follows the policy: return
`apidoc.VerdictNull` from a custom policy to carry the declared null on a
field, which also makes it required. A trivial declarer is inlined and keeps
its null as an element; a null-only declaration keeps its definition, and its
references are not wrapped; a null declared through `anyOf` stays in the
definition. Two references are not wrapped: one written inside a type's own
declared schema, which belongs to that declaration (spell
`{"anyOf":[{"$ref":…},{"type":"null"}]}` there to admit null), and the arms of
a combinator that already has an inline `{"type":"null"}` arm (a `$ref` arm to
a null-only definition does not count). A type reached only as a root, and any
reference to the component from outside the reflector, see the definition
without null. The declaration is read on a zero value, so a schema method that
cannot run on one (it panics or fails there) gets no reference-level null. The
engine's pointer null on a template item of a sub-schema exposer
(`JSONSchemaOneOf` returning `new(string)`) is dropped, because a template is
not a wire element.

## What Go maps to what

- **Structs → objects.** Property order is the struct's declaration order,
  with untagged embedded structs flattened *in place* (a promoted field takes
  the embed's position). Field visibility follows `encoding/json`: `json:"-"`
  and unexported fields are skipped; untagged exported fields are included
  under their Go name. Name conflicts across embedding depths resolve by
  depth dominance — the unique shallowest field wins; a same-depth tie is
  broken in favour of a single json-tagged candidate; a tie that survives both
  rules drops the name, exactly as `encoding/json` does.
  An embedded slice, map or array (named type, value or pointer) is not
  flattened: like `encoding/json`, the reflector makes it a regular property
  named after its type or its json tag, and skips an unexported one. A
  `JSONSchema` or `JSONSchemaBytes` promoted from the embedded type still wins
  as the struct's declared schema.
  A struct whose JSON codec (`json.Marshaler` or `json.Unmarshaler`, on the
  struct or its pointer) comes from an embedded non-struct type, directly or
  through embedded structs, reflects as `{}`: `encoding/json` reads or writes
  the whole struct through that codec, so its fields do not describe both
  directions (`struct{ json.RawMessage }`, a struct embedding a slice or scalar
  type with its own `MarshalJSON` or `UnmarshalJSON`). A `Set` delta, graph edge
  stitching and `FieldUnion` fail on it, since they need an object, and
  components reached only through it are not emitted. For a precise schema give
  the struct `JSONSchemaBytes` or `JSONSchema`, which wins over this rule; a
  Preparer on it is not applied. A struct that declares its own codec next to
  embeds without one keeps the marshaler rule of "Strict marshalers".
- **The `embed` option** (`json:",embed"`) follows the linked
  `encoding/json`. Go 1.27's default, backed by `encoding/json/v2`, writes the
  field's members in place: a struct's fields become properties of the parent,
  with the usual dominance, and a string-keyed map or a `json.RawMessage`
  makes the parent's `additionalProperties` the map value's schema or `{}`.
  `CloseObjects` leaves that `additionalProperties` as it is. The legacy
  `encoding/json` (Go 1.26, or `GOEXPERIMENT=nojsonv2`) ignores the option and
  nests the field under its Go name, so there a field that v2 would write in
  place is an error: `reflector: <path>: option ,embed is not supported by
  this encoding/json; build with Go 1.27 or drop the option`. That field is
  exported, its tag has an empty name and the option spelled exactly `embed`,
  and its type is, directly or behind one unnamed pointer, a struct, a map
  whose key is of string kind with no codec method on the key or its pointer,
  or `json.RawMessage`. The check follows the embedded structs legacy walks in
  place, including one whose tag name legacy does not read (`json:"'x'"`).
  An embedded field is refused only when the two implementations write it
  differently: an embedded struct (or pointer to one) is walked in place by
  both, and an embedded type whose `MarshalJSON` or `MarshalText` the parent
  takes over (`json.RawMessage`) is written through that method by both, so
  neither is refused; an embedded named map is. Every other field with the
  option is an ordinary field on both: a name (`json:"in,embed"`,
  `json:"-,embed"`), a slice, an interface, an integer- or codec-keyed map, a
  named pointer type. An unexported field keeps the treatment it has without
  the option. Three
  spellings cannot be checked against v2 from the legacy implementation and
  stay ordinary fields there, while Go 1.27 writes them in place: a name v2
  does not read (`json:"'n',embed"`, `json:"\\,embed"`) and an option outside
  the clean grammar (`json:",embed=1"`).
- **Slices and arrays → array nodes** with an `items` schema for the element
  type.
- **Maps → object nodes** with `additionalProperties` set to the value type's
  schema.
- **Pointers** deref transparently for shape; a pointer field's nullability is
  a policy question, and a pointer element's follows the element rule (above).
- **Nested structs → `$ref`s** to auxiliary components emitted alongside the
  tops.
- **`time.Time` → `{"type":"string","format":"date-time"}`**, inline — never a
  component of its own.
- **`interface{}` / `json.RawMessage`** are typeless → Opaque (below).
- **Constraint tags** are parsed by the engine and land in the IR's typed
  fields: `minimum`/`maximum`, `minLength`/`maxLength`/`pattern`, `format`,
  `title`/`description`, `enum:"a,b"` (an enum tag yields a `KindEnum` node;
  an enum without a type is an error; an `enum` on an array or map whose
  values are of another JSON type, including a named slice with `Enum()`, is
  a reflection error — put the values on the elements with `items.enum` /
  `additionalProperties.enum`; an enum of the container's own kind, such as
  `enum:"[[1,2]]"` on `[]int`, is accepted), plus `const`, `default`, `examples`,
  `readOnly`/`writeOnly`/`deprecated`, item/property counts, `uniqueItems`,
  `contentEncoding`/`contentMediaType`. `x-…` keys go into IR Extensions (any
  `$ref` inside an extension value is rewritten into document coordinates so
  the dangling-ref check sees it); a non-`x-` unmatched key is an error.
  `doc:"…"` is accepted as an alias of `description:"…"` (huma's dialect), so
  wire types, bodies and input structs share one tag; both present with
  different text is a reflection error.

`required` from the engine's `required` tag is ignored — the policy decides.
`additionalProperties: false` is never synthesized for structs unless
`CloseObjects` is set (see "Closed objects" and the README "Boundaries"
section).

### The `component` tag

`component:"Name"` replaces a field's plain value with a `$ref` to the
component `Name` — one you register yourself, typically an
`apidoc.StringEnum`. The reflector does not check that the component exists:
an unknown name or a typo surfaces in `Components.Verify`
(`apidoc: 1 unresolved $ref(s): <Owner> -> <Name>`).

**What is replaced** follows the engine's schema of the field, not its Go
kind: the items of an array, else the values of a map, else the property
itself. `json.RawMessage` and `[]byte` reflect without `items`, so they are
replaced whole; pointers are transparent. Unprefixed container tags
(`minItems`, `maxItems`, `uniqueItems`, `const`, …) stay on the array or map.

| Field | Property |
| --- | --- |
| `S string` `` `json:"s" component:"MessageState" doc:"the state"` `` | `{"$ref":"#/components/schemas/MessageState","description":"the state"}` |
| `P *string` `` `json:"p" component:"MessageState"` `` | `{"anyOf":[{"$ref":"#/components/schemas/MessageState"},{"type":"null"}]}` |
| `L []string` `` `json:"l" component:"TagKind" minItems:"1"` `` | `{"type":"array","minItems":1,"items":{"$ref":"#/components/schemas/TagKind"}}` |
| `LP []*string` `` `json:"lp" component:"TagKind"` `` | `{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/TagKind"},{"type":"null"}]}}` |
| `M map[string]string` `` `json:"m" component:"V"` `` | `{"type":"object","additionalProperties":{"$ref":"#/components/schemas/V"}}` |

**What survives** is the target's metadata: `title`, `description` (`doc`
included), `deprecated`, `readOnly`, `writeOnly`, `default` and `examples` move
onto the `$ref` (`items.description` onto an element's `$ref`). On a property,
`required` and null stay the policy's verdict, and a nullable reference carries
its annotations on the `anyOf` wrapper (see "Nullability"). No verdict reaches
an element or a map value: a pointer element (`[]*string`), or one whose schema
declares null, becomes `anyOf[$ref, {"type":"null"}]`, annotations on the
wrapper.

**Errors.** The first three are checked on a tagged field, in this order; the
fourth guards embedded structs:

1. `reflector: <path>: component tag "…" is not a component name (want ^[A-Za-z0-9._-]+$)` —
   an empty value or a character outside the OpenAPI component-key alphabet
   (a full `#/components/schemas/X` pointer, say).
2. `reflector: <path>: component tag cannot combine with <tags>: the $ref replaces the value they constrain` —
   every conflicting tag of the field, sorted. A tag conflicts when it sets a
   structural or validation keyword on the target (`iD`, `schema`, `ref`,
   `comment`, `multipleOf`, `maximum`, `exclusiveMaximum`, `minimum`,
   `exclusiveMinimum`, `maxLength`, `minLength`, `pattern`, `maxItems`,
   `minItems`, `uniqueItems`, `maxProperties`, `minProperties`, `format`,
   `contentMediaType`, `contentEncoding`, `enum`, `const` — under the target's
   prefix, so `items.pattern` on a slice); when it sets such a keyword, or an
   annotation, anywhere below the target (`items.items.format` on
   `[][]string`, `additionalProperties.items.title` on `map[string][]string`),
   which the replacement would drop; or when it is an unprefixed `enum` or
   `ref` on a slice or map. The check reads the field's tags, not the schema:
   a keyword the engine derives from the type (`minimum` of a `uint`, `format`
   of `time.Time` or `[]byte`) is replaced silently — that is what the tag is
   for.
3. `reflector: <path>: component tag on a value that reflects to component "…"; the tag replaces plain values only` —
   the target already holds a `$ref`: a named struct, a named slice or map
   (`type Tags []string`), `[]Inner`, `map[string]Inner`, a type with a
   non-trivial schema of its own. Replacing it would leave that component an
   orphan in the output; name the type through `overrides` instead.
4. `reflector: <path>: component tag on an embedded struct that is flattened; tag its fields instead` —
   the engine walks a flattened embed's fields in place and would never see the
   tag.

The engine's own `ref` tag is not this mechanism; see "Known boundaries".

## Rejected constructs (`rejectExotica`)

An unmodelled construct is a bug to surface, not something to drop. Conversion
fails with an error naming the keyword for: `$id`, `$schema`, `$comment`,
`additionalItems`, `contains`, `patternProperties`, `dependencies`,
`propertyNames`, `if`/`then`/`else`, boolean-form `not`, `definitions`.
Also rejected, with the same philosophy:

- **tuple-form `items`** (an array of schemas) — explicitly not representable;
- `$ref` combined with any structural keyword (properties, items, enum, arms);
- more than one of `anyOf`/`oneOf`/`allOf` on one schema, and boolean arms;
- properties on a schema with no struct type to order them by.

These surfaces are reachable only through jsonschema-go Exposers (types that
hand the engine a raw schema); plain Go structs never produce them. A schema
`not` arm *is* modelled: it converts through the same engine (same policy, same
overrides) and its errors propagate rather than silently widening the schema.

## Naming and collisions

A component is named after its **bare Go type name** — not the engine's
package-prefixed default. When two *different* types claim one name (the same
type name in two packages, or an `overrides` entry colliding with a Go type
name), `ReflectComponents` returns a hard error telling you to disambiguate,
because silently emitting one component for two shapes would make the survivor
depend on input order. The fix is the `overrides` map: an entry forces the
component name of *that* type only; every other type keeps its Go name.

A name is claimed only by a type that **becomes a definition** and by a reached
type with an **explicit `overrides` entry** — including the `Components`
bindings that `Union.Schema`, `FieldUnion.Schema` and the huma bridge pass as
overrides. A trivial named scalar (`type State string`) is inlined, so two of
them from different packages do not collide, and a scalar never pushes a
same-named struct aside: the struct keeps the name. A scalar with an override does claim its name, yet
it is still inlined as `{"type":"string"}` rather than turned into a `$ref`.
Two named collections (`type Labels []string` in two packages) or two structs
with one name both become definitions, and remain an error.

A **generic instantiation** is named by `ComponentName`'s rule, because its
`reflect` name (`Page[example.com/app/sub.Leaf]`) lies outside the
component-name alphabet: a pointer `*` becomes the piece `Ptr` and a slice
`[]` the piece `List` (huma's `DefaultSchemaNamer` writes `List` too), every
package qualifier is dropped, the rest is split at every character outside
`[A-Za-z0-9_]`, and the pieces are joined with their first letters
upper-cased. `Page[main.Leaf]` is `PageLeaf`, `Page[*main.Leaf]` is
`PagePtrLeaf`, `Page[[]main.Leaf]` is `PageListLeaf`, `Page[[]*main.Leaf]` is
`PageListPtrLeaf`, `Opt[*string]` is `OptPtrString`,
`Pair[string,map[string]*sub.Leaf]` is `PairStringMapStringPtrLeaf`,
`Page[struct { X int }]` is `PageStructXInt`. An array length is a bare piece:
`Page[[2]main.Leaf]` is `Page2Leaf`. Dropping the qualifier makes
`Page[a.Leaf]` and `Page[b.Leaf]` reached in one call collide; give each one
after the first an `overrides` entry. A non-generic name is kept as is, even
outside the alphabet (`type Ünit` is `Ünit`).

An **anonymous struct** has no type name, so it yields no definition: it is
inlined where it appears, and as a root type it is simply absent from the
result map — an override cannot rescue it. Name the type if you need the
component.

## Opaque fallback

A **typeless** schema (`interface{}`, `json.RawMessage`) models "anything",
and the IR has no kind for that — this is the one deliberate escape hatch. The
whole fragment folds into a single Opaque node: a bare one is `{}`; one
carrying keywords folds them *into* the bytes (IR invariants forbid
annotations on an Opaque node). Nothing is dropped and nothing is refused.
Two normalizations guarantee determinism: every `$ref` inside the fragment is
rewritten from the engine's `#/definitions/` location into component
coordinates (so it resolves and is seen by the dangling-ref check), and the
bytes are re-marshalled through a map so keys come out **sorted** — the
fragment, and therefore the component, is byte-identical between runs.

An array whose items are typeless (or absent) gets the empty Opaque fragment
as its `items`.

## Strict marshalers

A type with its own `MarshalJSON` is still reflected from its Go fields, so the
document can describe bytes the type never writes. `StrictMarshalers: true`
turns that silent mismatch into an error. Every reachable type (a root, a
field, an element, a map value, an anonymous struct) is reported when it, or a
pointer to it, implements:

- `json.Marshaler`; or
- `encoding.TextMarshaler` without `encoding.TextUnmarshaler` and without
  `json.Marshaler`. The engine reflects a text marshaler as a string only when
  it also unmarshals text; otherwise it walks the fields or the kind, while
  `encoding/json` writes the `MarshalText` output as a string. A scalar-kinded
  type (`type Code int`) with `MarshalText` alone is reported too.

A promoted method counts: `type Outer struct{ Inner; B int }` with
`Inner.MarshalJSON` is reported as `Outer`, because `encoding/json` calls that
method for the whole of `Outer`. All roots of one `ReflectComponents` call are
collected into one error, each type once, sorted by name — the full import path
and type name, or the Go type string of an anonymous type:

```
reflector: StrictMarshalers: N type(s) write their own JSON but are reflected from their Go fields, which may not match the bytes they write; acknowledge each in Reflector.Marshalers and describe the difference with a Set delta: <pkg.Type> (json.Marshaler), <pkg.Type> (encoding.TextMarshaler)
```

**Acknowledging.** Put the type in `Marshalers` once its real bytes are
described (a `Set` delta on the component, or a hand-built schema). Keys are
normalized through `apidoc.DerefType`, so acknowledging `*T` covers `T`; only
`true` entries acknowledge. An entry for a type that is not a marshaler or is
never reached is not an error.

**Not reported:**

- types the reflector already maps: `time.Time` and the engine's date type
  (`string`, `format: date`);
- `json.RawMessage` and interfaces — typeless, any bytes match;
- a struct whose codec comes from an embedded non-struct type — it reflects as
  `{}` (see "What Go maps to what"), so any bytes match; describe it with a
  declared schema, since a `Set` delta cannot address an opaque schema;
- types that declare their own schema to the engine (Exposers) — the schema
  does not come from their fields;
- a type reached only under a `component` tag: its schema is replaced by the
  `$ref`. The same type reached elsewhere is reported;
- map keys: the engine reflects only values, and a JSON object key is always a
  string.

The default is off: with `StrictMarshalers` false `Marshalers` is not read and
the output is unchanged. `Reflect[T]`, `ReflectType` and, by default, the bridge
`NewConfig` builds use a zero `Reflector`, so they never run the check;
`WithReflector` replaces the bridge's.

## Closed objects

`CloseObjects: true` sets `additionalProperties: false` on every object schema
`ReflectComponents` returns that does not set it: each component, the objects
nested in it (an anonymous struct, `struct{}`), and the objects under its
`items`, `anyOf`/`oneOf`/`allOf`, `not` and an `additionalProperties` schema.
It leaves alone:

- an `additionalProperties` that is already a boolean;
- a typed map's object itself: its `additionalProperties` is the value schema
  (`map[string]Leaf` → `{"$ref":…}`), which the pass descends into instead;
- the `{}` value of `map[string]any`, which is opaque, not an object.

The pass runs after conversion and before validation of each component. It
returns a fresh tree and never writes to the converted nodes, so a node shared
with another tree keeps its shape there. The default is off, and with it off
the output is unchanged.

**Not closed today.** The pass closes exactly what the reflector returns.
Objects assembled after reflection stay open:

- the edge-value shapes `apidoc` builds around a target: the to-many
  `{items, hasMore, nextCursor}` object, the in-array row, the `Envelope`
  wrappers;
- computed-edge schemas;
- the huma adapter's derived `{data…}` envelopes. A body struct that matches
  the adapter's `{data}` convention is derived by the bridge, not reflected,
  so it stays open; only a body struct outside the convention reaches the
  reflector and is closed;
- hand-built fragments, such as the adapter's pagination schemas.

**In-array edges.** The engine splices the target into each `ArrayPath`
element under `subField`. If the element struct does not declare `subField`,
its closed schema no longer matches the hydrated response: a JSON Schema
validator reports `additional properties '<subField>' not allowed`. Declare
`subField` as an `omitempty` field of the element struct (for `subField`
`"product"`, a `Product *ProductWire` field tagged `json:"product,omitempty"`)
and the element admits it.

**`FieldUnion`.** A closed `T` meets `apidoc.FieldUnion`'s rule on `T`'s own
keywords; see [`docs/apidoc.md` → Field unions](apidoc.md#field-unions).

## Known boundaries

- **The engine's `ref` tag passes through.** `ref:"X"` on a field (and
  `items.ref`, `additionalProperties.ref`) yields a `$ref` silently, with none
  of the `component` tag's checks: no name check, no conflict check, no guard
  against a value that already reflects to a component. The supported way to
  point a field at a named component is `component`; combining both on one
  field is an error. A `$ref` the engine did not produce (this tag, or one a
  Preparer writes) is wrapped as nullable only when the same call also reaches
  the named type, so the holder can reflect differently in two calls, which
  the huma bridge refuses as a re-registration.

## Conformance

This implementation passes `apidoc/reflectortest` in full
(`reflectortest.Run(t, &reflector.Reflector{})` is the module's own executable
specification). A custom `apidoc.Reflector` for another documentation stack
should pass the same harness; the harness and the interface contract are
documented with the `apidoc` module.
