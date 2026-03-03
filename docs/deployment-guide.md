# Kaho-Stream 部署指南

> 版本: v0.1.0 | 最后更新: 2026-03-02

## 1. 环境要求

### 1.1 开发环境

| 工具               | 最低版本 | 用途              |
| ------------------ | -------- | ----------------- |
| Go                 | 1.25+    | 编译构建          |
| Docker             | 24.0+    | 容器化            |
| Docker Compose     | 2.20+    | 本地编排          |
| protoc             | 3.21+    | Protobuf 编译     |
| protoc-gen-go      | latest   | Go Protobuf 插件  |
| protoc-gen-go-grpc | latest   | Go gRPC 插件      |
| Make               | 4.0+     | 构建管理          |

### 1.2 外部依赖服务

| 服务    | 推荐版本 | 说明         |
| ------- | -------- | ------------ |
| Kafka   | 3.6+     | 消息队列     |
| Redis   | 7.0+     | 缓存与路由表 |
| MySQL   | 8.0+     | 元数据存储   |
| MongoDB | 7.0+     | 弹幕存储     |
| etcd    | 3.5+     | 配置中心     |

---

## 2. 本地开发环境

### 2.1 快速启动

```bash
# 1. 克隆项目
git clone https://github.com/yurin-kami/Kaho-Stream.git
cd Kaho-Stream

# 2. 启动基础设施（Kafka, Redis, MySQL, MongoDB, etcd）
make docker-up

# 3. 生成 Protobuf 代码
make proto

# 4. 整理依赖
make tidy

# 5. 构建所有服务
make build

# 6. 分别启动各服务（不同终端窗口）
./bin/gateway
./bin/filter
./bin/pusher
```

### 2.2 Docker Compose 架构

`deployments/docker-compose.yaml` 包含以下基础设施服务:

```
+---------------------------------------------+
|           Docker Compose Network             |
|                                              |
|  +---------+  +-------+  +---------------+  |
|  |  Kafka  |  | Redis |  |    MySQL      |  |
|  |  :9092  |  | :6379 |  |    :3306      |  |
|  +---------+  +-------+  +---------------+  |
|                                              |
|  +----------+  +------+                      |
|  | MongoDB  |  | etcd |                      |
|  | :27017   |  | :2379|                      |
|  +----------+  +------+                      |
+----------------------------------------------+
```

### 2.3 环境变量

每个服务支持通过环境变量覆盖配置文件中的参数，格式为 `KAHO_{SERVICE}_{KEY}`:

```bash
# Gateway 示例
export KAHO_GATEWAY_HTTP_ADDR=":8080"
export KAHO_GATEWAY_KAFKA_BROKERS="kafka:9092"
export KAHO_GATEWAY_REDIS_ADDR="redis:6379"
```

---

## 3. Docker 镜像构建

### 3.1 多阶段构建

每个服务使用多阶段构建以最小化镜像体积:

```dockerfile
# Stage 1: 编译（使用完整 Go 镜像）
FROM golang:1.25-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /bin/service ./cmd/{service}

# Stage 2: 运行（使用最小化基础镜像）
FROM alpine:latest
RUN apk --no-cache add ca-certificates tzdata
COPY --from=builder /bin/service /usr/local/bin/service
COPY configs/{service}.yaml /etc/kaho/config.yaml
EXPOSE {port}
ENTRYPOINT ["service"]
```

### 3.2 构建命令

```bash
# 构建所有服务镜像
make docker-build

# 构建单个服务
docker build -t kaho-stream-gateway:latest \
  -f deployments/docker/gateway.Dockerfile .
```

---

## 4. Kubernetes 生产部署

### 4.1 HPA 水平自动扩缩容

| 服务    | 扩缩指标                   | 最小副本 | 最大副本 |
| ------- | -------------------------- | -------- | -------- |
| Gateway | WebSocket 连接数 / CPU     | 3        | 50       |
| Filter  | Kafka Consumer Lag / CPU   | 2        | 20       |
| Pusher  | Kafka Consumer Lag / CPU   | 2        | 20       |

### 4.2 健康检查

每个服务需实现以下端点:

| 端点       | 用途                    | 检查内容                              |
| ---------- | ----------------------- | ------------------------------------- |
| `/healthz` | 存活探针 (Liveness)     | 进程存活                              |
| `/readyz`  | 就绪探针 (Readiness)    | 依赖服务连通性（Redis, Kafka 等）     |

### 4.3 部署命令

```bash
# 创建命名空间
kubectl create namespace kaho-stream

# 创建 ConfigMap
kubectl create configmap gateway-config \
  --from-file=configs/gateway.yaml -n kaho-stream

# 创建 Secret（敏感信息）
kubectl create secret generic db-credentials \
  --from-literal=mysql-password=xxx \
  --from-literal=redis-password=xxx -n kaho-stream

# 应用所有 K8s 配置
kubectl apply -f deployments/k8s/ -n kaho-stream

# 检查部署状态
kubectl get pods -l app=kaho-stream -n kaho-stream

# 查看 HPA 状态
kubectl get hpa -n kaho-stream
```

---

## 5. CI/CD 流水线

### 5.1 GitHub Actions 工作流

```
push/PR -> Lint -> Test -> Build -> Security Scan -> Docker Build -> Deploy
```

各阶段说明:

1. **Lint**: `golangci-lint run`
2. **Test**: `go test ./... -race -coverprofile=coverage.out`
3. **Build**: 编译所有服务二进制
4. **Security**: 依赖漏洞扫描 (`trivy` / `govulncheck`)
5. **Docker Build**: 多阶段构建镜像
6. **Deploy**: 推送镜像并更新 K8s Deployment

---

## 6. 监控与可观测性

### 6.1 推荐方案

| 维度             | 工具                   | 说明                              |
| ---------------- | ---------------------- | --------------------------------- |
| 指标 (Metrics)   | Prometheus + Grafana   | 服务 QPS、延迟、连接数            |
| 日志 (Logging)   | ELK / Loki             | 结构化日志收集与检索              |
| 链路 (Tracing)   | Jaeger / OpenTelemetry | 弹幕全链路追踪                    |

### 6.2 关键监控指标

- **Gateway**: 活跃 WebSocket 连接数、弹幕接收 QPS、Kafka 写入延迟
- **Filter**: Kafka Consumer Lag、过滤命中率、处理延迟
- **Pusher**: Kafka Consumer Lag、gRPC 推送成功率、推送延迟
- **整体**: 端到端弹幕延迟（从发送到显示）、系统错误率

---

## 7. 容灾与降级

| 故障场景         | 降级策略                                                        |
| ---------------- | --------------------------------------------------------------- |
| Kafka 不可用     | Gateway 降级为同步写入 MongoDB（牺牲吞吐保证可用性）           |
| Redis 不可用     | Pusher 降级为广播模式（所有节点收到所有弹幕，客户端自行过滤） |
| MongoDB 不可用   | 持久化消费者暂停，消息堆积在 Kafka（默认保留 7 天），恢复后追赶 |
| Gateway Pod 宕机 | K8s 自动拉起新 Pod，客户端通过重连机制恢复                     |
