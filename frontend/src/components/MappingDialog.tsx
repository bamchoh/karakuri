import { forwardRef, useImperativeHandle, useRef, useState } from "react";
import { FocusTrap } from "./FocusTrap";
import {
  UpdateVariableMappings,
  UpdateVariableNodePublishing,
} from "../../wailsjs/go/main/App";
import { application } from "../../wailsjs/go/models";
import { AddressInput } from "./AddressInput";
import { AddressRangeHint } from "./AddressRangeHint";
import {
  addressRangeError,
  addressRangeText,
  convertAddress,
  mappingRange,
  isBitDataType,
  mappingAreaFor,
  mappingWidthLabel,
  selectableAreas,
  selectedAreaId,
  mappingSpan,
  spansOverlap,
} from "../utils/address";
import { useEscapeKey } from "./useEscapeKey";
import { useNodeAddresses } from "./useNodeAddresses";
import {
  BYTE_ORDER_LABELS,
  defaultOrderOf,
  ENDIANNESS_LABELS,
  toOrder,
} from "../utils/mappingOrder";
import { errorText } from "../utils/messages";

export interface MappingDialogHandle {
  // サーバー一覧を読み直してから、変数のマッピングを編集するダイアログを開く
  open: (v: application.VariableDTO) => Promise<void>;
  isOpen: () => boolean;
}

interface Props {
  variables: application.VariableDTO[];
  serverInstances: application.MappingTargetDTO[];
  memoryAreasByProtocol: Record<string, application.MemoryAreaDTO[]>;
  getWordCount: (dataType: string) => number;
  // 型が STRING を含むか（含むときだけ、文字の並びを選ばせる）
  usesString: (dataType: string) => boolean;
  // サーバー一覧とメモリエリアを読み直す（ダイアログを開く直前に呼ぶ）
  loadServerInstancesAndAreas: () => Promise<application.MappingTargetDTO[]>;
  // 保存したあとに呼ぶ（一覧の再読み込み）
  onChanged: () => Promise<void>;
}

