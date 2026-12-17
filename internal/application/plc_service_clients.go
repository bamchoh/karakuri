package application

import (
	"context"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"karakuri/internal/domain/protocol"
	"karakuri/internal/domain/variable"
	"karakuri/internal/infrastructure/adapter"
	"karakuri/internal/infrastructure/applog"
)

// === クライアント（外部の機器へつなぐ側） ===
//
// 接続先（clientInstance）はいくつでも追加できる。通信を待つ間 PLCService.mu を持たないよう、
// クライアントの状態は clientManager が自分のロックで守る。

const maxClientCommandLogs = 200

type clientInstance struct {
	id           string
	name         string
	protocolType protocol.ProtocolType
	factory      protocol.ClientFactory
	settings     map[string]interface{} // NormalizeSettings 済み
	client       protocol.Client        // 設定を変えたら作り直す
	order        int

	// ポーリング（plc_service_client_polling.go）
	pollFailing    bool // 直前の周で通信に失敗したか（ログを、失敗し始めたときと戻ったときだけ出すため）
	pollIntervalMs int
	pollItems      []*pollItem
	pollSeq        int
	poller         *poller // nil なら停止中
	pollCycles     int64
	lastCycle      time.Duration

	// 変数とのマッピング（plc_service_client_sync.go）。マッピングできないプロトコルなら nil
	sync          *adapter.DeviceSync
	failThreshold int           // 読み取りが続けて何回失敗したら「通信エラー」にするか
	wake          chan struct{} // 書き込み未反映が増えたら、ポーリングのゴルーチンを起こす

	// 保存したコマンド（plc_service_client_commands.go）
	savedCommands []*savedCommand

	// サブスクリプション（plc_service_client_subscription.go）
	subIntervalMs int
	subItems      []*subscriptionItem
	subscriber    *poller // nil なら停止中
	subState      string  // 監視中の状態（subscriptionState*）。停止中は空
	subError      string
}

type clientManager struct {
	mu        sync.Mutex
	varStore  *variable.VariableStore
	factories map[protocol.ProtocolType]protocol.ClientFactory
	// factoryOrder は、ファクトリーを登録した順（画面のプロトコルの並びと、既定のプロトコルになる）
	factoryOrder []protocol.ProtocolType
	clients      map[string]*clientInstance
	seq          int
	logs         []ClientCommandLogDTO // 古い順。最大 maxClientCommandLogs 件
	// log は、アプリ全体のログ（作ったあとは変えない。nil にはしない）
	log    *applog.Log
	logSeq int64
}

func newClientManager(varStore *variable.VariableStore) *clientManager {
	return &clientManager{
		varStore:  varStore,
		factories: make(map[protocol.ProtocolType]protocol.ClientFactory),
		clients:   make(map[string]*clientInstance),
		log:       applog.New(applog.DefaultMaxEntries),
	}
}

// RegisterClientFactory はクライアントのファクトリーを登録する（起動時に、組み込むプロトコルの分だけ呼ぶ）
func (s *PLCService) RegisterClientFactory(factory protocol.ClientFactory) {
	m := s.clients
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.factories[factory.ProtocolType()]; !exists {
		m.factoryOrder = append(m.factoryOrder, factory.ProtocolType())
	}
	m.factories[factory.ProtocolType()] = factory
}

// toFieldDTOs はプロトコルの設定項目の定義を DTO にする
func toFieldDTOs(fields []protocol.ConfigField) []FieldDTO {
	dtos := make([]FieldDTO, len(fields))
	for j, f := range fields {
		dtos[j] = FieldDTO{
			Name:        f.Name,
			Label:       f.Label,
			Description: f.Description,
			Type:        f.Type,
			Required:    f.Required,
			Default:     f.Default,
			Min:         f.Min,
			Max:         f.Max,
			Category:    f.Category,
			Browse:      f.Browse,
		}
		if f.Options != nil {
			dtos[j].Options = make([]OptionDTO, len(f.Options))
			for k, o := range f.Options {
				dtos[j].Options[k] = OptionDTO{Value: o.Value, Label: o.Label}
			}
		}
		if f.Condition != nil {
			dtos[j].ShowWhen = &ConditionDTO{Field: f.Condition.Field, Value: f.Condition.Value}
		}
		if len(f.Columns) > 0 {
			dtos[j].Columns = toFieldDTOs(f.Columns)
		}
	}
	return dtos
}

