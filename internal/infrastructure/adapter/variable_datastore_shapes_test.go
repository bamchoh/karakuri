package adapter

import (
	"reflect"
	"testing"

	"karakuri/internal/domain/protocol/protocoltest"
	"karakuri/internal/domain/variable"
)

// setupFakeAdapter は、ビットのエリアにワードで読み書きできるフェイク（Modbus と同じエリア）で組み立てる
func setupFakeAdapter(t *testing.T) (*VariableBackedDataStore, *protocoltest.DataStore, *variable.VariableStore) {
	t.Helper()
	inner := protocoltest.NewDataStore()
	vs := variable.NewVariableStore()
	return NewVariableBackedDataStore(inner, vs, "p"), inner, vs
}

func mapTo(t *testing.T, vs *variable.VariableStore, id, area string, addr uint32) {
	t.Helper()
	if err := vs.SetMappings(id, []variable.ProtocolMapping{{ProtocolType: "p", MemoryArea: area, Address: addr, Endianness: "big"}}); err != nil {
		t.Fatal(err)
	}
}

// ビットのエリア（コイル）に 2 ワード以上の変数をマッピングしても、値が壊れない（#154 HC7）。
// 以前は、ワード i をアドレス address+i（ビットの番号）に書いていて、ワードどうしが重なった
func TestBitArea_MultiWordVariable(t *testing.T) {
	ds, inner, vs := setupFakeAdapter(t)
	v, err := vs.CreateVariable("d", variable.TypeDINT, int32(0))
	if err != nil {
		t.Fatal(err)
	}
	mapTo(t, vs, v.ID, "coils", 0)

	// 変数 → コイル
	if err := vs.UpdateValue(v.ID, int32(0x12345678)); err != nil {
		t.Fatal(err)
	}
	words, _ := inner.ReadWords("coils", 0, 2)
	if words[0] != 0x1234 || words[1] != 0x5678 {
		t.Errorf("コイルのワード = %04X, want [1234 5678]", words)
	}
	bits, _ := inner.ReadBits("coils", 16, 16)
	if got := bitsToWord(bits); got != 0x5678 {
		t.Errorf("コイル 16〜31 = %04X, 2 ワード目は 16 点目からのはず", got)
	}

	// コイル → 変数（ワードで書く）
	if err := ds.WriteWords("coils", 0, []uint16{0xABCD, 0x0001}); err != nil {
		t.Fatal(err)
	}
	got, _ := vs.GetVariable(v.ID)
	if got.Value != int32(-0x5432FFFF) {
		t.Errorf("変数 = %#x, want %#x", got.Value, uint32(0xABCD0001))
	}
}

func bitsToWord(bits []bool) uint16 {
	var w uint16
	for i, b := range bits {
		if b {
			w |= 1 << i
		}
	}
	return w
}

// 多次元配列の変数は、レジスタと同期する（#154 HC1）。以前は、どちらの向きにも同期しなかった
func TestMultiDimensionalArray_Syncs(t *testing.T) {
	ds, inner, vs := setupFakeAdapter(t)
	v, err := vs.CreateVariable("m", variable.DataType("ARRAY[0..1, 0..2] OF INT"), nil)
	if err != nil {
		t.Fatal(err)
	}
	mapTo(t, vs, v.ID, "holdingRegisters", 100)

	value := []interface{}{
		[]interface{}{int16(1), int16(2), int16(3)},
		[]interface{}{int16(4), int16(5), int16(6)},
	}
	if err := vs.UpdateValue(v.ID, value); err != nil {
		t.Fatal(err)
	}
	words, _ := inner.ReadWords("holdingRegisters", 100, 6)
	if !reflect.DeepEqual(words, []uint16{1, 2, 3, 4, 5, 6}) {
		t.Errorf("レジスタ = %v, 行優先で [1 2 3 4 5 6] のはず", words)
	}

	if err := ds.WriteWord("holdingRegisters", 104, 50); err != nil {
		t.Fatal(err)
	}
	got, _ := vs.GetVariable(v.ID)
	want := []interface{}{
		[]interface{}{int16(1), int16(2), int16(3)},
		[]interface{}{int16(4), int16(50), int16(6)},
	}
	if !reflect.DeepEqual(got.Value, want) {
		t.Errorf("変数 = %v, want %v", got.Value, want)
	}
}

