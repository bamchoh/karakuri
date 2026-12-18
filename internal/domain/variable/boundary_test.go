package variable

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"testing"
)

// ミューテーションテスト（境界の比較を 1 つずらしても気づかなかったところ）から足した、境界のちょうどの値のテスト（#157）

// Go の整数で渡した値（スクリプト・OPC UA から来る）も、幅の端のちょうどまでは受け付け、1 つ外は断る。
// 以前のテストは JSON の数（float64）だけで、整数の経路の端を確かめていなかった
func TestConvertValue_IntegerInputBoundaries(t *testing.T) {
	cases := []struct {
		dt       DataType
		min, max int64 // 受け付ける端（符号付きの最小・符号なしの最大）
	}{
		{TypeSINT, -128, 255},
		{TypeUSINT, -128, 255},
		{TypeINT, -32768, 65535},
		{TypeUINT, -32768, 65535},
		{TypeDINT, -2147483648, 4294967295},
		{TypeUDINT, -2147483648, 4294967295},
	}
	for _, c := range cases {
		for _, v := range []interface{}{c.min, int32(c.min), c.max, uint64(c.max)} {
			if _, err := ConvertValue(v, c.dt); err != nil {
				t.Errorf("%s に %T(%v) を書けない: %v", c.dt, v, v, err)
			}
		}
		for _, v := range []interface{}{c.min - 1, c.max + 1, uint64(c.max + 1)} {
			_, err := ConvertValue(v, c.dt)
			if !errors.Is(err, ErrOutOfRange) {
				t.Errorf("%s に %T(%v) を書けた（範囲の外のエラーのはず）: %v", c.dt, v, v, err)
			}
		}
	}
}

// 2^63 以上の実数を ULINT に書くと、その値になる（int64 を経由すると、あふれて別の値になる）
func TestConvertValue_ULINTFromLargeFloat(t *testing.T) {
	got, err := ConvertValue(1e19, TypeULINT)
	if err != nil {
		t.Fatal(err)
	}
	if got != uint64(10000000000000000000) {
		t.Errorf("ULINT に 1e19 を書いて %v", got)
	}
	got, err = ConvertValue(-1.0, TypeLINT)
	if err != nil || got != int64(-1) {
		t.Errorf("LINT に -1.0 を書いて %v, %v", got, err)
	}
}

// 無限大は「整数ではない」で断る（範囲の外ではない。OPC UA は BadTypeMismatch を返す）
func TestConvertValue_InfIsNotAnInteger(t *testing.T) {
	for _, f := range []float64{math.Inf(1), math.Inf(-1), math.NaN()} {
		_, err := ConvertValue(f, TypeINT)
		if err == nil || errors.Is(err, ErrOutOfRange) {
			t.Errorf("INT に %v を書いて %v（整数でないエラーのはず）", f, err)
		}
	}
}

// LINT / ULINT はワード 4 つと行き来する（両方の並びで）。以前は、ワードから読む側を確かめていなかった
func TestWordsToValue_64BitIntegers(t *testing.T) {
	for _, order := range []Order{{Endianness: Big}, {Endianness: Little}} {
		for _, c := range []struct {
			dt DataType
			v  interface{}
		}{
			{TypeLINT, int64(math.MinInt64)},
			{TypeLINT, int64(-2)},
			{TypeLINT, int64(0x0102030405060708)},
			{TypeULINT, uint64(math.MaxUint64)},
			{TypeULINT, uint64(0x0102030405060708)},
		} {
			words := ValueToWords(c.v, c.dt, order)
			if len(words) != 4 {
				t.Fatalf("%s のワード数 %d", c.dt, len(words))
			}
			got, err := WordsToValue(words, c.dt, order)
			if err != nil || got != c.v {
				t.Errorf("%s %v（%s）: ワード %04X から読んで %v, %v", c.dt, c.v, order.Endianness, words, got, err)
			}
		}
	}
	// 0x0102030405060708 の上位ワードが先
	if w := ValueToWords(int64(0x0102030405060708), TypeLINT, Order{Endianness: Big}); !reflect.DeepEqual(w, []uint16{0x0102, 0x0304, 0x0506, 0x0708}) {
		t.Errorf("上位ワードが先の並び: %04X", w)
	}
}

