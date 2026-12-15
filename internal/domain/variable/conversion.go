package variable

import (
	"encoding/binary"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ConvertValue は値を指定されたデータ型に変換する
func ConvertValue(value interface{}, dataType DataType) (interface{}, error) {
	switch dataType {
	case TypeBOOL:
		switch v := value.(type) {
		case bool:
			return v, nil
		case float64:
			return v != 0, nil
		case int:
			return v != 0, nil
		case int64:
			return v != 0, nil
		}
	case TypeSINT:
		return convertInt(value, dataType, 8, func(b uint64) interface{} { return int8(b) })
	case TypeINT:
		return convertInt(value, dataType, 16, func(b uint64) interface{} { return int16(b) })
	case TypeDINT:
		return convertInt(value, dataType, 32, func(b uint64) interface{} { return int32(b) })
	case TypeLINT:
		if v, ok := value.(string); ok {
			// JSONを文字列で転送した場合（精度損失防止）
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return int64(0), fmt.Errorf("cannot parse %q as LINT: %w", v, err)
			}
			return n, nil
		}
		return convertInt(value, dataType, 64, func(b uint64) interface{} { return int64(b) })
	case TypeUSINT:
		return convertInt(value, dataType, 8, func(b uint64) interface{} { return uint8(b) })
	case TypeUINT:
		return convertInt(value, dataType, 16, func(b uint64) interface{} { return uint16(b) })
	case TypeUDINT:
		return convertInt(value, dataType, 32, func(b uint64) interface{} { return uint32(b) })
	case TypeULINT:
		if v, ok := value.(string); ok {
			// JSONを文字列で転送した場合（精度損失防止）
			n, err := strconv.ParseUint(v, 10, 64)
			if err != nil {
				return uint64(0), fmt.Errorf("cannot parse %q as ULINT: %w", v, err)
			}
			return n, nil
		}
		return convertInt(value, dataType, 64, func(b uint64) interface{} { return b })
	case TypeREAL:
		f, ok := toFloat(value)
		if !ok {
			break
		}
		if math.Abs(f) > math.MaxFloat32 && !math.IsInf(f, 0) {
			return nil, fmt.Errorf("値 %v は REAL（32 ビットの実数）に収まりません", f)
		}
		return float32(f), nil
	case TypeLREAL:
		if f, ok := toFloat(value); ok {
			return f, nil
		}
	case TypeSTRING:
		switch v := value.(type) {
		case string:
			return v, nil
		}
	case TypeTIME, TypeDATE, TypeTIME_OF_DAY, TypeDATE_AND_TIME:
		// 時間・日付型は文字列形式で保持する。読めない文字列は断る
		// （以前はそのまま持ち、レジスタには 0 を書いていた）
		switch v := value.(type) {
		case string:
			if err := checkTimeText(v, dataType); err != nil {
				return nil, err
			}
			return v, nil
		}
	}

	// STRING[n] 型
	if dataType.IsStringType() {
		switch v := value.(type) {
		case string:
			maxLen, _ := ParseStringType(dataType)
			return truncateBytes(v, maxLen), nil
		}
		return nil, fmt.Errorf("cannot convert %T to %s", value, dataType)
	}

	// 配列型
	if dataType.IsArrayType() {
		return convertArrayValue(value, dataType)
	}

	// 構造体型（map[string]interface{}ならそのまま受け入れ）
	if dataType.IsStructType() {
		if m, ok := value.(map[string]interface{}); ok {
			return m, nil
		}
		return nil, fmt.Errorf("cannot convert %T to struct %s", value, dataType)
	}

	return nil, fmt.Errorf("cannot convert %T to %s", value, dataType)
}

