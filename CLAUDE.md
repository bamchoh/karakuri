# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Rules

- Always respond in Japanese (日本語で応答すること)

## Project Overview

このプロジェクトは PLC シミュレーター です。Modbus（TCP/RTU/ASCII）・OPC UA・FINS（オムロン。Ethernet と Host Link）・SLMP（三菱電機）・MC プロトコル（三菱電機。シリアルの 4C フレーム）をサポートしています。

### 主な機能

- **マルチプロトコル対応**: Modbus TCP / Modbus RTU / Modbus ASCII / OPC UA / FINS / FINS（Host Link）/ SLMP / MC プロトコル（シリアル）を個別のサーバーとして起動可能
- **複数サーバー同時実行**: 異なるプロトコル（例: Modbus TCP + OPC UA）を同時に起動可能。各サーバーは独立したメモリ空間を持つ
- **変数管理**: IEC 61131-3準拠のデータ型（スカラー、配列、構造体、STRING[n]）をサポート。OPC UA でノードとして公開可能
- **スクリプト機能**: JavaScriptで周期処理を記述。変数は `vars.名前` で読み書きする。const/let対応（IIFE wrapping）、結果とエラーはコンソールに表示
- **レジスタ操作**: GUIからメモリエリアの値を直接操作可能
- **モニタリング**: 任意のレジスタをリアルタイム監視・書き込み（ドラッグ&ドロップ並べ替え対応）
- **プロトコルマッピング**: 変数を複数プロトコルのメモリアドレスにマッピング可能
- **アプリ全体のログ**: サーバーの起動・停止、クライアントの通信エラーなどを、どのページからも画面の下の欄で見られる
- **REST HTTP API**: アプリをネットワーク経由で外部から操作可能（デフォルトポート 8765）。サーバー管理・レジスタ読み書き（複数ワード・ビットの一括書き込み）・変数（名前での読み書き・フィールド・マッピング・構造体型）・クライアント（送信・保存したコマンド・ポーリング・サブスクリプション）・プロジェクトエクスポート/インポートに対応。仕様は `GET /api/openapi.json`
- **クライアント機能**: Karakuri から外部の機器（Modbus TCP・Modbus RTU・Modbus ASCII・OPC UA・FINS・FINS（Host Link）・SLMP・MC プロトコル（シリアル）のサーバー）につないで、コマンドを送る。コマンド（Modbus はファンクションコード、OPC UA は Read / Write / Browse）を選んで組み立てる方式と、16 進（Modbus は PDU、OPC UA はサービスのリクエスト本体）で直接入れる方式がある。送受信のバイト列・応答の解釈・履歴を表示する。読み取り項目を周期的に読むポーリングもできる。OPC UA は、サブスクリプション（値が変わったときに機器の側から知らせが届く）にも対応する。変数を接続先のアドレスにマッピングすると、ポーリング中に変数と同期する（通信エラー・書き込み未反映の状態を表示。Modbus TCP・Modbus RTU・Modbus ASCII・FINS・FINS（Host Link）・SLMP・MC プロトコル（シリアル））

## Build and Development Commands

```bash
# 開発モード（画面はホットリロード。Go 側を変更したら起動し直す）
task dev

# プロダクションビルド（build/bin に exe を 1 つ作る）
task build

# 全テスト実行（Go のテストと、画面の単体テスト）。frontend/dist がなければ、先に画面をビルドする
task test

# 画面の単体テスト（Vitest）だけ。開発サーバーは要らない
task test-frontend

# 画面の確認用テスト（Playwright）。先に task dev で開発サーバーを起動しておく
task e2e

# ビルド成果物を削除
task clean

# Goバインディングの再生成
wails generate module

# フロントエンドのみビルド
cd frontend && npm run build

# 画面のコードを整形する（Prettier）。検査だけなら npm run format:check
cd frontend && npm run format

# Goコードのビルド確認
go build ./...
```

