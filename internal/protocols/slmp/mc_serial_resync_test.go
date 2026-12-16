package slmp

import (
	"bytes"
	"testing"
	"time"
)

// 途中で切れたフレームのあとに、正しいフレームが届いたら、正しいフレームに応答する（#154 PS2）。
// 以前は切れたフレームにつなげて読み、誤りの応答を返すか、応答しなかった
func TestMCSerial_ServerAnswersRetryAfterTruncatedFrame(t *testing.T) {
	t.Run("形式 4", func(t *testing.T) {
		p := startMCPair(t, mcFormat4, true, 0, nil)
		good := encodeF4(ctrlENQ, hostRoute(0), []byte("01010000"), true)
		data := append(append([]byte(nil), good[:10]...), good...)
		if got := rawMC(t, p.line, data, 150*time.Millisecond); !bytes.HasPrefix(got, []byte("\x02F80000FF03FF0000Q03UDECPU")) {
			t.Errorf("応答 %q", got)
		}
	})
	t.Run("形式 5", func(t *testing.T) {
		p := startMCPair(t, mcFormat5, true, 0, nil)
		good := encodeF5(hostRoute(0), unhexMC(t, "01 01 00 00"), true)
		data := append(append([]byte(nil), good[:8]...), good...)
		got := rawMC(t, p.line, data, 150*time.Millisecond)
		route, body, err := parseF5(got, true)
		if err != nil || route != hostRoute(0) || !bytes.HasPrefix(body, unhexMC(t, "FF FF 00 00")) {
			t.Errorf("応答 % X (%v)", got, err)
		}
	})
}
