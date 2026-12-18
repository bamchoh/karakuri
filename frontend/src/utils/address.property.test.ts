// プロパティベーステスト（#155）: アドレスの表示と入力の変換・範囲の検査・マッピングの重なりを、ランダムな入力で確かめる。
// 失敗したら、fast-check が小さくした例と seed を出す。
// fast-check 5 の fc.assert は Promise を返す。await しないと、失敗してもテストが通る
import { describe, expect, it } from "vitest";
import * as fc from "fast-check";
import {
  BITS_PER_WORD,
  addressRangeError,
  formatAddress,
  mappingRange,
  mappingSpan,
  parseAddress,
  spansOverlap,
  type AddressArea,
  type RangeArea,
} from "./address";

// エリアの表示の種類（バックエンドが返す属性の組み合わせ）
const areaKinds: AddressArea[] = [
  {},
  { oneOrigin: true },
  { bitsOf: "CIO" },
  { hexAddress: true },
];
const areaArb = fc.constantFrom(...areaKinds);
// SLMP の 16,777,216 点の、ビットの番号まで
const addressArb = fc.oneof(
  fc.integer({ min: 0, max: 40 }),
  fc.integer({ min: 0, max: (1 << 24) * BITS_PER_WORD - 1 }),
);

describe("アドレスの表示と入力", () => {
  it("どのエリア・どのアドレスでも、表示した文字を読むと元のアドレス", async () => {
    await fc.assert(
      fc.property(areaArb, addressArb, (area, address) => {
        expect(parseAddress(area, formatAddress(area, address))).toBe(address);
      }),
    );
  });

  it("読めた文字は、表示し直して読んでも同じアドレス（表示は 1 通りに決まる）", async () => {
    const textArb = fc.stringMatching(
      /^[ ]?(0[xX])?[0-9a-fA-F]{0,8}(\.[0-9]{0,3})?[ ]?$/,
    );
    await fc.assert(
      fc.property(areaArb, textArb, (area, text) => {
        const address = parseAddress(area, text);
        if (address === null) return;
        expect(Number.isInteger(address) && address >= 0).toBe(true);
        expect(parseAddress(area, formatAddress(area, address))).toBe(address);
      }),
    );
  });

  it("別の書き方（16 進の小文字・0x、ビットの 1 桁・省略、前後の空白）も同じアドレスに読む", async () => {
    await fc.assert(
      fc.property(
        fc.integer({ min: 0, max: (1 << 24) - 1 }),
        fc.integer({ min: 0, max: 15 }),
        fc.constantFrom("", " ", "  "),
        (n, bit, pad) => {
          const hex = { hexAddress: true };
          expect(parseAddress(hex, `${pad}0x${n.toString(16)}${pad}`)).toBe(n);
          expect(parseAddress(hex, n.toString(16).toLowerCase())).toBe(n);
          const wordBit = { bitsOf: "CIO" };
          expect(parseAddress(wordBit, `${pad}${n}.${bit}${pad}`)).toBe(
            n * BITS_PER_WORD + bit,
          );
          expect(parseAddress(wordBit, String(n))).toBe(n * BITS_PER_WORD);
        },
      ),
    );
  });
});

// マッピングを置くエリア（ワードのエリア・ワードのエリアをビットで見るエリア・別のビットのエリア）
interface PlacedArea {
  id: string;
  area: RangeArea;
}
const placedAreas: PlacedArea[] = [
  { id: "W", area: { size: 64 } },
  { id: "W_BIT", area: { size: 64 * BITS_PER_WORD, isBit: true, bitsOf: "W" } },
  { id: "B", area: { size: 1024, isBit: true } },
];
const mappingArb = fc.record({
  placed: fc.constantFrom(...placedAreas),
  dataType: fc.constantFrom("BOOL", "INT", "DINT", "ARRAY[0..4] OF INT"),
  words: fc.integer({ min: 1, max: 6 }),
  // 重なり・隣り合いが多く出るように、小さいアドレスに寄せる（範囲の外も出す）
  address: fc.oneof(
    fc.integer({ min: 0, max: 12 }),
    fc.integer({ min: 0, max: 1100 }),
  ),
});
type Mapping = typeof mappingArb extends fc.Arbitrary<infer T> ? T : never;

const spanOf = (m: Mapping) =>
  mappingSpan(m.placed.area, m.placed.id, m.dataType, m.words, m.address);

// 占めるメモリのビットを、1 つずつ数え上げる（モデル）。W と W_BIT は同じメモリ
function occupiedBits(m: Mapping): Set<string> {
  const memory = m.placed.area.bitsOf || m.placed.id;
  const bits = new Set<string>();
  const add = (from: number, count: number) => {
    for (let i = 0; i < count; i++) bits.add(`${memory}:${from + i}`);
  };
  if (m.dataType === "BOOL") add(m.address, 1);
  else if (m.placed.area.isBit) add(m.address, m.words * BITS_PER_WORD);
  else add(m.address * BITS_PER_WORD, m.words * BITS_PER_WORD);
  return bits;
}

describe("マッピングの範囲と重なり", () => {
  it("2 つのマッピングが重なると判定する ⇔ 同じメモリのビットを 1 つでも共有する", async () => {
    await fc.assert(
      fc.property(mappingArb, mappingArb, (a, b) => {
        const shared = [...occupiedBits(a)].some((bit) =>
          occupiedBits(b).has(bit),
        );
        expect(spansOverlap(spanOf(a), spanOf(b))).toBe(shared);
        expect(spansOverlap(spanOf(b), spanOf(a))).toBe(shared);
      }),
      { numRuns: 500 }, // 境目（隣り合う 2 つ）を確実に通るように
    );
  });

  it("範囲の検査を通ったマッピングは、メモリの外にはみ出さない", async () => {
    await fc.assert(
      fc.property(mappingArb, (m) => {
        const r = mappingRange(m.placed.area, m.dataType, m.words);
        if (addressRangeError(r.area, m.address, r.count) !== null) return;
        const memoryBits = m.placed.area.isBit
          ? m.placed.area.size
          : m.placed.area.size * BITS_PER_WORD;
        const span = spanOf(m);
        expect(span.start >= 0 && span.end <= memoryBits).toBe(true);
      }),
    );
  });

  it("範囲の検査は、0 ≦ アドレス かつ アドレス + 個数 ≦ 大きさ のときだけ通す", async () => {
    await fc.assert(
      fc.property(
        fc.integer({ min: 1, max: 100 }),
        fc.integer({ min: -5, max: 110 }),
        fc.integer({ min: 1, max: 20 }),
        areaArb,
        (size, address, count, kind) => {
          const fits = address >= 0 && address + count <= size;
          expect(
            addressRangeError({ ...kind, size }, address, count) === null,
          ).toBe(fits);
        },
      ),
    );
  });
});
