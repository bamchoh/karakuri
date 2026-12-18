package slmp

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// 1 回の要求の点数の上限の、ちょうど（通る）と 1 つ超え（0xC051）を表にして確かめる（#159）。
// 一括の読み書きは ワード単位 960 点・ビット単位 7168 点、ランダム読み出しは 192 点、ランダム書き込み（ビット単位）は 188 点。
// ランダム書き込み（ワード単位）の式は random_write_limit_test.go
func TestHandler_PointLimits(t *testing.T) {
	device := func(number int, code byte) []byte {
		return []byte{byte(number), byte(number >> 8), byte(number >> 16), code}
	}
	u16 := func(v int) []byte { return binary.LittleEndian.AppendUint16(nil, uint16(v)) }
	cat := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	const d, m = 0xA8, 0x90
	read := func(sub int, dev []byte, count int) []byte { return cat([]byte{0x01, 0x04}, u16(sub), dev, u16(count)) }
	writeWords := func(dev []byte, count int) []byte {
		return cat([]byte{0x01, 0x14}, u16(0), dev, u16(count), make([]byte, count*2))
	}
	writeBits := func(dev []byte, count int) []byte {
		return cat([]byte{0x01, 0x14}, u16(1), dev, u16(count), make([]byte, (count+1)/2))
	}
	randomRead := func(words, dwords int) []byte {
		out := cat([]byte{0x03, 0x04}, u16(0), []byte{byte(words), byte(dwords)})
		for i := 0; i < words+dwords; i++ {
			out = append(out, device(i*2, d)...)
		}
		return out
	}
	randomBits := func(n int) []byte {
		out := cat([]byte{0x02, 0x14}, u16(1), []byte{byte(n)})
		for i := 0; i < n; i++ {
			out = append(out, device(i, m)...)
			out = append(out, 1)
		}
		return out
	}

	cases := []struct {
		name    string
		request []byte
		want    uint16
	}{
		{"ワード単位の読み出し 960 点", read(0, device(0, d), 960), endOK},
		{"ワード単位の読み出し 961 点", read(0, device(0, d), 961), endPoints},
		{"ビット単位の読み出し 7168 点", read(1, device(0, m), 7168), endOK},
		{"ビット単位の読み出し 7169 点", read(1, device(0, m), 7169), endPoints},
		{"ワード単位の書き込み 960 点", writeWords(device(0, d), 960), endOK},
		{"ワード単位の書き込み 961 点", writeWords(device(0, d), 961), endPoints},
		{"ビット単位の書き込み 7168 点", writeBits(device(0, m), 7168), endOK},
		{"ビット単位の書き込み 7169 点", writeBits(device(0, m), 7169), endPoints},
		{"ランダム読み出し 192 点（ワード 96・ダブルワード 96）", randomRead(96, 96), endOK},
		{"ランダム読み出し 193 点（ワード 97・ダブルワード 96）", randomRead(97, 96), endPoints},
		{"ランダム読み出し ワードだけ 192 点", randomRead(192, 0), endOK},
		{"ランダム読み出し 0 点", randomRead(0, 0), endPoints},
		{"ランダム書き込み（ビット単位）188 点", randomBits(188), endOK},
		{"ランダム書き込み（ビット単位）189 点", randomBits(189), endPoints},
		{"最後のデバイス（D16777215）を 1 点", read(0, device(16777215, d), 1), endOK},
		{"最後のデバイスから 2 点", read(0, device(16777215, d), 2), endRange},
		{"最後のビット（M16777215）を 1 点", read(1, device(16777215, m), 1), endOK},
		{"最後のビットから 2 点", read(1, device(16777215, m), 2), endRange},
	}
	h := newHandler(NewDataStore())
	for _, c := range cases {
		body := append([]byte{0x10, 0x00}, c.request...) // 監視タイマ
		resp := h.handle(appendFrame(nil, sub3ERequest, 0, [routeLength]byte{0x00, 0xFF, 0xFF, 0x03, 0x00}, body))
		if len(resp) < 11 {
			t.Errorf("%s: 応答が短い（%d バイト）", c.name, len(resp))
			continue
		}
		if got := binary.LittleEndian.Uint16(resp[9:11]); got != c.want {
			t.Errorf("%s: 終了コード %04X, want %04X", c.name, got, c.want)
		}
	}
}
