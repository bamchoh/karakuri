package variable

import (
	"fmt"
	"sync"

	"github.com/google/uuid"
)

// ChangeListener は変数変更通知のリスナー
type ChangeListener interface {
	// OnVariableChanged は変数の値（またはマッピング・名前・データ型）が変わったときに呼ばれる。
	// 構造体のフィールドや配列の要素だけを書いた場合も、v.Value は変数全体の値。
	OnVariableChanged(v *Variable, mappings []ProtocolMapping)
}

// NodePublishing はノードベースプロトコルへの変数公開設定
type NodePublishing struct {
	Enabled    bool   `json:"enabled"`
	AccessMode string `json:"accessMode"` // "read" | "write" | "readwrite"
}

// VariableStore は中央変数ストア
type VariableStore struct {
	mu              sync.RWMutex
	variables       map[string]*Variable                  // id -> variable
	byName          map[string]*Variable                  // name -> variable
	mappings        map[string][]ProtocolMapping          // variableID -> mappings
	structTypes     map[string]*StructTypeDef             // 構造体型名 -> 型定義
	nodePublishings map[string]map[string]*NodePublishing // variableID -> protocolType -> NodePublishing
	listeners       []ChangeListener

	// layoutVersion は、マッピング・変数の追加と削除・変数の型・構造体型が変わるたびに増える（値の変更では変わらない）。
	// マッピングから変数を引く索引を持つ側（VariableBackedDataStore）が、作り直すかを決めるのに使う
	layoutVersion uint64
}

// NewVariableStore は新しいVariableStoreを作成する
func NewVariableStore() *VariableStore {
	return &VariableStore{
		variables:       make(map[string]*Variable),
		byName:          make(map[string]*Variable),
		mappings:        make(map[string][]ProtocolMapping),
		structTypes:     make(map[string]*StructTypeDef),
		nodePublishings: make(map[string]map[string]*NodePublishing),
	}
}

// GetNodePublishing は変数のプロトコル公開設定を取得する
func (s *VariableStore) GetNodePublishing(variableID, protocolType string) *NodePublishing {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if m, ok := s.nodePublishings[variableID]; ok {
		return m[protocolType]
	}
	return nil
}

// SetNodePublishing は変数のプロトコル公開設定を設定する
func (s *VariableStore) SetNodePublishing(variableID, protocolType string, p *NodePublishing) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.nodePublishings[variableID]; !ok {
		s.nodePublishings[variableID] = make(map[string]*NodePublishing)
	}
	s.nodePublishings[variableID][protocolType] = p
}

// GetAllNodePublishings は指定プロトコルの全変数の公開設定を返す（variableID → NodePublishing）
func (s *VariableStore) GetAllNodePublishings(protocolType string) map[string]*NodePublishing {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make(map[string]*NodePublishing)
	for varID, protocols := range s.nodePublishings {
		if np, ok := protocols[protocolType]; ok {
			result[varID] = np
		}
	}
	return result
}

// 構造体型の定義を引く TypeResolver は 2 種類ある。VariableStore 自身は TypeResolver を実装しない
// （ロックを取る・取らないを、呼び出す場所で必ず選ぶようにするため）。
//
//   - unlockedResolver: ストアのメソッドの中（mu をロック済み）で使う。ロックを取らない
//   - TypeResolver(): ストアの外で使う。引くたびに読み取りロックを取る
//
// sync.RWMutex は同じゴルーチンから重ねて取れないので、ロック済みの場所で TypeResolver() を使ってはいけない。

// unlockedResolver は、ロックを取らずに構造体型の定義を引く（mu をロック済みの場所で使う）
type unlockedResolver struct{ s *VariableStore }

func (r unlockedResolver) ResolveStructWordCount(typeName string) (int, error) {
	st, err := r.ResolveStructDef(typeName)
	if err != nil {
		return 0, err
	}
	return st.WordCount, nil
}

func (r unlockedResolver) ResolveStructDef(typeName string) (*StructTypeDef, error) {
	st, ok := r.s.structTypes[typeName]
	if !ok {
		return nil, fmt.Errorf("構造体型 %s がありません", typeName)
	}
	return st, nil
}

// lockingResolver は、引くたびに読み取りロックを取って構造体型の定義を引く（ストアの外で使う）
type lockingResolver struct{ s *VariableStore }

