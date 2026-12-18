package fins

import (
	"bytes"
	"slices"
	"testing"

	"pgregory.net/rapid"
)

// プロパティベーステスト（#155）: Host Link のサーバーが、届いたバイトからフレームを切り出す処理（receive）。
//   - 届いたバイトが、どこで分かれて届いても、応答は同じ
//   - ごみ・途中で切れたフレームのあとに正しいフレームが届いたら、最後の応答は、正しいフレームだけを受け取ったときの応答

// hostLinkReads は、メモリを変えないコマンド（ごみのあとに送っても、応答が前のものに左右されない）
var hostLinkReads = []string{
	"01 01 82 00 64 00 00 02", "01 01 30 00 64 04 00 03", "01 01 B1 FF FF 00 00 02", "01 01 89 80 00 00 00 01",
	"01 04 82 00 64 00 30 00 64 05 82 00 65 00", "05 01 00", "06 01", "07 01",
}

func hostLinkCommandGen() *rapid.Generator[[]byte] {
	return rapid.Custom(func(t *rapid.T) []byte {
		return encodeHostLinkCommand(0, 0, seedBytes(fuzzHead+rapid.SampledFrom(hostLinkReads).Draw(t, "command")))
	})
}

// hostLinkNoiseGen は、ごみ（Host Link で意味のある文字を多めに）か、途中で切れたフレーム
func hostLinkNoiseGen() *rapid.Generator[[]byte] {
	return rapid.OneOf(
		rapid.SliceOfN(rapid.SampledFrom([]byte("@*\r0123456789ABCDEFFA \x00\xff")), 0, 24),
		rapid.Custom(func(t *rapid.T) []byte {
			cmd := hostLinkCommandGen().Draw(t, "full")
			return cmd[:rapid.IntRange(0, len(cmd)-1).Draw(t, "cut")]
		}),
	)
}

// feedHostLink は、chunks を順に新しいサーバーに渡して、応答を集める
func feedHostLink(chunks [][]byte) [][]byte {
	s := newHostLinkServer(DefaultHostLinkConfig(), NewDataStore(), nil)
	var out [][]byte
	for _, c := range chunks {
		s.receive(0, c, func(resp []byte) error {
			out = append(out, slices.Clone(resp))
			return nil
		})
	}
	return out
}

// split は、data をランダムな位置で分ける
func split(t *rapid.T, data []byte) [][]byte {
	var chunks [][]byte
	for len(data) > 0 {
		n := rapid.IntRange(1, len(data)).Draw(t, "chunk")
		chunks = append(chunks, data[:n])
		data = data[n:]
	}
	return chunks
}

func TestProperty_HostLinkFramingIgnoresChunking(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		parts := rapid.SliceOfN(rapid.OneOf(hostLinkCommandGen(), hostLinkNoiseGen()), 1, 6).Draw(t, "parts")
		stream := bytes.Join(parts, nil)
		whole := feedHostLink([][]byte{stream})
		if got := feedHostLink(split(t, stream)); !slices.EqualFunc(got, whole, bytes.Equal) {
			t.Fatalf("分けて届くと応答が変わる: %q\n一度に届いたとき %q\n届いたもの %q", got, whole, stream)
		}
	})
}

func TestProperty_HostLinkAnswersFrameAfterNoise(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		noise := bytes.Join(rapid.SliceOfN(hostLinkNoiseGen(), 1, 4).Draw(t, "noise"), nil)
		cmd := hostLinkCommandGen().Draw(t, "command")
		want := feedHostLink([][]byte{cmd})
		got := feedHostLink([][]byte{append(slices.Clone(noise), cmd...)})
		if len(want) != 1 || len(got) == 0 || !bytes.Equal(got[len(got)-1], want[0]) {
			t.Fatalf("ごみ %q のあとのフレーム %q への応答 %q, want %q", noise, cmd, got, want)
		}
	})
}
