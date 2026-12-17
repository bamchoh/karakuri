package appversion

import (
	"os"
	"regexp"
	"testing"
)

// Version が、画面に表示するバージョン（frontend/src/App.tsx の APP_VERSION）と同じであること。
// リリースのときに、片方だけを上げると落ちる
func TestVersion_MatchesFrontend(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/App.tsx")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^const APP_VERSION = "(.*)";`).FindSubmatch(src)
	if m == nil {
		t.Fatal("frontend/src/App.tsx に APP_VERSION がない")
	}
	if string(m[1]) != Version {
		t.Errorf("appversion.Version = %q、画面の APP_VERSION = %q（両方を同じにする）", Version, m[1])
	}
}

func TestNumber(t *testing.T) {
	if got := Number(); got == "" || got[0] == 'v' {
		t.Errorf("Number() = %q", got)
	}
}
