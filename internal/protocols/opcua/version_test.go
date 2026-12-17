package opcua

import (
	"context"
	"testing"

	"github.com/bamchoh/uastack/ua"
	"github.com/bamchoh/uastack/ua/id"
)

// BuildInfo.SoftwareVersion は、ファクトリーに入れたアプリのバージョン（以前は 1.0.0 のままだった。#154 PCP12）
func TestServer_SoftwareVersionFromFactory(t *testing.T) {
	f := &Factory{PKIDir: t.TempDir(), SoftwareVersion: "9.8.7"}
	ps, err := f.CreateServer(testConfig(freePort(t)), nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := ps.(*Server)
	if err := srv.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = srv.Stop() })
	c := dialTestClient(t, srv)
	dv, err := c.ReadValue(context.Background(), ua.NewNumericNodeId(0, id.Server_ServerStatus_BuildInfo_SoftwareVersion))
	if err != nil {
		t.Fatal(err)
	}
	if got := dv.Value.Value(); got != "9.8.7" {
		t.Errorf("SoftwareVersion = %#v, want 9.8.7", got)
	}
}
