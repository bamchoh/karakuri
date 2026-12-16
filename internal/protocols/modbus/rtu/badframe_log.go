package rtu

import "log"

// badFrameLog は、読めないフレームのログを、起き始めたときと戻ったときだけ出す。
// ボーレート・パリティが相手と違うと、届くフレームがすべて読めないので、1 つずつ出すとアプリ全体のログが埋まる（#154 PS4）。
// サーバーの読み取りのゴルーチンだけが使う（ロックは持たない）
type badFrameLog struct {
	name  string // ログの出どころ（"Modbus RTU" など）
	count int    // 続けて読めなかったフレームの数（0 なら、いまは読めている）
}

// bad は、読めないフレームを受け取ったときに呼ぶ
func (l *badFrameLog) bad(err error) {
	if l.count == 0 {
		log.Printf("[%s] 読めないフレームを受け取りました（%v）。ボーレート・パリティなどの設定が相手と合っているかを確かめてください。読めるフレームが届くまで、このログは出しません", l.name, err)
	}
	l.count++
}

// good は、読めるフレームを受け取ったときに呼ぶ
func (l *badFrameLog) good() {
	if l.count > 0 {
		log.Printf("[%s] 読めるフレームが届くようになりました（その間に読めなかったフレーム: %d 個）", l.name, l.count)
		l.count = 0
	}
}
