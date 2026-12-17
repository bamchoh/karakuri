package application

// === クライアント（外部の機器へつなぐ側）の DTO ===

// ClientProtocolDTO はクライアントとして使えるプロトコル
type ClientProtocolDTO struct {
	ProtocolType     string             `json:"protocolType"`
	DisplayName      string             `json:"displayName"`
	ConnectionFields []FieldDTO         `json:"connectionFields"`
	Commands         []ClientCommandDTO `json:"commands"`
	// サブスクリプション（値の変化の通知）に対応しているか。対応していれば、監視項目を追加するときの入力項目
	SupportsSubscription bool       `json:"supportsSubscription"`
	MonitoredItemFields  []FieldDTO `json:"monitoredItemFields"`
	// 証明書のストアを持つか（protocol.CertificateManager。全部の接続先で共通）
	SupportsCertificates bool `json:"supportsCertificates"`
	// 16 進で入れるリクエストの説明と入力例（プロトコルが返さなければ空）
	RequestDescription string `json:"requestDescription"`
	RequestExample     string `json:"requestExample"`
}

// ClientCommandDTO は、項目を入れて組み立てられるコマンド（Modbus ならファンクションコード）
type ClientCommandDTO struct {
	ID          string     `json:"id"`
	DisplayName string     `json:"displayName"`
	Fields      []FieldDTO `json:"fields"`
	Pollable    bool       `json:"pollable"`   // ポーリング（周期的な読み取り）に使えるか
	WordValues  bool       `json:"wordValues"` // 読み取った値を bit / word でも返すか（値の表示形式を選べる）
}

// ClientDTO は接続先
type ClientDTO struct {
	ID           string                 `json:"id"`
	Name         string                 `json:"name"`
	ProtocolType string                 `json:"protocolType"`
	DisplayName  string                 `json:"displayName"`
	Settings     map[string]interface{} `json:"settings"`
	Connected    bool                   `json:"connected"`
	Polling      bool                   `json:"polling"`     // ポーリング中か
	Subscribing  bool                   `json:"subscribing"` // サブスクリプションで監視中か
}

// ClientCommandLogDTO は送ったコマンドの履歴の 1 件。バイト列は "03 00 0A" の形の 16 進
type ClientCommandLogDTO struct {
	Seq        int64                  `json:"seq"`
	ClientID   string                 `json:"clientId"`
	ClientName string                 `json:"clientName"`
	At         string                 `json:"at"`        // RFC 3339
	Request    string                 `json:"request"`   // 送るよう指定したリクエスト（Modbus なら PDU）
	Sent       string                 `json:"sent"`      // 実際に送ったバイト列（Modbus TCP なら MBAP ヘッダーを含む）
	Received   string                 `json:"received"`  // 受け取ったバイト列
	ElapsedMs  float64                `json:"elapsedMs"` // 送ってから応答まで
	Status     string                 `json:"status"`    // "ok" | "exception" | "timeout" | "error"
	Error      string                 `json:"error,omitempty"`
	Summary    string                 `json:"summary"`
	Values     []ClientResultValueDTO `json:"values"`
	// Label は、保存したコマンドを送ったときのコマンドの名前（直接送ったときは空）
	Label string `json:"label,omitempty"`
}

// ClientSavedCommandDTO は保存したコマンド。
// mode が "build" なら commandId / params から組み立てたもの、"hex" なら 16 進で入れたもの。
// どちらも request（16 進）を送る
type ClientSavedCommandDTO struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	Mode      string                 `json:"mode"` // "build" | "hex"
	CommandID string                 `json:"commandId,omitempty"`
	Params    map[string]interface{} `json:"params,omitempty"`
	Request   string                 `json:"request"`
	Summary   string                 `json:"summary"`
}

// ClientSavedCommandInputDTO は、コマンドを保存・変更するときの入力
type ClientSavedCommandInputDTO struct {
	Name      string                 `json:"name"`
	Mode      string                 `json:"mode"` // "build" | "hex"
	CommandID string                 `json:"commandId"`
	Params    map[string]interface{} `json:"params"`
	Request   string                 `json:"request"` // mode が "hex" のときに使う
}

// ClientResultValueDTO は応答の内容の 1 項目。読み取った値は bit / word にも元の値を入れる（画面で表示形式を変えるため）
type ClientResultValueDTO struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Bit   *bool  `json:"bit,omitempty"`
	Word  *int   `json:"word,omitempty"`
}

