import { test, expect, Page, Locator } from "@playwright/test";
import {
  api,
  openApp,
  resetApp,
  shot,
  escapeRegExp,
  openClient,
  addClientFromDialog,
  openServers,
} from "./helpers";

// OPC UA クライアントの画面の動きを確認する。
// 接続先は、テストで起動した Karakuri 自身の OPC UA サーバー（127.0.0.1:OPCUA_PORT）の公開変数。

// OPC UA の待ち受けポート。普段使う 4840 とぶつからない値にする
const OPCUA_PORT = 48401;
const ENDPOINT = `opc.tcp://127.0.0.1:${OPCUA_PORT}`;

let nodeId = ""; // 公開変数 Counter の NodeId（ns= の番号は起動のたびに決まる）
let counterId = "";

test.beforeEach(async ({ page }) => {
  await openApp(page);
  await resetApp(page);

  await api(page, "AddServer", "opcua", "");
  const cfg = await api<{ settings: Record<string, unknown> }>(
    page,
    "GetServerConfig",
    "opcua",
  );
  await api(page, "UpdateServerConfig", {
    protocolType: "opcua",
    variant: "",
    settings: { ...cfg.settings, host: "127.0.0.1", port: OPCUA_PORT },
  });
  const v = await api<{ id: string }>(
    page,
    "CreateVariable",
    "Counter",
    "INT",
    5,
  );
  counterId = v.id;
  await api(page, "UpdateVariableNodePublishing", v.id, "opcua", {
    protocolType: "opcua",
    enabled: true,
    accessMode: "readwrite",
  });
  await api(page, "StartServer", "opcua");
  const addrs = await api<Record<string, { address: string }>>(
    page,
    "GetNodeAddresses",
    "opcua",
    [v.id],
  );
  nodeId = Object.values(addrs)[0].address;
  expect(nodeId).toMatch(/^ns=\d+;s=Counter$/);
});

test.afterEach(async ({ page }) => {
  await resetApp(page);
});

// 「ラベル」の設定項目（.vscode-setting-item）の入力欄
function setting(scope: Page | Locator, label: string) {
  const page = "page" in scope ? scope.page() : scope;
  return scope
    .locator(".vscode-setting-item", {
      has: page.locator(".vscode-setting-label", {
        hasText: new RegExp("^" + escapeRegExp(label) + "$"),
      }),
    })
    .locator("input, select, textarea")
    .first();
}

// コマンドのダイアログ（組み立て・16 進の入力・送信）
const composer = (page: Page) => page.locator(".client-command-dialog");
const preview = (page: Page) => page.getByTestId("client-preview");
const result = (page: Page) => page.getByTestId("client-result");
const sendButton = (page: Page) =>
  composer(page).getByRole("button", { name: "送信", exact: true });
const valueRow = (page: Page, label: string) =>
  result(page).locator(".client-values tr", {
    has: page.locator("th", {
      hasText: new RegExp("^" + escapeRegExp(label) + "$"),
    }),
  });

// 「新しいコマンド」でダイアログを開く
async function openCommandDialog(page: Page) {
  await page.getByRole("button", { name: "新しいコマンド" }).click();
  await expect(composer(page)).toBeVisible();
}

// 接続先を API で追加し、画面で選ぶ
async function addClient(page: Page) {
  const c = await api<{ id: string }>(page, "AddClient", "opcua", "UA");
  await api(page, "UpdateClient", c.id, "UA", {
    endpointUrl: ENDPOINT,
    timeoutMs: 3000,
  });
  await openClient(page, "UA");
  return c;
}

async function variableValue(page: Page) {
  const vars = await api<{ id: string; value: unknown }[]>(
    page,
    "GetVariables",
  );
  return vars.find((v) => v.id === counterId)?.value;
}

