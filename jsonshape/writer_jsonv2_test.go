//go:build go1.27 && goexperiment.jsonv2

package jsonshape

import (
	"encoding/json/jsontext"
)

func init() {
	writerRows = append(writerRows,
		writerRow{"value MarshalJSONTo", wVTo{}, [2]Writer{JSONWriter, JSONWriter}, [2]Writer{}},
		writerRow{"pointer MarshalJSONTo", wPTo{}, [2]Writer{NoWriter, JSONWriter}, [2]Writer{}},
		writerRow{"MarshalJSONTo over MarshalText", wToVT{}, [2]Writer{JSONWriter, JSONWriter}, [2]Writer{}},
		writerRow{"pointer MarshalJSONTo, value MarshalText", wPToVT{}, [2]Writer{TextWriter, JSONWriter}, [2]Writer{}},
	)
}

type wVTo struct{ N int }

func (wVTo) MarshalJSONTo(enc *jsontext.Encoder) error { return enc.WriteValue(jsontext.Value(`[7]`)) }

type wPTo struct{ N int }

func (*wPTo) MarshalJSONTo(enc *jsontext.Encoder) error { return enc.WriteValue(jsontext.Value(`[7]`)) }

type wToVT struct{ N int }

func (wToVT) MarshalJSONTo(enc *jsontext.Encoder) error { return enc.WriteValue(jsontext.Value(`[7]`)) }
func (wToVT) MarshalText() ([]byte, error)              { return []byte("T"), nil }

type wPToVT struct{ N int }

func (*wPToVT) MarshalJSONTo(enc *jsontext.Encoder) error {
	return enc.WriteValue(jsontext.Value(`[7]`))
}
func (wPToVT) MarshalText() ([]byte, error) { return []byte("T"), nil }
