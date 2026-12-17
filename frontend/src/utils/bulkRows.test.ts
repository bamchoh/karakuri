import { describe, expect, it } from "vitest";
import { changedBulkRows, type BulkRowFields } from "./bulkRows";

const row = (
  id: string,
  patch: Partial<BulkRowFields> = {},
): BulkRowFields => ({
  variableId: id,
  memoryArea: "DM",
  addressStr: "10",
  endianness: "big",
  byteOrder: "big",
  nodeEnabled: false,
  accessMode: "readwrite",
  ...patch,
});

describe("changedBulkRows", () => {
  it("変わっていない行は返さない", () => {
    const initial = [row("a"), row("b"), row("c")];
    expect(changedBulkRows([row("a"), row("b"), row("c")], initial)).toEqual(
      [],
    );
  });

  it("どの欄が変わっても返す", () => {
    const initial = [row("a")];
    for (const patch of [
      { memoryArea: "CIO" },
      { addressStr: "11" },
      { addressStr: "" },
      { endianness: "little" },
      { byteOrder: "little" },
      { nodeEnabled: true },
      { accessMode: "read" },
    ]) {
      expect(changedBulkRows([row("a", patch)], initial)).toHaveLength(1);
    }
  });

  it("アドレスの前後の空白だけの違いは、変わっていない", () => {
    expect(
      changedBulkRows([row("a", { addressStr: " 10 " })], [row("a")]),
    ).toEqual([]);
  });

  it("開いたときになかった行は返す", () => {
    expect(changedBulkRows([row("a"), row("b")], [row("a")])).toEqual([
      row("b"),
    ]);
  });
});
