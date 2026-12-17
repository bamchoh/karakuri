package protocol

import (
	"context"
	"errors"
)

// ProtocolType はプロトコルの種類を表す。
// 具体的な値（"modbus-tcp", "opcua" 等）は各プロトコルの実装が定義し、ホストは値の意味を持たない。
type ProtocolType string

// ServerStatus はサーバーの状態を表す
type ServerStatus int

const (
	StatusStopped ServerStatus = iota
	StatusRunning
	StatusError
)

func (s ServerStatus) String() string {
	switch s {
	case StatusStopped:
		return "Stopped"
	case StatusRunning:
		return "Running"
	case StatusError:
		return "Error"
	default:
		return "Unknown"
	}
}

// ProtocolConfig はプロトコル設定の共通インターフェース
type ProtocolConfig interface {
	// ProtocolType はプロトコルの種類を返す
	ProtocolType() ProtocolType
	// Variant はバリアント名を返す（例: "tcp", "rtu"）
	Variant() string
	// Validate は設定を検証する
	Validate() error
	// Clone は設定のコピーを作成する
	Clone() ProtocolConfig
}

// ProtocolServer はプロトコルサーバーの共通インターフェース
type ProtocolServer interface {
	// Start はサーバーを起動する
	Start(ctx context.Context) error
	// Stop はサーバーを停止する
	Stop() error
	// Status はサーバーの状態を返す
	Status() ServerStatus
	// ProtocolType はプロトコルの種類を返す
	ProtocolType() ProtocolType
	// Config は現在の設定を返す
	Config() ProtocolConfig
	// UpdateConfig は設定を更新する（停止中のみ）
	UpdateConfig(config ProtocolConfig) error
}

// ConfigVariant は設定バリアントの情報
type ConfigVariant struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

// ServerFactory はプロトコルサーバーを作成するファクトリーインターフェース(プロトコルの実装者が実装すること)
type ServerFactory interface {
	// ProtocolType はファクトリーが作成するプロトコルの種類を返す
	ProtocolType() ProtocolType
	// DisplayName はプロトコルの表示名を返す
	DisplayName() string
	// CreateServer はサーバーを作成する
	CreateServer(config ProtocolConfig, store DataStore) (ProtocolServer, error)
	// CreateDataStore はプロトコル用のデータストアを作成する
	CreateDataStore() DataStore
	// ConfigVariants は利用可能な設定バリアントを返す
	ConfigVariants() []ConfigVariant
	// CreateConfigFromVariant は指定バリアントの設定を作成する
	CreateConfigFromVariant(variantID string) ProtocolConfig
	// GetConfigFields は指定バリアントの設定フィールドを返す
	GetConfigFields(variantID string) []ConfigField
	// GetProtocolCapabilities はプロトコルの機能情報を返す
	GetProtocolCapabilities() ProtocolCapabilities
	// ConfigToMap は設定をmapに変換する
	ConfigToMap(config ProtocolConfig) map[string]interface{}
	// MapToConfig はmapから設定を作成する
	MapToConfig(variantID string, settings map[string]interface{}) (ProtocolConfig, error)
}

// DataStore は、プロトコルが持つレジスタ（メモリエリア）を読み書きするインターフェース。
//
// どのエリアも、ビットでもワードでも読み書きできる（できないエリアはエラーを返す）:
//   - ワードのエリアをビットで読み書きするときの address は、ビットの番号（ワード × 16 + ビット）
//   - ビットのエリアをワードで読み書きするときは、address のビットから 16 点ずつを 1 ワードにする（最初の点がビット 0）
//
// ホスト（変数との同期・範囲の確かめ）も、この決まりで範囲を数える
type DataStore interface {
	GetAreas() []MemoryArea
	ReadBit(area string, address uint32) (bool, error)
	WriteBit(area string, address uint32, value bool) error
	ReadBits(area string, address uint32, count uint16) ([]bool, error)
	WriteBits(area string, address uint32, values []bool) error
	ReadWord(area string, address uint32) (uint16, error)
	WriteWord(area string, address uint32, value uint16) error
	ReadWords(area string, address uint32, count uint16) ([]uint16, error)
	WriteWords(area string, address uint32, values []uint16) error
}

