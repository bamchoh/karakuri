package serialport

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"karakuri/internal/domain/protocol"
)

// Conn は、最初の送受信でポートを開き、f が閉じるように言うまで開いたまま使い回す
func TestConn_OpensOnceAndClosesWhenAsked(t *testing.T) {
	line := NewLine()
	c := NewConn(Config{Port: "COM9"}, line.Opener(0))
	if c.Connected() {
		t.Fatal("作っただけで開いている")
	}
	var opened []bool
	for _, closePort := range []bool{false, false, true, false} {
		if err := c.Exchange(func(_ Port, o bool) bool { opened = append(opened, o); return closePort }); err != nil {
			t.Fatal(err)
		}
	}
	// 3 回目で閉じたので、4 回目は開き直す
	if want := []bool{true, false, false, true}; fmt.Sprint(opened) != fmt.Sprint(want) {
		t.Errorf("開いたかどうか = %v、want %v", opened, want)
	}
	if got := line.Opens(0); got != 2 {
		t.Errorf("開いた回数 = %d、want 2", got)
	}
	if !c.Connected() {
		t.Error("開いているのに Connected() が false")
	}
	_ = c.Close()
	if c.Connected() {
		t.Error("閉じたのに Connected() が true")
	}
}

// 開けなければ、f を呼ばずに、ポートの名前を入れた文を返す
func TestConn_OpenError(t *testing.T) {
	c := NewConn(Config{Port: "COM9"}, func(Config) (Port, error) { return nil, errors.New("busy") })
	called := false
	err := c.Exchange(func(Port, bool) bool { called = true; return false })
	if err == nil || called || !strings.Contains(err.Error(), "COM9 を開けませんでした") {
		t.Fatalf("err = %v, called = %v", err, called)
	}
	if c.Connected() {
		t.Error("開けなかったのに Connected() が true")
	}
}

// Wait は、届かないまま期限が過ぎたらタイムアウト（途中まで届いていれば、その文）、取り消されたらエラーにする
func TestWait_TimeoutAndCancel(t *testing.T) {
	line := NewLine()
	c := NewConn(Config{Port: "COM9"}, line.Opener(0))
	_ = c.Exchange(func(port Port, _ bool) bool {
		buf := make([]byte, 16)
		w := c.NewWait(context.Background(), port, time.Now(), 30*time.Millisecond)
		for {
			_, status, msg, ok := w.Read(buf, 10*time.Millisecond, false)
			if !ok {
				if status != protocol.CommandTimeout || msg != "30 ms 以内に応答がありませんでした" {
					t.Errorf("status = %v, msg = %q", status, msg)
				}
				break
			}
		}
		if _, _, msg, _ := w.Read(buf, 10*time.Millisecond, true); msg != "応答の途中でタイムアウトしました" {
			t.Errorf("途中まで届いたときの文 = %q", msg)
		}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, status, msg, ok := c.NewWait(ctx, port, time.Now(), time.Second).Read(buf, 10*time.Millisecond, false); ok || status != protocol.CommandError || msg != "取り消されました" {
			t.Errorf("取り消し: ok = %v, status = %v, msg = %q", ok, status, msg)
		}
		return false
	})
}