// ConvertValueWithResolver はresolver付きで値を再帰的に変換する
// 構造体フィールドや配列要素の型変換を正しく行う
func ConvertValueWithResolver(value interface{}, dataType DataType, resolver TypeResolver) (interface{}, error) {
	// スカラー型はConvertValueと同じ
	if dataType.IsValid() {
		return ConvertValue(value, dataType)
	}

	// 配列型
	if dataType.IsArrayType() {
		elemType, size, err := ParseArrayType(dataType)
		if err != nil {
			return nil, err
		}
		arr, ok := value.([]interface{})
		if !ok {
			return nil, fmt.Errorf("array value must be []interface{}, got %T", value)
		}
		if len(arr) != size {
			return nil, fmt.Errorf("array size mismatch: expected %d, got %d", size, len(arr))
		}
		result := make([]interface{}, size)
		for i, v := range arr {
			converted, err := ConvertValueWithResolver(v, elemType, resolver)
			if err != nil {
				return nil, fmt.Errorf("element[%d]: %w", i, err)
			}
			result[i] = converted
		}
		return result, nil
	}

	// 構造体型
	if dataType.IsStructType() && resolver != nil {
		m, ok := value.(map[string]interface{})
		if !ok {
			return nil, fmt.Errorf("cannot convert %T to struct %s", value, dataType)
		}
		structDef, err := resolver.ResolveStructDef(string(dataType))
		if err != nil {
			return nil, fmt.Errorf("unknown struct type: %s", dataType)
		}
		result := make(map[string]interface{})
		for _, field := range structDef.Fields {
			fieldVal, exists := m[field.Name]
			if !exists {
				result[field.Name] = field.DataType.DefaultValue()
				continue
			}
			// 変換できない値はエラーにする（黙って既定値にすると、書き込みが成功したように見える）
			converted, err := ConvertValueWithResolver(fieldVal, field.DataType, resolver)
			if err != nil {
				return nil, fmt.Errorf("field %s: %w", field.Name, err)
			}
			result[field.Name] = converted
		}
		return result, nil
	}

	return ConvertValue(value, dataType)
}

// convertArrayValue は配列型の値を変換する
func convertArrayValue(value interface{}, dt DataType) (interface{}, error) {
	elemType, size, err := ParseArrayType(dt)
	if err != nil {
		return nil, err
	}

	arr, ok := value.([]interface{})
	if !ok {
		return nil, fmt.Errorf("array value must be []interface{}, got %T", value)
	}
	if len(arr) != size {
		return nil, fmt.Errorf("array size mismatch: expected %d, got %d", size, len(arr))
	}

	result := make([]interface{}, size)
	for i, v := range arr {
		converted, err := ConvertValue(v, elemType)
		if err != nil {
			return nil, fmt.Errorf("element[%d]: %w", i, err)
		}
		result[i] = converted
	}
	return result, nil
}

// ValueToWords は変数の値をワード列に変換する（ビッグエンディアン）
func ValueToWords(value interface{}, dataType DataType, endianness string) []uint16 {
	switch dataType {
	case TypeBOOL:
		if val, ok := value.(bool); ok && val {
			return []uint16{1}
		}
		return []uint16{0}
	case TypeSINT:
		if val, ok := value.(int8); ok {
			return []uint16{uint16(val)}
		}
	case TypeINT:
		if val, ok := value.(int16); ok {
			return []uint16{uint16(val)}
		}
	case TypeUSINT:
		if val, ok := value.(uint8); ok {
			return []uint16{uint16(val)}
		}
	case TypeUINT:
		if val, ok := value.(uint16); ok {
			return []uint16{val}
		}
	case TypeDINT:
		if val, ok := value.(int32); ok {
			return uint32ToWords(uint32(val), endianness)
		}
	case TypeUDINT:
		if val, ok := value.(uint32); ok {
			return uint32ToWords(val, endianness)
		}
	case TypeREAL:
		if val, ok := value.(float32); ok {
			bits := math.Float32bits(val)
			return uint32ToWords(bits, endianness)
		}
	case TypeLREAL:
		if val, ok := value.(float64); ok {
			bits := math.Float64bits(val)
			return uint64ToWords(bits, endianness)
		}
	case TypeLINT:
		if val, ok := value.(int64); ok {
			return uint64ToWords(uint64(val), endianness)
		}
	case TypeULINT:
		if val, ok := value.(uint64); ok {
			return uint64ToWords(val, endianness)
		}
	case TypeSTRING:
		if val, ok := value.(string); ok {
			return stringToWords(val)
		}
	case TypeTIME:
		// TIME型: 文字列をミリ秒(int32)に変換して2ワードで保存
		if val, ok := value.(string); ok {
			ms, err := ParseTIME(val)
			if err == nil {
				return uint32ToWords(uint32(ms), endianness)
			}
		}
		return []uint16{0, 0}
	case TypeDATE:
		// DATE型: 文字列をUnix秒(uint64)に変換して4ワードで保存
		if val, ok := value.(string); ok {
			days, err := ParseDATE(val)
			if err == nil {
				return uint64ToWords(days, endianness)
			}
		}
		return []uint16{0, 0, 0, 0}
	case TypeTIME_OF_DAY:
		// TIME_OF_DAY型: 文字列をミリ秒(uint32)に変換して2ワードで保存
		if val, ok := value.(string); ok {
			ms, err := ParseTIME_OF_DAY(val)
			if err == nil {
				return uint32ToWords(ms, endianness)
			}
		}
		return []uint16{0, 0}
	case TypeDATE_AND_TIME:
		// DATE_AND_TIME型: 文字列をUnix秒(uint64)に変換して4ワードで保存
		if val, ok := value.(string); ok {
			timestamp, err := ParseDATE_AND_TIME(val)
			if err == nil {
				return uint64ToWords(timestamp, endianness)
			}
		}
		return []uint16{0, 0, 0, 0}
	}

	// STRING[n] 型
	if dataType.IsStringType() {
		if val, ok := value.(string); ok {
			maxLen, err := ParseStringType(dataType)
			if err == nil {
				return stringToWordsFixed(val, maxLen)
			}
		}
	}

	return []uint16{0}
}

