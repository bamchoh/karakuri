// 下の帯（ログ・モニタリング）の中身の高さ。上の端をドラッグするか、↑ / ↓ で変える（#154 U18。以前は 200px で変えられなかった）

export const DEFAULT_PANEL_HEIGHT = 200;
export const MIN_PANEL_HEIGHT = 80;
// 上のページに残す高さ（ページの見出しとタブが隠れないように）
export const PAGE_RESERVE = 240;
// ↑ / ↓ 1 回で変える高さ
export const PANEL_HEIGHT_STEP = 20;

// clampPanelHeight は、高さを、窓の高さに収まる範囲にする
export function clampPanelHeight(height: number, windowHeight: number): number {
  const max = Math.max(MIN_PANEL_HEIGHT, windowHeight - PAGE_RESERVE);
  if (!Number.isFinite(height)) return Math.min(DEFAULT_PANEL_HEIGHT, max);
  return Math.round(Math.min(Math.max(height, MIN_PANEL_HEIGHT), max));
}

// panelHeightForKey は、キー（↑ で高く、↓ で低く、Home で既定）を押したあとの高さ。ほかのキーなら null
export function panelHeightForKey(
  key: string,
  height: number,
  windowHeight: number,
): number | null {
  switch (key) {
    case "ArrowUp":
      return clampPanelHeight(height + PANEL_HEIGHT_STEP, windowHeight);
    case "ArrowDown":
      return clampPanelHeight(height - PANEL_HEIGHT_STEP, windowHeight);
    case "Home":
      return clampPanelHeight(DEFAULT_PANEL_HEIGHT, windowHeight);
    default:
      return null;
  }
}
