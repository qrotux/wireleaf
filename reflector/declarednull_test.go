package reflector_test

import (
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
)

func wantComponent(t *testing.T, out map[string]*apidoc.IRNode, name, want string) {
	t.Helper()
	if got := componentJSON(t, out, name); got != want {
		t.Errorf("%s:\n got  %s\n want %s", name, got, want)
	}
}