// WordsToValue はワード列を変数の値に変換する
func WordsToValue(words []uint16, dataType DataType, endianness string) (interface{}, error) {
	if len(words) == 0 {
		return dataType.DefaultValue(), nil
	}

	switch dataType {
	case TypeBOOL:
		return words[0] != 0, nil
	case TypeSINT:
		return int8(words[0]), nil
	case TypeINT:
		return int16(words[0]), nil
	case TypeUSINT:
		return uint8(words[0]), nil
	case TypeUINT:
		return words[0], nil
	case TypeDINT:
		if len(words) < 2 {
			return int32(int16(words[0])), nil
		}
		return int32(wordsToUint32(words[:2], endianness)), nil
	case TypeUDINT:
		if len(words) < 2 {
			return uint32(words[0]), nil
		}
		return wordsToUint32(words[:2], endianness), nil
	case TypeREAL:
		if len(words) < 2 {
			return float32(0), nil
		}
		bits := wordsToUint32(words[:2], endianness)
		return math.Float32frombits(bits), nil
	case TypeLREAL:
		if len(words) < 4 {
			return float64(0), nil
		}
		bits := wordsToUint64(words[:4], endianness)
		return math.Float64frombits(bits), nil
	case TypeLINT:
		if len(words) < 4 {
			return int64(0), nil
		}
		return int64(wordsToUint64(words[:4], endianness)), nil
	case TypeULINT:
		if len(words) < 4 {
			return uint64(0), nil
		}
		return wordsToUint64(words[:4], endianness), nil
	case TypeSTRING:
		return wordsToString(words), nil
	case TypeTIME:
		// TIME型: 2ワードからミリ秒(int32)に変換して文字列形式で返す
		if len(words) < 2 {
			return "T#0ms", nil
		}
		ms := int32(wordsToUint32(words[:2], endianness))
		return FormatTIME(ms), nil
	case TypeDATE:
		// DATE型: 4ワードからUnix秒(uint64)に変換して文字列形式で返す
		if len(words) < 4 {
			return "D#1970-01-01", nil
		}
		days := wordsToUint64(words[:4], endianness)
		return FormatDATE(days), nil
	case TypeTIME_OF_DAY:
		// TIME_OF_DAY型: 2ワードからミリ秒(uint32)に変換して文字列形式で返す
		if len(words) < 2 {
			return "TOD#00:00:00", nil
		}
		ms := wordsToUint32(words[:2], endianness)
		return FormatTIME_OF_DAY(ms), nil
	case TypeDATE_AND_TIME:
		// DATE_AND_TIME型: 4ワードからUnix秒(uint64)に変換して文字列形式で返す
		if len(words) < 4 {
			return "DT#1970-01-01-00:00:00", nil
		}
		timestamp := wordsToUint64(words[:4], endianness)
		return FormatDATE_AND_TIME(timestamp), nil
	}

	// STRING[n] 型
	if dataType.IsStringType() {
		maxLen, err := ParseStringType(dataType)
		if err == nil {
			return wordsToStringFixed(words, maxLen), nil
		}
	}

	return nil, fmt.Errorf("unsupported data type: %s", dataType)
}

// ValueToBool は変数の値をブール値に変換する
func ValueToBool(value interface{}, dataType DataType) bool {
	switch dataType {
	case TypeBOOL:
		if val, ok := value.(bool); ok {
			return val
		}
	default:
		words := ValueToWords(value, dataType, "big")
		if len(words) > 0 {
			return words[0] != 0
		}
	}
	return false
}

