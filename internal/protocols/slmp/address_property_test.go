package slmp

import (
	"fmt"
	"strings"
	"testing"

	"karakuri/internal/domain/protocol"

	"pgregory.net/rapid"
)

// プロパティベーステスト（#155）: どのデバイス・どの番号（最後まで）・どのビットの位置でも、三菱の書き方（大文字・小文字、
// 前のゼロ、前後の空白）で書いたアドレスを、正しいエリアとアドレスに読む。読めたものが範囲に収まることは FuzzParseAddress
func TestProperty_ParseAddressRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		def := rapid.SampledFrom(deviceDefs).Draw(t, "device")
		n := rapid.OneOf(rapid.Uint32Range(0, 20), rapid.Uint32Range(maxPoints-20, maxPoints-1), rapid.Uint32Range(0, maxPoints-1)).Draw(t, "number")
		num := fmt.Sprintf("%0*d", rapid.IntRange(0, 9).Draw(t, "width"), n)
		if def.Hex {
			num = fmt.Sprintf("%0*X", rapid.IntRange(0, 8).Draw(t, "width"), n)
		}
		text := def.ID + num
		want := protocol.DeviceAddress{Area: def.ID, Address: n, Bit: def.IsBit}
		if !def.IsBit && rapid.Bool().Draw(t, "hasBit") {
			b := rapid.Uint32Range(0, 15).Draw(t, "bit")
			text += fmt.Sprintf(".%X", b)
			want = protocol.DeviceAddress{Area: def.ID, Address: n*16 + b, Bit: true}
		}
		if rapid.Bool().Draw(t, "lower") {
			text = strings.ToLower(text)
		}
		text = strings.Repeat(" ", rapid.IntRange(0, 2).Draw(t, "lead")) + text + strings.Repeat(" ", rapid.IntRange(0, 2).Draw(t, "trail"))

		got, err := parseAddress(text)
		if err != nil || got != want {
			t.Fatalf("parseAddress(%q) = %+v, %v; want %+v", text, got, err, want)
		}
	})
}
