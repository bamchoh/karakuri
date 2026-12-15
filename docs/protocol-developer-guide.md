# プロトコル開発ガイド

Karakuri にプロトコルを追加する手順です。プロトコルの実装はアプリ本体に組み込みます（別の exe やプラグインにはしません）。追加したいプロトコルがある場合は、この形で Pull Request を送ってください。

サーバー（Karakuri が待ち受ける側）とクライアント（Karakuri から外部の機器へつなぐ側）は、別々に足せます。どちらも、本体と画面は変更しません。

## 仕組み

```
画面（React） ⇄ PLCService ⇄ 変数ストア
                    │
   protocol.ServerFactory / protocol.ClientFactory などのインターフェース
                    │
          internal/protocols/<名前>/
```

- プロトコル固有のコード（プロトコルタイプの値、設定項目、メモリエリア、アドレスの書式）は、すべて `internal/protocols/<名前>/` に置きます
- 本体（`internal/application`、`internal/infrastructure`、`app.go`）と画面は、プロトコルの名前や固有の値を持ちません。次の情報だけで動きます
  - 能力フラグ（`ProtocolCapabilities`）
  - 設定項目・コマンドの定義（`ConfigField`）。設定画面とコマンドの入力欄はここから自動で作られます
  - メモリエリアの属性（`MemoryArea`）
  - ノードアドレス（`NodeAddressResolver`。ノード公開型のプロトコルだけ）
- `internal/protocols/<名前>/` は `internal/domain/protocol` だけに依存します（プロトコルの実装同士も import しません）
- インターフェースの定義は `internal/domain/protocol/` にあります（サーバーは `server.go`、クライアントは `client.go`、証明書は `certificate.go`）

## サーバーを足す

1. `internal/protocols/<名前>/` を作り、次を実装する

   | ファイル | 実装するもの |
   |---|---|
   | `factory.go` | `protocol.ServerFactory`。プロトコルタイプの定数もここで定義する |
   | `server.go` | `protocol.ProtocolServer` |
   | `datastore.go` | `protocol.DataStore`。レジスタを持たないプロトコルは空の実装にする |

2. `internal/protocols/protocols.go` の `Factories()` に追加する（一覧・追加できるプロトコルは、登録した順に並ぶ）
3. `internal/protocols/integration_test.go` に、実際のクライアントからつなぐ確認を足す
4. 本体と画面は変更しない（設定画面・サーバーの一覧・レジスタ・モニタリング・マッピングの画面は、自動で対応します）

既存の実装が参考になります。

- レジスタ型（メモリエリアを持つ）: `internal/protocols/modbus/`、`fins/`、`slmp/`
- ノード公開型（変数をノードとして公開する）: `internal/protocols/opcua/`
- シリアル: `modbus/`（RTU / ASCII）、`fins/hostlink_*.go`、`slmp/mc_serial_*.go`

### 必要に応じて実装するインターフェース

| インターフェース | 実装する場所 | 用途 |
|---|---|---|
| `AddressParser` | ファクトリー | PLC の書き方のアドレス（`D10.3`）→ エリアとアドレス。HTTP API でアドレスを文字で書けるようにする。レジスタ型なら実装する |
| `UnitIDConfigurable` | サーバー | UnitID ごとの応答のオン・オフ。`ProtocolCapabilities.SupportsUnitID` を true にする |
| `VariableStoreInjector` | ファクトリー | 変数ストアを直接読み書きする（ノード公開型）。`SupportsNodePublishing` を true にする |
| `NodePublishingAware` | サーバー | 変数の公開設定が変わったときの通知を受ける |
| `NodeAddressResolver` | サーバー | 画面に出すノードアドレス（OPC UA なら NodeID）と、公開できない変数名の理由を返す |
| `CertificateManager` | ファクトリー | 証明書のストア（自分の証明書・信頼した相手・拒否した相手）。実装すると、画面に「証明書」のタブが出る |

### メモリエリア（`MemoryArea`）

