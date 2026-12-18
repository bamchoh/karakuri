package adapter

import (
	"fmt"
	"reflect"
	"sync"
	"testing"

	"karakuri/internal/domain/protocol"
	"karakuri/internal/domain/variable"
	"karakuri/internal/domain/variable/variabletest"

	"pgregory.net/rapid"
)

// プロパティベーステスト（#155）: 変数とレジスタの同期。
// ランダムな型の変数を、ワードのエリア・それをビットで見るエリア・別のビットのエリアに重ならないように置き、
// 変数への書き込み・ワードでの書き込み・ビットでの書き込みをランダムに並べても、どの変数もメモリの中身と一致し、
// 書いた範囲に重ならない変数は変わらないことを確かめる

const (
	propWords = 64             // W のワード数
	propBits  = propWords * 16 // W_BIT と B の点数
)

// memDataStore は、protocol.DataStore の決まりどおりに、ビットとワードをまたいで読み書きできるフェイク。
// W（ワード）と W_BIT（W をビットで見る）は同じメモリ、B は別のビットのエリア
type memDataStore struct {
	mu sync.Mutex
	w  [propWords]uint16
	b  [propBits]bool
}

func (m *memDataStore) GetAreas() []protocol.MemoryArea {
	return []protocol.MemoryArea{
		{ID: "W", Size: propWords},
		{ID: "W_BIT", IsBit: true, Size: propBits, BitsOf: "W"},
		{ID: "B", IsBit: true, Size: propBits},
	}
}

// bitAt / setBit は、area のビットの番号 n（W と W_BIT はワード × 16 + ビット）を読み書きする
func (m *memDataStore) bitAt(area string, n uint32) (bool, error) {
	if n >= propBits {
		return false, fmt.Errorf("範囲外: %s %d", area, n)
	}
	switch area {
	case "W", "W_BIT":
		return m.w[n/16]&(1<<(n%16)) != 0, nil
	case "B":
		return m.b[n], nil
	}
	return false, fmt.Errorf("エリアがない: %s", area)
}

func (m *memDataStore) setBit(area string, n uint32, v bool) error {
	if n >= propBits {
		return fmt.Errorf("範囲外: %s %d", area, n)
	}
	switch area {
	case "W", "W_BIT":
		if v {
			m.w[n/16] |= 1 << (n % 16)
		} else {
			m.w[n/16] &^= 1 << (n % 16)
		}
	case "B":
		m.b[n] = v
	default:
		return fmt.Errorf("エリアがない: %s", area)
	}
	return nil
}

// wordAt / setWord は、area のワード i を読み書きする（W はワードの番号、ビットのエリアは addr のビットから 16 点ずつ）
func (m *memDataStore) wordAt(area string, addr uint32, i int) (uint16, error) {
	if area == "W" {
		if int(addr)+i >= propWords {
			return 0, fmt.Errorf("範囲外: W %d", int(addr)+i)
		}
		return m.w[int(addr)+i], nil
	}
	var w uint16
	for k := range 16 {
		on, err := m.bitAt(area, addr+uint32(i*16+k))
		if err != nil {
			return 0, err
		}
		if on {
			w |= 1 << k
		}
	}
	return w, nil
}

func (m *memDataStore) setWord(area string, addr uint32, i int, v uint16) error {
	if area == "W" {
		if int(addr)+i >= propWords {
			return fmt.Errorf("範囲外: W %d", int(addr)+i)
		}
		m.w[int(addr)+i] = v
		return nil
	}
	for k := range 16 {
		if err := m.setBit(area, addr+uint32(i*16+k), v&(1<<k) != 0); err != nil {
			return err
		}
	}
	return nil
}

func (m *memDataStore) ReadBit(area string, addr uint32) (bool, error) {
	vs, err := m.ReadBits(area, addr, 1)
	if err != nil {
		return false, err
	}
	return vs[0], nil
}

func (m *memDataStore) WriteBit(area string, addr uint32, v bool) error {
	return m.WriteBits(area, addr, []bool{v})
}

func (m *memDataStore) ReadBits(area string, addr uint32, count uint16) ([]bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]bool, count)
	for i := range out {
		v, err := m.bitAt(area, addr+uint32(i))
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func (m *memDataStore) WriteBits(area string, addr uint32, vs []bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.bitAt(area, addr+uint32(len(vs))-1); err != nil && len(vs) > 0 {
		return err
	}
	for i, v := range vs {
		if err := m.setBit(area, addr+uint32(i), v); err != nil {
			return err
		}
	}
	return nil
}

func (m *memDataStore) ReadWord(area string, addr uint32) (uint16, error) {
	vs, err := m.ReadWords(area, addr, 1)
	if err != nil {
		return 0, err
	}
	return vs[0], nil
}

func (m *memDataStore) WriteWord(area string, addr uint32, v uint16) error {
	return m.WriteWords(area, addr, []uint16{v})
}

func (m *memDataStore) ReadWords(area string, addr uint32, count uint16) ([]uint16, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]uint16, count)
	for i := range out {
		v, err := m.wordAt(area, addr, i)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func (m *memDataStore) WriteWords(area string, addr uint32, vs []uint16) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(vs) > 0 {
		if _, err := m.wordAt(area, addr, len(vs)-1); err != nil {
			return err
		}
	}
	for i, v := range vs {
		if err := m.setWord(area, addr, i, v); err != nil {
			return err
		}
	}
	return nil
}

