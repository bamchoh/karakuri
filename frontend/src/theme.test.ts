import { describe, expect, it } from "vitest";
import css from "./App.css?raw";

// 画面の文字の色は App.css の先頭の変数で決め、どの面の上でも読める濃さにする（#154 U21）

const root = css.slice(css.indexOf(":root"), css.indexOf("}") + 1);
const rest = css.slice(css.indexOf("}") + 1);

function variables(prefix: RegExp): Record<string, string> {
  const out: Record<string, string> = {};
  for (const m of root.matchAll(/(--[\w-]+):\s*(#[0-9a-fA-F]{3,6})\b/g)) {
    if (prefix.test(m[1])) out[m[1]] = m[2];
  }
  return out;
}

function luminance(hex: string): number {
  let h = hex.slice(1);
  if (h.length === 3) h = [...h].map((c) => c + c).join("");
  const [r, g, b] = [0, 2, 4].map((i) => {
    const c = parseInt(h.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

describe("App.css の色", () => {
  it("文字の色を 16 進で直接書かない（変数を使う）", () => {
    expect(
      [...rest.matchAll(/(?<![-\w])color:\s*(#[0-9a-fA-F]{3,6})/g)].map(
        (m) => m[0],
      ),
    ).toEqual([]);
  });

  it("文字の色の変数は、どの面の上でもコントラストが 4.5:1 以上", () => {
    const texts = variables(
      /^--(text-|danger-text|warning-text|success-text|accent$)/,
    );
    const backgrounds = variables(/^--bg-/);
    expect(Object.keys(texts).length).toBeGreaterThan(4);
    expect(Object.keys(backgrounds).length).toBeGreaterThan(4);
    const low: string[] = [];
    for (const [t, tc] of Object.entries(texts)) {
      for (const [b, bc] of Object.entries(backgrounds)) {
        const r = contrast(tc, bc);
        if (r < 4.5) low.push(`${t} on ${b}: ${r.toFixed(2)}`);
      }
    }
    expect(low).toEqual([]);
  });

  // 定義していない変数を使うと、その指定は効かず、色が親から引き継がれる（エラーの札が --destructive を使っていて、赤くなかった。#158）
  it("使っている色の変数は、どれも :root で定義してある", () => {
    const defined = new Set(
      [...root.matchAll(/(--[\w-]+):/g)].map((m) => m[1]),
    );
    const used = new Set(
      [...rest.matchAll(/var\((--[\w-]+)\)/g)].map((m) => m[1]),
    );
    expect([...used].filter((v) => !defined.has(v))).toEqual([]);
  });
});
