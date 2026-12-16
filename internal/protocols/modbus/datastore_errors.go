package modbus

import "errors"

// DataStore の操作で返すエラー
var (
	// ErrAreaNotFound は指定されたエリアが存在しない場合のエラー
	ErrAreaNotFound = errors.New("メモリエリアがありません")

	// ErrAddressOutOfRange はアドレスが範囲外の場合のエラー
	ErrAddressOutOfRange = errors.New("アドレスが範囲外です")

	// ErrReadOnly は読み取り専用エリアへの書き込み試行時のエラー
	ErrReadOnly = errors.New("読み取り専用のエリアです")

	// ErrTypeMismatch はエリアタイプと操作が一致しない場合のエラー
	ErrTypeMismatch = errors.New("エリアの種類が違います（ワードのエリアにビットで、またはビットのエリアにワードで読み書きしました）")

	// ErrInvalidData はデータが無効な場合のエラー
	ErrInvalidData = errors.New("データが正しくありません")
)
