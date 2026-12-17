package protocols

import (
	"path/filepath"
	"testing"

	"karakuri/internal/infrastructure/appconfig"
	"karakuri/internal/protocols/opcua"
)

// OPC UA の証明書のストアは、設定フォルダ（KARAKURI_CONFIG_DIR に従う）の pki・pki-client
// （以前は exe と同じフォルダで、版を上げると信頼の一覧を引き継がなかった。#154 PCP10）
func TestOPCUA_PKIDirIsInConfigDir(t *testing.T) {
	base, err := appconfig.Dir()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range Factories() {
		if of, ok := f.(*opcua.Factory); ok && of.PKIDir != filepath.Join(base, "pki") {
			t.Errorf("サーバーの PKIDir = %q, want %q", of.PKIDir, filepath.Join(base, "pki"))
		}
	}
	for _, f := range ClientFactories() {
		if of, ok := f.(*opcua.ClientFactory); ok && of.PKIDir != filepath.Join(base, "pki-client") {
			t.Errorf("クライアントの PKIDir = %q, want %q", of.PKIDir, filepath.Join(base, "pki-client"))
		}
	}
}
