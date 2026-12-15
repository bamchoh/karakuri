package application

import (
	"testing"
	"time"
)

// 周期が 0 以下のスクリプトは、作れない・保存できない（開始するとアプリが落ちていた。#154 HC9）
func TestScript_RejectsNonPositiveInterval(t *testing.T) {
	svc := newTestService(t)
	for _, ms := range []int{0, -100} {
		if _, err := svc.CreateScript("s", "1", ms); err == nil {
			t.Errorf("CreateScript(%d ms) がエラーにならない", ms)
		}
	}
	sc, err := svc.CreateScript("s", "1", 100)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateScript(sc.ID, "s", "1", 0); err == nil {
		t.Error("UpdateScript(0 ms) がエラーにならない")
	}
	got, err := svc.GetScript(sc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.IntervalMs != 100 {
		t.Errorf("断った保存で周期が変わった: %d", got.IntervalMs)
	}
}

// プロジェクトファイルの周期が 0 以下なら、既定の周期で読み込み、開始しても落ちない
func TestImportProject_NonPositiveScriptInterval(t *testing.T) {
	svc := newTestService(t)
	data := svc.ExportProject()
	data.Scripts = []*ScriptDTO{{ID: "s1", Name: "zero", Code: "1", IntervalMs: 0}}
	if err := svc.ImportProject(data); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetScript("s1")
	if err != nil {
		t.Fatal(err)
	}
	if got.IntervalMs != int(defaultScriptInterval/time.Millisecond) {
		t.Errorf("周期 = %d ms, 既定の周期にしてほしい", got.IntervalMs)
	}
	if err := svc.StartScript("s1"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	_ = svc.StopScript("s1")
}
