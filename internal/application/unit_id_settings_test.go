package application

import (
	"reflect"
	"strings"
	"testing"
)

// UnitID の一括設定は、プロトコルの範囲（フェイクは 1〜247）の外を断り、何も変えない。
// 以前は uint8 に黙って変えていて、300 は 44、-1 は 255 になった（#154 MD17 で、テストのなかった一括設定にテストを足して見つけた）
func TestSetDisabledUnitIDs_Range(t *testing.T) {
	svc := newTestService(t)

	if err := svc.SetDisabledUnitIDs("modbus-tcp", []int{1, 5, 247}); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetDisabledUnitIDs("modbus-tcp"); !reflect.DeepEqual(got, []int{1, 5, 247}) {
		t.Fatalf("設定したあと = %v", got)
	}
	settings := svc.GetUnitIDSettings("modbus-tcp")
	if settings == nil || settings.Min != 1 || settings.Max != 247 || !reflect.DeepEqual(settings.DisabledIDs, []int{1, 5, 247}) {
		t.Fatalf("GetUnitIDSettings = %+v", settings)
	}

	for _, ids := range [][]int{{300}, {-1}, {0}, {248}, {2, 256}} {
		err := svc.SetDisabledUnitIDs("modbus-tcp", ids)
		if err == nil || !strings.Contains(err.Error(), "1〜247") {
			t.Errorf("%v: err = %v", ids, err)
		}
		if got := svc.GetDisabledUnitIDs("modbus-tcp"); !reflect.DeepEqual(got, []int{1, 5, 247}) {
			t.Errorf("%v を断ったあと = %v（変わってはいけない）", ids, got)
		}
	}

	// 空にすると、すべて応答する
	if err := svc.SetDisabledUnitIDs("modbus-tcp", []int{}); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetDisabledUnitIDs("modbus-tcp"); len(got) != 0 {
		t.Errorf("空にしたあと = %v", got)
	}

	if err := svc.SetDisabledUnitIDs("nope", []int{1}); err == nil {
		t.Error("ないサーバーでエラーにならない")
	}
}

func TestSetUnitIDEnabled_Range(t *testing.T) {
	svc := newTestService(t)
	for _, id := range []int{0, 248, 300, -1} {
		if err := svc.SetUnitIDEnabled("modbus-tcp", id, false); err == nil {
			t.Errorf("%d: エラーにならない", id)
		}
	}
	if got := svc.GetDisabledUnitIDs("modbus-tcp"); len(got) != 0 {
		t.Errorf("範囲外を断ったあと = %v", got)
	}
	if err := svc.SetUnitIDEnabled("modbus-tcp", 247, false); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetDisabledUnitIDs("modbus-tcp"); !reflect.DeepEqual(got, []int{247}) {
		t.Errorf("= %v", got)
	}
}

// プロジェクトの範囲外の UnitID は読み飛ばし、警告を出す（ほかの UnitID は読む）
func TestImportProject_UnitIDsOutOfRange(t *testing.T) {
	svc := newTestService(t)
	if err := svc.SetDisabledUnitIDs("modbus-tcp", []int{3}); err != nil {
		t.Fatal(err)
	}
	data := svc.ExportProject()
	data.Servers[0].UnitIDSettings.DisabledIDs = []int{3, 300, 7}
	svc.ClearAppLogs()
	if err := svc.ImportProject(data); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetDisabledUnitIDs("modbus-tcp"); !reflect.DeepEqual(got, []int{3, 7}) {
		t.Errorf("読み込んだあと = %v", got)
	}
	warned := false
	for _, l := range svc.GetAppLogs() {
		if l.Level == "warn" && strings.Contains(l.Message, "300") {
			warned = true
		}
	}
	if !warned {
		t.Errorf("警告がない: %+v", svc.GetAppLogs())
	}
}
