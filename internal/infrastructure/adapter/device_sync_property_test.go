package adapter

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"karakuri/internal/domain/protocol"
	"karakuri/internal/domain/variable"
	"karakuri/internal/domain/variable/variabletest"

	"pgregory.net/rapid"
)

// プロパティベーステスト（#155）: 変数と接続先の機器の同期（DeviceSync）を、操作をランダムに並べて確かめる。
// 機器はメモリだけのフェイク。ポーリングの 1 周（書き込み未反映を書く → まとめて読む）を、テストが回す。
//
// 確かめる決まり:
//   - 機器が先: 一度も読めていない変数は、機器に書かない（変数の初期値で機器を上書きしない）。
//     マッピングを変えたら、読み直すまで書かない
//   - 落ち着いたら（書き込み未反映がなくなるまで回したら）、どの変数も機器の中身と一致する
//   - 最後に書いた側が勝つ: 前に落ち着いてから、変数だけが書かれたなら変数の値が、機器だけが変わったなら機器の値が残る。
//     両方なら、どちらかの値（どちらが後かは、同期の側からは見分けられない）。ほかの値（古い値・混ざった値）にはならない
//   - 機器の側で書けないエリアは、変数を変えても機器の値に戻る

const propDevSize = 256

var propDevAreas = []protocol.MemoryArea{
	{ID: "D", Size: propDevSize},
	{ID: "IR", Size: propDevSize, ReadOnly: true},
	{ID: "M", IsBit: true, Size: propDevSize},
}

// fakeDevice は、接続先の機器のメモリ
type fakeDevice struct {
	words map[string][]uint16
	bits  []bool
}

func newFakeDevice(t *rapid.T) *fakeDevice {
	return &fakeDevice{
		words: map[string][]uint16{
			"D":  rapid.SliceOfN(rapid.Uint16(), propDevSize, propDevSize).Draw(t, "D"),
			"IR": rapid.SliceOfN(rapid.Uint16(), propDevSize, propDevSize).Draw(t, "IR"),
		},
		bits: rapid.SliceOfN(rapid.Bool(), propDevSize, propDevSize).Draw(t, "M"),
	}
}

func (d *fakeDevice) image(area string, addr uint32, count int) DeviceImage {
	if area == "M" {
		return DeviceImage{Bits: slices.Clone(d.bits[addr : addr+uint32(count)])}
	}
	return DeviceImage{Words: slices.Clone(d.words[area][addr : addr+uint32(count)])}
}

func (d *fakeDevice) put(area string, addr uint32, img DeviceImage) {
	if area == "M" {
		copy(d.bits[addr:], img.Bits)
		return
	}
	copy(d.words[area][addr:], img.Words)
}

// devVar は、置いた変数と、前に落ち着いてから起きたこと
type devVar struct {
	id    string
	dt    variable.DataType
	area  string
	addr  uint32
	count int // ワード数（M なら 1 点）
	order variable.Order

	userImage   *DeviceImage // 前に落ち着いてから、最後に変数に書いた値
	deviceImage *DeviceImage // 前に落ち着いてから、最後に機器の側で変わった値
}

type devModel struct {
	store  *variable.VariableStore
	world  *variabletest.World
	sync   *DeviceSync
	device *fakeDevice
	vars   []*devVar
	read   map[string]bool // 一度でも機器から読めた変数（マッピングを変えたら消す）
}

func (m *devModel) imageOfValue(t *rapid.T, v *devVar, value any) DeviceImage {
	if v.area == "M" {
		return DeviceImage{Bits: []bool{value == true}}
	}
	words := variable.EncodeWords(value, v.dt, v.order, m.store.TypeResolver())
	if len(words) != v.count {
		t.Fatalf("%s: ワード数 %d, want %d", v.dt, len(words), v.count)
	}
	return DeviceImage{Words: words}
}

// canon は、機器の内容を、変数に読んでから書き直した形にする（BOOL のワードの 2 は 1 に、STRING の NUL のあとは 0 になるなど、
// 変数では元のワードを作り直せない内容があるので、この形で比べる）
func (m *devModel) canon(t *rapid.T, v *devVar, img DeviceImage) DeviceImage {
	if v.area == "M" {
		return img
	}
	value, err := variable.DecodeWords(img.Words, v.dt, v.order, m.store.TypeResolver())
	if err != nil {
		return img // 読めない内容（変数には反映しない）
	}
	if v.dt == variable.TypeBOOL {
		value = img.Words[0] != 0
	}
	// 変数ストアは、入れるときに型に合わせ直す（REAL のシグナリング NaN はクワイエット NaN になる）
	if conv, err := variable.ConvertValueWithResolver(value, v.dt, m.store.TypeResolver()); err == nil {
		value = conv
	}
	return m.imageOfValue(t, v, value)
}

