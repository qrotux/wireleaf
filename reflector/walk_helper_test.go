package reflector_test

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

// reflectWith reflects roots through the walker.
func reflectWith(t *testing.T, r *reflector.Reflector, roots ...reflect.Type) (map[string]*apidoc.IRNode, error) {
	t.Helper()
	return reflector.WalkComponents(r, roots, nil)
}

// walkJSON is the marshalled result of reflectWith, failing the test on an
// error.
func walkJSON(t *testing.T, r *reflector.Reflector, roots ...reflect.Type) string {
	t.Helper()
	out, err := reflectWith(t, r, roots...)
	if err != nil {
		t.Fatalf("reflect %v: %v", roots, err)
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal %v: %v", roots, err)
	}
	return string(b)
}
