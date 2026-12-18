package modbus

import (
	"fmt"
	"strings"
	"testing"

	"karakuri/internal/domain/protocol"
)

// ミューテーションテスト（境界の比較・応答の照合を壊しても気づかなかったところ）から足したテスト（#157）

// 個数とアドレスの上限は、ちょうどなら組み立て、1 つ超えたら断る
func TestBuildRequest_Boundaries(t *testing.T) {
	f := &TCPClientFactory{}
	list := func(n int, v string) string { return strings.TrimSuffix(strings.Repeat(v+",", n), ",") }
	cases := []struct {
		name   string
		cmd    string
		params map[string]interface{}
		ok     bool
	}{
		{"FC03 最後のアドレスを 1 個", "3", map[string]interface{}{"address": 65535, "count": 1}, true},
		{"FC03 125 個", "3", map[string]interface{}{"address": 0, "count": 125}, true},
		{"FC03 0 個", "3", map[string]interface{}{"address": 0, "count": 0}, false},
		{"FC01 2001 個", "1", map[string]interface{}{"address": 0, "count": 2001}, false},
		{"FC01 最後のアドレスまで", "1", map[string]interface{}{"address": 64000, "count": 1536}, true},
		{"FC01 最後のアドレスを超える", "1", map[string]interface{}{"address": 64000, "count": 1537}, false},
		{"FC15 1968 個", "15", map[string]interface{}{"address": 0, "values": list(1968, "1")}, true},
		{"FC15 1969 個", "15", map[string]interface{}{"address": 0, "values": list(1969, "1")}, false},
		{"FC15 最後のアドレスに 1 個", "15", map[string]interface{}{"address": 65535, "values": "1"}, true},
		{"FC15 最後のアドレスに 2 個", "15", map[string]interface{}{"address": 65535, "values": "1,0"}, false},
		{"FC16 123 個", "16", map[string]interface{}{"address": 0, "values": list(123, "7")}, true},
		{"FC16 124 個", "16", map[string]interface{}{"address": 0, "values": list(124, "7")}, false},
		{"FC16 最後のアドレスに 1 個", "16", map[string]interface{}{"address": 65535, "values": "7"}, true},
		{"FC16 最後のアドレスに 2 個", "16", map[string]interface{}{"address": 65535, "values": "7,8"}, false},
	}
	for _, c := range cases {
		_, err := f.BuildRequest(c.cmd, c.params)
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v（組み立てられる = %v のはず）", c.name, err, c.ok)
		}
	}

	// 1968 個のコイルは 246 バイトに詰める
	pdu, err := f.BuildRequest("15", map[string]interface{}{"address": 0, "values": list(1968, "1")})
	if err != nil || len(pdu) != 6+246 || pdu[5] != 246 {
		t.Errorf("1968 個の FC15: 長さ %d, バイト数 %d, %v", len(pdu), pdu[5], err)
	}
}

// 接続先の設定の範囲の端
func TestNormalizeSettings_Boundaries(t *testing.T) {
	tcp := &TCPClientFactory{}
	rtu := &RTUClientFactory{}
	for _, c := range []struct {
		key    string
		ok, ng []int
		serial bool
	}{
		{"port", []int{1, 65535}, []int{0, 65536}, false},
		{"unitId", []int{0, 255}, []int{-1, 256}, false},
		{"timeoutMs", []int{10, 60000}, []int{9, 60001}, false},
		{"unitId", []int{0, 255}, []int{-1, 256}, true},
		{"timeoutMs", []int{10, 60000}, []int{9, 60001}, true},
	} {
		normalize := tcp.NormalizeSettings
		base := map[string]interface{}{"host": "127.0.0.1"}
		if c.serial {
			normalize = rtu.NormalizeSettings
			base = map[string]interface{}{"serialPort": "COM4"}
		}
		try := func(v int) error {
			s := map[string]interface{}{c.key: v}
			for k, x := range base {
				s[k] = x
			}
			_, err := normalize(s)
			return err
		}
		for _, v := range c.ok {
			if err := try(v); err != nil {
				t.Errorf("%s = %d（シリアル %v）を断った: %v", c.key, v, c.serial, err)
			}
		}
		for _, v := range c.ng {
			if err := try(v); err == nil {
				t.Errorf("%s = %d（シリアル %v）を断らない", c.key, v, c.serial)
			}
		}
	}
}

