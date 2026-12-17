# Changelog

All notable changes to wireleaf. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); while the project is
v0, a minor release may change exported APIs and the bytes of documents.

Each release tags the core as `vX.Y.Z` and the nested modules under their
prefix: `jsonshape/`, `reflector/`, `apidoc/crosscheck/`, `adapters/huma/`.
`reflector/compat` and `examples` are never tagged and are not for import.

## [0.8.2] - 2026-12-16

Tags: `v0.8.2`, `jsonshape/v0.8.2`, `reflector/v0.8.2`,
`apidoc/crosscheck/v0.8.2`, `adapters/huma/v0.8.2`.

This release carries or refuses every keyword of a declared schema, reads a
`$ref` only at schema positions, describes what huma generates itself as
`encoding/json` writes it, makes union and reference null independent of
reach order, and turns overflows and hangs into errors that name the fix.

### Added

- A keyword a declared schema (`JSONSchema`, `JSONSchemaBytes`, a Preparer's
  result) puts on a node that cannot carry it fails with `keyword "<k>" is not
  representable on <a $ref|anyOf|...|a scalar>; drop it, or list it in an
  allOf arm of its own`, since it was dropped silently (`required` or `type`
  beside `$ref`, `type` beside `anyOf`, `required` on a map). It replaces
  `$ref combined with a structural keyword is not representable`.
- Declarations JSON Schema 2020-12 forbids, or that admit nothing, are
  refused with their fix: an empty `enum`, `anyOf`/`oneOf`/`allOf` or `type`
  list, an `Enum()` or arms method returning nothing, `"items": false`
  (`"maxItems":0`), a `null` `const` or `default`, a `type` listing another
  type beside `object` or `array`, and a tuple-form `items` (`prefixItems`),
  also inside `RawFragment` and `OpaqueFragment`.
- An `Enum()`/`NamedEnum()` beside `JSONSchemaOneOf`/`AnyOf`/`AllOf`, or left
  by a Preparer beside its arms or `$ref`, is refused, as the arms dropped it;
  so is a `,string` field of a type whose own schema method describes the
  unquoted value, and a `ref` tag replacing a type with properties, items, a
  map's values, an enum or arms (`map[string]T` with `ref` was a bare `$ref`).
- A `$ref` into another document (an absolute URI, `other.json#/X`, a bare
  `X`) is refused in declarations, `ref` tags, `RawFragment`, `Schema.Set`
  and `OpaqueFragment`, and `RefTo`/`Schema.Ref` panic on a URI or path, each
  naming the fix, since huma resolves only `#/components/schemas/`. Another
  declared `$ref` than `#/definitions/<Name>` "names no component".
- On huma's own path, a slice, array, map or struct kind with an
  unacknowledged JSON writer panics with `adapters/huma: describing <T>:
  reflector: unacknowledged marshalers: ...`, as it does as a field. Through
  `humav2.Register` directly, a `big.Int`/`big.Float` held by value as the
  body or an array element panics with `... is held by value as the body
  itself, ...; hold it through a pointer (Body *big.Float), or, for a request
  body, register the operation through adapters/huma's Register` (`[N]*T` for
  an element); a map value gets the reflector's report.
- A reached type whose component name the set holds under another schema
  panics instead of taking a `$ref` to the other type's component, which the
  bytes then failed: any named type the reflector defines, `url.URL` beside
  an application `URL` and a type reached through an unexported embed
  included, in either order. The set's own bindings decide, so a bound type
  registers however it is reached, as a template arm too. The panic names
  both types: `rename whichever of <T> and <U> is yours, or bind it to a
  component of its own with RegisterType and Add that component`.
- Documented boundaries: huma validates no object or array keyword without a
  `type`, nor a keyword beside a `$ref`; request input `encoding/json` reads
  beyond the document is a 422; a nil `Body *T` writes `null` against a bare
  `$ref`; the shapes one component per type refuses, each with its fix.

### Changed

- A declaration without `type` stays typeless: `{"properties":...}`,
  `{"items":...}` and `{"additionalProperties":...}`, declared or in
  `RawFragment`, lose the added `"type":"object"`/`"array"`, which refused
  values they admit; `apidoc.Nullable` leaves them as they are, and their
  constraint tags apply to the node itself.
- `additionalProperties` is carried on every kind, a `$ref` included, where
  it was dropped. Walked keys a Preparer leaves unchanged give way to the
  `$ref` or arms it writes, so a no-op Preparer equals none.
