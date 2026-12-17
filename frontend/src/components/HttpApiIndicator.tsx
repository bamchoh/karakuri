import { useEffect, useState } from "react";
import { GetHTTPAPIStatus, SetHTTPAPIPort } from "../../wailsjs/go/main/App";
import { errorText } from "../utils/messages";

// HTTP API の URL の表示と、ポートの変更。画面の下の帯（ログの見出しの行）の右端に出す
export function HttpApiIndicator() {
  // ポートと、指定できる範囲は、ホストから読む（既定値・範囲を画面に書かない。#154 MD15）。読むまでは何も出さない
  const [port, setPort] = useState<number | null>(null);
  const [range, setRange] = useState({ min: 0, max: 0 });
  // 待ち受けられなかった理由（待ち受けていれば null）。起動のときにポートが使われていると、API は止まっている
  const [stopped, setStopped] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);
  const [input, setInput] = useState("");
  const [error, setError] = useState<string | null>(null);

  const loadStatus = () =>
    GetHTTPAPIStatus().then((st) => {
      setPort(st.port);
      setRange({ min: st.minPort, max: st.maxPort });
      setStopped(st.running ? null : st.error || "起動していません");
    });

  useEffect(() => {
    loadStatus();
  }, []);

  const startEdit = () => {
    setInput(String(port));
    setError(null);
    setEditing(true);
  };

  const save = async () => {
    const value = parseInt(input, 10);
    if (isNaN(value) || value < range.min || value > range.max) {
      setError(`${range.min}〜${range.max} の範囲で入力してください`);
      return;
    }
    try {
      await SetHTTPAPIPort(value);
      setEditing(false);
      setError(null);
    } catch (e: unknown) {
      // 変えられなければ、前のポートのまま動いている（入力欄は開いたままにする）
      setError(errorText(e));
    }
    await loadStatus();
  };

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Enter") save();
    if (e.key === "Escape") setEditing(false);
  };

  if (editing) {
    return (
      <div className="httpapi-indicator">
        <div className="httpapi-edit-form">
          {error && <span className="httpapi-error">{error}</span>}
          <span className="httpapi-label">API port:</span>
          <input
            type="number"
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={handleKeyDown}
            min={range.min}
            max={range.max}
            className="httpapi-port-input"
            aria-label="HTTP API のポート"
            autoFocus
          />
          <button className="httpapi-save-btn" onClick={save}>
            保存
          </button>
          <button
            className="httpapi-cancel-btn"
            onClick={() => setEditing(false)}
            title="キャンセル"
            aria-label="ポートの変更をやめる"
          >
            ✕
          </button>
        </div>
      </div>
    );
  }

  if (port === null) return null;

  return (
    <div
      className="httpapi-indicator"
      title={
        stopped ? `HTTP API は止まっています: ${stopped}` : "HTTP API の URL"
      }
    >
      <span className="httpapi-label">API</span>
      {stopped ? (
        <span className="httpapi-stopped">
          停止中（ポート {port} を使えません）
        </span>
      ) : (
        <span className="httpapi-url">http://localhost:{port}/api</span>
      )}
      <button
        className="httpapi-edit-btn"
        onClick={startEdit}
        title="ポートを変更"
        aria-label="HTTP API のポートを変更"
      >
        ✎
      </button>
    </div>
  );
}
