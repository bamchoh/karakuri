package application

import (
	"encoding/json"
	"strings"
	"testing"
)

// 入れ子の構造体型は、ファイルの中でどの順に並んでいても読み込める（#154 HC2）。
// 以前は、保存は map の順で、読み込みはまだ登録していない型を参照すると、その型と変数を黙って読み飛ばした
func TestImportProject_NestedStructTypesInAnyOrder(t *testing.T) {
	svc := newTestService(t)
	mustRegister := func(name string, fields []StructFieldDTO) {
		t.Helper()
		if _, err := svc.RegisterStructType(StructTypeDTO{Name: name, Fields: fields}); err != nil {
			t.Fatal(err)
		}
	}
	mustRegister("Inner", []StructFieldDTO{{Name: "x", DataType: "INT"}})
	mustRegister("Mid", []StructFieldDTO{{Name: "in", DataType: "Inner"}})
	mustRegister("Outer", []StructFieldDTO{{Name: "mid", DataType: "Mid"}, {Name: "arr", DataType: "ARRAY[0..1] OF Inner"}})
	for _, v := range [][2]string{{"o", "Outer"}, {"m", "Mid"}, {"i", "Inner"}} {
		if _, err := svc.CreateVariable(v[0], v[1], nil); err != nil {
			t.Fatal(err)
		}
	}

	data := svc.ExportProject()
	// 保存した順は、使われる型が先（読み込みの順に頼らなくても、ファイルとして素直に読める）
	pos := map[string]int{}
	for i, st := range data.StructTypes {
		pos[st.Name] = i
	}
	if !(pos["Inner"] < pos["Mid"] && pos["Mid"] < pos["Outer"]) {
		t.Errorf("保存した構造体型の順 = %v, 使われる型を先にしてほしい", pos)
	}

	// ファイルの順を逆にしても、全部読める
	for i, j := 0, len(data.StructTypes)-1; i < j; i, j = i+1, j-1 {
		data.StructTypes[i], data.StructTypes[j] = data.StructTypes[j], data.StructTypes[i]
	}
	if err := svc.ImportProject(roundTripJSON(t, data)); err != nil {
		t.Fatal(err)
	}
	if got := len(svc.GetStructTypes()); got != 3 {
		t.Errorf("構造体型 %d 個, 3 個のはず", got)
	}
	if got := len(svc.GetVariables()); got != 3 {
		t.Errorf("変数 %d 個, 3 個のはず", got)
	}
}

// 保存して読み込んでも、スクリプトの並び順は変わらない（#154 HC19）
func TestExportProject_ScriptsKeepOrder(t *testing.T) {
	svc := newTestService(t)
	names := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	for _, n := range names {
		if _, err := svc.CreateScript(n, "1", 100); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 5; i++ {
		if err := svc.ImportProject(roundTripJSON(t, svc.ExportProject())); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, sc := range svc.GetScripts() {
		got = append(got, sc.Name)
	}
	if strings.Join(got, ",") != strings.Join(names, ",") {
		t.Errorf("並び順 = %v, %v のままにしてほしい", got, names)
	}
}

// 読み込めないプロジェクト（この版が知らないプロトコルのサーバーがあるなど）は、
// いまの状態を何も変えずに断る（#154 HC10・PCP3）。以前は、先に全部消してから途中で止まった
func TestImportProject_FailureKeepsCurrentState(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.CreateVariable("keep", "INT", 7); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateScript("keep-script", "1", 100); err != nil {
		t.Fatal(err)
	}
	before := svc.ExportProject()

	data := svc.ExportProject()
	data.Variables = []*VariableDTO{{ID: "x", Name: "new", DataType: "INT", Value: 1}}
	data.Scripts = nil
	data.Servers = append(data.Servers, ServerSnapshotDTO{ProtocolType: "future-proto"})

	err := svc.ImportProject(roundTripJSON(t, data))
	if err == nil || !strings.Contains(err.Error(), "future-proto") {
		t.Fatalf("err = %v, 知らないプロトコルを挙げて断ってほしい", err)
	}
	after := svc.ExportProject()
	if a, b := projectJSON(t, before), projectJSON(t, after); a != b {
		t.Errorf("断った読み込みで状態が変わった\nbefore: %s\nafter:  %s", a, b)
	}
}

// 読めない変数は読み飛ばすが、黙らずにアプリ全体のログに出す
func TestImportProject_LogsSkippedVariables(t *testing.T) {
	svc := newTestService(t)
	data := svc.ExportProject()
	data.Variables = []*VariableDTO{
		{ID: "a", Name: "ok", DataType: "INT", Value: 1},
		{ID: "b", Name: "future", DataType: "WSTRING[10]", Value: ""},
	}
	if err := svc.ImportProject(roundTripJSON(t, data)); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range svc.GetAppLogs() {
		if strings.Contains(e.Message, "future") && e.Level == "warn" {
			found = true
		}
	}
	if !found {
		t.Error("読み飛ばした変数 future が、アプリ全体のログに警告として出ていない")
	}
}

// 値だけが読めない変数（配列の要素が型に収まらないなど）は、変数とマッピングを残して既定値にし、ログに出す。
// 初期値の誤りをエラーにした（#154 HC11）ので、読み込みでは変数ごと消さないようにする
func TestImportProject_UnreadableValueFallsBackToDefault(t *testing.T) {
	svc := newTestService(t)
	data := svc.ExportProject()
	data.Variables = []*VariableDTO{
		{ID: "a", Name: "arr", DataType: "ARRAY[0..1] OF INT", Value: []interface{}{1, 70000}},
	}
	if err := svc.ImportProject(roundTripJSON(t, data)); err != nil {
		t.Fatal(err)
	}
	v, err := svc.GetVariableStore().GetVariableByName("arr")
	if err != nil {
		t.Fatalf("変数が読み飛ばされた: %v", err)
	}
	if arr := v.Value.([]interface{}); arr[0] != int16(0) || arr[1] != int16(0) {
		t.Errorf("値 = %v, 既定値にしてほしい", arr)
	}
	found := false
	for _, e := range svc.GetAppLogs() {
		if strings.Contains(e.Message, "arr") && e.Level == "warn" {
			found = true
		}
	}
	if !found {
		t.Error("値を既定値にしたことが、アプリ全体のログに出ていない")
	}
}

func roundTripJSON(t *testing.T, data *ProjectDataDTO) *ProjectDataDTO {
	t.Helper()
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	var out ProjectDataDTO
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return &out
}

// projectJSON は、比べられる形にしたプロジェクト（変数の ID は作り直されるので消す）
func projectJSON(t *testing.T, data *ProjectDataDTO) string {
	t.Helper()
	for _, v := range data.Variables {
		v.ID = ""
	}
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
