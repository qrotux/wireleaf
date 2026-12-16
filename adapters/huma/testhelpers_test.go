package huma

// The ONE place the package's shared test helpers live.

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func assertPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatalf("expected panic")
		}
	}()
	fn()
}

// assertPanicsWith is assertPanics that also PINS the reason: a bare recover
// passes on any panic, including an unrelated one from a later regression.
func assertPanicsWith(t *testing.T, want string, fn func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("expected a panic containing %q", want)
		}
		if msg := fmt.Sprint(r); !strings.Contains(msg, want) {
			t.Fatalf("panic = %q, want it to contain %q", msg, want)
		}
	}()
	fn()
}

// assertPanicsExactly is assertPanicsWith for the whole message, where what
// follows the expected text matters too.
func assertPanicsExactly(t *testing.T, want string, fn func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("expected the panic %q", want)
		}
		if msg := fmt.Sprint(r); msg != want {
			t.Fatalf("panic = %q, want %q", msg, want)
		}
	}()
	fn()
}

// childEnv names the test a child process of the test binary runs.
const childEnv = "WIRELEAF_HUMA_CHILD"

// inChild reports whether the calling test runs in the child process it
// starts, bounded by timeout, so that a fatal stack overflow there fails the
// test instead of ending the run. The parent fails unless the child passes.
func inChild(t *testing.T, timeout time.Duration) bool {
	t.Helper()
	if os.Getenv(childEnv) == t.Name() {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.count=1", "-test.timeout="+timeout.String())
	cmd.Env = append(os.Environ(), childEnv+"="+t.Name(), "GOMEMLIMIT=2GiB")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if len(out) > 4000 {
			out = out[:4000]
		}
		t.Fatalf("child run of %s: %v\n%s", t.Name(), err, out)
	}
	return false
}