// uint32ToWords は32ビット値を2ワードに分割する
func uint32ToWords(val uint32, endianness string) []uint16 {
	hi := uint16(val >> 16)
	lo := uint16(val & 0xFFFF)
	if endianness == "little" {
		return []uint16{lo, hi}
	}
	// ビッグエンディアン: 上位ワードが先
	return []uint16{hi, lo}
}

// uint64ToWords は64ビット値を4ワードに分割する
func uint64ToWords(val uint64, endianness string) []uint16 {
	w0 := uint16(val >> 48)
	w1 := uint16(val >> 32)
	w2 := uint16(val >> 16)
	w3 := uint16(val)
	if endianness == "little" {
		return []uint16{w3, w2, w1, w0}
	}
	return []uint16{w0, w1, w2, w3}
}

// wordsToUint32 は2ワードを32ビット値に結合する
func wordsToUint32(words []uint16, endianness string) uint32 {
	if endianness == "little" {
		return uint32(words[1])<<16 | uint32(words[0])
	}
	return uint32(words[0])<<16 | uint32(words[1])
}

// wordsToUint64 は4ワードを64ビット値に結合する
func wordsToUint64(words []uint16, endianness string) uint64 {
	if endianness == "little" {
		return uint64(words[3])<<48 | uint64(words[2])<<32 | uint64(words[1])<<16 | uint64(words[0])
	}
	return uint64(words[0])<<48 | uint64(words[1])<<32 | uint64(words[2])<<16 | uint64(words[3])
}

// stringToWords は文字列をワード列に変換する（長さプレフィックス付き）
func stringToWords(s string) []uint16 {
	strBytes := []byte(s)
	// 長さ(4バイト) + データ
	buf := make([]byte, 4+len(strBytes))
	binary.BigEndian.PutUint32(buf[:4], uint32(len(strBytes)))
	copy(buf[4:], strBytes)

	// 2バイト単位でワードに変換（パディング）
	wordCount := (len(buf) + 1) / 2
	words := make([]uint16, wordCount)
	for i := 0; i < wordCount; i++ {
		hi := buf[i*2]
		var lo byte
		if i*2+1 < len(buf) {
			lo = buf[i*2+1]
		}
		words[i] = uint16(hi)<<8 | uint16(lo)
	}
	return words
}

// stringToWordsFixed は固定長文字列をワード列に変換する（ヌルパディング）
func stringToWordsFixed(s string, maxBytes int) []uint16 {
	buf := make([]byte, maxBytes)
	copy(buf, []byte(s))
	// 残りはゼロ（ヌルパディング）
	wordCount := (maxBytes + 1) / 2
	words := make([]uint16, wordCount)
	for i := 0; i < wordCount; i++ {
		hi := buf[i*2]
		var lo byte
		if i*2+1 < maxBytes {
			lo = buf[i*2+1]
		}
		words[i] = uint16(hi)<<8 | uint16(lo)
	}
	return words
}

// wordsToStringFixed はワード列を固定長文字列に変換する（ヌル文字で終端）
func wordsToStringFixed(words []uint16, maxBytes int) string {
	buf := make([]byte, len(words)*2)
	for i, w := range words {
		buf[i*2] = byte(w >> 8)
		buf[i*2+1] = byte(w)
	}
	if len(buf) > maxBytes {
		buf = buf[:maxBytes]
	}
	// ヌル文字で終端
	for i, b := range buf {
		if b == 0 {
			return string(buf[:i])
		}
	}
	return string(buf)
}

// ArrayValueToWords は配列値をワード列に変換する
func ArrayValueToWords(value interface{}, elemType DataType, size int, endianness string, resolver TypeResolver) []uint16 {
	arr, ok := value.([]interface{})
	if !ok {
		return make([]uint16, elemType.WordCountWithResolver(resolver)*size)
	}
	var words []uint16
	for _, elem := range arr {
		var elemWords []uint16
		if elemType.IsStructType() && resolver != nil {
			structDef, err := resolver.ResolveStructDef(string(elemType))
			if err == nil {
				elemWords = StructValueToWords(elem, structDef, endianness, resolver)
			} else {
				elemWords = make([]uint16, elemType.WordCountWithResolver(resolver))
			}
		} else {
			elemWords = ValueToWords(elem, elemType, endianness)
		}
		words = append(words, elemWords...)
	}
	return words
}

