import { test, expect, Page } from "@playwright/test";
import {
  addModbusServer,
  api,
  createVariable,
  dialogByTitle,
  openApp,
  openClient,
  openServers,
  openVariables,
  resetApp,
  selectServerTab,
  variableRow,
  waitDialogReady,
} from "./helpers";

// 見た目の比較（#158）: 主な画面を撮り、基準の画像（e2e/__screenshots__）と比べる。
// 基準の画像は CI（GitHub Actions の Windows）で作ったもの。手元の PC とはフォントと描画が違い、同じ画面でも画像が一致しないので、
// CI だけで流す（KARAKURI_VISUAL=1）。画面を変えて見た目が変わったら、基準を CI で作り直す（手順は e2e/README.md）
test.skip(
  !process.env.KARAKURI_VISUAL,
  "見た目の比較は CI だけで流す（KARAKURI_VISUAL=1）",
);

const MOTOR = {
  name: "Motor",
  fields: [
    { name: "speed", dataType: "INT", offset: 0 },
    { name: "running", dataType: "BOOL", offset: 0 },
    { name: "label", dataType: "STRING[8]", offset: 0 },
  ],
  wordCount: 0,
};

async function variableId(page: Page, name: string) {
  const vars = await api<{ id: string; name: string }[]>(page, "GetVariables");
  return vars.find((v) => v.name === name)!.id;
}

// 画面ごとの撮り方をそろえる: 窓の大きさ・マウスの位置（ホバーの色を出さない）・フォーカス（枠を出さない）
async function snap(page: Page, name: string) {
  await page.mouse.move(0, 0);
  await page.evaluate(() => (document.activeElement as HTMLElement)?.blur());
  await expect(page).toHaveScreenshot(`${name}.png`, {
    // 見出しの最後のログには時刻が出る
    mask: [page.locator(".app-log-last")],
  });
}

test.beforeEach(async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await openApp(page);
  await resetApp(page);
});

test.afterEach(async ({ page }) => {
  await resetApp(page);
});

test("通信画面", async ({ page }) => {
  await addModbusServer(page);
  await api(page, "AddServer", "opcua", "");
  await api(page, "AddClient", "modbus-tcp", "ライン 1");
  for (let i = 0; i < 20; i++) {
    await api(page, "WriteWord", "modbus-tcp", "holdingRegisters", i, i * 111);
  }
  await openServers(page);
  await page.locator(".server-tab-item", { hasText: "Modbus TCP" }).click();
  await snap(page, "server-settings");

  await selectServerTab(page, "レジスタ");
  await expect(page.locator("td.matrix-cell").nth(19)).toHaveText("2109");
  await snap(page, "server-registers");

  await page.locator("td.matrix-cell").nth(3).click();
  await waitDialogReady(page);
  await snap(page, "register-write-dialog");
  await page.keyboard.press("Escape");

  await openClient(page, "ライン 1");
  await snap(page, "client-commands");
});

test("変数画面", async ({ page }) => {
  await addModbusServer(page);
  await api(page, "RegisterStructType", MOTOR);
  await createVariable(page, "Speed", "DINT", 1500);
  await createVariable(page, "Temperature", "REAL", 23.5);
  await createVariable(page, "Message", "STRING[16]", "Line-1");
  await createVariable(page, "Values", "ARRAY[1..3] OF INT", [10, 20, 30]);
  await createVariable(page, "Motor1", "Motor", {
    speed: 120,
    running: true,
    label: "M1",
  });
  await api(page, "UpdateVariableMappings", await variableId(page, "Speed"), [
    {
      protocolType: "modbus-tcp",
      memoryArea: "holdingRegisters",
      address: 100,
      endianness: "big",
    },
  ]);
  await openVariables(page);
  await variableRow(page, "Values").locator(".var-expand-icon").click();
  await variableRow(page, "Motor1").locator(".var-expand-icon").click();
  await expect(
    variableRow(page, "Speed").locator("td.var-mapping"),
  ).toContainText("101");
  await snap(page, "variables");

  await variableRow(page, "Speed").locator("td.var-mapping").click();
  await expect(dialogByTitle(page, "マッピング設定: Speed")).toBeVisible();
  await waitDialogReady(page);
  await snap(page, "mapping-dialog");
  await page.keyboard.press("Escape");

  await page.getByRole("button", { name: "構造体型管理" }).click();
  await waitDialogReady(page);
  await snap(page, "struct-type-dialog");
  await page.keyboard.press("Escape");
});

test("スクリプト画面と下の帯", async ({ page }) => {
  await createVariable(page, "Counter", "DINT", 0);
  await api(
    page,
    "CreateScript",
    "カウンター",
    "// 1 秒ごとに数える\nvars.Counter = vars.Counter + 1;\nif (vars.Counter > 100) {\n  vars.Counter = 0;\n}\n",
    1000,
  );
  await page.getByTitle("スクリプト", { exact: true }).click();
  await page
    .locator(".server-tab-item", {
      has: page.locator(".server-tab-name", { hasText: /^カウンター$/ }),
    })
    .click();
  await snap(page, "script");

  await page.locator(".app-log-tab").click();
  await expect(page.locator(".watch-empty")).toBeVisible();
  await snap(page, "watch-panel-empty");
});
