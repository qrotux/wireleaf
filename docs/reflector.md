# reflector — the canonical Go-struct → IR reflector

## Overview

`github.com/qrotux/wireleaf/reflector` turns Go wire structs into typed
`apidoc` IR components. It is the canonical implementation of the
`apidoc.Reflector` interface — the one seam the doc core leaves open — and it
is a **separate Go module** (its own `go.mod`, nested in the repo), so its
dependencies never reach consumers of the zero-dependency core. Install it
explicitly:

```
go get github.com/qrotux/wireleaf/reflector
```

The reflector walks each type the way `encoding/json` writes it, through
[`jsonshape`](jsonshape.md): the fields `encoding/json` writes, in its order and
with its dominance rules, and the codec methods it calls at each position (see
"Positions and rules"). Schemas a type declares itself keep working through
swaggest/jsonschema-go's interfaces (`JSONSchema`, `PrepareJSONSchema`, `Enum`,
…), recognised by method set; nothing in the module imports jsonschema-go, and
its `go.mod` does not require it. The package's governing rule is **typed
ingress**: a standard JSON Schema keyword the IR does not model is an *error
naming the keyword*, never a silent drop. The single deliberate exception is
the typeless schema (see "Opaque fallback").

## Entry points

```go
type Reflector struct {
    // Nullability decides, per struct field, whether the field is required
    // and whether it admits null. nil means apidoc.DefaultNullability.
    Nullability apidoc.NullabilityPolicy

    // Marshalers acknowledges types the marshaler check reports, whatever the
    // report's label; keys are normalized through apidoc.DerefType, and a
    // pointer cycle such as type P *P, which the walk refuses wherever it meets one,
    // is skipped. Without an acknowledgement, ReflectComponents fails on every reachable type
    // whose schema may not match the bytes its codec methods write or read.
    Marshalers map[reflect.Type]bool

    // CloseObjects sets additionalProperties to false on every object schema
    // ReflectComponents returns that does not set it.
    CloseObjects bool

    // Substitutes describes each key type's wire form by another Go type;
    // keys are normalized through apidoc.DerefType.
    Substitutes map[reflect.Type]Substitute
}

// Substitute describes a type's wire form by another Go type.
type Substitute struct {
    // As is the type whose schema describes the wire form.
    As reflect.Type
    // Null reports that the type writes null by itself.
    Null bool
}

func (r *Reflector) ReflectComponents(types []reflect.Type, overrides map[reflect.Type]string) (map[string]*apidoc.IRNode, error)
func (r *Reflector) SubstituteOf(t reflect.Type) (Substitute, bool)

func Reflect[T any]() apidoc.Schema
func ReflectType(t reflect.Type) apidoc.Schema
func ComponentName(t reflect.Type) string
```

- **`ReflectComponents`** is the `apidoc.Reflector` method and the primary
  path. It renders every requested type into a named component, *plus* every
  auxiliary component reachable from it (nested structs, through slices, maps
  and pointers), deduped by name. The result depends on the set of types, never
  on their order: the roots are walked in one order, by package path, then by
  type spelling, then, for types declared inside different functions under
  one name, by their fields and method names, and when several fail, the
  error returned is the first in that order. Roots that share all of these
  keep the caller's order. Only struct types (possibly behind pointers) are
  accepted at the top level; anything else is an error, and so is a
  `Substitutes` key.
- **`Reflect[T]` / `ReflectType`** are one-type conveniences that run the same
  pipeline and return the *top-level* schema of `T` as an `apidoc.Schema`
  (nested structs still reflect to `$ref`s). Gotchas: the result goes through
  `apidoc.RawFragment`, so properties come out in **sorted-key order** and
  numbers decode as `float64` — not byte-identical to the emitter's output.
  A struct written as text (rule 6) returns its string schema
  (`{"type":"string"}`). Both **panic** on a non-struct `T` or a reflection
  failure: they are meant for registration and test time, never per-request.
  Reach for `ReflectComponents` when declaration order or exact numeric types
  matter.
  `T`'s own name may lie outside the component-name alphabet (`type Ünit`, a
  generic over it), since its schema is returned inline; a `T` that refers to
  itself (`type Ünit struct{ Kids []Ünit }`) still panics with the refusal
  `ReflectComponents` reports (see "Naming and collisions"). A nested type's
  name is checked as usual.
- **`ComponentName`** returns the component name of a type, after its
  pointers, when no `overrides` entry applies (see "Naming and collisions"),
  and `""` for an unnamed type or a pointer cycle (`type P *P`). It does not check the name: `type Ünit` gives
  `Ünit`, which `ReflectComponents` refuses. Code that keys components by Go
  type, such as the huma bridge, uses it to find the name a type is emitted
  under.
- **`SubstituteOf`** returns the substitute that describes `t` after its
  pointers: its `Substitutes` entry, else its row of the built-in table unless
  `t` declares its own schema (see "Substitutes"). It does not validate
  `Substitutes`, and a nil receiver has the built-in table only; a pointer
  cycle (`type P *P`) is looked up by the first named type on its cycle, not
  dereferenced. The huma bridge
  calls it to follow the reflector's substitutes.

The zero value `&reflector.Reflector{}` is ready to use and stateless between
calls. A declared schema is only read: an Exposer that returns a shared
`jsonschema.Schema` value finds it unchanged after any call.
`Marshalers` is described under "Marshaler check",
`Substitutes` under "Substitutes", `CloseObjects` under "Closed objects".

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
from a tag: a `required` or `nullable` tag is an error (see "Errors").
`Reflector.Nullability` is an `apidoc.NullabilityPolicy`
(`func(reflect.StructField) apidoc.Verdict`); `nil` means
`apidoc.DefaultNullability`:

| Field shape | Verdict | Document effect |
| --- | --- | --- |
| plain value, no omit option | `VerdictPlain` | in `required`, no null |
| `omitzero`, or `omitempty` on a kind `encoding/json` can find empty, other than below | `VerdictOptional` | not in `required`, no null |
| pointer or interface (`any`, `error`) without an omit option | `VerdictNull` | in `required`, admits null |
| slice or map (`[]byte` included) without an omit option and without a codec method of its own | `VerdictNull` | in `required`, admits null |
| `omitempty` / `omitzero` on an interface, whose typed nil is written as `null` | `VerdictOptionalNull` | not in `required`, admits null |
| `omitempty` / `omitzero` on a pointer to a pointer, interface, slice or map (`**T`, `*any`, `*[]T`, `*map[K]V`, `*json.RawMessage`), except a slice or map with `MarshalText` and neither `MarshalJSON` nor `MarshalJSONTo` | `VerdictOptionalNull` | not in `required`, admits null |

