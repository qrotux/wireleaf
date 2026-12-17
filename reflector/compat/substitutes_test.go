package compat

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	gofrsuuid "github.com/gofrs/uuid"
	gofrsuuid5 "github.com/gofrs/uuid/v5"
	"github.com/google/uuid"
	nullbare "github.com/guregu/null"
	nullv5 "github.com/guregu/null/v5"
	nullv6 "github.com/guregu/null/v6"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/shopspring/decimal"
	nullv4 "gopkg.in/guregu/null.v4"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"github.com/qrotux/wireleaf/apidoc"
	"github.com/qrotux/wireleaf/jsonshape"
	"github.com/qrotux/wireleaf/reflector"
)

type (
	tableOne[T any] struct {
		V T `json:"v"`
	}
	tableList[T any] struct {
		V []T `json:"v"`
	}
	tableDict[T any] struct {
		V map[string]T `json:"v"`
	}
	tableQuoted[T any] struct {
		V T `json:"v,string"` //nolint:staticcheck // fixture: an option no row's codec heeds
	}
)

// tableRow is a built-in row as the oracle sees it: the library type, the
// substitute the table gives it, and documents encoding/json writes for it.
// sentinel names the format of an unexported As type ("uuid", "date").
type tableRow struct {
	typ      reflect.Type
	as       reflect.Type
	sentinel string
	null     bool
	one      reflect.Type
	quoted   reflect.Type
	samples  func() ([]tableSample, error)
}

type tableSample struct {
	root reflect.Type
	doc  []byte
}

// row is the row of T; its samples hold every value, then T's zero value, at
// a field, as slice elements, as map values and at a ,string field.
func row[T any](as reflect.Type, null bool, values ...T) tableRow {
	var zero T
	values = append(values, zero)
	return tableRow{
		typ: reflect.TypeFor[T](), as: as, null: null,
		one: reflect.TypeFor[tableOne[T]](), quoted: reflect.TypeFor[tableQuoted[T]](),
		samples: func() ([]tableSample, error) {
			var out []tableSample
			add := func(v any) error {
				b, err := json.Marshal(v)
				if err != nil {
					return err
				}
				out = append(out, tableSample{root: reflect.TypeOf(v), doc: b})
				return nil
			}
			m := map[string]T{}
			for i, v := range values {
				m[strconv.Itoa(i)] = v
				if err := add(tableOne[T]{V: v}); err != nil {
					return nil, err
				}
				if err := add(tableQuoted[T]{V: v}); err != nil {
					return nil, err
				}
			}
			if err := add(tableList[T]{V: values}); err != nil {
				return nil, err
			}
			return out, add(tableDict[T]{V: m})
		},
	}
}

func sentinelRow[T any](format string, values ...T) tableRow {
	r := row[T](nil, true, values...)
	r.sentinel = format
	return r
}

var (
	asString  = reflect.TypeFor[string]()
	asBool    = reflect.TypeFor[bool]()
	asInt16   = reflect.TypeFor[int16]()
	asInt32   = reflect.TypeFor[int32]()
	asInt64   = reflect.TypeFor[int64]()
	asUint8   = reflect.TypeFor[uint8]()
	asUint32  = reflect.TypeFor[uint32]()
	asFloat64 = reflect.TypeFor[float64]()
	asTime    = reflect.TypeFor[time.Time]()
	asAny     = reflect.TypeFor[any]()
)

var (
	tableInstant = time.Date(2024, 2, 29, 13, 4, 5, 123456789, time.FixedZone("", 3*3600))
	tableDay     = time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)
	tableUUID    = "0b7e2ad5-6a3f-4f43-9c69-2a3d34f7e1c8"
)