// WordsToArrayValue はワード列を配列値に変換する
func WordsToArrayValue(words []uint16, elemType DataType, size int, endianness string, resolver TypeResolver) ([]interface{}, error) {
	elemWC := elemType.WordCountWithResolver(resolver)
	result := make([]interface{}, size)
	for i := 0; i < size; i++ {
		offset := i * elemWC
		if offset+elemWC > len(words) {
			if elemType.IsStructType() && resolver != nil {
				if structDef, err := resolver.ResolveStructDef(string(elemType)); err == nil {
					result[i] = structDef.DefaultValueWithResolver(resolver)
				}
			} else {
				result[i] = elemType.DefaultValue()
			}
			continue
		}
		if elemType.IsStructType() && resolver != nil {
			structDef, err := resolver.ResolveStructDef(string(elemType))
			if err != nil {
				result[i] = nil
				continue
			}
			val, err := WordsToStructValue(words[offset:offset+elemWC], structDef, endianness, resolver)
			if err != nil {
				result[i] = structDef.DefaultValueWithResolver(resolver)
				continue
			}
			result[i] = val
		} else {
			val, err := WordsToValue(words[offset:offset+elemWC], elemType, endianness)
			if err != nil {
				result[i] = elemType.DefaultValue()
				continue
			}
			result[i] = val
		}
	}
	return result, nil
}

// StructValueToWords は構造体値をワード列に変換する
func StructValueToWords(value interface{}, structDef *StructTypeDef, endianness string, resolver TypeResolver) []uint16 {
	m, ok := value.(map[string]interface{})
	if !ok {
		return make([]uint16, structDef.WordCount)
	}
	words := make([]uint16, structDef.WordCount)
	for _, field := range structDef.Fields {
		fieldVal := m[field.Name]
		var fieldWords []uint16
		if field.DataType.IsArrayType() {
			elemType, size, err := ParseArrayType(field.DataType)
			if err != nil {
				continue
			}
			fieldWords = ArrayValueToWords(fieldVal, elemType, size, endianness, resolver)
		} else if field.DataType.IsStructType() && resolver != nil {
			nestedDef, err := resolver.ResolveStructDef(string(field.DataType))
			if err != nil {
				continue
			}
			fieldWords = StructValueToWords(fieldVal, nestedDef, endianness, resolver)
		} else {
			fieldWords = ValueToWords(fieldVal, field.DataType, endianness)
		}
		copy(words[field.Offset:], fieldWords)
	}
	return words
}

// WordsToStructValue はワード列を構造体値に変換する
func WordsToStructValue(words []uint16, structDef *StructTypeDef, endianness string, resolver TypeResolver) (map[string]interface{}, error) {
	result := make(map[string]interface{})
	for _, field := range structDef.Fields {
		var wc int
		if field.DataType.IsArrayType() {
			elemType, size, err := ParseArrayType(field.DataType)
			if err != nil {
				continue
			}
			wc = elemType.WordCountWithResolver(resolver) * size
			if field.Offset+wc > len(words) {
				result[field.Name] = nil
				continue
			}
			val, err := WordsToArrayValue(words[field.Offset:field.Offset+wc], elemType, size, endianness, resolver)
			if err != nil {
				result[field.Name] = nil
				continue
			}
			result[field.Name] = val
		} else if field.DataType.IsStructType() && resolver != nil {
			nestedDef, err := resolver.ResolveStructDef(string(field.DataType))
			if err != nil {
				continue
			}
			wc = nestedDef.WordCount
			if field.Offset+wc > len(words) {
				result[field.Name] = nestedDef.DefaultValueWithResolver(resolver)
				continue
			}
			val, err := WordsToStructValue(words[field.Offset:field.Offset+wc], nestedDef, endianness, resolver)
			if err != nil {
				result[field.Name] = nestedDef.DefaultValueWithResolver(resolver)
				continue
			}
			result[field.Name] = val
		} else {
			wc = field.DataType.WordCount()
			if field.Offset+wc > len(words) {
				result[field.Name] = field.DataType.DefaultValue()
				continue
			}
			val, err := WordsToValue(words[field.Offset:field.Offset+wc], field.DataType, endianness)
			if err != nil {
				result[field.Name] = field.DataType.DefaultValue()
				continue
			}
			result[field.Name] = val
		}
	}
	return result, nil
}

// wordsToString はワード列を文字列に変換する
func wordsToString(words []uint16) string {
	if len(words) < 2 {
		return ""
	}
	// ワードをバイト列に変換
	buf := make([]byte, len(words)*2)
	for i, w := range words {
		buf[i*2] = byte(w >> 8)
		buf[i*2+1] = byte(w)
	}
	// 最初の4バイトは長さ
	if len(buf) < 4 {
		return ""
	}
	length := binary.BigEndian.Uint32(buf[:4])
	if int(length) > len(buf)-4 {
		length = uint32(len(buf) - 4)
	}
	return string(buf[4 : 4+length])
}

