package fins

import (
	"net"
	"testing"
)

// ミューテーションテスト（比較を壊しても気づかなかったところ）から足したテスト（#157）

// ノードアドレスを指定しなかった FINS/TCP のクライアントには、IP アドレスの最後の数字を割り当てる。
// 使えない値（0・255・サーバーと同じ）なら 254、サーバーが 254 なら 253
func TestAssignClientNode(t *testing.T) {
	addr := func(last byte) net.Addr { return &net.TCPAddr{IP: net.IPv4(192, 168, 0, last), Port: 9600} }
	cases := []struct {
		name   string
		addr   net.Addr
		server byte
		want   byte
	}{
		{"IP の最後の数字", addr(10), 1, 10},
		{"1 も使える", addr(1), 2, 1},
		{"254 も使える", addr(254), 1, 254},
		{"0 は使えない", addr(0), 1, 254},
		{"255 は使えない", addr(255), 1, 254},
		{"サーバーと同じは使えない", addr(1), 1, 254},
		{"サーバーが 254 なら 253", addr(254), 254, 253},
		{"IPv6 は IP から決められない", &net.TCPAddr{IP: net.ParseIP("::1")}, 1, 254},
		{"TCP でない", &net.UDPAddr{IP: net.IPv4(10, 0, 0, 5)}, 1, 254},
	}
	for _, c := range cases {
		if got := assignClientNode(c.addr, c.server); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

// ワードのエリアをビットで読み書きするとき、最後のビット（65535.15）までは読み書きでき、超えたら断る
func TestDataStore_BitsAtEndOfWordArea(t *testing.T) {
	ds := NewDataStore()
	last := uint32(65536*16 - 1)
	if err := ds.WriteBits("DM_BIT", last, []bool{true}); err != nil {
		t.Fatalf("最後のビットに書けない: %v", err)
	}
	if got, err := ds.ReadBits("DM_BIT", last, 1); err != nil || !got[0] {
		t.Fatalf("最後のビット: %v, %v", got, err)
	}
	if w, _ := ds.ReadWord("DM", 65535); w != 0x8000 {
		t.Errorf("最後のワード = %04X, want 8000", w)
	}
	if _, err := ds.ReadBits("DM_BIT", last, 2); err == nil {
		t.Error("終わりを超えて読めた")
	}
	if err := ds.WriteBits("DM_BIT", last, []bool{true, true}); err == nil {
		t.Error("終わりを超えて書けた")
	}
}
