package application

import (
	"strings"
	"testing"
)

// 読めないときは、どの文字か・何文字目かを出す（#154 U23）
func TestParseHex_ErrorTellsWhere(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"03 0g 00", "「g」があります（5 文字目）"},
		{"0x1Z", "「Z」があります（4 文字目）"},
		{"あ0", "「あ」があります（1 文字目）"},
		{"03 0", "奇数です（3 桁"},
	} {
		_, err := parseHex(c.in)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.in, err, c.want)
		}
	}
}
