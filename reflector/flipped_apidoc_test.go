package reflector_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/internal/corpus"
	"github.com/qrotux/wireleaf/reflector"
)

type flipNumEvent struct {
	Type   json.Number  `json:"type"`
	Item   *UnionItem   `json:"item,omitempty"`
	Stream *UnionStream `json:"stream,omitempty"`
}

type flipBytesHolder struct {
	V []corpus.MyByte `json:"v"`
}

// A json.Number is written as a number and a []MyByte as a base64 string,
// so the apidoc operations that need the Go kind's schema refuse them.
func TestFlippedNodeApidocOps(t *testing.T) {
	_, err := apidoc.FieldUnionOf[flipNumEvent]("type", apidoc.Arm("item", "item"), apidoc.Arm("stream", "stream")).
		Schema(&reflector.Reflector{}, apidoc.NewComponents())
	const wantUnion = `apidoc: FieldUnion[flipNumEvent]: discriminator "type" is not a string property (got scalar number)`
	if err == nil || err.Error() != wantUnion {
		t.Errorf("FieldUnion.Schema:\n got  %v\n want %s", err, wantUnion)
	}

	const wantSet = `apidoc: Set("properties.v.items.maximum"): node has no items schema`
	var got string
	func() {
		defer func() { got = fmt.Sprint(recover()) }()
		reflector.Reflect[flipBytesHolder]().Set("properties.v.items.maximum", 9)
	}()
	if got != wantSet {
		t.Errorf("Set:\n got  %s\n want %s", got, wantSet)
	}
}
