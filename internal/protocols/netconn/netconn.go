// Package netconn は、TCP でつなぐクライアントが共通に使う部品（プロトコルをまたいで使うもの）。
package netconn

import (
	"errors"
	"net"
	"os"
	"time"
)

// Stale は、要求を送っていない間の TCP の接続を、もう使えない（相手が閉じた・余計なデータが届いている）かどうか調べる。
// 相手のサーバーを止めると、こちらは次に送るまで気づかず、画面に「接続中」と出続けたため（#154 U17）。
//
// 要求を送っていないとき（応答を待っていないとき）だけ呼ぶ。1 バイトを読んでみるので、届いていたデータは失われる。
// 送っていない間に届くデータは、前の要求（タイムアウトしたもの）への遅れた応答なので、そのときは接続を閉じてつなぎ直すとよい。
// TCP でない接続（UDP）は、相手が閉じたかを知る手段がないので、いつも false
func Stale(conn net.Conn) bool {
	if _, ok := conn.(*net.TCPConn); !ok {
		return false
	}
	_ = conn.SetReadDeadline(time.Now().Add(time.Millisecond))
	var b [1]byte
	n, err := conn.Read(b[:])
	if n > 0 {
		return true
	}
	if err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return false
	}
	return true // EOF（相手が閉じた）・接続のリセットなど
}
