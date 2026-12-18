import {
  CSSProperties,
  PointerEvent as ReactPointerEvent,
  ReactNode,
  useEffect,
  useRef,
  useState,
} from "react";
import { ChevronDown, ChevronUp, Eraser } from "lucide-react";
import { ClearAppLogs, GetAppLogs } from "../../wailsjs/go/main/App";
import { EventsOn } from "../../wailsjs/runtime/runtime";
import { application } from "../../wailsjs/go/models";
import { WatchPanel } from "./WatchPanel";
import { errorText, formatClock } from "../utils/messages";
import { showMessage } from "./ConfirmDialog";
import { clampPanelHeight, panelHeightForKey } from "../utils/panelHeight";

// 下の帯の中身の高さは、アプリを閉じても覚えておく
const HEIGHT_KEY = "karakuri.bottomPanelHeight";
function loadPanelHeight(): number {
  return clampPanelHeight(
    Number(localStorage.getItem(HEIGHT_KEY) ?? NaN),
    window.innerHeight,
  );
}

// 画面に持っておくログの件数（Go 側が持つ件数と同じ）
const MAX_LOGS = 1000;

const LEVEL_LABELS: Record<string, string> = {
  info: "情報",
  warn: "警告",
  error: "エラー",
};

// ログの行き先（AppLogDTO.target）。"server:<プロトコルタイプ>" / "client:<接続先の ID>" / "script:<スクリプトの ID>"
export type LogTargetKind = "server" | "client" | "script";
export interface LogTarget {
  kind: LogTargetKind;
  id: string;
}

export function parseLogTarget(target: string | undefined): LogTarget | null {
  const i = (target ?? "").indexOf(":");
  if (i <= 0) return null;
  const kind = target!.slice(0, i);
  const id = target!.slice(i + 1);
  if ((kind !== "server" && kind !== "client" && kind !== "script") || !id) {
    return null;
  }
  return { kind, id };
}

const TARGET_TITLES: Record<LogTargetKind, string> = {
  server: "通信画面で、このサーバーを開く",
  client: "通信画面で、この接続先を開く",
  script: "スクリプトのページで、このスクリプトを開く",
};

interface Props {
  // ログの行の出どころを押したときに呼ぶ（該当のサーバー・接続先・スクリプトの画面に移る）
  onNavigate?: (target: LogTarget) => void;
  // 見出しの行の右端に出すもの（HTTP API の URL など）。この行を、画面の下の帯として使う
  status?: ReactNode;
}

// ログの出どころ。行き先があれば、押すとその画面に移るボタンにする
function LogSource({
  log,
  onNavigate,
}: {
  log: application.AppLogDTO;
  onNavigate?: (target: LogTarget) => void;
}) {
  const target = parseLogTarget(log.target);
  if (!target || !onNavigate) {
    return <span className="app-log-source">[{log.source}]</span>;
  }
  return (
    <button
      className="app-log-source app-log-link"
      title={TARGET_TITLES[target.kind]}
      onClick={() => onNavigate(target)}
    >
      [{log.source}]
    </button>
  );
}