- A `$ref` inside data (`x-` values, `const`, `default`, `enum`, `examples`)
  is kept as written, not rewritten or checked by `Components.Verify`. A
  `,string` field carries its type's `Title()`, `Description()` and
  `NamedEnum()` names (`x-enum-names`).
- A nullable `oneOf`/`anyOf` gains no null arm beside one that admits null (a
  typeless arm, a `$ref` to a typeless or null-admitting union), in every
  order. A `component`-tagged element whose schema admits null is
  `anyOf[$ref, null]`. A reference takes the null of its emitted component,
  and a `$ref` name resolves only to an emitted component.
- When a field's tags reject a schema method behind two pointers, the type's
  component keeps the method for its other reaches and that field is
  described without the type's methods.
- huma bridge, on huma's own path: a slice, array or map with a text writer,
  `net.IP` included, is `{"type":"string"}` without huma's `format`; one its
  own write method writes admits `null` only behind a pointer, request side
  included. A `wfhuma.Register` response type with read methods only is the
  kind it writes.
- huma bridge: a struct kind is what `encoding/json` writes there: `*big.Int`
  is `{"type":["integer","null"]}`, a `url.URL` body a `URL` component,
  `netip.Addr` a plain string. A response header or text form field under
  `wfhuma.Register` keeps huma's answer.
- huma bridge: in a `wfhuma.Register` response body a named slice, array or
  map that holds itself is its reflector component, where it panicked, and
  elements of an acknowledged JSON-writer container skip read-side reports.

### Fixed

- A type that reaches itself through pointers and unnamed containers only
  (`type P *P`, `type Q *[]Q`) fails with `<T> reaches itself through
  pointers and unnamed slices, arrays or maps only, ...` instead of
  overflowing the stack or hanging; such a `Substitutes` key is refused.
- `JSONSchemaOneOf`/`AnyOf`/`AllOf` types whose templates name each other no
  longer overflow the stack when reached as fields, elements or roots.
- `wfhuma.Register` panics with the wrap fix on a self-holding input field,
  output field other than `Body`/`Status`, multipart form field or header
  struct, where huma's own walks never ended.
- A request type with a JSON read method beside `UnmarshalText` is its kind,
  not huma's string, which answered the numbers it reads with a 422.
- A pointer to a self-writing slice, map or array admits `null` whatever
  `huma.DefaultArrayNullable` says, as `encoding/json` writes a nil one so.
- An element retried inline inside a tagged unexported embed keeps its
  type's `Enum()` values; a `json:"-"` field is no longer dereferenced.

### Upgrading

1. Regenerate committed documents and snapshots: typeless declarations lose
   `type`, `$ref`s in `x-` values stay as declared, `additionalProperties`
   beside `$ref` appears, `,string` fields gain annotations, second null arms
   go, and huma's own bodies change as listed above.
2. Declared-keyword errors: drop the keyword or move it into its own arm,
   `{"allOf":[{"$ref":"#/definitions/X"},{"required":["a"]}]}`; for a
   nullable reference "write anyOf [{"$ref":...},{"type":"null"}]".
3. `Enum()` beside arms: "drop the method, or give the values and the arms
   types of their own and list both in JSONSchemaAllOf". `,string` on such a
   type: "drop the ,string option or the method".
4. A bare `{"$ref":"User"}`: write `RefTo("User")`. Another document's
   schema: "copy that schema into the document with Components.Add(<Name>,
   RawFragment(...))". Check `$ref`s inside `x-` values in your own tests.
5. A pointer cycle: "hold the recursive part in a named struct type, such as
   type T struct{ Items []T }, or make a named slice or map the recursive
   element"; a self-holding huma field: "wrap the recursive part".
