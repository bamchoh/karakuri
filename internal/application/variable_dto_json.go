package application

import (
	"bytes"
	"encoding/json"
	"strconv"
)

// UnmarshalJSON は、変数の値の中の数を、桁を落とさずに読む（整数は int64 / uint64、ほかは float64）。
// ふつうに読むと、JSON の数はどれも float64 になり、プロジェクトのファイルの LINT / ULINT のうち、2^53 を超える値の桁が落ちた。
// 保存は文字列にしている（stringify64）が、以前のアプリで保存したファイルは、構造体・多次元配列の中の値を数で書いている（#155）
func (v *VariableDTO) UnmarshalJSON(b []byte) error {
	type plain VariableDTO
	aux := struct {
		Value json.RawMessage `json:"value"`
		*plain
	}{plain: (*plain)(v)}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	v.Value = nil
	if len(aux.Value) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(aux.Value))
	dec.UseNumber()
	var value interface{}
	if err := dec.Decode(&value); err != nil {
		return err
	}
	v.Value = goNumbers(value)
	return nil
}

// goNumbers は json.Number を int64 / uint64 / float64 に直す（配列・オブジェクトの中も）
func goNumbers(value interface{}) interface{} {
	switch t := value.(type) {
	case json.Number:
		s := t.String()
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return i
		}
		if u, err := strconv.ParseUint(s, 10, 64); err == nil {
			return u
		}
		f, _ := t.Float64()
		return f
	case []interface{}:
		for i, e := range t {
			t[i] = goNumbers(e)
		}
	case map[string]interface{}:
		for k, e := range t {
			t[k] = goNumbers(e)
		}
	}
	return value
}
