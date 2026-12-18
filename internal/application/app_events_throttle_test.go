package application

import (
	"sync/atomic"
	"testing"
	"time"
)

// 値の変化の知らせの間引き（variableChangeListener）: 最初の変化はすぐ送り、間隔の間の変化はまとめて 1 回にし、
// 変化が止まったら送るのをやめる。タイマーは 1 時間にして、満了（onTimer）はテストから呼ぶ（時間に頼らない）。
// 以前は、この経路を通るテストがなかった（作成・削除は notifyVariablesChanged を直接呼ぶため。#157）
func TestVariableChangeListener_Throttles(t *testing.T) {
	var sent atomic.Int32
	l := newVariableChangeListener(func() { sent.Add(1) }, time.Hour)
	t.Cleanup(func() {
		l.mu.Lock()
		if l.timer != nil {
			l.timer.Stop()
		}
		l.mu.Unlock()
	})

	// 最初の変化は、すぐ送る
	l.OnVariableChanged(nil, nil)
	waitFor(t, "最初の知らせ", func() bool { return sent.Load() == 1 })

	// 間隔の間の変化は、送らずに覚えておく
	for range 100 {
		l.OnVariableChanged(nil, nil)
	}
	if n := sent.Load(); n != 1 {
		t.Fatalf("間隔の間に %d 回送った（1 回のはず）", n)
	}

	// 間隔が終わったら、覚えていた変化をまとめて 1 回送り、次の間隔を始める
	l.onTimer()
	if n := sent.Load(); n != 2 {
		t.Fatalf("間隔の終わりに送った数 %d（合わせて 2 のはず）", n)
	}
	l.mu.Lock()
	running := l.timer != nil
	l.mu.Unlock()
	if !running {
		t.Fatal("送ったあとに、次の間隔を始めていない")
	}

	// 変化のない間隔が終わったら、送らずに止まる
	l.onTimer()
	if n := sent.Load(); n != 2 {
		t.Fatalf("変化がないのに送った（%d 回）", n)
	}
	l.mu.Lock()
	stopped := l.timer == nil
	l.mu.Unlock()
	if !stopped {
		t.Fatal("変化がないのに、間隔を続けている")
	}

	// 止まったあとの変化は、またすぐ送る
	l.OnVariableChanged(nil, nil)
	waitFor(t, "止まったあとの知らせ", func() bool { return sent.Load() == 3 })
}

// レジスタに書かれて変数が変わると（変数ストアのリスナーを通る経路）、変わった値の一覧が画面に届く
func TestAppStateEmitter_VariableChangedByRegisterWrite(t *testing.T) {
	svc := newTestService(t)
	e := &listEmitter{}
	svc.SetAppStateEmitter(e)

	v, err := svc.CreateVariable("Speed", "INT", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateVariableMappings(v.ID, []ProtocolMappingDTO{
		{ProtocolType: "modbus-tcp", MemoryArea: "holdingRegisters", Address: 10, Endianness: "big", ByteOrder: "big"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.WriteWord("modbus-tcp", "holdingRegisters", 10, 1234); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "書いた値の一覧", func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		if len(e.variables) == 0 {
			return false
		}
		last := e.variables[len(e.variables)-1]
		return len(last) == 1 && last[0].Value == int16(1234)
	})
}
