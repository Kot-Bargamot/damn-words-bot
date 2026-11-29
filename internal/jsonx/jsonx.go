package jsonx

import "encoding/json"

func MustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func Unmarshal(s string, v any) error {
	return json.Unmarshal([]byte(s), v)
}