6. Unacknowledged marshalers on huma's path: a `Substitutes` entry (`As:
   string` for a decimal-like struct) or `Marshalers` with a `Set` delta. A
   by-value `big.Int` or a name clash: apply the fix its panic names.
7. huma clients: `*big.Int` is an integer, a `url.URL` body an object
   (declare `string` to keep the URL string), a self-writing request slice or
   map refuses `null`. Declare `type` where huma should validate an object or
   array, and a `*url.URL` header under `humav2.Register` as `url.URL`.

## [0.8.1] - 2026-12-16

Tags: `v0.8.1`, `jsonshape/v0.8.1`, `reflector/v0.8.1`,
`apidoc/crosscheck/v0.8.1`, `adapters/huma/v0.8.1`.

This release follows the `encoding/json/v2` methods (`MarshalJSONTo`,
`AppendText`, `UnmarshalJSONFrom`) where Go 1.27's default `encoding/json`
calls them, writes a null-only schema in one spelling, checks huma bodies
against what huma marshals and decodes, makes `ReflectComponents` independent
of root order around map values, and types the location of reflection errors.

### Added

- `wfhuma.Register` panics when a response body holds a struct by value (the
  body itself, a map value or an array element) whose write method needs a
  pointer, because huma marshals a copy and `encoding/json` never calls that
  method on it.
- A reflection error `<T> is held here inside its own form in a template
  value, ...` for a template value nesting `T` in its own form where it is
  written in another form than its component, which it cannot refer to.
- `reflector.PathError{Path, Err}`: every error of the form `reflector:
  <path>: ...` is one, so `errors.As` reads the location instead of the text.
- `(*wfhuma.Registry).CheckParams(in reflect.Type) error` runs `Register`'s
  parameter tag check for operations registered with `humav2.Register`
  directly, which were never checked.
- `jsonshape.Codec.Writer(addressable)` (`NoWriter`, `JSONWriter`,
  `TextWriter`) names the write method `encoding/json` calls at a position.
- CI watches the built-in table's libraries: a weekly Dependabot PR runs the
  oracle tests on each release, and an issue flags each new major.

### Changed

- A null-only schema is written as `{"type":"null","enum":[null]}`
  everywhere, as huma already did, because huma's validator accepts any value
  on a bare `{"type":"null"}`; opaque fragments are written as given.
- On Go 1.27's default build, `MarshalJSONTo` is a JSON writer called before
  `MarshalText` and reported by the marshaler check, a type with `AppendText`
  and no JSON writer is `{"type":"string"}`, and a struct embedding a
  non-struct `MarshalJSONTo` type is `{}`, because `encoding/json` v2 calls
  them. `DefaultNullability` counts these methods only on that build, and a
  `MarshalJSONTo` with another signature on none.
- A pointer-receiver write method hidden at a position falls through to the
  next method `encoding/json` calls there, and an acknowledged `[]byte`
  marshaler is the base64 string its delta is based on.
- The huma bridge reads the write method from `jsonshape`. A top-level
  response body is not addressable, a request body registered through
  `Register` is addressable at every depth and described by its read methods
  (one type on both sides gets each form in its own schema), and an unnamed
  map body refers to its values' component only for a value held by value
  inside them. A `[N]byte` or named byte slice with a read method is the
  array `encoding/json` writes, not a base64 string.
- A type met only where it is not addressable (map values, values a template's
  interface holds by value) has its form there as its component, which map
  values of that form refer to, not an addressable form no reach writes.
- Tag-parse, `examples` parse and `Substitutes` `,string` errors name the
  field (`reflector: T.limit: failed to parse int value abc in tag ...`), so a
  `Register` parameter panic names the parameter. A JSON-array `enum` on a
  container hints `put the values on the elements with items.enum`, and a
  parameter error adds `; on a parameter, drop the tag` to such hints.

### Fixed

- A type declaring `{"type":"null"}` no longer fails with `invalid scalar
  node`, its value tags are read instead of dropped, and its enum spelling
  reads as the plain one, so a `oneOf` with such an arm no longer matches null
  twice.
- `ReflectComponents` gives one result in every root order where a struct is
  a map value and is held in a template value or a named slice element:
  documents that `encoding/json`'s output failed, and internal errors, are
  now a matching document or the "another form inside a map value" error.
- A struct met only where it is not addressable is judged in that form in
  every root order, and is no longer refused for a tag, an `Enum()` or a
  schema method of its addressable form, which no reach writes.
- `[]**E` and `map[string]**E` elements with element tags keep `E`'s `Enum()`
  values, with null added.
- A type that holds itself through containers alone (`type L []L`) panics at
  registration where huma's request walk would overflow the stack: anywhere in
  a request body or a `humav2.Register` body. A `Register` response body is
  refused only along its inline container chain and for a pointer cycle, since
  the reflector describes other struct fields. `apidoc.DerefType` panics on
  `type P *P` instead of looping.
- `UnmarshalJSONFrom` counts as a read method on Go 1.27's default build, and
  the text-unmarshaler label skips a value inside an interface and, on that
  build, a type whose `AppendText` writes what `UnmarshalText` reads.
- The huma bridge no longer looks for a component's owner inside a type that
  declares its own schema, which the reflector never reads.

### Upgrading

1. Regenerate committed documents and snapshots: every null arm changes from
   `{"type":"null"}` to `{"type":"null","enum":[null]}`. A type declaring the
   enum spelling is now inlined, not a component. On Go 1.27's default build
   `AppendText` types become strings; `nojsonv2` and Go 1.26 are unchanged.
2. A marshaler-check error for a `MarshalJSONTo` type, or for a request
   `Body T` with a pointer-receiver JSON writer: acknowledge `T` in
   `Reflector.Marshalers` with a `Set` delta, or describe it in `Substitutes`.
3. On a type admitting only null, drop `default`, `const`, non-null
   `example`/`enum` and constraint or element tags: `tag <k> value null is not
   supported: ...; drop the tag`, `value <v> is not null` and `does not apply
   to null`.
4. Registration panics name their fix. `is held by value in the response
   body`: "declare the field as Body *T", hold values as `map[K]*T` or `[N]*T`,
   acknowledging `T`, or "give the method a value receiver". `holds itself`:
   "wrap the recursive part in a named struct type".
5. The "another form inside a map value" error now appears in every root
   order: hold the type as `map[K]*T`. `is held here inside its own form in a
   template value`: hold the inner value through a pointer
   (`tpl{V: A{X: &A{}}}`), or by value with no pointer up to the interface.
6. Tests matching tag-parse, `examples` or `Substitutes` error texts: match
   `*reflector.PathError` with `errors.As`. With `humav2.Register`, call
   `wfhuma.BridgeOf(api.OpenAPI()).CheckParams(reflect.TypeFor[In]())`.

## [0.8.0] - 2026-12-15

Tags: `v0.8.0`, `jsonshape/v0.8.0`, `reflector/v0.8.0`,
`apidoc/crosscheck/v0.8.0`, `adapters/huma/v0.8.0`.

This release aligns documents with the OpenAPI 3.1 specification (JSON Schema
2020-12) and with what `encoding/json` writes and reads, and changes documents
and adds errors without compatibility shims.

### Added

- `apidoc.ValidateComponentName` and the sentinel
  `apidoc.ErrInvalidComponentName` check a name against `^[a-zA-Z0-9._-]+$`,
  the key pattern OpenAPI 3.1 requires for Components Object entries.
- Integer properties carry their Format Registry `format` (`int8` to `uint64`;
  `int` and `uint` follow the platform word size), `Enum()` types included, and
  8-, 16- and 32-bit kinds carry their exact `minimum` and `maximum`, because
  `encoding/json` refuses an out-of-range number and huma now refuses it too.
- A Go array `[N]T` has `minItems` and `maxItems` of `N`, and a tag giving
  another length is an error, because `encoding/json` writes exactly `N`.
- A built-in substitute row for shopspring `decimal.Decimal`,
  `{"type":"string"}`, because its `MarshalJSON` writes a quoted string.
- The marshaler check reports a type with `UnmarshalText` and no write method,
  because `encoding/json` writes its fields or kind but reads only a string.
- A reflection error for a type whose form inside map values differs from its
  component and holds the type again other than through another component,
  because that nested value has no component to refer to.

### Changed

- `apidoc.DefaultNullability` makes a slice, map or `[]byte` field without
  `omitempty` or `omitzero` required and nullable, and an interface field
  nullable, because `encoding/json` writes a nil one as `null`. A type with its
  own codec method keeps its verdict. The reflector, `graph.Compile` and the
  huma bridge follow, so a request with `"tags":null` now validates.
- Slice and array items and map values admit `null` when the element is a
  codec-less slice, map, `[]byte` or interface, as pointer elements already did.
- `omitempty` on a struct (`time.Time` included) or a non-empty array no longer
  makes a field optional, and fields promoted through an embedded pointer are
  optional, because that is what `encoding/json` omits.
- Byte slices are `{"type":"string","contentEncoding":"base64"}` instead of
  `"format":"base64"`, because OpenAPI 3.1 gives `format` no effect on content
  encoding. huma emits the same.
- The marshaler check always runs, in `ReflectComponents`, `Reflect[T]`,
  `ReflectType` and the huma bridge's default reflector, because a type that
  writes its own JSON is otherwise documented from fields it never writes.
- A type is described by the write method `encoding/json` calls at each
  position: a `MarshalText` without `MarshalJSON` is a string everywhere, a
  struct with `MarshalText` requested as a root is a string component, and a
  struct with only `(*T).UnmarshalText` is the object of its fields.
- Everything reached by value from a map value, at any depth, is described as
  its fields or kind, never by a component of another form, because
  `encoding/json` calls no pointer-receiver write method on it there.
- An `InlineJSONSchema()` type with a pointer-receiver write method closes a
  cycle only when the same form recurs, so inline types on such a path whose
  schema is finite stay inline instead of becoming components.
- Every struct tag is judged by the JSON type the node is written as. A keyword
  that does not apply to it, a key under `items.` or `additionalProperties.`
  without that element, and an `enum` tag on a `$ref` are errors, because a
  validator would ignore them.
- On an integer, a `format` tag must be a Format Registry integer format that
  fits the Go kind (`int32` on an `int64`) and narrows the derived bounds, and
  a bound tag must lie in the range (an exclusive one may sit one outside),
  because `encoding/json` cannot decode a value beyond it.
- `default`, `const`, `example`, `examples` and `enum` values, and `Enum()`
  values, must have the node's JSON type and lie in a sized integer kind's
  range, so `default:"5.5"` on an `int` is an error.
- Tags that JSON Schema forbids or that no written value meets are errors:
  `NaN` and `Inf`, a negative count, a `multipleOf` of zero or below, an empty
  or repeating `enum`, `default:"null"`, `const:"null"`, a null value where
  the node admits none, a non-array `examples`, and padded value tags.
- A `ref` tag also takes `#/components/schemas/Name`, and its `$ref` keeps only
  annotations and the keywords its tags set, because OpenAPI 3.1 applies
  keywords beside a `$ref` to the target too.
