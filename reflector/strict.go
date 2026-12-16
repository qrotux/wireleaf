package reflector

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/qrotux/wireleaf/jsonshape"
)

// strictLabel is why the marshaler check reports a type at a reach. A lower
// label wins when one type's reaches give several.
type strictLabel uint8

const (
	labelNone strictLabel = iota
	// The schema is the Go shape, which does not describe what the JSON
	// writer writes.
	labelMarshaler
	// A field or root written by a pointer-receiver method only when
	// json.Marshal is given a pointer: the schema assumes it is.
	labelPointerCodec
	// A map value, or a value reached from one by value, written from its
	// fields, which the schema describes, but read by an unmarshal method;
	// never inside an interface's value, which decoding does not read so.
	labelMapValue
	// A type with no write method, written as its kind or fields, which the
	// schema describes, but read only from the JSON string UnmarshalText takes.
	labelTextUnmarshaler
)

var strictLabelText = [...]string{
	labelMarshaler:       "json.Marshaler",
	labelPointerCodec:    "pointer-receiver codec: written as its fields when marshalled through a value",
	labelMapValue:        "pointer-receiver codec in a map value: written as its fields, read by its method",
	labelTextUnmarshaler: "text unmarshaler: written as its kind or fields, read only from a JSON string",
}

// strictReach is the label t gets at a reach through k pointers. flipped
// marks a scalar typed by its Enum values there, whose node describes what
// its JSON writer writes.
func strictReach(t reflect.Type, k int, at reach, flipped bool) strictLabel {
	_, lost := visibleCodec(t, k > 0 || at.addressable)
	full := jsonshape.CodecOf(t)
	switch {
	case jsonWriter(t, k > 0 || at.addressable) && !flipped && t != bigIntType:
		// A big.Int's node is the integer its MarshalJSON writes.
		return labelMarshaler
	case flipped:
		// Through a value encoding/json bypasses only a pointer MarshalJSON; a
		// pointer MarshalText beside a value MarshalJSON is never called.
		if k == 0 && at.assumed && full.MarshalJSON == jsonshape.PointerMethod {
			return labelPointerCodec
		}
		return labelNone
	case k == 0 && at.assumed &&
		(full.MarshalJSON == jsonshape.PointerMethod || full.MarshalText == jsonshape.PointerMethod):
		return labelPointerCodec
	case k == 0 && !at.addressable && !at.held && lost &&
		(full.UnmarshalJSON != jsonshape.NoMethod || full.UnmarshalText != jsonshape.NoMethod):
		return labelMapValue
	case full.MarshalJSON == jsonshape.NoMethod && full.MarshalText == jsonshape.NoMethod &&
		full.UnmarshalJSON == jsonshape.NoMethod && full.UnmarshalText != jsonshape.NoMethod &&
		t.Kind() != reflect.String && (t.Kind() != reflect.Slice || !base64Slice(t)):
		// A string kind or a base64 byte slice writes the JSON string it reads.
		return labelTextUnmarshaler
	}
	return labelNone
}

// report records the label of t at a reach through k pointers, in the
// definition being built. A type with a declared, fixed or opaque schema is
// never reported, nor is anything under a `component` tag, which replaces the
// value with a $ref.
func (w *walker) report(t reflect.Type, k int, at reach) {
	if w.reports == nil || w.untracked > 0 || declares(t) || fixedSchema(t) != nil || opaqueCodecStruct(t) {
		return
	}
	l := strictReach(t, k, at, w.enumType(t, k > 0 || at.addressable) != "")
	if l == labelNone {
		return
	}
	byType := w.reports[w.ctx]
	if byType == nil {
		byType = map[reflect.Type]strictLabel{}
		w.reports[w.ctx] = byType
	}
	if prev, ok := byType[t]; !ok || l < prev {
		byType[t] = l
	}
}

// reportFallback reports t again at a reach whose node falls back to t's kind
// without its user methods: the report `node` made before the fallback read a
// flip the fallback node does not carry.
func (w *walker) reportFallback(t reflect.Type, at reach) {
	if w.reports == nil || w.enumType(t, at.addressable) == "" {
		return
	}
	skip, skipped := w.skip[t]
	w.skip[t] = map[string]bool{"*": true}
	w.report(t, pointers(at.typ), at)
	delete(w.skip, t)
	if skipped {
		w.skip[t] = skip
	}
}

// reportArrayElems reports the elements of the array type t, reached at k = 0
// through a field or root, at that assumed position: its definition, shared
// by every reach, reports them as plainly addressable.
func (w *walker) reportArrayElems(t reflect.Type) {
	for t.Kind() == reflect.Array && t.Elem().Kind() != reflect.Pointer {
		t = t.Elem()
		w.report(t, 0, reach{kind: reachElem, addressable: true, assumed: true})
	}
}

// strictErr lists every type reported in a live context that acked does not
// acknowledge, with its strongest label.
func (w *walker) strictErr(acked map[reflect.Type]bool, live map[reflect.Type]bool) error {
	merged := map[reflect.Type]strictLabel{}
	for ctx, byType := range w.reports {
		if ctx != nil && !live[ctx] {
			continue
		}
		// A definition whose component is its map-value form is never
		// emitted; the reaches that build that form report its content.
		if d := w.defs[ctx]; d != nil && d.mapNode != nil {
			continue
		}
		for t, l := range byType {
			if prev, ok := merged[t]; !ok || l < prev {
				merged[t] = l
			}
		}
	}
	type entry struct{ name, label string }
	var entries []entry
	for t, l := range merged {
		if acked[t] {
			continue
		}
		name := t.String()
		if t.Name() != "" {
			name = t.PkgPath() + "." + t.Name()
		}
		entries = append(entries, entry{name, strictLabelText[l]})
	}
	if len(entries) == 0 {
		return nil
	}
	slices.SortFunc(entries, func(a, b entry) int {
		return cmp.Or(strings.Compare(a.name, b.name), strings.Compare(a.label, b.label))
	})
	list := make([]string, len(entries))
	for i, en := range entries {
		list[i] = en.name + " (" + en.label + ")"
	}
	return fmt.Errorf("reflector: unacknowledged marshalers: %d type(s) are reflected from their Go fields or kind, which may not match the bytes their codec methods write or read; acknowledge each in Reflector.Marshalers and describe the difference with a Set delta, or describe it in Reflector.Substitutes: %s", len(entries), strings.Join(list, ", "))
}
