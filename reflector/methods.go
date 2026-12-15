package reflector

import (
	"encoding/json"
	"reflect"
)

// swaggest's schema interfaces are recognised by method name and exact
// signature, a swaggest type in a signature by its package path and name, so
// that the walk does not import swaggest.

var (
	errorType   = reflect.TypeFor[error]()
	anyType     = reflect.TypeFor[any]()
	anysType    = reflect.TypeFor[[]any]()
	stringType  = reflect.TypeFor[string]()
	stringsType = reflect.TypeFor[[]string]()
	// embedReferencerType is swaggest's EmbedReferencer, whose method set
	// holds builtin types only.
	embedReferencerType = reflect.TypeFor[interface{ ReferEmbedded() }]()
	reflectTypeType     = reflect.TypeFor[reflect.Type]()
)

// signature is the parameter and result types of t's method name, found on t
// or *t, without the receiver. An interface type has no receiver: its zero
// value is nil.
func signature(t reflect.Type, name string) (in, out []reflect.Type, ok bool) {
	if t.Kind() == reflect.Interface {
		return nil, nil, false
	}
	m, ok := reflect.PointerTo(t).MethodByName(name)
	if !ok {
		return nil, nil, false
	}
	for i := 1; i < m.Type.NumIn(); i++ {
		in = append(in, m.Type.In(i))
	}
	for i := range m.Type.NumOut() {
		out = append(out, m.Type.Out(i))
	}
	return in, out, true
}

// hasSignature reports a method with exactly these parameters and results.
func hasSignature(t reflect.Type, name string, in, out []reflect.Type) bool {
	i, o, ok := signature(t, name)
	return ok && typesEqual(i, in) && typesEqual(o, out)
}

func typesEqual(a, b []reflect.Type) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func isSwaggestSchema(t reflect.Type) bool {
	return t.PkgPath() == swaggestPkg && t.Name() == "Schema"
}

// exposer reports swaggest's Exposer: JSONSchema() (jsonschema.Schema, error).
func exposer(t reflect.Type) bool {
	in, out, ok := signature(t, "JSONSchema")
	return ok && len(in) == 0 && len(out) == 2 && isSwaggestSchema(out[0]) && out[1] == errorType
}

// rawExposer reports swaggest's RawExposer: JSONSchemaBytes() ([]byte, error).
func rawExposer(t reflect.Type) bool {
	return hasSignature(t, "JSONSchemaBytes", nil, []reflect.Type{byteSliceType, errorType})
}

// declares reports a type that declares its whole schema itself.
func declares(t reflect.Type) bool { return exposer(t) || rawExposer(t) }

// preparer reports swaggest's Preparer: PrepareJSONSchema(*jsonschema.Schema) error.
func preparer(t reflect.Type) bool {
	in, out, ok := signature(t, "PrepareJSONSchema")
	return ok && len(in) == 1 && in[0].Kind() == reflect.Pointer && isSwaggestSchema(in[0].Elem()) &&
		len(out) == 1 && out[0] == errorType
}

// enumer reports swaggest's Enum: Enum() []interface{}.
func enumer(t reflect.Type) bool { return hasSignature(t, "Enum", nil, []reflect.Type{anysType}) }

// namedEnumer reports swaggest's NamedEnum: NamedEnum() ([]interface{}, []string).
func namedEnumer(t reflect.Type) bool {
	return hasSignature(t, "NamedEnum", nil, []reflect.Type{anysType, stringsType})
}

// described reports swaggest's Described: Description() string.
func described(t reflect.Type) bool {
	return hasSignature(t, "Description", nil, []reflect.Type{stringType})
}

// titled reports swaggest's Titled: Title() string.
func titled(t reflect.Type) bool { return hasSignature(t, "Title", nil, []reflect.Type{stringType}) }

// armsExposer reports swaggest's OneOfExposer, AnyOfExposer or AllOfExposer,
// by method: JSONSchemaOneOf() []interface{} and the like.
func armsExposer(t reflect.Type, method string) bool {
	return hasSignature(t, method, nil, []reflect.Type{anysType})
}

// valueExposer reports swaggest's NotExposer and its If, Then and Else
// exposers, by method: JSONSchemaNot() interface{} and the like.
func valueExposer(t reflect.Type, method string) bool {
	return hasSignature(t, method, nil, []reflect.Type{anyType})
}

// embedReferencer reports swaggest's EmbedReferencer marker in the method set
// of an embedded field's own type, which is where swaggest looks for it.
func embedReferencer(ft reflect.Type) bool { return ft.Implements(embedReferencerType) }

// swaggestStruct reports swaggest's Struct, a schema built from values at run
// time that no Go type stands for.
func swaggestStruct(t reflect.Type) bool { return t.PkgPath() == swaggestPkg && t.Name() == "Struct" }

// callKey names a user method called on t's fresh zero receiver.
type callKey struct {
	t      reflect.Type
	method string
}

// callResult is a cached call: its results, or how it failed.
type callResult struct {
	out  []reflect.Value
	fail *methodFailure
}

