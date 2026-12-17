package application

import (
	"sync"
	"time"

	"karakuri/internal/domain/variable"
)

// AppStateEmitter はアプリケーション状態変化イベントを発行するインターフェース。
// 画面へ送る実装（Wails のイベント）は main パッケージの events.go にある。application は Wails を import しない
// （テストでは、知らせを記録するフェイクを渡して確かめる。#154 MD17）
type AppStateEmitter interface {
	EmitServerChanged(instances []ServerInstanceDTO, protocols []ProtocolInfoDTO)
	EmitVariablesChanged(variables []*VariableDTO)
	EmitScriptsChanged(scripts []*ScriptDTO)
	EmitConsoleLogAdded(entry ConsoleLogDTO)
}

// variableChangeListener は VariableStore の変更を受け取りスロットルしてイベント発行するリスナー。
//
// 動作: leading fire + 定間隔 trailing fire
//   - 最初の変更で即座に発火（leading edge）し、interval タイマーを開始。
//   - タイマー動作中に変更があれば pending フラグのみ更新。
//   - タイマー満了時に pending があれば発火してタイマーを再起動（定間隔継続）。
//   - pending がなければタイマーを停止（次の変更で再び leading fire）。
//
// 例: 100ms 間隔スクリプト / interval=300ms → T=0,300,600,... で発火（二重発火なし）
type variableChangeListener struct {
	emitFn   func()
	mu       sync.Mutex
	timer    *time.Timer
	pending  bool // interval 中に変更があったか
	interval time.Duration
}

// newVariableChangeListener は新しい variableChangeListener を作成する
func newVariableChangeListener(emitFn func(), interval time.Duration) *variableChangeListener {
	return &variableChangeListener{
		emitFn:   emitFn,
		interval: interval,
	}
}

// OnVariableChanged は変数変更通知を受け取り、スロットルして発行する。
func (l *variableChangeListener) OnVariableChanged(_ *variable.Variable, _ []variable.ProtocolMapping) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.timer != nil {
		// interval 中: trailing 発火フラグをセット
		l.pending = true
		return
	}
	// Leading edge: 即座に発火
	go l.emitFn()
	l.pending = false
	l.timer = time.AfterFunc(l.interval, l.onTimer)
}

// onTimer はタイマー満了時に呼ばれる。pending があれば発火してタイマーを再起動する。
func (l *variableChangeListener) onTimer() {
	l.mu.Lock()
	needsFire := l.pending
	l.pending = false
	if needsFire {
		// 変更が続いているのでタイマーを再起動して定間隔を維持
		l.timer = time.AfterFunc(l.interval, l.onTimer)
	} else {
		// 変更が止まったのでタイマーを終了
		l.timer = nil
	}
	l.mu.Unlock()
	if needsFire {
		l.emitFn()
	}
}

// latestSender は、一覧の知らせ（サーバー・変数・スクリプト）を 1 つずつ順に送り、最後に送るものがいちばん新しい状態になるようにする。
//
// 以前は、変わるたびに別々のゴルーチンが「その時点の一覧を読んで送る」をしていたので、送る順が入れ替わり、
// 古い一覧（変数を消した直後の空の一覧など）が最後に届いて、画面がそのまま残ることがあった（e2e が CI でときどき落ちた）。
// request は待たない。送っている間に頼まれたら、送り終わってから、その時点の一覧でもう 1 回送る
type latestSender struct {
	mu      sync.Mutex
	running bool
	dirty   bool
}

// request は、send（その時点の一覧を読んで送る）を頼む
func (l *latestSender) request(send func()) {
	l.mu.Lock()
	l.dirty = true
	if l.running {
		l.mu.Unlock()
		return
	}
	l.running = true
	l.mu.Unlock()
	go func() {
		for {
			l.mu.Lock()
			if !l.dirty {
				l.running = false
				l.mu.Unlock()
				return
			}
			l.dirty = false
			l.mu.Unlock()
			send()
		}
	}()
}