func (r lockingResolver) ResolveStructWordCount(typeName string) (int, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	return unlockedResolver{r.s}.ResolveStructWordCount(typeName)
}

func (r lockingResolver) ResolveStructDef(typeName string) (*StructTypeDef, error) {
	r.s.mu.RLock()
	defer r.s.mu.RUnlock()
	return unlockedResolver{r.s}.ResolveStructDef(typeName)
}

// TypeResolver は、ストアの外から構造体型の定義を引くための TypeResolver を返す。
// 値の変換（ValueToWords など）や NewStructTypeDef に渡す。
func (s *VariableStore) TypeResolver() TypeResolver {
	return lockingResolver{s}
}

// unlocked は、mu をロック済みの場所で使う TypeResolver を返す
func (s *VariableStore) unlocked() TypeResolver {
	return unlockedResolver{s}
}

// RegisterStructType は構造体型を登録する
func (s *VariableStore) RegisterStructType(def *StructTypeDef) error {
	s.mu.Lock()
	s.layoutVersion++
	defer s.mu.Unlock()

	if _, exists := s.structTypes[def.Name]; exists {
		return fmt.Errorf("構造体型 %s はすでにあります", def.Name)
	}
	s.structTypes[def.Name] = def
	return nil
}

// GetStructType は構造体型定義を取得する
func (s *VariableStore) GetStructType(name string) (*StructTypeDef, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	st, ok := s.structTypes[name]
	if !ok {
		return nil, fmt.Errorf("構造体型 %s がありません", name)
	}
	return st, nil
}

// GetAllStructTypes は全ての構造体型定義を返す
func (s *VariableStore) GetAllStructTypes() []*StructTypeDef {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*StructTypeDef, 0, len(s.structTypes))
	for _, st := range s.structTypes {
		result = append(result, st)
	}
	return result
}

// DeleteStructType は構造体型を削除する（使用中の変数がないかチェック）
func (s *VariableStore) DeleteStructType(name string) error {
	s.mu.Lock()
	s.layoutVersion++
	defer s.mu.Unlock()

	if _, ok := s.structTypes[name]; !ok {
		return fmt.Errorf("構造体型 %s がありません", name)
	}

	// 使っている変数・構造体型がないかを確かめる。配列の要素・ほかの構造体のフィールドとして使うものも数える
	// （以前は、変数の型が名前と同じときだけ断っていて、消したあとその変数に書けなくなった）
	for _, v := range s.variables {
		if s.dependsOnStruct(v.DataType, name, nil) {
			return fmt.Errorf("構造体型 %s は変数 %s が使っているので、削除できません", name, v.Name)
		}
	}
	for otherName, st := range s.structTypes {
		if otherName == name {
			continue
		}
		for _, f := range st.Fields {
			if s.dependsOnStruct(f.DataType, name, nil) {
				return fmt.Errorf("構造体型 %s は構造体型 %s が使っているので、削除できません", name, otherName)
			}
		}
	}

	delete(s.structTypes, name)
	return nil
}

// AddListener は変更リスナーを追加する
func (s *VariableStore) AddListener(l ChangeListener) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listeners = append(s.listeners, l)
}

// RemoveListener は変更リスナーを削除する
func (s *VariableStore) RemoveListener(l ChangeListener) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, listener := range s.listeners {
		if listener == l {
			s.listeners = append(s.listeners[:i], s.listeners[i+1:]...)
			return
		}
	}
}

// prepareNotify は、変数 v の変更をリスナーに通知する関数を返す（ロック済みで呼ぶ）。
// 返した関数は、ロックを外してから呼ぶ（リスナーの中から変数ストアを呼べるようにするため）。
// origin が nil でなければ、そのリスナーには通知しない（自分の書き込みを自分に戻さないため）。
func (s *VariableStore) prepareNotify(v *Variable, origin ChangeListener) func() {
	snapshot := v.Clone() // 通知はロックの外で行うので、この時点の内容のコピーを渡す
	mappings := s.getMappingsCopy(v.ID)
	listeners := make([]ChangeListener, len(s.listeners))
	copy(listeners, s.listeners)
	return func() {
		for _, l := range listeners {
			if origin != nil && l == origin {
				continue
			}
			l.OnVariableChanged(snapshot, mappings)
		}
	}
}

