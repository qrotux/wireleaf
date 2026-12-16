package huma

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
)

// ReadJSONInt and ReadJSONList read through UnmarshalJSON; their
// UnmarshalText, which encoding/json does not call beside it, refuses
// everything.
type (
	ReadJSONInt  int
	ReadJSONList []int
)

func (r *ReadJSONInt) UnmarshalJSON(b []byte) error {
	n, err := strconv.Atoi(strings.Trim(string(b), `"`))
	*r = ReadJSONInt(n)
	return err
}
func (*ReadJSONInt) UnmarshalText([]byte) error {
	return errors.New("ReadJSONInt: UnmarshalText called")
}

func (r *ReadJSONList) UnmarshalJSON(b []byte) error {
	var v []int
	err := json.Unmarshal(b, &v)
	*r = v
	return err
}
func (*ReadJSONList) UnmarshalText([]byte) error {
	return errors.New("ReadJSONList: UnmarshalText called")
}

// TestRequestJSONReadBeforeText pins that a request body whose type has
// UnmarshalJSON beside UnmarshalText is described by its kind, which
// encoding/json reads through UnmarshalJSON, not as the string UnmarshalText
// alone would read.
func TestRequestJSONReadBeforeText(t *testing.T) {
	a, h := ptrCodecAPI(t, false)
	var n ReadJSONInt
	var l ReadJSONList
	Register(a, humav2.Operation{OperationID: "post-n", Method: http.MethodPost, Path: "/n"},
		func(_ context.Context, in *struct{ Body ReadJSONInt }) (*struct{}, error) {
			n = in.Body
			return nil, nil
		})
	Register(a, humav2.Operation{OperationID: "post-l", Method: http.MethodPost, Path: "/l"},
		func(_ context.Context, in *struct{ Body ReadJSONList }) (*struct{}, error) {
			l = in.Body
			return nil, nil
		})
	if s := servedRequest(t, h, "/n", `3`); s != int64Rule {
		t.Errorf("ReadJSONInt request body = %s, want %s", s, int64Rule)
	}
	if s, want := servedRequest(t, h, "/l", `[1,2]`), `{"items":`+int64Rule+`,"type":["array","null"]}`; s != want {
		t.Errorf("ReadJSONList request body = %s, want %s", s, want)
	}
	if r := h.Post("/n", strings.NewReader(`3`)); !isSuccess(r.Code) || n != 3 {
		t.Errorf("POST /n 3 = %d, handler saw %d, want 2xx and 3: %s", r.Code, n, r.Body.String())
	}
	if r := h.Post("/l", strings.NewReader(`[1,2]`)); !isSuccess(r.Code) || !reflect.DeepEqual(l, ReadJSONList{1, 2}) {
		t.Errorf("POST /l [1,2] = %d, handler saw %v, want 2xx and [1 2]: %s", r.Code, l, r.Body.String())
	}
}
