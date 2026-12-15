package variable

import (
	"strings"
	"testing"
)

// 配列の要素・ほかの構造体のフィールドとして使われている構造体型は、消せない（#154 HC3）。
// 以前は、変数の型が名前と完全に一致するときだけ断っていて、消したあとその変数に書けなくなった
func TestDeleteStructType_RefusesWhenUsedIndirectly(t *testing.T) {
	newStore := func(t *testing.T) *VariableStore {
		t.Helper()
		s := NewVariableStore()
		m, err := NewStructTypeDef("M", []StructField{{Name: "x", DataType: TypeINT}}, s.TypeResolver())
		if err != nil {
			t.Fatal(err)
		}
		s.RegisterStructType(m)
		return s
	}

	t.Run("配列の要素", func(t *testing.T) {
		s := newStore(t)
		if _, err := s.CreateVariable("arr", DataType("ARRAY[0..1] OF M"), nil); err != nil {
			t.Fatal(err)
		}
		err := s.DeleteStructType("M")
		if err == nil || !strings.Contains(err.Error(), "arr") {
			t.Errorf("err = %v, 使っている変数 arr を挙げて断ってほしい", err)
		}
	})

	t.Run("ほかの構造体型のフィールド", func(t *testing.T) {
		s := newStore(t)
		n, err := NewStructTypeDef("N", []StructField{{Name: "m", DataType: DataType("M")}}, s.TypeResolver())
		if err != nil {
			t.Fatal(err)
		}
		s.RegisterStructType(n)
		err = s.DeleteStructType("M")
		if err == nil || !strings.Contains(err.Error(), "N") {
			t.Errorf("err = %v, 使っている構造体型 N を挙げて断ってほしい", err)
		}
		// 使っている型を消せば、消せる
		if err := s.DeleteStructType("N"); err != nil {
			t.Fatal(err)
		}
		if err := s.DeleteStructType("M"); err != nil {
			t.Errorf("使われなくなった型を消せない: %v", err)
		}
	})

	t.Run("多次元配列のフィールド", func(t *testing.T) {
		s := newStore(t)
		n, err := NewStructTypeDef("N", []StructField{{Name: "ms", DataType: DataType("ARRAY[0..1, 0..1] OF M")}}, s.TypeResolver())
		if err != nil {
			t.Fatal(err)
		}
		s.RegisterStructType(n)
		if err := s.DeleteStructType("M"); err == nil {
			t.Error("多次元配列のフィールドで使われている型を消せてしまった")
		}
	})
}
