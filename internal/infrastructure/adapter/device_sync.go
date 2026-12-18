package adapter

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"karakuri/internal/domain/protocol"
	"karakuri/internal/domain/variable"
)

// DeviceSync は、変数と外部の機器（クライアントの接続先）のアドレスを同期するための状態を持つ。
// 通信そのものはしない。何を読むか（PlanReads）・何を書くか（PendingWrites）を返し、
// 通信の結果（ApplyRead / ReadFailed / WriteDone / WriteFailed）を受け取って変数と状態に反映する。
//
// マッピングは variable.ProtocolMapping で、ProtocolType がこの DeviceSync のキー（"client:<接続先の ID>"）のもの。
//
// 決まり:
//   - 機器が先: マッピングしてから一度も機器から読めていない変数は、機器に書かない（変数の初期値で機器を上書きしないため）
//   - 読めた変数の値が変わると（画面・スクリプト・サーバーのクライアントなど、この同期以外から）、「書き込み未反映」にする。
//     書き込みが反映されるまでは、読み取った値で変数を上書きしない
//   - 読み取りが続けて失敗した回数が threshold 以上になったら「通信エラー」にする。値は最後に読めたまま残す
//   - 機器の側で書き込めないエリア（MemoryArea.ReadOnly）は読むだけ。変数を変えても、次の読み取りで機器の値に戻す
//   - ビットのエリアには BOOL の変数だけをマッピングできる
//
// OnVariableChanged は変数ストアから（どのゴルーチンからでも）呼ばれる。ほかのメソッドはポーリングのゴルーチンから呼ぶ。
// 変数ストアの更新（UpdateValueFrom）は d.mu の外で行う。
type DeviceSync struct {
	varStore  *variable.VariableStore
	key       string
	areas     map[string]protocol.MemoryArea
	onPending func() // 書き込み未反映が増えたときに呼ぶ（すぐに送るため）

	mu      sync.Mutex
	entries map[string]*syncEntry // 変数 ID → 状態

	// beforeApplyUpdates はテスト用: ApplyRead が d.mu を外してから変数を更新するまでの間に呼ぶ
	beforeApplyUpdates func()
}

// 変数の同期の状態
const (
	SyncStateUnknown   = ""           // まだ読めていない
	SyncStateOK        = "ok"         // 最後の読み取りが成功
	SyncStateCommError = "comm_error" // 読み取りが続けて失敗した
	SyncStateInvalid   = "invalid"    // マッピングが使えない（ビットのエリアに BOOL 以外など）
)

// DeviceImage はマッピング先の内容（ワードのエリアなら Words、ビットのエリアなら Bits）
type DeviceImage struct {
	Words []uint16
	Bits  []bool
}

func (a DeviceImage) equal(b DeviceImage) bool {
	return slices.Equal(a.Words, b.Words) && slices.Equal(a.Bits, b.Bits)
}

// ReadBlock は 1 つにまとめて読む範囲（MaxReadCount より大きければ、呼ぶ側が分けて読む）
type ReadBlock struct {
	Area    string
	Address uint32
	Count   int
	IsBit   bool
}

// PendingWrite は機器に書く内容
type PendingWrite struct {
	VariableID string
	Area       string
	Address    uint32
	Image      DeviceImage
}

// VariableSyncStatus は変数 1 つの同期の状態
type VariableSyncStatus struct {
	State        string
	WritePending bool
	Error        string    // 最後の失敗の理由（読み取りまたは書き込み）
	At           time.Time // 最後に読めた時刻
}

type syncEntry struct {
	// マッピングと型（変わったら状態を作り直す）
	area     string
	address  uint32
	order    variable.Order
	dataType variable.DataType
	layout   string // 型の並び（構造体のフィールドの順・型まで。構造体型を変えたら作り直すため）
	count    int    // ワード数（ビットのエリアなら 1）

	changes   uint64      // この同期以外から変数が変わった回数
	userValue interface{} // この同期以外から最後に書かれた値

	synced bool // 機器から一度でも読めたか
	last   DeviceImage
	// lastAsValue は、last を変数の値にしてから書き直した内容。変数の値では作り直せない内容（BOOL のワードの 2、
	// 9999 年を超える DATE、STRING の NUL のあとの文字など）は、last と違う。変数がこの内容のままなら、変わっていないので書かない
	lastAsValue  DeviceImage
	pending      *DeviceImage
	writeErr     string
	readFailures int
	state        string
	readErr      string
	at           time.Time
}

