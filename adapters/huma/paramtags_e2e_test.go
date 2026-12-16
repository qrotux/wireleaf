package huma

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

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
	if !strings.HasPrefix(msg, "adapters/huma: parameter x: reflector: ") || !strings.HasSuffix(msg, ": "+tail) {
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
