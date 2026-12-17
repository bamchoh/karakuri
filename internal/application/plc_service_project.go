package application

import (
	"fmt"
	"sort"
	"time"

	"karakuri/internal/domain/protocol"
	"karakuri/internal/domain/script"
	"karakuri/internal/domain/variable"
)

// === プロジェクトExport/Import ===

// ExportProject はプロジェクト全体のデータをエクスポートする
func (s *PLCService) ExportProject() *ProjectDataDTO {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// 全サーバーのスナップショットを取得
	servers := make([]ServerSnapshotDTO, 0, len(s.servers))
	for _, inst := range s.servers {
		var settings map[string]interface{}
		if inst.config != nil {
			settings = inst.factory.ConfigToMap(inst.config)
		}

		var unitIDSettings *UnitIDSettingsDTO
		caps := inst.factory.GetProtocolCapabilities()
		if caps.SupportsUnitID {
			if us, ok := inst.server.(protocol.UnitIDConfigurable); ok {
				ids := us.GetDisabledUnitIDs()
				disabledIDs := make([]int, len(ids))
				for i, id := range ids {
					disabledIDs[i] = int(id)
				}
				unitIDSettings = &UnitIDSettingsDTO{
					Min:         caps.UnitIDMin,
					Max:         caps.UnitIDMax,
					DisabledIDs: disabledIDs,
				}
			}
		}

		servers = append(servers, ServerSnapshotDTO{
			ProtocolType:   string(inst.protocolType),
			Variant:        inst.variant,
			Settings:       settings,
			UnitIDSettings: unitIDSettings,
		})
	}

	// スクリプトを取得
	scripts := make([]*ScriptDTO, 0, len(s.scripts))
	order := make(map[string]int, len(s.scripts))
	for _, sc := range s.scripts {
		scripts = append(scripts, &ScriptDTO{
			ID:         sc.ID,
			Name:       sc.Name,
			Code:       sc.Code,
			IntervalMs: int(sc.Interval.Milliseconds()),
			IsRunning:  false,
		})
		order[sc.ID] = sc.Order
	}
	// 画面の並び順のまま保存する（読み込むと、ファイルの順に並ぶ。order はファイルに書かない）
	sort.SliceStable(scripts, func(i, j int) bool { return order[scripts[i].ID] < order[scripts[j].ID] })

	// モニタリング項目を取得
	monitoringItems := make([]*MonitoringItemDTO, 0, len(s.monitoringItems))
	for _, item := range s.monitoringItems {
		monitoringItems = append(monitoringItems, item)
	}

	// 構造体型定義を取得
	// 使われる型を先に並べる（読み込みは順に頼らないが、ファイルとして素直に読めるように）
	allStructTypes := sortStructTypesByDependency(s.variableStore.GetAllStructTypes())
	structTypeDTOs := make([]StructTypeDTO, len(allStructTypes))
	for i, st := range allStructTypes {
		structTypeDTOs[i] = structTypeToDTO(st)
	}

	// 変数を取得（s.mu.RLock() 保持中のため variableToDTO は使わず直接構築）
	vars := s.variableStore.GetAllVariables()
	sort.Slice(vars, func(i, j int) bool { return vars[i].Name < vars[j].Name })
	variableDTOs := make([]*VariableDTO, 0, len(vars))
	for _, v := range vars {
		mappings := s.variableStore.GetMappings(v.ID)
		mappingDTOs := make([]ProtocolMappingDTO, len(mappings))
		for i, m := range mappings {
			mappingDTOs[i] = ProtocolMappingDTO{
				ProtocolType: m.ProtocolType,
				MemoryArea:   m.MemoryArea,
				Address:      int(m.Address),
				Endianness:   m.Endianness,
				ByteOrder:    m.ByteOrder,
			}
		}
		var npDTOs []NodePublishingDTO
		for _, inst := range s.sortedServerInstances() {
			caps := inst.factory.GetProtocolCapabilities()
			if !caps.SupportsNodePublishing {
				continue
			}
			pt := string(inst.protocolType)
			np := s.variableStore.GetNodePublishing(v.ID, pt)
			enabled := false
			accessMode := "readwrite"
			if np != nil {
				enabled = np.Enabled
				accessMode = np.AccessMode
			}
			npDTOs = append(npDTOs, NodePublishingDTO{
				ProtocolType: pt,
				Enabled:      enabled,
				AccessMode:   accessMode,
			})
		}
		variableDTOs = append(variableDTOs, &VariableDTO{
			ID:              v.ID,
			Name:            v.Name,
			DataType:        string(v.DataType),
			Value:           normalizeVariableValueForJSON(v.Value, v.DataType),
			Mappings:        mappingDTOs,
			NodePublishings: npDTOs,
		})
	}

	return &ProjectDataDTO{
		Servers:         servers,
		Scripts:         scripts,
		MonitoringItems: monitoringItems,
		StructTypes:     structTypeDTOs,
		Variables:       variableDTOs,
		Clients:         s.clients.export(),
	}
}

