package corpus

import (
	"database/sql"
	"encoding/json"
	"math/big"
	"net"
	"net/netip"
	"time"
)

type Leaf struct {
	A int `json:"a"`
}

type PStr struct {
	V *string `json:"v"`
}
type PPStr struct {
	V **string `json:"v"`
}
type SPStr struct {
	V []*string `json:"v"`
}
type SPPStr struct {
	V []**string `json:"v"`
}
type MPStr struct {
	V map[string]*string `json:"v"`
}
type PSlice struct {
	V *[]string `json:"v"`
}
type SPLeaf struct {
	V []*Leaf `json:"v"`
}
type MPLeaf struct {
	V map[string]*Leaf `json:"v"`
}
type PPLeaf struct {
	V **Leaf `json:"v"`
}
type SSPInt struct {
	V [][]*int `json:"v"`
}
type APInt struct {
	V [2]*int `json:"v"`
}
type PSPLeaf struct {
	V *[]*Leaf `json:"v"`
}
type PStrOmit struct {
	V *string `json:"v,omitempty"`
}
type NilSlice struct {
	V []string `json:"v"`
}
type NilMap struct {
	V map[string]int `json:"v"`
}
type OmitZero struct {
	V Leaf      `json:"v,omitzero"`
	T time.Time `json:"t,omitzero"`
}

type StrList []string
type PtrList []*string
type Dict map[string]int
type Arr [2]int

// strList and dict are unexported embeds: encoding/json skips them.
type strList []string
type dict map[string]int

type ES struct{ StrList }
type EP struct{ PtrList }
type EM struct{ Dict }
type ESu struct{ strList }
type EMu struct{ dict }
type ESp struct{ *StrList }
type EMp struct{ *Dict }
type ESt struct {
	StrList `json:"tags"`
}
type ESo struct {
	StrList `json:"tags,omitempty"`
}
type ESx struct {
	StrList
	A int `json:"a"`
}
type ESdash struct {
	StrList `json:"-"`
	A       int `json:"a"`
}
type EA struct{ Arr }

type Inner struct {
	X int    `json:"x"`
	Y string `json:"y"`
}
type EmbPtr struct {
	*Inner
	Z int `json:"z"`
}
type EmbTagged struct {
	Inner `json:"inner"`
	Z     int `json:"z"`
}
type inner2 struct {
	A int `json:"a"`
}
type EmbUnexp struct {
	inner2
	B int `json:"b"`
}
type Base struct {
	X string `json:"x"`
	K int    `json:"k"`
}
type Dom struct {
	Base
	X int `json:"x"`
}
type DomFirst struct {
	X int `json:"x"`
	Base
}

// T1 and T2 name a field N at the same depth, so neither is written. The names
// are untagged because go vet rejects a duplicated json tag across value embeds.
type T1 struct {
	N int
}
type T2 struct {
	N string
}
type Tie struct {
	T1
	T2
	Z int `json:"z"`
}

// T3 and T4 differ in name case only: "n" is tagged, "N" is not.
type T3 struct {
	N int `json:"n"`
}
type T4 struct{ N string }
type TieTag struct {
	T3
	T4
}

type Status string
type Tags []string
type Named struct {
	S Status          `json:"s"`
	T Tags            `json:"t"`
	D Dict            `json:"d"`
	L Leaf            `json:"l"`
	E []Leaf          `json:"e"`
	M map[string]Leaf `json:"m"`
	P *Leaf           `json:"p"`
}
type Node struct {
	Kids []*Node `json:"kids"`
	Next *Node   `json:"next,omitempty"`
}
type Anon struct {
	V struct {
		A int `json:"a"`
	} `json:"v"`
}

type TK struct{ A, B string }

func (k TK) MarshalText() ([]byte, error) { return []byte(k.A + ":" + k.B), nil }

type MapInt struct {
	V map[int]string `json:"v"`
}
type MapU8 struct {
	V map[uint8]bool `json:"v"`
}
type MapTK struct {
	V map[TK]int `json:"v"`
}

type Money struct {
	Units int64
	Nanos int32
}

// MarshalJSON writes a string whatever the fields hold.
func (m Money) MarshalJSON() ([]byte, error) { return []byte(`"1.50"`), nil }

type Price struct {
	M Money `json:"m"`
}

// Level has a text marshaler and no text unmarshaler.
type Level int

func (l Level) MarshalText() ([]byte, error) { return []byte("debug"), nil }

type Lv struct {
	L Level `json:"l"`
}
type Dur struct {
	D time.Duration `json:"d"`
}
type Num struct {
	N json.Number `json:"n"`
}
type Bytes struct {
	B []byte `json:"b"`
}
type Bytes4 struct {
	B [4]byte `json:"b"`
}
type Stringly struct {
	N int     `json:"n,string"`
	B bool    `json:"b,string"`
	F float64 `json:"f,string"`
	P *int    `json:"p,string"`
}
type IPs struct {
	IP   net.IP     `json:"ip"`
	Addr netip.Addr `json:"addr"`
}
type BigN struct {
	N *big.Int `json:"n"`
}
type Any struct {
	V any `json:"v"`
}
type Raw struct {
	V json.RawMessage `json:"v"`
}
type Unsigned struct {
	U uint8 `json:"u"`
}

// TimeAlias has none of time.Time's methods, so it writes an empty object.
type TimeAlias time.Time
type TA struct {
	T TimeAlias `json:"t"`
}
type NullStr struct {
	N sql.NullString `json:"n"`
}
type Untagged struct {
	Name string
	Age  int `json:",omitempty"`
}
