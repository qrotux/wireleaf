package huma

import (
	"encoding/json"
	"runtime/debug"
	"testing"
	"time"
)

// ArmU1 and ArmU2 name each other in their oneOf templates beside a shared
// struct arm; ArmHold reaches them as a pointer element and a map value.
type (
	ArmU1  struct{}
	ArmU2  struct{}
	ArmCat struct {
		X int `json:"x"`
	}
	ArmHold struct {
		A []*ArmU1         `json:"a"`
		B map[string]ArmU2 `json:"b"`
	}
	ArmHoldRev struct {
		B map[string]ArmU2 `json:"b"`
		A []*ArmU1         `json:"a"`
	}
)

func (ArmU1) JSONSchemaOneOf() []any { return []any{ArmU2{}, ArmCat{}} }
func (ArmU2) JSONSchemaOneOf() []any { return []any{ArmU1{}, ArmCat{}} }

// TestRegisterTemplateCycleBody pins that a response body reaching a cycle of
// oneOf templates from two kinds of reach registers, each arm a $ref to the
// other's component. It runs in a child process, which a stack overflow fails.
func TestRegisterTemplateCycleBody(t *testing.T) {
	if !inChild(t, 60*time.Second) {
		return
	}
	debug.SetMaxStack(64 << 20)
	const ref = `{"$ref":"#/components/schemas/`
	held := func(order string) string {
		props := map[string]string{
			"a": `"a":{"items":{"anyOf":[` + ref + `ArmU1"},{"enum":[null],"type":"null"}]},"type":["array","null"]}`,
			"b": `"b":{"additionalProperties":` + ref + `ArmU2"},"type":["object","null"]}`,
		}
		return `{"properties":{` + props["a"] + `,` + props["b"] + `},"required":[` + order + `],"type":"object"}`
	}
	for name, c := range map[string]struct {
		register func(*API)
		hold     string
	}{
		"ArmHold":    {registerOutput[bodyOut[ArmHold]], held(`"a","b"`)},
		"ArmHoldRev": {registerOutput[bodyOut[ArmHoldRev]], held(`"b","a"`)},
	} {
		t.Run(name, func(t *testing.T) {
			a, h := paramTagAPI(t)
			c.register(a)
			for comp, want := range map[string]string{
				"ArmU1":  `{"oneOf":[` + ref + `ArmU2"},` + ref + `ArmCat"}]}`,
				"ArmU2":  `{"oneOf":[` + ref + `ArmU1"},` + ref + `ArmCat"}]}`,
				"ArmCat": `{"properties":{"x":{"format":"int64","type":"integer"}},"required":["x"],"type":"object"}`,
				name:     c.hold,
			} {
				if got := servedComponent(t, h, comp); got != want {
					t.Errorf("%s:\n got  %s\n want %s", comp, got, want)
				}
			}
			var node any = servedDoc(t, h)
			for _, k := range []string{"paths", "/b", "get", "responses", "200", "content", "application/json", "schema"} {
				m, ok := node.(map[string]any)
				if !ok {
					t.Fatalf("no object at %q", k)
				}
				node = m[k]
			}
			if raw, _ := json.Marshal(node); string(raw) != ref+name+`"}` {
				t.Errorf("response body = %s, want %s", raw, ref+name+`"}`)
			}
		})
	}
}