// ImportProject はプロジェクト全体のデータをインポートする
func (s *PLCService) ImportProject(data *ProjectDataDTO) (err error) {
	defer func() {
		s.appLog.Result(logSourceProject, "プロジェクトを読み込みました", "プロジェクトを読み込めませんでした", err)
	}()
	// 読み込んだあと（ロックを外してから）、もうない変数・接続先を指すモニタリング項目を消す
	defer s.pruneMonitoringItems()
	s.mu.Lock()
	defer s.mu.Unlock()

	// 読み込めないファイルは、いまの状態を何も変えずに断る（先に消してから途中で止まると、作業が失われる）
	if err := s.checkProjectServers(data); err != nil {
		return err
	}

	// 実行中のスクリプトを全て停止
	if s.scriptEngine != nil {
		for _, id := range s.scriptEngine.GetRunningScripts() {
			if sc, ok := s.scripts[id]; ok {
				s.scriptLog(id, sc.Name).Infof("スクリプトを停止しました（プロジェクトを読み込むため）")
			}
		}
		s.scriptEngine.StopAll()
	}

	// 全サーバーを停止・削除（RemoveServer と同じ後始末をする）。
	// サーバーと DataStore は作り直すので、読み込む前のレジスタの値や UnitID の設定は残らない
	for _, inst := range s.servers {
		if inst.server != nil {
			inst.server.Stop()
		}
		inst.detachSync()
	}
	s.servers = make(map[protocol.ProtocolType]*serverInstance)

	// 変数ストアをクリア（構造体型・変数・マッピング・公開設定をリセット）
	s.variableStore.ClearAll()

	// 構造体型を復元（変数より先に復元する必要がある）。
	// ほかの構造体型を使う型は、使われる型を登録してからでないと作れない。ファイルの順に頼らず、
	// 登録できるものがなくなるまでくり返す（以前は 1 回だけ順に読み、まだない型を使う型と、その変数を黙って捨てた）
	pending := append([]StructTypeDTO(nil), data.StructTypes...)
	for len(pending) > 0 {
		var rest []StructTypeDTO
		var lastErr = map[string]error{}
		for _, stDTO := range pending {
			fields := make([]variable.StructField, len(stDTO.Fields))
			for i, f := range stDTO.Fields {
				fields[i] = variable.StructField{
					Name:     f.Name,
					DataType: variable.DataType(f.DataType),
				}
			}
			st, err := variable.NewStructTypeDef(stDTO.Name, fields, s.variableStore.TypeResolver())
			if err != nil {
				rest = append(rest, stDTO)
				lastErr[stDTO.Name] = err
				continue
			}
			s.variableStore.RegisterStructType(st)
		}
		if len(rest) == len(pending) {
			for _, stDTO := range rest {
				s.appLog.Warnf(logSourceProject, "構造体型 %s を読み込めないので、読み飛ばしました（%v）", stDTO.Name, lastErr[stDTO.Name])
			}
			break
		}
		pending = rest
	}

	// 変数を復元（構造体型復元後・サーバー復元前）。
	// 変数の ID は作り直すので、ファイルの ID → 新しい ID を覚えておく（モニタリング項目が変数を ID で指すため）
	variableIDs := map[string]string{}
	if data.Variables != nil {
		for _, dto := range data.Variables {
			v, err := s.variableStore.CreateVariable(dto.Name, variable.DataType(dto.DataType), dto.Value)
			if err != nil && dto.Value != nil {
				// 値だけが読めないなら、変数（とマッピング）は残し、値を既定値にする
				if v2, err2 := s.variableStore.CreateVariable(dto.Name, variable.DataType(dto.DataType), nil); err2 == nil {
					s.appLog.Warnf(logSourceProject, "変数 %s の値を読み込めないので、既定値にしました（%v）", dto.Name, err)
					v, err = v2, nil
				}
			}
			if err != nil {
				s.appLog.Warnf(logSourceProject, "変数 %s（%s）を読み込めないので、読み飛ばしました（%v）", dto.Name, dto.DataType, err)
				continue
			}
			if dto.ID != "" {
				variableIDs[dto.ID] = v.ID
			}
			if len(dto.Mappings) > 0 {
				mappings := make([]variable.ProtocolMapping, len(dto.Mappings))
				for i, m := range dto.Mappings {
					mappings[i] = variable.ProtocolMapping{
						ProtocolType: m.ProtocolType,
						MemoryArea:   m.MemoryArea,
						Address:      uint32(m.Address),
						Endianness:   m.Endianness,
						ByteOrder:    m.ByteOrder,
					}
				}
				if err := s.variableStore.SetMappings(v.ID, mappings); err != nil {
					s.appLog.Warnf(logSourceProject, "変数 %s のマッピングを読み込めないので、読み飛ばしました（%v）", dto.Name, err)
				}
			}
			for _, np := range dto.NodePublishings {
				s.variableStore.SetNodePublishing(v.ID, np.ProtocolType, &variable.NodePublishing{
					Enabled:    np.Enabled,
					AccessMode: np.AccessMode,
				})
			}
		}
	}

	for _, snap := range data.Servers {
		s.mu.Unlock()
		err := s.AddServer(snap.ProtocolType, snap.Variant)
		s.mu.Lock()
		if err != nil {
			return err
		}

		inst := s.servers[protocol.ProtocolType(snap.ProtocolType)]

		// 設定を更新
		if snap.Settings != nil && inst.factory != nil {
			newConfig, err := inst.factory.MapToConfig(snap.Variant, snap.Settings)
			if err == nil {
				if err := inst.server.UpdateConfig(newConfig); err == nil {
					inst.config = newConfig
				}
			}
		}

		// UnitID設定を復元
		if snap.UnitIDSettings != nil {
			if us, ok := inst.server.(protocol.UnitIDConfigurable); ok {
				caps := inst.factory.GetProtocolCapabilities()
				uint8Ids := make([]uint8, 0, len(snap.UnitIDSettings.DisabledIDs))
				for _, id := range snap.UnitIDSettings.DisabledIDs {
					if err := checkUnitID(caps, id); err != nil {
						s.appLog.Warnf(logSourceProject, "%s の応答しない UnitID を読み飛ばしました（%v）", inst.factory.DisplayName(), err)
						continue
					}
					uint8Ids = append(uint8Ids, uint8(id))
				}
				us.SetDisabledUnitIDs(uint8Ids)
			}
		}
	}

	// スクリプトを設定
	if data.Scripts != nil {
		s.nextOrder = 0
		s.scripts = make(map[string]*script.Script)
		for _, dto := range data.Scripts {
			interval := time.Duration(dto.IntervalMs) * time.Millisecond
			if checkScriptInterval(dto.IntervalMs) != nil {
				// 手で直したファイルなどで周期が 0 以下なら、既定の周期にする（そのまま開始するとアプリが落ちていた）
				interval = defaultScriptInterval
				s.scriptLog(dto.ID, dto.Name).Warnf("スクリプトの周期（%d ms）が使えないので、%v にしました", dto.IntervalMs, defaultScriptInterval)
			}
			sc := script.NewScript(
				dto.ID,
				dto.Name,
				dto.Code,
				interval,
				s.nextOrder,
			)
			s.scripts[dto.ID] = sc
			s.nextOrder++
		}
	}

	// モニタリング項目を設定
	if data.MonitoringItems != nil {
		s.monitoringItems = make(map[string]*MonitoringItemDTO)
		for _, item := range data.MonitoringItems {
			stored := *item
			// 変数を指す項目は、作り直した変数の ID に付け替える
			if id, ok := variableIDs[stored.VariableID]; ok && stored.Kind == MonitoringKindVariable {
				stored.VariableID = id
			}
			s.monitoringItems[stored.ID] = &stored
		}
	}

	// 外部の機器への接続先を置き換える（読み込む前の接続は閉じる）
	s.clients.replaceAll(data.Clients)

	s.notifyServerChanged()
	s.notifyVariablesChanged()
	s.notifyScriptsChanged()

	return nil
}

