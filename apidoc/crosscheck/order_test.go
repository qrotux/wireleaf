package crosscheck_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/qrotux/wireleaf/internal/corpus"
)

type (
	roAddr  struct{ S string }
	roOwner struct {
		A roAddr `json:"a"`
	}

	roOneS struct{}
	roOne1 struct {
		V *roOneS `json:"v"`
	}
	roOne2 struct {
		V **roOneS `json:"v"`
	}

	roRawS struct{ A int }
	roRaw1 struct {
		V []*roRawS `json:"v"`
	}
	roRaw2 struct {
		V []**roRawS `json:"v"`
	}

	roPort  uint16
	roPort1 struct {
		P *roPort `json:"p"`
	}
	roPort2 struct {
		V roPort `json:"v"`
	}
	roPortHold struct {
		P *roPort `json:"p"`
		I roPort2 `json:"i"`
	}

	roNullRaw     string
	roNullRawP    string
	roNullList    []string
	roNullEnum    string
	roNullOnly    string
	roNullRawProp struct {
		V roNullRaw `json:"v"`
	}
	roNullRawElem struct {
		V []roNullRaw `json:"v"`
	}
	roNullRawPProp struct {
		V roNullRawP `json:"v"`
	}
	roNullRawPElem struct {
		V []roNullRawP `json:"v"`
	}
	roNullListProp struct {
		V roNullList `json:"v"`
	}
	roNullListElem struct {
		V []roNullList `json:"v"`
	}
	roNullEnumProp struct {
		V roNullEnum `json:"v"`
	}
	roNullEnumElem struct {
		V []roNullEnum `json:"v"`
	}
	roNullOnlyProp struct {
		V roNullOnly `json:"v"`
	}
	roNullOnlyElem struct {
		V []roNullOnly `json:"v"`
	}
)

func (roAddr) JSONSchemaBytes() ([]byte, error) { return []byte(`{"type":"string"}`), nil }

func (roOneS) JSONSchemaOneOf() []any { return []any{"", 1} }

func (roRawS) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"string","format":"xs"}`), nil
}

func (roNullRaw) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["null","string"],"enum":["a","b"]}`), nil
}

func (*roNullRawP) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["null","string"],"enum":["a","b"]}`), nil
}

func (roNullList) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["array","null"],"items":{"type":"string"},"minItems":1}`), nil
}

func (roNullEnum) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":["string","null"],"enum":["a",null]}`), nil
}

func (roNullOnly) JSONSchemaBytes() ([]byte, error) {
	return []byte(`{"type":"null","enum":[null]}`), nil
}

type orderPair struct {
	name       string // "<A>\t<B>", the key in order-unequal.txt
	a, b       reflect.Type
	marshalers []reflect.Type
}

func orderPairs(t *testing.T) []orderPair {
	t.Helper()
	pair := func(a, b reflect.Type) orderPair {
		return orderPair{a.Name() + "\t" + b.Name(), a, b, nil}
	}
	wrap, ok := corpus.Find("Wrap")
	if !ok || len(wrap.Roots) != 2 {
		t.Fatal("the Wrap corpus case has no two roots")
	}
	wrapPair := pair(wrap.Roots[0], wrap.Roots[1])
	wrapPair.marshalers = wrap.Marshalers
	rd, ok := corpus.Find("RefDescRoot")
	if !ok || len(rd.Roots) != 2 {
		t.Fatal("the RefDescRoot corpus case has no two roots")
	}
	return []orderPair{
		pair(reflect.TypeFor[roOne1](), reflect.TypeFor[roOne2]()),
		pair(reflect.TypeFor[roRaw1](), reflect.TypeFor[roRaw2]()),
		pair(reflect.TypeFor[roOwner](), reflect.TypeFor[roAddr]()),
		pair(reflect.TypeFor[roPort1](), reflect.TypeFor[roPort2]()),
		pair(reflect.TypeFor[roPortHold](), reflect.TypeFor[roPort2]()),
		pair(reflect.TypeFor[roNullRawProp](), reflect.TypeFor[roNullRawElem]()),
		pair(reflect.TypeFor[roNullRawPProp](), reflect.TypeFor[roNullRawPElem]()),
		pair(reflect.TypeFor[roNullListProp](), reflect.TypeFor[roNullListElem]()),
		pair(reflect.TypeFor[roNullEnumProp](), reflect.TypeFor[roNullEnumElem]()),
		pair(reflect.TypeFor[roNullOnlyProp](), reflect.TypeFor[roNullOnlyElem]()),
		wrapPair,
		pair(rd.Roots[0], rd.Roots[1]),
	}
}

const orderUnequalPath = "testdata/order-unequal.txt"

// readOrderUnequal parses the pairs whose two orders differ; it rejects an
// unsorted, repeated or malformed line, so the list stays exact.
func readOrderUnequal(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(orderUnequalPath)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	var prev string
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimSuffix(line, "\n")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if a, b, ok := strings.Cut(line, "\t"); !ok || a == "" || b == "" || strings.Contains(b, "\t") {
			t.Fatalf("%s: %q: want <A>\\t<B>", orderUnequalPath, line)
		}
		if line <= prev {
			t.Fatalf("%s: %q is out of order or repeated", orderUnequalPath, line)
		}
		prev = line
		out[line] = true
	}
	return out
}

// TestReachOrderPairs pins that reflecting [A, B] and [B, A] gives the same
// bytes, except for the listed pairs, which must still differ.
func TestReachOrderPairs(t *testing.T) {
	listed := readOrderUnequal(t)
	seen := map[string]bool{}
	for _, p := range orderPairs(t) {
		seen[p.name] = true
		t.Run(strings.ReplaceAll(p.name, "\t", "_"), func(t *testing.T) {
			ab := reflectLine(t, []reflect.Type{p.a, p.b}, p.marshalers)
			ba := reflectLine(t, []reflect.Type{p.b, p.a}, p.marshalers)
			if ab == "error" || ba == "error" {
				t.Fatalf("a pair must reflect in both orders: [A, B] %s, [B, A] %s", ab, ba)
			}
			switch equal := ab == ba; {
			case equal && listed[p.name]:
				t.Errorf("listed as order-dependent but both orders agree:\n%s", ab)
			case !equal && !listed[p.name]:
				t.Errorf("reach order changes the result:\n [A, B] %s\n [B, A] %s", ab, ba)
			}
		})
	}
	for name := range listed {
		if !seen[name] {
			t.Errorf("%s lists %q, which is not a tested pair", orderUnequalPath, name)
		}
	}
}
