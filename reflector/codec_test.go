package reflector_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/reflector"
)

type CodecList []string

func (c CodecList) MarshalJSON() ([]byte, error) { return json.Marshal([]string(c)) }

type CodecM []string

func (CodecM) MarshalJSON() ([]byte, error) { return []byte(`"m"`), nil }

type CodecSym []string

func (c CodecSym) MarshalJSON() ([]byte, error) { return json.Marshal([]string(c)) }
func (c *CodecSym) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, (*[]string)(c))
}

type codecLow []string

func (codecLow) MarshalJSON() ([]byte, error) { return []byte(`"u"`), nil }

type CodecOneOrMany []string

func (c *CodecOneOrMany) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*c = CodecOneOrMany{one}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(c))
}

type CodecMoney int64

func (CodecMoney) MarshalJSON() ([]byte, error) { return []byte(`"1.00"`), nil }

type codLeaf struct {
	X int `json:"x"`
}

type CodecLeaves []codLeaf

func (c CodecLeaves) MarshalJSON() ([]byte, error) { return json.Marshal([]codLeaf(c)) }

type CodecKind string

type codEAL struct{ CodecList }
type codEMJ struct {
	CodecM
	A int `json:"a"`
}
type codSym struct{ CodecSym }
type codUEmb struct{ codecLow }
type codOM struct{ CodecOneOrMany }
type codPA struct{ *CodecList }
type codInner struct{ CodecList }
type codNest struct {
	codInner
	B int `json:"b"`
}
type codMoney struct {
	CodecMoney
	Note string `json:"note"`
}
type codIface struct{ json.Marshaler }
type codLeafs struct{ CodecLeaves }
type codSelf struct {
	*codSelf
	CodecList
}
type codHolder struct {
	E    codEAL              `json:"e"`
	P    *codEAL             `json:"p"`
	Anon struct{ CodecList } `json:"anon"`
}

type codRaw struct{ json.RawMessage }

// Guards: a codec declared next to codec-less embeds, and a declared schema,
// are reflected from the fields or the declaration.
type codOwn struct {
	CodecKind
	A int `json:"a"`
}

func (codOwn) MarshalJSON() ([]byte, error) { return []byte(`"own"`), nil }

type codAlias struct {
	CodecKind
	A int `json:"a"`
}

func (c *codAlias) UnmarshalJSON(b []byte) error {
	type plain codAlias
	return json.Unmarshal(b, (*plain)(c))
}

type codOwnS struct {
	codLeaf
	A int `json:"a"`
}

func (codOwnS) MarshalJSON() ([]byte, error) { return []byte(`"own"`), nil }

type codFixed struct{ CodecSym }

func (codFixed) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"array","items":{"type":"string"}}`), nil
}

// A struct whose JSON codec comes from an embedded non-struct type is described
// as any value: its codec reads or writes bytes its fields do not describe.
func TestEmbeddedCodecStructIsOpaque(t *testing.T) {
	for _, v := range []any{codEAL{}, codEMJ{}, codSym{}, codUEmb{}, codOM{}, codPA{}, codNest{}, codMoney{}, codIface{}, codLeafs{}, codSelf{codSelf: &codSelf{}}, codRaw{}} {
		typ := reflect.TypeOf(v)
		t.Run(typ.Name(), func(t *testing.T) {
			out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{typ}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := componentJSON(t, out, typ.Name()); got != `{}` {
				t.Errorf("got %s, want {}", got)
			}
		})
	}

	if _, ok := reflectComp(t, codLeafs{})["codLeaf"]; ok {
		t.Error("codLeaf is emitted, but only the opaque codLeafs reaches it")
	}

	out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{reflect.TypeFor[codHolder]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	checkCompProps(t, out, "codHolder", []compPropWant{
		{"e", `{"$ref":"#/components/schemas/codEAL"}`, true},
		{"p", `{"anyOf":[{"$ref":"#/components/schemas/codEAL"},{"type":"null","enum":[null]}]}`, true},
		{"anon", `{}`, true},
	})

	closed, err := (&reflector.Reflector{CloseObjects: true}).ReflectComponents([]reflect.Type{reflect.TypeFor[codHolder]()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := componentJSON(t, closed, "codEAL"); got != `{}` {
		t.Errorf("codEAL under CloseObjects: got %s, want {}", got)
	}
	if got := reflector.Reflect[codEAL]().Map(); len(got) != 0 {
		t.Errorf("Reflect[codEAL] = %v, want an empty schema", got)
	}

	// codOwn and codOwnS write their own JSON; acknowledged, they show the
	// schema of their fields.
	acks := map[reflect.Type]bool{reflect.TypeFor[codOwn](): true, reflect.TypeFor[codOwnS](): true}
	for _, g := range []struct {
		typ  reflect.Type
		want string
	}{
		{reflect.TypeFor[codOwn](), `{"type":"object","properties":{"CodecKind":{"type":"string"},"a":{"type":"integer","format":"int64"}},"required":["CodecKind","a"]}`},
		{reflect.TypeFor[codAlias](), `{"type":"object","properties":{"CodecKind":{"type":"string"},"a":{"type":"integer","format":"int64"}},"required":["CodecKind","a"]}`},
		{reflect.TypeFor[codOwnS](), `{"type":"object","properties":{"x":{"type":"integer","format":"int64"},"a":{"type":"integer","format":"int64"}},"required":["x","a"]}`},
		{reflect.TypeFor[codFixed](), `{"type":"array","items":{"type":"string"}}`},
	} {
		out, err := (&reflector.Reflector{Marshalers: acks}).ReflectComponents([]reflect.Type{g.typ}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := componentJSON(t, out, g.typ.Name()); got != g.want {
			t.Errorf("%s:\n got  %s\n want %s", g.typ.Name(), got, g.want)
		}
	}
	for _, typ := range []reflect.Type{reflect.TypeFor[codOwn](), reflect.TypeFor[codOwnS]()} {
		_, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{typ}, nil)
		if err == nil || !strings.Contains(err.Error(), "reflector_test."+typ.Name()+" (json.Marshaler)") {
			t.Errorf("marshaler check on %s: err = %v", typ.Name(), err)
		}
	}
}
