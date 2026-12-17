import { activateOnKey } from "../utils/keyboard";
import { useState, useEffect, useRef } from "react";
import {
  GetScripts,
  GetIntervalPresets,
  CreateScript,
  UpdateScript,
  DeleteScript,
  StartScript,
  StopScript,
  RunScriptOnce,
  GetConsoleLogs,
  ClearConsoleLogs,
} from "../../wailsjs/go/main/App";
import { EventsOn } from "../../wailsjs/runtime/runtime";
import { application } from "../../wailsjs/go/models";
import { Square, Play, SquarePlus } from "lucide-react";
import { Group, Panel, Separator } from "react-resizable-panels";
import { errorText, formatClock } from "../utils/messages";
import { askConfirm } from "./ConfirmDialog";

const DEFAULT_CODE = `// vars で変数を読み書きできます
//
// === 変数 ===
// vars.Counter                 - 変数の値を読む
// vars.Counter = 1             - 変数に書く
// vars["Sensor" + i]           - 名前を組み立てて読む
// vars.Motor1.speed = 100      - 構造体のフィールド
// vars.Values[1] = 5           - 配列の要素（添字は ARRAY[1..3] なら 1〜3）
// "Counter" in vars            - 変数があるかどうか
// Object.keys(vars)            - 変数の名前の一覧
// vars("Counter").status()     - 接続先との同期の状態
//
// === 外部の機器 ===
// clients("PLC-A").send("速度を読む")   - 保存したコマンドを送る
// clients("PLC-A").sendHex("03 00 00 00 01") - 16 進で送る
// clients("PLC-A").polling.start() / .stop()  - ポーリングを開始・停止する
// clients("PLC-A").polling.running           - ポーリング中か
//
// === 時間・日付 ===
// iec.parseTime("T#1s")  /  iec.formatTime(1000)  など
//
// 変数がない・フィールドがない・型に合わない値を書いた、などの失敗はエラーになります
// （エラーは下のコンソールに出ます。try / catch で受け取ることもできます）

// 例: 変数 "Counter" をインクリメント
vars.Counter = vars.Counter + 1;
`;

function generateNewScriptName(scripts: application.ScriptDTO[]) {
  const baseName = "新しいスクリプト";

  const exists = scripts.some((s) => s.name === baseName);

  if (!exists) {
    return baseName;
  }

  let index = 1;

  while (scripts.some((s) => s.name === `${baseName}${index}`)) {
    index++;
  }

  return `${baseName}${index}`;
}