- `Components` registration, `ValidateComponent` and the reflector refuse a
  component name or `$ref` target outside the OpenAPI alphabet, because it
  breaks the `#/components/schemas/...` pointer. Generic names keep non-ASCII
  letters, so `Page[pkg.Ünit]` no longer collides with `Page[Nit]`.
- A `PrepareJSONSchema` method receives integer schemas with `format` and
  bounds; when it retypes the node, the reflector removes them.
- huma request bodies decode with case-sensitive keys on both `encoding/json`
  implementations, because validation already treated a mis-cased key as
  unknown and its field's constraints went unchecked.
- On huma's own path (top-level bodies, their elements and map values,
  parameters) the bridge applies the reflector's null whatever
  `huma.DefaultArrayNullable` says, and its integer `format` and range, so
  `?q=200` on an `int8` is a 422 instead of reaching the handler as `-56`.
- The bridge's `Register` checks each parameter field's tags with the
  reflector and panics at registration, because huma applied them unchecked:
  `default:"300"` on an `int8` documented `44` and failed requests without it.

### Fixed

- `math/big.Int` is `{"type":"integer"}` where its `MarshalJSON` is visible,
  because it writes a bare number; its string schema rejected huma bodies.
- An `enum` comma list is parsed by the node's JSON type: `*int` with
  `enum:"1,2"` is `[1,2,null]`, and a `bool` list gives booleans, where the
  strings it gave before matched no value.
