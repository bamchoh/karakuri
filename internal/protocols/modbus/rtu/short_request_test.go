package rtu

import (
	"testing"
	"time"
)

// CRC / LRC は合っているが、ファンクションコードに対してデータが短いリクエストには、TCP と同じく例外 03 を返す
// （以前は RTU / ASCII だけ、読めないフレームとして黙って捨てていた。#154 PS6）
func TestRTUServer_ShortRequestGetsException03(t *testing.T) {
	_, line := startRTU(t, 9600, newMemHandler())
	p := line.port(t)

	p.feed(rtuFrame(t, "01 03 00 00")) // 個数がない
	expectRTUResponse(t, p, "01 83 03")

	p.feed(rtuFrame(t, "01 10 00 00 00 02 04 00 01")) // データが 2 バイト足りない
	expectRTUResponse(t, p, "01 90 03")

	// ブロードキャストには応答しない
	p.feed(rtuFrame(t, "00 03 00 00"))
	p.expectNoWrite(t, 200*time.Millisecond)

	// そのあとのリクエストは、ふつうに処理する
	p.feed(rtuFrame(t, "01 06 00 10 12 34"))
	expectRTUResponse(t, p, "01 06 00 10 12 34")
}

func TestASCIIServer_ShortRequestGetsException03(t *testing.T) {
	_, line := startASCII(t, newMemHandler())
	p := line.port(t)

	p.feed(BuildASCIIFrame(unhex(t, "01 03 00 00")))
	expectASCIIResponse(t, p, "01 83 03")

	p.feed(BuildASCIIFrame(unhex(t, "00 03 00 00")))
	p.expectNoWrite(t, 200*time.Millisecond)

	p.feed(BuildASCIIFrame(unhex(t, "01 06 00 10 12 34")))
	expectASCIIResponse(t, p, "01 06 00 10 12 34")
}

// オフにした UnitID 宛ての短いリクエストには、応答しない
func TestProcessor_ShortRequestToDisabledUnit(t *testing.T) {
	h := newMemHandler()
	h.disabled = map[byte]bool{5: true}
	p := NewProcessor(h)
	if res := p.RespondBody(unhex(t, "05 03 00 00")); res != nil {
		t.Errorf("オフにした UnitID に応答した: % X", res)
	}
	if res := p.RespondBody(unhex(t, "01")); res != nil {
		t.Errorf("機能コードのないリクエストに応答した: % X", res)
	}
}
