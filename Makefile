# ============================================================
# Kaho-Stream Makefile
# ============================================================

# 变量定义
MODULE       := github.com/yurin-kami/Kaho-Stream
GO           := go
GOFLAGS      := -v
SERVICES     := gateway pusher filter
BUILD_DIR    := bin
PROTO_DIR    := api/proto
PROTO_OUT    := api/proto/gen

# 版本信息（从 git tag 获取）
VERSION      ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
BUILD_TIME   := $(shell date -u '+%Y-%m-%dT%H:%M:%SZ')
LDFLAGS      := -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME)"

# ============================================================
# 构建
# ============================================================

.PHONY: build
build: $(SERVICES) ## 构建所有服务

.PHONY: $(SERVICES)
$(SERVICES):
	@echo ">>> 构建 $@ 服务..."
	$(GO) build $(GOFLAGS) $(LDFLAGS) -o $(BUILD_DIR)/$@ ./cmd/$@

.PHONY: clean
clean: ## 清理构建产物
	@echo ">>> 清理构建产物..."
	rm -rf $(BUILD_DIR)

# ============================================================
# 开发
# ============================================================

.PHONY: fmt
fmt: ## 格式化代码
	$(GO) fmt ./...

.PHONY: vet
vet: ## 静态分析
	$(GO) vet ./...

.PHONY: lint
lint: ## 运行 golangci-lint
	golangci-lint run ./...

.PHONY: tidy
tidy: ## 整理 go.mod
	$(GO) mod tidy

# ============================================================
# 测试
# ============================================================

.PHONY: test
test: ## 运行单元测试
	$(GO) test ./... -race -count=1

.PHONY: test-cover
test-cover: ## 运行测试并生成覆盖率报告
	$(GO) test ./... -race -coverprofile=coverage.out -covermode=atomic
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo ">>> 覆盖率报告已生成: coverage.html"

.PHONY: test-integration
test-integration: ## 运行集成测试（需要外部依赖）
	$(GO) test ./test/integration/... -race -tags=integration -count=1

# ============================================================
# Protobuf
# ============================================================

.PHONY: proto
proto: ## 生成 Protobuf Go 代码
	@mkdir -p $(PROTO_OUT)
	protoc -I$(PROTO_DIR) \
		--go_out=$(PROTO_OUT) --go_opt=paths=source_relative \
		--go-grpc_out=$(PROTO_OUT) --go-grpc_opt=paths=source_relative \
		$(PROTO_DIR)/*.proto
	@echo ">>> Protobuf 代码已生成至 $(PROTO_OUT)"

# ============================================================
# 容器 (podman)
# ============================================================

COMPOSE_FILE := deployments/docker/docker-compose.yaml

.PHONY: build-image
build-image: ## 构建所有服务的容器镜像
	@for svc in $(SERVICES); do \
		echo ">>> 构建容器镜像: kaho-stream-$$svc"; \
		podman build -t kaho-stream-$$svc:$(VERSION) \
			-f deployments/docker/$$svc.Dockerfile .; \
	done

.PHONY: up
up: ## 启动本地 podman-compose 环境
	podman-compose -f $(COMPOSE_FILE) up -d

.PHONY: down
down: ## 停止本地 podman-compose 环境
	podman-compose -f $(COMPOSE_FILE) down

.PHONY: clean-volumes
clean-volumes: ## 停止环境并清除所有数据卷
	podman-compose -f $(COMPOSE_FILE) down -v

.PHONY: logs
logs: ## 查看所有服务日志（实时）
	podman-compose -f $(COMPOSE_FILE) logs -f

.PHONY: ps
ps: ## 显示运行中的容器
	podman-compose -f $(COMPOSE_FILE) ps

# ============================================================
# 帮助
# ============================================================

.PHONY: help
help: ## 显示帮助信息
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

.DEFAULT_GOAL := help