- `example:"null"` writes `"examples":[null]` where null is admitted, and
  `default`, `const`, `example`, `examples` and `doc` under `items.` or
  `additionalProperties.` apply to the element, where they were dropped.
- Arms of `JSONSchemaOneOf`/`AnyOf`/`AllOf` that replace an unsigned integer no
  longer leave a stray `minimum: 0` beside them.
- `ReflectComponents` gives the same document and error whatever the order of
  its roots, which it walks by package path, type spelling, then fields and
  method names, because the first reach of a form could decide the result.
- Cycles of `InlineJSONSchema()` types and groups of types whose component is
  their map-value form no longer cost factorial time (10 dense types: 30 s).
- A struct met only inside map values has its tags judged against the form
  written there, and an inline type that alone closes a map-value cycle
  becomes a component instead of failing the call.
- Inside a map value, a field of a slice or map type with pointer-receiver
  write methods only admits `null` without an omit option, as do huma array
  elements held there, because `encoding/json` calls none of the methods.
- huma parameter schemas admit no `null`, because a parameter value is a
  string and cannot be JSON null; body schemas keep theirs.
- On huma's own path a scalar, byte array or byte slice with a write method is
  described as `encoding/json` writes it at its position, `[N]byte` is an
  array of integers and `*[N]T` admits `null`, so valid bodies pass.
