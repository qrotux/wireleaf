package reflector_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/reflector"
)

type EmbStrs []string
type EmbPtrs []*string
type EmbDict map[string]int
type EmbArr [2]int
type embStrs []string
type embDict map[string]int
type EmbKind string

type embES struct{ EmbStrs }
type embEP struct{ EmbPtrs }
type embEM struct{ EmbDict }
type embESu struct{ embStrs }
type embEMu struct{ embDict }
type embESp struct{ *EmbStrs }
type embEMp struct{ *EmbDict }
type embESup struct{ *embStrs }
type embESt struct {
	EmbStrs `json:"tags"`
}
type embESo struct {
	EmbStrs `json:"tags,omitempty"`
}
type embESx struct {
	EmbStrs
	A int `json:"a"`
}
type embEMx struct {
	EmbDict
	A int `json:"a"`
}
type embESdash struct {
	EmbStrs `json:"-"`
	A       int `json:"a"`
}
type embInner struct{ EmbStrs }
type embNested struct {
	embInner
	B int `json:"b"`
}
type embEA struct{ EmbArr }
type embESu2 struct {
	embStrs `json:"tags"`
}
type embCursor struct {
	N int `json:"n"`
}
type embSib struct {
	EmbStrs
	Next *embCursor `json:"next"`
}
type embECol struct {
	EmbStrs
	Other int `json:"EmbStrs"`
}
type embHolder struct {
	W  embES   `json:"w"`
	WL []embES `json:"wl"`
}
type embECS struct {
	EmbStrs `component:"K"`
}
type embEK struct {
	EmbKind `component:"K"`
}

const (
	refEmbStrs = `{"$ref":"#/components/schemas/EmbStrs"}`
	defEmbStrs = `{"type":"array","items":{"type":"string"}}`
	// nullEmbStrs is an embedded EmbStrs without an omit option: a nil one is written as null.
	nullEmbStrs = `{"anyOf":[` + refEmbStrs + `,{"type":"null","enum":[null]}]}`
)

// Every key encoding/json writes must be a declared property, and every
// required property must be written: the document describes the wire.
func checkWireAgrees(t *testing.T, top *apidoc.IRNode, v any) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("wire %s is not an object: %v", raw, err)
	}
	declared := map[string]bool{}
	for _, p := range top.Props {
		declared[p.Name] = true
		if _, ok := body[p.Name]; p.Required && !ok {
			t.Errorf("required %q missing from the wire %s", p.Name, raw)
		}
	}
	for k := range body {
		if !declared[k] {
			t.Errorf("wire key %q is not declared (%s)", k, raw)
		}
	}
}

