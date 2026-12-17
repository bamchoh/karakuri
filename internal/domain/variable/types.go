package variable

import (
	"fmt"
	"strconv"
	"strings"
)

// DataType はIEC 61131-3データ型
type DataType string

const (
	TypeBOOL          DataType = "BOOL"          // ブール値
	TypeSINT          DataType = "SINT"          // 符号付き8ビット整数
	TypeINT           DataType = "INT"           // 符号付き16ビット整数
	TypeDINT          DataType = "DINT"          // 符号付き32ビット整数
	TypeLINT          DataType = "LINT"          // 符号付き64ビット整数
	TypeUSINT         DataType = "USINT"         // 符号なし8ビット整数
	TypeUINT          DataType = "UINT"          // 符号なし16ビット整数
	TypeUDINT         DataType = "UDINT"         // 符号なし32ビット整数
	TypeULINT         DataType = "ULINT"         // 符号なし64ビット整数
	TypeREAL          DataType = "REAL"          // 32ビット浮動小数点
	TypeLREAL         DataType = "LREAL"         // 64ビット浮動小数点
	TypeSTRING        DataType = "STRING"        // 文字列
	TypeTIME          DataType = "TIME"          // 時間間隔（ミリ秒）
	TypeDATE          DataType = "DATE"          // 日付（1970-01-01からの日数、uint32で2ワード保存）
	TypeTIME_OF_DAY   DataType = "TIME_OF_DAY"   // 1日の中の時刻（ミリ秒）
	TypeDATE_AND_TIME DataType = "DATE_AND_TIME" // 日付と時刻（1970-01-01 00:00:00からの秒数、uint32で2ワード保存）
)

// AllDataTypes はすべてのデータ型を返す
func AllDataTypes() []DataType {
	return []DataType{
		TypeBOOL, TypeSINT, TypeINT, TypeDINT, TypeLINT,
		TypeUSINT, TypeUINT, TypeUDINT, TypeULINT,
		TypeREAL, TypeLREAL, TypeSTRING,
		TypeTIME, TypeDATE, TypeTIME_OF_DAY, TypeDATE_AND_TIME,
	}
}

// WordCount はデータ型が占有するワード数を返す
func (dt DataType) WordCount() int {
	switch dt {
	case TypeBOOL, TypeSINT, TypeUSINT, TypeINT, TypeUINT:
		return 1
	case TypeDINT, TypeUDINT, TypeREAL, TypeTIME, TypeTIME_OF_DAY:
		return 2
	case TypeLREAL, TypeLINT, TypeULINT, TypeDATE, TypeDATE_AND_TIME:
		return 4
	case TypeSTRING:
		// 長さを指定しない STRING は、IEC 61131-3 の既定の長さ（80 バイト）の STRING[80] と同じに扱う
		// （以前は 1 ワードと数えるのに、レジスタには長さ付きで何ワードも書いて、隣の変数を上書きした。#154 HC14）
		return (DefaultStringLength + 1) / 2
	default:
		// STRING[n] の場合
		if dt.IsStringType() {
			maxLen, err := ParseStringType(dt)
			if err == nil {
				return (maxLen + 1) / 2 // ceil(n / 2)
			}
		}
		return 1
	}
}

// IsBitType はビット型かどうかを返す
func (dt DataType) IsBitType() bool {
	return dt == TypeBOOL
}

// IsStringType は固定長文字列型 STRING[n] かどうかを判定する
func (dt DataType) IsStringType() bool {
	s := string(dt)
	if !strings.HasPrefix(s, "STRING[") || !strings.HasSuffix(s, "]") {
		return false
	}
	inner := s[7 : len(s)-1]
	n, err := strconv.Atoi(inner)
	return err == nil && n > 0 && n <= MaxStringLength
}

