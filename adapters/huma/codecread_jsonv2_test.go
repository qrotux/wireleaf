//go:build go1.27 && goexperiment.jsonv2

package huma

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"

	"github.com/qrotux/wireleaf/jsonshape"
)

// jfInt reads any JSON number or string through UnmarshalJSONFrom; its
// UnmarshalText, which encoding/json v2 does not call beside it, refuses
// everything.
type jfInt int

func (j *jfInt) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	v, err := dec.ReadValue()
	if err != nil {
		return err
	}
	n, err := strconv.Atoi(strings.Trim(string(v), `"`))
	*j = jfInt(n)
	return err
}

func (*jfInt) UnmarshalText([]byte) error { return errors.New("jfInt: UnmarshalText called") }

// TestRequestUnmarshalJSONFromBeforeText pins that a request body whose type
// has UnmarshalJSONFrom beside UnmarshalText is described by the write rule,
// not as the string UnmarshalText alone would read, and that the same type as
// a response map value is the kind encoding/json writes.
func TestRequestUnmarshalJSONFromBeforeText(t *testing.T) {
	if !jsonshape.V2() {
		t.Fatal("a goexperiment.jsonv2 build links a legacy encoding/json")
	}
	a, h := ptrCodecAPI(t, false)
	var got jfInt
	Register(a, humav2.Operation{OperationID: "post-jf", Method: http.MethodPost, Path: "/jf"},
		func(_ context.Context, in *struct{ Body jfInt }) (*struct{}, error) {
			got = in.Body
			return nil, nil
		})
	registerGet(a, "/jfm", map[string]jfInt{"k": 3})
	if s := servedRequest(t, h, "/jf", `3`); s != int64Rule {
		t.Errorf("jfInt request body = %s, want %s", s, int64Rule)
	}
	if r := h.Post("/jf", strings.NewReader(`3`)); !isSuccess(r.Code) || got != 3 {
		t.Errorf("POST /jf 3 = %d, handler saw %d, want 2xx and 3: %s", r.Code, got, r.Body.String())
	}
	if schema, wire := servedWire(t, h, "/jfm"); wire != `{"k":3}` {
		t.Errorf("map[string]jfInt response = %s writing %s, want it writing {\"k\":3}", schema, wire)
	}
}
