package variable

// Variable は中央変数ストアの変数エンティティ
type Variable struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	DataType DataType    `json:"dataType"`
	Value    interface{} `json:"value"`
}

// ProtocolMapping は変数の1プロトコルへのアドレスマッピング
type ProtocolMapping struct {
	ProtocolType string `json:"protocolType"` // "modbus", "fins" 等
	MemoryArea   string `json:"memoryArea"`   // "holdingRegisters", "DM" 等
	Address      uint32 `json:"address"`
	Endianness   string `json:"endianness"` // ワードの並び: "big"（上位ワードが先）/ "little"（下位ワードが先）
	// ByteOrder は、STRING の 1 ワードの中の文字の並び: "big" か空（先の文字が上位バイト）/ "little"（先の文字が下位バイト。MELSEC など）。
	// 空は "big" と同じ（項目を足す前に保存したマッピングは、それまでどおり上位バイトが先）
	ByteOrder string `json:"byteOrder,omitempty"`
}

// Big / Little は、並び（ProtocolMapping.Endianness・ByteOrder）の値
const (
	Big    = "big"
	Little = "little"
)

// Order は、値とワード列を行き来するときの並び（マッピングごと）
type Order struct {
	Endianness string // ワードの並び（2 ワード以上の数値・時間）。Little なら下位ワードが先、それ以外は上位ワードが先
	ByteOrder  string // STRING の 1 ワードの中の文字の並び。Little なら先の文字が下位バイト、それ以外は上位バイト
}

// Order は、このマッピングの並びを返す
func (m ProtocolMapping) Order() Order {
	return Order{Endianness: m.Endianness, ByteOrder: m.ByteOrder}
}

// Clone は変数のコピーを作成する
func (v *Variable) Clone() *Variable {
	return &Variable{
		ID:       v.ID,
		Name:     v.Name,
		DataType: v.DataType,
		Value:    v.Value,
	}
}
