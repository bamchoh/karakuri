import { Locator, Page, expect } from "@playwright/test";
import path from "path";

// スクリーンショットの保存先（git には入れない）。frontend フォルダで実行する前提
const SHOT_DIR = path.join("e2e", ".screenshots");

export async function shot(page: Page, name: string) {
  await page.screenshot({ path: path.join(SHOT_DIR, `${name}.png`) });
}

// Go 側の API（window.go.main.App.*）を呼ぶ。データの準備と後片付けに使う
export async function api<T = unknown>(
  page: Page,
  method: string,
  ...args: unknown[]
): Promise<T> {
  return page.evaluate(
    ([m, a]) => (window as any).go.main.App[m as string](...(a as unknown[])),
    [method, args] as const,
  ) as Promise<T>;
}

// アプリを開き、Go 側の API が使えるようになるまで待つ
export async function openApp(page: Page) {
  await page.goto("/");
  await page.waitForFunction(() => !!(window as any).go?.main?.App);
  await expect(page.locator("#root")).not.toBeEmpty();
}

// テストで作ったサーバー・変数・構造体型・モニタリング項目・スクリプト・接続先（クライアント）をすべて消して、アプリを初期状態に戻す
export async function resetApp(page: Page) {
  const vars = await api<{ id: string }[]>(page, "GetVariables");
  for (const v of vars || []) await api(page, "DeleteVariable", v.id);
  // ほかの構造体型が使っている型は消せないので、消せるものから消す（消せなくなるまでくり返す）
  for (;;) {
    const types = (await api<{ name: string }[]>(page, "GetStructTypes")) || [];
    let deleted = 0;
    for (const t of types) {
      try {
        await api(page, "DeleteStructType", t.name);
        deleted++;
      } catch {
        // 使われている型は、使っている型を消してから
      }
    }
    if (types.length === 0 || deleted === 0) break;
  }
  const servers = await api<{ protocolType: string }[]>(
    page,
    "GetServerInstances",
  );
  for (const s of servers || []) {
    await api(page, "StopServer", s.protocolType).catch(() => {});
    await api(page, "RemoveServer", s.protocolType);
  }
  await api(page, "ClearMonitoringItems");
  const scripts = await api<{ id: string }[]>(page, "GetScripts");
  for (const s of scripts || []) await api(page, "DeleteScript", s.id);
  await api(page, "ClearConsoleLogs");
  const clients = await api<{ id: string }[]>(page, "GetClients");
  for (const c of clients || []) await api(page, "RemoveClient", c.id);
  await api(page, "ClearClientCommandLogs");
  // 後片付けで出たログ（サーバーの削除など）も消して、アプリ全体のログを空にする
  await api(page, "ClearAppLogs");
}

// ===== サーバー画面・レジスタ画面の操作 =====

export async function openServers(page: Page) {
  await page.getByTitle("通信", { exact: true }).click();
  await expect(page.locator(".server-vertical-tabs")).toBeVisible();
}

// 通信画面を開き、クライアントの接続先を一覧から選ぶ（既定ではサーバーが選ばれているため）
export async function openClient(page: Page, name: string) {
  await openServers(page);
  await page.locator(".client-tab-item", { hasText: name }).click();
  await expect(page.locator(".server-config-pane-name")).toHaveText(name);
}

// クライアントの右側のタブ（設定 / コマンド / ポーリング / サブスクリプション）を選ぶ
export async function selectClientTab(
  page: Page,
  tab: "設定" | "コマンド" | "ポーリング" | "サブスクリプション",
) {
  await page
    .locator(".client-sub-tabs .sub-tab-button", {
      hasText: new RegExp("^" + tab),
    })
    .click();
}

// 通信画面の「接続先を追加」を押して、ダイアログで接続先（クライアント）を追加する。
// protocol を渡さなければ、最初から選ばれているプロトコル（最初に登録したもの）のまま追加する
export async function addClientFromDialog(
  page: Page,
  options: { protocol?: string; name?: string } = {},
) {
  await page.getByTitle("接続先を追加").click();
  const dialog = dialogByTitle(page, "接続先を追加");
  await expect(dialog).toBeVisible();
  if (options.protocol) {
    await dialog.locator("select").selectOption(options.protocol);
  }
  if (options.name) {
    await dialog.locator("input").fill(options.name);
  }
  await dialog.getByRole("button", { name: "追加" }).click();
  await expect(dialog).toBeHidden();
}

// サーバーの右側のタブ（設定 / レジスタ / モニタリング）を選ぶ
export async function selectServerTab(
  page: Page,
  tab: "設定" | "レジスタ" | "モニタリング",
) {
  await page
    .locator(".server-sub-tabs .sub-tab-button", {
      hasText: new RegExp("^" + tab + "$"),
    })
    .click();
}

// 通信画面でサーバーを選び、レジスタの一覧表示かモニタリングのタブを開く。
// server を渡さなければ、選ばれているサーバー（最初は先頭のサーバー）のものを開く
export async function openRegisters(
  page: Page,
  tab: "一覧表示" | "モニタリング" = "一覧表示",
  server?: string,
) {
  await openServers(page);
  if (server) {
    await page
      .locator(".server-tab-item", {
        has: page.locator(".server-tab-name", {
          hasText: new RegExp("^" + escapeRegExp(server) + "$"),
        }),
      })
      .click();
    await expect(page.locator(".server-config-pane-name")).toHaveText(server);
  }
  await selectServerTab(page, tab === "一覧表示" ? "レジスタ" : "モニタリング");
}

