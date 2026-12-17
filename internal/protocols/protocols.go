// Package protocols は、アプリに組み込むプロトコルの一覧を持つ。
//
// プロトコルの実装は internal/protocols/<名前>/ に置き、ここで登録する。
// ホスト（internal/application、app.go）はプロトコル固有の値を持たず、
// protocol.ServerFactory などのインターフェースだけでプロトコルを扱う。
package protocols

import (
	"log"
	"os"
	"path/filepath"

	"karakuri/internal/appversion"
	"karakuri/internal/domain/protocol"
	"karakuri/internal/infrastructure/appconfig"
	"karakuri/internal/protocols/fins"
	"karakuri/internal/protocols/modbus"
	"karakuri/internal/protocols/opcua"
	"karakuri/internal/protocols/slmp"
)

// Factories は組み込みのプロトコルのファクトリーを返す。呼ぶたびに新しいものを作る
func Factories() []protocol.ServerFactory {
	return []protocol.ServerFactory{
		&modbus.TCPFactory{},
		&modbus.RTUFactory{},
		&modbus.ASCIIFactory{},
		&opcua.Factory{PKIDir: pkiDir("pki"), SoftwareVersion: appversion.Number()},
		&fins.Factory{},
		&fins.HostLinkFactory{},
		&slmp.Factory{},
		&slmp.MCSerialFactory{},
	}
}

// ClientFactories は組み込みのクライアント（外部の機器へつなぐ側）のファクトリーを返す。呼ぶたびに新しいものを作る
func ClientFactories() []protocol.ClientFactory {
	return []protocol.ClientFactory{
		&modbus.TCPClientFactory{},
		&modbus.RTUClientFactory{},
		&modbus.ASCIIClientFactory{},
		&opcua.ClientFactory{PKIDir: pkiDir("pki-client")},
		&fins.ClientFactory{},
		&fins.HostLinkClientFactory{},
		&slmp.ClientFactory{},
		&slmp.MCSerialClientFactory{},
	}
}

// pkiDir は、OPC UA の証明書のストアのフォルダ（設定フォルダの name）。
// 以前の置き場所（exe と同じフォルダの name）にあれば、初めて使うときに引き継ぐ。
// 設定フォルダを使えなければ空（OPC UA の実装の既定の、exe と同じフォルダになる）
func pkiDir(name string) string {
	legacy := ""
	if exe, err := os.Executable(); err == nil {
		legacy = filepath.Join(filepath.Dir(exe), name)
	}
	dir, err := appconfig.SubDir(name, legacy)
	if err != nil {
		log.Printf("[opcua] 証明書のストアを設定フォルダに置けません（%v）。exe と同じフォルダの %s を使います", err, name)
		return ""
	}
	return dir
}