// generateDefaultValue はデータ型のデフォルト値を生成する（ロック済み前提）
func (s *VariableStore) generateDefaultValue(dataType DataType) (interface{}, error) {
	if dataType.IsValid() {
		return dataType.DefaultValue(), nil
	} else if dataType.IsArrayType() {
		elemType, size, err := ParseArrayType(dataType)
		if err != nil {
			return nil, err
		}
		if !elemType.IsValid() && !elemType.IsStructType() && !elemType.IsArrayType() {
			return nil, fmt.Errorf("配列の要素の型が正しくありません: %s", elemType)
		}
		arr := make([]interface{}, size)
		for i := range arr {
			elemVal, err := s.generateDefaultValue(elemType)
			if err != nil {
				return nil, err
			}
			arr[i] = elemVal
		}
		return arr, nil
	} else if dataType.IsStructType() {
		st, ok := s.structTypes[string(dataType)]
		if !ok {
			return nil, fmt.Errorf("構造体型 %s がありません", dataType)
		}
		return st.DefaultValueWithResolver(s.unlocked()), nil
	}
	return nil, fmt.Errorf("データ型が正しくありません: %s", dataType)
}

// UpdateMetadata は変数の名前とデータタイプを更新する
// データタイプが変更された場合は値をデフォルト値にリセットする
func (s *VariableStore) UpdateMetadata(id string, newName string, newDataType DataType) (*Variable, error) {
	s.mu.Lock()
	s.layoutVersion++

	v, exists := s.variables[id]
	if !exists {
		s.mu.Unlock()
		return nil, fmt.Errorf("変数 %s がありません", id)
	}

	// 名前変更の場合は重複チェック
	if newName != v.Name {
		if err := CheckName(newName); err != nil {
			s.mu.Unlock()
			return nil, err
		}
		if _, nameExists := s.byName[newName]; nameExists {
			s.mu.Unlock()
			return nil, fmt.Errorf("変数 %s はすでにあります", newName)
		}
	}

	// データタイプ変更の場合は値をデフォルト値にリセット。
	// 型を確かめてから名前を変える（型が使えないときに、名前だけ変わらないように）
	var newValue interface{}
	if newDataType != v.DataType {
		if err := CheckWordCount(newDataType, s.unlocked()); err != nil {
			s.mu.Unlock()
			return nil, err
		}
		nv, err := s.generateDefaultValue(newDataType)
		if err != nil {
			s.mu.Unlock()
			return nil, fmt.Errorf("%s の既定値を作れません: %w", newDataType, err)
		}
		newValue = nv
	}

	if newName != v.Name {
		delete(s.byName, v.Name)
		v.Name = newName
		s.byName[newName] = v
	}
	if newDataType != v.DataType {
		v.DataType = newDataType
		v.Value = newValue
	}

	notify := s.prepareNotify(v, nil)
	s.mu.Unlock()
	notify()

	return v.Clone(), nil
}

// CreateVariable は新しい変数を作成する
func (s *VariableStore) CreateVariable(name string, dataType DataType, initialValue interface{}) (*Variable, error) {
	s.mu.Lock()
	s.layoutVersion++
	defer s.mu.Unlock()

	if err := CheckName(name); err != nil {
		return nil, err
	}
	if _, exists := s.byName[name]; exists {
		return nil, fmt.Errorf("変数 %s はすでにあります", name)
	}
	if err := CheckWordCount(dataType, s.unlocked()); err != nil {
		return nil, err
	}

	var value interface{}

	if dataType.IsValid() {
		// スカラー型
		if initialValue == nil {
			value = dataType.DefaultValue()
		} else {
			// 初期値を指定したのに変換できない（型に収まらないなど）なら、既定値にせずエラーにする
			converted, err := ConvertValue(initialValue, dataType)
			if err != nil {
				return nil, fmt.Errorf("初期値を %s にできません: %w", dataType, err)
			}
			value = converted
		}
	} else if dataType.IsArrayType() {
		// 配列型
		elemType, size, err := ParseArrayType(dataType)
		if err != nil {
			return nil, err
		}
		if !elemType.IsValid() && !elemType.IsStructType() && !elemType.IsArrayType() {
			return nil, fmt.Errorf("配列の要素の型が正しくありません: %s", elemType)
		}
		if initialValue == nil {
			arr := make([]interface{}, size)
			for i := range arr {
				elemVal, genErr := s.generateDefaultValue(elemType)
				if genErr != nil {
					return nil, genErr
				}
				arr[i] = elemVal
			}
			value = arr
		} else {
			// スカラーと同じく、変換できない初期値はエラーにする（黙って既定値にしない。#154 HC11）
			converted, err := ConvertValueWithResolver(initialValue, dataType, s.unlocked())
			if err != nil {
				return nil, fmt.Errorf("初期値を %s にできません: %w", dataType, err)
			}
			value = converted
		}
	} else if dataType.IsStructType() {
		// 構造体型
		st, ok := s.structTypes[string(dataType)]
		if !ok {
			return nil, fmt.Errorf("構造体型 %s がありません", dataType)
		}
		if initialValue == nil {
			value = st.DefaultValueWithResolver(s.unlocked())
		} else {
			converted, err := ConvertValueWithResolver(initialValue, dataType, s.unlocked())
			if err != nil {
				return nil, fmt.Errorf("初期値を %s にできません: %w", dataType, err)
			}
			value = converted
		}
	} else {
		return nil, fmt.Errorf("データ型が正しくありません: %s", dataType)
	}

	v := &Variable{
		ID:       uuid.New().String(),
		Name:     name,
		DataType: dataType,
		Value:    value,
	}

	s.variables[v.ID] = v
	s.byName[v.Name] = v
	s.mappings[v.ID] = nil

	return v.Clone(), nil
}