test("プロトコルを選んで接続先を追加し、設定を保存できる（パスワードは隠す）", async ({
  page,
}) => {
  await openServers(page);
  await addClientFromDialog(page, { protocol: "opcua" });
  await expect(page.locator(".server-tab-item.selected")).toContainText(
    "接続先 1",
  );
  await expect(
    page.locator(".server-config-pane-title .server-instance-variant"),
  ).toContainText("クライアント（OPC UA）");
  await expect(setting(page, "エンドポイント URL")).toHaveValue(
    "opc.tcp://127.0.0.1:4840",
  );
  await expect(setting(page, "セキュリティポリシー")).toHaveValue("None");
  await expect(setting(page, "パスワード")).toHaveAttribute("type", "password");

  await setting(page, "エンドポイント URL").fill(ENDPOINT);
  await setting(page, "ユーザー名").fill("operator");
  await setting(page, "パスワード").fill("secret-pass");
  await shot(page, "client-opcua-settings");
  await page.getByRole("button", { name: "保存", exact: true }).click();
  await expect(page.getByText("保存していない変更があります")).toBeHidden();

  const clients = await api<any[]>(page, "GetClients");
  expect(clients).toHaveLength(1);
  expect(clients[0].protocolType).toBe("opcua");
  expect(clients[0].settings.endpointUrl).toBe(ENDPOINT);
  expect(clients[0].settings.password).toBe("secret-pass");

  // 見出しに出す接続先の要約に、パスワードは出さない
  const summary = page.locator(".client-settings-summary");
  await expect(summary).toContainText(ENDPOINT);
  await expect(summary).toContainText("ユーザー名: operator");
  await expect(summary).not.toContainText("secret-pass");
  await expect(summary).not.toContainText("パスワード");

  // 形の違う URL は保存できない
  await setting(page, "エンドポイント URL").fill("127.0.0.1:4840");
  await page.getByRole("button", { name: "保存", exact: true }).click();
  await expect(page.locator(".config-error")).toContainText("opc.tcp://");
});

test("Read・Write・Browse を組み立てて送れる", async ({ page }) => {
  await addClient(page);
  await openCommandDialog(page);

  // Read: 公開変数の値と型が出る
  await setting(composer(page), "NodeId").fill(nodeId);
  await expect(preview(page)).not.toHaveText("");
  await sendButton(page).click();
  await expect(result(page).locator(".client-status")).toHaveText("正常");
  await expect(result(page)).toContainText(`Read ${nodeId} の Value`);
  await expect(valueRow(page, "Value（Int16）")).toContainText("5");
  await expect(page.locator(".server-status-badge")).toHaveText("接続中");
  await shot(page, "client-opcua-read");

  // Write: 変数に入る
  await setting(composer(page), "コマンド").selectOption({
    label: "Write（ノードの値の書き込み）",
  });
  await setting(composer(page), "NodeId").fill(nodeId);
  await setting(composer(page), "値").fill("-42");
  await sendButton(page).click();
  await expect(result(page)).toContainText(`Write ${nodeId} = -42（Int16）`);
  await expect(result(page).locator(".client-status")).toHaveText("正常");
  await expect.poll(() => variableValue(page)).toBe(-42);

  // 型が違う書き込みは、サーバーが断る（例外応答）。接続はそのまま
  await setting(composer(page), "データ型").selectOption("String");
  await sendButton(page).click();
  await expect(result(page).locator(".client-status")).toHaveText("例外応答");
  await expect(result(page).locator(".client-result-error")).toContainText(
    "BadTypeMismatch",
  );
  await expect(page.locator(".server-status-badge")).toHaveText("接続中");

  // 型に入らない値は、組み立ての欄にエラーが出て送れない
  await setting(composer(page), "データ型").selectOption("Int16");
  await setting(composer(page), "値").fill("70000");
  await expect(composer(page).locator(".client-build-error")).toContainText(
    "Int16",
  );
  await expect(sendButton(page)).toBeDisabled();

  // Browse: 公開変数のフォルダの下に変数が出る
  await setting(composer(page), "コマンド").selectOption({
    label: "Browse（子ノードの一覧）",
  });
  await setting(composer(page), "NodeId").fill(
    nodeId.replace(";s=Counter", ";s=PLCVariables"),
  );
  await sendButton(page).click();
  await expect(result(page).locator(".client-status")).toHaveText("正常");
  await expect(valueRow(page, "Counter")).toContainText(
    `${nodeId}（Variable）`,
  );
  await shot(page, "client-opcua-browse");
});

