package scripting

import (
	"sync/atomic"
	"testing"
	"time"

	"karakuri/internal/domain/script"
	"karakuri/internal/domain/variable"
)

// slowListener は、変数の変更の通知を受けるたびに、しばらく止まる（スクリプトが Go の関数の中にいる状態を作る）
type slowListener struct {
	inside atomic.Int32
}

func (l *slowListener) OnVariableChanged(_ *variable.Variable, _ []variable.ProtocolMapping) {
	l.inside.Add(1)
	time.Sleep(100 * time.Millisecond)
	l.inside.Add(-1)
}

// 停止・開始し直しは、前の実行が終わるまで待つ（戻ったあとに、前の実行が変数を書かない）。
// 以前は割り込むだけで待たず、書き込みの途中だった前の実行が、新しい実行や利用者の書き込みのあとに書くことがあった
func TestScriptEngine_StopWaitsForRunningCode(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop func(e *ScriptEngine)
	}{
		{"StopScript", func(e *ScriptEngine) { _ = e.StopScript("s") }},
		{"StopAll", func(e *ScriptEngine) { e.StopAll() }},
		{"開始し直す", func(e *ScriptEngine) {
			_ = e.StartScript(script.NewScript("s", "s", `1;`, time.Hour, 0))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, vs := newTestEngine()
			if _, err := vs.CreateVariable("N", variable.TypeDINT, int32(0)); err != nil {
				t.Fatal(err)
			}
			l := &slowListener{}
			vs.AddListener(l)
			if err := engine.StartScript(script.NewScript("s", "s", `while (true) { vars.N = 1; }`, 10*time.Millisecond, 0)); err != nil {
				t.Fatal(err)
			}
			waitUntil(t, func() bool { return l.inside.Load() > 0 })

			tc.stop(engine)
			if n := l.inside.Load(); n != 0 {
				t.Errorf("戻った時点で、前の実行がまだ変数を書いている（%d）", n)
			}
			engine.StopAll()
		})
	}
}