// NewDeviceSync は DeviceSync を作り、変数ストアの通知先に登録する
func NewDeviceSync(varStore *variable.VariableStore, key string, areas []protocol.MemoryArea, onPending func()) *DeviceSync {
	d := &DeviceSync{
		varStore:  varStore,
		key:       key,
		areas:     make(map[string]protocol.MemoryArea, len(areas)),
		onPending: onPending,
		entries:   make(map[string]*syncEntry),
	}
	for _, a := range areas {
		d.areas[a.ID] = a
	}
	varStore.AddListener(d)
	return d
}

// Key はマッピングの ProtocolType に使うキーを返す
func (d *DeviceSync) Key() string { return d.key }

// Detach は変数ストアの通知先から外す（接続先を削除するときに呼ぶ）
func (d *DeviceSync) Detach() {
	d.varStore.RemoveListener(d)
}

func (d *DeviceSync) mappingOf(mappings []variable.ProtocolMapping) *variable.ProtocolMapping {
	for i := range mappings {
		if mappings[i].ProtocolType == d.key {
			return &mappings[i]
		}
	}
	return nil
}

// entryLocked は変数のマッピングに合った状態を返す（マッピングか型が変わっていたら作り直す）
func (d *DeviceSync) entryLocked(v *variable.Variable, m *variable.ProtocolMapping) *syncEntry {
	area, ok := d.areas[m.MemoryArea]
	count := 1
	if ok && !area.IsBit {
		count = v.DataType.WordCountWithResolver(d.varStore.TypeResolver())
	}
	layout := layoutOf(v.DataType, d.varStore.TypeResolver(), 0)
	e := d.entries[v.ID]
	if e == nil || e.area != m.MemoryArea || e.address != m.Address || e.order != m.Order() || e.dataType != v.DataType || e.layout != layout || e.count != count {
		// マッピング・型（構造体型のフィールドの順や型も）が変わったら、機器から読み直すまで書かない
		e = &syncEntry{area: m.MemoryArea, address: m.Address, order: m.Order(), dataType: v.DataType, layout: layout, count: count}
		switch {
		case !ok:
			e.state, e.readErr = SyncStateInvalid, "接続先にないエリアです: "+m.MemoryArea
		case area.IsBit && !v.DataType.IsBitType():
			e.state, e.readErr = SyncStateInvalid, "ビットのエリアには BOOL の変数だけを割り当てられます"
		case count < 1:
			e.state, e.readErr = SyncStateInvalid, "変数の大きさが分かりません"
		case area.Size > 0 && uint64(m.Address)+uint64(count) > uint64(area.Size):
			e.state, e.readErr = SyncStateInvalid, "エリアの範囲を超えています"
		}
		d.entries[v.ID] = e
	}
	return e
}

// imageOf は変数の値を、マッピング先に書く内容にする
func (d *DeviceSync) imageOf(v *variable.Variable, e *syncEntry) (DeviceImage, bool) {
	if d.areas[e.area].IsBit {
		return DeviceImage{Bits: []bool{variable.ValueToBool(v.Value, v.DataType)}}, true
	}
	words, ok := encodeVariableWords(d.varStore, v, e.order)
	if !ok || len(words) != e.count {
		return DeviceImage{}, false
	}
	return DeviceImage{Words: words}, true
}

// OnVariableChanged は変数が変わったときに呼ばれる（この同期が読み取りで更新したときは呼ばれない）
func (d *DeviceSync) OnVariableChanged(v *variable.Variable, mappings []variable.ProtocolMapping) {
	m := d.mappingOf(mappings)
	if m == nil {
		return
	}
	d.mu.Lock()
	e := d.entryLocked(v, m)
	e.changes++
	e.userValue = v.Value
	notify := false
	if e.state != SyncStateInvalid && e.synced && d.areas[e.area].ReadOnly {
		// 読むだけのエリア: 機器に書けないので、次の読み取りで機器の値に戻す
		e.synced = false
	} else if e.state != SyncStateInvalid && e.synced {
		if img, ok := d.imageOf(v, e); ok {
			if img.equal(e.last) || img.equal(e.lastAsValue) {
				// 機器と同じ値に戻った。読んだ値のまま（名前の変更・同じマッピングの保存などの通知）なら、
				// 書き直した内容が機器と違っても、書かない（機器の値を、丸めた値で上書きしない）
				e.pending = nil
			} else {
				e.pending = &img
				notify = true
			}
		}
	}
	d.mu.Unlock()
	if notify && d.onPending != nil {
		d.onPending()
	}
}