// ParseStringType は STRING[n] から最大バイト長 n を取得する
func ParseStringType(dt DataType) (maxLen int, err error) {
	s := string(dt)
	if !strings.HasPrefix(s, "STRING[") || !strings.HasSuffix(s, "]") {
		return 0, fmt.Errorf("STRING の型ではありません: %s", dt)
	}
	inner := s[7 : len(s)-1]
	maxLen, err = strconv.Atoi(inner)
	if err != nil || maxLen <= 0 || maxLen > MaxStringLength {
		return 0, fmt.Errorf("STRING の長さ %s は 1〜%d にしてください", inner, MaxStringLength)
	}
	return maxLen, nil
}

// NewStringType は固定長文字列型の DataType を生成する
func NewStringType(maxLen int) DataType {
	return DataType(fmt.Sprintf("STRING[%d]", maxLen))
}

// DefaultValue はデータ型のデフォルト値を返す
func (dt DataType) DefaultValue() interface{} {
	switch dt {
	case TypeBOOL:
		return false
	case TypeSINT:
		return int8(0)
	case TypeINT:
		return int16(0)
	case TypeDINT:
		return int32(0)
	case TypeUSINT:
		return uint8(0)
	case TypeUINT:
		return uint16(0)
	case TypeUDINT:
		return uint32(0)
	case TypeLINT:
		return int64(0)
	case TypeULINT:
		return uint64(0)
	case TypeREAL:
		return float32(0)
	case TypeLREAL:
		return float64(0)
	case TypeSTRING:
		return ""
	case TypeTIME:
		return "T#0ms"
	case TypeDATE:
		return "D#1970-01-01"
	case TypeTIME_OF_DAY:
		return "TOD#00:00:00"
	case TypeDATE_AND_TIME:
		return "DT#1970-01-01-00:00:00"
	default:
		if dt.IsStringType() {
			return ""
		}
		return nil
	}
}

// IsValid はデータ型が有効かどうかを返す（スカラー型のみ）
func (dt DataType) IsValid() bool {
	// 値の変換で要素ごとに呼ばれるので、一覧（AllDataTypes()）を作らずに比べる（#154 PCP7）
	switch dt {
	case TypeBOOL, TypeSINT, TypeINT, TypeDINT, TypeLINT,
		TypeUSINT, TypeUINT, TypeUDINT, TypeULINT,
		TypeREAL, TypeLREAL, TypeSTRING,
		TypeTIME, TypeDATE, TypeTIME_OF_DAY, TypeDATE_AND_TIME:
		return true
	}
	// STRING[n] も有効なスカラー型
	return dt.IsStringType()
}

// IsArrayType は配列型かどうかを判定する
// 例: "ARRAY[0..9] OF INT", "ARRAY[0..2, 0..4] OF INT"
// 後方互換: "ARRAY[INT;10]" 形式も認識する
func (dt DataType) IsArrayType() bool {
	s := string(dt)
	if !strings.HasPrefix(s, "ARRAY[") {
		return false
	}
	// IEC 61131-3 形式: "] OF " を含む
	if strings.Contains(s, "] OF ") {
		return true
	}
	// 旧形式 (後方互換): "ARRAY[" で始まり "]" で終わる
	return strings.HasSuffix(s, "]")
}

// IsStructType は構造体型かどうかを判定する（スカラーでも配列でもない場合）
func (dt DataType) IsStructType() bool {
	return !dt.IsValid() && !dt.IsArrayType() && string(dt) != ""
}

// ParseArrayLower は配列型文字列から下限値を返す。
// 例: "ARRAY[2..9] OF INT" → (2, true)
// 後方互換の旧形式 "ARRAY[INT;10]" → (0, true) （旧形式は常に下限0）
// 配列型でない場合は (0, false)
func ParseArrayLower(dt DataType) (lower int, isArray bool) {
	s := string(dt)
	if !strings.HasPrefix(s, "ARRAY[") {
		return 0, false
	}
	// IEC 61131-3 形式: "ARRAY[n..m, ...] OF elemType"
	ofIdx := strings.Index(s, "] OF ")
	if ofIdx >= 0 {
		dimsStr := s[6:ofIdx]
		dimParts := strings.Split(dimsStr, ",")
		firstDim := strings.TrimSpace(dimParts[0])
		parts := strings.SplitN(firstDim, "..", 2)
		if len(parts) != 2 {
			return 0, false
		}
		lo, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil {
			return 0, false
		}
		return lo, true
	}
	// 旧形式（後方互換）: lower は常に 0
	if strings.HasSuffix(s, "]") {
		return 0, true
	}
	return 0, false
}

