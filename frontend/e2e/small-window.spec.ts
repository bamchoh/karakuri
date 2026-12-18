import { test, expect, Page } from "@playwright/test";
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
  shot,
  variableRow,
  waitDialogReady,
  waitForAnimations,
} from "./helpers";

// 小さいウィンドウ（幅 1024・高さ 700）でも、どのページ・タブ・ダイアログも横にはみ出さない（#158。#154 の U12・U18）
// はみ出しは、次のどちらか:
// - 見えている要素の右端が、ウィンドウの右端を超える
// - 横にスクロールする箱（overflow-x が auto / scroll）の中身が、箱より広い（横のスクロールバーが出る）

const WIDTH = 1024;
const HEIGHT = 700;

async function overflowing(page: Page): Promise<string[]> {
  await waitForAnimations(page);
  return page.evaluate((width) => {
    const name = (el: Element) => {
      const cls = [...el.classList].slice(0, 2).join(".");
      const text = (el.textContent ?? "").trim().slice(0, 20);
      return `${el.tagName.toLowerCase()}${cls ? "." + cls : ""}「${text}」`;
    };
    const out: string[] = [];
    for (const el of document.querySelectorAll("body *")) {
      const html = el as HTMLElement;
      // 隠れているもの（ほかのページ・閉じた欄）は数えない
      if (!html.offsetParent && getComputedStyle(html).position !== "fixed")
        continue;
      const r = el.getBoundingClientRect();
      if (r.width === 0 || r.height === 0) continue;
      if (r.right > width + 1) {
        out.push(`${name(el)} の右端 ${Math.round(r.right)}px`);
        continue;
      }
      const ox = getComputedStyle(el).overflowX;
      if (
        (ox === "auto" || ox === "scroll") &&
        html.scrollWidth > html.clientWidth + 1
      ) {
        out.push(
          `${name(el)} が横にスクロールする（中身 ${html.scrollWidth}px / 幅 ${html.clientWidth}px）`,
        );
      }
    }
    return out;
  }, WIDTH);
}

async function expectFits(page: Page, what: string) {
  expect.soft(await overflowing(page), `${what} がはみ出す`).toEqual([]);
}

async function checkDialog(
  page: Page,
  what: string,
  open: () => Promise<void>,
) {
  await open();
  await waitDialogReady(page);
  await expectFits(page, what);
  await page.keyboard.press("Escape");
  await expect(page.locator(".dialog-overlay")).toHaveCount(0);
}

test.beforeEach(async ({ page }) => {
  await page.setViewportSize({ width: WIDTH, height: HEIGHT });
  await openApp(page);
  await resetApp(page);
});

test.afterEach(async ({ page }) => {
  await resetApp(page);
});

test("通信画面のサーバーのタブ", async ({ page }) => {
  await addModbusServer(page);
  await openServers(page);
  await expectFits(page, "サーバーの設定");
  await selectServerTab(page, "レジスタ");
  await expect(page.locator("td.matrix-cell")).toHaveCount(100);
  await expectFits(page, "サーバーのレジスタ");
  // 32bit で 1 行が広くなっても収まる
  await page
    .locator(".form-group", { hasText: "ビット幅" })
    .locator("select")
    .selectOption("32");
  await expectFits(page, "サーバーのレジスタ（32bit）");
  await checkDialog(page, "レジスタの書き込み", () =>
    page.locator("td.matrix-cell").first().click(),
  );
  await selectServerTab(page, "モニタリング");
  await expectFits(page, "サーバーのモニタリング");
  await checkDialog(page, "モニタリング項目の追加", () =>
    page
      .locator(".monitoring-controls")
      .getByRole("button", { name: "追加" })
      .click(),
  );

  // FINS は「ワード.ビット」・SLMP は 16 列の表
  await api(page, "AddServer", "fins", "");
  await openServers(page);
  await page.locator(".server-tab-item", { hasText: "FINS" }).first().click();
  await expectFits(page, "FINS の設定");
  await selectServerTab(page, "レジスタ");
  await expectFits(page, "FINS のレジスタ");
  await api(page, "AddServer", "slmp", "");
  await page.locator(".server-tab-item", { hasText: "SLMP" }).click();
  await selectServerTab(page, "レジスタ");
  await expectFits(page, "SLMP のレジスタ");

  // OPC UA の設定（行を足せる表）と証明書
  await api(page, "AddServer", "opcua", "");
  await page.locator(".server-tab-item", { hasText: "OPC UA" }).click();
  await selectServerTab(page, "設定");
  await expectFits(page, "OPC UA の設定");
  await selectServerTab(page, "証明書");
  await expectFits(page, "OPC UA の証明書");
  await shot(page, "small-opcua-certificates");
});