// ============================================================
// 時間・日付型の変換関数
// ============================================================

// stripPrefix は、先頭の型の印（"T#"・"TIME#" など。大文字と小文字は区別しない）を取り除く
func stripPrefix(s string, prefixes ...string) (string, bool) {
	s = strings.TrimSpace(s)
	upper := strings.ToUpper(s)
	for _, p := range prefixes {
		if strings.HasPrefix(upper, p) {
			return s[len(p):], true
		}
	}
	return s, false
}

// timeUnits は TIME の単位（大きい順。この順に並んでいなければならない）
var timeUnits = []struct {
	name string
	ms   int64
}{
	{"d", 24 * 60 * 60 * 1000},
	{"h", 60 * 60 * 1000},
	{"m", 60 * 1000},
	{"s", 1000},
	{"ms", 1},
}

// timePart は TIME の 1 つの部分（数と単位）
var timePart = regexp.MustCompile(`^(\d+(?:\.\d+)?)(ms|d|h|m|s)_?`)

// ParseTIME は "T#1h30m45s"、"T#-5s"、"TIME#100ms" などをミリ秒(int32)に変換する。
// 単位は大きい順に 1 回ずつ（大文字も読む）、部分の間に "_" を置いてよい。小数はミリ秒に丸める。
// 単位でない文字・int32 に収まらない値はエラー（以前は無視したり、黙ってあふれたりした）
func ParseTIME(s string) (int32, error) {
	orig := s
	s, ok := stripPrefix(s, "TIME#", "T#")
	if !ok {
		return 0, fmt.Errorf("TIME は T#1h30m のように書いてください: %q", orig)
	}
	negative := false
	if strings.HasPrefix(s, "-") {
		negative = true
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	s = strings.ToLower(s)
	if s == "" {
		return 0, fmt.Errorf("TIME に値がありません: %q", orig)
	}

	var total float64
	next := 0 // 次に使える単位（timeUnits の位置）
	for s != "" {
		m := timePart.FindStringSubmatch(s)
		if m == nil {
			return 0, fmt.Errorf("TIME を読めません（%q の %q）: 数と単位（d・h・m・s・ms）を並べてください", orig, s)
		}
		val, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			return 0, fmt.Errorf("TIME の数を読めません: %q", orig)
		}
		idx := -1
		for i := next; i < len(timeUnits); i++ {
			if timeUnits[i].name == m[2] {
				idx = i
				break
			}
		}
		if idx < 0 {
			return 0, fmt.Errorf("TIME の単位は大きい順に 1 回ずつ書いてください: %q", orig)
		}
		next = idx + 1
		total += val * float64(timeUnits[idx].ms)
		s = s[len(m[0]):]
	}

	ms := math.Round(total)
	if negative {
		ms = -ms
	}
	if ms > math.MaxInt32 || ms < math.MinInt32 {
		return 0, fmt.Errorf("TIME %q は範囲（T#-24d20h31m23s648ms〜T#24d20h31m23s647ms）を超えています", orig)
	}
	return int32(ms), nil
}

// FormatTIME はミリ秒(int32)を "T#1h30m" の形（負なら "T#-1h30m"）にする
func FormatTIME(ms int32) string {
	if ms == 0 {
		return "T#0ms"
	}
	sign := ""
	rest := int64(ms)
	if rest < 0 {
		sign = "-"
		rest = -rest
	}
	var b strings.Builder
	b.WriteString("T#" + sign)
	for _, u := range timeUnits {
		if n := rest / u.ms; n > 0 {
			fmt.Fprintf(&b, "%d%s", n, u.name)
			rest %= u.ms
		}
	}
	return b.String()
}

// maxDateTime は、DATE・DATE_AND_TIME の文字で書ける最後の秒（9999-12-31 23:59:59）
const maxDateTime = 253402300799

// clampDateTime は、レジスタの値（1970-01-01 からの秒）を、文字で書ける範囲に収める。
// 範囲外の値（機器の未設定の値など）をそのまま文字にすると、読み戻せない文字になり、変数への反映が止まる
func clampDateTime(timestamp uint64) int64 {
	if timestamp > maxDateTime {
		return maxDateTime
	}
	return int64(timestamp)
}

