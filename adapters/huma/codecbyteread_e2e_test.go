package huma

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"
	"time"

	humav2 "github.com/danielgtaylor/huma/v2"
)

// Byte types read through UnmarshalText alone (U), or through UnmarshalJSON
// ahead of UnmarshalText (JR), with no write method.
type (
	CodecHashU   [4]byte
	CodecBytesU  []byte
	CodecHashJR  [4]byte
	CodecBytesJR []byte
)

func (*CodecHashU) UnmarshalText([]byte) error  { return nil }
func (*CodecBytesU) UnmarshalText([]byte) error { return nil }

func (h *CodecHashJR) UnmarshalJSON(b []byte) error {
	type plain CodecHashJR
	return json.Unmarshal(b, (*plain)(h))
}
func (*CodecHashJR) UnmarshalText([]byte) error { return nil }

func (s *CodecBytesJR) UnmarshalJSON(b []byte) error {
	type plain CodecBytesJR
	return json.Unmarshal(b, (*plain)(s))
}
func (*CodecBytesJR) UnmarshalText([]byte) error { return nil }

// TestByteTextUnmarshalerByDirection pins the read-only text unmarshaler rule
// for byte types: in a response body of Register a [N]byte is the array and a
// []byte the base64 string encoding/json writes, a request body read through
// UnmarshalJSON is what that reads, while a request body read through
// UnmarshalText alone, and a body registered through humav2.Register
// directly, keep huma's string.
func TestByteTextUnmarshalerByDirection(t *testing.T) {
	const bytesNull = `{"contentEncoding":"base64","type":["string","null"]}`
	for _, c := range []struct {
		name         string
		get          func(*testing.T) (string, string)
		schema, wire string
	}{
		{"[4]byte", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecHashU{1, 2, 3, 4}) }, byteArray4, `[1,2,3,4]`},
		{"[]byte", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecBytesU{1, 2}) }, bytesNull, `"AQI="`},
		{"nil []byte", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", CodecBytesU(nil)) }, bytesNull, `null`},
		{"slice of [4]byte", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", []CodecHashU{{1, 2, 3, 4}}) },
			`{"items":` + byteArray4 + `,"type":["array","null"]}`, `[[1,2,3,4]]`},
		{"map of []byte", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]CodecBytesU{"k": {1, 2}})
		},
			`{"additionalProperties":` + bytesNull + `,"type":["object","null"]}`, `{"k":"AQI="}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if schema, wire := c.get(t); schema != c.schema || wire != c.wire {
				t.Errorf("schema %s writing %s, want %s writing %s", schema, wire, c.schema, c.wire)
			}
		})
	}

	if s, _ := postCodecContainer[CodecHashU](t, "/hu", `"x"`); s != byteString {
		t.Errorf("CodecHashU request = %s, want %s", s, byteString)
	}
	if s, _ := postCodecContainer[CodecBytesU](t, "/bu", `"x"`); s != `{"type":["string","null"]}` {
		t.Errorf(`CodecBytesU request = %s, want {"type":["string","null"]}`, s)
	}
	if s, got := postCodecContainer[CodecHashJR](t, "/hj", `[1,2,3,4]`); s != byteArray4 || got != (CodecHashJR{1, 2, 3, 4}) {
		t.Errorf("CodecHashJR request = %s reading %v, want %s reading [1 2 3 4]", s, got, byteArray4)
	}
	if s, got := postCodecContainer[CodecBytesJR](t, "/bj", `"AQI="`); s != byteRequest || !reflect.DeepEqual(got, CodecBytesJR{1, 2}) {
		t.Errorf("CodecBytesJR request = %s reading %v, want %s reading [1 2]", s, got, byteRequest)
	}

	_, h := codecContainerAPI(t)
	humav2.Register(h, humav2.Operation{OperationID: "get-d", Method: http.MethodGet, Path: "/d"},
		func(context.Context, *struct{}) (*struct{ Body CodecHashU }, error) {
			return &struct{ Body CodecHashU }{}, nil
		})
	if s := docSchema(t, h, "paths", "/d", "get", "responses", "200", "content", "application/json", "schema"); s != byteString {
		t.Errorf("CodecHashU response through humav2.Register = %s, want huma's %s", s, byteString)
	}
}

// CodecJSONReadInt8 reads through UnmarshalJSON and has no write method.
type CodecJSONReadInt8 int8

func (i *CodecJSONReadInt8) UnmarshalJSON(b []byte) error {
	type plain CodecJSONReadInt8
	return json.Unmarshal(b, (*plain)(i))
}

// TestReadOnlyCodecSides pins two edges of the read-only rule: in a response
// body of Register an int8 read only through UnmarshalJSON is the reflector's
// int8 range, where huma writes int32, and a body registered through
// humav2.Register directly is met as a response body is, so a slice with a
// pointer-receiver MarshalText and UnmarshalText, whose writer is not called
// there, is its kind even as a request body, which encoding/json reads only
// from a string.
func TestReadOnlyCodecSides(t *testing.T) {
	if schema, wire := getCodecContainer(t, "/r", CodecJSONReadInt8(3)); schema != int8Rule || wire != `3` {
		t.Errorf("CodecJSONReadInt8 response = %s writing %s, want %s writing 3", schema, wire, int8Rule)
	}
	_, h := codecContainerAPI(t)
	want := `{"items":` + int64Rule + `,"type":["array","null"]}`
	if s := putBody[CodecListPT](t, h, "/p"); s != want {
		t.Errorf("CodecListPT request through humav2.Register = %s, want %s", s, want)
	}
}

// RegressionItem is a plain struct element.
type RegressionItem struct {
	N int `json:"n"`
}

// TestCommonBodiesUnchanged pins that common bodies keep registering with
// schemas that validate their wire as responses and accept valid requests.
func TestCommonBodiesUnchanged(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	pe := CodecPE(2)
	for _, c := range []struct {
		name         string
		get          func(*testing.T) (string, string)
		schema, wire string
	}{
		{"[]T", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", []RegressionItem{{1}}) },
			`{"items":{"$ref":"#/components/schemas/RegressionItem"},"type":["array","null"]}`, `[{"n":1}]`},
		{"map[string]time.Time", func(t *testing.T) (string, string) { return getCodecContainer(t, "/r", map[string]time.Time{"k": at}) },
			`{"additionalProperties":{"format":"date-time","type":"string"},"type":["object","null"]}`, `{"k":"2026-01-02T03:04:05Z"}`},
		{"[]json.RawMessage", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", []json.RawMessage{json.RawMessage(`{"a":1}`), nil})
		}, `{"items":{},"type":["array","null"]}`, `[{"a":1},null]`},
		{"map[string]*PE", func(t *testing.T) (string, string) {
			return getCodecContainer(t, "/r", map[string]*CodecPE{"k": &pe, "n": nil})
		}, `{"additionalProperties":{"type":["string","null"]},"type":["object","null"]}`, `{"k":"ee","n":null}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if schema, wire := c.get(t); schema != c.schema || wire != c.wire {
				t.Errorf("schema %s writing %s, want %s writing %s", schema, wire, c.schema, c.wire)
			}
		})
	}
	if _, got := postCodecContainer[[]RegressionItem](t, "/t", `[{"n":1}]`); !reflect.DeepEqual(got, []RegressionItem{{1}}) {
		t.Errorf("[]RegressionItem request read %v, want [{1}]", got)
	}
	if _, got := postCodecContainer[map[string]time.Time](t, "/tt", `{"k":"2026-01-02T03:04:05Z"}`); !got["k"].Equal(at) {
		t.Errorf("map[string]time.Time request read %v, want k: %v", got, at)
	}
	if _, got := postCodecContainer[[]json.RawMessage](t, "/raw", `[{"a":1},2]`); len(got) != 2 || string(got[1]) != `2` {
		t.Errorf("[]json.RawMessage request read %s, want two values", got)
	}
	if _, got := postCodecContainer[map[string]*CodecPE](t, "/pe", `{"k":"eee"}`); got["k"] == nil || *got["k"] != 3 {
		t.Errorf("map[string]*CodecPE request read %v, want k: 3", got)
	}
}
