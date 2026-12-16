package opcua

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/gopcua/opcua/id"
	gserver "github.com/gopcua/opcua/server"
	gua "github.com/gopcua/opcua/ua"

	"karakuri/internal/domain/protocol"
)

// Karakuri の OPC UA クライアントを、他社製のサーバー（gopcua/opcua の server）につなぐ（#154 MD9）。
// Karakuri のサーバーとクライアントは同じライブラリ（uastack）を使うので、同じ読み違えをしていても、
// 自分同士の試験では見つからない
func TestInterop_ClientAgainstGopcuaServer(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	srv := gserver.New(
		gserver.EnableSecurity("None", gua.MessageSecurityModeNone),
		gserver.EnableAuthMode(gua.UserTokenTypeAnonymous),
		gserver.EndPoint("127.0.0.1", port),
	)
	ns := gserver.NewNodeNameSpace(srv, "urn:interop")
	root, _ := srv.Namespace(0)
	root.Objects().AddRef(ns.Objects(), id.HasComponent, true)
	speed := ns.AddNewVariableStringNode("Speed", int16(-5))
	ns.Objects().AddRef(speed, id.HasComponent, true)
	label := ns.AddNewVariableStringNode("Label", "こんにちは")
	ns.Objects().AddRef(label, id.HasComponent, true)
	if err := srv.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	c := newTestClient(t, map[string]interface{}{"endpointUrl": fmt.Sprintf("opc.tcp://127.0.0.1:%d", port), "timeoutMs": 3000})
	speedID := fmt.Sprintf("ns=%d;s=Speed", ns.ID())
	labelID := fmt.Sprintf("ns=%d;s=Label", ns.ID())
	send := func(cmd string, params map[string]interface{}) protocol.CommandResult {
		t.Helper()
		return c.Send(context.Background(), buildRequest(t, cmd, params))
	}

	// Read: 型と値を、相手の応答から正しく読む（複数のノードも 1 回で）
	r := send(cmdRead, map[string]interface{}{"nodeId": speedID + "\n" + labelID, "attribute": "Value"})
	if r.Status != protocol.CommandOK {
		t.Fatalf("Read: status = %s, error = %s", r.Status, r.Error)
	}
	text := fmt.Sprint(r.Values)
	if !strings.Contains(text, "-5") || !strings.Contains(text, "Int16") || !strings.Contains(text, "こんにちは") {
		t.Errorf("Read の結果 = %v", r.Values)
	}

	// Write: 型付きの値を書き、読み直すと変わっている
	r = send(cmdWrite, map[string]interface{}{"nodeId": speedID, "dataType": "Int16", "rank": "scalar", "value": "1234"})
	if r.Status != protocol.CommandOK {
		t.Fatalf("Write: status = %s, error = %s", r.Status, r.Error)
	}
	r = send(cmdRead, map[string]interface{}{"nodeId": speedID, "attribute": "Value"})
	if !strings.Contains(fmt.Sprint(r.Values), "1234") {
		t.Errorf("書いたあとの Read = %v", r.Values)
	}

	// Browse: 相手のアドレス空間をたどれる（BrowsableClient）
	entries, err := c.(protocol.BrowsableClient).Browse(context.Background(), "")
	if err != nil {
		t.Fatalf("Browse: %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name)
	}
	found := false
	for _, e := range entries {
		if !e.HasChildren {
			continue
		}
		children, err := c.(protocol.BrowsableClient).Browse(context.Background(), e.Address)
		if err != nil {
			continue
		}
		for _, ch := range children {
			if ch.Address == speedID && ch.Selectable {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("Objects の下をたどって %s が見つからない（Objects の子: %v）", speedID, names)
	}

	// 相手にないノードは、そのノードの Bad のステータス（exception。接続は閉じない）
	r = send(cmdRead, map[string]interface{}{"nodeId": fmt.Sprintf("ns=%d;s=Nope", ns.ID()), "attribute": "Value"})
	if r.Status != protocol.CommandException {
		t.Errorf("ないノード: status = %s, error = %s", r.Status, r.Error)
	}
	if !c.Connected() {
		t.Error("ないノードの読み取りで接続を閉じた")
	}
}
