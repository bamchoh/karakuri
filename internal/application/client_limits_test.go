package application

import (
	"fmt"
	"testing"
)

// 画面は、ホストが返す上限で入力を確かめる（上限を画面とホストの 2 か所に書かない。#154 MD15）。
// 返す上限と、実際に受け付ける範囲が同じであること
func TestClientLimits_MatchWhatIsAccepted(t *testing.T) {
	svc, _ := newClientTestService(t)
	c, _ := svc.AddClient("fake-client", "PLC", nil)

	p, err := svc.GetClientPolling(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	l := p.Limits
	if l.MinIntervalMs == 0 || l.MaxIntervalMs == 0 || l.MaxItems == 0 || l.MinFailThreshold == 0 || l.MaxFailThreshold == 0 {
		t.Fatalf("ポーリングの上限が空: %+v", l)
	}
	for _, c2 := range []struct {
		ms int
		ok bool
	}{{l.MinIntervalMs, true}, {l.MaxIntervalMs, true}, {l.MinIntervalMs - 1, false}, {l.MaxIntervalMs + 1, false}} {
		if err := svc.SetClientPollInterval(c.ID, c2.ms); (err == nil) != c2.ok {
			t.Errorf("周期 %d: %v", c2.ms, err)
		}
	}
	for _, c2 := range []struct {
		n  int
		ok bool
	}{{l.MinFailThreshold, true}, {l.MaxFailThreshold, true}, {l.MinFailThreshold - 1, false}, {l.MaxFailThreshold + 1, false}} {
		if err := svc.SetClientFailThreshold(c.ID, c2.n); (err == nil) != c2.ok {
			t.Errorf("失敗の回数 %d: %v", c2.n, err)
		}
	}
	for i := 0; i < l.MaxItems; i++ {
		if _, err := svc.AddClientPollItem(c.ID, "echo", map[string]interface{}{"data": "X"}, ""); err != nil {
			t.Fatalf("%d 個目: %v", i+1, err)
		}
	}
	if _, err := svc.AddClientPollItem(c.ID, "echo", map[string]interface{}{"data": "X"}, ""); err == nil {
		t.Errorf("%d 個を超えて足せた", l.MaxItems)
	}

	s, err := svc.GetClientSubscription(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	sl := s.Limits
	if sl.MinIntervalMs == 0 || sl.MaxIntervalMs == 0 || sl.MaxItems == 0 {
		t.Fatalf("サブスクリプションの上限が空: %+v", sl)
	}
	for _, c2 := range []struct {
		ms int
		ok bool
	}{{sl.MinIntervalMs, true}, {sl.MaxIntervalMs, true}, {sl.MinIntervalMs - 1, false}, {sl.MaxIntervalMs + 1, false}} {
		if err := svc.SetClientSubscriptionInterval(c.ID, c2.ms); (err == nil) != c2.ok {
			t.Errorf("通知の間隔 %d: %v", c2.ms, err)
		}
	}
	for i := 0; i < sl.MaxItems; i++ {
		if _, err := svc.AddClientSubscriptionItems(c.ID, map[string]interface{}{"keys": fmt.Sprintf("k%d", i)}); err != nil {
			t.Fatalf("監視項目 %d 個目: %v", i+1, err)
		}
	}
	if _, err := svc.AddClientSubscriptionItems(c.ID, map[string]interface{}{"keys": "over"}); err == nil {
		t.Errorf("監視項目が %d 個を超えて足せた", sl.MaxItems)
	}
}