// ClientPollingDTO は接続先のポーリング（周期的な読み取り）の状態
type ClientPollingDTO struct {
	IntervalMs  int                 `json:"intervalMs"`
	Running     bool                `json:"running"`
	Cycles      int64               `json:"cycles"`      // 開始してから読み取りを回った回数
	LastCycleMs float64             `json:"lastCycleMs"` // 最後の 1 周にかかった時間（周期より長ければ、周期どおりに回れていない）
	Items       []ClientPollItemDTO `json:"items"`
	// 読み取りが続けて何回失敗したら、マッピングした変数を「通信エラー」にするか
	FailThreshold int `json:"failThreshold"`
	// マッピングした変数の数と、状態ごとの数（マッピングできないプロトコルなら nil）
	Mapping *ClientMappingSummaryDTO `json:"mapping,omitempty"`
	// 周期・項目の数・失敗の回数の上限（画面は、これで入力を確かめる。上限を画面とホストの 2 か所に書かない。#154 MD15）
	Limits ClientLimitsDTO `json:"limits"`
}

// ClientLimitsDTO は、ポーリング・サブスクリプションで指定できる値の範囲
type ClientLimitsDTO struct {
	MinIntervalMs int `json:"minIntervalMs"`
	MaxIntervalMs int `json:"maxIntervalMs"`
	MaxItems      int `json:"maxItems"`
	// 読み取りが続けて何回失敗したら「通信エラー」にするか（ポーリングだけ）
	MinFailThreshold int `json:"minFailThreshold,omitempty"`
	MaxFailThreshold int `json:"maxFailThreshold,omitempty"`
}

// ClientMappingSummaryDTO は接続先にマッピングした変数の状態のまとめ
type ClientMappingSummaryDTO struct {
	Variables    int `json:"variables"`
	OK           int `json:"ok"`
	CommError    int `json:"commError"`
	WritePending int `json:"writePending"`
	Invalid      int `json:"invalid"`
}

// MappingTargetDTO は変数をマッピングできる先（サーバー、またはクライアントの接続先）
type MappingTargetDTO struct {
	ProtocolType           string `json:"protocolType"` // マッピングの protocolType（接続先なら "client:<ID>"）
	DisplayName            string `json:"displayName"`  // 選択肢に出す名前
	Label                  string `json:"label"`        // マッピングの一覧に出す短い名前
	IsClient               bool   `json:"isClient"`
	SupportsNodePublishing bool   `json:"supportsNodePublishing"`
	// DefaultEndianness / DefaultByteOrder は、新しく足すマッピングの並びの既定（"big" / "little"。プロトコルが決める）
	DefaultEndianness string `json:"defaultEndianness"`
	DefaultByteOrder  string `json:"defaultByteOrder"`
}

// VariableDeviceStatusDTO は、接続先にマッピングした変数の同期の状態
type VariableDeviceStatusDTO struct {
	VariableID   string `json:"variableId"`
	ClientID     string `json:"clientId"`
	ClientName   string `json:"clientName"`
	State        string `json:"state"` // "" (まだ読めていない) / "ok" / "comm_error" / "invalid"（マッピングが使えない）/ "stopped"（ポーリングしていない）
	WritePending bool   `json:"writePending"`
	Error        string `json:"error,omitempty"`
	At           string `json:"at,omitempty"` // 最後に読めた時刻
}

// ClientPollItemDTO はポーリングの読み取り項目
type ClientPollItemDTO struct {
	ID        string                 `json:"id"`
	CommandID string                 `json:"commandId"`
	Params    map[string]interface{} `json:"params"`
	Format    string                 `json:"format"`  // 表示形式（画面が決める値。ホストは意味を持たない）
	Request   string                 `json:"request"` // 送るリクエスト（16 進）
	Summary   string                 `json:"summary"`
	// 最後に送った結果。status は "" (まだ送っていない) / "ok" / "exception" / "timeout" / "error" / "skipped"（前の項目が失敗したので、その周期は送らなかった）
	Status    string  `json:"status"`
	Error     string  `json:"error,omitempty"`
	At        string  `json:"at,omitempty"` // 最後に送った時刻（RFC 3339）
	ElapsedMs float64 `json:"elapsedMs"`
	// 最後に読めた値。読めなかったときも残す（status が ok 以外なら古い値）
	Values     []ClientResultValueDTO `json:"values"`
	ValuesAt   string                 `json:"valuesAt,omitempty"`
	OKCount    int64                  `json:"okCount"`
	ErrorCount int64                  `json:"errorCount"` // ok 以外（skipped を含む）
}

