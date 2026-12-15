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