func tableRows() []tableRow {
	gofrs4 := gofrsuuid.Must(gofrsuuid.FromString(tableUUID))
	gofrs5 := gofrsuuid5.Must(gofrsuuid5.FromString(tableUUID))
	link, err := url.Parse("https://example.com/a?b=c")
	if err != nil {
		panic(err)
	}
	return []tableRow{
		row(asString, true, pgtype.Text{String: "a", Valid: true}, pgtype.Text{Valid: true}),
		row(asBool, true, pgtype.Bool{Bool: true, Valid: true}, pgtype.Bool{Valid: true}),
		row(asInt16, true, pgtype.Int2{Int16: -32768, Valid: true}),
		row(asInt32, true, pgtype.Int4{Int32: 2147483647, Valid: true}),
		row(asInt64, true, pgtype.Int8{Int64: -1 << 62, Valid: true}),
		row(asUint32, true, pgtype.Uint32{Uint32: 4294967295, Valid: true}),
		row(asFloat64, true, pgtype.Float4{Float32: 1.5, Valid: true}),
		row(asFloat64, true, pgtype.Float8{Float64: -2.25e-30, Valid: true}),
		row(asFloat64, true,
			pgtype.Numeric{Int: big.NewInt(12345), Exp: -2, Valid: true},
			pgtype.Numeric{Int: big.NewInt(-7), Exp: 30, Valid: true},
			pgtype.Numeric{Int: big.NewInt(0), Valid: true}),
		row(asTime, true, pgtype.Timestamptz{Time: tableInstant, Valid: true}),
		// Timestamp's infinities are strings like its finite text, so its row admits them.
		row(asString, true, pgtype.Timestamp{Time: tableInstant, Valid: true},
			pgtype.Timestamp{InfinityModifier: pgtype.Infinity, Valid: true},
			pgtype.Timestamp{InfinityModifier: pgtype.NegativeInfinity, Valid: true}),
		sentinelRow("date", pgtype.Date{Time: tableDay, Valid: true}),
		sentinelRow("uuid", pgtype.UUID{Bytes: uuid.MustParse(tableUUID), Valid: true}),

		sentinelRow("uuid", uuid.NullUUID{UUID: uuid.MustParse(tableUUID), Valid: true}),
		sentinelRow("uuid", gofrsuuid.NullUUID{UUID: gofrs4, Valid: true}),
		sentinelRow("uuid", gofrsuuid5.NullUUID{UUID: gofrs5, Valid: true}),

		row(asString, false, decimal.RequireFromString("-12.50")),
		row(asString, true, decimal.NullDecimal{Decimal: decimal.RequireFromString("-12.50"), Valid: true}),

		row(asTime, true, gorm.DeletedAt{Time: tableInstant, Valid: true}),

		row(asAny, false, datatypes.JSON(`{"a":[1,"b",null]}`), datatypes.JSON(`"s"`), datatypes.JSON(`3.5`)),
		row(asTime, false, datatypes.Date(tableInstant)),
		row(asString, false, datatypes.NewTime(13, 4, 5, 500)),
		row(asString, false, datatypes.URL(*link)),

		row(asString, true, nullv6.StringFrom("a"), nullv6.StringFrom("")),
		row(asInt64, true, nullv6.IntFrom(-1<<62)),
		row(asInt16, true, nullv6.Int16From(-32768)),
		row(asInt32, true, nullv6.Int32From(2147483647)),
		row(asUint8, true, nullv6.ByteFrom(255)),
		row(asFloat64, true, nullv6.FloatFrom(-2.5)),
		row(asBool, true, nullv6.BoolFrom(false)),
		row(asTime, true, nullv6.TimeFrom(tableInstant)),

		row(asString, true, nullv5.StringFrom("a"), nullv5.StringFrom("")),
		row(asInt64, true, nullv5.IntFrom(-1<<62)),
		row(asInt16, true, nullv5.Int16From(-32768)),
		row(asInt32, true, nullv5.Int32From(2147483647)),
		row(asUint8, true, nullv5.ByteFrom(255)),
		row(asFloat64, true, nullv5.FloatFrom(-2.5)),
		row(asBool, true, nullv5.BoolFrom(false)),
		row(asTime, true, nullv5.TimeFrom(tableInstant)),

		row(asString, true, nullv4.StringFrom("a"), nullv4.StringFrom("")),
		row(asInt64, true, nullv4.IntFrom(-1<<62)),
		row(asFloat64, true, nullv4.FloatFrom(-2.5)),
		row(asBool, true, nullv4.BoolFrom(false)),
		row(asTime, true, nullv4.TimeFrom(tableInstant)),

		row(asString, true, nullbare.StringFrom("a"), nullbare.StringFrom("")),
		row(asInt64, true, nullbare.IntFrom(-1<<62)),
		row(asFloat64, true, nullbare.FloatFrom(-2.5)),
		row(asBool, true, nullbare.BoolFrom(false)),
		row(asTime, true, nullbare.TimeFrom(tableInstant)),
	}
}

