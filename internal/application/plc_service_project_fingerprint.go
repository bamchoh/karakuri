package application

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// ProjectFingerprint は、プロジェクトの中身（保存したときにファイルに入るもの）を表す文字列を返す。
// 開いた・保存したときの値と比べて、保存していない変更があるかを見る（開く・閉じる前に確かめるため。#154 U5）。
//
// 変数の値は含めない（スクリプトや機器との同期で、いつも変わるため）。並び順にもよらない
func (s *PLCService) ProjectFingerprint() string {
	data := s.ExportProject()
	for _, v := range data.Variables {
		v.Value = nil
		v.ID = "" // 変数の ID は、読み込むたびに作り直される
	}
	sort.Slice(data.Servers, func(i, j int) bool { return data.Servers[i].ProtocolType < data.Servers[j].ProtocolType })
	sort.Slice(data.Scripts, func(i, j int) bool { return data.Scripts[i].ID < data.Scripts[j].ID })
	sort.Slice(data.MonitoringItems, func(i, j int) bool { return data.MonitoringItems[i].ID < data.MonitoringItems[j].ID })
	sort.Slice(data.StructTypes, func(i, j int) bool { return data.StructTypes[i].Name < data.StructTypes[j].Name })
	sort.Slice(data.Variables, func(i, j int) bool { return data.Variables[i].Name < data.Variables[j].Name })
	b, err := json.Marshal(data)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
