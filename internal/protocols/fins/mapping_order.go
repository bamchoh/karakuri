package fins

import "karakuri/internal/domain/protocol"

// mappingOrder は、変数をマッピングするときの並びの既定（#154 PCP2）。
//
// オムロンの CS / CJ は、2 ワードの値（DINT・REAL）を、下位ワードを小さいアドレスに置く。
// 文字列は、先の文字を上位バイトに置く（D0 = 0x4142 が "AB"）
var mappingOrder = protocol.MappingOrder{Endianness: "little", ByteOrder: "big"}

func (f *Factory) DefaultMappingOrder() protocol.MappingOrder         { return mappingOrder }
func (f *HostLinkFactory) DefaultMappingOrder() protocol.MappingOrder { return mappingOrder }
func (f *ClientFactory) DefaultMappingOrder() protocol.MappingOrder   { return mappingOrder }
