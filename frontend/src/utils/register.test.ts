import { describe, expect, it } from "vitest";
import {
  combineWords,
  formatBigInt,
  formatSingleWord,
  getWordCount,
  parseBigIntInput,
  parseInputValue,
  splitToWords,
  parseRegisterInput,
  registerInputHint,
} from "./register";

describe("getWordCount", () => {
  it("ビット幅ごとのワード数", () => {
    expect(getWordCount(16)).toBe(1);
    expect(getWordCount(32)).toBe(2);
    expect(getWordCount(64)).toBe(4);
  });
});

describe("combineWords / splitToWords", () => {
  it("ビッグエンディアンは、先頭のワードが上位", () => {
    expect(combineWords([0x1234, 0x5678], "big")).toBe(0x12345678n);
    expect(splitToWords(0x12345678n, 2, "big")).toEqual([0x1234, 0x5678]);
  });

  it("リトルエンディアンは、先頭のワードが下位", () => {
    expect(combineWords([0x1234, 0x5678], "little")).toBe(0x56781234n);
    expect(splitToWords(0x12345678n, 2, "little")).toEqual([0x5678, 0x1234]);
  });

  it("64 ビット（4 ワード）でも桁が落ちない", () => {
    const words = [0xffff, 0xfffe, 0x0001, 0x8000];
    expect(combineWords(words, "big")).toBe(0xfffffffe00018000n);
    expect(splitToWords(0xfffffffe00018000n, 4, "big")).toEqual(words);
    expect(splitToWords(0xfffffffe00018000n, 4, "little")).toEqual(
      [...words].reverse(),
    );
  });

  it("ワードがなければ 0。足りない上位のワードは 0 で埋める", () => {
    expect(combineWords([], "big")).toBe(0n);
    expect(splitToWords(0x12n, 2, "big")).toEqual([0, 0x12]);
    expect(splitToWords(0x12n, 2, "little")).toEqual([0x12, 0]);
  });

  it("分けて結ぶと、もとに戻る", () => {
    for (const endian of ["big", "little"] as const) {
      for (const value of [0n, 1n, 0xffffn, 0x10000n, 0xdeadbeefn]) {
        expect(combineWords(splitToWords(value, 2, endian), endian)).toBe(
          value,
        );
      }
    }
  });
});

describe("値の書式", () => {
  it("formatSingleWord", () => {
    expect(formatSingleWord(26, "decimal")).toBe("26");
    expect(formatSingleWord(26, "hex")).toBe("0x001A");
    expect(formatSingleWord(8, "octal")).toBe("0o000010");
    expect(formatSingleWord(5, "binary")).toBe("0000000000000101");
    expect(formatSingleWord(0xffff, "hex")).toBe("0xFFFF");
  });

  it("formatBigInt は、ビット幅に合わせて桁をそろえる", () => {
    expect(formatBigInt(255n, "decimal", 32)).toBe("255");
    expect(formatBigInt(255n, "hex", 32)).toBe("0x000000FF");
    expect(formatBigInt(0x12345678n, "hex", 32)).toBe("0x12345678");
    expect(formatBigInt(255n, "hex", 64)).toBe("0x00000000000000FF");
    expect(formatBigInt(8n, "octal", 32)).toBe("0o10");
    expect(formatBigInt(5n, "binary", 32)).toBe("101".padStart(32, "0"));
  });
});

describe("入力の読み取り", () => {
  it("parseInputValue（16 ビット）", () => {
    expect(parseInputValue("42", "decimal")).toBe(42);
    expect(parseInputValue(" 42 ", "decimal")).toBe(42);
    // 接頭辞は、あってもなくてもよい
    expect(parseInputValue("0x1A", "hex")).toBe(26);
    expect(parseInputValue("1a", "hex")).toBe(26);
    expect(parseInputValue("0o17", "octal")).toBe(15);
    expect(parseInputValue("17", "octal")).toBe(15);
    expect(parseInputValue("0b101", "binary")).toBe(5);
    expect(parseInputValue("101", "binary")).toBe(5);
    expect(parseInputValue("abc", "decimal")).toBeNaN();
    expect(parseInputValue("", "hex")).toBeNaN();
  });

  it("parseBigIntInput（32 / 64 ビット）", () => {
    expect(parseBigIntInput("42", "decimal")).toBe(42n);
    expect(parseBigIntInput("0x1A", "hex")).toBe(26n);
    expect(parseBigIntInput("1A", "hex")).toBe(26n);
    expect(parseBigIntInput("0o17", "octal")).toBe(15n);
    expect(parseBigIntInput("0b101", "binary")).toBe(5n);
    expect(parseBigIntInput("18446744073709551615", "decimal")).toBe(
      0xffffffffffffffffn,
    );
    // 読めない入力は例外（呼び出し側が受け取って、入力の誤りとして表示する）
    expect(() => parseBigIntInput("abc", "decimal")).toThrow();
    expect(() => parseBigIntInput("0xZZ", "hex")).toThrow();
  });

  it("書式にしたものを読むと、もとに戻る", () => {
    for (const format of ["decimal", "hex", "octal", "binary"] as const) {
      for (const value of [0, 1, 26, 0x8000, 0xffff]) {
        expect(parseInputValue(formatSingleWord(value, format), format)).toBe(
          value,
        );
      }
    }
  });
});

