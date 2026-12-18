// Package variabletest は、プロパティベーステスト（pgregory.net/rapid）で使う、変数の型と値の生成器。
// テストだけが import する（exe には入らない）。#155
package variabletest

import (
	"fmt"
	"math"
	"strings"

	"karakuri/internal/domain/variable"

	"pgregory.net/rapid"
)

// MaxDateTime は、DATE・DATE_AND_TIME の文字で書ける最後の秒（9999-12-31 23:59:59）
const MaxDateTime = 253402300799

// DayMs は 1 日のミリ秒
const DayMs = 24 * 60 * 60 * 1000

// TypedValue は、型と、その型の値（ホストが持つ形: INT は int16、TIME は FormatTIME の文字、配列は []any、構造体は map）
type TypedValue struct {
	DT    variable.DataType
	Value any
}

var scalarTypes = []variable.DataType{
	variable.TypeBOOL, variable.TypeSINT, variable.TypeINT, variable.TypeDINT, variable.TypeLINT,
	variable.TypeUSINT, variable.TypeUINT, variable.TypeUDINT, variable.TypeULINT,
	variable.TypeREAL, variable.TypeLREAL, "STRING[n]",
	variable.TypeTIME, variable.TypeDATE, variable.TypeTIME_OF_DAY, variable.TypeDATE_AND_TIME,
}

// Scalar は、スカラー型（STRING[n]・時間と日付を含む）を選び、その型の値を作る
func Scalar(t *rapid.T, label string) TypedValue {
	dt := rapid.SampledFrom(scalarTypes).Draw(t, label+".type")
	if dt == "STRING[n]" {
		dt = variable.DataType(fmt.Sprintf("STRING[%d]", rapid.IntRange(1, 24).Draw(t, label+".len")))
	}
	return TypedValue{dt, ScalarValue(t, label, dt)}
}

// ScalarValue は、スカラー型の値を作る
func ScalarValue(t *rapid.T, label string, dt variable.DataType) any {
	switch dt {
	case variable.TypeBOOL:
		return rapid.Bool().Draw(t, label)
	case variable.TypeSINT:
		return rapid.Int8().Draw(t, label)
	case variable.TypeINT:
		return rapid.Int16().Draw(t, label)
	case variable.TypeDINT:
		return rapid.Int32().Draw(t, label)
	case variable.TypeLINT:
		return rapid.Int64().Draw(t, label)
	case variable.TypeUSINT:
		return rapid.Uint8().Draw(t, label)
	case variable.TypeUINT:
		return rapid.Uint16().Draw(t, label)
	case variable.TypeUDINT:
		return rapid.Uint32().Draw(t, label)
	case variable.TypeULINT:
		return rapid.Uint64().Draw(t, label)
	case variable.TypeREAL:
		// NaN は自分と等しくないので除く
		return math.Float32frombits(rapid.Uint32().Filter(func(b uint32) bool { return !math.IsNaN(float64(math.Float32frombits(b))) }).Draw(t, label))
	case variable.TypeLREAL:
		return math.Float64frombits(rapid.Uint64().Filter(func(b uint64) bool { return !math.IsNaN(math.Float64frombits(b)) }).Draw(t, label))
	case variable.TypeTIME:
		return variable.FormatTIME(rapid.Int32().Draw(t, label))
	case variable.TypeDATE:
		return variable.FormatDATE(rapid.Uint64Range(0, MaxDateTime/86400).Draw(t, label) * 86400)
	case variable.TypeTIME_OF_DAY:
		return variable.FormatTIME_OF_DAY(rapid.Uint32Range(0, DayMs-1).Draw(t, label))
	case variable.TypeDATE_AND_TIME:
		return variable.FormatDATE_AND_TIME(rapid.Uint64Range(0, MaxDateTime).Draw(t, label))
	}
	n, err := variable.ParseStringType(dt)
	if err != nil {
		t.Fatalf("%s: %v", dt, err)
	}
	return String(n).Draw(t, label)
}

// String は、maxBytes バイトまでの文字（NUL を含まない。日本語などの複数バイトの文字も混ぜる）を作る
func String(maxBytes int) *rapid.Generator[string] {
	return rapid.Custom(func(t *rapid.T) string {
		runes := rapid.SliceOfN(rapid.SampledFrom([]rune("aZ09 #.-あ漢é😀")), 0, maxBytes).Draw(t, "runes")
		var b strings.Builder
		for _, r := range runes {
			if b.Len()+len(string(r)) > maxBytes {
				break
			}
			b.WriteRune(r)
		}
		return b.String()
	})
}

