package huma

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/include"
	"github.com/qrotux/wireleaf/reflector"
)

// paramTagAPI is an attached API whose operations Register checks.
func paramTagAPI(t *testing.T) (*API, humatest.TestAPI) {
	t.Helper()
	a := New(inputsGraph(t), include.DefaultOptions, "t", "1")
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	return a, h
}

// checkParamTag pins that registering I, whose parameter x carries a tag,
// panics exactly when the reflector refuses the field of S, the same type
// and tag in a struct, and then with the reflector's error. want, when set,
// is that error's text after the path, which the reflector gives today.
func checkParamTag[I, S any](t *testing.T, want string) {
	t.Helper()
	_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[S]()}, nil)
	if want != "" && (err == nil || !strings.HasSuffix(err.Error(), ".x: "+want)) {
		t.Fatalf("the reflector reflects %v with error %v, want %q", reflect.TypeFor[S](), err, want)
	}
	a, _ := paramTagAPI(t)
	msg := func() (msg string) {
		defer func() {
			if r := recover(); r != nil {
				msg = fmt.Sprint(r)
			}
		}()
		Register(a, humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x"},
			func(context.Context, *I) (*struct{}, error) { return nil, nil })
		return ""
	}()
	if err == nil {
		if msg != "" {
			t.Fatalf("the reflector accepts %v, but Register panics: %s", reflect.TypeFor[S](), msg)
		}
		return
	}
	_, tail, _ := strings.Cut(err.Error(), ".x: ")
	if !strings.HasPrefix(msg, "adapters/huma: parameter x (field X of ") || !strings.HasSuffix(msg, "): "+tail) {
		t.Fatalf("Register panics with %q, want the reflector's %q under the parameter's name", msg, err)
	}
}

// TestParamTagsChecked pins that Register runs a parameter field's tags
// through the reflector's tag check, as huma applies them to the parameter
// schema: an array parameter's scalar keywords reach its items.
func TestParamTagsChecked(t *testing.T) {
	t.Run("default out of the kind's range", func(t *testing.T) {
		checkParamTag[struct {
			X int8 `query:"x" default:"300"`
		}, struct {
			X int8 `json:"x" default:"300"`
		}](t, "tag default value 300 is out of range for int8")
	})
	t.Run("maxItems against a fixed length", func(t *testing.T) {
		checkParamTag[struct {
			X [3]int `query:"x" maxItems:"5"`
		}, struct {
			X [3]int `json:"x" maxItems:"5"`
		}](t, "tag maxItems 5 contradicts the fixed length 3 of [3]int")
	})
	t.Run("array keyword on a scalar", func(t *testing.T) {
		checkParamTag[struct {
			X int `header:"x" minItems:"1"`
		}, struct {
			X int `json:"x" minItems:"1"`
		}](t, "tag minItems does not apply to an integer, the JSON type the field is written as")
	})
	t.Run("array enum on the items", func(t *testing.T) {
		checkParamTag[struct {
			X []int8 `query:"x" enum:"1,300"`
		}, struct {
			X []int8 `json:"x" items.enum:"1,300"`
		}](t, "tag items.enum value 300 is out of range for int8")
	})
	t.Run("embedded struct", func(t *testing.T) {
		checkParamTag[struct{ ParamTagsEmbed }, struct {
			X int8 `json:"x" default:"300"`
		}](t, "tag default value 300 is out of range for int8")
	})
	t.Run("cookie", func(t *testing.T) {
		checkParamTag[struct {
			X int8 `cookie:"x" default:"300"`
		}, struct {
			X int8 `json:"x" default:"300"`
		}](t, "tag default value 300 is out of range for int8")
	})
	t.Run("form", func(t *testing.T) {
		checkParamTag[struct {
			X int8 `form:"x" default:"300"`
		}, struct {
			X int8 `json:"x" default:"300"`
		}](t, "tag default value 300 is out of range for int8")
	})
	// The reflector accepts these today; the bridge follows whatever it says.
	t.Run("maximum beyond the kind", func(t *testing.T) {
		checkParamTag[struct {
			X int8 `query:"x" maximum:"1000"`
		}, struct {
			X int8 `json:"x" maximum:"1000"`
		}](t, "")
	})
	t.Run("negative minLength", func(t *testing.T) {
		checkParamTag[struct {
			X string `query:"x" minLength:"-1"`
		}, struct {
			X string `json:"x" minLength:"-1"`
		}](t, "")
	})
	t.Run("zero multipleOf", func(t *testing.T) {
		checkParamTag[struct {
			X int `query:"x" multipleOf:"0"`
		}, struct {
			X int `json:"x" multipleOf:"0"`
		}](t, "")
	})
	t.Run("repeated enum value", func(t *testing.T) {
		checkParamTag[struct {
			X string `query:"x" enum:"a,a"`
		}, struct {
			X string `json:"x" enum:"a,a"`
		}](t, "")
	})
	t.Run("format wider than the kind", func(t *testing.T) {
		checkParamTag[struct {
			X int32 `query:"x" format:"int64"`
		}, struct {
			X int32 `json:"x" format:"int64"`
		}](t, "")
	})
}

