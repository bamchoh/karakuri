import { describe, expect, it } from "vitest";
import { finalizeValue, parseScalarInput, valueInputHint } from "./valueInput";

describe("parseScalarInput", () => {
  it("整数: 符号・16 進・2 進を読む", () => {
    expect(parseScalarInput("-5", "INT")).toEqual({ ok: true, value: -5 });
    expect(parseScalarInput("0x10", "INT")).toEqual({ ok: true, value: 16 });
    expect(parseScalarInput("0b101", "UINT")).toEqual({ ok: true, value: 5 });
    expect(parseScalarInput(" 65535 ", "INT")).toEqual({
      ok: true,
      value: 65535,
    });
  });
  it("整数: 読めない・小数・範囲外はエラー（黙って 0 や切り捨てにしない）", () => {
    for (const s of ["abc", "", "-", "1.7", "12abc", "0x", "1e3"]) {
      expect(parseScalarInput(s, "INT").ok).toBe(false);
    }
    expect(parseScalarInput("65536", "INT").ok).toBe(false);
    expect(parseScalarInput("-32769", "INT").ok).toBe(false);
    expect(parseScalarInput("256", "SINT").ok).toBe(false);
  });
  it("LINT / ULINT は、桁を落とさずに 10 進の文字列にする", () => {
    expect(parseScalarInput("9007199254740993", "LINT")).toEqual({
      ok: true,
      value: "9007199254740993",
    });
    expect(parseScalarInput("0xFFFFFFFFFFFFFFFF", "ULINT")).toEqual({
      ok: true,
      value: "18446744073709551615",
    });
    expect(parseScalarInput("0x10000000000000000", "ULINT").ok).toBe(false);
  });
  it("REAL", () => {
    expect(parseScalarInput("-1.5", "REAL")).toEqual({ ok: true, value: -1.5 });
    expect(parseScalarInput("1e-3", "LREAL")).toEqual({
      ok: true,
      value: 0.001,
    });
    for (const s of ["abc", "", "1.2.3", "0x10", "1,5"]) {
      expect(parseScalarInput(s, "REAL").ok).toBe(false);
    }
  });
  it("BOOL", () => {
    expect(parseScalarInput("true", "BOOL")).toEqual({ ok: true, value: true });
    expect(parseScalarInput("OFF", "BOOL")).toEqual({ ok: true, value: false });
    expect(parseScalarInput("yes", "BOOL").ok).toBe(false);
  });
  it("文字列と時間はそのまま", () => {
    expect(parseScalarInput(" a ", "STRING[10]")).toEqual({
      ok: true,
      value: " a ",
    });
    expect(parseScalarInput(" T#1s ", "TIME")).toEqual({
      ok: true,
      value: "T#1s",
    });
  });
});

describe("finalizeValue", () => {
  const structs = [
    {
      name: "Motor",
      fields: [
        { name: "speed", dataType: "INT" },
        { name: "on", dataType: "BOOL" },
      ],
    },
  ];
  it("構造体の配列の中の入力中の文字を読む", () => {
    const value = [
      { speed: "-5", on: true },
      { speed: 3, on: false },
    ];
    expect(finalizeValue(value, "ARRAY[1..2] OF Motor", structs)).toEqual({
      ok: true,
      value: [
        { speed: -5, on: true },
        { speed: 3, on: false },
      ],
    });
  });
  it("読めない入力は、その場所をエラーに付ける（添字は宣言どおり）", () => {
    const r = finalizeValue(
      [
        { speed: 1, on: true },
        { speed: "abc", on: true },
      ],
      "ARRAY[1..2] OF Motor",
      structs,
    );
    expect(r.ok).toBe(false);
    if (!r.ok) expect(r.error).toContain("[2].speed");
  });
  it("多次元配列", () => {
    expect(
      finalizeValue(
        [
          ["1", "0x2"],
          [3, "-4"],
        ],
        "ARRAY[0..1, 0..1] OF INT",
        [],
      ),
    ).toEqual({
      ok: true,
      value: [
        [1, 2],
        [3, -4],
      ],
    });
  });
});

describe("valueInputHint（書き込みの前に範囲を出す。#154 U20）", () => {
  it("整数は、parseScalarInput が受け付ける範囲", () => {
    expect(valueInputHint("INT")).toBe("範囲: -32768〜65535（10 進・0x・0b）");
    expect(valueInputHint("USINT")).toBe("範囲: -128〜255（10 進・0x・0b）");
    expect(valueInputHint("ULINT")).toContain("〜18446744073709551615");
    for (const [t, lo, hi] of [
      ["INT", "-32768", "65535"],
      ["DINT", "-2147483648", "4294967295"],
    ]) {
      expect(parseScalarInput(lo, t).ok).toBe(true);
      expect(parseScalarInput(hi, t).ok).toBe(true);
      expect(parseScalarInput(String(BigInt(hi) + 1n), t).ok).toBe(false);
    }
  });
  it("文字列は長さ、時間と日付は書き方", () => {
    expect(valueInputHint("STRING[8]")).toContain("8 バイトまで");
    expect(valueInputHint("TIME")).toContain("T#1h30m");
    expect(valueInputHint("REAL")).toContain("小数");
  });
  it("構造体・配列はない", () => {
    expect(valueInputHint("Motor")).toBeNull();
    expect(valueInputHint("ARRAY[0..1] OF INT")).toBeNull();
  });
});
