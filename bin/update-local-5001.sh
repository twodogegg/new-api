#!/usr/bin/env bash
set -euo pipefail

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
export NEW_API_PORT=5001

compose=(docker compose -f docker-compose.local.yml)

printf '正在构建 5001 的应用镜像…\n'
"${compose[@]}" build new-api

printf '正在更新应用并等待健康检查…\n'
"${compose[@]}" up -d --no-build --no-deps --wait --wait-timeout 120 new-api

printf '更新完成，http://localhost:5001 已通过健康检查。\n'
