import {
  useState,
  useEffect,
  useCallback,
  forwardRef,
  useImperativeHandle,
  ReactNode,
} from "react";
import {
  GetProtocolSchema,
  GetServerConfig,
  UpdateServerConfig,
  GetUnitIDSettings,
  SetUnitIDEnabled,
  SetDisabledUnitIDs,
} from "../../wailsjs/go/main/App";
import { application } from "../../wailsjs/go/models";
import { Trash2 } from "lucide-react";
import { DynamicField, visibleFields } from "./DynamicField";
import { serverStatusClass } from "./serverStatus";
import { errorText, serverStatusLabel } from "../utils/messages";

// サーバー画面の右側: 選択したサーバーの見出し（名前・状態・削除）と、タブ。
//   - 設定: プロトコルのスキーマから作るフォーム・UnitID の応答設定
//   - レジスタ / モニタリング: 中身は親が children で渡す（レジスタを持つサーバーだけ）
//   - 証明書: 中身は親が children で渡す（証明書のストアを持つサーバーだけ。OPC UA）
// 親からは ref の save() / revert() で、設定の保存していない変更を保存・破棄できる。
// 設定は、ほかのタブを見ている間も隠すだけなので、入力中の内容は消えない。

// サーバーの右側のタブ
export type ServerSubTab =
  "settings" | "registers" | "monitoring" | "certificates";

const SERVER_SUB_TAB_LABELS: Record<ServerSubTab, string> = {
  settings: "設定",
  registers: "レジスタ",
  monitoring: "モニタリング",
  certificates: "証明書",
};

// serverSubTabs は、サーバーで出すタブ（設定はいつも先頭）
export function serverSubTabs(
  instance: application.ServerInstanceDTO,
): ServerSubTab[] {
  const tabs: ServerSubTab[] = ["settings"];
  // レジスタを持たないサーバー（ノード公開型のプロトコル）には、レジスタとモニタリングがない
  if (!instance.supportsNodePublishing) tabs.push("registers", "monitoring");
  if (instance.supportsCertificates) tabs.push("certificates");
  return tabs;
}

export interface ServerConfigPaneHandle {
  save: () => Promise<void>;
  revert: () => Promise<void>;
}

interface ServerConfigPaneProps {
  instance: application.ServerInstanceDTO;
  serialPorts: string[];
  onRefreshPorts: () => void;
  onRemove: (protocolType: string) => void;
  onDirtyChange: (dirty: boolean) => void;
  // 出すタブ（serverSubTabs()。設定だけなら、タブの並びを出さない）
  tabs: ServerSubTab[];
  tab: ServerSubTab;
  onTabChange: (tab: ServerSubTab) => void;
  // 設定以外のタブ（レジスタ・モニタリング・証明書）の中身
  children?: ReactNode;
}

export const ServerConfigPane = forwardRef<
  ServerConfigPaneHandle,
  ServerConfigPaneProps
