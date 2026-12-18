package opcua

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	gopcua "github.com/gopcua/opcua"
	gua "github.com/gopcua/opcua/ua"
)

// 暗号化したエンドポイントだけのサーバーにも、他社製のクライアントは None のチャネルでエンドポイントの一覧を読みに来る
// （OPC Foundation の .NET のクライアント・UaExpert・asyncua も、一覧を読んでから暗号化してつなぐ）。
// uastack v0.1.2 までは、None のエンドポイントがないと None のチャネルを断ったので、これらのクライアントはつなげなかった（#156）。
// v0.1.3 から、OPC Foundation のスタックと同じく、None のチャネルを探索（GetEndpoints・FindServers）だけに使わせる
func TestInterop_GopcuaDiscoveryOnSecureOnlyServer(t *testing.T) {
	cfg := testConfig(freePort(t))
	cfg.Endpoints = []SecurityEndpoint{{Policy: "Basic256Sha256", Mode: modeSignEn}}
	cfg.AllowAnonymous = false
	cfg.Users = []User{{Name: "operator", Password: "secret"}}
	startSecureServer(t, cfg)
	url := fmt.Sprintf("opc.tcp://127.0.0.1:%d", cfg.Port)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	eps, err := gopcua.GetEndpoints(ctx, url)
	if err != nil {
		t.Fatalf("None のチャネルで GetEndpoints: %v", err)
	}
	if len(eps) != 1 || eps[0].SecurityPolicyURI != gua.SecurityPolicyURIBasic256Sha256 || eps[0].SecurityMode != gua.MessageSecurityModeSignAndEncrypt {
		for _, e := range eps {
			t.Logf("endpoint: %s %s", e.SecurityPolicyURI, e.SecurityMode)
		}
		t.Fatalf("エンドポイントが違う（%d 個）", len(eps))
	}

	// None のチャネルでは、セッションを作れない（OPC Foundation のスタックと同じ BadSecurityPolicyRejected）
	c, err := gopcua.NewClient(url, gopcua.SecurityMode(gua.MessageSecurityModeNone), gopcua.AutoReconnect(false))
	if err != nil {
		t.Fatal(err)
	}
	err = c.Connect(ctx)
	if err == nil {
		_ = c.Close(ctx)
		t.Fatal("None のチャネルでセッションを作れた")
	}
	if !errors.Is(err, gua.StatusBadSecurityPolicyRejected) {
		t.Errorf("None のセッション: %v, want BadSecurityPolicyRejected", err)
	}
}
