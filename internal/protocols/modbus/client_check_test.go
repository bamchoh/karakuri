package modbus

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	"karakuri/internal/domain/protocol"
)

// 応答の UnitID が送ったものと違えば、ほかの機器の応答として使わない（#154 CL7）
func TestTCPClient_RejectsOtherUnitID(t *testing.T) {
	srv := newFakeServer(t, func(frame []byte) [][]byte {
		out := reply(frame, binary.BigEndian.Uint16(frame), []byte{0x03, 0x02, 0x12, 0x34})
		out[6] = frame[6] + 1
		return [][]byte{out}
	})
	c := srv.client(t, 1000)
	res := c.Send(context.Background(), []byte{0x03, 0x00, 0x00, 0x00, 0x01})
	if res.Status != protocol.CommandError {
		t.Fatalf("status=%s（UnitID の違う応答は error のはず）", res.Status)
	}
}

// 書き込みの正常の応答が、リクエストのアドレス・値（個数）と違えば、書けたことにしない（#154 CL7）
func TestDecodeResponse_WriteEchoMustMatch(t *testing.T) {
	cases := []struct {
		name     string
		req, res []byte
		want     protocol.CommandStatus
	}{
		{"FC06 同じ", []byte{0x06, 0x00, 0x10, 0x12, 0x34}, []byte{0x06, 0x00, 0x10, 0x12, 0x34}, protocol.CommandOK},
		{"FC06 値が違う", []byte{0x06, 0x00, 0x10, 0x12, 0x34}, []byte{0x06, 0x00, 0x10, 0x00, 0x00}, protocol.CommandError},
		{"FC06 アドレスが違う", []byte{0x06, 0x00, 0x10, 0x12, 0x34}, []byte{0x06, 0x00, 0x11, 0x12, 0x34}, protocol.CommandError},
		{"FC05 値が違う", []byte{0x05, 0x00, 0x03, 0xFF, 0x00}, []byte{0x05, 0x00, 0x03, 0x00, 0x00}, protocol.CommandError},
		{"FC16 同じ", []byte{0x10, 0x00, 0x10, 0x00, 0x02, 0x04, 0, 1, 0, 2}, []byte{0x10, 0x00, 0x10, 0x00, 0x02}, protocol.CommandOK},
		{"FC16 個数が違う", []byte{0x10, 0x00, 0x10, 0x00, 0x02, 0x04, 0, 1, 0, 2}, []byte{0x10, 0x00, 0x10, 0x00, 0x01}, protocol.CommandError},
		{"FC15 開始が違う", []byte{0x0F, 0x00, 0x10, 0x00, 0x03, 0x01, 0x05}, []byte{0x0F, 0x00, 0x00, 0x00, 0x03}, protocol.CommandError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if st, _, msg := decodeResponse(c.req, c.res); st != c.want {
				t.Errorf("status=%s（%s）, want %s", st, msg, c.want)
			}
		})
	}
}

// 相手が接続を閉じたら、次に送る前でも「つながっていない」と答える（#154 U17）。
// 以前は、次に送るまで Connected が true のままで、画面に「接続中」と出続けた
func TestTCPClient_ConnectedNoticesPeerClose(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		frame := make([]byte, 12)
		if _, err := io.ReadFull(conn, frame); err == nil {
			_, _ = conn.Write(reply(frame, binary.BigEndian.Uint16(frame), []byte{0x03, 0x02, 0x00, 0x01}))
		}
		conn.Close() // サーバーを止めた
	}()
	c, err := (&TCPClientFactory{}).NewClient(map[string]interface{}{
		"host": "127.0.0.1", "port": ln.Addr().(*net.TCPAddr).Port, "unitId": 1, "timeoutMs": 1000,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if res := c.Send(context.Background(), []byte{0x03, 0x00, 0x00, 0x00, 0x01}); res.Status != protocol.CommandOK {
		t.Fatalf("status=%s err=%s", res.Status, res.Error)
	}
	deadline := time.Now().Add(2 * time.Second)
	for c.Connected() {
		if time.Now().After(deadline) {
			t.Fatal("相手が閉じたのに、つながっていると答え続ける")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// 相手が閉じていなければ、のぞいても接続を閉じない（つながったまま）
func TestTCPClient_ConnectedKeepsLiveConnection(t *testing.T) {
	srv := newFakeServer(t, func(frame []byte) [][]byte {
		return [][]byte{reply(frame, binary.BigEndian.Uint16(frame), []byte{0x03, 0x02, 0x00, 0x01})}
	})
	c := srv.client(t, 1000)
	for i := 0; i < 3; i++ {
		if res := c.Send(context.Background(), []byte{0x03, 0x00, 0x00, 0x00, 0x01}); res.Status != protocol.CommandOK {
			t.Fatalf("%d 回目: status=%s err=%s", i, res.Status, res.Error)
		}
		for j := 0; j < 5; j++ {
			if !c.Connected() {
				t.Fatalf("%d 回目: つながっているのに、つながっていないと答えた", i)
			}
		}
	}
}
