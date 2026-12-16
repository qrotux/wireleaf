package apidoc

import (
	"reflect"
	"strings"
	"testing"
)

type (
	derefSelf  *derefSelf
	derefToP   *derefSelf
	derefPingA *derefPingB
	derefPingB *derefPingA
)

func TestDerefTypeStripsPointers(t *testing.T) {
	for in, want := range map[reflect.Type]reflect.Type{
		reflect.TypeFor[int]():     reflect.TypeFor[int](),
		reflect.TypeFor[*int]():    reflect.TypeFor[int](),
		reflect.TypeFor[***int]():  reflect.TypeFor[int](),
		reflect.TypeFor[*[]*int](): reflect.TypeFor[[]*int](),
	} {
		if got := DerefType(in); got != want {
			t.Errorf("DerefType(%v) = %v, want %v", in, got, want)
		}
	}
	if got := DerefType(nil); got != nil {
		t.Errorf("DerefType(nil) = %v, want nil", got)
	}
}

// A pointer type that reaches itself, directly, through another pointer type,
// or after a prefix outside the cycle, panics naming a type on the cycle
// instead of looping forever.
func TestDerefTypeSelfPointingPanics(t *testing.T) {
	for in, want := range map[reflect.Type]string{
		reflect.TypeFor[derefSelf]():  "apidoc.derefSelf",
		reflect.TypeFor[derefToP]():   "apidoc.derefSelf",
		reflect.TypeFor[derefPingA](): "apidoc.derefPing",
	} {
		func() {
			defer func() {
				msg, _ := recover().(string)
				if !strings.HasPrefix(msg, "apidoc: DerefType: pointer type "+want) ||
					!strings.HasSuffix(msg, " points to itself, so it has no type to dereference to") {
					t.Errorf("DerefType(%v) panics with %q", in, msg)
				}
			}()
			DerefType(in)
		}()
	}
}
