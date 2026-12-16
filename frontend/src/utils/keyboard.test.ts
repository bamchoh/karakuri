import { describe, expect, it, vi } from "vitest";
import { activateOnKey } from "./keyboard";

function keyEvent(key: string, onRow = true) {
  const row = {};
  return {
    key,
    currentTarget: row,
    target: onRow ? row : {},
    preventDefault: vi.fn(),
  };
}

describe("activateOnKey", () => {
  it("Enter と Space で選ぶ", () => {
    for (const key of ["Enter", " "]) {
      const select = vi.fn();
      const e = keyEvent(key);
      activateOnKey(select)(e);
      expect(select).toHaveBeenCalledTimes(1);
      expect(e.preventDefault).toHaveBeenCalled();
    }
  });

  it("ほかのキーでは選ばない", () => {
    const select = vi.fn();
    const e = keyEvent("a");
    activateOnKey(select)(e);
    expect(select).not.toHaveBeenCalled();
    expect(e.preventDefault).not.toHaveBeenCalled();
  });

  it("行の中のボタンで押した Enter は、行の選択にしない", () => {
    const select = vi.fn();
    activateOnKey(select)(keyEvent("Enter", false));
    expect(select).not.toHaveBeenCalled();
  });
});
