package reflector

import (
	"reflect"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/jsonshape"
)

// reachKind is the kind of position a type is met at.
type reachKind uint8

const (
	reachRoot reachKind = iota
	reachField
	reachElem
	reachMapValue
	// reachArm is a combinator arm or a not template.
	reachArm
)

// reach is a position a type is met at. addressable reports whether
// encoding/json can call a pointer method on the value there without a
// pointer: assumed for roots and fields, which json.Marshal reaches through a
// pointer only when the caller passes one; always for a slice element; as its
// container for an array element; never for a map value. assumed marks the
// assumption: a root or field at k = 0, or an array element reached through
// one, which encoding/json writes through a pointer method only when the
// caller passes a pointer.
type reach struct {
	kind        reachKind
	addressable bool
	assumed     bool
	// fresh: a new reach, behind two or more pointers or inside a tagged
	// unexported embed, where swaggest's walk never calls the type's methods;
	// a failing method falls back there instead of failing the call.
	fresh bool
	// val is the live value at a value reach, of the reached type; invalid
	// elsewhere.
	val reflect.Value
	// typ is the reached type with its pointers, and parent the schema
	// enclosing the reach, which a Preparer is handed as swaggest hands them.
	typ    reflect.Type
	parent *apidoc.IRNode
}

// visibleCodec is t's codec with the pointer-receiver write methods
// encoding/json cannot call cleared, when visible is false. lost reports that
// t had a write method and none is left, so encoding/json writes its kind or
// fields.
func visibleCodec(t reflect.Type, visible bool) (c jsonshape.Codec, lost bool) {
	c = jsonshape.CodecOf(t)
	if visible {
		return c, false
	}
	had := c.MarshalJSON != jsonshape.NoMethod || c.MarshalText != jsonshape.NoMethod
	if c.MarshalJSON == jsonshape.PointerMethod {
		c.MarshalJSON = jsonshape.NoMethod
	}
	if c.MarshalText == jsonshape.PointerMethod {
		c.MarshalText = jsonshape.NoMethod
	}
	return c, had && c.MarshalJSON == jsonshape.NoMethod && c.MarshalText == jsonshape.NoMethod
}

// textString reports a type described as a JSON string. A struct whose
// pointer reads text and a type with both text methods and no MarshalJSON
// are swaggest's strings, kept for compatibility; a MarshalText without
// either is the string encoding/json writes. A struct root keeps its object
// instead, which apidoc's object-only operations need.
func textString(t reflect.Type, visible, asRoot bool) bool {
	c, lost := visibleCodec(t, visible)
	switch {
	case lost:
		return false
	case t.Kind() == reflect.Struct && c.UnmarshalText != jsonshape.NoMethod:
		return true
	case c.MarshalText == jsonshape.NoMethod || c.MarshalJSON != jsonshape.NoMethod:
		return false
	}
	return !asRoot || t.Kind() != reflect.Struct
}

// textRoot reports a struct that is an object as a root only, where
// textString makes it a string everywhere else.
func textRoot(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && !textString(t, true, true) && textString(t, true, false)
}

// opaqueCodecStruct reports a struct whose JSON codec comes from a non-struct
// type reached through its embeds: encoding/json reads or writes the whole
// struct through that codec, so its fields do not describe the bytes. A codec
// declared on the struct over codec-less embeds leaves it walked.
func opaqueCodecStruct(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && jsonCodec(t) && embedsJSONCodec(t, map[reflect.Type]bool{})
}

func jsonCodec(t reflect.Type) bool {
	c := jsonshape.CodecOf(t)
	return c.MarshalJSON != jsonshape.NoMethod || c.UnmarshalJSON != jsonshape.NoMethod
}

// embedsJSONCodec reports a non-struct type with a JSON codec among st's
// anonymous fields, exported or not, or those of its embedded structs; only
// anonymous fields promote methods. An embedded interface counts.
func embedsJSONCodec(st reflect.Type, seen map[reflect.Type]bool) bool {
	if seen[st] {
		return false
	}
	seen[st] = true
	for i := range st.NumField() {
		f := st.Field(i)
		if !f.Anonymous {
			continue
		}
		ft := apidoc.DerefType(f.Type)
		if ft.Kind() == reflect.Struct {
			if embedsJSONCodec(ft, seen) {
				return true
			}
		} else if jsonCodec(ft) {
			return true
		}
	}
	return false
}

// formDiffers reports a reach of t whose schema may differ from t's
// definition, which is built where every method is visible, and as an
// object for a struct root that writes text. An array passes its
// visibility on to its elements.
func (w *walker) formDiffers(t reflect.Type, visible bool) bool {
	if w.roots[t] && textRoot(t) {
		return true
	}
	if visible {
		return false
	}
	c := jsonshape.CodecOf(t)
	if c.MarshalJSON == jsonshape.PointerMethod || c.MarshalText == jsonshape.PointerMethod {
		return true
	}
	return t.Kind() == reflect.Array && t.Elem().Kind() != reflect.Pointer && w.formDiffers(t.Elem(), false)
}
