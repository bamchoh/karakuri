package scripting

import (
	"strings"
	"testing"
	"time"

	"karakuri/internal/domain/script"
)

// エラーの行番号は、利用者が書いたコードの行と同じ（関数で包むときの改行で、1 つずれていた。#154 U11）
func TestScriptEngine_ErrorLineNumbers(t *testing.T) {
	engine, _ := newTestEngine()
	code := "const a = 1;\nconst b = 2;\nvars.Nope = a + b;\n"

	// 周期実行
	if err := engine.StartScript(script.NewScript("s", "s", code, 10*time.Millisecond, 0)); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { return engine.RunError("s") != "" })
	engine.StopAll()
	if msg := engine.RunError("s"); msg != "" {
		t.Errorf("止めたあとも RunError が %q", msg)
	}
	// 1 回実行（関数で包んでから実行するコード: トップレベルの return）
	_, _ = engine.RunOnce("const a = 1;\nif (a) return vars.Nope;\n")

	var lines []string
	for _, l := range engine.GetConsoleLogs() {
		if l.Level == LogLevelError {
			lines = append(lines, l.Message)
		}
	}
	if len(lines) != 2 {
		t.Fatalf("エラーのログ = %q", lines)
	}
	if !strings.Contains(lines[0], "s:3:") {
		t.Errorf("周期実行のエラーの位置が 3 行目でない: %q", lines[0])
	}
	if !strings.Contains(lines[1], OnceScriptName+":2:") {
		t.Errorf("1 回実行のエラーの位置が 2 行目でない: %q", lines[1])
	}
}

// 実行中のスクリプトは、直前の実行のエラーを RunError で返す（一覧で、エラーの続いているスクリプトを見分けるため。#154 U10）
func TestScriptEngine_RunErrorFollowsLastRun(t *testing.T) {
	engine, vs := newTestEngine()
	if _, err := vs.CreateVariable("Ok", "BOOL", false); err != nil {
		t.Fatal(err)
	}
	code := `if (!vars.Ok) throw new Error("まだです");`
	if err := engine.StartScript(script.NewScript("s", "s", code, 10*time.Millisecond, 0)); err != nil {
		t.Fatal(err)
	}
	defer engine.StopAll()
	waitUntil(t, func() bool { return strings.Contains(engine.RunError("s"), "まだです") })

	v, _ := vs.GetVariableByName("Ok")
	if err := vs.UpdateValue(v.ID, true); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { return engine.RunError("s") == "" })
}
