package adapter

import (
	"sort"
	"sync"
	"sync/atomic"

	"karakuri/internal/domain/protocol"
	"karakuri/internal/domain/variable"
)

// VariableBackedDataStore は、プロトコルの DataStore（レジスタ）を包み、変数と双方向に同期する。
//
//   - 変数 → レジスタ: 変数が変わると（OnVariableChanged）、マッピング先のレジスタに書く
//   - レジスタ → 変数: この DataStore に書かれると（Write*）、その範囲にマッピングされた変数に反映する
//
// どちらも、呼び出しが戻った時点で反映が終わっている（別のゴルーチンに回さない）。
// プロトコルのサーバーにはこの DataStore を渡すので、クライアントの書き込みもここを通る。
//
// 同期が行き来しないようにする仕組み:
//   - 変数 → レジスタは内側の DataStore に直接書く（この型の Write* を通らないので、変数へ戻らない）
//   - レジスタ → 変数は UpdateValueFrom で自分を通知先から外す（レジスタへ書き戻さない）
//
// 別々の書き込み元（クライアントとスクリプトなど）が同じ変数を同時に書いた場合、
// どちらが残るかは決まらない（後から書いた方が残る）。ただし、終わったあとにレジスタと変数が食い違うことはない:
//   - レジスタへの書き込み（Write*）は、レジスタに書いて・読んで・変数を更新するまでを syncMu の中で行う
//   - 変数の変更（OnVariableChanged）は、syncMu の中で、変数のいまの値（通知の時点の値ではなく）をレジスタに書く
//
// 以前は、レジスタから読んだ値で変数を更新する間に、変数への書き込みが割り込むと、両者が食い違ったまま残った（#154 HC17）。
// 変数の更新の通知は、syncMu を外してから送る（通知の先で、ほかのサーバーの同期が自分のロックを取るため）。
//
// 同じメモリを指すエリア（MemoryArea.BitsOf: ワードのエリアと、それをビットごとに見たエリア）があるプロトコルでは、
// 片方に書かれたら、もう片方にマッピングした変数にも反映する（syncSharedAreas）。
type VariableBackedDataStore struct {
	inner        protocol.DataStore
	varStore     *variable.VariableStore
	protocolType string

	// syncMu は、レジスタと変数の間の 1 回の反映（読んで書く）を、ほかの反映と混ぜないためのロック。
	// 持っている間に、変数ストアのロックを取ってよい（逆の順には取らない）。持ったまま通知しない
	syncMu sync.Mutex

	// エリアの性質。作ったあとは変えない
	isBitArea  map[string]bool     // ビットのエリアか（ワードで読み書きされたときの範囲の数え方が違う）
	wordAreaOf map[string]string   // ビットのエリア → 同じメモリのワードのエリア
	bitAreasOf map[string][]string // ワードのエリア → 同じメモリのビットのエリア

	// このプロトコルのマッピングの、エリアごとの索引（overlapping）。
	// 書き込みのたびに全部のマッピングを探すと、変数の数の 2 乗で遅くなるため。
	// 変数ストアの LayoutVersion が変わったら作り直す
	indexMu      sync.Mutex
	indexVersion uint64
	indexValid   bool
	index        map[string]*areaIndex // エリア → そのエリアのマッピング

	written arrayWriteCache // 配列の変数に最後に書いた値（変わった要素だけを書くため。syncMu で守る）

	stats syncStats // 索引を作った回数・調べたマッピングの数（遅くなる作りに戻っていないかを、テストが数える）
}

// areaIndex は、1 つのエリアのマッピングを、占める範囲の始まり（ビットの番号）の順に並べたもの
type areaIndex struct {
	entries []indexEntry
	maxSpan uint64 // いちばん大きいマッピングの範囲の長さ（ビットの数）
}

type indexEntry struct {
	start, end uint64 // 占める範囲 [start, end)（ビットの番号）
	mv         variable.MappedVariable
}

// syncStats は、同期の処理の量を数える（時間ではなく回数で、遅くなる作りを見つけるため）
type syncStats struct {
	indexBuilds atomic.Uint64 // 索引を作った回数
	checked     atomic.Uint64 // 範囲が重なるかを比べたマッピングの数
}

