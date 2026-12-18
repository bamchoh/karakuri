package modbus

import (
	"fmt"
	"strings"
	"testing"

	"karakuri/internal/domain/protocol"

	"pgregory.net/rapid"
)

// プロパティベーステスト（#155）: どのエリア・どの番号（1〜65536）・どのビットの位置でも、Modbus の書き方（5 桁と 6 桁、
// 前後の空白）で書いたアドレスを、正しいエリアと 0 始まりのアドレスに読む。読めたものが範囲に収まることは FuzzParseAddress
func TestProperty_ParseAddressRoundTrip(t *testing.T) {
	areas := []struct {
		digit string
		id    string
		isBit bool
	}{{"0", AreaCoils, true}, {"1", AreaDiscreteInputs, true}, {"3", AreaInputRegs, false}, {"4", AreaHoldingRegs, false}}
	rapid.Check(t, func(t *rapid.T) {
		a := rapid.SampledFrom(areas).Draw(t, "area")
		n := rapid.OneOf(rapid.Uint32Range(1, 20), rapid.Uint32Range(9990, 10010), rapid.Uint32Range(65520, maxModbusNumber), rapid.Uint32Range(1, maxModbusNumber)).Draw(t, "number")
		// 5 桁で書けるのは 9999 まで
		width := 5
		if n > 9999 || rapid.Bool().Draw(t, "sixDigits") {
			width = 6
		}
		text := a.digit + fmt.Sprintf("%0*d", width-1, n)
		want := protocol.DeviceAddress{Area: a.id, Address: n - 1, Bit: a.isBit}
		if !a.isBit && rapid.Bool().Draw(t, "hasBit") {
			b := rapid.Uint32Range(0, 15).Draw(t, "bit")
			text += "." + fmt.Sprintf("%0*d", rapid.IntRange(1, 2).Draw(t, "bitWidth"), b)
			want = protocol.DeviceAddress{Area: a.id, Address: (n-1)*16 + b, Bit: true}
		}
		text = strings.Repeat(" ", rapid.IntRange(0, 2).Draw(t, "lead")) + text + strings.Repeat(" ", rapid.IntRange(0, 2).Draw(t, "trail"))

		got, err := parseAddress(text)
		if err != nil || got != want {
			t.Fatalf("parseAddress(%q) = %+v, %v; want %+v", text, got, err, want)
		}
	})
}
