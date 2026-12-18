package sparse

import (
	"slices"
	"testing"

	"pgregory.net/rapid"
)

// プロパティベーステスト（#155）: Words を、ふつうの配列（モデル）と比べる。
// ワード・ビット・ビットの位置からのワードの読み書きをランダムに並べても、読んだ値はモデルと同じで、
// 確保しているページは、0 でないワードがあるページだけ（0 に戻ったら手放す）
func TestProperty_WordsMatchesArray(t *testing.T) {
	const size = 4 * PageWords
	rapid.Check(t, func(t *rapid.T) {
		w := NewWords(size)
		model := make([]uint16, size)
		modelBit := func(n uint32) bool { return model[n/16]&(1<<(n%16)) != 0 }
		setModelBit := func(n uint32, v bool) {
			if v {
				model[n/16] |= 1 << (n % 16)
			} else {
				model[n/16] &^= 1 << (n % 16)
			}
		}
		// ページの境目の近くと 0 を多めに
		index := func(t *rapid.T, count int) uint32 {
			return uint32(rapid.OneOf(
				rapid.IntRange(PageWords-4, PageWords+4),
				rapid.IntRange(0, size-count),
			).Filter(func(i int) bool { return i+count <= size }).Draw(t, "index"))
		}
		value := rapid.OneOf(rapid.Just(uint16(0)), rapid.Uint16())

		t.Repeat(map[string]func(*rapid.T){
			"ワードを書く": func(t *rapid.T) {
				n := rapid.IntRange(1, 8).Draw(t, "count")
				i := index(t, n)
				vs := rapid.SliceOfN(value, n, n).Draw(t, "values")
				w.Write(i, vs)
				copy(model[i:], vs)
			},
			"ビットを書く": func(t *rapid.T) {
				n := rapid.IntRange(1, 40).Draw(t, "count")
				start := uint32(rapid.IntRange(0, size*16-n).Draw(t, "bit"))
				vs := rapid.SliceOfN(rapid.Bool(), n, n).Draw(t, "bits")
				w.WriteBits(start, vs)
				for k, v := range vs {
					setModelBit(start+uint32(k), v)
				}
			},
			"ビットの位置からワードを書く": func(t *rapid.T) {
				n := rapid.IntRange(1, 4).Draw(t, "count")
				start := uint32(rapid.IntRange(0, size*16-n*16).Draw(t, "bit"))
				vs := rapid.SliceOfN(value, n, n).Draw(t, "values")
				w.WriteWordsAtBit(start, vs)
				for k, v := range vs {
					for b := range uint32(16) {
						setModelBit(start+uint32(k)*16+b, v&(1<<b) != 0)
					}
				}
			},
			"": func(t *rapid.T) {
				i := index(t, 8)
				if got := w.Read(i, 8); !slices.Equal(got, model[i:i+8]) {
					t.Fatalf("Read(%d) = %04X, want %04X", i, got, model[i:i+8])
				}
				b := uint32(rapid.IntRange(0, size*16-32).Draw(t, "readBit"))
				got := w.ReadWordsAtBit(b, 2)
				for k := range got {
					for j := range uint32(16) {
						if (got[k]&(1<<j) != 0) != modelBit(b+uint32(k)*16+j) || w.Bit(b+uint32(k)*16+j) != modelBit(b+uint32(k)*16+j) {
							t.Fatalf("ビット %d が違う", b+uint32(k)*16+j)
						}
					}
				}
				pages := 0
				for p := 0; p < size/PageWords; p++ {
					if slices.ContainsFunc(model[p*PageWords:(p+1)*PageWords], func(v uint16) bool { return v != 0 }) {
						pages++
					}
				}
				if w.Allocated() != pages*PageWords {
					t.Fatalf("確保 %d ワード, 0 でないページ %d", w.Allocated(), pages)
				}
			},
		})
	})
}
