// gofins は自分の中に競合がある（fins/interop_gofins_test.go を参照）ので、-race のビルドでは流さない
//go:build !race

package protocols_test

import (
	"math"
	"net"
	"testing"

	gofins "github.com/l1va/gofins/fins"
)

// オムロン（CS / CJ / NJ）は、2 ワード以上の値を下位ワードが先（小さいアドレス）に置き、
// 文字列は 1 ワードの上位バイトに先の文字を置く（CX-Programmer で D100 に "AB" を入れると 0x4142）。
// gofins の ReadString / ReadBytes も、ワードを上位バイトから並べる（既定の binary.BigEndian）。
// gofins には 32 ビット・64 ビットの値を読む関数がないので、ワードを下位から組み立てる
func TestConventions_FINSWithGofins(t *testing.T) {
	svc := newService(t)
	port := addFINS(t, svc)
	createConventionVars(t, svc, finsType, "DM", 100)
	must(t, svc.StartServer(finsType))

	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	must(t, err)
	localPort := pc.LocalAddr().(*net.UDPAddr).Port
	_ = pc.Close()
	c, err := gofins.NewClient(gofins.NewAddress("127.0.0.1", localPort, 0, 34, 0), gofins.NewAddress("127.0.0.1", port, 0, 10, 0))
	must(t, err)
	defer c.Close()
	c.SetTimeoutMs(2000)
	v := conventionValues

	w, err := c.ReadWords(gofins.MemoryAreaDMWord, 100, 12)
	must(t, err)
	lowFirst := func(words []uint16) uint64 {
		var x uint64
		for i := len(words) - 1; i >= 0; i-- {
			x = x<<16 | uint64(words[i])
		}
		return x
	}
	if got := int32(lowFirst(w[0:2])); got != v.dint {
		t.Errorf("DINT = %d, want %d（%04X）", got, v.dint, w[0:2])
	}
	if got := math.Float32frombits(uint32(lowFirst(w[2:4]))); got != v.real {
		t.Errorf("REAL = %v, want %v（%04X）", got, v.real, w[2:4])
	}
	if got := int64(lowFirst(w[4:8])); got != v.lint {
		t.Errorf("LINT = %d, want %d（%04X）", got, v.lint, w[4:8])
	}
	if got := math.Float64frombits(lowFirst(w[8:12])); got != v.lreal {
		t.Errorf("LREAL = %v, want %v（%04X）", got, v.lreal, w[8:12])
	}
	if got, err := c.ReadString(gofins.MemoryAreaDMWord, 112, 4); err != nil || got != v.str {
		t.Errorf("STRING = %q, %v, want %q", got, err, v.str)
	}

	// 逆の向き: 同じ並びで書いたものが、変数に同じ値で入る
	split := func(x uint64, n int) []uint16 {
		out := make([]uint16, n)
		for i := range out {
			out[i] = uint16(x >> (16 * i))
		}
		return out
	}
	var data []uint16
	data = append(data, split(uint64(uint32(0xFFFFFFFB)), 2)...)
	data = append(data, split(uint64(math.Float32bits(-0.75)), 2)...)
	data = append(data, split(uint64(math.MaxInt64), 4)...)
	data = append(data, split(math.Float64bits(-2.5e-3), 4)...)
	data = append(data, 'P'<<8|'L', 'C'<<8|'-', 'S'<<8|'I', 'M'<<8|'!')
	must(t, c.WriteWords(gofins.MemoryAreaDMWord, 100, data))
	checkConventionVars(t, svc, int32(-5), float32(-0.75), int64(math.MaxInt64), -2.5e-3, "PLC-SIM!")
}
