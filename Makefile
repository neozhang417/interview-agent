.PHONY: run web build test infra-up db-init infra-down infra-status clean

# 默认启动 Web 后端
run:
	go run .

# 启动 Web 后端（HTTP + WebSocket，:9090）
web:
	go run . web

# 编译到 bin/interview-agent
build:
	mkdir -p bin
	go build -o bin/interview-agent .

# 运行测试
test:
	go test ./...

# 启动基础设施（Milvus + etcd + MinIO + Redis + MySQL），等待 healthy
infra-up:
	docker compose up -d --wait

# 仅首次部署或缺表时执行，连接本地 Compose 的 MySQL
db-init:
	docker compose exec -T mysql sh -ec 'MYSQL_PWD="$$MYSQL_ROOT_PASSWORD" mysql --default-character-set=utf8mb4 -uroot "$$MYSQL_DATABASE"' < sql/init.sql

# 停止基础设施
infra-down:
	docker compose down

# 查看基础设施状态
infra-status:
	docker compose ps

# 清理编译产物
clean:
	rm -rf bin/
