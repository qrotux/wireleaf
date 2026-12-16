package crosscheck_test

import (
	"encoding/json"
	"testing"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/apidoc/crosscheck"
	"github.com/qrotux/wireleaf/graph"
	"github.com/qrotux/wireleaf/include"
	"github.com/qrotux/wireleaf/reflector"
)

type noteRow struct{ ID string }

type NoteWire struct {
	ID     string       `json:"id"`
	Due    **int        `json:"due,omitempty"`
	Author **AuthorWire `json:"author,omitzero"`
	Tags   *[]string    `json:"tags,omitempty"`
}

// TestGraphOmittedDoublePointerOptionalAndNullable pins the document a graph
// node emits for an omitempty or omitzero **T or pointer-to-slice field
// against an independent validator: the field may be absent and may be null.
func TestGraphOmittedDoublePointerOptionalAndNullable(t *testing.T) {
	b := graph.NewBuilder()
	graph.Node[noteRow, NoteWire](b, "Note").
		Wire(func(r noteRow, _ *include.Ctx) NoteWire { return NoteWire{ID: r.ID} }).
		PrimaryKey(func(r noteRow) string { return r.ID })
	g, err := b.Compile()
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	frags, err := apidoc.EmitComponents(&reflector.Reflector{}, g.Reachable(g.Resource("Note")))
	if err != nil {
		t.Fatalf("EmitComponents: %v", err)
	}
	b2, err := frags["Note"].IR().MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"object","properties":{"id":{"type":"string"},"due":{"type":["integer","null"],"format":"int64"},"author":{"anyOf":[{"type":"object","properties":{"id":{"type":"string"},"name":{"type":"string"}},"required":["id","name"]},{"type":"null","enum":[null]}]},"tags":{"type":["array","null"],"items":{"type":"string"}}},"required":["id"]}`
	if string(b2) != want {
		t.Fatalf("Note:\n got  %s\n want %s", b2, want)
	}

	v, err := crosscheck.Compile(frags, "Note")
	if err != nil {
		t.Fatalf("crosscheck.Compile: %v", err)
	}
	due, author, tags := 3, &AuthorWire{ID: "a", Name: "x"}, []string{"t"}
	pDue := &due
	for _, w := range []NoteWire{
		{ID: "n"},
		{ID: "n", Due: new(*int), Author: new(*AuthorWire), Tags: new([]string)},
		{ID: "n", Due: &pDue, Author: &author, Tags: &tags},
	} {
		sample, err := json.Marshal(w)
		if err != nil {
			t.Fatal(err)
		}
		if err := v.Validate(sample); err != nil {
			t.Errorf("Validate(%s): %v", sample, err)
		}
	}
}
