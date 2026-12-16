package protocol

// MappingOrder は、変数をこのプロトコルのアドレスにマッピングするときの、並びの既定
//
// 値は "big"（上位が先）か "little"（下位が先）。空は "big" と同じ
type MappingOrder struct {
	// Endianness は、2 ワード以上の数値（DINT・REAL など）のワードの並び
	Endianness string
	// ByteOrder は、STRING の 1 ワードの中の文字の並び（"little" なら、先の文字が下位バイト）
	ByteOrder string
}

// MappingOrderProvider は、マッピングの並びの既定を持つプロトコルが、サーバーのファクトリーか
// クライアントのファクトリーに実装する。
//
// 画面は、新しく足すマッピングにこの既定を入れる。HTTP API で並びを省いたときも、この既定にする。
// 実装しなければ、どちらも上位が先（Modbus の慣習）。PLC の慣習に合わせる（オムロン・三菱は、下位ワードが先）
type MappingOrderProvider interface {
	DefaultMappingOrder() MappingOrder
}