// 奇数バイトの STRING[n] は、最後のワードの後ろのバイトを 0 にする（両方の文字の並びで）
func TestStringOddLength(t *testing.T) {
	big := ValueToWords("abc", "STRING[3]", Order{})
	if !reflect.DeepEqual(big, []uint16{0x6162, 0x6300}) {
		t.Errorf("上位バイトが先: %04X", big)
	}
	little := ValueToWords("abc", "STRING[3]", Order{ByteOrder: Little})
	if !reflect.DeepEqual(little, []uint16{0x6261, 0x0063}) {
		t.Errorf("下位バイトが先: %04X", little)
	}
	for _, order := range []Order{{}, {ByteOrder: Little}} {
		got, err := WordsToValue(ValueToWords("abc", "STRING[3]", order), "STRING[3]", order)
		if err != nil || got != "abc" {
			t.Errorf("読み戻して %q, %v", got, err)
		}
	}
}

// 型の書き方の端: STRING[1] と STRING[65535] は型、STRING[0] と STRING[65536] は型ではない
func TestStringType_LengthBoundaries(t *testing.T) {
	for _, s := range []DataType{"STRING[1]", "STRING[65535]"} {
		if !s.IsStringType() || !s.IsValid() {
			t.Errorf("%s を型として読まない", s)
		}
	}
	for _, s := range []DataType{"STRING[0]", "STRING[65536]", "STRING[-1]"} {
		if s.IsStringType() || s.IsValid() {
			t.Errorf("%s を型として読んだ", s)
		}
	}
}

// 配列の範囲の端: 要素 1 つの配列（ARRAY[3..3]）は作れ、大きさ 0 の旧形式は作れない
func TestArrayType_SizeBoundaries(t *testing.T) {
	elem, size, err := ParseArrayType("ARRAY[3..3] OF INT")
	if err != nil || elem != TypeINT || size != 1 {
		t.Errorf("ARRAY[3..3] OF INT: %v %d %v", elem, size, err)
	}
	elem, size, err = ParseArrayType("ARRAY[INT;1]")
	if err != nil || elem != TypeINT || size != 1 {
		t.Errorf("ARRAY[INT;1]: %v %d %v", elem, size, err)
	}
	for _, dt := range []DataType{"ARRAY[INT;0]", "ARRAY[INT;-1]", "ARRAY[4..3] OF INT"} {
		if _, _, err := ParseArrayType(dt); err == nil {
			t.Errorf("%s を読めた", dt)
		}
	}
}

// ワード数の上限（MaxVariableWords）は、ちょうどなら作れ、1 つ超えたら作れない
func TestWordCount_LimitBoundaries(t *testing.T) {
	half := MaxVariableWords / 2
	if err := CheckWordCount(DataType(fmt.Sprintf("ARRAY[1..%d] OF DINT", half)), nil); err != nil {
		t.Errorf("ちょうど上限の配列を断った: %v", err)
	}
	if err := CheckWordCount(DataType(fmt.Sprintf("ARRAY[1..%d] OF DINT", half+1)), nil); err == nil {
		t.Error("上限を超える配列を断らない")
	}

	full := StructField{Name: "a", DataType: DataType(fmt.Sprintf("ARRAY[1..%d] OF INT", MaxVariableWords))}
	def, err := NewStructTypeDef("Full", []StructField{full}, nil)
	if err != nil || def.WordCount != MaxVariableWords {
		t.Fatalf("ちょうど上限の構造体型: %v, %v", def, err)
	}
	if _, err := NewStructTypeDef("Over", []StructField{full, {Name: "b", DataType: TypeBOOL}}, nil); err == nil {
		t.Error("上限を超える構造体型を断らない")
	}

	// 上限ちょうどの構造体型は、変数の型としても使える
	r := &mockTypeResolver{defs: map[string]*StructTypeDef{"Full": def}}
	if err := CheckWordCount("Full", r); err != nil {
		t.Errorf("ちょうど上限の構造体型の変数を断った: %v", err)
	}
}