// MemoryArea はメモリエリアの定義
type MemoryArea struct {
	ID             string `json:"id"`
	DisplayName    string `json:"displayName"`
	IsBit          bool   `json:"isBit"`
	Size           uint32 `json:"size"`
	ReadOnly       bool   `json:"readOnly"`
	ByteAddressing bool   `json:"byteAddressing"` // trueの場合、アドレスをバイトベースで表示
	OneOrigin      bool   `json:"oneOrigin"`      // trueの場合、UIでのアドレス表示を1オリジンにする
	ShortName      string `json:"shortName"`      // マッピング一覧などに表示する短い名前（空なら ID を使う）
	// BitsOf は、このエリアが、別のワードのエリアと同じメモリをビットごとに見たものであるとき、そのワードのエリアの ID。
	// アドレスは「ワード × 16 + ビット」。IsBit が true のエリアにだけ指定する。
	// ホストは、片方に書かれたら、もう片方にマッピングした変数にも反映する。
	// 画面は、アドレスを「ワード.ビット」（100.05）の形で表示する
	BitsOf string `json:"bitsOf,omitempty"`
	// HexAddress が true なら、画面でアドレスを 16 進で表示・入力する（三菱の X・Y・B・W など、番号を 16 進で書くデバイス）。
	// 内部のアドレスは、ほかのエリアと同じ 0 始まりの番号
	HexAddress bool `json:"hexAddress,omitempty"`
}

// ConfigField は設定フィールドの定義
type ConfigField struct {
	Name        string          `json:"name"`
	Label       string          `json:"label"`
	Description string          `json:"description,omitempty"` // 設定項目の説明文
	Type        string          `json:"type"`                  // "text", "number", "select"
	Required    bool            `json:"required"`
	Default     interface{}     `json:"default"`
	Options     []FieldOption   `json:"options,omitempty"`
	Min         *int            `json:"min,omitempty"`
	Max         *int            `json:"max,omitempty"`
	Condition   *FieldCondition `json:"condition,omitempty"` // 表示条件
	Category    string          `json:"category,omitempty"`  // カテゴリ名（空の場合はカテゴリなし）
	// Browse は、クライアントの入力項目で、値を機器のアドレスの一覧（BrowsableClient）から選べることを示す。
	// BrowseValues なら値を持つアドレス（BrowseEntry.Selectable）だけ、BrowseAll ならどのアドレスも選べる。空なら選べない。
	// "textarea" の項目は選んだものを 1 行ずつ足し、ほかの項目は選んだ 1 つで置き換える
	Browse string `json:"browse,omitempty"`
	// Columns は、Type が "rows"（行を足せる表）の項目の列。値は行の並び（[]map[string]interface{}。キーは列の Name）。
	// 列には "text" / "number" / "select" を使う。Default は行の並び（空なら、列の既定値で 1 行）。Max は行の数の上限
	Columns []ConfigField `json:"columns,omitempty"`
}

// ConfigField.Browse の値
const (
	BrowseValues = "values"
	BrowseAll    = "all"
)

// FieldOption はセレクトフィールドのオプション
type FieldOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// FieldCondition はフィールドの表示条件
type FieldCondition struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

// ProtocolCapabilities はプロトコルの機能情報
type ProtocolCapabilities struct {
	SupportsUnitID         bool `json:"supportsUnitId"`
	UnitIDMin              int  `json:"unitIdMin,omitempty"`
	UnitIDMax              int  `json:"unitIdMax,omitempty"`
	SupportsNodePublishing bool `json:"supportsNodePublishing"` // OPC UA, MQTT 等のノードベースプロトコル向け汎用フラグ
}

// NodePublishingInfo はノード公開設定を持つ変数の情報（プロトコル非依存）
type NodePublishingInfo struct {
	VariableID   string
	VariableName string
	DataType     string // "INT", "REAL", "STRING[20]" 等のプリミティブ文字列表現
	AccessMode   string // "read" | "write" | "readwrite"
}

