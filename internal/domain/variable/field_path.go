package variable

import (
	"fmt"
	"strconv"
	"strings"
)

// fieldPathSegment はフィールドパスの1要素
type fieldPathSegment struct {
	isIndex bool
	field   string
	index   int
}

// parseFieldPath はフィールドパス文字列を fieldPathSegment のスライスに分解する。
// インデックスは外部インデックス（表示ベース）。
// 例:
//
//	"speed"         → [{field:"speed"}]
//	"motor.speed"   → [{field:"motor"}, {field:"speed"}]
//	"items[2]"      → [{field:"items"}, {index:2}]
//	"items[2].name" → [{field:"items"}, {index:2}, {field:"name"}]
//	"[1]"           → [{index:1}]
//
// 読めないパス（添字が整数でない・閉じていない・名前が空）はエラーにする
// （以前は読めない添字を 0 として、別の要素に黙って書いていた。#154 HC13）
func parseFieldPath(s string) ([]fieldPathSegment, error) {
	orig := s
	var segs []fieldPathSegment
	readName := func() error {
		end := strings.IndexAny(s, ".[]")
		var name string
		if end < 0 {
			name, s = s, ""
		} else {
			name, s = s[:end], s[end:]
		}
		if name == "" {
			return fmt.Errorf("フィールドパス %q に、名前のないフィールドがあります", orig)
		}
		segs = append(segs, fieldPathSegment{field: name})
		return nil
	}
	for len(s) > 0 {
		switch s[0] {
		case '.':
			s = s[1:]
			if err := readName(); err != nil {
				return nil, err
			}
		case '[':
			end := strings.Index(s, "]")
			if end < 0 {
				return nil, fmt.Errorf("フィールドパス %q の [ が閉じていません", orig)
			}
			inner := strings.TrimSpace(s[1:end])
			idx, err := strconv.Atoi(inner)
			if err != nil {
				return nil, fmt.Errorf("フィールドパス %q の添字 %q は整数ではありません", orig, s[1:end])
			}
			segs = append(segs, fieldPathSegment{isIndex: true, index: idx})
			s = s[end+1:]
		case ']':
			return nil, fmt.Errorf("フィールドパス %q に、対になる [ のない ] があります", orig)
		default:
			// 先頭がフィールド名
			if len(segs) > 0 {
				return nil, fmt.Errorf("フィールドパス %q の ] のあとに . がありません", orig)
			}
			if err := readName(); err != nil {
				return nil, err
			}
		}
	}
	return segs, nil
}

// updateAtPath はルート値をパスに沿ってディープコピーしながら末端を newVal で置き換えた値を返す
func updateAtPath(root interface{}, path []fieldPathSegment, newVal interface{}) (interface{}, bool) {
	if len(path) == 0 {
		return newVal, true
	}
	seg := path[0]
	rest := path[1:]
	if seg.isIndex {
		arr, ok := root.([]interface{})
		if !ok {
			return nil, false
		}
		if seg.index < 0 || seg.index >= len(arr) {
			return nil, false
		}
		newArr := make([]interface{}, len(arr))
		copy(newArr, arr)
		updated, ok := updateAtPath(newArr[seg.index], rest, newVal)
		if !ok {
			return nil, false
		}
		newArr[seg.index] = updated
		return newArr, true
	}
	m, ok := root.(map[string]interface{})
	if !ok {
		return nil, false
	}
	// ないフィールドは失敗にする（足すと、あとの型変換で黙って捨てられ、書けたように見えるため）
	if _, exists := m[seg.field]; !exists {
		return nil, false
	}
	newMap := make(map[string]interface{}, len(m))
	for k, v := range m {
		newMap[k] = v
	}
	updated, ok := updateAtPath(newMap[seg.field], rest, newVal)
	if !ok {
		return nil, false
	}
	newMap[seg.field] = updated
	return newMap, true
}

// resolveExternalPathToInternal は外部インデックス（表示ベース）のパスを
// 内部インデックス（0ベース）のパスに変換する。
// 例: "ARRAY[2..9] OF INT" の場合、index=3 → index=1 (3-2=1)
// ロック済みの状態で呼ぶこと（structTypes を参照するため）
//
// パスの先の型（leaf）も返す。型をたどれなかったら（パスが型に合わないなど）known は false
func (s *VariableStore) resolveExternalPathToInternal(dataType DataType, path []fieldPathSegment) (resolved []fieldPathSegment, leaf DataType, known bool) {
	resolved = make([]fieldPathSegment, len(path))
	copy(resolved, path)
	current := dataType
	known = true
	for i, seg := range path {
		if seg.isIndex {
			lower, isArray := ParseArrayLower(current)
			if isArray {
				resolved[i].index = seg.index - lower
			}
			// 配列要素型を追跡
			elemType, _, err := ParseArrayType(current)
			if err == nil {
				current = elemType
			} else {
				known = false
			}
		} else {
			// 構造体フィールドの型を追跡
			found := false
			if current.IsStructType() {
				if st, ok := s.structTypes[string(current)]; ok {
					for _, f := range st.Fields {
						if f.Name == seg.field {
							current = f.DataType
							found = true
							break
						}
					}
				}
			}
			if !found {
				known = false
			}
		}
	}
	return resolved, current, known
}