type mappedVar struct {
	v *variable.Variable
	e *syncEntry
}

// mappedLocked はこの接続先にマッピングされた変数と状態を返す（マッピングがなくなった変数の状態は消す）
func (d *DeviceSync) mappedLocked() []mappedVar {
	byVar := d.varStore.GetAllMappingsForProtocol(d.key)
	result := make([]mappedVar, 0, len(byVar))
	for id, ms := range byVar {
		v, err := d.varStore.GetVariable(id)
		if err != nil || len(ms) == 0 {
			continue
		}
		m := ms[0]
		result = append(result, mappedVar{v: v, e: d.entryLocked(v, &m)})
	}
	for id := range d.entries {
		if _, ok := byVar[id]; !ok {
			delete(d.entries, id)
		}
	}
	return result
}

// PlanReads は読む範囲を返す。エリアごとに、重なるか隣り合う範囲を 1 つにまとめる
func (d *DeviceSync) PlanReads() []ReadBlock {
	d.mu.Lock()
	defer d.mu.Unlock()
	type span struct{ start, end uint32 } // [start, end)
	spans := make(map[string][]span)
	for _, mv := range d.mappedLocked() {
		if mv.e.state == SyncStateInvalid {
			continue
		}
		spans[mv.e.area] = append(spans[mv.e.area], span{mv.e.address, mv.e.address + uint32(mv.e.count)})
	}
	var blocks []ReadBlock
	for area, ss := range spans {
		sort.Slice(ss, func(i, j int) bool { return ss[i].start < ss[j].start })
		cur := ss[0]
		flush := func() {
			blocks = append(blocks, ReadBlock{Area: area, Address: cur.start, Count: int(cur.end - cur.start), IsBit: d.areas[area].IsBit})
		}
		for _, s := range ss[1:] {
			if s.start <= cur.end {
				if s.end > cur.end {
					cur.end = s.end
				}
				continue
			}
			flush()
			cur = s
		}
		flush()
	}
	sort.Slice(blocks, func(i, j int) bool {
		if blocks[i].Area != blocks[j].Area {
			return blocks[i].Area < blocks[j].Area
		}
		return blocks[i].Address < blocks[j].Address
	})
	return blocks
}

func (e *syncEntry) inBlock(b ReadBlock) bool {
	return e.area == b.Area && e.address >= b.Address && uint64(e.address)+uint64(e.count) <= uint64(b.Address)+uint64(b.Count)
}