// TestParamTagsValid pins that a parameter whose tags the reflector accepts
// registers and is served as huma applies them: huma's own tags (location,
// explode, required, hidden, doc, timeFormat) never reach the check, a codec
// type is checked as its kind, and an array parameter's scalar keywords and
// comma-list default are read as huma reads them.
func TestParamTagsValid(t *testing.T) {
	a, api := paramTagAPI(t)
	var q int8
	Register(a, humav2.Operation{OperationID: "get-v", Method: http.MethodGet, Path: "/v/{id}"},
		func(_ context.Context, in *struct {
			ID     string      `path:"id" doc:"the id" pattern:"^[a-z]+$"`
			Q      int8        `query:"q" minimum:"0" maximum:"10" required:"true"`
			IDs    []int8      `query:"ids,explode" maximum:"10" minItems:"1"`
			Tags   []string    `query:"tags" default:"a,b" enum:"a,b,c"`
			Status CodecStatus `query:"status" minimum:"0"`
			At     time.Time   `query:"at" timeFormat:"2006-01-02"`
			Trace  string      `header:"X-Trace" hidden:"true" maxLength:"8"`
			Sess   string      `cookie:"sess" minLength:"1"`
		}) (*struct{}, error) {
			q = in.Q
			return nil, nil
		})
	op := docOp(t, api, "/v/{id}", "get")
	for name, want := range map[string]string{
		"q":   `{"format":"int8","maximum":10,"minimum":0,"type":"integer"}`,
		"ids": `{"items":{"format":"int8","maximum":10,"minimum":-128,"type":"integer"},"minItems":1,"type":"array"}`,
	} {
		if got := schemaJSON(t, paramSchema(t, op, "query", name)); got != want {
			t.Errorf("query %s = %s, want %s", name, got, want)
		}
	}
	if resp := api.Get("/v/ab?q=7&ids=1"); !isSuccess(resp.Code) || q != 7 {
		t.Errorf("GET /v/ab?q=7&ids=1 = %d, handler saw %d: %s", resp.Code, q, resp.Body.String())
	}
	if resp := api.Get("/v/ab?q=11&ids=1"); resp.Code != http.StatusUnprocessableEntity {
		t.Errorf("GET /v/ab?q=11&ids=1 = %d, want 422: %s", resp.Code, resp.Body.String())
	}
}

// ParamTagsEmbed is embedded in an input struct, where huma finds its
// parameters as the input's own.
type ParamTagsEmbed struct {
	X int8 `query:"x" default:"300"`
}

// ParamTagsUUID is a byte array huma describes as a string for its
// UnmarshalText; ParamTagsSP describes itself; ParamTagsIDs and
// ParamTagsCodec are bound to components, ParamTagsCodec writing its own JSON.
type (
	ParamTagsUUID  [16]byte
	ParamTagsSP    int
	ParamTagsIDs   []int8
	ParamTagsCodec int
)

func (ParamTagsCodec) MarshalJSON() ([]byte, error) { return []byte(`"c"`), nil }

func (u *ParamTagsUUID) UnmarshalText(b []byte) error { copy(u[:], b); return nil }
func (ParamTagsSP) Schema(humav2.Registry) *humav2.Schema {
	return &humav2.Schema{Type: humav2.TypeString}
}