test("複数のノードをまとめて読み書きできる", async ({ page }) => {
  const label = await api<{ id: string }>(
    page,
    "CreateVariable",
    "Label",
    "STRING[10]",
    "abc",
  );
  await api(page, "UpdateVariableNodePublishing", label.id, "opcua", {
    protocolType: "opcua",
    enabled: true,
    accessMode: "readwrite",
  });
  const labelNode = nodeId.replace(";s=Counter", ";s=Label");
  await addClient(page);
  await openCommandDialog(page);

  // Read: NodeId を 1 行に 1 つ入れる
  await setting(composer(page), "NodeId").fill(`${nodeId}\n${labelNode}`);
  await sendButton(page).click();
  await expect(result(page).locator(".client-status")).toHaveText("正常");
  await expect(result(page)).toContainText(
    `Read 2 ノード（${nodeId}、${labelNode}）`,
  );
  await expect(valueRow(page, `${nodeId} Value（Int16）`)).toContainText("5");
  await expect(valueRow(page, `${labelNode} Value（String）`)).toContainText(
    "abc",
  );
  await shot(page, "client-opcua-read-multi");

  // Write: 「NodeId := 値」を 1 行に 1 つ。型の違うノードは行に型を書く
  await setting(composer(page), "コマンド").selectOption({
    label: "Write（複数のノードへの書き込み）",
  });
  await setting(composer(page), "書き込む内容").fill(
    `${nodeId} := 21\n${labelNode} : String := hello`,
  );
  await sendButton(page).click();
  await expect(result(page).locator(".client-status")).toHaveText("正常");
  await expect(valueRow(page, labelNode)).toContainText("Good");
  await expect.poll(() => variableValue(page)).toBe(21);
  const vars = await api<{ id: string; value: unknown }[]>(
    page,
    "GetVariables",
  );
  expect(vars.find((v) => v.id === label.id)?.value).toBe("hello");
  await shot(page, "client-opcua-write-multi");

  // 読めない行は、行の番号つきで組み立ての欄に出る
  await setting(composer(page), "書き込む内容").fill(
    `${nodeId} := 21\n${labelNode} = x`,
  );
  await expect(composer(page).locator(".client-build-error")).toContainText(
    "2 行目",
  );
  await expect(sendButton(page)).toBeDisabled();
});

test("16 進で入れる欄に OPC UA の説明が出て、組み立てた内容を送れる", async ({
  page,
}) => {
  await addClient(page);
  await openCommandDialog(page);
  await setting(composer(page), "NodeId").fill(nodeId);
  await expect(preview(page)).not.toHaveText("");
  await composer(page).getByRole("button", { name: "16 進で編集" }).click();
  await expect(
    composer(page).locator(".vscode-setting-description").first(),
  ).toContainText("サービスのリクエスト本体");
  await sendButton(page).click();
  await expect(result(page).locator(".client-status")).toHaveText("正常");
  await expect(valueRow(page, "Value（Int16）")).toContainText("5");

  // リクエストとして読めないバイト列は、送らずにエラーにする
  await composer(page).getByLabel("送るリクエスト（16 進）").fill("01 02 03");
  await sendButton(page).click();
  await expect(result(page).locator(".client-status")).toHaveText("エラー");
  await expect(result(page)).toContainText("解釈できないリクエスト");
});

test("ポーリングで値を追う（表示形式の選択は出さない）", async ({ page }) => {
  const c = await addClient(page);
  await api(page, "SetClientPollInterval", c.id, 100);
  await page.locator(".sub-tab-button", { hasText: "ポーリング" }).click();
  const view = page.locator(".client-polling");
  await expect(view).toBeVisible();

  // 読み取りのコマンドだけ選べる
  await expect(
    view.getByLabel("読み取りのコマンド").locator("option"),
  ).toHaveText(["Read（ノードの読み取り）"]);
  await setting(view, "NodeId").fill(nodeId);
  await view.getByRole("button", { name: "項目を追加" }).click();
  const item = page.getByTestId("client-poll-item");
  await expect(item).toHaveCount(1);
  await expect(item).toContainText(`Read ${nodeId} の Value`);
  // 値は型付きなので、10 進・16 進の表示形式は選ばせない
  await expect(item.getByLabel("表示形式")).toHaveCount(0);

  await view.getByRole("button", { name: "開始" }).click();
  await expect(item.locator(".client-status")).toHaveText("正常");
  await expect(item.locator(".client-poll-value-text")).toHaveText("5");
  await api(page, "UpdateVariableValue", counterId, 123);
  await expect(item.locator(".client-poll-value-text")).toHaveText("123");
  await shot(page, "client-opcua-polling");
  await view.getByRole("button", { name: "停止" }).click();
});

