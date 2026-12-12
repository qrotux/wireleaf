package huma

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"testing"

	humav2 "github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/apidoc/crosscheck"
	"github.com/qrotux/wireleaf/graph"
	"github.com/qrotux/wireleaf/include"
)

type edgeBookRow struct{ ID, Title, AuthorID string }

type edgeAuthorRow struct{ ID, Name string }

// EdgeBookWire and EdgeAuthorWire are exported so the reflector names their components.
type EdgeBookWire struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	AuthorID string `json:"authorId"`
}

type EdgeAuthorWire struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type EdgeBookEnvelope struct {
	Data Node[EdgeBookWire] `json:"data"`
}

type EdgeAuthorEnvelope struct {
	Data Node[EdgeAuthorWire] `json:"data"`
}

type edgeBookOutput struct{ Body EdgeBookEnvelope }

type edgeAuthorOutput struct{ Body EdgeAuthorEnvelope }

type edgeGetInput struct {
	ID      string `path:"id"`
	Include string `query:"include"`
}

var (
	edgeBooks = map[string]edgeBookRow{
		"b1": {ID: "b1", Title: "The Hobbit", AuthorID: "a1"},
		"b2": {ID: "b2", Title: "The Silmarillion", AuthorID: "a1"},
	}
	edgeAuthors = map[string]edgeAuthorRow{"a1": {ID: "a1", Name: "Tolkien"}}
)

// edgeGraph compiles Book -> Author (to-one) and Author -> Book (reverse, top 10) over the in-memory rows above.
func edgeGraph(t *testing.T) *graph.Graph {
	t.Helper()
	b := graph.NewBuilder()
	book := graph.Add(b, graph.Spec[edgeBookRow, EdgeBookWire]{
		Name: "Book",
		Slug: "book",
		Wire: func(r edgeBookRow, _ *include.Ctx) EdgeBookWire {
			return EdgeBookWire{ID: r.ID, Title: r.Title, AuthorID: r.AuthorID}
		},
		PrimaryKey: func(r edgeBookRow) string { return r.ID },
		Edges: []graph.EdgeSpec[edgeBookRow]{
			{Key: "author", Kind: graph.ToOne[EdgeAuthorWire](), ForeignKey: func(r edgeBookRow) string { return r.AuthorID }, Inverse: "books", Includable: true},
		},
		FetchIDs: func(_ *include.Ctx, ids []string) ([]edgeBookRow, error) {
			out := make([]edgeBookRow, 0, len(ids))
			for _, id := range ids {
				if r, ok := edgeBooks[id]; ok {
					out = append(out, r)
				}
			}
			return out, nil
		},
		FetchParents: func(_ *include.Ctx, parentIDs []string, q include.EdgeQuery) (map[string]graph.ParentRows[edgeBookRow], error) {
			out := make(map[string]graph.ParentRows[edgeBookRow], len(parentIDs))
			for _, pid := range parentIDs {
				var rows []edgeBookRow
				for _, id := range slices.Sorted(maps.Keys(edgeBooks)) {
					if r := edgeBooks[id]; r.AuthorID == pid {
						rows = append(rows, r)
					}
				}
				hasMore := q.Limit > 0 && len(rows) > q.Limit
				if hasMore {
					rows = rows[:q.Limit]
				}
				out[pid] = graph.ParentRows[edgeBookRow]{Rows: rows, HasMore: hasMore}
			}
			return out, nil
		},
	})
	author := graph.Add(b, graph.Spec[edgeAuthorRow, EdgeAuthorWire]{
		Name:       "Author",
		Slug:       "author",
		Wire:       func(r edgeAuthorRow, _ *include.Ctx) EdgeAuthorWire { return EdgeAuthorWire{ID: r.ID, Name: r.Name} },
		PrimaryKey: func(r edgeAuthorRow) string { return r.ID },
		Edges: []graph.EdgeSpec[edgeAuthorRow]{
			{Key: "books", Kind: graph.Reverse[EdgeBookWire]("authorId"), Inverse: "author", Limit: 10, Includable: true},
		},
		FetchIDs: func(_ *include.Ctx, ids []string) ([]edgeAuthorRow, error) {
			out := make([]edgeAuthorRow, 0, len(ids))
			for _, id := range ids {
				if r, ok := edgeAuthors[id]; ok {
					out = append(out, r)
				}
			}
			return out, nil
		},
	})
	b.Root(book)
	b.Root(author)
	g, err := b.Compile()
	if err != nil {
		t.Fatalf("edge graph: %v", err)
	}
	return g
}

// edgeAPI serves GET /books/{id} and GET /authors/{id} over edgeGraph.
func edgeAPI(t *testing.T, o ...Option) (*API, humatest.TestAPI) {
	t.Helper()
	a := New(edgeGraph(t), include.Options{}, "Compat", "1.0.0", o...)
	_, h := humatest.New(t, a.Config())
	a.Attach(h)
	book := Bind[EdgeBookWire](a, "Book")
	author := Bind[EdgeAuthorWire](a, "Author")

	Register(a, humav2.Operation{OperationID: "get-book", Method: http.MethodGet, Path: "/books/{id}"},
		func(ctx context.Context, i *edgeGetInput) (*edgeBookOutput, error) {
			n, err := book.Get(ctx, i.ID, i.Include)
			if err != nil {
				return nil, err
			}
			return &edgeBookOutput{Body: EdgeBookEnvelope{Data: n}}, nil
		}, book.Include(), a.Errors(ErrorDef{404, "BOOK_NOT_FOUND", "no such book"}))

	Register(a, humav2.Operation{OperationID: "get-author", Method: http.MethodGet, Path: "/authors/{id}"},
		func(ctx context.Context, i *edgeGetInput) (*edgeAuthorOutput, error) {
			n, err := author.Get(ctx, i.ID, i.Include)
			if err != nil {
				return nil, err
			}
			return &edgeAuthorOutput{Body: EdgeAuthorEnvelope{Data: n}}, nil
		}, author.Include())
	return a, h
}

// docValidator compiles every component of c and returns the validator of name.
func docValidator(t *testing.T, c *apidoc.Components, name string) *crosscheck.Validator {
	t.Helper()
	raw := map[string]any{}
	if err := c.Merge(raw); err != nil {
		t.Fatalf("merge components: %v", err)
	}
	all := make(map[string]apidoc.Schema, len(raw))
	for n := range raw {
		s, ok := c.Get(n)
		if !ok {
			t.Fatalf("component %q listed by Merge but missing from Get", n)
		}
		all[n] = s
	}
	v, err := crosscheck.Compile(all, name)
	if err != nil {
		t.Fatalf("crosscheck.Compile(%q): %v", name, err)
	}
	return v
}
