import { defineConfig } from "@playwright/test";

// 画面の確認用テスト。先に `task dev` で開発サーバーを起動しておく（e2e/README.md 参照）。
export default defineConfig({
  testDir: "./e2e",
  outputDir: "./e2e/.results",
  // 見た目の比較（visual.spec.ts）の基準の画像。CI（Windows）で作ったものだけを置く（e2e/README.md）。
  // 名前に OS を入れないのは、基準を CI の 1 つの環境だけで作るため
  snapshotPathTemplate: "{testDir}/__screenshots__/{arg}{ext}",
  expect: {
    // 同じ環境でも、文字の縁の数画素が揺れることがあるので、0.1% までの違いは許す
    toHaveScreenshot: { maxDiffPixelRatio: 0.001 },
  },
  // テストは 1 つのアプリ（1 つのバックエンド）を共有するため、並列にしない
  workers: 1,
  fullyParallel: false,
  retries: 0,
  // CI の実行環境では、開発サーバーのページの読み込みに 10 秒ほどかかることがある。既定の 30 秒では、読み込み直すテストが
  // 時間切れになり、後片付け（afterEach）がテストの続きと並んで走って、関係のない失敗に見えた
  timeout: process.env.CI ? 60_000 : 30_000,
  // CI（GitHub Actions）では、失敗したテストを Pull Request の画面にも注釈で出す
  reporter: process.env.CI ? [["list"], ["github"]] : [["list"]],
  use: {
    baseURL: process.env.KARAKURI_DEV_URL || "http://localhost:34115",
    viewport: { width: 1400, height: 900 },
    screenshot: "only-on-failure",
    // CI では、失敗したテストの操作の記録（トレース）を残す（e2e/.results。CI の Artifacts から取り出せる）
    trace: process.env.CI ? "retain-on-failure" : "off",
  },
  projects: [{ name: "chromium", use: { browserName: "chromium" } }],
});