// checkProjectServers は、ファイルのサーバーを、この版で作れるかを確かめる（何も変えない。s.mu を持って呼ぶ）
func (s *PLCService) checkProjectServers(data *ProjectDataDTO) error {
	seen := map[string]bool{}
	for _, snap := range data.Servers {
		if _, ok := s.factories[protocol.ProtocolType(snap.ProtocolType)]; !ok {
			return fmt.Errorf("この版の Karakuri が知らないプロトコルのサーバーがあります: %s（新しい版で保存したファイルかもしれません）", snap.ProtocolType)
		}
		if seen[snap.ProtocolType] {
			return fmt.Errorf("同じプロトコルのサーバーが 2 つあります: %s", snap.ProtocolType)
		}
		seen[snap.ProtocolType] = true
	}
	return nil
}

// sortStructTypesByDependency は、構造体型を、使われる型が先に来る順に並べる（同じ段は名前の順）
func sortStructTypesByDependency(types []*variable.StructTypeDef) []*variable.StructTypeDef {
	byName := make(map[string]*variable.StructTypeDef, len(types))
	names := make([]string, 0, len(types))
	for _, st := range types {
		byName[st.Name] = st
		names = append(names, st.Name)
	}
	sort.Strings(names)

	out := make([]*variable.StructTypeDef, 0, len(types))
	done := map[string]bool{}
	var visit func(name string)
	visit = func(name string) {
		st, ok := byName[name]
		if !ok || done[name] {
			return
		}
		done[name] = true // 循環していても止まるように、先に印を付ける
		for _, f := range st.Fields {
			visit(string(structOf(f.DataType)))
		}
		out = append(out, st)
	}
	for _, n := range names {
		visit(n)
	}
	return out
}

// structOf は、型（配列なら要素の型）が構造体型ならその名前を、そうでなければ空を返す
func structOf(dt variable.DataType) variable.DataType {
	for dt.IsArrayType() {
		elem, _, err := variable.ParseArrayType(dt)
		if err != nil {
			return ""
		}
		dt = elem
	}
	if dt.IsStructType() {
		return dt
	}
	return ""
}
