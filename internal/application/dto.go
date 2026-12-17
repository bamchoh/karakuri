package application

// === プロトコルスキーマDTO ===

// ProtocolSchemaDTO はプロトコル設定スキーマ
type ProtocolSchemaDTO struct {
	ProtocolType string          `json:"protocolType"`
	DisplayName  string          `json:"displayName"`
	Variants     []VariantDTO    `json:"variants"`
	Capabilities CapabilitiesDTO `json:"capabilities"`
}

// VariantDTO はバリアント情報
type VariantDTO struct {
	ID          string     `json:"id"`
	DisplayName string     `json:"displayName"`
	Fields      []FieldDTO `json:"fields"`
}

// FieldDTO は設定フィールド情報
type FieldDTO struct {
	Name        string        `json:"name"`
	Label       string        `json:"label"`
	Description string        `json:"description,omitempty"` // 設定項目の説明文
	Type        string        `json:"type"`
	Required    bool          `json:"required"`
	Default     interface{}   `json:"default"`
	Options     []OptionDTO   `json:"options,omitempty"`
	Min         *int          `json:"min,omitempty"`
	Max         *int          `json:"max,omitempty"`
	ShowWhen    *ConditionDTO `json:"showWhen,omitempty"`
	Category    string        `json:"category,omitempty"` // カテゴリ名（空の場合はカテゴリなし）
	// クライアントの入力項目で、値を機器のアドレスの一覧から選べる（"values": 値を持つアドレスだけ / "all": どれでも。空なら選べない）
	Browse string `json:"browse,omitempty"`
	// "rows"（行を足せる表）の項目の列。値は行の並び（列の name をキーにしたオブジェクトの配列）
	Columns []FieldDTO `json:"columns,omitempty"`
}

// OptionDTO はセレクトフィールドのオプション
type OptionDTO struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// ConditionDTO はフィールドの表示条件
type ConditionDTO struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

// CapabilitiesDTO はプロトコルの機能情報
type CapabilitiesDTO struct {
	SupportsUnitID bool `json:"supportsUnitId"`
	UnitIDMin      int  `json:"unitIdMin,omitempty"`
	UnitIDMax      int  `json:"unitIdMax,omitempty"`
}

// === 汎用プロトコル設定DTO ===

// ProtocolConfigDTO は汎用プロトコル設定のDTO
type ProtocolConfigDTO struct {
	ProtocolType string                 `json:"protocolType"`
	Variant      string                 `json:"variant"`
	Settings     map[string]interface{} `json:"settings"`
}

// === プロトコル情報DTO ===

// ProtocolInfoDTO はプロトコル情報のDTO
type ProtocolInfoDTO struct {
	Type        string             `json:"type"`
	DisplayName string             `json:"displayName"`
	Variants    []ConfigVariantDTO `json:"variants"`
}

// ConfigVariantDTO は設定バリアント情報のDTO
type ConfigVariantDTO struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

// === メモリ操作DTO ===

// MemoryAreaDTO はメモリエリア情報のDTO
type MemoryAreaDTO struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	IsBit       bool   `json:"isBit"`
	Size        int    `json:"size"`
	ReadOnly    bool   `json:"readOnly"`
	OneOrigin   bool   `json:"oneOrigin"`
	ShortName   string `json:"shortName"`
	BitsOf      string `json:"bitsOf,omitempty"`     // 同じメモリを指すワードのエリアの ID（アドレスは「ワード.ビット」で表示する）
	HexAddress  bool   `json:"hexAddress,omitempty"` // アドレスを 16 進で表示・入力する
}

// === UnitID設定DTO ===

// UnitIDSettingsDTO はUnitID設定のDTO
type UnitIDSettingsDTO struct {
	Min         int   `json:"min"`
	Max         int   `json:"max"`
	DisabledIDs []int `json:"disabledIds"`
}

// === スクリプトDTO ===

// ConsoleLogDTO はコンソールログの1エントリのDTO
type ConsoleLogDTO struct {
	ScriptID   string `json:"scriptId"`
	ScriptName string `json:"scriptName"`
	Level      string `json:"level"` // "log" | "warn" | "error"
	Message    string `json:"message"`
	At         int64  `json:"at"` // Unix ミリ秒
}

// ScriptDTO はスクリプトのDTO
type ScriptDTO struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Code       string `json:"code"`
	IntervalMs int    `json:"intervalMs"`
	IsRunning  bool   `json:"isRunning"`
	// Error は、実行中のスクリプトの直前の実行のエラー（成功した・止まっているなら空）
	Error string `json:"error,omitempty"`
	Order int    `json:"order"`
}