// NewVariableBackedDataStore は新しいVariableBackedDataStoreを作成する
func NewVariableBackedDataStore(inner protocol.DataStore, varStore *variable.VariableStore, protocolType string) *VariableBackedDataStore {
	adapter := &VariableBackedDataStore{
		inner:        inner,
		varStore:     varStore,
		protocolType: protocolType,
		isBitArea:    make(map[string]bool),
		wordAreaOf:   make(map[string]string),
		bitAreasOf:   make(map[string][]string),
	}
	for _, area := range inner.GetAreas() {
		adapter.isBitArea[area.ID] = area.IsBit
		if area.BitsOf != "" {
			adapter.wordAreaOf[area.ID] = area.BitsOf
			adapter.bitAreasOf[area.BitsOf] = append(adapter.bitAreasOf[area.BitsOf], area.ID)
		}
	}

	// VariableStoreの変更リスナーとして登録
	varStore.AddListener(adapter)

	// 初期同期: 既存の変数値をDataStoreに反映
	adapter.syncAllVariablesToDataStore()

	return adapter
}

// Detach はリスナーを解除する（サーバーを削除するときに呼ぶ）
func (a *VariableBackedDataStore) Detach() {
	a.varStore.RemoveListener(a)
}

// ============================================================
// 変数 → レジスタ
// ============================================================

// OnVariableChanged はVariableStoreからの変更通知を処理する。
// 書くのは、通知に添えられた値ではなく、syncMu を取った時点の変数の値
// （通知が届くまでの間に、レジスタへの書き込みで変数が変わっていることがあるため）
func (a *VariableBackedDataStore) OnVariableChanged(v *variable.Variable, mappings []variable.ProtocolMapping) {
	mine := false
	for _, m := range mappings {
		if m.ProtocolType == a.protocolType {
			mine = true
			break
		}
	}
	if !mine {
		return
	}

	var notes notifications
	a.syncMu.Lock()
	if cur, err := a.varStore.GetVariable(v.ID); err == nil {
		for _, m := range a.varStore.GetMappings(v.ID) {
			if m.ProtocolType != a.protocolType {
				continue
			}
			a.writeVariableToInner(cur, &m)
			start, end := a.mappingBitRange(cur, &m)
			a.syncSharedAreas(m.MemoryArea, start, end, cur.ID, &notes)
		}
	}
	a.syncMu.Unlock()
	notes.send()
}

// notifications は、syncMu の中で変数を更新したときの、あとで送る通知
type notifications []func()

func (n notifications) send() {
	for _, f := range n {
		f()
	}
}

// ============================================================
// 同じメモリを指すエリア
// ============================================================

// sharedAreas は、area と同じメモリを指す、ほかのエリアを返す（なければ nil）
func (a *VariableBackedDataStore) sharedAreas(area string) []string {
	if word, ok := a.wordAreaOf[area]; ok {
		others := []string{word}
		for _, bit := range a.bitAreasOf[word] {
			if bit != area {
				others = append(others, bit)
			}
		}
		return others
	}
	return a.bitAreasOf[area]
}

// overlapping は、area のビットの範囲 [start, end) に重なるマッピングを、範囲の始まりの順に呼ぶ。
// 索引は始まりの順に並べてあるので、調べるのは範囲の近くのマッピングだけ（エリアの全部は見ない）
func (a *VariableBackedDataStore) overlapping(area string, start, end uint64, fn func(mv *variable.MappedVariable)) {
	idx := a.areaIndex(area)
	if idx == nil {
		return
	}
	// start より前から始まるマッピングも、maxSpan より前から始まるものは届かない
	from := uint64(0)
	if start > idx.maxSpan {
		from = start - idx.maxSpan
	}
	i := sort.Search(len(idx.entries), func(i int) bool { return idx.entries[i].start >= from })
	for ; i < len(idx.entries) && idx.entries[i].start < end; i++ {
		a.stats.checked.Add(1)
		if e := &idx.entries[i]; e.end > start {
			fn(&e.mv)
		}
	}
}

// areaIndex は、area の索引を返す（変数ストアの配置が変わっていたら作り直す。返したものは書き換えない）
func (a *VariableBackedDataStore) areaIndex(area string) *areaIndex {
	a.indexMu.Lock()
	defer a.indexMu.Unlock()
	if !a.indexValid || a.varStore.LayoutVersion() != a.indexVersion {
		version, all := a.varStore.MappingIndex(a.protocolType)
		index := make(map[string]*areaIndex)
		for _, mv := range all {
			idx := index[mv.Mapping.MemoryArea]
			if idx == nil {
				idx = &areaIndex{}
				index[mv.Mapping.MemoryArea] = idx
			}
			s, e := a.entryBitRange(&mv)
			idx.entries = append(idx.entries, indexEntry{start: s, end: e, mv: mv})
			idx.maxSpan = max(idx.maxSpan, e-s)
		}
		for _, idx := range index {
			sort.Slice(idx.entries, func(i, j int) bool { return idx.entries[i].start < idx.entries[j].start })
		}
		a.index, a.indexVersion, a.indexValid = index, version, true
		a.stats.indexBuilds.Add(1)
	}
	return a.index[area]
}

