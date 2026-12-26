#!/usr/bin/env bash
# 按版本号运行 RAG 离线评估实验。
# 用法：./expr.sh <版本号> [all|prepare|dataset|eval]
# 例如 ./expr.sh 3 会使用 data/eval/v3/ 下的 manifest_v3.json、dataset_v3.json 和 reports/，
# 并在 Milvus/BM25 中使用独立的 eval_user_v3 命名空间。
set -euo pipefail

cd "$(dirname "$0")"

usage() {
  cat <<'EOF'
用法: ./expr.sh <版本号> [all|prepare|dataset|eval]

  版本号   数字，例如 3，对应 data/eval/v3/ 和 eval_user_v3
  步骤     默认 all（prepare -> dataset -> eval），也可只跑其中一步

输出:
  data/eval/v<版本号>/manifest_v<版本号>.json
  data/eval/v<版本号>/dataset_v<版本号>.json
  data/eval/v<版本号>/reports/
EOF
}

if [[ $# -lt 1 || $# -gt 2 ]]; then
  usage >&2
  exit 1
fi
if [[ "$1" == "-h" || "$1" == "--help" ]]; then
  usage
  exit 0
fi

version="$1"
step="${2:-all}"
if [[ ! "$version" =~ ^[0-9]+$ ]]; then
  echo "版本号必须是数字，例如 ./expr.sh 3" >&2
  exit 1
fi
case "$step" in
  all|prepare|dataset|eval) ;;
  *)
    echo "未知步骤: $step（可选 all/prepare/dataset/eval）" >&2
    exit 1
    ;;
esac

readonly dir="data/eval/v${version}"
readonly manifest="${dir}/manifest_v${version}.json"
readonly dataset="${dir}/dataset_v${version}.json"
readonly reports="${dir}/reports"
readonly user="eval_user_v${version}"

mkdir -p "$dir"

run_prepare() {
  echo "==> prepare v${version} (user=${user})"
  go run . eval --prepare -user "$user" -manifest "$manifest"
}

run_dataset() {
  if [[ ! -f "$manifest" ]]; then
    echo "找不到 $manifest，请先运行 ./expr.sh ${version} prepare" >&2
    exit 1
  fi
  echo "==> gen-dataset v${version}"
  go run . eval --gen-dataset -manifest "$manifest" -dataset "$dataset"
}

run_eval() {
  if [[ ! -f "$manifest" || ! -f "$dataset" ]]; then
    echo "找不到 $manifest 或 $dataset，请先运行 ./expr.sh ${version} all 或补齐 prepare/dataset" >&2
    exit 1
  fi
  echo "==> eval v${version} (user=${user})"
  go run . eval -user "$user" -manifest "$manifest" -dataset "$dataset" \
    -out "$reports" -note "${NOTE:-v${version}}"
}

case "$step" in
  prepare) run_prepare ;;
  dataset) run_dataset ;;
  eval) run_eval ;;
  all)
    run_prepare
    run_dataset
    run_eval
    ;;
esac
