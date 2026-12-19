package scripting

import (
	"strings"
	"testing"
	"time"

	"karakuri/internal/domain/script"
	"karakuri/internal/domain/variable"
)

// counterValue は変数 N の値を返す
func counterValue(t *testing.T, vs *variable.VariableStore) int32 {
	t.Helper()
	v, err := vs.GetVariableByName("N")
	if err != nil {
		t.Fatal(err)
	}
	return v.Value.(int32)
}

// 無限ループのスクリプトも、停止したら止まる（以前は停止しても動き続け、1 コアを使い続けた。#154 HC8）
func TestScriptEngine_StopInterruptsInfiniteLoop(t *testing.T) {
	stops := map[string]func(e *ScriptEngine){
		"StopScript": func(e *ScriptEngine) { _ = e.StopScript("loop") },
		"StopAll":    func(e *ScriptEngine) { e.StopAll() },
	}
	for name, stop := range stops {
		t.Run(name, func(t *testing.T) {
			engine, vs := newTestEngine()
			if _, err := vs.CreateVariable("N", variable.TypeDINT, int32(0)); err != nil {
				t.Fatal(err)
			}
			s := script.NewScript("loop", "loop", `var i = 0; while (true) { vars.N = i++ % 1000000; }`, 10*time.Millisecond, 0)
			if err := engine.StartScript(s); err != nil {
				t.Fatal(err)
			}
			waitUntil(t, func() bool { return counterValue(t, vs) != 0 })

			stop(engine)
			time.Sleep(100 * time.Millisecond)
			before := counterValue(t, vs)
			time.Sleep(200 * time.Millisecond)
			if after := counterValue(t, vs); after != before {
				t.Errorf("停止したあとも変数が変わり続けた: %d → %d", before, after)
			}
		})
	}
}

// 実行中のスクリプトを、開始し直す（保存し直す）と、前の実行は止まる（並んで走らない）
func TestScriptEngine_RestartInterruptsPreviousRun(t *testing.T) {
	engine, vs := newTestEngine()
	if _, err := vs.CreateVariable("N", variable.TypeDINT, int32(0)); err != nil {
		t.Fatal(err)
	}
	old := script.NewScript("s", "s", `while (true) { vars.N = 1; }`, 10*time.Millisecond, 0)
	if err := engine.StartScript(old); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { return counterValue(t, vs) == 1 })

	// 新しいコードは、1 回だけ 2 を書いて終わる
	next := script.NewScript("s", "s", `vars.N = 2;`, time.Hour, 0)
	if err := engine.StartScript(next); err != nil {
		t.Fatal(err)
	}
	if err := vs.UpdateValue(mustID(t, vs, "N"), int32(2)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if got := counterValue(t, vs); got != 2 {
		t.Errorf("前の実行が動き続けている: N = %d", got)
	}
	engine.StopAll()
}

// 「1 回実行」は、無限ループでも時間の上限で戻り、理由をエラーで返す
func TestScriptEngine_RunOnceTimesOut(t *testing.T) {
	saved := runOnceTimeout
	runOnceTimeout = 200 * time.Millisecond
	defer func() { runOnceTimeout = saved }()

	engine, _ := newTestEngine()
	done := make(chan error, 1)
	go func() {
		_, err := engine.RunOnce(`while (true) {}`)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "打ち切りました") {
			t.Errorf("err = %v, 時間の上限で打ち切ったことを返してほしい", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("RunOnce が戻らない")
	}
}

// 周期が 0 以下のスクリプトは、開始できない（以前はゴルーチンの中で panic して、アプリが落ちた。#154 HC9）
func TestScriptEngine_StartScriptRejectsNonPositiveInterval(t *testing.T) {
	engine, _ := newTestEngine()
	for _, d := range []time.Duration{0, -time.Second} {
		s := script.NewScript("s", "s", `1`, d, 0)
		err := engine.StartScript(s)
		if err == nil {
			t.Errorf("interval %v: 開始できてしまった", d)
		}
		if engine.IsRunning("s") {
			t.Errorf("interval %v: 実行中になっている", d)
		}
	}
	time.Sleep(50 * time.Millisecond) // panic するならここまでに落ちる
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("待っている状態にならない")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// valueOf は、変数のいまの値
func valueOf(t *testing.T, vs *variable.VariableStore, name string) interface{} {
	t.Helper()
	v, err := vs.GetVariableByName(name)
	if err != nil {
		t.Fatal(err)
	}
	return v.Value
}

func mustID(t *testing.T, vs *variable.VariableStore, name string) string {
	t.Helper()
	v, err := vs.GetVariableByName(name)
	if err != nil {
		t.Fatal(err)
	}
	return v.ID
}
