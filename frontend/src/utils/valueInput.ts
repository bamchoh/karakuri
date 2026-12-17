import {
  isArrayType,
  isStructType,
  parseArrayTypeFE,
} from "../components/variableTypes";

// 変数の値の入力（文字）を、型に合わせた値にする。読めない入力は、黙って 0 などにせずエラーにする
// （以前は "-5" が 5 に、"abc" が 0 に、"0x10" が 0 になって書かれた。#154 U1・U2）

export type ParsedValue =
  { ok: true; value: unknown } | { ok: false; error: string };

// 整数型のビット数（符号付きか符号なしのどちらかとして収まる値を受け付ける。ホストの ConvertValue と同じ）
const INT_BITS: Record<string, number> = {
  SINT: 8,
  USINT: 8,
  INT: 16,
  UINT: 16,
  DINT: 32,
  UDINT: 32,
  LINT: 64,
  ULINT: 64,
};

const INTEGER_TEXT = /^([+-]?)(0x[0-9a-f]+|0b[01]+|\d+)$/i;
const REAL_TEXT = /^[+-]?(\d+\.?\d*|\.\d+)(e[+-]?\d+)?$/i;

// parseScalarInput は、スカラー型の入力の文字を値にする。
//   - 整数: 10 進・16 進（0x）・2 進（0b）。符号も付けられる。小数・範囲外はエラー。LINT / ULINT は 10 進の文字列（桁を落とさないため）
//   - REAL / LREAL: 10 進の小数・指数
//   - BOOL: TRUE / FALSE / ON / OFF / 1 / 0（大文字小文字は問わない）
//   - STRING・時間と日付: そのまま（時間と日付の読み方はホストが確かめる）
export function parseScalarInput(input: string, dataType: string): ParsedValue {
  const t = input.trim();
  if (dataType === "STRING" || dataType.startsWith("STRING[")) {
    return { ok: true, value: input };
  }
  if (["TIME", "DATE", "TIME_OF_DAY", "DATE_AND_TIME"].includes(dataType)) {
    return { ok: true, value: t };
  }
  if (dataType === "BOOL") {
    const u = t.toUpperCase();
    if (u === "TRUE" || u === "ON" || u === "1")
      return { ok: true, value: true };
    if (u === "FALSE" || u === "OFF" || u === "0") {
      return { ok: true, value: false };
    }
    return { ok: false, error: `TRUE か FALSE を入れてください: "${input}"` };
  }
  if (dataType === "REAL" || dataType === "LREAL") {
    if (!REAL_TEXT.test(t)) {
      return { ok: false, error: `数として読めません: "${input}"` };
    }
    const n = Number(t);
    if (!Number.isFinite(n)) {
      return { ok: false, error: `大きすぎます: "${input}"` };
    }
    return { ok: true, value: n };
  }
  const bits = INT_BITS[dataType];
  if (bits !== undefined) {
    const m = INTEGER_TEXT.exec(t);
    if (!m) {
      return {
        ok: false,
        error: `整数として読めません（10 進・0x・0b）: "${input}"`,
      };
    }
    let n = BigInt(m[2]);
    if (m[1] === "-") n = -n;
    const min = -(1n << BigInt(bits - 1));
    const max = (1n << BigInt(bits)) - 1n;
    if (n < min || n > max) {
      return {
        ok: false,
        error: `${dataType} に収まりません（${min}〜${max}）: "${input}"`,
      };
    }
    if (bits === 64) return { ok: true, value: n.toString(10) };
    return { ok: true, value: Number(n) };
  }
  return {
    ok: false,
    error: `この型の値は、ここでは入れられません: ${dataType}`,
  };
}

interface StructTypeLike {
  name: string;
  fields: { name: string; dataType: string }[];
}

// finalizeValue は、値の編集の中身（入力中の文字が残っているもの）を、書き込む値にする。
// 構造体・配列は中までたどる。読めない入力があれば、その場所（".speed"・"[2]"）とともにエラーを返す
export function finalizeValue(
  value: unknown,
  dataType: string,
  structTypes: StructTypeLike[],
  path = "",
): ParsedValue {
  if (isArrayType(dataType)) {
    const arr = parseArrayTypeFE(dataType);
    if (!arr || !Array.isArray(value)) return { ok: true, value };
    const out: unknown[] = [];
    for (let i = 0; i < value.length; i++) {
      const r = finalizeValue(
        value[i],
        arr.elemType,
        structTypes,
        `${path}[${arr.lower + i}]`,
      );
      if (!r.ok) return r;
      out.push(r.value);
    }
    return { ok: true, value: out };
  }
  if (isStructType(dataType)) {
    const st = structTypes.find((s) => s.name === dataType);
    if (!st || typeof value !== "object" || value === null) {
      return { ok: true, value };
    }
    const src = value as Record<string, unknown>;
    const out: Record<string, unknown> = { ...src };
    for (const f of st.fields) {
      const r = finalizeValue(
        src[f.name],
        f.dataType,
        structTypes,
        `${path}.${f.name}`,
      );
      if (!r.ok) return r;
      out[f.name] = r.value;
    }
    return { ok: true, value: out };
  }
  // 入力中の文字なら読む。数値・真偽（読み込んだままの値）はそのまま
  if (typeof value === "string") {
    const r = parseScalarInput(value, dataType);
    if (!r.ok && path) return { ok: false, error: `${path}: ${r.error}` };
    return r;
  }
  return { ok: true, value };
}

const TIME_HINTS: Record<string, string> = {
  TIME: "例: T#1h30m、T#100ms、T#-5s",
  DATE: "例: D#2024-01-01（1970 年以降）",
  TIME_OF_DAY: "例: TOD#12:30:15、TOD#08:00:00.250",
  DATE_AND_TIME: "例: DT#2024-01-01-12:30:15",
};

// valueInputHint は、型に入れられる値（範囲・書き方）。書き込みの前に、入力欄の下に出す（#154 U20）。
// 範囲は parseScalarInput と同じ（整数は、符号付きか符号なしのどちらかとして収まる値）。出すものがなければ null
export function valueInputHint(dataType: string): string | null {
  const bits = INT_BITS[dataType];
  if (bits !== undefined) {
    const min = -(1n << BigInt(bits - 1));
    const max = (1n << BigInt(bits)) - 1n;
    return `範囲: ${min}〜${max}（10 進・0x・0b）`;
  }
  if (dataType === "REAL" || dataType === "LREAL") {
    return "小数（例: 3.14、-0.5、1e-3）";
  }
  if (dataType === "BOOL") return "TRUE / FALSE（ON / OFF・1 / 0 も）";
  const s = /^STRING\[(\d+)\]$/.exec(dataType);
  if (s) return `${s[1]} バイトまで（日本語は 1 文字 3 バイト）`;
  if (dataType === "STRING") return "80 バイトまで（日本語は 1 文字 3 バイト）";
  return TIME_HINTS[dataType] ?? null;
}