// entryBitRange は、索引の 1 件が占める範囲を、ビットの番号で返す（mappingBitRange と同じ）
func (a *VariableBackedDataStore) entryBitRange(mv *variable.MappedVariable) (start, end uint64) {
	if mv.DataType.IsBitType() {
		return uint64(mv.Mapping.Address), uint64(mv.Mapping.Address) + 1
	}
	return a.wordsBitRange(mv.Mapping.MemoryArea, mv.Mapping.Address, mv.WordCount)
}

// mappingBitRange は、変数がマッピング先で占める範囲を、ビットの番号（ワード × 16 + ビット）で返す
func (a *VariableBackedDataStore) mappingBitRange(v *variable.Variable, m *variable.ProtocolMapping) (start, end uint64) {
	if v.DataType.IsBitType() {
		// BOOL は、ワードのエリアでもビットの番号で読み書きする（writeVariableToInner）
		return uint64(m.Address), uint64(m.Address) + 1
	}
	return a.wordsBitRange(m.MemoryArea, m.Address, v.DataType.WordCountWithResolver(a.varStore.TypeResolver()))
}

// wordsBitRange は、area の address から count ワードの範囲を、ビットの番号で返す
// （ビットのエリアは address のビットから 16 点ずつ、ワードのエリアは ワード × 16。DataStore の決まりと同じ）
func (a *VariableBackedDataStore) wordsBitRange(area string, address uint32, count int) (start, end uint64) {
	if a.isBitArea[area] {
		return uint64(address), uint64(address) + uint64(count)*16
	}
	return uint64(address) * 16, (uint64(address) + uint64(count)) * 16
}

// syncSharedAreas は、area のビットの範囲 [start, end) が書かれたときに、
// 同じメモリを指すほかのエリアにマッピングした変数を、メモリの値で更新する。
// except は、書き込みのもとになった変数の ID（その変数は更新しない）
func (a *VariableBackedDataStore) syncSharedAreas(area string, start, end uint64, except string, notes *notifications) {
	for _, other := range a.sharedAreas(area) {
		a.overlapping(other, start, end, func(mv *variable.MappedVariable) {
			if mv.VariableID != except {
				a.syncVariableFromInner(mv, start, end, notes)
			}
		})
	}
}

// writeVariableToInner は変数の値を内部DataStoreに書き込む
func (a *VariableBackedDataStore) writeVariableToInner(v *variable.Variable, m *variable.ProtocolMapping) {
	if v.DataType.IsBitType() {
		val := variable.ValueToBool(v.Value, v.DataType)
		a.inner.WriteBit(m.MemoryArea, m.Address, val)
		return
	}

	// ビットのエリアの 1 ワードは 16 点なので、ワード i は 16 × i 点目から（以前は i 点目に書いて、ワードどうしが重なった。#154 HC7）
	step := uint32(1)
	if a.isBitArea[m.MemoryArea] {
		step = 16
	}
	version := a.varStore.LayoutVersion()
	if v.DataType.IsArrayType() && a.writeArrayChanges(v, m, step) {
		return
	}
	words, ok := encodeVariableWords(a.varStore, v, m.Order())
	if !ok {
		return
	}
	if arr, isArr := v.Value.([]interface{}); isArr && v.DataType.IsArrayType() {
		defer a.written.remember(version, v, m, arr)
	}
	// いまのレジスタと同じワードは書かない（大きい配列の要素 1 つを書き換えたとき、全部のワードを 1 つずつ書くと
	// 数 ms かかった。#154 PCP7）。読めなければ、全部を書く
	current := a.readInnerWords(m.MemoryArea, m.Address, len(words), step)
	for i, w := range words {
		if current != nil && current[i] == w {
			continue
		}
		a.inner.WriteWord(m.MemoryArea, m.Address+uint32(i)*step, w)
	}
}

