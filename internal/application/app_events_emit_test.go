package application

import (
	"sync"
	"testing"
)

// listEmitter は、届いた一覧をすべて記録するフェイク（変数の知らせの順は app_events_order_test.go。
// ここでは、サーバーとスクリプトの知らせも届くことを確かめる。#154 MD17）
type listEmitter struct {
	mu        sync.Mutex
	servers   [][]ServerInstanceDTO
	protocols [][]ProtocolInfoDTO
	variables [][]*VariableDTO
	scripts   [][]*ScriptDTO
}

func (e *listEmitter) EmitServerChanged(instances []ServerInstanceDTO, protocols []ProtocolInfoDTO) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.servers = append(e.servers, instances)
	e.protocols = append(e.protocols, protocols)
}
func (e *listEmitter) EmitVariablesChanged(v []*VariableDTO) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.variables = append(e.variables, v)
}
func (e *listEmitter) EmitScriptsChanged(s []*ScriptDTO) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.scripts = append(e.scripts, s)
}
func (e *listEmitter) EmitConsoleLogAdded(ConsoleLogDTO) {}

// 一覧が変わると、変わったあとの一覧が画面に届く（サーバー・変数・スクリプト）
func TestAppStateEmitter_ReceivesLatestLists(t *testing.T) {
	svc := newTestService(t)
	e := &listEmitter{}
	svc.SetAppStateEmitter(e)

	// サーバー: 追加すると、サーバーの一覧と、プロトコルの一覧が届く
	if err := svc.AddServer("modbus-rtu", "rtu"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "サーバーの一覧", func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		if len(e.servers) == 0 {
			return false
		}
		last := e.servers[len(e.servers)-1]
		if len(e.protocols[len(e.protocols)-1]) != 3 { // 登録したプロトコル（追加できるもの）も届く
			return false
		}
		return len(last) == 2
	})
	if err := svc.StartServer("modbus-rtu"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "起動した状態", func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		for _, inst := range e.servers[len(e.servers)-1] {
			if inst.ProtocolType == "modbus-rtu" {
				return inst.Status == "Running"
			}
		}
		return false
	})

	// 変数: 作る・消すと、そのあとの一覧が届く
	v, err := svc.CreateVariable("Counter", "INT", 0)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "変数を作ったあとの一覧", func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		return len(e.variables) > 0 && len(e.variables[len(e.variables)-1]) == 1
	})
	if err := svc.DeleteVariable(v.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "変数を消したあとの一覧", func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		return len(e.variables[len(e.variables)-1]) == 0
	})

	// スクリプト: 作ると届く
	if _, err := svc.CreateScript("s1", "1", 1000); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "スクリプトの一覧", func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		return len(e.scripts) > 0 && len(e.scripts[len(e.scripts)-1]) == 1 && e.scripts[len(e.scripts)-1][0].Name == "s1"
	})
}
