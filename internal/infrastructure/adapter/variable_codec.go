package adapter

import (
	"karakuri/internal/domain/variable"
)

// 変数の値 ↔ ワード列の変換。サーバーのレジスタとの同期（VariableBackedDataStore）と、
// 外部の機器との同期（DeviceSync）で共通に使う。

// encodeVariableWords は変数の値を、マッピング先に書くワード列にする
func encodeVariableWords(varStore *variable.VariableStore, v *variable.Variable, endianness string) ([]uint16, bool) {
	words := variable.EncodeWords(v.Value, v.DataType, endianness, varStore.TypeResolver())
	return words, words != nil
}

// decodeVariableWords はマッピング先から読んだワード列を、変数の値にする
func decodeVariableWords(varStore *variable.VariableStore, v *variable.Variable, words []uint16, endianness string) (interface{}, bool) {
	value, err := variable.DecodeWords(words, v.DataType, endianness, varStore.TypeResolver())
	return value, err == nil
}
