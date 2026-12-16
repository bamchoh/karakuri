package adapter

import (
	"karakuri/internal/domain/variable"
)

// 変数の値 ↔ ワード列の変換。サーバーのレジスタとの同期（VariableBackedDataStore）と、
// 外部の機器との同期（DeviceSync）で共通に使う。

// encodeVariableWords は変数の値を、マッピング先に書くワード列にする
func encodeVariableWords(varStore *variable.VariableStore, v *variable.Variable, order variable.Order) ([]uint16, bool) {
	words := variable.EncodeWords(v.Value, v.DataType, order, varStore.TypeResolver())
	return words, words != nil
}

// decodeVariableWords はマッピング先から読んだワード列を、変数の値にする
func decodeVariableWords(varStore *variable.VariableStore, v *variable.Variable, words []uint16, order variable.Order) (interface{}, bool) {
	value, err := variable.DecodeWords(words, v.DataType, order, varStore.TypeResolver())
	return value, err == nil
}
