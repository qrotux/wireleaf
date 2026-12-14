# jsonshape: how encoding/json writes a Go type

## Overview

`jsonshape` is a standard-library-only module (`github.com/qrotux/wireleaf/jsonshape`)
that reports facts about how the linked `encoding/json` treats a Go type. It
imports nothing from wireleaf; `reflector` imports it.

```go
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

func CodecOf(t reflect.Type) Codec
func V2() bool
```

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
  `omitempty x`, `string=1`) are honoured by v2 and ignored by legacy;
- `,string` on a named pointer type (`type NP *int`) is honoured by v2 and not
  by legacy, and on an int with only `AppendText` v2 writes through
  `AppendText`;
- a `format:` option makes `json.Marshal` fail on v2;
- float and pointer map keys are encoded by v2 and refused by legacy.

The list is not claimed to be exhaustive. The two implementations agree on
`json:",inline"`, `json:",unknown"`, a single-quoted name `'a,b'`, the tag
names `a b`, `x%`, `ü`, `-,` and the empty name, `omitzero` with an `IsZero`
method, `,string` on `*int` and on `string`, and `omitempty` on a struct.

## Supported toolchains

`jsonshape` is faithful to the linked `encoding/json` when that is the legacy
implementation or Go 1.27's default.

**Go 1.26 with `GOEXPERIMENT=jsonv2` is not supported.** It is a third
behaviour: it drops an `inline`-tagged struct field and honours single-quoted
names. It is an experiment of an older toolchain, and this is a documented
boundary.

## Testing both implementations

The `go 1.26` line in `go.mod` does not choose the implementation; the toolchain
does. `scripts/check.sh` therefore runs the whole module loop twice, with the
toolchain's default and with `GOEXPERIMENT=nojsonv2`: on Go 1.26 that repeats
legacy, on Go 1.27 it covers both. A CI job on Go 1.27 runs the whole script.