// 壊れた応答・リクエストと合わない応答はエラーにする。正常の応答は、どの値にも正しいラベルを付ける
func TestDecodeResponse_Mismatches(t *testing.T) {
	read9coils := []byte{0x01, 0x00, 0x0A, 0x00, 0x09}
	read2regs := []byte{0x03, 0x00, 0x05, 0x00, 0x02}
	errorCases := []struct {
		name      string
		req, resp []byte
	}{
		{"FC01 バイト数の欄より長い", read9coils, []byte{0x01, 0x01, 0xFF, 0x01}},
		{"FC01 バイト数の欄より短い", read9coils, []byte{0x01, 0x03, 0xFF, 0x01}},
		{"FC01 頼んだ点数に足りない", read9coils, []byte{0x01, 0x01, 0xFF}},
		{"FC01 バイト数の欄がない", read9coils, []byte{0x01}},
		{"FC03 バイト数の欄がない", read2regs, []byte{0x03}},
		{"FC03 バイト数の欄より長い", read2regs, []byte{0x03, 0x04, 0, 1, 0, 2, 0}},
		{"FC03 ワード数が違う", read2regs, []byte{0x03, 0x02, 0, 1}},
		{"FC05 アドレスが違う", []byte{0x05, 0x00, 0x03, 0xFF, 0x00}, []byte{0x05, 0x00, 0x04, 0xFF, 0x00}},
		{"FC05 値が違う", []byte{0x05, 0x00, 0x03, 0xFF, 0x00}, []byte{0x05, 0x00, 0x03, 0x00, 0x00}},
		{"FC06 短い", []byte{0x06, 0x00, 0x01, 0x12, 0x34}, []byte{0x06, 0x00, 0x01, 0x12}},
		{"FC16 個数が違う", []byte{0x10, 0x00, 0x01, 0x00, 0x02, 0x04, 0, 1, 0, 2}, []byte{0x10, 0x00, 0x01, 0x00, 0x01}},
		{"FC15 アドレスが違う", []byte{0x0F, 0x00, 0x13, 0x00, 0x0A, 0x02, 0xCD, 0x01}, []byte{0x0F, 0x00, 0x14, 0x00, 0x0A}},
		{"ファンクションコードが違う", read2regs, []byte{0x04, 0x04, 0, 1, 0, 2}},
		{"例外コードがない", read2regs, []byte{0x83}},
		{"空", read2regs, nil},
	}
	for _, c := range errorCases {
		if status, values, msg := decodeResponse(c.req, c.resp); status != protocol.CommandError {
			t.Errorf("%s: status = %s, values = %v, msg = %q（エラーのはず）", c.name, status, values, msg)
		}
	}

	// 9 点のコイル: 2 バイト目の最初のビットが 9 点目。ラベルは開始アドレスから 1 つずつ
	status, values, _ := decodeResponse(read9coils, []byte{0x01, 0x02, 0x01, 0x01})
	if status != protocol.CommandOK || len(values) != 9 {
		t.Fatalf("FC01: %s %v", status, values)
	}
	for i, v := range values {
		want := "OFF"
		if i == 0 || i == 8 {
			want = "ON"
		}
		if v.Label != fmt.Sprintf("アドレス %d", 10+i) || v.Value != want {
			t.Errorf("FC01 の %d 番目: %+v", i, v)
		}
	}
	_, values, _ = decodeResponse(read2regs, []byte{0x03, 0x04, 0, 1, 0, 2})
	if len(values) != 2 || values[1].Label != "アドレス 6" {
		t.Errorf("FC03 のラベル: %+v", values)
	}

	// FC05 の値は ON / OFF で、FC06 の値は数で出す
	_, values, _ = decodeResponse([]byte{0x05, 0x00, 0x03, 0xFF, 0x00}, []byte{0x05, 0x00, 0x03, 0xFF, 0x00})
	if len(values) != 2 || !strings.Contains(values[1].Value, "ON") {
		t.Errorf("FC05 の値: %+v", values)
	}
	_, values, _ = decodeResponse([]byte{0x06, 0x00, 0x01, 0xFF, 0x00}, []byte{0x06, 0x00, 0x01, 0xFF, 0x00})
	if len(values) != 2 || strings.Contains(values[1].Value, "ON") || !strings.Contains(values[1].Value, "0xFF00") {
		t.Errorf("FC06 の値: %+v", values)
	}
}