test("サブスクリプションで値の変化が届く（配列・多次元配列は要素ごとに出る）", async ({
  page,
}) => {
  // 配列と多次元配列の変数も公開する
  const extra: Record<string, { id: string }> = {};
  const arrays: [string, string, unknown][] = [
    ["Values", "ARRAY[0..2] OF INT", [0, 0, 0]],
    [
      "Grid",
      "ARRAY[0..1, 0..1] OF INT",
      [
        [0, 0],
        [0, 0],
      ],
    ],
  ];
  for (const [name, type, initial] of arrays) {
    extra[name] = await api<{ id: string }>(
      page,
      "CreateVariable",
      name,
      type,
      initial,
    );
    await api(page, "UpdateVariableNodePublishing", extra[name].id, "opcua", {
      protocolType: "opcua",
      enabled: true,
      accessMode: "readwrite",
    });
  }
  const valuesNode = nodeId.replace(";s=Counter", ";s=Values");
  const gridNode = nodeId.replace(";s=Counter", ";s=Grid");

  const c = await addClient(page);
  await api(page, "SetClientSubscriptionInterval", c.id, 100);
  await page
    .locator(".sub-tab-button", { hasText: "サブスクリプション" })
    .click();
  const view = page.locator(".client-subscription");
  await expect(view).toBeVisible();
  await expect(view.getByLabel("通知の間隔（ms）")).toHaveValue("100");
  // 監視項目がなければ始められない
  await expect(view.getByRole("button", { name: "開始" })).toBeDisabled();

  // NodeId を 1 行に 1 つ入れると、行の数だけ監視項目ができる
  await setting(view, "NodeId").fill(
    `${nodeId}\n${valuesNode}\n${gridNode}\n${nodeId.replace(";s=Counter", ";s=NoSuchNode")}`,
  );
  await view.getByRole("button", { name: "項目を追加" }).click();
  const items = page.getByTestId("client-subscription-item");
  await expect(items).toHaveCount(4);
  await expect(setting(view, "NodeId")).toHaveValue("");
  await expect(items.nth(0)).toContainText("停止中");

  // 読めない NodeId は追加できない
  await setting(view, "NodeId").fill("Motor1");
  await view.getByRole("button", { name: "項目を追加" }).click();
  await expect(view.locator(".config-error")).toContainText("NodeId");
  await expect(items).toHaveCount(4);

  // 始めると、いまの値が届く
  await view.getByRole("button", { name: "開始" }).click();
  await expect(page.getByTestId("client-subscription-state")).toHaveText(
    "監視中",
  );
  const value = (i: number, label: string) =>
    items
      .nth(i)
      .locator(".client-poll-value", {
        has: page.locator(".client-poll-value-label", {
          hasText: new RegExp("^" + escapeRegExp(label) + "$"),
        }),
      })
      .locator(".client-poll-value-text");
  await expect(value(0, "Value（Int16）")).toHaveText("5");
  await expect(value(1, "Value")).toHaveText("Int16 の配列（3 個）");
  await expect(value(1, "[2]")).toHaveText("0");
  await expect(value(2, "Value")).toHaveText("Int16 の配列（2 × 2）");
  await expect(value(2, "[1][0]")).toHaveText("0");
  // サーバーにないノードは、その項目だけ理由を出す
  await expect(items.nth(3).locator(".client-status")).toHaveText("例外応答");
  await expect(items.nth(3)).toContainText("BadNodeIdUnknown");
  await expect(
    page.locator(".client-tab-item .client-polling-badge"),
  ).toHaveText("監視中");
  await expect(
    page.locator(".sub-tab-button", { hasText: "サブスクリプション" }),
  ).toContainText("（監視中）");

  // 変数を変えると、変わった値が届く
  await api(page, "UpdateVariableValue", counterId, 77);
  await api(page, "UpdateVariableFieldValue", extra.Values.id, "[2]", 30);
  await api(page, "UpdateVariableFieldValue", extra.Grid.id, "[1][0]", 40);
  await expect(value(0, "Value（Int16）")).toHaveText("77");
  await expect(value(1, "[2]")).toHaveText("30");
  await expect(value(2, "[1][0]")).toHaveText("40");
  await shot(page, "client-opcua-subscription");

  // サーバーを止めると「つながっていません」になり、届いていた値は薄く残る。起動し直すと戻る
  await api(page, "StopServer", "opcua");
  await expect(page.getByTestId("client-subscription-state")).toHaveText(
    "つながっていません",
  );
  await expect(items.nth(0).locator(".client-poll-values")).toHaveClass(
    /stale/,
  );
  await expect(value(0, "Value（Int16）")).toHaveText("77");
  await api(page, "UpdateVariableValue", counterId, 88);
  await api(page, "StartServer", "opcua");
  await expect(page.getByTestId("client-subscription-state")).toHaveText(
    "監視中",
    { timeout: 20000 },
  );
  await expect(value(0, "Value（Int16）")).toHaveText("88");

  // 項目を消しても、残りの項目の監視は続く
  await items.nth(3).getByLabel("監視項目を削除").click();
  await expect(items).toHaveCount(3);
  await api(page, "UpdateVariableValue", counterId, 99);
  await expect(value(0, "Value（Int16）")).toHaveText("99");

  await view.getByRole("button", { name: "停止" }).click();
  await expect(page.getByTestId("client-subscription-state")).toHaveCount(0);
  await expect(
    page.locator(".client-tab-item .client-polling-badge"),
  ).toHaveCount(0);
});