// GetVariable はIDで変数を取得する。
//
// 変数を返すメソッド（GetVariable / GetVariableByName / GetAllVariables / FindVariableByMapping）と
// リスナーへの通知は、その時点の内容のコピーを渡す。ストアの中の変数は、ロックの中でしか読み書きしない
// （呼び出し側がロックの外で読んでいる間に、別の書き込みが入っても競合しないようにするため）。
// 値（配列・構造体）そのものは書き換えず、更新のたびに新しい値に差し替えるので、コピーは浅くてよい。
func (s *VariableStore) GetVariable(id string) (*Variable, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	v, exists := s.variables[id]
	if !exists {
		return nil, fmt.Errorf("変数 %s がありません", id)
	}
	return v.Clone(), nil
}

// GetVariableByName は名前で変数を取得する
func (s *VariableStore) GetVariableByName(name string) (*Variable, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	v, exists := s.byName[name]
	if !exists {
		return nil, fmt.Errorf("変数 %s がありません", name)
	}
	return v.Clone(), nil
}

// GetAllVariables はすべての変数を取得する
func (s *VariableStore) GetAllVariables() []*Variable {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make([]*Variable, 0, len(s.variables))
	for _, v := range s.variables {
		result = append(result, v.Clone())
	}
	return result
}

// UpdateValue は変数の値を更新する
func (s *VariableStore) UpdateValue(id string, value interface{}) error {
	return s.UpdateValueFrom(id, value, nil)
}

// UpdateValueFrom は変数の値を更新し、origin 以外のリスナーに通知する。
// 変数と外部の値（レジスタなど）を同期するリスナーが、自分が持ち込んだ変更を
// 自分に通知させない（書き戻さない）ために使う。origin が nil なら全リスナーに通知する。
func (s *VariableStore) UpdateValueFrom(id string, value interface{}, origin ChangeListener) error {
	notify, err := s.UpdateValueDeferred(id, value, origin)
	if err != nil {
		return err
	}
	notify()
	return nil
}

// UpdateValueDeferred は UpdateValueFrom と同じく値を更新するが、リスナーへの通知はせず、
// 通知する関数を返す（呼ぶ側が、自分のロックを外してから呼ぶ）。
// 変数とレジスタの同期が、レジスタの読み取りと変数の更新を 1 つのロックの中で行うために使う
// （通知の先でほかの同期がロックを取るので、ロックを持ったまま通知すると待ち合う）
func (s *VariableStore) UpdateValueDeferred(id string, value interface{}, origin ChangeListener) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, exists := s.variables[id]
	if !exists {
		return nil, fmt.Errorf("変数 %s がありません", id)
	}

	converted, err := ConvertValueWithResolver(value, v.DataType, s.unlocked())
	if err != nil {
		return nil, fmt.Errorf("%s に書けません: %w", v.Name, err)
	}

	v.Value = converted
	return s.prepareNotify(v, origin), nil
}