describe("parseRegisterInput（書き込みダイアログの入力。#154 MD7）", () => {
  const ok = (v: bigint) => ({ ok: true, value: v });

  it("数を、入力形式に合わせて読む", () => {
    expect(parseRegisterInput("1234", "decimal", 16)).toEqual(ok(1234n));
    expect(parseRegisterInput(" -1 ", "decimal", 16)).toEqual(ok(-1n));
    expect(parseRegisterInput("0xFFFF", "hex", 16)).toEqual(ok(65535n));
    expect(parseRegisterInput("ff", "hex", 16)).toEqual(ok(255n));
    expect(parseRegisterInput("0o17", "octal", 16)).toEqual(ok(15n));
    expect(parseRegisterInput("101", "binary", 16)).toEqual(ok(5n));
    expect(parseRegisterInput("18446744073709551615", "decimal", 64)).toEqual(
      ok(18446744073709551615n),
    );
  });

  it("読めない入力・空欄は、0 や途中までの数にせずエラー", () => {
    for (const [input, format] of [
      ["12abc", "decimal"],
      ["", "decimal"],
      ["1.5", "decimal"],
      ["0xG1", "hex"],
      ["8", "octal"],
      ["102", "binary"],
    ] as const) {
      expect(parseRegisterInput(input, format, 16).ok).toBe(false);
    }
  });

  it("幅に収まらない値はエラー（符号付きか符号なしのどちらかで収まればよい）", () => {
    expect(parseRegisterInput("65535", "decimal", 16).ok).toBe(true);
    expect(parseRegisterInput("-32768", "decimal", 16).ok).toBe(true);
    expect(parseRegisterInput("65536", "decimal", 16)).toEqual({
      ok: false,
      error: "16bit に収まりません（-32768〜65535）",
    });
    expect(parseRegisterInput("-32769", "decimal", 16).ok).toBe(false);
    expect(parseRegisterInput("0x100000000", "hex", 32).ok).toBe(false);
  });

  it("ビットは 0・1・ON・OFF・TRUE・FALSE だけ", () => {
    expect(parseRegisterInput("ON", "decimal", 1)).toEqual(ok(1n));
    expect(parseRegisterInput("false", "decimal", 1)).toEqual(ok(0n));
    expect(parseRegisterInput("x", "decimal", 1).ok).toBe(false);
    expect(parseRegisterInput("2", "decimal", 1).ok).toBe(false);
  });
});

describe("registerInputHint（書き込みの前に範囲を出す。#154 U20）", () => {
  it("10 進は符号付きと符号なしを合わせた範囲", () => {
    expect(registerInputHint("decimal", 16)).toBe("範囲: -32768〜65535");
    expect(registerInputHint("decimal", 32)).toBe(
      "範囲: -2147483648〜4294967295",
    );
  });
  it("ほかの形式は、その形式で符号なしの範囲", () => {
    expect(registerInputHint("hex", 16)).toBe("範囲: 0x0〜0xFFFF");
    expect(registerInputHint("binary", 16)).toBe(
      "範囲: 0b0〜0b1111111111111111",
    );
    expect(registerInputHint("octal", 16)).toBe("範囲: 0o0〜0o177777");
  });
  it("ビットは入れられる文字", () => {
    expect(registerInputHint("decimal", 1)).toBe("0・1・ON・OFF");
  });
  it("範囲の端は parseRegisterInput が受け付ける", () => {
    expect(parseRegisterInput("-32768", "decimal", 16).ok).toBe(true);
    expect(parseRegisterInput("65535", "decimal", 16).ok).toBe(true);
    expect(parseRegisterInput("0xFFFF", "hex", 16).ok).toBe(true);
    expect(parseRegisterInput("65536", "decimal", 16).ok).toBe(false);
  });
});
