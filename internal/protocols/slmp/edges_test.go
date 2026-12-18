package slmp

import (
	"bytes"
	"testing"
)

// ミューテーションテスト（境界の比較を 1 つずらしても気づかなかったところ）から足したテスト（#157）

// ダブルワードの値は -2147483648〜4294967295（端のちょうどまで）
func TestParseDWord_Boundaries(t *testing.T) {
	for s, want := range map[string]uint32{"-2147483648": 0x80000000, "4294967295": 0xFFFFFFFF, "0xFFFFFFFF": 0xFFFFFFFF} {
		if got, err := parseDWord(s); err != nil || got != want {
			t.Errorf("%s: %08X, %v", s, got, err)
		}
	}
	for _, s := range []string{"-2147483649", "4294967296"} {
		if _, err := parseDWord(s); err == nil {
			t.Errorf("%s を読めた", s)
		}
	}
}

// ランダム読み出しは、デバイスの最後の番号のワードは読め、最後の番号からのダブルワード（2 ワード目がはみ出す）は断る。
// サーバーとクライアントの両方
func TestRandomRead_LastDeviceNumber(t *testing.T) {
	// D16777215（FF FF FF、デバイスコード A8）
	last := []byte{0xFF, 0xFF, 0xFF, 0xA8}
	ds := NewDataStore()
	if err := ds.WriteWord("D", 16777215, 0x1234); err != nil {
		t.Fatal(err)
	}
	h := newHandler(ds)
	end, data := h.randomRead(append([]byte{1, 0}, last...), false)
	if end != endOK || !bytes.Equal(data, []byte{0x34, 0x12}) {
		t.Errorf("最後の番号のワード: 終了コード %04X, %X", end, data)
	}
	if end, _ := h.randomRead(append([]byte{0, 1}, last...), false); end != endRange {
		t.Errorf("最後の番号からのダブルワード: 終了コード %04X, want %04X", end, endRange)
	}
	// D16777214 からのダブルワードは収まる
	if end, _ := h.randomRead([]byte{0, 1, 0xFE, 0xFF, 0xFF, 0xA8}, false); end != endOK {
		t.Errorf("最後から 2 番目の番号からのダブルワード: 終了コード %04X", end)
	}

	f := &ClientFactory{}
	if _, err := f.BuildRequest(commandRandomRead, rowsParams(row("D", "16777215", "word"))); err != nil {
		t.Errorf("クライアント: 最後の番号のワードを断った: %v", err)
	}
	if _, err := f.BuildRequest(commandRandomRead, rowsParams(row("D", "16777214", "dword"))); err != nil {
		t.Errorf("クライアント: 最後から 2 番目の番号からのダブルワードを断った: %v", err)
	}
}
