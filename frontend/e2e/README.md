# 画面の確認用テスト（Playwright）

`task dev`（`wails dev`）が立てる開発用サーバー（`http://localhost:34115`）をブラウザで開き、画面を操作して確認します。ブラウザから開いても Go 側の API とプロトコルの実装につながるので、アプリと同じ動作を確認できます。

## 準備（初回のみ）

```bash
cd frontend
npm install
npx playwright install chromium   # Playwright 用の Chromium（インストール済みなら何もしない）
```

Playwright のバージョンは固定しています（`package.json`）。バージョンを上げると、対応する Chromium のダウンロードが必要になります。

## 実行

1. 開発サーバーを起動する（別のターミナル）。設定フォルダは一時フォルダに向ける。

   ```powershell
   $env:KARAKURI_CONFIG_DIR = "$env:TEMP\karakuri-e2e-config"
   $env:KARAKURI_WEBVIEW2_PATH = 'D:\tools\WebView2-156'   # 必要な PC のみ（CLAUDE.md 参照）
   task dev
   ```

2. テストを実行する。

   ```bash
   task e2e                      # 全部
   task e2e -- node-publishing   # ファイル名で絞る
   task e2e -- --headed          # ブラウザを表示して実行
   ```

### 作業用の開発サーバーを動かしたまま、テストを流すとき

テストは、つないだ先のアプリの状態を消します。作業に使っている開発サーバー（`task dev`、ポート 34115）には流さず、テスト用の開発サーバーを別のポートで起動して、そちらにつなぎます。

```powershell
# テスト用の開発サーバー（別のターミナル）
$env:KARAKURI_CONFIG_DIR = "$env:TEMP\karakuri-e2e-config"
wails dev -devserver localhost:34116

# テスト
$env:KARAKURI_DEV_URL = 'http://localhost:34116'
task e2e
```

- スクリーンショットは `e2e/.screenshots/`、失敗時の記録は `e2e/.results/` に出ます（どちらも git には入れません）。
- 開発サーバーの URL を変える場合は、環境変数 `KARAKURI_DEV_URL` で指定します。

### README のスクリーンショットを撮り直す

`docs/screenshot.png`（README に載せているもの）は、`readme-screenshot.spec.ts` が撮る。ふだんのテストでは実行されない（スキップになる）。撮り直すときだけ、環境変数を付けて実行する。

```powershell
$env:README_SCREENSHOT = '1'
task e2e -- readme-screenshot
```

画面に出るバージョン（`APP_VERSION`）が写るので、リリースのときは、バージョンを上げてから撮る。

## CI

Pull Request と main への push で、CI（`.github/workflows/ci.yml` の e2e のジョブ）が全部のテストを流す。Windows の実行環境で `wails dev` を起動し（設定フォルダは一時フォルダ）、ポート 34115 が応答したらテストを始める。

- CI では、失敗したテストを Pull Request の画面に注釈で出し、操作の記録（トレース）を `e2e/.results` に残す（`playwright.config.ts` が環境変数 `CI` を見る）
- 失敗したときは、実行結果のページの Artifacts の `e2e-results`（スクリーンショット・トレース・開発サーバーのログ）を見る。トレースは `npx playwright show-trace <zip>` で開ける

### 見た目の比較（`visual.spec.ts`）

主な画面を撮り、基準の画像（`e2e/__screenshots__/`）と比べる（`toHaveScreenshot`。0.1% までの違いは許す）。**CI だけで流す**（環境変数 `KARAKURI_VISUAL=1` のときだけ。手元ではスキップ）。手元の PC は CI の実行環境とフォントと描画が違い、同じ画面でも画像が一致しないため。基準の画像も CI で作る（手元で撮ったものを置かない）。

- 画面を変えて見た目が変わると、CI の e2e が落ちる。Artifacts の `e2e-results` の `.results` に、今回の画像（`-actual`）と違い（`-diff`）が入っている
- 変わったのが意図どおりなら、基準を作り直す:
  1. 変えたブランチを push する
  2. Actions の「見た目の基準を作り直す」（`.github/workflows/visual-baseline.yml`）を、そのブランチを選んで流す
  3. Artifacts の `visual-baseline` を取り出し、画像を見て確かめてから `e2e/__screenshots__/` に上書きしてコミットする
- 撮る画面を足したときは、基準がないので、CI が今回の画像を `e2e/__screenshots__/` に書いて落ちる。Artifacts の `e2e-results` の `__screenshots__` を取り出して置く（上の手順で撮ってもよい）
- 時刻など、撮るたびに変わるもの（見出しの最後のログ）は `mask` で隠す。撮る前にマウスを左上に動かし、フォーカスを外す（`snap()`）

### アクセシビリティ・小さい画面・値の入力（#158）

- `a11y.spec.ts`: ページ・タブ・ダイアログごとに axe-core（`@axe-core/playwright`。WCAG 2.1 の A と AA）を流し、違反がないことを確かめる。ダイアログと右クリックメニューが Esc で閉じることも確かめる。画面やダイアログを足したら、ここにも足す
- `small-window.spec.ts`: 幅 1024・高さ 700 で、どの画面・ダイアログも横にはみ出さない（右端がウィンドウを超える要素・横にスクロールする箱がない）
- `value-input.spec.ts`: 変数の追加の初期値と値の編集で、同じ入力（`-5`・`0x10`・`1.7`・`abc`・型の端・LINT の 2^53+1）を同じように読み、読めない入力は書かずに理由を出す

## 注意

- **テストはアプリの状態を消します。** 各テストの前後で、サーバー・変数・構造体型・モニタリング項目・スクリプトをすべて削除します（`resetApp()`）。作業中のプロジェクトを開いたアプリに対して実行しないでください。設定フォルダを差し替えていないアプリにつなぐと、本物の設定ファイル（モニタリング項目など）も書き換わります。
- テストは実際にポートを開きます（OPC UA: 48401、Modbus TCP: 15020 / 15021）。サーバー画面のテストは、OPC UA を既定のポート（4840）でも起動します。OPC UA クライアントのテスト（`client-opcua.spec.ts`）は、48401 で起動した自分の OPC UA サーバーにつなぎます。
- アプリは 1 つなので、テストは並列に実行しません（`workers: 1`）。
- **Go 側（ホスト）のコードを変更したら、開発サーバーを起動し直す。** 起動中の開発サーバーは、Go のコードを変更しても作り直されないことがある（`Karakuri-dev.exe` の起動時刻で確認できる）。画面（`frontend/src`）の変更はすぐ反映される。
- 確認できないもの: アプリのウィンドウ固有の挙動（WebView2 の描画、ネイティブのファイル選択ダイアログ）、UaExpert などの外部クライアントでの表示。

## 書き方

- データの準備と後片付けは Go 側の API を直接呼ぶ（`helpers.ts` の `api(page, "CreateVariable", ...)`）。確認したい操作だけを画面で行う。
- 見た目を残したいところで `shot(page, "名前")` を呼ぶ。
- `alert()` は `page.once("dialog", ...)` で受け取る（受け取らないとテストが止まる）。
- ダイアログを開いた直後に入力しない。開いたあとで初期値が入るダイアログ（モニタリング項目の追加など）は、初期値が表示されるのを待ってから入力する。
- 開発サーバーは React の StrictMode で動くため、マウント時の処理が 2 回走る。フォーカスの動きなど、本番ビルドと違うことがある。