// 多次元配列のフィールドを持つ構造体も同期し、ほかのフィールドの同期も止まらない（#154 HC1）
func TestStructWithMultiDimensionalField_Syncs(t *testing.T) {
	ds, inner, vs := setupFakeAdapter(t)
	st, err := variable.NewStructTypeDef("S", []variable.StructField{
		{Name: "a", DataType: variable.TypeINT},
		{Name: "grid", DataType: variable.DataType("ARRAY[0..1, 0..1] OF INT")},
		{Name: "b", DataType: variable.TypeINT},
	}, vs.TypeResolver())
	if err != nil {
		t.Fatal(err)
	}
	vs.RegisterStructType(st)
	v, err := vs.CreateVariable("s", variable.DataType("S"), nil)
	if err != nil {
		t.Fatal(err)
	}
	mapTo(t, vs, v.ID, "holdingRegisters", 0)

	if err := ds.WriteWords("holdingRegisters", 0, []uint16{7, 1, 2, 3, 4, 9}); err != nil {
		t.Fatal(err)
	}
	got, _ := vs.GetVariable(v.ID)
	want := map[string]interface{}{
		"a":    int16(7),
		"grid": []interface{}{[]interface{}{int16(1), int16(2)}, []interface{}{int16(3), int16(4)}},
		"b":    int16(9),
	}
	if !reflect.DeepEqual(got.Value, want) {
		t.Fatalf("変数 = %v, want %v", got.Value, want)
	}

	if err := vs.UpdateFieldValue(v.ID, "grid[1][0]", int16(30)); err != nil {
		t.Fatal(err)
	}
	words, _ := inner.ReadWords("holdingRegisters", 0, 6)
	if !reflect.DeepEqual(words, []uint16{7, 1, 2, 30, 4, 9}) {
		t.Errorf("レジスタ = %v", words)
	}
}

// 既定値: 多次元配列のフィールドの既定値は、入れ子の配列（以前は nil で、書き込みが失敗した）
func TestStructDefault_MultiDimensionalField(t *testing.T) {
	vs := variable.NewVariableStore()
	st, err := variable.NewStructTypeDef("S", []variable.StructField{
		{Name: "grid", DataType: variable.DataType("ARRAY[0..1, 0..2] OF INT")},
	}, vs.TypeResolver())
	if err != nil {
		t.Fatal(err)
	}
	got := st.DefaultValueWithResolver(vs.TypeResolver())["grid"]
	want := []interface{}{
		[]interface{}{int16(0), int16(0), int16(0)},
		[]interface{}{int16(0), int16(0), int16(0)},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("既定値 = %#v", got)
	}
}

// 65536 ワードを超える配列も、レジスタを 1 つ書いたときに後ろの要素を失わない（#154 HC15）
func TestHugeArray_KeepsTailOnRegisterWrite(t *testing.T) {
	ds, _, vs := setupAdapter("test")
	const n = 70000
	v, err := vs.CreateVariable("big", variable.DataType("ARRAY[0..69999] OF INT"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := vs.SetMappings(v.ID, []variable.ProtocolMapping{{ProtocolType: "test", MemoryArea: "holding", Address: 0, Endianness: "big"}}); err != nil {
		t.Fatal(err)
	}
	if err := vs.UpdateFieldValue(v.ID, "[69999]", int16(42)); err != nil {
		t.Fatal(err)
	}
	if err := ds.WriteWord("holding", 0, 7); err != nil {
		t.Fatal(err)
	}
	got, _ := vs.GetVariable(v.ID)
	arr := got.Value.([]interface{})
	if arr[0] != int16(7) || arr[n-1] != int16(42) {
		t.Errorf("[0] = %v, [69999] = %v, want 7, 42", arr[0], arr[n-1])
	}
}
