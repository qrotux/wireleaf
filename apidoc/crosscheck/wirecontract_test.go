package crosscheck_test

import (
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/apidoc/crosscheck"
	"github.com/qrotux/wireleaf/reflector"
)

type WireItem struct {
	ID    string `json:"id"`
	State string `json:"state" component:"MessageState"`
}
type WireStream struct {
	ID string `json:"id"`
}
type WireComment struct {
	Body string `json:"body"`
}
type WireEvent struct {
	Type    string       `json:"type"`
	Rev     int64        `json:"rev,omitempty"`
	Item    *WireItem    `json:"item,omitempty"`
	Stream  *WireStream  `json:"stream,omitempty"`
	Comment *WireComment `json:"comment,omitempty"`
}

func wireEventValidator(t *testing.T) *crosscheck.Validator {
	t.Helper()
	c := apidoc.NewComponents()
	c.Add("MessageState", apidoc.StringEnum("queued", "sent"))
	s, err := apidoc.FieldUnionOf[WireEvent]("type",
		apidoc.Arm("item", "item"),
		apidoc.Arm("stream", "stream"),
		apidoc.Arm("artifact_comment", "comment"),
	).Schema(&reflector.Reflector{}, c)
	if err != nil {
		t.Fatalf("FieldUnion.Schema: %v", err)
	}
	c.Add("WireEvent", s)
	if err := c.Verify(); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	m := map[string]apidoc.Schema{}
	for _, name := range []string{"MessageState", "WireEvent", "WireItem", "WireStream", "WireComment"} {
		got, ok := c.Get(name)
		if !ok {
			t.Fatalf("component %q missing", name)
		}
		m[name] = got
	}
	v, err := crosscheck.Compile(m, "WireEvent")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return v
}

func TestWireContractSamples(t *testing.T) {
	v := wireEventValidator(t)
	tests := []struct {
		name   string
		sample string
		ok     bool
	}{
		{"item arm", `{"type":"item","rev":3,"item":{"id":"i1","state":"queued"}}`, true},
		{"discriminator value differs from field name", `{"type":"artifact_comment","comment":{"body":"x"}}`, true},
		{"unknown discriminator", `{"type":"bogus","item":{"id":"i1","state":"queued"}}`, false},
		{"arm field missing", `{"type":"item","rev":3}`, false},
		{"state outside the enum component", `{"type":"item","item":{"id":"i1","state":"lost"}}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := v.Validate([]byte(tt.sample))
			if tt.ok && err != nil {
				t.Fatalf("Validate(%s) = %v, want nil", tt.sample, err)
			}
			if !tt.ok && err == nil {
				t.Fatalf("Validate(%s) = nil, want an error", tt.sample)
			}
		})
	}
}
