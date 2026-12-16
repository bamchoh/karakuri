package serialport

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"karakuri/internal/domain/protocol"
)

// シリアルのクライアント（Modbus RTU / ASCII・FINS の Host Link・MC プロトコル（シリアル））で共通の、
// ポートの開け閉めと応答の待ち方。フレームの形と応答の終わりの見分け方は、プロトコルが受け持つ。

// Conn は、クライアントのポート。最初の送信で開き、失敗したら閉じる（次の送信で開き直す）。
// 閉じると、遅れて届いた応答や途中のバイトが捨てられるので、次の応答と取り違えない
type Conn struct {
	config Config
	open   Opener

	mu        sync.Mutex // 送受信を 1 つずつにする。port を守る
	port      Port
	connected atomic.Bool
}

// NewConn は、ポートを開かずに Conn を作る。open が nil なら実際のシリアルポートを開く
func NewConn(config Config, open Opener) *Conn {
	if open == nil {
		open = Open
	}
	return &Conn{config: config, open: open}
}

// PortName は、ポートの名前（COM1 など。利用者に見せる文に使う）
func (c *Conn) PortName() string { return c.config.Port }

// Connected は、ポートを開いているかどうかを返す
func (c *Conn) Connected() bool { return c.connected.Load() }

// Close は、ポートを閉じる（送受信の途中なら、終わるのを待つ）
func (c *Conn) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closeLocked()
	return nil
}

func (c *Conn) closeLocked() {
	if c.port != nil {
		_ = c.port.Close()
		c.port = nil
	}
	c.connected.Store(false)
}

// Exchange は、1 回の送受信 f を、ほかの送受信と重ならないように行う。
// ポートを開いていなければ開いてから呼ぶ（opened は、いま開いたかどうか）。f が true を返したら、ポートを閉じる。
// ポートを開けなければ f を呼ばずに、利用者に見せる文の error を返す
func (c *Conn) Exchange(f func(port Port, opened bool) (closePort bool)) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	opened := false
	if c.port == nil {
		port, err := c.open(c.config)
		if err != nil {
			c.connected.Store(false)
			return fmt.Errorf("%s を開けませんでした: %v", c.config.Port, err)
		}
		c.port = port
		c.connected.Store(true)
		opened = true
	}
	if f(c.port, opened) {
		c.closeLocked()
	}
	return nil
}

// WriteError は、送信に失敗したときの、利用者に見せる文
func (c *Conn) WriteError(err error) string {
	return fmt.Sprintf("%s に送信できませんでした: %v", c.config.Port, err)
}

// Wait は、応答を待つ間の読み取り。取り消し・期限切れ・ポートのエラーを、送信の結果の状態と文にする
type Wait struct {
	ctx      context.Context
	port     Port
	portName string
	deadline time.Time
	timeout  time.Duration
}

// NewWait は、start から timeout（ctx の期限が先なら、そこ）までの Wait を作る
func (c *Conn) NewWait(ctx context.Context, port Port, start time.Time, timeout time.Duration) Wait {
	deadline := start.Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	return Wait{ctx: ctx, port: port, portName: c.config.Port, deadline: deadline, timeout: timeout}
}

// Read は、最長で slice だけ待って、届いたバイトを buf に読む（何も届かなければ n = 0）。
// got は、応答のバイトをもう受け取っているか（期限が過ぎたときの文を変える）。
// 取り消された・期限が過ぎた・ポートが使えなくなったときは、ok = false と、結果の状態と文を返す
func (w Wait) Read(buf []byte, slice time.Duration, got bool) (n int, status protocol.CommandStatus, msg string, ok bool) {
	if w.ctx.Err() != nil {
		return 0, protocol.CommandError, "取り消されました", false
	}
	remaining := time.Until(w.deadline)
	if remaining <= 0 {
		if got {
			return 0, protocol.CommandTimeout, "応答の途中でタイムアウトしました", false
		}
		return 0, protocol.CommandTimeout, fmt.Sprintf("%d ms 以内に応答がありませんでした", w.timeout.Milliseconds()), false
	}
	_ = w.port.SetReadTimeout(max(min(remaining, slice), time.Millisecond))
	n, err := w.port.Read(buf)
	if err != nil {
		return 0, protocol.CommandError, fmt.Sprintf("%s が使えなくなりました: %v", w.portName, err), false
	}
	return n, protocol.CommandOK, "", true
}