test("サブスクリプションのタブは、対応するプロトコルの接続先だけに出る", async ({
  page,
}) => {
  await addClient(page);
  await api(page, "AddClient", "modbus-tcp", "MB");
  await page
    .locator(".sub-tab-button", { hasText: "サブスクリプション" })
    .click();
  await expect(page.locator(".client-subscription")).toBeVisible();

  // Modbus の接続先に切り替えると、タブがなく、コマンドのタブを出す
  await page.locator(".client-tab-item", { hasText: "MB" }).click();
  await expect(page.locator(".server-config-pane-name")).toHaveText("MB");
  await expect(
    page.locator(".sub-tab-button", { hasText: "サブスクリプション" }),
  ).toHaveCount(0);
  await expect(
    page.locator(".sub-tab-button.active", { hasText: "コマンド" }),
  ).toBeVisible();

  // OPC UA の接続先に戻ると、選んでいたタブに戻る
  await page.locator(".client-tab-item", { hasText: "UA" }).click();
  await expect(page.locator(".client-subscription")).toBeVisible();
});

// ----- ノードをツリーから選ぶ（参照のダイアログ） -----

const browseDialog = (page: Page) => page.locator(".client-browse-dialog");
const browseRow = (page: Page, address: string) =>
  browseDialog(page).locator(
    `[data-testid="client-browse-row"][data-address="${address}"]`,
  );

// 公開変数 Label（STRING）を足す。NodeId を返す
async function publishLabel(page: Page) {
  const label = await api<{ id: string }>(
    page,
    "CreateVariable",
    "Label",
    "STRING[10]",
    "abc",
  );
  await api(page, "UpdateVariableNodePublishing", label.id, "opcua", {
    protocolType: "opcua",
    enabled: true,
    accessMode: "readwrite",
  });
  return nodeId.replace(";s=Counter", ";s=Label");
}

// scope の中の「NodeId を参照」などのボタンで参照のダイアログを開き、公開変数のフォルダを開く
async function openBrowse(page: Page, scope: Locator, label: string) {
  await scope.getByRole("button", { name: `${label} を参照` }).click();
  await expect(browseDialog(page)).toBeVisible();
  const folder = nodeId.replace(";s=Counter", ";s=PLCVariables");
  await expect(browseRow(page, folder)).toBeVisible();
  await browseRow(page, folder)
    .getByRole("button", { name: "PLCVariables を開く" })
    .click();
  await expect(browseRow(page, nodeId)).toBeVisible();
}

