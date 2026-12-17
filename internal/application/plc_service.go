package application

import (
	"fmt"
	"sync"
	"time"

	"karakuri/internal/domain/protocol"
	"karakuri/internal/domain/script"
	"karakuri/internal/domain/variable"
	"karakuri/internal/infrastructure/adapter"
	"karakuri/internal/infrastructure/applog"
	"karakuri/internal/infrastructure/scripting"
)

// serverInstance はサーバーインスタンスの内部表現
type serverInstance struct {
	protocolType protocol.ProtocolType
	variant      string
	factory      protocol.ServerFactory
	dataStore    protocol.DataStore // 変数と同期する DataStore（adapter.VariableBackedDataStore）
	config       protocol.ProtocolConfig
	server       protocol.ProtocolServer
	addedOrder   int // サーバー登録順（表示順の固定化に使用）
}

// PLCService はPLCシミュレーターのメインサービス
type PLCService struct {
	mu sync.RWMutex

	// 登録済みプロトコルファクトリー（protocolType → factory）
	factories map[protocol.ProtocolType]protocol.ServerFactory
	// factoryOrder は、ファクトリーを登録した順（画面のプロトコルの並びになる）
	factoryOrder []protocol.ProtocolType

	// 中央変数ストア
	variableStore *variable.VariableStore

	// VariableStoreAccessor（AddServer 時にファクトリーへ注入）
	vsAccessor protocol.VariableStoreAccessor

	// 複数サーバーインスタンス（protocolType → instance）
	servers   map[protocol.ProtocolType]*serverInstance
	serverSeq int // AddServer 呼び出しごとに増加する登録順カウンター

	// スクリプト
	scriptEngine *scripting.ScriptEngine
	scripts      map[string]*script.Script
	nextOrder    int // スクリプトの表示順を管理するカウンター

	// モニタリング
	monitoringItems map[string]*MonitoringItemDTO
	// モニタリング設定の自動保存（plc_service_monitoring.go）
	monitoringSaveSeq   uint64         // 保存する内容の通し番号（mu で保護）
	monitoringSaveMu    sync.Mutex     // ファイルへの書き込みを 1 つずつにする
	monitoringSavedSeq  uint64         // 書き込み済みの通し番号（monitoringSaveMu で保護）
	monitoringSaveFails bool           // 直前の書き込みが失敗したか（ログを起き始めと戻ったときだけ出す。monitoringSaveMu で保護）
	monitoringSaveGroup sync.WaitGroup // 実行中の自動保存

	// クライアント（外部の機器へつなぐ側）。自分のロックを持つ（plc_service_clients.go）
	clients *clientManager

	// アプリ全体のログ（plc_service_applog.go）
	appLog          *applog.Log
	appLogMu        sync.Mutex // onAppLogCleared を守る
	onAppLogCleared func()

	// アプリケーション状態イベント
	appEmitter        AppStateEmitter
	varChangeListener *variableChangeListener
	// 一覧の知らせを 1 つずつ順に送る（notifyServerChanged など）
	serverEvents, variableEvents, scriptEvents latestSender
}

// NewPLCService は新しいPLCServiceを作成する
func NewPLCService() *PLCService {
	varStore := variable.NewVariableStore()

	service := &PLCService{
		factories:       make(map[protocol.ProtocolType]protocol.ServerFactory),
		variableStore:   varStore,
		vsAccessor:      adapter.NewVariableStoreAccessor(varStore),
		servers:         make(map[protocol.ProtocolType]*serverInstance),
		scriptEngine:    scripting.NewScriptEngine(varStore),
		scripts:         make(map[string]*script.Script),
		monitoringItems: make(map[string]*MonitoringItemDTO),
		clients:         newClientManager(varStore),
		appLog:          applog.New(applog.DefaultMaxEntries),
	}
	service.clients.log = service.appLog
	service.scriptEngine.SetOnRunStateChanged(service.logScriptRunState)

	// スクリプトの vars("x").status() に、外部の機器との同期の状態を渡す
	service.scriptEngine.SetVariableStatusProvider(func(variableID string) map[string]any {
		st := service.VariableDeviceStatus(variableID)
		if st == nil {
			return nil
		}
		return map[string]any{
			"state":        st.State,
			"writePending": st.WritePending,
			"error":        st.Error,
			"client":       st.ClientName,
		}
	})

	// スクリプトの clients("名前").send() / .sendHex() から、クライアントの接続先へ送れるようにする
	service.scriptEngine.SetClientSender(scriptClientSender{svc: service})

	// モニタリング設定を読み込み（読めなければ、理由をアプリ全体のログに出して、項目なしで始める。#154 MD8）
	if err := service.LoadMonitoringConfig(); err != nil {
		service.appLog.Warnf(logSourceSettings, "モニタリングの項目を読み込めませんでした: %v", err)
	}
	// 前に使っていたときの変数・接続先の項目は、指す先がもうないので消す
	service.pruneMonitoringItems()

	return service
}

