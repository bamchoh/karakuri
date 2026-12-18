package adapter

import (
	"testing"

	"karakuri/internal/domain/protocol"
	"karakuri/internal/domain/variable"
)

// ミューテーションテスト（範囲の計算を 1 つずらしても気づかなかったところ）から足した、端の位置のテスト（#157）

// ワードの最初のビット（.00）と最後のビット（.15）の BOOL も、同じメモリを見ているワードの変数と行き来する。
// .00 は、BOOL の占める範囲（ビット 1 つ）の終わりを取り違えると、ワードの変数と重ならなくなる位置
func TestSharedAreas_FirstAndLastBitOfWord(t *testing.T) {
	f := newSharedFixture(t)
	word := f.variable("Word", variable.TypeUINT, uint16(0), "W", 2)
	first := f.variable("First", variable.TypeBOOL, false, "W_BIT", 2*16+0)
	last := f.variable("Last", variable.TypeBOOL, false, "W_BIT", 2*16+15)
	before := f.variable("Before", variable.TypeBOOL, false, "W_BIT", 1*16+15)
	after := f.variable("After", variable.TypeBOOL, false, "W_BIT", 3*16+0)

	if err := f.store.UpdateValue(first, true); err != nil {
		t.Fatal(err)
	}
	f.expect(".00 を ON にしたあとのワード", word, uint16(0x0001))
	if err := f.store.UpdateValue(last, true); err != nil {
		t.Fatal(err)
	}
	f.expect(".15 を ON にしたあとのワード", word, uint16(0x8001))

	// ワードを書くと、端のビットにも反映し、隣のワードのビットは変えない
	if err := f.ds.WriteWord("W", 2, 0xFFFF); err != nil {
		t.Fatal(err)
	}
	if err := f.store.UpdateValue(word, uint16(0)); err != nil {
		t.Fatal(err)
	}
	f.expect("ワードを 0 にしたあとの .00", first, false)
	f.expect("ワードを 0 にしたあとの .15", last, false)
	f.expect("前のワードの .15", before, false)
	f.expect("次のワードの .00", after, false)
}

// 65535 ワードを超える変数は、分けて読む。後ろの分を書いても、変数のその場所に反映する
func TestVariableBackedDataStore_VariableOver65535Words(t *testing.T) {
	store := variable.NewVariableStore()
	def, err := variable.NewStructTypeDef("Huge", []variable.StructField{
		{Name: "data", DataType: "ARRAY[1..70000] OF INT"}, {Name: "tail", DataType: "INT"},
	}, store.TypeResolver())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RegisterStructType(def); err != nil {
		t.Fatal(err)
	}
	inner := newTestDataStore()
	inner.areas = []protocol.MemoryArea{{ID: "holding", Size: 100000}}
	ds := NewVariableBackedDataStore(inner, store, "p")
	t.Cleanup(ds.Detach)
	v, err := store.CreateVariable("H", "Huge", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetMappings(v.ID, []variable.ProtocolMapping{{ProtocolType: "p", MemoryArea: "holding", Address: 10, Endianness: "big"}}); err != nil {
		t.Fatal(err)
	}

	// 1 回目の読み取り（65535 ワード）に入る場所と、2 回目に入る場所
	if err := ds.WriteWord("holding", 10+100, 11); err != nil {
		t.Fatal(err)
	}
	if err := ds.WriteWord("holding", 10+69999, 22); err != nil {
		t.Fatal(err)
	}
	if err := ds.WriteWord("holding", 10+70000, 33); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetVariable(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	m := got.Value.(map[string]interface{})
	data := m["data"].([]interface{})
	if data[100] != int16(11) || data[69999] != int16(22) || m["tail"] != int16(33) {
		t.Errorf("data[101] = %v, data[70000] = %v, tail = %v", data[100], data[69999], m["tail"])
	}
	if data[65535] != int16(0) {
		t.Errorf("書いていない data[65536] = %v", data[65535])
	}
}
