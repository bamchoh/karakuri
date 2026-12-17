import { test, expect } from "@playwright/test";
import {
  MODBUS_PORT,
  addModbusServer,
  api,
  openApp,
  openRegisters,
  resetApp,
  shot,
} from "./helpers";

// 画面の外枠の配置を確認する:
//   - 上のヘッダーはない。アプリの名前とバージョンは、ウィンドウのタイトルに出す
//   - プロジェクトを開く・保存は、左のアイコンの帯の下端にある
//   - HTTP API の URL とポートの変更は、下のログの見出しの行の右端にある

test.beforeEach(async ({ page }) => {
  await page.setViewportSize({ width: 1200, height: 700 });
  await openApp(page);
  await resetApp(page);
});

test.afterEach(async ({ page }) => {
  await resetApp(page);
});

test("ヘッダーはなく、タイトルにアプリの名前とバージョンが出る", async ({
  page,
}) => {
  await expect(page.locator(".app-header")).toHaveCount(0);
  await expect(page).toHaveTitle(/^Karakuri v\d+\.\d+\.\d+$/);

  // 中身は、画面のいちばん上から始まる
  const layout = (await page.locator(".main-layout").boundingBox())!;
  expect(layout.y).toBe(0);
  await shot(page, "app-shell");
});

test("プロジェクトを開く・保存は、左の帯の下端にある", async ({ page }) => {
  const sidebar = page.locator(".sidebar");
  const open = sidebar.getByRole("button", { name: "プロジェクトを開く" });
  const save = sidebar.getByRole("button", { name: "プロジェクトを保存" });
  await expect(open).toBeVisible();
  await expect(save).toBeVisible();

  // ページの切り替えは上、プロジェクトの操作は下（帯の下端にそろう）
  const sidebarBox = (await sidebar.boundingBox())!;
  const pageButton = (await sidebar
    .getByRole("button", { name: "スクリプト", exact: true })
    .boundingBox())!;
  const openBox = (await open.boundingBox())!;
  const saveBox = (await save.boundingBox())!;
  expect(openBox.y).toBeGreaterThan(pageButton.y + pageButton.height);
  expect(saveBox.y).toBeGreaterThan(openBox.y);
  expect(
    Math.abs(saveBox.y + saveBox.height - (sidebarBox.y + sidebarBox.height)),
  ).toBeLessThanOrEqual(1);
});

test("HTTP API の URL は下の帯の右端に出て、ポートを変更できる", async ({
  page,
}) => {
  const original = await api<number>(page, "GetHTTPAPIPort");
  const changed = original === 18765 ? 18766 : 18765;
  const header = page.locator(".app-log-header");
  const indicator = header.locator(".httpapi-indicator");
  await expect(indicator.locator(".httpapi-url")).toHaveText(
    `http://localhost:${original}/api`,
  );

  // 右端にある（ログを開くボタンより右）
  const toggleBox = (await header.locator(".app-log-toggle").boundingBox())!;
  const indicatorBox = (await indicator.boundingBox())!;
  expect(indicatorBox.x).toBeGreaterThanOrEqual(
    toggleBox.x + toggleBox.width - 1,
  );

  try {
    // 範囲外は、理由を出して保存しない
    await indicator
      .getByRole("button", { name: "HTTP API のポートを変更" })
      .click();
    const input = indicator.getByLabel("HTTP API のポート");
    await expect(input).toHaveValue(String(original));
    await input.fill("80");
    await input.press("Enter");
    await expect(indicator.locator(".httpapi-error")).toContainText(
      "1024〜65535",
    );
    expect(await api<number>(page, "GetHTTPAPIPort")).toBe(original);
    await shot(page, "app-shell-port-edit");

    // 変更すると、表示も変わる。ポートを触っても、ログの欄は開かない
    await input.fill(String(changed));
    await input.press("Enter");
    await expect(indicator.locator(".httpapi-url")).toHaveText(
      `http://localhost:${changed}/api`,
    );
    expect(await api<number>(page, "GetHTTPAPIPort")).toBe(changed);
    await expect(page.locator(".app-log-output")).toHaveCount(0);

    // Esc でやめられる
    await indicator
      .getByRole("button", { name: "HTTP API のポートを変更" })
      .click();
    await indicator.getByLabel("HTTP API のポート").press("Escape");
    await expect(indicator.locator(".httpapi-url")).toBeVisible();

    // 使われているポート（Modbus TCP のサーバーが待ち受けている）には変えず、理由を出す。
    // いまのポートのまま動き続ける（#154 PCP4。以前は API が止まり、表示は前の URL のままだった）
    await addModbusServer(page);
    const busy = (await api<Record<string, unknown>>(
      page,
      "GetServerConfig",
      "modbus-tcp",
    )) as { settings: { port: number } };
    await indicator
      .getByRole("button", { name: "HTTP API のポートを変更" })
      .click();
    const input2 = indicator.getByLabel("HTTP API のポート");
    await input2.fill(String(MODBUS_PORT));
    await input2.press("Enter");
    await expect(indicator.locator(".httpapi-error")).toContainText(
      String(MODBUS_PORT),
    );
    expect(await api<number>(page, "GetHTTPAPIPort")).toBe(changed);
    const status = await api<{ running: boolean }>(page, "GetHTTPAPIStatus");
    expect(status.running).toBe(true);
    await shot(page, "app-shell-port-busy");
    await input2.press("Escape");
    await expect(indicator.locator(".httpapi-url")).toHaveText(
      `http://localhost:${changed}/api`,
    );
  } finally {
    await api(page, "SetHTTPAPIPort", original);
  }
});