// RegisterFactory はプロトコルのファクトリーを登録する（起動時に、組み込むプロトコルの分だけ呼ぶ）
func (s *PLCService) RegisterFactory(factory protocol.ServerFactory) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.factories[factory.ProtocolType()]; !exists {
		s.factoryOrder = append(s.factoryOrder, factory.ProtocolType())
	}
	s.factories[factory.ProtocolType()] = factory
}

// === サーバーインスタンス管理 ===

// GetServerInstances はサーバーインスタンス一覧を、プロトコルを登録した順に返す
func (s *PLCService) GetServerInstances() []ServerInstanceDTO {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]ServerInstanceDTO, 0, len(s.servers))
	// プロトコルを登録した順に並べる（追加ダイアログの並びと同じ）
	for _, pt := range s.factoryOrder {
		inst, ok := s.servers[pt]
		if !ok {
			continue
		}
		status := "Stopped"
		if inst.server != nil {
			status = inst.server.Status().String()
		}
		caps := inst.factory.GetProtocolCapabilities()
		result = append(result, ServerInstanceDTO{
			ProtocolType:           string(inst.protocolType),
			DisplayName:            inst.factory.DisplayName(),
			Variant:                inst.variant,
			Status:                 status,
			SupportsNodePublishing: caps.SupportsNodePublishing,
			SupportsCertificates:   isCertificateManager(inst.factory),
		})
	}

	return result
}

// AddServer は新しいサーバーインスタンスを追加する
func (s *PLCService) AddServer(protocolType string, variantID string) (err error) {
	defer func() {
		s.serverLog(protocolType).Result("サーバーを追加しました", "サーバーを追加できませんでした", err)
	}()
	s.mu.Lock()
	defer s.mu.Unlock()

	pt := protocol.ProtocolType(protocolType)

	// 既に存在する場合はエラー
	if _, exists := s.servers[pt]; exists {
		return fmt.Errorf("%s のサーバーはすでにあります", protocolType)
	}

	// ファクトリーを取得
	factory, ok := s.factories[pt]
	if !ok {
		return fmt.Errorf("プロトコル %s がありません", protocolType)
	}

	// バリアントの指定がなければ、そのプロトコルの最初のバリアントにする
	if variantID == "" {
		if variants := factory.ConfigVariants(); len(variants) > 0 {
			variantID = variants[0].ID
		}
	}

	// VariableStoreAccessor を注入（NodePublishing 対応プロトコル向け）
	if injector, ok := factory.(protocol.VariableStoreInjector); ok {
		injector.InjectVariableStore(s.vsAccessor)
	}

	// サーバーインスタンスを作成（DataStore・サーバー・変数との同期）
	inst := &serverInstance{
		protocolType: pt,
		variant:      variantID,
		factory:      factory,
		config:       factory.CreateConfigFromVariant(variantID),
	}
	if err := s.attachServer(inst); err != nil {
		return err
	}

	s.serverSeq++
	inst.addedOrder = s.serverSeq
	s.servers[pt] = inst

	s.notifyServerChanged()

	return nil
}

