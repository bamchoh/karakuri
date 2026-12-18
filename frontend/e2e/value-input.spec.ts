import { test, expect, Page } from "@playwright/test";
import {
  createVariable,
  dialogByTitle,
  field,
  getVariable,
  openApp,
  openVariables,
  resetApp,
  variableRow,
} from "./helpers";

// 値の入力の境界（#158。#154 の U1・U2）: 変数の追加の初期値と、値の編集の両方で、同じ入力を同じように読む。
// 読めない入力・型に収まらない入力は、書かずにダイアログの中に理由を出す（黙って 0 や切り詰めた値にしない）

type Case = {
  type: string;
  input: string;
  // 書かれる値（GetVariables の値を文字にしたもの）。null なら断る
  stored: string | null;
};

const cases: Case[] = [
  { type: "INT", input: "-5", stored: "-5" },
  { type: "INT", input: "0x10", stored: "16" },
  { type: "INT", input: "1.7", stored: null },
  { type: "INT", input: "abc", stored: null },
  { type: "INT", input: "12abc", stored: null },
  { type: "INT", input: "-32768", stored: "-32768" },
  // 符号なしの範囲の値は、ビットの並びとして読む（16 進の 0xFFFF と同じ）
  { type: "INT", input: "65535", stored: "-1" },
  { type: "INT", input: "65536", stored: null },
  { type: "INT", input: "-32769", stored: null },
  { type: "UINT", input: "0xFFFF", stored: "65535" },
  // 2^53 + 1。Number にすると 9007199254740992 になる
  { type: "LINT", input: "9007199254740993", stored: "9007199254740993" },
  {
    type: "LINT",
    input: "-9223372036854775808",
    stored: "-9223372036854775808",
  },
  { type: "LINT", input: "9223372036854775807", stored: "9223372036854775807" },
  {
    type: "ULINT",
    input: "18446744073709551615",
    stored: "18446744073709551615",
  },
  { type: "ULINT", input: "18446744073709551616", stored: null },
  { type: "LINT", input: "1.5", stored: null },
  { type: "REAL", input: "1.7", stored: "1.7" },
  { type: "REAL", input: "abc", stored: null },
];

const label = (c: Case) => `${c.type} に「${c.input}」`;

async function storedValue(page: Page, name: string) {
  const v = await getVariable(page, name);
  return v === undefined ? undefined : String(v.value);
}

test.beforeEach(async ({ page }) => {
  await openApp(page);
  await resetApp(page);
  await openVariables(page);
});

test.afterEach(async ({ page }) => {
  await resetApp(page);
});

test("変数の追加の初期値", async ({ page }) => {
  const dialog = dialogByTitle(page, "変数を追加");
  for (const [i, c] of cases.entries()) {
    const name = `V${i}`;
    await test.step(label(c), async () => {
      await page.getByRole("button", { name: "変数を追加" }).click();
      await field(dialog, "変数名:").fill(name);
      await field(dialog, "データ型:").selectOption(c.type);
      await field(dialog, "初期値:").fill(c.input);
      await dialog.getByRole("button", { name: "追加" }).click();
      if (c.stored === null) {
        await expect(dialog.locator(".error-message")).toBeVisible();
        expect(await getVariable(page, name)).toBeUndefined();
        await dialog.getByRole("button", { name: "キャンセル" }).click();
      } else {
        await expect(dialog).toBeHidden();
        await expect(variableRow(page, name)).toBeVisible();
        expect(await storedValue(page, name)).toBe(c.stored);
      }
      await expect(dialog).toBeHidden();
    });
  }
});

test("値の編集", async ({ page }) => {
  const dialog = dialogByTitle(page, "値を編集");
  for (const [i, c] of cases.entries()) {
    const name = `E${i}`;
    await test.step(label(c), async () => {
      await createVariable(page, name, c.type, 1);
      const value = variableRow(page, name).locator("td.var-value");
      await expect(value).toHaveText("1");
      await value.click();
      await dialog.locator("input").fill(c.input);
      await dialog.getByRole("button", { name: "更新" }).click();
      if (c.stored === null) {
        await expect(dialog.locator(".error-message")).toBeVisible();
        await dialog.getByRole("button", { name: "キャンセル" }).click();
        expect(await storedValue(page, name)).toBe("1");
      } else {
        await expect(dialog).toBeHidden();
        await expect.poll(() => storedValue(page, name)).toBe(c.stored);
        // 一覧にも、桁を落とさずに出る
        await expect(value).toHaveText(c.stored);
      }
    });
  }
});