func rowName(t reflect.Type) string { return t.PkgPath() + "." + t.Name() }

// tableValidator validates documents against the components reflected for a
// root, formats asserted, as apidoc/crosscheck assembles them.
func tableValidator(r *reflector.Reflector, root reflect.Type) (*jsonschema.Schema, error) {
	out, err := r.ReflectComponents([]reflect.Type{root}, nil)
	if err != nil {
		return nil, err
	}
	return componentsValidator(out, root)
}

// componentsValidator validates documents against root's component among
// the components out, formats asserted.
func componentsValidator(out map[string]*apidoc.IRNode, root reflect.Type) (*jsonschema.Schema, error) {
	defs := map[string]any{}
	for name, n := range out {
		b, err := json.Marshal(n)
		if err != nil {
			return nil, err
		}
		b = bytes.ReplaceAll(b, []byte(`"`+apidoc.RefPrefix), []byte(`"#/$defs/`))
		if defs[name], err = jsonschema.UnmarshalJSON(bytes.NewReader(b)); err != nil {
			return nil, err
		}
	}
	const id = "mem://root"
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	if err := c.AddResource(id, map[string]any{
		"$schema": "https://json-schema.org/draft/2020-12/schema",
		"$id":     id,
		"$defs":   defs,
		"$ref":    "#/$defs/" + reflector.ComponentName(root),
	}); err != nil {
		return nil, err
	}
	return c.Compile(id)
}

func validateDoc(r *reflector.Reflector, root reflect.Type, doc []byte) error {
	sch, err := tableValidator(r, root)
	if err != nil {
		return fmt.Errorf("reflect %v: %w", root, err)
	}
	v, err := jsonschema.UnmarshalJSON(bytes.NewReader(doc))
	if err != nil {
		return err
	}
	return sch.Validate(v)
}

// TestTableOracle validates what encoding/json writes for every built-in row
// against the schema reflected for it.
func TestTableOracle(t *testing.T) {
	for _, row := range tableRows() {
		t.Run(rowName(row.typ), func(t *testing.T) {
			samples, err := row.samples()
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range samples {
				if err := validateDoc(nil, s.root, s.doc); err != nil {
					t.Errorf("%v %s: %v", s.root, s.doc, err)
				}
			}
		})
	}
}