// ParseDATE は "D#2024-01-01"（"DATE#" も）を、その日の 0 時 0 分 0 秒の Unix 秒(uint64)に変換する（1970 年以降）
func ParseDATE(s string) (uint64, error) {
	orig := s
	s, ok := stripPrefix(s, "DATE#", "D#")
	if !ok {
		return 0, fmt.Errorf("DATE は D#2024-01-01 のように書いてください: %q", orig)
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return 0, fmt.Errorf("DATE を読めません: %q", orig)
	}
	if t.Unix() < 0 {
		return 0, fmt.Errorf("DATE は 1970-01-01 以降にしてください: %q", orig)
	}
	return uint64(t.Unix()), nil
}

// FormatDATE はUnix秒(uint64)を "D#2024-01-01" 形式に変換（9999-12-31 を超える値は 9999-12-31）
func FormatDATE(timestamp uint64) string {
	t := time.Unix(clampDateTime(timestamp), 0).UTC()
	return "D#" + t.Format("2006-01-02")
}

// dayMs は 1 日のミリ秒
const dayMs = 24 * 60 * 60 * 1000

// ParseTIME_OF_DAY は "TOD#12:30:15"・"TOD#12:30:15.250"（"TIME_OF_DAY#" も）を 0:00:00 からのミリ秒(uint32)に変換する
func ParseTIME_OF_DAY(s string) (uint32, error) {
	orig := s
	s, ok := stripPrefix(s, "TIME_OF_DAY#", "TOD#")
	if !ok {
		return 0, fmt.Errorf("TIME_OF_DAY は TOD#12:30:15 のように書いてください: %q", orig)
	}
	ms, err := parseClock(s)
	if err != nil {
		return 0, fmt.Errorf("TIME_OF_DAY を読めません（%v）: %q", err, orig)
	}
	return uint32(ms), nil
}

// clock は「時:分[:秒[.小数]]」
var clock = regexp.MustCompile(`^(\d{1,2}):(\d{1,2})(?::(\d{1,2})(?:\.(\d{1,3}))?)?$`)

// parseClock は「時:分[:秒[.小数]]」を 0:00:00 からのミリ秒にする（小数で計算しないので、ずれない）
func parseClock(s string) (int64, error) {
	m := clock.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("時:分:秒 の形ではありません")
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	sec := 0
	if m[3] != "" {
		sec, _ = strconv.Atoi(m[3])
	}
	frac := 0
	if m[4] != "" {
		f := (m[4] + "00")[:3]
		frac, _ = strconv.Atoi(f)
	}
	if h > 23 || mi > 59 || sec > 59 {
		return 0, fmt.Errorf("時・分・秒が範囲外です")
	}
	return int64(h)*3600000 + int64(mi)*60000 + int64(sec)*1000 + int64(frac), nil
}

// FormatTIME_OF_DAY はミリ秒(uint32)を "TOD#12:30:15" 形式に変換する。
// 1 日（86400000ms）以上の値（機器の未設定の値など）は、1 日で割った余りにする（読み戻せる文字にするため）
func FormatTIME_OF_DAY(ms uint32) string {
	ms %= dayMs
	hours := ms / (60 * 60 * 1000)
	ms %= 60 * 60 * 1000
	minutes := ms / (60 * 1000)
	ms %= 60 * 1000
	seconds := ms / 1000
	ms %= 1000

	if ms > 0 {
		return fmt.Sprintf("TOD#%02d:%02d:%02d.%03d", hours, minutes, seconds, ms)
	}
	return fmt.Sprintf("TOD#%02d:%02d:%02d", hours, minutes, seconds)
}

// ParseDATE_AND_TIME は "DT#2024-01-01-12:30:15"（"DATE_AND_TIME#" も）を 1970-01-01 00:00:00 からの秒数(uint64)に変換する。
// 秒の小数は読むが、保存は秒単位
func ParseDATE_AND_TIME(s string) (uint64, error) {
	orig := s
	s, ok := stripPrefix(s, "DATE_AND_TIME#", "DT#")
	if !ok {
		return 0, fmt.Errorf("DATE_AND_TIME は DT#2024-01-01-12:30:15 のように書いてください: %q", orig)
	}
	// YYYY-MM-DD-HH:MM[:SS[.sss]]
	if len(s) < 11 || s[10] != '-' {
		return 0, fmt.Errorf("DATE_AND_TIME を読めません: %q", orig)
	}
	d, err := time.Parse("2006-01-02", s[:10])
	if err != nil {
		return 0, fmt.Errorf("DATE_AND_TIME の日付を読めません: %q", orig)
	}
	ms, err := parseClock(s[11:])
	if err != nil {
		return 0, fmt.Errorf("DATE_AND_TIME の時刻を読めません（%v）: %q", err, orig)
	}
	ts := d.Unix() + ms/1000
	if ts < 0 {
		return 0, fmt.Errorf("DATE_AND_TIME は 1970-01-01 以降にしてください: %q", orig)
	}
	return uint64(ts), nil
}