- A huma parameter of a type with codec methods is its kind, and an
  `http.Cookie` parameter a string, because huma parses them so; a
  `TextUnmarshaler` integer parameter was a string and refused every value.
- The bracket `where` syntax is documented as a wireleaf convention, because
  OpenAPI 3.1.1 leaves nested `deepObject` undefined.

### Removed

- `Reflector.StrictMarshalers`, because the check always runs; `Marshalers`
  still acknowledges types.
- `apidoc.NilAsNull`, because its rule is now the default.
- `required` and `nullable` struct tags, at every prefix, because omit options
  and the Go type already decide both; they were parsed and ignored.
- The guard that compared tags, `Enum()` values and Preparer results with the
  old swaggest JSON type, and its `constrains a <old>` error.

### Upgrading

1. Regenerate committed documents and refresh schema snapshots. A generator
   keyed on `format: base64` should key on `contentEncoding`. Through huma, an
   out-of-range integer, a non-base64 string and an array of another length
   are refused, and `big.Int` takes a number. A `ref` tag to a component that
   is now inline needs the type made a component by other means.
2. Remove `required` and `nullable` tags, huma's own on body types included:
   use `omitempty`/`omitzero` for an optional field, and a pointer or a custom
   `NullabilityPolicy` for null. A field that must stay non-null needs an omit
   option or a codec method.
3. For each type the marshaler check reports, add it to `Marshalers` with a
   `Set` delta, give it a `Substitutes` entry, or declare its schema. Under
   huma, pass that reflector through `WithReflector`; the check now covers
   `MarshalJSON` scalars on huma's own path and bound parameter types with a
   checked tag. Wrap a text-marshaling struct used as a graph node, `SchemaFor`
   root, `FieldUnion` or `Set` target. Re-check entries for types inside map
   values, and widen `decimal.Decimal`'s `As` under `MarshalJSONWithoutQuotes`.
4. Fix the tags the new checks refuse; `docs/reflector.md` lists each message
   with its fix. Write `enum:"1,2"`, not `enum:"1, 2"`, move an `enum` on a
   `$ref` to the target's `Enum()`, and keep integer bounds and formats within
   the Go kind. Parameter tags are now checked at registration through the
   bridge's `Register`: fix the tag, or declare the parameter with a type it
   applies to. Tests that match error texts need the new ones.
5. Rename component names outside the alphabet through `ReflectComponents`'
   overrides, a `Components.RegisterType` binding, or the Go type. Bind a
   recursive `Union` variant or `FieldUnion` type whose Go name is outside it.
6. Request decoding is case-sensitive: clients send the documented names. A
   mis-cased key is an additional property, ignored by open objects and a 422
   under `CloseObjects`. A `case:ignore` field still reads any casing, without
   its constraints for such a key unless objects are closed.
7. Delete `StrictMarshalers: true`, and replace `apidoc.NilAsNull(base)` with
   `base`. A custom reflector tested with `apidoc/reflectortest` must apply the
   new nullability rules.
8. Where the nested map value error appears, hold the type through a pointer
   inside map values (`map[K]*T`). A huma body or map value whose
   pointer-receiver `MarshalText` must run needs a value receiver or a
   pointer, and a marshal-only text scalar in a request needs `UnmarshalText`.

## [0.7.0] - 2026-12-15

Tags: `v0.7.0`, `jsonshape/v0.7.0` (first tag of the module), `reflector/v0.7.0`,
`apidoc/crosscheck/v0.7.0`, `adapters/huma/v0.7.0`.

The reflector walks every type the way `encoding/json` writes and reads it,
with its own walker in place of swaggest/jsonschema-go. Declared schemas and
tags keep working; documents change only as listed, each toward the wire bytes.

### Added

- Module `jsonshape` (standard library only): `Fields`, `CodecOf` and `V2`
  report the fields `encoding/json` writes and reads, where a type declares its
  codec methods, and whether the linked `encoding/json` calls the v2 ones.