// GetClientProtocols はクライアントとして使えるプロトコル（接続先の設定項目・コマンドの定義）の一覧を、登録した順に返す
func (s *PLCService) GetClientProtocols() []ClientProtocolDTO {
	m := s.clients
	m.mu.Lock()
	factories := make([]protocol.ClientFactory, 0, len(m.factoryOrder))
	for _, pt := range m.factoryOrder {
		factories = append(factories, m.factories[pt])
	}
	m.mu.Unlock()

	result := make([]ClientProtocolDTO, len(factories))
	for i, f := range factories {
		cmds := f.Commands()
		cmdDTOs := make([]ClientCommandDTO, len(cmds))
		for j, c := range cmds {
			cmdDTOs[j] = ClientCommandDTO{ID: c.ID, DisplayName: c.DisplayName, Fields: toFieldDTOs(c.Fields), Pollable: c.Pollable, WordValues: c.WordValues}
		}
		result[i] = ClientProtocolDTO{
			ProtocolType:     string(f.ProtocolType()),
			DisplayName:      f.DisplayName(),
			ConnectionFields: toFieldDTOs(f.ConnectionFields()),
			Commands:         cmdDTOs,
		}
		result[i].SupportsCertificates = isCertificateManager(f)
		if sf, ok := f.(protocol.SubscriptionClientFactory); ok {
			result[i].SupportsSubscription = true
			result[i].MonitoredItemFields = toFieldDTOs(sf.MonitoredItemFields())
		}
		if hp, ok := f.(protocol.RequestHelpProvider); ok {
			help := hp.RequestHelp()
			result[i].RequestDescription = help.Description
			result[i].RequestExample = help.Example
		}
	}
	return result
}

func (inst *clientInstance) toDTO() ClientDTO {
	settings := make(map[string]interface{}, len(inst.settings))
	for k, v := range inst.settings {
		settings[k] = v
	}
	return ClientDTO{
		ID:           inst.id,
		Name:         inst.name,
		ProtocolType: string(inst.protocolType),
		DisplayName:  inst.factory.DisplayName(),
		Settings:     settings,
		Connected:    inst.client != nil && inst.client.Connected(),
		Polling:      inst.poller != nil,
		Subscribing:  inst.subscriber != nil,
	}
}

// GetClients は接続先の一覧を、追加した順に返す
func (s *PLCService) GetClients() []ClientDTO {
	m := s.clients
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sortedDTOsLocked()
}

func (m *clientManager) sortedDTOsLocked() []ClientDTO {
	insts := make([]*clientInstance, 0, len(m.clients))
	for _, inst := range m.clients {
		insts = append(insts, inst)
	}
	sort.Slice(insts, func(i, j int) bool { return insts[i].order < insts[j].order })
	result := make([]ClientDTO, len(insts))
	for i, inst := range insts {
		result[i] = inst.toDTO()
	}
	return result
}

// AddClient は接続先を追加する。settings が nil なら既定値にする
func (s *PLCService) AddClient(protocolType, name string, settings map[string]interface{}) (*ClientDTO, error) {
	m := s.clients
	m.mu.Lock()
	defer m.mu.Unlock()
	dto, err := m.addLocked("", protocolType, name, settings)
	if err != nil {
		m.log.Errorf("接続先", "接続先を追加できませんでした: %v", err)
		return nil, err
	}
	m.clientLog(dto.ID, dto.Name).Infof("接続先を追加しました（%s）", dto.DisplayName)
	return dto, nil
}

