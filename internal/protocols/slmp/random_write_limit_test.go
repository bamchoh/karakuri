package slmp

import (
	"encoding/binary"
	"strings"
	"testing"
)

// 1402（ワード単位）の点数は、ワード × 12 + ダブルワード × 14 ≦ 1920（SH-080008）。
// 合計の点数（160）だけを見ると、ダブルワード 138〜160 点を受け付けてしまう（#154 PS5）
func TestRandomWrite_PointsFormula(t *testing.T) {
	req := func(words, dwords int) []byte {
		p := []byte{byte(words), byte(dwords)}
		for i := 0; i < words; i++ {
			p = append(p, byte(i), 0, 0, 0xA8, 1, 0) // D<i> = 1
		}
		for i := 0; i < dwords; i++ {
			p = binary.LittleEndian.AppendUint16(p, uint16(1000+2*i))
			p = append(p, 0, 0xA8, 1, 0, 0, 0) // D<1000+2i> = 1
		}
		return p
	}
	cases := []struct {
		words, dwords int
		want          uint16
	}{
		{160, 0, endOK},     // 1920
		{0, 137, endOK},     // 1918
		{0, 138, endPoints}, // 1932
		{20, 120, endOK},    // 240 + 1680 = 1920
		{21, 120, endPoints},
		{0, 0, endPoints},
	}
	for _, c := range cases {
		h := newHandler(NewDataStore())
		if got, _ := h.randomWriteWords(req(c.words, c.dwords), false); got != c.want {
			t.Errorf("ワード %d・ダブルワード %d: 終了コード %04X, want %04X", c.words, c.dwords, got, c.want)
		}
	}
}

// クライアントも、同じ式で組み立てる前に断る
func TestRandomWrite_ClientPointsFormula(t *testing.T) {
	f := &ClientFactory{}
	rows := func(words, dwords int) map[string]interface{} {
		var r []map[string]interface{}
		for i := 0; i < words; i++ {
			r = append(r, row("D", "0", "word", "1"))
		}
		for i := 0; i < dwords; i++ {
			r = append(r, row("D", "0", "dword", "1"))
		}
		return rowsParams(r...)
	}
	if _, err := f.BuildRequest(commandRandomWrite, rows(0, 137)); err != nil {
		t.Errorf("ダブルワード 137 点: %v", err)
	}
	if _, err := f.BuildRequest(commandRandomWrite, rows(0, 138)); err == nil || !strings.Contains(err.Error(), "1920") {
		t.Errorf("ダブルワード 138 点: %v, want 1920 を含むエラー", err)
	}
	if _, err := f.BuildRequest(commandRandomWrite, rows(21, 120)); err == nil {
		t.Error("ワード 21 点・ダブルワード 120 点が組み立てられた")
	}
}
