package protocols_test

import (
	"testing"

	"karakuri/internal/application"
)

// 組み込みのプロトコルの、マッピングの並びの既定（#154 PCP1・PCP2）。
// 並びを省いてマッピングすると、そのプロトコルの PLC の慣習どおりにレジスタに置く:
//   - FINS（オムロン）: 下位ワードが先、文字は上位バイトが先
//   - SLMP・MC プロトコル（三菱）: 下位ワードが先、文字は下位バイトが先
//   - Modbus: 上位ワードが先、文字は上位バイトが先（これまでと同じ）
//
// 以前は、どのプロトコルでも上位ワードが先・上位バイトが先で、オムロン・三菱の慣習どおりの HMI をつなぐと、DINT・REAL・文字列が化けた
func TestMappingOrder_ProtocolDefaults(t *testing.T) {
	cases := []struct {
		protocolType, area string
		dint               []int // DINT 0x00010002 のワード
		str                []int // STRING[2] "AB" のワード
	}{
		{"fins", "DM", []int{0x0002, 0x0001}, []int{0x4142}},
		{"fins-hostlink", "DM", []int{0x0002, 0x0001}, []int{0x4142}},
		{"slmp", "D", []int{0x0002, 0x0001}, []int{0x4241}},
		{"mc-serial", "D", []int{0x0002, 0x0001}, []int{0x4241}},
		{"modbus-tcp", "holdingRegisters", []int{0x0001, 0x0002}, []int{0x4142}},
	}
	for _, c := range cases {
		t.Run(c.protocolType, func(t *testing.T) {
			svc := newService(t)
			must(t, svc.AddServer(c.protocolType, ""))
			d, err := svc.CreateVariable("D", "DINT", 0x00010002)
			must(t, err)
			s, err := svc.CreateVariable("S", "STRING[2]", "AB")
			must(t, err)
			must(t, svc.UpdateVariableMappings(d.ID, []application.ProtocolMappingDTO{{ProtocolType: c.protocolType, MemoryArea: c.area, Address: 100}}))
			must(t, svc.UpdateVariableMappings(s.ID, []application.ProtocolMappingDTO{{ProtocolType: c.protocolType, MemoryArea: c.area, Address: 200}}))

			got, err := svc.ReadWords(c.protocolType, c.area, 100, 2)
			must(t, err)
			if !equalInts(got, c.dint) {
				t.Errorf("DINT のワード = %#04x, want %#04x", got, c.dint)
			}
			got, err = svc.ReadWords(c.protocolType, c.area, 200, 1)
			must(t, err)
			if !equalInts(got, c.str) {
				t.Errorf("STRING のワード = %#04x, want %#04x", got, c.str)
			}

			// レジスタに書くと、同じ並びで読んで変数に反映する
			must(t, svc.WriteWords(c.protocolType, c.area, 100, swapIf(c.dint, 0x0003, 0x0004)))
			v := findVar(t, svc, "D")
			if v != int32(0x00040003) {
				t.Errorf("レジスタに書いたあとの D = %#x, want 0x40003", v)
			}
		})
	}
}

// swapIf は、want の並びに合わせて、DINT（上位 hi・下位 lo）のワードを作る
func swapIf(order []int, lo, hi uint16) []uint16 {
	if order[0] == 0x0002 { // 下位ワードが先
		return []uint16{lo, hi}
	}
	return []uint16{hi, lo}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func findVar(t *testing.T, svc *application.PLCService, name string) interface{} {
	t.Helper()
	for _, v := range svc.GetVariables() {
		if v.Name == name {
			return v.Value
		}
	}
	t.Fatalf("変数 %s がない", name)
	return nil
}
