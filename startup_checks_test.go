package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// KARAKURI_WEBVIEW2_PATH のフォルダにランタイムがなければ、インストール済みのランタイムを使い、理由を返す（#154 PCP9）
func TestWebview2Runtime(t *testing.T) {
	if dir, warn := webview2Runtime(""); dir != "" || warn != "" {
		t.Errorf("未設定: %q, %q", dir, warn)
	}
	missing := filepath.Join(t.TempDir(), "none")
	if dir, warn := webview2Runtime(missing); dir != "" || !strings.Contains(warn, missing) {
		t.Errorf("ないフォルダ: %q, %q", dir, warn)
	}
	ok := t.TempDir()
	if err := os.WriteFile(filepath.Join(ok, "msedgewebview2.exe"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if dir, warn := webview2Runtime(ok); dir != ok || warn != "" {
		t.Errorf("ランタイムのあるフォルダ: %q, %q", dir, warn)
	}
}

// 同じ設定フォルダのロックは 1 つだけ取れる。設定フォルダが違えば取れる（#154 PCP11）
func TestAcquireInstanceLock(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows だけ")
	}
	a, b := t.TempDir(), t.TempDir()
	if !acquireInstanceLock(a) {
		t.Fatal("1 つ目が取れない")
	}
	if acquireInstanceLock(a) {
		t.Error("同じ設定フォルダで 2 つ目が取れた")
	}
	if acquireInstanceLock(strings.ToUpper(a)) {
		t.Error("大文字・小文字だけ違うパスで 2 つ目が取れた")
	}
	if !acquireInstanceLock(b) {
		t.Error("別の設定フォルダで取れない")
	}
}
