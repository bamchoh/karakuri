package protocols_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"karakuri/internal/application"
)

// 他社製のクライアント（Python）から、Karakuri のサーバーにつなぐ（#156）。
// Go の他社製のライブラリ（interop_conventions_test.go）とは別の作者のもので、2 ワード以上の値と文字列の
// 読み方（プロトコルの慣習）を、ライブラリが自分で持っている。
//
// CI では流さない（Python とライブラリの入れ方・版で結果が変わるため）。手元で流すとき:
//
//	python -m venv %TEMP%\karakuri-py
//	%TEMP%\karakuri-py\Scripts\python -m pip install -r internal/protocols/testdata/python/requirements.txt
//	set KARAKURI_PYTHON=%TEMP%\karakuri-py\Scripts\python.exe
//	go test -count=1 -run TestPython ./internal/protocols
//
// KARAKURI_PYTHON がなければ、飛ばす

func pythonOrSkip(t *testing.T) string {
	t.Helper()
	py := os.Getenv("KARAKURI_PYTHON")
	if py == "" {
		t.Skip("KARAKURI_PYTHON（ライブラリを入れた Python）が指定されていない")
	}
	return py
}

// runPython は testdata/python のスクリプトを流し、標準出力の JSON を out に読む
func runPython(t *testing.T, py, script string, out interface{}, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, py, append([]string{"-I", filepath.Join("testdata", "python", script)}, args...)...)
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s: %v\n%s", script, err, stderr.String())
	}
	dec := json.NewDecoder(&stdout)
	dec.UseNumber()
	if err := dec.Decode(out); err != nil {
		t.Fatalf("%s の出力を読めない: %v\n%s", script, err, stdout.String())
	}
}

// pyValues は、スクリプトが読んだ値（どのスクリプトも同じ名前で出す）
type pyValues struct {
	Dint  json.Number `json:"dint"`
	Real  json.Number `json:"real"`
	Lint  json.Number `json:"lint"`
	Lreal json.Number `json:"lreal"`
	Str   string      `json:"str"`
}

func (p pyValues) check(t *testing.T, who string) {
	t.Helper()
	v := conventionValues
	if got := p.Dint.String(); got != fmt.Sprint(v.dint) {
		t.Errorf("%s: DINT = %s, want %d", who, got, v.dint)
	}
	if got, err := p.Real.Float64(); err != nil || float32(got) != v.real {
		t.Errorf("%s: REAL = %s, want %v", who, p.Real, v.real)
	}
	if got := p.Lint.String(); got != fmt.Sprint(v.lint) {
		t.Errorf("%s: LINT = %s, want %d", who, got, v.lint)
	}
	if got, err := p.Lreal.Float64(); err != nil || got != v.lreal {
		t.Errorf("%s: LREAL = %s, want %v", who, p.Lreal, v.lreal)
	}
	if p.Str != v.str {
		t.Errorf("%s: STRING = %q, want %q", who, p.Str, v.str)
	}
}

// pymodbus。2 ワード以上の値は上位ワードが先（pymodbus の既定）
func TestPython_Pymodbus(t *testing.T) {
	py := pythonOrSkip(t)
	svc := newService(t)
	port := addModbus(t, svc)
	createConventionVars(t, svc, modbusTCP, hr, 100)
	must(t, svc.StartServer(modbusTCP))

	var out struct {
		pyValues
		LastOK  bool        `json:"lastOk"`
		PastEnd json.Number `json:"pastEnd"`
	}
	runPython(t, py, "modbus_client.py", &out, "127.0.0.1", fmt.Sprint(port))
	out.check(t, "pymodbus")
	if !out.LastOK {
		t.Error("最後の保持レジスタ（65535）を読めない")
	}
	if out.PastEnd != "2" {
		t.Errorf("最後を超える読み取りの例外コード = %q, want 2（不正なデータアドレス）", out.PastEnd)
	}
	checkConventionVars(t, svc, int32(-5), float32(-0.75), int64(math.MaxInt64), -2.5e-3, "PLC-SIM!")
}

// fins（Joseph Ryan 作）。2 ワード以上の値は下位ワードが先、文字列はワードの上位バイトが先（オムロンの慣習）
func TestPython_Fins(t *testing.T) {
	py := pythonOrSkip(t)
	svc := newService(t)
	port := addFINS(t, svc)
	createConventionVars(t, svc, finsType, "DM", 100)
	must(t, svc.StartServer(finsType))

	var out struct {
		pyValues
		LastOK  string `json:"lastOk"`
		PastEnd string `json:"pastEnd"`
	}
	runPython(t, py, "fins_client.py", &out, "127.0.0.1", fmt.Sprint(port))
	out.check(t, "fins")
	if out.LastOK != "0000" {
		t.Errorf("D65535 の読み出しの終了コード = %s, want 0000", out.LastOK)
	}
	// 1104 は「範囲の終わりがエリアを超える」（1103 は「先頭のアドレスが範囲外」）
	if out.PastEnd != "1104" {
		t.Errorf("D65535 から 2 ワードの読み出しの終了コード = %s, want 1104（アドレスの範囲を超えている）", out.PastEnd)
	}
	checkConventionVars(t, svc, int32(-5), float32(-0.75), int64(math.MaxInt64), -2.5e-3, "PLC-SIM!")
}