// IntervalPresetDTO は周期プリセットのDTO
type IntervalPresetDTO struct {
	Label string `json:"label"`
	Ms    int    `json:"ms"`
}

// === サーバーインスタンスDTO ===

// ServerInstanceDTO はサーバーインスタンス一覧表示用
type ServerInstanceDTO struct {
	ProtocolType           string `json:"protocolType"`
	DisplayName            string `json:"displayName"`
	Variant                string `json:"variant"`
	Status                 string `json:"status"` // "Running" | "Stopped" | "Error"
	SupportsNodePublishing bool   `json:"supportsNodePublishing"`
	SupportsCertificates   bool   `json:"supportsCertificates"` // 証明書のストアを持つ（protocol.CertificateManager）
}

// ServerConfigDTO は特定サーバーの設定
type ServerConfigDTO struct {
	ProtocolType string                 `json:"protocolType"`
	Variant      string                 `json:"variant"`
	Settings     map[string]interface{} `json:"settings"`
}

// ServerSnapshotDTO は Export/Import 用の単一サーバースナップショット
type ServerSnapshotDTO struct {
	ProtocolType   string                 `json:"protocolType"`
	Variant        string                 `json:"variant"`
	Settings       map[string]interface{} `json:"settings"`
	UnitIDSettings *UnitIDSettingsDTO     `json:"unitIdSettings,omitempty"`
}

// === モニタリングDTO ===

// MonitoringItemDTO はモニタリング項目のDTO
type MonitoringItemDTO struct {
	ID            string `json:"id"`
	Order         int    `json:"order"`
	ProtocolType  string `json:"protocolType"`
	MemoryArea    string `json:"memoryArea"`
	Address       int    `json:"address"`
	BitWidth      int    `json:"bitWidth"`
	Endianness    string `json:"endianness"`
	DisplayFormat string `json:"displayFormat"`

	// レジスタ以外の項目（Kind が空ならレジスタで、上の項目を使う）。
	// Kind: "variable"（変数。VariableID と、フィールド・要素なら FieldPath）/
	// "subscription"（接続先のサブスクリプションの監視項目）/ "poll"（接続先のポーリングの読み取り項目）。
	// 接続先の項目は、ClientID と項目の要約（Summary）で指す（項目の ID は、プロジェクトを読み込むと変わるため）
	Kind       string `json:"kind,omitempty"`
	VariableID string `json:"variableId,omitempty"`
	FieldPath  string `json:"fieldPath,omitempty"`
	ClientID   string `json:"clientId,omitempty"`
	Summary    string `json:"summary,omitempty"`
}

// MonitoringValueRowDTO は、モニタリングの値の中身の 1 行（構造体のフィールド・配列の要素・接続先の値の 1 つ）
type MonitoringValueRowDTO struct {
	// 変数の先頭からのパス（"motor.speed"、"[1]"。添字は宣言どおり）。書き込みに使う。接続先の値では空
	Path  string `json:"path,omitempty"`
	Label string `json:"label"` // この行の名前（フィールド名、"[1]"、接続先の値のラベル）
	Depth int    `json:"depth"` // 字下げの深さ（項目の直下が 1）
	Text  string `json:"text"`  // 表示する値（Composite なら空）
	// 変数の値そのもの（数値・真偽・文字列なら、画面から書ける）
	Value interface{} `json:"value,omitempty"`
	// 変数の行の型（"INT"、"STRING[8]"）。画面の書き込みダイアログが、入れられる範囲を出すのに使う。接続先の値では空
	DataType string `json:"dataType,omitempty"`
	// この行は構造体か配列で、中身が下の行に続く
	Composite bool `json:"composite,omitempty"`
	// 上限を超えて出さなかった行があることを知らせる行（Label に「あと N 行」）
	More bool `json:"more,omitempty"`
}

// モニタリング項目の種類（MonitoringItemDTO.Kind。空はレジスタ）
const (
	MonitoringKindVariable     = "variable"
	MonitoringKindSubscription = "subscription"
	MonitoringKindPoll         = "poll"
)