- **大きさは、プロトコルで指せる最大にする。** 特定の機種の実機の大きさに合わせません（どの機種のつもりのクライアントにも、範囲外を返さないようにするため）。大きさは、リクエストのアドレスの欄の幅から決めます（FINS はアドレスが 2 バイトなので 65536 ワード、SLMP はデバイス番号が 3 バイトなので 16,777,216 点）。同じ種別コードをアドレスで分け合うエリアは、分けた分が上限です
  - サーバーのエリアだけでなく、クライアントのコマンドの項目の範囲と、変数のマッピングのエリアも同じ大きさにします
  - 大きいエリアは、最初に全部を確保せず、書かれたところだけを確保します（`internal/domain/protocol/sparse` の `sparse.Words`。FINS と SLMP の `datastore.go` が例）
- **アドレスは内部では 0 始まり。** 画面の見せ方は属性で決めます
  - `OneOrigin`: 画面で 1 始まりに見せる（Modbus）
  - `HexAddress`: 画面でアドレスを 16 進で表示・入力する（SLMP の X・Y・B・W など、番号を 16 進で書くデバイス）
  - `BitsOf`: このビットのエリアが、別のワードのエリアと同じメモリをビットごとに見たものであるとき、そのワードのエリアの ID（FINS の `CIO_BIT` は `CIO`）。アドレスは「ワード × 16 + ビット」。画面はアドレスを「ワード.ビット」で表示し、本体は変数を両方に反映します
  - `ShortName`: マッピングの列などに出す短い名前。`ReadOnly`: 機器の側で書けないエリア
- **どのエリアも、ビットでもワードでも読み書きできるようにする**（`protocol.DataStore` の決まり）。ワードのエリアをビットで読み書きするときのアドレスはビットの番号（ワード × 16 + ビット）、ビットのエリアをワードで読み書きするときは、そのビットから 16 点を 1 ワードにします（最初の点がビット 0）
- **ビットのエリアにワード単位で読み書きする要求は、DataStore にはビットとして渡す。** ワードとして書くと、変数と同期する包みが、書かれた範囲を取り違えます

## クライアントを足す

1. `protocol.ClientFactory` と `protocol.Client`（`internal/domain/protocol/client.go`）を実装する
   - 接続先の設定項目（`ConnectionFields()`）とコマンドの定義（`Commands()`）は `ConfigField` で返します。画面はサーバーの設定と同じ部品で入力欄を作ります
   - 読み取りのコマンドには `Pollable: true` を付けます（ポーリングに使える）。値をビット・ワードで返すなら `ResultValue.Bit` / `Word` にも入れ、コマンドに `WordValues: true` を付けます（画面で表示形式を選べる）
   - `Send()` は、通信の失敗を error ではなく `CommandResult.Status` で返します。タイムアウトしたら接続を閉じ（遅れて届く応答と取り違えないため）、次の `Send()` でつなぎ直します
2. `internal/protocols/protocols.go` の `ClientFactories()` に追加する（最初に登録したものが「接続先を追加」の既定になる）

### 必要に応じて実装するインターフェース

| インターフェース | 実装する場所 | 用途 |
|---|---|---|
| `MappableClientFactory` | ファクトリー | 変数を接続先のアドレスにマッピングする（エリア・1 回で読み書きできる個数・読み書きのリクエスト）。機器の側で書けないエリアは `ReadOnly` にする |
| `RequestHelpProvider` | ファクトリー | 16 進で直接入れる欄に出す説明と入力例 |
| `BrowsableClient` | クライアント | 機器が持つアドレスの一覧をたどって、入力欄に入れる（項目の `ConfigField.Browse` に `BrowseValues` か `BrowseAll`） |
| `SubscriptionClientFactory` / `SubscribingClient` | ファクトリー / クライアント | 値の変化の通知（サブスクリプション）。`RunSubscription()` は ctx が取り消されるまで戻らず、切れたら自分でつなぎ直す |
| `CertificateManager` | ファクトリー | 証明書のストア（サーバーと同じ） |

### 設定項目・コマンドの項目（`ConfigField`）

- `Condition`: ほかの項目の値によって出し分ける
- `Type`: `"password"`（入力を隠す。設定の要約にも出さない）、`"textarea"`（複数行）、`"rows"`（行を足せる表。列は `Columns`、値は `fields.Rows(params, 名前)` で読む）
- 項目の値を読む関数（数値・ワードやビットの並び）は `internal/domain/protocol/fields` のものを使います

## 共通の部品