タスクランナーは [go-task](https://taskfile.dev/) を使用。`Taskfile.yaml` に定義。

- `main.go` は `frontend/dist` を埋め込む（`//go:embed all:frontend/dist`）。`frontend/dist` は git に入っていないので、取得したばかりのリポジトリでは `go test ./...` がコンパイルで失敗する。`task test` は、`frontend/dist/index.html` がなければ先に `task frontend-dist`（`npm ci` と `npm run build`）を流す（#154 MD10）

### CI（GitHub Actions）

`.github/workflows/ci.yml` が、Pull Request と main への push のたびに実行する。

- **ビルドとテスト（Windows）**: 画面のコードの整形の検査（`npm run format:check`）、画面の型検査とビルド（`npm run build`）、画面の単体テスト（`npm run test:coverage`）、`go vet ./...`、`go test ./...`（`-coverpkg=./internal/...` でカバレッジを取る）
  - **カバレッジは報告するだけ**（合否には使わない。#157）: Go はパッケージごとの割合と、テストで一度も通らない関数を、画面は純粋な関数のファイルごとの割合を、実行のページの要約（Summary）に書く。どの行を通っていないかは Artifacts の `coverage`（`coverage.html` と `frontend/coverage`）。Go の要約は `.github/scripts/go-coverage-summary.sh`（`-coverpkg` で重なって入るブロックをまとめ、テスト用のフェイク `protocoltest` は数えない）
- **整形と競合検出（Linux）**: `gofmt -l .`、`go test -race ./internal/...`
  - 開発 PC には C コンパイラがなく `go test -race` を実行できないので、データ競合は CI で見つける
  - Windows の実行環境は改行を CRLF に変えるため、`gofmt` の検査は Linux で行う
  - アプリ本体（`main.go` / `app.go`）は Wails が Linux 用のライブラリを必要とするので、Linux では `internal` だけを対象にする
- **画面のコード（`frontend/`）は Prettier で整形する**。画面のコードを変更したら `npm run format` を実行する（整形されていないと CI が落ちる）
  - 設定は `frontend/.prettierrc.json`（改行コードは、ファイルのものをそのまま使う）。自動生成される `wailsjs/` などは `frontend/.prettierignore` で対象から外している
- **画面の確認用テスト（Windows）**: 開発サーバー（`wails dev`。設定フォルダは一時フォルダ）を起動して、Playwright のテストを全部流す（5 分ほど。e2e のジョブ）。失敗したときの記録（スクリーンショット・トレース・開発サーバーのログ）は Artifacts の `e2e-results`、テストが撮ったスクリーンショットは `e2e-screenshots`
  - 実機のシリアルのテスト（`KARAKURI_SERIAL_PAIR`）と README のスクリーンショット（`README_SCREENSHOT`）は飛ばす
  - 開発サーバーの起動とテストは `.github/scripts/run-e2e.ps1`（引数は playwright test に渡す）
  - **見た目の比較**（`visual.spec.ts`。#158）は CI だけで流す（`KARAKURI_VISUAL=1`）。基準の画像（`frontend/e2e/__screenshots__`）は CI の実行環境で撮ったものだけを置く（手元の PC はフォントと描画が違い、一致しない）。見た目を変えたら、Actions の「見た目の基準を作り直す」（`visual-baseline.yml`）をそのブランチで流し、Artifacts の画像を確かめてから置く（手順は `frontend/e2e/README.md`）
  - 画面を変更したら、手元でも該当するテストを `task e2e` で流す（CI を待たずに確かめるため）

### 画面の単体テスト（Vitest）

`frontend/src/**/*.test.ts` に、state に依存しない純粋な関数の単体テストがある（`npm test`。開発サーバーなしで走り、CI でも実行する）。

- **画面の操作の失敗は、画面に出す**（`console.error` だけにしない。#154 MD7）: ダイアログの中の操作はダイアログの中（`.error-message`）に、一覧の操作は一覧の上に出す。周期的な読み直しの失敗だけは console に出す（次の周期で読み直すため。毎秒出すと画面が埋まる）
- 対象: `utils/keyboard.ts`（一覧の行を Enter / Space で選ぶ）、`utils/browseTree.ts`（参照のツリーの見えている行と、矢印キーで動く先）、`utils/address.ts`（アドレスの表示と入力の変換・範囲の検査・マッピング先のエリアの決め方）、`utils/register.ts`（ワードの結合・分解・書式）、`components/registerList.ts`（行の組み立て・選択の移動）、`utils/windowTitle.ts`（タイトルバーの文字）、`utils/rows.ts`（行を足せる表の行の追加・削除・更新）、`utils/certificates.ts`（証明書の一覧の分け方・書式）、`utils/watch.ts`（下の帯のモニタリングの入力の読み方・候補の絞り込み・畳んだ行の隠し方）、`utils/structForm.ts`（構造体型のダイアログの行と型の文字列の変換・検査）、`utils/valueInput.ts`（変数の値の入力の読み方。読めない入力は黙って 0 などにせずエラー。書く前に出す、型に入れられる値 `valueInputHint()`）、`utils/mappingOrder.ts`（マッピングの並びの既定・型が STRING を含むか）、`utils/messages.ts`（失敗の理由の文・時刻の書き方・サーバーの状態の表示名）、`utils/bulkRows.ts`（一括マッピング編集の、変わった行）、`utils/panelHeight.ts`（下の帯の高さの範囲とキー操作）、`components/variableTypes.ts`（データ型の文字列の読み書き・ワード数・既定値。時間と日付の既定値はホストと同じ `T#0ms` など）、`theme.test.ts`（`App.css` の文字の色が変数を使い、どの面の上でもコントラストが 4.5:1 以上。#154 U21。使う色の変数が、どれも定義してある。#158）
- **上限・既定値・プロトコルの名前を画面に書かない**（#154 MD15）: ポーリングとサブスクリプションの周期・項目の数・失敗の回数の範囲は `ClientPollingDTO.limits` / `ClientSubscriptionDTO.limits`、HTTP API のポートの範囲は `GetHTTPAPIStatus()` の `minPort` / `maxPort` から読む。画面のコード（コメントを除く）にプロトコルの名前があれば `protocolNeutral.test.ts` が落ちる
- 画面の動き（クリック・入力・表示）は、こちらではなく Playwright で確かめる。**計算や変換を足すときは、コンポーネントの中に書かず純粋な関数にして、ここにテストを足す**
- プロパティベーステスト（fast-check。バージョンは固定）は `*.property.test.ts`（#155。書き方は「テストの構成」のプロパティベーステスト）
- 設定は `frontend/vite.config.ts` の `test`（`src/**/*.test.ts` だけを対象にする。`e2e/*.spec.ts` は Playwright のテスト）。Vitest のバージョンは固定
- カバレッジは `npm run test:coverage`（`@vitest/coverage-v8`。結果は `frontend/coverage/`）。数えるのは純粋な関数の `.ts` だけ（コンポーネントの `.tsx` とフックの `use*.ts` は Playwright で確かめるので数えない）
- テストのファイルも `npm run build` の型検査の対象

### リリース

`.github/workflows/release.yml` が、`v` で始まるタグの push で Windows 用の exe をビルドし、GitHub のリリースを**下書き**で作る（`Karakuri_<バージョン>.zip` に `Karakuri.exe` と `LICENSE`）。

1. `frontend/src/App.tsx` の `APP_VERSION` と `internal/appversion/appversion.go` の `Version` を新しいバージョンにして、main にマージする（2 つが違うと、`internal/appversion` のテストが落ちる。Go の側のバージョンは OPC UA の BuildInfo.SoftwareVersion に使う）
   - 画面が変わっていたら、README のスクリーンショット（`docs/screenshot.png`）も撮り直す。バージョンを上げてから `readme-screenshot.spec.ts` を実行する（手順は `frontend/e2e/README.md`）
2. main でタグを打って push する: `git tag v0.0.39 && git push origin v0.0.39`
3. Actions の実行が終わったら、GitHub のリリースの画面で下書きの内容と zip を確かめて、公開する

- タグの名前が `APP_VERSION` と違うと、ワークフローは失敗する（画面に表示するバージョンと、リリースのバージョンがずれないようにするため）
- ワークフローのファイルを変更する Pull Request でも実行される（ビルドまで。リリースは作らない）。できた zip は実行結果のページの Artifacts から取り出せる

### 画面の確認用テスト（Playwright）

`frontend/e2e/` に、ブラウザで画面を操作して確認するテストがある。`task dev` が立てる開発用サーバー（`http://localhost:34115`）に接続するため、Go 側の API とプロトコルの実装を含めた動作を確認できる。手順と注意は `frontend/e2e/README.md` を参照。

- 画面ごとのテスト: アプリが開いて Go 側の API とつながるか `smoke.spec.ts`、画面の外枠（タイトル・左の帯・HTTP API の表示）`app-shell.spec.ts`、下の帯のモニタリング `watch-panel.spec.ts`、通信画面の右側の配置 `pane-layout.spec.ts`、アプリ全体のログ `app-log.spec.ts`、アドレスの範囲 `register-range.spec.ts`、FINS（「ワード.ビット」のアドレス・項目の表示条件）`fins.spec.ts`、SLMP（16 進のアドレス）`slmp.spec.ts`、通信画面（サーバー）`server-panel.spec.ts`、変数画面 `variable-dialogs.spec.ts` / `node-publishing.spec.ts`、サーバーの「レジスタ」「モニタリング」のタブ `register-panel.spec.ts` / `monitoring.spec.ts`、UnitID の応答設定（起動・起動し直し・プロジェクトの保存と読み込みをまたいで残る）`unit-id-settings.spec.ts`、スクリプト画面 `script-panel.spec.ts`、通信画面（クライアント）`client-panel.spec.ts` / `client-polling.spec.ts` / `client-mapping.spec.ts` / `client-saved-commands.spec.ts` / `client-opcua.spec.ts` / `client-serial.spec.ts`、OPC UA の暗号化・ユーザー認証・証明書のタブ `opcua-security.spec.ts`、アクセシビリティ（axe-core。ページ・タブ・ダイアログごと・ダイアログが Esc で閉じる）`a11y.spec.ts`、幅 1024・高さ 700 ではみ出さない `small-window.spec.ts`、値の入力の境界（初期値と値の編集）`value-input.spec.ts`、見た目の比較 `visual.spec.ts`（CI だけ）（Modbus RTU / ASCII・FINS の Host Link・MC プロトコル（シリアル）。実機の確認は、テストを流す側で `KARAKURI_SERIAL_PAIR` を設定したときだけ）
- 画面を変更したら、該当するテストを実行する（なければ追加する）。`shot()` で撮ったスクリーンショット（`frontend/e2e/.screenshots/`）で見た目も確認する
- **入力欄・選択欄には名前を付ける**（#158）: ラベルの文字を出すなら `<label htmlFor>` と `id` で結ぶ（`AddressInput` も `id` を受け取る）。表の中の欄のように見出しが離れているものは `aria-label`（「Speed のアドレス」のように行の名前も入れる）。ボタンの名前は、見えている文字を含める（WCAG 2.5.3。見えている文字と違う `aria-label` を付けない）。`a11y.spec.ts` の axe が見つける
- **色の変数は `:root` で定義したものだけを使う**（定義していない変数は効かず、色が親から引き継がれる。`theme.test.ts`。以前はエラーの札が `--destructive` を使っていて赤くなかった）
- **決め打ちの時間で待たない**（`page.waitForTimeout()` を書かない。#154 MD16）: ダイアログが Enter を受け付けるまでは `waitDialogReady()`（FocusTrap が `data-enter-ready` を付ける）、アニメーションの終わりは `waitForAnimations()`。「起きないこと」は、回った数を変数に数えて確かめるか、`observeFor()`（理由を書く）
- データの準備は `api(page, "メソッド名", ...)` で Go 側の API を直接呼び、確認したい操作だけを画面で行う
  - `api()` の引数に `null` / `undefined` を渡さない（Wails のバインディングは、引数が null だと応答を返さず、テストが 30 秒で止まる）。配列・構造体の変数を作るときは、型に合う値（`[0, 0, 0]`・`{}`）を渡す
- **テストはアプリのサーバー・変数・モニタリング項目・スクリプトをすべて削除する。** 開発サーバーは `KARAKURI_CONFIG_DIR` を一時フォルダに向けて起動する
  - **作業に使っている開発サーバーには、テストを流さない。** テストは、つないだ先のアプリの状態を消す（設定フォルダを差し替えていなければ、本物の設定ファイルも書き換わる）。作業用の `task dev`（ポート 34115）を動かしたままテストを流すときは、テスト用の開発サーバーを別のポートで起動し、`KARAKURI_DEV_URL` でそちらを指す（手順は `frontend/e2e/README.md`）
- Playwright のバージョンは固定（インストール済みの Chromium と対応させるため）

### フロントエンドビルドターゲット

`frontend/vite.config.ts` に `build.target` を明示的に指定している:

```typescript
build: {
  target: ['chrome87', 'edge88', 'firefox78', 'safari14'],
}
```

**理由**: LINT/ULINT の変数ビュー編集に JavaScript `BigInt` を使用しているため、Wails のデフォルトターゲット（safari13 を含む）ではビルドエラーになる。
safari14 以上が BigInt リテラル（`n` サフィックス）をサポートする最低要件。

### WebView2 ランタイムの指定（`KARAKURI_WEBVIEW2_PATH`）

環境変数 `KARAKURI_WEBVIEW2_PATH` に WebView2 の Fixed Version ランタイムのフォルダ（`msedgewebview2.exe` があるフォルダ）を指定すると、インストール済みの Evergreen ランタイムの代わりにそれを使う（`main.go` の `windows.Options.WebviewBrowserPath`）。未設定なら従来どおり。

- 指定したフォルダに `msedgewebview2.exe` がなければ、インストール済みのランタイムを使い、アプリ全体のログに警告を出す（`webview2Runtime()`。以前は、そのまま渡して、何も表示せずに起動しなかった。#154 PCP9）

```powershell
# task dev / Karakuri.exe をこのランタイムで起動する
$env:KARAKURI_WEBVIEW2_PATH = 'D:\tools\WebView2-156'
task dev

# エクスプローラーから起動する場合はユーザー環境変数に登録する
setx KARAKURI_WEBVIEW2_PATH D:\tools\WebView2-156
```

**理由**: 2026-11 時点の開発 PC では、WebView2 / Edge 157.0.4341.46 のネットワークサービス（`network.mojom.NetworkService`）が起動直後に毎回クラッシュする（`msedge.dll`、例外 `0xc0000409`）。画面ファイルの応答が失われ、ウィンドウが真っ暗になる・CSS が当たらないなどの症状が不定期に出る。Fixed Version 156.0.4314.58 では再現しない。

- 症状: ウィンドウは開くが中身が描画されない。ログに `WebVie2wProcess failed with kind 4`（ユーティリティプロセスの終了）が 2 回出る
- 確認方法: Windows のイベントログ（Application, ID 1000）で `msedgewebview2.exe` / `msedge.exe` のクラッシュを確認する
- Fixed Version ランタイムは https://developer.microsoft.com/microsoft-edge/webview2/ の「Fixed Version」から入手する
- Wails v2 は WebView2 に任意のブラウザ引数を渡す手段がなく、`WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS` やレジストリのポリシーも反映されないため、ランタイムの差し替えで回避している

## Architecture

Wails v2をベースに、フロントエンドはVite + React + TypeScript、バックエンドはGoで構成。

### ディレクトリ構造（DDD + マルチプロトコル）

プロトコル（Modbus / OPC UA）の実装はアプリに組み込まれている（1 つの exe）。以前はプロトコルごとに別の exe（プラグイン）にして gRPC で通信していたが、やめた（issue #58）。

```
app.go / main.go      # Wails のエントリー。起動時に protocols.Factories() を PLCService に登録する
events.go             # 画面への知らせを Wails のイベントで送る（AppStateEmitter の実装。Wails を import するのは main パッケージだけ）
internal/
├── domain/           # ドメイン層
│   ├── protocol/     # プロトコル共通インターフェース（ServerFactory, DataStore, ConfigField等）
│   │   ├── fields/        # 設定・コマンドの項目の値を読む関数（数値・ワードの並びなど）。プロトコルの実装で共通に使う
│   │   ├── sparse/        # 大きいメモリエリアを、書かれたところだけ確保して持つ入れもの（遅延確保）。プロトコルの DataStore で共通に使う
│   │   └── protocoltest/  # テスト用のフェイク（Factory / Server / DataStore）。ホスト側のテストで共通に使う
│   ├── script/       # スクリプトエンティティ
│   └── variable/     # 変数・構造体型・NodePublishing
├── application/      # アプリケーション層（プロトコル固有の値を持たない）
│   ├── plc_service.go            # メインサービス本体（構造体・初期化・ファクトリーの登録・サーバーの追加/削除・終了処理・イベント）
│   ├── plc_service_instance.go   # サーバーの組み立て（attachServer / detachSync）
│   ├── plc_service_servers.go    # サーバーの起動/停止・設定・プロトコルスキーマ・ノードアドレス・UnitID
│   ├── plc_service_memory.go     # 汎用メモリ操作
│   ├── plc_service_scripts.go    # スクリプト管理・コンソールログ
│   ├── plc_service_project.go    # プロジェクト Export/Import
│   ├── plc_service_monitoring.go # モニタリング項目と設定ファイル
│   ├── plc_service_monitoring_values.go # レジスタ以外のモニタリング項目（変数・接続先の値）のいまの値
│   ├── plc_service_monitoring_rows.go   # 構造体・配列・いくつもの値を、1 つずつの行にする
│   ├── plc_service_variables.go  # 変数・マッピング・ノード公開設定・構造体型
│   ├── plc_service_applog.go     # アプリ全体のログ（取得・消去・画面への通知）
│   ├── app_events.go             # 画面への知らせの口（AppStateEmitter）・知らせの順（latestSender）・変数変更の間引き
│   └── dto.go                    # DTO定義（ProtocolSchemaDTO, MonitoringItemDTO等）
├── protocols/        # プロトコルの実装（プロトコル固有のコードはすべてここ）
│   ├── protocols.go      # Factories(): 組み込むプロトコルの一覧、ClientFactories(): 組み込むクライアントの一覧
│   ├── integration_test.go # アプリと同じ組み立てで、実際のクライアントからつないで確認するテスト
│   ├── modbus/           # Modbus TCP / RTU / ASCII
│   │   ├── factory.go      # TCPFactory / RTUFactory / ASCIIFactory、ModbusConfig、ModbusServer、プロトコルタイプの定数
│   │   ├── server.go       # Server（トランスポートの起動・停止）
│   │   ├── *_transport.go  # TCP / RTU / ASCII のトランスポート（どれも、リクエストの処理は rtu.Processor。違うのはフレームの形だけ）
│   │   ├── datastore.go    # ModbusDataStore（4 つのメモリエリア）
│   │   ├── datastore_adapter.go # RTUDataStoreAdapter（rtu.Processor → DataStore の読み書き。TCP / RTU / ASCII で共通）
│   │   ├── client.go       # TCPClientFactory / TCPClient（Modbus TCP クライアント。リクエストの組み立て・送受信・応答の解釈）。pduClient（TCP と RTU で共通のコマンドの定義・PDU の組み立てと解釈）
│   │   ├── client_serial.go # Modbus RTU / ASCII クライアントの共通の部分（serialClient: シリアルポートでの送受信・設定）
│   │   ├── client_rtu.go   # RTUClientFactory と RTU のフレーム（CRC・応答の長さ）
│   │   ├── client_ascii.go # ASCIIClientFactory と ASCII のフレーム（':'〜CR LF・LRC）
│   │   ├── client_mapping.go # 変数マッピング用のエリアと読み書きのリクエスト（MappableClientFactory。pduClient で TCP と RTU に共通）
│   │   └── rtu/            # RTU / ASCII のフレーム処理（Processor は RTU と ASCII で共通）
│   ├── fins/             # FINS（オムロン。FINS/UDP と FINS/TCP、シリアルの Host Link）
│   │   ├── fins.go         # フレームのヘッダー・コマンドコード・終了コード
│   │   ├── area.go         # エリアの定義（種別コード・大きさ）と、エリアの中の場所（target）
│   │   ├── factory.go      # Factory / Config（アドレス・ポート・通信方式・ノードアドレス）
│   │   ├── server.go       # Server（UDP と TCP の待ち受け。FINS/TCP のヘッダーとノードアドレスのやりとり）
│   │   ├── handler.go      # リクエストの処理（メモリエリアの読み出し・書き込み・一括書き込み・複合読み出し・CPU 情報・時計）
│   │   ├── datastore.go    # DataStore（ワードのエリアと、同じメモリをビットで見るエリア）
│   │   ├── client.go       # ClientFactory（接続先の設定・コマンドの定義・リクエストの組み立てと応答の解釈）
│   │   ├── client_conn.go  # Client（UDP / TCP の送受信）
│   │   ├── client_mapping.go # 変数マッピング用のリクエスト（MappableClientFactory）
│   │   ├── hostlink.go     # Host Link のフレーム（'@' 号機番号 FA … FCS '*' CR）の組み立てと読み取り
│   │   ├── hostlink_server.go # HostLinkFactory / HostLinkServer（シリアルで待ち受け、handler で処理する）
│   │   └── hostlink_client.go # HostLinkClientFactory / HostLinkClient（シリアルで送る。コマンドとマッピングは ClientFactory のもの）
│   ├── serialport/       # シリアルポートの共通の部品（Port・Opener・サーバーの読み取りのループ Loop・クライアントのポートの開け閉めと応答の待ち方 Conn / Wait・テスト用の仮想のヌルモデムケーブル Line・設定項目 ConfigFields / ApplySettings / Validate）。Modbus RTU / ASCII・FINS の Host Link・MC プロトコル（シリアル）で使う
│   ├── netconn/          # TCP でつなぐクライアントの共通の部品（Stale: 送っていない間に、相手が閉じたかをのぞく）。Modbus TCP・FINS・SLMP のクライアントの Connected() で使う
│   ├── slmp/             # SLMP（三菱電機。3E / 4E フレーム、TCP と UDP）と MC プロトコル（シリアルの 4C フレーム）
│   │   ├── slmp.go         # フレーム（サブヘッダー・要求先の指定・データ長）・コマンド・終了コード
│   │   ├── device.go       # デバイスの定義（デバイスコード・ビットかワードか・番号を 16 進で書くか）
│   │   ├── factory.go      # Factory / Config（アドレス・ポート・通信方式）
│   │   ├── server.go       # Server（TCP と UDP の待ち受け）
│   │   ├── handler.go      # 要求の処理（一括読み出し・一括書き込み・ランダム読み出し・ランダム書き込み・形名・折り返しテスト）
│   │   ├── datastore.go    # DataStore（デバイスごとのメモリ。sparse を使う）
│   │   ├── client.go       # ClientFactory（接続先の設定・コマンドの定義・リクエストの組み立てと応答の解釈）
│   │   ├── client_conn.go  # Client（TCP / UDP の送受信）
│   │   ├── client_mapping.go # 変数マッピング用のリクエスト（MappableClientFactory）
│   │   ├── mc_ascii.go     # MC プロトコルの ASCII コードのコマンド ↔ バイナリの形（処理と組み立てを SLMP と共通にするため）
│   │   ├── mc_serial.go    # 4C フレーム（形式 4 / 形式 5）の組み立てと読み取り・サムチェック・DLE の重ね
│   │   ├── mc_serial_server.go # MCSerialFactory / MCSerialServer（シリアルで待ち受け、handler で処理する）
│   │   └── mc_serial_client.go # MCSerialClientFactory / MCSerialClient（シリアルで送る。コマンドとマッピングは ClientFactory のもの）
│   └── opcua/            # OPC UA（bamchoh/uastack 使用）
│       ├── factory.go      # Factory（VariableStoreInjector 実装）
│       ├── config.go       # Config（ネットワーク設定 + アプリケーション情報）
│       ├── server.go       # Server（uastack サーバーのライフサイクル）
│       ├── nodes.go        # plcNodes（公開変数 → uastack アドレス空間のノード、値の同期）
│       ├── types.go        # PLC 型解析・PLC 値 ↔ ua.Variant 変換
│       ├── client.go       # ClientFactory（OPC UA クライアント。接続先の設定・コマンドの定義・リクエストの組み立てと要約）
│       ├── client_conn.go  # Client（セッションの接続・送受信・応答の解釈）
│       ├── client_browse.go # ノードの参照（子ノードの一覧・変数の型・入力欄に入れる内容）
│       ├── client_subscription.go # サブスクリプション（監視項目の定義・別のセッションでの監視・つなぎ直し）
│       └── datastore.go    # emptyDataStore（OPC UA はレジスタを持たない）
└── infrastructure/   # インフラ層（プロトコル固有実装は含まない）
    ├── httpapi/      # REST HTTP APIサーバー実装
    │   ├── server.go       # Server（起動・停止）・エンドポイントの一覧（routes()）・共通のヘルパー
    │   ├── handlers_servers.go   # サーバー管理・メモリ操作・プロジェクト
    │   ├── handlers_variables.go # 変数・値のまとめ読み書き・構造体型・マッピング先・同期の状態
    │   ├── handlers_clients.go   # クライアント（接続先・送信・保存したコマンド・ポーリング・サブスクリプション・履歴）
    │   └── openapi.json    # API の仕様（OpenAPI 3.0。exe に埋め込み、GET /api/openapi.json で返す）
    ├── appconfig/    # 設定フォルダの決定（旧フォルダからの移行を含む）
    ├── applog/       # アプリ全体のログの入れもの（直近 1000 件）と、標準のログ（log パッケージ）を取り込む Writer
    ├── adapter/      # アダプター層
    │   ├── variable_datastore.go       # VariableBackedDataStore（変数↔DataStore双方向同期）
    │   ├── variable_store_accessor.go  # VariableStoreAccessor 実装（ノード公開型プロトコルが変数を読み書きする）
    │   ├── device_sync.go              # DeviceSync（変数とクライアントの接続先のアドレスの同期の状態。通信はしない）
    │   └── variable_codec.go           # 変数の値 ↔ ワード列の変換（VariableBackedDataStore と DeviceSync で共通）
    └── scripting/    # JSエンジン（goja使用）
```

**依存の向き**: `internal/protocols/<名前>/` は `internal/domain/protocol` だけに依存する。`internal/application` と `internal/infrastructure` は `internal/protocols` を import しない（プロトコルを知っているのは `app.go` と `internal/protocols/protocols.go` だけ）。Wails を import するのは main パッケージ（`app.go`・`main.go`・`events.go`）だけ

- この決まりは `internal/archtest/deps_test.go` が確かめる（ほかに、domain はほかの層を import しない・プロトコルの実装は domain/protocol と共通の部品（`serialport`・`netconn`）と自分の中だけ）。以前は文書に書くだけで、application が Wails を import していて、画面への知らせをテストできなかった（#154 MD17）

### 主要コンポーネント

- **PLCService** (`internal/application/plc_service*.go`、機能ごとにファイルを分割): メインサービス。プロトコル非依存で、複数のサーバーインスタンスを同時管理
  - `servers map[protocol.ProtocolType]*serverInstance` で各プロトコルのサーバーを保持
  - 各プロトコルタイプは最大1インスタンス（プロトコルタイプをサーバー識別子として利用）
  - プロトコルタイプの値は各プロトコルの実装が決める（Modbus は `"modbus-tcp"` / `"modbus-rtu"` / `"modbus-ascii"` の 3 つ、OPC UA は `"opcua"`）。ホストは値の意味を持たない
  - `variableStore` と `scriptEngine` は全サーバーで共有
  - `factories map[protocol.ProtocolType]protocol.ServerFactory` でプロトコルファクトリーを管理
  - `RegisterFactory()`: ファクトリーを登録する（`app.go` の `NewApp()` が `protocols.Factories()` の分だけ呼ぶ。`startup()` で登録すると、画面からの呼び出しが登録の前に届くことがあり、CI の画面のテストで、起動の直後のテストが「プロトコル modbus-tcp がありません」で落ちた）
    - **サーバーの一覧・追加できるプロトコル・クライアントのプロトコルは、登録した順に並ぶ**（名前順ではない）。クライアントは、最初に登録したものが「接続先を追加」の既定になる
  - `AddServer()`: バリアントの指定が空なら、そのプロトコルの最初のバリアントにする。`VariableStoreInjector` を実装するファクトリーへ `VariableStoreAccessor` を注入する
  - `attachServer()`（`plc_service_instance.go`）: DataStore とサーバーを作る。DataStore は `VariableBackedDataStore` で包み、変数と双方向に同期する
    - **DataStore とサーバーは、サーバーを削除するまで同じものを使い続ける**（起動・停止では作り直さない）。そのため、起動前からレジスタを読み書きでき、レジスタの値と UnitID の応答設定は起動し直しても残る
    - プロジェクトを読み込むと、サーバーをすべて作り直す（レジスタの値は残らない）
    - **読み込めないファイルは、いまの状態を何も変えずに断る**（`checkProjectServers()`: 知らないプロトコル・同じプロトコルのサーバーが 2 つ。以前は先に全部消してから途中で止まった。#154 HC10）。読めない構造体型・変数は読み飛ばし、アプリ全体のログに警告を出す
    - 構造体型は、ファイルの順に頼らず、登録できるものがなくなるまでくり返して登録する（入れ子の構造体型が、保存の順によって消えていた。#154 HC2）。保存は、使われる型を先・スクリプトは画面の順・変数は名前の順
  - `UpdateVariableMappings()` 後に `NodePublishingAware` を実装するサーバーへ変更通知を送信
  - **一覧の知らせ（`plc:server-changed` / `plc:variables-changed` / `plc:scripts-changed`）は、`notifyServerChanged()` などで頼む**（`go s.emit…()` と書かない）。`latestSender`（`app_events.go`）が 1 つずつ順に送り、送っている間に頼まれたら、送り終わってからその時点の一覧でもう 1 回送る。画面は届いた一覧で置き換えるので、最後に届くものがいちばん新しくないといけない
    - 以前は、変わるたびに別々のゴルーチンが一覧を読んで送ったので、順が入れ替わり、変数を消した直後の空の一覧が、作ったあとの一覧より後に届いて、画面の一覧が空のまま残ることがあった（e2e が CI でときどき落ちた。`app_events_order_test.go`）
- **protocols.Factories()** (`internal/protocols/protocols.go`): 組み込むプロトコルのファクトリーの一覧。プロトコルを足すときはここに 1 行足す
- **ServerFactory** (`internal/domain/protocol/server.go`): プロトコルサーバーを作成するファクトリーインターフェース
  - `GetConfigFields()`: スキーマ駆動UIのためのフィールド定義を返す
  - `GetProtocolCapabilities()`: UnitIDサポート等の機能情報を返す
  - `ConfigToMap()` / `MapToConfig()`: 設定の変換
- **Modbus のファクトリー** (`internal/protocols/modbus/factory.go`): `TCPFactory` / `RTUFactory` / `ASCIIFactory` の 3 種
  - それぞれ `ProtocolType()` が `"modbus-tcp"` / `"modbus-rtu"` / `"modbus-ascii"`（`modbus.ProtocolModbusTCP` など）を返す
  - ホスト側のテストでは `protocoltest.Factory`（`internal/domain/protocol/protocoltest`）を使用（プロトコル固有実装に依存しない）
- **opcua.Factory** (`internal/protocols/opcua/factory.go`): OPC UA サーバーのファクトリー
  - `ProtocolType()` が `"opcua"`（`opcua.ProtocolOPCUA`）を返す
  - `VariableStoreInjector` を実装。`AddServer()` が変数ストアへの accessor を注入する
  - `GetProtocolCapabilities()` が `SupportsNodePublishing: true` を返す
- **VariableBackedDataStore** (`internal/infrastructure/adapter/variable_datastore.go`): プロトコルの DataStore を包み、変数と双方向に同期する
  - 変数 → レジスタ: 変数が変わると（`OnVariableChanged`）、マッピング先のレジスタに書く
  - レジスタ → 変数: この DataStore に書かれると（`Write*`）、その範囲にマッピングされた変数に反映する。プロトコルのサーバーにはこの DataStore を渡すので、クライアントの書き込み・画面・スクリプトのどれもここを通る
  - **値とワード列の変換は `variable.EncodeWords()` / `DecodeWords()`**（どの型も。配列の要素が配列・構造体でも再帰する。多次元配列は行優先）。既定値は `variable.DefaultValueOf()`。以前は多次元配列と、多次元配列のフィールドを持つ構造体が、レジスタと同期しなかった（#154 HC1）
  - ビットのエリアに 2 ワード以上の変数を置くと、ワード i は 16 × i 点目から（以前は i 点目に書いて重なった。#154 HC7）。65535 ワードを超える変数は分けて読む
  - **どちらも、呼び出しが戻った時点で反映が終わっている**（別のゴルーチンに回さない。Modbus のクライアントに応答が返った時点で、変数は更新済み）
  - **同時に書かれても、終わったあとに食い違わない**（`syncMu`）: レジスタへの書き込みは「レジスタに書く → 読む → 変数を更新する」までを 1 つのロックの中で行い、変数の変更は、ロックの中で変数の**いまの値**（通知に添えられた値ではなく）をレジスタに書く。変数の更新の通知はロックを外してから送る（`VariableStore.UpdateValueDeferred()`。通知の先で、ほかのサーバーの同期が自分のロックを取るので、持ったまま送ると待ち合う）。以前は、レジスタへの書き込みと変数への書き込みが重なると、食い違ったまま残った（#154 HC17。`variable_datastore_race_test.go`）
  - 行き来を防ぐ仕組み: 変数 → レジスタは内側の DataStore に直接書く。レジスタ → 変数は `VariableStore.UpdateValueFrom()` で自分を通知先から外す
  - **書かれた範囲は、単位によらずビットの番号で比べる**（`syncRangeToVariables()`。ワードの書き込みは、ワードのエリアなら ワード × 16、ビットのエリアなら そのビットから 16 点。マッピングの範囲も同じ: BOOL は 1 ビット、ほかは ワード数の分）。以前は、ワードのエリアにビットで書く・ビットのエリアにワードで書くと、範囲を取り違えて変数に反映しなかった
  - **書かれた範囲の変数は、エリアごとの索引（`overlapping()`）から引く**。索引は、マッピングを占める範囲の始まりの順に並べてあり、書かれた範囲の近くだけを調べる（エリアの全部は見ない）。索引は、変数ストアの `LayoutVersion()`（マッピング・変数の追加と削除・型・構造体型を変えるたびに増える。値の変更では変わらない）が変わったときだけ `MappingIndex()` から作り直す。以前は、書いたアドレスごと・変わった変数ごとに全部のマッピングを探していて、変数の数の 2 乗で遅くなった（100 個の書き込みで 2.1ms → 0.29ms）
    - 変数ストアに、マッピングや型を変える関数を足すときは、`layoutVersion` を増やす（増やさないと、古い索引のまま同期する。`variable_datastore_index_test.go`）
    - 調べた数と索引を作った回数は `stats` で数える。変数 1000 個で 1 ワード書いても調べるのが数個で済むこと・値を書いただけでは索引を作り直さないことを、時間ではなく回数で確かめる（`variable_datastore_scaling_test.go`。ふだんのテストと CI で流れる）
  - **大きい配列の変数は、変わった要素だけを行き来させる**（#154 PCP7。以前は、構造体 10000 個の配列（60000 ワード）で、要素 1 つ・レジスタ 1 ワードを書くたびに全体を変換し直して 8ms かかった。いまは 0.1ms と 0.04ms）
    - レジスタ → 変数: 書かれた範囲に重なる要素だけを読み直す（`syncArrayElementsFromInner()`）。ほかの要素は、変数ストアのロックの中で、いまの値のまま残す（`VariableStore.UpdateDecodedElementsDeferred()`）。`DecodeWords()` の値は変換済みの形なので、変数に入れるときに変換し直さない（`UpdateDecodedValueDeferred()`。`TestDecodeWords_AlreadyConverted`）
    - 変数 → レジスタ: 前に書いた配列を覚えておき（`array_write_cache.go`）、同じもの（同じマップ・スライス・等しいスカラー）を指す要素はエンコードしない。値を書き換えずに差し替える決まりがあるので、要素 1 つを書き換えても、ほかの要素は前と同じものを指す。覚えは `LayoutVersion()` が変わったときと、レジスタから読み直したときに捨てる。全体を書くときも、いまのレジスタと同じワードは書かない
    - `UpdateFieldValue()` は、パスの先の値だけを型に合わせる（値全体を変換し直さない）
    - テストは `large_array_test.go`（書いた・読んだワードの数と、操作を混ぜてもレジスタと変数が食い違わないこと）
  - **同じメモリを指すエリア**（`MemoryArea.BitsOf`）: 片方に書かれたら（レジスタへの書き込みでも、変数の変更でも）、もう片方にマッピングした変数を、メモリの値で更新する（`syncSharedAreas()`。範囲は「ワード × 16 + ビット」の番号で比べる）
- **plcNodes** (`internal/protocols/opcua/nodes.go`): 公開変数を uastack の `AddressSpace` に実ノードとして登録する
  - `rebuild()`: `GetEnabledNodePublishings("opcua")` からノード構成を計画し、差分（追加・削除・型変更）だけノードを作り直す
  - 構造体フィールド・配列要素は子ノード（HasComponent）として事前に展開
  - `run()`: 変数の変更の通知（accessor の `SubscribeVariableChanges`）+ 1 秒ごとの再同期で、変数の値を `SetValue()`（変化したノードだけ uastack がサブスクリプションに即時通知）
  - `Node.OnWrite` でクライアントの書き込みを `WriteVariableValue` / `WriteVariableFieldValue` に転送
- **DataStore** (`internal/domain/protocol/server.go`): プロトコル共通のメモリ操作インターフェース
  - **どのエリアも、ビットでもワードでも読み書きできる**: ワードのエリアをビットで読み書きするときのアドレスはビットの番号（ワード × 16 + ビット）、ビットのエリアをワードで読み書きするときは、そのビットから 16 点を 1 ワードにする（最初の点がビット 0）。Modbus・FINS・SLMP・フェイク（`protocoltest`）の DataStore がこの決まりに従う。ホストの範囲の確かめ（`checkAreaRange()`）と変数との同期も、この決まりで数える
  - `ReadBits()`, `WriteBit()`, `ReadWords()`, `WriteWord()`: 汎用メモリ操作
  - `GetAreas()`: `MemoryArea` スライスを返す。`MemoryArea.OneOrigin` が true のエリアはUIで1オリジンアドレスを表示する（内部は常に0ベース）。Modbusの全4エリアは `OneOrigin: true`
  - `MemoryArea.ShortName`: マッピング列などに表示する短い名前（Modbus は `0` / `1` / `3` / `4`）。空ならエリア ID を表示する
  - `MemoryArea.HexAddress`: true のエリアは、画面でアドレスを 16 進で表示・入力する（SLMP の X・Y・B・W など、番号を 16 進で書くデバイス。X1F は `1F`）。内部のアドレスは、ほかと同じ 0 始まりの番号
  - `MemoryArea.BitsOf`: ビットのエリアが、ワードのエリアと同じメモリをビットごとに見たものであるとき、そのワードのエリアの ID（FINS の `CIO_BIT` は `CIO`）。アドレスは「ワード × 16 + ビット」。ホストは変数を両方に反映し、画面はアドレスを「ワード.ビット」（`100.05`）で表示する
- **VariableStoreAccessor** (`internal/domain/protocol/server.go`): プロトコルが VariableStore にアクセスするための汎用インターフェース
  - `GetEnabledNodePublishings(protocolType)`: 指定プロトコルで公開設定された変数一覧を返す
  - `ReadVariableValue(variableID)` / `WriteVariableValue(variableID, value)`: 変数値の読み書き
  - `GetStructFields(typeName)`: 構造体型のフィールド一覧を返す（子ノードブラウズ用）
  - 実装: `internal/infrastructure/adapter/variable_store_accessor.go`。`SubscribeVariableChanges(ctx, onChange)` も持ち、変数が変わるたびに変数 ID を通知する（プロトコル側は、あれば使う）
- **VariableStoreInjector** / **NodePublishingAware** (`internal/domain/protocol/server.go`): OPC UA 等のノードベースプロトコル向けインターフェース
  - `VariableStoreInjector`: `InjectVariableStore(accessor)` で遅延注入を受け付ける
  - `NodePublishingAware`: `OnNodePublishingUpdated()` でノード公開設定変更通知を受け付ける
  - `NodeAddressResolver`: `NodeAddresses(variables)`（`NodeVariable{ID, Name}` のスライス）で公開変数のノードアドレス（OPC UA なら NodeID 文字列）と、公開できない場合の理由（`NodeAddress.Error`）を返す。書式と判定はプロトコルが決める
  - `ProtocolCapabilities.SupportsNodePublishing: true` のプロトコルで利用される
- **CertificateManager** (`internal/domain/protocol/certificate.go`): 証明書のストア（自分の証明書・信頼した相手・拒否した相手）を持つプロトコルが、サーバーのファクトリーかクライアントのファクトリーに実装する（いまは OPC UA の両方）
  - `Certificates()` / `SetCertificateTrusted(thumbprint, trusted)` / `DeleteCertificate(thumbprint)`。証明書は拇印（SHA-1 の 16 進の大文字）で指す。自分の証明書は消せない
  - ホスト（`plc_service_certificates.go`）は `kind`（`server` / `client`）とプロトコルタイプでストアを選ぶ。実装していれば `ServerInstanceDTO.supportsCertificates` / `ClientProtocolDTO.supportsCertificates` が立ち、画面に「証明書」のタブが出る。信頼・拒否・削除はアプリ全体のログに出す
  - ストアはファクトリーごとに 1 つ（クライアントは、そのプロトコルの全部の接続先で共通）
  - テストのフェイクは `protocoltest.CertificateStore`（ファクトリーに埋め込む）
- **UnitIDConfigurable** (`internal/domain/protocol/server.go`): UnitID ごとの応答有効・無効を設定できる ProtocolServer 用インターフェース（`GetDisabledUnitIDs` / `SetUnitIdEnabled` / `SetDisabledUnitIDs`）
  - ホストは、`ProtocolCapabilities` の `UnitIDMin`〜`UnitIDMax` の外の UnitID を断る（`checkUnitID()`。一括設定は 1 つでも範囲外なら何も変えない。プロジェクトの読み込みでは、範囲外を読み飛ばして警告）。以前は uint8 に黙って変えて、300 は 44 になった（#154 MD17。`unit_id_settings_test.go`）
  - `ProtocolCapabilities.SupportsUnitID: true` のプロトコルで利用される。ホストはこの型で判定する（個別のローカル定義は持たない）
  - 応答しない UnitID の一覧は、サーバーのオブジェクト（Modbus は `ModbusServer` の `DataStoreHandler`）が持つ。サーバーは削除するまで同じものを使うので、起動前から設定でき、起動し直しても残る
  - オフにした UnitID には、TCP / RTU / ASCII のどれも応答しない（例外応答も返さない）
  - RTU / ASCII のサーバーは、UnitID 0（ブロードキャスト）の要求を処理する（書き込みは反映する）が、応答しない（`rtu.BroadcastUnitID`。Modbus over Serial Line 2.1。応答するとバスでほかの局の応答とぶつかる。#154 PS1）。TCP は応答する
  - Modbus TCP / RTU / ASCII のサーバーは、どれも `rtu.Processor` でリクエストを処理する（UnitID の判定もここ）。TCP（`tcp_transport.go` の `TCPTransport`）は、MBAP ヘッダーで区切って UnitID + PDU を `Processor.ProcessBody()` に渡し、応答に MBAP ヘッダーを付けるだけ
    - 以前は simonvetter/modbus のサーバーを使っていたが、このライブラリは受け取ったリクエストに必ず応答し（オフにした UnitID にも）、個数の誤りには例外を返さず接続を閉じるので、やめた（ライブラリはテストのクライアントとしてだけ使う）
- **ScriptEngine** (`internal/infrastructure/scripting/engine.go`): gojaベースのJavaScript実行エンジン
  - スクリプトに見せるのは `vars`（変数）・`clients`（外部の機器）・`iec`（時間・日付の変換）・`console`。作るのは `api.go` の `installAPI()`（レジスタを直接読み書きする関数はない。レジスタを動かすときは、変数をマッピングする）
  - スクリプトコードをIIFE `(function(){...})();` でラップして、const/let再宣言エラーを回避
  - エラー（コンパイルエラー・実行時のエラー・panic）はコンソールログに `[ERROR]` として出す。周期実行では、同じエラーが続く間は最初の 1 回だけ出す
  - LINT / ULINT は、いつも BigInt で読み書きする（64 ビットの全範囲を桁を落とさずに扱う。値の変換は `toJSCompatibleValue()` / `jsToStore()`）

### フロントエンド構成（スキーマ駆動UI）

```
frontend/src/
├── components/
│   ├── ServerPanel.tsx     # 通信画面（サーバーとクライアントの一覧・起動と停止・保存していない変更の確認の流れ）
│   ├── ServerConfigPane.tsx    # 選択したサーバーの見出しとタブ（設定 / レジスタ / モニタリング）。設定はスキーマ駆動のフォーム・UnitID の応答設定
│   ├── DynamicField.tsx        # 設定・コマンドの 1 項目（ラベル・説明・入力欄）。表示条件で項目を絞る visibleFields() もここ
│   ├── FieldControl.tsx        # 項目 1 つの入力欄（種類ごと）。行を足せる表（種類 "rows"）の RowsField もここ
│   ├── AddServerDialog.tsx     # サーバー追加ダイアログ
│   ├── AddClientDialog.tsx     # 接続先（クライアント）追加ダイアログ（プロトコルと名前）
│   ├── UnsavedChangesDialog.tsx # 保存していない変更の確認ダイアログ（サーバーの切り替え・起動・画面の移動で共通）
│   ├── ConfirmDialog.tsx       # 確かめるダイアログ（`askConfirm()`: 削除の前。`showMessage()`: 出す場所のない失敗を知らせる）。`App.tsx` の `ConfirmHost` が出す
│   ├── serverStatus.ts         # サーバーの状態に対応する CSS クラス
│   ├── RegisterListView.tsx    # レジスタの一覧表示（サーバーの「レジスタ」のタブ。操作欄・10 列の表・キーボード操作）
│   ├── registerList.ts         # 一覧表示の純粋関数（行の組み立て・選択の移動・値の書式）
│   ├── RegisterWriteDialog.tsx # レジスタの書き込みダイアログ（一覧表示とモニタリングで共通）
│   ├── MonitoringView.tsx  # モニタリング（サーバーの「モニタリング」のタブ。項目の追加・設定変更・並べ替え・削除）
│   ├── MonitoringRow.tsx       # モニタリングの 1 行（ドラッグで並べ替え）
│   ├── useMonitoringItems.ts   # モニタリング項目と現在値の読み込み・自動更新
│   ├── AddMonitoringDialog.tsx # モニタリング項目の追加ダイアログ
│   ├── VariableView.tsx    # 変数管理UI（変数一覧・行のキーボード操作・右クリックメニュー。ダイアログは下の各ファイル）
│   ├── AddVariableDialog.tsx   # 変数追加ダイアログ
│   ├── MetaEditDialog.tsx      # 変数の名前・データ型の編集ダイアログ
│   ├── ValueEditDialog.tsx     # 値の編集ダイアログ（再帰的エディタ）
│   ├── MappingDialog.tsx       # マッピング設定ダイアログ（レジスタマッピング + ノード公開設定）
│   ├── BulkMappingDialog.tsx   # 一括マッピング編集ダイアログ
│   ├── StructTypeDialog.tsx    # 構造体型管理ダイアログ（左に型の一覧、右にフィールドの表）
│   ├── StructArrayElementEditor.tsx  # 構造体配列要素のエディタ（ValueEditDialog で使用）
│   ├── DataTypeFields.tsx      # データ型を選ぶ入力欄（変数追加・変数の編集で共通）
│   ├── variableTypes.ts    # 変数のデータ型・値の純粋関数と行の型定義（state に依存しない）
│   ├── AddressInput.tsx        # メモリエリアのアドレスの入力欄（1 始まり・「ワード.ビット」に対応）
│   ├── AddressRangeHint.tsx    # エリアのアドレスの範囲と、範囲外のときの理由の表示
│   ├── useNodeAddresses.ts # ノードアドレス（OPC UA の NodeID 等）の取得と保持（マッピングの 2 つのダイアログで使用）
│   ├── useEscapeKey.ts     # Esc キーでダイアログを閉じるためのフック
│   ├── usePageActive.ts    # ページがいま画面に出ているか（隠れている間は周期的な読み直しを止める）
│   ├── ScriptPanel.tsx     # スクリプト管理（一覧・編集・1 回実行・コンソール）
│   ├── useClients.ts       # クライアントの接続先の一覧・使えるプロトコル・履歴の読み込み（通信画面で使う）
│   ├── ClientDetailPane.tsx    # 通信画面の右側（クライアントを選んだとき）: 見出し（接続先の要約つき）とタブ（設定 / コマンド / ポーリング / サブスクリプション）
│   ├── ClientCommandDialog.tsx # コマンドのダイアログ（項目から組み立てる / 16 進で入れる・送信・保存。新しいコマンドと保存したコマンドの編集で共通）
│   ├── ClientCommandLog.tsx    # コマンドの結果と履歴
│   ├── ClientSavedCommands.tsx # 保存したコマンドの一覧（「新しいコマンド」・送信・編集・削除）
│   ├── ClientPollingView.tsx   # ポーリング（周期・読み取り項目の追加・最後の結果と値）
│   ├── ClientBrowseDialog.tsx  # 機器のアドレス（OPC UA ならノード）をツリーでたどって選ぶダイアログ。選んだものを入力欄に入れる `applyBrowsePick()` もここ
│   ├── ClientSubscriptionView.tsx # サブスクリプション（通知の間隔・監視項目の追加・届いた値）。対応するプロトコルの接続先だけ
│   ├── CertificatesView.tsx    # 証明書のタブ（サーバーと接続先で共通。自分の証明書・拒否・信頼の一覧と、信頼・拒否・削除）。証明書のストアを持つプロトコルだけ
│   ├── clientFormat.ts         # クライアント（通信画面の右側）で共通の表示の書式（状態の名前・時刻・かかった時間）
│   ├── AppLogPanel.tsx     # 下の帯（どのページでも画面の下に出す。開閉できる）。アプリ全体のログと、モニタリングの欄を切り替える
│   ├── WatchPanel.tsx      # 下の帯のモニタリング（レジスタ・変数・接続先の値の一覧・追加・書き込み）
│   ├── WatchDialogs.tsx    # モニタリングに足すものを選ぶダイアログ・変数の書き込みダイアログ
│   ├── Sidebar.tsx         # 左のアイコンの帯（上にページの切り替え、下にプロジェクトを開く・保存）
│   └── HttpApiIndicator.tsx # HTTP API の URL とポートの変更（ログの見出しの行の右端に出す）
└── App.tsx                 # 画面の外枠（左の帯・ページ・下のログの欄）
```

#### 画面の外枠と配色

- **画面の言葉は日本語でそろえる**（#154 U14）
  - 左の帯のボタンは「通信」「変数」「スクリプト」「プロジェクトを開く」「プロジェクトを保存」。ネイティブのダイアログの題も「プロジェクトを開く」「プロジェクトを保存」（インポート / エクスポートと呼ばない）
  - サーバーの状態は、ホストの値（`Running` / `Stopped` / `Error`）を `serverStatusLabel()` で「起動中」「停止中」「エラー」にして出す
  - 2 ワード以上の値の並びは、どの画面でも「ワードの並び」（上位ワードが先 / 下位ワードが先。`ENDIANNESS_OPTIONS`）。「エンディアン」「BE / LE」と書かない
  - 時刻は「時:分:秒.ミリ秒」（`formatClock()`。アプリ全体のログとスクリプトのコンソールで同じ）
  - **失敗の理由は `errorText(e)` で文にする**（`String(e)` と書かない）。Wails は Go の error を `Error` にして reject するので、`String(e)` では先頭に英語の「Error: 」が付いた
  - **Go のエラーの文も日本語で書く**（`errors.New` / `fmt.Errorf`）。画面と HTTP API の `error` にそのまま出る。以前は domain・application・protocols の約 180 件が英語だった。テスト用のフェイク（`protocoltest`・`serialport.Line`）は除く。スクリプトのエンジン（goja）が作る JavaScript のエラーの文は英語のまま

- **上のヘッダーはない**（issue #108）。アプリの名前とバージョンは、ウィンドウのタイトルバーに出す（`App.tsx` が `WindowSetTitle()` と `document.title` に入れる。文字は `utils/windowTitle.ts` の `windowTitle()`）
  - プロジェクトを開いた・保存したあとは「ファイル名 - Karakuri v0.0.43」。`ExportProject()` / `ImportProject()` が、選んだファイルのパスを返す（やめたときは空）
  - **保存していない変更の確認**: 起動した・開いた・保存したときのプロジェクトの中身（`PLCService.ProjectFingerprint()`。変数の値と並び順は数えない）を `app.go` が覚えておき、違っていれば、別のプロジェクトを開く前（`ImportProject()`）とウィンドウを閉じる前（`OnBeforeClose`）に、ネイティブのダイアログで確かめる（#154 U5）。開く・保存に失敗したら、画面に出す
  - サーバー・接続先・保存したコマンド・変数・スクリプト・構造体型の削除は、確かめてから消す（#154 U3）。確かめるのは、アプリのダイアログ `askConfirm()`（`ConfirmDialog.tsx`。ボタンは「キャンセル」と「削除」、開いたときのフォーカスは「キャンセル」、Esc はキャンセルで下のダイアログは閉じない）。ネイティブの `confirm()` / `alert()` は使わない（「OK / キャンセル」では何をするのかわからない。#154 U20）。失敗はダイアログの中・一覧の上に出し、出す場所のないもの（プロジェクトを開く・保存）は `showMessage()`。e2e は `answerConfirm(page, "削除")`
    - 保存していない変更を捨てるかの確認（スクリプト・構造体型管理）は、まだネイティブの `confirm()`
  - スクリプトの編集欄に保存していない変更があれば、一覧に `*` を付け、ほかのスクリプトを選ぶ・追加する前に確かめる（#154 U4）
  - プロジェクトを開く・保存は左の帯（`Sidebar`）の下端、HTTP API の URL は下の帯の右端（`AppLogPanel` の `status`）
- **ページ（通信・変数・スクリプト）は、ほかのページを見ている間も作り直さず、隠すだけ**（`App.tsx` の `Page`。`.app-page-hidden`）。選んでいたサーバー・タブ・レジスタの表示・入力中の内容が、戻ったときに残る
  - 隠れている間は、周期的な読み直しを止める。タイマーを足すときは `usePageActive()`（`components/usePageActive.ts`）が true の間だけ動かす
  - 画面を開いたときにだけ読むもの（変数画面のサーバーとエリア・接続先の保存したコマンドと履歴）は、ページが出るたびにも読み直す（隠れている間に、ほかのページ・スクリプト・HTTP API で変わるため）。「ページを移れば読み直される」ことには頼れない
  - ログの行から移るときの「選んでほしいもの」（`selectRequest`）は、そのページが出ているときだけ渡す
- **下の帯の高さ**は、上の端（`.app-log-resizer`、`role="separator"`）をドラッグするか、フォーカスして ↑ / ↓（Home で既定の 200px）で変えられる。ログとモニタリングで共通で、`localStorage` に覚える（#154 U18）
- **下の帯の「モニタリング」**（`AppLogPanel` の見出しの「モニタリング」。中身は `WatchPanel`）: 登録した値を、どのページにいても下の欄で見られる（スクリプトを書きながら、レジスタや変数の値を見るため。以前は 2 画面で並べる作りにしたが、使いにくいのでやめた）
  - 出せるもの: レジスタ・変数（まるごと。フィールド・要素は `fieldPath` で指せる）・接続先の値（サブスクリプションの監視項目・ポーリングの読み取り項目）。追加は、欄の「レジスタ」「変数」「接続先の値」のボタンから（変数と接続先の値は、候補の一覧からチェックで選ぶ `WatchPickDialog`）
  - 項目は、サーバーの「モニタリング」のタブと同じ並び（`MonitoringItemDTO`）。`kind` が空ならレジスタ、`variable` / `subscription` / `poll` はそれ以外。サーバーのタブには、そのサーバーのレジスタだけが出る
  - レジスタの値は画面がメモリを読んで作り、ほかの値は `GetMonitoringValues()`（`plc_service_monitoring_values.go`）が作る。200ms ごとに読み直す（欄を開いている間だけ）
  - 接続先の項目は、接続先の ID と項目の要約（`summary`）で指す（項目の ID は、プロジェクトを読み込むと変わるため）。監視・ポーリングが止まっている・失敗している間は、最後の値を薄く出して理由を添える（`status: "stale"`）
  - **中身がいくつもある値は、まるごと 1 行にせず、1 つずつの行にする**（`MonitoringValueDTO.rows`。作るのは `plc_service_monitoring_rows.go`）: 構造体はフィールドを定義の順に、配列は要素を宣言どおりの添字で（`ARRAY[1..3]` なら `[1]` から。多次元は次元ごとに 1 段）、値をいくつも返す接続先の項目（配列のノード・何個かの読み取り）は値ごとに。画面は、項目の行の下に字下げして並べる
    - 変数の項目と行には型（`dataType`）が付く。書き込みダイアログが、入れられる範囲を入力欄の下に出す（#154 U20。レジスタの書き込みダイアログは `registerInputHint()`、値の編集ダイアログも同じ）
    - 構造体・配列の行（`composite`）と項目は、畳める（畳んだ行は、欄を閉じても覚えている。アプリを閉じると忘れる）。隠す行を決めるのは `utils/watch.ts` の `visibleRows()`
    - 1 つの項目から作る行は 200 行まで（超えた分は「…あと N 行」）
  - 値を押すと書ける: レジスタは `RegisterWriteDialog`、変数は数値・真偽・文字列（`VariableWriteDialog`。入力の読み方は `utils/watch.ts` の `parseVariableInput()`）。構造体のフィールド・配列の要素は、その行を押して書く（行の `path` が、変数の先頭からのパス）。接続先の値は書けない
  - 変数・接続先を消すと、それを指す項目も消す（`removeMonitoringItems()`）。監視項目・読み取り項目だけを消したときは残り、「監視項目がありません」と出る
  - **指す先のない項目を残さない**（`pruneMonitoringItems()`）: 項目は設定ファイル（`monitoring_config.json`）に残るが、変数と接続先はプロジェクトのもので、起動した直後は 1 つもない。起動したときと、プロジェクトを読み込んだあとに、もうない変数・接続先を指す項目を消す（消さないと、起動してすぐ「変数がありません」の行が並ぶ）
    - レジスタの項目は消さない。サーバーがない間は、下の帯に出さないだけ（同じプロトコルのサーバーを足せば、また出る。サーバーの「モニタリング」のタブと同じ）
    - プロジェクトを読み込むと変数の ID は作り直されるので、`ImportProject()` が、変数を指す項目をファイルの ID から新しい ID に付け替える（互換テストは、項目が指す変数を名前に置き換えて比べる）
  - 画面のテスト: `frontend/e2e/watch-panel.spec.ts`、ホスト側は `plc_service_monitoring_values_test.go`
- **色は `App.css` の先頭の変数で決める**。新しく色を足すときは、16 進の値を直接書かず、変数を使う
  - 面: `--bg-app`（左の帯）→ `--bg-sidebar`（一覧）→ `--bg-panel`（中身）→ `--bg-elevated`（見出し・ダイアログ・ボタン）。入力欄は `--bg-input`、ログ・コンソール・コードは `--bg-code`
  - **強調（`--accent`、青）は「選んでいるもの・フォーカス・押せる値・主なボタン」に使う。緑（`--success`）は「起動中・正常」の状態だけに使う**（選択と状態を、色で見分けられるようにするため）
  - タブは、塗りつぶさず下線で示す。危険な操作のボタン（`.btn-danger`）は、塗らずに赤い枠だけにする（押そうとしたときに赤くなる）
  - ウィンドウの背景色（`main.go` の `BackgroundColour`）は `--bg-panel` と同じにする（起動した瞬間に違う色が見えないように）
- **画面のテスト**: `frontend/e2e/app-shell.spec.ts`

#### ServerPanel.tsx
通信画面（左の帯の「通信」）。サーバー（Karakuri が待ち受ける側）とクライアント（外部の機器へつなぐ側・マスター）を 1 つの画面で扱う。左に一覧、右に選んだものの設定（サーバーは `ServerConfigPane`、クライアントは `ClientDetailPane`）を並べる。
- **右側の配置**（サーバー・クライアントで共通。`.server-config-pane`）: 見出し・タブ・保存の欄は動かず、その間の中身だけがスクロールする。スクロールするのは `.server-config-pane > .vscode-settings-list`（設定、クライアントの各タブ）と `.server-sub-tab-body`（サーバーのレジスタ・モニタリング）で、外側の `.server-tab-content` はスクロールさせない。クライアントの保存の欄（「元に戻す」「保存」）は、設定のタブにだけ、サーバーと同じ位置（下）に出す
- **サーバーのタブ**: サーバーを選ぶと、右側に「設定 / レジスタ / モニタリング / 証明書」のタブが出る（`ServerSubTab`。選んでいるタブは `ServerPanel` が持ち、サーバーを選び直しても保つ）。レジスタとモニタリングは、選んだサーバーのものだけを扱う（レジスタ専用のページはない）
  - 出すタブは `serverSubTabs(instance)`（`ServerConfigPane.tsx`）が決める: レジスタを持たないサーバー（`supportsNodePublishing` のプロトコル。OPC UA）にはレジスタとモニタリングを出さず、証明書のストアを持つサーバー（`supportsCertificates`）には証明書を出す。設定だけなら、タブの並びを出さない
  - 選んでいたタブが、選び直したサーバーにないときは、設定を出す
  - 「レジスタ」「モニタリング」の中身は、`ServerPanel` が `ServerConfigPane` に children で渡す。設定のフォームは、ほかのタブを見ている間も隠すだけ（`.server-sub-tab-hidden`）なので、入力中の内容と「保存していない変更」は消えない
- **一覧**: 上に「サーバー」、下に「クライアント」のグループ。それぞれに追加ボタン（「サーバーを追加」「接続先を追加」）。どちらも、押すとダイアログが開く（サーバーは `AddServerDialog`、クライアントは `AddClientDialog`。プロトコルを選び、クライアントは名前も付けられる）。クライアントの行は `.server-tab-item.client-tab-item`
- **選択**: `{ kind: "server" | "client", id }` で持つ。選んでいるものが消えたら、先頭のサーバー、なければ先頭のクライアントを選ぶ
  - 一覧の行（サーバー・接続先・スクリプト）は Tab で移れて、Enter / Space で選べる（`activateOnKey()`。#154 U9）。行の開始・停止のボタンは、マウスを乗せたときと、行にフォーカスがあるときに出る。ボタンの名前には、サーバー・接続先・スクリプトの名前を入れる（「Modbus TCP を開始」「Modbus TCP を削除」）
- **クライアント**: 一覧・プロトコル・履歴は `useClients()` が読み込む（一覧は 1 秒ごとに読み直す）。右側のタブ（設定 / コマンド / ポーリング / サブスクリプション。`ClientSubTab`）は `ServerPanel` が持ち、接続先を選び直しても保つ
  - サーバーの「設定 / レジスタ / モニタリング」と同じ形（タブの見た目は同じ CSS クラス `.server-sub-tabs`）。サブスクリプションは、対応するプロトコルの接続先にだけ出す
  - 最初はコマンドのタブ。画面から接続先を追加した直後だけ、設定のタブを開く（ホスト・ポートなどを入れるため）
  - 接続先の設定の要約（「ホスト: 127.0.0.1 / ポート: 502」。パスワードは出さない）を、見出しに出す。どのタブでも、どこへ送るのかが見えるようにするため。入力中の内容を出す
  - 設定の入力中の内容は `ClientDetailPane` が持つので、ほかのタブを見ている間も消えない。保存していない変更があれば、設定のタブに `*` を付ける
- **サーバー一覧**: マウント時に `GetServerInstances()` / `GetAvailableProtocols()` を読み、以後は Wails イベント `plc:server-changed` / `plc:protocols-changed` で更新する
- **サーバー追加**: `AddServerDialog` で未追加のプロトコルから選択して追加（`AddServer(protocolType, variant)`）。ダイアログは開くたびにマウントし、選択中のプロトコルを自分で持つ
- **個別操作**: 一覧の再生・停止ボタンで起動と停止、設定の右上のごみ箱で削除（起動中は削除できない）
- **設定（`ServerConfigPane`）**: `GetProtocolSchema(protocolType)` のスキーマから `DynamicField` でフォームを作る。項目はカテゴリごとにまとめる。起動中は変更できない
  - **項目の表示条件**: `ConfigField.Condition`（DTO では `showWhen`）がある項目は、指定した項目の値が一致するときだけ出す。`DynamicField.tsx` の `visibleFields(fields, values)` で絞る（サーバーの設定・接続先の設定・コマンド・ポーリング・サブスクリプションの項目で共通）
  - UnitID をサポートするプロトコルでは「UnitID 応答設定」を出す。切り替えは保存ボタンを押さなくてもすぐ反映する（画面にもそう書く）。「すべてオン」「すべてオフ」でまとめて切り替えられ、応答する数を出す（`SetDisabledUnitIDs()`。#154 U19）
  - 親からは ref の `save()` / `revert()` で、保存していない変更を保存・破棄できる
- **保存していない変更の確認**: 設定を変更したまま、別のサーバー・クライアントへの切り替え・選択中のサーバーの起動・接続先の追加・別の画面への移動（`App.tsx`）をしようとすると `UnsavedChangesDialog` を出す。`ServerPanel` の `requestAction()` が「変更があれば確認してから実行する」をまとめている。Esc は「キャンセル」（#154 U6）サーバーとクライアントの右側は、どちらも ref の `save()` / `revert()` と `onDirtyChange` を持つ
- **画面のテスト**: `frontend/e2e/server-panel.spec.ts`（クライアントは `client-panel.spec.ts` など。e2e の `openClient(page, 名前)` で通信画面を開いて接続先を選ぶ）

#### RegisterListView.tsx
通信画面でサーバーを選んだときの「レジスタ」のタブ。そのサーバー（props の `protocolType`）のレジスタを表示する。
- タブを切り替えても設定（エリア・表示形式・表示範囲など）を保つため、サーバーを選んでいる間はマウントしたままにし、`active` が false の間は描画と読み取りを止める。別のサーバーを選ぶと作り直す。`MonitoringView` は、タブを開いている間だけマウントする
- **一覧表示**: 選択中プロトコルのメモリエリアごとのレジスタ値を 10 列の表で表示（100ms ごとに読み直す）。セルのクリックか Enter で書き込みダイアログを開く
  - ビット幅が 32bit / 64bit のときは、複数ワードを 1 つのセルにまとめて表示する
  - セルの幅は、幅 1024 の窓でも 10 列が横に収まるようにしてある（#154 U18。`app-shell.spec.ts`）
  - 列の見出しは、行の先頭のアドレスからのずれで、どのエリアも `+0` から数える（1 始まりのエリアでも。行「1」・列「+4」が 5 番地。以前は Modbus だけ `+1` から数え、ほかのプロトコルと数え方が違った。#154 U13）
  - 行の組み立て・キーによる選択の移動・値の書式は `registerList.ts` の純粋関数
- **書き込みダイアログ（`RegisterWriteDialog`）**: 一覧表示とモニタリングで共通。入力形式（10 進・16 進・8 進・2 進）を変えると入力中の値を変換する。32bit / 64bit はワードの並びに従って複数ワードに分けて書く
  - ビットの値の入れ方だけが違う: 一覧表示は ON / OFF のボタン（`bitInput="buttons"`）、モニタリングは文字（`bitInput="text"`）
  - Esc で閉じる（入力欄の外、たとえばボタンにフォーカスがあっても。#154 U7）
  - 入力は `parseRegisterInput()`（`utils/register.ts`）で読む。入力形式の数字だけ・幅に「符号付きか符号なしのどちらかとして」収まる値・ビットは 0 / 1 / ON / OFF / TRUE / FALSE。読めない入力・空欄・範囲外・書き込みの失敗は、書かずに理由をダイアログの中に出す（以前は `12abc` を 12 として書き、失敗は console にしか出なかった。#154 MD7）
- **1オリジンアドレス表示**: `area.oneOrigin` が true のエリアはアドレス表示を+1（内部値は0ベースを維持）
- **「ワード.ビット」のエリア**（`area.bitsOf` があるエリア）: サーバーの「レジスタ」「モニタリング」のタブ（一覧表示・モニタリング項目の追加）では、メモリエリアの選択肢に出さない。ワードのエリアを選び、**ビット幅で「1bit」を選ぶ**と、そのエリアを読み書きする（`selectableAreas()` / `bitViewAreaOf()`。「1bit」は、ビットのエリアが対になっているワードのエリアにだけ出る）
  - 一覧表示は 1 行に 1 ワード分の 16 ビットを並べる（列は `.00`〜`.15`、行と開始アドレスはワードの番号）。16bit と切り替えても、同じワードが先頭に来る
  - モニタリングの項目は、ビットのエリアの ID（`CIO_BIT`）で保存する
  - マッピングのダイアログ（個別・一括）でも、エリアの選択肢に出さない。**変数の型に合わせて、読み書きするエリアを決める**（`mappingAreaFor()`）: BOOL なら、選んだワードのエリアをビットごとに見るエリア（アドレスは `100.05` の形）、ほかの型ならワードのエリア。保存する `memoryArea` は、実際に読み書きするエリアの ID（BOOL なら `CIO_BIT`）
    - 「ビット幅」の列に、型で決まる大きさを出す（`mappingWidthLabel()`: `1bit` / `16bit` / `32bit` / `64bit` / `5 ワード`。選べない）。BOOL ではワードの並びを選べない
    - BOOL をワードのエリアに保存してあったマッピングは、開いたときにビットごとに見るエリアに読み替える（アドレスは、もともとビットの番号なので変えない）
  - 変数一覧のマッピングの列などでは、アドレスを `100.05` の形で表示する
  - ワードのエリアと対になっていないビットのエリア（Modbus のコイル、FINS のアップフラグ）は、これまでどおり別のエリアとして出す
- **アドレスの変換**: 表示と入力の変換は `frontend/src/utils/address.ts`（`formatAddress()` / `parseAddress()`）、入力欄は `AddressInput`。画面ごとに `oneOrigin` や `bitsOf` を見て変換を書かない
- **16 進のエリア**（`area.hexAddress` があるエリア。SLMP の X・Y・B・W など）: アドレスを 16 進で表示・入力する（`1F`。入力は小文字・`0x` 付きでもよい）。範囲も 16 進で出す（「範囲: 0〜FFFFFF」）
  - 一覧表示は 16 列にする（`HEX_COLUMNS`。行の先頭が `0`・`10`・`20`、列の見出しが `+0`〜`+F`）。16 列の表（1bit の表示も）は、横に収まるようセルを狭くする（`.matrix-wide`）
  - アドレスを文字で入れる欄にするかどうかは `isTextAddressArea()`（「ワード.ビット」と 16 進）
- **アドレスの範囲**: アドレスを入れる場所には、エリアの範囲（`MemoryAreaDTO.size` から。「範囲: 1〜65536」「範囲: 0.00〜65535.15」のように、画面のアドレスの書き方で）を出す。範囲外なら、入力欄を赤くして理由を出し、保存・追加を止める。関数は `addressRangeText()` / `addressRangeError()`、表示は `AddressRangeHint`
  - レジスタの一覧表示: 開始アドレスの下に範囲を出す。範囲外を入れたら、最後のページに合わせる。範囲の表示は、入力欄の下に重ねて出す（高さを取らせると、その欄だけほかの欄とずれる）
  - モニタリング項目の追加: まとめて追加する最後の項目まで収まるかを見る
  - マッピング設定・一括マッピング編集: 変数が占める大きさの分を見る（`mappingRange()`: BOOL は 1 ビット、ほかはワード数。ビットのエリアに BOOL 以外を置くときはワード数 × 16 ビット）。サーバーにも、クライアントの接続先にも効く。一括編集は、範囲外の件数を下に出す
  - 検査は画面だけ（REST API や `UpdateVariableMappings()` を直接呼べば、範囲外も保存できる。その場合は、これまでどおり黙って動かない）
- **数値の変換**: ワードの結合・分解・書式は `frontend/src/utils/register.ts`、選択肢は `frontend/src/constants/register.ts`。画面ごとに書かない
- **画面のテスト**: `frontend/e2e/register-panel.spec.ts`

#### MonitoringView.tsx
通信画面でサーバーを選んだときの「モニタリング」のタブ。任意のレジスタを登録してリアルタイム監視・書き込みができる。
- **Props**: `server: ServerInstanceDTO`（選んでいるサーバー）
- **表示する項目**: 項目はアプリ全体で 1 つの並びとして保存してあり（`GetMonitoringItems()`）、そのうち選んだサーバーのものだけを出す。項目の追加も、そのサーバーに対して行う（プロトコルの選択はない）。並べ替えは、全体の並びの中での位置で指定する
- **項目と現在値**: `useMonitoringItems(memoryAreasByProtocol, autoRefresh)` が持つ。自動更新が有効な間は 100ms ごとに読み直す
- **プロトコル別メモリエリア**: `memoryAreasByProtocol: Record<string, MemoryAreaDTO[]>` でプロトコルごとにエリア一覧をキャッシュ
- **項目追加ダイアログ（`AddMonitoringDialog`）**: 開始アドレスと個数を指定してまとめて追加できる
- **行（`MonitoringRow`）**: ビット幅・ワードの並び・表示形式を行ごとに変更できる。左端のつまみをドラッグして並べ替える（@dnd-kit 使用）
- **サーバー変化の検出**: `protocolTypesKey = serverInstances.map(i => i.protocolType).join(',')` でサーバー構成変化を効率的に検出してエリアを再取得
- **API 呼び出し**: `ReadWords(item.protocolType, item.memoryArea, ...)` など全 API に `protocolType` を渡す
- **画面のテスト**: `frontend/e2e/monitoring.spec.ts`

#### VariableView.tsx
`VariableView.tsx` は変数一覧と行の操作だけを持ち、各ダイアログは別ファイルのコンポーネントに分かれている（以下の説明は、ダイアログの分も含めた変数画面全体のもの）。
- **ダイアログの作り**: 各ダイアログはフォームの state を自分で持ち、`VariableView` に常にマウントされる。開くときは ref の `open()`（`MetaEditDialog` / `MappingDialog` は対象の変数、`ValueEditDialog` は `openRow(row)`）を呼ぶ。閉じているときは `null` を返す
  - 常にマウントしているのは、閉じても入力内容を保持するため（変数追加ダイアログはキャンセルしても入力が残る）
  - 親は `ref.current?.isOpen()` で開閉を調べ、ダイアログが開いている間は行のキーボード操作を止める
  - Esc で閉じる処理は各ダイアログが `useEscapeKey` で持つ
- **データ型を選ぶフォーム**: 入力欄は `DataTypeFields`、入力内容は `DataTypeFormValue`（`variableTypes.ts`）で共通。型の文字列との変換は `buildDataTypeFromForm()` / `parseDataTypeToForm()` を使い、ダイアログごとに組み立てない
  - ダイアログごとの違いは props で渡す: 変数追加は「初期値」の行（`scalarExtra`）。構造体型のフィールドは、この欄ではなく、構造体型のダイアログの表で選ぶ
- **共有するデータ**: `dataTypes` / `structTypes` / `variables` / `serverInstances` / `memoryAreasByProtocol` は `VariableView` が読み込み、props で渡す。保存後の再読み込みは `onChanged`（`loadVariables` / `loadStructTypes`）で行う
- **画面のテスト**: `frontend/e2e/variable-dialogs.spec.ts` が各ダイアログの動きを確認する。ダイアログを変更したら実行する
- **データ型サポート**: スカラー型・配列型・構造体型（詳細は「変数管理とデータ型システム」）
- **変数表示**: 構造体フィールドと配列要素をフラット化して行単位で表示
  - 展開/折りたたみ機能（構造体・配列のヘッダー行）
  - アドレスオフセット計算（フィールド・要素ごと）
- **行の操作**: 値のセルのクリックで値の編集、マッピングのセルのクリックでマッピング設定、右クリックメニューで編集・マッピング・削除
  - キーボード: 矢印キーで移動と展開、Enter で値の編集（見出し行は展開）、Insert で追加、F2 で編集、M でマッピング、Delete で削除、メニューのキーか Shift + F10 で右クリックメニュー
  - 右クリックメニュー（`role="menu"`）: 開くと最初の項目にフォーカスがあり、↑ / ↓ で選んで Enter。Esc・Tab で閉じて、開いた行にフォーカスを返す（以前は Esc で閉じず、背景が残ってほかの操作を受け付けなかった。#154 U8）
- **変数メタデータ編集**: 右クリックメニューの「編集」または F2 で、変数の名前・データタイプを変更可能
  - データタイプ変更時は値をデフォルト値にリセット（マッピングは保持）
  - OPC UA サーバーが起動中の場合はノード再構築のため `OnNodePublishingUpdated()` を呼び出す
  - バックエンド: `VariableStore.UpdateMetadata()` → `PLCService.UpdateVariable()` → `App.UpdateVariable()`
- **値編集ダイアログ**:
  - 入力中は文字のまま持ち、「更新」を押したときに `finalizeValue()`（`utils/valueInput.ts`）で型に合わせて読む。読めない入力は書かずに、場所（`[2].speed`）と理由をダイアログの中に出す（以前は 1 文字ごとに読み直して、`-5` が 5、`abc` が 0 になった。#154 U1）。変数追加の初期値も同じ読み方（#154 U2）
  - 再帰的エディタで複雑なデータ構造に対応
  - 構造体配列要素は折りたたみ可能（`StructArrayElementEditor`）
  - 数値入力は10進、16進（0x）、2進（0b）対応
- **プロトコルマッピング**: 変数を、追加済みの複数サーバーのメモリアドレスにマッピング可能
  - マッピングダイアログのプロトコル選択は `GetServerInstances()` で取得した追加済みサーバーから生成
  - メモリエリア選択は `memoryAreasByProtocol[m.protocolType]` で取得
  - 2行表示レイアウト（ヘッダ行 + コントロール行）。列の幅は中身によらず等分（`flex: 1 1 0; min-width: 0`）、固定幅の列（ビット幅・削除ボタン）は見出しと入力で同じ幅にする（接続先の長い名前で列がずれていた。#154 U12）
  - マッピング競合警告: 他の変数と同じレジスタを使用している場合、ダイアログ内と変数一覧の両方に警告を表示
  - **マッピング先**: `GetMappingTargets()` が返すサーバーとクライアントの接続先（`protocolType` は `client:<接続先の ID>`、選択肢は「接続先: 名前（プロトコル）」）。接続先のエリアは `GetMemoryAreas("client:<ID>")`。マッピング列には接続先の名前（`label`）で出す
  - **同期の状態**: 接続先にマッピングした変数があるときだけ、`GetVariableDeviceStatuses()` を 500ms ごとに読み、値の右に「通信エラー」「書き込み未反映」「マッピング不可」を出す（ホバーで理由）
  - **マッピング列の表示**: レジスタマッピング（`protocol:area:addr`、area は `MemoryArea.shortName`）とノード公開設定（`opcua(R/W)` 等）をカンマ区切りで両方表示
  - **NodeID の表示**: マッピングダイアログ・一括マッピング編集で、`GetNodeAddresses(protocolType, variableIds)` でプロトコルの実装から取得した値（`nodeAddresses` state）を表示する。フロントエンドで NodeID を組み立てない。`error` がある変数は理由を表示し、公開を有効にした保存を止める
  - **ダイアログを開く際に `loadServerInstancesAndAreas()` を再実行**: マウント後に追加されたサーバーも「プロトコル公開設定」セクションに反映
  - `loadServerInstancesAndAreas` は `useCallback` で定義し、マウント時・ダイアログオープン時の両方から呼び出す
- **一括マッピング編集**: ツールバーの「一括マッピング編集」ボタンで全変数のマッピングをテーブル形式で一括設定
  - プロトコルを選択すると全変数が一覧表示され、まとめて編集・保存できる
  - **レジスタ型プロトコル**（Modbus など）: メモリエリア / アドレス（空欄=そのプロトコルのマッピング削除） / ワードの並び / 文字の並び（STRING を含む型の行だけ）をテーブル表示。マッピングのない変数の並びは、プロトコルの既定
  - **ノード公開型プロトコル**（OPC UA など、`SupportsNodePublishing=true`）: 公開チェック / アクセスモード / NodeID をテーブル表示
  - アドレス重複検出: `findBulkRowConflicts()` で同じメモリエリア内のアドレス範囲重複を検出し、該当行をオレンジハイライト・入力欄のボーダーをオレンジに・⚠アイコン表示。重複件数バナーをダイアログ下部（スクロール外・ボタン上）に固定表示
  - 保存時に他プロトコルのマッピングを保持（`variable.mappings.filter(m => m.protocolType !== bulkProtocol)`）
  - **保存するのは、開いたとき（プロトコルを選んだとき）から変わった行だけ**（`utils/bulkRows.ts` の `changedBulkRows()`）。ノード公開型は `UpdateVariableNodePublishings()` で 1 回にまとめる（サーバーがノードを作り直すのも 1 回）。以前は全部の行を 1 つずつ保存し、OPC UA の起動中は、そのたびに公開変数の全部を計画し直して、3000 個で 6.3 秒かかった（いまは 0.1 秒。#154 PCP6）
- **OPC UA 公開設定表示**: `formatNodePublishings()` で有効な NodePublishing を `opcua(RO)` / `opcua(WO)` / `opcua(R/W)` 形式にフォーマットして変数一覧の「マッピング」列に追加表示
- **構造体型管理**: 構造体型の登録・編集・削除機能
  - 編集時は既存の定義を読み込んでフォームに展開（`parseDataTypeToForm()`）。型名は変更できない
  - スクロール対応（多数のフィールドを持つ構造体に対応）

#### ScriptPanel.tsx
JavaScript（goja）でPLC動作を記述。
- **構成**: 左にスクリプトの一覧（開始・停止ボタン）、右に選択したスクリプトの編集欄（`ScriptEditPanel`）、その下にコンソール
  - 一覧の点: 実行中は緑、停止中は灰色。実行中でも直前の実行がエラーなら赤い点と「エラー」の文字（ホバーで内容の 1 行目）。`ScriptDTO.error`（`ScriptEngine.RunError()`）から出し、エラーが起き始めた・解消したときに `plc:scripts-changed` で描き直す（以前は正常なものと同じ緑だった。#154 U10）
  - 選択は ID（`selectedId`）で持ち、表示するスクリプトは一覧から引く（実行中かどうかなどが古くならないようにするため）
  - 編集欄は入力中の内容を自分で持ち、`key` にスクリプトの ID を渡して選び直すたびに作り直す
- **コンソール**: スクリプトの出力はすべてここに出る（タイムスタンプ・スクリプト名付き、自動スクロール、クリアボタン）
  - `console.log()` の出力、警告（`[WARN]`、黄色）、エラー（`[ERROR]`、赤）。種類は `ConsoleLogDTO.level`（`log` / `warn` / `error`）
  - スクリプトごとの「最後のエラー」の表示はない（エラーはコンソールで見る）
  - Wails イベント `plc:console-log-added` で 1 件ずつ受け取る（ポーリングしない）
- **1 回実行**: 編集欄の「1 回実行」ボタンで、入力中のコードを保存せずに 1 回だけ実行する（`RunScriptOnce`）。結果（`=> 値` または `完了`）とエラーは、スクリプト名「1 回実行」でコンソールに出る
- **操作のエラー**: 保存・削除・開始・停止に失敗したときは、コンソールの上にエラーを表示する（次の操作が成功すると消える）
- **画面のテスト**: `frontend/e2e/script-panel.spec.ts`
- **const/let対応**: スクリプトコードをIIFEでラップして再宣言エラーを回避
- **スクリプトの API**（`internal/infrastructure/scripting/api.go`）: 以前は `plc.readVariable()` などの関数だったが、`vars` / `clients` / `iec` に替えた（互換は残していない）
  - レジスタを直接読み書きする関数はない。変数をレジスタにマッピングして、変数を読み書きする
  - **`vars`**: 変数の値を、プロパティとして読み書きする（goja の Proxy）。`vars.Counter`、`vars["Sensor" + i]`、`vars.Counter = 1`
    - 構造体・配列の変数は、値の代わりに Proxy を返す（`structProxy` / `arrayProxy`）。`vars.Motor1.speed = 100`、`vars.Values[1] = 5` のように、入れ子のまま書ける。読むたび・書くたびに変数ストアを通る（値を手元に写さない）
    - 配列の添字は外部インデックス（`ARRAY[1..3]` なら 1〜3）。`length`・`for...of`・`[...vars.Values]` も使える
    - `"Counter" in vars`（あるかどうか）、`Object.keys(vars)`（名前の一覧）。`delete vars.X` はエラー
    - 構造体・配列を代入すると、まるごと書く（`vars.M1 = {speed: 1}`）。まるごと読んでふつうの値にするのは `vars("M1").read()`
    - console.log などが黙って調べに来る名前（`toJSON` / `then` / `toString` など。`ignoredProp()`）は、ない変数・フィールドでもエラーにせず undefined を返す
    - `console.log()` に Proxy を渡すと、中身の値を出す（`plainValue()`）
  - **`vars("名前")`**: 値のほかの操作。`.name`、`.read()`、`.write(v)`、`.status()`（接続先にマッピングした変数の同期の状態 `{ state, writePending, error, client }`。マッピングしていなければ `null`）。名前は `"Motor1.speed"` や `"Values[1]"` のようにフィールド・要素まで書ける（呼んだ時点で、あるかを確かめる）。変数の名前とぶつからないよう、値のプロパティとは分けている
  - **失敗したらスクリプトのエラー（例外）**: 変数がない・フィールドがない・添字が範囲外・型に合わない値を書いた・64 ビットに収まらない BigInt を書いた・接続先がない・`iec` に読めない文字列を渡した、のどれも。黙って `undefined` を返したり、何もしなかったりはしない
    - エラーは `[ERROR]` としてコンソールに出る（スクリプトの `try` / `catch` で受け取れる）。文面は「`vars: 変数 "X" がありません`」の形（先頭は `vars:` / `clients:` / `iec.関数名(...)`）。足すときは `scriptAPI.throw()` を使う
  - **LINT / ULINT は、いつも BigInt**: LINT / ULINT の値を BigInt で返す（構造体のフィールド・配列の要素にあるものも）。ほかの整数・実数は Number。書くときは、BigInt と Number のどちらも受け付ける（構造体・配列の中の BigInt も）。64 ビットに収まらない BigInt はエラー
    - 例: `vars.counter = vars.counter + 1n`。BigInt は Number と混ぜて計算できない（`x + 1` は TypeError。`x + 1n` か `x + BigInt(y)` と書く）。比較（`x > 100`）は混ぜてよい
  - **`iec`**: TIME / DATE / TIME_OF_DAY / DATE_AND_TIME の文字列と数値の変換。`iec.parseTime()` / `formatTime()`（ミリ秒）、`parseDate()` / `formatDate()`（Unix 秒）、`parseTimeOfDay()` / `formatTimeOfDay()`（ミリ秒）、`parseDateAndTime()` / `formatDateAndTime()`（Unix 秒）。変数の値は文字列なので、計算するときは `vars.T = iec.formatTime(iec.parseTime(vars.T) + 1000)` のように書く（以前の `readTimeMs()` などの、読んで変換する関数はない）
  - **`clients("名前")`**: 外部の機器へ送る。接続先がなければエラー（`ClientSender.HasClient()`）。`.send(command)`（保存したコマンドを名前で指定）、`.sendHex(hex)`（16 進で指定）。応答かタイムアウトまで待って `{ status, error, values: [{ label, value, word?, bit? }], sent, received, elapsedMs, summary, label }` を返す。保存したコマンドが見つからない・16 進が読めないときは、例外にせず `status: "error"`。名前が重なれば追加した順で最初のもの。履歴の `label` は「スクリプト「名前」: コマンド名」（実装は `plc_service_client_script.go` の `scriptClientSender`、エンジンへは `ScriptEngine.SetClientSender()` で渡す）
    - `.polling.start()` / `.polling.stop()` / `.polling.running`: 通信画面のポーリングの開始・停止と同じ（`StartClientPolling()` / `StopClientPolling()`。どちらも、すでにその状態なら何もしない）。`stop()` は送信中のリクエストが終わるまで待つ。`running` は読むたびに調べる（読み取り専用）。失敗したらスクリプトのエラー

### Wailsバインディング

`app.go`でフロントエンドに公開するメソッドを定義。`wails generate module`でTypeScript型定義を自動生成。

主要API:
- **サーバー管理**:
  - `GetServerInstances()`: 全サーバーインスタンスの一覧（protocolType, displayName, variant, status）を取得
  - `AddServer(protocolType, variantID)`: 新しいサーバーインスタンスを追加
  - `RemoveServer(protocolType)`: サーバーインスタンスを削除
  - `StartServer(protocolType)`, `StopServer(protocolType)`: サーバーの起動/停止
  - `GetServerStatus(protocolType)`: サーバーのステータス取得
  - `GetProtocolSchema(protocolType)`: プロトコルのスキーマ（バリアント、フィールド定義）を取得
  - `GetServerConfig(protocolType)`: 特定サーバーの設定を取得
  - `UpdateServerConfig(dto)`: サーバー設定を更新（`ServerConfigDTO.protocolType` で対象を指定）
  - `GetAvailableProtocols()`: 追加可能なプロトコル一覧を取得
  - `GetNodeAddresses(protocolType, variableIDs)`: 公開変数のノードアドレス（OPC UA なら NodeID）と、公開できない場合の理由を取得
  - `GetSerialPorts()`: 利用可能なシリアルポート一覧を取得（設定画面の選択肢）
- **UnitID 設定**:
  - `GetUnitIDSettings(protocolType)`, `SetUnitIDEnabled(protocolType, unitId, enabled)`: UnitID 応答設定
  - `GetDisabledUnitIDs(protocolType)`, `SetDisabledUnitIDs(protocolType, ids)`: 無効 UnitID の一括管理
- **メモリ操作**（全て `protocolType string` を第1引数に取る）:
  - `GetMemoryAreas(protocolType)`: メモリエリア一覧を取得
  - `ReadBits(protocolType, area, address, count)`, `WriteBit(protocolType, area, address, value)`
  - `ReadWords(protocolType, area, address, count)`, `WriteWord(protocolType, area, address, value)`
- **モニタリング**:
  - `GetMonitoringValues()`: レジスタ以外の項目（変数・接続先の値）のいまの値
  - `GetMonitoringItems()`, `AddMonitoringItem()`, `UpdateMonitoringItem()`, `DeleteMonitoringItem()`, `MoveMonitoringItem()`, `ReorderMonitoringItem()`, `ClearMonitoringItems()`
- **変数管理**:
  - `GetVariables()`, `CreateVariable()`, `UpdateVariableValue()`, `DeleteVariable()`: 変数CRUD操作
  - `UpdateVariable(id, name, dataType)`: 変数の名前・データ型を変更
  - `UpdateVariableFieldValue(id, fieldPath, value)`: 構造体フィールド・配列要素を部分更新（`fieldPath` は `.field` / `[添字]` の連結。添字は外部インデックス）
  - `GetDataTypes()`: サポートされているデータ型一覧を取得
  - `GetStructTypes()`, `RegisterStructType()`, `UpdateStructType()`（フィールドを置き換える。使っている変数は残る）, `DeleteStructType()`: 構造体型管理
  - `GetVariableMappings()`, `UpdateVariableMappings()`: 変数のプロトコルマッピング設定
  - `UpdateVariableNodePublishing(variableID, protocolType, dto)`: ノード公開設定（公開するか・アクセスモード）。アクセスモードは `read` / `write` / `readwrite`（空なら `readwrite`）だけ、プロトコルはノードを公開するもの（`SupportsNodePublishing`）だけ。ほかは断る（以前は黙って保存した。#154 MD17）
  - `UpdateVariableNodePublishings(protocolType, updates)`: いくつもの変数の公開設定をまとめて保存する（公開できない変数が 1 つでもあれば、何も保存しない。サーバーへの知らせは 1 回）
- **スクリプト**:
  - `GetScripts()`, `GetScript()`, `CreateScript()`, `UpdateScript()`, `DeleteScript()`: スクリプトCRUD操作
  - `StartScript()`, `StopScript()`, `RunScriptOnce(code)`: スクリプト実行制御（`RunScriptOnce` は、渡したコードを保存せずに 1 回だけ実行する）
  - `GetIntervalPresets()`: 実行周期の選択肢
  - `GetConsoleLogs()`, `ClearConsoleLogs()`: コンソールログの取得・クリア
- **プロジェクト**:
  - `ExportProject()`, `ImportProject()`: プロジェクトのファイルへの保存・読み込み
- **クライアント**（外部の機器へつなぐ側）:
  - `GetClientProtocols()`: クライアントとして使えるプロトコル（接続先の設定項目・コマンドの定義）
  - `GetClients()`, `AddClient(protocolType, name)`, `UpdateClient(id, name, settings)`, `RemoveClient(id)`, `DisconnectClient(id)`: 接続先の管理
  - `BuildClientRequest(protocolType, commandID, params)`: コマンドと項目の値からリクエストを組み立て、16 進の文字列で返す
  - `SendClientRequest(id, requestHex)`: 16 進で指定したリクエストを送る。タイムアウト・例外応答などは結果の `status`（`ok` / `exception` / `timeout` / `error`）で返す
  - `GetClientCommandLogs()`, `ClearClientCommandLogs()`: 送ったコマンドの履歴（新しい順、最大 200 件）
  - 保存したコマンド: `GetClientSavedCommands(id)`, `AddClientSavedCommand(id, input)`, `UpdateClientSavedCommand(id, commandID, input)`, `RenameClientSavedCommand(id, commandID, name)`, `RemoveClientSavedCommand(id, commandID)`, `SendClientSavedCommand(id, commandID)`（`input` は `ClientSavedCommandInputDTO`: `mode` が `build` なら `commandId` / `params`、`hex` なら `request`）
  - `GetClientPolling(id)`: ポーリングの状態（周期・実行中か・周回数・読み取り項目と最後の結果）
  - `AddClientPollItem(id, commandID, params, format)`, `UpdateClientPollItem(id, itemID, commandID, params, format)`, `RemoveClientPollItem(id, itemID)`: 読み取り項目（`Pollable` のコマンドだけ。1 つの接続先に 50 個まで）
  - `SetClientPollInterval(id, ms)`（50〜3600000）, `StartClientPolling(id)`, `StopClientPolling(id)`
  - `SetClientFailThreshold(id, n)`（1〜100、既定 3）: 読み取りが続けて何回失敗したら、マッピングした変数を「通信エラー」にするか
  - `BrowseClient(id, parent)`: 接続先の機器が持つアドレス（OPC UA ならノード）のうち、`parent` の子（空なら、いちばん上）。項目は `address` / `name` / `kind` / `detail` / `hasChildren` / `selectable` / `fields`
  - `GetClientSubscription(id)`: サブスクリプションの状態（間隔・監視中か・全体の状態・監視項目と最後に届いた値）
  - `AddClientSubscriptionItems(id, params)`（1 回の入力から、いくつも足されることがある）, `RemoveClientSubscriptionItem(id, itemID)`, `SetClientSubscriptionInterval(id, ms)`, `StartClientSubscription(id)`, `StopClientSubscription(id)`
  - `GetMappingTargets()`: 変数をマッピングできる先（サーバーと、マッピングできる接続先）
- **証明書**（`kind` は `server` か `client`）:
  - `GetCertificates(kind, protocolType)`, `SetCertificateTrusted(kind, protocolType, thumbprint, trusted)`, `DeleteCertificate(kind, protocolType, thumbprint)`
  - `GetVariableDeviceStatuses()`: 接続先にマッピングした変数の同期の状態（`state`: `""`（まだ読めていない）/ `ok` / `comm_error` / `invalid` / `stopped`、`writePending`、`error`）
- **HTTP API 設定**:
  - `GetHTTPAPIPort()`: 現在のHTTP APIポート番号を返す
  - `SetHTTPAPIPort(port)`: ポートを変更してHTTP APIサーバーを再起動（1024〜65535、設定ファイルに永続化）。新しいポートで待ち受けられなければ、いまのサーバーを動かしたままエラーを返し、設定ファイルも変えない
  - `GetHTTPAPIStatus()`: ポート・待ち受けているか・待ち受けられなかった理由（起動のときにポートが使われていると、API は止まっている）・指定できるポートの範囲（`minPort` / `maxPort`）

### 変数管理とデータ型システム

#### IEC 61131-3準拠のデータ型

変数は以下のデータ型をサポート：

1. **スカラー型**:
   - 整数: SINT(8bit), INT(16bit), DINT(32bit), LINT(64bit), USINT, UINT, UDINT, ULINT
   - 浮動小数点: REAL(32bit), LREAL(64bit)
   - 論理: BOOL
   - 文字列: STRING[n] (固定長、nはバイト数)
   - 時間・日付: TIME, DATE, TIME_OF_DAY, DATE_AND_TIME
     - TIME: 時間間隔（"T#1h30m45s" など、内部はミリ秒int32で2ワード保存）
     - DATE: 日付（"D#2024-01-01" など、内部はその日の0時0分0秒のUnix秒uint64で4ワード保存）
     - TIME_OF_DAY: 1日の中の時刻（"TOD#12:30:15" など、内部はミリ秒uint32で2ワード保存）
     - DATE_AND_TIME: 日付と時刻（"DT#2024-01-01-12:30:15" など、内部はUnix秒uint64で4ワード保存）

2. **配列型**: `ARRAY[開始..終了] OF 要素型`（IEC 61131-3 形式）
   - 例: `ARRAY[0..9] OF INT`, `ARRAY[1..5] OF MyStruct`
   - 多次元配列は `ARRAY[0..2, 0..4] OF INT`（最大 3 次元まで画面から作れる）
   - 値は入れ子の配列で持つ。画面の表示とフィールドパスの添字は外部インデックス（`ARRAY[1..3]` の先頭は `[1]`）
   - 旧形式（`ARRAY[INT;10]`、`ARRAY[ARRAY[INT;5];3]`）も読める（開始インデックスは 0）。画面からは新しい形式で作る

3. **構造体型**: カスタム定義可能
   - フィールドはスカラー、配列、構造体のいずれか
   - 再帰的なネストに対応
   - ワードオフセットは自動計算

#### 変数の名前

- `variable.CheckName()`（`name.go`）: 空・前後の空白・`.` `[` `]`・制御文字を含む名前は、作れない・変えられない（`CreateVariable()` / `UpdateMetadata()`）。名前のあとに「.フィールド」「[添字]」を続けて書く場所（スクリプトの `vars("Motor1.speed")`・HTTP API の `/api/values`・OPC UA の NodeID）で、名前とパスを取り違えるため（以前は作れた。#154 HC22）
  - 名前を変えない編集（型だけの変更）は確かめない。プロジェクトに残っていた使えない名前の変数は、読み込むときに読み飛ばし、アプリ全体のログに警告を出す（ほかの読めない変数と同じ）

#### 変数の内部構造

- **フラット化表示**: 構造体フィールドと配列要素を行単位で展開
- **アドレスオフセット**: 各フィールド・要素のワードオフセットを計算して表示
- **展開/折りたたみ**: 構造体・配列のヘッダー行で子要素の表示を制御
- **再帰的編集**: ネストされたデータ構造を再帰的に編集可能

#### 値の変換（`ConvertValue()`、`internal/domain/variable/conversion.go`）

変数に書く値は、どの経路（画面・スクリプト・REST API・OPC UA・プロジェクトの読み込み）も、ここで型に合わせる。

- **整数型**: その幅に「符号付きか符号なしのどちらかとして」収まる値だけを受け付ける（INT なら -32768〜65535）。符号なしの範囲の値は、ビットの並び（2 の補数）として読む（INT の 65535 は -1）
  - 画面の 16 進の入力（`0xFFFF`）や、スクリプトでカウンターが 32767 を超えたとき（PLC と同じように -32768 に回る）のため
  - それより大きい・小さい値と、小数のある値（1.7）は、エラーにする（以前は黙って切り詰めていて、INT に 70000 を書くと 4464 になった）
  - LINT / ULINT は、10 進の文字列も受け付ける（JSON の数値で桁を落とさないため）
- **REAL**: float32 に収まらない値はエラー（以前は +Inf になった）
- **TIME / DATE / TIME_OF_DAY / DATE_AND_TIME**: 読めない文字列はエラー（以前はそのまま持ち、レジスタには 0 を書いた。#154 HC6）。読み方は `ParseTIME()` など
  - TIME: `T#` か `TIME#`（大文字・小文字どちらも）、符号（`T#-5s`）、単位（d・h・m・s・ms。大文字も）を大きい順に 1 回ずつ、間に `_` を置いてよい。小数はミリ秒に丸める。int32 に収まらない値（`T#25d`）・単位でない文字はエラー（以前は符号を落とし、あふれ、余分な文字を無視した。#154 HC4）
  - TIME_OF_DAY / DATE_AND_TIME の時刻は `時:分[:秒[.小数 3 桁まで]]`。小数を浮動小数点で計算しない（以前は 0.6% の値が 1ms ずれた。#154 HC5）。余分な文字はエラー。DATE / DATE_AND_TIME は 1970 年以降。長い書き方（`TIME_OF_DAY#`・`DATE#`・`DATE_AND_TIME#`）も読む
  - レジスタの値を文字にするときは、どの値でも読み戻せる文字にする（TIME_OF_DAY は 1 日で割った余り、DATE / DATE_AND_TIME は 9999-12-31 23:59:59 まで）。読み戻せない文字にすると、変数への反映が止まる
  - スクリプトの `iec.format*()` は、型に収まらない数をエラーにする
  - テスト: `time_conversion_test.go`
- **STRING[n]**: n バイトを超えたら切る。複数バイトの文字（日本語など）の途中では切らない（n バイトより短くなることがある。以前は途中で切って、正しくない UTF-8 になった）。n は 1〜65535（`STRING[0]` などは型として読まない）
  - 長さを指定しない `STRING`（画面からは作れない。HTTP API・古いプロジェクトから来る）は、IEC 61131-3 の既定の `STRING[80]` と同じに扱う（`variable.DefaultStringLength`。40 ワード）。以前は 1 ワードと数えるのに、レジスタには長さ付きで何ワードも書いて、隣の変数を上書きした（#154 HC14）
- **構造体**: 構造体にないフィールドの名前はエラー（`{"sped": 5}`。以前は黙って捨て、ほかのフィールドが既定値に戻った。#154 HC12）。書かなかったフィールドは既定値
- **変数の作成**: 初期値を指定したのに変換できなければ、エラーにする（スカラー・配列・構造体のどれも。初期値がなければ既定値。以前は、変換できない初期値も黙って既定値にしていた。配列・構造体は #154 HC11 まで）
  - プロジェクトの読み込みでは、値だけが読めない変数は、変数とマッピングを残して既定値にし、アプリ全体のログに警告を出す
- **型の大きさの上限**: 1 つの変数・構造体型は 1,048,576 ワードまで（`variable.MaxVariableWords`。`CheckWordCount()` が、値を作る前に、掛け算であふれないように数える）。以前は `ARRAY[0..999999999] OF LREAL` の変数 1 つでメモリを使い切れた（#154 HC16）
- **フィールドパス**（`parseFieldPath()`）: 読めないパス（添字が整数でない `[x]` `[1.9]` `[]`、閉じていない `[1`、名前が空の `a..b`）はエラー。以前は読めない添字を 0 として、`[0]` に黙って書いた（#154 HC13）
- テスト: `conversion_test.go` の `TestConvertValue_IntegerRange` / `TestConvertValue_RealRange` / `TestConvertValue_RangeInsideStructAndArray`

#### プロトコルマッピング

変数を複数プロトコルのメモリアドレスにマッピング可能：
- 各マッピングは `protocolType`, `memoryArea`, `address`, `endianness`, `byteOrder` を指定
- フィールド・要素のアドレスは自動計算（ベースアドレス + オフセット）
- **並び**（マッピングごと。`variable.Order`。値とワード列の変換は、どれもこれを受け取る）
  - `endianness`（画面は「ワードの並び」）: 2 ワード以上の数値・時間のワードの並び。`big` は上位ワードが先、`little` は下位ワードが先
  - `byteOrder`（画面は「文字の並び」）: STRING の 1 ワードの中の文字の並び。`big` は先の文字が上位バイト（`"AB"` → `0x4142`）、`little` は下位バイト（`0x4241`。MELSEC）。構造体のフィールド・配列の要素の STRING にも効く。画面は、STRING を含む型のときだけ選ばせる（`usesString()`）
  - **既定はプロトコルが決める**（`protocol.MappingOrderProvider` をサーバーかクライアントのファクトリーに実装する。#154 PCP1・PCP2）: FINS・Host Link は下位ワードが先・上位バイトが先、SLMP・MC プロトコルは両方とも下位が先、実装しないプロトコル（Modbus）は両方とも上位が先。`GetMappingTargets()` の `defaultEndianness` / `defaultByteOrder` で画面に渡し、画面は新しく足すマッピングと、プロトコルを選び直したマッピングに入れる。以前は、どのプロトコルでも上位が先で、オムロン・三菱の慣習どおりの HMI をつなぐと DINT・REAL・文字列が化けた
  - `UpdateVariableMappings()` は、並びを省いたマッピング（HTTP API）をマッピング先の既定にする。`big` / `little` 以外は断る
  - **保存済みのマッピングの読み方は変えない**: `byteOrder` を足す前に保存したマッピング（項目がない）は、上位バイトが先のまま読み、保存し直しても項目を足さない（プロジェクトの互換）。画面と API に返すときは、空の並びを `big` と書いて返す（`orderValue()`。読んだものをそのまま送り返したとき、プロトコルの既定に置き換わらないように）
  - テスト: `variable/byte_order_test.go`、`application/mapping_order_test.go`、`internal/protocols/mapping_order_test.go`（組み込みのプロトコルの既定）、画面は `slmp.spec.ts`
- **競合警告**: 複数の変数が同じレジスタに割り当てられた場合、ワーニングを表示（保存は可能）
  - ダイアログ内: 各マッピング行の下に `.mapping-conflict-warning` で警告メッセージ
  - 変数一覧: マッピング列の先頭に `.mapping-conflict-icon` で ⚠ アイコン（ホバーでツールチップ）
  - 同一レジスタに複数変数をマッピングした場合の動作は未定義（last-writer-wins、読み取りは非決定的）

### 主要 DTO

`internal/application/dto.go` に定義:
- **`ServerInstanceDTO`**: サーバーインスタンス一覧表示用（`protocolType`, `displayName`, `variant`, `status`）
- **`ServerConfigDTO`**: サーバー設定の取得/更新用（`protocolType`, `variant`, `settings`）
- **`ServerSnapshotDTO`**: Export/Import 用の単一サーバースナップショット
- **`MonitoringItemDTO`**: `protocolType` フィールドを含む（どのサーバーのアドレスかを示す）
- **`ProjectDataDTO`**: `Servers []ServerSnapshotDTO` にマルチサーバー構成を保存。レジスタのスナップショットは含まない（バージョンフィールドなし）

### 設定ファイル

アプリケーションの設定は以下の場所に保存されます：
- 設定フォルダは `appconfig.Dir()` / `appconfig.Path(name)`（`internal/infrastructure/appconfig`）で決める。フォルダ名を直接書かない
  - 設定フォルダがまだなく旧名のフォルダ（`%APPDATA%\PLCSimulator`）がある場合は、初回だけ直下のファイルをコピーして引き継ぐ（旧フォルダは残す）
  - 環境変数 `KARAKURI_CONFIG_DIR` で保存先を差し替えられる。`internal/application` のテストは `TestMain` で一時フォルダに差し替え、実際の設定を書き換えない
  - **同じ設定フォルダを使う Karakuri は 1 つだけ起動する**（`main.go` の `acquireInstanceLock()`。設定フォルダのパスから名前を作った、Windows の名前付きミューテックス）。2 つ目は、メッセージボックスを出して起動しない。2 つが同じファイルに書き合うと、片方の変更が黙って消えた（#154 PCP11）。設定フォルダが違えば（画面のテスト用の開発サーバーなど）、いくつでも起動できる
    - Wails の `SingleInstanceLock` は使わない（効くのがウィンドウを作るときで、それより前の `NewApp()` で設定ファイルを読み書きするため）
  - **設定ファイルは `appconfig.WriteFile()` で書く**（同じフォルダの一時ファイルに書いてから置き換える。書いている途中で落ちても壊れない）
  - 設定フォルダの中のフォルダは `appconfig.SubDir(name, 以前の場所)`（初めて使うときに、以前の場所から中身を引き継ぐ）
- **モニタリング設定**: `%APPDATA%\Karakuri\monitoring_config.json`
  - 登録したモニタリング項目（プロトコルタイプ、メモリエリア、アドレス、ビット幅、エンディアン、表示形式）
  - 読めないファイルは、`monitoring_config.json.broken-<日時>` に移して残し、項目なしで始める（アプリ全体のログに警告）。保存の失敗は、起き始めたときと戻ったときだけログに出す（出どころ「設定ファイル」）。以前は、どちらも黙って捨て、壊れたファイルを空の項目で上書きした（#154 MD8。`monitoring_file_errors_test.go`）
- **OPC UA の証明書のストア**: `%APPDATA%\Karakuri\pki`（サーバー）・`pki-client`（クライアント）
- **HTTP API 設定**: `%APPDATA%\Karakuri\httpapi_config.json`
  - `{"port": 8765}` 形式で保存。UI または `SetHTTPAPIPort()` で変更すると自動更新

## テストの構成

- **データ競合を作らない**: テストは CI で競合検出（`-race`）を有効にして実行される。ゴルーチンに渡す値は、あとで書き換えられるオブジェクトのポインタではなく、その時点の値のコピーにする
  - 変数ストア（`VariableStore`）が返す変数と、リスナーに渡す変数は、その時点の内容のコピー。ストアの中の変数は、ロックの中でしか読み書きしない。値（配列・構造体）は書き換えず、更新のたびに新しい値に差し替える
  - 構造体型の定義を引く `TypeResolver` は、ストアの外では `VariableStore.TypeResolver()`（引くたびにロックを取る）を使う。`VariableStore` 自身は `TypeResolver` を実装しない。ストアのメソッドの中（ロック済み）では `s.unlocked()` を使う（`sync.RWMutex` は同じゴルーチンから重ねて取れないため）

- **ホスト側のテストはフェイクのプロトコルで動かす**: `protocoltest.NewFactory()` を `PLCService.RegisterFactory()` に登録する。`internal/application` と `internal/infrastructure` のテストは、実際のプロトコルの実装を使わない
- **REST API**（`internal/infrastructure/httpapi/server_test.go` / `handlers_test.go`）: `httptest` でハンドラーを直接呼ぶ。エンドポイントを追加・変更したらここに足す。`openapi.json` と `routes()` のパス・メソッドが一致しているかも確かめる（`TestOpenAPI_MatchesRoutes`）
- **変数とレジスタの同期**（`internal/infrastructure/adapter/variable_datastore_test.go`）: 複数の変数にまたがる書き込み、同時の書き込み、行き来しないこと
  - 同じメモリを指すエリア（`MemoryArea.BitsOf`）の間の反映は `variable_datastore_shared_test.go`（ワードのエリアと、それをビットごとに見るエリアを持つフェイクの DataStore を使う）
- **組み込みの構成での確認**（`internal/protocols/integration_test.go`）: アプリと同じように `protocols.Factories()` を登録した `PLCService` に、実際の Modbus TCP / OPC UA のクライアントからつなぐ。サーバーの起動・停止をまたいだ状態（レジスタ、UnitID の設定）、変数との同期、プロジェクトの読み込みを確認する。**プロトコルを足したら、ここにそのプロトコルの確認を足す**
- **FINS**（`internal/protocols/fins/`）: `fins_test.go` / `area_test.go` はフレームのバイト列と、自分のサーバーへの接続で確認する。`client_test.go` は、応答を決められるフェイクの相手（UDP のソケット・TCP の待ち受け）で、遅れて届いた応答・壊れた応答・FINS/TCP のエラー・タイムアウト後のつなぎ直しを確認する
- **SLMP**（`internal/protocols/slmp/slmp_test.go`）: 要求のフレームのバイト列と応答（マニュアルの例を含む）、自分のサーバーへの接続（TCP / UDP × 3E / 4E）、全デバイスの最後の番号の読み書き、フェイクの相手（遅れた応答・壊れた応答・タイムアウト）
- **Modbus**（`internal/protocols/modbus/`）: `tcp_transport_test.go` は実際に TCP でつないで確認する。`rtu/rtu_test.go` は仕様書の既知のフレームで CRC / LRC を確認し、同じリクエストを RTU と ASCII の両方で処理して結果が一致することを確認する
  - **TCP / RTU / ASCII のサーバーは、リクエストの個数を仕様どおりに確かめる**（`rtu/processor.go` の `checkRequest()`）: 個数が 0・上限（FC01 / 02 は 2000、FC03 / 04 は 125、FC15 は 1968、FC16 は 123）を超える・バイト数が個数と合わないものは例外 03、開始アドレス + 個数が 65536 を超えるものは例外 02。オフにした UnitID は、これより先に確かめる（応答しない）。テストは `rtu_test.go` の `TestProcess_QuantityLimits`
    - データが短すぎるリクエスト（RTU / ASCII は、CRC / LRC が合っているもの）は、TCP / RTU / ASCII のどれも例外 03（`Processor.RespondBody()`。以前は RTU / ASCII だけ、読めないフレームとして黙って捨てた。#154 PS6。テストは `rtu/short_request_test.go`）。ブロードキャスト・オフにした UnitID には応答しない
    - TCP だけのこと（`TestTCP_InvalidRequestsGetExceptions` / `TestTCP_ClosesOnBadLength`）: MBAP の長さが 2 未満か 254 を超えるフレームは、区切りを信用できないので接続を閉じる。プロトコル ID が 0 でないフレームは読み捨てる。1 つの接続のリクエストは、届いた順に 1 つずつ処理する
  - `rtu_adapter_test.go` は、RTU / ASCII のサーバーと同じ組み立て（`rtu.Processor` → `RTUDataStoreAdapter` → `ModbusDataStore`）に、全部のファンクションコードと例外を通す（`rtu` のテストはフェイクの受け手を使うため）
  - `rtu/serial_test.go` は、COM ポートなしでシリアルの送受信を確かめる。サーバーはポートを `PortOpener`（`rtu/port.go`。中身は `internal/protocols/serialport` の別名）で開くので、テストではメモリ上のフェイクのポート（`fakePort`。実際のポートと同じく、タイムアウトしたら `Read` が `(0, nil)`、閉じたら error）を渡す（`newRTUServer` / `newASCIIServer`）。フレームの区切り・壊れたフレーム・Stop → Start を確認する
  - RTU のフレームの区切り（`SerialManager.ReadFrame()`）: ファンクションコードからリクエストの長さがわかるとき（FC01〜06・0F・10）は、その長さが届いて CRC が合った時点で 1 つのフレームにする（後ろに続けて届いたバイトは次に回す）。わからないときは、バイトが届かなくなった時点まで。無音の時間（3.5 文字時間）だけで厳密に区切らないのは、USB シリアル変換器が受信したバイトをまとめて渡し、フレームの途中に間が空くことがあるため
  - ASCII のフレームの区切り（`ASCIISerialManager.ReadFrame()`）: ':' から CR LF まで。フレームの途中で ':' が来たら、前のフレームは途中で切れたものとして捨て、そこから受け直す（#154 PS2）。タイムアウトは文字と文字の間（1 秒。Modbus over Serial Line 2.5.2.1）で、フレーム全体の時間ではない（以前は 1 秒で受け取れない長いフレームを捨てた。#154 PS3）
  - 読めないフレーム（CRC / LRC が合わない・短い）のログは、起き始めたときと、読めるフレームが届くようになったとき（その間の数を添えて）だけ出す（`rtu/badframe_log.go`。ボーレートが違うと、届くフレームがすべて読めず、1 つずつ出すとアプリ全体のログが埋まる。#154 PS4）
  - **ポートが使えなくなったとき**（USB シリアル変換器を抜いたなど）: 読み取りがエラーになったら、ポートを閉じて、1 秒おきに開き直す（`rtu/reconnect.go`。ログに「使えなくなりました」「開き直しました」を 1 回ずつ出す）。ライブラリは通信エラー（フレーミング・パリティ）では読み取りを失敗にしないので、`Read` のエラーは「ポートが使えなくなった」として扱う。閉じずに読み直すと、エラーがすぐ返り続けて CPU を 1 コア使い切り、挿し直しても同じハンドルでは読めない
  - **Stop は、待っている読み取りが終わってからポートを閉じる**（最長で 1 回の読み取りの時間。RTU も ASCII も 100ms）。読み取りの途中で閉じると、Windows ではポートが 50〜200ms ほど使用中のまま残り、止めてすぐの Start が「Serial port busy」で失敗する（実機で確認）。フェイクのポートは、読み取りの途中で閉じられたかを記録する
  - 実際の COM ポートでの試験: `rtu/serial_hw_test.go`（配線・RTU と ASCII の読み書き・応答の時間）と `rtu/serial_hw_unplug_test.go`（手で抜き差しする）、`internal/protocols/integration_serial_hw_test.go`（Karakuri の Modbus RTU / ASCII・FINS の Host Link・MC プロトコル（シリアル）のサーバーに、同じプロトコルのクライアントからつなぐ。ポーリングと変数マッピングも）。COM ポートを取り合うので、パッケージをまたいで流すときは `go test -p 1` にする。2 つのポートをクロスでつなぎ、環境変数 `KARAKURI_SERIAL_PAIR`（`COM4,COM6` の形。サーバー側, マスター側）を設定したときだけ動く（CI では飛ばす）。抜き差しは `KARAKURI_SERIAL_UNPLUG=1` も要る。CPU の使い方は OS の側（`Get-Process rtu.test` の `TotalProcessorTime`）で見る（Go の `runtime/metrics` の CPU 時間は、システムコールの中の時間を数えない）
- **OPC UA**（`internal/protocols/opcua/`）: 実際の OPC UA クライアントでつなぐ。`host_integration_test.go` は実際の変数ストアを使う（他のテストはフェイクの変数ストアを使うため、変数ストアが持つ値の型や型変換を通らない）
- 設定フォルダに書き込むパッケージのテストは、`TestMain` で `KARAKURI_CONFIG_DIR` を一時フォルダに向ける
- **プロジェクトのファイルの互換**（`internal/protocols/project_compat_test.go`）: `testdata/projects/` の各ファイル（そのバージョンのアプリで保存したもの。いまは `v0.0.48.json`・`v0.0.51.json`・`v0.0.52.json`（モニタリングに変数・接続先の値が入った）・`v0.0.53.json`（マッピングに文字の並び `byteOrder` が入った）。v0.0.48 は、OPC UA のセキュリティの項目が既定値で増えるので `v0.0.48.expected.json` と比べる。どれも、構造体の中の LINT を文字列で保存し直すようになったので `expected.json` がある）を読み込んで保存し直し、元と同じになることを確かめる。読み込みは、読めない変数・構造体型・コマンドなどを黙って読み飛ばすので、エラーにならないだけでは足りない
  - 置いたファイルは書き換えない（利用者の手元にあるファイルの代わり）。保存の形を変えて、保存し直したものが元と違うのが正しいときは、期待する内容を `<名前>.expected.json` に置く
  - 保存の形を変えたら、新しいバージョンのファイルを足す: `KARAKURI_WRITE_PROJECT_FIXTURE=v0.0.49 go test -run TestWriteProjectFixture ./internal/protocols`（全プロトコルのサーバーと接続先・全部の型の変数・構造体型・マッピング・公開・スクリプト・モニタリングを、既定値でない値で作る）
- **後片付けの漏れ**（`internal/protocols/leak_test.go`）: サーバーの起動・停止、クライアントの送信・切断・削除、ポーリングとサブスクリプションの開始・停止、スクリプトの開始・停止を 20 回くり返して、ゴルーチンが増えないことを確かめる（Modbus TCP・FINS・SLMP・OPC UA）。シリアル（Modbus RTU / ASCII・Host Link・MC プロトコル）は、実機の試験 `TestHW_NoGoroutineLeak_Serial`（`integration_serial_hw_test.go`。`KARAKURI_SERIAL_PAIR` を設定したときだけ）
- **長時間運転**（`internal/protocols/soak_test.go`。#159）: サーバー 4 つ（Modbus TCP・FINS・SLMP・OPC UA）・自分のサーバーへのポーリングと変数の同期・OPC UA のサブスクリプション・スクリプトを動かし続け、一定の間隔でゴルーチン・ヒープ・周回の数を記録する。記録のたびに、どれも動き続けているか（周回・同期した変数・通知・カウンターが進む、読み取りと同期の状態が ok、アプリ全体のログにエラーがない）を、終わりに、ゴルーチンとヒープが増え続けていないかを確かめる
  - 環境変数 `KARAKURI_SOAK`（`1h` など）を設定したときだけ動く。記録の間隔は `KARAKURI_SOAK_SAMPLE`（既定 1m）。`KARAKURI_SOAK=1h go test -run TestSoak -timeout 2h -v ./internal/protocols`
  - CI では、毎晩 1 回、Linux で競合検出を有効にして 1 時間流す（`.github/workflows/soak.yml`。Actions の画面から、時間を指定して手で流すこともできる）。記録は実行の要約に出る
- **1 回の要求の上限の表**（#159）: 上限のちょうど（通る）と 1 つ超え（断る）を、サーバーの処理に直接フレームを渡して確かめる。Modbus は `rtu/rtu_test.go` の `TestProcess_QuantityLimits`、FINS は `fins/limits_test.go`（読み出し 999 個・書き込みと複合読み出しはフレームの最大長 2012 バイトまで・エリアの最後）、SLMP は `slmp/limits_test.go`（一括 960 / 7168 点・ランダム読み出し 192 点・ランダム書き込み（ビット）188 点・デバイスの最後）と `slmp/random_write_limit_test.go`（ランダム書き込み（ワード）の式）
- **ベンチマーク**（`internal/protocols/bench_test.go`）: 主な経路（Modbus TCP の読み書き・変数の書き込み・OPC UA の読み取り）を、変数 100 個をマッピングした状態で測る。ふだんの `go test` では流れない。`go test -run '^$' -bench . -benchmem ./internal/protocols`
  - CI は、ベンチマークを 1 回ずつ流して、壊れていないかだけを見る（`-benchtime=1x`）。速さは比べない（GitHub の実行環境は、速さが 1〜2 割ぶれる）。遅くなる作りは、回数で確かめるテストで見つける
  - 2026-11-17 の開発 PC（i7-11800H）: 保持レジスタ 125 個の読み取り 20µs、100 個の書き込み 0.29ms（変数 100 個と FINS の DM に反映）、変数 1 つの書き込み 3µs、OPC UA の読み取り 45µs
  - 大きいもの（`bench_large_test.go`）: 構造体 10000 個の配列の要素 1 つ・レジスタ 1 ワードの書き込み、OPC UA の起動中の公開の保存（1 つずつ・まとめて）
  - 変数の数に比例して増えること（2 乗で増えないこと）は、`internal/infrastructure/adapter` の `BenchmarkVariableBackedDataStore_WriteWords`（変数 100 個と 1000 個で、1 変数あたりの時間を比べる）で見る
- **プロパティベーステスト**（`pgregory.net/rapid`。#155）: 入力をランダムに作り、どの入力でも成り立つべき性質を確かめる。失敗したら、rapid が小さくした例と再現の指定（`-rapid.failfile`）を出す。ふだんは 100 通り、探すときは `go test -run TestProperty ./internal/domain/variable -rapid.checks=20000`
  - 変数の値（`domain/variable/property_test.go`）: ランダムな構造体型（DAG）・1〜3 次元の配列（開始の添字は 0 以外も）・全部のスカラー型の値を、両方の並びでワードにして読み戻すと元の値・ワード数は型のワード数・`ConvertValue` しても変わらない。時間と日付の文字の往復、TIME の別の書き方、整数の範囲（Go の整数と JSON の数）
  - 生成器（ランダムな構造体型・配列・スカラーの型と値）は `domain/variable/variabletest`（テストだけが import する）
  - 変数とレジスタの同期（`adapter/property_test.go`）: ランダムな型の変数を、ワードのエリア・それをビットで見るエリア・別のビットのエリアに、ランダムな並びで重ならないように置き、変数への書き込み・ワードでの書き込み・ビットでの書き込みをランダムに並べる。どの変数もメモリと一致し、書いた範囲に重ならない変数は変わらない
  - 接続先との同期（`adapter/device_sync_property_test.go`。ステートフル）: 変数への書き込み・機器の側の変更・ポーリングの 1 周・送っている間の変更・書き込みの失敗・ワードの並びの変更をランダムに並べる。機器が先（読む前・マッピングを変えたあと読み直す前は書かない）・書けないエリアに書かない・落ち着いたら変数と機器が一致・変数だけが書かれたなら変数の値、機器だけが変わったなら機器の値が残る（両方ならどちらか）
    - 機器の内容は、変数の値にしてから書き直した形（`canon()`）で比べる（BOOL のワードの 2 など、変数では作り直せない内容があるため）
  - アドレスの書き方（各プロトコルの `address_property_test.go`。Modbus・FINS・SLMP）: どのエリア・どの番号（最後まで）・どのビットの位置でも、PLC の書き方（大文字・小文字・前のゼロ・空白・別名の前の文字）で書いたものを、正しいエリアとアドレスに読む（逆の向き、読めたものが範囲に収まることは `FuzzParseAddress`）
  - 画面（`utils/address.property.test.ts`、fast-check）: アドレスの表示と入力の往復・表示が 1 通りに決まる・別の書き方、マッピングの重なりの判定がビットを数え上げたモデルと一致する・範囲の検査を通ったものがはみ出さない
    - **fast-check 5 の `fc.assert` は Promise を返す。`it` を async にして `await fc.assert(...)` と書く**（待たないと、失敗しても「処理されない例外」になるだけで、テストは通る）
    - 境目（隣り合う 2 つ）のような、まれにしか出ない入力は、生成を小さい範囲に寄せるか回数を増やす（100 通りでは、重なりの判定の `<` を `<=` にしたものに気づかなかった）
  - シリアルのフレームの切り出し（`fins/hostlink_property_test.go`・`slmp/mc_serial_property_test.go`。Host Link と、MC プロトコルの形式 4 / 5 × サムチェックあり / なし）: 届いたバイトがどこで分かれて届いても応答は同じ。ごみ・途中で切れたフレームのあとに正しいフレームが届いたら、最後の応答は、正しいフレームだけのときと同じ
    - 形式 5 のごみは、DLE で終わらず DLE ETX を含まないものだけ（DLE で終わると次の DLE STX が「重ねた DLE + STX」に、DLE ETX で終わると次の 2 バイトがサムチェックに読める。形の上で見分けられない）
  - モデルとの比較（`domain/protocol/sparse/property_test.go`）: 遅延確保のメモリを、ふつうの配列と比べる（ワード・ビット・ビットの位置からのワードの読み書き。確保しているページは 0 でないワードのあるページだけ）
  - プロジェクトの往復（`application/project_property_test.go`）: ランダムな構造体型・変数（どの型の、どの値も）・マッピング・スクリプトを、保存して（JSON にして）読み込み、また保存すると同じ
    - これで見つけて直した: 多次元配列・構造体の中の LINT / ULINT を、保存は JSON の数で書き、読み込みは float64 で読んでいた（2^53 を超える桁が落ち、ULINT の最大値を持つ構造体は、範囲外として変数ごと既定値になった）。保存は `stringify64()` で文字列に、読み込みは `VariableDTO.UnmarshalJSON()` で数を int64 / uint64 のまま読む（以前のファイルも桁を落とさない）。テストは `project_lint_test.go`
  - 失敗の記録（`testdata/rapid/`）は git に入れない（ミューテーションテストでも書かれる）。不具合が見つかったら、直して、小さくした例をふつうのテストに書く
  - 生成器は、型から値を直接作る（型を選び直して探す作りにすると、rapid が例を小さくするときに同じ型しか出なくなり、値を作れない）
- **ミューテーションテスト**（テストが、わざと壊したコードに気づくか。#157）: go-gremlins（`go install github.com/go-gremlins/gremlins/cmd/gremlins@latest`。Windows で動き、作業コピーは書き換えない）。CI では流さない（Modbus のパッケージだけで 30 分かかる）。テストを足したとき・境界の比較を変えたときに、手元でパッケージごとに流す
  - 流し方: `gremlins unleash ./internal/domain/variable -S l --timeout-coefficient 5`（生き残ったものだけを出す）。1 つの中身を見るのは `--mutant <ID> --output-diff-statuses l`
  - 2026-12-18 の結果（殺せた割合）: variable 87%・adapter 72%・modbus/rtu 84%・modbus 82%・fins 86%・slmp 83%。生き残ったもののうち、意味のあるものにテストを足した（`variable/boundary_test.go`・`adapter/variable_datastore_edges_test.go`・`modbus/client_bounds_test.go`・`fins/edges_test.go`・`slmp/edges_test.go`）
  - 生き残ったものの多くは、結果の変わらない（等価な）ミュータント: 範囲の検査を 2 度するうちの後ろのもの、`layoutVersion++` を `--` にするもの（変わったことは同じ）、`x |= y` を `x = y` にするもの（最初は 0）など。表示の式は優先順位どおりに読む（`a && b && c` の最初の `&&` を `||` にしたものは `(a || b) && c`）
  - FINS（と Host Link）は、時間を待つテストがあり、殺せるかが実行ごとに少し揺れる（数個）
- **ファズテスト**（各プロトコルの `fuzz_test.go`）: 外から届くバイト列を読む処理に、でたらめな入力を与えて、panic しないこと（panic するとアプリ全体が落ちる）と、出力の形が正しいこと（応答がフレームとして読める・RTU の応答は 256 バイト以内など）を確かめる
  - 対象: サーバーがリクエストを処理する入口（FINS / SLMP の `handler.handle()`、Host Link / MC プロトコル（シリアル）の `receive()`、Modbus の `rtu.ParseRequest` → `Process`・TCP のサーバーの `serve()`・TCP のフレームの読み取り）と、クライアントが応答を解釈する処理（`decodeResponse()` など。リクエストも、利用者が 16 進で入れたものがそのまま来るので、両方をでたらめにする）、MC プロトコルの ASCII の変換、OPC UA のリクエスト本体の読み取り
  - ふだんの `go test` では、種（`f.Add`）と `testdata/fuzz/` に残った入力だけを流す（CI でも流れる）。探すときは、パッケージごとに 1 つずつ `go test -run '^$' -fuzz='^FuzzHandler$' -fuzztime=1m ./internal/protocols/fins` のように流す
  - 見つかった入力は `testdata/fuzz/<関数名>/` に書かれる。不具合なら直して、その入力は残す（次から毎回流れる）。確かめ方の誤りなら、確かめ方を直して入力を消す
- **同時の接続**（各プロトコルの `concurrency_test.go`）: 1 つのサーバーに複数のクライアントを同時につなぎ、それぞれが自分の受け持ちのアドレスに書いては読む。応答が取り違えられないこと・どの書き込みも反映されることを確かめる（競合は CI の `-race` で見つける）
  - FINS（UDP / TCP）・SLMP（TCP / UDP × 3E / 4E を混ぜる）・Modbus TCP（他社製の simonvetter/modbus のクライアント。UnitID の応答設定を同時に切り替え続ける）・OPC UA（実際の変数ストア。同じ構造体の別のフィールドへの同時の書き込み・ホストの側の変数の更新も同時に走らせる）
  - FINS と SLMP は、読み書きの最中に Stop しても固まらず、また Start できることも確かめる（`TestStopDuringTraffic`）
- **アドレスの書き方と、単位をまたいだ読み書き**: 書き方は各プロトコルの `address_test.go`（と `FuzzParseAddress`）。HTTP API を通して、全部のレジスタ型のプロトコルで、ワードの中のビットの書き込み・ビットのデバイスへのワードの書き込みが変数に反映すること、最後のビットまで書けることを `internal/protocols/memory_address_test.go` で確かめる。範囲と同期の決まりは `internal/infrastructure/httpapi/handlers_memory_test.go`（フェイク）
- **他社製のクライアント**（各プロトコルの `interop_*_test.go`）: Karakuri のサーバーとクライアントは同じコードでフレームを作るので、同じ読み違えをしていても自分同士の試験では見つからない。別の作者のライブラリからつないで確かめる: OPC UA は gopcua/opcua、FINS は l1va/gofins、SLMP は future-architect/go-mcprotocol、Modbus TCP は simonvetter/modbus（Modbus だけは `interop_*` のファイルがなく、`modbus/tcp_transport_test.go`・`modbus/concurrency_test.go`・`internal/protocols/integration_test.go` がこのライブラリのクライアントでつなぐ）
  - 逆向き（Karakuri のクライアントから、他社製のサーバーへ）: Modbus TCP は simonvetter/modbus の `NewServer`（`modbus/interop_simonvetter_server_test.go`。FC01〜06・15・16 の読み書き・例外応答・UnitID）、OPC UA は gopcua の `server`（`opcua/interop_gopcua_server_test.go`。複数のノードの Read・Write・Browse・ないノード）。以前は、自分のサーバーと自作のフェイクとしか試していなかった（#154 MD9）
    - FINS（gofins の `NewPLCSimulator`）は使わない: DM のアドレスをバイトの位置として扱い（実機とずれる）、通信のエラーで `log.Fatal` する。SLMP（go-mcprotocol）にはサーバーがない
  - テストだけで使う（`go.mod` の require に入るが、exe には入らない。`go list -deps .` で確かめられる）
  - **プロトコルの慣習**（`internal/protocols/interop_conventions_test.go`・`interop_conventions_fins_test.go`。#156）: DINT・REAL・LINT・LREAL・STRING の変数を、並びを指定せずに（プロトコルの既定で）マッピングし、他社製のクライアントが、そのプロトコルでふつうに使う読み方で読み書きする。`TestMappingOrder_ProtocolDefaults` は Karakuri が決めた並びと比べるだけなので、決めた慣習そのものの誤りには気づかない
    - Modbus は simonvetter の 32 / 64 ビットの関数（既定の上位ワードが先・上位バイトが先）、SLMP は go-mcprotocol の応答のデータをそのままリトルエンディアンで、FINS は gofins の `ReadString`（上位バイトが先）と、下位ワードが先に組み立てたワード
    - 他社製のライブラリは、最後のアドレスを超える要求・1 回で読める個数を超える要求を、送る前に自分で断るものが多い（simonvetter・pymodbus）。それはフレームを直接送るテスト（`TestTCP_InvalidRequestsGetExceptions` など）で確かめる
  - **Python の他社製のクライアント**（`internal/protocols/interop_python_test.go`、スクリプトは `testdata/python/`）: pymodbus・fins（Joseph Ryan 作）・pymcprotocol・asyncua。2 ワード以上の値の読み方を、ライブラリ自身が持っている（fins の `'di'` `'r'` は下位ワードが先、pymcprotocol の `randomread` のダブルワードは下位ワードが先、pymodbus の `convert_from_registers` は上位ワードが先）。asyncua は、暗号化したエンドポイント（ポリシーごと）とユーザー名でつなぎ、匿名・違うパスワードが断られることも確かめる
    - **CI では流さない**（Python とライブラリの版で結果が変わるため）。環境変数 `KARAKURI_PYTHON`（ライブラリを入れた Python）があるときだけ動く。手順はテストのファイルの先頭。ライブラリの版は `testdata/python/requirements.txt` で固定
    - プロトコルの慣習・既定の並び・クライアントの読み方を変えたら、手元で流す

## 新プロトコル追加手順

プロトコル固有のコード（プロトコルタイプの値、設定、メモリエリア、アドレス書式など）はすべて `internal/protocols/<name>/` に置く。ホスト（`internal/application`, `internal/infrastructure`, `app.go`）とフロントエンドはプロトコル名や固有の値を持たず、能力フラグ（`ProtocolCapabilities`）・スキーマ（`GetConfigFields()`）・`MemoryArea` の属性・`NodeAddressResolver` だけで動く。

1. `internal/protocols/<name>/` を作成し、以下を実装:
   - `factory.go`: `ServerFactory`（プロトコルタイプの定数もここで定義する）
   - `server.go`: `ProtocolServer`（ノード公開型なら `NodePublishingAware` / `NodeAddressResolver` も。UnitID を持つなら `UnitIDConfigurable` も）
   - `datastore.go`: `DataStore`（レジスタを持たないなら空の実装）
2. `internal/protocols/protocols.go` の `Factories()` に追加する
3. `internal/protocols/integration_test.go` に、実際のクライアントからつなぐ確認を足す
4. **ホスト・フロントエンドの変更不要** - スキーマと能力フラグから自動生成
5. クライアント（外部の機器へつなぐ側）にも対応するなら、`protocol.ClientFactory` / `protocol.Client`（`internal/domain/protocol/client.go`）を実装し、`protocols.ClientFactories()` に追加する
   - 接続先の設定項目（`ConnectionFields()`）とコマンドの定義（`Commands()`）は `ConfigField` で返す。画面はサーバー設定と同じ `DynamicField` で入力欄を作る
   - 読み取りのコマンドには `Pollable: true` を付ける（ポーリングに使える）。読み取った値をビット・ワードで返すなら `ResultValue.Bit` / `Word` にも入れ、コマンドに `WordValues: true` を付ける（画面で 10 進・16 進などの表示形式を選べる。付けなければ `Value` の文字列をそのまま出す）
   - 16 進で直接入れる欄に出す説明と入力例は、`protocol.RequestHelpProvider`（`RequestHelp()`）で返す
   - 項目の値を読む関数（数値・ワードやビットの並び）は `internal/domain/protocol/fields` のものを使う（プロトコルの実装同士は import しない）
   - シリアルポートを使うなら、`internal/protocols/serialport` の部品を使う（`Opener` でポートを開く処理を差し替えられるようにする。サーバーの読み取りは `Loop`。クライアントは `Conn`（最初の送信で開く・1 つずつ送る・失敗したら閉じる。`Exchange()` に 1 回の送受信を渡す）と `Wait`（応答を待つ間の読み取り。取り消し・期限切れ・ポートのエラーを結果の状態と文にする）で、受け持つのはフレームの形と応答の終わりの見分け方だけにする（以前は 3 つのプロトコルに同じ骨組みを写していた。#154 MD6）。設定の項目と検証は `ConfigFields` / `ApplySettings` / `Validate` / `ToMap`。テストは仮想のヌルモデムケーブル `Line` でサーバーとクライアントをつなぐ）。プロトコルをまたいで使うシリアルの部品は、ここに置く
   - ほかの項目の値によって出し分ける項目には `ConfigField.Condition` を指定する
   - `ConfigField.Type` に `"password"` を使うと、入力を隠す欄になる（閉じた設定の要約にも出さない）。`"textarea"` は複数行の欄
   - `"rows"` は行を足せる表。列は `ConfigField.Columns`（`"text"` / `"number"` / `"select"`）、`Max` は行の数の上限、`Default` は行の並び。値は行の並び（列の `Name` をキーにした map の配列）で、プロトコルの実装は `fields.Rows(params, 名前)` で読む。画面は `FieldControl` の `RowsField`（行の追加は最後の行を写す。行の操作は `utils/rows.ts`）
   - 入力欄の値を機器のアドレスの一覧から選べるようにするなら、クライアントで `protocol.BrowsableClient`（`Browse(parent)`: 子の一覧）を実装し、選ばせたい項目の `ConfigField.Browse` に `protocol.BrowseValues`（値を持つアドレスだけ）か `protocol.BrowseAll`（どれでも）を指定する。`BrowseEntry.Fields` に、選んだときに入力欄に入れる内容を項目の名前ごとに入れる（なければ `Address` を入れる）
   - 値の変化の通知（サブスクリプション）に対応するなら、ファクトリーで `protocol.SubscriptionClientFactory`（監視項目の入力項目・入力から監視項目を作る）、クライアントで `protocol.SubscribingClient`（`RunSubscription()`）を実装する。`RunSubscription()` は ctx が取り消されるまで戻らず、つながらない・切れたときは状態を知らせてから自分でつなぎ直す。`onEvent` は同時に呼ばない
   - 変数をマッピングできるようにするなら `protocol.MappableClientFactory`（エリア・1 回で読み書きできる個数・読み書きのリクエスト）も実装する。機器の側で書けないエリアは `ReadOnly` にする
   - `Send()` は通信の失敗を error ではなく `CommandResult.Status` で返す。タイムアウトしたら接続を閉じる（遅れて届く応答と取り違えないため）。次の `Send()` でつなぎ直す

実装するときの決まり:

- サーバーのオブジェクトは、サーバーを削除するまで使い回される。`Start()` / `Stop()` は何度も呼ばれるので、`Stop()` のあとにもう一度 `Start()` できるようにする
- `CreateServer()` に渡される DataStore は、変数と同期する包み（`VariableBackedDataStore`）。クライアントの書き込みは、必ず渡された DataStore に書く（自分で作った DataStore に直接書くと、変数に反映されない）
- プロトコルの処理で panic すると、アプリ全体が落ちる（別プロセスではない）。外から来たデータは長さと範囲を確かめてから使う
  - 外から来たデータを読む関数を足したら、`fuzz_test.go` にファズテストも足し、手元で 1 分ほど流す
  - 送る前に長さを確かめている関数でも、関数の中で長さを確かめる（呼ぶ側が増えたときに落ちないように）
- **メモリエリアの大きさは、プロトコルで指せる最大にする**（特定の機種の実機の大きさに合わせない。どの機種のつもりのクライアントにも、範囲外を返さないようにするため）
  - 大きさは、リクエストのアドレスの欄の幅から決める（FINS はアドレスが 2 バイトなので、1 つのエリアで 65536 ワード）。同じ種別コードをアドレスで分け合うエリアは、分けた分が上限（FINS のタイマとカウンタは、それぞれ 32768）
  - サーバーのエリアだけでなく、クライアントのコマンドの項目の範囲と、変数のマッピングのエリアも同じ大きさにする
  - 各エリアの最後のアドレスの読み書きと、終わりを超える読み書きのテストを足す
  - エリアが大きく数も多いときは、最初に全部を確保せず、書かれたところだけを確保する（`sparse.Words` を使う。FINS と SLMP の `datastore.go` を参照）
  - ビットのエリアにワード単位で読み書きする要求は、DataStore にはビットとして渡す（ビットのエリアにワードで書くと、変数と同期する包みが、書かれた範囲を取り違える）
  - 番号を 16 進で書くデバイスがあるプロトコルは、`MemoryArea.HexAddress` を付ける（画面が 16 進で表示・入力する）
  - DataStore は、ワードのエリアのビット・ビットのエリアのワードの読み書きにも対応する（`protocol.DataStore` の決まり）
  - PLC の慣習で 2 ワードの値が下位ワードから・文字が下位バイトから並ぶなら、ファクトリー（サーバーとクライアントの両方）に `protocol.MappingOrderProvider`（`DefaultMappingOrder()`）を実装する（変数のマッピングの並びの既定になる）
  - ファクトリーに `protocol.AddressParser`（`ParseAddress()`: そのプロトコルの PLC の書き方 → エリアとアドレス）を実装する（HTTP API で `D10.3` のようにアドレスを書けるようにする）。外から来る文字なので、ファズテストも足す

## 重要な実装ポイント

### 1オリジンアドレス表示

- **設計方針**: プロトコル固有の知識（どのエリアが1オリジンか）はバックエンドが保持し、フロントエンドはビュー層に持たせない
- **`MemoryArea.OneOrigin`**: `GetAreas()` が返す `MemoryArea` 構造体のフィールド。true の場合、UIでのアドレス表示を1オリジンにする
- **内部値は常に0ベース**: API (ReadWords/WriteWord等) には0ベースのアドレスを渡す。表示・入力変換のみUIで行う
- **フロントエンドの変換**: `area.oneOrigin` を参照して表示時に+1、入力時に-1。ハードコードの判定リストは持たない

### Reactコンポーネントの状態管理

- **コンポーネントの定義位置**: 関数コンポーネント内で別のコンポーネントを定義すると、再レンダリング時に新しいコンポーネントとして扱われ、`useState`などの状態がリセットされる
  - 例: `StructArrayElementEditor`は`ValueEditDialog`の外（`StructArrayElementEditor.tsx`）で定義
  - 内部で使用する関数は props で渡す
- **キーの設定**: リスト描画時は安定した`key`を設定（インデックスだけでなく、パスベースのキーを使用）

### スクリプトエンジン

- **const/let対応**: goja VMで同じプログラムを周期的に実行すると再宣言エラーが発生するため、IIFEでラップ（`wrapCode()`。コードの前に改行を入れない。入れるとエラーの行番号が 1 つずれる。#154 U11）
- **コンソールログ**: 出力はすべて `ScriptEngine.addLog()` を通る。バッファ（最大500件）に入れ、コールバック（`SetOnLogAdded`）で通知する。`ConsoleLogEntry` は scriptID・scriptName・Level・Message・At を持つ
  - 画面は、開いたときに `GetConsoleLogs()` でバッファを読み、以後は Wails イベント `plc:console-log-added` で受け取る
  - `createVM(scriptID, scriptName string)` にスクリプト識別子を渡すことで、どのスクリプトの出力かを記録
- **エラー**: コンパイルエラー・実行時のエラー・panic は、`[ERROR]` としてコンソールログに出す（スクリプトごとに保存はしない）
  - 周期実行では、同じエラーが続く間は最初の 1 回だけ出す（毎周期出すとコンソールが埋まるため）。成功を挟んでまた起きたら出し直す。エラーが出ても実行は続ける
  - 実行中のスクリプトを保存して新しいコードがコンパイルできなかった場合、スクリプトは停止し、`UpdateScript()` はエラーを返す（変更は保存される）
- **1 回実行（`RunOnce`）**: scriptID="" / scriptName="1 回実行" で、結果とエラーをコンソールログに出す。そのままコンパイルできないコード（トップレベルの `return` など）は、周期実行と同じように関数で包んで実行する
  - 10 秒（`runOnceTimeout`）たっても終わらなければ打ち切る（無限ループでも戻るように）
- **停止**: 取り消し（`cancel()`）に加えて、VM に割り込む（`vm.Interrupt()`。`runningScript.stop()`）。取り消しだけでは、実行中のコード（無限ループなど）は動き続け、保存し直すと 2 つ目が並んで走った（#154 HC8）。Go の関数（`clients(...).send()` など）の中なら、そこから戻った時点で止まる。`StopScript()` / `StopAll()` / 開始し直し（`StartScript()`）は、前の実行のゴルーチンが終わるまで待ってから戻る（最長 5 秒、`stopWaitLimit`。待つのはエンジンのロックの外）。待たないと、割り込まれる直前の書き込み（`vars.N = 1`）が、新しい実行や利用者の書き込みのあとに届くことがあった（CI でテストがときどき落ちた）
- **周期**: 0 以下は、作成・保存・開始のどれも断る（`time.NewTicker` がゴルーチンの中で panic して、アプリが落ちていた。#154 HC9）。プロジェクトファイルの周期が 0 以下なら、既定の 1 秒にして警告をアプリ全体のログに出す

### ダイアログスタイルの統一

すべてのダイアログ（変数編集、マッピング設定、構造体型管理、モニタリング追加、レジスタ書き込み）は統一されたスタイルパターンを使用：
- **`.dialog-row`**: ラベルとコントロールを横並びに配置
- **インラインスタイルを書かない**: 見た目は `App.css` のクラスで指定する（末尾の「コンポーネントのインラインスタイルから移したもの」に、画面ごとにまとめてある）。`style` で指定するのは、値が実行時に決まるものだけ（変数一覧・値の編集の字下げ、右クリックメニューの位置、モニタリングのドラッグ中の移動）
  - 既存のルール（`.dialog-row label`、`.variable-table th`、`.dialog .variable-table td input` など）より弱いセレクタでは効かない。クラスを足すときは、`.variable-table th.col-name` のように既存のルールより強いセレクタにする
  - 行の色をクラスで指定するときは、`:hover` のルール（`.variable-table tbody tr:hover`）に負けないよう、`:hover` も並べて書く
- **スクロール対応**: ダイアログ全体に `maxHeight: '80vh'` を設定し、コンテンツ領域で `overflowY: 'auto'`
- **flexboxレイアウト**: ダイアログ全体を `display: flex, flexDirection: 'column'` でレイアウト
- **テーブル内コンポーネント**: ダイアログ内の `variable-table` の `td` に含まれる `select` / `input` は `.dialog-row` が適用されないため、`App.css` の `.dialog .variable-table td select/input` セレクタで同等のスタイル（`padding: 0.5rem`, `border`, `border-radius`, `background`, `color`, `font-size`, `width: 100%`, `box-sizing: border-box`）を別途定義している

### 値編集ダイアログ

- **スクロール**: ダイアログ全体で1つのスクロール領域を使用（配列要素部分に独自スクロールを設定しない）
- **再帰的エディタ**: `renderValueEditor`（`ValueEditDialog.tsx`）は`depth`パラメータで再帰の深さを追跡し、インデントを調整
- **行単位の編集**: 行（`FlatRow`）は、値をたどるための位置（`valuePath`、0 始まり）と、バックエンドに渡すフィールドパス（`fieldPath`、外部インデックス）の両方を持つ。保存には `fieldPath` を使う

### マッピング競合検出

- **重なりは、占める場所をビットの番号にして比べる**（`utils/address.ts` の `mappingSpan()` / `spansOverlap()`。下の 3 か所で共通）。BOOL は 1 ビット（ワードのエリアに置いてもアドレスはビットの番号）、ほかの型はワードのエリアなら ワード × 16 から、ビットのエリアなら そのビットから ワード数 × 16 点。同じメモリを指すエリア（`bitsOf`）は同じものとして比べる（CIO 100 の INT と CIO 100.05 の BOOL は重なる）。以前はどれもワードの数とエリアの ID で比べ、BOOL・ビットのエリア・「ワード.ビット」のエリアで取り違えた（#154 MD1）

- **`findMappingConflicts(mapping)`** (`MappingDialog.tsx`): マッピングダイアログで各行の競合チェック
- **`getVariableMappingConflicts(variable)`** (`VariableView.tsx`): 変数一覧テーブルで各変数の競合チェック。保存済みマッピングをすべてスキャン
- **`findBulkRowConflicts(rows, protocolType)`** (`BulkMappingDialog.tsx`): 一括マッピング編集ダイアログ内のアドレス重複を検出。`addressStr` が入力されている行の占める場所（`mappingSpan()`）を求め、重なるペアを返す。空欄行は対象外。競合バナーはスクロール外（`dialog-buttons` の直前）に固定表示し、テーブルが縦にスクロールしてもバナーが見切れないようにする
- **未定義動作の注意**: 同一レジスタへの複数変数マッピングはサポート対象外。書き込みは last-writer-wins、DataStore → Variable の同期は Go マップの反復順に依存して非決定的

### 構造体型管理ダイアログ

左に型の一覧（「新しい型」も）、右に選んだ型のフィールドの表（`StructTypeDialog.tsx`）。以前は、1 つのフィールドに 4〜8 行を使う縦並びのフォームで、フィールドが増えるとスクロールが長くなったので、表にした。

- **1 フィールド 1 行**: 名前・型（スカラーと構造体型を 1 つの選択肢に。STRING はバイト長の欄が横に出る）・配列（チェックすると範囲の欄が出る）・位置（先頭からのワードのオフセット）・ワード数・行の操作（上へ / 下へ / 写す / 消す）
  - 配列の範囲は 1 つの欄に書く: `0..9`、多次元は `0..2, 0..4`（3 次元まで）、個数だけ `10` と書けば `0..9`
  - 名前の欄で Enter を押すと次の行へ（最後の行なら、行を足す）。Alt + ↑ / ↓ で行を動かす。Ctrl + Enter で保存
  - 名前が空の行は、まだ書いていない行として保存しない
- **行の計算と検査は `utils/structForm.ts` の純粋な関数**（行 ↔ データ型の文字列、範囲の読み方、検査、オフセットとワード数、行の移動と複製。テストは `structForm.test.ts`）。検査の理由は、保存を押したあとに、行の下・ダイアログの中に出す（alert は使わない）
- **登録済みの型の保存は `UpdateStructType()`**（消して登録し直さない）。変数が使っている型も変えられる
  - `variable.VariableStore.UpdateStructType()`（`struct_update.go`）: この型を中に持つ型のオフセットとワード数を計算し直し、この型を使う変数（配列の要素・ほかの構造体のフィールドとして使うものも）の値を新しい形に直す。名前の同じフィールドの値は残し（型が変わって収まらなければ既定値）、増えたフィールドは既定値、なくなったフィールドは捨てる。直した変数はリスナーに知らせる
  - フィールドが正しくない・型が循環するときは、何も変えずにエラー。ホストは、ノードを公開しているサーバーに作り直すよう知らせる
  - HTTP API は `PUT /api/struct-types/{name}`
- **型名は変えられない**（登録済みの型では、型名の欄を無効にする）
- **循環の防止**: フィールドの型に、自分と、自分を使っている型は選べない（`selectableStructs()`）。API を直接呼んでも、サーバー側が断る
- **削除**: 変数・ほかの構造体型が使っている型は消せない（配列の要素・フィールドとして使うものも数える。`VariableStore.DeleteStructType()`。以前は変数の型と名前が同じときだけ断っていた。#154 HC3）
- **保存していない変更**: 「保存」「元に戻す」は、変更があるときだけ押せる。変更があるまま、閉じる・ほかの型を選ぶ・「新しい型」を押すと、捨ててよいかを確かめる
- 開いたときは、型があれば先頭の型を、なければ新しい型を出す
- **画面のテスト**: `variable-dialogs.spec.ts` の「構造体型管理ダイアログ」

### OPC UA 実装

#### NodeID スキーム

| ノード種別 | NodeID 形式 | 例 |
|-----------|------------|---|
| ルート変数ノード | `ns=X;s={変数名}` | `ns=2;s=Motor1` |
| 構造体フィールド | `ns=X;s={変数名}.fieldName` | `ns=2;s=Motor1.speed` |
| ネストフィールド | `ns=X;s={変数名}.field1.field2` | `ns=2;s=Line1.motor.speed` |
| 配列要素 | `ns=X;s={変数名}[index]` | `ns=2;s=Values[0]` |
| 公開変数フォルダ | `ns=X;s=PLCVariables` | Objects 直下（Organizes） |

- 名前空間 URI は設定の「ネームスペース」（既定 `urn:karakuri:plc`、通常 `ns=2`）。ns 番号は起動時に `AddressSpace.RegisterNamespace()` が割り当てるため固定値を使わない
- UI に表示する NodeID は `Server.NodeAddresses()`（`NodeAddressResolver`）が返す。起動中は `ns=N;s={変数名}`、停止中は番号が決まらないため `ns=???;s={変数名}`
  - 経路: フロントエンド → `App.GetNodeAddresses()` → `PLCService.GetNodeAddresses()` → `opcua.Server.NodeAddresses()`
- NodeID は変数名から作る（変数名はストア内で一意）。変数名を変えると NodeID も変わり、`rebuild()` が古いノードを消して新しい名前で作り直す。値の読み書きは内部で変数 ID を使う
  - NodeID が他のノードと重なる変数名は公開できない: フォルダと同じ `PLCVariables`、`.` `[` `]` を含む名前（他の変数の子ノード `A.b`、`A[0]` と区別できない）。判定は `publishNameError()`（`nodes.go`）
  - `NodeAddresses()` が該当する変数に `NodeAddress.Error`（理由）を付けて返す。ホストは `UpdateVariableNodePublishing()`（公開を有効にする保存）と `UpdateVariable()`（公開中の変数の改名）を拒否し、UI はマッピングダイアログ・一括マッピング編集で NodeID の代わりに理由を赤字で表示して保存を止める
  - インポートした設定などに残っていた場合、`rebuild()` はその変数を公開せずログに出す
  - `.` `[` `]` を含む名前は、変数の名前として作れなくなった（`variable.CheckName()`）。ここで断るのは、フォルダと同じ名前と、変数ストアを通さないフェイクの変数
- 配列要素の index は外部インデックス（`ARRAY[1..10]` なら `[1]`〜`[10]`）

#### 型の対応

| PLC 型 | OPC UA |
|--------|--------|
| BOOL / SINT / INT / DINT / LINT | Boolean / SByte / Int16 / Int32 / Int64 |
| USINT / UINT / UDINT / ULINT | Byte / UInt16 / UInt32 / UInt64 |
| REAL / LREAL | Float / Double |
| STRING, STRING[n], TIME, DATE, TIME_OF_DAY, DATE_AND_TIME | String（TIME 等は `T#1s` 形式の文字列） |
| スカラーの配列 | 要素型の 1 次元配列（ValueRank=1、ArrayDimensions=[要素数]） |
| 多次元配列（`ARRAY[0..1, 0..2, 0..3] OF INT`、旧形式 `ARRAY[ARRAY[INT;5];3]` も同じ） | 要素型の Matrix（ValueRank=次元数、ArrayDimensions=各次元の要素数）。値は行優先（最後の添字が最も速く変わる） |
| 構造体 | String（JSON）。フィールドは子ノードで型付きアクセス |
| 構造体の配列（多次元を含む） | String の 1 次元配列 / Matrix（各要素が JSON） |

- 多次元配列の子ノードは 1 次元ずつ減る（`{変数名}[1]` は 2 次元、`{変数名}[1][2]` は 1 次元、`{変数名}[1][2][3]` はスカラー）
- `shapeOf()`（`types.go`）が PLC 型から公開形（組み込み型・次元・JSON かどうか）を決める。`toVariant()` は入れ子の `[]interface{}` を平らにして `ua.NewMatrixVariant()` で Matrix にし、`fromVariant()` は `Variant.Dimensions()` に沿って入れ子に戻す
- 次元数の違う書き込み（3 次元のノードに 1 次元配列など）は uastack が ValueRank の検査で拒否する

- 書き込みは uastack が DataType / ValueRank を検査する（INT ノードには Int16 で書く必要がある）
- 構造体ノードへの書き込みは JSON 文字列を `map[string]interface{}` に変換してホストへ送る
  - JSON の数値は、整数なら int64（収まらなければ uint64）、それ以外は float64 にする（`parseJSON()`。構造体の LINT / ULINT のフィールドを、64 ビットの全範囲で書けるように）。JSON のあとに余分な文字があればエラー
  - 構造体のノードは String なので、uastack の型の検査を通らない。型に収まらない値（`{"speed": 70000}`）は、変数ストアの `ConvertValue()` が断る。クライアントには、収まらない値なら BadOutOfRange、型の違う値（小数・文字など）なら BadTypeMismatch を返す（変数ストアの `variable.ErrOutOfRange` を、accessor が `protocol.ErrValueOutOfRange` にして渡す。プロトコルは `domain/variable` を import しない。以前はどちらも BadTypeMismatch だった。#154 PS7）
  - 型の端の値の行き来と、型に収まらない値の書き込みは `boundary_test.go`
- アクセスモード: `read` → CurrentRead、`write` → CurrentWrite、`readwrite` → 両方

#### 値の同期

- 変数 → OPC UA: accessor の `SubscribeVariableChanges` で変更された変数 ID を受け取り、その変数を読み直してルートと全子ノードに `SetValue()`。取りこぼし対策として 1 秒ごとに全変数を再同期
- OPC UA → 変数: `Node.OnWrite` → `WriteVariableValue`（ルート）/ `WriteVariableFieldValue`（子ノード、フィールドパスは外部インデックス）。書き込み後に同じ変数の他ノードも更新
- 写す処理（`refresh()`: 読んでから `SetValue()` するまで）と書き込み（ホストに書くまで）は `syncMu` で重ねない。重なると、写す処理が読んだ古い値で、書いたあとのノードを上書きし、書いたクライアントが直後に古い値を読んだ（CI の `-race` で `TestServer_ConcurrentSessions` がときどき落ちた。`stale_refresh_test.go`）
- 変数ストアの値は Go の型をそのまま持つ（INT は `int16`、UINT は `uint16`、配列は `[]interface{}`、構造体は `map[string]interface{}`）。`toVariant()` は `int64` / `float64` などの広い型も受け付ける（テストのフェイクが使う）
- この経路全体（OPC UA クライアント → サーバー → 変数ストア）は `internal/protocols/opcua/host_integration_test.go` で確認する

#### サーバー設定

`GetConfigFields()` が返す設定項目。カテゴリごとにサーバー設定画面に表示される。

| カテゴリ | キー | 項目 | 既定値 | 反映先 |
|---------|------|------|--------|--------|
| ネットワーク | `host` | アドレス | `0.0.0.0` | 待ち受けアドレス |
| | `port` | ポート番号 | `4840` | 待ち受けポート |
| | `endpointHost` | エンドポイントのホスト名 | （空 = PC のホスト名） | エンドポイント URL |
| アプリケーション情報 | `application_name` | アプリケーション名 | `Karakuri PLC Simulator` | ApplicationDescription.ApplicationName、BuildInfo.ProductName |
| | `manufacture_name` | メーカー名 | `karakuri` | BuildInfo.ManufacturerName |
| | `product_uri` | プロダクト URI | `urn:karakuri` | ApplicationDescription.ProductUri、BuildInfo.ProductUri |
| | `namespace` | ネームスペース | `urn:karakuri:plc` | 公開変数ノードの名前空間 URI |
| セキュリティ | `securityEndpoints` | エンドポイント（行を足せる表: `policy` / `mode`） | None だけ | `server.Config.Security`（1 行が 1 つのポリシー。`mode` は `Sign` / `SignAndEncrypt` / `Both`。None では使わない） |
| | `trustClients` | クライアントの証明書 | `all`（すべて受け入れる） | `trusted` なら `AutoAcceptUntrustedCertificates` を切る |
| ユーザー認証 | `allowAnonymous` | 匿名のログイン | `yes` | `server.Config.UserTokens` |
| | `users` | ユーザー（行を足せる表: `userName` / `password`） | なし | `AuthenticateUser`（1 人でもいれば UserName のトークンを出す） |

- BuildInfo.SoftwareVersion は、アプリのバージョン（`appversion.Number()`。`protocols.Factories()` が `opcua.Factory.SoftwareVersion` に入れる。空なら `dev`。以前は 1.0.0 のままだった。#154 PCP12）
- アプリケーション情報のキー名は旧 C# 版 [opcua-plugin](https://github.com/bamchoh/opcua-plugin) と同じ（`manufacture_name` の綴りも同じ）
- `MapToConfig()` はマップにないキーを既定値にする（項目追加前に保存された設定も読める）。文字列は前後の空白を除く
- 検証: アプリケーション情報はすべて必須。ネームスペースに `http://opcfoundation.org/UA/`（名前空間 0）は使えない
- セキュリティ（`security.go`）の検証: エンドポイントは 1 つ以上・同じポリシーは 1 行だけ。ユーザー名は空でなく重ならない（50 人まで）。匿名を許さないなら、ユーザーが 1 人以上
  - 既定は、以前と同じ（None・匿名・すべて受け入れる）。項目のない古いプロジェクトも、そのまま読める
  - ポリシーは、クライアントと同じ 6 つ（`securityPolicies`）。uastack が対応していない Basic128Rsa15 / Basic256（仕様で非推奨）は使えない
  - None のエンドポイントでも、ユーザー名のパスワードは、サーバーの証明書で暗号化して届く（uastack）
  - パスワードはプロジェクトにそのまま保存する（クライアントの接続先と同じ）
  - テストは `security_test.go`（Karakuri のクライアントから、エンドポイントの一覧・ポリシーとユーザーの組み合わせ・信頼の一覧を両側で切り替える流れ）

#### OPC UA ライブラリ

- **bamchoh/uastack v0.1.3**（サーバーは `github.com/bamchoh/uastack/server`、クライアントは `github.com/bamchoh/uastack/client`）
- v0.1.2 より前は、自動のつなぎ直し（`AutoReconnect`）でセッションを作り直すと keep-alive とデータ競合になる（`go test -race` が落ちる）。サブスクリプションが `AutoReconnect` を使うので、v0.1.2 以上にする
- v0.1.3 より前は、None のエンドポイントがないサーバー（暗号化したエンドポイントだけ）が、None のセキュアチャネルをすべて断った。OPC Foundation の .NET のクライアント・UaExpert・asyncua は、None のチャネルでエンドポイントの一覧を読んでから暗号化してつなぐので、つなげなかった（#156 で asyncua から見つけた）。v0.1.3 から OPC Foundation のスタックと同じく、None のチャネルを探索（GetEndpoints・FindServers・FindServersOnNetwork）だけに使わせ、ほかの要求（セッションの作成など）は BadSecurityPolicyRejected で断る。テストは `opcua/interop_gopcua_discovery_test.go`（gopcua で一覧を読む）と、`TestPython_Asyncua`
- 証明書のストア（`PKIDir`）は、サーバーは設定フォルダの `pki`、クライアントは `pki-client`（`protocols.Factories()` / `ClientFactories()` が `Factory.PKIDir` / `ClientFactory.PKIDir` に入れる。空なら exe と同じフォルダ。テストは一時フォルダにする）
  - 以前は exe と同じフォルダで、版を上げる（別のフォルダの exe にする）と信頼の一覧を引き継がず、`KARAKURI_CONFIG_DIR` にも従わなかった。初めて使うときに、exe と同じフォルダの `pki` / `pki-client` から引き継ぐ（#154 PCP10）
  - 自分の証明書は、サーバーは暗号化したエンドポイントで起動したとき、クライアントは None 以外でつないだときに uastack が作る（`own/certs`）
  - 「すべて受け入れる」では、知らない相手の証明書を `trusted/certs` に足してつなぐ。「信頼したものだけ」では `rejected/certs` に置いて断る。uastack はつなぐたびに `trusted` を読み直すので、証明書のタブで移せば、起動し直さなくても効く（`certs.go`）
- `Start()` で `net.Listen` してから `server.Serve(ln)` をゴルーチンで実行（ポート使用中を Start のエラーで返すため）
- `Stop()` は `server.Close()` を呼んで `Serve` の終了を待つ（v0.1.1 以降は Serve の開始前に Close しても Serve が終了する）
- `server.Server` は Close 後に再利用できないため、Start のたびに作り直す
- 他社製のクライアント（gopcua/opcua v0.9.1）からの確認: エンドポイントの取得・フォルダのブラウズ・型ごとの読み書き（LINT の 64 ビット・多次元配列の Matrix・構造体のフィールド・配列の要素）・型の違う書き込みの拒否・サブスクリプションの通知（`interop_gopcua_test.go`。実際の変数ストアを使う）

### クライアント（外部の機器へつなぐ側）

- **作り**: `PLCService` の `clients`（`clientManager`、`plc_service_clients.go`）が接続先・ファクトリー・履歴を持つ。通信を待つ間に `PLCService.mu` を持たないよう、自分のロックを使う。接続を閉じる処理（送信中なら終わるまで待つ）は、そのロックの外で呼ぶ
- **接続先**: いくつでも追加できる（サーバーと違い、プロトコルごとに 1 つではない）。設定を変えるとクライアントを作り直す。プロジェクトに保存する（`ProjectDataDTO.Clients`）
- **送信の流れ**: 画面は、組み立てる方式でも `BuildClientRequest()` で 16 進にしてから `SendClientRequest()` で送る（送る経路は 1 つ）
- **保存したコマンド**（`plc_service_client_commands.go`）: 接続先ごとに、組み立てたコマンドを名前を付けて保存しておき、あとから送る（グループはない。最初はグループで作ったが、保存して使うまでの手順が多いのでやめた）
  - 保存するとき、組み立てたもの（`mode: "build"`、コマンドの ID と項目の値）か 16 進で入れたもの（`mode: "hex"`）から、送るバイト列を作っておく。送るときはそれを送る（`SendClientSavedCommand()`、履歴の `label` にコマンドの名前）
  - 名前が空なら、内容の要約を名前にする。1 つの接続先に 200 個まで
  - 画面: 「コマンド」タブには「保存したコマンド」の一覧と「結果と履歴」だけを並べる。組み立ては `ClientCommandDialog` で行う
    - 「新しいコマンド」で空のダイアログ、一覧の ✎ で保存したコマンドの中身と名前が入ったダイアログを開く（✎ のときの保存は上書き）
    - ダイアログのボタンは「閉じる」「送信」「保存して閉じる」。「送信」はダイアログを開いたまま送り、結果をダイアログの下に出す（保存せずに試せる。結果は画面の履歴にも残る）
    - ダイアログの中の誤り（16 進が読めないなど）は、ダイアログの中に出す。Enter で送信、Esc で閉じる（`FocusTrap` は開いた直後 100ms の Enter を無視するので、e2e で開いてすぐ Enter を押すと送られない。16 進の欄は自分で Enter を受けて送る）
  - プロジェクトに保存する（`ClientSnapshotDTO.SavedCommands`。ID は読み込むときに作り直し、使えないコマンドは読み飛ばす）
- **Modbus TCP**（`internal/protocols/modbus/client.go`）
  - リクエストは PDU（ファンクションコード + データ）。MBAP ヘッダー（トランザクション ID・UnitID）はクライアントが付ける。アドレスは PDU の値（0 始まり）
  - 組み立てられるコマンドは FC01〜06・15・16。16 進で入れれば、ほかのファンクションコードや異常なリクエストも送れる（応答はデータをそのまま表示する）
  - 接続は最初の送信でつなぐ。タイムアウト・通信エラーでは閉じ、例外応答では閉じない。トランザクション ID が違う応答（前のリクエストへの遅れた応答）は読み捨てる
  - 応答の UnitID が送ったものと違えばエラー（接続を閉じる）。書き込み（FC05 / 06 / 15 / 16）の正常の応答が、リクエストのアドレス・値（個数）と違えばエラー（同期で「書けた」ことにしない。#154 CL7。`decodeResponse()` は RTU / ASCII と共通）
- **接続しているか**（`Client.Connected()`。画面の「接続中」）: TCP でつなぐクライアント（Modbus TCP・FINS/TCP・SLMP/TCP）は、送信中でなければ、接続をのぞいて（`netconn.Stale()`。1 バイトを 1ms だけ待って読む）、相手が閉じていた・余計なデータ（遅れた応答）が届いていたら閉じる。以前は、相手のサーバーを止めても、次に送るまで「接続中」のままだった（#154 U17）。UDP は相手が閉じたかを知る手段がないので、のぞかない
- **Modbus RTU / Modbus ASCII**（`internal/protocols/modbus/client_serial.go` が共通の部分、フレームの形は `client_rtu.go` / `client_ascii.go`）: シリアルポートの先の機器（スレーブ）へ送るマスター
  - コマンドの定義・PDU の組み立てと解釈・変数マッピングは TCP と共通（`pduClient`）。リクエストは同じ PDU で、送るときに UnitID（スレーブアドレス）と、RTU は CRC、ASCII は LRC を付ける。結果の送受信のバイト列は、送ったフレームそのもの（ASCII は ':' から CR LF までの文字）
  - RTU と ASCII で違うのはフレームの形だけで、`serialFramer`（作る・応答の長さ・検査して UnitID と PDU を取り出す・前のフレームから空ける時間）が受け持つ。既定値などの違いは `serialVariant`（`rtuVariant` / `asciiVariant`）。ポートの開閉・送受信・タイムアウト・設定の検証は `serialClient` で共通
  - 接続先の設定: シリアルポート・ボーレート・データビット・ストップビット・パリティ（項目はサーバーと同じ `serialConfigFields()`）・UnitID・タイムアウト。既定はサーバーと同じ（RTU は 115200bps・8N1、ASCII は 9600bps・7E1）。画面のシリアルポートの欄は、通信画面が読んだ PC のポートの一覧（`GetSerialPorts()`）から選ぶ
  - ポートは最初の送信で開く。タイムアウト・通信エラー（CRC / LRC が合わない・UnitID が違う・ポートが使えなくなった）では閉じ、次の送信で開き直す（閉じると、遅れて届いた応答と途中のバイトが捨てられるので、次の応答と取り違えない）。例外応答では閉じない
  - RTU の応答の終わりは、ファンクションコードから決まる長さで判断する（`rtuResponseLength()`。例外応答は 5 バイト）。長さの決まらないもの（16 進で入れたほかのファンクションコード）は、最後のバイトから 50ms 届かなければ終わり。無音の時間だけで区切らないのは、USB シリアル変換器がバイトをまとめて渡すため
  - ASCII の応答の終わりは CR LF。':' より前に届いたバイトは読み飛ばす。16 進は小文字でも読む
  - RTU は、前のフレームから 3.5 文字時間（19200bps より速ければ 1.75ms）を空けてから送る（ASCII は空けない）。UnitID 0（ブロードキャスト）は応答を待たない
  - 応答までの時間: FTDI の USB シリアル変換器は、受け取ったバイトを最大 16ms ためてから PC に渡す（latency timer）。送る側と受ける側で 1 回ずつ待つので、実機（FTDI 2 本）では 115200bps でも 1 回およそ 32ms（ASCII の 9600bps は文字が倍になるので 64ms）。速くしたいときは、デバイスマネージャーのポートの詳細設定で latency timer を短くする
- **OPC UA**（`internal/protocols/opcua/client.go` / `client_conn.go`、bamchoh/uastack の `client` を使用）
  - リクエストは「サービスのリクエスト本体」の UA Binary（型の NodeId + 構造体。`encodeMessage()` / `decodeRequest()`）。セキュアチャネル・セッション・リクエストヘッダー（認証トークン・ハンドル・時刻）はクライアントが受け持つ。結果の送信・受信のバイト列も同じ形（リクエスト本体・応答本体）で、チャネルのヘッダーや暗号化は含まない
  - 組み立てられるコマンドは Read（NodeId と属性。ポーリングに使える）・Write（NodeId・データ型・スカラー / 配列・値）・Write（複数のノード）・Browse（子ノードの一覧）。16 進で入れれば、ほかのサービスのリクエストも送れる（解釈を持たない応答は、応答の型の名前だけ出す）。リクエストとして読めないバイト列は、送らずにエラーにする
  - **複数のノード**: Read の NodeId は 1 行に 1 つずつ入れられる（1 回のリクエストでまとめて読む。属性は共通）。複数の書き込み（`writeMulti`）は 1 行に 1 つ「NodeId := 値」で入れる。型は欄の「データ型」が既定で、違う型のノードは「NodeId : 型 := 値」、配列は「NodeId : 型[] := 値, 値」（`parseWriteLine()`。NodeId の中の `:` と区別するため、最後の `:` のあとが型の名前のときだけ型の指定として読む）
    - 複数のノードの結果は、行のラベルに NodeId を付ける。1 つでも Bad なら全体を `exception` にする（読めた・書けたノードの結果も出す。書き込みは、書けたノードには書かれている）
  - NodeId は `ns=2;s=Motor1` の形の文字列で入れる（ns= の番号はサーバーごとに決まる。クライアントは名前空間 URI から引かない）
  - 結果の種類: サーバーがサービスやノードごとの結果を Bad のステータスにしたもの（`BadNodeIdUnknown`・`BadTypeMismatch` など）は `exception`（接続は閉じない）。タイムアウト・通信エラーでは接続を閉じ、次の送信でセッションを作り直す。セッションが無効になったステータス（`BadSessionIdInvalid` など）でも閉じる
  - 読み取った値は型付きなので `ResultValue.Value` の文字列だけで返す（`Bit` / `Word` は入れない。ポーリングの表示形式の選択は出ない）。スカラーは「Value（Int16）」の 1 行、配列は型の行と要素ごとの行（1000 行まで）
  - 接続先の設定: エンドポイント URL・セキュリティポリシー（None / Basic256Sha256 / Aes128_Sha256_RsaOaep / Aes256_Sha256_RsaPss / ECC_nistP256 / ECC_nistP384）・セキュリティモード・ユーザー名とパスワード（空なら匿名）・タイムアウト。パスワードはプロジェクトにそのまま保存する
  - None 以外のポリシーでは、クライアントの証明書を設定フォルダの `pki-client` に作る（サーバーの `pki` とは分ける）。サーバーの証明書は、接続先の設定「サーバーの証明書」（`trustServers`）が `all`（既定）なら確かめずに受け入れ、`trusted` なら信頼した証明書だけにつなぐ（知らない証明書は、証明書のタブの「拒否した証明書」に出る）
  - **ノードの参照**（`client_browse.go`）: NodeId の欄の「参照」ボタンで、アドレス空間をツリーでたどって選べる。`Browse(parent)` は親ノードの子（階層の参照の先。親が空なら Objects フォルダの子）を返す。コマンドと同じセッションを使う
    - 1 回の呼び出しで送るのは、子の Browse（続きも読む）、子ごとに子があるかを調べる Browse（1 件だけ頼む。100 ノードずつ）、変数の DataType と ValueRank の Read（100 ノードずつ）。1 つの親について 2000 個まで
    - 選べるのは変数のノード（`Selectable`）。Browse コマンドの欄だけは、どのノードも選べる（`BrowseAll`）
    - `Fields`（`browseFields()`）: `nodeId` は NodeId。組み込み型の変数なら、Write の `dataType` と `rank`、Write（複数のノード）の 1 行 `items`（「NodeId : 型 := 」。配列は型に `[]`）も入れる。組み込み型でなければ、`items` は「NodeId := 」
  - **サブスクリプション**（`client_subscription.go`）: 監視項目 1 つが、1 つのノードの Value 属性の MonitoredItem（サンプリング間隔はサブスクリプションの間隔と同じ、キューは 1）。NodeId を 1 行に 1 つ入れると、行の数だけ監視項目ができる
    - コマンド（`Send`）とは別のセッションで動かす（コマンドのタイムアウトで接続を閉じても、監視が切れないようにするため）。`Connected()` は、どちらかがつながっていれば true
    - 接続が切れたら uastack がつなぎ直し（`AutoReconnect`）、サブスクリプションと MonitoredItem を作り直す。それでも続けられないとき（サーバーがサブスクリプションを捨てたなど）と、最初からつながらないときは、1〜5 秒おきに接続から作り直す
    - サーバーにないノードなど、サーバーが断った項目はその項目だけ `exception` にする（ほかの項目は監視できる）
    - 値の行は Read と同じ（`variantRows()`）。配列は型の行と要素ごとの行（`[2]`）、多次元配列は `[1][0]` の形
  - 変数とのマッピングには対応していない（`MappableClientFactory` はレジスタのエリアとアドレスが前提。ノードへのマッピングは別の仕組みが要る）
- **アドレスの参照**（`BrowseClient()`、画面は `ClientBrowseDialog`）: `protocol.BrowsableClient` を実装するクライアントの接続先で、機器が持つアドレスの一覧（OPC UA ならノード）をツリーでたどって、入力欄に入れられる。ホストは一覧の意味を持たない（プロトコルが返す項目をそのまま画面に渡す）
  - 画面は、`FieldDTO.browse` がある項目に「参照」ボタンを出す（`DynamicField` の `onBrowse`。コマンドのダイアログ・ポーリングの読み取り項目・サブスクリプションの監視項目）。子は、ツリーで開いたときに読む
  - 入れ方（`applyBrowsePick()`）: `textarea` の項目は、チェックを付けたものを 1 行ずつ足す（同じ行は足さない）。ほかの項目は、選んだ 1 つで置き換え、同じフォームにある項目のうち `fields` に内容があるものにも入れる（OPC UA の Write なら、データ型とスカラー / 配列）
  - 開く前に、保存していない接続先の設定を保存する（送信・ポーリングの開始と同じ）
  - コマンドのダイアログの上に重ねて開く。開いている間、Esc と Enter は参照のダイアログのもの（コマンドのダイアログは閉じない・送らない）
  - キーボード（#154 U16）: 開くとツリーにフォーカスがある。↑ / ↓ / Home / End で動き、→ で開く・最初の子へ、← で閉じる・親へ（`utils/browseTree.ts` の `treeKeyAction()`）。1 つだけ選ぶ欄では動いた先を選び、いくつも選ぶ欄では Space で選ぶ。Enter で決める
  - 選べない行（フォルダ）は、名前を押せば開閉する。選べて子もある行は、ダブルクリックで開閉する
- **サブスクリプション**（`plc_service_client_subscription.go`）: 対応するプロトコル（`protocol.SubscriptionClientFactory`。いまは OPC UA だけ）の接続先だけが使える。接続先ごとに監視項目の一覧（200 個まで）と通知の間隔（50〜3600000 ms、既定 1000）を持ち、監視中は 1 つのゴルーチンが `RunSubscription()` を動かして、知らせ（値・状態）を項目に入れる
  - ポーリングとの違い: こちらから周期的に読まない。機器の側が値の変化を知らせる。コマンドの履歴にも入れない
  - 監視全体の状態（`state`）: `connecting`（つなごうとしている）/ `ok`（監視中）/ `error`（つながっていない。プロトコルの実装がつなぎ直している。理由は `error`）。停止中は空
  - 項目は、最後に届いた値を残す（切れても・止めても残す）。画面は、監視できていない間は値を薄く表示する
  - 監視中に項目の追加・削除、間隔の変更、接続先の設定の変更をしたら、監視を作り直す（止めて、始め直す。項目の状態は「まだ届いていない」に戻る）。最後の項目を消したら止まる。作り直す前の監視からの知らせは捨てる（`recordSubscriptionEvent()` が、いまの監視かどうかを確かめる）
  - 止めるときはポーリングと同じ（ロックの中で取り消しだけして、終わりはロックの外で待つ）。接続先の削除・プロジェクトの読み込み・終了でも止める
  - 監視項目と間隔はプロジェクトに保存する（`ClientSnapshotDTO.Subscription`）。監視中かどうかは保存しない
  - 画面は、通信画面の右側の 3 つ目のタブ（`ClientSubscriptionView`）。対応していないプロトコルの接続先にはタブを出さない
- **ポーリング**（`plc_service_client_polling.go`）: 接続先ごとに読み取り項目の一覧と周期を持ち、ポーリング中は 1 つのゴルーチンが周期ごとに項目を上から順に送る
  - 項目は指定どおりに送る（まとめて読まない。存在しないアドレスが 1 つあると、まとめた全体が例外応答になるため）
  - 読めなかった項目は、最後に読めた値を残す（`values` / `valuesAt`）。画面は status が ok 以外なら値を薄く表示する
  - ある項目がタイムアウト・エラーになったら、その周期の残りの項目は送らない（status = `skipped`）。例外応答なら次の項目も送る
  - 1 周が周期より長くかかったら、待たずに次の周を始める（画面に「1 周が周期より長くかかっています」と出す）
  - ポーリングの送受信は、コマンドの履歴に入れない
  - 止めるときは、ロックの中で取り消しだけして、ゴルーチンの終わりはロックの外で待つ（ゴルーチンは結果を入れるときに `clientManager.mu` を取るため）。接続先の削除・プロジェクトの読み込み・終了でも止める
  - ポーリング中に接続先の設定を変えたら、止めてから古いクライアントを閉じ、新しいクライアントで始め直す（`UpdateClient()`。ポーリングは 1 周の間、周の始めに読んだクライアントを使うので、止めずに変えると、閉じた古いクライアントで送って古い接続先へつなぎ直し、その接続が残った。#154 CL5）
  - 読み取り項目・周期・表示形式（`format`。画面が決める値で、ホストは意味を持たない）はプロジェクトに保存する。ポーリング中かどうかは保存しない（読み込んだら停止中）
  - スクリプトからも開始・停止できる（`clients("名前").polling.start()` / `.stop()`）
  - 値の表示形式を変えられるよう、`ResultValue` は表示用の文字列に加えて元の値（`Bit` / `Word`）を持つ
- **テスト**: `internal/protocols/modbus/client_test.go`（フェイクの TCP サーバー）・`client_mapping_test.go`、`internal/infrastructure/adapter/device_sync_test.go`（同期の決まり）、`internal/application/plc_service_clients_test.go` / `plc_service_client_polling_test.go`（`protocoltest.ClientFactory`）・`plc_service_client_sync_test.go`（`protocoltest.DeviceClientFactory`: フェイクの機器つき。`Device.Down` でタイムアウトにできる）、`internal/protocols/integration_test.go` の `TestModbusClient_AgainstOwnServer` / `TestModbusClient_Polling` / `TestModbusClient_VariableMapping`（Karakuri 自身の Modbus TCP サーバーにつなぐ）、画面は `client-panel.spec.ts` / `client-polling.spec.ts` / `client-mapping.spec.ts`。Modbus RTU / ASCII は `internal/protocols/modbus/client_rtu_test.go` / `client_ascii_test.go`（フェイクの機器: 応答は Karakuri の RTU / ASCII サーバーと同じ `rtu.Processor`。送受信の共通の部分は RTU のテストで確かめる。分かれて届く応答・遅れた応答・壊れた応答・ポートが使えなくなったとき）、`integration_serial_hw_test.go`（実機。`KARAKURI_SERIAL_PAIR`）、画面は `client-serial.spec.ts`。OPC UA は `internal/protocols/opcua/client_test.go`（Karakuri の OPC UA サーバー、セキュリティポリシーとユーザー名を使う uastack のサーバー、応答しないサーバー）、`integration_test.go` の `TestOPCUAClient_AgainstOwnServer`、画面は `client-opcua.spec.ts`。サブスクリプションのホスト側は `internal/application/plc_service_client_subscription_test.go`（`protocoltest.ClientFactory` の監視は、テストから `Subscription.Emit()` で知らせを送れる）
- **変数とのマッピング**（`plc_service_client_sync.go`、状態は `adapter.DeviceSync`）: 変数をサーバーのレジスタと同じ形（`ProtocolMapping`、`protocolType` は `client:<接続先の ID>`）で接続先のアドレスにマッピングする。同期はポーリング中だけ行う
  - 周期ごとに、書き込み未反映の変数を書く → 読み取り項目を読む → マッピングした範囲を読む。変数が変わって書き込み未反映が増えたら（周期の変更も）、待たずにポーリングのゴルーチンを起こす（`clientInstance.wake`）
  - 読む範囲は、エリアごとに重なるか隣り合うものだけまとめる。1 回で読める個数（`MaxReadCount`）より大きければ分けて読み、全部読めたら反映する（一部だけの範囲では変数を変えない）
  - まとめて読んだ範囲を機器が断ったら（例外応答）、その周のうちに変数ごとに読み直す（`DeviceSync.SplitReadBlock()`。重なる変数どうしは分けない）。機器にないアドレスの変数が 1 つあるだけで、隣の変数まで読めなくならないように（#154 CL6）。機器の上限が `MaxReadCount` より小さいときも、変数ごとなら読める
  - 機器が断った変数（`ReadRefused()`）は、続けて失敗した回数を待たずに「通信エラー」にし、理由に「機器が読み取りを断りました」を出す（例外応答は通信の失敗ではないので、`failThreshold` の回数には数えない）
  - **機器が先**: マッピングしてから一度も機器から読めていない変数は、機器に書かない（変数の初期値で機器を上書きしないため）。マッピング（エリア・アドレス・エンディアン）か型を変えたら、読み直すまで書かない
  - 読めた変数がこの同期以外（画面・スクリプト・サーバーのクライアント）から変わると「書き込み未反映」にする。書き込みが反映されるまでは、読み取った値で上書きしない（最後に書いた側が勝つ）。止めている間に変えた値も未反映のまま残り、開始したら書く
  - 機器の側で書けないエリア（Modbus のディスクリート入力・入力レジスタ）は読むだけ。変数を変えても、次の読み取りで機器の値に戻す
  - 読み取りが続けて `failThreshold` 回失敗したら「通信エラー」。値は最後に読めたまま残す。書き込みが失敗したら未反映のまま、次の周期に送り直す。タイムアウト・通信エラーになったら、その周期の残りの通信（書き込み・読み取り項目・マッピングの読み取りのどれも）はしない。1 周に待つタイムアウトは 1 回だけ（以前は書き込み・読み取り項目・マッピングで 1 回ずつ、最大 3 回待った。#154 CL8）
  - ビットのエリアには BOOL だけ。使えないマッピング（ないエリア・範囲外・ビットのエリアに BOOL 以外）は `invalid` にして読み書きしない
  - 読み取りで変数を更新するときは `UpdateValueFrom()` で自分を通知先から外す（機器へ書き戻さない）。`DeviceSync` のロックの中では変数ストアを更新しない
    - ロックを外して変数を更新するまでの間に、ほかから変数が書かれたら、書かれた値に戻す（`ApplyRead()`。この同期以外から変わった回数 `changes` で見分ける。以前は読んだ値で上書きして、機器と変数が食い違った。#154 CL2）
  - 送っている間に変数を元の値へ戻したら、書けたあと（`WriteDone()`）に戻した値を送り直す（以前は「書かなくてよい」のままで、送った値が機器に残った。#154 CL1）
  - 型が変わったかは、構造体型のフィールドの名前・型・位置まで比べる（`layoutOf()`。フィールドの順を変えたときも、読み直すまで書かない。#154 CL3）
  - 読んだ内容を、変数の値にしてから書き直した内容（`lastAsValue`）も覚えておく。変数がその内容のままなら、値を変えない通知（名前の変更・同じマッピングの保存など）では書かない。変数の値では作り直せない内容（9999 年を超える DATE・BOOL のワードの 2・REAL のシグナリング NaN・STRING の NUL のあとの文字）を、丸めた値で上書きしないため（以前は上書きした。#155 のプロパティベーステストで見つけた。`device_sync_unrepresentable_test.go`）
  - 接続先を削除すると、その接続先へのマッピングを変数から外す。プロジェクトには接続先の ID を保存し、読み込んでも ID を変えない（マッピングが接続先を指すため）
  - スクリプトからは `vars("名前").status()` で状態を読める（`{ state, writePending, error, client }`。変数はあるが、接続先にマッピングしていなければ `null`。変数がなければエラー）

### FINS 実装

- **運び方**: FINS/UDP（FINS フレームをそのまま送る）と FINS/TCP（16 バイトのヘッダーを付け、つないだ直後にノードアドレスを決めるやりとりをする）。サーバーは同じポート（既定 9600）で両方を待ち受ける（設定で片方だけにもできる）
- **エリアの大きさ**: 実機の大きさ（機種で違う）ではなく、FINS のリクエストで指せる最大にしている。CIO・WR・HR・AR・DM・EM の各バンクは 65536 ワード（アドレスが 2 バイト。ビットは `65535.15` まで）、タイマ・カウンタはそれぞれ 32768（同じ種別を半分ずつ使うため）
  - **メモリは、書かれたときに確保する**（遅延確保。`internal/domain/protocol/sparse` の `sparse.Words`）: エリアを 1024 ワードのページに分け、0 以外の値が書かれたページだけを確保する。確保していないページは 0 として読める。読み出しと 0 の書き込みでは確保しない（全部を最初に確保すると、ワードのエリア 30 個で約 3.5 MB になる）。ページのワードがすべて 0 に戻ったら、ページを手放す（以前は手放さず、SLMP の全デバイスに書いて消すと約 390MB のまま残った。#154 PCP8）
- **エリア**（`area.go`。CS / CJ の種別コード）: CIO・WR・HR・AR・DM・T（タイマ）・C（カウンタ）・EM0〜EM18（EM のバンク。番号は 16 進で、25 個）
  - CIO・WR・HR・AR・DM・EM の各バンクは、ビットのエリア（`CIO_BIT`・`DM_BIT`・`EM0_BIT` など、`BitsOf` 付き）も持つ。画面では、ワードのエリアの「1bit」として出る
  - T・C は、ワードが現在値、ビットの種別がアップフラグ（`T_FLAG` / `C_FLAG`。現在値とは別のメモリで、アドレスは番号。「ワード.ビット」ではない）。FINS ではタイマとカウンタが同じ種別（0x89 / 0x09）で、アドレスが 0x8000 以上ならカウンタ
  - EM の種別は、バンク 0〜F が 0xA0〜0xAF（ビットは 0x20〜0x2F）、バンク 10〜18 が 0x60〜0x68（ビットは 0xE0〜0xE8）。カレントバンク（0x98）はバンク 0 として扱う
  - エリア種別とアドレスから場所を決める処理（`targetFromWire()`）と、DataStore のエリアの ID から決める処理（`targetFromStore()`）は、サーバーとクライアントで共通
- **サーバーのコマンド**: 0101 読み出し・0102 書き込み・0103 一括書き込み・0104 複合読み出し・0501 CPU ユニット情報・0601 CPU ユニットステータス・0701 時計。ほかは終了コード 0x0401
  - 宛先のノードアドレスは確かめない（どのノード宛てでも応答する）。ICF で応答不要のリクエストには応答しない
- **クライアント**: リクエストは「コマンドコード 2 バイト + パラメーター」。FINS ヘッダー（宛先・送信元・SID）と FINS/TCP のヘッダーはクライアントが付ける。ノードアドレスは 0 なら自動（UDP は IP アドレスの最後の数字、TCP はやりとりで決まった値）
  - 終了コードが 0 以外なら `exception`（接続は閉じない）。SID が違う応答（遅れて届いたもの）は読み捨てる
  - 終了コードのフラグ（中継のエラー 0x8000・CPU ユニットの重故障 0x0080・軽故障 0x0040）は、結果の判定には使わず、結果の最後に「中継」「CPU の状態」の行として出す（`endFlagValues()`。行は Bit / Word を持たないので、変数の同期には入らない。異常終了なら理由にも添える。以前は捨てていた。#154 CL9）
- **未実装**: タイマ・カウンタの動作（現在値とアップフラグは、書かれた値を持つだけ。時間で進まない）、EM のカレントバンクの切り替え、運転モードの切り替え、ネットワークをまたぐ中継
- **他社製のクライアントでの確認**: l1va/gofins（作者が実機の NJ501 で試したもの。FINS/UDP）から、ワード・ビット・最後のアドレス・終わりを超える読み出し・時計を確かめる（`interop_gofins_test.go`）
  - gofins の `WriteString` / `WriteBytes` は、個数（ワード）とデータ（バイト）が合わないフレームを送る（gofins の不具合）。Karakuri は終了コード 1003 で断る。gofins は CIO を扱わない
  - gofins は自分の中に競合がある（応答を待つチャネルをロックなしで作り直す）ので、このテストは `-race` のビルドでは流さない（`//go:build !race`。CI の Windows では流れる）
- **確認していないこと**: 実機との接続。FINS/TCP と Host Link の他社製のクライアントとの接続
- **テスト**: `internal/protocols/fins/fins_test.go` / `area_test.go`（全エリアをクライアントから読み書きする）、`integration_test.go` の `TestFINS_*` / `TestFINSClient_VariableMapping`、画面は `fins.spec.ts`

#### Host Link（シリアル）

FINS のコマンドを Host Link（SYSMAC WAY）に載せて、シリアルで運ぶ形（ヘッダーコード `FA`）。FINS/UDP・TCP とは別のプロトコル（`fins-hostlink`、表示名「FINS（Host Link）」）にしている。サーバーもクライアントも、Ethernet の FINS と同時に使える（メモリは別）。

- **フレーム**（`hostlink.go`）: 文字（ASCII）で、数値は 16 進の大文字
  - コマンド: `@` 号機番号（10 進 2 桁）`FA` 応答待ち時間（1 桁）FINS（16 進）FCS（2 桁）`*` CR
  - 応答: `@` 号機番号 `FA` 終了コード（2 桁。`00` が正常）FINS FCS `*` CR
  - FCS は、`@` から FCS の直前までの文字の XOR
  - FINS の部分は、ICF の最上位ビットで 2 つの形がある: 0 なら短い形（ICF DA2 SA2 SID の 4 バイト。シリアルでつながった CPU 宛て）、1 ならヘッダー 10 バイトすべて。応答はコマンドと同じ形（短い形の応答の ICF は `40`）。`finsToHostLink()` / `finsFromHostLink()` で、ヘッダー 10 バイトの形と行き来する（処理と解釈は Ethernet の FINS と同じものを使うため）
  - 長い応答は、複数のフレームに分けて送られることがある（途中のフレームは `*` なしで FCS CR で終わり、受け取った側が CR を送ると続きが来る）
- **確かめた資料**: 実機の通信の例（MrPLC のフォーラム。ヘッダー 10 バイトの形のコマンドと応答）と、公開されている実装（zgwit/go-plc の hostlink.go。短い形）。オムロンのマニュアル（W342）は暗号化された PDF で、中身と突き合わせていない
  - 実機の例のコマンドを Karakuri のサーバーに送ると、実機と 1 文字も違わない応答を返す（`TestHostLink_ServerAnswersExampleLikeTheRealPLC`）
  - 未定義のコマンドへの応答 `@00IC4A*` は、よく知られた形と FCS が合う
  - 確かめていないもの: Host Link の終了コード（`13` FCS の誤り・`14` 形式の誤り）を返す形、分けて送る応答の形、短い形のコマンドの ICF の値（`00` にしている）
- **サーバー**（`hostlink_server.go`）: 設定はシリアル（既定は CS / CJ の Host Link と同じ 9600bps・7E2）と号機番号（0〜31、既定 0）
  - 号機番号の違うフレームには応答しない。FCS が合わなければ終了コード `13`、形が違えば `14`、`FA` 以外のヘッダーコードには `IC` で応答する。CR の前の最後の `@` より前の文字は読み飛ばす（途中で切れたフレームのあとに届いた正しい再送に応答するため。`@` はフレームの先頭にしか現れない。#154 PS2）
  - 応答は、長くても 1 つのフレームで返す（分けて送らない）。応答待ち時間は使わない（すぐ応答する）。分けて送られたコマンドには対応しない（形式の誤り）
  - 読み取りは `serialport.Loop`（抜いたらつなぎ直す・Stop は読み取りを待ってから閉じる）
- **クライアント**（`hostlink_client.go`）: `ClientFactory`（Ethernet の FINS）を埋め込み、コマンドの定義・組み立て・要約・応答の解釈・変数マッピングは同じものを使う。FINS のヘッダーは短い形（ICF 00・DA2 00・SA2 00・SID）で送る
  - 接続先の設定: シリアル・号機番号・タイムアウト
  - 分けて届いた応答は、CR を送って続きをもらい、つないで読む（`receive()`）。Karakuri のサーバーは分けて送らないので、テストはフェイクの相手で確かめている
  - ポートの開閉は Modbus RTU / ASCII のクライアントと同じ（タイムアウト・壊れた応答で閉じ、次の送信で開き直す）。Host Link の終了コードが `00` 以外・`IC` の応答は `exception`。SID・号機番号が違う応答はエラー
- **テスト**: `hostlink_test.go`（フレーム。実機の例）、`hostlink_conn_test.go`（サーバーとクライアントを仮想のヌルモデムケーブル `serialport.Line` でつなぐ。誤りの応答・分けて届く応答・壊れた応答・Stop → Start）、`internal/protocols/integration_serial_hw_test.go` の `TestHW_FINSHostLink_*`（実機。`KARAKURI_SERIAL_PAIR`）、画面は `client-serial.spec.ts`

### SLMP 実装

- **フレーム**（`slmp.go`）: バイナリコードの 3E フレームと 4E フレーム。サーバーは、TCP と UDP を同じポート（既定 5007）で待ち受け、どちらのフレームも受け付ける（応答は、要求と同じ種類のフレーム）。ASCII コードのフレームには応答しない（TCP は接続を閉じる）
  - 数値はリトルエンディアン。データ長は、そのあと（要求は監視タイマから、応答は終了コードから）のバイト数
  - 異常終了の応答は、終了コードのあとに、要求先の指定 5 バイト・コマンド・サブコマンドを付ける
- **デバイス**（`device.go`。MELSEC-Q / L のデバイスコード）: D・W・R・ZR・M・X・Y・B・L・F・V・S・TS・TC・TN・SS・SC・SN・CS・CC・CN・SM・SD・SB・SW・DX・DY・Z の 28 個。デバイス 1 つが、エリア 1 つ
  - **大きさは、どれも 16,777,216 点**（デバイス番号が 3 バイトなので、SLMP で指せる最大）。メモリは `sparse.Words` で、書かれたところだけ確保する
  - X・Y・B・W・SB・SW・DX・DY・ZR は、番号を 16 進で書く（`HexAddress`）。画面のアドレス・クライアントのコマンドの「デバイス番号」・結果のラベル（`X1F`）は、どれもデバイスの書き方に合わせる
  - ビットデバイスとワードデバイスは別のメモリ（FINS の「ワード.ビット」のような、同じメモリを 2 通りに見るエリアはない）。ビットデバイスをワード単位で読み書きすると、16 点が 1 ワード（最初の点がビット 0）
- **サーバーのコマンド**: 0401 一括読み出し・1401 一括書き込み（ワード単位は 960 点まで、ビット単位は 7168 点まで）・0403 ランダム読み出し・1402 ランダム書き込み・0101 形名の読み出し（`Q03UDECPU`）・0619 折り返しテスト。ほかは終了コード 0xC059
  - サブコマンドは 0000（ワード単位）・0001（ビット単位）と、デバイスの指定が長い形（番号 4 バイト・コード 2 バイト）の 0002・0003。長い形でも、番号は 16,777,215 まで（超えると 0xC056）
  - 要求先の指定（ネットワーク番号・局番など）と監視タイマは確かめない（どこ宛てでも応答する）
- **クライアント**: リクエストは「コマンド 2 バイト + サブコマンド 2 バイト + データ」。その前の部分（サブヘッダー・シリアル番号・要求先の指定・データ長・監視タイマ）はクライアントが付ける
  - 組み立てられるコマンドは、一括読み出し・一括書き込み（ビットデバイスはビット単位、ワードデバイスはワード単位）・ランダム読み出し・ランダム書き込み・形名の読み出し・折り返しテスト。16 進で入れれば、ほかも送れる
  - ランダム読み出し（0403）・ランダム書き込み（1402）（`client_random.go`）: デバイスは、行を足せる表（`"rows"`）で 1 行に 1 つ入れる。単位はワード・ダブルワード（2 ワード。下位が先の番号）・ビット（1402 だけ）。要求ではワードのデバイスを先に並べる（入れた順と違っても、送る順と結果の順はこの順）。1402 は、すべてビットならビット単位（0001）、そうでなければワード単位（0000）で、ビットとワード・ダブルワードは混ぜられない。ワード単位の点数は「ワード × 12 + ダブルワード × 14 ≦ 1920」（`randomWriteFits()`。サーバーも同じ式で確かめ、超えれば 0xC051。以前は合計 160 点だけを見ていた。#154 PS5）。0403 はポーリングに使える。ダブルワードの値は `Word` を持たない文字（`70000 (0x00011170)`、負になる値は符号付きも並べる）なので、表示形式の選択は効かない。MC プロトコル（シリアル）の形式 4 でも ASCII に直して送れる
  - 終了コードが 0 以外なら `exception`（接続は閉じない）。4E フレームは、シリアル番号が違う応答（遅れて届いたもの）を読み捨てる。3E フレームにはシリアル番号がないので、タイムアウトしたら接続を閉じて見分ける（UDP も、つなぎ直すと自分のポートが変わる）
- **未実装**: ASCII コードのフレーム、1E フレーム、複数ブロックの一括読み書き（0406 / 1406）、モニタの登録、リモート RUN / STOP、タイマ・カウンタの動作（値を持つだけ）、MELSEC iQ-R で増えたデバイス（長いタイマなど）
- **他社製のクライアントでの確認**: future-architect/go-mcprotocol（3E フレーム・バイナリ・TCP）から、折り返しテスト・ワードの読み書き・16 進のデバイス・ビット単位の読み出し・最後の番号・終わりを超える読み出しを確かめる（`interop_mcprotocol_test.go`）
- **確認していないこと**: 実機との接続。4E フレーム・UDP・MC プロトコル（シリアル）の他社製のクライアントとの接続。形名コード（0x0268）は、資料と突き合わせていない
- **テスト**: `internal/protocols/slmp/slmp_test.go`、`integration_test.go` の `TestSLMP_ServerAndVariableSync` / `TestSLMPClient_VariableMapping`、画面は `slmp.spec.ts`

#### MC プロトコル（シリアル）

シリアルコミュニケーションユニット（C24）などのシリアルで使う、MC プロトコルの 4C フレーム。形式 4（ASCII コード、CR LF で終わる）と形式 5（バイナリコード）に対応する。SLMP とは別のプロトコル（`mc-serial`、表示名「MC プロトコル（シリアル）」）で、デバイスの定義・処理（`handler`）・クライアントのコマンドとマッピングは SLMP と同じものを使う（メモリは別）。

- **フレーム**（`mc_serial.go`）:
  - 形式 4: 要求は ENQ `F8` アクセス経路（14 文字）要求データ [サムチェック] CR LF。応答は、データありが STX … ETX [サムチェック] CR LF、データなしが ACK、異常が NAK + エラーコード（4 文字）。ACK と NAK にサムチェックは付かない
  - 形式 5: DLE STX データバイト数(2) F8 アクセス経路(7) 要求データ DLE ETX [サムチェック 2 文字]。応答は経路のあとに FFFF（応答 ID）と 0000 か エラーコード。データの中の 10H は 10H 10H と重ねて送る（データバイト数とサムチェックには、重ねた分を数えない）
  - アクセス経路: 局番・ネットワーク番号・PC 番号・要求先ユニット I/O 番号(2)・要求先ユニット局番・自局番。自局は `局番 00 FF 03FF 00 00`（`hostRoute()`）
  - サムチェック: 範囲のバイトを足した下位 1 バイトを 16 進 2 文字で。範囲は、形式 4 は ENQ / STX の次からサムチェックの直前まで（データありの応答では ETX を含む）、形式 5 はデータバイト数から DLE ETX の前まで。使うかどうかは設定（「サムチェック」あり / なし）
- **ASCII のコマンド**（`mc_ascii.go`）: サーバーの処理とクライアントの組み立て・解釈は、SLMP のバイナリの形（コマンド + サブコマンド + データ）で動く。形式 4 では、ここで ASCII と行き来する（`requestToASCII()` / `requestFromASCII()` / `responseToASCII()` / `responseFromASCII()`）
  - デバイスはコード 2 文字（1 文字の記号は `*` を足す: `D*`）+ 番号 6 桁（16 進のデバイスは 16 進）。点数 4 桁、ワード 4 桁、ダブルワード 8 桁、ビット単位は 1 点 1 文字、ランダム書き込み（ビット）の ON / OFF は 2 桁
  - 番号は 6 桁なので、10 進で書くデバイス（D・M など）は 999999 までしか送れない。それより大きい番号は、クライアントが送る前にエラーにする（はみ出して送ると、受け取った側が番号と点数を取り違える）。16 進のデバイスは `FFFFFF`（全部の番号）まで送れる
  - 扱えるのは 0401・1401・0403・1402・0101・0619 の、サブコマンド 0000 / 0001（MELSEC-Q / L の形）だけ。iQ-R の形（0002 / 0003）は ASCII では扱わない（クライアントは送る前にエラー、サーバーは C059）
- **確かめた資料**: 三菱電機「MELSEC Communication Protocol Reference Manual」（SH-080008）。暗号化された PDF だが、閲覧用の暗号化（パスワードなし）なので、Go の PDF ライブラリ（ledongthuc/pdf）で文字を取り出して読んだ
  - 形式 5 の例（`10 02 12 00 F8 05 07 03 04 00 01 00 01 04 01 00 40 00 00 9C 05 00 10 03 30 35`）を、バイト単位で同じに作れ、読める（`TestMCSerial_Format5ManualExample`）
  - ASCII の通信例（0401 の M100・T100、0403、1402 のビット、0619）を、要求も応答も同じに作れる（`mc_ascii_test.go`）
  - 確かめていないもの: 形式 4 の応答のサムチェックの範囲に ETX を含むこと（本文から読み取れず、記憶による）、サーバーが返すエラーコード（SLMP と同じ C0xx にしている。実際の C24 は 7xxx などを返す）、C24 の既定の伝送仕様（既定は 9600bps・8N1 にしている）
- **サーバー**（`mc_serial_server.go`）: 設定はシリアル・形式・サムチェック・局番（0〜31）。局番の違う要求には応答しない（経路のほかの欄は確かめない）。読めない要求・扱えないコマンドには異常の応答（NAK / エラーコード）。形式 5 で経路まで読めないフレームには応答しない。読み取りは `serialport.Loop`
  - 途中で切れたフレームのあとに正しいフレームが届いたら、正しいフレームに応答する（`nextMCFrame()`。形式 4 は CR LF の前の最後の ENQ / STX / ACK / NAK から、形式 5 は重ねていない DLE STX が来たらそこから受け直す。#154 PS2）
- **クライアント**（`mc_serial_client.go`）: `ClientFactory`（SLMP）を埋め込む。リクエストは SLMP と同じバイナリの形で、形式 4 なら ASCII に直して送る。経路は自局宛て。異常の応答は `exception`（ポートは閉じない）。ポートの開閉は、ほかのシリアルのクライアントと同じ
- **未実装**: 3C フレーム、形式 1〜3、2C / 1C フレーム、伝送シーケンスの初期化（EOT / CL）、オンデマンド、マルチドロップの中継（経路の局番以外の欄は使わない）
- **テスト**: `mc_ascii_test.go`（マニュアルの例）、`mc_serial_test.go`（フレーム。形式 5 の例・DLE の重ね・形式 4）、`mc_serial_conn_test.go`（サーバーとクライアントを `serialport.Line` でつなぐ。形式 4 / 5 × サムチェックあり / なし、誤りの応答、壊れた応答、Stop → Start）、`internal/protocols/integration_serial_hw_test.go` の `TestHW_MCSerial_*`（実機）、画面は `client-serial.spec.ts`

### アプリ全体のログ

サーバーの起動・停止やクライアントの通信エラーなど、アプリの出来事を 1 か所で見られるようにしたもの。

- **考え方**: ここに出すのは「何が起きたか」の要約（状態が変わったこと・失敗したこと）。詳細は、それぞれの画面で見る（スクリプトの出力はスクリプトのコンソール、送ったコマンドの中身はクライアントの履歴）。量の多い出力（`console.log`、成功したコマンド、同じエラーの繰り返し）は出さない。直近 1000 件しか持たないので、流すと肝心の出来事が押し出される
- **行き先**（`Entry.Target`）: サーバー・接続先・スクリプトのログには、`server:<プロトコルタイプ>` / `client:<接続先の ID>` / `script:<スクリプトの ID>` を付ける。画面は、ログの行の出どころを押すと、その画面に移って選ぶ。ログを足すときは、`s.serverLog(protocolType)` / `m.clientLog(id, name)` / `s.scriptLog(id, name)`（出どころと行き先を決めたロガー `applog.Scope`）を使う

- **入れもの**（`internal/infrastructure/applog`）: 直近 1000 件をメモリに持つ（ファイルには残さない）。1 件は、番号（追加した順）・時刻・種類（`info` / `warn` / `error`）・出どころ・メッセージ
- **出すもの**（`PLCService` と `clientManager` が `appLog` に足す）
  - サーバー（出どころはプロトコルの表示名）: 追加・削除・起動・停止・設定の変更と、それぞれの失敗。止まっているサーバーを止めたときは出さない
  - クライアント（出どころは「接続先: 名前」）: 接続先の追加・削除、失敗したコマンド（機器が断ったものは警告、通信の失敗はエラー。成功は出さない）、ポーリングとサブスクリプションの開始・停止
    - ポーリングの通信エラーとサブスクリプションの切断は、**起き始めたときと戻ったときだけ**出す（毎周・つなぎ直しのたびには出さない）
  - スクリプト（出どころは「スクリプト: 名前」）: 開始、停止とその理由（利用者が止めた・保存した内容で開始できない・削除した・プロジェクトを読み込む）、開始の失敗、エラーが起き始めたこと（内容の 1 行目）と解消したこと
    - 出さないもの: `console.log` の出力、警告（`[WARN]`）、同じエラーの繰り返し・別のエラーへの変化、「1 回実行」の結果
    - エラーの起き始めと解消は、エンジンが知らせる（`ScriptEngine.SetOnRunStateChanged()`）
  - プロジェクト: 読み込み（`ImportProject`）と保存（`app.go` の `ExportProject`）
  - HTTP API（`app.go`）: 起動・ポートの変更・失敗
  - 標準のログ（`log` パッケージ）: `app.go` が `log.SetOutput` で取り込む（`applog.Log.Writer()`。行の先頭の `[名前] ` を出どころにし、日時は取り除く）。OPC UA のライブラリのログ（セッションの作成など）は、出どころ `opcua` で出る
- **新しくログを出すとき**: 操作の結果なら `s.serverLog(pt).Result(成功の文, 失敗の文, err)`（行き先がなければ `s.appLog.Result(出どころ, ...)`）。`serverLog()` は `s.mu` を取るので、`s.mu` を持ったまま呼ばない（関数の最初の defer に書けば、ロックを外したあとに走る）。周期的に起きることは、状態が変わったときだけ出す
- **画面への通知**: 追加は Wails イベント `plc:app-log-added`、全部消したときは `plc:app-log-cleared`。ログはロックを持ったまま足されることがあるので、`app.go` がチャネルを通して別のゴルーチンから順番に送る
- **画面**（`AppLogPanel`）: `App.tsx` がどのページでも画面の下に出す。閉じている間は、件数・最後の 1 件・その間に届いた警告とエラーの件数を見出しに出す。開くと一覧（新しいログで下までスクロール）と、全部消すボタン
  - 開いたときに `GetAppLogs()` で読み、以後はイベントで受け取る（重なった分は番号で除く）
  - 行き先のあるログは、出どころがボタンになる。押すと `App.tsx` の `handleLogNavigate()` がページを切り替え、`ServerPanel` / `ScriptPanel` に「選んでほしいもの」（`selectRequest`）を渡す。受け取った側は、一覧を読み込んでから選び、`onSelectRequestHandled` で知らせる。通信画面に保存していない変更があれば、ほかの切り替えと同じ確認が出る。なくなったものへのリンクは、押しても何も起きない
- **API**: `GetAppLogs()`、`ClearAppLogs()`
- **テスト**: `internal/infrastructure/applog/applog_test.go`、`internal/application/plc_service_applog_test.go` / `plc_service_applog_script_test.go`、画面は `app-log.spec.ts`。画面テストの `resetApp()` は、最後にログも消す

### REST HTTP API 実装

#### サーバー構成

- `internal/infrastructure/httpapi/server.go` に `Server` 構造体を定義
- `NewServer(svc *application.PLCService, port int)` で生成。`PLCService` を直接依存として持つ
- `Start()` でバックグラウンドゴルーチンとして起動（ノンブロッキング）
- `Shutdown(ctx)` でグレースフルシャットダウン
- `Restart(port int)` で新ポートで再起動する。**先に新しいポートを開けてから**、いまのサーバーを止める（開けなければ、いまのサーバーのまま。以前は先に止めて、使われているポートだと API が止まったままになった。#154 PCP4）。`State()` がポート・待ち受けているか・理由を返す
- 待ち受ける前に、ループバック（127.0.0.1 と、使えれば ::1）で同じポートを開けるかを確かめ、開けなければエラーにする（`listen()`）。ほかのアプリがループバックだけで待ち受けていると、Windows では全部のアドレスでの待ち受けが成功してしまい、`http://localhost:ポート` への要求がほかのアプリに届いた（#154 PCP5）
- Go 1.22+ の `net/http` ServeMux を使用（`GET /path/{id}` 形式のメソッド + パスパラメーター指定）
- **エンドポイントは `routes()` の表に 1 行ずつ書き、`openapi.json` にも同じものを書く**（テストが突き合わせる）。ハンドラーは `PLCService` の関数を呼ぶだけにする（Wails のバインディングと同じ関数を使う）

#### ポート管理

- デフォルトポート: `8765`（`app.go` の `defaultHTTPAPIPort` 定数）
- 設定ファイル: `%APPDATA%\Karakuri\httpapi_config.json`（`{"port": 8765}` 形式）
- `loadHTTPAPIPort()` / `saveHTTPAPIPort(port)` ヘルパー関数（`app.go` 内）。ファイルのポートが 1024〜65535 の外なら既定のポート
- `app.go` のテストは `app_test.go`（main パッケージ。`TestMain` で設定フォルダを一時フォルダにする）: 組み込みのプロトコルの登録・ポートの読み書きと変更・保存していない変更の判定
- `App.httpAPIPort` フィールドで現在のポートを保持

#### 決まり

- **エラー**: `{"error": "理由"}`。入力の誤り・操作の失敗は 400、パスで指した変数・接続先・保存したコマンドがないときは 404。成功して返すものがなければ 204、作ったら 201
- **変数・接続先は、パスに ID か名前のどちらでも書ける**（`{ref}`。ID を先に探す。接続先の名前が重なれば、追加した順で最初のもの）。保存したコマンド（`{cmd}`）も同じ
- **値の JSON**: LINT / ULINT は、読むときは文字列（構造体・配列の中も。`stringify64()`。プロジェクトの保存と変数の一覧も同じ）。書くときは数値でも文字列でもよく、数値は桁を落とさずに読む（`decodeValueBody()` が `json.Number` を int64 / uint64 にする）
- **フィールド・要素**: `/api/variables/{ref}/value?path=speed`（`[1]`、`[1].name`。添字は宣言どおり）。`/api/values` のキーは「名前 + パス」（`Motor1.speed`、`Values[1]`）。名前に `.` を含む変数があっても、いちばん長く一致する名前を選ぶ（`resolveValueKey()`）
- **`PUT /api/values`**: 先にすべてのキーの変数があるかを確かめ、なければ 1 つも書かない。書くのは名前順で、途中で書けないものがあればそこで止まる（それより前は書かれている）
- **メモリ（アドレスを文字で）**: `/api/memory/{protocolType}/words`・`/bits`（`GET ?address=D10&count=2`、`PUT {"address":"D10.3","value":true}`）。アドレスは PLC の書き方で、書き方はプロトコルが決める（`protocol.AddressParser`。SLMP / MC プロトコルは `D10`・`D10.3`（ビットの位置は 16 進）・`X1F`、FINS は `D100`・`CIO 100.05`・`W10.15`・`TF5`・`E0_100`、Modbus は `40001`・`40001.3`・`00001`）。`PLCService.ResolveMemoryAddress()` がエリアと 0 始まりのアドレスに直す
  - ビットで読み書きするときに、ワード（`D10`）を指すと、そのワードのビット 0 から。ワードで読み書きするときに、ビットのデバイス（`X10`）を指すと、そこから 16 点を 1 ワードにする。ワードの中のビット（`D10.3`）をワードで読み書きするのはエラー
  - 応答の `area`・`address` は、決まったエリアと 0 始まりのアドレス（ワードのエリアのビットは、ワード × 16 + ビット）
- **メモリ**: アドレスは 0 始まり（画面の 1 始まりの表示とは違う）。`count` は 1〜65535。ワードの値は -32768〜65535（負の数は 2 の補数）。まとめての書き込み（`PUT .../words`・`PUT .../bits`）は、エリアの範囲に収まるかを先に確かめ、範囲外なら 1 つも書かない（`PLCService.WriteWords()` / `WriteBits()`）
  - ワードのエリアをビットで（アドレスはビットの番号 = ワード × 16 + ビット）、ビットのエリアをワードで（そのビットから 16 点で 1 ワード）も読み書きできる（`protocol.DataStore` の決まり）。範囲は、その単位で数える（`checkAreaRange()`。以前は、ワードのエリアにビットで書くと、大きさをワードの数のまま比べて、後ろの 15/16 に書けなかった）
- **マッピングの並び**: `PUT /api/variables/{ref}/mappings` で `endianness`・`byteOrder` を省くと、マッピング先のプロトコルの既定（`/api/mapping-targets` の `defaultEndianness` / `defaultByteOrder`）にする。読むときは、いつも `big` か `little` を返す
- **部分の更新**: `PUT /api/variables/{ref}`（名前・データ型）、`PUT /api/clients/{ref}`（名前・設定）、`PUT .../polling`（周期・失敗の回数）は、省いたものをいまの値のままにする。保存したコマンドの `PUT` は、`mode` を省くと名前だけを変える
- **クライアントの送信**: タイムアウト・例外応答などの通信の結果も 200 で返し、結果の `status` に入れる（16 進が読めない・コマンドの項目が違うなど、送る前の誤りは 400）

#### エンドポイント一覧

一覧と入出力の形は `openapi.json`（`GET /api/openapi.json`）を見る。

| カテゴリ | パス |
|--------|------|
| 仕様 | `GET /api/openapi.json` |
| サーバー管理 | `/api/servers`、`/api/servers/{protocolType}`（削除・`/start`・`/stop`・`/status`・`/config`） |
| メモリ操作 | `/api/memory/{protocolType}/words`・`/bits`（アドレスを文字で: `?address=D10.3`）、`/api/memory/{protocolType}/areas`、`/api/memory/{protocolType}/{area}/words`・`/bits`（GET で読む・PUT でまとめて書く）、`.../words/{address}`・`.../bits/{address}`（1 つ書く） |
| 変数 | `/api/variables`、`/api/variables/{ref}`（取得・名前と型の変更・削除）、`/value`、`/mappings`、`/node-publishings/{protocolType}` |
| 値のまとめ読み書き | `/api/values`（`?names=A,B.x`） |
| 型・マッピング | `/api/data-types`、`/api/struct-types`（`/{name}` で削除）、`/api/mapping-targets`、`/api/variable-statuses` |
| クライアント | `/api/client-protocols`、`/api/clients`、`/api/clients/{ref}`（`/disconnect`・`/build`・`/send`・`/browse`）、`/commands`（`/{cmd}`・`/{cmd}/send`）、`/polling`（`/start`・`/stop`・`/items/{itemId}`）、`/subscription`（`/start`・`/stop`・`/items/{itemId}`）、`/api/client-logs` |
| プロジェクト | `/api/project/export`、`/api/project/import` |
| 証明書 | `/api/certificates/{kind}/{protocolType}`（GET で一覧）、`.../{thumbprint}`（PUT `{"trusted": true}` で信頼・拒否、DELETE で削除） |

#### CORS

全エンドポイントに `corsMiddleware` を適用（`Access-Control-Allow-Origin: *`）。OPTIONS プリフライトリクエストに対して 204 を返す。

#### UI表示

画面の下の帯（ログの見出しの行）の右端に HTTP API URL (`http://localhost:{port}/api`) を常時表示（`HttpApiIndicator`）。✎ ボタンでポート編集モードに切り替え。保存時に `SetHTTPAPIPort()` を呼び出してサーバーを再起動。変えられなければ、入力欄を開いたまま理由を出す。待ち受けていないときは、URL の代わりに「停止中（ポート N を使えません）」を赤で出す（理由はホバー。`GetHTTPAPIStatus()`）

## License

MIT License (Copyright 2026 bamchoh)
