import { describe, expect, it } from "vitest";
import { application } from "../../wailsjs/go/models";
import {
  buildDataTypeFromForm,
  defaultDataTypeForm,
  formatScalarValue,
  generateDefaultForType,
  getDefaultValue,
  getWordCount,
  isArrayType,
  isStructType,
  parseArrayTypeFE,
  parseDataTypeToForm,
} from "./variableTypes";

const dataTypes = [
  { id: "BOOL", wordCount: 1 },
  { id: "INT", wordCount: 1 },
  { id: "DINT", wordCount: 2 },
  { id: "LREAL", wordCount: 4 },
  { id: "TIME", wordCount: 2 },
].map((d) =>
  application.DataTypeInfoDTO.createFrom({ ...d, displayName: d.id }),
);

const structTypes = [
  application.StructTypeDTO.createFrom({
    name: "Motor",
    wordCount: 4,
    fields: [
      { name: "on", dataType: "BOOL", offset: 0 },
      { name: "speed", dataType: "DINT", offset: 1 },
      { name: "runTime", dataType: "TIME", offset: 3 },
    ],
  }),
  application.StructTypeDTO.createFrom({
    name: "Line",
    wordCount: 13,
    fields: [
      { name: "name", dataType: "STRING[4]", offset: 0 },
      { name: "motors", dataType: "ARRAY[1..2] OF Motor", offset: 2 },
      { name: "rate", dataType: "LREAL", offset: 10 },
    ],
  }),
];

describe("formatScalarValue", () => {
  it("型ごとの書き方", () => {
    expect(formatScalarValue(true, "BOOL")).toBe("TRUE");
    expect(formatScalarValue(false, "BOOL")).toBe("FALSE");
    expect(formatScalarValue("ab", "STRING")).toBe('"ab"');
    expect(formatScalarValue("ab", "STRING[10]")).toBe('"ab"');
    expect(formatScalarValue(1.5, "REAL")).toBe("1.5");
    expect(formatScalarValue(-3, "INT")).toBe("-3");
    expect(formatScalarValue("T#1s", "TIME")).toBe("T#1s");
  });

  it("値がなければ -", () => {
    expect(formatScalarValue(null, "INT")).toBe("-");
    expect(formatScalarValue(undefined, "BOOL")).toBe("-");
  });
});

describe("isArrayType / isStructType", () => {
  it("配列の書き方（新しい形・旧形式）", () => {
    expect(isArrayType("ARRAY[0..9] OF INT")).toBe(true);
    expect(isArrayType("ARRAY[INT;10]")).toBe(true);
    expect(isArrayType("INT")).toBe(false);
    expect(isArrayType("ARRAY")).toBe(false);
  });

  it("スカラー・STRING[n]・配列でなければ構造体", () => {
    expect(isStructType("Motor")).toBe(true);
    for (const t of [
      "INT",
      "STRING",
      "STRING[8]",
      "TIME",
      "ARRAY[0..1] OF INT",
    ])
      expect(isStructType(t)).toBe(false);
  });
});

describe("parseArrayTypeFE", () => {
  it("1 次元は、要素の型と範囲", () => {
    expect(parseArrayTypeFE("ARRAY[1..10] OF INT")).toEqual({
      elemType: "INT",
      size: 10,
      lower: 1,
      upper: 10,
    });
  });

  it("多次元は、最初の次元を外した配列が要素", () => {
    expect(parseArrayTypeFE("ARRAY[0..2, 1..4, 0..1] OF REAL")).toEqual({
      elemType: "ARRAY[1..4, 0..1] OF REAL",
      size: 3,
      lower: 0,
      upper: 2,
    });
  });

  it("旧形式は 0 から", () => {
    expect(parseArrayTypeFE("ARRAY[ARRAY[INT;5];3]")).toEqual({
      elemType: "ARRAY[INT;5]",
      size: 3,
      lower: 0,
      upper: 2,
    });
  });

  it("読めない書き方は null", () => {
    for (const t of [
      "INT",
      "ARRAY[1..x] OF INT",
      "ARRAY[5..1] OF INT",
      "ARRAY[1] OF INT",
      "ARRAY[INT;0]",
      "ARRAY[INT]",
      "ARRAY[INT;3",
    ])
      expect(parseArrayTypeFE(t)).toBeNull();
  });
});

describe("getWordCount", () => {
  it("スカラー・STRING・構造体・配列", () => {
    expect(getWordCount("DINT", dataTypes, structTypes)).toBe(2);
    expect(getWordCount("STRING", dataTypes, structTypes)).toBe(40); // STRING[80] と同じ
    expect(getWordCount("STRING[5]", dataTypes, structTypes)).toBe(3);
    expect(getWordCount("Motor", dataTypes, structTypes)).toBe(4);
    expect(getWordCount("ARRAY[1..3] OF DINT", dataTypes, structTypes)).toBe(6);
    expect(
      getWordCount("ARRAY[0..1, 0..2] OF Motor", dataTypes, structTypes),
    ).toBe(24);
    expect(getWordCount("ARRAY[INT;7]", dataTypes, structTypes)).toBe(7);
  });

  it("知らない型は 1", () => {
    expect(getWordCount("Nope", dataTypes, structTypes)).toBe(1);
  });
});

