package variable

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// プロパティベーステスト（#155）: 型と値をランダムに作り、どの型・どの値でも成り立つべき性質を確かめる。
// 失敗したら、rapid が小さくした例と、再現の指定（-rapid.failfile）を出す。

// typedValue は、型と、その型の値（ホストが持つ形: INT は int16、TIME は FormatTIME の文字、配列は []any、構造体は map）
type typedValue struct {
	dt    DataType
	value any
}

var scalarTypes = []DataType{
	TypeBOOL, TypeSINT, TypeINT, TypeDINT, TypeLINT, TypeUSINT, TypeUINT, TypeUDINT, TypeULINT,
	TypeREAL, TypeLREAL, "STRING[n]", TypeTIME, TypeDATE, TypeTIME_OF_DAY, TypeDATE_AND_TIME,
}

// scalarGen は、スカラー型（STRING[n]・時間と日付を含む）を選び、その型の値を作る
func scalarGen(t *rapid.T, label string) typedValue {
	dt := rapid.SampledFrom(scalarTypes).Draw(t, label+".type")
	if dt == "STRING[n]" {
		dt = DataType(fmt.Sprintf("STRING[%d]", rapid.IntRange(1, 24).Draw(t, label+".len")))
	}
	return typedValue{dt, scalarValue(t, label, dt)}
}

// scalarValue は、スカラー型の値を作る
func scalarValue(t *rapid.T, label string, dt DataType) any {
	switch dt {
	case TypeBOOL:
		return rapid.Bool().Draw(t, label)
	case TypeSINT:
		return rapid.Int8().Draw(t, label)
	case TypeINT:
		return rapid.Int16().Draw(t, label)
	case TypeDINT:
		return rapid.Int32().Draw(t, label)
	case TypeLINT:
		return rapid.Int64().Draw(t, label)
	case TypeUSINT:
		return rapid.Uint8().Draw(t, label)
	case TypeUINT:
		return rapid.Uint16().Draw(t, label)
	case TypeUDINT:
		return rapid.Uint32().Draw(t, label)
	case TypeULINT:
		return rapid.Uint64().Draw(t, label)
	case TypeREAL:
		// NaN は自分と等しくないので除く
		return math.Float32frombits(rapid.Uint32().Filter(func(b uint32) bool { return !math.IsNaN(float64(math.Float32frombits(b))) }).Draw(t, label))
	case TypeLREAL:
		return math.Float64frombits(rapid.Uint64().Filter(func(b uint64) bool { return !math.IsNaN(math.Float64frombits(b)) }).Draw(t, label))
	case TypeTIME:
		return FormatTIME(rapid.Int32().Draw(t, label))
	case TypeDATE:
		return FormatDATE(rapid.Uint64Range(0, maxDateTime/86400).Draw(t, label) * 86400)
	case TypeTIME_OF_DAY:
		return FormatTIME_OF_DAY(rapid.Uint32Range(0, dayMs-1).Draw(t, label))
	case TypeDATE_AND_TIME:
		return FormatDATE_AND_TIME(rapid.Uint64Range(0, maxDateTime).Draw(t, label))
	}
	n, err := ParseStringType(dt)
	if err != nil {
		t.Fatalf("%s: %v", dt, err)
	}
	return stringGen(n).Draw(t, label)
}