// FormatDATE_AND_TIME はUnix秒(uint64)を "DT#2024-01-01-12:30:15" 形式に変換（9999-12-31 23:59:59 を超える値はそこまで）
func FormatDATE_AND_TIME(timestamp uint64) string {
	t := time.Unix(clampDateTime(timestamp), 0).UTC()
	return "DT#" + t.Format("2006-01-02-15:04:05")
}

// convertInt は数値を、bits ビットの整数型にする。build はビットの並び（2 の補数）から型の値を作る。
//
// 受け付けるのは、その幅に「符号付きか符号なしのどちらかとして」収まる値（INT なら -32768〜65535）。
// 符号なしの範囲の値は、ビットの並びとして読む（INT に 65535 を書くと -1。画面の 16 進の入力 0xFFFF や、
// スクリプトでカウンターが 32767 を超えたときに、PLC と同じように回る）。
// それより大きい・小さい値と、小数のある値はエラーにする（以前は黙って切り詰めていた。70000 が 4464 になる）
func convertInt(value interface{}, dataType DataType, bits uint, build func(uint64) interface{}) (interface{}, error) {
	var (
		pattern uint64
		inRange bool
	)
	switch v := value.(type) {
	case float64:
		return convertIntFromFloat(v, dataType, bits, build)
	case float32:
		return convertIntFromFloat(float64(v), dataType, bits, build)
	case int, int8, int16, int32, int64:
		n := reflect.ValueOf(v).Int()
		inRange = bits == 64 || (n >= -(1<<(bits-1)) && n <= (1<<bits)-1)
		pattern = uint64(n)
	case uint, uint8, uint16, uint32, uint64, uintptr:
		n := reflect.ValueOf(v).Uint()
		inRange = bits == 64 || n <= (1<<bits)-1
		pattern = n
	default:
		return nil, fmt.Errorf("cannot convert %T to %s", value, dataType)
	}
	if !inRange {
		return nil, fmt.Errorf("値 %v は %s（%d ビット）に収まりません", value, dataType, bits)
	}
	return build(pattern), nil
}

func convertIntFromFloat(f float64, dataType DataType, bits uint, build func(uint64) interface{}) (interface{}, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) || math.Trunc(f) != f {
		return nil, fmt.Errorf("値 %v は整数ではありません（%s）", f, dataType)
	}
	lo := -math.Ldexp(1, int(bits)-1) // -2^(bits-1)
	hi := math.Ldexp(1, int(bits))    // 2^bits（含まない）
	if f < lo || f >= hi {
		return nil, fmt.Errorf("値 %v は %s（%d ビット）に収まりません", f, dataType, bits)
	}
	if f < 0 {
		return build(uint64(int64(f))), nil
	}
	return build(uint64(f)), nil
}

// toFloat は数値を float64 にする（数値でなければ false）
func toFloat(value interface{}) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int, int8, int16, int32, int64:
		return float64(reflect.ValueOf(v).Int()), true
	case uint, uint8, uint16, uint32, uint64, uintptr:
		return float64(reflect.ValueOf(v).Uint()), true
	}
	return 0, false
}

// truncateBytes は s を maxLen バイトまでに切る（maxLen が 0 以下なら切らない）。
// 複数バイトの文字（日本語など）の途中では切らない（途中で切ると、正しくない UTF-8 になる）ので、maxLen より短くなることがある
func truncateBytes(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	i := maxLen
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return s[:i]
}

// checkTimeText は、時間・日付の型の文字列が読めるかを確かめる
func checkTimeText(v string, dataType DataType) error {
	var err error
	switch dataType {
	case TypeTIME:
		_, err = ParseTIME(v)
	case TypeDATE:
		_, err = ParseDATE(v)
	case TypeTIME_OF_DAY:
		_, err = ParseTIME_OF_DAY(v)
	case TypeDATE_AND_TIME:
		_, err = ParseDATE_AND_TIME(v)
	}
	return err
}