// propVar は、置いた変数と、そのマッピング
type propVar struct {
	id      string
	dt      variable.DataType
	mapping variable.ProtocolMapping
	words   int
}

type syncModel struct {
	inner *memDataStore
	ds    *VariableBackedDataStore
	store *variable.VariableStore
	world *variabletest.World
	vars  []propVar
}

// place は、変数を重ならないように置く。W と W_BIT は同じメモリなので、ビットの番号で一緒に数える
func (m *syncModel) place(t *rapid.T) {
	cursor := map[string]uint32{"mem": 0, "B": 0} // 次に置けるビットの番号
	n := rapid.IntRange(1, 6).Draw(t, "vars")
	for i := range n {
		tv := m.world.Type(t, fmt.Sprintf("v%d", i), 1)
		wc := tv.DT.WordCountWithResolver(m.store.TypeResolver())
		if wc > 12 {
			continue
		}
		area := rapid.SampledFrom([]string{"W", "W_BIT", "B"}).Draw(t, fmt.Sprintf("v%d.area", i))
		space := "mem"
		if area == "B" {
			space = "B"
		}
		gap := uint32(rapid.IntRange(0, 20).Draw(t, fmt.Sprintf("v%d.gap", i)))
		start := cursor[space] + gap
		isBool := tv.DT == variable.TypeBOOL
		if area == "W" && !isBool {
			start = (start + 15) / 16 * 16 // ワードのエリアのワードは、ワードの境目から
		}
		span := uint32(1)
		if !isBool {
			span = uint32(wc) * 16
		}
		if start+span > propBits {
			continue
		}
		cursor[space] = start + span
		addr := start
		if area == "W" && !isBool {
			addr = start / 16
		}
		v, err := m.store.CreateVariable(fmt.Sprintf("V%d", i), tv.DT, tv.Value)
		if err != nil {
			t.Fatalf("%s: %v", tv.DT, err)
		}
		order := variabletest.Order().Draw(t, fmt.Sprintf("v%d.order", i))
		mp := variable.ProtocolMapping{ProtocolType: "p", MemoryArea: area, Address: addr, Endianness: order.Endianness, ByteOrder: order.ByteOrder}
		if err := m.store.SetMappings(v.ID, []variable.ProtocolMapping{mp}); err != nil {
			t.Fatal(err)
		}
		m.vars = append(m.vars, propVar{id: v.ID, dt: tv.DT, mapping: mp, words: wc})
	}
}

// memoryWords は、変数が置かれた場所のメモリの中身をワードで返す（BOOL は 0 か 1 の 1 ワード）
func (m *syncModel) memoryWords(t *rapid.T, pv propVar) []uint16 {
	if pv.dt == variable.TypeBOOL {
		on, err := m.inner.ReadBit(pv.mapping.MemoryArea, pv.mapping.Address)
		if err != nil {
			t.Fatal(err)
		}
		if on {
			return []uint16{1}
		}
		return []uint16{0}
	}
	words, err := m.inner.ReadWords(pv.mapping.MemoryArea, pv.mapping.Address, uint16(pv.words))
	if err != nil {
		t.Fatal(err)
	}
	return words
}

// encoded は、値をワードにしたもの（NaN などを含んでも比べられるように、値ではなくワードで比べる）
func (m *syncModel) encoded(pv propVar, value any) []uint16 {
	if pv.dt == variable.TypeBOOL {
		if value == true {
			return []uint16{1}
		}
		return []uint16{0}
	}
	return variable.EncodeWords(value, pv.dt, pv.mapping.Order(), m.store.TypeResolver())
}

func (m *syncModel) values(t *rapid.T) map[string]any {
	out := map[string]any{}
	for _, pv := range m.vars {
		v, err := m.store.GetVariable(pv.id)
		if err != nil {
			t.Fatal(err)
		}
		out[pv.id] = v.Value
	}
	return out
}

