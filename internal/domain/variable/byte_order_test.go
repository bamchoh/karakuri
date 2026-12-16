package variable

import (
	"reflect"
	"testing"
)

// STRING の 1 ワードの中の文字の並び（#154 PCP1）。
// 以前は、並びの設定によらず、いつも先の文字が上位バイトだった（MELSEC は下位バイトが先）
func TestString_ByteOrder(t *testing.T) {
	dt := DataType("STRING[4]")
	cases := []struct {
		order Order
		want  []uint16
	}{
		{Order{}, []uint16{0x4142, 0x4300}},                   // 空は上位バイトが先（これまでと同じ）
		{Order{ByteOrder: Big}, []uint16{0x4142, 0x4300}},     // 上位バイトが先
		{Order{ByteOrder: Little}, []uint16{0x4241, 0x0043}},  // 下位バイトが先（MELSEC）
		{Order{Endianness: Little}, []uint16{0x4142, 0x4300}}, // ワードの並びは、文字列には効かない
		{Order{Endianness: Little, ByteOrder: Little}, []uint16{0x4241, 0x0043}},
	}
	for _, c := range cases {
		got := ValueToWords("ABC", dt, c.order)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: ValueToWords = %#04x, want %#04x", c.order, got, c.want)
		}
		back, err := WordsToValue(got, dt, c.order)
		if err != nil || back != "ABC" {
			t.Errorf("%+v: WordsToValue = %v, %v", c.order, back, err)
		}
	}
}

// 構造体のフィールド・配列の要素の STRING にも、並びが効く
func TestString_ByteOrderInsideStructAndArray(t *testing.T) {
	order := Order{Endianness: Little, ByteOrder: Little}
	arr := EncodeWords([]interface{}{"AB", "CD"}, DataType("ARRAY[0..1] OF STRING[2]"), order, nil)
	if want := []uint16{0x4241, 0x4443}; !reflect.DeepEqual(arr, want) {
		t.Errorf("配列 = %#04x, want %#04x", arr, want)
	}
	back, err := DecodeWords(arr, DataType("ARRAY[0..1] OF STRING[2]"), order, nil)
	if err != nil || !reflect.DeepEqual(back, []interface{}{"AB", "CD"}) {
		t.Errorf("配列を読み戻す = %v, %v", back, err)
	}

	def, err := NewStructTypeDef("S", []StructField{{Name: "n", DataType: TypeDINT}, {Name: "s", DataType: "STRING[2]"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	words := StructValueToWords(map[string]interface{}{"n": int32(0x00010002), "s": "AB"}, def, order, nil)
	if want := []uint16{0x0002, 0x0001, 0x4241}; !reflect.DeepEqual(words, want) {
		t.Errorf("構造体 = %#04x, want %#04x", words, want)
	}
}