func (m *devModel) currentImage(t *rapid.T, v *devVar) DeviceImage {
	cur, err := m.store.GetVariable(v.id)
	if err != nil {
		t.Fatal(err)
	}
	return m.imageOfValue(t, v, cur.Value)
}

// place は、変数を重ならないように置く
func (m *devModel) place(t *rapid.T) {
	next := map[string]uint32{}
	n := rapid.IntRange(1, 6).Draw(t, "vars")
	for i := range n {
		area := rapid.SampledFrom([]string{"D", "IR", "M"}).Draw(t, fmt.Sprintf("v%d.area", i))
		var tv variabletest.TypedValue
		if area == "M" {
			tv = variabletest.TypedValue{DT: variable.TypeBOOL, Value: rapid.Bool().Draw(t, fmt.Sprintf("v%d.init", i))}
		} else {
			tv = m.world.Type(t, fmt.Sprintf("v%d", i), 1)
		}
		count := tv.DT.WordCountWithResolver(m.store.TypeResolver())
		if area == "M" {
			count = 1
		}
		addr := next[area] + uint32(rapid.IntRange(0, 4).Draw(t, fmt.Sprintf("v%d.gap", i)))
		if count > 16 || addr+uint32(count) > propDevSize {
			continue
		}
		next[area] = addr + uint32(count)
		created, err := m.store.CreateVariable(fmt.Sprintf("V%d", i), tv.DT, tv.Value)
		if err != nil {
			t.Fatalf("%s: %v", tv.DT, err)
		}
		v := &devVar{id: created.ID, dt: tv.DT, area: area, addr: addr, count: count, order: variabletest.Order().Draw(t, fmt.Sprintf("v%d.order", i))}
		m.setMapping(t, v)
		m.vars = append(m.vars, v)
	}
}

func (m *devModel) setMapping(t *rapid.T, v *devVar) {
	mp := variable.ProtocolMapping{ProtocolType: m.sync.Key(), MemoryArea: v.area, Address: v.addr, Endianness: v.order.Endianness, ByteOrder: v.order.ByteOrder}
	if err := m.store.SetMappings(v.id, []variable.ProtocolMapping{mp}); err != nil {
		t.Fatal(err)
	}
	delete(m.read, v.id)
}

func (m *devModel) varOf(id string) *devVar {
	for _, v := range m.vars {
		if v.id == id {
			return v
		}
	}
	return nil
}

// writePending は、書き込み未反映を 1 つずつ機器に書く（機器が先の決まりを確かめながら）
func (m *devModel) checkWrite(t *rapid.T, w PendingWrite) *devVar {
	v := m.varOf(w.VariableID)
	if v == nil {
		t.Fatalf("知らない変数への書き込み %+v", w)
	}
	if !m.read[v.id] {
		t.Fatalf("%s（%s %d）: 機器から読む前に書こうとした", v.dt, v.area, v.addr)
	}
	if propDevAreas[slices.IndexFunc(propDevAreas, func(a protocol.MemoryArea) bool { return a.ID == v.area })].ReadOnly {
		t.Fatalf("%s（%s %d）: 書けないエリアに書こうとした", v.dt, v.area, v.addr)
	}
	if w.Area != v.area || w.Address != v.addr {
		t.Fatalf("%s: 書く場所 %s %d, want %s %d", v.dt, w.Area, w.Address, v.area, v.addr)
	}
	return v
}

// readAll は、PlanReads の範囲を機器から読んで反映する
func (m *devModel) readAll(t *rapid.T) {
	for _, b := range m.sync.PlanReads() {
		img := m.device.image(b.Area, b.Address, b.Count)
		m.sync.ApplyRead(b, img.Words, img.Bits, time.Now())
		for _, v := range m.vars {
			if v.area == b.Area && v.addr >= b.Address && v.addr+uint32(v.count) <= b.Address+uint32(b.Count) {
				m.read[v.id] = true
			}
		}
	}
}

// cycle は、ポーリングの 1 周
func (m *devModel) cycle(t *rapid.T) {
	for _, w := range m.sync.PendingWrites() {
		m.checkWrite(t, w)
		m.device.put(w.Area, w.Address, w.Image)
		m.sync.WriteDone(w)
	}
	m.readAll(t)
}