// readInnerWords は、area の address から count ワードを読む（ビットのエリアは step = 16）。読めなければ nil
func (a *VariableBackedDataStore) readInnerWords(area string, address uint32, count int, step uint32) []uint16 {
	words := make([]uint16, 0, count)
	for len(words) < count {
		n := min(count-len(words), 0xFFFF)
		part, err := a.inner.ReadWords(area, address+uint32(len(words))*step, uint16(n))
		if err != nil || len(part) != n {
			return nil
		}
		words = append(words, part...)
	}
	return words
}

// syncAllVariablesToDataStore は全変数を内部DataStoreに同期する
func (a *VariableBackedDataStore) syncAllVariablesToDataStore() {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	allVars := a.varStore.GetAllVariables()
	for _, v := range allVars {
		mappings := a.varStore.GetMappings(v.ID)
		for _, m := range mappings {
			if m.ProtocolType == a.protocolType {
				a.writeVariableToInner(v, &m)
			}
		}
	}
}

// ============================================================
// レジスタ → 変数
// ============================================================

// readVariableFromInner は、変数のマッピング先のレジスタを読んで変数の値にする
func (a *VariableBackedDataStore) readVariableFromInner(v *variable.Variable, m *variable.ProtocolMapping) (interface{}, bool) {
	if v.DataType.IsBitType() {
		bit, err := a.inner.ReadBit(m.MemoryArea, m.Address)
		return bit, err == nil
	}

	wordCount := v.DataType.WordCountWithResolver(a.varStore.TypeResolver())
	step := uint32(1)
	if a.isBitArea[m.MemoryArea] {
		step = 16
	}
	// 1 回で読めるのは 65535 ワードまで。大きい変数は分けて読む
	// （以前は個数を uint16 に切り詰めて、65536 ワードを超える配列の後ろが 0 になった。#154 HC15）
	words := a.readInnerWords(m.MemoryArea, m.Address, wordCount, step)
	if words == nil {
		return nil, false
	}
	return decodeVariableWords(a.varStore, v, words, m.Order())
}

// syncRangeToVariables は、area のビットの範囲 [start, end)（ビットの番号。ワードのエリアなら ワード × 16 + ビット）が
// 書かれたときに、その範囲に重なるマッピングの変数を、レジスタの値で更新する。
// 変数ごとに 1 回だけ、変数全体を読み直して更新する（変数の一部だけが書かれた場合も正しい値になる）。
//
// 書き込みの単位とマッピングの単位が違っても（ワードのエリアにビットで書いた・ビットのエリアにワードで書いた）、
// どちらもビットの番号で比べるので、取り違えない
func (a *VariableBackedDataStore) syncRangeToVariables(area string, start, end uint64, notes *notifications) {
	updated := make(map[string]bool)
	a.overlapping(area, start, end, func(mv *variable.MappedVariable) {
		if !updated[mv.VariableID] {
			updated[mv.VariableID] = true
			a.syncVariableFromInner(mv, start, end, notes)
		}
	})
}

// syncVariableFromInner は、マッピング先のレジスタを読んで、変数を更新する（レジスタへは書き戻さない）。
// syncMu を持って呼ぶ。通知は notes に足す（syncMu を外してから送る）
//
// [start, end) は書かれた範囲（ビットの番号）。配列の変数は、その範囲に重なる要素だけを読み直す
func (a *VariableBackedDataStore) syncVariableFromInner(mv *variable.MappedVariable, start, end uint64, notes *notifications) {
	v, err := a.varStore.GetVariable(mv.VariableID)
	if err != nil {
		return
	}
	m := mv.Mapping
	a.written.forget(v.ID)
	if a.syncArrayElementsFromInner(v, &m, start, end, notes) {
		return
	}
	if value, ok := a.readVariableFromInner(v, &m); ok {
		if notify, err := a.varStore.UpdateDecodedValueDeferred(v.ID, v.DataType, value, a); err == nil {
			*notes = append(*notes, notify)
		}
	}
}