// addLocked は接続先を追加する。id が空なら新しい ID を作る（プロジェクトの読み込みでは、保存した ID を使う。
// 変数のマッピングは ID で接続先を指すため）
func (m *clientManager) addLocked(id, protocolType, name string, settings map[string]interface{}) (*ClientDTO, error) {
	factory, ok := m.factories[protocol.ProtocolType(protocolType)]
	if !ok {
		return nil, fmt.Errorf("クライアントとして使えないプロトコルです: %s", protocolType)
	}
	normalized, err := factory.NormalizeSettings(settings)
	if err != nil {
		return nil, err
	}
	client, err := factory.NewClient(normalized)
	if err != nil {
		return nil, err
	}
	m.seq++
	name = strings.TrimSpace(name)
	if name == "" {
		name = m.unusedDefaultNameLocked()
	}
	if _, used := m.clients[id]; id == "" || used {
		id = uuid.NewString()
	}
	inst := &clientInstance{
		id:           id,
		name:         name,
		protocolType: factory.ProtocolType(),
		factory:      factory,
		settings:     normalized,
		client:       client,
		order:        m.seq,

		pollIntervalMs: defaultPollIntervalMs,
		subIntervalMs:  defaultSubscriptionIntervalMs,
		failThreshold:  defaultFailThreshold,
		wake:           make(chan struct{}, 1),
	}
	if mf, ok := factory.(protocol.MappableClientFactory); ok {
		inst.sync = adapter.NewDeviceSync(m.varStore, clientMappingKey(inst.id), mf.MappingAreas(), inst.wakePoller)
	}
	m.clients[inst.id] = inst
	dto := inst.toDTO()
	return &dto, nil
}

// unusedDefaultNameLocked は、まだ使われていない「接続先 N」のうち N が最も小さい名前を返す
func (m *clientManager) unusedDefaultNameLocked() string {
	used := make(map[string]bool, len(m.clients))
	for _, inst := range m.clients {
		used[inst.name] = true
	}
	for n := 1; ; n++ {
		if name := fmt.Sprintf("接続先 %d", n); !used[name] {
			return name
		}
	}
}

// UpdateClient は接続先の名前と設定を変える。設定を変えると接続を閉じる（次の送信でつなぎ直す）
//
// サブスクリプションは、クライアントのオブジェクトが持つ接続で動いているので、監視中なら止めてから変え、始め直す。
// ポーリングも同じ（ポーリングは 1 周の間、周の始めに読んだクライアントを使うので、止めずに変えると、
// 閉じた古いクライアントで送り、古い接続先へつなぎ直して、その接続が残った。#154 CL5）
func (s *PLCService) UpdateClient(id, name string, settings map[string]interface{}) error {
	m := s.clients
	m.mu.Lock()
	var sub, poll *poller
	if inst, ok := m.clients[id]; ok {
		sub = inst.stopSubscriberLocked()
		poll = inst.stopPollerLocked()
	}
	m.mu.Unlock()
	sub.wait()
	poll.wait()

	old, err := m.update(id, name, settings)
	if old != nil {
		// 送信中なら、終わるまで待ってから閉じる（ロックの外で待つ）
		_ = old.Close()
	}
	if sub != nil || poll != nil {
		m.mu.Lock()
		if inst, ok := m.clients[id]; ok {
			if sub != nil {
				_ = m.startSubscriberLocked(inst)
			}
			if poll != nil && inst.poller == nil {
				m.startPollerLocked(inst)
			}
		}
		m.mu.Unlock()
	}
	return err
}

func (m *clientManager) update(id, name string, settings map[string]interface{}) (protocol.Client, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inst, ok := m.clients[id]
	if !ok {
		return nil, fmt.Errorf("接続先が見つかりません: %s", id)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("名前を入力してください")
	}
	normalized, err := inst.factory.NormalizeSettings(settings)
	if err != nil {
		return nil, err
	}
	client, err := inst.factory.NewClient(normalized)
	if err != nil {
		return nil, err
	}
	old := inst.client
	inst.name = name
	inst.settings = normalized
	inst.client = client
	return old, nil
}