// TestParamTagsDescribedType pins that a parameter is checked as the type the
// bridge describes it as: a text-unmarshaling byte array, a url.URL and an
// http.Cookie as a string, a bound type as itself beside its $ref, and a
// SchemaProvider type not at all.
func TestParamTagsDescribedType(t *testing.T) {
	a, api := paramTagAPI(t)
	b := BridgeOf(a.Config().OpenAPI)
	if s, ok := b.paramShape(reflect.TypeFor[ParamTagsUUID](), map[reflect.Type]bool{}); !ok || s != reflect.TypeFor[string]() {
		t.Errorf("shape of ParamTagsUUID = %v, %v, want string", s, ok)
	}
	if _, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[struct {
		X int `json:"x" minLength:"1"`
	}]()}, nil); err == nil {
		t.Fatal("the reflector accepts minLength on an int, want it refused")
	}
	Register(a, humav2.Operation{OperationID: "get-d", Method: http.MethodGet, Path: "/d"},
		func(context.Context, *struct {
			U   ParamTagsUUID `query:"u" maxLength:"36"`
			SP  ParamTagsSP   `query:"sp" minLength:"1"`
			URL url.URL       `query:"url" maxLength:"2048"`
			Ex  url.URL       `query:"ex" example:"https://example.com"`
			Ref url.URL       `query:"ref" format:"uri-reference"`
			C   http.Cookie   `cookie:"session" example:"abc" minLength:"1"`
		}) (*struct{}, error) {
			return nil, nil
		})
	op := docOp(t, api, "/d", "get")
	if got, want := schemaJSON(t, paramSchema(t, op, "cookie", "session")), `{"examples":["abc"],"minLength":1,"type":"string"}`; got != want {
		t.Errorf("cookie session = %s, want %s", got, want)
	}
	for name, want := range map[string]string{
		"u":   `{"maxLength":36,"type":"string"}`,
		"sp":  `{"minLength":1,"type":"string"}`,
		"url": `{"format":"uri","maxLength":2048,"type":"string"}`,
		"ref": `{"format":"uri-reference","type":"string"}`,
	} {
		if got := schemaJSON(t, paramSchema(t, op, "query", name)); got != want {
			t.Errorf("query %s = %s, want %s", name, got, want)
		}
	}

	a, _ = paramTagAPI(t)
	a.Components().Add("ParamTagsIDs", apidoc.RawFragment(map[string]any{"type": "array", "items": map[string]any{"type": "integer"}}))
	a.Components().RegisterType(reflect.TypeFor[ParamTagsIDs](), "ParamTagsIDs")
	_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[struct {
		X ParamTagsIDs `json:"x" maximum:"10"`
	}]()}, a.Components().TypeNames())
	if err == nil {
		t.Fatal("the reflector accepts maximum beside the bound ParamTagsIDs, want it refused")
	}
	_, tail, _ := strings.Cut(err.Error(), ".x: ")
	assertPanicsWith(t, ": "+tail, func() {
		Register(a, humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x"},
			func(context.Context, *struct {
				IDs ParamTagsIDs `query:"x" maximum:"10"`
			}) (*struct{}, error) {
				return nil, nil
			})
	})
}

// TestParamTagsBoundCodec pins that a bound type with its own MarshalJSON
// needs the marshaler acknowledgement as a parameter once it carries a
// checked tag, as a struct field of that type does, and not before.
func TestParamTagsBoundCodec(t *testing.T) {
	bind := func() *API {
		a, _ := paramTagAPI(t)
		a.Components().Add("ParamTagsCodec", apidoc.RawFragment(map[string]any{"type": "string"}))
		a.Components().RegisterType(reflect.TypeFor[ParamTagsCodec](), "ParamTagsCodec")
		return a
	}
	Register(bind(), humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x"},
		func(context.Context, *struct {
			C ParamTagsCodec `query:"c"`
		}) (*struct{}, error) {
			return nil, nil
		})
	assertPanicsWith(t, "adapters/huma: parameter c (field C of ", func() {
		Register(bind(), humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x"},
			func(context.Context, *struct {
				C ParamTagsCodec `query:"c" minimum:"0"`
			}) (*struct{}, error) {
				return nil, nil
			})
	})
}

// ParamTagsNamedInput is a named input struct whose parameter tag the
// reflector refuses.
type ParamTagsNamedInput struct {
	Loose int8 `query:"x" maximum:"1000"`
}

// ParamTagsParseInput is a named input struct whose parameter tag the
// reflector cannot parse.
type ParamTagsParseInput struct {
	Limit int `query:"limit" maxLength:"abc"`
}

// ParamTagsCodecInput is a named input struct whose bound parameter type needs
// the marshaler acknowledgement once it carries a tag.
type ParamTagsCodecInput struct {
	C ParamTagsCodec `query:"c" minimum:"0"`
}