// 選択したスクリプトの編集欄。入力中の内容は自分で持つ（key にスクリプトの ID を渡して、選び直すたびに作り直す）
function ScriptEditPanel({
  script,
  presets,
  onSave,
  onRunOnce,
  onDelete,
  onDirtyChange,
}: {
  script: application.ScriptDTO;
  presets: application.IntervalPresetDTO[];
  onSave: (name: string, code: string, intervalMs: number) => void;
  onRunOnce: (code: string) => void;
  onDelete: () => void;
  // 保存していない変更があるかが変わったときに呼ぶ（ほかのスクリプトを選ぶ前に確かめるため）
  onDirtyChange: (dirty: boolean) => void;
}) {
  const [name, setName] = useState(script.name);
  const [code, setCode] = useState(script.code);
  const [intervalMs, setIntervalMs] = useState(script.intervalMs);
  const dirty =
    name !== script.name ||
    code !== script.code ||
    intervalMs !== script.intervalMs;
  useEffect(() => {
    onDirtyChange(dirty);
    // 変わったときだけ知らせる
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [dirty]);
  useEffect(
    () => () => onDirtyChange(false),
    // 外したとき（ほかのスクリプトを選んだ・消した）に知らせる
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [],
  );

  return (
    <div className="script-panel">
      <div className="editor-card">
        <div className="editor-header-row">
          <div className="form-group">
            <label>名前</label>
            <input
              type="text"
              aria-label="名前"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </div>

          <div className="form-group">
            <label>実行周期</label>
            <select
              aria-label="実行周期"
              value={intervalMs}
              onChange={(e) => setIntervalMs(parseInt(e.target.value))}
            >
              {/* 選択肢にない周期（読み込んだプロジェクトなど）も、そのまま選ばれた状態にする */}
              {!presets.some((p) => p.ms === intervalMs) && (
                <option value={intervalMs}>{intervalMs}ms</option>
              )}
              {presets.map((p) => (
                <option key={p.ms} value={p.ms}>
                  {p.label}
                </option>
              ))}
            </select>
          </div>
        </div>
      </div>

      <div className="editor-body">
        <textarea
          aria-label="コード"
          value={code}
          onChange={(e) => setCode(e.target.value)}
          className="code-editor"
          spellCheck={false}
        />
      </div>

      <div className="editor-footer">
        <div className="editor-footer-left">
          <button
            onClick={() => onSave(name, code, intervalMs)}
            className="btn-primary"
          >
            保存
          </button>
          <button
            onClick={() => onRunOnce(code)}
            className="btn-secondary"
            title="入力中のコードを、保存せずに 1 回だけ実行します。結果とエラーはコンソールに出ます"
          >
            1 回実行
          </button>
        </div>
        <button
          onClick={onDelete}
          className="btn-danger"
          disabled={script.isRunning}
          title={script.isRunning ? "実行中は削除できません" : undefined}
        >
          削除
        </button>
      </div>
    </div>
  );
}

interface ScriptPanelProps {
  // 選んでほしいスクリプトの ID（ログの行から移ってきたとき）。選んだら onSelectRequestHandled を呼ぶ
  selectRequest?: string | null;
  onSelectRequestHandled?: () => void;
}

export function ScriptPanel({
  selectRequest,
  onSelectRequestHandled,
}: ScriptPanelProps = {}) {
  const [scripts, setScripts] = useState<application.ScriptDTO[]>([]);
  const [presets, setPresets] = useState<application.IntervalPresetDTO[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  // 選んでいるスクリプトの編集欄に、保存していない変更があるか
  const [editorDirty, setEditorDirty] = useState(false);
  // selectScript は、ほかのスクリプトを選ぶ。保存していない変更があれば、捨ててよいかを確かめる
  // （以前は黙って捨てていた。#154 U4）
  const selectScript = (id: string | null): boolean => {
    if (id === selectedId) return true;
    if (
      editorDirty &&
      !confirm("スクリプトに保存していない変更があります。捨てますか?")
    ) {
      return false;
    }
    setEditorDirty(false);
    setSelectedId(id);
    return true;
  };
  // 保存・削除・開始・停止に失敗したときのエラー（次の操作が成功すると消える）。
  // スクリプトの実行中のエラーは、ここではなくコンソールに出る
  const [error, setError] = useState<string | null>(null);
  const [consoleLogs, setConsoleLogs] = useState<application.ConsoleLogDTO[]>(
    [],
  );
  const consoleRef = useRef<HTMLDivElement>(null);

  const selectedScript = scripts.find((s) => s.id === selectedId) ?? null;

  // ログの行から移ってきたときは、そのスクリプトを選ぶ（一覧を読み込んでから）
  useEffect(() => {
    if (!selectRequest || !scripts.some((s) => s.id === selectRequest)) return;
    selectScript(selectRequest);
    onSelectRequestHandled?.();
  }, [selectRequest, scripts, onSelectRequestHandled]);

  useEffect(() => {
    loadData();
    const offScripts = EventsOn(
      "plc:scripts-changed",
      (scripts: application.ScriptDTO[]) => {
        setScripts(scripts || []);
      },
    );
    const offLog = EventsOn(
      "plc:console-log-added",
      (entry: application.ConsoleLogDTO) => {
        setConsoleLogs((prev) => {
          const next = [...prev, entry];
          return next.length > 500 ? next.slice(-500) : next;
        });
      },
    );
    const offImported = EventsOn("project:imported", () => {
      loadData();
    });
    return () => {
      offScripts();
      offLog();
      offImported();
    };
  }, []);

  useEffect(() => {
    if (consoleRef.current) {
      consoleRef.current.scrollTop = consoleRef.current.scrollHeight;
    }
  }, [consoleLogs]);

  // 選択中のスクリプトがなくなったら（削除・プロジェクトの読み込み）、先頭を選ぶ
  useEffect(() => {
    if (selectedId && !scripts.some((s) => s.id === selectedId)) {
      setSelectedId(scripts[0]?.id ?? null);
    }
  }, [scripts, selectedId]);

  const loadData = async () => {
    await Promise.all([loadScripts(), loadPresets(), loadConsoleLogs()]);
  };

  const loadScripts = async () => {
    try {
      const s = await GetScripts();
      setScripts(s || []);
    } catch (e) {
      console.error("Failed to load scripts:", e);
    }
  };

  const loadPresets = async () => {
    try {
      const p = await GetIntervalPresets();
      setPresets(p || []);
    } catch (e) {
      console.error("Failed to load presets:", e);
    }
  };

  const loadConsoleLogs = async () => {
    try {
      const logs = await GetConsoleLogs();
      setConsoleLogs(logs || []);
    } catch (e) {
      console.error("Failed to load console logs:", e);
    }
  };

  const handleClearConsoleLogs = async () => {
    try {
      await ClearConsoleLogs();
      setConsoleLogs([]);
      setError(null);
    } catch (e) {
      setError("コンソールを消せませんでした: " + errorText(e));
    }
  };

  // 操作を実行し、失敗したらエラーを表示する。一覧はどちらの場合も読み直す
  const run = async (action: () => Promise<unknown>) => {
    try {
      await action();
      setError(null);
    } catch (e) {
      setError(errorText(e));
    }
    await loadScripts();
  };

  const handleNew = () => {
    // 新しいスクリプトを選ぶので、先に、保存していない変更を捨ててよいかを確かめる
    if (
      editorDirty &&
      !confirm("スクリプトに保存していない変更があります。捨てますか?")
    ) {
      return;
    }
    setEditorDirty(false);
    return run(async () => {
      const created = await CreateScript(
        generateNewScriptName(scripts),
        DEFAULT_CODE,
        1000,
      );
      // 一覧に入ってから選ぶ（先に選ぶと「選んでいたものがなくなった」として、選択が外れる）
      await loadScripts();
      setSelectedId(created.id);
    });
  };

  const handleSave = (
    id: string,
    name: string,
    code: string,
    intervalMs: number,
  ) => run(() => UpdateScript(id, name, code, intervalMs));

  // 結果もエラーもコンソールに出るので、ここでは何も表示しない
  const handleRunOnce = (code: string) => {
    // 結果とエラーは、ホストがコンソールに出す（ここで受け取ったエラーを出すと二重になる）
    RunScriptOnce(code).catch(() => {});
  };

  const handleDelete = async (id: string) => {
    const name = scripts.find((s) => s.id === id)?.name ?? id;
    if (
      !(await askConfirm({
        title: "スクリプトの削除",
        message: `スクリプト "${name}" を削除しますか?`,
        confirmLabel: "削除",
        danger: true,
      }))
    )
      return;
    // 削除したあとは、同じ位置（なければ 1 つ前）のスクリプトを選ぶ
    const index = scripts.findIndex((s) => s.id === id);
    const rest = scripts.filter((s) => s.id !== id);
    run(async () => {
      await DeleteScript(id);
      if (selectedId === id) {
        setSelectedId((rest[index] ?? rest[index - 1])?.id ?? null);
      }
    });
  };

  const handleToggle = (script: application.ScriptDTO) =>
    run(() =>
      script.isRunning ? StopScript(script.id) : StartScript(script.id),
    );

  return (
    <div className="panel panel-fill">
      <Group orientation="horizontal">
        <Panel className="server-tab-list" defaultSize="25%">
          <div className="server-panel-header">
            <span>スクリプト</span>
            <div className="panel-header-actions">
              <button
                onClick={handleNew}
                className="toolbar-icon-button"
                title="スクリプトを追加"
              >
                <SquarePlus size={14} />
              </button>
            </div>
          </div>

          {scripts.map((script) => {
            const isSelected = script.id === selectedId;
            const isRunning = script.isRunning;
            // 実行中でも、直前の実行がエラーなら赤い点と「エラー」を出す（以前は正常なものと同じ緑だった。#154 U10）
            const runError = isRunning ? script.error || "" : "";
            const statusText = runError
              ? `実行中（エラー: ${runError.split("\n")[0]}）`
              : isRunning
                ? "実行中"
                : "停止中";
            return (
              <div
                key={script.id}
                className={`server-tab-item${isSelected ? " selected" : ""}`}
                tabIndex={0}
                aria-current={isSelected ? "true" : undefined}
                onClick={() => selectScript(script.id)}
                onKeyDown={activateOnKey(() => selectScript(script.id))}
              >
                <div className="server-tab-left">
                  <div
                    className={`server-status-dot ${runError ? "error" : isRunning ? "running" : "stopped"}`}
                    title={statusText}
                    role="img"
                    aria-label={statusText}
                  />
                  <span className="server-tab-name">{script.name}</span>
                  {runError && (
                    <span className="script-error-mark" title={statusText}>
                      エラー
                    </span>
                  )}
                  {isSelected && editorDirty && (
                    <span
                      className="script-dirty-mark"
                      title="保存していない変更があります"
                    >
                      *
                    </span>
                  )}
                  {script.name && (
                    <span className="script-interval">
                      {presets.find((p) => p.ms === script.intervalMs)?.label ||
                        `${script.intervalMs}ms`}
                    </span>
                  )}
                </div>
                <div className="server-actions">
                  <button
                    title={isRunning ? "停止" : "開始"}
                    aria-label={`${script.name} を${isRunning ? "停止" : "開始"}`}
                    onClick={(e) => {
                      e.stopPropagation();
                      handleToggle(script);
                    }}
                    className="server-run-icon-button"
                  >
                    {isRunning ? <Square size={14} /> : <Play size={14} />}
                  </button>
                </div>
              </div>
            );
          })}
        </Panel>
        <Panel className="script-tab-content">
          <Group orientation="vertical">
            <Panel className="script-editor-panel">
              {scripts.length === 0 ? (
                <p className="empty-message">スクリプトがありません</p>
              ) : selectedScript ? (
                <ScriptEditPanel
                  key={selectedScript.id}
                  script={selectedScript}
                  presets={presets}
                  onSave={(name, code, intervalMs) =>
                    handleSave(selectedScript.id, name, code, intervalMs)
                  }
                  onRunOnce={handleRunOnce}
                  onDelete={() => handleDelete(selectedScript.id)}
                  onDirtyChange={setEditorDirty}
                />
              ) : (
                <p className="empty-message">スクリプトが選択されていません</p>
              )}
            </Panel>
            <Separator className="console-separator" />
            <Panel defaultSize="25%">
              {error && <div className="error-message">{error}</div>}

              <div className="console-section">
                <div className="console-header">
                  <span>コンソール</span>
                  <button
                    onClick={handleClearConsoleLogs}
                    className="btn-secondary"
                  >
                    クリア
                  </button>
                </div>
                <div className="console-output" ref={consoleRef}>
                  {consoleLogs.length === 0 ? (
                    <span className="console-empty">出力なし</span>
                  ) : (
                    consoleLogs.map((log, i) => (
                      <div key={i} className={`console-entry ${log.level}`}>
                        <span className="console-time">
                          {formatClock(log.at)}
                        </span>
                        <span className="console-script">
                          [{log.scriptName}]
                        </span>
                        <span className="console-message">{log.message}</span>
                      </div>
                    ))
                  )}
                </div>
              </div>
            </Panel>
          </Group>
        </Panel>
      </Group>
    </div>
  );
}
