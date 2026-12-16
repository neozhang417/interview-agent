#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

# 让 Playwright MCP (npx) 能找到 node
export NVM_DIR="${NVM_DIR:-$HOME/.nvm}"
if [ -s "$NVM_DIR/nvm.sh" ]; then
  # shellcheck disable=SC1091
  . "$NVM_DIR/nvm.sh" >/dev/null 2>&1 || true
fi

# 1. 启动基础设施（Milvus + Redis + MySQL），等待全部 healthy
if docker info >/dev/null 2>&1; then
  docker compose up -d --wait
else
  sg docker -c "cd '$PWD' && docker compose up -d --wait"
fi

# 2. Docker 重启后旧后端可能仍占着端口但数据库连接已失效，
#    因此每次启动都先停掉旧后端，确保重新建立 MySQL/Milvus/Redis 连接
if [ -f /tmp/interview-backend.pid ]; then
  old_pid="$(cat /tmp/interview-backend.pid)"
  kill -- -"$old_pid" 2>/dev/null || kill "$old_pid" 2>/dev/null || true
  rm -f /tmp/interview-backend.pid
fi
pkill -f '/home/lazy/interview_agent/bin/interview-agent web' 2>/dev/null || true
for _ in $(seq 1 40); do
  curl -sf http://localhost:9090/health >/dev/null 2>&1 || break
  sleep 0.25
done

# 3. 需要时重新编译
need_build=0
if [ ! -x bin/interview-agent ]; then
  need_build=1
elif [ -n "$(find main.go eval.go common entity dao redis cache server \
  \( -name '*.go' -o -path 'server/agent/prompts/*.md' \) \
  -newer bin/interview-agent -print -quit 2>/dev/null)" ]; then
  need_build=1
fi
if [ "$need_build" = "1" ]; then
  echo "编译后端..."
  go build -o bin/interview-agent .
fi

# 4. 后台启动后端
setsid nohup ./bin/interview-agent web > /tmp/interview-backend.log 2>&1 < /dev/null &
echo $! > /tmp/interview-backend.pid
echo "后端启动中: http://localhost:9090 (日志: /tmp/interview-backend.log)"
