package appconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestDirIn_MigratesLegacyFilesOnce(t *testing.T) {
	base := t.TempDir()
	legacy := filepath.Join(base, legacyDirName)
	write(t, filepath.Join(legacy, "monitoring_config.json"), `{"items":[1]}`)
	write(t, filepath.Join(legacy, "httpapi_config.json"), `{"port":9000}`)
	write(t, filepath.Join(legacy, "certs", "own.pem"), "cert")

	dir, err := dirIn(base)
	if err != nil {
		t.Fatalf("dirIn: %v", err)
	}
	if dir != filepath.Join(base, dirName) {
		t.Errorf("dir = %s", dir)
	}
	if got := read(t, filepath.Join(dir, "monitoring_config.json")); got != `{"items":[1]}` {
		t.Errorf("monitoring_config.json = %s", got)
	}
	if got := read(t, filepath.Join(dir, "httpapi_config.json")); got != `{"port":9000}` {
		t.Errorf("httpapi_config.json = %s", got)
	}
	// サブフォルダはコピーしない。旧フォルダは残す
	if _, err := os.Stat(filepath.Join(dir, "certs")); !os.IsNotExist(err) {
		t.Errorf("subfolder was copied (err=%v)", err)
	}
	if got := read(t, filepath.Join(legacy, "httpapi_config.json")); got != `{"port":9000}` {
		t.Errorf("legacy file changed: %s", got)
	}

	// 2 回目以降は移行しない（新しいフォルダの内容を上書きしない）
	write(t, filepath.Join(dir, "httpapi_config.json"), `{"port":9100}`)
	write(t, filepath.Join(legacy, "httpapi_config.json"), `{"port":9999}`)
	if _, err := dirIn(base); err != nil {
		t.Fatalf("dirIn (2nd): %v", err)
	}
	if got := read(t, filepath.Join(dir, "httpapi_config.json")); got != `{"port":9100}` {
		t.Errorf("config overwritten on 2nd call: %s", got)
	}
}

func TestDirIn_NoLegacyDir(t *testing.T) {
	base := t.TempDir()
	dir, err := dirIn(base)
	if err != nil {
		t.Fatalf("dirIn: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Errorf("entries = %v, err = %v", entries, err)
	}
}

func TestDir_EnvOverride(t *testing.T) {
	want := filepath.Join(t.TempDir(), "custom")
	t.Setenv(EnvDir, want)
	got, err := Dir()
	if err != nil || got != want {
		t.Fatalf("Dir = %s, %v; want %s", got, err, want)
	}
	if _, err := os.Stat(want); err != nil {
		t.Errorf("dir not created: %v", err)
	}
	if p, _ := Path("a.json"); p != filepath.Join(want, "a.json") {
		t.Errorf("Path = %s", p)
	}
}

// SubDir は、設定フォルダにまだないフォルダを、以前の置き場所からまるごと引き継ぐ（1 回だけ）
func TestSubDir_MigratesLegacyTreeOnce(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv(EnvDir, cfg)
	legacy := filepath.Join(t.TempDir(), "pki")
	if err := os.MkdirAll(filepath.Join(legacy, "trusted", "certs"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "trusted", "certs", "a.der"), []byte("cert"), 0644); err != nil {
		t.Fatal(err)
	}

	dir, err := SubDir("pki", legacy)
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(cfg, "pki") {
		t.Errorf("dir = %s", dir)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "trusted", "certs", "a.der")); err != nil || string(b) != "cert" {
		t.Errorf("引き継いだファイル: %q, %v", b, err)
	}

	// 2 回目は、以前の置き場所が変わっても、コピーし直さない
	if err := os.WriteFile(filepath.Join(legacy, "trusted", "certs", "b.der"), []byte("new"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := SubDir("pki", legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "trusted", "certs", "b.der")); !os.IsNotExist(err) {
		t.Errorf("2 回目にもコピーした: %v", err)
	}
}

func TestSubDir_NoLegacy(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv(EnvDir, cfg)
	dir, err := SubDir("pki-client", filepath.Join(t.TempDir(), "none"))
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Errorf("フォルダを作らなかった: %v", err)
	}
}

func TestWriteFile_ReplacesWholeFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.json")
	if err := WriteFile(path, []byte("first, long content")); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(path, []byte("2nd")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "2nd" {
		t.Errorf("内容 %q", b)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("一時ファイルが残った: %v", entries)
	}
}

func TestSetAside(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.json")
	if err := os.WriteFile(path, []byte("{broken"), 0644); err != nil {
		t.Fatal(err)
	}
	dst, err := SetAside(path)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "{broken" {
		t.Errorf("移した先 %s: %q", dst, b)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("元のファイルが残った: %v", err)
	}
}
