import { usePageActive } from "./usePageActive";
import { useEscapeKey } from "./useEscapeKey";
import React, {
  useState,
  useEffect,
  useCallback,
  useLayoutEffect,
  useRef,
} from "react";
import {
  GetVariables,
  GetDataTypes,
  DeleteVariable,
  GetMappingTargets,
  GetVariableDeviceStatuses,
  GetMemoryAreas,
  GetStructTypes,
} from "../../wailsjs/go/main/App";
import { EventsOn } from "../../wailsjs/runtime/runtime";
import { application } from "../../wailsjs/go/models";
import { formatAddress, mappingSpan, spansOverlap } from "../utils/address";
import {
  AddVariableDialog,
  AddVariableDialogHandle,
} from "./AddVariableDialog";
import {
  BulkMappingDialog,
  BulkMappingDialogHandle,
} from "./BulkMappingDialog";
import { MappingDialog, MappingDialogHandle } from "./MappingDialog";
import { MetaEditDialog, MetaEditDialogHandle } from "./MetaEditDialog";
import { StructTypeDialog, StructTypeDialogHandle } from "./StructTypeDialog";
import { ValueEditDialog, ValueEditDialogHandle } from "./ValueEditDialog";
import {
  formatScalarValue,
  isArrayType,
  parseArrayTypeFE,
  isStructType,
  getWordCount as getWordCountOf,
  FlatRow,
} from "./variableTypes";
import { usesString } from "../utils/mappingOrder";
import { errorText } from "../utils/messages";
import { askConfirm } from "./ConfirmDialog";

// 接続先にマッピングした変数の同期の状態を読み直す間隔
const DEVICE_STATUS_REFRESH_MS = 500;

// 同期の状態の表示（問題があるときだけ出す）。stopped は、書き込み未反映があるときだけ出す
function deviceStatusBadges(statuses: application.VariableDeviceStatusDTO[]) {
  return statuses.flatMap((st) => {
    const where = `接続先「${st.clientName}」`;
    const detail = st.error ? `: ${st.error}` : "";
    const badges: { key: string; cls: string; label: string; title: string }[] =
      [];
    if (st.state === "comm_error") {
      badges.push({
        key: `${st.clientId}:err`,
        cls: "device-status-error",
        label: "通信エラー",
        title: `${where}から読めていません（表示は最後に読めた値）${detail}`,
      });
    } else if (st.state === "invalid") {
      badges.push({
        key: `${st.clientId}:invalid`,
        cls: "device-status-error",
        label: "マッピング不可",
        title: `${where}のマッピングが使えません${detail}`,
      });
    }
    if (st.writePending) {
      badges.push({
        key: `${st.clientId}:pending`,
        cls: "device-status-pending",
        label: "書き込み未反映",
        title:
          st.state === "stopped"
            ? `${where}のポーリングが止まっているため、まだ書いていません`
            : `${where}にまだ書けていません。次の周期に送り直します${detail}`,
      });
    }
    return badges;
  });
}

