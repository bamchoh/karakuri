package protocols_test

import (
	"encoding/binary"
	"math"
	"strconv"
	"testing"

	"github.com/future-architect/go-mcprotocol/mcp"
	"github.com/simonvetter/modbus"

	"karakuri/internal/application"
)

// プロトコルの慣習（#156）: 2 ワード以上の値のワードの並びと、文字列の 1 ワードの中のバイトの並びを、
// 他社製のクライアントが、そのプロトコルでふつうに使う読み方で読む。
// TestMappingOrder_ProtocolDefaults は、Karakuri が自分で決めたワードの並びと比べるだけなので、
// 決めた慣習そのものが違っていても気づかない。ここでは、他社製のライブラリの読み方と突き合わせる。
//
// どの変数も、並びを指定せずにマッピングする（そのプロトコルの既定の並びになる）

// conventionVars は、どのプロトコルでも同じ並びで置く変数（アドレスは先頭からのワードのずれ）
type conventionVars struct {
	dint  int32   // +0（2 ワード）
	real  float32 // +2（2 ワード）
	lint  int64   // +4（4 ワード）
	lreal float64 // +8（4 ワード）
	str   string  // +12（STRING[8]、4 ワード）
}

var conventionValues = conventionVars{dint: -123456789, real: 3.5, lint: -1234567890123456789, lreal: 1.25e10, str: "KARAKURI"}

// createConventionVars は、変数を作って protocolType の area の base から並べてマッピングする
func createConventionVars(t *testing.T, svc *application.PLCService, protocolType, area string, base int) {
	t.Helper()
	v := conventionValues
	for _, c := range []struct {
		name, dataType string
		value          interface{}
		offset         int
	}{
		{"D", "DINT", v.dint, 0},
		{"R", "REAL", v.real, 2},
		{"L", "LINT", v.lint, 4},
		{"F", "LREAL", v.lreal, 8},
		{"S", "STRING[8]", v.str, 12},
	} {
		created, err := svc.CreateVariable(c.name, c.dataType, c.value)
		must(t, err)
		must(t, svc.UpdateVariableMappings(created.ID, []application.ProtocolMappingDTO{{ProtocolType: protocolType, MemoryArea: area, Address: base + c.offset}}))
	}
}

// Modbus には決まった慣習がないが、多くの機器と HMI は「上位ワードが先・ワードの中は上位バイトが先」（ビッグエンディアン）で、
// simonvetter/modbus もこれを既定にしている（SetEncoding を呼ばないときの BIG_ENDIAN・HIGH_WORD_FIRST）
func TestConventions_ModbusWithSimonvetter(t *testing.T) {
	svc := newService(t)
	port := addModbus(t, svc)
	createConventionVars(t, svc, modbusTCP, hr, 100)
	must(t, svc.StartServer(modbusTCP))
	c := modbusClient(t, port)
	v := conventionValues

	if got, err := c.ReadUint32(100, modbus.HOLDING_REGISTER); err != nil || int32(got) != v.dint {
		t.Errorf("DINT = %d, %v, want %d", int32(got), err, v.dint)
	}
	if got, err := c.ReadFloat32(102, modbus.HOLDING_REGISTER); err != nil || got != v.real {
		t.Errorf("REAL = %v, %v, want %v", got, err, v.real)
	}
	if got, err := c.ReadUint64(104, modbus.HOLDING_REGISTER); err != nil || int64(got) != v.lint {
		t.Errorf("LINT = %d, %v, want %d", int64(got), err, v.lint)
	}
	if got, err := c.ReadFloat64(108, modbus.HOLDING_REGISTER); err != nil || got != v.lreal {
		t.Errorf("LREAL = %v, %v, want %v", got, err, v.lreal)
	}
	if got, err := c.ReadBytes(112, 8, modbus.HOLDING_REGISTER); err != nil || string(got) != v.str {
		t.Errorf("STRING = %q, %v, want %q", got, err, v.str)
	}

	// 逆の向き: 他社製のクライアントが書いた値が、変数に同じ値で入る
	must(t, c.WriteUint32(100, uint32(0xFFFFFFFB))) // -5
	must(t, c.WriteFloat32(102, -0.75))
	must(t, c.WriteUint64(104, uint64(math.MaxInt64)))
	must(t, c.WriteFloat64(108, -2.5e-3))
	must(t, c.WriteBytes(112, []byte("PLC-SIM!")))
	checkConventionVars(t, svc, int32(-5), float32(-0.75), int64(math.MaxInt64), -2.5e-3, "PLC-SIM!")

	// 境界: エリアの最後のアドレス（65535）まで読み書きできる。
	// 最後を超える要求は、simonvetter が送る前に断るので、ここでは確かめられない（例外 02 を返すことは、
	// tcp_transport_test.go の TestTCP_InvalidRequestsGetExceptions がフレームを直接送って確かめる）
	if _, err := c.ReadRegisters(65535, 1, modbus.HOLDING_REGISTER); err != nil {
		t.Errorf("最後の保持レジスタ: %v", err)
	}
	if err := c.WriteRegister(65535, 7); err != nil {
		t.Errorf("最後の保持レジスタへの書き込み: %v", err)
	}
	if _, err := c.ReadCoils(65535, 1); err != nil {
		t.Errorf("最後のコイル: %v", err)
	}
	// 1 回で読める上限（保持レジスタは 125 個、コイルは 2000 個）
	if got, err := c.ReadRegisters(0, 125, modbus.HOLDING_REGISTER); err != nil || len(got) != 125 {
		t.Errorf("125 個の読み取り: %d 個, %v", len(got), err)
	}
	if got, err := c.ReadCoils(0, 2000); err != nil || len(got) != 2000 {
		t.Errorf("2000 個のコイルの読み取り: %d 個, %v", len(got), err)
	}
}

