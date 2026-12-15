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

// call runs t's method name on a fresh zero receiver: a zero T for a value
// method, a new *T for a pointer one. Every user schema method is called
// here.
func call(t reflect.Type, name string, args ...reflect.Value) []reflect.Value {
	recv := reflect.New(t)
	if _, ok := t.MethodByName(name); ok {
		recv = recv.Elem()
	}
	return recv.MethodByName(name).Call(args)
}

// declaredJSON is the JSON of the schema t declares, its Exposer's before its
// RawExposer's. An Exposer's value is read through json.Marshal, so it is
// never kept or edited.
func declaredJSON(t reflect.Type) (raw []byte, fromBytes bool, err error) {
	if exposer(t) {
		out := call(t, "JSONSchema")
		if err, _ := out[1].Interface().(error); err != nil {
			return nil, false, err
		}
		raw, err = json.Marshal(out[0].Interface())
		return raw, false, err
	}
	out := call(t, "JSONSchemaBytes")
	if err, _ := out[1].Interface().(error); err != nil {
		return nil, true, err
	}
	raw, _ = out[0].Interface().([]byte)
	return raw, true, nil
}

// annotation is t's Description or Title, when t has it.
func annotation(t reflect.Type, method string, has func(reflect.Type) bool) (string, bool) {
	if !has(t) {
		return "", false
	}
	return call(t, method)[0].String(), true
}

// templates is what t's arms exposer method returns.
func templates(t reflect.Type, method string) []any {
	vals, _ := call(t, method)[0].Interface().([]any)
	return vals
}

// templateOf is what t's value exposer method returns.
func templateOf(t reflect.Type, method string) any { return call(t, method)[0].Interface() }

// prepared runs t's Preparer on a fresh swaggest schema value decoded from
// raw, with its ReflectType set to t, and returns the value it leaves,
// encoded.
func prepared(t reflect.Type, raw []byte) ([]byte, error) {
	in, _, _ := signature(t, "PrepareJSONSchema")
	arg := reflect.New(in[0].Elem())
	if err := json.Unmarshal(raw, arg.Interface()); err != nil {
		return nil, err
	}
	if f := arg.Elem().FieldByName("ReflectType"); f.IsValid() && f.CanSet() && f.Type() == reflect.TypeFor[reflect.Type]() {
		f.Set(reflect.ValueOf(&t).Elem())
	}
	if err, _ := call(t, "PrepareJSONSchema", arg)[0].Interface().(error); err != nil {
		return nil, err
	}
	return json.Marshal(arg.Interface())
}
