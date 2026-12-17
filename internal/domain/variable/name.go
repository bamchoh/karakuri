package variable

import (
	"fmt"
	"strings"
	"unicode"
)

// CheckName は変数の名前として使えるかを確かめる。
//
// 名前は、スクリプト（vars("Motor1.speed")）・HTTP API（/api/values の Motor1.speed）・OPC UA の NodeID で、
// 後ろに「.フィールド」「[添字]」を続けて書く。名前に . [ ] があると、名前とパスを取り違える。
// 空の名前・前後の空白・制御文字は、画面で見分けられない（以前はどれも作れた。#154 HC22）
func CheckName(name string) error {
	switch {
	case name == "":
		return fmt.Errorf("変数の名前が空です")
	case strings.TrimSpace(name) != name:
		return fmt.Errorf("変数の名前 %q の前後に空白があります", name)
	case strings.ContainsAny(name, ".[]"):
		return fmt.Errorf("変数の名前 %q に . [ ] は使えません（フィールド・要素のパスと区別できないため）", name)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return fmt.Errorf("変数の名前 %q に制御文字があります", name)
		}
	}
	return nil
}