export function VariableView() {
  const [variables, setVariables] = useState<application.VariableDTO[]>([]);
  const [dataTypes, setDataTypes] = useState<application.DataTypeInfoDTO[]>([]);
  const [structTypes, setStructTypes] = useState<application.StructTypeDTO[]>(
    [],
  );
  const [isEditDialogOpen, setIsEditDialogOpen] = useState(false);

  // 展開/縮小状態（keyはFlatRowのヘッダーキー）
  const [expandedRows, setExpandedRows] = useState<Set<string>>(new Set());

  // キーボードナビゲーション用フォーカス状態
  const [focusedRowKey, setFocusedRowKey] = useState<string | null>(null);
  // 一覧の操作（削除）の失敗。一覧の上に出す
  const [listError, setListError] = useState<string | null>(null);

  const addDialogRef = useRef<AddVariableDialogHandle>(null);
  const metaEditDialogRef = useRef<MetaEditDialogHandle>(null);
  const structTypeDialogRef = useRef<StructTypeDialogHandle>(null);
  const mappingDialogRef = useRef<MappingDialogHandle>(null);
  const bulkMappingDialogRef = useRef<BulkMappingDialogHandle>(null);
  const valueEditDialogRef = useRef<ValueEditDialogHandle>(null);
  // 行DOM要素のref map
  const rowRefs = useRef<Map<string, HTMLTableRowElement>>(new Map());

  // マッピングできる先（サーバーとクライアントの接続先）とメモリエリア（マッピングの表示とダイアログで使う）
  const [serverInstances, setServerInstances] = useState<
    application.MappingTargetDTO[]
  >([]);
  // 接続先にマッピングした変数の同期の状態（変数 ID → 状態）
  const [deviceStatuses, setDeviceStatuses] = useState<
    Record<string, application.VariableDeviceStatusDTO[]>
  >({});
  const [memoryAreasByProtocol, setMemoryAreasByProtocol] = useState<
    Record<string, application.MemoryAreaDTO[]>
  >({});

  // コンテキストメニュー
  const [contextMenu, setContextMenu] = useState<{
    x: number;
    y: number;
    variable: application.VariableDTO;
    rowKey: string; // 閉じたときにフォーカスを返す行
  } | null>(null);
  const contextMenuRef = useRef<HTMLDivElement>(null);

  // 変数一覧を取得
  const loadVariables = useCallback(async () => {
    try {
      const vars = await GetVariables();
      if (vars) {
        setVariables(vars);
      }
    } catch (e) {
      console.error("Failed to load variables:", e);
    }
  }, []);

  // 構造体型一覧を取得
  const loadStructTypes = useCallback(async () => {
    try {
      const types = await GetStructTypes();
      setStructTypes(types || []);
    } catch (e) {
      console.error("Failed to load struct types:", e);
    }
  }, []);

  // マッピングできる先とメモリエリアを取得（取得した一覧を返す）
  const loadServerInstancesAndAreas = useCallback(async (): Promise<
    application.MappingTargetDTO[]
  > => {
    try {
      const instances = await GetMappingTargets();
      setServerInstances(instances || []);
      const areasMap: Record<string, application.MemoryAreaDTO[]> = {};
      for (const inst of instances || []) {
        try {
          const areas = await GetMemoryAreas(inst.protocolType);
          areasMap[inst.protocolType] = areas || [];
        } catch {
          areasMap[inst.protocolType] = [];
        }
      }
      setMemoryAreasByProtocol(areasMap);
      return instances || [];
    } catch (e) {
      console.error("Failed to load server instances:", e);
      return [];
    }
  }, []);

  // データ型一覧を取得
  useEffect(() => {
    const loadDataTypes = async () => {
      try {
        const types = await GetDataTypes();
        if (types && types.types) {
          setDataTypes(types.types);
        }
      } catch (e) {
        console.error("Failed to load data types:", e);
      }
    };
    loadDataTypes();
    loadStructTypes();
  }, [loadStructTypes]);

  // サーバーとエリアは、ページが出るたびに読み直す（ほかのページでサーバーを足したあとに戻ってきたときのため）
  const pageActive = usePageActive();
  useEffect(() => {
    if (pageActive) loadServerInstancesAndAreas();
  }, [pageActive, loadServerInstancesAndAreas]);

  // 変数一覧の初回読み込みとイベント購読
  useEffect(() => {
    loadVariables();
    const off = EventsOn(
      "plc:variables-changed",
      (variables: application.VariableDTO[]) => {
        setVariables(variables || []);
      },
    );
    return off;
  }, [loadVariables]);

  // 接続先にマッピングした変数があるときだけ、同期の状態を読み直す
  const hasClientMappings = variables.some((v) =>
    (v.mappings || []).some((m) => m.protocolType.startsWith("client:")),
  );
  useEffect(() => {
    if (!hasClientMappings) {
      setDeviceStatuses({});
      return;
    }
    if (!pageActive) return;
    const load = async () => {
      try {
        const list = (await GetVariableDeviceStatuses()) || [];
        const byVar: Record<string, application.VariableDeviceStatusDTO[]> = {};
        for (const st of list) {
          (byVar[st.variableId] ||= []).push(st);
        }
        setDeviceStatuses(byVar);
      } catch {
        // 読み直しに失敗しても、次の周期でまた読む
      }
    };
    load();
    const timer = setInterval(load, DEVICE_STATUS_REFRESH_MS);
    return () => clearInterval(timer);
  }, [hasClientMappings, pageActive]);

  // キーボードナビゲーション: focusedRowKey が変わったらその行にフォーカスを移す
  useEffect(() => {
    if (focusedRowKey) {
      const el = rowRefs.current.get(focusedRowKey);
      if (el && document.activeElement !== el) {
        el.focus({ preventScroll: false });
        el.scrollIntoView({ block: "nearest" });
      }
    }
  }, [focusedRowKey]);

  // キーボードナビゲーション: 値編集ダイアログが閉じたら行にフォーカスを戻す。
  // ほかにフォーカスがあるとき（閉じたあとに行を選んだ・メニューを開いたなど）は、奪わない
  // （次の描画のときに戻すので、その間に開いた右クリックメニューのフォーカスを奪っていた）
  useEffect(() => {
    if (!isEditDialogOpen && focusedRowKey) {
      requestAnimationFrame(() => {
        const active = document.activeElement;
        if (active && active !== document.body) return;
        rowRefs.current.get(focusedRowKey)?.focus({ preventScroll: false });
      });
    }
    // isEditDialogOpen の変化にのみ反応（focusedRowKey は最新値を参照したいため除外）
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isEditDialogOpen]);

  // プロジェクトインポート完了イベントを購読して変数・構造体・サーバー情報をリロード
  useEffect(() => {
    const off = EventsOn("project:imported", () => {
      loadVariables();
      loadStructTypes();
      loadServerInstancesAndAreas();
    });

    return off;
  }, []);

  // データ型のワード数（読み込み済みのデータ型・構造体型から求める）
  const getWordCount = (dataType: string): number =>
    getWordCountOf(dataType, dataTypes, structTypes);
  const usesStringType = (dataType: string): boolean =>
    usesString(dataType, structTypes);

  // 変数をフラットな行に展開
  const flattenVariable = (v: application.VariableDTO): FlatRow[] => {
    const rows: FlatRow[] = [];

    const expand = (
      displayName: string,
      dataType: string,
      value: any,
      depth: number,
      valuePath: (string | number)[],
      wordOffset: number,
      // バックエンドに渡すフィールドパス（配列の添字は表示と同じ外部インデックス）
      extPath: string,
    ) => {
      // 配列型
      if (isArrayType(dataType)) {
        const arr = parseArrayTypeFE(dataType);
        const elemType = arr ? arr.elemType : "";
        const elemWordCount = getWordCount(elemType);
        // 親ヘッダー行
        rows.push({
          key: `${v.id}:${valuePath.join(".")}:header`,
          displayName,
          dataType,
          value,
          depth,
          variable: v,
          valuePath,
          fieldPath: extPath,
          isHeader: true,
          wordOffset,
        });
        // 各要素を行として展開
        if (Array.isArray(value)) {
          const lowerBound = arr ? arr.lower : 0;
          value.forEach((elem: any, i: number) => {
            const elemPath = [...valuePath, i];
            const elemName = `${displayName}[${lowerBound + i}]`;
            const elemExtPath = `${extPath}[${lowerBound + i}]`;
            const elemOffset = wordOffset + i * elemWordCount;
            if (isStructType(elemType) || isArrayType(elemType)) {
              expand(
                elemName,
                elemType,
                elem,
                depth + 1,
                elemPath,
                elemOffset,
                elemExtPath,
              );
            } else {
              rows.push({
                key: `${v.id}:${elemPath.join(".")}`,
                displayName: elemName,
                dataType: elemType,
                value: elem,
                depth: depth + 1,
                variable: v,
                valuePath: elemPath,
                fieldPath: elemExtPath,
                isHeader: false,
                wordOffset: elemOffset,
              });
            }
          });
        }
        return;
      }

      // 構造体型
      if (
        isStructType(dataType) &&
        typeof value === "object" &&
        value !== null &&
        !Array.isArray(value)
      ) {
        const st = structTypes.find((s) => s.name === dataType);
        // 親ヘッダー行
        rows.push({
          key: `${v.id}:${valuePath.join(".")}:header`,
          displayName,
          dataType,
          value,
          depth,
          variable: v,
          valuePath,
          fieldPath: extPath,
          isHeader: true,
          wordOffset,
        });
        if (st) {
          st.fields.forEach((field) => {
            const fieldPath = [...valuePath, field.name];
            const fieldName = `${displayName}.${field.name}`;
            const fieldExtPath = `${extPath}.${field.name}`;
            const fieldOffset = wordOffset + field.offset;
            if (isStructType(field.dataType) || isArrayType(field.dataType)) {
              expand(
                fieldName,
                field.dataType,
                value[field.name],
                depth + 1,
                fieldPath,
                fieldOffset,
                fieldExtPath,
              );
            } else {
              rows.push({
                key: `${v.id}:${fieldPath.join(".")}`,
                displayName: fieldName,
                dataType: field.dataType,
                value: value[field.name],
                depth: depth + 1,
                variable: v,
                valuePath: fieldPath,
                fieldPath: fieldExtPath,
                isHeader: false,
                wordOffset: fieldOffset,
              });
            }
          });
        }
        return;
      }

      // スカラー型
      rows.push({
        key: `${v.id}:${valuePath.join(".")}`,
        displayName,
        dataType,
        value,
        depth,
        variable: v,
        valuePath,
        fieldPath: extPath,
        isHeader: false,
        wordOffset,
      });
    };

    expand(v.name, v.dataType, v.value, 0, [], 0, "");
    return rows;
  };

  // すべての変数をフラット化
  const allFlatRows = variables.flatMap(flattenVariable);

  // 展開/縮小を考慮して表示する行をフィルタリング
  // 各行の親ヘッダーがすべて展開中であれば表示
  const flatRows = (() => {
    const visible: FlatRow[] = [];
    // 縮小中のヘッダーの depth を追跡（この depth 以下の行を非表示）
    let collapseDepth = -1; // -1 = 非表示なし
    let collapseVarId = "";

    for (const row of allFlatRows) {
      // 別の変数に移ったらリセット
      if (row.variable.id !== collapseVarId) {
        collapseDepth = -1;
      }

      // 縮小中のヘッダーより深い行は非表示
      if (
        collapseDepth >= 0 &&
        row.variable.id === collapseVarId &&
        row.depth > collapseDepth
      ) {
        continue;
      } else {
        // 抜けたのでリセット
        collapseDepth = -1;
      }

      visible.push(row);

      // ヘッダー行で縮小中なら、以降のこのヘッダーの深さより深い行を非表示にする
      if (row.isHeader && !expandedRows.has(row.key)) {
        collapseDepth = row.depth;
        collapseVarId = row.variable.id;
      }
    }
    return visible;
  })();

  // ヘッダー行の展開/縮小をトグル
  const toggleExpand = (headerKey: string) => {
    setExpandedRows((prev) => {
      const next = new Set(prev);
      if (next.has(headerKey)) {
        next.delete(headerKey);
      } else {
        next.add(headerKey);
      }
      return next;
    });
  };

  // キーボードナビゲーション: 行のキー押下ハンドラ
  const handleRowKeyDown = (
    e: React.KeyboardEvent<HTMLTableRowElement>,
    row: FlatRow,
    idx: number,
  ) => {
    const anyDialogOpen =
      isEditDialogOpen ||
      !!addDialogRef.current?.isOpen() ||
      !!mappingDialogRef.current?.isOpen() ||
      !!metaEditDialogRef.current?.isOpen() ||
      !!structTypeDialogRef.current?.isOpen() ||
      !!bulkMappingDialogRef.current?.isOpen();
    if (anyDialogOpen || contextMenu) return;

    // メニューのキー・Shift + F10 で、行の右クリックメニューを開く（変数の行だけ）
    if (
      (e.key === "ContextMenu" || (e.key === "F10" && e.shiftKey)) &&
      row.depth === 0
    ) {
      e.preventDefault();
      const rect = e.currentTarget.getBoundingClientRect();
      setContextMenu({
        x: rect.left + 24,
        y: rect.bottom,
        variable: row.variable,
        rowKey: row.key,
      });
      return;
    }

    switch (e.key) {
      case "ArrowDown": {
        e.preventDefault();
        if (idx < flatRows.length - 1) {
          setFocusedRowKey(flatRows[idx + 1].key);
        }
        break;
      }
      case "ArrowUp": {
        e.preventDefault();
        if (idx > 0) {
          setFocusedRowKey(flatRows[idx - 1].key);
        }
        break;
      }
      case "ArrowRight": {
        e.preventDefault();
        if (row.isHeader) {
          if (!expandedRows.has(row.key)) {
            // 折りたたみ中 → 展開（フォーカスは移動しない）
            toggleExpand(row.key);
          } else if (idx < flatRows.length - 1) {
            // 展開済み → 最初の子にフォーカス
            setFocusedRowKey(flatRows[idx + 1].key);
          }
        }
        break;
      }
      case "ArrowLeft": {
        e.preventDefault();
        if (row.isHeader && expandedRows.has(row.key)) {
          // 展開中のヘッダー → 折りたたむ
          toggleExpand(row.key);
        } else {
          // 親ヘッダーを探してフォーカス
          for (let i = idx - 1; i >= 0; i--) {
            const candidate = flatRows[i];
            if (candidate.variable.id !== row.variable.id) break;
            if (candidate.isHeader && candidate.depth < row.depth) {
              setFocusedRowKey(candidate.key);
              break;
            }
          }
        }
        break;
      }
      case "Enter": {
        // ボタンにフォーカスがある場合はネイティブのクリック動作に任せる
        if ((e.target as HTMLElement).tagName === "BUTTON") break;
        e.preventDefault();
        if (row.isHeader) {
          toggleExpand(row.key);
        } else {
          valueEditDialogRef.current?.openRow(row);
        }
        break;
      }
      case " ": {
        e.preventDefault();
        if (row.isHeader) {
          toggleExpand(row.key);
        }
        break;
      }
      case "Insert": {
        e.preventDefault();
        addDialogRef.current?.open();
        break;
      }
      case "F2": {
        e.preventDefault();
        metaEditDialogRef.current?.open(row.variable);
        break;
      }
      case "Delete": {
        e.preventDefault();
        handleDeleteVariable(row.variable.id, row.variable.name);
        break;
      }
      case "m":
      case "M": {
        e.preventDefault();
        mappingDialogRef.current?.open(row.variable);
        break;
      }
    }
  };

  // メモリエリアIDを短い表示名に変換（プロトコルが shortName を返さなければ ID のまま）
  const areaShortName = (protocolType: string, areaId: string): string =>
    (memoryAreasByProtocol[protocolType] || []).find((a) => a.id === areaId)
      ?.shortName || areaId;

  const areaOf = (protocolType: string, areaId: string) =>
    (memoryAreasByProtocol[protocolType] || []).find((a) => a.id === areaId);

  // 変数のマッピングが他の変数と重複しているか確認し、変数名一覧を返す（テーブル表示用）
  const getVariableMappingConflicts = (
    v: application.VariableDTO,
  ): string[] => {
    if (!v.mappings || v.mappings.length === 0) return [];
    // 占める場所はビットの番号で比べる（BOOL・ビットのエリア・同じメモリを指すエリアも正しく比べるため）
    const spanOf = (m: application.ProtocolMappingDTO, dataType: string) =>
      mappingSpan(
        areaOf(m.protocolType, m.memoryArea),
        m.memoryArea,
        dataType,
        getWordCount(dataType),
        m.address,
      );
    const conflictNames = new Set<string>();

    for (const m of v.mappings) {
      const curr = spanOf(m, v.dataType);
      for (const other of variables) {
        if (other.id === v.id || !other.mappings) continue;
        for (const vm of other.mappings) {
          if (vm.protocolType !== m.protocolType) continue;
          if (spansOverlap(curr, spanOf(vm, other.dataType))) {
            conflictNames.add(other.name);
            break;
          }
        }
      }
    }
    return [...conflictNames];
  };

  // マッピングのフォーマット
  const formatMappings = (
    mappings: application.ProtocolMappingDTO[] | undefined,
  ): string => {
    if (!mappings || mappings.length === 0) return "-";
    return mappings
      .map((m) => {
        const addr = formatAddress(
          areaOf(m.protocolType, m.memoryArea),
          m.address,
        );
        // 接続先は ID ではなく名前（label）で出す。サーバーは protocolType のまま
        const label =
          serverInstances.find((t) => t.protocolType === m.protocolType)
            ?.label || m.protocolType;
        return `${label}:${areaShortName(m.protocolType, m.memoryArea)}:${addr}`;
      })
      .join(", ");
  };

  // ノード公開設定のフォーマット（有効なものだけ、OPC UA 等）
  const formatNodePublishings = (
    publishings: application.NodePublishingDTO[] | undefined,
  ): string => {
    if (!publishings) return "";
    const enabled = publishings.filter((p) => p.enabled);
    if (enabled.length === 0) return "";
    return enabled
      .map((p) => {
        const accessLabel =
          p.accessMode === "read"
            ? "RO"
            : p.accessMode === "write"
              ? "WO"
              : "R/W";
        return `${p.protocolType}(${accessLabel})`;
      })
      .join(", ");
  };

  // オフセット付きマッピングのフォーマット（フィールド/要素用）
  const formatMappingsWithOffset = (
    mappings: application.ProtocolMappingDTO[] | undefined,
    offset: number,
  ): string => {
    if (!mappings || mappings.length === 0) return "-";
    return mappings
      .map((m) => {
        const addr = formatAddress(
          areaOf(m.protocolType, m.memoryArea),
          m.address + offset,
        );
        return `${areaShortName(m.protocolType, m.memoryArea)}:${addr}`;
      })
      .join(", ");
  };

  // 変数を削除
  const handleDeleteVariable = async (id: string, name: string) => {
    if (
      !(await askConfirm({
        title: "変数の削除",
        message: `変数 "${name}" を削除しますか?`,
        confirmLabel: "削除",
        danger: true,
      }))
    )
      return;
    try {
      setListError(null);
      await DeleteVariable(id);
      await loadVariables();
    } catch (e) {
      // 一覧の操作の失敗は、一覧の上に出す（以前は alert。#154 U20）
      setListError("変数を削除できませんでした: " + errorText(e));
    }
  };

  // コンテキストメニューを開く
  const handleContextMenu = (
    e: React.MouseEvent,
    variable: application.VariableDTO,
    rowKey: string,
  ) => {
    e.preventDefault();
    setContextMenu({ x: e.clientX, y: e.clientY, variable, rowKey });
  };

  // コンテキストメニューを閉じる。restoreFocus なら、開いた行にフォーカスを返す（Esc で閉じたとき）
  const closeContextMenu = (restoreFocus: boolean) => {
    const rowKey = contextMenu?.rowKey;
    setContextMenu(null);
    if (restoreFocus && rowKey) {
      setFocusedRowKey(rowKey);
      rowRefs.current.get(rowKey)?.focus();
    }
  };
  // Esc で閉じる（フォーカスがメニューの外にあっても）
  useEscapeKey(!!contextMenu, () => closeContextMenu(true));

  // 開いたら最初の項目にフォーカスを置く（矢印キーで選び、Enter で実行できるように）。
  // 描画と同時に移す（useEffect だと、開いた直後に押したキーが行に届いて消える）
  useLayoutEffect(() => {
    if (!contextMenu) return;
    contextMenuRef.current?.querySelector<HTMLButtonElement>("button")?.focus();
  }, [contextMenu]);

  // メニューの中の矢印キー・Tab
  const handleContextMenuKeyDown = (e: React.KeyboardEvent<HTMLDivElement>) => {
    const items = Array.from(
      e.currentTarget.querySelectorAll<HTMLButtonElement>("button"),
    );
    const at = items.indexOf(document.activeElement as HTMLButtonElement);
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const step = e.key === "ArrowDown" ? 1 : -1;
      items[(at + step + items.length) % items.length]?.focus();
    } else if (e.key === "Tab") {
      e.preventDefault();
      closeContextMenu(true);
    }
  };

  return (
    <div className="variable-view">
      <div className="variable-toolbar">
        <button
          onClick={() => addDialogRef.current?.open()}
          className="btn-primary"
        >
          変数を追加
        </button>
        <button
          onClick={() => structTypeDialogRef.current?.open()}
          className="btn-secondary"
        >
          構造体型管理
        </button>
        <button
          onClick={() => bulkMappingDialogRef.current?.open()}
          className="btn-secondary"
          disabled={serverInstances.length === 0}
          title={
            serverInstances.length === 0
              ? "サーバーも接続先も追加されていません"
              : ""
          }
        >
          一括マッピング編集
        </button>
      </div>
      {listError && <div className="error-message">{listError}</div>}

      <table className="variable-table">
        <thead>
          <tr>
            <th>名前</th>
            <th>データ型</th>
            <th>値</th>
            <th>マッピング</th>
          </tr>
        </thead>
        <tbody>
          {flatRows.map((row, idx) => (
            <tr
              key={row.key}
              ref={(el) => {
                if (el) rowRefs.current.set(row.key, el);
                else rowRefs.current.delete(row.key);
              }}
              tabIndex={0}
              onFocus={() => setFocusedRowKey(row.key)}
              onKeyDown={(e) => handleRowKeyDown(e, row, idx)}
              onContextMenu={
                row.depth === 0
                  ? (e) => handleContextMenu(e, row.variable, row.key)
                  : undefined
              }
              className={[
                focusedRowKey === row.key
                  ? "row-focused"
                  : row.isHeader
                    ? "row-header"
                    : "",
                row.depth === 0 && row.isHeader ? "row-root-header" : "",
              ]
                .filter(Boolean)
                .join(" ")}
            >
              <td
                className={`var-name${row.isHeader ? " clickable" : ""}`}
                // 入れ子の深さに応じた字下げ（値が行ごとに変わるので、ここだけ style で指定する）
                style={{ paddingLeft: `${8 + row.depth * 16}px` }}
                onClick={row.isHeader ? () => toggleExpand(row.key) : undefined}
              >
                {row.isHeader ? (
                  <span className="var-name-toggle">
                    <span className="var-expand-icon">
                      {expandedRows.has(row.key) ? "\u25BC" : "\u25B6"}
                    </span>
                    {row.displayName}
                  </span>
                ) : (
                  <span className="var-name-leaf">{row.displayName}</span>
                )}
              </td>
              <td
                className={`var-type${row.isHeader ? "" : " var-type-child"}`}
              >
                <span>{row.dataType}</span>
              </td>
              <td
                className="var-value"
                onClick={() => valueEditDialogRef.current?.openRow(row)}
              >
                {row.isHeader ? (
                  <span className="var-value-summary">
                    {isArrayType(row.dataType) && Array.isArray(row.value)
                      ? `(${row.value.length} 要素)`
                      : `{${row.dataType}}`}
                  </span>
                ) : (
                  <span>{formatScalarValue(row.value, row.dataType)}</span>
                )}
                {row.depth === 0 &&
                  deviceStatusBadges(deviceStatuses[row.variable.id] || []).map(
                    (b) => (
                      <span
                        key={b.key}
                        className={`device-status-badge ${b.cls}`}
                        title={b.title}
                      >
                        {b.label}
                      </span>
                    ),
                  )}
              </td>
              <td
                className={`var-mapping${row.depth === 0 ? " clickable" : ""}`}
                onClick={
                  row.depth === 0
                    ? () => mappingDialogRef.current?.open(row.variable)
                    : undefined
                }
              >
                {row.depth === 0 ? (
                  <span>
                    {(() => {
                      const conflicts = getVariableMappingConflicts(
                        row.variable,
                      );
                      return conflicts.length > 0 ? (
                        <span
                          className="mapping-conflict-icon"
                          title={`以下の変数と重複: ${conflicts.join(", ")}`}
                        >
                          ⚠
                        </span>
                      ) : null;
                    })()}
                    {(() => {
                      const parts: string[] = [];
                      if (
                        row.variable.mappings &&
                        row.variable.mappings.length > 0
                      ) {
                        parts.push(formatMappings(row.variable.mappings));
                      }
                      const npStr = formatNodePublishings(
                        row.variable.nodePublishings,
                      );
                      if (npStr) parts.push(npStr);
                      return parts.length > 0 ? parts.join(", ") : "-";
                    })()}
                  </span>
                ) : (
                  <span className="var-mapping-none">
                    {formatMappingsWithOffset(
                      row.variable.mappings,
                      row.wordOffset,
                    )}
                  </span>
                )}
              </td>
            </tr>
          ))}
          {variables.length === 0 && (
            <tr>
              <td colSpan={4} className="empty-message">
                変数がありません。「変数を追加」ボタンで変数を作成してください。
              </td>
            </tr>
          )}
        </tbody>
      </table>

      {/* コンテキストメニュー */}
      {contextMenu && (
        <div
          ref={contextMenuRef}
          className="context-menu"
          role="menu"
          style={{ top: contextMenu.y, left: contextMenu.x }}
          onContextMenu={(e) => e.preventDefault()}
          onKeyDown={handleContextMenuKeyDown}
        >
          <button
            role="menuitem"
            onClick={() => {
              metaEditDialogRef.current?.open(contextMenu.variable);
              setContextMenu(null);
            }}
          >
            編集
          </button>
          <button
            role="menuitem"
            onClick={() => {
              mappingDialogRef.current?.open(contextMenu.variable);
              setContextMenu(null);
            }}
          >
            マッピング
          </button>
          <button
            role="menuitem"
            className="context-menu-danger"
            onClick={() => {
              handleDeleteVariable(
                contextMenu.variable.id,
                contextMenu.variable.name,
              );
              setContextMenu(null);
            }}
          >
            削除
          </button>
        </div>
      )}
      {contextMenu && (
        <div
          className="context-menu-backdrop"
          onClick={() => closeContextMenu(false)}
          onContextMenu={(e) => {
            e.preventDefault();
            closeContextMenu(false);
          }}
        />
      )}

      <AddVariableDialog
        ref={addDialogRef}
        dataTypes={dataTypes}
        structTypes={structTypes}
        onChanged={loadVariables}
      />

      <MetaEditDialog
        ref={metaEditDialogRef}
        dataTypes={dataTypes}
        structTypes={structTypes}
        onChanged={loadVariables}
      />

      <ValueEditDialog
        ref={valueEditDialogRef}
        structTypes={structTypes}
        onChanged={loadVariables}
        onOpenChange={setIsEditDialogOpen}
      />

      <MappingDialog
        ref={mappingDialogRef}
        variables={variables}
        serverInstances={serverInstances}
        memoryAreasByProtocol={memoryAreasByProtocol}
        getWordCount={getWordCount}
        usesString={usesStringType}
        loadServerInstancesAndAreas={loadServerInstancesAndAreas}
        onChanged={loadVariables}
      />

      <BulkMappingDialog
        ref={bulkMappingDialogRef}
        variables={variables}
        serverInstances={serverInstances}
        memoryAreasByProtocol={memoryAreasByProtocol}
        getWordCount={getWordCount}
        usesString={usesStringType}
        loadServerInstancesAndAreas={loadServerInstancesAndAreas}
        onChanged={loadVariables}
      />
      <StructTypeDialog
        ref={structTypeDialogRef}
        dataTypes={dataTypes}
        structTypes={structTypes}
        onChanged={loadStructTypes}
      />
    </div>
  );
}