test("Read の NodeId をツリーから選んで追加できる", async ({ page }) => {
  const labelNode = await publishLabel(page);
  await addClient(page);
  await openCommandDialog(page);
  await setting(composer(page), "NodeId").fill("");
  await openBrowse(page, composer(page), "NodeId");

  // フォルダは選べない（チェックがない）。変数には型が出る
  const folder = nodeId.replace(";s=Counter", ";s=PLCVariables");
  await expect(browseRow(page, folder).locator("input")).toHaveCount(0);
  await expect(browseRow(page, nodeId)).toContainText("Int16");
  await expect(browseRow(page, labelNode)).toContainText("String");
  await expect(
    browseDialog(page).getByRole("button", { name: "追加" }),
  ).toBeDisabled();

  await browseRow(page, nodeId).getByRole("checkbox").check();
  await browseRow(page, labelNode).click(); // 行のクリックでも選べる
  await expect(browseDialog(page)).toContainText("2 個を選択中");
  await shot(page, "client-opcua-browse-dialog");
  await browseDialog(page).getByRole("button", { name: "追加" }).click();
  await expect(browseDialog(page)).toBeHidden();
  await expect(setting(composer(page), "NodeId")).toHaveValue(
    `${nodeId}\n${labelNode}`,
  );

  // もう一度選んでも、同じ行は足さない
  await openBrowse(page, composer(page), "NodeId");
  await browseRow(page, nodeId).getByRole("checkbox").check();
  await browseDialog(page).getByRole("button", { name: "追加" }).click();
  await expect(setting(composer(page), "NodeId")).toHaveValue(
    `${nodeId}\n${labelNode}`,
  );

  await sendButton(page).click();
  await expect(result(page).locator(".client-status")).toHaveText("正常");
  await expect(valueRow(page, `${labelNode} Value（String）`)).toContainText(
    "abc",
  );
});

test("Write はノードを選ぶと、データ型も入る。Esc は参照のダイアログだけを閉じる", async ({
  page,
}) => {
  const labelNode = await publishLabel(page);
  await addClient(page);
  await openCommandDialog(page);
  await setting(composer(page), "コマンド").selectOption({
    label: "Write（ノードの値の書き込み）",
  });

  // 行を選んで「選択」
  await openBrowse(page, composer(page), "NodeId");
  await browseRow(page, labelNode).click();
  await browseDialog(page).getByRole("button", { name: "選択" }).click();
  await expect(setting(composer(page), "NodeId")).toHaveValue(labelNode);
  await expect(setting(composer(page), "データ型")).toHaveValue("String");

  // ダブルクリックで決める
  await openBrowse(page, composer(page), "NodeId");
  await browseRow(page, nodeId).dblclick();
  await expect(browseDialog(page)).toBeHidden();
  await expect(setting(composer(page), "NodeId")).toHaveValue(nodeId);
  await expect(setting(composer(page), "データ型")).toHaveValue("Int16");
  await expect(setting(composer(page), "スカラー / 配列")).toHaveValue(
    "scalar",
  );
  await setting(composer(page), "値").fill("64");
  await sendButton(page).click();
  await expect(result(page).locator(".client-status")).toHaveText("正常");
  await expect.poll(() => variableValue(page)).toBe(64);

  // Esc は参照のダイアログだけを閉じる（コマンドのダイアログは残る）
  await openBrowse(page, composer(page), "NodeId");
  await page.keyboard.press("Escape");
  await expect(browseDialog(page)).toBeHidden();
  await expect(composer(page)).toBeVisible();

  // Write（複数のノード）は「NodeId : 型 := 」の行が入るので、値だけ書けばよい
  await setting(composer(page), "コマンド").selectOption({
    label: "Write（複数のノードへの書き込み）",
  });
  await openBrowse(page, composer(page), "書き込む内容");
  await browseRow(page, nodeId).getByRole("checkbox").check();
  await browseRow(page, labelNode).getByRole("checkbox").check();
  await browseDialog(page).getByRole("button", { name: "追加" }).click();
  const items = setting(composer(page), "書き込む内容");
  await expect(items).toHaveValue(
    `${nodeId} : Int16 := \n${labelNode} : String := `,
  );
  await items.fill(`${nodeId} : Int16 := 65\n${labelNode} : String := xyz`);
  await sendButton(page).click();
  await expect(result(page).locator(".client-status")).toHaveText("正常");
  await expect.poll(() => variableValue(page)).toBe(65);
});

