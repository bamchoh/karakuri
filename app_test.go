package main

import (
	"context"
	"net"
	"os"
	"testing"

	"karakuri/internal/protocols"
)

// main パッケージのテストは、設定フォルダを一時フォルダにする（HTTP API のポートを設定ファイルに書くため）
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "karakuri-main-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("KARAKURI_CONFIG_DIR", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// 以下は app.go のテスト（以前は 1 つもなかった。#154 MD17）

// NewApp は、組み込みのプロトコル（サーバーとクライアント）をすべて、登録した順に登録する
func TestNewApp_RegistersBuiltInProtocols(t *testing.T) {
	a := NewApp()
	t.Cleanup(a.plcService.Shutdown)
	got := a.GetAvailableProtocols()
	want := protocols.Factories()
	if len(got) != len(want) {
		t.Fatalf("サーバーのプロトコル %d 個, want %d", len(got), len(want))
	}
	for i, f := range want {
		if got[i].Type != string(f.ProtocolType()) {
			t.Errorf("%d 番目 = %s, want %s", i, got[i].Type, f.ProtocolType())
		}
	}
	if n, want := len(a.GetClientProtocols()), len(protocols.ClientFactories()); n != want {
		t.Errorf("クライアントのプロトコル %d 個, want %d", n, want)
	}
}

// HTTP API のポートは、設定ファイルから読む。ないとき・読めないとき・範囲外のときは既定のポート
func TestLoadHTTPAPIPort(t *testing.T) {
	path, err := httpAPIConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(path) })

	os.Remove(path)
	if got := loadHTTPAPIPort(); got != defaultHTTPAPIPort {
		t.Errorf("ファイルがないとき = %d", got)
	}
	if err := saveHTTPAPIPort(9100); err != nil {
		t.Fatal(err)
	}
	if got := loadHTTPAPIPort(); got != 9100 {
		t.Errorf("保存したあと = %d", got)
	}
	for _, content := range []string{`{`, `{"port":0}`, `{"port":80}`, `{"port":70000}`, `{"port":-1}`} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := loadHTTPAPIPort(); got != defaultHTTPAPIPort {
			t.Errorf("%s のとき = %d, want %d（範囲外のポートでは待ち受けられない）", content, got, defaultHTTPAPIPort)
		}
	}
}

// ポートを変えると、新しいポートで待ち受けて、設定ファイルに保存する。
// 範囲外・使えないポートは断り、いまのポートと設定ファイルを変えない
func TestSetHTTPAPIPort(t *testing.T) {
	path, _ := httpAPIConfigPath()
	os.Remove(path)
	t.Cleanup(func() { os.Remove(path) })

	a := NewApp()
	t.Cleanup(func() {
		a.httpAPI.Shutdown(t.Context()) //nolint:errcheck
		a.plcService.Shutdown()
	})

	free := func() int {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		return ln.Addr().(*net.TCPAddr).Port
	}

	for _, p := range []int{0, 80, 1023, 65536} {
		if err := a.SetHTTPAPIPort(p); err == nil {
			t.Errorf("%d を断らない", p)
		}
	}

	port := free()
	if err := a.SetHTTPAPIPort(port); err != nil {
		t.Fatal(err)
	}
	st := a.GetHTTPAPIStatus()
	if st.Port != port || !st.Running || st.Error != "" || a.GetHTTPAPIPort() != port {
		t.Fatalf("変えたあと = %+v", st)
	}
	if got := loadHTTPAPIPort(); got != port {
		t.Errorf("設定ファイル = %d, want %d", got, port)
	}

	// ほかが使っているポートには変えられない。いまのまま
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	if err := a.SetHTTPAPIPort(busy.Addr().(*net.TCPAddr).Port); err == nil {
		t.Fatal("使われているポートに変えられた")
	}
	if st := a.GetHTTPAPIStatus(); st.Port != port || !st.Running {
		t.Errorf("断ったあと = %+v", st)
	}
	if got := loadHTTPAPIPort(); got != port {
		t.Errorf("断ったあとの設定ファイル = %d, want %d", got, port)
	}
}

// 保存していない変更: 覚えたあとに、プロジェクトの中身（変数・サーバー）が変われば変更あり。変数の値だけでは変わらない
func TestProjectModified(t *testing.T) {
	a := NewApp()
	t.Cleanup(a.plcService.Shutdown)
	a.markProjectSaved()
	if a.projectModified() {
		t.Fatal("覚えた直後に変更あり")
	}
	v, err := a.plcService.CreateVariable("N", "INT", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !a.projectModified() {
		t.Error("変数を足しても変更なし")
	}
	a.markProjectSaved()
	if err := a.plcService.UpdateVariableValue(v.ID, 5); err != nil {
		t.Fatal(err)
	}
	if a.projectModified() {
		t.Error("値を変えただけで変更あり")
	}
	if err := a.AddServer(string(protocols.Factories()[0].ProtocolType()), ""); err != nil {
		t.Fatal(err)
	}
	if !a.projectModified() {
		t.Error("サーバーを足しても変更なし")
	}
	// 変更がなければ、確かめずに続ける（ダイアログを出さない）
	a.markProjectSaved()
	if !a.confirmDiscard("t", "m") || a.beforeClose(context.Background()) {
		t.Error("変更がないのに止める")
	}
}
