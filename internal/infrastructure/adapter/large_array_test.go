package adapter

import (
	"fmt"
	"math/rand"
	"reflect"
	"sync/atomic"
	"testing"

	"karakuri/internal/domain/protocol"
	"karakuri/internal/domain/variable"
)

// countingDataStore は、内側の DataStore に書いたワード・読んだワードの数を数える
type countingDataStore struct {
	*testDataStore
	written atomic.Int64
	read    atomic.Int64
}

func (c *countingDataStore) WriteWord(area string, addr uint32, v uint16) error {
	c.written.Add(1)
	return c.testDataStore.WriteWord(area, addr, v)
}

func (c *countingDataStore) WriteWords(area string, addr uint32, vs []uint16) error {
	c.written.Add(int64(len(vs)))
	return c.testDataStore.WriteWords(area, addr, vs)
}

func (c *countingDataStore) ReadWords(area string, addr uint32, n uint16) ([]uint16, error) {
	c.read.Add(int64(n))
	return c.testDataStore.ReadWords(area, addr, n)
}

// largeArrayFixture は、6 ワードの構造体 2000 個の配列（12000 ワード）を holding の 100 番地からマッピングする
func largeArrayFixture(t *testing.T) (*variable.VariableStore, *countingDataStore, *VariableBackedDataStore, string) {
	t.Helper()
	store := variable.NewVariableStore()
	def, err := variable.NewStructTypeDef("Rec", []variable.StructField{
		{Name: "a", DataType: "INT"}, {Name: "b", DataType: "DINT"}, {Name: "s", DataType: "STRING[5]"},
	}, store.TypeResolver())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RegisterStructType(def); err != nil {
		t.Fatal(err)
	}
	inner := &countingDataStore{testDataStore: newTestDataStore()}
	inner.areas = []protocol.MemoryArea{{ID: "coils", IsBit: true, Size: 1000}, {ID: "holding", Size: 20000}}
	ds := NewVariableBackedDataStore(inner, store, "p")
	t.Cleanup(ds.Detach)
	v, err := store.CreateVariable("Big", "ARRAY[1..2000] OF Rec", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetMappings(v.ID, []variable.ProtocolMapping{{ProtocolType: "p", MemoryArea: "holding", Address: 100, Endianness: "little", ByteOrder: "little"}}); err != nil {
		t.Fatal(err)
	}
	return store, inner, ds, v.ID
}

// 大きい配列の要素 1 つを変えても、書くのはその要素のワードだけ。レジスタを 1 ワード書いても、読み直すのはその要素だけ（#154 PCP7）
func TestLargeArray_SyncsOnlyTouchedElements(t *testing.T) {
	store, inner, ds, id := largeArrayFixture(t)
	if err := store.UpdateFieldValue(id, "[1000].a", 1); err != nil { // 1 回目は全体を書く（覚えを作る）
		t.Fatal(err)
	}

	inner.written.Store(0)
	inner.read.Store(0)
	if err := store.UpdateFieldValue(id, "[1500].b", 70000); err != nil {
		t.Fatal(err)
	}
	if got := inner.written.Load(); got > 6 {
		t.Errorf("要素 1 つ（6 ワード）の変更で、%d ワードを書いた", got)
	}
	if got := inner.read.Load(); got > 6 {
		t.Errorf("要素 1 つの変更で、%d ワードを読んだ", got)
	}
	// [1500] は 0 始まりで 1499 番目。b は 2 ワード目から、ワードの並びは下位が先
	words, _ := inner.ReadWords("holding", 100+1499*6+1, 2)
	if words[0] != uint16(70000&0xFFFF) || words[1] != uint16(70000>>16) {
		t.Errorf("レジスタ = %v", words)
	}

	inner.read.Store(0)
	if err := ds.WriteWord("holding", 100+1999*6, 7); err != nil { // [2000].a
		t.Fatal(err)
	}
	if got := inner.read.Load(); got > 6 {
		t.Errorf("1 ワードの書き込みで、%d ワードを読み直した", got)
	}
	v, _ := store.GetVariable(id)
	if got := v.Value.([]interface{})[1999].(map[string]interface{})["a"]; got != int16(7) {
		t.Errorf("[2000].a = %#v", got)
	}
}

// 要素の書き込み・レジスタの書き込み・まるごとの書き込みを混ぜても、レジスタと変数は食い違わない
func TestLargeArray_RandomMixStaysConsistent(t *testing.T) {
	store, inner, ds, id := largeArrayFixture(t)
	r := rand.New(rand.NewSource(7))
	order := variable.Order{Endianness: "little", ByteOrder: "little"}
	for step := range 400 {
		switch r.Intn(5) {
		case 0, 1:
			path := fmt.Sprintf("[%d].%s", 1+r.Intn(2000), []string{"a", "b", "s"}[r.Intn(3)])
			var val interface{} = r.Intn(30000)
			if path[len(path)-1] == 's' {
				val = fmt.Sprintf("x%d", r.Intn(999))
			}
			if err := store.UpdateFieldValue(id, path, val); err != nil {
				t.Fatalf("%d: %s: %v", step, path, err)
			}
		case 2, 3:
			n := 1 + r.Intn(20)
			vals := make([]uint16, n)
			for i := range vals {
				vals[i] = uint16(r.Intn(1 << 16))
			}
			if err := ds.WriteWords("holding", uint32(90+r.Intn(12000)), vals); err != nil {
				t.Fatal(err)
			}
		case 4:
			v, _ := store.GetVariable(id)
			if err := store.UpdateValue(id, v.Value); err != nil { // 同じ値をまるごと書き直す
				t.Fatal(err)
			}
		}
		v, _ := store.GetVariable(id)
		regs, _ := inner.ReadWords("holding", 100, 12000)
		fromRegs, err := variable.DecodeWords(regs, v.DataType, order, store.TypeResolver())
		if err != nil {
			t.Fatal(err)
		}
		got, want := fromRegs.([]interface{}), v.Value.([]interface{})
		for i := range got {
			if !reflect.DeepEqual(got[i], want[i]) {
				t.Fatalf("%d 回目のあと、レジスタと変数が食い違う: 要素 %d: レジスタ %#v, 変数 %#v", step, i+1, got[i], want[i])
			}
		}
	}
}