// RemoveClient は接続先を削除する（接続を閉じる）
func (s *PLCService) RemoveClient(id string) error {
	m := s.clients
	m.mu.Lock()
	inst, ok := m.clients[id]
	var p, sub *poller
	if ok {
		delete(m.clients, id)
		p = inst.stopPollerLocked()
		sub = inst.stopSubscriberLocked()
	}
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("接続先が見つかりません: %s", id)
	}
	p.wait()
	sub.wait()
	inst.detachSync()
	if inst.client != nil {
		_ = inst.client.Close()
	}
	// この接続先へのマッピングを、変数から外す
	s.removeMappingsForKey(clientMappingKey(id))
	// この接続先のモニタリング項目も消す
	s.removeMonitoringItems(func(item *MonitoringItemDTO) bool { return item.ClientID == id })
	s.notifyVariablesChanged()
	m.clientLog(inst.id, inst.name).Infof("接続先を削除しました")
	return nil
}

// DisconnectClient は接続先との接続を閉じる（次の送信でつなぎ直す）
func (s *PLCService) DisconnectClient(id string) error {
	m := s.clients
	m.mu.Lock()
	inst, ok := m.clients[id]
	var client protocol.Client
	if ok {
		client = inst.client
	}
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("接続先が見つかりません: %s", id)
	}
	if client != nil {
		return client.Close()
	}
	return nil
}

// BuildClientRequest は、コマンドと項目の値から送るリクエストを作り、16 進の文字列（"03 00 00 00 0A"）で返す
func (s *PLCService) BuildClientRequest(protocolType, commandID string, params map[string]interface{}) (string, error) {
	m := s.clients
	m.mu.Lock()
	factory, ok := m.factories[protocol.ProtocolType(protocolType)]
	m.mu.Unlock()
	if !ok {
		return "", fmt.Errorf("クライアントとして使えないプロトコルです: %s", protocolType)
	}
	req, err := factory.BuildRequest(commandID, params)
	if err != nil {
		return "", err
	}
	return formatHex(req), nil
}

// SendClientRequest は、16 進の文字列で指定したリクエストを接続先に送り、結果を返す（履歴にも残す）。
// 通信の失敗（タイムアウトなど）は結果の status で返す。error を返すのは、送る前に分かる誤り（接続先がない・16 進が読めない）だけ
func (s *PLCService) SendClientRequest(id, requestHex string) (*ClientCommandLogDTO, error) {
	req, err := parseHex(requestHex)
	if err != nil {
		return nil, err
	}
	if len(req) == 0 {
		return nil, fmt.Errorf("リクエストを入力してください")
	}
	return s.sendAndLog(id, req, "")
}

// sendAndLog はリクエストを接続先に送り、結果を履歴に残す。label は履歴に出す名前（保存したコマンドならコマンドの名前）
func (s *PLCService) sendAndLog(id string, req []byte, label string) (*ClientCommandLogDTO, error) {
	m := s.clients
	m.mu.Lock()
	inst, ok := m.clients[id]
	var client protocol.Client
	var name string
	if ok {
		client = inst.client
		name = inst.name
	}
	m.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("接続先が見つかりません: %s", id)
	}

	at := time.Now()
	result := client.Send(context.Background(), req)

	values := toResultValueDTOs(result.Values)
	entry := ClientCommandLogDTO{
		ClientID:   id,
		ClientName: name,
		At:         at.Format(time.RFC3339Nano),
		Request:    formatHex(req),
		Sent:       formatHex(result.Sent),
		Received:   formatHex(result.Received),
		ElapsedMs:  float64(result.Elapsed.Microseconds()) / 1000,
		Status:     string(result.Status),
		Error:      result.Error,
		Summary:    result.Summary,
		Values:     values,
		Label:      label,
	}

	m.mu.Lock()
	m.logSeq++
	entry.Seq = m.logSeq
	m.logs = append(m.logs, entry)
	if over := len(m.logs) - maxClientCommandLogs; over > 0 {
		m.logs = append([]ClientCommandLogDTO(nil), m.logs[over:]...)
	}
	m.mu.Unlock()

	// 失敗したコマンドは、アプリ全体のログにも出す（機器が断ったものは警告、通信の失敗はエラー）
	switch result.Status {
	case protocol.CommandOK:
	case protocol.CommandException:
		m.clientLog(id, name).Warnf("コマンドが異常終了しました: %s（%s）", result.Summary, result.Error)
	default:
		m.clientLog(id, name).Errorf("コマンドを送れませんでした: %s（%s）", result.Summary, result.Error)
	}

	return &entry, nil
}

