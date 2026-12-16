import { describe, expect, it } from "vitest";
import { defaultOrderOf, toOrder, usesString } from "./mappingOrder";

describe("toOrder", () => {
  it("空・知らない値は big", () => {
    expect(toOrder(undefined)).toBe("big");
    expect(toOrder("")).toBe("big");
    expect(toOrder("big")).toBe("big");
    expect(toOrder("little")).toBe("little");
    expect(toOrder("middle")).toBe("big");
  });
});

describe("defaultOrderOf", () => {
  const targets = [
    {
      protocolType: "slmp",
      defaultEndianness: "little",
      defaultByteOrder: "little",
    },
    {
      protocolType: "fins",
      defaultEndianness: "little",
      defaultByteOrder: "big",
    },
    { protocolType: "modbus-tcp", defaultEndianness: "", defaultByteOrder: "" },
  ];
  it("マッピング先の既定を返す", () => {
    expect(defaultOrderOf(targets, "slmp")).toEqual({
      endianness: "little",
      byteOrder: "little",
    });
    expect(defaultOrderOf(targets, "fins")).toEqual({
      endianness: "little",
      byteOrder: "big",
    });
  });
  it("既定がない・知らない先は big", () => {
    expect(defaultOrderOf(targets, "modbus-tcp")).toEqual({
      endianness: "big",
      byteOrder: "big",
    });
    expect(defaultOrderOf(targets, "client:x")).toEqual({
      endianness: "big",
      byteOrder: "big",
    });
  });
});

describe("usesString", () => {
  const structs = [
    { name: "Inner", fields: [{ dataType: "INT" }, { dataType: "STRING[8]" }] },
    { name: "Outer", fields: [{ dataType: "ARRAY[0..1] OF Inner" }] },
    { name: "Plain", fields: [{ dataType: "DINT" }] },
    { name: "Loop", fields: [{ dataType: "Loop" }] },
  ];
  it("STRING・その配列・それを持つ構造体（入れ子も）", () => {
    expect(usesString("STRING", structs)).toBe(true);
    expect(usesString("STRING[20]", structs)).toBe(true);
    expect(usesString("ARRAY[0..3] OF STRING[4]", structs)).toBe(true);
    expect(usesString("ARRAY[0..1, 0..2] OF STRING[4]", structs)).toBe(true);
    expect(usesString("ARRAY[STRING[4];3]", structs)).toBe(true);
    expect(usesString("Inner", structs)).toBe(true);
    expect(usesString("Outer", structs)).toBe(true);
  });
  it("STRING を含まない型", () => {
    expect(usesString("DINT", structs)).toBe(false);
    expect(usesString("ARRAY[0..3] OF REAL", structs)).toBe(false);
    expect(usesString("Plain", structs)).toBe(false);
    expect(usesString("Unknown", structs)).toBe(false);
    expect(usesString("Loop", structs)).toBe(false); // 循環しても止まる
  });
});
