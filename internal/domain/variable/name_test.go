package variable

import "testing"

// 名前とパスを取り違える名前・見分けられない名前は、作れない・変えられない（#154 HC22）
func TestVariableName_Checked(t *testing.T) {
	s := NewVariableStore()
	for _, name := range []string{"", " A", "A ", "a.b", "a[1]", "a]", "a\tb", "a\nb"} {
		if _, err := s.CreateVariable(name, TypeINT, nil); err == nil {
			t.Errorf("名前 %q の変数を作れた", name)
		}
	}
	v, err := s.CreateVariable("Motor 1_速度", TypeINT, nil)
	if err != nil {
		t.Fatalf("ふつうの名前: %v", err)
	}
	if _, err := s.UpdateMetadata(v.ID, "a.b", TypeINT); err == nil {
		t.Error("名前を a.b に変えられた")
	}
	if got, _ := s.GetVariable(v.ID); got.Name != "Motor 1_速度" {
		t.Errorf("断ったのに名前が変わった: %q", got.Name)
	}
	if _, err := s.UpdateMetadata(v.ID, "Motor2", TypeINT); err != nil {
		t.Errorf("ふつうの名前に変える: %v", err)
	}
}
