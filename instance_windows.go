//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"golang.org/x/sys/windows"
)

// acquireInstanceLock は、同じ設定フォルダを使う Karakuri が、ほかに起動していないかを確かめる。
// 起動していれば false（そのアプリが持つロックを奪わない）。
//
// 2 つのアプリが同じ設定フォルダのファイル（モニタリングの項目・HTTP API のポート・証明書）に書き合うと、
// 片方の変更が黙って消える（#154 PCP11）。設定フォルダが違えば（KARAKURI_CONFIG_DIR。画面のテスト用の開発サーバーなど）、いくつでも起動できる。
// ロックは名前付きミューテックスで、アプリが終わると（落ちても）OS が外す
func acquireInstanceLock(configDir string) bool {
	sum := sha256.Sum256([]byte(strings.ToLower(configDir)))
	name, err := windows.UTF16PtrFromString(`Local\Karakuri-` + hex.EncodeToString(sum[:16]))
	if err != nil {
		return true
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err == windows.ERROR_ALREADY_EXISTS {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		return false
	}
	// ほかのエラーでは、確かめられないだけなので起動する。ハンドルは、アプリが終わるまで閉じない
	return true
}

// showError はネイティブのメッセージボックスを出す（ウィンドウを作る前に使う）
func showError(title, message string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(message)
	_, _ = windows.MessageBox(0, m, t, windows.MB_OK|windows.MB_ICONWARNING)
}