// check: どの変数も、メモリの中身を読んだ値と一致する（メモリのワードを値にして、またワードにしたものと比べる）
func (m *syncModel) check(t *rapid.T) {
	for _, pv := range m.vars {
		v, err := m.store.GetVariable(pv.id)
		if err != nil {
			t.Fatal(err)
		}
		mem := m.memoryWords(t, pv)
		want := mem
		if pv.dt != variable.TypeBOOL {
			decoded, err := variable.DecodeWords(mem, pv.dt, pv.mapping.Order(), m.store.TypeResolver())
			if err != nil {
				t.Fatalf("%s: %v", pv.dt, err)
			}
			want = m.encoded(pv, decoded)
		}
		if got := m.encoded(pv, v.Value); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s（%s %d）: 変数 %#v（%04X）とメモリ %04X が食い違う", pv.dt, pv.mapping.MemoryArea, pv.mapping.Address, v.Value, got, mem)
		}
	}
}

// overlaps は、area の [start, end)（ビットの番号）が変数の場所と重なるか
func (m *syncModel) overlaps(pv propVar, space string, start, end uint32) bool {
	vs := "mem"
	if pv.mapping.MemoryArea == "B" {
		vs = "B"
	}
	if vs != space {
		return false
	}
	s := pv.mapping.Address
	if pv.mapping.MemoryArea == "W" && pv.dt != variable.TypeBOOL {
		s *= 16
	}
	e := s + 1
	if pv.dt != variable.TypeBOOL {
		e = s + uint32(pv.words)*16
	}
	return s < end && start < e
}

// unchangedExcept は、範囲に重ならない変数の値が変わっていないことを確かめる
func (m *syncModel) unchangedExcept(t *rapid.T, before map[string]any, touched func(propVar) bool) {
	after := m.values(t)
	for _, pv := range m.vars {
		if touched(pv) {
			continue
		}
		if !reflect.DeepEqual(m.encoded(pv, before[pv.id]), m.encoded(pv, after[pv.id])) {
			t.Fatalf("書いていない変数 %s（%s %d）が %#v → %#v に変わった", pv.dt, pv.mapping.MemoryArea, pv.mapping.Address, before[pv.id], after[pv.id])
		}
	}
}

func TestProperty_VariableRegisterSync(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		store := variable.NewVariableStore()
		inner := &memDataStore{}
		m := &syncModel{inner: inner, store: store, world: variabletest.NewWorld(t, store)}
		m.ds = NewVariableBackedDataStore(inner, store, "p")
		defer m.ds.Detach()
		m.place(t)
		if len(m.vars) == 0 {
			t.Skip("置ける変数がない")
		}
		m.check(t)

		t.Repeat(map[string]func(*rapid.T){
			"変数に書く": func(t *rapid.T) {
				pv := rapid.SampledFrom(m.vars).Draw(t, "var")
				before := m.values(t)
				if err := store.UpdateValue(pv.id, m.world.ValueOf(t, "value", pv.dt)); err != nil {
					t.Fatal(err)
				}
				m.unchangedExcept(t, before, func(o propVar) bool { return o.id == pv.id })
			},
			"ワードで書く": func(t *rapid.T) {
				area := rapid.SampledFrom([]string{"W", "W_BIT", "B"}).Draw(t, "area")
				count := rapid.IntRange(1, 8).Draw(t, "count")
				var start uint32
				if area == "W" {
					start = uint32(rapid.IntRange(0, propWords-count).Draw(t, "address"))
				} else {
					start = uint32(rapid.IntRange(0, propBits-count*16).Draw(t, "address"))
				}
				words := rapid.SliceOfN(rapid.Uint16(), count, count).Draw(t, "words")
				before := m.values(t)
				if err := m.ds.WriteWords(area, start, words); err != nil {
					t.Fatal(err)
				}
				space, bitStart := "mem", start
				if area == "W" {
					bitStart = start * 16
				}
				if area == "B" {
					space = "B"
				}
				m.unchangedExcept(t, before, func(o propVar) bool { return m.overlaps(o, space, bitStart, bitStart+uint32(count)*16) })
			},
			"ビットで書く": func(t *rapid.T) {
				area := rapid.SampledFrom([]string{"W", "W_BIT", "B"}).Draw(t, "area")
				count := rapid.IntRange(1, 40).Draw(t, "count")
				start := uint32(rapid.IntRange(0, propBits-count).Draw(t, "address"))
				bits := rapid.SliceOfN(rapid.Bool(), count, count).Draw(t, "bits")
				before := m.values(t)
				if err := m.ds.WriteBits(area, start, bits); err != nil {
					t.Fatal(err)
				}
				space := "mem"
				if area == "B" {
					space = "B"
				}
				m.unchangedExcept(t, before, func(o propVar) bool { return m.overlaps(o, space, start, start+uint32(count)) })
			},
			"": m.check,
		})
	})
}