// GetClientCommandLogs は送ったコマンドの履歴を、新しい順に返す
func (s *PLCService) GetClientCommandLogs() []ClientCommandLogDTO {
	m := s.clients
	m.mu.Lock()
	defer m.mu.Unlock()
	result := make([]ClientCommandLogDTO, len(m.logs))
	for i, e := range m.logs {
		result[len(m.logs)-1-i] = e
	}
	return result
}

// ClearClientCommandLogs はコマンドの履歴を消す
func (s *PLCService) ClearClientCommandLogs() {
	m := s.clients
	m.mu.Lock()
	defer m.mu.Unlock()
	m.logs = nil
}

// exportClients はプロジェクトに保存する接続先の一覧を返す
func (m *clientManager) export() []ClientSnapshotDTO {
	m.mu.Lock()
	defer m.mu.Unlock()
	dtos := m.sortedDTOsLocked()
	if len(dtos) == 0 {
		return nil
	}
	result := make([]ClientSnapshotDTO, len(dtos))
	for i, d := range dtos {
		result[i] = ClientSnapshotDTO{
			ID:           d.ID,
			Name:         d.Name,
			ProtocolType: d.ProtocolType,
			Settings:     d.Settings,
			Polling:      m.clients[d.ID].pollingSnapshotLocked(),
			Subscription: m.clients[d.ID].subscriptionSnapshotLocked(),

			SavedCommands: m.clients[d.ID].savedCommandsSnapshotLocked(),
		}
	}
	return result
}

// replaceAll は接続先をすべて閉じて、snapshots の内容に置き換える（プロジェクトの読み込み）。
// 使えないプロトコル・設定の接続先・読み取り項目は読み飛ばす。ポーリングは停止した状態で始める
//
// 古い接続先のポーリングが止まり、変数との同期を外してから、新しい接続先を作る
// （同じ ID の接続先の同期が、同時に 2 つ動かないようにするため）
func (m *clientManager) replaceAll(snapshots []ClientSnapshotDTO) {
	m.mu.Lock()
	old := m.clients
	pollers := make([]*poller, 0, len(old))
	for _, inst := range old {
		pollers = append(pollers, inst.stopPollerLocked(), inst.stopSubscriberLocked())
	}
	m.clients = make(map[string]*clientInstance)
	m.mu.Unlock()

	for _, p := range pollers {
		p.wait()
	}
	closeClients(old) // old はもう m から外したので、ロックの外で読んでよい

	m.mu.Lock()
	defer m.mu.Unlock()
	for _, snap := range snapshots {
		dto, err := m.addLocked(snap.ID, snap.ProtocolType, snap.Name, snap.Settings)
		if err != nil {
			continue
		}
		m.clients[dto.ID].restorePollingLocked(snap.Polling)
		m.clients[dto.ID].restoreSubscriptionLocked(snap.Subscription)
		m.clients[dto.ID].restoreSavedCommandsLocked(snap.SavedCommands)
	}
}

