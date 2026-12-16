package slmp

import "karakuri/internal/domain/protocol"

// mappingOrder は、変数をマッピングするときの並びの既定（#154 PCP1・PCP2）。
//
// MELSEC は、2 ワードの値（DINT・REAL）を、下位ワードを小さいデバイス番号に置く。
// 文字列は、先の文字を下位バイトに置く（D0 = 0x4241 が "AB"）
var mappingOrder = protocol.MappingOrder{Endianness: "little", ByteOrder: "little"}

func (f *Factory) DefaultMappingOrder() protocol.MappingOrder         { return mappingOrder }
func (f *MCSerialFactory) DefaultMappingOrder() protocol.MappingOrder { return mappingOrder }
func (f *ClientFactory) DefaultMappingOrder() protocol.MappingOrder   { return mappingOrder }