// TestTableRows pins each row's substitute and that it replaces the type's
// own component.
func TestTableRows(t *testing.T) {
	seen := map[string]bool{}
	for _, row := range tableRows() {
		name := rowName(row.typ)
		t.Run(name, func(t *testing.T) {
			if seen[name] {
				t.Fatalf("row %s listed twice", name)
			}
			seen[name] = true
			s, ok := (*reflector.Reflector)(nil).SubstituteOf(row.typ)
			if !ok {
				t.Fatalf("SubstituteOf(%s) found no row", name)
			}
			if s.Null != row.null {
				t.Errorf("Null = %v, want %v", s.Null, row.null)
			}
			switch {
			case row.sentinel != "":
				if s.As == nil || s.As.Kind() != reflect.String || s.As.PkgPath() != "github.com/qrotux/wireleaf/reflector" {
					t.Errorf("As = %v, want the reflector's %s sentinel", s.As, row.sentinel)
				}
			case s.As != row.as:
				t.Errorf("As = %v, want %v", s.As, row.as)
			}
			// Walked by its Go fields, the row's type is a component of its own.
			out, err := (&reflector.Reflector{}).ReflectComponents([]reflect.Type{row.one}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(out) != 1 {
				t.Errorf("components %v, want the holder only", slices.Sorted(maps.Keys(out)))
			}
		})
	}
}

// TestTableMarshalers guards that every row's type still writes itself
// through MarshalJSON, which is what its row describes.
func TestTableMarshalers(t *testing.T) {
	marshaler := reflect.TypeFor[json.Marshaler]()
	for _, row := range tableRows() {
		if !reflect.PointerTo(row.typ).Implements(marshaler) {
			t.Errorf("%s no longer implements json.Marshaler", rowName(row.typ))
		}
	}
}

// TestTableStringOption pins that ,string has no effect on any row: jsonshape
// reports no AsString, so the field is substituted as without the option.
func TestTableStringOption(t *testing.T) {
	r := &reflector.Reflector{}
	for _, row := range tableRows() {
		t.Run(rowName(row.typ), func(t *testing.T) {
			if fs := jsonshape.Fields(row.quoted); len(fs) != 1 || fs[0].AsString {
				t.Fatalf("jsonshape fields of %v = %+v, want one without AsString", row.quoted, fs)
			}
			got := holderJSON(t, r, row.quoted)
			if want := holderJSON(t, r, row.one); got != want {
				t.Errorf("with ,string %s, without %s", got, want)
			}
		})
	}
}

// TestTableKnownEdges pins values a row's codec writes outside its
// substitute: each document must keep failing its schema.
func TestTableKnownEdges(t *testing.T) {
	for _, tc := range []struct {
		name string
		v    any
	}{
		{"Numeric NaN", tableOne[pgtype.Numeric]{V: pgtype.Numeric{NaN: true, Valid: true}}},
		{"Numeric Infinity", tableOne[pgtype.Numeric]{V: pgtype.Numeric{InfinityModifier: pgtype.Infinity, Valid: true}}},
		{"Numeric -Infinity", tableOne[pgtype.Numeric]{V: pgtype.Numeric{InfinityModifier: pgtype.NegativeInfinity, Valid: true}}},
		{"Timestamptz infinity", tableOne[pgtype.Timestamptz]{V: pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true}}},
		{"Timestamptz -infinity", tableOne[pgtype.Timestamptz]{V: pgtype.Timestamptz{InfinityModifier: pgtype.NegativeInfinity, Valid: true}}},
		{"Date infinity", tableOne[pgtype.Date]{V: pgtype.Date{InfinityModifier: pgtype.Infinity, Valid: true}}},
		{"Date -infinity", tableOne[pgtype.Date]{V: pgtype.Date{InfinityModifier: pgtype.NegativeInfinity, Valid: true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := json.Marshal(tc.v)
			if err != nil {
				t.Fatal(err)
			}
			assertOutside(t, reflect.TypeOf(tc.v), doc)
		})
	}
}

// TestTableDecimalWithoutQuotes pins that decimal.MarshalJSONWithoutQuotes,
// a package-wide switch, writes numbers the Decimal and NullDecimal rows do
// not describe.
func TestTableDecimalWithoutQuotes(t *testing.T) {
	prev := decimal.MarshalJSONWithoutQuotes
	t.Cleanup(func() { decimal.MarshalJSONWithoutQuotes = prev })
	decimal.MarshalJSONWithoutQuotes = true
	d := decimal.RequireFromString("1.5")
	for _, v := range []any{tableOne[decimal.Decimal]{V: d}, tableOne[decimal.NullDecimal]{V: decimal.NullDecimal{Decimal: d, Valid: true}}} {
		doc, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		assertOutside(t, reflect.TypeOf(v), doc)
	}
}

type tableNumbers struct {
	N *big.Int        `json:"n"`
	F *big.Float      `json:"f"`
	D decimal.Decimal `json:"d"`
}

// TestTableNumbers pins the arbitrary-precision numbers: a big.Int is the
// integer its MarshalJSON writes, a big.Float the string its MarshalText
// writes and a Decimal its row's string; the marshaler check reports none.
func TestTableNumbers(t *testing.T) {
	root := reflect.TypeFor[tableNumbers]()
	want := `{"type":"object","properties":{"n":{"type":["integer","null"]},"f":{"type":["string","null"]},"d":{"type":"string"}},"required":["n","f","d"]}`
	if got := holderJSON(t, &reflector.Reflector{}, root); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	n, ok := new(big.Int).SetString("123456789012345678901234567890", 10)
	if !ok {
		t.Fatal("big.Int literal")
	}
	for _, v := range []tableNumbers{{}, {N: n, F: big.NewFloat(-2.5), D: decimal.RequireFromString("-12.50")}} {
		doc, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := validateDoc(nil, root, doc); err != nil {
			t.Errorf("%s: %v", doc, err)
		}
	}
}

func assertOutside(t *testing.T, root reflect.Type, doc []byte) {
	t.Helper()
	var invalid *jsonschema.ValidationError
	switch err := validateDoc(nil, root, doc); {
	case err == nil:
		t.Errorf("%s satisfies its schema; the known edge is gone", doc)
	case !errors.As(err, &invalid):
		t.Errorf("%s: %v", doc, err)
	}
}

func holderJSON(t *testing.T, r *reflector.Reflector, root reflect.Type) string {
	t.Helper()
	out, err := r.ReflectComponents([]reflect.Type{root}, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(out[reflector.ComponentName(root)])
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type tableLocalKey struct{ V int }

// TestTablePrecedence pins that a Substitutes entry for a table type wins
// over its row, that a row's type is no As, and that a table type requested
// as a root is walked by its Go fields.
func TestTablePrecedence(t *testing.T) {
	text := reflect.TypeFor[pgtype.Text]()
	r := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{text: {As: asInt64}}}
	if s, ok := r.SubstituteOf(text); !ok || s != (reflector.Substitute{As: asInt64}) {
		t.Errorf("SubstituteOf = %+v, %v; want the entry", s, ok)
	}
	want := `{"type":"object","properties":{"v":{"type":"integer","format":"int64"}},"required":["v"]}`
	if got := holderJSON(t, r, reflect.TypeFor[tableOne[pgtype.Text]]()); got != want {
		t.Errorf("entry over row: got %s, want %s", got, want)
	}

	chain := &reflector.Reflector{Substitutes: map[reflect.Type]reflector.Substitute{reflect.TypeFor[tableLocalKey](): {As: text}}}
	_, err := chain.ReflectComponents([]reflect.Type{reflect.TypeFor[tableOne[tableLocalKey]]()}, nil)
	wantErr := "reflector: Substitutes[github.com/qrotux/wireleaf/reflector/compat.tableLocalKey]: As github.com/jackc/pgx/v5/pgtype.Text is itself substituted; chains are not supported"
	if err == nil || err.Error() != wantErr {
		t.Errorf("As a table type: err = %v, want %s", err, wantErr)
	}

	want = `{"type":"object","properties":{"String":{"type":"string"},"Valid":{"type":"boolean"}},"required":["String","Valid"]}`
	if got := holderJSON(t, &reflector.Reflector{Marshalers: map[reflect.Type]bool{text: true}}, text); got != want {
		t.Errorf("table type as root: got %s, want %s", got, want)
	}
}
