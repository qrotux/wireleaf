package huma

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
)

type flipColor int

func (c flipColor) names() []string { return []string{"red", "green"} }

func (c flipColor) MarshalJSON() ([]byte, error) { return []byte(`"` + c.names()[c] + `"`), nil }

func (c flipColor) MarshalText() ([]byte, error) { return []byte(c.names()[c]), nil }

func (c *flipColor) UnmarshalText(b []byte) error {
	for i, n := range c.names() {
		if n == string(b) {
			*c = flipColor(i)
			return nil
		}
	}
	return fmt.Errorf("unknown color %q", b)
}

func (c *flipColor) UnmarshalJSON(b []byte) error {
	return c.UnmarshalText([]byte(strings.Trim(string(b), `"`)))
}

func (flipColor) Enum() []any { return []any{"red", "green"} }

type flipBody struct {
	Color flipColor `json:"color"`
}

type flipInput struct {
	Body flipBody
}

// A marshaler typed by its Enum is validated as a string enum: the integer a
// plain int kind would admit is refused.
func TestBridgeValidatesMarshalerEnumAsString(t *testing.T) {
	api, _, _, _ := newE2EAPI(t)
	reached := 0
	humav2.Register(api, humav2.Operation{
		OperationID: "put-flip",
		Method:      http.MethodPut,
		Path:        "/flip",
	}, func(ctx context.Context, in *flipInput) (*struct{}, error) {
		reached++
		return nil, nil
	})

	if r := api.Put("/flip", map[string]any{"color": "green"}); r.Code >= 300 {
		t.Fatalf("string member = %d: %s", r.Code, r.Body.String())
	}
	if reached != 1 {
		t.Fatalf("handler reached %d times, want 1", reached)
	}
	if r := api.Put("/flip", map[string]any{"color": 1}); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("integer = %d (must be 422): %s", r.Code, r.Body.String())
	}
	if r := api.Put("/flip", map[string]any{"color": "blue"}); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("non-member string = %d (must be 422): %s", r.Code, r.Body.String())
	}
	if reached != 1 {
		t.Fatalf("handler reached by a rejected body: %d", reached)
	}
}
