package huma

import (
	"net/http"
	"testing"
)

type (
	NilBodyUser struct {
		Name string `json:"name"`
	}
	NilBodyEnvelope[T any] struct {
		Data T `json:"data"`
	}
)

// TestNilBodyPointerBareRef pins that a response body held through a pointer
// is served as its component's bare $ref, which refuses the null a handler's
// nil pointer writes with status 200, while a non-nil body validates.
func TestNilBodyPointerBareRef(t *testing.T) {
	const userRef = `{"$ref":"#/components/schemas/NilBodyUser"}`
	const envRef = `{"$ref":"#/components/schemas/NilBodyEnvelopeNilBodyUser"}`
	for _, c := range []struct {
		name, ref string
		nilReg    func(*API)
		okReg     func(*API)
		okWire    string
	}{
		{"struct", userRef,
			func(a *API) { registerGet[*NilBodyUser](a, "/n", nil) },
			func(a *API) { registerGet(a, "/n", &NilBodyUser{Name: "a"}) },
			`{"name":"a"}`},
		{"generic envelope", envRef,
			func(a *API) { registerGet[*NilBodyEnvelope[*NilBodyUser]](a, "/n", nil) },
			func(a *API) {
				registerGet(a, "/n", &NilBodyEnvelope[*NilBodyUser]{Data: &NilBodyUser{Name: "a"}})
			},
			`{"data":{"name":"a"}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, h := ptrCodecAPI(t, false)
			c.nilReg(a)
			schema, _, _ := servedResponse(t, h, "/n")
			if code := h.Get("/n").Code; code != http.StatusOK {
				t.Errorf("nil body status = %d, want 200", code)
			}
			if schema != c.ref {
				t.Errorf("response schema = %s, want %s", schema, c.ref)
			}
			if wire := refusedWire(t, h, "/n"); wire != "null" {
				t.Errorf("nil body writes %s, want null", wire)
			}

			a, h = ptrCodecAPI(t, false)
			c.okReg(a)
			if _, wire := servedWire(t, h, "/n"); wire != c.okWire {
				t.Errorf("non-nil body writes %s, want %s", wire, c.okWire)
			}
		})
	}
}
