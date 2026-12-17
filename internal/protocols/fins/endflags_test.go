package fins

import (
	"strings"
	"testing"

	"karakuri/internal/domain/protocol"
)

// 終了コードの、CPU ユニットの異常のフラグと中継のエラーを、結果に出す（以前は判定から外して捨てていた。#154 CL9）
func TestDecodeResponse_EndCodeFlags(t *testing.T) {
	req := []byte{0x01, 0x01, 0x82, 0x00, 0x00, 0x00, 0x00, 0x01} // DM0 を 1 ワード読む
	frame := func(end uint16, data ...byte) []byte {
		f := make([]byte, headerLength)
		f[0] = 0xC0
		f = append(f, 0x01, 0x01, byte(end>>8), byte(end))
		return append(f, data...)
	}

	// 読めた（軽故障あり）: 値の行のあとに CPU の状態の行。値は同期に使えるまま
	status, values, _ := decodeResponse(req, frame(0x0040, 0x12, 0x34))
	if status != protocol.CommandOK || len(values) != 2 {
		t.Fatalf("status %v, values %+v", status, values)
	}
	if values[0].Word == nil || *values[0].Word != 0x1234 {
		t.Errorf("値 %+v", values[0])
	}
	if values[1].Label != "CPU の状態" || !strings.Contains(values[1].Value, "軽故障") || values[1].Word != nil || values[1].Bit != nil {
		t.Errorf("フラグの行 %+v", values[1])
	}

	// 重故障と軽故障の両方
	_, values, _ = decodeResponse(req, frame(0x00C0, 0x00, 0x01))
	if len(values) != 3 || !strings.Contains(values[1].Value, "重故障") || !strings.Contains(values[2].Value, "軽故障") {
		t.Errorf("両方のフラグ %+v", values)
	}

	// 異常終了 + 中継のエラー: 理由にも出す
	status, values, msg := decodeResponse(req, frame(0x8401))
	if status != protocol.CommandException || !strings.Contains(msg, "0x0401") || !strings.Contains(msg, "中継") {
		t.Errorf("status %v, msg %q", status, msg)
	}
	if len(values) != 2 || values[1].Label != "中継" {
		t.Errorf("values %+v", values)
	}

	// フラグがなければ、行は足さない
	if _, values, _ := decodeResponse(req, frame(0x0000, 0x00, 0x01)); len(values) != 1 {
		t.Errorf("フラグなしで %d 行", len(values))
	}
}
