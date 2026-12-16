package apidoc

import (
	"fmt"
	"reflect"
)

// RefPrefix is the OAS-3.1 component $ref prefix shared by the whole doc layer.
const RefPrefix = "#/components/schemas/"

// DerefType strips leading pointer indirections from t. It panics on a
// pointer type that reaches itself (type P *P), which has no type to strip to.
func DerefType(t reflect.Type) reflect.Type {
	// slow follows the chain at half speed, so on a cycle the two meet.
	slow := t
	for i := 0; t != nil && t.Kind() == reflect.Pointer; i++ {
		t = t.Elem()
		if i%2 == 1 {
			slow = slow.Elem()
		}
		if t == slow {
			panic(fmt.Sprintf("apidoc: DerefType: pointer type %v points to itself, so it has no type to dereference to", t))
		}
	}
	return t
}
