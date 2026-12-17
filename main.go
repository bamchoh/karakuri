package main

import (
	"embed"
	"os"
	"path/filepath"

	"karakuri/internal/infrastructure/appconfig"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

// webview2PathEnv で WebView2 ランタイム（Fixed Version）のフォルダを指定すると、
// インストール済みの Evergreen ランタイムの代わりにそれを使う。未設定なら従来どおり。
const webview2PathEnv = "KARAKURI_WEBVIEW2_PATH"

func main() {
	// 同じ設定フォルダを使う Karakuri が起動していれば、起動しない（設定ファイルを互いに上書きするため。#154 PCP11）。
	// 設定ファイルを読み書きする前（NewApp の前）に確かめる
	if dir, err := appconfig.Dir(); err == nil && !acquireInstanceLock(dir) {
		showError("Karakuri", "同じ設定フォルダ（"+dir+"）を使う Karakuri が、すでに起動しています。\n\n"+
			"2 つ同時に動かすと、モニタリングの項目などの設定を互いに上書きするので、起動しません。起動しているほうを使ってください。")
		return
	}

	webview2Path, webview2Warning := webview2Runtime(os.Getenv(webview2PathEnv))

	// Create an instance of the app structure
	app := NewApp()
	if webview2Warning != "" {
		app.plcService.AppLog().Warnf(logSourceSystem, "%s", webview2Warning)
	}

	// Create application with options
	err := wails.Run(&options.App{
		Title:  "Karakuri",
		Width:  1280,
		Height: 800,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 24, G: 27, B: 32, A: 1}, // 画面の --bg-panel と同じ色
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		OnBeforeClose:    app.beforeClose,
		Windows: &windows.Options{
			WebviewBrowserPath: webview2Path,
		},
		Bind: []interface{}{
			app,
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}

// webview2Runtime は、KARAKURI_WEBVIEW2_PATH の値から、使う WebView2 ランタイムのフォルダを決める。
// フォルダに msedgewebview2.exe がなければ、インストール済みのランタイムを使い、その理由を返す
// （以前は、そのまま渡して、何も表示せずに起動しなかった。#154 PCP9）
func webview2Runtime(path string) (dir, warning string) {
	if path == "" {
		return "", ""
	}
	if st, err := os.Stat(filepath.Join(path, "msedgewebview2.exe")); err != nil || st.IsDir() {
		return "", webview2PathEnv + " のフォルダ（" + path + "）に msedgewebview2.exe がないので、インストール済みの WebView2 ランタイムを使いました。Fixed Version のランタイムを展開したフォルダを指定してください"
	}
	return path, ""
}
