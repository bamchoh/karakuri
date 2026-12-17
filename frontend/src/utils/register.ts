import type { DisplayFormat, BitWidth, Endianness } from "../types/register";
import { BIT_WIDTHS } from "../constants/register";

// ビット幅に応じたワード数を取得
export const getWordCount = (bitWidth: BitWidth): number => {
  return BIT_WIDTHS.find((b) => b.value === bitWidth)?.wordCount ?? 1;
};

// 複数ワードを結合して数値に変換
export const combineWords = (
  words: number[],
  endianness: Endianness,
): bigint => {
  if (words.length === 0) return BigInt(0);
  const orderedWords = endianness === "little" ? words : [...words].reverse();
  let result = BigInt(0);
  for (let i = orderedWords.length - 1; i >= 0; i--) {
    result = (result << BigInt(16)) | BigInt(orderedWords[i] & 0xffff);
  }
  return result;
};

// bigintを指定形式でフォーマット
export const formatBigInt = (
  value: bigint,
  format: DisplayFormat,
  bitWidth: BitWidth,
): string => {
  const absValue = value < 0 ? -value : value;
  switch (format) {
    case "hex": {
      const hexDigits = bitWidth / 4;
      return (
        "0x" + absValue.toString(16).toUpperCase().padStart(hexDigits, "0")
      );
    }
    case "octal":
      return "0o" + absValue.toString(8);
    case "binary":
      return absValue.toString(2).padStart(bitWidth, "0");
    default:
      return value.toString();
  }
};

// 16bit値をフォーマット
export const formatSingleWord = (
  value: number,
  format: DisplayFormat,
): string => {
  switch (format) {
    case "hex":
      return "0x" + value.toString(16).toUpperCase().padStart(4, "0");
    case "octal":
      return "0o" + value.toString(8).padStart(6, "0");
    case "binary":
      return value.toString(2).padStart(16, "0");
    default:
      return value.toString();
  }
};

// bigintを複数ワードに分解
export const splitToWords = (
  value: bigint,
  wordCount: number,
  endianness: Endianness,
): number[] => {
  const words: number[] = [];
  let remaining = value < 0 ? -value : value;
  const mask = BigInt(0xffff);
  for (let i = 0; i < wordCount; i++) {
    words.push(Number(remaining & mask));
    remaining = remaining >> BigInt(16);
  }
  return endianness === "little" ? words : words.reverse();
};

// 文字列入力をbigintにパース
export const parseBigIntInput = (
  input: string,
  format: DisplayFormat,
): bigint => {
  const trimmed = input.trim();
  switch (format) {
    case "hex": {
      const hexStr = trimmed.replace(/^0x/i, "");
      return BigInt("0x" + hexStr);
    }
    case "octal": {
      const octStr = trimmed.replace(/^0o/i, "");
      return BigInt("0o" + octStr);
    }
    case "binary": {
      const binStr = trimmed.replace(/^0b/i, "");
      return BigInt("0b" + binStr);
    }
    default:
      return BigInt(trimmed);
  }
};

// 入力値をパース（16bit用）
export const parseInputValue = (
  input: string,
  format: DisplayFormat,
): number => {
  const trimmed = input.trim();
  switch (format) {
    case "hex": {
      const hexStr = trimmed.replace(/^0x/i, "");
      return parseInt(hexStr, 16);
    }
    case "octal": {
      const octStr = trimmed.replace(/^0o/i, "");
      return parseInt(octStr, 8);
    }
    case "binary": {
      const binStr = trimmed.replace(/^0b/i, "");
      return parseInt(binStr, 2);
    }
    default:
      return parseInt(trimmed, 10);
  }
};

// 書き込みダイアログの入力を読む。読めない入力は、黙って 0 や途中までの数にせずエラーにする（#154 MD7）
// （以前は parseInt で読み、"12abc" は 12、空欄は 0、範囲外はそのまま送って失敗し、失敗は画面に出なかった）
// - ビット: 0 / 1 / ON / OFF / TRUE / FALSE（大文字・小文字どちらも）
// - 数: 入力形式の数字だけ（先頭の 0x・0o・0b と、10 進の符号は可）。幅に「符号付きか符号なしのどちらかとして」収まること
export type RegisterInput =
  { ok: true; value: bigint } | { ok: false; error: string };

const DIGITS: Record<
  DisplayFormat,
  { re: RegExp; prefix: RegExp; radix: string; name: string }
> = {
  decimal: { re: /^[+-]?[0-9]+$/, prefix: /^$/, radix: "", name: "10 進" },
  hex: { re: /^[0-9a-f]+$/i, prefix: /^0x/i, radix: "0x", name: "16 進" },
  octal: { re: /^[0-7]+$/, prefix: /^0o/i, radix: "0o", name: "8 進" },
  binary: { re: /^[01]+$/, prefix: /^0b/i, radix: "0b", name: "2 進" },
};

export function parseRegisterInput(
  input: string,
  format: DisplayFormat,
  bitWidth: number, // 1（ビット）・16・32・64
): RegisterInput {
  const trimmed = input.trim();
  if (bitWidth === 1) {
    const v = trimmed.toLowerCase();
    if (["1", "on", "true"].includes(v)) return { ok: true, value: 1n };
    if (["0", "off", "false"].includes(v)) return { ok: true, value: 0n };
    return { ok: false, error: "0・1・ON・OFF のどれかを入れてください" };
  }
  if (trimmed === "") return { ok: false, error: "値を入れてください" };
  const d = DIGITS[format];
  const body = trimmed.replace(d.prefix, "");
  if (!d.re.test(body)) {
    return { ok: false, error: `${d.name}の数として読めません: ${trimmed}` };
  }
  const value = BigInt(d.radix + body);
  const bits = BigInt(bitWidth);
  const min = -(1n << (bits - 1n));
  const max = (1n << bits) - 1n;
  if (value < min || value > max) {
    return {
      ok: false,
      error: `${bitWidth}bit に収まりません（${min}〜${max}）`,
    };
  }
  return { ok: true, value };
}

// registerInputHint は、書き込みダイアログの入力欄の下に出す、入れられる値（#154 U20。以前は書いてみるまで範囲がわからなかった）。
// 10 進は、符号付きか符号なしのどちらかとして収まる範囲（parseRegisterInput と同じ）。ほかの形式は符号なしの範囲
export function registerInputHint(
  format: DisplayFormat,
  bitWidth: number,
): string {
  if (bitWidth === 1) return "0・1・ON・OFF";
  const bits = BigInt(bitWidth);
  const max = (1n << bits) - 1n;
  if (format === "decimal") {
    const min = -(1n << (bits - 1n));
    return `範囲: ${min}〜${max}`;
  }
  const radix = { hex: 16, octal: 8, binary: 2 }[format];
  const prefix = { hex: "0x", octal: "0o", binary: "0b" }[format];
  return `範囲: ${prefix}0〜${prefix}${max.toString(radix).toUpperCase()}`;
}
