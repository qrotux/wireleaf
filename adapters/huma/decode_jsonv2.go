//go:build go1.27 && goexperiment.jsonv2

package huma

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
)

// unmarshalBody is json.Unmarshal with object keys matched to struct fields
// byte-for-byte, as the strict-casing validator matches them; a field tagged
// case:ignore still matches any case.
func unmarshalBody(data []byte, v any) error {
	return jsonv2.Unmarshal(data, v, json.DefaultOptionsV1(), jsonv2.MatchCaseInsensitiveNames(false))
}