// TestParamTagsPanicText pins the exact panic text: the parameter's name
// replaces the holder path of the reflector's error, and an error without
// that location keeps the reflector's full text.
func TestParamTagsPanicText(t *testing.T) {
	panicText := func(a *API, register func(*API)) (msg string) {
		defer func() { msg = fmt.Sprint(recover()) }()
		register(a)
		return ""
	}
	a, _ := paramTagAPI(t)
	got := panicText(a, func(a *API) {
		Register(a, humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x"},
			func(context.Context, *ParamTagsNamedInput) (*struct{}, error) { return nil, nil })
	})
	const want = "adapters/huma: parameter x (field Loose of huma.ParamTagsNamedInput): tag maximum value 1000 is out of range for int8"
	if got != want {
		t.Fatalf("panic = %q, want %q", got, want)
	}

	a, _ = paramTagAPI(t)
	got = panicText(a, func(a *API) {
		Register(a, humav2.Operation{OperationID: "get-limit", Method: http.MethodGet, Path: "/limit"},
			func(context.Context, *ParamTagsParseInput) (*struct{}, error) { return nil, nil })
	})
	const wantParse = `adapters/huma: parameter limit (field Limit of huma.ParamTagsParseInput): failed to parse int value abc in tag maxLength: strconv.ParseInt: parsing "abc": invalid syntax`
	if got != wantParse {
		t.Fatalf("panic = %q, want %q", got, wantParse)
	}

	a, _ = paramTagAPI(t)
	a.Components().Add("ParamTagsCodec", apidoc.RawFragment(map[string]any{"type": "string"}))
	a.Components().RegisterType(reflect.TypeFor[ParamTagsCodec](), "ParamTagsCodec")
	got = panicText(a, func(a *API) {
		Register(a, humav2.Operation{OperationID: "get-c", Method: http.MethodGet, Path: "/c"},
			func(context.Context, *ParamTagsCodecInput) (*struct{}, error) { return nil, nil })
	})
	const wantFallback = "adapters/huma: parameter c (field C of huma.ParamTagsCodecInput): reflector: unacknowledged marshalers: " +
		"1 type(s) are reflected from their Go fields or kind, which may not match the bytes their codec methods write or read; " +
		"acknowledge each in Reflector.Marshalers and describe the difference with a Set delta, or describe it in Reflector.Substitutes: " +
		"github.com/qrotux/wireleaf/adapters/huma.ParamTagsCodec (json.Marshaler)"
	if got != wantFallback {
		t.Fatalf("panic = %q, want %q", got, wantFallback)
	}
}

// ParamTagsMapInput is a named input struct whose object parameter carries a
// scalar keyword, which the reflector refuses with an element hint.
type ParamTagsMapInput struct {
	F map[string]int `query:"f,deepObject" minimum:"1"`
}

// ParamTagsMapEnumInput is a named input struct whose object parameter
// carries enum values that fit its elements, which the reflector refuses
// with an element hint.
type ParamTagsMapEnumInput struct {
	F map[string]int `query:"f,deepObject" enum:"1"`
}

// ParamTagsHintValueInput is a named input struct whose refused enum value
// quotes the element hint's words.
type ParamTagsHintValueInput struct {
	N int `query:"n" enum:"; put it on the elements with x"`
}

// registerIn registers a no-op GET operation with input I through Register.
func registerIn[I any](a *API) {
	Register(a, humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x"},
		func(context.Context, *I) (*struct{}, error) { return nil, nil })
}

