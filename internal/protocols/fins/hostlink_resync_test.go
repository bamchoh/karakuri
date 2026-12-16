package fins

import "testing"

// 途中で切れたフレームのあとに、正しいフレームが届いたら、正しいフレームに応答する（#154 PS2）。
// 以前は最初の '@' から CR までを 1 つのフレームとして読み、FCS の誤り（13）を返した
func TestHostLink_ServerAnswersRetryAfterTruncatedFrame(t *testing.T) {
	p := startHostLinkPair(t, 0, nil)
	if err := p.store.WriteWord(AreaHR, 7, 0x0005); err != nil {
		t.Fatal(err)
	}
	truncated := exampleHostLinkCommand[:12]
	if got := rawExchange(t, p.line, truncated+exampleHostLinkCommand); got != exampleHostLinkResponse {
		t.Errorf("応答 %q, want %q", got, exampleHostLinkResponse)
	}
}
