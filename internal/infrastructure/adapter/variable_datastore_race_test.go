package adapter

import (
	"strings"
	"sync"
	"testing"

	"karakuri/internal/domain/variable"
)

// レジスタへの書き込みと変数への書き込みが同時に起きても、終わったあとにレジスタと変数が食い違わない（#154 HC17）。
// 以前は、レジスタから読んだ値で変数を更新する間に変数への書き込みが割り込むと、食い違ったまま残った（300 回に 1 回ほど）
func TestVariableBackedDataStore_ConcurrentWritesStayConsistent(t *testing.T) {
	adapter, inner, varStore := setupAdapter("test")
	v, err := varStore.CreateVariable("X", variable.TypeINT, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := varStore.SetMappings(v.ID, []variable.ProtocolMapping{
		{ProtocolType: "test", MemoryArea: "holding", Address: 10},
	}); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2000; i++ {
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = adapter.WriteWord("holding", 10, uint16(1000+i))
		}()
		go func() {
			defer wg.Done()
			_ = varStore.UpdateValue(v.ID, int16(-1000-i))
		}()
		wg.Wait()

		reg, _ := inner.ReadWord("holding", 10)
		got, _ := varStore.GetVariable(v.ID)
		if int16(reg) != got.Value.(int16) {
			t.Fatalf("回 %d: レジスタ %d と変数 %v が食い違ったまま", i, int16(reg), got.Value)
		}
	}
}

// 長さを指定しない STRING は STRING[80]（40 ワード）として扱い、長い文字列でも、隣のレジスタを上書きしない（#154 HC14）
func TestVariableBackedDataStore_PlainStringStaysInItsWords(t *testing.T) {
	_, inner, varStore := setupAdapter("test")
	s, err := varStore.CreateVariable("S", variable.TypeSTRING, nil)
	if err != nil {
		t.Fatal(err)
	}
	n, err := varStore.CreateVariable("N", variable.TypeINT, int16(1234))
	if err != nil {
		t.Fatal(err)
	}
	_ = varStore.SetMappings(n.ID, []variable.ProtocolMapping{{ProtocolType: "test", MemoryArea: "holding", Address: 40}})
	_ = varStore.SetMappings(s.ID, []variable.ProtocolMapping{{ProtocolType: "test", MemoryArea: "holding", Address: 0}})

	if err := varStore.UpdateValue(s.ID, strings.Repeat("a", 200)); err != nil {
		t.Fatal(err)
	}
	if reg, _ := inner.ReadWord("holding", 40); reg != 1234 {
		t.Errorf("隣の変数のレジスタが %d に書き換わった（1234 のはず）", reg)
	}
	got, _ := varStore.GetVariable(s.ID)
	if got.Value != strings.Repeat("a", 80) {
		t.Errorf("値 %q（80 バイトに切るはず）", got.Value)
	}
	if reg, _ := inner.ReadWord("holding", 0); reg != 0x6161 {
		t.Errorf("先頭のワード 0x%04X（0x6161 のはず）", reg)
	}
}
