package huma

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	humav2 "github.com/danielgtaylor/huma/v2"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/graph"
	"github.com/qrotux/wireleaf/include"
	"github.com/qrotux/wireleaf/jsonshape"
)

// API is the wiring object of a wireleaf-backed huma service: the compiled
// graph, the include options the planner AND the document use, the shared
// component set, and the huma API once attached. Order: New → Attach → every
// Bind → Register.
type API struct {
	g        *graph.Graph
	opts     include.Options
	c        *apidoc.Components
	cfg      humav2.Config
	syntax   apidoc.FilterSyntax
	policies include.Policies
	huma     humav2.API

	// bound records every Node[W] wrapper type a Bind registered, so Register
	// can refuse an output type carrying an unbound wrapper. Keyed by the
	// wrapper type alone, because that is all checkBound sees on an output.
	bound map[reflect.Type]bool

	// bindings is Bind's idempotency key: the PAIR (node, Node[W]). Keying it
	// on the wrapper alone would let a second node declaring the same wire type
	// skip RegisterNode and silently document as the FIRST node's component;
	// with the pair, the second Bind reaches RegisterNode and apidoc refuses
	// the remap, loudly.
	bindings map[bindKey]bool
}

// bindKey identifies one Bind: a graph node name plus the Node[W] wrapper type.
type bindKey struct {
	node    string
	wrapper reflect.Type
}

// Option customizes New.
type Option func(*apiOpts)

type apiOpts struct {
	syntax   apidoc.FilterSyntax
	cfg      []ConfigOpt
	policies include.Policies
}

// WithFilterSyntax selects how ?where is spelled (default apidoc.FilterJSON).
func WithFilterSyntax(s apidoc.FilterSyntax) Option { return func(o *apiOpts) { o.syntax = s } }

// WithConfig forwards options to NewConfig.
func WithConfig(c ...ConfigOpt) Option { return func(o *apiOpts) { o.cfg = append(o.cfg, c...) } }

// WithPolicies sets the engine-wide materialize-time policies every Bound
// hands to the engine. Without it the bridge passes the zero Policies.
func WithPolicies(p include.Policies) Option { return func(o *apiOpts) { o.policies = p } }

// New emits the graph's components into a fresh set and builds the huma
// config over it. Zero opts means include.DefaultOptions. Any emission
// failure is a wiring error and panics.
func New(g *graph.Graph, opts include.Options, title, version string, o ...Option) *API {
	if g == nil {
		panic("adapters/huma: New needs a compiled graph")
	}
	if opts == (include.Options{}) {
		opts = include.DefaultOptions
	}
	ao := apiOpts{syntax: apidoc.FilterJSON}
	for _, f := range o {
		if f != nil {
			f(&ao)
		}
	}
	co := resolveConfigOpts(ao.cfg)
	c := apidoc.NewComponents()
	frags, err := apidoc.EmitComponents(co.reflector, g.Roots())
	if err != nil {
		panic(fmt.Sprintf("adapters/huma: emitting graph components: %v", err))
	}
	for _, name := range slices.Sorted(maps.Keys(frags)) {
		// Checked here, not left to registerLibraryComponents: that installer
		// would refuse the name too, but as a schema conflict on ITS component,
		// which points away from the node that caused it.
		if slices.Contains(libraryComponents, name) {
			panic(fmt.Sprintf("adapters/huma: node %q collides with the library component of the same name", name))
		}
		c.Add(name, frags[name])
	}
	// Last, so NewConfig sees the instance that emitted the graph even when the
	// caller passed no reflector.
	cfgOpts := append([]ConfigOpt{WithRegistry(c)}, ao.cfg...)
	cfgOpts = append(cfgOpts, WithReflector(co.reflector))
	return &API{
		g: g, opts: opts, c: c, syntax: ao.syntax, policies: ao.policies,
		cfg:      NewConfig(title, version, cfgOpts...),
		bound:    map[reflect.Type]bool{},
		bindings: map[bindKey]bool{},
	}
}

// Config returns the huma configuration to build the router adapter with.
func (a *API) Config() humav2.Config { return a.cfg }

// Components returns the shared component set.
func (a *API) Components() *apidoc.Components { return a.c }

// Graph returns the compiled graph.
func (a *API) Graph() *graph.Graph { return a.g }

// Options returns the include options the planner and the document share.
func (a *API) Options() include.Options { return a.opts }

