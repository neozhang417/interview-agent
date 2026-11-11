.PHONY: run web build test infra-up infra-down infra-status clean

# 运行项目（默认 CLI 聊天模式）
run:
	go run ./cmd

# 启动 Web 后端（HTTP + WebSocket，:9090）
web:
	go run ./cmd web

# 编译到 bin/interview-agent
build:
	mkdir -p bin
	go build -o bin/interview-agent ./cmd

# 运行测试
test:
	go test ./...

# 启动基础设施（Milvus + etcd + MinIO + Redis + MySQL），等待 healthy
infra-up:
	docker compose up -d --wait

# 停止基础设施
infra-down:
	docker compose down

# 查看基础设施状态
infra-status:
	docker compose ps

# 清理编译产物
clean:
	rm -rf bin/
