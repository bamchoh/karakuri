package application

import (
	"fmt"
	"sync/atomic"
	"testing"

	"karakuri/internal/domain/protocol"
	"karakuri/internal/domain/protocol/protocoltest"
)

// publishingFactory は、公開の知らせ（OnNodePublishingUpdated）を数えるサーバーを作る、ノード公開型のフェイク
type publishingFactory struct {
	*protocoltest.Factory
	updates atomic.Int64
}

type publishingServer struct {
	protocol.ProtocolServer
	f *publishingFactory
}

func (s *publishingServer) OnNodePublishingUpdated() { s.f.updates.Add(1) }

func (f *publishingFactory) CreateServer(c protocol.ProtocolConfig, d protocol.DataStore) (protocol.ProtocolServer, error) {
	inner, err := f.Factory.CreateServer(c, d)
	return &publishingServer{ProtocolServer: inner, f: f}, err
}

func (f *publishingFactory) GetProtocolCapabilities() protocol.ProtocolCapabilities {
	return protocol.ProtocolCapabilities{SupportsNodePublishing: true}
}

// 公開設定をまとめて保存すると、サーバーへの知らせは 1 回（1 つずつ知らせると、サーバーがそのたびに全部を計画し直す。#154 PCP6）
func TestUpdateVariableNodePublishings_NotifiesOnce(t *testing.T) {
	svc := newTestService(t)
	f := &publishingFactory{Factory: protocoltest.NewFactory("ua", "ua", "UA")}
	svc.RegisterFactory(f)
	if err := svc.AddServer("ua", ""); err != nil {
		t.Fatal(err)
	}
	var updates []NodePublishingUpdateDTO
	for i := range 100 {
		v, err := svc.CreateVariable(fmt.Sprintf("V%d", i), "INT", 0)
		if err != nil {
			t.Fatal(err)
		}
		updates = append(updates, NodePublishingUpdateDTO{VariableID: v.ID, Enabled: true, AccessMode: "read"})
	}
	if err := svc.UpdateVariableNodePublishings("ua", updates); err != nil {
		t.Fatal(err)
	}
	if got := f.updates.Load(); got != 1 {
		t.Errorf("知らせ %d 回, want 1", got)
	}
	for _, v := range svc.GetVariables() {
		if len(v.NodePublishings) != 1 || !v.NodePublishings[0].Enabled || v.NodePublishings[0].AccessMode != "read" {
			t.Fatalf("%s: %+v", v.Name, v.NodePublishings)
		}
	}

	// ない変数があれば、何も保存しない
	updates[0].AccessMode = "write"
	if err := svc.UpdateVariableNodePublishings("ua", append(updates[:1:1], NodePublishingUpdateDTO{VariableID: "nope", Enabled: true})); err == nil {
		t.Error("ない変数を断らない")
	}
	if v := svc.GetVariables()[0]; v.NodePublishings[0].AccessMode != "read" {
		t.Errorf("断ったのに保存した: %+v", v.NodePublishings)
	}
}

// 知らないアクセスモード・ノードを公開しないプロトコルは、まとめての保存でも断り、何も保存しない（#154 MD17）
func TestUpdateVariableNodePublishings_RejectsBadInput(t *testing.T) {
	svc := newTestService(t)
	f := &publishingFactory{Factory: protocoltest.NewFactory("ua", "ua", "UA")}
	svc.RegisterFactory(f)
	if err := svc.AddServer("ua", ""); err != nil {
		t.Fatal(err)
	}
	a, _ := svc.CreateVariable("A", "INT", 0)
	b, _ := svc.CreateVariable("B", "INT", 0)

	bad := []NodePublishingUpdateDTO{
		{VariableID: a.ID, Enabled: true, AccessMode: "read"},
		{VariableID: b.ID, Enabled: true, AccessMode: "all"},
	}
	if err := svc.UpdateVariableNodePublishings("ua", bad); err == nil {
		t.Error("知らないアクセスモードを断らない")
	}
	ok := []NodePublishingUpdateDTO{{VariableID: a.ID, Enabled: true}}
	if err := svc.UpdateVariableNodePublishings("modbus-tcp", ok); err == nil {
		t.Error("ノードを公開しないプロトコルを断らない")
	}
	for _, v := range svc.GetVariables() {
		for _, p := range v.NodePublishings {
			if p.Enabled {
				t.Errorf("%s: 保存された %+v", v.Name, v.NodePublishings)
			}
		}
	}
	if got := f.updates.Load(); got != 0 {
		t.Errorf("知らせ %d 回", got)
	}

	// アクセスモードを省くと readwrite
	if err := svc.UpdateVariableNodePublishings("ua", ok); err != nil {
		t.Fatal(err)
	}
	for _, v := range svc.GetVariables() {
		if v.ID == a.ID && (len(v.NodePublishings) != 1 || !v.NodePublishings[0].Enabled || v.NodePublishings[0].AccessMode != "readwrite") {
			t.Errorf("= %+v", v.NodePublishings)
		}
	}
}