>(function ServerConfigPane(
  {
    instance,
    serialPorts,
    onRefreshPorts,
    onRemove,
    onDirtyChange,
    tabs,
    tab,
    onTabChange,
    children,
  },
  ref,
) {
  const [schema, setSchema] = useState<application.ProtocolSchemaDTO | null>(
    null,
  );
  const [config, setConfig] = useState<application.ServerConfigDTO | null>(
    null,
  );
  const [isDirty, setIsDirty] = useState(false);
  const [paneError, setPaneError] = useState<string | null>(null);
  const [unitIDSettings, setUnitIDSettings] =
    useState<application.UnitIDSettingsDTO | null>(null);
  const [disabledUnitIds, setDisabledUnitIds] = useState<Set<number>>(
    new Set(),
  );

  const isRunning = instance.status === "Running";

  const statusClass = serverStatusClass(instance.status);

  const loadSettings = useCallback(async () => {
    try {
      setPaneError(null);
      const [s, cfg, unitSettings] = await Promise.all([
        GetProtocolSchema(instance.protocolType),
        GetServerConfig(instance.protocolType),
        GetUnitIDSettings(instance.protocolType),
      ]);
      setSchema(s);
      setConfig(cfg);
      if (unitSettings) {
        setUnitIDSettings(unitSettings);
        setDisabledUnitIds(new Set(unitSettings.disabledIds || []));
      }
      setIsDirty(false);
      onDirtyChange(false);
    } catch (e) {
      setPaneError(errorText(e));
    }
  }, [instance.protocolType, onDirtyChange]);

  useEffect(() => {
    loadSettings();
  }, [loadSettings]);

  useImperativeHandle(
    ref,
    () => ({
      save: async () => {
        if (config) {
          try {
            setPaneError(null);
            await UpdateServerConfig(config);
            await loadSettings();
          } catch (e) {
            setPaneError(errorText(e));
          }
        }
      },
      revert: async () => {
        await loadSettings();
      },
    }),
    [config, loadSettings],
  );

  const currentVariantId = config?.variant || instance.variant;
  const currentVariant = schema?.variants.find(
    (v) => v.id === currentVariantId,
  );
  const fields = currentVariant?.fields || [];

  const handleVariantChange = (variantId: string) => {
    if (config) {
      setConfig({ ...config, variant: variantId });
      setIsDirty(true);
      onDirtyChange(true);
    }
  };

  const handleSettingChange = (fieldName: string, value: any) => {
    if (config) {
      setConfig({
        ...config,
        settings: { ...config.settings, [fieldName]: value },
      });
      setIsDirty(true);
      onDirtyChange(true);
    }
  };

  const handleSaveConfig = async () => {
    if (config) {
      try {
        setPaneError(null);
        await UpdateServerConfig(config);
        await loadSettings();
      } catch (e) {
        setPaneError(errorText(e));
      }
    }
  };

  const handleUnitIdToggle = async (unitId: number, enabled: boolean) => {
    try {
      await SetUnitIDEnabled(instance.protocolType, unitId, enabled);
      const newDisabled = new Set(disabledUnitIds);
      if (enabled) {
        newDisabled.delete(unitId);
      } else {
        newDisabled.add(unitId);
      }
      setDisabledUnitIds(newDisabled);
    } catch (e) {
      setPaneError(errorText(e));
    }
  };

  // すべてのUnitID を、まとめてオン・オフにする（#154 U19。以前は 247 個のチェックを 1 つずつ外すしかなかった）
  const handleUnitIdSetAll = async (enabled: boolean) => {
    const ids = enabled ? [] : unitIdRange;
    try {
      await SetDisabledUnitIDs(instance.protocolType, ids);
      setDisabledUnitIds(new Set(ids));
    } catch (e) {
      setPaneError(errorText(e));
    }
  };

  const unitIdRange = unitIDSettings
    ? Array.from(
        { length: unitIDSettings.max - unitIDSettings.min + 1 },
        (_, i) => unitIDSettings.min + i,
      )
    : [];

  const showsSettings = tab === "settings";

  return (
    <div className="server-config-pane">
      <div className="server-config-pane-header">
        <div className="server-config-pane-title">
          <span className="server-config-pane-name">
            {instance.displayName}
          </span>
          <span className={`server-status-badge ${statusClass}`}>
            {serverStatusLabel(instance.status)}
          </span>
        </div>
        <div className="server-config-pane-actions">
          <button
            onClick={() => onRemove(instance.protocolType)}
            className="btn-danger"
            disabled={isRunning}
            title={isRunning ? "起動中は削除できません" : "サーバーを削除"}
            aria-label={`${instance.displayName} を削除`}
          >
            <Trash2 size={16} />
          </button>
        </div>
      </div>

      {/* 設定のほかにタブがあるサーバーだけ、タブで切り替える */}
      {tabs.length > 1 && (
        <div className="sub-tab-nav server-sub-tabs">
          {tabs.map((id) => (
            <button
              key={id}
              className={`sub-tab-button ${tab === id ? "active" : ""}`}
              onClick={() => onTabChange(id)}
            >
              {SERVER_SUB_TAB_LABELS[id]}
            </button>
          ))}
        </div>
      )}

      {paneError && (
        <div className="error-message config-error">{paneError}</div>
      )}

      {/* 設定以外のタブの中身（レジスタ・モニタリング・証明書）。設定を見ている間は隠す */}
      {tabs.length > 1 && (
        <div
          className={`server-sub-tab-body${showsSettings ? " server-sub-tab-hidden" : ""}`}
        >
          {children}
        </div>
      )}

      {/* 設定は、ほかのタブを見ている間も入力中の内容を保つため、隠すだけにする */}
      <div
        className={`vscode-settings-list${showsSettings ? "" : " server-sub-tab-hidden"}`}
      >
        {schema && schema.variants.length > 1 && config && (
          <div className="vscode-setting-item">
            <div className="vscode-setting-label">サーバータイプ</div>
            <div className="vscode-setting-control">
              <select
                value={config.variant}
                onChange={(e) => handleVariantChange(e.target.value)}
                disabled={isRunning}
              >
                {schema.variants.map((v) => (
                  <option key={v.id} value={v.id}>
                    {v.displayName}
                  </option>
                ))}
              </select>
            </div>
          </div>
        )}

        {(() => {
          // カテゴリ順序を保持しながらグループ化（空カテゴリは先頭）
          const categoryOrder: string[] = [];
          const grouped: Record<string, application.FieldDTO[]> = {};
          for (const field of visibleFields(fields, config?.settings)) {
            const cat = field.category || "";
            if (!grouped[cat]) {
              grouped[cat] = [];
              categoryOrder.push(cat);
            }
            grouped[cat].push(field);
          }
          const hasCategories = categoryOrder.some((c) => c !== "");
          return categoryOrder.map((cat) => (
            <div key={cat || "__uncategorized__"}>
              {hasCategories && cat && (
                <div className="vscode-setting-category">{cat}</div>
              )}
              {grouped[cat].map((field) => (
                <DynamicField
                  key={field.name}
                  field={field}
                  value={config?.settings?.[field.name]}
                  onChange={(value) => handleSettingChange(field.name, value)}
                  disabled={isRunning}
                  serialPorts={serialPorts}
                  onRefreshPorts={onRefreshPorts}
                />
              ))}
            </div>
          ));
        })()}

        {schema?.capabilities.supportsUnitId && unitIDSettings && (
          <div className="unit-id-section">
            <h4>UnitID 応答設定</h4>
            <p className="help-text">
              オフにした UnitID には応答しません（既定:
              すべて応答）。切り替えは、保存しなくてもすぐ反映されます
            </p>
            <div className="unit-id-actions">
              <button
                className="btn-secondary"
                onClick={() => handleUnitIdSetAll(true)}
                disabled={disabledUnitIds.size === 0}
              >
                すべてオン
              </button>
              <button
                className="btn-secondary"
                onClick={() => handleUnitIdSetAll(false)}
                disabled={disabledUnitIds.size === unitIdRange.length}
              >
                すべてオフ
              </button>
              <span className="unit-id-count">
                応答する UnitID: {unitIdRange.length - disabledUnitIds.size} /{" "}
                {unitIdRange.length}
              </span>
            </div>
            <div className="unit-id-grid">
              {unitIdRange.map((unitId) => (
                <label key={unitId} className="unit-id-toggle">
                  <input
                    type="checkbox"
                    checked={!disabledUnitIds.has(unitId)}
                    onChange={(e) =>
                      handleUnitIdToggle(unitId, e.target.checked)
                    }
                  />
                  <span className="unit-id-label">{unitId}</span>
                </label>
              ))}
            </div>
          </div>
        )}
      </div>

      <div
        className={`server-config-pane-footer${showsSettings ? "" : " server-sub-tab-hidden"}`}
      >
        <button
          onClick={handleSaveConfig}
          disabled={isRunning}
          className={isDirty ? "btn-primary" : "btn-secondary"}
        >
          {isDirty ? "保存 *" : "保存"}
        </button>
      </div>
    </div>
  );
});