// parseArrayDimension は "lower..upper" 形式の次元文字列からサイズを返す
// 例: "0..9" → 10
func parseArrayDimension(s string) (int, error) {
	parts := strings.SplitN(strings.TrimSpace(s), "..", 2)
	if len(parts) != 2 {
		return 0, fmt.Errorf("配列の範囲 %q が読めません（「下限..上限」と書いてください）", s)
	}
	lower, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return 0, fmt.Errorf("配列の下限 %q が読めません: %w", parts[0], err)
	}
	upper, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return 0, fmt.Errorf("配列の上限 %q が読めません: %w", parts[1], err)
	}
	if upper < lower {
		return 0, fmt.Errorf("配列の上限 %d が下限 %d より小さくなっています", upper, lower)
	}
	return upper - lower + 1, nil
}

// ParseArrayType は配列型から要素型とサイズを取得する
//
// IEC 61131-3 形式:
//   - "ARRAY[0..9] OF INT"        → (TypeINT, 10, nil)
//   - "ARRAY[0..2, 0..4] OF INT"  → ("ARRAY[0..4] OF INT", 3, nil)
//
// 後方互換（旧形式）:
//   - "ARRAY[INT;10]"             → (TypeINT, 10, nil)
func ParseArrayType(dt DataType) (elementType DataType, size int, err error) {
	s := string(dt)
	if !strings.HasPrefix(s, "ARRAY[") {
		return "", 0, fmt.Errorf("配列の型ではありません: %s", dt)
	}

	// IEC 61131-3 形式: "ARRAY[dims] OF elemType"
	ofIdx := strings.Index(s, "] OF ")
	if ofIdx >= 0 {
		dimsStr := s[6:ofIdx]  // "0..9" or "0..2, 0..4"
		elemStr := s[ofIdx+5:] // "INT" or "ARRAY[0..4] OF INT"

		dimParts := strings.Split(dimsStr, ",")
		size, err = parseArrayDimension(dimParts[0])
		if err != nil {
			return "", 0, fmt.Errorf("配列の型 %q が正しくありません: %w", dt, err)
		}

		if len(dimParts) == 1 {
			// 1次元: 要素型はそのまま
			elementType = DataType(elemStr)
		} else {
			// 多次元: 残りの次元で内側の配列型を再構築
			trimmed := make([]string, len(dimParts)-1)
			for i, d := range dimParts[1:] {
				trimmed[i] = strings.TrimSpace(d)
			}
			elementType = DataType(fmt.Sprintf("ARRAY[%s] OF %s", strings.Join(trimmed, ", "), elemStr))
		}
		if !elementType.IsValid() && !elementType.IsStructType() && !elementType.IsArrayType() {
			return "", 0, fmt.Errorf("配列の要素の型が正しくありません: %s", elemStr)
		}
		return elementType, size, nil
	}

	// 旧形式（後方互換）: "ARRAY[ElementType;Size]"
	if !strings.HasSuffix(s, "]") {
		return "", 0, fmt.Errorf("配列の型が正しくありません: %s", dt)
	}
	inner := s[6 : len(s)-1] // "INT;10"
	lastSemi := strings.LastIndex(inner, ";")
	if lastSemi < 0 {
		return "", 0, fmt.Errorf("配列の型の書き方が正しくありません: %s", dt)
	}
	elementType = DataType(strings.TrimSpace(inner[:lastSemi]))
	if !elementType.IsValid() && !elementType.IsStructType() && !elementType.IsArrayType() {
		return "", 0, fmt.Errorf("配列の要素の型が正しくありません: %s", elementType)
	}
	size, err = strconv.Atoi(strings.TrimSpace(inner[lastSemi+1:]))
	if err != nil || size <= 0 {
		return "", 0, fmt.Errorf("配列の大きさが正しくありません: %s", inner[lastSemi+1:])
	}
	return elementType, size, nil
}

