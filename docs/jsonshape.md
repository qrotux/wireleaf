# jsonshape: how encoding/json writes and reads a Go type

## Overview

`jsonshape` is a standard-library-only module (`github.com/qrotux/wireleaf/jsonshape`)
that reports facts about how the linked `encoding/json` treats a Go type. It
imports nothing from wireleaf; `reflector` imports it.

```go
type Field struct {
	Name      string            // the JSON object key
	Index     []int             // for reflect.Value.FieldByIndex; may cross embedded pointers
	Type      reflect.Type      // the field's declared type
	OmitEmpty bool              // the linked encoding/json omits the key for an empty value
	OmitZero  bool              // the linked encoding/json omits the key for a zero value
	AsString  bool              // the string option is in effect: the value is written as a JSON string
	Embed     bool              // a map or json.RawMessage whose members are written in place of the field, after every named field; Name is empty
	Tag       reflect.StructTag // the field's whole struct tag, for keys other than json
}

func Fields(t reflect.Type) []Field

type Method uint8

const (
	NoMethod      Method = iota // neither T nor *T has the method
	ValueMethod                 // T's method set has it, so *T's has it too
	PointerMethod               // only *T's method set has it
)

type Codec struct {
	MarshalJSON       Method // json.Marshaler
	UnmarshalJSON     Method // json.Unmarshaler
	MarshalText       Method // encoding.TextMarshaler
	UnmarshalText     Method // encoding.TextUnmarshaler
	AppendText        Method // encoding.TextAppender
	MarshalJSONTo     Method // MarshalJSONTo(*jsontext.Encoder) error
	UnmarshalJSONFrom Method // UnmarshalJSONFrom(*jsontext.Decoder) error
}

type Writer uint8

const (
	NoWriter   Writer = iota // the kind's own encoding
	JSONWriter               // MarshalJSONTo or MarshalJSON
	TextWriter               // AppendText or MarshalText
)

func CodecOf(t reflect.Type) Codec
func (c Codec) Called(addressable bool) Codec
func (c Codec) Writer(addressable bool) Writer
func V2() bool
```

## Fields

`Fields(t)` returns the fields `encoding/json` writes and reads for `t`, in the
order it writes them. It dereferences pointers; for a non-struct type it
returns nil. The rules are those of `encoding/json`'s `typeFields`:

- **Visibility.** An exported field is included, an unexported one is skipped.
  `json:"-"` skips a field; `json:"-,"` names it `-`.
- **Embedding.** For an anonymous field whose type, after one pointer, is `T`:
  - unexported and `T` is not a struct: skipped, whatever its tag says;
  - `T` is a struct and the tag gives no valid name: its fields are walked in
    place, exported or not, across a pointer embed too;
  - `T` is a struct and the tag names it: an ordinary field under that name,
    exported or not. Go 1.27's default leaves out an unexported one whose type
    has a codec method, or `IsZero` under `omitzero` (see Supported
    toolchains);
  - `T` is not a struct and the field is exported: an ordinary field, named by
    its tag or its type name.
- **Dominance.** For each name, only the fields at the shallowest depth
  compete. A single one wins. Among several, the one tagged with a name wins if
  it is the only tagged one. Otherwise the name is dropped, together with the
  deeper fields of that name. A struct embedded twice at the same depth, as in
  a diamond, therefore drops its fields.
- **Order.** The survivors come in index order: declaration order, with a
  walked embed's fields in its place. The `Embed` field, if any, comes last.
- **The `embed` option.** Only when `V2()`, and only for an exported field
  whose tag gives it no name as the linked `encoding/json` reads names
  (`json:",embed"`, and also `json:"'n',embed"`; `json:"in,embed"` and
  `json:"-,embed"` are ordinary named fields). The v2-backed `encoding/json`
  then drops every other option of the field, and the field's type, after at
  most one unnamed pointer, decides the rest:
  - a struct: its fields are promoted exactly as an anonymous embed's are,
    with the same depth, dominance and order, `Index` crossing the field and
    any pointer, recursively through nested `embed` fields. The struct's own
    codec methods are not used: its fields are written even when it has
    `MarshalJSON`. A nil pointer writes none of them;
  - a map whose key is of string kind and has no codec method on the key type
    or its pointer, or a `json.RawMessage` (`jsontext.Value` on the v2-backed
    implementation); the map type's own codec methods are not used: one
    `Field` with `Embed` set, `Name` empty and `Index` at
    the field, placed last, because its members are written after every named
    field wherever it is declared. Reading puts every member that matches no
    named field into it. Such fields compete by depth like a name: the
    shallowest single one wins, and several at the shallowest depth are all
    dropped, so two at depth 0 write nothing;
  - any other type, such as a slice, an interface, a map with a non-string or
    codec key, or a named pointer type: an ordinary field under its Go name,
    without the other options.

  On legacy `Embed` is never set and such a field is an ordinary field under
  its Go name, as legacy writes it nested.
- **Recursion.** An embed cycle (`type Cyc struct{ *Cyc; V int }`) is cut at
  the first repeat.
