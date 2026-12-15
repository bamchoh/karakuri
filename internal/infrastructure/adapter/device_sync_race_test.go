package adapter

import (
	"testing"
	"time"

	"karakuri/internal/domain/variable"
)

// 機器へ送っている間に変数を元の値へ戻したら、戻した値を送り直す（#154 CL1）。
// 以前は、戻した時点で「書かなくてよい」にして、送った値が機器に残り、変数と食い違ったまま「正常」と出た
func TestDeviceSync_RevertedWhileWriting(t *testing.T) {
	f := newSyncFixture(t)
	v := f.variable("v", variable.TypeINT, int16(0), "holding", 0)
	block := ReadBlock{Area: "holding", Count: 1}
	f.sync.ApplyRead(block, []uint16{5}, nil, time.Now())

	_ = f.store.UpdateValue(v.ID, int16(6))
	w := f.sync.PendingWrites()[0] // 6 を送り始める
	_ = f.store.UpdateValue(v.ID, int16(5))
	f.sync.WriteDone(w) // 機器は 6 になった

	next := f.sync.PendingWrites()
	if len(next) != 1 || next[0].Image.Words[0] != 5 {
		t.Fatalf("戻した値 5 を送り直してほしい: %+v", next)
	}
	if !f.status(v.ID).WritePending {
		t.Error("書き込み未反映のはず")
	}
	f.sync.WriteDone(next[0])
	f.sync.ApplyRead(block, []uint16{5}, nil, time.Now())
	if got := f.value(v.ID); got != int16(5) {
		t.Errorf("変数 = %v", got)
	}
}

// 読み取った値を変数に入れる直前に、ほかから変数が書かれても、その値を失わない（#154 CL2）。
// 以前は、読み取った値で上書きし、書かれた値は機器にだけ送られて、変数と食い違ったまま残った
func TestDeviceSync_WriteDuringApplyRead(t *testing.T) {
	f := newSyncFixture(t)
	v := f.variable("v", variable.TypeINT, int16(0), "holding", 0)
	block := ReadBlock{Area: "holding", Count: 1}
	f.sync.ApplyRead(block, []uint16{5}, nil, time.Now())

	f.sync.beforeApplyUpdates = func() {
		_ = f.store.UpdateValue(v.ID, int16(9)) // 画面・スクリプトからの書き込み
	}
	f.sync.ApplyRead(block, []uint16{7}, nil, time.Now()) // 機器の側で 7 に変わった
	f.sync.beforeApplyUpdates = nil

	if got := f.value(v.ID); got != int16(9) {
		t.Fatalf("変数 = %v, あとから書かれた 9 を残してほしい", got)
	}
	w := f.sync.PendingWrites()
	if len(w) != 1 || w[0].Image.Words[0] != 9 {
		t.Fatalf("9 を機器へ送ってほしい: %+v", w)
	}
	f.sync.WriteDone(w[0])
	f.sync.ApplyRead(block, []uint16{9}, nil, time.Now())
	if got := f.value(v.ID); got != int16(9) {
		t.Errorf("変数 = %v", got)
	}
}

// 構造体型のフィールドの順を変えたら、機器から読み直すまで書かない（「機器が先」。#154 CL3）。
// 以前は、型の名前とワード数が同じなら作り直さず、新しい並びの値をすぐ機器へ書いた
func TestDeviceSync_StructLayoutChangeRereadsFirst(t *testing.T) {
	f := newSyncFixture(t)
	st, err := variable.NewStructTypeDef("S", []variable.StructField{
		{Name: "a", DataType: variable.TypeINT},
		{Name: "b", DataType: variable.TypeINT},
	}, f.store.TypeResolver())
	if err != nil {
		t.Fatal(err)
	}
	f.store.RegisterStructType(st)
	v := f.variable("s", variable.DataType("S"), nil, "holding", 0)
	block := ReadBlock{Area: "holding", Count: 2}
	f.sync.ApplyRead(block, []uint16{1, 2}, nil, time.Now())

	if _, err := f.store.UpdateStructType("S", []variable.StructField{
		{Name: "b", DataType: variable.TypeINT},
		{Name: "a", DataType: variable.TypeINT},
	}); err != nil {
		t.Fatal(err)
	}
	if w := f.sync.PendingWrites(); len(w) != 0 {
		t.Fatalf("読み直す前に書いている: %+v", w)
	}
	_ = f.store.UpdateFieldValue(v.ID, "a", int16(10))
	if w := f.sync.PendingWrites(); len(w) != 0 {
		t.Fatalf("読み直す前に書いている: %+v", w)
	}
	// 読み直せば、新しい並びで読む
	f.sync.ApplyRead(block, []uint16{3, 4}, nil, time.Now())
	got := f.value(v.ID).(map[string]interface{})
	if got["b"] != int16(3) || got["a"] != int16(4) {
		t.Errorf("読み直した値 = %v", got)
	}
}
