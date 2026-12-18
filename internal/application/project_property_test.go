package application

import (
	"encoding/json"
	"fmt"
	"testing"

	"karakuri/internal/domain/protocol/protocoltest"
	"karakuri/internal/domain/variable"
	"karakuri/internal/domain/variable/variabletest"

	"pgregory.net/rapid"
)

// プロパティベーステスト（#155）: ランダムな構造体型・変数（どの型の、どの値も）・マッピング・スクリプトを作り、
// プロジェクトを保存して（JSON にして）読み込み、また保存すると、同じものになる。
// 読み込みは、読めない変数・構造体型を黙って読み飛ばすので、エラーにならないだけでは足りない
func TestProperty_ProjectRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		svc := newPropertyService()
		defer stopAll(svc)
		// 型は、変数ストアに登録しながら作る（構造体型は、前に作った型をフィールドに使う）
		scratch := variable.NewVariableStore()
		world := variabletest.NewWorld(t, scratch)
		for _, name := range world.Structs {
			def, err := scratch.TypeResolver().ResolveStructDef(name)
			if err != nil {
				t.Fatal(err)
			}
			fields := make([]StructFieldDTO, len(def.Fields))
			for i, f := range def.Fields {
				fields[i] = StructFieldDTO{Name: f.Name, DataType: string(f.DataType)}
			}
			if _, err := svc.RegisterStructType(StructTypeDTO{Name: name, Fields: fields}); err != nil {
				t.Fatalf("構造体型 %s: %v", name, err)
			}
		}
		areas := svc.GetMemoryAreas("modbus-tcp")
		n := rapid.IntRange(0, 6).Draw(t, "vars")
		for i := range n {
			tv := world.Type(t, fmt.Sprintf("v%d", i), 0)
			v, err := svc.CreateVariable(fmt.Sprintf("V%d", i), string(tv.DT), tv.Value)
			if err != nil {
				t.Fatalf("%s: %v", tv.DT, err)
			}
			var mappings []ProtocolMappingDTO
			for range rapid.IntRange(0, 2).Draw(t, "mappings") {
				area := rapid.SampledFrom(areas).Draw(t, "area")
				order := variabletest.Order().Draw(t, "order")
				mappings = append(mappings, ProtocolMappingDTO{
					ProtocolType: "modbus-tcp", MemoryArea: area.ID, Address: rapid.IntRange(0, 100).Draw(t, "address"),
					Endianness: order.Endianness, ByteOrder: order.ByteOrder,
				})
			}
			if len(mappings) > 0 {
				if err := svc.UpdateVariableMappings(v.ID, mappings[:1]); err != nil {
					t.Fatalf("%s: %v", tv.DT, err)
				}
			}
		}
		for i := range rapid.IntRange(0, 3).Draw(t, "scripts") {
			code := rapid.SampledFrom([]string{"1", "vars.V0", "// コメント\nconsole.log(\"あ\")"}).Draw(t, "code")
			if _, err := svc.CreateScript(fmt.Sprintf("S%d", i), code, rapid.IntRange(10, 5000).Draw(t, "interval")); err != nil {
				t.Fatal(err)
			}
		}

		first, err := json.Marshal(svc.ExportProject())
		if err != nil {
			t.Fatalf("保存できない: %v", err)
		}
		var data ProjectDataDTO
		if err := json.Unmarshal(first, &data); err != nil {
			t.Fatal(err)
		}
		other := newPropertyService()
		defer stopAll(other)
		if err := other.ImportProject(&data); err != nil {
			t.Fatalf("読み込めない: %v", err)
		}
		if a, b := comparableProject(t, svc.ExportProject()), comparableProject(t, other.ExportProject()); a != b {
			t.Fatalf("保存して読み込むと変わる:\n前 %s\n後 %s", a, b)
		}
	})
}

// newPropertyService は、フェイクの modbus-tcp のサーバーを 1 つ持つ PLCService（rapid.T には Cleanup がないので、止めるのは呼ぶ側）
func newPropertyService() *PLCService {
	svc := NewPLCService()
	svc.RegisterFactory(protocoltest.NewFactory("modbus-tcp", "tcp", "Modbus TCP"))
	_ = svc.AddServer("modbus-tcp", "tcp")
	svc.ClearMonitoringItems()
	return svc
}

func stopAll(svc *PLCService) {
	for _, inst := range svc.GetServerInstances() {
		_ = svc.StopServer(inst.ProtocolType)
	}
}

// comparableProject は、比べられる形にしたプロジェクト（変数の ID は作り直されるので消す）
func comparableProject(t *rapid.T, data *ProjectDataDTO) string {
	for _, v := range data.Variables {
		v.ID = ""
	}
	for _, s := range data.Scripts {
		s.ID = ""
	}
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
