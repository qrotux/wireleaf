package huma

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/qrotux/wireleaf/jsonshape"
	"github.com/qrotux/wireleaf/reflector"
)

// intKinds has one field per Go integer kind, so reflecting it reads the
// reflector's rule for each kind.
type intKinds struct {
	Int    int
	Int8   int8
	Int16  int16
	Int32  int32
	Int64  int64
	Uint   uint
	Uint8  uint8
	Uint16 uint16
	Uint32 uint32
	Uint64 uint64
}

type intRule struct {
	format   string
	min, max *float64
}

// intRules goes through a zero-value reflector, not the bridge's, so a user's
// Substitutes or nullability policy never reach a kind rule.
var intRules = sync.OnceValue(func() map[reflect.Kind]intRule {
	t := reflect.TypeFor[intKinds]()
	comps, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{t}, map[reflect.Type]string{t: "intKinds"})
	if err != nil {
		panic(fmt.Sprintf("adapters/huma: reflecting the integer kinds: %v", err))
	}
	kinds := map[string]reflect.Kind{}
	for _, f := range jsonshape.Fields(t) {
		kinds[f.Name] = f.Type.Kind()
	}
	out := map[reflect.Kind]intRule{}
	for _, p := range comps["intKinds"].Props {
		out[kinds[p.Name]] = intRule{p.Schema.Format, p.Schema.Minimum, p.Schema.Maximum}
	}
	return out
})

// integerKind is the reflector's format and range for the integer kind k; the
// bounds are fresh pointers the caller may keep.
func integerKind(k reflect.Kind) (format string, minimum, maximum *float64, ok bool) {
	r, ok := intRules()[k]
	if !ok {
		return "", nil, nil, false
	}
	return r.format, clonePtr(r.min), clonePtr(r.max), true
}

func clonePtr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
