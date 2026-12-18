import { forwardRef, useImperativeHandle, useRef, useState } from "react";
import { FocusTrap } from "./FocusTrap";
import { UpdateVariable } from "../../wailsjs/go/main/App";
import { application } from "../../wailsjs/go/models";
import { DataTypeFields } from "./DataTypeFields";
import { useEscapeKey } from "./useEscapeKey";
import {
  buildDataTypeFromForm,
  DataTypeFormValue,
  defaultDataTypeForm,
  isStructType,
  parseDataTypeToForm,
} from "./variableTypes";
import { errorText } from "../utils/messages";

export interface MetaEditDialogHandle {
  // 変数の現在の名前・データ型をフォームに入れて開く
  open: (v: application.VariableDTO) => void;
  isOpen: () => boolean;
}

interface Props {
  dataTypes: application.DataTypeInfoDTO[];
  structTypes: application.StructTypeDTO[];
  // 変数を更新したあとに呼ぶ（一覧の再読み込み）
  onChanged: () => Promise<void>;
}

// 変数の名前・データ型を変更するダイアログ
export const MetaEditDialog = forwardRef<MetaEditDialogHandle, Props>(
  function MetaEditDialog({ dataTypes, structTypes, onChanged }, ref) {
    const [isOpen, setIsOpen] = useState(false);
    // 保存できなかった理由（ダイアログの中に出す。以前は alert。#154 U20）
    const [saveError, setSaveError] = useState<string | null>(null);
    const [variableId, setVariableId] = useState("");
    const [name, setName] = useState("");
    const [type, setType] = useState<DataTypeFormValue>(defaultDataTypeForm);

    const open = (v: application.VariableDTO) => {
      setVariableId(v.id);
      setName(v.name);
      setType(
        parseDataTypeToForm(v.dataType, isStructType, defaultDataTypeForm()),
      );
      setSaveError(null);
      setIsOpen(true);
    };

    const isOpenRef = useRef(isOpen);
    isOpenRef.current = isOpen;
    useImperativeHandle(ref, () => ({ open, isOpen: () => isOpenRef.current }));
    useEscapeKey(isOpen, () => setIsOpen(false));

    // 変数の名前・データ型を保存する
    const handleSave = async () => {
      if (!name.trim()) return;
      setSaveError(null);
      try {
        await UpdateVariable(
          variableId,
          name.trim(),
          buildDataTypeFromForm(type),
        );
        await onChanged();
        setIsOpen(false);
      } catch (e) {
        setSaveError("変数を保存できませんでした: " + errorText(e));
      }
    };

    if (!isOpen) return null;
    return (
      <FocusTrap onConfirm={handleSave}>
        <div className="dialog">
          <h3>変数を編集</h3>
          <div className="dialog-content">
            <div className="dialog-row">
              <label htmlFor="meta-edit-1">変数名:</label>
              <input
                id="meta-edit-1"
                type="text"
                value={name}
                onChange={(e) => setName(e.target.value)}
                autoFocus
              />
            </div>
            <DataTypeFields
              value={type}
              onChange={setType}
              dataTypes={dataTypes}
              structTypes={structTypes}
            />
            <p className="dialog-note">
              ※ データタイプを変更すると値はデフォルト値にリセットされます
            </p>
          </div>
          {saveError && <div className="error-message">{saveError}</div>}
          <div className="dialog-buttons">
            <button onClick={() => setIsOpen(false)} className="btn-secondary">
              キャンセル
            </button>
            <button onClick={handleSave} className="btn-primary">
              保存
            </button>
          </div>
        </div>
      </FocusTrap>
    );
  },
);