// NewArrayType は配列型の DataType 文字列を IEC 61131-3 形式で生成する
// 例: NewArrayType("INT", 10)              → "ARRAY[0..9] OF INT"
//
//	NewArrayType("ARRAY[0..4] OF INT", 3) → "ARRAY[0..2, 0..4] OF INT" (フラット化)
func NewArrayType(elementType DataType, size int) DataType {
	s := string(elementType)
	// 要素型が IEC 61131-3 形式の配列の場合はフラット化（多次元表記に統合）
	if ofIdx := strings.Index(s, "] OF "); strings.HasPrefix(s, "ARRAY[") && ofIdx >= 0 {
		innerDims := s[6:ofIdx]  // 内側の次元部分
		innerElem := s[ofIdx+5:] // 内側の要素型
		return DataType(fmt.Sprintf("ARRAY[0..%d, %s] OF %s", size-1, innerDims, innerElem))
	}
	return DataType(fmt.Sprintf("ARRAY[0..%d] OF %s", size-1, elementType))
}

// DefaultStringLength は長さを指定しない STRING の長さ（バイト）。IEC 61131-3 の既定と同じ
const DefaultStringLength = 80

// MaxStringLength は STRING[n] の n の上限（バイト）
const MaxStringLength = 65535

// MaxVariableWords は 1 つの変数（と構造体型）が占められるワード数の上限。
// 上限がないと、ARRAY[0..999999999] OF LREAL のような型 1 つでメモリを使い切る（#154 HC16）
const MaxVariableWords = 1 << 20

// CheckWordCount は型が占めるワード数が上限（MaxVariableWords）に収まるかを確かめる。
// 値を作る前に呼ぶ（大きすぎる型の既定値を作ろうとすると、それだけでメモリを使い切るため）
func CheckWordCount(dt DataType, resolver TypeResolver) error {
	_, err := boundedWordCount(dt, resolver)
	return err
}

// boundedWordCount は、途中で上限を超えたらエラーにしながらワード数を数える（掛け算であふれないように）
func boundedWordCount(dt DataType, resolver TypeResolver) (int, error) {
	if dt.IsArrayType() {
		elemType, size, err := ParseArrayType(dt)
		if err != nil {
			return 0, err
		}
		if size > MaxVariableWords {
			return 0, fmt.Errorf("型 %s は大きすぎます（%d ワードまで）", dt, MaxVariableWords)
		}
		ewc, err := boundedWordCount(elemType, resolver)
		if err != nil {
			return 0, err
		}
		if ewc > 0 && size > MaxVariableWords/ewc {
			return 0, fmt.Errorf("型 %s は大きすぎます（%d ワードまで）", dt, MaxVariableWords)
		}
		return ewc * size, nil
	}
	wc := dt.WordCountWithResolver(resolver)
	if wc > MaxVariableWords {
		return 0, fmt.Errorf("型 %s は大きすぎます（%d ワードまで）", dt, MaxVariableWords)
	}
	return wc, nil
}

// TypeResolver は複合型のワード数を解決するためのインターフェース
type TypeResolver interface {
	ResolveStructWordCount(typeName string) (int, error)
	ResolveStructDef(typeName string) (*StructTypeDef, error)
}

// WordCountWithResolver は構造体型を含むワード数を返す
func (dt DataType) WordCountWithResolver(resolver TypeResolver) int {
	if dt.IsArrayType() {
		elemType, size, err := ParseArrayType(dt)
		if err != nil {
			return 0
		}
		return elemType.WordCountWithResolver(resolver) * size
	}
	if dt.IsStructType() && resolver != nil {
		wc, err := resolver.ResolveStructWordCount(string(dt))
		if err != nil {
			return 0
		}
		return wc
	}
	return dt.WordCount()
}
