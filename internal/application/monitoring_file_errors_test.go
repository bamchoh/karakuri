package application

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"karakuri/internal/infrastructure/appconfig"
)

func appLogsContaining(svc *PLCService, text string) []AppLogDTO {
	var out []AppLogDTO
	for _, e := range svc.GetAppLogs() {
		if strings.Contains(e.Message, text) {
			out = append(out, e)
		}
	}
	return out
}

// 読めないモニタリングの設定ファイルは、黙って空で上書きせず、別の名前で残して、ログに出す（#154 MD8）
func TestMonitoringConfig_BrokenFileIsKeptAndLogged(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(appconfig.EnvDir, dir)
	path := filepath.Join(dir, "monitoring_config.json")
	if err := os.WriteFile(path, []byte(`{"version": 1, "items": [`), 0644); err != nil {
		t.Fatal(err)
	}

	svc := NewPLCService()
	if logs := appLogsContaining(svc, "読めないので、項目なしで始めました"); len(logs) != 1 || logs[0].Level != "warn" {
		t.Fatalf("ログ %+v", svc.GetAppLogs())
	}
	if _, err := svc.AddMonitoringItem(&MonitoringItemDTO{ProtocolType: "modbus-tcp", MemoryArea: "holdingRegisters", BitWidth: 16}); err != nil {
		t.Fatal(err)
	}
	svc.monitoringSaveGroup.Wait()

	moved, _ := filepath.Glob(path + ".broken-*")
	if len(moved) != 1 {
		t.Fatalf("残したファイル %v", moved)
	}
	if b, _ := os.ReadFile(moved[0]); string(b) != `{"version": 1, "items": [` {
		t.Errorf("残したファイルの中身 %q", b)
	}
	if items := readSavedMonitoringItems(t); len(items) != 1 {
		t.Errorf("保存した項目 %d 個", len(items))
	}
}

// 保存の失敗は、起き始めたときと戻ったときだけログに出す（#154 MD8）
func TestMonitoringConfig_SaveFailureIsLoggedOnce(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(appconfig.EnvDir, dir)
	svc := NewPLCService()
	path := filepath.Join(dir, "monitoring_config.json")
	// ファイルの場所にフォルダを置いて、置き換えられなくする
	if err := os.MkdirAll(filepath.Join(path, "x"), 0755); err != nil {
		t.Fatal(err)
	}
	add := func() {
		t.Helper()
		if _, err := svc.AddMonitoringItem(&MonitoringItemDTO{ProtocolType: "modbus-tcp", MemoryArea: "holdingRegisters", BitWidth: 16}); err != nil {
			t.Fatal(err)
		}
		svc.monitoringSaveGroup.Wait()
	}
	add()
	add()
	if logs := appLogsContaining(svc, "保存できませんでした"); len(logs) != 1 || logs[0].Level != "error" {
		t.Errorf("失敗のログ %+v", logs)
	}
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	add()
	if logs := appLogsContaining(svc, "保存できるようになりました"); len(logs) != 1 {
		t.Errorf("戻ったときのログ %+v", logs)
	}
	if items := readSavedMonitoringItems(t); len(items) != 3 {
		t.Errorf("保存した項目 %d 個", len(items))
	}
}
