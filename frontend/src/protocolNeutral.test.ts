import { describe, expect, it } from "vitest";

// 画面はプロトコルの名前・固有の値を持たない（スキーマと能力フラグで動く。#154 MD15）。
// 説明の文（ツールチップなど）に書くと、プロトコルを足し・変えたときに直し漏れる。コメントは数えない

const sources = import.meta.glob(
  ["./**/*.tsx", "./**/*.ts", "!./**/*.test.ts"],
  {
    query: "?raw",
    import: "default",
    eager: true,
  },
) as Record<string, string>;

const PROTOCOL_NAMES =
  /OPC UA|Modbus|FINS|SLMP|MC プロトコル|Host Link|PublishingInterval/;

function withoutComments(src: string): string {
  return src
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/(^|[^:"'`])\/\/.*$/gm, "$1");
}

describe("画面のコード", () => {
  it("読めるファイルがある", () => {
    expect(Object.keys(sources).length).toBeGreaterThan(20);
  });

  it("プロトコルの名前を書かない（コメントを除く）", () => {
    const found = Object.entries(sources).flatMap(([file, src]) =>
      withoutComments(src)
        .split("\n")
        .filter((line) => PROTOCOL_NAMES.test(line))
        .map((line) => `${file}: ${line.trim()}`),
    );
    expect(found).toEqual([]);
  });
});