- `reflector.ComponentName` exposes the component-naming rule.
- `apidoc.VerdictOptionalNull`, returned by `DefaultNullability` for an
  `omitempty`/`omitzero` pointer to a pointer, interface, slice or map (`**T`,
  `*any`, `*[]T`, `*map[K]V`, `*json.RawMessage`), because `encoding/json`
  omits the nil pointer but writes a nil element as `null`. Reflected
  components and graph-derived shapes share the policy, so both gain `null`.
- `apidoc.NilAsNull(base)`: an opt-in policy decorator that makes slice and map
  fields without an omit option nullable, because `encoding/json` writes a nil
  slice or map as `null`. Types with their own codec keep the base verdict.
- `reflector.Reflector.Substitutes` describes a type that writes its own JSON
  by another Go type (`Substitute.As`); `Null` makes its fields, elements and
  map values admit null over the policy. `(*Reflector).SubstituteOf` reports
  the substitute in effect, and the huma bridge follows it.
- A built-in substitute table, matched by import path and type name without
  importing the packages: pgx v5 `pgtype` scalars, `NullUUID` (google, gofrs),
  `decimal.NullDecimal`, gorm `DeletedAt`, `gorm.io/datatypes`, guregu `null`
  v4 to v6. Their fields change from `{String, Valid}`-style objects to
  nullable scalars, because that is what they write.
- A scalar with a visible `MarshalJSON` whose `Enum()` values share one other
  JSON type takes that type, as it writes it: `type Color int` listing strings
  is `{"type":"string","enum":[...]}`.
- An `InlineJSONSchema()` type that reaches itself becomes a component
  referenced by `$ref` instead of recursing without end.

### Changed

- `reflector` no longer requires swaggest/jsonschema-go; its interfaces
  (`JSONSchema`, `PrepareJSONSchema`, `Enum`, ...) are recognised by method set.
- Generic component names spell pointer and slice arguments as `Ptr` and `List`
  (`Opt[*string]` is `OptPtrString`, `Page[[]Leaf]` is `PageListLeaf`), so they
  no longer collide with the plain argument (`Page[Leaf]` is `PageLeaf`).
- A type declaring null beside another type in its own schema gets a definition
  without null, and items, map values, arms and `not` wrap its `$ref` with
  null, so the component no longer depends on reach order.
- Embedded slices, maps and arrays become named properties, and a struct whose
  codec is promoted from an embedded non-struct type is `{}`, as
  `encoding/json` treats them.
- A trivial-schema type (a named scalar) gets a component when requested as a
  root and stays inline elsewhere, through a pointer too.
- A pointer-receiver codec at a map value is ignored, because `encoding/json`
  cannot call it there.
- `StrictMarshalers` no longer reports a text marshaler described as its string,
  and adds two labels for pointer-receiver codecs reached by value or as a map
  value.
- `apidoc/reflectortest.Run` expects a reflector to honour `VerdictOptionalNull`.

### Fixed

Each now matches what `encoding/json` writes: a text marshaler without an
unmarshaler is a string (a struct root stays an object); `json.Number` is a
number; a `,string` field is a string; a named byte slice is a base64 string;
tagged unexported embeds and a field declared before the embed it shadows
follow `encoding/json`; declared schemas apply behind any number of pointers
and are no longer edited; `,embed` fields on Go 1.27 are written in place.

### Upgrading

- Run `go mod tidy` to drop swaggest, then regenerate committed documents.
- To keep a table type non-null (sqlc emits `pgtype` for `NOT NULL` columns
  too), give it a `Substitutes` entry without `Null`.
- Acknowledge newly reported types in `Reflector.Marshalers`.
- Add `overrides` where generic names now collide (`Page[a.Leaf]` and
  `Page[b.Leaf]`).
- A custom reflector that treats every verdict but `VerdictOptional` as
  required fails `reflectortest` until it handles `VerdictOptionalNull`.
- New reflection errors name their input; `docs/reflector.md` lists each with
  its fix. A tag, `Enum()` value or Preparer aimed at a node's old JSON type
  fails with `constrains a <old> but the field is written as a <new>`. In
  `apidoc`, a `json.Number` `FieldUnion` discriminator fails with
  `not a string property`, and a `Set` path through `items` of `[]MyByte`
  with `node has no items schema`.
- `,embed` needs Go 1.27; the legacy `encoding/json` (Go 1.26 or
  `GOEXPERIMENT=nojsonv2`) nests the field, so it is an error there.

## [0.6.0] - 2026-12-13

