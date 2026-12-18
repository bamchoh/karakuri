#!/usr/bin/env bash
# Go のカバレッジ（go test -coverpkg=./internal/... -coverprofile=coverage.out ./...）を、Markdown の表にする。
# CI はこれを実行のページの要約（GITHUB_STEP_SUMMARY）に書く。合否には使わない（#157）。
#
# 使い方: .github/scripts/go-coverage-summary.sh coverage.out > summary.md
set -euo pipefail

src=${1:-coverage.out}

# テスト用のフェイク（protocoltest）は数えない
profile=$(mktemp)
trap 'rm -f "$profile"' EXIT
grep -v '/protocoltest/' "$src" > "$profile"

# -coverpkg で集めると、同じブロックがテストのパッケージごとに 1 行ずつ入る。
# ブロックごとにまとめ（どれかで通っていれば、通った）、パッケージ（ファイルのフォルダ）ごとに数える
per_package=$(awk 'NR > 1 {
    stmts[$1] = $2
    if ($3 > 0) covered[$1] = 1
  }
  END {
    for (b in stmts) {
      pkg = b
      sub(/:.*/, "", pkg)
      sub(/\/[^\/]*$/, "", pkg)
      sub(/^karakuri\//, "", pkg)
      total[pkg] += stmts[b]
      if (b in covered) hit[pkg] += stmts[b]
    }
    for (p in total) printf "%s\t%.1f\t%d\t%d\n", p, 100 * hit[p] / total[p], hit[p], total[p]
  }' "$profile" | sort)

funcs=$(go tool cover -func="$profile")
total=$(echo "$funcs" | tail -1 | awk '{print $NF}')
zero=$(echo "$funcs" | grep -v '^total:' | awk '$NF == "0.0%"' || true)
zero_count=$(echo -n "$zero" | grep -c . || true)

echo "## Go のカバレッジ（internal）"
echo
echo "全体: **$total**（文の数で数える）。テストで一度も通らない関数: **$zero_count** 個"
echo
echo "| パッケージ | 割合 | 通った文 / 文 |"
echo "|---|---:|---:|"
echo "$per_package" | awk -F'\t' '{printf "| %s | %s%% | %d / %d |\n", $1, $2, $3, $4}'
echo
echo "<details><summary>テストで一度も通らない関数（$zero_count 個）</summary>"
echo
echo '```'
echo "$zero" | sed 's#^karakuri/internal/##' | awk '{print $1, $2}'
echo '```'
echo
echo "</details>"