// World は、ランダムに登録した構造体型を持つ変数ストア
type World struct {
	Store   *variable.VariableStore
	Structs []string
}

// NewWorld は、store に構造体型を 0〜3 個登録する。フィールドの型は、スカラー・配列・前に登録した構造体型（DAG になる）
func NewWorld(t *rapid.T, store *variable.VariableStore) *World {
	w := &World{Store: store}
	n := rapid.IntRange(0, 3).Draw(t, "structs")
	for i := range n {
		name := fmt.Sprintf("S%d", i)
		nf := rapid.IntRange(1, 4).Draw(t, name+".fields")
		fields := make([]variable.StructField, nf)
		for j := range fields {
			fields[j] = variable.StructField{Name: fmt.Sprintf("f%d", j), DataType: w.Type(t, fmt.Sprintf("%s.f%d", name, j), 1).DT}
		}
		def, err := variable.NewStructTypeDef(name, fields, store.TypeResolver())
		if err != nil {
			t.Fatalf("構造体型 %s: %v", name, err)
		}
		if err := store.RegisterStructType(def); err != nil {
			t.Fatal(err)
		}
		w.Structs = append(w.Structs, name)
	}
	return w
}

// Type は、型とその型の値を作る。depth が深いほど、配列を選ばない（3 段まで）
func (w *World) Type(t *rapid.T, label string, depth int) TypedValue {
	choice := rapid.IntRange(0, 9).Draw(t, label+".shape")
	switch {
	case depth < 3 && choice >= 8:
		return w.array(t, label, depth)
	case len(w.Structs) > 0 && choice >= 6:
		name := rapid.SampledFrom(w.Structs).Draw(t, label+".struct")
		return TypedValue{variable.DataType(name), w.ValueOf(t, label, variable.DataType(name))}
	}
	return Scalar(t, label)
}

// array は、1〜3 次元の配列（開始の添字は 0 でなくてもよい）と、その値を作る
func (w *World) array(t *rapid.T, label string, depth int) TypedValue {
	dims := rapid.IntRange(1, 3).Draw(t, label+".dims")
	bounds := make([]string, dims)
	for i := range bounds {
		lower := rapid.IntRange(-3, 3).Draw(t, label+".lower")
		size := rapid.IntRange(1, 3).Draw(t, label+".size")
		bounds[i] = fmt.Sprintf("%d..%d", lower, lower+size-1)
	}
	elem := w.Type(t, label+".elem", depth+1)
	dt := variable.DataType(fmt.Sprintf("ARRAY[%s] OF %s", strings.Join(bounds, ", "), elem.DT))
	return TypedValue{dt, w.ValueOf(t, label, dt)}
}

// ValueOf は、決まった型の値を作る（型から直接作る。型を選び直して探す作りにすると、rapid が例を小さくするときに、
// 同じ型しか出なくなって値を作れない）
func (w *World) ValueOf(t *rapid.T, label string, dt variable.DataType) any {
	switch {
	case dt.IsArrayType():
		elem, size, err := variable.ParseArrayType(dt)
		if err != nil {
			t.Fatal(err)
		}
		arr := make([]any, size)
		for i := range arr {
			arr[i] = w.ValueOf(t, label, elem)
		}
		return arr
	case dt.IsStructType():
		def, err := w.Store.TypeResolver().ResolveStructDef(string(dt))
		if err != nil {
			t.Fatal(err)
		}
		m := make(map[string]any, len(def.Fields))
		for _, f := range def.Fields {
			m[f.Name] = w.ValueOf(t, label+"."+f.Name, f.DataType)
		}
		return m
	}
	return ScalarValue(t, label, dt)
}

// Order は、ワードの並びと文字の並びを作る
func Order() *rapid.Generator[variable.Order] {
	return rapid.Custom(func(t *rapid.T) variable.Order {
		return variable.Order{
			Endianness: rapid.SampledFrom([]string{variable.Big, variable.Little}).Draw(t, "endianness"),
			ByteOrder:  rapid.SampledFrom([]string{variable.Big, variable.Little}).Draw(t, "byteOrder"),
		}
	})
}