// UpdateDecodedValueDeferred は UpdateValueDeferred と同じだが、value を型に合わせて変換しない。
// value は、いまの変数の型で DecodeWords が返した値に限る（DecodeWords の値は変換済みの形。
// TestDecodeWords_AlreadyConverted）。大きい配列では、変換し直すだけで数 ms かかった（#154 PCP7）
//
// dataType は、value を読んだときの型。そのあとで変数の型が変わっていたら、変換して確かめる
func (s *VariableStore) UpdateDecodedValueDeferred(id string, dataType DataType, value interface{}, origin ChangeListener) (func(), error) {
	s.mu.Lock()
	v, exists := s.variables[id]
	if !exists {
		s.mu.Unlock()
		return nil, fmt.Errorf("変数 %s がありません", id)
	}
	if v.DataType != dataType {
		s.mu.Unlock()
		return s.UpdateValueDeferred(id, value, origin)
	}
	defer s.mu.Unlock()
	v.Value = value
	return s.prepareNotify(v, origin), nil
}

// UpdateDecodedElementsDeferred は、配列の変数の first 番目（0 始まり）からの要素を elems で置き換える
// （ほかの要素は、いまの値のまま）。elems は、要素の型で DecodeWords が返した値に限る。
// レジスタの一部が書かれたとき、大きい配列の全体を読み直さないために使う（#154 PCP7）。
// 変数の型が dataType でない・要素の範囲が合わないときはエラー（呼ぶ側は、全体を読み直す）
func (s *VariableStore) UpdateDecodedElementsDeferred(id string, dataType DataType, first int, elems []interface{}, origin ChangeListener) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, exists := s.variables[id]
	if !exists {
		return nil, fmt.Errorf("変数 %s がありません", id)
	}
	arr, ok := v.Value.([]interface{})
	if v.DataType != dataType || !ok || first < 0 || first+len(elems) > len(arr) {
		return nil, fmt.Errorf("変数 %s の要素を置き換えられません", v.Name)
	}
	next := make([]interface{}, len(arr))
	copy(next, arr)
	copy(next[first:], elems)
	v.Value = next
	return s.prepareNotify(v, origin), nil
}

// UpdateValueByName は名前で変数の値を更新する
func (s *VariableStore) UpdateValueByName(name string, value interface{}) error {
	s.mu.RLock()
	v, exists := s.byName[name]
	if !exists {
		s.mu.RUnlock()
		return fmt.Errorf("変数 %s がありません", name)
	}
	id := v.ID
	s.mu.RUnlock()

	return s.UpdateValue(id, value)
}

// DeleteVariable は変数を削除する
func (s *VariableStore) DeleteVariable(id string) error {
	s.mu.Lock()
	s.layoutVersion++
	defer s.mu.Unlock()

	v, exists := s.variables[id]
	if !exists {
		return fmt.Errorf("変数 %s がありません", id)
	}

	delete(s.byName, v.Name)
	delete(s.variables, id)
	delete(s.mappings, id)
	delete(s.nodePublishings, id)

	return nil
}

// GetMappings は変数のマッピングを取得する
func (s *VariableStore) GetMappings(variableID string) []ProtocolMapping {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.getMappingsCopy(variableID)
}

// getMappingsCopy はマッピングのコピーを返す（ロック済み前提）
func (s *VariableStore) getMappingsCopy(variableID string) []ProtocolMapping {
	mappings := s.mappings[variableID]
	if mappings == nil {
		return nil
	}
	result := make([]ProtocolMapping, len(mappings))
	copy(result, mappings)
	return result
}

// SetMappings は変数のマッピングを設定する
func (s *VariableStore) SetMappings(variableID string, mappings []ProtocolMapping) error {
	s.mu.Lock()
	s.layoutVersion++
	if _, exists := s.variables[variableID]; !exists {
		s.mu.Unlock()
		return fmt.Errorf("変数 %s がありません", variableID)
	}

	s.mappings[variableID] = mappings

	// マッピング変更時に現在の値をリスナーに通知
	v := s.variables[variableID]
	notify := s.prepareNotify(v, nil)
	s.mu.Unlock()
	notify()

	return nil
}

