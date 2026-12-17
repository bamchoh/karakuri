package httpapi

import (
	"net/http"
	"strings"
	"testing"

	"karakuri/internal/application"
	"karakuri/internal/domain/protocol"
	"karakuri/internal/domain/protocol/protocoltest"
)

// nodeFactory は、ノード公開型のフェイク（"!" を含む変数名は公開できない）
type nodeFactory struct{ *protocoltest.Factory }

func (f nodeFactory) CreateServer(c protocol.ProtocolConfig, _ protocol.DataStore) (protocol.ProtocolServer, error) {
	return nodeServer{protocoltest.NewServer(c)}, nil
}

func (f nodeFactory) GetProtocolCapabilities() protocol.ProtocolCapabilities {
	return protocol.ProtocolCapabilities{SupportsNodePublishing: true}
}

type nodeServer struct{ *protocoltest.Server }

func (s nodeServer) NodeAddresses(vars []protocol.NodeVariable) map[string]protocol.NodeAddress {
	m := map[string]protocol.NodeAddress{}
	for _, v := range vars {
		a := protocol.NodeAddress{Address: "node:" + v.Name}
		if strings.Contains(v.Name, "!") {
			a.Error = "! は使えません"
		}
		m[v.ID] = a
	}
	return m
}

// ノード公開の HTTP API（以前はテストがなかった。#154 MD17）
func TestNodePublishing_API(t *testing.T) {
	api := newTestAPI(t)
	api.svc.RegisterFactory(nodeFactory{protocoltest.NewFactory("ua", "ua", "UA")})
	api.do("POST", "/api/servers", `{"protocolType":"ua"}`).status(http.StatusCreated)
	api.do("POST", "/api/variables", `{"name":"Motor","dataType":"INT"}`).status(http.StatusCreated)
	api.do("POST", "/api/variables", `{"name":"Bad!","dataType":"INT"}`).status(http.StatusCreated)

	publishing := func(name string) *application.NodePublishingDTO {
		t.Helper()
		var v application.VariableDTO
		api.do("GET", "/api/variables/"+name, "").status(http.StatusOK).json(&v)
		for _, p := range v.NodePublishings {
			if p.ProtocolType == "ua" {
				return &p
			}
		}
		return nil
	}

	// アクセスモードを省くと readwrite
	api.do("PUT", "/api/variables/Motor/node-publishings/ua", `{"enabled":true}`).status(http.StatusNoContent)
	if p := publishing("Motor"); p == nil || !p.Enabled || p.AccessMode != "readwrite" {
		t.Fatalf("公開したあと = %+v", p)
	}
	api.do("PUT", "/api/variables/Motor/node-publishings/ua", `{"enabled":true,"accessMode":"read"}`).status(http.StatusNoContent)
	if p := publishing("Motor"); p == nil || p.AccessMode != "read" {
		t.Fatalf("読み取りだけにしたあと = %+v", p)
	}
	api.do("PUT", "/api/variables/Motor/node-publishings/ua", `{"enabled":false}`).status(http.StatusNoContent)
	if p := publishing("Motor"); p != nil && p.Enabled {
		t.Fatalf("やめたあと = %+v", p)
	}

	// 公開できない名前・知らないアクセスモード・ノード公開型でないプロトコルは断る。ない変数は 404
	api.do("PUT", "/api/variables/Bad!/node-publishings/ua", `{"enabled":true}`).isError(http.StatusBadRequest)
	if p := publishing("Bad!"); p != nil && p.Enabled {
		t.Errorf("公開できない名前が公開された: %+v", p)
	}
	api.do("PUT", "/api/variables/Motor/node-publishings/ua", `{"enabled":true,"accessMode":"all"}`).isError(http.StatusBadRequest)
	api.do("PUT", "/api/variables/Motor/node-publishings/fake-a", `{"enabled":true}`).isError(http.StatusBadRequest)
	api.do("PUT", "/api/variables/Nope/node-publishings/ua", `{"enabled":true}`).isError(http.StatusNotFound)
	api.do("PUT", "/api/variables/Motor/node-publishings/ua", `{"enabled":`).isError(http.StatusBadRequest)
}
