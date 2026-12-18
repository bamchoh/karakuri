package adapter

import (
	"testing"
	"time"

	"karakuri/internal/domain/variable"
)

// 機器の内容に、変数の値では作り直せないもの（9999 年を超える DATE・BOOL のワードの 2・シグナリング NaN・
// STRING の NUL のあとの文字）があるとき、変数の名前を変える・同じマッピングを保存し直すなど、値を変えない通知では、
// 機器に書かない（以前は、変数の値から作り直した内容を書き込み未反映にして、機器の本当の値を上書きした。#155 で見つけた）
func TestDeviceSync_DoesNotWriteBackUnrepresentableRead(t *testing.T) {
	cases := []struct {
		name  string
		dt    variable.DataType
		value interface{}
		words []uint16
	}{
		{"9999 年を超える DATE", variable.TypeDATE, "D#1970-01-01", []uint16{1, 0, 0, 0}},
		{"BOOL のワードの 2", variable.TypeBOOL, false, []uint16{2}},
		{"REAL のシグナリング NaN", variable.TypeREAL, float32(0), []uint16{0x7F81, 0}},
		{"STRING の NUL のあとの文字", "STRING[4]", "", []uint16{0x4100, 0x4242}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newSyncFixture(t)
			v := f.variable("v", c.dt, c.value, "holding", 0)
			for _, b := range f.sync.PlanReads() {
				f.sync.ApplyRead(b, c.words, nil, time.Now())
			}
			if f.status(v.ID).State != SyncStateOK {
				t.Fatalf("読めていない: %+v", f.status(v.ID))
			}

			if _, err := f.store.UpdateMetadata(v.ID, "renamed", c.dt); err != nil {
				t.Fatal(err)
			}
			mappings := f.store.GetMappings(v.ID)
			if err := f.store.SetMappings(v.ID, mappings); err != nil {
				t.Fatal(err)
			}
			if pw := f.sync.PendingWrites(); len(pw) != 0 {
				t.Fatalf("値を変えていないのに機器に書こうとする: %+v（機器は %04X）", pw, c.words)
			}

			// 値を変えたら書く
			if err := f.store.UpdateValue(v.ID, c.value); err != nil {
				t.Fatal(err)
			}
			if len(f.sync.PendingWrites()) != 1 {
				t.Fatalf("値を変えたのに書かない: %+v", f.sync.PendingWrites())
			}
		})
	}
}
