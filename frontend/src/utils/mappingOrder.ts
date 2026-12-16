// マッピングの並び（ワードの並び・文字のバイトの並び）。#154 PCP1・PCP2

import { ENDIANNESS_OPTIONS } from "../constants/register";

// 並びの値（Go の variable.Big / Little と同じ）
export type Order = "big" | "little";

export interface MappingOrder {
  // 2 ワード以上の数値（DINT・REAL など）のワードの並び
  endianness: Order;
  // STRING の 1 ワードの中の文字の並び（little なら、先の文字が下位バイト）
  byteOrder: Order;
}

// 値を "big" / "little" にする（空・知らない値は big。項目を足す前のマッピングは、上位が先）
export const toOrder = (v: string | undefined | null): Order =>
  v === "little" ? "little" : "big";

interface Target {
  protocolType: string;
  defaultEndianness?: string;
  defaultByteOrder?: string;
}

// マッピング先（サーバーのプロトコルタイプか "client:<ID>"）の、新しく足すマッピングの並びの既定。
// 既定はプロトコルが決める（オムロン・三菱は下位ワードが先、三菱は文字も下位バイトが先）
export const defaultOrderOf = (
  targets: Target[],
  protocolType: string,
): MappingOrder => {
  const t = targets.find((x) => x.protocolType === protocolType);
  return {
    endianness: toOrder(t?.defaultEndianness),
    byteOrder: toOrder(t?.defaultByteOrder),
  };
};

interface StructType {
  name: string;
  fields: { dataType: string }[];
}

// 型が STRING を含むか（STRING そのもの・STRING の配列・STRING のフィールドを持つ構造体。入れ子も見る）。
// 文字の並びの欄は、STRING を含む型のときだけ意味がある
export const usesString = (
  dataType: string,
  structTypes: StructType[],
  seen: Set<string> = new Set(),
): boolean => {
  const t = dataType.trim();
  // 配列は要素の型を見る（ARRAY[0..9] OF X、旧形式 ARRAY[X;10]）
  const newArray = t.match(/^ARRAY\s*\[[^\]]*\]\s+OF\s+(.+)$/i);
  if (newArray) return usesString(newArray[1], structTypes, seen);
  const oldArray = t.match(/^ARRAY\[(.+);\s*\d+\]$/i);
  if (oldArray) return usesString(oldArray[1], structTypes, seen);
  if (/^STRING(\[\d+\])?$/i.test(t)) return true;
  const st = structTypes.find((s) => s.name === t);
  if (!st || seen.has(t)) return false;
  seen.add(t);
  return st.fields.some((f) => usesString(f.dataType, structTypes, seen));
};

// 並びの選択肢に出す名前
export const ENDIANNESS_LABELS: Record<Order, string> = Object.fromEntries(
  ENDIANNESS_OPTIONS.map((o) => [o.value, o.label]),
) as Record<Order, string>;
export const BYTE_ORDER_LABELS: Record<Order, string> = {
  big: "上位バイトが先",
  little: "下位バイトが先",
};