// MonitoringValueDTO は、レジスタ以外のモニタリング項目のいまの値（レジスタの値は、画面がメモリを読んで作る）
type MonitoringValueDTO struct {
	ID     string `json:"id"`     // モニタリング項目の ID
	Source string `json:"source"` // 出どころ（「変数」「接続先: 名前」）
	Label  string `json:"label"`  // 名前（変数名 + パス、監視項目の要約）
	Text   string `json:"text"`   // 表示する値（まだ値がなければ空。中身を Rows で返すときも空）
	// 中身がいくつもある値（構造体・配列の変数、値をいくつも返す接続先の項目）の、中身の 1 つずつ。
	// 画面は、項目の行の下に、字下げして並べる
	Rows []MonitoringValueRowDTO `json:"rows,omitempty"`
	// 変数の値そのもの（LINT / ULINT は文字列）。数値・真偽・文字列なら、画面から書ける
	Value interface{} `json:"value,omitempty"`
	// 変数の項目の型（フィールド・要素を指すなら、その型）。接続先の値では空
	DataType string `json:"dataType,omitempty"`
	// "ok" / "stale"（値は最後に届いたもの。監視・ポーリングが止まっている・失敗している）/ "error"（指しているものがない）
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
}

// MonitoringConfigDTO はモニタリング設定全体のDTO
type MonitoringConfigDTO struct {
	Version int                  `json:"version"`
	Items   []*MonitoringItemDTO `json:"items"`
}

// === 変数DTO ===

// NodePublishingDTO はノード公開設定のDTO（プロトコル非依存）
type NodePublishingDTO struct {
	ProtocolType string `json:"protocolType"`
	Enabled      bool   `json:"enabled"`
	AccessMode   string `json:"accessMode"` // "read" | "write" | "readwrite"
}

// NodePublishingUpdateDTO は、まとめて保存する公開設定の 1 つ（UpdateVariableNodePublishings）
type NodePublishingUpdateDTO struct {
	VariableID string `json:"variableId"`
	Enabled    bool   `json:"enabled"`
	AccessMode string `json:"accessMode"`
}

// NodeAddressDTO は公開変数のノードアドレス（OPC UA なら NodeID）
type NodeAddressDTO struct {
	VariableID string `json:"variableId"`
	Address    string `json:"address"`
	Error      string `json:"error"` // 空でなければ、この変数を公開できない理由
}

// VariableDTO は変数のDTO
type VariableDTO struct {
	ID              string               `json:"id"`
	Name            string               `json:"name"`
	DataType        string               `json:"dataType"`
	Value           interface{}          `json:"value"`
	Mappings        []ProtocolMappingDTO `json:"mappings,omitempty"`
	NodePublishings []NodePublishingDTO  `json:"nodePublishings,omitempty"`
}

// ProtocolMappingDTO はプロトコルマッピングのDTO
type ProtocolMappingDTO struct {
	ProtocolType string `json:"protocolType"`
	MemoryArea   string `json:"memoryArea"`
	Address      int    `json:"address"`
	Endianness   string `json:"endianness"`
	// ByteOrder は STRING の 1 ワードの中の文字の並び（"big" / "little"。空は "big" と同じ）
	ByteOrder string `json:"byteOrder,omitempty"`
}

// DataTypesDTO はデータ型一覧のDTO
type DataTypesDTO struct {
	Types       []DataTypeInfoDTO `json:"types"`
	StructTypes []StructTypeDTO   `json:"structTypes,omitempty"`
}

// StructFieldDTO は構造体フィールドのDTO
type StructFieldDTO struct {
	Name     string `json:"name"`
	DataType string `json:"dataType"`
	Offset   int    `json:"offset"`
}

// StructTypeDTO は構造体型定義のDTO
type StructTypeDTO struct {
	Name      string           `json:"name"`
	Fields    []StructFieldDTO `json:"fields"`
	WordCount int              `json:"wordCount"`
}

// DataTypeInfoDTO はデータ型情報のDTO
type DataTypeInfoDTO struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Description string `json:"description"`
	WordCount   int    `json:"wordCount"`
}

// === プロジェクトエクスポート/インポートDTO ===

// ProjectDataDTO はプロジェクト全体のエクスポート/インポート用DTO
type ProjectDataDTO struct {
	Servers         []ServerSnapshotDTO  `json:"servers,omitempty"`
	Scripts         []*ScriptDTO         `json:"scripts"`
	MonitoringItems []*MonitoringItemDTO `json:"monitoringItems,omitempty"`
	Variables       []*VariableDTO       `json:"variables,omitempty"`
	StructTypes     []StructTypeDTO      `json:"structTypes,omitempty"`
	Clients         []ClientSnapshotDTO  `json:"clients,omitempty"` // 外部の機器への接続先
}