// stringGen は、maxBytes バイトまでの文字（NUL を含まない。日本語などの複数バイトの文字も混ぜる）を作る
func stringGen(maxBytes int) *rapid.Generator[string] {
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

// typeWorld は、ランダムに登録した構造体型を持つ変数ストア
type typeWorld struct {
	store   *VariableStore
	structs []string
}

// newTypeWorld は、構造体型を 0〜3 個登録する。フィールドの型は、スカラー・配列・前に登録した構造体型（DAG になる）
func newTypeWorld(t *rapid.T) *typeWorld {
	w := &typeWorld{store: NewVariableStore()}
	n := rapid.IntRange(0, 3).Draw(t, "structs")
	for i := range n {
		name := fmt.Sprintf("S%d", i)
		nf := rapid.IntRange(1, 4).Draw(t, name+".fields")
		fields := make([]StructField, nf)
		for j := range fields {
			fields[j] = StructField{Name: fmt.Sprintf("f%d", j), DataType: w.typeGen(t, fmt.Sprintf("%s.f%d", name, j), 1).dt}
		}
		def, err := NewStructTypeDef(name, fields, w.store.TypeResolver())
		if err != nil {
			t.Fatalf("構造体型 %s: %v", name, err)
		}
		if err := w.store.RegisterStructType(def); err != nil {
			t.Fatal(err)
		}
		w.structs = append(w.structs, name)
	}
	return w
}

// typeGen は、型とその型の値を作る。depth が深いほど、配列・構造体を選びにくくする
func (w *typeWorld) typeGen(t *rapid.T, label string, depth int) typedValue {
	choice := rapid.IntRange(0, 9).Draw(t, label+".shape")
	switch {
	case depth < 3 && choice >= 8:
		return w.arrayGen(t, label, depth)
	case len(w.structs) > 0 && choice >= 6:
		return w.structValue(t, label, rapid.SampledFrom(w.structs).Draw(t, label+".struct"))
	}
	return scalarGen(t, label)
}

// arrayGen は、1〜3 次元の配列（開始の添字は 0 でなくてもよい）と、その値を作る
func (w *typeWorld) arrayGen(t *rapid.T, label string, depth int) typedValue {
	dims := rapid.IntRange(1, 3).Draw(t, label+".dims")
	sizes := make([]int, dims)
	bounds := make([]string, dims)
	for i := range sizes {
		lower := rapid.IntRange(-3, 3).Draw(t, label+".lower")
		sizes[i] = rapid.IntRange(1, 3).Draw(t, label+".size")
		bounds[i] = fmt.Sprintf("%d..%d", lower, lower+sizes[i]-1)
	}
	// 要素の型は 1 つに決め、値だけを要素ごとに作る
	elem := w.typeGen(t, label+".elem", depth+1)
	var build func(level int) any
	build = func(level int) any {
		if level == dims {
			return w.valueOf(t, label+".v", elem.dt)
		}
		arr := make([]any, sizes[level])
		for i := range arr {
			arr[i] = build(level + 1)
		}
		return arr
	}
	return typedValue{DataType(fmt.Sprintf("ARRAY[%s] OF %s", strings.Join(bounds, ", "), elem.dt)), build(0)}
}

// valueOf は、決まった型の値を作る
func (w *typeWorld) valueOf(t *rapid.T, label string, dt DataType) any {
	switch {
	case dt.IsArrayType():
		return w.arrayValue(t, label, dt).value
	case dt.IsStructType():
		return w.structValue(t, label, string(dt)).value
	}
	return scalarValue(t, label, dt)
}

// arrayValue は、決まった配列型の値を作る
func (w *typeWorld) arrayValue(t *rapid.T, label string, dt DataType) typedValue {
	elem, size, err := ParseArrayType(dt)
	if err != nil {
		t.Fatal(err)
	}
	arr := make([]any, size)
	for i := range arr {
		arr[i] = w.valueOf(t, label, elem)
	}
	return typedValue{dt, arr}
}

// structValue は、決まった構造体型の値を作る
func (w *typeWorld) structValue(t *rapid.T, label, name string) typedValue {
	def, err := w.store.TypeResolver().ResolveStructDef(name)
	if err != nil {
		t.Fatal(err)
	}
	m := make(map[string]any, len(def.Fields))
	for _, f := range def.Fields {
		m[f.Name] = w.valueOf(t, label+"."+f.Name, f.DataType)
	}
	return typedValue{DataType(name), m}
}

func orderGen() *rapid.Generator[Order] {
	return rapid.Custom(func(t *rapid.T) Order {
		return Order{
			Endianness: rapid.SampledFrom([]string{Big, Little}).Draw(t, "endianness"),
			ByteOrder:  rapid.SampledFrom([]string{Big, Little}).Draw(t, "byteOrder"),
		}
	})
}

// どの型・どの値・どの並びでも、ワードにして読み戻すと元の値になり、ワードの数は型のワード数と同じ。
// 値は型に合わせても（ConvertValue）変わらない
func TestProperty_ValueWordsRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		w := newTypeWorld(t)
		tv := w.typeGen(t, "v", 0)
		order := orderGen().Draw(t, "order")
		r := w.store.TypeResolver()

		words := EncodeWords(tv.value, tv.dt, order, r)
		if want := tv.dt.WordCountWithResolver(r); len(words) != want {
			t.Fatalf("%s: ワード数 %d, 型のワード数 %d", tv.dt, len(words), want)
		}
		got, err := DecodeWords(words, tv.dt, order, r)
		if err != nil {
			t.Fatalf("%s: %v", tv.dt, err)
		}
		if !reflect.DeepEqual(got, tv.value) {
			t.Fatalf("%s（%+v）: %#v → %04X → %#v", tv.dt, order, tv.value, words, got)
		}
		conv, err := ConvertValueWithResolver(tv.value, tv.dt, r)
		if err != nil || !reflect.DeepEqual(conv, tv.value) {
			t.Fatalf("%s: 型に合わせると %#v, %v（元は %#v）", tv.dt, conv, err, tv.value)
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
