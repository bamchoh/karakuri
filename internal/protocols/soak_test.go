package protocols_test

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"karakuri/internal/application"
)

// 長時間運転（#159）: サーバー 4 つ（Modbus TCP・FINS・SLMP・OPC UA）・自分のサーバーへのポーリングと変数の同期・
// OPC UA のサブスクリプション・スクリプトを動かし続け、一定の間隔でゴルーチンの数・ヒープ・周回の数を記録する。
// 時間と量で初めて出る問題（後片付けの漏れ・増え続けるメモリ・止まるポーリング）を見つけるため。
//
// ふだんは流れない。環境変数 KARAKURI_SOAK に時間を入れたときだけ動く（夜間などに流す）:
//
//	KARAKURI_SOAK=1h go test -run TestSoak -timeout 2h -v ./internal/protocols
//
// 記録の間隔は KARAKURI_SOAK_SAMPLE（既定 1m）。確かめること:
//   - 記録のたびに: どのポーリングも周回が進み、読み取りが ok・同期した変数が ok・サブスクリプションが監視中で値が届き続ける・
//     スクリプトのカウンターが進み、エラーがない・アプリ全体のログにエラーがない
//   - 終わりに: ゴルーチンが、最初の記録から 5 個を超えて増えていない。GC のあとのヒープが、最初の記録の 2 倍と 16MB 増しの大きいほうを超えていない
func TestSoak(t *testing.T) {
	total, sample := soakDurations(t)
	svc := newService(t)
	ports := map[string]int{modbusTCP: addModbus(t, svc), finsType: addFINS(t, svc), slmpType: addSLMP(t, svc)}
	must(t, svc.AddServer(opcUA, ""))
	ports[opcUA] = freePort(t)
	cfg := svc.GetServerConfig(opcUA)
	cfg.Settings["host"] = "127.0.0.1"
	cfg.Settings["port"] = ports[opcUA]
	must(t, svc.UpdateServerConfig(cfg))

	// サーバーの側: Counter をスクリプトで増やし、レジスタ型の 3 つのサーバーのメモリと OPC UA のノードに出す
	areas := map[string]string{modbusTCP: "holdingRegisters", finsType: "DM", slmpType: "D"}
	counter, err := svc.CreateVariable("Counter", "DINT", 0)
	must(t, err)
	var mappings []application.ProtocolMappingDTO
	for pt, area := range areas {
		mappings = append(mappings, application.ProtocolMappingDTO{ProtocolType: pt, MemoryArea: area, Address: 0})
	}
	must(t, svc.UpdateVariableMappings(counter.ID, mappings))
	must(t, svc.UpdateVariableNodePublishing(counter.ID, opcUA, &application.NodePublishingDTO{ProtocolType: opcUA, Enabled: true, AccessMode: "readwrite"}))
	script, err := svc.CreateScript("カウンター", "vars.Counter = vars.Counter + 1;", 50)
	must(t, err)
	for pt := range ports {
		must(t, svc.StartServer(pt))
	}
	must(t, svc.StartScript(script.ID))

	// クライアントの側: 自分のサーバーへ、読み取り項目のポーリングと、Counter を写す変数の同期（レジスタ型）、サブスクリプション（OPC UA）
	type client struct {
		pt, id   string
		mirror   string // Counter を写す変数（レジスタ型だけ）
		lastSeen string
	}
	var clients []*client
	for _, cp := range svc.GetClientProtocols() {
		port, ok := ports[cp.ProtocolType]
		if !ok {
			continue // シリアル
		}
		settings := map[string]interface{}{"host": "127.0.0.1", "port": port, "transport": "tcp", "timeoutMs": 1000}
		if cp.ProtocolType == opcUA {
			settings = map[string]interface{}{"endpointUrl": fmt.Sprintf("opc.tcp://127.0.0.1:%d", port), "timeoutMs": 2000}
		}
		c, err := svc.AddClient(cp.ProtocolType, "自分 "+cp.ProtocolType, settings)
		must(t, err)
		cl := &client{pt: cp.ProtocolType, id: c.ID}
		for _, cmd := range cp.Commands {
			if cmd.Pollable {
				params := defaultParams(cmd.Fields)
				if cp.ProtocolType == opcUA {
					params["nodeId"] = "ns=2;s=Counter"
				}
				_, err := svc.AddClientPollItem(c.ID, cmd.ID, params, "")
				must(t, err)
				break
			}
		}
		must(t, svc.SetClientPollInterval(c.ID, 100))
		if area, ok := areas[cp.ProtocolType]; ok {
			v, err := svc.CreateVariable("Mirror_"+strings.ReplaceAll(cp.ProtocolType, "-", "_"), "DINT", 0)
			must(t, err)
			must(t, svc.UpdateVariableMappings(v.ID, []application.ProtocolMappingDTO{{ProtocolType: "client:" + c.ID, MemoryArea: area, Address: 0}}))
			cl.mirror = v.ID
		}
		must(t, svc.StartClientPolling(c.ID))
		if cp.SupportsSubscription {
			_, err := svc.AddClientSubscriptionItems(c.ID, map[string]interface{}{"nodeId": "ns=2;s=Counter"})
			must(t, err)
			must(t, svc.SetClientSubscriptionInterval(c.ID, 100))
			must(t, svc.StartClientSubscription(c.ID))
		}
		clients = append(clients, cl)
	}
	if len(clients) != 4 {
		t.Fatalf("自分のサーバーにつなぐ接続先が %d 個（want 4）", len(clients))
	}
	t.Cleanup(func() {
		for _, c := range clients {
			_ = svc.StopClientPolling(c.id)
			_ = svc.StopClientSubscription(c.id)
		}
		_ = svc.StopScript(script.ID)
	})

	type record struct {
		at         time.Duration
		goroutines int
		heap       uint64
		counter    string
		cycles     map[string]int64
		subCount   int64
	}
	take := func(at time.Duration) record {
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		r := record{at: at, goroutines: settledGoroutines(), heap: ms.HeapAlloc, counter: variableValue(t, svc, counter.ID), cycles: map[string]int64{}}
		for _, c := range clients {
			p, err := svc.GetClientPolling(c.id)
			must(t, err)
			r.cycles[c.pt] = p.Cycles
			if c.pt == opcUA {
				s, err := svc.GetClientSubscription(c.id)
				must(t, err)
				if len(s.Items) == 1 {
					r.subCount = s.Items[0].Count
				}
			}
		}
		return r
	}
	logRecord := func(r record) {
		t.Logf("%8s ゴルーチン %4d  ヒープ %6.1f MB  Counter %s  周回 %v  通知 %d",
			r.at.Truncate(time.Second), r.goroutines, float64(r.heap)/(1<<20), r.counter, r.cycles, r.subCount)
	}
	// check は、前の記録からの間に、どれも動き続けていたかを確かめる
	check := func(prev, cur record) {
		t.Helper()
		if cur.counter == prev.counter {
			t.Errorf("%s: スクリプトのカウンターが進まない（%s）", cur.at, cur.counter)
		}
		for _, s := range svc.GetScripts() {
			if s.ID == script.ID && (!s.IsRunning || s.Error != "") {
				t.Errorf("%s: スクリプトが止まった・エラー（%v %q）", cur.at, s.IsRunning, s.Error)
			}
		}
		for _, c := range clients {
			if cur.cycles[c.pt] <= prev.cycles[c.pt] {
				t.Errorf("%s: %s のポーリングの周回が進まない（%d）", cur.at, c.pt, cur.cycles[c.pt])
			}
			p, err := svc.GetClientPolling(c.id)
			must(t, err)
			for _, it := range p.Items {
				if it.Status != "ok" {
					t.Errorf("%s: %s の読み取り項目が %s（%s）", cur.at, c.pt, it.Status, it.Error)
				}
			}
			if c.mirror != "" {
				seen := variableValue(t, svc, c.mirror)
				if seen == c.lastSeen {
					t.Errorf("%s: %s の接続先と同期した変数が変わらない（%s）", cur.at, c.pt, seen)
				}
				c.lastSeen = seen
			}
		}
		for _, st := range svc.GetVariableDeviceStatuses() {
			if st.State != "ok" {
				t.Errorf("%s: 同期の状態が %q（%s。%s）", cur.at, st.State, st.ClientName, st.Error)
			}
		}
		if cur.subCount <= prev.subCount {
			t.Errorf("%s: サブスクリプションの通知が届かない（%d 回のまま）", cur.at, cur.subCount)
		}
		for _, c := range clients {
			if c.pt != opcUA {
				continue
			}
			s, err := svc.GetClientSubscription(c.id)
			must(t, err)
			if s.State != "ok" {
				t.Errorf("%s: サブスクリプションの状態が %q（%s）", cur.at, s.State, s.Error)
			}
		}
		for _, l := range svc.GetAppLogs() {
			if l.Level == "error" {
				t.Errorf("%s: アプリ全体のログにエラー: [%s] %s", cur.at, l.Source, l.Message)
			}
		}
		svc.ClearAppLogs()
	}

	// 動き出すまで（接続・最初の読み取り・ライブラリの中で一度だけ作られるもの）を待ってから、最初の記録を取る
	start := time.Now()
	time.Sleep(min(sample, 10*time.Second))
	first := take(time.Since(start))
	logRecord(first)
	prev := first
	for time.Since(start) < total {
		time.Sleep(min(sample, total-time.Since(start)+time.Millisecond))
		cur := take(time.Since(start))
		logRecord(cur)
		check(prev, cur)
		prev = cur
		if t.Failed() {
			break
		}
	}

	if prev.goroutines > first.goroutines+5 {
		t.Errorf("ゴルーチンが %d → %d に増えた", first.goroutines, prev.goroutines)
	}
	if limit := max(first.heap*2, first.heap+16<<20); prev.heap > limit {
		t.Errorf("ヒープが %.1f MB → %.1f MB に増えた", float64(first.heap)/(1<<20), float64(prev.heap)/(1<<20))
	}
}

// soakDurations は、KARAKURI_SOAK（全体の時間）と KARAKURI_SOAK_SAMPLE（記録の間隔。既定 1 分）を読む。KARAKURI_SOAK がなければ飛ばす
func soakDurations(t *testing.T) (total, sample time.Duration) {
	t.Helper()
	s := os.Getenv("KARAKURI_SOAK")
	if s == "" {
		t.Skip("KARAKURI_SOAK（例: 1h）を設定したときだけ動く")
	}
	total, err := time.ParseDuration(s)
	if err != nil || total <= 0 {
		t.Fatalf("KARAKURI_SOAK = %q を時間として読めない", s)
	}
	sample = time.Minute
	if s := os.Getenv("KARAKURI_SOAK_SAMPLE"); s != "" {
		if sample, err = time.ParseDuration(s); err != nil || sample <= 0 {
			t.Fatalf("KARAKURI_SOAK_SAMPLE = %q を時間として読めない", s)
		}
	}
	return total, min(sample, total)
}