// call runs t's user schema method name and recovers a panic in that call
// only. recv is the live value of type t the method runs on; an invalid recv
// is a fresh zero receiver, whose results are cached for the whole call. A
// pointer method on a live value runs on a pointer to a copy, so the method
// never edits the value it is handed.
func (w *walker) call(t reflect.Type, name string, recv reflect.Value, args ...reflect.Value) ([]reflect.Value, *methodFailure) {
	cache := !recv.IsValid() && len(args) == 0
	if cache {
		if r, ok := w.calls[callKey{t, name}]; ok {
			return r.out, r.fail
		}
	}
	_, onValue := t.MethodByName(name)
	switch {
	case !recv.IsValid():
		recv = reflect.New(t)
		if onValue {
			recv = recv.Elem()
		}
	case !onValue:
		p := reflect.New(t)
		p.Elem().Set(recv)
		recv = p
	}
	out, value, panicked := guarded(recv.MethodByName(name), args)
	var fail *methodFailure
	if panicked {
		fail = &methodFailure{t: t, method: name, panicked: true, value: value}
	}
	if cache {
		w.calls[callKey{t, name}] = callResult{out, fail}
	}
	return out, fail
}

// guarded calls m, turning a panic in it into its recovered value.
func guarded(m reflect.Value, args []reflect.Value) (out []reflect.Value, value any, panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			value, panicked = r, true
		}
	}()
	return m.Call(args), nil, false
}

// declaredJSON is the JSON of the schema t declares, its Exposer's before its
// RawExposer's. An Exposer's value is read through json.Marshal, so it is
// never kept or edited. A failure is the method's.
func (w *walker) declaredJSON(t reflect.Type, recv reflect.Value) (raw []byte, fromBytes bool, fail *methodFailure) {
	if exposer(t) {
		out, fail := w.call(t, "JSONSchema", recv)
		if fail != nil {
			return nil, false, fail
		}
		if err, _ := out[1].Interface().(error); err != nil {
			return nil, false, &methodFailure{t: t, method: "JSONSchema", err: w.dialectErr(err)}
		}
		raw, err := json.Marshal(out[0].Interface())
		if err != nil {
			return nil, false, &methodFailure{t: t, method: "JSONSchema", err: w.dialectErr(err)}
		}
		return raw, false, nil
	}
	out, fail := w.call(t, "JSONSchemaBytes", recv)
	if fail != nil {
		return nil, true, fail
	}
	if err, _ := out[1].Interface().(error); err != nil {
		return nil, true, &methodFailure{t: t, method: "JSONSchemaBytes", err: w.dialectErr(err)}
	}
	raw, _ = out[0].Interface().([]byte)
	return raw, true, nil
}

// declaredMethod is the method t's declared schema comes from.
func declaredMethod(t reflect.Type) string {
	if exposer(t) {
		return "JSONSchema"
	}
	return "JSONSchemaBytes"
}

// annotation is t's Description or Title, when t has it.
func (w *walker) annotation(t reflect.Type, method string, has func(reflect.Type) bool, recv reflect.Value) (string, bool, *methodFailure) {
	if !has(t) || w.skipped(t, method) {
		return "", false, nil
	}
	out, fail := w.call(t, method, recv)
	if fail != nil {
		return "", false, fail
	}
	return out[0].String(), true, nil
}

// templates is what t's arms exposer method returns.
func (w *walker) templates(t reflect.Type, method string, recv reflect.Value) ([]any, *methodFailure) {
	out, fail := w.call(t, method, recv)
	if fail != nil {
		return nil, fail
	}
	vals, _ := out[0].Interface().([]any)
	return vals, nil
}

// templateOf is what t's value exposer method returns.
func (w *walker) templateOf(t reflect.Type, method string, recv reflect.Value) (any, *methodFailure) {
	out, fail := w.call(t, method, recv)
	if fail != nil {
		return nil, fail
	}
	return out[0].Interface(), nil
}

// prepared runs t's Preparer on a fresh swaggest schema value decoded from
// raw and returns the value it leaves, encoded. As swaggest does, the value's
// ReflectType is the reached type and its Parent the enclosing schema,
// decoded from parent, which may be nil. A failure is the Preparer's.
func (w *walker) prepared(t reflect.Type, raw []byte, recv reflect.Value, reached reflect.Type, parent []byte) ([]byte, *methodFailure) {
	failed := func(err error) *methodFailure {
		return &methodFailure{t: t, method: "PrepareJSONSchema", err: w.dialectErr(err)}
	}
	in, _, _ := signature(t, "PrepareJSONSchema")
	arg := reflect.New(in[0].Elem())
	if err := json.Unmarshal(raw, arg.Interface()); err != nil {
		return nil, failed(err)
	}
	if f := arg.Elem().FieldByName("ReflectType"); f.IsValid() && f.CanSet() && f.Type() == reflectTypeType {
		f.Set(reflect.ValueOf(&reached).Elem())
	}
	if f := arg.Elem().FieldByName("Parent"); parent != nil && f.IsValid() && f.CanSet() && f.Type() == in[0] {
		p := reflect.New(in[0].Elem())
		if json.Unmarshal(parent, p.Interface()) == nil {
			f.Set(p)
		}
	}
	out, fail := w.call(t, "PrepareJSONSchema", recv, arg)
	if fail != nil {
		return nil, fail
	}
	if err, _ := out[0].Interface().(error); err != nil {
		return nil, failed(err)
	}
	b, err := json.Marshal(arg.Interface())
	if err != nil {
		return nil, failed(err)
	}
	return b, nil
}
