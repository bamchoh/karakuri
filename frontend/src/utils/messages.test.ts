import { describe, expect, it } from "vitest";
import { errorText, formatClock, serverStatusLabel } from "./messages";

describe("errorText", () => {
  it("Error は、先頭に「Error: 」を付けずに理由の文だけにする", () => {
    expect(errorText(new Error("変数 X がありません"))).toBe(
      "変数 X がありません",
    );
    expect(String(new Error("x"))).toBe("Error: x"); // String() だと付く
  });
  it("文字列はそのまま、ほかは文字にする", () => {
    expect(errorText("失敗")).toBe("失敗");
    expect(errorText(42)).toBe("42");
  });
});

describe("formatClock", () => {
  it("24 時間・ミリ秒まで、桁をそろえて書く", () => {
    expect(formatClock(new Date(2026, 11, 17, 0, 5, 9, 7))).toBe(
      "00:05:09.007",
    );
    expect(formatClock(new Date(2026, 11, 17, 13, 27, 58, 757))).toBe(
      "13:27:58.757",
    );
  });
});

describe("serverStatusLabel", () => {
  it("ホストの状態の値を日本語にする", () => {
    expect(serverStatusLabel("Running")).toBe("起動中");
    expect(serverStatusLabel("Stopped")).toBe("停止中");
    expect(serverStatusLabel("Error")).toBe("エラー");
  });
});
