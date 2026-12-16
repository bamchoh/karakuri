package application

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// latestSender は、1 つずつ順に送り、最後に送るのはいちばん新しい状態（送っている間に変わっても）。
// 以前は、変わるたびに別々のゴルーチンが読んで送ったので、古い一覧が最後に届くことがあった
func TestLatestSender_LastSendSeesLatestState(t *testing.T) {
	var l latestSender
	var state atomic.Int64
	var mu sync.Mutex
	var sent []int64
	var inside atomic.Int32
	send := func() {
		if inside.Add(1) != 1 {
			t.Error("2 つの送信が重なった")
		}
		v := state.Load()
		time.Sleep(time.Millisecond) // 読んでから送るまでの間に、状態が変わる
		mu.Lock()
		sent = append(sent, v)
		mu.Unlock()
		inside.Add(-1)
	}

	var wg sync.WaitGroup
	for i := 1; i <= 50; i++ {
		wg.Add(1)
		go func(v int64) {
			defer wg.Done()
			for {
				old := state.Load()
				if v <= old || state.CompareAndSwap(old, v) {
					break
				}
			}
			l.request(send)
		}(int64(i))
	}
	wg.Wait()

	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(sent)
		last := int64(-1)
		if n > 0 {
			last = sent[n-1]
		}
		mu.Unlock()
		l.mu.Lock()
		idle := !l.running
		l.mu.Unlock()
		if idle && last == 50 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("最後に送った状態 = %d（%d 回送った）、want 50", last, n)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if n := len(sent); n >= 50 {
		t.Errorf("送った回数 = %d（送っている間の頼みは、まとめて 1 回にするはず）", n)
	}
}

// recordingEmitter は、届いた変数の一覧を順に記録する（送るのに時間がかかる相手のつもりで、少し待つ）
type recordingEmitter struct {
	mu   sync.Mutex
	vars [][]string
}

func (e *recordingEmitter) EmitServerChanged([]ServerInstanceDTO, []ProtocolInfoDTO) {}
func (e *recordingEmitter) EmitScriptsChanged([]*ScriptDTO)                          {}
func (e *recordingEmitter) EmitConsoleLogAdded(ConsoleLogDTO)                        {}
func (e *recordingEmitter) EmitVariablesChanged(variables []*VariableDTO) {
	time.Sleep(200 * time.Microsecond)
	names := make([]string, 0, len(variables))
	for _, v := range variables {
		names = append(names, v.Name)
	}
	e.mu.Lock()
	e.vars = append(e.vars, names)
	e.mu.Unlock()
}

func (e *recordingEmitter) last() ([]string, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.vars) == 0 {
		return nil, 0
	}
	return e.vars[len(e.vars)-1], len(e.vars)
}

// 変数を消してすぐ作ったとき、最後に画面へ届く一覧には、作った変数がある。
// 以前は、消したときの空の一覧が、作ったあとの一覧より後に届くことがあり、画面の変数の一覧が空のまま残った
// （画面は、届いた一覧で置き換える。e2e が CI でときどき「変数がありません」のまま落ちた）
func TestVariablesChanged_LastEventIsLatest(t *testing.T) {
	svc := newTestService(t)
	em := &recordingEmitter{}
	svc.SetAppStateEmitter(em)

	for round := 0; round < 30; round++ {
		v, err := svc.CreateVariable("A", "INT", 0)
		if err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteVariable(v.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CreateVariable("B", "INT", 0); err != nil {
			t.Fatal(err)
		}

		deadline := time.Now().Add(2 * time.Second)
		for {
			names, n := em.last()
			if n > 0 && len(names) == 1 && names[0] == "B" {
				// 落ち着いてからも、あとから古い一覧が届かない
				time.Sleep(5 * time.Millisecond)
				if names, _ := em.last(); len(names) != 1 || names[0] != "B" {
					t.Fatalf("%d 回目: あとから届いた一覧 = %v、want [B]", round, names)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%d 回目: 最後に届いた一覧 = %v、want [B]", round, names)
			}
			time.Sleep(time.Millisecond)
		}
		b := svc.GetVariables()
		for _, v := range b {
			_ = svc.DeleteVariable(v.ID)
		}
		// 消した分の一覧が届くまで待つ
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
			if names, _ := em.last(); len(names) == 0 {
				break
			}
		}
	}
}
