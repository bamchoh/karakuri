# 画面の確認用テスト（Playwright）を、開発サーバー（wails dev）を起動して流す（ci.yml の e2e と visual-baseline.yml で共通）。
# 引数は、そのまま playwright test に渡す（例: visual --update-snapshots=all）。
# テストはアプリの状態と設定を消すので、設定フォルダは一時フォルダにする。
# 起動とテストは 1 つのステップで行う（Windows の実行環境は、ステップが終わるとその中で起動したプロセスを止める。
# ステップを分けたら、テストの前に開発サーバーが止まっていた）。
# 最初の起動は Go のビルドがあるので時間がかかる。Vite の起動を待つ時間も、既定（10 秒）より長くする
$ErrorActionPreference = 'Stop'
$env:KARAKURI_CONFIG_DIR = Join-Path $env:RUNNER_TEMP 'karakuri-e2e-config'
$log = Join-Path $env:RUNNER_TEMP 'wails-dev.log'
$err = Join-Path $env:RUNNER_TEMP 'wails-dev.err.log'
$p = Start-Process wails -PassThru -WorkingDirectory $env:GITHUB_WORKSPACE `
  -ArgumentList 'dev', '-m', '-nosyncgomod', '-noreload', '-nogorebuild', '-nocolour', '-viteservertimeout', '120' `
  -RedirectStandardOutput $log -RedirectStandardError $err
$ready = $false
$sw = [Diagnostics.Stopwatch]::StartNew()
while (-not $ready -and $sw.Elapsed.TotalMinutes -lt 10) {
  if ($p.HasExited) {
    Get-Content $log, $err
    throw "開発サーバーが終了しました（終了コード $($p.ExitCode)）"
  }
  try {
    Invoke-WebRequest -UseBasicParsing http://localhost:34115 -TimeoutSec 5 | Out-Null
    $ready = $true
  } catch {
    Start-Sleep -Seconds 3
  }
}
if (-not $ready) {
  Get-Content $log, $err
  throw '開発サーバーが 10 分たっても応答しません'
}
Write-Host "開発サーバーが応答しました（$([int]$sw.Elapsed.TotalSeconds) 秒）"

Push-Location (Join-Path $env:GITHUB_WORKSPACE 'frontend')
npx playwright test @args
$code = $LASTEXITCODE
Pop-Location
if ($p.HasExited) {
  Write-Host "開発サーバーがテストの途中で終了していました（終了コード $($p.ExitCode)）"
  $code = 1
}
taskkill /T /F /PID $p.Id | Out-Null
exit $code