// MELSEC（SLMP・MC プロトコル）は、メモリをリトルエンディアンのバイトの並びとして扱う:
// 2 ワード以上の値は下位ワードが先、文字列は 1 ワードの下位バイトが先（GX Works で D100 に "AB" を入れると 0x4241）。
// そのため、ワード単位の一括読み出しの応答のデータは、そのまま値と文字列のリトルエンディアンの並びになる
func TestConventions_SLMPWithGoMCProtocol(t *testing.T) {
	svc := newService(t)
	port := addSLMP(t, svc)
	createConventionVars(t, svc, slmpType, "D", 100)
	must(t, svc.StartServer(slmpType))
	c, err := mcp.New3EClient("127.0.0.1", port, mcp.NewLocalStation())
	must(t, err)
	v := conventionValues

	raw, err := c.Read("D", 100, 16)
	must(t, err)
	r, err := mcp.NewParser().Do(raw)
	must(t, err)
	if r.EndCode != "0000" || len(r.Payload) != 32 {
		t.Fatalf("Read(D100, 16): 終了コード %s、データ % X", r.EndCode, r.Payload)
	}
	p := r.Payload
	if got := int32(binary.LittleEndian.Uint32(p[0:])); got != v.dint {
		t.Errorf("DINT = %d, want %d（% X）", got, v.dint, p[0:4])
	}
	if got := math.Float32frombits(binary.LittleEndian.Uint32(p[4:])); got != v.real {
		t.Errorf("REAL = %v, want %v（% X）", got, v.real, p[4:8])
	}
	if got := int64(binary.LittleEndian.Uint64(p[8:])); got != v.lint {
		t.Errorf("LINT = %d, want %d（% X）", got, v.lint, p[8:16])
	}
	if got := math.Float64frombits(binary.LittleEndian.Uint64(p[16:])); got != v.lreal {
		t.Errorf("LREAL = %v, want %v（% X）", got, v.lreal, p[16:24])
	}
	if got := string(p[24:32]); got != v.str {
		t.Errorf("STRING = %q, want %q", got, v.str)
	}

	// 逆の向き: 同じ並びで書いたものが、変数に同じ値で入る
	data := make([]byte, 32)
	binary.LittleEndian.PutUint32(data[0:], uint32(0xFFFFFFFB))
	binary.LittleEndian.PutUint32(data[4:], math.Float32bits(-0.75))
	binary.LittleEndian.PutUint64(data[8:], uint64(math.MaxInt64))
	binary.LittleEndian.PutUint64(data[16:], math.Float64bits(-2.5e-3))
	copy(data[24:], "PLC-SIM!")
	raw, err = c.Write("D", 100, 16, data)
	must(t, err)
	if r, err := mcp.NewParser().Do(raw); err != nil || r.EndCode != "0000" {
		t.Fatalf("Write(D100, 16): %v, %+v", err, r)
	}
	checkConventionVars(t, svc, int32(-5), float32(-0.75), int64(math.MaxInt64), -2.5e-3, "PLC-SIM!")
}

func checkConventionVars(t *testing.T, svc *application.PLCService, dint int32, real float32, lint int64, lreal float64, str string) {
	t.Helper()
	// LINT は、桁を落とさないよう文字列で返る（stringify64）
	for name, want := range map[string]interface{}{"D": dint, "R": real, "L": strconv.FormatInt(lint, 10), "F": lreal, "S": str} {
		if got := findVar(t, svc, name); got != want {
			t.Errorf("他社製のクライアントが書いたあとの %s = %#v, want %#v", name, got, want)
		}
	}
}