// FindVariableByMapping はプロトコル・エリア・アドレスに対応する変数を検索する
func (s *VariableStore) FindVariableByMapping(protocolType, area string, address uint32) (*Variable, *ProtocolMapping) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for varID, mappings := range s.mappings {
		for i := range mappings {
			m := mappings[i]
			if m.ProtocolType == protocolType && m.MemoryArea == area {
				v := s.variables[varID]
				wordCount := v.DataType.WordCountWithResolver(s.unlocked())
				// アドレス範囲内かチェック
				if address >= m.Address && address < m.Address+uint32(wordCount) {
					return v.Clone(), &m
				}
			}
		}
	}
	return nil, nil
}

// MappedVariable は、あるプロトコルにマッピングした変数の、マッピング 1 つ分
type MappedVariable struct {
	VariableID string
	DataType   DataType
	WordCount  int // 変数が占めるワード数
	Mapping    ProtocolMapping
}

// LayoutVersion は、マッピング・変数の追加と削除・変数の型・構造体型の版を返す（値の変更では変わらない）
func (s *VariableStore) LayoutVersion() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.layoutVersion
}

// MappingIndex は、protocolType にマッピングした変数の一覧と、その時点の版（LayoutVersion）を返す。
// 版が変わるまで、一覧はそのまま使える
func (s *VariableStore) MappingIndex(protocolType string) (uint64, []MappedVariable) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var result []MappedVariable
	for varID, mappings := range s.mappings {
		v, ok := s.variables[varID]
		if !ok {
			continue
		}
		for _, m := range mappings {
			if m.ProtocolType == protocolType {
				result = append(result, MappedVariable{
					VariableID: varID,
					DataType:   v.DataType,
					WordCount:  v.DataType.WordCountWithResolver(s.unlocked()),
					Mapping:    m,
				})
			}
		}
	}
	return s.layoutVersion, result
}

// GetAllMappingsForProtocol は指定プロトコルの全マッピングを返す
func (s *VariableStore) GetAllMappingsForProtocol(protocolType string) map[string][]ProtocolMapping {
	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make(map[string][]ProtocolMapping)
	for varID, mappings := range s.mappings {
		for _, m := range mappings {
			if m.ProtocolType == protocolType {
				result[varID] = append(result[varID], m)
			}
		}
	}
	return result
}

// Snapshot は変数ストアの状態をスナップショットとして返す
func (s *VariableStore) Snapshot() map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()

	vars := make([]map[string]interface{}, 0, len(s.variables))
	for _, v := range s.variables {
		varData := map[string]interface{}{
			"id":       v.ID,
			"name":     v.Name,
			"dataType": string(v.DataType),
			"value":    v.Value,
		}
		if mappings, ok := s.mappings[v.ID]; ok && len(mappings) > 0 {
			mappingData := make([]map[string]interface{}, len(mappings))
			for i, m := range mappings {
				mappingData[i] = map[string]interface{}{
					"protocolType": m.ProtocolType,
					"memoryArea":   m.MemoryArea,
					"address":      m.Address,
					"endianness":   m.Endianness,
				}
				if m.ByteOrder != "" {
					mappingData[i]["byteOrder"] = m.ByteOrder
				}
			}
			varData["mappings"] = mappingData
		}
		vars = append(vars, varData)
	}

	// 構造体型定義
	structTypesData := make([]map[string]interface{}, 0, len(s.structTypes))
	for _, st := range s.structTypes {
		fieldsData := make([]map[string]interface{}, len(st.Fields))
		for i, f := range st.Fields {
			fieldsData[i] = map[string]interface{}{
				"name":     f.Name,
				"dataType": string(f.DataType),
			}
		}
		structTypesData = append(structTypesData, map[string]interface{}{
			"name":   st.Name,
			"fields": fieldsData,
		})
	}

	// nodePublishings
	npData := make(map[string]interface{})
	for varID, protocols := range s.nodePublishings {
		perProtocol := make(map[string]interface{})
		for pt, np := range protocols {
			perProtocol[pt] = map[string]interface{}{
				"enabled":    np.Enabled,
				"accessMode": np.AccessMode,
			}
		}
		npData[varID] = perProtocol
	}

	return map[string]interface{}{
		"variables":       vars,
		"structTypes":     structTypesData,
		"nodePublishings": npData,
	}
}