// 1 つの変数のマッピング（レジスタ型プロトコル）と公開設定（ノード公開型プロトコル）を編集するダイアログ。
// ワードのエリアと同じメモリをビットごとに見るエリア（area.bitsOf）は、選択肢に出さない。
// 変数の型に合わせて、BOOL ならビットごとに見るエリア（アドレスは「ワード.ビット」）、ほかの型ならワードのエリアに保存する
export const MappingDialog = forwardRef<MappingDialogHandle, Props>(
  function MappingDialog(
    {
      variables,
      serverInstances,
      memoryAreasByProtocol,
      getWordCount,
      usesString,
      loadServerInstancesAndAreas,
      onChanged,
    },
    ref,
  ) {
    const [isOpen, setIsOpen] = useState(false);
    // 保存できなかった理由（ダイアログの中に出す。以前は alert。#154 U20）
    const [saveError, setSaveError] = useState<string | null>(null);
    const [mappingVariable, setMappingVariable] =
      useState<application.VariableDTO | null>(null);
    const [editMappings, setEditMappings] = useState<
      application.ProtocolMappingDTO[]
    >([]);
    const [editNodePublishings, setEditNodePublishings] = useState<
      application.NodePublishingDTO[]
    >([]);
    const { nodeAddresses, loadNodeAddresses } = useNodeAddresses();

    const areasOf = (protocolType: string) =>
      memoryAreasByProtocol[protocolType] || [];
    const areaOf = (protocolType: string, areaId: string) =>
      areasOf(protocolType).find((a) => a.id === areaId);
    const isBitVariable = isBitDataType(mappingVariable?.dataType ?? "");

    // マッピングを、変数の型に合ったエリアに直したものを返す（画面にはこれを出し、これを保存する）。
    // BOOL をワードのエリアに保存してあった場合、アドレスはもともとビットの番号なので、そのまま使う
    const effective = (
      m: application.ProtocolMappingDTO,
    ): application.ProtocolMappingDTO => {
      const target = mappingAreaFor(
        areasOf(m.protocolType),
        m.memoryArea,
        isBitVariable,
      );
      if (!target || target.id === m.memoryArea) return m;
      return {
        ...m,
        memoryArea: target.id,
        address: isBitVariable
          ? m.address
          : convertAddress(
              areaOf(m.protocolType, m.memoryArea),
              target,
              m.address,
            ),
      } as application.ProtocolMappingDTO;
    };

    // マッピングのアドレスの範囲と、範囲外のときの理由（変数が占める大きさの分、収まるかを見る）
    const rangeOf = (m: application.ProtocolMappingDTO) => {
      const { area, count } = mappingRange(
        areaOf(m.protocolType, m.memoryArea),
        mappingVariable?.dataType ?? "",
        getWordCount(mappingVariable?.dataType ?? ""),
      );
      return {
        range: addressRangeText(area),
        error: addressRangeError(area, m.address, count),
      };
    };
    const hasRangeError = editMappings
      .map(effective)
      .some((m) => rangeOf(m).error !== null);

    // プロトコルの、最初に選ばれるエリア（変数の型に合ったもの）
    const defaultAreaId = (protocolType: string): string => {
      const areas = areasOf(protocolType);
      const first = selectableAreas(areas)[0]?.id || "";
      return mappingAreaFor(areas, first, isBitVariable)?.id ?? first;
    };

    // マッピングダイアログを開く
    const open = async (v: application.VariableDTO) => {
      const instances = await loadServerInstancesAndAreas();
      for (const inst of instances) {
        if (inst.supportsNodePublishing) {
          loadNodeAddresses(inst.protocolType, [v.id]);
        }
      }
      setMappingVariable(v);
      // 並びが空のマッピング（項目を足す前に保存したもの）は、上位が先として出す
      setEditMappings(
        (v.mappings || []).map(
          (m) =>
            ({
              ...m,
              endianness: toOrder(m.endianness),
              byteOrder: toOrder(m.byteOrder),
            }) as application.ProtocolMappingDTO,
        ),
      );
      setEditNodePublishings(v.nodePublishings ? [...v.nodePublishings] : []);
      setSaveError(null);
      setIsOpen(true);
    };

    const isOpenRef = useRef(isOpen);
    isOpenRef.current = isOpen;
    useImperativeHandle(ref, () => ({ open, isOpen: () => isOpenRef.current }));
    useEscapeKey(isOpen, () => setIsOpen(false));

    // 指定したマッピングが他の変数のマッピングと重複しているか確認し、変数名一覧を返す
    const findMappingConflicts = (
      mapping: application.ProtocolMappingDTO,
    ): string[] => {
      if (!mappingVariable) return [];
      // 占める場所はビットの番号で比べる（BOOL・ビットのエリア・同じメモリを指すエリアも正しく比べるため）
      const spanOf = (m: application.ProtocolMappingDTO, dataType: string) =>
        mappingSpan(
          areaOf(m.protocolType, m.memoryArea),
          m.memoryArea,
          dataType,
          getWordCount(dataType),
          m.address,
        );
      const curr = spanOf(mapping, mappingVariable.dataType);
      const conflicts: string[] = [];

      for (const v of variables) {
        if (v.id === mappingVariable.id || !v.mappings) continue;
        for (const vm of v.mappings) {
          if (vm.protocolType !== mapping.protocolType) continue;
          if (spansOverlap(curr, spanOf(vm, v.dataType))) {
            conflicts.push(v.name);
            break;
          }
        }
      }
      return conflicts;
    };

    // マッピングを追加
    const handleAddMapping = () => {
      const firstProtocol = serverInstances[0]?.protocolType || "";
      setEditMappings([
        ...editMappings,
        {
          protocolType: firstProtocol,
          memoryArea: defaultAreaId(firstProtocol),
          address: 0,
          // 並びは、マッピング先のプロトコルの既定（オムロン・三菱は下位ワードが先）
          ...defaultOrderOf(serverInstances, firstProtocol),
        } as application.ProtocolMappingDTO,
      ]);
    };

    // マッピングを削除
    const handleRemoveMapping = (index: number) => {
      setEditMappings(editMappings.filter((_, i) => i !== index));
    };

    // マッピングを保存
    const handleSaveMappings = async () => {
      if (!mappingVariable) return;
      // 範囲外のアドレスは、保存しても動かないので止める
      if (hasRangeError) return;
      // 公開できない変数は、マッピングだけ保存される前に止める
      for (const pub of editNodePublishings) {
        const error =
          nodeAddresses[pub.protocolType]?.[mappingVariable.id]?.error;
        if (pub.enabled && error) {
          setSaveError(error);
          return;
        }
      }
      setSaveError(null);
      try {
        await UpdateVariableMappings(
          mappingVariable.id,
          editMappings.map(effective),
        );
        for (const pub of editNodePublishings) {
          await UpdateVariableNodePublishing(
            mappingVariable.id,
            pub.protocolType,
            pub,
          );
        }
        await onChanged();
        setIsOpen(false);
        setMappingVariable(null);
      } catch (e) {
        setSaveError("マッピングを保存できませんでした: " + errorText(e));
      }
    };

    if (!isOpen || !mappingVariable) return null;
    return (
      <FocusTrap onConfirm={handleSaveMappings}>
        <div className="dialog dialog-w500">
          <h3>マッピング設定: {mappingVariable.name}</h3>
          <div className="dialog-content">
            <p className="dialog-description">
              この変数をプロトコルのアドレスにマッピングします。
            </p>

            {editMappings.map(effective).map((m, index) => (
              <div key={index} className="dialog-section">
                {/* ヘッダ行 */}
                <div className="dialog-row">
                  <label
                    className="mapping-col"
                    htmlFor={`mapping-${index}-protocol`}
                  >
                    プロトコル
                  </label>
                  <label
                    className="mapping-col"
                    htmlFor={`mapping-${index}-area`}
                  >
                    メモリエリア
                  </label>
                  <label className="mapping-col-width">ビット幅</label>
                  <label
                    className="mapping-col"
                    htmlFor={`mapping-${index}-address`}
                  >
                    アドレス
                  </label>
                  <label
                    className="mapping-col"
                    htmlFor={`mapping-${index}-endianness`}
                  >
                    ワードの並び
                  </label>
                  <span className="mapping-col-spacer"></span>
                </div>
                {/* コントロール行 */}
                <div className="dialog-row">
                  <select
                    id={`mapping-${index}-protocol`}
                    className="mapping-col"
                    value={m.protocolType}
                    onChange={(e) => {
                      const updated = [...editMappings];
                      const newProtocol = e.target.value;
                      const firstArea = defaultAreaId(newProtocol);
                      updated[index] = {
                        ...m,
                        protocolType: newProtocol,
                        memoryArea: firstArea,
                        // 並びは、選び直したプロトコルの既定にする
                        ...defaultOrderOf(serverInstances, newProtocol),
                        address: convertAddress(
                          areaOf(m.protocolType, m.memoryArea),
                          areaOf(newProtocol, firstArea),
                          m.address,
                        ),
                      };
                      setEditMappings(updated);
                    }}
                  >
                    {serverInstances.map((inst) => (
                      <option key={inst.protocolType} value={inst.protocolType}>
                        {inst.displayName}
                      </option>
                    ))}
                  </select>

                  <select
                    id={`mapping-${index}-area`}
                    className="mapping-col"
                    value={selectedAreaId(
                      areasOf(m.protocolType),
                      m.memoryArea,
                    )}
                    onChange={(e) => {
                      // 選んだエリアを、変数の型に合ったエリアにして、同じワードを指すようにアドレスを直す
                      const target = mappingAreaFor(
                        areasOf(m.protocolType),
                        e.target.value,
                        isBitVariable,
                      );
                      const updated = [...editMappings];
                      updated[index] = {
                        ...m,
                        memoryArea: target?.id ?? e.target.value,
                        address: convertAddress(
                          areaOf(m.protocolType, m.memoryArea),
                          target,
                          m.address,
                        ),
                      };
                      setEditMappings(updated);
                    }}
                  >
                    {selectableAreas(areasOf(m.protocolType)).map((a) => (
                      <option key={a.id} value={a.id}>
                        {a.displayName}
                      </option>
                    ))}
                  </select>

                  <span className="mapping-col-width mapping-width">
                    {mappingWidthLabel(
                      mappingVariable.dataType,
                      getWordCount(mappingVariable.dataType),
                    )}
                  </span>

                  <AddressInput
                    id={`mapping-${index}-address`}
                    className="mapping-col"
                    area={areaOf(m.protocolType, m.memoryArea)}
                    value={m.address}
                    invalid={rangeOf(m).error !== null}
                    onChange={(address) => {
                      const updated = [...editMappings];
                      updated[index] = { ...m, address };
                      setEditMappings(updated);
                    }}
                  />

                  <select
                    id={`mapping-${index}-endianness`}
                    className="mapping-col"
                    value={m.endianness}
                    disabled={isBitVariable}
                    title={
                      isBitVariable
                        ? "1 ビットの変数には関係しません"
                        : undefined
                    }
                    onChange={(e) => {
                      const updated = [...editMappings];
                      updated[index] = {
                        ...m,
                        endianness: e.target.value,
                      };
                      setEditMappings(updated);
                    }}
                  >
                    <option value="big">{ENDIANNESS_LABELS.big}</option>
                    <option value="little">{ENDIANNESS_LABELS.little}</option>
                  </select>

                  <button
                    onClick={() => handleRemoveMapping(index)}
                    className="btn-small btn-danger mapping-col-remove"
                  >
                    X
                  </button>
                </div>
                <div className="mapping-range-row">
                  <AddressRangeHint {...rangeOf(m)} />
                </div>
                {usesString(mappingVariable.dataType) && (
                  <div className="dialog-row mapping-byte-order-row">
                    <label htmlFor={`mapping-byte-order-${index}`}>
                      文字の並び
                    </label>
                    <select
                      id={`mapping-byte-order-${index}`}
                      value={toOrder(m.byteOrder)}
                      title="STRING の 1 ワードに入る 2 文字のうち、先の文字を上位・下位のどちらのバイトに置くか（三菱は下位バイトが先）"
                      onChange={(e) => {
                        const updated = [...editMappings];
                        updated[index] = { ...m, byteOrder: e.target.value };
                        setEditMappings(updated);
                      }}
                    >
                      <option value="big">{BYTE_ORDER_LABELS.big}</option>
                      <option value="little">{BYTE_ORDER_LABELS.little}</option>
                    </select>
                  </div>
                )}
                {(() => {
                  const conflicts = findMappingConflicts(m);
                  if (conflicts.length === 0) return null;
                  return (
                    <div className="mapping-conflict-warning">
                      ⚠ 以下の変数と重複しています: {conflicts.join(", ")}
                    </div>
                  );
                })()}
              </div>
            ))}

            <button onClick={handleAddMapping} className="btn-secondary">
              + マッピング追加
            </button>

            {/* プロトコル公開設定（SupportsNodePublishing が true のサーバーのみ表示）*/}
            {(() => {
              const publishableServers = serverInstances.filter(
                (i) => i.supportsNodePublishing,
              );
              if (publishableServers.length === 0) return null;
              return (
                <div className="dialog-section publish-section">
                  <h4 className="publish-title">プロトコル公開設定</h4>
                  {publishableServers.map((server) => {
                    const pub = editNodePublishings.find(
                      (p) => p.protocolType === server.protocolType,
                    ) ?? {
                      protocolType: server.protocolType,
                      enabled: false,
                      accessMode: "readwrite",
                    };
                    const updatePub = (
                      patch: Partial<application.NodePublishingDTO>,
                    ) => {
                      const updated = editNodePublishings.filter(
                        (p) => p.protocolType !== server.protocolType,
                      );
                      setEditNodePublishings([
                        ...updated,
                        { ...pub, ...patch },
                      ]);
                    };
                    return (
                      <div
                        key={server.protocolType}
                        className="dialog-row publish-row"
                      >
                        <label className="publish-protocol">
                          {server.displayName}
                        </label>
                        <label className="publish-check">
                          <input
                            type="checkbox"
                            checked={pub.enabled}
                            onChange={(e) =>
                              updatePub({ enabled: e.target.checked })
                            }
                          />
                          公開する
                        </label>
                        <select
                          value={pub.accessMode}
                          disabled={!pub.enabled}
                          onChange={(e) =>
                            updatePub({ accessMode: e.target.value })
                          }
                        >
                          <option value="read">Read Only</option>
                          <option value="write">Write Only</option>
                          <option value="readwrite">Read / Write</option>
                        </select>
                        {pub.enabled &&
                          mappingVariable &&
                          (() => {
                            const addr =
                              nodeAddresses[server.protocolType]?.[
                                mappingVariable.id
                              ];
                            return addr?.error ? (
                              <span className="node-address-error">
                                ⚠ {addr.error}
                              </span>
                            ) : (
                              <span className="publish-nodeid">
                                {addr?.address ?? ""}
                              </span>
                            );
                          })()}
                      </div>
                    );
                  })}
                </div>
              );
            })()}
          </div>
          {saveError && <div className="error-message">{saveError}</div>}
          <div className="dialog-buttons">
            <button onClick={() => setIsOpen(false)} className="btn-secondary">
              キャンセル
            </button>
            <button
              onClick={handleSaveMappings}
              className="btn-primary"
              disabled={hasRangeError}
              title={hasRangeError ? "範囲外のアドレスがあります" : undefined}
            >
              保存
            </button>
          </div>
        </div>
      </FocusTrap>
    );
  },
);
