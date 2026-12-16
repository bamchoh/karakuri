package variable

import (
	"math"
	"testing"
)

// TIME の文字の読み方（#154 HC4・HC20）
func TestParseTIME_Strict(t *testing.T) {
	ok := []struct {
		in   string
		want int32
	}{
		{"T#-5s", -5000},
		{"T#-1h30m", -5400000},
		{"t#1S", 1000},
		{"T#1H2M3S4MS", 3723004},
		{"TIME#1s", 1000},
		{"time#250ms", 250},
		{"T#1d_2h", 93600000},
		{"T#1.5s", 1500},
		{"T#0.001s", 1},
		{"T#24d20h31m23s647ms", math.MaxInt32},
		{"T#-24d20h31m23s648ms", math.MinInt32},
	}
	for _, c := range ok {
		got, err := ParseTIME(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseTIME(%q) = (%d, %v), want %d", c.in, got, err, c.want)
		}
	}
	bad := []string{
		"T#25d", // int32 に収まらない（以前は黙って負になった）
		"T#24d20h31m23s648ms",
		"T#5x", // 単位でない文字（以前は無視した）
		"T#1s garbage",
		"T#abc1s",
		"T#1s1s", // 同じ単位が 2 回
		"T#1s1m", // 大きい単位が後ろ
		"T#-",
		"T#--1s",
		"T#1", // 単位がない
	}
	for _, in := range bad {
		if got, err := ParseTIME(in); err == nil {
			t.Errorf("ParseTIME(%q) = %d, エラーにしてほしい", in, got)
		}
	}
}

// 負の TIME は、文字にして読み直しても符号を保つ
func TestTIME_NegativeRoundTrip(t *testing.T) {
	for _, ms := range []int32{-1, -1000, -5400500, math.MinInt32, math.MaxInt32, 86400000 * 3} {
		s := FormatTIME(ms)
		got, err := ParseTIME(s)
		if err != nil || got != ms {
			t.Errorf("ParseTIME(FormatTIME(%d) = %q) = (%d, %v)", ms, s, got, err)
		}
	}
	if got := FormatTIME(-5400500); got != "T#-1h30m500ms" {
		t.Errorf("FormatTIME(-5400500) = %q", got)
	}
	// レジスタを通しても符号を保つ
	words := ValueToWords("T#-5s", TypeTIME, Order{Endianness: "big"})
	v, err := WordsToValue(words, TypeTIME, Order{Endianness: "big"})
	if err != nil || v != "T#-5s" {
		t.Errorf("T#-5s をレジスタに通すと %v (%v)", v, err)
	}
}

// TIME_OF_DAY は、どのミリ秒も文字にして読み直すと同じ値（以前は 0.6% の値が 1ms ずれた。#154 HC5）
func TestTIME_OF_DAY_EveryMillisecondRoundTrips(t *testing.T) {
	for ms := uint32(0); ms < 86400000; ms += 997 {
		for _, m := range []uint32{ms, ms + 1, ms + 999} {
			if m >= 86400000 {
				continue
			}
			s := FormatTIME_OF_DAY(m)
			got, err := ParseTIME_OF_DAY(s)
			if err != nil || got != m {
				t.Fatalf("ParseTIME_OF_DAY(FormatTIME_OF_DAY(%d) = %q) = (%d, %v)", m, s, got, err)
			}
		}
	}
}

// 余分な文字・範囲外は断る（#154 HC20）
func TestParseDateTime_RejectsJunk(t *testing.T) {
	bad := map[string]func(string) error{
		"TOD#12:30:15:99":           func(s string) error { _, err := ParseTIME_OF_DAY(s); return err },
		"TOD#12:30:15x":             func(s string) error { _, err := ParseTIME_OF_DAY(s); return err },
		"TOD#12":                    func(s string) error { _, err := ParseTIME_OF_DAY(s); return err },
		"DT#2024-01-01-12:30:15-99": func(s string) error { _, err := ParseDATE_AND_TIME(s); return err },
		"D#1969-12-31":              func(s string) error { _, err := ParseDATE(s); return err },
		"DT#1969-12-31-23:59:59":    func(s string) error { _, err := ParseDATE_AND_TIME(s); return err },
	}
	for in, f := range bad {
		if f(in) == nil {
			t.Errorf("%q をエラーにしてほしい", in)
		}
	}
	good := map[string]func(string) error{
		"TIME_OF_DAY#12:30:15.5":            func(s string) error { _, err := ParseTIME_OF_DAY(s); return err },
		"tod#12:30":                         func(s string) error { _, err := ParseTIME_OF_DAY(s); return err },
		"DATE#2024-01-15":                   func(s string) error { _, err := ParseDATE(s); return err },
		"DATE_AND_TIME#2024-01-15-12:30:15": func(s string) error { _, err := ParseDATE_AND_TIME(s); return err },
	}
	for in, f := range good {
		if err := f(in); err != nil {
			t.Errorf("%q を読めない: %v", in, err)
		}
	}
}

// 読めない文字列は、時間・日付の変数に書けない（以前は書けて、レジスタには 0 が書かれた。#154 HC6）
func TestConvertValue_TimeTypesRejectGarbage(t *testing.T) {
	for _, dt := range []DataType{TypeTIME, TypeDATE, TypeTIME_OF_DAY, TypeDATE_AND_TIME} {
		if v, err := ConvertValue("hello", dt); err == nil {
			t.Errorf("ConvertValue(hello, %s) = %v, エラーにしてほしい", dt, v)
		}
	}
	for in, dt := range map[string]DataType{"T#-5s": TypeTIME, "D#2024-01-15": TypeDATE, "TOD#12:00:00": TypeTIME_OF_DAY, "DT#2024-01-15-12:00:00": TypeDATE_AND_TIME} {
		if v, err := ConvertValue(in, dt); err != nil || v != in {
			t.Errorf("ConvertValue(%q, %s) = (%v, %v)", in, dt, v, err)
		}
	}
}

// レジスタにどんな値が入っていても、変数の値（文字）にでき、その文字は読み戻せる（#154 HC18）。
// 読み戻せない文字にすると、変数への反映が失敗して、同期が止まる
func TestTimeTypes_AnyRegisterValueGivesReadableText(t *testing.T) {
	words2 := [][]uint16{{0, 0}, {0xFFFF, 0xFFFF}, {0x8000, 0}, {0x7FFF, 0xFFFF}, {0x0526, 0x5C00}}
	words4 := [][]uint16{{0, 0, 0, 0}, {0xFFFF, 0xFFFF, 0xFFFF, 0xFFFF}, {0x8000, 0, 0, 0}, {0, 0, 0x0001, 0x5180 + 1}, {0, 0x00FF, 0xFFFF, 0xFFFF}}
	check := func(dt DataType, words []uint16) {
		v, err := WordsToValue(words, dt, Order{Endianness: "big"})
		if err != nil {
			t.Errorf("%s %04X: %v", dt, words, err)
			return
		}
		if _, err := ConvertValue(v, dt); err != nil {
			t.Errorf("%s %04X → %q を読み戻せない: %v", dt, words, v, err)
		}
	}
	for _, w := range words2 {
		check(TypeTIME, w)
		check(TypeTIME_OF_DAY, w)
	}
	for _, w := range words4 {
		check(TypeDATE, w)
		check(TypeDATE_AND_TIME, w)
	}
}
