package slmp

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
	"testing"

	"pgregory.net/rapid"
)

// プロパティベーステスト（#155）: MC プロトコル（シリアル）のサーバーが、届いたバイトからフレームを切り出す処理（receive）。
// 形式 4 / 形式 5 × サムチェックあり / なし で:
//   - 届いたバイトが、どこで分かれて届いても、応答は同じ
//   - ごみ・途中で切れたフレームのあとに正しいフレームが届いたら、最後の応答は、正しいフレームだけを受け取ったときの応答
//
// 形式 5 のごみは、DLE で終わらず、DLE ETX を含まないものにする。DLE で終わると、次のフレームの DLE STX が「重ねた DLE + STX」に
// 読める。DLE ETX で終わると、次のフレームの先頭 2 バイトがサムチェックに読める。どちらも形式 5 の形からは見分けられない

type mcCase struct {
	format int
	sum    bool
}

func mcCaseGen() *rapid.Generator[mcCase] {
	return rapid.Custom(func(t *rapid.T) mcCase {
		return mcCase{format: rapid.SampledFrom([]int{mcFormat4, mcFormat5}).Draw(t, "format"), sum: rapid.Bool().Draw(t, "sum")}
	})
}

// mcReadGen は、メモリを変えない要求（SLMP のバイナリの形）: 形名の読み出し・D / M / X の一括読み出し・折り返しテスト
func mcReadGen() *rapid.Generator[[]byte] {
	return rapid.Custom(func(t *rapid.T) []byte {
		switch rapid.IntRange(0, 2).Draw(t, "kind") {
		case 0:
			return []byte{0x01, 0x01, 0x00, 0x00}
		case 1:
			def := rapid.SampledFrom([]deviceDef{deviceDefs[0], deviceNamed("M"), deviceNamed("X")}).Draw(t, "device")
			n := rapid.Uint32Range(0, 999999).Draw(t, "number")
			sub := byte(0x00)
			if def.IsBit {
				sub = 0x01
			}
			req := []byte{0x01, 0x04, sub, 0x00, byte(n), byte(n >> 8), byte(n >> 16), def.Code}
			return binary.LittleEndian.AppendUint16(req, uint16(rapid.IntRange(1, 8).Draw(t, "count")))
		default:
			data := rapid.SliceOfN(rapid.SampledFrom([]byte("0123456789ABCDEF")), 1, 16).Draw(t, "loopback")
			req := binary.LittleEndian.AppendUint16([]byte{0x19, 0x06, 0x00, 0x00}, uint16(len(data)))
			return append(req, data...)
		}
	})
}

// deviceNamed は、記号のデバイス（テストの中で決めた記号なので、ないことはない）
func deviceNamed(id string) deviceDef {
	for _, d := range deviceDefs {
		if d.ID == id {
			return d
		}
	}
	panic(id)
}

func mcFrameGen(c mcCase) *rapid.Generator[[]byte] {
	return rapid.Custom(func(t *rapid.T) []byte {
		req := mcReadGen().Draw(t, "request")
		if c.format == mcFormat5 {
			return encodeF5(hostRoute(0), req, c.sum)
		}
		text, err := requestToASCII(req)
		if err != nil {
			t.Fatalf("% X: %v", req, err)
		}
		return encodeF4(ctrlENQ, hostRoute(0), text, c.sum)
	})
}

// mcNoiseGen は、ごみ（制御文字を多めに）か、途中で切れたフレーム
func mcNoiseGen(c mcCase) *rapid.Generator[[]byte] {
	alphabet := []byte{ctrlENQ, ctrlSTX, ctrlETX, ctrlACK, ctrlNAK, ctrlCR, ctrlLF, ctrlDLE, 'F', '8', '0', 'A', 0xFF}
	noise := rapid.OneOf(
		rapid.SliceOfN(rapid.SampledFrom(alphabet), 0, 24),
		rapid.Custom(func(t *rapid.T) []byte {
			f := mcFrameGen(c).Draw(t, "full")
			return f[:rapid.IntRange(0, len(f)-1).Draw(t, "cut")]
		}),
	)
	if c.format != mcFormat5 {
		return noise
	}
	return noise.Filter(func(b []byte) bool {
		return !bytes.HasSuffix(b, []byte{ctrlDLE}) && !bytes.Contains(b, []byte{ctrlDLE, ctrlETX})
	})
}

func feedMC(c mcCase, chunks [][]byte) [][]byte {
	cfg := DefaultMCSerialConfig()
	cfg.Format, cfg.SumCheck = c.format, c.sum
	s := newMCSerialServer(cfg, NewDataStore(), nil)
	var out [][]byte
	for _, ch := range chunks {
		s.receive(*cfg, ch, func(resp []byte) error {
			out = append(out, slices.Clone(resp))
			return nil
		})
	}
	return out
}

func splitMC(t *rapid.T, data []byte) [][]byte {
	var chunks [][]byte
	for len(data) > 0 {
		n := rapid.IntRange(1, len(data)).Draw(t, "chunk")
		chunks = append(chunks, data[:n])
		data = data[n:]
	}
	return chunks
}

func TestProperty_MCSerialFramingIgnoresChunking(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		c := mcCaseGen().Draw(t, "case")
		parts := rapid.SliceOfN(rapid.OneOf(mcFrameGen(c), mcNoiseGen(c)), 1, 6).Draw(t, "parts")
		stream := bytes.Join(parts, nil)
		whole := feedMC(c, [][]byte{stream})
		if got := feedMC(c, splitMC(t, stream)); !slices.EqualFunc(got, whole, bytes.Equal) {
			t.Fatalf("%+v: 分けて届くと応答が変わる: % X\n一度に届いたとき % X\n届いたもの % X", c, got, whole, stream)
		}
	})
}

func TestProperty_MCSerialAnswersFrameAfterNoise(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		c := mcCaseGen().Draw(t, "case")
		noise := bytes.Join(rapid.SliceOfN(mcNoiseGen(c), 1, 4).Draw(t, "noise"), nil)
		frame := mcFrameGen(c).Draw(t, "frame")
		want := feedMC(c, [][]byte{frame})
		got := feedMC(c, [][]byte{append(slices.Clone(noise), frame...)})
		if len(want) != 1 || len(got) == 0 || !bytes.Equal(got[len(got)-1], want[0]) {
			t.Fatalf("%s: ごみ % X のあとのフレーム % X への応答 % X, want % X", fmt.Sprint(c), noise, frame, got, want)
		}
	})
}
