package application

import (
	"strings"
	"testing"
	"time"

	"karakuri/internal/infrastructure/adapter"
)

// 隣り合う変数をまとめて読んだ範囲を機器が断っても（1 つが機器にないアドレス）、ほかの変数は読める。
// 断られた変数は、続けて失敗した回数を待たずに理由を出す（#154 CL6）。
// 以前は、まとめた範囲の全部の変数が「通信エラー」になり、例外応答も通信の失敗と同じに数えた
func TestMapping_RefusedAddressDoesNotSpoilNeighbours(t *testing.T) {
	x := newMappingFixture(t)
	x.f.Device.SetWord("words", 10, 111)
	x.f.Device.SetWord("words", 12, 333)
	x.f.Device.SetMissing("words", 11)
	a := x.variable("A", "INT", nil, "words", 10)
	b := x.variable("B", "INT", nil, "words", 11)
	c := x.variable("C", "INT", nil, "words", 12)
	x.start()

	waitFor(t, "A と C が読める", func() bool { return x.value(a) == "111" && x.value(c) == "333" })
	if st := x.status(a); st.State != adapter.SyncStateOK {
		t.Errorf("A の状態 %+v", st)
	}
	waitFor(t, "B が断られた理由を出す", func() bool {
		st := x.status(b)
		return st.State == adapter.SyncStateCommError && strings.Contains(st.Error, "断りました")
	})
}

// タイムアウトしたら、その周の残りの通信をしない（1 周に 1 回だけタイムアウトを待つ。#154 CL8）。
// 以前は、読み取り項目とマッピングの読み取りで、1 周に何度もタイムアウトを待った
func TestPolling_StopsCycleAfterTimeout(t *testing.T) {
	x := newMappingFixture(t)
	x.variable("A", "INT", nil, "words", 10)
	x.variable("B", "INT", nil, "inputWords", 10)
	if _, err := x.svc.AddClientPollItem(x.client.ID, "echo", map[string]interface{}{"data": "P"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := x.svc.SetClientPollInterval(x.client.ID, 3600000); err != nil {
		t.Fatal(err)
	}
	x.f.Device.Down.Store(true)
	x.start()

	waitFor(t, "1 周する", func() bool {
		p, _ := x.svc.GetClientPolling(x.client.ID)
		return p.Cycles >= 1
	})
	time.Sleep(20 * time.Millisecond)
	if n := x.f.CreatedClients()[0].SendCount(); n != 1 {
		t.Errorf("1 周で %d 回送った（タイムアウトした 1 回だけのはず）", n)
	}
	p, _ := x.svc.GetClientPolling(x.client.ID)
	if len(p.Items) != 1 || p.Items[0].Status != "timeout" {
		t.Errorf("読み取り項目 %+v", p.Items)
	}
}