// closeAll はポーリングを止め、変数との同期を外し、接続を閉じる（アプリの終了）
func (m *clientManager) closeAll() {
	m.mu.Lock()
	old := m.clients
	pollers := make([]*poller, 0, len(old))
	for _, inst := range old {
		pollers = append(pollers, inst.stopPollerLocked(), inst.stopSubscriberLocked())
	}
	m.clients = make(map[string]*clientInstance)
	m.mu.Unlock()
	for _, p := range pollers {
		p.wait()
	}
	closeClients(old)
}

// closeClients は変数との同期を外し、接続を閉じる（送信中なら終わるまで待つので、clientManager.mu の外で呼ぶ）
func closeClients(insts map[string]*clientInstance) {
	for _, inst := range insts {
		inst.detachSync()
		if inst.client != nil {
			_ = inst.client.Close()
		}
	}
}

// formatHex はバイト列を "03 00 0A" の形にする
func formatHex(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	var sb strings.Builder
	for i, x := range b {
		if i > 0 {
			sb.WriteByte(' ')
		}
		fmt.Fprintf(&sb, "%02X", x)
	}
	return sb.String()
}

// parseHex は 16 進の文字列を読む。空白・カンマ・コロン・"0x" の前置きは無視する（"03 00 00 00 0A"、"0300 0000 0a"、"0x03,0x00" など）。
// 読めない文字があれば、その文字と位置（先頭から何文字目か）をエラーにする（#154 U23）
func parseHex(s string) ([]byte, error) {
	isSep := func(r rune) bool {
		return r == ' ' || r == ',' || r == ':' || r == '\t' || r == '\n' || r == '\r' || r == '-'
	}
	isHex := func(r rune) bool {
		return '0' <= r && r <= '9' || 'a' <= r && r <= 'f' || 'A' <= r && r <= 'F'
	}
	runes := []rune(s)
	digits := make([]byte, 0, len(runes))
	for i := 0; i < len(runes); {
		if isSep(runes[i]) {
			i++
			continue
		}
		j := i
		for j < len(runes) && !isSep(runes[j]) {
			j++
		}
		tok, start := runes[i:j], i
		if len(tok) >= 2 && tok[0] == '0' && (tok[1] == 'x' || tok[1] == 'X') {
			tok, start = tok[2:], start+2
			if len(tok) == 1 {
				digits = append(digits, '0')
			}
		}
		for k, r := range tok {
			if !isHex(r) {
				return nil, fmt.Errorf("16 進として読めない文字「%s」があります（%d 文字目）", string(r), start+k+1)
			}
			digits = append(digits, byte(r))
		}
		i = j
	}
	if len(digits)%2 != 0 {
		return nil, fmt.Errorf("16 進の桁数が奇数です（%d 桁。2 桁で 1 バイト）", len(digits))
	}
	return hex.DecodeString(string(digits))
}

// BrowseClient は、接続先の機器が持つアドレス（OPC UA ならノード）のうち、parent の子を返す。
// parent が空なら、いちばん上の一覧を返す
func (s *PLCService) BrowseClient(id, parent string) ([]ClientBrowseEntryDTO, error) {
	m := s.clients
	m.mu.Lock()
	inst, ok := m.clients[id]
	var client protocol.Client
	if ok {
		client = inst.client
	}
	m.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("接続先が見つかりません: %s", id)
	}
	bc, ok := client.(protocol.BrowsableClient)
	if !ok {
		return nil, fmt.Errorf("このプロトコルは、アドレスの参照に対応していません")
	}
	// 通信を待つ間、ロックは持たない
	entries, err := bc.Browse(context.Background(), parent)
	if err != nil {
		return nil, err
	}
	dtos := make([]ClientBrowseEntryDTO, len(entries))
	for i, e := range entries {
		fields := make(map[string]string, len(e.Fields))
		for k, v := range e.Fields {
			fields[k] = v
		}
		dtos[i] = ClientBrowseEntryDTO{
			Address: e.Address, Name: e.Name, Kind: e.Kind, Detail: e.Detail,
			HasChildren: e.HasChildren, Selectable: e.Selectable, Fields: fields,
		}
	}
	return dtos, nil
}
