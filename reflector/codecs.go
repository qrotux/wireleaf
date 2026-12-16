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
// pointer: assumed for roots, which json.Marshal reaches through a pointer
// only when the caller passes one; always for a slice element and behind a
// pointer, an embedded one included; never for a map value; as its container
// for a field or array element. assumed marks the assumption: a root, or a
// field or array element addressable by way of one, which encoding/json
// writes through a pointer method only when the caller passes a pointer. A
// definition is shared by every reach, so its fields are assumed too.
type reach struct {
	kind        reachKind
	addressable bool
	assumed     bool
	// held: inside a value an interface holds, which decoding never reads
	// through the methods of the value's type.
	held bool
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

// textString reports a type with a visible MarshalText and no JSON writer
// encoding/json calls: it writes the string MarshalText returns.
func textString(t reflect.Type, visible bool) bool {
	c, _ := visibleCodec(t, visible)
	return c.MarshalText != jsonshape.NoMethod && !jsonWriter(t, visible)
}

// jsonWriter reports a type encoding/json writes through its MarshalJSONTo or
// MarshalJSON at a reach.
func jsonWriter(t reflect.Type, visible bool) bool {
	return jsonshape.CodecOf(t).Writer(visible) == jsonshape.JSONWriter
}

// bigInteger reports a big.Int whose MarshalJSON is visible, which writes
// a JSON number of any size.
func bigInteger(t reflect.Type, visible bool) bool {
	return t == bigIntType && jsonWriter(t, visible)
}

// opaqueCodecStruct reports a struct whose JSON codec comes from a non-struct
// type reached through its embeds: encoding/json reads or writes the whole
// struct through that codec, so its fields do not describe the bytes. A codec
// declared on the struct over codec-less embeds leaves it walked.
func opaqueCodecStruct(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && jsonCodec(t) && embedsJSONCodec(t, map[reflect.Type]bool{})
}

func jsonCodec(t reflect.Type) bool {
	return jsonWriter(t, true) || jsonshape.CodecOf(t).UnmarshalJSON != jsonshape.NoMethod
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
// definition, which is built where every method is visible. An array passes
// its visibility on to its elements, whose null may differ too, and a struct
// with no write method left to the fields it holds by value.
func (w *walker) formDiffers(t reflect.Type, visible bool) bool {
	if visible {
		return false
	}
	if v, ok := w.diffs[t]; ok {
		return v
	}
	v := w.hiddenDiffers(t, map[reflect.Type]bool{})
	w.diffs[t] = v
	return v
}

// hiddenDiffers is formDiffers at a reach that is not addressable; seen holds
// the structs on the way, whose fields are already being asked.
func (w *walker) hiddenDiffers(t reflect.Type, seen map[reflect.Type]bool) bool {
	c := jsonshape.CodecOf(t)
	if c.MarshalJSON == jsonshape.PointerMethod || c.MarshalText == jsonshape.PointerMethod {
		return true
	}
	switch t.Kind() {
	case reflect.Array:
		// The element rule reads the element type as declared.
		if nilElement(t.Elem(), false) != nilElement(t.Elem(), true) {
			return true
		}
		et, _, _, _ := w.substituted(t.Elem(), reflect.Value{})
		return et.Kind() != reflect.Pointer && w.hiddenDiffers(et, seen)
	case reflect.Struct:
		// A value write method writes the struct whatever its fields, and
		// build describes the types below without reading their fields.
		if c.MarshalJSON != jsonshape.NoMethod || c.MarshalText != jsonshape.NoMethod || seen[t] ||
			declares(t) || fixedSchema(t) != nil || opaqueCodecStruct(t) {
			return false
		}
		seen[t] = true
		for _, f := range jsonshape.Fields(t) {
			if throughEmbeddedPointer(t, f.Index) {
				continue
			}
			if hiddenNil(f.Type, false) {
				return true
			}
			ft, _, _, _ := w.substituted(f.Type, reflect.Value{})
			if ft.Kind() != reflect.Pointer && w.hiddenDiffers(ft, seen) {
				return true
			}
		}
	}
	return false
}