// RemoveServer はサーバーインスタンスを削除する
func (s *PLCService) RemoveServer(protocolType string) (err error) {
	defer func() {
		s.serverLog(protocolType).Result("サーバーを削除しました", "サーバーを削除できませんでした", err)
	}()
	s.mu.Lock()
	defer s.mu.Unlock()

	pt := protocol.ProtocolType(protocolType)
	inst, exists := s.servers[pt]
	if !exists {
		return fmt.Errorf("%s のサーバーがありません", protocolType)
	}

	if inst.server != nil {
		if err := inst.server.Stop(); err != nil {
			return fmt.Errorf("サーバーを停止できません: %w", err)
		}
	}

	// 変数と DataStore の同期を止める
	inst.detachSync()

	delete(s.servers, pt)

	s.notifyServerChanged()

	return nil
}

// getServerInstance は指定プロトコルのサーバーインスタンスを取得する（ロック済み前提）
func (s *PLCService) getServerInstance(protocolType string) (*serverInstance, error) {
	pt := protocol.ProtocolType(protocolType)
	inst, exists := s.servers[pt]
	if !exists {
		return nil, fmt.Errorf("%s のサーバーがありません", protocolType)
	}
	return inst, nil
}

// Shutdown はサービスをシャットダウンする
func (s *PLCService) Shutdown() {
	// 実行中のモニタリング設定の保存を終わらせる
	s.monitoringSaveGroup.Wait()

	// 外部の機器との接続を閉じる
	s.clients.closeAll()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.scriptEngine != nil {
		s.scriptEngine.StopAll()
	}
	for _, inst := range s.servers {
		inst.detachSync()
		if inst.server != nil {
			inst.server.Stop()
		}
	}
}

// SetAppStateEmitter はアプリケーション状態イベントエミッターを設定する
func (s *PLCService) SetAppStateEmitter(emitter AppStateEmitter) {
	s.mu.Lock()

	// 既存のリスナーを解除
	if s.varChangeListener != nil {
		s.variableStore.RemoveListener(s.varChangeListener)
	}

	s.appEmitter = emitter

	// 変数ストアの変更をデバウンスしてUIへプッシュするリスナーを登録（300ms デバウンス）
	listener := newVariableChangeListener(s.notifyVariablesChanged, 300*time.Millisecond)
	s.varChangeListener = listener
	s.variableStore.AddListener(listener)

	s.mu.Unlock()
}

// notifyServerChanged / notifyVariablesChanged / notifyScriptsChanged は、一覧の知らせを頼む（待たない）。
// 送るのは latestSender が 1 つずつ順に行う（最後に届くものが、いちばん新しい一覧になる）
func (s *PLCService) notifyServerChanged()    { s.serverEvents.request(s.emitServerChanged) }
func (s *PLCService) notifyVariablesChanged() { s.variableEvents.request(s.emitVariablesChanged) }
func (s *PLCService) notifyScriptsChanged()   { s.scriptEvents.request(s.emitScriptsChanged) }

// emitServerChanged はサーバー状態変化イベントを発行する（ロック不要・内部で取得）
func (s *PLCService) emitServerChanged() {
	s.mu.RLock()
	emitter := s.appEmitter
	s.mu.RUnlock()
	if emitter == nil {
		return
	}
	instances := s.GetServerInstances()
	protocols := s.GetAvailableProtocols()
	emitter.EmitServerChanged(instances, protocols)
}

// emitVariablesChanged は変数一覧変化イベントを発行する（ロック不要・内部で取得）
func (s *PLCService) emitVariablesChanged() {
	s.mu.RLock()
	emitter := s.appEmitter
	s.mu.RUnlock()
	if emitter == nil {
		return
	}
	variables := s.GetVariables()
	emitter.EmitVariablesChanged(variables)
}

// emitScriptsChanged はスクリプト一覧変化イベントを発行する（ロック不要・内部で取得）
func (s *PLCService) emitScriptsChanged() {
	s.mu.RLock()
	emitter := s.appEmitter
	s.mu.RUnlock()
	if emitter == nil {
		return
	}
	scripts := s.GetScripts()
	emitter.EmitScriptsChanged(scripts)
}
