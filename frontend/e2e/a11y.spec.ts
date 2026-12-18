import { test, expect, Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";
import {
  addModbusServer,
  api,
  createVariable,
  openApp,
  openClient,
  openServers,
  openVariables,
  resetApp,
  selectClientTab,
  selectServerTab,
  variableRow,
  waitDialogReady,
  waitForAnimations,
} from "./helpers";

// アクセシビリティの検査（#158。#154 の U6〜U9・U21）
// - ページ・タブ・ダイアログごとに axe-core を流し、WCAG 2.1 の A と AA の違反（コントラスト・名前のないボタンや入力欄・
//   ラベルと見えている文字の食い違い・キーボードで届かないものなど）がないことを確かめる
// - ダイアログ・右クリックメニューは、どれも Esc で閉じることも確かめる（下に重なったダイアログは閉じない）
// 違反は expect.soft で集め、1 回の実行で全部を出す

async function expectNoViolations(page: Page, what: string, scope?: string) {
  // 開くときのアニメーションの途中の色で、コントラストを測らない
  await waitForAnimations(page);
  let builder = new AxeBuilder({ page }).withTags([
    "wcag2a",
    "wcag2aa",
    "wcag21a",
    "wcag21aa",
  ]);
  if (scope) builder = builder.include(scope);
  const result = await builder.analyze();
  const lines = result.violations.flatMap((v) =>
    v.nodes.map(
      (n) =>
        `${v.id}（${v.help}）: ${n.target.join(" ")} — ${n.failureSummary?.replace(/\s+/g, " ")}`,
    ),
  );
  expect.soft(lines, `${what} のアクセシビリティの違反`).toEqual([]);
}

const overlays = (page: Page) => page.locator(".dialog-overlay");

// ダイアログを開いて検査し、Esc で閉じる（開く前と同じ数のダイアログに戻る）
async function checkDialog(
  page: Page,
  what: string,
  open: () => Promise<void>,
) {
  const before = await overlays(page).count();
  await open();
  await expect(overlays(page)).toHaveCount(before + 1);
  await waitDialogReady(page);
  // axe の範囲は CSS のセレクタで指すので、いちばん上のダイアログに印を付ける
  await overlays(page)
    .last()
    .evaluate((el) => el.setAttribute("data-a11y-scan", ""));
  await expectNoViolations(page, what, "[data-a11y-scan]");
  await page.keyboard.press("Escape");
  await expect(overlays(page), `${what} が Esc で閉じない`).toHaveCount(before);
}

test.beforeEach(async ({ page }) => {
  await openApp(page);
  await resetApp(page);
});

test.afterEach(async ({ page }) => {
  await resetApp(page);
});

test("通信画面（サーバー）のタブとダイアログ", async ({ page }) => {
  await addModbusServer(page);
  await openServers(page);
  await expectNoViolations(page, "サーバーの設定");

  await checkDialog(page, "サーバーの追加", () =>
    page.getByRole("button", { name: "サーバーを追加" }).click(),
  );

  await selectServerTab(page, "レジスタ");
  await expect(page.locator("td.matrix-cell")).toHaveCount(100);
  await expectNoViolations(page, "サーバーのレジスタ");
  await checkDialog(page, "レジスタの書き込み", () =>
    page.locator("td.matrix-cell").first().click(),
  );

  await selectServerTab(page, "モニタリング");
  await expectNoViolations(page, "サーバーのモニタリング");
  await checkDialog(page, "モニタリング項目の追加", () =>
    page
      .locator(".monitoring-controls")
      .getByRole("button", { name: "追加" })
      .click(),
  );

  // 保存していない変更の確認（設定を変えたまま、接続先を選ぼうとする）
  await api(page, "AddClient", "modbus-tcp", "a11y");
  await api(page, "StopServer", "modbus-tcp");
  await selectServerTab(page, "設定");
  const port = page.getByRole("spinbutton", { name: /ポート/ }).first();
  await port.fill("15099");
  await checkDialog(page, "保存していない変更の確認", () =>
    page.locator(".client-tab-item", { hasText: "a11y" }).click(),
  );
});

test("OPC UA のサーバーの証明書のタブ", async ({ page }) => {
  await api(page, "AddServer", "opcua", "");
  await openServers(page);
  await selectServerTab(page, "証明書");
  await expectNoViolations(page, "サーバーの証明書");
});

test("通信画面（クライアント）のタブとダイアログ", async ({ page }) => {
  await api(page, "AddClient", "modbus-tcp", "a11y");
  await openClient(page, "a11y");
  await expectNoViolations(page, "接続先のコマンド");
  await checkDialog(page, "コマンド", () =>
    page.getByRole("button", { name: "新しいコマンド" }).click(),
  );
  await checkDialog(page, "接続先の追加", () =>
    page.getByRole("button", { name: "接続先を追加" }).click(),
  );

  await selectClientTab(page, "設定");
  await expectNoViolations(page, "接続先の設定");
  await selectClientTab(page, "ポーリング");
  await expectNoViolations(page, "接続先のポーリング");
  await checkDialog(page, "削除の確認（接続先）", () =>
    page.getByRole("button", { name: "a11y を削除" }).click(),
  );
  await expect(
    page.locator(".client-tab-item", { hasText: "a11y" }),
  ).toHaveCount(1);
});

test("OPC UA の接続先のサブスクリプションと証明書のタブ", async ({ page }) => {
  await api(page, "AddClient", "opcua", "a11y-ua");
  await openClient(page, "a11y-ua");
  await selectClientTab(page, "サブスクリプション");
  await expectNoViolations(page, "接続先のサブスクリプション");
  await selectClientTab(page, "証明書");
  await expectNoViolations(page, "接続先の証明書");
});

test("変数画面とダイアログ", async ({ page }) => {
  await addModbusServer(page);
  await createVariable(page, "A11yInt", "INT", 5);
  await createVariable(page, "A11yArr", "ARRAY[0..2] OF INT", [1, 2, 3]);
  // マッピングの行があるときの入力欄も検査する
  const vars = await api<{ id: string; name: string }[]>(page, "GetVariables");
  await api(
    page,
    "UpdateVariableMappings",
    vars.find((v) => v.name === "A11yInt")!.id,
    [
      {
        protocolType: "modbus-tcp",
        memoryArea: "holdingRegisters",
        address: 0,
        endianness: "big",
      },
    ],
  );
  await openVariables(page);
  await expect(variableRow(page, "A11yInt")).toBeVisible();
  await expectNoViolations(page, "変数画面");

  await checkDialog(page, "変数の追加", () =>
    page.getByRole("button", { name: "変数を追加" }).click(),
  );
  await checkDialog(page, "値の編集", () =>
    variableRow(page, "A11yInt").locator("td.var-value").click(),
  );
  await checkDialog(page, "マッピング", () =>
    variableRow(page, "A11yInt").locator("td.var-mapping").click(),
  );
  await checkDialog(page, "名前とデータ型の編集", async () => {
    await variableRow(page, "A11yInt").focus();
    await page.keyboard.press("F2");
  });
  await checkDialog(page, "削除の確認（変数）", async () => {
    await variableRow(page, "A11yInt").focus();
    await page.keyboard.press("Delete");
  });
  await expect(variableRow(page, "A11yInt")).toHaveCount(1);
  await checkDialog(page, "一括マッピング編集", () =>
    page.getByRole("button", { name: "一括マッピング編集" }).click(),
  );
  await checkDialog(page, "構造体型管理", () =>
    page.getByRole("button", { name: "構造体型管理" }).click(),
  );

  // 右クリックメニュー（ダイアログではない）。Esc で閉じて、行にフォーカスが戻る
  await variableRow(page, "A11yInt").click({ button: "right" });
  const menu = page.getByRole("menu");
  await expect(menu).toBeVisible();
  await expectNoViolations(page, "右クリックメニュー", '[role="menu"]');
  await page.keyboard.press("Escape");
  await expect(menu).toBeHidden();
});

test("スクリプト画面", async ({ page }) => {
  await api(page, "CreateScript", "a11y", "vars.X = 1;", 1000);
  await page.getByTitle("スクリプト", { exact: true }).click();
  await page
    .locator(".server-tab-item", {
      has: page.locator(".server-tab-name", { hasText: /^a11y$/ }),
    })
    .click();
  await expectNoViolations(page, "スクリプト画面");
});

test("下の帯（ログとモニタリング）とダイアログ", async ({ page }) => {
  await addModbusServer(page);
  await createVariable(page, "A11yInt", "INT", 5);
  await page.locator(".app-log-toggle").click();
  await expect(page.locator(".app-log-output")).toBeVisible();
  await expectNoViolations(page, "アプリ全体のログ");

  await page.locator(".app-log-tab").click();
  await expect(page.locator(".watch-empty")).toBeVisible();
  await expectNoViolations(page, "下の帯のモニタリング");
  await checkDialog(page, "モニタリングにレジスタを足す", () =>
    page.locator(".watch-toolbar").getByText("レジスタ").click(),
  );
  await checkDialog(page, "モニタリングに変数を足す", () =>
    page.locator(".watch-toolbar").getByText("変数").click(),
  );
});
