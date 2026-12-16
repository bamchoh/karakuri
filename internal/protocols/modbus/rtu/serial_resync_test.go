package rtu

import (
	"bytes"
	"log"
	"strings"
	"sync"
	"testing"
	"time"
)

// 途中で切れたフレームのあとに、正しいフレームが届いたら、正しいフレームに応答する（#154 PS2）。
// 以前は切れたフレームにつなげて読み、LRC が合わないので応答しなかった
func TestASCIIServer_AnswersRetryAfterTruncatedFrame(t *testing.T) {
	_, line := startASCII(t, newMemHandler())
	p := line.port(t)

	good := BuildASCIIFrame(unhex(t, "01 06 00 10 12 34"))
	p.feed(append(append([]byte(nil), good[:7]...), good...))
	expectASCIIResponse(t, p, "01 06 00 10 12 34")
}

// 文字と文字の間が 1 秒より短ければ、フレーム全体に 1 秒以上かかっても応答する（遅い回線の長いフレーム。#154 PS3）
func TestASCIIServer_SlowFrameWithinCharacterTimeout(t *testing.T) {
	_, line := startASCII(t, newMemHandler())
	p := line.port(t)

	frame := BuildASCIIFrame(unhex(t, "01 06 00 10 12 34"))
	start := time.Now()
	for _, b := range frame {
		p.feed([]byte{b})
		time.Sleep(80 * time.Millisecond)
	}
	if time.Since(start) < 1100*time.Millisecond {
		t.Fatalf("フレームを送るのに %v しかかからなかった（1 秒を超えるはず）", time.Since(start))
	}
	expectASCIIResponse(t, p, "01 06 00 10 12 34")
}

// syncBuffer は、ログを受け取る（ログはサーバーのゴルーチンから書かれる）
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func captureLog(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	prev := log.Writer()
	log.SetOutput(buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return buf
}

// 読めないフレームが続いても、ログは起き始めたときと戻ったときの 1 行ずつ（#154 PS4）。
// 以前は 1 つずつ出して、ボーレートが違うとアプリ全体のログが埋まった
func TestRTUServer_BadFramesLogOnce(t *testing.T) {
	logs := captureLog(t)
	_, line := startRTU(t, 115200, newMemHandler())
	p := line.port(t)

	// RTU のフレームは、バイトが届かなくなったところで区切る（読み取りのタイムアウトは 100ms）ので、間を空けて送る
	for i := 0; i < 5; i++ {
		p.feed([]byte{0x01, 0x99}) // CRC のないフレーム
		time.Sleep(200 * time.Millisecond)
	}
	p.feed(rtuFrame(t, "01 06 00 10 12 34"))
	expectRTUResponse(t, p, "01 06 00 10 12 34")

	got := logs.String()
	if n := strings.Count(got, "読めないフレーム"); n != 1 {
		t.Errorf("読めないフレームのログが %d 行（1 行のはず）:\n%s", n, got)
	}
	if !strings.Contains(got, "読めるフレームが届くようになりました（その間に読めなかったフレーム: 5 個）") {
		t.Errorf("戻ったときのログがない:\n%s", got)
	}
}

func TestASCIIServer_BadFramesLogOnce(t *testing.T) {
	logs := captureLog(t)
	_, line := startASCII(t, newMemHandler())
	p := line.port(t)

	broken := BuildASCIIFrame(unhex(t, "01 03 00 00 00 01"))
	broken[3] = 'F' // LRC が合わない
	for i := 0; i < 5; i++ {
		p.feed(broken)
	}
	p.expectNoWrite(t, 100*time.Millisecond)
	if n := strings.Count(logs.String(), "読めないフレーム"); n != 1 {
		t.Errorf("読めないフレームのログが %d 行（1 行のはず）:\n%s", n, logs.String())
	}
}
