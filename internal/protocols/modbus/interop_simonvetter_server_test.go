package modbus

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	smodbus "github.com/simonvetter/modbus"

	"karakuri/internal/domain/protocol"
)

// Karakuri のクライアントを、他社製のサーバー（simonvetter/modbus の NewServer）につなぐ（#154 MD9）。
// Karakuri のクライアントは、これまで自分のサーバーと自作のフェイクとしか試していなかった。
// 自分のサーバーと同じ読み違えをしていても、自分同士の試験では見つからない

// memHandler は、simonvetter のサーバーに渡す、メモリを持つだけの受け手
type memHandler struct {
	mu       sync.Mutex
	coils    [100]bool
	inputs   [100]bool
	holding  [100]uint16
	input    [100]uint16
	unitSeen []uint8
}

func (h *memHandler) see(unit uint8, addr, qty uint16) error {
	h.unitSeen = append(h.unitSeen, unit)
	if int(addr)+int(qty) > 100 {
		return smodbus.ErrIllegalDataAddress
	}
	return nil
}

func (h *memHandler) HandleCoils(req *smodbus.CoilsRequest) ([]bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.see(req.UnitId, req.Addr, req.Quantity); err != nil {
		return nil, err
	}
	if req.IsWrite {
		copy(h.coils[req.Addr:], req.Args)
		return nil, nil
	}
	return append([]bool(nil), h.coils[req.Addr:req.Addr+req.Quantity]...), nil
}

func (h *memHandler) HandleDiscreteInputs(req *smodbus.DiscreteInputsRequest) ([]bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.see(req.UnitId, req.Addr, req.Quantity); err != nil {
		return nil, err
	}
	return append([]bool(nil), h.inputs[req.Addr:req.Addr+req.Quantity]...), nil
}

func (h *memHandler) HandleHoldingRegisters(req *smodbus.HoldingRegistersRequest) ([]uint16, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.see(req.UnitId, req.Addr, req.Quantity); err != nil {
		return nil, err
	}
	if req.IsWrite {
		copy(h.holding[req.Addr:], req.Args)
		return nil, nil
	}
	return append([]uint16(nil), h.holding[req.Addr:req.Addr+req.Quantity]...), nil
}

func (h *memHandler) HandleInputRegisters(req *smodbus.InputRegistersRequest) ([]uint16, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.see(req.UnitId, req.Addr, req.Quantity); err != nil {
		return nil, err
	}
	return append([]uint16(nil), h.input[req.Addr:req.Addr+req.Quantity]...), nil
}

func TestInterop_ClientAgainstSimonvetterServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	h := &memHandler{}
	h.inputs[2] = true
	h.input[5] = 0xBEEF
	srv, err := smodbus.NewServer(&smodbus.ServerConfiguration{
		URL:        fmt.Sprintf("tcp://127.0.0.1:%d", port),
		Timeout:    10 * time.Second,
		MaxClients: 4,
	}, h)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Stop() })

	f := &TCPClientFactory{}
	c, err := f.NewClient(map[string]interface{}{"host": "127.0.0.1", "port": port, "unitId": 7, "timeoutMs": 2000})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })

	send := func(cmd string, params map[string]interface{}) protocol.CommandResult {
		t.Helper()
		req, err := f.BuildRequest(cmd, params)
		if err != nil {
			t.Fatalf("FC%s: %v", cmd, err)
		}
		return c.Send(context.Background(), req)
	}
	ok := func(name string, r protocol.CommandResult) []protocol.ResultValue {
		t.Helper()
		if r.Status != protocol.CommandOK {
			t.Fatalf("%s: status = %s, error = %s", name, r.Status, r.Error)
		}
		return r.Values
	}
	words := func(vs []protocol.ResultValue) []uint16 {
		var out []uint16
		for _, v := range vs {
			if v.Word != nil {
				out = append(out, *v.Word)
			}
		}
		return out
	}
	bits := func(vs []protocol.ResultValue) []bool {
		var out []bool
		for _, v := range vs {
			if v.Bit != nil {
				out = append(out, *v.Bit)
			}
		}
		return out
	}

	// 書き込み（FC06・FC16・FC05・FC15）が、相手のメモリに届く
	ok("FC06", send("6", map[string]interface{}{"address": float64(1), "value": "0x1234"}))
	ok("FC16", send("16", map[string]interface{}{"address": float64(10), "values": "1, 2, 65535"}))
	ok("FC05", send("5", map[string]interface{}{"address": float64(3), "value": "on"}))
	ok("FC15", send("15", map[string]interface{}{"address": float64(20), "values": "1,0,1,1,0,0,1,1,1,0"}))
	h.mu.Lock()
	gotHolding := []uint16{h.holding[1], h.holding[10], h.holding[11], h.holding[12]}
	gotCoils := append([]bool{h.coils[3]}, h.coils[20:30]...)
	h.mu.Unlock()
	if fmt.Sprint(gotHolding) != fmt.Sprint([]uint16{0x1234, 1, 2, 65535}) {
		t.Errorf("保持レジスタ = %v", gotHolding)
	}
	if want := []bool{true, true, false, true, true, false, false, true, true, true, false}; fmt.Sprint(gotCoils) != fmt.Sprint(want) {
		t.Errorf("コイル = %v、want %v", gotCoils, want)
	}

	// 読み取り（FC01〜04）を、相手の応答から正しく読む
	if got := words(ok("FC03", send("3", map[string]interface{}{"address": float64(10), "count": float64(3)}))); fmt.Sprint(got) != fmt.Sprint([]uint16{1, 2, 65535}) {
		t.Errorf("FC03 = %v", got)
	}
	if got := words(ok("FC04", send("4", map[string]interface{}{"address": float64(5), "count": float64(1)}))); fmt.Sprint(got) != fmt.Sprint([]uint16{0xBEEF}) {
		t.Errorf("FC04 = %v", got)
	}
	if got := bits(ok("FC01", send("1", map[string]interface{}{"address": float64(20), "count": float64(10)}))); fmt.Sprint(got) != fmt.Sprint([]bool{true, false, true, true, false, false, true, true, true, false}) {
		t.Errorf("FC01 = %v", got)
	}
	if got := bits(ok("FC02", send("2", map[string]interface{}{"address": float64(0), "count": float64(3)}))); fmt.Sprint(got) != fmt.Sprint([]bool{false, false, true}) {
		t.Errorf("FC02 = %v", got)
	}

	// 相手の例外応答は exception（接続は閉じない）
	r := send("3", map[string]interface{}{"address": float64(99), "count": float64(2)})
	if r.Status != protocol.CommandException || !strings.Contains(r.Error, "02") {
		t.Errorf("範囲外: status = %s, error = %q", r.Status, r.Error)
	}
	if !c.Connected() {
		t.Error("例外応答で接続を閉じた")
	}
	ok("例外のあと", send("3", map[string]interface{}{"address": float64(0), "count": float64(1)}))

	// UnitID は設定どおりに届く
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, u := range h.unitSeen {
		if u != 7 {
			t.Fatalf("相手が受け取った UnitID = %d、want 7", u)
		}
	}
}
