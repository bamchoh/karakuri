package application

import (
	"testing"
	"time"

	"karakuri/internal/domain/protocol"
)

// ポーリング中に接続先の設定を変えても、古いクライアントで送らない（#154 CL5）。
// 以前は、1 周の途中で設定を変えると、閉じた古いクライアントで残りの項目を送り、古い接続先へつなぎ直して、その接続が残った
func TestUpdateClient_DuringPollingDoesNotUseOldClient(t *testing.T) {
	svc, f := newClientTestService(t)
	f.SetRespond(func(req []byte) protocol.CommandResult {
		time.Sleep(20 * time.Millisecond)
		return protocol.CommandResult{Status: protocol.CommandOK, Sent: req, Received: req}
	})
	c, err := svc.AddClient("fake-client", "PLC", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"A", "B", "C", "D", "E"} {
		if _, err := svc.AddClientPollItem(c.ID, "echo", map[string]interface{}{"data": d}, ""); err != nil {
			t.Fatal(err)
		}
	}
	_ = svc.SetClientPollInterval(c.ID, 50)
	if err := svc.StartClientPolling(c.ID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.StopClientPolling(c.ID) })

	old := f.CreatedClients()[0]
	time.Sleep(30 * time.Millisecond) // 1 周の途中
	if err := svc.UpdateClient(c.ID, "PLC", map[string]interface{}{"target": "other"}); err != nil {
		t.Fatal(err)
	}
	if old.CloseCount() == 0 {
		t.Fatal("古いクライアントを閉じていない")
	}
	sentAtClose := old.SendCount()
	time.Sleep(200 * time.Millisecond)
	if n := old.SendCount(); n != sentAtClose {
		t.Errorf("閉じたあとに、古いクライアントで %d 回送った", n-sentAtClose)
	}
	p, err := svc.GetClientPolling(c.ID)
	if err != nil || !p.Running {
		t.Fatalf("設定を変えたあとも、ポーリングを続けてほしい: %+v, %v", p, err)
	}
	clients := f.CreatedClients()
	if latest := clients[len(clients)-1]; latest.SendCount() == 0 {
		t.Error("新しいクライアントで送っていない")
	}
}
