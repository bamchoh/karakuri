package main

import (
	"context"

	"karakuri/internal/application"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// wailsEmitter は application.AppStateEmitter を、Wails のイベントで画面に送る実装
// （以前は application パッケージにあり、application が Wails を import していた。#154 MD17）
type wailsEmitter struct {
	ctx context.Context
}

func newWailsEmitter(ctx context.Context) *wailsEmitter {
	return &wailsEmitter{ctx: ctx}
}

// emit は、名前と中身のイベントを送る。ctx がなければ（テスト）送らない
func (e *wailsEmitter) emit(name string, data ...interface{}) {
	if e.ctx == nil {
		return
	}
	runtime.EventsEmit(e.ctx, name, data...)
}

// EmitServerChanged はサーバーの一覧と、追加できるプロトコルを送る
func (e *wailsEmitter) EmitServerChanged(instances []application.ServerInstanceDTO, protocols []application.ProtocolInfoDTO) {
	e.emit("plc:server-changed", instances)
	e.emit("plc:protocols-changed", protocols)
}

// EmitVariablesChanged は変数の一覧を送る
func (e *wailsEmitter) EmitVariablesChanged(variables []*application.VariableDTO) {
	e.emit("plc:variables-changed", variables)
}

// EmitScriptsChanged はスクリプトの一覧を送る
func (e *wailsEmitter) EmitScriptsChanged(scripts []*application.ScriptDTO) {
	e.emit("plc:scripts-changed", scripts)
}

// EmitConsoleLogAdded はスクリプトのコンソールの 1 行を送る
func (e *wailsEmitter) EmitConsoleLogAdded(entry application.ConsoleLogDTO) {
	e.emit("plc:console-log-added", entry)
}

// EmitAppLogAdded はアプリ全体のログの 1 件を送る
func (e *wailsEmitter) EmitAppLogAdded(entry application.AppLogDTO) {
	e.emit("plc:app-log-added", entry)
}

// EmitAppLogCleared はアプリ全体のログを全部消したことを送る
func (e *wailsEmitter) EmitAppLogCleared() {
	e.emit("plc:app-log-cleared")
}

var _ application.AppStateEmitter = (*wailsEmitter)(nil)
