package variable

import (
	"math"
	"math/rand"
	"reflect"
	"testing"
)

// sameValue は reflect.DeepEqual と同じだが、同じ型の NaN どうしを等しいとする
func sameValue(a, b interface{}) bool {
	switch x := a.(type) {
	case float32:
		y, ok := b.(float32)
		return ok && (x == y || math.IsNaN(float64(x)) && math.IsNaN(float64(y)))
	case float64:
		y, ok := b.(float64)
		return ok && (x == y || math.IsNaN(x) && math.IsNaN(y))
	case []interface{}:
		y, ok := b.([]interface{})
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !sameValue(x[i], y[i]) {
				return false
			}
		}
		return true
	case map[string]interface{}:
		y, ok := b.(map[string]interface{})
		if !ok || len(x) != len(y) {
			return false
		}
		for k := range x {
			if !sameValue(x[k], y[k]) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(a, b)
}

// DecodeWords が返す値は、ConvertValue を通した形と同じ（変換し直しても変わらない）。
// レジスタから読んだ値は変換を省いて変数に入れる（UpdateDecodedValueDeferred。#154 PCP7）ので、それが正しいことを確かめる
func TestDecodeWords_AlreadyConverted(t *testing.T) {
	s := NewVariableStore()
	inner, err := NewStructTypeDef("Inner", []StructField{{Name: "s", DataType: "STRING[5]"}, {Name: "t", DataType: TypeTIME}}, s.TypeResolver())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterStructType(inner); err != nil {
		t.Fatal(err)
	}
	outer, err := NewStructTypeDef("Outer", []StructField{
		{Name: "a", DataType: TypeINT}, {Name: "in", DataType: "Inner"}, {Name: "arr", DataType: "ARRAY[1..2, 0..1] OF REAL"},
	}, s.TypeResolver())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterStructType(outer); err != nil {
		t.Fatal(err)
	}
	types := append(AllDataTypes(), "STRING[7]", "ARRAY[0..3] OF DINT", "ARRAY[0..1] OF Outer", "Outer", "ARRAY[0..2] OF BOOL")
	r := rand.New(rand.NewSource(1))
	for _, dt := range types {
		n := dt.WordCountWithResolver(s.TypeResolver())
		for range 200 {
			words := make([]uint16, n)
			for i := range words {
				words[i] = uint16(r.Intn(1 << 16))
			}
			for _, order := range []Order{{}, {Endianness: "little", ByteOrder: "little"}} {
				decoded, err := DecodeWords(words, dt, order, s.TypeResolver())
				if err != nil {
					continue
				}
				converted, err := ConvertValueWithResolver(decoded, dt, s.TypeResolver())
				if err != nil {
					t.Fatalf("%s: 読んだ値 %#v を変換できない: %v", dt, decoded, err)
				}
				if !sameValue(decoded, converted) {
					t.Fatalf("%s: 変換で変わった\n読んだ値 %#v\n変換後 %#v", dt, decoded, converted)
				}
			}
		}
	}
}
