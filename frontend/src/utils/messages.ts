// 画面に出す文の共通の書き方（#154 U14）

// 失敗の理由を、画面に出す文にする。Wails は Go の error を Error にして reject するので、
// String(e) では先頭に英語の「Error: 」が付く。理由の文だけを返す
export function errorText(e: unknown): string {
  if (e instanceof Error) return e.message;
  if (typeof e === "string") return e;
  return String(e);
}

// 時刻を「時:分:秒.ミリ秒」（24 時間）で書く。アプリ全体のログとスクリプトのコンソールで同じ書き方にする
export function formatClock(at: number | Date): string {
  const d = at instanceof Date ? at : new Date(at);
  const p = (n: number, width = 2) => String(n).padStart(width, "0");
  return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}.${p(d.getMilliseconds(), 3)}`;
}

// サーバーの状態（ホストの値 Running / Stopped / Error）の表示名
export function serverStatusLabel(status: string): string {
  if (status === "Running") return "起動中";
  if (status === "Stopped") return "停止中";
  if (status === "Error") return "エラー";
  return status;
}
