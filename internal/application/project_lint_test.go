package application

import (
	"encoding/json"
	"reflect"
	"testing"
)

// 多次元配列・構造体のフィールド・構造体の配列の中の LINT / ULINT も、保存して読み込んで桁を落とさない。
// 以前は、スカラーと 1 次元の配列の要素だけを文字列で保存し、ほかは JSON の数で保存したので、読み込むと float64 になって
// 2^53 を超える桁が落ちた（#155 のプロパティベーステストで見つけた）
func TestProject_KeepsLINTInsideNestedValues(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.RegisterStructType(StructTypeDTO{Name: "Big", Fields: []StructFieldDTO{{Name: "l", DataType: "LINT"}, {Name: "u", DataType: "ULINT"}}}); err != nil {
		t.Fatal(err)
	}
	const l, u = int64(9007199254740993), uint64(18446744073709551615)
	vars := []struct {
		name, dt string
		value    interface{}
	}{
		{"matrix", "ARRAY[0..0, 0..1] OF LINT", []interface{}{[]interface{}{int64(0), l}}},
		{"st", "Big", map[string]interface{}{"l": l, "u": u}},
		{"sts", "ARRAY[1..1] OF Big", []interface{}{map[string]interface{}{"l": l, "u": u}}},
	}
	for _, v := range vars {
		if _, err := svc.CreateVariable(v.name, v.dt, v.value); err != nil {
			t.Fatalf("%s: %v", v.name, err)
		}
	}
	other := newTestService(t)
	if err := other.ImportProject(roundTripJSON(t, svc.ExportProject())); err != nil {
		t.Fatal(err)
	}
	for _, v := range vars {
		id := ""
		for _, got := range other.GetVariables() {
			if got.Name == v.name {
				id = got.ID
			}
		}
		got, err := other.variableStore.GetVariable(id)
		if err != nil {
			t.Fatalf("%s: %v", v.name, err)
		}
		if !reflect.DeepEqual(got.Value, v.value) {
			t.Errorf("%s: 読み込んだ値 %#v, want %#v", v.name, got.Value, v.value)
		}
	}
}

// 以前のアプリで保存したファイルは、構造体・多次元配列の中の LINT / ULINT を JSON の数で書いている。
// それも、float64 を通さずに読む（以前は 2^53 を超える桁が落ち、ULINT の最大値は範囲外として変数ごと既定値になった）
func TestVariableDTO_ReadsLargeNumbersExactly(t *testing.T) {
	var v VariableDTO
	if err := json.Unmarshal([]byte(`{"name":"st","dataType":"Big","value":{"l":9007199254740993,"u":18446744073709551615,"r":1.5,"m":[[-1]]}}`), &v); err != nil {
		t.Fatal(err)
	}
	want := map[string]interface{}{"l": int64(9007199254740993), "u": uint64(18446744073709551615), "r": 1.5, "m": []interface{}{[]interface{}{int64(-1)}}}
	if v.Name != "st" || v.DataType != "Big" || !reflect.DeepEqual(v.Value, want) {
		t.Errorf("%+v, want 値 %#v", v, want)
	}
	if err := json.Unmarshal([]byte(`{"name":"n","dataType":"INT"}`), &v); err != nil || v.Value != nil {
		t.Errorf("値のない変数: %+v, %v", v, err)
	}
}
