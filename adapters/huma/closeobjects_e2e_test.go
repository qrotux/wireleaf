package huma

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/qrotux/wireleaf/graph"
	"github.com/qrotux/wireleaf/include"
	"github.com/qrotux/wireleaf/reflector"
)

// getData returns the "data" member of a successful GET.
func getData(t *testing.T, h humatest.TestAPI, path string) json.RawMessage {
	t.Helper()
	resp := h.Get(path)
	if resp.Code != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, resp.Code, resp.Body)
	}
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return env.Data
}

func TestCloseObjectsGraphWithIncludedEdges(t *testing.T) {
	a, h := edgeAPI(t, WithConfig(WithReflector(&reflector.Reflector{CloseObjects: true})))

	resp := h.Get("/openapi.json")
	if resp.Code != http.StatusOK {
		t.Fatalf("GET /openapi.json: %d", resp.Code)
	}
	var doc struct {
		Components struct {
			Schemas map[string]map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode document: %v", err)
	}
	schemas := doc.Components.Schemas
	for _, name := range []string{"Book", "Author"} {
		if got := string(schemas[name]["additionalProperties"]); got != "false" {
			t.Errorf("%s.additionalProperties = %q, want false", name, got)
		}
	}
	// The bridge derives a {data} envelope instead of reflecting it, so the pass never sees it.
	var envProps map[string]json.RawMessage
	if err := json.Unmarshal(schemas["EdgeBookEnvelope"]["properties"], &envProps); err != nil {
		t.Fatalf("decode EdgeBookEnvelope.properties: %v", err)
	}
	if _, has := envProps["data"]; !has {
		t.Fatalf("EdgeBookEnvelope is not the {data} envelope: %v", schemas["EdgeBookEnvelope"])
	}
	if ap, has := schemas["EdgeBookEnvelope"]["additionalProperties"]; has {
		t.Errorf("EdgeBookEnvelope.additionalProperties = %s, want no key", ap)
	}
	// Edge-value shapes are built after reflection and stay open.
	var books struct {
		AnyOf []map[string]json.RawMessage `json:"anyOf"`
	}
	var authorProps map[string]json.RawMessage
	if err := json.Unmarshal(schemas["Author"]["properties"], &authorProps); err != nil {
		t.Fatalf("decode Author.properties: %v", err)
	}
	if err := json.Unmarshal(authorProps["books"], &books); err != nil || len(books.AnyOf) == 0 {
		t.Fatalf("decode Author.properties.books: %v %s", err, authorProps["books"])
	}
	var toMany map[string]json.RawMessage
	if err := json.Unmarshal(books.AnyOf[0]["properties"], &toMany); err != nil {
		t.Fatalf("decode Author.properties.books.anyOf[0].properties: %v", err)
	}
	if _, has := toMany["items"]; !has {
		t.Fatalf("Author.properties.books.anyOf[0] is not the to-many object: %s", authorProps["books"])
	}
	if ap, has := books.AnyOf[0]["additionalProperties"]; has {
		t.Errorf("Author.properties.books.anyOf[0].additionalProperties = %s, want no key", ap)
	}

	book := getData(t, h, "/books/b1?include=author")
	if err := docValidator(t, a.Components(), "Book").Validate(book); err != nil {
		t.Errorf("Book: %v\nbody: %s", err, book)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(book, &fields); err != nil {
		t.Fatal(err)
	}
	fields["extra"] = json.RawMessage("1")
	extra, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	if err := docValidator(t, a.Components(), "Book").Validate(extra); err == nil {
		t.Errorf("Book with an unknown property validates: %s", extra)
	}

	author := getData(t, h, "/authors/a1?include=books")
	if err := docValidator(t, a.Components(), "Author").Validate(author); err != nil {
		t.Errorf("Author: %v\nbody: %s", err, author)
	}
}

type orderRow struct {
	ID       string
	Products []string
}

type productRow struct{ ID, Name string }

type ProductWire struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type OrderLine struct {
	ProductID string `json:"productId"`
}

type OrderWire struct {
	ID    string      `json:"id"`
	Items []OrderLine `json:"items"`
}

// DeclaredOrderLine declares the edge's subField, so a closed element admits the spliced target.
type DeclaredOrderLine struct {
	ProductID string       `json:"productId"`
	Product   *ProductWire `json:"product,omitempty"`
}

type DeclaredOrderWire struct {
	ID    string              `json:"id"`
	Items []DeclaredOrderLine `json:"items"`
}

var (
	inArrayOrders   = map[string]orderRow{"o1": {ID: "o1", Products: []string{"p1", "p2"}}}
	inArrayProducts = map[string]productRow{"p1": {ID: "p1", Name: "Pen"}, "p2": {ID: "p2", Name: "Ink"}}
)

// inArrayGraph compiles Order -> Product, an in-array edge that splices each product into its items element.
func inArrayGraph[OW any](t *testing.T, wire func(orderRow) OW) *graph.Graph {
	t.Helper()
	b := graph.NewBuilder()
	order := graph.Node[orderRow, OW](b, "Order").
		Slug("order").
		Wire(func(r orderRow, _ *include.Ctx) OW { return wire(r) }).
		PrimaryKey(func(r orderRow) string { return r.ID })
	product := graph.Node[productRow, ProductWire](b, "Product").
		Slug("product").
		Wire(func(r productRow, _ *include.Ctx) ProductWire { return ProductWire{ID: r.ID, Name: r.Name} }).
		PrimaryKey(func(r productRow) string { return r.ID })
	order.Edge("lines", graph.InArray[ProductWire]("items", "product")).
		ForeignKeys(func(r orderRow) []string { return r.Products }).
		Includable()
	graph.FetchIDs(b, order, func(_ *include.Ctx, ids []string) ([]orderRow, error) {
		out := make([]orderRow, 0, len(ids))
		for _, id := range ids {
			if r, ok := inArrayOrders[id]; ok {
				out = append(out, r)
			}
		}
		return out, nil
	})
	graph.FetchIDs(b, product, func(_ *include.Ctx, ids []string) ([]productRow, error) {
		out := make([]productRow, 0, len(ids))
		for _, id := range ids {
			if r, ok := inArrayProducts[id]; ok {
				out = append(out, r)
			}
		}
		return out, nil
	})
	b.Root(order)
	g, err := b.Compile()
	if err != nil {
		t.Fatalf("in-array graph: %v", err)
	}
	return g
}

func orderWire(r orderRow) OrderWire {
	w := OrderWire{ID: r.ID}
	for _, p := range r.Products {
		w.Items = append(w.Items, OrderLine{ProductID: p})
	}
	return w
}

func declaredOrderWire(r orderRow) DeclaredOrderWire {
	w := DeclaredOrderWire{ID: r.ID}
	for _, p := range r.Products {
		w.Items = append(w.Items, DeclaredOrderLine{ProductID: p})
	}
	return w
}

// An in-array edge splices the target into each element under subField, which a closed element rejects unless it declares that field.
func TestCloseObjectsInArrayEdge(t *testing.T) {
	validate := func(t *testing.T, g *graph.Graph, r *reflector.Reflector) ([]byte, error) {
		t.Helper()
		a := New(g, include.Options{}, "t", "1", WithConfig(WithReflector(r)))
		inc, err := include.ParseInclude("lines")
		if err != nil {
			t.Fatal(err)
		}
		raw, _, err := include.HydrateByID(g.Resource("Order"), "o1", inc, nil,
			func(_ *include.Ctx, id string) (any, error) {
				r, ok := inArrayOrders[id]
				if !ok {
					return nil, nil
				}
				return r, nil
			},
			&include.Ctx{Registry: g}, include.DefaultOptions)
		if err != nil {
			t.Fatalf("HydrateByID: %v", err)
		}
		return raw, docValidator(t, a.Components(), "Order").Validate(raw)
	}

	t.Run("open", func(t *testing.T) {
		raw, err := validate(t, inArrayGraph(t, orderWire), &reflector.Reflector{})
		if err != nil {
			t.Fatalf("Order: %v\nbody: %s", err, raw)
		}
		const want = `"items":[{"productId":"p1","product":{"id":"p1","name":"Pen"}},{"productId":"p2","product":{"id":"p2","name":"Ink"}}]`
		if !strings.Contains(string(raw), want) {
			t.Fatalf("body = %s, want it to contain %s", raw, want)
		}
	})

	t.Run("closed, subField undeclared", func(t *testing.T) {
		raw, err := validate(t, inArrayGraph(t, orderWire), &reflector.Reflector{CloseObjects: true})
		const want = `additional properties 'product' not allowed`
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want containing %q\nbody: %s", err, want, raw)
		}
	})

	t.Run("closed, subField declared", func(t *testing.T) {
		raw, err := validate(t, inArrayGraph(t, declaredOrderWire), &reflector.Reflector{CloseObjects: true})
		if err != nil {
			t.Fatalf("Order: %v\nbody: %s", err, raw)
		}
	})
}