// ApplyRead は読めた内容を、範囲に入る変数に反映する。words / bits は block.Address からの内容
func (d *DeviceSync) ApplyRead(block ReadBlock, words []uint16, bits []bool, at time.Time) {
	type update struct {
		id      string
		value   interface{}
		changes uint64 // 読んだ時点の、この同期以外から変わった回数
	}
	var updates []update

	d.mu.Lock()
	for _, mv := range d.mappedLocked() {
		e := mv.e
		if e.state == SyncStateInvalid || !e.inBlock(block) {
			continue
		}
		off := int(e.address - block.Address)
		var img DeviceImage
		if block.IsBit {
			if off >= len(bits) {
				continue
			}
			img.Bits = []bool{bits[off]}
		} else {
			if off+e.count > len(words) {
				continue
			}
			img.Words = slices.Clone(words[off : off+e.count])
		}
		e.readFailures = 0
		e.state = SyncStateOK
		e.readErr = ""
		e.at = at
		if e.pending != nil {
			// 書き込みが反映されるまでは、読み取った値で上書きしない
			continue
		}
		if e.synced && img.equal(e.last) {
			continue
		}
		var value interface{}
		ok := true
		if block.IsBit {
			value = img.Bits[0]
		} else {
			value, ok = decodeVariableWords(d.varStore, mv.v, img.Words, e.order)
		}
		if !ok {
			e.state, e.readErr = SyncStateInvalid, "読んだ内容を変数の値にできません"
			continue
		}
		e.last = img
		e.lastAsValue = img
		read := *mv.v
		read.Value = value
		// 変数ストアは、入れるときに型に合わせ直す（REAL のシグナリング NaN はクワイエット NaN になる）ので、同じ変換を通す
		if conv, err := variable.ConvertValueWithResolver(value, mv.v.DataType, d.varStore.TypeResolver()); err == nil {
			read.Value = conv
		}
		if asValue, ok := d.imageOf(&read, e); ok {
			e.lastAsValue = asValue
		}
		e.synced = true
		updates = append(updates, update{id: mv.v.ID, value: value, changes: e.changes})
	}
	d.mu.Unlock()

	if d.beforeApplyUpdates != nil {
		d.beforeApplyUpdates()
	}
	for _, u := range updates {
		// 自分を通知先から外す（読んだ値を機器へ書き戻さない）
		_ = d.varStore.UpdateValueFrom(u.id, u.value, d)
	}

	// d.mu を外していた間に、ほかから変数が書かれていたら、読んだ値で上書きしてしまっている。
	// 書かれた値に戻す（書き込み未反映は OnVariableChanged が付けてあるので、機器へも送られる。#154 CL2）
	for round := 0; round < 3 && len(updates) > 0; round++ {
		var restores []update
		d.mu.Lock()
		for _, u := range updates {
			if e := d.entries[u.id]; e != nil && e.changes != u.changes {
				restores = append(restores, update{id: u.id, value: e.userValue, changes: e.changes})
			}
		}
		d.mu.Unlock()
		for _, r := range restores {
			_ = d.varStore.UpdateValueFrom(r.id, r.value, d)
		}
		updates = restores
	}
}

// layoutOf は、型の並びを表す文字列（構造体はフィールドの名前・型・位置まで）。
// 型の名前とワード数が同じでも、構造体型のフィールドの順や型を変えたら違う文字列になる
func layoutOf(dt variable.DataType, resolver variable.TypeResolver, depth int) string {
	if depth > 16 {
		return string(dt)
	}
	switch {
	case dt.IsArrayType():
		elem, size, err := variable.ParseArrayType(dt)
		if err != nil {
			return string(dt)
		}
		return fmt.Sprintf("[%d]%s", size, layoutOf(elem, resolver, depth+1))
	case dt.IsStructType() && resolver != nil:
		def, err := resolver.ResolveStructDef(string(dt))
		if err != nil {
			return string(dt)
		}
		var b strings.Builder
		b.WriteString(string(dt) + "{")
		for _, f := range def.Fields {
			fmt.Fprintf(&b, "%s@%d:%s;", f.Name, f.Offset, layoutOf(f.DataType, resolver, depth+1))
		}
		b.WriteString("}")
		return b.String()
	default:
		return string(dt)
	}
}

// ReadFailed は範囲の読み取りが失敗したことを記録する。続けて threshold 回失敗したら「通信エラー」にする
func (d *DeviceSync) ReadFailed(block ReadBlock, errMsg string, threshold int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, mv := range d.mappedLocked() {
		e := mv.e
		if e.state == SyncStateInvalid || !e.inBlock(block) {
			continue
		}
		e.readFailures++
		e.readErr = errMsg
		if e.readFailures >= threshold {
			e.state = SyncStateCommError
		}
	}
}

// SplitReadBlock は、まとめて読む範囲を、変数ごとの範囲に分ける（重なる変数どうしは分けられないので 1 つにする）。
// まとめて読んだ範囲を機器が断ったときに、変数ごとに読み直すために使う（#154 CL6）
func (d *DeviceSync) SplitReadBlock(block ReadBlock) []ReadBlock {
	d.mu.Lock()
	defer d.mu.Unlock()
	type span struct{ start, end uint32 }
	var ss []span
	for _, mv := range d.mappedLocked() {
		e := mv.e
		if e.state == SyncStateInvalid || !e.inBlock(block) {
			continue
		}
		ss = append(ss, span{e.address, e.address + uint32(e.count)})
	}
	if len(ss) == 0 {
		return nil
	}
	sort.Slice(ss, func(i, j int) bool { return ss[i].start < ss[j].start })
	var blocks []ReadBlock
	cur := ss[0]
	flush := func() {
		blocks = append(blocks, ReadBlock{Area: block.Area, Address: cur.start, Count: int(cur.end - cur.start), IsBit: block.IsBit})
	}
	for _, s := range ss[1:] {
		if s.start < cur.end { // 重なるものだけまとめる（隣り合うものは分ける）
			cur.end = max(cur.end, s.end)
			continue
		}
		flush()
		cur = s
	}
	flush()
	return blocks
}