// Attach installs the request middleware on h, hooks the document so Inputs'
// pruning runs on every operation huma adds, and makes Register usable. Call
// it once.
func (a *API) Attach(h humav2.API) {
	if h == nil {
		panic("adapters/huma: Attach needs a huma API")
	}
	if a.huma != nil {
		panic("adapters/huma: Attach called twice")
	}
	h.UseMiddleware(requestMiddleware)
	// The pruning is a document hook, not a step after Register, because h may
	// be a *humav2.Group: a group rewrites op.Path through its prefix modifier
	// on the way to AddOperation, so the path Register holds is not the path
	// the operation is filed under and looking it up by that path would panic.
	// OnAddOperation runs with the operation huma actually filed — after
	// processInputType appended the ListQuery-derived parameters, and under
	// its final path. A hidden operation is never added, and has nothing to
	// prune.
	oapi := h.OpenAPI()
	oapi.OnAddOperation = append(oapi.OnAddOperation, func(_ *humav2.OpenAPI, op *humav2.Operation) {
		dropQueryParams(op)
	})
	a.huma = h
}

// Errors is the package-level Errors, kept on the API for symmetry.
func (a *API) Errors(defs ...ErrorDef) OpOpt { return Errors(defs...) }

var (
	errInvalidInclude    = ErrorDef{Status: 400, Code: string(include.INVALID_INCLUDE), Message: "unknown or malformed include path"}
	errInvalidSort       = ErrorDef{Status: 400, Code: string(include.INVALID_SORT), Message: "sort key not accepted by this resource"}
	errInvalidPagination = ErrorDef{Status: 400, Code: string(include.INVALID_PAGINATION), Message: "page, cursor or limit outside the resource's contract"}
	errInvalidFilter     = ErrorDef{Status: 400, Code: string(include.INVALID_FILTER), Message: "filter names an unknown field, edge or operator"}
)

// Include documents the ?include parameter of res with the API's limits and
// the 400 it can produce.
func (a *API) Include(res include.Resource) OpOpt {
	inc := IncludeParamWithLimits(res, a.opts.Limits)
	errs := Errors(errInvalidInclude)
	return func(op *humav2.Operation) { inc(op); errs(op) }
}

// Inputs documents every list parameter of res (apidoc.InputParams) and the
// 400 codes ResolveInputs can produce. Parameters already declared on the
// operation by name are left alone.
//
// DOCUMENTATION ONLY. huma validates a query parameter against the tags of
// the input struct's own field and nothing else, so a parameter that exists
// only here is never checked by huma — the enforcement is Bound.List →
// include.ResolveInputs, which reads the same include.Inputs this documents.
// The two cannot drift because they share the source; they are nonetheless
// two different mechanisms, and the 400s below come from the resolver.
//
// ORDER MATTERS. Inputs also PRUNES: every query parameter huma would derive
// from ListQuery that this resource does not accept (the off-mode page or
// cursor, sort when the node disabled sorting, where when it disabled
// filtering) is removed from the registered operation, so the document never
// advertises an input the resolver will reject. The "already declared" snapshot
// that exempts a parameter from both the documenting and the pruning is taken
// when the decorator RUNS — so an application that wants to keep one of those
// names on the operation must declare it BEFORE Inputs() in the option list; a
// decorator listed after Inputs() is invisible to it and its parameter is
// pruned.
func (a *API) Inputs(res include.Resource) OpOpt {
	params := apidoc.InputParams(res, a.opts.Limits, a.syntax)
	in, _ := include.InputsOf(res)
	defs := []ErrorDef{errInvalidInclude, errInvalidPagination}
	if in.Sort.Enabled {
		defs = append(defs, errInvalidSort)
	}
	if in.Filter.Enabled {
		defs = append(defs, errInvalidFilter)
	}
	errs := Errors(defs...)
	return func(op *humav2.Operation) {
		declared := map[string]bool{}
		for _, p := range op.Parameters {
			if p != nil && p.In == "query" {
				declared[p.Name] = true
			}
		}
		for _, p := range params {
			if declared[p.Name] {
				continue
			}
			schema, err := toHuma(apidoc.RawFragment(p.Schema).IR())
			if err != nil {
				panic(fmt.Sprintf("adapters/huma: building the %s parameter schema: %v", p.Name, err))
			}
			hp := &humav2.Param{Name: p.Name, In: "query", Description: p.Description, Schema: schema, Style: p.Style}
			if p.Style != "" {
				// A style carries its own explode default, so a styled
				// parameter states the flag either way; an unstyled one
				// keeps huma's form/true default.
				explode := p.Explode
				hp.Explode = &explode
			}
			op.Parameters = append(op.Parameters, hp)
		}
		errs(op)
		// ListQuery carries EVERY list field (the resolver must see a value
		// the resource does not accept in order to reject it), and huma
		// derives a query parameter from each tagged field; everything
		// InputParams left out is therefore pruned. Not here — huma appends
		// the struct-derived parameters after the decorators run — so this
		// only records the names and Attach's OnAddOperation hook removes them.
		documented := map[string]bool{}
		for _, p := range params {
			documented[p.Name] = true
		}
		var drop []string
		for _, name := range listQueryParams {
			if !documented[name] && !declared[name] {
				drop = append(drop, name)
			}
		}
		if len(drop) > 0 {
			m := maps.Clone(op.Metadata) // never write through a shared base's map
			if m == nil {
				m = map[string]any{}
			}
			prev, _ := m[metaDropQuery].([]string)
			m[metaDropQuery] = append(append([]string{}, prev...), drop...)
			op.Metadata = m
		}
	}
}