// 保持レジスタ（0 始まりのアドレス）を読む・書く
export async function readWords(page: Page, address: number, count = 1) {
  return api<number[]>(
    page,
    "ReadWords",
    "modbus-tcp",
    "holdingRegisters",
    address,
    count,
  );
}

export async function writeWord(page: Page, address: number, value: number) {
  await api(
    page,
    "WriteWord",
    "modbus-tcp",
    "holdingRegisters",
    address,
    value,
  );
}

// ===== 変数画面の操作 =====

export const MODBUS_PORT = 15020;

// 正規表現の特別な文字を、文字そのものとして扱えるようにする
export function escapeRegExp(s: string) {
  return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

export async function openVariables(page: Page) {
  await page.getByTitle("変数", { exact: true }).click();
  await expect(page.locator(".variable-toolbar")).toBeVisible();
}

// 見出し（h3）でダイアログを特定する
export function dialogByTitle(page: Page, title: string | RegExp) {
  return page.locator(".dialog", {
    has: page.locator("h3", { hasText: title }),
  });
}

// 「ラベル: 入力欄」の行（.dialog-row）から入力欄を取る。ラベルは完全一致
export function field(scope: Locator, label: string) {
  return scope
    .locator(".dialog-row", {
      has: scope.page().locator("label", {
        hasText: new RegExp("^" + escapeRegExp(label) + "$"),
      }),
    })
    .locator("input, select")
    .first();
}

// 変数一覧で、名前の列がちょうど name の行
export function variableRow(page: Page, name: string) {
  return page.locator(".variable-view > table.variable-table > tbody > tr", {
    has: page.locator("td.var-name", {
      hasText: new RegExp("^\\s*(▶|▼)?\\s*" + escapeRegExp(name) + "$"),
    }),
  });
}

export async function createVariable(
  page: Page,
  name: string,
  dataType = "INT",
  // 配列・構造体には、型に合う値を渡す（0 は断られる）。null / undefined は渡せない
  // （Wails のバインディングは、引数が null だと応答を返さない）
  value: unknown = 0,
) {
  return api<{ id: string; name: string }>(
    page,
    "CreateVariable",
    name,
    dataType,
    value,
  );
}

export async function getVariable(page: Page, name: string) {
  const vars = await api<any[]>(page, "GetVariables");
  return (vars || []).find((v) => v.name === name);
}

// Modbus TCP サーバーを追加して起動する（マッピングのメモリエリアを使えるようにする）
export async function addModbusServer(page: Page) {
  await api(page, "AddServer", "modbus-tcp", "");
  const cfg = await api<{ variant: string; settings: Record<string, unknown> }>(
    page,
    "GetServerConfig",
    "modbus-tcp",
  );
  const portKey = Object.keys(cfg.settings).find((k) => /port/i.test(k))!;
  await api(page, "UpdateServerConfig", {
    protocolType: "modbus-tcp",
    variant: cfg.variant,
    settings: { ...cfg.settings, [portKey]: MODBUS_PORT },
  });
  await api(page, "StartServer", "modbus-tcp");
}

// 次に出る alert / confirm を受け取って OK し、メッセージを返す
// answerConfirm は、アプリの確かめるダイアログ（削除の前など。ConfirmDialog.tsx）のボタンを押して、出ていた文を返す。
// ネイティブの confirm は使っていない（#154 U20）
export async function answerConfirm(
  page: Page,
  button: string,
): Promise<string> {
  const dialog = page.locator(".confirm-dialog");
  await expect(dialog).toBeVisible();
  const message = await dialog.locator(".confirm-message").innerText();
  await dialog.getByRole("button", { name: button, exact: true }).click();
  await expect(dialog).toBeHidden();
  return message;
}

export function nextDialogMessage(page: Page): Promise<string> {
  return new Promise<string>((resolve) =>
    page.once("dialog", async (d) => {
      resolve(d.message());
      await d.accept();
    }),
  );
}

// waitDialogReady は、いちばん上のダイアログが Enter を受け付けるようになるまで待つ。
// ダイアログ（FocusTrap）は、開いてから 100ms の Enter を「ダイアログを開いた Enter」として無視し、
// 受け付けるようになると data-enter-ready を付ける（以前は、テストが 150ms 決め打ちで待っていた。#154 MD16）
export async function waitDialogReady(page: Page) {
  await expect(page.locator(".dialog-overlay").last()).toHaveAttribute(
    "data-enter-ready",
    "true",
  );
}

// waitForAnimations は、動いているアニメーション・CSS のトランジション（ドラッグのあとに戻る動き・ホバーの色）が終わるまで待つ
export async function waitForAnimations(page: Page) {
  await page.waitForFunction(() =>
    document.getAnimations().every((a) => a.playState !== "running"),
  );
}

// observeFor は、「起きないこと」（止めたあとに値が変わらない・同じエラーが増えない）を確かめるために、しばらく様子を見る。
// 起きないことは、時間をおかないと確かめられない。状態が変わるのを待つときには使わない（そのときは expect で待つ）
export async function observeFor(page: Page, ms: number) {
  await page.waitForTimeout(ms);
}
