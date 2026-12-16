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

# 2. 先构建，编译失败时保留正在运行的旧服务。Go 构建缓存也会跟踪嵌入的提示词。
mkdir -p bin
go build -o bin/interview-agent .

# 3. 只停止当前项目之前启动的后端。重新构建后旧进程可能仍指向旧版可执行文件。
pid_file=/tmp/interview-backend.pid
if [ -f "$pid_file" ]; then
  old_pid="$(cat "$pid_file")"
  if [[ "$old_pid" =~ ^[1-9][0-9]*$ ]]; then
    old_exe="$(readlink "/proc/$old_pid/exe" || true)"
    if [[ "$old_exe" == "$PWD/bin/interview-agent" || "$old_exe" == "$PWD/bin/interview-agent (deleted)" ]]; then
      kill -TERM "$old_pid" 2>/dev/null || true
      for _ in $(seq 1 80); do
        kill -0 "$old_pid" 2>/dev/null || break
        sleep 0.25
      done
      if kill -0 "$old_pid" 2>/dev/null; then
        echo "旧后端尚未退出，请检查 /tmp/interview-backend.log" >&2
        exit 1
      fi
    fi
  fi
fi

# 4. 监听端口由应用读取 WEB_PORT，实际地址写入启动日志。
setsid nohup ./bin/interview-agent web > /tmp/interview-backend.log 2>&1 < /dev/null &
echo $! > "$pid_file"
echo "后端启动中，监听地址见 /tmp/interview-backend.log"
