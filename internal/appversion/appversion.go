// Package appversion は、アプリのバージョンを Go の側で持つ（OPC UA の BuildInfo.SoftwareVersion などに使う）。
//
// 画面に表示するバージョン（frontend/src/App.tsx の APP_VERSION）と同じにする。違うと、このパッケージのテストが落ちる。
package appversion

import "strings"

// Version はアプリのバージョン（"v0.0.52" の形。リリースのタグと同じ）
const Version = "v0.0.52"

// Number は、先頭の "v" を除いたバージョン（"0.0.52"）
func Number() string { return strings.TrimPrefix(Version, "v") }