// listQueryParams are the query parameter names huma derives from ListQuery,
// read off its tags so a field added there is pruned without a second edit.
var listQueryParams = queryTagsOf(reflect.TypeFor[ListQuery]())

func queryTagsOf(t reflect.Type) []string {
	var names []string
	for i := 0; i < t.NumField(); i++ {
		if name := t.Field(i).Tag.Get("query"); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// metaDropQuery is the operation-metadata key Inputs uses to tell the
// document hook which huma-derived query parameters the resource does not
// accept. huma's Operation.Metadata is yaml:"-", so it never reaches the
// document.
const metaDropQuery = "wireleaf:drop-query-params"

// dropQueryParams removes the parameters Inputs marked from op, in place. It
// runs from Attach's OnAddOperation hook, so op is the operation huma filed in
// the document: its parameter list is final and its path is whatever a group
// prefix made it.
func dropQueryParams(op *humav2.Operation) {
	names, _ := op.Metadata[metaDropQuery].([]string)
	if len(names) == 0 {
		return
	}
	drop := map[string]bool{}
	for _, n := range names {
		drop[n] = true
	}
	kept := op.Parameters[:0:0]
	for _, p := range op.Parameters {
		if p != nil && p.In == "query" && drop[p.Name] {
			continue
		}
		kept = append(kept, p)
	}
	op.Parameters = kept
}

// Register registers op with its decorators on the attached huma API, once
// the reflector accepts the parameter tags of I and the response body of O and,
// with the bridge registry, no field of I or O holds itself where huma's walk
// of them would never end.
func Register[I, O any](a *API, op humav2.Operation, handler func(context.Context, *I) (*O, error), opts ...OpOpt) {
	if a == nil {
		panic("adapters/huma: Register on a nil *API")
	}
	if a.huma == nil {
		panic("adapters/huma: Register before Attach")
	}
	a.checkBound(reflect.TypeFor[O]())
	hop := Op(op, opts...)
	if c := a.huma.OpenAPI().Components; c != nil {
		if b, ok := c.Schemas.(*Registry); ok {
			// huma's walk of the input type follows every exported field, and
			// asks the registry first only for a parameter and a body it
			// describes, so a self-holding field elsewhere hangs it before
			// Schema could refuse it.
			b.assertNotSelfHeld(reflect.TypeFor[I](), false, "")
			b.checkHeaders(reflect.TypeFor[O]())
			// huma searches a multipart form for parameters whether or not it
			// describes it, and asks for its fields first only when it does.
			form, asked := formType(reflect.TypeFor[I](), hop)
			if form != nil && !asked {
				if again, ok := selfHeld(form); ok {
					panic(selfHeldPanic(selfHeldWhat(form, again, fmt.Sprintf("the form type of field RawBody of %v", reflect.TypeFor[I]())), again,
						"which huma's search of a multipart form for parameters never leaves"))
				}
				checkSearch(form, "which huma's search of a multipart form's fields for parameters never leaves", "Body")
			}
			// huma applies a parameter field's tags after Registry.Schema, which
			// sees only the type, so they are checked here, before huma serves them.
			if err := b.checkParams(reflect.TypeFor[I]()); err != nil {
				panic(err.Error())
			}
			b.checkResponseBody(reflect.TypeFor[O]())
			// huma's Schema call cannot tell a request body from a response
			// body, a response header or a multipart form field, so the
			// registry is told which is which for this operation.
			b.reqBody, b.respBody = requestBodyType(reflect.TypeFor[I](), hop), responseBodyType(reflect.TypeFor[O]())
			b.out = reflect.TypeFor[O]()
			if asked && form.Kind() == reflect.Struct {
				b.form = form
			}
			defer func() { b.reqBody, b.respBody, b.out, b.form = nil, nil, nil, nil }()
		}
	}
	humav2.Register(a.huma, hop, handler)
}

// bodyType is the type of t's Body field as huma finds it, or nil.
func bodyType(t reflect.Type) reflect.Type {
	if t.Kind() != reflect.Struct {
		return nil
	}
	if f, ok := t.FieldByName("Body"); ok {
		return f.Type
	}
	return nil
}

// responseBodyType is bodyType of out, or nil for a func(huma.Context) body,
// which huma streams and asks no schema for.
func responseBodyType(out reflect.Type) reflect.Type {
	if t := bodyType(out); t != nil && t.Kind() != reflect.Func {
		return t
	}
	return nil
}

// formType is the T of in's RawBody MultipartFormFiles[T], or nil, and
// whether huma asks for T's fields: huma takes a RawBody whose type is named
// MultipartFormFiles for one, and asks for its fields unless the field's
// content type is another or a multipart/form-data schema is already there,
// from op or from a Body field of that content type, which huma reads first.
func formType(in reflect.Type, op humav2.Operation) (reflect.Type, bool) {
	if in.Kind() != reflect.Struct {
		return nil, false
	}
	f, ok := in.FieldByName("RawBody")
	if !ok || f.Type.Kind() != reflect.Struct || !strings.HasPrefix(f.Type.Name(), "MultipartFormFiles") {
		return nil, false
	}
	data, ok := f.Type.FieldByName("data")
	if !ok || data.Type.Kind() != reflect.Pointer {
		return nil, false
	}
	if c := f.Tag.Get("contentType"); c != "" && c != "multipart/form-data" {
		return data.Type.Elem(), false
	}
	if body, ok := in.FieldByName("Body"); ok && body.Tag.Get("contentType") == "multipart/form-data" {
		return data.Type.Elem(), false
	}
	return data.Type.Elem(), op.RequestBody == nil || op.RequestBody.Content["multipart/form-data"] == nil
}

// requestBodyType is bodyType of in, or nil when op already holds a schema
// for the body's content type: huma then never asks for the body, so the next
// ask for its type is not the request body's.
func requestBodyType(in reflect.Type, op humav2.Operation) reflect.Type {
	t := bodyType(in)
	if t == nil || op.RequestBody == nil {
		return t
	}
	f, _ := in.FieldByName("Body")
	contentType := "application/json"
	if c := f.Tag.Get("contentType"); c != "" {
		contentType = c
	}
	if m := op.RequestBody.Content[contentType]; m != nil && m.Schema != nil {
		return nil
	}
	return t
}

// checkResponseBody panics on a struct the Body field of out holds where
// encoding/json cannot take its address (directly, as a map value, or as the
// element of an array held so) whose write method needs a pointer. huma's
// Register handler marshals vo.Field(outBodyIndex).Interface(), a copy of the
// response body, so encoding/json never calls that method and writes bytes the
// struct's schema does not describe. A request body is decoded into an
// addressable field and is not checked.
func (b *Registry) checkResponseBody(out reflect.Type) {
	if out.Kind() != reflect.Struct {
		return
	}
	f, ok := out.FieldByName("Body")
	if !ok {
		return
	}
	t, addressable, inMap := f.Type, false, false
	seen := map[reflect.Type]bool{}
	// A container with its own write method is written whole, so its elements
	// are never reached; one that holds itself (type L []L) holds no struct.
	for k := t.Kind(); k == reflect.Pointer || k == reflect.Slice || k == reflect.Map || k == reflect.Array; k = t.Kind() {
		if seen[t] || k != reflect.Pointer && jsonshape.CodecOf(t).Writer(addressable) != jsonshape.NoWriter {
			return
		}
		seen[t] = true
		switch k {
		case reflect.Pointer, reflect.Slice:
			addressable = true
		case reflect.Map:
			addressable, inMap = false, true
		}
		t = t.Elem()
	}
	// A SchemaProvider's schema and a substitute's As are the caller's own
	// description of the bytes.
	if addressable || t.Kind() != reflect.Struct || t.Implements(schemaProviderType) || reflect.PointerTo(t).Implements(schemaProviderType) {
		return
	}
	if _, ok := b.substituteOf(t); ok {
		return
	}
	c := jsonshape.CodecOf(t)
	if c.Writer(false) == c.Writer(true) {
		return
	}
	name := typeName(t)
	fix := fmt.Sprintf("declare the field as Body *%s", name)
	if t != f.Type {
		fix = fmt.Sprintf("hold it through a pointer in the body ([N]*%[1]s)", name)
		if inMap {
			fix = fmt.Sprintf("hold it through a pointer in the body (map[K]*%[1]s, [N]*%[1]s)", name)
		}
		// A named holder's map value is written from its fields, which the
		// reflector describes there only for a text writer: a JSON writer's
		// value takes the component every reach shares, which a Set delta
		// makes the method's bytes.
		if inMap && c.Writer(true) == jsonshape.TextWriter {
			fix += ", or make the body a named struct type holding the map"
		}
	}
	panic(fmt.Sprintf("adapters/huma: %v is held by value in the response body %v, where encoding/json cannot take its address "+
		"(huma marshals a copy of the response body, and a map value or an element of an array held by value is not addressable), "+
		"so its pointer-receiver write method is never called and the bytes are not the ones its schema describes; "+
		"%s, which the reflector describes once Reflector.Marshalers acknowledges %s, "+
		"or give the method a value receiver (a value-receiver MarshalJSON still needs that acknowledgement)",
		t, f.Type, fix, name))
}

// checkHeaders panics on a field of out that huma's search for response
// headers, findHeaders, never leaves (see checkSearch).
func (b *Registry) checkHeaders(out reflect.Type) {
	// huma refuses an output that is not a struct, which this walk would
	// follow without end were it self-holding.
	if out.Kind() != reflect.Struct {
		return
	}
	checkSearch(out, "which huma's search of a response's fields for headers never leaves", "Status", "Body")
}

// checkSearch panics on a field of the struct t that huma's findInType,
// searching it without recursing into named struct fields, never leaves: it
// reads every exported field but those named in skip, the fields of a struct
// an embedded field reaches through containers included, and follows a field
// whose elements reach a type again with no struct between without end, in
// baseType for a named field and by recursion for an embedded one.
func checkSearch(t reflect.Type, why string, skip ...string) {
	seen := map[reflect.Type]bool{}
	var walk func(t reflect.Type)
	walk = func(t reflect.Type) {
		for k := t.Kind(); k == reflect.Pointer || k == reflect.Slice || k == reflect.Array || k == reflect.Map; k = t.Kind() {
			t = t.Elem()
		}
		if t.Kind() != reflect.Struct || seen[t] {
			return
		}
		seen[t] = true
		for i := range t.NumField() {
			f := t.Field(i)
			if !f.IsExported() || slices.Contains(skip, f.Name) {
				continue
			}
			if again, ok := selfHeld(f.Type); ok {
				panic(selfHeldPanic(selfHeldWhat(f.Type, again, fmt.Sprintf("field %s of %v", f.Name, t)), again, why))
			}
			if f.Anonymous {
				walk(f.Type)
			}
		}
	}
	walk(t)
}

// checkBound walks t and panics on a Node[W] wrapper no Bind registered:
// Node[W].Schema would otherwise fail deep inside huma's reflection.
func (a *API) checkBound(t reflect.Type) {
	seen := map[reflect.Type]bool{}
	var walk func(reflect.Type)
	walk = func(t reflect.Type) {
		if t == nil || seen[t] {
			return
		}
		seen[t] = true
		switch t.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			walk(t.Elem())
		case reflect.Map:
			walk(t.Key())
			walk(t.Elem())
		case reflect.Struct:
			// Both wrappers Bind registers: this package's Node[W] and the
			// core apidoc.Node[W] it embeds.
			if isNodeWrapper(t) {
				if !a.bound[t] {
					panic(fmt.Sprintf("adapters/huma: output carries %s but no Bind registered it (call Bind before Register)", t))
				}
				return
			}
			for i := 0; i < t.NumField(); i++ {
				walk(t.Field(i).Type)
			}
		}
	}
	walk(t)
}

func isNodeWrapper(t reflect.Type) bool {
	pkg := t.PkgPath()
	return (pkg == reflect.TypeFor[API]().PkgPath() || pkg == reflect.TypeFor[apidoc.Node[struct{}]]().PkgPath()) && strings.HasPrefix(t.Name(), "Node[")
}