// TestParamTagsLocation pins the exact text Register panics with and
// CheckParams returns for real refusals: the parameter's name replaces the
// holder path of the reflector's PathError, the rest of its message kept, and
// an error without that location keeps the reflector's full text.
func TestParamTagsLocation(t *testing.T) {
	bindCodec := func(a *API) {
		a.Components().Add("ParamTagsCodec", apidoc.RawFragment(map[string]any{"type": "string"}))
		a.Components().RegisterType(reflect.TypeFor[ParamTagsCodec](), "ParamTagsCodec")
	}
	for _, tc := range []struct {
		name     string
		in       reflect.Type
		register func(*API)
		setup    func(*API)
		want     string
	}{
		{"tag", reflect.TypeFor[ParamTagsNamedInput](), registerIn[ParamTagsNamedInput], nil,
			"adapters/huma: parameter x (field Loose of huma.ParamTagsNamedInput): tag maximum value 1000 is out of range for int8"},
		{"tag parse", reflect.TypeFor[ParamTagsParseInput](), registerIn[ParamTagsParseInput], nil,
			`adapters/huma: parameter limit (field Limit of huma.ParamTagsParseInput): failed to parse int value abc in tag maxLength: strconv.ParseInt: parsing "abc": invalid syntax`},
		{"element hint", reflect.TypeFor[ParamTagsMapInput](), registerIn[ParamTagsMapInput], nil,
			"adapters/huma: parameter f (field F of huma.ParamTagsMapInput): tag minimum does not apply to an object, the JSON type the field is written as; " +
				"put it on the elements with additionalProperties.minimum; on a parameter, drop the tag"},
		{"element enum hint", reflect.TypeFor[ParamTagsMapEnumInput](), registerIn[ParamTagsMapEnumInput], nil,
			`adapters/huma: parameter f (field F of huma.ParamTagsMapEnumInput): tag enum value "1" is not an object, the JSON type the field is written as; ` +
				"put the values on the elements with additionalProperties.enum; on a parameter, drop the tag"},
		{"hint words in a value", reflect.TypeFor[ParamTagsHintValueInput](), registerIn[ParamTagsHintValueInput], nil,
			`adapters/huma: parameter n (field N of huma.ParamTagsHintValueInput): tag enum value "; put it on the elements with x" is not an integer, ` +
				"the JSON type the field is written as"},
		{"marshaler check", reflect.TypeFor[ParamTagsCodecInput](), registerIn[ParamTagsCodecInput], bindCodec,
			"adapters/huma: parameter c (field C of huma.ParamTagsCodecInput): reflector: unacknowledged marshalers: " +
				"1 type(s) are reflected from their Go fields or kind, which may not match the bytes their codec methods write or read; " +
				"acknowledge each in Reflector.Marshalers and describe the difference with a Set delta, or describe it in Reflector.Substitutes: " +
				"github.com/qrotux/wireleaf/adapters/huma.ParamTagsCodec (json.Marshaler)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, h := paramTagAPI(t)
			if tc.setup != nil {
				tc.setup(a)
			}
			if err := BridgeOf(h.OpenAPI()).CheckParams(tc.in); err == nil || err.Error() != tc.want {
				t.Errorf("CheckParams = %v, want %q", err, tc.want)
			}
			got := func() (msg string) {
				defer func() { msg = fmt.Sprint(recover()) }()
				tc.register(a)
				return ""
			}()
			if got != tc.want {
				t.Errorf("panic = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestCheckParamsDirect pins the check an operation registered through
// humav2.Register directly gets from CheckParams: Register's panic text as an
// error that unwraps to the reflector's, nil for tags the reflector accepts.
func TestCheckParamsDirect(t *testing.T) {
	_, api := humatest.New(t, NewConfig("t", "1"))
	b := BridgeOf(api.OpenAPI())

	err := b.CheckParams(reflect.TypeFor[ParamTagsNamedInput]())
	const want = "adapters/huma: parameter x (field Loose of huma.ParamTagsNamedInput): tag maximum value 1000 is out of range for int8"
	if err == nil || err.Error() != want {
		t.Fatalf("CheckParams = %v, want %q", err, want)
	}
	if pe := (*reflector.PathError)(nil); !errors.As(err, &pe) {
		t.Fatalf("CheckParams = %#v, want it to wrap a *reflector.PathError", err)
	}

	type goodInput struct {
		X int8 `query:"x" maximum:"100"`
	}
	if err := b.CheckParams(reflect.TypeFor[*goodInput]()); err != nil {
		t.Fatalf("CheckParams(*goodInput) = %v, want nil", err)
	}
	humav2.Register(api, humav2.Operation{OperationID: "get-x", Method: http.MethodGet, Path: "/x"},
		func(context.Context, *goodInput) (*struct{}, error) { return nil, nil })

	for _, in := range []reflect.Type{nil, reflect.TypeFor[*int]()} {
		want := fmt.Sprintf("adapters/huma: CheckParams: input %v is not a struct", in)
		if err := b.CheckParams(in); err == nil || err.Error() != want {
			t.Errorf("CheckParams(%v) = %v, want %q", in, err, want)
		}
	}
	const wantNil = "adapters/huma: CheckParams on a nil *Registry"
	if err := (*Registry)(nil).CheckParams(reflect.TypeFor[goodInput]()); err == nil || err.Error() != wantNil {
		t.Errorf("nil CheckParams = %v, want %q", err, wantNil)
	}
}
