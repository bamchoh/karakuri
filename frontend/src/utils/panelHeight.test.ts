import { describe, expect, it } from "vitest";
import {
  clampPanelHeight,
  DEFAULT_PANEL_HEIGHT,
  MIN_PANEL_HEIGHT,
  PAGE_RESERVE,
  panelHeightForKey,
} from "./panelHeight";

describe("clampPanelHeight（下の帯の高さ。#154 U18）", () => {
  it("窓に収まる範囲にする", () => {
    expect(clampPanelHeight(300, 700)).toBe(300);
    expect(clampPanelHeight(10, 700)).toBe(MIN_PANEL_HEIGHT);
    expect(clampPanelHeight(5000, 700)).toBe(700 - PAGE_RESERVE);
  });
  it("窓がとても低くても、最小の高さは残す", () => {
    expect(clampPanelHeight(300, 200)).toBe(MIN_PANEL_HEIGHT);
  });
  it("読めない値は既定", () => {
    expect(clampPanelHeight(NaN, 900)).toBe(DEFAULT_PANEL_HEIGHT);
  });
});

describe("panelHeightForKey", () => {
  it("↑ で高く、↓ で低く、Home で既定", () => {
    expect(panelHeightForKey("ArrowUp", 200, 900)).toBe(220);
    expect(panelHeightForKey("ArrowDown", 200, 900)).toBe(180);
    expect(panelHeightForKey("Home", 400, 900)).toBe(DEFAULT_PANEL_HEIGHT);
    expect(panelHeightForKey("ArrowDown", MIN_PANEL_HEIGHT, 900)).toBe(
      MIN_PANEL_HEIGHT,
    );
    expect(panelHeightForKey("a", 200, 900)).toBeNull();
  });
});
