package fins

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// 1 回のリクエストの上限の、ちょうど（通る）と 1 つ超え（断る・応答しない）を表にして確かめる（#159）。
// 読み出しの上限は 999 個（応答が FINS フレームの最大長 2012 バイトに収まる個数）。
// 書き込み・複合読み出しは、リクエストのフレームが 2012 バイトに収まるまで（超えたフレームには応答しない。
// Ethernet の FINS では届かない大きさのため）
func TestHandler_Limits(t *testing.T) {
	const noResponse = 0xFFFF
	area := func(code byte, word, bit int) []byte {
		return []byte{code, byte(word >> 8), byte(word), byte(bit)}
	}
	u16 := func(v int) []byte { return binary.BigEndian.AppendUint16(nil, uint16(v)) }
	cat := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	read := func(a []byte, count int) []byte { return cat([]byte{0x01, 0x01}, a, u16(count)) }
	writeWords := func(a []byte, count int) []byte {
		return cat([]byte{0x01, 0x02}, a, u16(count), make([]byte, count*2))
	}
	writeBits := func(a []byte, count int) []byte {
		return cat([]byte{0x01, 0x02}, a, u16(count), make([]byte, count))
	}
	fill := func(a []byte, count int) []byte { return cat([]byte{0x01, 0x03}, a, u16(count), u16(0x1234)) }
	multi := func(n int) []byte {
		out := []byte{0x01, 0x04}
		for i := 0; i < n; i++ {
			out = append(out, area(0x82, i, 0)...)
		}
		return out
	}
	const dm, dmBit = 0x82, 0x02

	cases := []struct {
		name    string
		command []byte
		want    uint16
	}{
		{"ワードの読み出し 999 個", read(area(dm, 0, 0), 999), endNormal},
		{"ワードの読み出し 1000 個", read(area(dm, 0, 0), 1000), endResponseLong},
		{"ビットの読み出し 999 個", read(area(dmBit, 0, 0), 999), endNormal},
		{"ビットの読み出し 1000 個", read(area(dmBit, 0, 0), 1000), endResponseLong},
		{"最後のワード（D65535）を 1 個", read(area(dm, 65535, 0), 1), endNormal},
		{"最後のワードから 2 個", read(area(dm, 65535, 0), 2), endAddressExceeds},
		{"最後のビット（D65535.15）を 1 個", read(area(dmBit, 65535, 15), 1), endNormal},
		{"最後のビットから 2 個", read(area(dmBit, 65535, 15), 2), endAddressExceeds},
		{"ワードの書き込み 997 個（フレーム 2012 バイト）", writeWords(area(dm, 0, 0), 997), endNormal},
		{"ワードの書き込み 998 個（フレーム 2014 バイト）", writeWords(area(dm, 0, 0), 998), noResponse},
		{"最後のワードに 1 個書く", writeWords(area(dm, 65535, 0), 1), endNormal},
		{"最後のワードから 2 個書く", writeWords(area(dm, 65535, 0), 2), endAddressExceeds},
		{"ビットの書き込み 1994 個（フレーム 2012 バイト）", writeBits(area(dmBit, 0, 0), 1994), endNormal},
		{"ビットの書き込み 1995 個（フレーム 2013 バイト）", writeBits(area(dmBit, 0, 0), 1995), noResponse},
		{"同じ値で埋める 65535 個（D1 から最後まで）", fill(area(dm, 1, 0), 65535), endNormal},
		{"同じ値で埋める 65535 個（D2 から。最後を超える）", fill(area(dm, 2, 0), 65535), endAddressExceeds},
		{"複合読み出し 500 個（フレーム 2012 バイト）", multi(500), endNormal},
		{"複合読み出し 501 個（フレーム 2016 バイト）", multi(501), noResponse},
	}
	h := newHandler(NewDataStore())
	head := []byte{0x80, 0x00, 0x02, 0x00, 0x01, 0x00, 0x00, 0x05, 0x00, 0x01}
	for _, c := range cases {
		resp := h.handle(cat(head, c.command))
		got := uint16(noResponse)
		if resp != nil {
			if len(resp) < headerLength+4 {
				t.Errorf("%s: 応答が短い（%d バイト）", c.name, len(resp))
				continue
			}
			got = binary.BigEndian.Uint16(resp[headerLength+2:])
			if len(resp) > maxFrameLength {
				t.Errorf("%s: 応答が %d バイト（FINS の最大長 %d を超える）", c.name, len(resp), maxFrameLength)
			}
		}
		if got != c.want {
			t.Errorf("%s: 終了コード %04X, want %04X（FFFF は応答なし）", c.name, got, c.want)
		}
	}
}