`omitempty` on a struct (`time.Time` included) or an array of positive length
omits nothing, so such a field takes the row for no omit option. An interface
field's `{}` admits null already and stays as it is; a typed schema admits it
in the canonical forms below (`` X any `json:"x" component:"Payload"` `` is
`anyOf[$ref Payload, {"type":"null","enum":[null]}]`, and a live template value `"x"` is
`{"type":["string","null"]}`). The exact
rules and the codec check's edges are in
[`docs/apidoc.md`](apidoc.md#nullability-of-wire-fields).

A field promoted through an embedded pointer anywhere on its path
(`struct{ *Base; A int }`, or a struct embedded by value in `*Base`) is
omitted with every other field of a nil pointer, so the reflector lifts the
policy's verdict, a custom policy's included and after a substitute's `Null`:
`VerdictPlain` becomes `VerdictOptional` and `VerdictNull` becomes
`VerdictOptionalNull`. A field shadowing a promoted one keeps its own verdict.

A field that is not addressable (see "Positions and rules": a field of a map
value, or of a value held in one by value) whose type is a slice or map with
pointer-receiver write methods only is written as `null` when nil, since
`encoding/json` calls none of them there, so the reflector lifts a
`VerdictPlain` to `VerdictNull`. An `omitempty` or `omitzero` field keeps the
policy's verdict, since `encoding/json` leaves the nil value out. A
Preparer's result gets the same lift.

The canonical null forms are `apidoc.Nullable`'s: a nullable scalar widens to
`{"type":["T","null"]}`; a nullable component reference becomes
`anyOf[$ref, {"type":"null","enum":[null]}]`, and a `doc` tag on a `*Struct` field lands on
the wrapper (`{"anyOf":[{"$ref":…},{"type":"null","enum":[null]}],"description":"…"}`). The keyword `nullable` is never emitted.
A nullable `oneOf` or `anyOf` gains a null arm unless one of its arms admits
null already, which under `oneOf` would then match null twice: an inline arm
with null among its types, a typeless object or array arm, a nested `oneOf` or
`anyOf` arm one of whose arms admits null (a reference widened to its
definition's null included), or a `$ref` arm to a definition that is null-only,
typeless, or a `oneOf` or `anyOf` admitting null through its arms. A cycle of
such unions through their arms admits no null of its own. `apidoc.Nullable`
reads inline arms only; the reflector reads a `$ref` arm by the definition it
names, judged against every component the call emits, wherever it widens a
union, for example at a pointer field or a pointer element, a Preparer's result
included. So an inline union `oneOf[$ref NullOnly, string]` held as `*T` stays
as it is in every reach order.

**Precedence gotcha:** at the *property* level the policy overrides an
Exposer's own declared null — the declared null type is stripped and re-derived
per field.

**Elements.** No field verdict reaches an array item or an
`additionalProperties` value, and a custom `NullabilityPolicy` governs fields
only. An element admits null wherever `encoding/json` writes `null` for a nil
one: its Go type is a pointer, an interface, or a slice or map (`[]byte`
included) without a codec method of its own, the same test that makes a field
`VerdictNull` under `apidoc.DefaultNullability`. `[]*string` items are
`{"type":["string","null"]}`, `[]*Leaf` items are
`{"anyOf":[{"$ref":…},{"type":"null","enum":[null]}]}`, `[][]string` items are
`{"type":["array","null"],…}` and `map[string][]byte` values are
`{"type":["string","null"],"contentEncoding":"base64"}`. An `any` element is `{}`,
which admits null already, unless a live value describes it; a named
interface's reference is wrapped. A named slice or map with `MarshalJSON` or
`MarshalText`, or on Go 1.27's default `encoding/json` `AppendText` or
`MarshalJSONTo`, stays non-null, as a field of it does, except where the element
is not addressable: a map value, or an array element reached from one by value,
is written by its value methods only, so a slice or map with pointer-receiver
methods alone admits null there (`map[string]Tags{"a": nil}` writes
`{"a":null}`). A substituted element is
tested on its key, not its `As`, as a field's verdict is. Inside a schema that
a type declares itself (`JSONSchema()` or `JSONSchemaBytes()` on a container
or a struct, value or pointer receiver), elements keep their declared
nullability at every depth, while the field policy still decides a declared
struct's own properties; the declaring type met as an element follows the
element rule itself, so `[]Decl` items admit null when `Decl` is a slice. A
`component`-tagged element that admits null becomes
`anyOf[$ref, {"type":"null","enum":[null]}]`. An
element's own declared null stands, written null-last. When a type whose own
schema (Exposer, RawExposer or Preparer) declares null next to another type in
`type` becomes a component definition — a non-trivial schema, such as one with
an enum — the definition carries no null, in every reach order. An item, a map
value, a combinator arm or a `not` that references it becomes
`anyOf[$ref, {"type":"null","enum":[null]}]`, while a property follows the policy: return
`apidoc.VerdictNull` from a custom policy to carry the declared null on a
field, which also makes it required (`apidoc.VerdictOptionalNull` carries it
without). A trivial declarer is inlined and keeps
its null as an element; one that declares null alone (`{"type":"null"}`)
keeps it on a property too, since null is all it admits, whatever the
policy's verdict; the verdict still decides `required`. An enum of nulls on
such a type restates it: `{"type":"null","enum":[null]}` reads as
`{"type":"null"}` with the same other keywords, so both spellings are inlined
or made a definition alike and written the same. A null-only declaration that a constraint keyword (`maxLength`, say)
makes a definition keeps it, and its references are not wrapped; a null declared through `anyOf` stays in the
definition. Two references are not wrapped: one written inside a type's own
declared schema, which belongs to that declaration (spell
`{"anyOf":[{"$ref":…},{"type":"null"}]}` there to admit null), and the arms of
a combinator that already has an arm admitting null, which would then match
null twice: any arm the nullable-union rule above counts, such as an inline
`{"type":"null"}` arm in either spelling, a typeless object or array arm (see
"Schema methods"), or a `$ref` arm to a null-only or typeless definition or to
a `oneOf` or `anyOf` definition admitting null through its arms, whether a
Preparer writes it or a `JSONSchemaOneOf`,
`JSONSchemaAnyOf` or `JSONSchemaAllOf` exposer returns it. A `$ref` a Preparer
writes is judged against every component the call emits, so neither the arm
that counts as null nor the widening of another arm depends on reach order
(field order, or the other roots). A type reached only as a root, and any
reference to the component from outside the reflector, see the definition
without null. A reference carries the null its component declares: the zero
value's declaration where the zero value builds the component, a template
value's where only templates reach the type. So a schema method that cannot
run on a zero value (it panics or fails there) still gives its references the
null a template declares, and a null that only the zero value declares does
not reach them. A
pointer template of a sub-schema exposer (`JSONSchemaOneOf` returning
`new(string)`) gets no null, because a template is not a wire element.

**Substitutes with `Null`.** A type whose substitute has `Null: true` (see
"Substitutes") writes `null` by itself, so it counts as a pointer the policy
cannot see. The policy is asked about the field as declared, with the key's
own Go type, and its verdict is then lifted: `VerdictPlain` becomes
`VerdictNull` and `VerdictOptional` becomes `VerdictOptionalNull`, while
required-ness stays the policy's, so an `omitempty` field of a kind
`omitempty` can omit stays optional.
Elements and map values of such a type admit null, as pointer elements do; a
combinator arm gets no lift. A Preparer on the enclosing struct receives the
schema without that null, and its result gets the null back. The lift lives in
the reflector only: a custom policy and the graph's `FieldVerdicts` still see
the key's own field. `Null` is not spelled `As: *T` because the two differ
under `omitempty`: `encoding/json` never omits a non-pointer struct, so such a
field still writes its `null` and is required and nullable, while a `*T` field
with `omitempty` is optional only, its nil omitted.

The built-in rows for database null types carry `Null`, and sqlc emits
`pgtype.Timestamptz`, `pgtype.UUID`, `pgtype.Numeric` and `pgtype.Date` for
`NOT NULL` columns too, so such a field reads `T|null` by default. To drop the
null, give the type a `Substitutes` entry without `Null` (it wins over the
row), or narrow the field with a `Set` delta.

## Positions and rules

A type is described as `encoding/json` writes it **at the position it is met**.
A codec method with a pointer receiver is called by `encoding/json` only on a
value reached through a pointer or on an addressable value, so the position
decides which write methods are visible:

| Position | Addressable | Null |
| --- | --- | --- |
| root, combinator arm, `not` template | assumed yes | none, or as declared |
| struct field | as its struct: assumed yes, no inside a map value | the policy's verdict |
| slice element | yes | the element rule |
| array element | as its container | the element rule |
| map value | no | the element rule |

A struct field is addressable only when `json.Marshal` receives a pointer; the
reflector assumes it does, for fields and roots alike, and the marshaler check
reports the types where that assumption matters (see "Marshaler check"). A
map value is not addressable, and neither is anything reached from it by
value: its struct fields, the fields promoted through a value embed, and
array elements, at any depth. A pointer makes what it points to addressable
again (a pointer field or element, an embedded pointer, `map[K]*T`), and a
slice element is always addressable.

A type with a substitute is replaced by its `As` at every position but a root,
before these rules, and `As` goes through them in its place: a `Substitutes`
entry always, a row of the built-in table only when `T` declares no schema of
its own (see "Substitutes").

For a type `T` at a position, with its pointers stripped, the first matching
rule decides:

0. **An interface type** is never the receiver of a schema method: `{}`.
1. **A declared schema** — `T` or `*T` has `JSONSchema` (Exposer) or
   `JSONSchemaBytes` (RawExposer) — is read as declared, at any pointer depth.
2. **swaggest's `jsonschema.Struct`** and **embed references** are refused (see
   "Errors").
3. **Well-known types:** `time.Time` → `{"type":"string","format":"date-time"}`,
   swaggest's `Date` → `{"type":"string","format":"date"}`, `[]byte` →
   `{"type":"string","contentEncoding":"base64"}`, `json.RawMessage` and an unnamed
   interface → `{}`, a uuid type (`google/uuid`, `gofrs/uuid`) → a `UUID`
   component `{"type":"string","format":"uuid","examples":[…]}`, `json.Number`
   → `{"type":"number"}`, the number it writes.
4. **A struct whose codec comes from an embedded non-struct type** → `{}` (see
   "What Go maps to what").
5. **A write method the position hides** (a pointer-receiver `MarshalJSON`,
   `MarshalText`, or on Go 1.27's default `encoding/json` `MarshalJSONTo` or
   `AppendText`, at a map value, or in an array or struct field held there by
   value) is ignored; `encoding/json` calls the next write method in its order
   (`MarshalJSONTo`, `MarshalJSON`, `AppendText`, `MarshalText`), and with no
   write method left `T` is walked from its kind or fields, as `encoding/json`
   writes it.
6. **A text marshaler** (`big.Float`, `net.IP`: a visible `MarshalText`, or on
   Go 1.27's default `encoding/json` a visible `AppendText`, and no JSON writer
   `encoding/json` calls there, see rule 8) is `{"type":"string"}`, the string
   it writes, at every position, a **struct requested as a root** included. Such
   a root is a string component, which `SchemaFor`, edge stitching, `FieldUnion`
   and `Set` refuse with their non-object errors. `UnmarshalText` plays no part:
   a type with `UnmarshalText` and no write method is walked from its kind or
   fields (rule 9), as `encoding/json` writes it, and the marshaler check
   reports it with label 4 unless it writes a JSON string itself (see "Marshaler
   check"). A non-struct type with `MarshalJSON`, `MarshalText` and
   `UnmarshalText` (the `type Status int` enum pattern) follows rule 8. Legacy
   `encoding/json` (`GOEXPERIMENT=nojsonv2`) never calls `AppendText`: a type
   with only that write method is its Go shape there (a `[4]byte` an array of 4
   integers, a nil named slice `null`), and the method alone is never reported.
7. **`math/big.Int`** with a visible `MarshalJSON` is `{"type":"integer"}`, the
   number it writes, with no `format`, since it is unbounded. Where rule 5
   hides its methods (a map value, or a field held in one by value) it is the
   object of its fields, `{"type":"object"}`. `decimal.Decimal` is a string by
   its built-in row (see "Substitutes").
8. **A JSON marshaler** (a visible `MarshalJSON`, or on Go 1.27's default
   `encoding/json` a visible `MarshalJSONTo`, which it calls first, over a
   `MarshalText` too) is described by its Go shape, rule 9 without its own write
   methods, and the marshaler check reports it: a named byte slice is the base64
   string, unless its element writes itself. A scalar one whose
   `Enum()`/`NamedEnum()` values include one its kind's JSON type does not
   admit takes the one JSON type the values share (`type Color int` listing
   `"red","green"` is `{"type":"string","enum":["red","green"]}`) and is not
   reported as a `json.Marshaler` (see "Marshaler check"); values of several
   JSON types are an error (see "Flipped nodes" and "Errors").
9. **The kind walk:** a struct is an object, a slice or array an array, a map
   an object with `additionalProperties`, a scalar its JSON type.

After rules 5 to 9, the one-level schema methods apply at any pointer depth.
They are called in this order, and the first that fails is the one reported:
the oneOf/anyOf/allOf/not exposers (an If/Then/Else exposer is refused there),
`Enum`/`NamedEnum`, `Description`, `Title`, then the Preparer last. Arms
replace the walked shape, an integer kind's `format` and bounds included, and
an `Enum`/`NamedEnum` beside them is refused (see "Errors"); the Preparer sees
the result.

A map value whose schema differs from `T`'s definition because rule 5 hides a
write method there, on `T` or on a value `T` holds by value, is inlined with
that schema, never `$ref T`: `PT` (a struct with a pointer `MarshalText`) is an
inline object as a map value, a type with a pointer `MarshalJSON` and a value
`MarshalText` an inline string, and `struct{ P PT }` as a map value an inline
object whose `P` is the object of `PT`'s fields. A type met only where it is
not addressable, whose form there holds itself again inside a map value, has
that form as its definition, built once, and every such reach refers to it. A
value an interface holds by value in a template is not addressable either, so
a type met only there and where it is not addressable has its form there as
its definition, and a map value of the same form refers to it. A
type that also has a reach at a root, a field, a slice element, a pointer or a
template value has its form there as its definition, and its map-value form is
inline at each map value. That inline form may hold the type again only
through a reference to another type's component (`type A struct{ P PT; M
map[string]B }` and `type B struct{ A A }`, with `A` also a root: `B`'s
definition is its map-value form, which holds `A`'s map-value form inline,
and `A`'s map values refer to `B`; with `A` also held in another type's map
values and `B` held by value in a template value, the walk refuses the
shape, see "Known boundaries"). Holding it again
inline, through its own fields, arrays, slices of maps or another type's
inline form, is an error (see "Errors"): the nested map value has no
component to refer to. An `InlineJSONSchema()` type on that way becomes a
component instead (see "Schema methods").

A field's tags are judged against the form written where the field is: a
struct met only where it is not addressable (map values, or values an
interface holds by value in a template) is checked in that form, so a
`minItems` tag on a field of such a slice type applies, while its
definition, which no reach takes, does not fail the call, whatever fails it
there (a tag, an `Enum`, a schema method). A struct that also has an
addressable reach is checked in both forms, and so is a struct that does not
hold itself again and is met both in map values and in a template value (see
"Known boundaries").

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
  as the struct's declared schema. A struct whose JSON codec (`json.Marshaler`,
  `json.Unmarshaler`, or on Go 1.27's default `encoding/json` `MarshalJSONTo`
  or `UnmarshalJSONFrom`, on the struct or its pointer) comes from an embedded
  non-struct type, directly or through embedded structs, reflects as `{}`:
  `encoding/json` reads or writes
  the whole struct through that codec, so its fields do not describe both
  directions (`struct{ json.RawMessage }`, a struct embedding a slice or scalar
  type with its own `MarshalJSON` or `UnmarshalJSON`). A `Set` delta, graph edge
  stitching and `FieldUnion` fail on it, since they need an object, and
  components reached only through it are not emitted. For a precise schema give
  the struct `JSONSchemaBytes` or `JSONSchema`, which wins over this rule; a
  Preparer on it is not applied. A struct that declares its own codec next to
  embeds without one keeps the marshaler rule of "Marshaler check".
- **The `embed` option** (`json:",embed"`) follows the linked
  `encoding/json`. Go 1.27's default, backed by `encoding/json/v2`, writes the
  field's members in place: a struct's fields become properties of the parent,
  with the usual dominance, and a string-keyed map or a `json.RawMessage`
  makes the parent's `additionalProperties` the map value's schema or `{}`.
  `CloseObjects` leaves that `additionalProperties` as it is, and a
  `component` tag on the map replaces it with the `$ref`, as it replaces a map
  property's values. A map's `additionalProperties.` tags constrain its
  values; a dialect keyword or a value key (`enum`, `default`, `const`,
  `example`, `examples`, `doc`) that names no node is an error: one without a
  prefix (the field has no node of its own), one under `items.`, and on a
  `json.RawMessage` one under `additionalProperties.` (see "Errors"). The legacy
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
- **Integer kinds → `integer`** with their OpenAPI Format Registry `format`
  and the range `encoding/json` decodes into them: `int8` is
  `{"type":"integer","minimum":-128,"maximum":127,"format":"int8"}`, `int16`
  and `int32` likewise, `uint8`, `uint16` and `uint32` run from `0` to their
  maximum, `int64` is `{"type":"integer","format":"int64"}` and `uint64`
  `{"type":"integer","minimum":0,"format":"uint64"}`; `int` and `uint` follow
  the platform's word size. A 64-bit kind has no other bound, since its
  maximum is not exact as a `float64`. A bound tag (`minimum`, `maximum`,
  `exclusiveMinimum`, `exclusiveMaximum`, at any prefix) replaces the derived
  value when it lies within the kind's range: an integer literal is judged
  exactly by its text, a fraction or exponent form by its `float64`. An
  exclusive bound may sit one outside the range, so `exclusiveMaximum:"128"`
  and `exclusiveMinimum:"-129"` are accepted on an `int8`,
  `exclusiveMinimum:"-1"` on a `uint8`, and `exclusiveMaximum:"129"` on an
  `int8` is refused. A bound whose `float64`, the number the document writes,
  lies past that range is not written, as the kind's own 64-bit maximum is
  not: `maximum:"9223372036854775807"` on an `int64` and
  `maximum:"18446744073709551615"` on a `uint64` round up to `2^63` and `2^64`
  and leave no `maximum`. An exclusive bound one outside the range adds
  nothing to it and is written only where its `float64` is exact:
  `exclusiveMaximum:"9223372036854775808"` on an `int64` writes `2^63` and
  `exclusiveMaximum:"128"` on an `int8` writes `128`, while
  `exclusiveMinimum:"-9223372036854775809"` on an `int64`, which would round
  to `-2^63` and shut the minimum out, is not written. On a node written as an
  integer only, a `format` tag must name a Format Registry integer format
  whose range lies within the kind's: `int32` or `double-int` on an `int64`,
  `uint16` on a `uint32`. `email`, a wider format (`int64` on an `int8`), a
  signed one on an unsigned kind and `-`, which would clear the derived
  format, are refused. A narrower format replaces the derived bounds with its
  own range, as its kind would derive them: `format:"uint16"` on an `int32`
  gives `"minimum":0,"maximum":65535`, `format:"double-int"` on an `int64`
  gives `±9007199254740991`, and a 64-bit format keeps the 64-bit rule. A
  bound tag beside it replaces the derived value as before and is held to the
  format's range: `format:"uint16" maximum:"70000"` on an `int32` is refused
  as out of range for `uint16`. On a field written as a `$ref` the format sits
  beside the reference, whose definition keeps its own bounds, and a `ref` tag
  drops the format's bounds as it drops the kind's. A named integer type
  (`type ID int64`, `type Level uint8`) stays inline: its kind's `format` and
  bounds count as annotations, while the same keywords in a declared schema
  make the type a definition. An integer type with an `Enum()` method keeps
  them next to its `enum`: `type Col uint16` listing `1` and `2` is the
  definition
  `{"type":"integer","enum":[1,2],"minimum":0,"maximum":65535,"format":"uint16"}`.
- **Slices and arrays → array nodes** with an `items` schema for the element
  type. A slice of a `uint8`-kind element with no write method `encoding/json`
  calls on it or its pointer (`type Blob []byte`, `[]MyByte`), and no text
  writer of its own at that position (rule 6), is
  `{"type":"string","contentEncoding":"base64"}`, the string `encoding/json`
  writes, a JSON marshaler's Go shape included (rule 8).
  `[N]byte` stays an array of numbers. An array `[N]T` has the exact length
  `encoding/json` writes, `minItems` and `maxItems` both `N`, a pointer to it
  and a nested array included: `[2][3]int` is
  `{"type":"array","minItems":2,"maxItems":2,"items":{"type":"array","minItems":3,"maxItems":3,…}}`.
  `[0]T` has `maxItems: 0` and no `minItems`, as any zero lower bound. A
  `minItems` or `maxItems` tag on the array, the field's own (beside the
  `$ref` of a named array type included) or under an
  `items.`/`additionalProperties.` prefix, must equal `N`; any other value is an
  error (see "Errors"). The length goes with the walked shape where
  `JSONSchemaOneOf`/`AnyOf`/`AllOf` arms replace it, and where a Preparer
  moves the type off `array`.
- **Maps → object nodes** with `additionalProperties` set to the value type's
  schema at a map-value position. The key must be one `encoding/json` encodes:
  a string or integer kind, or a type with a value `MarshalText` (`AppendText`
  too on Go 1.27's default); any other key is an error.
- **Pointers** deref transparently for shape; a pointer field's nullability is
  a policy question, and a pointer element's follows the element rule (above).
- **Nested structs → `$ref`s** to auxiliary components emitted alongside the
  tops.
- **`time.Time` → `{"type":"string","format":"date-time"}`**, inline — never a
  component of its own.
- **Substituted types → their `As`.** A type with a `Substitutes` entry, or a
  library type the built-in table lists (`pgtype.Text`, `uuid.NullUUID`,
  `null.String`, …), is described by its substitute's `As` Go type, at every
  reach but a root; see "Substitutes".
- **`interface{}` / `json.RawMessage`** are typeless → Opaque (below).
- **`chan`, `func`, `complex`, `unsafe.Pointer`, `uintptr`** are an error:
  `reflector: <path>: type <T> is not supported by encoding/json`.
- **The `string` option** (`json:",string"`) makes the property
  `{"type":"string"}`. `enum`, `const`, `default` and `example`/`examples`
  values, from the tags and from the type's `Enum()`/`NamedEnum()`, are
  re-encoded as the JSON text of the value (`1` becomes `"1"`), a
  `NamedEnum()`'s names written beside its values as `x-enum-names`; an `enum`
  tag on the field replaces the type's values, names included. The type's `Title()` and
  `Description()` are carried, a `title` or `description` tag winning over
  them. A type with a method that describes the unquoted value is an error
  there: a declared schema (`JSONSchema`, `JSONSchemaBytes`), a Preparer,
  sub-schema arms, `JSONSchemaNot`, `JSONSchemaIf`/`Then`/`Else`; so is an
  `Enum()` beside arms or one returning no values, as at every other reach of
  the type (see "Errors"). A named type that would otherwise be a definition
  is inlined there. A validation tag
  (`minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf`,
  `minLength`, `maxLength`, `pattern`, `format`) is an error (see "Errors").
  On a type with a `MarshalJSON` or `MarshalText` `encoding/json` ignores the
  option (see [jsonshape.md](jsonshape.md)), so the field keeps that type's
  node, a flipped one included.
- **Constraint tags** follow swaggest's tag dialect and land in the IR's typed
  fields: `minimum`/`maximum`, `minLength`/`maxLength`/`pattern`, `format`,
  `title`/`description`, `enum:"a,b"` (an enum tag yields a `KindEnum` node;
  an enum without a type is an error; a named slice or map whose `Enum()`
  values are of another JSON type is a reflection error; put the values on
  the elements with `items.enum` / `additionalProperties.enum`; an
  `Enum()`/`NamedEnum()` value a scalar's node does not admit, or one outside
  the Go kind's range as a tag's value is judged, is a reflection error too,
  unless rule 8 types the node by those values), plus `const`,
  `default`, `examples`, `readOnly`/`writeOnly`/`deprecated`, item/property
  counts, `uniqueItems`, `contentEncoding`/`contentMediaType`. Each tag is
  judged by the JSON type its node is written as: a constraint keyword of
  another type, a `default`, `const`, `example`, `examples` or `enum` value of
  another type or a text no type of the node reads (`NaN` and `Inf` among
  them), or an integer value outside the Go kind's range or a number beyond a
  `float32` or `float64`, a number keyword's (`maximum:"1e400"`) included, is
  an error (see "Flipped nodes" for the table of
  keywords and types). So is a count (`minLength`, `maxLength`, `minItems`,
  `maxItems`, `minProperties`, `maxProperties`) below zero or a `multipleOf`
  at or below zero, which JSON Schema forbids; a `multipleOf`, `minimum`,
  `maximum`, `exclusiveMinimum` or `exclusiveMaximum` that is `NaN` or
  infinite, which JSON cannot write; an `enum:"[]"`, which admits no value
  where JSON Schema expects at least one; an `enum:"null"` on a node that
  writes no string, a bare null rather than a list (a string node reads it as
  the comma list `["null"]`); an `examples` tag
  that is JSON but not an array (`examples:"5"`, `examples:"null"`), that is
  an empty array (`examples:"[]"`), or that is an array with whitespace around
  it (`examples:" [1]"`), as a JSON-array `enum` is refused; and a `default`,
  `const` or `example` text with surrounding whitespace on a node that writes
  no string (`default:" 5"` on an `int`), which a string node keeps as
  written. A number keyword written as `-0` is written as `0`. An `enum` tag that is a JSON array is
  taken as written, its values checked so; otherwise each part of its comma list, untrimmed (`enum:"1, 2"`
  on an `int` refuses `" 2"`), is parsed by the node's JSON type: a string as
  written, an integer by `strconv.ParseInt`/`ParseUint` in the range of the Go
  kind (any integer where the Go type has no integer kind, such as `big.Int`,
  one beyond 64 bits kept exactly, as in the JSON array form), a number by
  `strconv.ParseFloat` at the kind's size, a boolean by `strconv.ParseBool`.
  Two values JSON writes alike are an error in either form (`enum:"1,true"`
  on a `*bool`, `enum:"1,01"` on an `int`). A JSON array whose text starts
  or ends with whitespace (`enum:" [1,2]"`) is an error, as the comma list
  keeps that whitespace in a value (`enum:"a,b "` on a `string` gives
  `["a","b "]`).
  An array or object node takes only the JSON array form (`enum:"[[1,2]]"` on
  `[]int`); its error on a comma list, or on a JSON array whose every value the
  elements read (`enum:"[1,2]"` on `[]int`), points to the key that reaches
  its elements (`items.enum`, `additionalProperties.enum`, `items.items.enum`
  under `items.`) when they read the refused part. A pointer adds null to the values, so `*int`
  with `enum:"1,2"` is
  `{"type":["integer","null"],"enum":[1,2,null],"format":"int64"}`, and
  `Level`, written as a string, gives `["1","2"]`. An `enum` tag on a field or
  element written as a `$ref`, by its type or by a `ref` tag, is an error: the
  definition's own values stand. `x-…` keys go into IR Extensions as
  declared: an extension value is data, so a `$ref` inside it is neither
  rewritten nor checked; a non-`x-` unmatched key is an error.
  `doc:"…"` is accepted as an alias of `description:"…"` (huma's dialect), so
  wire types, bodies and input structs share one tag; both present with
  different text is a reflection error, at any prefix (`items.doc` beside
  `items.description`). Under `items.` or `additionalProperties.`, at any
  depth, `default`, `const`, `example`, `examples` and `doc` apply to the
  element as a field's apply to the field, in the same order, judged by the
  element's JSON types, its Go kind's range and whether it admits null:
  `items.default:"5"` on a `[]int` gives
  `"items":{"type":"integer","format":"int64","default":5}`, and
  `items.example:"null"` is written on a `[]*int` and refused on a `[]int`.

A `required` or `nullable` tag is refused at any prefix (`items.nullable`,
`additionalProperties.required`) and with any value, on every field whose tags
are read, a blank `_` field and an embed field included: the policy decides
both.
`additionalProperties: false` is never synthesized for structs unless
`CloseObjects` is set (see "Closed objects" and the README "Boundaries"
section).

### The `component` tag

`component:"Name"` replaces a field's plain value with a `$ref` to the
component `Name` — one you register yourself, typically an
`apidoc.StringEnum`. The reflector does not check that the component exists:
an unknown name or a typo surfaces in `Components.Verify`
(`apidoc: 1 unresolved $ref(s): <Owner> -> <Name>`).

**What is replaced** follows the field's schema, not only its Go kind: the
items of a slice or array described as an array, else the values of a map
(of an embed-option map, the parent's `additionalProperties`), else the
property itself. `json.RawMessage` and `[]byte` reflect without
`items`, so they are replaced whole; pointers are transparent. Unprefixed container tags
(`minItems`, `maxItems`, `uniqueItems`, `const`, …) stay on the array or map.

| Field | Property |
| --- | --- |
| `S string` `` `json:"s" component:"MessageState" doc:"the state"` `` | `{"$ref":"#/components/schemas/MessageState","description":"the state"}` |
| `P *string` `` `json:"p" component:"MessageState"` `` | `{"anyOf":[{"$ref":"#/components/schemas/MessageState"},{"type":"null","enum":[null]}]}` |
| `L []string` `` `json:"l" component:"TagKind" minItems:"1"` `` | `{"type":"array","minItems":1,"items":{"$ref":"#/components/schemas/TagKind"}}` |
| `LP []*string` `` `json:"lp" component:"TagKind"` `` | `{"type":"array","items":{"anyOf":[{"$ref":"#/components/schemas/TagKind"},{"type":"null","enum":[null]}]}}` |
| `M map[string]string` `` `json:"m" component:"V"` `` | `{"type":"object","additionalProperties":{"$ref":"#/components/schemas/V"}}` |

**What survives** is the target's metadata: `title`, `description` (`doc`
included), `deprecated`, `readOnly`, `writeOnly`, `default` and `examples` move
onto the `$ref` (`items.description`, `items.doc`, `items.default`, `items.example` and `items.examples` onto an element's `$ref`). On a property,
`required` and null stay the policy's verdict, and a nullable reference carries
its annotations on the `anyOf` wrapper (see "Nullability"). No verdict reaches
an element or a map value: one that admits null by the element rule (a
pointer `[]*string`, or a nil-able `[][]string`; see "Nullability"), or one
whose schema admits null (null among its types, a typeless object or array,
or a `oneOf`/`anyOf` arm that does), becomes `anyOf[$ref, {"type":"null","enum":[null]}]`, annotations
on the wrapper.

**Errors.** The first three are checked on a tagged field, in this order; the
fourth guards embedded structs:

1. `reflector: <path>: component tag: apidoc: invalid component name "…": want ^[a-zA-Z0-9._-]+$` —
   an empty value or a character outside the OpenAPI component-key alphabet
   (a full `#/components/schemas/X` pointer, say); the check is
   `apidoc.ValidateComponentName` and the error wraps
   `apidoc.ErrInvalidComponentName`.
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
   a keyword the reflector derives from the type (`format`, `minimum` and
   `maximum` of an integer kind, `minItems` and `maxItems` of an array,
   `format` of `time.Time`, `contentEncoding` of
   `[]byte`) is replaced silently — that is what the tag is for.
3. `reflector: <path>: component tag on a value that reflects to component "…"; the tag replaces plain values only` —
   the target already holds a `$ref`: a named struct, a named slice or map
   (`type Tags []string`), `[]Inner`, `map[string]Inner`, a type with a
   non-trivial schema of its own. Replacing it would leave that component an
   orphan in the output; name the type through `overrides` instead. Only a
   `$ref` at a schema position counts: a `$ref` object in a `default` or
   another data value is a plain value.
4. `reflector: <path>: component tag on an embedded struct that is flattened; tag its fields instead` —
   a flattened embed's fields take its place, so the tag has no value to
   replace.

The dialect's own `ref` tag is not this mechanism; see "Known boundaries".

## Errors

Every error of the form `reflector: <path>: …`, `<path>` a walk path or
`<pkg.Type>` for a root type, is a `*reflector.PathError` with that location
as `Path` and the rest of the message as the wrapped `Err`. `errors.As` finds
it inside the `reflector: reflecting <Root>: …` wrapper too, where `Path` is
the trail from that root (`a` for a doc and description disagreement on its
field `a`), and `errors.Is` reaches what `Err` wraps, such as
`apidoc.ErrInvalidComponentName`.

Besides the `component` tag's errors and the rejected constructs below, each
of these is `reflector: <path>: …`, with its caller fix:

| Input | Error | Fix |
| --- | --- | --- |
| an `items.*` or `additionalProperties.*` tag, a value tag such as `items.default` or `items.doc` included, on a field whose type is a named slice or map that becomes a definition (`type Tags []string`), or whose element or value is one (`[]Leaf`, `map[string]Leaf`, `Leaf` a struct); behind two pointers, or inside a tagged unexported embed, the element is retried inline as a field is, also when its type has `Description()` beside `Enum()`, and a tag the inline node refuses reports that error instead (`[]**E` with `items.maxLength:"3"`, `E` a named integer type, gives the "does not apply to an integer" error); the inline element keeps the type's `Enum()`/`NamedEnum()` values, null added where the element admits it, unless an `enum` tag under its prefix replaces them, the type has sub-schema arms (`JSONSchemaOneOf`, `JSONSchemaAnyOf`, `JSONSchemaAllOf`) or a Preparer, which may replace them, so the type's definition does not settle them, or the type is flipped (see "Flipped nodes"), and a tag beside them is written, not judged by them (`[]**E` with `items.maximum:"1"`, `E`'s `Enum()` returning `1` and `2`, writes `"enum":[1,2,null]` and `"maximum":1`) | `tag <k> would constrain the shared definition <Name>; put the constraint on <Name> itself` | constrain `<Name>` itself |
| a validation tag on a `,string` field | `tag <k> cannot constrain a ,string field: the value is written as a JSON string` | drop the tag or the option |
| a `,string` field of a type with a declared schema (`JSONSchema`, `JSONSchemaBytes`), a `PrepareJSONSchema`, a sub-schema arms method, `JSONSchemaNot` or `JSONSchemaIf`/`Then`/`Else`, each describing the unquoted value, not the JSON string the field is written as | `option ,string writes <pkg.Type> as a JSON string, which <pkg.Type>.<Method> does not describe; drop the ,string option or the method`, `<Method>` the first of those in that order | drop the `,string` option, or the method |
| a json tag name the legacy `encoding/json` rejects (`json:"it's"`), on any field `encoding/json` considers, embeds included | `json tag name "<name>" is not portable across encoding/json implementations; rename the field's tag` | a valid tag name |
| swaggest's `jsonschema.Struct`, plain or embedded | `jsonschema.Struct is not supported; declare a named Go type` | a named Go type |
| an embed reference: an untagged embedded struct with `refer:"true"`, or whose type has `ReferEmbedded()` | `embed references (refer) are not supported` | drop the marker |
| a map key `encoding/json` cannot encode (`bool`, `float64`) | `map key type <K> is not encodable by encoding/json` | a string or integer key, or a key type with `MarshalText` |
| a requested root, a field `encoding/json` writes, or a template value or `As`, whose type reaches itself through pointers and unnamed slices, arrays or maps only, so that every named type on the cycle is a pointer, which has nothing to define (`type P *P`, `type Q *[]Q`, `type R *map[string]R`, `type A *[2]A`), itself or as an element or map value (`[]Q`, `map[string]Q`); a field's path is the field's, also when the cycle starts in its elements, a template value's or an `As`'s that of the pointer met (`Holder.v.items` for an `As` of `[]Q`), a root's the root type; such a root is refused before the walk, ahead of any other root's error, and of several the error names the first by package path and spelling; `Reflect` and `ReflectType` panic with it; `<pkg.Type>` is the first named type on the cycle | `<pkg.Type> reaches itself through pointers and unnamed slices, arrays or maps only, so no component cuts its recursion; hold the recursive part in a named struct type, such as type T struct{ Items []T }, or make a named slice or map the recursive element` | a named struct type holding the recursive part (`type T struct{ Items []T }`), or a named slice or map as the recursive element (`type L []L`), whose component cuts the recursion with a `$ref` |
| a `,embed` field the legacy `encoding/json` would nest (see "What Go maps to what") | `option ,embed is not supported by this encoding/json; build with Go 1.27 or drop the option` | build with Go 1.27, or drop the option |
| a constraint tag of a JSON type the node is not written as (see "Flipped nodes"): `maxLength` on an `int`, `minimum` on a text marshaler written as a string, `minimum` on a blank `_` field configuring an object, any constraint tag on a node typed exactly null (`maxLength` on a field, `items.minimum` on a `[]T` or `additionalProperties.maximum` on a `map[string]T`, `T` a type declaring `{"type":"null"}`, gives `does not apply to null`); or a key under `items.`/`additionalProperties.` where the node has no such element (`items.pattern` or `items.default` on a `string`, `items.maxLength` or `additionalProperties.default` on a field of such a `T`); on an array or map whose elements take the keyword (`pattern` on a `[]string`, `maxLength` on a `map[string]string`) the error ends with `; put it on the elements with items.<k>` or `additionalProperties.<k>`, the prefix as written before it | `tag <k> does not apply to <an integer>, the JSON type the field is written as` | drop the tag, or constrain what the field writes |
| a `default`, `const`, `example`, `examples` or `enum` value of another JSON type than the node is written as, or a text no type of the node reads: `default:"5.5"` or `default:"abc"` on an `int`, `default:"NaN"` on a `float64`, also with the `,string` option, whose value is read by the kind before it is quoted; a text with surrounding whitespace on a node that writes no string (`default:" 5"` on an `int`, `example:" true"` on a `bool`); a JSON `null` where the field or element admits none: `default:"null"` or `example:"null"` on an `int`, or on a `*int` under a policy returning `VerdictPlain`, `items.example:"null"` on a `[]int`, a `null` in `examples:"[1,null]"` or `enum:"[1,null]"` on an `int`, in `items.enum:"[1,null]"` on a `[]int` or in `additionalProperties.enum` on a `map[string]int`, the element admitting null as it would be written (`[]*int`, an element under a `Null` substitute); a value other than `null` on a node typed exactly null, a field, element or map value of a type declaring `{"type":"null"}` (`items.default:"5"` or `items.enum:"[5]"` on a `[]T`, `T` such a type, gives `value 5 is not null`); an `enum` part `x` on an `int`; a comma list or a JSON array on an array or map, whose error, when the elements read the refused part or every listed value (`enum:"1"` or `enum:"[1,2]"` on a `[]int`, not `enum:"x"` on a `[]bool` or `enum:"[1,\"x\"]"` on a `[]int`), ends with `; put the values on the elements with items.enum` or `additionalProperties.enum`, the prefix as written before it (`items.items.enum` for an `items.enum` on a `[][]int`) | `tag <k> value <v> is not <an integer>, the JSON type the field is written as` | a value of that type, or the values on the elements |
| a `minItems` or `maxItems` tag other than `N` on a Go array `[N]T`, the field's own or under an element prefix (`maxItems:"5"` on a `[3]int` or on a field of `type Arr [3]int`, `items.minItems:"1"` on a `[][3]int`); `encoding/json` writes every element | `tag <k> <v> contradicts the fixed length <N> of <[3]int>` | drop the tag, or a tag equal to `N` |
| a `default` or `const` that reads as JSON `null` on a typed field whose verdict admits null (`*int` with `default:"null"`, a field under a `Null` substitute), on an element that admits null (`items.default:"null"` on a `[]*int`), on a node typed exactly null (`default:"null"` on a field, `items.const:"null"` on a `[]T`, or `additionalProperties.default:"null"` on a `map[string]T`, `T` a type declaring `{"type":"null"}`), or on a node with no type (`any`, `json.RawMessage`) | `tag <k> value null is not supported: a null default or const cannot be written; drop the tag` | drop the tag; `example:"null"` there is written as `"examples":[null]` |
| on an `,embed` field (Go 1.27), a dialect keyword or `enum`, `default`, `const`, `example`, `examples` or `doc` that names no node: without a prefix (`minProperties`, `description`), under `items.`, or on a `json.RawMessage` under `additionalProperties.` | `tag <k> reaches no schema: encoding/json writes an ,embed field's members in place of the field; constrain the values with additionalProperties. keys, or the object with a blank _ field` | a map's values take `additionalProperties.<k>`, the parent object a blank `_` field's keywords; otherwise drop the tag |
| on a blank `_` field, `default`, `const`, `enum`, `doc` or any key under `items.` or `additionalProperties.` | `tag <k> is not read on a blank _ field, which sets the object's own keywords; <fix>`, `<fix>` being `use description` for `doc`, `put it on a field` for `default`, `const` and `enum`, and `put it on the slice or map field it constrains` for a key under `items.` or `additionalProperties.` | the fix the error names, or drop the tag |
| an integer value outside the range of the field's or element's sized Go integer kind (`default:"300"` on an `int8`, `items.default:"300"` on a `[]int8`, `enum:"1,-2"` on a `uint8`), or a number beyond a `float32` (`default:"1e39"`, `enum:"1e39"`) or a `float64` (`default:"1e400"`, named by the field's float kind); a `multipleOf`, `minimum`, `maximum`, `exclusiveMinimum` or `exclusiveMaximum` tag at any prefix beyond a `float64` (`maximum:"1e400"`, `items.multipleOf:"1e400"`), on a node that takes the keyword, named by the Go integer kind (or the integer `format` tag beside it) on a node that writes an integer, else `float64` | `tag <k> value <v> is out of range for <int8>` | a value in range |
| an `enum` tag, at any prefix, comma list or JSON array, listing two values JSON writes alike (`enum:"1,true"` on a `*bool`, `enum:"1,01"` on an `int`, `enum:"1,1.0"` or `enum:"0,-0"` on a `float64`, `items.enum:"t,true"` on a `[]bool`) | `tag <k> lists <v> twice`, `<v>` the value as JSON text, `-0` written as `0` | list each value once |
| an `enum` or `examples` tag, at any prefix, that is an empty JSON array (`enum:"[]"`, `items.enum:"[]"`, `examples:"[]"`), or an `enum` that is JSON `null` on a node with no type | `tag <k> lists no values` | list at least one value, or drop the tag |
| an `enum` tag, at any prefix, that is JSON `null` on a typed node that writes no string (`enum:"null"` on an `int`, `items.enum:"null"` on a `[]int`); a node that writes a string reads it as the comma list `["null"]` | `tag <k> value null is a bare null, not a list; write the values as a JSON array` | the values as a JSON array (`enum:"[1,null]"` on a `*int`, `enum:"[null]"` on a node typed exactly null) |
| an `enum` or `examples` tag, at any prefix, that is a JSON array with JSON whitespace (space, tab, CR, LF) before or after it (`enum:" [1,2]"`, `enum:"[1,2] "`, `items.enum:" [1]"`, `enum:" [\"a\"]"` on a `string`, `examples:" [1]"`); whitespace inside the array is kept (`enum:"[1, 2]"`, `examples:"[1, 2]"`), and a comma list keeps its parts as written (`enum:"a,b "` on a `string` gives `["a","b "]`) | `tag <k> value "<v>" has surrounding spaces; write the list without them`, `<v>` the tag's text | the list without the surrounding whitespace |
| an `examples` tag, at any prefix, whose text is JSON but not an array (`examples:"null"`, `examples:"5"`, `items.examples:"{}"`); a text that is not JSON keeps the dialect's parse error (`failed to parse examples: …`) | `tag <k> value <v> is not a JSON array; examples takes a JSON array of values`, `<v>` the tag's text | a JSON array (`examples:"[5]"`) |
| a `minLength`, `maxLength`, `minItems`, `maxItems`, `minProperties` or `maxProperties` tag at any prefix below zero (`minLength:"-1"`, `items.minLength:"-1"` on a `[]string`); a `minItems` or `maxItems` on a Go array takes the fixed length error instead | `tag <k> value <v> is negative; a count takes a non-negative integer`, `<v>` the tag's text | a count of zero or more |
| a `multipleOf` tag at any prefix at or below zero (`multipleOf:"0"`, `multipleOf:"-2"`) | `tag <k> value <v> is not positive`, `<v>` the tag's text | a divisor above zero |
| a `multipleOf`, `minimum`, `maximum`, `exclusiveMinimum` or `exclusiveMaximum` tag at any prefix that names `NaN` or an infinity (`maximum:"NaN"`, `items.multipleOf:"Inf"`), on a node that takes the keyword; on an `int8` this error comes before the range error, and a number beyond a `float64` (`1e400`) is the range error | `tag <k> value <v> is not a finite number`, `<v>` the tag's text | a finite number, or no tag |
| a `minimum`, `maximum`, `exclusiveMinimum` or `exclusiveMaximum` tag at any prefix, on a node that writes an integer, outside the range of the Go integer kind it describes, or of the integer `format` tag beside it (`format:"uint16" maximum:"70000"` on an `int32`, named `uint16`), an integer literal judged exactly by its text and a fraction or exponent form by its `float64`; an exclusive bound may sit one outside the range (`maximum:"1000"` or `exclusiveMaximum:"129"` on an `int8`, `items.minimum:"-1"` on a `[]uint16`, `exclusiveMinimum:"-2"` on a `uint16`, `maximum:"1e19"` on an `int64`) | `tag <k> value <v> is out of range for <int8>`, `<v>` the tag's text | a bound in range, or none: the kind's own range is derived |
| a `format` tag at any prefix, on a node written as an integer only, that names no OpenAPI Format Registry integer format within the range of the Go integer kind it describes (`email`, `int64` on an `int8`, `int8` on a `uint8`, `-`) | `tag <k> value "<v>" is not an integer format within the range of <int8>; use <int8>` | a format the error lists, or none: the kind's own format is derived |
| a `required` tag at any prefix (`required`, `items.required`, `additionalProperties.required`), with any value | `tag <k> is not read: a property is required unless encoding/json may omit it; use the json omitempty or omitzero option` | drop the tag; an omit option makes the field optional |
| a `nullable` tag at any prefix (`nullable`, `items.nullable`, `additionalProperties.nullable`), with any value | `tag <k> is not read: null comes from the Go type and the nullability policy; use a pointer or set the policy` | drop the tag; a pointer, or a custom `Nullability`, admits null |
| a `ref` tag at any prefix (`ref`, `items.ref`, `additionalProperties.ref`, on a blank `_` field too) whose target without its `#/definitions/` or `#/components/schemas/` prefix is not a valid component name, other than one into another document (next row) (`ref:"bad name"`, `ref:"#/definitions/a/b"`) | `tag <k>: apidoc: invalid component name "<name>": want ^[a-zA-Z0-9._-]+$`, `<name>` the target without its prefix; the error wraps `apidoc.ErrInvalidComponentName` | a name of letters, digits, `.`, `_` and `-` |
| a `ref` tag at any prefix whose target is a reference into another document: it does not start with `#` and holds a `:`, `/` or `#` (`ref:"https://example.com/s.json"`, `items.ref:"other.json#/X"`, `additionalProperties.ref:"dir/other.json"`); `ref:"other.json"` is the component name `other.json` | `tag <k>: apidoc: invalid component name "<target>": a $ref into another document, which wireleaf does not resolve; copy that schema into the document with Components.Add(<Name>, apidoc.RawFragment(...)) and reference it by name`; the error wraps `apidoc.ErrInvalidComponentName` | copy the schema in under a component name and point the tag at that name |
| an `enum` tag on a field or element written as a `$ref` (`S Inner` with `enum:"a"`, `Inner` a struct), or beside a `ref` tag, whose target without its `#/definitions/` or `#/components/schemas/` prefix is `<Name>`; an `items.enum` on an element of a shared definition keeps the error of the first row, but behind two pointers the element is retried inline and a value that fails there is the error | `tag <k> cannot constrain a $ref to <Name>; put the constraint on <Name> itself` | list the values on `<Name>` (its `Enum()`), or drop the tag |
| a scalar's `Enum()`/`NamedEnum()` value its node does not admit: a value of another JSON type than the type is written as (a plain kind, a pointer-receiver `MarshalJSON` hidden at a map value by rule 5, a text marshaler or a byte slice written as a string), or an object or array value on a scalar | `<pkg.Type>.Enum value <v> is not <an integer>, the JSON type the type is written as; return values of that type` | values of the node's type |
| a scalar's `Enum()`/`NamedEnum()` value outside the range of its Go integer kind on a node written as an integer (`200` on an `int8`, `-1` on a `uint8`), or beyond a `float32` on a node written as a number (`1e39`), a type with `MarshalJSON` included | `<pkg.Type>.Enum value <v> is out of range for <int8>; return values in range` | values in range |
| a scalar with a visible `MarshalJSON` whose `Enum()`/`NamedEnum()` values are of several JSON types | `<pkg.Type>.Enum values are of several JSON types (<a string>, <an integer>); a type with MarshalJSON takes its JSON type from its Enum values only when they share one` | values of one JSON type |
| a schema method that panics on a zero receiver | `<pkg.Type>.<Method> panicked on a zero receiver: <value>; a schema method must not depend on field values` | read no field in the method |
| a type reached at a root, a field, a slice element (inside a map-value form too, such as an element of a named slice whose pointer `MarshalText` rule 5 hides there), a pointer or a template value that holds it addressably (see "Positions and rules") whose form inside a map value, where rule 5 hides a pointer-receiver write method on it or on a value it holds by value, holds itself there again other than through a reference to another type's component: through its fields (`type Node struct{ Kids map[string]Node }` with a pointer `MarshalText`), an array or a struct field held by value (`type Q struct{ P PT; M map[string]Q }`, `PT` with a pointer `MarshalText`), a slice of maps, or another type's form inline inside it; the walk also refuses it when it is also held in another type's map values and a type that holds it is held by value in a template value, and refuses a type met only by value in a template value that holds it again and inside map values (see "Known boundaries") | `<pkg.Type> has another form inside a map value, where encoding/json calls no pointer-receiver write method on it or on what it holds by value, and that form holds it again other than through another type's component; its component is the form it has at a root, field, slice element, pointer or template value, so the nested value has no component to refer to; hold it through a pointer inside map values, such as map[K]*<Type>` | hold the type as `map[K]*T`, where its method is visible, or reach it only inside map values; a template value that holds the type again needs a pointer there too (see "Known boundaries") |
| a template value that holds a type again inside the type's own form, directly or through another type, where the inner value writes another form than the type's component: it is not addressable (held by value in an interface, or a map value) while the component is the form at an addressable reach (a root, a field, a template value held through a pointer), or the reverse; the own form is a template value of the type, or the type's definition when an `InlineJSONSchema()` arm's template holds it; `JSONSchemaOneOf` returning `tpl{V: A{X: A{}}}` or `tpl{V: A{X: B{}}}` with `type B struct{ A A }`, with `A` holding a type with a pointer `MarshalText` by value and also a field of type `A` elsewhere; the path is the inner value | `<pkg.Type> is held here inside its own form in a template value, where encoding/json calls no pointer-receiver write method on it or on what it holds by value, so it has another form than its component, the form it has where it is addressable, and the value has no component to refer to; make it addressable here: hold it, or the value that holds it here by value, through a pointer`, or, when its component is the form it has where it is not addressable, `<pkg.Type> is held here inside its own form in a template value, where it is addressable and encoding/json calls pointer-receiver write methods on it or on what it holds by value, so it has another form than its component, the form it has where it is not addressable, and the value has no component to refer to; hold it by value, with no pointer or slice element between it and the interface that holds it` | through a pointer to the inner value or to the value that holds it by value (`tpl{V: A{X: &A{}}}`, `tpl{V: A{X: &B{}}}`) when the component is the addressable form; by value, with no pointer between it and the interface (`tpl{V: A{X: A{}}}`, `tpl{V: A{X: B{}}}`), otherwise |
| a Preparer that panics on a root's nil `Parent` and works at no other reach | `<pkg.Type>.PrepareJSONSchema panicked on a nil Parent: <value>; a root has no parent schema` | check `Parent` for nil |
| a keyword in a declared schema or a Preparer's result that the node it is read into does not carry (see "Rejected constructs"): `required` beside a `$ref`, `type` beside `anyOf`, `required` on a string, an array or a map, `items` on a string, `properties` beside a `$ref` | `keyword "<k>" is not representable on <kind>; drop it, or list it in an allOf arm of its own`, `<kind>` one of `a $ref`, `anyOf`, `oneOf`, `allOf`, `an enum`, `an object`, `an array`, `a scalar`; for `enum` the fix is `, or list it with a type in an allOf arm of its own`, for a `type` listing `"null"` beside a `$ref` it is `, or write anyOf [{"$ref":...},{"type":"null"}] for a nullable reference`, and `properties` gives none | drop the keyword, or move it into an `allOf` arm of its own (`{"allOf":[{"$ref":"#/definitions/X"},{"required":["a"]}]}`) |
| a declared schema or a Preparer's result whose `enum` sits on a node typed `array` or `object` alone, null aside, or on an untyped one with `items`, `properties` or `additionalProperties`, and lists a value of another JSON type (`{"type":"array","items":{"type":"string"},"enum":["a"]}`), judged before the keywords the enum does not carry; likewise an `Enum()`/`NamedEnum()` or `enum` tag value on a node written as an array or an object (`struct{}` with `Enum()` returning `"a"`) | `enum on an array or object lists values of another JSON type; put the enum on its elements with items.enum or additionalProperties.enum` | put the enum on the elements |
| a `ref` tag (`ref`, `items.ref`, `additionalProperties.ref`) on a node whose own schema has properties, items, `additionalProperties` other than a blank `_` field's tag, an enum or arms: an inline struct, a slice (`[]string` with `ref:"X"`), a map (`map[string]int` with `ref:"X"`), an inline type with `Enum()` | `keyword "<items>" of the schema tag <ref> replaces is not representable on its $ref; drop the tag`, the first of `properties`, `items`, `additionalProperties`, `enum`, `anyOf`, `oneOf`, `allOf` | drop the tag |
| an `items.ref` or `additionalProperties.ref` tag on elements of an inline type with `Enum()`/`NamedEnum()`, which the element keeps | `keyword "enum" from <pkg.Type>.Enum is not representable on the $ref of tag <items.ref>; drop the tag or the method` | drop the tag or the method |
| a type whose blank `_` field's `ref` tag makes it a `$ref`, with `Enum()`/`NamedEnum()` or a sub-schema arms method | `keyword "<enum>" from <pkg.Type>.<Enum> is not representable on a $ref; drop the method or the ref tag`, `<enum>` being `oneOf`, `anyOf` or `allOf` for an arms method | drop the method or the `ref` tag |
| a type whose `Enum()` or `NamedEnum()` returns no values (`[]any{}` or `nil`), which as an enum would admit none, at every reach of the type, a `,string` field included | `<pkg.Type>.<Enum> returns no values, so it admits none; return the values it admits, or drop the method` | return the values, or drop the method |
| a sub-schema arms method (`JSONSchemaOneOf`, `JSONSchemaAnyOf`, `JSONSchemaAllOf`) that returns no schemas (`[]any{}` or `nil`), beside an `Enum()` or alone, which JSON Schema 2020-12 does not allow as a list | `<pkg.Type>.<JSONSchemaOneOf> returns no schemas, which JSON Schema 2020-12 does not allow; return at least one, or drop the method`; a method that returns arms only on some receivers fails on the others as "Receivers" describes | return at least one schema, or drop the method |
| a type with `Enum()`/`NamedEnum()` beside a sub-schema arms method (`JSONSchemaOneOf`, `JSONSchemaAnyOf`, `JSONSchemaAllOf`), whose arms would drop the values, at every reach of the type, a `,string` field included | `keyword "enum" from <pkg.Type>.<Enum> is not representable on <oneOf>; drop the method, or give the values and the arms types of their own and list both in JSONSchemaAllOf`, `<oneOf>` the arms method's keyword | drop the method, or return a type with the `Enum()` and a type with the arms from `JSONSchemaAllOf` |
| a Preparer that leaves the `Enum()`/`NamedEnum()` values the walker hands it beside the arms or `$ref` it writes | `keyword "enum" from <pkg.Type>.<Enum> is not representable on <oneOf>; drop the method, or have PrepareJSONSchema drop it or list it with a type in an allOf arm of its own`, `<oneOf>` being `anyOf`, `oneOf`, `allOf` or `a $ref` | drop the method, or clear the enum in the Preparer or move it into an `allOf` arm with a `type` |
| a declared schema or a Preparer's result with `"items": false` on a typed node | `keyword "items" false is not representable; write "maxItems":0 for an array that holds no element` | `"maxItems":0` |
| a declared schema or a Preparer's result with an empty `enum` (`{"type":"string","enum":[]}`), at any depth | `keyword "enum" lists no values, so it admits none; list the values it admits, or drop it` | list the values, or drop the keyword |
| a declared schema or a Preparer's result with an empty `anyOf`, `oneOf`, `allOf` or `type` list, or, inside a typeless one, such a list or an empty `prefixItems` at any depth (`{"not":{"anyOf":[]}}`) | `keyword "<anyOf>" lists no schemas, which JSON Schema 2020-12 does not allow; list at least one, or drop it`, for `type` `keyword "type" lists no types, …` | list at least one, or drop the keyword |
| a tuple-form `items` (`"items":[{...}]`, draft-7's tuple) in a declared schema or a Preparer's result | on a typed node `tuple-form "items" is not representable; JSON Schema 2020-12 writes a tuple as "prefixItems", which only an opaque fragment carries: add the schema with Components.Add(<Name>, apidoc.RawFragment(...)) and reference it as "#/definitions/<Name>"`; inside a typeless one `keyword "items" lists a tuple of schemas, draft-7's form, which JSON Schema 2020-12 does not allow; write the tuple as "prefixItems", and an "additionalItems" schema beside it as "items"`, or for an empty tuple (`"items":[]`), which an empty `prefixItems` cannot replace, `keyword "items" lists an empty tuple, draft-7's form, which JSON Schema 2020-12 does not allow; drop it, and write an "additionalItems" schema beside it as "items"` | the opaque component, `prefixItems` in place, or, for an empty tuple, dropping it |
| a declared schema or a Preparer's result whose `type` lists another type beside `object` or `array`, `null` aside, on the node it picks (`{"type":["object","string"],"properties":{…}}`, `{"type":["string","array"],"items":{…}}`) | `keyword "type" lists another type beside "<object>", which one node cannot carry; declare "type":"<object>", or list each type in an anyOf arm of its own` | `"type":"object"` (or `["object","null"]`), or `{"anyOf":[{"type":"object","additionalProperties":{…}},{"type":"string"}]}` |
| a declared schema or a Preparer's result with a `const` or `default` of `null` on a typed node (`{"type":["integer","null"],"const":null}`) | `keyword "<const>" value null is not supported: a null default or const cannot be written; drop it` | drop the keyword |

In the tag errors `<path>` is the field's path (`<Type>._` for a blank
field, `<Type>.<Field>` with the Go name for an embed field), `<k>` the key as
written (`items.pattern`), `<int8>` the Go kind (in a bound's range error
the integer format tag beside it, when set) and `<[3]int>` the Go array
type (`pkg.Arr` for a named one); the format error lists the accepted formats
in the order `int8`, `int16`, `int32`, `int64`, `uint8`, `uint16`, `uint32`,
`uint64`, `double-int`.
`<pkg.Type>.Enum` names `NamedEnum` when it supplies the values, `<v>` is the
value's JSON text, or the tag's text quoted (`"abc"`) when no type of the node
reads it, and the articles are those of "Flipped nodes"; `null` takes none
(`is not null`). The `Enum()` type
error applies to any node written as a scalar, a struct written as a string
included; the range error to a node written as an integer, or as a number
by a `float32`, as the tag range rows do. Beside a visible `MarshalJSON` the several-types
error, which counts scalar values only, comes first, and an object or array
value is named before a scalar the kind refuses.
No `Enum()` value error is raised beside `JSONSchemaOneOf`/`AnyOf`/`AllOf`
arms, which refuse the enum itself, or where a Preparer runs, which owns the
final schema.

`Substitutes` is checked once per `ReflectComponents` call, before the walk.
Each refusal is `reflector: Substitutes[<K>]: …`, where `<K>` is the key
after its pointers, or for a pointer cycle the first named type on the cycle
(`P` for a `P` or `*P` key, `type P *P`), named as in "Marshaler check"; when
several entries are refused, the error names the first by that name. The last three rows, a key
requested as a root, a `,string` option and an inline `As` holding its key,
are not part of that check: the walk raises them where it meets them. The
`,string` option's error is `reflector: <path>: Substitutes[<K>]: …`, a
`*reflector.PathError` at the field.

| Input | Error | Fix |
| --- | --- | --- |
| a key that is a pointer cycle (`type P *P`, `*P`, `type Q *[]Q`), which `apidoc.DerefType` cannot normalize; `P` and `*P` name one key, as `T` and `*T` do | `the key reaches itself through pointers and unnamed slices, arrays or maps only, so no named type is left to describe; key a named, non-pointer type` | key a named, non-pointer type |
| a key that is unnamed (`[]string`) or an interface | `the key must be a named, non-interface type` | key a named, non-interface type |
| a nil `As` | `As is nil` | set `As` |
| `As` equal to the key | `As is the key itself` | drop the entry |
| a pointer `As` | `As <T> is a pointer; describe a null with Null` | `As` the pointed-to type, with `Null: true` if the type writes `null` |
| an `As` that is itself a `Substitutes` key or a built-in table type | `As <T> is itself substituted; chains are not supported` | `As` the final type |
| `T` and `*T` given with different entries | `given twice through pointers with different entries` | one entry; identical entries are accepted |
| a key requested as a root | `a substituted type cannot be a requested root` | request the type that holds it |
| a `,string` option `encoding/json` heeds, on a field whose type is a key | `the ,string option is decided by the key's own type; drop the option` | drop the option |
| an `As` that reaches its own key again with no named type between (`As` `[]K`, `map[string]K`, an anonymous struct or an `InlineJSONSchema()` helper holding `K` with no cycle of its own) | `As <T> reaches the key again without a named type; name the recursive part` | give the recursive part a named type, which becomes a component and cuts the recursion with a `$ref` |

The name check, the `component` tag's errors and the rejected constructs keep
their wording.

## Flipped nodes

Some types are written as another JSON type than their Go kind or fields
suggest, and the reflector describes what `encoding/json` writes:

| Class | Kind or fields suggest | Written as |
| --- | --- | --- |
| a text marshaler without an unmarshaler (rule 6) | the kind, or an object | a string |
| `big.Int` with a visible `MarshalJSON` (rule 7) | a string | an integer |
| a struct whose pointer has `UnmarshalText`, with no visible `MarshalText` (rule 6) | a string | an object |
| `json.Number` | a string | a number |
| a named byte slice (a non-exact byte slice) | an array | a base64 string |
| a pointer-receiver codec at a map value, or held in one by value (rule 5), where the JSON type changes (`big.Int`, a type with a pointer `MarshalJSON` and a value `MarshalText`) | a string, or the kind | an object, or a string |
| a scalar JSON marshaler typed by its `Enum()` values (rule 8) | the kind's type | the values' type |

A tag is judged by the JSON type its node is written as, on these nodes as on
every other: a field's own tags by the field's node, an `items.` or
`additionalProperties.` tag by the element its prefix names, and a blank `_`
field's tags by the object it configures. A `$ref` is judged by its
definition's type, a nullable node by its type besides null, and a node of
several types takes what fits any of them. A node with no type (`{}`, an
interface, a combinator, a declared object or array without `type`) takes
every tag, with two exceptions on the declared object or array, which are
judged by their kind: a key under `items.` or `additionalProperties.` must name
an element the node has, and an `enum` tag's values must all be objects or
arrays, and are then written with that `type`, which admits the same values. A
constraint tag on such a node is written on the node itself, so `minLength` on
a field of a type declaring `{"items":{"type":"string"}}` constrains a string
the field may hold, not the elements; `items.minLength` constrains the
elements. A node typed exactly null is judged
by null alone: a value tag (`default`, `const`, `example`, `examples`, `enum`)
must be null, and no constraint keyword or key under `items.` or
`additionalProperties.` applies to it.

A constraint keyword applies only to the JSON types it constrains:

| JSON type | Keywords |
| --- | --- |
| `integer`, `number` | `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf`, `format` |
| `string` | `minLength`, `maxLength`, `pattern`, `format`, `contentEncoding`, `contentMediaType` |
| `array` | `minItems`, `maxItems`, `uniqueItems` |
| `object` | `minProperties`, `maxProperties` |
| `boolean` | none |

`format` stays on numbers because the OpenAPI Format Registry defines
`int32`, `int64`, `float` and `double` for them. The annotations (`title`,
`description`, `doc`, `deprecated`, `readOnly`, `writeOnly`, `x-` keys) and
the value keys (`default`, `const`, `example`, `examples`, `enum`) apply to
every type.

A dialect key or a value key (`enum`, `default`, `const`, `example`,
`examples`, `doc`) under an `items.` or `additionalProperties.` prefix needs
that element on the node where the prefix stops: `items.` an array,
`additionalProperties.` an object with `additionalProperties` (a map). On any
other typed node the key does not apply either (`items.minimum` on a
`[]MyByte` written as a string, `additionalProperties.minimum` on a struct).
An element written as a `$ref` keeps the shared-definition error, and a
`$ref` to a definition still being built, as in a recursive type, is judged by
its Go kind: a struct has no `items` and has `additionalProperties` only
through an `,embed` field, a slice or array has no `additionalProperties`; one
with a schema method or a codec, which may write it otherwise, is not judged.
Two places skip the prefix rule. A `component`-tagged field reports the key
with the `component` tag's error, which refuses every key below the field. A
blank `_` field's prefixed keys are refused whatever the object holds: it
sets the object's own keywords only, so `default`, `const`, `enum`, `doc` and
any key under `items.` or `additionalProperties.` are an error there, while
`description`, `title`, the other scalar keywords, `additionalProperties`,
`example` and `examples` are judged by the object: a `minimum` there is a
"does not apply to an object" error, an `example:"null"` a value of another
type.

A `default`, `const`, `example`, `examples` or `enum` value is read by the
node's JSON type and must be of it; on an integer node of a sized Go integer
kind it must also lie in the kind's range, judged on the tag's text, not on a
float64 rounding of it. Nothing else judges it: `minimum`, `pattern` and enum
membership do not, as JSON Schema only recommends that a default validate. A
string node takes the tag's text as written, so `Level` with `default:"1"`
gives `"default":"1"` and with `enum:"1,2"` gives `"enum":["1","2"]`. A
`default`, `const` or `example` that reads as JSON `null` on any other typed
node is a value of another type on a field whose verdict admits no null
(`int`, or `*int` under a policy returning `VerdictPlain`), and under `items.`
or `additionalProperties.` on an element that admits no null as it is
written; so is a `null` in `examples` or in a JSON-array `enum`, on the field
or on such an element.
Where null is admitted (`*int`, a field under a `Null` substitute, a node
typed exactly null, which admits no other value), and on a node with no type
(`any`, `json.RawMessage`), which admits any value, an
`example:"null"` is written as `"examples":[null]` and a `null` in a list is
kept, while a null `default` or `const` is an error, since the IR reads a
null default or const as absent. A node with no type is not judged
otherwise, except a declared object or array without `type` as described
under "Flipped nodes".

- a keyword of another type: `reflector: <path>: tag <k> does not apply to
  <an integer>, the JSON type the field is written as`; drop the tag, or
  constrain what the field writes (`pattern` on the string a text marshaler
  writes); on an array or map whose elements take the keyword the error ends
  with `; put it on the elements with items.<k>` (`additionalProperties.<k>`);
- a value of another type: `reflector: <path>: tag <k> value <v> is not
  <an integer>, the JSON type the field is written as`, `<v>` the value's
  JSON text, or the tag's text quoted when no type of the node reads it;
- an integer value outside the kind's range, a bound tag outside it or
  outside the range of an integer `format` tag beside it (an exclusive bound
  may sit one outside), or a number beyond a `float32` or a
  `float64` (`default:"1e400"`, `maximum:"1e400"`): `reflector: <path>: tag
  <k> value <v> is out of range for <int8>`;
- a null `default` or `const` where null is admitted or on a node with no
  type: `reflector: <path>: tag <k> value null is not supported: a null
  default or const cannot be written; drop the tag`;
- an `enum` listing two values JSON writes alike, `0` and `-0` included:
  `reflector: <path>: tag <k> lists <v> twice`; an `enum` or `examples` that
  is `[]`: `reflector: <path>: tag <k> lists no values`; an `enum` that is `null` on a
  node that writes no string: `reflector: <path>: tag <k> value null is a
  bare null, not a list; write the values as a JSON array`;
  a JSON-array `enum` or `examples`
  with whitespace around it: `reflector: <path>: tag <k> value "<v>" has
  surrounding spaces; write the list without them`;
- a count below zero: `reflector: <path>: tag <k> value <v> is negative; a
  count takes a non-negative integer`; a `multipleOf` at or below zero:
  `reflector: <path>: tag <k> value <v> is not positive`; a number keyword
  that is `NaN` or infinite: `reflector: <path>: tag <k> value <v> is not a
  finite number`, `<v>` the tag's text in each;
- on a node written as an integer only, a `format` tag that names no integer
  format within the kind's range: `reflector: <path>: tag <k> value "<v>" is
  not an integer format within the range of <int8>; use <int8>`.

The article is that of the node's first type besides null. An
`Enum()`/`NamedEnum()` value is judged by the node the type is written as
and by its Go kind's range too (see "Errors"). A Preparer's result is `T`'s
own schema and is read as written, like a declared one; a Preparer that fails follows "Schema methods"
like any failing method.

A scalar JSON marshaler is typed by its `Enum()`/`NamedEnum()` values, read on
a zero receiver, where its `MarshalJSON` is visible and a value is one the
kind's type does not admit. The values must share one JSON type, null counting
for none: strings give a string, booleans a boolean, numbers an integer, or a
number when one is fractional. The kind's own keys, such as an integer
kind's `format` and bounds, are not carried over. An `Enum()` that fails gives
no flip and follows "Schema methods". An `enum` tag on a field written as
`$ref` to the definition is an error, as on any reference; an inline node
parses its comma list by the type it is written as. Behind two pointers a tag
the flipped node refuses (`minimum`), or an `enum` tag (on an element, any
tag) its `$ref` cannot take, is a failure of the `Enum` method there, so by
"Receivers" the field is described as its kind without its methods, where the
`enum` tag must parse by the kind: a part that does not (`x` on `**E` or,
under `items.enum`, on `[]**E`, `E` an `int`) is the error, not the `$ref`'s.
On a type with `Description()` a refused tag's failure is the description's,
the node stays flipped and the tag is the error; a tag its `$ref` cannot take
stays the `Enum` method's. An element of a type that is not flipped keeps its
values there (see "Errors").

The articles follow the type: `an integer`, `an object`, `an array`.

Two `apidoc` operations depend on the node's type: a `json.Number` field used
as a `FieldUnion` discriminator is a number, so `FieldUnion.Schema` refuses it
(`not a string property`), and a `Set` path through `items` of a `[]MyByte`
field finds a string (`node has no items schema`).

## Schema methods

swaggest/jsonschema-go's interfaces are recognised by method name and exact
signature, and by package path and name where a parameter or result is one of
its types; nothing imports it:

| Form | Method | Effect |
| --- | --- | --- |
| Exposer | `JSONSchema() (jsonschema.Schema, error)` | the declared schema |
| RawExposer | `JSONSchemaBytes() ([]byte, error)` | the declared schema |
| Preparer | `PrepareJSONSchema(*jsonschema.Schema) error` | edits the walked schema |
| Enum, NamedEnum | `Enum() []any`, `NamedEnum() ([]any, []string)` | `enum`, plus `x-enum-names`; an integer kind keeps its `format` and bounds |
| Described, Titled | `Description() string`, `Title() string` | annotations |
| sub-schema exposers | `JSONSchemaOneOf() []any` and the AnyOf/AllOf/Not forms | arms built from the template values |
| If/Then/Else exposers | the methods exist | refused: outside the IR |
| SchemaInliner | `InlineJSONSchema()` | inlined, unless it reaches itself |

A cycle through sub-schema exposer templates is cut by component references
like any other cycle: with `X.JSONSchemaOneOf` returning `[]any{Y{}, ""}` and
`Y.JSONSchemaOneOf` returning `[]any{X{}, 0}`, `X` is
`oneOf[{$ref Y}, {"type":"string"}]` and `Y` is
`oneOf[{$ref X}, {"type":"integer","format":"int64"}]`
however each is reached: a field, pointer, element, map value, root or arm.

An `InlineJSONSchema()` type that reaches itself again through types the walk
inlines, such as `type Node struct{ Children []Node }`, is a component
referenced at every reach, as if it had no marker. Every marked type on such a
cycle is one, whichever the walk enters first, while a marked type the cycle
only reaches stays inline; a reach inside an interface's value, which ends
with the value, does not count. A marked type whose write method has a pointer
receiver has one form where it is addressable and another where it is not, as
a map value: only a form that reaches itself again counts, so a reach of the
other form ends the cycle there. A cycle through a `Substitutes` key does not make
a marked type a component, but one that is a component by its own cycle cuts
the key's recursion as a named type does. A marked type that closes the
map-value cycle of a type with another form, where no component would cut it
(see "Positions and rules"), is a component too, as on a cycle of marked
types, so that the nested map value has a component to refer to.

A declaration is read from its JSON bytes, so the user's value is never edited.
A Preparer receives `T`'s own schema, with no `required` list and references at
schema positions as `#/definitions/<component name>` (a `$ref` inside data such
as an `x-` value is handed over as declared); its result is read back by `T`'s fields, so a
property it adds that matches no field is dropped and `required` stays the
policy's. Beside arms the input also holds the walked shape they replace, as
swaggest builds both. A top-level key the walker wrote into the input and the
Preparer left unchanged, an equal value counting as unchanged, is not a
declaration: one the result's kind does not carry gives way to it, but for the
`enum` of `T`'s `Enum()`/`NamedEnum()`, which is `T`'s own declaration and is
refused beside the result's arms or `$ref` (see "Errors"); and when the
result is a `$ref` or arms, the shape keywords `type`, `properties`,
`required`, `items` and `additionalProperties` give way even where that kind
carries them, unless the input is itself a `$ref`, whose keywords they are,
whatever `$ref` the result writes. A key the Preparer adds or changes is
refused like a declared one (see "Rejected constructs"); validation and
annotation keywords are read as the result writes them. On an integer kind
that input already holds the kind's `format` and, for an 8-, 16- or 32-bit
kind, its `minimum`/`maximum`. When the Preparer's result no longer admits
`integer` (`type: string`), those keys are removed; a
value the Preparer sets that differs from the kind's (`maximum: 100` on an
`int8`) is its own and stays. A result that still admits `integer` keeps them.
An array `[N]T` likewise hands over its `minItems`/`maxItems`, which are
removed when the result no longer admits `array`; a result with `items` and
no `type` still describes arrays only and keeps them.

A declaration or a Preparer's result without a `type` stays typeless: an
object that `properties` or `additionalProperties` pick, or an array that
`items` picks (see "Rejected constructs"), is written with no `type`. Under
JSON Schema 2020-12 those keywords constrain only an object or an array, so
`{"additionalProperties":{"type":"integer"}}` admits `[1]`, `"s"` and `null`
and refuses `{"a":"x"}`; declare `"type":"object"` or `"type":"array"` to admit
nothing else. Such a node admits `null` already, so where it is inlined a
nullable verdict leaves it as declared (`apidoc.Nullable`), and an inline
anyOf or oneOf with such an arm gains no null arm, while a reference to it
follows the rules of "Nullability". An `allOf` arm of `items` alone, the fix
a refused `items` names, stays typeless too:
`{"allOf":[{"type":"string"},{"items":{"type":"string"}}]}` admits strings.

A `$ref` a declaration or a Preparer's result writes at a schema position
names a component:
`#/definitions/<Name>`, or in a Preparer's result also
`#/components/schemas/<Name>`; any other form is refused (see "Rejected
constructs"), and one into another document names the fix, copying that schema
into the document. One to a component the call does not produce is kept and
resolved at assembly by `Components.Verify`
(`apidoc: 1 unresolved $ref(s): <Owner> -> <Name>`), since the target may be
declared outside the reflector (`Components.Add`, `Components.ExternalRefs`).

Each reach hands the Preparer its own `ReflectType` (`*T` at a pointer reach)
and `Parent`, the enclosing schema; every other field of the argument comes
from decoding the schema's JSON. `T`'s component comes from `ReflectType` `T`
and `Parent` nil, and a reach whose result differs is inline. A Preparer that
fails on those arguments takes the component from the reaches where it works
(see "Receivers").

**Receivers.** A method is called on a fresh zero value at every reach except
inside a template a sub-schema exposer returns, where it gets the live value.
A method that panics, returns an error or declares something the IR refuses
**fails**, and then:

- behind two or more pointers, or inside a tagged unexported embed, `T` is
  described there without its methods, with no error, except that an element
  behind two pointers, or inside a tagged unexported embed, whose tags
  rejected its `$ref` keeps its
  `Enum()`/`NamedEnum()` values unless `T` has sub-schema arms or a Preparer
  or is flipped (see "Errors"). Where the field's tags rejected a method's
  result, `T`'s definition, which its other reaches take, keeps the method,
  whatever other roots the call has; only when every reach of `T` is one
  behind two pointers whose tags reject a method's result is the definition
  built without that method;
- a Preparer, `Description`, `Title` or sub-schema exposer that works at
  another reach of `T` in the call gives the failing reach `T`'s reference,
  with no error;
- a Preparer that fails on the arguments `T`'s definition is built with
  (`ReflectType` `T`, `Parent` nil) is called again at each field, element
  or map-value reach with that reach's own; the reaches where it works are
  placed as templates are;
- otherwise the call fails: a panic on a zero receiver with the error in
  "Errors", one on a template value with `<pkg.Type>.<Method> panicked on the
  template value: <value>`, a returned error or a refused declaration with its
  own error.

A method promoted through a nil embedded pointer panics on the zero receiver
and is not retried with the embed allocated. Templates that disagree give `T`
no component, each arm inline with its own schema; a template whose schema
differs from `T`'s zero-receiver definition is inline, the agreeing ones take
`$ref T`.

## Rejected constructs

An unmodelled construct is a bug to surface, not something to drop. Conversion
fails with an error naming the keyword for: `$id`, `$schema`, `$comment`,
`additionalItems`, `contains`, `patternProperties`, `dependencies`,
`propertyNames`, `if`/`then`/`else`, boolean-form `not`, `definitions`.
Also rejected, with the same philosophy:

- **tuple-form `items`** (an array of schemas, draft-7's tuple): a typed node
  cannot carry JSON Schema 2020-12's `prefixItems`, so the error names the
  fix: add the schema as an opaque component with
  `Components.Add(<Name>, apidoc.RawFragment(...))` written with
  `prefixItems` and reference it as `"#/definitions/<Name>"`; inside a
  typeless declaration it is refused too, naming `prefixItems` in place;
- `"items": false` on a typed node, whose Opaque `false` the huma bridge
  cannot carry: the error names `"maxItems":0`, which admits the same arrays;
  `"items": true` reads as `{}`;
- a `const` or `default` of `null` on a typed node, which the IR reads as
  absent; a typeless fragment keeps it in its bytes;
- a keyword the node it is read into does not carry. A declared schema is
  read into one node, whose kind the keywords pick in this order: `$ref`, then
  `anyOf`/`oneOf`/`allOf`, `enum`, an object, an array, a scalar `type`, and
  else the typeless fragment (see "Opaque fallback"). `properties` or
  `additionalProperties` make an object, and `items` an array, only when no
  `type` is declared, and that object or array keeps no `type` (see "Schema
  methods"). Every node carries the annotations, the validation
  keywords, `not`, `x-` extensions and `additionalProperties`, which JSON Schema
  2020-12 applies beside a `$ref` and to a value of any type
  (`{"$ref":"#/definitions/X","maxProperties":3}` bounds `X`'s objects;
  `additionalProperties` there sees none of `X`'s `properties`, so `false`
  admits no property at all). A
  `$ref` adds `$ref`, a combinator its arms, an enum `type` and `enum`, an
  object `type` and `properties`, and `required` for a struct type only, whose
  fields and the policy decide it; an array adds `type` and `items`, a scalar
  `type`. Any other keyword present is refused, the first in sorted order, with
  `keyword "<k>" is not representable on <kind>; drop it` and the fix (see
  "Errors"): an `allOf` arm of its own
  (`{"allOf":[{"$ref":"#/definitions/X"},{"required":["a"]}]}`), with a type
  for `enum`, and for a `type` listing `"null"` beside a `$ref` the nullable
  reference `{"anyOf":[{"$ref":"#/definitions/X"},{"type":"null"}]}`, since
  beside a `$ref` the `null` would still have to satisfy the target. A null, an
  empty list and an empty object count as absent where they say nothing; an
  empty `const`, `default`, `not` or `x-` value is kept, a typeless fragment's
  included. A `$ref` a blank `_` field's
  `ref` tag gives a type beside its `Enum()`/`NamedEnum()` or sub-schema arms
  methods, and a `ref` tag on a node with properties, items, an enum or arms,
  are refused with the keyword and its source named (see "Errors");
- an empty `enum`, which admits no value, and an empty `anyOf`, `oneOf`,
  `allOf` or `type` list, which JSON Schema 2020-12 does not allow;
- a `type` listing another type beside `object` or `array`, `null` aside, on
  the object or array node it picks (`{"type":["object","string"]}`): the error
  names `"type":"object"` or each type in an `anyOf` arm of its own;
- a `$ref` that names no component: anything but `#/definitions/<Name>`, or in
  a Preparer's result `#/components/schemas/<Name>`, with `<Name>` matching
  `^[a-zA-Z0-9._-]+$` (`#/$defs/X`, `#/definitions/a/b`, or a reference into
  another document, see below), as a schema or at a schema position inside a
  typeless fragment (the JSON Schema 2020-12 applicators such as `not` or
  `properties`, and the draft-7 `definitions`, `dependencies`,
  `additionalItems` and array `items`). Values of `default`, `const`,
  `examples`, `enum`, an `x-` extension value and any unknown key are data,
  on a typed schema and inside a typeless fragment alike: a `$ref` there is
  kept as declared and not read. The error is
  `<pkg.Type> declares $ref "<ref>", which names no component; write "#/definitions/<Name>" with <Name> matching ^[a-zA-Z0-9._-]+$, and list a schema owned outside the document with Components.ExternalRefs`,
  naming the type whose method declared it, and in a Preparer's result
  `, or "#/components/schemas/<Name>" in a Preparer's result,` after the first form.
  A `$ref` into another document, one that does not start with `#` (an
  absolute URI such as `https://example.com/s.json#/X`, a relative reference
  such as `other.json#/X`, `other.json` or a bare `X`), is refused with the fix
  instead:
  `<pkg.Type> declares $ref "<ref>" into another document, which wireleaf does not resolve; copy that schema into the document with Components.Add(<Name>, apidoc.RawFragment(...)) and reference it as "#/definitions/<Name>"`,
  and in a Preparer's result `or "#/components/schemas/<Name>"` after that
  form (see "Known boundaries").
  A Preparer's result may keep a reference to a name the call gives a type,
  which the walk itself writes into the Preparer's input; a name outside the
  pattern there is refused for the type that claims it (see "Naming and
  collisions"), not for the Preparer;
- more than one of `anyOf`/`oneOf`/`allOf` on one schema, and boolean arms;
- properties on a schema with no struct type to order them by.

These surfaces are reachable only through declared schemas (an Exposer, a
RawExposer or a Preparer's result); plain Go structs never produce them. A
schema `not` arm *is* modelled: it is read with the same policy and overrides,
and its errors propagate rather than silently widening the schema.

## Naming and collisions

A component is named after its **bare Go type name**. When two *different* types claim one name (the same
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

A type inlined at its reaches — a trivial schema (a scalar with annotations
only, `{"type":"string"}`), whether walked or declared — gets a component of
its own, its inline schema under its name, when it is itself a requested root,
whatever the order of the roots; there it claims its name like any definition.
A type whose own schema is a `$ref` (a declaration or a Preparer that writes
one) is inlined everywhere and gets no component even as a root.

A **generic instantiation** is named by `ComponentName`'s rule, because its
`reflect` name (`Page[example.com/app/sub.Leaf]`) lies outside the
component-name alphabet: a pointer `*` becomes the piece `Ptr` and a slice
`[]` the piece `List` (huma's `DefaultSchemaNamer` writes `List` too), every
package qualifier is dropped, the rest is split at every character that is not
a letter, a digit or `_`, and the pieces are joined with an ASCII first
letter upper-cased. `Page[main.Leaf]` is `PageLeaf`, `Page[*main.Leaf]` is
`PagePtrLeaf`, `Page[[]main.Leaf]` is `PageListLeaf`, `Page[[]*main.Leaf]` is
`PageListPtrLeaf`, `Opt[*string]` is `OptPtrString`,
`Pair[string,map[string]*sub.Leaf]` is `PairStringMapStringPtrLeaf`,
`Page[struct { X int }]` is `PageStructXInt`. An array length is a bare piece:
`Page[[2]main.Leaf]` is `Page2Leaf`. Dropping the qualifier makes
`Page[a.Leaf]` and `Page[b.Leaf]` reached in one call collide, and so do
`Page[Leaf]` and a plain `type PageLeaf`; give each one after the first an
`overrides` entry.

Every claimed name, generated or from `overrides`, must match the OpenAPI
component-key pattern `^[a-zA-Z0-9._-]+$`; a name outside it is refused, never
transliterated, because a guessed spelling can collide and the name ends up in
every `$ref`'s JSON Pointer. A non-generic name is the Go name as is, so
`type Ünit` claims `Ünit`, and a letter outside ASCII inside a generic name
stays as written too (`Page[pkg.Ünit]` is `PageÜnit`, not `PageNit`;
`Page[pkg.ünit]` is `Pageünit`, and `Page[pkg.ıd]` is `Pageıd`, not the
`PageId` Unicode upper-casing would give). The error names the
claiming type and wraps `apidoc.ErrInvalidComponentName`:
`reflector: type <T>: apidoc: invalid component name "…": want ^[a-zA-Z0-9._-]+$; give the type a valid component name through ReflectComponents' overrides or a Components.RegisterType binding`.
The names are checked in sorted order, before the collision check, so the
first error is the same in every run. An `overrides` entry with a legal name
(`Ünit` as `Unit`) is the fix.

An **anonymous struct** has no type name, so it yields no definition: it is
inlined where it appears, and as a root type it is simply absent from the
result map — an override cannot rescue it. Name the type if you need the
component.

## Opaque fallback

A **typeless** schema (`interface{}`, `json.RawMessage`) models "anything",
and the IR has no kind for that — this is the one deliberate escape hatch. The
whole fragment folds into a single Opaque node: a bare one is `{}`; one
carrying keywords folds them *into* the bytes (IR invariants forbid
annotations on an Opaque node). Nothing is dropped, and nothing is refused but
a `$ref` that names no component (see "Rejected constructs"), and at any
depth an empty `anyOf`, `oneOf`, `allOf`, `prefixItems` or `type` list and a
tuple-form `items`, which JSON Schema 2020-12 does not allow; an empty `enum`
below the top level is carried, as the metaschema allows it.
Two normalizations guarantee determinism: every `$ref` at a schema position
inside the fragment is rewritten from swaggest's `#/definitions/` location into
component coordinates (so it resolves and is seen by the dangling-ref check),
while a `$ref` inside data (`const`, `default`, `examples`) stays as declared,
and the bytes are re-marshalled through a map so keys come out **sorted**: the
fragment, and therefore the component, is byte-identical between runs.

An array whose items are typeless (or absent) gets the empty Opaque fragment
as its `items`.

## Marshaler check

A type with its own `MarshalJSON` (or `MarshalJSONTo`) is still reflected from
its Go fields or kind, so the document can describe bytes the type never writes.
Every
`ReflectComponents` call turns that silent mismatch into an error, and so do
`Reflect`, `ReflectType` and the huma bridge's default reflector. Every reach
of a type (a root, a field, an element, a map value, an anonymous struct, a
combinator arm or `not` template) yields at most one label:

1. `json.Marshaler`: a JSON writer `encoding/json` calls at the reach, a
   `MarshalJSON` or, on Go 1.27's default, a `MarshalJSONTo` (see "Positions
   and rules", rule 8). The schema is its Go shape, which does not describe
   the marshaler's bytes. `big.Int` is not reported: its node is the integer it
   writes (rule 7).
2. `pointer-receiver codec: written as its fields when marshalled through a
   value`: a field or root reached by value, or an array element through one,
   whose write method there (rule 5) has a pointer receiver while a value is
   written another way (a `big.Int` field, a struct root with a pointer
   `MarshalText`, or a pointer `AppendText` on Go 1.27's default), outside a map
   value. The schema assumes `json.Marshal` gets a pointer; through a value
   `encoding/json` writes the fields instead.
3. `pointer-receiver codec in a map value: written as its fields, read by its method`:
   a map value, or a value reached from one by value (a struct field, a field
   promoted through a value embed, an array element), whose write methods have
   pointer receivers, so it is written from its fields, which the schema
   describes, while it has `UnmarshalJSON`, `UnmarshalText` or, on Go 1.27's
   default, `UnmarshalJSONFrom`, so a body matching the document is read by
   the method and may be rejected. Not given
   inside a value an interface holds, which decoding never reads through the
   method. Fix: acknowledge it, use `map[K]*T`, or give the methods value
   receivers.
4. `text unmarshaler: written as its kind or fields, read only from a JSON
   string`: a type with `UnmarshalText`, no `UnmarshalJSON` (nor, on Go 1.27's
   default, `UnmarshalJSONFrom`) and no write method `encoding/json` calls
   (rule 5's, of either receiver), other than a string
   kind or a byte slice written as base64, which write the JSON string they
   read. `encoding/json` writes its kind or fields, which the schema describes,
   but reads it only from a JSON string, so a body matching the document is
   rejected. Not given inside a value an interface holds (a live template's
   `any` field), which decoding never reads through `UnmarshalText`; the same
   type reached elsewhere is reported. A type whose write methods exist but are
   hidden at the reach gets label 2 or 3 instead, and a type with
   `UnmarshalJSON`, or `UnmarshalJSONFrom` on Go 1.27's default, is not
   reported, since that method may read the form it writes.

A type gets one entry, its strongest label (1 over 2 over 3 over 4). A type
whose schema matches what it writes is not reported: a text marshaler
described as its string, or a pointer-receiver codec reached through a pointer.

A promoted method counts: `type Outer struct{ Inner; B int }` with
`Inner.MarshalJSON` is reported as `Outer`, because `encoding/json` calls that
method for the whole of `Outer`. All roots of one `ReflectComponents` call are
collected into one error, each type once, sorted by name — the full import path
and type name, or the Go type string of an anonymous type:

```
reflector: unacknowledged marshalers: N type(s) are reflected from their Go fields or kind, which may not match the bytes their codec methods write or read; acknowledge each in Reflector.Marshalers and describe the difference with a Set delta, or describe it in Reflector.Substitutes: <pkg.Type> (json.Marshaler), <pkg.Type> (pointer-receiver codec: written as its fields when marshalled through a value)
```

**Acknowledging.** Put the type in `Marshalers` once its real bytes are
described (a `Set` delta on the component, or a hand-built schema). Keys are
normalized through `apidoc.DerefType`, so acknowledging `*T` covers `T`; only
`true` entries acknowledge, whatever the label. An entry for a type that is not
reported or is never reached is not an error; a key that is a pointer cycle
(`type P *P`, `type Q *[]Q`), which the walk refuses wherever it meets one, is
skipped.

**Not reported:**

- the well-known types of rule 3: `time.Time`, swaggest's `Date`, `[]byte`,
  `json.Number`, the uuid types;
- `json.RawMessage` and interfaces — typeless, any bytes match;
- a struct whose codec comes from an embedded non-struct type — it reflects as
  `{}` (see "What Go maps to what"), so any bytes match; describe it with a
  declared schema, since a `Set` delta cannot address an opaque schema;
- types that declare their own schema (Exposer, RawExposer) — the schema does
  not come from their fields;
- a scalar JSON marshaler typed by its `Enum()` values (see "Flipped nodes"):
  its node is the type its `MarshalJSON` writes. Label 2 still applies to a
  pointer-receiver `MarshalJSON`, since through a value `encoding/json` writes
  its kind. A reach that falls back to its kind (behind two pointers, see
  "Flipped nodes") is reported as `json.Marshaler`;
- a type reached only under a `component` tag: its schema is replaced by the
  `$ref`. The same type reached elsewhere is reported;
- a type with a substitute, wherever it is replaced by its `As` (see
  "Substitutes"): a `Marshalers` entry for it has no effect there, and its
  `As` is reported like any other type when it writes its own JSON;
- map keys: a JSON object key is always a string.

An acknowledgement only silences the report; it does not change the schema.
`Reflect[T]` and `ReflectType` use a zero `Reflector` and panic with
`reflector: Reflect[T]: ` and the error; for such a type call
`ReflectComponents` on a `Reflector` with `Marshalers`. The bridge `NewConfig`
builds uses a zero `Reflector` too, and registering an operation whose body
needs acknowledging panics with the error; `WithReflector` hands it one with
`Marshalers` (see [adapters-huma.md](adapters-huma.md)).

## Substitutes

A type that writes its own JSON through a codec is reflected from its Go fields
or kind by default, which describes bytes it never writes. A substitute
describes such a type `K` by another Go type, `As`, whose schema is the wire
form; `Null` says that `K` writes `null` by itself. `Reflector.Substitutes`
holds the application's entries, and a built-in table (below) covers common
library types.

```go
refl := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{
    // NOT NULL columns: an entry without Null wins over the built-in row.
    reflect.TypeFor[pgtype.Timestamptz]():        {As: reflect.TypeFor[time.Time]()},
    reflect.TypeFor[Money]():                     {As: reflect.TypeFor[string](), Null: true},
    // A generic type takes one entry per instantiation.
    reflect.TypeFor[datatypes.JSONType[Meta]](): {As: reflect.TypeFor[Meta]()},
}}
```

Keys are normalized through `apidoc.DerefType`, so `T` and `*T` name one key.
A key is a named, non-interface type (`time.Time` and `uuid.UUID` are
accepted); a generic type takes one entry per instantiation. The entries are
checked once per call, before the walk; the refusals are listed under
"Errors".

**Reach.** A field, a slice or array element, a map value, a combinator arm or
the value an interface holds in a sub-schema template, of type `K` under any
number of pointers, is walked as `As` under the same pointers. `K` itself is
never built: it claims no component name, its declared schema and its
one-level schema methods (`Enum`, `Description`, the sub-schema exposers, the
Preparer) never run, and the marshaler check does not report it. Tags on a `K`
field are read by `As`'s Go kind (`enum`, `default`, `maxLength` work on a
string `As`), and so is a `component` tag. A Preparer on the enclosing struct
has its result read back by `As` where `K` stands. What `Null: true` adds is
described under "Nullability".

**`As` follows the normal rules.** `As` is described as at any reach of its
own. A named struct `As` becomes a component under its own name, as does any
`As` that would be one as a field (a named scalar with `Enum()`, say):
`overrides` apply to it, and recursion goes through its definition. A helper
type meant to stay inline declares `InlineJSONSchema()`. An unnamed `As`
(`[]string`, `map[string]any`) is inline, and `As` `any` or `json.RawMessage`
gives `{}`. An inline `As` has no `$ref` to cut a recursion, so it cannot hold
its own key unless a named type stands between (`As` `[]Node`, where `Node`
holds `K`, is accepted), or an `InlineJSONSchema()` type on the way is a
component by a cycle of its own (see "Schema methods").

**Precedence.** For a type `K`, the first that applies describes it: its
`Substitutes` entry; its own `JSONSchema` or `JSONSchemaBytes`; its row of the
built-in table; the rules of "Positions and rules". An entry thus overrides a
row, and a library type that gains a declared schema leaves its row.

**Substitution happens once.** `As` is never substituted again. An entry whose
`As` is itself a key or a table type is refused, since chains are not
supported, and an entry for a type does not reach a table row whose `As` it
is: `Substitutes[time.Time]` leaves a `pgtype.Timestamptz` field a
`date-time`.

**Where `K` is not replaced.**

- A root. A `Substitutes` key requested as a root is an error; a table type
  requested as a root is walked by its Go fields, as without the table.
- An embedded struct `encoding/json` flattens (no json name). It writes the
  struct's fields in place, or the whole parent through its promoted
  `MarshalJSON`, and the reflector describes the embed as it does without
  substitutes. An embedded slice, map or scalar type, or an embedded struct
  with a json name, is written under a key and is substituted.
- A field written in place under the `,embed` option (a map or
  `json.RawMessage`, see "What Go maps to what"). Its own type is kept; only a
  map's values are substituted.

**The `,string` option.** `jsonshape` decides it by `K`'s own type, which `As`
may not share. On a field whose type is a `Substitutes` key, an option
`encoding/json` heeds is an error; one it ignores (`K` has its own codec) has
no effect, and the field is substituted as usual. Every table type has its own
codec, so on them the option never has an effect.

**Not covered.** An entry always names an `As` Go type: there are no
raw-schema entries and no `Null`-only entries. Types outside the table, such as
pgx v4's `github.com/jackc/pgtype`, `pgtype.Point` or guregu/null's `zero`
types, are described as without it; give them an entry.

### The built-in table

Rows match by import path and type name, so a release under the same import
path matches its row. The reflector imports none of these packages. The
version listed is the one `reflector/compat` tests against: for every row, what
`encoding/json` writes, valid and null, at a field, as slice elements and as
map values, is validated against the reflected schema with formats asserted.

| Package (version tested) | Type | `As` | `Null` |
| --- | --- | --- | --- |
| `github.com/jackc/pgx/v5/pgtype` (v5.13.0) | `Text` | `string` | yes |
| | `Bool` | `bool` | yes |
| | `Int2`, `Int4`, `Int8` | `int16`, `int32`, `int64` | yes |
| | `Uint32` | `uint32` | yes |
| | `Float4`, `Float8`, `Numeric` | `float64` | yes |
| | `Timestamptz` | `time.Time` | yes |
| | `Timestamp` | `string`: it writes no zone, so its text is not an RFC 3339 date-time | yes |
| | `Date` | `{"type":"string","format":"date"}` | yes |
| | `UUID` | `{"type":"string","format":"uuid","examples":[…]}` | yes |
| `github.com/google/uuid` (v1.6.0), `github.com/gofrs/uuid` (v4.4.0), `github.com/gofrs/uuid/v5` (v5.5.1) | `NullUUID` | `{"type":"string","format":"uuid","examples":[…]}` | yes |
| `github.com/shopspring/decimal` (v1.6.0) | `Decimal` | `string` | no |
| | `NullDecimal` | `string` | yes |
| `gorm.io/gorm` (v1.31.2) | `DeletedAt` | `time.Time` | yes |
| `gorm.io/datatypes` (v1.2.7) | `JSON` | `any` | no |
| | `Date` | `time.Time`: it writes a full RFC 3339 date-time, not a date | no |
| | `Time`, `URL` | `string` | no |
| `github.com/guregu/null/v6` (v6.0.0), `github.com/guregu/null/v5` (v5.0.0) | `String`, `Int` (and its alias `Int64`), `Int16`, `Int32`, `Byte`, `Float`, `Bool`, `Time` | `string`, `int64`, `int16`, `int32`, `uint8`, `float64`, `bool`, `time.Time` | yes |
| `gopkg.in/guregu/null.v4` (v4.0.0), `github.com/guregu/null` (v4.0.0+incompatible) | `String`, `Int`, `Float`, `Bool`, `Time` | `string`, `int64`, `float64`, `bool`, `time.Time` | yes |

The uuid and date schemas are the ones rule 3 gives `uuid.UUID` and swaggest's
`Date`, but inline at every reach: they claim no component. Values some rows
write outside their schema are listed under "Known boundaries".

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

- **The dialect's `ref` tag passes through.** `ref:"X"` on a field (and
  `items.ref`, `additionalProperties.ref`) yields a `$ref` to `X`, the target
  read with or without a `#/definitions/` or `#/components/schemas/` prefix,
  with none of the `component` tag's checks besides the name: a target that is
  not a valid component name, other than one into another document, is
  refused at the field (`reflector: <path>: tag
  ref: apidoc: invalid component name "bad name": …`, wrapping
  `apidoc.ErrInvalidComponentName`, see "Errors"); a target in another
  document, one that does not start with `#` and holds a `:`, `/` or `#`, is
  refused with the fix the next boundary names. There is no guard against a
  value that already reflects to a component. An `enum` tag beside it, and the
  properties, items, a map's `additionalProperties`, an enum or arms of an
  inline type it replaces, are refused (see "Errors"). Like `component`, the
  `$ref` keeps the field's annotations; unlike it, it also keeps the keywords
  the field's tags set, and on a blank `_` field the `additionalProperties`
  tag (`{"$ref":…,"additionalProperties":false}`, which under JSON Schema
  2020-12 admits no property at all). Only the keywords a replaced scalar
  derives give way (an integer kind's format and bounds, a byte slice's base64
  `contentEncoding`, `time.Time`'s `date-time`): `ref:"X"` on an `int8` is a
  bare `$ref`, while `maximum:"5"` or `format:"int8"` beside it stays. The
  supported way to point a field at a named component is `component`;
  combining both on one field is an error. A `$ref` the reflector does not
  produce itself (this tag, or one a Preparer writes) is wrapped as nullable
  only when the same call also emits the named component, so the holder can
  reflect differently in two calls, which the huma bridge refuses as a
  re-registration.
- **A `$ref` into another document is not resolved.** A reference names a
  component of the same document: apidoc keeps a component name, and huma's
  validator resolves only `#/components/schemas/`. A declared `$ref` that does
  not start with `#`, as a schema, at a schema position inside a typeless
  fragment or in a Preparer's result, and a `ref` tag target that is a URI or
  a path, are refused with the working fix: copy that schema into the
  document under a component name with
  `Components.Add(<Name>, apidoc.RawFragment(...))` and reference it by that
  name (see "Rejected constructs" and
  "Errors"). `Components.ExternalRefs` whitelists component names of the same
  document, not other documents.
- **A null `default` or `const` cannot be written.** The IR reads a nil
  `Default` or `Const` as absent, so `default:"null"` and `const:"null"` are
  refused even where null is admitted (`*int`, an element that admits null, a
  node typed exactly null, a node with no type); an `example:"null"` there is written as
  `"examples":[null]` (see "Errors").
- **An empty `Enum` in a swaggest `jsonschema.Schema` is lost.** A
  `JSONSchema()` returning `Enum: []any{}` declares a schema that admits no
  value, but swaggest's own encoder leaves the empty list out before the walk
  reads the schema, so the type is described without it, not refused. Write a
  non-empty enum, or drop it.
- **A schema method that recurses forever** ends the process with a `stack
  overflow`, which no `recover` can catch.
- **Values outside a built-in row.** A few values the table's types write
  fail the schema of their row: `pgtype.Numeric` writes `"NaN"`, `"Infinity"`
  and `"-Infinity"` as strings, not numbers; `pgtype.Timestamptz` and
  `pgtype.Date` write `"infinity"` and `"-infinity"`, which fail the
  `date-time` and `date` formats; and with `decimal.MarshalJSONWithoutQuotes`
  set, `Decimal` and `NullDecimal` write a number instead of a string.
  `reflector/compat` pins each as an expected failure. `pgtype.Timestamp`'s infinities are not
  among them: its `As` is a plain string. Where such values occur, a
  `Substitutes` entry with a wider `As` (`any` gives `{}`) or a `Set` delta on
  the field describes them.
- **Values the schema admits and `encoding/json` refuses.** A number's schema
  carries its JSON type and the range derived from the kind, not every limit
  of the decoder. JSON Schema counts `5.0` and `1e2` as integers, so an `int`
  admits them; `int64` has no bound and `uint64` no upper bound, so
  `9223372036854775808` passes as an `int64` and `18446744073709551616` as a
  `uint64`; a `float32` is `{"type":"number"}`, so `1e39` passes; and an
  integer field with the `,string` option is `{"type":"string"}`, so `"x"`
  passes. `encoding/json` refuses each of them, on Go 1.27's default
  implementation and on the legacy one (Go 1.26, `GOEXPERIMENT=nojsonv2`)
  alike. The huma bridge answers them with a 422 (see
  [adapters-huma.md → Config](adapters-huma.md#config-configgo)).
- **One component per type, whatever forms it is written in.** A type has
  one component, while `encoding/json` writes it in another form where rule 5
  hides a pointer-receiver write method on it or on a value it holds by
  value (see "Positions and rules"). The walk refuses the shapes below on
  purpose, with the nested-form error (see "Errors") unless another error is
  named, rather than describe a value with a form no component holds. Each
  has a fix that gives a document:
  - A type written as a string at its addressable reaches and as an object
    that holds itself inside map values: `type Node struct{ Kids
    map[string]Node }` with a pointer `MarshalText`, held as `struct{ P *Node;
    M map[string]Node }`. Fix: hold it through a pointer inside map values,
    `map[string]*Node`.
  - A type that holds itself inside map values and holds by value a type
    whose form depends on the position, such as `big.Int` with its pointer
    `MarshalJSON` (acknowledged in `Reflector.Marshalers`), reached at a root
    or a field: `type Acct struct{ Bal big.Int; Sub map[string]Acct }` held as
    `struct{ A Acct }`. Fix: `Sub map[string]*Acct`.
  - A named slice with a pointer `MarshalText` held by a type met inside map
    values, where the slice is written as its elements, which are addressable
    and so write their type in its other form, while that type's map values
    hold it again: `type Item struct{ P PT; Y map[string]Owner }`, `type Owner
    struct{ M map[string]Item; S Items }`, `type Items []Item`, `Items` and
    `PT` with a pointer `MarshalText`, with `Owner` also a root or a field (a
    holder of `map[string]Item` alone is a document). Fix: hold either type
    through a pointer inside map values, `Y map[string]*Owner`, or
    `map[string]*Item` wherever `Item` is a map value, as the error names.
  - A type whose map-value form holds it through another type that a
    template value holds by value, beside another reach of the type: `type A
    struct{ P PT; M map[string]B }` and `type B struct{ A A }`, a holder with
    `map[string]A` and an arm returning `tpl{V: B{}}`, and `A` also a root or a
    field. Fix: hold `A` through a pointer in the holder's map values,
    `map[string]*A`; a pointer in the template, `tpl{V: &B{}}`, leaves the
    shape refused. A type met only by value in a template value that holds it
    again and inside map values, `type M struct{ C HS; X any; Kids
    map[string]M }` with an arm returning `tpl{V: M{X: M{}}}`, `HS` a named
    slice with a pointer `MarshalText`, needs a pointer in both: `map[K]*M` at
    every map value and `tpl{V: M{X: &M{}}}`.
  - A struct that does not hold itself again, met by value both in a
    template value and inside map values, with a field tag that fits only the
    form written there: `type N struct{ C HS }` with `minItems:"1"` on `C`,
    which both write as the array. The walk builds `N`'s definition, the form
    it has where it is addressable, which no reach writes, and the tag fails
    the call there: `tag minItems does not apply to a string`. Fix: give the
    template value a type of its own, `type NT N` and `tpl{V: NT{}}`, so that
    each type is met where it is not addressable in one way only.
- **A rejected reach depends on the call's other roots.** When a field's tags
  reject a type's schema method at a reach behind two pointers, or inside a
  tagged unexported embed, the bytes written at that reach can depend on
  which other roots the call has; the order of the roots within one call
  does not change them. When every reach of the type is rejected, its
  definition leaves out only the rejected method and the reach takes its
  reference; when another reach keeps the method, the rejected reach is
  described without any of the type's methods (see "Receivers" under "Schema
  methods"). Another root whose own field rejects a type that holds this one
  can change which of the two applies. A `Q` with `JSONSchemaOneOf` arms and
  a Preparer that describes its reaches but not its definition, held as
  `struct{ A **Q }` with `doc:"x"` on `A`, which disagrees with that
  description: alone, `a` is a `$ref` to `Q`, the arms without the Preparer;
  beside a root that holds `Q` by value, `a` is the object of `Q`'s fields,
  with no arms. Workaround: give the rejected field a type of its own, or
  drop the conflicting tag, so that no reach rejects the method.

## Conformance

This implementation passes `apidoc/reflectortest` in full
(`reflectortest.Run(t, &reflector.Reflector{})` is the module's own executable
specification). A custom `apidoc.Reflector` for another documentation stack
should pass the same harness; the harness and the interface contract are
documented with the `apidoc` module.
