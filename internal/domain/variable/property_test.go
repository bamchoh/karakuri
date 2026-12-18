package variable_test

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	. "karakuri/internal/domain/variable"
	"karakuri/internal/domain/variable/variabletest"

	"pgregory.net/rapid"
)

// プロパティベーステスト（#155）: 型と値をランダムに作り、どの型・どの値でも成り立つべき性質を確かめる。
// 失敗したら、rapid が小さくした例と、再現の指定（-rapid.failfile）を出す。生成器は variabletest

const (
	maxDateTime = variabletest.MaxDateTime
	dayMs       = variabletest.DayMs
)

// どの型・どの値・どの並びでも、ワードにして読み戻すと元の値になり、ワードの数は型のワード数と同じ。
// 値は型に合わせても（ConvertValue）変わらない
func TestProperty_ValueWordsRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := variabletest.NewWorld(t, NewVariableStore())
		tv := w.Type(t, "v", 0)
		order := variabletest.Order().Draw(t, "order")
		r := w.Store.TypeResolver()

		words := EncodeWords(tv.Value, tv.DT, order, r)
		if want := tv.DT.WordCountWithResolver(r); len(words) != want {
			t.Fatalf("%s: ワード数 %d, 型のワード数 %d", tv.DT, len(words), want)
		}
		got, err := DecodeWords(words, tv.DT, order, r)
		if err != nil {
			t.Fatalf("%s: %v", tv.DT, err)
		}
		if !reflect.DeepEqual(got, tv.Value) {
			t.Fatalf("%s（%+v）: %#v → %04X → %#v", tv.DT, order, tv.Value, words, got)
		}
		conv, err := ConvertValueWithResolver(tv.Value, tv.DT, r)
		if err != nil || !reflect.DeepEqual(conv, tv.Value) {
			t.Fatalf("%s: 型に合わせると %#v, %v（元は %#v）", tv.DT, conv, err, tv.Value)
		}
	})
}

// 時間と日付は、どの値でも、文字にして読み戻すと元の値になる（負の TIME・端・うるう日を含む）
func TestProperty_TimeTextRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		ms := rapid.Int32().Draw(t, "time")
		if got, err := ParseTIME(FormatTIME(ms)); err != nil || got != ms {
			t.Fatalf("TIME %d → %q → %d, %v", ms, FormatTIME(ms), got, err)
		}
		tod := rapid.Uint32Range(0, dayMs-1).Draw(t, "tod")
		if got, err := ParseTIME_OF_DAY(FormatTIME_OF_DAY(tod)); err != nil || got != tod {
			t.Fatalf("TIME_OF_DAY %d → %q → %d, %v", tod, FormatTIME_OF_DAY(tod), got, err)
		}
		day := rapid.Uint64Range(0, maxDateTime/86400).Draw(t, "date") * 86400
		if got, err := ParseDATE(FormatDATE(day)); err != nil || got != day {
			t.Fatalf("DATE %d → %q → %d, %v", day, FormatDATE(day), got, err)
		}
		dt := rapid.Uint64Range(0, maxDateTime).Draw(t, "dt")
		if got, err := ParseDATE_AND_TIME(FormatDATE_AND_TIME(dt)); err != nil || got != dt {
			t.Fatalf("DATE_AND_TIME %d → %q → %d, %v", dt, FormatDATE_AND_TIME(dt), got, err)
		}
	})
}

// 整数型は、その幅に「符号付きか符号なしのどちらかとして」収まる値だけを受け付け、ビットの並び（2 の補数）として読む。
// Go の整数でも、JSON の数（float64）でも同じ
func TestProperty_ConvertValueIntegerRange(t *testing.T) {
	types := map[DataType]uint{TypeSINT: 8, TypeUSINT: 8, TypeINT: 16, TypeUINT: 16, TypeDINT: 32, TypeUDINT: 32}
	names := []DataType{TypeSINT, TypeUSINT, TypeINT, TypeUINT, TypeDINT, TypeUDINT}
	rapid.Check(t, func(t *rapid.T) {
		dt := rapid.SampledFrom(names).Draw(t, "type")
		bits := types[dt]
		lo, hi := -(int64(1) << (bits - 1)), int64(1)<<bits-1
		// 端の近くを多めに選ぶ
		n := rapid.OneOf(
			rapid.Int64(),
			rapid.Int64Range(lo-3, lo+3),
			rapid.Int64Range(hi-3, hi+3),
			rapid.Int64Range(-3, 3),
		).Draw(t, "n")
		want := n >= lo && n <= hi

		for _, in := range []any{n, float64(n)} {
			got, err := ConvertValue(in, dt)
			if (err == nil) != want {
				t.Fatalf("%s に %T(%d): 受け付けた = %v, want %v（%v）", dt, in, n, err == nil, want, err)
			}
			if err != nil {
				continue
			}
			mask := uint64(1)<<bits - 1
			if pattern := reflect.ValueOf(got); bitsOf(pattern)&mask != uint64(n)&mask {
				t.Fatalf("%s に %d: %#v（ビットの並びが違う）", dt, n, got)
			}
		}
		// 小数のある値は、範囲の中でも受け付けない
		if _, err := ConvertValue(float64(n)+0.5, dt); err == nil && math.Abs(float64(n)) < 1<<52 {
			t.Fatalf("%s に %v を書けた", dt, float64(n)+0.5)
		}
	})
}

func bitsOf(v reflect.Value) uint64 {
	if v.CanInt() {
		return uint64(v.Int())
	}
	return v.Uint()
}

// TIME は、書き方を変えても（T# と TIME#、大文字と小文字、単位の間の _、0 の単位の省略）同じ値に読む
func TestProperty_TimeTextSpellings(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		ms := rapid.Int32().Draw(t, "ms")
		rest := int64(ms)
		sign := ""
		if rest < 0 {
			sign, rest = "-", -rest
		}
		units := []struct {
			name string
			ms   int64
		}{{"d", 86400000}, {"h", 3600000}, {"m", 60000}, {"s", 1000}, {"ms", 1}}
		var parts []string
		for _, u := range units {
			n := rest / u.ms
			rest %= u.ms
			// 0 の単位は、書いても書かなくてもよい
			if n == 0 && !rapid.Bool().Draw(t, "zero."+u.name) {
				continue
			}
			name := u.name
			if rapid.Bool().Draw(t, "upper."+u.name) {
				name = strings.ToUpper(name)
			}
			parts = append(parts, fmt.Sprintf("%d%s", n, name))
		}
		if len(parts) == 0 {
			parts = []string{"0ms"}
		}
		sep := rapid.SampledFrom([]string{"", "_"}).Draw(t, "sep")
		prefix := rapid.SampledFrom([]string{"T#", "t#", "TIME#", "time#"}).Draw(t, "prefix")
		text := prefix + sign + strings.Join(parts, sep)
		got, err := ParseTIME(text)
		if err != nil || got != ms {
			t.Fatalf("%q → %d, %v（want %d）", text, got, err, ms)
		}
	})
}