| 部品 | 用途 |
|---|---|
| `internal/domain/protocol/fields` | 設定・コマンドの項目の値を読む |
| `internal/domain/protocol/sparse` | 大きいメモリエリアを、書かれたところだけ確保して持つ |
| `internal/domain/protocol/protocoltest` | 本体のテスト用のフェイク（ファクトリー・サーバー・DataStore・クライアント） |
| `internal/protocols/serialport` | シリアルポート（`Opener` でポートを開く処理を差し替えられる・サーバーの読み取りのループ `Loop`・設定項目 `ConfigFields`・テスト用の仮想のヌルモデムケーブル `Line`）。プロトコルをまたいで使うシリアルの部品は、ここに置く |

## 実装するときの決まり

- **サーバーのオブジェクトは使い回される。** サーバーを削除するまで同じオブジェクトが使われ、`Start()` / `Stop()` は何度も呼ばれます。`Stop()` のあとにもう一度 `Start()` できるようにしてください。起動をまたいで残したい状態（UnitID の設定など）は、サーバーのオブジェクトに持たせます
- **クライアントの書き込みは、渡された DataStore に書く。** `CreateServer()` に渡される DataStore は、変数と同期する包みです。自分で作った DataStore に直接書くと、変数に反映されません
- **DataStore の書き込みは、戻った時点で変数に反映されている。** クライアントに応答を返す前に書き込めば、応答が届いた時点で変数も更新済みになります
- **panic させない。** プロトコルの処理で panic すると、アプリ全体が落ちます（別プロセスではありません）。外から来たデータは、長さと範囲を確かめてから使ってください。送る前に長さを確かめている関数でも、関数の中で長さを確かめます（呼ぶ側が増えたときに落ちないように）
- **設定の検証は `MapToConfig()` で行う。** エラーを返すと、設定画面にそのまま表示されます。マップにないキーは既定値にします（項目を足す前に保存されたプロジェクトも読めるように）
- **シリアルポートは抜かれることがある。** 読み取りがエラーになったら閉じて開き直します（`serialport.Loop` が受け持つ）。`Stop()` は、待っている読み取りが終わってからポートを閉じます

## テスト

- **実際につなぐテスト**: プロトコルのフォルダの中に、Karakuri のサーバーとクライアントでつなぐテストを書く（`fins/fins_test.go`、`slmp/slmp_test.go` が例）。シリアルは `serialport.Line` でつなぐ（`fins/hostlink_conn_test.go` が例）
- **組み込みの構成**: `internal/protocols/integration_test.go` で、アプリと同じ組み立て（`PLCService` に登録した状態）での動きを確認する。サーバーの起動・停止をまたいだ状態と、変数との同期が対象です
- **エリアの端**: 各エリアの最後のアドレスの読み書きと、終わりを超える読み書き。ワードの中のビット・ビットのエリアのワードの読み書きが変数に反映することは `internal/protocols/memory_address_test.go` に足す
- **ファズテスト**（`fuzz_test.go`）: 外から届くバイト列を読む処理（サーバーのリクエストの処理、クライアントの応答の解釈、アドレスの文字の読み取り）に、でたらめな入力を与えて、panic しないことと、出力の形が正しいことを確かめる。足したら手元で 1 分ほど流す（`go test -run '^$' -fuzz='^FuzzHandler$' -fuzztime=1m ./internal/protocols/<名前>`）
- **同時の接続**（`concurrency_test.go`）: 複数のクライアントから同時に読み書きして、応答が取り違えられないこと。競合は CI の `go test -race` で見つかります
- **後片付けの漏れ**: `internal/protocols/leak_test.go` に、起動・停止・送信・切断をくり返してもゴルーチンが増えないことの確認を足す
- **他社製のクライアント**（`interop_*_test.go`）: Karakuri のサーバーとクライアントは同じコードでフレームを作るので、同じ読み違えをしていても自分同士の試験では見つかりません。別の作者のライブラリがあれば、それからつないで確かめます（テストだけで使い、exe には入れない）
- **プロジェクトのファイル**: 保存の形が変わったら、`internal/protocols/project_compat_test.go` の手順で、新しいバージョンのファイルを足す
- **画面**: `frontend/e2e/`（Playwright）。手順は `frontend/e2e/README.md`

本体の側の詳しい決まりは、リポジトリの `CLAUDE.md`（「新プロトコル追加手順」と各プロトコルの節）にあります。
