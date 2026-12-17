package protocols_test

import (
	"fmt"
	"testing"

	"karakuri/internal/application"
)

// 大きいもののベンチマーク（ふだんの go test では流れない。流し方は bench_test.go と同じ）

// 大きい構造体の配列（6 ワードの構造体 10000 個 = 60000 ワード）を、Modbus TCP の保持レジスタにマッピングした変数で、
// 要素 1 つ・レジスタ 1 ワードを書く時間（#154 PCP7）
func benchLargeStructArray(b *testing.B) (*application.PLCService, string) {
	b.Helper()
	svc := newService(b)
	addModbus(b, svc)
	_, err := svc.RegisterStructType(application.StructTypeDTO{Name: "Rec", Fields: []application.StructFieldDTO{
		{Name: "a", DataType: "INT"}, {Name: "b", DataType: "DINT"}, {Name: "c", DataType: "REAL"}, {Name: "d", DataType: "UINT"},
	}})
	must(b, err)
	v, err := svc.CreateVariable("Big", "ARRAY[0..9999] OF Rec", nil)
	must(b, err)
	must(b, svc.UpdateVariableMappings(v.ID, []application.ProtocolMappingDTO{
		{ProtocolType: modbusTCP, MemoryArea: hr, Address: 0, Endianness: "big"},
	}))
	return svc, v.ID
}

func BenchmarkLargeStructArray_WriteElementField(b *testing.B) {
	svc, id := benchLargeStructArray(b)
	b.ResetTimer()
	for i := range b.N {
		must(b, svc.UpdateVariableFieldValue(id, "[5000].a", i%1000))
	}
}

func BenchmarkLargeStructArray_WriteRegister(b *testing.B) {
	svc, _ := benchLargeStructArray(b)
	b.ResetTimer()
	for i := range b.N {
		must(b, svc.WriteWord(modbusTCP, hr, 30000, i%1000))
	}
}

// OPC UA の起動中に、変数 n 個の公開を 1 つずつ保存する（一括マッピング編集の保存と同じ。#154 PCP6）
func BenchmarkOPCUA_PublishOneByOne(b *testing.B) {
	for _, n := range []int{500, 1500} {
		b.Run(fmt.Sprintf("vars=%d", n), func(b *testing.B) {
			svc := newService(b)
			must(b, svc.AddServer(opcUA, ""))
			cfg := svc.GetServerConfig(opcUA)
			cfg.Settings["host"] = "127.0.0.1"
			cfg.Settings["port"] = freePort(b)
			must(b, svc.UpdateServerConfig(cfg))
			ids := make([]string, n)
			for i := range n {
				v, err := svc.CreateVariable(fmt.Sprintf("V%04d", i), "INT", 0)
				must(b, err)
				ids[i] = v.ID
			}
			must(b, svc.StartServer(opcUA))
			b.ResetTimer()
			for k := range b.N {
				for _, id := range ids {
					must(b, svc.UpdateVariableNodePublishing(id, opcUA, &application.NodePublishingDTO{ProtocolType: opcUA, Enabled: k%2 == 0, AccessMode: "readwrite"}))
				}
			}
			b.ReportMetric(float64(b.Elapsed().Microseconds())/float64(b.N*n), "µs/var")
		})
	}
}

// 同じことを、まとめて 1 回で保存する（UpdateVariableNodePublishings）
func BenchmarkOPCUA_PublishBatch(b *testing.B) {
	const n = 3000
	svc := newService(b)
	must(b, svc.AddServer(opcUA, ""))
	cfg := svc.GetServerConfig(opcUA)
	cfg.Settings["host"] = "127.0.0.1"
	cfg.Settings["port"] = freePort(b)
	must(b, svc.UpdateServerConfig(cfg))
	updates := make([]application.NodePublishingUpdateDTO, n)
	for i := range n {
		v, err := svc.CreateVariable(fmt.Sprintf("V%04d", i), "INT", 0)
		must(b, err)
		updates[i] = application.NodePublishingUpdateDTO{VariableID: v.ID, AccessMode: "readwrite"}
	}
	must(b, svc.StartServer(opcUA))
	b.ResetTimer()
	for k := range b.N {
		for i := range updates {
			updates[i].Enabled = k%2 == 0
		}
		must(b, svc.UpdateVariableNodePublishings(opcUA, updates))
	}
}