// ClientSnapshotDTO はプロジェクトに保存する接続先
type ClientSnapshotDTO struct {
	ID           string                         `json:"id,omitempty"` // 変数のマッピング（"client:<ID>"）が接続先を指すのに使う
	Name         string                         `json:"name"`
	ProtocolType string                         `json:"protocolType"`
	Settings     map[string]interface{}         `json:"settings"`
	Polling      *ClientPollingSnapshotDTO      `json:"polling,omitempty"`
	Subscription *ClientSubscriptionSnapshotDTO `json:"subscription,omitempty"`
	// 保存したコマンド。ID は読み込むときに作り直す
	SavedCommands []ClientSavedCommandDTO `json:"savedCommands,omitempty"`
}

// ClientPollingSnapshotDTO はプロジェクトに保存するポーリングの設定（ポーリング中かどうかは保存しない）
type ClientPollingSnapshotDTO struct {
	IntervalMs    int                         `json:"intervalMs"`
	FailThreshold int                         `json:"failThreshold,omitempty"`
	Items         []ClientPollItemSnapshotDTO `json:"items"`
}

// ClientPollItemSnapshotDTO はプロジェクトに保存する読み取り項目
type ClientPollItemSnapshotDTO struct {
	CommandID string                 `json:"commandId"`
	Params    map[string]interface{} `json:"params"`
	Format    string                 `json:"format,omitempty"`
}

// ClientSubscriptionDTO は接続先のサブスクリプション（値の変化の通知）の状態
type ClientSubscriptionDTO struct {
	IntervalMs int  `json:"intervalMs"` // 機器が通知をまとめて送る間隔
	Running    bool `json:"running"`
	// 監視中の状態: "connecting"（つなごうとしている）/ "ok"（監視中）/ "error"（つながっていない。つなぎ直している）。停止中は空
	State string                      `json:"state"`
	Error string                      `json:"error,omitempty"`
	Items []ClientSubscriptionItemDTO `json:"items"`
	// 間隔・監視項目の数の上限（#154 MD15）
	Limits ClientLimitsDTO `json:"limits"`
}

// ClientSubscriptionItemDTO はサブスクリプションの監視項目
type ClientSubscriptionItemDTO struct {
	ID      string                 `json:"id"`
	Params  map[string]interface{} `json:"params"`
	Summary string                 `json:"summary"`
	// 最後の知らせ。status は "" (まだ届いていない) / "ok" / "exception"（機器がこの項目を断った・値が Bad）/ "error"
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	At     string `json:"at,omitempty"` // 最後に知らせが届いた時刻（RFC 3339）
	// 最後に届いた値。監視が切れても残す
	Values   []ClientResultValueDTO `json:"values"`
	ValuesAt string                 `json:"valuesAt,omitempty"`
	Count    int64                  `json:"count"` // 値が届いた回数
}

// ClientSubscriptionSnapshotDTO はプロジェクトに保存するサブスクリプションの設定（監視中かどうかは保存しない）
type ClientSubscriptionSnapshotDTO struct {
	IntervalMs int                                 `json:"intervalMs"`
	Items      []ClientSubscriptionItemSnapshotDTO `json:"items"`
}

// ClientSubscriptionItemSnapshotDTO はプロジェクトに保存する監視項目
type ClientSubscriptionItemSnapshotDTO struct {
	Params map[string]interface{} `json:"params"`
}

// ClientBrowseEntryDTO は、接続先の機器が持つアドレスの一覧の 1 項目（OPC UA ならノード）
type ClientBrowseEntryDTO struct {
	Address     string `json:"address"`     // このアドレスを表す文字列（BrowseClient の parent に渡せる）
	Name        string `json:"name"`        // 表示する名前
	Kind        string `json:"kind"`        // 種類の表示
	Detail      string `json:"detail"`      // 補足の表示（OPC UA の変数ならデータ型）
	HasChildren bool   `json:"hasChildren"` // 子がある（ツリーで開ける）
	Selectable  bool   `json:"selectable"`  // 入力欄に入れられる
	// 選んだときに入力欄に入れる内容（キーは項目の名前。なければ address を入れる）
	Fields map[string]string `json:"fields"`
}