Tags: `v0.6.0`, `reflector/v0.6.0`, `apidoc/crosscheck/v0.6.0`,
`adapters/huma/v0.6.0`. Only `reflector` changes; no exported API changes.

### Changed

- A pointer element admits null, because `encoding/json` writes `null` for a
  nil element: `[]*Leaf` items are `anyOf[$ref, {"type":"null"}]`, `[]*string`
  items `{"type":["string","null"]}`. This includes huma's `ErrorModel.errors`,
  so every huma document changes.
- Under huma, a `[]*Struct` body with a `null` element passes validation; a
  malformed element yields a coarser `matched none` error at the element.
- A `new(T)` template of a sub-schema exposer no longer admits null, because a
  template is not a wire element.
- A custom `NullabilityPolicy` governs fields only.

### Fixed

- Pointer elements (`[]*string`, `[N]*T`, named) no longer panic the huma
  adapter, and `[]*[]T`, `[]*map[K]V` reflect.
- A named type reached through a pointer element keeps `null` out of its shared
  definition, so output no longer depends on input order and huma no longer
  panics with `re-registered with a different schema`.

### Upgrading

- Regenerate documents and nil-check `[]*T` body elements; use `[]T` to keep
  elements non-null.

## [0.5.0] - 2026-12-13

Tags: `v0.5.0`, `reflector/v0.5.0`, `apidoc/crosscheck/v0.5.0`,
`adapters/huma/v0.5.0`. Only `adapters/huma` changes.

### Changed

- `Errors()`, and the responses `Include()`/`Inputs()` add, document the type
  `huma.NewError` returns, because that is what the server sends. With stock
  huma, errors move from `application/json` `$ref Error` to
  `application/problem+json` `$ref ErrorModel`; `WithErrorType(T)` keeps its
  output unless `T` implements `ContentTypeFilter`.

### Fixed

Each case produced a silently wrong document before:

- a body reaching a struct named like a component bound to another type
  (`ErrorModel`, `ErrorDetail`, or `Error` beside `WithErrorType`) panics;
- an auxiliary component binds to the type the reflector defined under that
  name, not the first same-named type found;
- a body type whose schema the reflector inlines panics naming that cause.

### Upgrading

- Regenerate documents built with `NewConfig` and `Errors()`. On a new panic,
  rename the type or bind it to its own component with `RegisterType`.

## [0.4.0] - 2026-12-12

Tags: `v0.4.0`, `reflector/v0.4.0`, `apidoc/crosscheck/v0.4.0`,
`adapters/huma/v0.4.0`.

### Added

- `apidoc.StringEnum`: a named string set as a typed enum component.
- The `component:"Name"` tag replaces a field value with a `$ref` to a named
  component.
- `apidoc.FieldUnionOf`, `Arm` and `FieldUnion.Schema`: a struct with a
  discriminator and one optional field per kind becomes a `oneOf`.
- `reflector.Reflector.StrictMarshalers`/`Marshalers` (opt-in error for types
  that write their own JSON) and `CloseObjects` (`additionalProperties: false`).
- `adapters/huma`: `WithReflector` and `WithErrorType`; the graph-less path is
  documented and tested end to end.

### Changed

- Only definitions and overridden types claim component names, so same-named
  inlined scalars no longer fail with `claimed by both`.
- A nullable `$ref` keeps its annotations on the `anyOf` wrapper.
- An `enum` tag listing scalars on an array or map is an error, because it used
  to emit an unsatisfiable schema.

### Upgrading

- Regenerate documents; move collection enums to `items.enum` or
  `additionalProperties.enum`.

## Earlier releases

- 0.3.0 (2026-09-14): optional parallel sibling-edge fetching, with
  `WithSequentialFetches(ctx)` in the huma adapter as the per-request off switch.
- 0.2.3 (2026-09-04): `SchemaFor` names every reachable node in the overrides;
  `Union.Schema` resolves arms against a `Components`.
- 0.2.2 (2026-09-04, core and `adapters/huma`): the bridge passes every type
  binding to the reflector as a name override; `Components.TypeNames`.
- 0.2.1 (2026-09-03): `graph.ToOneWire`, `ToManyWire`, `ReverseWire`,
  `InArrayWire` build an edge kind from a run-time wire type.
- 0.2.0 (2026-09-03): filters, sort and pagination inputs, one-to-many and
  many-to-many relations, the declarative `Spec`, the huma `Bound[W]` facade.
- 0.1.0 (2026-09-02): initial release.