// syncArrayElementsFromInner は、配列の変数のうち、ビットの範囲 [start, end) に重なる要素だけを、レジスタから読み直す。
// 大きい配列（構造体 10000 個など）では、1 ワード書くたびに全体を読み直すと数 ms かかった（#154 PCP7）。
// 配列でない・要素だけを読み直せないときは false（呼ぶ側が全体を読み直す）
func (a *VariableBackedDataStore) syncArrayElementsFromInner(v *variable.Variable, m *variable.ProtocolMapping, start, end uint64, notes *notifications) bool {
	if !v.DataType.IsArrayType() {
		return false
	}
	resolver := a.varStore.TypeResolver()
	elemType, size, err := variable.ParseArrayType(v.DataType)
	if err != nil || elemType.IsBitType() {
		return false
	}
	elemWords := elemType.WordCountWithResolver(resolver)
	if elemWords <= 0 || elemWords*size != v.DataType.WordCountWithResolver(resolver) {
		return false
	}
	mStart, mEnd := a.mappingBitRange(v, m)
	if start < mStart {
		start = mStart
	}
	if end > mEnd {
		end = mEnd
	}
	if start >= end {
		return false
	}
	elemBits := uint64(elemWords) * 16
	first := int((start - mStart) / elemBits)
	last := int((end - 1 - mStart) / elemBits)
	count := last - first + 1
	if count*2 > size {
		return false // 半分より多ければ、全体を読み直す（手間は変わらない）
	}

	step := uint32(1)
	if a.isBitArea[m.MemoryArea] {
		step = 16
	}
	order := m.Order()
	elems := make([]interface{}, 0, count)
	for i := first; i <= last; i++ {
		words := a.readInnerWords(m.MemoryArea, m.Address+uint32(i*elemWords)*step, elemWords, step)
		if words == nil {
			return false
		}
		value, err := variable.DecodeWords(words, elemType, order, resolver)
		if err != nil {
			return false
		}
		elems = append(elems, value)
	}
	notify, err := a.varStore.UpdateDecodedElementsDeferred(v.ID, v.DataType, first, elems, a)
	if err != nil {
		return false
	}
	*notes = append(*notes, notify)
	return true
}

// afterWrite は、area のビットの範囲 [start, end) に書かれたあとの反映をする。syncMu を持って呼ぶ
func (a *VariableBackedDataStore) afterWrite(area string, start, end uint64, notes *notifications) {
	a.syncRangeToVariables(area, start, end, notes)
	a.syncSharedAreas(area, start, end, "", notes)
}

// write は、内側の DataStore に書いて（do）、書いた範囲の変数に反映する
func (a *VariableBackedDataStore) write(area string, start, end uint64, do func() error) error {
	var notes notifications
	a.syncMu.Lock()
	err := do()
	if err == nil {
		a.afterWrite(area, start, end, &notes)
	}
	a.syncMu.Unlock()
	notes.send()
	return err
}

// ============================================================
// protocol.DataStore インターフェースの実装
// 読み取りはそのまま inner に委譲
// 書き込みは inner に書き込み後、対応する変数を更新
// ============================================================

func (a *VariableBackedDataStore) GetAreas() []protocol.MemoryArea {
	return a.inner.GetAreas()
}

func (a *VariableBackedDataStore) ReadBit(area string, address uint32) (bool, error) {
	return a.inner.ReadBit(area, address)
}

func (a *VariableBackedDataStore) ReadBits(area string, address uint32, count uint16) ([]bool, error) {
	return a.inner.ReadBits(area, address, count)
}

func (a *VariableBackedDataStore) ReadWord(area string, address uint32) (uint16, error) {
	return a.inner.ReadWord(area, address)
}

func (a *VariableBackedDataStore) ReadWords(area string, address uint32, count uint16) ([]uint16, error) {
	return a.inner.ReadWords(area, address, count)
}

func (a *VariableBackedDataStore) WriteBit(area string, address uint32, value bool) error {
	return a.write(area, uint64(address), uint64(address)+1, func() error {
		return a.inner.WriteBit(area, address, value)
	})
}

func (a *VariableBackedDataStore) WriteBits(area string, address uint32, values []bool) error {
	return a.write(area, uint64(address), uint64(address)+uint64(len(values)), func() error {
		return a.inner.WriteBits(area, address, values)
	})
}

func (a *VariableBackedDataStore) WriteWord(area string, address uint32, value uint16) error {
	start, end := a.wordsBitRange(area, address, 1)
	return a.write(area, start, end, func() error {
		return a.inner.WriteWord(area, address, value)
	})
}

func (a *VariableBackedDataStore) WriteWords(area string, address uint32, values []uint16) error {
	start, end := a.wordsBitRange(area, address, len(values))
	return a.write(area, start, end, func() error {
		return a.inner.WriteWords(area, address, values)
	})
}
