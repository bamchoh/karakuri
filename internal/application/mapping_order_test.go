package application

import (
	"testing"

	"karakuri/internal/domain/protocol"
	"karakuri/internal/domain/protocol/protocoltest"
)

// orderedFactory は、マッピングの並びの既定を持つフェイクのファクトリー（オムロン・三菱のつもり）
type orderedFactory struct {
	*protocoltest.Factory
	order protocol.MappingOrder
}

func (f *orderedFactory) DefaultMappingOrder() protocol.MappingOrder { return f.order }

// マッピングの並びを省いたら、マッピング先のプロトコルの既定にする。書いたものはそのまま（#154 PCP1・PCP2）。
// 以前は、どのプロトコルでも上位ワードが先・上位バイトが先だった
func TestUpdateVariableMappings_DefaultOrderOfProtocol(t *testing.T) {
	svc := NewPLCService()
	t.Cleanup(svc.Shutdown)
	svc.RegisterFactory(protocoltest.NewFactory("modbus-tcp", "tcp", "Modbus TCP"))
	svc.RegisterFactory(&orderedFactory{protocoltest.NewFactory("plc", "tcp", "PLC"), protocol.MappingOrder{Endianness: "little", ByteOrder: "little"}})
	for _, pt := range []string{"modbus-tcp", "plc"} {
		if err := svc.AddServer(pt, "tcp"); err != nil {
			t.Fatal(err)
		}
	}

	// マッピング先の一覧に、既定の並びが出る（プロトコルが決めていなければ big）
	targets := map[string]MappingTargetDTO{}
	for _, m := range svc.GetMappingTargets() {
		targets[m.ProtocolType] = m
	}
	if m := targets["plc"]; m.DefaultEndianness != "little" || m.DefaultByteOrder != "little" {
		t.Errorf("plc の既定 = %q / %q", m.DefaultEndianness, m.DefaultByteOrder)
	}
	if m := targets["modbus-tcp"]; m.DefaultEndianness != "big" || m.DefaultByteOrder != "big" {
		t.Errorf("modbus-tcp の既定 = %q / %q", m.DefaultEndianness, m.DefaultByteOrder)
	}

	v, err := svc.CreateVariable("S", "STRING[2]", "AB")
	if err != nil {
		t.Fatal(err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(svc.UpdateVariableMappings(v.ID, []ProtocolMappingDTO{
		{ProtocolType: "plc", MemoryArea: "holdingRegisters", Address: 0},                                       // 省いた: 既定（下位が先）
		{ProtocolType: "plc", MemoryArea: "holdingRegisters", Address: 10, Endianness: "big", ByteOrder: "big"}, // 書いた: そのまま
		{ProtocolType: "modbus-tcp", MemoryArea: "holdingRegisters", Address: 0},                                // 既定のないプロトコル: 上位が先
	}))
	got, err := svc.GetVariableMappings(v.ID)
	must(err)
	want := []struct{ e, b string }{{"little", "little"}, {"big", "big"}, {"big", "big"}}
	for i, w := range want {
		if got[i].Endianness != w.e || got[i].ByteOrder != w.b {
			t.Errorf("マッピング %d の並び = %q / %q, want %q / %q", i, got[i].Endianness, got[i].ByteOrder, w.e, w.b)
		}
	}

	// レジスタには、その並びで書かれる
	read := func(pt string, addr int) int {
		t.Helper()
		w, err := svc.ReadWords(pt, "holdingRegisters", addr, 1)
		must(err)
		return w[0]
	}
	if w := read("plc", 0); w != 0x4241 {
		t.Errorf("plc の 0 番地 = %#04x, want 0x4241（先の文字が下位バイト）", w)
	}
	if w := read("plc", 10); w != 0x4142 {
		t.Errorf("plc の 10 番地 = %#04x, want 0x4142", w)
	}
	if w := read("modbus-tcp", 0); w != 0x4142 {
		t.Errorf("modbus-tcp の 0 番地 = %#04x, want 0x4142", w)
	}

	// 並びの値が違えば断る
	if err := svc.UpdateVariableMappings(v.ID, []ProtocolMappingDTO{{ProtocolType: "plc", MemoryArea: "holdingRegisters", ByteOrder: "middle"}}); err == nil {
		t.Error("byteOrder = middle を受け付けた")
	}
}

// 項目を足す前のプロジェクト（byteOrder がない）は、上位バイトが先のまま読み、保存し直しても項目を足さない。
// 画面と API には "big" と書いて返す（読み戻して送り返したとき、プロトコルの既定に置き換わらないように）
func TestImportProject_KeepsOldByteOrder(t *testing.T) {
	svc := NewPLCService()
	t.Cleanup(svc.Shutdown)
	svc.RegisterFactory(&orderedFactory{protocoltest.NewFactory("plc", "tcp", "PLC"), protocol.MappingOrder{Endianness: "little", ByteOrder: "little"}})
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(svc.AddServer("plc", "tcp"))
	v, err := svc.CreateVariable("S", "STRING[2]", "AB")
	must(err)
	must(svc.UpdateVariableMappings(v.ID, []ProtocolMappingDTO{{ProtocolType: "plc", MemoryArea: "holdingRegisters", Address: 0, Endianness: "big", ByteOrder: "big"}}))
	data := svc.ExportProject()
	// 古いファイルのつもりで、byteOrder を消す
	for i := range data.Variables {
		for j := range data.Variables[i].Mappings {
			data.Variables[i].Mappings[j].ByteOrder = ""
		}
	}
	must(svc.ImportProject(data))

	again := svc.ExportProject()
	if bo := again.Variables[0].Mappings[0].ByteOrder; bo != "" {
		t.Errorf("保存し直した byteOrder = %q, want 空（古いファイルと同じ形）", bo)
	}
	vars := svc.GetVariables()
	got, err := svc.GetVariableMappings(vars[0].ID)
	must(err)
	if got[0].ByteOrder != "big" || got[0].Endianness != "big" {
		t.Errorf("画面に返す並び = %q / %q, want big / big", got[0].Endianness, got[0].ByteOrder)
	}
	w, err := svc.ReadWords("plc", "holdingRegisters", 0, 1)
	must(err)
	if w[0] != 0x4142 {
		t.Errorf("0 番地 = %#04x, want 0x4142（古いマッピングは上位バイトが先のまま）", w[0])
	}
}