- **Names.** A tag name that the legacy `isValidTag` accepts is used as is, and
  an empty one means the Go field name. Any other name is asked of the linked
  `encoding/json`: `Fields` builds, with `reflect.StructOf`, a struct with one
  field `JSONShapeProbe` that carries the original json tag unchanged, marshals
  a non-zero value, and reads the one key written. The key `JSONShapeProbe`
  means the Go field name; any other key is the name. For an embedded struct
  the probe field is an anonymous `struct{ JSONShapeInner int }`, which has no
  methods, and the key `JSONShapeInner` means a walk in place. Since a tag
  name can itself come out as one of these keys, such a key is checked by a
  second probe whose field is named differently: a key that follows the
  rename belongs to the probe, one that stays is the tag's name. When
  `reflect.StructOf` panics or `json.Marshal` fails, the legacy rule holds: the
  Go field name, or a walk in place for an embedded struct. The answer is
  cached per tag and per embed flag.
- **Options.** `omitempty`, `omitzero` and `string` are matched as whole
  words. Every other option, such as `omitempty=1` or ` omitempty` with a
  leading space, is asked of the linked `encoding/json` on its own, through
  the same probe with the option alone in the tag on an `int` field: a key
  missing for `0` means an omit option is recognised, and the option's leading
  word says which; `"1"` for `1` means `string` is recognised. A probe that
  fails recognises nothing, which is the legacy rule. Another probe puts the
  option on a field of type `struct{ JSONShapeInner int }`: the key
  `JSONShapeInner` means the option is read as `embed` (`embed=1` is, `Embed`
  is not). The answer is cached per option.
- **`AsString`.** A recognised `string` takes effect only when the field's
  type, after at most one unnamed pointer, is a bool, integer (`uintptr`
  included), float or string kind, and `CodecOf` on that type reports no
  `MarshalJSON` and no `MarshalText`. When `V2()`, a named pointer type to such
  a kind (`type NP *int`) qualifies too, and the type must also have no
  `AppendText` and no `MarshalJSONTo`. `json.Number` is the exception: its
  v2-backed `MarshalJSONTo` honours the string option, so `,string` on it takes
  effect on both implementations. Any other `MarshalJSONTo` is assumed to
  ignore the option; one that reads the encoder's options to quote is not
  followed. Otherwise `encoding/json` ignores the option, and so does
  `AsString`. The codec check looks at the pointer form, so a pointer-receiver
  marshaler counts even where `encoding/json` writes a non-addressable value
  without it.

`Fields` describes the struct's own fields whatever codec methods `t` has: when
`t` writes or reads through its own or a promoted marshaler, `encoding/json`
does not use these fields for `t`, and `CodecOf` says so.

Every call returns a fresh slice with fresh `Index` slices, so a caller cannot
edit the cached result. The cache is keyed by type and safe for concurrent use.

**Reading.** On decode, `encoding/json` matches incoming keys against the same
names case-insensitively, except for a field tagged `case:strict` on Go 1.27's
default (see Supported toolchains); `Fields` reports the written name.
Decoding a field reached through a nil embedded pointer to an unexported
struct fails, because `encoding/json` cannot allocate that pointer; when a tag
names that pointer itself as the field (`` *in `json:"pin"` ``), both
implementations panic instead. `Fields` still reports such fields, because
they are written whenever the pointer is set.

## CodecOf

Every `Codec` field is a method-set fact, whatever the linked `encoding/json`
does with the method. A field whose meaning depended on the toolchain could not
be narrowed later without a breaking change, so `V2` carries that distinction
instead.

- Each field is `ValueMethod` when `T`'s method set has the method,
  `PointerMethod` when only `*T`'s has it, otherwise `NoMethod`.
- A promoted method counts. `reflect` method sets already drop a method that
  two embeds promote at the same depth, as Go does, so such a method is
  `NoMethod`.
- `CodecOf` does not dereference `t`. A pointer type reports its own method
  set, which includes its element's methods, so every present method is a
  `ValueMethod` of the pointer type. A map key of pointer type relies on this.
- `MarshalJSONTo` and `UnmarshalJSONFrom` are recognised by name, one parameter
  and one `error` result, and the parameter's element type must live in the
  package `encoding/json/jsontext`. `jsonshape` does not import that package:
  it builds only under `goexperiment.jsonv2`.

- `Called(addressable)` is the same `Codec` without the write methods the linked
  `encoding/json` does not call: `MarshalJSON`, `MarshalText`, `AppendText` and
  `MarshalJSONTo` declared on `*T` when the position is not addressable, and
  `AppendText` and `MarshalJSONTo` always when not `V2()`. The read methods are
  left as they are.
- `Writer(addressable)` is the write method `encoding/json` calls on
  `Called(addressable)`, by the precedence `MarshalJSONTo`, `MarshalJSON`,
  `AppendText`, `MarshalText`: `JSONWriter` or `TextWriter`, else `NoWriter`.
  A pointer-receiver method at a non-addressable position is skipped and the
  next one down wins, so the answer can be `TextWriter` for a type whose
  `MarshalJSON` is on `*T`.

