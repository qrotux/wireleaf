package huma

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/reflector"
)

type CasingItem struct {
	Name string `json:"name,omitempty" maxLength:"3"`
}

type CasingEmbedded struct {
	Inner string `json:"inner,omitempty" maxLength:"3"`
}

type CasingMatrixBody struct {
	Top    string                `json:"top,omitempty" maxLength:"3"`
	Nested CasingItem            `json:"nested,omitzero"`
	List   []CasingItem          `json:"list,omitempty"`
	Map    map[string]CasingItem `json:"map,omitempty"`
	Ptr    *CasingItem           `json:"ptr,omitempty"`
	Ign    string                `json:"ign,omitempty,case:ignore" maxLength:"3"`
	CasingEmbedded
}

type CasingForm struct {
	Item CasingItem `form:"item" contentType:"application/json"`
}

// casingAPI registers POST /item, POST /matrix and POST /form, each recording
// the decoded input into the returned pointers.
func casingAPI(t *testing.T, opts ...ConfigOpt) (humatest.TestAPI, *CasingItem, *CasingMatrixBody, *CasingForm) {
	t.Helper()
	_, api := humatest.New(t, NewConfig("casing", "1.0.0", opts...))
	item, matrix, form := new(CasingItem), new(CasingMatrixBody), new(CasingForm)
	humav2.Register(api, humav2.Operation{OperationID: "post-item", Method: http.MethodPost, Path: "/item"},
		func(_ context.Context, in *struct{ Body CasingItem }) (*struct{}, error) {
			*item = in.Body
			return nil, nil
		})
	humav2.Register(api, humav2.Operation{OperationID: "post-matrix", Method: http.MethodPost, Path: "/matrix"},
		func(_ context.Context, in *struct{ Body CasingMatrixBody }) (*struct{}, error) {
			*matrix = in.Body
			return nil, nil
		})
	humav2.Register(api, humav2.Operation{OperationID: "post-form", Method: http.MethodPost, Path: "/form"},
		func(_ context.Context, in *struct {
			RawBody humav2.MultipartFormFiles[CasingForm]
		}) (*struct{}, error) {
			*form = *in.RawBody.Data()
			return nil, nil
		})
	return api, item, matrix, form
}

func isSuccess(code int) bool { return code >= 200 && code < 300 }

func TestBodyMiscasedKeyDoesNotBypassValidation(t *testing.T) {
	api, item, _, _ := casingAPI(t)

	*item = CasingItem{Name: "unset"}
	resp := api.Post("/item", strings.NewReader(`{"NAME":"toolong"}`))
	if !isSuccess(resp.Code) {
		t.Fatalf(`{"NAME":"toolong"} = %d, want 2xx: %s`, resp.Code, resp.Body)
	}
	if item.Name != "" {
		t.Errorf(`{"NAME":"toolong"} reached the handler as Name = %q, want ""`, item.Name)
	}

	resp = api.Post("/item", strings.NewReader(`{"name":"toolong"}`))
	if resp.Code != http.StatusUnprocessableEntity {
		t.Errorf(`{"name":"toolong"} = %d, want 422: %s`, resp.Code, resp.Body)
	}
}

func TestBodyMiscasedKeyClosedObject(t *testing.T) {
	api, _, _, _ := casingAPI(t, WithReflector(&reflector.Reflector{CloseObjects: true}))

	resp := api.Post("/item", strings.NewReader(`{"NAME":"x"}`))
	if resp.Code != http.StatusUnprocessableEntity {
		t.Errorf(`{"NAME":"x"} under CloseObjects = %d, want 422: %s`, resp.Code, resp.Body)
	}
}

func TestMultipartJSONFieldMiscasedKey(t *testing.T) {
	api, _, _, form := casingAPI(t)
	post := func(item string) int {
		t.Helper()
		body := "--B\r\n" +
			"Content-Disposition: form-data; name=\"item\"\r\n" +
			"Content-Type: application/json\r\n\r\n" +
			item + "\r\n--B--\r\n"
		resp := api.Post("/form", "Content-Type: multipart/form-data; boundary=B", strings.NewReader(body))
		if !isSuccess(resp.Code) && resp.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s = %d: %s", item, resp.Code, resp.Body)
		}
		return resp.Code
	}

	*form = CasingForm{Item: CasingItem{Name: "unset"}}
	if code := post(`{"NAME":"toolong"}`); !isSuccess(code) {
		t.Fatalf(`form field {"NAME":"toolong"} = %d, want 2xx`, code)
	}
	if form.Item.Name != "" {
		t.Errorf(`form field {"NAME":"toolong"} reached the handler as Name = %q, want ""`, form.Item.Name)
	}
	if code := post(`{"name":"toolong"}`); code != http.StatusUnprocessableEntity {
		t.Errorf(`form field {"name":"toolong"} = %d, want 422`, code)
	}
}

// Pins one outcome for both encoding/json implementations: a mis-cased key is
// an unknown property, accepted and never decoded into a field when objects
// are open, rejected under CloseObjects. A case:ignore field takes any case,
// so with open objects a mis-cased key fills it past its maxLength.
func TestBodyMiscasedKeyMatrix(t *testing.T) {
	cases := []struct {
		name string
		body string
		open CasingMatrixBody
	}{
		{"exact key", `{"nested":{"name":"ok"}}`, CasingMatrixBody{Nested: CasingItem{Name: "ok"}}},
		{"top level", `{"TOP":"toolong"}`, CasingMatrixBody{}},
		{"nested struct", `{"nested":{"NAME":"toolong"}}`, CasingMatrixBody{}},
		{"slice element", `{"list":[{"NAME":"toolong"}]}`, CasingMatrixBody{List: []CasingItem{{}}}},
		{"map value", `{"map":{"k":{"NAME":"toolong"}}}`, CasingMatrixBody{Map: map[string]CasingItem{"k": {}}}},
		{"pointer", `{"ptr":{"NAME":"toolong"}}`, CasingMatrixBody{Ptr: &CasingItem{}}},
		{"embedded promoted field", `{"INNER":"toolong"}`, CasingMatrixBody{}},
		{"case:ignore field", `{"IGN":"toolong"}`, CasingMatrixBody{Ign: "toolong"}},
	}
	for _, closed := range []bool{false, true} {
		api, _, got, _ := casingAPI(t, WithReflector(&reflector.Reflector{CloseObjects: closed}))
		for _, tc := range cases {
			*got = CasingMatrixBody{Top: "unset"}
			resp := api.Post("/matrix", strings.NewReader(tc.body))
			switch {
			case !closed || tc.name == "exact key":
				if !isSuccess(resp.Code) {
					t.Errorf("closed=%v %s: %s = %d, want 2xx: %s", closed, tc.name, tc.body, resp.Code, resp.Body)
				} else if !reflect.DeepEqual(*got, tc.open) {
					t.Errorf("closed=%v %s: %s decoded to %+v, want %+v", closed, tc.name, tc.body, *got, tc.open)
				}
			case resp.Code != http.StatusUnprocessableEntity:
				t.Errorf("closed=%v %s: %s = %d, want 422: %s", closed, tc.name, tc.body, resp.Code, resp.Body)
			}
		}
	}
}