// アプリ全体のログの欄。どのページでも画面の下に出す（開閉できる）。
// サーバーの起動・停止、クライアントの通信エラー、プロジェクトの保存・読み込みなどが出る。
// スクリプトの出力（console.log など）は、スクリプトのページのコンソールに出る（ここには出ない）。
//
// 開いたときに持っているログを読み、以後は Wails イベント plc:app-log-added で 1 件ずつ受け取る
// （消されたときは plc:app-log-cleared）。
// 閉じている間に届いた警告・エラーは、見出しに件数を出す。
// 行き先のあるログ（サーバー・接続先・スクリプトのもの）は、出どころを押すと、その画面に移る
export function AppLogPanel({ onNavigate, status }: Props) {
  const [logs, setLogs] = useState<application.AppLogDTO[]>([]);
  // 開いている欄（閉じていれば null）。"log" はログ、"watch" はモニタリング
  const [tab, setTab] = useState<"log" | "watch" | null>(null);
  const open = tab === "log";

  // 中身（ログ・モニタリング）の高さ
  const [height, setHeight] = useState(loadPanelHeight);
  const changeHeight = (h: number) => {
    setHeight(h);
    localStorage.setItem(HEIGHT_KEY, String(h));
  };
  // 窓を小さくしたら、収まる高さにする
  useEffect(() => {
    const onResize = () =>
      setHeight((h) => clampPanelHeight(h, window.innerHeight));
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);
  const startResize = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return;
    e.preventDefault();
    const handle = e.currentTarget;
    handle.setPointerCapture(e.pointerId);
    const startY = e.clientY;
    const startHeight = height;
    const onMove = (ev: PointerEvent) =>
      changeHeight(
        clampPanelHeight(
          startHeight + (startY - ev.clientY),
          window.innerHeight,
        ),
      );
    const onUp = () => {
      handle.removeEventListener("pointermove", onMove);
      handle.removeEventListener("pointerup", onUp);
      handle.removeEventListener("pointercancel", onUp);
    };
    handle.addEventListener("pointermove", onMove);
    handle.addEventListener("pointerup", onUp);
    handle.addEventListener("pointercancel", onUp);
  };
  // 閉じている間に届いた警告・エラーの件数（開くと 0 に戻す）
  const [unseen, setUnseen] = useState({ warn: 0, error: 0 });
  const openRef = useRef(open);
  openRef.current = open;
  const outputRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let cancelled = false;
    // イベントの登録を先にして、読み込みとの間に届いたログを取りこぼさない（重なった分は番号で除く）
    const off = EventsOn(
      "plc:app-log-added",
      (entry: application.AppLogDTO) => {
        setLogs((prev) =>
          prev.some((l) => l.id === entry.id)
            ? prev
            : [...prev, entry].slice(-MAX_LOGS),
        );
        if (
          !openRef.current &&
          (entry.level === "warn" || entry.level === "error")
        ) {
          setUnseen((prev) => ({
            ...prev,
            [entry.level]: prev[entry.level as "warn" | "error"] + 1,
          }));
        }
      },
    );
    GetAppLogs()
      .then((loaded) => {
        if (cancelled) return;
        setLogs((prev) => {
          const known = new Set((loaded || []).map((l) => l.id));
          return [...(loaded || []), ...prev.filter((l) => !known.has(l.id))]
            .sort((a, b) => a.id - b.id)
            .slice(-MAX_LOGS);
        });
      })
      .catch((e) => console.error("Failed to load app logs:", e));
    // 画面の外（REST API など）から消されたときも、表示を空にする
    const offCleared = EventsOn("plc:app-log-cleared", () => {
      setLogs([]);
      setUnseen({ warn: 0, error: 0 });
    });
    return () => {
      cancelled = true;
      off();
      offCleared();
    };
  }, []);

  // 開いている間は、新しいログが見えるよう下までスクロールする
  useEffect(() => {
    if (open && outputRef.current) {
      outputRef.current.scrollTop = outputRef.current.scrollHeight;
    }
  }, [logs, open]);

  const toggle = () => {
    setTab(open ? null : "log");
    setUnseen({ warn: 0, error: 0 });
  };

  const handleClear = async () => {
    try {
      await ClearAppLogs();
      setLogs([]);
      setUnseen({ warn: 0, error: 0 });
    } catch (e) {
      // 以前は console にしか出なかった（#154 MD7）
      showMessage("ログを消せませんでした", errorText(e));
    }
  };

  const last = logs[logs.length - 1];

  return (
    <div
      className={`app-log${tab ? " open" : ""}`}
      style={{ "--bottom-panel-height": `${height}px` } as CSSProperties}
    >
      {tab && (
        // 上の端をドラッグするか、フォーカスして ↑ / ↓ で高さを変える（#154 U18）
        <div
          className="app-log-resizer"
          role="separator"
          aria-orientation="horizontal"
          aria-label="下の欄の高さ"
          aria-valuenow={height}
          title="ドラッグして高さを変える（↑ / ↓ でも変えられる。Home で元の高さ）"
          tabIndex={0}
          onPointerDown={startResize}
          onKeyDown={(e) => {
            const next = panelHeightForKey(e.key, height, window.innerHeight);
            if (next === null) return;
            e.preventDefault();
            changeHeight(next);
          }}
        />
      )}
      <div className="app-log-header">
        <button
          className={`app-log-toggle${open ? " active" : ""}`}
          onClick={toggle}
          title={open ? "ログを閉じる" : "ログを開く"}
          // ボタンの名前は、見えている文字（「ログ 3 件」）のまま。開いているかは aria-expanded で伝える
          // （以前は名前を「ログを開く」にしていて、見えている文字と名前が違った。#158 の axe の検査。WCAG 2.5.3）
          aria-expanded={open}
        >
          {open ? <ChevronDown size={14} /> : <ChevronUp size={14} />}
          <span className="app-log-title">ログ</span>
          <span className="app-log-count">{logs.length} 件</span>
          {unseen.error > 0 && (
            <span className="app-log-badge error">エラー {unseen.error}</span>
          )}
          {unseen.warn > 0 && (
            <span className="app-log-badge warn">警告 {unseen.warn}</span>
          )}
        </button>
        {/* モニタリング（登録したレジスタ・変数・接続先の値）。どのページにいても、ここで見られる */}
        <button
          className={`app-log-tab${tab === "watch" ? " active" : ""}`}
          onClick={() => setTab(tab === "watch" ? null : "watch")}
          title={
            tab === "watch" ? "モニタリングを閉じる" : "モニタリングを開く"
          }
          aria-expanded={tab === "watch"}
        >
          モニタリング
        </button>
        {/* ログを開いていない間は、最後の 1 件を見出しに出す（押すと、ログを開く） */}
        {!open && last ? (
          <span className={`app-log-last ${last.level}`} onClick={toggle}>
            {formatClock(last.at)} [{last.source}] {last.message}
          </span>
        ) : (
          <span className="app-log-spacer" />
        )}
        {open && (
          <button
            className="app-log-clear"
            onClick={handleClear}
            title="ログをすべて消す"
            aria-label="ログをすべて消す"
          >
            <Eraser size={14} />
          </button>
        )}
        {status}
      </div>
      {tab === "watch" && <WatchPanel />}
      {open && (
        <div className="app-log-output" ref={outputRef}>
          {logs.length === 0 ? (
            <span className="console-empty">ログはありません</span>
          ) : (
            logs.map((log) => (
              <div key={log.id} className={`app-log-entry ${log.level}`}>
                <span className="app-log-time">{formatClock(log.at)}</span>
                <span className="app-log-level">
                  {LEVEL_LABELS[log.level] ?? log.level}
                </span>
                <LogSource log={log} onNavigate={onNavigate} />
                <span className="app-log-message">{log.message}</span>
              </div>
            ))
          )}
        </div>
      )}
    </div>
  );
}