describe("getDefaultValue / generateDefaultForType", () => {
  // ホストの既定値（variable.DataType.DefaultValue）と同じ。ホストが読める書き方でないと、変数を作れない
  // （以前は "0" や数値の 0 にしていて、ホストが読めない値を断るようになってから、
  // 時間と日付の変数・それを含む配列と構造体を、画面から既定値で作れなかった。#157）
  it("時間と日付は、ホストが読める書き方", () => {
    expect(getDefaultValue("TIME")).toBe("T#0ms");
    expect(getDefaultValue("DATE")).toBe("D#1970-01-01");
    expect(getDefaultValue("TIME_OF_DAY")).toBe("TOD#00:00:00");
    expect(getDefaultValue("DATE_AND_TIME")).toBe("DT#1970-01-01-00:00:00");
  });

  it("スカラーの既定値（初期値の欄に入れる文字）", () => {
    expect(getDefaultValue("BOOL")).toBe("false");
    expect(getDefaultValue("INT")).toBe("0");
    expect(getDefaultValue("LREAL")).toBe("0.0");
    expect(getDefaultValue("STRING[8]")).toBe("");
  });

  it("配列と構造体は、要素とフィールドの型に合った値で埋める", () => {
    expect(generateDefaultForType("ARRAY[0..1] OF TIME", structTypes)).toEqual([
      "T#0ms",
      "T#0ms",
    ]);
    expect(
      generateDefaultForType("ARRAY[1..2, 0..1] OF BOOL", structTypes),
    ).toEqual([
      [false, false],
      [false, false],
    ]);
    const motor = { on: false, speed: 0, runTime: "T#0ms" };
    expect(generateDefaultForType("Line", structTypes)).toEqual({
      name: "",
      motors: [motor, motor],
      rate: 0,
    });
    expect(generateDefaultForType("ARRAY[INT;2]", structTypes)).toEqual([0, 0]);
  });
});

describe("buildDataTypeFromForm / parseDataTypeToForm", () => {
  const defaults = defaultDataTypeForm();
  const isStruct = (n: string) => structTypes.some((s) => s.name === n);
  const roundTrip = (t: string) =>
    buildDataTypeFromForm(parseDataTypeToForm(t, isStruct, defaults));

  it("フォームに戻して作り直すと、同じ型になる", () => {
    for (const t of [
      "INT",
      "STRING[12]",
      "Motor",
      "ARRAY[1..3] OF INT",
      "ARRAY[0..2, 1..4] OF STRING[6]",
      "ARRAY[0..1, 0..1, 0..1] OF Motor",
    ])
      expect(roundTrip(t)).toBe(t);
  });

  it("旧形式・入れ子の表記は、新しい形で次元を並べる", () => {
    expect(roundTrip("ARRAY[ARRAY[INT;5];3]")).toBe("ARRAY[0..2, 0..4] OF INT");
    expect(roundTrip("ARRAY[1..2] OF ARRAY[0..3] OF DINT")).toBe(
      "ARRAY[1..2, 0..3] OF DINT",
    );
  });

  it("カテゴリと、型から決まらない項目", () => {
    const f = parseDataTypeToForm("ARRAY[1..2] OF Motor", isStruct, defaults);
    expect(f.category).toBe("array");
    expect(f.arrayElemCategory).toBe("struct");
    expect(f.dimCount).toBe(1);
    expect(f.dimBounds[1]).toEqual(defaults.dimBounds[1]);
    expect(parseDataTypeToForm("Motor", isStruct, defaults).category).toBe(
      "struct",
    );
    expect(parseDataTypeToForm("STRING", isStruct, defaults).stringLength).toBe(
      defaults.stringLength,
    );
  });

  it("STRING は長さを付けて作る", () => {
    expect(
      buildDataTypeFromForm({
        ...defaults,
        dataType: "STRING",
        stringLength: 8,
      }),
    ).toBe("STRING[8]");
    expect(
      buildDataTypeFromForm({
        ...defaults,
        category: "array",
        arrayElemType: "STRING",
        stringLength: 4,
        dimCount: 2,
        dimBounds: [
          { lower: 1, upper: 2 },
          { lower: 0, upper: 1 },
          { lower: 0, upper: 0 },
        ],
      }),
    ).toBe("ARRAY[1..2, 0..1] OF STRING[4]");
  });
});
