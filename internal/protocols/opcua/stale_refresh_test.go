package opcua

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/bamchoh/uastack/ua"
)

// gatedAccessor は、止めるように頼まれたあとの最初の ReadVariableValue を、読んだところで止める
type gatedAccessor struct {
	*fakeAccessor
	mu      sync.Mutex
	armed   bool
	inRead  chan struct{}
	release chan struct{}
}

func (g *gatedAccessor) ReadVariableValue(id string) (interface{}, error) {
	v, err := g.fakeAccessor.ReadVariableValue(id)
	g.mu.Lock()
	armed := g.armed
	g.armed = false
	g.mu.Unlock()
	if armed {
		close(g.inRead)
		<-g.release
	}
	return v, err
}

// ホストの値をノードに写している間（読んでから SetValue するまで）にクライアントが書いても、
// 書いたあとに読めば、書いた値が読める。以前は、写す処理が読んだ古い値を、書いたあとのノードに上書きし、
// 次の同期（最長 1 秒）まで古い値が見えた（CI の -race で TestServer_ConcurrentSessions がときどき落ちた）
func TestRefresh_DoesNotOverwriteClientWrite(t *testing.T) {
	acc := newFakeAccessor()
	acc.publish("v1", "N", "INT", "readwrite", int16(1))
	g := &gatedAccessor{fakeAccessor: acc, inRead: make(chan struct{}), release: make(chan struct{})}
	srv := NewServer(testConfig(freePort(t)), g)
	if err := srv.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = srv.Stop() })
	c := dialTestClient(t, srv)
	node := ua.NewStringNodeId(srv.nodes.ns, "N")
	ctx := context.Background()

	// 写す処理が、古い値（1）を読んだところで止まる
	g.mu.Lock()
	g.armed = true
	g.mu.Unlock()
	refreshed := make(chan struct{})
	go func() {
		srv.nodes.refresh("v1")
		close(refreshed)
	}()
	<-g.inRead

	// その間に、クライアントが 2 を書く
	written := make(chan error, 1)
	go func() { written <- c.WriteValue(ctx, node, ua.NewVariant(int16(2))) }()
	select {
	case err := <-written: // 直す前は、ここで書き終わる
		if err != nil {
			t.Fatal(err)
		}
		written <- nil
	case <-time.After(300 * time.Millisecond): // 直したあとは、写し終わるまで書き込みが待つ
	}
	close(g.release)
	<-refreshed
	if err := <-written; err != nil {
		t.Fatal(err)
	}

	dv, err := c.ReadValue(ctx, node)
	if err != nil {
		t.Fatal(err)
	}
	if got := dv.Value.Value(); got != int16(2) {
		t.Errorf("書いたあとに読んだ値 = %#v, want 2（写す処理が古い値で上書きした）", got)
	}
}
