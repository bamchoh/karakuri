package adapter

import (
	"reflect"

	"karakuri/internal/domain/variable"
)

// 大きい配列の変数の、変わった要素だけをレジスタに書くための覚え（#154 PCP7）。
//
// 変数の値（配列・構造体）は書き換えず、更新のたびに新しい値に差し替える（VariableStore の決まり）。
// 要素 1 つを書き換えると、外側の配列は作り直されるが、ほかの要素は前と同じもの（同じマップ・同じスライス）を指す。
// そこで、前に書いた配列を覚えておき、同じものを指す要素はエンコードしない。
// 以前は要素 1 つの変更でも全体（構造体 10000 個 = 60000 ワード）をエンコードして、数 ms かかった。
//
// 覚えは syncMu を持って読み書きする。次のときは捨てる（全体を書き直す）:
//   - 変数ストアの LayoutVersion が変わった（型・マッピング・変数の追加と削除）
//   - レジスタから変数を読み直した（syncVariableFromInner。レジスタと覚えが食い違うことがあるため）

// writtenArray は、ある変数のあるマッピングに、最後に書いた配列
type writtenArray struct {
	dataType variable.DataType
	mapping  variable.ProtocolMapping
	arr      []interface{}
}

type arrayWriteCache struct {
	version uint64
	byVar   map[string]map[variable.ProtocolMapping]*writtenArray
}

// lookup は、v の m への覚えを返す（なければ nil）。version が変わっていたら、全部を捨てる
func (c *arrayWriteCache) lookup(version uint64, v *variable.Variable, m *variable.ProtocolMapping) *writtenArray {
	if c.version != version {
		c.version = version
		c.byVar = nil
		return nil
	}
	w := c.byVar[v.ID][*m]
	if w == nil || w.dataType != v.DataType {
		return nil
	}
	return w
}

func (c *arrayWriteCache) remember(version uint64, v *variable.Variable, m *variable.ProtocolMapping, arr []interface{}) {
	if c.version != version {
		c.version = version
		c.byVar = nil
	}
	if c.byVar == nil {
		c.byVar = make(map[string]map[variable.ProtocolMapping]*writtenArray)
	}
	if c.byVar[v.ID] == nil {
		c.byVar[v.ID] = make(map[variable.ProtocolMapping]*writtenArray)
	}
	c.byVar[v.ID][*m] = &writtenArray{dataType: v.DataType, mapping: *m, arr: arr}
}

func (c *arrayWriteCache) forget(id string) {
	delete(c.byVar, id)
}

// sameElement は、a と b が同じもの（同じマップ・同じスライス・等しいスカラー）か
func sameElement(a, b interface{}) bool {
	switch x := a.(type) {
	case map[string]interface{}:
		y, ok := b.(map[string]interface{})
		return ok && reflect.ValueOf(x).UnsafePointer() == reflect.ValueOf(y).UnsafePointer()
	case []interface{}:
		y, ok := b.([]interface{})
		return ok && len(x) == len(y) && (len(x) == 0 || &x[0] == &y[0])
	}
	if a == nil || b == nil || !reflect.TypeOf(a).Comparable() || reflect.TypeOf(a) != reflect.TypeOf(b) {
		return false
	}
	return a == b
}

// writeArrayChanges は、配列の変数 v のうち、前に書いたときから変わった要素だけをレジスタに書く。
// 覚えがない・使えないときは false（呼ぶ側が全体を書く）。syncMu を持って呼ぶ
func (a *VariableBackedDataStore) writeArrayChanges(v *variable.Variable, m *variable.ProtocolMapping, step uint32) bool {
	arr, ok := v.Value.([]interface{})
	if !ok {
		return false
	}
	w := a.written.lookup(a.varStore.LayoutVersion(), v, m)
	if w == nil || len(w.arr) != len(arr) {
		return false
	}
	resolver := a.varStore.TypeResolver()
	elemType, size, err := variable.ParseArrayType(v.DataType)
	if err != nil || size != len(arr) {
		return false
	}
	elemWords := elemType.WordCountWithResolver(resolver)
	if elemWords <= 0 || elemWords*size != v.DataType.WordCountWithResolver(resolver) {
		return false
	}
	order := m.Order()
	for i := range arr {
		if sameElement(arr[i], w.arr[i]) {
			continue
		}
		words := variable.EncodeWords(arr[i], elemType, order, resolver)
		if len(words) != elemWords {
			return false
		}
		base := m.Address + uint32(i*elemWords)*step
		for k, word := range words {
			a.inner.WriteWord(m.MemoryArea, base+uint32(k)*step, word)
		}
	}
	w.arr = arr
	return true
}
