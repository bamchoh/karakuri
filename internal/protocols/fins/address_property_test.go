package fins

import (
	"fmt"
	"strings"
	"testing"

	"karakuri/internal/domain/protocol"

	"pgregory.net/rapid"
)

// プロパティベーステスト（#155）: どのエリア・どの番号（最後まで）・どのビットの位置でも、オムロンの書き方（前の文字の
// 2 通りの書き方、大文字・小文字、前のゼロ、間の空白、CIO の省略、アップフラグ）で書いたアドレスを、正しいエリアとアドレスに読む。
// 読めたものが範囲に収まることは FuzzParseAddress
func TestProperty_ParseAddressRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		def := rapid.SampledFrom(areaDefs).Draw(t, "area")
		names := []string{strings.TrimSpace(def.Prefix)}
		if strings.HasPrefix(def.ID, "EM") {
			names = append(names, def.ID+"_")
		} else {
			names = append(names, def.ID)
		}
		if def.ID == AreaCIO {
			names = append(names, "") // CIO は前の文字を省いてよい
		}
		prefix := rapid.SampledFrom(names).Draw(t, "prefix")
		words := uint32(def.Words)
		n := rapid.OneOf(rapid.Uint32Range(0, 20), rapid.Uint32Range(words-20, words-1), rapid.Uint32Range(0, words-1)).Draw(t, "number")
		num := fmt.Sprintf("%0*d", rapid.IntRange(0, 6).Draw(t, "width"), n)

		var text string
		var want protocol.DeviceAddress
		switch {
		case def.Flags && rapid.Bool().Draw(t, "flag"):
			text = def.ID + "F" + num
			want = protocol.DeviceAddress{Area: def.ID + flagSuffix, Address: n, Bit: true}
		case rapid.Bool().Draw(t, "hasBit"):
			b := rapid.Uint32Range(0, 15).Draw(t, "bit")
			text = prefix + num + "." + fmt.Sprintf("%0*d", rapid.IntRange(1, 2).Draw(t, "bitWidth"), b)
			want = protocol.DeviceAddress{Area: def.ID, Address: n*16 + b, Bit: true}
		default:
			text = prefix + num
			want = protocol.DeviceAddress{Area: def.ID, Address: n}
		}
		if rapid.Bool().Draw(t, "lower") {
			text = strings.ToLower(text)
		}
		if rapid.Bool().Draw(t, "space") && text != "" {
			i := rapid.IntRange(0, len(text)).Draw(t, "spaceAt")
			text = text[:i] + " " + text[i:]
		}

		got, err := parseAddress(text)
		if err != nil || got != want {
			t.Fatalf("parseAddress(%q) = %+v, %v; want %+v", text, got, err, want)
		}
	})
}