// StructFieldInfo は OPC UA ノードツリー構築用の構造体フィールド情報
type StructFieldInfo struct {
	Name     string
	DataType string
}

// VariableStoreAccessor はプロトコルが VariableStore にアクセスするための汎用インターフェース。
// ノード公開型のプロトコル（OPC UA など）が使う。実装は adapter.NewVariableStoreAccessor。
type VariableStoreAccessor interface {
	GetEnabledNodePublishings(protocolType string) []NodePublishingInfo
	ReadVariableValue(variableID string) (interface{}, error)
	WriteVariableValue(variableID string, value interface{}) error
	// WriteVariableFieldValue は変数の特定フィールド/要素のみをアトミックに更新する。
	// fieldPath は外部インデックス（表示ベース）のパス文字列
	// 例: "motor.speed", "items[1]"（ARRAY[1..10] の場合）, "items[2].name"
	WriteVariableFieldValue(variableID string, fieldPath string, value interface{}) error
	// GetStructFields は指定した構造体型のフィールド一覧を返す（子ノードブラウズ・サブスクリプション用）
	GetStructFields(typeName string) []StructFieldInfo
}

// ErrValueOutOfRange は、VariableStoreAccessor の書き込みが、値が型に収まらないために断られたとき
// （errors.Is で見分ける）。型の違いなどのほかの理由とは分ける（OPC UA は BadOutOfRange を返す。#154 PS7）
var ErrValueOutOfRange = errors.New("値が型の範囲の外です")

// VariableStoreInjector は VariableStoreAccessor の遅延注入を受け付ける ServerFactory 用インターフェース。
// init() で登録した後、AddServer 時に PLCService から注入される。
type VariableStoreInjector interface {
	InjectVariableStore(accessor VariableStoreAccessor)
}

// NodePublishingAware はノード公開設定変更通知を受け付ける ProtocolServer 用インターフェース
type NodePublishingAware interface {
	OnNodePublishingUpdated()
}

// UnitIDConfigurable は UnitID ごとの応答有効・無効を設定できる ProtocolServer 用インターフェース。
// ProtocolCapabilities.SupportsUnitID: true のプロトコルで利用される。
type UnitIDConfigurable interface {
	GetDisabledUnitIDs() []uint8
	SetUnitIdEnabled(unitId uint8, enabled bool)
	SetDisabledUnitIDs(ids []uint8)
}

// NodeAddressResolver は公開変数のノードアドレス（OPC UA なら NodeID 文字列）を返す ProtocolServer 用インターフェース。
// アドレスの書式はプロトコルが決める。サーバー停止中でも設定から計算できる範囲で返す。
type NodeAddressResolver interface {
	// NodeAddresses は変数 ID -> ノードアドレスを返す（アドレスを持たない変数は含めない）
	NodeAddresses(variables []NodeVariable) map[string]NodeAddress
}

// NodeAddress は公開変数のノードアドレス
type NodeAddress struct {
	Address string
	// Error は空でなければ、この変数をそのプロトコルで公開できない理由（アドレスの衝突など）。
	// ホストは公開設定の保存・変数名の変更を拒否し、UI に表示する。
	Error string
}

// NodeVariable はノードアドレスを求める変数
type NodeVariable struct {
	ID   string
	Name string
}

// AddressParser は、利用者が書くアドレスの文字（三菱なら "D10.3"・"X1F"、オムロンなら "CIO 100.05"・"D100"、
// Modbus なら "40001"）を、DataStore のエリアとアドレスに直す（ServerFactory が実装する。書き方はプロトコルが決める）。
// HTTP API のメモリの読み書きで、エリアと 0 始まりの番号の代わりに使える
type AddressParser interface {
	ParseAddress(text string) (DeviceAddress, error)
}

// DeviceAddress は、AddressParser が読んだアドレス
type DeviceAddress struct {
	Area    string // DataStore のエリアの ID
	Address uint32 // 0 始まり。Bit が true なら、ビットの番号（ワードのエリアなら ワード × 16 + ビット）
	Bit     bool   // ビットを指している（ビットのデバイス、または「ワード.ビット」）
}
