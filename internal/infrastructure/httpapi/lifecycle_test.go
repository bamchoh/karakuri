package httpapi

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"karakuri/internal/application"
)

func answers(port int) bool {
	c := http.Client{Timeout: time.Second}
	res, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/openapi.json", port))
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusOK
}

func newLifecycleServer(t *testing.T, port int) *Server {
	t.Helper()
	svc := application.NewPLCService()
	t.Cleanup(svc.Shutdown)
	s := NewServer(svc, port)
	t.Cleanup(func() { _ = s.Shutdown(context.Background()) })
	return s
}

// 使われているポートに変えようとしたら、いまのサーバーを動かしたままエラーにする（#154 PCP4）。
// 以前は先にいまのサーバーを止めたので、API が止まったままになった
func TestRestart_BusyPortKeepsCurrentServer(t *testing.T) {
	port := freePort(t)
	s := newLifecycleServer(t, port)
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	busyPort := busy.Addr().(*net.TCPAddr).Port

	if err := s.Restart(busyPort); err == nil {
		t.Fatal("使われているポートに変えられた")
	}
	if !answers(port) {
		t.Error("変えられなかったのに、いまのポートで答えなくなった")
	}
	if p, running, _ := s.State(); p != port || !running {
		t.Errorf("State = %d, %v, want %d, true", p, running, port)
	}

	// 空いているポートには変えられ、前のポートは閉じる
	next := freePort(t)
	if err := s.Restart(next); err != nil {
		t.Fatal(err)
	}
	if !answers(next) {
		t.Error("新しいポートで答えない")
	}
	if answers(port) {
		t.Error("前のポートで答え続けている")
	}
}

// ほかのアプリがループバックだけで待ち受けているポートは、使えないとする（#154 PCP5）。
// Windows では全部のアドレスでの待ち受けが成功してしまい、localhost への要求はほかのアプリに届いた
func TestStart_LoopbackTakenByOtherIsAnError(t *testing.T) {
	other, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	port := other.Addr().(*net.TCPAddr).Port

	s := newLifecycleServer(t, port)
	if err := s.Start(); err == nil {
		t.Fatal("ほかのアプリが待ち受けているポートで起動できてしまった")
	}
	if p, running, err := s.State(); p != port || running || err == nil {
		t.Errorf("State = %d, %v, %v（止まっていて、理由があるはず）", p, running, err)
	}
	// 起動できなかったあとでも、空いているポートに変えれば動く
	next := freePort(t)
	if err := s.Restart(next); err != nil {
		t.Fatal(err)
	}
	if !answers(next) {
		t.Error("新しいポートで答えない")
	}
}