// ReadRefused は、範囲の読み取りを機器が断った（例外応答）ことを記録する。
// 通信の失敗ではない（機器は答えている）ので、続けて失敗した回数は数えず、すぐに「通信エラー」にして理由を出す
// （以前は通信の失敗と同じに数え、threshold 回までは正常のまま出していた。#154 CL6）
func (d *DeviceSync) ReadRefused(block ReadBlock, errMsg string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, mv := range d.mappedLocked() {
		e := mv.e
		if e.state == SyncStateInvalid || !e.inBlock(block) {
			continue
		}
		e.readErr = "機器が読み取りを断りました: " + errMsg
		e.state = SyncStateCommError
	}
}

// PendingWrites は機器に書く内容（書き込み未反映の変数）を、エリアとアドレスの順に返す
func (d *DeviceSync) PendingWrites() []PendingWrite {
	d.mu.Lock()
	defer d.mu.Unlock()
	var result []PendingWrite
	for _, mv := range d.mappedLocked() {
		e := mv.e
		if e.pending == nil || e.state == SyncStateInvalid {
			continue
		}
		result = append(result, PendingWrite{
			VariableID: mv.v.ID,
			Area:       e.area,
			Address:    e.address,
			Image:      DeviceImage{Words: slices.Clone(e.pending.Words), Bits: slices.Clone(e.pending.Bits)},
		})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Area != result[j].Area {
			return result[i].Area < result[j].Area
		}
		return result[i].Address < result[j].Address
	})
	return result
}

// WriteDone は書き込みが反映されたことを記録する（送っている間に値がまた変わっていたら、書き込み未反映のまま）
func (d *DeviceSync) WriteDone(w PendingWrite) {
	d.mu.Lock()
	e := d.entries[w.VariableID]
	if e == nil || e.area != w.Area || e.address != w.Address {
		d.mu.Unlock()
		return
	}
	e.last = w.Image
	e.lastAsValue = w.Image
	e.writeErr = ""
	if e.pending != nil && e.pending.equal(w.Image) {
		e.pending = nil
	}
	// 送っている間に、変数が元の値（送る前の機器の値）に戻っていたら、OnVariableChanged は「書かなくてよい」にしている。
	// 機器はいま送った値なので、変数の値を送り直す（#154 CL1）
	notify := false
	if e.pending == nil && e.state != SyncStateInvalid && !d.areas[e.area].ReadOnly {
		if v, err := d.varStore.GetVariable(w.VariableID); err == nil {
			if img, ok := d.imageOf(v, e); ok && !img.equal(e.last) {
				e.pending = &img
				notify = true
			}
		}
	}
	d.mu.Unlock()
	if notify && d.onPending != nil {
		d.onPending()
	}
}

// WriteFailed は書き込みが失敗したことを記録する（書き込み未反映のまま。次の周期に送り直す）
func (d *DeviceSync) WriteFailed(w PendingWrite, errMsg string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if e := d.entries[w.VariableID]; e != nil {
		e.writeErr = errMsg
	}
}

// Statuses はマッピングされた変数の同期の状態を返す（変数 ID → 状態）
func (d *DeviceSync) Statuses() map[string]VariableSyncStatus {
	d.mu.Lock()
	defer d.mu.Unlock()
	result := make(map[string]VariableSyncStatus)
	for _, mv := range d.mappedLocked() {
		e := mv.e
		errMsg := e.readErr
		if e.writeErr != "" {
			errMsg = e.writeErr
		}
		result[mv.v.ID] = VariableSyncStatus{State: e.state, WritePending: e.pending != nil, Error: errMsg, At: e.at}
	}
	return result
}