One `Method` per interface keeps both the direction and the receiver of each
method. A type with a pointer-receiver `MarshalJSON` and a value-receiver
`MarshalText` is written through `MarshalText` at a non-addressable position,
such as a map value, and through `MarshalJSON` at an addressable one, such as a
slice element or the target of a pointer. A single pointer-only flag cannot say
that.

## V2

`V2` reports whether the linked `encoding/json` is backed by `encoding/json/v2`,
and so also calls `AppendText`, `MarshalJSONTo` and `UnmarshalJSONFrom`. It is
detected once, by marshalling a probe type that has only `AppendText`: a JSON
string means v2-backed.

## The two encoding/json implementations

Go 1.26's default `encoding/json` is the legacy implementation. Go 1.27's
default is backed by `encoding/json/v2`. `GOEXPERIMENT=nojsonv2` gives the
legacy implementation on either toolchain.

Go 1.27's default differs from the legacy implementation in these places:

- an invalid tag name: `json:"it's"` is written as `"it"` instead of the Go
  field name;
- `encoding.TextAppender`: a type with only `AppendText` is written through it
  and is a valid map key. Legacy writes its fields and refuses the key;
- `MarshalJSONTo` and `UnmarshalJSONFrom` are honoured, and `MarshalJSONTo`
  beats `MarshalJSON`;
- option tokens with trailing junk (`omitempty=1`, `omitempty:1`,
  `omitempty x`, `omitempty'`, a trailing tab, `omitzero=1`, `string=1`) are
  honoured by v2 and ignored by legacy;
- `,string` on a named pointer type (`type NP *int`) is honoured by v2 and not
  by legacy, and on an int with only `AppendText` v2 writes through
  `AppendText`;
- a `format:` option makes `json.Marshal` fail on v2;
- float and pointer map keys are encoded by v2 and refused by legacy;
- `json:",embed"` on a struct field, a string-keyed map field or a
  `json.RawMessage` field writes its members in place on v2, while legacy
  nests them under the Go field name.

The list is not claimed to be exhaustive. The two implementations agree on
`json:",inline"`, `json:",unknown"`, a single-quoted name `'a,b'`, the tag
names `a b`, `x%`, `ü`, `-,` and the empty name, an option after a leading
space, `omitzero` with an `IsZero` method, `,string` on `*int` and on
`string`, and `omitempty` on a struct.

`Fields` therefore reports different results on the two implementations in
these places, each time as the linked one writes:

- `Name`, for a tag name outside the legacy grammar, such as `it's`;
- `OmitEmpty`, `OmitZero` and `AsString`, for an option outside the three
  plain words, such as `omitempty=1`;
- `AsString`, for `,string` on a named pointer type, on a type with only
  `AppendText`, or on a type other than `json.Number` with `MarshalJSONTo`;
- the promoted fields and the `Embed` field, for a field with the `embed`
  option.

## Supported toolchains

`jsonshape` follows the linked `encoding/json` when that is the legacy
implementation or Go 1.27's default. Every rule above is shared by both,
except names and options, which `Fields` asks the linked implementation, and
`AsString` and the `embed` option, which read `V2`.

`case:strict` changes how keys are read, not how they are written. On Go
1.27's default, a field tagged `json:"a,case:strict"` decodes only from the
key `a`, while legacy also matches `A`. It changes no written name, so
`Fields` has no field for it.

Two known boundaries. On Go 1.27's default, a member of an `Embed` field whose
key equals a named field's is written as well, so the object carries the key
twice (`{"x":7,"x":9}`); `Fields` reports the named field and the `Embed`
field and cannot say that.

The other is an unexported embedded struct that a json tag names, directly or
through an embedded pointer, when its type `T` or `*T` has any of
`MarshalJSON`, `UnmarshalJSON`, `MarshalText`, `UnmarshalText`, `AppendText`,
`MarshalJSONTo` or `UnmarshalJSONFrom`, or has `IsZero` and the tag says
`omitzero` (`` zr `json:"z,omitzero"` ``). Go 1.27's default leaves such a
field out, because it cannot call methods through an unexported field, and
`Fields` reports it. Legacy writes the struct's fields, except where it calls
one of those methods on the value, and there `json.Marshal` panics: for
example a pointer-receiver `MarshalJSON` writes the fields of a value it
cannot address and panics through a pointer.

**Go 1.26 with `GOEXPERIMENT=jsonv2` is not supported.** It is a third
behaviour: it drops an `inline`-tagged struct field and honours single-quoted
names. It is an experiment of an older toolchain, and this is a documented
boundary.

## Testing both implementations

The `go 1.26` line in `go.mod` does not choose the implementation; the toolchain
does. `scripts/check.sh` therefore runs the whole module loop twice, with the
toolchain's default and with `GOEXPERIMENT=nojsonv2`: on Go 1.26 that repeats
legacy, on Go 1.27 it covers both. A CI job on Go 1.27 runs the whole script.