test("参照のツリーは、名前を押して開き、矢印キーで動いて Enter で選べる（#154 U16）", async ({
  page,
}) => {
  await addClient(page);
  await openCommandDialog(page);
  await setting(composer(page), "コマンド").selectOption({
    label: "Write（ノードの値の書き込み）",
  });
  await setting(composer(page), "NodeId").fill("");
  await composer(page).getByRole("button", { name: "NodeId を参照" }).click();
  const folder = nodeId.replace(";s=Counter", ";s=PLCVariables");
  await expect(browseRow(page, folder)).toBeVisible();

  // フォルダ（選べない行）は、名前を押せば開く。もう一度押せば閉じる
  await browseRow(page, folder).locator(".client-browse-name").click();
  await expect(browseRow(page, nodeId)).toBeVisible();
  await browseRow(page, folder).locator(".client-browse-name").click();
  await expect(browseRow(page, nodeId)).toBeHidden();

  // ツリーにフォーカスを置いて、→ で開き、もう一度 → で最初の子へ。← で親へ、← で閉じる
  const tree = browseDialog(page).getByTestId("client-browse-tree");
  await tree.focus();
  await expect(browseRow(page, folder)).toHaveClass(/cursor/);
  await page.keyboard.press("ArrowRight");
  await expect(browseRow(page, nodeId)).toBeVisible();
  await page.keyboard.press("ArrowRight");
  await expect(browseRow(page, nodeId)).toHaveClass(/cursor/);
  // 1 つだけ選ぶ欄では、動いた先が選ばれる
  await expect(browseRow(page, nodeId)).toHaveClass(/selected/);
  await page.keyboard.press("ArrowLeft");
  await expect(browseRow(page, folder)).toHaveClass(/cursor/);
  await page.keyboard.press("ArrowLeft");
  await expect(browseRow(page, nodeId)).toBeHidden();
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowDown");
  await expect(browseRow(page, nodeId)).toHaveClass(/cursor/);
  await shot(page, "client-opcua-browse-keyboard");

  // Enter で選ぶ（コマンドのダイアログは送らない）
  await page.keyboard.press("Enter");
  await expect(browseDialog(page)).toBeHidden();
  await expect(setting(composer(page), "NodeId")).toHaveValue(nodeId);
  await expect(setting(composer(page), "データ型")).toHaveValue("Int16");
  await expect(result(page)).toHaveCount(0);
});

test("Browse の欄はフォルダも選べる。サブスクリプションの監視項目もツリーから足せる", async ({
  page,
}) => {
  await addClient(page);
  await openCommandDialog(page);
  await setting(composer(page), "コマンド").selectOption({
    label: "Browse（子ノードの一覧）",
  });
  await composer(page).getByRole("button", { name: "NodeId を参照" }).click();
  const folder = nodeId.replace(";s=Counter", ";s=PLCVariables");
  await browseRow(page, folder).click();
  await browseDialog(page).getByRole("button", { name: "選択" }).click();
  await expect(setting(composer(page), "NodeId")).toHaveValue(folder);
  await composer(page)
    .getByRole("button", { name: "閉じる", exact: true })
    .click();

  await page
    .locator(".sub-tab-button", { hasText: "サブスクリプション" })
    .click();
  const view = page.locator(".client-subscription");
  await openBrowse(page, view, "NodeId");
  await browseRow(page, nodeId).getByRole("checkbox").check();
  await browseDialog(page).getByRole("button", { name: "追加" }).click();
  await expect(setting(view, "NodeId")).toHaveValue(nodeId);
  await view.getByRole("button", { name: "項目を追加" }).click();
  await expect(page.getByTestId("client-subscription-item")).toHaveCount(1);
  await expect(page.getByTestId("client-subscription-item")).toContainText(
    nodeId,
  );
});

test("参照のダイアログは、つながらないときに理由を出し、再読み込みできる", async ({
  page,
}) => {
  const c = await addClient(page);
  await api(page, "UpdateClient", c.id, "UA", {
    endpointUrl: ENDPOINT,
    timeoutMs: 1000,
  });
  await api(page, "StopServer", "opcua");
  await openCommandDialog(page);
  await composer(page).getByRole("button", { name: "NodeId を参照" }).click();
  await expect(
    browseDialog(page).locator(".client-browse-error"),
  ).toContainText("接続できませんでした");

  await api(page, "StartServer", "opcua");
  await browseDialog(page).getByRole("button", { name: "再読み込み" }).click();
  await expect(browseRow(page, "i=2253")).toContainText("Server");

  // Modbus の接続先には、参照のボタンは出ない
  await browseDialog(page).getByRole("button", { name: "キャンセル" }).click();
  await composer(page)
    .getByRole("button", { name: "閉じる", exact: true })
    .click();
  await api(page, "AddClient", "modbus-tcp", "MB");
  await page.locator(".client-tab-item", { hasText: "MB" }).click();
  await openCommandDialog(page);
  await expect(
    composer(page).getByRole("button", { name: /を参照$/ }),
  ).toHaveCount(0);
});