test("ページを移って戻っても、選んでいたサーバー・タブ・レジスタの表示が残る", async ({
  page,
}) => {
  await addModbusServer(page);
  await api(page, "AddServer", "fins", "");
  await api(page, "WriteWord", "modbus-tcp", "holdingRegisters", 100, 0x1234);
  await openApp(page);

  // 2 つ目ではなく Modbus TCP のレジスタを、開始アドレスと表示形式を変えて出す
  await openRegisters(page, "一覧表示", "Modbus TCP");
  const control = (label: string) =>
    page
      .locator(".register-controls .form-group", {
        has: page.locator("label", { hasText: new RegExp("^" + label + "$") }),
      })
      .locator("input, select");
  await control("表示形式").selectOption({ label: "16進数" });
  await control("開始アドレス").fill("101");
  await control("開始アドレス").blur();
  const firstCell = page.locator("td.matrix-cell").first();
  await expect(firstCell).toHaveText(/1234/i);

  // スクリプトの画面へ移る（通信画面は隠れるだけ）
  await page.getByTitle("スクリプト", { exact: true }).click();
  await expect(page.locator('[data-page="scripts"]')).toBeVisible();
  await expect(page.locator('[data-page="server"]')).toBeHidden();

  // 隠れている間に変わった値も、戻れば出る
  await api(page, "WriteWord", "modbus-tcp", "holdingRegisters", 100, 0xabcd);
  await page.getByTitle("通信", { exact: true }).click();
  await expect(page.locator(".server-config-pane-name")).toHaveText(
    "Modbus TCP",
  );
  await expect(
    page.locator(".server-sub-tabs .sub-tab-button.active"),
  ).toHaveText("レジスタ");
  await expect(control("表示形式")).toHaveValue(/hex/i);
  await expect(control("開始アドレス")).toHaveValue("101");
  await expect(firstCell).toHaveText(/abcd/i);
  await shot(page, "app-shell-keep-state");
});

test("スクリプトの画面で選んでいたスクリプトと入力中のコードは、ほかのページから戻っても残る", async ({
  page,
}) => {
  await api(page, "CreateScript", "first", "vars.A = 1;", 100);
  await api(page, "CreateScript", "second", "vars.B = 2;", 100);
  await openApp(page);
  await page.getByTitle("スクリプト", { exact: true }).click();
  const scripts = page.locator('[data-page="scripts"]');
  await scripts.getByText("second", { exact: true }).click();
  const code = scripts.locator("textarea").first();
  await code.fill("vars.B = 3; // 入力中");

  await page.getByTitle("変数", { exact: true }).click();
  await expect(scripts).toBeHidden();
  await page.getByTitle("スクリプト", { exact: true }).click();
  await expect(code).toHaveValue("vars.B = 3; // 入力中");
});

// 幅 1024・高さ 700 でも、レジスタの一覧の 10 列が横に収まる（#154 U18。以前は 10 列目がはみ出した）
test("幅 1024 でも、レジスタの一覧の 10 列が収まる", async ({ page }) => {
  await page.setViewportSize({ width: 1024, height: 700 });
  await addModbusServer(page);
  await openRegisters(page, "一覧表示");
  const container = page.locator(".register-matrix-container");
  const last = page.locator(".register-matrix thead th").last();
  await expect(last).toHaveText("+9");
  const box = (await container.boundingBox())!;
  const cell = (await last.boundingBox())!;
  expect(cell.x + cell.width).toBeLessThanOrEqual(box.x + box.width + 1);
  expect(
    await container.evaluate((el) => el.scrollWidth <= el.clientWidth),
  ).toBe(true);
  await shot(page, "registers-1024");
});

// 下の帯（ログ・モニタリング）の高さを、上の端のドラッグとキーで変えられ、開き直しても残る（#154 U18）
test("下の帯の高さを変えられ、開き直しても残る", async ({ page }) => {
  await page.getByRole("button", { name: "ログを開く" }).click();
  const output = page.locator(".app-log-output");
  await expect(output).toBeVisible();
  const before = (await output.boundingBox())!.height;

  // 上の端を 100px 上へドラッグすると、100px 高くなる
  const handle = page.getByRole("separator", { name: "下の欄の高さ" });
  const hb = (await handle.boundingBox())!;
  await page.mouse.move(hb.x + hb.width / 2, hb.y + hb.height / 2);
  await page.mouse.down();
  await page.mouse.move(hb.x + hb.width / 2, hb.y + hb.height / 2 - 100, {
    steps: 5,
  });
  await page.mouse.up();
  await expect
    .poll(async () => Math.round((await output.boundingBox())!.height))
    .toBe(Math.round(before + 100));

  // キーでも変えられる（↓ で 20px 低く、Home で元の高さ）
  await handle.focus();
  await page.keyboard.press("ArrowDown");
  await expect
    .poll(async () => Math.round((await output.boundingBox())!.height))
    .toBe(Math.round(before + 80));

  // 閉じて開き直しても、モニタリングに切り替えても、同じ高さ
  await page.getByRole("button", { name: "ログを閉じる" }).click();
  await page.getByRole("button", { name: "ログを開く" }).click();
  await expect
    .poll(async () => Math.round((await output.boundingBox())!.height))
    .toBe(Math.round(before + 80));
  await shot(page, "bottom-panel-resized");

  await handle.focus();
  await page.keyboard.press("Home");
  await expect
    .poll(async () => Math.round((await output.boundingBox())!.height))
    .toBe(Math.round(before));
});
