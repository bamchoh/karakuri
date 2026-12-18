import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react()],
  // 単体テスト（Vitest）。src の *.test.ts だけを対象にする（e2e の *.spec.ts は Playwright のテスト）
  test: {
    include: ["src/**/*.test.ts"],
    // App.css を ?raw で読むテスト（theme.test.ts）のため。既定では CSS は空の文字列になる
    css: { include: [/App\.css/] },
    // カバレッジ（npm run test:coverage）。対象は、単体テストで確かめる純粋な関数のファイル。
    // コンポーネント（.tsx）とフック（use*.ts）は Playwright で確かめるので、数えない。
    // 合否には使わない（CI は結果を報告するだけ。#157）
    coverage: {
      provider: "v8",
      include: ["src/**/*.ts"],
      exclude: ["src/**/*.test.ts", "src/**/use*.ts", "src/**/*.d.ts"],
      reporter: ["text", "text-summary", "json-summary"],
      reportsDirectory: "coverage",
    },
  },
  build: {
    // BigInt support: Chrome 67+, Firefox 68+, Safari 14+, Edge 79+
    target: ["chrome87", "edge88", "firefox78", "safari14"],
  },
});