// getAtPath はパスに沿って値を辿り、末端の値を返す（内部インデックスを使用）
func getAtPath(root interface{}, path []fieldPathSegment) (interface{}, bool) {
	if len(path) == 0 {
		return root, true
	}
	seg := path[0]
	rest := path[1:]
	if seg.isIndex {
		arr, ok := root.([]interface{})
		if !ok {
			return nil, false
		}
		if seg.index < 0 || seg.index >= len(arr) {
			return nil, false
		}
		return getAtPath(arr[seg.index], rest)
	}
	m, ok := root.(map[string]interface{})
	if !ok {
		return nil, false
	}
	val, exists := m[seg.field]
	if !exists {
		return nil, false
	}
	return getAtPath(val, rest)
}

// ReadFieldValue は変数のフィールド/要素を外部パス（表示ベース）で読む。
// fieldPath は "motor.speed", "[2]", "[1].name" などの形式
func (s *VariableStore) ReadFieldValue(name, fieldPath string) (interface{}, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	v, exists := s.byName[name]
	if !exists {
		return nil, fmt.Errorf("変数 %s がありません", name)
	}

	path, err := parseFieldPath(fieldPath)
	if err != nil {
		return nil, err
	}
	if len(path) == 0 {
		return nil, fmt.Errorf("フィールドのパスが空です")
	}

	internalPath, _, _ := s.resolveExternalPathToInternal(v.DataType, path)

	val, ok := getAtPath(v.Value, internalPath)
	if !ok {
		return nil, fmt.Errorf("変数 %[2]s にパス %[1]q がありません", fieldPath, name)
	}
	return val, nil
}

// WriteFieldValueByName は名前で変数を検索してフィールド/要素を外部パス（表示ベース）で書く。
// fieldPath は "motor.speed", "[2]", "[1].name" などの形式
func (s *VariableStore) WriteFieldValueByName(name, fieldPath string, value interface{}) error {
	v, err := s.GetVariableByName(name)
	if err != nil {
		return err
	}
	return s.UpdateFieldValue(v.ID, fieldPath, value)
}

// UpdateFieldValue は変数の特定フィールド/要素のみをアトミックに更新する。
// fieldPath は外部インデックス（表示ベース）のパス文字列
// 例: "motor.speed", "items[1]"（ARRAY[1..10] の場合）, "items[2].name"
func (s *VariableStore) UpdateFieldValue(id, fieldPath string, value interface{}) error {
	s.mu.Lock()
	v, exists := s.variables[id]
	if !exists {
		s.mu.Unlock()
		return fmt.Errorf("変数 %s がありません", id)
	}

	path, err := parseFieldPath(fieldPath)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	if len(path) == 0 {
		s.mu.Unlock()
		return fmt.Errorf("フィールドのパスが空です")
	}

	// 外部インデックス（表示ベース）を内部インデックス（0ベース）に変換
	internalPath, leafType, known := s.resolveExternalPathToInternal(v.DataType, path)

	// パスの先の型がわかれば、書く値だけを変換する（ほかの部分は変換済み）。
	// 値全体を変換し直すと、大きい配列では要素 1 つを書くのに数 ms かかった（#154 PCP7）
	if _, exists := getAtPath(v.Value, internalPath); !exists {
		s.mu.Unlock()
		return fmt.Errorf("変数 %[2]s にパス %[1]q がありません", fieldPath, id)
	}
	if known {
		leaf, err := ConvertValueWithResolver(value, leafType, s.unlocked())
		if err != nil {
			s.mu.Unlock()
			return fmt.Errorf("書き換えた値を変換できません: %w", err)
		}
		value = leaf
	}

	updated, ok := updateAtPath(v.Value, internalPath, value)
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("変数 %[2]s にパス %[1]q がありません", fieldPath, id)
	}

	converted := updated
	if !known {
		var err error
		converted, err = ConvertValueWithResolver(updated, v.DataType, s.unlocked())
		if err != nil {
			s.mu.Unlock()
			return fmt.Errorf("書き換えた値を変換できません: %w", err)
		}
	}

	v.Value = converted
	notify := s.prepareNotify(v, nil)
	s.mu.Unlock()
	notify()

	return nil
}