test("通信画面のクライアントのタブ", async ({ page }) => {
  await api(page, "AddClient", "modbus-tcp", "小さい画面");
  await openClient(page, "小さい画面");
  await expectFits(page, "接続先のコマンド");
  await checkDialog(page, "コマンド", () =>
    page.getByRole("button", { name: "新しいコマンド" }).click(),
  );
  await selectClientTab(page, "設定");
  await expectFits(page, "接続先の設定");
  await selectClientTab(page, "ポーリング");
  await expectFits(page, "接続先のポーリング");

  await api(page, "AddClient", "opcua", "小さい画面 UA");
  await openClient(page, "小さい画面 UA");
  await selectClientTab(page, "設定");
  await expectFits(page, "OPC UA の接続先の設定");
  await selectClientTab(page, "サブスクリプション");
  await expectFits(page, "OPC UA のサブスクリプション");
  await shot(page, "small-opcua-subscription");
});

test("変数画面とダイアログ", async ({ page }) => {
  await addModbusServer(page);
  const c = await api<{ id: string }>(
    page,
    "AddClient",
    "modbus-tcp",
    "とても長い名前の接続先・第二工場ライン三号機の温度コントローラー",
  );
  await createVariable(page, "Speed", "DINT", 1);
  await createVariable(page, "Message", "STRING[20]", "hello");
  await api(
    page,
    "UpdateVariableMappings",
    (await variableId(page, "Speed"))!,
    [
      {
        protocolType: "modbus-tcp",
        memoryArea: "holdingRegisters",
        address: 0,
        endianness: "big",
      },
      {
        protocolType: `client:${c.id}`,
        memoryArea: "holdingRegisters",
        address: 10,
        endianness: "big",
      },
    ],
  );
  await openApp(page);
  await openVariables(page);
  await expect(variableRow(page, "Speed")).toBeVisible();
  await expectFits(page, "変数画面");

  await checkDialog(page, "変数の追加", () =>
    page.getByRole("button", { name: "変数を追加" }).click(),
  );
  await checkDialog(page, "マッピング", () =>
    variableRow(page, "Speed").locator("td.var-mapping").click(),
  );
  await checkDialog(page, "一括マッピング編集", () =>
    page.getByRole("button", { name: "一括マッピング編集" }).click(),
  );
  await checkDialog(page, "構造体型管理", () =>
    page.getByRole("button", { name: "構造体型管理" }).click(),
  );
  await shot(page, "small-variables");
});

test("スクリプト画面と下の帯", async ({ page }) => {
  await api(
    page,
    "CreateScript",
    "小さい画面",
    "// とても長い行 " + "vars.X = 1; ".repeat(40),
    1000,
  );
  await page.getByTitle("スクリプト", { exact: true }).click();
  await page
    .locator(".server-tab-item", {
      has: page.locator(".server-tab-name", { hasText: /^小さい画面$/ }),
    })
    .click();
  await expectFits(page, "スクリプト画面");

  await page.locator(".app-log-toggle").click();
  await expect(page.locator(".app-log-output")).toBeVisible();
  await expectFits(page, "アプリ全体のログ");
  await page.locator(".app-log-tab").click();
  await expectFits(page, "下の帯のモニタリング");
});

async function variableId(page: Page, name: string) {
  const vars = await api<{ id: string; name: string }[]>(page, "GetVariables");
  return vars.find((v) => v.name === name)?.id;
}
