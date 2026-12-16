package reflector

import "fmt"

// PathError is a reflection error at a location: the walk path of a field or
// element, such as Root.m.additionalProperties or Root._, a root type, or,
// inside a "reflecting <Root>" error, the trail from that root, such as a.b.
type PathError struct {
	Path string
	Err  error
}

// Error reads "reflector: <Path>: <Err>".
func (e *PathError) Error() string { return "reflector: " + e.Path + ": " + e.Err.Error() }

// Unwrap returns Err.
func (e *PathError) Unwrap() error { return e.Err }

// pathErrorf is a *PathError at path whose Err formats as fmt.Errorf does,
// %w included.
func pathErrorf(path, format string, args ...any) error {
	return &PathError{Path: path, Err: fmt.Errorf(format, args...)}
}