// pymcprotocol（3E フレーム・バイナリ）。2 ワード以上の値は下位ワードが先、文字列はワードの下位バイトが先（MELSEC の慣習）
func TestPython_Pymcprotocol(t *testing.T) {
	py := pythonOrSkip(t)
	svc := newService(t)
	port := addSLMP(t, svc)
	createConventionVars(t, svc, slmpType, "D", 100)
	must(t, svc.StartServer(slmpType))

	var out struct {
		pyValues
		LastOK  *string `json:"lastOk"`
		PastEnd *string `json:"pastEnd"`
	}
	runPython(t, py, "mcprotocol_client.py", &out, "127.0.0.1", fmt.Sprint(port))
	out.check(t, "pymcprotocol")
	if out.LastOK != nil {
		t.Errorf("D16777215 の読み出し: %s", *out.LastOK)
	}
	if out.PastEnd == nil {
		t.Error("D16777215 から 2 点の読み出しが、異常終了にならない")
	} else {
		t.Logf("D16777215 から 2 点: %s", *out.PastEnd)
	}
	checkConventionVars(t, svc, int32(-5), float32(-0.75), int64(math.MaxInt64), -2.5e-3, "PLC-SIM!")
}

// asyncua。暗号化したエンドポイント（ポリシーごと）とユーザー名でつなぎ、公開変数を読み書きする。
// 匿名と、違うパスワードでは、つなげない
func TestPython_Asyncua(t *testing.T) {
	py := pythonOrSkip(t)
	svc := newService(t)
	must(t, svc.AddServer(opcUA, ""))
	port := freePort(t)
	policies := []string{"Basic256Sha256", "Aes128_Sha256_RsaOaep", "Aes256_Sha256_RsaPss"}
	var endpoints []interface{}
	for _, p := range policies {
		endpoints = append(endpoints, map[string]interface{}{"policy": p, "mode": "SignAndEncrypt"})
	}
	cfg := svc.GetServerConfig(opcUA)
	cfg.Settings["host"] = "127.0.0.1"
	cfg.Settings["port"] = port
	cfg.Settings["securityEndpoints"] = endpoints
	cfg.Settings["allowAnonymous"] = "no"
	cfg.Settings["users"] = []interface{}{map[string]interface{}{"userName": "operator", "password": "s3cret"}}
	must(t, svc.UpdateServerConfig(cfg))

	v := conventionValues
	for _, c := range []struct {
		name, dataType string
		value          interface{}
	}{{"D", "DINT", v.dint}, {"R", "REAL", v.real}, {"L", "LINT", v.lint}, {"F", "LREAL", v.lreal}, {"S", "STRING[8]", v.str}} {
		created, err := svc.CreateVariable(c.name, c.dataType, c.value)
		must(t, err)
		must(t, svc.UpdateVariableNodePublishing(created.ID, opcUA, &application.NodePublishingDTO{ProtocolType: opcUA, Enabled: true, AccessMode: "readwrite"}))
	}
	must(t, svc.StartServer(opcUA))

	var out map[string]struct {
		Values        pyValues `json:"values"`
		Anonymous     *string  `json:"anonymous"`
		WrongPassword *string  `json:"wrongPassword"`
	}
	url := fmt.Sprintf("opc.tcp://127.0.0.1:%d", port)
	joined := policies[0]
	for _, p := range policies[1:] {
		joined += "," + p
	}
	runPython(t, py, "opcua_client.py", &out, url, "operator", "s3cret", joined)
	for _, p := range policies {
		r, ok := out[p]
		if !ok {
			t.Errorf("%s の結果がない", p)
			continue
		}
		r.Values.check(t, "asyncua "+p)
		if r.Anonymous == nil {
			t.Errorf("%s: 匿名でつなげた", p)
		}
		if r.WrongPassword == nil {
			t.Errorf("%s: 違うパスワードでつなげた", p)
		}
	}
	checkConventionVars(t, svc, int32(-5), float32(-0.75), int64(math.MaxInt64), -2.5e-3, "PLC-SIM!")
}
