package scripting

import (
	"strings"
	"testing"
)

// iec の時間の変換は、負の値を保ち、型に収まらない数はエラーにする（#154 HC4）
func TestIEC_NegativeAndOutOfRange(t *testing.T) {
	engine, _ := newTestEngine()
	ok := map[string]any{
		`iec.formatTime(-5000)`:                  "T#-5s",
		`iec.parseTime("T#-1h30m")`:              int64(-5400000),
		`iec.parseTime(iec.formatTime(-1))`:      int64(-1),
		`iec.parseTime("TIME#1S")`:               int64(1000),
		`iec.formatTimeOfDay(86399999)`:          "TOD#23:59:59.999",
		`iec.parseTimeOfDay("TOD#00:00:01.001")`: int64(1001),
	}
	for code, want := range ok {
		got, err := engine.RunOnce(code)
		if err != nil || got != want {
			t.Errorf("%s = (%v, %v), want %v", code, got, err, want)
		}
	}
	for _, code := range []string{
		`iec.formatTime(3000000000)`,
		`iec.formatTimeOfDay(-1)`,
		`iec.formatTimeOfDay(86400000)`,
		`iec.formatDate(-1)`,
		`iec.parseTime("T#25d")`,
		`iec.parseTime("T#5x")`,
	} {
		if _, err := engine.RunOnce(code); err == nil || !strings.Contains(err.Error(), "iec.") {
			t.Errorf("%s: err = %v, iec のエラーにしてほしい", code, err)
		}
	}
}