// Restore はスナップショットから状態を復元する
func (s *VariableStore) Restore(data map[string]interface{}) error {
	s.mu.Lock()
	s.layoutVersion++
	defer s.mu.Unlock()

	s.variables = make(map[string]*Variable)
	s.byName = make(map[string]*Variable)
	s.mappings = make(map[string][]ProtocolMapping)
	s.structTypes = make(map[string]*StructTypeDef)
	s.nodePublishings = make(map[string]map[string]*NodePublishing)

	// 構造体型定義を先に復元
	if stData, ok := data["structTypes"].([]interface{}); ok {
		for _, item := range stData {
			stMap, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			name, _ := stMap["name"].(string)
			fieldsData, _ := stMap["fields"].([]interface{})
			fields := make([]StructField, 0, len(fieldsData))
			for _, fItem := range fieldsData {
				fMap, ok := fItem.(map[string]interface{})
				if !ok {
					continue
				}
				fName, _ := fMap["name"].(string)
				fType, _ := fMap["dataType"].(string)
				fields = append(fields, StructField{
					Name:     fName,
					DataType: DataType(fType),
				})
			}
			def, err := NewStructTypeDef(name, fields, s.unlocked())
			if err != nil {
				continue
			}
			s.structTypes[name] = def
		}
	}

	vars, ok := data["variables"].([]interface{})
	if !ok {
		return nil // variablesがなくても構造体型定義のみ復元は成功
	}

	for _, item := range vars {
		vMap, ok := item.(map[string]interface{})
		if !ok {
			continue
		}

		id, _ := vMap["id"].(string)
		name, _ := vMap["name"].(string)
		dataType, _ := vMap["dataType"].(string)
		value := vMap["value"]

		if id == "" {
			id = uuid.New().String()
		}

		dt := DataType(dataType)
		var finalValue interface{}
		if dt.IsArrayType() || dt.IsStructType() {
			// 配列・構造体はJSONデシリアライズ済みの値をそのまま使う
			finalValue = value
		} else {
			converted, err := ConvertValue(value, dt)
			if err != nil {
				converted = dt.DefaultValue()
			}
			finalValue = converted
		}

		v := &Variable{
			ID:       id,
			Name:     name,
			DataType: dt,
			Value:    finalValue,
		}

		s.variables[id] = v
		s.byName[name] = v

		// マッピングの復元
		if mappingsData, ok := vMap["mappings"].([]interface{}); ok {
			mappings := make([]ProtocolMapping, 0, len(mappingsData))
			for _, mItem := range mappingsData {
				mMap, ok := mItem.(map[string]interface{})
				if !ok {
					continue
				}
				protocolType, _ := mMap["protocolType"].(string)
				memoryArea, _ := mMap["memoryArea"].(string)
				address, _ := mMap["address"].(float64)
				endianness, _ := mMap["endianness"].(string)
				byteOrder, _ := mMap["byteOrder"].(string)

				mappings = append(mappings, ProtocolMapping{
					ProtocolType: protocolType,
					MemoryArea:   memoryArea,
					Address:      uint32(address),
					Endianness:   endianness,
					ByteOrder:    byteOrder,
				})
			}
			s.mappings[id] = mappings
		}
	}

	// nodePublishings の復元
	if npData, ok := data["nodePublishings"].(map[string]interface{}); ok {
		for varID, protocols := range npData {
			protocolsMap, ok := protocols.(map[string]interface{})
			if !ok {
				continue
			}
			s.nodePublishings[varID] = make(map[string]*NodePublishing)
			for pt, npRaw := range protocolsMap {
				npMap, ok := npRaw.(map[string]interface{})
				if !ok {
					continue
				}
				enabled, _ := npMap["enabled"].(bool)
				accessMode, _ := npMap["accessMode"].(string)
				s.nodePublishings[varID][pt] = &NodePublishing{
					Enabled:    enabled,
					AccessMode: accessMode,
				}
			}
		}
	}

	return nil
}

// ---- フィールドパス操作 ----

// ClearAll はすべての変数をクリアする
func (s *VariableStore) ClearAll() {
	s.mu.Lock()
	s.layoutVersion++
	defer s.mu.Unlock()

	s.variables = make(map[string]*Variable)
	s.byName = make(map[string]*Variable)
	s.mappings = make(map[string][]ProtocolMapping)
	s.structTypes = make(map[string]*StructTypeDef)
	s.nodePublishings = make(map[string]map[string]*NodePublishing)
}