func TestEmbeddedSliceOrMapIsAProperty(t *testing.T) {
	strs := EmbStrs{"a"}
	dict := EmbDict{"k": 1}
	low := embStrs{"a"}
	s := "x"
	for _, c := range []struct {
		name  string
		value any
		want  string
		aux   map[string]string
	}{
		{"embES", embES{strs}, `{"type":"object","properties":{"EmbStrs":` + nullEmbStrs + `},"required":["EmbStrs"]}`, map[string]string{"EmbStrs": defEmbStrs}},
		{"embEP", embEP{EmbPtrs{&s, nil}}, `{"type":"object","properties":{"EmbPtrs":{"anyOf":[{"$ref":"#/components/schemas/EmbPtrs"},{"type":"null","enum":[null]}]}},"required":["EmbPtrs"]}`, map[string]string{"EmbPtrs": `{"type":"array","items":{"type":["string","null"]}}`}},
		{"embEM", embEM{dict}, `{"type":"object","properties":{"EmbDict":{"anyOf":[{"$ref":"#/components/schemas/EmbDict"},{"type":"null","enum":[null]}]}},"required":["EmbDict"]}`, map[string]string{"EmbDict": `{"type":"object","additionalProperties":{"type":"integer","format":"int64"}}`}},
		{"embESu", embESu{low}, `{"type":"object"}`, nil},
		{"embEMu", embEMu{embDict{"k": 1}}, `{"type":"object"}`, nil},
		{"embESp", embESp{&strs}, `{"type":"object","properties":{"EmbStrs":{"anyOf":[` + refEmbStrs + `,{"type":"null","enum":[null]}]}},"required":["EmbStrs"]}`, map[string]string{"EmbStrs": defEmbStrs}},
		{"embEMp", embEMp{&dict}, `{"type":"object","properties":{"EmbDict":{"anyOf":[{"$ref":"#/components/schemas/EmbDict"},{"type":"null","enum":[null]}]}},"required":["EmbDict"]}`, nil},
		{"embESup", embESup{&low}, `{"type":"object"}`, nil},
		{"embESt", embESt{strs}, `{"type":"object","properties":{"tags":` + nullEmbStrs + `},"required":["tags"]}`, nil},
		{"embESo", embESo{strs}, `{"type":"object","properties":{"tags":` + refEmbStrs + `}}`, nil},
		{"embESx", embESx{strs, 1}, `{"type":"object","properties":{"EmbStrs":` + nullEmbStrs + `,"a":{"type":"integer","format":"int64"}},"required":["EmbStrs","a"]}`, nil},
		{"embEMx", embEMx{dict, 1}, `{"type":"object","properties":{"EmbDict":{"anyOf":[{"$ref":"#/components/schemas/EmbDict"},{"type":"null","enum":[null]}]},"a":{"type":"integer","format":"int64"}},"required":["EmbDict","a"]}`, nil},
		{"embESdash", embESdash{strs, 1}, `{"type":"object","properties":{"a":{"type":"integer","format":"int64"}},"required":["a"]}`, nil},
		{"embNested", embNested{embInner{strs}, 1}, `{"type":"object","properties":{"EmbStrs":` + nullEmbStrs + `,"b":{"type":"integer","format":"int64"}},"required":["EmbStrs","b"]}`, nil},
		{"embEA", embEA{EmbArr{1, 2}}, `{"type":"object","properties":{"EmbArr":{"$ref":"#/components/schemas/EmbArr"}},"required":["EmbArr"]}`, map[string]string{"EmbArr": `{"type":"array","minItems":2,"maxItems":2,"items":{"type":"integer","format":"int64"}}`}},
		{"embESu2", embESu2{low}, `{"type":"object"}`, nil},
		{"embSib", embSib{strs, &embCursor{1}}, `{"type":"object","properties":{"EmbStrs":` + nullEmbStrs + `,"next":{"anyOf":[{"$ref":"#/components/schemas/embCursor"},{"type":"null","enum":[null]}]}},"required":["EmbStrs","next"]}`, map[string]string{"embCursor": `{"type":"object","properties":{"n":{"type":"integer","format":"int64"}},"required":["n"]}`}},
		{"embHolder", embHolder{embES{strs}, []embES{{strs}}}, `{"type":"object","properties":{"w":{"$ref":"#/components/schemas/embES"},"wl":{"type":["array","null"],"items":{"$ref":"#/components/schemas/embES"}}},"required":["w","wl"]}`, map[string]string{"embES": `{"type":"object","properties":{"EmbStrs":` + nullEmbStrs + `},"required":["EmbStrs"]}`}},
		{"embECol", embECol{strs, 1}, `{"type":"object","properties":{"EmbStrs":{"type":"integer","format":"int64"}},"required":["EmbStrs"]}`, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := reflectComp(t, c.value)
			if got := componentJSON(t, out, c.name); got != c.want {
				t.Errorf("%s:\n got  %s\n want %s", c.name, got, c.want)
			}
			for name, want := range c.aux {
				if got := componentJSON(t, out, name); got != want {
					t.Errorf("%s:\n got  %s\n want %s", name, got, want)
				}
			}
			checkWireAgrees(t, out[c.name], c.value)
		})
	}
}

func TestEmbeddedSliceOrMapWithReflectorOptions(t *testing.T) {
	closed, err := (&reflector.Reflector{CloseObjects: true}).ReflectComponents([]reflect.Type{reflect.TypeFor[embESu]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := componentJSON(t, closed, "embESu"), `{"type":"object","additionalProperties":false}`; got != want {
		t.Errorf("embESu closed:\n got  %s\n want %s", got, want)
	}

	_, err = (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[embECS]()}, nil)
	if err == nil || !strings.Contains(err.Error(), `component tag on a value that reflects to component "EmbStrs"`) {
		t.Errorf("component tag on an embedded named slice: err = %v", err)
	}

	checkCompProps(t, reflectComp(t, embEK{}), "embEK", []compPropWant{
		{"EmbKind", `{"$ref":"#/components/schemas/K"}`, true},
	})
}
