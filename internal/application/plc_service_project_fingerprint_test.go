package application

import "testing"

// プロジェクトの中身が変わったかを見分けられる。変数の値・並び順・読み込み直しでは変わらない
func TestProjectFingerprint(t *testing.T) {
	svc := newTestService(t)
	base := svc.ProjectFingerprint()
	if base == "" || base != svc.ProjectFingerprint() {
		t.Fatal("同じ中身で、毎回同じ値にならない")
	}

	v, err := svc.CreateVariable("a", "INT", 1)
	if err != nil {
		t.Fatal(err)
	}
	afterVar := svc.ProjectFingerprint()
	if afterVar == base {
		t.Error("変数を足しても変わらない")
	}
	if err := svc.UpdateVariableValue(v.ID, 42); err != nil {
		t.Fatal(err)
	}
	if svc.ProjectFingerprint() != afterVar {
		t.Error("変数の値を変えただけで変わった（スクリプトで値が変わるたびに「保存していない変更」になってしまう）")
	}
	for _, n := range []string{"s1", "s2", "s3"} {
		if _, err := svc.CreateScript(n, "1", 100); err != nil {
			t.Fatal(err)
		}
	}
	before := svc.ProjectFingerprint()
	for i := 0; i < 5; i++ {
		if svc.ProjectFingerprint() != before {
			t.Fatal("並び順で変わる")
		}
	}
	if err := svc.ImportProject(svc.ExportProject()); err != nil {
		t.Fatal(err)
	}
	if svc.ProjectFingerprint() != before {
		t.Error("保存したものを読み込み直しただけで変わった")
	}
	if err := svc.UpdateScript(svc.GetScripts()[0].ID, "s1", "2", 100); err != nil {
		t.Fatal(err)
	}
	if svc.ProjectFingerprint() == before {
		t.Error("スクリプトを変えても変わらない")
	}
}
