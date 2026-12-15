package jsonshape

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// The probe's Go field names, and the second ones it uses when the key
// written equals the first: a tag name can equal a probe field name, since the
// v2-backed encoding/json cuts JSONShapeProbe's down to JSONShapeProbe.
const (
	probeField  = "JSONShapeProbe"
	probeFieldB = "JSONShapeProbeB"
	probeInner  = "JSONShapeInner"
	probeInnerB = "JSONShapeInnerB"
)

var intType = reflect.TypeFor[int]()

// probe returns the object encoding/json writes for a struct whose one field,
// named field, carries the json tag tag and holds v, or false when
// reflect.StructOf panics or json.Marshal fails. For nested the field is a
// struct whose one int field, named inner, holds v, and for embed it is also
// anonymous; that struct has no methods, so no codec method promoted from the
// real embed hides the answer.
func probe(tag, field, inner string, nested, embed bool, v int64) (out map[string]json.RawMessage, ok bool) {
	defer func() {
		if recover() != nil {
			out, ok = nil, false
		}
	}()
	sf := reflect.StructField{Name: field, Type: intType, Tag: reflect.StructTag("json:" + strconv.Quote(tag))}
	if nested {
		sf.Type = reflect.StructOf([]reflect.StructField{{Name: inner, Type: intType}})
		sf.Anonymous = embed
	}
	p := reflect.New(reflect.StructOf([]reflect.StructField{sf})).Elem()
	if nested {
		p.Field(0).Field(0).SetInt(v)
	} else {
		p.Field(0).SetInt(v)
	}
	b, err := json.Marshal(p.Interface())
	if err != nil || json.Unmarshal(b, &out) != nil {
		return nil, false
	}
	return out, true
}

// probeKey is the one key the name probe writes, or "" when it writes another
// number of keys or fails. The value is non-zero, so no omit option hides the
// key.
func probeKey(tag, field, inner string, embed bool) string {
	out, ok := probe(tag, field, inner, embed, embed, 1)
	if !ok || len(out) != 1 {
		return ""
	}
	for key := range out {
		return key
	}
	return ""
}

type nameKey struct {
	tag   string
	embed bool
}

type nameAnswer struct {
	name string // empty for the Go field name
	walk bool   // the embedded struct's fields are walked in place
}

var nameCache sync.Map // map[nameKey]nameAnswer

// probeName asks the linked encoding/json how it names a field whose json tag
// has a name outside the legacy grammar; embed says the field is an embedded
// struct. Where the probe gives no answer, the legacy rule holds: the Go
// field name, or a walk in place for an embedded struct.
func probeName(tag string, embed bool) (name string, walk bool) {
	k := nameKey{tag, embed}
	if a, ok := nameCache.Load(k); ok {
		a := a.(nameAnswer)
		return a.name, a.walk
	}
	a := nameAnswer{walk: embed}
	// A key equal to a probe field name is either that field's name or the
	// tag's; a second probe with other field names tells them apart.
	switch key := probeKey(tag, probeField, probeInner, embed); key {
	case "":
	case probeField:
		switch probeKey(tag, probeFieldB, probeInner, embed) {
		case probeFieldB:
			a = nameAnswer{}
		case probeField:
			a = nameAnswer{name: probeField}
		}
	case probeInner:
		switch probeKey(tag, probeField, probeInnerB, embed) {
		case probeInnerB:
			a = nameAnswer{walk: true}
		case probeInner:
			a = nameAnswer{name: probeInner}
		}
	default:
		a = nameAnswer{name: key}
	}
	nameCache.Store(k, a)
	return a.name, a.walk
}

type optionAnswer struct {
	omitEmpty, omitZero, str, embed bool
}

var optionCache sync.Map // map[string]optionAnswer

// probeOption asks the linked encoding/json whether it recognises one option
// outside the clean grammar, such as omitempty=1 or embed=1, which the legacy
// implementation ignores and the v2-backed one reads as omitempty or embed.
// Options are asked one at a time: encoding/json resumes at the next comma
// after junk, so the answer for one does not depend on the others.
func probeOption(opt string) (omitEmpty, omitZero, str, embed bool) {
	if a, ok := optionCache.Load(opt); ok {
		a := a.(optionAnswer)
		return a.omitEmpty, a.omitZero, a.str, a.embed
	}
	var a optionAnswer
	zero, ok0 := probe(","+opt, probeField, probeInner, false, false, 0)
	one, ok1 := probe(","+opt, probeField, probeInner, false, false, 1)
	if ok0 && ok1 && len(one) == 1 {
		// A missing key tells only that some omit option is recognised; the
		// option's leading word says which.
		if len(zero) == 0 {
			word := opt[:len(opt)-len(strings.TrimLeftFunc(opt, isWordRune))]
			a.omitEmpty = word == "omitempty"
			a.omitZero = word == "omitzero"
		}
		a.str = string(one[probeField]) == `"1"`
	}
	// A struct field written in place shows its inner field's key.
	if nested, ok := probe(","+opt, probeField, probeInner, true, false, 1); ok && len(nested) == 1 {
		_, a.embed = nested[probeInner]
	}
	optionCache.Store(opt, a)
	return a.omitEmpty, a.omitZero, a.str, a.embed
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}
