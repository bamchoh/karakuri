package variable

import (
	"testing"
	"time"
)

func newStoreWithMotor(t *testing.T) *VariableStore {
	t.Helper()
	s := NewVariableStore()
	def, err := NewStructTypeDef("Motor", []StructField{
		{Name: "speed", DataType: TypeINT},
		{Name: "on", DataType: TypeBOOL},
	}, s.TypeResolver())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterStructType(def); err != nil {
		t.Fatal(err)
	}
	return s
}

// 配列・構造体の変数も、変換できない初期値ではエラーにする（以前は黙って既定値で作った。#154 HC11）
func TestCreateVariable_BadCompositeInitialValueIsAnError(t *testing.T) {
	s := newStoreWithMotor(t)
	cases := []struct {
		name string
		dt   DataType
		init interface{}
	}{
		{"配列の要素が範囲外", "ARRAY[0..2] OF INT", []interface{}{1, 70000, 3}},
		{"配列の大きさが違う", "ARRAY[0..2] OF INT", []interface{}{1, 2}},
		{"配列に配列でない値", "ARRAY[0..2] OF INT", "abc"},
		{"構造体に構造体でない値", "Motor", 5},
		{"構造体のフィールドが範囲外", "Motor", map[string]interface{}{"speed": 70000}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := s.CreateVariable("V_"+c.name, c.dt, c.init); err == nil {
				t.Errorf("エラーにならなかった")
			}
			if _, err := s.GetVariableByName("V_" + c.name); err == nil {
				t.Errorf("変数ができてしまった")
			}
		})
	}
}

// 構造体にないフィールドの名前で書くとエラー（以前は黙って捨て、ほかのフィールドが既定値に戻った。#154 HC12）
func TestUpdateValue_UnknownStructFieldIsAnError(t *testing.T) {
	s := newStoreWithMotor(t)
	v, err := s.CreateVariable("M", "Motor", map[string]interface{}{"speed": 10, "on": true})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateValue(v.ID, map[string]interface{}{"sped": 5}); err == nil {
		t.Fatal("ないフィールドへの書き込みがエラーにならなかった")
	}
	got, _ := s.GetVariable(v.ID)
	m := got.Value.(map[string]interface{})
	if m["speed"] != int16(10) || m["on"] != true {
		t.Errorf("値が変わった: %v", m)
	}
	// 書かなかったフィールドは既定値（これまでどおり）
	if err := s.UpdateValue(v.ID, map[string]interface{}{"speed": 5}); err != nil {
		t.Fatal(err)
	}
}

// フィールドパスの読めない添字はエラーにする（以前は [0] に黙って書いた。#154 HC13）
func TestUpdateFieldValue_BadPathIsAnError(t *testing.T) {
	s := newStoreWithMotor(t)
	v, err := s.CreateVariable("A", "ARRAY[0..2] OF Motor", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"[x]", "[1.9]", "[]", "[1", "[1]]", "[1]speed", "[1]..speed", "[1].", "speed]"} {
		if err := s.UpdateFieldValue(v.ID, path, 7); err == nil {
			t.Errorf("パス %q がエラーにならなかった", path)
		}
		if _, err := s.ReadFieldValue("A", path); err == nil {
			t.Errorf("パス %q の読み取りがエラーにならなかった", path)
		}
	}
	got, _ := s.GetVariable(v.ID)
	if m := got.Value.([]interface{})[0].(map[string]interface{}); m["speed"] != int16(0) {
		t.Errorf("[0] が書き換わった: %v", m)
	}
	// 正しいパスは書ける（空白を挟んだ添字も）
	for _, path := range []string{"[1].speed", "[ 2 ].speed"} {
		if err := s.UpdateFieldValue(v.ID, path, 7); err != nil {
			t.Errorf("パス %q: %v", path, err)
		}
	}
}

// STRING の長さは 1 以上（#154 HC14）
func TestCreateVariable_StringLengthMustBePositive(t *testing.T) {
	s := NewVariableStore()
	for _, dt := range []DataType{"STRING[0]", "STRING[-2]", "STRING[65536]"} {
		if _, err := s.CreateVariable("S"+string(dt), dt, nil); err == nil {
			t.Errorf("%s を作れてしまった", dt)
		}
	}
	if _, err := s.CreateVariable("S1", "STRING[1]", nil); err != nil {
		t.Errorf("STRING[1]: %v", err)
	}
}

// 大きすぎる型は、値を作る前に断る（以前は ARRAY[0..999999999] OF LREAL でメモリを使い切った。#154 HC16）
func TestHugeTypesAreRejectedQuickly(t *testing.T) {
	s := newStoreWithMotor(t)
	huge := []DataType{
		"ARRAY[0..999999999] OF LREAL",
		"ARRAY[0..99999, 0..99999] OF INT",
		"ARRAY[0..999999, 0..999999, 0..999999] OF INT",
		"ARRAY[0..999999] OF Motor",
		"ARRAY[0..999] OF STRING[65535]",
	}
	start := time.Now()
	for _, dt := range huge {
		if _, err := s.CreateVariable("H", dt, nil); err == nil {
			t.Errorf("%s を作れてしまった", dt)
		}
	}
	v, err := s.CreateVariable("Small", TypeINT, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, dt := range huge {
		if _, err := s.UpdateMetadata(v.ID, "Renamed", dt); err == nil {
			t.Errorf("%s に変えられてしまった", dt)
		}
	}
	if got, _ := s.GetVariable(v.ID); got.Name != "Small" || got.DataType != TypeINT {
		t.Errorf("型を変えられなかったのに、名前か型が変わった: %s %s", got.Name, got.DataType)
	}
	if _, err := NewStructTypeDef("Big", []StructField{
		{Name: "a", DataType: "ARRAY[0..999999] OF INT"},
		{Name: "b", DataType: "ARRAY[0..999999] OF INT"},
	}, s.TypeResolver()); err == nil {
		t.Error("大きすぎる構造体型を作れてしまった")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("断るのに %v かかった", d)
	}
	// 上限ちょうどは作れる
	if _, err := s.CreateVariable("Max", "ARRAY[1..1048576] OF INT", nil); err != nil {
		t.Errorf("上限ちょうど: %v", err)
	}
}