// settle は、書き込み未反映がなくなるまで回し、決まりどおりの値に落ち着いたかを確かめる
func (m *devModel) settle(t *rapid.T) {
	for range 5 {
		m.cycle(t)
		if len(m.sync.PendingWrites()) == 0 {
			break
		}
	}
	if pw := m.sync.PendingWrites(); len(pw) > 0 {
		t.Fatalf("5 周しても書き込み未反映が残る: %+v", pw)
	}
	for _, v := range m.vars {
		dev := m.canon(t, v, m.device.image(v.area, v.addr, v.count))
		got := m.currentImage(t, v)
		if !got.equal(dev) {
			t.Fatalf("%s（%s %d）: 落ち着いたのに変数 %v と機器 %v が食い違う", v.dt, v.area, v.addr, got, dev)
		}
		switch {
		case v.area == "IR":
			// 書けないエリアは機器の値（上で確かめた）
		case v.userImage != nil && v.deviceImage != nil:
			if !dev.equal(*v.userImage) && !dev.equal(m.canon(t, v, *v.deviceImage)) {
				t.Fatalf("%s（%s %d）: 変数の値 %v でも機器の値 %v でもない %v になった", v.dt, v.area, v.addr, *v.userImage, *v.deviceImage, dev)
			}
		case v.userImage != nil:
			if !dev.equal(*v.userImage) {
				t.Fatalf("%s（%s %d）: 変数に書いた %v が機器に届かず %v", v.dt, v.area, v.addr, *v.userImage, dev)
			}
		case v.deviceImage != nil:
			if !dev.equal(m.canon(t, v, *v.deviceImage)) {
				t.Fatalf("%s（%s %d）: 機器の側の変更 %v が %v になった", v.dt, v.area, v.addr, *v.deviceImage, dev)
			}
		}
		v.userImage, v.deviceImage = nil, nil
	}
}

func (m *devModel) userWrite(t *rapid.T, v *devVar) {
	value := m.world.ValueOf(t, "value", v.dt)
	if v.area == "M" {
		value = rapid.Bool().Draw(t, "bool")
	}
	if err := m.store.UpdateValue(v.id, value); err != nil {
		t.Fatal(err)
	}
	img := m.currentImage(t, v)
	v.userImage = &img
}

func TestProperty_DeviceSync(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		store := variable.NewVariableStore()
		m := &devModel{store: store, world: variabletest.NewWorld(t, store), device: newFakeDevice(t), read: map[string]bool{}}
		m.sync = NewDeviceSync(store, "client:prop", propDevAreas, nil)
		defer m.sync.Detach()
		m.place(t)
		if len(m.vars) == 0 {
			t.Skip("置ける変数がない")
		}
		// 初めの値は機器のもの（変数の初期値で機器を上書きしない）
		for _, v := range m.vars {
			img := m.device.image(v.area, v.addr, v.count)
			v.deviceImage = &img
		}
		pick := func(t *rapid.T) *devVar { return rapid.SampledFrom(m.vars).Draw(t, "var") }

		t.Repeat(map[string]func(*rapid.T){
			"変数に書く": func(t *rapid.T) { m.userWrite(t, pick(t)) },
			"機器の側で変わる": func(t *rapid.T) {
				v := pick(t)
				var img DeviceImage
				if v.area == "M" {
					img = DeviceImage{Bits: []bool{rapid.Bool().Draw(t, "bit")}}
				} else {
					img = m.imageOfValue(t, v, m.world.ValueOf(t, "device", v.dt))
				}
				m.device.put(v.area, v.addr, img)
				v.deviceImage = &img
			},
			"1 周する": m.cycle,
			"読むだけ":  m.readAll,
			"送っている間に変数が変わる": func(t *rapid.T) {
				pws := m.sync.PendingWrites()
				if len(pws) == 0 {
					t.Skip("書き込み未反映がない")
				}
				w := rapid.SampledFrom(pws).Draw(t, "write")
				v := m.checkWrite(t, w)
				// 送る値を取ったあとに、変数が変わる（元の値に戻すことも）
				if rapid.Bool().Draw(t, "back") {
					dev := m.device.image(v.area, v.addr, v.count)
					if v.area == "M" {
						_ = m.store.UpdateValue(v.id, dev.Bits[0])
					} else if back, err := variable.DecodeWords(dev.Words, v.dt, v.order, store.TypeResolver()); err == nil {
						_ = m.store.UpdateValue(v.id, back)
					}
					img := m.currentImage(t, v)
					v.userImage = &img
				} else {
					m.userWrite(t, v)
				}
				m.device.put(w.Area, w.Address, w.Image)
				m.sync.WriteDone(w)
			},
			"書き込みが失敗する": func(t *rapid.T) {
				pws := m.sync.PendingWrites()
				if len(pws) == 0 {
					t.Skip("書き込み未反映がない")
				}
				w := rapid.SampledFrom(pws).Draw(t, "write")
				m.checkWrite(t, w)
				m.sync.WriteFailed(w, "タイムアウト")
			},
			"ワードの並びを変える": func(t *rapid.T) {
				v := pick(t)
				if v.area == "M" {
					t.Skip("BOOL")
				}
				// マッピングを変えたら、機器の値を読み直す（それまでの変数への書き込みは届かない）
				m.settle(t)
				v.order = variabletest.Order().Draw(t, "order")
				m.setMapping(t, v)
				img := m.device.image(v.area, v.addr, v.count)
				v.deviceImage = &img
				m.settle(t)
			},
			"落ち着かせる": m.settle,
		})
		m.settle(t)
	})
}
